package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/geodata"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func realProfileService(t *testing.T) (*Service, *profiles.Manager, *storage.Store, *geodata.Library) {
	t.Helper()
	store, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatalf("storage.New: %v", err)
	}
	if err := store.EnsureRoot(storage.DirMode); err != nil {
		t.Fatalf("EnsureRoot: %v", err)
	}
	lib, err := geodata.New(geodata.Options{Store: store, Root: store.Root(),
		AssetsDir: store.Root() + "/geodata", SeedEmbedded: true})
	if err != nil {
		t.Fatalf("geodata.New: %v", err)
	}
	if err := lib.Start(context.Background()); err != nil {
		t.Fatalf("geodata.Start: %v", err)
	}
	mgr, err := profiles.New(profiles.Options{Store: store})
	if err != nil {
		t.Fatalf("profiles.New: %v", err)
	}
	mgr.SetValidator(lib.ValidateProfileReferencesForSave)
	if err := mgr.Start(context.Background()); err != nil {
		t.Fatalf("profiles.Start: %v", err)
	}
	svc := New(nil)
	svc.SetProfiles(NewProfileFeatures(mgr))
	svc.SetGeoData(lib)
	svc.SetRuntime(fakeSelectionRuntime{})
	return svc, mgr, store, lib
}

func TestProfileSaveRejectsWrongTypedUnknownAndInvalidFields(t *testing.T) {
	svc, mgr, store, _ := realProfileService(t)
	ctx := context.Background()
	created, err := mgr.Save(ctx, profiles.Profile{Name: "Existing", Mode: profiles.ModeSelective,
		DefaultAction: profiles.ActionDirect, DomainStrategy: profiles.StrategyIPIfNonMac,
		Rules: []profiles.Rule{{ID: "r1", Action: profiles.ActionProxy, ExactDomains: []string{"ok.example"}}}}, 0)
	if err != nil {
		t.Fatalf("seed profile: %v", err)
	}
	beforeBytes, _ := store.Read(profiles.ProfilesFile)
	beforeAssignments, _ := store.Read(profiles.AssignmentsFile)

	base := func() map[string]any {
		return map[string]any{
			"name": "Work", "mode": "selective", "default_action": "direct", "domain_strategy": "IPIfNonMatch",
			"rules": []any{map[string]any{"id": "r1", "action": "proxy", "exact_domains": []any{"local.example"}}},
		}
	}
	cases := []struct {
		name   string
		mutate func(map[string]any)
		want   vmerrors.Code
	}{
		{"missing name", func(p map[string]any) { delete(p, "name") }, vmerrors.CodeValidation},
		{"name wrong type", func(p map[string]any) { p["name"] = float64(3) }, ""},
		{"id wrong type", func(p map[string]any) { p["id"] = float64(7) }, ""},
		{"missing mode", func(p map[string]any) { delete(p, "mode") }, vmerrors.CodeValidation},
		{"unknown mode", func(p map[string]any) { p["mode"] = "smart" }, vmerrors.CodeValidation},
		{"missing default_action", func(p map[string]any) { delete(p, "default_action") }, vmerrors.CodeValidation},
		{"default action block", func(p map[string]any) { p["default_action"] = "block" }, vmerrors.CodeValidation},
		{"global_proxy with direct default", func(p map[string]any) {
			p["mode"], p["default_action"] = "global_proxy", "direct"
		}, vmerrors.CodeValidation},
		{"missing domain_strategy", func(p map[string]any) { delete(p, "domain_strategy") }, vmerrors.CodeValidation},
		{"domain_strategy unknown", func(p map[string]any) { p["domain_strategy"] = "Bogus" }, vmerrors.CodeValidation},
		{"legacy route_order", func(p map[string]any) { p["route_order"] = []any{"proxy", "direct"} }, vmerrors.CodeValidation},
		{"legacy global_proxy field", func(p map[string]any) { p["global_proxy"] = true }, vmerrors.CodeValidation},
		{"rules not array", func(p map[string]any) { p["rules"] = "oops" }, ""},
		{"rule not object", func(p map[string]any) { p["rules"] = []any{"x"} }, ""},
		{"rule unknown field", func(p map[string]any) {
			p["rules"] = []any{map[string]any{"id": "r1", "action": "proxy", "value": "x.example"}}
		}, vmerrors.CodeValidation},
		{"rule missing action", func(p map[string]any) {
			p["rules"] = []any{map[string]any{"id": "r1", "exact_domains": []any{"x.example"}}}
		}, vmerrors.CodeValidation},
		{"rule no matcher", func(p map[string]any) {
			p["rules"] = []any{map[string]any{"id": "r1", "action": "proxy"}}
		}, vmerrors.CodeValidation},
		{"rule ipv6", func(p map[string]any) {
			p["rules"] = []any{map[string]any{"id": "r1", "action": "proxy", "ips": []any{"2001:db8::1"}}}
		}, vmerrors.CodeValidation},
		{"rule bad port", func(p map[string]any) {
			p["rules"] = []any{map[string]any{"id": "r1", "action": "proxy", "ports": []any{map[string]any{"from": 10, "to": 1}}}}
		}, vmerrors.CodeValidation},
		{"duplicate rule ids", func(p map[string]any) {
			p["rules"] = []any{
				map[string]any{"id": "dup", "action": "proxy", "exact_domains": []any{"a.example"}},
				map[string]any{"id": "dup", "action": "direct", "exact_domains": []any{"b.example"}},
			}
		}, vmerrors.CodeValidation},
	}
	for _, tc := range cases {
		payload := base()
		tc.mutate(payload)
		_, err := svc.Invoke(ctx, "vpnmanager.profiles", "save", map[string]any{"profile": payload})
		if err == nil {
			t.Fatalf("%s: invalid payload accepted", tc.name)
		}
		if tc.want != "" && !vmerrors.Is(err, tc.want) {
			t.Fatalf("%s: code = %v, want %s", tc.name, err, tc.want)
		}
	}
	afterBytes, _ := store.Read(profiles.ProfilesFile)
	afterAssignments, _ := store.Read(profiles.AssignmentsFile)
	if string(beforeBytes) != string(afterBytes) || string(beforeAssignments) != string(afterAssignments) {
		t.Fatal("invalid saves modified stored profiles or assignments")
	}

	// Revision checking and the protected profile are enforced by the real manager.
	payload := base()
	badRevs := []any{"x", float64(1.5), float64(-1)}
	for _, rev := range badRevs {
		if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "save", map[string]any{
			"profile": payload, "id": created.ID, "expected_revision": rev,
		}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
			t.Fatalf("expected_revision %v: got %v", rev, err)
		}
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "save", map[string]any{
		"profile": payload, "expected_revision": 99,
	}); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("stale expected_revision must conflict: %v", err)
	}
	protected := base()
	protected["id"] = "prf_restricted"
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "save", map[string]any{"profile": protected}); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("restricted profile save must be forbidden: %v", err)
	}
}

func happLink(t *testing.T, payload map[string]any) string {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal HAPP payload: %v", err)
	}
	return "happ://routing/onadd/" + base64.StdEncoding.EncodeToString(body)
}

func reportText(report map[string]any) string {
	body, _ := json.Marshal(report)
	return string(body)
}

func TestHAPPImportConfirmationDiagnosticsAndSourceRegistration(t *testing.T) {
	svc, mgr, _, _ := realProfileService(t)
	ctx := context.Background()
	link := happLink(t, map[string]any{
		"Name": "Imported", "GlobalProxy": "false", "RouteOrder": "proxy-direct-block",
		"DomainStrategy": "AsIs",
		"DirectSites":    []any{"full:direct.example"},
		"DirectIp":       []any{"geoip:private"},
		"ProxySites":     []any{"domain:example.org", "geosite:youtube"},
		"ProxyIp":        []any{"203.0.113.0/24"},
		"BlockSites":     []any{"full:ads.example"},
		"BlockIp":        []any{"geoip:cn"},
		"Geoipurl":       "https://github.com/hydraponique/roscomvpn-geoip/raw/main/geoip.dat",
		"Geositeurl":     "https://thirdparty.example/geosite.dat",
		"RemoteDNSIP":    "1.1.1.1",
		"RemoteDNSType":  "DoH",
		"FakeDNS":        true,
		"UseChunkFiles":  true,
		"rules":          []any{map[string]any{"clash": "unsupported"}},
	})

	preview, err := svc.Invoke(ctx, "vpnmanager.profiles", "happ_preview", map[string]any{"link": link})
	if err != nil {
		t.Fatalf("happ_preview: %v", err)
	}
	if preview["needs_url_confirmation"] != true || preview["needs_route_order"] != false {
		t.Fatalf("unexpected preview flags: %+v", preview)
	}
	report := preview["report"].(map[string]any)
	text := reportText(report)
	for _, want := range []string{"RemoteDNSIP", "RemoteDNSType", "FakeDNS", "UseChunkFiles", "deferred_phase7", "permanently unsupported"} {
		if !strings.Contains(text, want) {
			t.Fatalf("diagnostic report lacks %q: %s", want, text)
		}
	}
	profile := report["profile"].(map[string]any)
	rules := profile["rules"].([]any)
	if len(rules) != 7 {
		t.Fatalf("expected 7 imported rules in order, got %d: %s", len(rules), text)
	}
	r0 := rules[0].(map[string]any)
	if r0["action"] != "proxy" || r0["domain_suffixes"].([]any)[0] != "example.org" {
		t.Fatalf("first rule changed order or matcher: %+v", r0)
	}
	r1 := rules[1].(map[string]any)
	geoSite := r1["geosite"].(map[string]any)
	if r1["action"] != "proxy" || !strings.HasPrefix(geoSite["dataset_id"].(string), "happ_geosite_") {
		t.Fatalf("second rule dataset not linked to HAPP source: %+v", r1)
	}
	if rules[2].(map[string]any)["action"] != "proxy" || rules[3].(map[string]any)["action"] != "direct" ||
		rules[5].(map[string]any)["action"] != "block" {
		t.Fatalf("route order was not preserved: %+v", rules)
	}

	// Unconfirmed import must neither register sources nor save the profile.
	before, _ := mgr.List(ctx)
	pending, err := svc.Invoke(ctx, "vpnmanager.profiles", "happ_import", map[string]any{"link": link})
	if err != nil {
		t.Fatalf("happ_import pending: %v", err)
	}
	if pending["requires_confirmation"] != true {
		t.Fatalf("expected confirmation requirement: %+v", pending)
	}
	after, _ := mgr.List(ctx)
	if len(after) != len(before) {
		t.Fatal("unconfirmed HAPP import saved a profile")
	}
	list, _ := svc.Invoke(ctx, "vpnmanager.profiles", "geodata_list", map[string]any{})
	datasets := list["datasets"].([]any)
	if len(datasets) != 2 {
		t.Fatalf("unconfirmed HAPP import registered sources: %+v", datasets)
	}

	imported, err := svc.Invoke(ctx, "vpnmanager.profiles", "happ_import", map[string]any{
		"link": link, "confirm_urls": true,
	})
	if err != nil {
		t.Fatalf("happ_import confirmed: %v", err)
	}
	if imported["id"] == "" || len(imported["sources_registered"].([]any)) != 2 {
		t.Fatalf("unexpected import result: %+v", imported)
	}
	after, _ = mgr.List(ctx)
	if len(after) != len(before)+1 {
		t.Fatal("confirmed HAPP import did not save the normalized profile")
	}
	saved, err := mgr.Get(ctx, imported["id"].(string))
	if err != nil || saved.DomainStrategy != "AsIs" || len(saved.Rules) != 7 {
		t.Fatalf("saved profile mismatch: %+v err=%v", saved, err)
	}
	list, _ = svc.Invoke(ctx, "vpnmanager.profiles", "geodata_list", map[string]any{})
	if len(list["datasets"].([]any)) != 4 {
		t.Fatalf("confirmed HAPP import did not register both URL sources: %+v", list["datasets"])
	}
	refs := list["references"].(map[string]any)
	if len(refs) == 0 {
		t.Fatal("imported profile references are not linked to library datasets")
	}
}

func TestHAPPImportRequiresExplicitRouteOrderWhenMissing(t *testing.T) {
	svc, mgr, _, _ := realProfileService(t)
	ctx := context.Background()
	link := happLink(t, map[string]any{
		"Name": "NoOrder", "GlobalProxy": true, "DomainStrategy": "IPOnDemand",
		"DirectSites": []any{"full:direct.example"}, "ProxySites": []any{"domain:example.org"},
	})
	before, _ := mgr.List(ctx)
	res, err := svc.Invoke(ctx, "vpnmanager.profiles", "happ_import", map[string]any{"link": link})
	if err != nil {
		t.Fatalf("happ_import no order: %v", err)
	}
	if res["requires_route_order"] != true || res["needs_route_order"] != true {
		t.Fatalf("missing RouteOrder must require explicit order: %+v", res)
	}
	after, _ := mgr.List(ctx)
	if len(after) != len(before) {
		t.Fatal("import without RouteOrder saved a profile")
	}
	imported, err := svc.Invoke(ctx, "vpnmanager.profiles", "happ_import", map[string]any{
		"link": link, "route_order": "block-proxy-direct",
	})
	if err != nil {
		t.Fatalf("happ_import explicit order: %v", err)
	}
	saved, err := mgr.Get(ctx, imported["id"].(string))
	if err != nil || len(saved.Rules) != 2 || saved.Rules[0].Action != profiles.ActionProxy ||
		saved.Rules[1].Action != profiles.ActionDirect || saved.DefaultAction != profiles.ActionProxy {
		t.Fatalf("explicit route order was not applied: %+v err=%v", saved, err)
	}
	if saved.Mode != profiles.ModeGlobalProxy {
		t.Fatalf("GlobalProxy should map to global_proxy mode: %+v", saved)
	}
}

func TestGeoDataAPILifecycleReferencesAndDeletionGuards(t *testing.T) {
	svc, _, _, lib := realProfileService(t)
	ctx := context.Background()
	list, err := svc.Invoke(ctx, "vpnmanager.profiles", "geodata_list", map[string]any{})
	if err != nil {
		t.Fatalf("geodata_list: %v", err)
	}
	datasets := list["datasets"].([]any)
	if len(datasets) != 2 {
		t.Fatalf("expected packaged GeoIP and GeoSite, got %d", len(datasets))
	}
	updater := list["updater"].(map[string]any)
	if updater["cron"] != geodata.DefaultCron || len(updater["limitations"].([]any)) == 0 {
		t.Fatalf("updater info missing native limitations: %+v", updater)
	}
	upstream := list["upstream"].(map[string]any)
	if upstream["repository"] != geodata.UpstreamRepository || upstream["commit"] != geodata.PinnedCommit {
		t.Fatalf("pinned provenance missing: %+v", upstream)
	}
	for _, raw := range datasets {
		ds := raw.(map[string]any)
		if ds["system"] != true || ds["available"] != true || len(ds["categories"].([]any)) == 0 ||
			ds["pinned_commit"] != geodata.PinnedCommit || ds["license"] == "" {
			t.Fatalf("system dataset incomplete: %+v", ds)
		}
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "geodata_delete", map[string]any{
		"id": profiles.DefaultGeoIPDatasetID, "confirm": true,
	}); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("system dataset deletion must be forbidden: %v", err)
	}

	// Register a user URL source; metadata is recorded without claiming availability.
	reg, err := svc.Invoke(ctx, "vpnmanager.profiles", "geodata_register_url", map[string]any{
		"id": "user_local", "name": "Local Source", "kind": "geoip",
		"source_name": "User source", "source_url": "https://example.invalid/user-geoip.dat.gz",
	})
	if err != nil {
		t.Fatalf("register URL: %v", err)
	}
	ds := reg["dataset"].(map[string]any)
	if ds["available"] != false || ds["system"] != false || ds["update_configured"] != false {
		t.Fatalf("URL registration must not claim availability: %+v", ds)
	}
	if !strings.Contains(ds["limitation"].(string), "URL only") {
		t.Fatalf("URL-only registration must explain native updater limitation: %+v", ds)
	}
	info, err := svc.Invoke(ctx, "vpnmanager.profiles", "geodata_updater_info", map[string]any{})
	if err != nil || len(info["assets"].([]any)) != 2 {
		t.Fatalf("native updater must list only existing local assets (two packaged): %+v err=%v", info, err)
	}

	// Import a local .dat file in chunks through the API.
	raw, err := os.ReadFile(filepath.Join(lib.AssetsDir(), "geoip.dat"))
	if err != nil {
		t.Fatalf("read packaged geoip: %v", err)
	}
	begin, err := svc.Invoke(ctx, "vpnmanager.profiles", "geodata_upload_begin", map[string]any{
		"kind": "geoip", "name": "Local Source", "dataset_id": "user_local",
		"filename": "geoip.dat", "total_bytes": len(raw),
	})
	if err != nil {
		t.Fatalf("upload_begin: %v", err)
	}
	uploadID := begin["upload_id"].(string)
	maxChunk := int(begin["max_chunk_bytes"].(int64))
	for off := 0; off < len(raw); off += maxChunk {
		end := off + maxChunk
		if end > len(raw) {
			end = len(raw)
		}
		if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "geodata_upload_chunk", map[string]any{
			"upload_id": uploadID, "offset": off, "data": base64.StdEncoding.EncodeToString(raw[off:end]),
		}); err != nil {
			t.Fatalf("upload_chunk at %d: %v", off, err)
		}
	}
	fin, err := svc.Invoke(ctx, "vpnmanager.profiles", "geodata_upload_finish", map[string]any{"upload_id": uploadID})
	if err != nil {
		t.Fatalf("upload_finish: %v", err)
	}
	ds = fin["dataset"].(map[string]any)
	if ds["available"] != true || ds["update_configured"] != true || len(ds["categories"].([]any)) == 0 {
		t.Fatalf("imported dataset is not available with categories: %+v", ds)
	}
	info, err = svc.Invoke(ctx, "vpnmanager.profiles", "geodata_updater_info", map[string]any{})
	if err != nil || len(info["assets"].([]any)) != 3 {
		t.Fatalf("native updater must list packaged plus existing local URL-backed dataset: %+v err=%v", info, err)
	}
	category := ds["categories"].([]any)[0].(string)
	cats, err := svc.Invoke(ctx, "vpnmanager.profiles", "geodata_categories", map[string]any{"kind": "geoip"})
	if err != nil {
		t.Fatalf("geodata_categories: %v", err)
	}
	found := false
	for _, item := range cats["items"].([]any) {
		m := item.(map[string]any)
		if m["dataset_id"] == "user_local" && m["category"] == category {
			found = true
		}
	}
	if !found {
		t.Fatalf("category %q not listed for user_local", category)
	}

	// Saving a profile that references the user dataset works and links references.
	saved, err := svc.Invoke(ctx, "vpnmanager.profiles", "save", map[string]any{
		"profile": map[string]any{
			"name": "Uses Local", "mode": "selective", "default_action": "direct", "domain_strategy": "AsIs",
			"rules": []any{map[string]any{"id": "r1", "action": "proxy",
				"geoip": map[string]any{"dataset_id": "user_local", "category": category}}},
		},
	})
	if err != nil {
		t.Fatalf("save profile referencing dataset: %v", err)
	}
	profileID := saved["id"].(string)
	list, _ = svc.Invoke(ctx, "vpnmanager.profiles", "geodata_list", map[string]any{})
	refs := list["references"].(map[string]any)
	uses, ok := refs["user_local"].([]any)
	if !ok || len(uses) != 1 || uses[0].(map[string]any)["profile_id"] != profileID {
		t.Fatalf("dataset reference tracking missing: %+v", refs)
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "geodata_delete", map[string]any{
		"id": "user_local", "confirm": true,
	}); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("referenced dataset deletion must be refused: %v", err)
	}
	// Shared library: a second profile referencing the same dataset works.
	second, err := svc.Invoke(ctx, "vpnmanager.profiles", "save", map[string]any{
		"profile": map[string]any{
			"name": "Second Uses Local", "mode": "selective", "default_action": "direct", "domain_strategy": "AsIs",
			"rules": []any{map[string]any{"id": "r1", "action": "block",
				"geoip": map[string]any{"dataset_id": "user_local", "category": category}}},
		},
	})
	if err != nil {
		t.Fatalf("second profile save: %v", err)
	}
	for _, id := range []string{profileID, second["id"].(string)} {
		if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "remove", map[string]any{"id": id, "confirm": true}); err != nil {
			t.Fatalf("remove profile %s: %v", id, err)
		}
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "geodata_delete", map[string]any{
		"id": "user_local", "confirm": true,
	}); err != nil {
		t.Fatalf("deleting unreferenced user dataset: %v", err)
	}
}
