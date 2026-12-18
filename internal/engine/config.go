package engine

import (
	"context"
	"hash/fnv"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// ConfigView is the saved settings document with its optimistic-concurrency
// revision and the configuration state derived from the running child.
type ConfigView struct {
	Revision    int64
	Settings    config.Config
	ConfigState string
}

// ConfigRevision derives a stable non-negative int32-compatible revision from
// the canonical saved document. The revision changes whenever any persisted
// setting changes, so a stale expected_revision is detected without adding a
// field to the documented settings.json schema.
func ConfigRevision(cfg config.Config) (int64, error) {
	body, err := config.Marshal(cfg)
	if err != nil {
		return 0, err
	}
	h := fnv.New64a()
	_, _ = h.Write(body)
	return int64(h.Sum64() & 0x7fffffff), nil
}

// configState reports what is true about the saved settings. A running child
// is compared with the exact saved inputs by Selection; a saved change is
// pending, never presented as applied.
func (e *Engine) configState(ctx context.Context) string {
	view, err := e.Selection(ctx)
	if err != nil {
		return "Saved"
	}
	switch view.ApplicationState {
	case ApplicationApplied:
		return "Applied"
	case ApplicationPending:
		return "PendingReconnect"
	default:
		return "Saved"
	}
}

// GetConfig returns the saved settings, their revision and the derived state.
func (e *Engine) GetConfig(ctx context.Context) (ConfigView, error) {
	cfg, err := e.loadSettings()
	if err != nil {
		return ConfigView{}, err
	}
	rev, err := ConfigRevision(cfg)
	if err != nil {
		return ConfigView{}, err
	}
	return ConfigView{Revision: rev, Settings: cfg, ConfigState: e.configState(ctx)}, nil
}

// SaveConfig validates the complete settings document and persists it only
// when expectedRevision matches the current document. It never starts,
// restarts or stops Xray: the saved value becomes active on the next explicit
// reconnect.
func (e *Engine) SaveConfig(ctx context.Context, cfg config.Config, expectedRevision int64) (ConfigView, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	current, err := e.loadSettings()
	if err != nil {
		return ConfigView{}, err
	}
	rev, err := ConfigRevision(current)
	if err != nil {
		return ConfigView{}, err
	}
	if expectedRevision != rev {
		return ConfigView{}, vmerrors.New(vmerrors.CodeConflict, "engine.config",
			"expected_revision does not match the saved settings revision")
	}
	if err := cfg.Validate(); err != nil {
		return ConfigView{}, err
	}
	if err := e.saveSettings(cfg); err != nil {
		return ConfigView{}, err
	}
	next, err := ConfigRevision(cfg)
	if err != nil {
		return ConfigView{}, err
	}
	return ConfigView{Revision: next, Settings: cfg, ConfigState: e.configState(ctx)}, nil
}
