package txn

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

const xrayConfigFile = "xray/config.json"

type txRuntime struct {
	rec    journalRecord
	target config.Config
	// targetRevision is the authoritative editable revision committed by P7.
	targetRevision int64
	artifact       Artifact

	previousSettings []byte
	hasPrevSettings  bool
	previousXray     []byte
	hasPrevXray      bool
	previousMarker   []byte
	hasPrevMarker    bool
	prevRunning      bool
	prevPolicy       *policy.Applied

	policyLease      bool
	policyPlan       policy.Plan
	policyPlanReady  bool
	planAlwaysDirect []string
	planUDP          []policy.PortRange
	policyTouched    bool
	xrayTouched      bool

	persistenceTouched bool
	snapshotWritten    bool
	settingsWritten    bool
	xrayWritten        bool
	markerWritten      bool
}

func sha256HexBytes(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func newSnapshotID() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err == nil {
		return "lg-" + hex.EncodeToString(buf[:])
	}
	return fmt.Sprintf("lg-%d-%d", time.Now().UnixNano(), time.Now().Unix())
}

func policyProjection(macs []string, udp []policy.PortRange) policy.PolicyProjection {
	return policy.ProjectionFor(macs, udp)
}

func policyRangesFromConfig(in []config.PortRange) []policy.PortRange {
	out := make([]policy.PortRange, 0, len(in))
	for _, r := range in {
		out = append(out, policy.PortRange{From: r.From, To: r.To})
	}
	return out
}

func configRangesFromPolicy(in []policy.PortRange) []config.PortRange {
	out := make([]config.PortRange, 0, len(in))
	for _, r := range in {
		out = append(out, config.PortRange{From: r.From, To: r.To})
	}
	return out
}

func (m *Manager) enterPhase(tx *txRuntime, phase Phase, state OpState, req Request) error {
	tx.rec.Operation.Phase = phase
	tx.rec.Operation.State = state
	if err := m.writeJournal(&tx.rec); err != nil {
		return err
	}
	if req.OnPhase != nil {
		req.OnPhase(phase)
	}
	m.info("transaction phase entered", "op_id", tx.rec.Operation.ID, "phase", string(phase), "state", string(state))
	return nil
}

func (m *Manager) completeTokenLocked(op Operation, token string, code vmerrors.Code, errText string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if token == "" {
		return
	}
	m.lastToken = token
	m.tokenOp = cloneOperation(op)
	m.tokenTerm = true
	m.tokenCode = code
	m.tokenErr = errText
}

// Begin executes one complete serialized P0–P8 Apply transaction.
func (m *Manager) Begin(ctx context.Context, req Request) (Operation, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()

	if strings.TrimSpace(req.OpID) == "" {
		return Operation{}, vmerrors.New(vmerrors.CodeInvalidArgument, "txn.begin", "operation id is required")
	}
	if !req.RevisionSet {
		return Operation{}, vmerrors.New(vmerrors.CodeInvalidArgument, "txn.begin", "expected revision is required")
	}
	if req.ExpectedRevision < 0 {
		return Operation{}, vmerrors.New(vmerrors.CodeInvalidArgument, "txn.begin", "expected revision must be non-negative")
	}

	// Idempotent repeat of a completed request with the same non-empty client
	// token returns the recorded outcome and performs no side effects.
	if req.ClientToken != "" {
		m.mu.Lock()
		match := m.tokenTerm && m.lastToken == req.ClientToken
		op := cloneOperation(m.tokenOp)
		code := m.tokenCode
		errText := m.tokenErr
		m.mu.Unlock()
		if match {
			if op.State == StateCommitted {
				return op, nil
			}
			if code == "" {
				code = vmerrors.CodeInternal
			}
			if errText == "" {
				errText = "operation already finished unsuccessfully"
			}
			return op, vmerrors.New(code, "txn.idempotent", errText)
		}
	}

	rec, exists, err := m.readJournal()
	if err != nil {
		return Operation{}, err
	}
	if exists && operationIncomplete(rec.Operation.State) {
		return Operation{}, vmerrors.New(vmerrors.CodeInvalidState, "txn.begin",
			"an incomplete transaction requires recovery before another Apply")
	}
	if exists && (rec.Operation.State == StateRecoveryFailed || rec.Operation.State == StateRollbackFailed) {
		return Operation{}, vmerrors.New(vmerrors.CodeInvalidState, "txn.begin",
			"a failed recovery/rollback requires explicit recovery before another Apply")
	}

	op := Operation{
		ID:        req.OpID,
		State:     StatePreparing,
		Phase:     PhasePrepare,
		Reason:    req.Reason,
		StartedAt: m.now(),
		Revision:  req.ExpectedRevision,
	}
	tx := &txRuntime{rec: journalRecord{
		SchemaVersion:    journalSchema,
		Operation:        op,
		ExpectedRevision: req.ExpectedRevision,
		ClientToken:      req.ClientToken,
	}}
	m.publish(op)

	// P0 PREPARE: verify preconditions before any network or runtime change.
	if err := m.ensureLayout(); err != nil {
		return m.failBeforeJournal(tx, vmerrors.Wrap(vmerrors.CodeStorage, "txn.prepare", err))
	}
	snap, err := m.candidates.Load()
	if err != nil {
		return m.failBeforeJournal(tx, vmerrors.Wrap(vmerrors.CodeInternal, "txn.prepare", err))
	}
	if snap.Revision != req.ExpectedRevision {
		return m.failBeforeJournal(tx, vmerrors.New(vmerrors.CodeConflict, "txn.prepare",
			"expected_revision does not match the current candidate revision"))
	}
	markerBody, markerExists, err := m.readBackup(config.ConfirmedMarkerFileName)
	if err != nil {
		return m.failBeforeJournal(tx, vmerrors.Wrap(vmerrors.CodeStorage, "txn.prepare", err))
	}
	if markerExists {
		prevSnap, _, _, verifyErr := config.ReadConfirmedSnapshot(m.store, markerBody)
		if verifyErr != nil {
			return m.failBeforeJournal(tx, vmerrors.New(vmerrors.CodeInvalidState, "txn.prepare",
				"previous confirmed baseline is invalid: "+sanitizeMessage(verifyErr)))
		}
		tx.rec.PreviousSnapshotID = prevSnap.SnapshotID
	}
	// Runtime Intent is owned by the authoritative confirmed settings document.
	// A candidate file never changes it, and Apply never forces it to enabled.
	target := snap.Candidate
	target.Intent = snap.Confirmed.Intent
	if err := target.Validate(); err != nil {
		return m.failBeforeJournal(tx, vmerrors.Wrap(vmerrors.CodeValidation, "txn.prepare", err))
	}
	targetRev, err := config.EditableRevision(target)
	if err != nil || targetRev != req.ExpectedRevision {
		return m.failBeforeJournal(tx, vmerrors.New(vmerrors.CodeConflict, "txn.prepare",
			"candidate editable revision changed or cannot be derived"))
	}
	if snap.Confirmed.Intent != config.IntentEnabled {
		// The approved P0-P8 workflow activates Xray and interception to verify
		// P6 READY_LOCAL. It must never enable a disabled VPN merely to complete
		// Apply, so a deterministic refusal happens before any side effect.
		return m.failBeforeJournal(tx, vmerrors.New(vmerrors.CodeInvalidState, "txn.prepare",
			"runtime intent is disabled; Apply requires enabled runtime intent and does not start Xray or policy for a disabled VPN"))
	}
	tx.target = target
	tx.targetRevision = targetRev

	// Capture exact previous files before any new durable publication. These
	// backups contain no more secret material than the persistent files and
	// have mode 0600. They let crash recovery restore an unconfirmed first
	// activation without fabricating a previous confirmed state.
	tx.previousSettings, tx.hasPrevSettings, err = m.backupFile(config.SettingsFileName, previousSettings)
	if err != nil {
		return m.failBeforeJournal(tx, err)
	}
	tx.previousXray, tx.hasPrevXray, err = m.backupFile(xrayConfigFile, previousXray)
	if err != nil {
		return m.failBeforeJournal(tx, err)
	}
	tx.previousMarker, tx.hasPrevMarker, err = m.backupFile(config.ConfirmedMarkerFileName, previousMarker)
	if err != nil {
		return m.failBeforeJournal(tx, err)
	}
	tx.rec.PreviousMarkerPresent = tx.hasPrevMarker
	tx.rec.PreviousSettingsPresent = tx.hasPrevSettings
	tx.rec.PreviousXrayPresent = tx.hasPrevXray

	xst, err := m.xray.Status(ctx)
	if err != nil {
		return m.failBeforeJournal(tx, vmerrors.Wrap(vmerrors.CodeInvalidState, "txn.prepare", err))
	}
	tx.prevRunning = xst.Running
	if tx.prevRunning {
		prevArtifact, artErr := m.engine.CurrentArtifact(ctx)
		if artErr != nil || len(prevArtifact) == 0 {
			return m.failBeforeJournal(tx, vmerrors.New(vmerrors.CodeInvalidState, "txn.prepare",
				"previous managed xray is running but its persisted artifact is unavailable"))
		}
		// The engine's persisted artifact is authoritative for rollback only
		// when a previous confirmed baseline exists. On an invalid/missing
		// baseline the engine can still be restored from the persisted bytes.
		tx.previousXray = prevArtifact
		tx.hasPrevXray = true
		if !tx.hasPrevSettings {
			return m.failBeforeJournal(tx, vmerrors.New(vmerrors.CodeInvalidState, "txn.prepare",
				"previous settings backup is unavailable"))
		}
	}
	// Acquire the Policy Manager transaction boundary atomically with the
	// previous applied generation capture so no device/UDP mutation can
	// interleave between capture and P3 staging.
	prevPolicy, hasPrevPolicy, leaseErr := m.policy.BeginTransaction(ctx)
	if leaseErr != nil {
		return m.failBeforeJournal(tx, vmerrors.Wrap(codeOr(leaseErr, vmerrors.CodeInvalidState), "txn.prepare", leaseErr))
	}
	tx.policyLease = true
	defer func() {
		if tx.policyLease {
			if err := m.policy.AbortTransaction(context.Background()); err != nil {
				m.warn("policy transaction lease release failed", "op_id", tx.rec.Operation.ID, "error", sanitizeMessage(err))
			}
			tx.policyLease = false
		}
	}()
	if hasPrevPolicy {
		copyPrev := prevPolicy
		tx.prevPolicy = &copyPrev
	}
	if err := m.writeJournal(&tx.rec); err != nil {
		return m.failBeforeJournal(tx, err)
	}
	if req.OnPhase != nil {
		req.OnPhase(PhasePrepare)
	}
	m.crashAt("after_journal")

	// P1 VALIDATE: compile through Xray Manager and run native validation.
	if err := m.enterPhase(tx, PhaseValidate, StateValidating, req); err != nil {
		return m.rollback(ctx, tx, err, req)
	}
	pctx, pcancel := m.deadlinedContext(ctx)
	artifact, err := m.engine.PrepareCandidate(pctx, tx.target)
	pcancel()
	if err != nil {
		return m.rollback(ctx, tx, vmerrors.Wrap(codeOr(err, vmerrors.CodeValidation), "txn.validate", err), req)
	}
	if len(artifact.ConfigJSON) == 0 || artifact.ConfigSHA256 == "" {
		return m.rollback(ctx, tx, vmerrors.New(vmerrors.CodeValidation, "txn.validate", "candidate artifact identity is missing"), req)
	}
	if sha256HexBytes(artifact.ConfigJSON) != artifact.ConfigSHA256 {
		return m.rollback(ctx, tx, vmerrors.New(vmerrors.CodeValidation, "txn.validate", "candidate artifact hash mismatch"), req)
	}
	if !jsonValidObject(artifact.ConfigJSON) {
		return m.rollback(ctx, tx, vmerrors.New(vmerrors.CodeValidation, "txn.validate", "candidate artifact is not valid JSON"), req)
	}
	tx.artifact = artifact
	tx.rec.TargetConfigSHA256 = artifact.ConfigSHA256
	tx.rec.TargetXraySHA256 = artifact.ConfigSHA256
	m.crashAt("after_P1")

	// P2 PREFLIGHT OUTBOUND: S-1 semantics.
	if err := m.enterPhase(tx, PhasePreflightOutbound, StatePreflight, req); err != nil {
		return m.rollback(ctx, tx, err, req)
	}
	xstNow, err := m.xray.Status(ctx)
	if err != nil {
		return m.rollback(ctx, tx, vmerrors.Wrap(vmerrors.CodeInvalidState, "txn.p2", err), req)
	}
	p2 := &P2Result{}
	if !xstNow.Running {
		// S-1: initial activation without running managed Xray is SKIPPED, not
		// PASS. P2 SKIPPED does not waive P6.
		p2.Status = "SKIPPED"
		p2.Reason = "NO_RUNNING_MANAGED_XRAY"
	} else {
		obs, obsErr := m.engine.ObserveOutbound(ctx)
		if obsErr != nil {
			p2.Status = "FAIL"
			p2.Reason = "OBSERVATORY_UNAVAILABLE"
		} else if !obs.Healthy {
			p2.Status = "FAIL"
			p2.Reason = strings.TrimSpace(obs.Reason)
			if p2.Reason == "" {
				p2.Reason = "NO_FRESH_HEALTHY_SELECTED_OUTBOUND"
			}
		} else {
			p2.Status = "PASS"
			p2.Reason = "OBSERVATORY_FRESH_SELECTED_OUTBOUND"
		}
	}
	tx.rec.Operation.P2 = p2
	if err := m.writeJournal(&tx.rec); err != nil {
		return m.rollback(ctx, tx, err, req)
	}
	if p2.Status == "FAIL" {
		return m.rollback(ctx, tx, vmerrors.New(vmerrors.CodeValidation, "txn.p2",
			"outbound preflight failed: "+p2.Reason), req)
	}
	m.crashAt("after_P2")

	// P3 STAGE POLICY: Policy Manager stages without touching kernel state.
	if err := m.enterPhase(tx, PhaseStagePolicy, StateStaging, req); err != nil {
		return m.rollback(ctx, tx, err, req)
	}
	udp := policyRangesFromConfig(tx.target.UDP.Allowlist)
	plan, err := m.policy.StageTransaction(ctx, udp)
	if err != nil {
		return m.rollback(ctx, tx, vmerrors.Wrap(codeOr(err, vmerrors.CodePolicyEmergency), "txn.p3", err), req)
	}
	if plan.Generation == 0 || plan.PlanID == "" {
		return m.rollback(ctx, tx, vmerrors.New(vmerrors.CodeInvalidState, "txn.p3", "staged policy generation identity is missing"), req)
	}
	tx.policyPlan = plan
	tx.policyPlanReady = true
	tx.planAlwaysDirect = append([]string(nil), plan.Desired.AlwaysDirect...)
	tx.planUDP = append([]policy.PortRange(nil), plan.Desired.UDPPorts...)
	tx.rec.TargetPolicyGeneration = plan.Generation
	tx.rec.PolicyAlwaysDirect = append([]string(nil), tx.planAlwaysDirect...)
	tx.rec.PolicyUDP = configRangesFromPolicy(tx.planUDP)
	if err := m.writeJournal(&tx.rec); err != nil {
		return m.rollback(ctx, tx, err, req)
	}
	m.crashAt("after_P3")

	// P4 START ENGINE: Xray Manager is the only process owner.
	if err := m.enterPhase(tx, PhaseStartEngine, StateStarting, req); err != nil {
		return m.rollback(ctx, tx, err, req)
	}
	beforeStart, err := m.xray.Status(ctx)
	if err != nil {
		return m.rollback(ctx, tx, vmerrors.Wrap(vmerrors.CodeInvalidState, "txn.p4", err), req)
	}
	if beforeStart.Running && m.engineMatchesCandidate(ctx, beforeStart, artifact) {
		// The managed engine already runs exactly the validated candidate
		// configuration with verified listener identity. No engine transition
		// and no second Xray start are needed.
		tx.xrayTouched = false
	} else {
		if beforeStart.Running {
			// An already-running managed instance is stopped explicitly to
			// transition to the validated candidate. Stop proves that the
			// singleton lock is released before the new start. No automatic
			// respawn exists.
			tx.xrayTouched = true
			if err := m.xray.Stop(ctx); err != nil {
				return m.rollback(ctx, tx, vmerrors.Wrap(codeOr(err, vmerrors.CodeInvalidState), "txn.p4",
					fmt.Errorf("stop previous managed xray: %w", err)), req)
			}
		}
		tx.xrayTouched = true
		if _, err := m.xray.Start(ctx, artifact.ConfigJSON); err != nil {
			return m.rollback(ctx, tx, vmerrors.Wrap(codeOr(err, vmerrors.CodeInvalidState), "txn.p4", err), req)
		}
		if err := m.waitEngineReady(ctx, artifact.ConfigSHA256); err != nil {
			return m.rollback(ctx, tx, err, req)
		}
	}
	m.crashAt("after_P4")

	// P5 APPLY POLICY: activate the staged generation after listener readiness.
	if err := m.enterPhase(tx, PhaseApplyPolicy, StateApplying, req); err != nil {
		return m.rollback(ctx, tx, err, req)
	}
	tx.policyTouched = true
	applied, err := m.policy.ApplyTransaction(ctx, plan)
	if err != nil {
		return m.rollback(ctx, tx, vmerrors.Wrap(codeOr(err, vmerrors.CodePolicyEmergency), "txn.p5", err), req)
	}
	if applied.Generation != plan.Generation {
		return m.rollback(ctx, tx, vmerrors.New(vmerrors.CodeInvalidState, "txn.p5",
			"policy manager applied a generation different from the staged generation"), req)
	}
	m.crashAt("after_P5")

	// P6 LOCAL READINESS: READY_LOCAL only.
	if err := m.enterPhase(tx, PhaseTrial, StateTrial, req); err != nil {
		return m.rollback(ctx, tx, err, req)
	}
	p6, p6Err := m.verifyLocalReadiness(ctx, tx)
	tx.rec.Operation.P6 = &p6
	if p6Err != nil {
		if err := m.writeJournal(&tx.rec); err != nil {
			m.warn("p6 failure journal update failed", "op_id", tx.rec.Operation.ID, "error", err)
		}
		return m.rollback(ctx, tx, vmerrors.New(codeOr(p6Err, vmerrors.CodeTProxyUnavailable), "txn.p6",
			"local readiness failed: "+p6.Reason), req)
	}
	m.crashAt("after_P6")

	// P7 COMMIT: publish a complete snapshot, then settings/artifact, then the
	// complete marker as the single commit point.
	if err := m.enterPhase(tx, PhaseCommit, StateCommitting, req); err != nil {
		return m.rollback(ctx, tx, err, req)
	}
	commitErr := m.commit(ctx, tx, req)
	if commitErr != nil {
		return m.rollback(ctx, tx, commitErr, req)
	}

	tx.policyLease = false
	op = tx.rec.Operation
	m.completeTokenLocked(op, req.ClientToken, "", "")
	m.cleanupBackups()
	return op, nil
}

func (m *Manager) failBeforeJournal(tx *txRuntime, err error) (Operation, error) {
	op := tx.rec.Operation
	op.State = StateFailed
	op.Result = "failed"
	op.Error = sanitizeMessage(err)
	op.FinishedAt = m.now()
	m.publish(op)
	return op, err
}

func jsonValidObject(body []byte) bool {
	trimmed := strings.TrimSpace(string(body))
	return strings.HasPrefix(trimmed, "{") && strings.HasSuffix(trimmed, "}")
}

// engineMatchesCandidate reports whether the observed managed process already
// serves the exact validated candidate configuration with verified TPROXY
// listener identity. It is read-only and never starts or stops the engine.
func (m *Manager) engineMatchesCandidate(ctx context.Context, st xray.Status, artifact Artifact) bool {
	if !st.Running || st.PID <= 0 || artifact.ConfigSHA256 == "" {
		return false
	}
	snap, err := m.xray.TProxyReadiness(ctx, xray.TProxyListenPort)
	if err != nil || snap.State != xray.ReadinessReady {
		return false
	}
	if snap.PID != st.PID || snap.StartTime == 0 {
		return false
	}
	return snap.ConfigHash == artifact.ConfigSHA256 &&
		snap.Address == xray.TProxyListenAddress && snap.Port == xray.TProxyListenPort &&
		snap.TCP.Verified && snap.TCP.Error == "" && snap.UDP.Verified && snap.UDP.Error == "" &&
		snap.TCP.IPTransparent && snap.UDP.IPTransparent
}

func (m *Manager) waitEngineReady(ctx context.Context, expectedSHA string) error {
	deadline := time.Now().Add(m.wait)
	last := "TPROXY readiness was not reported"
	for {
		if err := ctx.Err(); err != nil {
			return vmerrors.Wrap(vmerrors.CodeTimeout, "txn.p4", err)
		}
		st, stErr := m.xray.Status(ctx)
		snap, snapErr := m.xray.TProxyReadiness(ctx, xray.TProxyListenPort)
		switch {
		case stErr != nil:
			last = "xray status failed: " + sanitizeMessage(stErr)
		case !st.Running || st.PID <= 0:
			last = "managed xray is not running"
		case snapErr != nil:
			last = "TPROXY readiness failed: " + sanitizeMessage(snapErr)
		case snap.State != xray.ReadinessReady:
			last = "TPROXY readiness is " + snap.State
		case snap.PID != st.PID || snap.StartTime == 0:
			last = "TPROXY listener PID/start identity does not match the managed process"
		case snap.ConfigHash != expectedSHA:
			last = "active xray config hash does not match the candidate artifact"
		case snap.Address != xray.TProxyListenAddress || snap.Port != xray.TProxyListenPort:
			last = "TPROXY listener address or port is unexpected"
		case !snap.TCP.Verified || snap.TCP.Error != "" || !snap.UDP.Verified || snap.UDP.Error != "":
			last = "TCP or UDP TPROXY socket is not verified"
		case !snap.TCP.IPTransparent || !snap.UDP.IPTransparent:
			last = "TPROXY socket lacks IP_TRANSPARENT=1"
		default:
			return nil
		}
		if !time.Now().Before(deadline) {
			return vmerrors.New(vmerrors.CodeTProxyUnavailable, "txn.p4",
				fmt.Sprintf("managed xray listener did not become ready within %s: %s", m.wait, last))
		}
		timer := time.NewTimer(m.poll)
		select {
		case <-ctx.Done():
			timer.Stop()
			return vmerrors.Wrap(vmerrors.CodeTimeout, "txn.p4", ctx.Err())
		case <-timer.C:
		}
	}
}

func (m *Manager) commit(ctx context.Context, tx *txRuntime, req Request) error {
	// Candidate edits during the transaction must not be silently committed.
	current, err := m.candidates.Load()
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeInternal, "txn.commit", err)
	}
	if current.Revision != tx.rec.ExpectedRevision {
		return vmerrors.New(vmerrors.CodeConflict, "txn.commit",
			"candidate revision changed during the transaction; nothing was committed")
	}
	// Re-check local readiness immediately before the durable commit point.
	p6, p6Err := m.verifyLocalReadiness(ctx, tx)
	if p6Err != nil {
		tx.rec.Operation.P6 = &p6
		return vmerrors.New(codeOr(p6Err, vmerrors.CodeTProxyUnavailable), "txn.commit",
			"local readiness became stale or inconsistent before commit: "+p6.Reason)
	}
	tx.rec.Operation.P6 = &p6

	settingsBytes, err := config.Marshal(tx.target)
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeInternal, "txn.commit", err)
	}
	rev, err := config.EditableRevision(tx.target)
	if err != nil || rev != tx.targetRevision {
		return vmerrors.New(vmerrors.CodeConflict, "txn.commit", "candidate revision changed before commit")
	}
	pol := config.SnapshotPolicy{
		Generation:   tx.policyPlan.Generation,
		Mode:         string(tx.policyPlan.Desired.Mode),
		AlwaysDirect: append([]string(nil), tx.planAlwaysDirect...),
		UDPAllowlist: configRangesFromPolicy(tx.planUDP),
	}
	snapID := newSnapshotID()
	snapshotBytes, snap, err := config.MarshalLastGoodSnapshot(snapID, tx.rec.Operation.ID, tx.target,
		tx.artifact.ConfigJSON, pol, tx.rec.PreviousSnapshotID, m.now())
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeInternal, "txn.commit", err)
	}
	markerBytes, marker, err := config.MarshalConfirmedSnapshotMarker(snapshotBytes, snap, m.now(), tx.rec.Operation.ID)
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeInternal, "txn.commit", err)
	}
	tx.rec.TargetSnapshotID = snapID
	tx.rec.TargetSnapshotSHA256 = marker.SnapshotSHA256
	tx.rec.TargetConfigSHA256 = snap.ConfigSHA256
	tx.rec.TargetXraySHA256 = snap.XrayConfigSHA256
	tx.rec.Operation.SnapshotID = snapID
	tx.rec.Operation.Commit = &CommitResult{
		SnapshotID:       snapID,
		SnapshotSHA256:   marker.SnapshotSHA256,
		ConfigSHA256:     snap.ConfigSHA256,
		PolicyGeneration: snap.Policy.Generation,
		CommittedAt:      marker.CommittedAt,
	}
	if err := m.writeJournal(&tx.rec); err != nil {
		return err
	}
	m.crashAt("before_snapshot_write")

	// 1. Complete snapshot must be durable before any marker can reference it.
	snapOutcome, err := m.store.WriteAtomicOutcome(config.SnapshotFileName(snapID), snapshotBytes, storage.FileMode)
	if err != nil || snapOutcome != storage.WritePublished {
		if snapOutcome.Published() {
			tx.snapshotWritten = true
		}
		return vmerrors.New(vmerrors.CodeStorage, "txn.commit",
			fmt.Sprintf("last-good snapshot was not durably published (outcome=%d): %v", snapOutcome, err))
	}
	tx.snapshotWritten = true
	m.crashAt("after_snapshot_write")

	tx.persistenceTouched = true

	// 2. Publish the validated artifact and confirmed settings. The marker is
	// still the previous state until step 3, so recovery restores the previous
	// confirmed snapshot if a crash happens here.
	if out, err := m.store.WriteAtomicOutcome(xrayConfigFile, tx.artifact.ConfigJSON, storage.FileMode); err != nil || out != storage.WritePublished {
		tx.xrayWritten = out.Published()
		return vmerrors.New(vmerrors.CodeStorage, "txn.commit",
			fmt.Sprintf("confirmed xray configuration was not durably published (outcome=%d): %v", out, err))
	}
	tx.xrayWritten = true
	if out, err := m.store.WriteAtomicOutcome(config.SettingsFileName, settingsBytes, storage.FileMode); err != nil || out != storage.WritePublished {
		tx.settingsWritten = out.Published()
		return vmerrors.New(vmerrors.CodeStorage, "txn.commit",
			fmt.Sprintf("confirmed settings were not durably published (outcome=%d): %v", out, err))
	}
	tx.settingsWritten = true
	m.crashAt("before_marker_write")

	// 3. Marker publication is the single commit point.
	out, err := m.store.WriteAtomicOutcome(config.ConfirmedMarkerFileName, markerBytes, storage.FileMode)
	if err != nil || out != storage.WritePublished {
		if out.Published() {
			tx.markerWritten = true
			// The marker may now reference the snapshot. Restore the previous
			// marker state explicitly or fail rollback as degraded.
		}
		return vmerrors.New(vmerrors.CodeStorage, "txn.commit",
			fmt.Sprintf("confirmed marker was not durably published (outcome=%d): %v", out, err))
	}
	tx.markerWritten = true
	m.crashAt("after_marker_write")
	m.crashAt("after_commit")

	// Process-local records are updated only after the commit point.
	if err := m.engine.ActivateCommitted(ctx, tx.artifact); err != nil {
		return vmerrors.Wrap(vmerrors.CodeInternal, "txn.commit", err)
	}
	if err := m.policy.CommitTransaction(ctx); err != nil {
		return vmerrors.Wrap(vmerrors.CodePolicyEmergency, "txn.commit", err)
	}
	op := tx.rec.Operation
	op.State = StateCommitted
	op.Result = "committed"
	op.Phase = PhaseCommit
	op.FinishedAt = m.now()
	op.Error = ""
	tx.rec.Operation = op
	if err := m.writeJournal(&tx.rec); err != nil {
		// The durable marker already committed the new snapshot. The journal
		// diagnostic may lag, but recovery recognizes the valid new marker.
		m.warn("committed transaction journal update failed", "op_id", op.ID, "error", err)
		m.publish(op)
	} else {
		m.publish(op)
	}
	m.crashAt("after_commit_journal")
	return nil
}

// rollback restores the previous runtime and persistence state after a
// failure. It records original and rollback failures separately and never
// claims success when authoritative restoration is unknown.
func (m *Manager) rollback(ctx context.Context, tx *txRuntime, cause error, req Request) (Operation, error) {
	// Cleanup must still run when the transaction context was cancelled by
	// shutdown or a bounded timeout. It gets its own bounded context.
	rbCtx, rbCancel := context.WithTimeout(context.Background(), defaultPhaseLimit)
	defer rbCancel()
	ctx = rbCtx
	op := &tx.rec.Operation
	op.Phase = PhaseRollback
	op.State = StateRollingBack
	op.Error = sanitizeMessage(cause)
	tx.rec.OriginalError = op.Error
	tx.rec.OriginalCode = string(m.errCode(cause))
	rb := &RollbackResult{Attempted: true}
	op.Rollback = rb
	if err := m.writeJournal(&tx.rec); err != nil {
		m.warn("rollback journal update failed", "op_id", op.ID, "error", err)
	}
	if req.OnPhase != nil {
		req.OnPhase(PhaseRollback)
	}

	var rbErrs []string

	// Restore managed Xray before restoring the previous policy generation,
	// because the previous capture generation requires the previous listener.
	if tx.xrayTouched {
		if err := m.restoreEngine(ctx, tx); err != nil {
			rbErrs = append(rbErrs, "engine rollback: "+sanitizeMessage(err))
		}
	}
	if tx.policyLease || tx.policyPlanReady || tx.policyTouched {
		var prev *policy.Applied
		if tx.prevPolicy != nil {
			copyPrev := *tx.prevPolicy
			prev = &copyPrev
		}
		rbErr := m.policy.RollbackTransaction(ctx, prev)
		tx.policyLease = false
		if rbErr != nil {
			rbErrs = append(rbErrs, "policy rollback: "+sanitizeMessage(rbErr))
		}
	}
	if tx.persistenceTouched {
		if err := m.restorePersistence(tx); err != nil {
			rbErrs = append(rbErrs, "persistence rollback: "+sanitizeMessage(err))
		}
	}

	now := m.now()
	if len(rbErrs) == 0 {
		rb.Succeeded = true
		op.State = StateRolledBack
		op.Result = "rolled_back"
		op.FinishedAt = now
		m.info("transaction rolled back", "op_id", op.ID, "error", sanitizeMessage(cause))
		if err := m.writeJournal(&tx.rec); err != nil {
			m.warn("rolled-back journal update failed", "op_id", op.ID, "error", err)
		}
		m.publish(*op)
		m.completeTokenLocked(*op, tx.rec.ClientToken, m.errCode(cause), op.Error)
		m.cleanupBackups()
		return *op, cause
	}

	rb.Error = strings.Join(rbErrs, "; ")
	rb.Degraded = true
	op.State = StateRollbackFailed
	op.Result = "rollback_failed"
	op.FinishedAt = now
	tx.rec.RollbackError = rb.Error
	op.Error = fmt.Sprintf("transaction failed (%s); rollback failed (%s)", sanitizeMessage(cause), rb.Error)
	if err := m.writeJournal(&tx.rec); err != nil {
		m.warn("rollback-failed journal update failed", "op_id", op.ID, "error", err)
	}
	m.publish(*op)
	combined := vmerrors.New(vmerrors.CodePolicyEmergency, "txn.rollback", op.Error)
	m.completeTokenLocked(*op, tx.rec.ClientToken, vmerrors.CodePolicyEmergency, op.Error)
	m.markDegraded(fmt.Sprintf("transaction %s rollback failed: %s", op.ID, rb.Error))
	m.warn("transaction rollback failed", "op_id", op.ID, "original", sanitizeMessage(cause), "rollback", rb.Error)
	return *op, combined
}

func (m *Manager) restoreEngine(ctx context.Context, tx *txRuntime) error {
	if !tx.prevRunning {
		st, err := m.xray.Status(ctx)
		if err != nil {
			return err
		}
		if st.Running {
			return m.xray.Stop(ctx)
		}
		return nil
	}
	if len(tx.previousXray) == 0 {
		return errors.New("previous xray artifact is unavailable")
	}
	st, err := m.xray.Status(ctx)
	if err != nil {
		return err
	}
	prevArtifact := Artifact{ConfigSHA256: sha256HexBytes(tx.previousXray)}
	if st.Running && m.engineMatchesCandidate(ctx, st, prevArtifact) {
		// The engine still runs the previous confirmed configuration.
		return nil
	}
	if st.Running {
		if err := m.xray.Stop(ctx); err != nil {
			return fmt.Errorf("stop candidate xray: %w", err)
		}
	}
	if _, err := m.xray.Start(ctx, tx.previousXray); err != nil {
		return fmt.Errorf("start previous xray: %w", err)
	}
	if err := m.waitEngineReady(ctx, sha256HexBytes(tx.previousXray)); err != nil {
		return fmt.Errorf("previous xray did not become ready: %w", err)
	}
	return nil
}

func (m *Manager) restorePersistence(tx *txRuntime) error {
	var failures []string
	// Restore or remove the marker first so it can never claim a snapshot
	// that is being reverted.
	if tx.markerWritten || tx.persistenceTouched {
		if tx.hasPrevMarker {
			if out, err := m.store.WriteAtomicOutcome(config.ConfirmedMarkerFileName, tx.previousMarker, storage.FileMode); err != nil || out != storage.WritePublished {
				failures = append(failures, fmt.Sprintf("restore confirmed marker failed (outcome=%d): %v", out, err))
			}
		} else if err := m.store.Remove(config.ConfirmedMarkerFileName); err != nil {
			failures = append(failures, "remove unconfirmed marker: "+sanitizeMessage(err))
		}
	}
	if tx.settingsWritten || tx.persistenceTouched {
		if !tx.hasPrevSettings || len(tx.previousSettings) == 0 {
			failures = append(failures, "previous settings backup is missing")
		} else if intent, intentErr := m.currentRuntimeIntent(); intentErr != nil {
			failures = append(failures, "current runtime intent is unknown: "+sanitizeMessage(intentErr))
		} else if prevCfg, parseErr := config.ParseBytes(tx.previousSettings); parseErr != nil {
			failures = append(failures, "previous settings backup is invalid")
		} else {
			// Runtime Intent is preserved from the authoritative current settings,
			// never replaced by candidate or snapshot data.
			prevCfg.Intent = intent
			body, marshalErr := config.Marshal(prevCfg)
			if marshalErr != nil {
				failures = append(failures, "previous settings cannot be marshalled")
			} else if out, err := m.store.WriteAtomicOutcome(config.SettingsFileName, body, storage.FileMode); err != nil || out != storage.WritePublished {
				failures = append(failures, fmt.Sprintf("restore confirmed settings failed (outcome=%d): %v", out, err))
			}
		}
	}
	if tx.xrayWritten || tx.persistenceTouched {
		if tx.hasPrevXray && len(tx.previousXray) > 0 {
			if out, err := m.store.WriteAtomicOutcome(xrayConfigFile, tx.previousXray, storage.FileMode); err != nil || out != storage.WritePublished {
				failures = append(failures, fmt.Sprintf("restore xray configuration failed (outcome=%d): %v", out, err))
			}
		} else if err := m.store.Remove(xrayConfigFile); err != nil {
			failures = append(failures, "remove unconfirmed xray configuration: "+sanitizeMessage(err))
		}
	}
	if tx.snapshotWritten && tx.rec.TargetSnapshotID != "" {
		// Best-effort cleanup of a transaction-created orphan snapshot. A
		// failure is harmless because no marker can reference it after restore.
		_ = m.store.Remove(config.SnapshotFileName(tx.rec.TargetSnapshotID))
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "; "))
	}
	return nil
}

func (m *Manager) cleanupBackups() {
	_ = m.store.Remove(previousSettings)
	_ = m.store.Remove(previousXray)
	_ = m.store.Remove(previousMarker)
}

// Rollback explicitly rolls back an operation. Only a still-in-memory/known
// active operation can be rolled back; startup crash recovery is Recover.
func (m *Manager) Rollback(ctx context.Context, opID string, reason string) error {
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	latest := cloneOperation(m.latest)
	has := m.hasLatest
	m.mu.Unlock()
	if !has || latest.ID != opID {
		return vmerrors.New(vmerrors.CodeNotFound, "txn.rollback", "unknown transaction operation")
	}
	if latest.State == StateCommitted || latest.State == StateRolledBack {
		return vmerrors.New(vmerrors.CodeInvalidState, "txn.rollback", "transaction is already terminal")
	}
	if latest.State == StateRollbackFailed {
		return vmerrors.New(vmerrors.CodePolicyEmergency, "txn.rollback", "rollback previously failed; explicit recovery is required")
	}
	return vmerrors.New(vmerrors.CodeInvalidState, "txn.rollback",
		"rollback is performed automatically by the running transaction; use Recover after a crash")
}

// Status returns the latest status for opID.
func (m *Manager) Status(ctx context.Context, opID string) (Operation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.hasLatest || (opID != "" && m.latest.ID != opID) {
		return Operation{}, vmerrors.New(vmerrors.CodeNotFound, "txn.status", "unknown transaction operation")
	}
	return cloneOperation(m.latest), nil
}

// Latest returns the latest transaction status, or an idle operation.
func (m *Manager) Latest(ctx context.Context) (Operation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.hasLatest {
		return Operation{State: "idle"}, nil
	}
	return cloneOperation(m.latest), nil
}

func operationIncomplete(state OpState) bool {
	switch state {
	case StatePreparing, StateValidating, StatePreflight, StateStaging, StateStarting,
		StateApplying, StateTrial, StateCommitting, StateRollingBack:
		return true
	default:
		return false
	}
}
