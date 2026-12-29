// Package core — ядро демона: порядок инициализации, жизненный цикл
// компонентов, очередь операций изменения и публикация состояния.
// Ядро не выполняет системных изменений: этим занимаются модули (этап 3).
//
// Границы паники. Паника синхронного lifecycle-вызова компонента
// перехватывается на границе ядра и превращается в типизированную внутреннюю
// ошибку, а состояние публикуется как DEGRADED. recover действует только в
// той goroutine, где произошла паника: паника в собственной goroutine
// компонента этой границей не перехватывается (это ограничение Go, а не
// поведение ядра).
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

// Component — внутренний компонент демона.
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

// Operation states of a long operation (document 12 section 3.13). One
// operation slot exists: the Core refuses a parallel operation and keeps the
// last finished record for status queries.
const (
	OpRunning   = "running"
	OpCompleted = "completed"
	OpFailed    = "failed"
)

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

// Core — координатор жизненного цикла.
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

	mu         sync.RWMutex
	components []Component
	started    []Component
	running    bool
	ready      bool
	op         OperationStatus
	opToken    string
	opSeq      int
}

// Option — настройка ядра.
type Option func(*Core)

// WithClock подменяет часы (тесты).
func WithClock(now func() time.Time) Option { return func(c *Core) { c.now = now } }

// WithStopTimeout задаёт таймаут остановки компонентов.
func WithStopTimeout(d time.Duration) Option { return func(c *Core) { c.stopT = d } }

// WithConfigState передаёт результат загрузки конфигурации: ConfigInvalid
// переводит ядро в диагностический режим без готовности и без операций.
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

// New создаёт ядро.
func New(cfg config.Config, log logging.Logger, st StateStore, opts ...Option) *Core {
	c := &Core{
		cfg:      cfg,
		log:      log,
		state:    st,
		now:      time.Now,
		stopT:    5 * time.Second,
		cfgState: state.ConfigSaved,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Register добавляет компонент. Регистрация после старта запрещена.
func (c *Core) Register(comp Component) error {
	if comp == nil {
		return vmerrors.New(vmerrors.CodeInvalidArgument, "core.register", "пустой компонент")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.running {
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

// Start инициализирует компоненты в порядке регистрации и публикует состояние.
//
// Невалидная конфигурация не завершает демон: ядро остаётся запущенным в
// диагностически доступном состоянии (config=Invalid, DEGRADED/CONFIG_STALE),
// готовность не публикуется, операции изменения отклоняются. Ошибка старта
// компонента и паника компонента также оставляют ядро запущенным в DEGRADED;
// вызывающий не должен завершать процесс из-за этой ошибки.
func (c *Core) Start(ctx context.Context) error { return c.start(ctx, false) }

// RetryStart resumes component startup after a failed Start left the daemon in
// diagnostic mode with no owned components. It reuses the same ordered startup
// and final state publication as Start. It refuses while the daemon is ready or
// still owns components.
func (c *Core) RetryStart(ctx context.Context) error { return c.start(ctx, true) }

func (c *Core) start(ctx context.Context, retry bool) error {
	c.mu.Lock()
	if c.running {
		if !retry || c.ready || len(c.started) > 0 {
			c.mu.Unlock()
			return vmerrors.New(vmerrors.CodeInvalidState, "core.start", "ядро уже запущено")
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
	c.running = true
	c.started = nil
	comps := append([]Component(nil), c.components...)
	cfgState, cfgErr := c.cfgState, c.cfgErr
	intentEnabled := c.cfg.Intent == config.IntentEnabled
	c.mu.Unlock()

	if cfgState == state.ConfigInvalid {
		if err := c.state.Set(state.NewSnapshot(cfgState, cfgErr, intentEnabled, c.now())); err != nil {
			return err
		}
		c.log.Error("конфигурация невалидна: демон остаётся в диагностическом режиме",
			"config", string(cfgState), "error", cfgErr)
		return vmerrors.New(vmerrors.CodeValidation, "core.start",
			"невалидная конфигурация: "+cfgErr)
	}

	runtimeErr := c.runtimeErr
	if runtimeErr != "" {
		// Runtime storage is unavailable: the daemon stays reachable for
		// diagnostics but is not operational and does not fall back to
		// another directory.
		reason := "RUNTIME_UNAVAILABLE: " + runtimeErr
		if err := c.state.Set(state.Degraded(cfgState, cfgErr, reason, intentEnabled, c.now())); err != nil {
			return err
		}
		c.mu.Lock()
		c.ready = false
		c.mu.Unlock()
		c.log.Error("runtime storage is unavailable: daemon is not ready", "error", runtimeErr)
		return vmerrors.New(vmerrors.CodeStorage, "core.start", runtimeErr)
	}

	for _, comp := range comps {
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
				c.started = append(c.started, comp)
				c.mu.Unlock()
			}
			stopErr := c.closeStarted(ctx, true)
			reason := "DEGRADED: компонент " + comp.Name() + " не запущен: " + err.Error()
			if stopErr != nil {
				reason += "; остановка запущенных компонентов: " + stopErr.Error()
			}
			c.publishDegraded(reason, intentEnabled)
			c.mu.Lock()
			c.ready = false
			c.mu.Unlock()
			if code := vmerrors.CodeOf(err); code != "" {
				return errors.Join(err, stopErr)
			}
			return errors.Join(vmerrors.Wrap(vmerrors.CodeInternal, "core.start."+comp.Name(), err), stopErr)
		}
		c.mu.Lock()
		c.started = append(c.started, comp)
		c.mu.Unlock()
		c.log.Debug("компонент запущен", "component", comp.Name())
	}

	if err := c.state.Set(state.NewSnapshot(cfgState, cfgErr, intentEnabled, c.now())); err != nil {
		// Final state publication failed after all components reported
		// success. Roll back every started component, including retained
		// ones: by this point a retained component may have progressed
		// beyond its protective fallback (for example to Capture), so
		// preserving it would leave an active, undocumented policy state.
		// Retention applies only to component-start rollback, not here.
		stopErr := c.closeStarted(ctx, false)
		c.mu.Lock()
		c.ready = false
		c.mu.Unlock()
		return errors.Join(err, stopErr)
	}

	c.mu.Lock()
	c.ready = true
	c.mu.Unlock()
	intentText := string(config.IntentDisabled)
	if intentEnabled {
		intentText = string(config.IntentEnabled)
	}
	c.log.Info("ядро готово", "components", len(comps), "intent", intentText, "config", string(cfgState))
	return nil
}

// Ready сообщает, завершён ли старт каркаса при валидной конфигурации.
func (c *Core) Ready() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ready
}

// ConfigStatus возвращает состояние конфигурации и причину её невалидности.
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
	cfgState, cfgErr := c.cfgState, c.cfgErr
	c.mu.Unlock()
	return c.state.Set(state.NewSnapshot(cfgState, cfgErr, enabled, c.now()))
}

// Stop останавливает компоненты в обратном порядке. Идемпотентно.
func (c *Core) Stop(ctx context.Context) error {
	c.mu.Lock()
	if !c.running && len(c.started) == 0 {
		c.mu.Unlock()
		return nil
	}
	c.running = false
	c.ready = false
	c.mu.Unlock()

	err := c.closeStarted(ctx, false)
	c.log.Info("ядро остановлено")

	if err != nil {
		// Ошибка или паника при остановке — деградация, а не «чистое» состояние.
		c.publishDegraded("DEGRADED: остановка компонентов завершилась с ошибкой: "+err.Error(),
			c.intentEnabled())
		return err
	}
	if setErr := c.state.Set(state.Snapshot{
		State:  state.StateUnknown,
		Reason: "демон остановлен",
	}); setErr != nil {
		return setErr
	}
	return nil
}

// safeStart запускает компонент, превращая панику в типизированную ошибку.
// recover действует только в этой goroutine.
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

// safeStop останавливает компонент, превращая панику в типизированную ошибку.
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

// panicError — типизированная внутренняя ошибка границы паники.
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
	c.mu.RLock()
	blocked := c.recoveryBlock
	c.mu.RUnlock()
	if blocked != "" {
		// An unresolved transaction recovery failure is the stronger state and
		// must not be overwritten by a later generic degradation reason.
		return nil
	}
	cfgState, cfgErr, intentEnabled := c.configSnapshot()
	if cfgState == state.ConfigInvalid {
		return nil
	}
	return c.state.Set(state.Degraded(cfgState, cfgErr, reason, intentEnabled, c.now()))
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
	c.recoveryBlock = reason
	c.ready = false
	cfgState, cfgErr := c.cfgState, c.cfgErr
	intentEnabled := c.cfg.Intent == config.IntentEnabled
	c.mu.Unlock()
	if cfgState == state.ConfigInvalid {
		return nil
	}
	return c.state.Set(state.Degraded(cfgState, cfgErr, reason, intentEnabled, c.now()))
}

// configSnapshot reads the shared configuration fields under one lock so a
// concurrent SetIntent cannot race with status publication.
func (c *Core) configSnapshot() (state.ConfigState, string, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cfgState, c.cfgErr, c.cfg.Intent == config.IntentEnabled
}

func (c *Core) intentEnabled() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.cfg.Intent == config.IntentEnabled
}

// publishDegraded публикует состояние деградации, сохраняя ось конфигурации.
func (c *Core) publishDegraded(reason string, intentEnabled bool) {
	cfgState, cfgErr := c.ConfigStatus()
	if err := c.state.Set(state.Degraded(cfgState, cfgErr, reason, intentEnabled, c.now())); err != nil {
		c.log.Error("состояние деградации не опубликовано", "error", err)
	}
}

// closeStarted stops started components in reverse registration order. Ownership
// is removed only after a component's Stop succeeds; a failed Stop leaves the
// component in c.started so a later Core.Stop can retry it. Retained components
// are skipped only when retainRetained is true.
func (c *Core) closeStarted(ctx context.Context, retainRetained bool) error {
	c.mu.Lock()
	started := append([]Component(nil), c.started...)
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
		}
	}
	c.started = newStarted
	return errors.Join(errs...)
}

// Status возвращает копию текущего снимка состояния.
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
