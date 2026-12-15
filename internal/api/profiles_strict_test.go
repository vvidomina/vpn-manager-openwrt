package api

import (
	"bytes"
	"context"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func validProfilePayload() map[string]any {
	return map[string]any{
		"name":            "Work",
		"route_order":     []any{"direct", "proxy"},
		"domain_strategy": "IPIfNonMatch",
		"global_proxy":    true,
		"lists": map[string]any{
			"direct": []any{map[string]any{"type": "domain", "value": "local.example"}},
			"proxy":  []any{},
		},
	}
}

func realProfileService(t *testing.T) (*Service, *profiles.Manager, *storage.Store) {
	t.Helper()
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatalf("storage.New: %v", err)
	}
	if err := store.EnsureRoot(storage.DirMode); err != nil {
		t.Fatalf("EnsureRoot: %v", err)
	}
	mgr, err := profiles.New(profiles.Options{Store: store})
	if err != nil {
		t.Fatalf("profiles.New: %v", err)
	}
	if err := mgr.Start(context.Background()); err != nil {
		t.Fatalf("profiles.Start: %v", err)
	}
	svc := New(nil)
	svc.SetProfiles(NewProfileFeatures(mgr))
	return svc, mgr, store
}

func TestProfileSaveRejectsMissingWrongTypedAndInvalidFields(t *testing.T) {
	svc, mgr, store := realProfileService(t)
	ctx := context.Background()
	svc.SetRuntime(fakeSelectionRuntime{})

	// Create one valid profile that must stay untouched by later invalid calls.
	created, err := mgr.Save(ctx, profiles.Profile{
		Name: "Existing", RouteOrder: []string{"direct", "proxy"},
		DomainStrategy: profiles.StrategyIPIfNonMac, GlobalProxy: true,
		Lists: profiles.Lists{Direct: []profiles.Rule{}, Proxy: []profiles.Rule{}},
	}, 0)
	if err != nil {
		t.Fatalf("seed profile: %v", err)
	}
	if err := mgr.Assign(ctx, "srv_1", created.ID); err != nil {
		t.Fatalf("seed assignment: %v", err)
	}
	beforeBytes, err := store.Read(profiles.ProfilesFile)
	if err != nil {
		t.Fatalf("read profiles: %v", err)
	}
	beforeAssignments, err := store.Read(profiles.AssignmentsFile)
	if err != nil {
		t.Fatalf("read assignments: %v", err)
	}

	cases := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{"missing global_proxy", func(p map[string]any) { delete(p, "global_proxy") }},
		{"global_proxy as string", func(p map[string]any) { p["global_proxy"] = "true" }},
		{"global_proxy as number", func(p map[string]any) { p["global_proxy"] = float64(1) }},
		{"missing route_order", func(p map[string]any) { delete(p, "route_order") }},
		{"route_order not array", func(p map[string]any) { p["route_order"] = "direct,proxy" }},
		{"route_order wrong element type", func(p map[string]any) { p["route_order"] = []any{"direct", float64(2)} }},
		{"route_order wrong length", func(p map[string]any) { p["route_order"] = []any{"direct"} }},
		{"route_order unknown entry", func(p map[string]any) { p["route_order"] = []any{"direct", "block"} }},
		{"route_order duplicate", func(p map[string]any) { p["route_order"] = []any{"direct", "direct"} }},
		{"missing domain_strategy", func(p map[string]any) { delete(p, "domain_strategy") }},
		{"domain_strategy wrong type", func(p map[string]any) { p["domain_strategy"] = float64(1) }},
		{"domain_strategy unknown enum", func(p map[string]any) { p["domain_strategy"] = "Bogus" }},
		{"missing name", func(p map[string]any) { delete(p, "name") }},
		{"name wrong type", func(p map[string]any) { p["name"] = float64(3) }},
		{"id wrong type", func(p map[string]any) { p["id"] = float64(7) }},
		{"missing lists", func(p map[string]any) { delete(p, "lists") }},
		{"lists wrong type", func(p map[string]any) { p["lists"] = "oops" }},
		{"missing lists.direct", func(p map[string]any) {
			p["lists"] = map[string]any{"proxy": []any{}}
		}},
		{"missing lists.proxy", func(p map[string]any) {
			p["lists"] = map[string]any{"direct": []any{}}
		}},
		{"list not array", func(p map[string]any) {
			p["lists"] = map[string]any{"direct": "oops", "proxy": []any{}}
		}},
		{"list null", func(p map[string]any) {
			p["lists"] = map[string]any{"direct": nil, "proxy": []any{}}
		}},
		{"list element not object", func(p map[string]any) {
			p["lists"] = map[string]any{"direct": []any{"domain:example.org"}, "proxy": []any{}}
		}},
		{"rule missing type", func(p map[string]any) {
			p["lists"] = map[string]any{"direct": []any{map[string]any{"value": "example.org"}}, "proxy": []any{}}
		}},
		{"rule wrong type type", func(p map[string]any) {
			p["lists"] = map[string]any{"direct": []any{map[string]any{"type": float64(1), "value": "example.org"}}, "proxy": []any{}}
		}},
		{"rule missing value", func(p map[string]any) {
			p["lists"] = map[string]any{"direct": []any{map[string]any{"type": "domain"}}, "proxy": []any{}}
		}},
		{"rule value wrong type", func(p map[string]any) {
			p["lists"] = map[string]any{"direct": []any{map[string]any{"type": "domain", "value": float64(1)}}, "proxy": []any{}}
		}},
		{"rule unknown enum", func(p map[string]any) {
			p["lists"] = map[string]any{"direct": []any{map[string]any{"type": "regex", "value": ".*"}}, "proxy": []any{}}
		}},
		{"rule invalid domain value", func(p map[string]any) {
			p["lists"] = map[string]any{"direct": []any{map[string]any{"type": "domain", "value": "bad domain"}}, "proxy": []any{}}
		}},
		{"port rule missing port", func(p map[string]any) {
			p["lists"] = map[string]any{"direct": []any{map[string]any{"type": "port", "value": "443"}}, "proxy": []any{}}
		}},
		{"port rule string port", func(p map[string]any) {
			p["lists"] = map[string]any{"direct": []any{map[string]any{"type": "port", "value": "443", "port": "443"}}, "proxy": []any{}}
		}},
		{"port rule fractional port", func(p map[string]any) {
			p["lists"] = map[string]any{"direct": []any{map[string]any{"type": "port", "value": "443", "port": 443.5}}, "proxy": []any{}}
		}},
		{"port rule out of range", func(p map[string]any) {
			p["lists"] = map[string]any{"direct": []any{map[string]any{"type": "port", "value": "70000", "port": float64(70000)}}, "proxy": []any{}}
		}},
		{"domain rule with port", func(p map[string]any) {
			p["lists"] = map[string]any{"direct": []any{map[string]any{"type": "domain", "value": "example.org", "port": float64(443)}}, "proxy": []any{}}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payload := validProfilePayload()
			tc.mutate(payload)
			_, err := svc.Invoke(ctx, "vpnmanager.profiles", "save", map[string]any{"profile": payload})
			if !vmerrors.Is(err, vmerrors.CodeValidation) {
				t.Fatalf("save = %v, want VM_ERR_VALIDATION", err)
			}
			afterBytes, readErr := store.Read(profiles.ProfilesFile)
			if readErr != nil {
				t.Fatalf("read profiles after invalid save: %v", readErr)
			}
			if !bytes.Equal(beforeBytes, afterBytes) {
				t.Fatal("invalid save changed persistent profiles.json")
			}
			afterAssignments, readErr := store.Read(profiles.AssignmentsFile)
			if readErr != nil {
				t.Fatalf("read assignments after invalid save: %v", readErr)
			}
			if !bytes.Equal(beforeAssignments, afterAssignments) {
				t.Fatal("invalid save changed persistent assignments.json")
			}
		})
	}

	// An invalid update of an existing profile must leave it unchanged.
	payload := validProfilePayload()
	payload["id"] = created.ID
	payload["name"] = "Changed"
	delete(payload, "global_proxy")
	_, err = svc.Invoke(ctx, "vpnmanager.profiles", "save", map[string]any{
		"profile": payload, "expected_revision": created.Revision,
	})
	if !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("invalid update = %v, want VM_ERR_VALIDATION", err)
	}
	got, err := mgr.Get(ctx, created.ID)
	if err != nil || got.Name != "Existing" || got.Revision != created.Revision || got.GlobalProxy != true {
		t.Fatalf("existing profile changed after invalid update: %+v, %v", got, err)
	}
}

func TestProfileSaveExpectedRevisionTypeAndAtomicUpdate(t *testing.T) {
	svc, mgr, store := realProfileService(t)
	ctx := context.Background()
	svc.SetRuntime(fakeSelectionRuntime{})
	res, err := svc.Invoke(ctx, "vpnmanager.profiles", "save", map[string]any{
		"profile": validProfilePayload(),
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	id := res["id"].(string)
	before, _ := store.Read(profiles.ProfilesFile)
	for _, bad := range []any{"1", float64(1.5), true, nil} {
		_, err := svc.Invoke(ctx, "vpnmanager.profiles", "save", map[string]any{
			"profile": validProfilePayload(), "id": id, "expected_revision": bad,
		})
		if !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
			t.Fatalf("expected_revision %#v = %v, want VM_ERR_INVALID_ARGUMENT", bad, err)
		}
	}
	after, _ := store.Read(profiles.ProfilesFile)
	if !bytes.Equal(before, after) {
		t.Fatal("wrong-typed expected_revision modified persistent state")
	}
	payload := validProfilePayload()
	payload["id"] = id
	payload["name"] = "Updated"
	res, err = svc.Invoke(ctx, "vpnmanager.profiles", "save", map[string]any{
		"profile": payload, "expected_revision": float64(1),
	})
	if err != nil {
		t.Fatalf("valid update: %v", err)
	}
	if res["revision"].(int64) != 2 {
		t.Fatalf("revision = %v, want 2", res["revision"])
	}
	got, err := mgr.Get(ctx, id)
	if err != nil || got.Name != "Updated" || got.Revision != 2 {
		t.Fatalf("updated profile = %+v, %v", got, err)
	}
}

func TestProfileSaveValidExplicitDefaultsAndRoundTrip(t *testing.T) {
	svc, mgr, _ := realProfileService(t)
	ctx := context.Background()
	svc.SetRuntime(fakeSelectionRuntime{})
	payload := map[string]any{
		"name":            "Explicit",
		"route_order":     []any{"proxy", "direct"},
		"domain_strategy": "AsIs",
		"global_proxy":    false,
		"lists": map[string]any{
			"direct": []any{map[string]any{"type": "suffix", "value": ".example.org"}},
			"proxy": []any{
				map[string]any{"type": "domain", "value": "example.net"},
				map[string]any{"type": "port", "value": "443", "port": float64(443)},
			},
		},
	}
	res, err := svc.Invoke(ctx, "vpnmanager.profiles", "save", map[string]any{"profile": payload})
	if err != nil {
		t.Fatalf("save explicit profile: %v", err)
	}
	id := res["id"].(string)
	got, err := mgr.Get(ctx, id)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "Explicit" || got.GlobalProxy || got.DomainStrategy != "AsIs" ||
		len(got.RouteOrder) != 2 || got.RouteOrder[0] != "proxy" ||
		len(got.Lists.Proxy) != 2 || got.Lists.Proxy[1].Port != 443 ||
		got.Lists.Proxy[1].Value != "443" || len(got.Lists.Direct) != 1 ||
		got.Lists.Direct[0].Type != profiles.RuleSuffix {
		t.Fatalf("round-trip profile mismatch: %+v", got)
	}
	getRes, err := svc.Invoke(ctx, "vpnmanager.profiles", "get", map[string]any{"id": id})
	if err != nil {
		t.Fatalf("get RPC: %v", err)
	}
	pm := getRes["profile"].(map[string]any)
	if pm["global_proxy"] != false || pm["domain_strategy"] != "AsIs" {
		t.Fatalf("RPC profile mismatch: %+v", pm)
	}
	lists := pm["lists"].(map[string]any)
	proxy := lists["proxy"].([]any)
	portRule := proxy[1].(map[string]any)
	if portRule["port"].(int64) != 443 || portRule["value"] != "443" {
		t.Fatalf("port rule round-trip mismatch: %+v", portRule)
	}
}

func TestProfileRPCProtectsDefaultFromDeletion(t *testing.T) {
	svc, mgr, _ := realProfileService(t)
	ctx := context.Background()
	svc.SetRuntime(fakeSelectionRuntime{})

	for _, id := range []string{"prf_default", "prf_restricted"} {
		_, err := svc.Invoke(ctx, "vpnmanager.profiles", "remove", map[string]any{
			"id": id, "confirm": true,
		})
		if !vmerrors.Is(err, vmerrors.CodeForbidden) {
			t.Fatalf("remove %s = %v, want VM_ERR_FORBIDDEN", id, err)
		}
		if _, err := mgr.Get(ctx, id); err != nil {
			t.Fatalf("%s disappeared after refused removal: %v", id, err)
		}
	}
	// Default remains editable through the same RPC path.
	payload := map[string]any{
		"id":              "prf_default",
		"name":            "Default",
		"route_order":     []any{"direct", "proxy"},
		"domain_strategy": "IPIfNonMatch",
		"global_proxy":    true,
		"lists": map[string]any{
			"direct": []any{map[string]any{"type": "domain", "value": "local.example"}},
			"proxy":  []any{},
		},
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "save", map[string]any{
		"profile": payload, "expected_revision": 1,
	}); err != nil {
		t.Fatalf("edit default via RPC: %v", err)
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "remove", map[string]any{
		"id": "prf_default", "confirm": true,
	}); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("remove edited default = %v, want VM_ERR_FORBIDDEN", err)
	}
}
