package txn

import (
	"context"
	"fmt"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// verifyLocalReadiness implements P6 READY_LOCAL. It checks only local
// configuration, process, socket and policy state. It sends no traffic to an
// external endpoint and never claims VPN reachability or egress.
func (m *Manager) verifyLocalReadiness(ctx context.Context, tx *txRuntime) (P6Result, error) {
	res := P6Result{
		Status:            "FAIL",
		OperationID:       tx.rec.Operation.ID,
		CandidateRevision: tx.targetRevision,
		ConfigSHA256:      tx.artifact.ConfigSHA256,
		PolicyGeneration:  tx.policyPlan.Generation,
		Scope:             "local_runtime_readiness_only",
	}
	fail := func(code vmerrors.Code, reason string) (P6Result, error) {
		res.Reason = reason
		err := vmerrors.New(code, "txn.p6", reason)
		return res, err
	}

	st, err := m.xray.Status(ctx)
	if err != nil {
		return fail(vmerrors.CodeInvalidState, "xray status is unavailable: "+sanitizeMessage(err))
	}
	if !st.Running || st.PID <= 0 {
		return fail(vmerrors.CodeInvalidState, "managed xray process is not running")
	}
	snap, err := m.xray.TProxyReadiness(ctx, xray.TProxyListenPort)
	if err != nil {
		return fail(vmerrors.CodeTProxyUnavailable, "TPROXY readiness is unavailable: "+sanitizeMessage(err))
	}
	if snap.State != xray.ReadinessReady {
		return fail(vmerrors.CodeTProxyUnavailable, fmt.Sprintf("TPROXY readiness state is %q, not ready", snap.State))
	}
	if snap.PID <= 0 || snap.PID != st.PID || snap.StartTime == 0 {
		return fail(vmerrors.CodeTProxyUnavailable, "TPROXY listener is not owned by the current managed xray process identity")
	}
	if snap.ConfigHash == "" || snap.ConfigHash != tx.artifact.ConfigSHA256 || tx.artifact.ConfigSHA256 == "" {
		return fail(vmerrors.CodeValidation, "active xray config identity does not match the candidate artifact")
	}
	if snap.ConfigGeneration == 0 {
		return fail(vmerrors.CodeValidation, "active xray config generation is unknown")
	}
	if snap.Address != xray.TProxyListenAddress || snap.Port != xray.TProxyListenPort {
		return fail(vmerrors.CodeTProxyUnavailable, "TPROXY listener address or port does not match the approved listener")
	}
	checkSocket := func(name string, sock xray.SocketReadiness) error {
		if !sock.Verified || sock.Error != "" {
			return fmt.Errorf("%s TPROXY socket is not verified", name)
		}
		if sock.Address != xray.TProxyListenAddress || sock.Port != xray.TProxyListenPort {
			return fmt.Errorf("%s TPROXY socket address or port is unexpected", name)
		}
		if !sock.IPTransparent {
			return fmt.Errorf("%s TPROXY socket does not have IP_TRANSPARENT=1", name)
		}
		return nil
	}
	if err := checkSocket("TCP", snap.TCP); err != nil {
		return fail(vmerrors.CodeTProxyUnavailable, err.Error())
	}
	if err := checkSocket("UDP", snap.UDP); err != nil {
		return fail(vmerrors.CodeTProxyUnavailable, err.Error())
	}
	now := m.now()
	if snap.ObservedAt.IsZero() {
		return fail(vmerrors.CodeTProxyUnavailable, "TPROXY readiness has no observation timestamp")
	}
	maxAge := m.wait + time.Second
	if now.Sub(snap.ObservedAt) > maxAge {
		return fail(vmerrors.CodeTProxyUnavailable, "TPROXY readiness observation is stale")
	}
	if snap.ObservedAt.Sub(now) > time.Second {
		return fail(vmerrors.CodeTProxyUnavailable, "TPROXY readiness observation timestamp is in the future")
	}

	polStatus, err := m.policy.VerifyTransaction(ctx, tx.policyPlan.Generation, tx.planAlwaysDirect, tx.planUDP)
	if err != nil {
		return fail(vmerrors.CodeValidation, "policy verification failed: "+sanitizeMessage(err))
	}
	if !polStatus.Present || !polStatus.Owned {
		return fail(vmerrors.CodeValidation, "transaction policy generation is not present and owned")
	}
	if polStatus.Generation != tx.policyPlan.Generation || polStatus.ExpectedGeneration != tx.policyPlan.Generation {
		return fail(vmerrors.CodeValidation, fmt.Sprintf("active policy generation %d does not match transaction generation %d",
			polStatus.Generation, tx.policyPlan.Generation))
	}
	if polStatus.Mode != "capture" {
		return fail(vmerrors.CodeValidation, "active policy mode is not capture")
	}
	if !polStatus.ListenerReady {
		return fail(vmerrors.CodeValidation, "policy manager does not confirm listener readiness")
	}
	if polStatus.Mismatch || polStatus.BackendMismatch || polStatus.DesiredAppliedMismatch || polStatus.Emergency || polStatus.RecoveryRequired {
		return fail(vmerrors.CodeValidation, "policy manager reports mismatched, emergency or recovery-required state")
	}
	if polStatus.ReconcileError != "" {
		return fail(vmerrors.CodeValidation, "policy manager reports a reconciliation error")
	}
	if polStatus.AppliedPolicy == nil || !polStatus.AppliedPolicy.Equal(policyProjection(tx.planAlwaysDirect, tx.planUDP)) {
		return fail(vmerrors.CodeValidation, "applied policy projection does not match the transaction projection")
	}

	res.Status = "READY_LOCAL"
	res.VerifiedAt = now
	res.Reason = ""
	return res, nil
}
