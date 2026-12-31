package engine

import (
	"context"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// Configuration states of the candidate model (S-3, analysis/12 §3.2).
const (
	CandidateStateModified  = "modified"
	CandidateStateUnchanged = "unchanged"
	CandidateStateUnknown   = "unknown"

	ConfirmedStateConfirmed = "confirmed"
	ConfirmedStateUnknown   = "unknown"
)

// RuntimeConfigState is the authoritative runtime state reported with the
// configuration view. It is never derived from the candidate revision.
type RuntimeConfigState struct {
	ProcessRunning   bool
	ApplicationState string
	AppliedRevision  *int64
}

// ConfigView is the configuration view returned by the API: the editable
// candidate document, its revision, the confirmed-baseline state and the
// independently observed runtime state.
type ConfigView struct {
	Revision int64
	Settings config.Config
	// ConfirmedSettings is the authoritative settings.json document. Settings
	// remains the editable candidate; callers that publish "active"/committed
	// state must use ConfirmedSettings rather than the staged candidate.
	ConfirmedSettings config.Config
	ConfigState       string
	CandidateRevision int64
	CandidateState    string
	ConfirmedRevision *int64
	ConfirmedState    string
	Runtime           RuntimeConfigState
}

// ConfigRevision derives a stable non-negative int32-compatible revision from
// the canonical editable-settings projection (all settings fields except the
// runtime-only Intent). The same deterministic function is used for the
// candidate revision, the confirmed baseline revision and the comparison
// between them, so Enable/Disable intent changes never invalidate a candidate
// revision or a confirmed marker.
func ConfigRevision(cfg config.Config) (int64, error) {
	return config.EditableRevision(cfg)
}

// configState reports what is true about the confirmed settings document. A
// running child is compared with the exact settings inputs by Selection; a
// saved change is pending, never presented as applied.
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

// GetConfig returns the candidate view together with the confirmed-baseline
// state and the observed runtime state. Settings from the candidate are
// returned for editing; the confirmed document is never replaced by a
// candidate write.
func (e *Engine) GetConfig(ctx context.Context) (ConfigView, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.configViewLocked(ctx)
}

// configViewLocked builds the configuration view. The caller holds e.mu.
func (e *Engine) configViewLocked(ctx context.Context) (ConfigView, error) {
	snap, err := e.candidates.Load()
	if err != nil {
		return ConfigView{}, err
	}
	confirmed := snap.Confirmed
	candidate := snap.Candidate
	candRev := snap.Revision
	confirmedState, confirmedRev := e.confirmedBaseline(confirmed)
	candidateState := CandidateStateUnknown
	if confirmedState == ConfirmedStateConfirmed && confirmedRev != nil {
		if candRev == *confirmedRev {
			candidateState = CandidateStateUnchanged
		} else {
			candidateState = CandidateStateModified
		}
	}

	runtime := RuntimeConfigState{ApplicationState: ApplicationUnknown}
	if status, statusErr := e.process.Status(ctx); statusErr == nil {
		runtime.ProcessRunning = status.Running
	}
	if sel, selErr := e.Selection(ctx); selErr == nil {
		runtime.ApplicationState = sel.ApplicationState
		if sel.ApplicationState == ApplicationApplied && confirmedRev != nil {
			rev := *confirmedRev
			runtime.AppliedRevision = &rev
		}
	}

	return ConfigView{
		Revision:          candRev,
		Settings:          candidate,
		ConfirmedSettings: confirmed,
		ConfigState:       candidateState,
		CandidateRevision: candRev,
		CandidateState:    candidateState,
		ConfirmedRevision: confirmedRev,
		ConfirmedState:    confirmedState,
		Runtime:           runtime,
	}, nil
}

// confirmedBaseline reports whether settings.json is backed by a complete v2
// confirmed marker and a valid, matching last-good snapshot at the same
// revision and configuration hash. A v1 revision-only marker, a missing or
// corrupt snapshot, or any mismatch is reported as unknown, never as confirmed.
func (e *Engine) confirmedBaseline(confirmed config.Config) (string, *int64) {
	body, err := e.store.Read(config.ConfirmedMarkerFileName)
	if err != nil {
		return ConfirmedStateUnknown, nil
	}
	snap, _, _, err := config.ReadConfirmedSnapshot(e.store, body)
	if err != nil {
		return ConfirmedStateUnknown, nil
	}
	rev, err := ConfigRevision(confirmed)
	if err != nil || rev != snap.EditableRevision {
		return ConfirmedStateUnknown, nil
	}
	configSHA, err := config.ConfirmedConfigSHA256(confirmed)
	if err != nil || configSHA != snap.ConfigSHA256 {
		return ConfirmedStateUnknown, nil
	}
	return ConfirmedStateConfirmed, &rev
}

// SaveConfig validates the complete settings document and persists it to
// settings.json only when expectedRevision matches the current document. It
// is the confirmed-configuration write seam; config.set does not call it
// (config.set edits only the candidate through SaveCandidateConfig).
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

// SaveCandidateConfig validates the document and writes only the persistent
// candidate document. It never changes settings.json, running Xray, Policy
// Manager state, last-good or enable/disable intent.
func (e *Engine) SaveCandidateConfig(ctx context.Context, cfg config.Config, expectedRevision int64) (ConfigView, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	result := e.candidates.Save(cfg, expectedRevision)
	if result.Err != nil {
		return ConfigView{}, result.Err
	}
	return e.configViewLocked(ctx)
}

// DiscardCandidateConfig restores the candidate from the confirmed baseline
// when one exists. It never changes settings.json, running Xray, Policy
// Manager state, last-good or enable/disable intent, and it fails explicitly
// without touching the candidate when no confirmed baseline exists.
func (e *Engine) DiscardCandidateConfig(ctx context.Context, expectedRevision int64) (ConfigView, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	confirmed, err := e.loadSettings()
	if err != nil {
		return ConfigView{}, err
	}
	state, confirmedRev := e.confirmedBaseline(confirmed)
	if state != ConfirmedStateConfirmed || confirmedRev == nil {
		return ConfigView{}, vmerrors.New(vmerrors.CodeConflict, "engine.discard",
			"no confirmed configuration baseline exists; candidate was not modified")
	}
	result := e.candidates.Restore(confirmed, expectedRevision)
	if result.Err != nil {
		return ConfigView{}, result.Err
	}
	return e.configViewLocked(ctx)
}
