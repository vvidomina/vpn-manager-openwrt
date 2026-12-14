package subscriptions

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const previewJSON = `{"outbounds":[{"protocol":"vless","tag":"Preview","settings":{"vnext":[{"address":"p.example","port":443,"users":[{"id":"` + testUUID + `"}]}]},"streamSettings":{"network":"tcp","security":"tls"}}]}`

func TestPreviewConfirmImportsExactlyPreviewedSet(t *testing.T) {
	f := newFixture(t, nil)
	src := Source{JSON: previewJSON}
	preview, err := f.mgr.Preview(context.Background(), "sid-1", src, "Manual", false)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if preview.ID == "" || preview.Accepted != 1 || len(preview.Servers) != 1 {
		t.Fatalf("preview = %+v", preview)
	}
	if text := fmt.Sprintf("%+v", preview); strings.Contains(text, testUUID) {
		t.Fatal("preview exposed a credential")
	}
	subs, err := f.mgr.List(context.Background())
	if err != nil || len(subs) != 0 {
		t.Fatalf("preview mutated subscriptions: %v %d", err, len(subs))
	}

	if _, _, err := f.mgr.Confirm(context.Background(), "other-sid", preview.ID, false); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("foreign session confirm: %v", err)
	}
	if _, _, err := f.mgr.Confirm(context.Background(), "sid-1", preview.ID, false); err != nil {
		t.Fatalf("Confirm: %v", err)
	}
	subs, err = f.mgr.List(context.Background())
	if err != nil || len(subs) != 1 {
		t.Fatalf("subscriptions = %d %v", len(subs), err)
	}
	if _, _, err := f.mgr.Confirm(context.Background(), "sid-1", preview.ID, false); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("preview reuse: %v", err)
	}
}

func TestPreviewCancelAndExpiryDoNotMutate(t *testing.T) {
	f := newFixture(t, nil)
	p, err := f.mgr.Preview(context.Background(), "sid", Source{JSON: previewJSON}, "Manual", false)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if err := f.mgr.CancelPreview("sid", p.ID); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	if _, _, err := f.mgr.Confirm(context.Background(), "sid", p.ID, false); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("cancelled preview confirm: %v", err)
	}

	p, err = f.mgr.Preview(context.Background(), "sid", Source{JSON: previewJSON}, "Manual", false)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	f.nowTime = f.nowTime.Add(previewTTL + 1)
	if _, _, err := f.mgr.Confirm(context.Background(), "sid", p.ID, false); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("expired preview confirm: %v", err)
	}
	subs, _ := f.mgr.List(context.Background())
	if len(subs) != 0 {
		t.Fatalf("expired preview mutated data: %d", len(subs))
	}
}

func TestPreviewPartialRequiresConfirmation(t *testing.T) {
	f := newFixture(t, nil)
	body := `{"outbounds":[{"protocol":"vless","settings":{"vnext":[{"address":"p.example","port":443,"users":[{"id":"` + testUUID + `"}]}]},"streamSettings":{"network":"tcp","security":"tls"}},{"protocol":"shadowsocks","settings":{}}]}`
	p, err := f.mgr.Preview(context.Background(), "sid", Source{JSON: body}, "Partial", false)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if p.Accepted != 1 || p.Rejected != 1 {
		t.Fatalf("preview = %+v", p)
	}
	if _, _, err := f.mgr.Confirm(context.Background(), "sid", p.ID, false); err == nil {
		t.Fatal("partial import was accepted without confirmation")
	}
	// The rejected confirmation consumes the preview; a new preview is needed.
	p, err = f.mgr.Preview(context.Background(), "sid", Source{JSON: body}, "Partial", false)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if _, _, err := f.mgr.Confirm(context.Background(), "sid", p.ID, true); err != nil {
		t.Fatalf("partial confirm: %v", err)
	}
}

func TestPreviewIsLostAfterRestart(t *testing.T) {
	f := newFixture(t, nil)
	p, err := f.mgr.Preview(context.Background(), "sid", Source{JSON: previewJSON}, "Manual", false)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	restarted, err := New(Options{Store: f.store, CrontabPath: f.cron, Now: func() time.Time { return f.nowTime }})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if _, _, err := restarted.Confirm(context.Background(), "sid", p.ID, false); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("restart confirm: %v", err)
	}
}

func TestPreviewConfirmIsConsumedOnceConcurrently(t *testing.T) {
	f := newFixture(t, nil)
	p, err := f.mgr.Preview(context.Background(), "sid", Source{JSON: previewJSON}, "Manual", false)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	var wg sync.WaitGroup
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _, err := f.mgr.Confirm(context.Background(), "sid", p.ID, false)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	ok := 0
	for err := range results {
		if err == nil {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("successful confirms = %d, want 1", ok)
	}
}

func TestAddRejectsManualJSONWithoutPreview(t *testing.T) {
	f := newFixture(t, nil)
	_, _, err := f.mgr.Add(context.Background(), Source{JSON: previewJSON}, "Manual", false)
	if err == nil || !strings.Contains(err.Error(), "preview") {
		t.Fatalf("Add JSON err = %v", err)
	}
	subs, _ := f.mgr.List(context.Background())
	if len(subs) != 0 {
		t.Fatalf("direct JSON Add mutated data: %d", len(subs))
	}
}

func TestPreviewResponseContainsNoSecrets(t *testing.T) {
	f := newFixture(t, nil)
	body := `{"outbounds":[{"protocol":"vless","settings":{"vnext":[{"address":"s.example","port":443,"users":[{"id":"` + testUUID + `"}]}]},"streamSettings":{"network":"tcp","security":"tls"}},{"protocol":"hysteria","settings":{"version":2,"address":"h.example","port":443},"streamSettings":{"network":"hysteria","security":"tls","hysteriaSettings":{"version":2,"auth":"hy2-secret"}}}]}`
	p, err := f.mgr.Preview(context.Background(), "sid", Source{JSON: body}, "Manual", false)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	dump := fmt.Sprintf("%+v", p)
	for _, secret := range []string{testUUID, "hy2-secret"} {
		if strings.Contains(dump, secret) {
			t.Fatalf("preview leaked a secret: %s", dump)
		}
	}
}
