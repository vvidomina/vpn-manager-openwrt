package xray

import "encoding/json"

// Xray configuration document of the approved Phase 4 shape (document 18
// sections 3, 5 and 7). The types are ordered structs so identical inputs
// always marshal to identical JSON. Maps inside server settings are rendered by
// encoding/json, which sorts keys.
//
// The generated document contains exactly one production inbound: the
// Xray Manager-owned transparent TPROXY listener (dokodemo-door, TCP and UDP,
// wildcard IPv4 bind, fixed port). Ordinary access to that listener is
// prevented by firewall policy, never by the listener bind address.

// Config is one complete Xray configuration.
type Config struct {
	Log         *LogConfig         `json:"log,omitempty"`
	API         *APIConfig         `json:"api,omitempty"`
	Observatory *ObservatoryConfig `json:"observatory,omitempty"`
	GeoData     *GeoDataConfig     `json:"geodata,omitempty"`
	Inbounds    []Inbound          `json:"inbounds"`
	Outbounds   []Outbound         `json:"outbounds"`
	Routing     *Routing           `json:"routing,omitempty"`
}

// LogConfig follows the approved two Xray log files.
type LogConfig struct {
	Access   string `json:"access,omitempty"`
	Error    string `json:"error,omitempty"`
	LogLevel string `json:"loglevel,omitempty"`
}

// APIConfig is the local gRPC API. ObservatoryService and RoutingService are enabled.
type APIConfig struct {
	Tag      string   `json:"tag"`
	Listen   string   `json:"listen"`
	Services []string `json:"services"`
}

// ObservatoryConfig is the standard Xray observatory.
type ObservatoryConfig struct {
	SubjectSelector   []string `json:"subjectSelector"`
	ProbeURL          string   `json:"probeURL"`
	ProbeInterval     string   `json:"probeInterval"`
	EnableConcurrency bool     `json:"enableConcurrency"`
}

// GeoDataConfig is the pinned Xray Core native geodata updater block. VPN
// Manager only configures it; Xray performs scheduled updates and reloads.
type GeoDataConfig struct {
	Cron     string         `json:"cron,omitempty"`
	Outbound string         `json:"outbound,omitempty"`
	Assets   []GeoDataAsset `json:"assets,omitempty"`
}

// GeoDataAsset is one URL-backed local .dat file watched by the native updater.
type GeoDataAsset struct {
	URL  string `json:"url"`
	File string `json:"file"`
}

// Inbound is one Xray inbound.
type Inbound struct {
	Tag            string                 `json:"tag"`
	Listen         string                 `json:"listen"`
	Port           int                    `json:"port"`
	Protocol       string                 `json:"protocol"`
	Settings       map[string]any         `json:"settings,omitempty"`
	StreamSettings *InboundStreamSettings `json:"streamSettings,omitempty"`
	Sniffing       *SniffingConfig        `json:"sniffing,omitempty"`
}

// SniffingConfig is the native Xray inbound sniffing block (D-45).
// routeOnly keeps the original destination and uses the sniffed domain for
// routing decisions only.
type SniffingConfig struct {
	Enabled      bool     `json:"enabled"`
	DestOverride []string `json:"destOverride"`
	RouteOnly    bool     `json:"routeOnly"`
}

// InboundStreamSettings is the transport layer of an inbound.
type InboundStreamSettings struct {
	Sockopt *SockoptConfig `json:"sockopt,omitempty"`
}

// SockoptConfig is the inbound socket option block.
type SockoptConfig struct {
	TProxy string `json:"tproxy,omitempty"`
}

// Outbound is one Xray outbound. Settings depend on Protocol.
type Outbound struct {
	Tag            string          `json:"tag"`
	Protocol       string          `json:"protocol"`
	Settings       map[string]any  `json:"settings,omitempty"`
	StreamSettings *StreamSettings `json:"streamSettings,omitempty"`
}

// StreamSettings is the transport and security layer of a server outbound.
type StreamSettings struct {
	Network             string               `json:"network,omitempty"`
	Security            string               `json:"security,omitempty"`
	TLSSettings         *TLSSettings         `json:"tlsSettings,omitempty"`
	RealitySettings     *RealitySettings     `json:"realitySettings,omitempty"`
	WSSettings          *WSSettings          `json:"wsSettings,omitempty"`
	GRPCSettings        *GRPCSettings        `json:"grpcSettings,omitempty"`
	XHTTPSettings       *XHTTPSettings       `json:"xhttpSettings,omitempty"`
	HTTPUpgradeSettings *HTTPUpgradeSettings `json:"httpupgradeSettings,omitempty"`
	KCPSettings         *KCPSettings         `json:"kcpSettings,omitempty"`
	HysteriaSettings    *HysteriaSettings    `json:"hysteriaSettings,omitempty"`
}

// TLSSettings is the TLS layer.
type TLSSettings struct {
	ServerName           string   `json:"serverName,omitempty"`
	Fingerprint          string   `json:"fingerprint,omitempty"`
	ALPN                 []string `json:"alpn,omitempty"`
	ECHConfigList        string   `json:"echConfigList,omitempty"`
	PinnedPeerCertSHA256 string   `json:"pinnedPeerCertSha256,omitempty"`
}

// RealitySettings is the REALITY layer.
type RealitySettings struct {
	ServerName  string `json:"serverName,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	PublicKey   string `json:"publicKey,omitempty"`
	ShortID     string `json:"shortId,omitempty"`
	SpiderX     string `json:"spiderX,omitempty"`
}

// WSSettings is the WebSocket transport.
type WSSettings struct {
	Path    string            `json:"path,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

// GRPCSettings is the gRPC transport.
type GRPCSettings struct {
	ServiceName string `json:"serviceName,omitempty"`
	Authority   string `json:"authority,omitempty"`
	MultiMode   bool   `json:"multiMode,omitempty"`
}

// XHTTPSettings is the XHTTP transport.
type XHTTPSettings struct {
	Path  string          `json:"path,omitempty"`
	Host  string          `json:"host,omitempty"`
	Mode  string          `json:"mode,omitempty"`
	Extra json.RawMessage `json:"extra,omitempty"`
}

// HTTPUpgradeSettings is the HTTPUpgrade transport.
type HTTPUpgradeSettings struct {
	Path    string            `json:"path,omitempty"`
	Host    string            `json:"host,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

// KCPSettings is the mKCP transport.
type KCPSettings struct {
	MTU              int `json:"mtu,omitempty"`
	TTI              int `json:"tti,omitempty"`
	UplinkCapacity   int `json:"uplinkCapacity,omitempty"`
	DownlinkCapacity int `json:"downlinkCapacity,omitempty"`
	CwndMultiplier   int `json:"cwndMultiplier,omitempty"`
	MaxSendingWindow int `json:"maxSendingWindow,omitempty"`
}

// HysteriaSettings is the Hysteria transport. It is distinct from the
// Hysteria2 outbound protocol.
type HysteriaSettings struct {
	Version int    `json:"version"`
	Auth    string `json:"auth,omitempty"`
}

// Routing is the routing block.
type Routing struct {
	DomainStrategy string     `json:"domainStrategy,omitempty"`
	Balancers      []Balancer `json:"balancers,omitempty"`
	Rules          []Rule     `json:"rules"`
}

// Rule is one Xray routing rule.
type Rule struct {
	Type        string   `json:"type,omitempty"`
	Network     string   `json:"network,omitempty"`
	Domain      []string `json:"domain,omitempty"`
	IP          []string `json:"ip,omitempty"`
	Port        string   `json:"port,omitempty"`
	InboundTag  []string `json:"inboundTag,omitempty"`
	OutboundTag string   `json:"outboundTag,omitempty"`
	BalancerTag string   `json:"balancerTag,omitempty"`
}

// Balancer is one Xray balancer.
type Balancer struct {
	Tag         string            `json:"tag"`
	Selector    []string          `json:"selector"`
	Strategy    *BalancerStrategy `json:"strategy,omitempty"`
	FallbackTag string            `json:"fallbackTag,omitempty"`
}

// BalancerStrategy selects the standard Xray strategy.
type BalancerStrategy struct {
	Type string `json:"type"`
}
