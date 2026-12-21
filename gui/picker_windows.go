//go:build !cli

package gui

import (
	"os/exec"
	"syscall"
)

// the GUI has no console, so keep PowerShell from opening one
func hideConsole(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
