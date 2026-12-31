package geodata

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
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
)

var (
	errDownloadTooManyRedirects = errors.New("download redirect limit")
	errDownloadRedirectRejected = errors.New("download redirect rejected")
)

type downloadStatus struct {
	State    string
	Error    string
	TempPath string
}

func defaultDownloadTransport() *http.Transport {
	return &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          4,
		IdleConnTimeout:       30 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		ExpectContinueTimeout: time.Second,
		// TLS verification is deliberately left at Go's secure default.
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

	transport := l.httpTransport
	if transport == nil {
		transport = defaultDownloadTransport()
	}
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
	case errors.Is(err, context.Canceled):
		return vmerrors.CodeTimeout, downloadErrRequest
	default:
		return vmerrors.CodeStorage, downloadErrRequest
	}
}
