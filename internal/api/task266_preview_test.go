package api

import (
	"context"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/engine"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

type fakePreviewer struct {
	calls int
	got   profiles.Profile
	res   engine.ProfilePreview
	err   error
}

func (f *fakePreviewer) PreviewProfile(_ context.Context, p profiles.Profile) (engine.ProfilePreview, error) {
	f.calls++
	f.got = p
	return f.res, f.err
}

func TestTask266ProfilePreviewUsesUnsavedInputAndRedactsDisplay(t *testing.T) {
	svc := New(nil)
	fp := &fakeProfiles{items: []profiles.Profile{{
		ID: "prf_work", Name: "Stored", Mode: profiles.ModeSelective,
		DefaultAction: profiles.ActionDirect, DomainStrategy: profiles.StrategyIPIfNonMatch,
		Revision: 4, State: profiles.StateSaved,
		Rules: []profiles.Rule{{ID: "r1", Action: profiles.ActionProxy, DomainSuffixes: []string{"stored.example"}}},
	}}}
	pv := &fakePreviewer{res: engine.ProfilePreview{
		ConfigJSON: []byte(`{
		  "outbounds": [
		    {"tag": "srv-1", "protocol": "vless", "settings": {"vnext": [{"address": "203.0.113.9", "port": 443, "users": [{"id": "11111111-1111-4111-8111-111111111111", "encryption": "none", "flow": "xtls-rprx-vision"}]}]},
		     "streamSettings": {"realitySettings": {"publicKey": "PUBKEYVALUE", "shortId": "abcd1234", "serverName": "node.example", "spiderX": "/spider"}}},
		    {"tag": "direct", "protocol": "freedom", "settings": {}},
		    {"tag": "blackhole", "protocol": "blackhole", "settings": {}}
		  ],
		  "routing": {"domainStrategy": "IPIfNonMatch", "rules": [{"domain": ["domain:unsaved.example"], "outboundTag": "vpn"}]}
		}`),
		ConfigSHA256: "cfg-sha",
		XrayVersion:  "Xray 26.11.9 (Xray, Penetrates Everything.) Custom (go1.27.5 linux/amd64)",
	}}
	svc.SetProfiles(fp)
	svc.SetProfilePreviewer(pv)
	ctx := context.Background()

	res, err := svc.Invoke(ctx, "vpnmanager.profiles", "preview", map[string]any{
		"profile": map[string]any{
			"id": "prf_work", "name": "Unsaved Edit", "mode": "selective",
			"default_action": "direct", "domain_strategy": "IPIfNonMatch",
			"rules": []any{map[string]any{"id": "r1", "action": "block", "exact_domains": []any{"unsaved.example"}}},
		},
	})
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	if pv.calls != 1 || pv.got.Name != "Unsaved Edit" || pv.got.Rules[0].Action != profiles.ActionBlock ||
		len(pv.got.Rules[0].ExactDomains) != 1 || pv.got.Rules[0].ExactDomains[0] != "unsaved.example" {
		t.Fatalf("preview did not receive the supplied unsaved profile: %+v", pv.got)
	}
	stored := fp.items[0]
	if fp.saveCalls != 0 || stored.Name != "Stored" || stored.Revision != 4 ||
		stored.Rules[0].DomainSuffixes[0] != "stored.example" {
		t.Fatalf("preview mutated the stored profile or called Save: %+v saveCalls=%d", stored, fp.saveCalls)
	}
	if res["valid"] != true || res["config_sha256"] != "cfg-sha" {
		t.Fatalf("unexpected preview metadata: %+v", res)
	}
	validation, _ := res["validation"].(map[string]any)
	if validation["valid"] != true || validation["version"] != "26.11.9" || validation["result"] != "ok" {
		t.Fatalf("unexpected validation result: %+v", validation)
	}
	config, _ := res["config"].(string)
	for _, secret := range []string{"203.0.113.9", "11111111-1111-4111-8111-111111111111", "PUBKEYVALUE", "abcd1234", "node.example", "/spider"} {
		if strings.Contains(config, secret) {
			t.Fatalf("redacted preview leaked %q: %s", secret, config)
		}
	}
	for _, keep := range []string{`"[REDACTED]"`, `"domain:unsaved.example"`, `"domainStrategy": "IPIfNonMatch"`, `"srv-1"`, `"blackhole"`} {
		if !strings.Contains(config, keep) {
			t.Fatalf("redacted preview lost %q: %s", keep, config)
		}
	}
}

func TestTask266ProfilePreviewFailuresAndAuthorization(t *testing.T) {
	ctx := context.Background()
	// No previewer registered: unsupported, not a panic.
	svc := New(nil)
	svc.SetProfiles(&fakeProfiles{})
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "preview", map[string]any{
		"profile": map[string]any{"name": "X", "mode": "global_proxy", "default_action": "proxy", "domain_strategy": "IPIsNonMatch"},
	}); !vmerrors.Is(err, vmerrors.CodeUnsupported) {
		t.Fatalf("missing previewer error = %v", err)
	}

	svc = New(nil)
	svc.SetProfiles(&fakeProfiles{})
	pv := &fakePreviewer{}
	svc.SetProfilePreviewer(pv)
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "preview", map[string]any{}); !vmerrors.Is(err, vmerrors.CodeInvalidArgument) {
		t.Fatalf("missing profile error = %v", err)
	}
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "preview", map[string]any{
		"profile": map[string]any{"name": "Bad", "mode": "global_proxy", "default_action": "proxy",
			"domain_strategy": "IPIfNonMatch", "unknown_field": true},
	}); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("unknown field error = %v", err)
	}
	if pv.calls != 0 {
		t.Fatal("invalid profile reached the previewer")
	}
	pv.err = vmerrors.New(vmerrors.CodeNotFound, "vpnmanager.profiles.preview",
		"geodata unavailable: dataset does not exist")
	if _, err := svc.Invoke(ctx, "vpnmanager.profiles", "preview", map[string]any{
		"profile": map[string]any{"name": "Ok", "mode": "global_proxy", "default_action": "proxy", "domain_strategy": "IPIfNonMatch"},
	}); !vmerrors.Is(err, vmerrors.CodeNotFound) || !strings.Contains(err.Error(), "geodata unavailable") {
		t.Fatalf("previewer error not preserved: %v", err)
	}
	if pv.calls != 1 {
		t.Fatal("previewer must be called once for valid profile")
	}
}
