package xray

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"path/filepath"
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
	RoutingService       = "RoutingService"
	DefaultGeoDataCron   = "@every 24h"
	DefaultGeoDataOut    = "direct"
)

// ServerSpec is one validated server of the current set, mapped from the
// server registry. Credentials never leave the generated file.
type ServerSpec struct {
	ID                   string
	Protocol             string
	Host                 string
	Port                 int
	Transport            string
	Security             string
	SNI                  string
	Fingerprint          string
	PublicKey            string
	ShortID              string
	SpiderX              string
	Flow                 string
	Path                 string
	HostHeader           string
	ServiceName          string
	GRPCAuthority        string
	GRPCMultiMode        bool
	XHTTPMode            string
	XHTTPExtra           string
	ALPN                 string
	KCPMTU               int
	KCPTTI               int
	KCPUplink            int
	KCPDownlink          int
	KCPCwnd              int
	KCPWindow            int
	UUID                 string
	Password             string
	Encryption           string
	HysteriaAuth         string
	ECHConfigList        string
	PinnedPeerCertSHA256 string
	Enabled              bool
}

// GeoDataInput maps shared GeoData dataset IDs to local .dat files and carries
// the native Xray updater assets. The engine builds it from the GeoData library.
type GeoDataInput struct {
	Files    map[string]string `json:"files,omitempty"`
	Assets   []GeoDataAsset    `json:"assets,omitempty"`
	Cron     string            `json:"cron,omitempty"`
	Outbound string            `json:"outbound,omitempty"`
}

// BuildInput is everything the compiler needs. It is assembled by the engine
// from settings.json, servers.json and the selected profile.
type BuildInput struct {
	Servers         []ServerSpec
	Strategy        string
	ManualServerID  string
	DirectOnFailure bool
	Ruleset         profiles.Ruleset
	GeoData         *GeoDataInput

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
			Services: []string{ObservatoryService, RoutingService},
		},
		Observatory: &ObservatoryConfig{
			SubjectSelector:   []string{ServerTagPfx},
			ProbeURL:          firstNonEmpty(in.ProbeURL, DefaultProbeURL),
			ProbeInterval:     firstNonEmpty(in.ProbeInterval, DefaultProbeInterval),
			EnableConcurrency: true,
		},
		Inbounds:  []Inbound{TProxyInbound()},
		Outbounds: []Outbound{},
		Routing: &Routing{
			DomainStrategy: in.Ruleset.DomainStrategy,
			Balancers:      []Balancer{},
			Rules:          []Rule{},
		},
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
	cfg.Routing.Balancers = append(cfg.Routing.Balancers, Balancer{
		Tag:         BalancerTag,
		Selector:    selector,
		Strategy:    &BalancerStrategy{Type: in.Strategy},
		FallbackTag: fallback,
	})

	files := defaultGeoDataFiles()
	if in.GeoData != nil {
		for id, file := range in.GeoData.Files {
			files[id] = file
		}
		cfg.GeoData = &GeoDataConfig{
			Cron:     firstNonEmpty(in.GeoData.Cron, DefaultGeoDataCron),
			Outbound: firstNonEmpty(in.GeoData.Outbound, DefaultGeoDataOut),
			Assets:   append([]GeoDataAsset(nil), in.GeoData.Assets...),
		}
	}
	authored, err := buildRules(in.Ruleset, files)
	if err != nil {
		return nil, err
	}
	cfg.Routing.Rules = append(cfg.Routing.Rules, authored...)
	// Explicit catch-all from the normalized profile. PROXY default never turns
	// into DIRECT on failure; the balancer fallbackTag handles server failure.
	switch in.Ruleset.DefaultAction {
	case profiles.ActionProxy:
		cfg.Routing.Rules = append(cfg.Routing.Rules, Rule{Network: "tcp,udp", BalancerTag: BalancerTag})
	case profiles.ActionDirect:
		cfg.Routing.Rules = append(cfg.Routing.Rules, Rule{Network: "tcp,udp", OutboundTag: DirectTag})
	default:
		return nil, vmerrors.New(vmerrors.CodeValidation, "xray.build", "unsupported default action")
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
	case profiles.StrategyAsIs, profiles.StrategyIPIfNonMac, profiles.StrategyIPOnDemand:
	default:
		return vmerrors.New(vmerrors.CodeValidation, "xray.build", "unsupported domain strategy")
	}
	switch in.Ruleset.DefaultAction {
	case profiles.ActionDirect, profiles.ActionProxy:
	default:
		return vmerrors.New(vmerrors.CodeValidation, "xray.build", "unsupported default action")
	}
	if err := validateGeoDataInput(in.GeoData); err != nil {
		return err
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
	if err := validateSpec(s); err != nil {
		return Outbound{}, err
	}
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
			ServerName:           s.SNI,
			Fingerprint:          s.Fingerprint,
			ALPN:                 alpn,
			ECHConfigList:        s.ECHConfigList,
			PinnedPeerCertSHA256: s.PinnedPeerCertSHA256,
		}
	case "reality":
		stream.RealitySettings = &RealitySettings{
			ServerName:  s.SNI,
			Fingerprint: s.Fingerprint,
			PublicKey:   s.PublicKey,
			ShortID:     s.ShortID,
			SpiderX:     firstNonEmpty(s.SpiderX, "/"),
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
		stream.GRPCSettings = &GRPCSettings{
			ServiceName: s.ServiceName,
			Authority:   s.GRPCAuthority,
			MultiMode:   s.GRPCMultiMode,
		}
	case "xhttp":
		settings := &XHTTPSettings{Path: firstNonEmpty(s.Path, "/"), Host: s.HostHeader, Mode: s.XHTTPMode}
		if strings.TrimSpace(s.XHTTPExtra) != "" {
			settings.Extra = json.RawMessage(s.XHTTPExtra)
		}
		stream.XHTTPSettings = settings
	case "httpupgrade":
		stream.HTTPUpgradeSettings = &HTTPUpgradeSettings{Path: firstNonEmpty(s.Path, "/"), Host: s.HostHeader}
	case "kcp":
		stream.KCPSettings = &KCPSettings{
			MTU:              s.KCPMTU,
			TTI:              s.KCPTTI,
			UplinkCapacity:   s.KCPUplink,
			DownlinkCapacity: s.KCPDownlink,
			CwndMultiplier:   s.KCPCwnd,
			MaxSendingWindow: s.KCPWindow,
		}
	case "hysteria":
		stream.HysteriaSettings = &HysteriaSettings{Version: 2, Auth: s.HysteriaAuth}
	}

	switch strings.ToLower(s.Protocol) {
	case "vless":
		user := map[string]any{"id": s.UUID, "encryption": firstNonEmpty(s.Encryption, "none")}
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
		out.Protocol = "trojan"
		out.Settings = map[string]any{"servers": []any{map[string]any{
			"address":  s.Host,
			"port":     s.Port,
			"password": s.Password,
		}}}
	case "hysteria":
		out.Protocol = "hysteria"
		out.Settings = map[string]any{
			"version": 2,
			"address": s.Host,
			"port":    s.Port,
		}
	default:
		return Outbound{}, vmerrors.New(vmerrors.CodeUnsupported, "xray.build",
			"unsupported protocol for configuration generation")
	}
	return out, nil
}

func validateSpec(s ServerSpec) error {
	switch strings.ToLower(s.Protocol) {
	case "vless", "vmess", "trojan", "hysteria":
	default:
		return vmerrors.New(vmerrors.CodeUnsupported, "xray.build", "unsupported protocol for configuration generation")
	}
	if strings.TrimSpace(s.Host) == "" {
		return vmerrors.New(vmerrors.CodeValidation, "xray.build", "server has no address")
	}
	if s.Port < 1 || s.Port > 65535 {
		return vmerrors.New(vmerrors.CodeValidation, "xray.build", "server port is invalid")
	}
	transport := normalTransport(s.Transport)
	security := normalSecurity(s.Security)
	switch transport {
	case "tcp", "ws", "grpc", "xhttp", "httpupgrade", "kcp", "hysteria":
	default:
		return vmerrors.New(vmerrors.CodeUnsupported, "xray.build", "unsupported transport")
	}
	switch security {
	case "none", "tls", "reality":
	default:
		return vmerrors.New(vmerrors.CodeUnsupported, "xray.build", "unsupported security")
	}
	if security == "reality" {
		if strings.TrimSpace(s.ALPN) != "" {
			return vmerrors.New(vmerrors.CodeValidation, "xray.build", "alpn is not supported with reality")
		}
		if strings.ToLower(s.Protocol) != "vless" {
			return vmerrors.New(vmerrors.CodeValidation, "xray.build", "reality is supported only for vless")
		}
		if transport != "tcp" && transport != "xhttp" {
			return vmerrors.New(vmerrors.CodeValidation, "xray.build", "reality supports only tcp or xhttp")
		}
		if strings.TrimSpace(s.PublicKey) == "" {
			return vmerrors.New(vmerrors.CodeValidation, "xray.build", "reality requires a public key")
		}
	}
	if transport == "hysteria" {
		if strings.ToLower(s.Protocol) != "hysteria" || security != "tls" {
			return vmerrors.New(vmerrors.CodeValidation, "xray.build", "the hysteria transport requires hysteria2 with TLS")
		}
		if strings.TrimSpace(s.HysteriaAuth) == "" {
			return vmerrors.New(vmerrors.CodeValidation, "xray.build", "hysteria2 has no authentication")
		}
	}
	if strings.ToLower(s.Protocol) == "hysteria" && transport != "hysteria" {
		return vmerrors.New(vmerrors.CodeValidation, "xray.build", "hysteria2 requires the hysteria transport")
	}
	if transport == "grpc" && strings.TrimSpace(s.ServiceName) == "" {
		return vmerrors.New(vmerrors.CodeValidation, "xray.build", "grpc requires serviceName")
	}
	if security == "none" && (strings.TrimSpace(s.ALPN) != "" || strings.TrimSpace(s.Fingerprint) != "" ||
		strings.TrimSpace(s.ECHConfigList) != "" || strings.TrimSpace(s.PinnedPeerCertSHA256) != "") {
		return vmerrors.New(vmerrors.CodeValidation, "xray.build", "TLS extensions require security=tls or reality")
	}
	if !validECHConfigList(s.ECHConfigList) {
		return vmerrors.New(vmerrors.CodeValidation, "xray.build", "echConfigList is invalid")
	}
	if s.PinnedPeerCertSHA256 != "" && !validPin(s.PinnedPeerCertSHA256) {
		return vmerrors.New(vmerrors.CodeValidation, "xray.build", "pinnedPeerCertSha256 is invalid")
	}
	switch strings.ToLower(s.Protocol) {
	case "vless":
		if strings.TrimSpace(s.UUID) == "" {
			return vmerrors.New(vmerrors.CodeValidation, "xray.build", "vless server has no user id")
		}
		if !validVLESSEncryption(firstNonEmpty(s.Encryption, "none")) {
			return vmerrors.New(vmerrors.CodeValidation, "xray.build", "vless encryption is unsupported")
		}
		switch s.Flow {
		case "":
		case "xtls-rprx-vision", "xtls-rprx-vision-udp443":
			if transport != "tcp" || (security != "tls" && security != "reality") {
				return vmerrors.New(vmerrors.CodeValidation, "xray.build", "vless flow requires tcp with tls or reality")
			}
		default:
			return vmerrors.New(vmerrors.CodeValidation, "xray.build", "vless flow is unsupported")
		}
	case "vmess":
		if strings.TrimSpace(s.UUID) == "" {
			return vmerrors.New(vmerrors.CodeValidation, "xray.build", "vmess server has no user id")
		}
		switch strings.ToLower(s.Encryption) {
		case "", "auto", "aes-128-gcm", "chacha20-poly1305":
		default:
			return vmerrors.New(vmerrors.CodeValidation, "xray.build", "vmess security is unsupported")
		}
	case "trojan":
		if s.Password == "" {
			return vmerrors.New(vmerrors.CodeValidation, "xray.build", "trojan server has no password")
		}
	}
	return nil
}

func validECHConfigList(raw string) bool {
	if strings.TrimSpace(raw) == "" {
		return true
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	for len(decoded) > 0 {
		if len(decoded) < 4 || binary.BigEndian.Uint16(decoded[:2]) != 0xfe0d {
			return false
		}
		size := int(binary.BigEndian.Uint16(decoded[2:4]))
		if size == 0 || len(decoded) < 4+size {
			return false
		}
		decoded = decoded[4+size:]
	}
	return true
}

func validPin(raw string) bool {
	clean := strings.ReplaceAll(strings.TrimSpace(raw), ":", "")
	if len(clean) != 64 {
		return false
	}
	decoded, err := hex.DecodeString(clean)
	return err == nil && len(decoded) == 32
}

func validVLESSEncryption(value string) bool {
	if value == "none" {
		return true
	}
	parts := strings.Split(value, ".")
	if len(parts) < 4 || parts[0] != "mlkem768x25519plus" {
		return false
	}
	if parts[1] != "native" && parts[1] != "xorpub" && parts[1] != "random" {
		return false
	}
	if parts[2] != "1rtt" && parts[2] != "0rtt" {
		return false
	}
	keys := 0
	for _, token := range parts[3:] {
		if len(token) < 20 {
			continue
		}
		decoded, err := base64.RawURLEncoding.DecodeString(token)
		if err != nil || (len(decoded) != 32 && len(decoded) != 1184) {
			return false
		}
		keys++
	}
	return keys > 0
}

func buildRules(set profiles.Ruleset, files map[string]string) ([]Rule, error) {
	rules := make([]Rule, 0, len(set.Rules)+1)
	for _, r := range set.Rules {
		target := Rule{}
		switch r.Action {
		case profiles.ActionDirect:
			target.OutboundTag = DirectTag
		case profiles.ActionProxy:
			target.BalancerTag = BalancerTag
		case profiles.ActionBlock:
			target.OutboundTag = BlackholeTag
		default:
			return nil, vmerrors.New(vmerrors.CodeValidation, "xray.build", "unsupported rule action")
		}
		for _, v := range r.ExactDomains {
			target.Domain = append(target.Domain, "full:"+v)
		}
		for _, v := range r.DomainSuffixes {
			target.Domain = append(target.Domain, "domain:"+strings.TrimPrefix(v, "."))
		}
		if r.GeoSite != nil {
			file := files[r.GeoSite.DatasetID]
			if file == "" {
				return nil, vmerrors.New(vmerrors.CodeValidation, "xray.build",
					fmt.Sprintf("geosite dataset %q has no local file mapping", r.GeoSite.DatasetID))
			}
			if file == profiles.DefaultGeoSiteDatasetID || file == "geosite.dat" {
				target.Domain = append(target.Domain, "geosite:"+r.GeoSite.Category)
			} else {
				target.Domain = append(target.Domain, "ext:"+file+":"+r.GeoSite.Category)
			}
		}
		for _, v := range r.IPs {
			target.IP = append(target.IP, v)
		}
		if r.GeoIP != nil {
			file := files[r.GeoIP.DatasetID]
			if file == "" {
				return nil, vmerrors.New(vmerrors.CodeValidation, "xray.build",
					fmt.Sprintf("geoip dataset %q has no local file mapping", r.GeoIP.DatasetID))
			}
			if file == "geoip.dat" {
				target.IP = append(target.IP, "geoip:"+r.GeoIP.Category)
			} else {
				target.IP = append(target.IP, "ext:"+file+":"+r.GeoIP.Category)
			}
		}
		for _, pr := range r.Ports {
			part := fmt.Sprintf("%d", pr.From)
			if pr.To != pr.From {
				part = fmt.Sprintf("%d-%d", pr.From, pr.To)
			}
			if target.Port == "" {
				target.Port = part
			} else {
				target.Port += "," + part
			}
		}
		if len(target.Domain) == 0 && len(target.IP) == 0 && target.Port == "" {
			return nil, vmerrors.New(vmerrors.CodeValidation, "xray.build",
				fmt.Sprintf("rule %s has no Xray matcher condition", r.ID))
		}
		rules = append(rules, target)
	}
	return rules, nil
}

func defaultGeoDataFiles() map[string]string {
	return map[string]string{
		profiles.DefaultGeoIPDatasetID:   "geoip.dat",
		profiles.DefaultGeoSiteDatasetID: "geosite.dat",
	}
}

func validGeoFileName(file string) bool {
	if file == "" || len(file) > 100 || !strings.HasSuffix(file, ".dat") || strings.Contains(file, "..") {
		return false
	}
	if filepath.Base(file) != file || strings.ContainsAny(file, `/\ `) {
		return false
	}
	for _, r := range file {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.' {
			continue
		}
		return false
	}
	return true
}

func hasControl(v string) bool {
	for _, r := range v {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

func validateGeoDataInput(g *GeoDataInput) error {
	if g == nil {
		return nil
	}
	for id, file := range g.Files {
		if strings.TrimSpace(id) == "" || !validGeoFileName(file) {
			return vmerrors.New(vmerrors.CodeValidation, "xray.build", "invalid geodata dataset file mapping")
		}
	}
	if len(g.Assets) > 100 {
		return vmerrors.New(vmerrors.CodeValidation, "xray.build", "Xray native geodata updater supports at most 100 assets")
	}
	cron := firstNonEmpty(g.Cron, DefaultGeoDataCron)
	if len(cron) > 128 || hasControl(cron) {
		return vmerrors.New(vmerrors.CodeValidation, "xray.build", "invalid geodata cron")
	}
	outbound := firstNonEmpty(g.Outbound, DefaultGeoDataOut)
	if len(outbound) > 64 || strings.ContainsRune(outbound, ' ') || hasControl(outbound) {
		return vmerrors.New(vmerrors.CodeValidation, "xray.build", "invalid geodata outbound")
	}
	seenFile := map[string]bool{}
	for _, a := range g.Assets {
		if !validGeoFileName(a.File) {
			return vmerrors.New(vmerrors.CodeValidation, "xray.build", "invalid geodata asset file name")
		}
		if seenFile[a.File] {
			return vmerrors.New(vmerrors.CodeValidation, "xray.build", "duplicate geodata asset file")
		}
		seenFile[a.File] = true
		u, err := url.Parse(a.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
			return vmerrors.New(vmerrors.CodeValidation, "xray.build", "geodata asset URLs must be HTTPS URLs")
		}
	}
	return nil
}
func normalTransport(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "tcp":
		return "tcp"
	case "ws", "websocket":
		return "ws"
	case "grpc":
		return "grpc"
	case "xhttp", "splithttp":
		return "xhttp"
	case "httpupgrade":
		return "httpupgrade"
	case "kcp", "mkcp":
		return "kcp"
	case "hysteria":
		return "hysteria"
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
