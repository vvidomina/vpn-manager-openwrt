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
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

type retainedComp struct {
	name     string
	order    *[]string
	startErr error
	stopErr  error
	retained bool
}

func (r *retainedComp) Name() string { return r.name }

func (r *retainedComp) Start(ctx context.Context) error {
	if r.startErr != nil {
		return r.startErr
	}
	if r.order != nil {
		*r.order = append(*r.order, "start:"+r.name)
	}
	return nil
}

func (r *retainedComp) Stop(ctx context.Context) error {
	if r.order != nil {
		*r.order = append(*r.order, "stop:"+r.name)
	}
	return r.stopErr
}

func (r *retainedComp) RetainOnFailure() bool { return r.retained }

type failingStateStore struct {
	inner    *state.Store
	failures int
	calls    int
}

func (f *failingStateStore) Set(s state.Snapshot) error {
	f.calls++
	if f.calls <= f.failures {
		return errors.New("state set failed")
	}
	return f.inner.Set(s)
}

func (f *failingStateStore) Snapshot() state.Snapshot { return f.inner.Snapshot() }

func newRetentionCore(t *testing.T, st StateStore, comps ...Component) *Core {
	t.Helper()
	cfg := config.Default()
	cfg.Intent = config.IntentDisabled
	log := logging.New(io.Discard, logging.LevelError)
	c := New(cfg, log, st, WithStopTimeout(200*time.Millisecond))
	for _, comp := range comps {
		if err := c.Register(comp); err != nil {
			t.Fatal(err)
		}
	}
	return c
}

func TestCoreRetentionRetainedStartLaterFails(t *testing.T) {
	st := state.NewStore()
	order := &[]string{}
	retained := &retainedComp{name: "retained", order: order, retained: true}
	bad := &fakeComp{name: "bad", order: order, startErr: vmerrors.New(vmerrors.CodeStorage, "test", "boom")}
	c := newRetentionCore(t, st, retained, bad)

	err := c.Start(context.Background())
	if err == nil {
		t.Fatal("expected startup error")
	}
	if c.Ready() {
		t.Fatal("core must not be ready")
	}
	want := []string{"start:retained"}
	if len(*order) != len(want) || (*order)[0] != want[0] {
		t.Fatalf("order = %v, want %v", *order, want)
	}
	// retained stays tracked; normal shutdown removes it.
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("stop: %v", err)
	}
	want2 := []string{"start:retained", "stop:retained"}
	if len(*order) != len(want2) {
		t.Fatalf("order = %v, want %v", *order, want2)
	}
	for i := range want2 {
		if (*order)[i] != want2[i] {
			t.Fatalf("order = %v, want %v", *order, want2)
		}
	}
}

func TestCoreRetentionStatePublicationFailureRollsBack(t *testing.T) {
	fss := &failingStateStore{inner: state.NewStore(), failures: 1}
	order := &[]string{}
	retained := &retainedComp{name: "retained", order: order, retained: true}
	c := newRetentionCore(t, fss, retained)

	err := c.Start(context.Background())
	if err == nil || err.Error() != "state set failed" {
		t.Fatalf("expected state set failure, got %v", err)
	}
	if c.Ready() {
		t.Fatal("core must not be ready")
	}
	// Full rollback: retained component is stopped even though retained.
	want := []string{"start:retained", "stop:retained"}
	if len(*order) != len(want) {
		t.Fatalf("order = %v, want %v", *order, want)
	}
	for i := range want {
		if (*order)[i] != want[i] {
			t.Fatalf("order = %v, want %v", *order, want)
		}
	}
	// started is empty; repeated stop is a no-op.
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("stop: %v", err)
	}
	if len(*order) != len(want) {
		t.Fatalf("repeated stop changed order: %v", *order)
	}
}

func TestCoreRetentionNonRetainedRolledBack(t *testing.T) {
	st := state.NewStore()
	order := &[]string{}
	ok := &fakeComp{name: "ok", order: order}
	bad := &fakeComp{name: "bad", order: order, startErr: vmerrors.New(vmerrors.CodeStorage, "test", "boom")}
	c := newRetentionCore(t, st, ok, bad)

	err := c.Start(context.Background())
	if err == nil {
		t.Fatal("expected startup error")
	}
	want := []string{"start:ok", "stop:ok"}
	if len(*order) != len(want) {
		t.Fatalf("order = %v, want %v", *order, want)
	}
	for i := range want {
		if (*order)[i] != want[i] {
			t.Fatalf("order = %v, want %v", *order, want)
		}
	}
}

func TestCoreRetentionNormalShutdownStopsRetained(t *testing.T) {
	st := state.NewStore()
	order := &[]string{}
	retained := &retainedComp{name: "retained", order: order, retained: true}
	c := newRetentionCore(t, st, retained)

	if err := c.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := c.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []string{"start:retained", "stop:retained"}
	if len(*order) != len(want) {
		t.Fatalf("order = %v, want %v", *order, want)
	}
	for i := range want {
		if (*order)[i] != want[i] {
			t.Fatalf("order = %v, want %v", *order, want)
		}
	}
}

func TestCoreRetentionShutdownAfterFailedStartupCleansRetained(t *testing.T) {
	st := state.NewStore()
	order := &[]string{}
	retained := &retainedComp{name: "retained", order: order, retained: true}
	bad := &fakeComp{name: "bad", order: order, startErr: vmerrors.New(vmerrors.CodeStorage, "test", "boom")}
	c := newRetentionCore(t, st, retained, bad)

	if err := c.Start(context.Background()); err == nil {
		t.Fatal("expected startup error")
	}
	if err := c.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	want := []string{"start:retained", "stop:retained"}
	if len(*order) != len(want) {
		t.Fatalf("order = %v, want %v", *order, want)
	}
	for i := range want {
		if (*order)[i] != want[i] {
			t.Fatalf("order = %v, want %v", *order, want)
		}
	}
}

func TestCoreRetentionCleanupErrorPropagated(t *testing.T) {
	st := state.NewStore()
	order := &[]string{}
	retained := &retainedComp{name: "retained", order: order, retained: true, stopErr: errors.New("stop boom")}
	c := newRetentionCore(t, st, retained)

	if err := c.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	err := c.Stop(context.Background())
	if err == nil || !strings.Contains(err.Error(), "stop boom") {
		t.Fatalf("expected stop error, got %v", err)
	}
}

func TestCoreRetentionRepeatedStopNoDuplicate(t *testing.T) {
	st := state.NewStore()
	order := &[]string{}
	retained := &retainedComp{name: "retained", order: order, retained: true}
	c := newRetentionCore(t, st, retained)

	if err := c.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := c.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	n := len(*order)
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("repeated stop: %v", err)
	}
	if len(*order) != n {
		t.Fatalf("repeated stop added calls: %v", *order)
	}
}

func TestCoreRetentionCancellationNoUnowned(t *testing.T) {
	st := state.NewStore()
	order := &[]string{}
	cancelled := &fakeComp{name: "cancelled", order: order, startErr: context.Canceled}
	c := newRetentionCore(t, st, cancelled)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := c.Start(ctx)
	if err == nil {
		t.Fatal("expected error")
	}
	// No started components remain.
	c.mu.Lock()
	n := len(c.started)
	c.mu.Unlock()
	if n != 0 {
		t.Fatalf("started not empty: %d", n)
	}
}

func TestCoreOwnershipRollbackCleanupFailureRetries(t *testing.T) {
	st := state.NewStore()
	order := &[]string{}
	ok := &retainedComp{name: "ok", order: order, retained: false, stopErr: errors.New("stop boom")}
	bad := &fakeComp{name: "bad", order: order, startErr: vmerrors.New(vmerrors.CodeStorage, "test", "start boom")}
	c := newRetentionCore(t, st, ok, bad)

	err := c.Start(context.Background())
	if err == nil || !strings.Contains(err.Error(), "start boom") || !strings.Contains(err.Error(), "stop boom") {
		t.Fatalf("expected startup and cleanup errors, got %v", err)
	}
	c.mu.Lock()
	if len(c.started) != 1 || c.started[0].Name() != "ok" {
		t.Fatalf("failed cleanup must remain owned: %v", c.started)
	}
	c.mu.Unlock()

	if err := c.Stop(context.Background()); err == nil || !strings.Contains(err.Error(), "stop boom") {
		t.Fatalf("first retry must fail: %v", err)
	}
	ok.stopErr = nil
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("second retry must succeed: %v", err)
	}
	c.mu.Lock()
	if len(c.started) != 0 {
		t.Fatalf("ownership must be released after success: %v", c.started)
	}
	c.mu.Unlock()
}

func TestCoreOwnershipStatePublicationCleanupFailureRetries(t *testing.T) {
	fss := &failingStateStore{inner: state.NewStore(), failures: 1}
	order := &[]string{}
	ok := &retainedComp{name: "ok", order: order, retained: true, stopErr: errors.New("stop boom")}
	c := newRetentionCore(t, fss, ok)

	err := c.Start(context.Background())
	if err == nil || !strings.Contains(err.Error(), "state set failed") || !strings.Contains(err.Error(), "stop boom") {
		t.Fatalf("expected publication and cleanup errors, got %v", err)
	}
	c.mu.Lock()
	if len(c.started) != 1 || c.started[0].Name() != "ok" {
		t.Fatalf("failed cleanup must remain owned: %v", c.started)
	}
	c.mu.Unlock()

	ok.stopErr = nil
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("retry must succeed: %v", err)
	}
	c.mu.Lock()
	if len(c.started) != 0 {
		t.Fatalf("ownership must be released after success: %v", c.started)
	}
	c.mu.Unlock()
}

func TestCoreOwnershipMultipleCleanupFailures(t *testing.T) {
	st := state.NewStore()
	order := &[]string{}
	a := &retainedComp{name: "a", order: order, retained: false, stopErr: errors.New("a stop boom")}
	b := &retainedComp{name: "b", order: order, retained: false, stopErr: errors.New("b stop boom")}
	bad := &fakeComp{name: "bad", order: order, startErr: vmerrors.New(vmerrors.CodeStorage, "test", "start boom")}
	c := newRetentionCore(t, st, a, b, bad)

	err := c.Start(context.Background())
	if err == nil || !strings.Contains(err.Error(), "a stop boom") || !strings.Contains(err.Error(), "b stop boom") {
		t.Fatalf("expected all cleanup errors, got %v", err)
	}
	c.mu.Lock()
	if len(c.started) != 2 || c.started[0].Name() != "a" || c.started[1].Name() != "b" {
		t.Fatalf("failed components must remain owned in order: %v", c.started)
	}
	c.mu.Unlock()

	a.stopErr = nil
	b.stopErr = nil
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("retry must succeed: %v", err)
	}
	c.mu.Lock()
	if len(c.started) != 0 {
		t.Fatalf("ownership must be released after success: %v", c.started)
	}
	c.mu.Unlock()
}

func TestCoreOwnershipCancellationRetry(t *testing.T) {
	st := state.NewStore()
	order := &[]string{}
	ok := &retainedComp{name: "ok", order: order, retained: false, stopErr: context.Canceled}
	bad := &fakeComp{name: "bad", order: order, startErr: vmerrors.New(vmerrors.CodeStorage, "test", "start boom")}
	c := newRetentionCore(t, st, ok, bad)

	if err := c.Start(context.Background()); err == nil {
		t.Fatal("expected startup error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.Stop(ctx); err == nil {
		t.Fatal("canceled stop must fail")
	}
	c.mu.Lock()
	if len(c.started) != 1 {
		t.Fatalf("ownership must remain after canceled stop: %v", c.started)
	}
	c.mu.Unlock()

	ok.stopErr = nil
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("retry with fresh context must succeed: %v", err)
	}
}

// uncomparableState holds mutable state for uncomparableComponent. The
// component value itself contains a slice, so its dynamic value is not
// comparable and cannot be used as a map key or compared directly.
type uncomparableState struct {
	startErr  error
	stopErr   error
	order     *[]string
	stopCalls int
}

type uncomparableComponent struct {
	name     string
	state    *uncomparableState
	values   []string
	retained bool
}

func newUncomparable(name string, retained bool, order *[]string, startErr, stopErr error) uncomparableComponent {
	return uncomparableComponent{
		name: name,
		state: &uncomparableState{
			startErr: startErr,
			stopErr:  stopErr,
			order:    order,
		},
		values:   []string{name},
		retained: retained,
	}
}

func (u uncomparableComponent) Name() string { return u.name }

func (u uncomparableComponent) Start(ctx context.Context) error {
	if u.state != nil && u.state.startErr != nil {
		return u.state.startErr
	}
	if u.state != nil && u.state.order != nil {
		*u.state.order = append(*u.state.order, "start:"+u.name)
	}
	return nil
}

func (u uncomparableComponent) Stop(ctx context.Context) error {
	if u.state != nil {
		u.state.stopCalls++
	}
	if u.state != nil && u.state.order != nil {
		*u.state.order = append(*u.state.order, "stop:"+u.name)
	}
	if u.state != nil {
		return u.state.stopErr
	}
	return nil
}

func (u uncomparableComponent) RetainOnFailure() bool { return u.retained }

func TestCoreOwnershipUncomparableRollbackCleanupFailure(t *testing.T) {
	st := state.NewStore()
	order := &[]string{}
	ok := newUncomparable("ok", false, order, nil, errors.New("stop boom"))
	bad := newUncomparable("bad", false, order, vmerrors.New(vmerrors.CodeStorage, "test", "start boom"), nil)
	c := newRetentionCore(t, st, ok, bad)

	err := c.Start(context.Background())
	if err == nil || !strings.Contains(err.Error(), "start boom") || !strings.Contains(err.Error(), "stop boom") {
		t.Fatalf("expected startup and cleanup errors, got %v", err)
	}
	c.mu.Lock()
	if len(c.started) != 1 || c.started[0].Name() != "ok" {
		t.Fatalf("failed cleanup must remain owned: %v", c.started)
	}
	c.mu.Unlock()

	if err := c.Stop(context.Background()); err == nil || !strings.Contains(err.Error(), "stop boom") {
		t.Fatalf("first retry must fail: %v", err)
	}
	ok.state.stopErr = nil
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("second retry must succeed: %v", err)
	}
	c.mu.Lock()
	if len(c.started) != 0 {
		t.Fatalf("ownership must be released after success: %v", c.started)
	}
	c.mu.Unlock()
}

func TestCoreOwnershipUncomparableMultiple(t *testing.T) {
	st := state.NewStore()
	order := &[]string{}
	a := newUncomparable("a", false, order, nil, errors.New("a stop boom"))
	b := newUncomparable("b", false, order, nil, errors.New("b stop boom"))
	bad := newUncomparable("bad", false, order, vmerrors.New(vmerrors.CodeStorage, "test", "start boom"), nil)
	c := newRetentionCore(t, st, a, b, bad)

	err := c.Start(context.Background())
	if err == nil {
		t.Fatal("expected startup error")
	}
	if !errors.Is(err, bad.state.startErr) {
		t.Fatalf("expected joined error to contain startup error: %v", err)
	}
	if !errors.Is(err, a.state.stopErr) {
		t.Fatalf("expected joined error to contain a cleanup error: %v", err)
	}
	if !errors.Is(err, b.state.stopErr) {
		t.Fatalf("expected joined error to contain b cleanup error: %v", err)
	}
	c.mu.Lock()
	if len(c.started) != 2 || c.started[0].Name() != "a" || c.started[1].Name() != "b" {
		t.Fatalf("failed components must remain owned in order: %v", c.started)
	}
	c.mu.Unlock()

	a.state.stopErr = nil
	if err := c.Stop(context.Background()); err == nil || !strings.Contains(err.Error(), "b stop boom") {
		t.Fatalf("partial retry must fail: %v", err)
	}
	c.mu.Lock()
	if len(c.started) != 1 || c.started[0].Name() != "b" {
		t.Fatalf("successfully cleaned component must be removed: %v", c.started)
	}
	c.mu.Unlock()

	b.state.stopErr = nil
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("final retry must succeed: %v", err)
	}
	c.mu.Lock()
	if len(c.started) != 0 {
		t.Fatalf("ownership must be released after success: %v", c.started)
	}
	c.mu.Unlock()
}

func TestCoreOwnershipUncomparableCleanupOrder(t *testing.T) {
	st := state.NewStore()
	order := &[]string{}
	a := newUncomparable("a", false, order, nil, errors.New("a stop boom"))
	b := newUncomparable("b", false, order, nil, errors.New("b stop boom"))
	bad := newUncomparable("bad", false, order, vmerrors.New(vmerrors.CodeStorage, "test", "start boom"), nil)
	c := newRetentionCore(t, st, a, b, bad)

	if err := c.Start(context.Background()); err == nil {
		t.Fatal("expected startup error")
	}
	want := []string{"start:a", "start:b", "stop:b", "stop:a"}
	if len(*order) != len(want) {
		t.Fatalf("order = %v, want %v", *order, want)
	}
	for i := range want {
		if (*order)[i] != want[i] {
			t.Fatalf("order = %v, want %v", *order, want)
		}
	}
}

func TestCoreOwnershipUncomparableRetryable(t *testing.T) {
	st := state.NewStore()
	order := &[]string{}
	a := newUncomparable("a", false, order, nil, errors.New("a stop boom"))
	c := newRetentionCore(t, st, a)

	if err := c.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := c.Stop(context.Background()); err == nil {
		t.Fatal("expected stop failure")
	}
	callsAfterFirst := a.state.stopCalls
	if callsAfterFirst != 1 {
		t.Fatalf("stop calls = %d, want 1", callsAfterFirst)
	}

	a.state.stopErr = nil
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("retry must succeed: %v", err)
	}
	if a.state.stopCalls != callsAfterFirst+1 {
		t.Fatalf("retry did not call Stop: %d", a.state.stopCalls)
	}

	callsAfterSuccess := a.state.stopCalls
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("repeated stop: %v", err)
	}
	if a.state.stopCalls != callsAfterSuccess {
		t.Fatalf("repeated stop added calls: %d", a.state.stopCalls)
	}

	c.mu.Lock()
	if len(c.started) != 0 {
		t.Fatalf("ownership must be released after success: %v", c.started)
	}
	c.mu.Unlock()
}

func TestCoreOwnershipUncomparableStatePublicationFailure(t *testing.T) {
	fss := &failingStateStore{inner: state.NewStore(), failures: 1}
	order := &[]string{}
	ok := newUncomparable("ok", true, order, nil, errors.New("stop boom"))
	c := newRetentionCore(t, fss, ok)

	err := c.Start(context.Background())
	if err == nil || !strings.Contains(err.Error(), "state set failed") || !strings.Contains(err.Error(), "stop boom") {
		t.Fatalf("expected publication and cleanup errors, got %v", err)
	}
	c.mu.Lock()
	if len(c.started) != 1 || c.started[0].Name() != "ok" {
		t.Fatalf("failed cleanup must remain owned: %v", c.started)
	}
	c.mu.Unlock()

	ok.state.stopErr = nil
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("retry must succeed: %v", err)
	}
	c.mu.Lock()
	if len(c.started) != 0 {
		t.Fatalf("ownership must be released after success: %v", c.started)
	}
	c.mu.Unlock()
}

type lifecycleComp struct {
	name       string
	order      *[]string
	startErr   error
	stopErr    error
	startCalls int
	stopCalls  int
	retained   bool
}

func (l *lifecycleComp) Name() string { return l.name }

func (l *lifecycleComp) Start(ctx context.Context) error {
	l.startCalls++
	if l.order != nil {
		*l.order = append(*l.order, "start:"+l.name)
	}
	return l.startErr
}

func (l *lifecycleComp) Stop(ctx context.Context) error {
	l.stopCalls++
	if l.order != nil {
		*l.order = append(*l.order, "stop:"+l.name)
	}
	return l.stopErr
}

func (l *lifecycleComp) RetainOnFailure() bool { return l.retained }

func TestCoreLifecycleFailedStopRejectsStartThenRetrySucceeds(t *testing.T) {
	st := state.NewStore()
	order := &[]string{}
	a := &lifecycleComp{name: "a", order: order}
	b := &lifecycleComp{name: "b", order: order, stopErr: errors.New("b stop boom")}
	c := newRetentionCore(t, st, a, b)

	if err := c.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	startCallsA := a.startCalls
	startCallsB := b.startCalls

	err := c.Stop(context.Background())
	if err == nil || !strings.Contains(err.Error(), "b stop boom") {
		t.Fatalf("expected cleanup error, got %v", err)
	}
	c.mu.Lock()
	if len(c.started) != 1 || c.started[0].Name() != "b" {
		t.Fatalf("failed component must remain owned: %v", c.started)
	}
	c.mu.Unlock()
	if a.stopCalls != 1 || b.stopCalls != 1 {
		t.Fatalf("stop calls a=%d b=%d", a.stopCalls, b.stopCalls)
	}

	err = c.Start(context.Background())
	if err == nil || !vmerrors.Is(err, vmerrors.CodeInvalidState) {
		t.Fatalf("expected start rejection, got %v", err)
	}
	if !strings.Contains(err.Error(), "cleanup") {
		t.Fatalf("expected cleanup-incomplete diagnostic, got %v", err)
	}
	if a.startCalls != startCallsA || b.startCalls != startCallsB {
		t.Fatalf("start was retried during rejection: a=%d b=%d", a.startCalls, b.startCalls)
	}
	c.mu.Lock()
	if len(c.started) != 1 || c.started[0].Name() != "b" {
		t.Fatalf("ownership lost after rejected start: %v", c.started)
	}
	c.mu.Unlock()

	b.stopErr = nil
	if err := c.Stop(context.Background()); err != nil {
		t.Fatalf("retry must succeed: %v", err)
	}
	if b.stopCalls != 2 {
		t.Fatalf("failed cleanup not retried: %d", b.stopCalls)
	}
	if a.stopCalls != 1 {
		t.Fatalf("successful cleanup repeated: %d", a.stopCalls)
	}
	c.mu.Lock()
	if len(c.started) != 0 {
		t.Fatalf("ownership not cleared: %v", c.started)
	}
	c.mu.Unlock()

	if err := c.Start(context.Background()); err != nil {
		t.Fatalf("start after cleanup must succeed: %v", err)
	}
	if a.startCalls != startCallsA+1 || b.startCalls != startCallsB+1 {
		t.Fatalf("new lifecycle not started: a=%d b=%d", a.startCalls, b.startCalls)
	}
}
