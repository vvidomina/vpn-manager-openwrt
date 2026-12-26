package api

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
)

type fakePolicyStatusProvider struct {
	st  policy.Status
	err error
}

func (f *fakePolicyStatusProvider) Status(context.Context) (policy.Status, error) {
	return f.st, f.err
}

func (f *fakePolicyStatusProvider) Recover(context.Context) error { return nil }

func TestC01PolicyStatusAdditiveFieldsAndHealth(t *testing.T) {
	ctx := context.Background()
	desired := policy.ProjectionFor([]string{"AA:BB:CC:DD:EE:01"}, []policy.PortRange{{From: 443, To: 443}})
	applied := policy.ProjectionFor([]string{"aa:bb:cc:dd:ee:01"}, []policy.PortRange{{From: 443, To: 443}})
	provider := &fakePolicyStatusProvider{st: policy.Status{
		Present:                true,
		Table:                  policy.TableRef,
		Rules:                  4,
		Owned:                  true,
		Generation:             2,
		ExpectedGeneration:     2,
		Mode:                   policy.ModeCapture,
		ListenerReady:          true,
		DesiredPolicy:          &desired,
		AppliedPolicy:          &applied,
		Synchronized:           true,
		SyncState:              policy.SyncSynchronized,
		Mismatch:               false,
		BackendMismatch:        false,
		DesiredAppliedMismatch: false,
		RecoveryRequired:       false,
	}}
	svc := newService()
	svc.SetPolicy(provider)

	res, err := svc.Invoke(ctx, "vpnmanager.policy", "status", map[string]any{})
	if err != nil {
		t.Fatalf("policy.status: %v", err)
	}
	// Existing fields remain present with primitive types.
	for _, key := range []string{"present", "table", "rules", "mismatch", "owned", "generation",
		"expected_generation", "mode", "reason", "listener_ready", "emergency", "details"} {
		if _, ok := res[key]; !ok {
			t.Fatalf("policy status missing existing key %q: %+v", key, res)
		}
	}
	if res["synchronized"] != true || res["sync_state"] != string(policy.SyncSynchronized) ||
		res["recovery_required"] != false || res["backend_mismatch"] != false ||
		res["desired_applied_mismatch"] != false {
		t.Fatalf("sync fields = %+v", res)
	}
	dp, ok := res["desired_policy"].(map[string]any)
	if !ok {
		t.Fatalf("desired_policy type = %T", res["desired_policy"])
	}
	if len(dp["always_direct"].([]any)) != 1 || dp["always_direct"].([]any)[0] != "aa:bb:cc:dd:ee:01" {
		t.Fatalf("desired_policy = %+v", dp)
	}
	ports := dp["udp_allowlist"].([]any)
	if len(ports) != 1 || ports[0].(map[string]any)["from"] != int64(443) || ports[0].(map[string]any)["to"] != int64(443) {
		t.Fatalf("desired_policy UDP = %+v", ports)
	}
	ap, ok := res["applied_policy"].(map[string]any)
	if !ok || len(ap["always_direct"].([]any)) != 1 {
		t.Fatalf("applied_policy = %+v", res["applied_policy"])
	}

	// vpnmanager.status carries the same additive policy view.
	status, err := svc.Invoke(ctx, "vpnmanager", "status", map[string]any{})
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	pm, ok := status["policy"].(map[string]any)
	if !ok || pm["synchronized"] != true || pm["recovery_required"] != false {
		t.Fatalf("status policy = %+v", status["policy"])
	}

	// Healthy active synchronized policy.
	h, err := svc.Health(ctx)
	if err != nil || !h.OK {
		t.Fatalf("healthy policy health = %+v err=%v", h, err)
	}

	// Recovery required / mismatch / unknown all degrade Health.
	provider.st.DesiredAppliedMismatch = true
	provider.st.Mismatch = true
	provider.st.Synchronized = false
	provider.st.SyncState = policy.SyncMismatch
	provider.st.RecoveryRequired = true
	provider.st.ReconcileError = "desired policy differs from applied policy"
	h, _ = svc.Health(ctx)
	if h.OK {
		t.Fatal("Health reported healthy while recovery_required=true")
	}
	res, _ = svc.Invoke(ctx, "vpnmanager.policy", "status", map[string]any{})
	if res["synchronized"] != false || res["recovery_required"] != true ||
		res["reconcile_error"] != "desired policy differs from applied policy" {
		t.Fatalf("failed status = %+v", res)
	}
	if strings.Contains(res["reconcile_error"].(string), "password") {
		t.Fatal("unexpected secret in reconcile_error")
	}

	provider.st.BackendMismatch = true
	provider.st.DesiredAppliedMismatch = false
	res, _ = svc.Invoke(ctx, "vpnmanager.policy", "status", map[string]any{})
	if res["backend_mismatch"] != true || res["desired_applied_mismatch"] != false {
		t.Fatalf("backend vs desired mismatch not distinguishable: %+v", res)
	}
	provider.st.BackendMismatch = false

	provider.st.SyncState = policy.SyncUnknown
	provider.st.ReconcileError = "desired state unavailable"
	h, _ = svc.Health(ctx)
	if h.OK {
		t.Fatal("Health reported healthy while synchronization unknown")
	}

	// Successful reconciliation clears diagnostics and restores health.
	provider.st = policy.Status{
		DesiredPolicy:    &desired,
		AppliedPolicy:    &applied,
		Synchronized:     true,
		SyncState:        policy.SyncSynchronized,
		Mismatch:         false,
		RecoveryRequired: false,
		ReconcileError:   "",
	}
	res, _ = svc.Invoke(ctx, "vpnmanager.policy", "status", map[string]any{})
	if res["reconcile_error"] != "" || res["recovery_required"] != false || res["synchronized"] != true {
		t.Fatalf("cleared status = %+v", res)
	}
	h, _ = svc.Health(ctx)
	if !h.OK {
		t.Fatal("Health stayed unhealthy after verified recovery")
	}

	// Inactive policy with no mismatch stays healthy and distinct.
	provider.st.SyncState = policy.SyncInactive
	provider.st.Synchronized = false
	provider.st.AppliedPolicy = nil
	h, _ = svc.Health(ctx)
	if !h.OK {
		t.Fatal("inactive normal policy must remain healthy")
	}
	res, _ = svc.Invoke(ctx, "vpnmanager.policy", "status", map[string]any{})
	if res["sync_state"] != string(policy.SyncInactive) || res["mismatch"] != false {
		t.Fatalf("inactive status = %+v", res)
	}

	// Policy status read failure degrades Health.
	provider.err = errors.New("status unavailable")
	h, _ = svc.Health(ctx)
	if h.OK {
		t.Fatal("Health reported healthy when policy status is unavailable")
	}
	provider.err = nil
}
