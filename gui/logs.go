//go:build !cli

package gui

import (
	"plexcordinstaller/log"
	"strings"

	g "github.com/AllenDang/giu"
	"github.com/go-gl/glfw/v3.3/glfw"
)

var (
	logCategories = []string{"All categories", string(log.App), string(log.Scan), string(log.Files), string(log.Updates), string(log.Patch), string(log.Process)}
	logCategory   int32
	logShowDebug  bool
	logsCopied    bool
)

func visibleLogs() []string {
	var lines []string
	for _, entry := range log.Since(0) {
		if !logShowDebug && entry.Level < log.Info {
			continue
		}
		if logCategory > 0 && string(entry.Category) != logCategories[logCategory] {
			continue
		}
		lines = append(lines, entry.String())
	}
	return lines
}

func openLogs() {
	logsCopied = false
	g.OpenPopup("#logs")
}

func LogsModal() g.Widget {
	lines := visibleLogs()
	wi, hi := win.GetSize()
	w, h := float32(wi)-160, float32(hi)-200

	return g.Style().
		SetStyle(g.StyleVarWindowPadding, 24, 24).
		SetStyleFloat(g.StyleVarWindowRounding, 12).
		SetColor(g.StyleColorPopupBg, Surface).
		To(
			g.PopupModal("#logs").
				Flags(g.WindowFlagsNoTitleBar|g.WindowFlagsAlwaysAutoResize).
				Layout(
					g.Style().SetFontSize(24).To(g.Label("Session logs")),
					g.Style().SetStyle(g.StyleVarFramePadding, 12, 6).To(
						g.Row(
							g.Combo("##category", logCategories[logCategory], logCategories, &logCategory).Size(200),
							g.Checkbox("Show debug", &logShowDebug),
							g.Button(ternary(logsCopied, "Copied to clipboard", "Copy logs")).OnClick(func() {
								var keep []string
								for _, line := range lines {
									// relaunch lines carry Discord's launch arguments
									if !strings.Contains(line, "with args") {
										keep = append(keep, line)
									}
								}
								glfw.SetClipboardString(redact(strings.Join(keep, "\n")))
								logsCopied = true
							}),
							Tooltip("Copy the visible logs with usernames hidden"),
							g.Button("Close").OnClick(g.CloseCurrentPopup),
						),
					),
					g.Style().SetColor(g.StyleColorChildBg, Field).SetStyle(g.StyleVarWindowPadding, 12, 10).To(
						g.Child().Size(w, h).Flags(g.WindowFlagsAlwaysUseWindowPadding).Layout(
							g.Style().SetFontSize(15).SetColor(g.StyleColorText, Muted).To(
								&CondWidget{len(lines) == 0, func() g.Widget {
									return g.Label("No matching log entries.")
								}, func() g.Widget {
									return g.Label(strings.Join(lines, "\n"))
								}},
							),
						),
					),
				),
		)
}
