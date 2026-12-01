//go:build windows

package storage

import (
	"errors"
	"os"
	"syscall"
)

// errDiskFull is ERROR_DISK_FULL; Windows has no ENOSPC.
var errDiskFull = syscall.Errno(112)

// errWriteProtect is ERROR_WRITE_PROTECT.
var errWriteProtect = syscall.Errno(19)

// syncDirectory is a no-op on Windows: the platform has no directory fsync and
// the rename is made durable by the filesystem itself.
func syncDirectory(dir string) error { return nil }

// openNoFollow opens the file for reading. Windows has no O_NOFOLLOW; the
// caller already rejected a symbolic link with Lstat.
func openNoFollow(path string) (*os.File, error) { return os.Open(path) }

func isNoSpace(err error) bool { return errors.Is(err, errDiskFull) }

func isReadOnly(err error) bool { return errors.Is(err, errWriteProtect) }

// testErrNoSpace returns the Windows "disk full" error for unit tests.
func testErrNoSpace() error { return errDiskFull }

// testErrReadOnly returns the Windows "write protected" error for unit tests.
func testErrReadOnly() error { return errWriteProtect }
