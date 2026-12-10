package subscriptions

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// secretToken stands in for a provider token in a subscription URL. No error,
// message or log may contain it.
const secretToken = "SUBTOKEN-5f3a9c"

func clientWithPolicy(srv *httptest.Server, timeout time.Duration) *http.Client {
	c := srv.Client()
	c.CheckRedirect = checkRedirect
	c.Timeout = timeout
	return c
}

func assertNoSecret(t *testing.T, err error, extra ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error")
	}
	msg := err.Error()
	if strings.Contains(msg, secretToken) {
		t.Fatalf("the error leaks the subscription token: %q", msg)
	}
	for _, value := range extra {
		if value != "" && strings.Contains(msg, value) {
			t.Fatalf("the error leaks the subscription URL: %q", msg)
		}
	}
}

func TestHTTPSDowngradeRedirectIsRefused(t *testing.T) {
	var plainHits int
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		plainHits++
		_, _ = w.Write([]byte(feedVLESS))
	}))
	defer plain.Close()
	secure := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+"/feed", http.StatusFound)
	}))
	defer secure.Close()

	f := newFixture(t, func(o *Options) { o.HTTPClient = clientWithPolicy(secure, 3*time.Second) })
	_, _, err := f.mgr.Add(context.Background(), Source{URL: secure.URL + "/sub?token=" + secretToken}, "T", false)
	assertNoSecret(t, err, secure.URL)
	if !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("error code: %v", err)
	}
	if !strings.Contains(err.Error(), "redirect") {
		t.Fatalf("error = %q", err)
	}
	if plainHits != 0 {
		t.Fatalf("the plain HTTP target was requested %d time(s)", plainHits)
	}
}

func TestHTTPRedirectIsAllowed(t *testing.T) {
	var final http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(feedVLESS))
	})
	second := httptest.NewServer(final)
	defer second.Close()
	first := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, second.URL+"/feed", http.StatusFound)
	}))
	defer first.Close()

	f := newFixture(t, func(o *Options) { o.HTTPClient = clientWithPolicy(first, 3*time.Second) })
	if _, _, err := f.mgr.Add(context.Background(), Source{URL: first.URL + "/sub?token=" + secretToken}, "T", false); err != nil {
		t.Fatalf("an http to http redirect must work: %v", err)
	}
}

func TestRedirectLoopIsBounded(t *testing.T) {
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, srv.URL+"/loop?token="+secretToken, http.StatusFound)
	}))
	defer srv.Close()

	f := newFixture(t, func(o *Options) { o.HTTPClient = clientWithPolicy(srv, 3*time.Second) })
	_, _, err := f.mgr.Add(context.Background(), Source{URL: srv.URL + "/sub?token=" + secretToken}, "T", false)
	assertNoSecret(t, err, srv.URL)
	if !strings.Contains(err.Error(), "too many redirects") {
		t.Fatalf("error = %q", err)
	}
}

func TestRedirectToUnsupportedSchemeIsRefused(t *testing.T) {
	toFTP := httptest.NewRequest(http.MethodGet, "ftp://example.com/feed", nil)
	if err := checkRedirect(toFTP, nil); !errors.Is(err, errUnsupportedRedirect) {
		t.Fatalf("ftp redirect: %v", err)
	}
	via := []*http.Request{httptest.NewRequest(http.MethodGet, "https://example.com/start", nil)}
	toHTTP := httptest.NewRequest(http.MethodGet, "http://example.com/feed?token="+secretToken, nil)
	if err := checkRedirect(toHTTP, via); !errors.Is(err, errInsecureRedirect) {
		t.Fatalf("https to http redirect: %v", err)
	}
	if err := checkRedirect(toHTTP, nil); err != nil {
		t.Fatalf("a plain http chain must stay allowed: %v", err)
	}
	upgrade := httptest.NewRequest(http.MethodGet, "https://example.com/feed", nil)
	if err := checkRedirect(upgrade, []*http.Request{httptest.NewRequest(http.MethodGet, "http://example.com/start", nil)}); err != nil {
		t.Fatalf("http to https redirect: %v", err)
	}
	if err := checkRedirect(upgrade, make([]*http.Request, maxRedirects)); !errors.Is(err, errTooManyRedirects) {
		t.Fatalf("redirect limit: %v", err)
	}
}

func TestHTTPStatusErrorHasNoSecret(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "denied", http.StatusForbidden)
	}))
	defer srv.Close()

	f := newFixture(t, func(o *Options) { o.HTTPClient = clientWithPolicy(srv, 3*time.Second) })
	_, _, err := f.mgr.Add(context.Background(), Source{URL: srv.URL + "/sub?token=" + secretToken}, "T", false)
	assertNoSecret(t, err, srv.URL)
	if !strings.Contains(err.Error(), "http status 403") {
		t.Fatalf("error = %q", err)
	}
}

func TestTimeoutErrorHasNoSecret(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		_, _ = w.Write([]byte(feedVLESS))
	}))
	defer srv.Close()

	f := newFixture(t, func(o *Options) { o.HTTPClient = clientWithPolicy(srv, 50*time.Millisecond) })
	_, _, err := f.mgr.Add(context.Background(), Source{URL: srv.URL + "/sub?token=" + secretToken}, "T", false)
	assertNoSecret(t, err, srv.URL)
	if !vmerrors.Is(err, vmerrors.CodeTimeout) {
		t.Fatalf("error code: %v", err)
	}
}

func TestTransportErrorHasNoSecret(t *testing.T) {
	// A listener that is closed at once gives a refused connection without a
	// twenty-second wait.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := l.Addr().String()
	_ = l.Close()

	f := newFixture(t, nil)
	_, _, err = f.mgr.Add(context.Background(), Source{URL: "http://" + addr + "/sub?token=" + secretToken}, "T", false)
	assertNoSecret(t, err)
	if !strings.Contains(err.Error(), "download failed") {
		t.Fatalf("error = %q", err)
	}
}
