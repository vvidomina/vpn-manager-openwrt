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
	return engine.ConfigView{Revision: f.rev, Settings: f.cfg, ConfigState: "Saved"}, nil
}

func (f *fakeConfigRuntime) SaveConfig(_ context.Context, cfg config.Config, expected int64) (engine.ConfigView, error) {
	if expected != f.rev {
		return engine.ConfigView{}, vmerrors.New(vmerrors.CodeConflict, "engine.config", "revision conflict")
	}
	if err := cfg.Validate(); err != nil {
		return engine.ConfigView{}, err
	}
	f.cfg = cfg
	f.rev++
	return engine.ConfigView{Revision: f.rev, Settings: cfg, ConfigState: "Saved"}, nil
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
	if res["revision"] != int64(8) || res["config_state"] != "Saved" {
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

func TestConfigSetRejectsBadInputAndConflicts(t *testing.T) {
	rt := &fakeConfigRuntime{cfg: config.Default(), rev: 7}
	svc := newConfigService(rt)
	ctx := context.Background()

	cases := []map[string]any{
		{},
		{"patch": map[string]any{"direct_on_failure": false}},
		{"patch": map[string]any{"direct_on_failure": "false"}, "expected_revision": 7},
		{"patch": map[string]any{"strategy": "leastPing"}, "expected_revision": 7},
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
