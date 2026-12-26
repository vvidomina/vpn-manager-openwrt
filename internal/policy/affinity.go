package policy

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Task M-05 (D-56) owns the conntrack-mark class bits. The TPROXY packet
// mark (FwMark) is a separate kernel namespace and is never used for
// connection state. Writes preserve non-project bits.
const (
	ctMarkClassMask = uint32(0x30000000)
	ctMarkKeepMask  = uint32(0xCFFFFFFF)
	ctMarkDirect    = uint32(0x10000000)
	ctMarkProxy     = uint32(0x20000000)
	ctMarkBlock     = uint32(0x30000000)
)

const (
	exprMetaNFProtoIPv4Ne = `{"match":{"op":"!=","left":{"meta":{"key":"nfproto"}},"right":"ipv4"}}`
	exprReturn            = `{"return":null}`
	exprDrop              = `{"drop":null}`
)

func ctMarkSetScript(class uint32) string {
	return fmt.Sprintf("ct mark set ct mark & 0x%x | 0x%x", ctMarkKeepMask, class)
}

func ctMarkMatchJSON(class uint32) string {
	return fmt.Sprintf(`{"match":{"op":"==","left":{"&":[{"ct":{"key":"mark"}},805306368]},"right":%d}}`, class)
}

func ctMarkMangleJSON(class uint32) string {
	switch class {
	case ctMarkDirect:
		return fmt.Sprintf(`{"mangle":{"key":{"ct":{"key":"mark"}},"value":{"|":[{"&":[{"ct":{"key":"mark"}},3758096383]},%d]}}}`, class)
	case ctMarkProxy:
		return fmt.Sprintf(`{"mangle":{"key":{"ct":{"key":"mark"}},"value":{"|":[{"&":[{"ct":{"key":"mark"}},4026531839]},%d]}}}`, class)
	case ctMarkBlock:
		return fmt.Sprintf(`{"mangle":{"key":{"ct":{"key":"mark"}},"value":{"|":[{"ct":{"key":"mark"}},%d]}}}`, class)
	default:
		panic(fmt.Sprintf("unsupported connection class %#x", class))
	}
}

func nftMatchRight(right string) string {
	if right != "" {
		numeric := true
		for _, c := range right {
			if c < '0' || c > '9' {
				numeric = false
				break
			}
		}
		if numeric {
			return right
		}
	}
	return fmt.Sprintf("%q", right)
}

func exprMatch(payloadProtocol, payloadField, right string) string {
	return fmt.Sprintf(`{"match":{"op":"==","left":{"payload":{"protocol":%q,"field":%q}},"right":%s}}`, payloadProtocol, payloadField, nftMatchRight(right))
}

func exprMatchNot(payloadProtocol, payloadField, right string) string {
	if payloadProtocol == "meta" {
		return fmt.Sprintf(`{"match":{"op":"!=","left":{"meta":{"key":%q}},"right":%s}}`, payloadField, nftMatchRight(right))
	}
	return fmt.Sprintf(`{"match":{"op":"!=","left":{"payload":{"protocol":%q,"field":%q}},"right":%q}}`, payloadProtocol, payloadField, right)
}

func exprL4Proto(proto string) string {
	return fmt.Sprintf(`{"match":{"op":"==","left":{"meta":{"key":"l4proto"}},"right":%q}}`, proto)
}

func exprGoto(target string) string {
	return fmt.Sprintf(`{"goto":{"target":%q}}`, target)
}

// renderConnectionAffinityScript renders the D-56 connection-affinity policy.
// Saved conntrack class is evaluated before the current policy classification;
// TPROXY chains stay present in every mode so established PROXY connections
// keep their class or drop fail-closed instead of falling through to DIRECT.
func renderConnectionAffinityScript(d Desired) (script string, rulesByChain map[string]int, ruleExprs map[string][]string) {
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

	fmt.Fprintf(&b, "\tchain %s {\n", chainPreRouting)
	fmt.Fprintf(&b, "\t\ttype filter hook prerouting priority %d; policy accept;\n", HookPriority)
	fmt.Fprintf(&b, "\t\tcomment %q\n", chainComment(chainPreRouting, gen))

	preRules := make([]string, 0, 24)
	add := func(text string, parts ...string) {
		rule(chainPreRouting, text)
		preRules = append(preRules, "["+strings.Join(parts, ",")+"]")
	}

	// Universal exclusions, evaluated before saved connection state.
	add("meta nfproto != ipv4 return", exprMetaNFProtoIPv4Ne, exprReturn)
	add(fmt.Sprintf("iifname != %q return", d.Ingress), exprMatchNot("meta", "iifname", d.Ingress), exprReturn)
	// Router-local management traffic is excluded before any policy decision.
	add("fib daddr type local return",
		`{"match":{"op":"==","left":{"fib":{"result":"type","flags":["daddr"]}},"right":"local"}}`, exprReturn)
	// DNS is outside Phase 6 policy.
	add("udp dport 53 return", exprMatch("udp", "dport", "53"), exprReturn)
	add("tcp dport 53 return", exprMatch("tcp", "dport", "53"), exprReturn)
	// Invalid/untracked packets have no stable conntrack state in which a
	// connection class can be stored. After universal exclusions they are
	// dropped fail-closed instead of falling through to DIRECT or losing the
	// verdict because a ct mark write is a no-op for them.
	add("ct state invalid drop",
		`{"match":{"op":"in","left":{"ct":{"key":"state"}},"right":"invalid"}}`, exprDrop)
	add("ct state untracked drop",
		`{"match":{"op":"in","left":{"ct":{"key":"state"}},"right":"untracked"}}`, exprDrop)

	// Saved connection class (D-56): established flows keep their class.
	add(fmt.Sprintf("ct mark & 0x%x == 0x%x return", ctMarkClassMask, ctMarkDirect),
		ctMarkMatchJSON(ctMarkDirect), exprReturn)
	add(fmt.Sprintf("ct mark & 0x%x == 0x%x meta l4proto tcp goto %s", ctMarkClassMask, ctMarkProxy, chainTProxyTCP),
		ctMarkMatchJSON(ctMarkProxy), exprL4Proto("tcp"), exprGoto(chainTProxyTCP))
	add(fmt.Sprintf("ct mark & 0x%x == 0x%x meta l4proto udp goto %s", ctMarkClassMask, ctMarkProxy, chainTProxyUDP),
		ctMarkMatchJSON(ctMarkProxy), exprL4Proto("udp"), exprGoto(chainTProxyUDP))
	add(fmt.Sprintf("ct mark & 0x%x == 0x%x drop", ctMarkClassMask, ctMarkProxy),
		ctMarkMatchJSON(ctMarkProxy), exprDrop)
	add(fmt.Sprintf("ct mark & 0x%x == 0x%x drop", ctMarkClassMask, ctMarkBlock),
		ctMarkMatchJSON(ctMarkBlock), exprDrop)

	// Unmarked established traffic from before the mechanism existed is
	// legacy DIRECT; new/related/untracked/invalid traffic is classified
	// under the current policy below.
	add("ct state established "+ctMarkSetScript(ctMarkDirect)+" return",
		`{"match":{"op":"in","left":{"ct":{"key":"state"}},"right":"established"}}`,
		ctMarkMangleJSON(ctMarkDirect), exprReturn)

	switch d.Mode {
	case ModeCapture:
		add("ether saddr @always_direct "+ctMarkSetScript(ctMarkDirect)+" return",
			exprMatch("ether", "saddr", "@always_direct"), ctMarkMangleJSON(ctMarkDirect), exprReturn)
		if len(d.ProxyMACs) > 0 {
			add("ether saddr != @proxy_clients "+ctMarkSetScript(ctMarkDirect)+" return",
				exprMatchNot("ether", "saddr", "@proxy_clients"), ctMarkMangleJSON(ctMarkDirect), exprReturn)
		}
		add("udp dport @udp_allow "+ctMarkSetScript(ctMarkProxy)+" goto "+chainTProxyUDP,
			exprMatch("udp", "dport", "@udp_allow"), ctMarkMangleJSON(ctMarkProxy), exprGoto(chainTProxyUDP))
		add("meta l4proto udp "+ctMarkSetScript(ctMarkDirect)+" return",
			exprL4Proto("udp"), ctMarkMangleJSON(ctMarkDirect), exprReturn)
		add("meta l4proto tcp "+ctMarkSetScript(ctMarkProxy)+" goto "+chainTProxyTCP,
			exprL4Proto("tcp"), ctMarkMangleJSON(ctMarkProxy), exprGoto(chainTProxyTCP))
		add("return", exprReturn)
	case ModeDirect:
		add("meta l4proto udp "+ctMarkSetScript(ctMarkDirect)+" return",
			exprL4Proto("udp"), ctMarkMangleJSON(ctMarkDirect), exprReturn)
		add("meta l4proto tcp "+ctMarkSetScript(ctMarkDirect)+" return",
			exprL4Proto("tcp"), ctMarkMangleJSON(ctMarkDirect), exprReturn)
		add("return", exprReturn)
	case ModeBlock:
		add("ether saddr @always_direct "+ctMarkSetScript(ctMarkDirect)+" return",
			exprMatch("ether", "saddr", "@always_direct"), ctMarkMangleJSON(ctMarkDirect), exprReturn)
		if len(d.ProxyMACs) > 0 {
			add("ether saddr != @proxy_clients "+ctMarkSetScript(ctMarkDirect)+" return",
				exprMatchNot("ether", "saddr", "@proxy_clients"), ctMarkMangleJSON(ctMarkDirect), exprReturn)
		}
		add("udp dport @udp_allow "+ctMarkSetScript(ctMarkBlock)+" drop",
			exprMatch("udp", "dport", "@udp_allow"), ctMarkMangleJSON(ctMarkBlock), exprDrop)
		add("meta l4proto udp "+ctMarkSetScript(ctMarkDirect)+" return",
			exprL4Proto("udp"), ctMarkMangleJSON(ctMarkDirect), exprReturn)
		add("meta l4proto tcp "+ctMarkSetScript(ctMarkBlock)+" drop",
			exprL4Proto("tcp"), ctMarkMangleJSON(ctMarkBlock), exprDrop)
		add("return", exprReturn)
	}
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

	tproxyTCP := []string{
		`[{"match":{"op":"!=","left":{"meta":{"key":"nfproto"}},"right":"ipv4"}},{"return":null}]`,
		fmt.Sprintf(`[{"match":{"op":"==","left":{"meta":{"key":"l4proto"}},"right":"tcp"}},{"tproxy":{"family":"ip","addr":"%s","port":%d}},{"mangle":{"key":{"meta":{"key":"mark"}},"value":%d}},{"accept":null}]`, TProxyLocalAddr, d.TProxyPort, FwMark),
		`[{"drop":null}]`,
	}
	tproxyUDP := []string{
		`[{"match":{"op":"!=","left":{"meta":{"key":"nfproto"}},"right":"ipv4"}},{"return":null}]`,
		fmt.Sprintf(`[{"match":{"op":"==","left":{"meta":{"key":"l4proto"}},"right":"udp"}},{"tproxy":{"family":"ip","addr":"%s","port":%d}},{"mangle":{"key":{"meta":{"key":"mark"}},"value":%d}},{"accept":null}]`, TProxyLocalAddr, d.TProxyPort, FwMark),
		`[{"drop":null}]`,
	}
	ruleExprs = map[string][]string{
		chainPreRouting: preRules,
		chainTProxyTCP:  tproxyTCP,
		chainTProxyUDP:  tproxyUDP,
	}
	return b.String(), rulesByChain, ruleExprs
}

// valueUsesCtMark reports any ct mark read or write in an nftables expression.
// Foreign writers can clobber the project class bits, so the whole ct-mark
// namespace is treated as owned and foreign usage is refused.
func valueUsesCtMark(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		if ct, ok := x["ct"].(map[string]any); ok && ct["key"] == "mark" {
			return true
		}
		for _, child := range x {
			if valueUsesCtMark(child) {
				return true
			}
		}
	case []any:
		for _, child := range x {
			if valueUsesCtMark(child) {
				return true
			}
		}
	}
	return false
}

func ruleUsesCtMark(r nftRuleInfo) bool {
	var v any
	if err := json.Unmarshal(r.Expr, &v); err != nil {
		return false
	}
	return valueUsesCtMark(v)
}
