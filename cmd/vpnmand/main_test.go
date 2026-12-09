package main

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
)

// syncBuffer is safe to read while another goroutine writes to it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// closedChannel ends the daemon wait in tests without real signals.
func closedChannel() <-chan struct{} {
	done := make(chan struct{})
	close(done)
	return done
}

// testEnvironment points package paths at temporary directories.
func testEnvironment(t *testing.T) environment {
	t.Helper()
	dir := t.TempDir()
	return environment{
		defaultsPath: filepath.Join("..", "..", "files", "usr", "share", "vpnmanager", "defaults", "settings.json"),
		lockDir:      filepath.Join(dir, "vpn-manager"),
		logDir:       filepath.Join(dir, "log"),
		crontabPath:  filepath.Join(dir, "crontabs-root"),
	}
}

// layout is a temporary persistent root plus runtime directory.
type layout struct {
	dir        string
	configPath string
	runtimeDir string
}

func newLayout(t *testing.T) layout {
	t.Helper()
	dir := t.TempDir()
	return layout{
		dir:        dir,
		configPath: filepath.Join(dir, "settings.json"),
		runtimeDir: filepath.Join(dir, "runtime"),
	}
}

func (l layout) args(extra ...string) []string {
	args := []string{"-ubus-socket", "", "-config", l.configPath, "-runtime-dir", l.runtimeDir}
	return append(args, extra...)
}

func TestVersionFlag(t *testing.T) {
	var buf bytes.Buffer
	if code := run([]string{"-version"}, &buf); code != 0 {
		t.Fatalf("exit code = %d, expected 0", code)
	}
	if !strings.Contains(buf.String(), Version) {
		t.Fatalf("version not printed: %q", buf.String())
	}
}

func TestUnknownFlag(t *testing.T) {
	var buf bytes.Buffer
	if code := run([]string{"-nftables"}, &buf); code != 2 {
		t.Fatalf("exit code = %d, expected 2", code)
	}
}

// The superseded -state-dir flag must not be accepted any more.
func TestStateDirFlagRemoved(t *testing.T) {
	var buf bytes.Buffer
	if code := run([]string{"-state-dir", "/var/lib/vpnmanager"}, &buf); code != 2 {
		t.Fatalf("exit code = %d, expected 2 for the removed flag", code)
	}
}

func TestBadLogLevel(t *testing.T) {
	var buf bytes.Buffer
	if code := run([]string{"-log-level", "trace"}, &buf); code != 2 {
		t.Fatalf("exit code = %d, expected 2", code)
	}
}

// First start publishes settings.json from the packaged defaults and keeps the
// daemon running with intent=disabled.
func TestFirstStartPublishesSettings(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)

	var buf syncBuffer
	code := runWith(l.args(), &buf, closedChannel(), env)
	if code != 0 {
		t.Fatalf("exit code = %d, expected 0: %s", code, buf.String())
	}
	out := buf.String()
	for _, want := range []string{"settings file published", "daemon started in foreground", "ready=true", "DISABLED_BY_USER"} {
		if !strings.Contains(out, want) {
			t.Fatalf("log does not contain %q: %s", want, out)
		}
	}

	body, err := os.ReadFile(l.configPath)
	if err != nil {
		t.Fatalf("settings.json not created: %v", err)
	}
	cfg, err := config.ParseBytes(body)
	if err != nil {
		t.Fatalf("published settings invalid: %v", err)
	}
	if cfg.Intent != config.IntentDisabled {
		t.Fatalf("unexpected intent: %+v", cfg)
	}
	if _, err := os.Stat(filepath.Join(l.runtimeDir, "runtime.json")); err != nil {
		t.Fatalf("runtime snapshot not written: %v", err)
	}
	if _, err := os.Stat(filepath.Join(l.runtimeDir, "tx")); err != nil {
		t.Fatalf("runtime tx directory not created: %v", err)
	}
}

// H-09: an unavailable runtime directory keeps the daemon reachable but not
// ready, and never falls back to another directory.
func TestRuntimeUnavailableIsNotReady(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	if err := os.WriteFile(l.runtimeDir, []byte("blocked"), 0o600); err != nil {
		t.Fatal(err)
	}

	var buf syncBuffer
	code := runWith(l.args(), &buf, closedChannel(), env)
	if code != 0 {
		t.Fatalf("exit code = %d, expected 0 (diagnostic mode): %s", code, buf.String())
	}
	out := buf.String()
	for _, want := range []string{"runtime storage is not available", "runtime storage is unavailable: daemon is not ready", "ready=false", "DEGRADED"} {
		if !strings.Contains(out, want) {
			t.Fatalf("log does not contain %q: %s", want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(l.dir, "runtime.json")); !os.IsNotExist(err) {
		t.Fatalf("runtime snapshot must not be written outside the runtime directory: %v", err)
	}
	// Persistent storage still works: settings were published there.
	if _, err := os.Stat(l.configPath); err != nil {
		t.Fatalf("settings.json not created: %v", err)
	}
}

// Invalid settings keep the daemon in diagnostic mode and are left untouched.
func TestInvalidSettingsDiagnosticMode(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	broken := `{"schema_version":1,"intent":"maybe"}`
	if err := os.WriteFile(l.configPath, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}

	var buf syncBuffer
	code := runWith(l.args(), &buf, closedChannel(), env)
	if code != 0 {
		t.Fatalf("exit code = %d, expected 0: %s", code, buf.String())
	}
	out := buf.String()
	for _, want := range []string{"VM_ERR_VALIDATION", "ready=false", "DEGRADED"} {
		if !strings.Contains(out, want) {
			t.Fatalf("log does not contain %q: %s", want, out)
		}
	}
	body, err := os.ReadFile(l.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != broken {
		t.Fatalf("invalid settings were rewritten: %q", body)
	}
}

// Missing defaults are reported and no empty settings file is created.
func TestMissingDefaultsDiagnosticMode(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	env.defaultsPath = filepath.Join(t.TempDir(), "absent.json")

	var buf syncBuffer
	code := runWith(l.args(), &buf, closedChannel(), env)
	if code != 0 {
		t.Fatalf("exit code = %d, expected 0: %s", code, buf.String())
	}
	if !strings.Contains(buf.String(), "VM_ERR_NOT_FOUND") {
		t.Fatalf("missing defaults not reported: %s", buf.String())
	}
	if _, err := os.Stat(l.configPath); !os.IsNotExist(err) {
		t.Fatalf("settings.json must not be created without defaults: %v", err)
	}
	if !strings.Contains(buf.String(), "ready=false") {
		t.Fatalf("daemon must not report readiness: %s", buf.String())
	}
}

// The runtime snapshot is written into the runtime directory and never changes
// the persistent settings file.
func TestRuntimeSnapshotDoesNotTouchSettings(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	settings := `{"schema_version":1,"intent":"enabled"}`
	if err := os.WriteFile(l.configPath, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(l.configPath)
	if err != nil {
		t.Fatal(err)
	}

	var buf syncBuffer
	if code := runWith(l.args(), &buf, closedChannel(), env); code != 0 {
		t.Fatalf("exit code = %d: %s", code, buf.String())
	}

	after, err := os.ReadFile(l.configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("persistent settings changed: before %q after %q", before, after)
	}

	runtimeBody, err := os.ReadFile(filepath.Join(l.runtimeDir, "runtime.json"))
	if err != nil {
		t.Fatalf("runtime snapshot not written: %v", err)
	}
	var snap state.Snapshot
	if err := json.Unmarshal(runtimeBody, &snap); err != nil {
		t.Fatalf("runtime snapshot is not a valid snapshot: %v", err)
	}
	if snap.State == state.StateActive {
		t.Fatalf("runtime snapshot must not claim ACTIVE: %s", runtimeBody)
	}
	if snap.State != state.StateStarting {
		t.Fatalf("state = %q, expected STARTING for a valid enabled intent", snap.State)
	}
}

// A restart does not turn the previous runtime snapshot into evidence of an
// active VPN: the state is recomputed from settings.
func TestRestartRecomputesState(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	settings := `{"schema_version":1,"intent":"enabled"}`
	if err := os.WriteFile(l.configPath, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}

	var first syncBuffer
	if code := runWith(l.args(), &first, closedChannel(), env); code != 0 {
		t.Fatalf("first run exit code = %d: %s", code, first.String())
	}
	// Simulate a reboot: the runtime directory is volatile and disappears.
	if err := os.RemoveAll(l.runtimeDir); err != nil {
		t.Fatal(err)
	}

	var second syncBuffer
	if code := runWith(l.args(), &second, closedChannel(), env); code != 0 {
		t.Fatalf("second run exit code = %d: %s", code, second.String())
	}
	runtimeBody, err := os.ReadFile(filepath.Join(l.runtimeDir, "runtime.json"))
	if err != nil {
		t.Fatalf("runtime snapshot not recreated: %v", err)
	}
	var snap state.Snapshot
	if err := json.Unmarshal(runtimeBody, &snap); err != nil {
		t.Fatal(err)
	}
	if snap.State != state.StateStarting {
		t.Fatalf("state = %q, expected STARTING after restart", snap.State)
	}
	if strings.Contains(string(runtimeBody), string(state.StateActive)) {
		t.Fatalf("runtime snapshot claims ACTIVE: %s", runtimeBody)
	}
}

// SIGHUP is logged and does not stop the daemon; SIGINT/SIGTERM remain the
// normal shutdown path through signal.NotifyContext.
func TestSIGHUPIsLoggedAndDoesNotStopDaemon(t *testing.T) {
	var buf syncBuffer
	log := logging.New(&buf, logging.LevelInfo)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	hup := make(chan os.Signal, 1)
	finished := make(chan struct{})
	go func() {
		waitForSignals(ctx, log, hup)
		close(finished)
	}()

	hup <- syscall.SIGHUP

	deadline := time.Now().Add(2 * time.Second)
	for !strings.Contains(buf.String(), "SIGHUP") {
		if time.Now().After(deadline) {
			t.Fatalf("SIGHUP not logged: %q", buf.String())
		}
		time.Sleep(5 * time.Millisecond)
	}
	select {
	case <-finished:
		t.Fatal("the daemon stopped on SIGHUP")
	default:
	}

	cancel()
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("signal wait did not finish after cancellation")
	}
}

func TestSIGTERMStopsDaemon(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	if err := os.WriteFile(l.configPath, []byte(`{"schema_version":1,"intent":"disabled"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	var buf syncBuffer
	code := runWith(l.args(), &buf, closedChannel(), env)
	if code != 0 {
		t.Fatalf("exit code = %d, expected 0: %s", code, buf.String())
	}
	out := buf.String()
	for _, want := range []string{"ubus transport disabled", "termination signal received", "daemon stopped"} {
		if !strings.Contains(out, want) {
			t.Fatalf("log does not contain %q: %s", want, out)
		}
	}
}
