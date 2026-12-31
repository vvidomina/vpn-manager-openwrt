package xray

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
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
	realAssets := strings.TrimSpace(os.Getenv("GEODATA_REAL_ASSETS_DIR"))
	if realAssets == "" {
		t.Skip("GEODATA_REAL_ASSETS_DIR is not set; real pinned asset runtime test skipped")
	}
	root := t.TempDir()
	st, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureRoot(storage.DirMode); err != nil {
		t.Fatal(err)
	}
	// Mirror the target layout under a temporary root: the sole GeoData asset
	// directory used by this test is <root>/usr/share/xray.
	assetsDir := filepath.Join(root, "usr", "share", "xray")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		source string
		kind   geodata.Kind
		id     string
	}{
		{"geoip.dat", geodata.KindGeoIP, profiles.DefaultGeoIPDatasetID},
		{"geosite.dat", geodata.KindGeoSite, profiles.DefaultGeoSiteDatasetID},
	} {
		data, readErr := os.ReadFile(filepath.Join(realAssets, item.source))
		if readErr != nil {
			t.Fatalf("read real %s: %v", item.source, readErr)
		}
		if err := os.WriteFile(filepath.Join(assetsDir, geodata.OwnedFileName(item.kind, item.id)), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lib, err := geodata.New(geodata.Options{Store: st, Root: root, AssetsDir: assetsDir})
	if err != nil {
		t.Fatal(err)
	}
	if lib.AssetsDir() != assetsDir {
		t.Fatalf("AssetsDir = %q, want mirrored /usr/share/xray path %q", lib.AssetsDir(), assetsDir)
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
				profiles.DefaultGeoIPDatasetID:   geodata.OwnedFileName(geodata.KindGeoIP, profiles.DefaultGeoIPDatasetID),
				profiles.DefaultGeoSiteDatasetID: geodata.OwnedFileName(geodata.KindGeoSite, profiles.DefaultGeoSiteDatasetID),
			},
			Assets: []GeoDataAsset{
				{URL: geodata.DefaultGeoIPUpdateURL, File: geodata.OwnedFileName(geodata.KindGeoIP, profiles.DefaultGeoIPDatasetID)},
				{URL: geodata.DefaultGeoSiteUpdateURL, File: geodata.OwnedFileName(geodata.KindGeoSite, profiles.DefaultGeoSiteDatasetID)},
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
	// Xray v26.11.9 can read every selected real category from the prefixed
	// owned geoip and geosite files through ext:file:tag references.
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

	// A missing GeoIP category must also be rejected by the real pinned Xray
	// asset loader using the same prefixed filename.
	badIPProfile := profile
	badIPProfile.Rules = []profiles.Rule{{ID: "missing-ip", Action: profiles.ActionBlock,
		GeoIP: &profiles.GeoRef{DatasetID: profiles.DefaultGeoIPDatasetID, Category: "NO_SUCH_GEOIP_CATEGORY"}}}
	badIPSet, err := badIPProfile.CompileWith(ctx, lib)
	if err != nil {
		t.Fatal(err)
	}
	badIPCfg, err := NewCompiler().BuildConfig(runtimeBuildInput(t, badIPSet))
	if err != nil {
		t.Fatal(err)
	}
	badIPOut, _ := runXrayTestConfig(t, bin, assetsDir, badIPCfg)
	if strings.Contains(badIPOut, "Configuration OK.") || !strings.Contains(badIPOut, "NO_SUCH_GEOIP_CATEGORY") {
		t.Fatalf("pinned Xray did not reject missing geoip category: %s", badIPOut)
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

func appendTestProtoBytes(base []byte, field int, payload []byte) []byte {
	base = append(base, byte(field<<3|2))
	n := len(payload)
	for n >= 0x80 {
		base = append(base, byte(n)|0x80)
		n >>= 7
	}
	base = append(base, byte(n))
	return append(base, payload...)
}

// syntheticM01GeoSiteDat builds a minimal GeoSite dataset with the mandatory
// M-01 category: domain other.example.com plus the unrelated regex
// ^ads[0-9]+\.other\.invalid$ (type 1 = regex, type 2 = domain).
func syntheticM01GeoSiteDat() []byte {
	site := appendTestProtoBytes(nil, 1, []byte("M01"))
	entries := []struct {
		typ   byte
		value string
	}{
		{typ: 2, value: "other.example.com"},
		{typ: 1, value: `^ads[0-9]+\.other\.invalid$`},
	}
	for _, e := range entries {
		dom := []byte{0x08, e.typ}
		dom = appendTestProtoBytes(dom, 2, []byte(e.value))
		site = appendTestProtoBytes(site, 2, dom)
	}
	return appendTestProtoBytes(nil, 1, site)
}

func TestHostXrayExactIntersectionsRuntimeBehavior(t *testing.T) {
	bin := xrayHostTestBinary(t)
	ctx := context.Background()
	lib, assetsDir := runtimeGeoDataLibrary(t)
	customDataset, err := lib.ImportLocal(ctx, geodata.KindGeoSite, "Synthetic M01", "m01_site", geodata.OriginUser, "synthetic.dat", syntheticM01GeoSiteDat())
	if err != nil {
		t.Fatalf("import synthetic M01 category: %v", err)
	}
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
			{ID: "m01-unrelated-regex", Action: profiles.ActionBlock,
				DomainSuffixes: []string{"example.com"},
				GeoSite:        &profiles.GeoRef{DatasetID: "m01_site", Category: "M01"}},
			{ID: "m01-later-direct-order", Action: profiles.ActionDirect, ExactDomains: []string{"other.example.com"}},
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
	for i := range profile.Rules {
		if profile.Rules[i].ID == "exact-geosite-port" || profile.Rules[i].ID == "m01-unrelated-regex" {
			profile.Rules[i].Ports = []profiles.PortRange{{From: backendPortNumber, To: backendPortNumber}}
		}
	}
	set, err := profile.CompileWith(ctx, lib)
	if err != nil {
		t.Fatalf("CompileWith runtime profile: %v", err)
	}
	foundM01 := false
	for _, r := range set.Rules {
		if r.ID != "m01-unrelated-regex" {
			continue
		}
		foundM01 = true
		if r.GeoSite != nil || len(r.ExactDomains) != 0 || len(r.DomainSuffixes) != 1 || r.DomainSuffixes[0] != "other.example.com" ||
			r.Action != profiles.ActionBlock || len(r.Ports) != 1 || r.Ports[0].From != backendPortNumber || r.Ports[0].To != backendPortNumber {
			t.Fatalf("compiled M-01 synthetic rule = %+v", r)
		}
	}
	if !foundM01 {
		t.Fatal("compiled runtime profile lost the M-01 synthetic rule")
	}
	buildInput := runtimeBuildInput(t, set)
	buildInput.GeoData.Files["m01_site"] = customDataset.File
	cfg, err := NewCompiler().BuildConfig(buildInput)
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
		{"M-01 unrelated-regex exact intersection member blocks", "other.example.com", backendPort, true},
		{"M-01 exact intersection subdomain blocks", "sub.other.example.com", backendPort, true},
		{"M-01 exact intersection does not broaden to rule suffix apex", "example.com", backendPort, false},
		{"M-01 exact intersection does not broaden to sibling", "sub.example.com", backendPort, false},
		{"M-01 exact intersection lookalike stays direct", "notother.example.com", backendPort, false},
		{"M-01 unrelated regex host outside rule suffix is not matched", "ads1.other.invalid", backendPort, false},
		{"M-01 rule port condition is preserved", "other.example.com", strconv.Itoa(otherPort), false},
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

func syntheticGeoIPDat(category string, addr []byte, bits byte) []byte {
	cidr := appendTestProtoBytes(nil, 1, addr)
	cidr = append(cidr, 0x10, bits)
	entry := appendTestProtoBytes(nil, 1, []byte(category))
	entry = appendTestProtoBytes(entry, 2, cidr)
	return appendTestProtoBytes(nil, 1, entry)
}

func testTLSCertificate(t *testing.T) (tls.Certificate, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "task256 native updater test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true, IsCA: true, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	tlsCert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	certPath := filepath.Join(t.TempDir(), "cert.pem")
	if err := os.WriteFile(certPath, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	return tlsCert, certPath
}

// TestHostXrayNativeUpdaterReplacesPrefixedAssets runs the exact pinned Xray
// v26.11.9 native geodata updater with the approved prefixed filenames and a
// local HTTPS origin. The one-minute schedule is the Xray minimum; the wait is
// bounded to 75 seconds. It proves that the native updater accepts, downloads
// to, replaces and reloads both prefixed GeoIP and GeoSite assets.
func TestHostXrayNativeUpdaterReplacesPrefixedAssets(t *testing.T) {
	bin := xrayHostTestBinary(t)
	_, assetsDir := runtimeGeoDataLibrary(t)
	ownedGeoIP := geodata.OwnedFileName(geodata.KindGeoIP, profiles.DefaultGeoIPDatasetID)
	ownedGeoSite := geodata.OwnedFileName(geodata.KindGeoSite, profiles.DefaultGeoSiteDatasetID)
	realGeoSite, err := os.ReadFile(filepath.Join(assetsDir, ownedGeoSite))
	if err != nil {
		t.Fatal(err)
	}
	initialGeoIP := syntheticGeoIPDat("UPDATED", []byte{10, 0, 0, 0}, 8)
	replacementGeoIP := syntheticGeoIPDat("UPDATED", []byte{10, 1, 0, 0}, 16)
	// Protobuf repeated field concatenation adds a valid category to the real
	// pinned GeoSite list while keeping every existing real category valid.
	extraSite := appendTestProtoBytes(nil, 1, []byte("UPDATERTEST"))
	domain := []byte{0x08, 0x02}
	domain = appendTestProtoBytes(domain, 2, []byte("updater.example"))
	extraSite = appendTestProtoBytes(extraSite, 2, domain)
	replacementGeoSite := append(append([]byte(nil), realGeoSite...), appendTestProtoBytes(nil, 1, extraSite)...)
	if err := os.WriteFile(filepath.Join(assetsDir, ownedGeoIP), initialGeoIP, 0o644); err != nil {
		t.Fatal(err)
	}
	var geoIPRequests, geoSiteRequests atomic.Int32
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/geoip":
			geoIPRequests.Add(1)
			_, _ = w.Write(replacementGeoIP)
		case "/geosite":
			geoSiteRequests.Add(1)
			_, _ = w.Write(replacementGeoSite)
		default:
			http.NotFound(w, r)
		}
	}))
	tlsCert, certPath := testTLSCertificate(t)
	srv.EnableHTTP2 = true
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{tlsCert}}
	srv.StartTLS()
	defer srv.Close()
	proxyPort := freeLoopbackPort(t)
	cfg := &Config{
		Log: &LogConfig{LogLevel: "info"},
		GeoData: &GeoDataConfig{
			Cron: "* * * * *", Outbound: "direct",
			Assets: []GeoDataAsset{
				{URL: srv.URL + "/geoip", File: ownedGeoIP},
				{URL: srv.URL + "/geosite", File: ownedGeoSite},
			},
		},
		Inbounds:  []Inbound{{Tag: "in", Listen: "127.0.0.1", Port: proxyPort, Protocol: "socks", Settings: map[string]any{"udp": false}}},
		Outbounds: []Outbound{{Tag: "direct", Protocol: "freedom"}},
		Routing: &Routing{DomainStrategy: "AsIs", Rules: []Rule{{
			Type: "field", OutboundTag: "direct",
			IP: []string{"ext:" + ownedGeoIP + ":UPDATED"}, Domain: []string{"ext:" + ownedGeoSite + ":GOOGLE"},
		}}},
	}
	body, err := cfg.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(t.TempDir(), "updater.json")
	if err := os.WriteFile(configPath, body, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "run", "-config", configPath)
	cmd.Env = append(os.Environ(), "XRAY_LOCATION_ASSET="+assetsDir, "SSL_CERT_FILE="+certPath)
	var logBuf bytes.Buffer
	cmd.Stdout = &logBuf
	cmd.Stderr = &logBuf
	if err := cmd.Start(); err != nil {
		t.Fatalf("start host Xray native updater: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	deadline := time.Now().Add(75 * time.Second)
	for {
		if geoIPRequests.Load() > 0 && geoSiteRequests.Load() > 0 {
			gotIP, ipErr := os.ReadFile(filepath.Join(assetsDir, ownedGeoIP))
			gotSite, siteErr := os.ReadFile(filepath.Join(assetsDir, ownedGeoSite))
			// Pinned Xray v26.11.9 prepends a small internal format header
			// before the downloaded bytes when it publishes the updated file.
			if ipErr == nil && siteErr == nil && bytes.HasSuffix(gotIP, replacementGeoIP) && bytes.HasSuffix(gotSite, replacementGeoSite) &&
				!bytes.Equal(gotIP, initialGeoIP) && !bytes.Equal(gotSite, realGeoSite) {
				break
			}
		}
		if time.Now().After(deadline) {
			gotIP, _ := os.ReadFile(filepath.Join(assetsDir, ownedGeoIP))
			gotSite, _ := os.ReadFile(filepath.Join(assetsDir, ownedGeoSite))
			t.Fatalf("native updater did not replace prefixed assets within 75s: geoip_requests=%d geosite_requests=%d geoip_len=%d/%d geosite_len=%d/%d log=%s",
				geoIPRequests.Load(), geoSiteRequests.Load(), len(gotIP), len(replacementGeoIP), len(gotSite), len(replacementGeoSite), logBuf.String())
		}
		time.Sleep(250 * time.Millisecond)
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
