package subscriptions

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const testUUID = "b831381d-6324-4d53-ad4f-8cda48b30811"

func TestParseVLESSRealityVision(t *testing.T) {
	line := "vless://" + testUUID + "@Example.NET.:443?type=tcp&security=reality&pbk=PUBKEY&fp=chrome&sni=SNI.example&sid=ab12&flow=xtls-rprx-vision#Node%20A"
	srv, err := ParseLine(line)
	if err != nil {
		t.Fatalf("ParseLine: %v", err)
	}
	if srv.Protocol != ProtocolVLESS || srv.Host != "example.net" || srv.Port != 443 {
		t.Fatalf("unexpected server: %+v", srv)
	}
	if srv.Security != "reality" || srv.Transport != "tcp" || srv.Flow != "xtls-rprx-vision" {
		t.Fatalf("unexpected transport/security: %+v", srv)
	}
	if srv.SNI != "sni.example" || srv.PublicKey != "PUBKEY" || srv.ShortID != "ab12" {
		t.Fatalf("unexpected reality fields: %+v", srv)
	}
	if srv.Name != "Node A" {
		t.Fatalf("name = %q", srv.Name)
	}
	if srv.UUID != testUUID {
		t.Fatalf("uuid = %q", srv.UUID)
	}
}

func TestParseVLESSTransports(t *testing.T) {
	cases := []struct {
		name      string
		line      string
		transport string
		path      string
		service   string
	}{
		{
			name:      "ws tls",
			line:      "vless://" + testUUID + "@example.com:443?type=ws&security=tls&path=%2Fws&host=cdn.example.com&sni=example.com#ws",
			transport: "ws",
			path:      "/ws",
		},
		{
			name:      "grpc tls",
			line:      "vless://" + testUUID + "@example.com:443?type=grpc&security=tls&serviceName=grpcsvc&sni=example.com#grpc",
			transport: "grpc",
			service:   "grpcsvc",
		},
		{
			name:      "xhttp reality",
			line:      "vless://" + testUUID + "@example.com:443?type=xhttp&security=reality&pbk=KEY&path=%2Fx&mode=auto&sni=example.com#xhttp",
			transport: "xhttp",
			path:      "/x",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, err := ParseLine(tc.line)
			if err != nil {
				t.Fatalf("ParseLine: %v", err)
			}
			if srv.Transport != tc.transport {
				t.Fatalf("transport = %q", srv.Transport)
			}
			if tc.path != "" && srv.Path != tc.path {
				t.Fatalf("path = %q", srv.Path)
			}
			if tc.service != "" && srv.ServiceName != tc.service {
				t.Fatalf("service = %q", srv.ServiceName)
			}
		})
	}
}

func TestParseRejectsUnsupportedEntries(t *testing.T) {
	cases := []struct {
		name string
		line string
		want string
	}{
		{"scheme", "ss://YWVzOnBhc3M@example.com:8388#x", "unsupported scheme"},
		{"bad uuid", "vless://not-a-uuid@example.com:443?security=tls#x", "not a UUID"},
		{"unknown parameter", "vless://" + testUUID + "@example.com:443?security=tls&allowInsecure=1#x", "unsupported parameter"},
		{"reality ws", "vless://" + testUUID + "@example.com:443?type=ws&security=reality&pbk=K#x", "reality supports only"},
		{"flow ws", "vless://" + testUUID + "@example.com:443?type=ws&security=tls&flow=xtls-rprx-vision#x", "flow requires"},
		{"h2", "vless://" + testUUID + "@example.com:443?type=h2&security=tls#x", "unsupported transport"},
		{"trojan reality", "trojan://pass@example.com:443?security=reality#x", "reality is not supported"},
		{"trojan no password", "trojan://example.com:443?security=tls#x", "missing password"},
		{"vmess alterId", "vmess://" + b64(`{"v":"2","add":"example.com","port":"443","id":"`+testUUID+`","aid":"1","net":"ws","tls":"tls"}`), "alterId"},
		{"vmess base64", "vmess://not-base64!!", "not base64"},
		{"empty", "", "unsupported entry format"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseLine(tc.line)
			if err == nil {
				t.Fatalf("expected an error")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("reason = %q, want %q", err.Error(), tc.want)
			}
		})
	}
}

func TestParseTrojanKCPWithoutTLS(t *testing.T) {
	line := "trojan://pass@example.com:443?type=kcp&security=none&mtu=1200&maxsendingwindow=1200#kcp"
	srv, err := ParseLine(line)
	if err != nil {
		t.Fatalf("ParseLine: %v", err)
	}
	if srv.Transport != "kcp" || srv.Security != "none" || srv.KCPMTU != 1200 {
		t.Fatalf("unexpected kcp server: %+v", srv)
	}
}

func TestParseVMessGRPCUsesPathAsServiceName(t *testing.T) {
	body := `{"v":"2","ps":"gRPC","add":"example.com","port":443,"id":"` + testUUID + `","aid":0,"scy":"auto","net":"grpc","path":"vmgrpc","tls":"tls","sni":"example.com"}`
	srv, err := ParseLine("vmess://" + b64(body))
	if err != nil {
		t.Fatalf("ParseLine: %v", err)
	}
	if srv.Transport != "grpc" || srv.ServiceName != "vmgrpc" || srv.Path != "" {
		t.Fatalf("unexpected gRPC fields: %+v", srv)
	}
}

func TestParseVMessGRPCRejectsUnsupportedHost(t *testing.T) {
	body := `{"v":"2","add":"example.com","port":443,"id":"` + testUUID + `","net":"grpc","host":"cdn.example.com","path":"vmgrpc","tls":"tls"}`
	_, err := ParseLine("vmess://" + b64(body))
	if err == nil || !strings.Contains(err.Error(), "host is not supported for grpc") {
		t.Fatalf("error = %v", err)
	}
}

func TestParseVMess(t *testing.T) {
	body := `{"v":"2","ps":"Node B","add":"example.com","port":443,"id":"` + testUUID + `","aid":"0","scy":"auto","net":"ws","type":"none","host":"cdn.example.com","path":"/vm","tls":"tls","sni":"example.com"}`
	srv, err := ParseLine("vmess://" + b64(body))
	if err != nil {
		t.Fatalf("ParseLine: %v", err)
	}
	if srv.Protocol != ProtocolVMess || srv.Transport != "ws" || srv.Security != "tls" {
		t.Fatalf("unexpected server: %+v", srv)
	}
	if srv.Path != "/vm" || srv.HostHeader != "cdn.example.com" || srv.Name != "Node B" {
		t.Fatalf("unexpected fields: %+v", srv)
	}
}

func TestParseTrojan(t *testing.T) {
	srv, err := ParseLine("trojan://secret%20pass@example.com:8443?type=ws&security=tls&path=%2Ft&host=example.com&sni=example.com#T")
	if err != nil {
		t.Fatalf("ParseLine: %v", err)
	}
	if srv.Protocol != ProtocolTrojan || srv.Password != "secret pass" || srv.Port != 8443 {
		t.Fatalf("unexpected server: %+v", srv)
	}
	if srv.Transport != "ws" || srv.Path != "/t" {
		t.Fatalf("unexpected transport: %+v", srv)
	}
}

func TestParseFeedBase64AndPartialRejection(t *testing.T) {
	feed := strings.Join([]string{
		"vless://" + testUUID + "@a.example:443?security=tls#A",
		"ss://unsupported@b.example:8388#B",
		"trojan://pass@c.example:443?security=tls#C",
	}, "\n")
	accepted, rejected := ParseFeed([]byte(b64(feed)), time.Unix(0, 0))
	if len(accepted) != 2 {
		t.Fatalf("accepted = %d", len(accepted))
	}
	if len(rejected) != 1 || rejected[0].Index != 2 {
		t.Fatalf("rejected = %+v", rejected)
	}
	if !strings.Contains(rejected[0].Reason, "unsupported scheme") {
		t.Fatalf("reason = %q", rejected[0].Reason)
	}
}

func TestParseFeedEmpty(t *testing.T) {
	accepted, rejected := ParseFeed([]byte(" \n\n"), time.Now())
	if len(accepted) != 0 || len(rejected) != 0 {
		t.Fatalf("accepted=%d rejected=%d", len(accepted), len(rejected))
	}
}

func TestAssignIDsAreSetScoped(t *testing.T) {
	base := []Server{
		{Protocol: ProtocolVLESS, Host: "a.example", Port: 443, Transport: "tcp", Security: "tls", SNI: "a.example", UUID: testUUID},
		{Protocol: ProtocolTrojan, Host: "b.example", Port: 443, Transport: "tcp", Security: "tls", SNI: "b.example", Password: "p"},
	}
	first := AssignIDs(base, "g1")
	second := AssignIDs(base, "g1")
	for i := range first {
		if first[i].ID != second[i].ID {
			t.Fatalf("IDs are not deterministic within a set: %q vs %q", first[i].ID, second[i].ID)
		}
	}
	replaced := AssignIDs(base, "g2")
	if replaced[0].ID == first[0].ID {
		t.Fatalf("a replacement kept an old ID")
	}
	changed := []Server{base[0], base[1]}
	changed[0].Port = 8443
	third := AssignIDs(changed, "g1")
	if third[0].ID == first[0].ID {
		t.Fatalf("a changed configuration kept its ID")
	}
	if third[1].ID != first[1].ID {
		t.Fatalf("an unchanged configuration changed its ID")
	}
}

func TestMatchesConfigIgnoresNameAndCredentials(t *testing.T) {
	a := Server{Protocol: ProtocolVLESS, Host: "a.example", Port: 443, Transport: "tcp", Security: "tls", SNI: "a.example", UUID: testUUID, Name: "one"}
	b := a
	b.Name = "two"
	if !MatchesConfig(a, b) {
		t.Fatalf("name must not affect the comparison")
	}
	b = a
	b.UUID = "11111111-2222-3333-4444-555555555555"
	if !MatchesConfig(a, b) {
		t.Fatalf("a changed UUID must still match (credentials are excluded)")
	}
	b = a
	b.Password = "changed"
	if !MatchesConfig(a, b) {
		t.Fatalf("a changed password must still match (credentials are excluded)")
	}
	b = a
	b.HysteriaAuth = "changed"
	if !MatchesConfig(a, b) {
		t.Fatalf("a changed hysteria auth must still match (credentials are excluded)")
	}
	b = a
	b.ECHConfigList = "changed"
	if MatchesConfig(a, b) {
		t.Fatalf("a changed ECH config must not match")
	}
	b = a
	b.PinnedPeerCertSHA256 = "changed"
	if MatchesConfig(a, b) {
		t.Fatalf("a changed pinned cert must not match")
	}
	b = a
	b.XHTTPExtra = "{\"host\":\"x\"}"
	if MatchesConfig(a, b) {
		t.Fatalf("a changed xhttp extra must not match")
	}
	b = a
	b.Port = 8443
	if MatchesConfig(a, b) {
		t.Fatalf("a different port must not match")
	}
}

func TestDuplicateEntriesGetDistinctIDs(t *testing.T) {
	line := "vless://" + testUUID + "@a.example:443?security=tls#A"
	accepted, _ := ParseFeed([]byte(line+"\n"+line), time.Now())
	if len(accepted) != 2 {
		t.Fatalf("accepted = %d", len(accepted))
	}
	withIDs := AssignIDs(accepted, "g1")
	if withIDs[0].ID == withIDs[1].ID {
		t.Fatalf("duplicate entries share an ID")
	}
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func TestParseRejectsSilentlyIgnoredTransportFields(t *testing.T) {
	cases := []struct {
		name string
		line string
		want string
	}{
		{"spx without reality", "vless://" + testUUID + "@a.example:443?security=tls&spx=%2Fx#x", "spx is only valid"},
		{"alpn with reality", "vless://" + testUUID + "@a.example:443?security=reality&pbk=PUBKEY&alpn=h2#x", "alpn is not supported"},
		{"grpc fields on tcp", "vless://" + testUUID + "@a.example:443?security=tls&servicename=x#x", "gRPC parameters"},
		{"mode without xhttp", "vless://" + testUUID + "@a.example:443?security=tls&mode=auto#x", "only valid for xhttp"},
		{"trojan grpc fields on tcp", "trojan://pass@a.example:443?security=tls&authority=x#x", "gRPC parameters"},
		{"invalid ech", "hy2://pass@a.example:443?ech=ZWNo#x", "ech config"},
	}
	for _, tc := range cases {
		if _, err := ParseLine(tc.line); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestInt32RangeParsing(t *testing.T) {
	cases := []struct {
		name  string
		data  string
		left  int32
		right int32
	}{
		{"positive single string", `"7"`, 7, 7},
		{"negative single string", `"-7"`, -7, -7},
		{"positive range", `"1-2"`, 1, 2},
		{"negative lower positive upper", `"-5-10"`, -5, 10},
		{"two negative bounds", `"-1919--810"`, -1919, -810},
		{"positive lower negative upper", `"5--10"`, 5, -10},
		{"empty string", `""`, 0, 0},
		{"positive single number", `7`, 7, 7},
		{"negative single number", `-7`, -7, -7},
		{"int32 max boundary", `"2147483647"`, 2147483647, 2147483647},
		{"int32 min boundary", `"-2147483648"`, -2147483648, -2147483648},
		{"int32 boundary range", `"-2147483648-2147483647"`, -2147483648, 2147483647},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var r int32Range
			if err := json.Unmarshal([]byte(tc.data), &r); err != nil {
				t.Fatalf("UnmarshalJSON: %v", err)
			}
			if r.Left != tc.left || r.Right != tc.right {
				t.Fatalf("left/right = %d/%d, want %d/%d", r.Left, r.Right, tc.left, tc.right)
			}
			if r.From != tc.left || r.To != tc.right {
				// From/To are ordered by Xray semantics.
				if r.From > r.To {
					t.Fatalf("From/To not ordered: %d/%d", r.From, r.To)
				}
			}
			if r.From != minInt32(tc.left, tc.right) || r.To != maxInt32(tc.left, tc.right) {
				t.Fatalf("From/To = %d/%d, want %d/%d", r.From, r.To, minInt32(tc.left, tc.right), maxInt32(tc.left, tc.right))
			}
		})
	}
}

func minInt32(a, b int32) int32 {
	if a < b {
		return a
	}
	return b
}

func maxInt32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

func TestInt32RangeRejectsMalformedAndOverflow(t *testing.T) {
	cases := []string{
		`"1-2-3"`,
		`"1-"`,
		`"-5-"`,
		`"--"`,
		`"-"`,
		`"abc"`,
		`"1.5"`,
		`"2147483648"`,
		`"-2147483649"`,
		`"2147483648-1"`,
		`"1-2147483648"`,
		`true`,
	}
	for _, data := range cases {
		t.Run(data, func(t *testing.T) {
			var r int32Range
			if err := json.Unmarshal([]byte(data), &r); err == nil {
				t.Fatalf("expected rejection for %s, got %+v", data, r)
			}
		})
	}
}

func TestInt32RangeRegressionAuditCases(t *testing.T) {
	for _, data := range []string{`"-5-10"`, `"-1919--810"`} {
		t.Run(data, func(t *testing.T) {
			var r int32Range
			if err := json.Unmarshal([]byte(data), &r); err != nil {
				t.Fatalf("UnmarshalJSON: %v", err)
			}
		})
	}
}

func TestXHTTPLimitFallbackFieldNames(t *testing.T) {
	var v xhttpLimitFallback
	data := []byte(`{"AfterBytes":10,"BytesPerSec":20,"BurstBytesPerSec":30}`)
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("UnmarshalJSON: %v", err)
	}
	if v.AfterBytes != 10 || v.BytesPerSec != 20 || v.BurstBytesPerSec != 30 {
		t.Fatalf("fields = %+v", v)
	}

	// Xray uses standard Go decoding, whose field matching is case-insensitive,
	// so lowercase spellings are recognised and validated exactly like the
	// canonical capitalized names.
	var lower xhttpLimitFallback
	data = []byte(`{"afterBytes":10,"bytesPerSec":20,"burstBytesPerSec":30}`)
	if err := json.Unmarshal(data, &lower); err != nil {
		t.Fatalf("UnmarshalJSON: %v", err)
	}
	if lower.AfterBytes != 10 || lower.BytesPerSec != 20 || lower.BurstBytesPerSec != 30 {
		t.Fatalf("lowercase fields not populated: %+v", lower)
	}

	// Unknown fields are ignored, matching Xray's default decoder behaviour.
	var unknown xhttpLimitFallback
	if err := json.Unmarshal([]byte(`{"AfterBytes":1,"unexpected":2}`), &unknown); err != nil {
		t.Fatalf("unknown field rejected: %v", err)
	}
	if unknown.AfterBytes != 1 {
		t.Fatalf("fields = %+v", unknown)
	}

	// Omitted fields keep zero values.
	var omitted xhttpLimitFallback
	if err := json.Unmarshal([]byte(`{}`), &omitted); err != nil {
		t.Fatalf("UnmarshalJSON: %v", err)
	}
	if omitted.AfterBytes != 0 || omitted.BytesPerSec != 0 || omitted.BurstBytesPerSec != 0 {
		t.Fatalf("omitted fields not zero: %+v", omitted)
	}
}

func TestXHTTPLimitFallbackInvalidValues(t *testing.T) {
	cases := []string{
		`{"AfterBytes":-1}`,
		`{"BytesPerSec":"x"}`,
		`{"BurstBytesPerSec":true}`,
		`{"afterBytes":-1}`,
		`{"bytesPerSec":"x"}`,
		`{"burstBytesPerSec":true}`,
	}
	for _, data := range cases {
		t.Run(data, func(t *testing.T) {
			var v xhttpLimitFallback
			if err := json.Unmarshal([]byte(data), &v); err == nil {
				t.Fatalf("expected rejection for %s", data)
			}
		})
	}
}

func TestValidateXHTTPExtraLimitFallback(t *testing.T) {
	valid := `{"downloadSettings":{"network":"tcp","security":"reality","realitySettings":{"limitFallbackUpload":{"AfterBytes":1,"BytesPerSec":2,"BurstBytesPerSec":3},"limitFallbackDownload":{"AfterBytes":4,"BytesPerSec":5,"BurstBytesPerSec":6}}}}`
	if err := validateXHTTPExtra(valid); err != nil {
		t.Fatalf("valid XHTTP extra rejected: %v", err)
	}

	invalid := `{"downloadSettings":{"network":"tcp","security":"reality","realitySettings":{"limitFallbackUpload":{"BytesPerSec":"bad"}}}}`
	if err := validateXHTTPExtra(invalid); err == nil {
		t.Fatal("invalid LimitFallback accepted")
	}

	// Lowercase field names are recognised by Xray's case-insensitive decoder.
	validLower := `{"downloadSettings":{"network":"tcp","security":"reality","realitySettings":{"limitFallbackUpload":{"afterBytes":1,"bytesPerSec":2,"burstBytesPerSec":3}}}}`
	if err := validateXHTTPExtra(validLower); err != nil {
		t.Fatalf("valid lowercase LimitFallback rejected: %v", err)
	}
	invalidLower := `{"downloadSettings":{"network":"tcp","security":"reality","realitySettings":{"limitFallbackUpload":{"bytesPerSec":"bad"}}}}`
	if err := validateXHTTPExtra(invalidLower); err == nil {
		t.Fatal("invalid lowercase LimitFallback accepted")
	}
}
