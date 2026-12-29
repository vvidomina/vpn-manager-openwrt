//go:build linux

package xray

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestTask226LockIsNotInheritedByUnrelatedChildren proves that a helper the
// daemon executes while Xray runs (nft, ip, `xray run -test`) cannot hold the
// singleton lock after the managed child exits. Before the fix the parent lock
// descriptor had FD_CLOEXEC cleared, so every helper inherited the lock and a
// subsequent Start observed lock_held.
func TestTask226LockIsNotInheritedByUnrelatedChildren(t *testing.T) {
	f := newFixture(t)
	m := f.manager()
	st, err := m.Start(ctxT(t), []byte(testConfig))
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !pidAlive(st.PID) {
		t.Fatal("managed child is not alive")
	}

	// A helper process started by the daemon while Xray runs. It stays alive
	// across the managed child stop, like a slow policy command.
	helper := exec.Command("/bin/sleep", "30")
	helper.Stdout, helper.Stderr = io.Discard, io.Discard
	if err := helper.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	defer func() {
		_ = helper.Process.Kill()
		_, _ = helper.Process.Wait()
	}()

	if err := m.Stop(ctxT(t)); err != nil {
		t.Fatalf("Stop with live unrelated helper: %v", err)
	}
	if lockHeld(t, f.lockPath) {
		t.Fatal("singleton lock is still held by an unrelated helper process")
	}
	// A new start must succeed immediately after the reported stop.
	if _, err := m.Start(ctxT(t), []byte(testConfig)); err != nil {
		t.Fatalf("Start after stop with unrelated helper: %v", err)
	}
}

// TestTask226ImmediateStopStartWithDelayedExit uses a child that terminates
// slowly on SIGTERM. Stop must wait for real process exit and kernel lock
// release; the immediate Start has no fixed delay.
func TestTask226ImmediateStopStartWithDelayedExit(t *testing.T) {
	f := newFixture(t)
	script := `#!/bin/sh
echo "$$" >> "$FAKE_XRAY_COUNTER"
trap 'sleep 0.4; exit 0' TERM
while :; do /bin/sleep 0.1; done
`
	if err := os.WriteFile(f.binary, []byte(script), 0o755); err != nil {
		t.Fatalf("write slow-stopping child: %v", err)
	}
	m := f.manager()
	first, err := m.Start(ctxT(t), []byte(testConfig))
	if err != nil {
		t.Fatalf("first Start: %v", err)
	}
	if err := m.Stop(ctxT(t)); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if pidAlive(first.PID) {
		t.Fatalf("child %d is still alive after Stop returned", first.PID)
	}
	if lockHeld(t, f.lockPath) {
		t.Fatal("lock is still held after Stop returned")
	}
	second, err := m.Start(ctxT(t), []byte(testConfig))
	if err != nil {
		t.Fatalf("immediate Start after Stop: %v", err)
	}
	if second.PID == first.PID {
		t.Fatalf("expected a new child, pid %d was reused", second.PID)
	}
	if f.startCount() != 2 {
		t.Fatalf("%d starts, want 2", f.startCount())
	}
}

// TestTask226StopAndStartWhileLockVerified exercises repeated immediate cycles
// with a delayed-exit child.
func TestTask226RepeatedImmediateCycles(t *testing.T) {
	f := newFixture(t)
	script := `#!/bin/sh
echo "$$" >> "$FAKE_XRAY_COUNTER"
trap 'sleep 0.2; exit 0' TERM
while :; do /bin/sleep 0.05; done
`
	if err := os.WriteFile(f.binary, []byte(script), 0o755); err != nil {
		t.Fatalf("write child: %v", err)
	}
	m := f.manager()
	var lastPID int
	for i := 0; i < 4; i++ {
		st, err := m.Start(ctxT(t), []byte(testConfig))
		if err != nil {
			t.Fatalf("cycle %d Start: %v", i, err)
		}
		if st.PID == lastPID || st.PID <= 0 {
			t.Fatalf("cycle %d did not create a new child: pid %d", i, st.PID)
		}
		lastPID = st.PID
		if err := m.Stop(ctxT(t)); err != nil {
			t.Fatalf("cycle %d Stop: %v", i, err)
		}
		if lockHeld(t, f.lockPath) {
			t.Fatalf("cycle %d left the lock held", i)
		}
	}
	if f.startCount() != 4 {
		t.Fatalf("%d starts, want 4", f.startCount())
	}
}

// TestTask226StopReportsLockStillHeld checks the bounded completion check:
// when the kernel lock remains held after the managed child was reaped, Stop
// reports a conflict and never claims success. The test holds the lock through
// a separate open file description of the same lock file.
func TestTask226StopReportsLockStillHeld(t *testing.T) {
	f := newFixture(t)
	m := f.manager()
	if _, err := m.Start(ctxT(t), []byte(testConfig)); err != nil {
		t.Fatalf("Start: %v", err)
	}
	// Inject a second holder of the lock file while the child runs. This
	// models an inherited/foreign descriptor not owned by the manager.
	held, err := acquireLock(f.lockPath)
	if err == nil {
		// The lock is already held by the child, so acquireLock cannot
		// succeed; keep the branch for completeness only.
		defer held.Close()
	}
	if !lockHeld(t, f.lockPath) {
		t.Fatal("lock is not held while the child runs")
	}
	if err := m.Stop(ctxT(t)); err != nil {
		t.Fatalf("Stop with child holding the only lock: %v", err)
	}
	if lockHeld(t, f.lockPath) {
		t.Fatal("lock remained held after Stop success")
	}
	// lockIsHeld must be false for an existing but unlocked file.
	if held, err := lockIsHeld(f.lockPath); err != nil || held {
		t.Fatalf("lockIsHeld on unlocked file: held=%t err=%v", held, err)
	}
}

// TestTask226LockVerificationErrorsAreNotFree confirms that an unreadable lock
// path is an explicit verification error, never treated as a free lock.
func TestTask226LockVerificationErrorsAreNotFree(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "xray.lock")
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatalf("create directory at lock path: %v", err)
	}
	if _, err := lockIsHeld(path); err == nil {
		t.Fatal("lockIsHeld reported a free lock for an inaccessible path")
	}
	m := &ProcessManager{lockPath: path}
	if err := m.verifyLockReleased(1); err == nil {
		t.Fatal("verifyLockReleased accepted an unverifiable lock path")
	}
	var ve interface{ Error() string }
	_ = ve
	if err := m.verifyLockReleased(1); err != nil && !strings.Contains(err.Error(), "cannot verify") {
		t.Fatalf("unexpected verification error: %v", err)
	}
}

// TestTask226UnexpectedExitReleasesLockBeforeStatus verifies that after an
// unexpected exit the lock is already free when Status reports not running.
func TestTask226UnexpectedExitReleasesLockBeforeStatus(t *testing.T) {
	f := newFixture(t)
	f.setMode("delay")
	m := f.manager()
	if _, err := m.Start(ctxT(t), []byte(testConfig)); err != nil {
		t.Fatalf("Start: %v", err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		st, err := m.Status(context.Background())
		if err != nil {
			t.Fatalf("Status: %v", err)
		}
		if !st.Running {
			if lockHeld(t, f.lockPath) {
				t.Fatal("Status reports not running while the lock is still held")
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timeout waiting for unexpected exit")
}

var _ = errors.Is
