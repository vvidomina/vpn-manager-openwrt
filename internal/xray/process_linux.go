//go:build linux

package xray

import (
	"os"
	"os/exec"
	"syscall"
)

func setProcessAttrs(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGTERM}
}

func terminateSignal() os.Signal { return syscall.SIGTERM }
