package geodata

import (
	"context"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func TestRealPinnedAssetResolverExactIntersections(t *testing.T) {
	ctx := context.Background()
	lib, _, _ := newTestLibrary(t)
	if err := lib.Start(ctx); err != nil {
		t.Fatal(err)
	}
	copyRealPinnedAssets(t, lib)
	if PinnedRelease != "20261230232635" || PinnedCommit != "0f8082e3b11bbe8ee65f26de86cbd2e0d510c983" {
		t.Fatalf("unexpected pinned asset identity: %s / %s", PinnedRelease, PinnedCommit)
	}
	siteRef := func(cat string) profiles.GeoRef {
		return profiles.GeoRef{DatasetID: "system_geosite", Category: cat}
	}
	ipRef := func(cat string) profiles.GeoRef {
		return profiles.GeoRef{DatasetID: "system_geoip", Category: cat}
	}
	cav, err := lib.GeoSiteEntries(ctx, siteRef("CAVPORN"))
	if err != nil {
		t.Fatalf("CAVPORN entries: %v", err)
	}
	foundRegex := false
	for _, e := range cav {
		if e.Type == "regex" && strings.Contains(e.Value, "cav1") {
			foundRegex = true
		}
	}
	if !foundRegex {
		t.Fatalf("real CAVPORN category lacks expected regex entry: %+v", cav)
	}
	pure, err := lib.GeoSiteEntries(ctx, siteRef("0X0"))
	if err != nil || len(pure) != 1 || pure[0].Type != "domain" || pure[0].Value != "0x0.st" {
		t.Fatalf("real 0X0 category = %+v err=%v", pure, err)
	}
	full, err := lib.GeoSiteEntries(ctx, siteRef("CHINAPOWER"))
	if err != nil || len(full) != 1 || full[0].Type != "full" || full[0].Value != "chinapower.csis.org" {
		t.Fatalf("real CHINAPOWER category = %+v err=%v", full, err)
	}
	google, err := lib.GeoSiteEntries(ctx, siteRef("GOOGLE"))
	if err != nil {
		t.Fatalf("GOOGLE entries: %v", err)
	}
	hasGoogleRegex, hasGoogleDomain := false, false
	for _, e := range google {
		if e.Type == "regex" {
			hasGoogleRegex = true
		}
		if e.Type == "domain" && e.Value == "google.com" {
			hasGoogleDomain = true
		}
	}
	if !hasGoogleRegex || !hasGoogleDomain {
		t.Fatalf("real GOOGLE category must contain regex entries and domain google.com: regex=%v domain=%v entries=%d", hasGoogleRegex, hasGoogleDomain, len(google))
	}
	private, err := lib.GeoIPPrefixes(ctx, ipRef("PRIVATE"))
	if err != nil {
		t.Fatalf("PRIVATE prefixes: %v", err)
	}
	has127, has10 := false, false
	for _, p := range private.Prefixes {
		if p == "127.0.0.0/8" {
			has127 = true
		}
		if p == "10.0.0.0/8" {
			has10 = true
		}
	}
	if !has127 || !has10 || private.Reverse {
		t.Fatalf("real PRIVATE category unexpected: %+v", private)
	}

	base := profiles.Profile{Name: "Real intersections", Mode: profiles.ModeSelective,
		DefaultAction: profiles.ActionDirect, DomainStrategy: profiles.StrategyIPIfNonMatch}
	p := base
	p.Rules = []profiles.Rule{
		{ID: "exact", Action: profiles.ActionProxy,
			ExactDomains: []string{"cavporn.com", "cav102.com", "not-cav.example"},
			GeoSite:      &profiles.GeoRef{DatasetID: "system_geosite", Category: "CAVPORN"},
			Ports:        []profiles.PortRange{{From: 443, To: 443}}},
		{ID: "suffix-domain", Action: profiles.ActionBlock,
			DomainSuffixes: []string{"0x0.st"},
			GeoSite:        &profiles.GeoRef{DatasetID: "system_geosite", Category: "0X0"}},
		{ID: "suffix-full", Action: profiles.ActionBlock,
			DomainSuffixes: []string{"csis.org"},
			GeoSite:        &profiles.GeoRef{DatasetID: "system_geosite", Category: "CHINAPOWER"}},
		{ID: "ip", Action: profiles.ActionProxy,
			IPs:   []string{"127.0.0.0/8", "10.0.0.0/7", "8.8.8.8/32"},
			GeoIP: &profiles.GeoRef{DatasetID: "system_geoip", Category: "PRIVATE"},
			Ports: []profiles.PortRange{{From: 1000, To: 2000}}},
		{ID: "tail", Action: profiles.ActionDirect, ExactDomains: []string{"tail.example"}},
	}
	set, err := p.CompileWith(ctx, lib)
	if err != nil {
		t.Fatalf("CompileWith real assets: %v", err)
	}
	if len(set.Rules) != 5 {
		t.Fatalf("real ruleset = %+v", set.Rules)
	}
	if set.Rules[0].GeoSite != nil || len(set.Rules[0].ExactDomains) != 2 ||
		set.Rules[0].ExactDomains[0] != "cavporn.com" || set.Rules[0].ExactDomains[1] != "cav102.com" ||
		len(set.Rules[0].Ports) != 1 || set.Rules[0].Ports[0].From != 443 || set.Rules[0].Action != profiles.ActionProxy {
		t.Fatalf("real exact+GeoSite = %+v", set.Rules[0])
	}
	if set.Rules[1].GeoSite != nil || len(set.Rules[1].DomainSuffixes) != 1 || set.Rules[1].DomainSuffixes[0] != "0x0.st" || set.Rules[1].Action != profiles.ActionBlock {
		t.Fatalf("real suffix+GeoSite domain = %+v", set.Rules[1])
	}
	if set.Rules[2].GeoSite != nil || len(set.Rules[2].ExactDomains) != 1 || set.Rules[2].ExactDomains[0] != "chinapower.csis.org" {
		t.Fatalf("real suffix+GeoSite full = %+v", set.Rules[2])
	}
	if set.Rules[3].GeoIP != nil || len(set.Rules[3].IPs) != 2 || set.Rules[3].IPs[0] != "10.0.0.0/8" ||
		set.Rules[3].IPs[1] != "127.0.0.0/8" || len(set.Rules[3].Ports) != 1 || set.Rules[3].Action != profiles.ActionProxy {
		t.Fatalf("real IP+GeoIP = %+v", set.Rules[3])
	}
	if set.Rules[4].ID != "tail" || set.Rules[4].Action != profiles.ActionDirect {
		t.Fatalf("real tail order = %+v", set.Rules[4])
	}

	// GOOGLE contains regex entries, but domain google.com covers the whole
	// requested google.com suffix, so the specific intersection is exact and
	// must not be rejected merely because the category has regex entries.
	covered := base
	covered.Rules = []profiles.Rule{{ID: "google-covered", Action: profiles.ActionBlock,
		DomainSuffixes: []string{"google.com"},
		GeoSite:        &profiles.GeoRef{DatasetID: "system_geosite", Category: "GOOGLE"},
		Ports:          []profiles.PortRange{{From: 443, To: 443}}}}
	coveredSet, err := covered.CompileWith(ctx, lib)
	if err != nil {
		t.Fatalf("GOOGLE suffix google.com covered by domain google.com must compile: %v", err)
	}
	if len(coveredSet.Rules) != 1 || coveredSet.Rules[0].GeoSite != nil ||
		len(coveredSet.Rules[0].DomainSuffixes) != 1 || coveredSet.Rules[0].DomainSuffixes[0] != "google.com" ||
		len(coveredSet.Rules[0].Ports) != 1 || coveredSet.Rules[0].Ports[0].From != 443 {
		t.Fatalf("GOOGLE covered rule = %+v", coveredSet.Rules)
	}

	// GOOGLE regex entries are end-anchored with fixed googlevideo/ngstr
	// literal tails, proven disjoint from unrelated.test; no full/domain entry
	// intersects it, so the exact intersection is empty and the rule is
	// eliminated instead of rejected merely for the presence of regex entries.
	uncovered := base
	uncovered.Rules = []profiles.Rule{
		{ID: "google-uncovered", Action: profiles.ActionBlock,
			DomainSuffixes: []string{"unrelated.test"},
			GeoSite:        &profiles.GeoRef{DatasetID: "system_geosite", Category: "GOOGLE"}},
		{ID: "google-uncovered-tail", Action: profiles.ActionDirect, ExactDomains: []string{"tail.example"}},
	}
	uncoveredSet, err := uncovered.CompileWith(ctx, lib)
	if err != nil {
		t.Fatalf("GOOGLE suffix with only disjoint regex entries must compile to empty: %v", err)
	}
	if len(uncoveredSet.Rules) != 1 || uncoveredSet.Rules[0].ID != "google-uncovered-tail" {
		t.Fatalf("GOOGLE disjoint-regex empty intersection was not eliminated: %+v", uncoveredSet.Rules)
	}

	// A suffix that the real GOOGLE regex entries may intersect (their fixed
	// .googlevideo.com tail ends with .com) is rejected for that specific rule
	// with rule/dataset/category/suffix/matcher-entry evidence.
	bad := base
	bad.Rules = []profiles.Rule{{ID: "google-intersecting", Action: profiles.ActionBlock,
		DomainSuffixes: []string{"com"},
		GeoSite:        &profiles.GeoRef{DatasetID: "system_geosite", Category: "GOOGLE"}}}
	if _, err := bad.CompileWith(ctx, lib); !vmerrors.Is(err, vmerrors.CodeValidation) ||
		!strings.Contains(err.Error(), "google-intersecting") ||
		!strings.Contains(err.Error(), "system_geosite:GOOGLE") || !strings.Contains(err.Error(), "regex") ||
		!strings.Contains(err.Error(), "googlevideo") || !strings.Contains(err.Error(), "com") {
		t.Fatalf("potentially intersecting GOOGLE suffix+GeoSite must fail with rule/category/suffix/regex-entry evidence, got %v", err)
	}
	if _, err := lib.GeoSiteEntries(ctx, siteRef("NO_SUCH_CATEGORY")); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("missing category error = %v", err)
	}
	if _, err := lib.GeoIPPrefixes(ctx, ipRef("NO_SUCH_CATEGORY")); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("missing geoip category error = %v", err)
	}
}

func TestRealPinnedGeoSiteSubstrEvidenceAndCoverage(t *testing.T) {
	ctx := context.Background()
	lib, _, _ := newTestLibrary(t)
	if err := lib.Start(ctx); err != nil {
		t.Fatal(err)
	}
	copyRealPinnedAssets(t, lib)
	ref := profiles.GeoRef{DatasetID: "system_geosite", Category: "GFWLIST-CN"}
	entries, err := lib.GeoSiteEntries(ctx, ref)
	if err != nil {
		t.Fatalf("GFWLIST-CN entries: %v", err)
	}
	hasSubstr, hasGoogleDomain := false, false
	for _, e := range entries {
		if e.Type == "substr" && e.Value == ".pimg.tw" {
			hasSubstr = true
		}
		if e.Type == "domain" && e.Value == "google.com" {
			hasGoogleDomain = true
		}
	}
	if !hasSubstr || !hasGoogleDomain {
		t.Fatalf("real GFWLIST-CN lacks expected substr/domain evidence: substr=%v domain=%v entries=%d", hasSubstr, hasGoogleDomain, len(entries))
	}

	base := profiles.Profile{Name: "Real substr", Mode: profiles.ModeSelective,
		DefaultAction: profiles.ActionDirect, DomainStrategy: profiles.StrategyAsIs}
	p := base
	p.Rules = []profiles.Rule{
		{ID: "substr-covered", Action: profiles.ActionBlock,
			DomainSuffixes: []string{"sub.pimg.tw"}, GeoSite: &ref,
			Ports: []profiles.PortRange{{From: 443, To: 443}}},
		{ID: "domain-covered-unrelated-substr", Action: profiles.ActionBlock,
			DomainSuffixes: []string{"google.com"}, GeoSite: &ref},
	}
	set, err := p.CompileWith(ctx, lib)
	if err != nil {
		t.Fatalf("real GFWLIST-CN covered rules must compile exactly: %v", err)
	}
	if len(set.Rules) != 2 || set.Rules[0].GeoSite != nil || set.Rules[0].DomainSuffixes[0] != "sub.pimg.tw" ||
		set.Rules[0].Action != profiles.ActionBlock || set.Rules[0].Ports[0].From != 443 ||
		set.Rules[1].GeoSite != nil || set.Rules[1].DomainSuffixes[0] != "google.com" {
		t.Fatalf("real substr covered rules = %+v", set.Rules)
	}

	// The real substr entry .pimg.tw does not cover the apex suffix pimg.tw
	// (substr requires the leading dot) and no category entry covers it; the
	// specific rule must be rejected with dataset/category/substr evidence.
	apex := base
	apex.Rules = []profiles.Rule{{ID: "substr-apex", Action: profiles.ActionBlock,
		DomainSuffixes: []string{"pimg.tw"}, GeoSite: &ref}}
	if _, err := apex.CompileWith(ctx, lib); !vmerrors.Is(err, vmerrors.CodeValidation) ||
		!strings.Contains(err.Error(), "substr-apex") ||
		!strings.Contains(err.Error(), "system_geosite:GFWLIST-CN") || !strings.Contains(err.Error(), "substr") ||
		!strings.Contains(err.Error(), ".pimg.tw") || !strings.Contains(err.Error(), "pimg.tw") {
		t.Fatalf("real substr apex intersection must fail with rule/category/entry/substr evidence, got %v", err)
	}
}
