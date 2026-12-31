package xray

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
)

func baseInput() BuildInput {
	return BuildInput{
		Servers: []ServerSpec{
			{ID: "srv_a", Protocol: "vless", Host: "a.example", Port: 443, Transport: "tcp",
				Security: "reality", SNI: "a.example", Fingerprint: "chrome",
				PublicKey: "pub", ShortID: "ab", Flow: "xtls-rprx-vision", UUID: "11111111-1111-1111-1111-111111111111", Enabled: true},
			{ID: "srv_b", Protocol: "vmess", Host: "b.example", Port: 443, Transport: "ws",
				Security: "tls", SNI: "b.example", Path: "/ws", HostHeader: "b.example",
				UUID: "22222222-2222-2222-2222-222222222222", Enabled: true},
			{ID: "srv_c", Protocol: "trojan", Host: "c.example", Port: 8443, Transport: "tcp",
				Security: "tls", SNI: "c.example", Password: "secret", Enabled: true},
		},
		Strategy:        "random",
		APIListen:       DefaultAPIListen,
		DirectOnFailure: true,
		Ruleset: profiles.Ruleset{
			ProfileID:      "prf_default",
			Mode:           profiles.ModeGlobalProxy,
			DomainStrategy: profiles.StrategyIPIfNonMac,
			DefaultAction:  profiles.ActionProxy,
			Rules: []profiles.CompiledRule{
				{ID: "r1", Action: profiles.ActionDirect, ExactDomains: []string{"direct.example"}},
				{ID: "r2", Action: profiles.ActionProxy, GeoSite: &profiles.GeoRef{DatasetID: profiles.DefaultGeoSiteDatasetID, Category: "netflix"}},
			},
		},
	}
}

func TestBuildCompleteConfigForAllProtocols(t *testing.T) {
	cfg, err := NewCompiler().BuildConfig(baseInput())
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	if len(cfg.Outbounds) != 5 {
		t.Fatalf("expected 3 server outbounds plus direct and blackhole, got %d", len(cfg.Outbounds))
	}
	protocols := map[string]string{}
	for _, o := range cfg.Outbounds {
		protocols[o.Tag] = o.Protocol
	}
	if protocols[ServerTag("srv_a")] != "vless" || protocols[ServerTag("srv_b")] != "vmess" ||
		protocols[ServerTag("srv_c")] != "trojan" {
		t.Fatalf("unexpected protocols: %+v", protocols)
	}
	if protocols[DirectTag] != "freedom" || protocols[BlackholeTag] != "blackhole" {
		t.Fatal("technical outbounds missing")
	}
	last := cfg.Routing.Rules[len(cfg.Routing.Rules)-1]
	if last.BalancerTag != BalancerTag {
		t.Fatal("catch-all does not lead to the balancer")
	}
	if cfg.Routing.Balancers[0].FallbackTag != DirectTag {
		t.Fatal("direct_on_failure=true must fall back to DIRECT")
	}
	if cfg.API == nil || cfg.API.Listen != DefaultAPIListen || cfg.Observatory == nil {
		t.Fatal("api or observatory block missing")
	}
}

// M-10: domain maps to Xray full: (exact domain), suffix maps to domain:
// (the domain and all its subdomains). A leading dot is accepted only for
// suffix and is removed before compilation. The two types no longer compile
// identically.
func TestDomainAndSuffixCompileToDistinctXrayMatchers(t *testing.T) {
	in := baseInput()
	in.Ruleset.Rules = []profiles.CompiledRule{
		{ID: "d1", Action: profiles.ActionDirect, ExactDomains: []string{"example.org"}},
		{ID: "d2", Action: profiles.ActionProxy, DomainSuffixes: []string{".example.net", "Example.COM"}},
	}
	cfg, err := NewCompiler().BuildConfig(in)
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	var got []string
	for _, rule := range cfg.Routing.Rules {
		got = append(got, rule.Domain...)
	}
	want := []string{"full:example.org", "domain:example.net", "domain:Example.COM"}
	if len(got) != len(want) {
		t.Fatalf("domain rules = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("domain rules = %v, want %v", got, want)
		}
	}
	if got[0] == got[1] {
		t.Fatalf("domain and suffix still compile identically: %q", got[0])
	}
}

func TestExactAndSuffixANDCompilesOnlyIntersectionDomains(t *testing.T) {
	p := profiles.Profile{
		ID: "prf_and", Name: "AND", Mode: profiles.ModeSelective,
		DefaultAction: profiles.ActionDirect, DomainStrategy: profiles.StrategyAsIs,
		Rules: []profiles.Rule{
			{ID: "exact-suffix", Action: profiles.ActionBlock,
				ExactDomains:   []string{"a.example.com", "b.example.com", "other.example.org"},
				DomainSuffixes: []string{"example.com"}, Ports: []profiles.PortRange{{From: 443, To: 443}}},
			{ID: "exact-suffix-empty", Action: profiles.ActionProxy,
				ExactDomains: []string{"none.example.org"}, DomainSuffixes: []string{"example.com"}},
		},
	}
	set, err := p.Compile()
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	in := baseInput()
	in.Ruleset = set
	cfg, err := NewCompiler().BuildConfig(in)
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	if len(cfg.Routing.Rules) != 2 {
		t.Fatalf("expected one authored rule plus catch-all, got %+v", cfg.Routing.Rules)
	}
	got := cfg.Routing.Rules[0]
	if strings.Join(got.Domain, ",") != "full:a.example.com,full:b.example.com" || got.Port != "443" ||
		got.OutboundTag != BlackholeTag {
		t.Fatalf("exact+suffix AND compiled to OR or lost port/action: %+v", got)
	}
	if strings.Contains(strings.Join(got.Domain, ","), "domain:") {
		t.Fatalf("exact+suffix AND must not emit a suffix matcher: %+v", got.Domain)
	}
}

func TestBuildIsDeterministic(t *testing.T) {
	a, err := NewCompiler().BuildConfig(baseInput())
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	b, err := NewCompiler().BuildConfig(baseInput())
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	ab, _ := a.Marshal()
	bb, _ := b.Marshal()
	if !bytes.Equal(ab, bb) {
		t.Fatal("identical inputs produced different JSON")
	}
}

func TestDirectOnFailureFalseUsesBlackhole(t *testing.T) {
	in := baseInput()
	in.DirectOnFailure = false
	cfg, err := NewCompiler().BuildConfig(in)
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	if cfg.Routing.Balancers[0].FallbackTag != BlackholeTag {
		t.Fatalf("expected blackhole fallback, got %q", cfg.Routing.Balancers[0].FallbackTag)
	}
}

func TestManualOverrideNarrowsSelector(t *testing.T) {
	in := baseInput()
	in.ManualServerID = "srv_b"
	cfg, err := NewCompiler().BuildConfig(in)
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	sel := cfg.Routing.Balancers[0].Selector
	if len(sel) != 1 || sel[0] != ServerTag("srv_b") {
		t.Fatalf("selector not narrowed: %+v", sel)
	}
}

func TestManualOverridePrefixCollisionRejected(t *testing.T) {
	in := baseInput()
	in.Servers = append(in.Servers, ServerSpec{ID: "srv_a-2", Protocol: "trojan", Host: "d.example",
		Port: 443, Transport: "tcp", Security: "tls", SNI: "d.example", Password: "x", Enabled: true})
	in.ManualServerID = "srv_a"
	if _, err := NewCompiler().BuildConfig(in); err == nil {
		t.Fatal("expected a prefix-collision invariant failure")
	}
}

func TestGlobalDirectMakesCatchAllDirect(t *testing.T) {
	in := baseInput()
	in.Ruleset.Mode = profiles.ModeGlobalDirect
	in.Ruleset.DefaultAction = profiles.ActionDirect
	in.Ruleset.Rules = nil
	cfg, err := NewCompiler().BuildConfig(in)
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	last := cfg.Routing.Rules[len(cfg.Routing.Rules)-1]
	if last.OutboundTag != DirectTag {
		t.Fatal("catch-all must be DIRECT when global_proxy is false")
	}
}

func TestNoEnabledServerRejected(t *testing.T) {
	in := baseInput()
	for i := range in.Servers {
		in.Servers[i].Enabled = false
	}
	if _, err := NewCompiler().BuildConfig(in); err == nil {
		t.Fatal("expected an error for an empty enabled server set")
	}
}

func TestAPIListenConstraints(t *testing.T) {
	bad := []string{"", "localhost:18085", "0.0.0.0:18085", "[::1]:18085", "192.168.1.1:18085",
		"/tmp/api.sock", "127.0.0.1:0", "127.0.0.1:99999"}
	for _, listen := range bad {
		in := baseInput()
		in.APIListen = listen
		if _, err := NewCompiler().BuildConfig(in); err == nil {
			t.Fatalf("api.listen %q was accepted", listen)
		}
	}
}

func TestGeneratedJSONShape(t *testing.T) {
	in := baseInput()
	cfg, err := NewCompiler().BuildConfig(in)
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	body, err := cfg.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if _, ok := doc["observatory"]; !ok {
		t.Fatal("observatory block missing from JSON")
	}
	cfgOut, err := NewCompiler().BuildConfig(in)
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	if len(cfgOut.Inbounds) != 1 {
		t.Fatalf("generated config must contain exactly one transparent inbound, got %d", len(cfgOut.Inbounds))
	}
	ib := cfgOut.Inbounds[0]
	if ib.Tag != TProxyInboundTag || ib.Listen != TProxyListenAddress || ib.Port != TProxyListenPort || ib.Protocol != "dokodemo-door" {
		t.Fatalf("unexpected transparent inbound: %+v", ib)
	}
	if ib.Settings["followRedirect"] != true || ib.Settings["network"] != "tcp,udp" {
		t.Fatalf("unexpected transparent inbound settings: %+v", ib.Settings)
	}
	if ib.StreamSettings == nil || ib.StreamSettings.Sockopt == nil || ib.StreamSettings.Sockopt.TProxy != "tproxy" {
		t.Fatalf("transparent inbound missing sockopt.tproxy: %+v", ib.StreamSettings)
	}
	if ib.Sniffing == nil || !ib.Sniffing.Enabled || !ib.Sniffing.RouteOnly || !validSniffing(ib.Sniffing) {
		t.Fatalf("transparent inbound missing D-45 routeOnly sniffing: %+v", ib.Sniffing)
	}
	if !strings.Contains(string(body), "\"tproxy\": \"tproxy\"") || !strings.Contains(string(body), "\"followRedirect\": true") {
		t.Fatalf("marshalled config lacks transparent inbound fields: %s", body)
	}
	for _, needle := range []string{`"sniffing"`, `"enabled": true`, `"routeOnly": true`, `"http"`, `"tls"`, `"quic"`} {
		if !strings.Contains(string(body), needle) {
			t.Fatalf("marshalled config lacks sniffing field %s: %s", needle, body)
		}
	}
	cfgBad := *cfgOut
	inbounds := append([]Inbound(nil), cfgOut.Inbounds...)
	inbounds[0].Sniffing = nil
	cfgBad.Inbounds = inbounds
	if err := CheckInvariants(&cfgBad, in); err == nil {
		t.Fatal("configuration without required sniffing passed invariants")
	}
	inbounds[0].Sniffing = &SniffingConfig{Enabled: true, DestOverride: []string{"http", "tls", "quic"}, RouteOnly: false}
	if err := CheckInvariants(&cfgBad, in); err == nil {
		t.Fatal("sniffing without routeOnly passed invariants")
	}
}

func TestTask214RoutingConditionMatrixOrderAndDefaults(t *testing.T) {
	in := baseInput()
	in.Ruleset.Rules = []profiles.CompiledRule{
		{ID: "r1", Action: profiles.ActionDirect, ExactDomains: []string{"exact.example"}},
		{ID: "r2", Action: profiles.ActionProxy, DomainSuffixes: []string{".suffix.example"}},
		{ID: "r3", Action: profiles.ActionDirect, IPs: []string{"203.0.113.0/24"}},
		{ID: "r4", Action: profiles.ActionProxy, GeoIP: &profiles.GeoRef{DatasetID: profiles.DefaultGeoIPDatasetID, Category: "ru"}},
		{ID: "r5", Action: profiles.ActionDirect, GeoSite: &profiles.GeoRef{DatasetID: profiles.DefaultGeoSiteDatasetID, Category: "category-ru"}},
		{ID: "r6", Action: profiles.ActionProxy, Ports: []profiles.PortRange{{From: 8443, To: 8443}}},
	}
	cfg, err := NewCompiler().BuildConfig(in)
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	rules := cfg.Routing.Rules
	if len(rules) != 7 {
		t.Fatalf("expected 6 authored rules and one explicit catch-all, got %d", len(rules))
	}
	type wantRule struct {
		domain, ip         []string
		port               string
		outbound, balancer string
	}
	want := []wantRule{
		{domain: []string{"full:exact.example"}, outbound: "direct"},
		{domain: []string{"domain:suffix.example"}, balancer: BalancerTag},
		{ip: []string{"203.0.113.0/24"}, outbound: "direct"},
		{ip: []string{"ext:ovpnmngr_geoip_system_geoip.dat:ru"}, balancer: BalancerTag},
		{domain: []string{"ext:ovpnmngr_geosite_system_geosite.dat:category-ru"}, outbound: "direct"},
		{port: "8443", balancer: BalancerTag},
		{balancer: BalancerTag},
	}
	for i, w := range want {
		r := rules[i]
		if strings.Join(r.Domain, ",") != strings.Join(w.domain, ",") ||
			strings.Join(r.IP, ",") != strings.Join(w.ip, ",") || r.Port != w.port ||
			r.OutboundTag != w.outbound || r.BalancerTag != w.balancer {
			t.Fatalf("rule %d = %+v, want %+v", i, r, w)
		}
	}
	body, err := cfg.Marshal()
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if _, ok := doc["dns"]; ok {
		t.Fatal("Phase 6 configuration must not emit a top-level dns section")
	}
	routing, ok := doc["routing"].(map[string]any)
	if !ok || routing["domainStrategy"] != profiles.StrategyIPIfNonMac {
		t.Fatalf("routing.domainStrategy missing or wrong: %+v", doc["routing"])
	}

	in.Ruleset.DefaultAction = profiles.ActionDirect
	cfg, err = NewCompiler().BuildConfig(in)
	if err != nil {
		t.Fatalf("BuildConfig global_proxy=false: %v", err)
	}
	last := cfg.Routing.Rules[len(cfg.Routing.Rules)-1]
	if last.OutboundTag != DirectTag || last.BalancerTag != "" {
		t.Fatalf("default_action=direct must emit an explicit DIRECT catch-all, got %+v", last)
	}
}

func TestTask214DomainStrategyStrictAndNoDNS(t *testing.T) {
	for _, strategy := range []string{profiles.StrategyAsIs, profiles.StrategyIPIfNonMac, profiles.StrategyIPOnDemand} {
		in := baseInput()
		in.Ruleset.DomainStrategy = strategy
		cfg, err := NewCompiler().BuildConfig(in)
		if err != nil {
			t.Fatalf("domainStrategy %q rejected: %v", strategy, err)
		}
		if cfg.Routing.DomainStrategy != strategy {
			t.Fatalf("domainStrategy = %q, want %q", cfg.Routing.DomainStrategy, strategy)
		}
		body, err := cfg.Marshal()
		if err != nil {
			t.Fatalf("Marshal: %v", err)
		}
		var doc map[string]any
		if err := json.Unmarshal(body, &doc); err != nil {
			t.Fatalf("invalid JSON: %v", err)
		}
		routing, ok := doc["routing"].(map[string]any)
		if !ok || routing["domainStrategy"] != strategy {
			t.Fatalf("routing.domainStrategy for %q = %+v", strategy, doc["routing"])
		}
		if _, ok := doc["dns"]; ok {
			t.Fatalf("domainStrategy %q emitted a top-level dns section", strategy)
		}
	}
	for _, bad := range []string{"", "Asis", "IPIfNonMatch2", "IPOnDemand ", "unknown"} {
		in := baseInput()
		in.Ruleset.DomainStrategy = bad
		if _, err := NewCompiler().BuildConfig(in); err == nil {
			t.Fatalf("invalid domainStrategy %q accepted", bad)
		}
	}
}

func TestValidateMissingBinaryAndEmptyConfig(t *testing.T) {
	m := NewProcessManager(ProcessOptions{BinaryPath: filepath.Join(t.TempDir(), "missing-xray")})
	if err := m.Validate(context.Background(), nil); err == nil {
		t.Fatal("empty configuration accepted")
	}
	if err := m.Validate(context.Background(), []byte("{}")); err == nil {
		t.Fatal("missing xray binary accepted")
	}
}

func TestValidateRunsPinnedBinaryArguments(t *testing.T) {
	dir := t.TempDir()
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("no /bin/sh on this host")
	}
	script := filepath.Join(dir, "fake-xray")
	// The fake binary records its arguments and accepts only the expected call.
	body := "#!/bin/sh\n[ \"$1\" = run ] && [ \"$2\" = -test ] && [ \"$3\" = -config ] || exit 7\ntest -s \"$4\" || exit 8\nexit 0\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatalf("write fake binary: %v", err)
	}
	m := NewProcessManager(ProcessOptions{BinaryPath: script})
	if err := m.Validate(context.Background(), []byte(`{"outbounds":[]}`)); err != nil {
		t.Fatalf("Validate with the expected arguments: %v", err)
	}
}

func TestGeoDataNativeBlockAndExternalDatasetPrefix(t *testing.T) {
	in := baseInput()
	in.Ruleset.Rules = []profiles.CompiledRule{
		{ID: "site", Action: profiles.ActionProxy, GeoSite: &profiles.GeoRef{DatasetID: "user_site", Category: "youtube"}},
		{ID: "ip", Action: profiles.ActionDirect, GeoIP: &profiles.GeoRef{DatasetID: "system_geoip", Category: "private"}},
	}
	in.GeoData = &GeoDataInput{
		Files:  map[string]string{"user_site": "ovpnmngr_geosite_user_site.dat"},
		Assets: []GeoDataAsset{{URL: "https://example.invalid/user_site.dat.gz", File: "ovpnmngr_geosite_user_site.dat"}},
	}
	cfg, err := NewCompiler().BuildConfig(in)
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	if len(cfg.Routing.Rules) != 3 || cfg.Routing.Rules[0].Domain[0] != "ext:ovpnmngr_geosite_user_site.dat:youtube" ||
		cfg.Routing.Rules[1].IP[0] != "ext:ovpnmngr_geoip_system_geoip.dat:private" {
		t.Fatalf("unexpected rules: %+v", cfg.Routing.Rules)
	}
	if cfg.GeoData == nil || cfg.GeoData.Cron != DefaultGeoDataCron || cfg.GeoData.Outbound != DefaultGeoDataOut ||
		len(cfg.GeoData.Assets) != 1 || cfg.GeoData.Assets[0].File != "ovpnmngr_geosite_user_site.dat" {
		t.Fatalf("unexpected geodata block: %+v", cfg.GeoData)
	}

	bad := baseInput()
	bad.Ruleset.Rules = []profiles.CompiledRule{{ID: "x", Action: profiles.ActionProxy,
		GeoSite: &profiles.GeoRef{DatasetID: "missing", Category: "youtube"}}}
	if _, err := NewCompiler().BuildConfig(bad); err == nil {
		t.Fatal("unknown geodata dataset must fail compilation")
	}
}
