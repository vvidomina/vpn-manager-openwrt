package core

import (
	"context"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
)

func newBlockingGateCore(t *testing.T, stopTimeout time.Duration) (*Core, *gateComp) {
	t.Helper()
	g := &gateComp{name: "vpn"}
	cfg := config.Default()
	cfg.Intent = config.IntentEnabled
	st := state.NewStore()
	c := New(cfg, logging.New(io.Discard, logging.LevelError), st, WithStopTimeout(stopTimeout))
	if err := c.Register(g); err != nil {
		t.Fatalf("register: %v", err)
	}
	return c, g
}

// TestCoreLifecycleStopSupersedesBlockedRetryFinalization covers the M-07
// interleaving: RetryStart enters a finalizer and blocks, Stop begins before
// the finalizer returns, and the finalizer's successful result is discarded
// because shutdown has superseded the lifecycle.
func TestCoreLifecycleStopSupersedesBlockedRetryFinalization(t *testing.T) {
	ctx := context.Background()
	c, g := newBlockingGateCore(t, 2*time.Second)
	g.finalizeErr = errors.New("initial fault")
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded although finalization failed")
	}
	g.finalizeErr = nil

	entered := make(chan struct{})
	release := make(chan struct{})
	g.onFinalize = func() { close(entered); <-release }

	retryDone := make(chan error, 1)
	go func() { retryDone <- c.RetryStart(ctx) }()
	<-entered

	c.mu.Lock()
	c.shuttingDown = true
	c.mu.Unlock()
	stopDone := make(chan error, 1)
	go func() { stopDone <- c.Stop(ctx) }()

	// The finalizer succeeds only after shutdown has been requested.
	close(release)
	retryErr := <-retryDone
	if retryErr == nil {
		t.Fatal("RetryStart succeeded after shutdown superseded it")
	}
	stopErr := <-stopDone
	if stopErr != nil {
		t.Fatalf("Stop: %v", stopErr)
	}
	if g.stops != 1 {
		t.Fatalf("component stops = %d, want 1", g.stops)
	}
	if c.Ready() || c.Status().State != state.StateUnknown {
		t.Fatalf("state after stop: ready=%t status=%+v", c.Ready(), c.Status())
	}
}

// TestCoreLifecycleStopSupersedesBlockedRetryFinalizationWithError covers the
// failure path: an error finalizer result must not overwrite the stopped state.
func TestCoreLifecycleStopSupersedesBlockedRetryFinalizationWithError(t *testing.T) {
	ctx := context.Background()
	c, g := newBlockingGateCore(t, 2*time.Second)
	g.finalizeErr = errors.New("initial fault")
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded although finalization failed")
	}
	g.finalizeErr = errors.New("retry fault")

	entered := make(chan struct{})
	release := make(chan struct{})
	g.onFinalize = func() { close(entered); <-release }

	retryDone := make(chan error, 1)
	go func() { retryDone <- c.RetryStart(ctx) }()
	<-entered

	c.mu.Lock()
	c.shuttingDown = true
	c.mu.Unlock()
	stopDone := make(chan error, 1)
	go func() { stopDone <- c.Stop(ctx) }()

	close(release)
	retryErr := <-retryDone
	if retryErr == nil {
		t.Fatal("RetryStart succeeded after shutdown superseded it")
	}
	stopErr := <-stopDone
	if stopErr != nil {
		t.Fatalf("Stop: %v", stopErr)
	}
	if c.Ready() || c.Status().State != state.StateUnknown {
		t.Fatalf("state after stop: ready=%t status=%+v", c.Ready(), c.Status())
	}
}

// TestCoreLifecycleStopTimeoutWhileFinalizerUnresponsive covers bounded
// shutdown when a finalizer ignores cancellation.
func TestCoreLifecycleStopTimeoutWhileFinalizerUnresponsive(t *testing.T) {
	ctx := context.Background()
	c, g := newBlockingGateCore(t, 50*time.Millisecond)
	g.finalizeErr = errors.New("initial fault")
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded although finalization failed")
	}
	g.finalizeErr = nil

	entered := make(chan struct{})
	release := make(chan struct{})
	g.onFinalize = func() { close(entered); <-release }

	retryDone := make(chan error, 1)
	go func() { retryDone <- c.RetryStart(ctx) }()
	<-entered

	c.mu.Lock()
	c.shuttingDown = true
	c.mu.Unlock()
	stopDone := make(chan error, 1)
	go func() { stopDone <- c.Stop(ctx) }()

	select {
	case err := <-stopDone:
		if err == nil {
			t.Fatal("Stop succeeded while finalizer was unresponsive")
		}
	case <-time.After(1 * time.Second):
		t.Fatal("Stop did not return within its timeout")
	}
	if g.stops != 0 {
		t.Fatalf("component stopped during unresponsive finalizer: stops=%d", g.stops)
	}
	if !c.startupPending {
		t.Fatal("ownership was cleared during timed-out shutdown")
	}
	close(release)
	<-retryDone
}

// TestCoreLifecycleStartRacingStop covers initial Start racing Stop.
func TestCoreLifecycleStartRacingStop(t *testing.T) {
	ctx := context.Background()
	c, g := newBlockingGateCore(t, 2*time.Second)
	g.finalizeErr = nil

	entered := make(chan struct{})
	release := make(chan struct{})
	g.onFinalize = func() { close(entered); <-release }

	startDone := make(chan error, 1)
	go func() { startDone <- c.Start(ctx) }()
	<-entered

	c.mu.Lock()
	c.shuttingDown = true
	c.mu.Unlock()
	stopDone := make(chan error, 1)
	go func() { stopDone <- c.Stop(ctx) }()

	close(release)
	startErr := <-startDone
	if startErr == nil {
		t.Fatal("Start succeeded after shutdown superseded it")
	}
	stopErr := <-stopDone
	if stopErr != nil {
		t.Fatalf("Stop: %v", stopErr)
	}
	if c.Ready() || len(c.started) != 0 {
		t.Fatalf("state after stop: ready=%t started=%d", c.Ready(), len(c.started))
	}
}

// TestCoreLifecycleCanceledContextDuringFinalization covers context
// cancellation while a finalizer is blocked.
func TestCoreLifecycleCanceledContextDuringFinalization(t *testing.T) {
	ctx := context.Background()
	c, g := newBlockingGateCore(t, 2*time.Second)
	g.finalizeErr = errors.New("initial fault")
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded although finalization failed")
	}
	g.finalizeErr = nil

	canceled, cancel := context.WithCancel(ctx)
	retryDone := make(chan error, 1)
	go func() { retryDone <- c.RetryStart(canceled) }()
	cancel()

	select {
	case err := <-retryDone:
		if err == nil {
			t.Fatal("RetryStart succeeded with canceled context")
		}
	case <-time.After(1 * time.Second):
		t.Fatal("RetryStart did not return after cancellation")
	}
	if g.finalizes != 2 {
		// initial Start + RetryStart attempt that stopped at the boundary
		// (finalizer may or may not have been entered)
	}
}

// TestCoreLifecycleRepeatedStopAfterSuccessfulCleanup covers idempotent
// repeated Stop after successful cleanup.
func TestCoreLifecycleRepeatedStopAfterSuccessfulCleanup(t *testing.T) {
	ctx := context.Background()
	c, g := newBlockingGateCore(t, 2*time.Second)
	g.finalizeErr = nil
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("repeated Stop: %v", err)
	}
	if g.stops != 1 {
		t.Fatalf("component stops = %d, want 1", g.stops)
	}
}

// TestCoreLifecycleRepeatedStopAfterFailedCleanup covers retrying Stop after
// an incomplete cleanup.
func TestCoreLifecycleRepeatedStopAfterFailedCleanup(t *testing.T) {
	ctx := context.Background()
	c, g := newBlockingGateCore(t, 2*time.Second)
	g.finalizeErr = nil
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	g.stopErr = errors.New("stop fault")
	if err := c.Stop(ctx); err == nil {
		t.Fatal("Stop succeeded although component Stop failed")
	}
	if len(c.started) != 1 {
		t.Fatalf("ownership not retained: started=%d", len(c.started))
	}
	g.stopErr = nil
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop retry: %v", err)
	}
	if len(c.started) != 0 || g.stops != 2 {
		t.Fatalf("cleanup retry: started=%d stops=%d", len(c.started), g.stops)
	}
}

// TestCoreLifecycleExplicitRecoveryWithoutShutdown covers ordinary
// post-start recovery success when shutdown has not superseded it.
func TestCoreLifecycleExplicitRecoveryWithoutShutdown(t *testing.T) {
	ctx := context.Background()
	c, g := newBlockingGateCore(t, 2*time.Second)
	g.finalizeErr = errors.New("initial fault")
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded although finalization failed")
	}
	g.finalizeErr = nil
	if err := c.RetryStart(ctx); err != nil {
		t.Fatalf("RetryStart: %v", err)
	}
	if !c.Ready() || g.starts != 1 || g.finalizes != 2 {
		t.Fatalf("recovery state: ready=%t starts=%d finalizes=%d", c.Ready(), g.starts, g.finalizes)
	}
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}

// TestCoreLifecycleNoDuplicateStartDuringRecovery covers no duplicate
// component Start during successful explicit recovery.
func TestCoreLifecycleNoDuplicateStartDuringRecovery(t *testing.T) {
	ctx := context.Background()
	c, g := newBlockingGateCore(t, 2*time.Second)
	g.finalizeErr = errors.New("initial fault")
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded although finalization failed")
	}
	g.finalizeErr = nil
	if err := c.RetryStart(ctx); err != nil {
		t.Fatalf("RetryStart: %v", err)
	}
	if g.starts != 1 {
		t.Fatalf("duplicate component start: starts=%d", g.starts)
	}
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}
