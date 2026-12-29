package txn

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const (
	journalFile        = "tx/journal.json"
	txnDir             = "tx"
	previousSettings   = "tx/previous-settings.json"
	previousXray       = "tx/previous-xray.json"
	previousMarker     = "tx/previous-marker.json"
	journalSchema      = 1
	defaultWaitTimeout = 5 * time.Second
	defaultPoll        = 50 * time.Millisecond
	defaultPhaseLimit  = 60 * time.Second
)

// Options configures the production Transaction Manager.
type Options struct {
	Store      Store
	Root       string
	Candidates *config.CandidateStore
	Engine     Engine
	Xray       Xray
	Policy     Policy
	Now        func() time.Time
	Log        logging.Logger
	// OnDegraded reports an explicit degraded/critical diagnostic. It must not
	// withdraw management-plane availability.
	OnDegraded func(reason string)
	// OnRecoveryFailed reports an unresolved transaction recovery failure. The
	// Core uses it to withdraw readiness and keep the VPN gate closed while the
	// management plane stays available.
	OnRecoveryFailed func(reason string)
	// Wait bounds readiness polling; phase timeouts are bounded similarly.
	WaitTimeout  time.Duration
	PollInterval time.Duration
	// Hook is used only by focused tests to inject a crash at a named durable
	// boundary. Production leaves it nil.
	CrashPoint func(point string)
}

type journalRecord struct {
	SchemaVersion    int       `json:"schema_version"`
	Operation        Operation `json:"operation"`
	ExpectedRevision int64     `json:"expected_revision"`
	ClientToken      string    `json:"client_token,omitempty"`
	OriginalError    string    `json:"original_error,omitempty"`
	OriginalCode     string    `json:"original_code,omitempty"`
	RollbackError    string    `json:"rollback_error,omitempty"`

	PreviousSnapshotID      string `json:"previous_snapshot_id,omitempty"`
	PreviousMarkerPresent   bool   `json:"previous_marker_present"`
	PreviousSettingsPresent bool   `json:"previous_settings_present"`
	PreviousXrayPresent     bool   `json:"previous_xray_present"`

	TargetSnapshotID       string             `json:"target_snapshot_id,omitempty"`
	TargetSnapshotSHA256   string             `json:"target_snapshot_sha256,omitempty"`
	TargetConfigSHA256     string             `json:"target_config_sha256,omitempty"`
	TargetXraySHA256       string             `json:"target_xray_sha256,omitempty"`
	TargetPolicyGeneration uint64             `json:"target_policy_generation,omitempty"`
	PolicyAlwaysDirect     []string           `json:"policy_always_direct,omitempty"`
	PolicyUDP              []config.PortRange `json:"policy_udp,omitempty"`
	Recovery               RecoveryInfo       `json:"recovery,omitempty"`
}

type runtimeCheck struct {
	Outcome        string
	Snapshot       *config.LastGoodSnapshot
	PreviousIntent bool
}

// Manager is the production D-06 Transaction Manager.
type Manager struct {
	store          Store
	root           string
	candidates     *config.CandidateStore
	engine         Engine
	xray           Xray
	policy         Policy
	now            func() time.Time
	log            logging.Logger
	onDegraded     func(string)
	onRecoveryFail func(string)
	wait           time.Duration
	poll           time.Duration
	crash          func(string)

	// opMu serializes complete transactions, explicit rollback and recovery.
	opMu sync.Mutex
	// mu guards observable state only; Status never waits for a running
	// transaction.
	mu          sync.Mutex
	latest      Operation
	hasLatest   bool
	lastToken   string
	tokenOp     Operation
	tokenTerm   bool
	tokenCode   vmerrors.Code
	tokenErr    string
	started     bool
	attempted   bool // automatic recovery attempted in this daemon lifetime
	recoverFail bool
	pending     *runtimeCheck
}

// NewManager creates the production Transaction Manager.
func NewManager(opts Options) (*Manager, error) {
	if opts.Store == nil || opts.Candidates == nil || opts.Engine == nil || opts.Xray == nil || opts.Policy == nil {
		return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "txn.new",
			"store, candidate store, engine, xray and policy are required")
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	wait := opts.WaitTimeout
	if wait <= 0 {
		wait = defaultWaitTimeout
	}
	poll := opts.PollInterval
	if poll <= 0 {
		poll = defaultPoll
	}
	root := opts.Root
	if strings.TrimSpace(root) == "" {
		if named, ok := opts.Store.(interface{ Root() string }); ok {
			root = named.Root()
		}
	}
	return &Manager{
		store:          opts.Store,
		root:           root,
		candidates:     opts.Candidates,
		engine:         opts.Engine,
		xray:           opts.Xray,
		policy:         opts.Policy,
		now:            now,
		log:            opts.Log,
		onDegraded:     opts.OnDegraded,
		onRecoveryFail: opts.OnRecoveryFailed,
		wait:           wait,
		poll:           poll,
		crash:          opts.CrashPoint,
	}, nil
}

// Name implements core.Component.
func (m *Manager) Name() string { return "txn" }

// Stop implements core.Component. It changes no durable or runtime state.
func (m *Manager) Stop(context.Context) error { return nil }

func (m *Manager) info(msg string, kv ...any) {
	if m.log != nil {
		m.log.Info(msg, kv...)
	}
}

func (m *Manager) warn(msg string, kv ...any) {
	if m.log != nil {
		m.log.Warn(msg, kv...)
	}
}

func (m *Manager) crashAt(point string) {
	if m.crash != nil {
		m.crash(point)
	}
}

func (m *Manager) publish(op Operation) {
	m.mu.Lock()
	m.latest = cloneOperation(op)
	m.hasLatest = true
	m.mu.Unlock()
}

func cloneOperation(op Operation) Operation {
	out := op
	if op.P2 != nil {
		v := *op.P2
		out.P2 = &v
	}
	if op.P6 != nil {
		v := *op.P6
		out.P6 = &v
	}
	if op.Rollback != nil {
		v := *op.Rollback
		out.Rollback = &v
	}
	if op.Commit != nil {
		v := *op.Commit
		out.Commit = &v
	}
	if op.Recovery != nil {
		v := *op.Recovery
		out.Recovery = &v
	}
	return out
}

func (m *Manager) ensureLayout() error {
	if err := m.store.EnsureRoot(storage.DirMode); err != nil {
		return err
	}
	if err := m.store.EnsureDir(txnDir, storage.DirMode); err != nil {
		return err
	}
	if err := m.store.EnsureDir(config.LastGoodDir, storage.DirMode); err != nil {
		return err
	}
	return nil
}

func (m *Manager) readJournal() (journalRecord, bool, error) {
	body, err := m.store.Read(journalFile)
	if err != nil {
		if vmerrors.Is(err, vmerrors.CodeNotFound) {
			return journalRecord{}, false, nil
		}
		return journalRecord{}, false, err
	}
	var rec journalRecord
	if err := json.Unmarshal(body, &rec); err != nil {
		return journalRecord{}, false, vmerrors.Wrap(vmerrors.CodeStorage, "txn.journal", err)
	}
	if rec.SchemaVersion != journalSchema {
		return journalRecord{}, false, vmerrors.New(vmerrors.CodeStorage, "txn.journal", "unsupported transaction journal schema")
	}
	return rec, true, nil
}

func (m *Manager) writeJournal(rec *journalRecord) error {
	rec.SchemaVersion = journalSchema
	body, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeInternal, "txn.journal.marshal", err)
	}
	body = append(body, '\n')
	outcome, err := m.store.WriteAtomicOutcome(journalFile, body, storage.FileMode)
	if err != nil {
		return vmerrors.New(vmerrors.CodeStorage, "txn.journal",
			fmt.Sprintf("transaction journal write failed (published=%t): %v", outcome.Published(), err))
	}
	m.publish(rec.Operation)
	return nil
}

func sanitizeMessage(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.Join(strings.Fields(err.Error()), " ")
	if len(msg) > 1024 {
		msg = msg[:1024]
	}
	return msg
}

func (m *Manager) markDegraded(reason string) {
	if m.onDegraded != nil && strings.TrimSpace(reason) != "" {
		m.onDegraded(reason)
	}
}

func (m *Manager) readBackup(name string) ([]byte, bool, error) {
	body, err := m.store.Read(name)
	if err != nil {
		if vmerrors.Is(err, vmerrors.CodeNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return body, true, nil
}

func (m *Manager) backupFile(source, dest string) ([]byte, bool, error) {
	body, err := m.store.Read(source)
	if err != nil {
		if vmerrors.Is(err, vmerrors.CodeNotFound) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if _, err := m.store.WriteAtomicOutcome(dest, body, storage.FileMode); err != nil {
		return nil, false, vmerrors.New(vmerrors.CodeStorage, "txn.backup",
			fmt.Sprintf("previous file backup failed for %s: %v", backupLabel(dest), err))
	}
	return body, true, nil
}

func backupLabel(name string) string {
	switch name {
	case previousSettings:
		return "settings"
	case previousXray:
		return "xray configuration"
	case previousMarker:
		return "confirmed marker"
	default:
		return "file"
	}
}

func (m *Manager) deadlinedContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(ctx, defaultPhaseLimit)
}

func (m *Manager) errCode(err error) vmerrors.Code {
	return codeOr(err, vmerrors.CodeInternal)
}

func codeOr(err error, fallback vmerrors.Code) vmerrors.Code {
	if err == nil {
		return fallback
	}
	if code := vmerrors.CodeOf(err); code != "" {
		return code
	}
	return fallback
}
