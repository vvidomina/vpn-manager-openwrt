package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/api"
	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/devices"
	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// xrayTProxyListener adapts the Xray Manager readiness snapshot to the Policy
// Manager boundary. It carries evidence only; Policy Manager performs its own
// freshness and completeness validation before Apply.
type xrayTProxyListener struct {
	mgr *xray.ProcessManager
}

func (l xrayTProxyListener) TProxyReadiness(ctx context.Context, port int) (policy.ListenerReadiness, error) {
	if l.mgr == nil {
		return policy.ListenerReadiness{
			State:  policy.ReadinessUnknown,
			Reason: "xray_manager_unavailable",
			Port:   port,
		}, nil
	}
	snap, err := l.mgr.TProxyReadiness(ctx, port)
	if err != nil {
		return policy.ListenerReadiness{}, err
	}
	return policy.ListenerReadiness{
		State:            snap.State,
		Reason:           snap.Reason,
		PID:              snap.PID,
		StartTime:        snap.StartTime,
		ConfigGeneration: snap.ConfigGeneration,
		ConfigHash:       snap.ConfigHash,
		Address:          snap.Address,
		Port:             snap.Port,
		TCP: policy.SocketReadiness{
			Verified:      snap.TCP.Verified,
			Address:       snap.TCP.Address,
			Port:          snap.TCP.Port,
			IPTransparent: snap.TCP.IPTransparent,
			Error:         snap.TCP.Error,
		},
		UDP: policy.SocketReadiness{
			Verified:      snap.UDP.Verified,
			Address:       snap.UDP.Address,
			Port:          snap.UDP.Port,
			IPTransparent: snap.UDP.IPTransparent,
			Error:         snap.UDP.Error,
		},
		Evidence:   snap.Evidence,
		SnapshotID: snap.SnapshotID,
		ObservedAt: snap.ObservedAt,
	}, nil
}

// policyLifecycle is the narrow coordinator boundary used by the API runtime
// wrapper. The production implementation is *policy.Coordinator.
type policyLifecycle interface {
	Apply(context.Context) (policy.Applied, error)
	Reapply(context.Context) (policy.Applied, error)
	Disable(context.Context) error
	Remove(context.Context) error
}

// engineDownPolicy is the Coordinator boundary used by the unexpected-exit
// callback. It is separate from the enable/disable API surface so lifecycle
// tests can verify the exact transition without a second policy controller.
type engineDownPolicy interface {
	HandleUnexpectedExit(context.Context, int) (policy.EngineDownOutcome, error)
}

// handleUnexpectedXrayExit publishes the verified outcome of the serialized
// Policy Manager engine-down transition. DIRECT is reported only after the
// Coordinator verifies its explicit generation; every error leaves protective
// policy in place and is published as a policy error or emergency.
func handleUnexpectedXrayExit(ctx context.Context, coord engineDownPolicy, info xray.ExitInfo, degrade func(string) error, log logging.Logger) {
	if coord == nil {
		reason := fmt.Sprintf("%s: xray exited unexpectedly (pid %d, exit code %d); Policy Manager unavailable",
			xray.EngineDownReason, info.PID, info.Code)
		if err := degrade(reason); err != nil && log != nil {
			log.Error("engine-down state not published", "error", err)
		}
		return
	}
	outcome, err := coord.HandleUnexpectedExit(ctx, info.PID)
	if err != nil {
		prefix := "DEGRADED/ENGINE_DOWN: POLICY_ERROR"
		if vmerrors.Is(err, vmerrors.CodePolicyEmergency) {
			prefix = "DEGRADED/POLICY_EMERGENCY"
		}
		reason := fmt.Sprintf("%s: xray exited unexpectedly (pid %d, exit code %d); DIRECT fallback not applied: %v",
			prefix, info.PID, info.Code, err)
		if derr := degrade(reason); derr != nil && log != nil {
			log.Error("engine-down policy-error state not published", "error", derr)
		}
		if log != nil {
			log.Error("engine-down policy transition failed; protective policy preserved",
				"pid", info.PID, "exit_code", info.Code, "error", err)
		}
		return
	}
	if outcome.Verified && outcome.Mode == policy.ModeDirect && !outcome.FailClosed {
		reason := fmt.Sprintf("%s: xray exited unexpectedly (pid %d, exit code %d); DIRECT_FALLBACK_ACTIVE verified policy generation %d reason %s",
			xray.EngineDownReason, info.PID, info.Code, outcome.Generation, outcome.Reason)
		if derr := degrade(reason); derr != nil && log != nil {
			log.Error("direct-fallback state not published", "error", derr)
		}
		if log != nil {
			log.Info("engine-down DIRECT fallback applied and verified by Policy Manager",
				"pid", info.PID, "exit_code", info.Code, "policy_generation", outcome.Generation, "reason", outcome.Reason)
		}
		return
	}
	if outcome.Verified && outcome.FailClosed {
		reason := fmt.Sprintf("%s: xray exited unexpectedly (pid %d, exit code %d); FAIL_CLOSED verified protective policy generation %d",
			xray.EngineDownReason, info.PID, info.Code, outcome.Generation)
		if derr := degrade(reason); derr != nil && log != nil {
			log.Error("fail-closed state not published", "error", derr)
		}
		if log != nil {
			log.Error("engine-down fail-closed behavior verified; no DIRECT fallback",
				"pid", info.PID, "exit_code", info.Code, "policy_generation", outcome.Generation)
		}
		return
	}
	reason := fmt.Sprintf("%s: xray exited unexpectedly (pid %d, exit code %d); no active policy generation",
		xray.EngineDownReason, info.PID, info.Code)
	if derr := degrade(reason); derr != nil && log != nil {
		log.Error("engine-down state not published", "error", derr)
	}
	if log != nil {
		log.Error("engine-down with no active policy generation", "pid", info.PID, "exit_code", info.Code)
	}
}

// policyRuntime coordinates planned Xray enable/disable with Policy Manager:
// interception is applied only after Xray starts and a fresh listener snapshot
// is positive; interception is removed before the listener is stopped.
type policyRuntime struct {
	api.Runtime
	coord    policyLifecycle
	mutation policyMutationGuard
}

// Enable starts Xray, then applies interception. If policy activation fails
// after Xray started, the newly started Xray is stopped and the failure is
// reported; success is never reported without an applied generation. The
// coordinator-owned mutation boundary serializes the complete operation with
// any active transaction before intent or runtime state changes.
func (r *policyRuntime) Enable(ctx context.Context, serverID, profileID string) (xray.Status, error) {
	unlock, lockErr := lockPolicyMutation(r.mutation)
	if lockErr != nil {
		return xray.Status{}, lockErr
	}
	defer unlock()
	st, err := r.Runtime.Enable(ctx, serverID, profileID)
	if err != nil {
		return st, err
	}
	if r.coord == nil {
		disableErr := r.Runtime.Disable(ctx)
		if disableErr != nil {
			return xray.Status{}, vmerrors.New(vmerrors.CodePolicyEmergency, "vpnmanager.enable",
				fmt.Sprintf("policy coordinator is not configured; stopping xray also failed: %v", disableErr))
		}
		return xray.Status{}, vmerrors.New(vmerrors.CodeInvalidState, "vpnmanager.enable",
			"policy coordinator is not configured; xray was stopped")
	}
	if _, err := r.coord.Apply(ctx); err != nil {
		if disableErr := r.Runtime.Disable(ctx); disableErr != nil {
			return xray.Status{}, vmerrors.Wrap(vmerrors.CodePolicyEmergency, "vpnmanager.enable",
				fmt.Errorf("policy activation failed: %v; stopping xray also failed: %w", err, disableErr))
		}
		return xray.Status{}, err
	}
	return st, nil
}

// Disable removes interception before stopping the Xray listener. A removal
// failure keeps the engine running rather than leaving interception without a
// listener or silently falling back to DIRECT.
func (r *policyRuntime) Disable(ctx context.Context) error {
	unlock, lockErr := lockPolicyMutation(r.mutation)
	if lockErr != nil {
		return lockErr
	}
	defer unlock()
	if r.coord == nil {
		return r.Runtime.Disable(ctx)
	}
	if err := r.coord.Disable(ctx); err != nil {
		return err
	}
	return r.Runtime.Disable(ctx)
}

// GetConfig and the candidate methods keep the engine's configuration surface
// visible through the policy wrapper. Embedding api.Runtime hides methods
// outside that interface, so config.get/set would otherwise report the engine
// unavailable even when the engine is running.
//
// Candidate writes and discard (S-3) delegate directly to the engine and
// never touch Policy Manager state. SaveConfig remains the confirmed-write
// seam with C-01 UDP reconciliation; config.set does not call it.
type confirmedConfigRuntime interface {
	GetConfig(ctx context.Context) (engine.ConfigView, error)
	SaveConfig(ctx context.Context, cfg config.Config, expectedRevision int64) (engine.ConfigView, error)
}

func (r *policyRuntime) GetConfig(ctx context.Context) (engine.ConfigView, error) {
	cr, ok := r.Runtime.(api.ConfigRuntime)
	if !ok {
		return engine.ConfigView{}, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.config.get",
			"engine is not available")
	}
	return cr.GetConfig(ctx)
}

func (r *policyRuntime) SaveCandidateConfig(ctx context.Context, cfg config.Config, expectedRevision int64) (engine.ConfigView, error) {
	cr, ok := r.Runtime.(api.ConfigRuntime)
	if !ok {
		return engine.ConfigView{}, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.config.set",
			"engine is not available")
	}
	return cr.SaveCandidateConfig(ctx, cfg, expectedRevision)
}

func (r *policyRuntime) DiscardCandidateConfig(ctx context.Context, expectedRevision int64) (engine.ConfigView, error) {
	cr, ok := r.Runtime.(api.ConfigRuntime)
	if !ok {
		return engine.ConfigView{}, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.config.discard",
			"engine is not available")
	}
	return cr.DiscardCandidateConfig(ctx, expectedRevision)
}

func (r *policyRuntime) SaveConfig(ctx context.Context, cfg config.Config, expectedRevision int64) (engine.ConfigView, error) {
	cr, ok := r.Runtime.(confirmedConfigRuntime)
	if !ok {
		return engine.ConfigView{}, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.config.set",
			"engine is not available")
	}
	unlock, lockErr := lockPolicyMutation(r.mutation)
	if lockErr != nil {
		return engine.ConfigView{}, lockErr
	}
	defer unlock()
	prev, err := cr.GetConfig(ctx)
	if err != nil {
		return engine.ConfigView{}, err
	}
	saved, saveErr := cr.SaveConfig(ctx, cfg, expectedRevision)
	if !coordinatorApplied(r.coord) {
		if saveErr != nil {
			return engine.ConfigView{}, saveErr
		}
		return saved, nil
	}
	actual, readErr := cr.GetConfig(ctx)
	if readErr != nil {
		combined := readbackError(saveErr, readErr, "vpnmanager.config.set", "settings readback failed after save")
		recordReconcileFailure(r.coord, combined)
		return engine.ConfigView{}, combined
	}
	changed := !sameUDPPorts(prev.Settings.UDP.Allowlist, actual.Settings.UDP.Allowlist)
	if saveErr != nil {
		if !changed {
			if policyNeedsReconcile(ctx, r.coord) {
				if rerr := reconcileAndVerify(ctx, r.coord); rerr != nil {
					combined := joinErrors(saveErr, rerr)
					recordReconcileFailure(r.coord, combined)
					return engine.ConfigView{}, combined
				}
			}
			return engine.ConfigView{}, saveErr
		}
		rerr := reconcileAndVerify(ctx, r.coord)
		if rerr == nil {
			return engine.ConfigView{}, saveErr
		}
		rbErr := r.rollbackUDP(ctx, cr, prev.Settings.UDP.Allowlist, actual)
		if rbErr == nil {
			if verr := ensureRestoredPolicy(ctx, r.coord); verr != nil {
				combined := joinErrors(joinErrors(saveErr, rerr), verr)
				recordReconcileFailure(r.coord, combined)
				return engine.ConfigView{}, combined
			}
			clearReconcileFailure(r.coord)
			return engine.ConfigView{}, saveErr
		}
		// Preserve the persistence error and the policy/rollback errors; the
		// original error remains first for vmerrors.CodeOf compatibility.
		combined := joinErrors(joinErrors(saveErr, rerr), rbErr)
		recordReconcileFailure(r.coord, combined)
		return engine.ConfigView{}, combined
	}
	if changed || policyNeedsReconcile(ctx, r.coord) {
		if rerr := reconcileAndVerify(ctx, r.coord); rerr != nil {
			if !changed {
				recordReconcileFailure(r.coord, rerr)
				return engine.ConfigView{}, rerr
			}
			rbErr := r.rollbackUDP(ctx, cr, prev.Settings.UDP.Allowlist, actual)
			if rbErr == nil {
				if verr := ensureRestoredPolicy(ctx, r.coord); verr != nil {
					combined := joinErrors(rerr, verr)
					recordReconcileFailure(r.coord, combined)
					return engine.ConfigView{}, combined
				}
				clearReconcileFailure(r.coord)
				return engine.ConfigView{}, rerr
			}
			combined := joinErrors(rerr, rbErr)
			recordReconcileFailure(r.coord, combined)
			return engine.ConfigView{}, combined
		}
	}
	return actual, nil
}

// rollbackUDP conditionally restores only the policy-dependent UDP allowlist.
// It refuses to overwrite a newer UDP mutation, uses the settings revision for
// compare-before-restore, and verifies the visible persisted result.
func (r *policyRuntime) rollbackUDP(ctx context.Context, cr confirmedConfigRuntime, prevUDP []config.PortRange, failed engine.ConfigView) error {
	const op = "vpnmanager.config.set"
	current, err := cr.GetConfig(ctx)
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeStorage, op, fmt.Errorf("settings rollback readback failed: %w", err))
	}
	if !sameUDPPorts(current.Settings.UDP.Allowlist, failed.Settings.UDP.Allowlist) {
		return vmerrors.New(vmerrors.CodeConflict, op,
			"newer settings mutation superseded the failed policy state; stale rollback refused")
	}
	target := current.Settings
	target.UDP.Allowlist = append([]config.PortRange(nil), prevUDP...)
	if target.UDP.Allowlist == nil {
		target.UDP.Allowlist = []config.PortRange{}
	}
	_, rollbackErr := cr.SaveConfig(ctx, target, current.Revision)
	final, readErr := cr.GetConfig(ctx)
	if readErr != nil {
		combined := joinErrors(rollbackErr, vmerrors.Wrap(vmerrors.CodeStorage, op,
			fmt.Errorf("settings rollback verification failed: %w", readErr)))
		return combined
	}
	if !sameUDPPorts(final.Settings.UDP.Allowlist, prevUDP) {
		msg := "settings rollback did not restore the previous UDP allowlist"
		if rollbackErr != nil {
			return joinErrors(rollbackErr, vmerrors.New(vmerrors.CodeStorage, op, msg))
		}
		return vmerrors.New(vmerrors.CodeStorage, op, msg)
	}
	if rollbackErr != nil {
		// The previous value is visible but durability/audit could not be
		// confirmed; report the persistence error rather than success.
		return rollbackErr
	}
	return nil
}

func sameUDPPorts(a, b []config.PortRange) bool {
	pa := policy.ProjectionFor(nil, policyUDP(a))
	pb := policy.ProjectionFor(nil, policyUDP(b))
	return pa.Equal(pb)
}

func policyUDP(in []config.PortRange) []policy.PortRange {
	out := make([]policy.PortRange, 0, len(in))
	for _, r := range in {
		out = append(out, policy.PortRange{From: r.From, To: r.To})
	}
	return out
}

// policyDeviceFeatures wraps the Device Manager API surface so policy-dependent
// device mutations (mode change and deletion) reconcile an active policy from
// the authoritative persisted state (D-56 / C-01). If reconciliation fails for
// set_mode, a compare-before-restore rollback restores the previous mode only
// while that mode is still current. Deleted records are never restored.
type policyDeviceFeatures struct {
	api.DeviceFeatures
	resolver interface {
		Resolve(context.Context) ([]devices.Assignment, error)
	}
	setter interface {
		SetMode(context.Context, string, string, devices.Meta) (devices.Item, error)
	}
	coord    policyReapplier
	mutation policyMutationGuard
}

type policyReapplier interface {
	Reapply(context.Context) (policy.Applied, error)
}

func (p *policyDeviceFeatures) SetMode(ctx context.Context, rawMAC, mode string, meta devices.Meta) (devices.Item, error) {
	const op = "vpnmanager.devices.set_mode"
	if p.DeviceFeatures == nil {
		return devices.Item{}, vmerrors.New(vmerrors.CodeUnsupported, op, "device storage is not available")
	}
	mac, err := devices.ValidateMAC(op, rawMAC)
	if err != nil {
		return devices.Item{}, err
	}
	unlock, lockErr := lockPolicyMutation(p.mutation)
	if lockErr != nil {
		return devices.Item{}, lockErr
	}
	defer unlock()
	if !coordinatorApplied(p.coord) {
		return p.DeviceFeatures.SetMode(ctx, rawMAC, mode, meta)
	}
	if p.resolver == nil {
		return devices.Item{}, vmerrors.New(vmerrors.CodeCapability, op,
			"device desired state resolver is not configured; policy reconciliation refused")
	}
	prevAssignments, err := p.resolver.Resolve(ctx)
	if err != nil {
		return devices.Item{}, vmerrors.Wrap(vmerrors.CodeCapability, op,
			fmt.Errorf("device desired state unavailable; policy reconciliation refused: %w", err))
	}
	oldMode := string(devices.ModeFollow)
	if m, ok := assignmentMode(prevAssignments, mac); ok {
		oldMode = string(m)
	}
	item, saveErr := p.DeviceFeatures.SetMode(ctx, rawMAC, mode, meta)
	actualAssignments, readErr := p.resolver.Resolve(ctx)
	if readErr != nil {
		combined := readbackError(saveErr, readErr, op, "device readback failed after set_mode")
		recordReconcileFailure(p.coord, combined)
		return item, combined
	}
	changed := !alwaysDirectProjection(prevAssignments).Equal(alwaysDirectProjection(actualAssignments))
	if saveErr != nil {
		if !changed {
			if policyNeedsReconcile(ctx, p.coord) {
				if rerr := reconcileAndVerify(ctx, p.coord); rerr != nil {
					combined := joinErrors(saveErr, rerr)
					recordReconcileFailure(p.coord, combined)
					return item, combined
				}
			}
			return item, saveErr
		}
		rerr := reconcileAndVerify(ctx, p.coord)
		if rerr == nil {
			return item, saveErr
		}
		rbErr := p.rollbackMode(ctx, mac, oldMode, actualAssignments, meta)
		if rbErr == nil {
			if verr := ensureRestoredPolicy(ctx, p.coord); verr != nil {
				combined := joinErrors(joinErrors(saveErr, rerr), verr)
				recordReconcileFailure(p.coord, combined)
				return devices.Item{}, combined
			}
			clearReconcileFailure(p.coord)
			return devices.Item{}, saveErr
		}
		combined := joinErrors(joinErrors(saveErr, rerr), rbErr)
		recordReconcileFailure(p.coord, combined)
		return devices.Item{}, combined
	}
	if changed || policyNeedsReconcile(ctx, p.coord) {
		if rerr := reconcileAndVerify(ctx, p.coord); rerr != nil {
			if !changed {
				recordReconcileFailure(p.coord, rerr)
				return devices.Item{}, rerr
			}
			rbErr := p.rollbackMode(ctx, mac, oldMode, actualAssignments, meta)
			if rbErr == nil {
				if verr := ensureRestoredPolicy(ctx, p.coord); verr != nil {
					combined := joinErrors(rerr, verr)
					recordReconcileFailure(p.coord, combined)
					return devices.Item{}, combined
				}
				clearReconcileFailure(p.coord)
				return devices.Item{}, rerr
			}
			combined := joinErrors(rerr, rbErr)
			recordReconcileFailure(p.coord, combined)
			return devices.Item{}, combined
		}
	}
	return item, nil
}

// rollbackMode restores oldMode only when the persisted record still holds the
// mode that failed reconciliation. A newer mutation makes the rollback refuse
// and leaves the newer state untouched.
func (p *policyDeviceFeatures) rollbackMode(ctx context.Context, mac, oldMode string, failedAssignments []devices.Assignment, meta devices.Meta) error {
	const op = "vpnmanager.devices.set_mode"
	failedMode, ok := assignmentMode(failedAssignments, mac)
	if !ok {
		return vmerrors.New(vmerrors.CodeConflict, op,
			"device record changed by a newer mutation; stale rollback refused")
	}
	current, err := p.resolver.Resolve(ctx)
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeStorage, op, fmt.Errorf("device rollback readback failed: %w", err))
	}
	currentMode, ok := assignmentMode(current, mac)
	if !ok || currentMode != failedMode {
		return vmerrors.New(vmerrors.CodeConflict, op,
			"newer device mutation superseded the failed policy state; stale rollback refused")
	}
	if p.setter == nil {
		return vmerrors.New(vmerrors.CodeInvalidState, op, "device mode setter is not configured")
	}
	matched, rollbackErr := p.restoreModeIfCurrent(ctx, mac, string(failedMode), oldMode, meta)
	if !matched {
		return vmerrors.New(vmerrors.CodeConflict, op,
			"newer device mutation superseded the failed policy state; stale rollback refused")
	}
	final, readErr := p.resolver.Resolve(ctx)
	if readErr != nil {
		return joinErrors(rollbackErr, vmerrors.Wrap(vmerrors.CodeStorage, op,
			fmt.Errorf("device rollback verification failed: %w", readErr)))
	}
	finalMode, ok := assignmentMode(final, mac)
	if !ok || string(finalMode) != oldMode {
		msg := "device rollback did not restore the previous device mode"
		if rollbackErr != nil {
			return joinErrors(rollbackErr, vmerrors.New(vmerrors.CodeStorage, op, msg))
		}
		return vmerrors.New(vmerrors.CodeStorage, op, msg)
	}
	if rollbackErr != nil {
		return rollbackErr
	}
	return nil
}

func (p *policyDeviceFeatures) restoreModeIfCurrent(ctx context.Context, mac, expected, oldMode string, meta devices.Meta) (bool, error) {
	if cs, ok := p.setter.(interface {
		SetModeIfCurrent(context.Context, string, string, string, devices.Meta) (devices.Item, bool, error)
	}); ok {
		_, matched, err := cs.SetModeIfCurrent(ctx, mac, expected, oldMode, meta)
		return matched, err
	}
	current, err := p.resolver.Resolve(ctx)
	if err != nil {
		return false, err
	}
	mode, ok := assignmentMode(current, mac)
	if !ok || string(mode) != expected {
		return false, nil
	}
	_, err = p.setter.SetMode(ctx, mac, oldMode, meta)
	return true, err
}

// Delete wraps the admin deletion path so deleting an offline Always DIRECT
// device reconciles the actual remaining device set. Deleted records are never
// restored; a failed reconciliation is exposed as recovery-required.
func (p *policyDeviceFeatures) Delete(ctx context.Context, rawMAC string, meta devices.Meta) error {
	const op = "vpnmanager.devices.delete"
	if p.DeviceFeatures == nil {
		return vmerrors.New(vmerrors.CodeUnsupported, op, "device storage is not available")
	}
	unlock, lockErr := lockPolicyMutation(p.mutation)
	if lockErr != nil {
		return lockErr
	}
	defer unlock()
	if !coordinatorApplied(p.coord) {
		return p.DeviceFeatures.Delete(ctx, rawMAC, meta)
	}
	if p.resolver == nil {
		return vmerrors.New(vmerrors.CodeCapability, op,
			"device desired state resolver is not configured; policy reconciliation refused")
	}
	prevAssignments, err := p.resolver.Resolve(ctx)
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeCapability, op,
			fmt.Errorf("device desired state unavailable; policy reconciliation refused: %w", err))
	}
	deleteErr := p.DeviceFeatures.Delete(ctx, rawMAC, meta)
	actualAssignments, readErr := p.resolver.Resolve(ctx)
	if readErr != nil {
		combined := readbackError(deleteErr, readErr, op, "device readback failed after delete")
		recordReconcileFailure(p.coord, combined)
		return combined
	}
	changed := !alwaysDirectProjection(prevAssignments).Equal(alwaysDirectProjection(actualAssignments))
	if deleteErr != nil {
		if !changed {
			if policyNeedsReconcile(ctx, p.coord) {
				if rerr := reconcileAndVerify(ctx, p.coord); rerr != nil {
					combined := joinErrors(deleteErr, rerr)
					recordReconcileFailure(p.coord, combined)
					return combined
				}
			}
			return deleteErr
		}
		rerr := reconcileAndVerify(ctx, p.coord)
		if rerr == nil {
			return deleteErr
		}
		combined := joinErrors(deleteErr, rerr)
		recordReconcileFailure(p.coord, combined)
		return combined
	}
	if changed || policyNeedsReconcile(ctx, p.coord) {
		if rerr := reconcileAndVerify(ctx, p.coord); rerr != nil {
			recordReconcileFailure(p.coord, rerr)
			return rerr
		}
	}
	return nil
}

// ---- shared policy mutation helpers --------------------------------------

type policyStatusReporter interface {
	Status(context.Context) (policy.Status, error)
}

type reconcileDiagnostics interface {
	RecordReconcileError(error)
	ClearReconcileError()
}

// policyMutationGuard is the coordinator-owned policy mutation boundary. All
// policy-affecting API operations (device mode/delete, UDP allowlist save,
// Enable/Disable) acquire it before persisting desired state, so a transaction
// lease and a non-transaction mutation cannot interleave.
type policyMutationGuard interface {
	BeginMutation() (func(), error)
}

func lockPolicyMutation(guard policyMutationGuard) (func(), error) {
	if guard == nil {
		return func() {}, nil
	}
	return guard.BeginMutation()
}

func coordinatorApplied(coord any) bool {
	if coord == nil {
		return false
	}
	if reporter, ok := coord.(interface{ Applied() bool }); ok {
		return reporter.Applied()
	}
	return true
}

func recordReconcileFailure(coord any, err error) {
	if d, ok := coord.(reconcileDiagnostics); ok {
		d.RecordReconcileError(err)
	}
}

func clearReconcileFailure(coord any) {
	if d, ok := coord.(interface{ ClearReconcileError() }); ok {
		d.ClearReconcileError()
	}
}

func policySyncStatus(ctx context.Context, coord any) (policy.Status, bool, error) {
	reporter, ok := coord.(policyStatusReporter)
	if !ok {
		return policy.Status{}, false, nil
	}
	st, err := reporter.Status(ctx)
	if err != nil {
		return policy.Status{}, true, err
	}
	return st, true, nil
}

func policySynchronized(ctx context.Context, coord any) (bool, error) {
	st, reported, err := policySyncStatus(ctx, coord)
	if err != nil {
		return false, err
	}
	if !reported {
		return true, nil
	}
	if st.SyncState == "" {
		return st.Synchronized && !st.RecoveryRequired && !st.Mismatch, nil
	}
	return st.SyncState == policy.SyncSynchronized && st.Synchronized && !st.RecoveryRequired && !st.Mismatch, nil
}

func policyNeedsReconcile(ctx context.Context, coord any) bool {
	if coord == nil || !coordinatorApplied(coord) {
		return false
	}
	st, reported, err := policySyncStatus(ctx, coord)
	if err != nil {
		return true
	}
	if !reported {
		return false
	}
	if st.SyncState == "" {
		return !st.Synchronized || st.RecoveryRequired || st.Mismatch
	}
	return st.SyncState != policy.SyncSynchronized || !st.Synchronized || st.RecoveryRequired || st.Mismatch
}

func reconcileAndVerify(ctx context.Context, coord any) error {
	reapplier, ok := coord.(interface {
		Reapply(context.Context) (policy.Applied, error)
	})
	if !ok {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.verify", "policy coordinator is not configured")
	}
	if _, err := reapplier.Reapply(ctx); err != nil {
		return err
	}
	okSync, err := policySynchronized(ctx, coord)
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeInternal, "policy.verify",
			fmt.Errorf("policy synchronization verification failed: %w", err))
	}
	if !okSync {
		msg := "policy reconciliation did not establish desired/applied synchronization"
		if st, reported, _ := policySyncStatus(ctx, coord); reported && st.ReconcileError != "" {
			msg = st.ReconcileError
		}
		return vmerrors.New(vmerrors.CodePolicyEmergency, "policy.verify", msg)
	}
	clearReconcileFailure(coord)
	return nil
}

// ensureRestoredPolicy verifies that the applied policy corresponds to the
// restored persisted state. If the backend no longer reports synchronization,
// it attempts one reapply of the actual restored state and verifies again.
func ensureRestoredPolicy(ctx context.Context, coord any) error {
	matches, err := restoredPolicyMatches(ctx, coord)
	if err == nil && matches {
		return nil
	}
	reapplier, ok := coord.(interface {
		Reapply(context.Context) (policy.Applied, error)
	})
	if !ok {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.verify", "policy coordinator is not configured")
	}
	if _, rerr := reapplier.Reapply(ctx); rerr != nil {
		return rerr
	}
	okSync, err := policySynchronized(ctx, coord)
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeInternal, "policy.verify",
			fmt.Errorf("restored policy verification failed: %w", err))
	}
	if !okSync {
		return vmerrors.New(vmerrors.CodePolicyEmergency, "policy.verify",
			"restored persisted policy is not synchronized with the applied policy")
	}
	return nil
}

// restoredPolicyMatches checks the applied plan against the actual restored
// desired inputs without requiring the obsolete reconciliation diagnostic to
// be cleared first. It never mutates kernel state.
func restoredPolicyMatches(ctx context.Context, coord any) (bool, error) {
	st, reported, err := policySyncStatus(ctx, coord)
	if err != nil {
		return false, err
	}
	if !reported {
		return true, nil
	}
	if st.DesiredPolicy == nil || st.AppliedPolicy == nil {
		return false, nil
	}
	return st.AppliedPolicy.Equal(*st.DesiredPolicy) && !st.BackendMismatch &&
		!st.DesiredAppliedMismatch && !st.Emergency, nil
}

func readbackError(saveErr, readErr error, op, msg string) error {
	if saveErr != nil {
		return joinErrors(saveErr, readErr)
	}
	return vmerrors.Wrap(vmerrors.CodeStorage, op, fmt.Errorf("%s: %w", msg, readErr))
}

func joinErrors(first, second error) error {
	if first == nil {
		return second
	}
	if second == nil {
		return first
	}
	return errors.Join(first, second)
}

func alwaysDirectProjection(assignments []devices.Assignment) policy.PolicyProjection {
	macs := make([]string, 0, len(assignments))
	for _, a := range assignments {
		if a.Mode == devices.ModeAlwaysDirect {
			macs = append(macs, a.MAC)
		}
	}
	return policy.ProjectionFor(macs, nil)
}

func assignmentMode(assignments []devices.Assignment, mac string) (devices.Mode, bool) {
	for _, a := range assignments {
		if strings.EqualFold(a.MAC, mac) {
			return a.Mode, true
		}
	}
	return "", false
}
