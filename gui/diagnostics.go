//go:build !cli

package gui

import (
	"fmt"
	"os"
	"plexcordinstaller/buildinfo"
	"plexcordinstaller/installer"
	"plexcordinstaller/log"
	"regexp"
	"runtime"
	"strings"

	g "github.com/AllenDang/giu"
	"github.com/go-gl/glfw/v3.3/glfw"
)

var (
	homeUser    = regexp.MustCompile(`(?i)([/\\](?:home|users)[/\\])[^/\\:\r\n"]+`)
	queryString = regexp.MustCompile(`\?[^\s"]+`)

	diagnosticsCopied bool
)

// diagnosticsReport collects versions, the problem and the session logs, with usernames hidden.
func diagnosticsReport(title, details string) string {
	var report strings.Builder
	fmt.Fprintf(&report, "OS: %s/%s\n", runtime.GOOS, runtime.GOARCH)
	fmt.Fprintf(&report, "Installer: %s (%s)\n", buildinfo.InstallerTag, buildinfo.InstallerGitHash)
	fmt.Fprintf(&report, "Plexcord: %s (latest %s, dev %t)\n", installer.InstalledHash, installer.LatestHash, installer.IsDevInstall)
	if radioIdx < customChoiceIdx {
		d := discords[radioIdx].(*installer.DiscordInstall)
		fmt.Fprintf(&report, "%s (Flatpak: %t, patched: %t, OpenAsar: %t)\n", d.DisplayName(), d.IsFlatpak, d.IsPatched, d.IsOpenAsar())
		if issue := installIssues[d.Path]; issue != "" {
			fmt.Fprintln(&report, "Issue:", issue)
		}
	}
	if title != "" {
		fmt.Fprintln(&report, title)
	}
	if details != "" {
		fmt.Fprintln(&report, details)
	}
	fmt.Fprintln(&report)
	for _, entry := range log.Since(0) {
		// relaunch lines carry Discord's launch arguments
		if entry.Level < log.Info || strings.Contains(entry.Message, "with args") {
			continue
		}
		fmt.Fprintln(&report, entry)
	}

	return redact(report.String())
}

// redact hides usernames in paths and URL query strings before text leaves the machine
func redact(text string) string {
	text = homeUser.ReplaceAllString(text, "${1}<user>")
	if user := os.Getenv("SUDO_USER"); user != "" {
		text = strings.ReplaceAll(text, " "+user+"\n", " <user>\n")
	}
	return queryString.ReplaceAllString(text, "?<redacted>")
}

func diagnosticsButton(title, details string) g.Widget {
	return g.Style().To(
		g.Button(ternary(diagnosticsCopied, "Copied to clipboard", "Copy diagnostics")).OnClick(func() {
			glfw.SetClipboardString(diagnosticsReport(title, details))
			diagnosticsCopied = true
		}),
		Tooltip("Copy versions, the error and logs (usernames hidden) to send to support"),
	)
}
