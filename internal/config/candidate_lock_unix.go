//go:build unix

package config

import (
	"os"
	"syscall"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// acquireCandidateLock opens the dedicated candidate lock file inside the
// persistent root and takes a blocking exclusive kernel lock (flock(2),
// LOCK_EX). The descriptor is close-on-exec, the final path component is never
// followed as a symlink, and the file is never replaced, so every process locks
// the same inode. The kernel releases the lock when the process exits or is
// killed; no stale-lock cleanup exists. The critical section contains only
// bounded local file work (settings/candidate read, validation, revision,
// atomic candidate write) and never network work.
func acquireCandidateLock(path string) (func(), error) {
	f, err := os.OpenFile(path,
		os.O_RDWR|os.O_CREATE|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		if os.IsPermission(err) {
			return nil, vmerrors.Wrap(vmerrors.CodeForbidden, "candidate.lock", err)
		}
		return nil, vmerrors.Wrap(vmerrors.CodeStorage, "candidate.lock", err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, vmerrors.Wrap(vmerrors.CodeStorage, "candidate.lock", err)
	}
	if !info.Mode().IsRegular() {
		_ = f.Close()
		return nil, vmerrors.New(vmerrors.CodeStorage, "candidate.lock",
			"candidate lock path is not a regular file")
	}
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return nil, vmerrors.Wrap(vmerrors.CodeStorage, "candidate.lock", err)
	}
	for {
		err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
		if err == syscall.EINTR {
			continue
		}
		break
	}
	if err != nil {
		_ = f.Close()
		return nil, vmerrors.Wrap(vmerrors.CodeStorage, "candidate.lock", err)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
