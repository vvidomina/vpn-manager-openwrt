package core

import (
	"context"
	"errors"
	"io"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// raceComp is a concurrency-safe test component with deterministic barriers for
// Start, Stop and FinalizeStartup. Counters are read under mu so race detection
// can verify lifecycle calls while operations are still in flight.
type raceComp struct {
	name string

	mu                 sync.Mutex
	starts             int
	stops              int
	finalizes          int
	startErr           error
	stopErr            error
	finalizeErr        error
	stopReturnsCtxErr  bool
	startBlock         bool
	startEntered       chan struct{}
	startRelease       chan struct{}
	startReturnsCtxErr bool
	startEnteredOnce   sync.Once
	onFinalize         func()
	onStop             func(context.Context)
}

func (r *raceComp) Name() string { return r.name }

func (r *raceComp) Start(ctx context.Context) error {
	r.mu.Lock()
	r.starts++
	block := r.startBlock
	entered := r.startEntered
	release := r.startRelease
	returnsCtxErr := r.startReturnsCtxErr
	err := r.startErr
	r.mu.Unlock()
	if block {
		if entered != nil {
			r.startEnteredOnce.Do(func() { close(entered) })
		}
		if release != nil {
			<-release
		}
	}
	if returnsCtxErr {
		return ctx.Err()
	}
	return err
}

func (r *raceComp) Stop(ctx context.Context) error {
	r.mu.Lock()
	r.stops++
	err := r.stopErr
	ctxErr := r.stopReturnsCtxErr
	fn := r.onStop
	r.mu.Unlock()
	if fn != nil {
		fn(ctx)
	}
	if ctxErr {
		return ctx.Err()
	}
	return err
}

func (r *raceComp) FinalizeStartup(context.Context) error {
	r.mu.Lock()
	r.finalizes++
	err := r.finalizeErr
	fn := r.onFinalize
	r.mu.Unlock()
	if fn != nil {
		fn()
	}
	return err
}

func (r *raceComp) setStartErr(err error) {
	r.mu.Lock()
	r.startErr = err
	r.mu.Unlock()
}

func (r *raceComp) setFinalizeErr(err error) {
	r.mu.Lock()
	r.finalizeErr = err
	r.mu.Unlock()
}

func (r *raceComp) setStopErr(err error) {
	r.mu.Lock()
	r.stopErr = err
	r.mu.Unlock()
}

func (r *raceComp) setStopReturnsCtxErr(v bool) {
	r.mu.Lock()
	r.stopReturnsCtxErr = v
	r.mu.Unlock()
}

func (r *raceComp) setOnFinalize(fn func()) {
	r.mu.Lock()
	r.onFinalize = fn
	r.mu.Unlock()
}

func (r *raceComp) setOnStop(fn func(context.Context)) {
	r.mu.Lock()
	r.onStop = fn
	r.mu.Unlock()
}

func (r *raceComp) setStartBlock(entered, release chan struct{}) {
	r.mu.Lock()
	r.startBlock = true
	r.startEntered = entered
	r.startRelease = release
	r.mu.Unlock()
}

func (r *raceComp) setStartReturnsCtxErr(v bool) {
	r.mu.Lock()
	r.startReturnsCtxErr = v
	r.mu.Unlock()
}

func (b *blockingStateStore) setOnSet(fn func()) {
	b.mu.Lock()
	b.onSet = fn
	b.mu.Unlock()
}

func (r *raceComp) counts() (starts, stops, finalizes int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.starts, r.stops, r.finalizes
}

// blockingStateStore is a deterministic StateStore test double that blocks one
// selected Set call at publication. It models a real state-publication delay
// racing with shutdown.
type blockingStateStore struct {
	mu        sync.Mutex
	inner     *state.Store
	blockNext bool
	entered   chan struct{}
	release   chan struct{}
	setCalls  int
	onSet     func()
}

func newBlockingStateStore() *blockingStateStore {
	return &blockingStateStore{inner: state.NewStore()}
}

func (b *blockingStateStore) armBlock(entered, release chan struct{}) {
	b.mu.Lock()
	b.blockNext = true
	b.entered = entered
	b.release = release
	b.mu.Unlock()
}

func (b *blockingStateStore) Set(s state.Snapshot) error {
	b.mu.Lock()
	b.setCalls++
	block := b.blockNext
	var entered, release chan struct{}
	if block {
		b.blockNext = false
		entered = b.entered
		release = b.release
	}
	b.mu.Unlock()
	if block {
		if entered != nil {
			close(entered)
		}
		<-release
	}
	err := b.inner.Set(s)
	b.mu.Lock()
	fn := b.onSet
	b.mu.Unlock()
	if fn != nil {
		fn()
	}
	return err
}

func (b *blockingStateStore) Snapshot() state.Snapshot { return b.inner.Snapshot() }

func newLifeCore(t *testing.T, st StateStore, stopTimeout time.Duration) (*Core, *raceComp) {
	t.Helper()
	comp := &raceComp{name: "vpn"}
	cfg := config.Default()
	cfg.Intent = config.IntentEnabled
	c := New(cfg, logging.New(io.Discard, logging.LevelError), st, WithStopTimeout(stopTimeout))
	if err := c.Register(comp); err != nil {
		t.Fatalf("register: %v", err)
	}
	return c, comp
}

func newRaceCore(t *testing.T, stopTimeout time.Duration) (*Core, *raceComp) {
	t.Helper()
	return newLifeCore(t, state.NewStore(), stopTimeout)
}

func coreLifeState(c *Core) (shuttingDown, incomplete, running, ready, startupPending bool, started int, recoveryBlock string) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.shuttingDown, c.shutdownIncomplete, c.running, c.ready,
		c.startupPending, len(c.started), c.recoveryBlock
}

func waitForCondition(t *testing.T, desc string, timeout time.Duration, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !check() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", desc)
		}
		runtime.Gosched()
	}
}

func waitCoreShuttingDown(t *testing.T, c *Core) {
	t.Helper()
	waitForCondition(t, "shutdown gate", time.Second, func() bool {
		shuttingDown, _, _, _, _, _, _ := coreLifeState(c)
		return shuttingDown
	})
}

func recvResult(t *testing.T, desc string, ch <-chan error, timeout time.Duration) error {
	t.Helper()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case err := <-ch:
		return err
	case <-timer.C:
		t.Fatalf("timed out waiting for %s", desc)
		return nil
	}
}

// TestCoreLifecycleStopSupersedesBlockedRetryFinalization covers the M-07
// interleaving: RetryStart enters a finalizer and blocks, Stop begins while the
// finalizer is blocked, and the finalizer's successful late result is discarded
// because shutdown owns the lifecycle.
func TestCoreLifecycleStopSupersedesBlockedRetryFinalization(t *testing.T) {
	ctx := context.Background()
	c, g := newRaceCore(t, 2*time.Second)
	g.setFinalizeErr(errors.New("initial fault"))
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded although finalization failed")
	}
	g.setFinalizeErr(nil)

	entered := make(chan struct{})
	release := make(chan struct{})
	g.setOnFinalize(func() { close(entered); <-release })

	retryDone := make(chan error, 1)
	go func() { retryDone <- c.RetryStart(ctx) }()
	<-entered

	stopDone := make(chan error, 1)
	go func() { stopDone <- c.Stop(ctx) }()
	waitCoreShuttingDown(t, c)
	close(release)

	if retryErr := recvResult(t, "RetryStart", retryDone, time.Second); retryErr == nil {
		t.Fatal("RetryStart succeeded after shutdown superseded it")
	}
	if stopErr := recvResult(t, "Stop", stopDone, time.Second); stopErr != nil {
		t.Fatalf("Stop: %v", stopErr)
	}
	starts, stops, finalizes := g.counts()
	if starts != 1 || stops != 1 || finalizes != 2 {
		t.Fatalf("counts starts=%d stops=%d finalizes=%d, want 1/1/2", starts, stops, finalizes)
	}
	shuttingDown, incomplete, _, ready, pending, started, _ := coreLifeState(c)
	if ready || shuttingDown || incomplete || pending || started != 0 {
		t.Fatalf("state after stop: ready=%t shuttingDown=%t incomplete=%t pending=%t started=%d",
			ready, shuttingDown, incomplete, pending, started)
	}
	if got := c.Status(); got.State != state.StateUnknown {
		t.Fatalf("status after stop = %+v, want UNKNOWN", got)
	}
}

// TestCoreLifecycleStopSupersedesBlockedRetryFinalizationWithError covers the
// failure path: a late finalizer error must not overwrite the stopped state.
func TestCoreLifecycleStopSupersedesBlockedRetryFinalizationWithError(t *testing.T) {
	ctx := context.Background()
	c, g := newRaceCore(t, 2*time.Second)
	g.setFinalizeErr(errors.New("initial fault"))
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded although finalization failed")
	}
	g.setFinalizeErr(errors.New("retry fault"))

	entered := make(chan struct{})
	release := make(chan struct{})
	g.setOnFinalize(func() { close(entered); <-release })

	retryDone := make(chan error, 1)
	go func() { retryDone <- c.RetryStart(ctx) }()
	<-entered

	stopDone := make(chan error, 1)
	go func() { stopDone <- c.Stop(ctx) }()
	waitCoreShuttingDown(t, c)
	close(release)

	if retryErr := recvResult(t, "RetryStart", retryDone, time.Second); retryErr == nil {
		t.Fatal("RetryStart succeeded after shutdown superseded it")
	}
	if stopErr := recvResult(t, "Stop", stopDone, time.Second); stopErr != nil {
		t.Fatalf("Stop: %v", stopErr)
	}
	_, _, _, ready, _, started, _ := coreLifeState(c)
	if ready || started != 0 {
		t.Fatalf("state after stop: ready=%t started=%d", ready, started)
	}
	if got := c.Status(); got.State != state.StateUnknown {
		t.Fatalf("status after stop = %+v, want UNKNOWN", got)
	}
}

// TestCoreLifecycleStartRacingStop covers initial Start racing Stop while the
// finalizer is active.
func TestCoreLifecycleStartRacingStop(t *testing.T) {
	ctx := context.Background()
	c, g := newRaceCore(t, 2*time.Second)

	entered := make(chan struct{})
	release := make(chan struct{})
	g.setOnFinalize(func() { close(entered); <-release })

	startDone := make(chan error, 1)
	go func() { startDone <- c.Start(ctx) }()
	<-entered

	stopDone := make(chan error, 1)
	go func() { stopDone <- c.Stop(ctx) }()
	waitCoreShuttingDown(t, c)
	close(release)

	if startErr := recvResult(t, "Start", startDone, time.Second); startErr == nil {
		t.Fatal("Start succeeded after shutdown superseded it")
	}
	if stopErr := recvResult(t, "Stop", stopDone, time.Second); stopErr != nil {
		t.Fatalf("Stop: %v", stopErr)
	}
	starts, stops, finalizes := g.counts()
	if starts != 1 || stops != 1 || finalizes != 1 {
		t.Fatalf("counts starts=%d stops=%d finalizes=%d, want 1/1/1", starts, stops, finalizes)
	}
	_, _, _, ready, _, started, _ := coreLifeState(c)
	if ready || started != 0 {
		t.Fatalf("state after stop: ready=%t started=%d", ready, started)
	}
}

// TestCoreLifecycleCanceledContextDuringFinalization proves cancellation while
// the finalizer is actually entered and blocked. The canceled retry must fail,
// keep ownership and preserve the existing degraded reason without a stale
// readiness or degraded-state publication.
func TestCoreLifecycleCanceledContextDuringFinalization(t *testing.T) {
	ctx := context.Background()
	c, g := newRaceCore(t, 2*time.Second)
	g.setFinalizeErr(errors.New("initial fault"))
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded although finalization failed")
	}
	before := c.Status()
	if before.State != state.StateDegraded || !strings.Contains(before.Reason, "initial fault") {
		t.Fatalf("initial status = %+v, want DEGRADED with initial fault", before)
	}
	g.setFinalizeErr(nil)

	entered := make(chan struct{})
	release := make(chan struct{})
	g.setOnFinalize(func() { close(entered); <-release })

	retryCtx, cancel := context.WithCancel(ctx)
	retryDone := make(chan error, 1)
	go func() { retryDone <- c.RetryStart(retryCtx) }()
	<-entered // finalizer is entered and blocked on release
	_, _, finalizes := g.counts()
	if finalizes != 2 {
		t.Fatalf("finalizer entered count = %d, want 2", finalizes)
	}

	cancel()
	close(release)
	if retryErr := recvResult(t, "RetryStart", retryDone, time.Second); retryErr == nil {
		t.Fatal("RetryStart succeeded with canceled context during finalization")
	}
	starts, stops, finalizes := g.counts()
	if starts != 1 || stops != 0 || finalizes != 2 {
		t.Fatalf("counts starts=%d stops=%d finalizes=%d, want 1/0/2", starts, stops, finalizes)
	}
	shuttingDown, incomplete, _, ready, pending, started, recoveryBlock := coreLifeState(c)
	if ready || shuttingDown || incomplete || !pending || started != 1 || recoveryBlock == "" {
		t.Fatalf("state after canceled retry: ready=%t shuttingDown=%t incomplete=%t pending=%t started=%d block=%q",
			ready, shuttingDown, incomplete, pending, started, recoveryBlock)
	}
	after := c.Status()
	if after.State != state.StateDegraded || after.Reason != before.Reason {
		t.Fatalf("canceled retry published stale state: before=%+v after=%+v", before, after)
	}

	// Clear the barrier and complete explicit recovery without duplicate start.
	g.setOnFinalize(nil)
	if err := c.RetryStart(ctx); err != nil {
		t.Fatalf("RetryStart after cancellation: %v", err)
	}
	starts, stops, finalizes = g.counts()
	if starts != 1 || stops != 0 || finalizes != 3 {
		t.Fatalf("recovery counts starts=%d stops=%d finalizes=%d, want 1/0/3", starts, stops, finalizes)
	}
	if !c.Ready() {
		t.Fatal("core not ready after explicit recovery")
	}
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if _, stops, _ = g.counts(); stops != 1 {
		t.Fatalf("component stops = %d, want 1", stops)
	}
}

// TestCoreLifecycleStartDuringComponentCleanup blocks the component Stop,
// attempts Start during cleanup, and verifies that Start cannot enter, cancel
// shutdown, or duplicate component cleanup.
func TestCoreLifecycleStartDuringComponentCleanup(t *testing.T) {
	ctx := context.Background()
	c, g := newRaceCore(t, 2*time.Second)
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	g.setOnStop(func(context.Context) { close(entered); <-release })

	stopCtx, cancelStop := context.WithCancel(ctx)
	defer cancelStop()
	stopDone := make(chan error, 1)
	go func() { stopDone <- c.Stop(stopCtx) }()
	<-entered

	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded during active component cleanup")
	}
	if err := c.RetryStart(ctx); err == nil {
		t.Fatal("RetryStart succeeded during active component cleanup")
	}
	if stopCtx.Err() != nil {
		t.Fatalf("Start/RetryStart canceled active Stop context: %v", stopCtx.Err())
	}
	starts, stops, _ := g.counts()
	if starts != 1 || stops != 1 {
		t.Fatalf("counts during cleanup starts=%d stops=%d, want 1/1", starts, stops)
	}

	close(release)
	if stopErr := recvResult(t, "Stop", stopDone, time.Second); stopErr != nil {
		t.Fatalf("Stop: %v", stopErr)
	}
	starts, stops, _ = g.counts()
	if starts != 1 || stops != 1 {
		t.Fatalf("counts after cleanup starts=%d stops=%d, want 1/1", starts, stops)
	}
	shuttingDown, incomplete, _, ready, pending, started, _ := coreLifeState(c)
	if ready || shuttingDown || incomplete || pending || started != 0 {
		t.Fatalf("state after stop: ready=%t shuttingDown=%t incomplete=%t pending=%t started=%d",
			ready, shuttingDown, incomplete, pending, started)
	}
	if got := c.Status(); got.State != state.StateUnknown {
		t.Fatalf("status after stop = %+v, want UNKNOWN", got)
	}

	// Cleanup completed successfully: a new lifecycle is allowed.
	g.setOnStop(nil)
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start after completed Stop: %v", err)
	}
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("final Stop: %v", err)
	}
}

// TestCoreLifecycleRetryStartDuringComponentCleanup is the recovery variant:
// RetryStart must not enter or replace the active shutdown during cleanup.
func TestCoreLifecycleRetryStartDuringComponentCleanup(t *testing.T) {
	ctx := context.Background()
	c, g := newRaceCore(t, 2*time.Second)
	g.setFinalizeErr(errors.New("initial fault"))
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded although finalization failed")
	}
	g.setFinalizeErr(nil)

	entered := make(chan struct{})
	release := make(chan struct{})
	g.setOnStop(func(context.Context) { close(entered); <-release })

	stopDone := make(chan error, 1)
	go func() { stopDone <- c.Stop(ctx) }()
	<-entered

	if err := c.RetryStart(ctx); err == nil {
		t.Fatal("RetryStart entered during active component cleanup")
	}
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start entered during active component cleanup")
	}
	starts, stops, finalizes := g.counts()
	if starts != 1 || stops != 1 || finalizes != 1 {
		t.Fatalf("counts during cleanup starts=%d stops=%d finalizes=%d, want 1/1/1",
			starts, stops, finalizes)
	}

	close(release)
	if stopErr := recvResult(t, "Stop", stopDone, time.Second); stopErr != nil {
		t.Fatalf("Stop: %v", stopErr)
	}
	starts, stops, finalizes = g.counts()
	if starts != 1 || stops != 1 || finalizes != 1 {
		t.Fatalf("counts after cleanup starts=%d stops=%d finalizes=%d, want 1/1/1",
			starts, stops, finalizes)
	}
	_, _, _, ready, pending, started, _ := coreLifeState(c)
	if ready || pending || started != 0 {
		t.Fatalf("state after stop: ready=%t pending=%t started=%d", ready, pending, started)
	}
	if got := c.Status(); got.State != state.StateUnknown {
		t.Fatalf("status after stop = %+v, want UNKNOWN", got)
	}
}

// TestCoreLifecycleConcurrentRepeatedStop verifies that a second Stop waits
// for the active Stop, does not cancel it, and does not duplicate cleanup.
func TestCoreLifecycleConcurrentRepeatedStop(t *testing.T) {
	t.Run("second_stop_times_out_without_canceling_first", func(t *testing.T) {
		ctx := context.Background()
		c, g := newRaceCore(t, 2*time.Second)
		if err := c.Start(ctx); err != nil {
			t.Fatalf("Start: %v", err)
		}

		entered := make(chan struct{})
		release := make(chan struct{})
		g.setOnStop(func(context.Context) { close(entered); <-release })

		stop1Ctx, cancel1 := context.WithCancel(ctx)
		defer cancel1()
		stop1Done := make(chan error, 1)
		go func() { stop1Done <- c.Stop(stop1Ctx) }()
		<-entered

		stop2Ctx, cancel2 := context.WithTimeout(ctx, 30*time.Millisecond)
		defer cancel2()
		stop2Done := make(chan error, 1)
		go func() { stop2Done <- c.Stop(stop2Ctx) }()
		if err := recvResult(t, "second Stop", stop2Done, time.Second); err == nil {
			t.Fatal("second Stop returned success while first Stop cleanup was blocked")
		}
		if stop1Ctx.Err() != nil {
			t.Fatalf("second Stop canceled first Stop context: %v", stop1Ctx.Err())
		}
		starts, stops, _ := g.counts()
		if starts != 1 || stops != 1 {
			t.Fatalf("counts while Stop blocked starts=%d stops=%d, want 1/1", starts, stops)
		}
		_, _, _, ready, _, started, _ := coreLifeState(c)
		if ready || started != 1 {
			t.Fatalf("ownership while Stop blocked: ready=%t started=%d, want false/1", ready, started)
		}

		close(release)
		if err := recvResult(t, "first Stop", stop1Done, time.Second); err != nil {
			t.Fatalf("first Stop: %v", err)
		}
		starts, stops, _ = g.counts()
		if starts != 1 || stops != 1 {
			t.Fatalf("counts after Stop starts=%d stops=%d, want 1/1", starts, stops)
		}
		_, _, _, ready, _, started, _ = coreLifeState(c)
		if ready || started != 0 {
			t.Fatalf("state after Stop: ready=%t started=%d", ready, started)
		}
	})

	t.Run("concurrent_stops_return_same_success_without_duplicate_cleanup", func(t *testing.T) {
		ctx := context.Background()
		c, g := newRaceCore(t, 2*time.Second)
		if err := c.Start(ctx); err != nil {
			t.Fatalf("Start: %v", err)
		}
		entered := make(chan struct{})
		release := make(chan struct{})
		g.setOnStop(func(context.Context) { close(entered); <-release })

		stop1Done := make(chan error, 1)
		stop2Done := make(chan error, 1)
		go func() { stop1Done <- c.Stop(ctx) }()
		<-entered
		go func() { stop2Done <- c.Stop(ctx) }()
		close(release)

		if err := recvResult(t, "first Stop", stop1Done, time.Second); err != nil {
			t.Fatalf("first Stop: %v", err)
		}
		if err := recvResult(t, "second Stop", stop2Done, time.Second); err != nil {
			t.Fatalf("second Stop: %v", err)
		}
		_, stops, _ := g.counts()
		if stops != 1 {
			t.Fatalf("component stops = %d, want 1", stops)
		}
		_, _, _, ready, _, started, _ := coreLifeState(c)
		if ready || started != 0 {
			t.Fatalf("state after concurrent Stop: ready=%t started=%d", ready, started)
		}
	})
}

// TestCoreLifecycleCleanupFailure covers component cleanup failure: ownership
// is retained, no READY state is published, Start is rejected with a cleanup
// diagnostic, and a later Stop retries only the remaining owned component.
func TestCoreLifecycleCleanupFailure(t *testing.T) {
	ctx := context.Background()
	c, g := newRaceCore(t, 2*time.Second)
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	g.setStopErr(errors.New("stop fault"))
	if err := c.Stop(ctx); err == nil {
		t.Fatal("Stop succeeded although component Stop failed")
	}
	if got := c.Status(); got.State != state.StateDegraded || !strings.Contains(got.Reason, "stop fault") {
		t.Fatalf("status after failed cleanup = %+v, want DEGRADED with stop fault", got)
	}
	shuttingDown, incomplete, _, ready, _, started, _ := coreLifeState(c)
	if ready || !shuttingDown || !incomplete || started != 1 {
		t.Fatalf("state after failed cleanup: ready=%t shuttingDown=%t incomplete=%t started=%d",
			ready, shuttingDown, incomplete, started)
	}
	if err := c.Start(ctx); err == nil || !strings.Contains(err.Error(), "cleanup") {
		t.Fatalf("Start after failed cleanup = %v, want cleanup rejection", err)
	}
	if err := c.RetryStart(ctx); err == nil {
		t.Fatal("RetryStart succeeded after failed cleanup")
	}
	starts, stops, _ := g.counts()
	if starts != 1 || stops != 1 {
		t.Fatalf("counts after rejected recovery starts=%d stops=%d, want 1/1", starts, stops)
	}

	g.setStopErr(nil)
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop retry: %v", err)
	}
	starts, stops, _ = g.counts()
	if starts != 1 || stops != 2 {
		t.Fatalf("counts after Stop retry starts=%d stops=%d, want 1/2", starts, stops)
	}
	_, _, _, ready, _, started, _ = coreLifeState(c)
	if ready || started != 0 {
		t.Fatalf("state after successful retry: ready=%t started=%d", ready, started)
	}
	if got := c.Status(); got.State != state.StateUnknown {
		t.Fatalf("status after successful retry = %+v, want UNKNOWN", got)
	}
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start after completed cleanup: %v", err)
	}
	if !c.Ready() {
		t.Fatal("core not ready after fresh Start")
	}
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("final Stop: %v", err)
	}
}

// TestCoreLifecycleShutdownTimeoutWhileFinalizerUnresponsive covers bounded
// shutdown when an active finalizer ignores context cancellation. Timeout must
// retain ownership, publish a degraded timeout state, and not allow the late
// finalizer result to overwrite that state.
func TestCoreLifecycleShutdownTimeoutWhileFinalizerUnresponsive(t *testing.T) {
	ctx := context.Background()
	c, g := newRaceCore(t, 50*time.Millisecond)
	g.setFinalizeErr(errors.New("initial fault"))
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded although finalization failed")
	}
	g.setFinalizeErr(nil)

	entered := make(chan struct{})
	release := make(chan struct{})
	g.setOnFinalize(func() { close(entered); <-release })

	retryDone := make(chan error, 1)
	go func() { retryDone <- c.RetryStart(ctx) }()
	<-entered

	stopDone := make(chan error, 1)
	go func() { stopDone <- c.Stop(ctx) }()
	stopErr := recvResult(t, "Stop timeout", stopDone, time.Second)
	if stopErr == nil {
		t.Fatal("Stop succeeded while finalizer was unresponsive")
	}
	starts, stops, finalizes := g.counts()
	if starts != 1 || stops != 0 || finalizes != 2 {
		t.Fatalf("counts after Stop timeout starts=%d stops=%d finalizes=%d, want 1/0/2",
			starts, stops, finalizes)
	}
	shuttingDown, incomplete, _, ready, pending, started, _ := coreLifeState(c)
	if ready || !shuttingDown || !incomplete || !pending || started != 1 {
		t.Fatalf("state after Stop timeout: ready=%t shuttingDown=%t incomplete=%t pending=%t started=%d",
			ready, shuttingDown, incomplete, pending, started)
	}
	if got := c.Status(); got.State != state.StateDegraded ||
		!strings.Contains(got.Reason, "shutdown timed out") {
		t.Fatalf("status after Stop timeout = %+v, want DEGRADED timeout", got)
	}

	close(release)
	if retryErr := recvResult(t, "RetryStart", retryDone, time.Second); retryErr == nil {
		t.Fatal("RetryStart succeeded after shutdown timeout")
	}
	_, _, _, ready, pending, started, _ = coreLifeState(c)
	if ready || !pending || started != 1 {
		t.Fatalf("state after late finalizer: ready=%t pending=%t started=%d", ready, pending, started)
	}
	if got := c.Status(); got.State != state.StateDegraded ||
		!strings.Contains(got.Reason, "shutdown timed out") {
		t.Fatalf("late finalizer overwrote shutdown state: %+v", got)
	}

	// With the active lifecycle finished, a later Stop completes cleanup.
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop retry: %v", err)
	}
	starts, stops, finalizes = g.counts()
	if starts != 1 || stops != 1 || finalizes != 2 {
		t.Fatalf("counts after Stop retry starts=%d stops=%d finalizes=%d, want 1/1/2",
			starts, stops, finalizes)
	}
	if got := c.Status(); got.State != state.StateUnknown {
		t.Fatalf("status after Stop retry = %+v, want UNKNOWN", got)
	}
}

// TestCoreLifecycleCleanupTimeoutRetainsOwnership covers bounded component
// cleanup timeout: Stop returns within the configured timeout, does not clear
// ownership, and a later Stop retry completes cleanup.
func TestCoreLifecycleCleanupTimeoutRetainsOwnership(t *testing.T) {
	ctx := context.Background()
	c, g := newRaceCore(t, 50*time.Millisecond)
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	g.setStopReturnsCtxErr(true)
	g.setOnStop(func(stopCtx context.Context) { <-stopCtx.Done() })

	stopDone := make(chan error, 1)
	go func() { stopDone <- c.Stop(ctx) }()
	stopErr := recvResult(t, "Stop cleanup timeout", stopDone, time.Second)
	if stopErr == nil {
		t.Fatal("Stop succeeded although component cleanup timed out")
	}
	starts, stops, _ := g.counts()
	if starts != 1 || stops != 1 {
		t.Fatalf("counts after cleanup timeout starts=%d stops=%d, want 1/1", starts, stops)
	}
	shuttingDown, incomplete, _, ready, _, started, _ := coreLifeState(c)
	if ready || !shuttingDown || !incomplete || started != 1 {
		t.Fatalf("state after cleanup timeout: ready=%t shuttingDown=%t incomplete=%t started=%d",
			ready, shuttingDown, incomplete, started)
	}
	if got := c.Status(); got.State != state.StateDegraded {
		t.Fatalf("status after cleanup timeout = %+v, want DEGRADED", got)
	}

	g.setOnStop(nil)
	g.setStopReturnsCtxErr(false)
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop retry: %v", err)
	}
	if _, stops, _ = g.counts(); stops != 2 {
		t.Fatalf("component stops = %d, want 2", stops)
	}
	if _, _, _, ready, _, started, _ = coreLifeState(c); ready || started != 0 {
		t.Fatalf("state after retry: ready=%t started=%d", ready, started)
	}
	if got := c.Status(); got.State != state.StateUnknown {
		t.Fatalf("status after retry = %+v, want UNKNOWN", got)
	}
}

// TestCoreLifecycleStatePublicationRaceAtShutdownTimeout exercises the actual
// production ordering: finalization reaches StateStore.Set and blocks inside
// publication; Stop times out; after publication is released the stale
// finalizer must not leave READY or overwrite the authoritative shutdown state.
func TestCoreLifecycleStatePublicationRaceAtShutdownTimeout(t *testing.T) {
	ctx := context.Background()
	st := newBlockingStateStore()
	c, g := newLifeCore(t, st, 50*time.Millisecond)
	g.setFinalizeErr(errors.New("initial fault"))
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded although finalization failed")
	}
	g.setFinalizeErr(nil)

	entered := make(chan struct{})
	release := make(chan struct{})
	st.armBlock(entered, release)

	retryDone := make(chan error, 1)
	go func() { retryDone <- c.RetryStart(ctx) }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for finalization state publication")
	}

	stopDone := make(chan error, 1)
	go func() { stopDone <- c.Stop(ctx) }()
	stopErr := recvResult(t, "Stop timeout", stopDone, time.Second)
	if stopErr == nil {
		t.Fatal("Stop succeeded while finalization publication was blocked")
	}
	starts, stops, finalizes := g.counts()
	if starts != 1 || stops != 0 || finalizes != 2 {
		t.Fatalf("counts while publication blocked starts=%d stops=%d finalizes=%d, want 1/0/2",
			starts, stops, finalizes)
	}
	_, _, _, ready, pending, started, _ := coreLifeState(c)
	if ready || !pending || started != 1 {
		t.Fatalf("state while publication blocked: ready=%t pending=%t started=%d",
			ready, pending, started)
	}

	close(release)
	if retryErr := recvResult(t, "RetryStart", retryDone, time.Second); retryErr == nil {
		t.Fatal("RetryStart succeeded after shutdown timeout")
	}
	starts, stops, finalizes = g.counts()
	if starts != 1 || stops != 0 || finalizes != 2 {
		t.Fatalf("counts after release starts=%d stops=%d finalizes=%d, want 1/0/2",
			starts, stops, finalizes)
	}
	got := st.Snapshot()
	if got.State != state.StateDegraded || !strings.Contains(got.Reason, "shutdown timed out") {
		t.Fatalf("store snapshot after stale publication = %+v, want DEGRADED timeout", got)
	}
	if c.Ready() {
		t.Fatal("core ready after stale publication was repaired")
	}
	shuttingDown, incomplete, _, ready, pending, started, _ := coreLifeState(c)
	if ready || !shuttingDown || !incomplete || !pending || started != 1 {
		t.Fatalf("state after stale publication: ready=%t shuttingDown=%t incomplete=%t pending=%t started=%d",
			ready, shuttingDown, incomplete, pending, started)
	}

	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop retry: %v", err)
	}
	if _, stops, _ = g.counts(); stops != 1 {
		t.Fatalf("component stops = %d, want 1", stops)
	}
	if got := c.Status(); got.State != state.StateUnknown {
		t.Fatalf("status after Stop retry = %+v, want UNKNOWN", got)
	}
}

// TestCoreLifecycleRepeatedStopAfterSuccessfulCleanup covers idempotent
// repeated Stop after successful cleanup.
func TestCoreLifecycleRepeatedStopAfterSuccessfulCleanup(t *testing.T) {
	ctx := context.Background()
	c, g := newRaceCore(t, 2*time.Second)
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("repeated Stop: %v", err)
	}
	if _, stops, _ := g.counts(); stops != 1 {
		t.Fatalf("component stops = %d, want 1", stops)
	}
}

// TestCoreLifecycleStartWithAlreadyCanceledContextStillPublishes covers the
// established daemon immediate-stop contract: Start with an already canceled
// caller context still publishes diagnostic startup state, while Stop remains
// the authoritative lifecycle transition. Explicit RetryStart cancellation is
// covered separately above.
func TestCoreLifecycleStartWithAlreadyCanceledContextStillPublishes(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c, g := newRaceCore(t, 2*time.Second)
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start with canceled caller context: %v", err)
	}
	if starts, _, finalizes := g.counts(); starts != 1 || finalizes != 1 {
		t.Fatalf("counts starts=%d finalizes=%d, want 1/1", starts, finalizes)
	}
	if !c.Ready() || c.Status().State != state.StateStarting {
		t.Fatalf("state after canceled-context Start: ready=%t status=%+v", c.Ready(), c.Status())
	}
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if _, stops, _ := g.counts(); stops != 1 {
		t.Fatalf("component stops = %d, want 1", stops)
	}
}

// TestCoreLifecycleExplicitRecoveryWithoutShutdown covers ordinary post-start
// recovery success when shutdown has not superseded it.
func TestCoreLifecycleExplicitRecoveryWithoutShutdown(t *testing.T) {
	ctx := context.Background()
	c, g := newRaceCore(t, 2*time.Second)
	g.setFinalizeErr(errors.New("initial fault"))
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded although finalization failed")
	}
	g.setFinalizeErr(nil)
	if err := c.RetryStart(ctx); err != nil {
		t.Fatalf("RetryStart: %v", err)
	}
	starts, stops, finalizes := g.counts()
	if !c.Ready() || starts != 1 || stops != 0 || finalizes != 2 {
		t.Fatalf("recovery state: ready=%t starts=%d stops=%d finalizes=%d",
			c.Ready(), starts, stops, finalizes)
	}
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}

// TestCoreLifecycleNoDuplicateStartDuringRecovery covers no duplicate component
// Start during successful explicit recovery.
func TestCoreLifecycleNoDuplicateStartDuringRecovery(t *testing.T) {
	ctx := context.Background()
	c, g := newRaceCore(t, 2*time.Second)
	g.setFinalizeErr(errors.New("initial fault"))
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded although finalization failed")
	}
	g.setFinalizeErr(nil)
	if err := c.RetryStart(ctx); err != nil {
		t.Fatalf("RetryStart: %v", err)
	}
	if starts, _, _ := g.counts(); starts != 1 {
		t.Fatalf("duplicate component start: starts=%d", starts)
	}
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}

// TestCoreLifecycleDelayedComponentStartAfterStopTimeout verifies M-07-R2:
// a component Start that completes after Stop timed out is recorded as owned,
// does not start subsequent components, and can be cleaned by a later Stop.
func TestCoreLifecycleDelayedComponentStartAfterStopTimeout(t *testing.T) {
	ctx := context.Background()
	comp1 := &raceComp{name: "first"}
	comp2 := &raceComp{name: "second"}
	cfg := config.Default()
	cfg.Intent = config.IntentEnabled
	st := state.NewStore()
	c := New(cfg, logging.New(io.Discard, logging.LevelError), st, WithStopTimeout(50*time.Millisecond))
	if err := c.Register(comp1); err != nil {
		t.Fatalf("register first: %v", err)
	}
	if err := c.Register(comp2); err != nil {
		t.Fatalf("register second: %v", err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	comp1.setStartBlock(entered, release)

	startDone := make(chan error, 1)
	go func() { startDone <- c.Start(ctx) }()
	<-entered
	if starts, _, _ := comp1.counts(); starts != 1 {
		t.Fatalf("first component starts = %d, want 1", starts)
	}
	if starts, _, _ := comp2.counts(); starts != 0 {
		t.Fatalf("second component started before first completed: starts=%d", starts)
	}

	stopDone := make(chan error, 1)
	go func() { stopDone <- c.Stop(ctx) }()
	stopErr := recvResult(t, "Stop timeout", stopDone, time.Second)
	if stopErr == nil {
		t.Fatal("Stop succeeded while first component Start was blocked")
	}
	shuttingDown, incomplete, _, ready, _, started, _ := coreLifeState(c)
	if !shuttingDown || !incomplete || ready || started != 0 {
		t.Fatalf("state at timeout: shuttingDown=%t incomplete=%t ready=%t started=%d",
			shuttingDown, incomplete, ready, started)
	}

	close(release)
	startErr := recvResult(t, "stale Start", startDone, time.Second)
	if startErr == nil {
		t.Fatal("delayed Start succeeded after shutdown superseded it")
	}
	if starts, _, _ := comp1.counts(); starts != 1 {
		t.Fatalf("first component starts = %d, want 1", starts)
	}
	if starts, _, _ := comp2.counts(); starts != 0 {
		t.Fatalf("stale Start started second component: starts=%d", starts)
	}
	shuttingDown, incomplete, _, ready, _, started, _ = coreLifeState(c)
	if !shuttingDown || !incomplete || ready || started != 1 {
		t.Fatalf("state after delayed Start: shuttingDown=%t incomplete=%t ready=%t started=%d",
			shuttingDown, incomplete, ready, started)
	}
	if c.Status().State == state.StateStarting {
		t.Fatalf("stale Start published starting state: %+v", c.Status())
	}

	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop retry: %v", err)
	}
	if stops, _, _ := comp1.counts(); stops != 1 {
		t.Fatalf("first component stops = %d, want 1", stops)
	}
	if _, _, _, ready, _, started, _ := coreLifeState(c); ready || started != 0 {
		t.Fatalf("state after cleanup: ready=%t started=%d", ready, started)
	}
	if got := c.Status(); got.State != state.StateUnknown {
		t.Fatalf("status after cleanup = %+v, want UNKNOWN", got)
	}
}

// TestCoreLifecycleRetryStartCancellationDuringPublication verifies M-07-R3:
// cancellation while StateStore.Set is blocked prevents READY publication and
// repairs the authoritative state to degraded recovery-required.
func TestCoreLifecycleRetryStartCancellationDuringPublication(t *testing.T) {
	ctx := context.Background()
	st := newBlockingStateStore()
	c, g := newLifeCore(t, st, 2*time.Second)
	g.setFinalizeErr(errors.New("initial fault"))
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded although finalization failed")
	}
	g.setFinalizeErr(nil)

	entered := make(chan struct{})
	release := make(chan struct{})
	st.armBlock(entered, release)

	retryCtx, cancel := context.WithCancel(ctx)
	retryDone := make(chan error, 1)
	go func() { retryDone <- c.RetryStart(retryCtx) }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for finalization state publication")
	}
	cancel()
	close(release)

	retryErr := recvResult(t, "RetryStart", retryDone, time.Second)
	if retryErr == nil {
		t.Fatal("RetryStart succeeded after cancellation during publication")
	}
	starts, stops, finalizes := g.counts()
	if starts != 1 || stops != 0 || finalizes != 2 {
		t.Fatalf("counts after canceled publication starts=%d stops=%d finalizes=%d, want 1/0/2",
			starts, stops, finalizes)
	}
	if c.Ready() {
		t.Fatal("core ready after canceled RetryStart publication")
	}
	got := st.Snapshot()
	if got.State != state.StateDegraded {
		t.Fatalf("store snapshot after canceled publication = %+v, want DEGRADED", got)
	}
	shuttingDown, incomplete, _, ready, pending, started, recoveryBlock := coreLifeState(c)
	if ready || shuttingDown || incomplete || !pending || started != 1 || recoveryBlock == "" {
		t.Fatalf("state after canceled publication: ready=%t shuttingDown=%t incomplete=%t pending=%t started=%d block=%q",
			ready, shuttingDown, incomplete, pending, started, recoveryBlock)
	}

	// Fresh RetryStart recovers once the injected publication delay is gone.
	if err := c.RetryStart(ctx); err != nil {
		t.Fatalf("RetryStart after cancellation: %v", err)
	}
	if !c.Ready() {
		t.Fatal("core not ready after successful RetryStart")
	}
	if got := st.Snapshot(); got.State != state.StateStarting {
		t.Fatalf("store snapshot after recovery = %+v, want STARTING", got)
	}
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}

// TestCoreLifecycleRetryStartCancellationImmediatelyAfterPublication verifies
// that a context canceled as StateStore.Set completes does not leave READY.
func TestCoreLifecycleRetryStartCancellationImmediatelyAfterPublication(t *testing.T) {
	ctx := context.Background()
	st := newBlockingStateStore()
	c, g := newLifeCore(t, st, 2*time.Second)
	g.setFinalizeErr(errors.New("initial fault"))
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded although finalization failed")
	}
	g.setFinalizeErr(nil)

	retryCtx, cancel := context.WithCancel(ctx)
	entered := make(chan struct{})
	release := make(chan struct{})
	st.armBlock(entered, release)
	st.setOnSet(func() { cancel() })

	retryDone := make(chan error, 1)
	go func() { retryDone <- c.RetryStart(retryCtx) }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for finalization state publication")
	}
	close(release)

	retryErr := recvResult(t, "RetryStart", retryDone, time.Second)
	if retryErr == nil {
		t.Fatal("RetryStart succeeded after cancellation immediately after publication")
	}
	if c.Ready() {
		t.Fatal("core ready after canceled RetryStart")
	}
	if got := st.Snapshot(); got.State != state.StateDegraded {
		t.Fatalf("store snapshot after canceled RetryStart = %+v, want DEGRADED", got)
	}
	if err := c.RetryStart(ctx); err != nil {
		t.Fatalf("RetryStart after cancellation: %v", err)
	}
	if !c.Ready() {
		t.Fatal("core not ready after successful RetryStart")
	}
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}

// TestCoreLifecycleDelayedComponentStartErrorAfterStopTimeout covers M-07-R2:
// the first component starts successfully, the second component blocks in
// Start, and Stop demonstrably returns the typed timeout error before the
// blocked Start is released. The second Start then returns its injected error
// after timeout. The displaced startup must not stop the first component or
// start the third sentinel component, must retain first-component ownership,
// and must not overwrite authoritative shutdown state. A later Stop completes
// cleanup exactly once.
func TestCoreLifecycleDelayedComponentStartErrorAfterStopTimeout(t *testing.T) {
	ctx := context.Background()
	first := &raceComp{name: "first"}
	second := &raceComp{name: "second"}
	third := &raceComp{name: "third"}
	cfg := config.Default()
	cfg.Intent = config.IntentDisabled
	st := state.NewStore()
	c := New(cfg, logging.New(io.Discard, logging.LevelError), st, WithStopTimeout(100*time.Millisecond))
	for _, comp := range []Component{first, second, third} {
		if err := c.Register(comp); err != nil {
			t.Fatalf("register %s: %v", comp.Name(), err)
		}
	}

	injectedErr := errors.New("delayed component start failed")
	second.setStartErr(injectedErr)
	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseBlockedStart := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseBlockedStart()
	t.Cleanup(func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = c.Stop(stopCtx)
	})
	second.setStartBlock(entered, release)

	startDone := make(chan error, 1)
	go func() { startDone <- c.Start(ctx) }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for second component Start barrier")
	}
	if starts, _, _ := first.counts(); starts != 1 {
		t.Fatalf("first component starts = %d, want 1", starts)
	}
	if starts, _, _ := second.counts(); starts != 1 {
		t.Fatalf("second component starts = %d, want 1", starts)
	}
	if starts, _, _ := third.counts(); starts != 0 {
		t.Fatalf("third component started before delayed Start returned: starts=%d", starts)
	}

	stopDone := make(chan error, 1)
	go func() { stopDone <- c.Stop(ctx) }()
	stopErr := recvResult(t, "first Stop timeout", stopDone, time.Second)
	if !vmerrors.Is(stopErr, vmerrors.CodeTimeout) {
		t.Fatalf("first Stop error = %v, want VM_ERR_TIMEOUT", stopErr)
	}
	select {
	case err := <-startDone:
		t.Fatalf("Start returned before blocked component release: %v", err)
	default:
	}

	// The timeout result was observed while the second Start was still blocked.
	if fs, fStops, _ := first.counts(); fs != 1 || fStops != 0 {
		t.Fatalf("first component counts at Stop timeout: starts=%d stops=%d, want 1/0", fs, fStops)
	}
	if ss, sStops, _ := second.counts(); ss != 1 || sStops != 0 {
		t.Fatalf("second component counts at Stop timeout: starts=%d stops=%d, want 1/0", ss, sStops)
	}
	if ts, tStops, _ := third.counts(); ts != 0 || tStops != 0 {
		t.Fatalf("third component counts at Stop timeout: starts=%d stops=%d, want 0/0", ts, tStops)
	}
	shuttingDown, incomplete, running, ready, _, started, _ := coreLifeState(c)
	if !shuttingDown || !incomplete || running || ready || started != 1 {
		t.Fatalf("state at Stop timeout: shuttingDown=%t incomplete=%t running=%t ready=%t started=%d",
			shuttingDown, incomplete, running, ready, started)
	}
	c.mu.RLock()
	ownedFirst := len(c.started) == 1 && c.started[0] == first
	c.mu.RUnlock()
	if !ownedFirst {
		t.Fatal("first component is not the sole owned component at Stop timeout")
	}
	if got := st.Snapshot(); got.State != state.StateDegraded || !strings.Contains(got.Reason, "shutdown timed out") {
		t.Fatalf("store snapshot at Stop timeout = %+v, want DEGRADED timeout", got)
	}

	releaseBlockedStart()
	startErr := recvResult(t, "delayed Start error", startDone, time.Second)
	if !errors.Is(startErr, injectedErr) {
		t.Fatalf("delayed Start error = %v, want injected error", startErr)
	}
	if fs, fStops, _ := first.counts(); fs != 1 || fStops != 0 {
		t.Fatalf("first component counts after delayed error: starts=%d stops=%d, want 1/0", fs, fStops)
	}
	if ss, sStops, _ := second.counts(); ss != 1 || sStops != 0 {
		t.Fatalf("second component counts after delayed error: starts=%d stops=%d, want 1/0", ss, sStops)
	}
	if ts, tStops, _ := third.counts(); ts != 0 || tStops != 0 {
		t.Fatalf("third component started by displaced startup: starts=%d stops=%d, want 0/0", ts, tStops)
	}
	shuttingDown, incomplete, running, ready, _, started, _ = coreLifeState(c)
	if !shuttingDown || !incomplete || running || ready || started != 1 {
		t.Fatalf("state after delayed error: shuttingDown=%t incomplete=%t running=%t ready=%t started=%d",
			shuttingDown, incomplete, running, ready, started)
	}
	c.mu.RLock()
	ownedFirst = len(c.started) == 1 && c.started[0] == first
	c.mu.RUnlock()
	if !ownedFirst {
		t.Fatal("first component ownership was lost after delayed Start error")
	}
	if got := st.Snapshot(); got.State != state.StateDegraded || !strings.Contains(got.Reason, "shutdown timed out") {
		t.Fatalf("store snapshot after delayed error = %+v, want DEGRADED timeout", got)
	}
	if c.Ready() {
		t.Fatal("core must not be ready after delayed Start error")
	}

	stopCtx, cancelStop := context.WithTimeout(ctx, time.Second)
	defer cancelStop()
	if err := c.Stop(stopCtx); err != nil {
		t.Fatalf("second Stop: %v", err)
	}
	if fs, fStops, _ := first.counts(); fs != 1 || fStops != 1 {
		t.Fatalf("first component counts after final Stop: starts=%d stops=%d, want 1/1", fs, fStops)
	}
	if ss, sStops, _ := second.counts(); ss != 1 || sStops != 0 {
		t.Fatalf("second component counts after final Stop: starts=%d stops=%d, want 1/0", ss, sStops)
	}
	if ts, tStops, _ := third.counts(); ts != 0 || tStops != 0 {
		t.Fatalf("third component counts after final Stop: starts=%d stops=%d, want 0/0", ts, tStops)
	}
	shuttingDown, incomplete, running, ready, pending, started, recoveryBlock := coreLifeState(c)
	if shuttingDown || incomplete || running || ready || pending || started != 0 || recoveryBlock != "" {
		t.Fatalf("state after final Stop: shuttingDown=%t incomplete=%t running=%t ready=%t pending=%t started=%d block=%q",
			shuttingDown, incomplete, running, ready, pending, started, recoveryBlock)
	}
	if got := st.Snapshot(); got.State != state.StateUnknown || got.Reason != "демон остановлен" {
		t.Fatalf("final store snapshot = %+v, want UNKNOWN stopped", got)
	}
	if got := c.Status(); got.State != state.StateUnknown {
		t.Fatalf("status after final Stop = %+v, want UNKNOWN", got)
	}
}
