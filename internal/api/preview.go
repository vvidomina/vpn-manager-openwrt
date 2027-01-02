package api

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
	"github.com/vvidomina/vpn-manager-openwrt/internal/xray"
)

// ProfilePreviewer compiles and validates supplied Builder profile contents
// without saving the profile or mutating runtime state.
type ProfilePreviewer interface {
	PreviewProfile(ctx context.Context, p profiles.Profile) (engine.ProfilePreview, error)
}

// SetProfilePreviewer registers the non-activating profile preview surface.
func (s *Service) SetProfilePreviewer(p ProfilePreviewer) { s.previewer = p }

func (s *Service) profilePreview(ctx context.Context, args map[string]any) (map[string]any, error) {
	if s.previewer == nil {
		return nil, vmerrors.New(vmerrors.CodeUnsupported, "vpnmanager.profiles.preview",
			"profile preview is not available")
	}
	p, err := parseProfileFor("vpnmanager.profiles.preview", args["profile"])
	if err != nil {
		return nil, err
	}
	res, err := s.previewer.PreviewProfile(ctx, p)
	if err != nil {
		return nil, err
	}
	redacted, err := redactXrayConfig(res.ConfigJSON)
	if err != nil {
		return nil, vmerrors.Wrap(vmerrors.CodeInternal, "vpnmanager.profiles.preview", err)
	}
	return map[string]any{
		"valid":         true,
		"config":        redacted,
		"config_sha256": res.ConfigSHA256,
		"xray_version":  res.XrayVersion,
		"validation": map[string]any{
			"valid":          true,
			"tool":           "xray",
			"version":        xray.PinnedVersion,
			"command":        "xray run -test",
			"result":         "ok",
			"binary_version": res.XrayVersion,
		},
	}, nil
}

var sensitiveConfigKeys = map[string]bool{
	"id": true, "password": true, "pass": true, "uuid": true,
	"privatekey": true, "publickey": true, "shortid": true, "spiderx": true,
	"address": true, "server": true, "host": true, "servername": true, "sni": true,
	"auth": true, "secret": true, "token": true, "key": true, "path": true,
	"servicename": true, "authority": true, "email": true,
	"pinnedpeercertsha256": true, "echconfiglist": true,
}

var uuidPattern = regexp.MustCompile(`(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\b`)

// redactXrayConfig returns a pretty-printed copy of the generated
// configuration for UI display. Credentials, UUIDs, server addresses, keys
// and header values are replaced; routing structure and tags stay visible.
// The validated bytes are never modified.
func redactXrayConfig(data []byte) (string, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var root any
	if err := dec.Decode(&root); err != nil {
		return "", err
	}
	redacted := redactConfigValue(root)
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(redacted); err != nil {
		return "", err
	}
	return out.String(), nil
}

func redactConfigValue(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, val := range t {
			lk := strings.ToLower(k)
			if sensitiveConfigKeys[lk] {
				out[k] = "[REDACTED]"
				continue
			}
			if lk == "headers" {
				out[k] = redactHeaderValues(val)
				continue
			}
			out[k] = redactConfigValue(val)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i := range t {
			out[i] = redactConfigValue(t[i])
		}
		return out
	case string:
		return uuidPattern.ReplaceAllString(t, "[REDACTED]")
	default:
		return v
	}
}

func redactHeaderValues(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k := range t {
			out[k] = "[REDACTED]"
		}
		return out
	default:
		return "[REDACTED]"
	}
}
