//go:build !unix

package config

// acquireCandidateLock is a no-op on non-Unix hosts. The product target is
// Linux, where the kernel flock implementation above is always used; Windows is
// only a development host and its tests cannot exercise Linux flock. The
// in-process mutex still serializes components inside one process there.
func acquireCandidateLock(path string) (func(), error) {
	return func() {}, nil
}
