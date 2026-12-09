//go:build !unix

package subscriptions

// acquireFileLock is a no-op outside Unix hosts. The target router is Linux;
// host tests on other systems do not share the store with a second process.
func acquireFileLock(path string) (func(), error) {
	return func() {}, nil
}
