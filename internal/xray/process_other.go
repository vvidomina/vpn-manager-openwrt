//go:build !linux && !windows

package xray

import (
	"os"
	"os/exec"
)

func setProcessAttrs(*exec.Cmd) {}

func terminateSignal() os.Signal { return os.Interrupt }
