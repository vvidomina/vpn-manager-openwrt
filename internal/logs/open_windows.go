//go:build windows

package logs

import "os"

// openNoFollow opens a file read-only. On Windows the preceding Lstat checks
// reject symlinks and non-regular files; os.Open is used for tests.
func openNoFollow(path string) (*os.File, error) {
	return os.Open(path)
}
