/*
 * SPDX-License-Identifier: GPL-3.0
 * Plexcord Installer, a cross platform gui/cli app for installing Plexcord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 * Copyright (c) 2025 MutanPlex
 */

package installer

import (
	"plexcordinstaller/buildinfo"
)

const releaseUrl = "https://api.github.com/repos/MutanPlex/Plexcord/releases/latest"
const releaseUrlFallback = "https://plexcord.club/releases/plexcord"
const installerReleaseUrl = "https://api.github.com/repos/Plexcord/Installer/releases/latest"
const installerReleaseUrlFallback = "https://plexcord.club/releases/installer"

var userAgent = "PlexcordInstaller/" + buildinfo.InstallerGitHash + " (https://github.com/Plexcord/Installer)"
