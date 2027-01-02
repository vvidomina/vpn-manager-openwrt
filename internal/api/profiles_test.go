package api

import (
	"context"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/subscriptions"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

type fakeProfiles struct {
	items       []profiles.Profile
	assignments []profiles.Assignment
	assignErr   error
	saveCalls   int
}

// fakeSelectionRuntime reports one fixed selection view.
type fakeSelectionRuntime struct {
	view       engine.SelectionView
	err        error
	missingGeo []string
}

func (fakeSelectionRuntime) Enable(context.Context, string, string) (xray.Status, error) {
	return xray.Status{}, nil
}
func (fakeSelectionRuntime) Disable(context.Context) error { return nil }
func (fakeSelectionRuntime) Process(context.Context) (xray.Status, error) {
	return xray.Status{}, nil
}
func (fakeSelectionRuntime) Observe(context.Context) engine.ObservatoryView {
	return engine.ObservatoryView{}
}
func (fakeSelectionRuntime) GetStrategy(context.Context) (string, string, string, error) {
	return "", "", "", nil
}
func (f fakeSelectionRuntime) Selection(context.Context) (engine.SelectionView, error) {
	return f.view, f.err
}
func (fakeSelectionRuntime) SetStrategy(context.Context, string) error { return nil }
func (fakeSelectionRuntime) SetOverride(context.Context, string) error { return nil }
func (f fakeSelectionRuntime) MissingGeoAssets(context.Context, string) ([]string, error) {
	return f.missingGeo, nil
}

func (f *fakeProfiles) ListProfiles(context.Context) ([]profiles.Profile, error) {
	return f.items, nil
}

func (f *fakeProfiles) GetProfile(_ context.Context, id string) (profiles.Profile, error) {
	for _, p := range f.items {
		if p.ID == id {
			return p, nil
		}
	}
	return profiles.Profile{}, vmerrors.New(vmerrors.CodeNotFound, "profiles.get", "profile not found")
}

func (f *fakeProfiles) SaveProfile(_ context.Context, p profiles.Profile, rev int) (profiles.Profile, error) {
	f.saveCalls++
	p.Normalize()
	if err := p.Validate(); err != nil {
		return profiles.Profile{}, err
	}
	for i := range f.items {
		if f.items[i].ID == p.ID && p.ID != "" {
			if rev > 0 && f.items[i].Revision != rev {
				return profiles.Profile{}, vmerrors.New(vmerrors.CodeConflict, "profiles.save", "revision conflict")
			}
			p.Revision = f.items[i].Revision + 1
			p.State = profiles.StateSaved
			f.items[i] = p
			return p, nil
		}
	}
	p.ID = "prf_new"
	p.Revision = 1
	p.State = profiles.StateSaved
	f.items = append(f.items, p)
	return p, nil
}

func (f *fakeProfiles) RemoveProfile(_ context.Context, id string) error {
	for i, p := range f.items {
		if p.ID == id {
			f.items = append(f.items[:i], f.items[i+1:]...)
			return nil
		}
	}
	return vmerrors.New(vmerrors.CodeNotFound, "profiles.remove", "profile not found")
}

func (f *fakeProfiles) ListAssignments(context.Context) ([]profiles.Assignment, error) {
	if f.assignErr != nil {
		return nil, f.assignErr
	}
	if f.assignments == nil {
		return []profiles.Assignment{}, nil
	}
	return f.assignments, nil
}

func (f *fakeProfiles) AssignProfile(_ context.Context, serverID, profileID string) error {
	for _, p := range f.items {
		if p.ID == profileID {
			f.assignments = append(f.assignments, profiles.Assignment{ServerID: serverID, ProfileID: profileID})
			return nil
		}
	}
	return vmerrors.New(vmerrors.CodeNotFound, "profiles.assign", "profile not found")
}

func TestProfileAPINormalizedSaveListAndValidate(t *testing.T) {
	svc := New(nil)
	fp := &fakeProfiles{}
	svc.SetProfiles(fp)
	ctx := context.Background()

	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "save", map[string]any{}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("save without profile: %v", err)
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "save", map[string]any{
		"profile": map[string]any{"name": "Legacy", "route_order": []any{"direct", "proxy"}},
	}); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("legacy/unknown fields must be rejected: %v", err)
	}
	saved, err := svc.Invoke(ctx, "vpnmanager.profiles", "save", map[string]any{
		"profile": map[string]any{
			"name": "Work", "mode": "selective", "default_action": "direct",
			"domain_strategy": "AsIs",
			"rules": []any{
				map[string]any{"id": "r1", "action": "proxy", "exact_domains": []any{"local.example"}},
				map[string]any{"id": "r2", "action": "block", "ports": []any{map[string]any{"from": 443, "to": 443}}},
			},
		},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if saved["id"] != "prf_new" || saved["revision"] != int64(1) {
		t.Fatalf("unexpected save result: %+v", saved)
	}
	res, err := svc.Invoke(ctx, "vpnmanager.profiles", "list", map[string]any{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	items, _ := res["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("expected one profile, got %d", len(items))
	}
	got := items[0].(map[string]any)
	if got["mode"] != "selective" || got["default_action"] != "direct" || got["domain_strategy"] != "AsIs" {
		t.Fatalf("normalized fields missing: %+v", got)
	}
	rules := got["rules"].([]any)
	if len(rules) != 2 {
		t.Fatalf("rules missing: %+v", got)
	}
	r0 := rules[0].(map[string]any)
	if r0["action"] != "proxy" || r0["exact_domains"].([]any)[0] != "local.example" {
		t.Fatalf("unexpected rule: %+v", r0)
	}
	if res["references"] == nil || res["active_profile_id"] != "" {
		t.Fatalf("expected references map and empty configured active profile: %+v", res)
	}

	// A required confirmation gates deletion, and an active profile is refused.
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "remove", map[string]any{"id": "prf_new"}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("remove without confirm: %v", err)
	}
	rt := &candidateRuntime{view: candidateView()}
	rt.view.Settings.ActiveProfileID = "prf_new"
	rt.view.ConfirmedSettings.ActiveProfileID = "prf_new"
	svc.SetRuntime(rt)
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "remove", map[string]any{"id": "prf_new", "confirm": true}); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("active profile removal must be refused: %v", err)
	}
	rt.view.Settings.ActiveProfileID = ""
	rt.view.ConfirmedSettings.ActiveProfileID = ""
	fp.items[0].State = profiles.StateSaved
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "remove", map[string]any{"id": "prf_new", "confirm": true}); err != nil {
		t.Fatalf("remove unused profile: %v", err)
	}
}

func TestProfileAPIStateUsesRuntimeEvidenceAndActiveSettings(t *testing.T) {
	ctx := context.Background()
	p := profiles.Profile{ID: "prf_a", Name: "A", Mode: profiles.ModeSelective, DefaultAction: profiles.ActionDirect,
		DomainStrategy: profiles.StrategyAsIs, Revision: 2, State: profiles.StateSaved, Rules: []profiles.Rule{}}
	fp := &fakeProfiles{items: []profiles.Profile{p}}
	svc := New(nil)
	svc.SetProfiles(fp)
	rt := &candidateRuntime{view: candidateView()}
	rt.view.Settings.ActiveProfileID = "prf_a"
	rt.view.ConfirmedSettings.ActiveProfileID = "prf_a"
	rt.fakeSelectionRuntime.view = engine.SelectionView{
		ApplicationState: engine.ApplicationApplied,
		Applied:          &engine.AppliedView{ProfileID: "prf_a"},
	}
	svc.SetRuntime(rt)
	res, err := svc.Invoke(ctx, "vpnmanager.profiles", "list", map[string]any{})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if res["active_profile_id"] != "prf_a" || res["applied_profile_id"] != "prf_a" {
		t.Fatalf("active/applied profile IDs wrong: %+v", res)
	}
	got := res["items"].([]any)[0].(map[string]any)
	if got["state"] != profiles.StateApplied {
		t.Fatalf("expected applied state from runtime evidence, got %v", got["state"])
	}

	rt.fakeSelectionRuntime.view.ApplicationState = engine.ApplicationPending
	res, _ = svc.Invoke(ctx, "vpnmanager.profiles", "list", map[string]any{})
	if got := res["items"].([]any)[0].(map[string]any); got["state"] != profiles.StatePendingReconnect {
		t.Fatalf("expected pending_reconnect state, got %v", got["state"])
	}
}

func TestProfileAPIAssignRejectsRestrictedMismatch(t *testing.T) {
	svc := New(nil)
	fp := &fakeProfiles{items: []profiles.Profile{profiles.DefaultProfile(), profiles.RestrictedProfile()}}
	svc.SetProfiles(fp)
	svc.SetFeatures(&fakeFeatures{servers: []subscriptions.Server{
		{ID: "srv_1", Restricted: false},
		{ID: "srv_r", Restricted: true},
	}})
	ctx := context.Background()
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "assign", map[string]any{
		"server_id": "srv_1", "profile_id": "prf_restricted",
	}); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("expected restricted mismatch refusal, got %v", err)
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "assign", map[string]any{
		"server_id": "srv_r", "profile_id": "prf_restricted",
	}); err != nil {
		t.Fatalf("restricted assignment: %v", err)
	}
}
