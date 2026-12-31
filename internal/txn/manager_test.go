package txn

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

type faultStore struct {
	*storage.Store
	failName    string
	failOutcome storage.WriteOutcome
	failOnce    bool
	failErr     error
	writeCalls  int
}

func (f *faultStore) WriteAtomicOutcome(name string, data []byte, perm os.FileMode) (storage.WriteOutcome, error) {
	f.writeCalls++
	match := f.failName != "" && (name == f.failName || (strings.HasSuffix(f.failName, "*") && strings.HasPrefix(name, strings.TrimSuffix(f.failName, "*"))))
	if match && f.failErr != nil {
		out := f.failOutcome
		if f.failOnce {
			f.failName = ""
		}
		return out, f.failErr
	}
	return f.Store.WriteAtomicOutcome(name, data, perm)
}

type fakeEngine struct {
	store        *faultStore
	prepareCalls int
	observeCalls int
	activated    []Artifact
	prepareErr   error
	observeErr   error
	obs          OutboundObservation
	prepareHook  func()
	mu           sync.Mutex
}

func (e *fakeEngine) PrepareCandidate(ctx context.Context, cfg config.Config) (Artifact, error) {
	e.mu.Lock()
	e.prepareCalls++
	hook := e.prepareHook
	err := e.prepareErr
	e.mu.Unlock()
	if hook != nil {
		hook()
	}
	if err != nil {
		return Artifact{}, err
	}
	// Deterministic valid JSON artifact derived only from confirmed editable
	// settings; secrets are never logged or exposed by tests.
	body := []byte(fmt.Sprintf("{\"outbounds\":[{\"tag\":\"srv_test\",\"protocol\":\"vless\"}],\"direct_on_failure\":%t,\"udp_ranges\":%d,\"active_profile_id\":%q}\n",
		cfg.DirectOnFail, len(cfg.UDP.Allowlist), cfg.ActiveProfileID))
	sum := sha256.Sum256(body)
	return Artifact{
		ConfigJSON:    body,
		ConfigSHA256:  hex.EncodeToString(sum[:]),
		InputsSHA256:  hex.EncodeToString(sum[:]),
		Strategy:      string(cfg.Strategy),
		SelectionMode: string(cfg.SelectionMode),
		ProfileID:     activeProfileOr(cfg.ActiveProfileID),
		ServerIDs:     []string{"srv_1"},
		AppliedAt:     time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC),
	}, nil
}

func (e *fakeEngine) ObserveOutbound(ctx context.Context) (OutboundObservation, error) {
	e.mu.Lock()
	e.observeCalls++
	obs, err := e.obs, e.observeErr
	e.mu.Unlock()
	if err != nil {
		return OutboundObservation{}, err
	}
	return obs, nil
}

func (e *fakeEngine) CurrentArtifact(ctx context.Context) ([]byte, error) {
	return e.store.Read(xrayConfigFile)
}

func (e *fakeEngine) ActivateCommitted(ctx context.Context, art Artifact) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.activated = append(e.activated, art)
	return nil
}

type fakeXray struct {
	store         *faultStore
	now           func() time.Time
	running       bool
	pid           int
	startTime     uint64
	configHash    string
	starts        int
	stops         int
	startedCfgs   [][]byte
	startErr      error
	failNextStart bool
	startErrOnce  bool
	stopErr       error
	nextNotReady  bool
	notReady      bool

	state          string
	tcpVerified    bool
	udpVerified    bool
	tcpTransparent bool
	udpTransparent bool
	wrongHash      string
	wrongPID       bool
	configGen      uint64
	zeroConfigGen  bool
	observedAt     time.Time
	useObserved    bool
}

func newFakeXray(store *faultStore, now func() time.Time) *fakeXray {
	return &fakeXray{
		store: store, now: now,
		tcpVerified: true, udpVerified: true,
		tcpTransparent: true, udpTransparent: true,
		state: xray.ReadinessReady,
	}
}

func (x *fakeXray) setRunning(cfg []byte) {
	x.running = true
	x.pid = 100 + x.starts
	x.startTime = uint64(1000 + x.starts)
	sum := sha256.Sum256(cfg)
	x.configHash = hex.EncodeToString(sum[:])
}

func (x *fakeXray) Status(context.Context) (xray.Status, error) {
	return xray.Status{Running: x.running, PID: x.pid}, nil
}

func (x *fakeXray) Start(ctx context.Context, cfg []byte) (xray.Status, error) {
	x.starts++
	x.startedCfgs = append(x.startedCfgs, append([]byte(nil), cfg...))
	if x.startErr != nil && (!x.startErrOnce || x.failNextStart) {
		if x.startErrOnce {
			x.failNextStart = false
		}
		return xray.Status{}, x.startErr
	}
	x.setRunning(cfg)
	x.pid = 100 + x.starts
	x.startTime = uint64(1000 + x.starts)
	x.notReady = false
	if x.nextNotReady {
		x.notReady = true
		x.nextNotReady = false
	}
	return xray.Status{Running: true, PID: x.pid}, nil
}

func (x *fakeXray) Stop(context.Context) error {
	x.stops++
	if x.stopErr != nil {
		return x.stopErr
	}
	x.running = false
	x.pid = 0
	return nil
}

func (x *fakeXray) TProxyReadiness(ctx context.Context, port int) (xray.ReadinessSnapshot, error) {
	snap := xray.ReadinessSnapshot{
		State:            x.state,
		PID:              x.pid,
		StartTime:        x.startTime,
		ConfigGeneration: 1,
		ConfigHash:       x.configHash,
		Address:          xray.TProxyListenAddress,
		Port:             xray.TProxyListenPort,
		TCP: xray.SocketReadiness{
			Verified: x.tcpVerified, Address: xray.TProxyListenAddress, Port: xray.TProxyListenPort,
			IPTransparent: x.tcpTransparent,
		},
		UDP: xray.SocketReadiness{
			Verified: x.udpVerified, Address: xray.TProxyListenAddress, Port: xray.TProxyListenPort,
			IPTransparent: x.udpTransparent,
		},
		ObservedAt: x.now(),
	}
	if x.zeroConfigGen {
		snap.ConfigGeneration = 0
	} else if x.configGen != 0 {
		snap.ConfigGeneration = x.configGen
	}
	if x.notReady {
		snap.State = xray.ReadinessNotReady
	}
	if x.wrongHash != "" {
		snap.ConfigHash = x.wrongHash
	}
	if x.wrongPID {
		snap.PID = snap.PID + 1
	}
	if x.useObserved {
		snap.ObservedAt = x.observedAt
	}
	if port != xray.TProxyListenPort {
		return snap, vmerrors.New(vmerrors.CodeInvalidArgument, "fake.xray", "unexpected port")
	}
	return snap, nil
}

type fakePolicy struct {
	now        func() time.Time
	generation uint64
	applied    *policy.Applied
	desired    *policy.PolicyProjection
	mismatch   bool
	unknown    bool
	txnActive  bool
	txnApplied bool
	txnStaged  bool

	stageCalls    int
	applyCalls    int
	rollbackCalls int
	commitCalls   int

	stageErr     error
	applyErr     error
	applyPartial bool
	rollbackErr  error
	verifyErr    error
	verifyHook   func(call int, st *policy.Status) error
	onApply      func()
	verifyCalls  int
}

func newFakePolicy(now func() time.Time) *fakePolicy {
	return &fakePolicy{now: now, generation: 10}
}

func (p *fakePolicy) projectionFromPlan(plan policy.Plan) policy.PolicyProjection {
	return policy.ProjectionFor(plan.Desired.AlwaysDirect, plan.Desired.UDPPorts)
}

func (p *fakePolicy) CurrentApplied(context.Context) (policy.Applied, bool) {
	if p.applied == nil {
		return policy.Applied{}, false
	}
	return *p.applied, true
}

func (p *fakePolicy) BeginTransaction(ctx context.Context) (policy.Applied, bool, error) {
	if p.txnActive {
		return policy.Applied{}, false, vmerrors.New(vmerrors.CodeInvalidState, "fake.policy", "transaction already active")
	}
	p.txnActive = true
	p.txnApplied = false
	p.txnStaged = false
	if p.applied != nil {
		return *p.applied, true, nil
	}
	return policy.Applied{}, false, nil
}

func (p *fakePolicy) AbortTransaction(ctx context.Context) error {
	if p.txnActive && !p.txnApplied {
		p.txnActive = false
		p.txnStaged = false
	}
	return nil
}

// BeginMutation mirrors the coordinator mutation boundary so tests can prove
// that a device/UDP mutation is refused while a transaction lease is held.
func (p *fakePolicy) BeginMutation() (func(), error) {
	if p.txnActive {
		return nil, vmerrors.New(vmerrors.CodeInvalidState, "fake.policy", "policy transaction is active")
	}
	return func() {}, nil
}

func (p *fakePolicy) StageTransaction(ctx context.Context, udp []policy.PortRange) (policy.Plan, error) {
	p.stageCalls++
	if p.stageErr != nil {
		return policy.Plan{}, p.stageErr
	}
	if p.txnStaged {
		return policy.Plan{}, vmerrors.New(vmerrors.CodeInvalidState, "fake.policy", "transaction already active")
	}
	p.generation++
	plan := policy.Plan{
		Generation: p.generation,
		PlanID:     fmt.Sprintf("plan-%d", p.generation),
		TProxyPort: xray.TProxyListenPort,
		Desired: policy.Desired{
			Mode: policy.ModeCapture, Generation: p.generation, Reason: "TRANSACTION_APPLY",
			AlwaysDirect: []string{"aa:bb:cc:dd:ee:ff"},
			UDPPorts:     policy.CanonicalUDPAllowlist(udp), TProxyPort: xray.TProxyListenPort,
		},
	}
	p.txnActive = true
	p.txnStaged = true
	return plan, nil
}

func (p *fakePolicy) applyRecord(plan policy.Plan) policy.Applied {
	return policy.Applied{Plan: plan, Generation: plan.Generation, AppliedAt: p.now()}
}

func (p *fakePolicy) ApplyTransaction(ctx context.Context, plan policy.Plan) (policy.Applied, error) {
	p.applyCalls++
	app := p.applyRecord(plan)
	if p.applyErr != nil {
		if p.applyPartial {
			rec := app
			p.applied = &rec
			p.txnApplied = true
		}
		if p.onApply != nil {
			p.onApply()
		}
		return policy.Applied{}, p.applyErr
	}
	rec := app
	p.applied = &rec
	p.txnApplied = true
	if p.onApply != nil {
		p.onApply()
	}
	return app, nil
}

func (p *fakePolicy) CommitTransaction(ctx context.Context) error {
	p.commitCalls++
	if !p.txnActive || !p.txnApplied || p.applied == nil {
		return vmerrors.New(vmerrors.CodeInvalidState, "fake.policy", "no applied transaction")
	}
	p.txnActive = false
	p.txnApplied = false
	p.txnStaged = false
	return nil
}

func (p *fakePolicy) RollbackTransaction(ctx context.Context, prev *policy.Applied) error {
	p.rollbackCalls++
	if p.rollbackErr != nil {
		return p.rollbackErr
	}
	wasApplied := p.txnApplied
	p.txnActive = false
	p.txnApplied = false
	p.txnStaged = false
	if !wasApplied {
		return nil
	}
	if prev == nil {
		p.applied = nil
		return nil
	}
	cp := *prev
	p.applied = &cp
	return nil
}

func (p *fakePolicy) VerifyTransaction(ctx context.Context, generation uint64, macs []string, udp []policy.PortRange) (policy.Status, error) {
	p.verifyCalls++
	st := policy.Status{}
	if p.applied != nil {
		app := *p.applied
		proj := p.projectionFromPlan(app.Plan)
		st.Present = true
		st.Owned = true
		st.Generation = app.Generation
		st.ExpectedGeneration = app.Generation
		st.Mode = app.Plan.Desired.Mode
		st.ListenerReady = true
		st.AppliedPolicy = &proj
	}
	if p.verifyHook != nil {
		if err := p.verifyHook(p.verifyCalls, &st); err != nil {
			return st, err
		}
	}
	if p.verifyErr != nil {
		return st, p.verifyErr
	}
	return st, nil
}

func (p *fakePolicy) Status(ctx context.Context) (policy.Status, error) {
	st := policy.Status{}
	desired := policy.ProjectionFor(nil, nil)
	if p.desired != nil {
		desired = *p.desired
	} else if p.applied != nil {
		desired = p.projectionFromPlan(p.applied.Plan)
	}
	st.DesiredPolicy = &desired
	if p.applied != nil {
		app := *p.applied
		proj := p.projectionFromPlan(app.Plan)
		st.Present = true
		st.Owned = true
		st.Generation = app.Generation
		st.ExpectedGeneration = app.Generation
		st.Mode = app.Plan.Desired.Mode
		st.ListenerReady = true
		st.AppliedPolicy = &proj
		if proj.Equal(desired) && !p.mismatch && !p.unknown {
			st.Synchronized = true
			st.SyncState = policy.SyncSynchronized
		} else {
			st.Mismatch = true
			st.DesiredAppliedMismatch = !proj.Equal(desired)
			st.RecoveryRequired = true
			st.SyncState = policy.SyncMismatch
			if p.mismatch {
				st.BackendMismatch = true
			}
			if p.unknown {
				st.SyncState = policy.SyncUnknown
				st.ReconcileError = "device desired state unavailable"
			}
		}
	} else {
		st.SyncState = policy.SyncInactive
		if p.mismatch {
			st.Mismatch = true
			st.BackendMismatch = true
			st.RecoveryRequired = true
			st.SyncState = policy.SyncMismatch
		}
		if p.unknown {
			st.Mismatch = true
			st.RecoveryRequired = true
			st.SyncState = policy.SyncUnknown
			st.ReconcileError = "device desired state unavailable"
		}
	}
	return st, nil
}

type testHarness struct {
	t               *testing.T
	root            string
	store           *storage.Store
	fs              *faultStore
	candidates      *config.CandidateStore
	engine          *fakeEngine
	xray            *fakeXray
	policy          *fakePolicy
	now             time.Time
	baseCfg         config.Config
	initialSettings []byte
	candidateFile   []byte
	degraded        []string
	mgr             *Manager
}

func newHarness(t *testing.T) *testHarness {
	t.Helper()
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	root := t.TempDir()
	st, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureRoot(storage.DirMode); err != nil {
		t.Fatal(err)
	}
	fs := &faultStore{Store: st}
	base := config.Default()
	base.Intent = config.IntentEnabled
	base.DirectOnFail = true
	settingsBytes, err := config.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := st.WriteAtomicOutcome(config.SettingsFileName, settingsBytes, storage.FileMode); err != nil || out != storage.WritePublished {
		t.Fatalf("seed settings: %v %v", out, err)
	}
	cs := config.NewCandidateStore(st, root)
	initial, err := cs.Load()
	if err != nil {
		t.Fatal(err)
	}
	candidate := base
	candidate.DirectOnFail = false
	res := cs.Save(candidate, initial.Revision)
	if res.Err != nil {
		t.Fatalf("seed candidate: %v", res.Err)
	}
	candidateFile, err := st.Read(config.CandidateFileName)
	if err != nil {
		t.Fatal(err)
	}
	h := &testHarness{
		t: t, root: root, store: st, fs: fs, candidates: cs,
		now: now, baseCfg: base, initialSettings: settingsBytes,
		candidateFile: candidateFile,
	}
	h.engine = &fakeEngine{store: fs, obs: OutboundObservation{State: "ok", Healthy: true, Reason: "OBSERVATORY_FRESH_SELECTED_OUTBOUND"}}
	h.xray = newFakeXray(fs, func() time.Time { return now })
	h.policy = newFakePolicy(func() time.Time { return now })
	h.mgr = h.buildManager(fs, h.engine, h.xray, h.policy)
	return h
}

func (h *testHarness) buildManager(store Store, eng Engine, xr Xray, pol Policy) *Manager {
	h.t.Helper()
	mgr, err := NewManager(Options{
		Store: store, Root: h.root, Candidates: h.candidates,
		Engine: eng, Xray: xr, Policy: pol,
		Now:         func() time.Time { return h.now },
		WaitTimeout: 80 * time.Millisecond, PollInterval: 5 * time.Millisecond,
		OnDegraded: func(reason string) { h.degraded = append(h.degraded, reason) },
	})
	if err != nil {
		h.t.Fatal(err)
	}
	return mgr
}

func (h *testHarness) revision() int64 {
	h.t.Helper()
	snap, err := h.candidates.Load()
	if err != nil {
		h.t.Fatal(err)
	}
	return snap.Revision
}

func (h *testHarness) request(id, token string) Request {
	return Request{OpID: id, Reason: "test", ExpectedRevision: h.revision(), RevisionSet: true, ClientToken: token}
}

func (h *testHarness) applyInitial(id string) Operation {
	h.t.Helper()
	op, err := h.mgr.Begin(context.Background(), h.request(id, "tok-"+id))
	if err != nil {
		h.t.Fatalf("initial apply: %v (op=%+v)", err, op)
	}
	return op
}

func (h *testHarness) editCandidate(allowlist []config.PortRange) int64 {
	h.t.Helper()
	snap, err := h.candidates.Load()
	if err != nil {
		h.t.Fatal(err)
	}
	cfg := snap.Candidate
	cfg.UDP.Allowlist = allowlist
	res := h.candidates.Save(cfg, snap.Revision)
	if res.Err != nil {
		h.t.Fatalf("edit candidate: %v", res.Err)
	}
	return res.Revision
}

func (h *testHarness) markerExists() bool {
	_, err := h.store.Read(config.ConfirmedMarkerFileName)
	return err == nil
}

func (h *testHarness) settings() config.Config {
	h.t.Helper()
	body, err := h.store.Read(config.SettingsFileName)
	if err != nil {
		h.t.Fatal(err)
	}
	cfg, err := config.ParseBytes(body)
	if err != nil {
		h.t.Fatal(err)
	}
	return cfg
}

func (h *testHarness) markerSnapshot() config.LastGoodSnapshot {
	h.t.Helper()
	body, err := h.store.Read(config.ConfirmedMarkerFileName)
	if err != nil {
		h.t.Fatalf("read marker: %v", err)
	}
	snap, _, _, err := config.ReadConfirmedSnapshot(h.store, body)
	if err != nil {
		h.t.Fatalf("validate marker/snapshot: %v", err)
	}
	return snap
}

func (h *testHarness) configureRuntimeFromSnapshot(snap config.LastGoodSnapshot) {
	h.t.Helper()
	cfg, err := config.ParseBytes(snap.Settings)
	if err != nil {
		h.t.Fatal(err)
	}
	if cfg.Intent == config.IntentEnabled {
		h.xray.setRunning(snap.XrayConfig)
		gen := uint64(50)
		plan := policy.Plan{
			Generation: gen, PlanID: "startup-plan", TProxyPort: xray.TProxyListenPort,
			Desired: policy.Desired{
				Mode: policy.ModeCapture, Generation: gen,
				AlwaysDirect: append([]string(nil), snap.Policy.AlwaysDirect...),
				UDPPorts:     configPolicyRanges(snap.Policy.UDPAllowlist),
				TProxyPort:   xray.TProxyListenPort,
			},
		}
		app := policy.Applied{Plan: plan, Generation: gen, AppliedAt: h.now}
		h.policy.applied = &app
		h.policy.generation = gen
	} else {
		h.xray.running = false
		h.policy.applied = nil
	}
}

func (h *testHarness) journal() journalRecord {
	h.t.Helper()
	rec, exists, err := h.mgr.readJournal()
	if err != nil || !exists {
		h.t.Fatalf("journal exists=%t err=%v", exists, err)
	}
	return rec
}

var errInjected = errors.New("injected storage failure")

func TestApplySuccessInitialActivationSkippedP2ReadyLocalCommit(t *testing.T) {
	h := newHarness(t)
	req := h.request("op-1", "client-1")
	op, err := h.mgr.Begin(context.Background(), req)
	if err != nil {
		t.Fatalf("Begin: %v (op=%+v)", err, op)
	}
	if op.State != StateCommitted || op.Result != "committed" {
		t.Fatalf("operation = %+v", op)
	}
	if op.P2 == nil || op.P2.Status != "SKIPPED" || op.P2.Reason != "NO_RUNNING_MANAGED_XRAY" {
		t.Fatalf("P2 = %+v, want SKIPPED/NO_RUNNING_MANAGED_XRAY", op.P2)
	}
	if op.P6 == nil || op.P6.Status != "READY_LOCAL" || op.P6.Scope != "local_runtime_readiness_only" {
		t.Fatalf("P6 = %+v, want READY_LOCAL with local-only scope", op.P6)
	}
	if op.P6.OperationID != "op-1" || op.P6.CandidateRevision != req.ExpectedRevision || op.P6.PolicyGeneration == 0 {
		t.Fatalf("P6 binding incomplete: %+v", op.P6)
	}
	if op.Commit == nil || op.Commit.SnapshotID == "" || op.SnapshotID != op.Commit.SnapshotID {
		t.Fatalf("commit result = %+v snapshot=%q", op.Commit, op.SnapshotID)
	}
	if !h.xray.running || h.xray.starts != 1 {
		t.Fatalf("xray running=%t starts=%d", h.xray.running, h.xray.starts)
	}
	if h.policy.applied == nil || h.policy.applied.Generation != op.P6.PolicyGeneration || h.policy.commitCalls != 1 {
		t.Fatalf("policy applied=%+v commitCalls=%d", h.policy.applied, h.policy.commitCalls)
	}
	if len(h.engine.activated) != 1 || h.engine.activated[0].ConfigSHA256 != op.P6.ConfigSHA256 {
		t.Fatalf("engine activation = %+v", h.engine.activated)
	}
	snap := h.markerSnapshot()
	if snap.SnapshotID != op.Commit.SnapshotID || snap.EditableRevision != req.ExpectedRevision {
		t.Fatalf("confirmed snapshot = %+v", snap)
	}
	if string(snap.XrayConfig) != string(h.xray.startedCfgs[0]) {
		t.Fatal("snapshot xray artifact differs from started candidate artifact")
	}
	if h.policy.applied.Generation != snap.Policy.Generation {
		t.Fatal("snapshot policy generation differs from applied generation")
	}
	settings := h.settings()
	if settings.Intent != config.IntentEnabled || settings.DirectOnFail != false {
		t.Fatalf("confirmed settings = %+v", settings)
	}
	// Candidate file is unchanged; only confirmed state advanced.
	afterCandidate, err := h.store.Read(config.CandidateFileName)
	if err != nil || string(afterCandidate) != string(h.candidateFile) {
		t.Fatalf("candidate changed during Apply: err=%v", err)
	}
	rec := h.journal()
	if rec.Operation.State != StateCommitted || rec.Operation.P6 == nil || rec.Operation.P6.Status != "READY_LOCAL" {
		t.Fatalf("journal = %+v", rec.Operation)
	}
	if _, err := h.store.Read(previousSettings); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("backup cleanup: %v", err)
	}

	// Idempotent repeat with the same client token performs no side effects.
	starts, applies, commits := h.xray.starts, h.policy.applyCalls, h.policy.commitCalls
	again, err := h.mgr.Begin(context.Background(), req)
	if err != nil {
		t.Fatalf("idempotent repeat: %v", err)
	}
	if again.State != StateCommitted || again.ID != op.ID || again.Commit.SnapshotID != op.Commit.SnapshotID {
		t.Fatalf("idempotent repeat = %+v", again)
	}
	if h.xray.starts != starts || h.policy.applyCalls != applies || h.policy.commitCalls != commits {
		t.Fatal("idempotent repeat caused duplicate side effects")
	}

	// P2 SKIPPED does not waive P6: P6 result is still READY_LOCAL.
	if op.P6.Status != "READY_LOCAL" {
		t.Fatal("P2 SKIPPED incorrectly waived P6")
	}
}

func TestApplyStaleRevisionRejectedBeforeSideEffects(t *testing.T) {
	h := newHarness(t)
	req := h.request("op-stale", "tok-stale")
	req.ExpectedRevision++
	op, err := h.mgr.Begin(context.Background(), req)
	if !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("stale revision error = %v, want VM_ERR_CONFLICT", err)
	}
	if op.State != StateFailed {
		t.Fatalf("op = %+v", op)
	}
	if h.engine.prepareCalls != 0 || h.policy.stageCalls != 0 || h.xray.starts != 0 || h.policy.applyCalls != 0 {
		t.Fatal("stale revision caused side effects")
	}
	if h.markerExists() {
		t.Fatal("stale revision published a marker")
	}
	if _, err := h.store.Read(journalFile); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("stale revision wrote journal: %v", err)
	}
	settingsBody, _ := h.store.Read(config.SettingsFileName)
	if string(settingsBody) != string(h.initialSettings) {
		t.Fatal("stale revision changed confirmed settings")
	}
}

func TestP2FailureRollsBackBeforeRuntimeChanges(t *testing.T) {
	h := newHarness(t)
	h.applyInitial("op-init")
	prevSnap := h.markerSnapshot()
	prevStarts, prevApplies := h.xray.starts, h.policy.applyCalls
	h.engine.obs = OutboundObservation{State: "stale", Healthy: false, Reason: "OBSERVATORY_STALE"}
	h.editCandidate([]config.PortRange{{From: 443, To: 443}})
	op, err := h.mgr.Begin(context.Background(), h.request("op-p2", "tok-p2"))
	if err == nil {
		t.Fatal("P2 FAIL unexpectedly succeeded")
	}
	if op.State != StateRolledBack || op.P2 == nil || op.P2.Status != "FAIL" || op.P2.Reason != "OBSERVATORY_STALE" {
		t.Fatalf("op = %+v P2=%+v", op, op.P2)
	}
	if op.P6 != nil {
		t.Fatal("P2 FAIL reached P6")
	}
	if h.xray.starts != prevStarts || h.policy.applyCalls != prevApplies {
		t.Fatal("P2 FAIL changed runtime")
	}
	if got := h.markerSnapshot(); got.SnapshotID != prevSnap.SnapshotID {
		t.Fatalf("P2 FAIL changed confirmed marker: %s -> %s", prevSnap.SnapshotID, got.SnapshotID)
	}
}

func TestP3StageFailureRollsBackWithoutRuntimeOrCommit(t *testing.T) {
	h := newHarness(t)
	h.policy.stageErr = vmerrors.New(vmerrors.CodeMarkBusy, "fake.policy", "mark is busy")
	op, err := h.mgr.Begin(context.Background(), h.request("op-p3", "tok-p3"))
	if err == nil || op.State != StateRolledBack || op.P2 == nil || op.P2.Status != "SKIPPED" {
		t.Fatalf("P3 failure op=%+v err=%v", op, err)
	}
	if h.xray.starts != 0 || h.policy.applyCalls != 0 {
		t.Fatal("P3 failure started Xray or applied policy")
	}
	if h.markerExists() {
		t.Fatal("P3 failure published marker")
	}
	if string(mustRead(t, h.store, config.SettingsFileName)) != string(h.initialSettings) {
		t.Fatal("P3 failure changed settings")
	}
}

func mustRead(t *testing.T, s Store, name string) []byte {
	t.Helper()
	body, err := s.Read(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return body
}

func TestP4StartFailureRestoresPreviousXrayAndDoesNotCommit(t *testing.T) {
	h := newHarness(t)
	h.applyInitial("op-init")
	prevSnap := h.markerSnapshot()
	prevXray, _ := h.store.Read(xrayConfigFile)
	prevApplies := h.policy.applyCalls
	h.xray.startErr = errors.New("xray start failed")
	h.xray.startErrOnce = true
	h.xray.failNextStart = true
	h.editCandidate([]config.PortRange{{From: 6000, To: 6001}})
	op, err := h.mgr.Begin(context.Background(), h.request("op-p4", "tok-p4"))
	if err == nil || op.State != StateRolledBack {
		t.Fatalf("P4 failure op=%+v err=%v", op, err)
	}
	if !h.xray.running || h.xray.configHash != sha256HexBytes(prevXray) {
		t.Fatalf("previous xray not restored: running=%t hash=%s", h.xray.running, h.xray.configHash)
	}
	if h.policy.applyCalls != prevApplies {
		t.Fatal("P4 failure applied candidate policy")
	}
	if got := h.markerSnapshot(); got.SnapshotID != prevSnap.SnapshotID {
		t.Fatal("P4 failure changed confirmed snapshot")
	}
	if string(mustRead(t, h.store, xrayConfigFile)) != string(prevXray) {
		t.Fatal("P4 failure changed persisted xray config")
	}
}

func TestP4PartialStartupTimeoutRollsBackPreviousXray(t *testing.T) {
	h := newHarness(t)
	h.applyInitial("op-init")
	prevSnap := h.markerSnapshot()
	prevXray, _ := h.store.Read(xrayConfigFile)
	h.xray.nextNotReady = true
	h.editCandidate([]config.PortRange{{From: 5000, To: 5001}})
	h.mgr.wait = 30 * time.Millisecond
	h.mgr.poll = 5 * time.Millisecond
	op, err := h.mgr.Begin(context.Background(), h.request("op-p4b", "tok-p4b"))
	if err == nil || op.State != StateRolledBack {
		t.Fatalf("P4 timeout op=%+v err=%v", op, err)
	}
	if !h.xray.running || h.xray.configHash != sha256HexBytes(prevXray) {
		t.Fatal("previous xray was not restored after partial startup timeout")
	}
	if got := h.markerSnapshot(); got.SnapshotID != prevSnap.SnapshotID {
		t.Fatal("partial startup timeout changed confirmed snapshot")
	}
}

func TestP5ApplyFailureRestoresPreviousPolicy(t *testing.T) {
	h := newHarness(t)
	h.applyInitial("op-init")
	prevSnap := h.markerSnapshot()
	prevApplied := *h.policy.applied
	prevXray, _ := h.store.Read(xrayConfigFile)
	h.policy.applyErr = vmerrors.New(vmerrors.CodePolicyEmergency, "fake.policy", "partial policy apply")
	h.policy.applyPartial = true
	h.editCandidate([]config.PortRange{{From: 5000, To: 5001}})
	op, err := h.mgr.Begin(context.Background(), h.request("op-p5", "tok-p5"))
	if err == nil || op.State != StateRolledBack || op.Rollback == nil || !op.Rollback.Succeeded {
		t.Fatalf("P5 failure op=%+v err=%v", op, err)
	}
	if h.policy.applied == nil || h.policy.applied.Generation != prevApplied.Generation {
		t.Fatalf("previous policy generation not restored: %+v", h.policy.applied)
	}
	if !h.xray.running || h.xray.configHash != sha256HexBytes(prevXray) {
		t.Fatal("previous xray not restored after P5 failure")
	}
	if got := h.markerSnapshot(); got.SnapshotID != prevSnap.SnapshotID {
		t.Fatal("P5 failure changed confirmed snapshot")
	}
}

func TestP5FailureOnFirstActivationRemovesOnlyTransactionPolicy(t *testing.T) {
	h := newHarness(t)
	h.policy.applyErr = vmerrors.New(vmerrors.CodeNft, "fake.policy", "nft apply failed")
	h.policy.applyPartial = true
	op, err := h.mgr.Begin(context.Background(), h.request("op-p5a", "tok-p5a"))
	if err == nil || op.State != StateRolledBack {
		t.Fatalf("first activation P5 failure op=%+v err=%v", op, err)
	}
	if h.policy.applied != nil {
		t.Fatalf("transaction policy not removed: %+v", h.policy.applied)
	}
	if h.xray.running {
		t.Fatal("transaction-owned xray not stopped")
	}
	if h.markerExists() {
		t.Fatal("failed first activation fabricated a confirmed marker")
	}
	if string(mustRead(t, h.store, config.SettingsFileName)) != string(h.initialSettings) {
		t.Fatal("failed first activation did not restore previous settings")
	}
	if len(h.engine.activated) != 0 {
		t.Fatal("failed first activation activated engine record")
	}
}

func TestP6LocalReadinessFailuresPreventCommit(t *testing.T) {
	cases := []struct {
		name  string
		setup func(h *testHarness)
	}{
		{"tcp socket missing", func(h *testHarness) {
			h.policy.onApply = func() { h.xray.tcpVerified = false }
		}},
		{"udp socket missing", func(h *testHarness) {
			h.policy.onApply = func() { h.xray.udpVerified = false }
		}},
		{"tcp ip_transparent missing", func(h *testHarness) {
			h.policy.onApply = func() { h.xray.tcpTransparent = false }
		}},
		{"udp ip_transparent missing", func(h *testHarness) {
			h.policy.onApply = func() { h.xray.udpTransparent = false }
		}},
		{"wrong config identity", func(h *testHarness) {
			h.policy.onApply = func() { h.xray.wrongHash = "not-the-candidate-hash" }
		}},
		{"pid mismatch", func(h *testHarness) {
			h.policy.onApply = func() { h.xray.wrongPID = true }
		}},
		{"config generation unknown", func(h *testHarness) {
			h.xray.zeroConfigGen = true
		}},
		{"readiness state unknown", func(h *testHarness) {
			h.policy.onApply = func() { h.xray.state = xray.ReadinessUnknown }
		}},
		{"stale readiness observation", func(h *testHarness) {
			h.policy.onApply = func() {
				h.xray.useObserved = true
				h.xray.observedAt = h.now.Add(-time.Minute)
			}
		}},
		{"wrong policy generation", func(h *testHarness) {
			h.policy.verifyHook = func(call int, st *policy.Status) error {
				st.Generation = st.Generation + 7
				return nil
			}
		}},
		{"policy mode not capture", func(h *testHarness) {
			h.policy.verifyHook = func(call int, st *policy.Status) error {
				st.Mode = policy.ModeDirect
				return nil
			}
		}},
		{"policy missing owned generation", func(h *testHarness) {
			h.policy.verifyHook = func(call int, st *policy.Status) error {
				st.Present = false
				st.Owned = false
				return nil
			}
		}},
		{"policy emergency contradiction", func(h *testHarness) {
			h.policy.verifyHook = func(call int, st *policy.Status) error {
				st.Emergency = true
				return nil
			}
		}},
		{"policy projection mismatch", func(h *testHarness) {
			h.policy.verifyHook = func(call int, st *policy.Status) error {
				wrong := policy.PolicyProjection{AlwaysDirect: []string{"ff:ff:ff:ff:ff:ff"}, UDPAllowlist: []policy.PortRange{}}
				st.AppliedPolicy = &wrong
				return nil
			}
		}},
		{"policy verification error", func(h *testHarness) {
			h.policy.verifyErr = vmerrors.New(vmerrors.CodeValidation, "fake.policy", "projection mismatch")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			tc.setup(h)
			op, err := h.mgr.Begin(context.Background(), h.request("op-p6", "tok-p6-"+tc.name))
			if err == nil {
				t.Fatalf("P6 failure %q unexpectedly committed: %+v", tc.name, op)
			}
			if op.State != StateRolledBack {
				t.Fatalf("state = %s, want rolled_back; op=%+v", op.State, op)
			}
			if op.P6 == nil || op.P6.Status != "FAIL" || op.P6.Reason == "" {
				t.Fatalf("P6 result = %+v", op.P6)
			}
			if op.P2 == nil || op.P2.Status != "SKIPPED" {
				t.Fatalf("P2 result = %+v", op.P2)
			}
			if h.markerExists() {
				t.Fatal("P6 FAIL published a confirmed marker")
			}
			if h.xray.running || h.policy.applied != nil {
				t.Fatalf("P6 FAIL left runtime active: xray=%t policy=%+v", h.xray.running, h.policy.applied)
			}
			if string(mustRead(t, h.store, config.SettingsFileName)) != string(h.initialSettings) {
				t.Fatal("P6 FAIL changed settings")
			}
			if len(h.engine.activated) != 0 {
				t.Fatal("P6 FAIL activated engine")
			}
			if op.P6.OperationID != "op-p6" {
				t.Fatal("P6 failure result is not bound to the current operation")
			}
		})
	}
}

func TestP6StaleBeforeCommitPreventsCommit(t *testing.T) {
	h := newHarness(t)
	h.policy.verifyHook = func(call int, st *policy.Status) error {
		if call >= 2 {
			st.Mismatch = true
		}
		return nil
	}
	op, err := h.mgr.Begin(context.Background(), h.request("op-stale-p6", "tok-stale-p6"))
	if err == nil || op.State != StateRolledBack {
		t.Fatalf("stale pre-commit readiness op=%+v err=%v", op, err)
	}
	if h.policy.verifyCalls < 2 {
		t.Fatalf("P7 did not re-check readiness: calls=%d", h.policy.verifyCalls)
	}
	if h.markerExists() {
		t.Fatal("stale P6 result was accepted by Commit")
	}
	if op.P6 == nil || op.P6.Status != "FAIL" {
		t.Fatalf("final P6 = %+v", op.P6)
	}
}

func TestCommitWriteFailuresRecoverPreviousConfirmedState(t *testing.T) {
	cases := []struct {
		name    string
		file    string
		outcome storage.WriteOutcome
	}{
		{"snapshot write not published", config.SnapshotFileName("lg-dynamic"), storage.WriteNotPublished},
		{"xray config write not published", xrayConfigFile, storage.WriteNotPublished},
		{"settings write not published", config.SettingsFileName, storage.WriteNotPublished},
		{"marker write published but unconfirmed", config.ConfirmedMarkerFileName, storage.WritePublished},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.applyInitial("op-init")
			prevSnap := h.markerSnapshot()
			prevSettings := mustRead(t, h.store, config.SettingsFileName)
			prevXray := mustRead(t, h.store, xrayConfigFile)
			prevApplied := *h.policy.applied
			h.editCandidate([]config.PortRange{{From: 443, To: 443}})
			targetFile := tc.file
			if strings.Contains(targetFile, "lg-") {
				// Snapshot id is generated inside P7; match any last-good file.
				targetFile = config.LastGoodDir + "/*"
			}
			h.fs.failName = targetFile
			h.fs.failOutcome = tc.outcome
			h.fs.failErr = errInjected
			h.fs.failOnce = true
			op, err := h.mgr.Begin(context.Background(), h.request("op-commit-fail", "tok-commit-fail"))
			if err == nil || op.State != StateRolledBack {
				t.Fatalf("commit failure op=%+v err=%v", op, err)
			}
			if op.Commit != nil {
				// Commit info is allocated before publication; the terminal
				// state must not claim success.
				if op.State == StateCommitted {
					t.Fatal("failed commit claimed committed state")
				}
			}
			if got := h.markerSnapshot(); got.SnapshotID != prevSnap.SnapshotID {
				t.Fatalf("marker changed after failed commit: %s -> %s", prevSnap.SnapshotID, got.SnapshotID)
			}
			if string(mustRead(t, h.store, config.SettingsFileName)) != string(prevSettings) {
				t.Fatal("settings not restored after failed commit")
			}
			if string(mustRead(t, h.store, xrayConfigFile)) != string(prevXray) {
				t.Fatal("xray config not restored after failed commit")
			}
			if !h.xray.running || h.xray.configHash != sha256HexBytes(prevXray) {
				t.Fatal("previous xray runtime not restored after failed commit")
			}
			if h.policy.applied == nil || h.policy.applied.Generation != prevApplied.Generation {
				t.Fatalf("previous policy not restored after failed commit: %+v", h.policy.applied)
			}
		})
	}
}

func TestRollbackFailureReportsDegradedWithOriginalAndRollbackErrors(t *testing.T) {
	h := newHarness(t)
	h.applyInitial("op-init")
	prevSnap := h.markerSnapshot()
	h.policy.rollbackErr = errors.New("nft rollback failed")
	h.policy.verifyHook = func(call int, st *policy.Status) error {
		st.Mismatch = true
		return nil
	}
	h.editCandidate([]config.PortRange{{From: 443, To: 443}})
	op, err := h.mgr.Begin(context.Background(), h.request("op-rbfail", "tok-rbfail"))
	if !vmerrors.Is(err, vmerrors.CodePolicyEmergency) {
		t.Fatalf("rollback failure error = %v, want VM_ERR_POLICY_EMERGENCY", err)
	}
	if op.State != StateRollbackFailed || op.Rollback == nil || !op.Rollback.Degraded || op.Rollback.Succeeded {
		t.Fatalf("op = %+v rollback=%+v", op, op.Rollback)
	}
	if !strings.Contains(err.Error(), "local readiness failed") || !strings.Contains(err.Error(), "nft rollback failed") {
		t.Fatalf("combined error must preserve original and rollback failures: %v", err)
	}
	if len(h.degraded) == 0 {
		t.Fatal("rollback failure did not publish degraded diagnostic")
	}
	if got := h.markerSnapshot(); got.SnapshotID != prevSnap.SnapshotID {
		t.Fatal("failed rollback changed confirmed baseline")
	}
	// No silent DIRECT mode is created by the transaction rollback.
	if h.policy.applied != nil && h.policy.applied.Plan.Desired.Mode == policy.ModeDirect {
		t.Fatal("rollback converted policy to silent DIRECT")
	}
	// Further Apply is refused until explicit recovery.
	if _, err := h.mgr.Begin(context.Background(), h.request("op-next", "tok-next")); !vmerrors.Is(err, vmerrors.CodeInvalidState) {
		t.Fatalf("Apply after rollback failure error = %v, want VM_ERR_INVALID_STATE", err)
	}
}

func TestCandidateEditDuringTransactionRejectedAtCommit(t *testing.T) {
	h := newHarness(t)
	h.policy.onApply = func() {
		snap, err := h.candidates.Load()
		if err != nil {
			t.Fatal(err)
		}
		cfg := snap.Candidate
		cfg.DirectOnFail = true
		res := h.candidates.Save(cfg, snap.Revision)
		if res.Err != nil {
			t.Fatal(res.Err)
		}
	}
	op, err := h.mgr.Begin(context.Background(), h.request("op-edit", "tok-edit"))
	if !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("candidate edit during transaction error = %v, want VM_ERR_CONFLICT", err)
	}
	if op.State != StateRolledBack {
		t.Fatalf("op = %+v", op)
	}
	if h.markerExists() {
		t.Fatal("candidate edit during transaction was silently committed")
	}
	if h.xray.running || h.policy.applied != nil {
		t.Fatal("candidate edit during transaction left runtime active")
	}
	if string(mustRead(t, h.store, config.SettingsFileName)) != string(h.initialSettings) {
		t.Fatal("candidate edit during transaction changed confirmed settings")
	}
}

func TestInvalidPreviousConfirmedBaselineRejectedBeforeSideEffects(t *testing.T) {
	h := newHarness(t)
	// Write a revision-only v1 marker and no snapshot: it must never be
	// accepted as a valid complete confirmed baseline.
	legacy, err := config.MarshalConfirmedMarker(h.revision())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.WriteAtomicOutcome(config.ConfirmedMarkerFileName, legacy, storage.FileMode); err != nil {
		t.Fatal(err)
	}
	op, err := h.mgr.Begin(context.Background(), h.request("op-badbase", "tok-badbase"))
	if !vmerrors.Is(err, vmerrors.CodeInvalidState) {
		t.Fatalf("invalid baseline error = %v, want VM_ERR_INVALID_STATE", err)
	}
	if op.State != StateFailed || h.engine.prepareCalls != 0 || h.policy.stageCalls != 0 || h.xray.starts != 0 {
		t.Fatal("invalid confirmed baseline caused side effects")
	}
	if _, err := h.store.Read(journalFile); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("invalid baseline wrote journal: %v", err)
	}
}

type crashSentinel struct{ point string }

func (h *testHarness) beginCrash(req Request, point string) (caught bool) {
	h.t.Helper()
	h.mgr.crash = func(p string) {
		if p == point {
			panic(crashSentinel{point: p})
		}
	}
	defer func() {
		h.mgr.crash = nil
		if r := recover(); r != nil {
			if _, ok := r.(crashSentinel); ok {
				caught = true
				return
			}
			panic(r)
		}
	}()
	_, _ = h.mgr.Begin(context.Background(), req)
	return false
}

func (h *testHarness) restart(configureFrom *config.LastGoodSnapshot) *testHarness {
	h.t.Helper()
	fs := &faultStore{Store: h.store}
	eng := &fakeEngine{store: fs, obs: OutboundObservation{State: "ok", Healthy: true, Reason: "OBSERVATORY_FRESH_SELECTED_OUTBOUND"}}
	xr := newFakeXray(fs, func() time.Time { return h.now })
	pol := newFakePolicy(func() time.Time { return h.now })
	h2 := &testHarness{
		t: h.t, root: h.root, store: h.store, fs: fs, candidates: h.candidates,
		engine: eng, xray: xr, policy: pol, now: h.now,
		baseCfg: h.baseCfg, initialSettings: h.initialSettings, candidateFile: h.candidateFile,
	}
	h2.mgr = h2.buildManager(fs, eng, xr, pol)
	if configureFrom != nil {
		h2.configureRuntimeFromSnapshot(*configureFrom)
	}
	return h2
}

func readJournalFromStore(t *testing.T, s Store) journalRecord {
	t.Helper()
	body, err := s.Read(journalFile)
	if err != nil {
		t.Fatalf("read journal: %v", err)
	}
	var rec journalRecord
	if err := json.Unmarshal(body, &rec); err != nil {
		t.Fatal(err)
	}
	return rec
}

func TestCrashBeforeCommitRecoversPreviousStateWithoutMarker(t *testing.T) {
	boundaries := []string{
		"after_journal", "after_P3", "after_P4", "after_P5", "after_P6",
		"after_snapshot_write", "before_marker_write",
	}
	for _, point := range boundaries {
		t.Run(point, func(t *testing.T) {
			h := newHarness(t)
			if !h.beginCrash(h.request("op-crash", "tok-crash-"+point), point) {
				t.Fatalf("crash point %s was not reached", point)
			}
			if h.markerExists() {
				t.Fatalf("crash at %s left a confirmed marker before commit", point)
			}
			// Simulate a fresh daemon: no runtime state survives the crash.
			h2 := h.restart(nil)
			if err := h2.mgr.Start(context.Background()); err != nil {
				t.Fatalf("Start: %v", err)
			}
			if err := h2.mgr.ReconcileRuntime(context.Background()); err != nil {
				t.Fatalf("ReconcileRuntime: %v", err)
			}
			rec := readJournalFromStore(t, h.store)
			if rec.Operation.State != StateRolledBack || rec.Operation.Result != "recovered_previous" {
				t.Fatalf("journal state=%s result=%s, want recovered_previous", rec.Operation.State, rec.Operation.Result)
			}
			if !rec.Recovery.Attempted || !rec.Recovery.Succeeded || rec.Recovery.Attempt != 1 || rec.Recovery.Outcome != "recovered_previous" {
				t.Fatalf("recovery = %+v", rec.Recovery)
			}
			if rec.Operation.Recovery == nil || !rec.Operation.Recovery.Succeeded {
				t.Fatalf("operation recovery diagnostic missing: %+v", rec.Operation)
			}
			if h.markerExists() {
				t.Fatal("recovery previous fabricated a confirmed marker")
			}
			if string(mustRead(t, h.store, config.SettingsFileName)) != string(h.initialSettings) {
				t.Fatal("recovery previous did not restore initial settings")
			}
			if _, err := h.store.Read(xrayConfigFile); !vmerrors.Is(err, vmerrors.CodeNotFound) {
				t.Fatalf("recovery previous left unconfirmed xray config: %v", err)
			}
			if rec.Operation.State == StateCommitted {
				t.Fatal("crash before commit was accepted as committed")
			}
			if _, err := h.store.Read(previousSettings); !vmerrors.Is(err, vmerrors.CodeNotFound) {
				t.Fatalf("recovery did not clean backups: %v", err)
			}
		})
	}
}

func TestCrashAfterCommitRecoversCommittedNewSnapshot(t *testing.T) {
	h := newHarness(t)
	if !h.beginCrash(h.request("op-crash-commit", "tok-crash-commit"), "after_commit") {
		t.Fatal("after_commit crash point was not reached")
	}
	snap := h.markerSnapshot()
	settings := h.settings()
	if settings.Intent != config.IntentEnabled {
		t.Fatal("marker became authoritative before complete new settings were published")
	}
	h2 := h.restart(&snap)
	if err := h2.mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := h2.mgr.ReconcileRuntime(context.Background()); err != nil {
		t.Fatalf("ReconcileRuntime: %v", err)
	}
	rec := readJournalFromStore(t, h.store)
	if rec.Operation.State != StateCommitted || rec.Operation.Result != "recovered_committed" {
		t.Fatalf("journal state=%s result=%s, want recovered_committed", rec.Operation.State, rec.Operation.Result)
	}
	if !rec.Recovery.Succeeded || rec.Recovery.Outcome != "committed_new" || rec.Recovery.Attempt != 1 {
		t.Fatalf("recovery = %+v", rec.Recovery)
	}
	if got := h.markerSnapshot(); got.SnapshotID != snap.SnapshotID {
		t.Fatalf("committed snapshot changed during recovery: %s -> %s", snap.SnapshotID, got.SnapshotID)
	}
	if string(mustRead(t, h.store, xrayConfigFile)) != string(snap.XrayConfig) {
		t.Fatal("recovery committed_new did not preserve exact confirmed artifact")
	}
}

func TestCrashBeforeCommitWithPreviousConfirmedRestoresPreviousSnapshot(t *testing.T) {
	h := newHarness(t)
	h.applyInitial("op-init")
	prevSnap := h.markerSnapshot()
	prevSettings := mustRead(t, h.store, config.SettingsFileName)
	prevXray := mustRead(t, h.store, xrayConfigFile)
	h.editCandidate([]config.PortRange{{From: 443, To: 443}})
	if !h.beginCrash(h.request("op-crash-prev", "tok-crash-prev"), "after_P6") {
		t.Fatal("after_P6 crash point was not reached")
	}
	h2 := h.restart(&prevSnap)
	if err := h2.mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := h2.mgr.ReconcileRuntime(context.Background()); err != nil {
		t.Fatalf("ReconcileRuntime: %v", err)
	}
	rec := readJournalFromStore(t, h.store)
	if rec.Operation.State != StateRolledBack || rec.Recovery.Outcome != "recovered_previous" {
		t.Fatalf("journal = %+v", rec.Operation)
	}
	if got := h.markerSnapshot(); got.SnapshotID != prevSnap.SnapshotID {
		t.Fatalf("previous marker not restored: %s -> %s", prevSnap.SnapshotID, got.SnapshotID)
	}
	if string(mustRead(t, h.store, config.SettingsFileName)) != string(prevSettings) {
		t.Fatal("previous settings not restored")
	}
	if string(mustRead(t, h.store, xrayConfigFile)) != string(prevXray) {
		t.Fatal("previous artifact not restored")
	}
	if !h2.xray.running || h2.xray.configHash != sha256HexBytes(prevXray) {
		t.Fatal("normal startup runtime does not match previous confirmed snapshot")
	}
}

func TestRecoveryAtMostOncePerDaemonStartAndExplicitRetry(t *testing.T) {
	h := newHarness(t)
	if !h.beginCrash(h.request("op-once", "tok-once"), "after_P6") {
		t.Fatal("crash not reached")
	}
	h2 := h.restart(nil)
	h2.fs.failName = config.SettingsFileName
	h2.fs.failOutcome = storage.WriteNotPublished
	h2.fs.failErr = errInjected
	h2.fs.failOnce = true
	if err := h2.mgr.Start(context.Background()); err == nil {
		t.Fatal("automatic recovery failure must close the VPN startup gate")
	}
	rec := readJournalFromStore(t, h.store)
	if rec.Operation.State != StateRecoveryFailed || rec.Recovery.Succeeded || rec.Recovery.Attempt != 1 {
		t.Fatalf("after failed automatic recovery: %+v recovery=%+v", rec.Operation, rec.Recovery)
	}
	if len(h2.degraded) == 0 {
		t.Fatal("recovery failure did not publish degraded diagnostic")
	}
	// Second Start in the same daemon lifetime must not loop or retry, even
	// though the transient fault has already been consumed.
	callsBefore := h2.fs.writeCalls
	if err := h2.mgr.Start(context.Background()); err == nil {
		t.Fatal("repeated Start with unresolved recovery must stay gated")
	}
	if h2.fs.writeCalls != callsBefore {
		t.Fatal("failed automatic recovery retried during the same daemon start")
	}
	rec = readJournalFromStore(t, h.store)
	if rec.Operation.State != StateRecoveryFailed || rec.Recovery.Attempt != 1 {
		t.Fatalf("same-daemon retry changed journal: %+v", rec.Recovery)
	}
	// Explicit administrator recovery is allowed to retry and succeeds.
	report, err := h2.mgr.Recover(context.Background())
	if err != nil || !report.Recovered || report.Outcome != "recovered_previous" || report.Attempt != 2 {
		t.Fatalf("explicit Recover = %+v err=%v", report, err)
	}
	rec = readJournalFromStore(t, h.store)
	if rec.Operation.State != StateRolledBack || rec.Operation.Result != "recovered_previous" || rec.Recovery.Attempt != 2 {
		t.Fatalf("after explicit recovery: %+v", rec.Operation)
	}

	// A new daemon start gets one new automatic attempt. First fail it, then
	// verify a fresh daemon succeeds automatically.
	h3 := newHarness(t)
	if !h3.beginCrash(h3.request("op-newdaemon", "tok-newdaemon"), "after_P6") {
		t.Fatal("new crash not reached")
	}
	fresh1 := h3.restart(nil)
	fresh1.fs.failName = config.SettingsFileName
	fresh1.fs.failOutcome = storage.WriteNotPublished
	fresh1.fs.failErr = errInjected
	fresh1.fs.failOnce = true
	if err := fresh1.mgr.Start(context.Background()); err == nil {
		t.Fatal("failed automatic recovery must return an error")
	}
	if rec := readJournalFromStore(t, h3.store); rec.Operation.State != StateRecoveryFailed || rec.Recovery.Attempt != 1 {
		t.Fatalf("first daemon recovery = %+v", rec.Recovery)
	}
	fresh2 := h3.restart(nil)
	if err := fresh2.mgr.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := fresh2.mgr.ReconcileRuntime(context.Background()); err != nil {
		t.Fatal(err)
	}
	if rec := readJournalFromStore(t, h3.store); rec.Operation.State != StateRolledBack || rec.Recovery.Attempt != 2 || !rec.Recovery.Succeeded {
		t.Fatalf("new daemon automatic retry = %+v / %+v", rec.Operation.State, rec.Recovery)
	}
}

func TestRecoveryReconcileFailureDegradedAndExplicitRetry(t *testing.T) {
	h := newHarness(t)
	if !h.beginCrash(h.request("op-rec", "tok-rec"), "after_commit") {
		t.Fatal("crash not reached")
	}
	snap := h.markerSnapshot()
	// Do not configure runtime: normal startup did not reach matched Xray and
	// policy state, so reconciliation must fail instead of claiming success.
	h2 := h.restart(nil)
	if err := h2.mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := h2.mgr.ReconcileRuntime(context.Background()); err == nil {
		t.Fatal("runtime reconciliation unexpectedly succeeded without matching runtime")
	}
	rec := readJournalFromStore(t, h.store)
	if rec.Operation.State != StateRecoveryFailed || rec.Recovery.Succeeded {
		t.Fatalf("journal after reconcile failure = %+v recovery=%+v", rec.Operation, rec.Recovery)
	}
	if len(h2.degraded) == 0 {
		t.Fatal("reconcile failure did not publish degraded state")
	}
	// Fix the runtime to match the committed snapshot and retry explicitly.
	h2.configureRuntimeFromSnapshot(snap)
	report, err := h2.mgr.Recover(context.Background())
	if err != nil || !report.Recovered || report.Outcome != "committed_new" || report.Attempt != 2 {
		t.Fatalf("explicit recovery after reconcile failure = %+v err=%v", report, err)
	}
	if err := h2.mgr.ReconcileRuntime(context.Background()); err != nil {
		t.Fatalf("ReconcileRuntime after explicit recovery: %v", err)
	}
	rec = readJournalFromStore(t, h.store)
	if rec.Operation.State != StateCommitted || rec.Recovery.Attempt != 2 || !rec.Recovery.Succeeded {
		t.Fatalf("journal after explicit reconcile retry = %+v", rec.Operation)
	}
}

func TestRecoveryRejectsMarkerWithMissingOrCorruptSnapshot(t *testing.T) {
	h := newHarness(t)
	if !h.beginCrash(h.request("op-badsnap", "tok-badsnap"), "after_commit") {
		t.Fatal("crash not reached")
	}
	snap := h.markerSnapshot()
	if err := h.store.Remove(config.SnapshotFileName(snap.SnapshotID)); err != nil {
		t.Fatal(err)
	}
	h2 := h.restart(nil)
	if err := h2.mgr.Start(context.Background()); err == nil {
		t.Fatal("invalid snapshot recovery must close the VPN startup gate")
	}
	rec := readJournalFromStore(t, h.store)
	if rec.Operation.State != StateRecoveryFailed || rec.Recovery.Succeeded {
		t.Fatalf("corrupt/missing snapshot recovery = %+v", rec.Operation)
	}
	if len(h2.degraded) == 0 {
		t.Fatal("invalid snapshot did not publish degraded diagnostic")
	}
	// Explicit recovery must also refuse to guess.
	if report, err := h2.mgr.Recover(context.Background()); err == nil || report.Recovered {
		t.Fatalf("explicit recovery accepted invalid snapshot: %+v err=%v", report, err)
	}
}

func TestConcurrentSameClientTokenSerializedWithoutDuplicateEffects(t *testing.T) {
	h := newHarness(t)
	started := make(chan struct{}, 1)
	h.engine.prepareHook = func() {
		select {
		case started <- struct{}{}:
		default:
		}
		time.Sleep(30 * time.Millisecond)
	}
	req := h.request("op-concurrent", "tok-concurrent")
	type result struct {
		op  Operation
		err error
	}
	results := make(chan result, 2)
	go func() {
		op, err := h.mgr.Begin(context.Background(), req)
		results <- result{op, err}
	}()
	<-started
	go func() {
		op, err := h.mgr.Begin(context.Background(), req)
		results <- result{op, err}
	}()
	r1, r2 := <-results, <-results
	if r1.err != nil || r2.err != nil {
		t.Fatalf("concurrent Begin errors: %v / %v", r1.err, r2.err)
	}
	if r1.op.State != StateCommitted || r2.op.State != StateCommitted || r1.op.ID != r2.op.ID {
		t.Fatalf("concurrent operations = %+v / %+v", r1.op, r2.op)
	}
	if h.engine.prepareCalls != 1 || h.xray.starts != 1 || h.policy.applyCalls != 1 || h.policy.commitCalls != 1 {
		t.Fatalf("duplicate side effects: prepare=%d starts=%d applies=%d commits=%d",
			h.engine.prepareCalls, h.xray.starts, h.policy.applyCalls, h.policy.commitCalls)
	}
}

// TestCrashSubprocessHelper is the child process for the real process
// termination test below. It uses the same actual storage and Manager code and
// exits abruptly at a named durable boundary, so no deferred rollback runs.
func TestCrashSubprocessHelper(t *testing.T) {
	if os.Getenv("TXN_CRASH_HELPER") != "1" {
		return
	}
	root := os.Getenv("TXN_CRASH_ROOT")
	point := os.Getenv("TXN_CRASH_POINT")
	st, err := storage.New(root)
	if err != nil {
		os.Exit(90)
	}
	fs := &faultStore{Store: st}
	cs := config.NewCandidateStore(st, root)
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	eng := &fakeEngine{store: fs, obs: OutboundObservation{State: "ok", Healthy: true, Reason: "OBSERVATORY_FRESH_SELECTED_OUTBOUND"}}
	xr := newFakeXray(fs, func() time.Time { return now })
	pol := newFakePolicy(func() time.Time { return now })
	mgr, err := NewManager(Options{
		Store: fs, Root: root, Candidates: cs, Engine: eng, Xray: xr, Policy: pol,
		Now: func() time.Time { return now }, WaitTimeout: 80 * time.Millisecond, PollInterval: 5 * time.Millisecond,
		CrashPoint: func(p string) {
			if p == point {
				os.Exit(42)
			}
		},
	})
	if err != nil {
		os.Exit(91)
	}
	snap, err := cs.Load()
	if err != nil {
		os.Exit(92)
	}
	req := Request{OpID: "op-subprocess", Reason: "crash", ExpectedRevision: snap.Revision, RevisionSet: true, ClientToken: "tok-subprocess"}
	_, _ = mgr.Begin(context.Background(), req)
	os.Exit(0)
}

func TestCrashSubprocessRealProcessTerminationRecoversDeterministically(t *testing.T) {
	for _, tc := range []struct {
		point     string
		committed bool
	}{
		{"after_snapshot_write", false},
		{"before_marker_write", false},
		{"after_commit", true},
	} {
		t.Run(tc.point, func(t *testing.T) {
			h := newHarness(t)
			cmd := exec.Command(os.Args[0], "-test.run=^TestCrashSubprocessHelper$")
			cmd.Env = append(os.Environ(),
				"TXN_CRASH_HELPER=1",
				"TXN_CRASH_ROOT="+h.root,
				"TXN_CRASH_POINT="+tc.point,
			)
			err := cmd.Run()
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != 42 {
				t.Fatalf("child process did not terminate at %s: err=%v exit=%v", tc.point, err, exitErr)
			}
			if tc.committed {
				snap := h.markerSnapshot()
				h2 := h.restart(&snap)
				if err := h2.mgr.Start(context.Background()); err != nil {
					t.Fatal(err)
				}
				if err := h2.mgr.ReconcileRuntime(context.Background()); err != nil {
					t.Fatal(err)
				}
				rec := readJournalFromStore(t, h.store)
				if rec.Operation.State != StateCommitted || rec.Operation.Result != "recovered_committed" || !rec.Recovery.Succeeded {
					t.Fatalf("after real process crash at %s: %+v recovery=%+v", tc.point, rec.Operation, rec.Recovery)
				}
				if got := h.markerSnapshot(); got.SnapshotID != snap.SnapshotID {
					t.Fatal("committed snapshot not preserved after real process crash")
				}
			} else {
				if h.markerExists() {
					t.Fatal("pre-commit process crash left confirmed marker")
				}
				h2 := h.restart(nil)
				if err := h2.mgr.Start(context.Background()); err != nil {
					t.Fatal(err)
				}
				if err := h2.mgr.ReconcileRuntime(context.Background()); err != nil {
					t.Fatal(err)
				}
				rec := readJournalFromStore(t, h.store)
				if rec.Operation.State != StateRolledBack || rec.Operation.Result != "recovered_previous" || !rec.Recovery.Succeeded {
					t.Fatalf("after real process crash at %s: %+v recovery=%+v", tc.point, rec.Operation, rec.Recovery)
				}
				if h.markerExists() {
					t.Fatal("recovery fabricated marker after pre-commit process crash")
				}
				if string(mustRead(t, h.store, config.SettingsFileName)) != string(h.initialSettings) {
					t.Fatal("recovery did not restore initial settings after real process crash")
				}
			}
		})
	}
}

// ---- Task 224 regression tests -------------------------------------------

func (h *testHarness) writeSettingsIntent(intent config.Intent) {
	h.t.Helper()
	cfg := h.settings()
	cfg.Intent = intent
	body, err := config.Marshal(cfg)
	if err != nil {
		h.t.Fatal(err)
	}
	if out, err := h.store.WriteAtomicOutcome(config.SettingsFileName, body, storage.FileMode); err != nil || out != storage.WritePublished {
		h.t.Fatalf("write intent: outcome=%v err=%v", out, err)
	}
}

func (h *testHarness) configureDisabledRuntime() {
	h.t.Helper()
	h.writeSettingsIntent(config.IntentDisabled)
	h.xray.running = false
	h.xray.pid = 0
	h.policy.applied = nil
	h.policy.desired = &policy.PolicyProjection{AlwaysDirect: []string{}, UDPAllowlist: []policy.PortRange{}}
}

func (h *testHarness) writeCandidateWithIntent(intent config.Intent) {
	h.t.Helper()
	snap, err := h.candidates.Load()
	if err != nil {
		h.t.Fatal(err)
	}
	cfg := snap.Candidate
	cfg.Intent = intent
	body, err := config.MarshalCandidate(cfg)
	if err != nil {
		h.t.Fatal(err)
	}
	if out, err := h.store.WriteAtomicOutcome(config.CandidateFileName, body, storage.FileMode); err != nil || out != storage.WritePublished {
		h.t.Fatalf("write stale candidate: outcome=%v err=%v", out, err)
	}
}

func TestApplyPreservesRuntimeIntentAndStaleCandidateIsNeverAuthoritative(t *testing.T) {
	h := newHarness(t)
	if err := h.mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	op := h.applyInitial("op-intent-1")
	if op.State != StateCommitted {
		t.Fatalf("op = %+v", op)
	}
	if got := h.settings().Intent; got != config.IntentEnabled {
		t.Fatalf("successful Apply changed runtime intent to %q", got)
	}
	// A stale candidate Intent=disabled must not change runtime intent or
	// invalidate the editable revision.
	h.writeCandidateWithIntent(config.IntentDisabled)
	if got := h.revision(); got != op.Revision {
		t.Fatalf("stale candidate intent changed revision: %d -> %d", op.Revision, got)
	}
	h.editCandidate([]config.PortRange{{From: 443, To: 443}})
	op2, err := h.mgr.Begin(context.Background(), h.request("op-intent-2", "tok-intent-2"))
	if err != nil || op2.State != StateCommitted {
		t.Fatalf("Apply with stale candidate Intent failed: op=%+v err=%v", op2, err)
	}
	if got := h.settings().Intent; got != config.IntentEnabled {
		t.Fatalf("stale candidate Intent became authoritative: %q", got)
	}
}

func TestApplyRefusesDisabledRuntimeIntentBeforeAnySideEffect(t *testing.T) {
	h := newHarness(t)
	// Confirmed runtime intent disabled; also write a stale candidate intent
	// enabled to prove the candidate file cannot authorize Apply.
	h.writeCandidateWithIntent(config.IntentEnabled)
	h.writeSettingsIntent(config.IntentDisabled)
	candidateBefore := mustRead(t, h.store, config.CandidateFileName)
	settingsBefore := mustRead(t, h.store, config.SettingsFileName)
	op, err := h.mgr.Begin(context.Background(), h.request("op-disabled", "tok-disabled"))
	if !vmerrors.Is(err, vmerrors.CodeInvalidState) {
		t.Fatalf("disabled Apply error = %v, want VM_ERR_INVALID_STATE", err)
	}
	if op.State != StateFailed || op.Result != "failed" {
		t.Fatalf("op = %+v", op)
	}
	if _, jerr := h.store.Read(journalFile); !vmerrors.Is(jerr, vmerrors.CodeNotFound) {
		t.Fatalf("disabled Apply wrote journal: %v", jerr)
	}
	if h.engine.prepareCalls != 0 || h.policy.stageCalls != 0 || h.policy.applyCalls != 0 || h.xray.starts != 0 {
		t.Fatal("disabled Apply caused runtime or policy side effects")
	}
	if h.policy.txnActive || h.policy.applied != nil {
		t.Fatal("disabled Apply changed policy state")
	}
	if h.markerExists() {
		t.Fatal("disabled Apply published a marker")
	}
	if string(mustRead(t, h.store, config.SettingsFileName)) != string(settingsBefore) {
		t.Fatal("disabled Apply changed confirmed settings")
	}
	if string(mustRead(t, h.store, config.CandidateFileName)) != string(candidateBefore) {
		t.Fatal("disabled Apply changed the candidate")
	}
	// Explicit enable restores normal Apply with the authoritative intent.
	h.writeSettingsIntent(config.IntentEnabled)
	h.editCandidate(nil)
	if op, err := h.mgr.Begin(context.Background(), h.request("op-enabled", "tok-enabled")); err != nil || op.State != StateCommitted {
		t.Fatalf("Apply after explicit enable failed: op=%+v err=%v", op, err)
	}
	if got := h.settings().Intent; got != config.IntentEnabled {
		t.Fatalf("intent after commit = %q", got)
	}
}

func TestApplyCommitFailureRollbackPreservesRuntimeIntent(t *testing.T) {
	h := newHarness(t)
	h.applyInitial("op-intent-init")
	prevSnap := h.markerSnapshot()
	h.editCandidate([]config.PortRange{{From: 443, To: 443}})
	h.fs.failName = config.SettingsFileName
	h.fs.failOutcome = storage.WriteNotPublished
	h.fs.failErr = errInjected
	h.fs.failOnce = true
	op, err := h.mgr.Begin(context.Background(), h.request("op-intent-fail", "tok-intent-fail"))
	if err == nil || op.State != StateRolledBack {
		t.Fatalf("commit failure op=%+v err=%v", op, err)
	}
	if got := h.settings().Intent; got != config.IntentEnabled {
		t.Fatalf("rollback changed runtime intent to %q", got)
	}
	if got := h.markerSnapshot(); got.SnapshotID != prevSnap.SnapshotID {
		t.Fatal("commit failure changed confirmed snapshot")
	}
	if h.policy.txnActive {
		t.Fatal("policy guard remained active after rollback")
	}
}

func TestRecoveryUsesAuthoritativeRuntimeIntentAfterDisable(t *testing.T) {
	h := newHarness(t)
	h.applyInitial("op-intent-recover")
	prevSnap := h.markerSnapshot()
	if snapCfg, err := config.ParseBytes(prevSnap.Settings); err != nil || snapCfg.Intent != config.IntentEnabled {
		t.Fatalf("historical snapshot must keep its recorded enabled intent: cfg=%+v err=%v", snapCfg, err)
	}
	// Interrupted later Apply after preparation/P6 while runtime intent was
	// still enabled.
	if !h.beginCrash(h.request("op-intent-crash", "tok-intent-crash"), "after_P6") {
		t.Fatal("crash point not reached")
	}
	// The authoritative current runtime state is now explicitly disabled
	// before recovery runs.
	h.configureDisabledRuntime()
	h2 := h.restart(nil)
	if err := h2.mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start recovery with disabled runtime intent: %v", err)
	}
	if err := h2.mgr.ReconcileRuntime(context.Background()); err != nil {
		t.Fatalf("ReconcileRuntime with disabled runtime intent: %v", err)
	}
	rec := readJournalFromStore(t, h.store)
	if rec.Operation.State != StateRolledBack || rec.Operation.Result != "recovered_previous" {
		t.Fatalf("journal after disable recovery = %+v", rec.Operation)
	}
	if got := h.settings().Intent; got != config.IntentDisabled {
		t.Fatalf("recovery overwrote authoritative runtime intent: %q", got)
	}
	if got := h.markerSnapshot(); got.SnapshotID != prevSnap.SnapshotID {
		t.Fatal("recovery changed confirmed snapshot")
	}
	if h2.xray.running || h2.policy.applied != nil {
		t.Fatal("disabled recovery left runtime active")
	}
	// Historical snapshot remains unchanged and still records enabled intent.
	if snapCfg, err := config.ParseBytes(h.markerSnapshot().Settings); err != nil || snapCfg.Intent != config.IntentEnabled {
		t.Fatal("recovery rewrote historical snapshot runtime-only Intent")
	}
}

func TestRecoveryUsesAuthoritativeDevicePolicyAfterAlwaysDirectChange(t *testing.T) {
	h := newHarness(t)
	h.applyInitial("op-device-init")
	prevSnap := h.markerSnapshot()
	if len(prevSnap.Policy.AlwaysDirect) != 1 || prevSnap.Policy.AlwaysDirect[0] != "aa:bb:cc:dd:ee:ff" {
		t.Fatalf("initial snapshot policy = %+v", prevSnap.Policy)
	}
	// Crash during a later Apply, then authoritative device state is Always
	// DIRECT for a different MAC (applied policy reflects it).
	if !h.beginCrash(h.request("op-device-crash", "tok-device-crash"), "after_P6") {
		t.Fatal("crash point not reached")
	}
	newMAC := []string{"de:ad:be:ef:00:01"}
	h2 := h.restart(nil)
	h2.xray.setRunning(prevSnap.XrayConfig)
	gen := uint64(77)
	plan := policy.Plan{
		Generation: gen, PlanID: "device-plan", TProxyPort: xray.TProxyListenPort,
		Desired: policy.Desired{
			Mode: policy.ModeCapture, Generation: gen,
			AlwaysDirect: append([]string(nil), newMAC...),
			TProxyPort:   xray.TProxyListenPort,
		},
	}
	h2.policy.applied = &policy.Applied{Plan: plan, Generation: gen, AppliedAt: h.now}
	h2.policy.generation = gen
	h2.policy.desired = func() *policy.PolicyProjection {
		p := policy.ProjectionFor(newMAC, nil)
		return &p
	}()
	if err := h2.mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start after Always DIRECT change: %v", err)
	}
	if err := h2.mgr.ReconcileRuntime(context.Background()); err != nil {
		t.Fatalf("ReconcileRuntime must use authoritative device Resolve, not stale snapshot: %v", err)
	}
	rec := readJournalFromStore(t, h.store)
	if rec.Operation.State != StateRolledBack || rec.Recovery.Outcome != "recovered_previous" {
		t.Fatalf("journal = %+v recovery=%+v", rec.Operation, rec.Recovery)
	}
}

func TestRecoveryUsesAuthoritativeUDPAllowlistChange(t *testing.T) {
	h := newHarness(t)
	h.applyInitial("op-udp-init")
	prevSnap := h.markerSnapshot()
	if len(prevSnap.Policy.UDPAllowlist) != 0 {
		t.Fatalf("initial snapshot UDP = %+v", prevSnap.Policy.UDPAllowlist)
	}
	if !h.beginCrash(h.request("op-udp-crash", "tok-udp-crash"), "after_P6") {
		t.Fatal("crash point not reached")
	}
	udp := []policy.PortRange{{From: 6000, To: 6005}}
	h2 := h.restart(nil)
	h2.xray.setRunning(prevSnap.XrayConfig)
	gen := uint64(88)
	plan := policy.Plan{
		Generation: gen, PlanID: "udp-plan", TProxyPort: xray.TProxyListenPort,
		Desired: policy.Desired{
			Mode: policy.ModeCapture, Generation: gen,
			AlwaysDirect: []string{"aa:bb:cc:dd:ee:ff"},
			UDPPorts:     append([]policy.PortRange(nil), udp...),
			TProxyPort:   xray.TProxyListenPort,
		},
	}
	h2.policy.applied = &policy.Applied{Plan: plan, Generation: gen, AppliedAt: h.now}
	h2.policy.generation = gen
	h2.policy.desired = func() *policy.PolicyProjection {
		p := policy.ProjectionFor([]string{"aa:bb:cc:dd:ee:ff"}, udp)
		return &p
	}()
	if err := h2.mgr.Start(context.Background()); err != nil {
		t.Fatalf("Start after UDP allowlist change: %v", err)
	}
	if err := h2.mgr.ReconcileRuntime(context.Background()); err != nil {
		t.Fatalf("ReconcileRuntime must accept current confirmed UDP allowlist: %v", err)
	}
	rec := readJournalFromStore(t, h.store)
	if rec.Recovery.Outcome != "recovered_previous" || rec.Operation.State != StateRolledBack {
		t.Fatalf("journal = %+v recovery=%+v", rec.Operation, rec.Recovery)
	}
}

func TestRecoveryFailsClosedOnMismatchedOrUnknownAuthoritativePolicy(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*fakePolicy)
	}{
		{"applied projection mismatch", func(p *fakePolicy) {
			p.desired = &policy.PolicyProjection{AlwaysDirect: []string{"de:ad:be:ef:00:01"}, UDPAllowlist: []policy.PortRange{}}
		}},
		{"backend mismatch", func(p *fakePolicy) { p.mismatch = true }},
		{"unknown desired inputs", func(p *fakePolicy) { p.unknown = true }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			h.applyInitial("op-fail-init")
			prevSnap := h.markerSnapshot()
			if !h.beginCrash(h.request("op-fail-crash", "tok-fail-crash"), "after_P6") {
				t.Fatal("crash point not reached")
			}
			h2 := h.restart(nil)
			h2.xray.setRunning(prevSnap.XrayConfig)
			// Apply policy from snapshot first, then inject the mismatch.
			h2.configureRuntimeFromSnapshot(prevSnap)
			tc.setup(h2.policy)
			if err := h2.mgr.Start(context.Background()); err == nil {
				t.Fatal("unresolved recovery mismatch must close the VPN startup gate")
			}
			rec := readJournalFromStore(t, h.store)
			if rec.Operation.State != StateRecoveryFailed || rec.Recovery.Succeeded {
				t.Fatalf("journal = %+v recovery=%+v", rec.Operation, rec.Recovery)
			}
		})
	}
}

func TestPolicyMutationBoundaryHeldFromPreparationThroughStaging(t *testing.T) {
	h := newHarness(t)
	h.applyInitial("op-boundary-init")
	prevApplied := *h.policy.applied
	h.editCandidate([]config.PortRange{{From: 443, To: 443}})
	mutationRefused := false
	h.engine.prepareHook = func() {
		// Interval after P0 preparation and before P3 staging: a competing
		// device/UDP mutation boundary acquisition must be refused.
		if _, err := h.policy.BeginMutation(); err == nil {
			mutationRefused = false
		} else {
			mutationRefused = true
		}
		if h.policy.applied == nil || h.policy.applied.Generation != prevApplied.Generation {
			t.Error("competing mutation changed applied policy during preparation")
		}
	}
	op, err := h.mgr.Begin(context.Background(), h.request("op-boundary", "tok-boundary"))
	if err != nil || op.State != StateCommitted {
		t.Fatalf("apply: op=%+v err=%v", op, err)
	}
	if !mutationRefused {
		t.Fatal("device/UDP mutation was not refused between P0 and P3")
	}
	// Commit releases the guard.
	unlock, err := h.policy.BeginMutation()
	if err != nil {
		t.Fatalf("mutation boundary not released after commit: %v", err)
	}
	unlock()
}

func activeProfileOr(id string) string {
	if id != "" {
		return id
	}
	return "prf_default"
}
