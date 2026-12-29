package subscriptions

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// The tests in this file inject a directory-sync failure after the file has
// already been replaced by rename(). Storage reports this as
// WritePublishedUnconfirmed. The manager must not describe it as an unchanged
// file and must not claim a clean rollback.

func TestAddServersSyncFailureIsReported(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS)
	installPostPublishFaults(f, failWrite(ServersFile, 1, storedErr("directory fsync failed")))

	_, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("error code: %v", err)
	}
	if !strings.Contains(err.Error(), "durability") || !strings.Contains(err.Error(), ServersFile) {
		t.Fatalf("the diagnostic does not identify the uncertain file: %v", err)
	}
	// The new content is readable in both managed files: the change is stored,
	// only its durability is unconfirmed.
	if servers, _ := f.mgr.Servers(context.Background(), ""); len(servers) != 1 {
		t.Fatalf("servers.json does not contain the published set: %+v", servers)
	}
	if list, _ := f.mgr.List(context.Background()); len(list) != 1 {
		t.Fatalf("subscriptions.json does not contain the subscription: %+v", list)
	}
}

func TestUpdateSubscriptionsSyncFailureIsNotRolledBack(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS+"\n"+feedTrojan)
	sub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	before, _ := f.mgr.Servers(context.Background(), sub.ID)

	installPostPublishFaults(f, failWrite(SubscriptionsFile, 1, storedErr("directory fsync failed")))
	f.nowTime = f.nowTime.Add(time.Minute)
	if err := os.WriteFile(path, []byte(feedTrojan), 0o600); err != nil {
		t.Fatalf("rewrite feed: %v", err)
	}
	if _, err := f.mgr.Update(context.Background(), sub.ID); err == nil {
		t.Fatal("a published but unconfirmed write must not be reported as success")
	} else {
		if !vmerrors.Is(err, vmerrors.CodeStorage) {
			t.Fatalf("error code: %v", err)
		}
		if !strings.Contains(err.Error(), "durability") || !strings.Contains(err.Error(), SubscriptionsFile) {
			t.Fatalf("the diagnostic does not identify the uncertain file: %v", err)
		}
	}

	// The replacement is published in both files and must not be rolled back
	// while subscriptions.json holds the new document.
	after, _ := f.mgr.Servers(context.Background(), sub.ID)
	if len(after) != 1 {
		t.Fatalf("the replacement was rolled back: %+v", after)
	}
	for _, s := range before {
		if s.ID == after[0].ID {
			t.Fatalf("the server IDs were not replaced, so the pair was rolled back")
		}
	}
	raw, readErr := f.store.Read(SubscriptionsFile)
	if readErr != nil {
		t.Fatalf("read subscriptions.json: %v", readErr)
	}
	if !strings.Contains(string(raw), `"state": "ok"`) {
		t.Fatalf("subscriptions.json does not hold the new state: %s", raw)
	}
}

func TestUpdateSettingsSyncFailureKeepsOverrideValid(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS+"\n"+feedTrojan)
	sub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	before, _ := f.mgr.Servers(context.Background(), sub.ID)
	cfg := readCandidate(t, f.store)
	pinned := before[0].ID
	cfg.SelectionMode = config.SelectionManual
	cfg.ManualServerID = &pinned
	writeCandidate(t, f.store, cfg)

	installPostPublishFaults(f, failWrite(config.CandidateFileName, 1, storedErr("directory fsync failed")))
	f.nowTime = f.nowTime.Add(time.Minute)
	if err := os.WriteFile(path, []byte(feedTrojan+"\n"+feedVLESS), 0o600); err != nil {
		t.Fatalf("rewrite feed: %v", err)
	}
	if _, err := f.mgr.Update(context.Background(), sub.ID); err == nil {
		t.Fatal("an unconfirmed manual selection must not be reported as success")
	} else {
		if !vmerrors.Is(err, vmerrors.CodeStorage) {
			t.Fatalf("error code: %v", err)
		}
		if !strings.Contains(err.Error(), "durability") || !strings.Contains(err.Error(), config.CandidateFileName) {
			t.Fatalf("the diagnostic does not identify the uncertain file: %v", err)
		}
	}

	cfg = readCandidate(t, f.store)
	if cfg.SelectionMode != config.SelectionManual || cfg.ManualServerID == nil {
		t.Fatalf("the manual selection was lost: %+v", cfg)
	}
	if _, err := f.mgr.Server(context.Background(), *cfg.ManualServerID); err != nil {
		t.Fatalf("the manual selection points at a missing server: %v", err)
	}
	after, _ := f.mgr.Servers(context.Background(), sub.ID)
	if len(after) != 2 {
		t.Fatalf("the replacement was rolled back: %+v", after)
	}
}

func TestSetAutoUpdateCandidateSyncFailureIsReported(t *testing.T) {
	f := newFixture(t, nil)
	installPostPublishFaults(f, failWrite(config.CandidateFileName, 1, storedErr("directory fsync failed")))

	err := f.mgr.SetAutoUpdate(context.Background(), true, 6)
	if !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("error code: %v", err)
	}
	if !strings.Contains(err.Error(), "durability") || !strings.Contains(err.Error(), config.CandidateFileName) {
		t.Fatalf("the diagnostic does not identify the uncertain file: %v", err)
	}
	cfg := readCandidate(t, f.store)
	if !cfg.Subscription.Autoupdate.Enabled || cfg.Subscription.Autoupdate.IntervalHours != 6 {
		t.Fatalf("the candidate policy is not the requested one: %+v", cfg)
	}
	confirmed := readSettings(t, f.store)
	if confirmed.Subscription.Autoupdate.Enabled || confirmed.Subscription.Autoupdate.IntervalHours != 24 {
		t.Fatalf("the confirmed policy was mutated: %+v", confirmed)
	}
	policy, err := f.mgr.GetAutoUpdate(context.Background())
	if err != nil {
		t.Fatalf("GetAutoUpdate: %v", err)
	}
	if !policy.Enabled || policy.IntervalHours != 6 || !policy.NextRun.IsZero() {
		t.Fatalf("a pending candidate must not publish a next run: %+v", policy)
	}
	if _, readErr := os.Stat(f.cron); !os.IsNotExist(readErr) {
		t.Fatalf("a candidate-only change touched the crontab: %v", readErr)
	}
}

func TestCompensationFailureAfterPublicationIsDiagnosed(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS)
	installFaultsWith(f,
		func(name string, attempt int) error {
			if name == SubscriptionsFile && attempt == 1 {
				return storedErr("subscriptions write failed")
			}
			if name == ServersFile && attempt >= 2 {
				return storedErr("server set restore failed")
			}
			return nil
		},
		failWrite(ServersFile, 1, storedErr("directory fsync failed")))

	_, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("error code: %v", err)
	}
	msg := err.Error()
	if !strings.Contains(msg, "still contains the new server set") ||
		!strings.Contains(msg, ServersFile) || !strings.Contains(msg, SubscriptionsFile) {
		t.Fatalf("the diagnostic does not describe the mixed state: %v", err)
	}
	if !strings.Contains(msg, "server set restore failed") {
		t.Fatalf("the failed compensation is not reported: %v", err)
	}
	// Actual state: servers.json holds the new record, subscriptions.json is
	// empty. The error must not claim a clean failure.
	if servers, _ := f.mgr.Servers(context.Background(), ""); len(servers) != 1 {
		t.Fatalf("servers.json does not hold the published record: %+v", servers)
	}
	if list, _ := f.mgr.List(context.Background()); len(list) != 0 {
		t.Fatalf("subscriptions.json unexpectedly changed: %+v", list)
	}
}
