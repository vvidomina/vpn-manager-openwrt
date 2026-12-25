package main

import (
	"context"
	"fmt"

	"github.com/vvidomina/vpn-manager-openwrt/internal/api"
	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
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
	coord policyLifecycle
}

// Enable starts Xray, then applies interception. If policy activation fails
// after Xray started, the newly started Xray is stopped and the failure is
// reported; success is never reported without an applied generation.
func (r *policyRuntime) Enable(ctx context.Context, serverID, profileID string) (xray.Status, error) {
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
	if r.coord == nil {
		return r.Runtime.Disable(ctx)
	}
	if err := r.coord.Disable(ctx); err != nil {
		return err
	}
	return r.Runtime.Disable(ctx)
}

// GetConfig and SaveConfig keep the engine's settings surface visible through
// the policy wrapper. Embedding api.Runtime hides methods outside that
// interface, so config.get/set would otherwise report the engine unavailable
// even when the engine is running.
func (r *policyRuntime) GetConfig(ctx context.Context) (engine.ConfigView, error) {
	cr, ok := r.Runtime.(api.ConfigRuntime)
	if !ok {
		return engine.ConfigView{}, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.config.get",
			"engine is not available")
	}
	return cr.GetConfig(ctx)
}

func (r *policyRuntime) SaveConfig(ctx context.Context, cfg config.Config, expectedRevision int64) (engine.ConfigView, error) {
	cr, ok := r.Runtime.(api.ConfigRuntime)
	if !ok {
		return engine.ConfigView{}, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.config.set",
			"engine is not available")
	}
	return cr.SaveConfig(ctx, cfg, expectedRevision)
}
