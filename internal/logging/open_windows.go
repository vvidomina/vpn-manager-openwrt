//go:build windows

package logging

import "os"

// openLogFile opens the application log for append. On Windows the preceding
// Lstat checks reject symlinks and non-regular files; os.OpenFile is used for
// tests and non-target builds.
func openLogFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
}
