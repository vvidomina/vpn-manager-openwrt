package policy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const (
	// TableFamily and TableName are the project-owned nftables identity.
	TableFamily = "inet"
	TableName   = "vpnmanager"
	// TableRef is the fully qualified project table reference.
	TableRef = "inet vpnmanager"

	// RoutingTable and FwMark are the approved candidate project resources.
	RoutingTable = 1000
	FwMark       = uint32(0x1000)
	// HookPriority is after fw4 mangle (-150) and before dstnat (-100).
	HookPriority = -145

	// DefaultIngress is the only ingress supported by the initial slice.
	DefaultIngress = "br-lan"
	// TProxyLocalAddr is the local loopback address used by the TPROXY statement.
	TProxyLocalAddr = "127.0.0.1"

	ownerCommentPrefix = "vpnmanager:v1:owner:policy:gen:"
	setCommentPrefix   = "vpnmanager:v1:set:"
	chainCommentPrefix = "vpnmanager:v1:chain:"

	chainPreRouting = "prerouting"
	chainTProxyTCP  = "tproxy_tcp"
	chainTProxyUDP  = "tproxy_udp"

	setAlwaysDirect = "always_direct"
	setProxyClients = "proxy_clients"
	setUDPAllow     = "udp_allow"
)

type executionPlan struct {
	plan         Plan
	desired      Desired
	generation   uint64
	script       string
	rulesByChain map[string]int
	ruleExprs    map[string][]string // canonical JSON expression arrays per chain
	totalRules   int
	proxyScoped  bool
}

func ownerComment(generation uint64) string {
	return fmt.Sprintf("%s%d", ownerCommentPrefix, generation)
}

func setComment(name string, generation uint64) string {
	return fmt.Sprintf("%s%s:gen:%d", setCommentPrefix, name, generation)
}

func chainComment(name string, generation uint64) string {
	return fmt.Sprintf("%s%s:gen:%d", chainCommentPrefix, name, generation)
}

func parseOwnerGeneration(comment string) (uint64, bool) {
	if !strings.HasPrefix(comment, ownerCommentPrefix) {
		return 0, false
	}
	rest := strings.TrimPrefix(comment, ownerCommentPrefix)
	if rest == "" {
		return 0, false
	}
	for _, r := range rest {
		if r < '0' || r > '9' {
			return 0, false
		}
	}
	gen, err := strconv.ParseUint(rest, 10, 64)
	if err != nil || gen == 0 {
		return 0, false
	}
	return gen, true
}

func validationErr(msg string) error {
	return vmerrors.New(vmerrors.CodeValidation, "policy.stage", msg)
}

func normalizeMAC(raw string) (string, error) {
	parts := strings.Split(raw, ":")
	if len(parts) != 6 {
		return "", fmt.Errorf("invalid MAC address %q", raw)
	}
	out := make([]string, 6)
	for i, p := range parts {
		if len(p) != 2 {
			return "", fmt.Errorf("invalid MAC address %q", raw)
		}
		v, err := strconv.ParseUint(p, 16, 8)
		if err != nil {
			return "", fmt.Errorf("invalid MAC address %q", raw)
		}
		out[i] = fmt.Sprintf("%02x", v)
	}
	first, _ := strconv.ParseUint(out[0], 16, 8)
	if first&1 != 0 {
		return "", fmt.Errorf("MAC address %q is multicast or broadcast", raw)
	}
	for _, p := range out {
		if p != "00" {
			return strings.Join(out, ":"), nil
		}
	}
	return "", fmt.Errorf("MAC address %q is all zeroes", raw)
}

func normalizeMACList(in []string) ([]string, error) {
	if len(in) == 0 {
		return nil, nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, raw := range in {
		mac, err := normalizeMAC(raw)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[mac]; ok {
			continue
		}
		seen[mac] = struct{}{}
		out = append(out, mac)
	}
	sort.Strings(out)
	return out, nil
}

func normalizePortRanges(in []PortRange) ([]PortRange, error) {
	if len(in) == 0 {
		return nil, nil
	}
	ranges := make([]PortRange, 0, len(in))
	for _, r := range in {
		if r.From < 1 || r.To > 65535 || r.From > r.To {
			return nil, fmt.Errorf("invalid UDP port range %d-%d", r.From, r.To)
		}
		if r.From <= 53 && 53 <= r.To {
			return nil, fmt.Errorf("DNS port 53 is excluded and cannot be allowlisted")
		}
		ranges = append(ranges, r)
	}
	sort.Slice(ranges, func(i, j int) bool {
		if ranges[i].From != ranges[j].From {
			return ranges[i].From < ranges[j].From
		}
		return ranges[i].To < ranges[j].To
	})
	out := make([]PortRange, 0, len(ranges))
	for _, r := range ranges {
		if len(out) == 0 {
			out = append(out, r)
			continue
		}
		last := &out[len(out)-1]
		if r.From <= last.To+1 {
			if r.To > last.To {
				last.To = r.To
			}
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

func normalizeDesired(d Desired) (Desired, error) {
	if d.Mode != ModeCapture && d.Mode != ModeDirect && d.Mode != ModeBlock {
		return Desired{}, validationErr(fmt.Sprintf("invalid policy mode %q", d.Mode))
	}
	if d.Generation == 0 {
		return Desired{}, validationErr("policy generation must be greater than zero")
	}
	ingress := d.Ingress
	if ingress == "" {
		ingress = DefaultIngress
	}
	if ingress != DefaultIngress {
		return Desired{}, validationErr(fmt.Sprintf("unsupported ingress %q; only %s is supported", d.Ingress, DefaultIngress))
	}
	if d.TProxyPort < 1 || d.TProxyPort > 65535 {
		return Desired{}, validationErr(fmt.Sprintf("invalid TPROXY port %d", d.TProxyPort))
	}
	udp, err := normalizePortRanges(d.UDPPorts)
	if err != nil {
		return Desired{}, validationErr(err.Error())
	}
	always, err := normalizeMACList(d.AlwaysDirect)
	if err != nil {
		return Desired{}, validationErr(err.Error())
	}
	proxy, err := normalizeMACList(d.ProxyMACs)
	if err != nil {
		return Desired{}, validationErr(err.Error())
	}
	return Desired{
		Mode:         d.Mode,
		Generation:   d.Generation,
		Reason:       strings.TrimSpace(d.Reason),
		UDPPorts:     udp,
		AlwaysDirect: always,
		ProxyMACs:    proxy,
		Ingress:      ingress,
		TProxyPort:   d.TProxyPort,
	}, nil
}

func cloneDesired(d Desired) Desired {
	out := d
	out.UDPPorts = append([]PortRange(nil), d.UDPPorts...)
	out.AlwaysDirect = append([]string(nil), d.AlwaysDirect...)
	out.ProxyMACs = append([]string(nil), d.ProxyMACs...)
	return out
}

func formatPortRanges(ranges []PortRange) string {
	parts := make([]string, 0, len(ranges))
	for _, r := range ranges {
		if r.From == r.To {
			parts = append(parts, strconv.Itoa(r.From))
		} else {
			parts = append(parts, fmt.Sprintf("%d-%d", r.From, r.To))
		}
	}
	return strings.Join(parts, ", ")
}

func planIDFor(d Desired) string {
	udp := formatPortRanges(d.UDPPorts)
	h := sha256.New()
	fmt.Fprintf(h, "vpnmanager-policy-v1|gen=%d|mode=%s|reason=%s|ingress=%s|port=%d|udp=%s|always=%s|proxy=%s|table=%d|mark=0x%x|prio=%d",
		d.Generation, d.Mode, d.Reason, d.Ingress, d.TProxyPort, udp,
		strings.Join(d.AlwaysDirect, ","), strings.Join(d.ProxyMACs, ","),
		RoutingTable, FwMark, HookPriority)
	return hex.EncodeToString(h.Sum(nil))
}

func renderScript(d Desired) (script string, rulesByChain map[string]int, ruleExprs map[string][]string) {
	var b strings.Builder
	gen := d.Generation
	rulesByChain = make(map[string]int)
	rule := func(chain, text string) {
		b.WriteString("\t\t")
		b.WriteString(text)
		b.WriteByte('\n')
		rulesByChain[chain]++
	}

	fmt.Fprintf(&b, "table %s %s {\n", TableFamily, TableName)
	fmt.Fprintf(&b, "\tcomment %q\n", ownerComment(gen))
	writeSet := func(name, typ string, elements string, comment string) {
		fmt.Fprintf(&b, "\tset %s {\n", name)
		fmt.Fprintf(&b, "\t\ttype %s\n", typ)
		b.WriteString("\t\tflags interval\n")
		fmt.Fprintf(&b, "\t\tcomment %q\n", comment)
		if elements != "" {
			fmt.Fprintf(&b, "\t\telements = { %s }\n", elements)
		}
		b.WriteString("\t}\n")
	}
	writeSet(setAlwaysDirect, "ether_addr", strings.Join(d.AlwaysDirect, ", "), setComment(setAlwaysDirect, gen))
	writeSet(setProxyClients, "ether_addr", strings.Join(d.ProxyMACs, ", "), setComment(setProxyClients, gen))
	writeSet(setUDPAllow, "inet_service", formatPortRanges(d.UDPPorts), setComment(setUDPAllow, gen))

	if d.Mode == ModeDirect {
		fmt.Fprintf(&b, "\tchain %s {\n", chainPreRouting)
		fmt.Fprintf(&b, "\t\ttype filter hook prerouting priority %d; policy accept;\n", HookPriority)
		fmt.Fprintf(&b, "\t\tcomment %q\n", chainComment(chainPreRouting, gen))
		directRules := make([]string, 0, 10)
		add := func(text, expr string) {
			rule(chainPreRouting, text)
			directRules = append(directRules, expr)
		}
		add("meta nfproto != ipv4 return",
			`[{"match":{"op":"!=","left":{"meta":{"key":"nfproto"}},"right":"ipv4"}},{"return":null}]`)
		add(fmt.Sprintf("iifname != %q return", d.Ingress),
			`[{"match":{"op":"!=","left":{"meta":{"key":"iifname"}},"right":"`+d.Ingress+`"}},{"return":null}]`)
		// Traffic addressed to a local router address must never enter the
		// client interception path. fib daddr type local matches every local
		// IPv4 destination; forwarded client traffic is untouched.
		add("fib daddr type local return",
			`[{"match":{"op":"==","left":{"fib":{"result":"type","flags":["daddr"]}},"right":"local"}},{"return":null}]`)
		add("ether saddr @always_direct return",
			`[{"match":{"op":"==","left":{"payload":{"protocol":"ether","field":"saddr"}},"right":"@always_direct"}},{"return":null}]`)
		add("udp dport 53 return",
			`[{"match":{"op":"==","left":{"payload":{"protocol":"udp","field":"dport"}},"right":53}},{"return":null}]`)
		add("tcp dport 53 return",
			`[{"match":{"op":"==","left":{"payload":{"protocol":"tcp","field":"dport"}},"right":53}},{"return":null}]`)
		if len(d.ProxyMACs) > 0 {
			add("ether saddr != @proxy_clients return",
				`[{"match":{"op":"!=","left":{"payload":{"protocol":"ether","field":"saddr"}},"right":"@proxy_clients"}},{"return":null}]`)
		}
		add("udp dport @udp_allow accept",
			`[{"match":{"op":"==","left":{"payload":{"protocol":"udp","field":"dport"}},"right":"@udp_allow"}},{"accept":null}]`)
		add("meta l4proto udp accept",
			`[{"match":{"op":"==","left":{"meta":{"key":"l4proto"}},"right":"udp"}},{"accept":null}]`)
		add("meta l4proto tcp accept",
			`[{"match":{"op":"==","left":{"meta":{"key":"l4proto"}},"right":"tcp"}},{"accept":null}]`)
		add("accept", `[{"accept":null}]`)
		b.WriteString("\t}\n")
		b.WriteString("}\n")
		ruleExprs = map[string][]string{chainPreRouting: directRules}
		return b.String(), rulesByChain, ruleExprs
	}

	fmt.Fprintf(&b, "\tchain %s {\n", chainPreRouting)
	fmt.Fprintf(&b, "\t\ttype filter hook prerouting priority %d; policy accept;\n", HookPriority)
	fmt.Fprintf(&b, "\t\tcomment %q\n", chainComment(chainPreRouting, gen))

	if d.Mode == ModeBlock {
		blockRules := make([]string, 0, 12)
		addBlock := func(text, expr string) {
			rule(chainPreRouting, text)
			blockRules = append(blockRules, expr)
		}
		addBlock("meta nfproto != ipv4 return",
			`[{"match":{"op":"!=","left":{"meta":{"key":"nfproto"}},"right":"ipv4"}},{"return":null}]`)
		addBlock(fmt.Sprintf("iifname != %q return", d.Ingress),
			`[{"match":{"op":"!=","left":{"meta":{"key":"iifname"}},"right":"`+d.Ingress+`"}},{"return":null}]`)
		addBlock("fib daddr type local return",
			`[{"match":{"op":"==","left":{"fib":{"result":"type","flags":["daddr"]}},"right":"local"}},{"return":null}]`)
		addBlock("ether saddr @always_direct return",
			`[{"match":{"op":"==","left":{"payload":{"protocol":"ether","field":"saddr"}},"right":"@always_direct"}},{"return":null}]`)
		addBlock("udp dport 53 return",
			`[{"match":{"op":"==","left":{"payload":{"protocol":"udp","field":"dport"}},"right":53}},{"return":null}]`)
		addBlock("tcp dport 53 return",
			`[{"match":{"op":"==","left":{"payload":{"protocol":"tcp","field":"dport"}},"right":53}},{"return":null}]`)
		if len(d.ProxyMACs) > 0 {
			addBlock("ether saddr != @proxy_clients return",
				`[{"match":{"op":"!=","left":{"payload":{"protocol":"ether","field":"saddr"}},"right":"@proxy_clients"}},{"return":null}]`)
		}
		addBlock("udp dport @udp_allow drop",
			`[{"match":{"op":"==","left":{"payload":{"protocol":"udp","field":"dport"}},"right":"@udp_allow"}},{"drop":null}]`)
		addBlock("meta l4proto udp return",
			`[{"match":{"op":"==","left":{"meta":{"key":"l4proto"}},"right":"udp"}},{"return":null}]`)
		addBlock("meta l4proto tcp drop",
			`[{"match":{"op":"==","left":{"meta":{"key":"l4proto"}},"right":"tcp"}},{"drop":null}]`)
		addBlock("return", `[{"return":null}]`)
		b.WriteString("\t}\n")
		b.WriteString("}\n")
		ruleExprs = map[string][]string{chainPreRouting: blockRules}
		return b.String(), rulesByChain, ruleExprs
	}

	preRules := make([]string, 0, 10)
	rule(chainPreRouting, "meta nfproto != ipv4 return")
	preRules = append(preRules, `[{"match":{"op":"!=","left":{"meta":{"key":"nfproto"}},"right":"ipv4"}},{"return":null}]`)

	rule(chainPreRouting, fmt.Sprintf("iifname != %q return", d.Ingress))
	preRules = append(preRules, `[{"match":{"op":"!=","left":{"meta":{"key":"iifname"}},"right":"`+d.Ingress+`"}},{"return":null}]`)

	// Router-local management traffic (SSH, LuCI and every other local
	// destination) is excluded before any set lookup or TPROXY rule. The
	// fib expression uses the kernel local route; it does not excuse
	// forwarded client traffic to other addresses.
	rule(chainPreRouting, "fib daddr type local return")
	preRules = append(preRules, `[{"match":{"op":"==","left":{"fib":{"result":"type","flags":["daddr"]}},"right":"local"}},{"return":null}]`)

	rule(chainPreRouting, "ether saddr @always_direct return")
	preRules = append(preRules, `[{"match":{"op":"==","left":{"payload":{"protocol":"ether","field":"saddr"}},"right":"@always_direct"}},{"return":null}]`)

	// DNS is excluded completely from this slice (TCP and UDP port 53).
	rule(chainPreRouting, "udp dport 53 return")
	preRules = append(preRules, `[{"match":{"op":"==","left":{"payload":{"protocol":"udp","field":"dport"}},"right":53}},{"return":null}]`)
	rule(chainPreRouting, "tcp dport 53 return")
	preRules = append(preRules, `[{"match":{"op":"==","left":{"payload":{"protocol":"tcp","field":"dport"}},"right":53}},{"return":null}]`)

	if len(d.ProxyMACs) > 0 {
		rule(chainPreRouting, "ether saddr != @proxy_clients return")
		preRules = append(preRules, `[{"match":{"op":"!=","left":{"payload":{"protocol":"ether","field":"saddr"}},"right":"@proxy_clients"}},{"return":null}]`)
	}

	rule(chainPreRouting, "udp dport @udp_allow goto tproxy_udp")
	preRules = append(preRules, `[{"match":{"op":"==","left":{"payload":{"protocol":"udp","field":"dport"}},"right":"@udp_allow"}},{"goto":{"target":"tproxy_udp"}}]`)
	rule(chainPreRouting, "meta l4proto udp return")
	preRules = append(preRules, `[{"match":{"op":"==","left":{"meta":{"key":"l4proto"}},"right":"udp"}},{"return":null}]`)
	rule(chainPreRouting, "meta l4proto tcp goto tproxy_tcp")
	preRules = append(preRules, `[{"match":{"op":"==","left":{"meta":{"key":"l4proto"}},"right":"tcp"}},{"goto":{"target":"tproxy_tcp"}}]`)
	rule(chainPreRouting, "return")
	preRules = append(preRules, `[{"return":null}]`)
	b.WriteString("\t}\n")

	fmt.Fprintf(&b, "\tchain %s {\n", chainTProxyTCP)
	fmt.Fprintf(&b, "\t\tcomment %q\n", chainComment(chainTProxyTCP, gen))
	rule(chainTProxyTCP, "meta nfproto != ipv4 return")
	rule(chainTProxyTCP, fmt.Sprintf("meta l4proto tcp tproxy ip to %s:%d meta mark set 0x%x accept", TProxyLocalAddr, d.TProxyPort, FwMark))
	rule(chainTProxyTCP, "drop")
	b.WriteString("\t}\n")

	fmt.Fprintf(&b, "\tchain %s {\n", chainTProxyUDP)
	fmt.Fprintf(&b, "\t\tcomment %q\n", chainComment(chainTProxyUDP, gen))
	rule(chainTProxyUDP, "meta nfproto != ipv4 return")
	rule(chainTProxyUDP, fmt.Sprintf("meta l4proto udp tproxy ip to %s:%d meta mark set 0x%x accept", TProxyLocalAddr, d.TProxyPort, FwMark))
	rule(chainTProxyUDP, "drop")
	b.WriteString("\t}\n")
	b.WriteString("}\n")

	ruleExprs = map[string][]string{
		chainPreRouting: preRules,
		chainTProxyTCP: {
			`[{"match":{"op":"!=","left":{"meta":{"key":"nfproto"}},"right":"ipv4"}},{"return":null}]`,
			fmt.Sprintf(`[{"match":{"op":"==","left":{"meta":{"key":"l4proto"}},"right":"tcp"}},{"tproxy":{"family":"ip","addr":"%s","port":%d}},{"mangle":{"key":{"meta":{"key":"mark"}},"value":%d}},{"accept":null}]`, TProxyLocalAddr, d.TProxyPort, FwMark),
			`[{"drop":null}]`,
		},
		chainTProxyUDP: {
			`[{"match":{"op":"!=","left":{"meta":{"key":"nfproto"}},"right":"ipv4"}},{"return":null}]`,
			fmt.Sprintf(`[{"match":{"op":"==","left":{"meta":{"key":"l4proto"}},"right":"udp"}},{"tproxy":{"family":"ip","addr":"%s","port":%d}},{"mangle":{"key":{"meta":{"key":"mark"}},"value":%d}},{"accept":null}]`, TProxyLocalAddr, d.TProxyPort, FwMark),
			`[{"drop":null}]`,
		},
	}
	return b.String(), rulesByChain, ruleExprs
}

func buildExecutionPlan(d Desired) (*executionPlan, error) {
	normalized, err := normalizeDesired(d)
	if err != nil {
		return nil, err
	}
	script, counts, exprs := renderScript(normalized)
	total := 0
	for _, n := range counts {
		total += n
	}
	p := Plan{
		Desired:      cloneDesired(normalized),
		Table:        TableRef,
		Generation:   normalized.Generation,
		PlanID:       planIDFor(normalized),
		FwMark:       FwMark,
		RoutingTable: RoutingTable,
		HookPriority: HookPriority,
		Ingress:      normalized.Ingress,
		TProxyPort:   normalized.TProxyPort,
		Rules:        total,
	}
	ep := &executionPlan{
		plan:         p,
		desired:      cloneDesired(normalized),
		generation:   normalized.Generation,
		script:       script,
		rulesByChain: counts,
		ruleExprs:    exprs,
		totalRules:   total,
		proxyScoped:  len(normalized.ProxyMACs) > 0,
	}
	p.exec = ep
	ep.plan = p
	return ep, nil
}

func planMatchesExecutionPlan(plan Plan, ep *executionPlan) bool {
	if ep == nil || plan.PlanID == "" || plan.PlanID != ep.plan.PlanID {
		return false
	}
	return plan.Generation == ep.plan.Generation &&
		plan.Table == ep.plan.Table &&
		plan.Rules == ep.plan.Rules &&
		plan.Desired.Mode == ep.plan.Desired.Mode &&
		plan.Desired.Generation == ep.plan.Desired.Generation &&
		plan.Desired.Reason == ep.plan.Desired.Reason &&
		plan.Desired.Ingress == ep.plan.Desired.Ingress &&
		plan.Desired.TProxyPort == ep.plan.Desired.TProxyPort &&
		plan.FwMark == ep.plan.FwMark &&
		plan.RoutingTable == ep.plan.RoutingTable &&
		plan.HookPriority == ep.plan.HookPriority &&
		plan.Ingress == ep.plan.Ingress &&
		plan.TProxyPort == ep.plan.TProxyPort &&
		reflect.DeepEqual(plan.Desired.UDPPorts, ep.plan.Desired.UDPPorts) &&
		reflect.DeepEqual(plan.Desired.AlwaysDirect, ep.plan.Desired.AlwaysDirect) &&
		reflect.DeepEqual(plan.Desired.ProxyMACs, ep.plan.Desired.ProxyMACs)
}

type nftTableInfo struct {
	Family  string `json:"family"`
	Name    string `json:"name"`
	Comment string `json:"comment"`
	Handle  int    `json:"handle"`
}

type nftChainInfo struct {
	Family  string `json:"family"`
	Table   string `json:"table"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Hook    string `json:"hook"`
	Prio    *int   `json:"prio"`
	Policy  string `json:"policy"`
	Comment string `json:"comment"`
	Handle  int    `json:"handle"`
}

type nftSetInfo struct {
	Family  string            `json:"family"`
	Table   string            `json:"table"`
	Name    string            `json:"name"`
	Type    string            `json:"type"`
	Flags   []string          `json:"flags"`
	Comment string            `json:"comment"`
	Elem    []json.RawMessage `json:"elem"`
	Handle  int               `json:"handle"`
}

type nftRuleInfo struct {
	Family  string          `json:"family"`
	Table   string          `json:"table"`
	Chain   string          `json:"chain"`
	Handle  int             `json:"handle"`
	Comment string          `json:"comment"`
	Expr    json.RawMessage `json:"expr"`
}

type nftFlowtableInfo struct {
	Family  string   `json:"family"`
	Table   string   `json:"table"`
	Name    string   `json:"name"`
	Hook    string   `json:"hook"`
	Flags   []string `json:"flags"`
	Devices []string `json:"devices"`
}

type nftState struct {
	Tables     []nftTableInfo
	Chains     []nftChainInfo
	Sets       []nftSetInfo
	Rules      []nftRuleInfo
	Flowtables []nftFlowtableInfo
}

func parseNftState(data []byte) (*nftState, error) {
	var doc struct {
		Nftables []map[string]json.RawMessage `json:"nftables"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("parse nft JSON: %w", err)
	}
	st := &nftState{}
	for _, item := range doc.Nftables {
		for key, raw := range item {
			switch key {
			case "table":
				var v nftTableInfo
				if err := json.Unmarshal(raw, &v); err != nil {
					return nil, fmt.Errorf("parse nft table: %w", err)
				}
				st.Tables = append(st.Tables, v)
			case "chain":
				var v nftChainInfo
				if err := json.Unmarshal(raw, &v); err != nil {
					return nil, fmt.Errorf("parse nft chain: %w", err)
				}
				st.Chains = append(st.Chains, v)
			case "set":
				var v nftSetInfo
				if err := json.Unmarshal(raw, &v); err != nil {
					return nil, fmt.Errorf("parse nft set: %w", err)
				}
				st.Sets = append(st.Sets, v)
			case "rule":
				var v nftRuleInfo
				if err := json.Unmarshal(raw, &v); err != nil {
					return nil, fmt.Errorf("parse nft rule: %w", err)
				}
				st.Rules = append(st.Rules, v)
			case "flowtable":
				var v nftFlowtableInfo
				if err := json.Unmarshal(raw, &v); err != nil {
					return nil, fmt.Errorf("parse nft flowtable: %w", err)
				}
				st.Flowtables = append(st.Flowtables, v)
			}
		}
	}
	return st, nil
}

func (s *nftState) findTable(family, name string) *nftTableInfo {
	for i := range s.Tables {
		if s.Tables[i].Family == family && s.Tables[i].Name == name {
			return &s.Tables[i]
		}
	}
	return nil
}

func (s *nftState) tablesIn(family, name string) bool { return s.findTable(family, name) != nil }

func (s *nftState) chainsIn(family, table string) []nftChainInfo {
	var out []nftChainInfo
	for _, c := range s.Chains {
		if c.Family == family && c.Table == table {
			out = append(out, c)
		}
	}
	return out
}

func (s *nftState) setsIn(family, table string) []nftSetInfo {
	var out []nftSetInfo
	for _, v := range s.Sets {
		if v.Family == family && v.Table == table {
			out = append(out, v)
		}
	}
	return out
}

func (s *nftState) rulesIn(family, table, chain string) []nftRuleInfo {
	var out []nftRuleInfo
	for _, r := range s.Rules {
		if r.Family == family && r.Table == table && r.Chain == chain {
			out = append(out, r)
		}
	}
	return out
}

func (s *nftState) countRulesIn(family, table string) int {
	n := 0
	for _, r := range s.Rules {
		if r.Family == family && r.Table == table {
			n++
		}
	}
	return n
}

func parseMacElements(elems []json.RawMessage) ([]string, error) {
	seen := make(map[string]struct{}, len(elems))
	out := make([]string, 0, len(elems))
	for _, raw := range elems {
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return nil, fmt.Errorf("set element is not a MAC string: %w", err)
		}
		mac, err := normalizeMAC(s)
		if err != nil {
			return nil, err
		}
		if _, ok := seen[mac]; ok {
			continue
		}
		seen[mac] = struct{}{}
		out = append(out, mac)
	}
	sort.Strings(out)
	return out, nil
}

func jsonToInt(raw json.RawMessage) (int, error) {
	var v float64
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, err
	}
	if v != float64(int(v)) {
		return 0, fmt.Errorf("non-integer set element")
	}
	return int(v), nil
}

func parsePortElements(elems []json.RawMessage) ([]PortRange, error) {
	ranges := make([]PortRange, 0, len(elems))
	for _, raw := range elems {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		switch x := v.(type) {
		case float64:
			if x != float64(int(x)) {
				return nil, fmt.Errorf("non-integer port element")
			}
			p := int(x)
			ranges = append(ranges, PortRange{From: p, To: p})
		case map[string]any:
			rr, ok := x["range"].([]any)
			if !ok || len(rr) != 2 {
				return nil, fmt.Errorf("unsupported port set element")
			}
			a, ok1 := rr[0].(float64)
			b, ok2 := rr[1].(float64)
			if !ok1 || !ok2 {
				return nil, fmt.Errorf("unsupported port range element")
			}
			ranges = append(ranges, PortRange{From: int(a), To: int(b)})
		default:
			return nil, fmt.Errorf("unsupported port set element type")
		}
	}
	if len(ranges) == 0 {
		return nil, nil
	}
	sort.Slice(ranges, func(i, j int) bool {
		if ranges[i].From != ranges[j].From {
			return ranges[i].From < ranges[j].From
		}
		return ranges[i].To < ranges[j].To
	})
	out := make([]PortRange, 0, len(ranges))
	for _, r := range ranges {
		if len(out) == 0 {
			out = append(out, r)
			continue
		}
		last := &out[len(out)-1]
		if r.From <= last.To+1 {
			if r.To > last.To {
				last.To = r.To
			}
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

func hasStringFlag(flags []string, want string) bool {
	for _, f := range flags {
		if f == want {
			return true
		}
	}
	return false
}

func jsonEqualLiteral(actualRaw json.RawMessage, expectedLiteral string) bool {
	var actual, expected any
	if err := json.Unmarshal(actualRaw, &actual); err != nil {
		return false
	}
	if err := json.Unmarshal([]byte(expectedLiteral), &expected); err != nil {
		return false
	}
	return reflect.DeepEqual(actual, expected)
}

// verifyOwnedTable validates the complete project table against executionPlan.
// It is used for post-Apply verification, Rollback verification and Status.
func verifyOwnedTable(st *nftState, ep *executionPlan) error {
	table := st.findTable(TableFamily, TableName)
	if table == nil {
		return fmt.Errorf("table %s is missing", TableRef)
	}
	if table.Comment != ownerComment(ep.generation) {
		return fmt.Errorf("table ownership/generation comment mismatch: got %q, want %q", table.Comment, ownerComment(ep.generation))
	}

	wantSets := map[string]struct {
		typ  string
		comm string
	}{
		setAlwaysDirect: {"ether_addr", setComment(setAlwaysDirect, ep.generation)},
		setProxyClients: {"ether_addr", setComment(setProxyClients, ep.generation)},
		setUDPAllow:     {"inet_service", setComment(setUDPAllow, ep.generation)},
	}
	sets := st.setsIn(TableFamily, TableName)
	if len(sets) != len(wantSets) {
		return fmt.Errorf("unexpected set count in %s: got %d, want %d", TableRef, len(sets), len(wantSets))
	}
	for _, s := range sets {
		want, ok := wantSets[s.Name]
		if !ok {
			return fmt.Errorf("unexpected set %q in %s", s.Name, TableRef)
		}
		if s.Type != want.typ {
			return fmt.Errorf("set %q type mismatch: got %q, want %q", s.Name, s.Type, want.typ)
		}
		if s.Comment != want.comm {
			return fmt.Errorf("set %q comment mismatch", s.Name)
		}
		if !hasStringFlag(s.Flags, "interval") {
			return fmt.Errorf("set %q lacks interval flag", s.Name)
		}
		switch s.Name {
		case setAlwaysDirect:
			got, err := parseMacElements(s.Elem)
			if err != nil {
				return fmt.Errorf("set %q elements: %w", s.Name, err)
			}
			if !reflect.DeepEqual(got, ep.desired.AlwaysDirect) && !(len(got) == 0 && len(ep.desired.AlwaysDirect) == 0) {
				return fmt.Errorf("set %q elements mismatch", s.Name)
			}
		case setProxyClients:
			got, err := parseMacElements(s.Elem)
			if err != nil {
				return fmt.Errorf("set %q elements: %w", s.Name, err)
			}
			if !reflect.DeepEqual(got, ep.desired.ProxyMACs) && !(len(got) == 0 && len(ep.desired.ProxyMACs) == 0) {
				return fmt.Errorf("set %q elements mismatch", s.Name)
			}
		case setUDPAllow:
			got, err := parsePortElements(s.Elem)
			if err != nil {
				return fmt.Errorf("set %q elements: %w", s.Name, err)
			}
			if !reflect.DeepEqual(got, ep.desired.UDPPorts) && !(len(got) == 0 && len(ep.desired.UDPPorts) == 0) {
				return fmt.Errorf("set %q elements mismatch", s.Name)
			}
		}
	}

	wantChains := []string{chainPreRouting, chainTProxyTCP, chainTProxyUDP}
	if ep.desired.Mode == ModeDirect {
		wantChains = []string{chainPreRouting}
	}
	chains := st.chainsIn(TableFamily, TableName)
	if len(chains) != len(wantChains) {
		return fmt.Errorf("unexpected chain count in %s: got %d, want %d", TableRef, len(chains), len(wantChains))
	}
	seenChains := make(map[string]bool, len(chains))
	for _, c := range chains {
		if seenChains[c.Name] {
			return fmt.Errorf("duplicate chain %q in %s", c.Name, TableRef)
		}
		seenChains[c.Name] = true
		if c.Comment != chainComment(c.Name, ep.generation) {
			return fmt.Errorf("chain %q comment mismatch", c.Name)
		}
		if c.Name == chainPreRouting {
			if c.Type != "filter" || c.Hook != "prerouting" || c.Policy != "accept" || c.Prio == nil || *c.Prio != HookPriority {
				return fmt.Errorf("prerouting chain hook/priority/policy mismatch")
			}
		} else if c.Type != "" || c.Hook != "" {
			return fmt.Errorf("chain %q must be a regular chain", c.Name)
		}
	}
	for _, name := range wantChains {
		if !seenChains[name] {
			return fmt.Errorf("chain %q is missing", name)
		}
	}

	totalRules := 0
	for _, chain := range wantChains {
		rules := st.rulesIn(TableFamily, TableName, chain)
		wantExprs := ep.ruleExprs[chain]
		if len(rules) != len(wantExprs) {
			return fmt.Errorf("chain %q rule count mismatch: got %d, want %d", chain, len(rules), len(wantExprs))
		}
		for i, r := range rules {
			if !jsonEqualLiteral(r.Expr, wantExprs[i]) {
				return fmt.Errorf("chain %q rule %d differs from expected plan", chain, i+1)
			}
		}
		totalRules += len(rules)
	}
	if totalRules != ep.totalRules {
		return fmt.Errorf("rule count mismatch: got %d, want %d", totalRules, ep.totalRules)
	}
	if st.countRulesIn(TableFamily, TableName) != ep.totalRules {
		return fmt.Errorf("unexpected rules in %s", TableRef)
	}
	return nil
}

func hasMetaMark(v any) bool {
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	meta, ok := m["meta"].(map[string]any)
	if !ok {
		return false
	}
	return meta["key"] == "mark"
}

func numEquals(v any, target uint32) bool {
	f, ok := v.(float64)
	return ok && f == float64(target)
}

func valueUsesMark(v any, mark uint32) bool {
	switch x := v.(type) {
	case map[string]any:
		if left, ok := x["left"]; ok && hasMetaMark(left) && numEquals(x["right"], mark) {
			return true
		}
		if key, ok := x["key"]; ok && hasMetaMark(key) && numEquals(x["value"], mark) {
			return true
		}
		if hasMetaMark(x) && numEquals(x["value"], mark) {
			return true
		}
		for _, child := range x {
			if valueUsesMark(child, mark) {
				return true
			}
		}
	case []any:
		for _, child := range x {
			if valueUsesMark(child, mark) {
				return true
			}
		}
	}
	return false
}

func ruleUsesMark(r nftRuleInfo, mark uint32) bool {
	var v any
	if err := json.Unmarshal(r.Expr, &v); err != nil {
		return false
	}
	return valueUsesMark(v, mark)
}
