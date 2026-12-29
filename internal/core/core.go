// Package core — daemon core: initialization order, component lifecycle,
// serialization of change operations and state publication. The core makes no
// system changes itself; those are owned by the stage 3 modules.
//
// Panic boundaries. A panic in a synchronous component lifecycle call is
// caught at the core boundary and converted into a typed internal error, and
// the state is published as DEGRADED. recover applies only to the goroutine
// where the panic occurred: a panic in a component's own goroutine is not
// caught by this boundary (a Go limitation, not a core behavior).
package core

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/logging"
	"github.com/vvidomina/vpn-manager-openwrt/internal/state"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// StateStore is the minimal state publication surface used by the Core. It is
// an interface so focused tests can substitute a deterministic failing store
// without changing production callers, which pass *state.Store.
type StateStore interface {
	Set(state.Snapshot) error
	Snapshot() state.Snapshot
}

// Component is an internal daemon component.
type Component interface {
	Name() string
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

// RetainedComponent is an optional component interface. A component that
// implements it and returns true is not rolled back during a failed startup,
// so resources it applied (such as a protective fallback policy) remain owned
// and recoverable while the daemon stays in diagnostic mode. The component is
// still stopped during a later normal daemon shutdown.
type RetainedComponent interface {
	RetainOnFailure() bool
}

// StartupFinalizer is an optional component interface. Core invokes it after
// every component has started and before operational readiness is published.
// A finalizer failure keeps component ownership and the management plane
// intact, withdraws readiness and requires an explicit RetryStart; RetryStart
// then retries only the finalizer without starting components again.
type StartupFinalizer interface {
	FinalizeStartup(ctx context.Context) error
}

// Operation states of a long operation (document 12 section 3.13). One
// operation slot exists: the Core refuses a parallel operation and keeps the
// last finished record for status queries.
const (
	OpRunning   = "running"
	OpCompleted = "completed"
	OpFailed    = "failed"
)

// errLifecycleStale is returned when shutdown or a newer lifecycle operation
// invalidated the publication or result of an obsolete operation.
var errLifecycleStale = vmerrors.New(vmerrors.CodeInvalidState, "core.lifecycle",
	"lifecycle operation was superseded by shutdown")

// OperationStatus is the published view of one long operation. Progress is a
// percentage; Error is a secret-free message.
type OperationStatus struct {
	ID       string
	Type     string
	Phase    string
	State    string
	Progress int
	Error    string
}

// lifeHandle tracks one in-flight Core lifecycle operation. It is used to
// cancel, await and invalidate stale work when another lifecycle operation
// (in particular shutdown) supersedes it.
type lifeHandle struct {
	gen    uint64
	kind   string
	cancel context.CancelFunc
	done   chan struct{}
}

// Core is the lifecycle coordinator.
type Core struct {
	cfg           config.Config
	log           logging.Logger
	state         StateStore
	now           func() time.Time
	stopT         time.Duration
	cfgState      state.ConfigState
	cfgErr        string
	runtimeErr    string
	recoveryBlock string

	mu                 sync.RWMutex
	components         []Component
	started            []Component
	startedIdx         []int // registration index of each started/retained component
	failedIdx          int   // registration index of the component whose Start failed; -1 when none
	running            bool
	ready              bool
	startupPending     bool
	op                 OperationStatus
	opToken            string
	opSeq              int
	lifecycleGen       uint64
	currentLife        *lifeHandle
	stopLife           *lifeHandle
	shuttingDown       bool
	shutdownIncomplete bool
	// shutdownDegraded records that an authoritative timeout or cleanup-error
	// snapshot has been published for the current shutdown and must not be
	// replaced by a generic shutting-down snapshot.
	shutdownDegraded bool
	pendingState     *state.Snapshot
	pubToken         chan struct{}
}

// Option configures the core.
type Option func(*Core)

// WithClock substitutes the clock (tests).
func WithClock(now func() time.Time) Option { return func(c *Core) { c.now = now } }

// WithStopTimeout sets the component stop timeout.
func WithStopTimeout(d time.Duration) Option { return func(c *Core) { c.stopT = d } }

// WithConfigState passes the configuration load result: ConfigInvalid puts the
// core into diagnostic mode without readiness and without change operations.
func WithConfigState(cs state.ConfigState, reason string) Option {
	return func(c *Core) {
		c.cfgState = cs
		c.cfgErr = reason
	}
}

// WithRuntimeError marks the runtime storage as unavailable. The core stays in
// a diagnostic DEGRADED state, never reports readiness and never lets intent
// logic treat the system as operational (H-09).
func WithRuntimeError(reason string) Option {
	return func(c *Core) { c.runtimeErr = reason }
}

// New creates the core.
func New(cfg config.Config, log logging.Logger, st StateStore, opts ...Option) *Core {
	c := &Core{
		cfg:      cfg,
		log:      log,
		state:    st,
		now:      time.Now,
		stopT:    5 * time.Second,
		cfgState: state.ConfigSaved,
		pubToken: make(chan struct{}, 1),
	}
	c.pubToken <- struct{}{}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Register adds a component. Registration after start is forbidden.
func (c *Core) Register(comp Component) error {
	if comp == nil {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "core.register", "пустой компонент")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running || c.shuttingDown {
		return vmerrors.New(vmerrors.CodeInvalidState, "core.register", "регистрация после старта запрещена")
	}
	for _, existing := range c.components {
		if existing.Name() == comp.Name() {
			return vmerrors.New(vmerrors.CodeConflict, "core.register", "компонент уже зарегистрирован: "+comp.Name())
		}
	}
	c.components = append(c.components, comp)
	return nil
}

// Start initializes components in registration order and publishes state.
//
// Invalid configuration does not terminate the daemon: the core stays running
// in a diagnostically reachable state (config=Invalid, DEGRADED/CONFIG_STALE),
// readiness is not published and change operations are refused. A component
// start error or panic also leaves the core running in DEGRADED; the caller
// must not terminate the process because of this error.
//
// Operational readiness is published only after every StartupFinalizer
// succeeds. A finalizer failure preserves the started components and their
// ownership, withdraws readiness and requires explicit RetryStart recovery.
func (c *Core) Start(ctx context.Context) error { return c.start(ctx, false) }

// RetryStart is the explicit recovery continuation. After a failed component
// startup with no owned components it resumes the ordered startup. After a
// failed startup finalization it retries only the finalizers against the
// already-started component set, without starting any component again. It
// refuses while the daemon is ready or cleanup ownership is incomplete.
func (c *Core) RetryStart(ctx context.Context) error { return c.start(ctx, true) }

func (c *Core) start(ctx context.Context, retry bool) error {
	h, opCtx, err := c.beginStartLife(ctx)
	if err != nil {
		return err
	}
	defer c.endLife(h)
	ctx = opCtx
	c.mu.Lock()
	if !c.lifeCurrentLocked(h) {
		c.mu.Unlock()
		return errLifecycleStale
	}
	if retry && c.running && !c.ready && c.startupPending && len(c.started) > 0 {
		c.mu.Unlock()
		return c.retryFinalization(ctx, h)
	}
	resuming := false
	if c.running {
		if !retry || c.ready || c.startupPending {
			c.mu.Unlock()
			return vmerrors.New(vmerrors.CodeInvalidState, "core.start", "ядро уже запущено")
		}
		if len(c.started) > 0 {
			// A component start failed while retained ownership stayed in
			// Core (for example the protective fallback). Explicit recovery
			// resumes the ordered startup without starting an owned component
			// again and without discarding that ownership.
			resuming = true
		}
	} else if len(c.started) > 0 {
		// A previous lifecycle still has components that were not stopped
		// successfully. Starting now would discard retained ownership and
		// could overlap with components that are still running.
		c.mu.Unlock()
		return vmerrors.New(vmerrors.CodeInvalidState, "core.start",
			"cleanup of previous lifecycle is incomplete (очистка не завершена)")
	}
	if retry {
		// The explicit recovery succeeded before the caller resumes startup.
		c.recoveryBlock = ""
	}
	if !resuming {
		c.running = true
		c.started = nil
		c.startedIdx = nil
		c.failedIdx = -1
		c.startupPending = false
	} else if len(c.startedIdx) != len(c.started) {
		// Ownership cannot be mapped to registration order: refuse instead of
		// guessing and starting a component twice.
		c.mu.Unlock()
		return vmerrors.New(vmerrors.CodeInvalidState, "core.start",
			"partial startup ownership cannot be resumed safely")
	}
	comps := append([]Component(nil), c.components...)
	owned := make(map[int]bool, len(c.startedIdx))
	for _, idx := range c.startedIdx {
		owned[idx] = true
	}
	failedIdx := c.failedIdx
	cfgState, cfgErr := c.cfgState, c.cfgErr
	intentEnabled := c.cfg.Intent == config.IntentEnabled
	c.mu.Unlock()

	if !resuming && cfgState == state.ConfigInvalid {
		snap := state.NewSnapshot(cfgState, cfgErr, intentEnabled, c.now())
		if err := c.publishGuarded(ctx, snap, func() bool { return c.lifeCurrentLocked(h) }); err != nil {
			return err
		}
		c.log.Error("конфигурация невалидна: демон остаётся в диагностическом режиме",
			"config", string(cfgState), "error", cfgErr)
		return vmerrors.New(vmerrors.CodeValidation, "core.start",
			"невалидная конфигурация: "+cfgErr)
	}

	runtimeErr := c.runtimeErr
	if !resuming && runtimeErr != "" {
		// Runtime storage is unavailable: the daemon stays reachable for
		// diagnostics but is not operational and does not fall back to
		// another directory.
		reason := "RUNTIME_UNAVAILABLE: " + runtimeErr
		snap := state.Degraded(cfgState, cfgErr, reason, intentEnabled, c.now())
		if err := c.publishGuarded(ctx, snap, func() bool { return c.lifeCurrentLocked(h) }); err != nil {
			return err
		}
		c.mu.Lock()
		if c.lifeCurrentLocked(h) {
			c.ready = false
		}
		c.mu.Unlock()
		c.log.Error("runtime storage is unavailable: daemon is not ready", "error", runtimeErr)
		return vmerrors.New(vmerrors.CodeStorage, "core.start", runtimeErr)
	}

	for i, comp := range comps {
		if resuming && owned[i] && i != failedIdx {
			// The component is still owned from the interrupted startup and
			// already started successfully. The failed component itself is
			// retried below without duplicating its ownership record.
			continue
		}
		// A displaced or shutting-down lifecycle must not initiate another
		// component Start, even if a previous delayed Start has not returned.
		if !c.lifeCurrent(h) {
			c.mu.Lock()
			c.running = false
			c.ready = false
			c.mu.Unlock()
			return errLifecycleStale
		}
		if err := c.safeStart(ctx, comp); err != nil {
			c.log.Error("компонент не запущен", "component", comp.Name(), "error", err)
			// A retained component keeps its applied resources (for example the
			// startup protective fallback) while the daemon stays available for
			// diagnostics; it is tracked for cleanup on a later normal shutdown.
			// Retention is based on the component's own reported state, not on
			// the fact that Start was entered: a retained component that failed
			// before applying its protected resources is not retained.
			if rc, ok := comp.(RetainedComponent); ok && rc.RetainOnFailure() {
				c.mu.Lock()
				if !(resuming && owned[i]) {
					c.started = append(c.started, comp)
					c.startedIdx = append(c.startedIdx, i)
				}
				c.failedIdx = i
				c.mu.Unlock()
			} else {
				c.mu.Lock()
				c.failedIdx = i
				c.mu.Unlock()
			}
			stopErr := c.closeStarted(ctx, h, true)
			reason := "DEGRADED: компонент " + comp.Name() + " не запущен: " + err.Error()
			if stopErr != nil {
				reason += "; остановка запущенных компонентов: " + stopErr.Error()
			}
			snap := state.Degraded(cfgState, cfgErr, reason, intentEnabled, c.now())
			if pubErr := c.publishGuarded(ctx, snap, func() bool { return c.lifeCurrentLocked(h) }); pubErr != nil && pubErr != errLifecycleStale {
				c.log.Error("состояние деградации не опубликовано", "error", pubErr)
			}
			c.mu.Lock()
			if c.lifeCurrentLocked(h) {
				c.ready = false
			}
			c.mu.Unlock()
			if code := vmerrors.CodeOf(err); code != "" {
				return errors.Join(err, stopErr)
			}
			return errors.Join(vmerrors.Wrap(vmerrors.CodeInternal, "core.start."+comp.Name(), err), stopErr)
		}
		c.mu.Lock()
		// Ownership is recorded even when shutdown already superseded this
		// start: Stop must not lose a component that actually started. A
		// retained component that is retried already has its ownership record.
		if !(resuming && owned[i]) {
			c.started = append(c.started, comp)
			c.startedIdx = append(c.startedIdx, i)
		}
		if c.failedIdx == i {
			c.failedIdx = -1
		}
		c.mu.Unlock()
		c.log.Debug("компонент запущен", "component", comp.Name())
		// A delayed Start that completed after displacement must not initiate
		// the next component. Ownership above remains recorded; endLife closes
		// the handle so a waiting Stop can finish cleanup.
		if !c.lifeCurrent(h) {
			c.mu.Lock()
			c.running = false
			c.ready = false
			c.mu.Unlock()
			return errLifecycleStale
		}
	}

	// A resumed startup restarts components in registration order after a
	// retained component. Keep ownership in registration order so shutdown
	// stops components in the approved reverse order.
	c.mu.Lock()
	if len(c.startedIdx) == len(c.started) {
		for i := 1; i < len(c.startedIdx); i++ {
			for j := i; j > 0 && c.startedIdx[j] < c.startedIdx[j-1]; j-- {
				c.startedIdx[j], c.startedIdx[j-1] = c.startedIdx[j-1], c.startedIdx[j]
				c.started[j], c.started[j-1] = c.started[j-1], c.started[j]
			}
		}
	}
	c.mu.Unlock()

	// Final runtime reconciliation is part of startup. Readiness stays
	// unpublished until every finalizer succeeds. On failure the started
	// components remain owned: stopping them could remove protective policy or
	// active interception and expose an implicit DIRECT path. Explicit
	// RetryStart retries only this finalization step.
	if err := c.runStartupFinalizers(ctx, h); err != nil {
		c.mu.Lock()
		if !c.lifeCurrentLocked(h) {
			c.mu.Unlock()
			return err
		}
		c.startupPending = true
		c.ready = false
		preserveReason := ctx.Err() != nil && c.recoveryBlock != ""
		c.mu.Unlock()
		c.log.Error("startup finalization failed: component ownership retained without readiness",
			"error", err)
		if !preserveReason {
			_ = c.RecoveryFail("startup finalization failed: " + err.Error())
		}
		if code := vmerrors.CodeOf(err); code != "" {
			return err
		}
		return vmerrors.Wrap(vmerrors.CodeInternal, "core.finalize", err)
	}

	snap := state.NewSnapshot(cfgState, cfgErr, intentEnabled, c.now())
	if err := c.publishGuarded(ctx, snap, func() bool { return c.lifeCurrentLocked(h) }); err != nil {
		c.mu.Lock()
		stale := !c.lifeCurrentLocked(h)
		c.mu.Unlock()
		if stale {
			return err
		}
		// Final state publication failed after all components reported
		// success. Roll back every started component, including retained
		// ones: by this point a retained component may have progressed
		// beyond its protective fallback (for example to Capture), so
		// preserving it would leave an active, undocumented policy state.
		// Retention applies only to component-start rollback, not here.
		stopErr := c.closeStarted(ctx, h, false)
		c.mu.Lock()
		if c.lifeCurrentLocked(h) {
			c.ready = false
		}
		c.mu.Unlock()
		return errors.Join(err, stopErr)
	}

	c.mu.Lock()
	if !c.lifeCurrentLocked(h) {
		c.mu.Unlock()
		return errLifecycleStale
	}
	c.ready = true
	c.startupPending = false
	c.recoveryBlock = ""
	c.failedIdx = -1
	c.mu.Unlock()
	if !c.isShuttingDown() {
		c.logReady(len(comps), intentEnabled, cfgState)
	}
	return nil
}

// runStartupFinalizers runs every registered StartupFinalizer in registration
// order. Panics are converted into typed errors at this boundary.
func (c *Core) runStartupFinalizers(ctx context.Context, h *lifeHandle) error {
	c.mu.RLock()
	if !c.lifeCurrentLocked(h) {
		c.mu.RUnlock()
		return errLifecycleStale
	}
	comps := append([]Component(nil), c.started...)
	c.mu.RUnlock()
	for _, comp := range comps {
		c.mu.RLock()
		if !c.lifeCurrentLocked(h) {
			c.mu.RUnlock()
			return errLifecycleStale
		}
		c.mu.RUnlock()
		finalizer, ok := comp.(StartupFinalizer)
		if !ok {
			continue
		}
		if err := c.safeFinalize(ctx, comp, finalizer); err != nil {
			return err
		}
	}
	return nil
}

func (c *Core) safeFinalize(ctx context.Context, comp Component, finalizer StartupFinalizer) (err error) {
	defer func() {
		if r := recover(); r != nil {
			c.log.Error("component startup finalization panicked",
				"component", comp.Name(), "panic", fmt.Sprint(r))
			err = panicError("core.finalize."+comp.Name(), comp.Name(), r)
		}
	}()
	return finalizer.FinalizeStartup(ctx)
}

// retryFinalization retries startup finalization for the existing started
// component set after explicit recovery. Components are not started again and
// ownership is not changed. Readiness is published only after success.
func (c *Core) retryFinalization(ctx context.Context, h *lifeHandle) error {
	if err := ctx.Err(); err != nil {
		return vmerrors.Wrap(vmerrors.CodeTimeout, "core.finalize", err)
	}
	c.mu.RLock()
	if !c.lifeCurrentLocked(h) {
		c.mu.RUnlock()
		return errLifecycleStale
	}
	c.mu.RUnlock()
	if err := c.runStartupFinalizers(ctx, h); err != nil {
		c.mu.Lock()
		if !c.lifeCurrentLocked(h) {
			c.mu.Unlock()
			return err
		}
		c.startupPending = true
		c.ready = false
		preserveReason := ctx.Err() != nil && c.recoveryBlock != ""
		c.mu.Unlock()
		c.log.Error("startup finalization retry failed: component ownership retained without readiness",
			"error", err)
		if !preserveReason {
			_ = c.RecoveryFail("startup finalization failed: " + err.Error())
		}
		if code := vmerrors.CodeOf(err); code != "" {
			return err
		}
		return vmerrors.Wrap(vmerrors.CodeInternal, "core.finalize", err)
	}
	if err := ctx.Err(); err != nil {
		// Cancellation during an explicit retry aborts readiness publication
		// without clearing ownership or overwriting the existing degraded
		// reason. Shutdown is still synchronized by the lifecycle guard.
		c.mu.Lock()
		if !c.lifeCurrentLocked(h) {
			c.mu.Unlock()
			return vmerrors.Wrap(vmerrors.CodeTimeout, "core.finalize", err)
		}
		c.startupPending = true
		c.ready = false
		c.mu.Unlock()
		c.repairCanceledRetryState(h)
		return vmerrors.Wrap(vmerrors.CodeTimeout, "core.finalize", err)
	}
	c.mu.RLock()
	if !c.lifeCurrentLocked(h) {
		c.mu.RUnlock()
		return errLifecycleStale
	}
	cfgState, cfgErr := c.cfgState, c.cfgErr
	intentEnabled := c.cfg.Intent == config.IntentEnabled
	c.mu.RUnlock()
	guard := func() bool { return c.lifeCurrentLocked(h) }
	snap := state.NewSnapshot(cfgState, cfgErr, intentEnabled, c.now())
	if err := c.publishGuarded(ctx, snap, guard); err != nil {
		if ctx.Err() != nil {
			c.mu.Lock()
			if c.lifeCurrentLocked(h) {
				c.startupPending = true
				c.ready = false
			}
			c.mu.Unlock()
			c.repairCanceledRetryState(h)
			return vmerrors.Wrap(vmerrors.CodeTimeout, "core.finalize", ctx.Err())
		}
		c.mu.Lock()
		if !c.lifeCurrentLocked(h) {
			c.mu.Unlock()
			return err
		}
		c.startupPending = true
		c.ready = false
		c.mu.Unlock()
		_ = c.RecoveryFail("ready state publication failed: " + err.Error())
		return err
	}
	if ctx.Err() != nil {
		// Publication completed after cancellation. Do not publish READY;
		// repair the StateStore with the authoritative degraded state.
		c.mu.Lock()
		if c.lifeCurrentLocked(h) {
			c.startupPending = true
			c.ready = false
		}
		c.mu.Unlock()
		c.repairCanceledRetryState(h)
		return vmerrors.Wrap(vmerrors.CodeTimeout, "core.finalize", ctx.Err())
	}
	c.mu.Lock()
	if !c.lifeCurrentLocked(h) {
		c.mu.Unlock()
		return errLifecycleStale
	}
	c.startupPending = false
	c.recoveryBlock = ""
	c.ready = true
	count := len(c.started)
	c.mu.Unlock()
	if !c.isShuttingDown() {
		c.logReady(count, intentEnabled, cfgState)
	}
	return nil
}

func (c *Core) logReady(components int, intentEnabled bool, cfgState state.ConfigState) {
	intentText := string(config.IntentDisabled)
	if intentEnabled {
		intentText = string(config.IntentEnabled)
	}
	c.log.Info("ядро готово", "components", components, "intent", intentText, "config", string(cfgState))
}

// Ready reports whether framework startup completed with valid configuration.
func (c *Core) Ready() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ready
}

// ConfigStatus returns the configuration state and the reason it is invalid.
func (c *Core) ConfigStatus() (state.ConfigState, string) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cfgState, c.cfgErr
}

// SetIntent publishes the user intent changed by a completed engine operation.
// The state is derived by the same rules as at start: an enabled intent yields
// STARTING because no other signal is observed yet, and a disabled intent yields
// DISABLED_BY_USER. Without this update the status would contradict a running
// process.
func (c *Core) SetIntent(ctx context.Context, enabled bool) error {
	if err := ctx.Err(); err != nil {
		return vmerrors.Wrap(vmerrors.CodeTimeout, "core.intent", err)
	}
	c.mu.Lock()
	if c.shuttingDown {
		c.mu.Unlock()
		return vmerrors.New(vmerrors.CodeInvalidState, "core.intent", "daemon is shutting down")
	}
	if c.recoveryBlock != "" {
		c.mu.Unlock()
		return vmerrors.New(vmerrors.CodeInvalidState, "core.intent",
			"transaction recovery failure must be resolved before intent changes")
	}
	if enabled {
		c.cfg.Intent = config.IntentEnabled
	} else {
		c.cfg.Intent = config.IntentDisabled
	}
	snap := state.NewSnapshot(c.cfgState, c.cfgErr, enabled, c.now())
	c.mu.Unlock()
	return c.publishGuarded(ctx, snap, func() bool {
		return !c.shuttingDown && c.recoveryBlock == ""
	})
}

// Stop stops components in reverse order. It is idempotent after a successful
// cleanup and retryable after a failed or timed-out shutdown. Stop owns the
// shutdown gate from admission until cleanup completes successfully, so a new
// Start or RetryStart cannot supersede or cancel cleanup. Concurrent Stop calls
// wait for the active Stop instead of starting a second cleanup.
func (c *Core) Stop(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	for {
		c.mu.Lock()
		if active := c.stopLife; active != nil {
			c.mu.Unlock()
			if !c.waitDone(active.done, ctx, c.stopT) {
				cause := context.DeadlineExceeded
				if err := ctx.Err(); err != nil {
					cause = err
				}
				return vmerrors.Wrap(vmerrors.CodeTimeout, "core.stop", cause)
			}
			continue
		}
		if !c.shuttingDown && !c.running && len(c.started) == 0 && c.currentLife == nil {
			c.mu.Unlock()
			_ = c.setPendingShutdownState(state.Snapshot{
				State:  state.StateUnknown,
				Reason: "демон остановлен",
			})
			c.log.Info("ядро остановлено")
			return nil
		}

		// Admit shutdown atomically: the shutdown gate and the stop handle are
		// installed under one critical section, so no concurrent Start or
		// RetryStart can pass admission or replace shutdown ownership.
		c.shuttingDown = true
		c.shutdownIncomplete = true
		c.lifecycleGen++
		gen := c.lifecycleGen
		stopCtx, cancel := context.WithCancel(ctx)
		h := &lifeHandle{gen: gen, kind: "stop", cancel: cancel, done: make(chan struct{})}
		c.stopLife = h
		work := c.currentLife
		c.mu.Unlock()

		if work != nil {
			work.cancel()
			if !c.waitDone(work.done, ctx, c.stopT) {
				cause := context.DeadlineExceeded
				if err := ctx.Err(); err != nil {
					cause = err
				}
				// Record the authoritative timeout state before releasing the
				// stop handle, so a concurrent Stop cannot complete and publish a
				// new terminal state before this timeout result is recorded.
				c.recordShutdownTimeout("DEGRADED: shutdown timed out before lifecycle operation completed")
				c.finishStop(h)
				return vmerrors.Wrap(vmerrors.CodeTimeout, "core.stop", cause)
			}
		}

		c.mu.Lock()
		if !c.running && len(c.started) == 0 {
			c.running = false
			c.ready = false
			c.startupPending = false
			c.mu.Unlock()
			stopped := state.Snapshot{State: state.StateUnknown, Reason: "демон остановлен"}
			if setErr := c.publishTerminal(ctx, stopped); setErr != nil {
				c.finishStop(h)
				return setErr
			}
			c.clearShutdown()
			c.finishStop(h)
			c.log.Info("ядро остановлено")
			return nil
		}
		c.running = false
		c.ready = false
		c.startupPending = false
		c.mu.Unlock()

		stopErr := c.closeStarted(stopCtx, nil, false)
		if stopErr != nil {
			reason := "DEGRADED: остановка компонентов завершилась с ошибкой: " + stopErr.Error()
			c.mu.Lock()
			c.shutdownDegraded = true
			snap := c.degradedSnapshotLocked(reason, c.cfg.Intent == config.IntentEnabled)
			c.mu.Unlock()
			if pubErr := c.setPendingShutdownState(snap); pubErr != nil {
				c.log.Error("состояние деградации не опубликовано", "error", pubErr)
			}
			c.finishStop(h)
			return stopErr
		}

		stopped := state.Snapshot{State: state.StateUnknown, Reason: "демон остановлен"}
		if setErr := c.publishTerminal(ctx, stopped); setErr != nil {
			c.finishStop(h)
			return setErr
		}
		c.clearShutdown()
		c.finishStop(h)
		c.log.Info("ядро остановлено")
		return nil
	}
}

func (c *Core) recordShutdownTimeout(reason string) {
	c.mu.Lock()
	c.running = false
	c.ready = false
	c.shutdownIncomplete = true
	c.shutdownDegraded = true
	snap := c.degradedSnapshotLocked(reason, c.cfg.Intent == config.IntentEnabled)
	c.mu.Unlock()
	if err := c.setPendingShutdownState(snap); err != nil {
		c.log.Error("состояние таймаута остановки не опубликовано", "error", err)
	}
}

// repairCanceledRetryState publishes the authoritative degraded recovery state
// after an explicit RetryStart loses authorization through cancellation or
// displacement. It never overwrites shutdown or a newer lifecycle owner.
func (c *Core) repairCanceledRetryState(h *lifeHandle) {
	if c.isShuttingDown() {
		return
	}
	c.mu.Lock()
	owned := c.lifeCurrentLocked(h)
	cfgState, cfgErr := c.cfgState, c.cfgErr
	intentEnabled := c.cfg.Intent == config.IntentEnabled
	reason := c.recoveryBlock
	if reason == "" {
		reason = "startup finalization canceled"
	}
	c.mu.Unlock()
	if !owned {
		return
	}
	guard := func() bool { return c.lifeCurrentLocked(h) && !c.shuttingDown }
	snap := state.Degraded(cfgState, cfgErr, reason, intentEnabled, c.now())
	_ = c.publishGuarded(context.WithoutCancel(context.Background()), snap, guard)
}

func (c *Core) clearShutdown() {
	c.mu.Lock()
	c.shuttingDown = false
	c.shutdownIncomplete = false
	c.shutdownDegraded = false
	c.recoveryBlock = ""
	c.pendingState = nil
	c.mu.Unlock()
}

// safeStart starts a component and converts a panic into a typed error.
// recover applies only to this goroutine.
func (c *Core) safeStart(ctx context.Context, comp Component) (err error) {
	defer func() {
		if r := recover(); r != nil {
			c.log.Error("паника компонента при запуске",
				"component", comp.Name(), "panic", fmt.Sprint(r))
			err = panicError("core.start."+comp.Name(), comp.Name(), r)
		}
	}()
	return comp.Start(ctx)
}

// safeStop stops a component and converts a panic into a typed error.
func (c *Core) safeStop(ctx context.Context, comp Component) (err error) {
	defer func() {
		if r := recover(); r != nil {
			c.log.Error("паника компонента при остановке",
				"component", comp.Name(), "panic", fmt.Sprint(r))
			err = panicError("core.stop."+comp.Name(), comp.Name(), r)
		}
	}()
	return comp.Stop(ctx)
}

// panicError is a typed internal error at the panic boundary.
func panicError(op, name string, recovered any) *vmerrors.Error {
	return vmerrors.New(vmerrors.CodeInternal, op,
		fmt.Sprintf("паника компонента %s: %v", name, recovered))
}

// Degrade publishes DEGRADED with the given reason while keeping the
// configuration axis. It is used by a component that observed a failure it must
// not repair itself (D-16: unexpected Xray exit). Readiness is not withdrawn:
// the daemon stays available for diagnostics and explicit administrative
// recovery. An invalid configuration keeps its stronger, already published
// reason.
func (c *Core) Degrade(reason string) error {
	if reason == "" {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "core.degrade", "empty reason")
	}
	c.mu.Lock()
	if c.shuttingDown || c.recoveryBlock != "" || c.cfgState == state.ConfigInvalid {
		c.mu.Unlock()
		return nil
	}
	snap := c.degradedSnapshotLocked(reason, c.cfg.Intent == config.IntentEnabled)
	c.mu.Unlock()
	err := c.publishGuarded(context.Background(), snap, func() bool {
		return !c.shuttingDown && c.recoveryBlock == "" && c.cfgState != state.ConfigInvalid
	})
	if err == errLifecycleStale {
		return nil
	}
	return err
}

// RecoveryFail publishes an explicit, unresolved transaction recovery failure.
// Readiness is withdrawn and later generic state publications cannot overwrite
// the degraded reason until an explicit recovery and RetryStart succeed. The
// management plane stays available.
func (c *Core) RecoveryFail(reason string) error {
	if strings.TrimSpace(reason) == "" {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "core.recovery_fail", "empty reason")
	}
	c.mu.Lock()
	if c.shuttingDown {
		c.mu.Unlock()
		return nil
	}
	c.recoveryBlock = reason
	c.ready = false
	cfgState := c.cfgState
	snap := c.degradedSnapshotLocked(reason, c.cfg.Intent == config.IntentEnabled)
	c.mu.Unlock()
	if cfgState == state.ConfigInvalid {
		return nil
	}
	return c.publishGuarded(context.Background(), snap, func() bool {
		return !c.shuttingDown
	})
}

func (c *Core) degradedSnapshotLocked(reason string, intentEnabled bool) state.Snapshot {
	return state.Degraded(c.cfgState, c.cfgErr, reason, intentEnabled, c.now())
}

func (c *Core) shutdownSnapshotLocked() state.Snapshot {
	return c.degradedSnapshotLocked("DEGRADED: daemon is shutting down",
		c.cfg.Intent == config.IntentEnabled)
}

func (c *Core) lifeCurrentLocked(h *lifeHandle) bool {
	// Caller must hold c.mu (or at least c.mu.RLock). This helper must never
	// acquire the mutex itself.
	return !c.shuttingDown && c.currentLife == h
}

// lifeCurrent is the unlocked counterpart of lifeCurrentLocked. It is safe to
// call without holding c.mu and is intended for lifecycle checks outside a
// critical section.
func (c *Core) lifeCurrent(h *lifeHandle) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.lifeCurrentLocked(h)
}

func (c *Core) isShuttingDown() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.shuttingDown
}

// closeStarted stops started components in reverse registration order. Ownership
// is removed only after a component's Stop succeeds; a failed Stop leaves the
// component in c.started so a later Core.Stop can retry it. Retained components
// are skipped only when retainRetained is true.
func (c *Core) closeStarted(ctx context.Context, h *lifeHandle, retainRetained bool) error {
	// A displaced startup operation must not clean components that the active
	// shutdown or newer lifecycle now owns. Leaving ownership intact lets the
	// owner perform the single cleanup.
	if h != nil && !c.lifeCurrent(h) {
		return nil
	}
	c.mu.Lock()
	started := append([]Component(nil), c.started...)
	startedIdx := append([]int(nil), c.startedIdx...)
	if len(startedIdx) != len(started) {
		startedIdx = nil
	}
	c.mu.Unlock()

	// Track cleanup failures by index into the snapshot, never by the
	// Component interface value: a Component implementation may be
	// dynamically non-comparable (for example a struct containing a slice),
	// and using it as a map key or comparing interface values would panic.
	failed := make([]bool, len(started))
	var errs []error
	for i := len(started) - 1; i >= 0; i-- {
		comp := started[i]
		if retainRetained {
			if rc, ok := comp.(RetainedComponent); ok && rc.RetainOnFailure() {
				continue
			}
		}
		stopCtx, cancel := context.WithTimeout(ctx, c.stopT)
		err := c.safeStop(stopCtx, comp)
		cancel()
		if err != nil {
			c.log.Error("компонент не остановлен", "component", comp.Name(), "error", err)
			failed[i] = true
			errs = append(errs, err)
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	// Rebuild ownership from the original snapshot, preserving order. Keep
	// retained components (when retainRetained) and components whose Stop
	// failed; never compare Component interface values.
	newStarted := make([]Component, 0, len(started))
	newIdx := make([]int, 0, len(started))
	for i, comp := range started {
		keep := false
		if retainRetained {
			if rc, ok := comp.(RetainedComponent); ok && rc.RetainOnFailure() {
				keep = true
			}
		}
		if failed[i] {
			keep = true
		}
		if keep {
			newStarted = append(newStarted, comp)
			if startedIdx != nil {
				newIdx = append(newIdx, startedIdx[i])
			}
		}
	}
	c.started = newStarted
	if startedIdx != nil {
		c.startedIdx = newIdx
	} else {
		c.startedIdx = nil
	}
	return errors.Join(errs...)
}

// Status returns a copy of the current state snapshot.
func (c *Core) Status() state.Snapshot { return c.state.Snapshot() }

// Submit registers one operation without a client token. A parallel operation
// is refused; the accepted operation is completed with Complete.
func (c *Core) Submit(op string) (string, error) {
	id, _, err := c.SubmitOperation(op, "")
	return id, err
}

// SubmitOperation registers one long operation. A parallel operation is
// refused. A repeat with the same non-empty client token while the operation
// runs returns the running operation instead of creating a second one;
// started is false in that case, so the caller does not start the work twice.
func (c *Core) SubmitOperation(op, token string) (id string, started bool, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.running {
		return "", false, vmerrors.New(vmerrors.CodeInvalidState, "core.submit", "ядро не запущено")
	}
	if !c.ready {
		reason := "ядро не готово"
		if c.cfgState == state.ConfigInvalid {
			reason = "конфигурация невалидна: операции изменения недоступны"
		}
		return "", false, vmerrors.New(vmerrors.CodeInvalidState, "core.submit", reason)
	}
	if c.op.State == OpRunning {
		if token != "" && token == c.opToken && c.op.Type == op {
			return c.op.ID, false, nil
		}
		return "", false, vmerrors.New(vmerrors.CodeBusy, "core.submit", "уже выполняется операция "+c.op.ID)
	}
	c.opSeq++
	id = "op-" + itoa(c.opSeq)
	c.op = OperationStatus{ID: id, Type: op, Phase: "queued", State: OpRunning}
	c.opToken = token
	c.log.Info("операция принята", "op_id", id, "operation", op)
	return id, true, nil
}

// SetOperationProgress publishes the current phase and percentage of a running
// operation.
func (c *Core) SetOperationProgress(opID, phase string, progress int) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.op.ID != opID || c.op.State != OpRunning {
		return vmerrors.New(vmerrors.CodeNotFound, "core.progress", "неизвестная операция: "+opID)
	}
	if progress < 0 {
		progress = 0
	}
	if progress > 100 {
		progress = 100
	}
	if phase != "" {
		c.op.Phase = phase
	}
	c.op.Progress = progress
	return nil
}

// FinishOperation closes the operation slot. A failure keeps its secret-free
// message in the published status. The record stays queryable; a new operation
// replaces it.
func (c *Core) FinishOperation(opID string, opErr error) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.op.ID != opID || c.op.State != OpRunning {
		return vmerrors.New(vmerrors.CodeNotFound, "core.complete", "неизвестная операция: "+opID)
	}
	c.opToken = ""
	if opErr != nil {
		c.op.State = OpFailed
		c.op.Phase = "failed"
		c.op.Error = opErr.Error()
		c.log.Warn("операция завершилась с ошибкой", "op_id", opID, "error", opErr)
		return nil
	}
	c.op.State = OpCompleted
	c.op.Phase = "done"
	c.op.Progress = 100
	return nil
}

// Complete finishes a successful operation.
func (c *Core) Complete(opID string) error {
	return c.FinishOperation(opID, nil)
}

// ActiveOperation returns the running operation identifier ("" when idle).
func (c *Core) ActiveOperation() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.op.State != OpRunning {
		return ""
	}
	return c.op.ID
}

// Operation returns the status of the running or last finished operation. An
// unknown identifier is VM_ERR_NOT_FOUND; without any operation the state is
// "idle".
func (c *Core) Operation(opID string) (OperationStatus, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if opID == "" {
		if c.op.ID == "" {
			return OperationStatus{State: "idle"}, nil
		}
		opID = c.op.ID
	}
	if c.op.ID != opID {
		return OperationStatus{}, vmerrors.New(vmerrors.CodeNotFound, "core.operation", "неизвестная операция: "+opID)
	}
	return c.op, nil
}

// beginStartLife atomically admits Start or RetryStart and installs the
// lifecycle handle. Admission is refused while shutdown owns the lifecycle or
// another lifecycle operation is active; a new start never supersedes an
// active operation. The returned context is canceled by Stop.
func (c *Core) beginStartLife(ctx context.Context) (*lifeHandle, context.Context, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	c.mu.Lock()
	if c.shuttingDown || c.stopLife != nil {
		msg := "daemon is shutting down"
		if c.shutdownIncomplete || len(c.started) > 0 {
			msg = "daemon is shutting down: cleanup is incomplete"
		}
		c.mu.Unlock()
		return nil, nil, vmerrors.New(vmerrors.CodeInvalidState, "core.start", msg)
	}
	if c.currentLife != nil {
		c.mu.Unlock()
		return nil, nil, vmerrors.New(vmerrors.CodeBusy, "core.start",
			"lifecycle operation is still running")
	}
	c.lifecycleGen++
	h := &lifeHandle{gen: c.lifecycleGen, kind: "start", done: make(chan struct{})}
	opCtx, cancel := context.WithCancel(ctx)
	h.cancel = cancel
	c.currentLife = h
	c.mu.Unlock()
	return h, opCtx, nil
}

func (c *Core) endLife(h *lifeHandle) {
	if h == nil {
		return
	}
	c.mu.Lock()
	if c.currentLife == h {
		c.currentLife = nil
	}
	c.mu.Unlock()
	h.cancel()
	close(h.done)
}

func (c *Core) finishStop(h *lifeHandle) {
	if h == nil {
		return
	}
	c.mu.Lock()
	if c.stopLife == h {
		c.stopLife = nil
	}
	c.mu.Unlock()
	h.cancel()
	close(h.done)
}

func (c *Core) waitDone(done <-chan struct{}, ctx context.Context, timeout time.Duration) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-done:
		return true
	default:
	}
	if timeout <= 0 {
		timeout = c.stopT
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-done:
		return true
	case <-ctx.Done():
		return false
	case <-timer.C:
		return false
	}
}

// acquirePub waits for the single publication token. The token serializes all
// Core StateStore writes so shutdown can establish an ordering guarantee
// between lifecycle publication and terminal shutdown publication.
func (c *Core) acquirePub(ctx context.Context) bool {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return false
	}
	select {
	case <-c.pubToken:
		return true
	case <-ctx.Done():
		return false
	}
}

// releasePubLocked returns the publication token. The caller must hold c.mu.
func (c *Core) releasePubLocked() {
	c.pubToken <- struct{}{}
}

// publishGuarded publishes snap only while guard remains true. The guard runs
// with c.mu held and must not lock c.mu. All writes are serialized by pubToken.
// If shutdown begins while state.Set is blocked, the stale write is immediately
// repaired with the authoritative pending or shutdown-in-progress snapshot
// before the token is released.
func (c *Core) publishGuarded(ctx context.Context, snap state.Snapshot, guard func() bool) error {
	if ctx == nil {
		ctx = context.Background()
	}
	// Publication waits for ordering, not for caller cancellation: an already
	// canceled daemon context must still allow diagnostic startup publication,
	// while lifecycle guards and explicit retry checks decide whether the
	// snapshot remains valid. Stop publishes its terminal state separately.
	if !c.acquirePub(context.WithoutCancel(ctx)) {
		return ctx.Err()
	}
	written := false
	flushed := false
	wroteStale := false
	var setErr error
	for {
		c.mu.Lock()
		if c.pendingState != nil {
			p := *c.pendingState
			c.pendingState = nil
			c.mu.Unlock()
			setErr = c.state.Set(p)
			flushed = true
			continue
		}
		if guard != nil && !guard() {
			// Only a shutdown-in-progress stale publication may replace the
			// pending write with the shutdown snapshot. A merely displaced or
			// canceled operation must not invent a shutting-down state, and it
			// must not overwrite an authoritative timeout/cleanup-error state.
			if !flushed && !wroteStale && c.shuttingDown && !c.shutdownDegraded {
				p := c.shutdownSnapshotLocked()
				c.mu.Unlock()
				_ = c.state.Set(p)
				wroteStale = true
				continue
			}
			c.releasePubLocked()
			c.mu.Unlock()
			return errLifecycleStale
		}
		if !written && !flushed && !wroteStale {
			c.mu.Unlock()
			setErr = c.state.Set(snap)
			written = true
			continue
		}
		c.releasePubLocked()
		c.mu.Unlock()
		if flushed {
			return errLifecycleStale
		}
		return setErr
	}
}

// flushPendingAndRelease publishes the newest authoritative pending snapshot
// and returns the token. The caller must hold the token.
func (c *Core) flushPendingAndRelease() error {
	var setErr error
	for {
		c.mu.Lock()
		if c.pendingState != nil {
			p := *c.pendingState
			c.pendingState = nil
			c.mu.Unlock()
			setErr = c.state.Set(p)
			continue
		}
		c.releasePubLocked()
		c.mu.Unlock()
		return setErr
	}
}

// setPendingShutdownState records an authoritative shutdown snapshot and
// publishes it immediately when the token is free. If another publisher holds
// the token, that publisher must observe pendingState before releasing the
// token and publishes the authoritative snapshot itself. This keeps Stop
// bounded while preserving publication ordering.
func (c *Core) setPendingShutdownState(snap state.Snapshot) error {
	c.mu.Lock()
	c.pendingState = &snap
	c.mu.Unlock()
	select {
	case <-c.pubToken:
		return c.flushPendingAndRelease()
	default:
		return nil
	}
}

// publishTerminal publishes an authoritative Stop result. It waits for the
// publication token within ctx so a concurrent blocked stale publication cannot
// race with the terminal shutdown state.
func (c *Core) publishTerminal(ctx context.Context, snap state.Snapshot) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if !c.acquirePub(ctx) {
		c.mu.Lock()
		c.pendingState = &snap
		c.mu.Unlock()
		select {
		case <-c.pubToken:
			return c.flushPendingAndRelease()
		default:
		}
		return ctx.Err()
	}
	c.mu.Lock()
	c.pendingState = nil
	c.mu.Unlock()
	setErr := c.state.Set(snap)
	c.mu.Lock()
	c.releasePubLocked()
	c.mu.Unlock()
	return setErr
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
