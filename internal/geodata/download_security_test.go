package geodata

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const (
	testPublicIP     = "93.184.216.34"
	testPublicIP2    = "93.184.216.35"
	testGeoHost      = "geo.example.test"
	testRedirectHost = "cdn.example.test"
)

type capturedDialer struct {
	mu    sync.Mutex
	addrs []string
	dial  func(ctx context.Context, network, address string) (net.Conn, error)
}

func (d *capturedDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	d.mu.Lock()
	d.addrs = append(d.addrs, address)
	d.mu.Unlock()
	if d.dial != nil {
		return d.dial(ctx, network, address)
	}
	return (&net.Dialer{Timeout: 15 * time.Second}).DialContext(ctx, network, address)
}

func (d *capturedDialer) recorded() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.addrs...)
}

func (d *capturedDialer) count() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.addrs)
}

func newGeoTLSServer(t *testing.T, hosts []string, handler http.Handler) (string, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: hosts[0]},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		DNSNames: hosts, KeyUsage: x509.KeyUsageDigitalSignature,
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
	srv := httptest.NewUnstartedServer(handler)
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv.Listener.Addr().String(), pool
}

func mapResolver(hosts map[string][]string) func(context.Context, string) ([]netip.Addr, error) {
	return func(ctx context.Context, host string) ([]netip.Addr, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		raw, ok := hosts[host]
		if !ok {
			return nil, errors.New("unknown test host")
		}
		out := make([]netip.Addr, 0, len(raw))
		for _, s := range raw {
			out = append(out, netip.MustParseAddr(s))
		}
		return out, nil
	}
}

func newDownloadLibrary(t *testing.T, resolve func(context.Context, string) ([]netip.Addr, error), dial func(context.Context, string, string) (net.Conn, error), roots *x509.CertPool, timeout time.Duration) (*Library, string) {
	t.Helper()
	root := t.TempDir()
	st, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureRoot(storage.DirMode); err != nil {
		t.Fatal(err)
	}
	assetsDir := filepath.Join(root, "usr", "share", "xray")
	lib, err := New(Options{
		Store: st, Root: root, AssetsDir: assetsDir,
		ResolveIP: resolve, DialContext: dial, TLSRootCAs: roots, DownloadTimeout: timeout,
	})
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

func actualDial(t *testing.T, capture *capturedDialer, actual string) func(context.Context, string, string) (net.Conn, error) {
	t.Helper()
	capture.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, actual)
	}
	return capture.DialContext
}

func assertNoDownloadTemp(t *testing.T, root string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, "usr", "share", "xray"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".download-") {
			t.Fatalf("temporary download file left behind: %s", e.Name())
		}
	}
}

func seedPreviousDataset(t *testing.T, lib *Library, v View) (View, []byte) {
	t.Helper()
	previous := protoDat("previous")
	seeded, err := lib.ImportLocal(context.Background(), KindGeoIP, "Download test geoip", v.ID, OriginHAPP, "geoip.dat", previous)
	if err != nil {
		t.Fatalf("seed valid dataset: %v", err)
	}
	if !seeded.Available {
		t.Fatalf("seed dataset not available: %+v", seeded)
	}
	return seeded, previous
}

func assertPreviousSurvived(t *testing.T, lib *Library, root string, v View, previous []byte) {
	t.Helper()
	ctx := context.Background()
	got, err := os.ReadFile(filepath.Join(root, "usr", "share", "xray", v.File))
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

func TestDownloadExplicitOnlyAndAtomicSharedLibraryPublication(t *testing.T) {
	ctx := context.Background()
	raw := protoDat("private", "corp")
	actual, roots := newGeoTLSServer(t, []string{testGeoHost}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
		_, _ = w.Write(raw)
	}))
	capture := &capturedDialer{}
	var resolverCalls int32
	resolver := func(ctx context.Context, host string) ([]netip.Addr, error) {
		if host != testGeoHost {
			return nil, errors.New("unexpected host")
		}
		atomic.AddInt32(&resolverCalls, 1)
		return []netip.Addr{netip.MustParseAddr(testPublicIP)}, nil
	}
	lib, root := newDownloadLibrary(t, resolver, actualDial(t, capture, actual), roots, 2*time.Second)
	v := registerDownloadURL(t, lib, KindGeoIP, "https://geo.example.test/geoip.dat")
	if _, err := lib.List(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Get(ctx, v.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Download(ctx, "missing_id"); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("missing dataset download error = %v", err)
	}
	if capture.count() != 0 || atomic.LoadInt32(&resolverCalls) != 0 {
		t.Fatalf("network activity before explicit Download: dials=%d resolver=%d", capture.count(), resolverCalls)
	}
	if v.Available || v.UpdateConfigured || v.DownloadState != "url_registered" {
		t.Fatalf("URL registration misreported availability: %+v", v)
	}

	after, err := lib.Download(ctx, v.ID)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	recorded := capture.recorded()
	if len(recorded) != 1 || recorded[0] != testPublicIP+":443" {
		t.Fatalf("dialer destinations = %v, want validated public literal %s:443", recorded, testPublicIP)
	}
	if atomic.LoadInt32(&resolverCalls) != 1 {
		t.Fatalf("resolver calls = %d, want 1", resolverCalls)
	}
	if !after.Available || !after.UpdateConfigured || after.DownloadState != "ready" ||
		after.Size != int64(len(raw)) || after.ImportedFilename != "geoip.dat" || after.SourceURL != "https://geo.example.test/geoip.dat" {
		t.Fatalf("published view = %+v", after)
	}
	gotBytes, err := os.ReadFile(filepath.Join(root, "usr", "share", "xray", after.File))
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
	if strings.Contains(after.Limitation, "compile time") == false {
		t.Fatalf("published limitation must document intersection snapshot behavior: %q", after.Limitation)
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
	body := gz.Bytes()
	actual, roots := newGeoTLSServer(t, []string{testGeoHost}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(body)
	}))
	capture := &capturedDialer{}
	lib, root := newDownloadLibrary(t, mapResolver(map[string][]string{testGeoHost: {testPublicIP}}), actualDial(t, capture, actual), roots, 2*time.Second)
	v := registerDownloadURL(t, lib, KindGeoSite, "https://geo.example.test/geosite.dat.gz")
	after, err := lib.Download(ctx, v.ID)
	if err != nil {
		t.Fatalf("gzip Download: %v", err)
	}
	if !after.Available || after.ImportedFilename != "geosite.dat.gz" {
		t.Fatalf("gzip published view = %+v", after)
	}
	data, err := os.ReadFile(filepath.Join(root, "usr", "share", "xray", after.File))
	if err != nil || !bytes.Equal(data, raw) {
		t.Fatalf("gzip download was not published as raw .dat: err=%v len=%d", err, len(data))
	}
	if entries, err := lib.GeoSiteEntries(ctx, profiles.GeoRef{DatasetID: v.ID, Category: "custom"}); err != nil || len(entries) != 1 || entries[0].Type != "full" || entries[0].Value != "custom.example" {
		t.Fatalf("gzip downloaded GeoSite resolver = %+v err=%v", entries, err)
	}
	assertNoDownloadTemp(t, root)
}

func TestDownloadFailuresPreservePreviousValidDataset(t *testing.T) {
	cases := []struct {
		name     string
		handler  http.Handler
		timeout  time.Duration
		wantCode vmerrors.Code
		wantText string
	}{
		{
			name: "http error",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
				_, _ = w.Write([]byte("server error"))
			}),
			timeout: 2 * time.Second, wantText: "HTTP status 500",
		},
		{
			name: "invalid data",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte("not geodata"))
			}),
			timeout: 2 * time.Second, wantText: "not valid GeoData",
		},
		{
			name: "interrupted transfer",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hj, ok := w.(http.Hijacker)
				if !ok {
					w.Header().Set("Content-Length", "100")
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write([]byte{0x0a, 0x05, 'a'})
					return
				}
				conn, rw, err := hj.Hijack()
				if err != nil {
					return
				}
				_, _ = rw.WriteString("HTTP/1.1 200 OK\r\nContent-Length: 100\r\nConnection: close\r\n\r\n")
				_, _ = rw.Write([]byte{0x0a, 0x05, 'a'})
				_ = rw.Flush()
				_ = conn.Close()
			}),
			timeout: 2 * time.Second, wantText: "interrupted",
		},
		{
			name: "size limit",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Length", strconv.FormatInt(MaxUploadBytes+1, 10))
				w.WriteHeader(http.StatusOK)
			}),
			timeout: 2 * time.Second, wantText: "64 MiB",
		},
		{
			name: "timeout",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				select {
				case <-r.Context().Done():
				case <-time.After(2 * time.Second):
				}
			}),
			timeout: 100 * time.Millisecond, wantCode: vmerrors.CodeTimeout, wantText: "timed out",
		},
		{
			name: "redirect to localhost rejected",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "https://127.0.0.1/geoip.dat", http.StatusFound)
			}),
			timeout: 2 * time.Second, wantText: "redirect target",
		},
		{
			name: "redirect limit",
			handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "https://geo.example.test/loop.dat", http.StatusFound)
			}),
			timeout: 2 * time.Second, wantText: "redirect limit",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actual, roots := newGeoTLSServer(t, []string{testGeoHost}, tc.handler)
			capture := &capturedDialer{}
			lib, root := newDownloadLibrary(t, mapResolver(map[string][]string{testGeoHost: {testPublicIP}}), actualDial(t, capture, actual), roots, tc.timeout)
			v := registerDownloadURL(t, lib, KindGeoIP, "https://geo.example.test/geoip.dat")
			seeded, previous := seedPreviousDataset(t, lib, v)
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
			for _, addr := range capture.recorded() {
				if !strings.HasPrefix(addr, testPublicIP+":") {
					t.Fatalf("dialer received non-validated destination %q", addr)
				}
			}
		})
	}
}

func TestDownloadPreservesTLSVerification(t *testing.T) {
	for _, tc := range []struct {
		name      string
		certHosts []string
		trust     bool
	}{
		{"wrong TLS hostname with trusted cert", []string{"wrong.example.test"}, true},
		{"untrusted TLS certificate", []string{testGeoHost}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := protoDat("private")
			actual, roots := newGeoTLSServer(t, tc.certHosts, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write(raw)
			}))
			if !tc.trust {
				roots = x509.NewCertPool()
			}
			capture := &capturedDialer{}
			lib, root := newDownloadLibrary(t, mapResolver(map[string][]string{testGeoHost: {testPublicIP}}), actualDial(t, capture, actual), roots, 2*time.Second)
			v := registerDownloadURL(t, lib, KindGeoIP, "https://geo.example.test/geoip.dat")
			seeded, previous := seedPreviousDataset(t, lib, v)
			_, err := lib.Download(context.Background(), seeded.ID)
			if err == nil {
				t.Fatal("download accepted a TLS certificate that does not verify for the URL hostname")
			}
			if strings.Contains(err.Error(), "https://") {
				t.Fatalf("TLS failure error leaked URL: %q", err.Error())
			}
			assertPreviousSurvived(t, lib, root, seeded, previous)
		})
	}
}

func TestDownloadSuccessThroughLocalTLSHTTPS(t *testing.T) {
	raw := protoDat("private")
	actual, roots := newGeoTLSServer(t, []string{testGeoHost}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
		_, _ = w.Write(raw)
	}))
	capture := &capturedDialer{}
	lib, root := newDownloadLibrary(t, mapResolver(map[string][]string{testGeoHost: {testPublicIP}}), actualDial(t, capture, actual), roots, 2*time.Second)
	v := registerDownloadURL(t, lib, KindGeoIP, "https://geo.example.test/geoip.dat")
	after, err := lib.Download(context.Background(), v.ID)
	if err != nil {
		t.Fatalf("local TLS download: %v", err)
	}
	if !after.Available || after.DownloadState != "ready" {
		t.Fatalf("local TLS view = %+v", after)
	}
	if recorded := capture.recorded(); len(recorded) != 1 || recorded[0] != testPublicIP+":443" {
		t.Fatalf("local TLS dialer destinations = %v", recorded)
	}
	data, err := os.ReadFile(filepath.Join(root, "usr", "share", "xray", after.File))
	if err != nil || !bytes.Equal(data, raw) {
		t.Fatalf("local TLS published bytes mismatch: %v", err)
	}
	assertNoDownloadTemp(t, root)
}

func TestDownloadInProgressRejectsConcurrentRequest(t *testing.T) {
	ctx := context.Background()
	raw := protoDat("private")
	actual, roots := newGeoTLSServer(t, []string{testGeoHost}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(raw)
	}))
	capture := &capturedDialer{}
	started := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	capture.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		once.Do(func() { close(started) })
		select {
		case <-release:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, actual)
	}
	lib, root := newDownloadLibrary(t, mapResolver(map[string][]string{testGeoHost: {testPublicIP}}), capture.DialContext, roots, 5*time.Second)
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
	if recorded := capture.recorded(); len(recorded) != 1 || recorded[0] != testPublicIP+":443" {
		t.Fatalf("concurrent dialer destinations = %v", recorded)
	}
	assertNoDownloadTemp(t, root)
}

func TestDownloadRejectsNonPublicDestinations(t *testing.T) {
	cases := []struct {
		name  string
		addrs []string
	}{
		{"ipv4 loopback", []string{"127.0.0.1"}},
		{"ipv4 private 10/8", []string{"10.0.0.1"}},
		{"ipv4 private 172.16/12", []string{"172.16.0.1"}},
		{"ipv4 private 192.168/16", []string{"192.168.1.1"}},
		{"ipv4 link-local", []string{"169.254.1.1"}},
		{"ipv4 unspecified", []string{"0.0.0.0"}},
		{"ipv4 multicast", []string{"224.0.0.1"}},
		{"ipv4 cgnat", []string{"100.64.0.1"}},
		{"ipv4 documentation", []string{"192.0.2.1"}},
		{"ipv6 loopback", []string{"::1"}},
		{"ipv6 link-local", []string{"fe80::1"}},
		{"ipv6 private", []string{"fc00::1"}},
		{"ipv6 unspecified", []string{"::"}},
		{"ipv6 multicast", []string{"ff02::1"}},
		{"ipv6 documentation", []string{"2001:db8::1"}},
		{"ipv6 benchmarking 2001:2::/48 low", []string{"2001:2::1"}},
		{"ipv6 benchmarking 2001:2::/48 mid", []string{"2001:2:0:1::1"}},
		{"ipv6 benchmarking 2001:2::/48 high", []string{"2001:2:0:ffff:ffff:ffff:ffff:ffff"}},
		{"ipv6 zoned", []string{"fe80::1%eth0"}},
		{"mapped loopback", []string{"::ffff:127.0.0.1"}},
		{"mixed public then loopback", []string{testPublicIP, "127.0.0.1"}},
		{"mixed loopback then public", []string{"127.0.0.1", testPublicIP}},
		{"mixed public ipv6 then benchmarking", []string{"2606:4700:4700::1111", "2001:2::1"}},
		{"mixed benchmarking then public ipv6", []string{"2001:2::1", "2606:4700:4700::1111"}},
		{"empty answer", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resolver := func(ctx context.Context, host string) ([]netip.Addr, error) {
				out := make([]netip.Addr, 0, len(tc.addrs))
				for _, raw := range tc.addrs {
					out = append(out, netip.MustParseAddr(raw))
				}
				return out, nil
			}
			capture := &capturedDialer{dial: func(context.Context, string, string) (net.Conn, error) {
				return nil, errors.New("unexpected dial to a forbidden destination")
			}}
			lib, root := newDownloadLibrary(t, resolver, capture.DialContext, nil, 2*time.Second)
			v := registerDownloadURL(t, lib, KindGeoIP, "https://geo.example.test/geoip.dat")
			seeded, previous := seedPreviousDataset(t, lib, v)
			_, err := lib.Download(context.Background(), seeded.ID)
			if err == nil || !vmerrors.Is(err, vmerrors.CodeValidation) || !strings.Contains(err.Error(), "public internet address") {
				t.Fatalf("forbidden destination error = %v", err)
			}
			if strings.Contains(err.Error(), "https://") {
				t.Fatalf("destination error leaked URL: %q", err.Error())
			}
			if capture.count() != 0 {
				t.Fatalf("dialer was called for forbidden destination: %v", capture.recorded())
			}
			assertPreviousSurvived(t, lib, root, seeded, previous)
		})
	}
}

func TestDownloadIPv6BenchmarkingAndPublicIPv6Classification(t *testing.T) {
	t.Run("classifier", func(t *testing.T) {
		cases := []struct {
			addr string
			want bool
		}{
			{"2001:2::1", false},
			{"2001:2:0:1::1", false},
			{"2001:2:0:ffff:ffff:ffff:ffff:ffff", false},
			{"2001:2:1::1", true},
			{"2606:4700:4700::1111", true},
			{"2001:4860:4860::8888", true},
			{"2001:db8::1", false},
			{"2001::1", false},
			{"64:ff9b::1", false},
			{"fc00::1", false},
		}
		for _, tc := range cases {
			if got := isPublicDownloadAddr(netip.MustParseAddr(tc.addr)); got != tc.want {
				t.Fatalf("isPublicDownloadAddr(%s) = %v, want %v", tc.addr, got, tc.want)
			}
		}
	})

	t.Run("dialer accepts globally reachable IPv6", func(t *testing.T) {
		const publicIPv6 = "2606:4700:4700::1111"
		raw := protoDat("private")
		actual, roots := newGeoTLSServer(t, []string{testGeoHost}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
			_, _ = w.Write(raw)
		}))
		capture := &capturedDialer{}
		lib, root := newDownloadLibrary(t, mapResolver(map[string][]string{testGeoHost: {publicIPv6}}), actualDial(t, capture, actual), roots, 2*time.Second)
		v := registerDownloadURL(t, lib, KindGeoIP, "https://geo.example.test/geoip.dat")
		after, err := lib.Download(context.Background(), v.ID)
		if err != nil {
			t.Fatalf("public IPv6 download: %v", err)
		}
		if !after.Available || after.DownloadState != "ready" {
			t.Fatalf("public IPv6 view = %+v", after)
		}
		if recorded := capture.recorded(); len(recorded) != 1 || recorded[0] != "["+publicIPv6+"]:443" {
			t.Fatalf("public IPv6 dialer destinations = %v", recorded)
		}
		data, err := os.ReadFile(filepath.Join(root, "usr", "share", "xray", after.File))
		if err != nil || !bytes.Equal(data, raw) {
			t.Fatalf("public IPv6 published bytes mismatch: %v", err)
		}
		assertNoDownloadTemp(t, root)
	})
}

func TestDownloadDNSLookupFailurePreservesPreviousDataset(t *testing.T) {
	resolver := func(context.Context, string) ([]netip.Addr, error) {
		return nil, errors.New("temporary resolver failure")
	}
	capture := &capturedDialer{dial: func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("unexpected dial")
	}}
	lib, root := newDownloadLibrary(t, resolver, capture.DialContext, nil, 2*time.Second)
	v := registerDownloadURL(t, lib, KindGeoIP, "https://geo.example.test/geoip.dat")
	seeded, previous := seedPreviousDataset(t, lib, v)
	_, err := lib.Download(context.Background(), seeded.ID)
	if err == nil || !vmerrors.Is(err, vmerrors.CodeStorage) || !strings.Contains(err.Error(), "could not be resolved") {
		t.Fatalf("DNS failure error = %v", err)
	}
	if capture.count() != 0 {
		t.Fatalf("dialer was called after DNS failure: %v", capture.recorded())
	}
	assertPreviousSurvived(t, lib, root, seeded, previous)
}

func TestDownloadDialsValidatedIPAndPreventsRebinding(t *testing.T) {
	raw := protoDat("private")
	actual, roots := newGeoTLSServer(t, []string{testGeoHost}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(raw)
	}))
	capture := &capturedDialer{}
	var mu sync.Mutex
	resolverHosts := []string{}
	resolver := func(ctx context.Context, host string) ([]netip.Addr, error) {
		mu.Lock()
		resolverHosts = append(resolverHosts, host)
		call := len(resolverHosts)
		mu.Unlock()
		if call == 1 {
			return []netip.Addr{netip.MustParseAddr(testPublicIP)}, nil
		}
		// A rebinding answer after validation must never be used.
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}
	capture.dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, actual)
	}
	lib, root := newDownloadLibrary(t, resolver, capture.DialContext, roots, 2*time.Second)
	v := registerDownloadURL(t, lib, KindGeoIP, "https://geo.example.test/geoip.dat")
	after, err := lib.Download(context.Background(), v.ID)
	if err != nil {
		t.Fatalf("rebinding-safe download: %v", err)
	}
	if !after.Available {
		t.Fatalf("download not available: %+v", after)
	}
	recorded := capture.recorded()
	if len(recorded) != 1 || recorded[0] != testPublicIP+":443" {
		t.Fatalf("dialer received = %v, want only validated %s:443", recorded, testPublicIP)
	}
	mu.Lock()
	calls := len(resolverHosts)
	mu.Unlock()
	if calls != 1 {
		t.Fatalf("resolver calls = %d, want 1 before connection establishment", calls)
	}
	for _, addr := range recorded {
		if strings.Contains(addr, "127.0.0.1") {
			t.Fatalf("dialer reached rebinding answer: %v", recorded)
		}
	}
	assertNoDownloadTemp(t, root)
}

func TestDownloadRedirectDestinationValidationAndLimit(t *testing.T) {
	raw := protoDat("private")

	t.Run("forbidden redirect destination rejected before connecting", func(t *testing.T) {
		actual, roots := newGeoTLSServer(t, []string{testGeoHost}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://redirect.example.test/geoip.dat", http.StatusFound)
		}))
		capture := &capturedDialer{}
		resolver := mapResolver(map[string][]string{
			testGeoHost:             {testPublicIP},
			"redirect.example.test": {"127.0.0.1"},
		})
		lib, root := newDownloadLibrary(t, resolver, actualDial(t, capture, actual), roots, 2*time.Second)
		v := registerDownloadURL(t, lib, KindGeoIP, "https://geo.example.test/geoip.dat")
		seeded, previous := seedPreviousDataset(t, lib, v)
		_, err := lib.Download(context.Background(), seeded.ID)
		if err == nil || !vmerrors.Is(err, vmerrors.CodeValidation) || !strings.Contains(err.Error(), "public internet address") {
			t.Fatalf("forbidden redirect error = %v", err)
		}
		for _, addr := range capture.recorded() {
			if addr != testPublicIP+":443" {
				t.Fatalf("dialer connected to forbidden redirect destination: %v", capture.recorded())
			}
		}
		if capture.count() != 1 {
			t.Fatalf("redirect forbidden dial count = %d, want only initial public dial", capture.count())
		}
		assertPreviousSurvived(t, lib, root, seeded, previous)
	})

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for _, prefix := range []string{"/chain/", "/limit/"} {
			if strings.HasPrefix(r.URL.Path, prefix) {
				n, err := strconv.Atoi(strings.TrimPrefix(r.URL.Path, prefix))
				if err != nil {
					http.Error(w, "bad path", http.StatusBadRequest)
					return
				}
				maxRedirects := 5
				if prefix == "/limit/" {
					maxRedirects = 6
				}
				if n < maxRedirects {
					http.Redirect(w, r, "https://"+testRedirectHost+prefix+strconv.Itoa(n+1), http.StatusFound)
					return
				}
				w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
				_, _ = w.Write(raw)
				return
			}
		}
		http.NotFound(w, r)
	})
	actual, roots := newGeoTLSServer(t, []string{testGeoHost, testRedirectHost}, handler)

	t.Run("valid public HTTPS redirect chain within limit succeeds", func(t *testing.T) {
		capture := &capturedDialer{}
		resolver := mapResolver(map[string][]string{
			testGeoHost:      {testPublicIP},
			testRedirectHost: {testPublicIP2},
		})
		lib, root := newDownloadLibrary(t, resolver, actualDial(t, capture, actual), roots, 2*time.Second)
		v := registerDownloadURL(t, lib, KindGeoIP, "https://geo.example.test/chain/0")
		after, err := lib.Download(context.Background(), v.ID)
		if err != nil {
			t.Fatalf("valid redirect chain: %v", err)
		}
		if !after.Available || after.DownloadState != "ready" {
			t.Fatalf("valid redirect chain view = %+v", after)
		}
		recorded := capture.recorded()
		if len(recorded) < 2 {
			t.Fatalf("valid redirect chain did not use both public hosts: %v", recorded)
		}
		sawPublic1, sawPublic2 := false, false
		for _, addr := range recorded {
			switch addr {
			case testPublicIP + ":443":
				sawPublic1 = true
			case testPublicIP2 + ":443":
				sawPublic2 = true
			default:
				t.Fatalf("valid redirect dialed unexpected destination %q", addr)
			}
		}
		if !sawPublic1 || !sawPublic2 {
			t.Fatalf("valid redirect destinations = %v", recorded)
		}
		assertNoDownloadTemp(t, root)
	})

	t.Run("public redirect chain over limit fails and preserves previous dataset", func(t *testing.T) {
		capture := &capturedDialer{}
		resolver := mapResolver(map[string][]string{
			testGeoHost:      {testPublicIP},
			testRedirectHost: {testPublicIP2},
		})
		lib, root := newDownloadLibrary(t, resolver, actualDial(t, capture, actual), roots, 2*time.Second)
		v := registerDownloadURL(t, lib, KindGeoIP, "https://geo.example.test/limit/0")
		seeded, previous := seedPreviousDataset(t, lib, v)
		_, err := lib.Download(context.Background(), seeded.ID)
		if err == nil || !strings.Contains(err.Error(), "redirect limit") {
			t.Fatalf("over-limit redirect error = %v", err)
		}
		for _, addr := range capture.recorded() {
			if addr != testPublicIP+":443" && addr != testPublicIP2+":443" {
				t.Fatalf("over-limit redirect dialed unexpected destination %q", addr)
			}
		}
		assertPreviousSurvived(t, lib, root, seeded, previous)
	})
}

func TestDownloadIgnoresProxyEnvironment(t *testing.T) {
	raw := protoDat("private")
	actual, roots := newGeoTLSServer(t, []string{testGeoHost}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(raw)
	}))
	proxyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var proxyConns int32
	proxyDone := make(chan struct{})
	go func() {
		defer close(proxyDone)
		for {
			conn, err := proxyLn.Accept()
			if err != nil {
				return
			}
			atomic.AddInt32(&proxyConns, 1)
			_ = conn.Close()
		}
	}()
	proxyURL := "http://" + proxyLn.Addr().String()
	for _, key := range []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy"} {
		t.Setenv(key, proxyURL)
	}
	t.Setenv("NO_PROXY", "")
	t.Setenv("no_proxy", "")

	capture := &capturedDialer{}
	lib, _ := newDownloadLibrary(t, mapResolver(map[string][]string{testGeoHost: {testPublicIP}}), actualDial(t, capture, actual), roots, 2*time.Second)
	v := registerDownloadURL(t, lib, KindGeoIP, "https://geo.example.test/geoip.dat")
	if _, err := lib.Download(context.Background(), v.ID); err != nil {
		_ = proxyLn.Close()
		<-proxyDone
		t.Fatalf("download with proxy environment failed: %v (proxy connections=%d)", err, atomic.LoadInt32(&proxyConns))
	}
	_ = proxyLn.Close()
	<-proxyDone
	if got := atomic.LoadInt32(&proxyConns); got != 0 {
		t.Fatalf("environment proxy was contacted %d time(s)", got)
	}
	if recorded := capture.recorded(); len(recorded) != 1 || recorded[0] != testPublicIP+":443" {
		t.Fatalf("proxy environment changed validated dialer destination: %v", recorded)
	}
}
