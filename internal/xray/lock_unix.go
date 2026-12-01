//go:build !windows

package xray

import (
	"errors"
	"fmt"
	"os"
	"syscall"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

type FileLocker struct{}

func (FileLocker) TryLock(path string) (Lock, error) {
	if err := os.MkdirAll(dirOf(path), 0o700); err != nil {
		return nil, vmerrors.Wrap(vmerrors.CodeStorage, "xray.lock.dir", err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, vmerrors.Wrap(vmerrors.CodeStorage, "xray.lock.open", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, vmerrors.New(vmerrors.CodeBusy, "xray.lock", "блокировка Xray уже удерживается")
		}
		return nil, vmerrors.Wrap(vmerrors.CodeStorage, "xray.lock", err)
	}
	return &fileLock{file: f}, nil
}

type fileLock struct{ file *os.File }

func (l *fileLock) SetPID(pid int) error {
	if err := l.file.Truncate(0); err != nil {
		return err
	}
	if _, err := l.file.Seek(0, 0); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(l.file, "%d\n", pid); err != nil {
		return err
	}
	return l.file.Sync()
}

func (l *fileLock) Close() error {
	if l.file == nil {
		return nil
	}
	err := syscall.Flock(int(l.file.Fd()), syscall.LOCK_UN)
	closeErr := l.file.Close()
	l.file = nil
	if err != nil {
		return err
	}
	return closeErr
}

func dirOf(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' {
			if i == 0 {
				return "/"
			}
			return path[:i]
		}
	}
	return "."
}
