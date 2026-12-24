package policy

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// Coordinator integrates the real Policy Manager backend into the daemon
// lifecycle without owning Xray resources. vpnmand coordinates the components:
// Xray Manager creates and verifies the transparent listener; Policy Manager
// validates fresh readiness and applies or removes interception. The
// Coordinator serializes policy mutations and derives one monotonically
// increasing policy generation per apply attempt.
type Coordinator struct {
	backend      *Backend
	listener     ListenerChecker
	port         int
	alwaysDirect func(context.Context) ([]string, error)
	udpAllowlist func(context.Context) ([]PortRange, error)
	procRunning  func(context.Context) (bool, error)
	waitTimeout  time.Duration
	waitInterval time.Duration
	now          func() time.Time

	mu         sync.Mutex
	generation uint64
	applied    bool
}

// CoordinatorOptions configures the lifecycle coordinator.
type CoordinatorOptions struct {
	// Backend is the real Policy Manager kernel backend. Required.
	Backend *Backend
	// Listener is the same readiness checker injected into Backend.
	Listener ListenerChecker
	// TProxyPort is the single listener port owned by Xray Manager and passed
	// through the component contract. Required.
	TProxyPort int
	// AlwaysDirect resolves the Device Manager desired state. A resolver error
	// means device state is unavailable and activation is refused, never
	// treated as an empty device set.
	AlwaysDirect func(context.Context) ([]string, error)
	// UDPAllowlist resolves the saved UDP allowlist. A resolver error refuses
	// activation; a nil resolver keeps the approved default (empty allowlist,
	// so all UDP goes DIRECT).
	UDPAllowlist func(context.Context) ([]PortRange, error)
	// ProcessRunning reports whether the owned Xray process is running. It is
	// used only at daemon startup to decide whether interception restore is
	// attempted; policy never starts, stops or restarts Xray.
	ProcessRunning func(context.Context) (bool, error)
	// WaitTimeout bounds how long Apply waits for listener readiness to settle
	// after an Xray start. Zero uses DefaultCoordinatorWaitTimeout.
	WaitTimeout time.Duration
	// WaitInterval is the readiness poll interval. Zero uses 50 ms.
	WaitInterval time.Duration
	// Now overrides the clock in focused tests.
	Now func() time.Time
}

// DefaultCoordinatorWaitTimeout bounds the listener readiness settle wait.
const DefaultCoordinatorWaitTimeout = 3 * time.Second

// NewCoordinator creates the lifecycle coordinator.
func NewCoordinator(opts CoordinatorOptions) *Coordinator {
	c := &Coordinator{
		backend:      opts.Backend,
		listener:     opts.Listener,
		port:         opts.TProxyPort,
		alwaysDirect: opts.AlwaysDirect,
		udpAllowlist: opts.UDPAllowlist,
		procRunning:  opts.ProcessRunning,
		waitTimeout:  opts.WaitTimeout,
		waitInterval: opts.WaitInterval,
		now:          opts.Now,
	}
	if c.waitTimeout <= 0 {
		c.waitTimeout = DefaultCoordinatorWaitTimeout
	}
	if c.waitInterval <= 0 {
		c.waitInterval = 50 * time.Millisecond
	}
	if c.now == nil {
		c.now = time.Now
	}
	return c
}

// Name implements core.Component.
func (c *Coordinator) Name() string { return "policy" }

// Start implements core.Component. When the owned Xray process is already
// running at daemon startup (persistent intent enabled), Policy Manager
// attempts to reapply interception only after fresh listener readiness. A
// pre-existing owned table without a recorded applied generation is refused by
// the backend and stays in place as protective terminal-drop policy; no
// automatic removal or DIRECT fallback is performed.
func (c *Coordinator) Start(ctx context.Context) error {
	if c.procRunning == nil {
		return nil
	}
	running, err := c.procRunning(ctx)
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeInternal, "policy.start", err)
	}
	if !running {
		return nil
	}
	_, err = c.Apply(ctx)
	return err
}

// Stop implements core.Component. Planned shutdown or restart disables
// interception before the Xray listener is stopped, because components are
// stopped in reverse registration order. Removal is ownership-safe and
// idempotent; a removal failure is reported and never silently ignored.
func (c *Coordinator) Stop(ctx context.Context) error { return c.Remove(ctx) }

// Apply stages and applies a fresh capture policy generation after the
// listener has produced valid, fresh readiness evidence. On any failure the
// previous applied generation (if any) is kept or restored by the backend and
// the error is returned; no success is reported.
func (c *Coordinator) Apply(ctx context.Context) (Applied, error) {
	if c.backend == nil {
		return Applied{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.apply", "policy backend is not configured")
	}
	if c.port < 1 || c.port > 65535 {
		return Applied{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.apply", "transparent listener port is not configured")
	}
	if c.alwaysDirect == nil {
		return Applied{}, vmerrors.New(vmerrors.CodeInvalidState, "policy.apply", "device state resolver is not configured")
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	macs, err := c.alwaysDirect(ctx)
	if err != nil {
		return Applied{}, vmerrors.New(vmerrors.CodeCapability, "policy.apply",
			"device desired state is unavailable; TPROXY activation refused: "+err.Error())
	}
	var udp []PortRange
	if c.udpAllowlist != nil {
		udp, err = c.udpAllowlist(ctx)
		if err != nil {
			return Applied{}, vmerrors.New(vmerrors.CodeCapability, "policy.apply",
				"UDP allowlist is unavailable; TPROXY activation refused: "+err.Error())
		}
	}
	if err := c.waitForReadiness(ctx); err != nil {
		return Applied{}, err
	}
	next := c.generation + 1
	if next == 0 {
		next = 1
	}
	c.generation = next
	desired := Desired{
		Mode:         ModeCapture,
		Generation:   next,
		AlwaysDirect: macs,
		UDPPorts:     append([]PortRange(nil), udp...),
		TProxyPort:   c.port,
		Ingress:      DefaultIngress,
	}
	plan, err := c.backend.Stage(ctx, desired)
	if err != nil {
		return Applied{}, err
	}
	applied, err := c.backend.Apply(ctx, plan)
	if err != nil {
		return Applied{}, err
	}
	c.applied = true
	return applied, nil
}

// Remove disables interception through the ownership-safe backend removal.
// It is used for planned stop/restart before the Xray listener stops. When
// this coordinator instance never applied interception, Remove is a no-op:
// it does not adopt, inspect or delete pre-existing kernel state (which may
// belong to a previous process or be protected fail-closed policy) and a
// daemon that never activated interception can stop without kernel access.
func (c *Coordinator) Remove(ctx context.Context) error {
	if c.backend == nil {
		return vmerrors.New(vmerrors.CodeInvalidState, "policy.remove", "policy backend is not configured")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.applied {
		return nil
	}
	if err := c.backend.Remove(ctx); err != nil {
		return err
	}
	c.applied = false
	return nil
}

// Applied reports whether this coordinator instance applied interception and
// has not removed it. It is a process-local fact, not proof of kernel state.
func (c *Coordinator) Applied() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.applied
}

func (c *Coordinator) waitForReadiness(ctx context.Context) error {
	if c.listener == nil {
		return vmerrors.New(vmerrors.CodeTProxyUnavailable, "policy.listener",
			"no approved TPROXY listener readiness checker is configured")
	}
	deadline := c.now().Add(c.waitTimeout)
	last := "TPROXY listener readiness was not reported"
	for {
		if err := ctx.Err(); err != nil {
			return vmerrors.Wrap(vmerrors.CodeTimeout, "policy.listener", err)
		}
		requestedAt := c.now()
		snap, err := c.listener.TProxyReadiness(ctx, c.port)
		if err != nil {
			last = "TPROXY listener readiness check failed: " + err.Error()
		} else if verr := validateListenerReadiness(snap, c.port, requestedAt, c.now()); verr != nil {
			last = verr.Error()
		} else {
			return nil
		}
		if !c.now().Before(deadline) {
			return vmerrors.New(vmerrors.CodeTProxyUnavailable, "policy.listener",
				fmt.Sprintf("TPROXY listener on port %d is not ready: %s", c.port, last))
		}
		timer := time.NewTimer(c.waitInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return vmerrors.Wrap(vmerrors.CodeTimeout, "policy.listener", ctx.Err())
		case <-timer.C:
		}
	}
}
