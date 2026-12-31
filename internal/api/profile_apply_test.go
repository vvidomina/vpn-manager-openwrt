package api

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/txn"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

type profileApplyCore struct {
	fakeCore
	submitErr error
	started   bool
	finishCh  chan error
}

func newProfileApplyCore() *profileApplyCore {
	return &profileApplyCore{
		fakeCore: fakeCore{ready: true},
		started:  true,
		finishCh: make(chan error, 1),
	}
}

func (c *profileApplyCore) SubmitOperation(string, string) (string, bool, error) {
	if c.submitErr != nil {
		return "", false, c.submitErr
	}
	return "op-profile", c.started, nil
}

func (c *profileApplyCore) SetOperationProgress(string, string, int) error { return nil }

func (c *profileApplyCore) FinishOperation(_ string, err error) error {
	c.finishCh <- err
	return nil
}

// fakeProfileTxn records the staged revision and returns a controlled outcome
// so the API test can observe candidate restoration after rollback.
type fakeProfileTxn struct {
	mu        sync.Mutex
	req       txn.Request
	beginErr  error
	op        txn.Operation
	onBegin   func()
	beginDone chan struct{}
	beginOnce sync.Once
}

func newFakeProfileTxn() *fakeProfileTxn {
	return &fakeProfileTxn{
		op:        txn.Operation{State: txn.StateCommitted},
		beginDone: make(chan struct{}),
	}
}

func (f *fakeProfileTxn) Begin(_ context.Context, req txn.Request) (txn.Operation, error) {
	f.mu.Lock()
	f.req = req
	fn := f.onBegin
	op, err := f.op, f.beginErr
	f.mu.Unlock()
	if fn != nil {
		fn()
	}
	f.beginOnce.Do(func() { close(f.beginDone) })
	return op, err
}
func (f *fakeProfileTxn) Status(context.Context, string) (txn.Operation, error) {
	return txn.Operation{}, nil
}
func (f *fakeProfileTxn) Latest(context.Context) (txn.Operation, error) {
	return txn.Operation{}, nil
}
func (f *fakeProfileTxn) Rollback(context.Context, string, string) error { return nil }
func (f *fakeProfileTxn) Recover(context.Context) (txn.RecoveryReport, error) {
	return txn.RecoveryReport{}, nil
}
func (f *fakeProfileTxn) ReconcileRuntime(context.Context) error { return nil }

func applyTestProfile() profiles.Profile {
	return profiles.Profile{
		ID: "prf_new", Name: "New", Mode: profiles.ModeSelective,
		DefaultAction: profiles.ActionDirect, DomainStrategy: profiles.StrategyAsIs,
		Revision: 1, State: profiles.StateSaved, Rules: []profiles.Rule{},
	}
}

func newProfileApplyService(core Core, tx txn.Transactions, rt *candidateRuntime) *Service {
	svc := New(core)
	svc.SetProfiles(&fakeProfiles{items: []profiles.Profile{applyTestProfile()}})
	svc.SetRuntime(rt)
	svc.SetTransactions(tx)
	svc.SetBaseContext(context.Background())
	return svc
}

func profileApplyRuntime() *candidateRuntime {
	rt := &candidateRuntime{view: candidateView()}
	rt.view.ConfirmedSettings.ActiveProfileID = "prf_old"
	rt.view.Settings.ActiveProfileID = "prf_old"
	rt.view.Settings.Intent = config.IntentEnabled
	return rt
}

func TestProfileApplyRefusesInvalidStateWithoutStaging(t *testing.T) {
	rt := profileApplyRuntime()
	core := newProfileApplyCore()
	tx := newFakeProfileTxn()
	svc := newProfileApplyService(core, tx, rt)
	ctx := context.Background()

	// Revision mismatch and unknown profile fail before any candidate write.
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "apply", map[string]any{
		"id": "prf_new", "expected_revision": 41,
	}); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("revision mismatch: %v", err)
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "apply", map[string]any{
		"id": "missing", "expected_revision": 56,
	}); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("unknown profile: %v", err)
	}
	if rt.saveCandidateCall != 0 || rt.view.Settings.ActiveProfileID != "prf_old" {
		t.Fatalf("invalid apply staged a candidate: calls=%d id=%q", rt.saveCandidateCall, rt.view.Settings.ActiveProfileID)
	}
	select {
	case <-tx.beginDone:
		t.Fatal("transaction must not begin for invalid apply")
	default:
	}

	// Disabled runtime intent is refused before staging as well.
	rt.view.Settings.Intent = "disabled"
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "apply", map[string]any{
		"id": "prf_new", "expected_revision": 56,
	}); !vmerrors.Is(err, vmerrors.CodeInvalidState) {
		t.Fatalf("disabled intent: %v", err)
	}
	if rt.saveCandidateCall != 0 {
		t.Fatal("disabled intent must not stage candidate")
	}
}

func TestProfileApplyRestoresCandidateWhenOperationRefused(t *testing.T) {
	rt := profileApplyRuntime()
	core := newProfileApplyCore()
	core.submitErr = vmerrors.New(vmerrors.CodeBusy, "core.submit", "another operation is running")
	tx := newFakeProfileTxn()
	svc := newProfileApplyService(core, tx, rt)

	if _, err := svc.Invoke(context.Background(), "vpnmanager.profiles", "apply", map[string]any{
		"id": "prf_new", "expected_revision": 56,
	}); !vmerrors.Is(err, vmerrors.CodeBusy) {
		t.Fatalf("expected busy error, got %v", err)
	}
	if rt.saveCandidateCall != 2 {
		t.Fatalf("expected stage and restore writes, got %d", rt.saveCandidateCall)
	}
	if rt.view.Settings.ActiveProfileID != "prf_old" || rt.view.ConfirmedSettings.ActiveProfileID != "prf_old" {
		t.Fatalf("failed submit changed active profile: candidate=%q confirmed=%q",
			rt.view.Settings.ActiveProfileID, rt.view.ConfirmedSettings.ActiveProfileID)
	}
	res, err := svc.Invoke(context.Background(), "vpnmanager.profiles", "list", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if res["active_profile_id"] != "prf_old" {
		t.Fatalf("active_profile_id published failed staging: %v", res["active_profile_id"])
	}
	select {
	case <-tx.beginDone:
		t.Fatal("transaction must not begin after refused submit")
	default:
	}
}

func TestProfileApplyRollbackRestoresPreviousActiveCandidateAndConfirmedState(t *testing.T) {
	rt := profileApplyRuntime()
	core := newProfileApplyCore()
	tx := newFakeProfileTxn()
	tx.op = txn.Operation{State: txn.StateRolledBack}
	tx.beginErr = vmerrors.New(vmerrors.CodeRolledBack, "txn.rollback", "xray start failed")
	svc := newProfileApplyService(core, tx, rt)

	res, err := svc.Invoke(context.Background(), "vpnmanager.profiles", "apply", map[string]any{
		"id": "prf_new", "expected_revision": 56,
	})
	if err != nil {
		t.Fatalf("apply request: %v", err)
	}
	if res["op_id"] != "op-profile" || res["expected_revision"] != int64(57) {
		t.Fatalf("apply result = %+v", res)
	}
	select {
	case err := <-core.finishCh:
		if !vmerrors.Is(err, vmerrors.CodeRolledBack) {
			t.Fatalf("finish error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for profile apply transaction")
	}
	tx.mu.Lock()
	gotRev := tx.req.ExpectedRevision
	tx.mu.Unlock()
	if gotRev != 57 {
		t.Fatalf("transaction expected_revision = %d, want staged revision 57", gotRev)
	}
	if rt.view.Settings.ActiveProfileID != "prf_old" || rt.view.ConfirmedSettings.ActiveProfileID != "prf_old" {
		t.Fatalf("rollback left new active profile: candidate=%q confirmed=%q",
			rt.view.Settings.ActiveProfileID, rt.view.ConfirmedSettings.ActiveProfileID)
	}
	if rt.saveCandidateCall != 2 {
		t.Fatalf("expected stage and rollback-restore writes, got %d", rt.saveCandidateCall)
	}
	list, err := svc.Invoke(context.Background(), "vpnmanager.profiles", "list", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if list["active_profile_id"] != "prf_old" {
		t.Fatalf("active_profile_id after rollback = %v", list["active_profile_id"])
	}
}

func TestProfileApplyRollbackPreservesConcurrentCandidateEditAndLaterApply(t *testing.T) {
	rt := profileApplyRuntime()
	core := newProfileApplyCore()
	tx := newFakeProfileTxn()
	tx.op = txn.Operation{State: txn.StateRolledBack}
	tx.beginErr = vmerrors.New(vmerrors.CodeRolledBack, "txn.rollback", "xray start failed")
	concurrentErr := make(chan error, 1)
	tx.onBegin = func() {
		// Another candidate writer changes an unrelated setting after the profile
		// Apply staged active_profile_id and while its transaction runs.
		cur := rt.view.Settings
		cur.DirectOnFail = true
		_, err := rt.SaveCandidateConfig(context.Background(), cur, rt.view.CandidateRevision)
		concurrentErr <- err
	}
	svc := newProfileApplyService(core, tx, rt)
	ctx := context.Background()

	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "apply", map[string]any{
		"id": "prf_new", "expected_revision": 56,
	}); err != nil {
		t.Fatalf("apply request: %v", err)
	}
	select {
	case err := <-core.finishCh:
		if !vmerrors.Is(err, vmerrors.CodeRolledBack) {
			t.Fatalf("finish error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for rolled-back profile apply")
	}
	if err := <-concurrentErr; err != nil {
		t.Fatalf("concurrent candidate edit: %v", err)
	}
	// Stage write, concurrent write, field-level rollback write.
	if rt.saveCandidateCall != 3 {
		t.Fatalf("expected stage, concurrent and rollback writes, got %d", rt.saveCandidateCall)
	}
	if rt.view.Settings.ActiveProfileID != "prf_old" || !rt.view.Settings.DirectOnFail {
		t.Fatalf("rollback lost concurrent edit or left rejected profile staged: %+v", rt.view.Settings)
	}
	if rt.view.ConfirmedSettings.ActiveProfileID != "prf_old" {
		t.Fatalf("confirmed active profile changed: %q", rt.view.ConfirmedSettings.ActiveProfileID)
	}
	if rt.view.CandidateRevision != 59 {
		t.Fatalf("candidate revision = %d, want 59", rt.view.CandidateRevision)
	}

	// A later unrelated Apply must publish the preserved candidate, which still
	// selects the previous profile and the concurrent unrelated edit.
	tx2 := newFakeProfileTxn()
	tx2.op = txn.Operation{State: txn.StateCommitted}
	tx2.onBegin = func() { rt.view.ConfirmedSettings = rt.view.Settings }
	svc.SetTransactions(tx2)
	if _, err := svc.Invoke(ctx, "vpnmanager.config", "apply", map[string]any{
		"expected_revision": 59,
	}); err != nil {
		t.Fatalf("later unrelated Apply: %v", err)
	}
	select {
	case err := <-core.finishCh:
		if err != nil {
			t.Fatalf("later Apply finish error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for later Apply")
	}
	if rt.view.ConfirmedSettings.ActiveProfileID != "prf_old" || !rt.view.ConfirmedSettings.DirectOnFail {
		t.Fatalf("later Apply published rejected profile or lost concurrent edit: %+v", rt.view.ConfirmedSettings)
	}
}

func TestProfileApplyCommitsOnlyAfterTransactionCommit(t *testing.T) {
	rt := profileApplyRuntime()
	core := newProfileApplyCore()
	tx := newFakeProfileTxn()
	tx.op = txn.Operation{State: txn.StateCommitted}
	// Simulate the Transaction Manager publishing confirmed settings only at commit.
	tx.onBegin = func() { rt.view.ConfirmedSettings = rt.view.Settings }
	svc := newProfileApplyService(core, tx, rt)

	if _, err := svc.Invoke(context.Background(), "vpnmanager.profiles", "apply", map[string]any{
		"id": "prf_new", "expected_revision": 56,
	}); err != nil {
		t.Fatalf("apply request: %v", err)
	}
	select {
	case err := <-core.finishCh:
		if err != nil {
			t.Fatalf("commit finish error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for committed apply")
	}
	if rt.saveCandidateCall != 1 {
		t.Fatalf("committed apply must not restore candidate: calls=%d", rt.saveCandidateCall)
	}
	if rt.view.Settings.ActiveProfileID != "prf_new" || rt.view.ConfirmedSettings.ActiveProfileID != "prf_new" {
		t.Fatalf("committed active profile wrong: candidate=%q confirmed=%q",
			rt.view.Settings.ActiveProfileID, rt.view.ConfirmedSettings.ActiveProfileID)
	}
	list, err := svc.Invoke(context.Background(), "vpnmanager.profiles", "list", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if list["active_profile_id"] != "prf_new" {
		t.Fatalf("active_profile_id after commit = %v", list["active_profile_id"])
	}
	core.mu.Lock()
	intents := append([]bool(nil), core.intents...)
	core.mu.Unlock()
	if len(intents) == 0 {
		t.Fatal("committed apply did not publish runtime intent from confirmed settings")
	}
	_ = engine.ApplicationApplied
}
