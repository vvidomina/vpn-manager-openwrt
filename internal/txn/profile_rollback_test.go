package txn

import (
	"context"
	"errors"
	"testing"
)

// TestProfileApplyFailurePreservesPreviousConfirmedActiveProfile verifies the
// Transaction Manager boundary for Routing Profile activation: a failed Xray
// start rolls back confirmed settings (including active_profile_id), the
// previous persisted Xray artifact, the running listener and Policy Manager
// state, and never publishes the new profile as active.
func TestProfileApplyFailurePreservesPreviousConfirmedActiveProfile(t *testing.T) {
	h := newHarness(t)

	snap, err := h.candidates.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg := snap.Candidate
	cfg.ActiveProfileID = "prf_old"
	res := h.candidates.Save(cfg, snap.Revision)
	if res.Err != nil {
		t.Fatalf("seed old profile candidate: %v", res.Err)
	}
	h.applyInitial("op-profile-init")
	if got := h.settings().ActiveProfileID; got != "prf_old" {
		t.Fatalf("initial confirmed active profile = %q", got)
	}
	prevSnap := h.markerSnapshot()
	prevXray, _ := h.store.Read(xrayConfigFile)
	prevApplied := *h.policy.applied
	prevHash := h.xray.configHash

	snap, err = h.candidates.Load()
	if err != nil {
		t.Fatal(err)
	}
	next := snap.Candidate
	next.ActiveProfileID = "prf_new"
	if res := h.candidates.Save(next, snap.Revision); res.Err != nil {
		t.Fatalf("stage new profile candidate: %v", res.Err)
	}

	h.xray.startErr = errors.New("xray start failed")
	h.xray.startErrOnce = true
	h.xray.failNextStart = true
	op, beginErr := h.mgr.Begin(context.Background(), h.request("op-profile-fail", "tok-profile-fail"))
	if beginErr == nil || op.State != StateRolledBack {
		t.Fatalf("failed profile apply op=%+v err=%v", op, beginErr)
	}
	if got := h.settings().ActiveProfileID; got != "prf_old" {
		t.Fatalf("failed profile apply changed confirmed active profile to %q", got)
	}
	if got := h.markerSnapshot(); got.SnapshotID != prevSnap.SnapshotID {
		t.Fatal("failed profile apply changed confirmed snapshot")
	}
	if !h.xray.running || h.xray.configHash != prevHash {
		t.Fatalf("previous xray not restored: running=%t hash=%s want=%s", h.xray.running, h.xray.configHash, prevHash)
	}
	if string(mustRead(t, h.store, xrayConfigFile)) != string(prevXray) {
		t.Fatal("failed profile apply changed persisted xray config")
	}
	if h.policy.applied == nil || h.policy.applied.Generation != prevApplied.Generation {
		t.Fatal("failed profile apply did not restore previous policy generation")
	}
}
