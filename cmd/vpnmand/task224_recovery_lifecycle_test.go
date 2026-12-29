package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/api"
	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/core"
	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/txn"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// prodFakeEngine is a controlled engine boundary for the production
// Core + Transaction Manager + vpnComponent composition test.
type prodFakeEngine struct {
	store     *storage.Store
	activated int
}

func (e *prodFakeEngine) PrepareCandidate(_ context.Context, cfg config.Config) (txn.Artifact, error) {
	body := []byte(fmt.Sprintf("{\"outbounds\":[{\"tag\":\"srv_test\",\"protocol\":\"vless\"}],\"direct_on_failure\":%t,\"udp_ranges\":%d}\n",
		cfg.DirectOnFail, len(cfg.UDP.Allowlist)))
	sum := sha256.Sum256(body)
	h := hex.EncodeToString(sum[:])
	return txn.Artifact{
		ConfigJSON: body, ConfigSHA256: h, InputsSHA256: h,
		Strategy: string(cfg.Strategy), SelectionMode: string(cfg.SelectionMode),
		ProfileID: "prf_test", ServerIDs: []string{"srv_test"},
		AppliedAt: time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC),
	}, nil
}

func (e *prodFakeEngine) ObserveOutbound(context.Context) (txn.OutboundObservation, error) {
	return txn.OutboundObservation{State: "ok", Healthy: true, Reason: "OBSERVATORY_FRESH_SELECTED_OUTBOUND"}, nil
}

func (e *prodFakeEngine) CurrentArtifact(context.Context) ([]byte, error) {
	return e.store.Read(engine.ConfigFile)
}

func (e *prodFakeEngine) ActivateCommitted(context.Context, txn.Artifact) error {
	e.activated++
	return nil
}

type prodFakeXray struct {
	store         *storage.Store
	running       bool
	pid           int
	startTime     uint64
	configHash    string
	starts        int
	stops         int
	startAttempts int
	startErr      error
}

func (x *prodFakeXray) Status(context.Context) (xray.Status, error) {
	return xray.Status{Running: x.running, PID: x.pid}, nil
}

func (x *prodFakeXray) Start(_ context.Context, cfg []byte) (xray.Status, error) {
	x.startAttempts++
	if x.startErr != nil {
		return xray.Status{}, x.startErr
	}
	if x.running {
		return xray.Status{}, vmerrors.New(vmerrors.CodeConflict, "xray.lock", "engine already running (lock_held)")
	}
	x.starts++
	x.running = true
	x.pid = 100 + x.starts
	x.startTime = uint64(1000 + x.starts)
	sum := sha256.Sum256(cfg)
	x.configHash = hex.EncodeToString(sum[:])
	return xray.Status{Running: true, PID: x.pid}, nil
}

func (x *prodFakeXray) Stop(context.Context) error {
	x.stops++
	x.running = false
	x.pid = 0
	return nil
}

func (x *prodFakeXray) TProxyReadiness(_ context.Context, port int) (xray.ReadinessSnapshot, error) {
	if port != xray.TProxyListenPort {
		return xray.ReadinessSnapshot{}, vmerrors.New(vmerrors.CodeInvalidArgument, "prod.fake.xray", "unexpected port")
	}
	return xray.ReadinessSnapshot{
		State: xray.ReadinessReady, PID: x.pid, StartTime: x.startTime, ConfigGeneration: 1,
		ConfigHash: x.configHash, Address: xray.TProxyListenAddress, Port: xray.TProxyListenPort,
		TCP:        xray.SocketReadiness{Verified: true, Address: xray.TProxyListenAddress, Port: xray.TProxyListenPort, IPTransparent: true},
		UDP:        xray.SocketReadiness{Verified: true, Address: xray.TProxyListenAddress, Port: xray.TProxyListenPort, IPTransparent: true},
		ObservedAt: time.Now(),
	}, nil
}

// prodXrayComponent adapts the fake Xray boundary to the production vpn
// component's xrayComponent lifecycle interface.
type prodXrayComponent struct {
	x     *prodFakeXray
	store *storage.Store
}

func (c prodXrayComponent) Start(ctx context.Context) error {
	body, err := c.store.Read(engine.ConfigFile)
	if err != nil {
		return err
	}
	_, err = c.x.Start(ctx, body)
	return err
}

func (c prodXrayComponent) Stop(ctx context.Context) error {
	return c.x.Stop(ctx)
}

// prodFakePolicy is one controlled boundary for both the Transaction Manager
// policy interface and the production vpn component's policyCoordinator. It
// never touches kernel networking.
type prodFakePolicy struct {
	generation       uint64
	applied          *policy.Applied
	desiredAlwaysDir []string
	desiredUDP       []policy.PortRange
	txnActive        bool
	txnApplied       bool
	txnStaged        bool

	statusFault       bool
	failAfterCapture  bool
	fallbackStarts    int
	captureApplies    int
	removes           int
	transactionStages int
	transactionApply  int
	commits           int
	applyTxnErr       error
}

func newProdFakePolicy() *prodFakePolicy {
	return &prodFakePolicy{
		generation:       10,
		desiredAlwaysDir: []string{"02:00:00:00:00:01"},
	}
}

func (p *prodFakePolicy) seedFromSnapshot(snap config.LastGoodSnapshot) {
	udp := make([]policy.PortRange, 0, len(snap.Policy.UDPAllowlist))
	for _, r := range snap.Policy.UDPAllowlist {
		udp = append(udp, policy.PortRange{From: r.From, To: r.To})
	}
	p.desiredAlwaysDir = append([]string(nil), snap.Policy.AlwaysDirect...)
	p.desiredUDP = udp
	p.generation = snap.Policy.Generation
	p.applied = nil
}

func (p *prodFakePolicy) desiredProjection() policy.PolicyProjection {
	return policy.ProjectionFor(p.desiredAlwaysDir, p.desiredUDP)
}

func (p *prodFakePolicy) CurrentApplied(context.Context) (policy.Applied, bool) {
	if p.applied == nil {
		return policy.Applied{}, false
	}
	return *p.applied, true
}

func (p *prodFakePolicy) BeginTransaction(context.Context) (policy.Applied, bool, error) {
	if p.txnActive {
		return policy.Applied{}, false, vmerrors.New(vmerrors.CodeInvalidState, "prod.fake.policy", "transaction already active")
	}
	p.txnActive = true
	p.txnApplied = false
	p.txnStaged = false
	if p.applied != nil {
		return *p.applied, true, nil
	}
	return policy.Applied{}, false, nil
}

func (p *prodFakePolicy) AbortTransaction(context.Context) error {
	if p.txnActive && !p.txnApplied {
		p.txnActive = false
		p.txnStaged = false
	}
	return nil
}

func (p *prodFakePolicy) StageTransaction(_ context.Context, udp []policy.PortRange) (policy.Plan, error) {
	p.transactionStages++
	if p.txnStaged {
		return policy.Plan{}, vmerrors.New(vmerrors.CodeInvalidState, "prod.fake.policy", "transaction already staged")
	}
	p.desiredUDP = append([]policy.PortRange(nil), udp...)
	p.generation++
	plan := policy.Plan{
		Generation: p.generation, PlanID: fmt.Sprintf("plan-%d", p.generation),
		TProxyPort: xray.TProxyListenPort,
		Desired: policy.Desired{
			Mode: policy.ModeCapture, Generation: p.generation, Reason: "TRANSACTION_APPLY",
			AlwaysDirect: append([]string(nil), p.desiredAlwaysDir...),
			UDPPorts:     policy.CanonicalUDPAllowlist(udp), TProxyPort: xray.TProxyListenPort,
		},
	}
	p.txnActive = true
	p.txnStaged = true
	return plan, nil
}

func (p *prodFakePolicy) ApplyTransaction(_ context.Context, plan policy.Plan) (policy.Applied, error) {
	p.transactionApply++
	if p.applyTxnErr != nil {
		return policy.Applied{}, p.applyTxnErr
	}
	app := policy.Applied{Plan: plan, Generation: plan.Generation, AppliedAt: time.Now()}
	p.applied = &app
	p.txnApplied = true
	return app, nil
}

func (p *prodFakePolicy) transactionStatus() policy.Status {
	st := policy.Status{}
	desired := p.desiredProjection()
	st.DesiredPolicy = &desired
	if p.applied == nil {
		st.SyncState = policy.SyncInactive
		return st
	}
	app := *p.applied
	proj := policy.ProjectionFor(app.Plan.Desired.AlwaysDirect, app.Plan.Desired.UDPPorts)
	st.Present = true
	st.Owned = true
	st.Generation = app.Generation
	st.ExpectedGeneration = app.Generation
	st.Mode = app.Plan.Desired.Mode
	st.ListenerReady = true
	st.AppliedPolicy = &proj
	if proj.Equal(desired) && !p.statusFault {
		st.Synchronized = true
		st.SyncState = policy.SyncSynchronized
	} else {
		st.Mismatch = true
		st.DesiredAppliedMismatch = !proj.Equal(desired)
		st.RecoveryRequired = true
		st.SyncState = policy.SyncMismatch
		if p.statusFault {
			st.BackendMismatch = true
		}
	}
	return st
}

func (p *prodFakePolicy) VerifyTransaction(context.Context, uint64, []string, []policy.PortRange) (policy.Status, error) {
	return p.transactionStatus(), nil
}

func (p *prodFakePolicy) CommitTransaction(context.Context) error {
	if !p.txnActive || !p.txnApplied || p.applied == nil {
		return vmerrors.New(vmerrors.CodeInvalidState, "prod.fake.policy", "no applied transaction")
	}
	p.commits++
	p.txnActive = false
	p.txnApplied = false
	p.txnStaged = false
	return nil
}

func (p *prodFakePolicy) RollbackTransaction(_ context.Context, prev *policy.Applied) error {
	if !p.txnApplied {
		p.txnActive = false
		p.txnStaged = false
		return nil
	}
	p.txnActive = false
	p.txnApplied = false
	p.txnStaged = false
	if prev == nil {
		p.applied = nil
		return nil
	}
	cp := *prev
	p.applied = &cp
	return nil
}

func (p *prodFakePolicy) Status(context.Context) (policy.Status, error) {
	return p.transactionStatus(), nil
}

// policyCoordinator lifecycle used by the production vpnComponent. Start
// applies the protective fallback; Apply replaces it with Capture; Remove
// clears policy during normal shutdown.
func (p *prodFakePolicy) Start(context.Context) error {
	p.fallbackStarts++
	return nil
}

func (p *prodFakePolicy) Apply(context.Context) (policy.Applied, error) {
	p.captureApplies++
	p.generation++
	gen := p.generation
	plan := policy.Plan{
		Generation: gen, PlanID: fmt.Sprintf("capture-%d", gen),
		TProxyPort: xray.TProxyListenPort,
		Desired: policy.Desired{
			Mode: policy.ModeCapture, Generation: gen, Reason: "CAPTURE",
			AlwaysDirect: append([]string(nil), p.desiredAlwaysDir...),
			UDPPorts:     policy.CanonicalUDPAllowlist(p.desiredUDP), TProxyPort: xray.TProxyListenPort,
		},
	}
	app := policy.Applied{Plan: plan, Generation: gen, AppliedAt: time.Now()}
	p.applied = &app
	if p.failAfterCapture {
		p.statusFault = true
	}
	return app, nil
}

func (p *prodFakePolicy) Remove(context.Context) error {
	p.removes++
	p.applied = nil
	return nil
}

func readTxnJournal(t *testing.T, store *storage.Store) (txn.Operation, txn.RecoveryInfo) {
	t.Helper()
	body, err := store.Read("tx/journal.json")
	if err != nil {
		t.Fatalf("read journal: %v", err)
	}
	var rec struct {
		Operation txn.Operation    `json:"operation"`
		Recovery  txn.RecoveryInfo `json:"recovery"`
	}
	if err := json.Unmarshal(body, &rec); err != nil {
		t.Fatalf("parse journal: %v", err)
	}
	if rec.Operation.Recovery != nil {
		rec.Recovery = *rec.Operation.Recovery
	}
	return rec.Operation, rec.Recovery
}

func readConfirmedSnapshot(t *testing.T, store *storage.Store) config.LastGoodSnapshot {
	t.Helper()
	body, err := store.Read(config.ConfirmedMarkerFileName)
	if err != nil {
		t.Fatalf("read confirmed marker: %v", err)
	}
	snap, _, _, err := config.ReadConfirmedSnapshot(store, body)
	if err != nil {
		t.Fatalf("read confirmed snapshot: %v", err)
	}
	return snap
}

// TestTask224PostStartReconcileFailureRecoversInSameDaemon exercises the
// production composition (real Core, real Transaction Manager, production
// vpnComponent lifecycle, real Storage, real administrative API recover path)
// with controlled Xray/kernel policy boundaries. It reproduces the M-03
// lifecycle state: final ReconcileRuntime fails after the VPN component
// completed its production startup path. The test verifies readiness gating,
// journal diagnostics, management API availability, protective policy
// retention, accurate ownership without duplicate starts, same-daemon explicit
// recovery after fault removal, S-5 attempt accounting, repeated Recover
// idempotence and clean shutdown.
func TestTask224PostStartReconcileFailureRecoversInSameDaemon(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.EnsureRoot(storage.DirMode); err != nil {
		t.Fatal(err)
	}
	base := config.Default()
	base.Intent = config.IntentEnabled
	base.DirectOnFail = true
	settingsBytes, err := config.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := store.WriteAtomicOutcome(config.SettingsFileName, settingsBytes, storage.FileMode); err != nil || out != storage.WritePublished {
		t.Fatalf("seed settings: outcome=%d err=%v", out, err)
	}
	candidates := config.NewCandidateStore(store, root)
	loaded, err := candidates.Load()
	if err != nil {
		t.Fatal(err)
	}
	candidate := base
	candidate.DirectOnFail = false
	if res := candidates.Save(candidate, loaded.Revision); res.Err != nil {
		t.Fatalf("seed candidate: %v", res.Err)
	}

	engine1 := &prodFakeEngine{store: store}
	xray1 := &prodFakeXray{store: store}
	pol1 := newProdFakePolicy()
	mgr1, err := txn.NewManager(txn.Options{
		Store: store, Root: root, Candidates: candidates,
		Engine: engine1, Xray: xray1, Policy: pol1,
		WaitTimeout: 80 * time.Millisecond, PollInterval: 5 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	rev, err := candidates.Load()
	if err != nil {
		t.Fatal(err)
	}
	op, err := mgr1.Begin(ctx, txn.Request{OpID: "op-initial", Reason: "test", ExpectedRevision: rev.Revision, RevisionSet: true, ClientToken: "tok-initial"})
	if err != nil || op.State != txn.StateCommitted {
		t.Fatalf("initial committed transaction: op=%+v err=%v", op, err)
	}
	prevSnap := readConfirmedSnapshot(t, store)

	// Edit the candidate and crash the next transaction after P6, before
	// commit, to create the durable recovery case.
	loaded, err = candidates.Load()
	if err != nil {
		t.Fatal(err)
	}
	candidate = loaded.Candidate
	candidate.UDP.Allowlist = []config.PortRange{{From: 6000, To: 6005}}
	if res := candidates.Save(candidate, loaded.Revision); res.Err != nil {
		t.Fatalf("edit candidate: %v", res.Err)
	}
	mgrCrash, err := txn.NewManager(txn.Options{
		Store: store, Root: root, Candidates: candidates,
		Engine: engine1, Xray: xray1, Policy: pol1,
		WaitTimeout: 80 * time.Millisecond, PollInterval: 5 * time.Millisecond,
		CrashPoint: func(point string) {
			if point == "after_P6" {
				panic("injected crash at after_P6")
			}
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	loaded, err = candidates.Load()
	if err != nil {
		t.Fatal(err)
	}
	func() {
		defer func() { _ = recover() }()
		_, _ = mgrCrash.Begin(ctx, txn.Request{OpID: "op-crash", Reason: "test", ExpectedRevision: loaded.Revision, RevisionSet: true, ClientToken: "tok-crash"})
	}()

	// Fresh production composition: real Core and Transaction Manager, the
	// production vpnComponent lifecycle, and controlled external boundaries.
	engine2 := &prodFakeEngine{store: store}
	xray2 := &prodFakeXray{store: store}
	pol2 := newProdFakePolicy()
	pol2.seedFromSnapshot(prevSnap)
	pol2.failAfterCapture = true
	st := state.NewStore()
	cfg, err := config.ParseBytes(mustReadProdFile(t, store, config.SettingsFileName))
	if err != nil || cfg.Intent != config.IntentEnabled {
		t.Fatalf("restored authoritative settings: cfg=%+v err=%v", cfg.Intent, err)
	}
	c := core.New(cfg, logging.New(io.Discard, logging.LevelError), st, core.WithStopTimeout(time.Second))
	mgr2, err := txn.NewManager(txn.Options{
		Store: store, Root: root, Candidates: candidates,
		Engine: engine2, Xray: xray2, Policy: pol2,
		WaitTimeout: 80 * time.Millisecond, PollInterval: 5 * time.Millisecond,
		OnRecoveryFailed: func(reason string) { _ = c.RecoveryFail(reason) },
	})
	if err != nil {
		t.Fatal(err)
	}
	vpn := &vpnComponent{
		xrayComp:    prodXrayComponent{x: xray2, store: store},
		policyCoord: pol2,
		xrayIntent: func() (bool, error) {
			body, err := store.Read(config.SettingsFileName)
			if err != nil {
				return false, err
			}
			loaded, err := config.ParseBytes(body)
			if err != nil {
				return false, err
			}
			return loaded.Intent == config.IntentEnabled, nil
		},
	}
	if err := c.Register(mgr2); err != nil {
		t.Fatalf("register txn: %v", err)
	}
	if err := c.Register(vpn); err != nil {
		t.Fatalf("register vpn: %v", err)
	}
	svc := api.New(c)
	svc.SetTransactions(mgr2)
	svc.SetBaseContext(ctx)

	if err := c.Start(ctx); err == nil {
		t.Fatal("Core.Start succeeded although post-start reconciliation failed")
	}
	// The production vpn lifecycle completed exactly one startup path.
	if xray2.starts != 1 || !xray2.running || xray2.configHash != prevSnap.XrayConfigSHA256 {
		t.Fatalf("xray startup: starts=%d running=%t hash=%s want=%s", xray2.starts, xray2.running, xray2.configHash, prevSnap.XrayConfigSHA256)
	}
	if pol2.fallbackStarts != 1 || pol2.captureApplies != 1 || pol2.removes != 0 {
		t.Fatalf("policy startup: fallback=%d capture=%d removes=%d", pol2.fallbackStarts, pol2.captureApplies, pol2.removes)
	}
	applied, present := pol2.CurrentApplied(ctx)
	if !present || applied.Plan.Desired.Mode != policy.ModeCapture {
		t.Fatalf("protective capture policy was removed after reconciliation failure: present=%t applied=%+v", present, applied)
	}
	if c.Ready() {
		t.Fatal("Core published readiness while final reconciliation was unresolved")
	}
	if got := c.Status(); got.State != state.StateDegraded || !strings.Contains(got.Reason, "finalization") {
		t.Fatalf("Core status after post-start failure = %+v", got)
	}
	opRec, recovery := readTxnJournal(t, store)
	if opRec.State != txn.StateRecoveryFailed || recovery.Attempt != 1 || recovery.Succeeded || recovery.Reason == "" || opRec.Error == "" {
		t.Fatalf("journal after post-start failure: op=%+v recovery=%+v", opRec, recovery)
	}
	// Management API stays available for diagnostics while degraded.
	statusRes, err := svc.Invoke(ctx, "vpnmanager", "status", nil)
	if err != nil {
		t.Fatalf("diagnostic status API unavailable: %v", err)
	}
	if statusRes["ready"] != false || statusRes["state"] != string(state.StateDegraded) {
		t.Fatalf("diagnostic status API = %+v", statusRes)
	}

	// Explicit recovery with the fault still present must fail, keep the gate
	// closed, preserve policy/ownership and not start any component again.
	if _, err := svc.Invoke(ctx, "vpnmanager.config", "recover", map[string]any{}); err == nil {
		t.Fatal("explicit recovery succeeded while reconciliation fault remained")
	}
	if c.Ready() || c.Status().State != state.StateDegraded {
		t.Fatalf("state after failed explicit recovery: ready=%t status=%+v", c.Ready(), c.Status())
	}
	if xray2.starts != 1 || pol2.fallbackStarts != 1 || pol2.captureApplies != 1 || pol2.removes != 0 {
		t.Fatalf("failed explicit recovery duplicated or removed lifecycle work: xrayStarts=%d fallback=%d capture=%d removes=%d",
			xray2.starts, pol2.fallbackStarts, pol2.captureApplies, pol2.removes)
	}
	opRec, recovery = readTxnJournal(t, store)
	if opRec.State != txn.StateRecoveryFailed || recovery.Attempt != 2 || recovery.Succeeded {
		t.Fatalf("journal after failed explicit recovery: op=%+v recovery=%+v", opRec, recovery)
	}

	// Remove the injected cause: explicit administrator recovery completes in
	// the same daemon process without restarting or duplicating components.
	pol2.statusFault = false
	res, err := svc.Invoke(ctx, "vpnmanager.config", "recover", map[string]any{})
	if err != nil {
		t.Fatalf("explicit recovery after fault removal: %v", err)
	}
	if res["recovered"] != true || res["state"] != string(txn.StateRolledBack) || res["outcome"] != "recovered_previous" || res["attempt"] != int64(3) {
		t.Fatalf("explicit recovery response = %+v", res)
	}
	if !c.Ready() || c.Status().State == state.StateDegraded {
		t.Fatalf("state after successful recovery: ready=%t status=%+v", c.Ready(), c.Status())
	}
	if xray2.starts != 1 || pol2.fallbackStarts != 1 || pol2.captureApplies != 1 || pol2.removes != 0 {
		t.Fatalf("same-daemon recovery restarted or removed components: xrayStarts=%d fallback=%d capture=%d removes=%d",
			xray2.starts, pol2.fallbackStarts, pol2.captureApplies, pol2.removes)
	}
	applied, present = pol2.CurrentApplied(ctx)
	if !present || applied.Plan.Desired.Mode != policy.ModeCapture || applied.Generation == 0 {
		t.Fatalf("capture policy not retained through successful recovery: present=%t applied=%+v", present, applied)
	}
	opRec, recovery = readTxnJournal(t, store)
	if opRec.State != txn.StateRolledBack || opRec.Result != "recovered_previous" || !recovery.Succeeded || recovery.Attempt != 3 {
		t.Fatalf("journal after successful recovery: op=%+v recovery=%+v", opRec, recovery)
	}
	health, err := svc.Health(ctx)
	if err != nil || !health.OK || !health.Ready {
		t.Fatalf("health after recovery = %+v err=%v", health, err)
	}

	// Repeated explicit Recover is idempotent, does not bypass S-5 and does
	// not start or apply anything again.
	res2, err := svc.Invoke(ctx, "vpnmanager.config", "recover", map[string]any{})
	if err != nil {
		t.Fatalf("repeated explicit recovery: %v", err)
	}
	if res2["recovered"] != true {
		t.Fatalf("repeated explicit recovery response = %+v", res2)
	}
	if xray2.starts != 1 || pol2.fallbackStarts != 1 || pol2.captureApplies != 1 || pol2.removes != 0 {
		t.Fatalf("repeated Recover caused duplicate lifecycle work: xrayStarts=%d fallback=%d capture=%d removes=%d",
			xray2.starts, pol2.fallbackStarts, pol2.captureApplies, pol2.removes)
	}
	_, recovery = readTxnJournal(t, store)
	if recovery.Attempt != 3 {
		t.Fatalf("repeated Recover changed attempt count: %d", recovery.Attempt)
	}

	// Normal shutdown cleanly releases policy and Xray ownership.
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("shutdown after recovery: %v", err)
	}
	if c.Ready() || xray2.running || xray2.stops != 1 || pol2.removes != 1 {
		t.Fatalf("shutdown ownership: ready=%t running=%t xrayStops=%d policyRemoves=%d", c.Ready(), xray2.running, xray2.stops, pol2.removes)
	}
}

func mustReadProdFile(t *testing.T, store *storage.Store, name string) []byte {
	t.Helper()
	body, err := store.Read(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return body
}
