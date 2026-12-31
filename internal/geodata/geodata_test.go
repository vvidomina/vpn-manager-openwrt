package geodata

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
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
	if OwnedFileName(KindGeoIP, "roscomvpn") != "ovpnmngr_geoip_roscomvpn.dat" ||
		OwnedFileName(KindGeoSite, "roscomvpn") != "ovpnmngr_geosite_roscomvpn.dat" {
		t.Fatalf("unexpected owned filename convention")
	}
	rawGeoIP, err := os.ReadFile(filepath.Join(root, "geodata", OwnedFileName(KindGeoIP, "system_geoip")))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(rawGeoIP)
	if hex.EncodeToString(sum[:]) != "f8a878c3a74a6331f1887f4fa96cd0743ba1e94452453683a1cb1df9bd8545a3" {
		t.Fatal("materialized owned geoip asset does not match pinned asset")
	}
	if _, err := os.Lstat(filepath.Join(root, "geodata", "geoip.dat")); !os.IsNotExist(err) {
		t.Fatalf("unprefixed geoip.dat must not be created: %v", err)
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
	if len(assets) != 2 || assets[0].File != OwnedFileName(KindGeoIP, "system_geoip") || assets[1].File != OwnedFileName(KindGeoSite, "system_geosite") {
		t.Fatalf("native updater assets = %+v", assets)
	}
	// Simulate the native Xray updater replacing an existing file: Start must
	// not overwrite it with the packaged copy.
	replacement := protoDat("native-updated")
	if err := os.WriteFile(filepath.Join(root, "geodata", OwnedFileName(KindGeoIP, "system_geoip")), replacement, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := lib.Start(ctx); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(filepath.Join(root, "geodata", OwnedFileName(KindGeoIP, "system_geoip")))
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

func writeLegacyRegistry(t *testing.T, root string, items []Dataset) []byte {
	t.Helper()
	data, err := json.MarshalIndent(registry{SchemaVersion: RegistrySchema, Datasets: items}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(filepath.Join(root, RegistryFile), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return data
}

func TestLegacyGeoDataMigrationPreservesOwnershipAndData(t *testing.T) {
	ctx := context.Background()
	lib, root := newTestLibrary(t, true)
	assets := filepath.Join(root, "geodata")
	if err := os.MkdirAll(assets, 0o755); err != nil {
		t.Fatal(err)
	}
	legacyGeoIP := protoDat("legacyip")
	legacyGeoSite := protoDat("legacysite")
	if err := os.WriteFile(filepath.Join(assets, "geoip.dat"), legacyGeoIP, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(assets, "geosite.dat"), legacyGeoSite, 0o644); err != nil {
		t.Fatal(err)
	}
	legacyUserData := protoDat("private", "legacycorp")
	if err := os.WriteFile(filepath.Join(assets, "user_legacy.dat"), legacyUserData, 0o644); err != nil {
		t.Fatal(err)
	}
	legacy := Dataset{
		ID: "user_legacy", Kind: KindGeoIP, Name: "Legacy User", File: "user_legacy.dat",
		Origin: OriginUser, SourceName: "Legacy", SourceURL: "https://example.org/user-legacy.dat",
		ProvenanceURL: "https://example.org/provenance", PinnedRevision: "rev-1", PinnedCommit: "commit-1",
		License: "MIT", InitialSHA256: "abc123", ImportedFilename: "original.dat",
	}
	registryBefore := writeLegacyRegistry(t, root, []Dataset{legacy})
	foreignDir := filepath.Join(root, "foreign-xray")
	if err := os.MkdirAll(foreignDir, 0o755); err != nil {
		t.Fatal(err)
	}
	foreignFile := filepath.Join(foreignDir, "geoip.dat")
	if err := os.WriteFile(foreignFile, []byte("foreign"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := lib.Start(ctx); err != nil {
		t.Fatalf("Start migration: %v", err)
	}
	for _, legacyName := range []string{"geoip.dat", "geosite.dat", "user_legacy.dat"} {
		if _, err := os.Lstat(filepath.Join(assets, legacyName)); !os.IsNotExist(err) {
			t.Fatalf("legacy file remains after migration: %s (%v)", legacyName, err)
		}
	}
	assertFileBytes(t, filepath.Join(assets, OwnedFileName(KindGeoIP, "system_geoip")), legacyGeoIP)
	assertFileBytes(t, filepath.Join(assets, OwnedFileName(KindGeoSite, "system_geosite")), legacyGeoSite)
	assertFileBytes(t, filepath.Join(assets, OwnedFileName(KindGeoIP, "user_legacy")), legacyUserData)
	assertFileBytes(t, foreignFile, []byte("foreign"))
	v, err := lib.Get(ctx, "user_legacy")
	if err != nil {
		t.Fatalf("Get migrated dataset: %v", err)
	}
	if !v.Available || v.File != OwnedFileName(KindGeoIP, "user_legacy") || v.Kind != legacy.Kind ||
		v.Name != legacy.Name || v.Origin != legacy.Origin || v.SourceName != legacy.SourceName ||
		v.SourceURL != legacy.SourceURL || v.ProvenanceURL != legacy.ProvenanceURL ||
		v.PinnedRevision != legacy.PinnedRevision || v.PinnedCommit != legacy.PinnedCommit ||
		v.License != legacy.License || v.InitialSHA256 != legacy.InitialSHA256 || v.ImportedFilename != legacy.ImportedFilename {
		t.Fatalf("migrated view metadata changed: %+v", v)
	}
	if len(v.Categories) != 2 || v.Categories[0] != "legacycorp" || v.Categories[1] != "private" {
		t.Fatalf("migrated categories changed: %+v", v.Categories)
	}
	regData, err := os.ReadFile(filepath.Join(root, RegistryFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(regData) == string(registryBefore) {
		t.Fatal("registry filename was not updated")
	}
	var reg registry
	if err := json.Unmarshal(regData, &reg); err != nil {
		t.Fatal(err)
	}
	want := legacy
	want.File = OwnedFileName(KindGeoIP, "user_legacy")
	if len(reg.Datasets) != 1 || !reflect.DeepEqual(reg.Datasets[0], want) {
		t.Fatalf("migrated registry entry = %+v, want %+v", reg.Datasets, want)
	}
	profile := profiles.Profile{ID: "prf_legacy", Name: "Legacy refs", Mode: profiles.ModeSelective,
		DefaultAction: profiles.ActionDirect, DomainStrategy: profiles.StrategyAsIs,
		Rules: []profiles.Rule{{ID: "r1", Action: profiles.ActionProxy,
			GeoIP: &profiles.GeoRef{DatasetID: "user_legacy", Category: "private"}}}}
	if err := lib.ValidateProfileReferences(ctx, profile); err != nil {
		t.Fatalf("profile reference broken by migration: %v", err)
	}
	if err := lib.Start(ctx); err != nil {
		t.Fatalf("idempotent second Start: %v", err)
	}
	assertFileBytes(t, filepath.Join(assets, OwnedFileName(KindGeoIP, "user_legacy")), legacyUserData)
	if _, err := os.Lstat(filepath.Join(assets, "user_legacy.dat")); !os.IsNotExist(err) {
		t.Fatalf("legacy file reappeared after idempotent Start: %v", err)
	}
	regAgain, err := os.ReadFile(filepath.Join(root, RegistryFile))
	if err != nil || string(regAgain) != string(regData) {
		t.Fatalf("idempotent Start changed registry: err=%v", err)
	}
}

func TestLegacyGeoDataMigrationRefusesCollisionAndSymlink(t *testing.T) {
	ctx := context.Background()
	t.Run("builtin destination collision preserves both", func(t *testing.T) {
		lib, root := newTestLibrary(t, true)
		assets := filepath.Join(root, "geodata")
		if err := os.MkdirAll(assets, 0o755); err != nil {
			t.Fatal(err)
		}
		legacyPath := filepath.Join(assets, "geoip.dat")
		ownedPath := filepath.Join(assets, OwnedFileName(KindGeoIP, "system_geoip"))
		if err := os.WriteFile(legacyPath, []byte("legacy"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(ownedPath, []byte("existing"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := lib.Start(ctx); err == nil || !strings.Contains(err.Error(), "destination already exists") {
			t.Fatalf("collision error = %v", err)
		}
		assertFileBytes(t, legacyPath, []byte("legacy"))
		assertFileBytes(t, ownedPath, []byte("existing"))
	})
	t.Run("registered destination collision preserves registry and both files", func(t *testing.T) {
		lib, root := newTestLibrary(t, true)
		assets := filepath.Join(root, "geodata")
		if err := os.MkdirAll(assets, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(assets, "user_legacy.dat"), []byte("legacy"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(assets, OwnedFileName(KindGeoIP, "user_legacy")), []byte("existing"), 0o644); err != nil {
			t.Fatal(err)
		}
		before := writeLegacyRegistry(t, root, []Dataset{{ID: "user_legacy", Kind: KindGeoIP, Name: "Legacy", File: "user_legacy.dat", Origin: OriginUser}})
		if err := lib.Start(ctx); err == nil || !strings.Contains(err.Error(), "destination already exists") {
			t.Fatalf("collision error = %v", err)
		}
		assertFileBytes(t, filepath.Join(assets, "user_legacy.dat"), []byte("legacy"))
		assertFileBytes(t, filepath.Join(assets, OwnedFileName(KindGeoIP, "user_legacy")), []byte("existing"))
		assertFileBytes(t, filepath.Join(root, RegistryFile), before)
	})
	t.Run("legacy symlink refused and target preserved", func(t *testing.T) {
		lib, root := newTestLibrary(t, true)
		assets := filepath.Join(root, "geodata")
		if err := os.MkdirAll(assets, 0o755); err != nil {
			t.Fatal(err)
		}
		outside := filepath.Join(t.TempDir(), "outside.dat")
		if err := os.WriteFile(outside, []byte("outside"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(assets, "user_legacy.dat")); err != nil {
			t.Fatal(err)
		}
		before := writeLegacyRegistry(t, root, []Dataset{{ID: "user_legacy", Kind: KindGeoIP, Name: "Legacy", File: "user_legacy.dat", Origin: OriginUser}})
		if err := lib.Start(ctx); err == nil || !strings.Contains(err.Error(), "not a regular file") {
			t.Fatalf("symlink error = %v", err)
		}
		st, err := os.Lstat(filepath.Join(assets, "user_legacy.dat"))
		if err != nil || st.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("legacy symlink changed: st=%v err=%v", st, err)
		}
		assertFileBytes(t, outside, []byte("outside"))
		if _, err := os.Lstat(filepath.Join(assets, OwnedFileName(KindGeoIP, "user_legacy"))); !os.IsNotExist(err) {
			t.Fatalf("prefixed destination created for symlink: %v", err)
		}
		assertFileBytes(t, filepath.Join(root, RegistryFile), before)
	})
}

func TestLegacyGeoDataMigrationRollsBackOnRegistryFailure(t *testing.T) {
	ctx := context.Background()
	lib, root := newTestLibrary(t, true)
	assets := filepath.Join(root, "geodata")
	if err := os.MkdirAll(assets, 0o755); err != nil {
		t.Fatal(err)
	}
	legacyGeoIP := protoDat("legacyip")
	legacyUser := protoDat("private")
	if err := os.WriteFile(filepath.Join(assets, "geoip.dat"), legacyGeoIP, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(assets, "user_legacy.dat"), legacyUser, 0o644); err != nil {
		t.Fatal(err)
	}
	before := writeLegacyRegistry(t, root, []Dataset{{ID: "user_legacy", Kind: KindGeoIP, Name: "Legacy", File: "user_legacy.dat", Origin: OriginUser}})
	lib.saveRegistryHook = func([]Dataset) error { return errors.New("registry save failed") }
	if err := lib.Start(ctx); err == nil || !strings.Contains(err.Error(), "registry save failed") {
		t.Fatalf("migration save failure error = %v", err)
	}
	assertFileBytes(t, filepath.Join(assets, "geoip.dat"), legacyGeoIP)
	assertFileBytes(t, filepath.Join(assets, "user_legacy.dat"), legacyUser)
	assertFileBytes(t, filepath.Join(root, RegistryFile), before)
	for _, owned := range []string{OwnedFileName(KindGeoIP, "system_geoip"), OwnedFileName(KindGeoIP, "user_legacy")} {
		if _, err := os.Lstat(filepath.Join(assets, owned)); !os.IsNotExist(err) {
			t.Fatalf("prefixed file left after rollback: %s (%v)", owned, err)
		}
	}
}

func assertFileBytes(t *testing.T, path string, want []byte) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(want) {
		t.Fatalf("file %s content mismatch: got=%q want=%q err=%v", path, got, want, err)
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
	if err != nil || len(assets) != 3 || assets[2].File != OwnedFileName(KindGeoIP, "user_gd") || assets[2].URL != "https://example.org/geoip.dat.gz" {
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
	if _, err := os.Stat(filepath.Join(root, "geodata", OwnedFileName(KindGeoSite, "user_ref"))); !os.IsNotExist(err) {
		t.Fatalf("deleted dataset file remains: %v", err)
	}
	if _, err := lib.Get(ctx, "user_ref"); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("deleted dataset remains in registry: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(root, RegistryFile)); err != nil || strings.Contains(string(data), "user_ref") {
		t.Fatalf("registry still contains deleted dataset: %s err=%v", string(data), err)
	}
}
