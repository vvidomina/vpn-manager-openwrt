package subscriptions

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// The tests in this file pin a manual server selection and then fail a write
// after rename(). The new server set is already published in those outcomes, so
// the selection must follow the published set even though the operation returns
// a storage error.

func readStoredServers(t *testing.T, f *fixture) []storedServer {
	t.Helper()
	data, err := f.store.Read(ServersFile)
	if err != nil {
		t.Fatalf("read %s: %v", ServersFile, err)
	}
	var doc storedServers
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode %s: %v", ServersFile, err)
	}
	return doc.Servers
}

func readStoredSubscriptions(t *testing.T, f *fixture) storedSubscriptions {
	t.Helper()
	data, err := f.store.Read(SubscriptionsFile)
	if err != nil {
		t.Fatalf("read %s: %v", SubscriptionsFile, err)
	}
	var doc storedSubscriptions
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("decode %s: %v", SubscriptionsFile, err)
	}
	return doc
}

// serverByHost returns the published record for a host, so a test does not
// depend on the order of the feed.
func serverByHost(t *testing.T, servers []storedServer, host string) storedServer {
	t.Helper()
	for _, s := range servers {
		if s.Host == host {
			return s
		}
	}
	t.Fatalf("server for host %q is absent from servers.json", host)
	return storedServer{}
}

// pinSelection stores a manual selection and returns the pinned server.
func pinSelection(t *testing.T, f *fixture, servers []storedServer, id string) storedServer {
	t.Helper()
	var pinned storedServer
	found := false
	for _, s := range servers {
		if s.ID == id {
			pinned, found = s, true
		}
	}
	if !found {
		t.Fatalf("server %q is absent from servers.json", id)
	}
	cfg := readCandidate(t, f.store)
	cfg.SelectionMode = config.SelectionManual
	cfg.ManualServerID = &id
	writeCandidate(t, f.store, cfg)
	return pinned
}

// requireSelectionRecord checks that the candidate selects a server that
// servers.json actually contains, and returns that server.
func requireSelectionRecord(t *testing.T, f *fixture) storedServer {
	t.Helper()
	cfg := readCandidate(t, f.store)
	if cfg.SelectionMode != config.SelectionManual || cfg.ManualServerID == nil {
		t.Fatalf("the manual selection is not active: %+v", cfg)
	}
	for _, s := range readStoredServers(t, f) {
		if s.ID == *cfg.ManualServerID {
			return s
		}
	}
	t.Fatalf("manual_server_id %q is absent from the published servers.json", *cfg.ManualServerID)
	return storedServer{}
}

func requireStorageError(t *testing.T, err error, parts ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected a storage error, got success")
	}
	if !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("error code: %v", err)
	}
	for _, part := range parts {
		if !strings.Contains(err.Error(), part) {
			t.Fatalf("the diagnostic lacks %q: %v", part, err)
		}
	}
}

func TestUpdateSubscriptionsSyncFailureReconcilesSelection(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS+"\n"+feedTrojan)
	sub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	before := readStoredServers(t, f)
	pinned := pinSelection(t, f, before, before[0].ID)

	installPostPublishFaults(f, failWrite(SubscriptionsFile, 1, storedErr("directory fsync failed")))
	f.nowTime = f.nowTime.Add(time.Minute)
	if err := os.WriteFile(path, []byte(feedTrojan+"\n"+feedVLESS), 0o600); err != nil {
		t.Fatalf("rewrite feed: %v", err)
	}

	if _, err := f.mgr.Update(context.Background(), sub.ID); err != nil {
		requireStorageError(t, err, "durability", SubscriptionsFile)
	} else {
		t.Fatal("an unconfirmed write must not be reported as success")
	}

	// servers.json holds the new set; the candidate must select one of its
	// records, and the record must keep the pinned configuration.
	servers := readStoredServers(t, f)
	if len(servers) != 2 {
		t.Fatalf("the replacement was rolled back: %+v", servers)
	}
	for _, s := range servers {
		if s.ID == pinned.ID {
			t.Fatalf("the server IDs were not replaced: %s", s.ID)
		}
	}
	selected := requireSelectionRecord(t, f)
	if selected.ID == pinned.ID || selected.Host != pinned.Host || selected.Protocol != pinned.Protocol {
		t.Fatalf("the selection does not follow the pinned configuration: pinned=%+v selected=%+v", pinned, selected)
	}
	doc := readStoredSubscriptions(t, f)
	if len(doc.Subscriptions) != 1 || doc.Subscriptions[0].State != StateOK || doc.Subscriptions[0].UpdatedAt == 0 {
		t.Fatalf("subscriptions.json does not hold the new document: %+v", doc.Subscriptions)
	}
}

func TestUpdateServersSyncFailureReconcilesSelection(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS+"\n"+feedTrojan)
	sub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	before := readStoredServers(t, f)
	pinned := pinSelection(t, f, before, serverByHost(t, before, "b.example").ID)

	installPostPublishFaults(f, failWrite(ServersFile, 1, storedErr("directory fsync failed")))
	f.nowTime = f.nowTime.Add(time.Minute)
	if err := os.WriteFile(path, []byte(feedTrojan+"\n"+feedVLESS), 0o600); err != nil {
		t.Fatalf("rewrite feed: %v", err)
	}

	if _, err := f.mgr.Update(context.Background(), sub.ID); err != nil {
		requireStorageError(t, err, "durability", ServersFile)
	} else {
		t.Fatal("an unconfirmed write must not be reported as success")
	}

	servers := readStoredServers(t, f)
	if len(servers) != 2 {
		t.Fatalf("servers.json does not hold the published set: %+v", servers)
	}
	selected := requireSelectionRecord(t, f)
	if selected.Host != pinned.Host || selected.Protocol != pinned.Protocol {
		t.Fatalf("the selection does not follow the pinned configuration: pinned=%+v selected=%+v", pinned, selected)
	}
	cfg := readCandidate(t, f.store)
	if cfg.SelectionMode != config.SelectionManual {
		t.Fatalf("the manual mode was lost: %+v", cfg)
	}
}

func TestRemoveSelectedServerSyncFailureClearsSelection(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS+"\n"+feedTrojan)
	sub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	before := readStoredServers(t, f)
	pinned := pinSelection(t, f, before, serverByHost(t, before, "a.example").ID)

	installPostPublishFaults(f, failWrite(SubscriptionsFile, 1, storedErr("directory fsync failed")))
	if err := f.mgr.Remove(context.Background(), sub.ID); err != nil {
		requireStorageError(t, err, "durability", SubscriptionsFile)
	} else {
		t.Fatal("an unconfirmed write must not be reported as success")
	}

	// The removal is published: the pinned server and its subscription are gone,
	// so the selection must not reference it.
	for _, s := range readStoredServers(t, f) {
		if s.ID == pinned.ID {
			t.Fatalf("the removed server is still in servers.json: %+v", s)
		}
	}
	if doc := readStoredSubscriptions(t, f); len(doc.Subscriptions) != 0 {
		t.Fatalf("subscriptions.json still holds the removed subscription: %+v", doc.Subscriptions)
	}
	cfg := readCandidate(t, f.store)
	if cfg.SelectionMode != config.SelectionAuto || cfg.ManualServerID != nil {
		t.Fatalf("the selection still references the removed server: %+v", cfg)
	}
}

func TestUpdateCompensationFailureDoesNotRetainInvalidSelection(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS+"\n"+feedTrojan)
	sub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	before := readStoredServers(t, f)
	pinned := pinSelection(t, f, before, serverByHost(t, before, "a.example").ID)
	previousDoc := readStoredSubscriptions(t, f)

	// servers.json is published without a confirmed sync, subscriptions.json is
	// not published, and its compensation fails.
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
	f.nowTime = f.nowTime.Add(time.Minute)
	if err := os.WriteFile(path, []byte(feedTrojan+"\n"+feedVLESS), 0o600); err != nil {
		t.Fatalf("rewrite feed: %v", err)
	}

	if _, err := f.mgr.Update(context.Background(), sub.ID); err != nil {
		requireStorageError(t, err, "still contains the new server set", ServersFile, SubscriptionsFile)
	} else {
		t.Fatal("a mixed state must not be reported as success")
	}

	// The published set is new, so the old reference is invalid. The selection
	// follows the published set instead of keeping a missing identifier.
	servers := readStoredServers(t, f)
	if len(servers) != 2 {
		t.Fatalf("servers.json does not hold the new set: %+v", servers)
	}
	selected := requireSelectionRecord(t, f)
	if selected.ID == pinned.ID {
		t.Fatalf("the selection still references the removed identifier %q", pinned.ID)
	}
	if selected.Host != pinned.Host || selected.Protocol != pinned.Protocol {
		t.Fatalf("the selection does not follow the pinned configuration: pinned=%+v selected=%+v", pinned, selected)
	}
	// subscriptions.json was not published; its previous document stays.
	doc := readStoredSubscriptions(t, f)
	if len(doc.Subscriptions) != 1 || doc.Subscriptions[0].UpdatedAt != previousDoc.Subscriptions[0].UpdatedAt {
		t.Fatalf("subscriptions.json changed although its write failed: %+v", doc.Subscriptions)
	}
}

func TestUpdateFailureBeforePublicationKeepsSelection(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS+"\n"+feedTrojan)
	sub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	before := readStoredServers(t, f)
	pinned := pinSelection(t, f, before, serverByHost(t, before, "a.example").ID)
	previousDoc := readStoredSubscriptions(t, f)

	installFaults(f, failWrite(ServersFile, 1, storedErr("servers write failed")))
	f.nowTime = f.nowTime.Add(time.Minute)
	if err := os.WriteFile(path, []byte(feedTrojan), 0o600); err != nil {
		t.Fatalf("rewrite feed: %v", err)
	}

	if _, err := f.mgr.Update(context.Background(), sub.ID); err != nil {
		requireStorageError(t, err, "servers write failed")
	} else {
		t.Fatal("expected a storage error")
	}

	// Nothing was published: the previous set and the reference stay usable.
	servers := readStoredServers(t, f)
	if len(servers) != 2 {
		t.Fatalf("servers.json changed: %+v", servers)
	}
	selected := requireSelectionRecord(t, f)
	if selected.ID != pinned.ID || selected.Host != pinned.Host {
		t.Fatalf("the valid selection was changed: pinned=%+v selected=%+v", pinned, selected)
	}
	doc := readStoredSubscriptions(t, f)
	if len(doc.Subscriptions) != 1 || doc.Subscriptions[0].UpdatedAt != previousDoc.Subscriptions[0].UpdatedAt {
		t.Fatalf("subscriptions.json changed: %+v", doc.Subscriptions)
	}
}

func TestUpdateReconciliationFailureIsReportedWithPublicationProblem(t *testing.T) {
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS+"\n"+feedTrojan)
	sub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	before := readStoredServers(t, f)
	pinSelection(t, f, before, serverByHost(t, before, "a.example").ID)

	// The new set is published without a confirmed sync, and the settings write
	// cannot heal the reference.
	installFaultsWith(f,
		func(name string, attempt int) error {
			if name == config.CandidateFileName && attempt == 1 {
				return storedErr("candidate write failed")
			}
			return nil
		},
		failWrite(ServersFile, 1, storedErr("directory fsync failed")))
	f.nowTime = f.nowTime.Add(time.Minute)
	if err := os.WriteFile(path, []byte(feedTrojan+"\n"+feedVLESS), 0o600); err != nil {
		t.Fatalf("rewrite feed: %v", err)
	}

	if _, err := f.mgr.Update(context.Background(), sub.ID); err != nil {
		requireStorageError(t, err, "durability", ServersFile, "manual selection could not be reconciled", "candidate write failed")
	} else {
		t.Fatal("a failed reconciliation must not be reported as success")
	}
	// The old settings are unchanged; the error states that the reference was
	// not repaired, so the state is not presented as valid.
	cfg := readCandidate(t, f.store)
	if cfg.SelectionMode != config.SelectionManual || cfg.ManualServerID == nil {
		t.Fatalf("candidate changed although its write failed: %+v", cfg)
	}
}
