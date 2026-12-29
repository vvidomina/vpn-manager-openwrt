package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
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

// CandidateStore owns candidate read-modify-write operations. Each operation
// takes the process-local mutex and a blocking exclusive OS lock on the shared
// per-root settings.candidate.lock file, so independent processes (the daemon
// and the one-shot auto-update process) serialize the complete read, revision
// check, mutation, validation, revision calculation and atomic publication.
// The lock file is separate from the candidate document and is never replaced.
type CandidateStore struct {
	backend CandidateBackend
	key     string
	root    string
}

// CandidateSnapshot is one consistent view of the confirmed and effective
// candidate settings documents. Candidate. Intent is always the confirmed
// runtime intent: a legacy or stale Intent stored in the candidate file is
// never authoritative.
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
// persistent root: it selects the shared in-process mutex and the shared
// settings.candidate.lock file inside that root.
func NewCandidateStore(backend CandidateBackend, key string) *CandidateStore {
	key = strings.TrimSpace(key)
	root := ""
	if key == "" {
		key = fmt.Sprintf("%p", backend)
	} else {
		root = filepath.Clean(key)
		key = root
	}
	return &CandidateStore{backend: backend, key: key, root: root}
}

// WithCandidateLock runs fn under the same per-root candidate serialization
// used by CandidateStore. Bootstrap uses it for candidate initialization so
// that every candidate-file writer participates in the single lock protocol.
// The blocking OS lock is used only for bounded local file work.
func WithCandidateLock(root string, fn func() error) error {
	if fn == nil {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "candidate.lock", "callback is required")
	}
	root = strings.TrimSpace(root)
	if root == "" {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "candidate.lock", "persistent root is empty")
	}
	release, err := lockCandidateRoot(filepath.Clean(root))
	if err != nil {
		return err
	}
	defer release()
	return fn()
}

func lockCandidateRoot(root string) (func(), error) {
	if root == "" {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "candidate.lock",
			"candidate lock root is not configured")
	}
	mu := candidateMutex(root)
	mu.Lock()
	releaseFile, err := acquireCandidateLock(filepath.Join(root, CandidateLockFileName))
	if err != nil {
		mu.Unlock()
		return nil, err
	}
	return func() {
		releaseFile()
		mu.Unlock()
	}, nil
}

func (s *CandidateStore) lock() (func(), error) {
	if s.root == "" {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "candidate.lock",
			"candidate lock root is not configured")
	}
	return lockCandidateRoot(s.root)
}

// Load returns the confirmed settings document and the effective candidate.
func (s *CandidateStore) Load() (CandidateSnapshot, error) {
	unlock, err := s.lock()
	if err != nil {
		return CandidateSnapshot{}, err
	}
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
	// Runtime intent is authoritative. A legacy or stale intent in the
	// candidate file never becomes the effective candidate intent.
	candidate.Intent = confirmed.Intent
	rev, err := EditableRevision(candidate)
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
// effective revision. It never writes the confirmed settings document and
// never changes the runtime intent stored there.
func (s *CandidateStore) Save(cfg Config, expectedRevision int64) CandidateWrite {
	unlock, err := s.lock()
	if err != nil {
		return CandidateWrite{Err: err}
	}
	defer unlock()
	snap, err := s.loadLocked()
	if err != nil {
		return CandidateWrite{Err: err}
	}
	if expectedRevision != snap.Revision {
		return CandidateWrite{Err: vmerrors.New(vmerrors.CodeConflict, "engine.candidate",
			"expected_revision does not match the candidate revision")}
	}
	cfg.Intent = snap.Confirmed.Intent
	if err := cfg.Validate(); err != nil {
		return CandidateWrite{Err: err}
	}
	return s.writeLocked(cfg)
}

// Update performs one serialized read-modify-write of the candidate under the
// candidate lock. A no-op update (same canonical revision) performs no write.
// A callback cannot change the runtime intent.
func (s *CandidateStore) Update(update func(*Config) error) CandidateWrite {
	unlock, err := s.lock()
	if err != nil {
		return CandidateWrite{Err: err}
	}
	defer unlock()
	snap, err := s.loadLocked()
	if err != nil {
		return CandidateWrite{Err: err}
	}
	cfg := cloneConfig(snap.Candidate)
	if err := update(&cfg); err != nil {
		return CandidateWrite{Err: err}
	}
	cfg.Intent = snap.Confirmed.Intent
	if err := cfg.Validate(); err != nil {
		return CandidateWrite{Err: err}
	}
	targetRev, err := EditableRevision(cfg)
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
// it performs no write. The written candidate always carries the current
// confirmed runtime intent, never an intent from cfg or a stale candidate.
func (s *CandidateStore) Restore(cfg Config, expectedRevision int64) CandidateWrite {
	unlock, err := s.lock()
	if err != nil {
		return CandidateWrite{Err: err}
	}
	defer unlock()
	snap, err := s.loadLocked()
	if err != nil {
		return CandidateWrite{Err: err}
	}
	if expectedRevision != snap.Revision {
		return CandidateWrite{Err: vmerrors.New(vmerrors.CodeConflict, "engine.discard",
			"expected_revision does not match the candidate revision")}
	}
	cfg.Intent = snap.Confirmed.Intent
	if err := cfg.Validate(); err != nil {
		return CandidateWrite{Err: err}
	}
	targetRev, err := EditableRevision(cfg)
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
	rev, err := EditableRevision(cfg)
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
