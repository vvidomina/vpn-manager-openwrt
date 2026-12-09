package subscriptions

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Supported v1 protocols (decision D-04). No other scheme is accepted.
const (
	ProtocolVLESS  = "vless"
	ProtocolVMess  = "vmess"
	ProtocolTrojan = "trojan"
)

// Parsed entry field limits.
const (
	maxHostLength  = 253
	maxPathLength  = 512
	maxNameRunes   = 128
	maxAlpnLength  = 128
	maxParamLength = 2048
)

// ParseFeed decodes a subscription body and parses every entry. The returned
// servers are normalized but have no ID and no subscription ID yet. Rejected
// entries keep their 1-based feed position and a non-secret reason.
func ParseFeed(data []byte, now time.Time) ([]Server, []RejectedEntry) {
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
	return accepted, rejected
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
		if bytes.Contains(decoded, []byte("://")) {
			return decoded, true
		}
	}
	return nil, false
}

// ParseLine parses one VLESS, VMess or Trojan entry.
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
		"servicename": true, "alpn": true, "encryption": true, "headertype": true,
		"mode": true, "extra": true,
	}); err != nil {
		return Server{}, err
	}
	if enc := q.Get("encryption"); enc != "" && enc != "none" {
		return Server{}, reject("vless: unsupported encryption")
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
		if flow != "xtls-rprx-vision" {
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
	if transport == "grpc" && q.Get("servicename") == "" {
		return Server{}, reject("vless: grpc requires serviceName")
	}
	if transport == "xhttp" && q.Get("mode") != "" && q.Get("mode") != "auto" {
		return Server{}, reject("vless: unsupported xhttp mode")
	}
	path, hostHeader, err := transportFields(transport, q)
	if err != nil {
		return Server{}, err
	}

	sni := strings.TrimSpace(q.Get("sni"))
	if sni == "" {
		sni = host
	}
	srv := Server{
		Protocol:    ProtocolVLESS,
		Host:        host,
		Port:        port,
		Transport:   transport,
		Security:    security,
		SNI:         normalizeHost(sni),
		Fingerprint: sanitizeToken(q.Get("fp")),
		PublicKey:   q.Get("pbk"),
		ShortID:     q.Get("sid"),
		Flow:        flow,
		Path:        path,
		HostHeader:  normalizeHost(hostHeader),
		ServiceName: q.Get("servicename"),
		Alpn:        cleanAlpn(q.Get("alpn")),
		UUID:        strings.ToLower(id),
		Name:        entryName(name, host, port),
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
		"host": true, "servicename": true, "alpn": true, "headertype": true,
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
	if security == "none" && transport != "tcp" {
		return Server{}, reject("trojan: tls is required for ws or grpc")
	}
	if transport == "grpc" && q.Get("servicename") == "" {
		return Server{}, reject("trojan: grpc requires serviceName")
	}
	path, hostHeader, err := transportFields(transport, q)
	if err != nil {
		return Server{}, err
	}
	sni := strings.TrimSpace(q.Get("sni"))
	if sni == "" {
		sni = host
	}
	srv := Server{
		Protocol:    ProtocolTrojan,
		Host:        host,
		Port:        port,
		Transport:   transport,
		Security:    security,
		SNI:         normalizeHost(sni),
		Fingerprint: sanitizeToken(q.Get("fp")),
		Path:        path,
		HostHeader:  normalizeHost(hostHeader),
		ServiceName: q.Get("servicename"),
		Alpn:        cleanAlpn(q.Get("alpn")),
		Password:    u.User.Username(),
		Name:        entryName(name, host, port),
	}
	if err := validateServer(srv); err != nil {
		return Server{}, err
	}
	return srv, nil
}

// vmessDocument is the approved VMess share-link JSON body.
type vmessDocument struct {
	Version string     `json:"v"`
	Name    string     `json:"ps"`
	Address string     `json:"add"`
	Port    flexNumber `json:"port"`
	ID      string     `json:"id"`
	AlterID flexNumber `json:"aid"`
	Cipher  string     `json:"scy"`
	Network string     `json:"net"`
	Header  string     `json:"type"`
	Host    string     `json:"host"`
	Path    string     `json:"path"`
	TLS     string     `json:"tls"`
	SNI     string     `json:"sni"`
	Alpn    string     `json:"alpn"`
	FP      string     `json:"fp"`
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
	if err := dec.Decode(&doc); err != nil {
		return Server{}, reject("vmess: payload is not valid JSON")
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
	case "", "auto", "aes-128-gcm", "chacha20-poly1305", "none":
	default:
		return Server{}, reject("vmess: unsupported cipher")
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
	path, hostHeader, err := transportFields(transport, url.Values{
		"path": {doc.Path},
		"host": {doc.Host},
	})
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
	for key := range q {
		if !allowed[strings.ToLower(key)] {
			return reject("unsupported parameter: " + sanitizeToken(strings.ToLower(key)))
		}
	}
	for key, values := range q {
		for _, v := range values {
			if len(v) > maxParamLength {
				return reject("parameter is too long: " + sanitizeToken(strings.ToLower(key)))
			}
		}
	}
	return nil
}

func transportOf(raw, headerType string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "tcp":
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
	case "xhttp":
		return "xhttp", nil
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
	case "ws":
		path := q.Get("path")
		if strings.TrimSpace(path) == "" {
			path = "/"
		}
		if !strings.HasPrefix(path, "/") {
			return "", "", reject("ws path must start with /")
		}
		if len(path) > maxPathLength {
			return "", "", reject("ws path is too long")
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
	case "grpc":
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
	if s.Protocol != ProtocolVLESS && s.Protocol != ProtocolVMess && s.Protocol != ProtocolTrojan {
		return reject("unsupported protocol")
	}
	if s.UUID == "" && s.Password == "" {
		return reject("missing credentials")
	}
	switch s.Transport {
	case "tcp", "ws", "grpc", "xhttp":
	default:
		return reject("unsupported transport")
	}
	switch s.Security {
	case "none", "tls", "reality":
	default:
		return reject("unsupported security")
	}
	return nil
}

// canonicalKey is the normalized connection configuration used only for the
// exact manual-override comparison inside one update (document 13 section
// 3.1). Display name, order, timestamps, subscription and the access key are
// deliberately excluded.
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
		s.Path,
		s.HostHeader,
		s.ServiceName,
	}
	return strings.Join(parts, "\x00")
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
	return "unsupported entry"
}
