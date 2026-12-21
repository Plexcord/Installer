//go:build !cli

package gui

import (
	"context"
	"errors"
	"image/color"
	"plexcordinstaller/installer"
	"plexcordinstaller/log"
	"slices"
	"sync"

	g "github.com/AllenDang/giu"
	"github.com/go-gl/glfw/v3.3/glfw"
)

var (
	busyStage    string // non-empty while an action runs in the background
	busyDownload *installer.Download

	installIssues  = map[string]string{} // Discord path -> problem that Repair fixes
	installRunning = map[string]bool{}

	relaunchTitle   string
	relaunchTarget  *installer.DiscordInstall
	relaunchRunning *installer.RunningDiscord

	uiQueue   []func()
	uiQueueMu sync.Mutex
)

// onUI runs f on the UI thread inside the main window, where imgui popups can be opened.
func onUI(f func()) {
	uiQueueMu.Lock()
	uiQueue = append(uiQueue, f)
	uiQueueMu.Unlock()
	g.Update()
}

func runUIQueue() {
	uiQueueMu.Lock()
	queue := uiQueue
	uiQueue = nil
	uiQueueMu.Unlock()
	for _, f := range queue {
		f()
	}
	if len(queue) > 0 {
		g.Update()
	}
}

type scan struct {
	found   []*installer.DiscordInstall
	issues  map[string]string
	running map[string]bool
}

func scanInstalls() scan {
	r := scan{installer.FindDiscords(), map[string]string{}, map[string]bool{}}
	for _, d := range r.found {
		if issue := d.InstallIssue(); issue != "" {
			r.issues[d.Path] = issue
		}
		r.running[d.Path] = d.FindRunning() != nil
	}
	return r
}

func applyScan(r scan) {
	setInstalls(r.found, r.issues)
	installRunning = r.running
}

// setInstalls replaces the install list and keeps the same Discord selected if it still exists.
func setInstalls(found []*installer.DiscordInstall, issues map[string]string) {
	var selected *installer.DiscordInstall
	if radioIdx < customChoiceIdx {
		selected = discords[radioIdx].(*installer.DiscordInstall)
	}

	discords = nil
	for _, d := range found {
		discords = append(discords, d)
	}
	installIssues = issues
	customChoiceIdx = len(discords)

	radioIdx = customChoiceIdx
	if match := installer.FindMatchingInstall(found, selected); match != nil {
		radioIdx = slices.Index(found, match)
	}
}

// runAction does work off the UI thread so the window stays responsive, then rescans and calls done on the UI thread.
func runAction(stage string, download *installer.Download, work func() error, done func(error)) {
	busyStage, busyDownload = stage, download
	g.Update()
	go func() {
		err := work()
		if err != nil {
			log.App.Error(stage, "failed:", err)
		}
		result := scanInstalls()
		onUI(func() {
			busyStage, busyDownload = "", nil
			applyScan(result)
			done(err)
		})
	}()
}

func isCancelled(err error) bool {
	return errors.Is(err, context.Canceled)
}

// afterChange restarts Discord if we had to close it, or offers to restart it if it is still running.
func afterChange(di *installer.DiscordInstall, title, notRunningMessage string) {
	name := di.DisplayName()

	// Windows: patching closes Discord itself, so bring it back
	relaunched, err := di.RelaunchKilled()
	switch {
	case err != nil:
		ShowError(title, "Please start "+name+" manually.\n\n"+err.Error())
	case relaunched:
		ShowModal(title, name+" was restarted to apply the changes.")
	default:
		if running := di.FindRunning(); running != nil {
			relaunchTitle, relaunchTarget, relaunchRunning = title, di, running
			g.OpenPopup("#relaunch")
		} else {
			ShowModal(title, notRunningMessage)
		}
	}
}

func RelaunchModal() g.Widget {
	name := "Discord"
	if relaunchTarget != nil {
		name = relaunchTarget.DisplayName()
	}
	return g.Style().
		SetStyle(g.StyleVarWindowPadding, 30, 30).
		SetStyleFloat(g.StyleVarWindowRounding, 12).
		SetColor(g.StyleColorPopupBg, Surface).
		To(
			g.PopupModal("#relaunch").
				Flags(g.WindowFlagsNoTitleBar | g.WindowFlagsAlwaysAutoResize).
				Layout(
					g.Align(g.AlignCenter).To(
						g.Style().SetFontSize(24).To(
							g.Label(relaunchTitle),
						),
						g.Style().SetFontSize(18).To(
							g.Label("Restart "+name+" now to apply the changes?"),
						),
						g.Dummy(0, 20),
						g.Row(
							g.Button("Relaunch now").
								OnClick(func() {
									g.CloseCurrentPopup()
									target, running := relaunchTarget, relaunchRunning
									runAction("Restarting "+name, nil, func() error {
										return target.Relaunch(running)
									}, func(err error) {
										if err != nil {
											ShowError("Failed to relaunch Discord", "Please restart Discord manually.\n\n"+err.Error())
										}
									})
								}).
								Size(130, 30),
							g.Button("Not now").
								OnClick(func() {
									g.CloseCurrentPopup()
								}).
								Size(100, 30),
						),
					),
				),
		)
}

func renderBusy() g.Widget {
	canCancel := busyDownload != nil && busyDownload.CanCancel()
	download := busyDownload
	return &CondWidget{busyStage != "", func() g.Widget {
		return g.Style().SetFontSize(17).To(
			renderCard(Surface, busyStage+"...",
				"Please wait and keep the installer open.",
				&CondWidget{canCancel, func() g.Widget {
					return g.Style().SetStyle(g.StyleVarFramePadding, 12, 6).To(
						g.Button("Cancel").OnClick(download.Cancel),
					)
				}, nil},
			),
		)
	}, nil}
}

var retryingGithub bool

func refreshInstalls() {
	runAction("Scanning for Discord installs", nil, func() error { return nil }, func(error) {})
}

func retryGithub() {
	retryingGithub = true
	done := installer.FetchGithubRelease()
	go func() {
		err := <-done
		onUI(func() {
			retryingGithub = false
			githubError = err
		})
	}()
}

const fullDiskAccessNotice = "macOS hides some Discord installs until the installer has Full Disk Access. " +
	"Open Full Disk Access in System Settings and add Plexcord Installer with (+). " +
	"If it is already listed, remove it (-) and add it again; just toggling the switch won't work. Then restart the installer."

func renderFullDiskAccess() g.Widget {
	return &CondWidget{installer.MacDiscordScanDenied, func() g.Widget {
		return g.Style().SetFontSize(17).To(
			renderCard(DiscordRed, "Full Disk Access needed to find all Discord installs", fullDiskAccessNotice,
				g.Style().SetStyle(g.StyleVarFramePadding, 12, 6).To(
					g.Row(
						g.Button("Open Settings").OnClick(func() {
							g.OpenURL("x-apple.systempreferences:com.apple.preference.security?Privacy_AllFiles")
						}),
						g.Button("Refresh").OnClick(refreshInstalls),
					),
				),
			),
		)
	}, nil}
}

const (
	plexcordRepo  = "https://github.com/MutanPlex/Plexcord"
	installerRepo = "https://github.com/Plexcord/Installer"
	supportURL    = "https://plexcord.club/discord"
)

// installMenu is the right-click menu of an install row
func installMenu(d *installer.DiscordInstall) g.Widget {
	return g.ContextMenu().ID("menu"+d.Path).Layout(
		g.MenuItem("Launch "+d.DisplayName()).OnClick(func() {
			go func() {
				if err := d.Launch(); err != nil {
					onUI(func() {
						ShowError("Failed to launch "+d.DisplayName(), "Please start Discord manually.\n\n"+err.Error())
					})
				}
			}()
		}),
		g.MenuItem("Open folder").OnClick(func() { g.OpenURL("file://" + d.Path) }),
		g.MenuItem("Copy path").OnClick(func() { glfw.SetClipboardString(d.Path) }),
	)
}

func browseLocation() {
	go func() {
		dir, err := pickDiscordLocation()
		onUI(func() {
			switch {
			case err != nil:
				ShowError("Failed to open the folder picker", err.Error())
			case dir != "":
				customDir = dir
				radioIdx = customChoiceIdx
			}
		})
	}()
}

// commitLink shows a commit hash that opens on GitHub when it is a real hash
func commitLink(repo, hash string) g.Widget {
	if hash == "" || hash == "None" || hash == "Unknown" {
		return g.Label(hash)
	}
	return g.Style().
		SetColor(g.StyleColorText, AccentText).
		SetColor(g.StyleColorButton, color.RGBA{}).
		SetColor(g.StyleColorButtonHovered, Field).
		SetColor(g.StyleColorButtonActive, Field).
		SetStyle(g.StyleVarFramePadding, 2, 0).
		To(
			g.Button(hash+"##"+repo).OnClick(func() { g.OpenURL(repo + "/commit/" + hash) }),
			Tooltip("Open this commit on GitHub"),
		)
}
