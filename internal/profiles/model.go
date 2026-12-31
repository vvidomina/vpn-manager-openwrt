// Package profiles implements the Phase 6 Profile Manager. It owns normalized
// Routing Profiles and their ordered rules in profiles.json, plus the legacy
// server assignment file used for compatibility.
package profiles

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"regexp"
	"sort"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// SchemaVersion is the normalized profiles document schema. Version 1 files
// (global_proxy/direct/proxy lists) are migrated deterministically on load.
const SchemaVersion = 2

const (
	ProfilesFile    = "profiles.json"
	AssignmentsFile = "assignments.json"
)

const (
	MaxProfiles    = 64
	maxNameRunes   = 128
	maxRules       = 256
	maxRuleValues  = 128
	maxRuleValue   = 253
	maxIDLength    = 64
	defaultID      = "prf_default"
	defaultName    = "Default"
	restrictedID   = "prf_restricted"
	restrictedName = "Restricted"
)

// Default shared GeoData dataset identifiers. Routing profiles reference
// datasets by these stable IDs, never by a private file pair.
const (
	DefaultGeoIPDatasetID   = "system_geoip"
	DefaultGeoSiteDatasetID = "system_geosite"
)

// Profile states. Applied is derived from runtime evidence and is never stored
// as an unsupported claim.
const (
	StateDraft            = "draft"
	StateSaved            = "saved"
	StateApplied          = "applied"
	StatePendingReconnect = "pending_reconnect"
	StateInvalid          = "invalid"
)

// Routing modes.
type Mode string

const (
	ModeGlobalProxy  Mode = "global_proxy"
	ModeGlobalDirect Mode = "global_direct"
	ModeSelective    Mode = "selective"
)

// Rule actions.
type Action string

const (
	ActionDirect Action = "direct"
	ActionProxy  Action = "proxy"
	ActionBlock  Action = "block"
)

// Supported Xray domainStrategy values. No other value is accepted or silently
// substituted.
const (
	StrategyAsIs         = "AsIs"
	StrategyIPIfNonMatch = "IPIfNonMatch"
	StrategyIPOnDemand   = "IPOnDemand"
	// StrategyIPIfNonMac is kept as a source-compatible alias for older code.
	StrategyIPIfNonMac = StrategyIPIfNonMatch
)

// PortRange is one inclusive TCP/UDP port range.
type PortRange struct {
	From int `json:"from"`
	To   int `json:"to"`
}

// GeoRef references one category in one shared GeoData dataset.
type GeoRef struct {
	DatasetID string `json:"dataset_id"`
	Category  string `json:"category"`
}

// Rule is one normalized ordered routing rule. Each condition field is at most
// one matcher type: different fields are ANDed, values inside one field are
// ORed. Duplicate condition groups of one type cannot be represented.
type Rule struct {
	ID             string      `json:"id"`
	Action         Action      `json:"action"`
	ExactDomains   []string    `json:"exact_domains,omitempty"`
	DomainSuffixes []string    `json:"domain_suffixes,omitempty"`
	IPs            []string    `json:"ips,omitempty"`
	GeoIP          *GeoRef     `json:"geoip,omitempty"`
	GeoSite        *GeoRef     `json:"geosite,omitempty"`
	Ports          []PortRange `json:"ports,omitempty"`
}

// Profile is the normalized, UI-neutral routing model.
type Profile struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Mode           Mode   `json:"mode"`
	Rules          []Rule `json:"rules"`
	DefaultAction  Action `json:"default_action"`
	DomainStrategy string `json:"domain_strategy"`
	Revision       int    `json:"revision"`
	State          string `json:"state"`
	Restricted     bool   `json:"restricted,omitempty"`
	Builtin        bool   `json:"builtin,omitempty"`
}

// Assignment is the legacy server-to-profile assignment. New normalized
// profiles are selected through the single active profile in settings.
type Assignment struct {
	ServerID  string `json:"server_id"`
	ProfileID string `json:"profile_id"`
}

// CompiledRule is one validated rule handed to the Xray compiler.
type CompiledRule struct {
	ID             string
	Action         Action
	ExactDomains   []string
	DomainSuffixes []string
	IPs            []string
	GeoIP          *GeoRef
	GeoSite        *GeoRef
	Ports          []PortRange
}

// Ruleset is the deterministic ordered compilation result of one profile.
type Ruleset struct {
	ProfileID      string         `json:"profile_id"`
	Mode           Mode           `json:"mode"`
	DomainStrategy string         `json:"domain_strategy"`
	DefaultAction  Action         `json:"default_action"`
	Rules          []CompiledRule `json:"rules"`
}

// DefaultProfile returns the approved first-run normalized profile.
func DefaultProfile() Profile {
	return Profile{
		ID: defaultID, Name: defaultName, Mode: ModeGlobalProxy, Rules: []Rule{},
		DefaultAction: ActionProxy, DomainStrategy: StrategyIPIfNonMatch,
		Revision: 1, State: StateSaved, Builtin: true,
	}
}

// RestrictedProfile returns the built-in provider-limited profile.
func RestrictedProfile() Profile {
	return Profile{
		ID: restrictedID, Name: restrictedName, Mode: ModeGlobalProxy, Rules: []Rule{},
		DefaultAction: ActionProxy, DomainStrategy: StrategyIPIfNonMatch,
		Revision: 1, State: StateSaved, Restricted: true, Builtin: true,
	}
}

func IsRestrictedID(id string) bool { return id == restrictedID }

// Normalize fills documented defaults and copies every slice. It does not
// change the meaning of a valid rule.
func (p *Profile) Normalize() {
	if p.Mode == ModeGlobalProxy && p.DefaultAction == "" {
		p.DefaultAction = ActionProxy
	}
	if p.Mode == ModeGlobalDirect && p.DefaultAction == "" {
		p.DefaultAction = ActionDirect
	}
	if p.DomainStrategy == "" {
		p.DomainStrategy = StrategyIPIfNonMatch
	}
	if p.Rules == nil {
		p.Rules = []Rule{}
	}
	for i := range p.Rules {
		if strings.TrimSpace(p.Rules[i].ID) == "" {
			p.Rules[i].ID = fmt.Sprintf("rule_%d", i+1)
		}
		p.Rules[i].normalizeValues()
	}
	if p.Revision <= 0 {
		p.Revision = 1
	}
	if p.State == "" {
		p.State = StateSaved
	}
}

func (r *Rule) normalizeValues() {
	r.ExactDomains = trimmedCopy(r.ExactDomains)
	r.DomainSuffixes = trimmedCopy(r.DomainSuffixes)
	for i, v := range r.DomainSuffixes {
		r.DomainSuffixes[i] = strings.TrimPrefix(v, ".")
	}
	r.IPs = trimmedCopy(r.IPs)
	if r.GeoIP != nil {
		g := *r.GeoIP
		g.DatasetID = strings.TrimSpace(g.DatasetID)
		g.Category = strings.TrimSpace(g.Category)
		r.GeoIP = &g
	}
	if r.GeoSite != nil {
		g := *r.GeoSite
		g.DatasetID = strings.TrimSpace(g.DatasetID)
		g.Category = strings.TrimSpace(g.Category)
		r.GeoSite = &g
	}
	if r.Ports != nil {
		r.Ports = append([]PortRange(nil), r.Ports...)
	}
}

func trimmedCopy(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

var (
	codeRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	idRE   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

func validDomainName(value string) bool {
	if value == "" || len(value) > maxRuleValue {
		return false
	}
	for _, label := range strings.Split(value, ".") {
		if label == "" || len(label) > 63 {
			return false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			alnum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
			if alnum || ((c == '_' || c == '-') && i > 0 && i < len(label)-1) {
				continue
			}
			return false
		}
		first, last := label[0], label[len(label)-1]
		isAlnum := func(c byte) bool {
			return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		}
		if !isAlnum(first) || !isAlnum(last) {
			return false
		}
	}
	return true
}

func validIPv4OrCIDR(v string) bool {
	if strings.Contains(v, "/") {
		prefix, err := netip.ParsePrefix(v)
		return err == nil && prefix.Addr().Is4()
	}
	addr, err := netip.ParseAddr(v)
	return err == nil && addr.Is4()
}

// Validate checks the normalized profile schema and rule semantics.
func (p Profile) Validate() error {
	if strings.TrimSpace(p.ID) != "" && !idRE.MatchString(p.ID) {
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "invalid profile id")
	}
	name := strings.TrimSpace(p.Name)
	if name == "" {
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "profile name is required")
	}
	if len([]rune(name)) > maxNameRunes {
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "profile name is too long")
	}
	switch p.Mode {
	case ModeGlobalProxy, ModeGlobalDirect, ModeSelective:
	default:
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", fmt.Sprintf("unsupported routing mode: %q", p.Mode))
	}
	switch p.DefaultAction {
	case ActionDirect, ActionProxy:
	case ActionBlock:
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "default action cannot be block")
	default:
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "default action is required")
	}
	if p.Mode == ModeGlobalProxy && p.DefaultAction != ActionProxy {
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "global_proxy requires default action proxy")
	}
	if p.Mode == ModeGlobalDirect && p.DefaultAction != ActionDirect {
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "global_direct requires default action direct")
	}
	switch p.DomainStrategy {
	case StrategyAsIs, StrategyIPIfNonMatch, StrategyIPOnDemand:
	default:
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", fmt.Sprintf("unsupported domain_strategy: %q", p.DomainStrategy))
	}
	if len(p.Rules) > maxRules {
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "too many routing rules")
	}
	seen := map[string]bool{}
	for i, rule := range p.Rules {
		if !idRE.MatchString(rule.ID) {
			return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", fmt.Sprintf("rule %d has an invalid id", i+1))
		}
		if seen[rule.ID] {
			return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", fmt.Sprintf("duplicate rule id: %s", rule.ID))
		}
		seen[rule.ID] = true
		if err := validateRule(rule); err != nil {
			return fmt.Errorf("rule %d (%s): %w", i+1, rule.ID, err)
		}
	}
	if p.Restricted && p.ID != restrictedID {
		return vmerrors.New(vmerrors.CodeForbidden, "profiles.validate", "the restricted profile cannot be redefined")
	}
	return nil
}

func validateGeoRef(ref *GeoRef) error {
	if ref == nil {
		return nil
	}
	if !idRE.MatchString(strings.TrimSpace(ref.DatasetID)) {
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "invalid geodata dataset id")
	}
	if !codeRE.MatchString(strings.TrimSpace(ref.Category)) {
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "invalid geodata category")
	}
	return nil
}

func validateRule(r Rule) error {
	switch r.Action {
	case ActionDirect, ActionProxy, ActionBlock:
	default:
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "unsupported rule action")
	}
	conditions := 0
	if len(r.ExactDomains) > 0 {
		conditions++
		if len(r.ExactDomains) > maxRuleValues {
			return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "too many exact domains")
		}
		for _, v := range r.ExactDomains {
			if strings.ContainsAny(v, " /\\:@") || !validDomainName(v) {
				return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "invalid exact domain")
			}
		}
	}
	if len(r.DomainSuffixes) > 0 {
		conditions++
		if len(r.DomainSuffixes) > maxRuleValues {
			return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "too many domain suffixes")
		}
		for _, v := range r.DomainSuffixes {
			trimmed := strings.TrimPrefix(v, ".")
			if strings.ContainsAny(v, " /\\:@") || !validDomainName(trimmed) {
				return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "invalid domain suffix")
			}
		}
	}
	if len(r.IPs) > 0 {
		conditions++
		if len(r.IPs) > maxRuleValues {
			return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "too many IP rules")
		}
		for _, v := range r.IPs {
			if !validIPv4OrCIDR(v) {
				return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "invalid IPv4 address or CIDR")
			}
		}
	}
	if r.GeoIP != nil {
		conditions++
		if err := validateGeoRef(r.GeoIP); err != nil {
			return err
		}
	}
	if r.GeoSite != nil {
		conditions++
		if err := validateGeoRef(r.GeoSite); err != nil {
			return err
		}
	}
	if len(r.Ports) > 0 {
		conditions++
		if len(r.Ports) > maxRuleValues {
			return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "too many port ranges")
		}
		for _, pr := range r.Ports {
			if pr.From < 1 || pr.To > 65535 || pr.From > pr.To {
				return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "invalid port range")
			}
		}
	}
	if conditions == 0 {
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "rule has no matcher condition")
	}
	return nil
}

// Compile returns the deterministic ordered rule set of a profile. Xray's flat
// rule has one domain list and one IP list, whose values are ORed. Exact domain
// AND domain suffix is finite and is reduced here to the exact domains that
// match a suffix, preserving the AND exactly. Other cross-family combinations
// (GeoSite with an exact domain/suffix, or GeoIP with IPv4/CIDR) cannot be
// expressed by a flat Xray rule and are rejected instead of being compiled as
// OR or split into ordered rules with different semantics.
func (p Profile) Compile() (Ruleset, error) {
	if err := p.Validate(); err != nil {
		return Ruleset{}, err
	}
	for _, r := range p.Rules {
		if r.GeoSite != nil && (len(r.ExactDomains) > 0 || len(r.DomainSuffixes) > 0) {
			return Ruleset{}, vmerrors.New(vmerrors.CodeValidation, "profiles.compile",
				"rule "+r.ID+": Xray flat rules cannot express AND between GeoSite and exact domain/domain suffix; use one domain matcher condition per rule")
		}
		if len(r.IPs) > 0 && r.GeoIP != nil {
			return Ruleset{}, vmerrors.New(vmerrors.CodeValidation, "profiles.compile",
				"rule "+r.ID+": Xray flat rules cannot express AND between IPv4/CIDR and GeoIP; use one IP matcher condition per rule")
		}
	}
	set := Ruleset{
		ProfileID: p.ID, Mode: p.Mode, DomainStrategy: p.DomainStrategy,
		DefaultAction: p.DefaultAction, Rules: make([]CompiledRule, 0, len(p.Rules)),
	}
	for _, r := range p.Rules {
		exact := append([]string(nil), r.ExactDomains...)
		suffixes := append([]string(nil), r.DomainSuffixes...)
		if len(exact) > 0 && len(suffixes) > 0 {
			matched := make([]string, 0, len(exact))
			for _, domain := range exact {
				for _, suffix := range suffixes {
					suffix = strings.TrimPrefix(suffix, ".")
					if strings.EqualFold(domain, suffix) ||
						(len(domain) > len(suffix) && strings.EqualFold(domain[len(domain)-len(suffix)-1:], "."+suffix)) {
						matched = append(matched, domain)
						break
					}
				}
			}
			if len(matched) == 0 {
				// Exact-domain AND suffix has an empty intersection: this
				// rule can never match and has no effect on first-match order.
				continue
			}
			exact, suffixes = matched, nil
		}
		cr := CompiledRule{
			ID: r.ID, Action: r.Action,
			ExactDomains: exact, DomainSuffixes: suffixes,
			IPs: append([]string(nil), r.IPs...), Ports: append([]PortRange(nil), r.Ports...),
		}
		if r.GeoIP != nil {
			g := *r.GeoIP
			cr.GeoIP = &g
		}
		if r.GeoSite != nil {
			g := *r.GeoSite
			cr.GeoSite = &g
		}
		set.Rules = append(set.Rules, cr)
	}
	return set, nil
}

// GeoRefs returns every GeoData reference in rule order.
func (p Profile) GeoRefs() []GeoRef {
	var refs []GeoRef
	for _, r := range p.Rules {
		if r.GeoIP != nil {
			refs = append(refs, *r.GeoIP)
		}
		if r.GeoSite != nil {
			refs = append(refs, *r.GeoSite)
		}
	}
	return refs
}

// Legacy v1 structs exist only at the storage migration boundary.
type legacyProfile struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	RouteOrder []string `json:"route_order"`
	Lists      struct {
		Direct []legacyRule `json:"direct"`
		Proxy  []legacyRule `json:"proxy"`
	} `json:"lists"`
	DomainStrategy string `json:"domain_strategy"`
	GlobalProxy    bool   `json:"global_proxy"`
	Revision       int    `json:"revision"`
	State          string `json:"state"`
	Restricted     bool   `json:"restricted"`
	Builtin        bool   `json:"builtin,omitempty"`
}

type legacyRule struct {
	Type  string `json:"type"`
	Value string `json:"value"`
	Port  int    `json:"port,omitempty"`
}

func migrateLegacyProfile(lp legacyProfile) (Profile, error) {
	p := Profile{
		ID: lp.ID, Name: lp.Name, Mode: ModeGlobalDirect, Rules: []Rule{},
		DefaultAction: ActionDirect, DomainStrategy: lp.DomainStrategy,
		Revision: lp.Revision, State: lp.State, Restricted: lp.Restricted, Builtin: lp.Builtin,
	}
	if lp.GlobalProxy {
		p.Mode, p.DefaultAction = ModeGlobalProxy, ActionProxy
	}
	if p.DomainStrategy == "" {
		p.DomainStrategy = StrategyIPIfNonMatch
	}
	order := lp.RouteOrder
	if len(order) == 0 {
		order = []string{"direct", "proxy"}
	}
	rules := make([]Rule, 0)
	seq := 0
	appendRule := func(r Rule, action Action) {
		seq++
		r.ID = fmt.Sprintf("migrated_%d", seq)
		r.Action = action
		rules = append(rules, r)
	}
	for _, category := range order {
		var list []legacyRule
		var action Action
		switch category {
		case "direct":
			list, action = lp.Lists.Direct, ActionDirect
		case "proxy":
			list, action = lp.Lists.Proxy, ActionProxy
		default:
			return Profile{}, vmerrors.New(vmerrors.CodeValidation, "profiles.migrate",
				fmt.Sprintf("unsupported legacy route_order entry: %q", category))
		}
		for _, lr := range list {
			value := strings.TrimSpace(lr.Value)
			switch lr.Type {
			case "domain":
				appendRule(Rule{ExactDomains: []string{value}}, action)
			case "suffix":
				appendRule(Rule{DomainSuffixes: []string{strings.TrimPrefix(value, ".")}}, action)
			case "ip":
				appendRule(Rule{IPs: []string{value}}, action)
			case "geoip":
				appendRule(Rule{GeoIP: &GeoRef{DatasetID: DefaultGeoIPDatasetID, Category: value}}, action)
			case "geosite":
				appendRule(Rule{GeoSite: &GeoRef{DatasetID: DefaultGeoSiteDatasetID, Category: value}}, action)
			case "port":
				appendRule(Rule{Ports: []PortRange{{From: lr.Port, To: lr.Port}}}, action)
			default:
				return Profile{}, vmerrors.New(vmerrors.CodeValidation, "profiles.migrate",
					fmt.Sprintf("unsupported legacy rule type: %q", lr.Type))
			}
		}
	}
	p.Rules = rules
	if !lp.GlobalProxy {
		if len(rules) > 0 {
			p.Mode, p.DefaultAction = ModeSelective, ActionDirect
		} else {
			p.Mode, p.DefaultAction = ModeGlobalDirect, ActionDirect
		}
	}
	p.Normalize()
	if err := p.Validate(); err != nil {
		return Profile{}, err
	}
	return p, nil
}

// ParseProfileJSON decodes a complete normalized profile document with strict
// unknown-field rejection. It is used by the full JSON editor boundary.
func ParseProfileJSON(data []byte) (Profile, error) {
	p, err := decodeNormalizedProfile(data)
	if err != nil {
		return Profile{}, err
	}
	if strings.TrimSpace(p.DomainStrategy) == "" {
		return Profile{}, vmerrors.New(vmerrors.CodeValidation, "profiles.parse", "domain_strategy is required")
	}
	if strings.TrimSpace(string(p.DefaultAction)) == "" {
		return Profile{}, vmerrors.New(vmerrors.CodeValidation, "profiles.parse", "default_action is required")
	}
	p.Normalize()
	if err := p.Validate(); err != nil {
		return Profile{}, err
	}
	return p, nil
}

func decodeNormalizedProfile(data []byte) (Profile, error) {
	var p Profile
	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&p); err != nil {
		return Profile{}, vmerrors.Wrap(vmerrors.CodeValidation, "profiles.parse", err)
	}
	var extra any
	if err := dec.Decode(&extra); err == nil {
		return Profile{}, vmerrors.New(vmerrors.CodeValidation, "profiles.parse", "trailing JSON value")
	}
	if p.Rules == nil {
		p.Rules = []Rule{}
	}
	return p, nil
}

// ValidateAssignments checks that every assignment references an existing
// profile. Duplicate server entries are refused; the result is sorted by
// server ID so persistence is deterministic.
func ValidateAssignments(items []Assignment, knownProfiles map[string]bool) error {
	seen := map[string]bool{}
	for _, a := range items {
		if strings.TrimSpace(a.ServerID) == "" {
			return vmerrors.New(vmerrors.CodeValidation, "profiles.assignments", "assignment server_id is empty")
		}
		if seen[a.ServerID] {
			return vmerrors.New(vmerrors.CodeValidation, "profiles.assignments", "duplicate server assignment")
		}
		seen[a.ServerID] = true
		if !knownProfiles[a.ProfileID] {
			return vmerrors.New(vmerrors.CodeNotFound, "profiles.assignments", "assigned profile does not exist")
		}
	}
	return nil
}

// SortAssignments orders assignments by server ID.
func SortAssignments(items []Assignment) {
	sort.Slice(items, func(i, j int) bool { return items[i].ServerID < items[j].ServerID })
}
