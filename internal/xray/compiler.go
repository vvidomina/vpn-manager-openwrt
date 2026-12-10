package xray

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// Fixed tags of the generated configuration.
const (
	DirectTag    = "direct"
	BlackholeTag = "blackhole"
	BalancerTag  = "vpn"
	APITag       = "api"
	ServerTagPfx = "srv-"
)

// Approved Observatory and API values (document 18 sections 7.2 and 4.1).
const (
	DefaultProbeURL      = "http://cp.cloudflare.com/generate_204"
	DefaultProbeInterval = "300s"
	DefaultAPIListen     = "127.0.0.1:18085"
	ObservatoryService   = "ObservatoryService"
)

// ServerSpec is one validated server of the current set, mapped from the
// server registry. Credentials never leave the generated file.
type ServerSpec struct {
	ID          string
	Protocol    string
	Host        string
	Port        int
	Transport   string
	Security    string
	SNI         string
	Fingerprint string
	PublicKey   string
	ShortID     string
	Flow        string
	Path        string
	HostHeader  string
	ServiceName string
	ALPN        string
	UUID        string
	Password    string
	Encryption  string
	Enabled     bool
}

// BuildInput is everything the compiler needs. It is assembled by the engine
// from settings.json, servers.json and the selected profile.
type BuildInput struct {
	Servers         []ServerSpec
	Strategy        string
	ManualServerID  string
	DirectOnFailure bool
	Ruleset         profiles.Ruleset

	APITag        string
	APIListen     string
	ProbeURL      string
	ProbeInterval string
	LogLevel      string
	AccessLog     string
	ErrorLog      string
}

// ServerTag returns the deterministic outbound tag of a server ID. Xray matches
// selector tags by prefix, so the tag stays inside the shared srv- prefix.
func ServerTag(id string) string {
	replacer := strings.NewReplacer("_", "-", " ", "-")
	return ServerTagPfx + replacer.Replace(id)
}

// Compiler generates validated Xray configurations. It performs no I/O and no
// process action.
type Compiler struct{}

// NewCompiler creates the compiler.
func NewCompiler() *Compiler { return &Compiler{} }

// BuildConfig generates the approved configuration and checks every static
// invariant. The result is deterministic for identical input.
func (*Compiler) BuildConfig(in BuildInput) (*Config, error) {
	if err := validateInput(in); err != nil {
		return nil, err
	}
	cfg := &Config{
		API: &APIConfig{
			Tag:      firstNonEmpty(in.APITag, APITag),
			Listen:   in.APIListen,
			Services: []string{ObservatoryService},
		},
		Observatory: &ObservatoryConfig{
			SubjectSelector:   []string{ServerTagPfx},
			ProbeURL:          firstNonEmpty(in.ProbeURL, DefaultProbeURL),
			ProbeInterval:     firstNonEmpty(in.ProbeInterval, DefaultProbeInterval),
			EnableConcurrency: true,
		},
		Inbounds:  []Inbound{},
		Outbounds: []Outbound{},
		Routing: &Routing{
			DomainStrategy: in.Ruleset.DomainStrategy,
			Balancers:      []BalancerRef{{Tag: BalancerTag}},
			Rules:          []Rule{},
		},
		Balancers: []Balancer{},
	}
	if in.LogLevel != "" || in.AccessLog != "" || in.ErrorLog != "" {
		cfg.Log = &LogConfig{Access: in.AccessLog, Error: in.ErrorLog, LogLevel: in.LogLevel}
	}

	serverTags := make([]string, 0, len(in.Servers))
	for _, s := range in.Servers {
		if !s.Enabled {
			continue
		}
		outbound, err := buildOutbound(s)
		if err != nil {
			return nil, err
		}
		cfg.Outbounds = append(cfg.Outbounds, outbound)
		serverTags = append(serverTags, outbound.Tag)
	}
	// DIRECT and blackhole exist as named targets only: they are not candidates
	// of the balancer (G4) and the first outbound is a server (G6).
	cfg.Outbounds = append(cfg.Outbounds,
		Outbound{Tag: DirectTag, Protocol: "freedom", Settings: map[string]any{}},
		Outbound{Tag: BlackholeTag, Protocol: "blackhole", Settings: map[string]any{}},
	)

	selector := []string{ServerTagPfx}
	if in.ManualServerID != "" {
		selector = []string{ServerTag(in.ManualServerID)}
	}
	fallback := DirectTag
	if !in.DirectOnFailure {
		fallback = BlackholeTag
	}
	cfg.Balancers = append(cfg.Balancers, Balancer{
		Tag:         BalancerTag,
		Selector:    selector,
		Strategy:    &BalancerStrategy{Type: in.Strategy},
		FallbackTag: fallback,
	})

	cfg.Routing.Rules = append(cfg.Routing.Rules, buildRules(in.Ruleset)...)
	// Final catch-all (G2). With global_proxy false the unmatched traffic is
	// not intended for the tunnel, so the catch-all is DIRECT by the approved
	// profile behavior.
	if in.Ruleset.GlobalProxy {
		cfg.Routing.Rules = append(cfg.Routing.Rules, Rule{Network: "tcp,udp", BalancerTag: BalancerTag})
	} else {
		cfg.Routing.Rules = append(cfg.Routing.Rules, Rule{Network: "tcp,udp", OutboundTag: DirectTag})
	}

	if err := CheckInvariants(cfg, in); err != nil {
		return nil, err
	}
	return cfg, nil
}

// Marshal renders the configuration deterministically.
func (c *Config) Marshal() ([]byte, error) {
	body, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return nil, vmerrors.Wrap(vmerrors.CodeInternal, "xray.build", err)
	}
	return append(body, '\n'), nil
}

// Build implements the Manager contract. The accepted input is BuildInput (or
// *BuildInput).
func (*Compiler) Build(ctx context.Context, value any) (BuildResult, error) {
	if err := ctx.Err(); err != nil {
		return BuildResult{}, vmerrors.Wrap(vmerrors.CodeTimeout, "xray.build", err)
	}
	var in BuildInput
	switch v := value.(type) {
	case BuildInput:
		in = v
	case *BuildInput:
		if v == nil {
			return BuildResult{}, vmerrors.New(vmerrors.CodeInvalidArgument, "xray.build", "input is nil")
		}
		in = *v
	default:
		return BuildResult{}, vmerrors.New(vmerrors.CodeInvalidArgument, "xray.build",
			"unsupported build input")
	}
	cfg, err := NewCompiler().BuildConfig(in)
	if err != nil {
		return BuildResult{}, err
	}
	body, err := cfg.Marshal()
	if err != nil {
		return BuildResult{}, err
	}
	return BuildResult{ConfigJSON: body, Tag: BalancerTag}, nil
}

func validateInput(in BuildInput) error {
	enabled := 0
	for _, s := range in.Servers {
		if s.Enabled {
			enabled++
		}
	}
	if enabled == 0 {
		return vmerrors.New(vmerrors.CodeValidation, "xray.build", "no enabled server to compile")
	}
	switch in.Strategy {
	case "random", "roundRobin", "leastPing", "leastLoad":
	default:
		return vmerrors.New(vmerrors.CodeValidation, "xray.build",
			fmt.Sprintf("unsupported balancer strategy: %q", in.Strategy))
	}
	if err := checkAPIListen(in.APIListen); err != nil {
		return err
	}
	if in.ManualServerID != "" {
		found := false
		for _, s := range in.Servers {
			if s.Enabled && s.ID == in.ManualServerID {
				found = true
				break
			}
		}
		if !found {
			return vmerrors.New(vmerrors.CodeValidation, "xray.build",
				"manual server is not in the enabled server set")
		}
	}
	switch in.Ruleset.DomainStrategy {
	case "", profiles.StrategyAsIs, profiles.StrategyIPIfNonMac, profiles.StrategyIPOnDemand:
	default:
		return vmerrors.New(vmerrors.CodeValidation, "xray.build", "unsupported domain strategy")
	}
	return nil
}

// checkAPIListen enforces the approved local gRPC listener: an explicit IPv4
// loopback address and a valid port. Empty values, localhost, IPv6, wildcard,
// LAN/WAN addresses and unix sockets are rejected before Xray starts.
func checkAPIListen(listen string) error {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		return vmerrors.New(vmerrors.CodeValidation, "xray.build",
			"api.listen must be 127.0.0.1:<port>")
	}
	if host != "127.0.0.1" {
		return vmerrors.New(vmerrors.CodeValidation, "xray.build",
			"api.listen must bind 127.0.0.1 only")
	}
	p, err := net.LookupPort("tcp", port)
	if err != nil || p < 1 || p > 65535 {
		return vmerrors.New(vmerrors.CodeValidation, "xray.build", "api.listen port is invalid")
	}
	return nil
}

func buildOutbound(s ServerSpec) (Outbound, error) {
	tag := ServerTag(s.ID)
	if tag == ServerTagPfx {
		return Outbound{}, vmerrors.New(vmerrors.CodeValidation, "xray.build", "server id is empty")
	}
	out := Outbound{Tag: tag}
	stream := &StreamSettings{
		Network:  normalTransport(s.Transport),
		Security: normalSecurity(s.Security),
	}
	out.StreamSettings = stream
	alpn := splitList(s.ALPN)
	switch stream.Security {
	case "tls":
		stream.TLSSettings = &TLSSettings{
			ServerName:  s.SNI,
			Fingerprint: s.Fingerprint,
			ALPN:        alpn,
		}
	case "reality":
		stream.RealitySettings = &RealitySettings{
			ServerName:  s.SNI,
			Fingerprint: s.Fingerprint,
			PublicKey:   s.PublicKey,
			ShortID:     s.ShortID,
			SpiderX:     "/",
		}
	}
	switch stream.Network {
	case "ws":
		headers := map[string]string{}
		if s.HostHeader != "" {
			headers["Host"] = s.HostHeader
		}
		stream.WSSettings = &WSSettings{Path: firstNonEmpty(s.Path, "/"), Headers: headers}
	case "grpc":
		stream.GRPCSettings = &GRPCSettings{ServiceName: s.ServiceName}
	case "xhttp":
		stream.XHTTPSettings = &XHTTPSettings{Path: s.Path, Host: s.HostHeader}
	}

	switch strings.ToLower(s.Protocol) {
	case "vless":
		if s.UUID == "" {
			return Outbound{}, vmerrors.New(vmerrors.CodeValidation, "xray.build", "vless server has no user id")
		}
		user := map[string]any{"id": s.UUID, "encryption": "none"}
		if s.Flow != "" {
			user["flow"] = s.Flow
		}
		out.Protocol = "vless"
		out.Settings = map[string]any{"vnext": []any{map[string]any{
			"address": s.Host,
			"port":    s.Port,
			"users":   []any{user},
		}}}
	case "vmess":
		if s.UUID == "" {
			return Outbound{}, vmerrors.New(vmerrors.CodeValidation, "xray.build", "vmess server has no user id")
		}
		security := s.Encryption
		if security == "" {
			security = "auto"
		}
		out.Protocol = "vmess"
		out.Settings = map[string]any{"vnext": []any{map[string]any{
			"address": s.Host,
			"port":    s.Port,
			"users": []any{map[string]any{
				"id":       s.UUID,
				"alterId":  0,
				"security": security,
			}},
		}}}
	case "trojan":
		if s.Password == "" {
			return Outbound{}, vmerrors.New(vmerrors.CodeValidation, "xray.build", "trojan server has no password")
		}
		out.Protocol = "trojan"
		out.Settings = map[string]any{"servers": []any{map[string]any{
			"address":  s.Host,
			"port":     s.Port,
			"password": s.Password,
		}}}
	default:
		return Outbound{}, vmerrors.New(vmerrors.CodeUnsupported, "xray.build",
			"unsupported protocol for configuration generation")
	}
	return out, nil
}

func buildRules(set profiles.Ruleset) []Rule {
	rules := make([]Rule, 0, len(set.Rules)+1)
	for _, r := range set.Rules {
		target := Rule{}
		if r.Outbound == profiles.CategoryProxy {
			target.BalancerTag = BalancerTag
		} else {
			target.OutboundTag = DirectTag
		}
		switch r.Type {
		case profiles.RuleDomain, profiles.RuleSuffix:
			target.Domain = []string{"domain:" + strings.TrimPrefix(r.Value, ".")}
		case profiles.RuleGeoSite:
			target.Domain = []string{"geosite:" + r.Value}
		case profiles.RuleIP:
			target.IP = []string{r.Value}
		case profiles.RuleGeoIP:
			target.IP = []string{"geoip:" + r.Value}
		case profiles.RulePort:
			target.Port = fmt.Sprintf("%d", r.Port)
		default:
			continue
		}
		rules = append(rules, target)
	}
	return rules
}

func normalTransport(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "tcp":
		return "tcp"
	case "ws", "websocket":
		return "ws"
	case "grpc":
		return "grpc"
	case "xhttp":
		return "xhttp"
	default:
		return strings.ToLower(strings.TrimSpace(v))
	}
}

func normalSecurity(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "none":
		return "none"
	case "tls":
		return "tls"
	case "reality":
		return "reality"
	default:
		return strings.ToLower(strings.TrimSpace(v))
	}
}

func splitList(v string) []string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
