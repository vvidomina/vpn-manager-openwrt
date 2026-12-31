package api

import (
	"context"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/txn"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// candidateRuntime is a narrow deterministic double for the candidate API
// contract. It records which write path was used.
type candidateRuntime struct {
	fakeSelectionRuntime
	view              engine.ConfigView
	saveCandidateCall int
	saveConfigCall    int
	discardCall       int
	discardErr        error
}

func (r *candidateRuntime) GetConfig(context.Context) (engine.ConfigView, error) { return r.view, nil }

func (r *candidateRuntime) SaveConfig(context.Context, config.Config, int64) (engine.ConfigView, error) {
	r.saveConfigCall++
	return engine.ConfigView{}, vmerrors.New(vmerrors.CodeConflict, "legacy", "confirmed save must not be called by config.set")
}

func (r *candidateRuntime) SaveCandidateConfig(_ context.Context, cfg config.Config, expected int64) (engine.ConfigView, error) {
	if expected != r.view.Revision {
		return engine.ConfigView{}, vmerrors.New(vmerrors.CodeConflict, "engine.candidate", "revision conflict")
	}
	if err := cfg.Validate(); err != nil {
		return engine.ConfigView{}, err
	}
	r.saveCandidateCall++
	r.view.Settings = cfg
	r.view.Revision++
	r.view.CandidateRevision = r.view.Revision
	r.view.CandidateState = engine.CandidateStateModified
	r.view.ConfigState = r.view.CandidateState
	return r.view, nil
}

func (r *candidateRuntime) DiscardCandidateConfig(_ context.Context, expected int64) (engine.ConfigView, error) {
	r.discardCall++
	if r.discardErr != nil {
		return engine.ConfigView{}, r.discardErr
	}
	if expected != r.view.Revision {
		return engine.ConfigView{}, vmerrors.New(vmerrors.CodeConflict, "engine.discard", "revision conflict")
	}
	r.view.Settings.DirectOnFail = true
	r.view.CandidateState = engine.CandidateStateUnchanged
	r.view.ConfigState = r.view.CandidateState
	return r.view, nil
}

func candidateView() engine.ConfigView {
	confirmedRev := int64(55)
	appliedRev := int64(55)
	cfg := config.Default()
	cfg.DirectOnFail = false
	return engine.ConfigView{
		Revision:          56,
		CandidateRevision: 56,
		Settings:          cfg,
		ConfirmedSettings: cfg,
		ConfigState:       engine.CandidateStateModified,
		CandidateState:    engine.CandidateStateModified,
		ConfirmedRevision: &confirmedRev,
		ConfirmedState:    engine.ConfirmedStateConfirmed,
		Runtime: engine.RuntimeConfigState{
			ProcessRunning:   true,
			ApplicationState: engine.ApplicationApplied,
			AppliedRevision:  &appliedRev,
		},
	}
}

func TestConfigGetDistinguishesCandidateConfirmedAndRuntimeWithoutSecrets(t *testing.T) {
	rt := &candidateRuntime{view: candidateView()}
	svc := New(nil)
	svc.SetRuntime(rt)
	res, err := svc.Invoke(context.Background(), "vpnmanager.config", "get", map[string]any{})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if res["revision"] != int64(56) || res["candidate_revision"] != int64(56) {
		t.Fatalf("candidate revisions = %+v", res)
	}
	if res["candidate_state"] != engine.CandidateStateModified || res["confirmed_state"] != engine.ConfirmedStateConfirmed {
		t.Fatalf("states = %+v", res)
	}
	if res["confirmed_revision"] != int64(55) || res["config_state"] != engine.CandidateStateModified {
		t.Fatalf("config_state must equal candidate_state: %+v", res)
	}
	if res["config_state"] != res["candidate_state"] {
		t.Fatalf("config_state %q != candidate_state %q", res["config_state"], res["candidate_state"])
	}
	runtime, ok := res["runtime"].(map[string]any)
	if !ok {
		t.Fatalf("runtime missing: %+v", res["runtime"])
	}
	if runtime["process_running"] != true || runtime["application_state"] != engine.ApplicationApplied || runtime["applied_revision"] != int64(55) {
		t.Fatalf("runtime = %+v", runtime)
	}
	settings := res["settings"].(map[string]any)
	for _, forbidden := range []string{"password", "uuid", "url", "private_key", "public_key", "subscription_url", "token"} {
		if _, exists := settings[forbidden]; exists {
			t.Fatalf("config.get exposes secret-bearing field %q", forbidden)
		}
	}
	if settings["direct_on_failure"] != false {
		t.Fatalf("settings = %+v", settings)
	}
}

func TestConfigGetHandlesUnknownConfirmedStateAndNoBaseline(t *testing.T) {
	view := candidateView()
	view.ConfirmedRevision = nil
	view.ConfirmedState = engine.ConfirmedStateUnknown
	view.CandidateState = engine.CandidateStateUnknown
	view.Runtime.AppliedRevision = nil
	view.Runtime.ApplicationState = engine.ApplicationPending
	view.ConfigState = engine.CandidateStateUnknown
	svc := New(nil)
	svc.SetRuntime(&candidateRuntime{view: view})
	res, err := svc.Invoke(context.Background(), "vpnmanager.config", "get", map[string]any{})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if res["confirmed_revision"] != nil || res["confirmed_state"] != engine.ConfirmedStateUnknown {
		t.Fatalf("confirmed state = %+v", res)
	}
	if res["candidate_state"] != engine.CandidateStateUnknown || res["config_state"] != engine.CandidateStateUnknown {
		t.Fatalf("candidate/config state = %+v", res)
	}
	runtime := res["runtime"].(map[string]any)
	if runtime["applied_revision"] != nil || runtime["application_state"] != engine.ApplicationPending {
		t.Fatalf("runtime = %+v", runtime)
	}
}

func TestConfigSetUsesCandidatePathOnly(t *testing.T) {
	rt := &candidateRuntime{view: candidateView()}
	svc := New(nil)
	svc.SetRuntime(rt)
	res, err := svc.Invoke(context.Background(), "vpnmanager.config", "set", map[string]any{
		"patch":             map[string]any{"direct_on_failure": true},
		"expected_revision": 56,
	})
	if err != nil {
		t.Fatalf("set: %v", err)
	}
	if rt.saveCandidateCall != 1 || rt.saveConfigCall != 0 {
		t.Fatalf("write path: candidate=%d confirmed=%d", rt.saveCandidateCall, rt.saveConfigCall)
	}
	if res["revision"] != int64(57) || res["candidate_revision"] != int64(57) || res["candidate_state"] != engine.CandidateStateModified {
		t.Fatalf("set response = %+v", res)
	}
	if res["config_state"] != engine.CandidateStateModified || res["config_state"] != res["candidate_state"] {
		t.Fatalf("config_state must report candidate state: %+v", res)
	}
	if _, err := svc.Invoke(context.Background(), "vpnmanager.config", "set", map[string]any{
		"patch": map[string]any{"direct_on_failure": false}, "expected_revision": 56,
	}); vmerrors.CodeOf(err) != vmerrors.CodeConflict {
		t.Fatalf("stale set error = %v", err)
	}
	if rt.saveCandidateCall != 1 || rt.saveConfigCall != 0 {
		t.Fatalf("stale set called write path: candidate=%d confirmed=%d", rt.saveCandidateCall, rt.saveConfigCall)
	}
}

func TestConfigDiscardSemanticsAndErrors(t *testing.T) {
	rt := &candidateRuntime{view: candidateView()}
	svc := New(nil)
	svc.SetRuntime(rt)
	if _, err := svc.Invoke(context.Background(), "vpnmanager.config", "discard", map[string]any{"expected_revision": 0}); vmerrors.CodeOf(err) != vmerrors.CodeConflict {
		t.Fatalf("stale discard error = %v", err)
	}
	res, err := svc.Invoke(context.Background(), "vpnmanager.config", "discard", map[string]any{"expected_revision": 56})
	if err != nil {
		t.Fatalf("discard: %v", err)
	}
	if res["revision"] != int64(56) || res["candidate_state"] != engine.CandidateStateUnchanged || res["config_state"] != engine.CandidateStateUnchanged {
		t.Fatalf("discard response = %+v", res)
	}
	if rt.discardCall != 2 || rt.saveConfigCall != 0 || rt.saveCandidateCall != 0 {
		t.Fatalf("discard must use only the candidate discard path: %+v", rt)
	}
	rt.discardErr = vmerrors.New(vmerrors.CodeConflict, "engine.discard", "no confirmed configuration baseline exists; candidate was not modified")
	if _, err := svc.Invoke(context.Background(), "vpnmanager.config", "discard", map[string]any{"expected_revision": 56}); vmerrors.CodeOf(err) != vmerrors.CodeConflict {
		t.Fatalf("no-baseline discard error = %v", err)
	}
	if rt.view.CandidateState != engine.CandidateStateUnchanged {
		t.Fatalf("failed discard changed candidate state: %+v", rt.view)
	}
}

type applyTxnStub struct{}

func (applyTxnStub) Begin(context.Context, txn.Request) (txn.Operation, error) {
	return txn.Operation{State: txn.StateCommitted, Result: "committed"}, nil
}
func (applyTxnStub) Status(context.Context, string) (txn.Operation, error) {
	return txn.Operation{}, nil
}
func (applyTxnStub) Latest(context.Context) (txn.Operation, error) {
	return txn.Operation{State: "idle"}, nil
}
func (applyTxnStub) Rollback(context.Context, string, string) error { return nil }
func (applyTxnStub) Recover(context.Context) (txn.RecoveryReport, error) {
	return txn.RecoveryReport{Recovered: true, State: "rolled_back", Outcome: "recovered_previous", Attempt: 2}, nil
}
func (applyTxnStub) ReconcileRuntime(context.Context) error { return nil }

func TestConfigApplyUsesTransactionManagerAndValidatesRevision(t *testing.T) {
	rt := &candidateRuntime{view: candidateView()}
	svc := New(&fakeCore{ready: true})
	svc.SetRuntime(rt)
	svc.SetTransactions(applyTxnStub{})
	before := rt.view
	_, err := svc.Invoke(context.Background(), "vpnmanager.config", "apply", map[string]any{"expected_revision": 55})
	if vmerrors.CodeOf(err) != vmerrors.CodeConflict {
		t.Fatalf("stale apply expected_revision error = %v, want VM_ERR_CONFLICT", err)
	}
	if _, err := svc.Invoke(context.Background(), "vpnmanager.config", "apply", map[string]any{}); vmerrors.CodeOf(err) != vmerrors.CodeInvalidArgument {
		t.Fatalf("apply without expected_revision error = %v", err)
	}
	if rt.saveCandidateCall != 0 || rt.saveConfigCall != 0 || rt.discardCall != 0 {
		t.Fatalf("rejected apply called a write path: %+v", rt)
	}
	if rt.view.Revision != before.Revision || rt.view.Settings.DirectOnFail != before.Settings.DirectOnFail {
		t.Fatal("rejected apply changed the candidate or confirmed view")
	}
	// Without the production Transaction Manager Apply is unavailable; there
	// is no browser-canary-only refusal or bypass path.
	bare := New(&fakeCore{ready: true})
	bare.SetRuntime(rt)
	if _, err := bare.Invoke(context.Background(), "vpnmanager.config", "apply", map[string]any{"expected_revision": 56}); vmerrors.CodeOf(err) != vmerrors.CodeInvalidState {
		t.Fatalf("apply without transaction manager error = %v", err)
	}
	res, err := svc.Invoke(context.Background(), "vpnmanager.config", "apply", map[string]any{"expected_revision": 56, "client_token": "tok-1"})
	if err != nil {
		t.Fatalf("apply via transaction manager: %v", err)
	}
	if res["op_id"] != "op-1" {
		t.Fatalf("apply response = %+v", res)
	}
}

func TestConfigApplyNeverForcesRuntimeIntentEnabled(t *testing.T) {
	rt := &candidateRuntime{view: candidateView()}
	rt.view.Settings.Intent = config.IntentDisabled
	fc := &fakeCore{ready: true}
	svc := New(fc)
	svc.SetRuntime(rt)
	svc.SetTransactions(applyTxnStub{})
	if _, err := svc.Invoke(context.Background(), "vpnmanager.config", "apply", map[string]any{"expected_revision": 56}); err != nil {
		t.Fatalf("apply: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		fc.mu.Lock()
		n := len(fc.intents)
		var got []bool
		got = append(got, fc.intents...)
		fc.mu.Unlock()
		if n > 0 {
			for _, enabled := range got {
				if enabled {
					t.Fatalf("Apply forced runtime intent enabled: %v", got)
				}
			}
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("Apply did not publish the authoritative runtime intent")
}

func TestConfigRecoverRetriesResumesCoreAndReconciles(t *testing.T) {
	rt := &candidateRuntime{view: candidateView()}
	fc := &fakeCore{ready: false}
	svc := New(fc)
	svc.SetRuntime(rt)
	svc.SetTransactions(&recoverTxnStub{t: &recoverOrder{}, core: fc})
	res, err := svc.Invoke(context.Background(), "vpnmanager.config", "recover", map[string]any{})
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	if res["recovered"] != true || res["state"] != "rolled_back" || res["attempt"] != int64(2) {
		t.Fatalf("recover response = %+v", res)
	}
	if fc.retryCalls != 1 {
		t.Fatalf("RetryStart calls = %d, want 1", fc.retryCalls)
	}
	if !fc.ready {
		t.Fatal("core did not become ready after recovery resume")
	}
}

type recoverOrder struct {
	order []string
}

type recoverTxnStub struct {
	applyTxnStub
	t    *recoverOrder
	core *fakeCore
}

func (r *recoverTxnStub) Recover(ctx context.Context) (txn.RecoveryReport, error) {
	r.t.order = append(r.t.order, "recover")
	return txn.RecoveryReport{Recovered: true, State: "rolled_back", Outcome: "recovered_previous", Attempt: 2}, nil
}

func (r *recoverTxnStub) ReconcileRuntime(ctx context.Context) error {
	r.t.order = append(r.t.order, "reconcile")
	return nil
}

func (f *fakeCore) recordRetryStart() { f.retryCalls++ }

func TestConfigValidateDoesNotMutateCandidate(t *testing.T) {
	rt := &candidateRuntime{view: candidateView()}
	svc := New(nil)
	svc.SetRuntime(rt)
	res, err := svc.Invoke(context.Background(), "vpnmanager.config", "validate", map[string]any{
		"settings": map[string]any{"direct_on_failure": true},
	})
	if err != nil || res["valid"] != true {
		t.Fatalf("validate = %+v, %v", res, err)
	}
	if rt.saveCandidateCall != 0 || rt.saveConfigCall != 0 || rt.view.Settings.DirectOnFail {
		t.Fatal("validate changed the candidate or confirmed configuration")
	}
}
