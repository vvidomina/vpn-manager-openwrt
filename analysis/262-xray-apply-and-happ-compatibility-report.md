# Task 262 — Xray Apply Lifecycle and HAPP Profile Compatibility Report

Date: 2027-01-02
Baseline: `work` `ae01546d3c3189b8beadc8c3d5416ae07570e2a2`; `main` `4ce3471c5468049f7b92ef388629e0520783b4af` (unchanged)
Implementation commit: `f334fced92335d3eee50f1abf221fe12e73895c4`
Test Build: `20270102T012323Z-f334fce`
Router verification: **NOT PERFORMED — separate explicit owner authorization required**

## 1. Status summary

| Status | Result |
|---|---|
| Proposed | Revised D-56 and Task 262 scope proposed for owner approval |
| Approved | Owner approved revised D-56 (routing-policy/profile Apply may interrupt established connections; full Xray restart is the mechanism; new connections after success use the new policy; no RoutingService hot Apply) |
| Implemented | Yes — full-restart Apply semantics rely on the existing P0–P8 transaction lifecycle; GeoData unique case-insensitive lookup; API operation status publication fix; revised D-56 UI warning; normative documents updated |
| Host-tested | Yes — `go vet ./...`, focused and package tests, pinned Xray v26.11.9 host validation, UI source checks (one pre-existing check failure documented below) |
| Built | Yes — ARM64 Test Build `20270102T012323Z-f334fce`, source `f334fce` |
| Independently audited | **NO** |
| Installed | **NO** |
| Router-tested | **NO** |
| Browser-tested | **NO** (no browser executed in this task; UI strings checked by host source checks only) |
| Hardware-tested | **NO** |
| Owner-accepted | **NO** |

## 2. Root cause of the Task261 Apply behavior

1. **Apply lifecycle conflict with old D-56.** The existing transaction workflow already performed candidate validation in P1, then stopped and started Xray in P4, applied Policy Manager state in P5, verified readiness in P6, and committed in P7, restoring the previous engine/policy on failure. That is a full Xray process restart: it changes the Xray PID and terminates established TCP connections that depended on the old process. The old D-56 claim that established connections survive policy application and that Xray is not restarted was therefore false for routing-policy/profile Apply. Task 262 resolves the contradiction by making the full restart the approved mechanism (revised D-56) rather than adding hot rule mutation or a second rule owner.
2. **Apply status false negative in the UI.** `internal/api/features.go` `operationResult` copied the transaction status map over the top-level operation fields, so the transaction state `validating` overwrote the operation state `running`. The UI poller treats any non-`running` operation state as finished and reported `Применение не подтверждено: транзакция завершилась в состоянии validating.` even while Apply was still in progress. The fix keeps the transaction status nested under `transaction` only; the operation keeps its own `state` and `phase`.

No duplicate restart, unsafe intermediate configuration publication, or incomplete rollback path was found in the existing P0–P8 workflow; the implementation reuses it unchanged and adds no second lifecycle controller, retry framework, or state machine.

## 3. Implementation summary

### Apply lifecycle (revised D-56)

Existing lifecycle behavior verified and covered by new focused tests:

- P1 compiles/validates the complete candidate before any stop/start or policy disruption. On validation failure the running Xray process, its configuration hash, the effective policy generation and the confirmed snapshot stay intact.
- On a changed Apply, P4 stops the old process once and starts the new process once. The started process receives the complete persisted candidate configuration (not a rule delta), and the PID changes across Apply.
- P5/P6 apply and verify policy; success is published only after readiness verification and P7 commit.
- If candidate start/readiness fails, Apply is not committed; the workflow attempts to restore the previous known-good Xray configuration and policy through the existing rollback path. If restore also fails, the operation is `StateRollbackFailed` with distinct original and rollback errors, `VM_ERR_POLICY_EMERGENCY`, degraded diagnostic published, previous policy generation/mode preserved (fail-closed capture, not DIRECT), persisted configuration unchanged, and snapshot unchanged.
- No Xray RoutingService hot rule mutation, no second runtime routing-rule owner, and no explicit conntrack termination were added.

### GeoData/HAPP compatibility

- `internal/geodata/library.go`: added unique case-insensitive category matching (`matchCategoryName`). Exact match wins; a unique case-insensitive uppercase match is accepted; ambiguous case-only spellings are rejected. Missing categories return `category %q is not in dataset %s` unchanged. `ValidateReference` and `ValidateProfileReferencesForSave` use this matching.
- `internal/geodata/entries.go`: `GeoSiteEntries`/`GeoIPPrefixes` use the same unique lookup through `lookupCategory`. The requested category string is never rewritten, and a missing category is never mapped to `root`, `private`, or another category.
- This mirrors pinned Xray v26.11.9: `common/geodata/rule_parser.go` uppercases ext category codes before dataset lookup (`strings.ToUpper(code)`), and the RoscomVPN dataset stores uppercase category codes.
- HAPP parser and profile persistence are unchanged: source order and category spelling are preserved verbatim through preview/import/save/reopen/compile.

### API/UI

- `internal/api/features.go`: operation status keeps the operation state/phase; transaction state is exposed only under `transaction`.
- `luci/.../devices.js` and `luci/.../overview.js`: warning text replaced with the approved revised D-56 text:
  - Russian: `Изменения политики могут прервать установленные соединения: применение профиля маршрутизации перезапускает Xray с новой конфигурацией. Новые соединения после успешного применения используют новую политику. Текущая конфигурация сохраняется до успешной проверки новой конфигурации.`
  - English source normative text is in `analysis/14-stage2-decisions.md` D-56 and `analysis/18-priority-model.md`.

## 4. HAPP payload fidelity and GeoData findings

- **Retained Task261 evidence:** the exact HAPP link saved in `/home/user/work/task261-work/stage1-results.json` decodes to a payload whose DirectSites include `geosite:root` and `geosite:win-spy`; all 24 geoip/geosite category references are lowercase. The decoded payload does **not** contain `geosite:riot`.
- **Parser fidelity:** the HAPP parser decodes Base64 and preserves category values verbatim. There is no code path that turns `riot` into `root` or otherwise rewrites a category. Removing whitespace inserted into the Base64 transport string cannot change decoded payload bytes; a new test confirms raw Base64 with a formatting space is rejected and the whitespace-normalized link decodes to the same profile.
- **Missing owner evidence:** the exact owner-provided `happ://routing/onadd/...` URI claimed to contain `geosite:riot` was not retained. The original owner HAPP end-to-end workflow therefore **cannot be claimed verified** in this task; the original `riot`-containing source remains missing evidence. This report does not invent or reconstruct that payload.
- **Dataset evidence:** downloaded RoscomVPN GeoSite metadata lists 24 uppercase categories including `RIOT`, `PRIVATE`, `WIN-SPY`, but **not** `ROOT`; GeoIP lists `DIRECT`, `PRIVATE`, `WHITELIST`. The exact Task261 downloaded `.dat` files were deleted after restoration; only metadata remains.
- **Consequences:** lowercase HAPP categories such as `win-spy` and `riot` now validate and resolve against the uppercase dataset categories and stay spelled as written in profiles/configs; pinned Xray accepts them. `geosite:root` is genuinely absent and remains an explicit validation error — no substitution is made, so the Task261 imported profile still cannot fully apply unless the owner payload is corrected or a dataset containing `ROOT` is supplied. `geosite:riot` fidelity through import/save/reopen/compile and pinned Xray was verified with synthetic fixtures and the official pinned assets, not with the unavailable owner URI.

## 5. Host tests and exact evidence

Command (WSL2 Ubuntu 24.04, repository `/home/user/work/vpn-manager-openwrt`):

```sh
export XRAY_HOST_TEST_BIN=/home/user/work/task253-work/bin/xray-host
export GEODATA_REAL_ASSETS_DIR=/home/user/work/task253-work/assets
/usr/bin/go vet ./...
/usr/bin/go test ./internal/geodata ./internal/happ ./internal/api ./internal/txn \
  ./internal/xray ./internal/profiles ./internal/engine ./internal/policy \
  ./internal/devices ./internal/config -count=1
```

Result: `go vet` clean; all listed packages `ok`:

- `internal/geodata` 3.294s
- `internal/happ` 0.079s
- `internal/api` 0.719s
- `internal/txn` 13.001s
- `internal/xray` 65.210s
- `internal/profiles` 0.004s
- `internal/engine` 3.802s
- `internal/policy` 1.475s
- `internal/devices` 0.672s
- `internal/config` 1.137s

New focused tests:

- `internal/geodata/category_compat_test.go`: `TestTask262CaseInsensitiveCategoryCompatibility`, `TestTask262AmbiguousCaseOnlyCategoriesRejected` — lowercase/uppercase unique match, missing category no substitution, ambiguity rejected, save-reference validation.
- `internal/happ/task262_compat_test.go`: `TestTask262HAPPImportPreservesRiotAndLowercaseCategories`, `TestTask262HAPPWhitespaceIsTransportOnly` — source order/category fidelity, `riot` preserved via save/reopen/compile, whitespace transport behavior.
- `internal/xray/task262_geodata_test.go`: `TestTask262PinnedXrayAcceptsLowercaseGeoCategories` — real pinned Xray binary + real assets; generated config keeps lowercase `:riot` and pinned Xray prints `Configuration OK.`
- `internal/txn/task262_apply_test.go`: `TestTask262ValidationFailureLeavesRunningEngineAndPolicyIntact`, `TestTask262ApplyPerformsFullRestartWithCompleteCandidateConfig`, `TestTask262EngineRecoveryFailureDistinctAndFailClosed`.
- `internal/api/task262_operation_status_test.go`: `TestTask262OperationStatusKeepsOperationStateDuringValidation`.

Pinned Xray host binary used: `/home/user/work/task253-work/bin/xray-host` (matches pinned v26.11.9 host validation used in Task261; real official assets in `/home/user/work/task253-work/assets`).

### UI source checks

All LuCI source checks except `check-artifacts.js` passed under Windows Node v26.13.1 (repository copied to a temporary Windows path to avoid Node UNC resolution issues):

- `check-config-candidate.js`, `check-datetime.js`, `check-devices.js`, `check-logs.js`, `check-profile-state.js`, `check-profiles-assign.js`, `check-routing-editor.js`, `check-rpc-contract.js`, `check-rpc-errors.js`, `check-ui-hygiene.js`: PASS.

`check-artifacts.js` failed two checks (`Test Build allowlist is readable`, `Test Build target mapping is readable`). Those checks search `tools/lib/common.sh` for `testbuild_sources()`/`testbuild_target_for()`, which are absent from the repository baseline; neither `check-artifacts.js` nor `tools/lib/common.sh` was changed by Task 262, so this is a pre-existing repository check failure, not caused by these changes.

## 6. ARM64 Test Build

Command:

```sh
XRAY_BIN=/home/user/t220-sdk-backup/root/usr/bin/xray \
OUT=build/task262-test VERSION=0.2.0-lifecycle \
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 GO=/usr/bin/go \
sh tools/build-test.sh
```

`tools/build-test.sh` was not modified. Build output: exit 0; `xray: 30015648 bytes sha256 1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` (matches pinned manifest).

`BUILD`:

```text
BUILD_ID=20270102T012323Z-f334fce
VERSION=0.2.0-lifecycle
SOURCE_COMMIT=f334fced92335d3eee50f1abf221fe12e73895c4
GOOS=linux
GOARCH=arm64
CGO_ENABLED=0
BUILT_AT=2027-01-02T01:23:28Z
```

Manifest validation identity:

- `build/task262-test/BUILD` sha256 `1dd608687f9ecd51eb0cb43ef5a776a4c7d49d42e1e2a48395e8aa2970053c19`
- `build/task262-test/install-manifest.txt` sha256 `98ab6bcd8e02db1948eb211fe178064993e1651d10a3c16eebe7d32ca3f8f8ec`
- 17 manifest entries; all regular files owned `user:user` in the build tree with manifest modes (0644 for data/UI/config, 0755 for executables: `etc/init.d/vpnmanager`, `usr/bin/xray`, `usr/libexec/vpnmanager/vpmtestctl`, `usr/sbin/vpnmand`). Manifest ownership fields 0/0 are installed with root ownership by the installer.
- Key file hashes:
  - `usr/bin/xray`: `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`
  - `usr/sbin/vpnmand`: `314ee47de9f3730a492dc3ca1b2c06a3b4bf0939a5e5c9005d32e927b685907f`
  - `usr/libexec/vpnmanager/vpmtestctl`: `40e7ae03cd68d491130c4942432bdd83d53397ddd7383884194a403f4d66670f`
  - `www/luci-static/resources/view/vpnmanager/devices.js`: `d68b9455c8385f05794fa7f829fd308651014b6e6960feec1b843c7005c62615`
  - `www/luci-static/resources/view/vpnmanager/overview.js`: `9b269ed06925deb0775ea8551e8b548fffc18f88b9458e39434fd7166f49b0d8`
- Autostart is disabled by the Test Build install model: the init script is installed as a file only, no `/etc/rc.d` enablement is created, and `tools/test-install.sh` does not start the service or activate firewall state.
- Build identity contains the intended source revision `f334fce` (all Task 262 implementation, test and normative-document changes); only this report and the final `ROADMAP.md` status update follow in a separate documentation commit on `work`.

## 7. Offline install/activation failure and recovery analysis

- Candidate validation failure cannot disrupt the working Xray process or effective policy (host-tested).
- Candidate start/readiness failure does not publish Apply success; rollback attempts previous known-good engine/policy restoration; combined failure remains `DEGRADED/POLICY_EMERGENCY` with no PROXY→DIRECT fallback (host-tested).
- Management-plane rules (SSH/LuCI/ubus exclusions) are owned by the existing policy stages and are unchanged by Task 262.
- Router-side failure injection was not performed and is not proposed: failure/rollback paths are exercised by host tests only unless separately authorized.
- No offline install, activation or recovery operation was performed on the router in this task.

## 8. Proposed router verification stage (NOT STARTED — authorization required)

The Task261 router state is unchanged by Task 262. Residual router state from Task261 remains as reported there (including `active_profile_id: prf_default`, disabled intent, stopped service, old Test Build `20270101T122717Z-e999c4f`).

Required explicit owner authorizations before any router operation:

1. Replacing the installed Test Build using only `tools/test-remove.sh` (ordinary mode, no `--all`, no data deletion) after dry-run and `tools/test-install.sh` after dry-run, and starting/stopping the service for verification.
2. Enabling VPN intent, applying profiles, changing device modes, and any needed `fw4 reload` / firewall state changes.
3. Downloading GeoData if the required datasets are absent on the router (do not click GeoData Download without this authorization). Note: the RoscomVPN GeoSite dataset does not contain `ROOT`; the exact owner-provided `riot` HAPP URI is still missing, so HAPP end-to-end verification depends on the owner supplying that exact URI (or confirming the retained `root`-containing link should be used, which will still report `root` unavailable).
4. Samsung SM-A500F-only traffic tests; before every traffic scenario enumerate all Device Manager records, set every other device to Always DIRECT, read back, and abort on unknown/unverified state.

Planned sequence after authorization:

1. Preflight: capture current Test Build identity, service/intent state, device list/modes, profiles, GeoData registry/files, settings, firewall/routing state and backup hashes.
2. `tools/test-remove.sh --dry-run`, ordinary `tools/test-remove.sh`, `tools/test-install.sh --dry-run` with the Task262 build payload, then install; confirm installed BUILD/manifest/autostart disabled and preserved data.
3. Scenarios 1–8 from Task261 with Samsung-only isolation: DIRECT baseline/Always DIRECT; Global Direct; Global Proxy; selective PROXY/DIRECT/BLOCK; rule order and AND/OR; UDP behavior; revised D-56 Apply (old-policy connections, Apply restart/PID change, new-policy traffic, no silent PROXY→DIRECT gap, SSH/LuCI/ubus reachable); management-plane protection.
4. HAPP Chrome flow with the exact owner payload (or retained payload with explicit note that `geosite:root` remains unavailable): preview classifications, save/reopen fidelity, rule order/category fidelity, Apply, effective policy evidence. Missing GeoData stops that part and reports exact missing assets.
5. Restoration via supported APIs/UI only: disable VPN intent, restore all device modes, restore previous profile/settings as supported, stop service, verify Xray stopped and no unintended table/IP rule/route remains, preserve user data/GeoData; report any residual state (for example `active_profile_id` if still not clearable through public API).

## 9. Untested scenarios and missing evidence

- All real-router scenarios (1–8, HAPP apply, Samsung-only traffic, revised D-56 on hardware, restoration) are **NOT TESTED**: router changes require separate explicit authorization.
- Original owner HAPP URI with `geosite:riot` is unavailable; original payload fidelity/workflow is not verified. Retained Task261 payload contains `geosite:root`, which is absent from the downloaded dataset; that profile remains non-applicable pending corrected payload or dataset containing `ROOT`.
- Browser DOM/cancel/accept interaction was not executed; only host source checks ran.
- Independent audit and owner acceptance were not performed.
- Pre-existing `check-artifacts.js` two-check failure noted above was not fixed (outside Task 262 scope; no build scripts modified).

## 10. Remaining limitations

- `geosite:root` is not present in the downloaded RoscomVPN GIS dataset and is not substituted automatically; profiles referencing it fail validation clearly.
- Apply may interrupt established connections by design; new connections after success use the new policy.
- No hot Xray rule reload or runtime routing-rule owner was added.
- Router Task261 residual `active_profile_id: prf_default` remains until an authorized verification/restoration stage can use supported APIs; no manual JSON editing is performed.
