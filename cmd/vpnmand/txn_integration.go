package main

import (
	"context"
	"fmt"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/txn"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// txnEngineAdapter adapts the Engine to the Transaction Manager's narrow
// compile/observe/activate interface. It adds no owner: the Engine still owns
// compilation and applied-record identity, and Xray Manager owns the process.
type txnEngineAdapter struct {
	eng  *engine.Engine
	xray *xray.ProcessManager
}

func (a txnEngineAdapter) PrepareCandidate(ctx context.Context, cfg config.Config) (txn.Artifact, error) {
	prepared, err := a.eng.PrepareCandidate(ctx, cfg)
	if err != nil {
		return txn.Artifact{}, err
	}
	rec := prepared.Record
	return txn.Artifact{
		ConfigJSON:         prepared.ConfigJSON,
		ConfigSHA256:       rec.ConfigSHA256,
		InputsSHA256:       rec.InputsSHA256,
		Strategy:           rec.Strategy,
		SelectionMode:      rec.SelectionMode,
		ManualServer:       rec.ManualServer,
		SavedStrategy:      rec.SavedStrategy,
		SavedSelectionMode: rec.SavedSelectionMode,
		SavedOverride:      rec.SavedOverride,
		RequestedServer:    rec.RequestedServer,
		RequestedProfile:   rec.RequestedProfile,
		ProfileID:          rec.ProfileID,
		ServerIDs:          append([]string(nil), rec.ServerIDs...),
		AppliedAt:          rec.AppliedAt,
	}, nil
}

func (a txnEngineAdapter) ObserveOutbound(ctx context.Context) (txn.OutboundObservation, error) {
	view := a.eng.Observe(ctx)
	out := txn.OutboundObservation{State: view.State}
	if view.State != xray.ObservabilityOK {
		out.Reason = view.ErrorCode
		if out.Reason == "" {
			out.Reason = "OBSERVABILITY_" + view.State
		}
		return out, nil
	}
	for _, rec := range view.Servers {
		if rec.Fresh && rec.Alive && rec.Selected {
			out.Healthy = true
			out.Reason = "OBSERVATORY_FRESH_SELECTED_OUTBOUND"
			return out, nil
		}
	}
	out.Reason = "NO_FRESH_HEALTHY_SELECTED_OUTBOUND"
	return out, nil
}

func (a txnEngineAdapter) CurrentArtifact(ctx context.Context) ([]byte, error) {
	if a.eng == nil {
		return nil, fmt.Errorf("engine is not available")
	}
	return a.eng.PersistedArtifact()
}

func (a txnEngineAdapter) ActivateCommitted(ctx context.Context, art txn.Artifact) error {
	if a.eng == nil {
		return fmt.Errorf("engine is not available")
	}
	return a.eng.ActivateCommitted(engine.Applied{
		Strategy:           art.Strategy,
		SelectionMode:      art.SelectionMode,
		ManualServer:       art.ManualServer,
		SavedStrategy:      art.SavedStrategy,
		SavedSelectionMode: art.SavedSelectionMode,
		SavedOverride:      art.SavedOverride,
		RequestedServer:    art.RequestedServer,
		RequestedProfile:   art.RequestedProfile,
		ProfileID:          art.ProfileID,
		ServerIDs:          append([]string(nil), art.ServerIDs...),
		ConfigSHA256:       art.ConfigSHA256,
		InputsSHA256:       art.InputsSHA256,
		AppliedAt:          art.AppliedAt,
	})
}
