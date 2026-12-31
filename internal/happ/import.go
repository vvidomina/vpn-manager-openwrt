// Package happ is an import adapter for HAPP routing links. HAPP quirks stay
// here; the normalized profiles model has no HAPP-specific fields.
package happ

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/netip"
	"sort"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/geodata"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const (
	maxLinkLength         = 64 * 1024
	maxProviderJSONLength = 1024 * 1024
)

// FieldReport classifies every top-level HAPP field seen in the payload.
type FieldReport struct {
	Field    string `json:"field"`
	Category string `json:"category"` // imported, metadata, source, deferred_phase7, unsupported
	Message  string `json:"message"`
}

// Source is a HAPP GeoIP/GeoSite source reference. Registration is performed
// by the caller only after confirmation policy is satisfied.
type Source struct {
	Kind                 string `json:"kind"`
	URL                  string `json:"url"`
	DatasetID            string `json:"dataset_id"`
	Name                 string `json:"name"`
	SourceName           string `json:"source_name"`
	Canonical            bool   `json:"canonical"`
	RequiresConfirmation bool   `json:"requires_confirmation"`
	Supported            bool   `json:"supported"`
	Message              string `json:"message"`
}

type Report struct {
	Profile              profiles.Profile `json:"profile"`
	Fields               []FieldReport    `json:"fields"`
	Imported             []string         `json:"imported"`
	Unsupported          []string         `json:"unsupported"`
	Attention            []string         `json:"attention"`
	SemanticDifferences  []string         `json:"semantic_differences"`
	Sources              []Source         `json:"sources"`
	RouteOrder           []string         `json:"route_order"`
	RouteOrderSource     string           `json:"route_order_source"`
	NeedsRouteOrder      bool             `json:"needs_route_order"`
	NeedsURLConfirmation bool             `json:"needs_url_confirmation"`
	LastUpdated          string           `json:"last_updated,omitempty"`
	InputFormat          string           `json:"input_format"`
	DeferredPhase7       []string         `json:"deferred_phase7"`
	Complete             bool             `json:"complete"`
}

type ParseOptions struct {
	// RouteOrder is an explicit user choice when the link omits or has an
	// unrecognized RouteOrder. It is one of the six group permutations.
	RouteOrder string
}

type rawProfile struct {
	fields map[string]json.RawMessage
	names  []string
}

var knownFields = map[string]bool{
	"Name": true, "GlobalProxy": true, "RouteOrder": true, "DomainStrategy": true,
	"DirectSites": true, "DirectIp": true, "ProxySites": true, "ProxyIp": true,
	"BlockSites": true, "BlockIp": true,
	"Geoipurl": true, "Geositeurl": true, "LastUpdated": true,
	"RemoteDNSType": true, "RemoteDNSDomain": true, "RemoteDNSIP": true,
	"DomesticDNSType": true, "DomesticDNSDomain": true, "DomesticDNSIP": true,
	"DnsHosts": true, "FakeDNS": true, "UseChunkFiles": true,
}

func decodeJSONObject(data []byte, scope string) (rawProfile, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var obj map[string]json.RawMessage
	if err := dec.Decode(&obj); err != nil || obj == nil {
		return rawProfile{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse", scope+" must be a JSON object")
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return rawProfile{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse", scope+" has trailing or malformed JSON data")
	}
	rp := rawProfile{fields: obj}
	for k := range obj {
		rp.names = append(rp.names, k)
	}
	return rp, nil
}

func parseLinkPayload(raw string) (rawProfile, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxLinkLength {
		return rawProfile{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse", "HAPP routing link is empty or too long")
	}
	const prefix = "happ://routing/onadd/"
	if !strings.HasPrefix(raw, prefix) {
		return rawProfile{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse", "only happ://routing/onadd/... links are supported")
	}
	payload := raw[len(prefix):]
	if payload == "" || strings.ContainsAny(payload, " \t\r\n") {
		return rawProfile{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse", "HAPP routing payload is empty or not a single line")
	}
	data, err := decodeBase64Lenient(payload)
	if err != nil {
		return rawProfile{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse", "HAPP routing payload is not Base64")
	}
	return decodeJSONObject(data, "HAPP routing payload")
}

func decodeBase64Lenient(value string) ([]byte, error) {
	value = strings.TrimSpace(value)
	value = strings.TrimRight(value, "=")
	encs := []*base64.Encoding{
		base64.RawStdEncoding, base64.RawURLEncoding,
		base64.StdEncoding, base64.URLEncoding,
	}
	for _, enc := range encs {
		if b, err := enc.DecodeString(value); err == nil {
			return b, nil
		}
	}
	return nil, fmt.Errorf("not base64")
}

func normalizeRouteOrder(raw string) ([]string, bool) {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return nil, false
	}
	seen := map[string]bool{}
	order := make([]string, 0, 3)
	for _, part := range strings.Split(raw, "-") {
		part = strings.TrimSpace(part)
		if part == "" {
			return nil, false
		}
		switch part {
		case "block", "proxy", "direct":
			if !seen[part] {
				seen[part] = true
				order = append(order, part)
			}
		default:
			return nil, false
		}
	}
	if len(order) != 3 {
		return nil, false
	}
	return order, true
}

func rawIsNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}

func rawString(rp rawProfile, key string) (string, bool, error) {
	raw, ok := rp.fields[key]
	if !ok {
		return "", false, nil
	}
	var s string
	if rawIsNull(raw) || json.Unmarshal(raw, &s) != nil {
		return "", true, fmt.Errorf("%s must be a string", key)
	}
	return s, true, nil
}

func rawStringList(rp rawProfile, key string) ([]string, bool, error) {
	raw, ok := rp.fields[key]
	if !ok {
		return nil, false, nil
	}
	var list []string
	if rawIsNull(raw) || json.Unmarshal(raw, &list) != nil {
		return nil, true, fmt.Errorf("%s must be an array of strings", key)
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		out = append(out, item)
	}
	return out, true, nil
}

func parseGlobalProxy(rp rawProfile) (val bool, present bool, err error) {
	raw, ok := rp.fields["GlobalProxy"]
	if !ok {
		return false, false, nil
	}
	if rawIsNull(raw) {
		return false, true, fmt.Errorf("GlobalProxy must be a boolean or \"true\"/\"false\"")
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err == nil {
		return b, true, nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "true":
			return true, true, nil
		case "false":
			return false, true, nil
		}
	}
	return false, true, fmt.Errorf("GlobalProxy must be a boolean or \"true\"/\"false\"")
}

type groupLists struct {
	directSites, directIP []string
	proxySites, proxyIP   []string
	blockSites, blockIP   []string
	fieldPresent          map[string]bool
}

func normalizeDomainValue(value string) string {
	return strings.TrimSuffix(strings.TrimSpace(value), ".")
}

func convertSiteEntry(entry string, action profiles.Action, geositeRef profiles.GeoRef) (profiles.Rule, error) {
	r := profiles.Rule{Action: action}
	switch {
	case strings.HasPrefix(entry, "full:"):
		v := normalizeDomainValue(entry[len("full:"):])
		if v == "" {
			return r, fmt.Errorf("empty full: domain")
		}
		r.ExactDomains = []string{v}
	case strings.HasPrefix(entry, "domain:"):
		v := strings.TrimPrefix(normalizeDomainValue(entry[len("domain:"):]), ".")
		if v == "" {
			return r, fmt.Errorf("empty domain: suffix")
		}
		r.DomainSuffixes = []string{v}
	case strings.HasPrefix(entry, "geosite:"):
		cat := strings.TrimSpace(entry[len("geosite:"):])
		if cat == "" {
			return r, fmt.Errorf("empty geosite: category")
		}
		r.GeoSite = &profiles.GeoRef{DatasetID: geositeRef.DatasetID, Category: cat}
	case strings.Contains(entry, ":"):
		prefix := entry[:strings.Index(entry, ":")]
		return r, fmt.Errorf("unsupported site matcher %q (only full:, domain: and geosite: are supported)", prefix)
	default:
		return r, fmt.Errorf("unsupported bare site entry %q (use full:, domain: or geosite:)", entry)
	}
	return r, nil
}

func convertIPEntry(entry string, action profiles.Action, geoIPRef profiles.GeoRef) (profiles.Rule, error) {
	r := profiles.Rule{Action: action}
	if strings.HasPrefix(entry, "geoip:") {
		cat := strings.TrimSpace(entry[len("geoip:"):])
		if cat == "" {
			return r, fmt.Errorf("empty geoip: category")
		}
		r.GeoIP = &profiles.GeoRef{DatasetID: geoIPRef.DatasetID, Category: cat}
		return r, nil
	}
	if strings.Contains(entry, ":") {
		return r, fmt.Errorf("IPv6 and protocol-prefixed IP matchers are not supported in Phase 6: %q", entry)
	}
	if strings.ContainsAny(entry, " \\") {
		return r, fmt.Errorf("unsupported IP matcher %q", entry)
	}
	if addr, err := netip.ParseAddr(entry); err == nil {
		if !addr.Is4() {
			return r, fmt.Errorf("IPv6 is not supported in Phase 6: %q", entry)
		}
	} else if prefix, perr := netip.ParsePrefix(entry); perr != nil || !prefix.Addr().Is4() {
		return r, fmt.Errorf("unsupported IP matcher %q", entry)
	}
	r.IPs = []string{entry}
	return r, nil
}

func appendGroupRules(rules []profiles.Rule, seq *int, action profiles.Action, sites, ips []string, geoIPRef, geositeRef profiles.GeoRef, fieldSites, fieldIP string) ([]profiles.Rule, error) {
	for _, entry := range sites {
		r, err := convertSiteEntry(entry, action, geositeRef)
		if err != nil {
			return nil, fmt.Errorf("%s item %q: %w", fieldSites, entry, err)
		}
		*seq++
		r.ID = fmt.Sprintf("happ_%d", *seq)
		rules = append(rules, r)
	}
	for _, entry := range ips {
		r, err := convertIPEntry(entry, action, geoIPRef)
		if err != nil {
			return nil, fmt.Errorf("%s item %q: %w", fieldIP, entry, err)
		}
		*seq++
		r.ID = fmt.Sprintf("happ_%d", *seq)
		rules = append(rules, r)
	}
	return rules, nil
}

// ParseLink converts one happ://routing/onadd/... link into the normalized
// model plus a complete diagnostic report. It never downloads source URLs.
func ParseLink(raw string, opts ParseOptions) (Report, error) {
	rp, err := parseLinkPayload(raw)
	if err != nil {
		return Report{}, err
	}
	return parseReport(rp, opts, "happ_link")
}

// ParseJSON converts one raw provider routing JSON object (the schema used by
// RoscomVPN DEFAULT.JSON) through the same normalized path as ParseLink. It
// never downloads source URLs and rejects wrong types and trailing JSON.
func ParseJSON(raw string, opts ParseOptions) (Report, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > maxProviderJSONLength {
		return Report{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse", "provider JSON is empty or too long")
	}
	rp, err := decodeJSONObject([]byte(raw), "provider JSON")
	if err != nil {
		return Report{}, err
	}
	return parseReport(rp, opts, "provider_json")
}

func parseReport(rp rawProfile, opts ParseOptions, inputFormat string) (Report, error) {
	report := Report{
		Profile: profiles.Profile{Rules: []profiles.Rule{}}, Fields: []FieldReport{},
		Imported: []string{}, Unsupported: []string{}, Attention: []string{},
		SemanticDifferences: []string{}, Sources: []Source{}, RouteOrder: []string{},
		DeferredPhase7: []string{}, InputFormat: inputFormat,
	}
	actionForGroup := map[string]profiles.Action{
		"direct": profiles.ActionDirect, "proxy": profiles.ActionProxy, "block": profiles.ActionBlock,
	}
	overrideOrder, overrideOK := []string(nil), true
	if strings.TrimSpace(opts.RouteOrder) != "" {
		overrideOrder, overrideOK = normalizeRouteOrder(opts.RouteOrder)
		if !overrideOK {
			return Report{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse", "explicit RouteOrder must be one of the six permutations of block, proxy and direct")
		}
	}
	payloadOrderRaw, routePresent, err := rawString(rp, "RouteOrder")
	if err != nil {
		return Report{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse", err.Error())
	}
	payloadOrder, payloadOrderOK := normalizeRouteOrder(payloadOrderRaw)
	order := []string(nil)
	orderSource := ""
	switch {
	case strings.TrimSpace(opts.RouteOrder) != "":
		order, orderSource = overrideOrder, "user_override"
	case routePresent && payloadOrderOK:
		order, orderSource = payloadOrder, "payload"
	default:
		report.NeedsRouteOrder = true
	}
	report.RouteOrder = order
	report.RouteOrderSource = orderSource

	name, namePresent, err := rawString(rp, "Name")
	if err != nil {
		return Report{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse", err.Error())
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "HAPP import"
		if inputFormat == "provider_json" {
			name = "Provider JSON import"
		}
		report.Attention = append(report.Attention, "Name is missing or empty; normalized profile name defaulted to "+name)
	}
	globalProxy, gpPresent, err := parseGlobalProxy(rp)
	if err != nil {
		return Report{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse", err.Error())
	}
	if !gpPresent {
		globalProxy = false
		report.Attention = append(report.Attention, "GlobalProxy is missing; default action direct (Global Direct preset) was used explicitly")
	}
	strategy, strategyPresent, err := rawString(rp, "DomainStrategy")
	if err != nil {
		return Report{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse", err.Error())
	}
	strategy = strings.TrimSpace(strategy)
	if !strategyPresent || strategy == "" {
		strategy = profiles.StrategyIPIfNonMatch
		report.Attention = append(report.Attention, "DomainStrategy is missing; normalized default IPIfNonMatch was applied")
	}
	switch strategy {
	case profiles.StrategyAsIs, profiles.StrategyIPIfNonMatch, profiles.StrategyIPOnDemand:
	default:
		return Report{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse",
			fmt.Sprintf("unsupported HAPP DomainStrategy %q; only AsIs, IPIfNonMatch and IPOnDemand are accepted", strategy))
	}
	geoipRaw, _, err := rawString(rp, "Geoipurl")
	if err != nil {
		return Report{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse", err.Error())
	}
	geositeRaw, _, err := rawString(rp, "Geositeurl")
	if err != nil {
		return Report{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse", err.Error())
	}
	geoIPRef, geoIPSrc, geoIPField := buildSource(geodata.KindGeoIP, geoipRaw)
	geositeRef, geositeSrc, geositeField := buildSource(geodata.KindGeoSite, geositeRaw)
	if geoIPSrc.URL != "" {
		report.Sources = append(report.Sources, geoIPSrc)
		report.NeedsURLConfirmation = report.NeedsURLConfirmation || geoIPSrc.RequiresConfirmation
	}
	if geositeSrc.URL != "" {
		report.Sources = append(report.Sources, geositeSrc)
		report.NeedsURLConfirmation = report.NeedsURLConfirmation || geositeSrc.RequiresConfirmation
	}
	lists := groupLists{fieldPresent: map[string]bool{}}
	listTargets := []struct {
		key string
		dst *[]string
	}{
		{"DirectSites", &lists.directSites}, {"DirectIp", &lists.directIP},
		{"ProxySites", &lists.proxySites}, {"ProxyIp", &lists.proxyIP},
		{"BlockSites", &lists.blockSites}, {"BlockIp", &lists.blockIP},
	}
	for _, lt := range listTargets {
		vals, present, err := rawStringList(rp, lt.key)
		if err != nil {
			return Report{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse", err.Error())
		}
		lists.fieldPresent[lt.key] = present
		*lt.dst = vals
	}
	report.Profile.Name = name
	report.Profile.Mode = profiles.ModeGlobalDirect
	report.Profile.DefaultAction = profiles.ActionDirect
	if globalProxy {
		report.Profile.Mode, report.Profile.DefaultAction = profiles.ModeGlobalProxy, profiles.ActionProxy
	}
	report.Profile.DomainStrategy = strategy
	report.Profile.Rules = []profiles.Rule{}
	if !report.NeedsRouteOrder {
		rules := make([]profiles.Rule, 0, len(lists.directSites)+len(lists.directIP)+len(lists.proxySites)+len(lists.proxyIP)+len(lists.blockSites)+len(lists.blockIP))
		seq := 0
		groupData := map[string]struct {
			sites, ips          []string
			fieldSites, fieldIP string
		}{
			"direct": {lists.directSites, lists.directIP, "DirectSites", "DirectIp"},
			"proxy":  {lists.proxySites, lists.proxyIP, "ProxySites", "ProxyIp"},
			"block":  {lists.blockSites, lists.blockIP, "BlockSites", "BlockIp"},
		}
		for _, group := range order {
			gd := groupData[group]
			rules, err = appendGroupRules(rules, &seq, actionForGroup[group], gd.sites, gd.ips, geoIPRef, geositeRef, gd.fieldSites, gd.fieldIP)
			if err != nil {
				return Report{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse", err.Error())
			}
		}
		report.Profile.Rules = rules
	}
	report.SemanticDifferences = append(report.SemanticDifferences,
		"HAPP profile fields are converted into normalized VPN Manager rules; raw HAPP JSON is not stored, and HAPP serialization/boolean quirks do not leak into the model.")
	if globalProxy && len(report.Profile.Rules) > 0 {
		report.SemanticDifferences = append(report.SemanticDifferences,
			"GlobalProxy=true is represented as an explicit PROXY default with ordered HAPP rules retained as exceptions; HAPP may ignore rules while GlobalProxy is true.")
	}
	if report.NeedsRouteOrder {
		msg := "RouteOrder is missing or unrecognized; explicit user confirmation/order is required and no order was guessed"
		if routePresent && payloadOrderRaw != "" {
			msg = fmt.Sprintf("RouteOrder %q is not one of the six permutations of block, proxy and direct; explicit user confirmation/order is required", payloadOrderRaw)
		}
		report.Attention = append(report.Attention, msg)
	}
	lastUpdated := ""
	fieldCategories := map[string]string{
		"RemoteDNSType": "deferred_phase7", "RemoteDNSDomain": "deferred_phase7", "RemoteDNSIP": "deferred_phase7",
		"DomesticDNSType": "deferred_phase7", "DomesticDNSDomain": "deferred_phase7", "DomesticDNSIP": "deferred_phase7",
		"DnsHosts": "deferred_phase7", "FakeDNS": "deferred_phase7", "UseChunkFiles": "unsupported",
	}
	fieldMessages := map[string]string{
		"Name": "Imported as normalized profile name", "GlobalProxy": "Mapped to explicit default action and Global Proxy/Global Direct preset",
		"RouteOrder": "Expanded group order preserved as ordered rules", "DomainStrategy": "Preserved verbatim in routing.domainStrategy",
		"DirectSites": "Expanded to DIRECT site rules in declared group order", "DirectIp": "Expanded to DIRECT IP/GeoIP rules in declared group order",
		"ProxySites": "Expanded to PROXY site rules in declared group order", "ProxyIp": "Expanded to PROXY IP/GeoIP rules in declared group order",
		"BlockSites": "Expanded to BLOCK site rules in declared group order", "BlockIp": "Expanded to BLOCK IP/GeoIP rules in declared group order",
		"RemoteDNSType":     "HAPP DNS is deferred to Phase 7; not imported or applied",
		"RemoteDNSDomain":   "HAPP DNS is deferred to Phase 7; not imported or applied",
		"RemoteDNSIP":       "HAPP DNS is deferred to Phase 7; not imported or applied",
		"DomesticDNSType":   "HAPP DNS is deferred to Phase 7; not imported or applied",
		"DomesticDNSDomain": "HAPP DNS is deferred to Phase 7; not imported or applied",
		"DomesticDNSIP":     "HAPP DNS is deferred to Phase 7; not imported or applied",
		"DnsHosts":          "HAPP DNS hosts are deferred to Phase 7; not imported or applied",
		"FakeDNS":           "FakeDNS is deferred to Phase 7 DNS scope; not imported or applied",
		"UseChunkFiles":     "UseChunkFiles is unsupported in Phase 6 and not imported",
	}
	_ = namePresent
	sortedNames := append([]string(nil), rp.names...)
	sort.Strings(sortedNames)
	for _, key := range sortedNames {
		switch key {
		case "Name":
			report.Imported = append(report.Imported, key)
			report.Fields = append(report.Fields, FieldReport{Field: key, Category: "imported", Message: fieldMessages[key]})
		case "GlobalProxy":
			report.Imported = append(report.Imported, key)
			report.Fields = append(report.Fields, FieldReport{Field: key, Category: "imported", Message: fieldMessages[key]})
		case "RouteOrder":
			if orderSource == "payload" {
				report.Imported = append(report.Imported, key)
				report.Fields = append(report.Fields, FieldReport{Field: key, Category: "imported", Message: fieldMessages[key]})
			} else if orderSource == "user_override" {
				report.Fields = append(report.Fields, FieldReport{Field: key, Category: "attention", Message: "Payload RouteOrder was absent or unrecognized; explicit user order was applied"})
			} else {
				report.Fields = append(report.Fields, FieldReport{Field: key, Category: "attention", Message: "Unrecognized RouteOrder; explicit user order is required"})
			}
		case "DomainStrategy":
			report.Imported = append(report.Imported, key)
			report.Fields = append(report.Fields, FieldReport{Field: key, Category: "imported", Message: fieldMessages[key]})
		case "DirectSites", "DirectIp", "ProxySites", "ProxyIp", "BlockSites", "BlockIp":
			if report.NeedsRouteOrder {
				report.Fields = append(report.Fields, FieldReport{Field: key, Category: "attention", Message: "Waiting for explicit RouteOrder before expanding rules"})
			} else {
				report.Imported = append(report.Imported, key)
				report.Fields = append(report.Fields, FieldReport{Field: key, Category: "imported", Message: fieldMessages[key]})
			}
		case "Geoipurl":
			fr := FieldReport{Field: key, Category: geoIPField.Category, Message: geoIPField.Message}
			report.Fields = append(report.Fields, fr)
			if fr.Category == "unsupported" {
				report.Unsupported = append(report.Unsupported, key+": "+fr.Message)
			}
		case "Geositeurl":
			fr := FieldReport{Field: key, Category: geositeField.Category, Message: geositeField.Message}
			report.Fields = append(report.Fields, fr)
			if fr.Category == "unsupported" {
				report.Unsupported = append(report.Unsupported, key+": "+fr.Message)
			}
		case "LastUpdated":
			if raw, ok := rp.fields[key]; ok {
				if rawIsNull(raw) {
					return Report{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse", "LastUpdated must be a string or number")
				}
				var s string
				if err := json.Unmarshal(raw, &s); err == nil {
					lastUpdated = s
				} else {
					var n json.Number
					if err := json.Unmarshal(raw, &n); err == nil {
						lastUpdated = n.String()
					} else {
						return Report{}, vmerrors.New(vmerrors.CodeValidation, "happ.parse", "LastUpdated must be a string or number")
					}
				}
			}
			report.Fields = append(report.Fields, FieldReport{Field: key, Category: "metadata", Message: "HAPP LastUpdated metadata: " + lastUpdated})
		default:
			if cat, ok := fieldCategories[key]; ok {
				msg := fieldMessages[key]
				report.Fields = append(report.Fields, FieldReport{Field: key, Category: cat, Message: msg})
				if cat == "unsupported" {
					report.Unsupported = append(report.Unsupported, key+": "+msg)
				}
				if cat == "deferred_phase7" {
					report.DeferredPhase7 = append(report.DeferredPhase7, key)
				}
				continue
			}
			msg := "Unknown HAPP field; not imported"
			if !knownFields[key] {
				lower := strings.ToLower(key)
				if strings.Contains(lower, "clash") || strings.Contains(lower, "mihomo") || strings.Contains(lower, "singbox") || strings.Contains(lower, "sing-box") || key == "rules" {
					msg = "Mihomo/sing-box fields and rule formats are permanently unsupported; not imported"
				}
			}
			report.Fields = append(report.Fields, FieldReport{Field: key, Category: "unsupported", Message: msg})
			report.Unsupported = append(report.Unsupported, key+": "+msg)
		}
	}
	if !routePresent {
		msg := "RouteOrder is absent; explicit user confirmation/order is required"
		if orderSource == "user_override" {
			msg = "RouteOrder was absent; explicit user order was applied"
		}
		report.Fields = append(report.Fields, FieldReport{Field: "RouteOrder", Category: "attention", Message: msg})
	}
	for _, src := range report.Sources {
		if !src.Supported {
			continue
		}
		report.Attention = append(report.Attention,
			fmt.Sprintf("%s source %s requires explicit confirmation before URL registration; it is not downloaded during preview or import. Press Download in the Builder to install the local .dat.", src.Kind, src.URL))
	}
	if len(report.Sources) > 0 {
		report.SemanticDifferences = append(report.SemanticDifferences,
			"GeoData source URLs are represented in the shared library as URL metadata after explicit confirmation; explicit user-triggered Download installs the validated local .dat, and category compatibility is checked on use.")
	}
	report.LastUpdated = lastUpdated
	report.Complete = len(report.Unsupported) == 0 && len(report.DeferredPhase7) == 0 && !report.NeedsRouteOrder
	report.Profile.Normalize()
	if err := report.Profile.Validate(); err != nil {
		return Report{}, vmerrors.New(vmerrors.CodeValidation, "happ.validate", err.Error())
	}
	return report, nil
}
