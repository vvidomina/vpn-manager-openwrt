package geodata

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vvidomina/vpn-manager-openwrt/internal/profiles"
	"github.com/vvidomina/vpn-manager-openwrt/internal/storage"
	"github.com/vvidomina/vpn-manager-openwrt/internal/vmerrors"
)

func protoDat(codes ...string) []byte {
	out := []byte{}
	for _, code := range codes {
		entry := append([]byte{0x0a, byte(len(code))}, []byte(code)...)
		out = append(out, 0x0a, byte(len(entry)))
		out = append(out, entry...)
	}
	return out
}

func newTestLibrary(t *testing.T, seed bool) (*Library, string) {
	t.Helper()
	root := t.TempDir()
	st, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureRoot(storage.DirMode); err != nil {
		t.Fatal(err)
	}
	lib, err := New(Options{Store: st, Root: root, SeedEmbedded: seed})
	if err != nil {
		t.Fatal(err)
	}
	return lib, root
}

func TestEmbeddedAssetProvenancePinsAndNotices(t *testing.T) {
	if PinnedRelease != "20261230232635" || PinnedCommit != "0f8082e3b11bbe8ee65f26de86cbd2e0d510c983" {
		t.Fatalf("unexpected pinned revision: %s / %s", PinnedRelease, PinnedCommit)
	}
	if !strings.HasPrefix(UpstreamRepository, "https://github.com/XTLS/Xray-rules-dat") {
		t.Fatalf("unexpected upstream repository: %s", UpstreamRepository)
	}
	assets := builtinAssets()
	if len(assets) != 2 {
		t.Fatalf("expected two packaged assets, got %d", len(assets))
	}
	wantSHA := map[string]string{
		"system_geoip":   "f8a878c3a74a6331f1887f4fa96cd0743ba1e94452453683a1cb1df9bd8545a3",
		"system_geosite": "e7008b1fbbda6005716429556c9331afa119d282af093b4bc906c8666ca6ae46",
	}
	for _, b := range assets {
		raw, err := decodeEmbedded(b)
		if err != nil {
			t.Fatalf("decode %s: %v", b.ID, err)
		}
		sum := sha256.Sum256(raw)
		if got := hex.EncodeToString(sum[:]); got != wantSHA[b.ID] || got != b.RawSHA256 {
			t.Fatalf("%s raw sha256 = %s, want %s", b.ID, got, wantSHA[b.ID])
		}
		cats, err := parseCategories(b.Kind, raw)
		if err != nil || len(cats) == 0 {
			t.Fatalf("%s categories: %v (count=%d)", b.ID, err, len(cats))
		}
		if !strings.Contains(b.License, "GPL-3.0") {
			t.Fatalf("%s license metadata missing GPL-3.0: %q", b.ID, b.License)
		}
	}
	if !strings.Contains(assets[0].License, "CC BY-SA 4.0") || !strings.Contains(assets[0].License, "IPinfo") {
		t.Fatalf("GeoIP attribution metadata missing IPinfo CC BY-SA 4.0: %q", assets[0].License)
	}
	notices := NoticeFiles()
	if len(notices) != 4 {
		t.Fatalf("expected 3 embedded notices, got %v", notices)
	}
	for _, name := range notices {
		body, err := NoticeText(name)
		if err != nil || len(strings.TrimSpace(body)) == 0 {
			t.Fatalf("notice %s missing: %v", name, err)
		}
	}
	if body, _ := NoticeText("GPL-3.0.txt"); !strings.Contains(body, "GNU GENERAL PUBLIC LICENSE") {
		t.Fatal("GPL notice is not the GPL text")
	}
	if body, _ := NoticeText("ATTRIBUTION.txt"); !strings.Contains(body, "IPinfo") || !strings.Contains(body, "Pinned commit: 0f8082e3b11bbe8ee65f26de86cbd2e0d510c983") {
		t.Fatal("attribution notice lacks upstream pin or IPinfo attribution")
	}
	if _, err := NoticeText("../README.md"); err == nil {
		t.Fatal("unknown notice must be rejected")
	}
}

func TestLibrarySeedsPinnedAssetsAndPreservesNativeUpdaterReplacement(t *testing.T) {
	ctx := context.Background()
	lib, root := newTestLibrary(t, true)
	if err := lib.Start(ctx); err != nil {
		t.Fatal(err)
	}
	rawGeoIP, err := os.ReadFile(filepath.Join(root, "geodata", "geoip.dat"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(rawGeoIP)
	if hex.EncodeToString(sum[:]) != "f8a878c3a74a6331f1887f4fa96cd0743ba1e94452453683a1cb1df9bd8545a3" {
		t.Fatal("materialized geoip.dat does not match pinned asset")
	}
	views, err := lib.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 2 {
		t.Fatalf("system dataset count = %d", len(views))
	}
	for _, v := range views {
		if !v.System || !v.Available || v.CategoryError != "" || len(v.Categories) == 0 {
			t.Fatalf("system view invalid: %+v", v)
		}
		if v.PinnedRevision != PinnedRelease || v.PinnedCommit != PinnedCommit ||
			v.ProvenanceURL != UpstreamRepository+"/releases/tag/"+PinnedRelease || !v.UpdateConfigured {
			t.Fatalf("provenance missing on system view: %+v", v)
		}
	}
	assets, err := lib.UpdaterAssets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(assets) != 2 || assets[0].File != "geoip.dat" || assets[1].File != "geosite.dat" {
		t.Fatalf("native updater assets = %+v", assets)
	}
	// Simulate the native Xray updater replacing an existing file: Start must
	// not overwrite it with the packaged copy.
	replacement := protoDat("native-updated")
	if err := os.WriteFile(filepath.Join(root, "geodata", "geoip.dat"), replacement, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := lib.Start(ctx); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(root, "geodata", "geoip.dat"))
	if string(got) != string(replacement) {
		t.Fatal("Start overwrote an existing asset")
	}
	v, err := lib.Get(ctx, "system_geoip")
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Categories) != 1 || v.Categories[0] != "native-updated" {
		t.Fatalf("category cache did not observe replacement: %+v", v.Categories)
	}
}

func TestSharedLibraryRegistrationUploadReferencesAndDeleteGuards(t *testing.T) {
	ctx := context.Background()
	lib, root := newTestLibrary(t, true)
	if err := lib.Start(ctx); err != nil {
		t.Fatal(err)
	}

	badURLs := []string{
		"http://example.org/geoip.dat", "https://user:pass@example.org/geoip.dat",
		"https://example.org/geoip.dat?x=1", "https://example.org/geoip.dat#frag",
		"https://localhost/geoip.dat", "https://127.0.0.1/geoip.dat",
		"https://router.local/geoip.dat", "ftp://example.org/geoip.dat", "",
	}
	for _, raw := range badURLs {
		if err := ValidateSourceURL(raw); !vmerrors.Is(err, vmerrors.CodeValidation) {
			t.Fatalf("bad URL accepted or wrong error %q: %v", raw, err)
		}
	}
	if err := ValidateSourceURL("https://example.org/geo/geoip.dat.gz"); err != nil {
		t.Fatalf("valid URL rejected: %v", err)
	}
	if _, err := lib.RegisterURL(ctx, "system_geoip", "X", KindGeoIP, "X", "https://example.org/x.dat", OriginUser); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("system source replacement: %v", err)
	}
	if _, err := lib.RegisterURL(ctx, "user_bad", "Bad", KindGeoIP, "X", "http://example.org/x.dat", OriginUser); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("invalid source URL: %v", err)
	}

	reg, err := lib.RegisterURL(ctx, "user_gd", "User GeoIP", KindGeoIP, "Example", "https://example.org/geoip.dat.gz", OriginUser)
	if err != nil {
		t.Fatal(err)
	}
	if reg.Available || reg.UpdateConfigured || !strings.Contains(reg.Limitation, "URL only") {
		t.Fatalf("URL-only dataset must not claim availability: %+v", reg)
	}
	if reg.Origin != OriginUser || reg.System || reg.SourceURL != "https://example.org/geoip.dat.gz" {
		t.Fatalf("registered view = %+v", reg)
	}
	assets, err := lib.UpdaterAssets(ctx)
	if err != nil || len(assets) != 2 {
		t.Fatalf("URL-only asset must not reach updater: %+v err=%v", assets, err)
	}
	info, err := lib.UpdaterInfo(ctx)
	if err != nil || info.Cron != DefaultCron || info.Outbound != DefaultOutbound || len(info.Limitations) != 4 {
		t.Fatalf("updater info = %+v err=%v", info, err)
	}
	if err := lib.ValidateReference(ctx, KindGeoIP, profiles.GeoRef{DatasetID: "user_gd", Category: "private"}); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("URL-only reference validation: %v", err)
	}
	if _, err := lib.ImportLocal(ctx, KindGeoIP, "Bad", "bad_gd", OriginUser, "bad.dat", []byte{1, 2, 3}); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("malformed .dat accepted: %v", err)
	}
	if _, err := lib.Get(ctx, "bad_gd"); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("failed import left registry entry: %v", err)
	}
	if _, err := lib.BeginUpload(ctx, KindGeoIP, "X", "system_geoip", OriginUser, "x.dat", 10); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("system upload replacement: %v", err)
	}

	up, err := lib.ImportLocal(ctx, KindGeoIP, "User GeoIP", "user_gd", OriginUser, "../../evil.dat", protoDat("private", "corp"))
	if err != nil {
		t.Fatal(err)
	}
	if !up.Available || !up.UpdateConfigured || up.Origin != OriginUser || up.SourceURL != "https://example.org/geoip.dat.gz" {
		t.Fatalf("imported user view = %+v", up)
	}
	if strings.Contains(up.ImportedFilename, "/") || strings.Contains(up.ImportedFilename, "..") {
		t.Fatalf("filename not sanitized: %q", up.ImportedFilename)
	}
	if len(up.Categories) != 2 || up.Categories[0] != "corp" || up.Categories[1] != "private" {
		t.Fatalf("imported categories = %+v", up.Categories)
	}
	if err := lib.ValidateReference(ctx, KindGeoIP, profiles.GeoRef{DatasetID: "user_gd", Category: "private"}); err != nil {
		t.Fatalf("valid reference after import: %v", err)
	}
	if err := lib.ValidateReference(ctx, KindGeoIP, profiles.GeoRef{DatasetID: "user_gd", Category: "missing"}); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("missing category accepted: %v", err)
	}
	assets, err = lib.UpdaterAssets(ctx)
	if err != nil || len(assets) != 3 || assets[2].File != "user_gd.dat" || assets[2].URL != "https://example.org/geoip.dat.gz" {
		t.Fatalf("native updater assets after import = %+v err=%v", assets, err)
	}

	if _, err := lib.RegisterURL(ctx, "user_ref", "User GeoSite", KindGeoSite, "", "https://example.org/geosite.dat", OriginHAPP); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.ImportLocal(ctx, KindGeoSite, "User GeoSite", "user_ref", OriginHAPP, "site.dat", protoDat("youtube", "custom")); err != nil {
		t.Fatal(err)
	}
	refProfile := profiles.Profile{
		ID: "p1", Name: "P1", Mode: profiles.ModeSelective,
		DefaultAction: profiles.ActionDirect, DomainStrategy: profiles.StrategyAsIs,
		Rules: []profiles.Rule{{ID: "r1", Action: profiles.ActionProxy,
			GeoSite: &profiles.GeoRef{DatasetID: "user_ref", Category: "custom"}}},
	}
	if err := lib.ValidateProfileReferencesForSave(ctx, refProfile); err != nil {
		t.Fatalf("valid profile references: %v", err)
	}
	refs := lib.ReferenceMap([]profiles.Profile{refProfile})
	if len(refs) != 1 || len(refs["user_ref"]) != 1 || refs["user_ref"][0].ProfileID != "p1" {
		t.Fatalf("reference map = %+v", refs)
	}
	if err := lib.Delete(ctx, "system_geoip", nil); !vmerrors.Is(err, vmerrors.CodeForbidden) {
		t.Fatalf("system delete: %v", err)
	}
	if err := lib.Delete(ctx, "user_ref", []profiles.Profile{refProfile}); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("referenced delete: %v", err)
	}
	if err := lib.Delete(ctx, "user_missing", nil); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("missing delete: %v", err)
	}
	if err := lib.Delete(ctx, "user_ref", nil); err != nil {
		t.Fatalf("unreferenced delete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "geodata", "user_ref.dat")); !os.IsNotExist(err) {
		t.Fatalf("deleted dataset file remains: %v", err)
	}
	if _, err := lib.Get(ctx, "user_ref"); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("deleted dataset remains in registry: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(root, RegistryFile)); err != nil || strings.Contains(string(data), "user_ref") {
		t.Fatalf("registry still contains deleted dataset: %s err=%v", string(data), err)
	}
}
