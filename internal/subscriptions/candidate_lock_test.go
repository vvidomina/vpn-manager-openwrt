package subscriptions

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// TestSubscriptionCandidateWritersFailWhenCandidateLockUnavailable proves that
// every subscription candidate writer goes through the shared candidate owner
// and reports a lock failure explicitly instead of skipping its mutation.
func TestSubscriptionCandidateWritersFailWhenCandidateLockUnavailable(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("candidate OS lock uses Unix flock; verified in WSL2")
	}
	f := newFixture(t, nil)
	path := writeFeed(t, feedVLESS+"\n"+feedTrojan)
	sub, _, err := f.mgr.Add(context.Background(), Source{File: path}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	before := readStoredServers(t, f)
	pinned := pinSelection(t, f, before, serverByHost(t, before, "a.example").ID)
	cfgBefore := readCandidate(t, f.store)

	if err := os.Mkdir(filepath.Join(f.root, config.CandidateLockFileName), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := f.mgr.SetAutoUpdate(context.Background(), true, 6); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("SetAutoUpdate lock error = %v, want VM_ERR_STORAGE", err)
	}
	if _, err := f.mgr.GetAutoUpdate(context.Background()); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("GetAutoUpdate lock error = %v, want VM_ERR_STORAGE", err)
	}

	// Update must fail explicitly and roll back its published server set when
	// the manual-selection reconciliation cannot acquire the candidate lock.
	f.nowTime = f.nowTime.Add(60 * 1e9)
	if err := os.WriteFile(path, []byte(feedTrojan+"\n"+feedVLESS), 0o600); err != nil {
		t.Fatalf("rewrite feed: %v", err)
	}
	if _, err := f.mgr.Update(context.Background(), sub.ID); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("Update lock error = %v, want VM_ERR_STORAGE", err)
	}
	after := readStoredServers(t, f)
	if len(after) != len(before) {
		t.Fatalf("servers not rolled back: %d != %d", len(after), len(before))
	}
	for i := range before {
		if before[i].ID != after[i].ID {
			t.Fatalf("server ID changed after failed update lock: %q != %q", after[i].ID, before[i].ID)
		}
	}
	if list, _ := f.mgr.List(context.Background()); len(list) != 1 || list[0].State != StateOK {
		t.Fatalf("subscription not rolled back: %+v", list)
	}

	// Remove must fail explicitly and restore the subscription and server set
	// when the selection cannot be cleared under the candidate lock.
	if err := f.mgr.Remove(context.Background(), sub.ID); !vmerrors.Is(err, vmerrors.CodeStorage) {
		t.Fatalf("Remove lock error = %v, want VM_ERR_STORAGE", err)
	}
	afterRemove := readStoredServers(t, f)
	if len(afterRemove) != len(before) {
		t.Fatalf("servers not restored after failed remove lock: %+v", afterRemove)
	}
	if list, _ := f.mgr.List(context.Background()); len(list) != 1 || list[0].ID != sub.ID {
		t.Fatalf("subscription not restored after failed remove lock: %+v", list)
	}
	if list, _ := f.mgr.List(context.Background()); len(list) == 1 && list[0].State != StateOK {
		t.Fatalf("subscription state changed after failed remove lock: %+v", list[0])
	}

	cfgAfter := readCandidate(t, f.store)
	if cfgAfter.SelectionMode != config.SelectionManual || cfgAfter.ManualServerID == nil || *cfgAfter.ManualServerID != pinned.ID {
		t.Fatalf("candidate selection changed on lock failure: %+v", cfgAfter)
	}
	if cfgAfter.Subscription.Autoupdate != cfgBefore.Subscription.Autoupdate {
		t.Fatalf("candidate auto-update changed on lock failure: %+v", cfgAfter.Subscription.Autoupdate)
	}
}
