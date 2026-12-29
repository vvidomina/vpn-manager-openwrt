// Package bootstrap prepares the storage layout of VPN Manager before the
// daemon starts.
//
// It owns three responsibilities of stage R3:
//
//  1. create the persistent root /etc/vpnmanager with last-good/ and backup/
//     and publish settings.json from the packaged defaults on first start;
//  2. migrate the legacy /etc/vpnmanager/config.json to settings.json exactly
//     once, with a verified backup and an atomic publish;
//  3. create the runtime directory /tmp/vpnmanager with tx/, the lock
//     directory /var/run/vpn-manager and the log directory
//     /var/log/vpnmanager with xray/.
//
// Persistent data is written only through internal/storage. Defaults are read
// from the package path and are never used as the working configuration.
package bootstrap

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// File and directory names inside the persistent root.
const (
	SettingsFile        = "settings.json"
	LegacyConfigFile    = "config.json"
	MigrationBackupFile = "config.json.pre-migration"
	LastGoodDir         = "last-good"
	BackupDir           = "backup"
)

// Runtime layout names.
const (
	RuntimeFile = "runtime.json"
	TxDir       = "tx"
	XrayLogDir  = "xray"
)

// Options configures persistent initialization.
type Options struct {
	// Root is the persistent root, /etc/vpnmanager.
	Root string
	// DefaultsPath is the packaged defaults file.
	DefaultsPath string
}

// Result describes the persistent storage after initialization.
type Result struct {
	Store *storage.Store
	// Settings is the validated working configuration.
	Settings config.Config
	// CreatedSettings is true when settings.json was published by this call.
	CreatedSettings bool
	// Migrated is true when settings.json was created from the legacy file.
	Migrated bool
}

// InitPersistent creates the persistent layout and guarantees a valid working
// settings.json. An existing settings.json is never overwritten; an invalid
// one is reported as an error and left untouched.
func InitPersistent(opts Options) (*Result, error) {
	if strings.TrimSpace(opts.Root) == "" {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "bootstrap.init", "empty persistent root")
	}
	if strings.TrimSpace(opts.DefaultsPath) == "" {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "bootstrap.init", "empty defaults path")
	}

	store, err := storage.New(opts.Root)
	if err != nil {
		return nil, err
	}
	if err := store.EnsureRoot(storage.DirMode); err != nil {
		return nil, err
	}
	for _, dir := range []string{LastGoodDir, BackupDir} {
		if err := store.EnsureDir(dir, storage.DirMode); err != nil {
			return nil, err
		}
	}

	settingsPresent, err := store.Exists(SettingsFile)
	if err != nil {
		return nil, err
	}
	if settingsPresent {
		cfg, readErr := readSettings(store)
		if readErr != nil {
			return nil, readErr
		}
		if err := ensureCandidate(store, cfg); err != nil {
			return nil, err
		}
		return &Result{Store: store, Settings: cfg}, nil
	}

	legacyPresent, err := store.Exists(LegacyConfigFile)
	if err != nil {
		return nil, err
	}
	if legacyPresent {
		return migrateLegacy(store)
	}
	return createFromDefaults(store, opts.DefaultsPath)
}

// ensureCandidate makes the persistent candidate document present without
// overwriting an existing one. A missing candidate is initialized from the
// current settings document. The migration is a single atomic exclusive write
// of a new file: an interruption leaves settings.json readable and retries on
// the next start; an existing candidate is validated and never replaced. No
// confirmed-baseline marker is created because a saved settings document does
// not prove that it was successfully applied.
func ensureCandidate(store *storage.Store, settings config.Config) error {
	// Candidate initialization is a candidate-file writer too. It participates
	// in the same per-root OS lock as the daemon and scheduled processes.
	return config.WithCandidateLock(store.Root(), func() error {
		return ensureCandidateLocked(store, settings)
	})
}

func ensureCandidateLocked(store *storage.Store, settings config.Config) error {
	exists, err := store.Exists(config.CandidateFileName)
	if err != nil {
		return err
	}
	if exists {
		raw, readErr := store.Read(config.CandidateFileName)
		if readErr != nil {
			return readErr
		}
		if _, parseErr := config.ParseCandidate(raw); parseErr != nil {
			return parseErr
		}
		return nil
	}
	body, err := config.MarshalCandidate(settings)
	if err != nil {
		return err
	}
	created, err := store.WriteAtomicIfAbsent(config.CandidateFileName, body, storage.FileMode)
	if err != nil {
		return err
	}
	if !created {
		// Another initializer won the race. Its document must be valid and is
		// kept untouched.
		raw, readErr := store.Read(config.CandidateFileName)
		if readErr != nil {
			return readErr
		}
		if _, parseErr := config.ParseCandidate(raw); parseErr != nil {
			return parseErr
		}
	}
	return nil
}

// readSettings reads and validates the working settings document.
func readSettings(store *storage.Store) (config.Config, error) {
	raw, err := store.Read(SettingsFile)
	if err != nil {
		return config.Config{}, err
	}
	return config.ParseBytes(raw)
}

// migrateLegacy converts config.json to settings.json once. The legacy file is
// copied to backup/, the converted document is validated, and only then is it
// published atomically. The legacy file itself is never modified or deleted.
func migrateLegacy(store *storage.Store) (*Result, error) {
	raw, err := store.Read(LegacyConfigFile)
	if err != nil {
		return nil, err
	}
	cfg, err := config.ParseLegacy(raw)
	if err != nil {
		return nil, err
	}

	backupName := filepath.ToSlash(filepath.Join(BackupDir, MigrationBackupFile))
	if err := store.WriteAtomic(backupName, raw, storage.FileMode); err != nil {
		return nil, err
	}
	backup, err := store.Read(backupName)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(backup, raw) {
		return nil, vmerrors.New(vmerrors.CodeStorage, "bootstrap.migrate",
			"backup verification failed; settings were not published")
	}

	body, err := config.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	created, err := store.WriteAtomicIfAbsent(SettingsFile, body, storage.FileMode)
	if err != nil {
		return nil, err
	}
	published := cfg
	if !created {
		// Another initializer won the race; use its validated document.
		published, err = readSettings(store)
		if err != nil {
			return nil, err
		}
	}
	if err := ensureCandidate(store, published); err != nil {
		return nil, err
	}
	return &Result{
		Store:           store,
		Settings:        published,
		CreatedSettings: created,
		Migrated:        true,
	}, nil
}

// createFromDefaults publishes settings.json from the packaged defaults when no
// working file and no legacy file exist. Invalid defaults are refused; an empty
// or partial settings file is never produced.
func createFromDefaults(store *storage.Store, defaultsPath string) (*Result, error) {
	raw, err := os.ReadFile(defaultsPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, vmerrors.Wrap(vmerrors.CodeNotFound, "bootstrap.defaults", err)
		}
		if errorsIsPermission(err) {
			return nil, vmerrors.Wrap(vmerrors.CodeForbidden, "bootstrap.defaults", err)
		}
		return nil, vmerrors.Wrap(vmerrors.CodeStorage, "bootstrap.defaults", err)
	}
	cfg, err := config.ParseBytes(raw)
	if err != nil {
		// Invalid packaged defaults are not applied at all.
		return nil, fmt.Errorf("bootstrap.defaults: invalid defaults: %w", err)
	}
	body, err := config.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	created, err := store.WriteAtomicIfAbsent(SettingsFile, body, storage.FileMode)
	if err != nil {
		return nil, err
	}
	published := cfg
	if !created {
		published, err = readSettings(store)
		if err != nil {
			return nil, err
		}
	}
	if err := ensureCandidate(store, published); err != nil {
		return nil, err
	}
	return &Result{Store: store, Settings: published, CreatedSettings: created}, nil
}

func errorsIsPermission(err error) bool { return os.IsPermission(err) }

// InitRuntime creates and verifies the runtime layout. When it fails, the
// daemon must not consider itself operational (H-09): no fallback to /var/lib
// or to the persistent root is attempted.
func InitRuntime(runtimeDir, lockDir, logDir string) (*storage.Store, error) {
	if strings.TrimSpace(runtimeDir) == "" {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "bootstrap.runtime", "empty runtime directory")
	}
	if strings.TrimSpace(lockDir) == "" {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "bootstrap.runtime", "empty lock directory")
	}
	if strings.TrimSpace(logDir) == "" {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "bootstrap.runtime", "empty log directory")
	}

	runtimeStore, err := storage.New(runtimeDir)
	if err != nil {
		return nil, err
	}
	if err := runtimeStore.EnsureRoot(storage.DirMode); err != nil {
		return nil, err
	}
	if err := runtimeStore.EnsureDir(TxDir, storage.DirMode); err != nil {
		return nil, err
	}

	lockStore, err := storage.New(lockDir)
	if err != nil {
		return nil, err
	}
	if err := lockStore.EnsureRoot(storage.DirMode); err != nil {
		return nil, err
	}

	logStore, err := storage.New(logDir)
	if err != nil {
		return nil, err
	}
	if err := logStore.EnsureRoot(0o755); err != nil {
		return nil, err
	}
	// The compiled configuration keeps access.log and error.log in this
	// subdirectory. Xray refuses to start when the directory is missing, so
	// the runtime layout owns it. It is its own store root: EnsureDir would
	// force the parent log directory to the private runtime mode.
	xrayLogStore, err := storage.New(filepath.Join(logDir, XrayLogDir))
	if err != nil {
		return nil, err
	}
	if err := xrayLogStore.EnsureRoot(0o755); err != nil {
		return nil, err
	}

	// Prove that the runtime directory accepts writes. The marker is an
	// explicit "runtime initialized" snapshot, never evidence of a working VPN.
	marker, err := marshalSnapshot(state.Snapshot{
		State:  state.StateUnknown,
		Reason: "runtime initialized",
	})
	if err != nil {
		return nil, err
	}
	if err := runtimeStore.WriteAtomic(RuntimeFile, marker, storage.FileMode); err != nil {
		return nil, err
	}
	return runtimeStore, nil
}

func marshalSnapshot(snap state.Snapshot) ([]byte, error) {
	body, err := jsonMarshalIndent(snap)
	if err != nil {
		return nil, vmerrors.Wrap(vmerrors.CodeInternal, "bootstrap.runtime.marshal", err)
	}
	return append(body, '\n'), nil
}
