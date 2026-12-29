package core

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
)

type gateComp struct {
	name        string
	starts      int
	stops       int
	finalizes   int
	finalizeErr error
	stopErr     error
	panicFin    bool
	onFinalize  func()
}

func (g *gateComp) Name() string { return g.name }
func (g *gateComp) Start(context.Context) error {
	g.starts++
	return nil
}
func (g *gateComp) Stop(context.Context) error {
	g.stops++
	return g.stopErr
}
func (g *gateComp) FinalizeStartup(context.Context) error {
	g.finalizes++
	if g.onFinalize != nil {
		g.onFinalize()
	}
	if g.panicFin {
		panic("finalizer fault")
	}
	return g.finalizeErr
}

func newGateCore(t *testing.T, comps ...Component) (*Core, *state.Store) {
	t.Helper()
	cfg := config.Default()
	cfg.Intent = config.IntentEnabled
	st := state.NewStore()
	c := New(cfg, logging.New(io.Discard, logging.LevelError), st, WithStopTimeout(50*time.Millisecond))
	for _, comp := range comps {
		if err := c.Register(comp); err != nil {
			t.Fatalf("register %s: %v", comp.Name(), err)
		}
	}
	return c, st
}

func TestStartupFinalizerFailureRetainsOwnershipAndExplicitRetryResumes(t *testing.T) {
	ctx := context.Background()
	g := &gateComp{name: "vpn", finalizeErr: errors.New("runtime reconciliation fault")}
	c, _ := newGateCore(t, g)
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded although startup finalization failed")
	}
	if g.starts != 1 || g.finalizes != 1 {
		t.Fatalf("starts=%d finalizes=%d, want 1/1", g.starts, g.finalizes)
	}
	if c.Ready() || !c.running || !c.startupPending || len(c.started) != 1 {
		t.Fatalf("failed finalization lifecycle: ready=%t running=%t pending=%t started=%d",
			c.Ready(), c.running, c.startupPending, len(c.started))
	}
	if c.Status().State != state.StateDegraded || !strings.Contains(c.Status().Reason, "finalization") {
		t.Fatalf("status after finalization failure = %+v", c.Status())
	}
	if c.recoveryBlock == "" {
		t.Fatal("finalization failure did not set the recovery block")
	}
	// Generic degradation and intent changes cannot overwrite the gate.
	if err := c.Degrade("latest generic degradation"); err != nil {
		t.Fatalf("Degrade: %v", err)
	}
	if got := c.Status(); got.State != state.StateDegraded || !strings.Contains(got.Reason, "finalization") {
		t.Fatalf("generic degradation overwrote finalization failure: %+v", got)
	}
	if err := c.SetIntent(ctx, false); err == nil {
		t.Fatal("SetIntent succeeded while startup finalization was unresolved")
	}
	// Change operations are gated while readiness is unpublished.
	if _, _, err := c.SubmitOperation("apply", ""); err == nil {
		t.Fatal("change operation accepted before readiness")
	}

	// A failed explicit retry must not duplicate component startup or
	// ownership and must remain degraded without automatic retry.
	if err := c.RetryStart(ctx); err == nil {
		t.Fatal("RetryStart succeeded while finalization fault was still present")
	}
	if g.starts != 1 || g.finalizes != 2 || g.stops != 0 || len(c.started) != 1 || c.Ready() {
		t.Fatalf("failed explicit retry: starts=%d finalizes=%d stops=%d started=%d ready=%t",
			g.starts, g.finalizes, g.stops, len(c.started), c.Ready())
	}
	if !c.startupPending || c.recoveryBlock == "" || c.Status().State != state.StateDegraded {
		t.Fatalf("state after failed explicit retry: pending=%t block=%q status=%+v",
			c.startupPending, c.recoveryBlock, c.Status())
	}

	// Cancellation during recovery must not clear the gate or call the
	// finalizer again.
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := c.RetryStart(canceled); err == nil {
		t.Fatal("RetryStart with canceled context succeeded")
	}
	if g.finalizes != 2 || !c.startupPending || c.Ready() || len(c.started) != 1 {
		t.Fatalf("canceled retry changed state: finalizes=%d pending=%t ready=%t started=%d",
			g.finalizes, c.startupPending, c.Ready(), len(c.started))
	}

	// Remove the fault: explicit recovery resumes finalization only.
	g.finalizeErr = nil
	if err := c.RetryStart(ctx); err != nil {
		t.Fatalf("RetryStart after fault removal: %v", err)
	}
	if g.starts != 1 || g.finalizes != 3 || g.stops != 0 || len(c.started) != 1 {
		t.Fatalf("successful explicit retry: starts=%d finalizes=%d stops=%d started=%d",
			g.starts, g.finalizes, g.stops, len(c.started))
	}
	if !c.Ready() || c.startupPending || c.recoveryBlock != "" || c.Status().State == state.StateDegraded {
		t.Fatalf("state after successful retry: ready=%t pending=%t block=%q status=%+v",
			c.Ready(), c.startupPending, c.recoveryBlock, c.Status())
	}
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if g.stops != 1 || len(c.started) != 0 || c.Ready() {
		t.Fatalf("shutdown after recovery: stops=%d started=%d ready=%t", g.stops, len(c.started), c.Ready())
	}
}

func TestStartupFinalizerSuccessPrecedesReadiness(t *testing.T) {
	ctx := context.Background()
	var c *Core
	readyDuringFinalize := true
	g := &gateComp{name: "vpn", onFinalize: func() { readyDuringFinalize = c.Ready() }}
	c, _ = newGateCore(t, g)
	if err := c.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if readyDuringFinalize {
		t.Fatal("readiness was published before startup finalization completed")
	}
	if !c.Ready() || g.starts != 1 || g.finalizes != 1 {
		t.Fatalf("normal startup: ready=%t starts=%d finalizes=%d", c.Ready(), g.starts, g.finalizes)
	}
	if err := c.RetryStart(ctx); err == nil {
		t.Fatal("RetryStart accepted while daemon was ready")
	}
	if g.starts != 1 || g.finalizes != 1 {
		t.Fatal("RetryStart on a ready daemon repeated lifecycle work")
	}
	if err := c.Stop(ctx); err != nil || g.stops != 1 {
		t.Fatalf("Stop err=%v stops=%d", err, g.stops)
	}
}

func TestStartupFinalizerPanicAndStopFailureRetainOwnership(t *testing.T) {
	ctx := context.Background()
	g := &gateComp{name: "vpn", panicFin: true, stopErr: errors.New("stop fault")}
	c, _ := newGateCore(t, g)
	if err := c.Start(ctx); err == nil {
		t.Fatal("Start succeeded although startup finalizer panicked")
	}
	if !c.startupPending || c.Ready() || len(c.started) != 1 || g.starts != 1 {
		t.Fatalf("panic state: pending=%t ready=%t started=%d starts=%d",
			c.startupPending, c.Ready(), len(c.started), g.starts)
	}
	// A failed Stop during shutdown keeps ownership so a later Stop can retry.
	if err := c.Stop(ctx); err == nil {
		t.Fatal("Stop succeeded although component Stop failed")
	}
	if len(c.started) != 1 || g.stops != 1 || c.Ready() {
		t.Fatalf("failed shutdown ownership: started=%d stops=%d ready=%t",
			len(c.started), g.stops, c.Ready())
	}
	g.stopErr = nil
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop retry: %v", err)
	}
	if len(c.started) != 0 || g.stops != 2 || c.Ready() {
		t.Fatalf("Stop retry: started=%d stops=%d ready=%t", len(c.started), g.stops, c.Ready())
	}
}
