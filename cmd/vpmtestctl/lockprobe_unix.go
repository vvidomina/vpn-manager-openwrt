//go:build unix

package main

import (
	"os"
	"syscall"
)

// acquireProbeLock takes an independent non-blocking exclusive flock on the
// given file. It is not the manager's lock function and shares no state with
// it: the probe must answer whether some other process holds the lock.
func acquireProbeLock(path string) (func(), error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}
