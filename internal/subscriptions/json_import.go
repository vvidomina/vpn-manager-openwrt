package subscriptions

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// JSON import is deliberately narrow. It accepts only the documented Xray
// outbound shapes and converts them to the typed Server model. It never stores
// or executes the source document.

const maxJSONDepth = 32

type jsonOutbound struct {
	Tag            string          `json:"tag,omitempty"`
	Protocol       string          `json:"protocol"`
	Settings       json.RawMessage `json:"settings,omitempty"`
	StreamSettings json.RawMessage `json:"streamSettings,omitempty"`
	Mux            json.RawMessage `json:"mux,omitempty"`
	ProxySettings  json.RawMessage `json:"proxySettings,omitempty"`
	SendThrough    string          `json:"sendThrough,omitempty"`
	TargetStrategy json.RawMessage `json:"targetStrategy,omitempty"`
}

type jsonStream struct {
	Network             string                 `json:"network,omitempty"`
	Security            string                 `json:"security,omitempty"`
	TLSSettings         *jsonTLS               `json:"tlsSettings,omitempty"`
	RealitySettings     *jsonReality           `json:"realitySettings,omitempty"`
	WSSettings          *jsonWS                `json:"wsSettings,omitempty"`
	GRPCSettings        *jsonGRPC              `json:"grpcSettings,omitempty"`
	XHTTPSettings       *jsonXHTTP             `json:"xhttpSettings,omitempty"`
	SplitHTTPSettings   *jsonXHTTP             `json:"splithttpSettings,omitempty"`
	HTTPUpgradeSettings *jsonHTTPUpgrade       `json:"httpupgradeSettings,omitempty"`
	KCPSettings         *jsonKCP               `json:"kcpSettings,omitempty"`
	HysteriaSettings    *jsonHysteriaTransport `json:"hysteriaSettings,omitempty"`
	Sockopt             json.RawMessage        `json:"sockopt,omitempty"`
	TCPSettings         json.RawMessage        `json:"tcpSettings,omitempty"`
}

type jsonTLS struct {
	ServerName           string          `json:"serverName,omitempty"`
	Fingerprint          string          `json:"fingerprint,omitempty"`
	ALPN                 json.RawMessage `json:"alpn,omitempty"`
	AllowInsecure        bool            `json:"allowInsecure,omitempty"`
	ECHConfigList        string          `json:"echConfigList,omitempty"`
	PinnedPeerCertSHA256 string          `json:"pinnedPeerCertSha256,omitempty"`
}

type jsonReality struct {
	ServerName  string `json:"serverName,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	PublicKey   string `json:"publicKey,omitempty"`
	ShortID     string `json:"shortId,omitempty"`
	SpiderX     string `json:"spiderX,omitempty"`
}

type jsonWS struct {
	Path    string            `json:"path,omitempty"`
	Headers map[string]string `json:"headers,omitempty"`
}

type jsonGRPC struct {
	Authority   string `json:"authority,omitempty"`
	ServiceName string `json:"serviceName,omitempty"`
	MultiMode   bool   `json:"multiMode,omitempty"`
}

type jsonXHTTP struct {
	Host  string          `json:"host,omitempty"`
	Path  string          `json:"path,omitempty"`
	Mode  string          `json:"mode,omitempty"`
	Extra json.RawMessage `json:"extra,omitempty"`
}

type jsonHTTPUpgrade struct {
	Host                string            `json:"host,omitempty"`
	Path                string            `json:"path,omitempty"`
	Header              map[string]string `json:"header,omitempty"`
	AcceptProxyProtocol bool              `json:"acceptProxyProtocol,omitempty"`
}

type jsonKCP struct {
	MTU              int `json:"mtu,omitempty"`
	TTI              int `json:"tti,omitempty"`
	UplinkCapacity   int `json:"uplinkCapacity,omitempty"`
	DownlinkCapacity int `json:"downlinkCapacity,omitempty"`
	CwndMultiplier   int `json:"cwndMultiplier,omitempty"`
	MaxSendingWindow int `json:"maxSendingWindow,omitempty"`
}

type jsonHysteriaTransport struct {
	Version        int    `json:"version"`
	Auth           string `json:"auth,omitempty"`
	UDPIdleTimeout int    `json:"udpIdleTimeout,omitempty"`
}

type jsonVLESSVNext struct {
	Address string          `json:"address"`
	Port    int             `json:"port"`
	Users   []jsonVLESSUser `json:"users"`
}

type jsonVLESSUser struct {
	ID         string `json:"id"`
	Encryption string `json:"encryption,omitempty"`
	Flow       string `json:"flow,omitempty"`
}

type jsonVMessVNext struct {
	Address string          `json:"address"`
	Port    int             `json:"port"`
	Users   []jsonVMessUser `json:"users"`
}

type jsonVMessUser struct {
	ID       string `json:"id"`
	AlterID  int    `json:"alterId,omitempty"`
	Security string `json:"security,omitempty"`
}

type jsonTrojanServer struct {
	Address  string `json:"address"`
	Port     int    `json:"port"`
	Password string `json:"password"`
}

func isXrayJSONFormat(format string) bool {
	return strings.HasPrefix(format, "xray-json")
}

func parseJSONImport(data []byte, now time.Time) ([]Server, []RejectedEntry, ImportMeta, error) {
	if len(data) > maxFeedBytes {
		return nil, nil, ImportMeta{}, rejectJSON("input is too large")
	}
	if !utf8.Valid(data) {
		return nil, nil, ImportMeta{}, rejectJSON("input is not valid UTF-8")
	}
	if err := checkJSONStructure(data); err != nil {
		return nil, nil, ImportMeta{}, err
	}

	raw := bytes.TrimSpace(data)
	meta := ImportMeta{Warnings: []string{}}
	var outbounds []json.RawMessage
	switch raw[0] {
	case '[':
		if err := strictJSON(raw, &outbounds); err != nil {
			return nil, nil, meta, rejectJSON("invalid outbound array")
		}
		meta.Format = "json-array"
		for _, item := range outbounds {
			var shape map[string]json.RawMessage
			if json.Unmarshal(item, &shape) == nil {
				if _, ok := shape["protocol"]; ok {
					meta.Format = "xray-json-array"
					break
				}
			}
		}
	case '{':
		var obj map[string]json.RawMessage
		if err := strictJSON(raw, &obj); err != nil {
			return nil, nil, meta, rejectJSON("invalid JSON object")
		}
		if list, ok := obj["outbounds"]; ok {
			if err := strictJSON(list, &outbounds); err != nil {
				return nil, nil, meta, rejectJSON("outbounds must be an array")
			}
			meta.Format = "xray-json-config"
			for key := range obj {
				if key != "outbounds" {
					meta.IgnoredSections = append(meta.IgnoredSections, key)
				}
			}
			sort.Strings(meta.IgnoredSections)
			for _, section := range meta.IgnoredSections {
				meta.Warnings = append(meta.Warnings, "ignored system section: "+section)
			}
		} else if _, ok := obj["protocol"]; ok {
			outbounds = []json.RawMessage{raw}
			meta.Format = "xray-json-outbound"
		} else {
			return nil, nil, meta, rejectJSON("JSON object has no outbounds or protocol")
		}
	default:
		return nil, nil, meta, rejectJSON("unsupported JSON document")
	}
	meta.Candidates = len(outbounds)
	if len(outbounds) > MaxServers {
		return nil, nil, meta, rejectJSON("too many outbounds")
	}

	accepted := make([]Server, 0, len(outbounds))
	rejected := make([]RejectedEntry, 0)
	for i, item := range outbounds {
		servers, entry, warnings, err := parseJSONOutbound(item, i+1, now)
		if err != nil {
			rejected = append(rejected, *entry)
			continue
		}
		meta.Warnings = append(meta.Warnings, warnings...)
		for _, srv := range servers {
			if len(accepted) >= MaxServers {
				rejected = append(rejected, RejectedEntry{Index: i + 1, Reason: "server limit reached"})
				break
			}
			srv.FirstSeen = now
			srv.LastSeen = now
			srv.Enabled = true
			srv.Order = len(accepted) + 1
			accepted = append(accepted, srv)
		}
	}
	meta.Expanded = len(accepted) + len(rejected)
	return accepted, rejected, meta, nil
}

func parseJSONOutbound(raw json.RawMessage, index int, now time.Time) ([]Server, *RejectedEntry, []string, error) {
	var head struct {
		Protocol string `json:"protocol"`
		Tag      string `json:"tag"`
	}
	if err := json.Unmarshal(raw, &head); err != nil {
		return nil, &RejectedEntry{Index: index, Reason: "outbound is not an object"}, nil, fmt.Errorf("outbound")
	}
	switch strings.ToLower(strings.TrimSpace(head.Protocol)) {
	case "freedom", "blackhole", "dns", "loopback":
		return nil, nil, []string{fmt.Sprintf("ignored system outbound %d: %s", index, head.Protocol)}, nil
	case ProtocolVLESS, ProtocolVMess, ProtocolTrojan, ProtocolHysteria:
	default:
		return nil, &RejectedEntry{Index: index, Reason: "unsupported outbound protocol"}, nil, fmt.Errorf("outbound")
	}

	var out jsonOutbound
	if err := strictJSON(raw, &out); err != nil {
		return nil, &RejectedEntry{Index: index, Reason: "outbound has an unknown field or invalid type"}, nil, err
	}
	if nonEmpty(out.Mux) {
		return nil, &RejectedEntry{Index: index, Reason: "mux is not supported"}, nil, fmt.Errorf("mux")
	}
	if nonEmpty(out.ProxySettings) {
		return nil, &RejectedEntry{Index: index, Reason: "outbound chaining (proxySettings) is not supported"}, nil, fmt.Errorf("proxy")
	}
	if strings.TrimSpace(out.SendThrough) != "" {
		return nil, &RejectedEntry{Index: index, Reason: "sendThrough is not supported"}, nil, fmt.Errorf("sendthrough")
	}
	if nonEmpty(out.TargetStrategy) {
		return nil, &RejectedEntry{Index: index, Reason: "targetStrategy is not supported"}, nil, fmt.Errorf("target")
	}

	stream, err := parseJSONStream(out.StreamSettings)
	if err != nil {
		return nil, &RejectedEntry{Index: index, Reason: reasonOf(err)}, nil, err
	}
	if stream.SocketRaw {
		return nil, &RejectedEntry{Index: index, Reason: "transport sockopt or tcpSettings is not supported"}, nil, fmt.Errorf("sockopt")
	}
	if stream.Network == "hysteria" && strings.ToLower(out.Protocol) != ProtocolHysteria {
		return nil, &RejectedEntry{Index: index, Reason: "the hysteria transport is only supported for hysteria2"}, nil, fmt.Errorf("hysteria")
	}
	if strings.ToLower(out.Protocol) == ProtocolHysteria && stream.Network != "hysteria" {
		return nil, &RejectedEntry{Index: index, Reason: "hysteria2 requires the hysteria transport"}, nil, fmt.Errorf("hysteria transport")
	}

	var servers []Server
	switch strings.ToLower(out.Protocol) {
	case ProtocolVLESS:
		var settings struct {
			VNext []jsonVLESSVNext `json:"vnext"`
		}
		if err := strictJSON(out.Settings, &settings); err != nil || len(settings.VNext) == 0 {
			return nil, &RejectedEntry{Index: index, Reason: "vless settings.vnext is invalid or empty"}, nil, fmt.Errorf("vless")
		}
		for _, endpoint := range settings.VNext {
			if len(endpoint.Users) == 0 {
				return nil, &RejectedEntry{Index: index, Reason: "vless endpoint has no users"}, nil, fmt.Errorf("vless")
			}
			if len(servers)+len(endpoint.Users) > MaxServers {
				return nil, &RejectedEntry{Index: index, Reason: "server limit exceeded"}, nil, fmt.Errorf("limit")
			}
			for ui, user := range endpoint.Users {
				srv, err := buildJSONServer(stream, out.Protocol, out.Tag, endpoint.Address, endpoint.Port, ui, len(endpoint.Users))
				if err != nil {
					return nil, &RejectedEntry{Index: index, Reason: reasonOf(err)}, nil, err
				}
				srv.UUID = strings.ToLower(strings.TrimSpace(user.ID))
				srv.Encryption = firstNonEmptyString(strings.TrimSpace(user.Encryption), "none")
				srv.Flow = strings.TrimSpace(user.Flow)
				if err := validateServer(srv); err != nil {
					return nil, &RejectedEntry{Index: index, Reason: reasonOf(err)}, nil, err
				}
				servers = append(servers, srv)
			}
		}
	case ProtocolVMess:
		var settings struct {
			VNext []jsonVMessVNext `json:"vnext"`
		}
		if err := strictJSON(out.Settings, &settings); err != nil || len(settings.VNext) == 0 {
			return nil, &RejectedEntry{Index: index, Reason: "vmess settings.vnext is invalid or empty"}, nil, fmt.Errorf("vmess")
		}
		for _, endpoint := range settings.VNext {
			if len(endpoint.Users) == 0 {
				return nil, &RejectedEntry{Index: index, Reason: "vmess endpoint has no users"}, nil, fmt.Errorf("vmess")
			}
			if len(servers)+len(endpoint.Users) > MaxServers {
				return nil, &RejectedEntry{Index: index, Reason: "server limit exceeded"}, nil, fmt.Errorf("limit")
			}
			for ui, user := range endpoint.Users {
				if user.AlterID != 0 {
					return nil, &RejectedEntry{Index: index, Reason: "vmess alterId must be 0"}, nil, fmt.Errorf("alterid")
				}
				switch strings.ToLower(strings.TrimSpace(user.Security)) {
				case "", "auto", "aes-128-gcm", "chacha20-poly1305":
				case "none":
					return nil, &RejectedEntry{Index: index, Reason: "vmess security=none is not a working cipher"}, nil, fmt.Errorf("none")
				default:
					return nil, &RejectedEntry{Index: index, Reason: "vmess security is unsupported"}, nil, fmt.Errorf("security")
				}
				srv, err := buildJSONServer(stream, out.Protocol, out.Tag, endpoint.Address, endpoint.Port, ui, len(endpoint.Users))
				if err != nil {
					return nil, &RejectedEntry{Index: index, Reason: reasonOf(err)}, nil, err
				}
				srv.UUID = strings.ToLower(strings.TrimSpace(user.ID))
				srv.Encryption = strings.TrimSpace(user.Security)
				if err := validateServer(srv); err != nil {
					return nil, &RejectedEntry{Index: index, Reason: reasonOf(err)}, nil, err
				}
				servers = append(servers, srv)
			}
		}
	case ProtocolTrojan:
		var settings struct {
			Servers []jsonTrojanServer `json:"servers"`
		}
		if err := strictJSON(out.Settings, &settings); err != nil || len(settings.Servers) == 0 {
			return nil, &RejectedEntry{Index: index, Reason: "trojan settings.servers is invalid or empty"}, nil, fmt.Errorf("trojan")
		}
		if len(settings.Servers) > MaxServers {
			return nil, &RejectedEntry{Index: index, Reason: "server limit exceeded"}, nil, fmt.Errorf("limit")
		}
		for si, endpoint := range settings.Servers {
			srv, err := buildJSONServer(stream, out.Protocol, out.Tag, endpoint.Address, endpoint.Port, si, len(settings.Servers))
			if err != nil {
				return nil, &RejectedEntry{Index: index, Reason: reasonOf(err)}, nil, err
			}
			srv.Password = endpoint.Password
			if err := validateServer(srv); err != nil {
				return nil, &RejectedEntry{Index: index, Reason: reasonOf(err)}, nil, err
			}
			servers = append(servers, srv)
		}
	case ProtocolHysteria:
		var settings struct {
			Version int    `json:"version"`
			Address string `json:"address"`
			Port    int    `json:"port"`
		}
		if err := strictJSON(out.Settings, &settings); err != nil {
			return nil, &RejectedEntry{Index: index, Reason: "hysteria settings is invalid"}, nil, fmt.Errorf("hysteria")
		}
		if settings.Version != 2 {
			return nil, &RejectedEntry{Index: index, Reason: "hysteria settings.version must be 2"}, nil, fmt.Errorf("version")
		}
		if stream.Hysteria == nil || stream.Hysteria.Version != 2 || strings.TrimSpace(stream.Hysteria.Auth) == "" {
			return nil, &RejectedEntry{Index: index, Reason: "hysteria streamSettings.hysteriaSettings is missing version 2 or auth"}, nil, fmt.Errorf("hysteria auth")
		}
		if stream.Hysteria.UDPIdleTimeout != 0 {
			return nil, &RejectedEntry{Index: index, Reason: "hysteria udpIdleTimeout is not supported"}, nil, fmt.Errorf("udpIdleTimeout")
		}
		srv, err := buildJSONServer(stream, out.Protocol, out.Tag, settings.Address, settings.Port, 0, 1)
		if err != nil {
			return nil, &RejectedEntry{Index: index, Reason: reasonOf(err)}, nil, err
		}
		srv.HysteriaAuth = stream.Hysteria.Auth
		srv.Alpn = firstNonEmptyString(srv.Alpn, "h3")
		if err := validateServer(srv); err != nil {
			return nil, &RejectedEntry{Index: index, Reason: reasonOf(err)}, nil, err
		}
		servers = append(servers, srv)
	}
	if len(servers) == 0 {
		return nil, &RejectedEntry{Index: index, Reason: "outbound has no usable server"}, nil, fmt.Errorf("empty")
	}
	return servers, nil, nil, nil
}

type parsedJSONStream struct {
	Network       string
	Security      string
	SNI           string
	Fingerprint   string
	PublicKey     string
	ShortID       string
	SpiderX       string
	Path          string
	HostHeader    string
	ServiceName   string
	GRPCAuthority string
	GRPCMultiMode bool
	XHTTPMode     string
	XHTTPExtra    string
	ALPN          string
	ECH           string
	Pin           string
	KCP           kcpValues
	Hysteria      *jsonHysteriaTransport
	SocketRaw     bool
}

func parseJSONStream(raw json.RawMessage) (parsedJSONStream, error) {
	var out parsedJSONStream
	if len(bytes.TrimSpace(raw)) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		out.Network = "tcp"
		out.Security = "none"
		return out, nil
	}
	var stream jsonStream
	if err := strictJSON(raw, &stream); err != nil {
		return out, reject("streamSettings has an unknown field or invalid type")
	}
	if nonEmpty(stream.Sockopt) || nonEmpty(stream.TCPSettings) {
		out.SocketRaw = true
		return out, nil
	}
	network, err := transportOf(stream.Network, "")
	if err != nil {
		return out, err
	}
	out.Network = network
	switch strings.ToLower(strings.TrimSpace(stream.Security)) {
	case "", "none":
		out.Security = "none"
	case "tls":
		out.Security = "tls"
	case "reality":
		out.Security = "reality"
	default:
		return out, reject("unsupported security")
	}
	if stream.TLSSettings != nil && out.Security != "tls" {
		return out, reject("tlsSettings requires security=tls")
	}
	if stream.RealitySettings != nil && out.Security != "reality" {
		return out, reject("realitySettings requires security=reality")
	}
	if stream.WSSettings != nil && out.Network != "ws" {
		return out, reject("wsSettings requires network=ws")
	}
	if stream.GRPCSettings != nil && out.Network != "grpc" {
		return out, reject("grpcSettings requires network=grpc")
	}
	if stream.XHTTPSettings != nil && stream.SplitHTTPSettings != nil {
		return out, reject("xhttpSettings and splithttpSettings cannot be combined")
	}
	if (stream.XHTTPSettings != nil || stream.SplitHTTPSettings != nil) && out.Network != "xhttp" {
		return out, reject("xhttp settings require network=xhttp")
	}
	if stream.HTTPUpgradeSettings != nil && out.Network != "httpupgrade" {
		return out, reject("httpupgradeSettings requires network=httpupgrade")
	}
	if stream.KCPSettings != nil && out.Network != "kcp" {
		return out, reject("kcpSettings requires network=kcp")
	}
	if stream.HysteriaSettings != nil && out.Network != "hysteria" {
		return out, reject("hysteriaSettings requires network=hysteria")
	}
	if stream.TLSSettings != nil {
		if stream.TLSSettings.AllowInsecure {
			return out, reject("allowInsecure is not allowed")
		}
		out.SNI = strings.TrimSpace(stream.TLSSettings.ServerName)
		out.Fingerprint = sanitizeToken(stream.TLSSettings.Fingerprint)
		out.ALPN, err = parseALPN(stream.TLSSettings.ALPN)
		if err != nil {
			return out, err
		}
		out.ECH = strings.TrimSpace(stream.TLSSettings.ECHConfigList)
		if err := validateECHConfigList(out.ECH); err != nil {
			return out, err
		}
		out.Pin, err = normalizePinned(stream.TLSSettings.PinnedPeerCertSHA256)
		if err != nil {
			return out, err
		}
	}
	if stream.RealitySettings != nil {
		out.SNI = strings.TrimSpace(stream.RealitySettings.ServerName)
		out.Fingerprint = sanitizeToken(stream.RealitySettings.Fingerprint)
		out.PublicKey = strings.TrimSpace(stream.RealitySettings.PublicKey)
		out.ShortID = strings.TrimSpace(stream.RealitySettings.ShortID)
		out.SpiderX = strings.TrimSpace(stream.RealitySettings.SpiderX)
	}
	if stream.WSSettings != nil {
		if err := onlyHostHeader(stream.WSSettings.Headers, "ws"); err != nil {
			return out, err
		}
		path, host, err := transportFields("ws", mapValues(stream.WSSettings.Path, headerHost(stream.WSSettings.Headers)))
		if err != nil {
			return out, err
		}
		out.Path, out.HostHeader = path, normalizeHost(host)
	}
	if stream.GRPCSettings != nil {
		out.ServiceName = strings.TrimSpace(stream.GRPCSettings.ServiceName)
		out.GRPCAuthority = strings.TrimSpace(stream.GRPCSettings.Authority)
		out.GRPCMultiMode = stream.GRPCSettings.MultiMode
	}
	xhttp := stream.XHTTPSettings
	if xhttp == nil {
		xhttp = stream.SplitHTTPSettings
	}
	if xhttp != nil {
		if nonEmpty(xhttp.Extra) {
			trimmed := bytes.TrimSpace(xhttp.Extra)
			if err := validateXHTTPExtra(string(trimmed)); err != nil {
				return out, err
			}
			out.XHTTPExtra = string(trimmed)
		}
		out.Path = firstNonEmptyString(strings.TrimSpace(xhttp.Path), "/")
		if !strings.HasPrefix(out.Path, "/") {
			return out, reject("xhttp path must start with /")
		}
		out.HostHeader = normalizeHost(xhttp.Host)
		out.XHTTPMode = strings.TrimSpace(xhttp.Mode)
		switch out.XHTTPMode {
		case "", "auto", "packet-up", "stream-up", "stream-one":
		default:
			return out, reject("unsupported xhttp mode")
		}
	}
	if stream.HTTPUpgradeSettings != nil {
		if stream.HTTPUpgradeSettings.AcceptProxyProtocol {
			return out, reject("httpupgrade acceptProxyProtocol is not supported")
		}
		if err := onlyHostHeader(stream.HTTPUpgradeSettings.Header, "httpupgrade"); err != nil {
			return out, err
		}
		out.Path = firstNonEmptyString(strings.TrimSpace(stream.HTTPUpgradeSettings.Path), "/")
		if !strings.HasPrefix(out.Path, "/") {
			return out, reject("httpupgrade path must start with /")
		}
		out.HostHeader = normalizeHost(firstNonEmptyString(stream.HTTPUpgradeSettings.Host, headerHost(stream.HTTPUpgradeSettings.Header)))
	}
	if stream.KCPSettings != nil {
		out.KCP = kcpValues{
			MTU:      stream.KCPSettings.MTU,
			TTI:      stream.KCPSettings.TTI,
			Uplink:   stream.KCPSettings.UplinkCapacity,
			Downlink: stream.KCPSettings.DownlinkCapacity,
			Cwnd:     stream.KCPSettings.CwndMultiplier,
			Window:   stream.KCPSettings.MaxSendingWindow,
		}
		if err := validateKCP(out.KCP); err != nil {
			return out, err
		}
	}
	if stream.HysteriaSettings != nil {
		out.Hysteria = stream.HysteriaSettings
	}
	if out.Security == "reality" && out.PublicKey == "" {
		return out, reject("reality requires a public key")
	}
	if out.Security == "reality" && out.Network != "tcp" && out.Network != "xhttp" {
		return out, reject("reality supports only tcp or xhttp")
	}
	if out.Network == "grpc" && out.ServiceName == "" {
		return out, reject("grpc requires serviceName")
	}
	return out, nil
}

func buildJSONServer(stream parsedJSONStream, protocol, tag, address string, port, index, total int) (Server, error) {
	host, err := normalizeAddress(address)
	if err != nil {
		return Server{}, err
	}
	if port < 1 || port > 65535 {
		return Server{}, reject("port is out of range")
	}
	sni := stream.SNI
	if sni == "" {
		sni = host
	}
	name := strings.TrimSpace(tag)
	if name == "" {
		name = host + ":" + strconv.Itoa(port)
	}
	if total > 1 {
		name = fmt.Sprintf("%s #%d", name, index+1)
	}
	return Server{
		Protocol:             strings.ToLower(protocol),
		Host:                 host,
		Port:                 port,
		Transport:            stream.Network,
		Security:             stream.Security,
		SNI:                  normalizeHost(sni),
		Fingerprint:          stream.Fingerprint,
		PublicKey:            stream.PublicKey,
		ShortID:              stream.ShortID,
		SpiderX:              stream.SpiderX,
		Path:                 stream.Path,
		HostHeader:           stream.HostHeader,
		ServiceName:          stream.ServiceName,
		GRPCAuthority:        stream.GRPCAuthority,
		GRPCMultiMode:        stream.GRPCMultiMode,
		XHTTPMode:            stream.XHTTPMode,
		XHTTPExtra:           stream.XHTTPExtra,
		Alpn:                 stream.ALPN,
		KCPMTU:               stream.KCP.MTU,
		KCPTTI:               stream.KCP.TTI,
		KCPUplink:            stream.KCP.Uplink,
		KCPDownlink:          stream.KCP.Downlink,
		KCPCwnd:              stream.KCP.Cwnd,
		KCPWindow:            stream.KCP.Window,
		ECHConfigList:        stream.ECH,
		PinnedPeerCertSHA256: stream.Pin,
		Name:                 entryName(name, host, port),
	}, nil
}

func strictJSON(raw []byte, out any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return err
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return fmt.Errorf("trailing JSON")
	}
	return nil
}

func checkJSONStructure(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := checkJSONValue(dec, 0); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return rejectJSON("trailing JSON data")
	}
	return nil
}

func checkJSONValue(dec *json.Decoder, depth int) error {
	if depth > maxJSONDepth {
		return rejectJSON("JSON nesting is too deep")
	}
	tok, err := dec.Token()
	if err != nil {
		return rejectJSON("malformed JSON")
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	switch delim {
	case '{':
		seen := map[string]bool{}
		for dec.More() {
			keyTok, err := dec.Token()
			if err != nil {
				return rejectJSON("malformed JSON object")
			}
			key, ok := keyTok.(string)
			if !ok {
				return rejectJSON("malformed JSON object key")
			}
			if seen[key] {
				return rejectJSON("duplicate JSON object key")
			}
			seen[key] = true
			if err := checkJSONValue(dec, depth+1); err != nil {
				return err
			}
		}
		if _, err := dec.Token(); err != nil {
			return rejectJSON("malformed JSON object")
		}
	case '[':
		for dec.More() {
			if err := checkJSONValue(dec, depth+1); err != nil {
				return err
			}
		}
		if _, err := dec.Token(); err != nil {
			return rejectJSON("malformed JSON array")
		}
	default:
		return rejectJSON("unexpected JSON delimiter")
	}
	return nil
}

func parseALPN(raw json.RawMessage) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return "", nil
	}
	var list []string
	if err := json.Unmarshal(trimmed, &list); err == nil {
		joined := strings.Join(list, ",")
		if strings.TrimSpace(joined) == "" {
			return "", nil
		}
		cleaned := cleanAlpn(joined)
		if cleaned == "" {
			return "", reject("invalid alpn")
		}
		return cleaned, nil
	}
	var one string
	if err := json.Unmarshal(trimmed, &one); err != nil {
		return "", reject("alpn must be a string or string array")
	}
	if strings.TrimSpace(one) == "" {
		return "", nil
	}
	cleaned := cleanAlpn(one)
	if cleaned == "" {
		return "", reject("invalid alpn")
	}
	return cleaned, nil
}

func headerHost(headers map[string]string) string {
	for key, value := range headers {
		if strings.EqualFold(key, "Host") {
			return value
		}
	}
	return ""
}

func onlyHostHeader(headers map[string]string, transport string) error {
	for key := range headers {
		if !strings.EqualFold(key, "Host") {
			return reject(transport + " supports only the Host header")
		}
	}
	return nil
}

func mapValues(path, host string) map[string][]string {
	return map[string][]string{"path": {path}, "host": {host}}
}

func validateKCP(k kcpValues) error {
	if k.MTU != 0 && (k.MTU < 576 || k.MTU > 1500) {
		return reject("kcp mtu is out of range")
	}
	if k.TTI != 0 && (k.TTI < 10 || k.TTI > 1000) {
		return reject("kcp tti is out of range")
	}
	if k.Cwnd != 0 && k.Cwnd < 1 {
		return reject("kcp cwndMultiplier must be at least 1")
	}
	if k.Window != 0 && k.MTU != 0 && k.Window < k.MTU {
		return reject("kcp maxSendingWindow must be at least mtu")
	}
	for _, value := range []int{k.Uplink, k.Downlink, k.Cwnd, k.Window} {
		if value < 0 || value > 65535 {
			return reject("kcp setting is out of range")
		}
	}
	return nil
}

func nonEmpty(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && string(trimmed) != "null" && string(trimmed) != "{}" && string(trimmed) != "[]"
}

func rejectJSON(reason string) error {
	return vmerrors.New(vmerrors.CodeValidation, "subscriptions.parse", reason)
}
