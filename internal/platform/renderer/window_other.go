//go:build !windows

package renderer

import "os/exec"

func hideWindow(command *exec.Cmd) {}
