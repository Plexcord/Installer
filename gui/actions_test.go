//go:build !cli

package gui

import (
	"plexcordinstaller/installer"
	"testing"
)

func TestSetInstallsKeepsSelection(t *testing.T) {
	stable := &installer.DiscordInstall{Path: "/a", Branch: "stable"}
	ptb := &installer.DiscordInstall{Path: "/b", Branch: "ptb"}
	setInstalls([]*installer.DiscordInstall{stable, ptb}, nil)
	radioIdx = 1

	// rescan returns new objects in a different order
	ptb2 := &installer.DiscordInstall{Path: "/b", Branch: "ptb"}
	stable2 := &installer.DiscordInstall{Path: "/a", Branch: "stable"}
	setInstalls([]*installer.DiscordInstall{ptb2, stable2}, map[string]string{"/b": "broken"})
	if radioIdx != 0 || customChoiceIdx != 2 || installIssues["/b"] != "broken" {
		t.Fatalf("radioIdx=%d customChoiceIdx=%d", radioIdx, customChoiceIdx)
	}

	// custom location stays selected
	radioIdx = customChoiceIdx
	setInstalls([]*installer.DiscordInstall{stable2}, nil)
	if radioIdx != 1 {
		t.Fatalf("custom: radioIdx=%d", radioIdx)
	}
}
