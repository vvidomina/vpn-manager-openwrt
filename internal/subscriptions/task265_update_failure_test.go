package subscriptions

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
)

// Task 265: unsuccessful update outcomes that were not explicitly covered
// (network failure, empty feed, malformed JSON) must preserve the last valid
// server set, the manual selection and the authoritative records.
func TestTask265UpdateFailureModesPreservePreviousSetAndSelection(t *testing.T) {
	ctx := context.Background()

	verify := func(t *testing.T, f *fixture, subID string, before []Server, pinnedID string) {
		t.Helper()
		after, err := f.mgr.Servers(ctx, subID)
		if err != nil {
			t.Fatalf("list servers after failed update: %v", err)
		}
		if len(after) != len(before) {
			t.Fatalf("server count changed after failed update: %d -> %d", len(before), len(after))
		}
		for i := range before {
			if before[i].ID != after[i].ID {
				t.Fatalf("server %d ID changed after failed update: %s -> %s", i, before[i].ID, after[i].ID)
			}
		}
		list, err := f.mgr.List(ctx)
		if err != nil || len(list) != 1 {
			t.Fatalf("subscriptions after failed update: %v %+v", err, list)
		}
		if list[0].State != StateFailed {
			t.Fatalf("subscription state = %q, want %q", list[0].State, StateFailed)
		}
		cfg := readCandidate(t, f.store)
		if cfg.SelectionMode != config.SelectionManual || cfg.ManualServerID == nil || *cfg.ManualServerID != pinnedID {
			t.Fatalf("manual selection changed after failed update: %+v (pinned %s)", cfg, pinnedID)
		}
	}

	seed := func(t *testing.T, f *fixture, src Source) (string, []Server, string) {
		t.Helper()
		sub, _, err := f.mgr.Add(ctx, src, "Main", false)
		if err != nil {
			t.Fatalf("Add: %v", err)
		}
		before, err := f.mgr.Servers(ctx, sub.ID)
		if err != nil || len(before) != 2 {
			t.Fatalf("seed servers: %v %+v", err, before)
		}
		pinnedID := before[0].ID
		cfg := readCandidate(t, f.store)
		cfg.SelectionMode = config.SelectionManual
		cfg.ManualServerID = &pinnedID
		writeCandidate(t, f.store, cfg)
		return sub.ID, before, pinnedID
	}

	t.Run("invalid JSON feed", func(t *testing.T) {
		f := newFixture(t, nil)
		path := writeFeed(t, feedVLESS+"\n"+feedTrojan)
		subID, before, pinnedID := seed(t, f, Source{File: path})
		if err := os.WriteFile(path, []byte("{not-json"), 0o600); err != nil {
			t.Fatalf("rewrite feed: %v", err)
		}
		if _, err := f.mgr.Update(ctx, subID); err == nil {
			t.Fatal("expected an error for malformed update payload")
		}
		verify(t, f, subID, before, pinnedID)
	})

	t.Run("empty feed", func(t *testing.T) {
		f := newFixture(t, nil)
		path := writeFeed(t, feedVLESS+"\n"+feedTrojan)
		subID, before, pinnedID := seed(t, f, Source{File: path})
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatalf("rewrite feed: %v", err)
		}
		if _, err := f.mgr.Update(ctx, subID); err == nil {
			t.Fatal("expected an error for empty update payload")
		}
		verify(t, f, subID, before, pinnedID)
	})

	t.Run("network failure", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte(feedVLESS + "\n" + feedTrojan))
		}))
		defer srv.Close()
		f := newFixture(t, nil)
		subID, before, pinnedID := seed(t, f, Source{URL: srv.URL})
		srv.Close()
		if _, err := f.mgr.Update(ctx, subID); err == nil {
			t.Fatal("expected an error for failed update download")
		}
		verify(t, f, subID, before, pinnedID)
	})
}
