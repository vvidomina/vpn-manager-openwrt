//go:build unix

package xray

import (
	"os"
	"syscall"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// acquireLock opens the lock file and takes a non-blocking exclusive kernel
// lock (document 52 section 8.2 step 1). A held lock is refused with
// VM_ERR_CONFLICT: the holder is neither adopted nor terminated, because the
// launcher cannot prove it is the managed Xray with the expected configuration.
//
// The descriptor keeps FD_CLOEXEC set (Go's default for os.OpenFile). The single
// Xray child receives the lock through exec.Cmd.ExtraFiles, which maps it to
// the child descriptor independently of the parent flag. Any other child the
// daemon executes (nft, ip, `xray run -test`) therefore never inherits the
// lock, so it cannot keep the singleton held after the managed child exits.
// The kernel releases the lock when the child closes its last descriptor.
func acquireLock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		if os.IsPermission(err) {
			return nil, vmerrors.Wrap(vmerrors.CodeForbidden, "xray.lock", err)
		}
		return nil, vmerrors.Wrap(vmerrors.CodeStorage, "xray.lock", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if err == syscall.EWOULDBLOCK || err == syscall.EAGAIN {
			return nil, vmerrors.New(vmerrors.CodeConflict, "xray.lock",
				"engine already running (lock_held): "+path+" is locked by another process")
		}
		return nil, vmerrors.Wrap(vmerrors.CodeInternal, "xray.lock", err)
	}
	return f, nil
}

// lockIsHeld reports whether the kernel currently holds the exclusive lock on
// path. The file's existence alone proves nothing. An open or flock error is
// returned to the caller, which must treat it as unverifiable, never as free.
func lockIsHeld(path string) (bool, error) {
	f, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		if err == syscall.EWOULDBLOCK || err == syscall.EAGAIN {
			return true, nil
		}
		return false, err
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false, nil
}
