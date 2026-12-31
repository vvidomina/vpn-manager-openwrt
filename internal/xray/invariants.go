package xray

import (
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// invariantTProxyInbound proves that the generated configuration contains
// exactly the Xray Manager-owned transparent listener and nothing else.
func invariantTProxyInbound(cfg *Config) error {
	if len(cfg.Inbounds) != 1 {
		return invariant("generated configuration must contain exactly one transparent inbound")
	}
	ib := cfg.Inbounds[0]
	if ib.Tag != TProxyInboundTag || ib.Listen != TProxyListenAddress || ib.Port != TProxyListenPort || ib.Protocol != "dokodemo-door" {
		return invariant("transparent inbound identity/address/port/protocol mismatch")
	}
	if ib.Settings["network"] != "tcp,udp" || ib.Settings["followRedirect"] != true {
		return invariant("transparent inbound settings must enable TCP+UDP followRedirect")
	}
	if len(ib.Settings) != 2 {
		return invariant("transparent inbound has unexpected settings")
	}
	if ib.StreamSettings == nil || ib.StreamSettings.Sockopt == nil || ib.StreamSettings.Sockopt.TProxy != "tproxy" {
		return invariant("transparent inbound must set sockopt.tproxy=tproxy")
	}
	if !validSniffing(ib.Sniffing) {
		return invariant("transparent inbound must enable native sniffing for routing with routeOnly=true and http/tls/quic only")
	}
	return nil
}

// validSniffing requires the explicit D-45 sniffing contract: enabled, the
// verified HTTP/TLS/QUIC protocols only, and routeOnly so the original
// destination is never rewritten.
func validSniffing(s *SniffingConfig) bool {
	if s == nil || !s.Enabled || !s.RouteOnly || len(s.DestOverride) != 3 {
		return false
	}
	seen := map[string]bool{}
	for _, proto := range s.DestOverride {
		switch proto {
		case "http", "tls", "quic":
			if seen[proto] {
				return false
			}
			seen[proto] = true
		default:
			return false
		}
	}
	return len(seen) == 3
}

// CheckInvariants proves the configuration-level guarantees of document 18
// section 7.3.1 (G2-G6) and section 7.4.1. It cannot prove device interception
// or system traffic routing: those belong to Phase 6.
func CheckInvariants(cfg *Config, in BuildInput) error {
	if cfg == nil {
		return invariant("configuration is nil")
	}
	if err := invariantAPI(cfg); err != nil {
		return err
	}
	if err := invariantObservatory(cfg); err != nil {
		return err
	}
	if err := invariantTProxyInbound(cfg); err != nil {
		return err
	}
	for _, o := range cfg.Outbounds {
		if !strings.HasPrefix(o.Tag, ServerTagPfx) {
			continue
		}
		if err := invariantServerOutbound(o); err != nil {
			return err
		}
	}

	// G4: the balancer selector contains exactly the server outbounds of the
	// current set and no technical outbound. Matching is by prefix, like Xray.
	if cfg.Routing == nil || len(cfg.Routing.Balancers) != 1 {
		return invariant("expected exactly one balancer under routing")
	}
	bal := cfg.Routing.Balancers[0]
	if bal.Tag != BalancerTag {
		return invariant("unexpected balancer tag")
	}
	if len(bal.Selector) == 0 {
		return invariant("balancer selector is empty")
	}
	candidates := selectByPrefix(cfg.Outbounds, bal.Selector)
	if len(candidates) == 0 {
		return invariant("balancer selector matches no outbound")
	}
	for _, tag := range candidates {
		if tag == DirectTag || tag == BlackholeTag {
			return invariant("balancer selector matches a technical outbound")
		}
	}
	if in.ManualServerID != "" {
		want := ServerTag(in.ManualServerID)
		if len(candidates) != 1 || candidates[0] != want {
			return invariant("manual override selector does not contain exactly the pinned server")
		}
		for _, o := range cfg.Outbounds {
			if o.Tag != want && strings.HasPrefix(o.Tag, want) {
				return invariant("manual override selector has a tag prefix collision")
			}
		}
	}

	// G5: fallbackTag exists and matches direct_on_failure.
	wantFallback := DirectTag
	if !in.DirectOnFailure {
		wantFallback = BlackholeTag
	}
	if bal.FallbackTag != wantFallback {
		return invariant("balancer fallbackTag does not match direct_on_failure")
	}
	if !hasOutbound(cfg, wantFallback) {
		return invariant("fallback outbound is missing")
	}

	// G6: the first outbound is a server outbound, never DIRECT.
	if len(cfg.Outbounds) == 0 || cfg.Outbounds[0].Tag == DirectTag || cfg.Outbounds[0].Tag == BlackholeTag {
		return invariant("default outbound is a technical outbound")
	}
	if !strings.HasPrefix(cfg.Outbounds[0].Tag, ServerTagPfx) {
		return invariant("default outbound is not a server outbound")
	}

	// Every server outbound is reachable through the balancer and vice versa.
	serverTags := map[string]bool{}
	for _, o := range cfg.Outbounds {
		if strings.HasPrefix(o.Tag, ServerTagPfx) {
			if serverTags[o.Tag] {
				return invariant("duplicate server outbound tag")
			}
			serverTags[o.Tag] = true
		}
	}
	candidateSet := map[string]bool{}
	for _, tag := range candidates {
		candidateSet[tag] = true
	}
	if in.ManualServerID == "" && len(candidateSet) != len(serverTags) {
		return invariant("balancer candidates do not match the server outbound set")
	}

	// G2: the final rule is an explicit catch-all. G3: BLOCK maps to blackhole
	// and PROXY traffic never turns into DIRECT through a rule or catch-all.
	if len(cfg.Routing.Rules) != len(in.Ruleset.Rules)+1 {
		return invariant("routing rules do not match the compiled profile rules plus one catch-all")
	}
	last := cfg.Routing.Rules[len(cfg.Routing.Rules)-1]
	switch in.Ruleset.DefaultAction {
	case "proxy":
		if last.BalancerTag != BalancerTag || last.OutboundTag != "" {
			return invariant("catch-all does not lead to the balancer")
		}
	case "direct":
		if last.OutboundTag != DirectTag || last.BalancerTag != "" {
			return invariant("catch-all does not follow the explicit direct default")
		}
	default:
		return invariant("compiled profile has an unsupported default action")
	}
	for i, r := range cfg.Routing.Rules[:len(cfg.Routing.Rules)-1] {
		switch in.Ruleset.Rules[i].Action {
		case "direct":
			if r.OutboundTag != DirectTag || r.BalancerTag != "" {
				return invariant("direct rule does not lead to direct outbound")
			}
		case "proxy":
			if r.BalancerTag != BalancerTag || r.OutboundTag != "" {
				return invariant("proxy rule does not lead to the balancer")
			}
		case "block":
			if r.OutboundTag != BlackholeTag || r.BalancerTag != "" {
				return invariant("block rule does not lead to blackhole")
			}
		default:
			return invariant("a routing rule has an unsupported action")
		}
	}

	// domainStrategy is preserved verbatim from the normalized profile.
	if cfg.Routing.DomainStrategy != in.Ruleset.DomainStrategy {
		return invariant("routing domainStrategy differs from the profile")
	}
	if err := invariantGeoData(cfg); err != nil {
		return err
	}
	return nil
}

func invariantGeoData(cfg *Config) error {
	if cfg.GeoData == nil {
		return nil
	}
	if cfg.GeoData.Cron == "" || cfg.GeoData.Outbound == "" {
		return invariant("geodata block has empty cron or outbound")
	}
	if len(cfg.GeoData.Assets) > 100 {
		return invariant("geodata block has more than 100 assets")
	}
	seen := map[string]bool{}
	for _, a := range cfg.GeoData.Assets {
		if !strings.HasPrefix(a.URL, "https://") {
			return invariant("geodata asset is not HTTPS")
		}
		if !validGeoFileName(a.File) || seen[a.File] {
			return invariant("geodata asset file is invalid or duplicated")
		}
		seen[a.File] = true
	}
	return nil
}

func invariantServerOutbound(o Outbound) error {
	switch o.Protocol {
	case "vless", "vmess", "trojan", "hysteria":
	default:
		return invariant("server outbound has an unsupported protocol")
	}
	if o.StreamSettings == nil {
		return invariant("server outbound has no streamSettings")
	}
	stream := o.StreamSettings
	switch stream.Network {
	case "tcp", "ws", "grpc", "xhttp", "httpupgrade", "kcp", "hysteria":
	default:
		return invariant("server outbound has an unsupported transport")
	}
	switch stream.Security {
	case "none", "tls", "reality":
	default:
		return invariant("server outbound has an unsupported security")
	}
	if o.Protocol == "hysteria" {
		if stream.Network != "hysteria" || stream.Security != "tls" {
			return invariant("hysteria2 outbound does not use the hysteria transport with TLS")
		}
		if stream.HysteriaSettings == nil || stream.HysteriaSettings.Version != 2 || stream.HysteriaSettings.Auth == "" {
			return invariant("hysteria2 outbound has no hysteriaSettings version 2 auth")
		}
		if stream.TLSSettings == nil {
			return invariant("hysteria2 outbound has no tlsSettings")
		}
		settings := o.Settings
		if settings == nil {
			return invariant("hysteria2 outbound has no settings")
		}
		if version, _ := settings["version"].(int); version != 2 {
			return invariant("hysteria2 outbound settings.version is not 2")
		}
		if address, _ := settings["address"].(string); strings.TrimSpace(address) == "" {
			return invariant("hysteria2 outbound has no address")
		}
		if port, _ := settings["port"].(int); port < 1 || port > 65535 {
			return invariant("hysteria2 outbound has no valid port")
		}
	} else if stream.HysteriaSettings != nil {
		return invariant("non-hysteria outbound has hysteriaSettings")
	}
	if stream.Security == "reality" && stream.RealitySettings == nil {
		return invariant("reality outbound has no realitySettings")
	}
	if stream.Security == "tls" && stream.TLSSettings == nil {
		return invariant("tls outbound has no tlsSettings")
	}
	return nil
}

func invariantAPI(cfg *Config) error {
	if cfg.API == nil || cfg.API.Tag == "" {
		return invariant("api block is missing or has an empty tag")
	}
	if cfg.API.Listen != DefaultAPIListen && !strings.HasPrefix(cfg.API.Listen, "127.0.0.1:") {
		return invariant("api.listen is not an IPv4 loopback address")
	}
	if err := checkAPIListen(cfg.API.Listen); err != nil {
		return invariant("api.listen is not an approved loopback listener")
	}
	if len(cfg.API.Services) != 2 || cfg.API.Services[0] != ObservatoryService || cfg.API.Services[1] != RoutingService {
		return invariant("api.services must contain exactly ObservatoryService and RoutingService")
	}
	return nil
}

func invariantObservatory(cfg *Config) error {
	if cfg.Observatory == nil {
		return invariant("observatory block is missing")
	}
	if len(cfg.Observatory.SubjectSelector) == 0 {
		return invariant("observatory subjectSelector is empty")
	}
	for _, sel := range cfg.Observatory.SubjectSelector {
		if strings.TrimSpace(sel) == "" {
			return invariant("observatory subjectSelector has an empty entry")
		}
		if sel == DirectTag || sel == BlackholeTag {
			return invariant("observatory subjectSelector matches a technical outbound")
		}
	}
	if cfg.Observatory.ProbeURL == "" || cfg.Observatory.ProbeInterval == "" {
		return invariant("observatory probeUrl or probeInterval is empty")
	}
	return nil
}

func selectByPrefix(outbounds []Outbound, selectors []string) []string {
	var tags []string
	for _, o := range outbounds {
		for _, sel := range selectors {
			if strings.HasPrefix(o.Tag, sel) {
				tags = append(tags, o.Tag)
				break
			}
		}
	}
	return tags
}

func hasOutbound(cfg *Config, tag string) bool {
	for _, o := range cfg.Outbounds {
		if o.Tag == tag {
			return true
		}
	}
	return false
}

func invariant(msg string) error {
	return vmerrors.New(vmerrors.CodeValidation, "xray.build", "configuration invariant failed: "+msg)
}
