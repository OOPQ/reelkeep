//go:build !windows

package dedupe

import "os/exec"

func hideWindow(cmd *exec.Cmd) {}
