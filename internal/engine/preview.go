package engine

import (
	"context"
	"strings"

	"github.com/vvidomina/vpn-manager-openwrt/internal/config"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/subscriptions"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

// ProfilePreview is the non-activating result of compiling supplied profile
// contents with the current saved settings and enabled server set.
type ProfilePreview struct {
	ConfigJSON   []byte
	ConfigSHA256 string
	InputsSHA256 string
	ProfileID    string
	XrayVersion  string
}

// VersionVerifier verifies the pinned Xray binary identity. The production
// *xray.ProcessManager implements it; a process double without it cannot
// produce a version-verified preview.
type VersionVerifier interface {
	VerifyVersion(ctx context.Context) (string, error)
}

// PreviewProfile compiles and validates the supplied profile contents through
// the same compiler and pinned-Xray validation path as PrepareCandidate,
// without saving the profile, staging a candidate, starting a transaction or
// touching the Xray process or Policy Manager.
func (e *Engine) PreviewProfile(ctx context.Context, p profiles.Profile) (ProfilePreview, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	p.ID = strings.TrimSpace(p.ID)
	if p.ID == profiles.RestrictedProfile().ID {
		return ProfilePreview{}, vmerrors.New(vmerrors.CodeForbidden, "vpnmanager.profiles.preview",
			"the restricted profile cannot be previewed as editable contents")
	}
	if p.Restricted {
		return ProfilePreview{}, vmerrors.New(vmerrors.CodeForbidden, "vpnmanager.profiles.preview",
			"a profile cannot be marked restricted by the user")
	}
	p.Name = strings.TrimSpace(p.Name)
	p.Normalize()
	if err := p.Validate(); err != nil {
		code := vmerrors.CodeOf(err)
		if code == "" {
			code = vmerrors.CodeValidation
		}
		return ProfilePreview{}, vmerrors.New(code, "vpnmanager.profiles.preview", err.Error())
	}

	cfg, err := e.loadSettings()
	if err != nil {
		return ProfilePreview{}, err
	}
	servers, err := e.servers.Servers(ctx, "")
	if err != nil {
		return ProfilePreview{}, err
	}
	// Same server scoping as resolve() for an explicitly selected profile.
	scoped := make([]subscriptions.Server, 0, len(servers))
	for _, s := range servers {
		if !s.Enabled {
			continue
		}
		if s.Restricted == p.Restricted {
			scoped = append(scoped, s)
		}
	}
	if len(scoped) == 0 {
		return ProfilePreview{}, vmerrors.New(vmerrors.CodeConflict, "vpnmanager.profiles.preview",
			"no enabled server is compatible with the profile")
	}
	pin := ""
	if cfg.SelectionMode == config.SelectionManual && cfg.ManualServerID != nil {
		pin = strings.TrimSpace(*cfg.ManualServerID)
		if _, ok := findByID(scoped, pin); !ok {
			return ProfilePreview{}, vmerrors.New(vmerrors.CodeConflict, "vpnmanager.profiles.preview",
				"the manually selected server is not compatible with the profile")
		}
	}

	if e.geodata != nil {
		if err := e.geodata.ValidateProfileReferences(ctx, p); err != nil {
			return ProfilePreview{}, vmerrors.New(vmerrors.CodeNotFound, "vpnmanager.profiles.preview",
				"geodata unavailable: "+err.Error())
		}
	}
	ruleset, err := e.compileProfile(ctx, p)
	if err != nil {
		code := vmerrors.CodeOf(err)
		if code == "" {
			code = vmerrors.CodeValidation
		}
		msg := err.Error()
		lower := strings.ToLower(msg)
		if strings.Contains(lower, "geosite") || strings.Contains(lower, "geoip") || strings.Contains(lower, "geodata") {
			return ProfilePreview{}, vmerrors.New(vmerrors.CodeNotFound, "vpnmanager.profiles.preview",
				"geodata unavailable: "+msg)
		}
		return ProfilePreview{}, vmerrors.New(code, "vpnmanager.profiles.preview", msg)
	}
	if err := e.checkGeoAssets(ctx, ruleset); err != nil {
		return ProfilePreview{}, vmerrors.New(vmerrors.CodeNotFound, "vpnmanager.profiles.preview",
			"geodata unavailable: "+err.Error())
	}

	in, err := e.buildInput(ctx, cfg, ruleset, scoped, pin)
	if err != nil {
		return ProfilePreview{}, err
	}
	inputsDigest, err := digestInput(in)
	if err != nil {
		return ProfilePreview{}, vmerrors.Wrap(vmerrors.CodeInternal, "engine.digest", err)
	}
	result, err := e.process.Build(ctx, in)
	if err != nil {
		return ProfilePreview{}, err
	}
	verifier, ok := e.process.(VersionVerifier)
	if !ok {
		return ProfilePreview{}, vmerrors.New(vmerrors.CodeInternal, "vpnmanager.profiles.preview",
			"xray binary version verification is not available")
	}
	version, err := verifier.VerifyVersion(ctx)
	if err != nil {
		return ProfilePreview{}, err
	}
	if err := e.process.Validate(ctx, result.ConfigJSON); err != nil {
		return ProfilePreview{}, err
	}
	return ProfilePreview{
		ConfigJSON:   result.ConfigJSON,
		ConfigSHA256: sha256Hex(result.ConfigJSON),
		InputsSHA256: inputsDigest,
		ProfileID:    p.ID,
		XrayVersion:  version,
	}, nil
}
