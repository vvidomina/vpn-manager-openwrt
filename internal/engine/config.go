package engine

import (
	"context"
	"fmt"
	"hash/fnv"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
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
	Revision          int64
	Settings          config.Config
	ConfigState       string
	CandidateRevision int64
	CandidateState    string
	ConfirmedRevision *int64
	ConfirmedState    string
	Runtime           RuntimeConfigState
}

// ConfigRevision derives a stable non-negative int32-compatible revision from
// the canonical settings document. The same deterministic function is used
// for the candidate revision and for the confirmed baseline revision.
func ConfigRevision(cfg config.Config) (int64, error) {
	body, err := config.Marshal(cfg)
	if err != nil {
		return 0, err
	}
	h := fnv.New64a()
	_, _ = h.Write(body)
	return int64(h.Sum64() & 0x7fffffff), nil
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
	confirmed, err := e.loadSettings()
	if err != nil {
		return ConfigView{}, err
	}
	candidate, _, err := e.loadCandidate(confirmed)
	if err != nil {
		return ConfigView{}, err
	}
	candRev, err := ConfigRevision(candidate)
	if err != nil {
		return ConfigView{}, err
	}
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
		ConfigState:       e.configState(ctx),
		CandidateRevision: candRev,
		CandidateState:    candidateState,
		ConfirmedRevision: confirmedRev,
		ConfirmedState:    confirmedState,
		Runtime:           runtime,
	}, nil
}

// confirmedBaseline reports whether settings.json is backed by a valid
// confirmed marker at the same revision. A missing, corrupt, unsupported or
// mismatched marker is reported as unknown, never as confirmed.
func (e *Engine) confirmedBaseline(confirmed config.Config) (string, *int64) {
	body, err := e.store.Read(config.ConfirmedMarkerFileName)
	if err != nil {
		return ConfirmedStateUnknown, nil
	}
	markerRev, err := config.ParseConfirmedMarker(body)
	if err != nil {
		return ConfirmedStateUnknown, nil
	}
	rev, err := ConfigRevision(confirmed)
	if err != nil || rev != markerRev {
		return ConfirmedStateUnknown, nil
	}
	return ConfirmedStateConfirmed, &rev
}

// loadCandidate reads the persistent candidate document. A missing candidate
// is not an error: the confirmed settings document is the effective candidate
// baseline until the first candidate write. A corrupt or unsupported candidate
// is an error and never falls back to the confirmed document.
func (e *Engine) loadCandidate(confirmed config.Config) (config.Config, bool, error) {
	body, err := e.store.Read(config.CandidateFileName)
	if err != nil {
		if vmerrors.Is(err, vmerrors.CodeNotFound) {
			return confirmed, false, nil
		}
		return config.Config{}, false, vmerrors.Wrap(vmerrors.CodeStorage, "engine.candidate", err)
	}
	cfg, err := config.ParseCandidate(body)
	if err != nil {
		return config.Config{}, true, err
	}
	return cfg, true, nil
}

func (e *Engine) saveCandidate(cfg config.Config) error {
	body, err := config.MarshalCandidate(cfg)
	if err != nil {
		return err
	}
	outcome, err := e.store.WriteAtomicOutcome(config.CandidateFileName, body, storage.FileMode)
	if err != nil {
		return vmerrors.Wrap(vmerrors.CodeStorage, "engine.candidate",
			fmt.Errorf("candidate: published=%t: %w", outcome.Published(), err))
	}
	return nil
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
	confirmed, err := e.loadSettings()
	if err != nil {
		return ConfigView{}, err
	}
	current, _, err := e.loadCandidate(confirmed)
	if err != nil {
		return ConfigView{}, err
	}
	rev, err := ConfigRevision(current)
	if err != nil {
		return ConfigView{}, err
	}
	if expectedRevision != rev {
		return ConfigView{}, vmerrors.New(vmerrors.CodeConflict, "engine.candidate",
			"expected_revision does not match the candidate revision")
	}
	if err := cfg.Validate(); err != nil {
		return ConfigView{}, err
	}
	if err := e.saveCandidate(cfg); err != nil {
		return ConfigView{}, err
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
		return ConfigView{}, vmerrors.New(vmerrors.CodeInvalidState, "engine.discard",
			"no confirmed configuration baseline exists; candidate was not modified")
	}
	current, found, err := e.loadCandidate(confirmed)
	if err != nil {
		return ConfigView{}, err
	}
	rev, err := ConfigRevision(current)
	if err != nil {
		return ConfigView{}, err
	}
	if expectedRevision != rev {
		return ConfigView{}, vmerrors.New(vmerrors.CodeConflict, "engine.discard",
			"expected_revision does not match the candidate revision")
	}
	if !found || rev != *confirmedRev {
		if err := e.saveCandidate(confirmed); err != nil {
			return ConfigView{}, err
		}
	}
	return e.configViewLocked(ctx)
}
