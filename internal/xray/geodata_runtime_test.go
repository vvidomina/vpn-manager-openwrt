package xray

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/geodata"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
)

func xrayHostTestBinary(t *testing.T) string {
	t.Helper()
	bin := strings.TrimSpace(os.Getenv("XRAY_HOST_TEST_BIN"))
	if bin == "" {
		t.Skip("XRAY_HOST_TEST_BIN is not set; host Xray runtime test skipped")
	}
	if st, err := os.Stat(bin); err != nil || st.IsDir() {
		t.Fatalf("XRAY_HOST_TEST_BIN %q is not executable file: %v", bin, err)
	}
	return bin
}

func runtimeGeoDataLibrary(t *testing.T) (*geodata.Library, string) {
	t.Helper()
	root := t.TempDir()
	st, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureRoot(storage.DirMode); err != nil {
		t.Fatal(err)
	}
	lib, err := geodata.New(geodata.Options{Store: st, Root: root, SeedEmbedded: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	return lib, lib.AssetsDir()
}

func freeLoopbackPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func runtimeBuildInput(t *testing.T, set profiles.Ruleset) BuildInput {
	t.Helper()
	return BuildInput{
		Servers: []ServerSpec{{ID: "srv_runtime", Protocol: "vless", Host: "a.example", Port: 443, Transport: "tcp",
			Security: "none", UUID: "11111111-1111-1111-1111-111111111111", Enabled: true}},
		Strategy:        "random",
		APIListen:       "127.0.0.1:" + strconv.Itoa(freeLoopbackPort(t)),
		ProbeURL:        "http://127.0.0.1:1/generate_204",
		DirectOnFailure: true,
		Ruleset:         set,
		GeoData: &GeoDataInput{
			Files: map[string]string{
				profiles.DefaultGeoIPDatasetID:   "geoip.dat",
				profiles.DefaultGeoSiteDatasetID: "geosite.dat",
			},
			Assets: []GeoDataAsset{
				{URL: geodata.DefaultGeoIPUpdateURL, File: "geoip.dat"},
				{URL: geodata.DefaultGeoSiteUpdateURL, File: "geosite.dat"},
			},
			Cron:     geodata.DefaultCron,
			Outbound: geodata.DefaultOutbound,
		},
	}
}

func runXrayTestConfig(t *testing.T, bin, assetsDir string, cfg *Config) (string, error) {
	t.Helper()
	body, err := cfg.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(configPath, body, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "run", "-test", "-config", configPath)
	cmd.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+assetsDir)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestRealPinnedAssetsAcceptedByHostXray(t *testing.T) {
	bin := xrayHostTestBinary(t)
	ctx := context.Background()
	lib, assetsDir := runtimeGeoDataLibrary(t)
	// One profile with direct GeoSite/GeoIP references verifies that pinned
	// Xray v26.11.9 can read every selected real category from geoip.dat and
	// geosite.dat.
	profile := profiles.Profile{ID: "prf_probe", Name: "Probe", Mode: profiles.ModeSelective,
		DefaultAction: profiles.ActionDirect, DomainStrategy: profiles.StrategyAsIs,
		Rules: []profiles.Rule{
			{ID: "site-cav", Action: profiles.ActionBlock, GeoSite: &profiles.GeoRef{DatasetID: profiles.DefaultGeoSiteDatasetID, Category: "CAVPORN"}},
			{ID: "site-zero", Action: profiles.ActionBlock, GeoSite: &profiles.GeoRef{DatasetID: profiles.DefaultGeoSiteDatasetID, Category: "0X0"}},
			{ID: "site-full", Action: profiles.ActionBlock, GeoSite: &profiles.GeoRef{DatasetID: profiles.DefaultGeoSiteDatasetID, Category: "CHINAPOWER"}},
			{ID: "site-google", Action: profiles.ActionBlock, GeoSite: &profiles.GeoRef{DatasetID: profiles.DefaultGeoSiteDatasetID, Category: "GOOGLE"}},
			{ID: "site-cn-substr", Action: profiles.ActionBlock, GeoSite: &profiles.GeoRef{DatasetID: profiles.DefaultGeoSiteDatasetID, Category: "GFWLIST-CN"}},
			{ID: "ip-private", Action: profiles.ActionBlock, GeoIP: &profiles.GeoRef{DatasetID: profiles.DefaultGeoIPDatasetID, Category: "PRIVATE"}},
		}}
	set, err := profile.CompileWith(ctx, lib)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := NewCompiler().BuildConfig(runtimeBuildInput(t, set))
	if err != nil {
		t.Fatalf("BuildConfig probe: %v", err)
	}
	out, err := runXrayTestConfig(t, bin, assetsDir, cfg)
	if err != nil || !strings.Contains(out, "Configuration OK.") {
		t.Fatalf("pinned Xray rejected real category configuration: err=%v output=%s", err, out)
	}

	// A missing category must be rejected by the real pinned Xray asset loader.
	badProfile := profile
	badProfile.Rules = []profiles.Rule{{ID: "missing", Action: profiles.ActionBlock,
		GeoSite: &profiles.GeoRef{DatasetID: profiles.DefaultGeoSiteDatasetID, Category: "NO_SUCH_CATEGORY"}}}
	badSet, err := badProfile.CompileWith(ctx, lib)
	if err != nil {
		t.Fatal(err)
	}
	badCfg, err := NewCompiler().BuildConfig(runtimeBuildInput(t, badSet))
	if err != nil {
		t.Fatal(err)
	}
	badOut, _ := runXrayTestConfig(t, bin, assetsDir, badCfg)
	if strings.Contains(badOut, "Configuration OK.") || !strings.Contains(badOut, "NO_SUCH_CATEGORY") {
		t.Fatalf("pinned Xray did not reject missing geosite category: %s", badOut)
	}
}

func proxyGetStatus(t *testing.T, proxyAddr, target string) (int, error) {
	t.Helper()
	proxyURL, err := url.Parse("http://" + proxyAddr)
	if err != nil {
		t.Fatal(err)
	}
	tr := &http.Transport{Proxy: http.ProxyURL(proxyURL), DisableKeepAlives: true}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 5 * time.Second}
	resp, err := client.Get(target)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	return resp.StatusCode, nil
}

func TestHostXrayExactIntersectionsRuntimeBehavior(t *testing.T) {
	bin := xrayHostTestBinary(t)
	ctx := context.Background()
	lib, assetsDir := runtimeGeoDataLibrary(t)
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("DIRECT-BACKEND:" + r.Host))
	}))
	defer backend.Close()
	backendURL, _ := url.Parse(backend.URL)
	backendPort := backendURL.Port()
	proxyPort := freeLoopbackPort(t)
	otherPort := freeLoopbackPort(t)
	for otherPort == proxyPort || strconv.Itoa(otherPort) == backendPort {
		otherPort = freeLoopbackPort(t)
	}

	profile := profiles.Profile{ID: "prf_runtime", Name: "Runtime intersections", Mode: profiles.ModeSelective,
		DefaultAction: profiles.ActionDirect, DomainStrategy: profiles.StrategyAsIs,
		Rules: []profiles.Rule{
			{ID: "exact-geosite-port", Action: profiles.ActionBlock,
				ExactDomains: []string{"cavporn.com", "cav102.com", "not-cav.example"},
				GeoSite:      &profiles.GeoRef{DatasetID: profiles.DefaultGeoSiteDatasetID, Category: "CAVPORN"},
				Ports:        []profiles.PortRange{{From: 1, To: 65535}}},
			{ID: "later-direct-order", Action: profiles.ActionDirect, ExactDomains: []string{"cav102.com"}},
			{ID: "suffix-domain-geosite", Action: profiles.ActionBlock,
				DomainSuffixes: []string{"0x0.st"},
				GeoSite:        &profiles.GeoRef{DatasetID: profiles.DefaultGeoSiteDatasetID, Category: "0X0"}},
			{ID: "suffix-full-geosite", Action: profiles.ActionBlock,
				DomainSuffixes: []string{"csis.org"},
				GeoSite:        &profiles.GeoRef{DatasetID: profiles.DefaultGeoSiteDatasetID, Category: "CHINAPOWER"}},
			{ID: "real-regex-category-covered-suffix", Action: profiles.ActionBlock,
				DomainSuffixes: []string{"google.com"},
				GeoSite:        &profiles.GeoRef{DatasetID: profiles.DefaultGeoSiteDatasetID, Category: "GOOGLE"}},
			{ID: "real-substr-category-covered-suffix", Action: profiles.ActionBlock,
				DomainSuffixes: []string{"sub.pimg.tw"},
				GeoSite:        &profiles.GeoRef{DatasetID: profiles.DefaultGeoSiteDatasetID, Category: "GFWLIST-CN"}},
			{ID: "ip-geoip", Action: profiles.ActionBlock,
				IPs:   []string{"127.0.0.0/8"},
				GeoIP: &profiles.GeoRef{DatasetID: profiles.DefaultGeoIPDatasetID, Category: "PRIVATE"}},
			{ID: "empty-ip-geoip", Action: profiles.ActionBlock,
				IPs:   []string{"198.51.100.0/24"},
				GeoIP: &profiles.GeoRef{DatasetID: profiles.DefaultGeoIPDatasetID, Category: "PRIVATE"}},
			{ID: "proxy-action", Action: profiles.ActionProxy, ExactDomains: []string{"proxy-only.invalid"}},
		}}
	// Use the backend port as the rule port so every tested target can reach
	// the local backend through DIRECT when the intersection does not match.
	backendPortNumber := portNumber(t, backendPort)
	profile.Rules[0].Ports = []profiles.PortRange{{From: backendPortNumber, To: backendPortNumber}}
	set, err := profile.CompileWith(ctx, lib)
	if err != nil {
		t.Fatalf("CompileWith runtime profile: %v", err)
	}
	cfg, err := NewCompiler().BuildConfig(runtimeBuildInput(t, set))
	if err != nil {
		t.Fatalf("BuildConfig runtime: %v", err)
	}
	if cfg.Routing.DomainStrategy != profiles.StrategyAsIs {
		t.Fatalf("generated DomainStrategy not preserved: %+v", cfg.Routing)
	}
	// The generated configuration itself, including native GeoData updater
	// block, must be accepted by pinned Xray before test-only transport changes.
	out, err := runXrayTestConfig(t, bin, assetsDir, cfg)
	if err != nil || !strings.Contains(out, "Configuration OK.") {
		t.Fatalf("pinned Xray rejected generated runtime configuration: err=%v output=%s", err, out)
	}
	// Transform only inbound/outbound/test-service plumbing for an isolated
	// loopback HTTP proxy runtime test; routing rules, strategy, observatory
	// strategy support and GeoData assets stay as generated. The Observatory
	// probe points to the local test server, so no external network is used.
	cfg.Observatory.ProbeURL = "http://127.0.0.1:" + backendPort + "/generate_204"
	cfg.Log = &LogConfig{LogLevel: "warning"}
	cfg.Inbounds = []Inbound{{Tag: "http-in", Listen: "127.0.0.1", Port: proxyPort, Protocol: "http", Settings: map[string]any{}}}
	for i := range cfg.Outbounds {
		if cfg.Outbounds[i].Tag == DirectTag {
			cfg.Outbounds[i].Settings = map[string]any{"redirect": "127.0.0.1:" + backendPort}
		}
	}
	runtimeBody, err := cfg.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(t.TempDir(), "runtime.json")
	if err := os.WriteFile(configPath, runtimeBody, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "run", "-config", configPath)
	cmd.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+assetsDir)
	var logBuf bytes.Buffer
	cmd.Stdout = &logBuf
	cmd.Stderr = &logBuf
	if err := cmd.Start(); err != nil {
		t.Fatalf("start host Xray: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	proxyAddr := "127.0.0.1:" + strconv.Itoa(proxyPort)
	ready := false
	for i := 0; i < 100; i++ {
		conn, dialErr := net.DialTimeout("tcp", proxyAddr, 100*time.Millisecond)
		if dialErr == nil {
			_ = conn.Close()
			ready = true
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !ready {
		t.Fatalf("host Xray did not listen on HTTP proxy: %s", logBuf.String())
	}

	targets := []struct {
		name        string
		host        string
		port        string
		wantBlocked bool
	}{
		{"exact+GeoSite member blocks", "cav102.com", backendPort, true},
		{"exact+GeoSite non-member direct", "not-cav.example", backendPort, false},
		{"first matching block rule wins over later direct", "cav102.com", backendPort, true},
		{"port must match AND condition", "cav102.com", strconv.Itoa(otherPort), false},
		{"suffix+GeoSite domain member blocks", "sub.0x0.st", backendPort, true},
		{"suffix boundary non-match stays direct", "not0x0.st", backendPort, false},
		{"suffix+GeoSite full entry blocks exact host", "chinapower.csis.org", backendPort, true},
		{"full entry does not match subdomain", "sub.chinapower.csis.org", backendPort, false},
		{"real GOOGLE covered suffix blocks apex", "google.com", backendPort, true},
		{"real GOOGLE covered suffix blocks subdomain", "sub.google.com", backendPort, true},
		{"real GOOGLE covered suffix boundary stays direct", "notgoogle.com", backendPort, false},
		{"real substr-covered suffix blocks exact suffix", "sub.pimg.tw", backendPort, true},
		{"real substr-covered suffix blocks subdomain", "x.sub.pimg.tw", backendPort, true},
		{"real substr-covered suffix does not broaden to category", "other.pimg.tw", backendPort, false},
		{"real substr-covered suffix parent stays direct", "pimg.tw", backendPort, false},
		{"IP+GeoIP intersection blocks 127.0.0.1", "127.0.0.1", backendPort, true},
		{"IP+GeoIP does not broaden to whole PRIVATE GeoIP", "10.0.0.1", backendPort, false},
		{"empty intersection rule does not block", "10.0.0.1", backendPort, false},
		{"default action direct for unmatched host", "fallback.example", backendPort, false},
	}
	for _, tc := range targets {
		target := "http://" + tc.host + ":" + tc.port + "/"
		status, err := proxyGetStatus(t, proxyAddr, target)
		if tc.wantBlocked {
			if err == nil && status != http.StatusServiceUnavailable {
				t.Fatalf("%s: %s returned HTTP %d, want blocked/no response", tc.name, target, status)
			}
			continue
		}
		if err != nil || status != http.StatusOK {
			t.Fatalf("%s: %s status=%d err=%v output=%s", tc.name, target, status, err, logBuf.String())
		}
	}
}

func portNumber(t *testing.T, raw string) int {
	t.Helper()
	n, err := strconv.Atoi(raw)
	if err != nil || n <= 0 || n > 65535 {
		t.Fatalf("invalid port %q: %v", raw, err)
	}
	return n
}
