package core

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
)

type t226Comp struct {
	name      string
	starts    int
	stops     int
	failFirst int
	retain    bool
	owned     bool
	failErr   error
}

func (c *t226Comp) Name() string { return c.name }

func (c *t226Comp) Start(ctx context.Context) error {
	c.starts++
	if c.failFirst > 0 {
		c.failFirst--
		if c.retain {
			c.owned = true
		}
		if c.failErr != nil {
			return c.failErr
		}
		return errors.New("injected start failure")
	}
	c.owned = true
	return nil
}

func (c *t226Comp) Stop(ctx context.Context) error {
	c.stops++
	c.owned = false
	return nil
}

func (c *t226Comp) RetainOnFailure() bool { return c.retain && c.owned }

type t226Finalizer struct {
	*t226Comp
	finalizes int
	failNext  bool
}

func (f *t226Finalizer) FinalizeStartup(context.Context) error {
	f.finalizes++
	if f.failNext {
		f.failNext = false
		return errors.New("injected finalizer failure")
	}
	return nil
}

// TestTask226RetryStartResumesPartialComponentStart covers I-2: after a
// component-start failure whose retained component stays owned, an explicit
// RetryStart in the same Core lifetime must resume the ordered startup without
// restarting components that remained successfully started and without
// losing ownership. Pre-fix RetryStart returned "core.start: ядро уже запущено".
func TestTask226RetryStartResumesPartialComponentStart(t *testing.T) {
	cfg := config.Default()
	st := state.NewStore()
	c := New(cfg, logging.New(io.Discard, logging.LevelError), st)
	a := &t226Comp{name: "a"}
	b := &t226Comp{name: "b", failFirst: 1, retain: true}
	d := &t226Comp{name: "d"}
	fin := &t226Finalizer{t226Comp: &t226Comp{name: "fin"}}
	for _, comp := range []Component{a, b, d, fin} {
		if err := c.Register(comp); err != nil {
			t.Fatalf("register %s: %v", comp.Name(), err)
		}
	}
	if err := c.Start(context.Background()); err == nil {
		t.Fatal("Start succeeded although component b failed")
	}
	if c.Ready() {
		t.Fatal("readiness published after component start failure")
	}
	if a.starts != 1 || a.stops != 1 {
		t.Fatalf("a after failed start: starts=%d stops=%d, want 1/1", a.starts, a.stops)
	}
	if b.starts != 1 || !b.owned {
		t.Fatalf("b retained state: starts=%d owned=%t", b.starts, b.owned)
	}
	if d.starts != 0 {
		t.Fatalf("d started before b: starts=%d", d.starts)
	}

	// Explicit recovery in the same daemon lifetime.
	if err := c.RetryStart(context.Background()); err != nil {
		t.Fatalf("RetryStart after partial startup: %v", err)
	}
	if !c.Ready() {
		t.Fatal("Core not ready after successful resume")
	}
	if a.starts != 2 {
		t.Fatalf("a starts=%d, want 2 (restarted after cleanup)", a.starts)
	}
	if b.starts != 2 || !b.owned {
		t.Fatalf("b starts=%d owned=%t, want retried once and owned", b.starts, b.owned)
	}
	if d.starts != 1 {
		t.Fatalf("d starts=%d, want 1", d.starts)
	}
	if fin.starts != 1 || fin.finalizes != 1 {
		t.Fatalf("finalizer: starts=%d finalizes=%d, want 1/1", fin.starts, fin.finalizes)
	}

	// Repeated RetryStart while ready must be refused, not duplicate starts.
	if err := c.RetryStart(context.Background()); err == nil {
		t.Fatal("RetryStart succeeded while Core was ready")
	}
	if a.starts != 2 || b.starts != 2 || d.starts != 1 {
		t.Fatalf("repeated RetryStart duplicated starts: a=%d b=%d d=%d", a.starts, b.starts, d.starts)
	}

	// Normal shutdown stops every component once in reverse registration order.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := c.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if a.stops != 2 || b.stops != 1 || d.stops != 1 || fin.stops != 1 {
		t.Fatalf("stops after shutdown: a=%d b=%d d=%d fin=%d", a.stops, b.stops, d.stops, fin.stops)
	}
}

// TestTask226RetryStartRetriesFailedRetainedComponentAgain: a retained
// component that fails again during resume keeps ownership and reports the
// failure; the next explicit recovery can still succeed.
func TestTask226RetryStartRetriesFailedRetainedComponentAgain(t *testing.T) {
	cfg := config.Default()
	st := state.NewStore()
	c := New(cfg, logging.New(io.Discard, logging.LevelError), st)
	b := &t226Comp{name: "b", failFirst: 2, retain: true}
	if err := c.Register(b); err != nil {
		t.Fatal(err)
	}
	if err := c.Start(context.Background()); err == nil {
		t.Fatal("Start should fail on first attempt")
	}
	if err := c.RetryStart(context.Background()); err == nil {
		t.Fatal("RetryStart should fail on second injected failure")
	}
	if c.Ready() || !b.owned || b.starts != 2 {
		t.Fatalf("after second failure: ready=%t owned=%t starts=%d", c.Ready(), b.owned, b.starts)
	}
	if got := len(c.started); got != 1 {
		t.Fatalf("retained ownership count=%d, want 1", got)
	}
	if err := c.RetryStart(context.Background()); err != nil {
		t.Fatalf("third explicit recovery: %v", err)
	}
	if !c.Ready() || b.starts != 3 {
		t.Fatalf("after successful recovery: ready=%t starts=%d", c.Ready(), b.starts)
	}
}

// TestTask226RetryStartRefusesPartialOwnershipWithoutFinalizer: a retained
// component is not skipped and readiness requires finalization success.
func TestTask226RetryStartDoesNotPublishBeforeFinalizer(t *testing.T) {
	cfg := config.Default()
	st := state.NewStore()
	c := New(cfg, logging.New(io.Discard, logging.LevelError), st)
	a := &t226Comp{name: "a"}
	fin := &t226Finalizer{t226Comp: &t226Comp{name: "fin"}, failNext: true}
	if err := c.Register(a); err != nil {
		t.Fatal(err)
	}
	if err := c.Register(fin); err != nil {
		t.Fatal(err)
	}
	if err := c.Start(context.Background()); err == nil {
		t.Fatal("Start should fail on finalizer")
	}
	if c.Ready() {
		t.Fatal("readiness published before successful finalization")
	}
	if err := c.RetryStart(context.Background()); err != nil {
		t.Fatalf("RetryStart: %v", err)
	}
	if !c.Ready() || fin.starts != 1 || fin.finalizes != 2 {
		t.Fatalf("after retry: ready=%t starts=%d finalizes=%d", c.Ready(), fin.starts, fin.finalizes)
	}
}
