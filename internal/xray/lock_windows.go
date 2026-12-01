//go:build windows

package xray

import "github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"

type FileLocker struct{}

func (FileLocker) TryLock(string) (Lock, error) {
	return nil, vmerrors.New(vmerrors.CodeUnsupported, "xray.lock", "flock не поддерживается на Windows; используйте fake locker в тестах")
}
