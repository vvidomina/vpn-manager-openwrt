package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/api"
	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/devices"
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
	reapplyErr   error
	removeErr    error
	disableErr   error
	applyCalls   int
	reapplyCalls int
	removeCalls  int
	disableCalls int
	inactive     bool
	order        *[]string
}

func (f *fakePolicyLifecycle) Applied() bool { return !f.inactive }

func (f *fakePolicyLifecycle) Reapply(context.Context) (policy.Applied, error) {
	f.reapplyCalls++
	if f.order != nil {
		*f.order = append(*f.order, "policy.reapply")
	}
	if f.reapplyErr != nil {
		return policy.Applied{}, f.reapplyErr
	}
	return policy.Applied{Generation: 2}, nil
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

func (f *fakeConfigEngineRuntime) SaveCandidateConfig(ctx context.Context, cfg config.Config, expected int64) (engine.ConfigView, error) {
	return f.SaveConfig(ctx, cfg, expected)
}

func (f *fakeConfigEngineRuntime) DiscardCandidateConfig(context.Context, int64) (engine.ConfigView, error) {
	return f.view, nil
}

func TestPolicyRuntimeCandidateWritesNeverTouchPolicy(t *testing.T) {
	ctx := context.Background()
	view := engine.ConfigView{Revision: 3, CandidateRevision: 3, Settings: config.Default(), ConfigState: "Saved"}
	eng := &fakeConfigEngineRuntime{view: view}
	coord := &fakePolicyLifecycle{}
	r := &policyRuntime{Runtime: eng, coord: coord}
	saved, err := r.SaveCandidateConfig(ctx, view.Settings, 3)
	if err != nil {
		t.Fatalf("SaveCandidateConfig: %v", err)
	}
	if saved.Revision != 4 {
		t.Fatalf("revision = %d, want 4", saved.Revision)
	}
	if coord.reapplyCalls != 0 || coord.applyCalls != 0 || coord.disableCalls != 0 || coord.removeCalls != 0 {
		t.Fatalf("candidate save touched Policy Manager: %+v", coord)
	}
	if _, err := r.DiscardCandidateConfig(ctx, 4); err != nil {
		t.Fatalf("DiscardCandidateConfig: %v", err)
	}
	if coord.reapplyCalls != 0 || coord.applyCalls != 0 || coord.disableCalls != 0 || coord.removeCalls != 0 {
		t.Fatalf("candidate discard touched Policy Manager: %+v", coord)
	}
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

type fakeDeviceResolver struct {
	mode     devices.Mode
	err      error
	features *fakeDeviceFeatures
}

func (f *fakeDeviceResolver) Resolve(context.Context) ([]devices.Assignment, error) {
	if f.err != nil {
		return nil, f.err
	}
	mode := f.mode
	if f.features != nil {
		mode = f.features.mode
	}
	return []devices.Assignment{{MAC: "aa:bb:cc:dd:ee:ff", Mode: mode}}, nil
}

type fakeDeviceFeatures struct {
	mode     devices.Mode
	setCalls []string
	setErr   error
}

func (f *fakeDeviceFeatures) List(context.Context) (devices.ListResult, error) {
	return devices.ListResult{}, nil
}

func (f *fakeDeviceFeatures) Rename(context.Context, string, string, devices.Meta) (devices.Item, error) {
	return devices.Item{}, nil
}

func (f *fakeDeviceFeatures) Delete(context.Context, string, devices.Meta) error { return nil }

func (f *fakeDeviceFeatures) SetMode(_ context.Context, mac, mode string, _ devices.Meta) (devices.Item, error) {
	f.setCalls = append(f.setCalls, mode)
	if f.setErr != nil {
		return devices.Item{}, f.setErr
	}
	f.mode = devices.Mode(mode)
	return devices.Item{MAC: mac, Mode: devices.Mode(mode)}, nil
}

func TestPolicyDeviceFeaturesReappliesAndRollsBackOnFailure(t *testing.T) {
	ctx := context.Background()
	feat := &fakeDeviceFeatures{mode: devices.ModeFollow}
	resolver := &fakeDeviceResolver{mode: devices.ModeFollow, features: feat}
	coord := &fakePolicyLifecycle{}
	p := &policyDeviceFeatures{DeviceFeatures: feat, resolver: resolver, setter: feat, coord: coord}
	item, err := p.SetMode(ctx, "aa:bb:cc:dd:ee:ff", string(devices.ModeAlwaysDirect), devices.Meta{})
	if err != nil || item.Mode != devices.ModeAlwaysDirect {
		t.Fatalf("SetMode = %+v err=%v", item, err)
	}
	if coord.reapplyCalls != 1 {
		t.Fatalf("reapply calls = %d, want 1", coord.reapplyCalls)
	}
	// Idempotent mode change skips policy reconciliation.
	resolver.mode = devices.ModeAlwaysDirect
	prevCalls := coord.reapplyCalls
	if _, err := p.SetMode(ctx, "aa:bb:cc:dd:ee:ff", string(devices.ModeAlwaysDirect), devices.Meta{}); err != nil {
		t.Fatalf("idempotent SetMode: %v", err)
	}
	if coord.reapplyCalls != prevCalls {
		t.Fatal("idempotent SetMode triggered policy reconciliation")
	}

	// Reconciliation failure restores the previous device mode and returns policy error.
	feat2 := &fakeDeviceFeatures{mode: devices.ModeFollow}
	resolver2 := &fakeDeviceResolver{mode: devices.ModeFollow, features: feat2}
	reapplyErr := errors.New("policy reconcile failed")
	coord2 := &fakePolicyLifecycle{reapplyErr: reapplyErr}
	p2 := &policyDeviceFeatures{DeviceFeatures: feat2, resolver: resolver2, setter: feat2, coord: coord2}
	if _, err := p2.SetMode(ctx, "aa:bb:cc:dd:ee:ff", string(devices.ModeAlwaysDirect), devices.Meta{}); !errors.Is(err, reapplyErr) {
		t.Fatalf("SetMode policy error = %v, want %v", err, reapplyErr)
	}
	if len(feat2.setCalls) != 2 || feat2.setCalls[0] != string(devices.ModeAlwaysDirect) || feat2.setCalls[1] != string(devices.ModeFollow) {
		t.Fatalf("mode rollback calls = %v, want new mode then previous mode", feat2.setCalls)
	}
	if feat2.mode != devices.ModeFollow {
		t.Fatalf("mode after rollback = %q, want follow", feat2.mode)
	}
	if coord2.reapplyCalls != 1 {
		t.Fatalf("failed reapply calls = %d, want 1", coord2.reapplyCalls)
	}

	// Inactive policy does not require device-state resolution or reconciliation.
	feat3 := &fakeDeviceFeatures{mode: devices.ModeFollow}
	resolver3 := &fakeDeviceResolver{err: errors.New("device state unavailable")}
	coord3 := &fakePolicyLifecycle{inactive: true}
	p3 := &policyDeviceFeatures{DeviceFeatures: feat3, resolver: resolver3, setter: feat3, coord: coord3}
	if _, err := p3.SetMode(ctx, "aa:bb:cc:dd:ee:ff", string(devices.ModeAlwaysDirect), devices.Meta{}); err != nil {
		t.Fatalf("inactive policy SetMode: %v", err)
	}
	if coord3.reapplyCalls != 0 || feat3.mode != devices.ModeAlwaysDirect {
		t.Fatalf("inactive policy SetMode reapply=%d mode=%q", coord3.reapplyCalls, feat3.mode)
	}
}

func TestPolicyRuntimeSaveConfigReappliesUDPAllowlistAndRollsBack(t *testing.T) {
	ctx := context.Background()
	view := engine.ConfigView{Revision: 5, Settings: config.Default(), ConfigState: "Saved"}
	eng := &fakeConfigEngineRuntime{view: view}
	coord := &fakePolicyLifecycle{}
	r := &policyRuntime{Runtime: eng, coord: coord}
	cfg := view.Settings
	cfg.UDP.Allowlist = []config.PortRange{{From: 443, To: 443}}
	if _, err := r.SaveConfig(ctx, cfg, 5); err != nil {
		t.Fatalf("SaveConfig UDP change: %v", err)
	}
	if coord.reapplyCalls != 1 {
		t.Fatalf("reapply calls = %d, want 1", coord.reapplyCalls)
	}

	// Unchanged UDP allowlist does not reapply.
	prev := coord.reapplyCalls
	if _, err := r.SaveConfig(ctx, eng.view.Settings, eng.view.Revision); err != nil {
		t.Fatalf("SaveConfig unchanged UDP: %v", err)
	}
	if coord.reapplyCalls != prev {
		t.Fatal("unchanged UDP allowlist triggered reapply")
	}

	// Failed reapply restores previous settings/revision and returns policy error.
	view2 := engine.ConfigView{Revision: 7, Settings: config.Default(), ConfigState: "Saved"}
	eng2 := &fakeConfigEngineRuntime{view: view2}
	reapplyErr := errors.New("udp reapply failed")
	coord2 := &fakePolicyLifecycle{reapplyErr: reapplyErr}
	r2 := &policyRuntime{Runtime: eng2, coord: coord2}
	cfg2 := view2.Settings
	cfg2.UDP.Allowlist = []config.PortRange{{From: 6000, To: 6000}}
	if _, err := r2.SaveConfig(ctx, cfg2, 7); !errors.Is(err, reapplyErr) {
		t.Fatalf("SaveConfig policy error = %v, want %v", err, reapplyErr)
	}
	if eng2.view.Revision != 9 {
		t.Fatalf("revision after rollback = %d, want 9 (rollback save after saved revision 8)", eng2.view.Revision)
	}
	if len(eng2.view.Settings.UDP.Allowlist) != 0 {
		t.Fatalf("UDP allowlist not restored after failed reapply: %+v", eng2.view.Settings.UDP.Allowlist)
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

type refusingMutationGuard struct{ calls int }

func (g *refusingMutationGuard) BeginMutation() (func(), error) {
	g.calls++
	return nil, vmerrors.New(vmerrors.CodeInvalidState, "policy.mutation",
		"policy transaction is active; mutation refused before any change")
}

func TestPolicyMutationBoundaryRefusesBeforeAnyPersistenceOrRuntimeChange(t *testing.T) {
	ctx := context.Background()
	guard := &refusingMutationGuard{}

	// Device mode mutation: refused before Device Manager persistence.
	feat := &fakeDeviceFeatures{mode: devices.ModeFollow}
	resolver := &fakeDeviceResolver{features: feat}
	dev := &policyDeviceFeatures{DeviceFeatures: feat, resolver: resolver, setter: feat, mutation: guard}
	if _, err := dev.SetMode(ctx, "aa:bb:cc:dd:ee:ff", string(devices.ModeAlwaysDirect), devices.Meta{}); vmerrors.CodeOf(err) != vmerrors.CodeInvalidState {
		t.Fatalf("device SetMode error = %v, want VM_ERR_INVALID_STATE", err)
	}
	if len(feat.setCalls) != 0 || feat.mode != devices.ModeFollow {
		t.Fatalf("device mutation persisted despite refused boundary: calls=%v mode=%q", feat.setCalls, feat.mode)
	}

	// UDP allowlist save: refused before confirmed settings persistence.
	view := engine.ConfigView{Revision: 4, CandidateRevision: 4, Settings: config.Default(), ConfigState: "Saved"}
	cfgRT := &fakeConfigEngineRuntime{view: view}
	pr := &policyRuntime{Runtime: cfgRT, coord: &fakePolicyLifecycle{}, mutation: guard}
	changed := view.Settings
	changed.UDP.Allowlist = []config.PortRange{{From: 6000, To: 6005}}
	if _, err := pr.SaveConfig(ctx, changed, view.Revision); vmerrors.CodeOf(err) != vmerrors.CodeInvalidState {
		t.Fatalf("SaveConfig error = %v, want VM_ERR_INVALID_STATE", err)
	}
	if cfgRT.view.Revision != view.Revision {
		t.Fatalf("SaveConfig persisted despite refused boundary: revision=%d", cfgRT.view.Revision)
	}

	// Enable/Disable: refused before Xray or policy runtime changes.
	order := &[]string{}
	eng := &fakeEngineRuntime{order: order}
	pol := &fakePolicyLifecycle{order: order}
	pr2 := &policyRuntime{Runtime: eng, coord: pol, mutation: guard}
	if _, err := pr2.Enable(ctx, "srv", "prof"); vmerrors.CodeOf(err) != vmerrors.CodeInvalidState {
		t.Fatalf("Enable error = %v, want VM_ERR_INVALID_STATE", err)
	}
	if err := pr2.Disable(ctx); vmerrors.CodeOf(err) != vmerrors.CodeInvalidState {
		t.Fatalf("Disable error = %v, want VM_ERR_INVALID_STATE", err)
	}
	if eng.enableCalls != 0 || eng.disableCalls != 0 || pol.applyCalls != 0 || pol.disableCalls != 0 || len(*order) != 0 {
		t.Fatalf("runtime changed despite refused boundary: order=%v enable=%d disable=%d apply=%d poldisable=%d",
			*order, eng.enableCalls, eng.disableCalls, pol.applyCalls, pol.disableCalls)
	}
	if guard.calls != 4 {
		t.Fatalf("mutation boundary calls = %d, want 4", guard.calls)
	}
}
