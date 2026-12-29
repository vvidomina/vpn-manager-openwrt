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
