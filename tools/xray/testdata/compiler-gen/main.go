// Command compiler-gen writes the four-protocol Phase 4 configurations that
// the real compiler produces for the Task 78/Task 134 loopback fixtures. The output is
// production-shaped (no inbound, no test-only settings); the harness adds a
// loopback SOCKS inbound and certificate trust for its transfer checks.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

const testUUID = "4656790c-24ca-4b48-bd3f-371630deae51"

func scenarios() map[string]xray.BuildInput {
	ruleset, _ := profiles.Profile{
		ID:             "prf_default",
		Name:           "Default",
		Mode:           profiles.ModeGlobalProxy,
		DefaultAction:  profiles.ActionProxy,
		DomainStrategy: profiles.StrategyIPIfNonMac,
	}.Compile()
	base := xray.BuildInput{
		Strategy:        "random",
		DirectOnFailure: true,
		Ruleset:         ruleset,
		APIListen:       "127.0.0.1:18086",
	}
	withServers := func(servers ...xray.ServerSpec) xray.BuildInput {
		in := base
		in.Servers = servers
		return in
	}
	return map[string]xray.BuildInput{
		"vless-reality-tcp-vision": withServers(xray.ServerSpec{
			ID: "srv_reality", Protocol: "vless", Host: "127.0.0.1", Port: 18444,
			Transport: "tcp", Security: "reality", SNI: "localhost", Fingerprint: "chrome",
			PublicKey: "-RoTddhU0N0htt8cs96pHQl_fMSZB6UYYQll9suj8is",
			ShortID:   "08bb469c3abfc325", Flow: "xtls-rprx-vision", UUID: testUUID, Enabled: true,
		}),
		"vless-reality-tcp-vision-udp443": withServers(xray.ServerSpec{
			ID: "srv_reality_udp443", Protocol: "vless", Host: "127.0.0.1", Port: 18454,
			Transport: "tcp", Security: "reality", SNI: "localhost", Fingerprint: "chrome",
			PublicKey: "-RoTddhU0N0htt8cs96pHQl_fMSZB6UYYQll9suj8is",
			ShortID:   "08bb469c3abfc325", SpiderX: "/spx", Flow: "xtls-rprx-vision-udp443",
			UUID: testUUID, Enabled: true,
		}),
		"vmess-ws-tls": withServers(xray.ServerSpec{
			ID: "srv_vmess", Protocol: "vmess", Host: "127.0.0.1", Port: 18447,
			Transport: "ws", Security: "tls", SNI: "localhost", Path: "/task78-ws",
			UUID: testUUID, Enabled: true,
		}),
		"trojan-tls": withServers(xray.ServerSpec{
			ID: "srv_trojan", Protocol: "trojan", Host: "127.0.0.1", Port: 18448,
			Transport: "tcp", Security: "tls", SNI: "localhost",
			Password: "vv7bKQL0MAK9ONbmjYvZl6z9", Enabled: true,
		}),
		"vless-httpupgrade-tls": withServers(xray.ServerSpec{
			ID: "srv_httpupgrade", Protocol: "vless", Host: "127.0.0.1", Port: 18449,
			Transport: "httpupgrade", Security: "tls", SNI: "localhost", Path: "/up",
			HostHeader: "localhost", UUID: testUUID, Enabled: true,
		}),
		"vless-kcp-tls": withServers(xray.ServerSpec{
			ID: "srv_kcp", Protocol: "vless", Host: "127.0.0.1", Port: 18450,
			Transport: "kcp", Security: "tls", SNI: "localhost",
			KCPMTU: 1200, KCPTTI: 50, KCPUplink: 5, KCPDownlink: 20, KCPCwnd: 1, KCPWindow: 1200,
			UUID: testUUID, Enabled: true,
		}),
		"hysteria2-tls": withServers(xray.ServerSpec{
			ID: "srv_hysteria2", Protocol: "hysteria", Host: "127.0.0.1", Port: 18451,
			Transport: "hysteria", Security: "tls", SNI: "localhost", ALPN: "h3",
			HysteriaAuth: "task78-hysteria2-auth", Enabled: true,
		}),
		"vless-xhttp-tls": withServers(xray.ServerSpec{
			ID: "srv_xhttp", Protocol: "vless", Host: "127.0.0.1", Port: 18452,
			Transport: "xhttp", Security: "tls", SNI: "localhost", Path: "/xhttp",
			HostHeader: "localhost", XHTTPMode: "stream-one", UUID: testUUID, Enabled: true,
		}),
		"vless-grpc-tls": withServers(xray.ServerSpec{
			ID: "srv_grpc", Protocol: "vless", Host: "127.0.0.1", Port: 18453,
			Transport: "grpc", Security: "tls", SNI: "localhost", ServiceName: "task134-grpc",
			GRPCAuthority: "localhost", GRPCMultiMode: true, UUID: testUUID, Enabled: true,
		}),
	}
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: compiler-gen <output-dir>")
		os.Exit(2)
	}
	out := os.Args[1]
	if err := os.MkdirAll(out, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	compiler := xray.NewCompiler()
	for name, in := range scenarios() {
		cfg, err := compiler.BuildConfig(in)
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
			os.Exit(1)
		}
		body, err := cfg.Marshal()
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", name, err)
			os.Exit(1)
		}
		if err := os.WriteFile(filepath.Join(out, name+".json"), body, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	fmt.Println("generated", len(scenarios()), "compiler configurations in", out)
}
