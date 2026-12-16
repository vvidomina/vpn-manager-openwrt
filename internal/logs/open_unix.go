//go:build !windows

package logs

import (
	"os"
	"syscall"
)

// openNoFollow opens a regular file read-only without following a final
// symlink. O_CLOEXEC prevents leaking the descriptor to Xray; O_NONBLOCK
// prevents a swapped-in FIFO from blocking the management API before the
// regular-file check.
func openNoFollow(path string) (*os.File, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_CLOEXEC|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(fd), path), nil
}
