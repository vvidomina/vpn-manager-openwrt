package bootstrap

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const defaultsJSON = `{
  "schema_version": 1,
  "intent": "disabled",
  "strategy": "random",
  "selection_mode": "auto",
  "manual_server_id": null,
  "direct_on_failure": true,
  "subscription": {"autoupdate": {"enabled": false, "interval_hours": 24}},
  "udp": {"allowlist": []},
  "ui": {"show_advanced": false}
}
`

// fixture is a temporary persistent root and defaults file.
type fixture struct {
	root     string
	defaults string
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	dir := t.TempDir()
	defaults := filepath.Join(dir, "defaults.json")
	if err := os.WriteFile(defaults, []byte(defaultsJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(dir, "etc-vpnmanager")
	return fixture{root: root, defaults: defaults}
}

func (f fixture) init(t *testing.T) (*Result, error) {
	t.Helper()
	return InitPersistent(Options{Root: f.root, DefaultsPath: f.defaults})
}

func (f fixture) write(t *testing.T, name, body string) {
	t.Helper()
	if err := os.MkdirAll(f.root, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.root, name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) read(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(f.root, filepath.FromSlash(name)))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(data)
}

func (f fixture) exists(name string) bool {
	_, err := os.Lstat(filepath.Join(f.root, filepath.FromSlash(name)))
	return err == nil
}

func TestFirstStartPublishesSettingsFromDefaults(t *testing.T) {
	f := newFixture(t)
	res, err := f.init(t)
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	if !res.CreatedSettings || res.Migrated {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.Settings.Intent != config.IntentDisabled {
		t.Fatalf("unexpected settings: %+v", res.Settings)
	}
	body := f.read(t, SettingsFile)
	cfg, err := config.ParseBytes([]byte(body))
	if err != nil {
		t.Fatalf("published settings are invalid: %v", err)
	}
	if cfg.Intent != config.IntentDisabled {
		t.Fatalf("unexpected published intent: %+v", cfg)
	}
	for _, dir := range []string{LastGoodDir, BackupDir} {
		info, statErr := os.Stat(filepath.Join(f.root, dir))
		if statErr != nil {
			t.Fatalf("%s not created: %v", dir, statErr)
		}
		if !info.IsDir() {
			t.Fatalf("%s is not a directory", dir)
		}
		if runtime.GOOS != "windows" && info.Mode().Perm() != 0o700 {
			t.Fatalf("%s mode = %v, expected 0700", dir, info.Mode().Perm())
		}
	}
	// No invented persistent files: schema.json and empty data files are not
	// created without a canonical schema in the current contract.
	for _, name := range []string{"schema.json", "servers.json", "subscriptions.json", "audit.jsonl"} {
		if f.exists(name) {
			t.Fatalf("%s must not be created by Storage", name)
		}
	}
	if runtime.GOOS != "windows" {
		info, statErr := os.Stat(filepath.Join(f.root, SettingsFile))
		if statErr != nil {
			t.Fatal(statErr)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("settings mode = %v, expected 0600", info.Mode().Perm())
		}
	}
}

func TestExistingSettingsAreNotOverwritten(t *testing.T) {
	f := newFixture(t)
	custom := `{"schema_version":1,"intent":"enabled","strategy":"leastLoad"}`
	f.write(t, SettingsFile, custom)
	res, err := f.init(t)
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	if res.CreatedSettings || res.Migrated {
		t.Fatalf("existing settings must be reused: %+v", res)
	}
	if got := f.read(t, SettingsFile); got != custom {
		t.Fatalf("settings overwritten: %q", got)
	}
	if res.Settings.Intent != config.IntentEnabled || res.Settings.Strategy != config.StrategyLeastLoad {
		t.Fatalf("unexpected settings: %+v", res.Settings)
	}
}

// Scenario 1: only the legacy config.json exists.
func TestMigratesLegacyConfig(t *testing.T) {
	f := newFixture(t)
	legacy := `{"schema_version":1,"intent":"enabled","strategy":"leastPing","direct_on_failure":false,"udp_allowlist":[{"from":443,"to":443}]}`
	f.write(t, LegacyConfigFile, legacy)

	res, err := f.init(t)
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	if !res.CreatedSettings || !res.Migrated {
		t.Fatalf("unexpected result: %+v", res)
	}
	if res.Settings.Intent != config.IntentEnabled || res.Settings.Strategy != config.StrategyLeastPing || res.Settings.DirectOnFail {
		t.Fatalf("mapped settings are wrong: %+v", res.Settings)
	}
	if len(res.Settings.UDP.Allowlist) != 1 || res.Settings.UDP.Allowlist[0].From != 443 {
		t.Fatalf("allowlist not mapped: %+v", res.Settings.UDP.Allowlist)
	}
	if got := f.read(t, LegacyConfigFile); got != legacy {
		t.Fatalf("legacy file modified: %q", got)
	}
	backup := f.read(t, BackupDir+"/"+MigrationBackupFile)
	if backup != legacy {
		t.Fatalf("backup does not match the legacy file: %q", backup)
	}
	published, err := config.ParseBytes([]byte(f.read(t, SettingsFile)))
	if err != nil {
		t.Fatalf("published settings invalid: %v", err)
	}
	if published.Intent != config.IntentEnabled {
		t.Fatalf("unexpected published settings: %+v", published)
	}
}

// Scenario 3: both files exist, settings.json wins.
func TestBothFilesSettingsWins(t *testing.T) {
	f := newFixture(t)
	settings := `{"schema_version":1,"intent":"disabled"}`
	legacy := `{"schema_version":1,"intent":"enabled"}`
	f.write(t, SettingsFile, settings)
	f.write(t, LegacyConfigFile, legacy)

	res, err := f.init(t)
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	if res.Migrated || res.CreatedSettings {
		t.Fatalf("migration must not run: %+v", res)
	}
	if got := f.read(t, SettingsFile); got != settings {
		t.Fatalf("settings overwritten by legacy values: %q", got)
	}
	if got := f.read(t, LegacyConfigFile); got != legacy {
		t.Fatalf("legacy file modified: %q", got)
	}
	if f.exists(BackupDir + "/" + MigrationBackupFile) {
		t.Fatal("migration backup must not be created when no migration happens")
	}
}

// Scenario 4: the legacy file is invalid; nothing is migrated or published.
func TestInvalidLegacyFileIsNotMigrated(t *testing.T) {
	f := newFixture(t)
	legacy := `{"schema_version":1,"intent":"broken"}`
	f.write(t, LegacyConfigFile, legacy)

	if _, err := f.init(t); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("expected VM_ERR_VALIDATION, got %v", err)
	}
	if f.exists(SettingsFile) {
		t.Fatal("settings.json must not be created from an invalid legacy file")
	}
	if got := f.read(t, LegacyConfigFile); got != legacy {
		t.Fatalf("legacy file modified: %q", got)
	}
}

// Scenario 5: the working settings file is invalid; it is never replaced.
func TestInvalidSettingsAreNotReplaced(t *testing.T) {
	f := newFixture(t)
	broken := `{"schema_version":1,"strategy":"fastest"}`
	f.write(t, SettingsFile, broken)

	if _, err := f.init(t); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("expected VM_ERR_VALIDATION, got %v", err)
	}
	if got := f.read(t, SettingsFile); got != broken {
		t.Fatalf("invalid settings were replaced: %q", got)
	}
}

// Scenario 6: defaults are missing.
func TestMissingDefaultsRefused(t *testing.T) {
	f := newFixture(t)
	if err := os.Remove(f.defaults); err != nil {
		t.Fatal(err)
	}
	if _, err := f.init(t); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("expected VM_ERR_NOT_FOUND, got %v", err)
	}
	if f.exists(SettingsFile) {
		t.Fatal("settings.json must not be created without defaults")
	}
}

// Scenario 7: defaults are invalid.
func TestInvalidDefaultsRefused(t *testing.T) {
	f := newFixture(t)
	if err := os.WriteFile(f.defaults, []byte(`{"schema_version":1,"intent":"maybe"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := f.init(t); err == nil {
		t.Fatal("expected an error for invalid defaults")
	}
	if f.exists(SettingsFile) {
		t.Fatal("settings.json must not be created from invalid defaults")
	}
}

// Scenario 8: the migration backup cannot be written.
func TestMigrationRefusedWhenBackupFails(t *testing.T) {
	f := newFixture(t)
	legacy := `{"schema_version":1,"intent":"enabled"}`
	f.write(t, LegacyConfigFile, legacy)
	// A directory at the backup path makes the atomic write fail.
	backupPath := filepath.Join(f.root, BackupDir, MigrationBackupFile)
	if err := os.MkdirAll(backupPath, 0o700); err != nil {
		t.Fatal(err)
	}

	if _, err := f.init(t); err == nil {
		t.Fatal("expected an error when the backup cannot be written")
	}
	if f.exists(SettingsFile) {
		t.Fatal("settings.json must not be published without a verified backup")
	}
	if got := f.read(t, LegacyConfigFile); got != legacy {
		t.Fatalf("legacy file modified: %q", got)
	}
}

// Scenario 9: the atomic replacement fails.
func TestMigrationRefusedWhenPublishFails(t *testing.T) {
	f := newFixture(t)
	legacy := `{"schema_version":1,"intent":"enabled"}`
	f.write(t, LegacyConfigFile, legacy)
	if err := os.MkdirAll(filepath.Join(f.root, SettingsFile), 0o700); err != nil {
		t.Fatal(err)
	}

	if _, err := f.init(t); err == nil {
		t.Fatal("expected an error when the publish step fails")
	}
	if got := f.read(t, LegacyConfigFile); got != legacy {
		t.Fatalf("legacy file modified: %q", got)
	}
	// The failing publish left a directory, not a partial settings document.
	info, err := os.Stat(filepath.Join(f.root, SettingsFile))
	if err != nil || !info.IsDir() {
		t.Fatalf("unexpected target state: %v %v", info, err)
	}
}

// Scenarios 10 and 11: an interrupted migration is repeated safely and a
// completed migration is never repeated.
func TestMigrationIsIdempotent(t *testing.T) {
	f := newFixture(t)
	legacy := `{"schema_version":1,"intent":"enabled","strategy":"roundRobin"}`
	f.write(t, LegacyConfigFile, legacy)

	first, err := f.init(t)
	if err != nil {
		t.Fatalf("first init: %v", err)
	}
	published := f.read(t, SettingsFile)

	second, err := f.init(t)
	if err != nil {
		t.Fatalf("second init: %v", err)
	}
	if second.CreatedSettings || second.Migrated {
		t.Fatalf("migration repeated: %+v", second)
	}
	if got := f.read(t, SettingsFile); got != published {
		t.Fatalf("settings changed on the second run: %q", got)
	}
	if second.Settings.Intent != first.Settings.Intent || second.Settings.Strategy != first.Settings.Strategy {
		t.Fatalf("settings differ between runs: %+v / %+v", first.Settings, second.Settings)
	}

	// A user edit after migration is preserved.
	edited := `{"schema_version":1,"intent":"disabled","strategy":"leastPing"}`
	f.write(t, SettingsFile, edited)
	if _, err := f.init(t); err != nil {
		t.Fatalf("third init: %v", err)
	}
	if got := f.read(t, SettingsFile); got != edited {
		t.Fatalf("user edit overwritten: %q", got)
	}
}

// Scenario 12: unknown and superseded legacy fields are dropped.
func TestLegacySupersededFieldsAreDropped(t *testing.T) {
	f := newFixture(t)
	f.write(t, LegacyConfigFile, `{"schema_version":1,"intent":"enabled","monitor":{},"recovery":true,"last_working_server":"srv_1"}`)
	res, err := f.init(t)
	if err != nil {
		t.Fatalf("init: %v", err)
	}
	if !res.Migrated {
		t.Fatal("migration did not run")
	}
	published := f.read(t, SettingsFile)
	for _, banned := range []string{"monitor", "recovery", "last_working_server"} {
		if strings.Contains(published, banned) {
			t.Fatalf("superseded field %q published: %s", banned, published)
		}
	}
}

// Concurrent initializers must publish one valid document.
func TestConcurrentInitialization(t *testing.T) {
	f := newFixture(t)
	const workers = 6
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		created  int
		failures []error
	)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := InitPersistent(Options{Root: f.root, DefaultsPath: f.defaults})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failures = append(failures, err)
				return
			}
			if res.CreatedSettings {
				created++
			}
		}()
	}
	wg.Wait()
	if len(failures) != 0 {
		t.Fatalf("unexpected errors: %v", failures)
	}
	if created != 1 {
		t.Fatalf("settings created %d times, expected exactly 1", created)
	}
	if _, err := config.ParseBytes([]byte(f.read(t, SettingsFile))); err != nil {
		t.Fatalf("published settings invalid: %v", err)
	}
}

func TestRuntimeLayout(t *testing.T) {
	dir := t.TempDir()
	runtimeDir := filepath.Join(dir, "vpnmanager")
	lockDir := filepath.Join(dir, "vpn-manager")
	logDir := filepath.Join(dir, "log")

	store, err := InitRuntime(runtimeDir, lockDir, logDir)
	if err != nil {
		t.Fatalf("runtime init: %v", err)
	}
	if store.Root() != runtimeDir {
		t.Fatalf("unexpected runtime root: %s", store.Root())
	}
	for _, path := range []string{runtimeDir, filepath.Join(runtimeDir, TxDir), lockDir, logDir, filepath.Join(logDir, XrayLogDir)} {
		info, statErr := os.Stat(path)
		if statErr != nil {
			t.Fatalf("%s not created: %v", path, statErr)
		}
		if !info.IsDir() {
			t.Fatalf("%s is not a directory", path)
		}
	}
	if runtime.GOOS != "windows" {
		want := map[string]os.FileMode{runtimeDir: 0o700, filepath.Join(runtimeDir, TxDir): 0o700, lockDir: 0o700, logDir: 0o755, filepath.Join(logDir, XrayLogDir): 0o755}
		for path, mode := range want {
			info, statErr := os.Stat(path)
			if statErr != nil {
				t.Fatal(statErr)
			}
			if info.Mode().Perm() != mode {
				t.Fatalf("%s mode = %v, expected %v", path, info.Mode().Perm(), mode)
			}
		}
	}
	body, err := os.ReadFile(filepath.Join(runtimeDir, RuntimeFile))
	if err != nil {
		t.Fatalf("runtime snapshot not written: %v", err)
	}
	if !bytes.Contains(body, []byte(`"UNKNOWN"`)) {
		t.Fatalf("runtime marker is not an UNKNOWN snapshot: %s", body)
	}
	// The runtime layout never creates or changes persistent settings.
	if _, err := os.Stat(filepath.Join(runtimeDir, SettingsFile)); !os.IsNotExist(err) {
		t.Fatalf("settings.json must not exist in the runtime directory: %v", err)
	}
}

// H-09: an unavailable runtime directory is refused and never replaced by
// /var/lib or the persistent root.
func TestRuntimeUnavailableIsRefused(t *testing.T) {
	dir := t.TempDir()
	blocked := filepath.Join(dir, "blocked")
	if err := os.WriteFile(blocked, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := InitRuntime(blocked, filepath.Join(dir, "lock"), filepath.Join(dir, "log"))
	if err == nil {
		t.Fatal("expected an error for an unavailable runtime directory")
	}
	if store != nil {
		t.Fatalf("no store expected, got %v", store)
	}
	if !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("expected VM_ERR_STORAGE, got %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "lock")); !os.IsNotExist(statErr) {
		t.Fatalf("partial runtime layout must not be prepared before the runtime check: %v", statErr)
	}
}
