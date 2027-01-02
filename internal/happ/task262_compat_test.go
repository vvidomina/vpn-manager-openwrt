package happ

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func task262Payload() map[string]any {
	return map[string]any{
		"Name": "RoscomVPN", "GlobalProxy": "false", "RouteOrder": "block-proxy-direct",
		"DomainStrategy": "IPIfNonMatch",
		"DirectSites":    []string{"geosite:private", "geosite:riot", "geosite:steam"},
		"DirectIp":       []string{"geoip:private", "geoip:direct"},
		"ProxySites":     []string{"geosite:youtube", "geosite:telegram"},
		"ProxyIp":        []string{},
		"BlockSites":     []string{"geosite:win-spy", "geosite:torrent"},
		"BlockIp":        []string{},
		"Geoipurl":       "https://raw.githubusercontent.com/hydraponique/roscomvpn-geoip/main/geoip.dat",
		"Geositeurl":     "https://raw.githubusercontent.com/hydraponique/roscomvpn-geosite/main/geosite.dat",
		"LastUpdated":    "1798801082",
		"UseChunkFiles":  "true",
		"FakeDNS":        "false",
	}
}

func TestTask262HAPPImportPreservesRiotAndLowercaseCategories(t *testing.T) {
	link := makeLink(t, task262Payload())
	report, err := ParseLink(link, ParseOptions{})
	if err != nil {
		t.Fatalf("ParseLink: %v", err)
	}
	if report.NeedsRouteOrder || report.RouteOrderSource != "payload" {
		t.Fatalf("route order = %+v", report)
	}
	wantCats := []string{"win-spy", "torrent", "youtube", "telegram", "private", "riot", "steam"}
	// Block(group=2) -> Proxy(2) -> Direct sites(3) -> Direct IP(2).
	if len(report.Profile.Rules) != len(wantCats)+2 {
		t.Fatalf("rules = %d, want %d: %+v", len(report.Profile.Rules), len(wantCats)+2, report.Profile.Rules)
	}
	for i, want := range wantCats {
		r := report.Profile.Rules[i]
		if r.GeoSite == nil || r.GeoSite.Category != want {
			t.Fatalf("rule %d category = %+v, want %q", i, r.GeoSite, want)
		}
	}
	for i := len(wantCats); i < len(report.Profile.Rules); i++ {
		if report.Profile.Rules[i].GeoIP == nil {
			t.Fatalf("rule %d = %+v, want GeoIP rule", i, report.Profile.Rules[i])
		}
	}
	foundRiot := false
	for _, r := range report.Profile.Rules {
		if r.GeoSite != nil && r.GeoSite.Category == "riot" {
			foundRiot = true
		}
	}
	if !foundRiot {
		t.Fatal("geosite:riot was not preserved in the imported profile")
	}

	// Save and reopen through the real Profile Manager; the category and rule
	// order must not drift.
	root := t.TempDir()
	st, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureRoot(storage.DirMode); err != nil {
		t.Fatal(err)
	}
	mgr, err := profiles.New(profiles.Options{Store: st})
	if err != nil {
		t.Fatal(err)
	}
	if err := mgr.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	mgr.SetValidator(func(context.Context, profiles.Profile) error { return nil })
	saved, err := mgr.Save(context.Background(), report.Profile, 0)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	reopened, err := mgr.Get(context.Background(), saved.ID)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	if len(reopened.Rules) != len(wantCats)+2 {
		t.Fatalf("reopened rules = %d", len(reopened.Rules))
	}
	for i, want := range wantCats {
		if reopened.Rules[i].GeoSite == nil || reopened.Rules[i].GeoSite.Category != want {
			t.Fatalf("reopened rule %d = %+v, want %q", i, reopened.Rules[i], want)
		}
	}
	compiled, err := reopened.CompileWith(context.Background(), nil)
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	foundRiot = false
	for _, r := range compiled.Rules {
		if r.GeoSite != nil && r.GeoSite.Category == "riot" {
			foundRiot = true
		}
	}
	if !foundRiot {
		t.Fatal("geosite:riot was not preserved through compilation")
	}
}

func TestTask262HAPPWhitespaceIsTransportOnly(t *testing.T) {
	payload := task262Payload()
	payload["DirectSites"] = []string{"geosite:riot"}
	link := makeLink(t, payload)
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(string(body), "}") {
		t.Fatalf("unexpected payload encoding: %s", body)
	}
	b64 := strings.TrimPrefix(link, "happ://routing/onadd/")
	spaced := "happ://routing/onadd/" + b64[:12] + " " + b64[12:]
	if _, err := ParseLink(spaced, ParseOptions{}); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("raw Base64 with formatting space must be rejected: %v", err)
	}
	withoutSpace := "happ://routing/onadd/" + strings.ReplaceAll(b64[:12]+" "+b64[12:], " ", "")
	clean, err := ParseLink(withoutSpace, ParseOptions{})
	if err != nil {
		t.Fatalf("whitespace-normalized link: %v", err)
	}
	foundRiot := false
	for _, r := range clean.Profile.Rules {
		if r.GeoSite != nil && r.GeoSite.Category == "riot" {
			foundRiot = true
		}
	}
	if !foundRiot {
		t.Fatalf("decoded payload changed after transport whitespace normalization: %+v", clean.Profile.Rules)
	}
}
