package geodata

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func TestRealPinnedAssetResolverExactIntersections(t *testing.T) {
	ctx := context.Background()
	lib, _ := newTestLibrary(t, true)
	if err := lib.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if PinnedRelease != "20261230232635" || PinnedCommit != "0f8082e3b11bbe8ee65f26de86cbd2e0d510c983" {
		t.Fatalf("unexpected pinned asset identity: %s / %s", PinnedRelease, PinnedCommit)
	}
	siteRef := func(cat string) profiles.GeoRef {
		return profiles.GeoRef{DatasetID: "system_geosite", Category: cat}
	}
	ipRef := func(cat string) profiles.GeoRef {
		return profiles.GeoRef{DatasetID: "system_geoip", Category: cat}
	}
	cav, err := lib.GeoSiteEntries(ctx, siteRef("CAVPORN"))
	if err != nil {
		t.Fatalf("CAVPORN entries: %v", err)
	}
	foundRegex := false
	for _, e := range cav {
		if e.Type == "regex" && strings.Contains(e.Value, "cav1") {
			foundRegex = true
		}
	}
	if !foundRegex {
		t.Fatalf("real CAVPORN category lacks expected regex entry: %+v", cav)
	}
	pure, err := lib.GeoSiteEntries(ctx, siteRef("0X0"))
	if err != nil || len(pure) != 1 || pure[0].Type != "domain" || pure[0].Value != "0x0.st" {
		t.Fatalf("real 0X0 category = %+v err=%v", pure, err)
	}
	full, err := lib.GeoSiteEntries(ctx, siteRef("CHINAPOWER"))
	if err != nil || len(full) != 1 || full[0].Type != "full" || full[0].Value != "chinapower.csis.org" {
		t.Fatalf("real CHINAPOWER category = %+v err=%v", full, err)
	}
	google, err := lib.GeoSiteEntries(ctx, siteRef("GOOGLE"))
	if err != nil {
		t.Fatalf("GOOGLE entries: %v", err)
	}
	hasGoogleRegex := false
	for _, e := range google {
		if e.Type == "regex" {
			hasGoogleRegex = true
			break
		}
	}
	if !hasGoogleRegex {
		t.Fatal("real GOOGLE category must contain regex entries")
	}
	private, err := lib.GeoIPPrefixes(ctx, ipRef("PRIVATE"))
	if err != nil {
		t.Fatalf("PRIVATE prefixes: %v", err)
	}
	has127, has10 := false, false
	for _, p := range private.Prefixes {
		if p == "127.0.0.0/8" {
			has127 = true
		}
		if p == "10.0.0.0/8" {
			has10 = true
		}
	}
	if !has127 || !has10 || private.Reverse {
		t.Fatalf("real PRIVATE category unexpected: %+v", private)
	}

	base := profiles.Profile{Name: "Real intersections", Mode: profiles.ModeSelective,
		DefaultAction: profiles.ActionDirect, DomainStrategy: profiles.StrategyIPIfNonMatch}
	p := base
	p.Rules = []profiles.Rule{
		{ID: "exact", Action: profiles.ActionProxy,
			ExactDomains: []string{"cavporn.com", "cav102.com", "not-cav.example"},
			GeoSite:      &profiles.GeoRef{DatasetID: "system_geosite", Category: "CAVPORN"},
			Ports:        []profiles.PortRange{{From: 443, To: 443}}},
		{ID: "suffix-domain", Action: profiles.ActionBlock,
			DomainSuffixes: []string{"0x0.st"},
			GeoSite:        &profiles.GeoRef{DatasetID: "system_geosite", Category: "0X0"}},
		{ID: "suffix-full", Action: profiles.ActionBlock,
			DomainSuffixes: []string{"csis.org"},
			GeoSite:        &profiles.GeoRef{DatasetID: "system_geosite", Category: "CHINAPOWER"}},
		{ID: "ip", Action: profiles.ActionProxy,
			IPs:   []string{"127.0.0.0/8", "10.0.0.0/7", "8.8.8.8/32"},
			GeoIP: &profiles.GeoRef{DatasetID: "system_geoip", Category: "PRIVATE"},
			Ports: []profiles.PortRange{{From: 1000, To: 2000}}},
		{ID: "tail", Action: profiles.ActionDirect, ExactDomains: []string{"tail.example"}},
	}
	set, err := p.CompileWith(ctx, lib)
	if err != nil {
		t.Fatalf("CompileWith real assets: %v", err)
	}
	if len(set.Rules) != 5 {
		t.Fatalf("real ruleset = %+v", set.Rules)
	}
	if set.Rules[0].GeoSite != nil || len(set.Rules[0].ExactDomains) != 2 ||
		set.Rules[0].ExactDomains[0] != "cavporn.com" || set.Rules[0].ExactDomains[1] != "cav102.com" ||
		len(set.Rules[0].Ports) != 1 || set.Rules[0].Ports[0].From != 443 || set.Rules[0].Action != profiles.ActionProxy {
		t.Fatalf("real exact+GeoSite = %+v", set.Rules[0])
	}
	if set.Rules[1].GeoSite != nil || len(set.Rules[1].DomainSuffixes) != 1 || set.Rules[1].DomainSuffixes[0] != "0x0.st" || set.Rules[1].Action != profiles.ActionBlock {
		t.Fatalf("real suffix+GeoSite domain = %+v", set.Rules[1])
	}
	if set.Rules[2].GeoSite != nil || len(set.Rules[2].ExactDomains) != 1 || set.Rules[2].ExactDomains[0] != "chinapower.csis.org" {
		t.Fatalf("real suffix+GeoSite full = %+v", set.Rules[2])
	}
	if set.Rules[3].GeoIP != nil || len(set.Rules[3].IPs) != 2 || set.Rules[3].IPs[0] != "10.0.0.0/8" ||
		set.Rules[3].IPs[1] != "127.0.0.0/8" || len(set.Rules[3].Ports) != 1 || set.Rules[3].Action != profiles.ActionProxy {
		t.Fatalf("real IP+GeoIP = %+v", set.Rules[3])
	}
	if set.Rules[4].ID != "tail" || set.Rules[4].Action != profiles.ActionDirect {
		t.Fatalf("real tail order = %+v", set.Rules[4])
	}

	// GOOGLE contains regex entries; suffix+GeoSite must be rejected rather
	// than approximated as an OR or partial expansion.
	bad := base
	bad.Rules = []profiles.Rule{{ID: "google", Action: profiles.ActionBlock,
		DomainSuffixes: []string{"google.com"},
		GeoSite:        &profiles.GeoRef{DatasetID: "system_geosite", Category: "GOOGLE"}}}
	if _, err := bad.CompileWith(ctx, lib); !vmerrors.Is(err, vmerrors.CodeValidation) || !strings.Contains(err.Error(), "regex") {
		t.Fatalf("GOOGLE suffix+GeoSite must fail with regex evidence, got %v", err)
	}
	if _, err := lib.GeoSiteEntries(ctx, siteRef("NO_SUCH_CATEGORY")); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("missing category error = %v", err)
	}
	if _, err := lib.GeoIPPrefixes(ctx, ipRef("NO_SUCH_CATEGORY")); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("missing geoip category error = %v", err)
	}
}

func newDownloadLibrary(t *testing.T, transport http.RoundTripper, timeout time.Duration, seed bool) (*Library, string) {
	t.Helper()
	root := t.TempDir()
	st, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureRoot(storage.DirMode); err != nil {
		t.Fatal(err)
	}
	lib, err := New(Options{Store: st, Root: root, SeedEmbedded: seed, HTTPTransport: transport, DownloadTimeout: timeout})
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	return lib, root
}

func registerDownloadURL(t *testing.T, lib *Library, kind Kind, rawURL string) View {
	t.Helper()
	id := "dl_" + string(kind)
	v, err := lib.RegisterURL(context.Background(), id, "Download test "+string(kind), kind, "Test Source", rawURL, OriginHAPP)
	if err != nil {
		t.Fatalf("RegisterURL: %v", err)
	}
	return v
}

func assertNoDownloadTemp(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, "geodata"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".download-") {
			t.Fatalf("temporary download file left behind: %s", e.Name())
		}
	}
}

func TestDownloadExplicitOnlyAndAtomicSharedLibraryPublication(t *testing.T) {
	ctx := context.Background()
	var calls int32
	raw := protoDat("private", "corp")
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		atomic.AddInt32(&calls, 1)
		return &http.Response{StatusCode: 200, ContentLength: int64(len(raw)),
			Body: io.NopCloser(bytes.NewReader(raw)), Header: make(http.Header), Request: req}, nil
	})
	lib, root := newDownloadLibrary(t, transport, 2*time.Second, false)
	v := registerDownloadURL(t, lib, KindGeoIP, "https://geo.example.test/geoip.dat")
	// Registration, listing, inspection and reference validation are metadata
	// operations only and must never trigger a download.
	if _, err := lib.List(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Get(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Download(ctx, "missing_id"); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("missing dataset download error = %v", err)
	}
	if got := atomic.LoadInt32(&calls); got != 0 {
		t.Fatalf("network calls before explicit Download = %d", got)
	}
	if v.Available || v.UpdateConfigured || v.DownloadState != "url_registered" {
		t.Fatalf("URL registration misreported availability: %+v", v)
	}

	after, err := lib.Download(ctx, v.ID)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("explicit download network calls = %d", calls)
	}
	if !after.Available || !after.UpdateConfigured || after.DownloadState != "ready" ||
		after.Size != int64(len(raw)) || after.ImportedFilename != "geoip.dat" || after.SourceURL != "https://geo.example.test/geoip.dat" {
		t.Fatalf("published view = %+v", after)
	}
	gotBytes, err := os.ReadFile(filepath.Join(root, "geodata", after.File))
	if err != nil || !bytes.Equal(gotBytes, raw) {
		t.Fatalf("published file bytes mismatch: %v", err)
	}
	if err := lib.ValidateReference(ctx, KindGeoIP, profiles.GeoRef{DatasetID: v.ID, Category: "private"}); err != nil {
		t.Fatalf("shared reference after download: %v", err)
	}
	p := profiles.Profile{Name: "Shared", Mode: profiles.ModeSelective, DefaultAction: profiles.ActionDirect,
		DomainStrategy: profiles.StrategyAsIs, Rules: []profiles.Rule{{ID: "r1", Action: profiles.ActionBlock,
			IPs: []string{"10.0.0.0/8"}, GeoIP: &profiles.GeoRef{DatasetID: v.ID, Category: "private"}}}}
	if _, err := p.CompileWith(ctx, lib); err != nil {
		t.Fatalf("downloaded dataset not usable by profile compile: %v", err)
	}
	if assets, err := lib.UpdaterAssets(ctx); err != nil {
		t.Fatal(err)
	} else {
		found := false
		for _, a := range assets {
			if a.File == after.File && a.URL == after.SourceURL {
				found = true
			}
		}
		if !found {
			t.Fatalf("downloaded asset missing from native updater list: %+v", assets)
		}
	}
	assertNoDownloadTemp(t, root)
}

func singleGeoSiteFullDomain(code, value string) []byte {
	domain := append([]byte{0x08, 0x03, 0x12, byte(len(value))}, []byte(value)...)
	entry := append([]byte{0x0a, byte(len(code))}, []byte(code)...)
	entry = append(entry, 0x12, byte(len(domain)))
	entry = append(entry, domain...)
	return append([]byte{0x0a, byte(len(entry))}, entry...)
}

func TestDownloadDecompressesGzipBeforePublication(t *testing.T) {
	ctx := context.Background()
	raw := singleGeoSiteFullDomain("custom", "custom.example")
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	if _, err := zw.Write(raw); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, ContentLength: int64(gz.Len()),
			Body: io.NopCloser(bytes.NewReader(gz.Bytes())), Header: make(http.Header), Request: req}, nil
	})
	lib, root := newDownloadLibrary(t, transport, 2*time.Second, false)
	v := registerDownloadURL(t, lib, KindGeoSite, "https://geo.example.test/geosite.dat.gz")
	after, err := lib.Download(ctx, v.ID)
	if err != nil {
		t.Fatalf("gzip Download: %v", err)
	}
	if !after.Available || after.ImportedFilename != "geosite.dat.gz" {
		t.Fatalf("gzip published view = %+v", after)
	}
	data, err := os.ReadFile(filepath.Join(root, "geodata", after.File))
	if err != nil || !bytes.Equal(data, raw) {
		t.Fatalf("gzip download was not published as raw .dat: err=%v len=%d", err, len(data))
	}
	if entries, err := lib.GeoSiteEntries(ctx, profiles.GeoRef{DatasetID: v.ID, Category: "custom"}); err != nil || len(entries) != 1 || entries[0].Type != "full" || entries[0].Value != "custom.example" {
		t.Fatalf("gzip downloaded GeoSite resolver = %+v err=%v", entries, err)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type failingBody struct {
	data []byte
	done bool
}

func (b *failingBody) Read(p []byte) (int, error) {
	if !b.done {
		b.done = true
		n := copy(p, b.data)
		return n, nil
	}
	return 0, errors.New("connection reset by test")
}

func (b *failingBody) Close() error { return nil }

func setupFailedDownload(t *testing.T, transport http.RoundTripper, timeout time.Duration) (*Library, string, View, []byte) {
	t.Helper()
	ctx := context.Background()
	lib, root := newDownloadLibrary(t, transport, timeout, false)
	v := registerDownloadURL(t, lib, KindGeoIP, "https://geo.example.test/geoip.dat")
	previous := protoDat("previous")
	seeded, err := lib.ImportLocal(ctx, KindGeoIP, "Download test geoip", v.ID, OriginHAPP, "geoip.dat", previous)
	if err != nil {
		t.Fatalf("seed valid dataset: %v", err)
	}
	if !seeded.Available {
		t.Fatalf("seed dataset not available: %+v", seeded)
	}
	return lib, root, seeded, previous
}

func assertPreviousSurvived(t *testing.T, lib *Library, root string, v View, previous []byte) {
	t.Helper()
	ctx := context.Background()
	got, err := os.ReadFile(filepath.Join(root, "geodata", v.File))
	if err != nil || !bytes.Equal(got, previous) {
		t.Fatalf("previous valid dataset changed after failed download: err=%v", err)
	}
	view, err := lib.Get(ctx, v.ID)
	if err != nil {
		t.Fatalf("dataset disappeared after failed download: %v", err)
	}
	if !view.Available || view.DownloadState != "failed" || view.DownloadError == "" {
		t.Fatalf("failed view does not report failure while preserving availability: %+v", view)
	}
	if !view.UpdateConfigured {
		t.Fatalf("previous valid dataset lost updater configuration: %+v", view)
	}
	hasPrevious := false
	for _, c := range view.Categories {
		if c == "previous" {
			hasPrevious = true
		}
	}
	if !hasPrevious {
		t.Fatalf("previous categories missing after failed download: %+v", view.Categories)
	}
	assertNoDownloadTemp(t, root)
}

func TestDownloadFailuresPreservePreviousValidDataset(t *testing.T) {
	baseTransport := func(status int, body io.ReadCloser, length int64) http.RoundTripper {
		return roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: status, ContentLength: length, Body: body, Header: make(http.Header), Request: req}, nil
		})
	}
	cases := []struct {
		name      string
		transport func() http.RoundTripper
		timeout   time.Duration
		wantCode  vmerrors.Code
		wantText  string
	}{
		{
			name: "http error",
			transport: func() http.RoundTripper {
				return baseTransport(500, io.NopCloser(strings.NewReader("server error")), int64(len("server error")))
			},
			timeout: 2 * time.Second, wantText: "HTTP status 500",
		},
		{
			name: "invalid data",
			transport: func() http.RoundTripper {
				body := "not geodata"
				return baseTransport(200, io.NopCloser(strings.NewReader(body)), int64(len(body)))
			},
			timeout: 2 * time.Second, wantText: "not valid GeoData",
		},
		{
			name: "interrupted transfer",
			transport: func() http.RoundTripper {
				return baseTransport(200, &failingBody{data: []byte{0x0a, 0x05, 'a'}}, 100)
			},
			timeout: 2 * time.Second, wantText: "interrupted",
		},
		{
			name: "size limit",
			transport: func() http.RoundTripper {
				return baseTransport(200, io.NopCloser(strings.NewReader("")), MaxUploadBytes+1)
			},
			timeout: 2 * time.Second, wantText: "64 MiB",
		},
		{
			name: "timeout",
			transport: func() http.RoundTripper {
				return roundTripFunc(func(req *http.Request) (*http.Response, error) {
					<-req.Context().Done()
					return nil, req.Context().Err()
				})
			},
			timeout: 100 * time.Millisecond, wantCode: vmerrors.CodeTimeout, wantText: "timed out",
		},
		{
			name: "redirect to localhost rejected",
			transport: func() http.RoundTripper {
				return roundTripFunc(func(req *http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: 302, ContentLength: 0, Body: io.NopCloser(strings.NewReader("")),
						Header: http.Header{"Location": []string{"https://127.0.0.1/geoip.dat"}}, Request: req}, nil
				})
			},
			timeout: 2 * time.Second, wantText: "redirect target",
		},
		{
			name: "redirect limit",
			transport: func() http.RoundTripper {
				return roundTripFunc(func(req *http.Request) (*http.Response, error) {
					return &http.Response{StatusCode: 302, ContentLength: 0, Body: io.NopCloser(strings.NewReader("")),
						Header: http.Header{"Location": []string{"https://geo.example.test/loop.dat"}}, Request: req}, nil
				})
			},
			timeout: 2 * time.Second, wantText: "redirect limit",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lib, root, seeded, previous := setupFailedDownload(t, tc.transport(), tc.timeout)
			_, err := lib.Download(context.Background(), seeded.ID)
			if err == nil {
				t.Fatal("download unexpectedly succeeded")
			}
			if tc.wantCode != "" && !vmerrors.Is(err, tc.wantCode) {
				t.Fatalf("error code = %v, want %s", err, tc.wantCode)
			}
			if tc.wantText != "" && !strings.Contains(err.Error(), tc.wantText) {
				t.Fatalf("error = %q, want text %q", err.Error(), tc.wantText)
			}
			if strings.Contains(err.Error(), "https://geo.example.test") {
				t.Fatalf("error leaked source URL: %q", err.Error())
			}
			assertPreviousSurvived(t, lib, root, seeded, previous)
		})
	}
}

func TestDownloadPreservesTLSVerification(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(protoDat("private"))
	}))
	defer server.Close()
	addr := server.Listener.Addr().String()
	// Dial the local TLS server under the registered public hostname, but do
	// not trust its self-signed certificate: Go TLS verification must fail.
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		},
	}
	lib, root, seeded, previous := setupFailedDownload(t, transport, 2*time.Second)
	_, err := lib.Download(context.Background(), seeded.ID)
	if err == nil {
		t.Fatal("download accepted an untrusted TLS certificate")
	}
	if !strings.Contains(err.Error(), "download request failed") || strings.Contains(err.Error(), "https://") {
		t.Fatalf("TLS failure error = %q", err.Error())
	}
	assertPreviousSurvived(t, lib, root, seeded, previous)
}

func TestDownloadSuccessThroughLocalTLSHTTPS(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "geo.example.test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		DNSNames: []string{"geo.example.test"}, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(leaf)
	raw := protoDat("private")
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
		_, _ = w.Write(raw)
	}))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	server.StartTLS()
	defer server.Close()
	addr := server.Listener.Addr().String()
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: pool},
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, addr)
		},
	}
	ctx := context.Background()
	lib, root := newDownloadLibrary(t, transport, 2*time.Second, false)
	v := registerDownloadURL(t, lib, KindGeoIP, "https://geo.example.test/geoip.dat")
	after, err := lib.Download(ctx, v.ID)
	if err != nil {
		t.Fatalf("local TLS download: %v", err)
	}
	if !after.Available || after.DownloadState != "ready" {
		t.Fatalf("local TLS view = %+v", after)
	}
	data, err := os.ReadFile(filepath.Join(root, "geodata", after.File))
	if err != nil || !bytes.Equal(data, raw) {
		t.Fatalf("local TLS published bytes mismatch: %v", err)
	}
}

func TestDownloadInProgressRejectsConcurrentRequest(t *testing.T) {
	ctx := context.Background()
	started := make(chan struct{})
	release := make(chan struct{})
	transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		close(started)
		<-release
		raw := protoDat("private")
		return &http.Response{StatusCode: 200, ContentLength: int64(len(raw)),
			Body: io.NopCloser(bytes.NewReader(raw)), Header: make(http.Header), Request: req}, nil
	})
	lib, root := newDownloadLibrary(t, transport, 5*time.Second, false)
	v := registerDownloadURL(t, lib, KindGeoIP, "https://geo.example.test/geoip.dat")
	errCh := make(chan error, 1)
	go func() {
		_, err := lib.Download(ctx, v.ID)
		errCh <- err
	}()
	<-started
	view, err := lib.Get(ctx, v.ID)
	if err != nil || view.DownloadState != "downloading" || view.Available {
		t.Fatalf("in-progress view = %+v err=%v", view, err)
	}
	if _, err := lib.Download(ctx, v.ID); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("concurrent download error = %v", err)
	}
	close(release)
	if err := <-errCh; err != nil {
		t.Fatalf("first download failed: %v", err)
	}
	view, err = lib.Get(ctx, v.ID)
	if err != nil || !view.Available || view.DownloadState != "ready" {
		t.Fatalf("completed view = %+v err=%v", view, err)
	}
	assertNoDownloadTemp(t, root)
}
