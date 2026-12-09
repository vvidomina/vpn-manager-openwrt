//go:build unix

package subscriptions

import (
	"os"
	"syscall"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// acquireFileLock takes a non-blocking exclusive lock shared by the daemon and
// the one-shot auto-update process. A held lock is reported as busy; the lock
// is never waited for and never broken.
func acquireFileLock(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, vmerrors.Wrap(vmerrors.CodeStorage, "subscriptions.lock", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, vmerrors.New(vmerrors.CodeBusy, "subscriptions.lock",
			"another subscription operation is in progress")
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
