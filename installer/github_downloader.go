/*
 * SPDX-License-Identifier: GPL-3.0
 * Plexcord Installer, a cross platform gui/cli app for installing Plexcord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 * Copyright (c) 2025 MutanPlex
 */

package installer

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	path "path/filepath"
	"plexcordinstaller/log"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

type githubRelease struct {
	Name    string         `json:"name"`
	TagName string         `json:"tag_name"`
	Assets  []releaseAsset `json:"assets"`
}

type releaseAsset struct {
	Name        string `json:"name"`
	DownloadURL string `json:"browser_download_url"`
	Size        int64  `json:"size"`
}

var requiredBuild = "desktop.asar"

var releaseData githubRelease

var InstalledHash = "None"
var LatestHash = "Unknown"
var IsDevInstall bool

func getGithubRelease(url, fallbackUrl string) (*githubRelease, error) {
	log.Updates.Debug("Fetching", url)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		log.Updates.Error("Failed to create request:", err)
		return nil, err
	}

	req.Header.Set("User-Agent", userAgent)

	res, err := httpClient.Do(req)
	if err != nil {
		log.Updates.Error("Failed to send request:", err)
		return nil, err
	}

	defer res.Body.Close()

	if res.StatusCode >= 300 {
		isRateLimitedOrBlocked := res.StatusCode == 401 || res.StatusCode == 403 || res.StatusCode == 429
		triedFallback := url == fallbackUrl

		// GitHub has a very strict 60 req/h rate limit and some (mostly indian) isps block github for some reason.
		// If that is the case, try our fallback at https://plexcord.club/releases/project
		if isRateLimitedOrBlocked && !triedFallback {
			log.Updates.Warn("Failed to fetch", url, res.Status, "Trying fallback", fallbackUrl)
			return getGithubRelease(fallbackUrl, fallbackUrl)
		}

		err = errors.New(res.Status)
		log.Updates.Error(url, "returned", err)
		return nil, err
	}

	var data githubRelease

	if err = json.NewDecoder(res.Body).Decode(&data); err != nil {
		log.Updates.Error("Failed to decode GitHub response:", err)
		return nil, err
	}

	return &data, nil
}

func FetchGithubRelease() <-chan error {
	done := make(chan error, 1)
	go func() {
		data, err := getGithubRelease(releaseUrl, releaseUrlFallback)
		if err != nil {
			done <- err
			return
		}

		releaseData = *data

		i := strings.LastIndex(data.Name, " ") + 1
		LatestHash = data.Name[i:]
		log.Updates.Debug("Latest Plexcord build:", LatestHash, "Installed:", InstalledHash)
		done <- nil
	}()
	return done
}

func InitGithubDownloader() <-chan error {
	IsDevInstall = os.Getenv("PLEXCORD_DEV_INSTALL") == "1"
	log.Updates.Debug("Dev install:", IsDevInstall)
	if IsDevInstall {
		done := make(chan error, 1)
		done <- nil
		return done
	}

	readInstalledHash()
	return FetchGithubRelease()
}

func readInstalledHash() {
	file := patcher
	// dev installs point to a folder containing main.js
	if info, err := os.Stat(file); err == nil && info.IsDir() {
		file = path.Join(file, "main.js")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return
	}

	log.Updates.Debug("Checking the installed Plexcord build...")
	if match := regexp.MustCompile(`// Plexcord (\w+)`).FindSubmatch(b); match != nil {
		// newer builds embed the full commit hash, release names use the 7 character short one
		InstalledHash = string(match[1][:min(len(match[1]), 7)])
		log.Updates.Debug("Installed hash:", InstalledHash)
	} else {
		log.Updates.Debug("No build hash found")
	}
}

func BuildsComplete() bool {
	info, err := os.Stat(patcher)
	return err == nil && info.Mode().IsRegular() && info.Size() > 0
}

func (d *Download) installLatestBuilds() error {
	i := slices.IndexFunc(releaseData.Assets, func(a releaseAsset) bool { return a.Name == requiredBuild })
	if i == -1 {
		return fmt.Errorf("release is missing %s", requiredBuild)
	}
	asset := releaseData.Assets[i]

	stage, err := os.MkdirTemp(filesDir, ".download-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)

	log.Updates.Info("Downloading", asset.Name)
	if err := d.downloadAsset(stage, asset); err != nil {
		return fmt.Errorf("%s: %w", asset.Name, err)
	}
	if err := d.beginApply(); err != nil {
		return err
	}

	log.Updates.Info("Installing Plexcord files")
	d.stopped = append(d.stopped, releaseAsarLock()...)
	if err := replaceFile(path.Join(stage, asset.Name), patcher); err != nil {
		return err
	}
	_ = fixOwnership(patcher)
	InstalledHash = LatestHash
	return nil
}

func (d *Download) downloadAsset(stage string, asset releaseAsset) error {
	file, err := os.Create(path.Join(stage, asset.Name))
	if err != nil {
		return err
	}
	if err := d.fetch(asset.DownloadURL, file, asset.Size); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

// replaceFile moves src over dst. Windows often refuses to rename over desktop.asar even with Discord closed,
// so fall back to overwriting it in place like the old installer did.
func replaceFile(src, dst string) error {
	err := os.Rename(src, dst)
	if err == nil || runtime.GOOS != "windows" {
		return err
	}

	log.Updates.Debug("Could not replace", dst+":", err, "- overwriting it in place")
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
		return fmt.Errorf("%w\nClose Discord and any other program using it, then try again", err)
	}
	if _, err = io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
