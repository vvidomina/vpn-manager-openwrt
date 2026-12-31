# Task 256-R1 — GeoData native Xray resource directory and lifecycle correction

## 1. Summary and commits

Task 256-R1 corrects Task 256 so every VPN Manager-owned GeoIP/GeoSite `.dat` asset lives in the shared native Xray resource directory `/usr/share/xray`, while the registry remains `/etc/vpnmanager/geodata.json`. The separate GeoData asset directory, embedded `.dat` seed and automatic seed materialization are removed. No legacy on-device migration is invented.

- Workspace: WSL2 `/home/user/work/vpn-manager-openwrt`, branch `work`.
- Baseline `work`: `db3ab79`; `main` remains `4ce3471` (unchanged).
- Implementation commit: `266cda6` (`fix: store GeoData assets in /usr/share/xray`).
- Documentation commit: the commit that adds this report and the minimal `ROADMAP.md` / `analysis/14-stage2-decisions.md` notes.
- `AGENTS.md` SHA-256 `bb78d3fdc85571146a53a9b90ee8ecc60046c09b88a08bd88f5bbf56da811c36` and `tools/build-test.sh` SHA-256 `2006ff10ff0d6d7c88b81442c29a34f039754f9b1b82022834dff12aaba1a221` are unchanged.

No router operation of any kind was performed. No Task 257 or Task 258 work was started.

## 2. Runtime storage, registry and Xray paths

- `geodata.DefaultAssetsDir = "/usr/share/xray"`.
- `internal/geodata` `Library.AssetsDir()` and `cmd/vpnmand` use `/usr/share/xray`; `internal/engine` defaults its asset directory to the same value.
- The registry remains `/etc/vpnmanager/geodata.json` (`geodata.RegistryFile`); no second registry, inventory, daemon or updater was added.
- No separate GeoData asset directory is created or used. `/etc/vpnmanager/geodata` is no longer referenced by production code or lifecycle data directories.
- Owned names remain `ovpnmngr_<kind>_<stable-dataset-id>.dat`, including `ovpnmngr_geoip_roscomvpn.dat` and `ovpnmngr_geosite_roscomvpn.dat`. Import, upload and explicit Download publish these names directly in `/usr/share/xray`; Xray `ext:` references and `geodata.assets[].file` use the same names.
- `/usr/share/xray/geoip.dat` and `/usr/share/xray/geosite.dat` remain foreign/system files and are never adopted, renamed or deleted.
- Publication hardening: new dataset publication/registration refuses an existing unregistered file at the owned target path (no adoption or overwrite); replacement refuses an existing unowned `.previous` backup; registry-save rollback behavior is preserved.

## 3. Embedded seed and legacy migration removal

- Removed `internal/geodata/assets/geoip.dat.gz` and `geosite.dat.gz`, their `go:embed` payloads, `decodeEmbedded`, `SeedEmbedded`, the `seed` field and automatic materialization in `ensureSystemLocked`.
- Removed `writeAssetAtomic`; notices (`assets/notices/*`) remain embedded. System dataset metadata, pinned provenance and update URLs remain.
- Missing initial assets remain unavailable/not-ready until an explicit Import, Upload, Download or approved manual placement provides them. No generic XTLS asset is substituted for RoscomVPN datasets and no new bootstrap mechanism was added.
- Legacy migration code (`migrateLegacyLocked`, `legacyMove`, legacy filename acceptance, legacy built-ins in the GeoData directory) and lifecycle legacy-directory handling are removed. Repository evidence from the Task 256 report's strictly read-only router inspection records that `/etc/vpnmanager`, `/etc/vpnmanager/geodata.json`, `/etc/vpnmanager/geodata` and `/usr/share/xray` were absent and the Task 256 Test Build was never installed on the router. No supported on-device legacy state exists, so no migration scenario was invented.

## 4. Changed files

- Production: `internal/geodata/geodata.go`, `assets.go`, `library.go`, `upload.go`, `register.go`; `internal/engine/engine.go`; `cmd/vpnmand/main.go`; deleted `internal/geodata/assets/{geoip,geosite}.dat.gz`.
- Go tests: `internal/geodata/geodata_test.go`, `delete_ownership_test.go`, `download_security_test.go`, `intersections_download_test.go`; `internal/xray/geodata_runtime_test.go`; `internal/engine/engine_test.go`; `internal/api/profiles_strict_test.go`.
- Lifecycle: `tools/lib/common.sh`, `tools/test-install.sh`, `tools/test-lifecycle.sh` (`tools/test-remove.sh` needed no edit because its data-directory list is derived from `tools/lib/common.sh`).
- Documentation: this report, `ROADMAP.md`, `analysis/14-stage2-decisions.md`.

## 5. Lifecycle and ownership behavior

### Installer and ordinary removal

- `geodata_preflight` runs before the first mutation for install and removal. It validates the registry type, parents, uid 0, non-APK ownership and JSON structure via native `jsonfilter`, requiring every registered `file` to match the owned naming contract. It validates `/usr/share/xray` as a real non-symlink directory owned by uid 0 and checks matching prefixed direct children for regular non-symlink type, uid 0 and confirmed non-APK ownership. Matching prefixed symlinks/directories, non-root objects and APK-owned objects are refused before mutation. Unprefixed/unknown files are neither inspected nor claimed.
- Test Build payload remains the fixed 17-file allowlist with no `.dat` files and no GeoData directory. Installer preserves existing `/etc/vpnmanager/geodata.json` and all existing `/usr/share/xray` contents and does not create a separate GeoData directory. Dry-run reports `GeoData: existing /etc/vpnmanager/geodata.json and /usr/share/xray/ contents are preserved; GeoData assets are not part of the Test Build payload`.
- Ordinary removal preserves the registry, all GeoData assets, foreign/system files and `/usr/share/xray`, and does not modify Xray resources.
- Autostart-disabled and other existing lifecycle guarantees are unchanged.

### Full removal (`--all --confirm-delete-data`)

- Deletes the registry and only demonstrably owned files discovered as direct children of `/usr/share/xray`: approved `ovpnmngr_(geoip|geosite)_<id>.dat` name, regular non-symlink file, safe direct-child path, uid 0 and confirmed non-APK ownership, plus registry JSON validation. Native utilities (`jsonfilter`, path/ownership helpers) are used; there is no second inventory or custom JSON parser.
- Unprefixed `geoip.dat`/`geosite.dat`, unknown files, near-pattern names and other shared Xray files are preserved. Shared `/usr/share/xray` is never deleted and no recursive deletion is used on it. No separate `/etc/vpnmanager/geodata` directory is created or removed.
- Matching prefixed symlink/directory/APK/non-root objects, a symlink registry and a malformed registry refuse before destructive mutation. Missing/unusable-manifest cleanup still removes owned registry/assets while preserving foreign and unknown shared-directory files.

## 6. Verification results

Environment: WSL2 Ubuntu 24.04; host `jsonfilter` at `/home/user/bin/jsonfilter`; pinned host Xray v26.11.9 `/home/user/work/task253-work/bin/xray-host` SHA-256 `afd3964c6fa5088792444091ecf1cbc55b16bbde248027010ea51cff9f968763`; real pinned assets `/home/user/work/task253-work/assets/{geoip.dat,geosite.dat}`.

| Check | Result |
| --- | --- |
| `gofmt -w` on changed Go files / `gofmt -l cmd internal` | clean (no output) |
| `GEODATA_REAL_ASSETS_DIR=... XRAY_HOST_TEST_BIN=... go test -count=1 ./internal/geodata ./internal/xray ./internal/engine ./internal/api` | PASS (`geodata` 2.054s, `xray` 58.350s, `engine` 2.029s, `api` 0.294s) |
| `go vet ./...` | PASS |
| `go build ./...` | PASS |
| `sh -n` on modified shell scripts | PASS |
| `sh tools/test-lifecycle.sh` | PASS: `RESULT pass=479 fail=0 blocked=0` |

Focused Go coverage includes owned paths and registry validation, import/upload/explicit Download publication and conflicts, symlink/foreign preservation, Xray compilation of prefixed assets/`ext:`/native updater files, engine unavailable-asset behavior, and API profile handling. Pinned host Xray tests include prefixed GeoIP/GeoSite loading, `ext:` references and native updater replacement/reload from the mirrored `<temp>/usr/share/xray` layout. Lifecycle tests cover installer preservation, dry-run indication, no separate directory, ordinary removal, full removal, unknown/foreign/shared-directory preservation, registry/asset ownership checks and pre-mutation refusals.

Not run: full `go test ./...`, browser/UI tests (no UI changes), router tests (not authorized), independent audit.

## 7. ARM64 Test Build

Built with unchanged `tools/build-test.sh` (`2006ff10ff0d6d7c88b81442c29a34f039754f9b1b82022834dff12aaba1a221`) using wrapper `/home/user/work/task256-r1-work/build-arm64.sh` and pinned ARM64 Xray `/home/user/t220-sdk-backup/root/usr/bin/xray` (SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`).

- Output: `build/task256-r1-test` (ignored artifact; not installed)
- `BUILD_ID=20261231T115218Z-266cda6`
- `VERSION=0.2.0-lifecycle`
- `SOURCE_COMMIT=266cda65aa05df15801b44cadb38a3bb928eeed7`
- `GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`, `BUILT_AT=2026-12-31T11:52:22Z`
- 17 payload files in `install-manifest.txt`
- SHA-256: `BUILD` `30d8e40badf4a93debc681ecafdb6a24580455f32d3c975cacce58b08b787890`; `install-manifest.txt` `363fe76414c3a581c3d086227f2edf0854db777e094ab34e5c254468d6c072a8`; `usr/sbin/vpnmand` `fa5efd6fa108c9fc4559cfcec60849f46df35255ef1518438f2a7a0429b73f23`; `usr/bin/xray` `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`; `usr/libexec/vpnmanager/vpmtestctl` `29262abbc4aaa864b857bf9cbf180643b6311f6f770e4cb78e4ed2048b0162fd`.
- Build log: `/home/user/work/task256-r1-work/build-arm64.log` (outside repository). Exit code 0.

## 8. No router operations

No install, removal, update, activation, restart, reboot, configuration change, traffic test or other router operation was performed for this task. The only router-related facts used are from the prior Task 256 read-only inspection recorded in `analysis/256-geodata-filename-ownership-and-lifecycle-report.md`.

## 9. Statuses

- **Implemented:** yes, for the Task 256-R1 native `/usr/share/xray` runtime storage, seed removal, ownership hardening and lifecycle correction.
- **Host-tested:** yes — focused Go package tests with pinned host Xray runtime coverage, `go vet ./...`, `go build ./...`, `sh -n`, and `sh tools/test-lifecycle.sh` (`479 pass, 0 fail, 0 blocked`).
- **Built:** yes — unchanged ARM64 `tools/build-test.sh` build `20261231T115218Z-266cda6`, 17-file layout, hashes in §7. Not installed.
- **Independently audited:** **NOT PERFORMED**.
- **Hardware-tested:** **NOT PERFORMED**.
- **Owner-accepted:** **NOT ACCEPTED**.
- **Phase 6:** **NOT ACCEPTED**.

READY FOR INDEPENDENT REVIEW
