/*
 * SPDX-License-Identifier: GPL-3.0
 * Plexcord Installer, a cross platform gui/cli app for installing Plexcord
 * Copyright (c) 2026 Vendicated and Vencord contributors
 * Copyright (c) 2025 MutanPlex
 */

package installer

import (
	"errors"
	"os"
	path "path/filepath"
	"plexcordinstaller/log"
	"strings"
)

type RunningDiscord struct {
	pid     int
	pids    []int
	exe     string
	args    []string
	flatpak string
}

func resolvePath(p string) string {
	cleaned := path.Clean(p)
	if resolved, err := path.EvalSymlinks(cleaned); err == nil {
		return path.Clean(resolved)
	}
	return cleaned
}

func isPathWithinDir(target, dir string, caseInsensitive bool) bool {
	if target == "" || dir == "" {
		return false
	}

	t := path.Clean(target)
	d := path.Clean(dir)
	if caseInsensitive {
		t = strings.ToLower(t)
		d = strings.ToLower(d)
	}
	if t == d {
		return true
	}

	sep := string(os.PathSeparator)
	if !strings.HasSuffix(d, sep) {
		d += sep
	}
	return strings.HasPrefix(t, d)
}

func isElectronHelperArgv(args []string) bool {
	for _, arg := range args {
		if strings.HasPrefix(arg, "--type=") || arg == "--type" {
			return true
		}
	}
	return false
}

func isIgnoredHelperBinary(exePath string) bool {
	switch strings.ToLower(path.Base(exePath)) {
	case "update.exe", "squirrel.exe", "crashpad_handler", "crashpad_handler.exe", "chrome_crashpad_handler", "chrome-sandbox":
		return true
	}
	return false
}

func getFlatpakAppId(p string) string {
	for segment := range strings.SplitSeq(path.ToSlash(p), "/") {
		if strings.HasPrefix(segment, "com.discordapp.") {
			return segment
		}
	}
	return ""
}

func (di *DiscordInstall) FindRunning() *RunningDiscord {
	return di.findRunningInstance()
}

func (di *DiscordInstall) ClearPendingRelaunch() {
	di.relaunchInfo = nil
}

func (di *DiscordInstall) relaunchInstance(info *RunningDiscord) error {
	if di.switchedFromPhoenix {
		return di.Launch()
	}
	return launchDetached(di, info)
}

func (di *DiscordInstall) RelaunchKilled() (bool, error) {
	info := di.relaunchInfo
	di.relaunchInfo = nil
	if info == nil || (info.exe == "" && info.flatpak == "") {
		return false, nil
	}
	return true, di.relaunchInstance(info)
}

func (di *DiscordInstall) Relaunch(fallback *RunningDiscord) error {
	info := di.findRunningInstance()
	if info != nil {
		if err := killRunningInstance(di, info); err != nil {
			return err
		}
		if info.exe != "" || info.flatpak != "" {
			return di.relaunchInstance(info)
		}
	}

	if fallback != nil && (fallback.exe != "" || fallback.flatpak != "") {
		return di.relaunchInstance(fallback)
	}

	return errors.New("Could not find a running Discord process to relaunch")
}

// relaunchStopped reopens the Discords closed to replace desktop.asar.
// The one being patched is handed over to target, so its caller decides when to relaunch it.
func (d *Download) relaunchStopped(target *DiscordInstall) {
	for _, di := range d.stopped {
		if di.Path == target.Path {
			if target.relaunchInfo == nil {
				target.relaunchInfo = di.relaunchInfo
			}
			continue
		}
		if _, err := di.RelaunchKilled(); err != nil {
			log.Process.Warn("Failed to relaunch", di.Path, err)
		}
	}
	d.stopped = nil
}
