package profiles

import (
	"context"
	"fmt"
	"net/netip"
	"regexp"
	"sort"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// GeoSiteEntry is one native GeoSite domain entry as stored in a .dat file.
// Type is full, domain, regex or substr; matching follows pinned Xray v26.11.9.
type GeoSiteEntry struct {
	Type  string
	Value string
}

// GeoIPSet is one native GeoIP category. Prefixes are IPv4/IPv6 CIDR strings.
type GeoIPSet struct {
	Prefixes []string
	Reverse  bool
}

// GeoDataResolver resolves shared GeoData category contents for exact
// compile-time AND intersections. It is implemented by internal/geodata.
type GeoDataResolver interface {
	GeoSiteEntries(ctx context.Context, ref GeoRef) ([]GeoSiteEntry, error)
	GeoIPPrefixes(ctx context.Context, ref GeoRef) (GeoIPSet, error)
}

// Compile returns the deterministic ordered rule set of a profile without a
// GeoData resolver. Rules that need category contents for a cross-family AND
// intersection require CompileWith.
func (p Profile) Compile() (Ruleset, error) {
	return p.CompileWith(context.Background(), nil)
}

// CompileWith compiles the profile and resolves exact AND intersections that
// unmodified Xray v26.11.9 cannot express by placing two same-family matchers
// in one flat rule. The resolved rule keeps ports, action and rule order.
//
// Exact-domain AND GeoSite is finite and resolves to matching exact domains.
// Domain-suffix AND GeoSite is exact when the intersection can be established
// for the specific rule: every rule suffix fully covered by a category domain
// or substr entry is already contained in the category, and a category with no
// regex/substr entries reduces to finite full/domain intersections. A rule that
// relies on an unproven regex/substr entry is rejected instead of approximated.
// IPv4/CIDR AND GeoIP resolves to the finite CIDR intersection.
func (p Profile) CompileWith(ctx context.Context, resolver GeoDataResolver) (Ruleset, error) {
	if err := ctx.Err(); err != nil {
		return Ruleset{}, vmerrors.Wrap(vmerrors.CodeTimeout, "profiles.compile", err)
	}
	if err := p.Validate(); err != nil {
		return Ruleset{}, err
	}
	set := Ruleset{
		ProfileID: p.ID, Mode: p.Mode, DomainStrategy: p.DomainStrategy,
		DefaultAction: p.DefaultAction, Rules: make([]CompiledRule, 0, len(p.Rules)),
	}
	for _, r := range p.Rules {
		cr, keep, err := compileRuleWithGeo(ctx, r, resolver)
		if err != nil {
			return Ruleset{}, err
		}
		if keep {
			set.Rules = append(set.Rules, cr)
		}
	}
	return set, nil
}

func compileRuleWithGeo(ctx context.Context, r Rule, resolver GeoDataResolver) (CompiledRule, bool, error) {
	exact := append([]string(nil), r.ExactDomains...)
	suffixes := append([]string(nil), r.DomainSuffixes...)
	geoSite := cloneGeoRef(r.GeoSite)
	geoIP := cloneGeoRef(r.GeoIP)

	if len(exact) > 0 && len(suffixes) > 0 {
		matched := make([]string, 0, len(exact))
		for _, domain := range exact {
			if matchesAnySuffix(domain, suffixes) {
				matched = append(matched, domain)
			}
		}
		if len(matched) == 0 {
			return CompiledRule{}, false, nil
		}
		exact, suffixes = matched, nil
	}

	if geoSite != nil && (len(exact) > 0 || len(suffixes) > 0) {
		if resolver == nil {
			return CompiledRule{}, false, vmerrors.New(vmerrors.CodeValidation, "profiles.compile",
				"rule "+r.ID+": GeoSite AND exact domain/domain suffix requires a GeoData resolver")
		}
		entries, err := resolver.GeoSiteEntries(ctx, *geoSite)
		if err != nil {
			return CompiledRule{}, false, vmerrors.Wrap(vmerrors.CodeValidation, "profiles.compile",
				fmt.Errorf("rule %s geosite %s:%s: %w", r.ID, geoSite.DatasetID, geoSite.Category, err))
		}
		if len(exact) > 0 {
			exact, err = filterExactByGeoSite(entries, exact)
			if err != nil {
				return CompiledRule{}, false, vmerrors.Wrap(vmerrors.CodeValidation, "profiles.compile",
					fmt.Errorf("rule %s geosite %s:%s: %w", r.ID, geoSite.DatasetID, geoSite.Category, err))
			}
			if len(exact) == 0 {
				return CompiledRule{}, false, nil
			}
			geoSite = nil
		} else {
			exact, suffixes, err = intersectSuffixesWithGeoSite(entries, suffixes)
			if err != nil {
				return CompiledRule{}, false, vmerrors.Wrap(vmerrors.CodeValidation, "profiles.compile",
					fmt.Errorf("rule %s geosite %s:%s: %w", r.ID, geoSite.DatasetID, geoSite.Category, err))
			}
			if len(exact) == 0 && len(suffixes) == 0 {
				return CompiledRule{}, false, nil
			}
			geoSite = nil
		}
	}

	ips := append([]string(nil), r.IPs...)
	if len(ips) > 0 && geoIP != nil {
		if resolver == nil {
			return CompiledRule{}, false, vmerrors.New(vmerrors.CodeValidation, "profiles.compile",
				"rule "+r.ID+": IPv4/CIDR AND GeoIP requires a GeoData resolver")
		}
		set, err := resolver.GeoIPPrefixes(ctx, *geoIP)
		if err != nil {
			return CompiledRule{}, false, vmerrors.Wrap(vmerrors.CodeValidation, "profiles.compile",
				fmt.Errorf("rule %s geoip %s:%s: %w", r.ID, geoIP.DatasetID, geoIP.Category, err))
		}
		ips, err = intersectIPsWithGeoIP(ips, set)
		if err != nil {
			return CompiledRule{}, false, vmerrors.Wrap(vmerrors.CodeValidation, "profiles.compile",
				fmt.Errorf("rule %s geoip %s:%s: %w", r.ID, geoIP.DatasetID, geoIP.Category, err))
		}
		if len(ips) == 0 {
			return CompiledRule{}, false, nil
		}
		geoIP = nil
	}

	cr := CompiledRule{
		ID: r.ID, Action: r.Action,
		ExactDomains: exact, DomainSuffixes: suffixes,
		IPs: ips, GeoIP: geoIP, GeoSite: geoSite,
		Ports: append([]PortRange(nil), r.Ports...),
	}
	return cr, true, nil
}

func cloneGeoRef(ref *GeoRef) *GeoRef {
	if ref == nil {
		return nil
	}
	g := *ref
	return &g
}

func matchesAnySuffix(domain string, suffixes []string) bool {
	domain = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
	for _, suffix := range suffixes {
		if matchesSuffix(domain, suffix) {
			return true
		}
	}
	return false
}

func matchesSuffix(domain, suffix string) bool {
	domain = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
	suffix = strings.TrimPrefix(strings.ToLower(strings.TrimSuffix(strings.TrimSpace(suffix), ".")), ".")
	if domain == "" || suffix == "" {
		return false
	}
	return domain == suffix || (len(domain) > len(suffix) && strings.HasSuffix(domain, "."+suffix))
}

type geoSiteMatcher struct {
	typ   string
	value string
	re    *regexp.Regexp
}

func buildGeoSiteMatchers(entries []GeoSiteEntry) ([]geoSiteMatcher, error) {
	out := make([]geoSiteMatcher, 0, len(entries))
	for _, e := range entries {
		typ := strings.ToLower(strings.TrimSpace(e.Type))
		val := e.Value
		switch typ {
		case "full":
			out = append(out, geoSiteMatcher{typ: typ, value: strings.ToLower(strings.TrimSuffix(strings.TrimSpace(val), "."))})
		case "domain":
			out = append(out, geoSiteMatcher{typ: typ, value: strings.TrimPrefix(strings.ToLower(strings.TrimSuffix(strings.TrimSpace(val), ".")), ".")})
		case "substr":
			out = append(out, geoSiteMatcher{typ: typ, value: strings.ToLower(val)})
		case "regex":
			re, err := regexp.Compile(val)
			if err != nil {
				// Pinned Xray logs and ignores an invalid geosite regexp entry.
				continue
			}
			out = append(out, geoSiteMatcher{typ: typ, re: re})
		default:
			return nil, fmt.Errorf("unsupported geosite entry type %q", e.Type)
		}
	}
	return out, nil
}

func filterExactByGeoSite(entries []GeoSiteEntry, exact []string) ([]string, error) {
	matchers, err := buildGeoSiteMatchers(entries)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(exact))
	seen := map[string]bool{}
	for _, domain := range exact {
		h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(domain), "."))
		matched := false
		for _, m := range matchers {
			switch m.typ {
			case "full":
				matched = h == m.value
			case "domain":
				matched = h == m.value || (len(h) > len(m.value) && strings.HasSuffix(h, "."+m.value))
			case "substr":
				matched = m.value != "" && strings.Contains(h, m.value)
			case "regex":
				matched = m.re != nil && m.re.MatchString(h)
			}
			if matched {
				break
			}
		}
		if matched && !seen[domain] {
			seen[domain] = true
			out = append(out, domain)
		}
	}
	return out, nil
}

// normalizeDomainSuffix normalizes one rule suffix in the same form as
// matchesSuffix and Xray's domain matcher.
func normalizeDomainSuffix(v string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSuffix(strings.TrimSpace(v), ".")), ".")
}

// suffixFullyCoveredByGeoSite reports whether every host matched by one rule
// domain suffix is already matched by a category entry that is proven to cover
// the whole suffix set. A domain entry covers a suffix when it is the same
// suffix or an ancestor. A substr entry covers a suffix when its lowercased
// value is a substring of the suffix itself (an empty substring matches every
// host in pinned Xray). Such an entry makes regex/substr entries in the same
// category irrelevant for this suffix: S AND (S U anything) == S.
func suffixFullyCoveredByGeoSite(entries []GeoSiteEntry, suffix string) bool {
	s := normalizeDomainSuffix(suffix)
	if s == "" {
		return false
	}
	for _, e := range entries {
		typ := strings.ToLower(strings.TrimSpace(e.Type))
		switch typ {
		case "domain":
			c := normalizeDomainSuffix(e.Value)
			if c != "" && (s == c || (len(s) > len(c) && strings.HasSuffix(s, "."+c))) {
				return true
			}
		case "substr":
			// Pinned Xray parseDomain lowercases the substr value; router
			// matching lowercases the host. Every host equal to or below s
			// contains s as a substring, so a substring of s covers all of S.
			v := strings.ToLower(e.Value)
			if strings.Contains(s, v) {
				return true
			}
		}
	}
	return false
}

// intersectSuffixesWithGeoSite computes the exact intersection of a finite
// domain-suffix set and a GeoSite category. A suffix already fully covered by
// a category domain/substr entry intersects to the suffix itself, even if the
// category also has unrelated regex/substr entries. For remaining suffixes,
// only full/domain entries have a representable finite/intersection; a valid
// regex/substr entry that could affect an uncovered suffix cannot be
// represented exactly in one flat Xray v26.11.9 rule and is rejected for that
// specific rule instead of approximated.
func intersectSuffixesWithGeoSite(entries []GeoSiteEntry, suffixes []string) ([]string, []string, error) {
	normalizedSuffixes := make([]string, 0, len(suffixes))
	seenRuleSuffix := map[string]bool{}
	for _, raw := range suffixes {
		s := normalizeDomainSuffix(raw)
		if s != "" && !seenRuleSuffix[s] {
			seenRuleSuffix[s] = true
			normalizedSuffixes = append(normalizedSuffixes, s)
		}
	}
	if len(normalizedSuffixes) == 0 {
		return nil, nil, nil
	}
	firstUncovered := ""
	for _, s := range normalizedSuffixes {
		if !suffixFullyCoveredByGeoSite(entries, s) {
			firstUncovered = s
			break
		}
	}
	if firstUncovered == "" {
		// Each rule suffix S is contained in a category entry; therefore
		// S AND category == S, including any regex/substr entries.
		return nil, normalizedSuffixes, nil
	}

	// A valid regex/substr entry can match infinitely many hosts under an
	// uncovered suffix outside any finite full/domain expansion. Invalid regex
	// entries are ignored by pinned Xray and cannot match anything. Refuse the
	// specific rule instead of guessing that an uncovered entry is disjoint.
	for _, e := range entries {
		typ := strings.ToLower(strings.TrimSpace(e.Type))
		switch typ {
		case "regex":
			if _, err := regexp.Compile(e.Value); err != nil {
				continue
			}
			return nil, nil, fmt.Errorf("domain suffix %q is not fully covered by the category; category %s entry cannot be intersected exactly in one flat Xray v26.11.9 rule", firstUncovered, typ)
		case "substr":
			return nil, nil, fmt.Errorf("domain suffix %q is not fully covered by the category; category %s entry cannot be intersected exactly in one flat Xray v26.11.9 rule", firstUncovered, typ)
		case "full", "domain":
		default:
			return nil, nil, fmt.Errorf("unsupported geosite entry type %q", e.Type)
		}
	}

	var exact, outSuffixes []string
	seenExact, seenSuffix := map[string]bool{}, map[string]bool{}
	addExact := func(v string) {
		v = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(v), "."))
		if v != "" && !seenExact[v] {
			seenExact[v] = true
			exact = append(exact, v)
		}
	}
	addSuffix := func(v string) {
		v = normalizeDomainSuffix(v)
		if v != "" && !seenSuffix[v] {
			seenSuffix[v] = true
			outSuffixes = append(outSuffixes, v)
		}
	}
	for _, e := range entries {
		typ := strings.ToLower(strings.TrimSpace(e.Type))
		switch typ {
		case "full":
			value := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(e.Value), "."))
			if matchesAnySuffix(value, normalizedSuffixes) {
				addExact(value)
			}
		case "domain":
			c := normalizeDomainSuffix(e.Value)
			if c == "" {
				continue
			}
			for _, s := range normalizedSuffixes {
				switch {
				case c == s:
					addSuffix(s)
				case len(c) > len(s) && strings.HasSuffix(c, "."+s):
					// The category suffix is more specific and is inside the
					// rule suffix, so their intersection is the category set.
					addSuffix(c)
				case len(s) > len(c) && strings.HasSuffix(s, "."+c):
					// The rule suffix is more specific and is inside the
					// category suffix, so their intersection is the rule set.
					addSuffix(s)
				}
			}
		case "regex":
			// Invalid regex entries are ignored by pinned Xray. Valid regex
			// entries were rejected above when a rule suffix was uncovered.
			continue
		case "substr":
			return nil, nil, fmt.Errorf("category contains a substr entry; domain-suffix AND GeoSite cannot be represented exactly in one flat Xray v26.11.9 rule without weakening the match set")
		default:
			return nil, nil, fmt.Errorf("unsupported geosite entry type %q", e.Type)
		}
	}
	return exact, outSuffixes, nil
}

func parseIPRuleValue(raw string) (netip.Prefix, error) {
	raw = strings.TrimSpace(raw)
	if strings.Contains(raw, "/") {
		p, err := netip.ParsePrefix(raw)
		if err != nil {
			return netip.Prefix{}, fmt.Errorf("invalid CIDR %q", raw)
		}
		return p.Masked(), nil
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		return netip.Prefix{}, fmt.Errorf("invalid IP address %q", raw)
	}
	return netip.PrefixFrom(addr, addr.BitLen()), nil
}

func intersectIPsWithGeoIP(ips []string, set GeoIPSet) ([]string, error) {
	if set.Reverse {
		return nil, fmt.Errorf("reverse-match GeoIP categories cannot be intersected exactly with explicit IPv4/CIDR rules in the supported model")
	}
	geo := make([]netip.Prefix, 0, len(set.Prefixes))
	for _, raw := range set.Prefixes {
		p, err := parseIPRuleValue(raw)
		if err != nil {
			return nil, fmt.Errorf("GeoSite/GeoIP category: %w", err)
		}
		if p.Addr().Is4() {
			geo = append(geo, p)
		}
	}
	found := make([]netip.Prefix, 0)
	for _, raw := range ips {
		in, err := parseIPRuleValue(raw)
		if err != nil || !in.Addr().Is4() {
			return nil, fmt.Errorf("invalid IPv4/CIDR rule")
		}
		for _, g := range geo {
			if !in.Overlaps(g) {
				continue
			}
			inter := g
			if in.Bits() >= g.Bits() {
				inter = in
			}
			found = append(found, inter.Masked())
		}
	}
	sort.Slice(found, func(i, j int) bool {
		if found[i].Addr() != found[j].Addr() {
			return found[i].Addr().Less(found[j].Addr())
		}
		return found[i].Bits() < found[j].Bits()
	})
	out := make([]string, 0, len(found))
	seen := map[string]bool{}
	for _, p := range found {
		s := p.String()
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out, nil
}
