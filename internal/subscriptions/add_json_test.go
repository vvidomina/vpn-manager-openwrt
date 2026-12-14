package subscriptions

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const (
	jsonSingleOutbound = `{"protocol":"vless","tag":"Single","settings":{"vnext":[{"address":"single.example","port":443,"users":[{"id":"` + testUUID + `"}]}]},"streamSettings":{"network":"tcp","security":"tls"}}`
	jsonOutboundArray  = `[{"protocol":"vless","tag":"Array","settings":{"vnext":[{"address":"array.example","port":443,"users":[{"id":"` + testUUID + `"}]}]},"streamSettings":{"network":"tcp","security":"tls"}}]`
	jsonFullConfig     = `{"outbounds":[{"protocol":"vless","tag":"Full","settings":{"vnext":[{"address":"full.example","port":443,"users":[{"id":"` + testUUID + `"}]}]},"streamSettings":{"network":"tcp","security":"tls"}}],"routing":{"rules":[]}}`
)

func optionalFile(t *testing.T, f *fixture, name string) ([]byte, bool) {
	t.Helper()
	data, err := f.store.Read(name)
	if err != nil {
		return nil, false
	}
	return data, true
}

func requireUnchangedFile(t *testing.T, before []byte, beforeOK bool, after []byte, afterOK bool, name string) {
	t.Helper()
	if beforeOK != afterOK || !bytes.Equal(before, after) {
		t.Fatalf("%s changed after a rejected add", name)
	}
}

func TestAddRejectsXrayJSONFromURLAndFile(t *testing.T) {
	cases := []struct {
		name string
		body string
		url  bool
	}{
		{"url single outbound", jsonSingleOutbound, true},
		{"url outbound array", jsonOutboundArray, true},
		{"url full configuration", jsonFullConfig, true},
		{"file single outbound", jsonSingleOutbound, false},
		{"file outbound array", jsonOutboundArray, false},
		{"file full configuration", jsonFullConfig, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assignCalls := 0
			f := newFixture(t, func(o *Options) {
				o.OnServerSetReplaced = func(context.Context, []string) error {
					assignCalls++
					return nil
				}
			})
			serversBefore, serversBeforeOK := optionalFile(t, f, ServersFile)
			subsBefore, subsBeforeOK := optionalFile(t, f, SubscriptionsFile)
			settingsBefore, settingsBeforeOK := optionalFile(t, f, SettingsFile)

			src := Source{File: writeFeed(t, tc.body)}
			if tc.url {
				srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					_, _ = io.WriteString(w, tc.body)
				}))
				defer srv.Close()
				src = Source{URL: srv.URL}
			}

			_, _, err := f.mgr.Add(context.Background(), src, "Manual", false)
			if !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
				t.Fatalf("err = %v, want %s", err, vmerrors.CodeInvalidArgument)
			}
			if err == nil || err.Error() != "VM_ERR_INVALID_ARGUMENT: subscriptions.add: Xray JSON must be imported through preview and confirmation" {
				t.Fatalf("unstable error = %v", err)
			}

			serversAfter, serversAfterOK := optionalFile(t, f, ServersFile)
			subsAfter, subsAfterOK := optionalFile(t, f, SubscriptionsFile)
			settingsAfter, settingsAfterOK := optionalFile(t, f, SettingsFile)
			requireUnchangedFile(t, serversBefore, serversBeforeOK, serversAfter, serversAfterOK, ServersFile)
			requireUnchangedFile(t, subsBefore, subsBeforeOK, subsAfter, subsAfterOK, SubscriptionsFile)
			requireUnchangedFile(t, settingsBefore, settingsBeforeOK, settingsAfter, settingsAfterOK, SettingsFile)
			if assignCalls != 0 {
				t.Fatalf("profile assignment reconciliation ran %d times", assignCalls)
			}
			if subs, listErr := f.mgr.List(context.Background()); listErr != nil || len(subs) != 0 {
				t.Fatalf("rejected add mutated subscriptions: %v %d", listErr, len(subs))
			}
		})
	}
}

func TestAddAcceptsNormalURISubscriptionFromURLAndFile(t *testing.T) {
	f := newFixture(t, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, feedVLESS)
	}))
	defer srv.Close()

	if _, _, err := f.mgr.Add(context.Background(), Source{URL: srv.URL}, "URL", false); err != nil {
		t.Fatalf("Add URL: %v", err)
	}
	if _, _, err := f.mgr.Add(context.Background(), Source{File: writeFeed(t, feedTrojan)}, "File", false); err != nil {
		t.Fatalf("Add file: %v", err)
	}
	subs, err := f.mgr.List(context.Background())
	if err != nil || len(subs) != 2 {
		t.Fatalf("subscriptions = %d %v", len(subs), err)
	}
}

func TestPreviewURLConfirmsStagedContentWithoutRedownload(t *testing.T) {
	f := newFixture(t, nil)
	var current atomic.Value
	current.Store(jsonSingleOutbound)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, current.Load().(string))
	}))
	defer srv.Close()

	preview, err := f.mgr.Preview(context.Background(), "sid-1", Source{URL: srv.URL}, "Staged", false)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	// The source changes after preview. Confirmation must use the staged set.
	current.Store(`{"protocol":"vless","settings":{"vnext":[{"address":"changed.example","port":443,"users":[{"id":"` + testUUID + `"}]}]},"streamSettings":{"network":"tcp","security":"tls"}}`)

	sub, _, err := f.mgr.Confirm(context.Background(), "sid-1", preview.ID, false)
	if err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	servers, err := f.mgr.Servers(context.Background(), sub.ID)
	if err != nil || len(servers) != 1 {
		t.Fatalf("servers = %d %v", len(servers), err)
	}
	if servers[0].Host != "single.example" {
		t.Fatalf("confirmation re-downloaded the source: host = %q", servers[0].Host)
	}
}

func TestAddRejectsMalformedJSONWithExistingError(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, `{"protocol":`)
	_, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Broken", false)
	if err == nil || vmerrors.Is(err, vmerrors.CodeInvalidArgument) && bytes.Contains([]byte(err.Error()), []byte("preview and confirmation")) {
		t.Fatalf("malformed JSON was classified as a preview requirement: %v", err)
	}
	if subs, listErr := f.mgr.List(context.Background()); listErr != nil || len(subs) != 0 {
		t.Fatalf("malformed add mutated subscriptions: %v %d", listErr, len(subs))
	}
}

func TestAddDoesNotClassifyArbitraryJSONAsXrayJSON(t *testing.T) {
	f := newFixture(t, nil)
	_, _, err := f.mgr.Add(context.Background(), Source{File: writeFeed(t, `[1,2,3]`)}, "NotXray", false)
	if err == nil {
		t.Fatal("arbitrary JSON array was accepted")
	}
	if vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("arbitrary JSON was classified as Xray JSON: %v", err)
	}
	if !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("err = %v, want validation", err)
	}
}
