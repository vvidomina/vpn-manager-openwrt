package txn

import (
	"context"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func TestTask237ApplyPublishesPrefixedSnapshotOnly(t *testing.T) {
	h := newHarness(t)
	legacyKeep := config.LegacySnapshotFileName("lg-legacy-unrelated")
	legacyBody := []byte("legacy snapshot that must remain untouched\n")
	if out, err := h.store.WriteAtomicOutcome(legacyKeep, legacyBody, storage.FileMode); err != nil || out != storage.WritePublished {
		t.Fatalf("seed legacy snapshot: outcome=%v err=%v", out, err)
	}

	op := h.applyInitial("op-task237-apply")
	if op.Commit == nil || op.Commit.SnapshotID == "" {
		t.Fatalf("commit result missing snapshot id: %+v", op)
	}
	snap := h.markerSnapshot()
	if snap.SnapshotID != op.Commit.SnapshotID {
		t.Fatalf("confirmed snapshot %q differs from commit %q", snap.SnapshotID, op.Commit.SnapshotID)
	}
	newPath := config.SnapshotFileName(snap.SnapshotID)
	if !strings.HasPrefix(newPath, config.LastGoodDir+"/ovpnmngr_lg-") {
		t.Fatalf("new snapshot path = %q, want ovpnmngr_ prefix", newPath)
	}
	if _, err := h.store.Read(newPath); err != nil {
		t.Fatalf("read new prefixed snapshot: %v", err)
	}
	if _, err := h.store.Read(config.LegacySnapshotFileName(snap.SnapshotID)); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("new Apply also wrote a legacy snapshot name: %v", err)
	}
	if got := mustRead(t, h.store, legacyKeep); string(got) != string(legacyBody) {
		t.Fatal("unrelated legacy snapshot changed during Apply")
	}
}

func TestTask237RollbackRemovesNewSnapshotAndPreservesLegacy(t *testing.T) {
	h := newHarness(t)
	h.applyInitial("op-init")
	h.editCandidate([]config.PortRange{{From: 443, To: 443}})
	legacyKeep := config.LegacySnapshotFileName("lg-legacy-keep")
	legacyBody := []byte("keep legacy data\n")
	if out, err := h.store.WriteAtomicOutcome(legacyKeep, legacyBody, storage.FileMode); err != nil || out != storage.WritePublished {
		t.Fatalf("seed legacy snapshot: outcome=%v err=%v", out, err)
	}

	h.fs.failName = config.SettingsFileName
	h.fs.failOutcome = storage.WriteNotPublished
	h.fs.failErr = errInjected
	h.fs.failOnce = true
	op, err := h.mgr.Begin(context.Background(), h.request("op-task237-rb", "tok-task237-rb"))
	if err == nil || op.State != StateRolledBack {
		t.Fatalf("commit failure op=%+v err=%v", op, err)
	}
	if op.Commit == nil || op.Commit.SnapshotID == "" {
		t.Fatalf("commit result missing snapshot id: %+v", op)
	}
	if _, err := h.store.Read(config.SnapshotFileName(op.Commit.SnapshotID)); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("orphan prefixed snapshot was not removed: %v", err)
	}
	if got := mustRead(t, h.store, legacyKeep); string(got) != string(legacyBody) {
		t.Fatal("rollback changed an unrelated legacy snapshot")
	}
	h.markerSnapshot()
}

func TestTask237RecoveryReadsLegacySnapshotWithoutModifyingIt(t *testing.T) {
	h := newHarness(t)
	h.applyInitial("op-init")
	prev := h.markerSnapshot()
	newPath := config.SnapshotFileName(prev.SnapshotID)
	legacyPath := config.LegacySnapshotFileName(prev.SnapshotID)
	legacyBytes := mustRead(t, h.store, newPath)
	if out, err := h.store.WriteAtomicOutcome(legacyPath, legacyBytes, storage.FileMode); err != nil || out != storage.WritePublished {
		t.Fatalf("move snapshot to legacy name: outcome=%v err=%v", out, err)
	}
	if err := h.store.Remove(newPath); err != nil {
		t.Fatalf("remove prefixed snapshot: %v", err)
	}
	if got := h.markerSnapshot(); got.SnapshotID != prev.SnapshotID {
		t.Fatalf("legacy snapshot not readable before recovery: %+v", got)
	}

	h.editCandidate([]config.PortRange{{From: 443, To: 443}})
	if !h.beginCrash(h.request("op-task237-legacy", "tok-task237-legacy"), "after_P6") {
		t.Fatal("after_P6 crash point was not reached")
	}
	h2 := h.restart(&prev)
	if err := h2.mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := h2.mgr.ReconcileRuntime(context.Background()); err != nil {
		t.Fatalf("ReconcileRuntime: %v", err)
	}
	rec := readJournalFromStore(t, h.store)
	if rec.Operation.State != StateRolledBack || rec.Recovery.Outcome != "recovered_previous" {
		t.Fatalf("recovery = %+v recovery=%+v", rec.Operation, rec.Recovery)
	}
	if got := h.markerSnapshot(); got.SnapshotID != prev.SnapshotID {
		t.Fatalf("previous marker not restored from legacy snapshot: %q -> %q", prev.SnapshotID, got.SnapshotID)
	}
	if got := mustRead(t, h.store, legacyPath); string(got) != string(legacyBytes) {
		t.Fatal("legacy snapshot was modified during recovery")
	}
	if _, err := h.store.Read(newPath); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("recovery created a prefixed snapshot from a legacy baseline: %v", err)
	}
}
