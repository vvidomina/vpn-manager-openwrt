package engine

import (
	"context"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func TestConfigGetAndSaveDirectOnFailure(t *testing.T) {
	h := newHarness(t, server("srv_1", false))
	ctx := context.Background()
	view, err := h.engine.GetConfig(ctx)
	if err != nil {
		t.Fatalf("GetConfig: %v", err)
	}
	if !view.Settings.DirectOnFail || view.ConfigState != CandidateStateUnknown || view.CandidateState != CandidateStateUnknown {
		t.Fatalf("initial config = %+v, want direct_on_failure=true and unknown candidate state", view)
	}
	cfg := view.Settings
	cfg.DirectOnFail = false
	saved, err := h.engine.SaveConfig(ctx, cfg, view.Revision)
	if err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	if saved.Revision == view.Revision {
		t.Fatal("revision did not change after a successful save")
	}
	back, err := h.engine.loadSettings()
	if err != nil {
		t.Fatalf("loadSettings: %v", err)
	}
	if back.DirectOnFail {
		t.Fatal("direct_on_failure=false was not persisted")
	}
	if _, err := h.engine.SaveConfig(ctx, cfg, view.Revision); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("stale expected_revision: got %v, want VM_ERR_CONFLICT", err)
	}
	back, _ = h.engine.loadSettings()
	if back.DirectOnFail {
		t.Fatal("a rejected save modified settings")
	}
}

func TestConfigSaveDoesNotRestartRunningChild(t *testing.T) {
	h := newHarness(t, server("srv_1", false))
	p := customProfile(t, h, "Main")
	ctx := context.Background()
	if err := h.mgrs.Assign(ctx, "srv_1", p.ID); err != nil {
		t.Fatalf("Assign: %v", err)
	}
	if _, err := h.engine.Enable(ctx, "", p.ID); err != nil {
		t.Fatalf("Enable: %v", err)
	}
	view, err := h.engine.GetConfig(ctx)
	if err != nil {
		t.Fatalf("GetConfig: %v", err)
	}
	if view.Runtime.ApplicationState != ApplicationApplied {
		t.Fatalf("running state = %q, want Applied", view.Runtime.ApplicationState)
	}
	if view.ConfigState != view.CandidateState {
		t.Fatalf("config_state = %q, want candidate_state %q", view.ConfigState, view.CandidateState)
	}
	cfg := view.Settings
	cfg.DirectOnFail = false
	saved, err := h.engine.SaveConfig(ctx, cfg, view.Revision)
	if err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	if saved.ConfigState != "PendingReconnect" {
		t.Fatalf("SaveConfig state = %q, want PendingReconnect", saved.ConfigState)
	}
	after, err := h.engine.GetConfig(ctx)
	if err != nil {
		t.Fatalf("GetConfig after save: %v", err)
	}
	if after.Runtime.ApplicationState != ApplicationPending {
		t.Fatalf("runtime application state = %q, want PendingReconnect", after.Runtime.ApplicationState)
	}
	if after.ConfigState != after.CandidateState {
		t.Fatalf("config_state = %q, want candidate_state %q", after.ConfigState, after.CandidateState)
	}
	if h.runner.started != 1 || !h.runner.running {
		t.Fatalf("SaveConfig touched the running child: started=%d running=%v", h.runner.started, h.runner.running)
	}
	if !h.runner.lastInput.DirectOnFailure {
		t.Fatal("running input changed to direct_on_failure=false without a reconnect")
	}
}

func TestConfigRevisionStableForSameDocument(t *testing.T) {
	cfg := config.Default()
	a, err := ConfigRevision(cfg)
	if err != nil {
		t.Fatal(err)
	}
	b, err := ConfigRevision(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if a != b {
		t.Fatalf("revision is not stable: %d != %d", a, b)
	}
	cfg.DirectOnFail = false
	c, err := ConfigRevision(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if a == c {
		t.Fatal("changing direct_on_failure did not change the revision")
	}
}
