package policy

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// Firewall4 admission integration (Task 200, supported extension point).
//
// The installed firewall4 (2025.03.17~b6e51575-r2) includes files from
// /usr/share/nftables.d/chain-pre/input/*.nft at the chain-prepend position of
// its inet fw4 input chain. VPN Manager ships one narrow rule there and never
// edits inet fw4 itself. The rule admits only TPROXY-delivered traffic
// classified by the VPN Manager mark on the LAN bridge; it is not a listener
// port exception and not a general INPUT accept.
const (
	// Fw4AdmissionRuleComment identifies the single VPN Manager-owned rule
	// inside the fw4 input chain.
	Fw4AdmissionRuleComment = "vpnmanager:tproxy-input"
	// Fw4AdmissionFile is the package-owned automatic include path.
	Fw4AdmissionFile = "/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft"
	// Fw4AdmissionRule is the exact rule text installed in that include file.
	Fw4AdmissionRule = `meta mark 0x1000 iifname "br-lan" meta l4proto { tcp, udp } accept comment "` + Fw4AdmissionRuleComment + `"`
)

// checkFw4Input verifies that TPROXY-delivered packets can pass the existing
// fw4 INPUT policy without Policy Manager taking ownership of inet fw4. When
// fw4 is absent there is no fw4 INPUT policy to pass. When fw4 is present, its
// input base chain must contain the exact VPN Manager admission rule before any
// rule that can drop, reject or divert traffic.
func checkFw4Input(st *nftState) error {
	if !st.tablesIn("inet", "fw4") {
		return nil
	}
	var input *nftChainInfo
	for i := range st.Chains {
		c := &st.Chains[i]
		if c.Family == "inet" && c.Table == "fw4" && c.Hook == "input" {
			input = c
			break
		}
	}
	if input == nil {
		return vmerrors.New(vmerrors.CodeCapability, "policy.preflight",
			"inet fw4 is present but its INPUT base chain is not observable; TPROXY activation refused")
	}
	rules := st.rulesIn("inet", "fw4", input.Name)
	admissionIndex := -1
	for i, r := range rules {
		if isFw4AdmissionRule(r) {
			if admissionIndex >= 0 {
				return vmerrors.New(vmerrors.CodeCapability, "policy.preflight",
					"inet fw4 INPUT contains duplicate VPN Manager admission rules")
			}
			admissionIndex = i
			continue
		}
		if admissionIndex < 0 && ruleCanBlockOrRedirect(r) {
			return vmerrors.New(vmerrors.CodeCapability, "policy.preflight",
				fmt.Sprintf("inet fw4 INPUT chain has a blocking or diverting rule before the VPN Manager admission rule (chain %q, rule index %d)", input.Name, i))
		}
	}
	if admissionIndex < 0 {
		return vmerrors.New(vmerrors.CodeCapability, "policy.preflight",
			"inet fw4 INPUT does not contain the VPN Manager chain-prepend admission rule; install "+
				Fw4AdmissionFile+" and reload firewall before activation")
	}
	return nil
}

func isFw4AdmissionRule(r nftRuleInfo) bool {
	if r.Comment != Fw4AdmissionRuleComment {
		return false
	}
	var expr []map[string]any
	if err := json.Unmarshal(r.Expr, &expr); err != nil {
		return false
	}
	if len(expr) != 4 {
		return false
	}
	if _, ok := expr[3]["accept"]; !ok || expr[3]["accept"] != nil {
		return false
	}
	want := map[string]bool{"mark": false, "iifname": false, "l4proto": false}
	for _, item := range expr[:3] {
		m, ok := item["match"].(map[string]any)
		if !ok || m["op"] != "==" {
			return false
		}
		left, ok := m["left"].(map[string]any)
		if !ok {
			return false
		}
		meta, ok := left["meta"].(map[string]any)
		if !ok {
			return false
		}
		key, _ := meta["key"].(string)
		switch key {
		case "mark":
			if want[key] || !numEquals(m["right"], FwMark) {
				return false
			}
			want[key] = true
		case "iifname":
			if want[key] || m["right"] != DefaultIngress {
				return false
			}
			want[key] = true
		case "l4proto":
			if want[key] || !isTCPUDPSet(m["right"]) {
				return false
			}
			want[key] = true
		default:
			return false
		}
	}
	return want["mark"] && want["iifname"] && want["l4proto"]
}

func isTCPUDPSet(v any) bool {
	obj, ok := v.(map[string]any)
	if !ok {
		return false
	}
	set, ok := obj["set"].([]any)
	if !ok || len(set) != 2 {
		return false
	}
	a, aok := set[0].(string)
	b, bok := set[1].(string)
	if !aok || !bok {
		return false
	}
	return (a == "tcp" && b == "udp") || (a == "udp" && b == "tcp")
}

// ruleCanBlockOrRedirect reports whether a rule contains a verdict that can
// stop or divert a packet before the admission rule is reached.
func ruleCanBlockOrRedirect(r nftRuleInfo) bool {
	var expr []map[string]any
	if err := json.Unmarshal(r.Expr, &expr); err != nil {
		return true
	}
	if hasVerdictKey(expr, "drop") || hasVerdictKey(expr, "reject") ||
		hasVerdictKey(expr, "jump") || hasVerdictKey(expr, "goto") ||
		hasVerdictKey(expr, "return") || hasVerdictKey(expr, "queue") {
		return true
	}
	// vmap with any non-accept verdict before the admission rule is treated as
	// potentially blocking.
	return containsNonAcceptVerdict(expr)
}

func hasVerdictKey(expr []map[string]any, key string) bool {
	for _, item := range expr {
		if _, ok := item[key]; ok {
			return true
		}
	}
	return false
}

func containsNonAcceptVerdict(v any) bool {
	switch x := v.(type) {
	case []map[string]any:
		for _, item := range x {
			for k, child := range item {
				if k == "accept" {
					continue
				}
				if k == "drop" || k == "reject" || k == "jump" || k == "goto" || k == "return" || k == "queue" {
					return true
				}
				if containsNonAcceptVerdict(child) {
					return true
				}
			}
		}
	case []any:
		for _, child := range x {
			if containsNonAcceptVerdict(child) {
				return true
			}
		}
	case map[string]any:
		for k, child := range x {
			if k == "accept" {
				continue
			}
			if k == "drop" || k == "reject" || k == "jump" || k == "goto" || k == "return" || k == "queue" {
				return true
			}
			if containsNonAcceptVerdict(child) {
				return true
			}
		}
	}
	return false
}

func isFw4Rule(r nftRuleInfo) bool {
	return r.Family == "inet" && r.Table == "fw4"
}

func isFw4InputAdmission(r nftRuleInfo, st *nftState) bool {
	if !isFw4Rule(r) || r.Comment != Fw4AdmissionRuleComment {
		return false
	}
	if !isFw4AdmissionRule(r) {
		return false
	}
	for _, c := range st.Chains {
		if c.Family == "inet" && c.Table == "fw4" && c.Name == r.Chain && c.Hook == "input" {
			return true
		}
	}
	return false
}

// admissionRuleText exposes the rule text without a trailing newline for tests
// and documentation checks.
func admissionRuleText() string { return strings.TrimSpace(Fw4AdmissionRule) }
