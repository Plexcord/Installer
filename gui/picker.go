//go:build !cli

package gui

import (
	"errors"
	"os/exec"
	"runtime"
	"strings"
)

// pickDiscordLocation opens the system's own picker instead of bundling a dialog library.
// It blocks until the user closes the dialog and returns "" if they cancelled.
func pickDiscordLocation() (string, error) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("powershell", "-NoProfile", "-STA", "-Command",
			"Add-Type -AssemblyName System.Windows.Forms;"+
				"$d = New-Object System.Windows.Forms.FolderBrowserDialog;"+
				"$d.Description = 'Select the Discord install folder';"+
				"$owner = New-Object System.Windows.Forms.Form -Property @{TopMost = $true};"+
				"if ($d.ShowDialog($owner) -eq 'OK') { $d.SelectedPath }")
		hideConsole(cmd)
	case "darwin":
		cmd = exec.Command("osascript", "-e", `POSIX path of (choose application with prompt "Select Discord" as alias)`)
	default:
		if _, err := exec.LookPath("zenity"); err != nil {
			return "", errors.New("No folder picker found. Install zenity or type the location instead.")
		}
		cmd = exec.Command("zenity", "--file-selection", "--directory", "--title=Select the Discord install folder")
	}

	out, err := cmd.Output()
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return "", nil // cancelled
	}
	if err != nil {
		return "", err
	}
	return strings.TrimRight(strings.TrimSpace(string(out)), `/\`), nil
}
