package main

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/api"
	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/core"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/txn"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func task226Store(t *testing.T, base config.Config, candidate config.Config) (*storage.Store, string, *config.CandidateStore) {
	t.Helper()
	root := t.TempDir()
	store, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.EnsureRoot(storage.DirMode); err != nil {
		t.Fatal(err)
	}
	settingsBytes, err := config.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := store.WriteAtomicOutcome(config.SettingsFileName, settingsBytes, storage.FileMode); err != nil || out != storage.WritePublished {
		t.Fatalf("seed settings: outcome=%d err=%v", out, err)
	}
	candidates := config.NewCandidateStore(store, root)
	loaded, err := candidates.Load()
	if err != nil {
		t.Fatal(err)
	}
	if res := candidates.Save(candidate, loaded.Revision); res.Err != nil {
		t.Fatalf("seed candidate: %v", res.Err)
	}
	return store, root, candidates
}

// TestTask226ActiveApplyReusesManagedEngineAndTransitionsSafely covers I-1:
// apply while the managed engine already serves the candidate must not attempt
// a second singleton Xray start; a changed candidate must perform a controlled
// Stop/Start transition; a P5 failure must restore the previous engine without
// touching Policy Manager's previous applied generation.
func TestTask226ActiveApplyReusesManagedEngineAndTransitionsSafely(t *testing.T) {
	ctx := context.Background()
	base := config.Default()
	base.Intent = config.IntentEnabled
	base.DirectOnFail = true
	candidate := base
	candidate.DirectOnFail = false
	store, root, candidates := task226Store(t, base, candidate)

	engine := &prodFakeEngine{store: store}
	xr := &prodFakeXray{store: store}
	pol := newProdFakePolicy()
	mgr, err := txn.NewManager(txn.Options{
		Store: store, Root: root, Candidates: candidates,
		Engine: engine, Xray: xr, Policy: pol,
		WaitTimeout: 80 * time.Millisecond, PollInterval: 5 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	rev, err := candidates.Load()
	if err != nil {
		t.Fatal(err)
	}
	op, err := mgr.Begin(ctx, txn.Request{OpID: "op-initial", Reason: "test", ExpectedRevision: rev.Revision, RevisionSet: true, ClientToken: "tok-initial"})
	if err != nil || op.State != txn.StateCommitted {
		t.Fatalf("initial committed transaction: op=%+v err=%v", op, err)
	}
	if xr.starts != 1 || xr.stops != 0 || !xr.running {
		t.Fatalf("initial engine state: starts=%d stops=%d running=%t", xr.starts, xr.stops, xr.running)
	}

	// Apply the already-active candidate: P4 must reuse the managed engine.
	op, err = mgr.Begin(ctx, txn.Request{OpID: "op-active-same", Reason: "test", ExpectedRevision: rev.Revision, RevisionSet: true, ClientToken: "tok-active-same"})
	if err != nil || op.State != txn.StateCommitted {
		t.Fatalf("active apply with matching candidate: op=%+v err=%v", op, err)
	}
	if xr.starts != 1 || xr.stops != 0 || !xr.running {
		t.Fatalf("active apply attempted an invalid second start: starts=%d stops=%d running=%t", xr.starts, xr.stops, xr.running)
	}
	if pol.commits != 2 {
		t.Fatalf("active apply did not commit policy generation: commits=%d", pol.commits)
	}

	// Change the candidate configuration: a controlled Stop/Start is required.
	loaded, err := candidates.Load()
	if err != nil {
		t.Fatal(err)
	}
	candidate = loaded.Candidate
	candidate.DirectOnFail = true
	candidate.UDP.Allowlist = []config.PortRange{{From: 6000, To: 6005}}
	if res := candidates.Save(candidate, loaded.Revision); res.Err != nil {
		t.Fatal(res.Err)
	}
	loaded, _ = candidates.Load()
	op, err = mgr.Begin(ctx, txn.Request{OpID: "op-transition", Reason: "test", ExpectedRevision: loaded.Revision, RevisionSet: true, ClientToken: "tok-transition"})
	if err != nil || op.State != txn.StateCommitted {
		t.Fatalf("candidate transition transaction: op=%+v err=%v", op, err)
	}
	if xr.starts != 2 || xr.stops != 1 || !xr.running {
		t.Fatalf("candidate transition did not stop/start once: starts=%d stops=%d running=%t", xr.starts, xr.stops, xr.running)
	}
	confirmedBefore := readConfirmedSnapshot(t, store)

	// Fail at P5: rollback must restore the previous engine and policy while
	// preserving the last confirmed snapshot.
	loaded, _ = candidates.Load()
	candidate = loaded.Candidate
	candidate.DirectOnFail = false
	candidate.UDP.Allowlist = []config.PortRange{{From: 7000, To: 7001}}
	if res := candidates.Save(candidate, loaded.Revision); res.Err != nil {
		t.Fatal(res.Err)
	}
	loaded, _ = candidates.Load()
	pol.applyTxnErr = vmerrors.New(vmerrors.CodePolicyEmergency, "test.p5", "injected policy failure")
	op, err = mgr.Begin(ctx, txn.Request{OpID: "op-p5-rollback", Reason: "test", ExpectedRevision: loaded.Revision, RevisionSet: true, ClientToken: "tok-p5-rollback"})
	if err == nil || op.State != txn.StateRolledBack {
		t.Fatalf("P5 failure rollback: op=%+v err=%v", op, err)
	}
	if xr.starts != 4 || xr.stops != 3 || !xr.running || xr.configHash != confirmedBefore.XrayConfigSHA256 {
		t.Fatalf("rollback engine restoration: starts=%d stops=%d running=%t hash=%s want=%s",
			xr.starts, xr.stops, xr.running, xr.configHash, confirmedBefore.XrayConfigSHA256)
	}
	confirmedAfter := readConfirmedSnapshot(t, store)
	if confirmedAfter.SnapshotID != confirmedBefore.SnapshotID {
		t.Fatalf("failed transaction changed confirmed snapshot: %s -> %s", confirmedBefore.SnapshotID, confirmedAfter.SnapshotID)
	}
	applied, present := pol.CurrentApplied(ctx)
	if !present || applied.Plan.Desired.Mode != policy.ModeCapture || applied.Generation != confirmedBefore.Policy.Generation {
		t.Fatalf("rollback did not restore previous applied policy: present=%t applied=%+v", present, applied)
	}
	if err := mgr.ReconcileRuntime(ctx); err != nil {
		t.Fatalf("reconcile after rollback: %v", err)
	}
}

// TestTask226ExplicitRecoverResumesPartialProductionStartup covers I-2 in the
// production Core + Transaction Manager + vpnComponent composition: a failed
// Xray start after the protective fallback retains ownership; explicit
// config.recover retries only the failed component without a duplicate
// fallback or daemon restart, publishes readiness only on success and stays
// idempotent on repeated calls.
func TestTask226ExplicitRecoverResumesPartialProductionStartup(t *testing.T) {
	ctx := context.Background()
	base := config.Default()
	base.Intent = config.IntentEnabled
	base.DirectOnFail = false
	store, root, candidates := task226Store(t, base, base)
	if out, err := store.WriteAtomicOutcome("xray/config.json", []byte("{\"outbounds\":[{\"tag\":\"srv_test\",\"protocol\":\"vless\"}]}\n"), storage.FileMode); err != nil || out != storage.WritePublished {
		t.Fatalf("seed xray config: outcome=%d err=%v", out, err)
	}

	engine := &prodFakeEngine{store: store}
	xr := &prodFakeXray{store: store}
	pol := newProdFakePolicy()
	pol.seedFromSnapshot(config.LastGoodSnapshot{Policy: config.SnapshotPolicy{Generation: 1}})
	st := state.NewStore()
	c := core.New(base, logging.New(io.Discard, logging.LevelError), st, core.WithStopTimeout(time.Second))
	mgr, err := txn.NewManager(txn.Options{
		Store: store, Root: root, Candidates: candidates,
		Engine: engine, Xray: xr, Policy: pol,
		WaitTimeout: 80 * time.Millisecond, PollInterval: 5 * time.Millisecond,
		OnRecoveryFailed: func(reason string) { _ = c.RecoveryFail(reason) },
	})
	if err != nil {
		t.Fatal(err)
	}
	vpn := &vpnComponent{
		xrayComp:    prodXrayComponent{x: xr, store: store},
		policyCoord: pol,
		xrayIntent: func() (bool, error) {
			body, err := store.Read(config.SettingsFileName)
			if err != nil {
				return false, err
			}
			loaded, err := config.ParseBytes(body)
			if err != nil {
				return false, err
			}
			return loaded.Intent == config.IntentEnabled, nil
		},
	}
	if err := c.Register(mgr); err != nil {
		t.Fatal(err)
	}
	if err := c.Register(vpn); err != nil {
		t.Fatal(err)
	}
	svc := api.New(c)
	svc.SetTransactions(mgr)
	svc.SetBaseContext(ctx)

	xr.startErr = vmerrors.New(vmerrors.CodeConflict, "xray.lock", "engine already running (lock_held)")
	if err := c.Start(ctx); err == nil {
		t.Fatal("Core.Start succeeded despite Xray start failure")
	}
	if xr.startAttempts != 1 || xr.running || pol.fallbackStarts != 1 || pol.captureApplies != 0 {
		t.Fatalf("partial startup state: attempts=%d running=%t fallback=%d capture=%d",
			xr.startAttempts, xr.running, pol.fallbackStarts, pol.captureApplies)
	}
	if c.Ready() || c.Status().State != state.StateDegraded {
		t.Fatalf("partial startup published wrong state: ready=%t status=%+v", c.Ready(), c.Status())
	}
	if _, err := svc.Invoke(ctx, "vpnmanager", "status", nil); err != nil {
		t.Fatalf("management API unavailable in degraded state: %v", err)
	}

	// Recovery with the fault still present must fail without starting the
	// owned fallback again or publishing readiness.
	if _, err := svc.Invoke(ctx, "vpnmanager.config", "recover", map[string]any{}); err == nil {
		t.Fatal("explicit recovery succeeded while Xray start fault remained")
	}
	if c.Ready() || xr.startAttempts != 2 || xr.running || pol.fallbackStarts != 1 || pol.captureApplies != 0 {
		t.Fatalf("failed explicit recovery changed lifecycle state: ready=%t attempts=%d running=%t fallback=%d capture=%d",
			c.Ready(), xr.startAttempts, xr.running, pol.fallbackStarts, pol.captureApplies)
	}

	// Clear the fault: explicit config.recover completes the same daemon
	// lifetime without restarting the owned fallback.
	xr.startErr = nil
	res, err := svc.Invoke(ctx, "vpnmanager.config", "recover", map[string]any{})
	if err != nil {
		t.Fatalf("explicit recovery after fault removal: %v", err)
	}
	if res["recovered"] != true {
		t.Fatalf("explicit recovery response = %+v", res)
	}
	if !c.Ready() || c.Status().State == state.StateDegraded {
		t.Fatalf("readiness after recovery: ready=%t status=%+v", c.Ready(), c.Status())
	}
	if xr.starts != 1 || !xr.running || pol.fallbackStarts != 1 || pol.captureApplies != 1 || pol.removes != 0 {
		t.Fatalf("recovery lifecycle work: starts=%d running=%t fallback=%d capture=%d removes=%d",
			xr.starts, xr.running, pol.fallbackStarts, pol.captureApplies, pol.removes)
	}

	// Repeated explicit recovery is idempotent.
	if _, err := svc.Invoke(ctx, "vpnmanager.config", "recover", map[string]any{}); err != nil {
		t.Fatalf("repeated explicit recovery: %v", err)
	}
	if xr.starts != 1 || pol.fallbackStarts != 1 || pol.captureApplies != 1 || !c.Ready() {
		t.Fatalf("repeated recovery duplicated lifecycle work: starts=%d fallback=%d capture=%d ready=%t",
			xr.starts, pol.fallbackStarts, pol.captureApplies, c.Ready())
	}
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("shutdown after recovery: %v", err)
	}
	if c.Ready() || xr.running || xr.stops != 1 || pol.removes != 1 {
		t.Fatalf("shutdown ownership: ready=%t running=%t stops=%d removes=%d", c.Ready(), xr.running, xr.stops, pol.removes)
	}
}
