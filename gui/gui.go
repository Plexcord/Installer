//go:build !cli

/*
 * SPDX-License-Identifier: GPL-3.0
 * Plexcord Installer, a cross platform gui/cli app for installing Plexcord
 * Copyright (c) 2023 Vendicated and Vencord contributors
 * Copyright (c) 2025 MutanPlex
 */

package gui

import (
	"bytes"
	_ "embed"
	"errors"
	"image"
	"image/color"
	"plexcordinstaller/buildinfo"
	"plexcordinstaller/installer"
	"plexcordinstaller/log"

	g "github.com/AllenDang/giu"
	"github.com/AllenDang/imgui-go"

	// png decoder for icon
	_ "image/png"
	"os"
	path "path/filepath"
	"runtime"
	"strconv"
	"strings"
)

var (
	discords        []any
	radioIdx        int
	customChoiceIdx int

	githubError error

	customDir              string
	autoCompleteDir        string
	autoCompleteFile       string
	autoCompleteCandidates []string
	autoCompleteIdx        int
	lastAutoComplete       string
	didAutoComplete        bool

	modalId      = 0
	modalIsError bool
	modalTitle   = "Oh No :("
	modalMessage = "You should never see this"

	acceptedOpenAsar   bool
	showedUpdatePrompt bool

	win  *g.MasterWindow
	logo image.Image
)

//go:embed icon.png
var iconBytes []byte

func ternary[T any](b bool, ifTrue, ifFalse T) T {
	if b {
		return ifTrue
	}
	return ifFalse
}

func Run() {
	githubDone := installer.InitGithubDownloader()
	applyScan(scanInstalls())
	radioIdx = 0

	go func() {
		githubError = <-githubDone
		g.Update()
	}()

	go func() {
		<-installer.SelfUpdateCheckDoneChan
		g.Update()
	}()

	win = g.NewMasterWindow("Plexcord Installer", 1200, 800, 0)
	icon, _, err := image.Decode(bytes.NewReader(iconBytes))
	if err != nil {
		log.App.Warn("Failed to load application icon", err)
	} else {
		win.SetIcon([]image.Image{icon})
		logo = icon
	}

	win.SetBgColor(Bg)
	StyleTitleBar()

	win.Run(loop)
}

type CondWidget struct {
	predicate  bool
	ifWidget   func() g.Widget
	elseWidget func() g.Widget
}

func (w *CondWidget) Build() {
	if w.predicate {
		w.ifWidget().Build()
	} else if w.elseWidget != nil {
		w.elseWidget().Build()
	}
}

func getChosenInstall() *installer.DiscordInstall {
	var choice *installer.DiscordInstall
	if radioIdx == customChoiceIdx {
		choice = installer.ParseCustomInstall(customDir)
		if choice == nil {
			g.OpenPopup("#invalid-custom-location")
		}
	} else {
		choice = discords[radioIdx].(*installer.DiscordInstall)
	}
	return choice
}

func handlePatch(repair bool) {
	choice := getChosenInstall()
	if choice != nil {
		patch(choice, repair)
	}
}

func handleUnpatch() {
	choice := getChosenInstall()
	if choice != nil {
		unpatch(choice)
	}
}

func handleOpenAsar() {
	if choice := getChosenInstall(); acceptedOpenAsar || (choice != nil && choice.IsOpenAsar()) {
		handleOpenAsarConfirmed()
		return
	}

	g.OpenPopup("#openasar-confirm")
}

func handleOpenAsarConfirmed() {
	choice := getChosenInstall()
	if choice == nil {
		return
	}
	if choice.IsOpenAsar() {
		runAction("Uninstalling OpenAsar", nil, choice.UninstallOpenAsar, func(err error) {
			if err != nil {
				handleErr(choice, err, "uninstall OpenAsar from")
			} else {
				afterChange(choice, "Successfully Uninstalled OpenAsar", "Start Discord again and it should be back to stock!")
			}
		})
		return
	}
	download := installer.NewDownload()
	runAction("Installing OpenAsar", download, func() error { return choice.InstallOpenAsar(download) }, func(err error) {
		switch {
		case isCancelled(err):
		case err != nil:
			handleErr(choice, err, "install OpenAsar on")
		default:
			afterChange(choice, "Successfully Installed OpenAsar", "Start Discord and verify OpenAsar installed successfully!")
		}
	})
}

func handleErr(di *installer.DiscordInstall, err error, action string) {
	if errors.Is(err, os.ErrPermission) {
		switch runtime.GOOS {
		case "windows":
			err = errors.New("Permission denied. Make sure your Discord is fully closed (from the tray)!")
		case "darwin":
			// FIXME: This text is not selectable which is a bit mehhh
			command := "sudo chown -R \"${USER}:wheel\" " + di.Path
			err = errors.New("Permission denied. Please grant the installer Full Disk Access in the system settings (privacy & security page).\n\nIf that also doesn't work, try running the following command in your terminal:\n" + command)
		default:
			err = errors.New("Permission denied. Maybe try running me as Administrator/Root?")
		}
	}

	ShowError("Failed to "+action+" this Install", err.Error())
}

func patch(di *installer.DiscordInstall, repair bool) {
	if installer.CheckScuffedInstall() {
		g.OpenPopup("#scuffed-install")
		return
	}
	download := installer.NewDownload()
	stage := ternary(repair, "Repairing Plexcord on ", "Installing Plexcord on ") + di.DisplayName()
	runAction(stage, download, func() error { return di.Patch(download, repair) }, func(err error) {
		var downloadErr installer.DownloadError
		switch {
		case isCancelled(err):
		case errors.As(err, &downloadErr):
			ShowError("Uh Oh!", "Failed to install the latest Plexcord builds from GitHub:\n"+err.Error())
		case err != nil:
			handleErr(di, err, "patch")
		default:
			afterChange(di, "Successfully Patched", "Start Discord and verify Plexcord installed successfully by looking for its category in Discord Settings.")
		}
	})
}

func unpatch(di *installer.DiscordInstall) {
	runAction("Removing Plexcord from "+di.DisplayName(), nil, di.Unpatch, func(err error) {
		if err != nil {
			handleErr(di, err, "unpatch")
		} else {
			afterChange(di, "Successfully Unpatched", "Start Discord again, it should be back to stock!")
		}
	})
}

func onCustomInputChanged() {
	p := customDir
	if len(p) != 0 {
		// Select the custom option for people
		radioIdx = customChoiceIdx
	}

	dir := path.Dir(p)

	isNewDir := strings.HasSuffix(p, "/")
	wentUpADir := !isNewDir && dir != autoCompleteDir

	if isNewDir || wentUpADir {
		autoCompleteDir = dir
		// reset all the funnies
		autoCompleteIdx = 0
		lastAutoComplete = ""
		autoCompleteFile = ""
		autoCompleteCandidates = nil

		// Generate autocomplete items
		files, err := os.ReadDir(dir)
		if err == nil {
			for _, file := range files {
				autoCompleteCandidates = append(autoCompleteCandidates, file.Name())
			}
		}
	} else if !didAutoComplete {
		// reset auto complete and update our file
		autoCompleteFile = path.Base(p)
		lastAutoComplete = ""
	}

	if wentUpADir {
		autoCompleteFile = path.Base(p)
	}

	didAutoComplete = false
}

// returns []string as []any for giu's RangeBuilder
func makeAutoComplete() []any {
	input := strings.ToLower(autoCompleteFile)

	var candidates []any
	for _, e := range autoCompleteCandidates {
		file := strings.ToLower(e)
		if autoCompleteFile == "" || strings.HasPrefix(file, input) {
			candidates = append(candidates, e)
		}
	}
	return candidates
}

func makeRadioOnChange(i int) func() {
	return func() {
		radioIdx = i
	}
}

func Tooltip(label string) g.Widget {
	return g.Style().
		SetStyle(g.StyleVarWindowPadding, 10, 8).
		SetStyleFloat(g.StyleVarWindowRounding, 8).
		To(
			g.Tooltip(label),
		)
}

func isDynamicModal(id string) bool {
	return strings.HasPrefix(id, "#modal")
}

func InfoModal(id, title, description string) g.Widget {
	return RawInfoModal(id, title, description, false)
}

func RawInfoModal(id, title, description string, isOpenAsar bool) g.Widget {
	isDynamic := strings.HasPrefix(id, "#modal") && !strings.Contains(description, "\n")
	return g.Style().
		SetStyle(g.StyleVarWindowPadding, 30, 30).
		SetStyleFloat(g.StyleVarWindowRounding, 12).
		SetColor(g.StyleColorPopupBg, Surface).
		To(
			g.PopupModal(id).
				Flags(g.WindowFlagsNoTitleBar | ternary(isDynamic, g.WindowFlagsAlwaysAutoResize, 0)).
				Layout(
					g.Align(g.AlignCenter).To(
						g.Style().SetFontSize(24).To(
							g.Label(title),
						),
						g.Style().SetFontSize(18).To(
							g.Label(description).Wrapped(isDynamic),
						),
						&CondWidget{id == "#scuffed-install", func() g.Widget {
							return g.Column(
								g.Dummy(0, 10),
								g.Button("Take me there!").OnClick(func() {
									// this issue only exists on windows so using Windows specific path is oki
									username := os.Getenv("USERNAME")
									programData := os.Getenv("PROGRAMDATA")
									g.OpenURL("file://" + path.Join(programData, username))
								}).Size(200, 30),
							)
						}, nil},
						g.Dummy(0, 20),
						&CondWidget{isOpenAsar,
							func() g.Widget {
								return g.Row(
									g.Button("Accept").
										OnClick(func() {
											acceptedOpenAsar = true
											g.CloseCurrentPopup()
										}).
										Size(100, 30),
									g.Button("Cancel").
										OnClick(func() {
											g.CloseCurrentPopup()
										}).
										Size(100, 30),
								)
							},
							func() g.Widget {
								ok := g.Button("Ok").
									OnClick(func() {
										g.CloseCurrentPopup()
									}).
									Size(100, 30)
								if isDynamicModal(id) && modalIsError {
									return g.Row(ok, diagnosticsButton(title, description))
								}
								return ok
							},
						},
					),
				),
		)
}

func UpdateModal() g.Widget {
	return g.Style().
		SetStyle(g.StyleVarWindowPadding, 30, 30).
		SetStyleFloat(g.StyleVarWindowRounding, 12).
		SetColor(g.StyleColorPopupBg, Surface).
		To(
			g.PopupModal("#update-prompt").
				Flags(g.WindowFlagsNoTitleBar | g.WindowFlagsAlwaysAutoResize).
				Layout(
					g.Align(g.AlignCenter).To(
						g.Style().SetFontSize(24).To(
							g.Label("Your Installer is outdated!"),
						),
						g.Style().SetFontSize(18).To(
							g.Label(
								"Would you like to update now?\n\n"+
									"Once you press Update Now, the new installer will automatically be downloaded.\n"+
									"The installer will temporarily seem unresponsive. Just wait!\n"+
									"Once the update is done, the Installer will automatically reopen.\n\n"+
									"On MacOs, Auto updates are not supported, so it will instead open in browser.",
							),
						),
						g.Row(
							g.Button("Update Now").
								OnClick(func() {
									if runtime.GOOS == "darwin" {
										g.CloseCurrentPopup()
										g.OpenURL(installer.GetInstallerDownloadLink())
										return
									}

									err := installer.UpdateSelf(installer.NewDownload())
									g.CloseCurrentPopup()

									if err != nil {
										ShowError("Failed to update self!", err.Error())
									} else {
										if err = installer.RelaunchSelf(); err != nil {
											ShowError("Failed to restart self! Please do it manually.", err.Error())
										}
									}
								}).
								Size(100, 30),
							g.Button("Later").
								OnClick(func() {
									g.CloseCurrentPopup()
								}).
								Size(100, 30),
						),
					),
				),
		)
}

func ShowModal(title, desc string) {
	showModal(title, desc, false)
}

// ShowError is ShowModal with a Copy diagnostics button
func ShowError(title, desc string) {
	showModal(title, desc, true)
}

func showModal(title, desc string, isError bool) {
	modalIsError, diagnosticsCopied = isError, false
	modalTitle = title
	modalMessage = desc
	modalId++
	g.OpenPopup("#modal" + strconv.Itoa(modalId))
}

func renderInstaller() g.Widget {
	candidates := makeAutoComplete()
	wi, _ := win.GetSize()
	w := float32(wi) - 96

	var currentDiscord *installer.DiscordInstall
	if radioIdx != customChoiceIdx {
		currentDiscord = discords[radioIdx].(*installer.DiscordInstall)
	}
	var isOpenAsar = currentDiscord != nil && currentDiscord.IsOpenAsar()

	if installer.CanUpdateSelf() && !showedUpdatePrompt {
		showedUpdatePrompt = true
		g.OpenPopup("#update-prompt")
	}

	narrow := w < 760
	bw := ternary(narrow, (w-10)/2, (w-30)/4)

	busy := busyStage != ""
	// a custom location is unknown until it is parsed, so it keeps the plain Install button
	isPatched := currentDiscord != nil && currentDiscord.IsPatched
	upToDate := installer.IsDevInstall || installer.InstalledHash == installer.LatestHash
	installLabel, installTip := "Install", "Patch the selected Discord Install"
	if isPatched {
		installLabel, installTip = ternary(upToDate, "Up to date", "Update"), "Download the latest Plexcord and update this install"
	}
	btnInstall := g.Style().
		SetColor(g.StyleColorButton, Accent).
		SetColor(g.StyleColorButtonHovered, AccentHover).
		SetColor(g.StyleColorButtonActive, AccentActive).
		SetDisabled(busy || githubError != nil || installer.FilesDirErr != nil || (isPatched && upToDate)).
		To(
			g.Button(installLabel+"##install").
				OnClick(func() { handlePatch(false) }).
				Size(bw, 46),
			Tooltip(installTip),
		)
	btnRepair := g.Style().
		SetDisabled(busy || githubError != nil || installer.FilesDirErr != nil).
		To(
			g.Button("Reinstall / Repair").
				OnClick(func() { handlePatch(true) }).
				Size(bw, 46),
			Tooltip("Reinstall & Update Plexcord"),
		)
	btnUninstall := g.Style().
		SetColor(g.StyleColorButtonHovered, DiscordRed).
		SetColor(g.StyleColorButtonActive, RedActive).
		SetDisabled(busy || (currentDiscord != nil && !isPatched)).
		To(
			g.Button("Uninstall").
				OnClick(handleUnpatch).
				Size(bw, 46),
			Tooltip("Unpatch the selected Discord Install"),
		)
	btnOpenAsar := g.Style().SetDisabled(busy).To(
		g.Button(ternary(isOpenAsar, "Uninstall OpenAsar", ternary(currentDiscord != nil, "Install OpenAsar", "(Un-)Install OpenAsar"))).
			OnClick(handleOpenAsar).
			Size(bw, 46),
		Tooltip("Manage OpenAsar"),
	)

	layout := g.Layout{
		g.Dummy(0, 8),

		g.Style().SetFontSize(17).To(
			renderCard(Surface,
				"Only download Plexcord from GitHub or plexcord.club",
				"Any other site offering Plexcord is not us and may try to steal your Discord account. "+
					"If you got this installer anywhere else, close it, uninstall what you installed, run a malware scan and change your Discord password.",
				g.Dummy(0, 2),
				g.Style().SetStyle(g.StyleVarFramePadding, 12, 6).To(
					g.Row(
						g.Button("Source code on GitHub").OnClick(func() {
							g.OpenURL("https://github.com/Plexcord/Installer")
						}),
						g.Button("plexcord.club").OnClick(func() {
							g.OpenURL("https://plexcord.club")
						}),
					),
				),
			),
		),

		g.Dummy(0, 12),

		g.Row(
			g.Style().SetFontSize(24).To(
				g.Label("Select a Discord install"),
			),
			g.Style().SetStyle(g.StyleVarFramePadding, 12, 6).SetDisabled(busy).To(
				g.Button("Refresh").OnClick(refreshInstalls),
				Tooltip("Scan for Discord installs again"),
			),
		),

		renderFullDiskAccess(),

		&CondWidget{len(discords) == 0, func() g.Widget {
			s := "No Discord installs found. You first need to install Discord."
			if runtime.GOOS == "linux" {
				s += " snap is not supported."
			}
			return g.Label(s)
		}, nil},

		g.Style().SetFontSize(18).To(
			g.RangeBuilder("Discords", discords, func(i int, v any) g.Widget {
				d := v.(*installer.DiscordInstall)
				//goland:noinspection GoDeprecation
				radio := g.RadioButton(strings.Title(d.Branch), radioIdx == i).
					OnChange(makeRadioOnChange(i))
				row := g.Layout{radio, installMenu(d)}
				if issue := installIssues[d.Path]; issue != "" {
					row = append(row, g.Style().SetColor(g.StyleColorText, Warning).To(
						g.Label("Needs repair"),
						Tooltip(issue),
					))
				} else if d.IsPatched {
					row = append(row, g.Style().SetColor(g.StyleColorText, AccentText).To(
						g.Label("Plexcord installed"),
					))
				}
				if installRunning[d.Path] {
					row = append(row, g.Style().SetColor(g.StyleColorText, Muted).To(
						g.Label("Running"),
					))
				}
				return g.Row(row...)
			}),

			g.RadioButton("Custom Install Location", radioIdx == customChoiceIdx).
				OnChange(makeRadioOnChange(customChoiceIdx)),
		),

		&CondWidget{currentDiscord != nil && installIssues[currentDiscord.Path] != "", func() g.Widget {
			return g.Style().SetFontSize(17).SetColor(g.StyleColorText, Warning).To(
				g.Label(installIssues[currentDiscord.Path]).Wrapped(true),
			)
		}, nil},

		g.Dummy(0, 5),
		g.Row(g.Style().
			SetStyle(g.StyleVarFramePadding, 16, 16).
			SetFontSize(18).
			To(
				g.InputText(&customDir).Hint("The custom location").
					Size(w-150).
					Flags(g.InputTextFlagsCallbackCompletion).
					OnChange(onCustomInputChanged).
					// this library has its own autocomplete but it's broken
					Callback(
						func(data imgui.InputTextCallbackData) int32 {
							if len(candidates) == 0 {
								return 0
							}
							// just wrap around
							if autoCompleteIdx >= len(candidates) {
								autoCompleteIdx = 0
							}

							// used by change handler
							didAutoComplete = true

							start := len(customDir)
							// Delete previous auto complete
							if lastAutoComplete != "" {
								start -= len(lastAutoComplete)
								data.DeleteBytes(start, len(lastAutoComplete))
							} else if autoCompleteFile != "" { // delete partial input
								start -= len(autoCompleteFile)
								data.DeleteBytes(start, len(autoCompleteFile))
							}

							// Insert auto complete
							lastAutoComplete = candidates[autoCompleteIdx].(string)
							data.InsertBytes(start, []byte(lastAutoComplete))
							autoCompleteIdx++

							return 0
						},
					),
			),
			g.Style().SetStyle(g.StyleVarFramePadding, 16, 16).SetFontSize(18).SetDisabled(busy).To(
				g.Button("Browse...").Size(140, 0).OnClick(browseLocation),
				Tooltip("Pick the Discord install folder"),
			),
		),
		g.RangeBuilder("AutoComplete", candidates, func(i int, v any) g.Widget {
			dir := v.(string)
			return g.Label(dir)
		}),

		g.Dummy(0, 20),

		g.Style().SetFontSize(19).To(
			ternary(narrow, g.Layout{g.Row(btnInstall, btnRepair), g.Row(btnUninstall, btnOpenAsar)},
				g.Layout{g.Row(btnInstall, btnRepair, btnUninstall, btnOpenAsar)}),
		),

		renderBusy(),

		InfoModal("#scuffed-install", "Hold On!", "You have a broken Discord Install.\n"+
			"Sometimes Discord decides to install to the wrong location for some reason!\n"+
			"You need to fix this before patching, otherwise Plexcord will likely not work.\n\n"+
			"Use the below button to jump there and delete any folder called Discord or Squirrel.\n"+
			"If the folder is now empty, feel free to go back a step and delete that folder too.\n"+
			"Then see if Discord still starts. If not, reinstall it"),
		RawInfoModal("#openasar-confirm", "OpenAsar", "OpenAsar is an open-source alternative of Discord desktop's app.asar.\n"+
			"Plexcord is in no way affiliated with OpenAsar.\n"+
			"You're installing OpenAsar at your own risk. If you run into issues with OpenAsar,\n"+
			"no support will be provided, join the OpenAsar Server instead!\n\n"+
			"To install OpenAsar, press Accept and click 'Install OpenAsar' again.", true),
		InfoModal("#invalid-custom-location", "Invalid Location", "The specified location is not a valid Discord install.\nMake sure you select the base folder.\n\nHint: Discord snap is not supported. use flatpak or .deb"),
		g.Custom(func() { InfoModal("#modal"+strconv.Itoa(modalId), modalTitle, modalMessage).Build() }),

		UpdateModal(),
		g.Custom(func() { LogsModal().Build() }),
		g.Custom(func() { RelaunchModal().Build() }),
	}

	return layout
}

var cardHeights = map[string]float32{}

func renderCard(bg color.Color, title, body string, footer ...g.Widget) g.Widget {
	const pad, itemSpacing = 18, 10
	h := cardHeights[title]
	if h == 0 {
		h = 120
	}
	measure := g.Custom(func() {
		if got := imgui.CursorPosY() - itemSpacing + pad; got != cardHeights[title] {
			cardHeights[title] = got
			g.Update()
		}
	})

	return g.Style().
		SetColor(g.StyleColorChildBg, bg).
		SetStyle(g.StyleVarWindowPadding, pad, pad).
		To(
			g.Child().
				Size(g.Auto, h).
				Flags(g.WindowFlagsAlwaysUseWindowPadding | g.WindowFlagsNoScrollbar | g.WindowFlagsNoScrollWithMouse).
				Layout(append(g.Layout{
					g.Style().SetFontSize(20).To(g.Label(title)),
					g.Style().SetColor(g.StyleColorText, Muted).To(g.Label(body).Wrapped(true)),
				}, append(footer, measure)...)...),
		)
}

func loop() {
	g.PushWindowPadding(48, 40)
	g.PushStyleColor(g.StyleColorWindowBg, Bg)

	asarPath := installer.AsarPath()

	g.SingleWindow().
		RegisterKeyboardShortcuts(
			g.WindowShortcut{Key: g.KeyUp, Callback: func() {
				if radioIdx > 0 {
					radioIdx--
				}
			}},
			g.WindowShortcut{Key: g.KeyDown, Callback: func() {
				if radioIdx < customChoiceIdx {
					radioIdx++
				}
			}},
		).
		Layout(
			g.Custom(runUIQueue),
			g.Style().
				SetStyleFloat(g.StyleVarFrameRounding, 6).
				SetStyleFloat(g.StyleVarChildRounding, 8).
				SetStyleFloat(g.StyleVarPopupRounding, 10).
				SetStyleFloat(g.StyleVarGrabRounding, 6).
				SetStyleFloat(g.StyleVarScrollbarRounding, 6).
				SetStyleFloat(g.StyleVarFrameBorderSize, 0).
				SetStyleFloat(g.StyleVarChildBorderSize, 0).
				SetStyleFloat(g.StyleVarPopupBorderSize, 0).
				SetStyle(g.StyleVarItemSpacing, 10, 10).
				SetColor(g.StyleColorText, Ink).
				SetColor(g.StyleColorTextDisabled, Muted).
				SetColor(g.StyleColorChildBg, Surface).
				SetColor(g.StyleColorPopupBg, Surface).
				SetColor(g.StyleColorFrameBg, Field).
				SetColor(g.StyleColorFrameBgHovered, Surface).
				SetColor(g.StyleColorFrameBgActive, Field).
				SetColor(g.StyleColorButton, Button).
				SetColor(g.StyleColorButtonHovered, ButtonHover).
				SetColor(g.StyleColorButtonActive, ButtonActive).
				SetColor(g.StyleColorCheckMark, Accent).
				SetColor(g.StyleColorScrollbarBg, Bg).
				SetColor(g.StyleColorScrollbarGrab, Button).
				SetColor(g.StyleColorModalWindowDimBg, color.RGBA{A: 0xA0}).
				To(
					g.Row(
						&CondWidget{logo != nil, func() g.Widget {
							return g.ImageWithRgba(logo).Size(52, 52)
						}, nil},
						g.Column(
							g.Style().SetFontSize(30).To(
								g.Label("Plexcord Installer"),
							),
							g.Style().SetFontSize(17).SetColor(g.StyleColorText, Muted).To(
								g.Label("Official installer for Plexcord, a Discord client mod"),
							),
						),
					),

					&CondWidget{githubError != nil, func() g.Widget {
						return g.Style().SetFontSize(17).To(
							renderCard(DiscordRed, "Couldn't reach GitHub",
								"Installing is turned off until the installer can check for the latest Plexcord version. "+
									"Check your internet connection and try again.\n"+githubError.Error(),
								g.Style().SetStyle(g.StyleVarFramePadding, 12, 6).To(
									g.Row(
										g.Style().SetDisabled(retryingGithub).To(
											g.Button(ternary(retryingGithub, "Retrying...", "Retry")).OnClick(retryGithub),
										),
										diagnosticsButton("Couldn't reach GitHub", githubError.Error()),
									),
								),
							),
						)
					}, nil},

					&CondWidget{installer.FilesDirErr != nil, func() g.Widget {
						return g.Style().SetFontSize(17).To(
							renderCard(DiscordRed, "Couldn't create the Plexcord data folder",
								"Installing is turned off. Resolve this error, then restart the installer.\n"+installer.FilesDirErr.Error(),
								g.Style().SetStyle(g.StyleVarFramePadding, 12, 6).To(
									diagnosticsButton("Couldn't create the Plexcord data folder", installer.FilesDirErr.Error()),
								),
							),
						)
					}, nil},

					renderInstaller(),

					// technical details last, for people who want to check them
					g.Dummy(0, 16),
					g.Style().SetFontSize(16).SetColor(g.StyleColorText, Muted).To(
						g.Label(ternary(installer.IsDevInstall, "Dev install: ", "Plexcord is downloaded from its GitHub releases to ")+asarPath).Wrapped(true),
						g.Row(
							g.Style().
								SetColor(g.StyleColorText, Ink).
								SetStyle(g.StyleVarFramePadding, 10, 4).
								To(
									g.Button("Open folder").OnClick(func() {
										g.OpenURL("file://" + path.Dir(asarPath))
									}),
									diagnosticsButton("", ""),
									g.Button("View logs").OnClick(openLogs),
									g.Button("Support").OnClick(func() { g.OpenURL(supportURL) }),
								),
							&CondWidget{!installer.IsDevInstall, func() g.Widget {
								return g.Label("Set PLEXCORD_USER_DATA_DIR to change it.")
							}, nil},
						),
						g.Row(
							g.Label("Installer "+buildinfo.InstallerTag),
							commitLink(installerRepo, buildinfo.InstallerGitHash),
							&CondWidget{installer.IsSelfOutdated, func() g.Widget {
								return g.Style().SetColor(g.StyleColorText, DiscordRed).To(
									g.Label("·  update available"),
								)
							}, nil},
							g.Label("·  Installed"),
							commitLink(plexcordRepo, installer.InstalledHash),
							&CondWidget{githubError == nil && installer.IsDevInstall, func() g.Widget {
								return g.Label("·  Dev mode, not updating")
							}, nil},
							&CondWidget{githubError == nil && !installer.IsDevInstall, func() g.Widget {
								return g.Row(g.Label("·  Latest"), commitLink(plexcordRepo, installer.LatestHash))
							}, nil},
						),
					),
				),
		)

	g.PopStyleColor()
	g.PopStyle()
}
