package profiles

import (
	"context"
	"fmt"
	"net/netip"
	"regexp"
	"regexp/syntax"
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
// Domain-suffix AND GeoSite is evaluated per rule suffix and per category entry:
// a suffix covered by a category domain/substr entry is emitted unchanged;
// otherwise each regex entry is checked with a bounded sound disjointness test
// (end-anchored fixed literal suffix) and each remaining substr entry is
// rejected because it is not proven disjoint. Finite full/domain intersections
// are emitted exactly. Potentially intersecting or unknown regex/substr entries
// reject only the specific rule with diagnostics; they are never approximated.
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
	raw   string
	re    *regexp.Regexp
}

func buildGeoSiteMatchers(entries []GeoSiteEntry) ([]geoSiteMatcher, error) {
	out := make([]geoSiteMatcher, 0, len(entries))
	for _, e := range entries {
		typ := strings.ToLower(strings.TrimSpace(e.Type))
		val := e.Value
		switch typ {
		case "full":
			out = append(out, geoSiteMatcher{typ: typ, value: strings.ToLower(strings.TrimSuffix(strings.TrimSpace(val), ".")), raw: val})
		case "domain":
			out = append(out, geoSiteMatcher{typ: typ, value: strings.TrimPrefix(strings.ToLower(strings.TrimSuffix(strings.TrimSpace(val), ".")), "."), raw: val})
		case "substr":
			out = append(out, geoSiteMatcher{typ: typ, value: strings.ToLower(val), raw: val})
		case "regex":
			re, err := regexp.Compile(val)
			if err != nil {
				// Pinned Xray logs and ignores an invalid geosite regexp entry.
				continue
			}
			out = append(out, geoSiteMatcher{typ: typ, raw: val, re: re})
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

// suffixFullyCoveredByMatchers reports whether every host matched by one rule
// domain suffix is already matched by a category entry that is proven to cover
// the whole suffix set. A domain entry covers a suffix when it is the same
// suffix or an ancestor. A substr entry covers a suffix when its lowercased
// value is a substring of the suffix itself (an empty substring matches every
// host in pinned Xray). Such an entry makes regex/substr entries in the same
// category irrelevant for this suffix: S AND (S U anything) == S.
func suffixFullyCoveredByMatchers(matchers []geoSiteMatcher, suffix string) bool {
	if suffix == "" {
		return false
	}
	for _, m := range matchers {
		switch m.typ {
		case "domain":
			c := m.value
			if c != "" && (suffix == c || (len(suffix) > len(c) && strings.HasSuffix(suffix, "."+c))) {
				return true
			}
		case "substr":
			// Pinned Xray parseDomain lowercases the substr value; router
			// matching lowercases the host. Every host equal to or below
			// suffix contains suffix as a substring, so a substring of suffix
			// covers all of S.
			if strings.Contains(suffix, m.value) {
				return true
			}
		}
	}
	return false
}

// regexSuffixRelation is the bounded, sound classification of one valid Go
// regexp against one normalized rule suffix.
type regexSuffixRelation int

const (
	regexSuffixUnknown regexSuffixRelation = iota
	regexSuffixDisjoint
	regexSuffixMayIntersect
)

// fixedRegexLiteralSuffix returns the longest literal string that every match
// of re must end with, provided the whole expression is end-anchored with
// OpEndText and that literal is not case-folded. It is a bounded syntactic
// check: it returns "" when no such literal is proven.
func fixedRegexLiteralSuffix(re *syntax.Regexp) string {
	if re == nil {
		return ""
	}
	top := re
	for top.Op == syntax.OpCapture && len(top.Sub) == 1 {
		top = top.Sub[0]
	}
	if top.Op != syntax.OpConcat || len(top.Sub) == 0 {
		return ""
	}
	last := top.Sub[len(top.Sub)-1]
	for last.Op == syntax.OpCapture && len(last.Sub) == 1 {
		last = last.Sub[0]
	}
	if last.Op != syntax.OpEndText {
		return ""
	}
	suffix := ""
	for i := len(top.Sub) - 2; i >= 0; i-- {
		lit, ok := regexLiteralString(top.Sub[i])
		if !ok {
			break
		}
		suffix = lit + suffix
	}
	return suffix
}

func regexLiteralString(re *syntax.Regexp) (string, bool) {
	if re == nil {
		return "", false
	}
	switch re.Op {
	case syntax.OpEmptyMatch:
		return "", true
	case syntax.OpLiteral:
		if re.Flags&syntax.FoldCase != 0 {
			return "", false
		}
		return string(re.Rune), true
	case syntax.OpCapture:
		if len(re.Sub) != 1 {
			return "", false
		}
		return regexLiteralString(re.Sub[0])
	case syntax.OpConcat:
		var b strings.Builder
		for _, sub := range re.Sub {
			lit, ok := regexLiteralString(sub)
			if !ok {
				return "", false
			}
			b.WriteString(lit)
		}
		return b.String(), true
	default:
		return "", false
	}
}

// classifyRegexAgainstSuffix returns a bounded, sound relation between one
// valid Go regexp (the pinned Xray regex matcher semantics) and one normalized
// rule suffix. Disjoint is returned only when no host equal to or below the
// suffix can be matched. Everything the bounded check cannot prove disjoint
// is reported as may-intersect or unknown and is never accepted.
func classifyRegexAgainstSuffix(pattern, suffix string) regexSuffixRelation {
	re, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return regexSuffixUnknown
	}
	tail := fixedRegexLiteralSuffix(re)
	if tail == "" {
		return regexSuffixUnknown
	}
	// OpEndText makes every match a suffix of the matched host, so every
	// matching host must end with tail.
	if len(tail) <= len(suffix) {
		if tail == suffix[len(suffix)-len(tail):] {
			return regexSuffixMayIntersect
		}
		return regexSuffixDisjoint
	}
	if strings.HasSuffix(tail, "."+suffix) {
		return regexSuffixMayIntersect
	}
	return regexSuffixDisjoint
}

// intersectSuffixesWithGeoSite computes the exact intersection of a finite
// domain-suffix set and a GeoSite category per rule suffix. A suffix already
// fully covered by a category domain/substr entry intersects to the suffix
// itself, even if the category also has unrelated regex/substr entries. For an
// uncovered suffix, each regex entry is either proven disjoint by the bounded
// end-anchored literal-tail check or the rule is rejected with entry
// diagnostics; a substr entry that does not cover the suffix is not proven
// disjoint and the rule is rejected. Remaining full/domain entries contribute
// exact finite full/domain intersections.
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
	matchers, err := buildGeoSiteMatchers(entries)
	if err != nil {
		return nil, nil, err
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
	for _, s := range normalizedSuffixes {
		if suffixFullyCoveredByMatchers(matchers, s) {
			addSuffix(s)
			continue
		}
		// Evaluate every non-finite entry against this specific suffix.
		for _, m := range matchers {
			switch m.typ {
			case "regex":
				if m.re == nil {
					// Invalid regex entries are ignored by pinned Xray.
					continue
				}
				switch classifyRegexAgainstSuffix(m.raw, s) {
				case regexSuffixDisjoint:
					continue
				case regexSuffixMayIntersect:
					return nil, nil, fmt.Errorf("domain suffix %q: regex entry %q may intersect the suffix; the intersection cannot be represented exactly in one flat Xray v26.11.9 rule", s, m.raw)
				default:
					return nil, nil, fmt.Errorf("domain suffix %q: relationship to regex entry %q is unknown under bounded analysis; the intersection cannot be represented exactly in one flat Xray v26.11.9 rule", s, m.raw)
				}
			case "substr":
				// A covering substr was handled above. A non-covering substr
				// can still match hosts below the suffix through arbitrary
				// prefix labels, so it is not proven disjoint.
				return nil, nil, fmt.Errorf("domain suffix %q: substr entry %q is not proven disjoint from the suffix; potentially intersecting and not representable exactly in one flat Xray v26.11.9 rule", s, m.raw)
			case "full", "domain":
				// Finite entries are evaluated below.
			default:
				return nil, nil, fmt.Errorf("unsupported geosite entry type %q", m.typ)
			}
		}
		for _, m := range matchers {
			switch m.typ {
			case "full":
				if m.value != "" && matchesSuffix(m.value, s) {
					addExact(m.value)
				}
			case "domain":
				c := m.value
				if c == "" {
					continue
				}
				switch {
				case c == s:
					addSuffix(s)
				case len(c) > len(s) && strings.HasSuffix(c, "."+s):
					// The category suffix is more specific and is inside the
					// rule suffix, so their intersection is the category set.
					addSuffix(c)
				case len(s) > len(c) && strings.HasSuffix(s, "."+c):
					// Covered above; retained for completeness.
					addSuffix(s)
				}
			}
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
