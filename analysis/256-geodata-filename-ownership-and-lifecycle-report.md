# Task 256 — GeoData filename ownership and Test Build lifecycle integration

## 1. Summary

Task 256 gives every VPN Manager-owned GeoIP/GeoSite `.dat` asset a deterministic `ovpnmngr_` filename prefix, migrates existing VPN Manager data without changing dataset identity or content, preserves pinned Xray v26.11.9 semantics and native geodata updater ownership, updates Test Build install/removal scripts for GeoData ownership, and records a strictly read-only AX3000T inspection.

Implementation commit: `61a63b9` on `work`. Baseline `work`: `5bb706d`; `main` remains `4ce3471`. `AGENTS.md` and `tools/build-test.sh` SHA-256 values are unchanged. No router installation, removal, activation, restart, configuration change, traffic test, independent audit or hardware test was performed.

## 2. Filename convention and ownership rules

- Exact prefix: `ovpnmngr_` (underscore included).
- New and migrated owned files use:
  `ovpnmngr_<kind>_<stable-dataset-id>.dat`
  where `<kind>` is `geoip` or `geosite`.
- RoscomVPN with dataset identity `roscomvpn` produces:
  `ovpnmngr_geoip_roscomvpn.dat` and `ovpnmngr_geosite_roscomvpn.dat`.
- Embedded XTLS/Xray-rules-dat assets use stable prefixed names:
  `ovpnmngr_geoip_system_geoip.dat` and `ovpnmngr_geosite_system_geosite.dat`.
- Local imports, upload completion and explicit downloads publish under the owned name. Dataset IDs, kinds, origins/source metadata, categories, profile references and import metadata are preserved.
- Ordinary files in `/usr/share/xray` (for example `geoip.dat` and `geosite.dat`) are foreign/system files and are never renamed, adopted or deleted.
- The prefix is a namespace aid, not proof of ownership by itself. Lifecycle cleanup also requires the predefined `/etc/vpnmanager/geodata` directory, safe path components, a regular non-symlink file, uid 0 and confirmed non-APK ownership.
- No second JSON GeoData inventory was added.

## 3. Migration and recovery semantics

- `internal/geodata` adds `OwnedFilePrefix` and `OwnedFileName`, uses owned publication names in register/upload paths, and validates an existing dataset file name only as either the exact owned name or the legacy `<id>.dat` form so an existing registry remains loadable for migration.
- `ensureSystemLocked()` runs migration before system asset seeding.
- Registered legacy user datasets are migrated only when the existing registry proves ownership of the source path. The two exact legacy built-ins under `/etc/vpnmanager/geodata` (`geoip.dat`, `geosite.dat`) are handled separately from foreign Xray resource directories.
- Migration uses no-overwrite link/publication moves and an atomic registry save; if registry persistence or a move fails, moved files are rolled back to their legacy paths and the previous registry content remains recoverable. The test seam `saveRegistryHook` covers registry-save failure rollback.
- Conflicts, symlinks/unsafe objects, source-absent/destination-present ambiguity and other unprovable ownership cases preserve all involved files and fail with an explicit diagnostic. There is no silent fallback to an unprefixed path.
- Migration is idempotent; unchanged owned files and foreign files are left untouched.

## 4. Components changed

- `internal/geodata/geodata.go`: owned prefix/naming helper and migration hook.
- `internal/geodata/assets.go`: prefixed built-in asset filenames and legacy-name metadata.
- `internal/geodata/library.go`: naming validation, reserved legacy names, `migrateLegacyLocked` with conflict checks, no-overwrite moves and rollback.
- `internal/geodata/upload.go`, `internal/geodata/register.go`: owned publication filenames.
- `internal/xray/compiler.go`: generated `ext:<file>:<category>` GeoIP/GeoSite imports and prefixed default updater asset filenames; routing matching semantics are unchanged.
- Go tests: `internal/geodata/geodata_test.go`, `internal/geodata/delete_ownership_test.go`, `internal/xray/compiler_test.go`, `internal/xray/geodata_runtime_test.go`, `internal/engine/engine_test.go`, `internal/api/profiles_strict_test.go`.
- Lifecycle scripts: `tools/lib/common.sh`, `tools/test-install.sh`, `tools/test-remove.sh`, `tools/test-lifecycle.sh`.

## 5. Xray v26.11.9 compatibility and native updater evidence

Pinned host Xray v26.11.9 binary: `/home/user/work/task253-work/bin/xray-host`, SHA-256 `afd3964c6fa5088792444091ecf1cbc55b16bbde248027010ea51cff9f968763`. Real pinned assets: `/home/user/work/task253-work/assets/{geoip.dat,geosite.dat}`. No fork, patch, replacement engine, custom downloader, scheduler or updater was introduced.

Passing host runtime tests (`internal/xray`, `XRAY_HOST_TEST_BIN` set):

- `TestTask214RoutingConditionMatrixOrderAndDefaults`
- `TestGeoDataNativeBlockAndExternalDatasetPrefix`
- `TestRealPinnedAssetsAcceptedByHostXray`
- `TestHostXrayExactIntersectionsRuntimeBehavior`
- `TestHostXrayNativeUpdaterReplacesPrefixedAssets`

These verify prefixed GeoIP and GeoSite loading, `ext:file:tag` references containing the underscore prefix, generated `geodata.assets[].file` prefixed entries and native Xray updater replacement/reload. In the native updater test, a local HTTPS server serves replacement bytes for both prefixed assets; pinned Xray reloads both files, and the test observes that Xray prepends its 3-byte internal header `12 01 00` to downloaded bytes. The test therefore asserts the downloaded bytes are the suffix of the replaced file and checks reload logs, rather than claiming byte-for-byte equality with the HTTP body. Native updater ownership remains with Xray.

## 6. Test Build installer and remover behavior

### Installer

- `tools/test-install.sh` calls `geodata_preflight` before mutation. It validates the existing `/etc/vpnmanager/geodata.json` and `/etc/vpnmanager/geodata` types, parents, uid 0 and non-APK ownership; matching prefixed symlinks/directories, non-root objects and unsafe legacy objects are refused before installation changes.
- Existing GeoData registry, directory and files are preserved unchanged. Existing assets are not copied, replaced, deleted or claimed by the payload.
- Dry-run output includes: `GeoData: existing /etc/vpnmanager/geodata.json and /etc/vpnmanager/geodata/ data are preserved; GeoData assets are not part of the Test Build payload`.
- The payload manifest remains the fixed 17-file allowlist; GeoData runtime data is not added to it.

### Remover

- Ordinary removal preserves `/etc/vpnmanager/geodata.json`, `/etc/vpnmanager/geodata/` and all GeoData files, including legacy and prefixed files, while preserving unrelated/foreign resources.
- `--all --confirm-delete-data` includes `/etc/vpnmanager/geodata.json` in the fixed persistent data inventory and `/etc/vpnmanager/geodata` in managed directories.
- Dynamically named owned files are discovered only as direct children of the predefined GeoData directory and must match the approved pattern `^ovpnmngr_(geoip|geosite)_[A-Za-z0-9_-]{1,64}\.dat$`. Exact legacy built-in names `geoip.dat` and `geosite.dat` are handled inside that directory.
- Registered legacy dataset filenames are read from the existing registry with the native OpenWrt `jsonfilter` utility; no custom JSON parser or second inventory was added. Malformed/unreadable registry JSON or missing `jsonfilter` causes refusal before mutation.
- Matching prefixed symlinks, directories, APK-owned/non-root objects, legacy symlinks and other unsafe objects cause exit 4 before destructive cleanup. Unknown and near-pattern files are not claimed; they are preserved and make full cleanup incomplete (exit 8), with a later retry completing after unknown content is removed.
- Full removal with an unusable/missing manifest also runs GeoData preflight and cleans demonstrably owned GeoData using the explicit inventory and registry.
- Foreign `/usr/share/xray` fixtures remain untouched by ordinary and full removal. Existing Test Build guarantees (no autostart, no service start, no package operation, no firewall reload during ordinary removal, tri-state inspection, partial-failure recovery) are preserved.

## 7. Verification results

Environment: WSL2 Ubuntu 24.04, `go1.27.5 linux/amd64`; host `jsonfilter` at `/home/user/bin/jsonfilter`; pinned host Xray as above.

| Check | Result |
| --- | --- |
| `gofmt -l internal/geodata internal/xray internal/engine internal/api` | no output (clean) |
| `go test -count=1 ./internal/geodata ./internal/profiles ./internal/engine ./internal/api` | PASS (`geodata` 4.337s, `profiles` 0.013s, `engine` 11.854s, `api` 2.813s) |
| Pinned host Xray tests listed in §5 | PASS (`internal/xray` 18.865s total; native updater test 17.74s) |
| `go vet ./...` | PASS |
| `go build ./...` | PASS |
| `sh -n` on modified shell scripts | PASS |
| `sh tools/test-lifecycle.sh` | PASS: `RESULT pass=469 fail=0 blocked=0` |

GeoData-focused Go coverage includes owned filename generation/validation, embedded seeding under prefixed names, upload/download publication, legacy migration preserving content/identity/profile references, collision and symlink refusal, registry-save/move rollback, built-in/legacy handling, deletion ownership and updater asset generation.

Skipped checks: LuCI/Node/browser checks were not run because no LuCI/UI production file changed. Full `go test ./...` was not run; only affected Go packages and pinned Xray tests were run. Router installation, activation, hardware execution and traffic tests were not performed. Independent audit was not performed.

## 8. ARM64 Test Build

Built with unchanged `tools/build-test.sh` (`2006ff10ff0d6d7c88b81442c29a34f039754f9b1b82022834dff12aaba1a221`) using wrapper `/home/user/work/task256-work/build-arm64.sh` and pinned ARM64 Xray `/home/user/t220-sdk-backup/root/usr/bin/xray` (SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`).

- Output: `build/task256-test` (ignored build artifact; not installed)
- `BUILD_ID=20261231T110141Z-61a63b9`
- `VERSION=0.2.0-lifecycle`
- `SOURCE_COMMIT=61a63b95ee90c686ac08a0597bd998c4e4ae1ac1`
- `GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`, `BUILT_AT=2026-12-31T11:01:46Z`
- 17 payload files in `install-manifest.txt`
- Hashes: `BUILD` `7810776ccd217508f05462401abc2888d476382b5712fa30e647b7ead98a2dd6`; `install-manifest.txt` `00584adb5d6bbbc64833a13eb4affa7dcc1f551b6e89469008c0713d60f47591`; `usr/sbin/vpnmand` `8fbe93f58ad66f6f8c61fc788a390faef2a8f6e36ae79589a73f6e27c37acfbf`; `usr/bin/xray` `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`; `usr/libexec/vpnmanager/vpmtestctl` `ac89e1b3e1e471df3f2b49641b5fc4c46d4725531b66f34f1b96ad297e30ae8f`.
- Build log: `/home/user/work/task256-work/build-arm64.log` (outside repository). Build exit code 0.

The build was made from implementation commit `61a63b9` before the documentation commit, so its recorded `SOURCE_COMMIT` identifies the implementation content.

## 9. Read-only AX3000T inspection

Access method: existing authorized `ssh ax3000t` with `BatchMode=yes`; strictly read-only commands only. Output below contains no subscription/credential/server/device identifiers, MAC addresses or public IP addresses.

Observed on 2026-12-31:

- Firmware: OpenWrt `25.12.6 r33311-981c978eff`, `mediatek/filogic`, `aarch64_cortex-a53`; kernel `Linux 6.12.112 #0 SMP Sat Oct 17 21:45:38 2026 aarch64`.
- `/usr/sbin/vpnmand`, `/usr/bin/xray`, `/usr/libexec/vpnmanager/vpmtestctl`, `/etc/init.d/vpnmanager`: all absent.
- Packages: `apk info -e vpnmanager` rc 1; `apk info -e xray-core` rc 1.
- Processes: `pidof vpnmand` rc 1; `pidof xray` rc 1 (neither running).
- `/etc/rc.d`: no VPN Manager entries.
- procd/ubus: no `vpnmanager` ubus objects; `ubus call service list '{"name":"vpnmanager"}'` returned an empty object with rc 0 (no service instances).
- `/etc/vpnmanager-test` and `/etc/vpnmanager-test/manifest.json`: absent; no Test Build manifest or status present.
- `/etc/vpnmanager`: absent. `/etc/vpnmanager/geodata.json` absent; `/etc/vpnmanager/geodata` absent; legacy `/etc/vpnmanager/geodata/geoip.dat` and `/etc/vpnmanager/geodata/geosite.dat` absent.
- `/usr/share/xray`: absent (no foreign Xray asset directory present on this router).
- nftables tables: only `fw4`. Read-only IP rule/route queries: table `1000` count 0 each.
- UCI flow-offload keys: `firewall.@defaults[0].flow_offloading` unset; `firewall.@defaults[0].flow_offloading_hw` unset (observed values, not assumed).

Comparison with the last known state after Task 250 full removal: the router is still in a clean post-removal state — no Test Build payload, no `/etc/vpnmanager` or GeoData, no owned nft table/admission/table-1000 residuals, no service/process, no autostart link. No installation or update was performed during this inspection.

## 10. Router operations explicitly NOT performed

No router installation, removal, update, activation, deactivation, service start/stop/restart, reboot, UCI/firewall/routing/DNS/conntrack change, configuration change, package operation, traffic test or hardware test was performed. No router file was created or modified. No credentials, keys, subscription URLs, server identifiers, device identifiers/MACs or public IP addresses were printed.

## 11. Remaining limitations and unverified behavior

- Migration and lifecycle behavior are host-tested in Go and isolated-root shell fixtures; they were not executed on the router because Task 256 excludes installation and router changes. Existing-installation migration on the AX3000T is therefore unverified in hardware.
- Automatic Xray native updates of prefixed assets are host-tested against pinned v26.11.9 with a local HTTPS test server, not exercised on the router or against a production provider.
- A full cleanup with an unreadable registry or missing `jsonfilter` refuses before mutation by design; operator intervention/recovery of the registry is required rather than destructive guessing.
- Xray prepends a 3-byte internal header (`12 01 00`) when replacing assets in the observed native updater test; consumers and tests use the resulting file as Xray expects.
- Existing regex/substr GeoSite intersection limitations from Task 255 are unchanged and out of scope.
- No LuCI checks were run because no LuCI/UI production code changed.
- Independent review, target hardware testing and owner acceptance remain outstanding.

## 12. Statuses

- **Implemented:** yes, for the approved Task 256 GeoData filename ownership, migration, Xray compatibility and Test Build lifecycle scope.
- **Host-tested:** yes — focused Go package tests, pinned host Xray v26.11.9 runtime and native updater tests, `go vet ./...`, `go build ./...`, and `tools/test-lifecycle.sh` (`469 pass, 0 fail, 0 blocked`).
- **Built:** yes — unchanged ARM64 `tools/build-test.sh`, build `20261231T110141Z-61a63b9`, 17-file layout, hashes in §8. Not installed.
- **Router read-only inspection completed:** yes — §9; strictly read-only, no state change.
- **Hardware-tested:** **NOT PERFORMED** (artifact not installed or exercised on the router).
- **Independently audited:** **NOT PERFORMED**.
- **Owner-accepted:** **NOT ACCEPTED**.
- **Phase 6:** **NOT ACCEPTED**.

READY FOR INDEPENDENT REVIEW
