package bootstrap

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
)

func candidateSettings(t *testing.T, body []byte) config.Config {
	t.Helper()
	cfg, err := config.ParseCandidate(body)
	if err != nil {
		t.Fatalf("candidate is invalid: %v", err)
	}
	return cfg
}

func TestFirstStartCreatesCandidateEqualToSettingsWithoutConfirmedMarker(t *testing.T) {
	f := newFixture(t)
	if _, err := f.init(t); err != nil {
		t.Fatalf("init: %v", err)
	}
	if !f.exists(config.CandidateFileName) {
		t.Fatal("candidate document was not created")
	}
	if f.exists(config.ConfirmedMarkerFileName) {
		t.Fatal("bootstrap must not claim a confirmed baseline from defaults")
	}
	cand := candidateSettings(t, []byte(f.read(t, config.CandidateFileName)))
	settingsBody := f.read(t, SettingsFile)
	settings, err := config.ParseBytes([]byte(settingsBody))
	if err != nil {
		t.Fatalf("settings invalid: %v", err)
	}
	if cand.DirectOnFail != settings.DirectOnFail || cand.Strategy != settings.Strategy || cand.Intent != settings.Intent {
		t.Fatalf("candidate differs from settings: %+v vs %+v", cand, settings)
	}
	if runtime.GOOS != "windows" {
		info, statErr := os.Stat(filepath.Join(f.root, config.CandidateFileName))
		if statErr != nil {
			t.Fatal(statErr)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("candidate mode = %v, expected 0600", info.Mode().Perm())
		}
	}
	// A second initialization is idempotent and keeps the candidate bytes.
	before := f.read(t, config.CandidateFileName)
	if _, err := f.init(t); err != nil {
		t.Fatalf("second init: %v", err)
	}
	if got := f.read(t, config.CandidateFileName); got != before {
		t.Fatal("second initialization changed the candidate document")
	}
}

func TestExistingSettingsMigrationPreservesDataAndCandidate(t *testing.T) {
	f := newFixture(t)
	settings := `{"schema_version":1,"intent":"enabled","strategy":"leastLoad","direct_on_failure":false}`
	f.write(t, SettingsFile, settings)
	if _, err := f.init(t); err != nil {
		t.Fatalf("init: %v", err)
	}
	if got := f.read(t, SettingsFile); got != settings {
		t.Fatalf("settings overwritten: %q", got)
	}
	if f.exists(config.ConfirmedMarkerFileName) {
		t.Fatal("legacy settings must not be classified as a confirmed generation")
	}
	cand := candidateSettings(t, []byte(f.read(t, config.CandidateFileName)))
	parsed, err := config.ParseBytes([]byte(settings))
	if err != nil {
		t.Fatal(err)
	}
	if cand.Intent != parsed.Intent || cand.Strategy != parsed.Strategy || cand.DirectOnFail != parsed.DirectOnFail {
		t.Fatalf("candidate migration lost data: %+v vs %+v", cand, parsed)
	}

	// An existing candidate is never overwritten, even when it differs from
	// settings.json.
	custom := config.Default()
	custom.DirectOnFail = false
	body, err := config.MarshalCandidate(custom)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.root, config.CandidateFileName), body, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.init(t); err != nil {
		t.Fatalf("init with custom candidate: %v", err)
	}
	if got := f.read(t, config.CandidateFileName); got != string(body) {
		t.Fatal("existing candidate was overwritten")
	}
	if got := f.read(t, SettingsFile); got != settings {
		t.Fatal("settings changed during repeat initialization")
	}
}

func TestCorruptOrUnsupportedCandidateStopsWithoutDataLoss(t *testing.T) {
	cases := map[string]string{
		"corrupt":     `{"schema_version":1,"settings":`,
		"unsupported": `{"schema_version":99,"settings":{"schema_version":1,"intent":"disabled"}}`,
		"invalid":     `{"schema_version":1,"settings":{"schema_version":1,"monitor":{}}}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			settings := `{"schema_version":1,"intent":"enabled","strategy":"roundRobin"}`
			f.write(t, SettingsFile, settings)
			if err := os.WriteFile(filepath.Join(f.root, config.CandidateFileName), []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := f.init(t); err == nil {
				t.Fatal("init accepted an invalid candidate document")
			}
			if got := f.read(t, SettingsFile); got != settings {
				t.Fatalf("settings changed: %q", got)
			}
			if got := f.read(t, config.CandidateFileName); got != body {
				t.Fatal("invalid candidate was modified")
			}
		})
	}
}

func TestInterruptedCandidateMigrationIsSafeAndIdempotent(t *testing.T) {
	f := newFixture(t)
	settings := `{"schema_version":1,"intent":"disabled","strategy":"random"}`
	f.write(t, SettingsFile, settings)
	// Simulate a candidate path that is not a regular file; initialization
	// must fail without changing settings and must not leave a partial
	// candidate behind.
	if err := os.Mkdir(filepath.Join(f.root, config.CandidateFileName), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := f.init(t); err == nil {
		t.Fatal("init accepted a directory as the candidate document")
	}
	if got := f.read(t, SettingsFile); got != settings {
		t.Fatal("settings changed after failed migration")
	}
	// Remove the blocking path and retry: migration completes and is stable.
	if err := os.Remove(filepath.Join(f.root, config.CandidateFileName)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.init(t); err != nil {
		t.Fatalf("retry init: %v", err)
	}
	first := f.read(t, config.CandidateFileName)
	if _, err := f.init(t); err != nil {
		t.Fatalf("repeat init: %v", err)
	}
	if second := f.read(t, config.CandidateFileName); !bytes.Equal([]byte(first), []byte(second)) {
		t.Fatal("candidate migration is not idempotent")
	}
}

func TestCandidateInitializationParticipatesInCandidateLock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("candidate OS lock uses Unix flock; verified in WSL2")
	}
	f := newFixture(t)
	settings := `{"schema_version":1,"intent":"enabled","strategy":"random"}`
	f.write(t, SettingsFile, settings)
	// A directory at the shared lock path makes candidate lock acquisition fail.
	if err := os.Mkdir(filepath.Join(f.root, config.CandidateLockFileName), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := f.init(t); err == nil {
		t.Fatal("init created the candidate without acquiring the shared candidate lock")
	}
	if got := f.read(t, SettingsFile); got != settings {
		t.Fatalf("settings changed after lock failure: %q", got)
	}
	if f.exists(config.CandidateFileName) {
		t.Fatal("lock failure still created the candidate")
	}
}

func TestLegacyConfigMigrationCreatesSettingsAndCandidate(t *testing.T) {
	f := newFixture(t)
	f.write(t, LegacyConfigFile, `{"schema_version":1,"intent":"enabled","direct_on_failure":false}`)
	if _, err := f.init(t); err != nil {
		t.Fatalf("init: %v", err)
	}
	if !f.exists(SettingsFile) || !f.exists(config.CandidateFileName) {
		t.Fatal("legacy migration did not create settings and candidate")
	}
	if f.exists(config.ConfirmedMarkerFileName) {
		t.Fatal("legacy migration must not claim a confirmed baseline")
	}
	settings, err := config.ParseBytes([]byte(f.read(t, SettingsFile)))
	if err != nil {
		t.Fatal(err)
	}
	cand := candidateSettings(t, []byte(f.read(t, config.CandidateFileName)))
	if cand.Intent != settings.Intent || cand.DirectOnFail != settings.DirectOnFail {
		t.Fatalf("candidate does not match migrated settings: %+v vs %+v", cand, settings)
	}
}
