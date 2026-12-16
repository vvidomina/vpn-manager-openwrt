//go:build !windows

package logging

import (
	"os"
	"syscall"
)

// openLogFile opens the application log for append, creating the final
// component when absent without following a final symlink. O_CLOEXEC prevents
// leaking the descriptor to Xray. The caller still checks the opened file type
// and applies mode 0600.
func openLogFile(path string) (*os.File, error) {
	fd, err := syscall.Open(path, syscall.O_WRONLY|syscall.O_APPEND|syscall.O_CREAT|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(fd), path), nil
}
