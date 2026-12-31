package main

import (
	"archive/zip"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/pbkdf2"
)

func TestReleaseStatusJSONCamelCase(t *testing.T) {
	status := ReleaseStatus{
		LatestVersion:  "v2.2.10",
		LatestAsset:    "kiss-translator_v2.2.10_chrome.zip",
		LatestRevision: "v2.2.10/kiss-translator_v2.2.10_chrome.zip/",
		CheckedAt:      time.Now().UTC(),
		Candidates:     []string{"a.zip", "b.zip"},
	}
	raw, err := json.Marshal(status)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"latestVersion", "latestAsset", "latestRevision", "checkedAt", "candidates"} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("expected JSON key %q in %s", key, string(raw))
		}
	}
}

func TestAssetMatchingAndCandidates(t *testing.T) {
	oldAPI := githubAPI
	defer func() { githubAPI = oldAPI }()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v2.2.10",
			"assets": []map[string]string{
				{"name": "kiss-translator_v2.2.10_chrome-lite.zip", "browser_download_url": "https://github.com/finalpi/kiss-translator/releases/download/v2.2.10/kiss-translator_v2.2.10_chrome-lite.zip"},
				{"name": "kiss-translator_v2.2.10_chrome.zip", "browser_download_url": "https://github.com/finalpi/kiss-translator/releases/download/v2.2.10/kiss-translator_v2.2.10_chrome.zip"},
				{"name": "kiss-translator_v2.2.10_firefox.zip", "browser_download_url": "https://github.com/finalpi/kiss-translator/releases/download/v2.2.10/kiss-translator_v2.2.10_firefox.zip"},
			},
		})
	}))
	defer server.Close()
	githubAPI = server.URL

	// Auto-detection prefers standard chrome zip over chrome-lite.
	a := testApp(t)
	selected, err := a.selectRelease(Extension{Repo: "finalpi/kiss-translator", Asset: ""})
	if err != nil {
		t.Fatalf("auto-detect failed: %v", err)
	}
	if selected.Asset != "kiss-translator_v2.2.10_chrome.zip" {
		t.Fatalf("got %q", selected.Asset)
	}

	// Explicit *chrome*.zip reports both candidates and sets LatestVersion.
	a2 := testApp(t)
	_, err = a2.selectRelease(Extension{Repo: "finalpi/kiss-translator", Asset: "*chrome*.zip"})
	if err == nil {
		t.Fatal("expected ambiguous error for *chrome*.zip")
	}
	if strings.Contains(err.Error(), "automatic asset detection") {
		t.Fatalf("misleading error wording for explicit pattern: %v", err)
	}
	rel := a2.State.Releases["finalpi/kiss-translator"]
	if rel.LatestVersion != "v2.2.10" || len(rel.Candidates) != 2 {
		t.Fatalf("expected LatestVersion and 2 candidates, got %+v", rel)
	}

	// Exclusion syntax and case-insensitivity work cleanly.
	a3 := testApp(t)
	selected, err = a3.selectRelease(Extension{Repo: "finalpi/kiss-translator", Asset: "*CHROME*.zip !*-lite.zip"})
	if err != nil {
		t.Fatalf("exclusion pattern failed: %v", err)
	}
	if selected.Asset != "kiss-translator_v2.2.10_chrome.zip" {
		t.Fatalf("got %q", selected.Asset)
	}
}

func TestReleaseETagCachingAndRateLimit(t *testing.T) {
	oldAPI := githubAPI
	defer func() { githubAPI = oldAPI }()

	hits := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "ratelimited") {
			w.Header().Set("X-RateLimit-Remaining", "0")
			w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(time.Now().Add(10*time.Minute).Unix(), 10))
			http.Error(w, `{"message":"API rate limit exceeded"}`, http.StatusForbidden)
			return
		}
		hits++
		if r.Header.Get("If-None-Match") == `"etag-v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"etag-v1"`)
		json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v1.0.0",
			"assets": []map[string]string{
				{"name": "ext_v1.0.0_chrome.zip", "browser_download_url": "https://github.com/a/b/releases/download/v1.0.0/ext_v1.0.0_chrome.zip"},
			},
		})
	}))
	defer server.Close()
	githubAPI = server.URL

	a := testApp(t)
	e := Extension{Repo: "a/b"}
	first, err := a.selectRelease(e)
	if err != nil {
		t.Fatal(err)
	}
	second, err := a.selectRelease(e)
	if err != nil {
		t.Fatal(err)
	}
	if first.Revision != second.Revision || hits != 2 || a.State.Releases["a/b"].ETag != `"etag-v1"` {
		t.Fatalf("ETag caching failed: hits=%d rel=%+v", hits, a.State.Releases["a/b"])
	}

	_, err = a.selectRelease(Extension{Repo: "a/ratelimited"})
	if err == nil || !strings.Contains(err.Error(), "rate limit exceeded") {
		t.Fatalf("expected friendly rate limit message, got: %v", err)
	}
}

func TestPrivateRepoAssetDownloadFallback(t *testing.T) {
	oldAPI := githubAPI
	defer func() { githubAPI = oldAPI }()

	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/download/private.zip":
			http.NotFound(w, r)
		case "/repos/org/priv/releases/assets/99":
			if r.Header.Get("Authorization") != "Bearer secret-tok" || r.Header.Get("Accept") != "application/octet-stream" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			w.Write([]byte("zip-bytes"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	serverURL = server.URL
	githubAPI = serverURL

	a := testApp(t)
	a.Token = "secret-tok"
	data, err := a.downloadAsset(selectedRelease{
		URL:    serverURL + "/download/private.zip",
		APIURL: serverURL + "/repos/org/priv/releases/assets/99",
	})
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "zip-bytes" {
		t.Fatalf("got %q", string(data))
	}
}

func TestGistCompressionLegacyCompatTruncatedAndTombstonePrune(t *testing.T) {
	pw := "a-very-strong-password-123"
	// 1. Verify gzip compression shrinks repetitive JSON and round-trips.
	records := map[string]Record{}
	for i := 0; i < 40; i++ {
		records["setting/a/b/local/k"+strconv.Itoa(i)] = Record{
			Counter: uint64(i + 1),
			Device:  randomID(),
			Value:   json.RawMessage(`"` + strings.Repeat("compressible-setting-value-", 20) + `"`),
		}
	}
	sealed, err := seal(Snapshot{1, records}, pw)
	if err != nil {
		t.Fatal(err)
	}
	var env Envelope
	if err := json.Unmarshal([]byte(sealed), &env); err != nil {
		t.Fatal(err)
	}
	if env.Compression != "gzip" {
		t.Fatalf("expected gzip compression, got %q", env.Compression)
	}
	snap, err := unseal(sealed, pw)
	if err != nil || len(snap.Records) != len(records) {
		t.Fatalf("unseal compressed failed: %v", err)
	}

	// 2. Verify legacy uncompressed envelope (Compression == "") still unseals cleanly.
	raw, _ := json.Marshal(Snapshot{1, records})
	salt := make([]byte, 16)
	nonce := make([]byte, 12)
	rand.Read(salt)
	rand.Read(nonce)
	key := pbkdf2.Key([]byte(pw), salt, 600000, 32, sha256.New)
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	legacyEnv, _ := json.Marshal(Envelope{
		Schema: 1,
		Salt:   base64.StdEncoding.EncodeToString(salt),
		Nonce:  base64.StdEncoding.EncodeToString(nonce),
		Data:   base64.StdEncoding.EncodeToString(gcm.Seal(nil, nonce, raw, []byte(syncDomain))),
	})
	if legacySnap, err := unseal(string(legacyEnv), pw); err != nil || len(legacySnap.Records) != len(records) {
		t.Fatalf("legacy unseal failed: %v", err)
	}

	// 3. Verify truncated Gist file falls back to raw_url.
	oldAPI := githubAPI
	defer func() { githubAPI = oldAPI }()
	var serverURL string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/raw/device1" {
			w.Write([]byte(sealed))
			return
		}
		json.NewEncoder(w).Encode(map[string]any{
			"files": map[string]any{
				syncFilePrefix + "0123456789abcdef0123456789abcdef.json": map[string]any{
					"content":   "",
					"truncated": true,
					"raw_url":   serverURL + "/raw/device1",
				},
			},
		})
	}))
	defer server.Close()
	serverURL = server.URL
	githubAPI = serverURL

	app := testApp(t)
	app.Config.Gist = "abcdef12"
	app.Token = "tok"
	app.Password = pw
	if err := app.pull(); err != nil {
		t.Fatalf("truncated pull failed: %v", err)
	}
	if len(app.State.Records) != len(records) {
		t.Fatalf("expected %d merged records, got %d", len(records), len(app.State.Records))
	}

	// 4. Verify safe tombstone pruning.
	app.State.Records["setting/a/b/local/old"] = Record{Counter: 99, Device: app.Config.Device, Deleted: true, DeletedAt: time.Now().Add(-40 * 24 * time.Hour).Unix()}
	app.State.Records["setting/a/b/local/liveOnOther"] = Record{Counter: 100, Device: app.Config.Device, Deleted: true, DeletedAt: time.Now().Add(-40 * 24 * time.Hour).Unix()}
	app.State.Records["setting/a/b/local/recent"] = Record{Counter: 101, Device: app.Config.Device, Deleted: true, DeletedAt: time.Now().Add(-2 * 24 * time.Hour).Unix()}
	app.pruneTombstones(map[string]bool{"setting/a/b/local/liveOnOther": true}, 30*24*time.Hour)
	if _, ok := app.State.Records["setting/a/b/local/old"]; ok {
		t.Fatal("expected old unreferenced tombstone to be pruned")
	}
	if _, ok := app.State.Records["setting/a/b/local/liveOnOther"]; !ok {
		t.Fatal("tombstone still live on remote device must be retained")
	}
	if _, ok := app.State.Records["setting/a/b/local/recent"]; !ok {
		t.Fatal("recent tombstone must be retained")
	}
}

func TestPickManifestAndPrunePackages(t *testing.T) {
	stage := t.TempDir()
	top := filepath.Join(stage, "dist", "manifest.json")
	nested := filepath.Join(stage, "dist", "examples", "demo", "manifest.json")
	picked, err := pickManifest(stage, []string{nested, top})
	if err != nil || picked != top {
		t.Fatalf("expected shallowest manifest %q, got %q err=%v", top, picked, err)
	}
	tie := filepath.Join(stage, "other", "manifest.json")
	if _, err := pickManifest(stage, []string{top, tie}); err == nil {
		t.Fatal("expected error for tied top-level manifests")
	}

	a := testApp(t)
	a.put("ext/a/b", Extension{Repo: "a/b"}, false)
	keepDir := filepath.Join(a.Root, "packages", "a~b", "keephash")
	staleDir := filepath.Join(a.Root, "packages", "a~b", "stalehash")
	removedRepoDir := filepath.Join(a.Root, "packages", "old~repo", "v1")
	os.MkdirAll(keepDir, 0700)
	os.MkdirAll(staleDir, 0700)
	os.MkdirAll(removedRepoDir, 0700)
	a.State.Installed["chrome/a/b"] = Installed{Path: keepDir, Revision: "v2"}
	existingDir := filepath.Join(a.Root, "existing", "chrome", "Default", "a~b")
	os.MkdirAll(existingDir+".previous", 0700)
	a.State.Existing = map[string]ExistingInstall{
		"chrome@Default/a/b": {Repo: "a/b", Path: existingDir, Revision: "v2", ActiveRevision: "v2"},
	}
	a.prunePackages()
	if _, err := os.Stat(keepDir); err != nil {
		t.Fatal("active package dir should be preserved")
	}
	if _, err := os.Stat(staleDir); !os.IsNotExist(err) {
		t.Fatal("stale package dir should be removed")
	}
	if _, err := os.Stat(removedRepoDir); !os.IsNotExist(err) {
		t.Fatal("removed repo dir should be removed")
	}
	if _, err := os.Stat(existingDir + ".previous"); !os.IsNotExist(err) {
		t.Fatal("completed .previous backup should be removed")
	}
}

func TestListenDesktopPortConflictRecovery(t *testing.T) {
	a := testApp(t)
	occupier, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupier.Close()
	oldAddr := occupier.Addr().String()
	secret := randomID() + randomID()
	if err := atomicJSON(filepath.Join(a.Root, "bridge-server.json"), BridgeConfig{Address: oldAddr, Secret: secret}); err != nil {
		t.Fatal(err)
	}
	extDir := filepath.Join(a.Root, "existing", "chrome", "Default", "a~b")
	os.MkdirAll(extDir, 0700)
	atomicJSON(filepath.Join(extDir, "manifest.json"), map[string]any{"background": map[string]any{"service_worker": bridgeWorker}})
	os.WriteFile(filepath.Join(extDir, bridgeWorker), []byte(`const config={"url":"http://`+oldAddr+`/bridge/abc"};`), 0600)
	a.State.Existing = map[string]ExistingInstall{
		"chrome@Default/a/b": {Repo: "a/b", Path: extDir},
	}
	a.saveConfig()
	a.save()

	listener, rebound, err := listenDesktopWithRecovery(a.Root)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if !rebound || listener.Addr().String() == oldAddr {
		t.Fatalf("expected port rebind, rebound=%v addr=%s", rebound, listener.Addr().String())
	}
	workerRaw, err := os.ReadFile(filepath.Join(extDir, bridgeWorker))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(workerRaw), "http://"+listener.Addr().String()+"/bridge/abc") {
		t.Fatalf("worker script URL was not updated: %s", string(workerRaw))
	}
}

func TestRemoveKeepInstalledReturnsInactive(t *testing.T) {
	a := testApp(t)
	a.put("ext/a/b", Extension{Repo: "a/b"}, false)
	key := "brave@Default/a/b"
	secret := randomID() + randomID()
	atomicJSON(filepath.Join(a.Root, "bridge-server.json"), BridgeConfig{Address: "127.0.0.1:43211", Secret: secret})
	a.State.Existing = map[string]ExistingInstall{
		key: {Repo: "a/b", Browser: "brave", Profile: "Default", ID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
	}
	a.saveConfig()
	a.save()

	if err := runCommand(a.Root, credentials{}, []string{"remove", "a/b", "--keep-installed"}); err != nil {
		t.Fatal(err)
	}
	d := &desktopState{root: a.Root, address: "127.0.0.1:43211"}
	req := httptest.NewRequest("POST", "http://127.0.0.1:43211/bridge/"+base64.RawURLEncoding.EncodeToString([]byte(key)), strings.NewReader(`{"action":"hello","revision":"v1"}`))
	req.Header.Set("Authorization", "Bearer "+bridgeToken(secret, key))
	req.Header.Set("Origin", "chrome-extension://aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	w := httptest.NewRecorder()
	d.serveBridge(w, req)
	if w.Code != 200 {
		t.Fatalf("got %d: %s", w.Code, w.Body.String())
	}
	var resp map[string]bool
	json.Unmarshal(w.Body.Bytes(), &resp)
	if !resp["inactive"] || resp["remove"] {
		t.Fatalf("expected inactive=true and remove=false, got %v", resp)
	}
}

func TestPreviewAssetsAndCopyPasswordRemoved(t *testing.T) {
	oldAPI := githubAPI
	defer func() { githubAPI = oldAPI }()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v2.2.10",
			"assets": []map[string]string{
				{"name": "kiss-translator_v2.2.10_chrome.zip", "browser_download_url": "https://github.com/finalpi/kiss-translator/releases/download/v2.2.10/kiss-translator_v2.2.10_chrome.zip"},
				{"name": "kiss-translator_v2.2.10_chrome-lite.zip", "browser_download_url": "https://github.com/finalpi/kiss-translator/releases/download/v2.2.10/kiss-translator_v2.2.10_chrome-lite.zip"},
				{"name": "SHA256SUMS.txt", "browser_download_url": "https://github.com/finalpi/kiss-translator/releases/download/v2.2.10/SHA256SUMS.txt"},
			},
		})
	}))
	defer server.Close()
	githubAPI = server.URL

	a := testApp(t)
	a.saveConfig()
	a.save()
	d := &desktopState{root: a.Root, token: "panel-tok", address: "127.0.0.1:43212", jobs: make(chan []string, 1)}

	// copy-password must be rejected (removed).
	req := httptest.NewRequest("POST", "http://127.0.0.1:43212/api/action", strings.NewReader(`{"action":"copy-password"}`))
	req.Header.Set("Authorization", "Bearer panel-tok")
	w := httptest.NewRecorder()
	d.serve(w, req)
	if w.Code != 400 {
		t.Fatalf("expected 400 for removed copy-password action, got %d", w.Code)
	}

	// preview-assets returns ZIP list and recommendation.
	req = httptest.NewRequest("POST", "http://127.0.0.1:43212/api/action", strings.NewReader(`{"action":"preview-assets","repo":"finalpi/kiss-translator"}`))
	req.Header.Set("Authorization", "Bearer panel-tok")
	w = httptest.NewRecorder()
	d.serve(w, req)
	if w.Code != 200 {
		t.Fatalf("preview-assets got %d: %s", w.Code, w.Body.String())
	}
	var resp struct {
		Tag         string   `json:"tag"`
		Assets      []string `json:"assets"`
		Recommended string   `json:"recommended"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Tag != "v2.2.10" || len(resp.Assets) != 2 || resp.Recommended != "kiss-translator_v2.2.10_chrome.zip" {
		t.Fatalf("unexpected preview response: %+v", resp)
	}
}

func TestExtractZipValidArchive(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	f, _ := zw.Create("manifest.json")
	f.Write([]byte(`{"manifest_version":3}`))
	zw.Close()
	dest := t.TempDir()
	if err := extractZip(buf.Bytes(), dest); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dest, "manifest.json")); err != nil {
		t.Fatal(err)
	}
}

func TestSelfUpdateVersionAndAssetSelection(t *testing.T) {
	if !isNewerVersion("v0.5.0", "v0.5.1") {
		t.Fatal("expected v0.5.1 > v0.5.0")
	}
	if !isNewerVersion("v0.5.9", "v0.5.10") {
		t.Fatal("expected v0.5.10 > v0.5.9")
	}
	if isNewerVersion("v0.5.1", "v0.5.1") || isNewerVersion("v0.6.0", "v0.5.9") {
		t.Fatal("incorrect newer version comparison")
	}
	if isNewerVersion("dev", "v0.5.1") {
		t.Fatal("dev build should not report available update")
	}

	assets := []ReleaseAsset{
		{Name: "addonbridge-windows-amd64.zip", URL: "https://github.com/finalpi/addon-bridge/releases/download/v0.5.1/addonbridge-windows-amd64.zip"},
		{Name: "AddonBridge-Setup-windows-amd64.exe", URL: "https://github.com/finalpi/addon-bridge/releases/download/v0.5.1/AddonBridge-Setup-windows-amd64.exe"},
		{Name: "addonbridge-darwin-arm64.tar.gz", URL: "https://github.com/finalpi/addon-bridge/releases/download/v0.5.1/addonbridge-darwin-arm64.tar.gz"},
		{Name: "AddonBridge-darwin-arm64.dmg", URL: "https://github.com/finalpi/addon-bridge/releases/download/v0.5.1/AddonBridge-darwin-arm64.dmg"},
	}
	if name, _ := selectSelfUpdateAsset(assets, "windows", "amd64"); name != "AddonBridge-Setup-windows-amd64.exe" {
		t.Fatalf("expected Windows installer, got %q", name)
	}
	if name, _ := selectSelfUpdateAsset(assets, "darwin", "arm64"); name != "AddonBridge-darwin-arm64.dmg" {
		t.Fatalf("expected macOS DMG, got %q", name)
	}
	if !allowedSelfUpdateURL("https://github.com/finalpi/addon-bridge/releases/tag/v0.5.1") {
		t.Fatal("expected release URL to be allowed")
	}
	if allowedSelfUpdateURL("https://evil.example/finalpi/addon-bridge/releases") || allowedSelfUpdateURL("http://github.com/finalpi/addon-bridge/releases") {
		t.Fatal("unsafe URL must be rejected")
	}
}

func TestSelfUpdateAPICheck(t *testing.T) {
	oldAPI := githubAPI
	oldVer := appVersion
	defer func() {
		githubAPI = oldAPI
		appVersion = oldVer
	}()
	appVersion = "v0.5.0"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `"self-etag"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"self-etag"`)
		json.NewEncoder(w).Encode(map[string]any{
			"tag_name": "v0.5.1",
			"assets": []map[string]string{
				{"name": "AddonBridge-Setup-windows-amd64.exe", "browser_download_url": "https://github.com/finalpi/addon-bridge/releases/download/v0.5.1/AddonBridge-Setup-windows-amd64.exe"},
				{"name": "AddonBridge-darwin-arm64.dmg", "browser_download_url": "https://github.com/finalpi/addon-bridge/releases/download/v0.5.1/AddonBridge-darwin-arm64.dmg"},
			},
		})
	}))
	defer server.Close()
	githubAPI = server.URL

	a := testApp(t)
	a.saveConfig()
	a.save()
	d := &desktopState{root: a.Root, token: "panel-tok", address: "127.0.0.1:43213", jobs: make(chan []string, 1)}

	req := httptest.NewRequest("POST", "http://127.0.0.1:43213/api/action", strings.NewReader(`{"action":"check-self-update"}`))
	req.Header.Set("Authorization", "Bearer panel-tok")
	w := httptest.NewRecorder()
	d.serve(w, req)
	if w.Code != 200 {
		t.Fatalf("check-self-update got %d: %s", w.Code, w.Body.String())
	}
	var info SelfUpdate
	if err := json.Unmarshal(w.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if !info.Available || info.LatestVersion != "v0.5.1" || info.CurrentVersion != "v0.5.0" {
		t.Fatalf("unexpected self-update result: %+v", info)
	}

	// Reject arbitrary URLs on open-url.
	bad := httptest.NewRequest("POST", "http://127.0.0.1:43213/api/action", strings.NewReader(`{"action":"open-url","value":"https://example.com"}`))
	bad.Header.Set("Authorization", "Bearer panel-tok")
	bw := httptest.NewRecorder()
	d.serve(bw, bad)
	if bw.Code != 400 {
		t.Fatalf("expected 400 for disallowed open-url, got %d", bw.Code)
	}
}
