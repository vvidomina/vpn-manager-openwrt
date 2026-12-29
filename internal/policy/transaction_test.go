package policy

import (
	"context"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func newTransactionCoordinator(t *testing.T) (*Coordinator, *Backend, *fakeListener) {
	t.Helper()
	b, _, _, l := newTestBackend(t)
	l.ready = true
	c := NewCoordinator(CoordinatorOptions{
		Backend:         b,
		Listener:        l,
		TProxyPort:      18082,
		AlwaysDirect:    func(context.Context) ([]string, error) { return []string{"aa:bb:cc:dd:ee:ff"}, nil },
		WaitTimeout:     100 * time.Millisecond,
		WaitInterval:    time.Millisecond,
		ProcessRunning:  func(context.Context) (bool, error) { return true, nil },
		IntentEnabled:   func(context.Context) (bool, error) { return true, nil },
		DirectOnFailure: func(context.Context) (bool, error) { return false, nil },
	})
	return c, b, l
}

func TestCoordinatorTransactionStageApplyVerifyCommitAndRestorePrevious(t *testing.T) {
	ctx := context.Background()
	c, b, _ := newTransactionCoordinator(t)
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	prev, ok := c.CurrentApplied(ctx)
	if !ok {
		t.Fatal("previous applied generation is not available")
	}
	macs := []string{"aa:bb:cc:dd:ee:ff"}
	udp := []PortRange{{From: 6000, To: 6005}}
	plan, err := c.StageTransaction(ctx, udp)
	if err != nil {
		t.Fatalf("StageTransaction: %v", err)
	}
	if _, err := c.StageTransaction(ctx, udp); vmerrors.CodeOf(err) != vmerrors.CodeInvalidState {
		t.Fatalf("second concurrent stage error = %v", err)
	}
	if err := c.Disable(ctx); vmerrors.CodeOf(err) != vmerrors.CodeInvalidState {
		t.Fatalf("competing policy mutation during transaction error = %v", err)
	}
	if _, err := c.ApplyTransaction(ctx, plan); err != nil {
		t.Fatalf("ApplyTransaction: %v", err)
	}
	st, err := c.VerifyTransaction(ctx, plan.Generation, macs, udp)
	if err != nil || !st.Synchronized || st.Generation != plan.Generation {
		t.Fatalf("VerifyTransaction = %+v, %v", st, err)
	}
	if _, err := c.VerifyTransaction(ctx, plan.Generation+1, macs, udp); err == nil {
		t.Fatal("wrong policy generation must not verify")
	}
	if _, err := c.VerifyTransaction(ctx, plan.Generation, macs, []PortRange{{From: 6006, To: 6006}}); err == nil {
		t.Fatal("wrong policy projection must not verify")
	}
	if err := c.RollbackTransaction(ctx, &prev); err != nil {
		t.Fatalf("RollbackTransaction: %v", err)
	}
	if _, err := b.VerifyApplied(ctx); err != nil {
		t.Fatalf("previous generation was not restored: %v", err)
	}
	if err := c.Disable(ctx); err != nil {
		t.Fatalf("guard must be released after rollback: %v", err)
	}

	// Commit releases the guard and keeps the transaction generation applied.
	c2, _, _ := newTransactionCoordinator(t)
	if err := c2.Start(ctx); err != nil {
		t.Fatalf("Start 2: %v", err)
	}
	plan, err = c2.StageTransaction(ctx, udp)
	if err != nil {
		t.Fatalf("StageTransaction 2: %v", err)
	}
	if _, err := c2.ApplyTransaction(ctx, plan); err != nil {
		t.Fatalf("ApplyTransaction 2: %v", err)
	}
	if err := c2.CommitTransaction(ctx); err != nil {
		t.Fatalf("CommitTransaction: %v", err)
	}
	if _, err := c2.VerifyTransaction(ctx, plan.Generation, macs, udp); err != nil {
		t.Fatalf("Verify after commit: %v", err)
	}
	if err := c2.Disable(ctx); err != nil {
		t.Fatalf("guard must be released after commit: %v", err)
	}
}

func TestCoordinatorTransactionFirstActivationRollbackRemovesOwnedPolicy(t *testing.T) {
	ctx := context.Background()
	c, b, _ := newTransactionCoordinator(t)
	plan, err := c.StageTransaction(ctx, nil)
	if err != nil {
		t.Fatalf("StageTransaction: %v", err)
	}
	if _, err := c.ApplyTransaction(ctx, plan); err != nil {
		t.Fatalf("ApplyTransaction: %v", err)
	}
	if err := c.RollbackTransaction(ctx, nil); err != nil {
		t.Fatalf("RollbackTransaction first activation: %v", err)
	}
	if _, ok := b.CurrentApplied(); ok {
		t.Fatal("first-activation rollback left an applied transaction policy")
	}
	if c.Applied() {
		t.Fatal("coordinator still reports applied after first-activation rollback")
	}
}

// ---- Task 224 serialization boundary tests -------------------------------

func TestCoordinatorBeginTransactionLeaseExcludesMutationsUntilRollbackOrCommit(t *testing.T) {
	ctx := context.Background()
	c, b, _ := newTransactionCoordinator(t)
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	// Establish an applied generation so BeginTransaction captures a previous
	// generation for rollback.
	plan, err := c.StageTransaction(ctx, []PortRange{{From: 6000, To: 6005}})
	if err != nil {
		t.Fatalf("StageTransaction: %v", err)
	}
	if _, err := c.ApplyTransaction(ctx, plan); err != nil {
		t.Fatalf("ApplyTransaction: %v", err)
	}
	if err := c.CommitTransaction(ctx); err != nil {
		t.Fatalf("CommitTransaction: %v", err)
	}

	prev, hasPrev, err := c.BeginTransaction(ctx)
	if err != nil || !hasPrev {
		t.Fatalf("BeginTransaction = %+v hasPrev=%t err=%v", prev, hasPrev, err)
	}
	if bapplied, ok := b.CurrentApplied(); !ok || bapplied.Generation != prev.Generation {
		t.Fatalf("BeginTransaction did not capture current applied generation: %+v/%t prev=%+v", bapplied, ok, prev)
	}
	// Competing device/UDP mutation must be refused without waiting or
	// changing any kernel state while the transaction lease is held.
	if unlock, err := c.BeginMutation(); err == nil {
		unlock()
		t.Fatal("BeginMutation succeeded while transaction lease was held")
	} else if vmerrors.CodeOf(err) != vmerrors.CodeInvalidState {
		t.Fatalf("BeginMutation error = %v", err)
	}
	if got, _ := b.CurrentApplied(); got.Generation != prev.Generation {
		t.Fatal("refused mutation changed applied generation")
	}
	// Stage/Apply/Rollback restores the captured previous generation and
	// releases the lease.
	plan2, err := c.StageTransaction(ctx, []PortRange{{From: 7000, To: 7001}})
	if err != nil {
		t.Fatalf("StageTransaction under lease: %v", err)
	}
	if _, err := c.ApplyTransaction(ctx, plan2); err != nil {
		t.Fatalf("ApplyTransaction under lease: %v", err)
	}
	if err := c.RollbackTransaction(ctx, &prev); err != nil {
		t.Fatalf("RollbackTransaction: %v", err)
	}
	if got, ok := b.CurrentApplied(); !ok || got.Generation != prev.Generation {
		t.Fatalf("rollback did not restore previous generation: %+v/%t prev=%+v", got, ok, prev)
	}
	unlock, err := c.BeginMutation()
	if err != nil {
		t.Fatalf("mutation boundary not released after rollback: %v", err)
	}
	unlock()
	// Abort releases an unused lease as well.
	if _, _, err := c.BeginTransaction(ctx); err != nil {
		t.Fatalf("BeginTransaction after rollback: %v", err)
	}
	if err := c.AbortTransaction(ctx); err != nil {
		t.Fatalf("AbortTransaction: %v", err)
	}
	unlock, err = c.BeginMutation()
	if err != nil {
		t.Fatalf("mutation boundary not released after abort: %v", err)
	}
	unlock()
}

func TestCoordinatorBeginTransactionRefusesWhileMutationInProgress(t *testing.T) {
	ctx := context.Background()
	c, b, _ := newTransactionCoordinator(t)
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	baseline, hadBaseline := b.CurrentApplied()
	unlock, err := c.BeginMutation()
	if err != nil {
		t.Fatalf("BeginMutation: %v", err)
	}
	type result struct {
		prev    Applied
		hasPrev bool
		err     error
	}
	done := make(chan result, 1)
	go func() {
		prev, has, err := c.BeginTransaction(ctx)
		done <- result{prev, has, err}
	}()
	var res result
	select {
	case res = <-done:
	case <-time.After(2 * time.Second):
		unlock()
		t.Fatal("BeginTransaction blocked instead of refusing during an in-progress mutation")
	}
	if vmerrors.CodeOf(res.err) != vmerrors.CodeInvalidState {
		unlock()
		t.Fatalf("BeginTransaction error = %v, want VM_ERR_INVALID_STATE", res.err)
	}
	if got, applied := b.CurrentApplied(); applied != hadBaseline || (applied && got.Generation != baseline.Generation) {
		unlock()
		t.Fatalf("refused BeginTransaction changed applied policy: got=%+v/%t baseline=%+v/%t", got, applied, baseline, hadBaseline)
	}
	unlock()
	prev, has, err := c.BeginTransaction(ctx)
	if err != nil || has != hadBaseline || (has && prev.Generation != baseline.Generation) {
		t.Fatalf("BeginTransaction after mutation release = %+v/%t err=%v, baseline=%+v/%t", prev, has, err, baseline, hadBaseline)
	}
	if err := c.AbortTransaction(ctx); err != nil {
		t.Fatalf("AbortTransaction: %v", err)
	}
}

func TestCoordinatorRollbackFailureStillReleasesMutationBoundary(t *testing.T) {
	ctx := context.Background()
	c, b, _ := newTransactionCoordinator(t)
	f, ok := b.runner.(*fakeRunner)
	if !ok {
		t.Fatal("test backend runner is not fakeRunner")
	}
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	plan, err := c.StageTransaction(ctx, []PortRange{{From: 6000, To: 6005}})
	if err != nil {
		t.Fatalf("StageTransaction: %v", err)
	}
	if _, err := c.ApplyTransaction(ctx, plan); err != nil {
		t.Fatalf("ApplyTransaction: %v", err)
	}
	if err := c.CommitTransaction(ctx); err != nil {
		t.Fatalf("CommitTransaction: %v", err)
	}
	prev, hasPrev, err := c.BeginTransaction(ctx)
	if err != nil || !hasPrev {
		t.Fatalf("BeginTransaction: %+v/%t %v", prev, hasPrev, err)
	}
	plan2, err := c.StageTransaction(ctx, []PortRange{{From: 7000, To: 7001}})
	if err != nil {
		t.Fatalf("StageTransaction 2: %v", err)
	}
	if _, err := c.ApplyTransaction(ctx, plan2); err != nil {
		t.Fatalf("ApplyTransaction 2: %v", err)
	}
	f.failNftApply = true
	err = c.RollbackTransaction(ctx, &prev)
	f.failNftApply = false
	if err == nil {
		t.Fatal("injected rollback failure was not reported")
	}
	// Even when rollback fails, the transaction guard must be released so the
	// administrator can perform explicit recovery or another mutation.
	unlock, lockErr := c.BeginMutation()
	if lockErr != nil {
		t.Fatalf("mutation boundary not released after failed rollback: %v", lockErr)
	}
	unlock()
}

func TestCoordinatorCancelledTransactionAndRollbackReleasesBoundary(t *testing.T) {
	ctx := context.Background()
	c, b, _ := newTransactionCoordinator(t)
	f := b.runner.(*fakeRunner)
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	plan, err := c.StageTransaction(ctx, []PortRange{{From: 6000, To: 6005}})
	if err != nil {
		t.Fatalf("StageTransaction: %v", err)
	}
	if _, err := c.ApplyTransaction(ctx, plan); err != nil {
		t.Fatalf("ApplyTransaction: %v", err)
	}
	if err := c.CommitTransaction(ctx); err != nil {
		t.Fatalf("CommitTransaction: %v", err)
	}
	prev, hasPrev, err := c.BeginTransaction(ctx)
	if err != nil || !hasPrev {
		t.Fatalf("BeginTransaction: %+v/%t %v", prev, hasPrev, err)
	}
	plan2, err := c.StageTransaction(ctx, []PortRange{{From: 7000, To: 7001}})
	if err != nil {
		t.Fatalf("StageTransaction 2: %v", err)
	}
	// Inject an apply failure (P4/P5 boundary) and verify rollback restores
	// the previous generation and releases the lease.
	f.failNftApply = true
	_, applyErr := c.ApplyTransaction(ctx, plan2)
	f.failNftApply = false
	if applyErr == nil {
		t.Fatal("injected apply failure was not reported")
	}
	if err := c.RollbackTransaction(ctx, &prev); err != nil {
		t.Fatalf("RollbackTransaction after failed apply: %v", err)
	}
	if got, ok := b.CurrentApplied(); !ok || got.Generation != prev.Generation {
		t.Fatalf("previous generation not restored after failed apply: %+v/%t prev=%+v", got, ok, prev)
	}
	unlock, err := c.BeginMutation()
	if err != nil {
		t.Fatalf("mutation boundary not released after failed apply rollback: %v", err)
	}
	unlock()
	// Canceled context on a new transaction stage/apply path must not leave
	// the lease held after explicit abort.
	if _, _, err := c.BeginTransaction(ctx); err != nil {
		t.Fatalf("BeginTransaction after rollback: %v", err)
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := c.StageTransaction(cctx, nil); err == nil {
		// Staging may be synchronous; any result is valid as long as abort
		// below releases the boundary.
		_ = err
	}
	if err := c.AbortTransaction(ctx); err != nil {
		t.Fatalf("AbortTransaction after cancelled context: %v", err)
	}
	unlock, err = c.BeginMutation()
	if err != nil {
		t.Fatalf("mutation boundary not released after cancellation abort: %v", err)
	}
	unlock()
}

func TestCoordinatorRecoverUsesMutationBoundaryAndRefusesActiveTransaction(t *testing.T) {
	ctx := context.Background()
	b, _, _, l := newTestBackend(t)
	l.ready = true
	c := NewCoordinator(CoordinatorOptions{
		Backend:         b,
		Listener:        l,
		TProxyPort:      18082,
		AlwaysDirect:    func(context.Context) ([]string, error) { return nil, nil },
		WaitTimeout:     100 * time.Millisecond,
		WaitInterval:    time.Millisecond,
		ProcessRunning:  func(context.Context) (bool, error) { return false, nil },
		IntentEnabled:   func(context.Context) (bool, error) { return false, nil },
		DirectOnFailure: func(context.Context) (bool, error) { return false, nil },
	})
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if _, _, err := c.BeginTransaction(ctx); err != nil {
		t.Fatalf("BeginTransaction: %v", err)
	}
	if err := c.Recover(ctx); vmerrors.CodeOf(err) != vmerrors.CodeInvalidState {
		t.Fatalf("Recover during transaction error = %v, want VM_ERR_INVALID_STATE", err)
	}
	if err := c.AbortTransaction(ctx); err != nil {
		t.Fatalf("AbortTransaction: %v", err)
	}
	if err := c.Recover(ctx); err != nil {
		t.Fatalf("Recover after abort: %v", err)
	}
}
