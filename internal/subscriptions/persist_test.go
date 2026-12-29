package subscriptions

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// faultStore wraps the real store and fails a selected write. It is a test
// double for the storage seam; production code has no failure switch. A
// post-publish fault writes the file for real and only reports that the
// directory sync failed, which is exactly what WritePublishedUnconfirmed means.
type faultStore struct {
	inner      dataStore
	writes     map[string]int
	failBefore func(name string, attempt int) error
	failAfter  func(name string, attempt int) error
}

func (s *faultStore) Read(name string) ([]byte, error) { return s.inner.Read(name) }

func (s *faultStore) WriteAtomicOutcome(name string, data []byte, perm os.FileMode) (storage.WriteOutcome, error) {
	s.writes[name]++
	if s.failBefore != nil {
		if err := s.failBefore(name, s.writes[name]); err != nil {
			return storage.WriteNotPublished, err
		}
	}
	outcome, err := s.inner.WriteAtomicOutcome(name, data, perm)
	if err == nil && s.failAfter != nil {
		if afterErr := s.failAfter(name, s.writes[name]); afterErr != nil {
			return storage.WritePublishedUnconfirmed, afterErr
		}
	}
	return outcome, err
}

func installFaultsWith(f *fixture, before, after func(name string, attempt int) error) *faultStore {
	fs := &faultStore{inner: f.store, writes: make(map[string]int), failBefore: before, failAfter: after}
	f.mgr.fs.store = fs
	return fs
}

func installFaults(f *fixture, fail func(name string, attempt int) error) {
	installFaultsWith(f, fail, nil)
}

// installPostPublishFaults fails the write after the file has been replaced.
func installPostPublishFaults(f *fixture, fail func(name string, attempt int) error) {
	installFaultsWith(f, nil, fail)
}

func failWrite(name string, attempt int, err error) func(string, int) error {
	return func(got string, gotAttempt int) error {
		if got == name && gotAttempt == attempt {
			return err
		}
		return nil
	}
}

func storedErr(msg string) error { return vmerrors.New(vmerrors.CodeStorage, "test.inject", msg) }

func TestAddSubscriptionsWriteFailureRestoresServers(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS)
	installFaults(f, failWrite(SubscriptionsFile, 1, storedErr("subscriptions write failed")))

	if _, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false); err == nil {
		t.Fatal("expected an error")
	}
	servers, err := f.mgr.Servers(context.Background(), "")
	if err != nil || len(servers) != 0 {
		t.Fatalf("the restored server set is not empty: %v %+v", err, servers)
	}
	list, err := f.mgr.List(context.Background())
	if err != nil || len(list) != 0 {
		t.Fatalf("a subscription record remained: %v %+v", err, list)
	}
}

func TestAddRollbackFailureIsExplicit(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS)
	installFaults(f, func(name string, attempt int) error {
		if name == SubscriptionsFile && attempt == 1 {
			return storedErr("subscriptions write failed")
		}
		if name == ServersFile && attempt == 2 {
			return storedErr("servers rollback failed")
		}
		return nil
	})

	_, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("error code: %v", err)
	}
	msg := err.Error()
	if !strings.Contains(msg, "still contains the new server set") ||
		!strings.Contains(msg, ServersFile) || !strings.Contains(msg, SubscriptionsFile) ||
		!strings.Contains(msg, "servers rollback failed") {
		t.Fatalf("the rollback failure is not diagnosable: %v", err)
	}
}

func TestUpdateServersWriteFailureChangesNothing(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS+"\n"+feedTrojan)
	sub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	before, _ := f.mgr.Servers(context.Background(), sub.ID)

	installFaults(f, failWrite(ServersFile, 1, storedErr("servers write failed")))
	if err := os.WriteFile(path, []byte(feedTrojan), 0o600); err != nil {
		t.Fatalf("rewrite feed: %v", err)
	}
	if _, err := f.mgr.Update(context.Background(), sub.ID); err == nil {
		t.Fatal("expected an error")
	}
	after, _ := f.mgr.Servers(context.Background(), sub.ID)
	if len(after) != len(before) || before[0].ID != after[0].ID {
		t.Fatalf("the server set changed: %+v", after)
	}
	list, _ := f.mgr.List(context.Background())
	if list[0].State != StateOK {
		t.Fatalf("the subscription state changed: %q", list[0].State)
	}
}

func TestUpdateSubscriptionsWriteFailureRestoresServers(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS+"\n"+feedTrojan)
	sub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	before, _ := f.mgr.Servers(context.Background(), sub.ID)

	installFaults(f, failWrite(SubscriptionsFile, 1, storedErr("subscriptions write failed")))
	if err := os.WriteFile(path, []byte(feedTrojan), 0o600); err != nil {
		t.Fatalf("rewrite feed: %v", err)
	}
	if _, err := f.mgr.Update(context.Background(), sub.ID); err == nil {
		t.Fatal("expected an error")
	}
	after, _ := f.mgr.Servers(context.Background(), sub.ID)
	if len(after) != len(before) {
		t.Fatalf("server count = %d, want %d", len(after), len(before))
	}
	for i := range before {
		if before[i].ID != after[i].ID {
			t.Fatalf("server IDs changed after a failed update")
		}
	}
}

func TestUpdateOverrideFailureRevertsTheReplacement(t *testing.T) {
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

	installFaults(f, failWrite(config.CandidateFileName, 1, storedErr("candidate write failed")))
	f.nowTime = f.nowTime.Add(time.Minute)
	if err := os.WriteFile(path, []byte(feedTrojan+"\n"+feedVLESS), 0o600); err != nil {
		t.Fatalf("rewrite feed: %v", err)
	}
	if _, err := f.mgr.Update(context.Background(), sub.ID); err == nil {
		t.Fatal("the update must fail when the override cannot be persisted")
	}

	after, _ := f.mgr.Servers(context.Background(), sub.ID)
	if len(after) != len(before) {
		t.Fatalf("server count = %d, want %d", len(after), len(before))
	}
	for i := range before {
		if before[i].ID != after[i].ID {
			t.Fatalf("the replacement was not reverted")
		}
	}
	cfg = readCandidate(t, f.store)
	if cfg.SelectionMode != config.SelectionManual || cfg.ManualServerID == nil || *cfg.ManualServerID != pinned {
		t.Fatalf("the manual override changed: %+v", cfg)
	}
	if confirmed := readSettings(t, f.store); confirmed.ManualServerID != nil {
		t.Fatalf("the confirmed settings were mutated: %+v", confirmed)
	}
	if _, err := f.mgr.Server(context.Background(), pinned); err != nil {
		t.Fatalf("the manual override points to a missing server: %v", err)
	}
}

func TestRemoveServersWriteFailureChangesNothing(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS)
	sub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	installFaults(f, failWrite(ServersFile, 1, storedErr("servers write failed")))
	if err := f.mgr.Remove(context.Background(), sub.ID); err == nil {
		t.Fatal("expected an error")
	}
	if servers, _ := f.mgr.Servers(context.Background(), sub.ID); len(servers) != 1 {
		t.Fatalf("servers were removed: %+v", servers)
	}
	if list, _ := f.mgr.List(context.Background()); len(list) != 1 {
		t.Fatalf("the subscription record was removed: %+v", list)
	}
}

func TestRemoveSubscriptionsWriteFailureRestoresServers(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS)
	sub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	installFaults(f, failWrite(SubscriptionsFile, 1, storedErr("subscriptions write failed")))
	if err := f.mgr.Remove(context.Background(), sub.ID); err == nil {
		t.Fatal("expected an error")
	}
	if servers, _ := f.mgr.Servers(context.Background(), sub.ID); len(servers) != 1 {
		t.Fatalf("servers were not restored: %+v", servers)
	}
}

func TestRemoveOverrideFailureRestoresTheSubscription(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS)
	sub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	servers, _ := f.mgr.Servers(context.Background(), sub.ID)
	cfg := readCandidate(t, f.store)
	pinned := servers[0].ID
	cfg.SelectionMode = config.SelectionManual
	cfg.ManualServerID = &pinned
	writeCandidate(t, f.store, cfg)

	installFaults(f, failWrite(config.CandidateFileName, 1, storedErr("candidate write failed")))
	if err := f.mgr.Remove(context.Background(), sub.ID); err == nil {
		t.Fatal("the removal must fail when the override cannot be reset")
	}
	if got, _ := f.mgr.Servers(context.Background(), sub.ID); len(got) != 1 {
		t.Fatalf("servers were not restored: %+v", got)
	}
	if list, _ := f.mgr.List(context.Background()); len(list) != 1 {
		t.Fatalf("the subscription record was not restored: %+v", list)
	}
	cfg = readCandidate(t, f.store)
	if cfg.SelectionMode != config.SelectionManual || cfg.ManualServerID == nil || *cfg.ManualServerID != pinned {
		t.Fatalf("the manual override was lost: %+v", cfg)
	}
}

func TestSetAutoUpdateDoesNotTouchCrontabOrConfirmed(t *testing.T) {
	f := newFixture(t, nil)
	f.mgr.crontabPath = filepath.Join(f.root, "missing", "crontab")

	if err := f.mgr.SetAutoUpdate(context.Background(), true, 6); err != nil {
		t.Fatalf("candidate-only SetAutoUpdate must not depend on crontab: %v", err)
	}
	cfg := readSettings(t, f.store)
	if cfg.Subscription.Autoupdate.Enabled || cfg.Subscription.Autoupdate.IntervalHours != 24 {
		t.Fatalf("confirmed settings were mutated: %+v", cfg.Subscription.Autoupdate)
	}
	candidate := readCandidate(t, f.store)
	if !candidate.Subscription.Autoupdate.Enabled || candidate.Subscription.Autoupdate.IntervalHours != 6 {
		t.Fatalf("candidate policy = %+v", candidate.Subscription.Autoupdate)
	}
	policy, err := f.mgr.GetAutoUpdate(context.Background())
	if err != nil {
		t.Fatalf("GetAutoUpdate: %v", err)
	}
	if !policy.Enabled || !policy.NextRun.IsZero() {
		t.Fatalf("a pending candidate reports a schedule: %+v", policy)
	}
}

func TestAnchorSurvivesRestartAndKeepsTheSchedule(t *testing.T) {
	f := newFixture(t, nil)
	if err := f.mgr.SetAutoUpdate(context.Background(), true, 6); err != nil {
		t.Fatalf("SetAutoUpdate: %v", err)
	}
	confirmCandidate(t, f)
	if err := f.mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	first, err := f.mgr.GetAutoUpdate(context.Background())
	if err != nil {
		t.Fatalf("GetAutoUpdate: %v", err)
	}
	want := firstRun(f.nowTime, 6)
	if !first.NextRun.Equal(want) {
		t.Fatalf("next_run = %s, want %s", first.NextRun, want)
	}

	// Daemon restart before the first run: the schedule must not move and no
	// immediate run may appear.
	f.nowTime = f.nowTime.Add(time.Hour)
	restarted, err := New(Options{Store: f.store, CrontabPath: f.cron, Now: func() time.Time { return f.nowTime }})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := restarted.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	after, err := restarted.GetAutoUpdate(context.Background())
	if err != nil {
		t.Fatalf("GetAutoUpdate: %v", err)
	}
	if !after.NextRun.Equal(want) {
		t.Fatalf("a restart moved the first run: %s, want %s", after.NextRun, want)
	}

	// A reboot after the first run keeps the interval; the entry is unchanged.
	cronBefore, err := os.ReadFile(f.cron)
	if err != nil {
		t.Fatalf("read crontab: %v", err)
	}
	f.nowTime = want.Add(time.Minute)
	rebooted, err := New(Options{Store: f.store, CrontabPath: f.cron, Now: func() time.Time { return f.nowTime }})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := rebooted.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	cronAfter, err := os.ReadFile(f.cron)
	if err != nil {
		t.Fatalf("read crontab: %v", err)
	}
	if string(cronBefore) != string(cronAfter) {
		t.Fatalf("the crontab changed after a restart: %q -> %q", cronBefore, cronAfter)
	}
	policy, err := rebooted.GetAutoUpdate(context.Background())
	if err != nil {
		t.Fatalf("GetAutoUpdate: %v", err)
	}
	if !policy.NextRun.Equal(want.Add(6 * time.Hour)) {
		t.Fatalf("next_run after the first run = %s", policy.NextRun)
	}
}
