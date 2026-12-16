// Package profiles implements the Profile Manager (document 11 section 9,
// document 13 sections 3-4, document 18 sections 3 and 7). It owns
// profiles.json and assignments.json and compiles a profile into a
// deterministic rule set for the Xray configuration compiler.
//
// A profile is routing rules and their behavior, not a server endpoint. Server
// selection lives in settings.json and server-to-profile assignments live in
// assignments.json. Device-to-profile assignment belongs to Phase 5.
package profiles

import (
	"fmt"
	"net"
	"regexp"
	"sort"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// SchemaVersion is the supported schema version of profiles.json and
// assignments.json.
const SchemaVersion = 1

// Canonical persistent file names inside the persistent root.
const (
	ProfilesFile    = "profiles.json"
	AssignmentsFile = "assignments.json"
)

// Documented limits (document 13 section 6).
const (
	MaxProfiles    = 64
	maxNameRunes   = 128
	maxRules       = 256
	maxRuleValue   = 512
	maxIDLength    = 64
	defaultID      = "prf_default"
	defaultName    = "Default"
	restrictedID   = "prf_restricted"
	restrictedName = "Restricted"
)

// Profile states (document 13 section 5.3).
const (
	StateDraft            = "draft"
	StateSaved            = "saved"
	StateApplied          = "applied"
	StatePendingReconnect = "pending_reconnect"
	StateInvalid          = "invalid"
)

// Rule categories and types of the approved routing model (document 18
// section 3, level L3): domain, suffix, IP/CIDR, geo, port.
const (
	CategoryDirect = "direct"
	CategoryProxy  = "proxy"

	RuleDomain  = "domain"
	RuleSuffix  = "suffix"
	RuleIP      = "ip"
	RuleGeoIP   = "geoip"
	RuleGeoSite = "geosite"
	RulePort    = "port"

	// Domain strategies accepted by Xray.
	StrategyAsIs       = "AsIs"
	StrategyIPIfNonMac = "IPIfNonMatch"
	StrategyIPOnDemand = "IPOnDemand"
)

// Rule is one approved profile rule. A rule has no category of its own: the
// list that contains it (direct or proxy) is the category.
type Rule struct {
	Type  string `json:"type"`
	Value string `json:"value"`
	// Port is used only by the port rule type; it is 0 otherwise.
	Port int `json:"port,omitempty"`
}

// Lists holds the two approved non-blocking rule lists. U9 has no blocking
// category.
type Lists struct {
	Direct []Rule `json:"direct"`
	Proxy  []Rule `json:"proxy"`
}

// Profile is the approved routing profile. It has no server_id and no
// VPN/Direct mode: those belong to settings and assignments.
type Profile struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	RouteOrder     []string `json:"route_order"`
	Lists          Lists    `json:"lists"`
	DomainStrategy string   `json:"domain_strategy"`
	GlobalProxy    bool     `json:"global_proxy"`
	Revision       int      `json:"revision"`
	State          string   `json:"state"`
	// Restricted marks the provider-limited profile. It cannot be renamed,
	// edited or removed (D-07/D-13).
	Restricted bool `json:"restricted"`
	// Builtin marks a profile created by the application, not by the user.
	Builtin bool `json:"builtin,omitempty"`
}

// Assignment binds one server of the current set to a profile. Device
// assignment belongs to Phase 5 and is not stored here.
type Assignment struct {
	ServerID  string `json:"server_id"`
	ProfileID string `json:"profile_id"`
}

// CompiledRule is one deterministic routing rule handed to the Xray compiler.
// Outbound is CategoryDirect or CategoryProxy.
type CompiledRule struct {
	Outbound string
	Type     string
	Value    string
	Port     int
}

// Ruleset is the deterministic compilation result of one profile.
type Ruleset struct {
	ProfileID      string         `json:"profile_id"`
	RouteOrder     []string       `json:"route_order"`
	DomainStrategy string         `json:"domain_strategy"`
	GlobalProxy    bool           `json:"global_proxy"`
	Rules          []CompiledRule `json:"rules"`
}

// DefaultProfile returns the approved first-run profile.
func DefaultProfile() Profile {
	return Profile{
		ID:             defaultID,
		Name:           defaultName,
		RouteOrder:     []string{CategoryDirect, CategoryProxy},
		Lists:          Lists{Direct: []Rule{}, Proxy: []Rule{}},
		DomainStrategy: StrategyIPIfNonMac,
		GlobalProxy:    true,
		Revision:       1,
		// A built-in profile is saved on disk, not running. "applied" is
		// derived from a running child and is never persisted as a claim.
		State:   StateSaved,
		Builtin: true,
	}
}

// RestrictedProfile returns the built-in provider-limited profile. It has no
// user rules and cannot be modified.
func RestrictedProfile() Profile {
	return Profile{
		ID:             restrictedID,
		Name:           restrictedName,
		RouteOrder:     []string{CategoryDirect, CategoryProxy},
		Lists:          Lists{Direct: []Rule{}, Proxy: []Rule{}},
		DomainStrategy: StrategyIPIfNonMac,
		GlobalProxy:    true,
		Revision:       1,
		State:          StateSaved,
		Restricted:     true,
		Builtin:        true,
	}
}

// IsRestrictedID reports whether id names the protected profile.
func IsRestrictedID(id string) bool { return id == restrictedID }

// Normalize fills documented defaults and copies the rule lists so callers
// cannot share backing arrays.
func (p *Profile) Normalize() {
	if len(p.RouteOrder) == 0 {
		p.RouteOrder = []string{CategoryDirect, CategoryProxy}
	}
	if p.DomainStrategy == "" {
		p.DomainStrategy = StrategyIPIfNonMac
	}
	if p.Lists.Direct == nil {
		p.Lists.Direct = []Rule{}
	}
	if p.Lists.Proxy == nil {
		p.Lists.Proxy = []Rule{}
	}
	if p.Revision <= 0 {
		p.Revision = 1
	}
	if p.State == "" {
		p.State = StateSaved
	}
	p.Lists.Direct = append([]Rule(nil), p.Lists.Direct...)
	p.Lists.Proxy = append([]Rule(nil), p.Lists.Proxy...)
	p.RouteOrder = append([]string(nil), p.RouteOrder...)
}

var (
	codeRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
	idRE   = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
)

// validDomainName checks a domain using DNS label boundaries. Domain and
// suffix rules require complete labels: empty labels, leading/trailing hyphens,
// trailing dots and matcher prefixes are rejected. Mixed case is preserved;
// no case normalization is applied. An underscore inside a label remains
// accepted for compatibility with existing internal names.
func validDomainName(value string) bool {
	if value == "" || len(value) > 253 {
		return false
	}
	labels := strings.Split(value, ".")
	for _, label := range labels {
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
		// Each label must start and end with an alphanumeric character.
		first, last := label[0], label[len(label)-1]
		if !((first >= 'a' && first <= 'z') || (first >= 'A' && first <= 'Z') || (first >= '0' && first <= '9')) {
			return false
		}
		if !((last >= 'a' && last <= 'z') || (last >= 'A' && last <= 'Z') || (last >= '0' && last <= '9')) {
			return false
		}
	}
	return true
}

// Validate checks the profile schema and the approved routing model. It never
// changes the profile.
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
	if len(p.RouteOrder) != 2 {
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate",
			"route_order must contain exactly direct and proxy")
	}
	seen := map[string]bool{}
	for _, category := range p.RouteOrder {
		if category != CategoryDirect && category != CategoryProxy {
			return vmerrors.New(vmerrors.CodeValidation, "profiles.validate",
				fmt.Sprintf("unsupported route_order entry: %q", category))
		}
		if seen[category] {
			return vmerrors.New(vmerrors.CodeValidation, "profiles.validate",
				"route_order contains a duplicate category")
		}
		seen[category] = true
	}
	switch p.DomainStrategy {
	case StrategyAsIs, StrategyIPIfNonMac, StrategyIPOnDemand:
	default:
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate",
			fmt.Sprintf("unsupported domain_strategy: %q", p.DomainStrategy))
	}
	if len(p.Lists.Direct)+len(p.Lists.Proxy) > maxRules {
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "too many profile rules")
	}
	for _, list := range [][]Rule{p.Lists.Direct, p.Lists.Proxy} {
		for i, rule := range list {
			if err := validateRule(rule); err != nil {
				return fmt.Errorf("rule %d: %w", i+1, err)
			}
		}
	}
	if p.Restricted && p.ID != restrictedID {
		return vmerrors.New(vmerrors.CodeForbidden, "profiles.validate",
			"the restricted profile cannot be redefined")
	}
	return nil
}

func validateRule(r Rule) error {
	value := strings.TrimSpace(r.Value)
	if len(value) > maxRuleValue {
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "rule value is too long")
	}
	switch r.Type {
	case RuleDomain:
		if value == "" || strings.ContainsAny(value, " /\\:@") || !validDomainName(value) {
			return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "invalid domain rule")
		}
	case RuleSuffix:
		trimmed := strings.TrimPrefix(value, ".")
		if trimmed == "" || strings.ContainsAny(trimmed, " /\\:@") || !validDomainName(trimmed) {
			return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "invalid domain suffix rule")
		}
	case RuleIP:
		if _, _, err := net.ParseCIDR(value); err != nil {
			if net.ParseIP(value) == nil {
				return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "invalid IP or CIDR rule")
			}
		}
	case RuleGeoIP, RuleGeoSite:
		if !codeRE.MatchString(value) {
			return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "invalid geo code")
		}
	case RulePort:
		if r.Port < 1 || r.Port > 65535 {
			return vmerrors.New(vmerrors.CodeValidation, "profiles.validate", "invalid port rule")
		}
	default:
		return vmerrors.New(vmerrors.CodeValidation, "profiles.validate",
			fmt.Sprintf("unsupported rule type: %q", r.Type))
	}
	return nil
}

// Compile returns the deterministic rule set of a profile: categories follow
// route_order, rules inside one category keep their saved order. The same
// profile always compiles to the same result.
func (p Profile) Compile() (Ruleset, error) {
	if err := p.Validate(); err != nil {
		return Ruleset{}, err
	}
	set := Ruleset{
		ProfileID:      p.ID,
		RouteOrder:     append([]string(nil), p.RouteOrder...),
		DomainStrategy: p.DomainStrategy,
		GlobalProxy:    p.GlobalProxy,
		Rules:          []CompiledRule{},
	}
	for _, category := range p.RouteOrder {
		list := p.Lists.Direct
		if category == CategoryProxy {
			list = p.Lists.Proxy
		}
		for _, rule := range list {
			set.Rules = append(set.Rules, CompiledRule{
				Outbound: category,
				Type:     rule.Type,
				Value:    strings.TrimSpace(rule.Value),
				Port:     rule.Port,
			})
		}
	}
	return set, nil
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
