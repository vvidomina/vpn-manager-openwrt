package main

import (
	"context"

	"github.com/vvidomina/vpn-manager-openwrt/internal/policy"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// vpnComponent is the single startup orchestrator for the Xray process and the
// Policy Manager. It applies the approved protective fallback before Xray
// starts, starts Xray only after fallback verification, and replaces the
// fallback with Capture only after fresh TPROXY listener readiness. It owns
// neither Xray nor kernel policy resources; it coordinates their owners.
type vpnComponent struct {
	xrayComp    *xray.Component
	policyCoord *policy.Coordinator
	xrayIntent  func() (bool, error)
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

// RetainOnFailure implements core.RetainedComponent.
func (c *vpnComponent) RetainOnFailure() bool { return true }

// Start implements core.Component.
func (c *vpnComponent) Start(ctx context.Context) error {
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

	// 1. Apply and verify the protective fallback first.
	if err := c.policyCoord.Start(ctx); err != nil {
		return err
	}

	// 2. Start Xray only after fallback verification.
	if err := c.xrayComp.Start(ctx); err != nil {
		return err
	}

	// 3. Replace fallback with Capture only after fresh readiness.
	if _, err := c.policyCoord.Apply(ctx); err != nil {
		// Stop the owned Xray through its ProcessManager; keep fallback.
		_ = c.xrayComp.Stop(ctx)
		return err
	}
	return nil
}

// Stop implements core.Component. Remove policy first, then stop Xray.
func (c *vpnComponent) Stop(ctx context.Context) error {
	var firstErr error
	if c.policyCoord != nil {
		if err := c.policyCoord.Remove(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if c.xrayComp != nil {
		if err := c.xrayComp.Stop(ctx); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}
