package subscriptions

import (
	"encoding/json"
	"testing"
	"time"
)

func TestStoredServerRoundTripPreservesNewFields(t *testing.T) {
	now := time.Unix(1_800_000_000, 0).UTC()
	in := Server{
		ID: "srv_1", SubscriptionID: "sub_1", Protocol: ProtocolHysteria,
		Host: "h.example", Port: 443, Transport: "hysteria", Security: "tls",
		SNI: "h.example", Fingerprint: "chrome", Alpn: "h3",
		HysteriaAuth: "auth", ECHConfigList: "ZWNo", PinnedPeerCertSHA256: "abcdef",
		SpiderX: "/spx", GRPCAuthority: "auth.example", GRPCMultiMode: true,
		XHTTPMode: "stream-one", KCPMTU: 1200, KCPTTI: 50, KCPUplink: 5,
		KCPDownlink: 20, KCPCwnd: 1, KCPWindow: 1200, Encryption: "none",
		Name: "H", Order: 1, Enabled: true, Restricted: true,
		FirstSeen: now, LastSeen: now,
	}
	stored := toStored([]Server{in})[0]
	body, err := json.Marshal(stored)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var decoded storedServer
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	out := fromStored(decoded)
	if out.HysteriaAuth != in.HysteriaAuth || out.ECHConfigList != in.ECHConfigList ||
		out.PinnedPeerCertSHA256 != in.PinnedPeerCertSHA256 || out.SpiderX != in.SpiderX ||
		out.GRPCAuthority != in.GRPCAuthority || !out.GRPCMultiMode || out.XHTTPMode != in.XHTTPMode ||
		out.KCPMTU != in.KCPMTU || out.KCPWindow != in.KCPWindow || out.Encryption != in.Encryption {
		t.Fatalf("round trip lost fields: %+v", out)
	}
}

func TestLegacyStoredServerGetsSafeDefaults(t *testing.T) {
	var legacy storedServer
	if err := json.Unmarshal([]byte(`{"id":"srv_old","protocol":"vless","host":"a.example","port":443,"transport":"tcp","security":"tls"}`), &legacy); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	out := fromStored(legacy)
	if out.Protocol != ProtocolVLESS || out.HysteriaAuth != "" || out.ECHConfigList != "" ||
		out.KCPMTU != 0 || out.GRPCMultiMode {
		t.Fatalf("legacy defaults are wrong: %+v", out)
	}
}
