package main

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"golang.org/x/crypto/pbkdf2"
)

type Envelope struct {
	Schema      int    `json:"schema"`
	Compression string `json:"compression,omitempty"`
	Salt        string `json:"salt"`
	Nonce       string `json:"nonce"`
	Data        string `json:"data"`
}
type Snapshot struct {
	Schema  int               `json:"schema"`
	Records map[string]Record `json:"records"`
}

func seal(value any, password string) (string, error) {
	if len(password) < 12 {
		return "", fmt.Errorf("ADDONBRIDGE_PASSWORD must contain at least 12 characters")
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	payload := raw
	compression := ""
	var compressed bytes.Buffer
	gz := gzip.NewWriter(&compressed)
	if _, err := gz.Write(raw); err == nil && gz.Close() == nil && compressed.Len() < len(raw) {
		payload = compressed.Bytes()
		compression = "gzip"
	}
	salt := make([]byte, 16)
	nonce := make([]byte, 12)
	if _, err = rand.Read(salt); err != nil {
		return "", err
	}
	if _, err = rand.Read(nonce); err != nil {
		return "", err
	}
	key := pbkdf2.Key([]byte(password), salt, 600000, 32, sha256.New)
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	encode := base64.StdEncoding.EncodeToString
	encrypted := gcm.Seal(nil, nonce, payload, []byte(syncDomain))
	data, err := json.Marshal(Envelope{
		Schema:      1,
		Compression: compression,
		Salt:        encode(salt),
		Nonce:       encode(nonce),
		Data:        encode(encrypted),
	})
	return string(data), err
}
func unseal(data, password string) (Snapshot, error) {
	var e Envelope
	var s Snapshot
	if err := json.Unmarshal([]byte(data), &e); err != nil {
		return s, err
	}
	if e.Schema != 1 {
		return s, fmt.Errorf("unsupported encryption schema")
	}
	salt, err := base64.StdEncoding.DecodeString(e.Salt)
	if err != nil || len(salt) != 16 {
		return s, fmt.Errorf("invalid salt")
	}
	nonce, err := base64.StdEncoding.DecodeString(e.Nonce)
	if err != nil || len(nonce) != 12 {
		return s, fmt.Errorf("invalid nonce")
	}
	ciphertext, err := base64.StdEncoding.DecodeString(e.Data)
	if err != nil {
		return s, err
	}
	key := pbkdf2.Key([]byte(password), salt, 600000, 32, sha256.New)
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	raw, err := gcm.Open(nil, nonce, ciphertext, []byte(syncDomain))
	if err != nil {
		return s, fmt.Errorf("Gist decryption failed: password mismatch or damaged data")
	}
	switch e.Compression {
	case "":
	case "gzip":
		gz, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return s, fmt.Errorf("Gist decompression failed: %w", err)
		}
		decompressed, err := io.ReadAll(io.LimitReader(gz, 16<<20))
		closeErr := gz.Close()
		if err != nil {
			return s, fmt.Errorf("Gist decompression failed: %w", err)
		}
		if closeErr != nil {
			return s, fmt.Errorf("Gist decompression failed: %w", closeErr)
		}
		if len(decompressed) >= 16<<20 {
			return s, fmt.Errorf("decompressed Gist snapshot exceeds limit")
		}
		raw = decompressed
	default:
		return s, fmt.Errorf("unsupported compression %q", e.Compression)
	}
	if err = json.Unmarshal(raw, &s); err != nil {
		return s, err
	}
	if s.Schema != 1 || s.Records == nil {
		return s, fmt.Errorf("invalid sync snapshot")
	}
	return s, nil
}
func allowedGistRawURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	if u.Scheme == "https" && (u.Host == "gist.githubusercontent.com" || u.Host == "gist.github.com") {
		return true
	}
	apiURL, err := url.Parse(githubAPI)
	return err == nil && u.Scheme == apiURL.Scheme && u.Host == apiURL.Host
}
func contentFingerprint(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}
func (a *App) pull() error {
	if a.Config.Gist == "" {
		return nil
	}
	if a.token() == "" {
		return fmt.Errorf("set ADDONBRIDGE_GITHUB_TOKEN for Gist sync")
	}
	data, err := a.request("GET", githubAPI+"/gists/"+a.Config.Gist, nil, true)
	if err != nil {
		return err
	}
	var gist struct {
		Files map[string]struct {
			Content   string `json:"content"`
			Truncated bool   `json:"truncated"`
			RawURL    string `json:"raw_url"`
		} `json:"files"`
	}
	if err = json.Unmarshal(data, &gist); err != nil {
		return err
	}
	ownFile := syncFilePrefix + a.Config.Device + ".json"
	if _, ok := gist.Files[ownFile]; !ok {
		a.State.UploadedHash = ""
	}
	if a.State.GistFileHashes == nil || a.State.GistFileHashes["_gist"] != a.Config.Gist {
		a.State.GistFileHashes = map[string]string{"_gist": a.Config.Gist}
	}
	// Validate all changed files before modifying local state.
	snapshots := []Snapshot{}
	newHashes := map[string]string{"_gist": a.Config.Gist}
	remoteLive := map[string]bool{}
	fullScan := true
	for name, file := range gist.Files {
		if !strings.HasPrefix(name, syncFilePrefix) || !strings.HasSuffix(name, ".json") {
			continue
		}
		content := file.Content
		if file.Truncated {
			if file.RawURL == "" || !allowedGistRawURL(file.RawURL) {
				return fmt.Errorf("Gist file too large and raw_url unavailable: %s", name)
			}
			rawBytes, err := a.request("GET", file.RawURL, nil, true)
			if err != nil {
				return fmt.Errorf("download truncated Gist file %s: %w", name, err)
			}
			content = string(rawBytes)
		}
		hash := contentFingerprint(content)
		newHashes[name] = hash
		if a.State.GistFileHashes[name] == hash && len(a.State.Records) > 0 {
			fullScan = false
			continue
		}
		snapshot, err := unseal(content, a.secret())
		if err != nil {
			return err
		}
		if name != ownFile {
			for k, r := range snapshot.Records {
				if !r.Deleted {
					remoteLive[k] = true
				}
			}
		}
		snapshots = append(snapshots, snapshot)
	}
	for _, s := range snapshots {
		if err = a.merge(s.Records); err != nil {
			return err
		}
	}
	a.State.GistFileHashes = newHashes
	if fullScan {
		a.pruneTombstones(remoteLive, 30*24*time.Hour)
	}
	return nil
}
func (a *App) push() error {
	if a.Config.Gist == "" {
		return nil
	}
	plain, err := json.Marshal(a.State.Records)
	if err != nil {
		return err
	}
	hash := sha256.Sum256(append([]byte(a.Config.Gist), plain...))
	fingerprint := hex.EncodeToString(hash[:])
	if fingerprint == a.State.UploadedHash {
		return nil
	}
	encrypted, err := seal(Snapshot{1, a.State.Records}, a.secret())
	if err != nil {
		return err
	}
	if len(encrypted) > 900000 {
		return fmt.Errorf("encrypted settings exceed Gist file limit; reduce selected settings")
	}
	name := syncFilePrefix + a.Config.Device + ".json"
	_, err = a.request("PATCH", githubAPI+"/gists/"+a.Config.Gist, map[string]any{"files": map[string]any{name: map[string]string{"content": encrypted}}}, true)
	if err != nil {
		return err
	}
	a.State.UploadedHash = fingerprint
	if a.State.GistFileHashes == nil || a.State.GistFileHashes["_gist"] != a.Config.Gist {
		a.State.GistFileHashes = map[string]string{"_gist": a.Config.Gist}
	}
	a.State.GistFileHashes[name] = contentFingerprint(encrypted)
	return a.save()
}
