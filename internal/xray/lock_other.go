//go:build !unix

package xray

import (
	"os"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// acquireLock reports that the kernel lock mechanism of the target platform is
// absent. The launcher never falls back to a PID file: without flock there is no
// provable singleton, so a start is refused instead of being approximated.
func acquireLock(path string) (*os.File, error) {
	return nil, vmerrors.New(vmerrors.CodeUnsupported, "xray.lock",
		"kernel flock is not available on this platform: "+path)
}
