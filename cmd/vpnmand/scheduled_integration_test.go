package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/bootstrap"
	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/subscriptions"
)

const (
	scheduledHelperEnv      = "VNPM_SCHEDULED_HELPER"
	scheduledHelperDefaults = "VNPM_SCHEDULED_DEFAULTS"
	scheduledHelperLockDir  = "VNPM_SCHEDULED_LOCK_DIR"
	scheduledHelperLogDir   = "VNPM_SCHEDULED_LOG_DIR"
	scheduledHelperCrontab  = "VNPM_SCHEDULED_CRONTAB_PATH"
	integrationTestUUID     = "b831381d-6324-4d53-ad4f-8cda48b30811"
	integrationFeedVLESS    = "vless://" + integrationTestUUID + "@a.example:443?security=tls&sni=a.example#A"
	integrationFeedTrojan   = "trojan://pass@b.example:443?security=tls&sni=b.example#B"
)

// init turns the test binary into the scheduled one-shot vpnmand when the
// environment selects the helper mode. It runs before the testing package
// parses its own flags, so the real crontab argv reaches the real CLI parser.
func init() {
	if os.Getenv(scheduledHelperEnv) != "1" {
		return
	}
	env := environment{
		defaultsPath: os.Getenv(scheduledHelperDefaults),
		lockDir:      os.Getenv(scheduledHelperLockDir),
		logDir:       os.Getenv(scheduledHelperLogDir),
		crontabPath:  os.Getenv(scheduledHelperCrontab),
	}
	os.Exit(runWith(os.Args[1:], os.Stderr, nil, env))
}

func writeIntegrationSettings(t *testing.T, root string) *bootstrap.Result {
	t.Helper()
	defaultsDir := t.TempDir()
	defaultsPath := filepath.Join(defaultsDir, "settings.json")
	cfg := config.Default()
	cfg.Subscription.Autoupdate = config.Autoupdate{Enabled: true, IntervalHours: 6}
	body, err := config.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal settings: %v", err)
	}
	if err := os.WriteFile(defaultsPath, body, 0o600); err != nil {
		t.Fatalf("write defaults: %v", err)
	}
	persistent, err := bootstrap.InitPersistent(bootstrap.Options{Root: root, DefaultsPath: defaultsPath})
	if err != nil {
		t.Fatalf("InitPersistent: %v", err)
	}
	return persistent
}

// TestScheduledAutoupdateUsesConfiguredRoot is the deterministic one-shot
// integration test: the daemon writes the cron entry with a custom settings
// path, the line is executed by /bin/sh as crond does, the test binary runs the
// real -autoupdate path, and the update changes only the custom root while
// using the same candidate lock file.
func TestScheduledAutoupdateUsesConfiguredRoot(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh is not available to execute the crontab command")
	}
	root := filepath.Join(t.TempDir(), "custom root %#'x")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	persistent := writeIntegrationSettings(t, root)
	configPath := filepath.Join(root, "settings.json")
	workDir := t.TempDir()
	cronPath := filepath.Join(workDir, "crontab")
	lockDir := filepath.Join(workDir, "lock %#'x")
	logDir := filepath.Join(workDir, "log %#'x")
	for _, dir := range []string{filepath.Dir(cronPath), lockDir, logDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	feedPath := filepath.Join(t.TempDir(), "feed.txt")
	if err := os.WriteFile(feedPath, []byte(integrationFeedVLESS+"\n"+integrationFeedTrojan), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1_800_000_000, 0)
	candidate := config.NewCandidateStore(persistent.Store, persistent.Store.Root())
	mgr, err := subscriptions.New(subscriptions.Options{
		Store:       persistent.Store,
		Candidate:   candidate,
		CrontabPath: cronPath,
		ConfigPath:  configPath,
		LockDir:     lockDir,
		LogDir:      logDir,
		LockPath:    filepath.Join(lockDir, "subscriptions.lock"),
		BinaryPath:  exe,
		Now:         func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("subscriptions.New: %v", err)
	}
	sub, _, err := mgr.Add(context.Background(), subscriptions.Source{File: feedPath}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	servers, err := mgr.Servers(context.Background(), sub.ID)
	if err != nil || len(servers) != 2 {
		t.Fatalf("Servers: %v %+v", err, servers)
	}
	pinnedID := servers[0].ID
	update := candidate.Update(func(cfg *config.Config) error {
		cfg.SelectionMode = config.SelectionManual
		cfg.ManualServerID = &pinnedID
		return nil
	})
	if update.Err != nil {
		t.Fatalf("pin candidate selection: %v", update.Err)
	}
	if err := mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}

	lineData, err := os.ReadFile(cronPath)
	if err != nil {
		t.Fatalf("read crontab: %v", err)
	}
	line := ""
	for _, candidateLine := range strings.Split(string(lineData), "\n") {
		if strings.Contains(candidateLine, "# vpnmanager-autoupdate") {
			line = candidateLine
		}
	}
	if line == "" {
		t.Fatalf("managed cron line is missing: %q", string(lineData))
	}
	command := strings.SplitN(line, " ", 6)[5]
	// The custom root must not fall back to the package default path.
	if strings.Contains(command, "/etc/vpnmanager/settings.json") && configPath != "/etc/vpnmanager/settings.json" {
		t.Fatalf("cron command fell back to the default root: %q", command)
	}

	lockPath := filepath.Join(root, config.CandidateLockFileName)
	var lockBefore os.FileInfo
	if runtime.GOOS != "windows" {
		lockBefore, err = os.Stat(lockPath)
		if err != nil {
			t.Fatalf("candidate lock was not created in the custom root: %v", err)
		}
	}

	// The scheduled update replaces the server IDs and reconciles the pinned
	// candidate selection under the custom root candidate lock.
	if err := os.WriteFile(feedPath, []byte(integrationFeedTrojan+"\n"+integrationFeedVLESS), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(sh, "-c", command)
	cmd.Env = append(os.Environ(),
		scheduledHelperEnv+"=1",
		scheduledHelperDefaults+"="+filepath.Join(t.TempDir(), "defaults.json"),
		scheduledHelperLockDir+"="+lockDir,
		scheduledHelperLogDir+"="+logDir,
		scheduledHelperCrontab+"="+cronPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("scheduled command %q: %v: %s", command, err, out)
	}

	updated, err := mgr.Servers(context.Background(), sub.ID)
	if err != nil {
		t.Fatalf("Servers after update: %v", err)
	}
	if len(updated) != 2 {
		t.Fatalf("scheduled update did not replace the server set: %+v", updated)
	}
	snap, err := candidate.Load()
	if err != nil {
		t.Fatalf("candidate Load: %v", err)
	}
	if snap.Candidate.SelectionMode != config.SelectionManual || snap.Candidate.ManualServerID == nil {
		t.Fatalf("candidate selection was not reconciled by the scheduled process: %+v", snap.Candidate)
	}
	if *snap.Candidate.ManualServerID == pinnedID {
		t.Fatalf("candidate still points at the old server ID %q", pinnedID)
	}
	if runtime.GOOS != "windows" {
		lockAfter, err := os.Stat(lockPath)
		if err != nil {
			t.Fatalf("candidate lock missing after scheduled update: %v", err)
		}
		if !os.SameFile(lockBefore, lockAfter) {
			t.Fatal("the scheduled process replaced the candidate lock file")
		}
	}
}

// TestScheduledAutoupdateFailsExplicitlyWhenRootUnavailable proves that an
// unusable configured root stops the one-shot process instead of using the
// package default root.
func TestScheduledAutoupdateFailsExplicitlyWhenRootUnavailable(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh is not available to execute the crontab command")
	}
	workDir := t.TempDir()
	lockDir := filepath.Join(workDir, "lock")
	logDir := filepath.Join(workDir, "log")
	cronDir := filepath.Join(workDir, "cron")
	for _, dir := range []string{lockDir, logDir, cronDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cronPath := filepath.Join(cronDir, "root")
	blocker := filepath.Join(workDir, "not-a-directory")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	badConfig := filepath.Join(blocker, "settings.json")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(sh, "-c", "exec '"+strings.ReplaceAll(exe, "'", `'\''`)+"' -autoupdate -config '"+badConfig+"' -lock-dir '"+lockDir+"' -log-dir '"+logDir+"'")
	cmd.Env = append(os.Environ(),
		scheduledHelperEnv+"=1",
		scheduledHelperDefaults+"="+filepath.Join(workDir, "defaults.json"),
		scheduledHelperLockDir+"="+lockDir,
		scheduledHelperLogDir+"="+logDir,
		scheduledHelperCrontab+"="+cronPath,
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("one-shot process succeeded with an unusable root: %s", out)
	}
	if !strings.Contains(string(out), "subscription storage is not available") {
		t.Fatalf("failure was not explicit: %s", out)
	}
	if _, statErr := os.Stat(filepath.Join(workDir, "defaults.json")); !os.IsNotExist(statErr) {
		t.Fatalf("the default root was used after the configured root failed: %v", statErr)
	}
}
