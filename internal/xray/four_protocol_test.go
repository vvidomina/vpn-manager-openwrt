package xray

import (
	"encoding/json"
	"testing"
)

func specInput(spec ServerSpec) BuildInput {
	in := baseInput()
	in.Servers = []ServerSpec{spec}
	return in
}

func TestBuildHysteria2Outbound(t *testing.T) {
	cfg, err := NewCompiler().BuildConfig(specInput(ServerSpec{
		ID: "srv_hy", Protocol: "hysteria", Host: "h.example", Port: 443,
		Transport: "hysteria", Security: "tls", SNI: "h.example", ALPN: "h3",
		HysteriaAuth: "secret", ECHConfigList: "/g0ABAECAwQ=", PinnedPeerCertSHA256: "abababababababababababababababababababababababababababababababab",
		Enabled: true,
	}))
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	out := cfg.Outbounds[0]
	if out.Protocol != "hysteria" || out.Settings["version"] != 2 ||
		out.Settings["address"] != "h.example" || out.Settings["port"] != 443 {
		t.Fatalf("hysteria settings = %+v", out)
	}
	if out.StreamSettings.Network != "hysteria" || out.StreamSettings.Security != "tls" {
		t.Fatalf("stream = %+v", out.StreamSettings)
	}
	if out.StreamSettings.HysteriaSettings == nil || out.StreamSettings.HysteriaSettings.Version != 2 ||
		out.StreamSettings.HysteriaSettings.Auth != "secret" {
		t.Fatalf("hysteriaSettings = %+v", out.StreamSettings.HysteriaSettings)
	}
	tls := out.StreamSettings.TLSSettings
	if tls == nil || tls.ServerName != "h.example" || tls.ECHConfigList != "/g0ABAECAwQ=" ||
		tls.PinnedPeerCertSHA256 != "abababababababababababababababababababababababababababababababab" || len(tls.ALPN) != 1 || tls.ALPN[0] != "h3" {
		t.Fatalf("tlsSettings = %+v", tls)
	}
}

func TestBuildHysteria2RejectsMissingAuthAndTransport(t *testing.T) {
	for _, spec := range []ServerSpec{
		{ID: "a", Protocol: "hysteria", Host: "h.example", Port: 443, Transport: "hysteria", Security: "tls", Enabled: true},
		{ID: "b", Protocol: "hysteria", Host: "h.example", Port: 443, Transport: "tcp", Security: "tls", HysteriaAuth: "a", Enabled: true},
		{ID: "c", Protocol: "vless", Host: "h.example", Port: 443, Transport: "hysteria", Security: "tls", UUID: "11111111-1111-1111-1111-111111111111", Enabled: true},
	} {
		if _, err := NewCompiler().BuildConfig(specInput(spec)); err == nil {
			t.Fatalf("accepted invalid hysteria spec %+v", spec)
		}
	}
}

func TestBuildVLESSNewFields(t *testing.T) {
	cfg, err := NewCompiler().BuildConfig(specInput(ServerSpec{
		ID: "srv_v", Protocol: "vless", Host: "v.example", Port: 443,
		Transport: "grpc", Security: "tls", SNI: "v.example", ALPN: "h2",
		ServiceName: "svc", GRPCAuthority: "auth.example", GRPCMultiMode: true,
		UUID: "11111111-1111-1111-1111-111111111111", Encryption: "none",
		SpiderX: "/custom", ECHConfigList: "/g0ABAECAwQ=", PinnedPeerCertSHA256: "abababababababababababababababababababababababababababababababab", Enabled: true,
	}))
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	stream := cfg.Outbounds[0].StreamSettings
	if stream.GRPCSettings == nil || stream.GRPCSettings.Authority != "auth.example" || !stream.GRPCSettings.MultiMode {
		t.Fatalf("grpc settings lost: %+v", stream.GRPCSettings)
	}
	if stream.TLSSettings.ECHConfigList != "/g0ABAECAwQ=" || stream.TLSSettings.PinnedPeerCertSHA256 != "abababababababababababababababababababababababababababababababab" {
		t.Fatalf("tls extensions lost: %+v", stream.TLSSettings)
	}
}

func TestBuildVLESSRealityKeepsSpiderX(t *testing.T) {
	cfg, err := NewCompiler().BuildConfig(specInput(ServerSpec{
		ID: "srv_r", Protocol: "vless", Host: "r.example", Port: 443,
		Transport: "tcp", Security: "reality", SNI: "r.example", PublicKey: "pub",
		ShortID: "ab", SpiderX: "/spx", Flow: "xtls-rprx-vision-udp443",
		UUID: "11111111-1111-1111-1111-111111111111", Encryption: "none", Enabled: true,
	}))
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	if got := cfg.Outbounds[0].StreamSettings.RealitySettings.SpiderX; got != "/spx" {
		t.Fatalf("spiderX = %q", got)
	}
}

func TestBuildNewTransports(t *testing.T) {
	cases := []ServerSpec{
		{ID: "srv_hu", Protocol: "vless", Host: "hu.example", Port: 443, Transport: "httpupgrade", Security: "tls", Path: "/up", HostHeader: "cdn.example", UUID: "11111111-1111-1111-1111-111111111111", Enabled: true},
		{ID: "srv_k", Protocol: "vless", Host: "k.example", Port: 443, Transport: "kcp", Security: "tls", KCPMTU: 1200, KCPTTI: 50, KCPUplink: 5, KCPDownlink: 20, KCPCwnd: 1, KCPWindow: 1200, UUID: "11111111-1111-1111-1111-111111111111", Enabled: true},
		{ID: "srv_x", Protocol: "vless", Host: "x.example", Port: 443, Transport: "xhttp", Security: "tls", Path: "/x", HostHeader: "x.example", XHTTPMode: "stream-one", UUID: "11111111-1111-1111-1111-111111111111", Enabled: true},
	}
	for _, spec := range cases {
		cfg, err := NewCompiler().BuildConfig(specInput(spec))
		if err != nil {
			t.Fatalf("%s: %v", spec.Transport, err)
		}
		stream := cfg.Outbounds[0].StreamSettings
		switch spec.Transport {
		case "httpupgrade":
			if stream.HTTPUpgradeSettings == nil || stream.HTTPUpgradeSettings.Path != "/up" || stream.HTTPUpgradeSettings.Host != "cdn.example" {
				t.Fatalf("httpupgrade = %+v", stream.HTTPUpgradeSettings)
			}
		case "kcp":
			if stream.KCPSettings == nil || stream.KCPSettings.MTU != 1200 || stream.KCPSettings.MaxSendingWindow != 1200 {
				t.Fatalf("kcp = %+v", stream.KCPSettings)
			}
		case "xhttp":
			if stream.XHTTPSettings == nil || stream.XHTTPSettings.Mode != "stream-one" {
				t.Fatalf("xhttp = %+v", stream.XHTTPSettings)
			}
		}
	}
}

func TestBuildRejectsInvalidCombinations(t *testing.T) {
	cases := []ServerSpec{
		{ID: "a", Protocol: "vless", Host: "a.example", Port: 443, Transport: "ws", Security: "reality", PublicKey: "p", UUID: "11111111-1111-1111-1111-111111111111", Enabled: true},
		{ID: "b", Protocol: "vless", Host: "a.example", Port: 443, Transport: "kcp", Security: "reality", PublicKey: "p", UUID: "11111111-1111-1111-1111-111111111111", Enabled: true},
		{ID: "c", Protocol: "vmess", Host: "a.example", Port: 443, Transport: "ws", Security: "tls", UUID: "11111111-1111-1111-1111-111111111111", Encryption: "none", Enabled: true},
	}
	for _, spec := range cases {
		if _, err := NewCompiler().BuildConfig(specInput(spec)); err == nil {
			t.Fatalf("accepted invalid spec %+v", spec)
		}
	}
}

func TestGeneratedHysteriaJSONHasDualLevel(t *testing.T) {
	cfg, err := NewCompiler().BuildConfig(specInput(ServerSpec{
		ID: "srv_hy", Protocol: "hysteria", Host: "h.example", Port: 443,
		Transport: "hysteria", Security: "tls", SNI: "h.example", ALPN: "h3", HysteriaAuth: "secret", Enabled: true,
	}))
	if err != nil {
		t.Fatalf("BuildConfig: %v", err)
	}
	body, err := cfg.Marshal()
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	outbounds, _ := doc["outbounds"].([]any)
	if len(outbounds) == 0 {
		t.Fatal("no outbounds")
	}
	first, _ := outbounds[0].(map[string]any)
	if first["protocol"] != "hysteria" {
		t.Fatalf("protocol = %v", first["protocol"])
	}
	stream, _ := first["streamSettings"].(map[string]any)
	if stream["network"] != "hysteria" || stream["security"] != "tls" {
		t.Fatalf("stream = %v", stream)
	}
	if _, ok := stream["hysteriaSettings"]; !ok {
		t.Fatal("hysteriaSettings missing")
	}
}
