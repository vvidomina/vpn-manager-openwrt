//go:build linux

package xray

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/core"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func intentFunc(enabled bool) func() (bool, error) {
	return func() (bool, error) { return enabled, nil }
}

func TestComponentIntentDisabledDoesNotStartEvenWithValidConfig(t *testing.T) {
	f := newFixture(t)
	f.writeConfig(testConfig)
	f.setMode("hold")
	m := f.manager()
	comp := NewComponentWithIntent(m, intentFunc(false))
	if err := comp.Start(ctxT(t)); err != nil {
		t.Fatalf("disabled component start: %v", err)
	}
	if f.startCount() != 0 {
		t.Fatalf("disabled intent started %d xray processes", f.startCount())
	}
	if st, _ := m.Status(context.Background()); st.Running {
		t.Fatal("disabled intent reported a running process")
	}
	if lockHeld(t, f.lockPath) {
		t.Fatal("disabled intent left the singleton lock held")
	}
	if _, err := os.Stat(f.pidPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("disabled intent left a PID file: %v", err)
	}

	cfg := config.Default()
	cfg.Intent = config.IntentDisabled
	c := core.New(cfg, logging.New(io.Discard, logging.LevelError), state.NewStore())
	if err := c.Register(comp); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := c.Start(context.Background()); err != nil {
		t.Fatalf("core start: %v", err)
	}
	if got := c.Status().State; got != state.StateDisabledByUser {
		t.Fatalf("state = %s, want DISABLED_BY_USER", got)
	}
	if f.startCount() != 0 {
		t.Fatalf("core start with disabled intent started %d processes", f.startCount())
	}
}

func TestComponentIntentEnabledStartsFromValidConfig(t *testing.T) {
	f := newFixture(t)
	f.writeConfig(testConfig)
	f.setMode("hold")
	m := f.manager()
	comp := NewComponentWithIntent(m, intentFunc(true))
	if err := comp.Start(ctxT(t)); err != nil {
		t.Fatalf("enabled component start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = m.Stop(ctx)
	})
	if f.startCount() != 1 {
		t.Fatalf("enabled intent started %d processes, want 1", f.startCount())
	}
	if st, _ := m.Status(context.Background()); !st.Running {
		t.Fatal("enabled intent did not report a running process")
	}
}

func TestComponentIntentReadErrorDoesNotStart(t *testing.T) {
	f := newFixture(t)
	f.writeConfig(testConfig)
	m := f.manager()
	comp := NewComponentWithIntent(m, func() (bool, error) {
		return false, errors.New("settings unreadable")
	})
	err := comp.Start(ctxT(t))
	if !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("intent read error = %v, want VM_ERR_STORAGE", err)
	}
	if f.startCount() != 0 {
		t.Fatal("unverifiable intent started xray")
	}
	if lockHeld(t, f.lockPath) {
		t.Fatal("intent error left the lock held")
	}
}

func TestCoreDisabledIntentWithHeldLockReportsDegradedNotDisabled(t *testing.T) {
	f := newFixture(t)
	f.writeConfig(testConfig)
	foreign, err := acquireLock(f.lockPath)
	if err != nil {
		t.Fatalf("acquire foreign lock: %v", err)
	}
	defer foreign.Close()
	m := f.manager()
	comp := NewComponentWithIntent(m, intentFunc(false))
	cfg := config.Default()
	cfg.Intent = config.IntentDisabled
	c := core.New(cfg, logging.New(io.Discard, logging.LevelError), state.NewStore())
	if err := c.Register(comp); err != nil {
		t.Fatalf("register: %v", err)
	}
	err = c.Start(ctxT(t))
	if !vmerrors.Is(err, vmerrors.CodeConflict) || !strings.Contains(err.Error(), "lock_held") {
		t.Fatalf("core start with disabled intent and held lock = %v, want lock_held conflict", err)
	}
	if got := c.Status().State; got != state.StateDegraded {
		t.Fatalf("status state = %s, want DEGRADED while the lock is held", got)
	}
	if f.startCount() != 0 {
		t.Fatal("disabled core started xray while a foreign lock was held")
	}
}

func TestComponentDisabledIntentStillRefusesHeldLock(t *testing.T) {
	f := newFixture(t)
	f.writeConfig(testConfig)
	foreign, err := acquireLock(f.lockPath)
	if err != nil {
		t.Fatalf("acquire foreign lock: %v", err)
	}
	defer foreign.Close()
	m := f.manager()
	comp := NewComponentWithIntent(m, intentFunc(false))
	err = comp.Start(ctxT(t))
	if !vmerrors.Is(err, vmerrors.CodeConflict) || !strings.Contains(err.Error(), "lock_held") {
		t.Fatalf("disabled intent with held lock = %v, want lock_held conflict", err)
	}
	if !lockHeld(t, f.lockPath) {
		t.Fatal("foreign lock was released by the disabled component")
	}
	if f.startCount() != 0 {
		t.Fatal("disabled component started xray with a foreign lock")
	}
}

func TestComponentDisabledIntentStillRefusesForeignProcess(t *testing.T) {
	f := newFixture(t)
	f.writeConfig(testConfig)
	f.setMode("orphan")
	bin := resolveBinary(f.binary)
	orphanCounter := filepath.Join(f.dir, "orphan-starts")
	foreign := exec.Command(bin)
	foreign.Env = append(os.Environ(),
		"FAKE_XRAY_COUNTER="+orphanCounter,
		"FAKE_XRAY_MODE_FILE="+f.modeFile,
	)
	foreign.Stdout, foreign.Stderr = io.Discard, io.Discard
	if err := foreign.Start(); err != nil {
		t.Fatalf("start foreign process: %v", err)
	}
	defer func() {
		_ = foreign.Process.Kill()
		_, _ = foreign.Process.Wait()
	}()
	waitFor(t, "foreign process cmdline", func() bool {
		raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", foreign.Process.Pid))
		return err == nil && strings.Contains(string(raw), bin)
	})
	// The PID file is diagnostics only; even a matching value must not change
	// the ownership decision.
	if err := os.WriteFile(f.pidPath, []byte(strconv.Itoa(foreign.Process.Pid)+"\n"), 0o600); err != nil {
		t.Fatalf("write pid file: %v", err)
	}
	m := f.manager()
	comp := NewComponentWithIntent(m, intentFunc(false))
	err := comp.Start(ctxT(t))
	if !vmerrors.Is(err, vmerrors.CodeConflict) || !strings.Contains(err.Error(), "orphan_xray") {
		t.Fatalf("disabled intent with foreign process = %v, want orphan_xray conflict", err)
	}
	if !pidAlive(foreign.Process.Pid) {
		t.Fatal("disabled component terminated the foreign process")
	}
	if f.startCount() != 0 {
		t.Fatal("disabled component started xray next to a foreign process")
	}
	if lockHeld(t, f.lockPath) {
		t.Fatal("refusal left the lock held")
	}
}
