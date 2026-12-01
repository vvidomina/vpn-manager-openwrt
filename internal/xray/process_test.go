package xray

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

type fakeLocker struct{ held bool }

func (f *fakeLocker) TryLock(string) (Lock, error) {
	if f.held {
		return nil, vmerrors.New(vmerrors.CodeBusy, "xray.lock", "занято")
	}
	f.held = true
	return &fakeLock{owner: f}, nil
}

type fakeLock struct{ owner *fakeLocker }

func (*fakeLock) SetPID(int) error { return nil }
func (l *fakeLock) Close() error   { l.owner.held = false; return nil }

func newTestManager(t *testing.T, locker Locker) (*ProcessManager, string) {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "xray")
	if err := os.WriteFile(bin, []byte("fake"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(dir, "config.json")
	if err := os.WriteFile(cfg, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := NewProcessManager(ProcessConfig{
		Binary: bin, ConfigPath: cfg, LockPath: filepath.Join(dir, "xray.lock"),
		LogDir: filepath.Join(dir, "log"), StopTimeout: 300 * time.Millisecond,
	}, locker, os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	return m, dir
}

func TestProcessSingletonAndStop(t *testing.T) {
	locker := &fakeLocker{}
	m, _ := newTestManager(t, locker)
	m.newCmd = func(context.Context, string, ...string) *exec.Cmd {
		if runtime.GOOS == "windows" {
			return exec.Command("cmd", "/c", "ping -n 6 127.0.0.1 >NUL")
		}
		return exec.Command("sh", "-c", "sleep 5")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, err := m.Start(ctx)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if !st.Running || st.PID <= 0 {
		t.Fatalf("status=%+v", st)
	}
	if _, err := m.Start(ctx); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("второй start должен быть конфликтом, получено %v", err)
	}
	if err := m.Stop(context.Background()); err != nil {
		t.Fatalf("stop: %v", err)
	}
	status, _ := m.Status(context.Background())
	if status.Running {
		t.Fatal("после stop процесс не должен быть running")
	}
	if locker.held {
		t.Fatal("lock не освобождён")
	}
}

func TestProcessLockBusy(t *testing.T) {
	locker := &fakeLocker{held: true}
	m, _ := newTestManager(t, locker)
	if _, err := m.Start(context.Background()); !vmerrors.Is(err, vmerrors.CodeBusy) {
		t.Fatalf("ожидался CodeBusy, получено %v", err)
	}
}

func TestComponentDisabledDoesNotStart(t *testing.T) {
	locker := &fakeLocker{}
	m, _ := newTestManager(t, locker)
	c := &Component{Manager: m, Enabled: false}
	if err := c.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if locker.held {
		t.Fatal("при intent=disabled lock не должен захватываться")
	}
}
