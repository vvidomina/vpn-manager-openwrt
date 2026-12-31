package engine

import (
	"context"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// PreparedCandidate is a candidate Xray artifact compiled and validated by the
// Xray Manager without starting a process or changing persistent files.
type PreparedCandidate struct {
	ConfigJSON []byte
	Record     Applied
}

// PrepareCandidate compiles and validates a candidate configuration through the
// existing Xray Manager build/validate path. It performs no process start and
// no persistent write, so a P1 failure has no runtime or disk side effects.
func (e *Engine) PrepareCandidate(ctx context.Context, cfg config.Config) (PreparedCandidate, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	servers, err := e.servers.Servers(ctx, "")
	if err != nil {
		return PreparedCandidate{}, err
	}
	profile, scoped, _, err := e.resolve(ctx, cfg, servers, "", "")
	if err != nil {
		return PreparedCandidate{}, err
	}
	ruleset, err := e.compileProfile(ctx, profile)
	if err != nil {
		return PreparedCandidate{}, err
	}
	if err := e.checkGeoAssets(ctx, ruleset); err != nil {
		return PreparedCandidate{}, err
	}
	pin := ""
	if cfg.SelectionMode == config.SelectionManual && cfg.ManualServerID != nil {
		pin = strings.TrimSpace(*cfg.ManualServerID)
	}
	in, err := e.buildInput(ctx, cfg, ruleset, scoped, pin)
	if err != nil {
		return PreparedCandidate{}, err
	}
	inputsDigest, err := digestInput(in)
	if err != nil {
		return PreparedCandidate{}, vmerrors.Wrap(vmerrors.CodeInternal, "engine.digest", err)
	}
	result, err := e.process.Build(ctx, in)
	if err != nil {
		return PreparedCandidate{}, err
	}
	if err := e.process.Validate(ctx, result.ConfigJSON); err != nil {
		return PreparedCandidate{}, err
	}
	savedOverride := ""
	if cfg.ManualServerID != nil {
		savedOverride = *cfg.ManualServerID
	}
	record := Applied{
		Strategy:           string(cfg.Strategy),
		SelectionMode:      string(cfg.SelectionMode),
		ManualServer:       pin,
		SavedStrategy:      string(cfg.Strategy),
		SavedSelectionMode: string(cfg.SelectionMode),
		SavedOverride:      savedOverride,
		ProfileID:          profile.ID,
		ServerIDs:          serverIDs(scoped),
		ConfigSHA256:       sha256Hex(result.ConfigJSON),
		InputsSHA256:       inputsDigest,
		AppliedAt:          e.now(),
	}
	return PreparedCandidate{ConfigJSON: result.ConfigJSON, Record: record}, nil
}

// PersistedArtifact returns the current confirmed Xray configuration bytes from
// the persistent root. It is used as the previous rollback artifact.
func (e *Engine) PersistedArtifact() ([]byte, error) {
	return e.store.Read(ConfigFile)
}

// ActivateCommitted updates the process-local applied record after the
// Transaction Manager has durably committed this artifact. It writes nothing.
func (e *Engine) ActivateCommitted(record Applied) error {
	if strings.TrimSpace(record.ConfigSHA256) == "" || strings.TrimSpace(record.ProfileID) == "" {
		return vmerrors.New(vmerrors.CodeInvalidState, "engine.activate_committed", "committed engine record is incomplete")
	}
	record.Durable = true
	owners := make(map[string]string, len(record.ServerIDs))
	for _, id := range record.ServerIDs {
		owners[xray.ServerTag(id)] = id
	}
	copyRecord := record
	e.obsMu.Lock()
	e.applied = &copyRecord
	e.tagOwner = owners
	e.obsMu.Unlock()
	return nil
}
