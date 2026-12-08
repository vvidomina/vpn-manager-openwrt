//go:build !unix

package main

import "errors"

// acquireProbeLock is unavailable off unix. The router and the WSL2 build host
// are unix, so a missing probe is reported instead of simulated.
func acquireProbeLock(string) (func(), error) {
	return nil, errors.New("lockprobe is supported on unix only")
}
