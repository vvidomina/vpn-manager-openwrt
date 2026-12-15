package api

import (
	"context"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

type fakeProfiles struct {
	items       []profiles.Profile
	assignments []profiles.Assignment
	assignErr   error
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

func (f *fakeProfiles) ListProfiles(ctx context.Context) ([]profiles.Profile, error) {
	return f.items, nil
}

func (f *fakeProfiles) GetProfile(ctx context.Context, id string) (profiles.Profile, error) {
	for _, p := range f.items {
		if p.ID == id {
			return p, nil
		}
	}
	return profiles.Profile{}, vmerrors.New(vmerrors.CodeNotFound, "profiles.get", "profile not found")
}

func (f *fakeProfiles) SaveProfile(ctx context.Context, p profiles.Profile, rev int) (profiles.Profile, error) {
	if err := p.Validate(); err != nil {
		return profiles.Profile{}, err
	}
	p.ID = "prf_new"
	p.Revision = 1
	f.items = append(f.items, p)
	return p, nil
}

func (f *fakeProfiles) RemoveProfile(ctx context.Context, id string) error {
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

func (f *fakeProfiles) AssignProfile(ctx context.Context, serverID, profileID string) error {
	for _, p := range f.items {
		if p.ID == profileID {
			return nil
		}
	}
	return vmerrors.New(vmerrors.CodeNotFound, "profiles.assign", "profile not found")
}

func TestProfileAPI(t *testing.T) {
	svc := New(nil)
	svc.SetProfiles(&fakeProfiles{})
	ctx := context.Background()

	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "save", map[string]any{}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("save without profile: %v", err)
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "save", map[string]any{
		"profile": map[string]any{
			"name":            "Work",
			"route_order":     []any{"proxy", "direct"},
			"domain_strategy": "AsIs",
			"global_proxy":    true,
			"lists": map[string]any{
				"direct": []any{map[string]any{"type": "domain", "value": "local.example"}},
				"proxy":  []any{},
			},
		},
	}); err != nil {
		t.Fatalf("save: %v", err)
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
	if got["route_order"].([]any)[0] != "proxy" || got["domain_strategy"] != "AsIs" {
		t.Fatalf("unexpected profile shape: %+v", got)
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "get", map[string]any{"id": "prf_missing"}); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("get missing: %v", err)
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "remove", map[string]any{"id": "prf_new"}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("remove without confirm: %v", err)
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "assign", map[string]any{"server_id": "srv_1"}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("assign without profile: %v", err)
	}
}

func TestProfileListAssignmentsAndReadErrors(t *testing.T) {
	svc := New(nil)
	fp := &fakeProfiles{assignments: []profiles.Assignment{{ServerID: "srv_1", ProfileID: "prf_default"}}}
	svc.SetProfiles(fp)
	ctx := context.Background()

	res, err := svc.Invoke(ctx, "vpnmanager.profiles", "list", map[string]any{})
	if err != nil {
		t.Fatalf("list with assignments: %v", err)
	}
	list, _ := res["assignments"].([]any)
	if len(list) != 1 {
		t.Fatalf("expected the saved assignment, got %+v", res["assignments"])
	}
	first := list[0].(map[string]any)
	if first["server_id"] != "srv_1" || first["profile_id"] != "prf_default" {
		t.Fatalf("unexpected assignment shape: %+v", first)
	}

	// A successfully read empty set stays an empty array.
	fp.assignments = nil
	res, err = svc.Invoke(ctx, "vpnmanager.profiles", "list", map[string]any{})
	if err != nil {
		t.Fatalf("list without assignments: %v", err)
	}
	if list, ok := res["assignments"].([]any); !ok || len(list) != 0 {
		t.Fatalf("an empty stored set must be an empty array: %+v", res["assignments"])
	}

	// A storage failure is propagated and does not expose paths or detail.
	fp.assignErr = vmerrors.New(vmerrors.CodeStorage, "profiles.assignments.load",
		"storage.read: /etc/vpnmanager/assignments.json: permission denied")
	_, err = svc.Invoke(ctx, "vpnmanager.profiles", "list", map[string]any{})
	if !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("a failed assignment read must be a storage error, got %v", err)
	}
	msg := err.Error()
	if strings.Contains(msg, "/etc/") || strings.Contains(msg, "permission denied") {
		t.Fatalf("the public error leaks storage detail: %q", msg)
	}
}

func TestProfileListStateFollowsTheRunningConfiguration(t *testing.T) {
	svc := New(nil)
	fp := &fakeProfiles{items: []profiles.Profile{{
		ID: "prf_default", Name: "Default", RouteOrder: []string{"direct", "proxy"},
		DomainStrategy: profiles.StrategyIPIfNonMac, Revision: 1, State: profiles.StateSaved,
	}}}
	svc.SetProfiles(fp)
	ctx := context.Background()

	profileState := func() string {
		t.Helper()
		res, err := svc.Invoke(ctx, "vpnmanager.profiles", "list", map[string]any{})
		if err != nil {
			t.Fatalf("list: %v", err)
		}
		items, _ := res["items"].([]any)
		if len(items) != 1 {
			t.Fatalf("expected one profile, got %d", len(items))
		}
		return items[0].(map[string]any)["state"].(string)
	}

	// Without an engine view no applied state is claimed.
	if got := profileState(); got != profiles.StateSaved {
		t.Fatalf("a saved profile must not be presented as applied, got %q", got)
	}

	// A profile that needs a missing geo asset is presented as invalid, not
	// as saved and usable.
	svc.SetRuntime(fakeSelectionRuntime{missingGeo: []string{"geosite.dat"}})
	if got := profileState(); got != profiles.StateInvalid {
		t.Fatalf("a profile with a missing geo asset must be invalid, got %q", got)
	}

	svc.SetRuntime(fakeSelectionRuntime{view: engine.SelectionView{
		ApplicationState: engine.ApplicationApplied,
		Applied:          &engine.AppliedView{ProfileID: "prf_default"},
	}})
	if got := profileState(); got != profiles.StateApplied {
		t.Fatalf("a confirmed running profile must be applied, got %q", got)
	}

	svc.SetRuntime(fakeSelectionRuntime{view: engine.SelectionView{
		ApplicationState: engine.ApplicationPending, PendingReconnect: true,
		Applied: &engine.AppliedView{ProfileID: "prf_default"},
	}})
	if got := profileState(); got != profiles.StatePendingReconnect {
		t.Fatalf("an edited running profile must be pending, got %q", got)
	}

	// A persisted "applied" state is not trusted after a restart.
	fp.items[0].State = profiles.StateApplied
	svc.SetRuntime(fakeSelectionRuntime{view: engine.SelectionView{ApplicationState: engine.ApplicationUnknown}})
	if got := profileState(); got != profiles.StateSaved {
		t.Fatalf("an unconfirmed applied state must be downgraded, got %q", got)
	}
}

func TestProfileAPIUnavailable(t *testing.T) {
	svc := New(nil)
	if _, err := svc.Invoke(context.Background(), "vpnmanager.profiles", "list", map[string]any{}); !vmerrors.Is(err, vmerrors.CodeUnsupported) {
		t.Fatalf("expected unsupported without profiles: %v", err)
	}
}
