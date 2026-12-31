package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/subscriptions"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

type fixture struct {
	ID             string                   `json:"id"`
	Protocol       string                   `json:"protocol"`
	Input          string                   `json:"input"`
	Doc            json.RawMessage          `json:"doc"`
	Raw            string                   `json:"raw"`
	RawHex         string                   `json:"raw_hex"`
	Deep           bool                     `json:"deep"`
	Oversize       bool                     `json:"oversize"`
	Reason         string                   `json:"reason"`
	ErrorContains  string                   `json:"error_contains"`
	AllowRejected  int                      `json:"allow_rejected"`
	IgnoredSection []string                 `json:"ignored_sections"`
	Expect         []map[string]interface{} `json:"expect"`
	ExtraOutbound  map[string]interface{}   `json:"extra_outbound"`
	ExtraStream    map[string]interface{}   `json:"extra_stream"`
}

type corpus struct {
	Version        int       `json:"version"`
	ValidURI       []fixture `json:"valid_uri"`
	InvalidURI     []fixture `json:"invalid_uri"`
	ValidJSON      []fixture `json:"valid_json"`
	InvalidJSON    []fixture `json:"invalid_json"`
	URLJSONFixture string    `json:"url_json_fixture"`
}

type result struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Servers  int    `json:"servers"`
	Rejected int    `json:"rejected"`
	Config   string `json:"config,omitempty"`
	SHA256   string `json:"sha256,omitempty"`
	Status   string `json:"status"`
}

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: verify <fixtures.json> <output-dir>")
		os.Exit(2)
	}
	body, err := os.ReadFile(os.Args[1])
	check(err)
	var c corpus
	check(json.Unmarshal(body, &c))
	out := os.Args[2]
	check(os.MkdirAll(out, 0o755))

	var results []result
	for _, f := range c.ValidURI {
		servers, rejected, meta, err := subscriptions.ParseImport([]byte(f.Input), fixedTime())
		checkf(err == nil, "%s parse: %v", f.ID, err)
		checkf(len(servers) == len(f.Expect), "%s accepted=%d expected=%d", f.ID, len(servers), len(f.Expect))
		checkf(len(rejected) == 0, "%s unexpected rejections: %+v", f.ID, rejected)
		checkf(meta.Format == "uri", "%s format=%q", f.ID, meta.Format)
		compareServers(f.ID, servers, f.Expect)
		r := compileAndWrite(f.ID, servers, out)
		results = append(results, r)
	}
	for _, f := range c.InvalidURI {
		servers, rejected, _, err := subscriptions.ParseImport([]byte(f.Input), fixedTime())
		checkf(err == nil, "%s unexpected document error: %v", f.ID, err)
		checkf(len(servers) == 0 && len(rejected) == 1, "%s accepted=%d rejected=%d", f.ID, len(servers), len(rejected))
		checkf(strings.Contains(rejected[0].Reason, f.Reason), "%s reason=%q want %q", f.ID, rejected[0].Reason, f.Reason)
		results = append(results, result{ID: f.ID, Kind: "invalid-uri", Rejected: 1, Status: "REJECTED"})
	}
	for _, f := range c.ValidJSON {
		raw := fixtureBytes(f)
		servers, rejected, meta, err := subscriptions.ParseImport(raw, fixedTime())
		checkf(err == nil, "%s parse: %v", f.ID, err)
		checkf(len(servers) == len(f.Expect), "%s accepted=%d expected=%d rejected=%+v", f.ID, len(servers), len(f.Expect), rejected)
		checkf(len(rejected) == f.AllowRejected, "%s rejected=%d expected=%d", f.ID, len(rejected), f.AllowRejected)
		checkf(strings.HasPrefix(meta.Format, "xray-json"), "%s format=%q", f.ID, meta.Format)
		for _, section := range f.IgnoredSection {
			if !contains(meta.IgnoredSections, section) {
				checkf(false, "%s ignored section %q missing from %v", f.ID, section, meta.IgnoredSections)
			}
		}
		compareServers(f.ID, servers, f.Expect)
		r := compileAndWrite(f.ID, servers, out)
		r.Rejected = len(rejected)
		results = append(results, r)
	}
	for _, f := range c.InvalidJSON {
		raw := fixtureBytes(f)
		servers, rejected, _, err := subscriptions.ParseImport(raw, fixedTime())
		if f.AllowRejected > 0 || len(f.Expect) > 0 {
			checkf(err == nil, "%s unexpected document error: %v", f.ID, err)
			checkf(len(servers) == len(f.Expect), "%s accepted=%d expected=%d", f.ID, len(servers), len(f.Expect))
			checkf(len(rejected) == f.AllowRejected, "%s rejected=%d expected=%d", f.ID, len(rejected), f.AllowRejected)
			compareServers(f.ID, servers, f.Expect)
			results = append(results, result{ID: f.ID, Kind: "partial-json", Servers: len(servers),
				Rejected: len(rejected), Status: "PARTIAL"})
			continue
		}
		want := f.ErrorContains
		if want == "" {
			want = f.Reason
		}
		if err != nil {
			checkf(strings.Contains(err.Error(), want), "%s error=%q want %q", f.ID, err.Error(), want)
		} else {
			checkf(len(servers) == 0 && len(rejected) > 0, "%s accepted invalid JSON with %d servers", f.ID, len(servers))
			checkf(strings.Contains(rejected[0].Reason, want), "%s reason=%q want %q", f.ID, rejected[0].Reason, want)
		}
		results = append(results, result{ID: f.ID, Kind: "invalid-json", Rejected: len(rejected), Status: "REJECTED"})
	}

	sort.Slice(results, func(i, j int) bool { return results[i].ID < results[j].ID })
	manifest, _ := json.MarshalIndent(results, "", "  ")
	check(os.WriteFile(filepath.Join(out, "results.json"), append(manifest, '\n'), 0o644))
	fmt.Printf("fixtures PASS: valid_uri=%d invalid_uri=%d valid_json=%d invalid_json=%d configs=%d\n",
		len(c.ValidURI), len(c.InvalidURI), len(c.ValidJSON), len(c.InvalidJSON), countConfigs(results))
}

func countConfigs(rs []result) int {
	n := 0
	for _, r := range rs {
		if r.Config != "" {
			n++
		}
	}
	return n
}

func fixtureBytes(f fixture) []byte {
	if f.Deep {
		return []byte(strings.Repeat("[", 40) + strings.Repeat("]", 40))
	}
	if f.Oversize {
		return []byte(`{"protocol":"vless","settings":{"vnext":[]},"padding":"` +
			strings.Repeat("a", subscriptionsLimit()) + `"}`)
	}
	if f.RawHex != "" {
		b, err := hex.DecodeString(f.RawHex)
		check(err)
		return b
	}
	if f.Raw != "" {
		return []byte(f.Raw)
	}
	if len(f.Doc) == 0 {
		panic(f.ID + ": no document")
	}
	return []byte(f.Doc)
}

func subscriptionsLimit() int {
	// One byte over the documented 1 MiB import limit, before JSON syntax.
	return (1 << 20) + 1
}

func compareServers(id string, got []subscriptions.Server, expect []map[string]interface{}) {
	for i, want := range expect {
		srv := got[i]
		for key, value := range want {
			actual := field(srv, key)
			if fmt.Sprint(actual) != fmt.Sprint(value) {
				checkf(false, "%s server %d field %s = %v, want %v", id, i+1, key, actual, value)
			}
		}
	}
}

func field(s subscriptions.Server, key string) interface{} {
	switch key {
	case "protocol":
		return s.Protocol
	case "host":
		return s.Host
	case "port":
		return s.Port
	case "transport":
		return s.Transport
	case "security":
		return s.Security
	case "sni":
		return s.SNI
	case "fingerprint":
		return s.Fingerprint
	case "public_key":
		return s.PublicKey
	case "short_id":
		return s.ShortID
	case "spider_x":
		return s.SpiderX
	case "flow":
		return s.Flow
	case "path":
		return s.Path
	case "host_header":
		return s.HostHeader
	case "service_name":
		return s.ServiceName
	case "grpc_authority":
		return s.GRPCAuthority
	case "grpc_multi_mode":
		return s.GRPCMultiMode
	case "xhttp_mode":
		return s.XHTTPMode
	case "alpn":
		return s.Alpn
	case "kcp_mtu":
		return s.KCPMTU
	case "kcp_tti":
		return s.KCPTTI
	case "kcp_uplink_capacity":
		return s.KCPUplink
	case "kcp_downlink_capacity":
		return s.KCPDownlink
	case "kcp_cwnd_multiplier":
		return s.KCPCwnd
	case "kcp_max_sending_window":
		return s.KCPWindow
	case "name":
		return s.Name
	case "uuid":
		return s.UUID
	case "password":
		return s.Password
	case "encryption":
		return s.Encryption
	case "hysteria_auth":
		return s.HysteriaAuth
	case "ech_config_list":
		return s.ECHConfigList
	case "pinned_peer_cert_sha256":
		return s.PinnedPeerCertSHA256
	case "has_credentials":
		return s.UUID != "" || s.Password != "" || s.HysteriaAuth != ""
	default:
		return "<unknown:" + key + ">"
	}
}

func compileAndWrite(id string, servers []subscriptions.Server, dir string) result {
	assigned := subscriptions.AssignIDs(servers, "task138-"+id)
	specs := make([]xray.ServerSpec, 0, len(assigned))
	for _, s := range assigned {
		specs = append(specs, xray.ServerSpec{
			ID: s.ID, Protocol: s.Protocol, Host: s.Host, Port: s.Port,
			Transport: s.Transport, Security: s.Security, SNI: s.SNI,
			Fingerprint: s.Fingerprint, PublicKey: s.PublicKey, ShortID: s.ShortID,
			SpiderX: s.SpiderX, Flow: s.Flow, Path: s.Path, HostHeader: s.HostHeader,
			ServiceName: s.ServiceName, GRPCAuthority: s.GRPCAuthority,
			GRPCMultiMode: s.GRPCMultiMode, XHTTPMode: s.XHTTPMode, XHTTPExtra: s.XHTTPExtra, ALPN: s.Alpn,
			KCPMTU: s.KCPMTU, KCPTTI: s.KCPTTI, KCPUplink: s.KCPUplink,
			KCPDownlink: s.KCPDownlink, KCPCwnd: s.KCPCwnd, KCPWindow: s.KCPWindow,
			UUID: s.UUID, Password: s.Password, Encryption: s.Encryption,
			HysteriaAuth: s.HysteriaAuth, ECHConfigList: s.ECHConfigList,
			PinnedPeerCertSHA256: s.PinnedPeerCertSHA256, Enabled: true,
		})
	}
	in := xray.BuildInput{
		Servers: specs, Strategy: "random", DirectOnFailure: true,
		APIListen: xray.DefaultAPIListen,
		Ruleset: profiles.Ruleset{
			ProfileID: "prf_default", Mode: profiles.ModeGlobalProxy,
			DomainStrategy: profiles.StrategyIPIfNonMac, DefaultAction: profiles.ActionProxy,
		},
	}
	cfg, err := xray.NewCompiler().BuildConfig(in)
	checkf(err == nil, "%s compile: %v", id, err)
	for i, spec := range specs {
		checkOutbound(id, cfg.Outbounds[i], spec)
	}
	if len(cfg.Outbounds) != len(specs)+2 {
		checkf(false, "%s outbound count=%d", id, len(cfg.Outbounds))
	}
	if cfg.Routing.Balancers[0].FallbackTag != xray.DirectTag {
		checkf(false, "%s fallback=%q", id, cfg.Routing.Balancers[0].FallbackTag)
	}
	body, err := cfg.Marshal()
	checkf(err == nil, "%s marshal: %v", id, err)
	path := filepath.Join(dir, id+".json")
	check(os.WriteFile(path, body, 0o644))
	sum := sha256.Sum256(body)
	sha := hex.EncodeToString(sum[:])
	return result{ID: id, Kind: "valid", Servers: len(specs), Config: path, SHA256: sha, Status: "PASS"}
}

func checkOutbound(fixtureID string, out xray.Outbound, s xray.ServerSpec) {
	if out.Tag != xray.ServerTag(s.ID) {
		checkf(false, "%s tag=%q want %q", fixtureID, out.Tag, xray.ServerTag(s.ID))
	}
	if out.StreamSettings == nil {
		checkf(false, "%s streamSettings missing", fixtureID)
	}
	st := out.StreamSettings
	if st.Network != xrayNetwork(s.Transport) || st.Security != xraySecurity(s.Security) {
		checkf(false, "%s stream=%s/%s want %s/%s", fixtureID, st.Network, st.Security,
			xrayNetwork(s.Transport), xraySecurity(s.Security))
	}
	switch s.Protocol {
	case "vless":
		checkf(out.Protocol == "vless", "%s protocol=%q", fixtureID, out.Protocol)
		vnext := out.Settings["vnext"].([]any)
		endpoint := vnext[0].(map[string]any)
		checkf(endpoint["address"] == s.Host && endpoint["port"] == s.Port, "%s endpoint=%v", fixtureID, endpoint)
		user := endpoint["users"].([]any)[0].(map[string]any)
		checkf(user["id"] == s.UUID, "%s vless id lost", fixtureID)
		checkf(user["encryption"] == first(s.Encryption, "none"), "%s encryption=%v", fixtureID, user["encryption"])
		if s.Flow != "" {
			checkf(user["flow"] == s.Flow, "%s flow=%v", fixtureID, user["flow"])
		}
	case "vmess":
		checkf(out.Protocol == "vmess", "%s protocol=%q", fixtureID, out.Protocol)
		vnext := out.Settings["vnext"].([]any)
		endpoint := vnext[0].(map[string]any)
		user := endpoint["users"].([]any)[0].(map[string]any)
		checkf(user["id"] == s.UUID && user["alterId"] == 0, "%s vmess user=%v", fixtureID, user)
		checkf(user["security"] == first(s.Encryption, "auto"), "%s vmess security=%v", fixtureID, user["security"])
	case "trojan":
		checkf(out.Protocol == "trojan", "%s protocol=%q", fixtureID, out.Protocol)
		server := out.Settings["servers"].([]any)[0].(map[string]any)
		checkf(server["address"] == s.Host && server["port"] == s.Port && server["password"] == s.Password,
			"%s trojan server=%v", fixtureID, server)
	case "hysteria":
		checkf(out.Protocol == "hysteria", "%s protocol=%q", fixtureID, out.Protocol)
		checkf(out.Settings["version"] == 2 && out.Settings["address"] == s.Host && out.Settings["port"] == s.Port,
			"%s hysteria settings=%v", fixtureID, out.Settings)
		if st.HysteriaSettings == nil || st.HysteriaSettings.Version != 2 || st.HysteriaSettings.Auth != s.HysteriaAuth {
			checkf(false, "%s hysteriaSettings=%+v", fixtureID, st.HysteriaSettings)
		}
	default:
		checkf(false, "%s unsupported protocol %q", fixtureID, s.Protocol)
	}
	if s.Security == "tls" {
		if st.TLSSettings == nil {
			checkf(false, "%s tlsSettings missing", fixtureID)
		}
		if st.TLSSettings.ServerName != s.SNI || st.TLSSettings.Fingerprint != s.Fingerprint ||
			strings.Join(st.TLSSettings.ALPN, ",") != s.ALPN ||
			st.TLSSettings.ECHConfigList != s.ECHConfigList ||
			st.TLSSettings.PinnedPeerCertSHA256 != s.PinnedPeerCertSHA256 {
			checkf(false, "%s tlsSettings=%+v", fixtureID, st.TLSSettings)
		}
	}
	if s.Security == "reality" {
		if st.RealitySettings == nil || st.RealitySettings.ServerName != s.SNI ||
			st.RealitySettings.Fingerprint != s.Fingerprint ||
			st.RealitySettings.PublicKey != s.PublicKey || st.RealitySettings.ShortID != s.ShortID ||
			st.RealitySettings.SpiderX != first(s.SpiderX, "/") {
			checkf(false, "%s realitySettings=%+v", fixtureID, st.RealitySettings)
		}
	}
	switch s.Transport {
	case "ws":
		if st.WSSettings == nil || st.WSSettings.Path != first(s.Path, "/") ||
			st.WSSettings.Headers["Host"] != s.HostHeader {
			checkf(false, "%s wsSettings=%+v", fixtureID, st.WSSettings)
		}
	case "grpc":
		if st.GRPCSettings == nil || st.GRPCSettings.ServiceName != s.ServiceName ||
			st.GRPCSettings.Authority != s.GRPCAuthority || st.GRPCSettings.MultiMode != s.GRPCMultiMode {
			checkf(false, "%s grpcSettings=%+v", fixtureID, st.GRPCSettings)
		}
	case "xhttp":
		if st.XHTTPSettings == nil || st.XHTTPSettings.Path != first(s.Path, "/") ||
			st.XHTTPSettings.Host != s.HostHeader || st.XHTTPSettings.Mode != s.XHTTPMode {
			checkf(false, "%s xhttpSettings=%+v", fixtureID, st.XHTTPSettings)
		}
		if strings.TrimSpace(s.XHTTPExtra) != "" {
			if string(st.XHTTPSettings.Extra) != strings.TrimSpace(s.XHTTPExtra) {
				checkf(false, "%s xhttp extra=%s want %s", fixtureID, string(st.XHTTPSettings.Extra), s.XHTTPExtra)
			}
		}
	case "httpupgrade":
		if st.HTTPUpgradeSettings == nil || st.HTTPUpgradeSettings.Path != first(s.Path, "/") ||
			st.HTTPUpgradeSettings.Host != s.HostHeader {
			checkf(false, "%s httpupgradeSettings=%+v", fixtureID, st.HTTPUpgradeSettings)
		}
	case "kcp":
		if st.KCPSettings == nil || st.KCPSettings.MTU != s.KCPMTU || st.KCPSettings.TTI != s.KCPTTI ||
			st.KCPSettings.UplinkCapacity != s.KCPUplink || st.KCPSettings.DownlinkCapacity != s.KCPDownlink ||
			st.KCPSettings.CwndMultiplier != s.KCPCwnd || st.KCPSettings.MaxSendingWindow != s.KCPWindow {
			checkf(false, "%s kcpSettings=%+v", fixtureID, st.KCPSettings)
		}
	}
}

func xrayNetwork(v string) string {
	switch v {
	case "", "tcp":
		return "tcp"
	case "ws", "grpc", "xhttp", "httpupgrade", "kcp", "hysteria":
		return v
	default:
		return v
	}
}

func xraySecurity(v string) string {
	if v == "" {
		return "none"
	}
	return v
}

func first(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func fixedTime() (t time.Time) {
	return time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func checkf(ok bool, format string, args ...interface{}) {
	if !ok {
		fmt.Fprintf(os.Stderr, "FAIL: "+format+"\n", args...)
		os.Exit(1)
	}
}
