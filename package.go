package main

import (
	"archive/zip"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

var httpClient = &http.Client{Timeout: 120 * time.Second}
var githubAPI = "https://api.github.com"

type httpStatusError struct {
	Method  string
	Host    string
	Status  int
	Message string
}

func (e *httpStatusError) Error() string {
	if e.Message != "" {
		return e.Message
	}
	return fmt.Sprintf("%s %s returned HTTP %d", e.Method, e.Host, e.Status)
}

func request(method, address string, body any, auth bool) ([]byte, error) {
	data, _, _, err := doRequestWithToken(method, address, body, auth, osToken(), nil)
	return data, err
}

func (a *App) request(method, address string, body any, auth bool) ([]byte, error) {
	data, _, _, err := doRequestWithToken(method, address, body, auth, a.token(), nil)
	return data, err
}

func (a *App) doRequest(method, address string, body any, auth bool, headers map[string]string) ([]byte, http.Header, int, error) {
	return doRequestWithToken(method, address, body, auth, a.token(), headers)
}

func doRequestWithToken(method, address string, body any, auth bool, token string, extraHeaders map[string]string) ([]byte, http.Header, int, error) {
	var buf io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, nil, 0, err
		}
		buf = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, address, buf)
	if err != nil {
		return nil, nil, 0, err
	}
	req.Header.Set("User-Agent", "AddonBridge/"+strings.TrimPrefix(appVersion, "v"))
	req.Header.Set("Accept", "application/vnd.github+json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	if auth && token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, nil, 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return nil, resp.Header, resp.StatusCode, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if (resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests) && resp.Header.Get("X-RateLimit-Remaining") == "0" {
			resetText := ""
			if raw := resp.Header.Get("X-RateLimit-Reset"); raw != "" {
				if unix, parseErr := strconv.ParseInt(raw, 10, 64); parseErr == nil {
					resetText = fmt.Sprintf(" (resets at %s)", time.Unix(unix, 0).Local().Format("15:04:05"))
				}
			}
			hint := ""
			if token == "" {
				hint = "; configure a GitHub Token in Sync settings to increase the limit"
			}
			return nil, resp.Header, resp.StatusCode, &httpStatusError{
				Method:  method,
				Host:    req.URL.Host,
				Status:  resp.StatusCode,
				Message: fmt.Sprintf("GitHub API rate limit exceeded%s%s", resetText, hint),
			}
		}
		var ghErr struct {
			Message string `json:"message"`
		}
		msg := ""
		if json.Unmarshal(snippet, &ghErr) == nil && ghErr.Message != "" {
			msg = fmt.Sprintf("%s %s returned HTTP %d: %s", method, req.URL.Host, resp.StatusCode, ghErr.Message)
		}
		return nil, resp.Header, resp.StatusCode, &httpStatusError{
			Method:  method,
			Host:    req.URL.Host,
			Status:  resp.StatusCode,
			Message: msg,
		}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return nil, resp.Header, resp.StatusCode, err
	}
	if len(data) >= 64<<20 {
		return nil, resp.Header, resp.StatusCode, fmt.Errorf("response exceeds limit")
	}
	return data, resp.Header, resp.StatusCode, nil
}

type release struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		APIURL string `json:"url"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

type selectedRelease struct {
	Tag, Asset, Digest, URL, APIURL, Revision string
}

func matchAssetPattern(pattern, name string) (bool, error) {
	lowerName := strings.ToLower(name)
	tokens := strings.Fields(pattern)
	if len(tokens) == 0 {
		return true, nil
	}
	var includes, excludes []string
	for _, tok := range tokens {
		if strings.HasPrefix(tok, "!") && len(tok) > 1 {
			excludes = append(excludes, strings.ToLower(tok[1:]))
		} else {
			includes = append(includes, strings.ToLower(tok))
		}
	}
	for _, ex := range excludes {
		matched, err := path.Match(ex, lowerName)
		if err != nil {
			return false, err
		}
		if matched {
			return false, nil
		}
	}
	if len(includes) == 0 {
		return true, nil
	}
	for _, inc := range includes {
		matched, err := path.Match(inc, lowerName)
		if err != nil {
			return false, err
		}
		if matched {
			return true, nil
		}
	}
	return false, nil
}

func filterReleaseAssets(assets []ReleaseAsset, pattern string) ([]ReleaseAsset, bool, error) {
	trimmed := strings.TrimSpace(pattern)
	if trimmed == "" || trimmed == "*.zip" || strings.EqualFold(trimmed, "auto") {
		filtered := make([]ReleaseAsset, 0, len(assets))
		for _, asset := range assets {
			name := strings.ToLower(asset.Name)
			if !strings.HasSuffix(name, ".zip") || strings.Contains(name, "source") || strings.Contains(name, "firefox") || strings.Contains(name, "safari") || strings.Contains(name, "opera") {
				continue
			}
			filtered = append(filtered, asset)
		}
		preferred := make([]ReleaseAsset, 0, len(filtered))
		for _, asset := range filtered {
			name := strings.ToLower(asset.Name)
			if strings.Contains(name, "chrome") || strings.Contains(name, "chromium") || strings.Contains(name, "extension") {
				preferred = append(preferred, asset)
			}
		}
		if len(preferred) > 0 {
			filtered = preferred
		}
		if len(filtered) > 1 {
			standard := make([]ReleaseAsset, 0, len(filtered))
			for _, asset := range filtered {
				name := strings.ToLower(asset.Name)
				if strings.Contains(name, "lite") || strings.Contains(name, "beta") || strings.Contains(name, "alpha") || strings.Contains(name, "debug") || strings.Contains(name, "mv2") || strings.Contains(name, "unsigned") || strings.Contains(name, "edge") {
					continue
				}
				standard = append(standard, asset)
			}
			if len(standard) > 0 {
				filtered = standard
			}
		}
		return filtered, true, nil
	}
	filtered := make([]ReleaseAsset, 0, len(assets))
	for _, asset := range assets {
		matched, err := matchAssetPattern(trimmed, asset.Name)
		if err != nil {
			return nil, false, err
		}
		if matched {
			filtered = append(filtered, asset)
		}
	}
	return filtered, false, nil
}

func (a *App) fetchLatestRelease(repo string, forceRefresh bool) (string, []ReleaseAsset, string, error) {
	if a.State.Releases == nil {
		a.State.Releases = map[string]ReleaseStatus{}
	}
	prev := a.State.Releases[repo]
	headers := map[string]string{}
	if !forceRefresh && prev.ETag != "" && prev.LatestVersion != "" && len(prev.Assets) > 0 {
		headers["If-None-Match"] = prev.ETag
	}
	data, respHeaders, status, err := a.doRequest("GET", githubAPI+"/repos/"+repo+"/releases/latest", nil, true, headers)
	if err != nil {
		return "", nil, "", err
	}
	if status == http.StatusNotModified {
		return prev.LatestVersion, prev.Assets, prev.ETag, nil
	}
	var r release
	if err = json.Unmarshal(data, &r); err != nil {
		return "", nil, "", err
	}
	assets := make([]ReleaseAsset, 0, len(r.Assets))
	for _, item := range r.Assets {
		assets = append(assets, ReleaseAsset{
			Name:   item.Name,
			URL:    item.URL,
			APIURL: item.APIURL,
			Digest: item.Digest,
		})
	}
	etag := ""
	if respHeaders != nil {
		etag = respHeaders.Get("ETag")
	}
	return r.Tag, assets, etag, nil
}

func (a *App) selectRelease(e Extension) (selectedRelease, error) {
	tag, assets, etag, err := a.fetchLatestRelease(e.Repo, false)
	if err != nil {
		return selectedRelease{}, err
	}
	matched, isAuto, err := filterReleaseAssets(assets, e.Asset)
	if err != nil {
		return selectedRelease{}, err
	}
	if len(matched) != 1 {
		names := make([]string, 0, len(matched))
		for _, asset := range matched {
			names = append(names, asset.Name)
		}
		candidates := names
		if len(candidates) == 0 {
			for _, asset := range assets {
				if strings.HasSuffix(strings.ToLower(asset.Name), ".zip") {
					candidates = append(candidates, asset.Name)
				}
			}
		}
		var errMsg string
		if isAuto {
			errMsg = fmt.Sprintf("%s: automatic asset detection found %d candidates (%s); select one or edit the asset pattern", e.Repo, len(matched), strings.Join(names, ", "))
		} else {
			errMsg = fmt.Sprintf("%s: pattern %q matched %d assets (%s); select one or edit the asset pattern", e.Repo, e.Asset, len(matched), strings.Join(names, ", "))
		}
		a.State.Releases[e.Repo] = ReleaseStatus{
			LatestVersion: tag,
			CheckedAt:     time.Now(),
			ETag:          etag,
			Assets:        assets,
			Candidates:    candidates,
			Error:         errMsg,
		}
		return selectedRelease{}, fmt.Errorf("%s", errMsg)
	}
	asset := matched[0]
	revision := tag + "/" + asset.Name + "/" + asset.Digest
	a.State.Releases[e.Repo] = ReleaseStatus{
		LatestVersion:  tag,
		LatestAsset:    asset.Name,
		LatestRevision: revision,
		CheckedAt:      time.Now(),
		ETag:           etag,
		Assets:         assets,
	}
	return selectedRelease{
		Tag:      tag,
		Asset:    asset.Name,
		Digest:   asset.Digest,
		URL:      asset.URL,
		APIURL:   asset.APIURL,
		Revision: revision,
	}, nil
}

func (a *App) checkLatest(e Extension) error {
	if a.State.Releases == nil {
		a.State.Releases = map[string]ReleaseStatus{}
	}
	_, err := a.selectRelease(e)
	if err != nil {
		// Preserve LatestVersion/Candidates if selectRelease already populated them.
		cur := a.State.Releases[e.Repo]
		if cur.Error == "" {
			cur.CheckedAt = time.Now()
			cur.Error = err.Error()
			a.State.Releases[e.Repo] = cur
		}
		return err
	}
	return nil
}

func allowedAssetURL(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	if u.Scheme == "https" && (u.Host == "github.com" || u.Host == "api.github.com" || u.Host == "objects.githubusercontent.com" || u.Host == "release-assets.githubusercontent.com") {
		return true
	}
	apiURL, err := url.Parse(githubAPI)
	return err == nil && u.Scheme == apiURL.Scheme && u.Host == apiURL.Host
}

func (a *App) downloadAsset(selected selectedRelease) ([]byte, error) {
	if !allowedAssetURL(selected.URL) {
		return nil, fmt.Errorf("release asset must be hosted on github.com")
	}
	data, _, status, err := a.doRequest("GET", selected.URL, nil, false, nil)
	if err == nil {
		return data, nil
	}
	// Private repositories require downloading via the GitHub API asset endpoint with Accept: application/octet-stream.
	if (status == http.StatusNotFound || status == http.StatusUnauthorized || status == http.StatusForbidden) && a.token() != "" && selected.APIURL != "" && allowedAssetURL(selected.APIURL) {
		data, _, _, apiErr := a.doRequest("GET", selected.APIURL, nil, true, map[string]string{"Accept": "application/octet-stream"})
		if apiErr == nil {
			return data, nil
		}
		return nil, apiErr
	}
	return nil, err
}

func preparePackage(a *App, e Extension) (string, string, error) {
	if a.State.Releases == nil {
		a.State.Releases = map[string]ReleaseStatus{}
	}
	selected, err := a.selectRelease(e)
	if err != nil {
		cur := a.State.Releases[e.Repo]
		if cur.Error == "" {
			cur.CheckedAt = time.Now()
			cur.Error = err.Error()
			a.State.Releases[e.Repo] = cur
		}
		return "", "", err
	}
	digest := selected.Digest
	revision := selected.Revision
	hash := sha256.Sum256([]byte(revision))
	dir := filepath.Join(a.Root, "packages", repoName(e.Repo), hex.EncodeToString(hash[:12]))
	if _, err := os.Stat(filepath.Join(dir, "manifest.json")); err == nil {
		return dir, revision, nil
	}
	data, err := a.downloadAsset(selected)
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256(data)
	if digest != "" && digest != "sha256:"+hex.EncodeToString(sum[:]) {
		return "", "", fmt.Errorf("release digest mismatch")
	}
	parent := filepath.Dir(dir)
	if err = os.MkdirAll(parent, 0700); err != nil {
		return "", "", err
	}
	stage, err := os.MkdirTemp(parent, ".stage-")
	if err != nil {
		return "", "", err
	}
	defer os.RemoveAll(stage)
	if err = extractZip(data, stage); err != nil {
		return "", "", err
	}
	var manifests []string
	err = filepath.WalkDir(stage, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && d.Name() == "manifest.json" {
			manifests = append(manifests, p)
		}
		return nil
	})
	if err != nil {
		return "", "", err
	}
	manifestPath, err := pickManifest(stage, manifests)
	if err != nil {
		return "", "", err
	}
	source := filepath.Dir(manifestPath)
	var manifest map[string]any
	if err = readJSON(manifestPath, &manifest); err != nil {
		return "", "", err
	}
	if manifest["manifest_version"] != float64(3) {
		return "", "", fmt.Errorf("only Manifest V3 packages are supported")
	}
	if manifest["key"] == nil {
		seed := sha256.Sum256([]byte(extensionKeyDomain + e.Repo))
		public := ed25519.NewKeyFromSeed(seed[:]).Public()
		der, err := x509.MarshalPKIXPublicKey(public)
		if err != nil {
			return "", "", err
		}
		manifest["key"] = base64.StdEncoding.EncodeToString(der)
	}
	// A local extension page provides an extension-origin target for storage APIs.
	if _, err = os.Stat(filepath.Join(source, bridgePage)); err == nil {
		return "", "", fmt.Errorf("reserved bridge filename is already present")
	}
	if err = os.WriteFile(filepath.Join(source, bridgePage), []byte("<!doctype html><meta charset=utf-8><title>AddonBridge</title>"), 0600); err != nil {
		return "", "", err
	}
	if err = atomicJSON(manifestPath, manifest); err != nil {
		return "", "", err
	}
	if err = renameWithRetry(source, dir); err != nil {
		return "", "", err
	}
	return dir, revision, nil
}

func pickManifest(stage string, manifests []string) (string, error) {
	if len(manifests) == 0 {
		return "", fmt.Errorf("package must contain a manifest.json, found 0")
	}
	if len(manifests) == 1 {
		return manifests[0], nil
	}
	type candidate struct {
		path  string
		depth int
	}
	items := make([]candidate, 0, len(manifests))
	for _, p := range manifests {
		rel, err := filepath.Rel(stage, p)
		if err != nil {
			continue
		}
		depth := len(strings.Split(filepath.ToSlash(rel), "/"))
		items = append(items, candidate{path: p, depth: depth})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].depth != items[j].depth {
			return items[i].depth < items[j].depth
		}
		return items[i].path < items[j].path
	})
	if len(items) >= 2 && items[0].depth == items[1].depth {
		return "", fmt.Errorf("package contains multiple top-level manifest.json files (%d)", len(manifests))
	}
	return items[0].path, nil
}

func (a *App) prunePackages() {
	keep := map[string]bool{}
	for _, in := range a.State.Installed {
		if in.Path != "" {
			keep[filepath.Clean(in.Path)] = true
		}
	}
	for repo, rel := range a.State.Releases {
		if rel.LatestRevision != "" {
			hash := sha256.Sum256([]byte(rel.LatestRevision))
			dir := filepath.Join(a.Root, "packages", repoName(repo), hex.EncodeToString(hash[:12]))
			keep[filepath.Clean(dir)] = true
		}
	}
	packagesRoot := filepath.Join(a.Root, "packages")
	repoDirs, err := os.ReadDir(packagesRoot)
	if err == nil {
		activeRepos := map[string]bool{}
		for repo := range a.extensions() {
			activeRepos[repoName(repo)] = true
		}
		for _, rd := range repoDirs {
			if !rd.IsDir() {
				continue
			}
			repoPath := filepath.Join(packagesRoot, rd.Name())
			if !activeRepos[rd.Name()] {
				os.RemoveAll(repoPath)
				continue
			}
			versions, err := os.ReadDir(repoPath)
			if err != nil {
				continue
			}
			for _, v := range versions {
				if !v.IsDir() {
					continue
				}
				full := filepath.Clean(filepath.Join(repoPath, v.Name()))
				if !keep[full] {
					os.RemoveAll(full)
				}
			}
		}
	}
	// Remove .previous backup directories once the browser has loaded the latest revision.
	for _, entry := range a.State.Existing {
		if entry.Path != "" && entry.ActiveRevision != "" && entry.ActiveRevision == entry.Revision {
			os.RemoveAll(entry.Path + ".previous")
		}
	}
}

func extractZip(data []byte, dest string) error {
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	if len(z.File) > 20000 {
		return fmt.Errorf("too many archive entries")
	}
	var total uint64
	const maxTotal uint64 = 256 << 20
	for _, f := range z.File {
		clean := path.Clean(f.Name)
		if strings.Contains(f.Name, "\\") || strings.Contains(f.Name, ":") || strings.HasPrefix(clean, "/") || clean == ".." || strings.HasPrefix(clean, "../") || f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("unsafe archive path %q", f.Name)
		}
		if f.UncompressedSize64 > maxTotal-total {
			return fmt.Errorf("unpacked archive exceeds 256 MiB")
		}
		target := filepath.Join(dest, filepath.FromSlash(clean))
		if f.FileInfo().IsDir() {
			if err = os.MkdirAll(target, 0700); err != nil {
				return err
			}
			continue
		}
		if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		input, err := f.Open()
		if err != nil {
			return err
		}
		output, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			input.Close()
			return err
		}
		limit := int64(f.UncompressedSize64) + 1
		if uint64(limit) > maxTotal-total+1 {
			limit = int64(maxTotal-total) + 1
		}
		written, copyErr := io.Copy(output, io.LimitReader(input, limit))
		input.Close()
		closeErr := output.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		if uint64(written) > f.UncompressedSize64 {
			return fmt.Errorf("archive entry %q exceeds declared size", f.Name)
		}
		if uint64(written) > maxTotal-total {
			return fmt.Errorf("unpacked archive exceeds 256 MiB")
		}
		total += uint64(written)
	}
	return nil
}
