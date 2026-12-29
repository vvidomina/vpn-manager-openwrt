package main

import (
	"context"
	"errors"
	"sync"

	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// xrayComponent is the narrow Xray lifecycle surface used by vpnComponent.
type xrayComponent interface {
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

// policyCoordinator is the narrow Policy Manager lifecycle surface used by
// vpnComponent.
type policyCoordinator interface {
	Start(ctx context.Context) error
	Apply(ctx context.Context) (policy.Applied, error)
	Remove(ctx context.Context) error
}

// vpnComponent is the single startup orchestrator for the Xray process and the
// Policy Manager. It applies the approved protective fallback before Xray
// starts, starts Xray only after fallback verification, and replaces the
// fallback with Capture only after fresh TPROXY listener readiness. It owns
// neither Xray nor kernel policy resources; it coordinates their owners.
type vpnComponent struct {
	xrayComp    xrayComponent
	policyCoord policyCoordinator
	xrayIntent  func() (bool, error)

	mu              sync.Mutex
	fallbackApplied bool
	captureApplied  bool
	policyRemoved   bool
	xrayStopped     bool
}

func newVPNComponent(xrayMgr *xray.ProcessManager, intent func() (bool, error), coord *policy.Coordinator) *vpnComponent {
	return &vpnComponent{
		xrayComp:    xray.NewComponentWithIntent(xrayMgr, intent),
		policyCoord: coord,
		xrayIntent:  intent,
	}
}

// Name implements core.Component.
func (c *vpnComponent) Name() string { return "vpn" }

// RetainOnFailure implements core.RetainedComponent. Retention is granted only
// while the protective fallback is active and Capture has not yet replaced it.
// A component that reached Capture is rolled back instead of being preserved,
// so a failed startup cannot leave an undocumented active interception state.
func (c *vpnComponent) RetainOnFailure() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.fallbackApplied && !c.captureApplied
}

func (c *vpnComponent) setFallback(v bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fallbackApplied = v
}

func (c *vpnComponent) setCapture(v bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.captureApplied = v
}

// Start implements core.Component.
func (c *vpnComponent) Start(ctx context.Context) error {
	// RetryAfterRetainedFailure must keep the already-owned protective
	// fallback. Fresh component instances start with zero flags; a completed
	// Stop clears them for a later lifecycle.
	c.mu.Lock()
	c.policyRemoved = false
	c.xrayStopped = false
	c.mu.Unlock()
	enabled := true
	if c.xrayIntent != nil {
		v, err := c.xrayIntent()
		if err != nil {
			return vmerrors.Wrap(vmerrors.CodeStorage, "vpn.intent", err)
		}
		enabled = v
	}
	if !enabled {
		// Disabled intent: run the Xray ownership probes and publish the
		// approved "not started" diagnostic, but do not apply policy.
		if c.xrayComp != nil {
			return c.xrayComp.Start(ctx)
		}
		return nil
	}

	// 1. Apply and verify the protective fallback first. On a retried startup
	// after a retained failure the fallback is already owned and verified, so
	// it is not applied a second time.
	c.mu.Lock()
	fallback := c.fallbackApplied
	c.mu.Unlock()
	if !fallback {
		if err := c.policyCoord.Start(ctx); err != nil {
			return err
		}
		c.setFallback(true)
	}

	// 2. Start Xray only after fallback verification.
	if err := c.xrayComp.Start(ctx); err != nil {
		// Fallback remains active; Xray was not started.
		return err
	}

	// 3. Replace fallback with Capture only after fresh readiness.
	if _, err := c.policyCoord.Apply(ctx); err != nil {
		// Preserve the original failure and the Xray stop failure. The
		// previously verified fallback stays active.
		stopErr := c.xrayComp.Stop(ctx)
		if stopErr != nil {
			return errors.Join(err, stopErr)
		}
		return err
	}
	c.setCapture(true)
	return nil
}

// Stop implements core.Component. Remove policy first, then stop Xray. Partial
// results are remembered so a later Stop retries only the operations that
// failed and does not repeat successful cleanup.
func (c *vpnComponent) Stop(ctx context.Context) error {
	c.mu.Lock()
	policyRemoved := c.policyRemoved
	xrayStopped := c.xrayStopped
	c.mu.Unlock()

	var firstErr error
	if c.policyCoord != nil && !policyRemoved {
		if err := c.policyCoord.Remove(ctx); err != nil {
			firstErr = err
		} else {
			c.mu.Lock()
			c.policyRemoved = true
			c.mu.Unlock()
		}
	}
	if c.xrayComp != nil && !xrayStopped {
		if err := c.xrayComp.Stop(ctx); err != nil {
			if firstErr == nil {
				firstErr = err
			} else {
				return errors.Join(firstErr, err)
			}
		} else {
			c.mu.Lock()
			c.xrayStopped = true
			c.mu.Unlock()
		}
	}
	if firstErr != nil {
		return firstErr
	}
	c.mu.Lock()
	c.fallbackApplied = false
	c.captureApplied = false
	c.mu.Unlock()
	return nil
}
