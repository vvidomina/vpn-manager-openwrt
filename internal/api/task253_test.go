package api

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func TestProviderJSONPreviewConfirmationAndHAPPParity(t *testing.T) {
	svc, mgr, _, _ := realProfileService(t)
	ctx := context.Background()
	payload := map[string]any{
		"Name": "RoscomVPN Default", "GlobalProxy": false, "RouteOrder": "proxy-block-direct",
		"DomainStrategy": "IPIfNonMatch",
		"DirectSites":    []any{"domain:direct.example", "full:exact.example"},
		"DirectIp":       []any{"10.0.0.0/8", "geoip:private"},
		"ProxySites":     []any{"domain:example.org", "geosite:youtube"},
		"ProxyIp":        []any{"203.0.113.0/24", "geoip:cn"},
		"BlockSites":     []any{"full:ads.example"},
		"BlockIp":        []any{"198.51.100.0/24"},
		"Geoipurl":       "https://raw.githubusercontent.com/hydraponique/roscomvpn-geoip/main/geoip.dat",
		"Geositeurl":     "https://github.com/hydraponique/roscomvpn-geosite/raw/main/geosite.dat",
		"RemoteDNSType":  "DoH", "RemoteDNSDomain": "dns.example", "RemoteDNSIP": "1.1.1.1",
		"DomesticDNSType": "DoH", "DomesticDNSDomain": "domestic.example", "DomesticDNSIP": "77.88.8.8",
		"DnsHosts": map[string]any{"example.org": []any{"1.1.1.1"}},
		"FakeDNS":  map[string]any{"enabled": true},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	before, err := mgr.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	listBefore, err := svc.Invoke(ctx, "vpnmanager.profiles", "geodata_list", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	datasetCount := len(listBefore["datasets"].([]any))

	preview, err := svc.Invoke(ctx, "vpnmanager.profiles", "happ_preview", map[string]any{"provider_json": string(body)})
	if err != nil {
		t.Fatalf("provider JSON preview: %v", err)
	}
	if preview["input_format"] != "provider_json" || preview["needs_url_confirmation"] != true || preview["needs_route_order"] != false {
		t.Fatalf("provider preview flags = %+v", preview)
	}
	report := preview["report"].(map[string]any)
	if report["input_format"] != "provider_json" || report["complete"] != false {
		t.Fatalf("provider report flags = %+v", report)
	}
	deferred, _ := report["deferred_phase7"].([]any)
	if len(deferred) != 8 {
		t.Fatalf("deferred Phase 7 fields = %+v", deferred)
	}
	sources := report["sources"].([]any)
	if len(sources) != 2 {
		t.Fatalf("provider sources = %+v", sources)
	}
	for _, raw := range sources {
		src := raw.(map[string]any)
		if src["requires_confirmation"] != true || src["supported"] != true {
			t.Fatalf("provider source policy = %+v", src)
		}
	}
	previewProfile := report["profile"].(map[string]any)
	previewRules := previewProfile["rules"].([]any)
	if len(previewRules) != 10 {
		t.Fatalf("provider preview rules = %+v", previewRules)
	}
	if previewRules[0].(map[string]any)["action"] != "proxy" ||
		previewRules[4].(map[string]any)["action"] != "block" ||
		previewRules[9].(map[string]any)["action"] != "direct" {
		t.Fatalf("provider RouteOrder/action mapping = %+v", previewRules)
	}
	// Preview and unconfirmed import must not save/register anything.
	if after, _ := mgr.List(ctx); len(after) != len(before) {
		t.Fatal("provider preview saved a profile")
	}
	unconfirmed, err := svc.Invoke(ctx, "vpnmanager.profiles", "happ_import", map[string]any{"provider_json": string(body)})
	if err != nil {
		t.Fatalf("provider import unconfirmed: %v", err)
	}
	if unconfirmed["requires_confirmation"] != true {
		t.Fatalf("provider import must require URL confirmation: %+v", unconfirmed)
	}
	if after, _ := mgr.List(ctx); len(after) != len(before) {
		t.Fatal("unconfirmed provider import saved a profile")
	}
	listUnconfirmed, err := svc.Invoke(ctx, "vpnmanager.profiles", "geodata_list", map[string]any{})
	if err != nil || len(listUnconfirmed["datasets"].([]any)) != datasetCount {
		t.Fatalf("unconfirmed provider import registered sources: %v %+v", err, listUnconfirmed)
	}

	imported, err := svc.Invoke(ctx, "vpnmanager.profiles", "happ_import", map[string]any{
		"provider_json": string(body), "confirm_urls": true,
	})
	if err != nil {
		t.Fatalf("provider import confirmed: %v", err)
	}
	if imported["input_format"] != "provider_json" || len(imported["sources_registered"].([]any)) != 2 {
		t.Fatalf("confirmed provider import = %+v", imported)
	}
	if imported["geodata_ready"] != false || len(imported["geodata_pending"].([]any)) != 2 {
		t.Fatalf("provider import must report URL-only GeoData pending: %+v", imported)
	}
	listAfter, err := svc.Invoke(ctx, "vpnmanager.profiles", "geodata_list", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range listAfter["datasets"].([]any) {
		ds := raw.(map[string]any)
		if ds["system"] == true {
			continue
		}
		if ds["available"] != false || ds["update_configured"] != false || ds["download_state"] != "url_registered" {
			t.Fatalf("registered URL dataset misreported as installed: %+v", ds)
		}
	}

	// HAPP link with the same payload maps to the same normalized profile.
	linkPreview, err := svc.Invoke(ctx, "vpnmanager.profiles", "happ_preview", map[string]any{"link": happLink(t, payload)})
	if err != nil {
		t.Fatalf("HAPP preview: %v", err)
	}
	linkProfile := linkPreview["report"].(map[string]any)["profile"]
	if !reflect.DeepEqual(previewProfile, linkProfile) {
		t.Fatalf("provider JSON and HAPP normalized profiles differ:\nJSON=%+v\nHAPP=%+v", previewProfile, linkProfile)
	}

	// Malformed JSON, wrong types, trailing JSON and ambiguous arguments are
	// rejected through the API.
	for _, raw := range []string{
		`{"Name":123,"RouteOrder":"proxy-direct-block"}`,
		`{"Name":"Trailing","RouteOrder":"proxy-direct-block"}{}`,
		`{"Name":"Trailing","RouteOrder":"proxy-direct-block"} garbage`,
		`{"Name":`,
	} {
		if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "happ_preview", map[string]any{"provider_json": raw}); !vmerrors.Is(err, vmerrors.CodeValidation) {
			t.Fatalf("malformed provider JSON accepted (%s): %v", raw, err)
		}
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "happ_preview", map[string]any{
		"link": "happ://routing/onadd/e30=", "provider_json": string(body),
	}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("ambiguous link+provider_json accepted: %v", err)
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "happ_preview", map[string]any{}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("empty import input accepted: %v", err)
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "geodata_download", map[string]any{}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("geodata_download without id: %v", err)
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "geodata_download", map[string]any{"id": "missing_dataset"}); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("geodata_download missing dataset: %v", err)
	}
}

func TestProviderJSONReportListsUnsupportedFieldsExplicitly(t *testing.T) {
	svc, _, _, _ := realProfileService(t)
	ctx := context.Background()
	raw := `{"Name":"Unsupported","GlobalProxy":false,"RouteOrder":"proxy-direct-block","DomainStrategy":"AsIs","UseChunkFiles":true,"SomeProviderField":{"x":1}}`
	res, err := svc.Invoke(ctx, "vpnmanager.profiles", "happ_preview", map[string]any{"provider_json": raw})
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if res["complete"] != false {
		t.Fatalf("preview with unsupported fields reported complete: %+v", res)
	}
	report := res["report"].(map[string]any)
	unsupported := report["unsupported"].([]any)
	joined := ""
	for _, item := range unsupported {
		joined += item.(string) + " "
	}
	if !strings.Contains(joined, "UseChunkFiles") || !strings.Contains(joined, "SomeProviderField") {
		t.Fatalf("unsupported provider fields not explicit: %+v", unsupported)
	}
}
