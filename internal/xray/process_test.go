//go:build linux

package xray

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/core"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// fakeXray is the controlled stand-in for the approved binary in the tests that
// exercise launcher, lock and lifecycle semantics. The real verified Task 78
// binary is exercised by TestRealXrayStartStopStop when XRAY_TEST_BINARY points
// at it.
const fakeXray = `#!/bin/sh
echo "$$" >> "$FAKE_XRAY_COUNTER"
mode=hold
if [ -f "$FAKE_XRAY_MODE_FILE" ]; then
	mode=$(cat "$FAKE_XRAY_MODE_FILE")
fi
case "$mode" in
hold) exec /bin/sleep "${FAKE_XRAY_SLEEP:-300}" ;;
delay) /bin/sleep 0.4; exit 7 ;;
exit1) echo "fake xray: invalid configuration" >&2; exit 1 ;;
stubborn) trap '' TERM; while :; do /bin/sleep 0.1; done ;;
esac
`

const testConfig = `{"inbounds":[],"outbounds":[{"protocol":"freedom"}]}`

type fixture struct {
	t        *testing.T
	dir      string
	runtime  string
	lockPath string
	pidPath  string
	binary   string
	counter  string
	modeFile string

	mu       sync.Mutex
	managers []*ProcessManager
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	f := &fixture{
		t:        t,
		dir:      dir,
		runtime:  filepath.Join(dir, "runtime"),
		lockPath: filepath.Join(dir, "run", "xray.lock"),
		pidPath:  filepath.Join(dir, "run", "xray.pid"),
		binary:   filepath.Join(dir, "xray"),
		counter:  filepath.Join(dir, "starts"),
		modeFile: filepath.Join(dir, "mode"),
	}
	for _, d := range []string{f.runtime, filepath.Dir(f.lockPath)} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	if err := os.WriteFile(f.binary, []byte(fakeXray), 0o755); err != nil {
		t.Fatalf("write fake xray: %v", err)
	}
	t.Setenv("FAKE_XRAY_COUNTER", f.counter)
	t.Setenv("FAKE_XRAY_MODE_FILE", f.modeFile)
	t.Setenv("FAKE_XRAY_SLEEP", "300")
	t.Cleanup(f.cleanup)
	return f
}

func (f *fixture) cleanup() {
	f.mu.Lock()
	managers := append([]*ProcessManager(nil), f.managers...)
	f.mu.Unlock()
	for _, m := range managers {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_ = m.Stop(ctx)
		cancel()
	}
}

func (f *fixture) setMode(mode string) {
	f.t.Helper()
	if err := os.WriteFile(f.modeFile, []byte(mode+"\n"), 0o600); err != nil {
		f.t.Fatalf("write mode: %v", err)
	}
}

// manager returns a manager over the fixture paths and registers it for cleanup.
func (f *fixture) manager() *ProcessManager {
	f.t.Helper()
	m := NewProcessManager(ProcessOptions{
		BinaryPath:  f.binary,
		RuntimeDir:  f.runtime,
		LockPath:    f.lockPath,
		PIDPath:     f.pidPath,
		Output:      io.Discard,
		StartupWait: 250 * time.Millisecond,
	})
	f.mu.Lock()
	f.managers = append(f.managers, m)
	f.mu.Unlock()
	return m
}

func (f *fixture) startCount() int {
	raw, err := os.ReadFile(f.counter)
	if err != nil {
		return 0
	}
	return len(strings.Fields(string(raw)))
}

func (f *fixture) firstStartedPID() int {
	raw, err := os.ReadFile(f.counter)
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(raw))
	if len(fields) == 0 {
		return 0
	}
	pid, _ := strconv.Atoi(fields[0])
	return pid
}

func ctxT(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func pidAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}

// lockHeld reports whether an external attempt to take the lock fails, which is
// the observable proof of singleton ownership.
func lockHeld(t *testing.T, path string) bool {
	t.Helper()
	f, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		return false
	}
	defer f.Close()
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err == syscall.EWOULDBLOCK || err == syscall.EAGAIN
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
	return false
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timeout waiting for %s", what)
}

func runtimeConfigs(t *testing.T, dir string) []string {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, runtimeConfigPattern))
	if err != nil {
		t.Fatalf("glob runtime configurations: %v", err)
	}
	return matches
}

func pidFromFile(t *testing.T, path string) int {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	pid, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	return pid
}

// 1. Successful start and process identity.
func TestStartReportsTheRunningChild(t *testing.T) {
	f := newFixture(t)
	m := f.manager()

	st, err := m.Start(ctxT(t), []byte(testConfig))
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !st.Running || st.PID <= 0 {
		t.Fatalf("unexpected status after start: %+v", st)
	}
	if got := pidFromFile(t, f.pidPath); got != st.PID {
		t.Fatalf("pid file has %d, child is %d", got, st.PID)
	}
	cmdline, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", st.PID))
	if err != nil {
		t.Fatalf("read child cmdline: %v", err)
	}
	if !strings.Contains(string(cmdline), "/bin/sleep") {
		t.Fatalf("child cmdline is not the started process: %q", cmdline)
	}
	status, err := m.Status(ctxT(t))
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !status.Running || status.PID != st.PID {
		t.Fatalf("Status does not report the started child: %+v", status)
	}
	// The configuration the child was given exists and is private.
	configs := runtimeConfigs(t, f.runtime)
	if len(configs) != 1 {
		t.Fatalf("runtime configurations are %v, want exactly one", configs)
	}
	if info, err := os.Stat(configs[0]); err != nil {
		t.Fatalf("runtime configuration is missing: %v", err)
	} else if info.Mode().Perm() != 0o600 {
		t.Fatalf("runtime configuration mode is %v, want 0600", info.Mode().Perm())
	}
	if !lockHeld(t, f.lockPath) {
		t.Fatal("the launcher does not hold the lock while the child runs")
	}
}

// 2. Successful graceful stop.
func TestStopTerminatesTheOwnedChild(t *testing.T) {
	f := newFixture(t)
	m := f.manager()
	st, err := m.Start(ctxT(t), []byte(testConfig))
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := m.Stop(ctxT(t)); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if pidAlive(st.PID) {
		t.Fatalf("child %d is still alive after Stop", st.PID)
	}
	status, err := m.Status(ctxT(t))
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status.Running {
		t.Fatalf("Status still reports a running child: %+v", status)
	}
	if lockHeld(t, f.lockPath) {
		t.Fatal("the lock was not released after the child terminated")
	}
	if left := runtimeConfigs(t, f.runtime); len(left) != 0 {
		t.Fatalf("runtime configuration was not cleaned up: %v", left)
	}
	if err := m.Stop(ctxT(t)); err != nil {
		t.Fatalf("a repeated Stop must be a no-op, got %v", err)
	}
	if f.startCount() != 1 {
		t.Fatalf("the child was started %d times, want 1", f.startCount())
	}
}

// 3. Bounded stop timeout and failure reporting.
func TestStopReportsTimeoutAndEscalatesToKill(t *testing.T) {
	f := newFixture(t)
	f.setMode("stubborn")
	m := NewProcessManager(ProcessOptions{
		BinaryPath:  f.binary,
		RuntimeDir:  f.runtime,
		LockPath:    f.lockPath,
		PIDPath:     f.pidPath,
		Output:      io.Discard,
		StopTimeout: 200 * time.Millisecond,
		KillTimeout: 3 * time.Second,
		StartupWait: 250 * time.Millisecond,
	})
	f.mu.Lock()
	f.managers = append(f.managers, m)
	f.mu.Unlock()

	st, err := m.Start(ctxT(t), []byte(testConfig))
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	start := time.Now()
	err = m.Stop(ctxT(t))
	if !vmerrors.Is(err, vmerrors.CodeTimeout) {
		t.Fatalf("Stop reported %v, want VM_ERR_TIMEOUT", err)
	}
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("bounded stop took %s", elapsed)
	}
	waitFor(t, "the child to be gone", func() bool { return !pidAlive(st.PID) })
	if lockHeld(t, f.lockPath) {
		t.Fatal("the lock survived the SIGKILL escalation")
	}
}

// 4. Two simultaneous launcher starts: only one succeeds.
func TestTwoConcurrentStartsProduceOneProcess(t *testing.T) {
	f := newFixture(t)
	m1, m2 := f.manager(), f.manager()

	type result struct {
		status Status
		err    error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	run := func(m *ProcessManager) {
		<-start
		st, err := m.Start(ctxT(t), []byte(testConfig))
		results <- result{status: st, err: err}
	}
	go run(m1)
	go run(m2)
	close(start)

	var ok, refused int
	for i := 0; i < 2; i++ {
		res := <-results
		switch {
		case res.err == nil && res.status.Running:
			ok++
		case vmerrors.Is(res.err, vmerrors.CodeConflict):
			refused++
		default:
			t.Fatalf("unexpected start result: %+v, %v", res.status, res.err)
		}
	}
	if ok != 1 || refused != 1 {
		t.Fatalf("starts succeeded=%d refused=%d, want 1/1", ok, refused)
	}
	if f.startCount() != 1 {
		t.Fatalf("%d child processes were created, want 1", f.startCount())
	}
	if !lockHeld(t, f.lockPath) {
		t.Fatal("the surviving child does not hold the lock")
	}
}

// 5. Start while the lock is held: the existing process is unaffected.
func TestStartWhileLockHeldLeavesTheRunningChildAlone(t *testing.T) {
	f := newFixture(t)
	first := f.manager()
	st, err := first.Start(ctxT(t), []byte(testConfig))
	if err != nil {
		t.Fatalf("first Start: %v", err)
	}
	second := f.manager()
	_, err = second.Start(ctxT(t), []byte(testConfig))
	if !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("second Start reported %v, want VM_ERR_CONFLICT", err)
	}
	if !strings.Contains(err.Error(), "lock_held") {
		t.Fatalf("the refusal does not name the held lock: %v", err)
	}
	if !pidAlive(st.PID) {
		t.Fatalf("the running child %d was affected by the refused start", st.PID)
	}
	status, err := first.Status(ctxT(t))
	if err != nil || !status.Running || status.PID != st.PID {
		t.Fatalf("the first child is no longer reported: %+v, %v", status, err)
	}
	if f.startCount() != 1 {
		t.Fatalf("%d child processes were created, want 1", f.startCount())
	}
}

// 6. Lock release after child termination and a successful subsequent start.
func TestLockIsReleasedAndReacquired(t *testing.T) {
	f := newFixture(t)
	m := f.manager()
	first, err := m.Start(ctxT(t), []byte(testConfig))
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := m.Stop(ctxT(t)); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if lockHeld(t, f.lockPath) {
		t.Fatal("a stale lock remains after termination")
	}
	second, err := m.Start(ctxT(t), []byte(testConfig))
	if err != nil {
		t.Fatalf("restart after release: %v", err)
	}
	if second.PID == first.PID {
		t.Fatalf("the process was not restarted: pid %d", second.PID)
	}
	if !lockHeld(t, f.lockPath) {
		t.Fatal("the lock was not reacquired by the restarted child")
	}
}

// 7. The lock descriptor survives execve and stays held for the child lifetime.
func TestLockDescriptorIsInheritedByTheChild(t *testing.T) {
	f := newFixture(t)
	m := f.manager()
	st, err := m.Start(ctxT(t), []byte(testConfig))
	if err != nil {
		t.Fatalf("Start: %v", err)
	}

	fdDir := fmt.Sprintf("/proc/%d/fd", st.PID)
	var fdName string
	waitFor(t, "the inherited lock descriptor in the child", func() bool {
		entries, err := os.ReadDir(fdDir)
		if err != nil {
			return false
		}
		for _, e := range entries {
			link, err := os.Readlink(filepath.Join(fdDir, e.Name()))
			if err == nil && link == f.lockPath {
				fdName = e.Name()
				return true
			}
		}
		return false
	})

	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/fdinfo/%s", st.PID, fdName))
	if err != nil {
		t.Fatalf("read child fdinfo: %v", err)
	}
	var flags int64
	found := false
	for _, line := range strings.Split(string(raw), "\n") {
		if !strings.HasPrefix(line, "flags:") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(line, "flags:"))
		parsed, err := strconv.ParseInt(value, 8, 64)
		if err != nil {
			t.Fatalf("parse fd flags %q: %v", value, err)
		}
		flags = parsed
		found = true
	}
	if !found {
		t.Fatal("the child fdinfo has no flags line")
	}
	// O_CLOEXEC is 0o2000000: the descriptor must not be close-on-exec.
	if flags&0o2000000 != 0 {
		t.Fatalf("the inherited lock descriptor has O_CLOEXEC set (flags %#o)", flags)
	}
	if !lockHeld(t, f.lockPath) {
		t.Fatal("an external process could acquire the lock while Xray runs")
	}
}

// 8. Removing the PID file neither releases the lock nor permits a second start.
func TestPIDFileIsNotALock(t *testing.T) {
	f := newFixture(t)
	first := f.manager()
	st, err := first.Start(ctxT(t), []byte(testConfig))
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := os.Remove(f.pidPath); err != nil {
		t.Fatalf("remove pid file: %v", err)
	}
	if !pidAlive(st.PID) {
		t.Fatalf("the child %d stopped when its PID file was removed", st.PID)
	}
	if !lockHeld(t, f.lockPath) {
		t.Fatal("removing the PID file released the lock")
	}
	second := f.manager()
	if _, err := second.Start(ctxT(t), []byte(testConfig)); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("a second start reported %v, want VM_ERR_CONFLICT", err)
	}
	if f.startCount() != 1 {
		t.Fatalf("%d child processes were created, want 1", f.startCount())
	}
}

// newCore builds a core with the real Xray component, the way the daemon does.
func newCore(t *testing.T, m *ProcessManager) (*core.Core, *state.Store) {
	t.Helper()
	cfg := config.Default()
	cfg.Intent = config.IntentEnabled
	st := state.NewStore()
	log := logging.New(io.Discard, logging.LevelError)
	c := core.New(cfg, log, st)
	m.OnExit = func(info ExitInfo) {
		reason := fmt.Sprintf("%s: xray exited unexpectedly (pid %d, exit code %d)",
			EngineDownReason, info.PID, info.Code)
		if err := c.Degrade(reason); err != nil {
			t.Errorf("Degrade: %v", err)
		}
	}
	if err := c.Register(NewComponent(m)); err != nil {
		t.Fatalf("register xray component: %v", err)
	}
	if err := c.Start(context.Background()); err != nil {
		t.Fatalf("core start: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = c.Stop(ctx)
	})
	return c, st
}

// 9. Unexpected child exit leaves the daemon alive and publishes
// DEGRADED/ENGINE_DOWN; 10. no automatic restart happens.
func TestUnexpectedExitKeepsDaemonAndPublishesEngineDown(t *testing.T) {
	f := newFixture(t)
	f.setMode("delay")
	m := f.manager()
	c, st := newCore(t, m)

	if _, err := m.Start(ctxT(t), []byte(testConfig)); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitFor(t, "DEGRADED/ENGINE_DOWN", func() bool {
		snap := st.Snapshot()
		return snap.State == state.StateDegraded && strings.Contains(snap.Reason, EngineDownReason)
	})

	snap := st.Snapshot()
	if !strings.Contains(snap.Reason, "exit code 7") {
		t.Fatalf("the published reason lacks the exit code: %q", snap.Reason)
	}
	// The daemon is still alive and available for diagnostics.
	if !c.Ready() {
		t.Fatal("the daemon withdrew readiness after an unexpected Xray exit")
	}
	if id, err := c.Submit("diagnostic-probe"); err != nil {
		t.Fatalf("the daemon does not accept administrative work: %v", err)
	} else {
		_ = c.Complete(id)
	}
	status, err := m.Status(ctxT(t))
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if status.Running {
		t.Fatalf("the dead child is still reported as running: %+v", status)
	}

	// No automatic restart: the process is not started again by anything.
	if f.startCount() != 1 {
		t.Fatalf("%d starts, want 1", f.startCount())
	}
	time.Sleep(700 * time.Millisecond)
	if f.startCount() != 1 {
		t.Fatalf("Xray was restarted automatically (%d starts)", f.startCount())
	}
	if lockHeld(t, f.lockPath) {
		t.Fatal("the lock was not released after the unexpected exit")
	}
}

// 11. Daemon shutdown stops only its own child.
func TestDaemonShutdownStopsOnlyTheOwnedChild(t *testing.T) {
	f := newFixture(t)
	m := f.manager()
	c, _ := newCore(t, m)

	// The unrelated process is started before the launcher clears FD_CLOEXEC
	// on the lock descriptor, so it does not inherit a copy of the lock.
	unrelated := exec.Command("/bin/sleep", "300")
	if err := unrelated.Start(); err != nil {
		t.Fatalf("start the unrelated process: %v", err)
	}

	st, err := m.Start(ctxT(t), []byte(testConfig))
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		_ = unrelated.Process.Kill()
		_, _ = unrelated.Process.Wait()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("core stop: %v", err)
	}
	if pidAlive(st.PID) {
		t.Fatalf("the owned child %d survived daemon shutdown", st.PID)
	}
	if !pidAlive(unrelated.Process.Pid) {
		t.Fatal("shutdown terminated a process the daemon did not start")
	}
	if lockHeld(t, f.lockPath) {
		t.Fatal("the lock was not released by daemon shutdown")
	}
}

// 12. A held lock with unknown ownership is refused: no adoption, no kill.
func TestForeignLockIsRefusedWithoutAdoption(t *testing.T) {
	f := newFixture(t)
	// The test process models a foreign holder: a process the launcher cannot
	// prove is the managed Xray with the expected configuration.
	foreign, err := acquireLock(f.lockPath)
	if err != nil {
		t.Fatalf("acquire the foreign lock: %v", err)
	}
	defer foreign.Close()

	m := f.manager()
	if _, err := m.Start(ctxT(t), []byte(testConfig)); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("Start reported %v, want VM_ERR_CONFLICT", err)
	}
	if f.startCount() != 0 {
		t.Fatalf("%d child processes were created, want 0", f.startCount())
	}
	if !lockHeld(t, f.lockPath) {
		t.Fatal("the foreign lock was released or overwritten by the launcher")
	}
	// The daemon reports the situation as a diagnostic degraded state.
	cfg := config.Default()
	cfg.Intent = config.IntentEnabled
	c := core.New(cfg, logging.New(io.Discard, logging.LevelError), state.NewStore())
	if err := c.Register(NewComponent(m)); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := c.Start(context.Background()); err == nil {
		t.Fatal("core start succeeded with a foreign Xray lock")
	}
	if snap := c.Status(); snap.State != state.StateDegraded {
		t.Fatalf("state is %s, want DEGRADED", snap.State)
	} else if !strings.Contains(snap.Reason, "lock_held") && !strings.Contains(snap.Reason, "VM_ERR_CONFLICT") {
		t.Fatalf("the degraded reason does not name the held lock: %q", snap.Reason)
	}
}

// TestXrayLauncherHelperProcess is not a test of its own: it runs as a separate
// process that models a previous vpnmand generation holding a live Xray child.
func TestXrayLauncherHelperProcess(t *testing.T) {
	if os.Getenv("VM_XRAY_HELPER") != "1" {
		t.Skip("helper process for TestOrphanRefusalAcrossDaemonRestart")
	}
	m := NewProcessManager(ProcessOptions{
		BinaryPath:  os.Getenv("VM_XRAY_BIN"),
		RuntimeDir:  os.Getenv("VM_XRAY_RUNTIME"),
		LockPath:    os.Getenv("VM_XRAY_LOCK"),
		PIDPath:     os.Getenv("VM_XRAY_PID"),
		Output:      io.Discard,
		StartupWait: 250 * time.Millisecond,
	})
	if _, err := m.Start(context.Background(), []byte(testConfig)); err != nil {
		fmt.Fprintf(os.Stderr, "helper: start failed: %v\n", err)
		os.Exit(3)
	}
	fmt.Println("HELPER-READY")
	select {}
}

// 13. After a daemon restart a surviving Xray is refused (orphan refusal).
func TestOrphanRefusalAcrossDaemonRestart(t *testing.T) {
	f := newFixture(t)
	helper := exec.Command(os.Args[0], "-test.run=^TestXrayLauncherHelperProcess$")
	helper.Env = append(os.Environ(),
		"VM_XRAY_HELPER=1",
		"VM_XRAY_BIN="+f.binary,
		"VM_XRAY_RUNTIME="+f.runtime,
		"VM_XRAY_LOCK="+f.lockPath,
		"VM_XRAY_PID="+f.pidPath,
	)
	stdout, err := helper.StdoutPipe()
	if err != nil {
		t.Fatalf("helper stdout: %v", err)
	}
	helper.Stderr = os.Stderr
	if err := helper.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}

	ready := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			if strings.Contains(scanner.Text(), "HELPER-READY") {
				ready <- scanner.Text()
				return
			}
		}
		ready <- ""
	}()
	select {
	case line := <-ready:
		if line == "" {
			t.Fatal("the helper process did not start the child")
		}
	case <-time.After(20 * time.Second):
		t.Fatal("timeout waiting for the helper process")
	}

	childPID := f.firstStartedPID()
	if !pidAlive(childPID) {
		t.Fatalf("the Xray child %d is not alive in the first generation", childPID)
	}

	// The first generation dies without stopping its child: a daemon crash.
	if err := helper.Process.Signal(syscall.SIGKILL); err != nil {
		t.Fatalf("kill helper: %v", err)
	}
	_, _ = helper.Process.Wait()

	waitFor(t, "the orphaned child to be reported", func() bool { return pidAlive(childPID) })
	if !lockHeld(t, f.lockPath) {
		t.Fatal("the lock did not stay with the orphaned child")
	}

	m := f.manager()
	if _, err := m.Start(ctxT(t), []byte(testConfig)); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("Start after restart reported %v, want VM_ERR_CONFLICT", err)
	}
	if !pidAlive(childPID) {
		t.Fatalf("the orphaned child %d was terminated by the launcher", childPID)
	}
	if f.startCount() != 1 {
		t.Fatalf("%d child processes were created, want 1", f.startCount())
	}

	// Explicit administrative recovery: the administrator stops the process,
	// then a start is possible again.
	if err := syscall.Kill(childPID, syscall.SIGKILL); err != nil {
		t.Fatalf("stop the orphaned child: %v", err)
	}
	waitFor(t, "the lock to be released", func() bool { return !lockHeld(t, f.lockPath) })
	if _, err := m.Start(ctxT(t), []byte(testConfig)); err != nil {
		t.Fatalf("explicit start after recovery: %v", err)
	}
}

// 14. Missing binary and invalid configuration never produce a false RUNNING.
func TestMissingBinaryAndInvalidConfigAreReported(t *testing.T) {
	f := newFixture(t)
	missing := NewProcessManager(ProcessOptions{
		BinaryPath:  filepath.Join(f.dir, "absent-xray"),
		RuntimeDir:  f.runtime,
		LockPath:    f.lockPath,
		PIDPath:     f.pidPath,
		Output:      io.Discard,
		StartupWait: 250 * time.Millisecond,
	})
	if _, err := missing.Start(ctxT(t), []byte(testConfig)); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("missing binary reported %v, want VM_ERR_NOT_FOUND", err)
	}
	if status, err := missing.Status(ctxT(t)); err != nil || status.Running {
		t.Fatalf("missing binary status: %+v, %v", status, err)
	}
	if lockHeld(t, f.lockPath) {
		t.Fatal("a failed start left the lock held")
	}

	f.setMode("exit1")
	m := f.manager()
	if _, err := m.Start(ctxT(t), []byte(testConfig)); err == nil {
		t.Fatal("an invalid configuration was accepted")
	}
	if status, err := m.Status(ctxT(t)); err != nil || status.Running {
		t.Fatalf("invalid configuration status: %+v, %v", status, err)
	}
	waitFor(t, "the lock release after the failed start", func() bool { return !lockHeld(t, f.lockPath) })
}

// TestRealXrayStartStopStop exercises the verified Task 78 build: a real process
// with a loopback-only listener, a real graceful stop and a real validation
// failure. It is skipped unless XRAY_TEST_BINARY names the binary.
func TestRealXrayStartStopStop(t *testing.T) {
	binary := os.Getenv("XRAY_TEST_BINARY")
	if binary == "" {
		t.Skip("XRAY_TEST_BINARY is not set")
	}
	f := newFixture(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve a loopback port: %v", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()

	cfg := fmt.Sprintf(`{"log":{"loglevel":"warning"},"inbounds":[{"listen":"127.0.0.1","port":%d,"protocol":"socks","settings":{"udp":false}}],"outbounds":[{"protocol":"freedom"}]}`, port)
	m := NewProcessManager(ProcessOptions{
		BinaryPath:  binary,
		RuntimeDir:  f.runtime,
		LockPath:    f.lockPath,
		PIDPath:     f.pidPath,
		Output:      io.Discard,
		StartupWait: 2 * time.Second,
	})
	f.mu.Lock()
	f.managers = append(f.managers, m)
	f.mu.Unlock()

	st, err := m.Start(ctxT(t), []byte(cfg))
	if err != nil {
		t.Fatalf("real Start: %v", err)
	}
	if !st.Running {
		t.Fatalf("real status: %+v", st)
	}
	// The real engine really listens on the loopback listener.
	waitFor(t, "the socks listener", func() bool {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 200*time.Millisecond)
		if err != nil {
			return false
		}
		_ = conn.Close()
		return true
	})
	if err := m.Stop(ctxT(t)); err != nil {
		t.Fatalf("real Stop: %v", err)
	}
	waitFor(t, "the real process to exit", func() bool { return !pidAlive(st.PID) })
	if lockHeld(t, f.lockPath) {
		t.Fatal("the lock survived the real process")
	}

	invalid := `{"inbounds":[{"listen":"127.0.0.1","port":` + strconv.Itoa(port) + `,"protocol":"no-such-protocol"}],"outbounds":[{"protocol":"freedom"}]}`
	bad := NewProcessManager(ProcessOptions{
		BinaryPath:  binary,
		RuntimeDir:  f.runtime,
		LockPath:    f.lockPath,
		PIDPath:     f.pidPath,
		Output:      io.Discard,
		StartupWait: 2 * time.Second,
	})
	f.mu.Lock()
	f.managers = append(f.managers, bad)
	f.mu.Unlock()
	if _, err := bad.Start(ctxT(t), []byte(invalid)); err == nil {
		t.Fatal("the real binary accepted an invalid configuration")
	}
	if status, err := bad.Status(ctxT(t)); err != nil || status.Running {
		t.Fatalf("invalid real configuration status: %+v, %v", status, err)
	}
}

// 15. No launch path bypasses the launcher.
func TestNoLaunchPathBypassesTheLauncher(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test source")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	// process.go is the single launch path: it builds the one exec.Command of
	// the Xray binary and the lock descriptor travels with it.
	allowed := map[string]bool{
		filepath.Join("internal", "xray", "process.go"): true,
	}
	var offenders []string
	for _, sub := range []string{"internal", "cmd"} {
		err := filepath.Walk(filepath.Join(root, sub), func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}
			if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			src := string(raw)
			if !strings.Contains(src, "exec.Command") && !strings.Contains(src, "os.StartProcess") {
				return nil
			}
			rel, err := filepath.Rel(root, path)
			if err != nil {
				return err
			}
			if !allowed[rel] {
				offenders = append(offenders, rel)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", sub, err)
		}
	}
	if len(offenders) > 0 {
		t.Fatalf("launch paths outside the single launcher: %v", offenders)
	}
}
