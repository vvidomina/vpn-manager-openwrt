package policy

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestTask211RecoveryRefusesWithoutBackendSideEffects(t *testing.T) {
	ctx := context.Background()

	t.Run("nil intent resolver", func(t *testing.T) {
		b, r, _, _ := newTestBackend(t)
		c := NewCoordinator(CoordinatorOptions{
			Backend:      b,
			TProxyPort:   18081,
			AlwaysDirect: func(context.Context) ([]string, error) { return nil, nil },
		})
		err := c.Recover(ctx)
		if err == nil {
			t.Fatal("expected error")
		}
		if got := r.countCalls("nft", "delete table", "inet", "vpnmanager"); got != 0 {
			t.Fatalf("backend removal calls = %d, want 0", got)
		}
	})

	t.Run("intent resolver error", func(t *testing.T) {
		b, r, _, _ := newTestBackend(t)
		resolverErr := errors.New("intent boom")
		c := NewCoordinator(CoordinatorOptions{
			Backend:       b,
			TProxyPort:    18081,
			AlwaysDirect:  func(context.Context) ([]string, error) { return nil, nil },
			IntentEnabled: func(context.Context) (bool, error) { return false, resolverErr },
		})
		err := c.Recover(ctx)
		if err == nil || !strings.Contains(err.Error(), "intent boom") {
			t.Fatalf("expected resolver error, got %v", err)
		}
		if got := r.countCalls("nft", "delete table", "inet", "vpnmanager"); got != 0 {
			t.Fatalf("backend removal calls = %d, want 0", got)
		}
	})

	t.Run("intent enabled", func(t *testing.T) {
		b, r, _, _ := newTestBackend(t)
		c := NewCoordinator(CoordinatorOptions{
			Backend:       b,
			TProxyPort:    18081,
			AlwaysDirect:  func(context.Context) ([]string, error) { return nil, nil },
			IntentEnabled: func(context.Context) (bool, error) { return true, nil },
		})
		err := c.Recover(ctx)
		if err == nil {
			t.Fatal("expected refusal")
		}
		if got := r.countCalls("nft", "delete table", "inet", "vpnmanager"); got != 0 {
			t.Fatalf("backend removal calls = %d, want 0", got)
		}
	})

	t.Run("active policy", func(t *testing.T) {
		b, r, _, _ := newTestBackend(t)
		c := NewCoordinator(CoordinatorOptions{
			Backend:       b,
			TProxyPort:    18081,
			AlwaysDirect:  func(context.Context) ([]string, error) { return nil, nil },
			IntentEnabled: func(context.Context) (bool, error) { return false, nil },
		})
		c.applied = true
		err := c.Recover(ctx)
		if err == nil {
			t.Fatal("expected refusal")
		}
		if got := r.countCalls("nft", "delete table", "inet", "vpnmanager"); got != 0 {
			t.Fatalf("backend removal calls = %d, want 0", got)
		}
	})
}

func TestTask211RecoveryRetriesAfterFailure(t *testing.T) {
	ctx := context.Background()
	b, r, _, l := newTestBackend(t)
	l.ready = true
	c := NewCoordinator(CoordinatorOptions{
		Backend:       b,
		Listener:      l,
		TProxyPort:    18081,
		AlwaysDirect:  func(context.Context) ([]string, error) { return []string{"aa:bb:cc:dd:ee:ff"}, nil },
		IntentEnabled: func(context.Context) (bool, error) { return false, nil },
	})
	// Create an owned residual table without marking this coordinator instance
	// as having applied it.
	plan := stageTestPlan(t, b, r, testDesired(7))
	applyTestPlan(t, b, r, plan)
	c.applied = false

	r.failNftDelete = true
	err := c.Recover(ctx)
	if err == nil {
		t.Fatal("expected first recovery failure")
	}
	if got := r.countCalls("nft", "delete table", "inet", "vpnmanager"); got != 1 {
		t.Fatalf("first recovery removal calls = %d, want 1", got)
	}

	r.failNftDelete = false
	if err := c.Recover(ctx); err != nil {
		t.Fatalf("retry recovery: %v", err)
	}
	if got := r.countCalls("nft", "delete table", "inet", "vpnmanager"); got != 2 {
		t.Fatalf("retry removal calls = %d, want 2", got)
	}
	if c.Applied() {
		t.Fatal("process-local applied state must be cleared after successful recovery")
	}
}

func TestTask211RecoveryStateMatrix(t *testing.T) {
	ctx := context.Background()

	t.Run("fresh coordinator removes owned residual state", func(t *testing.T) {
		b, r, _, l := newTestBackend(t)
		l.ready = true
		plan := stageTestPlan(t, b, r, testDesired(11))
		applyTestPlan(t, b, r, plan)

		// Simulate a new daemon process: the kernel table remains owned, but
		// neither the new coordinator nor the backend instance retains an
		// applied or emergency record.
		b.mu.Lock()
		b.applied = nil
		b.appliedGenerations = make(map[uint64]*appliedRecord)
		b.staged = nil
		b.emergency = nil
		b.mu.Unlock()

		c := NewCoordinator(CoordinatorOptions{
			Backend:       b,
			Listener:      l,
			TProxyPort:    18081,
			AlwaysDirect:  func(context.Context) ([]string, error) { return []string{"aa:bb:cc:dd:ee:ff"}, nil },
			IntentEnabled: func(context.Context) (bool, error) { return false, nil },
		})
		if c.Applied() {
			t.Fatal("fresh coordinator must not claim an applied policy")
		}
		if err := c.Recover(ctx); err != nil {
			t.Fatalf("recovery of owned residual state: %v", err)
		}
		if got := r.countCalls("nft", "delete table", "inet", "vpnmanager"); got != 1 {
			t.Fatalf("backend removal calls = %d, want 1", got)
		}
		if c.Applied() {
			t.Fatal("process-local applied state must remain cleared")
		}
	})

	t.Run("unowned residual routing state is refused", func(t *testing.T) {
		b, r, _, l := newTestBackend(t)
		l.ready = true
		plan := stageTestPlan(t, b, r, testDesired(12))
		applyTestPlan(t, b, r, plan)

		// Remove ownership of the table while leaving exact project routing
		// resources behind. This is the ambiguous case that must not be
		// cleaned up automatically.
		r.setOwnEntries(nil)
		b.mu.Lock()
		b.applied = nil
		b.appliedGenerations = make(map[uint64]*appliedRecord)
		b.staged = nil
		b.emergency = nil
		b.mu.Unlock()

		c := NewCoordinator(CoordinatorOptions{
			Backend:       b,
			Listener:      l,
			TProxyPort:    18081,
			AlwaysDirect:  func(context.Context) ([]string, error) { return []string{"aa:bb:cc:dd:ee:ff"}, nil },
			IntentEnabled: func(context.Context) (bool, error) { return false, nil },
		})
		err := c.Recover(ctx)
		if err == nil {
			t.Fatal("expected refusal for ambiguous residual state")
		}
		if got := r.countCalls("nft", "delete table", "inet", "vpnmanager"); got != 0 {
			t.Fatalf("backend removal calls = %d, want 0", got)
		}
	})

	t.Run("foreign-owned table is refused", func(t *testing.T) {
		b, r, _, _ := newTestBackend(t)
		r.setOwnTableForeign()
		b.mu.Lock()
		b.applied = nil
		b.appliedGenerations = make(map[uint64]*appliedRecord)
		b.staged = nil
		b.emergency = nil
		b.mu.Unlock()

		c := NewCoordinator(CoordinatorOptions{
			Backend:       b,
			TProxyPort:    18081,
			AlwaysDirect:  func(context.Context) ([]string, error) { return nil, nil },
			IntentEnabled: func(context.Context) (bool, error) { return false, nil },
		})
		err := c.Recover(ctx)
		if err == nil {
			t.Fatal("expected refusal for foreign-owned table")
		}
		if got := r.countCalls("nft", "delete table", "inet", "vpnmanager"); got != 0 {
			t.Fatalf("backend removal calls = %d, want 0", got)
		}
	})
}
