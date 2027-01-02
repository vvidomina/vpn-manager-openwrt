package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func task265SHA256(data []byte) string {
	sum := sha256.Sum256(data)
	return fmt.Sprintf("%x", sum[:])
}

func task265JSONKeys(t *testing.T, data []byte) []string {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		t.Fatalf("JSON object start: token=%v err=%v", tok, err)
	}
	var keys []string
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			t.Fatalf("JSON key: %v", err)
		}
		key, ok := keyTok.(string)
		if !ok {
			t.Fatalf("JSON key is not a string: %T", keyTok)
		}
		keys = append(keys, key)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			t.Fatalf("JSON value for %q: %v", key, err)
		}
	}
	if _, err := dec.Token(); err != nil {
		t.Fatalf("JSON object end: %v", err)
	}
	return keys
}

type task265WantRule struct {
	action   string
	kind     string
	category string
}

// Task 265: verify the exact upstream canonical RoscomVPN HAPP deeplink
// (hydraponique/roscomvpn-routing commit 7246e85, HAPP/DEFAULT.DEEPLINK with
// only the terminal file LF removed) through the existing preview/import path.
// The source payload is not modified or reconstructed.
func TestTask265CanonicalRoscomVPNDeeplink(t *testing.T) {
	uriBytes, err := os.ReadFile("testdata/task265/canonical_uri.txt")
	if err != nil {
		t.Fatalf("read canonical URI fixture: %v", err)
	}
	jsonBytes, err := os.ReadFile("testdata/task265/DEFAULT.JSON")
	if err != nil {
		t.Fatalf("read canonical JSON fixture: %v", err)
	}
	const (
		wantURIHash     = "4487588f9923836532092c6c3ac3f7d2c9f1b2674ce94f262e4eda300b531c4b"
		wantJSONHash    = "2c5f6b2b3b183dd197f628bd492dfb9d423fc7347998a2c3e562129ae9dbf861"
		wantPayloadHash = "f14e2fc5cea5ce7a2e13e47de85b736fc2a81d4734ea1aaecd2a85834428d4e2"
		wantDecodedNoLF = "b258f92cfd05f5b1f08b72f258880a2302808302fb70b93ae298d2d7405fffa3"
		canonicalPrefix = "happ://routing/onadd/"
		canonicalGeoIP  = "https://cdn.jsdelivr.net/gh/hydraponique/roscomvpn-geoip@202701011057/release/geoip.dat"
		canonicalSite   = "https://cdn.jsdelivr.net/gh/hydraponique/roscomvpn-geosite@202612050717/release/geosite.dat"
	)
	if len(uriBytes) != 1629 || task265SHA256(uriBytes) != wantURIHash {
		t.Fatalf("canonical URI fixture bytes=%d sha=%s, want 1629 %s", len(uriBytes), task265SHA256(uriBytes), wantURIHash)
	}
	if len(jsonBytes) != 1439 || task265SHA256(jsonBytes) != wantJSONHash {
		t.Fatalf("canonical JSON fixture bytes=%d sha=%s, want 1439 %s", len(jsonBytes), task265SHA256(jsonBytes), wantJSONHash)
	}
	uri := string(uriBytes)
	if strings.ContainsAny(uri, " \t\r\n") {
		t.Fatal("canonical URI fixture contains whitespace or line breaks")
	}
	if !strings.HasPrefix(uri, canonicalPrefix) {
		t.Fatalf("canonical URI prefix mismatch: %q", uri[:len(canonicalPrefix)])
	}

	payload, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(uri, canonicalPrefix))
	if err != nil {
		t.Fatalf("decode canonical Base64 payload: %v", err)
	}
	if len(payload) != 1205 || task265SHA256(payload) != wantPayloadHash {
		t.Fatalf("decoded payload bytes=%d sha=%s, want 1205 %s", len(payload), task265SHA256(payload), wantPayloadHash)
	}
	if !bytes.HasSuffix(payload, []byte("\n")) {
		t.Fatal("canonical decoded payload must end with the upstream LF")
	}
	payloadNoLF := bytes.TrimSuffix(payload, []byte("\n"))
	if len(payloadNoLF) != 1204 || task265SHA256(payloadNoLF) != wantDecodedNoLF {
		t.Fatalf("decoded payload without LF bytes=%d sha=%s", len(payloadNoLF), task265SHA256(payloadNoLF))
	}
	var decoded, canonical any
	if err := json.Unmarshal(payload, &decoded); err != nil {
		t.Fatalf("parse decoded payload: %v", err)
	}
	if err := json.Unmarshal(jsonBytes, &canonical); err != nil {
		t.Fatalf("parse canonical JSON: %v", err)
	}
	if !reflect.DeepEqual(decoded, canonical) {
		t.Fatal("decoded canonical payload is not semantically identical to DEFAULT.JSON")
	}
	keys := task265JSONKeys(t, payload)
	if !reflect.DeepEqual(keys, task265JSONKeys(t, jsonBytes)) {
		t.Fatalf("top-level field order differs:\ndecoded=%v\njson=%v", keys, task265JSONKeys(t, jsonBytes))
	}
	if len(keys) != 24 {
		t.Fatalf("canonical field count = %d, want 24", len(keys))
	}

	svc, mgr, _, _ := realProfileService(t)
	ctx := context.Background()
	preview, err := svc.Invoke(ctx, "vpnmanager.profiles", "happ_preview", map[string]any{"link": uri})
	if err != nil {
		t.Fatalf("canonical HAPP preview: %v", err)
	}
	if preview["input_format"] != "happ_link" || preview["needs_url_confirmation"] != true ||
		preview["needs_route_order"] != false || preview["complete"] != false {
		t.Fatalf("preview flags = %+v", preview)
	}
	report := preview["report"].(map[string]any)
	if report["route_order_source"] != "payload" || report["last_updated"] != "1798801082" {
		t.Fatalf("report metadata = %+v", report)
	}

	fields := report["fields"].([]any)
	if len(fields) != 24 {
		t.Fatalf("classified fields = %d, want 24", len(fields))
	}
	fieldCounts := map[string]int{}
	fieldNames := make([]string, 0, len(fields))
	for _, raw := range fields {
		f := raw.(map[string]any)
		fieldNames = append(fieldNames, f["field"].(string))
		fieldCounts[f["category"].(string)]++
	}
	sortedKeys := append([]string(nil), keys...)
	sort.Strings(sortedKeys)
	if !reflect.DeepEqual(fieldNames, sortedKeys) {
		t.Fatalf("classified field set differs:\ngot=%v\nwant=%v", fieldNames, sortedKeys)
	}
	wantCounts := map[string]int{"imported": 10, "source": 2, "metadata": 1, "deferred_phase7": 8, "unsupported": 3}
	for category, want := range wantCounts {
		if fieldCounts[category] != want {
			t.Fatalf("field category %q count = %d, want %d (all=%v)", category, fieldCounts[category], want, fieldCounts)
		}
	}
	deferred := report["deferred_phase7"].([]any)
	wantDeferred := []string{"DnsHosts", "DomesticDNSDomain", "DomesticDNSIP", "DomesticDNSType", "FakeDNS", "RemoteDNSDomain", "RemoteDNSIP", "RemoteDNSType"}
	if len(deferred) != len(wantDeferred) {
		t.Fatalf("deferred fields = %v", deferred)
	}
	for i, name := range wantDeferred {
		if deferred[i] != name {
			t.Fatalf("deferred field %d = %v, want %s", i, deferred[i], name)
		}
	}
	reportJSON := reportText(report)
	for _, name := range []string{"UseChunkFiles", "RemoteDns", "DomesticDns"} {
		if !strings.Contains(reportJSON, name) {
			t.Fatalf("unsupported field %s not reported explicitly", name)
		}
	}

	sources := report["sources"].([]any)
	if len(sources) != 2 {
		t.Fatalf("sources = %+v", sources)
	}
	if sources[0].(map[string]any)["url"] != canonicalGeoIP ||
		sources[1].(map[string]any)["url"] != canonicalSite {
		t.Fatalf("source URLs = %+v", sources)
	}
	for _, raw := range sources {
		src := raw.(map[string]any)
		if src["canonical"] != true || src["supported"] != true || src["requires_confirmation"] != true {
			t.Fatalf("canonical source policy = %+v", src)
		}
	}

	wantRules := []task265WantRule{
		{"block", "geosite", "win-spy"}, {"block", "geosite", "torrent"}, {"block", "geosite", "category-ads"},
		{"proxy", "geosite", "google-play"}, {"proxy", "geosite", "github"}, {"proxy", "geosite", "twitch-ads"},
		{"proxy", "geosite", "youtube"}, {"proxy", "geosite", "telegram"},
		{"direct", "geosite", "private"}, {"direct", "geosite", "category-ru"}, {"direct", "geosite", "whitelist"},
		{"direct", "geosite", "microsoft"}, {"direct", "geosite", "apple"}, {"direct", "geosite", "epicgames"},
		{"direct", "geosite", "riot"}, {"direct", "geosite", "escapefromtarkov"}, {"direct", "geosite", "steam"},
		{"direct", "geosite", "twitch"}, {"direct", "geosite", "pinterest"}, {"direct", "geosite", "faceit"},
		{"direct", "geoip", "private"}, {"direct", "geoip", "direct"},
	}
	profile := report["profile"].(map[string]any)
	if profile["name"] != "RoscomVPN" || profile["mode"] != "global_proxy" ||
		profile["default_action"] != "proxy" || profile["domain_strategy"] != "IPIfNonMatch" {
		t.Fatalf("preview profile fields = %+v", profile)
	}
	checkTask265Rules(t, profile["rules"].([]any), wantRules)

	// Provider JSON preview from the same canonical file must yield the same
	// normalized profile; no field is dropped or substituted.
	providerPreview, err := svc.Invoke(ctx, "vpnmanager.profiles", "happ_preview", map[string]any{"provider_json": string(jsonBytes)})
	if err != nil {
		t.Fatalf("canonical provider JSON preview: %v", err)
	}
	providerProfile := providerPreview["report"].(map[string]any)["profile"]
	if !reflect.DeepEqual(profile, providerProfile) {
		t.Fatalf("canonical deeplink and DEFAULT.JSON normalized profiles differ:\nlink=%+v\njson=%+v", profile, providerProfile)
	}

	before, err := mgr.List(ctx)
	if err != nil {
		t.Fatalf("list profiles before import: %v", err)
	}
	imported, err := svc.Invoke(ctx, "vpnmanager.profiles", "happ_import", map[string]any{
		"link": uri, "confirm_urls": true,
	})
	if err != nil {
		t.Fatalf("canonical HAPP import: %v", err)
	}
	if len(imported["sources_registered"].([]any)) != 2 {
		t.Fatalf("registered sources = %+v", imported["sources_registered"])
	}
	if imported["geodata_ready"] != false || len(imported["geodata_pending"].([]any)) != 2 {
		t.Fatalf("URL-only canonical GeoData must stay pending until Download/local import: %+v", imported)
	}
	after, err := mgr.List(ctx)
	if err != nil || len(after) != len(before)+1 {
		t.Fatalf("import did not save exactly one profile: before=%d after=%d err=%v", len(before), len(after), err)
	}
	profileID := imported["id"].(string)
	saved, err := mgr.Get(ctx, profileID)
	if err != nil {
		t.Fatalf("get imported profile: %v", err)
	}
	if saved.Name != "RoscomVPN" || len(saved.Rules) != len(wantRules) {
		t.Fatalf("saved profile = %+v", saved)
	}
	gotRules := make([]task265WantRule, 0, len(saved.Rules))
	for _, rule := range saved.Rules {
		wr := task265WantRule{action: string(rule.Action)}
		switch {
		case rule.GeoSite != nil:
			wr.kind, wr.category = "geosite", rule.GeoSite.Category
		case rule.GeoIP != nil:
			wr.kind, wr.category = "geoip", rule.GeoIP.Category
		}
		gotRules = append(gotRules, wr)
	}
	if !reflect.DeepEqual(gotRules, wantRules) {
		t.Fatalf("saved rule order/categories differ:\ngot=%+v\nwant=%+v", gotRules, wantRules)
	}
	if strings.Contains(reportJSON, "escapefrotarkov") {
		t.Fatal("misspelled historical category appeared in the canonical import")
	}
}

func checkTask265Rules(t *testing.T, rawRules []any, want []task265WantRule) {
	t.Helper()
	if len(rawRules) != len(want) {
		t.Fatalf("rules = %d, want %d", len(rawRules), len(want))
	}
	for i, raw := range rawRules {
		rule := raw.(map[string]any)
		if rule["action"] != want[i].action {
			t.Fatalf("rule %d action = %v, want %s", i, rule["action"], want[i].action)
		}
		ref, ok := rule[want[i].kind].(map[string]any)
		if !ok {
			t.Fatalf("rule %d missing %s matcher: %+v", i, want[i].kind, rule)
		}
		if ref["category"] != want[i].category {
			t.Fatalf("rule %d category = %v, want %s", i, ref["category"], want[i].category)
		}
	}
}
