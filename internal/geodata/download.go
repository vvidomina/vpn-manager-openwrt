package geodata

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const (
	DefaultDownloadTimeout  = 60 * time.Second
	MaxDownloadRedirects    = 5
	downloadUserAgent       = "vpn-manager-geodata-downloader/1"
	downloadTempPattern     = ".download-*.tmp"
	downloadErrRequest      = "download request failed"
	downloadErrInterrupted  = "download was interrupted before completion"
	downloadErrInvalidData  = "downloaded file is not valid GeoData"
	downloadErrSize         = "downloaded file exceeds the 64 MiB limit"
	downloadErrTimeout      = "download timed out"
	downloadErrTooRedirects = "download exceeded the redirect limit"
	downloadErrRedirectURL  = "download redirect target is not an allowed public HTTPS URL"
	downloadErrDestination  = "download destination is not a public internet address"
	downloadErrDNS          = "download destination name could not be resolved"
)

var (
	errDownloadTooManyRedirects    = errors.New("download redirect limit")
	errDownloadRedirectRejected    = errors.New("download redirect rejected")
	errDownloadDestinationRejected = errors.New("download destination rejected")
	errDownloadDNSFailed           = errors.New("download DNS lookup failed")
)

type downloadStatus struct {
	State    string
	Error    string
	TempPath string
}

var blockedDownloadPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("10.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("172.16.0.0/12"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("192.88.99.0/24"),
	netip.MustParsePrefix("192.168.0.0/16"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("224.0.0.0/4"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/96"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("2001::/32"),
	netip.MustParsePrefix("2001:2::/48"),
	netip.MustParsePrefix("2001:10::/28"),
	netip.MustParsePrefix("2001:20::/28"),
	netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"),
	netip.MustParsePrefix("3fff::/20"),
	netip.MustParsePrefix("fc00::/7"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("fec0::/10"),
	netip.MustParsePrefix("ff00::/8"),
}

func isPublicDownloadAddr(addr netip.Addr) bool {
	if !addr.IsValid() || addr.Zone() != "" {
		return false
	}
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() ||
		addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
		return false
	}
	for _, prefix := range blockedDownloadPrefixes {
		if prefix.Contains(addr) {
			return false
		}
	}
	return true
}

func lookupDownloadIP(ctx context.Context, host string) ([]netip.Addr, error) {
	return net.DefaultResolver.LookupNetIP(ctx, "ip", host)
}

// downloadDialer resolves the destination hostname immediately before a
// connection, rejects the whole answer set if any address is not public, and
// then dials only the validated IP literals. It never re-resolves between
// validation and connection establishment. TLS verification still uses the
// original request hostname because http.Transport performs the handshake
// after this dialer returns.
type downloadDialer struct {
	resolveIP   func(ctx context.Context, host string) ([]netip.Addr, error)
	dialContext func(ctx context.Context, network, address string) (net.Conn, error)
}

func (d downloadDialer) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || port == "" {
		return nil, fmt.Errorf("%w: invalid destination address", errDownloadDestinationRejected)
	}
	if _, parseErr := netip.ParseAddr(host); parseErr == nil {
		// The URL contract accepts public DNS host names only.
		return nil, errDownloadDestinationRejected
	}
	resolve := d.resolveIP
	if resolve == nil {
		resolve = lookupDownloadIP
	}
	addrs, err := resolve(ctx, host)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %v", errDownloadDNSFailed, err)
	}
	if len(addrs) == 0 {
		return nil, errDownloadDestinationRejected
	}
	validated := make([]netip.Addr, 0, len(addrs))
	for _, addr := range addrs {
		if !isPublicDownloadAddr(addr) {
			// One forbidden answer rejects the whole hostname; never select a
			// public answer while ignoring a non-public one.
			return nil, errDownloadDestinationRejected
		}
		validated = append(validated, addr.Unmap())
	}
	dial := d.dialContext
	if dial == nil {
		d := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
		dial = d.DialContext
	}
	var lastErr error
	for _, addr := range validated {
		conn, dialErr := dial(ctx, network, net.JoinHostPort(addr.String(), port))
		if dialErr == nil {
			return conn, nil
		}
		lastErr = dialErr
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	if lastErr == nil {
		lastErr = errDownloadDestinationRejected
	}
	return nil, lastErr
}

func newDownloadTransport(resolveIP func(ctx context.Context, host string) ([]netip.Addr, error), dialContext func(ctx context.Context, network, address string) (net.Conn, error), rootCAs *x509.CertPool) *http.Transport {
	var tlsConfig *tls.Config
	if rootCAs != nil {
		// Test seam only: add trusted roots. InsecureSkipVerify and ServerName
		// are deliberately left at secure defaults so TLS verifies the original
		// URL hostname.
		tlsConfig = &tls.Config{RootCAs: rootCAs}
	}
	return &http.Transport{
		// Environment proxies are deliberately ignored: the validated IP from
		// DialContext must be the actual peer and no proxy can bypass checks.
		Proxy:                 nil,
		DialContext:           downloadDialer{resolveIP: resolveIP, dialContext: dialContext}.DialContext,
		TLSClientConfig:       tlsConfig,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          4,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		ExpectContinueTimeout: time.Second,
	}
}

func downloadFilename(sourceURL string) string {
	u, err := url.Parse(sourceURL)
	if err != nil {
		return "download.dat"
	}
	base := path.Base(u.Path)
	if base == "" || base == "." || base == "/" {
		return "download.dat"
	}
	return sanitizeFilename(base)
}

// Download is the explicit user-triggered GeoData download path. It validates
// the registered HTTPS URL, downloads to a temporary file inside the library
// directory, validates/decompresses with the shared parser, and publishes
// atomically through the same commit path used by local import. It never
// touches profile Apply, Xray lifecycle or firewall/routing state.
func (l *Library) Download(ctx context.Context, id string) (View, error) {
	l.mu.Lock()
	if err := l.ensureSystemLocked(); err != nil {
		l.mu.Unlock()
		return View{}, err
	}
	if dl, ok := l.downloads[id]; ok && dl.State == "downloading" {
		l.mu.Unlock()
		return View{}, vmerrors.New(vmerrors.CodeConflict, "geodata.download", "dataset already has a download in progress")
	}
	items, err := l.allDatasetsLocked()
	if err != nil {
		l.mu.Unlock()
		return View{}, err
	}
	var ds Dataset
	found := false
	for _, d := range items {
		if d.ID == id {
			ds, found = d, true
			break
		}
	}
	if !found {
		l.mu.Unlock()
		return View{}, vmerrors.New(vmerrors.CodeNotFound, "geodata.download", "dataset not found")
	}
	if ds.System {
		l.mu.Unlock()
		return View{}, vmerrors.New(vmerrors.CodeForbidden, "geodata.download", "system-owned datasets cannot be replaced by download")
	}
	if strings.TrimSpace(ds.SourceURL) == "" {
		l.mu.Unlock()
		return View{}, vmerrors.New(vmerrors.CodeValidation, "geodata.download", "dataset has no registered source URL")
	}
	if err := ValidateSourceURL(ds.SourceURL); err != nil {
		l.mu.Unlock()
		return View{}, err
	}
	tmp, err := os.CreateTemp(l.assetsDir, downloadTempPattern)
	if err != nil {
		l.mu.Unlock()
		return View{}, vmerrors.Wrap(vmerrors.CodeStorage, "geodata.download", err)
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	st := &downloadStatus{State: "downloading", TempPath: tmpPath}
	l.downloads[id] = st
	l.mu.Unlock()

	fail := func(code vmerrors.Code, msg string) (View, error) {
		l.mu.Lock()
		if l.downloads[id] == st {
			st.State = "failed"
			st.Error = msg
			st.TempPath = ""
		}
		l.mu.Unlock()
		_ = os.Remove(tmpPath)
		return View{}, vmerrors.New(code, "geodata.download", msg)
	}

	transport := newDownloadTransport(l.resolveIP, l.dialContext, l.tlsRootCAs)
	defer transport.CloseIdleConnections()
	timeout := l.downloadTime
	if timeout <= 0 {
		timeout = DefaultDownloadTimeout
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > MaxDownloadRedirects {
				return errDownloadTooManyRedirects
			}
			if err := ValidateSourceURL(req.URL.String()); err != nil {
				return errDownloadRedirectRejected
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ds.SourceURL, nil)
	if err != nil {
		return fail(vmerrors.CodeValidation, "invalid download request")
	}
	req.Header.Set("User-Agent", downloadUserAgent)
	resp, err := client.Do(req)
	if err != nil {
		code, msg := downloadRequestError(err)
		return fail(code, msg)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fail(vmerrors.CodeStorage, fmt.Sprintf("download failed with HTTP status %d", resp.StatusCode))
	}
	if resp.ContentLength > MaxUploadBytes {
		return fail(vmerrors.CodeValidation, downloadErrSize)
	}
	f, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fail(vmerrors.CodeStorage, "cannot write temporary download file")
	}
	n, copyErr := io.Copy(f, io.LimitReader(resp.Body, MaxUploadBytes+1))
	syncErr := f.Sync()
	closeErr := f.Close()
	if copyErr != nil {
		code, msg := downloadRequestError(copyErr)
		if msg == downloadErrRequest {
			msg = downloadErrInterrupted
		}
		return fail(code, msg)
	}
	if n > MaxUploadBytes {
		return fail(vmerrors.CodeValidation, downloadErrSize)
	}
	if resp.ContentLength >= 0 && n != resp.ContentLength {
		return fail(vmerrors.CodeStorage, downloadErrInterrupted)
	}
	if syncErr != nil || closeErr != nil {
		return fail(vmerrors.CodeStorage, "cannot finish temporary download file")
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.downloads[id] != st {
		_ = os.Remove(tmpPath)
		return View{}, vmerrors.New(vmerrors.CodeConflict, "geodata.download", "download was cancelled")
	}
	data, err := os.ReadFile(tmpPath)
	if err != nil {
		st.State, st.Error, st.TempPath = "failed", "cannot read temporary download file", ""
		_ = os.Remove(tmpPath)
		return View{}, vmerrors.New(vmerrors.CodeStorage, "geodata.download", st.Error)
	}
	raw, _, err := normalizeGeoData(ds.Kind, data)
	if err != nil {
		st.State, st.Error, st.TempPath = "failed", downloadErrInvalidData+": "+err.Error(), ""
		_ = os.Remove(tmpPath)
		return View{}, vmerrors.New(vmerrors.CodeValidation, "geodata.download", st.Error)
	}
	if err := os.WriteFile(tmpPath, raw, 0o600); err != nil {
		st.State, st.Error, st.TempPath = "failed", "cannot prepare temporary download file", ""
		_ = os.Remove(tmpPath)
		return View{}, vmerrors.New(vmerrors.CodeStorage, "geodata.download", st.Error)
	}
	up := &upload{
		DatasetID: ds.ID, Kind: ds.Kind, Name: ds.Name, Origin: ds.Origin,
		Filename: downloadFilename(ds.SourceURL), TempPath: tmpPath,
	}
	published, err := l.publishUploadLocked(up)
	if err != nil {
		code := vmerrors.CodeStorage
		msg := "cannot publish downloaded GeoData"
		if vmerrors.Is(err, vmerrors.CodeForbidden) || vmerrors.Is(err, vmerrors.CodeValidation) {
			code = vmerrors.CodeValidation
			msg = err.Error()
		}
		st.State, st.Error, st.TempPath = "failed", msg, ""
		_ = os.Remove(tmpPath)
		return View{}, vmerrors.New(code, "geodata.download", msg)
	}
	delete(l.downloads, id)
	if l.log != nil {
		l.log.Info("geodata download published", "dataset", published.ID, "bytes", len(raw))
	}
	return l.viewLocked(published), nil
}

func downloadRequestError(err error) (vmerrors.Code, string) {
	if errors.Is(err, context.DeadlineExceeded) {
		return vmerrors.CodeTimeout, downloadErrTimeout
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return vmerrors.CodeTimeout, downloadErrTimeout
	}
	switch {
	case errors.Is(err, errDownloadTooManyRedirects):
		return vmerrors.CodeValidation, downloadErrTooRedirects
	case errors.Is(err, errDownloadRedirectRejected):
		return vmerrors.CodeValidation, downloadErrRedirectURL
	case errors.Is(err, errDownloadDestinationRejected):
		return vmerrors.CodeValidation, downloadErrDestination
	case errors.Is(err, errDownloadDNSFailed):
		return vmerrors.CodeStorage, downloadErrDNS
	case errors.Is(err, context.Canceled):
		return vmerrors.CodeTimeout, downloadErrRequest
	default:
		return vmerrors.CodeStorage, downloadErrRequest
	}
}
