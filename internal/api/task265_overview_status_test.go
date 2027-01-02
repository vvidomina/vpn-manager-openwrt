package api

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
	"github.com/vvidomina/vpn-manager-openwrt/internal/txn"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

type task265Runtime struct {
	fakeSelectionRuntime
	process    xray.Status
	processErr error
}

func (r task265Runtime) Process(context.Context) (xray.Status, error) {
	return r.process, r.processErr
}

type task265Transactions struct {
	task262Transactions
	latest txn.Operation
}

func (t task265Transactions) Latest(context.Context) (txn.Operation, error) {
	return t.latest, nil
}

func task265RunningRuntime() task265Runtime {
	return task265Runtime{process: xray.Status{Running: true, PID: 4242}}
}

func task265Policy(syncState policy.PolicySyncState, present bool, mode policy.Mode, synchronized bool) policy.Status {
	return policy.Status{
		Present:      present,
		Mode:         mode,
		Synchronized: synchronized,
		SyncState:    syncState,
	}
}

// Task 265: Overview must report the backend state that is actually observed.
// A running Xray process with an applied local policy is not ACTIVE because
// real tunnel traffic (S6) is never probed; the obsolete Phase 1
// "not_implemented" STARTING reason must not be published.
func TestTask265OverviewStatusReportsDerivedRuntimeState(t *testing.T) {
	now := fixedTime()
	enabledSnap := state.Derive(true, now)
	disabledSnap := state.Derive(false, now)
	synced := task265Policy(policy.SyncSynchronized, true, policy.ModeCapture, true)
	provSynced := &fakePolicyStatusProvider{st: synced}
	provMissing := &fakePolicyStatusProvider{st: task265Policy(policy.SyncInactive, false, "", false)}
	provUnknown := &fakePolicyStatusProvider{st: task265Policy(policy.SyncUnknown, false, "", false)}
	provEmergency := &fakePolicyStatusProvider{st: policy.Status{
		Present: true, Mode: policy.ModeCapture, Emergency: true, SyncState: policy.SyncMismatch,
	}}
	provError := &fakePolicyStatusProvider{err: errors.New("policy probe failed")}

	cases := []struct {
		name          string
		snap          state.Snapshot
		runtime       Runtime
		policy        PolicyStatusProvider
		transactions  txn.Transactions
		wantState     state.State
		wantReasonSub string
	}{
		{
			name:          "running Xray with synchronized local policy is traffic-unverified",
			snap:          enabledSnap,
			runtime:       task265RunningRuntime(),
			policy:        provSynced,
			wantState:     state.StateDegraded,
			wantReasonSub: "DEGRADED/TRAFFIC_UNVERIFIED",
		},
		{
			name:          "running Xray without applied policy is policy-not-applied",
			snap:          enabledSnap,
			runtime:       task265RunningRuntime(),
			policy:        provMissing,
			wantState:     state.StateDegraded,
			wantReasonSub: "DEGRADED/POLICY_NOT_APPLIED",
		},
		{
			name:          "unknown policy synchronization is not success",
			snap:          enabledSnap,
			runtime:       task265RunningRuntime(),
			policy:        provUnknown,
			wantState:     state.StateDegraded,
			wantReasonSub: "DEGRADED/POLICY_NOT_APPLIED",
		},
		{
			name:          "emergency policy state is reported",
			snap:          enabledSnap,
			runtime:       task265RunningRuntime(),
			policy:        provEmergency,
			wantState:     state.StateDegraded,
			wantReasonSub: "DEGRADED/POLICY_EMERGENCY",
		},
		{
			name:          "policy probe error is unknown, not applied",
			snap:          enabledSnap,
			runtime:       task265RunningRuntime(),
			policy:        provError,
			wantState:     state.StateUnknown,
			wantReasonSub: "UNKNOWN",
		},
		{
			name:          "missing policy provider is unknown",
			snap:          enabledSnap,
			runtime:       task265RunningRuntime(),
			wantState:     state.StateUnknown,
			wantReasonSub: "UNKNOWN",
		},
		{
			name:          "stopped process with enabled intent is startup, not not_implemented",
			snap:          enabledSnap,
			runtime:       task265Runtime{},
			policy:        provSynced,
			wantState:     state.StateStarting,
			wantReasonSub: "not running yet",
		},
		{
			name:          "process probe error is unknown",
			snap:          enabledSnap,
			runtime:       task265Runtime{processErr: errors.New("process probe failed")},
			policy:        provSynced,
			wantState:     state.StateUnknown,
			wantReasonSub: "UNKNOWN",
		},
		{
			name:          "runtime provider absent is unknown while intent enabled",
			snap:          enabledSnap,
			policy:        provSynced,
			wantState:     state.StateUnknown,
			wantReasonSub: "UNKNOWN",
		},
		{
			name:          "disabled intent with process still present is stopping",
			snap:          disabledSnap,
			runtime:       task265RunningRuntime(),
			policy:        provSynced,
			wantState:     state.StateStopping,
			wantReasonSub: "STOPPING",
		},
		{
			name:          "disabled intent with stopped process is disabled",
			snap:          disabledSnap,
			runtime:       task265Runtime{},
			policy:        provMissing,
			wantState:     state.StateDisabledByUser,
			wantReasonSub: "intent=disabled",
		},
		{
			name:          "active transaction phase reports APPLYING",
			snap:          enabledSnap,
			runtime:       task265RunningRuntime(),
			policy:        provSynced,
			transactions:  task265Transactions{latest: txn.Operation{ID: "op-1", State: txn.StateApplying}},
			wantState:     state.StateApplying,
			wantReasonSub: "APPLYING",
		},
		{
			name:          "terminal committed transaction does not hide unverified traffic",
			snap:          enabledSnap,
			runtime:       task265RunningRuntime(),
			policy:        provSynced,
			transactions:  task265Transactions{latest: txn.Operation{ID: "op-1", State: txn.StateCommitted}},
			wantState:     state.StateDegraded,
			wantReasonSub: "DEGRADED/TRAFFIC_UNVERIFIED",
		},
		{
			name:          "invalid configuration reason is preserved",
			snap:          state.NewSnapshot(state.ConfigInvalid, "bad schema", true, now),
			runtime:       task265RunningRuntime(),
			policy:        provSynced,
			wantState:     state.StateDegraded,
			wantReasonSub: "CONFIG_STALE",
		},
		{
			name:          "unresolved recovery failure reason is preserved",
			snap:          state.Degraded(state.ConfigSaved, "", "transaction recovery remains unresolved", true, now),
			runtime:       task265RunningRuntime(),
			policy:        provSynced,
			wantState:     state.StateDegraded,
			wantReasonSub: "transaction recovery remains unresolved",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := New(&fakeCore{snap: tc.snap, ready: true})
			if tc.runtime != nil {
				svc.SetRuntime(tc.runtime)
			}
			if tc.policy != nil {
				svc.SetPolicy(tc.policy)
			}
			if tc.transactions != nil {
				svc.SetTransactions(tc.transactions)
			}
			res, err := svc.Invoke(context.Background(), "vpnmanager", "status", nil)
			if err != nil {
				t.Fatalf("vpnmanager.status: %v", err)
			}
			gotState, _ := res["state"].(string)
			gotReason, _ := res["reason"].(string)
			if gotState == string(state.StateActive) {
				t.Fatalf("status must not report ACTIVE without S6 traffic proof: %+v", res)
			}
			if gotState != string(tc.wantState) {
				t.Fatalf("state = %q, want %q (reason %q)", gotState, tc.wantState, gotReason)
			}
			if tc.wantReasonSub != "" && !strings.Contains(gotReason, tc.wantReasonSub) {
				t.Fatalf("reason = %q, want substring %q", gotReason, tc.wantReasonSub)
			}
			if strings.Contains(gotReason, "not_implemented") {
				t.Fatalf("stale Phase 1 reason still published: %q", gotReason)
			}
		})
	}
}
