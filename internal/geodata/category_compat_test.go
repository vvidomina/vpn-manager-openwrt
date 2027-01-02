package geodata

import (
	"context"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func TestTask262CaseInsensitiveCategoryCompatibility(t *testing.T) {
	ctx := context.Background()
	lib, _, _ := newTestLibrary(t)
	if err := lib.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.ImportLocal(ctx, KindGeoIP, "Case GeoIP", "case_geoip", OriginUser, "geoip.dat", protoDat("DIRECT", "PRIVATE", "WHITELIST")); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.ImportLocal(ctx, KindGeoSite, "Case GeoSite", "case_geosite", OriginUser, "geosite.dat", protoDat("WIN-SPY", "RIOT", "PRIVATE")); err != nil {
		t.Fatal(err)
	}
	// Pinned Xray uppercases ext: geosite/geoip codes before lookup; the
	// library must accept the same case-insensitive match without rewriting
	// the stored profile category.
	for _, ref := range []profiles.GeoRef{
		{DatasetID: "case_geosite", Category: "win-spy"},
		{DatasetID: "case_geosite", Category: "riot"},
		{DatasetID: "case_geosite", Category: "RIOT"},
		{DatasetID: "case_geoip", Category: "private"},
		{DatasetID: "case_geoip", Category: "direct"},
	} {
		kind := KindGeoSite
		if strings.HasPrefix(ref.DatasetID, "case_geoip") {
			kind = KindGeoIP
		}
		if err := lib.ValidateReference(ctx, kind, ref); err != nil {
			t.Fatalf("ValidateReference(%+v): %v", ref, err)
		}
	}
	// Missing category: no substitution and an explicit validation error.
	for _, ref := range []profiles.GeoRef{
		{DatasetID: "case_geosite", Category: "root"},
		{DatasetID: "case_geoip", Category: "missing"},
	} {
		kind := KindGeoSite
		if strings.HasPrefix(ref.DatasetID, "case_geoip") {
			kind = KindGeoIP
		}
		err := lib.ValidateReference(ctx, kind, ref)
		if !vmerrors.Is(err, vmerrors.CodeValidation) || !strings.Contains(err.Error(), "is not in dataset") {
			t.Fatalf("missing category %+v: err=%v", ref, err)
		}
	}
	if _, err := lib.GeoSiteEntries(ctx, profiles.GeoRef{DatasetID: "case_geosite", Category: "riot"}); err != nil {
		t.Fatalf("GeoSiteEntries lowercase riot: %v", err)
	}
	if _, err := lib.GeoIPPrefixes(ctx, profiles.GeoRef{DatasetID: "case_geoip", Category: "private"}); err != nil {
		t.Fatalf("GeoIPPrefixes lowercase private: %v", err)
	}
	if _, err := lib.GeoSiteEntries(ctx, profiles.GeoRef{DatasetID: "case_geosite", Category: "root"}); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("GeoSiteEntries missing category: %v", err)
	}

	profile := profiles.Profile{
		ID: "prf_case", Name: "Case", Mode: profiles.ModeSelective,
		DefaultAction: profiles.ActionDirect, DomainStrategy: profiles.StrategyAsIs,
		Rules: []profiles.Rule{
			{ID: "r1", Action: profiles.ActionBlock, GeoSite: &profiles.GeoRef{DatasetID: "case_geosite", Category: "win-spy"}},
			{ID: "r2", Action: profiles.ActionDirect, GeoIP: &profiles.GeoRef{DatasetID: "case_geoip", Category: "private"}},
		},
	}
	if err := lib.ValidateProfileReferencesForSave(ctx, profile); err != nil {
		t.Fatalf("ValidateProfileReferencesForSave case-insensitive: %v", err)
	}
	profile.Rules[0].GeoSite.Category = "root"
	if err := lib.ValidateProfileReferencesForSave(ctx, profile); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("ValidateProfileReferencesForSave missing category: %v", err)
	}
}

func TestTask262AmbiguousCaseOnlyCategoriesRejected(t *testing.T) {
	ctx := context.Background()
	lib, _, _ := newTestLibrary(t)
	if err := lib.Start(ctx); err != nil {
		t.Fatal(err)
	}
	// Ambiguity can only occur when a dataset contains codes that differ only
	// by case. Exact matches still win; another spelling must be refused
	// instead of choosing one of the two categories.
	if _, err := lib.ImportLocal(ctx, KindGeoSite, "Ambiguous", "amb_site", OriginUser, "geosite.dat", protoDat("FOO", "foo")); err != nil {
		t.Fatal(err)
	}
	if err := lib.ValidateReference(ctx, KindGeoSite, profiles.GeoRef{DatasetID: "amb_site", Category: "foo"}); err != nil {
		t.Fatalf("exact match must win: %v", err)
	}
	err := lib.ValidateReference(ctx, KindGeoSite, profiles.GeoRef{DatasetID: "amb_site", Category: "Foo"})
	if !vmerrors.Is(err, vmerrors.CodeValidation) || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("ambiguous category: err=%v", err)
	}
	if _, err := lib.GeoSiteEntries(ctx, profiles.GeoRef{DatasetID: "amb_site", Category: "Foo"}); !vmerrors.Is(err, vmerrors.CodeValidation) || !strings.Contains(err.Error(), "ambiguous") {
		t.Fatalf("ambiguous GeoSiteEntries: err=%v", err)
	}
}
