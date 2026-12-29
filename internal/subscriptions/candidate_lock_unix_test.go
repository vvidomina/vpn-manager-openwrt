//go:build unix

package subscriptions

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
)

const (
	subHelperEnv     = "VNPM_SUB_CANDIDATE_LOCK_HELPER"
	subHelperRoot    = "VNPM_SUB_HELPER_ROOT"
	subHelperReady   = "VNPM_SUB_HELPER_READY"
	subHelperRelease = "VNPM_SUB_HELPER_RELEASE"
	subHelperResult  = "VNPM_SUB_HELPER_RESULT"
)

func TestSubscriptionCandidateLockHelperProcess(t *testing.T) {
	if os.Getenv(subHelperEnv) != "1" {
		return
	}
	root := os.Getenv(subHelperRoot)
	ready := os.Getenv(subHelperReady)
	release := os.Getenv(subHelperRelease)
	result := os.Getenv(subHelperResult)
	err := config.WithCandidateLock(root, func() error {
		if err := os.WriteFile(ready, []byte("locked"), 0o600); err != nil {
			return err
		}
		deadline := time.Now().Add(30 * time.Second)
		for {
			if _, err := os.Stat(release); err == nil {
				return nil
			}
			if time.Now().After(deadline) {
				return errors.New("hold timeout")
			}
			time.Sleep(10 * time.Millisecond)
		}
	})
	if err != nil {
		_ = os.WriteFile(result, []byte(err.Error()), 0o600)
		os.Exit(1)
	}
	_ = os.WriteFile(result, []byte("ok"), 0o600)
	os.Exit(0)
}

func startSubLockHolder(t *testing.T, root string) (*exec.Cmd, string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	ready := filepath.Join(dir, "ready")
	release := filepath.Join(dir, "release")
	result := filepath.Join(dir, "result")
	cmd := exec.Command(exe, "-test.run=^TestSubscriptionCandidateLockHelperProcess$")
	cmd.Env = append(os.Environ(),
		subHelperEnv+"=1",
		subHelperRoot+"="+root,
		subHelperReady+"="+ready,
		subHelperRelease+"="+release,
		subHelperResult+"="+result,
	)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(ready); err == nil {
			return cmd, release
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			t.Fatal("candidate lock holder did not become ready")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func killSubLockHolder(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if err := cmd.Process.Kill(); err != nil {
		t.Logf("kill holder: %v", err)
	}
	_ = cmd.Wait()
}

func TestSubscriptionSetAutoUpdateWaitsForCandidateLock(t *testing.T) {
	f := newFixture(t, nil)
	holder, _ := startSubLockHolder(t, f.root)
	done := make(chan error, 1)
	go func() {
		done <- f.mgr.SetAutoUpdate(context.Background(), true, 6)
	}()
	select {
	case err := <-done:
		killSubLockHolder(t, holder)
		t.Fatalf("SetAutoUpdate bypassed the held candidate lock: %v", err)
	case <-time.After(250 * time.Millisecond):
	}
	killSubLockHolder(t, holder)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("SetAutoUpdate after lock release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("SetAutoUpdate did not continue after the candidate lock was released")
	}
	cfg := readCandidate(t, f.store)
	if !cfg.Subscription.Autoupdate.Enabled || cfg.Subscription.Autoupdate.IntervalHours != 6 {
		t.Fatalf("candidate auto-update not saved: %+v", cfg.Subscription.Autoupdate)
	}
}

func TestSubscriptionUpdateNetworkDoesNotHoldCandidateLock(t *testing.T) {
	f := newFixture(t, nil)
	initial := feedVLESS + "\n" + feedTrojan
	updated := feedTrojan + "\n" + feedVLESS
	var mu sync.Mutex
	mode := "add"
	requestSeen := make(chan struct{}, 1)
	allowResponse := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		current := mode
		mu.Unlock()
		if current == "update" {
			select {
			case requestSeen <- struct{}{}:
			default:
			}
			<-allowResponse
			_, _ = w.Write([]byte(updated))
			return
		}
		_, _ = w.Write([]byte(initial))
	}))
	defer srv.Close()

	sub, _, err := f.mgr.Add(context.Background(), Source{URL: srv.URL}, "Main", false)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	before := readStoredServers(t, f)
	pinned := pinSelection(t, f, before, serverByHost(t, before, "a.example").ID)
	mu.Lock()
	mode = "update"
	mu.Unlock()

	holder, _ := startSubLockHolder(t, f.root)
	defer killSubLockHolder(t, holder)

	done := make(chan error, 1)
	go func() {
		_, err := f.mgr.Update(context.Background(), sub.ID)
		done <- err
	}()

	// The download starts while another process holds the candidate lock: the
	// subscription lock is held, but the candidate lock must not be.
	select {
	case <-requestSeen:
	case <-time.After(5 * time.Second):
		t.Fatal("update did not start the download while the candidate lock was held")
	}
	select {
	case err := <-done:
		t.Fatalf("update completed before the download response was sent: %v", err)
	default:
	}
	close(allowResponse)

	// After publication the reconciliation needs the candidate lock and must
	// wait until the holder process releases it.
	select {
	case err := <-done:
		t.Fatalf("update reconciled the candidate while the candidate lock was held: %v", err)
	case <-time.After(300 * time.Millisecond):
	}

	killSubLockHolder(t, holder)
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Update after lock release: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Update did not continue after the candidate lock was released")
	}

	cfg := readCandidate(t, f.store)
	if cfg.SelectionMode != config.SelectionManual || cfg.ManualServerID == nil {
		t.Fatalf("manual selection was not reconciled: %+v", cfg)
	}
	var rebound *Server
	for _, s := range readStoredServers(t, f) {
		if s.ID == *cfg.ManualServerID {
			value := fromStored(s)
			rebound = &value
		}
	}
	if rebound == nil || !MatchesConfig(fromStored(pinned), *rebound) {
		t.Fatalf("manual selection does not follow the pinned configuration: pinned=%+v selected=%+v", pinned, rebound)
	}
}
