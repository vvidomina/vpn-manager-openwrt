package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func seedConfirmedBaseline(t *testing.T, h *harness) int64 {
	t.Helper()
	confirmed, err := h.engine.loadSettings()
	if err != nil {
		t.Fatal(err)
	}
	rev, err := ConfigRevision(confirmed)
	if err != nil {
		t.Fatal(err)
	}
	snapshotID := fmt.Sprintf("lg-test-%d", rev)
	snapshotBytes, snap, err := config.MarshalLastGoodSnapshot(snapshotID, "seed-confirmed", confirmed,
		[]byte(`{"inbounds":[],"outbounds":[]}`),
		config.SnapshotPolicy{Generation: 1, Mode: "capture", AlwaysDirect: []string{}, UDPAllowlist: []config.PortRange{}},
		"", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.WriteAtomicOutcome(config.SnapshotFileName(snapshotID), snapshotBytes, storage.FileMode); err != nil {
		t.Fatalf("write confirmed snapshot: %v", err)
	}
	body, _, err := config.MarshalConfirmedSnapshotMarker(snapshotBytes, snap, time.Now(), "seed-confirmed")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.WriteAtomicOutcome(config.ConfirmedMarkerFileName, body, storage.FileMode); err != nil {
		t.Fatalf("write confirmed marker: %v", err)
	}
	return rev
}

func readCandidateFile(t *testing.T, h *harness) config.Config {
	t.Helper()
	body, err := h.store.Read(config.CandidateFileName)
	if err != nil {
		t.Fatalf("read candidate: %v", err)
	}
	cfg, err := config.ParseCandidate(body)
	if err != nil {
		t.Fatalf("parse candidate: %v", err)
	}
	return cfg
}

func TestCandidateSaveDoesNotChangeConfirmedOrRuntime(t *testing.T) {
	h := newHarness(t, server("srv_1", false))
	ctx := context.Background()
	view, err := h.engine.GetConfig(ctx)
	if err != nil {
		t.Fatalf("GetConfig: %v", err)
	}
	if view.ConfirmedState != ConfirmedStateUnknown || view.ConfirmedRevision != nil {
		t.Fatalf("fresh install must not claim a confirmed baseline: %+v", view)
	}
	if view.CandidateState != CandidateStateUnknown {
		t.Fatalf("candidate_state = %q, want unknown", view.CandidateState)
	}
	if view.Runtime.ApplicationState != ApplicationNotActive || view.Runtime.ProcessRunning {
		t.Fatalf("runtime = %+v", view.Runtime)
	}
	originalConfirmedBody, err := h.store.Read(config.SettingsFileName)
	if err != nil {
		t.Fatal(err)
	}
	cfg := view.Settings
	cfg.DirectOnFail = false
	saved, err := h.engine.SaveCandidateConfig(ctx, cfg, view.Revision)
	if err != nil {
		t.Fatalf("SaveCandidateConfig: %v", err)
	}
	if saved.Revision == view.Revision || saved.CandidateRevision != saved.Revision {
		t.Fatalf("candidate revision did not change: before=%d after=%+v", view.Revision, saved)
	}
	if saved.Settings.DirectOnFail {
		t.Fatal("candidate value was not saved")
	}
	if readCandidateFile(t, h).DirectOnFail {
		t.Fatal("candidate file does not contain the new value")
	}
	confirmedBody, err := h.store.Read(config.SettingsFileName)
	if err != nil {
		t.Fatal(err)
	}
	if string(confirmedBody) != string(originalConfirmedBody) {
		t.Fatal("candidate save changed the confirmed settings.json")
	}
	confirmed, err := h.engine.loadSettings()
	if err != nil || !confirmed.DirectOnFail {
		t.Fatalf("confirmed settings changed: %+v %v", confirmed, err)
	}
	if h.runner.started != 0 || h.runner.running {
		t.Fatalf("candidate save touched the running child: started=%d running=%v", h.runner.started, h.runner.running)
	}
	// The candidate survives a daemon restart (new engine on the same store).
	restarted := h.newEngine(t, h.runner)
	after, err := restarted.GetConfig(ctx)
	if err != nil {
		t.Fatalf("GetConfig after restart: %v", err)
	}
	if after.Settings.DirectOnFail || after.Revision != saved.Revision {
		t.Fatalf("candidate did not survive restart: %+v", after)
	}
}

func TestCandidateSaveRejectsInvalidAndStaleWithoutChanges(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	view, err := h.engine.GetConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	good := view.Settings
	good.DirectOnFail = false
	first, err := h.engine.SaveCandidateConfig(ctx, good, view.Revision)
	if err != nil {
		t.Fatalf("first candidate save: %v", err)
	}
	before := readCandidateFile(t, h)

	bad := good
	bad.Strategy = config.Strategy("fastest")
	if _, err := h.engine.SaveCandidateConfig(ctx, bad, first.Revision); vmerrors.CodeOf(err) != vmerrors.CodeValidation {
		t.Fatalf("invalid config error = %v, want VM_ERR_VALIDATION", err)
	}
	bad2 := good
	bad2.UDP.Allowlist = []config.PortRange{{From: 6005, To: 6000}}
	if _, err := h.engine.SaveCandidateConfig(ctx, bad2, first.Revision); vmerrors.CodeOf(err) != vmerrors.CodeValidation {
		t.Fatalf("invalid range error = %v, want VM_ERR_VALIDATION", err)
	}
	if _, err := h.engine.SaveCandidateConfig(ctx, good, view.Revision); vmerrors.CodeOf(err) != vmerrors.CodeConflict {
		t.Fatalf("stale revision error = %v, want VM_ERR_CONFLICT", err)
	}
	after := readCandidateFile(t, h)
	if after.DirectOnFail != before.DirectOnFail || len(after.UDP.Allowlist) != len(before.UDP.Allowlist) {
		t.Fatal("a rejected save changed the candidate")
	}
}

func TestCandidateConcurrentUpdatesDoNotOverwrite(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	view, err := h.engine.GetConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var okCount, conflictCount atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			cfg := view.Settings
			// Every competing write must change the canonical document; otherwise
			// a no-op save could legally succeed with the same expected revision.
			cfg.DirectOnFail = n%2 == 0
			cfg.UDP.Allowlist = []config.PortRange{{From: 6000 + n, To: 6000 + n}}
			_, err := h.engine.SaveCandidateConfig(ctx, cfg, view.Revision)
			switch {
			case err == nil:
				okCount.Add(1)
			case vmerrors.Is(err, vmerrors.CodeConflict):
				conflictCount.Add(1)
			default:
				t.Errorf("unexpected error: %v", err)
			}
		}(i)
	}
	wg.Wait()
	if okCount.Load() != 1 || conflictCount.Load() != 7 {
		t.Fatalf("ok=%d conflict=%d, want 1 and 7", okCount.Load(), conflictCount.Load())
	}
}

func TestCandidateDiscardRestoreAndFailurePaths(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	// No confirmed baseline: discard fails explicitly and preserves candidate.
	view, err := h.engine.GetConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cfg := view.Settings
	cfg.DirectOnFail = false
	saved, err := h.engine.SaveCandidateConfig(ctx, cfg, view.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.engine.DiscardCandidateConfig(ctx, saved.Revision); vmerrors.CodeOf(err) != vmerrors.CodeConflict {
		t.Fatalf("discard without baseline error = %v, want VM_ERR_INVALID_STATE", err)
	}
	if readCandidateFile(t, h).DirectOnFail {
		t.Fatal("failed discard changed the candidate")
	}

	// With a valid confirmed baseline, discard restores the confirmed values
	// and leaves confirmed settings, marker, intent and runtime untouched.
	confirmedRev := seedConfirmedBaseline(t, h)
	view, err = h.engine.GetConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if view.ConfirmedState != ConfirmedStateConfirmed || view.ConfirmedRevision == nil || *view.ConfirmedRevision != confirmedRev {
		t.Fatalf("confirmed baseline not reported: %+v", view)
	}
	if view.CandidateState != CandidateStateModified || view.ConfigState != view.CandidateState {
		t.Fatalf("candidate_state = %q config_state = %q, want modified", view.CandidateState, view.ConfigState)
	}
	confirmedBefore, err := h.store.Read(config.SettingsFileName)
	if err != nil {
		t.Fatal(err)
	}
	markerBefore, err := h.store.Read(config.ConfirmedMarkerFileName)
	if err != nil {
		t.Fatal(err)
	}
	// Stale discard is rejected without changing the candidate.
	if _, err := h.engine.DiscardCandidateConfig(ctx, saved.Revision-1); vmerrors.CodeOf(err) != vmerrors.CodeConflict {
		t.Fatalf("stale discard error = %v, want VM_ERR_CONFLICT", err)
	}
	if readCandidateFile(t, h).DirectOnFail {
		t.Fatal("stale discard changed the candidate")
	}
	discarded, err := h.engine.DiscardCandidateConfig(ctx, saved.Revision)
	if err != nil {
		t.Fatalf("discard: %v", err)
	}
	if discarded.CandidateState != CandidateStateUnchanged || discarded.Revision != confirmedRev || !discarded.Settings.DirectOnFail {
		t.Fatalf("discard result = %+v", discarded)
	}
	if readCandidateFile(t, h).DirectOnFail != true {
		t.Fatal("candidate was not restored from the confirmed baseline")
	}
	if got, err := h.store.Read(config.SettingsFileName); err != nil || string(got) != string(confirmedBefore) {
		t.Fatal("discard changed settings.json")
	}
	if got, err := h.store.Read(config.ConfirmedMarkerFileName); err != nil || string(got) != string(markerBefore) {
		t.Fatal("discard changed the confirmed marker")
	}
	if h.runner.started != 0 || h.runner.running {
		t.Fatal("discard touched the running child")
	}

	// A failed discard (candidate path is unreadable) leaves both candidate and
	// confirmed data unchanged.
	if err := os.Remove(filepath.Join(h.root, config.CandidateFileName)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(h.root, config.CandidateFileName), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := h.engine.DiscardCandidateConfig(ctx, confirmedRev); err == nil {
		t.Fatal("discard succeeded with an unreadable candidate path")
	}
	if got, err := h.store.Read(config.SettingsFileName); err != nil || string(got) != string(confirmedBefore) {
		t.Fatal("failed discard changed settings.json")
	}
	if err := os.Remove(filepath.Join(h.root, config.CandidateFileName)); err != nil {
		t.Fatal(err)
	}

	// A corrupt confirmed marker is reported as unknown, never as confirmed,
	// and discard refuses without touching the candidate.
	if err := os.WriteFile(filepath.Join(h.root, config.ConfirmedMarkerFileName), []byte(`{"schema_version":1,"state":"confirmed","revision":`), 0o600); err != nil {
		t.Fatal(err)
	}
	view, err = h.engine.GetConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if view.ConfirmedState != ConfirmedStateUnknown || view.ConfirmedRevision != nil {
		t.Fatalf("corrupt marker reported as confirmed: %+v", view)
	}
	if _, err := h.engine.DiscardCandidateConfig(ctx, confirmedRev); vmerrors.CodeOf(err) != vmerrors.CodeConflict {
		t.Fatalf("discard with corrupt marker error = %v, want VM_ERR_CONFLICT", err)
	}
}

func TestCandidateAndDiscardDoNotChangeIntentOrPolicyInputs(t *testing.T) {
	h := newHarness(t, server("srv_1", false))
	ctx := context.Background()
	p := customProfile(t, h, "Main")
	if err := h.mgrs.Assign(ctx, "srv_1", p.ID); err != nil {
		t.Fatalf("Assign: %v", err)
	}
	if _, err := h.engine.Enable(ctx, "", p.ID); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	confirmed, err := h.engine.loadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if confirmed.Intent != config.IntentEnabled {
		t.Fatalf("intent after Enable = %q", confirmed.Intent)
	}
	confirmedBody, err := h.store.Read(config.SettingsFileName)
	if err != nil {
		t.Fatal(err)
	}
	seedConfirmedBaseline(t, h)
	view, err := h.engine.GetConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if view.Runtime.ApplicationState != ApplicationApplied || !view.Runtime.ProcessRunning || view.Runtime.AppliedRevision == nil {
		t.Fatalf("runtime state = %+v", view.Runtime)
	}
	cfg := view.Settings
	cfg.DirectOnFail = false
	cfg.UDP.Allowlist = []config.PortRange{{From: 443, To: 443}}
	saved, err := h.engine.SaveCandidateConfig(ctx, cfg, view.Revision)
	if err != nil {
		t.Fatal(err)
	}
	if h.runner.started != 1 || !h.runner.running {
		t.Fatalf("candidate save changed child state: started=%d running=%v", h.runner.started, h.runner.running)
	}
	if got, _ := h.store.Read(config.SettingsFileName); string(got) != string(confirmedBody) {
		t.Fatal("candidate save changed confirmed settings (including intent)")
	}
	if _, err := h.engine.DiscardCandidateConfig(ctx, saved.Revision); err != nil {
		t.Fatal(err)
	}
	if h.runner.started != 1 || !h.runner.running {
		t.Fatalf("discard changed child state: started=%d running=%v", h.runner.started, h.runner.running)
	}
	if got, _ := h.store.Read(config.SettingsFileName); string(got) != string(confirmedBody) {
		t.Fatal("discard changed confirmed settings (including intent)")
	}
}

func TestEnableDisableDoNotChangeCandidateRevisionOrConfirmedMarker(t *testing.T) {
	h := newHarness(t, server("srv_1", false))
	ctx := context.Background()
	confirmedRev := seedConfirmedBaseline(t, h)
	markerBefore, err := h.store.Read(config.ConfirmedMarkerFileName)
	if err != nil {
		t.Fatal(err)
	}
	before, err := h.engine.GetConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if before.Revision != confirmedRev || before.CandidateRevision != confirmedRev {
		t.Fatalf("initial revisions = %+v, want %d", before, confirmedRev)
	}
	if before.ConfirmedState != ConfirmedStateConfirmed || before.CandidateState != CandidateStateUnchanged {
		t.Fatalf("initial states = %+v, want confirmed/unchanged", before)
	}

	if _, err := h.engine.Enable(ctx, "", ""); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	afterEnable, err := h.engine.GetConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if afterEnable.Revision != before.Revision || afterEnable.CandidateRevision != before.Revision {
		t.Fatalf("Enable changed candidate revision: before=%d after=%+v", before.Revision, afterEnable)
	}
	if afterEnable.ConfirmedState != ConfirmedStateConfirmed || afterEnable.ConfirmedRevision == nil || *afterEnable.ConfirmedRevision != confirmedRev {
		t.Fatalf("Enable invalidated the confirmed marker: %+v", afterEnable)
	}
	if afterEnable.CandidateState != CandidateStateUnchanged || afterEnable.ConfigState != CandidateStateUnchanged {
		t.Fatalf("Enable changed an unchanged candidate: %+v", afterEnable)
	}
	if afterEnable.Settings.Intent != config.IntentEnabled {
		t.Fatalf("candidate view intent after Enable = %q", afterEnable.Settings.Intent)
	}
	if got, err := h.store.Read(config.ConfirmedMarkerFileName); err != nil || string(got) != string(markerBefore) {
		t.Fatal("Enable changed the confirmed marker file")
	}

	cfg := afterEnable.Settings
	cfg.DirectOnFail = false
	saved, err := h.engine.SaveCandidateConfig(ctx, cfg, afterEnable.Revision)
	if err != nil {
		t.Fatalf("SaveCandidateConfig: %v", err)
	}
	if saved.CandidateState != CandidateStateModified || saved.ConfigState != saved.CandidateState {
		t.Fatalf("candidate should be modified: %+v", saved)
	}

	if err := h.engine.Disable(ctx); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	afterDisable, err := h.engine.GetConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if afterDisable.Revision != saved.Revision || afterDisable.CandidateRevision != saved.Revision {
		t.Fatalf("Disable changed candidate revision: before=%d after=%+v", saved.Revision, afterDisable)
	}
	if afterDisable.ConfirmedState != ConfirmedStateConfirmed || afterDisable.ConfirmedRevision == nil || *afterDisable.ConfirmedRevision != confirmedRev {
		t.Fatalf("Disable invalidated the confirmed marker: %+v", afterDisable)
	}
	if afterDisable.CandidateState != CandidateStateModified || afterDisable.ConfigState != CandidateStateModified {
		t.Fatalf("Disable changed candidate state: %+v", afterDisable)
	}
	if afterDisable.Settings.Intent != config.IntentDisabled {
		t.Fatalf("candidate view intent after Disable = %q", afterDisable.Settings.Intent)
	}
	if got, err := h.store.Read(config.ConfirmedMarkerFileName); err != nil || string(got) != string(markerBefore) {
		t.Fatal("Disable changed the confirmed marker file")
	}
}

func TestStaleCandidateIntentCannotOverrideRuntimeIntent(t *testing.T) {
	h := newHarness(t, server("srv_1", false))
	ctx := context.Background()
	confirmed := h.cfg
	confirmed.Intent = config.IntentEnabled
	if err := h.engine.saveSettings(confirmed); err != nil {
		t.Fatal(err)
	}
	seedConfirmedBaseline(t, h)
	stale := config.Default()
	stale.Intent = config.IntentDisabled
	stale.DirectOnFail = false
	body, err := config.MarshalCandidate(stale)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.root, config.CandidateFileName), body, 0o600); err != nil {
		t.Fatal(err)
	}
	view, err := h.engine.GetConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if view.Settings.Intent != config.IntentEnabled {
		t.Fatalf("stale candidate intent became effective: %q", view.Settings.Intent)
	}
	if view.CandidateState != CandidateStateModified {
		t.Fatalf("candidate state = %q, want modified by direct_on_failure only", view.CandidateState)
	}
	if view.ConfirmedState != ConfirmedStateConfirmed {
		t.Fatalf("confirmed state = %q, want confirmed", view.ConfirmedState)
	}

	cfg := view.Settings
	cfg.Intent = config.IntentDisabled
	cfg.Strategy = config.StrategyLeastPing
	saved, err := h.engine.SaveCandidateConfig(ctx, cfg, view.Revision)
	if err != nil {
		t.Fatalf("SaveCandidateConfig: %v", err)
	}
	if saved.Settings.Intent != config.IntentEnabled || saved.Settings.Strategy != config.StrategyLeastPing {
		t.Fatalf("saved candidate view = %+v", saved.Settings)
	}
	if onDisk := readCandidateFile(t, h); onDisk.Intent != config.IntentEnabled {
		t.Fatalf("candidate file intent = %q, want confirmed runtime intent", onDisk.Intent)
	}
	if confirmedNow, _ := h.engine.loadSettings(); confirmedNow.Intent != config.IntentEnabled {
		t.Fatalf("candidate save changed confirmed intent: %q", confirmedNow.Intent)
	}

	// Discard restores editable fields but keeps the current runtime intent.
	discarded, err := h.engine.DiscardCandidateConfig(ctx, saved.Revision)
	if err != nil {
		t.Fatalf("Discard: %v", err)
	}
	if discarded.Settings.Intent != config.IntentEnabled {
		t.Fatalf("discard changed runtime intent in view: %q", discarded.Settings.Intent)
	}
	if onDisk := readCandidateFile(t, h); onDisk.Intent != config.IntentEnabled {
		t.Fatalf("discard wrote stale intent: %q", onDisk.Intent)
	}
}

func TestCandidateWritersFailExplicitlyWhenCandidateLockUnavailable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("candidate OS lock uses Unix flock; verified in WSL2")
	}
	h := newHarness(t, server("srv_1", false))
	ctx := context.Background()
	seedConfirmedBaseline(t, h)
	view, err := h.engine.GetConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(h.root, config.CandidateLockFileName)
	if err := os.Remove(lockPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(lockPath, 0o700); err != nil {
		t.Fatal(err)
	}
	cfg := view.Settings
	cfg.DirectOnFail = false
	if _, err := h.engine.SaveCandidateConfig(ctx, cfg, view.Revision); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("SaveCandidateConfig lock error = %v, want VM_ERR_STORAGE", err)
	}
	if err := h.engine.SetStrategy(ctx, "leastPing"); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("SetStrategy lock error = %v, want VM_ERR_STORAGE", err)
	}
	if err := h.engine.SetOverride(ctx, "srv_1"); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("SetOverride lock error = %v, want VM_ERR_STORAGE", err)
	}
	if _, err := h.engine.DiscardCandidateConfig(ctx, view.Revision); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("DiscardCandidateConfig lock error = %v, want VM_ERR_STORAGE", err)
	}
	if exists, err := h.store.Exists(config.CandidateFileName); err != nil || exists {
		t.Fatalf("lock failure created a candidate: exists=%v err=%v", exists, err)
	}
}

func TestCandidateCorruptionDoesNotAffectConfirmed(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	confirmedBefore, err := h.store.Read(config.SettingsFileName)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(h.root, config.CandidateFileName), []byte(`{"schema_version":1,"settings":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := h.engine.GetConfig(ctx); err == nil {
		t.Fatal("GetConfig accepted a corrupt candidate")
	}
	if got, err := h.store.Read(config.SettingsFileName); err != nil || string(got) != string(confirmedBefore) {
		t.Fatal("candidate corruption changed settings.json")
	}
	if _, err := h.engine.SaveCandidateConfig(ctx, config.Default(), 1); err == nil {
		t.Fatal("SaveCandidateConfig succeeded with a corrupt candidate")
	}
	if got, _ := h.store.Read(config.SettingsFileName); string(got) != string(confirmedBefore) {
		t.Fatal("failed candidate save changed settings.json")
	}
}
