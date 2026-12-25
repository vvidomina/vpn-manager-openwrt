package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/api"
	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

type fakeEngineRuntime struct {
	api.Runtime
	enableErr    error
	disableErr   error
	enableCalls  int
	disableCalls int
	order        *[]string
}

func (f *fakeEngineRuntime) Enable(_ context.Context, _, _ string) (xray.Status, error) {
	f.enableCalls++
	if f.order != nil {
		*f.order = append(*f.order, "engine.enable")
	}
	if f.enableErr != nil {
		return xray.Status{}, f.enableErr
	}
	return xray.Status{Running: true}, nil
}

func (f *fakeEngineRuntime) Disable(_ context.Context) error {
	f.disableCalls++
	if f.order != nil {
		*f.order = append(*f.order, "engine.disable")
	}
	return f.disableErr
}

type fakePolicyLifecycle struct {
	applyErr     error
	removeErr    error
	disableErr   error
	applyCalls   int
	removeCalls  int
	disableCalls int
	order        *[]string
}

func (f *fakePolicyLifecycle) Apply(context.Context) (policy.Applied, error) {
	f.applyCalls++
	if f.order != nil {
		*f.order = append(*f.order, "policy.apply")
	}
	if f.applyErr != nil {
		return policy.Applied{}, f.applyErr
	}
	return policy.Applied{Generation: 1}, nil
}

func (f *fakePolicyLifecycle) Disable(context.Context) error {
	f.disableCalls++
	if f.order != nil {
		*f.order = append(*f.order, "policy.disable")
	}
	return f.disableErr
}

func (f *fakePolicyLifecycle) Remove(context.Context) error {
	f.removeCalls++
	if f.order != nil {
		*f.order = append(*f.order, "policy.remove")
	}
	return f.removeErr
}

func TestPolicyRuntimeEnableRequiresSuccessfulPolicyApply(t *testing.T) {
	ctx := context.Background()
	var order []string
	eng := &fakeEngineRuntime{order: &order}
	pol := &fakePolicyLifecycle{order: &order}
	r := &policyRuntime{Runtime: eng, coord: pol}
	st, err := r.Enable(ctx, "srv", "prof")
	if err != nil || !st.Running {
		t.Fatalf("Enable = %+v %v", st, err)
	}
	if strings.Join(order, ",") != "engine.enable,policy.apply" {
		t.Fatalf("order = %v", order)
	}

	order = nil
	applyErr := errors.New("listener readiness unknown")
	eng = &fakeEngineRuntime{order: &order}
	pol = &fakePolicyLifecycle{applyErr: applyErr, order: &order}
	r = &policyRuntime{Runtime: eng, coord: pol}
	if _, err := r.Enable(ctx, "srv", "prof"); !errors.Is(err, applyErr) {
		t.Fatalf("Enable error = %v, want policy failure", err)
	}
	if strings.Join(order, ",") != "engine.enable,policy.apply,engine.disable" {
		t.Fatalf("failed activation must stop Xray; order = %v", order)
	}

	order = nil
	eng = &fakeEngineRuntime{order: &order, enableErr: errors.New("xray start failed")}
	pol = &fakePolicyLifecycle{order: &order}
	r = &policyRuntime{Runtime: eng, coord: pol}
	if _, err := r.Enable(ctx, "srv", "prof"); err == nil {
		t.Fatal("Enable succeeded when Xray start failed")
	}
	if pol.applyCalls != 0 || eng.disableCalls != 0 {
		t.Fatalf("policy applied or Xray disabled after failed start: apply=%d disable=%d", pol.applyCalls, eng.disableCalls)
	}

	eng = &fakeEngineRuntime{}
	r = &policyRuntime{Runtime: eng, coord: nil}
	if _, err := r.Enable(ctx, "srv", "prof"); err == nil {
		t.Fatal("Enable succeeded without policy coordinator")
	}
	if eng.disableCalls != 1 {
		t.Fatalf("Xray was not stopped after missing policy coordinator: %d", eng.disableCalls)
	}
}

type fakeConfigEngineRuntime struct {
	fakeEngineRuntime
	view engine.ConfigView
}

func (f *fakeConfigEngineRuntime) GetConfig(context.Context) (engine.ConfigView, error) {
	return f.view, nil
}

func (f *fakeConfigEngineRuntime) SaveConfig(_ context.Context, cfg config.Config, _ int64) (engine.ConfigView, error) {
	f.view.Settings = cfg
	f.view.Revision++
	return f.view, nil
}

func TestPolicyRuntimeExposesConfigAPI(t *testing.T) {
	svc := api.New(nil)
	r := &policyRuntime{Runtime: &fakeConfigEngineRuntime{view: engine.ConfigView{
		Revision: 7, Settings: config.Default(), ConfigState: "Saved",
	}}}
	svc.SetRuntime(r)
	res, err := svc.Invoke(context.Background(), "vpnmanager.config", "get", map[string]any{})
	if err != nil {
		t.Fatalf("config.get through policyRuntime: %v", err)
	}
	if res["revision"] != int64(7) {
		t.Fatalf("revision = %v, want 7", res["revision"])
	}
	if _, err := svc.Invoke(context.Background(), "vpnmanager.config", "set", map[string]any{
		"patch":             map[string]any{"udp": map[string]any{"allowlist": []any{map[string]any{"port": 443}}}},
		"expected_revision": 7,
	}); err != nil {
		t.Fatalf("config.set through policyRuntime: %v", err)
	}
}

func TestPolicyRuntimeDisableRemovesInterceptionBeforeStoppingListener(t *testing.T) {
	ctx := context.Background()
	var order []string
	eng := &fakeEngineRuntime{order: &order}
	pol := &fakePolicyLifecycle{order: &order}
	r := &policyRuntime{Runtime: eng, coord: pol}
	if err := r.Disable(ctx); err != nil {
		t.Fatalf("Disable: %v", err)
	}
	if strings.Join(order, ",") != "policy.disable,engine.disable" {
		t.Fatalf("disable order = %v, want policy.remove before engine.disable", order)
	}

	order = nil
	disableErr := errors.New("owned table removal failed")
	eng = &fakeEngineRuntime{order: &order}
	pol = &fakePolicyLifecycle{disableErr: disableErr, order: &order}
	r = &policyRuntime{Runtime: eng, coord: pol}
	if err := r.Disable(ctx); !errors.Is(err, disableErr) {
		t.Fatalf("Disable error = %v", err)
	}
	if eng.disableCalls != 0 {
		t.Fatal("listener was stopped after failed interception removal")
	}
}

type fakeEngineDownPolicy struct {
	outcome policy.EngineDownOutcome
	err     error
	pid     int
}

func (f *fakeEngineDownPolicy) HandleUnexpectedExit(_ context.Context, pid int) (policy.EngineDownOutcome, error) {
	f.pid = pid
	return f.outcome, f.err
}

func TestHandleUnexpectedXrayExitPublishesVerifiedStateOnly(t *testing.T) {
	info := xray.ExitInfo{PID: 100, Code: 137}
	cases := []struct {
		name   string
		policy engineDownPolicy
		want   []string
		forbid []string
	}{
		{
			name: "verified direct fallback",
			policy: &fakeEngineDownPolicy{outcome: policy.EngineDownOutcome{
				Mode: policy.ModeDirect, Generation: 2, Reason: "ENGINE_DOWN_DIRECT_FALLBACK", Verified: true,
			}},
			want:   []string{"DEGRADED/ENGINE_DOWN", "DIRECT_FALLBACK_ACTIVE", "generation 2", "pid 100"},
			forbid: []string{"POLICY_ERROR", "FAIL_CLOSED"},
		},
		{
			name: "verified fail-closed",
			policy: &fakeEngineDownPolicy{outcome: policy.EngineDownOutcome{
				Mode: policy.ModeCapture, Generation: 1, Reason: "ENGINE_DOWN_FAIL_CLOSED", Verified: true, FailClosed: true,
			}},
			want:   []string{"DEGRADED/ENGINE_DOWN", "FAIL_CLOSED", "generation 1"},
			forbid: []string{"DIRECT_FALLBACK_ACTIVE"},
		},
		{
			name:   "policy error never reports direct",
			policy: &fakeEngineDownPolicy{err: errors.New("nft apply failed")},
			want:   []string{"POLICY_ERROR", "DIRECT fallback not applied", "nft apply failed"},
			forbid: []string{"DIRECT_FALLBACK_ACTIVE"},
		},
		{
			name:   "policy emergency",
			policy: &fakeEngineDownPolicy{err: vmerrors.New(vmerrors.CodePolicyEmergency, "policy.engine_down", "restoration failed")},
			want:   []string{"DEGRADED/POLICY_EMERGENCY", "DIRECT fallback not applied"},
			forbid: []string{"DIRECT_FALLBACK_ACTIVE"},
		},
		{
			name:   "no active policy",
			policy: &fakeEngineDownPolicy{outcome: policy.EngineDownOutcome{}},
			want:   []string{"DEGRADED/ENGINE_DOWN", "no active policy generation"},
			forbid: []string{"DIRECT_FALLBACK_ACTIVE", "FAIL_CLOSED"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var reason string
			degrade := func(r string) error { reason = r; return nil }
			handleUnexpectedXrayExit(context.Background(), tc.policy, info, degrade, nil)
			for _, w := range tc.want {
				if !strings.Contains(reason, w) {
					t.Fatalf("reason %q lacks %q", reason, w)
				}
			}
			for _, f := range tc.forbid {
				if strings.Contains(reason, f) {
					t.Fatalf("reason %q contains forbidden %q", reason, f)
				}
			}
			if fd, ok := tc.policy.(*fakeEngineDownPolicy); ok && fd.pid != 100 {
				t.Fatalf("exit PID passed = %d, want 100", fd.pid)
			}
		})
	}
}
