//go:build unix

package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const (
	helperEnv      = "VNPM_CANDIDATE_LOCK_HELPER"
	helperMode     = "VNPM_HELPER_MODE"
	helperRoot     = "VNPM_HELPER_ROOT"
	helperResult   = "VNPM_HELPER_RESULT"
	helperReady    = "VNPM_HELPER_READY"
	helperRelease  = "VNPM_HELPER_RELEASE"
	helperStarted  = "VNPM_HELPER_STARTED"
	helperExpected = "VNPM_HELPER_EXPECTED"
	helperValue    = "VNPM_HELPER_VALUE"
)

// TestCandidateLockHelperProcess is the child side of the cross-process
// regression tests. Normal test runs skip it.
func TestCandidateLockHelperProcess(t *testing.T) {
	if os.Getenv(helperEnv) != "1" {
		return
	}
	root := os.Getenv(helperRoot)
	resultPath := os.Getenv(helperResult)
	writeResult := func(status string, err error) {
		payload := map[string]any{"status": status}
		if err != nil {
			payload["code"] = string(vmerrors.CodeOf(err))
			payload["error"] = err.Error()
		}
		body, _ := json.Marshal(payload)
		_ = os.WriteFile(resultPath, body, 0o600)
	}
	if started := os.Getenv(helperStarted); started != "" {
		_ = os.WriteFile(started, []byte("started"), 0o600)
	}
	fail := func(err error) {
		writeResult("error", err)
		os.Exit(1)
	}
	mode := os.Getenv(helperMode)
	switch mode {
	case "hold":
		ready := os.Getenv(helperReady)
		release := os.Getenv(helperRelease)
		err := WithCandidateLock(root, func() error {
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
			fail(err)
		}
		writeResult("ok", nil)
		os.Exit(0)
	case "save_strategy":
		expected, err := strconv.ParseInt(os.Getenv(helperExpected), 10, 64)
		if err != nil {
			fail(err)
		}
		store, err := storage.New(root)
		if err != nil {
			fail(err)
		}
		cs := NewCandidateStore(store, root)
		snap, err := cs.Load()
		if err != nil {
			fail(err)
		}
		cfg := snap.Candidate
		cfg.Strategy = Strategy(os.Getenv(helperValue))
		res := cs.Save(cfg, expected)
		if res.Err != nil {
			if vmerrors.Is(res.Err, vmerrors.CodeConflict) {
				writeResult("conflict", res.Err)
				os.Exit(0)
			}
			fail(res.Err)
		}
		writeResult("ok", nil)
		os.Exit(0)
	case "update_manual":
		store, err := storage.New(root)
		if err != nil {
			fail(err)
		}
		id := os.Getenv(helperValue)
		cs := NewCandidateStore(store, root)
		res := cs.Update(func(cfg *Config) error {
			cfg.SelectionMode = SelectionManual
			cfg.ManualServerID = &id
			return nil
		})
		if res.Err != nil {
			fail(res.Err)
		}
		writeResult("ok", nil)
		os.Exit(0)
	default:
		fail(fmt.Errorf("unknown helper mode %q", mode))
	}
}

type helperOutcome struct {
	Status string `json:"status"`
	Code   string `json:"code"`
	Error  string `json:"error"`
}

func newCandidateHelperCmd(t *testing.T, root, mode string, extra map[string]string) (*exec.Cmd, string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	result := filepath.Join(dir, "result-"+mode+".json")
	env := []string{
		helperEnv + "=1",
		helperMode + "=" + mode,
		helperRoot + "=" + root,
		helperResult + "=" + result,
	}
	for k, v := range extra {
		env = append(env, k+"="+v)
	}
	cmd := exec.Command(exe, "-test.run=^TestCandidateLockHelperProcess$")
	cmd.Env = append(os.Environ(), env...)
	return cmd, result
}

func runCandidateHelper(t *testing.T, root, mode string, extra map[string]string) helperOutcome {
	t.Helper()
	cmd, result := newCandidateHelperCmd(t, root, mode, extra)
	out, err := cmd.CombinedOutput()
	status := readResultFileOptional(t, result)
	if status == nil {
		t.Fatalf("helper %s produced no result (exit=%v output=%s)", mode, err, out)
	}
	if err != nil && status.Status != "conflict" {
		t.Fatalf("helper %s failed: %v (%s) output=%s", mode, err, status.Error, out)
	}
	return *status
}

func readResultFileOptional(t *testing.T, path string) *helperOutcome {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out helperOutcome
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode helper result %s: %v", path, err)
	}
	return &out
}

func readResultFile(t *testing.T, path string) helperOutcome {
	t.Helper()
	out := readResultFileOptional(t, path)
	if out == nil {
		t.Fatalf("helper result %s is missing", path)
	}
	return *out
}

func candidateFileState(t *testing.T, store *storage.Store) Config {
	t.Helper()
	raw, err := store.Read(CandidateFileName)
	if err != nil {
		t.Fatalf("read candidate: %v", err)
	}
	cfg, err := ParseCandidate(raw)
	if err != nil {
		t.Fatalf("parse candidate: %v", err)
	}
	return cfg
}

func candidateRevision(t *testing.T, store *storage.Store, root string) int64 {
	t.Helper()
	snap, err := NewCandidateStore(store, root).Load()
	if err != nil {
		t.Fatalf("load candidate: %v", err)
	}
	return snap.Revision
}

func waitForFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", path)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func waitCmd(t *testing.T, cmd *exec.Cmd) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(15 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("helper process did not finish")
		return nil
	}
}

// TestCandidateStoreCrossProcessOrdering covers both deterministic orderings
// of a strategy save and a subscription-style manual-selection update.
func TestCandidateStoreCrossProcessOrdering(t *testing.T) {
	t.Run("strategy then manual update", func(t *testing.T) {
		store, root := candidateRoot(t, Default())
		rev := candidateRevision(t, store, root)
		if got := runCandidateHelper(t, root, "save_strategy", map[string]string{
			helperExpected: strconv.FormatInt(rev, 10),
			helperValue:    string(StrategyRoundRobin),
		}); got.Status != "ok" {
			t.Fatalf("strategy helper = %+v", got)
		}
		if got := runCandidateHelper(t, root, "update_manual", map[string]string{
			helperValue: "srv_manual_1",
		}); got.Status != "ok" {
			t.Fatalf("manual helper = %+v", got)
		}
		cfg := candidateFileState(t, store)
		if cfg.Strategy != StrategyRoundRobin {
			t.Fatalf("strategy lost: %+v", cfg)
		}
		if cfg.SelectionMode != SelectionManual || cfg.ManualServerID == nil || *cfg.ManualServerID != "srv_manual_1" {
			t.Fatalf("manual selection lost: %+v", cfg)
		}
	})

	t.Run("manual update then stale strategy conflict and fresh retry", func(t *testing.T) {
		store, root := candidateRoot(t, Default())
		staleRev := candidateRevision(t, store, root)
		if got := runCandidateHelper(t, root, "update_manual", map[string]string{
			helperValue: "srv_manual_2",
		}); got.Status != "ok" {
			t.Fatalf("manual helper = %+v", got)
		}
		if got := runCandidateHelper(t, root, "save_strategy", map[string]string{
			helperExpected: strconv.FormatInt(staleRev, 10),
			helperValue:    string(StrategyLeastPing),
		}); got.Status != "conflict" || got.Code != string(vmerrors.CodeConflict) {
			t.Fatalf("stale strategy helper = %+v, want conflict", got)
		}
		cfg := candidateFileState(t, store)
		if cfg.Strategy == StrategyLeastPing {
			t.Fatal("stale save overwrote the candidate")
		}
		if cfg.SelectionMode != SelectionManual || cfg.ManualServerID == nil || *cfg.ManualServerID != "srv_manual_2" {
			t.Fatalf("manual update lost after stale save: %+v", cfg)
		}
		fresh := candidateRevision(t, store, root)
		if got := runCandidateHelper(t, root, "save_strategy", map[string]string{
			helperExpected: strconv.FormatInt(fresh, 10),
			helperValue:    string(StrategyLeastPing),
		}); got.Status != "ok" {
			t.Fatalf("fresh strategy helper = %+v", got)
		}
		cfg = candidateFileState(t, store)
		if cfg.Strategy != StrategyLeastPing || cfg.SelectionMode != SelectionManual ||
			cfg.ManualServerID == nil || *cfg.ManualServerID != "srv_manual_2" {
			t.Fatalf("retry lost an independent change: %+v", cfg)
		}
	})
}

// TestCandidateStoreCrossProcessContention starts two independent processes
// behind a held candidate lock, releases the lock, and requires that no update
// is lost: either both succeed or the stale save conflicts and a fresh retry
// preserves both changes.
func TestCandidateStoreCrossProcessContention(t *testing.T) {
	for attempt := 0; attempt < 5; attempt++ {
		store, root := candidateRoot(t, Default())
		rev := candidateRevision(t, store, root)
		gateDir := t.TempDir()
		ready := filepath.Join(gateDir, "ready")
		release := filepath.Join(gateDir, "release")
		holderCmd, holderResult := newCandidateHelperCmd(t, root, "hold", map[string]string{
			helperReady:   ready,
			helperRelease: release,
		})
		if err := holderCmd.Start(); err != nil {
			t.Fatal(err)
		}
		waitForFile(t, ready)

		startedSave := filepath.Join(gateDir, "started-save")
		startedManual := filepath.Join(gateDir, "started-manual")
		saveCmd, saveResult := newCandidateHelperCmd(t, root, "save_strategy", map[string]string{
			helperExpected: strconv.FormatInt(rev, 10),
			helperValue:    string(StrategyLeastLoad),
			helperStarted:  startedSave,
		})
		manualCmd, manualResult := newCandidateHelperCmd(t, root, "update_manual", map[string]string{
			helperValue:   "srv_concurrent",
			helperStarted: startedManual,
		})
		if err := saveCmd.Start(); err != nil {
			t.Fatal(err)
		}
		if err := manualCmd.Start(); err != nil {
			t.Fatal(err)
		}
		waitForFile(t, startedSave)
		waitForFile(t, startedManual)
		// Both workers are running and block on flock while the holder owns
		// the lock. Release the holder.
		time.Sleep(100 * time.Millisecond)
		if err := os.WriteFile(release, []byte("go"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := waitCmd(t, holderCmd); err != nil {
			t.Fatalf("attempt %d: holder failed: %v", attempt, err)
		}
		if got := readResultFile(t, holderResult); got.Status != "ok" {
			t.Fatalf("attempt %d: holder result = %+v", attempt, got)
		}
		if err := waitCmd(t, saveCmd); err != nil {
			t.Fatalf("attempt %d: save helper failed: %v", attempt, err)
		}
		if err := waitCmd(t, manualCmd); err != nil {
			t.Fatalf("attempt %d: manual helper failed: %v", attempt, err)
		}
		saveOut := readResultFile(t, saveResult)
		manualOut := readResultFile(t, manualResult)
		if manualOut.Status != "ok" {
			t.Fatalf("attempt %d: manual update = %+v", attempt, manualOut)
		}
		if saveOut.Status == "conflict" {
			if saveOut.Code != string(vmerrors.CodeConflict) {
				t.Fatalf("attempt %d: conflict code = %q", attempt, saveOut.Code)
			}
			fresh := candidateRevision(t, store, root)
			if got := runCandidateHelper(t, root, "save_strategy", map[string]string{
				helperExpected: strconv.FormatInt(fresh, 10),
				helperValue:    string(StrategyLeastLoad),
			}); got.Status != "ok" {
				t.Fatalf("attempt %d: retry = %+v", attempt, got)
			}
		} else if saveOut.Status != "ok" {
			t.Fatalf("attempt %d: strategy helper = %+v", attempt, saveOut)
		}
		cfg := candidateFileState(t, store)
		if cfg.Strategy != StrategyLeastLoad {
			t.Fatalf("attempt %d: strategy lost: %+v", attempt, cfg)
		}
		if cfg.SelectionMode != SelectionManual || cfg.ManualServerID == nil || *cfg.ManualServerID != "srv_concurrent" {
			t.Fatalf("attempt %d: manual update lost: %+v", attempt, cfg)
		}
	}
}

// TestCandidateLockReleasedOnProcessDeath proves that killing a holder releases
// the kernel lock and a later process can acquire it.
func TestCandidateLockReleasedOnProcessDeath(t *testing.T) {
	store, root := candidateRoot(t, Default())
	snap, err := NewCandidateStore(store, root).Load()
	if err != nil {
		t.Fatal(err)
	}
	rev := snap.Revision
	cfg := snap.Candidate
	cfg.Strategy = StrategyLeastPing
	gateDir := t.TempDir()
	ready := filepath.Join(gateDir, "ready")
	release := filepath.Join(gateDir, "release")
	holder, _ := newCandidateHelperCmd(t, root, "hold", map[string]string{
		helperReady:   ready,
		helperRelease: release,
	})
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	waitForFile(t, ready)
	if err := holder.Process.Kill(); err != nil {
		t.Fatalf("kill holder: %v", err)
	}
	_ = holder.Wait()

	done := make(chan CandidateWrite, 1)
	go func() {
		done <- NewCandidateStore(store, root).Save(cfg, rev)
	}()
	select {
	case res := <-done:
		if res.Err != nil {
			t.Fatalf("save after killed holder: %v", res.Err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("candidate lock remained held after the holder was killed")
	}
}

// TestCandidateStoreLockFileMetadata checks the dedicated lock file identity,
// permissions and that candidate publication does not replace it.
func TestCandidateStoreLockFileMetadata(t *testing.T) {
	store, root := candidateRoot(t, Default())
	cs := NewCandidateStore(store, root)
	if _, err := cs.Load(); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(root, CandidateLockFileName)
	before, err := os.Stat(lockPath)
	if err != nil {
		t.Fatalf("stat lock file: %v", err)
	}
	if !before.Mode().IsRegular() || before.Mode().Perm() != 0o600 {
		t.Fatalf("lock file mode = %v, want regular 0600", before.Mode())
	}
	cfg := Default()
	cfg.DirectOnFail = false
	rev := candidateRevision(t, store, root)
	if res := cs.Save(cfg, rev); res.Err != nil {
		t.Fatal(res.Err)
	}
	after, err := os.Stat(lockPath)
	if err != nil {
		t.Fatalf("stat lock file after save: %v", err)
	}
	if !os.SameFile(before, after) {
		t.Fatal("candidate publication replaced the lock file inode")
	}
}
