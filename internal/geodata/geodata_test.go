package geodata

import (
	"context"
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

func newTestLibrary(t *testing.T) (*Library, string, string) {
	t.Helper()
	root := t.TempDir()
	st, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureRoot(storage.DirMode); err != nil {
		t.Fatal(err)
	}
	assetsDir := filepath.Join(root, "usr", "share", "xray")
	lib, err := New(Options{Store: st, Root: root, AssetsDir: assetsDir})
	if err != nil {
		t.Fatal(err)
	}
	return lib, root, assetsDir
}

func copyRealPinnedAssets(t *testing.T, lib *Library) {
	t.Helper()
	dir := strings.TrimSpace(os.Getenv("GEODATA_REAL_ASSETS_DIR"))
	if dir == "" {
		t.Skip("GEODATA_REAL_ASSETS_DIR is not set; real pinned asset test skipped")
	}
	for _, item := range []struct {
		source string
		kind   Kind
		id     string
	}{
		{"geoip.dat", KindGeoIP, "system_geoip"},
		{"geosite.dat", KindGeoSite, "system_geosite"},
	} {
		data, err := os.ReadFile(filepath.Join(dir, item.source))
		if err != nil {
			t.Fatalf("read real %s: %v", item.source, err)
		}
		if err := os.MkdirAll(lib.AssetsDir(), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(lib.AssetsDir(), OwnedFileName(item.kind, item.id)), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPinnedAssetProvenanceAndNotices(t *testing.T) {
	if PinnedRelease != "20261230232635" || PinnedCommit != "0f8082e3b11bbe8ee65f26de86cbd2e0d510c983" {
		t.Fatalf("unexpected pinned revision: %s / %s", PinnedRelease, PinnedCommit)
	}
	if !strings.HasPrefix(UpstreamRepository, "https://github.com/XTLS/Xray-rules-dat") {
		t.Fatalf("unexpected upstream repository: %s", UpstreamRepository)
	}
	assets := builtinAssets()
	if len(assets) != 2 {
		t.Fatalf("expected two system dataset definitions, got %d", len(assets))
	}
	for _, b := range assets {
		if b.File != OwnedFileName(b.Kind, b.ID) || !fileRE.MatchString(b.File) {
			t.Fatalf("system dataset file does not use owned name: %+v", b)
		}
		if !strings.Contains(b.License, "GPL-3.0") {
			t.Fatalf("%s license metadata missing GPL-3.0: %q", b.ID, b.License)
		}
		if b.RawSHA256 == "" || b.Provenance == "" || b.UpdateURL == "" {
			t.Fatalf("%s provenance metadata incomplete: %+v", b.ID, b)
		}
	}
	if !strings.Contains(assets[0].License, "CC BY-SA 4.0") || !strings.Contains(assets[0].License, "IPinfo") {
		t.Fatalf("GeoIP attribution metadata missing IPinfo CC BY-SA 4.0: %q", assets[0].License)
	}
	notices := NoticeFiles()
	if len(notices) != 4 {
		t.Fatalf("expected 4 embedded notices, got %v", notices)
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

func TestDefaultAssetsDirNoSeedAndExistingFilePreserved(t *testing.T) {
	ctx := context.Background()
	if DefaultAssetsDir != "/usr/share/xray" {
		t.Fatalf("DefaultAssetsDir = %q, want /usr/share/xray", DefaultAssetsDir)
	}
	lib, root, assetsDir := newTestLibrary(t)
	if lib.AssetsDir() != assetsDir {
		t.Fatalf("custom AssetsDir = %q, want %q", lib.AssetsDir(), assetsDir)
	}
	if err := lib.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if OwnedFileName(KindGeoIP, "roscomvpn") != "ovpnmngr_geoip_roscomvpn.dat" ||
		OwnedFileName(KindGeoSite, "roscomvpn") != "ovpnmngr_geosite_roscomvpn.dat" {
		t.Fatalf("unexpected owned filename convention")
	}
	entries, err := os.ReadDir(assetsDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("Start must not materialize any asset, found %d entries", len(entries))
	}
	if _, err := os.Lstat(filepath.Join(root, "geodata")); !os.IsNotExist(err) {
		t.Fatalf("separate GeoData directory must not be created: %v", err)
	}
	views, err := lib.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 2 {
		t.Fatalf("system dataset count = %d", len(views))
	}
	for _, v := range views {
		if !v.System || v.Available || v.UpdateConfigured || v.DownloadState == "ready" {
			t.Fatalf("missing initial system asset must be unavailable/not-ready: %+v", v)
		}
	}
	assets, err := lib.UpdaterAssets(ctx)
	if err != nil || len(assets) != 0 {
		t.Fatalf("missing assets must not reach updater: %+v err=%v", assets, err)
	}

	// Simulate an approved manual placement or a native Xray updater result:
	// Start and List must never overwrite or delete the existing owned file.
	replacement := protoDat("native-updated")
	systemGeoIP := filepath.Join(assetsDir, OwnedFileName(KindGeoIP, "system_geoip"))
	if err := os.WriteFile(systemGeoIP, replacement, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := lib.Start(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(systemGeoIP)
	if err != nil || string(got) != string(replacement) {
		t.Fatalf("Start changed an existing asset: data=%q err=%v", got, err)
	}
	v, err := lib.Get(ctx, "system_geoip")
	if err != nil {
		t.Fatal(err)
	}
	if !v.Available || v.File != OwnedFileName(KindGeoIP, "system_geoip") ||
		len(v.Categories) != 1 || v.Categories[0] != "native-updated" {
		t.Fatalf("existing owned asset not observed correctly: %+v", v)
	}
	assets, err = lib.UpdaterAssets(ctx)
	if err != nil || len(assets) != 1 || assets[0].File != OwnedFileName(KindGeoIP, "system_geoip") {
		t.Fatalf("native updater assets = %+v err=%v", assets, err)
	}
}

func TestStartPreservesForeignFilesAndRefusesSymlinkDir(t *testing.T) {
	ctx := context.Background()
	lib, _, assetsDir := newTestLibrary(t)
	if err := lib.Start(ctx); err != nil {
		t.Fatal(err)
	}
	foreign := map[string]string{
		"geoip.dat":                       "system geoip",
		"geosite.dat":                     "system geosite",
		"ovpnmngr_geoip_unregistered.dat": "unknown prefixed file",
		"other.dat":                       "other file",
	}
	for name, body := range foreign {
		if err := os.WriteFile(filepath.Join(assetsDir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := lib.Start(ctx); err != nil {
		t.Fatal(err)
	}
	for name, body := range foreign {
		got, err := os.ReadFile(filepath.Join(assetsDir, name))
		if err != nil || string(got) != body {
			t.Fatalf("foreign file %s changed: data=%q err=%v", name, got, err)
		}
	}
	views, err := lib.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(views) != 2 {
		t.Fatalf("foreign files must not appear as datasets: %+v", views)
	}
	for _, v := range views {
		if v.Available {
			t.Fatalf("prefixed foreign name must not adopt system dataset: %+v", v)
		}
	}

	root := t.TempDir()
	st, err := storage.New(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.EnsureRoot(storage.DirMode); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	link := filepath.Join(root, "usr", "share", "xray")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	bad, err := New(Options{Store: st, Root: root, AssetsDir: link})
	if err != nil {
		t.Fatal(err)
	}
	if err := bad.Start(ctx); err == nil {
		t.Fatal("symlink asset directory must be refused")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("symlink target changed: %v", err)
	}
}

func TestOwnedNamingValidationRejectsLegacyAndOtherNames(t *testing.T) {
	base := Dataset{ID: "user_one", Kind: KindGeoIP, Name: "User One", Origin: OriginUser}
	ok := base
	ok.File = OwnedFileName(KindGeoIP, "user_one")
	if err := validateDataset(ok); err != nil {
		t.Fatalf("valid owned dataset rejected: %v", err)
	}
	for _, file := range []string{
		"user_one.dat",
		"geoip.dat",
		"geosite.dat",
		"ovpnmngr_geosite_user_one.dat",
		"ovpnmngr_geoip_other.dat",
		"ovpnmngr_geoip_user.one.dat",
		"../ovpnmngr_geoip_user_one.dat",
	} {
		bad := base
		bad.File = file
		if err := validateDataset(bad); err == nil {
			t.Fatalf("invalid file name %q accepted", file)
		}
	}
}

func TestPublishRefusesUnregisteredExistingFileAndExistingBackup(t *testing.T) {
	ctx := context.Background()
	lib, root, assetsDir := newTestLibrary(t)
	if err := lib.Start(ctx); err != nil {
		t.Fatal(err)
	}
	foreignPath := filepath.Join(assetsDir, OwnedFileName(KindGeoIP, "user_new"))
	if err := os.WriteFile(foreignPath, []byte("foreign"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.ImportLocal(ctx, KindGeoIP, "New", "user_new", OriginUser, "new.dat", protoDat("private")); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("import over unregistered file error = %v, want conflict", err)
	}
	assertFileBytes(t, foreignPath, []byte("foreign"))
	if _, err := lib.Get(ctx, "user_new"); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("failed publish left registry entry: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "geodata")); !os.IsNotExist(err) {
		t.Fatalf("separate GeoData directory created: %v", err)
	}

	previous := protoDat("first")
	if _, err := lib.ImportLocal(ctx, KindGeoIP, "Replace", "user_del", OriginUser, "first.dat", previous); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(assetsDir, OwnedFileName(KindGeoIP, "user_del"))
	backup := target + ".previous"
	if err := os.WriteFile(backup, []byte("foreign backup"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.ImportLocal(ctx, KindGeoIP, "Replace", "user_del", OriginUser, "second.dat", protoDat("second")); !vmerrors.Is(err, vmerrors.CodeConflict) {
		t.Fatalf("replacement with existing backup error = %v, want conflict", err)
	}
	assertFileBytes(t, target, previous)
	assertFileBytes(t, backup, []byte("foreign backup"))
	v, err := lib.Get(ctx, "user_del")
	if err != nil || !v.Available || len(v.Categories) != 1 || v.Categories[0] != "first" {
		t.Fatalf("dataset changed after refused replacement: %+v err=%v", v, err)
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
	lib, root, assetsDir := newTestLibrary(t)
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
	if err != nil || len(assets) != 0 {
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
	if up.File != OwnedFileName(KindGeoIP, "user_gd") {
		t.Fatalf("imported file = %q, want owned name", up.File)
	}
	if strings.Contains(up.ImportedFilename, "/") || strings.Contains(up.ImportedFilename, "..") {
		t.Fatalf("filename not sanitized: %q", up.ImportedFilename)
	}
	if len(up.Categories) != 2 || up.Categories[0] != "corp" || up.Categories[1] != "private" {
		t.Fatalf("imported categories = %+v", up.Categories)
	}
	assertFileBytes(t, filepath.Join(assetsDir, OwnedFileName(KindGeoIP, "user_gd")), protoDat("private", "corp"))
	if _, err := os.Stat(filepath.Join(root, RegistryFile)); err != nil {
		t.Fatalf("registry not kept at storage root: %v", err)
	}
	if err := lib.ValidateReference(ctx, KindGeoIP, profiles.GeoRef{DatasetID: "user_gd", Category: "private"}); err != nil {
		t.Fatalf("valid reference after import: %v", err)
	}
	if err := lib.ValidateReference(ctx, KindGeoIP, profiles.GeoRef{DatasetID: "user_gd", Category: "missing"}); !vmerrors.Is(err, vmerrors.CodeValidation) {
		t.Fatalf("missing category accepted: %v", err)
	}
	assets, err = lib.UpdaterAssets(ctx)
	if err != nil || len(assets) != 1 || assets[0].File != OwnedFileName(KindGeoIP, "user_gd") || assets[0].URL != "https://example.org/geoip.dat.gz" {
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
	if _, err := os.Stat(filepath.Join(assetsDir, OwnedFileName(KindGeoSite, "user_ref"))); !os.IsNotExist(err) {
		t.Fatalf("deleted dataset file remains: %v", err)
	}
	if _, err := lib.Get(ctx, "user_ref"); !vmerrors.Is(err, vmerrors.CodeNotFound) {
		t.Fatalf("deleted dataset remains in registry: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(root, RegistryFile)); err != nil || strings.Contains(string(data), "user_ref") {
		t.Fatalf("registry still contains deleted dataset: %s err=%v", string(data), err)
	}
}
