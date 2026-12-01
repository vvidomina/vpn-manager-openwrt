//go:build !windows

package storage

import "os"

func rootOwnerRequired() bool { return os.Geteuid() == 0 }
