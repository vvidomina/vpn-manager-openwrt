package subscriptions

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const (
	feedVLESS  = "vless://" + testUUID + "@a.example:443?security=tls&sni=a.example#A"
	feedTrojan = "trojan://pass@b.example:443?security=tls&sni=b.example#B"
)

type fixture struct {
	mgr     *Manager
	store   *storage.Store
	cron    string
	root    string
	nowTime time.Time
}

func newFixture(t *testing.T, tweak func(*Options)) *fixture {
	t.Helper()
	root := t.TempDir()
	store, err := storage.New(root)
	if err != nil {
		t.Fatalf("storage.New: %v", err)
	}
	if err := store.EnsureRoot(storage.DirMode); err != nil {
		t.Fatalf("EnsureRoot: %v", err)
	}
	writeSettings(t, store, config.Default())
	f := &fixture{store: store, cron: filepath.Join(root, "crontab"), root: root, nowTime: time.Unix(1_800_000_000, 0)}
	opts := Options{
		Store:       store,
		CrontabPath: f.cron,
		Now:         func() time.Time { return f.nowTime },
	}
	if tweak != nil {
		tweak(&opts)
	}
	mgr, err := New(opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	f.mgr = mgr
	return f
}

func writeSettings(t *testing.T, store *storage.Store, cfg config.Config) {
	t.Helper()
	body, err := config.Marshal(cfg)
	if err != nil {
		t.Fatalf("config.Marshal: %v", err)
	}
	if err := store.WriteAtomic(SettingsFile, body, storage.FileMode); err != nil {
		t.Fatalf("write settings: %v", err)
	}
}

func readSettings(t *testing.T, store *storage.Store) config.Config {
	t.Helper()
	cfg, found, err := config.Load(store, SettingsFile)
	if err != nil || !found {
		t.Fatalf("config.Load: found=%v err=%v", found, err)
	}
	return cfg
}

func writeCandidate(t *testing.T, store *storage.Store, cfg config.Config) {
	t.Helper()
	body, err := config.MarshalCandidate(cfg)
	if err != nil {
		t.Fatalf("config.MarshalCandidate: %v", err)
	}
	if err := store.WriteAtomic(config.CandidateFileName, body, storage.FileMode); err != nil {
		t.Fatalf("write candidate: %v", err)
	}
}

func readCandidate(t *testing.T, store *storage.Store) config.Config {
	t.Helper()
	raw, err := store.Read(config.CandidateFileName)
	if err != nil {
		if vmerrors.Is(err, vmerrors.CodeNotFound) {
			return readSettings(t, store)
		}
		t.Fatalf("read candidate: %v", err)
	}
	cfg, err := config.ParseCandidate(raw)
	if err != nil {
		t.Fatalf("config.ParseCandidate: %v", err)
	}
	return cfg
}

// confirmCandidate simulates the future Commit publication so runtime-focused
// subscription tests can exercise confirmed behavior. S-3 tests assert that
// the user-facing setters never perform this step.
func confirmCandidate(t *testing.T, f *fixture) {
	t.Helper()
	writeSettings(t, f.store, readCandidate(t, f.store))
}

func writeFeed(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "feed.txt")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write feed: %v", err)
	}
	return path
}

// A daemon start with auto-update disabled must leave an already consistent
// crontab untouched: no flash write, no mtime change.
func TestStartDoesNotRewriteUnchangedCrontab(t *testing.T) {
	f := newFixture(t, nil)
	body := []byte("*/5 * * * * /usr/bin/true\n")
	if err := os.WriteFile(f.cron, body, 0o600); err != nil {
		t.Fatalf("write crontab: %v", err)
	}
	past := time.Unix(1_700_000_000, 0)
	if err := os.Chtimes(f.cron, past, past); err != nil {
		t.Fatalf("chtimes: %v", err)
	}
	if err := f.mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	info, err := os.Stat(f.cron)
	if err != nil {
		t.Fatalf("stat crontab: %v", err)
	}
	if !info.ModTime().Equal(past) {
		t.Fatalf("the crontab was rewritten on start: mtime %v", info.ModTime())
	}
	got, err := os.ReadFile(f.cron)
	if err != nil || string(got) != string(body) {
		t.Fatalf("crontab content changed: %q %v", got, err)
	}
}

// An absent crontab is not created when there is nothing to schedule.
func TestStartDoesNotCreateCrontabWhenDisabled(t *testing.T) {
	f := newFixture(t, nil)
	if err := f.mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if _, err := os.Stat(f.cron); !os.IsNotExist(err) {
		t.Fatalf("an empty crontab was created: %v", err)
	}
}

func TestAddFromLocalFile(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS+"\n"+feedTrojan)

	sub, report, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if report.Accepted != 2 || report.Rejected != 0 {
		t.Fatalf("report = %+v", report)
	}
	if sub.ID == "" || sub.Servers != 2 || sub.State != StateOK {
		t.Fatalf("subscription = %+v", sub)
	}

	list, err := f.mgr.List(context.Background())
	if err != nil || len(list) != 1 {
		t.Fatalf("List: %v %+v", err, list)
	}
	servers, err := f.mgr.Servers(context.Background(), sub.ID)
	if err != nil || len(servers) != 2 {
		t.Fatalf("Servers: %v %+v", err, servers)
	}
	if servers[0].UUID == "" {
		t.Fatalf("the stored server has no credential")
	}

	// The API view must not contain secrets.
	view := servers[0].View()
	if view.HasCredentials != true {
		t.Fatalf("view = %+v", view)
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(filepath.Join(f.root, ServersFile))
		if err != nil {
			t.Fatalf("stat servers.json: %v", err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("servers.json mode = %o", info.Mode().Perm())
		}
	}
}

func TestAddFromURL(t *testing.T) {
	f := newFixture(t, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(feedVLESS))
	}))
	defer srv.Close()

	sub, report, err := f.mgr.Add(context.Background(), Source{URL: srv.URL}, "Remote", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if report.Accepted != 1 || sub.Servers != 1 {
		t.Fatalf("sub=%+v report=%+v", sub, report)
	}
}

func TestAddHTTPErrorCreatesNothing(t *testing.T) {
	f := newFixture(t, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "nope", http.StatusInternalServerError)
	}))
	defer srv.Close()

	if _, _, err := f.mgr.Add(context.Background(), Source{URL: srv.URL}, "Bad", false); err == nil {
		t.Fatalf("expected an error")
	}
	list, _ := f.mgr.List(context.Background())
	if len(list) != 0 {
		t.Fatalf("a failed add created a subscription: %+v", list)
	}
}

func TestAddOversizedResponse(t *testing.T) {
	f := newFixture(t, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("a", maxFeedBytes+16)))
	}))
	defer srv.Close()

	_, _, err := f.mgr.Add(context.Background(), Source{URL: srv.URL}, "Big", false)
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("err = %v", err)
	}
}

func TestAddTimeout(t *testing.T) {
	f := newFixture(t, func(o *Options) {
		o.HTTPClient = &http.Client{Timeout: 50 * time.Millisecond}
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(300 * time.Millisecond)
		_, _ = w.Write([]byte(feedVLESS))
	}))
	defer srv.Close()

	_, _, err := f.mgr.Add(context.Background(), Source{URL: srv.URL}, "Slow", false)
	if !vmerrors.Is(err, vmerrors.CodeTimeout) {
		t.Fatalf("err = %v, want timeout", err)
	}
}

func TestAddEmptyFeedCreatesNothing(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, "# only a comment\n\n")
	if _, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Empty", false); err == nil {
		t.Fatalf("expected an error")
	}
	list, _ := f.mgr.List(context.Background())
	if len(list) != 0 {
		t.Fatalf("an empty feed created a subscription")
	}
}

func TestAddRejectsBothSources(t *testing.T) {
	f := newFixture(t, nil)
	if _, _, err := f.mgr.Add(context.Background(), Source{URL: "https://example.com/x", File: "/tmp/x"}, "X", false); err == nil {
		t.Fatalf("expected an error")
	}
}

func TestUpdateReplacesSetAndPreservesOverride(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS+"\n"+feedTrojan)
	sub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	before, _ := f.mgr.Servers(context.Background(), sub.ID)
	pinned := before[0]

	cfg := readCandidate(t, f.store)
	id := pinned.ID
	cfg.SelectionMode = config.SelectionManual
	cfg.ManualServerID = &id
	writeCandidate(t, f.store, cfg)

	// Reordered feed: the pinned configuration is still present.
	if err := os.WriteFile(path, []byte(feedTrojan+"\n"+feedVLESS), 0o600); err != nil {
		t.Fatalf("rewrite feed: %v", err)
	}
	f.nowTime = f.nowTime.Add(time.Minute)
	report, err := f.mgr.Update(context.Background(), sub.ID)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if report.Accepted != 2 {
		t.Fatalf("report = %+v", report)
	}
	after, _ := f.mgr.Servers(context.Background(), sub.ID)
	if len(after) != 2 {
		t.Fatalf("servers = %d", len(after))
	}
	if after[0].ID == pinned.ID || after[1].ID == pinned.ID {
		t.Fatalf("the replacement kept an old server ID")
	}
	cfg = readCandidate(t, f.store)
	if cfg.SelectionMode != config.SelectionManual || cfg.ManualServerID == nil {
		t.Fatalf("override was not preserved: %+v", cfg)
	}
	if confirmed := readSettings(t, f.store); confirmed.SelectionMode != config.SelectionAuto || confirmed.ManualServerID != nil {
		t.Fatalf("the confirmed selection was mutated: %+v", confirmed)
	}
	var rebound *Server
	for i := range after {
		if after[i].ID == *cfg.ManualServerID {
			rebound = &after[i]
		}
	}
	if rebound == nil {
		t.Fatalf("manual_server_id does not reference the new set")
	}
	if !MatchesConfig(pinned, *rebound) {
		t.Fatalf("the override was rebound to a different configuration")
	}
}

func TestUpdateResetsOverrideWhenServerIsGone(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS+"\n"+feedTrojan)
	sub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	before, _ := f.mgr.Servers(context.Background(), sub.ID)
	cfg := readCandidate(t, f.store)
	id := before[0].ID
	cfg.SelectionMode = config.SelectionManual
	cfg.ManualServerID = &id
	writeCandidate(t, f.store, cfg)

	if err := os.WriteFile(path, []byte(feedTrojan), 0o600); err != nil {
		t.Fatalf("rewrite feed: %v", err)
	}
	if _, err := f.mgr.Update(context.Background(), sub.ID); err != nil {
		t.Fatalf("Update: %v", err)
	}
	cfg = readCandidate(t, f.store)
	if cfg.SelectionMode != config.SelectionAuto || cfg.ManualServerID != nil {
		t.Fatalf("override was not reset: %+v", cfg)
	}
}

func TestUpdateDoesNotRebindOverrideFromAnotherSubscription(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS)
	first, _, err := f.mgr.Add(context.Background(), Source{File: path}, "One", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	f.nowTime = f.nowTime.Add(time.Second)
	second, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Two", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	servers, _ := f.mgr.Servers(context.Background(), first.ID)
	pinnedID := servers[0].ID
	cfg := readCandidate(t, f.store)
	cfg.SelectionMode = config.SelectionManual
	cfg.ManualServerID = &pinnedID
	writeCandidate(t, f.store, cfg)

	if _, err := f.mgr.Update(context.Background(), second.ID); err != nil {
		t.Fatalf("Update: %v", err)
	}
	cfg = readCandidate(t, f.store)
	if cfg.SelectionMode != config.SelectionManual || cfg.ManualServerID == nil || *cfg.ManualServerID != pinnedID {
		t.Fatalf("an override into another subscription was changed: %+v", cfg)
	}
}

func TestUpdateFailurePreservesPreviousSet(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS+"\n"+feedTrojan)
	sub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	before, _ := f.mgr.Servers(context.Background(), sub.ID)

	if err := os.WriteFile(path, []byte("ss://unsupported@x.example:1#X"), 0o600); err != nil {
		t.Fatalf("rewrite feed: %v", err)
	}
	if _, err := f.mgr.Update(context.Background(), sub.ID); err == nil {
		t.Fatalf("expected an error")
	}
	after, _ := f.mgr.Servers(context.Background(), sub.ID)
	if len(after) != len(before) {
		t.Fatalf("the server set changed on failure: %d -> %d", len(before), len(after))
	}
	for i := range before {
		if before[i].ID != after[i].ID {
			t.Fatalf("server IDs changed on failure")
		}
	}
	list, _ := f.mgr.List(context.Background())
	if list[0].State != StateFailed {
		t.Fatalf("state = %q", list[0].State)
	}
}

func TestRemoveDeletesServers(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS)
	sub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := f.mgr.Remove(context.Background(), sub.ID); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	servers, _ := f.mgr.Servers(context.Background(), "")
	if len(servers) != 0 {
		t.Fatalf("servers remain: %+v", servers)
	}
	if err := f.mgr.Remove(context.Background(), sub.ID); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("second Remove: %v", err)
	}
}

func TestReorder(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS)
	first, _, err := f.mgr.Add(context.Background(), Source{File: path}, "One", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	f.nowTime = f.nowTime.Add(time.Second)
	second, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Two", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := f.mgr.Reorder(context.Background(), []string{second.ID, first.ID}); err != nil {
		t.Fatalf("Reorder: %v", err)
	}
	list, _ := f.mgr.List(context.Background())
	if list[0].ID != second.ID || list[1].ID != first.ID {
		t.Fatalf("order = %+v", list)
	}
	if err := f.mgr.Reorder(context.Background(), []string{first.ID}); err == nil {
		t.Fatalf("a partial list must be rejected")
	}
}

func readManagedSchedule(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read crontab: %v", err)
	}
	text := string(data)
	if strings.Count(text, cronMarker) != 1 {
		t.Fatalf("crontab must hold exactly one managed line: %q", text)
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, cronMarker) {
			fields := strings.Fields(line)
			if len(fields) < 5 {
				t.Fatalf("managed line = %q", line)
			}
			return strings.Join(fields[:5], " ")
		}
	}
	t.Fatalf("no managed line in %q", text)
	return ""
}

func TestAutoUpdateCandidateAndCommittedLifecycle(t *testing.T) {
	f := newFixture(t, nil)
	if err := f.mgr.SetAutoUpdate(context.Background(), true, 6); err != nil {
		t.Fatalf("SetAutoUpdate: %v", err)
	}
	// The setter edits only the candidate: no crontab entry appears until a
	// confirmed generation is active.
	if _, err := os.Stat(f.cron); !os.IsNotExist(err) {
		t.Fatalf("candidate-only auto-update touched crontab: %v", err)
	}
	if confirmed := readSettings(t, f.store); confirmed.Subscription.Autoupdate.Enabled {
		t.Fatalf("confirmed settings changed from a candidate edit: %+v", confirmed.Subscription.Autoupdate)
	}
	policy, err := f.mgr.GetAutoUpdate(context.Background())
	if err != nil {
		t.Fatalf("GetAutoUpdate: %v", err)
	}
	if !policy.Enabled || policy.IntervalHours != 6 || !policy.NextRun.IsZero() {
		t.Fatalf("pending policy = %+v, want enabled 6 without next_run", policy)
	}

	// Once the candidate is confirmed, startup applies the real crontab entry.
	confirmCandidate(t, f)
	if err := f.mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	anchor := firstRun(f.nowTime, 6)
	if got, want := readManagedSchedule(t, f.cron), scheduleFor(anchor, 6).String(); got != want {
		t.Fatalf("schedule = %q, want %q", got, want)
	}
	policy, err = f.mgr.GetAutoUpdate(context.Background())
	if err != nil {
		t.Fatalf("GetAutoUpdate: %v", err)
	}
	if !policy.NextRun.Equal(anchor) || !policy.NextRun.After(f.nowTime) {
		t.Fatalf("next_run = %s, anchor = %s", policy.NextRun, anchor)
	}

	// A later interval edit is candidate-only and leaves the active entry alone.
	f.nowTime = f.nowTime.Add(17 * time.Minute)
	if err := f.mgr.SetAutoUpdate(context.Background(), true, 12); err != nil {
		t.Fatalf("SetAutoUpdate: %v", err)
	}
	if got, want := readManagedSchedule(t, f.cron), scheduleFor(anchor, 6).String(); got != want {
		t.Fatalf("candidate edit changed the schedule = %q, want %q", got, want)
	}
	policy, _ = f.mgr.GetAutoUpdate(context.Background())
	if policy.IntervalHours != 12 || !policy.NextRun.IsZero() {
		t.Fatalf("pending interval policy = %+v", policy)
	}

	// Disabling and confirming removes the managed entry on startup.
	if err := f.mgr.SetAutoUpdate(context.Background(), false, 12); err != nil {
		t.Fatalf("SetAutoUpdate: %v", err)
	}
	confirmCandidate(t, f)
	if err := f.mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	data, _ := os.ReadFile(f.cron)
	if strings.Contains(string(data), cronMarker) {
		t.Fatalf("disabled auto-update left a cron line: %q", string(data))
	}
	policy, _ = f.mgr.GetAutoUpdate(context.Background())
	if !policy.NextRun.IsZero() {
		t.Fatalf("a disabled policy reports next_run %s", policy.NextRun)
	}

	if err := f.mgr.SetAutoUpdate(context.Background(), true, 5); err == nil {
		t.Fatalf("interval 5 must be rejected")
	}
}

func TestAutoUpdateKeepsOtherCronLines(t *testing.T) {
	f := newFixture(t, nil)
	if err := os.WriteFile(f.cron, []byte("0 3 * * * /usr/bin/other\n"), 0o600); err != nil {
		t.Fatalf("write crontab: %v", err)
	}
	if err := f.mgr.SetAutoUpdate(context.Background(), true, 24); err != nil {
		t.Fatalf("SetAutoUpdate: %v", err)
	}
	data, _ := os.ReadFile(f.cron)
	if strings.Contains(string(data), cronMarker) {
		t.Fatalf("a candidate-only change wrote the managed entry: %q", string(data))
	}
	confirmCandidate(t, f)
	if err := f.mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	data, _ = os.ReadFile(f.cron)
	if !strings.Contains(string(data), "/usr/bin/other") {
		t.Fatalf("an unrelated cron line was removed: %q", string(data))
	}
	if got, want := readManagedSchedule(t, f.cron), scheduleFor(firstRun(f.nowTime, 24), 24).String(); got != want {
		t.Fatalf("the 24-hour schedule is missing: %q, want %q", got, want)
	}
}

func TestAutoUpdatePolicyAndFirstRun(t *testing.T) {
	f := newFixture(t, nil)
	policy, err := f.mgr.GetAutoUpdate(context.Background())
	if err != nil {
		t.Fatalf("GetAutoUpdate: %v", err)
	}
	if policy.Enabled || policy.IntervalHours != 24 {
		t.Fatalf("default policy = %+v", policy)
	}
	if !policy.NextRun.IsZero() {
		t.Fatalf("a disabled policy must not publish a next run: %+v", policy)
	}
	if err := f.mgr.SetAutoUpdate(context.Background(), true, 6); err != nil {
		t.Fatalf("SetAutoUpdate: %v", err)
	}
	policy, err = f.mgr.GetAutoUpdate(context.Background())
	if err != nil {
		t.Fatalf("GetAutoUpdate: %v", err)
	}
	if !policy.Enabled || policy.IntervalHours != 6 || !policy.NextRun.IsZero() {
		t.Fatalf("candidate-only policy = %+v, want enabled 6 with no next_run", policy)
	}
	confirmCandidate(t, f)
	if err := f.mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	policy, err = f.mgr.GetAutoUpdate(context.Background())
	if err != nil {
		t.Fatalf("GetAutoUpdate: %v", err)
	}
	if !policy.NextRun.After(f.nowTime) {
		t.Fatalf("the first run must be in the future: %+v", policy)
	}
	if got, want := policy.NextRun, firstRun(f.nowTime, 6); !got.Equal(want) {
		t.Fatalf("first run = %s, want %s", got, want)
	}
}

func TestAutoupdateAllRunsOnce(t *testing.T) {
	f := newFixture(t, nil)
	body := feedVLESS
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()

	sub, _, err := f.mgr.Add(context.Background(), Source{URL: srv.URL}, "Remote", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if err := f.mgr.SetAutoUpdate(context.Background(), true, 6); err != nil {
		t.Fatalf("SetAutoUpdate: %v", err)
	}
	confirmCandidate(t, f)

	body = feedVLESS + "\n" + feedTrojan
	f.nowTime = f.nowTime.Add(6 * time.Hour)
	if err := f.mgr.AutoupdateAll(context.Background()); err != nil {
		t.Fatalf("AutoupdateAll: %v", err)
	}
	servers, _ := f.mgr.Servers(context.Background(), sub.ID)
	if len(servers) != 2 {
		t.Fatalf("scheduled update did not replace the set: %d", len(servers))
	}
	policy, _ := f.mgr.GetAutoUpdate(context.Background())
	if policy.LastRun.IsZero() {
		t.Fatalf("last_run was not recorded")
	}

	// Disabled policy performs no request.
	body = feedVLESS
	if err := f.mgr.SetAutoUpdate(context.Background(), false, 6); err != nil {
		t.Fatalf("SetAutoUpdate: %v", err)
	}
	confirmCandidate(t, f)
	if err := f.mgr.AutoupdateAll(context.Background()); err != nil {
		t.Fatalf("AutoupdateAll disabled: %v", err)
	}
	servers, _ = f.mgr.Servers(context.Background(), sub.ID)
	if len(servers) != 2 {
		t.Fatalf("a disabled policy changed the set")
	}
}

func TestReportHasNoSecrets(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS+"\nss://secret-token@x.example:1#X")
	sub, report, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if report.Rejected != 1 {
		t.Fatalf("report = %+v", report)
	}
	for _, reason := range report.Reasons {
		if strings.Contains(reason, "secret-token") || strings.Contains(reason, testUUID) {
			t.Fatalf("reason leaks a secret: %q", reason)
		}
	}
	stored, err := f.mgr.Report(context.Background(), sub.ID)
	if err != nil || stored.Accepted != 1 || stored.Rejected != 1 {
		t.Fatalf("Report: %v %+v", err, stored)
	}
}

func TestSymlinkImportIsRejected(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation needs privileges on Windows")
	}
	f := newFixture(t, nil)
	target := writeFeed(t, feedVLESS)
	link := filepath.Join(t.TempDir(), "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink: %v", err)
	}
	if _, _, err := f.mgr.Add(context.Background(), Source{File: link}, "Link", false); err == nil {
		t.Fatalf("a symlink import must be rejected")
	}
}
