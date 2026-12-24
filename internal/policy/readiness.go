package policy

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func isLowerHexHash(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, r := range s {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') {
			continue
		}
		return false
	}
	return true
}

// validateListenerReadiness fails closed on any missing, stale, contradictory
// or incomplete readiness field. requestedAt is the Policy Manager clock taken
// immediately before the snapshot was requested, so evidence captured earlier
// is rejected as stale.
func validateListenerReadiness(r ListenerReadiness, port int, requestedAt, now time.Time) error {
	if r.State != ReadinessReady {
		reason := strings.TrimSpace(r.Reason)
		if reason == "" {
			reason = "no reason reported"
		}
		return fmt.Errorf("TPROXY listener readiness is %q (%s)", r.State, reason)
	}
	if r.PID <= 0 || r.StartTime == 0 {
		return fmt.Errorf("TPROXY readiness lacks a complete process identity (pid=%d start_time=%d)", r.PID, r.StartTime)
	}
	if r.ConfigGeneration == 0 || !isLowerHexHash(r.ConfigHash) {
		return fmt.Errorf("TPROXY readiness lacks a valid active configuration identity")
	}
	if strings.TrimSpace(r.SnapshotID) == "" || strings.TrimSpace(r.Evidence) == "" {
		return fmt.Errorf("TPROXY readiness lacks snapshot identity or verification evidence")
	}
	if r.Address != ListenerAddress || r.Port != port {
		return fmt.Errorf("TPROXY readiness listener address/port mismatch: got %s:%d, want %s:%d", r.Address, r.Port, ListenerAddress, port)
	}
	for name, s := range map[string]SocketReadiness{"tcp": r.TCP, "udp": r.UDP} {
		if !s.Verified {
			detail := strings.TrimSpace(s.Error)
			if detail == "" {
				detail = "not verified"
			}
			return fmt.Errorf("TPROXY readiness %s socket is not verified (%s)", name, detail)
		}
		if s.Address != ListenerAddress || s.Port != port {
			return fmt.Errorf("TPROXY readiness %s socket address/port mismatch: got %s:%d, want %s:%d", name, s.Address, s.Port, ListenerAddress, port)
		}
		if !s.IPTransparent {
			return fmt.Errorf("TPROXY readiness %s socket does not report IP_TRANSPARENT=1", name)
		}
		if strings.TrimSpace(s.Error) != "" {
			return fmt.Errorf("TPROXY readiness %s socket has contradictory error %q", name, s.Error)
		}
	}
	if r.ObservedAt.IsZero() {
		return fmt.Errorf("TPROXY readiness snapshot has no observation time")
	}
	if r.ObservedAt.Before(requestedAt.Add(-ReadinessClockSkew)) {
		return fmt.Errorf("TPROXY readiness snapshot is stale (observed %s, requested %s)", r.ObservedAt.UTC().Format(time.RFC3339Nano), requestedAt.UTC().Format(time.RFC3339Nano))
	}
	if r.ObservedAt.After(now.Add(ReadinessClockSkew)) {
		return fmt.Errorf("TPROXY readiness snapshot observation time is in the future")
	}
	if now.Sub(r.ObservedAt) > MaxReadinessAge {
		return fmt.Errorf("TPROXY readiness snapshot is older than %s", MaxReadinessAge)
	}
	return nil
}

func (b *Backend) listenerReadiness(ctx context.Context, ep *executionPlan) (ListenerReadiness, error) {
	if b.listener == nil {
		return ListenerReadiness{}, vmerrors.New(vmerrors.CodeTProxyUnavailable, "policy.listener",
			"no approved TPROXY listener readiness checker is configured")
	}
	requestedAt := b.now()
	snap, err := b.listener.TProxyReadiness(ctx, ep.plan.TProxyPort)
	if err != nil {
		return ListenerReadiness{}, vmerrors.Wrap(vmerrors.CodeTProxyUnavailable, "policy.listener",
			fmt.Errorf("TPROXY listener readiness check failed: %w", err))
	}
	if err := validateListenerReadiness(snap, ep.plan.TProxyPort, requestedAt, b.now()); err != nil {
		return ListenerReadiness{}, vmerrors.New(vmerrors.CodeTProxyUnavailable, "policy.listener", err.Error())
	}
	return snap, nil
}
