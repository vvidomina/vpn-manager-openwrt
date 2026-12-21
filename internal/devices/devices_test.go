package devices

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

type fakeSource struct {
	name   string
	status string
	reason string
	obs    []Observation
	err    error
}

func (f fakeSource) Name() string { return f.name }
func (f fakeSource) Collect(context.Context) (SourceResult, error) {
	if f.err != nil {
		return SourceResult{}, f.err
	}
	status := f.status
	if status == "" {
		status = SourceOK
	}
	return SourceResult{Name: f.name, Status: status, Reason: f.reason, Observations: f.obs}, nil
}

func newTestManager(t *testing.T, sources ...Source) (*Manager, *storage.Store) {
	t.Helper()
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureRoot(storage.DirMode); err != nil {
		t.Fatal(err)
	}
	m, err := New(Options{Store: st, Sources: sources})
	if err != nil {
		t.Fatal(err)
	}
	return m, st
}

func TestCanonicalMACValidation(t *testing.T) {
	ok := []string{
		"AA:BB:CC:DD:EE:FF",
		" aa-bb-cc-dd-ee-ff ",
		"02:00:00:00:00:01", // locally administered unicast
	}
	for _, raw := range ok {
		got, err := CanonicalMAC(raw)
		if err != nil {
			t.Fatalf("CanonicalMAC(%q): %v", raw, err)
		}
		if got != strings.ToLower(strings.ReplaceAll(raw, "-", ":")) && raw != " aa-bb-cc-dd-ee-ff " {
			t.Fatalf("CanonicalMAC(%q) = %q", raw, got)
		}
	}
	bad := []string{
		"", "aa:bb:cc:dd:ee", "aa:bb:cc:dd:ee:fff", "aa:bb:cc:dd:ee:gg",
		"01:00:5e:00:00:01", // multicast
		"ff:ff:ff:ff:ff:ff", // broadcast
		"00:00:00:00:00:00", // zero
		"aa:bb:cc:dd:ee-ff", // mixed separators
		"aa:bb:cc:dd:ee:ff:00",
	}
	for _, raw := range bad {
		if _, err := CanonicalMAC(raw); err == nil {
			t.Fatalf("CanonicalMAC(%q) accepted", raw)
		}
	}
	if got, err := CanonicalMAC(" aa-bb-cc-dd-ee-ff "); err != nil || got != "aa:bb:cc:dd:ee:ff" {
		t.Fatalf("normalized hyphen MAC = %q, %v", got, err)
	}
}

func TestLabelValidation(t *testing.T) {
	if got, err := ValidateLabel("  TV  "); err != nil || got != "TV" {
		t.Fatalf("valid label = %q, %v", got, err)
	}
	if got, err := ValidateLabel(""); err != nil || got != "" {
		t.Fatalf("empty label = %q, %v", got, err)
	}
	for _, raw := range []string{strings.Repeat("a", 65), "bad\x00label", "line\nbreak", string([]byte{0xff})} {
		if _, err := ValidateLabel(raw); err == nil {
			t.Fatalf("invalid label %q accepted", raw)
		}
	}
}

func TestIdentityDiscoveryAndClassification(t *testing.T) {
	const mac = "aa:bb:cc:dd:ee:ff"
	src := fakeSource{name: "mixed", obs: []Observation{
		{MAC: "AA-BB-CC-DD-EE-FF", IP: "192.168.1.20", Hostname: "tv.lan", Kind: KindDHCP},
		{MAC: mac, Kind: KindWiFi, Fresh: true},
		{MAC: mac, IP: "192.168.1.9", Kind: KindDHCP},
		{MAC: "invalid", Kind: KindDHCP},
	}}
	m, st := newTestManager(t, src)
	res, err := m.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 {
		t.Fatalf("duplicate observations must merge: %+v", res.Items)
	}
	it := res.Items[0]
	if it.MAC != mac || it.Presence != PresenceOnline || it.Section != "online" || it.Deletable {
		t.Fatalf("unexpected item: %+v", it)
	}
	if it.IP != "192.168.1.9" || it.Hostname != "tv.lan" || it.DisplayName != "tv.lan" {
		t.Fatalf("metadata resolution: %+v", it)
	}

	// A different locally administered MAC creates a new record.
	res, err = m.List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 {
		t.Fatalf("repeated list created duplicates: %+v", res.Items)
	}

	// Rename changes display name only.
	it, err = m.Rename(context.Background(), "AA:BB:CC:DD:EE:FF", " Living room TV ", Meta{Actor: "tester", Source: "api"})
	if err != nil {
		t.Fatal(err)
	}
	if it.Label != "Living room TV" || it.DisplayName != "Living room TV" || it.MAC != mac || it.Mode != ModeFollow {
		t.Fatalf("rename changed identity or mode: %+v", it)
	}
	if _, err := m.SetMode(context.Background(), mac, "always_direct", Meta{Actor: "tester", Source: "api"}); err != nil {
		t.Fatal(err)
	}
	assign, err := m.Resolve(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(assign) != 1 || assign[0].Mode != ModeAlwaysDirect {
		t.Fatalf("Resolve = %+v", assign)
	}
	raw, _ := st.Read(DevicesFile)
	if strings.Contains(string(raw), "temp_direct") || strings.Contains(string(raw), "expires") || strings.Contains(string(raw), "last_seen") {
		t.Fatalf("persistent file contains forbidden transient/temporary fields: %s", raw)
	}
}

func TestDiscoveryHintsAndSourceFailures(t *testing.T) {
	const mac = "aa:bb:cc:dd:ee:01"
	ctx := context.Background()

	// DHCP and dynamic bridge FDB alone do not prove online.
	m, _ := newTestManager(t, fakeSource{name: "all", obs: []Observation{
		{MAC: mac, IP: "192.168.1.2", Kind: KindDHCP},
		{MAC: mac, Kind: KindFDB, Fresh: false},
	}})
	res, err := m.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Discovery.State != DiscoveryComplete || len(res.Items) != 1 ||
		res.Items[0].Presence != PresenceOffline || res.Items[0].Section != "offline" {
		t.Fatalf("hints alone must be offline: %+v", res)
	}

	// Stale neighbour is a hint only.
	m, _ = newTestManager(t, fakeSource{name: "neighbors", obs: []Observation{
		{MAC: mac, IP: "192.168.1.2", Kind: KindNeighborHint, Fresh: false},
	}})
	res, _ = m.List(ctx)
	if res.Items[0].Presence != PresenceOffline {
		t.Fatalf("stale neighbour must not prove online: %+v", res.Items[0])
	}

	// A failed source produces unknown, never offline, and does not delete records.
	m, _ = newTestManager(t,
		fakeSource{name: "dhcp_leases", obs: []Observation{{MAC: mac, Kind: KindDHCP}}},
		fakeSource{name: "wifi", status: SourceUnavailable, reason: "call_failed"},
	)
	res, err = m.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Discovery.State != DiscoveryDegraded || len(res.Items) != 1 ||
		res.Items[0].Presence != PresenceUnknown || res.Items[0].Section != "offline" || res.Items[0].Deletable {
		t.Fatalf("source failure classification: %+v", res)
	}
	if err := m.Delete(ctx, mac, Meta{}); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("delete unknown must conflict: %v", err)
	}

	// Successful empty source is complete and empty, not degraded.
	m, _ = newTestManager(t, fakeSource{name: "neighbors", status: SourceOK})
	res, err = m.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if res.Discovery.State != DiscoveryComplete || len(res.Items) != 0 {
		t.Fatalf("empty source: %+v", res)
	}

	// Optional bridge tool absent is limited, not degraded.
	m, _ = newTestManager(t, fakeSource{name: "bridge_fdb", status: SourceNotInstalled, reason: "optional_tool_absent"})
	res, _ = m.List(ctx)
	if res.Discovery.State != DiscoveryLimited {
		t.Fatalf("optional absent state = %q", res.Discovery.State)
	}
}

func TestOnlineDeleteConflictAndOfflineRediscoveryDefaults(t *testing.T) {
	const mac = "aa:bb:cc:dd:ee:02"
	ctx := context.Background()
	online := fakeSource{name: "wifi", obs: []Observation{{MAC: mac, Kind: KindWiFi, Fresh: true}}}
	m, st := newTestManager(t, online)
	if _, err := m.List(ctx); err != nil {
		t.Fatal(err)
	}
	if err := m.Delete(ctx, mac, Meta{}); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("online delete = %v", err)
	}
	if _, err := m.Rename(ctx, mac, "Phone", Meta{}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SetMode(ctx, mac, "always_direct", Meta{}); err != nil {
		t.Fatal(err)
	}

	// Device goes offline: delete succeeds and rediscovery creates defaults.
	m.sources = []Source{fakeSource{name: "wifi"}}
	// Recreate manager with empty discovery source so the online observation disappears.
	st2, err := storage.New(filepath.Dir(filepath.Join(st.Root())))
	if err != nil {
		t.Fatal(err)
	}
	_ = st2
	// Mutate source through a new manager over the same persistent directory.
	stOffline, err := storage.New(st.Root())
	if err != nil {
		t.Fatal(err)
	}
	m2, err := New(Options{Store: stOffline, Sources: []Source{fakeSource{name: "wifi"}}})
	if err != nil {
		t.Fatal(err)
	}
	// Before deleting, verify file still exists after failed online attempt.
	if _, err := stOffline.Read(DevicesFile); err != nil {
		t.Fatalf("online delete changed file: %v", err)
	}
	if err := m2.Delete(ctx, mac, Meta{Actor: "admin", Source: "luci"}); err != nil {
		t.Fatalf("offline delete: %v", err)
	}
	m3, _ := New(Options{Store: stOffline, Sources: []Source{fakeSource{name: "wifi", obs: []Observation{{MAC: mac, Kind: KindWiFi, Fresh: true}}}}})
	res, err := m3.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 || res.Items[0].Label != "" || res.Items[0].Mode != ModeFollow {
		t.Fatalf("rediscovery must create defaults: %+v", res.Items)
	}
}

func TestListDoesNotWriteOnDynamicChanges(t *testing.T) {
	const mac = "aa:bb:cc:dd:ee:03"
	ctx := context.Background()
	src := &fakeSource{name: "wifi", obs: []Observation{{MAC: mac, Kind: KindWiFi, Fresh: true}}}
	m, st := newTestManager(t, src)
	if _, err := m.List(ctx); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(st.Root(), DevicesFile))
	if err != nil {
		t.Fatal(err)
	}
	infoBefore, _ := os.Stat(filepath.Join(st.Root(), DevicesFile))
	// Change IP/hostname and online flag on refresh; persisted bytes must stay stable.
	src.obs = []Observation{{MAC: mac, IP: "192.168.1.55", Hostname: "new-name", Kind: KindDHCP}}
	for i := 0; i < 3; i++ {
		if _, err := m.List(ctx); err != nil {
			t.Fatal(err)
		}
	}
	after, _ := os.ReadFile(filepath.Join(st.Root(), DevicesFile))
	if string(before) != string(after) {
		t.Fatalf("dynamic list refresh rewrote devices.json:\n%s\n%s", before, after)
	}
	infoAfter, _ := os.Stat(filepath.Join(st.Root(), DevicesFile))
	if !infoAfter.ModTime().Equal(infoBefore.ModTime()) {
		t.Fatalf("devices.json modtime changed on list")
	}
}

func TestRenamingAndSetModeIdempotenceAndValidation(t *testing.T) {
	const mac = "aa:bb:cc:dd:ee:04"
	ctx := context.Background()
	audits := 0
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	m, err := New(Options{
		Store:   st,
		Sources: []Source{fakeSource{name: "wifi", obs: []Observation{{MAC: mac, Kind: KindWiFi, Fresh: true}}}},
		Audit: func(context.Context, AuditEntry) error {
			audits++
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.List(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SetMode(ctx, mac, "default", Meta{}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("invalid mode = %v", err)
	}
	if _, err := m.Rename(ctx, mac, "bad\x00", Meta{}); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("invalid label = %v", err)
	}
	if _, err := m.Rename(ctx, "aa:bb:cc:dd:ee:99", "x", Meta{}); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("missing device = %v", err)
	}
	if audits != 0 {
		t.Fatalf("failed operations audited: %d", audits)
	}
	if _, err := m.Rename(ctx, mac, "TV", Meta{Actor: "u", Source: "api"}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Rename(ctx, mac, "TV", Meta{Actor: "u", Source: "api"}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SetMode(ctx, mac, "always_direct", Meta{Actor: "u", Source: "api"}); err != nil {
		t.Fatal(err)
	}
	if _, err := m.SetMode(ctx, mac, "always_direct", Meta{Actor: "u", Source: "api"}); err != nil {
		t.Fatal(err)
	}
	if audits != 2 {
		t.Fatalf("audit entries = %d, want 2", audits)
	}
}

func TestDeviceLimitAndNoEviction(t *testing.T) {
	ctx := context.Background()
	obs := make([]Observation, 0, MaxDevices+1)
	for i := 0; i < MaxDevices+1; i++ {
		mac := "02:00:00:" + hexByte((i>>16)&0xff) + ":" + hexByte((i>>8)&0xff) + ":" + hexByte(i&0xff)
		obs = append(obs, Observation{MAC: mac, Kind: KindWiFi, Fresh: true})
	}
	m, st := newTestManager(t, fakeSource{name: "wifi", obs: obs})
	res, err := m.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Discovery.LimitReached || res.Discovery.LimitError != string(vmerrors.CodeDeviceLimit) {
		t.Fatalf("limit not reported: %+v", res.Discovery)
	}
	if len(res.Items) != MaxDevices {
		t.Fatalf("records = %d, want %d", len(res.Items), MaxDevices)
	}
	raw, _ := st.Read(DevicesFile)
	var doc storedDocument
	if err := json.Unmarshal(raw, &doc); err != nil || len(doc.Devices) != MaxDevices {
		t.Fatalf("stored devices = %d, err=%v", len(doc.Devices), err)
	}
}

func hexByte(i int) string {
	const hex = "0123456789abcdef"
	return string([]byte{hex[(i>>4)&0xf], hex[i&0xf]})
}

func TestPersistenceMigrationAndMalformedHandling(t *testing.T) {
	ctx := context.Background()
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	m, _ := New(Options{Store: st, Sources: []Source{fakeSource{name: "wifi"}}})

	// Missing file: valid empty list and no file created.
	res, err := m.List(ctx)
	if err != nil || len(res.Items) != 0 {
		t.Fatalf("missing file: %+v, %v", res, err)
	}
	if _, err := st.Exists(DevicesFile); err != nil {
		t.Fatal(err)
	} else if exists, _ := st.Exists(DevicesFile); exists {
		t.Fatal("list created devices.json for an empty device set")
	}

	// Old documented v1 file with obsolete fields: safe migration, backup preserved.
	old := `{"devices":[
	  {"id":"AA-BB-CC-DD-EE-10","label":" TV ","mode":"default","group":"media","profile_id":"prf_x","first_seen":"2026-01-01T00:00:00Z","last_seen":"2026-01-02T00:00:00Z","temp_direct":{"expires":"2026-01-03T00:00:00Z"}},
	  {"id":"02:00:00:00:00:11","label":"","mode":"always_direct","group":null,"profile_id":null}
	]}` + "\n"
	if err := st.WriteAtomic(DevicesFile, []byte(old), storage.FileMode); err != nil {
		t.Fatal(err)
	}
	assign, err := m.Resolve(ctx)
	if err != nil {
		t.Fatalf("migrate valid old file: %v", err)
	}
	if len(assign) != 2 || assign[0].MAC != "02:00:00:00:00:11" || assign[0].Mode != ModeAlwaysDirect ||
		assign[1].MAC != "aa:bb:cc:dd:ee:10" || assign[1].Mode != ModeFollow {
		t.Fatalf("migrated assignments: %+v", assign)
	}
	raw, _ := st.Read(DevicesFile)
	if !strings.Contains(string(raw), `"schema_version": 2`) || strings.Contains(string(raw), "temp_direct") || strings.Contains(string(raw), "group") {
		t.Fatalf("migrated file: %s", raw)
	}
	if b, err := st.Read(MigrationBackupFile); err != nil || string(b) != old {
		t.Fatalf("migration backup missing or changed: %v", err)
	}
	// Labels preserved, and mode always_direct preserved for second record.
	res, err = m.List(ctx)
	if err != nil || len(res.Items) != 2 {
		t.Fatalf("list after migration: %+v, %v", res, err)
	}
	for _, it := range res.Items {
		if it.MAC == "02:00:00:00:00:11" && it.Mode != ModeAlwaysDirect {
			t.Fatalf("always_direct lost: %+v", it)
		}
		if it.MAC == "aa:bb:cc:dd:ee:10" && it.Label != "TV" {
			t.Fatalf("label lost: %+v", it)
		}
	}

	// Malformed/ambiguous files are refused and never overwritten.
	badFiles := []string{
		`{"schema_version":2,"devices":[{"id":"aa:bb:cc:dd:ee:01","label":"a","mode":"follow"},{"id":"aa:bb:cc:dd:ee:01","label":"b","mode":"follow"}]}`,
		`{"schema_version":2,"devices":[{"id":"aa:bb:cc:dd:ee:01","label":"a","mode":"temp"}]}`,
		`{"schema_version":2,"devices":[{"id":"aa:bb:cc:dd:ee:01","label":"a","mode":"follow","group":"x"}]}`,
		`{"schema_version":99,"devices":[]}`,
		`{"devices":[{"id":"aa:bb:cc:dd:ee:01","mode":"bogus"}]}`,
		`{"schema_version":2,"devices":[],"devices":[]}`,
		`{"schema_version":2,"devices":[{"id":"aa:bb:cc:dd:ee:01","id":"aa:bb:cc:dd:ee:02","mode":"follow"}]}`,
		`{"devices":[{"id":"aa:bb:cc:dd:ee:01","id":"aa:bb:cc:dd:ee:02","mode":"follow"}]}`,
		`{not json`,
	}
	for _, bad := range badFiles {
		stBad, _ := storage.New(t.TempDir())
		_ = stBad.EnsureRoot(storage.DirMode)
		_ = stBad.WriteAtomic(DevicesFile, []byte(bad), storage.FileMode)
		mb, _ := New(Options{Store: stBad, Sources: []Source{fakeSource{name: "wifi"}}})
		if _, err := mb.List(ctx); !vmerrors.Is(err, vmerrors.CodeStorage) {
			t.Fatalf("bad file accepted (%s): %v", bad, err)
		}
		got, _ := stBad.Read(DevicesFile)
		if string(got) != bad {
			t.Fatalf("bad file was overwritten: %s", got)
		}
	}
}

func TestProductionParsersAndSources(t *testing.T) {
	// DHCP lease format.
	obs := parseDHCPLeases("1700000000 AA:BB:CC:DD:EE:01 192.168.1.5 host.lan *\nbad line\n0 02:00:00:00:00:02 192.168.1.6 * *\n")
	if len(obs) != 2 || obs[0].MAC != "aa:bb:cc:dd:ee:01" || obs[0].Hostname != "host.lan" || obs[0].Fresh {
		t.Fatalf("DHCP parse: %+v", obs)
	}
	if obs[1].Hostname != "" {
		t.Fatalf("wildcard hostname kept: %+v", obs[1])
	}

	// Neighbor states and LAN scope.
	lan := map[string]bool{"br-lan": true, "lan1": true}
	nobs, err := parseNeighbors("192.168.1.5 dev br-lan lladdr aa:bb:cc:dd:ee:01 REACHABLE\n192.168.1.6 dev br-lan lladdr aa:bb:cc:dd:ee:02 STALE\n192.168.1.7 dev wan lladdr aa:bb:cc:dd:ee:03 REACHABLE\n", lan)
	if err != nil || len(nobs) != 2 || !nobs[0].Fresh || nobs[1].Fresh {
		t.Fatalf("neighbor parse: %+v, %v", nobs, err)
	}
	if _, err := parseNeighbors("garbage\n", lan); err == nil {
		t.Fatal("malformed neighbor output accepted")
	}

	// FDB dynamic entries are supporting evidence only, never fresh.
	fobs, err := parseBridgeFDB("aa:bb:cc:dd:ee:01 dev lan1 master br-lan dynamic\n02:00:00:00:00:02 dev lan1 master br-lan permanent\n02:00:00:00:00:03 dev lan1 master br-lan dynamic self\n33:33:00:00:00:01 dev br-lan self permanent\nnot-a-mac dev lan1 master br-lan dynamic\n")
	if err != nil || len(fobs) != 1 || fobs[0].Fresh || fobs[0].MAC != "aa:bb:cc:dd:ee:01" {
		t.Fatalf("FDB parse: %+v, %v", fobs, err)
	}

	// DHCP source missing/unreadable is unavailable, never an empty success.
	src := &DHCPLeasesSource{Path: filepath.Join(t.TempDir(), "missing")}
	r, err := src.Collect(context.Background())
	if err != nil || r.Status != SourceUnavailable {
		t.Fatalf("missing DHCP source: %+v, %v", r, err)
	}
	// Symlink lease file refused.
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	_ = os.WriteFile(target, []byte(""), 0600)
	link := filepath.Join(dir, "leases")
	if err := os.Symlink(target, link); err == nil {
		r, _ := (&DHCPLeasesSource{Path: link}).Collect(context.Background())
		if r.Status != SourceUnavailable {
			t.Fatalf("symlink DHCP source accepted: %+v", r)
		}
	}
}

func TestLanScopeFollowsSysfsSymlink(t *testing.T) {
	// OpenWrt exposes /sys/class/net/br-lan as a symlink to the bridge device
	// directory; both production sources must accept it.
	root := t.TempDir()
	realDir := filepath.Join(root, "real-br-lan")
	if err := os.MkdirAll(filepath.Join(realDir, "brif", "lan1"), 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "br-lan")
	if err := os.Symlink(realDir, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	set, ok := lanScope(link)
	if !ok || !set["br-lan"] || !set["lan1"] {
		t.Fatalf("symlink bridge scope: set=%v ok=%v", set, ok)
	}
	fdb := &BridgeFDBSource{BridgeBinary: filepath.Join(root, "no-bridge"), BridgePath: link}
	r, err := fdb.Collect(context.Background())
	if err != nil || r.Status != SourceNotInstalled {
		t.Fatalf("symlink bridge path rejected before tool check: %+v, %v", r, err)
	}
}

func TestBridgeFDBToolAbsentAndEmptySource(t *testing.T) {
	root := t.TempDir()
	bridgeDir := filepath.Join(root, "br-lan")
	if err := os.MkdirAll(filepath.Join(bridgeDir, "brif"), 0700); err != nil {
		t.Fatal(err)
	}
	src := &BridgeFDBSource{BridgeBinary: filepath.Join(root, "no-bridge"), BridgePath: bridgeDir}
	r, err := src.Collect(context.Background())
	if err != nil || r.Status != SourceNotInstalled {
		t.Fatalf("absent bridge tool: %+v, %v", r, err)
	}
	n := &NeighborsSource{IPPath: filepath.Join(root, "no-ip"), BridgePath: bridgeDir}
	r, err = n.Collect(context.Background())
	if err != nil || r.Status != SourceUnavailable {
		t.Fatalf("absent ip tool: %+v, %v", r, err)
	}
	empty := &DHCPLeasesSource{Path: writeTempFile(t, "")}
	r, err = empty.Collect(context.Background())
	if err != nil || r.Status != SourceOK || len(r.Observations) != 0 {
		t.Fatalf("empty DHCP source: %+v, %v", r, err)
	}
}

func writeTempFile(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(p, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

type fakeWiFiCaller struct {
	responses map[string]map[string]any
	errors    map[string]bool
}

func (f fakeWiFiCaller) Call(_ context.Context, object, method string, _ map[string]any) (map[string]any, error) {
	key := object + "." + method
	if f.errors[key] {
		return nil, context.DeadlineExceeded
	}
	if res, ok := f.responses[key]; ok {
		return res, nil
	}
	return nil, context.DeadlineExceeded
}

func TestWiFiSourceClassification(t *testing.T) {
	root := t.TempDir()
	// Empty sysfs plus iwinfo.devices lists wlan0; hostapd reports authorized
	// and unauthorized associated clients, iwinfo reports another client.
	caller := fakeWiFiCaller{responses: map[string]map[string]any{
		"iwinfo.devices": {"devices": []any{"wlan0"}},
		"hostapd.wlan0.get_clients": {"clients": map[string]any{
			"AA:BB:CC:DD:EE:01": map[string]any{"assoc": true, "authorized": true},
			"aa:bb:cc:dd:ee:02": map[string]any{"assoc": true, "authorized": false},
			"aa:bb:cc:dd:ee:03": map[string]any{"assoc": false, "authorized": true},
		}},
		"iwinfo.assoclist": {"results": []any{
			map[string]any{"mac": "AA-BB-CC-DD-EE-02"},
			map[string]any{"mac": "aa:bb:cc:dd:ee:04"},
		}},
	}}
	src := &WiFiSource{Caller: func() WiFiCaller { return caller }, Sysfs: root}
	res, err := src.Collect(context.Background())
	if err != nil || res.Status != SourceOK {
		t.Fatalf("wifi source: %+v, %v", res, err)
	}
	byMAC := map[string]Observation{}
	for _, o := range res.Observations {
		byMAC[o.MAC] = o
	}
	if !byMAC["aa:bb:cc:dd:ee:01"].Fresh || byMAC["aa:bb:cc:dd:ee:02"].Fresh ||
		!byMAC["aa:bb:cc:dd:ee:04"].Fresh {
		t.Fatalf("wifi freshness: %+v", byMAC)
	}
	if _, ok := byMAC["aa:bb:cc:dd:ee:03"]; ok {
		t.Fatalf("unassociated client must not be emitted: %+v", byMAC)
	}

	// All calls failing is unavailable, never an empty success.
	failRes, _ := (&WiFiSource{Caller: func() WiFiCaller {
		return fakeWiFiCaller{errors: map[string]bool{"iwinfo.devices": true, "iwinfo.assoclist": true, "hostapd.wlan0.get_clients": true}}
	}, Sysfs: root}).Collect(context.Background())
	if failRes.Status != SourceUnavailable {
		t.Fatalf("failing wifi source: %+v", failRes)
	}
	// A per-interface double failure is unavailable even when another
	// interface succeeded, so its clients cannot be marked offline.
	partial := fakeWiFiCaller{
		responses: map[string]map[string]any{
			"iwinfo.devices":            {"devices": []any{"wlan0", "wlan1"}},
			"hostapd.wlan0.get_clients": {"clients": map[string]any{}},
		},
		errors: map[string]bool{"hostapd.wlan1.get_clients": true, "iwinfo.assoclist": true},
	}
	partialRes, _ := (&WiFiSource{Caller: func() WiFiCaller { return partial }, Sysfs: root}).Collect(context.Background())
	if partialRes.Status != SourceUnavailable {
		t.Fatalf("partial interface failure must degrade wifi source: %+v", partialRes)
	}
	// nil caller is unavailable.
	nilRes, _ := (&WiFiSource{Sysfs: root}).Collect(context.Background())
	if nilRes.Status != SourceUnavailable {
		t.Fatalf("nil caller: %+v", nilRes)
	}
}

type blockingSource struct {
	started chan struct{}
	release chan struct{}
	calls   *int32
}

func (b blockingSource) Name() string { return "wifi" }
func (b blockingSource) Collect(ctx context.Context) (SourceResult, error) {
	atomic.AddInt32(b.calls, 1)
	select {
	case b.started <- struct{}{}:
	default:
	}
	select {
	case <-b.release:
		return SourceResult{Name: "wifi", Status: SourceOK}, nil
	case <-ctx.Done():
		return SourceResult{}, ctx.Err()
	}
}

func TestConcurrentListCoalescesRefresh(t *testing.T) {
	var calls int32
	src := blockingSource{started: make(chan struct{}, 1), release: make(chan struct{}), calls: &calls}
	m, _ := newTestManager(t, src)
	type outcome struct {
		res ListResult
		err error
	}
	results := make(chan outcome, 2)
	go func() {
		r, err := m.List(context.Background())
		results <- outcome{r, err}
	}()
	select {
	case <-src.started:
	case <-time.After(time.Second):
		t.Fatal("first list did not start discovery")
	}
	go func() {
		r, err := m.List(context.Background())
		results <- outcome{r, err}
	}()
	// Give the second caller time to join the in-flight refresh.
	time.Sleep(30 * time.Millisecond)
	m.flightMu.Lock()
	inFlight := m.flight != nil
	m.flightMu.Unlock()
	if !inFlight {
		t.Fatal("expected in-flight discovery while first list is blocked")
	}
	close(src.release)
	for i := 0; i < 2; i++ {
		select {
		case out := <-results:
			if out.err != nil {
				t.Fatalf("list error: %v", out.err)
			}
		case <-time.After(time.Second):
			t.Fatal("list did not return")
		}
	}
	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Fatalf("source called %d times, want 1 coalesced refresh", got)
	}
}

type hookedStore struct {
	inner *storage.Store
	hook  func(name string, data []byte, call int) (storage.WriteOutcome, error, bool)
	calls int
}

func (h *hookedStore) Read(name string) ([]byte, error) { return h.inner.Read(name) }

func (h *hookedStore) WriteAtomicOutcome(name string, data []byte, perm os.FileMode) (storage.WriteOutcome, error) {
	h.calls++
	call := h.calls
	if h.hook != nil {
		if outcome, err, handled := h.hook(name, data, call); handled {
			if outcome.Published() {
				if _, writeErr := h.inner.WriteAtomicOutcome(name, data, perm); writeErr != nil {
					return storage.WriteNotPublished, writeErr
				}
			}
			return outcome, err
		}
	}
	return h.inner.WriteAtomicOutcome(name, data, perm)
}

func publishedAuditErr() error {
	return vmerrors.Wrap(vmerrors.CodeStorage, "audit.write",
		fmt.Errorf("audit.jsonl: published, directory sync failed: %w", &storage.PublishError{Err: errors.New("directory fsync failed")}))
}

func newOutcomeManager(t *testing.T, auditErr *error, auditCalls *int) (*Manager, *storage.Store, *hookedStore) {
	t.Helper()
	const mac = "aa:bb:cc:dd:ee:06"
	st, err := storage.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureRoot(storage.DirMode); err != nil {
		t.Fatal(err)
	}
	m, err := New(Options{
		Store:   st,
		Sources: []Source{fakeSource{name: "wifi", obs: []Observation{{MAC: mac, Kind: KindWiFi, Fresh: true}}}},
		Audit: func(context.Context, AuditEntry) error {
			if auditCalls != nil {
				*auditCalls++
			}
			if auditErr != nil {
				return *auditErr
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	hook := &hookedStore{inner: st}
	m.store = hook
	return m, st, hook
}

func TestDeviceWriteOutcomeHandling(t *testing.T) {
	const mac = "aa:bb:cc:dd:ee:06"
	ctx := context.Background()

	t.Run("device published without confirmed durability and audit ok", func(t *testing.T) {
		calls := 0
		m, st, hook := newOutcomeManager(t, nil, &calls)
		hook.hook = func(name string, _ []byte, _ int) (storage.WriteOutcome, error, bool) {
			if name == DevicesFile {
				return storage.WritePublishedUnconfirmed, errors.New("directory fsync failed"), true
			}
			return 0, nil, false
		}
		_, err := m.Rename(ctx, mac, "TV", Meta{Actor: "alice", Source: "luci"})
		if !vmerrors.Is(err, vmerrors.CodeStorage) {
			t.Fatalf("published-unconfirmed rename = %v", err)
		}
		if !strings.Contains(err.Error(), "published and audited") || !strings.Contains(err.Error(), "durability") || strings.Contains(err.Error(), "cannot be written") {
			t.Fatalf("inaccurate published-unconfirmed error: %v", err)
		}
		if calls != 1 {
			t.Fatalf("audit calls = %d, want 1", calls)
		}
		raw, _ := st.Read(DevicesFile)
		if !strings.Contains(string(raw), `"label": "TV"`) {
			t.Fatalf("published device change missing: %s", raw)
		}
	})

	t.Run("device not published", func(t *testing.T) {
		calls := 0
		m, st, hook := newOutcomeManager(t, nil, &calls)
		before, _ := st.Read(DevicesFile)
		hook.hook = func(name string, _ []byte, _ int) (storage.WriteOutcome, error, bool) {
			if name == DevicesFile {
				return storage.WriteNotPublished, errors.New("rename failed"), true
			}
			return 0, nil, false
		}
		_, err := m.Rename(ctx, mac, "TV", Meta{})
		if !vmerrors.Is(err, vmerrors.CodeStorage) || !strings.Contains(err.Error(), "cannot be written") {
			t.Fatalf("not-published rename = %v", err)
		}
		if calls != 0 {
			t.Fatalf("audit must not run after not-published device write: %d", calls)
		}
		after, _ := st.Read(DevicesFile)
		if string(before) != string(after) {
			t.Fatal("not-published failure changed devices.json")
		}
	})

	t.Run("audit not written and restore confirmed", func(t *testing.T) {
		auditErr := errors.New("audit permission denied")
		calls := 0
		m, st, _ := newOutcomeManager(t, &auditErr, &calls)
		before, _ := st.Read(DevicesFile)
		_, err := m.Rename(ctx, mac, "TV", Meta{})
		if !vmerrors.Is(err, vmerrors.CodeStorage) {
			t.Fatalf("audit failure = %v", err)
		}
		if !strings.Contains(err.Error(), "previous device settings were restored") || strings.Contains(err.Error(), "was saved") {
			t.Fatalf("restored error text is inaccurate: %v", err)
		}
		if calls != 1 {
			t.Fatalf("audit calls = %d, want 1", calls)
		}
		after, _ := st.Read(DevicesFile)
		if string(before) != string(after) {
			t.Fatal("successful rollback did not restore devices.json")
		}
	})

	t.Run("audit not written and restore published without durability", func(t *testing.T) {
		auditErr := errors.New("audit permission denied")
		m, st, hook := newOutcomeManager(t, &auditErr, nil)
		before, _ := st.Read(DevicesFile)
		deviceWrites := 0
		hook.hook = func(name string, _ []byte, _ int) (storage.WriteOutcome, error, bool) {
			if name != DevicesFile {
				return 0, nil, false
			}
			deviceWrites++
			if deviceWrites == 2 {
				return storage.WritePublishedUnconfirmed, errors.New("directory fsync failed"), true
			}
			return 0, nil, false
		}
		_, err := m.Rename(ctx, mac, "TV", Meta{})
		if !vmerrors.Is(err, vmerrors.CodeStorage) || !strings.Contains(err.Error(), "restored but their durability is not confirmed") {
			t.Fatalf("restore unconfirmed error = %v", err)
		}
		after, _ := st.Read(DevicesFile)
		if string(before) != string(after) {
			t.Fatal("restore did not replace the device file")
		}
	})

	t.Run("audit not written and restore not published", func(t *testing.T) {
		auditErr := errors.New("audit permission denied")
		m, st, hook := newOutcomeManager(t, &auditErr, nil)
		deviceWrites := 0
		hook.hook = func(name string, _ []byte, _ int) (storage.WriteOutcome, error, bool) {
			if name != DevicesFile {
				return 0, nil, false
			}
			deviceWrites++
			if deviceWrites == 2 {
				return storage.WriteNotPublished, errors.New("rename failed"), true
			}
			return 0, nil, false
		}
		_, err := m.Rename(ctx, mac, "TV", Meta{})
		if !vmerrors.Is(err, vmerrors.CodeStorage) || !strings.Contains(err.Error(), "could not be rolled back") || !strings.Contains(err.Error(), "remains stored") {
			t.Fatalf("failed rollback error = %v", err)
		}
		if strings.Contains(err.Error(), "previous device settings were restored") {
			t.Fatalf("failed rollback falsely claims restoration: %v", err)
		}
		raw, _ := st.Read(DevicesFile)
		if !strings.Contains(string(raw), `"label": "TV"`) {
			t.Fatalf("failed rollback should leave the visible change: %s", raw)
		}
	})

	t.Run("audit published without confirmed durability keeps device change", func(t *testing.T) {
		auditErr := publishedAuditErr()
		m, st, _ := newOutcomeManager(t, &auditErr, nil)
		_, err := m.Rename(ctx, mac, "TV", Meta{})
		if !vmerrors.Is(err, vmerrors.CodeStorage) || !strings.Contains(err.Error(), "device change and audit entry were published") || !strings.Contains(err.Error(), "durability") {
			t.Fatalf("published audit error = %v", err)
		}
		raw, _ := st.Read(DevicesFile)
		if !strings.Contains(string(raw), `"label": "TV"`) {
			t.Fatalf("visible audit entry must not leave a rolled-back device change: %s", raw)
		}
	})

	t.Run("device and audit published without confirmed durability", func(t *testing.T) {
		auditErr := publishedAuditErr()
		m, _, hook := newOutcomeManager(t, &auditErr, nil)
		hook.hook = func(name string, _ []byte, _ int) (storage.WriteOutcome, error, bool) {
			if name == DevicesFile {
				return storage.WritePublishedUnconfirmed, errors.New("directory fsync failed"), true
			}
			return 0, nil, false
		}
		_, err := m.Rename(ctx, mac, "TV", Meta{})
		if !vmerrors.Is(err, vmerrors.CodeStorage) || !strings.Contains(err.Error(), "device change and audit entry were published") {
			t.Fatalf("double published-unconfirmed error = %v", err)
		}
	})

	t.Run("list registration published without confirmed durability", func(t *testing.T) {
		const newMAC = "aa:bb:cc:dd:ee:07"
		st, _ := storage.New(t.TempDir())
		_ = st.EnsureRoot(storage.DirMode)
		m, _ := New(Options{
			Store:   st,
			Sources: []Source{fakeSource{name: "wifi", obs: []Observation{{MAC: newMAC, Kind: KindWiFi, Fresh: true}}}},
		})
		m.store = &hookedStore{inner: st, hook: func(name string, _ []byte, _ int) (storage.WriteOutcome, error, bool) {
			if name == DevicesFile {
				return storage.WritePublishedUnconfirmed, errors.New("directory fsync failed"), true
			}
			return 0, nil, false
		}}
		_, err := m.List(ctx)
		if !vmerrors.Is(err, vmerrors.CodeStorage) || !strings.Contains(err.Error(), "published") || !strings.Contains(err.Error(), "durability") {
			t.Fatalf("list registration outcome error = %v", err)
		}
		raw, _ := st.Read(DevicesFile)
		if !strings.Contains(string(raw), newMAC) {
			t.Fatalf("published registration missing: %s", raw)
		}
	})
}

func TestMigrationWriteOutcomes(t *testing.T) {
	ctx := context.Background()
	const old = `{"devices":[{"id":"aa:bb:cc:dd:ee:20","label":"TV","mode":"default"}]}` + "\n"

	t.Run("backup not published keeps original", func(t *testing.T) {
		st, _ := storage.New(t.TempDir())
		_ = st.EnsureRoot(storage.DirMode)
		_ = st.WriteAtomic(DevicesFile, []byte(old), storage.FileMode)
		m, _ := New(Options{Store: st, Sources: []Source{fakeSource{name: "wifi"}}})
		m.store = &hookedStore{inner: st, hook: func(name string, _ []byte, _ int) (storage.WriteOutcome, error, bool) {
			if name == MigrationBackupFile {
				return storage.WriteNotPublished, errors.New("rename failed"), true
			}
			return 0, nil, false
		}}
		_, err := m.Resolve(ctx)
		if !vmerrors.Is(err, vmerrors.CodeStorage) || !strings.Contains(err.Error(), "backup failed") {
			t.Fatalf("backup failure = %v", err)
		}
		raw, _ := st.Read(DevicesFile)
		if string(raw) != old {
			t.Fatalf("backup failure changed devices.json: %s", raw)
		}
	})

	t.Run("backup published without durability stops migration", func(t *testing.T) {
		st, _ := storage.New(t.TempDir())
		_ = st.EnsureRoot(storage.DirMode)
		_ = st.WriteAtomic(DevicesFile, []byte(old), storage.FileMode)
		m, _ := New(Options{Store: st, Sources: []Source{fakeSource{name: "wifi"}}})
		m.store = &hookedStore{inner: st, hook: func(name string, _ []byte, _ int) (storage.WriteOutcome, error, bool) {
			if name == MigrationBackupFile {
				return storage.WritePublishedUnconfirmed, errors.New("directory fsync failed"), true
			}
			return 0, nil, false
		}}
		_, err := m.Resolve(ctx)
		if !vmerrors.Is(err, vmerrors.CodeStorage) || !strings.Contains(err.Error(), "backup was published") || !strings.Contains(err.Error(), "durability") {
			t.Fatalf("backup unconfirmed = %v", err)
		}
		raw, _ := st.Read(DevicesFile)
		if string(raw) != old {
			t.Fatalf("unconfirmed backup must not publish the migration: %s", raw)
		}
	})

	t.Run("migration publish without confirmed durability", func(t *testing.T) {
		st, _ := storage.New(t.TempDir())
		_ = st.EnsureRoot(storage.DirMode)
		_ = st.WriteAtomic(DevicesFile, []byte(old), storage.FileMode)
		m, _ := New(Options{Store: st, Sources: []Source{fakeSource{name: "wifi"}}})
		m.store = &hookedStore{inner: st, hook: func(name string, _ []byte, _ int) (storage.WriteOutcome, error, bool) {
			if name == DevicesFile {
				return storage.WritePublishedUnconfirmed, errors.New("directory fsync failed"), true
			}
			return 0, nil, false
		}}
		_, err := m.Resolve(ctx)
		if !vmerrors.Is(err, vmerrors.CodeStorage) || !strings.Contains(err.Error(), "migration was published") || !strings.Contains(err.Error(), "durability") {
			t.Fatalf("migration publish unconfirmed = %v", err)
		}
		raw, _ := st.Read(DevicesFile)
		if !strings.Contains(string(raw), `"schema_version": 2`) {
			t.Fatalf("published migration content missing: %s", raw)
		}
	})
}

func TestAuditFailureDoesNotHidePersistenceError(t *testing.T) {
	const mac = "aa:bb:cc:dd:ee:05"
	st, _ := storage.New(t.TempDir())
	_ = st.EnsureRoot(storage.DirMode)
	m, _ := New(Options{
		Store:   st,
		Sources: []Source{fakeSource{name: "wifi", obs: []Observation{{MAC: mac, Kind: KindWiFi, Fresh: true}}}},
		Audit: func(context.Context, AuditEntry) error {
			return os.ErrPermission
		},
	})
	_, _ = m.List(context.Background())
	before, err := st.Read(DevicesFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Rename(context.Background(), mac, "x", Meta{}); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("audit failure = %v", err)
	}
	after, err := st.Read(DevicesFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("audit failure left a partial device change: %s", after)
	}
}
