# Task 251 — Phase 6 Routing Engine and Shared GeoData Library Report

Date: 2026-12-31
Status: implementation complete for owner review; no router operation, installation, hardware test or independent audit performed. The owner alone decides Phase 6 acceptance.

## 1. Initial repository and implementation baseline

- Working branch: `work`; baseline commit `79f524e48a70dd104c90ca76cf8be7d644d185e0` (Task 250 full-removal documentation follow-up).
- `main` remains at `4ce3471c5468049f7b92ef388629e0520783b4af` and was not changed.
- Repository instructions read in full: `AGENTS.md`; no conflicts with the approved task were found.
- Baseline already contained a legacy v1 Routing Profile store/API, Xray compiler with TPROXY inbound, native Observatory/Balancer/RoutingService integration, Policy Manager, and the single Transaction Manager. Those working mechanisms were extended, not duplicated.
- Existing untracked files were preserved; no reset, rebase, amend or force-push was used.
- Latest owner task supersedes earlier ROADMAP D-42/D-48 assumptions about not bundling `.dat`: pinned XTLS/Xray-rules-dat assets are packaged as required by this task.

## 2. Owner requirements mapped to implementation status

| Requirement | Status | Evidence |
| --- | --- | --- |
| Global Proxy, Global Direct, Selective normalized profiles; one active profile | Implemented | `internal/profiles/model.go`, `internal/api/profiles.go`; applies explicit `active_profile_id` |
| Ordered DIRECT/PROXY/BLOCK rules; first match wins; explicit default | Implemented | Normalized rule model and compiler; tests in `internal/profiles`, `internal/xray` |
| Matchers: exact domain, suffix, IPv4/CIDR, GeoIP, GeoSite, ports | Implemented | `internal/profiles/model.go`, `internal/xray/compiler.go`; explicit limitation for non-expressible flat ANDs (section 4) |
| AND across types / OR within type; no nested logic/protocol/IPv6/scripts | Implemented/limited | Validation/compilation; unsupported combinations rejected; IPv6/protocol rejected |
| `AsIs` / `IPIfNonMatch` / `IPOnDemand` preservation | Implemented | Verbatim validation and Xray `routing.domainStrategy`; tests |
| Sniffing HTTP/TLS/QUIC with `routeOnly: true` on TPROXY | Implemented | `internal/xray/config.go` inbound; tests |
| Native Xray Balancer/Observatory/manual override, fail-closed | Preserved | Existing native integration; `direct_on_failure:false` → `blackhole` fallback; native RoutingService override |
| Shared GeoData library and pinned XTLS assets | Implemented | `internal/geodata`; embedded gzip assets materialized to `<root>/geodata`; `XRAY_LOCATION_ASSET` set |
| GeoData UI/import/URL/categories/references/delete guards | Implemented | `internal/api/profiles.go`, `internal/geodata`, `profiles.js`; API and package tests |
| HAPP `happ://routing/onadd/...` import with diagnostics/confirmation | Implemented | `internal/happ`; API/package tests; source registration policy |
| Visual and JSON editor edit one normalized model | Implemented | `profiles.js` single draft model; `tools/luci/check-routing-editor.js` |
| Transactional profile apply/rollback/preserve previous state | Implemented | `internal/api/profiles.go`, existing `internal/txn` Manager; API and txn package tests |
| No DNS ownership, FakeDNS, Mihomo/sing-box, custom updater/daemon | Preserved | HAPP diagnostics; no top-level `dns`; no downloader/scheduler; native `geodata` block only |
| Documentation/notices/pins/build | Implemented/host-built | Section 6/11/12; licenses and embedded attribution notices |

## 3. Architecture and component ownership

- **Policy Manager** was not duplicated: device modes, Always DIRECT, L1/L2, capture and effective policy remain in `internal/policy`; profile/ui/API code uses existing typed runtime/selection interfaces.
- **Profile Manager** (`internal/profiles`) now persists normalized schema v2 profiles (with deterministic migration of v1 files), ordered rules, explicit default action and `domain_strategy`. Legacy assignment APIs remain for compatibility; explicit active profile selects the profile and all enabled compatible servers.
- **Xray Manager** (`internal/xray`) owns lifecycle, validation, config compilation and native Balancer/Observatory/RoutingService. The new routing compiler emits native Xray rules, `geodata` updater block and `XRAY_LOCATION_ASSET` environment; no custom health or selection controller was added.
- **Shared GeoData library** (`internal/geodata`) owns dataset registry metadata, embedded pin backup, local `.dat` parsing/categories, URL registration metadata, chunked upload sessions, reference validation and guarded deletion. `internal/engine` and `cmd/vpnmand` share one library instance; the Xray process manager receives its asset directory.
- **HAPP adapter** (`internal/happ`) is only an import/UX compatibility layer: raw HAPP JSON does not enter the internal model and HAPP serialization quirks stay in the adapter.
- **Transaction Manager** (`internal/txn`) remains the single transactional framework. Profile apply stages `active_profile_id` in the candidate, submits through the existing Core operation slot, and uses the existing P0–P8 workflow; on failure the API restores the previous candidate only when it still matches the staged document.
- **API/config** additions stay under existing `vpnmanager.profiles` and `vpnmanager.config` objects; ubus registry/ACL/session-auth counts were updated (17 profile methods; 65 total). `engine.ConfigView` now exposes `ConfirmedSettings` separately from editable candidate settings so `active_profile_id` and active-removal refusal reflect committed state rather than a staged candidate.
- **Phase 7 boundary**: no top-level Xray `dns` section, no DNS Manager, no router-global DNS interception or FakeDNS. Existing standard OpenWrt DNS remains untouched.

## 4. Routing Profile model and rule semantics

- Normalized JSON schema uses `name`, `mode` (`global_proxy`/`global_direct`/`selective`), `rules`, explicit `default_action` (`direct`/`proxy`; block default rejected), `domain_strategy` and profile/revision state. Unknown fields and legacy HAPP-only fields are rejected on save (`ParseProfileJSON` requires explicit `domain_strategy` and `default_action`).
- Rule fields are separate normalized matchers: `exact_domains`, `domain_suffixes`, `ips`, `geoip: {dataset_id, category}`, `geosite: {dataset_id, category}`, `ports: [{from,to}]`, with `action` DIRECT/PROXY/BLOCK.
- Semantics: rule order is preserved top-to-bottom, first match wins, values within one type are OR, different condition types in a rule are AND. Exact domain compiles to `full:`; suffix compiles to `domain:` (leading dot normalized), IPv4/CIDR and GeoIP/GeoSite compile to native Xray matchers (including `ext:<file>:<category>` for non-default shared dataset files). Port ranges compile to Xray port ranges.
- **Documented Xray flat-rule limitation:** Xray cannot express AND between exact-domain, suffix and GeoSite matchers in one flat rule, nor AND between IPv4/CIDR and GeoIP. `Profile.Compile` rejects those combinations with explicit validation instead of silently reinterpreting them; such semantics require separate rules (first-match order). No nested logic, scripts, expressions, protocol conditions, LAN app/process rules or IPv6 were introduced.
- Global modes map to explicit default action presets (`global_proxy` requires default `proxy`; `global_direct` requires default `direct`), while authored rules still compile in order before the catch-all; Selective uses explicit rule matching with either valid default.

## 5. Xray configuration generation and runtime integration

- `internal/xray/compiler.go` generates deterministic config with TPROXY inbound, HTTP/TLS/QUIC sniffing with `routeOnly: true`, native Balancer `vpn`, Observatory, API services and DIRECT/blackhole outbounds. DIRECT/PROXY/BLOCK rules compile to `direct`/balancer/`blackhole` targets; final catch-all uses the profile default action.
- `domainStrategy` is copied verbatim (`AsIs`/`IPIfNonMatch`/`IPOnDemand`); invalid/missing values are rejected under strict save and never substituted silently.
- `direct_on_failure: false` yields `fallbackTag: blackhole`, preserving fail-closed behavior; PROXY never silently becomes DIRECT on Xray failure.
- Native Xray server selection, Observatory and manual override are preserved. Manual override is applied/cleared through the native `RoutingService` methods (`OverrideBalancerTarget` with set/empty clear; `GetBalancerInfo`); the known limitation that an unavailable forced target can bypass fallback until cleared remains.
- GeoData: compiler emits native Xray `geodata: {cron, outbound, assets}` only when assets or GeoData rules need it; default cron `@every 24h`, outbound `direct`; no custom downloader, updater daemon, cron job or forced-update API. `ProcessManager` passes `XRAY_LOCATION_ASSET=<assetsDir>` to Validate/Start; asset directory is `<persistent-root>/geodata`.
- TPROXY management-access/maintenance behavior, fixed port `18081`, readiness checks (`IP_TRANSPARENT` TCP/UDP), flow-offload refusal and init/procd autostart rules were not weakened; existing Policy/Xray tests pass.

## 6. GeoData upstream, pins, provenance and notices

- Approved upstream: `https://github.com/XTLS/Xray-rules-dat`.
- Build-time pin: release `20261230232635`, commit `0f8082e3b11bbe8ee65f26de86cbd2e0d510c983`; provenance URL `https://github.com/XTLS/Xray-rules-dat/releases/tag/20261230232635`.
- Packaged artifacts embedded with `//go:embed`:
  - `geoip-lite.dat.gz` → `geoip.dat`; uncompressed SHA-256 `f8a878c3a74a6331f1887f4fa96cd0743ba1e94452453683a1cb1df9bd8545a3`.
  - `geosite.dat.gz` → `geosite.dat`; uncompressed SHA-256 `e7008b1fbbda6005716429556c9331afa119d282af093b4bc906c8666ca6ae46`.
- Runtime native-updater defaults point at canonical release assets (`.../releases/latest/download/geoip-lite.dat.gz`, `geosite.dat.gz`); the packaged build inputs remain pinned and are not fetched from `main`.
- Licensing/attribution verified from upstream README/LICENSE and IPinfo pages:
  - XTLS/Xray-rules-dat project: GPL-3.0 (`licenses/XTLS-Xray-rules-dat-GPL-3.0.txt` and embedded `GPL-3.0.txt`).
  - GeoSite encoder/export utilities and inherited terms: MIT (`GeoSite-MIT.txt`, `GeoSite-inherit-MIT.txt`); data baseline v2fly/domain-list-community and supplemental sources are attributed in the notice.
  - GeoIP data is built from IPinfo Lite, licensed CC BY-SA 4.0 (`https://creativecommons.org/licenses/by-sa/4.0/`); required attribution line in `licenses/Xray-rules-dat-ATTRIBUTION.txt` and embedded `ATTRIBUTION.txt`: "IP address data is powered by IPinfo (https://ipinfo.io)". Regional source lineage/acknowledgements are listed in the same notice.
- Repository location: `licenses/` (full GPL/MIT texts + ATTRIBUTION). Distribution location: the same notice files are embedded in `vpnmand` (`internal/geodata/assets/notices/`) and license/provenance text is exposed per dataset in GeoData views/UI; the Test Build payload includes the binary carrying them. No license was claimed as prohibiting use; required notices were added.

## 7. Shared GeoData library behavior and lifecycle

- One library shared by all profiles; datasets are not profile-owned. Profiles reference stable `dataset_id` + category. Switching profiles does not download/reload an available shared asset.
- Built-in system datasets (`system_geoip`, `system_geosite`) are distinct from user/HAPP datasets; materialization happens on first Start into a real, non-symlink asset directory and never overwrites existing files (so a native Xray updater replacement is preserved).
- Views expose type, source/provenance, pinned revision/commit, license, availability, size/modified time (local observations only), categories, category errors, updater configured flag and limitations. Categories are parsed from the native `.dat` protobuf list; category search is supported through `geodata_categories`.
- Local `.dat`/`.dat.gz` import uses bounded chunked upload (`MaxChunkBytes` 256 KiB), validates protobuf categories before committing, sanitizes filenames, and leaves no registry/file residue on failure. URL registration records HTTPS-only public metadata without downloading or claiming availability; URL-only datasets report a limitation and are excluded from native updater assets until a local `.dat` exists.
- Reference tracking is computed over saved profiles; deletion refuses system-owned datasets, referenced datasets, and datasets with upload in progress. Unreferenced user datasets are deleted atomically with registry rollback.
- Native Xray updater is the only update mechanism: `UpdaterInfo` documents cron `@every 24h`, outbound `direct`, existing-file bootstrap limitation, no immediate trigger, no last-update/checksum/progress/status API; UI states these limitations and does not fabricate status.

## 8. HAPP import compatibility, supported fields and limitations

- Supports `happ://routing/onadd/<base64 JSON>` single-line payloads; rejects malformed base64, non-HAPP links, trailing data, non-object payloads, invalid strategy, IPv6/protocol IP entries, unsupported site prefixes/bare lists and invalid GlobalProxy values.
- Implemented mapping: `Name`, `GlobalProxy` (boolean or `"true"`/`"false"` string quirk normalized in adapter), `RouteOrder` (six permutations, explicit user override when missing/unrecognized), `DomainStrategy` (preserved; only three supported values), `DirectSites/ProxySites/BlockSites` (`full:`, `domain:`, `geosite:`), `DirectIp/ProxyIp/BlockIp` (IPv4/CIDR and `geoip:`), `Geoipurl`/`Geositeurl`, and `LastUpdated` metadata. Rule order and declared entry order are preserved; GeoData refs bind to the registered shared dataset IDs.
- Diagnostics distinguish imported, metadata, source, `deferred_phase7` and `unsupported`; report includes unsupported fields, attention, semantic differences and whether route order/URL confirmation is needed. `FakeDNS` and HAPP DNS fields are deferred to Phase 7 (`deferred_phase7`), `UseChunkFiles` is unsupported in Phase 6, unknown fields are not imported, and Mihomo/sing-box fields/rule formats are permanently unsupported with explicit diagnostics. No HAPP DNS/FakeDNS/UseChunkFiles behavior is reinterpreted.
- Source policy: canonical RoscomVPN GeoIP/GeoSite GitHub/jsDelivr URLs may be registered as URL metadata automatically; unknown third-party URLs require explicit `confirm_urls`. No source is silently downloaded; unconfirmed import neither registers sources nor saves a profile; explicit RouteOrder is required before import when absent. HAPP URL-only datasets are reported as not downloaded and require local `.dat` import before use.
- `happ-rb` was used only as a UX reference; no shared architecture or Mihomo/sing-box engine path was added.

## 9. Visual Editor and JSON editor synchronization

- `luci/htdocs/luci-static/resources/view/vpnmanager/profiles.js` uses one in-memory normalized `draft` model; visual fields/rule controls and the full JSON textarea both serialize/parse that model. Editing visual fields updates JSON; editing JSON updates visual fields and rerenders ordered rules; invalid JSON shows an inline error and does not overwrite the visual model.
- Visual support covers profile name, mode, default action, domain strategy, ordered rules with up/down order controls, action selector, exact/suffix/IP/port inputs, shared GeoData dataset and category selectors, add/remove rules, apply action, HAPP preview/import controls, and GeoData dataset/category/URL/local-upload/reference/delete UI.
- Host check `tools/luci/check-routing-editor.js` passed: visual→JSON name/rule edits, dataset category selection, rule reorder, JSON→visual update, invalid JSON preservation, transactional apply call, HAPP preview/import flags, shared dataset references/deletion guard, URL registration and local `.dat` controls.
- This check uses a DOM-like stub, not a browser; no browser/LuCI rendering or real click-through verification was performed.

## 10. Transactional apply/rollback behavior and failure evidence

- `profileApply` validates normalized model compilation and shared GeoData references before staging; checks `expected_revision`, enabled runtime intent, and availability of ConfigRuntime/Transaction Manager; stages only `active_profile_id` in the candidate; then submits the existing Core operation and invokes the Transaction Manager (`profiles.apply`, revision set).
- `active_profile_id` in profile listing and active-removal refusal now use `ConfigView.ConfirmedSettings`, not the staged candidate, so a new profile is not published as active before commit. If Core refuses submit or the transaction does not commit, the API restores the previous candidate only when the candidate still matches the staged revision/profile, so a rejected profile cannot later be committed by an unrelated Apply.
- The existing Transaction Manager P0–P8 workflow validates/compiles/starts Xray, applies/verifies Policy Manager state, commits snapshot/settings/Xray/marker and rolls back previous settings, Xray artifact/process and policy on failure. Server start failure before commit leaves previous confirmed `active_profile_id`, previous artifact, previous running Xray and previous policy generation.
- Tests: `internal/api/profile_apply_test.go` covers invalid/disabled preconditions (no staging), Core submit refusal candidate restore, transaction rollback candidate restore and confirmed `active_profile_id` preservation, and commit publishing only after transaction commit; `internal/txn/profile_rollback_test.go` verifies failed profile activation with the real Transaction Manager harness preserves previous confirmed `active_profile_id`, snapshot, persisted Xray config, running Xray config hash and policy generation. Existing txn fail-closed/rollback tests also pass.
- Unavoidable transition effects: applying changes that require an Xray restart uses the existing Transaction Manager stop/start path; existing connections to the old Xray process are not preserved beyond the existing OpenWrt/Xray lifecycle guarantees. No router operation was run.

## 11. Tests run, exact results and environment-dependent failures

Executed on WSL2 Ubuntu 24.04, Go 1.27.5, Node v26.13.1 (Windows Node on a copied tree for JS checks):

- `go build ./...` — PASS.
- `go vet ./...` — PASS.
- `go test ./internal/profiles ./internal/geodata ./internal/happ ./internal/xray ./internal/engine ./internal/api ./internal/ubus` — PASS (all packages `ok`).
- `go test ./internal/api -run TestProfileApply -count=1` — PASS (4 new transactional API tests).
- `go test ./internal/txn -run TestProfileApplyFailure -count=1` — PASS (real Transaction Manager profile rollback test).
- `go test ./internal/geodata ./internal/happ -count=1` — PASS (asset pins/hashes/notices/seeding, updater inclusion rules, URL/upload/reference/delete guards, HAPP semantics/order/diagnostics/confirmation/source policy/malformed inputs).
- `go test ./internal/xray -run TestCommandEnvPinsXrayLocationAsset -count=1` — PASS.
- Full `go test ./...` — all packages PASS except 3 pre-existing environment-dependent failures in `cmd/vpnmand` (`TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown`): Policy Manager preflight reports `nft` `Operation not permitted` and missing `br-lan`/unknown Flow Offload in this unprivileged WSL environment. Reproduced the same failures from a clean `git archive HEAD` baseline (commit `79f524e`), so they are not caused by this change.
- Existing and new LuCI node checks — PASS: `check-config-candidate`, `check-datetime`, `check-devices`, `check-logs`, `check-profile-state`, `check-profiles-assign`, `check-routing-editor` (new), `check-rpc-contract`, `check-rpc-errors`, `check-ui-hygiene`; `node --check profiles.js` PASS. `check-artifacts` has 2 pre-existing static failures (`Test Build allowlist is readable`, `Test Build target mapping is readable`) because the baseline `tools/build-test.sh`/`tools/lib/common.sh` do not define the `testbuild_sources()`/`testbuild_target_for()` functions that the unchanged check expects; all other artifact checks pass. `tools/build-test.sh` was not edited.
- No router operations, no installation, no hardware/traffic tests and no independent audit were performed.

## 12. Test Build artifact details and build result

- Command (unchanged workflow): `OUT=/tmp/vpm-testbuild/task251-final XRAY_BIN=/home/user/t220-sdk-backup/root/usr/bin/xray VERSION=0.2.0-task251 sh tools/build-test.sh`.
- Result: PASS, exit 0; output `/tmp/vpm-testbuild/task251-final`; log `/tmp/task251-build.log`.
- `BUILD_ID=20261231T013039Z-3a1aafd`, `VERSION=0.2.0-task251`, `SOURCE_COMMIT=3a1aafd2d738807bfebeb0756794b58fdda50e5c`, `BUILT_AT=2026-12-31T01:30:42Z`, `GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`.
- Payload: 17 files (`install-manifest.txt`); `usr/sbin/vpnmand` 16,646,304 bytes SHA-256 `52b9d987f1a2370ac93a9034eff382baf0807d014ec78e190152d11422e7b1f8`; `www/luci-static/resources/view/vpnmanager/profiles.js` 50,490 bytes SHA-256 `3fd431c4032bd71a417f5d8d70dbe9f60474d05e7092f5ef8fffe405cd20320d`; `usr/share/rpcd/acl.d/luci-app-vpnmanager.json` SHA-256 `94d718e7785cb58c331f54a1bb1b118b293ecf2f51c1b7db62cfbcacbdfc77a3`; pinned `usr/bin/xray` 30,015,648 bytes SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` (matches manifest). `tools/build-test.sh` unchanged.
- This build is a host cross-build artifact only; it was not installed on or executed on a router.

## 13. Commits pushed to `work`; `main` unchanged

- Code/test/asset commit: `3a1aafd2d738807bfebeb0756794b58fdda50e5c` (`feat: implement Phase 6 routing engine and shared GeoData library`).
- Documentation commit: the commit containing this report and the ROADMAP status entry (see `git log --oneline -3`; parent is `3a1aafd`). Both commits are pushed to `work` only.
- `main` remains `4ce3471c5468049f7b92ef388629e0520783b4af`; `AGENTS.md` and `tools/build-test.sh` were not changed.

## 14. Remaining gaps, limitations and risks

- Xray flat-rule expressibility: rules combining exact domain + suffix + GeoSite, or IPv4/CIDR + GeoIP, are rejected with validation errors because native Xray cannot express those ANDs in one rule; they must be split into ordered rules (semantic difference for such rule shapes).
- IPv6, protocol-condition rules, nested AND/OR/NOT, scripts/expressions and LAN app/process rules remain excluded by scope.
- HAPP DNS fields/FakeDNS remain deferred to Phase 7; `UseChunkFiles` unsupported; Mihomo/sing-box permanently excluded. HAPP GeoData URLs are metadata only; availability requires a local `.dat` import, and compatibility of categories with a later updater-fetched file is not guaranteed.
- Native Xray GeoData updater runs only on its cron after Xray starts and updates existing files; it does not bootstrap missing files, exposes no progress/last-update/checksum/status API, and runtime update URLs are canonical `releases/latest/download/...` while packaged assets are pinned to release `20261230232635`.
- Candidate restoration on failed profile Apply is conditional (does not overwrite a concurrent candidate edit). If a concurrent edit changes the candidate while an Apply is in flight, confirmed settings/Xray/policy still roll back through the Transaction Manager, but the candidate may retain the staged `active_profile_id` until corrected; no concurrency test beyond the focused single-flight API cases was run.
- No browser rendering/click-through of the rewritten LuCI editor was performed; only Node stub checks ran. No real router installation, Xray process execution under TPROXY, traffic, DHCP/management, flow-offload or Procd lifecycle verification was performed for this task.
- Full `go test ./...` has the three pre-existing unprivileged-environment `cmd/vpnmand` policy-preflight failures and `check-artifacts` has two pre-existing baseline allowlist-parser failures described in section 11; neither was hidden or weakened.
- Test Build packaging does not copy the repository `licenses/` directory into the payload; attribution/license notice files are embedded in `vpnmand` and present in the repository `licenses/` directory.

## 15. Evidence classification per result

- **Implemented:** normalized profiles/modes/rules/compiler, shared GeoData library + pinned assets + notices, HAPP adapter, visual/JSON editor, ubus/ACL API, transactional profile apply with confirmation-aware active state and candidate restoration.
- **Host-tested:** focused Go tests (`profiles`, `geodata`, `happ`, `xray`, `engine`, `api`, `ubus`, `txn` profile rollback), `go vet`, `go build ./...`, new/existing Node LuCI checks except the listed pre-existing failures.
- **Built:** official ARM64 Test Build via unchanged `tools/build-test.sh` (17-file payload, artifact hashes in section 12).
- **Independently audited:** not performed.
- **Hardware-tested:** not performed; no router operations or installation; router testing requires separate explicit owner permission.
- **Not performed:** browser UI validation, router/hardware traffic validation, independent audit, Phase 7 DNS work.

READY FOR OWNER REVIEW
