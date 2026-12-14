package subscriptions

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestParseHysteria2URI(t *testing.T) {
	pin := strings.Repeat("ab", 32)
	ech := "/g0ABAECAwQ="
	srv, err := ParseLine("hy2://user:pass@Example.NET:8443?sni=edge.example&ech=" + ech + "&pinSHA256=" + pin + "#Hy2")
	if err != nil {
		t.Fatalf("ParseLine: %v", err)
	}
	if srv.Protocol != ProtocolHysteria || srv.Transport != "hysteria" || srv.Security != "tls" {
		t.Fatalf("unexpected server: %+v", srv)
	}
	if srv.Host != "example.net" || srv.Port != 8443 || srv.HysteriaAuth != "user:pass" {
		t.Fatalf("unexpected hysteria fields: %+v", srv)
	}
	if srv.ECHConfigList != ech || srv.PinnedPeerCertSHA256 != pin {
		t.Fatalf("unexpected TLS extension fields: %+v", srv)
	}
	if srv.Alpn != "h3" {
		t.Fatalf("alpn = %q", srv.Alpn)
	}
}

func TestParseHysteria2DefaultPort(t *testing.T) {
	srv, err := ParseLine("hysteria2://secret@example.com#x")
	if err != nil {
		t.Fatalf("ParseLine: %v", err)
	}
	if srv.Port != 443 {
		t.Fatalf("port = %d", srv.Port)
	}
}

func TestParseHysteria2Rejections(t *testing.T) {
	cases := []struct {
		line string
		want string
	}{
		{"hysteria2://a@example.com:443,8443#x", "malformed URI"},
		{"hysteria2://a@example.com?insecure=1", "insecure=1"},
		{"hysteria2://a@example.com?obfs=salamander", "obfs is not supported"},
		{"hysteria2://a@example.com?obfs=gecko", "obfs is not supported"},
		{"hysteria2://a@example.com?ech=not-base64", "valid base64"},
		{"hysteria2://a@example.com?pinSHA256=abcd", "32-byte"},
		{"hysteria2://@example.com", "missing authentication"},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			_, err := ParseLine(tc.line)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestParseVLESSNewFields(t *testing.T) {
	key := base64.RawURLEncoding.EncodeToString(make([]byte, 1184))
	enc := "mlkem768x25519plus.native.1rtt." + key
	srv, err := ParseLine("vless://" + testUUID + "@example.com:443?type=tcp&security=reality&pbk=KEY&flow=xtls-rprx-vision-udp443&spx=%2Fcustom&encryption=" + enc + "#x")
	if err != nil {
		t.Fatalf("ParseLine: %v", err)
	}
	if srv.SpiderX != "/custom" || srv.Flow != "xtls-rprx-vision-udp443" || srv.Encryption != enc {
		t.Fatalf("fields lost: %+v", srv)
	}
	if srv.Alpn != "" {
		t.Fatalf("alpn = %q", srv.Alpn)
	}
}

func TestParseVLESSRejectsMalformedEncryption(t *testing.T) {
	for _, enc := range []string{"aes-128-gcm", "mlkem768x25519plus.native.1rtt", "mlkem768x25519plus.bad.1rtt.key"} {
		line := "vless://" + testUUID + "@example.com:443?security=tls&encryption=" + enc
		if _, err := ParseLine(line); err == nil {
			t.Fatalf("accepted encryption %q", enc)
		}
	}
}

func TestParseNewTransports(t *testing.T) {
	cases := []struct {
		line      string
		transport string
	}{
		{"vless://" + testUUID + "@example.com:443?type=httpupgrade&security=tls&path=%2Fup&host=edge.example", "httpupgrade"},
		{"vless://" + testUUID + "@example.com:443?type=kcp&security=tls&mtu=1200&tti=50&uplinkcapacity=5&downlinkcapacity=20&cwndmultiplier=1&maxsendingwindow=1200", "kcp"},
		{"vless://" + testUUID + "@example.com:443?type=grpc&security=tls&serviceName=svc&authority=auth.example&multimode=1", "grpc"},
	}
	for _, tc := range cases {
		srv, err := ParseLine(tc.line)
		if err != nil {
			t.Fatalf("%s: %v", tc.transport, err)
		}
		if srv.Transport != tc.transport {
			t.Fatalf("transport = %q", srv.Transport)
		}
		if tc.transport == "grpc" && (srv.GRPCAuthority != "auth.example" || !srv.GRPCMultiMode) {
			t.Fatalf("grpc fields lost: %+v", srv)
		}
		if tc.transport == "kcp" && srv.KCPMTU != 1200 {
			t.Fatalf("kcp fields lost: %+v", srv)
		}
	}
}

func TestParseVMessRejectsUnknownAndExperiments(t *testing.T) {
	base := `{"v":"2","add":"example.com","port":443,"id":"` + testUUID + `","net":"ws","tls":"tls"`
	for _, body := range []string{
		base + `,"unknown":"x"}`,
		base + `,"experiments":"bad"}`,
		base + `,"scy":"none"}`,
	} {
		if _, err := ParseLine("vmess://" + b64(body)); err == nil {
			t.Fatalf("accepted %s", body)
		}
	}
}

func TestParseJSONSingleOutbound(t *testing.T) {
	body := `{
		"protocol":"vless",
		"tag":"Node",
		"settings":{"vnext":[{"address":"a.example","port":443,"users":[{"id":"` + testUUID + `","encryption":"none","flow":"xtls-rprx-vision"}]}]},
		"streamSettings":{"network":"tcp","security":"tls","tlsSettings":{"serverName":"a.example","alpn":["h2"]}}
	}`
	servers, rejected, meta, err := ParseImport([]byte(body), time.Unix(1, 0))
	if err != nil {
		t.Fatalf("ParseImport: %v", err)
	}
	if len(servers) != 1 || len(rejected) != 0 || meta.Format != "xray-json-outbound" {
		t.Fatalf("result = %d/%d %+v", len(servers), len(rejected), meta)
	}
	if servers[0].Protocol != ProtocolVLESS || servers[0].SNI != "a.example" || servers[0].Alpn != "h2" {
		t.Fatalf("server = %+v", servers[0])
	}
}

func TestParseJSONFullConfigExpandsAndIgnoresSystemSections(t *testing.T) {
	body := `{
		"log":{"loglevel":"warning"},
		"inbounds":[{"port":1080,"protocol":"socks"}],
		"routing":{"rules":[]},
		"dns":{"servers":["1.1.1.1"]},
		"outbounds":[
			{"protocol":"freedom"},
			{"protocol":"vless","tag":"A","settings":{"vnext":[{"address":"a.example","port":443,"users":[{"id":"` + testUUID + `"},{"id":"` + testUUID + `"}]}]},"streamSettings":{"network":"ws","security":"tls","wsSettings":{"path":"/a"}}},
			{"protocol":"trojan","tag":"B","settings":{"servers":[{"address":"b.example","port":443,"password":"p1"},{"address":"c.example","port":443,"password":"p2"}]},"streamSettings":{"network":"tcp","security":"tls"}}
		]
	}`
	servers, rejected, meta, err := ParseImport([]byte(body), time.Unix(1, 0))
	if err != nil {
		t.Fatalf("ParseImport: %v", err)
	}
	if len(servers) != 4 || len(rejected) != 0 {
		t.Fatalf("servers/rejected = %d/%d (%+v)", len(servers), len(rejected), rejected)
	}
	if meta.Format != "xray-json-config" || meta.Candidates != 3 || meta.Expanded != 4 {
		t.Fatalf("meta = %+v", meta)
	}
	joined := strings.Join(meta.IgnoredSections, ",")
	for _, key := range []string{"log", "inbounds", "routing", "dns"} {
		if !strings.Contains(joined, key) {
			t.Fatalf("ignored sections = %v", meta.IgnoredSections)
		}
	}
	if servers[0].Name != "A #1" || servers[1].Name != "A #2" || servers[2].Name != "B #1" {
		t.Fatalf("deterministic names lost: %+v", servers)
	}
}

func TestParseJSONHysteriaOutbound(t *testing.T) {
	body := `{"protocol":"hysteria","tag":"H","settings":{"version":2,"address":"h.example","port":443},"streamSettings":{"network":"hysteria","security":"tls","tlsSettings":{"serverName":"h.example","alpn":["h3"]},"hysteriaSettings":{"version":2,"auth":"secret"}}}`
	servers, rejected, _, err := ParseImport([]byte(body), time.Unix(1, 0))
	if err != nil || len(servers) != 1 || len(rejected) != 0 {
		t.Fatalf("result = %v %d/%d", err, len(servers), len(rejected))
	}
	srv := servers[0]
	if srv.Protocol != ProtocolHysteria || srv.Transport != "hysteria" || srv.HysteriaAuth != "secret" {
		t.Fatalf("server = %+v", srv)
	}
}

func TestParseJSONRejectsConnectionAffectingFields(t *testing.T) {
	base := `{"protocol":"vless","settings":{"vnext":[{"address":"a.example","port":443,"users":[{"id":"` + testUUID + `"}]}]}`
	cases := []struct {
		body string
		want string
	}{
		{base + `,"proxySettings":{"tag":"x"}}`, "proxySettings"},
		{base + `,"sendThrough":"1.2.3.4"}`, "sendThrough"},
		{base + `,"mux":{"enabled":true}}`, "mux"},
		{base + `,"streamSettings":{"network":"tcp","sockopt":{"mark":1}}}`, "sockopt"},
		{base + `,"streamSettings":{"network":"ws","security":"tls","wsSettings":{"path":"/","headers":{"X-Test":"1"}}}}`, "Host header"},
	}
	for _, tc := range cases {
		_, rejected, _, err := ParseImport([]byte(tc.body), time.Unix(1, 0))
		if err != nil {
			t.Fatalf("ParseImport: %v", err)
		}
		if len(rejected) != 1 || !strings.Contains(rejected[0].Reason, tc.want) {
			t.Fatalf("rejected = %+v, want %q", rejected, tc.want)
		}
	}
}

func TestParseJSONRejectsDuplicateKeysAndDeepNesting(t *testing.T) {
	good := `{"protocol":"vless","protocol":"vmess"}`
	if _, _, _, err := ParseImport([]byte(good), time.Unix(1, 0)); err == nil {
		t.Fatal("duplicate key accepted")
	}
	deep := strings.Repeat("[", 40) + strings.Repeat("]", 40)
	if _, _, _, err := ParseImport([]byte(deep), time.Unix(1, 0)); err == nil {
		t.Fatal("deep nesting accepted")
	}
}

func TestParseJSONUnknownOutboundIsRejected(t *testing.T) {
	body := `{"outbounds":[{"protocol":"shadowsocks","settings":{"servers":[]}}]}`
	servers, rejected, _, err := ParseImport([]byte(body), time.Unix(1, 0))
	if err != nil {
		t.Fatalf("ParseImport: %v", err)
	}
	if len(servers) != 0 || len(rejected) != 1 || !strings.Contains(rejected[0].Reason, "unsupported outbound protocol") {
		t.Fatalf("result = %d/%+v", len(servers), rejected)
	}
}

func TestParseJSONRejectsMismatchedTransportBlocks(t *testing.T) {
	base := `{"protocol":"vless","settings":{"vnext":[{"address":"a.example","port":443,"users":[{"id":"` + testUUID + `"}]}]}`
	cases := []struct {
		body string
		want string
	}{
		{base + `,"streamSettings":{"network":"tcp","security":"none","tlsSettings":{"serverName":"a.example"}}}`, "tlsSettings requires"},
		{base + `,"streamSettings":{"network":"tcp","security":"tls","wsSettings":{"path":"/"}}}`, "wsSettings requires"},
		{base + `,"streamSettings":{"network":"tcp","security":"tls","tlsSettings":{"serverName":"a.example","echConfigList":"ZWNo"}}}`, "ech config"},
	}
	for _, tc := range cases {
		_, rejected, _, err := ParseImport([]byte(tc.body), time.Unix(1, 0))
		if err != nil {
			t.Fatalf("ParseImport: %v", err)
		}
		if len(rejected) != 1 || !strings.Contains(rejected[0].Reason, tc.want) {
			t.Fatalf("rejected = %+v, want %q", rejected, tc.want)
		}
	}
}

func xhttpSettingsBody(field string) string {
	return `{"protocol":"vless","settings":{"vnext":[{"address":"x.example","port":443,"users":[{"id":"` + testUUID + `"}]}]},"streamSettings":{"network":"xhttp","security":"tls","` + field + `":{"path":"/x","host":"edge.example","mode":"packet-up"}}}`
}

func TestParseJSONXHTTPSettingsAliases(t *testing.T) {
	for _, field := range []string{"xhttpSettings", "splithttpSettings"} {
		t.Run(field, func(t *testing.T) {
			servers, rejected, _, err := ParseImport([]byte(xhttpSettingsBody(field)), time.Unix(1, 0))
			if err != nil || len(servers) != 1 || len(rejected) != 0 {
				t.Fatalf("result = %v %d/%d", err, len(servers), len(rejected))
			}
			srv := servers[0]
			if srv.Transport != "xhttp" || srv.Path != "/x" || srv.HostHeader != "edge.example" || srv.XHTTPMode != "packet-up" {
				t.Fatalf("server = %+v", srv)
			}
		})
	}
}

func TestParseJSONRejectsConflictingXHTTPAliases(t *testing.T) {
	body := `{"protocol":"vless","settings":{"vnext":[{"address":"x.example","port":443,"users":[{"id":"` + testUUID + `"}]}]},"streamSettings":{"network":"xhttp","security":"tls","xhttpSettings":{"path":"/a"},"splithttpSettings":{"path":"/b"}}}`
	_, rejected, _, err := ParseImport([]byte(body), time.Unix(1, 0))
	if err != nil {
		t.Fatalf("ParseImport: %v", err)
	}
	if len(rejected) != 1 || !strings.Contains(rejected[0].Reason, "cannot be combined") {
		t.Fatalf("rejected = %+v", rejected)
	}
}
