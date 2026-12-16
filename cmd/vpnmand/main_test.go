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
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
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

// vpnmand writes the approved application log file while keeping stderr for
// OpenWrt system logging, and closes the file before runWith returns.
func TestRunWritesApplicationLogFile(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	var buf syncBuffer
	if code := runWith(l.args("-log-dir", env.logDir), &buf, closedChannel(), env); code != 0 {
		t.Fatalf("exit code = %d: %s", code, buf.String())
	}
	body, err := os.ReadFile(filepath.Join(env.logDir, "vpnmanager.log"))
	if err != nil {
		t.Fatalf("application log not created: %v", err)
	}
	text := string(body)
	for _, want := range []string{"settings file published", "daemon started in foreground", "daemon stopped"} {
		if !strings.Contains(text, want) {
			t.Fatalf("application log does not contain %q: %s", want, text)
		}
	}
	if text != buf.String() {
		t.Fatalf("file and system log diverge\nfile=%q\nstderr=%q", text, buf.String())
	}
}

// A log file path failure is reported through system logging and does not
// stop the daemon or suppress its normal stderr log.
func TestRunLogFileFailureKeepsSystemLogging(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)
	blocked := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocked, []byte("blocked"), 0o600); err != nil {
		t.Fatal(err)
	}
	var buf syncBuffer
	if code := runWith(l.args("-log-dir", blocked), &buf, closedChannel(), env); code != 0 {
		t.Fatalf("exit code = %d, expected diagnostic mode 0: %s", code, buf.String())
	}
	out := buf.String()
	for _, want := range []string{"application log file is not available", "daemon started in foreground", "daemon stopped"} {
		if !strings.Contains(out, want) {
			t.Fatalf("system log does not contain %q: %s", want, out)
		}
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

// The three path overrides must not move the packaged defaults.
func TestPackageEnvironmentDefaults(t *testing.T) {
	env := packageEnvironment()
	want := map[string]string{
		"crontab_path": "/etc/crontabs/root",
		"lock_dir":     "/var/run/vpn-manager",
		"log_dir":      "/var/log/vpnmanager",
		"defaults":     "/usr/share/vpnmanager/defaults/settings.json",
	}
	got := map[string]string{
		"crontab_path": env.crontabPath,
		"lock_dir":     env.lockDir,
		"log_dir":      env.logDir,
		"defaults":     env.defaultsPath,
	}
	for name, value := range want {
		if got[name] != value {
			t.Fatalf("%s = %q, expected %q", name, got[name], value)
		}
	}
}

// The overrides reach the running daemon: the subscription crontab, the lock
// directory and the log directory move, and the environment defaults stay
// untouched.
func TestPathFlagsOverrideDefaults(t *testing.T) {
	l := newLayout(t)
	env := testEnvironment(t)

	root := t.TempDir()
	cronDir := filepath.Join(root, "crontabs")
	if err := os.MkdirAll(cronDir, 0o700); err != nil {
		t.Fatal(err)
	}
	cronFile := filepath.Join(cronDir, "root")
	const foreign = "*/5 * * * * /usr/bin/true\n"
	if err := os.WriteFile(cronFile, []byte(foreign), 0o600); err != nil {
		t.Fatal(err)
	}
	lockDir := filepath.Join(root, "lock")
	logDir := filepath.Join(root, "log")

	var buf syncBuffer
	args := l.args("-crontab-path", cronFile, "-lock-dir", lockDir, "-log-dir", logDir)
	if code := runWith(args, &buf, closedChannel(), env); code != 0 {
		t.Fatalf("exit code = %d, expected 0: %s", code, buf.String())
	}

	out := buf.String()
	for _, want := range []string{cronFile, lockDir, logDir} {
		if !strings.Contains(out, want) {
			t.Fatalf("startup log does not report %q: %s", want, out)
		}
	}
	if body, err := os.ReadFile(cronFile); err != nil || string(body) != foreign {
		t.Fatalf("the override crontab was not preserved: %q %v", body, err)
	}
	for _, dir := range []string{lockDir, logDir} {
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			t.Fatalf("directory %s not created by the override: %v", dir, err)
		}
	}
	for _, path := range []string{env.crontabPath, env.lockDir, env.logDir} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("the environment default %s was used despite the override: %v", path, err)
		}
	}
}

// The startup configuration path follows -config: the daemon must read the
// same generated file the engine publishes, not a fixed package path.
func TestProcessOptionsConfigFollowsSettingsRoot(t *testing.T) {
	env := testEnvironment(t)
	root := t.TempDir()
	cfgRoot := filepath.Join(root, "etc")
	opts := processOptions(env, cfgRoot, filepath.Join(root, "run"), "/usr/bin/xray")
	want := filepath.Join(cfgRoot, "xray", "config.json")
	if opts.ConfigPath != want {
		t.Fatalf("ConfigPath = %q, expected %q", opts.ConfigPath, want)
	}
	if opts.RuntimeDir != filepath.Join(root, "run") {
		t.Fatalf("RuntimeDir = %q", opts.RuntimeDir)
	}
}

// Every lock, PID and log path follows the resolved directories.
func TestDerivedPathsFollowOverrides(t *testing.T) {
	env := environment{
		lockDir: filepath.Join("root", "lock"),
		logDir:  filepath.Join("root", "log"),
	}
	paths := pathsFor(env)
	checks := map[string]struct{ got, want string }{
		"subscription lock": {paths.subscriptionLock, filepath.Join("root", "lock", "subscriptions.lock")},
		"xray lock":         {paths.xrayLock, filepath.Join("root", "lock", xray.LockFileName)},
		"xray pid":          {paths.xrayPID, filepath.Join("root", "lock", xray.PIDFileName)},
		"application log":   {paths.appLog, filepath.Join("root", "log", "vpnmanager.log")},
		"access log":        {paths.accessLog, filepath.Join("root", "log", "xray", "access.log")},
		"error log":         {paths.errorLog, filepath.Join("root", "log", "xray", "error.log")},
	}
	for name, c := range checks {
		if c.got != c.want {
			t.Fatalf("%s = %q, expected %q", name, c.got, c.want)
		}
	}
}

// The ProcessManager receives the overridden lock and PID paths.
func TestProcessOptionsUsesOverrides(t *testing.T) {
	env := environment{
		lockDir: filepath.Join("root", "lock"),
		logDir:  filepath.Join("root", "log"),
	}
	binary := filepath.Join("root", "bin", "xray")
	runtimeDir := filepath.Join("root", "run")
	opts := processOptions(env, "root", runtimeDir, binary)

	checks := map[string]struct{ got, want string }{
		"binary":      {opts.BinaryPath, binary},
		"config path": {opts.ConfigPath, filepath.Join("root", "xray", "config.json")},
		"runtime dir": {opts.RuntimeDir, runtimeDir},
		"lock path":   {opts.LockPath, filepath.Join("root", "lock", xray.LockFileName)},
		"pid path":    {opts.PIDPath, filepath.Join("root", "lock", xray.PIDFileName)},
	}
	for name, c := range checks {
		if c.got != c.want {
			t.Fatalf("%s = %q, expected %q", name, c.got, c.want)
		}
	}
}

// Invalid overrides stop the daemon before it touches any path.
func TestInvalidPathFlagsFailAtStartup(t *testing.T) {
	cronAsDir := filepath.Join(t.TempDir(), "root")
	if err := os.MkdirAll(cronAsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"empty lock dir", []string{"-lock-dir", ""}, "-lock-dir: empty path"},
		{"relative log dir", []string{"-log-dir", "logs"}, "-log-dir: \"logs\" is not an absolute path"},
		{"empty crontab", []string{"-crontab-path", ""}, "-crontab-path: empty path"},
		{"missing crontab directory", []string{"-crontab-path", filepath.Join(t.TempDir(), "absent", "root")}, "-crontab-path: directory"},
		{"crontab is a directory", []string{"-crontab-path", cronAsDir}, "is a directory"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			l := newLayout(t)
			env := testEnvironment(t)
			var buf syncBuffer
			if code := runWith(l.args(tc.args...), &buf, closedChannel(), env); code != 2 {
				t.Fatalf("exit code = %d, expected 2: %s", code, buf.String())
			}
			if !strings.Contains(buf.String(), tc.want) {
				t.Fatalf("message does not contain %q: %s", tc.want, buf.String())
			}
			for _, path := range []string{env.crontabPath, env.lockDir, env.logDir} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("path %s was used after a refused override: %v", path, err)
				}
			}
		})
	}
}

// An unusable lock or log directory keeps the daemon not ready and never moves
// it to the package path or to the environment default (H-09).
func TestUnusableRuntimeDirectoriesAreNotReady(t *testing.T) {
	cases := []struct {
		flag string
		dir  func(environment) string
	}{
		{"-lock-dir", func(env environment) string { return env.lockDir }},
		{"-log-dir", func(env environment) string { return env.logDir }},
	}
	for _, tc := range cases {
		t.Run(tc.flag, func(t *testing.T) {
			l := newLayout(t)
			env := testEnvironment(t)
			blocked := filepath.Join(t.TempDir(), "not-a-directory")
			if err := os.WriteFile(blocked, []byte("not a directory"), 0o600); err != nil {
				t.Fatal(err)
			}

			var buf syncBuffer
			if code := runWith(l.args(tc.flag, blocked), &buf, closedChannel(), env); code != 0 {
				t.Fatalf("exit code = %d, expected 0 (diagnostic mode): %s", code, buf.String())
			}
			out := buf.String()
			for _, want := range []string{"runtime storage is not available", "ready=false"} {
				if !strings.Contains(out, want) {
					t.Fatalf("log does not contain %q: %s", want, out)
				}
			}
			if _, err := os.Stat(tc.dir(env)); !os.IsNotExist(err) {
				t.Fatalf("the environment default was used after a failed override: %v", err)
			}
		})
	}
}
