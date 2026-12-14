package subscriptions

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func storedSubscriptionByID(t *testing.T, f *fixture, id string) storedSubscription {
	t.Helper()
	doc := readStoredSubscriptions(t, f)
	for _, sub := range doc.Subscriptions {
		if sub.ID == id {
			return sub
		}
	}
	t.Fatalf("stored subscription %s not found", id)
	return storedSubscription{}
}

func assertNoUpdateSource(t *testing.T, f *fixture, subID string) {
	t.Helper()
	stored := storedSubscriptionByID(t, f, subID)
	if stored.URL != "" || stored.File != "" {
		t.Fatalf("static import kept an update source: url=%q file=%q", stored.URL, stored.File)
	}
}

func assertUpdateHasNoSource(t *testing.T, f *fixture, subID string) {
	t.Helper()
	_, err := f.mgr.Update(context.Background(), subID)
	if !vmerrors.Is(err, vmerrors.CodeValidation) || err == nil {
		t.Fatalf("update err = %v, want validation", err)
	}
	if !bytes.Contains([]byte(err.Error()), []byte("no update source")) {
		t.Fatalf("unexpected update error: %v", err)
	}
}

func TestConfirmedURLJSONIsStatic(t *testing.T) {
	assignCalls := 0
	f := newFixture(t, func(o *Options) {
		o.OnServerSetReplaced = func(context.Context, []string) error {
			assignCalls++
			return nil
		}
	})
	var body atomic.Value
	body.Store(jsonSingleOutbound)
	var fetches atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fetches.Add(1)
		_, _ = io.WriteString(w, body.Load().(string))
	}))
	defer srv.Close()

	preview, err := f.mgr.Preview(context.Background(), "sid", Source{URL: srv.URL}, "Static URL", false)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	body.Store(jsonFullConfig)
	sub, report, err := f.mgr.Confirm(context.Background(), "sid", preview.ID, false)
	if err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	if fetches.Load() != 1 {
		t.Fatalf("preview fetched %d times, want 1", fetches.Load())
	}
	assertNoUpdateSource(t, f, sub.ID)
	servers, err := f.mgr.Servers(context.Background(), sub.ID)
	if err != nil || len(servers) != 1 || servers[0].Host != "single.example" {
		t.Fatalf("staged servers = %+v %v", servers, err)
	}
	viewDump := fmt.Sprintf("%+v", servers[0].View())
	reportDump := fmt.Sprintf("%+v", report)
	for _, secret := range []string{testUUID, "outbounds", "vnext"} {
		if strings.Contains(viewDump, secret) || strings.Contains(reportDump, secret) {
			t.Fatalf("API view or report leaked %q: %s %s", secret, viewDump, reportDump)
		}
	}

	subsBefore, _ := f.store.Read(SubscriptionsFile)
	serversBefore, _ := f.store.Read(ServersFile)
	settingsBefore, _ := f.store.Read(SettingsFile)
	assertUpdateHasNoSource(t, f, sub.ID)
	if fetches.Load() != 1 {
		t.Fatalf("update fetched the static source again: %d", fetches.Load())
	}
	subsAfter, _ := f.store.Read(SubscriptionsFile)
	serversAfter, _ := f.store.Read(ServersFile)
	settingsAfter, _ := f.store.Read(SettingsFile)
	if !bytes.Equal(subsBefore, subsAfter) || !bytes.Equal(serversBefore, serversAfter) || !bytes.Equal(settingsBefore, settingsAfter) {
		t.Fatal("a failed update changed persistent product state")
	}
	if assignCalls != 0 {
		t.Fatalf("assignment reconciliation ran %d times", assignCalls)
	}
	if bytes.Contains(subsAfter, []byte(`"outbounds"`)) || bytes.Contains(subsAfter, []byte(`"vnext"`)) ||
		bytes.Contains(serversAfter, []byte(`"outbounds"`)) || bytes.Contains(serversAfter, []byte(`"vnext"`)) {
		t.Fatal("raw imported JSON was persisted")
	}
}

func TestConfirmedFileJSONIsStatic(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, jsonOutboundArray)
	preview, err := f.mgr.Preview(context.Background(), "sid", Source{File: path}, "Static File", false)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if err := os.WriteFile(path, []byte(jsonSingleOutbound), 0o600); err != nil {
		t.Fatalf("rewrite source: %v", err)
	}
	sub, _, err := f.mgr.Confirm(context.Background(), "sid", preview.ID, false)
	if err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	assertNoUpdateSource(t, f, sub.ID)
	servers, err := f.mgr.Servers(context.Background(), sub.ID)
	if err != nil || len(servers) != 1 || servers[0].Host != "array.example" {
		t.Fatalf("staged servers = %+v %v", servers, err)
	}

	subsBefore, _ := f.store.Read(SubscriptionsFile)
	serversBefore, _ := f.store.Read(ServersFile)
	settingsBefore, _ := f.store.Read(SettingsFile)
	if err := os.Remove(path); err != nil {
		t.Fatalf("remove source: %v", err)
	}
	assertUpdateHasNoSource(t, f, sub.ID)
	subsAfter, _ := f.store.Read(SubscriptionsFile)
	serversAfter, _ := f.store.Read(ServersFile)
	settingsAfter, _ := f.store.Read(SettingsFile)
	if !bytes.Equal(subsBefore, subsAfter) || !bytes.Equal(serversBefore, serversAfter) || !bytes.Equal(settingsBefore, settingsAfter) {
		t.Fatal("a failed update changed persistent product state")
	}
}

func TestConfirmedPastedJSONIsStatic(t *testing.T) {
	f := newFixture(t, nil)
	preview, err := f.mgr.Preview(context.Background(), "sid", Source{JSON: jsonSingleOutbound}, "Static Paste", false)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	sub, _, err := f.mgr.Confirm(context.Background(), "sid", preview.ID, false)
	if err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	assertNoUpdateSource(t, f, sub.ID)
	assertUpdateHasNoSource(t, f, sub.ID)
}

func TestURIURLAndFileSubscriptionsKeepUpdateSources(t *testing.T) {
	f := newFixture(t, nil)
	var body atomic.Value
	body.Store(feedVLESS)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, body.Load().(string))
	}))
	defer srv.Close()

	urlSub, _, err := f.mgr.Add(context.Background(), Source{URL: srv.URL}, "URI URL", false)
	if err != nil {
		t.Fatalf("Add URL: %v", err)
	}
	if stored := storedSubscriptionByID(t, f, urlSub.ID); stored.URL != srv.URL || stored.File != "" {
		t.Fatalf("URL source was not retained: %+v", stored)
	}
	body.Store(feedTrojan)
	if _, err := f.mgr.Update(context.Background(), urlSub.ID); err != nil {
		t.Fatalf("Update URL: %v", err)
	}
	servers, _ := f.mgr.Servers(context.Background(), urlSub.ID)
	if len(servers) != 1 || servers[0].Host != "b.example" {
		t.Fatalf("URL update did not use the URL source: %+v", servers)
	}

	path := writeFeed(t, feedTrojan)
	fileSub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "URI File", false)
	if err != nil {
		t.Fatalf("Add file: %v", err)
	}
	if stored := storedSubscriptionByID(t, f, fileSub.ID); stored.File != path || stored.URL != "" {
		t.Fatalf("file source was not retained: %+v", stored)
	}
	if err := os.WriteFile(path, []byte(feedVLESS), 0o600); err != nil {
		t.Fatalf("rewrite feed: %v", err)
	}
	if _, err := f.mgr.Update(context.Background(), fileSub.ID); err != nil {
		t.Fatalf("Update file: %v", err)
	}
	servers, _ = f.mgr.Servers(context.Background(), fileSub.ID)
	if len(servers) != 1 || servers[0].Host != "a.example" {
		t.Fatalf("file update did not use the file source: %+v", servers)
	}
}
