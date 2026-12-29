package api

import (
	"context"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

type fakeConfigRuntime struct {
	fakeSelectionRuntime
	cfg config.Config
	rev int64
}

func (f *fakeConfigRuntime) GetConfig(context.Context) (engine.ConfigView, error) {
	return engine.ConfigView{
		Revision:          f.rev,
		CandidateRevision: f.rev,
		Settings:          f.cfg,
		ConfigState:       engine.CandidateStateUnknown,
		CandidateState:    engine.CandidateStateUnknown,
		ConfirmedState:    engine.ConfirmedStateUnknown,
		Runtime:           engine.RuntimeConfigState{ApplicationState: engine.ApplicationNotActive},
	}, nil
}

func (f *fakeConfigRuntime) SaveConfig(_ context.Context, cfg config.Config, expected int64) (engine.ConfigView, error) {
	return f.SaveCandidateConfig(context.Background(), cfg, expected)
}

func (f *fakeConfigRuntime) SaveCandidateConfig(_ context.Context, cfg config.Config, expected int64) (engine.ConfigView, error) {
	if expected != f.rev {
		return engine.ConfigView{}, vmerrors.New(vmerrors.CodeConflict, "engine.config", "revision conflict")
	}
	if err := cfg.Validate(); err != nil {
		return engine.ConfigView{}, err
	}
	f.cfg = cfg
	f.rev++
	return engine.ConfigView{Revision: f.rev, CandidateRevision: f.rev, Settings: cfg, ConfigState: engine.CandidateStateUnknown,
		CandidateState: engine.CandidateStateUnknown, ConfirmedState: engine.ConfirmedStateUnknown,
		Runtime: engine.RuntimeConfigState{ApplicationState: engine.ApplicationNotActive}}, nil
}

func (f *fakeConfigRuntime) DiscardCandidateConfig(_ context.Context, expected int64) (engine.ConfigView, error) {
	if expected != f.rev {
		return engine.ConfigView{}, vmerrors.New(vmerrors.CodeConflict, "engine.discard", "revision conflict")
	}
	return engine.ConfigView{Revision: f.rev, CandidateRevision: f.rev, Settings: f.cfg, ConfigState: engine.CandidateStateUnknown,
		CandidateState: engine.CandidateStateUnknown, ConfirmedState: engine.ConfirmedStateUnknown,
		Runtime: engine.RuntimeConfigState{ApplicationState: engine.ApplicationNotActive}}, nil
}

func newConfigService(rt *fakeConfigRuntime) *Service {
	svc := New(nil)
	svc.SetRuntime(rt)
	return svc
}

func TestConfigGetSetAndValidate(t *testing.T) {
	rt := &fakeConfigRuntime{cfg: config.Default(), rev: 7}
	svc := newConfigService(rt)
	ctx := context.Background()

	res, err := svc.Invoke(ctx, "vpnmanager.config", "get", map[string]any{})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if res["revision"] != int64(7) {
		t.Fatalf("revision = %v, want 7", res["revision"])
	}
	settings := res["settings"].(map[string]any)
	if settings["direct_on_failure"] != true {
		t.Fatalf("settings.direct_on_failure = %v, want true", settings["direct_on_failure"])
	}

	res, err = svc.Invoke(ctx, "vpnmanager.config", "set", map[string]any{
		"patch":             map[string]any{"direct_on_failure": false},
		"expected_revision": 7,
	})
	if err != nil {
		t.Fatalf("set: %v", err)
	}
	if res["revision"] != int64(8) || res["config_state"] != engine.CandidateStateUnknown {
		t.Fatalf("set response = %+v", res)
	}
	if rt.cfg.DirectOnFail {
		t.Fatal("direct_on_failure=false was not saved")
	}

	res, err = svc.Invoke(ctx, "vpnmanager.config", "validate", map[string]any{
		"settings": map[string]any{"direct_on_failure": true},
	})
	if err != nil || res["valid"] != true {
		t.Fatalf("validate = %+v, %v", res, err)
	}
	if rt.cfg.DirectOnFail {
		t.Fatal("validate mutated the saved configuration")
	}
}

func TestConfigSetUDPAllowlist(t *testing.T) {
	rt := &fakeConfigRuntime{cfg: config.Default(), rev: 7}
	svc := newConfigService(rt)
	ctx := context.Background()

	res, err := svc.Invoke(ctx, "vpnmanager.config", "set", map[string]any{
		"patch": map[string]any{"udp": map[string]any{"allowlist": []any{
			map[string]any{"from": 6000, "to": 6005},
			map[string]any{"port": 443},
		}}},
		"expected_revision": 7,
	})
	if err != nil {
		t.Fatalf("set udp: %v", err)
	}
	if res["revision"] != int64(8) || res["config_state"] != engine.CandidateStateUnknown {
		t.Fatalf("set response = %+v", res)
	}
	if len(rt.cfg.UDP.Allowlist) != 2 || rt.cfg.UDP.Allowlist[0] != (config.PortRange{From: 6000, To: 6005}) || rt.cfg.UDP.Allowlist[1] != (config.PortRange{From: 443, To: 443}) {
		t.Fatalf("allowlist = %+v", rt.cfg.UDP.Allowlist)
	}

	res, err = svc.Invoke(ctx, "vpnmanager.config", "get", map[string]any{})
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	list := res["settings"].(map[string]any)["udp"].(map[string]any)["allowlist"].([]any)
	if len(list) != 2 {
		t.Fatalf("get allowlist = %+v", list)
	}

	saved := append([]config.PortRange(nil), rt.cfg.UDP.Allowlist...)
	bad := []map[string]any{
		{"udp": "bad"},
		{"udp": map[string]any{"mode": "proxy"}},
		{"udp": map[string]any{"allowlist": "bad"}},
		{"udp": map[string]any{"allowlist": []any{"bad"}}},
		{"udp": map[string]any{"allowlist": []any{map[string]any{"from": 6000}}}},
		{"udp": map[string]any{"allowlist": []any{map[string]any{"from": 6000, "to": 6005, "extra": 1}}}},
		{"udp": map[string]any{"allowlist": []any{map[string]any{"port": 443, "from": 443}}}},
		{"udp": map[string]any{"allowlist": []any{map[string]any{"port": 0}}}},
		{"udp": map[string]any{"allowlist": []any{map[string]any{"from": 6005, "to": 6000}}}},
	}
	for i, patch := range bad {
		if _, err := svc.Invoke(ctx, "vpnmanager.config", "set", map[string]any{
			"patch": map[string]any{"udp": patch["udp"]}, "expected_revision": 8,
		}); err == nil {
			t.Fatalf("bad udp case %d accepted: %+v", i, patch)
		}
	}
	if len(rt.cfg.UDP.Allowlist) != len(saved) || rt.cfg.UDP.Allowlist[0] != saved[0] || rt.cfg.UDP.Allowlist[1] != saved[1] || rt.rev != 8 {
		t.Fatalf("rejected requests changed allowlist: %+v rev=%d", rt.cfg.UDP.Allowlist, rt.rev)
	}
}

func TestConfigSetRejectsBadInputAndConflicts(t *testing.T) {
	rt := &fakeConfigRuntime{cfg: config.Default(), rev: 7}
	svc := newConfigService(rt)
	ctx := context.Background()

	cases := []map[string]any{
		{},
		{"patch": map[string]any{"direct_on_failure": false}},
		{"patch": map[string]any{"direct_on_failure": "false"}, "expected_revision": 7},
		{"patch": map[string]any{"strategy": "leastPing"}, "expected_revision": 7},
		{"patch": map[string]any{"intent": "enabled"}, "expected_revision": 7},
		{"patch": map[string]any{"direct_on_failure": false}, "expected_revision": "7"},
		{"patch": map[string]any{"direct_on_failure": false}, "expected_revision": -1},
	}
	for i, args := range cases {
		if _, err := svc.Invoke(ctx, "vpnmanager.config", "set", args); err == nil {
			t.Fatalf("case %d accepted: %+v", i, args)
		}
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.config", "set", map[string]any{
		"patch": map[string]any{"direct_on_failure": false}, "expected_revision": 6,
	}); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("stale revision = %v, want VM_ERR_CONFLICT", err)
	}
	if !rt.cfg.DirectOnFail || rt.rev != 7 {
		t.Fatalf("rejected requests changed config: %+v rev=%d", rt.cfg, rt.rev)
	}
}
