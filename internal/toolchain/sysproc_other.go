//go:build !windows

package toolchain

import "os/exec"

func configureProcAttr(cmd *exec.Cmd) {}
