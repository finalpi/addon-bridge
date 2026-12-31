package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"
)

var appVersion = "dev"

const selfRepo = "finalpi/addon-bridge"

type SelfUpdate struct {
	CurrentVersion string    `json:"currentVersion"`
	LatestVersion  string    `json:"latestVersion,omitempty"`
	Available      bool      `json:"available"`
	ReleaseURL     string    `json:"releaseUrl,omitempty"`
	DownloadURL    string    `json:"downloadUrl,omitempty"`
	DownloadName   string    `json:"downloadName,omitempty"`
	CheckedAt      time.Time `json:"checkedAt,omitempty"`
	ETag           string    `json:"etag,omitempty"`
	Error          string    `json:"error,omitempty"`
}

func parseSemver(v string) ([3]int, string, bool) {
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(v, "v"), "V"))
	if s == "" {
		return [3]int{}, "", false
	}
	pre := ""
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		s = s[:idx]
	}
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return [3]int{}, "", false
	}
	var nums [3]int
	for i := 0; i < len(parts); i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return [3]int{}, "", false
		}
		nums[i] = n
	}
	return nums, pre, true
}

func isNewerVersion(current, latest string) bool {
	curNums, curPre, curOK := parseSemver(current)
	latNums, latPre, latOK := parseSemver(latest)
	if !curOK || !latOK {
		return false
	}
	for i := 0; i < 3; i++ {
		if latNums[i] != curNums[i] {
			return latNums[i] > curNums[i]
		}
	}
	if curPre != "" && latPre == "" {
		return true
	}
	return false
}

func selectSelfUpdateAsset(assets []ReleaseAsset, goos, goarch string) (string, string) {
	var preferred []string
	switch goos {
	case "windows":
		preferred = []string{
			"addonbridge-setup-windows-" + goarch + ".exe",
			"addonbridge-windows-" + goarch + ".zip",
		}
	case "darwin":
		preferred = []string{
			"addonbridge-darwin-" + goarch + ".dmg",
			"addonbridge-darwin-" + goarch + ".tar.gz",
		}
	default:
		preferred = []string{
			"addonbridge-" + goos + "-" + goarch + ".tar.gz",
		}
	}
	for _, want := range preferred {
		for _, item := range assets {
			if strings.EqualFold(item.Name, want) {
				return item.Name, item.URL
			}
		}
	}
	return "", ""
}

func allowedSelfUpdateURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != "github.com" {
		return false
	}
	return strings.HasPrefix(u.Path, "/"+selfRepo+"/releases")
}

func (a *App) checkSelfUpdate(force bool) (SelfUpdate, error) {
	var prev SelfUpdate
	if a.State.SelfUpdate != nil {
		prev = *a.State.SelfUpdate
	}
	headers := map[string]string{}
	if !force && prev.ETag != "" && prev.LatestVersion != "" {
		headers["If-None-Match"] = prev.ETag
	}
	data, respHeaders, status, err := a.doRequest("GET", githubAPI+"/repos/"+selfRepo+"/releases/latest", nil, true, headers)
	if err != nil {
		result := SelfUpdate{
			CurrentVersion: appVersion,
			LatestVersion:  prev.LatestVersion,
			Available:      isNewerVersion(appVersion, prev.LatestVersion),
			ReleaseURL:     prev.ReleaseURL,
			DownloadURL:    prev.DownloadURL,
			DownloadName:   prev.DownloadName,
			CheckedAt:      time.Now(),
			ETag:           prev.ETag,
			Error:          err.Error(),
		}
		a.State.SelfUpdate = &result
		return result, err
	}
	if status == http.StatusNotModified {
		prev.CurrentVersion = appVersion
		prev.Available = isNewerVersion(appVersion, prev.LatestVersion)
		prev.CheckedAt = time.Now()
		prev.Error = ""
		a.State.SelfUpdate = &prev
		return prev, nil
	}
	var r release
	if err = json.Unmarshal(data, &r); err != nil {
		return prev, err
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
	dlName, dlURL := selectSelfUpdateAsset(assets, runtime.GOOS, runtime.GOARCH)
	etag := ""
	if respHeaders != nil {
		etag = respHeaders.Get("ETag")
	}
	result := SelfUpdate{
		CurrentVersion: appVersion,
		LatestVersion:  r.Tag,
		Available:      isNewerVersion(appVersion, r.Tag),
		ReleaseURL:     "https://github.com/" + selfRepo + "/releases/tag/" + r.Tag,
		DownloadURL:    dlURL,
		DownloadName:   dlName,
		CheckedAt:      time.Now(),
		ETag:           etag,
	}
	a.State.SelfUpdate = &result
	return result, nil
}
