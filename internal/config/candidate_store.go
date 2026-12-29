package config

import (
	"fmt"
	"os"
	"sync"

	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// CandidateBackend is the minimal storage surface the candidate owner uses.
// Production uses *storage.Store; subscription tests wrap it to inject faults.
type CandidateBackend interface {
	Read(name string) ([]byte, error)
	WriteAtomicOutcome(name string, data []byte, perm os.FileMode) (storage.WriteOutcome, error)
}

// CandidateStore owns candidate read-modify-write operations. One process-wide
// mutex per storage root serializes all components that edit the candidate
// document, so the engine and the subscription manager cannot overwrite each
// other's changes through independent read/modify/write sequences.
type CandidateStore struct {
	backend CandidateBackend
	key     string
}

// CandidateSnapshot is one consistent view of the confirmed and effective
// candidate settings documents.
type CandidateSnapshot struct {
	Confirmed Config
	Candidate Config
	// Found is true when settings.candidate.json exists. A missing candidate is
	// read as the confirmed settings document without creating a file.
	Found    bool
	Revision int64
}

// CandidateWrite reports the effect of one candidate mutation. Outcome and Err
// follow the storage contract: a directory-sync failure is Published but not
// durable and still returns Err.
type CandidateWrite struct {
	Config   Config
	Revision int64
	Outcome  storage.WriteOutcome
	Changed  bool
	Err      error
}

var candidateLocks sync.Map // key string -> *sync.Mutex

func candidateMutex(key string) *sync.Mutex {
	if existing, ok := candidateLocks.Load(key); ok {
		return existing.(*sync.Mutex)
	}
	created := &sync.Mutex{}
	actual, _ := candidateLocks.LoadOrStore(key, created)
	return actual.(*sync.Mutex)
}

// NewCandidateStore creates the candidate owner for backend. key identifies the
// persistent root so all in-process owners share one serialization mutex.
func NewCandidateStore(backend CandidateBackend, key string) *CandidateStore {
	if key == "" {
		key = fmt.Sprintf("%p", backend)
	}
	return &CandidateStore{backend: backend, key: key}
}

func (s *CandidateStore) lock() func() {
	mu := candidateMutex(s.key)
	mu.Lock()
	return mu.Unlock
}

// Load returns the confirmed settings document and the effective candidate.
func (s *CandidateStore) Load() (CandidateSnapshot, error) {
	unlock := s.lock()
	defer unlock()
	return s.loadLocked()
}

func (s *CandidateStore) loadLocked() (CandidateSnapshot, error) {
	confirmed, found, err := Load(s.backend, SettingsFileName)
	if err != nil {
		return CandidateSnapshot{}, err
	}
	if !found {
		return CandidateSnapshot{}, vmerrors.New(vmerrors.CodeNotFound, "engine.settings",
			"settings.json is missing")
	}
	candidate := confirmed
	candidateFound := false
	body, err := s.backend.Read(CandidateFileName)
	if err != nil {
		if !vmerrors.Is(err, vmerrors.CodeNotFound) {
			return CandidateSnapshot{}, vmerrors.Wrap(vmerrors.CodeStorage, "engine.candidate", err)
		}
	} else {
		candidate, err = ParseCandidate(body)
		if err != nil {
			return CandidateSnapshot{}, err
		}
		candidateFound = true
	}
	rev, err := Revision(candidate)
	if err != nil {
		return CandidateSnapshot{}, err
	}
	return CandidateSnapshot{
		Confirmed: confirmed,
		Candidate: candidate,
		Found:     candidateFound,
		Revision:  rev,
	}, nil
}

// Save replaces the candidate only when expectedRevision matches its current
// effective revision. It never writes the confirmed settings document.
func (s *CandidateStore) Save(cfg Config, expectedRevision int64) CandidateWrite {
	unlock := s.lock()
	defer unlock()
	snap, err := s.loadLocked()
	if err != nil {
		return CandidateWrite{Err: err}
	}
	if expectedRevision != snap.Revision {
		return CandidateWrite{Err: vmerrors.New(vmerrors.CodeConflict, "engine.candidate",
			"expected_revision does not match the candidate revision")}
	}
	if err := cfg.Validate(); err != nil {
		return CandidateWrite{Err: err}
	}
	return s.writeLocked(cfg)
}

// Update performs one serialized read-modify-write of the candidate under the
// candidate mutex. A no-op update (same canonical revision) performs no write.
func (s *CandidateStore) Update(update func(*Config) error) CandidateWrite {
	unlock := s.lock()
	defer unlock()
	snap, err := s.loadLocked()
	if err != nil {
		return CandidateWrite{Err: err}
	}
	cfg := cloneConfig(snap.Candidate)
	if err := update(&cfg); err != nil {
		return CandidateWrite{Err: err}
	}
	if err := cfg.Validate(); err != nil {
		return CandidateWrite{Err: err}
	}
	targetRev, err := Revision(cfg)
	if err != nil {
		return CandidateWrite{Err: err}
	}
	if targetRev == snap.Revision {
		return CandidateWrite{Config: cfg, Revision: targetRev, Changed: false}
	}
	return s.writeLocked(cfg)
}

// Restore writes cfg as the candidate only when expectedRevision matches its
// current effective revision. When the effective candidate already equals cfg,
// it performs no write.
func (s *CandidateStore) Restore(cfg Config, expectedRevision int64) CandidateWrite {
	unlock := s.lock()
	defer unlock()
	snap, err := s.loadLocked()
	if err != nil {
		return CandidateWrite{Err: err}
	}
	if expectedRevision != snap.Revision {
		return CandidateWrite{Err: vmerrors.New(vmerrors.CodeConflict, "engine.discard",
			"expected_revision does not match the candidate revision")}
	}
	if err := cfg.Validate(); err != nil {
		return CandidateWrite{Err: err}
	}
	targetRev, err := Revision(cfg)
	if err != nil {
		return CandidateWrite{Err: err}
	}
	if targetRev == snap.Revision {
		return CandidateWrite{Config: snap.Candidate, Revision: targetRev, Changed: false}
	}
	return s.writeLocked(cfg)
}

func (s *CandidateStore) writeLocked(cfg Config) CandidateWrite {
	body, err := MarshalCandidate(cfg)
	if err != nil {
		return CandidateWrite{Err: err}
	}
	rev, err := Revision(cfg)
	if err != nil {
		return CandidateWrite{Err: err}
	}
	outcome, err := s.backend.WriteAtomicOutcome(CandidateFileName, body, storage.FileMode)
	if err != nil {
		return CandidateWrite{
			Outcome: outcome,
			Err: vmerrors.Wrap(vmerrors.CodeStorage, "engine.candidate",
				fmt.Errorf("%s: published=%t: %w", CandidateFileName, outcome.Published(), err)),
		}
	}
	return CandidateWrite{Config: cfg, Revision: rev, Outcome: outcome, Changed: true}
}

func cloneConfig(cfg Config) Config {
	out := cfg
	out.UDP.Allowlist = append([]PortRange(nil), cfg.UDP.Allowlist...)
	if out.UDP.Allowlist == nil {
		out.UDP.Allowlist = []PortRange{}
	}
	if cfg.ManualServerID != nil {
		id := *cfg.ManualServerID
		out.ManualServerID = &id
	}
	if cfg.Logs != nil {
		logs := *cfg.Logs
		out.Logs = &logs
	}
	return out
}
