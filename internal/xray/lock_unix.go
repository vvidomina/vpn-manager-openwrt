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
// The descriptor keeps FD_CLOEXEC cleared so it survives execve and the child
// holds the lock for its whole lifetime; the kernel releases it when the last
// descriptor is closed. A consequence of the cleared flag is that any child the
// daemon forks inherits the descriptor; vpnmand forks only the Xray child, and
// a lost descriptor never releases the lock while another holder exists.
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
	if err := clearCloseOnExec(f); err != nil {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
		return nil, vmerrors.Wrap(vmerrors.CodeInternal, "xray.lock", err)
	}
	return f, nil
}

// clearCloseOnExec removes FD_CLOEXEC from the descriptor. The lock must not be
// dropped by execve: the singleton is enforced by the kernel, not by a PID file.
func clearCloseOnExec(f *os.File) error {
	raw, err := f.SyscallConn()
	if err != nil {
		return err
	}
	var errno syscall.Errno
	if cerr := raw.Control(func(fd uintptr) {
		_, _, errno = syscall.Syscall(syscall.SYS_FCNTL, fd, syscall.F_SETFD, 0)
	}); cerr != nil {
		return cerr
	}
	if errno != 0 {
		return errno
	}
	return nil
}
