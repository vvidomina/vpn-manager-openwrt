//go:build windows

package xray

import (
	"os"
	"os/exec"
)

func setProcessAttrs(*exec.Cmd) {}

func terminateSignal() os.Signal { return os.Kill }
