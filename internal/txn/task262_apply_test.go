package txn

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// Task 262 revised D-56: candidate validation precedes any disruption of the
// currently working Xray process and effective policy.
func TestTask262ValidationFailureLeavesRunningEngineAndPolicyIntact(t *testing.T) {
	h := newHarness(t)
	h.applyInitial("op-init")
	prevSnap := h.markerSnapshot()
	prevXray, _ := h.store.Read(xrayConfigFile)
	prevPID := h.xray.pid
	prevStarts, prevStops := h.xray.starts, h.xray.stops
	prevApplies := h.policy.applyCalls
	prevGen := h.policy.applied.Generation
	h.engine.prepareErr = vmerrors.New(vmerrors.CodeValidation, "engine.prepare", "candidate rejected")
	h.editCandidate([]config.PortRange{{From: 6000, To: 6001}})

	op, err := h.mgr.Begin(context.Background(), h.request("op-invalid", "tok-invalid"))
	if !vmerrors.Is(err, vmerrors.CodeValidation) || op.State != StateRolledBack {
		t.Fatalf("validation failure op=%+v err=%v", op, err)
	}
	if h.xray.starts != prevStarts || h.xray.stops != prevStops || h.xray.pid != prevPID {
		t.Fatalf("validation failure touched the running engine: starts=%d stops=%d pid=%d", h.xray.starts, h.xray.stops, h.xray.pid)
	}
	if !h.xray.running || h.xray.configHash != sha256HexBytes(prevXray) {
		t.Fatal("validation failure changed the running configuration")
	}
	if h.policy.applyCalls != prevApplies || h.policy.applied == nil || h.policy.applied.Generation != prevGen {
		t.Fatal("validation failure changed the effective policy")
	}
	if got := h.markerSnapshot(); got.SnapshotID != prevSnap.SnapshotID {
		t.Fatal("validation failure changed the confirmed snapshot")
	}
}

// Task 262 revised D-56: routing-policy/profile Apply performs one controlled
// full Xray restart and the new process receives the complete candidate
// configuration; success is published only after readiness and commit.
func TestTask262ApplyPerformsFullRestartWithCompleteCandidateConfig(t *testing.T) {
	h := newHarness(t)
	h.applyInitial("op-init")
	prevXray, _ := h.store.Read(xrayConfigFile)
	prevPID := h.xray.pid
	prevStarts, prevStops := h.xray.starts, h.xray.stops
	h.editCandidate([]config.PortRange{{From: 7000, To: 7001}})

	op, err := h.mgr.Begin(context.Background(), h.request("op-restart", "tok-restart"))
	if err != nil || op.State != StateCommitted || op.P6 == nil || op.P6.Status != "READY_LOCAL" {
		t.Fatalf("Apply op=%+v err=%v", op, err)
	}
	if h.xray.stops != prevStops+1 || h.xray.starts != prevStarts+1 {
		t.Fatalf("expected one stop and one start: stops=%d->%d starts=%d->%d",
			prevStops, h.xray.stops, prevStarts, h.xray.starts)
	}
	if h.xray.pid == prevPID {
		t.Fatalf("Xray PID did not change across Apply: %d", h.xray.pid)
	}
	persisted, _ := h.store.Read(xrayConfigFile)
	if len(h.xray.startedCfgs) == 0 {
		t.Fatal("no configuration was passed to the restarted Xray")
	}
	started := h.xray.startedCfgs[len(h.xray.startedCfgs)-1]
	if string(started) != string(persisted) {
		t.Fatal("restarted Xray did not receive the complete committed candidate configuration")
	}
	if string(started) == string(prevXray) {
		t.Fatal("restarted Xray received the previous configuration")
	}
	if op.Commit == nil || op.Commit.SnapshotID == "" {
		t.Fatalf("commit result missing: %+v", op.Commit)
	}
}

// Task 262: recovery failure is reported distinctly from the original Apply
// failure and remains fail-closed for PROXY traffic (no implicit DIRECT).
func TestTask262EngineRecoveryFailureDistinctAndFailClosed(t *testing.T) {
	h := newHarness(t)
	h.applyInitial("op-init")
	prevSnap := h.markerSnapshot()
	prevXray, _ := h.store.Read(xrayConfigFile)
	prevGen := h.policy.applied.Generation
	h.xray.startErr = errors.New("xray candidate start failed")
	h.editCandidate([]config.PortRange{{From: 7100, To: 7101}})

	op, err := h.mgr.Begin(context.Background(), h.request("op-recovery-fail", "tok-recovery-fail"))
	if !vmerrors.Is(err, vmerrors.CodePolicyEmergency) {
		t.Fatalf("recovery failure error = %v, want VM_ERR_POLICY_EMERGENCY", err)
	}
	if op.State != StateRollbackFailed || op.Rollback == nil || !op.Rollback.Degraded {
		t.Fatalf("op = %+v rollback=%+v", op, op.Rollback)
	}
	if !strings.Contains(op.Error, "xray candidate start failed") || !strings.Contains(op.Error, "engine rollback") {
		t.Fatalf("combined error must keep original and recovery failures distinct: %s", op.Error)
	}
	if h.policy.applied == nil || h.policy.applied.Generation != prevGen {
		t.Fatalf("previous policy generation was not preserved: %+v", h.policy.applied)
	}
	if h.policy.applied.Plan.Desired.Mode != policy.ModeCapture {
		t.Fatalf("recovery failure silently switched policy mode to %q", h.policy.applied.Plan.Desired.Mode)
	}
	if got := h.markerSnapshot(); got.SnapshotID != prevSnap.SnapshotID {
		t.Fatal("failed Apply changed the confirmed snapshot")
	}
	if string(mustRead(t, h.store, xrayConfigFile)) != string(prevXray) {
		t.Fatal("failed Apply changed the persisted xray configuration")
	}
	if len(h.degraded) == 0 {
		t.Fatal("rollback failure did not publish a degraded diagnostic")
	}
}
