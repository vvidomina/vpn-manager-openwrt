package subscriptions

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Supported v1 protocols (decision D-04). No other scheme is accepted.
const (
	ProtocolVLESS    = "vless"
	ProtocolVMess    = "vmess"
	ProtocolTrojan   = "trojan"
	ProtocolHysteria = "hysteria"
)

// Parsed entry field limits.
const (
	maxHostLength  = 253
	maxPathLength  = 512
	maxNameRunes   = 128
	maxAlpnLength  = 128
	maxParamLength = 2048
)

// ParseFeed decodes a subscription body and returns the usable and rejected
// entries. JSON document errors are intentionally reduced to a rejected entry
// here; callers that must fail the whole document use ParseImport.
func ParseFeed(data []byte, now time.Time) ([]Server, []RejectedEntry) {
	accepted, rejected, _, _ := ParseImport(data, now)
	return accepted, rejected
}

// ParseImport decodes a URI feed or an Xray JSON document. A structurally
// invalid JSON document returns an error and no partial result. Rejected JSON
// outbounds are returned as entries so the preview can show them.
func ParseImport(data []byte, now time.Time) ([]Server, []RejectedEntry, ImportMeta, error) {
	if body, ok := jsonCandidate(data); ok {
		return parseJSONImport(body, now)
	}
	lines := feedLines(data)
	accepted := make([]Server, 0, len(lines))
	rejected := make([]RejectedEntry, 0)
	for i, line := range lines {
		srv, err := ParseLine(line)
		if err != nil {
			rejected = append(rejected, RejectedEntry{Index: i + 1, Reason: reasonOf(err)})
			continue
		}
		if len(accepted) >= MaxServers {
			rejected = append(rejected, RejectedEntry{Index: i + 1, Reason: "server limit reached"})
			continue
		}
		srv.FirstSeen = now
		srv.LastSeen = now
		srv.Enabled = true
		srv.Order = len(accepted) + 1
		accepted = append(accepted, srv)
	}
	meta := ImportMeta{Format: "uri", Candidates: len(lines), Expanded: len(accepted) + len(rejected)}
	return accepted, rejected, meta, nil
}

func jsonCandidate(data []byte) ([]byte, bool) {
	raw := bytes.TrimSpace(bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")))
	if len(raw) == 0 {
		return nil, false
	}
	if raw[0] == '{' || raw[0] == '[' {
		return raw, true
	}
	if decoded, ok := decodeBase64Text(raw); ok {
		decoded = bytes.TrimSpace(decoded)
		if len(decoded) > 0 && (decoded[0] == '{' || decoded[0] == '[') {
			return decoded, true
		}
	}
	return nil, false
}

// feedLines splits a feed into candidate entries. A whole-body base64 payload
// is decoded first; plain text feeds are used as they are.
func feedLines(data []byte) []string {
	raw := bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if decoded, ok := decodeBase64Text(raw); ok {
		raw = decoded
	}
	out := make([]string, 0, 16)
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	return out
}

// decodeBase64Text decodes a whole-body base64 payload that contains URIs.
// Standard, URL-safe and unpadded variants are accepted.
func decodeBase64Text(data []byte) ([]byte, bool) {
	s := strings.Join(strings.Fields(string(data)), "")
	if s == "" || len(s) > 2*maxFeedBytes {
		return nil, false
	}
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	} {
		decoded, err := enc.DecodeString(s)
		if err != nil {
			continue
		}
		trimmed := bytes.TrimSpace(decoded)
		if bytes.Contains(decoded, []byte("://")) ||
			(len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[')) {
			return decoded, true
		}
	}
	return nil, false
}

// ParseLine parses one VLESS, VMess, Trojan or Hysteria2 entry.
func ParseLine(line string) (Server, error) {
	line = strings.TrimSpace(line)
	lower := strings.ToLower(line)
	switch {
	case strings.HasPrefix(lower, "vless://"):
		return parseVLESS(line)
	case strings.HasPrefix(lower, "vmess://"):
		return parseVMess(line)
	case strings.HasPrefix(lower, "trojan://"):
		return parseTrojan(line)
	case strings.HasPrefix(lower, "hysteria2://"):
		return parseHysteria2(line, "hysteria2://")
	case strings.HasPrefix(lower, "hy2://"):
		return parseHysteria2(line, "hy2://")
	default:
		scheme := ""
		if i := strings.Index(line, "://"); i > 0 && i <= 32 {
			scheme = strings.ToLower(line[:i])
		}
		if scheme != "" {
			return Server{}, reject("unsupported scheme: " + sanitizeToken(scheme))
		}
		return Server{}, reject("unsupported entry format")
	}
}

func parseVLESS(line string) (Server, error) {
	u, q, name, err := parseURL(line)
	if err != nil {
		return Server{}, err
	}
	if u.User == nil || strings.TrimSpace(u.User.Username()) == "" {
		return Server{}, reject("vless: missing id")
	}
	id := strings.TrimSpace(u.User.Username())
	if !validUUID(id) {
		return Server{}, reject("vless: id is not a UUID")
	}
	if err := checkParams(q, map[string]bool{
		"type": true, "security": true, "sni": true, "fp": true, "pbk": true,
		"sid": true, "spx": true, "flow": true, "path": true, "host": true,
		"servicename": true, "authority": true, "multimode": true,
		"alpn": true, "encryption": true, "headertype": true, "mode": true,
		"extra": true, "mtu": true, "tti": true, "uplinkcapacity": true,
		"downlinkcapacity": true, "cwndmultiplier": true, "maxsendingwindow": true,
		"support-x25519mlkem768": true,
	}); err != nil {
		return Server{}, err
	}
	encryption := strings.TrimSpace(q.Get("encryption"))
	if encryption == "" {
		encryption = "none"
	}
	if err := validateVLESSEncryption(encryption); err != nil {
		return Server{}, err
	}

	host, port, err := splitHostPort(u)
	if err != nil {
		return Server{}, err
	}
	transport, err := transportOf(q.Get("type"), q.Get("headertype"))
	if err != nil {
		return Server{}, err
	}
	security, err := securityOf(q.Get("security"), ProtocolVLESS)
	if err != nil {
		return Server{}, err
	}
	flow := q.Get("flow")
	if flow != "" {
		switch flow {
		case "xtls-rprx-vision", "xtls-rprx-vision-udp443":
		default:
			return Server{}, reject("vless: unsupported flow")
		}
		if transport != "tcp" || (security != "tls" && security != "reality") {
			return Server{}, reject("vless: flow requires tcp with tls or reality")
		}
	}
	if security == "reality" && transport != "tcp" && transport != "xhttp" {
		return Server{}, reject("vless: reality supports only tcp or xhttp")
	}
	if security == "reality" && strings.TrimSpace(q.Get("pbk")) == "" {
		return Server{}, reject("vless: reality requires a public key")
	}
	if transport != "grpc" {
		if strings.TrimSpace(q.Get("servicename")) != "" || strings.TrimSpace(q.Get("authority")) != "" || strings.TrimSpace(q.Get("multimode")) != "" {
			return Server{}, reject("vless: gRPC parameters require type=grpc")
		}
	}
	if transport != "xhttp" && strings.TrimSpace(q.Get("mode")) != "" {
		return Server{}, reject("vless: mode is only valid for xhttp")
	}
	if security != "reality" && strings.TrimSpace(q.Get("spx")) != "" {
		return Server{}, reject("vless: spx is only valid for reality")
	}
	if security == "none" && (strings.TrimSpace(q.Get("alpn")) != "" || strings.TrimSpace(q.Get("fp")) != "") {
		return Server{}, reject("vless: alpn and fp require tls or reality")
	}
	if security == "reality" && strings.TrimSpace(q.Get("alpn")) != "" {
		return Server{}, reject("vless: alpn is not supported with reality")
	}
	if transport == "grpc" && q.Get("servicename") == "" {
		return Server{}, reject("vless: grpc requires serviceName")
	}
	extraRaw := strings.TrimSpace(q.Get("extra"))
	if transport == "xhttp" {
		mode := strings.TrimSpace(q.Get("mode"))
		if mode != "" && mode != "auto" && mode != "packet-up" && mode != "stream-up" && mode != "stream-one" {
			return Server{}, reject("vless: unsupported xhttp mode")
		}
		if extraRaw != "" {
			if err := validateXHTTPExtra(extraRaw); err != nil {
				return Server{}, err
			}
		}
	}
	if transport != "xhttp" && extraRaw != "" {
		return Server{}, reject("vless: extra is only valid for xhttp")
	}
	path, hostHeader, err := transportFields(transport, q)
	if err != nil {
		return Server{}, err
	}
	kcp, err := kcpFields(transport, q)
	if err != nil {
		return Server{}, err
	}
	sni := strings.TrimSpace(q.Get("sni"))
	if sni == "" {
		sni = host
	}
	srv := Server{
		Protocol:      ProtocolVLESS,
		Host:          host,
		Port:          port,
		Transport:     transport,
		Security:      security,
		SNI:           normalizeHost(sni),
		Fingerprint:   sanitizeToken(q.Get("fp")),
		PublicKey:     q.Get("pbk"),
		ShortID:       q.Get("sid"),
		SpiderX:       q.Get("spx"),
		Flow:          flow,
		Path:          path,
		HostHeader:    normalizeHost(hostHeader),
		ServiceName:   q.Get("servicename"),
		GRPCAuthority: q.Get("authority"),
		GRPCMultiMode: parseBoolParam(q.Get("multimode")),
		XHTTPMode:     strings.TrimSpace(q.Get("mode")),
		XHTTPExtra:    extraRaw,
		Alpn:          cleanAlpn(q.Get("alpn")),
		KCPMTU:        kcp.MTU,
		KCPTTI:        kcp.TTI,
		KCPUplink:     kcp.Uplink,
		KCPDownlink:   kcp.Downlink,
		KCPCwnd:       kcp.Cwnd,
		KCPWindow:     kcp.Window,
		UUID:          strings.ToLower(id),
		Encryption:    encryption,
		Name:          entryName(name, host, port),
	}
	if err := validateServer(srv); err != nil {
		return Server{}, err
	}
	return srv, nil
}

func parseTrojan(line string) (Server, error) {
	u, q, name, err := parseURL(line)
	if err != nil {
		return Server{}, err
	}
	if u.User == nil || strings.TrimSpace(u.User.Username()) == "" {
		return Server{}, reject("trojan: missing password")
	}
	if err := checkParams(q, map[string]bool{
		"type": true, "security": true, "sni": true, "fp": true, "path": true,
		"host": true, "servicename": true, "authority": true, "multimode": true,
		"alpn": true, "headertype": true, "mode": true, "mtu": true, "tti": true,
		"uplinkcapacity": true, "downlinkcapacity": true, "cwndmultiplier": true,
		"maxsendingwindow": true,
	}); err != nil {
		return Server{}, err
	}
	host, port, err := splitHostPort(u)
	if err != nil {
		return Server{}, err
	}
	transport, err := transportOf(q.Get("type"), q.Get("headertype"))
	if err != nil {
		return Server{}, err
	}
	security, err := securityOf(q.Get("security"), ProtocolTrojan)
	if err != nil {
		return Server{}, err
	}
	if security == "none" && (transport == "ws" || transport == "grpc") {
		return Server{}, reject("trojan: tls is required for ws or grpc")
	}
	if transport != "grpc" {
		if strings.TrimSpace(q.Get("servicename")) != "" || strings.TrimSpace(q.Get("authority")) != "" || strings.TrimSpace(q.Get("multimode")) != "" {
			return Server{}, reject("trojan: gRPC parameters require type=grpc")
		}
	}
	if transport != "xhttp" && strings.TrimSpace(q.Get("mode")) != "" {
		return Server{}, reject("trojan: mode is only valid for xhttp")
	}
	if security == "none" && (strings.TrimSpace(q.Get("alpn")) != "" || strings.TrimSpace(q.Get("fp")) != "") {
		return Server{}, reject("trojan: alpn and fp require tls")
	}
	if transport == "grpc" && q.Get("servicename") == "" {
		return Server{}, reject("trojan: grpc requires serviceName")
	}
	path, hostHeader, err := transportFields(transport, q)
	if err != nil {
		return Server{}, err
	}
	kcp, err := kcpFields(transport, q)
	if err != nil {
		return Server{}, err
	}
	sni := strings.TrimSpace(q.Get("sni"))
	if sni == "" {
		sni = host
	}
	srv := Server{
		Protocol:      ProtocolTrojan,
		Host:          host,
		Port:          port,
		Transport:     transport,
		Security:      security,
		SNI:           normalizeHost(sni),
		Fingerprint:   sanitizeToken(q.Get("fp")),
		Path:          path,
		HostHeader:    normalizeHost(hostHeader),
		ServiceName:   q.Get("servicename"),
		GRPCAuthority: q.Get("authority"),
		GRPCMultiMode: parseBoolParam(q.Get("multimode")),
		XHTTPMode:     strings.TrimSpace(q.Get("mode")),
		Alpn:          cleanAlpn(q.Get("alpn")),
		KCPMTU:        kcp.MTU,
		KCPTTI:        kcp.TTI,
		KCPUplink:     kcp.Uplink,
		KCPDownlink:   kcp.Downlink,
		KCPCwnd:       kcp.Cwnd,
		KCPWindow:     kcp.Window,
		Password:      u.User.Username(),
		Name:          entryName(name, host, port),
	}
	if err := validateServer(srv); err != nil {
		return Server{}, err
	}
	return srv, nil
}

// vmessDocument is the approved VMess share-link JSON body.
type vmessDocument struct {
	Version     string     `json:"v"`
	Name        string     `json:"ps"`
	Address     string     `json:"add"`
	Port        flexNumber `json:"port"`
	ID          string     `json:"id"`
	AlterID     flexNumber `json:"aid"`
	Cipher      string     `json:"scy"`
	Network     string     `json:"net"`
	Header      string     `json:"type"`
	Host        string     `json:"host"`
	Path        string     `json:"path"`
	TLS         string     `json:"tls"`
	SNI         string     `json:"sni"`
	Alpn        string     `json:"alpn"`
	FP          string     `json:"fp"`
	Experiments string     `json:"experiments"`
}

// flexNumber accepts a JSON number or a numeric string, as the VMess format
// uses both forms.
type flexNumber int

func (n *flexNumber) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	s = strings.Trim(s, `"`)
	s = strings.TrimSpace(s)
	if s == "" || s == "null" {
		*n = 0
		return nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return fmt.Errorf("invalid number")
	}
	*n = flexNumber(v)
	return nil
}

func parseVMess(line string) (Server, error) {
	body := strings.TrimSpace(line[len("vmess://"):])
	if body == "" {
		return Server{}, reject("vmess: empty payload")
	}
	if strings.ContainsAny(body, "?#") {
		return Server{}, reject("vmess: unsupported vmess URI parameters")
	}
	raw, err := decodeBase64([]byte(body))
	if err != nil {
		return Server{}, reject("vmess: payload is not base64")
	}
	var doc vmessDocument
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return Server{}, reject("vmess: payload has an unknown field or invalid JSON type")
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return Server{}, reject("vmess: payload has trailing data")
	}
	if strings.TrimSpace(doc.ID) == "" {
		return Server{}, reject("vmess: missing id")
	}
	if !validUUID(strings.TrimSpace(doc.ID)) {
		return Server{}, reject("vmess: id is not a UUID")
	}
	if doc.AlterID != 0 {
		return Server{}, reject("vmess: alterId must be 0")
	}
	switch doc.Cipher {
	case "", "auto", "aes-128-gcm", "chacha20-poly1305":
	case "none":
		return Server{}, reject("vmess: scy=none is not a working cipher")
	default:
		return Server{}, reject("vmess: unsupported cipher")
	}
	if strings.TrimSpace(doc.Experiments) != "" {
		return Server{}, reject("vmess: experiments are not supported")
	}
	host, err := normalizeAddress(doc.Address)
	if err != nil {
		return Server{}, err
	}
	port := int(doc.Port)
	if port == 0 {
		port = 443
	}
	if port < 1 || port > 65535 {
		return Server{}, reject("vmess: port is out of range")
	}
	transport, err := transportOf(doc.Network, doc.Header)
	if err != nil {
		return Server{}, err
	}
	security, err := securityOf(doc.TLS, ProtocolVMess)
	if err != nil {
		return Server{}, err
	}
	if security == "reality" {
		return Server{}, reject("vmess: reality is not supported")
	}
	if transport == "ws" && strings.TrimSpace(doc.Path) == "" {
		doc.Path = "/"
	}
	if transport == "grpc" && strings.TrimSpace(doc.Path) == "" {
		return Server{}, reject("vmess: grpc requires a service name")
	}
	// In the VMess share format the gRPC service name is carried in `path`,
	// not in the generic path field. Passing it to transportFields would
	// reject every valid VMess gRPC link. A gRPC host header has no approved
	// representation here, so it is rejected instead of silently dropped.
	if transport == "grpc" && strings.TrimSpace(doc.Host) != "" {
		return Server{}, reject("vmess: host is not supported for grpc")
	}
	fields := url.Values{}
	if transport != "grpc" {
		fields.Set("path", doc.Path)
		fields.Set("host", doc.Host)
	}
	path, hostHeader, err := transportFields(transport, fields)
	if err != nil {
		return Server{}, err
	}
	sni := strings.TrimSpace(doc.SNI)
	if sni == "" {
		sni = host
	}
	srv := Server{
		Protocol:    ProtocolVMess,
		Host:        host,
		Port:        port,
		Transport:   transport,
		Security:    security,
		SNI:         normalizeHost(sni),
		Fingerprint: sanitizeToken(doc.FP),
		Path:        path,
		HostHeader:  normalizeHost(hostHeader),
		ServiceName: serviceNameOf(transport, doc.Path, ""),
		Alpn:        cleanAlpn(doc.Alpn),
		UUID:        strings.ToLower(strings.TrimSpace(doc.ID)),
		Encryption:  doc.Cipher,
		Name:        entryName(doc.Name, host, port),
	}
	if err := validateServer(srv); err != nil {
		return Server{}, err
	}
	return srv, nil
}

func validateVLESSEncryption(value string) error {
	if value == "none" {
		return nil
	}
	parts := strings.Split(value, ".")
	if len(parts) < 4 || parts[0] != "mlkem768x25519plus" {
		return reject("vless: unsupported encryption")
	}
	switch parts[1] {
	case "native", "xorpub", "random":
	default:
		return reject("vless: invalid mlkem encryption mode")
	}
	switch parts[2] {
	case "1rtt", "0rtt":
	default:
		return reject("vless: invalid mlkem rtt mode")
	}
	keys := 0
	for _, token := range parts[3:] {
		if len(token) < 20 {
			continue
		}
		decoded, err := base64.RawURLEncoding.DecodeString(token)
		if err != nil || (len(decoded) != 32 && len(decoded) != 1184) {
			return reject("vless: invalid mlkem key material")
		}
		keys++
	}
	if keys == 0 {
		return reject("vless: mlkem encryption requires key material")
	}
	return nil
}

func parseHysteria2(line, prefix string) (Server, error) {
	u, q, name, err := parseURL(line)
	if err != nil {
		return Server{}, err
	}
	if strings.Contains(u.Host, ",") {
		return Server{}, reject("hysteria2: multi-port authorities are not supported")
	}
	if u.User == nil {
		return Server{}, reject("hysteria2: missing authentication")
	}
	auth := u.User.Username()
	if pass, ok := u.User.Password(); ok {
		auth += ":" + pass
	}
	if strings.TrimSpace(auth) == "" {
		return Server{}, reject("hysteria2: missing authentication")
	}
	if err := checkParams(q, map[string]bool{
		"sni": true, "insecure": true, "pinsha256": true, "ech": true,
		"obfs": true, "obfs-password": true,
		"security": true, "alpn": true,
	}); err != nil {
		return Server{}, err
	}
	if strings.TrimSpace(q.Get("obfs")) != "" || strings.TrimSpace(q.Get("obfs-password")) != "" {
		return Server{}, reject("hysteria2: obfs is not supported by the pinned Xray transport")
	}
	security := strings.TrimSpace(q.Get("security"))
	if security != "" && security != "tls" {
		return Server{}, reject("hysteria2: unsupported security")
	}
	alpnProvided := false
	alpnRaw := ""
	if vals, ok := q["alpn"]; ok && len(vals) > 0 {
		alpnProvided = true
		alpnRaw = strings.TrimSpace(vals[0])
	}
	alpn := cleanAlpn(alpnRaw)
	if alpnProvided {
		if alpnRaw != "" && alpn == "" {
			return Server{}, reject("hysteria2: invalid alpn")
		}
		if alpn == "" {
			alpn = "h3"
		}
	} else {
		alpn = "h3"
	}
	switch strings.TrimSpace(q.Get("insecure")) {
	case "", "0":
	case "1":
		return Server{}, reject("hysteria2: insecure=1 is not allowed")
	default:
		return Server{}, reject("hysteria2: insecure must be 0 or 1")
	}
	pin, err := normalizePinned(q.Get("pinsha256"))
	if err != nil {
		return Server{}, err
	}
	ech := strings.TrimSpace(q.Get("ech"))
	if err := validateECHConfigList(ech); err != nil {
		return Server{}, err
	}
	host, port, err := splitHostPort(u)
	if err != nil {
		return Server{}, err
	}
	sni := strings.TrimSpace(q.Get("sni"))
	if sni == "" {
		sni = host
	}
	srv := Server{
		Protocol:             ProtocolHysteria,
		Host:                 host,
		Port:                 port,
		Transport:            "hysteria",
		Security:             "tls",
		SNI:                  normalizeHost(sni),
		Alpn:                 alpn,
		HysteriaAuth:         auth,
		ECHConfigList:        ech,
		PinnedPeerCertSHA256: pin,
		Name:                 entryName(name, host, port),
	}
	if err := validateServer(srv); err != nil {
		return Server{}, err
	}
	return srv, nil
}

func validateECHConfigList(raw string) error {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil {
		return reject("ech is not valid base64")
	}
	for len(decoded) > 0 {
		if len(decoded) < 4 {
			return reject("ech config is truncated")
		}
		version := binary.BigEndian.Uint16(decoded[:2])
		if version != 0xfe0d {
			return reject("ech config version is unsupported")
		}
		size := int(binary.BigEndian.Uint16(decoded[2:4]))
		if size == 0 || len(decoded) < 4+size {
			return reject("ech config length is invalid")
		}
		decoded = decoded[4+size:]
	}
	return nil
}

func normalizePinned(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	clean := strings.ReplaceAll(raw, ":", "")
	if len(clean) != 64 {
		return "", reject("hysteria2: pinSHA256 must be a 32-byte hexadecimal SHA-256")
	}
	for _, r := range clean {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f', r >= 'A' && r <= 'F':
		default:
			return "", reject("hysteria2: pinSHA256 must be hexadecimal")
		}
	}
	return strings.ToLower(clean), nil
}

type kcpValues struct {
	MTU, TTI, Uplink, Downlink, Cwnd, Window int
}

func kcpFields(transport string, q url.Values) (kcpValues, error) {
	keys := []string{"mtu", "tti", "uplinkcapacity", "downlinkcapacity", "cwndmultiplier", "maxsendingwindow"}
	var out kcpValues
	values := make([]int, len(keys))
	for i, key := range keys {
		raw := strings.TrimSpace(q.Get(key))
		if raw == "" {
			continue
		}
		if transport != "kcp" {
			return out, reject(key + " is only valid for kcp")
		}
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 || value > 65535 {
			return out, reject("invalid kcp " + key)
		}
		values[i] = value
	}
	out.MTU, out.TTI = values[0], values[1]
	out.Uplink, out.Downlink = values[2], values[3]
	out.Cwnd, out.Window = values[4], values[5]
	if transport != "kcp" {
		return kcpValues{}, nil
	}
	if err := validateKCP(out); err != nil {
		return kcpValues{}, err
	}
	return out, nil
}

func parseBoolParam(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

func firstNonEmptyString(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// parseURL parses a vless:// or trojan:// URI.
func parseURL(line string) (*url.URL, url.Values, string, error) {
	u, err := url.Parse(line)
	if err != nil {
		return nil, nil, "", reject("malformed URI")
	}
	if u.Host == "" {
		return nil, nil, "", reject("missing host")
	}
	q, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return nil, nil, "", reject("malformed query parameters")
	}
	// Share links use mixed-case parameter names; the approved model is
	// case-insensitive here.
	lower := make(url.Values, len(q))
	for key, values := range q {
		lower[strings.ToLower(key)] = values
	}
	q = lower
	name := u.Fragment
	if decoded, decErr := url.PathUnescape(name); decErr == nil {
		name = decoded
	}
	return u, q, name, nil
}

// checkParams rejects parameters outside the approved set. Unknown parameters
// are not silently ignored, because they can change connection semantics.
func checkParams(q url.Values, allowed map[string]bool) error {
	for key, values := range q {
		name := strings.ToLower(key)
		if !allowed[name] {
			return reject("unsupported parameter: " + sanitizeToken(name))
		}
		if len(values) > 1 {
			return reject("duplicate parameter: " + sanitizeToken(name))
		}
		for _, v := range values {
			if len(v) > maxParamLength {
				return reject("parameter is too long: " + sanitizeToken(name))
			}
		}
	}
	return nil
}

func transportOf(raw, headerType string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "tcp", "raw":
		switch strings.ToLower(strings.TrimSpace(headerType)) {
		case "", "none":
			return "tcp", nil
		default:
			return "", reject("unsupported tcp header type")
		}
	case "ws":
		return "ws", nil
	case "grpc", "gun":
		return "grpc", nil
	case "xhttp", "splithttp":
		return "xhttp", nil
	case "httpupgrade":
		return "httpupgrade", nil
	case "kcp", "mkcp":
		return "kcp", nil
	case "hysteria":
		return "hysteria", nil
	case "h2", "http":
		return "", reject("unsupported transport: h2")
	default:
		return "", reject("unsupported transport: " + sanitizeToken(raw))
	}
}

func securityOf(raw, protocol string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "none":
		return "none", nil
	case "tls":
		return "tls", nil
	case "reality":
		if protocol != ProtocolVLESS {
			return "", reject(protocol + ": reality is not supported")
		}
		return "reality", nil
	default:
		return "", reject("unsupported security: " + sanitizeToken(raw))
	}
}

// transportFields returns the normalized path and host header for transports
// that use them.
func transportFields(transport string, q url.Values) (string, string, error) {
	switch transport {
	case "ws", "httpupgrade":
		path := q.Get("path")
		if strings.TrimSpace(path) == "" {
			path = "/"
		}
		if !strings.HasPrefix(path, "/") {
			return "", "", reject("path must start with /")
		}
		if len(path) > maxPathLength {
			return "", "", reject("path is too long")
		}
		return path, q.Get("host"), nil
	case "xhttp":
		path := q.Get("path")
		if strings.TrimSpace(path) == "" {
			path = "/"
		}
		if !strings.HasPrefix(path, "/") || len(path) > maxPathLength {
			return "", "", reject("invalid xhttp path")
		}
		return path, q.Get("host"), nil
	case "grpc", "kcp", "hysteria":
		if strings.TrimSpace(q.Get("path")) != "" || strings.TrimSpace(q.Get("host")) != "" {
			return "", "", reject("path and host are not supported for " + transport)
		}
		return "", "", nil
	default:
		if strings.TrimSpace(q.Get("path")) != "" || strings.TrimSpace(q.Get("host")) != "" {
			return "", "", reject("path and host are not supported for tcp")
		}
		return "", "", nil
	}
}

func serviceNameOf(transport, path, explicit string) string {
	if transport != "grpc" {
		return ""
	}
	if explicit != "" {
		return explicit
	}
	return path
}

func splitHostPort(u *url.URL) (string, int, error) {
	host, portText, err := net.SplitHostPort(u.Host)
	if err != nil {
		// A missing port is valid; the default is substituted.
		if strings.Contains(err.Error(), "missing port") {
			host = u.Host
			portText = ""
		} else {
			return "", 0, reject("invalid host:port")
		}
	}
	host, err = normalizeAddress(host)
	if err != nil {
		return "", 0, err
	}
	port := 443
	if portText != "" {
		port, err = strconv.Atoi(portText)
		if err != nil {
			return "", 0, reject("invalid port")
		}
	}
	if port < 1 || port > 65535 {
		return "", 0, reject("port is out of range")
	}
	return host, port, nil
}

// normalizeAddress validates a host or IP and returns the normalized form.
func normalizeAddress(raw string) (string, error) {
	host := normalizeHost(raw)
	if host == "" {
		return "", reject("missing host")
	}
	if len(host) > maxHostLength {
		return "", reject("host is too long")
	}
	if ip := net.ParseIP(strings.Trim(host, "[]")); ip != nil {
		return host, nil
	}
	if strings.Count(host, ".") == 0 && !validLabel(host) {
		return "", reject("invalid host")
	}
	for _, label := range strings.Split(host, ".") {
		if !validLabel(label) {
			return "", reject("invalid host")
		}
	}
	return host, nil
}

func validLabel(label string) bool {
	if label == "" || len(label) > 63 {
		return false
	}
	if label[0] == '-' || label[len(label)-1] == '-' {
		return false
	}
	for _, r := range label {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= '0' && r <= '9':
		case r == '-':
		default:
			return false
		}
	}
	return true
}

// normalizeHost lower-cases a host and removes a trailing dot.
func normalizeHost(raw string) string {
	h := strings.ToLower(strings.TrimSpace(raw))
	h = strings.TrimSuffix(h, ".")
	return h
}

// cleanAlpn keeps the standard comma-separated ALPN list form.
func cleanAlpn(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) > maxAlpnLength {
		return ""
	}
	for _, r := range raw {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == ',', r == '.', r == '-', r == '/':
		default:
			return ""
		}
	}
	return raw
}

// sanitizeToken keeps a short identifier safe for an error reason.
func sanitizeToken(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) > 32 {
		raw = raw[:32]
	}
	var b strings.Builder
	for _, r := range raw {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '-', r == '_', r == '.', r == '/':
			b.WriteRune(r)
		}
	}
	return b.String()
}

func entryName(raw, host string, port int) string {
	name := strings.TrimSpace(raw)
	name = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" {
		name = host + ":" + strconv.Itoa(port)
	}
	runes := []rune(name)
	if len(runes) > maxNameRunes {
		name = string(runes[:maxNameRunes])
	}
	return name
}

func validateServer(s Server) error {
	if s.Host == "" {
		return reject("missing host")
	}
	if s.Port < 1 || s.Port > 65535 {
		return reject("port is out of range")
	}
	switch s.Protocol {
	case ProtocolVLESS, ProtocolVMess, ProtocolTrojan, ProtocolHysteria:
	default:
		return reject("unsupported protocol")
	}
	if s.UUID == "" && s.Password == "" && s.HysteriaAuth == "" {
		return reject("missing credentials")
	}
	switch s.Transport {
	case "tcp", "ws", "grpc", "xhttp", "httpupgrade", "kcp", "hysteria":
	default:
		return reject("unsupported transport")
	}
	switch s.Security {
	case "none", "tls", "reality":
	default:
		return reject("unsupported security")
	}
	if s.Protocol == ProtocolHysteria {
		if s.Transport != "hysteria" || s.Security != "tls" {
			return reject("hysteria2 requires the hysteria transport and TLS")
		}
		if s.HysteriaAuth == "" {
			return reject("hysteria2: missing authentication")
		}
	} else if s.Transport == "hysteria" {
		return reject("the hysteria transport is only supported for hysteria2")
	}
	if s.Security == "reality" && s.Protocol != ProtocolVLESS {
		return reject(s.Protocol + ": reality is not supported")
	}
	if s.Security == "reality" && s.PublicKey == "" {
		return reject("reality requires a public key")
	}
	if s.Transport == "grpc" && strings.TrimSpace(s.ServiceName) == "" {
		return reject("grpc requires serviceName")
	}
	if s.Protocol == ProtocolVLESS {
		if err := validateVLESSEncryption(firstNonEmptyString(s.Encryption, "none")); err != nil {
			return err
		}
		switch s.Flow {
		case "":
		case "xtls-rprx-vision", "xtls-rprx-vision-udp443":
			if s.Transport != "tcp" || (s.Security != "tls" && s.Security != "reality") {
				return reject("vless: flow requires tcp with tls or reality")
			}
		default:
			return reject("vless: unsupported flow")
		}
	}
	return nil
}

// canonicalKey is the normalized connection configuration used only for the
// exact manual-override comparison inside one update (document 13 section
// 3.1). Display name, order, timestamps and subscription are deliberately
// excluded. Credentials (UUID, Trojan password and Hysteria2 auth) are
// deliberately excluded so changing an access key does not make a server look
// absent. Non-secret connection fields, including XHTTP extra, are included.
// Values are hashed only for identity and are not logged.
func canonicalKey(s Server) string {
	parts := []string{
		s.Protocol,
		s.Host,
		strconv.Itoa(s.Port),
		s.Transport,
		s.Security,
		s.SNI,
		s.Fingerprint,
		s.PublicKey,
		s.ShortID,
		s.SpiderX,
		s.Flow,
		s.Path,
		s.HostHeader,
		s.ServiceName,
		s.GRPCAuthority,
		strconv.FormatBool(s.GRPCMultiMode),
		s.XHTTPMode,
		s.XHTTPExtra,
		s.Alpn,
		strconv.Itoa(s.KCPMTU),
		strconv.Itoa(s.KCPTTI),
		strconv.Itoa(s.KCPUplink),
		strconv.Itoa(s.KCPDownlink),
		strconv.Itoa(s.KCPCwnd),
		strconv.Itoa(s.KCPWindow),
		s.Encryption,
		s.ECHConfigList,
		s.PinnedPeerCertSHA256,
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

// AssignIDs recreates the server set identity for one successful replacement.
// An ID is an identifier within the current set only. The generation value
// makes every replacement produce fresh IDs; nothing is stored as history.
func AssignIDs(servers []Server, generation string) []Server {
	seen := make(map[string]int, len(servers))
	out := make([]Server, len(servers))
	for i, s := range servers {
		key := canonicalKey(s)
		n := seen[key]
		seen[key] = n + 1
		sum := sha256.Sum256([]byte(generation + "\x00" + key + "\x00" + strconv.Itoa(n)))
		s.ID = "srv_" + hex.EncodeToString(sum[:])[:12]
		s.Order = i + 1
		out[i] = s
	}
	return out
}

// MatchesConfig compares two servers by the normalized connection
// configuration only.
func MatchesConfig(a, b Server) bool { return canonicalKey(a) == canonicalKey(b) }

func decodeBase64(data []byte) ([]byte, error) {
	s := strings.Join(strings.Fields(string(data)), "")
	for _, enc := range []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	} {
		if decoded, err := enc.DecodeString(s); err == nil {
			return decoded, nil
		}
	}
	return nil, fmt.Errorf("invalid base64")
}

func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, r := range s {
		switch i {
		case 8, 13, 18, 23:
			if r != '-' {
				return false
			}
		default:
			switch {
			case r >= '0' && r <= '9':
			case r >= 'a' && r <= 'f':
			case r >= 'A' && r <= 'F':
			default:
				return false
			}
		}
	}
	return true
}

func reasonOf(err error) string {
	if err == nil {
		return ""
	}
	if r, ok := err.(rejectedError); ok {
		return r.reason
	}
	reason := err.Error()
	if len(reason) > maxReasonLength {
		reason = reason[:maxReasonLength]
	}
	return reason
}

// xhttpExtraConfig mirrors the pinned Xray v26.11.9 SplitHTTPConfig structure
// used for the `extra` field. Field names and types follow the upstream source
// exactly; unknown fields are ignored to match Xray's JSON unmarshalling.
type int32Range struct {
	Left, Right, From, To int32
}

// splitFromSecondDash mirrors Xray's separator handling for negative ranges.
// "-114-514"   -> ["-114","514"]
// "-1919--810" -> ["-1919","-810"]
func splitFromSecondDash(s string) []string {
	parts := strings.SplitN(s, "-", 3)
	if len(parts) < 3 {
		return []string{s}
	}
	return []string{parts[0] + "-" + parts[1], parts[2]}
}

// parseRangeString mirrors Xray v26.11.9 ParseRangeString. It supports negative
// bounds by distinguishing a leading minus sign from the range separator.
func parseRangeString(str string) (int, int, error) {
	if value, err := strconv.Atoi(str); err == nil {
		return value, value, nil
	}
	if str == "" {
		return 0, 0, nil
	}
	var pair []string
	if strings.HasPrefix(str, "-") {
		pair = splitFromSecondDash(str)
	} else {
		pair = strings.SplitN(str, "-", 2)
	}
	if len(pair) == 2 {
		left, err := strconv.Atoi(pair[0])
		right, err2 := strconv.Atoi(pair[1])
		if err == nil && err2 == nil {
			return left, right, nil
		}
	}
	return 0, 0, fmt.Errorf("invalid range string: %s", str)
}

func (v *int32Range) UnmarshalJSON(data []byte) error {
	defer func() {
		v.From, v.To = v.Left, v.Right
		if v.From > v.To {
			v.From, v.To = v.To, v.From
		}
	}()
	var str string
	var rawint int32
	if err := json.Unmarshal(data, &str); err == nil {
		left, right, err := parseRangeString(str)
		if err != nil {
			return reject("invalid integer range")
		}
		if left < math.MinInt32 || left > math.MaxInt32 || right < math.MinInt32 || right > math.MaxInt32 {
			return reject("invalid integer range")
		}
		v.Left, v.Right = int32(left), int32(right)
		return nil
	}
	if err := json.Unmarshal(data, &rawint); err == nil {
		v.Left, v.Right = rawint, rawint
		return nil
	}
	return reject("invalid integer range")
}

type xhttpXmuxConfig struct {
	MaxConcurrency   int32Range `json:"maxConcurrency"`
	MaxConnections   int32Range `json:"maxConnections"`
	CMaxReuseTimes   int32Range `json:"cMaxReuseTimes"`
	HMaxRequestTimes int32Range `json:"hMaxRequestTimes"`
	HMaxReusableSecs int32Range `json:"hMaxReusableSecs"`
	HKeepAlivePeriod int64      `json:"hKeepAlivePeriod"`
}

type xhttpExtraConfig struct {
	Host                 string             `json:"host"`
	Path                 string             `json:"path"`
	Mode                 string             `json:"mode"`
	Headers              map[string]string  `json:"headers"`
	XPaddingBytes        int32Range         `json:"xPaddingBytes"`
	XPaddingObfsMode     bool               `json:"xPaddingObfsMode"`
	XPaddingKey          string             `json:"xPaddingKey"`
	XPaddingHeader       string             `json:"xPaddingHeader"`
	XPaddingPlacement    string             `json:"xPaddingPlacement"`
	XPaddingMethod       string             `json:"xPaddingMethod"`
	UplinkHTTPMethod     string             `json:"uplinkHTTPMethod"`
	SessionIDPlacement   string             `json:"sessionIDPlacement"`
	SessionIDKey         string             `json:"sessionIDKey"`
	SessionIDTable       string             `json:"sessionIDTable"`
	SessionIDLength      int32Range         `json:"sessionIDLength"`
	SeqPlacement         string             `json:"seqPlacement"`
	SeqKey               string             `json:"seqKey"`
	UplinkDataPlacement  string             `json:"uplinkDataPlacement"`
	UplinkDataKey        string             `json:"uplinkDataKey"`
	UplinkChunkSize      int32Range         `json:"uplinkChunkSize"`
	NoGRPCHeader         bool               `json:"noGRPCHeader"`
	NoSSEHeader          bool               `json:"noSSEHeader"`
	ScMaxEachPostBytes   int32Range         `json:"scMaxEachPostBytes"`
	ScMinPostsIntervalMs int32Range         `json:"scMinPostsIntervalMs"`
	ScMaxBufferedPosts   int64              `json:"scMaxBufferedPosts"`
	ScStreamUpServerSecs int32Range         `json:"scStreamUpServerSecs"`
	ServerMaxHeaderBytes int32              `json:"serverMaxHeaderBytes"`
	Xmux                 xhttpXmuxConfig    `json:"xmux"`
	DownloadSettings     *xhttpStreamConfig `json:"downloadSettings"`
	H2Params             json.RawMessage    `json:"h2Params"`
	Extra                json.RawMessage    `json:"extra"`
}

func validateXHTTPExtra(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var cfg xhttpExtraConfig
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		return reject("vless: invalid xhttp extra")
	}
	// downloadSettings is unmarshalled into *xhttpStreamConfig above, so an
	// incompatible shape (for example a number where Xray expects an object)
	// is already rejected by json.Unmarshal before reaching this point.
	if len(cfg.H2Params) > 0 {
		var tmp any
		if err := json.Unmarshal(cfg.H2Params, &tmp); err != nil {
			return reject("vless: invalid xhttp extra")
		}
	}
	if len(cfg.Extra) > 0 {
		if err := validateXHTTPExtra(string(cfg.Extra)); err != nil {
			return err
		}
	}
	// Recursively validate nested xhttp extras carried by downloadSettings.
	if cfg.DownloadSettings != nil {
		if cfg.DownloadSettings.XHTTPSettings != nil {
			if len(cfg.DownloadSettings.XHTTPSettings.Extra) > 0 {
				if err := validateXHTTPExtra(string(cfg.DownloadSettings.XHTTPSettings.Extra)); err != nil {
					return err
				}
			}
		}
		if cfg.DownloadSettings.SplitHTTPSettings != nil {
			if len(cfg.DownloadSettings.SplitHTTPSettings.Extra) > 0 {
				if err := validateXHTTPExtra(string(cfg.DownloadSettings.SplitHTTPSettings.Extra)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// xhttpStreamConfig mirrors the pinned Xray v26.11.9 StreamConfig structure used
// for the nested downloadSettings field. Field names and types follow the
// upstream source exactly so invalid JSON shapes are rejected by type
// compatibility rather than by a shallow json.Valid check.
type xhttpStringList []string

func (v *xhttpStringList) UnmarshalJSON(data []byte) error {
	var strarray []string
	if err := json.Unmarshal(data, &strarray); err == nil {
		*v = xhttpStringList(strarray)
		return nil
	}
	var rawstr string
	if err := json.Unmarshal(data, &rawstr); err == nil {
		strlist := strings.Split(rawstr, ",")
		*v = xhttpStringList(strlist)
		return nil
	}
	return reject("invalid string list")
}

type xhttpCustomSockoptConfig struct {
	System  string `json:"system"`
	Network string `json:"network"`
	Level   string `json:"level"`
	Opt     string `json:"opt"`
	Value   string `json:"value"`
	Type    string `json:"type"`
}

type xhttpHappyEyeballsConfig struct {
	PrioritizeIPv6   bool   `json:"prioritizeIPv6"`
	TryDelayMs       uint64 `json:"tryDelayMs"`
	Interleave       uint32 `json:"interleave"`
	MaxConcurrentTry uint32 `json:"maxConcurrentTry"`
}

type xhttpTLSCertConfig struct {
	CertFile       string   `json:"certificateFile"`
	CertStr        []string `json:"certificate"`
	KeyFile        string   `json:"keyFile"`
	KeyStr         []string `json:"key"`
	Usage          string   `json:"usage"`
	OcspStapling   uint64   `json:"ocspStapling"`
	OneTimeLoading bool     `json:"oneTimeLoading"`
	BuildChain     bool     `json:"buildChain"`
}

type xhttpTLSConfig struct {
	AllowInsecure           bool                  `json:"allowInsecure"`
	Certs                   []*xhttpTLSCertConfig `json:"certificates"`
	ServerName              string                `json:"serverName"`
	ALPN                    *xhttpStringList      `json:"alpn"`
	EnableSessionResumption bool                  `json:"enableSessionResumption"`
	DisableSystemRoot       bool                  `json:"disableSystemRoot"`
	MinVersion              string                `json:"minVersion"`
	MaxVersion              string                `json:"maxVersion"`
	CipherSuites            string                `json:"cipherSuites"`
	Fingerprint             string                `json:"fingerprint"`
	RejectUnknownSNI        bool                  `json:"rejectUnknownSni"`
	CurvePreferences        *xhttpStringList      `json:"curvePreferences"`
	MasterKeyLog            string                `json:"masterKeyLog"`
	PinnedPeerCertSha256    string                `json:"pinnedPeerCertSha256"`
	VerifyPeerCertByName    string                `json:"verifyPeerCertByName"`
	ECHServerKeys           string                `json:"echServerKeys"`
	ECHConfigList           string                `json:"echConfigList"`
	ECHSocketSettings       *xhttpSocketConfig    `json:"echSockopt"`
	UseSystemCA             bool                  `json:"useSystemCA"`
}

type xhttpLimitFallback struct {
	AfterBytes       uint64 `json:"AfterBytes"`
	BytesPerSec      uint64 `json:"BytesPerSec"`
	BurstBytesPerSec uint64 `json:"BurstBytesPerSec"`
}

// UnmarshalJSON uses the exact capitalized field names expected by Xray. Go's
// default case-insensitive matching would also accept lowercase spellings, so
// the object is decoded manually to keep lowercase spellings from being treated
// as the Xray fields.
func (v *xhttpLimitFallback) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		return nil
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if value, ok := raw["AfterBytes"]; ok {
		var parsed uint64
		if err := json.Unmarshal(value, &parsed); err != nil {
			return err
		}
		v.AfterBytes = parsed
	}
	if value, ok := raw["BytesPerSec"]; ok {
		var parsed uint64
		if err := json.Unmarshal(value, &parsed); err != nil {
			return err
		}
		v.BytesPerSec = parsed
	}
	if value, ok := raw["BurstBytesPerSec"]; ok {
		var parsed uint64
		if err := json.Unmarshal(value, &parsed); err != nil {
			return err
		}
		v.BurstBytesPerSec = parsed
	}
	return nil
}

type xhttpREALITYConfig struct {
	MasterKeyLog          string             `json:"masterKeyLog"`
	Show                  bool               `json:"show"`
	Target                json.RawMessage    `json:"target"`
	Dest                  json.RawMessage    `json:"dest"`
	Type                  string             `json:"type"`
	Xver                  uint64             `json:"xver"`
	ServerNames           []string           `json:"serverNames"`
	PrivateKey            string             `json:"privateKey"`
	MinClientVer          string             `json:"minClientVer"`
	MaxClientVer          string             `json:"maxClientVer"`
	MaxTimeDiff           uint64             `json:"maxTimeDiff"`
	ShortIds              []string           `json:"shortIds"`
	Mldsa65Seed           string             `json:"mldsa65Seed"`
	LimitFallbackUpload   xhttpLimitFallback `json:"limitFallbackUpload"`
	LimitFallbackDownload xhttpLimitFallback `json:"limitFallbackDownload"`
	Fingerprint           string             `json:"fingerprint"`
	ServerName            string             `json:"serverName"`
	Password              string             `json:"password"`
	PublicKey             string             `json:"publicKey"`
	ShortId               string             `json:"shortId"`
	Mldsa65Verify         string             `json:"mldsa65Verify"`
	SpiderX               string             `json:"spiderX"`
}

type xhttpTCPConfig struct {
	HeaderConfig        json.RawMessage `json:"header"`
	AcceptProxyProtocol bool            `json:"acceptProxyProtocol"`
}

type xhttpKCPConfig struct {
	Mtu              *uint32         `json:"mtu"`
	Tti              *uint32         `json:"tti"`
	UpCap            *uint32         `json:"uplinkCapacity"`
	DownCap          *uint32         `json:"downlinkCapacity"`
	CwndMultiplier   *uint32         `json:"cwndMultiplier"`
	MaxSendingWindow *uint32         `json:"maxSendingWindow"`
	HeaderConfig     json.RawMessage `json:"header"`
	Seed             *string         `json:"seed"`
}

type xhttpGRPCConfig struct {
	Authority           string `json:"authority"`
	ServiceName         string `json:"serviceName"`
	MultiMode           bool   `json:"multiMode"`
	IdleTimeout         int32  `json:"idle_timeout"`
	HealthCheckTimeout  int32  `json:"health_check_timeout"`
	PermitWithoutStream bool   `json:"permit_without_stream"`
	InitialWindowsSize  int32  `json:"initial_windows_size"`
	UserAgent           string `json:"user_agent"`
}

type xhttpWSConfig struct {
	Host                string            `json:"host"`
	Path                string            `json:"path"`
	Headers             map[string]string `json:"headers"`
	AcceptProxyProtocol bool              `json:"acceptProxyProtocol"`
	HeartbeatPeriod     uint32            `json:"heartbeatPeriod"`
}

type xhttpHTTPUpgradeConfig struct {
	Host                string            `json:"host"`
	Path                string            `json:"path"`
	Headers             map[string]string `json:"headers"`
	AcceptProxyProtocol bool              `json:"acceptProxyProtocol"`
}

type xhttpMasquerade struct {
	Type        string            `json:"type"`
	Dir         string            `json:"dir"`
	Url         string            `json:"url"`
	RewriteHost bool              `json:"rewriteHost"`
	XForwarded  bool              `json:"xForwarded"`
	Insecure    bool              `json:"insecure"`
	Content     string            `json:"content"`
	Headers     map[string]string `json:"headers"`
	StatusCode  int32             `json:"statusCode"`
}

type xhttpHysteriaConfig struct {
	Version        int32           `json:"version"`
	Auth           string          `json:"auth"`
	UdpIdleTimeout int64           `json:"udpIdleTimeout"`
	Masquerade     xhttpMasquerade `json:"masquerade"`
}

type xhttpMasqueWarpConfig struct {
	PrivateKey string   `json:"privateKey"`
	PublicKey  string   `json:"publicKey"`
	Address    []string `json:"address"`
}

type xhttpMasqueConfig struct {
	Host    string                 `json:"host"`
	Path    string                 `json:"path"`
	User    string                 `json:"user"`
	Pass    string                 `json:"pass"`
	Headers map[string]string      `json:"headers"`
	Warp    *xhttpMasqueWarpConfig `json:"warp"`
	Xmux    xhttpXmuxConfig        `json:"xmux"`
}

type xhttpXDriveS3Config struct {
	Endpoint  string `json:"endpoint"`
	Region    string `json:"region"`
	Bucket    string `json:"bucket"`
	PathStyle *bool  `json:"pathStyle"`
}

type xhttpXDriveConfig struct {
	RemoteFolder      string               `json:"remoteFolder"`
	Service           string               `json:"service"`
	Secrets           []string             `json:"secrets"`
	SegmentBytes      uint32               `json:"segmentBytes"`
	FlushIntervalMs   uint32               `json:"flushIntervalMs"`
	PollIntervalMs    uint32               `json:"pollIntervalMs"`
	MaxPollIntervalMs uint32               `json:"maxPollIntervalMs"`
	SessionTTLSeconds uint32               `json:"sessionTtlSeconds"`
	Concurrency       uint32               `json:"concurrency"`
	EagerWindowMs     uint32               `json:"eagerWindowMs"`
	HoleTimeoutMs     uint32               `json:"holeTimeoutMs"`
	Template          json.RawMessage      `json:"template"`
	S3                *xhttpXDriveS3Config `json:"s3"`
	Xmux              xhttpXmuxConfig      `json:"xmux"`
}

type xhttpSocketConfig struct {
	Mark                  int32                       `json:"mark"`
	TFO                   interface{}                 `json:"tcpFastOpen"`
	TProxy                string                      `json:"tproxy"`
	AcceptProxyProtocol   bool                        `json:"acceptProxyProtocol"`
	DomainStrategy        string                      `json:"domainStrategy"`
	DialerProxy           string                      `json:"dialerProxy"`
	TCPKeepAliveInterval  int32                       `json:"tcpKeepAliveInterval"`
	TCPKeepAliveIdle      int32                       `json:"tcpKeepAliveIdle"`
	TCPCongestion         string                      `json:"tcpCongestion"`
	TCPWindowClamp        int32                       `json:"tcpWindowClamp"`
	TCPMaxSeg             int32                       `json:"tcpMaxSeg"`
	Penetrate             bool                        `json:"penetrate"`
	TCPUserTimeout        int32                       `json:"tcpUserTimeout"`
	V6only                bool                        `json:"v6only"`
	Interface             string                      `json:"interface"`
	TcpMptcp              bool                        `json:"tcpMptcp"`
	CustomSockopt         []*xhttpCustomSockoptConfig `json:"customSockopt"`
	AddressPortStrategy   string                      `json:"addressPortStrategy"`
	HappyEyeballsSettings *xhttpHappyEyeballsConfig   `json:"happyEyeballs"`
	TrustedXForwardedFor  []string                    `json:"trustedXForwardedFor"`
}

type xhttpMask struct {
	Type     string           `json:"type"`
	Settings *json.RawMessage `json:"settings"`
}

type xhttpFinalMask struct {
	Tcp        []xhttpMask            `json:"tcp"`
	Udp        []xhttpMask            `json:"udp"`
	QuicParams *xhttpQuicParamsConfig `json:"quicParams"`
}

type xhttpQuicParamsConfig struct {
	Congestion                    string `json:"congestion"`
	Debug                         bool   `json:"debug"`
	BbrProfile                    string `json:"bbrProfile"`
	BrutalUp                      string `json:"brutalUp"`
	BrutalDown                    string `json:"brutalDown"`
	BrutalDisableLossCompensation bool   `json:"brutalDisableLossCompensation"`
	InitStreamReceiveWindow       uint64 `json:"initStreamReceiveWindow"`
	MaxStreamReceiveWindow        uint64 `json:"maxStreamReceiveWindow"`
	InitConnectionReceiveWindow   uint64 `json:"initConnectionReceiveWindow"`
	MaxConnectionReceiveWindow    uint64 `json:"maxConnectionReceiveWindow"`
	MaxIdleTimeout                int64  `json:"maxIdleTimeout"`
	KeepAlivePeriod               int64  `json:"keepAlivePeriod"`
	DisablePathMTUDiscovery       bool   `json:"disablePathMTUDiscovery"`
	DisableChromeParrot           bool   `json:"disableChromeParrot"`
	DisableGSO                    bool   `json:"disableGSO"`
	MaxIncomingStreams            int64  `json:"maxIncomingStreams"`
	DisableStatelessReset         bool   `json:"disableStatelessReset"`
}

type xhttpStreamConfig struct {
	Address             *string                 `json:"address"`
	Port                uint16                  `json:"port"`
	Method              *string                 `json:"method"`
	Network             *string                 `json:"network"`
	Security            string                  `json:"security"`
	FinalMask           *xhttpFinalMask         `json:"finalmask"`
	TLSSettings         *xhttpTLSConfig         `json:"tlsSettings"`
	REALITYSettings     *xhttpREALITYConfig     `json:"realitySettings"`
	RAWSettings         *xhttpTCPConfig         `json:"rawSettings"`
	TCPSettings         *xhttpTCPConfig         `json:"tcpSettings"`
	XHTTPSettings       *xhttpExtraConfig       `json:"xhttpSettings"`
	SplitHTTPSettings   *xhttpExtraConfig       `json:"splithttpSettings"`
	KCPSettings         *xhttpKCPConfig         `json:"kcpSettings"`
	GRPCSettings        *xhttpGRPCConfig        `json:"grpcSettings"`
	WSSettings          *xhttpWSConfig          `json:"wsSettings"`
	HTTPUPGRADESettings *xhttpHTTPUpgradeConfig `json:"httpupgradeSettings"`
	HysteriaSettings    *xhttpHysteriaConfig    `json:"hysteriaSettings"`
	MASQUESettings      *xhttpMasqueConfig      `json:"masqueSettings"`
	XDRIVESettings      *xhttpXDriveConfig      `json:"xdriveSettings"`
	SocketSettings      *xhttpSocketConfig      `json:"sockopt"`
}
