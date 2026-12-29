package policy

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// Coordinator integrates the real Policy Manager backend into the daemon
// lifecycle without owning Xray resources. vpnmand coordinates the components:
// Xray Manager creates and verifies the transparent listener; Policy Manager
// validates fresh readiness and applies or removes interception. The
// Coordinator serializes policy mutations and derives one monotonically
// increasing policy generation per apply attempt.
type Coordinator struct {
	backend       *Backend
	listener      ListenerChecker
	port          int
	alwaysDirect  func(context.Context) ([]string, error)
	udpAllowlist  func(context.Context) ([]PortRange, error)
	directOnFail  func(context.Context) (bool, error)
	intentEnabled func(context.Context) (bool, error)
	procRunning   func(context.Context) (bool, error)
	procPID       func(context.Context) (int, error)
	waitTimeout   time.Duration
	waitInterval  time.Duration
	now           func() time.Time

	mu               sync.Mutex
	generation       uint64
	applied          bool
	mode             Mode
	reason           string
	engineDownDone   bool
	engineDownErr    error
	failClosedActive bool
	reconcileErr     string

	// Non-transaction mutation boundary. mutationMu serializes device/UDP/
	// Enable/Disable mutations; mutating is checked atomically by
	// BeginTransaction so a mutation cannot interleave with a transaction.
	mutationMu sync.Mutex
	mutating   bool

	// Transaction Manager guard. While active, only the transaction methods
	// may change policy; other lifecycle mutations are refused.
	txnActive  bool
	txnApplied bool
	txnPlanID  string
	txnPlanGen uint64
}

// CoordinatorOptions configures the lifecycle coordinator.
type CoordinatorOptions struct {
	// Backend is the real Policy Manager kernel backend. Required.
	Backend *Backend
	// Listener is the same readiness checker injected into Backend.
	Listener ListenerChecker
	// TProxyPort is the single listener port owned by Xray Manager and passed
	// through the component contract. Required.
	TProxyPort int
	// AlwaysDirect resolves the Device Manager desired state. A resolver error
	// means device state is unavailable and activation is refused, never
	// treated as an empty device set.
	AlwaysDirect func(context.Context) ([]string, error)
	// UDPAllowlist resolves the saved UDP allowlist. A resolver error refuses
	// activation; a nil resolver keeps the approved default (empty allowlist,
	// so all UDP goes DIRECT).
	UDPAllowlist func(context.Context) ([]PortRange, error)
	// ProcessRunning reports whether the owned Xray process is running. It is
	// used only at daemon startup to decide whether interception restore is
	// attempted; policy never starts, stops or restarts Xray.
	ProcessRunning func(context.Context) (bool, error)
	// ProcessPID returns the current owned Xray PID, or zero when stopped. It
	// rejects late exit callbacks that belong to a stale process identity.
	ProcessPID func(context.Context) (int, error)
	// IntentEnabled reports whether persisted intent is enabled. It is used by
	// startup to avoid activating policy when VPN intent is disabled.
	IntentEnabled func(context.Context) (bool, error)
	// DirectOnFailure reads the effective persisted direct_on_failure value.
	// A read error never authorizes DIRECT; it produces a policy error while
	// preserving the last protective policy.
	DirectOnFailure func(context.Context) (bool, error)
	// WaitTimeout bounds how long Apply waits for listener readiness to settle
	// after an Xray start. Zero uses DefaultCoordinatorWaitTimeout.
	WaitTimeout time.Duration
	// WaitInterval is the readiness poll interval. Zero uses 50 ms.
	WaitInterval time.Duration
	// Now overrides the clock in focused tests.
	Now func() time.Time
}

// DefaultCoordinatorWaitTimeout bounds the listener readiness settle wait.
const DefaultCoordinatorWaitTimeout = 3 * time.Second

// NewCoordinator creates the lifecycle coordinator.
func NewCoordinator(opts CoordinatorOptions) *Coordinator {
	c := &Coordinator{
		backend:       opts.Backend,
		listener:      opts.Listener,
		port:          opts.TProxyPort,
		alwaysDirect:  opts.AlwaysDirect,
		udpAllowlist:  opts.UDPAllowlist,
		directOnFail:  opts.DirectOnFailure,
		intentEnabled: opts.IntentEnabled,
		procRunning:   opts.ProcessRunning,
		procPID:       opts.ProcessPID,
		waitTimeout:   opts.WaitTimeout,
		waitInterval:  opts.WaitInterval,
		now:           opts.Now,
	}
	if c.waitTimeout <= 0 {
		c.waitTimeout = DefaultCoordinatorWaitTimeout
	}
	if c.waitInterval <= 0 {
		c.waitInterval = 50 * time.Millisecond
	}
	if c.now == nil {
		c.now = time.Now
	}
	return c
}

// Name implements core.Component.
func (c *Coordinator) Name() string { return "policy" }

// Start implements core.Component. It restores the approved policy when VPN
// intent is enabled. With direct_on_failure=true, VPN-intended traffic uses an
// explicit DIRECT fallback until capture can be applied; with false, it uses an
// explicit fail-closed block policy. No automatic Xray start or restart occurs.
func (c *Coordinator) Start(ctx context.Context) error {
	if c.intentEnabled == nil {
		return nil
	}
	enabled, err := c.intentEnabled(ctx)
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeInternal, "policy.start", err)
	}
	if !enabled {
		return nil
	}
	// Fail-closed interpretation when direct_on_failure cannot be read.
	allowDirect := false
	if c.directOnFail != nil {
		v, derr := c.directOnFail(ctx)
		if derr == nil {
			allowDirect = v
		}
	}
	fallbackMode := ModeBlock
	fallbackReason := startupFailClosedReason
	if allowDirect {
		fallbackMode = ModeDirect
		fallbackReason = startupDirectFallbackReason
	}

	// Install and verify the approved fallback BEFORE any Xray startup or
	// listener-readiness wait. A fallback apply failure prevents Xray start.
	if err := c.applyMode(ctx, fallbackMode, fallbackReason); err != nil {
		return err
	}

	// If Xray is already running (for example after a daemon restart), try to
	// transition from fallback to Capture. A ProcessRunning error does not
	// remove the fallback and does not start Xray.
	running := false
	if c.procRunning != nil {
		r, rerr := c.procRunning(ctx)
		if rerr != nil {
			return vmerrors.Wrap(vmerrors.CodeInternal, "policy.start", rerr)
		}
		running = r
	}
	if !running {
		return nil
	}
	if _, err := c.Apply(ctx); err != nil {
		return err
	}
	return nil
}

// Disable applies the approved manual-stop policy before the engine stops.
// direct_on_failure=true uses an explicit DIRECT fallback; false blocks
// VPN-intended traffic. It never removes interception without applying the
// replacement policy first.
func (c *Coordinator) Disable(ctx context.Context) error {
	allowDirect := false
	if c.directOnFail != nil {
		v, err := c.directOnFail(ctx)
		if err != nil {
			return vmerrors.Wrap(vmerrors.CodeCapability, "policy.disable", err)
		}
		allowDirect = v
	}
	mode := ModeBlock
	reason := manualStopFailClosedReason
	if allowDirect {
		mode = ModeDirect
		reason = manualStopDirectReason
	}
	return c.applyMode(ctx, mode, reason)
}

func (c *Coordinator) applyMode(ctx context.Context, mode Mode, reason string) error {
	if c.backend == nil {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.apply_mode", "policy backend is not configured")
	}
	if c.port < 1 || c.port > 65535 {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.apply_mode", "transparent listener port is not configured")
	}
	if c.alwaysDirect == nil {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.apply_mode", "device state resolver is not configured")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.txnActive {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.apply_mode", "policy transaction is active")
	}

	macs, err := c.alwaysDirect(ctx)
	if err != nil {
		return vmerrors.New(vmerrors.CodeCapability, "policy.apply_mode",
			"device desired state is unavailable: "+err.Error())
	}
	var udp []PortRange
	if c.udpAllowlist != nil {
		udp, err = c.udpAllowlist(ctx)
		if err != nil {
			return vmerrors.New(vmerrors.CodeCapability, "policy.apply_mode",
				"UDP allowlist is unavailable: "+err.Error())
		}
	}
	next := c.generation + 1
	if next == 0 {
		next = 1
	}
	c.generation = next
	desired := Desired{
		Mode:         mode,
		Generation:   next,
		Reason:       reason,
		AlwaysDirect: macs,
		UDPPorts:     append([]PortRange(nil), udp...),
		TProxyPort:   c.port,
		Ingress:      DefaultIngress,
	}
	plan, err := c.backend.Stage(ctx, desired)
	if err != nil {
		return err
	}
	applied, err := c.backend.Apply(ctx, plan)
	if err != nil {
		return err
	}
	c.applied = true
	c.mode = mode
	c.reason = reason
	c.engineDownDone = false
	c.engineDownErr = nil
	c.failClosedActive = mode == ModeBlock
	c.reconcileErr = ""
	_ = applied
	return nil
}

// Stop implements core.Component. Planned shutdown or restart disables
// interception before the Xray listener is stopped, because components are
// stopped in reverse registration order. Removal is ownership-safe and
// idempotent; a removal failure is reported and never silently ignored.
func (c *Coordinator) Stop(ctx context.Context) error { return c.Remove(ctx) }

// Apply stages and applies a fresh capture policy generation after the
// listener has produced valid, fresh readiness evidence. On any failure the
// previous applied generation (if any) is kept or restored by the backend and
// the error is returned; no success is reported.
func (c *Coordinator) Apply(ctx context.Context) (Applied, error) {
	if c.backend == nil {
		return Applied{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.apply", "policy backend is not configured")
	}
	if c.port < 1 || c.port > 65535 {
		return Applied{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.apply", "transparent listener port is not configured")
	}
	if c.alwaysDirect == nil {
		return Applied{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.apply", "device state resolver is not configured")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.txnActive {
		return Applied{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.apply", "policy transaction is active")
	}

	macs, err := c.alwaysDirect(ctx)
	if err != nil {
		return Applied{}, vmerrors.New(vmerrors.CodeCapability, "policy.apply",
			"device desired state is unavailable; TPROXY activation refused: "+err.Error())
	}
	var udp []PortRange
	if c.udpAllowlist != nil {
		udp, err = c.udpAllowlist(ctx)
		if err != nil {
			return Applied{}, vmerrors.New(vmerrors.CodeCapability, "policy.apply",
				"UDP allowlist is unavailable; TPROXY activation refused: "+err.Error())
		}
	}
	if err := c.waitForReadiness(ctx); err != nil {
		return Applied{}, err
	}
	next := c.generation + 1
	if next == 0 {
		next = 1
	}
	c.generation = next
	desired := Desired{
		Mode:         ModeCapture,
		Generation:   next,
		AlwaysDirect: macs,
		UDPPorts:     append([]PortRange(nil), udp...),
		TProxyPort:   c.port,
		Ingress:      DefaultIngress,
	}
	plan, err := c.backend.Stage(ctx, desired)
	if err != nil {
		return Applied{}, err
	}
	applied, err := c.backend.Apply(ctx, plan)
	if err != nil {
		return Applied{}, err
	}
	c.applied = true
	c.mode = ModeCapture
	c.reason = ""
	c.engineDownDone = false
	c.engineDownErr = nil
	c.failClosedActive = false
	c.reconcileErr = ""
	return applied, nil
}

// Reapply synchronously refreshes the active policy generation with the
// current device/rule desired state (D-56). Existing conntrack marks are not
// modified; only new connections use the new generation. With no active
// policy it is a no-op. On failure the backend keeps/restores the previous
// generation and the error is returned; no Xray restart or conntrack deletion
// is performed.
func (c *Coordinator) Reapply(ctx context.Context) (result Applied, resultErr error) {
	if c.backend == nil {
		return Applied{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.reapply", "policy backend is not configured")
	}
	if c.port < 1 || c.port > 65535 {
		return Applied{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.reapply", "transparent listener port is not configured")
	}
	if c.alwaysDirect == nil {
		return Applied{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.reapply", "device state resolver is not configured")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.txnActive {
		return Applied{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.reapply", "policy transaction is active")
	}
	if !c.applied {
		return Applied{}, nil
	}
	defer func() {
		if resultErr != nil {
			c.reconcileErr = sanitizePolicyError(resultErr)
		} else {
			c.reconcileErr = ""
		}
	}()
	if c.mode == "" {
		return Applied{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.reapply", "active policy mode is unknown")
	}
	mode := c.mode
	reason := c.reason
	macs, err := c.alwaysDirect(ctx)
	if err != nil {
		return Applied{}, vmerrors.New(vmerrors.CodeCapability, "policy.reapply",
			"device desired state is unavailable; policy update refused: "+err.Error())
	}
	var udp []PortRange
	if c.udpAllowlist != nil {
		udp, err = c.udpAllowlist(ctx)
		if err != nil {
			return Applied{}, vmerrors.New(vmerrors.CodeCapability, "policy.reapply",
				"UDP allowlist is unavailable; policy update refused: "+err.Error())
		}
	}
	if mode == ModeCapture {
		if err := c.waitForReadiness(ctx); err != nil {
			return Applied{}, err
		}
	}
	next := c.generation + 1
	if next == 0 {
		next = 1
	}
	c.generation = next
	desired := Desired{
		Mode:         mode,
		Generation:   next,
		Reason:       reason,
		AlwaysDirect: macs,
		UDPPorts:     append([]PortRange(nil), udp...),
		TProxyPort:   c.port,
		Ingress:      DefaultIngress,
	}
	plan, err := c.backend.Stage(ctx, desired)
	if err != nil {
		return Applied{}, err
	}
	applied, err := c.backend.Apply(ctx, plan)
	if err != nil {
		return Applied{}, err
	}
	c.failClosedActive = mode == ModeBlock
	return applied, nil
}

// Remove disables interception through the ownership-safe backend removal.
// It is used for planned stop/restart before the Xray listener stops. When
// this coordinator instance never applied interception, Remove is a no-op:
// it does not adopt, inspect or delete pre-existing kernel state (which may
// belong to a previous process or be protected fail-closed policy) and a
// daemon that never activated interception can stop without kernel access.
func (c *Coordinator) Remove(ctx context.Context) error {
	if c.backend == nil {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.remove", "policy backend is not configured")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.txnActive {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.remove", "policy transaction is active")
	}
	if !c.applied {
		return nil
	}
	if err := c.backend.Remove(ctx); err != nil {
		return err
	}
	c.applied = false
	c.mode = ""
	c.reason = ""
	c.engineDownDone = false
	c.engineDownErr = nil
	c.failClosedActive = false
	c.reconcileErr = ""
	return nil
}

// Status compares the authoritative persisted desired policy inputs with the
// applied semantic plan, in addition to the backend kernel comparison. It is
// read-only and never repairs, applies or removes anything.
func (c *Coordinator) Status(ctx context.Context) (Status, error) {
	if c.backend == nil {
		return Status{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.status", "policy backend is not configured")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	st, err := c.backend.Status(ctx)
	if err != nil {
		return Status{}, err
	}
	st.BackendMismatch = st.Mismatch
	st.SyncState = SyncInactive
	st.Synchronized = false
	st.DesiredAppliedMismatch = false
	st.RecoveryRequired = st.Emergency || st.BackendMismatch
	st.ReconcileError = c.reconcileErr

	desired, derr := c.desiredProjection(ctx)
	if derr != nil {
		st.SyncState = SyncUnknown
		st.Mismatch = true
		st.RecoveryRequired = true
		if st.ReconcileError == "" {
			st.ReconcileError = sanitizePolicyError(derr)
		}
		return st, nil
	}
	st.DesiredPolicy = &desired
	if !c.applied {
		st.Mismatch = st.BackendMismatch || st.Emergency || st.ReconcileError != ""
		if st.ReconcileError != "" {
			st.SyncState = SyncUnknown
			st.RecoveryRequired = true
		}
		return st, nil
	}

	appliedEquivalent := st.AppliedPolicy != nil && st.AppliedPolicy.Equal(desired)
	st.DesiredAppliedMismatch = !appliedEquivalent
	if appliedEquivalent && !st.BackendMismatch && !st.Emergency && st.ReconcileError == "" {
		st.Synchronized = true
		st.SyncState = SyncSynchronized
		st.RecoveryRequired = false
		return st, nil
	}
	st.Synchronized = false
	st.Mismatch = true
	st.RecoveryRequired = true
	if appliedEquivalent && st.BackendMismatch {
		st.SyncState = SyncMismatch
		if st.ReconcileError == "" {
			st.ReconcileError = "applied policy backend mismatch"
		}
		return st, nil
	}
	if appliedEquivalent && st.Emergency {
		st.SyncState = SyncMismatch
		if st.ReconcileError == "" {
			st.ReconcileError = "POLICY_EMERGENCY: explicit recovery required"
		}
		return st, nil
	}
	if appliedEquivalent {
		st.SyncState = SyncUnknown
		return st, nil
	}
	st.SyncState = SyncMismatch
	if st.ReconcileError == "" {
		st.ReconcileError = "desired policy differs from applied policy"
	}
	return st, nil
}

func (c *Coordinator) desiredProjection(ctx context.Context) (PolicyProjection, error) {
	if c.alwaysDirect == nil {
		return PolicyProjection{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.desired", "device state resolver is not configured")
	}
	macs, err := c.alwaysDirect(ctx)
	if err != nil {
		return PolicyProjection{}, vmerrors.Wrap(vmerrors.CodeCapability, "policy.desired", err)
	}
	var udp []PortRange
	if c.udpAllowlist != nil {
		udp, err = c.udpAllowlist(ctx)
		if err != nil {
			return PolicyProjection{}, vmerrors.Wrap(vmerrors.CodeCapability, "policy.desired", err)
		}
	}
	return ProjectionFor(macs, udp), nil
}

func sanitizePolicyError(err error) string {
	if err == nil {
		return ""
	}
	msg := strings.Join(strings.Fields(err.Error()), " ")
	if len(msg) > 512 {
		msg = msg[:512]
	}
	return msg
}

// RecordReconcileError stores the latest unresolved desired/applied
// reconciliation failure for status diagnostics. It does not change the
// applied policy or reapply anything.
func (c *Coordinator) RecordReconcileError(err error) {
	if err == nil {
		return
	}
	c.mu.Lock()
	c.reconcileErr = sanitizePolicyError(err)
	c.mu.Unlock()
}

// ClearReconcileError clears the process-local reconciliation diagnostic only
// after a caller has verified desired/applied consistency. It changes no
// kernel state.
func (c *Coordinator) ClearReconcileError() {
	c.mu.Lock()
	c.reconcileErr = ""
	c.mu.Unlock()
}

// Recover performs explicit recovery of Policy Manager state. Unlike Remove,
// which is a no-op for a coordinator that never applied interception, Recover
// asks the backend to remove only positively owned project resources and then
// clears process-local state. It is an administrative action and never creates
// a DIRECT fallback or changes traffic behavior by itself.
func (c *Coordinator) Recover(ctx context.Context) error {
	return c.recoverResidual(ctx)
}

// RecoverPolicy is an alias for Recover.
func (c *Coordinator) RecoverPolicy(ctx context.Context) error {
	return c.recoverResidual(ctx)
}

// RecoverResidual is an alias for Recover.
func (c *Coordinator) RecoverResidual(ctx context.Context) error {
	return c.recoverResidual(ctx)
}

// RemoveResidual is an alias for Recover.
func (c *Coordinator) RemoveResidual(ctx context.Context) error {
	return c.recoverResidual(ctx)
}

// CleanupResidual is an alias for Recover.
func (c *Coordinator) CleanupResidual(ctx context.Context) error {
	return c.recoverResidual(ctx)
}

func (c *Coordinator) recoverResidual(ctx context.Context) error {
	if c.backend == nil {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.recover", "policy backend is not configured")
	}
	// Recovery is an administrative operation. It must never remove an active
	// policy from this coordinator instance.
	if c.Applied() {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.recover", "active policy is present; recovery is refused")
	}
	// Persisted VPN intent is authoritative. A missing or unreadable resolver,
	// or enabled intent, means the request may remove a legitimate active
	// policy, so backend removal is refused before any side effect.
	if c.intentEnabled == nil {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.recover", "persisted VPN intent resolver is not configured")
	}
	enabled, err := c.intentEnabled(ctx)
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeCapability, "policy.recover", err)
	}
	if enabled {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.recover", "VPN intent is enabled; recovery is refused")
	}
	// Use the same mutation boundary as every other policy mutation so
	// recovery cannot interleave with an active transaction, device/UDP
	// mutation or concurrent Reapply.
	unlock, lockErr := c.BeginMutation()
	if lockErr != nil {
		return lockErr
	}
	defer unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.txnActive {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.recover", "policy transaction is active; recovery is refused")
	}
	if c.applied {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.recover", "active policy is present; recovery is refused")
	}
	if err := c.backend.Remove(ctx); err != nil {
		return err
	}
	c.applied = false
	c.mode = ""
	c.reason = ""
	c.engineDownDone = false
	c.engineDownErr = nil
	c.failClosedActive = false
	c.reconcileErr = ""
	return nil
}

// Applied reports whether this coordinator instance applied interception and
// has not removed it. It is a process-local fact, not proof of kernel state.
func (c *Coordinator) Applied() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.applied
}

// EngineDownOutcome reports the verified effective policy after an unexpected
// Xray exit. Verified is true only when the stated generation was confirmed by
// the Policy Manager; errors are returned separately and never imply DIRECT.
type EngineDownOutcome struct {
	Mode       Mode
	Generation uint64
	Reason     string
	Verified   bool
	FailClosed bool
}

// HandleUnexpectedExit performs the explicit engine-down policy transition
// after the Xray Manager has revoked readiness and detected an unexpected
// child termination. It is serialized with Apply and Remove. A manual stop is
// not an exit callback; a late callback for an older process is ignored when a
// newer owned Xray process is running. Duplicate callbacks for an already
// active DIRECT fallback verify the same generation and never create another.
func (c *Coordinator) HandleUnexpectedExit(ctx context.Context, exitedPID int) (EngineDownOutcome, error) {
	if c.backend == nil {
		return EngineDownOutcome{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.engine_down", "policy backend is not configured")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.txnActive {
		return EngineDownOutcome{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.engine_down", "policy transaction is active; automatic fallback is refused")
	}

	if !c.applied {
		// No active policy exists; this is not an active VPN transition and
		// no DIRECT policy may be created from an inactive instance.
		return EngineDownOutcome{}, nil
	}
	if c.procPID != nil {
		pid, err := c.procPID(ctx)
		if err != nil {
			return EngineDownOutcome{}, vmerrors.Wrap(vmerrors.CodeInternal, "policy.engine_down", err)
		}
		if pid > 0 && pid != exitedPID {
			// A newer Xray process is already active. The old exit callback
			// must not overwrite its generation.
			return EngineDownOutcome{Mode: c.mode, Generation: c.generation, Verified: true}, nil
		}
	}

	if c.mode == ModeDirect {
		applied, err := c.backend.VerifyApplied(ctx)
		if err != nil {
			return EngineDownOutcome{}, err
		}
		c.reason = applied.Plan.Desired.Reason
		return EngineDownOutcome{Mode: ModeDirect, Generation: applied.Generation, Reason: applied.Plan.Desired.Reason, Verified: true}, nil
	}
	if c.engineDownDone {
		if c.engineDownErr != nil {
			return EngineDownOutcome{}, c.engineDownErr
		}
		if c.failClosedActive {
			return EngineDownOutcome{Mode: ModeCapture, Generation: c.generation, Reason: xrayFailClosedReason, Verified: true, FailClosed: true}, nil
		}
	}
	c.engineDownDone = true
	fail := func(err error) (EngineDownOutcome, error) {
		c.engineDownErr = err
		return EngineDownOutcome{}, err
	}

	if c.directOnFail == nil {
		return fail(vmerrors.New(vmerrors.CodeInvalidState, "policy.engine_down",
			"effective direct_on_failure value is unavailable; DIRECT fallback refused"))
	}
	allowDirect, err := c.directOnFail(ctx)
	if err != nil {
		return fail(vmerrors.New(vmerrors.CodeCapability, "policy.engine_down",
			"direct_on_failure could not be read; DIRECT fallback refused and protective policy preserved: "+err.Error()))
	}

	if !allowDirect {
		applied, err := c.backend.VerifyApplied(ctx)
		if err != nil {
			return fail(err)
		}
		c.failClosedActive = true
		return EngineDownOutcome{
			Mode:       ModeCapture,
			Generation: applied.Generation,
			Reason:     xrayFailClosedReason,
			Verified:   true,
			FailClosed: true,
		}, nil
	}

	if c.alwaysDirect == nil {
		return fail(vmerrors.New(vmerrors.CodeInvalidState, "policy.engine_down",
			"device state resolver is not configured; DIRECT fallback refused"))
	}
	macs, err := c.alwaysDirect(ctx)
	if err != nil {
		return fail(vmerrors.New(vmerrors.CodeCapability, "policy.engine_down",
			"device desired state is unavailable; DIRECT fallback refused and protective policy preserved: "+err.Error()))
	}
	var udp []PortRange
	if c.udpAllowlist != nil {
		udp, err = c.udpAllowlist(ctx)
		if err != nil {
			return fail(vmerrors.New(vmerrors.CodeCapability, "policy.engine_down",
				"UDP allowlist is unavailable; DIRECT fallback refused and protective policy preserved: "+err.Error()))
		}
	}
	next := c.generation + 1
	if next == 0 {
		next = 1
	}
	desired := Desired{
		Mode:         ModeDirect,
		Generation:   next,
		Reason:       xrayDirectFallbackReason,
		AlwaysDirect: macs,
		UDPPorts:     append([]PortRange(nil), udp...),
		TProxyPort:   c.port,
		Ingress:      DefaultIngress,
	}
	plan, err := c.backend.Stage(ctx, desired)
	if err != nil {
		return fail(err)
	}
	c.generation = next
	applied, err := c.backend.Apply(ctx, plan)
	if err != nil {
		return fail(err)
	}
	c.mode = ModeDirect
	c.reason = applied.Plan.Desired.Reason
	return EngineDownOutcome{
		Mode:       ModeDirect,
		Generation: applied.Generation,
		Reason:     applied.Plan.Desired.Reason,
		Verified:   true,
	}, nil
}

const (
	xrayDirectFallbackReason    = "ENGINE_DOWN_DIRECT_FALLBACK"
	xrayFailClosedReason        = "ENGINE_DOWN_FAIL_CLOSED"
	startupDirectFallbackReason = "STARTUP_DIRECT_FALLBACK"
	startupFailClosedReason     = "STARTUP_FAIL_CLOSED"
	manualStopDirectReason      = "MANUAL_STOP_DIRECT_FALLBACK"
	manualStopFailClosedReason  = "MANUAL_STOP_FAIL_CLOSED"
)

func (c *Coordinator) waitForReadiness(ctx context.Context) error {
	if c.listener == nil {
		return vmerrors.New(vmerrors.CodeTProxyUnavailable, "policy.listener",
			"no approved TPROXY listener readiness checker is configured")
	}
	deadline := c.now().Add(c.waitTimeout)
	last := "TPROXY listener readiness was not reported"
	for {
		if err := ctx.Err(); err != nil {
			return vmerrors.Wrap(vmerrors.CodeTimeout, "policy.listener", err)
		}
		requestedAt := c.now()
		snap, err := c.listener.TProxyReadiness(ctx, c.port)
		if err != nil {
			last = "TPROXY listener readiness check failed: " + err.Error()
		} else if verr := validateListenerReadiness(snap, c.port, requestedAt, c.now()); verr != nil {
			last = verr.Error()
		} else {
			return nil
		}
		if !c.now().Before(deadline) {
			return vmerrors.New(vmerrors.CodeTProxyUnavailable, "policy.listener",
				fmt.Sprintf("TPROXY listener on port %d is not ready: %s", c.port, last))
		}
		timer := time.NewTimer(c.waitInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return vmerrors.Wrap(vmerrors.CodeTimeout, "policy.listener", ctx.Err())
		case <-timer.C:
		}
	}
}
