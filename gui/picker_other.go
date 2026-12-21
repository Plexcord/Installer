//go:build !cli && !windows

package gui

import "os/exec"

func hideConsole(*exec.Cmd) {}
