package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func candidateRoot(t *testing.T, settings Config) (*storage.Store, string) {
	t.Helper()
	root := t.TempDir()
	store, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.EnsureRoot(storage.DirMode); err != nil {
		t.Fatal(err)
	}
	body, err := Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.WriteAtomic(SettingsFileName, body, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	return store, root
}

func TestCandidateStoreStaleIntentIsNotAuthoritative(t *testing.T) {
	settings := Default()
	settings.Intent = IntentEnabled
	store, root := candidateRoot(t, settings)

	// A legacy candidate file carries a different intent and one editable
	// change. Intent must be ignored for revision and effective candidate.
	stale := Default()
	stale.Intent = IntentDisabled
	stale.DirectOnFail = false
	body, err := MarshalCandidate(stale)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.WriteAtomic(CandidateFileName, body, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	cs := NewCandidateStore(store, root)
	snap, err := cs.Load()
	if err != nil {
		t.Fatal(err)
	}
	if snap.Candidate.Intent != IntentEnabled {
		t.Fatalf("effective candidate intent = %q, want confirmed runtime intent", snap.Candidate.Intent)
	}
	wantRev, err := EditableRevision(snap.Candidate)
	if err != nil {
		t.Fatal(err)
	}
	if snap.Revision != wantRev {
		t.Fatalf("revision = %d, want %d", snap.Revision, wantRev)
	}

	// A candidate write cannot change intent, even if the caller supplies one.
	cfg := snap.Candidate
	cfg.Strategy = StrategyRoundRobin
	cfg.Intent = IntentDisabled
	saved := cs.Save(cfg, snap.Revision)
	if saved.Err != nil {
		t.Fatalf("Save: %v", saved.Err)
	}
	raw, err := store.Read(CandidateFileName)
	if err != nil {
		t.Fatal(err)
	}
	onDisk, err := ParseCandidate(raw)
	if err != nil {
		t.Fatal(err)
	}
	if onDisk.Intent != IntentEnabled {
		t.Fatalf("saved candidate intent = %q, want confirmed runtime intent", onDisk.Intent)
	}
	confirmed, found, err := Load(store, SettingsFileName)
	if err != nil || !found || confirmed.Intent != IntentEnabled {
		t.Fatalf("confirmed settings changed: found=%v intent=%q err=%v", found, confirmed.Intent, err)
	}

	// Update and Restore also cannot change intent.
	updated := cs.Update(func(c *Config) error {
		c.DirectOnFail = true
		c.Intent = IntentDisabled
		return nil
	})
	if updated.Err != nil {
		t.Fatalf("Update: %v", updated.Err)
	}
	raw, _ = store.Read(CandidateFileName)
	onDisk, _ = ParseCandidate(raw)
	if onDisk.Intent != IntentEnabled {
		t.Fatalf("updated candidate intent = %q, want confirmed runtime intent", onDisk.Intent)
	}
	restored := cs.Restore(settings, updated.Revision)
	if restored.Err != nil {
		t.Fatalf("Restore: %v", restored.Err)
	}
	raw, _ = store.Read(CandidateFileName)
	onDisk, _ = ParseCandidate(raw)
	if onDisk.Intent != IntentEnabled {
		t.Fatalf("restored candidate intent = %q, want confirmed runtime intent", onDisk.Intent)
	}
}

func TestCandidateLockFailureIsExplicitAndChangesNothing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("candidate OS lock uses Unix flock; verified in WSL2")
	}
	store, root := candidateRoot(t, Default())
	if err := os.Mkdir(filepath.Join(root, CandidateLockFileName), 0o700); err != nil {
		t.Fatal(err)
	}
	cs := NewCandidateStore(store, root)
	if _, err := cs.Load(); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("Load lock error = %v, want VM_ERR_STORAGE", err)
	}
	if res := cs.Save(Default(), 1); !vmerrors.Is(res.Err, vmerrors.CodeStorage) {
		t.Fatalf("Save lock error = %v, want VM_ERR_STORAGE", res.Err)
	}
	if res := cs.Update(func(*Config) error { return nil }); !vmerrors.Is(res.Err, vmerrors.CodeStorage) {
		t.Fatalf("Update lock error = %v, want VM_ERR_STORAGE", res.Err)
	}
	if res := cs.Restore(Default(), 1); !vmerrors.Is(res.Err, vmerrors.CodeStorage) {
		t.Fatalf("Restore lock error = %v, want VM_ERR_STORAGE", res.Err)
	}
	if err := WithCandidateLock(root, func() error { return nil }); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("WithCandidateLock error = %v, want VM_ERR_STORAGE", err)
	}
	if exists, err := store.Exists(CandidateFileName); err != nil || exists {
		t.Fatalf("lock failure created a candidate: exists=%v err=%v", exists, err)
	}
}

type outcomeBackend struct {
	confirmed []byte
	outcome   storage.WriteOutcome
	writeErr  error
	writes    int
}

func (b *outcomeBackend) Read(name string) ([]byte, error) {
	if name == SettingsFileName {
		return append([]byte(nil), b.confirmed...), nil
	}
	return nil, vmerrors.New(vmerrors.CodeNotFound, "test.read", "missing")
}

func (b *outcomeBackend) WriteAtomicOutcome(string, []byte, os.FileMode) (storage.WriteOutcome, error) {
	b.writes++
	return b.outcome, b.writeErr
}

func TestCandidateStorePreservesStorageOutcomeOnFailure(t *testing.T) {
	_, root := candidateRoot(t, Default())
	settingsBody, err := Marshal(Default())
	if err != nil {
		t.Fatal(err)
	}
	backend := &outcomeBackend{
		confirmed: settingsBody,
		outcome:   storage.WritePublishedUnconfirmed,
		writeErr:  vmerrors.New(vmerrors.CodeStorage, "test.write", "directory fsync failed"),
	}
	cs := NewCandidateStore(backend, root)
	res := cs.Update(func(c *Config) error {
		c.DirectOnFail = false
		return nil
	})
	if res.Err == nil || !vmerrors.Is(res.Err, vmerrors.CodeStorage) {
		t.Fatalf("err = %v, want VM_ERR_STORAGE", res.Err)
	}
	if !strings.Contains(res.Err.Error(), CandidateFileName) || !strings.Contains(res.Err.Error(), "published=true") {
		t.Fatalf("diagnostic does not describe the storage failure: %v", res.Err)
	}
	if res.Outcome != storage.WritePublishedUnconfirmed {
		t.Fatalf("outcome = %v, want published-unconfirmed", res.Outcome)
	}
	if backend.writes != 1 {
		t.Fatalf("writes = %d, want 1", backend.writes)
	}
}
