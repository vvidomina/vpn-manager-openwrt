package txn

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// Start implements core.Component. It detects an incomplete transaction and
// performs at most one automatic recovery attempt for this daemon start. A
// recovery failure publishes an explicit diagnostic and never loops or removes
// management-plane availability.
func (m *Manager) Start(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	// A repeated Start call belongs to the same daemon lifetime and must not
	// grant a second automatic recovery attempt (S-5).
	firstStart := !m.started
	if firstStart {
		m.started = true
		m.attempted = false
		m.recoverFail = false
		m.pending = nil
	}
	m.mu.Unlock()

	if err := m.ensureLayout(); err != nil {
		reason := "transaction layout is unavailable: " + sanitizeMessage(err)
		m.markRecoveryFailed(reason)
		return vmerrors.New(vmerrors.CodeStorage, "txn.start", reason)
	}
	rec, exists, err := m.readJournal()
	if err != nil {
		reason := "transaction journal is unreadable: " + sanitizeMessage(err)
		m.markRecoveryFailed(reason)
		return vmerrors.New(vmerrors.CodeStorage, "txn.start", reason)
	}
	if !exists {
		return nil
	}
	op := rec.Operation
	if op.Recovery == nil && rec.Recovery.Attempted {
		cp := rec.Recovery
		op.Recovery = &cp
	}
	m.publish(op)
	m.rememberToken(rec)
	if firstStart && (operationIncomplete(rec.Operation.State) || rec.Operation.State == StateRecoveryFailed || rec.Operation.State == StateRollbackFailed) {
		// S-5: one automatic attempt per daemon start. On failure the Start
		// error closes the Core VPN startup gate while the management plane
		// stays available for diagnostics and explicit administrator recovery.
		if _, recErr := m.recoverLocked(ctx, true); recErr != nil {
			m.warn("automatic transaction recovery failed", "error", sanitizeMessage(recErr))
			return vmerrors.New(vmerrors.CodeStorage, "txn.start",
				"transaction recovery failed: "+sanitizeMessage(recErr))
		}
		rec, exists, err = m.readJournal()
		if err != nil {
			reason := "transaction journal is unreadable after recovery: " + sanitizeMessage(err)
			m.markRecoveryFailed(reason)
			return vmerrors.New(vmerrors.CodeStorage, "txn.start", reason)
		}
		if exists && (operationIncomplete(rec.Operation.State) || rec.Operation.State == StateRecoveryFailed || rec.Operation.State == StateRollbackFailed) {
			reason := "transaction recovery remains unresolved"
			m.markRecoveryFailed(reason)
			return vmerrors.New(vmerrors.CodeInvalidState, "txn.start", reason)
		}
		if exists {
			if gateErr := m.verifyRecoveryInputsLocked(ctx); gateErr != nil {
				return gateErr
			}
		}
		return nil
	}
	if operationIncomplete(rec.Operation.State) || rec.Operation.State == StateRecoveryFailed || rec.Operation.State == StateRollbackFailed {
		// Same daemon lifetime: S-5 forbids a second automatic attempt, and the
		// unresolved recovery keeps the VPN startup gate closed.
		reason := "transaction recovery remains unresolved; explicit recovery or a new daemon start is required"
		m.markRecoveryFailed(reason)
		return vmerrors.New(vmerrors.CodeInvalidState, "txn.start", reason)
	}
	return nil
}

func (m *Manager) rememberToken(rec journalRecord) {
	if rec.ClientToken == "" {
		return
	}
	switch rec.Operation.State {
	case StateCommitted:
		m.mu.Lock()
		m.lastToken = rec.ClientToken
		m.tokenOp = cloneOperation(rec.Operation)
		m.tokenTerm = true
		m.tokenCode = ""
		m.tokenErr = ""
		m.mu.Unlock()
	case StateRolledBack, StateFailed:
		code := vmerrors.Code(rec.OriginalCode)
		if code == "" {
			code = vmerrors.CodeInternal
		}
		m.mu.Lock()
		m.lastToken = rec.ClientToken
		m.tokenOp = cloneOperation(rec.Operation)
		m.tokenTerm = true
		m.tokenCode = code
		m.tokenErr = rec.OriginalError
		m.mu.Unlock()
	}
}

// Recover is the explicit administrator recovery action. Unlike the automatic
// startup attempt it may be invoked again after a failed recovery, satisfying
// S-5's "explicit administrator action or new daemon start" rule.
func (m *Manager) Recover(ctx context.Context) (RecoveryReport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	report, err := m.recoverLocked(ctx, false)
	if err != nil {
		return report, err
	}
	// Pre-start reconciliation validates the recovered durable state against the
	// authoritative runtime inputs. Post-start actual runtime reconciliation is
	// ReconcileRuntime, called after the normal lifecycle resumes.
	if gateErr := m.verifyRecoveryInputsLocked(ctx); gateErr != nil {
		return RecoveryReport{
			Recovered: false,
			State:     string(StateRecoveryFailed),
			Outcome:   report.Outcome,
			Reason:    sanitizeMessage(gateErr),
			Attempt:   report.Attempt,
		}, gateErr
	}
	report.Recovered = true
	return report, nil
}

func (m *Manager) recoverLocked(ctx context.Context, automatic bool) (RecoveryReport, error) {
	rec, exists, err := m.readJournal()
	if err != nil {
		return RecoveryReport{State: string(StateRecoveryFailed), Reason: sanitizeMessage(err)}, err
	}
	if !exists {
		return RecoveryReport{Recovered: true, State: "idle", Outcome: "no_journal"}, nil
	}
	state := rec.Operation.State
	if automatic {
		m.mu.Lock()
		if m.attempted {
			m.mu.Unlock()
			return RecoveryReport{
				Recovered: false,
				State:     string(state),
				Outcome:   "already_attempted",
				Reason:    "automatic recovery was already attempted in this daemon start",
				Attempt:   rec.Recovery.Attempt,
			}, nil
		}
		m.attempted = true
		m.mu.Unlock()
	}
	if !operationIncomplete(state) && state != StateRecoveryFailed && state != StateRollbackFailed {
		return RecoveryReport{Recovered: true, State: string(state), Outcome: "not_required", Attempt: rec.Recovery.Attempt}, nil
	}

	attempt := rec.Recovery.Attempt + 1
	rec.Recovery = RecoveryInfo{Attempted: true, Attempt: attempt}
	rec.Operation.Recovery = nil
	cp := rec.Recovery
	rec.Operation.Recovery = &cp
	rec.Operation.Phase = PhaseRollback
	rec.Operation.State = StateRollingBack
	_ = m.writeJournal(&rec)

	check, recErr := m.recoverFiles(&rec)
	if recErr != nil {
		return m.finishRecoveryFailure(&rec, recErr)
	}
	now := m.now()
	rec.Recovery.Succeeded = true
	rec.Recovery.Outcome = check.Outcome
	rec.Recovery.Reason = ""
	rec.Recovery.FinishedAt = now
	cp = rec.Recovery
	rec.Operation.Recovery = &cp
	rec.Operation.FinishedAt = now
	if check.Outcome == "committed_new" {
		rec.Operation.State = StateCommitted
		rec.Operation.Result = "recovered_committed"
		rec.Operation.Error = ""
	} else {
		rec.Operation.State = StateRolledBack
		rec.Operation.Result = "recovered_previous"
	}
	if rec.Operation.P6 == nil {
		rec.Operation.P6 = nil
	}
	if err := m.writeJournal(&rec); err != nil {
		// The file state itself was restored. Report the diagnostic write
		// failure instead of claiming recovery fully succeeded.
		return m.finishRecoveryFailure(&rec, fmt.Errorf("write recovered journal: %w", err))
	}
	m.mu.Lock()
	m.pending = &check
	m.recoverFail = false
	m.mu.Unlock()
	if check.Outcome == "committed_new" {
		m.info("incomplete transaction recovered to committed snapshot", "op_id", rec.Operation.ID, "attempt", attempt)
	} else {
		m.info("incomplete transaction recovered to previous state", "op_id", rec.Operation.ID, "attempt", attempt)
	}
	return RecoveryReport{
		Recovered: true,
		State:     string(rec.Operation.State),
		Outcome:   check.Outcome,
		Attempt:   attempt,
	}, nil
}

func (m *Manager) finishRecoveryFailure(rec *journalRecord, cause error) (RecoveryReport, error) {
	now := m.now()
	rec.Recovery.Succeeded = false
	rec.Recovery.Reason = sanitizeMessage(cause)
	rec.Recovery.FinishedAt = now
	cp := rec.Recovery
	rec.Operation.Recovery = &cp
	rec.Operation.State = StateRecoveryFailed
	rec.Operation.Result = "recovery_failed"
	rec.Operation.Phase = PhaseRollback
	rec.Operation.FinishedAt = now
	if rec.Operation.Error == "" {
		rec.Operation.Error = rec.Recovery.Reason
	}
	if err := m.writeJournal(rec); err != nil {
		m.warn("recovery-failed journal update failed", "op_id", rec.Operation.ID, "error", sanitizeMessage(err))
	}
	m.mu.Lock()
	m.recoverFail = true
	m.mu.Unlock()
	m.markRecoveryFailed(fmt.Sprintf("transaction %s recovery failed: %s", rec.Operation.ID, rec.Recovery.Reason))
	err := vmerrors.New(vmerrors.CodeStorage, "txn.recover", rec.Recovery.Reason)
	return RecoveryReport{
		Recovered: false,
		State:     string(StateRecoveryFailed),
		Outcome:   "recovery_failed",
		Reason:    rec.Recovery.Reason,
		Attempt:   rec.Recovery.Attempt,
	}, err
}

func (m *Manager) recoverFiles(rec *journalRecord) (runtimeCheck, error) {
	// Runtime Intent is preserved from the authoritative current settings
	// document. Snapshot embedded runtime-only Intent is never authoritative.
	currentIntent, err := m.currentRuntimeIntent()
	if err != nil {
		return runtimeCheck{}, err
	}
	markerBody, err := m.store.Read(config.ConfirmedMarkerFileName)
	markerExists := err == nil
	if err != nil && !vmerrors.Is(err, vmerrors.CodeNotFound) {
		return runtimeCheck{}, fmt.Errorf("read confirmed marker: %w", err)
	}
	if markerExists {
		snap, marker, _, verifyErr := config.ReadConfirmedSnapshot(m.store, markerBody)
		if verifyErr != nil {
			return runtimeCheck{}, fmt.Errorf("confirmed marker or snapshot is invalid: %w", verifyErr)
		}
		if marker.SnapshotID == rec.TargetSnapshotID && rec.TargetSnapshotID != "" {
			// The new complete snapshot is durably referenced by a valid
			// marker. This is the committed new state.
			if rec.TargetSnapshotSHA256 != "" && marker.SnapshotSHA256 != rec.TargetSnapshotSHA256 {
				return runtimeCheck{}, errors.New("confirmed snapshot hash differs from transaction commit record")
			}
			if rec.TargetConfigSHA256 != "" && snap.ConfigSHA256 != rec.TargetConfigSHA256 {
				return runtimeCheck{}, errors.New("confirmed snapshot settings differ from transaction commit record")
			}
			if rec.TargetPolicyGeneration != 0 && snap.Policy.Generation != rec.TargetPolicyGeneration {
				return runtimeCheck{}, errors.New("confirmed snapshot policy generation differs from transaction commit record")
			}
			if err := m.ensureSnapshotState(snap, currentIntent); err != nil {
				return runtimeCheck{}, err
			}
			out := runtimeCheck{Outcome: "committed_new", Snapshot: &snap}
			return out, nil
		}
		// A valid old marker still points to the previous snapshot.
		if err := m.restorePrevious(rec, &snap, currentIntent); err != nil {
			return runtimeCheck{}, err
		}
		return runtimeCheck{Outcome: "recovered_previous", Snapshot: &snap}, nil
	}
	// No confirmed marker exists: restore the exact unconfirmed previous files
	// without fabricating a confirmed baseline.
	if err := m.restorePrevious(rec, nil, currentIntent); err != nil {
		return runtimeCheck{}, err
	}
	return runtimeCheck{Outcome: "recovered_previous"}, nil
}

func (m *Manager) ensureSnapshotState(snap config.LastGoodSnapshot, intent config.Intent) error {
	cfg, err := config.ParseBytes(snap.Settings)
	if err != nil {
		return fmt.Errorf("parse confirmed snapshot settings: %w", err)
	}
	// Preserve the current authoritative runtime Intent across recovery.
	cfg.Intent = intent
	settingsBytes, err := config.Marshal(cfg)
	if err != nil {
		return err
	}
	currentSettings, err := m.store.Read(config.SettingsFileName)
	if err != nil || string(currentSettings) != string(settingsBytes) {
		if out, werr := m.store.WriteAtomicOutcome(config.SettingsFileName, settingsBytes, storage.FileMode); werr != nil || out != storage.WritePublished {
			return fmt.Errorf("recover confirmed settings failed (outcome=%d): %v", out, werr)
		}
	}
	currentXray, err := m.store.Read(xrayConfigFile)
	if err != nil || string(currentXray) != string(snap.XrayConfig) {
		if out, werr := m.store.WriteAtomicOutcome(xrayConfigFile, snap.XrayConfig, storage.FileMode); werr != nil || out != storage.WritePublished {
			return fmt.Errorf("recover confirmed xray configuration failed (outcome=%d): %v", out, werr)
		}
	}
	return nil
}

func (m *Manager) restorePrevious(rec *journalRecord, previousSnap *config.LastGoodSnapshot, intent config.Intent) error {
	var failures []string
	// Marker first: remove or restore it before touching settings/artifact.
	if rec.PreviousMarkerPresent {
		body, ok, err := m.readBackup(previousMarker)
		if err != nil || !ok {
			failures = append(failures, "previous confirmed marker backup is missing")
		} else if out, werr := m.store.WriteAtomicOutcome(config.ConfirmedMarkerFileName, body, storage.FileMode); werr != nil || out != storage.WritePublished {
			failures = append(failures, fmt.Sprintf("restore previous confirmed marker failed (outcome=%d): %v", out, werr))
		}
	} else {
		if err := m.store.Remove(config.ConfirmedMarkerFileName); err != nil {
			failures = append(failures, "remove unconfirmed marker: "+sanitizeMessage(err))
		}
	}

	// Settings.
	if rec.PreviousSettingsPresent {
		body, ok, err := m.readBackup(previousSettings)
		if err != nil || !ok || len(body) == 0 {
			failures = append(failures, "previous settings backup is missing")
		} else if prevCfg, parseErr := config.ParseBytes(body); parseErr != nil {
			failures = append(failures, "previous settings backup is invalid")
		} else {
			// Preserve the current authoritative runtime Intent.
			prevCfg.Intent = intent
			restored, merr := config.Marshal(prevCfg)
			if merr != nil {
				failures = append(failures, "previous settings backup cannot be marshalled")
			} else if out, werr := m.store.WriteAtomicOutcome(config.SettingsFileName, restored, storage.FileMode); werr != nil || out != storage.WritePublished {
				failures = append(failures, fmt.Sprintf("restore previous settings failed (outcome=%d): %v", out, werr))
			}
		}
	} else if previousSnap != nil {
		cfg, perr := config.ParseBytes(previousSnap.Settings)
		if perr != nil {
			failures = append(failures, "previous snapshot settings are invalid")
		} else {
			// Preserve the current authoritative runtime Intent.
			cfg.Intent = intent
		}
		if perr != nil {
			// keep failure recorded above
		} else if body, merr := config.Marshal(cfg); merr != nil {
			failures = append(failures, "previous snapshot settings cannot be marshalled")
		} else if out, werr := m.store.WriteAtomicOutcome(config.SettingsFileName, body, storage.FileMode); werr != nil || out != storage.WritePublished {
			failures = append(failures, fmt.Sprintf("restore previous snapshot settings failed (outcome=%d): %v", out, werr))
		}
	} else {
		failures = append(failures, "previous settings are unavailable")
	}

	// Xray configuration.
	if rec.PreviousXrayPresent {
		body, ok, err := m.readBackup(previousXray)
		if err != nil || !ok || len(body) == 0 {
			failures = append(failures, "previous xray configuration backup is missing")
		} else if out, werr := m.store.WriteAtomicOutcome(xrayConfigFile, body, storage.FileMode); werr != nil || out != storage.WritePublished {
			failures = append(failures, fmt.Sprintf("restore previous xray configuration failed (outcome=%d): %v", out, werr))
		}
	} else {
		if err := m.store.Remove(xrayConfigFile); err != nil {
			failures = append(failures, "remove unconfirmed xray configuration: "+sanitizeMessage(err))
		}
	}
	if len(failures) > 0 {
		return errors.New(strings.Join(failures, "; "))
	}
	// Validate the recovered confirmed baseline if one exists.
	markerBody, err := m.store.Read(config.ConfirmedMarkerFileName)
	markerExists := err == nil
	if err != nil && !vmerrors.Is(err, vmerrors.CodeNotFound) {
		return fmt.Errorf("verify recovered marker: %w", err)
	}
	if markerExists {
		snap, _, _, verifyErr := config.ReadConfirmedSnapshot(m.store, markerBody)
		if verifyErr != nil {
			return fmt.Errorf("recovered confirmed marker is invalid: %w", verifyErr)
		}
		settingsBody, serr := m.store.Read(config.SettingsFileName)
		if serr != nil {
			return fmt.Errorf("read recovered settings: %w", serr)
		}
		cfg, perr := config.ParseBytes(settingsBody)
		if perr != nil {
			return fmt.Errorf("recovered settings are invalid: %w", perr)
		}
		sha, herr := config.ConfirmedConfigSHA256(cfg)
		if herr != nil || sha != snap.ConfigSHA256 {
			return errors.New("recovered settings do not match the recovered confirmed snapshot")
		}
	}
	return nil
}

// FinalizeStartup implements core.StartupFinalizer. Core calls it after every
// component started and before readiness is published. It reuses the existing
// runtime reconciliation without starting or stopping any component.
func (m *Manager) FinalizeStartup(ctx context.Context) error {
	return m.ReconcileRuntime(ctx)
}

// ReconcileRuntime runs after normal component startup when a startup recovery
// restored durable state. It checks that actual Xray and Policy Manager state
// agrees with the recovered confirmed target. Failure preserves the diagnostic,
// marks recovery failed and leaves the management plane available.
func (m *Manager) ReconcileRuntime(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	m.opMu.Lock()
	defer m.opMu.Unlock()
	m.mu.Lock()
	pending := m.pending
	m.mu.Unlock()
	if pending == nil {
		return nil
	}
	if err := m.reconcileRuntimeLocked(ctx); err != nil {
		return err
	}
	return nil
}

// currentRuntimeIntent reads the authoritative runtime Intent from the
// current settings document. A missing or unreadable document is an error,
// never an implicit disabled/enabled value.
func (m *Manager) currentRuntimeIntent() (config.Intent, error) {
	body, err := m.store.Read(config.SettingsFileName)
	if err != nil {
		return "", fmt.Errorf("read current settings for runtime intent: %w", err)
	}
	cfg, err := config.ParseBytes(body)
	if err != nil {
		return "", fmt.Errorf("parse current settings for runtime intent: %w", err)
	}
	return cfg.Intent, nil
}

func (m *Manager) markRecoveryFailed(reason string) {
	if m.onRecoveryFail != nil && strings.TrimSpace(reason) != "" {
		m.onRecoveryFail(reason)
	}
	m.markDegraded(reason)
}

// failRecoveryLocked records an unresolved recovery/reconciliation failure in
// the journal, keeps the diagnostics and closes the startup gate.
func (m *Manager) failRecoveryLocked(reason string) error {
	rec, exists, err := m.readJournal()
	if err == nil && exists {
		now := m.now()
		rec.Recovery.Succeeded = false
		rec.Recovery.Reason = reason
		rec.Recovery.FinishedAt = now
		cpRec := rec.Recovery
		rec.Operation.Recovery = &cpRec
		rec.Operation.State = StateRecoveryFailed
		rec.Operation.Result = "recovery_failed"
		rec.Operation.FinishedAt = now
		if rec.Operation.Error == "" {
			rec.Operation.Error = reason
		}
		_ = m.writeJournal(&rec)
	}
	m.mu.Lock()
	m.recoverFail = true
	m.mu.Unlock()
	m.markRecoveryFailed("transaction runtime reconciliation failed: " + reason)
	return vmerrors.New(vmerrors.CodeInvalidState, "txn.reconcile", reason)
}

// verifyRecoveryInputsLocked is the pre-start recovery gate. It reconciles the
// recovered durable state against authoritative current inputs (restored
// settings runtime Intent, Device Manager policy inputs through Policy Manager)
// before any VPN component may start. Unknown or contradictory state fails
// closed.
func (m *Manager) verifyRecoveryInputsLocked(ctx context.Context) error {
	m.mu.Lock()
	check := m.pending
	m.mu.Unlock()
	if check == nil || check.Snapshot == nil {
		return nil
	}
	body, err := m.store.Read(config.SettingsFileName)
	if err != nil {
		return m.failRecoveryLocked("recovered settings are unreadable: " + sanitizeMessage(err))
	}
	cfg, err := config.ParseBytes(body)
	if err != nil {
		return m.failRecoveryLocked("recovered settings are invalid: " + sanitizeMessage(err))
	}
	intentEnabled := cfg.Intent == config.IntentEnabled
	polSt, err := m.policy.Status(ctx)
	if err != nil {
		return m.failRecoveryLocked("policy status is unavailable during recovery: " + sanitizeMessage(err))
	}
	if polSt.Emergency || polSt.Mismatch || polSt.BackendMismatch || polSt.RecoveryRequired ||
		polSt.ReconcileError != "" || polSt.SyncState == policy.SyncUnknown {
		return m.failRecoveryLocked("policy manager reports mismatched, unknown or emergency state after recovery")
	}
	if polSt.DesiredPolicy == nil {
		return m.failRecoveryLocked("authoritative policy inputs are unavailable after recovery")
	}
	if intentEnabled {
		if polSt.Present {
			if !polSt.Owned || polSt.Mode != policy.ModeCapture || polSt.Generation == 0 ||
				polSt.ExpectedGeneration != polSt.Generation || polSt.AppliedPolicy == nil ||
				!polSt.AppliedPolicy.Equal(*polSt.DesiredPolicy) ||
				!polSt.Synchronized || polSt.SyncState != policy.SyncSynchronized {
				return m.failRecoveryLocked("applied policy does not match authoritative runtime inputs after recovery")
			}
		} else if polSt.Synchronized || polSt.SyncState == policy.SyncSynchronized {
			return m.failRecoveryLocked("policy reports synchronized state without an owned generation")
		}
	} else if polSt.Present {
		return m.failRecoveryLocked("policy is present although runtime intent is disabled")
	}
	return nil
}

func (m *Manager) reconcileRuntimeLocked(ctx context.Context) error {
	m.mu.Lock()
	check := m.pending
	if check == nil {
		m.mu.Unlock()
		return nil
	}
	cp := *check
	m.mu.Unlock()

	fail := func(reason string) error {
		return m.failRecoveryLocked(reason)
	}

	if cp.Snapshot == nil {
		// Initial activation with no previous confirmed baseline: no policy or
		// snapshot generation is fabricated. Xray must not run unless the
		// restored unconfirmed settings requested intent; in that case the
		// normal startup path owns it and no P6 claim is made for recovery.
		m.mu.Lock()
		m.pending = nil
		m.mu.Unlock()
		m.cleanupBackups()
		return nil
	}

	// Runtime Intent comes from the restored authoritative settings document,
	// never from the runtime-only Intent embedded in the snapshot.
	settingsBody, err := m.store.Read(config.SettingsFileName)
	if err != nil {
		return fail("recovered settings are unreadable: " + sanitizeMessage(err))
	}
	cfg, err := config.ParseBytes(settingsBody)
	if err != nil {
		return fail("recovered settings are invalid: " + sanitizeMessage(err))
	}
	intentEnabled := cfg.Intent == config.IntentEnabled

	// The persisted Xray artifact must be the exact bytes of the recovered
	// confirmed snapshot before runtime readiness is compared with it.
	xrayBody, err := m.store.Read(xrayConfigFile)
	if err != nil {
		return fail("recovered xray artifact is unreadable: " + sanitizeMessage(err))
	}
	if sha256HexBytes(xrayBody) != cp.Snapshot.XrayConfigSHA256 {
		return fail("recovered xray artifact does not match the recovered confirmed snapshot")
	}

	st, err := m.xray.Status(ctx)
	if err != nil {
		return fail("xray status is unavailable during reconciliation")
	}
	if intentEnabled {
		if !st.Running || st.PID <= 0 {
			return fail("managed xray is not running after recovery")
		}
		snap, err := m.xray.TProxyReadiness(ctx, xray.TProxyListenPort)
		if err != nil || snap.State != xray.ReadinessReady || snap.PID != st.PID ||
			snap.ConfigHash != cp.Snapshot.XrayConfigSHA256 ||
			snap.Address != xray.TProxyListenAddress || snap.Port != xray.TProxyListenPort ||
			!snap.TCP.Verified || snap.TCP.Error != "" || !snap.UDP.Verified || snap.UDP.Error != "" ||
			!snap.TCP.IPTransparent || !snap.UDP.IPTransparent {
			return fail("managed xray readiness does not match the recovered confirmed snapshot")
		}
	} else if st.Running {
		return fail("managed xray is running although recovered runtime intent is disabled")
	}

	// Policy expectations use the Policy Manager's authoritative desired
	// projection (Device Manager Resolve + confirmed UDP allowlist). Snapshot
	// policy fields describe historical policy only and are not current truth.
	polSt, err := m.policy.Status(ctx)
	if err != nil {
		return fail("policy status is unavailable during reconciliation")
	}
	if polSt.Emergency || polSt.Mismatch || polSt.BackendMismatch || polSt.RecoveryRequired ||
		polSt.ReconcileError != "" || polSt.SyncState == policy.SyncUnknown {
		return fail("policy manager reports mismatched, unknown or emergency state after recovery")
	}
	if polSt.DesiredPolicy == nil {
		return fail("authoritative policy inputs are unavailable after recovery")
	}
	if intentEnabled {
		if !polSt.Present || !polSt.Owned || polSt.Mode != policy.ModeCapture || polSt.Generation == 0 ||
			polSt.ExpectedGeneration != polSt.Generation || polSt.AppliedPolicy == nil ||
			!polSt.AppliedPolicy.Equal(*polSt.DesiredPolicy) ||
			!polSt.Synchronized || polSt.SyncState != policy.SyncSynchronized {
			return fail("applied policy does not match authoritative runtime inputs after recovery")
		}
	} else if polSt.Present || polSt.AppliedPolicy != nil ||
		(polSt.Synchronized && polSt.SyncState == policy.SyncSynchronized) {
		return fail("policy is active although recovered runtime intent is disabled")
	}

	m.mu.Lock()
	m.pending = nil
	m.recoverFail = false
	m.mu.Unlock()
	m.cleanupBackups()
	return nil
}

func configPolicyRanges(in []config.PortRange) []policy.PortRange {
	out := make([]policy.PortRange, 0, len(in))
	for _, r := range in {
		out = append(out, policy.PortRange{From: r.From, To: r.To})
	}
	return out
}
