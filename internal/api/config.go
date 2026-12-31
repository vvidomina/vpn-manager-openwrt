package api

import (
	"context"
	"fmt"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/txn"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// ConfigRuntime is the configuration surface used by vpnmanager.config. The
// engine implements it; a nil runtime keeps the object unsupported.
//
// SaveConfig is the confirmed-configuration write seam retained for the
// committed configuration path; config.set uses SaveCandidateConfig and never
// mutates the confirmed configuration or Policy Manager state.
type ConfigRuntime interface {
	GetConfig(ctx context.Context) (engine.ConfigView, error)
	SaveConfig(ctx context.Context, cfg config.Config, expectedRevision int64) (engine.ConfigView, error)
	SaveCandidateConfig(ctx context.Context, cfg config.Config, expectedRevision int64) (engine.ConfigView, error)
	DiscardCandidateConfig(ctx context.Context, expectedRevision int64) (engine.ConfigView, error)
}

func (s *Service) configCall(ctx context.Context, method string, args map[string]any) (map[string]any, error) {
	if method == "apply" {
		return s.configApply(ctx, args)
	}
	if method == "recover" {
		return s.configRecover(ctx)
	}
	cr, ok := s.runtime.(ConfigRuntime)
	if !ok || s.runtime == nil {
		return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.config."+method,
			"engine is not available")
	}
	switch method {
	case "get":
		view, err := cr.GetConfig(ctx)
		if err != nil {
			return nil, err
		}
		return configViewMap(view), nil

	case "set":
		patch, ok := args["patch"].(map[string]any)
		if !ok || patch == nil {
			return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.config.set",
				"patch must be an object")
		}
		expected, err := requiredRevision(args, "vpnmanager.config.set")
		if err != nil {
			return nil, err
		}
		view, err := cr.GetConfig(ctx)
		if err != nil {
			return nil, err
		}
		cfg, err := applyConfigPatch(view.Settings, patch, "vpnmanager.config.set")
		if err != nil {
			return nil, err
		}
		saved, err := cr.SaveCandidateConfig(ctx, cfg, expected)
		if err != nil {
			return nil, err
		}
		return configMutationMap(saved), nil

	case "discard":
		expected, err := requiredRevision(args, "vpnmanager.config.discard")
		if err != nil {
			return nil, err
		}
		discarded, err := cr.DiscardCandidateConfig(ctx, expected)
		if err != nil {
			return nil, err
		}
		return configMutationMap(discarded), nil

	case "validate":
		view, err := cr.GetConfig(ctx)
		if err != nil {
			return nil, err
		}
		cfg := view.Settings
		if raw, exists := args["settings"]; exists {
			patch, ok := raw.(map[string]any)
			if !ok || patch == nil {
				return nil, vmerrors.New(vmerrors.CodeInvalidArgument, "vpnmanager.config.validate",
					"settings must be an object")
			}
			cfg, err = applyConfigPatch(cfg, patch, "vpnmanager.config.validate")
			if err != nil {
				return nil, err
			}
		}
		if err := cfg.Validate(); err != nil {
			return map[string]any{"valid": false, "errors": []any{err.Error()}}, nil
		}
		return map[string]any{"valid": true, "errors": []any{}}, nil
	}
	return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.config."+method,
		"method is not implemented in this phase")
}

// configApply is the single Apply entry point for LuCI, ubus and CLI. Every
// caller invokes the same complete P0–P8 Transaction Manager pipeline; there
// is no browser-only or direct bypass. Expected-revision validation happens
// before any side effect, and the Core operation slot serializes execution.
func (s *Service) configApply(ctx context.Context, args map[string]any) (map[string]any, error) {
	expected, err := requiredRevision(args, "vpnmanager.config.apply")
	if err != nil {
		return nil, err
	}
	if s.transactions == nil || s.core == nil {
		return nil, vmerrors.New(vmerrors.CodeInvalidState, "vpnmanager.config.apply",
			"transaction manager is not available")
	}
	if cr, ok := s.runtime.(ConfigRuntime); ok && s.runtime != nil {
		view, err := cr.GetConfig(ctx)
		if err != nil {
			return nil, err
		}
		if view.CandidateRevision != expected {
			return nil, vmerrors.New(vmerrors.CodeConflict, "vpnmanager.config.apply",
				"expected_revision does not match the current candidate revision")
		}
	}
	token := strArg(args, "client_token")
	opID, started, err := s.core.SubmitOperation("vpnmanager.config.apply", token)
	if err != nil {
		return nil, err
	}
	if !started {
		return map[string]any{"op_id": opID}, nil
	}
	base := s.baseCtx
	if base == nil {
		base = context.Background()
	}
	_ = s.core.SetOperationProgress(opID, string(txn.PhasePrepare), 5)
	go func() {
		req := txn.Request{
			OpID:             opID,
			Reason:           "config.apply",
			ExpectedRevision: expected,
			RevisionSet:      true,
			ClientToken:      token,
			OnPhase: func(p txn.Phase) {
				_ = s.core.SetOperationProgress(opID, string(p), phaseProgress(p))
			},
		}
		op, applyErr := s.transactions.Begin(base, req)
		if applyErr == nil && op.State == txn.StateCommitted {
			// Publish only the authoritative runtime Intent from the confirmed
			// settings document. Apply never forces Intent to enabled.
			if cr, ok := s.runtime.(ConfigRuntime); ok && s.runtime != nil {
				if view, verr := cr.GetConfig(base); verr == nil {
					_ = s.core.SetIntent(base, view.Settings.Intent == config.IntentEnabled)
				}
			}
		}
		_ = s.core.FinishOperation(opID, applyErr)
	}()
	return map[string]any{"op_id": opID}, nil
}

// configRecover is the explicit administrator recovery action for an
// unresolved transaction recovery failure (S-5). It retries recovery, resumes
// the Core lifecycle if startup was gated, and then verifies actual runtime
// state. The management plane stays available throughout.
func (s *Service) configRecover(ctx context.Context) (map[string]any, error) {
	if s.transactions == nil || s.core == nil {
		return nil, vmerrors.New(vmerrors.CodeInvalidState, "vpnmanager.config.recover",
			"transaction manager is not available")
	}
	base := s.baseCtx
	if base == nil {
		base = ctx
	}
	report, err := s.transactions.Recover(base)
	if err != nil {
		return nil, err
	}
	if !s.core.Ready() {
		if retryErr := s.core.RetryStart(base); retryErr != nil {
			return nil, retryErr
		}
	}
	if recErr := s.transactions.ReconcileRuntime(base); recErr != nil {
		return nil, recErr
	}
	out := map[string]any{
		"recovered": report.Recovered,
		"state":     report.State,
	}
	if report.Outcome != "" {
		out["outcome"] = report.Outcome
	}
	if report.Reason != "" {
		out["reason"] = report.Reason
	}
	if report.Attempt != 0 {
		out["attempt"] = int64(report.Attempt)
	}
	return out, nil
}

func phaseProgress(p txn.Phase) int {
	switch p {
	case txn.PhasePrepare:
		return 5
	case txn.PhaseValidate:
		return 15
	case txn.PhasePreflightOutbound:
		return 25
	case txn.PhaseStagePolicy:
		return 35
	case txn.PhaseStartEngine:
		return 55
	case txn.PhaseApplyPolicy:
		return 70
	case txn.PhaseTrial:
		return 85
	case txn.PhaseCommit:
		return 95
	case txn.PhaseRollback:
		return 100
	default:
		return 0
	}
}

// configViewMap converts a ConfigView to the ubus response. Only safe
// settings fields are exposed; the confirmed settings document and any
// secret-bearing data are never returned.
func configViewMap(view engine.ConfigView) map[string]any {
	return map[string]any{
		"revision":           view.Revision,
		"candidate_revision": view.CandidateRevision,
		"settings":           settingsMap(view.Settings),
		"config_state":       view.ConfigState,
		"candidate_state":    view.CandidateState,
		"confirmed_state":    view.ConfirmedState,
		"confirmed_revision": optionalInt64(view.ConfirmedRevision),
		"runtime": map[string]any{
			"process_running":   view.Runtime.ProcessRunning,
			"application_state": view.Runtime.ApplicationState,
			"applied_revision":  optionalInt64(view.Runtime.AppliedRevision),
		},
	}
}

func configMutationMap(view engine.ConfigView) map[string]any {
	return map[string]any{
		"revision":           view.Revision,
		"candidate_revision": view.CandidateRevision,
		"config_state":       view.ConfigState,
		"candidate_state":    view.CandidateState,
		"confirmed_state":    view.ConfirmedState,
		"confirmed_revision": optionalInt64(view.ConfirmedRevision),
	}
}

func optionalInt64(value *int64) any {
	if value == nil {
		return nil
	}
	return *value
}

func settingsMap(cfg config.Config) map[string]any {
	allowlist := make([]any, 0, len(cfg.UDP.Allowlist))
	for _, r := range cfg.UDP.Allowlist {
		allowlist = append(allowlist, map[string]any{"from": int64(r.From), "to": int64(r.To)})
	}
	out := map[string]any{
		"schema_version":    int64(cfg.SchemaVersion),
		"intent":            string(cfg.Intent),
		"strategy":          string(cfg.Strategy),
		"selection_mode":    string(cfg.SelectionMode),
		"manual_server_id":  nil,
		"active_profile_id": cfg.ActiveProfileID,
		"direct_on_failure": cfg.DirectOnFail,
		"subscription": map[string]any{
			"autoupdate": map[string]any{
				"enabled":        cfg.Subscription.Autoupdate.Enabled,
				"interval_hours": int64(cfg.Subscription.Autoupdate.IntervalHours),
			},
		},
		"udp": map[string]any{"allowlist": allowlist},
		"ui":  map[string]any{"show_advanced": cfg.UI.ShowAdvanced},
	}
	if cfg.ManualServerID != nil {
		out["manual_server_id"] = *cfg.ManualServerID
	}
	if cfg.Logs != nil && cfg.Logs.Level != "" {
		out["logs"] = map[string]any{"level": cfg.Logs.Level}
	}
	return out
}

func requiredRevision(args map[string]any, method string) (int64, error) {
	raw, exists := args["expected_revision"]
	if !exists {
		return 0, vmerrors.New(vmerrors.CodeInvalidArgument, method, "expected_revision is required")
	}
	n, ok := strictInt(raw)
	if !ok || n < 0 {
		return 0, vmerrors.New(vmerrors.CodeInvalidArgument, method,
			"expected_revision must be a non-negative integer")
	}
	return int64(n), nil
}

// applyConfigPatch changes only the approved setting. Unknown fields are
// rejected so a caller cannot believe another setting was saved.
func applyConfigPatch(cfg config.Config, patch map[string]any, method string) (config.Config, error) {
	for key := range patch {
		if key != "direct_on_failure" && key != "udp" {
			return config.Config{}, vmerrors.New(vmerrors.CodeInvalidArgument, method,
				fmt.Sprintf("unsupported settings field: %s", key))
		}
	}
	if raw, exists := patch["direct_on_failure"]; exists {
		value, ok := raw.(bool)
		if !ok {
			return config.Config{}, vmerrors.New(vmerrors.CodeInvalidArgument, method,
				"direct_on_failure must be a boolean")
		}
		cfg.DirectOnFail = value
	}
	if raw, exists := patch["udp"]; exists {
		udp, ok := raw.(map[string]any)
		if !ok {
			return config.Config{}, vmerrors.New(vmerrors.CodeInvalidArgument, method, "udp must be an object")
		}
		for key := range udp {
			if key != "allowlist" {
				return config.Config{}, vmerrors.New(vmerrors.CodeInvalidArgument, method,
					fmt.Sprintf("unsupported udp field: %s", key))
			}
		}
		items, ok := udp["allowlist"].([]any)
		if !ok {
			return config.Config{}, vmerrors.New(vmerrors.CodeInvalidArgument, method,
				"udp.allowlist must be an array")
		}
		allowlist := make([]config.PortRange, 0, len(items))
		for i, item := range items {
			entry, ok := item.(map[string]any)
			if !ok {
				return config.Config{}, vmerrors.New(vmerrors.CodeInvalidArgument, method,
					fmt.Sprintf("udp.allowlist[%d] must be an object", i))
			}
			for key := range entry {
				if key != "from" && key != "to" && key != "port" {
					return config.Config{}, vmerrors.New(vmerrors.CodeInvalidArgument, method,
						fmt.Sprintf("unsupported udp.allowlist[%d] field: %s", i, key))
				}
			}
			from, fromOK := strictInt(entry["from"])
			to, toOK := strictInt(entry["to"])
			if port, hasPort := entry["port"]; hasPort {
				if _, hasFrom := entry["from"]; hasFrom {
					return config.Config{}, vmerrors.New(vmerrors.CodeInvalidArgument, method,
						fmt.Sprintf("udp.allowlist[%d] must use either port or from/to", i))
				}
				if _, hasTo := entry["to"]; hasTo {
					return config.Config{}, vmerrors.New(vmerrors.CodeInvalidArgument, method,
						fmt.Sprintf("udp.allowlist[%d] must use either port or from/to", i))
				}
				p, ok := strictInt(port)
				if !ok {
					return config.Config{}, vmerrors.New(vmerrors.CodeInvalidArgument, method,
						fmt.Sprintf("udp.allowlist[%d].port must be an integer", i))
				}
				from, to, fromOK, toOK = p, p, true, true
			}
			if !fromOK || !toOK {
				return config.Config{}, vmerrors.New(vmerrors.CodeInvalidArgument, method,
					fmt.Sprintf("udp.allowlist[%d] requires integer from and to", i))
			}
			allowlist = append(allowlist, config.PortRange{From: from, To: to})
		}
		cfg.UDP.Allowlist = allowlist
	}
	if err := cfg.Validate(); err != nil {
		return config.Config{}, err
	}
	return cfg, nil
}
