//go:build !linux

package xray

import (
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// scanXrayProcesses has no /proc to inspect on this platform. A scan that cannot
// be performed is never treated as "no Xray process": the caller refuses.
func scanXrayProcesses(root, binaryPath string) ([]procInfo, error) {
	return nil, vmerrors.New(vmerrors.CodeUnsupported, "xray.proc",
		"process inspection through /proc is not available on this platform")
}

// readStartTime has no kernel start time to report without /proc.
func readStartTime(root string, pid int) uint64 { return 0 }
