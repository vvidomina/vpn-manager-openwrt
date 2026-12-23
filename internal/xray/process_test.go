//go:build linux

package xray

import (
	"bufio"
	"context"
	"errors"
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
orphan) while :; do /bin/sleep 0.1; done ;;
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
	config   string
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
		config:   filepath.Join(dir, "etc", "xray", "config.json"),
		counter:  filepath.Join(dir, "starts"),
		modeFile: filepath.Join(dir, "mode"),
	}
	for _, d := range []string{f.runtime, filepath.Dir(f.lockPath), filepath.Dir(f.config)} {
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

// writeConfig publishes the engine configuration the component starts from.
func (f *fixture) writeConfig(body string) {
	f.t.Helper()
	if err := os.WriteFile(f.config, []byte(body), 0o600); err != nil {
		f.t.Fatalf("write engine configuration: %v", err)
	}
}

// manager returns a manager over the fixture paths and registers it for cleanup.
func (f *fixture) manager() *ProcessManager {
	f.t.Helper()
	m := NewProcessManager(ProcessOptions{
		BinaryPath:  f.binary,
		ConfigPath:  f.config,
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

// 16. A live Xray process that does not hold the launcher's lock is refused.
// The PID file naming that process does not make it owned, and the refused
// launch touches neither the process nor its diagnostics file.
func TestLiveXrayWithoutLockIsRefused(t *testing.T) {
	f := newFixture(t)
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
		t.Fatalf("start the unmanaged Xray process: %v", err)
	}
	defer func() {
		_ = foreign.Process.Kill()
		_, _ = foreign.Process.Wait()
	}()
	waitFor(t, "the unmanaged process to identify itself", func() bool {
		raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/cmdline", foreign.Process.Pid))
		return err == nil && strings.Contains(string(raw), bin)
	})

	// A PID file naming the live process is diagnostics only and never proves
	// ownership.
	body := []byte(strconv.Itoa(foreign.Process.Pid) + "\n")
	if err := os.WriteFile(f.pidPath, body, 0o600); err != nil {
		t.Fatalf("write the diagnostics PID file: %v", err)
	}

	m := f.manager()
	_, err := m.Start(ctxT(t), []byte(testConfig))
	if !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("Start reported %v, want VM_ERR_CONFLICT", err)
	}
	if !strings.Contains(err.Error(), "orphan_xray") {
		t.Fatalf("the refusal does not name the orphaned process: %v", err)
	}
	if f.startCount() != 0 {
		t.Fatalf("%d child processes were created, want 0", f.startCount())
	}
	if !pidAlive(foreign.Process.Pid) {
		t.Fatalf("the unmanaged process %d was affected by the refused start", foreign.Process.Pid)
	}
	if got, err := os.ReadFile(f.pidPath); err != nil || string(got) != string(body) {
		t.Fatalf("the diagnostics PID file was removed or overwritten: %q, %v", got, err)
	}
	if lockHeld(t, f.lockPath) {
		t.Fatal("the launcher left the lock held after refusing to start")
	}
	if left := runtimeConfigs(t, f.runtime); len(left) != 0 {
		t.Fatalf("the refused start left runtime configurations behind: %v", left)
	}

	// The daemon reports the situation as a diagnostic degraded state and stays
	// available; the unmanaged process is not adopted.
	cfg := config.Default()
	cfg.Intent = config.IntentEnabled
	c := core.New(cfg, logging.New(io.Discard, logging.LevelError), state.NewStore())
	if err := c.Register(NewComponent(m)); err != nil {
		t.Fatalf("register: %v", err)
	}
	if err := c.Start(context.Background()); err == nil {
		t.Fatal("core start succeeded next to an unmanaged Xray process")
	}
	if snap := c.Status(); snap.State != state.StateDegraded {
		t.Fatalf("state is %s, want DEGRADED", snap.State)
	} else if !strings.Contains(snap.Reason, "orphan_xray") {
		t.Fatalf("the degraded reason does not report the orphaned process: %q", snap.Reason)
	}
	if !pidAlive(foreign.Process.Pid) {
		t.Fatalf("the unmanaged process %d was terminated by the daemon", foreign.Process.Pid)
	}
}

// 17. The manager's own child is not classified as foreign; an unmanaged Xray
// next to it still is.
func TestOwnChildIsNotForeign(t *testing.T) {
	f := newFixture(t)
	f.setMode("orphan")
	bin := resolveBinary(f.binary)
	m := NewProcessManager(ProcessOptions{
		BinaryPath:  bin,
		RuntimeDir:  f.runtime,
		LockPath:    f.lockPath,
		PIDPath:     f.pidPath,
		Output:      io.Discard,
		StartupWait: 250 * time.Millisecond,
	})
	f.mu.Lock()
	f.managers = append(f.managers, m)
	f.mu.Unlock()

	st, err := m.Start(ctxT(t), []byte(testConfig))
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	// The child keeps its Xray identity without exec-ing another program, so a
	// scan that ignores ownership would report it.
	foreignFound, err := m.findForeignXray()
	if err != nil {
		t.Fatalf("find foreign processes: %v", err)
	}
	if len(foreignFound) != 0 {
		t.Fatalf("the manager's own child %d is classified as foreign: %+v", st.PID, foreignFound)
	}

	orphanCounter := filepath.Join(f.dir, "orphan-starts")
	orphan := exec.Command(bin)
	orphan.Env = append(os.Environ(),
		"FAKE_XRAY_COUNTER="+orphanCounter,
		"FAKE_XRAY_MODE_FILE="+f.modeFile,
	)
	orphan.Stdout, orphan.Stderr = io.Discard, io.Discard
	if err := orphan.Start(); err != nil {
		t.Fatalf("start the unmanaged process: %v", err)
	}
	defer func() {
		_ = orphan.Process.Kill()
		_, _ = orphan.Process.Wait()
	}()
	waitFor(t, "the unmanaged process to be reported", func() bool {
		got, err := m.findForeignXray()
		return err == nil && len(got) == 1 && got[0].PID == orphan.Process.Pid
	})
	got, err := m.findForeignXray()
	if err != nil {
		t.Fatalf("find foreign processes: %v", err)
	}
	if len(got) != 1 || got[0].PID != orphan.Process.Pid {
		t.Fatalf("foreign processes are %+v, want only %d", got, orphan.Process.Pid)
	}
	if got[0].StartTime == 0 {
		t.Fatal("the reported process has no kernel start time")
	}
	if !pidAlive(st.PID) {
		t.Fatalf("the owned child %d was affected", st.PID)
	}
}

// 18. Process identity comes from the process file system, not from a command
// line substring, and a process that disappears during inspection is skipped.
func TestScanIdentityUsesProcessFileSystem(t *testing.T) {
	f := newFixture(t)
	root := filepath.Join(f.dir, "proc")
	bin := resolveBinary(f.binary)

	writeStat := func(pid int) {
		dir := filepath.Join(root, strconv.Itoa(pid))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
		body := fmt.Sprintf("%d (xray) S 1 1 1 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 %d 0 0", pid, 1000+pid)
		if err := os.WriteFile(filepath.Join(dir, "stat"), []byte(body), 0o644); err != nil {
			t.Fatalf("write stat: %v", err)
		}
	}
	writeExe := func(pid int, target string) {
		dir := filepath.Join(root, strconv.Itoa(pid))
		if err := os.Symlink(target, filepath.Join(dir, "exe")); err != nil {
			t.Fatalf("symlink exe: %v", err)
		}
	}
	writeCmdline := func(pid int, args ...string) {
		dir := filepath.Join(root, strconv.Itoa(pid))
		if err := os.WriteFile(filepath.Join(dir, "cmdline"), []byte(strings.Join(args, "\x00")+"\x00"), 0o644); err != nil {
			t.Fatalf("write cmdline: %v", err)
		}
	}

	// 101: the executable link names the Xray binary.
	writeStat(101)
	writeExe(101, bin)
	// 102: a script run through its interpreter; the kernel argv carries the path.
	writeStat(102)
	writeExe(102, "/bin/sh")
	writeCmdline(102, "/bin/sh", bin, "run", "-config", "/tmp/x.json")
	// 103: an unrelated process that only mentions the name on its command line.
	writeStat(103)
	writeExe(103, "/usr/bin/other")
	writeCmdline(103, "other", "xray")
	// 104: disappeared between enumeration and inspection: stat only.
	writeStat(104)

	found, err := scanXrayProcesses(root, bin)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	pids := map[int]bool{}
	for _, p := range found {
		pids[p.PID] = true
		if p.StartTime == 0 {
			t.Fatalf("process %d has no start time", p.PID)
		}
	}
	if !pids[101] || !pids[102] {
		t.Fatalf("identified processes are %v, want 101 and 102", pids)
	}
	if pids[103] {
		t.Fatal("a command-line substring match was treated as process identity")
	}
	if pids[104] {
		t.Fatal("a vanished process was reported as live")
	}
}

// 19. A scan that cannot complete refuses the launch instead of permitting a
// second Xray.
func TestUnverifiableInspectionRefusesStart(t *testing.T) {
	f := newFixture(t)
	m := f.manager()
	m.procRoot = filepath.Join(f.dir, "absent-proc")

	_, err := m.Start(ctxT(t), []byte(testConfig))
	if !vmerrors.Is(err, vmerrors.CodeInternal) {
		t.Fatalf("Start reported %v, want VM_ERR_INTERNAL", err)
	}
	if !strings.Contains(err.Error(), "cannot verify") {
		t.Fatalf("the refusal does not report the failed inspection: %v", err)
	}
	if f.startCount() != 0 {
		t.Fatalf("%d child processes were created, want 0", f.startCount())
	}
	if lockHeld(t, f.lockPath) {
		t.Fatal("the lock stays held after a refused start")
	}
	if left := runtimeConfigs(t, f.runtime); len(left) != 0 {
		t.Fatalf("the refused start left runtime configurations behind: %v", left)
	}
}

// 20. A start failure after the configuration was written removes exactly that
// configuration, releases the lock and keeps the start error.
func TestFailedStartRemovesItsRuntimeConfig(t *testing.T) {
	f := newFixture(t)
	// A file that exists and is executable but is not a valid program: execve
	// fails after the manager has already written its runtime configuration.
	if err := os.WriteFile(f.binary, []byte("not an executable image\n"), 0o755); err != nil {
		t.Fatalf("replace the binary: %v", err)
	}
	unrelated := filepath.Join(f.runtime, "unrelated.json")
	if err := os.WriteFile(unrelated, []byte("{}\n"), 0o600); err != nil {
		t.Fatalf("write the unrelated runtime file: %v", err)
	}

	m := f.manager()
	_, err := m.Start(ctxT(t), []byte(testConfig))
	if err == nil {
		t.Fatal("Start accepted an executable it cannot run")
	}
	if !vmerrors.Is(err, vmerrors.CodeInternal) {
		t.Fatalf("Start reported %v, want VM_ERR_INTERNAL", err)
	}
	if !strings.Contains(err.Error(), "exec format error") {
		t.Fatalf("the start error was not preserved: %v", err)
	}
	if left := runtimeConfigs(t, f.runtime); len(left) != 0 {
		t.Fatalf("the failed start left its runtime configuration behind: %v", left)
	}
	if body, err := os.ReadFile(unrelated); err != nil || string(body) != "{}\n" {
		t.Fatalf("an unrelated runtime file was removed or changed: %q, %v", body, err)
	}
	if lockHeld(t, f.lockPath) {
		t.Fatal("the failed start left the lock held")
	}
	if _, err := os.Stat(f.pidPath); err == nil {
		t.Fatal("a PID file was written for a start that never produced a child")
	}

	// The lock can be reacquired when the binary becomes usable again.
	if err := os.WriteFile(f.binary, []byte(fakeXray), 0o755); err != nil {
		t.Fatalf("restore the binary: %v", err)
	}
	if _, err := m.Start(ctxT(t), []byte(testConfig)); err != nil {
		t.Fatalf("Start after the failed attempt: %v", err)
	}
	if !lockHeld(t, f.lockPath) {
		t.Fatal("the restarted child does not hold the lock")
	}
}

// 21. A stable identity is returned with the inspection result.
func TestProcessIdentityStaysStableDuringInspection(t *testing.T) {
	in := procInspector{
		readStat: func(root string, pid int) (procInfo, bool, error) {
			return procInfo{PID: pid, StartTime: 4242}, true, nil
		},
		isXray: func(root string, pid int, binary string) (bool, error) { return true, nil },
	}
	info, match, err := in.stable("/proc", 77, "/usr/bin/xray")
	if err != nil {
		t.Fatalf("stable inspection: %v", err)
	}
	if !match {
		t.Fatal("the inspected process was not identified")
	}
	if info.PID != 77 || info.StartTime != 4242 {
		t.Fatalf("identity is %+v, want pid 77 start 4242", info)
	}
}

// 22. A process that exits while it is inspected is skipped without error.
func TestProcessDisappearsDuringInspection(t *testing.T) {
	reads := 0
	in := procInspector{
		readStat: func(root string, pid int) (procInfo, bool, error) {
			reads++
			if reads == 1 {
				return procInfo{PID: pid, StartTime: 1000}, true, nil
			}
			return procInfo{}, false, nil
		},
		isXray: func(root string, pid int, binary string) (bool, error) { return true, nil },
	}
	info, match, err := in.stable("/proc", 78, "/usr/bin/xray")
	if err != nil {
		t.Fatalf("disappearance must not be an inspection error: %v", err)
	}
	if match {
		t.Fatalf("a process that exited during inspection was reported: %+v", info)
	}
}

// 23. An inspection result gathered before the PID was reused is not applied to
// the new process: the stale negative cannot hide an Xray that took the PID.
func TestReusedPIDDiscardsTheEarlierInspection(t *testing.T) {
	starts := []uint64{100, 200}
	reads := 0
	inspections := 0
	in := procInspector{
		readStat: func(root string, pid int) (procInfo, bool, error) {
			index := reads
			reads++
			if index >= len(starts) {
				index = len(starts) - 1
			}
			return procInfo{PID: pid, StartTime: starts[index]}, true, nil
		},
		isXray: func(root string, pid int, binary string) (bool, error) {
			inspections++
			// The first process is not Xray; the process that reused its PID is.
			return inspections > 1, nil
		},
	}
	info, match, err := in.stable("/proc", 79, "/usr/bin/xray")
	if err != nil {
		t.Fatalf("re-inspection: %v", err)
	}
	if !match {
		t.Fatal("the stale inspection result hid the Xray that reused the PID")
	}
	if info.StartTime != 200 {
		t.Fatalf("reported identity has start time %d, want the new process 200", info.StartTime)
	}
	if inspections != 2 {
		t.Fatalf("%d inspections, want one per identity", inspections)
	}
}

// 24. An identity that changes on every read is never accepted: the bounded
// re-inspection ends in an error, which the launcher reports as a refusal.
func TestUnsettledIdentityIsAnError(t *testing.T) {
	var clock uint64
	in := procInspector{
		readStat: func(root string, pid int) (procInfo, bool, error) {
			clock++
			return procInfo{PID: pid, StartTime: clock}, true, nil
		},
		isXray: func(root string, pid int, binary string) (bool, error) { return true, nil },
	}
	info, match, err := in.stable("/proc", 80, "/usr/bin/xray")
	if err == nil {
		t.Fatalf("an unsettled identity was accepted: %+v, match %v", info, match)
	}
	if match {
		t.Fatal("an unsettled identity produced a match")
	}
	if !strings.Contains(err.Error(), "changed identity") {
		t.Fatalf("the error does not describe the identity change: %v", err)
	}
	if clock != 2*identityAttempts {
		t.Fatalf("%d stat reads, want the bounded %d", clock, 2*identityAttempts)
	}
}

// 25. A failed removal of the attempt's runtime configuration is reported, not
// hidden, and the primary refusal reason is preserved.
func TestRefusalReportsConfigCleanupFailure(t *testing.T) {
	f := newFixture(t)
	m := f.manager()
	// A non-empty directory cannot be removed as a file, which models a failing
	// cleanup deterministically without touching permissions or the process state.
	blocked := filepath.Join(f.runtime, ".xray-blocked.json")
	if err := os.MkdirAll(filepath.Join(blocked, "child"), 0o700); err != nil {
		t.Fatalf("create the blocked path: %v", err)
	}
	primary := vmerrors.New(vmerrors.CodeConflict, "xray.start", "orphan_xray: test refusal")
	err := m.refuseStart(primary, blocked)
	if err == nil {
		t.Fatal("a failed configuration removal was reported as success")
	}
	if !errors.Is(err, primary) {
		t.Fatalf("the primary refusal error was replaced: %v", err)
	}
	if !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("the reported error lost its code: %v", err)
	}
	if !strings.Contains(err.Error(), "could not be removed") {
		t.Fatalf("the cleanup failure is not in the error: %v", err)
	}
	if !strings.Contains(err.Error(), "orphan_xray") {
		t.Fatalf("the refusal reason is not in the error: %v", err)
	}
	if _, statErr := os.Stat(blocked); statErr != nil {
		t.Fatalf("the blocked path disappeared although removal failed: %v", statErr)
	}
	if err := m.removeRuntimeConfig(filepath.Join(f.runtime, "absent.json")); err != nil {
		t.Fatalf("an absent configuration must be a successful cleanup, got %v", err)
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
	// process.go is the only launch path. validate.go runs the same binary in
	// check-only mode (`run -test`) and never starts a listening process, so it
	// is allowed only with exactly that argument shape. Non-Xray tool helpers
	// may execute nft/ip and read-only device discovery commands, but must not
	// reference the Xray binary or use os.StartProcess.
	allowed := map[string]bool{
		filepath.Join("internal", "xray", "process.go"):  true,
		filepath.Join("internal", "xray", "validate.go"): true,
	}
	toolExecAllowed := map[string]bool{
		filepath.Join("internal", "devices", "discovery.go"): true,
		filepath.Join("internal", "policy", "exec.go"):       true,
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
				if toolExecAllowed[rel] {
					if strings.Contains(strings.ToLower(src), "xray") || strings.Contains(src, "os.StartProcess") {
						offenders = append(offenders, rel+" (non-tool launch)")
					}
				} else {
					offenders = append(offenders, rel)
				}
			}
			if rel == filepath.Join("internal", "xray", "validate.go") &&
				!strings.Contains(src, `"run", "-test", "-config"`) {
				offenders = append(offenders, rel+" (not check-only)")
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

// newDaemon builds a core with the real component but does not start it, so the
// tests below observe Component.Start itself: the product path of C-3.
func newDaemon(t *testing.T, m *ProcessManager) (*core.Core, *state.Store, *Component) {
	t.Helper()
	cfg := config.Default()
	cfg.Intent = config.IntentEnabled
	st := state.NewStore()
	c := core.New(cfg, logging.New(io.Discard, logging.LevelError), st)
	m.OnExit = func(info ExitInfo) {
		reason := fmt.Sprintf("%s: xray exited unexpectedly (pid %d, exit code %d)",
			EngineDownReason, info.PID, info.Code)
		if err := c.Degrade(reason); err != nil {
			t.Errorf("Degrade: %v", err)
		}
	}
	comp := NewComponent(m)
	if err := c.Register(comp); err != nil {
		t.Fatalf("register xray component: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = c.Stop(ctx)
	})
	return c, st, comp
}

// 19. C-3: the product path starts the engine from the persistent configuration,
// and daemon shutdown stops that child.
func TestComponentStartsEngineFromPersistentConfig(t *testing.T) {
	f := newFixture(t)
	f.writeConfig(testConfig)
	m := f.manager()
	c, _, _ := newDaemon(t, m)
	if err := c.Start(context.Background()); err != nil {
		t.Fatalf("core start: %v", err)
	}
	st, err := m.Status(ctxT(t))
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !st.Running || st.PID == 0 {
		t.Fatalf("the engine is not running after the daemon start: %+v", st)
	}
	if !pidAlive(st.PID) {
		t.Fatalf("the started child %d is not alive", st.PID)
	}
	if !lockHeld(t, f.lockPath) {
		t.Fatal("the launcher does not hold the lock")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("core stop: %v", err)
	}
	if pidAlive(st.PID) {
		t.Fatalf("the child %d survived the daemon shutdown", st.PID)
	}
	if lockHeld(t, f.lockPath) {
		t.Fatal("the lock was not released by the daemon shutdown")
	}
}

// 20. C-3: no configuration means no engine and no failure; the daemon stays
// ready.
func TestComponentWithoutConfigStartsNothing(t *testing.T) {
	f := newFixture(t)
	m := f.manager()
	c, _, _ := newDaemon(t, m)
	if err := c.Start(context.Background()); err != nil {
		t.Fatalf("core start without a configuration: %v", err)
	}
	if !c.Ready() {
		t.Fatal("the daemon is not ready without an engine configuration")
	}
	st, _ := m.Status(ctxT(t))
	if st.Running {
		t.Fatalf("an engine was started without a configuration: %+v", st)
	}
	if f.startCount() != 0 {
		t.Fatalf("%d child processes were created, want 0", f.startCount())
	}
	if lockHeld(t, f.lockPath) {
		t.Fatal("the probe left the lock held")
	}
}

// 21. C-3: a child that exits during startup is a start failure, not RUNNING, and
// it leaves no lock or runtime configuration behind.
func TestComponentStartFailureIsReported(t *testing.T) {
	f := newFixture(t)
	f.setMode("exit1")
	f.writeConfig(testConfig)
	m := f.manager()
	c, _, _ := newDaemon(t, m)
	if err := c.Start(context.Background()); err == nil {
		t.Fatal("the daemon start succeeded with a child that exits during startup")
	}
	if snap := c.Status(); snap.State != state.StateDegraded {
		t.Fatalf("state is %s, want DEGRADED", snap.State)
	}
	if st, _ := m.Status(ctxT(t)); st.Running {
		t.Fatalf("the failed child is reported as running: %+v", st)
	}
	if lockHeld(t, f.lockPath) {
		t.Fatal("the failed start left the lock held")
	}
	if left := runtimeConfigs(t, f.runtime); len(left) != 0 {
		t.Fatalf("the failed start left runtime configurations behind: %v", left)
	}
}

// 22. C-3 and D-16: an unexpected child exit publishes DEGRADED/ENGINE_DOWN, is
// not restarted automatically, and only an explicit start recovers the engine.
func TestComponentUnexpectedExitNeedsExplicitRecovery(t *testing.T) {
	f := newFixture(t)
	f.writeConfig(testConfig)
	m := f.manager()
	c, st, comp := newDaemon(t, m)
	if err := c.Start(context.Background()); err != nil {
		t.Fatalf("core start: %v", err)
	}
	status, err := m.Status(ctxT(t))
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if err := syscall.Kill(status.PID, syscall.SIGKILL); err != nil {
		t.Fatalf("kill the child: %v", err)
	}
	waitFor(t, "DEGRADED/ENGINE_DOWN", func() bool {
		snap := st.Snapshot()
		return snap.State == state.StateDegraded && strings.Contains(snap.Reason, EngineDownReason)
	})
	if !c.Ready() {
		t.Fatal("the daemon withdrew readiness after an unexpected engine exit")
	}
	time.Sleep(500 * time.Millisecond)
	if f.startCount() != 1 {
		t.Fatalf("%d starts, want 1: the engine was restarted automatically", f.startCount())
	}
	if lockHeld(t, f.lockPath) {
		t.Fatal("the lock was not released after the unexpected exit")
	}
	if err := comp.Start(context.Background()); err != nil {
		t.Fatalf("explicit recovery start: %v", err)
	}
	if f.startCount() != 2 {
		t.Fatalf("%d starts after the explicit recovery, want 2", f.startCount())
	}
	if got, _ := m.Status(ctxT(t)); !got.Running {
		t.Fatal("the engine is not running after the explicit recovery")
	}
}
