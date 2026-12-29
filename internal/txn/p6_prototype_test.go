package txn

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

// This file is a test-only P6 prototype, not a production canary mechanism.
// It exercises the backend-owned trial nonce lifecycle (fresh random nonce,
// operation/revision/generation/expiry binding, single use, evidence checks)
// against a loopback mock endpoint. The loopback endpoint simulates an
// authoritative endpoint and a trusted expected egress; it does NOT prove a
// real VPN path, a trusted LAN browser identity or a policy generation. No
// production API, daemon wiring or Transaction Manager is added.

type p6Trial struct {
	ID                string
	OperationID       string
	CandidateRevision int64
	PolicyGeneration  string
	ExpiresAt         time.Time
	Used              bool
	State             string
}

type p6EndpointReply struct {
	TrialID           string `json:"trial_id"`
	OperationID       string `json:"operation_id"`
	CandidateRevision int64  `json:"candidate_revision"`
	PolicyGeneration  string `json:"policy_generation"`
	ObservedEgress    string `json:"observed_egress"`
	Status            string `json:"status"`
	// Client-supplied fields are decoded only to prove they are ignored.
	ClientPass bool   `json:"pass"`
	CanaryMAC  string `json:"canary_mac"`
}

type p6Outcome struct {
	Pass   bool
	Reason string
}

type p6TrialManager struct {
	mu     sync.Mutex
	now    func() time.Time
	ttl    time.Duration
	trials map[string]*p6Trial
}

func newP6TrialManager(now func() time.Time, ttl time.Duration) *p6TrialManager {
	return &p6TrialManager{now: now, ttl: ttl, trials: map[string]*p6Trial{}}
}

func (m *p6TrialManager) issue(opID string, revision int64, generation string) (p6Trial, error) {
	if opID == "" || generation == "" {
		return p6Trial{}, errors.New("operation and generation are required")
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return p6Trial{}, err
	}
	trial := &p6Trial{
		ID:                hex.EncodeToString(raw),
		OperationID:       opID,
		CandidateRevision: revision,
		PolicyGeneration:  generation,
		ExpiresAt:         m.now().Add(m.ttl),
		State:             "ready",
	}
	m.mu.Lock()
	m.trials[trial.ID] = trial
	m.mu.Unlock()
	return *trial, nil
}

// complete validates one endpoint reply against the backend-owned trial. It
// ignores client-supplied PASS and canary_mac fields: only the trial echo and
// observed egress are used, and the expected egress is a trusted fixture in
// this prototype.
func (m *p6TrialManager) complete(trialID string, reply p6EndpointReply, expectedEgress string) p6Outcome {
	m.mu.Lock()
	defer m.mu.Unlock()
	trial, ok := m.trials[trialID]
	if !ok {
		return p6Outcome{Reason: "unknown trial"}
	}
	if trial.Used {
		return p6Outcome{Reason: "replayed or duplicate evidence"}
	}
	if trial.State != "ready" {
		return p6Outcome{Reason: "trial is not ready"}
	}
	if !m.now().Before(trial.ExpiresAt) {
		trial.State = "failed"
		return p6Outcome{Reason: "expired nonce"}
	}
	if reply.TrialID != trial.ID || reply.OperationID != trial.OperationID ||
		reply.CandidateRevision != trial.CandidateRevision ||
		reply.PolicyGeneration != trial.PolicyGeneration {
		return p6Outcome{Reason: "evidence is not bound to the current trial"}
	}
	if reply.Status != "ok" || reply.ObservedEgress == "" {
		return p6Outcome{Reason: "invalid endpoint evidence"}
	}
	if reply.ObservedEgress != expectedEgress {
		trial.State = "failed"
		return p6Outcome{Reason: "observed egress does not match expected egress"}
	}
	trial.Used = true
	trial.State = "pass"
	return p6Outcome{Pass: true}
}

func p6MockEndpoint(t *testing.T, trial p6Trial, observedEgress string, expectedTrial *string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/canary" || r.URL.Query().Get("trial") == "" {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if expectedTrial != nil && r.URL.Query().Get("trial") != *expectedTrial {
			http.Error(w, "unknown trial", http.StatusNotFound)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(p6EndpointReply{
			TrialID:           trial.ID,
			OperationID:       trial.OperationID,
			CandidateRevision: trial.CandidateRevision,
			PolicyGeneration:  trial.PolicyGeneration,
			ObservedEgress:    observedEgress,
			Status:            "ok",
		})
	}))
}

func p6BrowserFetch(ctx context.Context, client *http.Client, endpoint, trialID string) (p6EndpointReply, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"/canary?trial="+trialID, nil)
	if err != nil {
		return p6EndpointReply{}, err
	}
	req.Header.Set("Cache-Control", "no-cache")
	resp, err := client.Do(req)
	if err != nil {
		return p6EndpointReply{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return p6EndpointReply{}, errors.New("endpoint failure")
	}
	var reply p6EndpointReply
	if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
		return p6EndpointReply{}, err
	}
	return reply, nil
}

func TestP6PrototypeNonceLifecycleWithLoopbackEndpoint(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	mgr := newP6TrialManager(func() time.Time { return now }, 60*time.Second)
	trial, err := mgr.issue("op-1", 42, "gen-7")
	if err != nil {
		t.Fatal(err)
	}
	if len(trial.ID) != 64 {
		t.Fatalf("trial nonce length = %d, want 64 hex characters", len(trial.ID))
	}
	const expectedEgress = "expected.egress.example" // placeholder, not a real egress address
	expected := trial.ID
	srv := p6MockEndpoint(t, trial, expectedEgress, &expected)
	defer srv.Close()

	reply, err := p6BrowserFetch(context.Background(), srv.Client(), srv.URL, trial.ID)
	if err != nil {
		t.Fatalf("browser fetch: %v", err)
	}
	outcome := mgr.complete(trial.ID, reply, expectedEgress)
	if !outcome.Pass {
		t.Fatalf("valid evidence failed: %+v", outcome)
	}
}

func TestP6PrototypeRejectsMismatchReplayAndInvalidEvidence(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	const egress = "expected.egress.example"
	baseTrial := p6Trial{ID: "nonce", OperationID: "op-1", CandidateRevision: 42, PolicyGeneration: "gen-7"}

	t.Run("wrong operation", func(t *testing.T) {
		mgr := newP6TrialManager(func() time.Time { return now }, time.Minute)
		trial, _ := mgr.issue("op-1", 42, "gen-7")
		reply := p6EndpointReply{TrialID: trial.ID, OperationID: "op-2", CandidateRevision: 42, PolicyGeneration: "gen-7", ObservedEgress: egress, Status: "ok"}
		if out := mgr.complete(trial.ID, reply, egress); out.Pass {
			t.Fatal("wrong operation passed")
		}
	})
	t.Run("wrong revision", func(t *testing.T) {
		mgr := newP6TrialManager(func() time.Time { return now }, time.Minute)
		trial, _ := mgr.issue("op-1", 42, "gen-7")
		reply := p6EndpointReply{TrialID: trial.ID, OperationID: "op-1", CandidateRevision: 41, PolicyGeneration: "gen-7", ObservedEgress: egress, Status: "ok"}
		if out := mgr.complete(trial.ID, reply, egress); out.Pass {
			t.Fatal("wrong revision passed")
		}
	})
	t.Run("wrong generation", func(t *testing.T) {
		mgr := newP6TrialManager(func() time.Time { return now }, time.Minute)
		trial, _ := mgr.issue("op-1", 42, "gen-7")
		reply := p6EndpointReply{TrialID: trial.ID, OperationID: "op-1", CandidateRevision: 42, PolicyGeneration: "gen-6", ObservedEgress: egress, Status: "ok"}
		if out := mgr.complete(trial.ID, reply, egress); out.Pass {
			t.Fatal("wrong generation passed")
		}
	})
	t.Run("expired nonce", func(t *testing.T) {
		clock := now
		mgr := newP6TrialManager(func() time.Time { return clock }, time.Minute)
		trial, _ := mgr.issue("op-1", 42, "gen-7")
		clock = now.Add(time.Minute)
		reply := p6EndpointReply{TrialID: trial.ID, OperationID: "op-1", CandidateRevision: 42, PolicyGeneration: "gen-7", ObservedEgress: egress, Status: "ok"}
		if out := mgr.complete(trial.ID, reply, egress); out.Pass {
			t.Fatal("expired nonce passed")
		}
	})
	t.Run("replay and duplicate", func(t *testing.T) {
		mgr := newP6TrialManager(func() time.Time { return now }, time.Minute)
		trial, _ := mgr.issue("op-1", 42, "gen-7")
		reply := p6EndpointReply{TrialID: trial.ID, OperationID: "op-1", CandidateRevision: 42, PolicyGeneration: "gen-7", ObservedEgress: egress, Status: "ok"}
		if out := mgr.complete(trial.ID, reply, egress); !out.Pass {
			t.Fatalf("first evidence failed: %+v", out)
		}
		if out := mgr.complete(trial.ID, reply, egress); out.Pass {
			t.Fatal("replayed evidence passed")
		}
	})
	t.Run("concurrent duplicate evidence", func(t *testing.T) {
		mgr := newP6TrialManager(func() time.Time { return now }, time.Minute)
		trial, _ := mgr.issue("op-1", 42, "gen-7")
		reply := p6EndpointReply{TrialID: trial.ID, OperationID: "op-1", CandidateRevision: 42, PolicyGeneration: "gen-7", ObservedEgress: egress, Status: "ok"}
		var wg sync.WaitGroup
		var mu sync.Mutex
		passes := 0
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if mgr.complete(trial.ID, reply, egress).Pass {
					mu.Lock()
					passes++
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		if passes != 1 {
			t.Fatalf("concurrent duplicates passed %d times, want 1", passes)
		}
	})
	t.Run("invalid endpoint evidence", func(t *testing.T) {
		mgr := newP6TrialManager(func() time.Time { return now }, time.Minute)
		trial, _ := mgr.issue("op-1", 42, "gen-7")
		for _, reply := range []p6EndpointReply{
			{TrialID: "wrong", OperationID: "op-1", CandidateRevision: 42, PolicyGeneration: "gen-7", ObservedEgress: egress, Status: "ok"},
			{TrialID: trial.ID, OperationID: "op-1", CandidateRevision: 42, PolicyGeneration: "gen-7", ObservedEgress: "", Status: "ok"},
			{TrialID: trial.ID, OperationID: "op-1", CandidateRevision: 42, PolicyGeneration: "gen-7", ObservedEgress: egress, Status: "error"},
		} {
			if out := mgr.complete(trial.ID, reply, egress); out.Pass {
				t.Fatalf("invalid evidence passed: %+v", reply)
			}
		}
	})
	t.Run("client pass and canary_mac are not proof", func(t *testing.T) {
		mgr := newP6TrialManager(func() time.Time { return now }, time.Minute)
		trial, _ := mgr.issue("op-1", 42, "gen-7")
		reply := p6EndpointReply{TrialID: "client-made-up", ClientPass: true, CanaryMAC: "00:00:00:00:00:00", Status: "ok", ObservedEgress: egress}
		if out := mgr.complete(trial.ID, reply, egress); out.Pass {
			t.Fatal("client-supplied PASS/MAC was accepted")
		}
	})
	t.Run("direct path mismatch", func(t *testing.T) {
		mgr := newP6TrialManager(func() time.Time { return now }, time.Minute)
		trial, _ := mgr.issue("op-1", 42, "gen-7")
		reply := p6EndpointReply{TrialID: baseTrial.ID, OperationID: baseTrial.OperationID, CandidateRevision: baseTrial.CandidateRevision, PolicyGeneration: baseTrial.PolicyGeneration, ObservedEgress: "direct.egress.example", Status: "ok"}
		reply.TrialID = trial.ID
		if out := mgr.complete(trial.ID, reply, egress); out.Pass {
			t.Fatal("observed egress mismatch (direct path) passed")
		}
	})
}

func TestP6PrototypeFailuresNeverPass(t *testing.T) {
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	const egress = "expected.egress.example"
	mgr := newP6TrialManager(func() time.Time { return now }, time.Minute)
	trial, _ := mgr.issue("op-1", 42, "gen-7")

	// Endpoint failure and malformed evidence never produce PASS.
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer bad.Close()
	if _, err := p6BrowserFetch(context.Background(), bad.Client(), bad.URL, trial.ID); err == nil {
		t.Fatal("endpoint failure was reported as success")
	}
	if out := mgr.complete(trial.ID, p6EndpointReply{}, egress); out.Pass {
		t.Fatal("missing evidence passed")
	}

	// A slow endpoint with a bounded browser context models timeout/cancellation.
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer slow.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := p6BrowserFetch(ctx, slow.Client(), slow.URL, trial.ID); err == nil {
		t.Fatal("timed-out browser request was reported as success")
	}
	if out := mgr.complete(trial.ID, p6EndpointReply{}, egress); out.Pass {
		t.Fatal("missing evidence after timeout passed")
	}
}
