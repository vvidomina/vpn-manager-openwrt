package happ

import (
	"encoding/base64"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/geodata"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func makeLink(t *testing.T, payload map[string]any) string {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return "happ://routing/onadd/" + base64.StdEncoding.EncodeToString(body)
}

func reportText(r Report) string {
	body, _ := json.Marshal(r)
	return string(body)
}

func TestHAPPImportSemanticsOrderSourcesAndDiagnostics(t *testing.T) {
	link := makeLink(t, map[string]any{
		"Name": "Imported", "GlobalProxy": "false", "RouteOrder": "proxy-block-direct",
		"DomainStrategy": "IPOnDemand",
		"DirectSites":    []string{"domain:direct.example", "full:exact.example"},
		"DirectIp":       []string{"10.0.0.0/8", "geoip:private"},
		"ProxySites":     []string{"domain:example.org", "geosite:youtube"},
		"ProxyIp":        []string{"203.0.113.0/24", "geoip:cn"},
		"BlockSites":     []string{"full:ads.example"},
		"BlockIp":        []string{"198.51.100.0/24"},
		"Geoipurl":       "https://raw.githubusercontent.com/hydraponique/roscomvpn-geoip/main/geoip.dat",
		"Geositeurl":     "https://thirdparty.example/geosite.dat",
		"RemoteDNSIP":    "1.1.1.1", "RemoteDNSType": "DoH", "DomesticDNSIP": "77.88.8.8",
		"DnsHosts": true, "FakeDNS": true, "UseChunkFiles": true,
		"ClashRules": []string{"DOMAIN,x,REJECT"}, "sing-box": map[string]any{"route": true},
		"UnknownField": "x",
	})
	report, err := ParseLink(link, ParseOptions{})
	if err != nil {
		t.Fatalf("ParseLink: %v", err)
	}
	if report.NeedsRouteOrder || report.RouteOrderSource != "payload" || report.NeedsURLConfirmation != true {
		t.Fatalf("unexpected flags/source: %+v", report)
	}
	if report.Profile.Mode != profiles.ModeGlobalDirect || report.Profile.DefaultAction != profiles.ActionDirect ||
		report.Profile.DomainStrategy != profiles.StrategyIPOnDemand {
		t.Fatalf("profile mapping = %+v", report.Profile)
	}
	if len(report.Sources) != 2 {
		t.Fatalf("expected 2 sources, got %+v", report.Sources)
	}
	if !report.Sources[0].Canonical || !report.Sources[0].RequiresConfirmation || !report.Sources[0].Supported {
		t.Fatalf("canonical GeoIP source policy: %+v", report.Sources[0])
	}
	if !report.Sources[1].RequiresConfirmation || report.Sources[1].Canonical || !report.Sources[1].Supported {
		t.Fatalf("third-party GeoSite source policy: %+v", report.Sources[1])
	}
	// Rule order follows RouteOrder proxy -> block -> direct; entries within a
	// group preserve declared order and GeoData references point at HAPP sources.
	rules := report.Profile.Rules
	if len(rules) != 10 {
		t.Fatalf("rule count = %d: %+v", len(rules), rules)
	}
	actions := make([]profiles.Action, 0, len(rules))
	for _, r := range rules {
		actions = append(actions, r.Action)
	}
	for i := 0; i < 4; i++ {
		if actions[i] != profiles.ActionProxy {
			t.Fatalf("proxy group order changed at %d: %v", i, actions)
		}
	}
	for i := 4; i < 6; i++ {
		if actions[i] != profiles.ActionBlock {
			t.Fatalf("block group order changed at %d: %v", i, actions)
		}
	}
	for i := 6; i < 10; i++ {
		if actions[i] != profiles.ActionDirect {
			t.Fatalf("direct group order changed at %d: %v", i, actions)
		}
	}
	if rules[0].Action != profiles.ActionProxy || len(rules[0].DomainSuffixes) != 1 || rules[0].DomainSuffixes[0] != "example.org" {
		t.Fatalf("first proxy rule = %+v", rules[0])
	}
	if rules[1].GeoSite == nil || rules[1].GeoSite.DatasetID != report.Sources[1].DatasetID || rules[1].GeoSite.Category != "youtube" {
		t.Fatalf("geosite reference not bound to source: %+v source=%+v", rules[1], report.Sources[1])
	}
	if rules[4].Action != profiles.ActionBlock || rules[4].ExactDomains[0] != "ads.example" {
		t.Fatalf("first block rule = %+v", rules[4])
	}
	if rules[9].GeoIP == nil || rules[9].GeoIP.DatasetID != report.Sources[0].DatasetID || rules[9].GeoIP.Category != "private" {
		t.Fatalf("geoip reference not bound to source: %+v", rules[9])
	}
	text := reportText(report)
	for _, want := range []string{
		"FakeDNS", "deferred_phase7", "UseChunkFiles", "RemoteDNSIP", "DomesticDNSIP", "DnsHosts",
		"ClashRules", "sing-box", "permanently unsupported", "UnknownField", "not imported", "URL metadata",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("diagnostic report lacks %q: %s", want, text)
		}
	}
	fields := map[string]FieldReport{}
	for _, f := range report.Fields {
		fields[f.Field] = f
	}
	if fields["FakeDNS"].Category != "deferred_phase7" || fields["UseChunkFiles"].Category != "unsupported" {
		t.Fatalf("field categories = %+v / %+v", fields["FakeDNS"], fields["UseChunkFiles"])
	}
	if fields["ClashRules"].Category != "unsupported" || !strings.Contains(fields["ClashRules"].Message, "permanently unsupported") {
		t.Fatalf("mihomo field diagnostic = %+v", fields["ClashRules"])
	}
	for _, u := range report.Unsupported {
		if strings.Contains(u, "FakeDNS") {
			t.Fatal("FakeDNS must be deferred to Phase 7, not classified unsupported")
		}
	}
	if !strings.Contains(strings.Join(report.SemanticDifferences, " "), "URL metadata") {
		t.Fatalf("semantic differences missing URL metadata note: %+v", report.SemanticDifferences)
	}
}

func TestHAPPImportRouteOrderConfirmationAndMalformedInputs(t *testing.T) {
	payload := map[string]any{
		"Name": "NoOrder", "GlobalProxy": true, "DomainStrategy": "IPOnDemand",
		"DirectSites": []string{"full:direct.example"},
		"ProxySites":  []string{"domain:example.org"},
	}
	report, err := ParseLink(makeLink(t, payload), ParseOptions{})
	if err != nil {
		t.Fatalf("ParseLink without order: %v", err)
	}
	if !report.NeedsRouteOrder || len(report.Profile.Rules) != 0 || report.Profile.Mode != profiles.ModeGlobalProxy {
		t.Fatalf("missing RouteOrder handling = %+v", report)
	}
	if len(report.Attention) == 0 || !strings.Contains(reportText(report), "RouteOrder is absent") {
		t.Fatalf("missing RouteOrder diagnostic: %+v", report)
	}
	report, err = ParseLink(makeLink(t, payload), ParseOptions{RouteOrder: "block-proxy-direct"})
	if err != nil {
		t.Fatalf("ParseLink explicit order: %v", err)
	}
	if report.NeedsRouteOrder || report.RouteOrderSource != "user_override" || len(report.Profile.Rules) != 2 {
		t.Fatalf("explicit order = %+v", report)
	}
	if report.Profile.Rules[0].Action != profiles.ActionProxy || report.Profile.Rules[1].Action != profiles.ActionDirect {
		t.Fatalf("explicit order not applied: %+v", report.Profile.Rules)
	}
	if _, err := ParseLink(makeLink(t, payload), ParseOptions{RouteOrder: "proxy-direct"}); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("incomplete explicit order accepted: %v", err)
	}

	badCases := []map[string]any{
		{"Name": "BadStrategy", "DomainStrategy": "IPIfNonMatch2"},
		{"Name": "BadIP", "DirectIp": []string{"2001:db8::1"}},
		{"Name": "BadProtocol", "DirectIp": []string{"tcp:80"}},
		{"Name": "BadSite", "DirectSites": []string{"regexp:.*"}},
		{"Name": "BadBareSite", "DirectSites": []string{"example.org"}},
		{"Name": "BadGlobal", "GlobalProxy": "yes"},
		{"Name": 123},
	}
	for _, p := range badCases {
		p["RouteOrder"] = "proxy-direct-block"
		if _, err := ParseLink(makeLink(t, p), ParseOptions{}); !vmerrors.Is(err, vmerrors.CodeValidation) {
			t.Fatalf("invalid payload accepted %+v: %v", p, err)
		}
	}
	if _, err := ParseLink("http://routing/onadd/abc", ParseOptions{}); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("non-HAPP link accepted: %v", err)
	}
	if _, err := ParseLink("happ://routing/onadd/!!!", ParseOptions{}); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("invalid base64 accepted: %v", err)
	}
	body, _ := json.Marshal(payload)
	trailing := "happ://routing/onadd/" + base64.StdEncoding.EncodeToString(append(body, []byte("{}")...))
	if _, err := ParseLink(trailing, ParseOptions{}); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("trailing payload accepted: %v", err)
	}
}

func TestHAPPSourcePolicyCanonicalThirdPartyAndUnsupported(t *testing.T) {
	canonical := []struct {
		kind geodata.Kind
		url  string
	}{
		{geodata.KindGeoIP, "https://github.com/hydraponique/roscomvpn-geoip/raw/main/geoip.dat"},
		{geodata.KindGeoIP, "https://raw.githubusercontent.com/hydraponique/roscomvpn-geoip/main/geoip.dat"},
		{geodata.KindGeoIP, "https://cdn.jsdelivr.net/gh/hydraponique/roscomvpn-geoip@main/geoip.dat"},
		{geodata.KindGeoSite, "https://github.com/hydraponique/roscomvpn-geosite/raw/main/geosite.dat"},
	}
	for _, tc := range canonical {
		ref, src, fr := buildSource(tc.kind, tc.url)
		if !src.Canonical || !src.RequiresConfirmation || !src.Supported || ref.DatasetID == "" || fr.Category != "source" {
			t.Fatalf("canonical source %s not recognized: %+v %+v", tc.url, src, fr)
		}
	}
	notCanonical := []struct {
		kind geodata.Kind
		url  string
	}{
		{geodata.KindGeoIP, "https://github.com/hydraponique/roscomvpn-geosite/raw/main/geoip.dat"},
		{geodata.KindGeoSite, "https://raw.githubusercontent.com/other/roscomvpn-geosite/main/geosite.dat"},
		{geodata.KindGeoIP, "https://thirdparty.example/geoip.dat"},
	}
	for _, tc := range notCanonical {
		_, src, _ := buildSource(tc.kind, tc.url)
		if src.Canonical || !src.RequiresConfirmation || !src.Supported {
			t.Fatalf("third-party source %s policy wrong: %+v", tc.url, src)
		}
	}
	_, src, fr := buildSource(geodata.KindGeoIP, "http://insecure.example/geoip.dat")
	if src.Supported || src.RequiresConfirmation || fr.Category != "unsupported" {
		t.Fatalf("insecure source must be unsupported: %+v %+v", src, fr)
	}
	ref, src, fr := buildSource(geodata.KindGeoSite, "")
	if ref.DatasetID != profiles.DefaultGeoSiteDatasetID || src.URL != "" || fr.Category != "source" || !strings.Contains(fr.Message, "shared system") {
		t.Fatalf("empty source must use shared system dataset: %+v %+v %+v", ref, src, fr)
	}
	for _, kind := range []geodata.Kind{geodata.KindGeoIP, geodata.KindGeoSite} {
		if datasetIDForSource(kind, "https://example.org/x.dat") == "" {
			t.Fatalf("missing stable dataset id for %s", kind)
		}
	}
}

func TestProviderJSONAndHAPPProduceEquivalentNormalizedProfile(t *testing.T) {
	payload := map[string]any{
		"Name": "RoscomVPN Default", "GlobalProxy": false, "RouteOrder": "proxy-block-direct",
		"DomainStrategy": "IPIfNonMatch",
		"DirectSites":    []string{"domain:direct.example", "full:exact.example"},
		"DirectIp":       []string{"10.0.0.0/8", "geoip:private"},
		"ProxySites":     []string{"domain:example.org", "geosite:youtube"},
		"ProxyIp":        []string{"203.0.113.0/24", "geoip:cn"},
		"BlockSites":     []string{"full:ads.example"},
		"BlockIp":        []string{"198.51.100.0/24"},
		"Geoipurl":       "https://raw.githubusercontent.com/hydraponique/roscomvpn-geoip/main/geoip.dat",
		"Geositeurl":     "https://github.com/hydraponique/roscomvpn-geosite/raw/main/geosite.dat",
		"RemoteDNSType":  "DoH", "RemoteDNSDomain": "dns.example", "RemoteDNSIP": "1.1.1.1",
		"DomesticDNSType": "DoH", "DomesticDNSDomain": "domestic.example", "DomesticDNSIP": "77.88.8.8",
		"DnsHosts":     map[string]any{"example.org": []string{"1.1.1.1"}},
		"FakeDNS":      map[string]any{"enabled": true},
		"UnknownField": "visible",
	}
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	linkReport, err := ParseLink(makeLink(t, payload), ParseOptions{})
	if err != nil {
		t.Fatalf("ParseLink: %v", err)
	}
	jsonReport, err := ParseJSON(string(body), ParseOptions{})
	if err != nil {
		t.Fatalf("ParseJSON: %v", err)
	}
	if jsonReport.InputFormat != "provider_json" || linkReport.InputFormat != "happ_link" {
		t.Fatalf("input formats = %q / %q", jsonReport.InputFormat, linkReport.InputFormat)
	}
	if !reflect.DeepEqual(jsonReport.Profile, linkReport.Profile) {
		t.Fatalf("provider JSON and HAPP profiles differ:\nJSON=%+v\nHAPP=%+v", jsonReport.Profile, linkReport.Profile)
	}
	if !reflect.DeepEqual(jsonReport.Sources, linkReport.Sources) || !reflect.DeepEqual(jsonReport.RouteOrder, linkReport.RouteOrder) ||
		jsonReport.NeedsURLConfirmation != true || jsonReport.NeedsRouteOrder || jsonReport.Complete {
		t.Fatalf("provider JSON report mismatch: %+v", jsonReport)
	}
	deferred := strings.Join(jsonReport.DeferredPhase7, ",")
	for _, field := range []string{"RemoteDNSType", "RemoteDNSDomain", "RemoteDNSIP", "DomesticDNSType", "DomesticDNSDomain", "DomesticDNSIP", "DnsHosts", "FakeDNS"} {
		if !strings.Contains(deferred, field) {
			t.Fatalf("provider JSON must defer %s to Phase 7: %q", field, deferred)
		}
	}
	if !strings.Contains(strings.Join(jsonReport.Unsupported, " "), "UnknownField") {
		t.Fatalf("unsupported field not visible: %+v", jsonReport.Unsupported)
	}
	// A clean provider JSON import is explicitly complete; URLs still require
	// confirmation only when sources are present.
	clean := `{"Name":"Clean Provider","GlobalProxy":false,"RouteOrder":"proxy-direct-block","DomainStrategy":"AsIs","DirectSites":["full:a.example"]}`
	cleanReport, err := ParseJSON(clean, ParseOptions{})
	if err != nil {
		t.Fatalf("clean provider JSON: %v", err)
	}
	if !cleanReport.Complete || len(cleanReport.Unsupported) != 0 || len(cleanReport.DeferredPhase7) != 0 || cleanReport.NeedsURLConfirmation {
		t.Fatalf("clean provider JSON should be complete: %+v", cleanReport)
	}
}

func TestProviderJSONWrongTypesTrailingAndMalformedRejected(t *testing.T) {
	bad := []string{
		`{"Name":123}`,
		`{"Name":"x","RouteOrder":123}`,
		`{"Name":"x","RouteOrder":"proxy-direct-block","DomainStrategy":true}`,
		`{"Name":"x","RouteOrder":"proxy-direct-block","DirectSites":"full:a.example"}`,
		`{"Name":"x","RouteOrder":"proxy-direct-block","DirectIp":[123]}`,
		`{"Name":"x","RouteOrder":"proxy-direct-block","GlobalProxy":null}`,
		`{"Name":"x","RouteOrder":"proxy-direct-block","GlobalProxy":"yes"}`,
		`{"Name":"x","RouteOrder":"proxy-direct-block","Geoipurl":42}`,
		`{"Name":"x","RouteOrder":"proxy-direct-block","LastUpdated":true}`,
		`{"Name":"x","RouteOrder":"proxy-direct-block"}{}`,
		`{"Name":"x","RouteOrder":"proxy-direct-block"} trailing`,
		`{"Name":`,
		`[]`,
		`null`,
		`   `,
	}
	for _, raw := range bad {
		if _, err := ParseJSON(raw, ParseOptions{}); !vmerrors.Is(err, vmerrors.CodeValidation) {
			t.Fatalf("invalid provider JSON accepted (%s): %v", raw, err)
		}
	}
	// Trailing malformed JSON in a HAPP link must also be rejected.
	body, _ := json.Marshal(map[string]any{"Name": "x"})
	for _, suffix := range []string{"{}", "{broken"} {
		link := "happ://routing/onadd/" + base64.StdEncoding.EncodeToString(append(body, []byte(suffix)...))
		if _, err := ParseLink(link, ParseOptions{}); !vmerrors.Is(err, vmerrors.CodeValidation) {
			t.Fatalf("HAPP trailing %q accepted: %v", suffix, err)
		}
	}
}
