//go:build windows

package storage

import "os"

func ownedByRoot(os.FileInfo) bool { return true }
