package policy

import (
	"context"
	"fmt"
	"sync"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

const transactionApplyReason = "TRANSACTION_APPLY"

// CurrentApplied returns the last policy generation applied and verified by
// this coordinator instance. It is process-local evidence used by the
// Transaction Manager to capture the rollback target; it never invents state.
func (c *Coordinator) CurrentApplied(ctx context.Context) (Applied, bool) {
	if c == nil || c.backend == nil {
		return Applied{}, false
	}
	c.mu.Lock()
	applied := c.applied
	c.mu.Unlock()
	if !applied {
		return Applied{}, false
	}
	rec, ok := c.backend.CurrentApplied()
	if !ok {
		return Applied{}, false
	}
	return rec, true
}

// CurrentApplied returns the backend's authoritative last applied record.
func (b *Backend) CurrentApplied() (Applied, bool) {
	if b == nil {
		return Applied{}, false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.applied == nil {
		return Applied{}, false
	}
	return b.applied.applied, true
}

// BeginMutation acquires the coordinator-owned policy mutation boundary. It
// serializes non-transaction policy-affecting operations (device mode/delete,
// UDP allowlist save, Enable/Disable) with a transaction lease. While a
// transaction holds the boundary, BeginMutation refuses before the caller
// persists desired state or changes kernel/Xray state.
func (c *Coordinator) BeginMutation() (func(), error) {
	if c == nil || c.backend == nil {
		return nil, vmerrors.New(vmerrors.CodeInvalidState, "policy.mutation", "policy backend is not configured")
	}
	c.mutationMu.Lock()
	c.mu.Lock()
	if c.txnActive {
		c.mu.Unlock()
		c.mutationMu.Unlock()
		return nil, vmerrors.New(vmerrors.CodeInvalidState, "policy.mutation",
			"policy transaction is active; mutation refused before any change")
	}
	c.mutating = true
	c.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			c.mu.Lock()
			c.mutating = false
			c.mu.Unlock()
			c.mutationMu.Unlock()
		})
	}, nil
}

// BeginTransaction atomically captures the previous applied generation and
// acquires the policy transaction guard. From this point until Commit or
// Rollback, no competing mutation can start; if a non-transaction mutation is
// already in progress the transaction refuses before any Xray or kernel change.
func (c *Coordinator) BeginTransaction(ctx context.Context) (Applied, bool, error) {
	if c == nil || c.backend == nil {
		return Applied{}, false, vmerrors.New(vmerrors.CodeInvalidState, "policy.txn_begin", "policy backend is not configured")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.txnActive {
		return Applied{}, false, vmerrors.New(vmerrors.CodeInvalidState, "policy.txn_begin", "another policy transaction is active")
	}
	if c.mutating {
		return Applied{}, false, vmerrors.New(vmerrors.CodeInvalidState, "policy.txn_begin",
			"a policy mutation is in progress; transaction refused before any change")
	}
	if c.applied {
		rec, ok := c.backend.CurrentApplied()
		if !ok {
			return Applied{}, false, vmerrors.New(vmerrors.CodeInvalidState, "policy.txn_begin",
				"previous applied policy record is unavailable")
		}
		c.txnActive = true
		c.txnApplied = false
		c.txnPlanID = ""
		c.txnPlanGen = 0
		return rec, true, nil
	}
	c.txnActive = true
	c.txnApplied = false
	c.txnPlanID = ""
	c.txnPlanGen = 0
	return Applied{}, false, nil
}

// AbortTransaction releases a transaction guard acquired by BeginTransaction
// when no transaction policy generation was applied. An applied transaction
// must use RollbackTransaction instead.
func (c *Coordinator) AbortTransaction(ctx context.Context) error {
	if c == nil || c.backend == nil {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.txn_abort", "policy backend is not configured")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.txnActive {
		return nil
	}
	if c.txnApplied {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.txn_abort",
			"transaction policy was applied; rollback is required")
	}
	c.txnActive = false
	c.txnApplied = false
	c.txnPlanID = ""
	c.txnPlanGen = 0
	return nil
}

// StageTransaction stages one candidate capture policy generation without
// changing kernel state. It serializes policy mutations until the transaction
// commits or rolls back, so another owner cannot interleave a policy change
// between staging, listener start and activation. A transaction lease from
// BeginTransaction may already be active; only a second staged plan conflicts.
func (c *Coordinator) StageTransaction(ctx context.Context, udp []PortRange) (Plan, error) {
	if c.backend == nil {
		return Plan{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.txn_stage", "policy backend is not configured")
	}
	if c.port < 1 || c.port > 65535 {
		return Plan{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.txn_stage", "transparent listener port is not configured")
	}
	if c.alwaysDirect == nil {
		return Plan{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.txn_stage", "device state resolver is not configured")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.txnPlanID != "" {
		return Plan{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.txn_stage", "another policy transaction is active")
	}
	macs, err := c.alwaysDirect(ctx)
	if err != nil {
		return Plan{}, vmerrors.New(vmerrors.CodeCapability, "policy.txn_stage",
			"device desired state is unavailable; policy staging refused: "+err.Error())
	}
	next := c.generation + 1
	if next == 0 {
		next = 1
	}
	desired := Desired{
		Mode:         ModeCapture,
		Generation:   next,
		Reason:       transactionApplyReason,
		AlwaysDirect: macs,
		UDPPorts:     CanonicalUDPAllowlist(udp),
		TProxyPort:   c.port,
		Ingress:      DefaultIngress,
	}
	plan, err := c.backend.Stage(ctx, desired)
	if err != nil {
		return Plan{}, err
	}
	c.generation = next
	c.txnActive = true
	c.txnApplied = false
	c.txnPlanID = plan.PlanID
	c.txnPlanGen = plan.Generation
	return plan, nil
}

// ApplyTransaction activates the staged transaction generation after fresh
// listener readiness. The transaction guard remains active through P6 so no
// other policy mutation can alter the verified generation before Commit.
func (c *Coordinator) ApplyTransaction(ctx context.Context, plan Plan) (Applied, error) {
	if c.backend == nil {
		return Applied{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.txn_apply", "policy backend is not configured")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.txnActive || c.txnPlanID == "" || c.txnPlanID != plan.PlanID || c.txnPlanGen != plan.Generation {
		return Applied{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.txn_apply", "policy plan is not the active staged transaction plan")
	}
	if err := c.waitForReadiness(ctx); err != nil {
		return Applied{}, err
	}
	c.txnApplied = true
	applied, err := c.backend.Apply(ctx, plan)
	if err != nil {
		c.reconcileErr = sanitizePolicyError(err)
		return Applied{}, err
	}
	c.applied = true
	c.mode = ModeCapture
	c.reason = transactionApplyReason
	c.engineDownDone = false
	c.engineDownErr = nil
	c.failClosedActive = false
	c.reconcileErr = ""
	return applied, nil
}

// VerifyTransaction checks the authoritative backend state against the
// transaction generation and exact expected policy projection. The check is
// read-only and does not use persisted settings, which may still describe the
// previous confirmed configuration until Commit.
func (c *Coordinator) VerifyTransaction(ctx context.Context, generation uint64, alwaysDirect []string, udp []PortRange) (Status, error) {
	if c.backend == nil {
		return Status{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.txn_verify", "policy backend is not configured")
	}
	c.mu.Lock()
	reconcileErr := c.reconcileErr
	c.mu.Unlock()
	st, err := c.backend.Status(ctx)
	if err != nil {
		return Status{}, err
	}
	st.ReconcileError = reconcileErr
	st.BackendMismatch = st.Mismatch
	expected := ProjectionFor(alwaysDirect, udp)
	st.DesiredPolicy = &expected
	st.Synchronized = false
	st.SyncState = SyncUnknown

	fail := func(reason string) (Status, error) {
		return st, vmerrors.New(vmerrors.CodeValidation, "policy.txn_verify", reason)
	}
	if reconcileErr != "" {
		return fail("policy reconciliation error is present")
	}
	if !st.Present || !st.Owned {
		return fail("transaction policy generation is not present and owned")
	}
	if st.Emergency || st.RecoveryRequired {
		return fail("policy backend reports emergency or recovery-required state")
	}
	if st.Mismatch || st.BackendMismatch {
		return fail("policy backend state does not match the owned transaction generation")
	}
	if st.DesiredAppliedMismatch {
		return fail("policy projection does not match the desired transaction projection")
	}
	if st.Generation != generation || st.ExpectedGeneration != generation {
		return fail(fmt.Sprintf("policy generation mismatch: active=%d expected=%d", st.Generation, st.ExpectedGeneration))
	}
	if st.Mode != ModeCapture {
		return fail("active policy mode is not capture")
	}
	if !st.ListenerReady {
		return fail("TPROXY listener readiness is not confirmed by policy status")
	}
	if st.AppliedPolicy == nil || !st.AppliedPolicy.Equal(expected) {
		return fail("applied policy projection differs from the transaction projection")
	}
	st.Synchronized = true
	st.SyncState = SyncSynchronized
	return st, nil
}

// CommitTransaction releases the transaction guard after the commit point has
// been durably published. It changes no kernel state.
func (c *Coordinator) CommitTransaction(ctx context.Context) error {
	if c == nil || c.backend == nil {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.txn_commit", "policy backend is not configured")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.txnActive || !c.txnApplied || !c.applied {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.txn_commit", "no applied policy transaction is active")
	}
	c.txnActive = false
	c.txnApplied = false
	c.txnPlanID = ""
	c.txnPlanGen = 0
	return nil
}

// RollbackTransaction restores the previous applied generation, or removes the
// transaction-owned policy when the transaction was the first activation. It
// verifies restoration through the backend and reports any failure without
// switching traffic silently to DIRECT.
func (c *Coordinator) RollbackTransaction(ctx context.Context, prev *Applied) error {
	if c == nil || c.backend == nil {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.txn_rollback", "policy backend is not configured")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	appliedByTxn := c.txnApplied
	active := c.txnActive
	c.txnActive = false
	c.txnPlanID = ""
	c.txnPlanGen = 0
	c.txnApplied = false

	if prev == nil {
		if !appliedByTxn {
			return nil
		}
		if err := c.backend.Remove(ctx); err != nil {
			c.reconcileErr = sanitizePolicyError(err)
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

	if !appliedByTxn && !active {
		// Nothing was changed by this transaction. Verify the previous record
		// still describes authoritative state without requiring a listener.
		if _, err := c.backend.VerifyApplied(ctx); err != nil {
			c.reconcileErr = sanitizePolicyError(err)
			return err
		}
		return nil
	}
	if !appliedByTxn {
		// Staging changed no kernel state; confirm the previous record remains
		// authoritative and do not rewrite the kernel.
		if _, err := c.backend.VerifyApplied(ctx); err != nil {
			c.reconcileErr = sanitizePolicyError(err)
			return err
		}
		return nil
	}
	if err := c.backend.Rollback(ctx, *prev); err != nil {
		c.reconcileErr = sanitizePolicyError(err)
		return err
	}
	c.applied = true
	c.mode = prev.Plan.Desired.Mode
	c.reason = prev.Plan.Desired.Reason
	c.engineDownDone = false
	c.engineDownErr = nil
	c.failClosedActive = prev.Plan.Desired.Mode == ModeBlock
	c.reconcileErr = ""
	if prev.Generation > c.generation {
		c.generation = prev.Generation
	}
	return nil
}

func (c *Coordinator) transactionActiveLocked() bool { return c.txnActive }
