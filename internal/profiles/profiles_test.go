package profiles

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

type memStore struct {
	files    map[string][]byte
	failName string
	fail     bool
	readFail string
}

func newMemStore() *memStore { return &memStore{files: map[string][]byte{}} }

func (m *memStore) Read(name string) ([]byte, error) {
	if m.readFail == name {
		return nil, errors.New("injected read failure at /etc/vpnmanager/assignments.json")
	}
	if body, ok := m.files[name]; ok {
		return body, nil
	}
	return nil, vmerrors.New(vmerrors.CodeNotFound, "test.read", "missing")
}

func (m *memStore) WriteAtomicOutcome(name string, data []byte, perm os.FileMode) (storage.WriteOutcome, error) {
	if m.fail && m.failName == name {
		return storage.WriteNotPublished, errors.New("injected write failure")
	}
	m.files[name] = append([]byte(nil), data...)
	return storage.WritePublished, nil
}

func newManager(t *testing.T) (*Manager, *memStore) {
	t.Helper()
	store := newMemStore()
	mgr, err := New(Options{Store: nil})
	if err == nil || !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("New without storage: got %v", err)
	}
	_ = mgr
	fs := &fileStore{store: store}
	return &Manager{fs: fs}, store
}

func TestStartPublishesBuiltinProfiles(t *testing.T) {
	m, _ := newManager(t)
	if err := m.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	items, err := m.List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected default and restricted profiles, got %d", len(items))
	}
	got, err := m.Get(context.Background(), "prf_restricted")
	if err != nil {
		t.Fatalf("Get restricted: %v", err)
	}
	if !got.Restricted || got.Name != "Restricted" || got.Mode != ModeGlobalProxy {
		t.Fatalf("unexpected restricted profile: %+v", got)
	}
	def, err := m.Get(context.Background(), "prf_default")
	if err != nil || def.Mode != ModeGlobalProxy || def.DefaultAction != ActionProxy {
		t.Fatalf("unexpected default profile: %+v err=%v", def, err)
	}
}

func TestSaveValidationRevisionAndRestrictedProtection(t *testing.T) {
	m, _ := newManager(t)
	ctx := context.Background()
	if err := m.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	badName := Profile{Name: "broken", Mode: ModeSelective, DefaultAction: ActionDirect, DomainStrategy: StrategyAsIs}
	badName.Rules = []Rule{{ID: "r1", Action: ActionProxy}}
	if _, err := m.Save(ctx, badName, 0); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("unknown/missing matcher validation: got %v", err)
	}
	badRule := Profile{Name: "bad rule", Mode: ModeSelective, DefaultAction: ActionDirect, DomainStrategy: StrategyAsIs,
		Rules: []Rule{{ID: "r1", Action: ActionBlock}}}
	if _, err := m.Save(ctx, badRule, 0); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("empty rule validation: got %v", err)
	}

	saved, err := m.Save(ctx, Profile{
		Name: "Custom", Mode: ModeSelective, DefaultAction: ActionDirect,
		DomainStrategy: StrategyAsIs,
		Rules: []Rule{
			{ID: "exact", Action: ActionDirect, ExactDomains: []string{"direct.example"}},
			{ID: "suffix", Action: ActionProxy, DomainSuffixes: []string{"example.org"}, Ports: []PortRange{{From: 443, To: 443}}},
			{ID: "site", Action: ActionBlock, GeoSite: &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "category-ads-all"}},
		},
	}, 0)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if saved.ID == "" || saved.Revision != 1 || saved.State != StateSaved {
		t.Fatalf("unexpected saved profile: %+v", saved)
	}
	if _, err := m.Save(ctx, Profile{ID: saved.ID, Name: "again", Mode: ModeSelective, DefaultAction: ActionDirect, DomainStrategy: StrategyAsIs}, 99); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("revision conflict: got %v", err)
	}
	if _, err := m.Save(ctx, Profile{ID: "prf_restricted", Name: "x", Mode: ModeGlobalProxy, DefaultAction: ActionProxy, DomainStrategy: StrategyAsIs}, 0); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("restricted save: got %v", err)
	}
	if err := m.Remove(ctx, "prf_restricted"); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("restricted remove: got %v", err)
	}
	if err := m.Remove(ctx, "prf_default"); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("default remove: got %v", err)
	}
}

func TestCompilePreservesOrderSemanticsAndRejectsFlatRuleAmbiguity(t *testing.T) {
	p := Profile{Name: "Ordered", Mode: ModeSelective, DefaultAction: ActionDirect, DomainStrategy: StrategyIPOnDemand,
		Rules: []Rule{
			{ID: "r1", Action: ActionProxy, DomainSuffixes: []string{"a.example", "b.example"}, IPs: []string{"203.0.113.0/24"}, Ports: []PortRange{{From: 80, To: 443}}},
			{ID: "r2", Action: ActionDirect, ExactDomains: []string{"direct.example"}},
			{ID: "r3", Action: ActionBlock, GeoIP: &GeoRef{DatasetID: DefaultGeoIPDatasetID, Category: "private"}},
			{ID: "r4", Action: ActionBlock, GeoSite: &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "category-ads-all"}},
		}}
	p.Normalize()
	set, err := p.Compile()
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if set.DomainStrategy != StrategyIPOnDemand || set.DefaultAction != ActionDirect || len(set.Rules) != 4 {
		t.Fatalf("unexpected ruleset: %+v", set)
	}
	if set.Rules[0].ID != "r1" || len(set.Rules[0].DomainSuffixes) != 2 || set.Rules[0].IPs[0] != "203.0.113.0/24" ||
		set.Rules[0].Ports[0] != (PortRange{From: 80, To: 443}) || set.Rules[3].GeoSite.Category != "category-ads-all" {
		t.Fatalf("order or matcher values changed: %+v", set.Rules)
	}

	// Exact domain AND domain suffix is finite and reduces to the exact
	// domains that also match a suffix. It must not compile as a suffix OR.
	exactAndSuffix := p
	exactAndSuffix.Rules = []Rule{
		{ID: "intersection", Action: ActionProxy,
			ExactDomains:   []string{"a.example.com", "b.example.com", "other.example.org", "EXAMPLE.COM"},
			DomainSuffixes: []string{"example.com"}, Ports: []PortRange{{From: 443, To: 443}}},
		{ID: "empty", Action: ActionBlock,
			ExactDomains: []string{"none.example.org"}, DomainSuffixes: []string{"example.com"}},
	}
	set, err = exactAndSuffix.Compile()
	if err != nil {
		t.Fatalf("exact+suffix AND should compile exactly: %v", err)
	}
	if len(set.Rules) != 1 || len(set.Rules[0].ExactDomains) != 3 ||
		set.Rules[0].ExactDomains[0] != "a.example.com" || set.Rules[0].ExactDomains[1] != "b.example.com" ||
		set.Rules[0].ExactDomains[2] != "EXAMPLE.COM" ||
		len(set.Rules[0].DomainSuffixes) != 0 || len(set.Rules[0].Ports) != 1 {
		t.Fatalf("exact+suffix reduction lost AND semantics or ports: %+v", set.Rules)
	}

	// GeoSite AND a domain literal/suffix and GeoIP AND IPv4/CIDR remain
	// genuinely unrepresentable in one flat Xray rule and are rejected.
	for _, rule := range []Rule{
		{ID: "exact-geosite", Action: ActionProxy, ExactDomains: []string{"x.example"},
			GeoSite: &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "youtube"}},
		{ID: "suffix-geosite", Action: ActionProxy, DomainSuffixes: []string{"example"},
			GeoSite: &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "youtube"}},
		{ID: "ip-geoip", Action: ActionProxy, IPs: []string{"203.0.113.1"},
			GeoIP: &GeoRef{DatasetID: DefaultGeoIPDatasetID, Category: "private"}},
	} {
		ambiguous := p
		ambiguous.Rules = []Rule{rule}
		if _, err := ambiguous.Compile(); !vmerrors.Is(err, vmerrors.CodeValidation) {
			t.Fatalf("%s: expected validation rejection, got %v", rule.ID, err)
		}
	}
}

func TestProfileValidationModesStrategiesAndStrictJSON(t *testing.T) {
	cases := []Profile{
		{Name: "gp", Mode: ModeGlobalProxy, DefaultAction: ActionProxy, DomainStrategy: StrategyAsIs},
		{Name: "gd", Mode: ModeGlobalDirect, DefaultAction: ActionDirect, DomainStrategy: StrategyAsIs},
		{Name: "gp-mismatch", Mode: ModeGlobalProxy, DefaultAction: ActionDirect, DomainStrategy: StrategyAsIs},
		{Name: "gd-mismatch", Mode: ModeGlobalDirect, DefaultAction: ActionProxy, DomainStrategy: StrategyAsIs},
		{Name: "block-default", Mode: ModeSelective, DefaultAction: ActionBlock, DomainStrategy: StrategyAsIs},
		{Name: "bad-strategy", Mode: ModeSelective, DefaultAction: ActionDirect, DomainStrategy: "IPIfNonMatch2"},
		{Name: "bad-ipv6", Mode: ModeSelective, DefaultAction: ActionDirect, DomainStrategy: StrategyAsIs,
			Rules: []Rule{{ID: "r1", Action: ActionBlock, IPs: []string{"2001:db8::1"}}}},
		{Name: "bad-port", Mode: ModeSelective, DefaultAction: ActionDirect, DomainStrategy: StrategyAsIs,
			Rules: []Rule{{ID: "r1", Action: ActionBlock, Ports: []PortRange{{From: 0, To: 10}}}}},
		{Name: "bad-action", Mode: ModeSelective, DefaultAction: ActionDirect, DomainStrategy: StrategyAsIs,
			Rules: []Rule{{ID: "r1", Action: Action("reject"), ExactDomains: []string{"x.example"}}}},
	}
	for _, p := range cases {
		p.Normalize()
		err := p.Validate()
		wantOK := p.Name == "gp" || p.Name == "gd"
		if wantOK && err != nil {
			t.Fatalf("%s should validate: %v", p.Name, err)
		}
		if !wantOK && err == nil {
			t.Fatalf("%s should be rejected", p.Name)
		}
	}
	if _, err := ParseProfileJSON([]byte(`{"name":"x","mode":"selective","default_action":"direct","domain_strategy":"AsIs","route_order":["proxy"]}`)); err == nil {
		t.Fatal("unknown top-level field must be rejected")
	}
	okJSON := `{"name":"JSON","mode":"selective","default_action":"direct","domain_strategy":"AsIs",` +
		`"rules":[{"id":"r1","action":"proxy","domain_suffixes":["example.org"],"ports":[{"from":443,"to":443}]}]}`
	p, err := ParseProfileJSON([]byte(okJSON))
	if err != nil {
		t.Fatalf("ParseProfileJSON: %v", err)
	}
	if p.Name != "JSON" || len(p.Rules) != 1 || p.Rules[0].Ports[0].From != 443 || p.DomainStrategy != StrategyAsIs {
		t.Fatalf("unexpected parsed profile: %+v", p)
	}
}

func TestLegacyV1ProfilesMigrateDeterministically(t *testing.T) {
	m, store := newManager(t)
	store.files[ProfilesFile] = []byte(`{"schema_version":1,"profiles":[
		{"id":"prf_default","name":"Default","global_proxy":true,"domain_strategy":"AsIs","direct":[],"proxy":[]},
		{"id":"prf_legacy","name":"Legacy","domain_strategy":"IPOnDemand","route_order":["proxy","direct"],
		 "lists":{
		 "direct":[{"type":"domain","value":"direct.example"},{"type":"port","value":"443","port":443}],
		 "proxy":[{"type":"geosite","value":"netflix"},{"type":"suffix","value":"example.org"},{"type":"ip","value":"198.51.100.0/24"}]}}
	]}`)
	items, err := m.List(context.Background())
	if err != nil {
		t.Fatalf("List legacy: %v", err)
	}
	if len(items) != 2 {
		t.Fatalf("expected two profiles, got %d", len(items))
	}
	p, err := m.Get(context.Background(), "prf_legacy")
	if err != nil {
		t.Fatalf("Get legacy: %v", err)
	}
	if p.Mode != ModeSelective || p.DefaultAction != ActionDirect || p.DomainStrategy != StrategyIPOnDemand || len(p.Rules) != 5 {
		t.Fatalf("unexpected migrated profile: %+v", p)
	}
	if p.Rules[0].Action != ActionProxy || p.Rules[0].GeoSite == nil || p.Rules[0].GeoSite.Category != "netflix" ||
		p.Rules[1].Action != ActionProxy || p.Rules[1].DomainSuffixes[0] != "example.org" ||
		p.Rules[2].IPs[0] != "198.51.100.0/24" || p.Rules[3].Action != ActionDirect ||
		p.Rules[4].Ports[0].From != 443 || p.Rules[4].Action != ActionDirect {
		t.Fatalf("migration changed rule order or matchers: %+v", p.Rules)
	}
	ctx := context.Background()
	saved, err := m.Save(ctx, Profile{Name: "Round", Mode: ModeSelective, DefaultAction: ActionProxy,
		DomainStrategy: StrategyIPOnDemand, Rules: []Rule{{ID: "r1", Action: ActionDirect, ExactDomains: []string{"a.example"}}}}, 0)
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !strings.Contains(string(store.files[ProfilesFile]), `"schema_version": 2`) {
		t.Fatalf("expected schema v2 document: %s", store.files[ProfilesFile])
	}
	m2 := &Manager{fs: &fileStore{store: store}}
	got, err := m2.Get(ctx, saved.ID)
	if err != nil || got.Rules[0].ExactDomains[0] != "a.example" || got.DomainStrategy != StrategyIPOnDemand {
		t.Fatalf("round trip: %+v err=%v", got, err)
	}
}

type testGeoResolver struct {
	sites map[string][]GeoSiteEntry
	ips   map[string]GeoIPSet
}

func (r testGeoResolver) GeoSiteEntries(_ context.Context, ref GeoRef) ([]GeoSiteEntry, error) {
	entries, ok := r.sites[ref.Category]
	if !ok {
		return nil, errors.New("category not found")
	}
	return entries, nil
}

func (r testGeoResolver) GeoIPPrefixes(_ context.Context, ref GeoRef) (GeoIPSet, error) {
	set, ok := r.ips[ref.Category]
	if !ok {
		return GeoIPSet{}, errors.New("category not found")
	}
	return set, nil
}

func TestCompileWithResolverRuleSpecificGeoSiteCoverage(t *testing.T) {
	ctx := context.Background()
	resolver := testGeoResolver{sites: map[string][]GeoSiteEntry{
		"covered-regex": {
			{Type: "domain", Value: "example.com"},
			{Type: "regex", Value: `^ads[0-9]+\.other\.invalid$`},
		},
		"covered-substr": {
			{Type: "domain", Value: "other.example"},
			{Type: "substr", Value: ".cdn.example"},
			{Type: "regex", Value: `^x\.example$`},
		},
		"invalid-regex": {
			{Type: "domain", Value: "example.net"},
			{Type: "regex", Value: "["},
		},
	}}
	base := Profile{Name: "Rule-specific coverage", Mode: ModeSelective, DefaultAction: ActionDirect, DomainStrategy: StrategyAsIs}
	p := base
	p.Rules = []Rule{
		{ID: "regex-covered-domain", Action: ActionBlock,
			DomainSuffixes: []string{"sub.example.com"},
			GeoSite:        &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "covered-regex"},
			Ports:          []PortRange{{From: 443, To: 443}}},
		{ID: "substr-covers-rule-suffix", Action: ActionBlock,
			DomainSuffixes: []string{"sub.cdn.example"},
			GeoSite:        &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "covered-substr"}},
		{ID: "invalid-regex-ignored-empty", Action: ActionBlock,
			DomainSuffixes: []string{"unrelated.test"},
			GeoSite:        &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "invalid-regex"}},
		{ID: "tail", Action: ActionDirect, ExactDomains: []string{"tail.example"}},
	}
	set, err := p.CompileWith(ctx, resolver)
	if err != nil {
		t.Fatalf("CompileWith covered categories: %v", err)
	}
	if len(set.Rules) != 3 {
		t.Fatalf("rule-specific coverage rules = %+v", set.Rules)
	}
	if set.Rules[0].ID != "regex-covered-domain" || len(set.Rules[0].DomainSuffixes) != 1 ||
		set.Rules[0].DomainSuffixes[0] != "sub.example.com" || set.Rules[0].GeoSite != nil ||
		len(set.Rules[0].Ports) != 1 || set.Rules[0].Ports[0].From != 443 || set.Rules[0].Action != ActionBlock {
		t.Fatalf("regex category with covered suffix = %+v", set.Rules[0])
	}
	if set.Rules[1].ID != "substr-covers-rule-suffix" || len(set.Rules[1].DomainSuffixes) != 1 ||
		set.Rules[1].DomainSuffixes[0] != "sub.cdn.example" || set.Rules[1].GeoSite != nil {
		t.Fatalf("substr covering rule suffix = %+v", set.Rules[1])
	}
	if set.Rules[2].ID != "tail" || set.Rules[2].Action != ActionDirect {
		t.Fatalf("empty intersection/tail order = %+v", set.Rules)
	}

	// Uncovered suffixes still reject the specific rule with rule, dataset,
	// category, suffix and relevant matcher-entry diagnostics instead of being
	// approximated.
	for _, tc := range []struct {
		name   string
		cat    string
		suffix string
		want   string
		entry  string
	}{
		{"regex may intersect uncovered suffix", "covered-regex", "other.invalid", "regex", strconv.Quote(`^ads[0-9]+\.other\.invalid$`)},
		{"substr does not cover apex suffix", "covered-substr", "cdn.example", "substr", strconv.Quote(".cdn.example")},
	} {
		bad := base
		bad.Rules = []Rule{{ID: "bad", Action: ActionBlock,
			DomainSuffixes: []string{tc.suffix},
			GeoSite:        &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: tc.cat}}}
		_, err := bad.CompileWith(ctx, resolver)
		if !vmerrors.Is(err, vmerrors.CodeValidation) {
			t.Fatalf("%s: expected validation rejection, got %v", tc.name, err)
		}
		msg := err.Error()
		for _, want := range []string{"bad", DefaultGeoSiteDatasetID + ":" + tc.cat, tc.want, tc.suffix, tc.entry} {
			if !strings.Contains(msg, want) {
				t.Fatalf("%s: diagnostic %q lacks %q", tc.name, msg, want)
			}
		}
	}
}

func TestCompileWithResolverSuffixPerEntryOutcomes(t *testing.T) {
	ctx := context.Background()
	resolver := testGeoResolver{
		sites: map[string][]GeoSiteEntry{
			"unrelated-regex": {
				{Type: "domain", Value: "other.example.com"},
				{Type: "regex", Value: `^ads[0-9]+\.other\.invalid$`},
			},
			"may-intersect-regex": {
				{Type: "domain", Value: "other.example.com"},
				{Type: "regex", Value: `^ads[0-9]+\.example\.com$`},
			},
			"unknown-regex": {
				{Type: "domain", Value: "other.example.com"},
				{Type: "regex", Value: `(.*)blogspot\.(.*)`},
			},
			"partial-substr": {
				{Type: "substr", Value: "tracker"},
			},
			"covered-and-finite": {
				{Type: "domain", Value: "example.com"},
				{Type: "domain", Value: "sub.other.org"},
				{Type: "full", Value: "exact.other.org"},
			},
			"only-unrelated-regex-for-second": {
				{Type: "regex", Value: `^ads[0-9]+\.unrelated\.test$`},
			},
		},
	}
	base := Profile{Name: "Per-entry suffix outcomes", Mode: ModeSelective, DefaultAction: ActionDirect, DomainStrategy: StrategyIPIfNonMatch}

	// Mandatory M-01 scenario: a domain entry intersects example.com exactly
	// while the unrelated regex entry is proven disjoint from that suffix.
	p := base
	p.Rules = []Rule{
		{ID: "before", Action: ActionDirect, ExactDomains: []string{"before.example"}},
		{ID: "mandatory", Action: ActionBlock,
			DomainSuffixes: []string{"example.com"},
			GeoSite:        &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "unrelated-regex"},
			Ports:          []PortRange{{From: 443, To: 443}}},
		{ID: "after", Action: ActionProxy, ExactDomains: []string{"after.example"}},
	}
	set, err := p.CompileWith(ctx, resolver)
	if err != nil {
		t.Fatalf("mandatory unrelated-regex scenario must compile: %v", err)
	}
	if len(set.Rules) != 3 || set.Rules[0].ID != "before" || set.Rules[1].ID != "mandatory" || set.Rules[2].ID != "after" {
		t.Fatalf("rule order changed: %+v", set.Rules)
	}
	mandatory := set.Rules[1]
	if mandatory.GeoSite != nil || len(mandatory.ExactDomains) != 0 ||
		len(mandatory.DomainSuffixes) != 1 || mandatory.DomainSuffixes[0] != "other.example.com" ||
		mandatory.Action != ActionBlock || len(mandatory.Ports) != 1 || mandatory.Ports[0] != (PortRange{From: 443, To: 443}) {
		t.Fatalf("mandatory exact intersection = %+v", mandatory)
	}
	if set.DefaultAction != ActionDirect || set.DomainStrategy != StrategyIPIfNonMatch {
		t.Fatalf("default action or domainStrategy changed: %+v", set)
	}

	// Proven-disjoint regex with no intersecting full/domain entry gives an
	// exact empty intersection, so the rule is eliminated.
	empty := base
	empty.Rules = []Rule{
		{ID: "empty-by-disjoint-regex", Action: ActionBlock,
			DomainSuffixes: []string{"unrelated.test"},
			GeoSite:        &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "unrelated-regex"}},
		{ID: "tail", Action: ActionDirect, ExactDomains: []string{"tail.example"}},
	}
	set, err = empty.CompileWith(ctx, resolver)
	if err != nil {
		t.Fatalf("disjoint regex empty intersection must compile: %v", err)
	}
	if len(set.Rules) != 1 || set.Rules[0].ID != "tail" {
		t.Fatalf("empty disjoint-regex rule was not eliminated: %+v", set.Rules)
	}

	// Multiple suffixes: example.com yields the finite category suffix and
	// example.org is an exact empty intersection.
	multi := base
	multi.Rules = []Rule{{ID: "multi", Action: ActionBlock,
		DomainSuffixes: []string{"example.com", "example.org"},
		GeoSite:        &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "unrelated-regex"}}}
	set, err = multi.CompileWith(ctx, resolver)
	if err != nil {
		t.Fatalf("multi-suffix finite outcome must compile: %v", err)
	}
	if len(set.Rules) != 1 || len(set.Rules[0].DomainSuffixes) != 1 || set.Rules[0].DomainSuffixes[0] != "other.example.com" || len(set.Rules[0].ExactDomains) != 0 {
		t.Fatalf("multi-suffix per-outcome result = %+v", set.Rules)
	}

	// One suffix covered by a domain entry and another suffix with finite
	// full/domain intersections keep both contributions.
	mixed := base
	mixed.Rules = []Rule{{ID: "mixed", Action: ActionBlock,
		DomainSuffixes: []string{"example.com", "other.org"},
		GeoSite:        &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "covered-and-finite"}}}
	set, err = mixed.CompileWith(ctx, resolver)
	if err != nil {
		t.Fatalf("covered+finite multi-suffix must compile: %v", err)
	}
	if len(set.Rules) != 1 || len(set.Rules[0].ExactDomains) != 1 || set.Rules[0].ExactDomains[0] != "exact.other.org" ||
		len(set.Rules[0].DomainSuffixes) != 2 || set.Rules[0].DomainSuffixes[0] != "example.com" || set.Rules[0].DomainSuffixes[1] != "sub.other.org" {
		t.Fatalf("covered+finite multi-suffix result = %+v", set.Rules)
	}

	// Potentially intersecting regex, unknown regex and partial substr cases
	// remain rule-specific rejections with diagnostics.
	for _, tc := range []struct {
		name   string
		id     string
		cat    string
		suffix string
		want   []string
	}{
		{"may intersect regex", "bad-may", "may-intersect-regex", "example.com", []string{"regex", strconv.Quote(`^ads[0-9]+\.example\.com$`), "may intersect"}},
		{"unknown regex", "bad-unknown", "unknown-regex", "example.com", []string{"regex", strconv.Quote(`(.*)blogspot\.(.*)`), "unknown"}},
		{"partial substr", "bad-substr", "partial-substr", "example.com", []string{"substr", strconv.Quote("tracker"), "not proven disjoint"}},
	} {
		bad := base
		bad.Rules = []Rule{{ID: tc.id, Action: ActionBlock,
			DomainSuffixes: []string{tc.suffix},
			GeoSite:        &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: tc.cat}}}
		_, err := bad.CompileWith(ctx, resolver)
		if !vmerrors.Is(err, vmerrors.CodeValidation) {
			t.Fatalf("%s: expected validation rejection, got %v", tc.name, err)
		}
		msg := err.Error()
		for _, want := range append([]string{tc.id, DefaultGeoSiteDatasetID + ":" + tc.cat, tc.suffix}, tc.want...) {
			if !strings.Contains(msg, want) {
				t.Fatalf("%s: diagnostic %q lacks %q", tc.name, msg, want)
			}
		}
	}

	// Multiple suffixes where only one suffix has a potentially intersecting
	// matcher must reject the specific rule and name that suffix.
	badMulti := base
	badMulti.Rules = []Rule{{ID: "bad-multi", Action: ActionBlock,
		DomainSuffixes: []string{"example.com", "unrelated.test"},
		GeoSite:        &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "only-unrelated-regex-for-second"}}}
	_, err = badMulti.CompileWith(ctx, resolver)
	if !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("multi-suffix potential intersection: expected validation rejection, got %v", err)
	}
	for _, want := range []string{"bad-multi", DefaultGeoSiteDatasetID + ":only-unrelated-regex-for-second", "unrelated.test", "regex", strconv.Quote(`^ads[0-9]+\.unrelated\.test$`)} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("multi-suffix diagnostic %q lacks %q", err.Error(), want)
		}
	}
}

func TestCompileWithResolverExactIntersections(t *testing.T) {
	ctx := context.Background()
	resolver := testGeoResolver{
		sites: map[string][]GeoSiteEntry{
			"mixed": {
				{Type: "full", Value: "exact.example"},
				{Type: "domain", Value: "example.org"},
				{Type: "regex", Value: `^regex[0-9]+\.test$`},
				{Type: "substr", Value: "needle"},
			},
			"pure": {
				{Type: "domain", Value: "0x0.st"},
				{Type: "full", Value: "chinapower.csis.org"},
				{Type: "domain", Value: "sub.example.com"},
			},
			"regex-only": {
				{Type: "domain", Value: "example.net"},
				{Type: "regex", Value: `^ads[0-9]*\.unrelated\.test$`},
			},
			"substr-only": {
				{Type: "substr", Value: "tracker"},
			},
		},
		ips: map[string]GeoIPSet{
			"private": {Prefixes: []string{"10.0.0.0/8", "192.168.0.0/16", "127.0.0.0/8", "2001:db8::/32"}},
			"reverse": {Prefixes: []string{"10.0.0.0/8"}, Reverse: true},
		},
	}

	base := Profile{Name: "Intersections", Mode: ModeSelective, DefaultAction: ActionDirect, DomainStrategy: StrategyIPIfNonMatch}
	p := base
	p.Rules = []Rule{
		{ID: "exact-geosite", Action: ActionProxy,
			ExactDomains: []string{"exact.example", "sub.example.org", "regex42.test", "has-needle.test", "not.example"},
			GeoSite:      &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "mixed"},
			Ports:        []PortRange{{From: 443, To: 443}}},
		{ID: "suffix-geosite", Action: ActionBlock,
			DomainSuffixes: []string{"0x0.st", "example.com"},
			GeoSite:        &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "pure"},
			Ports:          []PortRange{{From: 80, To: 80}}},
		{ID: "suffix-full", Action: ActionProxy,
			DomainSuffixes: []string{"csis.org"},
			GeoSite:        &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "pure"}},
		{ID: "suffix-more-specific-than-category", Action: ActionProxy,
			DomainSuffixes: []string{"sub.0x0.st"},
			GeoSite:        &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "pure"}},
		{ID: "exact-suffix-geosite", Action: ActionProxy,
			ExactDomains: []string{"www.0x0.st", "0x0.st", "other.example"}, DomainSuffixes: []string{"0x0.st"},
			GeoSite: &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "pure"}},
		{ID: "ip-geoip", Action: ActionBlock,
			IPs:   []string{"10.1.0.0/16", "192.168.1.0/24", "10.0.0.0/7", "8.8.8.8/32"},
			GeoIP: &GeoRef{DatasetID: DefaultGeoIPDatasetID, Category: "private"},
			Ports: []PortRange{{From: 1000, To: 2000}}},
		{ID: "empty-exact-geosite", Action: ActionBlock,
			ExactDomains: []string{"none.example"}, GeoSite: &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "mixed"}},
		{ID: "empty-suffix-geosite", Action: ActionBlock,
			DomainSuffixes: []string{"unrelated.test"}, GeoSite: &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: "pure"}},
		{ID: "empty-ip-geoip", Action: ActionBlock,
			IPs: []string{"198.51.100.0/24"}, GeoIP: &GeoRef{DatasetID: DefaultGeoIPDatasetID, Category: "private"}},
		{ID: "tail", Action: ActionDirect, ExactDomains: []string{"tail.example"}},
	}
	set, err := p.CompileWith(ctx, resolver)
	if err != nil {
		t.Fatalf("CompileWith: %v", err)
	}
	if len(set.Rules) != 7 {
		t.Fatalf("empty intersections must be omitted and order preserved, got %d rules: %+v", len(set.Rules), set.Rules)
	}
	if set.Rules[0].ID != "exact-geosite" || len(set.Rules[0].ExactDomains) != 4 ||
		set.Rules[0].GeoSite != nil || len(set.Rules[0].Ports) != 1 || set.Rules[0].Ports[0].From != 443 || set.Rules[0].Action != ActionProxy {
		t.Fatalf("exact+GeoSite = %+v", set.Rules[0])
	}
	wantExact := []string{"exact.example", "sub.example.org", "regex42.test", "has-needle.test"}
	for i, want := range wantExact {
		if set.Rules[0].ExactDomains[i] != want {
			t.Fatalf("exact+GeoSite exact[%d] = %q, want %q", i, set.Rules[0].ExactDomains[i], want)
		}
	}
	if set.Rules[1].ID != "suffix-geosite" || len(set.Rules[1].DomainSuffixes) != 2 ||
		set.Rules[1].DomainSuffixes[0] != "0x0.st" || set.Rules[1].DomainSuffixes[1] != "sub.example.com" ||
		len(set.Rules[1].ExactDomains) != 0 || set.Rules[1].GeoSite != nil || set.Rules[1].Ports[0].From != 80 {
		t.Fatalf("suffix+GeoSite = %+v", set.Rules[1])
	}
	if set.Rules[2].ID != "suffix-full" || len(set.Rules[2].ExactDomains) != 1 || set.Rules[2].ExactDomains[0] != "chinapower.csis.org" || len(set.Rules[2].DomainSuffixes) != 0 || set.Rules[2].GeoSite != nil {
		t.Fatalf("suffix+full = %+v", set.Rules[2])
	}
	if set.Rules[3].ID != "suffix-more-specific-than-category" || len(set.Rules[3].DomainSuffixes) != 1 || set.Rules[3].DomainSuffixes[0] != "sub.0x0.st" || len(set.Rules[3].ExactDomains) != 0 {
		t.Fatalf("suffix more specific than category = %+v", set.Rules[3])
	}
	if set.Rules[4].ID != "exact-suffix-geosite" || len(set.Rules[4].ExactDomains) != 2 || len(set.Rules[4].DomainSuffixes) != 0 || set.Rules[4].GeoSite != nil {
		t.Fatalf("exact+suffix+GeoSite = %+v", set.Rules[4])
	}
	if set.Rules[5].ID != "ip-geoip" || set.Rules[5].GeoIP != nil || len(set.Rules[5].IPs) != 3 ||
		set.Rules[5].IPs[0] != "10.0.0.0/8" || set.Rules[5].IPs[1] != "10.1.0.0/16" || set.Rules[5].IPs[2] != "192.168.1.0/24" ||
		len(set.Rules[5].Ports) != 1 || set.Rules[5].Ports[0] != (PortRange{From: 1000, To: 2000}) {
		t.Fatalf("IP+GeoIP = %+v", set.Rules[5])
	}
	if set.Rules[6].ID != "tail" || set.Rules[6].Action != ActionDirect {
		t.Fatalf("tail rule order changed: %+v", set.Rules[6])
	}

	// Unrepresentable suffix+GeoSite categories with potentially intersecting
	// regex/substr entries and reverse GeoIP categories fail loudly instead of
	// broadening the match set.
	for _, tc := range []struct {
		id     string
		cat    string
		suffix bool
		geoIP  bool
		want   string
	}{
		{"regex", "regex-only", true, false, "regex"},
		{"substr", "substr-only", true, false, "substr"},
		{"reverse", "reverse", false, true, "reverse"},
	} {
		bad := base
		if tc.suffix {
			bad.Rules = []Rule{{ID: tc.id, Action: ActionBlock, DomainSuffixes: []string{"unrelated.test"}, GeoSite: &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: tc.cat}}}
		} else if tc.geoIP {
			bad.Rules = []Rule{{ID: tc.id, Action: ActionBlock, IPs: []string{"10.0.0.0/8"}, GeoIP: &GeoRef{DatasetID: DefaultGeoIPDatasetID, Category: tc.cat}}}
		}
		_, err := bad.CompileWith(ctx, resolver)
		if !vmerrors.Is(err, vmerrors.CodeValidation) {
			t.Fatalf("%s: expected validation rejection, got %v", tc.id, err)
		}
		if tc.suffix && (!strings.Contains(err.Error(), "unrelated.test") || !strings.Contains(err.Error(), tc.want)) {
			t.Fatalf("%s: diagnostic lacks suffix/matcher evidence: %v", tc.id, err)
		}
	}
}
