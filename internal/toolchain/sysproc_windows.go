//go:build windows

package toolchain

import (
	"os/exec"
	"syscall"
)

// configureProcAttr hides the console window spawned by subprocesses.
func configureProcAttr(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
}
