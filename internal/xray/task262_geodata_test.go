package xray

import (
	"context"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/geodata"
	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
)

// TestTask262PinnedXrayAcceptsLowercaseGeoCategories verifies with the pinned
// Xray v26.11.9 binary that a profile keeps its lowercase category spelling
// (for example geosite:riot) and that Xray accepts it against the uppercase
// dataset categories. It requires XRAY_HOST_TEST_BIN and
// GEODATA_REAL_ASSETS_DIR.
func TestTask262PinnedXrayAcceptsLowercaseGeoCategories(t *testing.T) {
	bin := xrayHostTestBinary(t)
	ctx := context.Background()
	lib, assetsDir := runtimeGeoDataLibrary(t)
	profile := profiles.Profile{
		ID: "prf_task262", Name: "Task 262 lowercase categories",
		Mode: profiles.ModeSelective, DefaultAction: profiles.ActionDirect,
		DomainStrategy: profiles.StrategyAsIs,
		Rules: []profiles.Rule{
			{ID: "r_riot", Action: profiles.ActionDirect, GeoSite: &profiles.GeoRef{DatasetID: profiles.DefaultGeoSiteDatasetID, Category: "riot"}},
			{ID: "r_private", Action: profiles.ActionDirect, GeoSite: &profiles.GeoRef{DatasetID: profiles.DefaultGeoSiteDatasetID, Category: "private"}},
			{ID: "r_ip", Action: profiles.ActionDirect, GeoIP: &profiles.GeoRef{DatasetID: profiles.DefaultGeoIPDatasetID, Category: "private"}},
		},
	}
	for _, rule := range profile.Rules {
		if rule.GeoSite != nil {
			if err := lib.ValidateReference(ctx, geodata.KindGeoSite, *rule.GeoSite); err != nil {
				t.Fatalf("ValidateReference geosite %q: %v", rule.GeoSite.Category, err)
			}
		}
		if rule.GeoIP != nil {
			if err := lib.ValidateReference(ctx, geodata.KindGeoIP, *rule.GeoIP); err != nil {
				t.Fatalf("ValidateReference geoip %q: %v", rule.GeoIP.Category, err)
			}
		}
	}
	set, err := profile.CompileWith(ctx, lib)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := NewCompiler().BuildConfig(runtimeBuildInput(t, set))
	if err != nil {
		t.Fatal(err)
	}
	body, err := cfg.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), ":riot\"") && !strings.Contains(string(body), ":riot]") {
		t.Fatalf("generated configuration did not preserve lowercase category riot: %s", body)
	}
	if strings.Contains(string(body), ":RIOT") {
		t.Fatal("generated configuration silently rewrote the category spelling")
	}
	out, err := runXrayTestConfig(t, bin, assetsDir, cfg)
	if err != nil || !strings.Contains(out, "Configuration OK.") {
		t.Fatalf("pinned Xray rejected lowercase categories: err=%v output=%s", err, out)
	}
}
