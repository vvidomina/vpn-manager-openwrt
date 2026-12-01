//go:build !windows

package storage

import (
	"errors"
	"os"
	"syscall"
)

// syncDirectory flushes a directory entry so a rename survives a crash.
func syncDirectory(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	err = d.Sync()
	closeErr := d.Close()
	if err != nil {
		return err
	}
	return closeErr
}

// openNoFollow opens a file read-only and refuses to follow a final symlink.
func openNoFollow(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
}

func isNoSpace(err error) bool { return errors.Is(err, syscall.ENOSPC) }

func isReadOnly(err error) bool { return errors.Is(err, syscall.EROFS) }

// testErrNoSpace returns the platform "disk full" error for unit tests.
func testErrNoSpace() error { return syscall.ENOSPC }

// testErrReadOnly returns the platform "read-only filesystem" error for unit
// tests.
func testErrReadOnly() error { return syscall.EROFS }
