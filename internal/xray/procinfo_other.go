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

// resolveBinary leaves the configured path unchanged without /proc.
func resolveBinary(path string) string { return path }

// readProcessStat cannot prove process identity without /proc.
func readProcessStat(root string, pid int) (procInfo, bool, error) {
	return procInfo{}, false, vmerrors.New(vmerrors.CodeUnsupported, "xray.proc",
		"process inspection through /proc is not available on this platform")
}

// processIsXray cannot prove executable identity without /proc.
func processIsXray(root string, pid int, binary string) (bool, error) {
	return false, vmerrors.New(vmerrors.CodeUnsupported, "xray.proc",
		"process inspection through /proc is not available on this platform")
}
