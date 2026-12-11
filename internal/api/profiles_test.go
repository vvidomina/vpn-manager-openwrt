package api

import (
	"context"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

type fakeProfiles struct {
	items []profiles.Profile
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
	return []profiles.Assignment{}, nil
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

func TestProfileAPIUnavailable(t *testing.T) {
	svc := New(nil)
	if _, err := svc.Invoke(context.Background(), "vpnmanager.profiles", "list", map[string]any{}); !vmerrors.Is(err, vmerrors.CodeUnsupported) {
		t.Fatalf("expected unsupported without profiles: %v", err)
	}
}
