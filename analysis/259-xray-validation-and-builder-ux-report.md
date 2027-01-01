# Task 259 — Generated Xray configuration validation and Profiles/Builder UX

## Scope and baseline

- Repository: `vvidomina/vpn-manager-openwrt`, branch `work` only.
- Baseline commit: `e5d3014a7cea5b12c2e94e2f2c8ea3dcea768010`.
- Final source commit for this increment: `2099e4f14878ea8ba13a71087b035cc29970037b`.
- `main` was not modified; `origin/main` remains `4ce3471c5468049f7b92ef388629e0520783b4af`.
- No router installation, removal, activation, service restart, reboot, UCI, firewall, routing, DNS, conntrack, flow-offload or traffic operation was performed. No router state was changed.
- No real-Chrome or target-hardware verification is claimed for this task. Evidence below is host-side Go tests, pinned host Xray `run -test`, and the existing host DOM-sandbox checks.

## Changed files

1. `internal/engine/task259_validation_test.go` (new) — focused host validation test through the existing production engine/compiler/validation path.
2. `luci/htdocs/luci-static/resources/view/vpnmanager/profiles.js` — task-oriented Profiles shell, visual rule cards, progressive disclosure, user-language labels and classified HAPP import report. All existing RPC calls, normalized profile model, IDs, semantics and API behavior are preserved.
3. `tools/luci/check-routing-editor.js` — extended host DOM-sandbox regression check for the Builder workflow, rule editing/order/summary, advanced-details placement, HAPP classification and confirmation behavior.

No production Go code, API method, ACL, GeoData storage policy, `AGENTS.md`, or `tools/build-test.sh` was changed. No new frontend framework, dependency, build system or separate state source was introduced; all styling is scoped inline in `profiles.js`.

## Scope A — generated Xray configuration validation

### Existing mechanism used

The implementation uses the existing `Engine.PrepareCandidate(ctx, cfg)` path in `internal/engine/candidate_apply.go`. It resolves the saved active profile and server selection, compiles the profile with the shared GeoData resolver (`compileProfile`), checks referenced local GeoData assets, builds `xray.BuildInput`, calls the production `ProcessManager.Build` (`xray.Compiler.BuildConfig`), and calls `ProcessManager.Validate` (`<binary> run -test -config <temp>`). No new compiler, validation implementation, process controller or production API/UI Preview was added.

### Representative inputs

- Profile was created through the Builder model by saving `profiles.ParseProfileJSON` input, then selected through persisted `settings.json` `active_profile_id`. Test profile name: `Task 259 Representative Builder Profile`.
- Profile model:
  - `mode: selective`, `default_action: direct`, `domain_strategy: IPOnDemand`.
  - Rule 1 (`rule_ads`): `action: block`; exact domains `track.ads.example`, `banner.ads.example`; domain suffixes `ads.example`; ports `443`, `8443-8444`. Because exact-domain and suffix conditions are in the same domain family and different condition families are ANDed, the compiler keeps the finite exact intersection `full:track.ads.example`, `full:banner.ads.example` and port string `443,8443-8444` on the blackhole action.
  - Rule 2 (`rule_video`): `action: proxy`; exact domains `video.example`, `stream.example`; IP `10.0.0.0/8`; GeoIP `system_geoip:PRIVATE`; ports `80`, `443`. The IP/GeoIP intersection stays `10.0.0.0/8`; the rule targets the Xray balancer.
  - Rule 3 (`rule_google`): `action: direct`; GeoSite `system_geosite:GOOGLE`; compiled as `ext:ovpnmngr_geosite_system_geosite.dat:GOOGLE` to the direct outbound.
  - Catch-all: default `direct` outbound.
- Server input: one enabled synthetic VLESS server with ID `srv_representative`, host `a.example`, port `443`, transport `tcp`, security `none`, and a test-only synthetic UUID that is not recorded here. No real credentials, subscription URL or server secret is used.
- Settings/selection: `config.Default()`, `intent: disabled`, `strategy: random`, `selection_mode: auto`, `direct_on_failure: true`, `active_profile_id` set to the saved test profile. Engine options: `APIListen 127.0.0.1:18085`, `ProbeURL http://127.0.0.1:1/generate_204`, `ProbeInterval 300s`.
- GeoData assets: real pinned `geoip.dat` (SHA-256 `f8a878c3a74a6331f1887f4fa96cd0743ba1e94452453683a1cb1df9bd8545a3`) and `geosite.dat` (SHA-256 `e7008b1fbbda6005716429556c9331afa119d282af093b4bc906c8666ca6ae46`) copied into the temporary test root under the owned filenames `ovpnmngr_geoip_system_geoip.dat` and `ovpnmngr_geosite_system_geosite.dat` in `<root>/usr/share/xray`.
- Pinned validation binary: `/home/user/work/task253-work/bin/xray-host`, SHA-256 `afd3964c6fa5088792444091ecf1cbc55b16bbde248027010ea51cff9f968763`, version `Xray 26.11.9 (Xray, Penetrates Everything.) Custom (go1.27.5 linux/amd64)`.

### Result

- Generated configuration SHA-256: `145debe5d99c3f7df175c7d47fb05bfd5bca525cbddc86fd2779f412bb3b519a`.
- The engine's own `PrepareCandidate` validation succeeded with the pinned binary, and a direct non-activating `run -test` of the exact same JSON bytes with `XRAY_LOCATION_ASSET=<temp assets dir>` exited successfully and reported `Configuration OK.` (preceded by the pinned Xray version banner and config-read log line).
- Generated routing semantics asserted by the test: `domainStrategy: IPOnDemand`; four routing rules in exact order; rule 1 blackhole with two exact domains and `443,8443-8444`; rule 2 balancer with two exact domains, `10.0.0.0/8` and `80,443`; rule 3 direct with `ext:ovpnmngr_geosite_system_geosite.dat:GOOGLE`; catch-all direct. The compiled intersection behavior for ANDed condition families is verified rather than flattened or replaced.
- No activation: the test wraps the real `ProcessManager` in a spy that delegates `Build`/`Validate` and fails/records `Start`/`Stop`. Both counters remained zero; `ProcessManager.Status` reported `Running: false`; persistent `settings.json` and `profiles.json` bytes were unchanged; candidate existence and persistent Xray configuration existence were unchanged (absent); `settings.json` still had `intent: disabled` and the same active profile; no `xray/config.json` was created under the persistent root. Validation only writes and removes its own temporary config outside the persistent root.

## Scope B — Profiles/Routing Profile Builder UX

### Before and after workflow

**Before:** The Profiles page was a single long LuCI form: technical status paragraphs, profile table, visual/JSON editor, HAPP import and GeoData library forms, and server assignments were all visible together. Rules were long rows with comma-separated text fields, a raw `DIRECT/PROXY/BLOCK` action select and a visible raw rule ID. The JSON editor was a dominant page section. HAPP output was a raw diagnostic list, with technical messages mixed into the primary result.

**After:** The page is a scoped application shell with five task tabs: `Профили`, `Конструктор`, `Импорт HAPP`, `GeoData`, `Серверы`.

- **Profiles overview**: application/selection status, compact summary pills, saved-profile table with behavior in plain language (`Весь трафик через VPN`, `Весь трафик напрямую`, `Только по правилам` plus default action), rule count, revision, state, activity and per-row actions. Explanations of rule order, AND/OR, fail-closed and initial GeoData are behind a closed details block. Editing or creating a profile opens the Builder tab.
- **Builder**: toolbar with `Сохранить` and `Новый профиль` and a note that saving is separate from applying to Xray; basic settings grouped in a card; ordered rules as visual cards with a numbered order badge, action selector whose options explain `Напрямую (DIRECT)`, `Через VPN (PROXY)`, `Блокировать (BLOCK)`, grouped condition fields with examples/hints, a live plain-language summary of matching conditions and action, per-rule action help, and clear `Выше`/`Ниже`/`Удалить правило` controls. A new rule explicitly says conditions are not selected yet. Port errors appear in the primary rule editor. Domain-strategy settings are in closed `Дополнительные настройки маршрутизации`; raw JSON is in the closed `JSON профиля (для технических специалистов)` details block; the rule technical ID is in a closed per-rule details block.
- **HAPP import**: concise input card and explicit preview/import actions. Preview and result show four user-facing blocks: `Будет импортировано` (represented profile fields plus import metadata/source notes), `Отложено (распознано, но не применяется сейчас)`, `Не поддерживается / не сохраняется`, and `Требует внимания` (route-order/URL confirmation, semantic differences count, source summaries, pending GeoData consequences). Raw parser diagnostics, source URLs and technical messages remain in a closed `Технические детали импорта (для специалистов)` details block. The page states that automatic GeoData downloads do not occur and that subscription-to-HAPP routing association is not automatic.
- **GeoData**: available datasets and actions stay primary; categories, URL registration, local `.dat` import and storage/updater limitations are in named expandable sections. Existing controls, placeholders, file input count (one) and actions are preserved.
- **Servers**: assignment table and compatibility explanation are isolated in their own tab.

All existing normalized model fields, rule IDs/fields, profile revisions/states, assignment behavior, RPC calls, confirmation flags, GeoData download/upload semantics and HAPP classification categories are unchanged. Task 258 fixes are preserved and covered: DOM event listeners (no synthetic `.attrs` handler binding) and comma-space multi-value input display.

### HAPP classification and confirmation evidence

- Backend HAPP classification and confirmation logic was not changed; existing Go tests in `internal/api` and `internal/happ` passed, including `TestHAPPImportConfirmationDiagnosticsAndSourceRegistration`, `TestHAPPImportCanonicalSourceReportsPendingGeoDataUntilLocalImport`, `TestHAPPImportRequiresExplicitRouteOrderWhenMissing`, `TestProviderJSONPreviewConfirmationAndHAPPParity`, `TestHAPPPendingGeoDataDistinguishesNotFoundFromOperationalError`, and the HAPP import semantics/route-order/provider-parity tests.
- The extended Node check models an actual-shaped preview/import report containing imported, deferred, unsupported, attention, source and pending GeoData data. It verifies the four classified sections are present and separated, raw English diagnostics/URLs are not in the primary blocks, and technical details are closed by default.
- Confirmation behavior test: with URL confirmation unchecked, `happ_import` receives `false`, the UI shows the confirmation warning, does not show success, and renders the explanation. With confirmation checked, the backend is called with `true`; when the result has pending GeoData, the UI shows a GeoData warning instead of clean success and keeps the same classified report blocks. This matches the tested API contract.

### Verification commands and results

- Host Go regression tests (WSL, Go 1.27.5): `go test -count=1 ./internal/engine ./internal/xray ./internal/profiles ./internal/happ ./internal/api ./internal/geodata` — PASS for all six packages.
- Pinned host Xray validation: `XRAY_HOST_TEST_BIN=/home/user/work/task253-work/bin/xray-host GEODATA_REAL_ASSETS_DIR=/home/user/work/task253-work/assets go test -count=1 -run TestTask259SavedBuilderProfileValidatedByPinnedXrayWithoutActivation -v ./internal/engine` — PASS (`Configuration OK.`, config hash as recorded above).
- `gofmt`, `git diff --check`, and `go vet ./internal/engine ./internal/profiles ./internal/happ ./internal/api` — PASS.
- Host Node checks (Windows Node v26.13.1, DOM-like sandbox, not a real browser): `check-routing-editor`, `check-profile-state`, `check-profiles-assign`, `check-rpc-contract`, `check-rpc-errors`, `check-ui-hygiene` — PASS.
- `check-artifacts`: all checks PASS except the two known baseline failures `Test Build allowlist is readable` and `Test Build target mapping is readable`, because the untouched baseline `tools/build-test.sh`/`tools/lib/common.sh` lack the `testbuild_sources()`/`testbuild_target_for()` functions expected by the unchanged check (already documented in Task 251/252). There are no new artifact-check failures; the changed view is still copied and allowlisted, and all ACL/menu checks pass.
- Focused check command: `node tools/luci/check-routing-editor.js` — PASS `LuCI routing editor (visual/JSON sync, GeoData, HAPP, transactional apply)`.

### ARM64 Test Build

Built with the existing approved build workflow (`OUT=build/task259-test`, `GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`, `VERSION=0.2.0-lifecycle`, ARM64 Xray binary supplied as `XRAY_BIN`), without installing anything:

- BUILD_ID: `20270101T102905Z-2099e4f`
- SOURCE_COMMIT in BUILD: `2099e4f14878ea8ba13a71087b035cc29970037b`
- Output layout: `/home/user/work/vpn-manager-openwrt/build/task259-test`
- Bundled Xray: 30015648 bytes, SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`
- Bundled `profiles.js` SHA-256 `10be60ee3e519b5368e6334cd85ae732025b942c1d754ba723a4e7beea73f646`, matching the source view and manifest entry (mode `0644`).
- Build script returned success (`BUILD_RC=0`). No router install, removal or activation followed.

## Unverified behavior

- Real Chrome rendering and visual inspection of the revised page were not performed in this task (no browser or router operation authorization). The UI interactions were exercised through the host DOM-sandbox checks only; actual LuCI styling, CSS layout, `<details>` behavior and responsive rendering in Chrome remain unverified.
- No router hardware test, installation, activation, service restart or traffic test was performed. Target-device behavior of the ARM64 Test Build is not verified.
- The previously fixed Task 258 browser defects were not re-tested in real Chrome during this task; their logic remains covered by the host checks.

## Remaining limitations

- Subscription-to-HAPP routing association remains unresolved and out of scope: the UI explains that `DEFAULT.JSON` / `happ://routing/onadd/...` import is manual and that automatic discovery/application from a subscription is not implemented.
- HAPP fields `DNS`, `DnsHosts` and `FakeDNS` remain recognized but deferred (not applied by the current implementation); `UseChunkFiles` remains unsupported. The preview and result explicitly classify them.
- GeoData files are never downloaded automatically by Preview, Import, Save or Apply; registration is metadata-only and download requires the explicit GeoData action.
- No dedicated user-facing generated-config Preview button/API was added. The validation gap is closed by the production compiler/engine test with pinned Xray; a user-facing preview remains optional future UX, not a deferred validation requirement.
- `check-artifacts` retains the two pre-existing baseline failures caused by the untouched allowlist/helper mismatch described above.

## Status

- **Implemented:** Yes — production-view UX increment, focused validation test, extended host check and report.
- **Host-tested:** Yes — Go regression packages, pinned host Xray validation test, `go vet`, and DOM-sandbox Node checks as listed above.
- **Built:** Yes — ARM64 Test Build layout built from source commit `2099e4f14878ea8ba13a71087b035cc29970037b`; not installed.
- **Independently audited:** Not performed.
- **Hardware-tested:** Not performed (not authorized by Task 259).
- **Owner-accepted:** Not accepted (this report does not label the task Owner-accepted).

## Owner decisions

No blocking owner decision was required for this increment. The subscription-to-HAPP routing association remains a separately unresolved product workflow and is recorded here as a limitation, not silently marked solved.
