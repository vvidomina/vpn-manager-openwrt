package api

import (
	"context"
	"fmt"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// ConfigRuntime is the settings surface used by vpnmanager.config. The engine
// implements it; a nil runtime keeps the object unsupported.
type ConfigRuntime interface {
	GetConfig(ctx context.Context) (engine.ConfigView, error)
	SaveConfig(ctx context.Context, cfg config.Config, expectedRevision int64) (engine.ConfigView, error)
}

func (s *Service) configCall(ctx context.Context, method string, args map[string]any) (map[string]any, error) {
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
		return map[string]any{
			"revision":     view.Revision,
			"settings":     settingsMap(view.Settings),
			"config_state": view.ConfigState,
		}, nil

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
		saved, err := cr.SaveConfig(ctx, cfg, expected)
		if err != nil {
			return nil, err
		}
		return map[string]any{"revision": saved.Revision, "config_state": saved.ConfigState}, nil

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
