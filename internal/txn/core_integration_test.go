package txn

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/core"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
)

type fakeVPNComponent struct {
	started bool
	stopped bool
	onStart func()
}

func (f *fakeVPNComponent) Name() string { return "vpn_component" }
func (f *fakeVPNComponent) Start(context.Context) error {
	f.started = true
	if f.onStart != nil {
		f.onStart()
	}
	return nil
}
func (f *fakeVPNComponent) Stop(context.Context) error {
	f.stopped = true
	return nil
}

// TestCoreRecoveryGateBlocksVPNStartupAndExplicitRecoveryResumes verifies the
// real Core + Transaction Manager composition for M-03: an unresolved recovery
// failure returns an error from Core.Start, prevents the VPN component from
// starting even with persisted intent=enabled, keeps Core DEGRADED/not ready,
// preserves journal diagnostics, blocks generic degradation/intent overwrites,
// and resumes deterministically after explicit recovery + RetryStart.
func TestCoreRecoveryGateBlocksVPNStartupAndExplicitRecoveryResumes(t *testing.T) {
	ctx := context.Background()
	h := newHarness(t)
	if op := h.applyInitial("op-core-init"); op.State != StateCommitted {
		t.Fatalf("initial apply = %+v", op)
	}
	prevSnap := h.markerSnapshot()
	h.editCandidate([]config.PortRange{{From: 6000, To: 6005}})
	if !h.beginCrash(h.request("op-core-crash", "tok-core-crash"), "after_P6") {
		t.Fatal("crash point not reached")
	}

	h2 := h.restart(nil)
	h2.fs.failName = config.SettingsFileName
	h2.fs.failOutcome = storage.WriteNotPublished
	h2.fs.failErr = errInjected
	h2.fs.failOnce = true

	st := state.NewStore()
	log := logging.New(io.Discard, logging.LevelError)
	cfg, err := config.ParseBytes(mustRead(t, h.store, config.SettingsFileName))
	if err != nil || cfg.Intent != config.IntentEnabled {
		t.Fatalf("persisted settings intent must be enabled: cfg=%+v err=%v", cfg.Intent, err)
	}
	c := core.New(cfg, log, st, core.WithStopTimeout(time.Second))
	mgr, err := NewManager(Options{
		Store: h2.fs, Root: h2.root, Candidates: h2.candidates,
		Engine: h2.engine, Xray: h2.xray, Policy: h2.policy,
		Now:         func() time.Time { return h2.now },
		WaitTimeout: 80 * time.Millisecond, PollInterval: 5 * time.Millisecond,
		OnRecoveryFailed: func(reason string) { _ = c.RecoveryFail(reason) },
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	vpn := &fakeVPNComponent{onStart: func() { h2.configureRuntimeFromSnapshot(prevSnap) }}
	if err := c.Register(mgr); err != nil {
		t.Fatalf("register txn: %v", err)
	}
	if err := c.Register(vpn); err != nil {
		t.Fatalf("register vpn: %v", err)
	}

	if err := c.Start(ctx); err == nil {
		t.Fatal("Core.Start succeeded despite unresolved transaction recovery failure")
	}
	if vpn.started {
		t.Fatal("VPN component started while recovery gate was unresolved")
	}
	if h2.policy.applied != nil || h2.xray.running {
		t.Fatal("runtime was activated despite failed recovery gate")
	}
	if c.Ready() {
		t.Fatal("Core reported ready while recovery was unresolved")
	}
	if got := c.Status(); got.State != state.StateDegraded {
		t.Fatalf("Core state = %q, want DEGRADED", got.State)
	}
	if got := c.Status().Reason; !strings.Contains(got, "transaction recovery") && !strings.Contains(got, "recovery") {
		t.Fatalf("Core degraded reason lacks recovery context: %q", got)
	}
	// Generic degradation and intent publication must not overwrite the
	// unresolved recovery failure.
	if err := c.Degrade("unrelated later degradation"); err != nil {
		t.Fatalf("Degrade: %v", err)
	}
	if got := c.Status(); got.State != state.StateDegraded || !strings.Contains(got.Reason, "recovery") {
		t.Fatalf("recovery state was overwritten: %+v", got)
	}
	if err := c.SetIntent(ctx, false); err == nil {
		t.Fatal("SetIntent succeeded while recovery failure was unresolved")
	}
	rec := readJournalFromStore(t, h.store)
	if rec.Operation.State != StateRecoveryFailed || rec.Recovery.Succeeded || rec.Recovery.Attempt != 1 {
		t.Fatalf("journal after gate failure = %+v recovery=%+v", rec.Operation, rec.Recovery)
	}
	if rec.Recovery.Reason == "" || rec.Operation.Error == "" {
		t.Fatal("recovery diagnostics were not preserved")
	}
	// No automatic retry loop on repeated Core startup.
	writeCalls := h2.fs.writeCalls
	if err := c.Start(ctx); err == nil {
		t.Fatal("repeated Core.Start accepted while recovery unresolved")
	}
	if h2.fs.writeCalls != writeCalls {
		t.Fatal("repeated Core.Start retried recovery in the same daemon lifetime")
	}

	// Explicit administrator recovery succeeds after the fault is gone.
	report, err := mgr.Recover(ctx)
	if err != nil || !report.Recovered || report.Outcome != "recovered_previous" || report.Attempt != 2 {
		t.Fatalf("explicit Recover = %+v err=%v", report, err)
	}
	if err := c.RetryStart(ctx); err != nil {
		t.Fatalf("Core.RetryStart after explicit recovery: %v", err)
	}
	if !vpn.started {
		t.Fatal("VPN component did not start after explicit recovery and RetryStart")
	}
	if !c.Ready() {
		t.Fatal("Core did not become ready after explicit recovery and RetryStart")
	}
	if got := c.Status(); got.State == state.StateDegraded {
		t.Fatalf("Core remained degraded after successful recovery: %+v", got)
	}
	if err := mgr.ReconcileRuntime(ctx); err != nil {
		t.Fatalf("post-start ReconcileRuntime after explicit recovery: %v", err)
	}
	rec = readJournalFromStore(t, h.store)
	if rec.Operation.State != StateRolledBack || rec.Operation.Result != "recovered_previous" || rec.Recovery.Attempt != 2 {
		t.Fatalf("journal after explicit recovery resume = %+v recovery=%+v", rec.Operation, rec.Recovery)
	}
	if got := h2.settings().Intent; got != config.IntentEnabled {
		t.Fatalf("runtime intent after recovery resume = %q", got)
	}
}
