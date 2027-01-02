# Task 266 — Routing Profile Builder Xray Configuration Preview, Test Build Replacement and Chrome Verification

Date: 2027-01-02
Workspace: `work` branch, repository `vvidomina/vpn-manager-openwrt` (WSL worktree `/home/user/work/vpn-manager-openwrt`).
Conclusion: **READY FOR OWNER REVIEW**.

This report updates the earlier Task 266 report after the owner authorized the firewall reload needed for safe Test Build replacement and retry of real Chrome verification. Historical first-attempt evidence (blocked preflight before any mutation) remains recorded in commit `e96466c` and in the logs under `/home/user/work/task266-work/`.

## 1. Starting branch, HEAD, worktree and baseline

- Task start: branch `work`; HEAD `8568a6f064e49f7af8357c67b5620c3bd2b2c433` (`origin/work` identical); worktree clean.
- `main` and `origin/main`: `4ce3471c5468049f7b92ef388629e0520783b4af` (unchanged, not pushed).
- Baseline sources inspected: `AGENTS.md`, `ROADMAP.md`, `analysis/258-phase6-iterative-router-chrome-verification-report.md` §7.3 (Builder lacked distinct generated-Xray-configuration Preview; `vpnmanager.profiles` lacked the operation), Task 257/261–265 reports, API/component contracts, architecture, data models, requirements and test plan, and actual `internal/profiles`, `internal/xray`, `internal/engine`, `internal/api/profiles.go` and LuCI Profiles/Builder view.
- Preserved constraints: pinned Xray v26.11.9; Profile Manager owns profile data/validation; Xray Manager owns generated configuration/validation; Policy Manager owns runtime policy/interception; Preview reuses the effective Apply compiler path; transactional Apply and revised D-56 semantics unchanged; Preview is not Apply; no DNS Manager or router-global DNS behavior.
- Implementation commit: `1b4e1e816a24a7efb40bfbe9430624b2da5a60fd` (`feat: add non-activating Builder Xray config preview`); initial report commit `e96466c352cd95dc31ce4c0831fb767e2f69533f`; this follow-up report and documentation update are committed on `work` after the evidence below.
- Baseline known environment issue: full Go suite has five environment-dependent `cmd/vpnmand` failures because the test daemon (uid 1000) cannot create `/usr/share/xray` on this host (`TestFirstStartPublishesSettings`, `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204EmptyUbusWithDisabledIntentPreservesDiagnosticStartup`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown`).

## 2. Actual installed router Test Build identity and preflight results

Initial preflight (before owner-authorized firewall reload) was read-only except disposable `/tmp` staging for dry-runs. Evidence: `/home/user/work/task266-work/preflight.log`, `remove-dryrun.log`.

- Actual installed build (verified, not assumed from Task 263): manifest `/etc/vpnmanager-test/manifest.json` had `build_id=20270102T012323Z-f334fce`, `build_sha256=d9b111f1e18549159d2ebd1303303614e9de9dbc0c52f5e756fc0fba7f042e92`, `version=0.2.0-lifecycle`, `installed_at=2027-01-02T01:44:16Z`, `status=installed`; `vpmtestctl validate-manifest` returned rc 0; checked payload SHA-256 hashes matched the manifest.
- Service/process: `/etc/init.d/vpnmanager status` = `running`; `vpnmand` PID 28845; no Xray process.
- VPN intent: `/etc/vpnmanager/settings.json` had `"intent": "disabled"`, `active_profile_id=prf_default`; historical stale `settings.candidate.json` has `intent=enabled`; confirmed snapshot existed (`snapshot_id=lg-ca917a...`, `transaction_id=op-22`, `policy_generation=26`, `committed_at=2027-01-02T02:13:47Z`).
- Interception/nftables/routing: only `inet fw4` table existed; no `inet vpnmanager` table, no owned policy IP rule, no route table 1000. The owned firewall4 admission rule was loaded in `inet fw4 input`:
  `meta mark 0x00001000 iifname "br-lan" meta l4proto { tcp, udp } accept comment "vpnmanager:tproxy-input"`.
- Autostart links: no `/etc/rc.d` link matching vpn existed; init script has no `enabled()` alias; Test Build autostart disabled.
- Persistent data hashes recorded at preflight: `settings.json 262123e1...`, `settings.candidate.json 6ca34b5d...`, `settings.confirmed.json bc2b40dd...`, `profiles.json e8437911...`, `devices.json 9e9b6e49...`, `servers.json cb77cdb2...`, `subscriptions.json 0ac3e557...`, `geodata.json bf01dc01...`, `audit.jsonl 5b262870...`. GeoData datasets empty; `/etc/vpnmanager/geodata.json` has `"datasets": []`.
- Initial removal dry-run refused (rc 8): `the owned firewall4 admission rule is still loaded; an authorized firewall reload or reboot is required before removal; these scripts do not reload the firewall`. Initial install dry-run refused (rc 4): `a different Test Build is installed: 20270102T012323Z-f334fce`.
- Owner follow-up authorization: firewall reload needed for Task 266 was authorized. A plain `fw4 reload` re-added the admission rule because firewall4 re-included the installed static payload file `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft` (SHA-256 `93067419ab56af05b0d5d42ffe245f77089e66e45b7ea0d611f9ea35d42cc9be`). To complete the authorized unload without deleting or altering owned payload, that owned include file was temporarily copied to `/tmp`, the owned path was moved aside, `fw4 check` and `fw4 reload` were run, admission absence was verified, and the include file was restored byte-for-byte (same SHA-256, owner/mode) before designated removal. No foreign resource, UCI setting, routing rule or data was changed. Log: `/home/user/work/task266-work/reload-unload.log`.
- After that unload, removal dry-run passed (rc 0) with a plan that preserves `/etc/vpnmanager/`, GeoData registry/assets, last-good snapshots, logs, runtime and locks, and deletes only owned Test Build payload; `remove-dryrun.log`.

## 3. Implementation summary and changed files

Added a distinct non-activating generated-Xray-configuration Preview with backend, RPC/ACL/ubus, UI, tests and normative docs (`1b4e1e8`); no production code changed during the follow-up router/Chrome retry:

- `internal/xray/validate.go`: pinned version constant/verifier `VerifyVersion` (Xray `26.11.9`) reusing existing `Validate` (`xray run -test -config`, temp file mode 0600, removed on success/failure).
- `internal/engine/preview.go`: `PreviewProfile` reuses the same effective compilation path as `PrepareCandidate` (settings scoping, manual pin compatibility, GeoData validation, `buildInput`, `process.Build`) and requires pinned version verification plus validation of exact unredacted bytes; no persistence or runtime mutation.
- `internal/api/preview.go`: `ProfilePreviewer`, `SetProfilePreviewer`, `profilePreview` handler, structured failure classification and display-only redaction.
- `internal/api/api.go`, `internal/api/profiles.go`: Service previewer wiring; `vpnmanager.profiles.preview` accepting `{profile}` and parsing with the same normalized-profile parser as Save; `internal/api/profiles_test.go` save-call tracking.
- `internal/engine/engine_test.go`: fake runner version/validation tracking.
- `internal/ubus/registry.go`, `registry_test.go`, `sessionauth_test.go`: register `preview` as a read method (totals 67 methods, 26 read / 36 control / 5 admin).
- `cmd/vpnmand/main.go`: `svc.SetProfilePreviewer(eng)`.
- `luci/acl.d/luci-app-vpnmanager.json`: `preview` in all three read groups.
- `luci/htdocs/luci-static/resources/view/vpnmanager/profiles.js`: distinct Builder card/button `Предпросмотр конфигурации Xray` (`vpm-builder-preview`, `vpm-builder-preview-config`), current draft serialization, RPC call, validation status and config display, and distinct error labels for invalid profile, unavailable GeoData, missing/wrong Xray, Xray rejection and internal/API errors; edits preserved on failure; separate from HAPP import preview; no Save/Apply calls.
- Tests: `internal/xray/task266_preview_test.go`, `internal/engine/task266_preview_test.go`, `internal/api/task266_preview_test.go`; `tools/luci/check-routing-editor.js` preview success/failure/no-Save/no-Apply assertions using unsaved profile name `Work Changed`.
- Normative docs updated: `analysis/11-stage2-component-contracts.md`, `analysis/12-stage2-ubus-api.md`, `analysis/23-test-plan.md` (Task 266 verification criterion), `analysis/258-phase6-iterative-router-chrome-verification-report.md` (§7.3 follow-up note), `ROADMAP.md`, new report `analysis/266-routing-profile-builder-xray-preview-report.md`.

## 4. API behavior and proof unsaved Builder input is used

- Operation: `vpnmanager.profiles.preview` (read ACL), parameter `{profile}` containing the current Builder profile object including unsaved edits. Response: `{valid, config, config_sha256, xray_version, validation{valid, tool, version, command, result, binary_version}}`; failures return structured codes/messages without secrets.
- Server path parses the supplied profile with the normalized-profile parser (same rules as Save), never substitutes stored profile data. Engine compiles the parsed supplied profile with current settings/servers/GeoData references and returns the preview.
- Host proof: API tests send changed unsaved profile data and assert the previewer receives it while stored data and revision stay unchanged and no save occurs; engine tests preview unsaved edits and assert the resulting configuration contains new unsaved values while saved profile/revision remains unchanged; LuCI `check-routing-editor.js` asserts the preview RPC carries unsaved `Work Changed` values.
- Real Chrome proof: editing `Default` without Save (name `Task266 Unsaved`, mode `selective`, default action `proxy`, domain strategy `IPOnDemand`, one `direct` rule for exact domain `preview.example`) produced three actual `vpnmanager.profiles.preview` RPC requests captured in the browser context:
  1. valid edit with 1 rule (`rule_1`, direct, `preview.example`);
  2. invalid edit with 2 rules (second `rule_2` with no matcher condition);
  3. restored valid edit with 1 rule (`rule_1`, direct, `preview.example`).
  The rendered configuration contained the unsaved `preview.example` rule and `IPOnDemand` strategy, proving current unsaved values are used. No stored profile was read as a substitute.

## 5. Compiler-path equivalence evidence

- `PreviewProfile` calls the same internal compilation functions as transactional Apply candidate preparation (`compileProfile`/settings scoping/manual pin compatibility/GeoData validation/`buildInput`/`process.Build`) and the same validation helper after pinned version verification; it does not duplicate compiler logic or use Apply/transaction staging as a shortcut.
- Engine test `Task266` compares preview output for equivalent inputs with `PrepareCandidate` output (generated bytes/config digest equivalence) and verifies the exact unredacted generated bytes are passed to Xray validation, with redaction applied only to the response copy.
- Existing protocol, domainStrategy, routing semantics, rule ordering and GeoData behavior are unchanged; no compiler changes were made outside the shared preview wrapper.
- Target evidence matches this path: Chrome Preview returned the generated Xray JSON with routing rules/strategy derived from the unsaved Builder model and validated it with the installed pinned ARM64 Xray binary.

## 6. Pinned Xray binary identity/version and actual validation results

- Pinned host Xray binary: `/home/user/work/task253-work/bin/xray-host`, SHA-256 `afd3964c6fa5088792444091ecf1cbc55b16bbde248027010ea51cff9f968763`, reports `Xray 26.11.9 (Xray, Penetrates Everything.) Custom (go1.27.5 linux/amd64)`.
- Pinned production ARM64 binary: `build/task266-test/root/usr/bin/xray`, 30015648 bytes, SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`; installed payload and manifest verify the same SHA-256.
- Real pinned host validation (not a mock) PASS: `XRAY_HOST_TEST_BIN=/home/user/work/task253-work/bin/xray-host GEODATA_REAL_ASSETS_DIR=/home/user/work/task253-work/assets go test -count=1 -run TestTask266PreviewValidatedByPinnedXrayHost -v ./internal/engine` produced config SHA-256 `e305b684508ccab9b3838a8a315e78c48fb5f1e36bdcd3ddefdeb7b7deeb044f` and `Configuration OK.` (rc 0). Log: `/home/user/work/task266-work/pinned-xray.log`.
- Real target validation PASS through the installed Test Build and real Chrome UI: the Builder displayed `Проверка Xray 26.11.9 (run -test): успешно. Xray 26.11.9 (Xray, Penetrates Everything.) Custom (go1.27.4 linux/arm64)` for the valid unsaved config (rendered redacted config length 3580 bytes; API preflight for the same edit reported `config_sha256=eaa6e582b5d81710f2eb9e3047b495eabef9679af016900ea777ab0443062dcc`). This is actual execution of pinned Xray v26.11.9 on the target, not a mock.
- Validation uses the exact generated unredacted bytes; temporary file mode 0600 and cleanup on success and genuine rejection were asserted in focused tests. Missing binary, wrong version and genuine Xray rejection are distinguished by tests. Router-side validation of the new build was performed for the valid Preview scenario; no Xray runtime process or listener was started.

## 7. Redaction and non-mutation evidence

- Redaction replaces sensitive keys (credentials, UUIDs, server addresses/hosts/SNI, keys, short IDs, headers values, tokens, paths/service names, etc.) and residual UUID patterns with `[REDACTED]` in the returned UI configuration only; validation uses unredacted bytes (host tests prove redaction changes only returned output, not validated bytes). No router address or session identifier is returned or logged.
- Real Chrome displayed the generated config as valid JSON with `[REDACTED]` for all 13 inspected sensitive fields, 0 non-redacted sensitive fields and 0 UUID-pattern matches; routing structure, `IPOnDemand`, outbounds and the `preview.example` rule stayed visible. Screenshot `03-preview-success.png` and `04-preview-invalid.png` were visually inspected and contain no credentials or UUIDs; screenshots are stored outside the repository under `/home/user/work/task266-work/screens/` and are not committed.
- Non-mutation host tests assert: preview success and failure (invalid profile, missing GeoData, binary/validation errors) do not call Save, do not start Apply/transaction, do not create/update candidate/confirmed/last-known-good/runtime config, do not start/stop/restart/reload Xray, do not mutate Policy Manager state/generation, and do not change persistent data or temp leftovers. Temporary validation files are 0600 and removed after success/failure.
- Non-mutation target evidence: Chrome RPC methods observed were only `vpnmanager.profiles.geodata_list`, `vpnmanager.profiles.list`, `vpnmanager.profiles.preview`, `vpnmanager.servers.list`, `vpnmanager.status`; no Save, Apply, Remove, Assign, transaction or operation RPC occurred. Saved profiles stayed `Restricted`/`Default` revision 1 (reload UI showed unchanged Default active); all persistent data hashes and audit hash matched before and after; service stayed with `intent=disabled`, no Xray process, no VPN nftables table, no policy IP rule, no route table 1000, no admission rule and no `/etc/rc.d` links.

## 8. Host tests and exact commands/results

All host commands ran in the committed implementation tree (`1b4e1e8`; tree clean except report commit afterward):

- `gofmt -l internal cmd tools` — no output (PASS).
- `go vet ./...` — PASS (rc 0).
- `go build ./...` — PASS (rc 0).
- `go test -count=1 -run Task266 ./internal/xray ./internal/engine ./internal/api` — PASS.
- `go test -count=1 ./internal/api ./internal/ubus ./internal/xray` — PASS.
- `go test -count=1 ./internal/policy` — PASS (earlier focused run; full run also PASS).
- `go test -count=1 ./...` — all packages PASS except the five environment-dependent `cmd/vpnmand` tests listed in §1, failing solely on `/usr/share/xray: permission denied` as uid 1000; no other failures.
- Pinned host validation test (§6) — PASS (rc 0).
- `git diff --check` — PASS.
- LuCI checks run with `/mnt/c/Program Files/nodejs/node.exe` (Node v26.13.1) against a Windows temp copy of `tools` and `luci` (Node is absent in WSL and UNC package lookup fails): `check-config-candidate.js`, `check-datetime.js`, `check-devices.js`, `check-logs.js`, `check-profile-state.js`, `check-profiles-assign.js`, `check-routing-editor.js` (PASS, includes Task 266 preview assertions), `check-rpc-contract.js`, `check-rpc-errors.js`, `check-ui-hygiene.js` — PASS.
- `check-artifacts.js` — menu/view/ACL/allowlist-source checks PASS, including `vpnmanager.profiles.preview` ACL coverage; 2 checks FAIL: `Test Build allowlist is readable` and `Test Build target mapping is readable`. These are pre-existing and unrelated to Task 266: baseline `tools/lib/common.sh` (last changed Dec 31, not modified here) lacks `testbuild_sources()`/`testbuild_target_for()` blocks expected by the script regex. Log: `/home/user/work/task266-work/check-artifacts.log`.
- No new test framework added; tests reuse existing conventions. Follow-up router/Chrome retry required no new Go or LuCI test changes.

## 9. Test Build ID, source commit, manifest and hashes

Built with `tools/build-test.sh` unchanged (no edits to build/install/remove scripts), pinned Xray v26.11.9:

- Build directory: `build/task266-test`; build command: `XRAY_BIN=/home/user/t220-sdk-backup/root/usr/bin/xray OUT=build/task266-test VERSION=0.2.0-lifecycle GOOS=linux GOARCH=arm64 CGO_ENABLED=0 GO=/usr/bin/go sh tools/build-test.sh` (rc 0).
- `BUILD_ID=20270102T093631Z-1b4e1e8`; `SOURCE_COMMIT=1b4e1e816a24a7efb40bfbe9430624b2da5a60fd`; `VERSION=0.2.0-lifecycle`; `GOOS=linux`; `GOARCH=arm64`; `CGO_ENABLED=0`; `BUILT_AT=2027-01-02T09:36:34Z`.
- Build hashes: `BUILD` `8fbe62dc5e1904133ee310164bd434a0ad6f764dee27b532c595ec38ff05cb77`; `install-manifest.txt` `41b25eec44410fb0d78b4c5c1a4c5e2cb7fba71bcfca8bcf25b92dd7427b46dc` (17 entries); `root/usr/bin/xray` `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`; `root/usr/sbin/vpnmand` `b8c73587052815624bea6cd9b5f5b7c4102d30304b329afca5df94e60996bf37`; `root/usr/libexec/vpnmanager/vpmtestctl` `9686cbb43b43cf486627e4cb0bb19383deb7ee61269a26b9c35991a63d8a1c95`; `root/www/luci-static/resources/view/vpnmanager/profiles.js` `bd2a759b71b56fb424baa3ead8141a4f6cc10b045cbed7a3c0beff1a3f0bcec7`.
- Installed manifest (`/etc/vpnmanager-test/manifest.json`, SHA-256 `bdb62aab05c794f7da216c684a63836576e012073cc7e0b810246965d176eb0c`, mode 0600): `build_id=20270102T093631Z-1b4e1e8`, `build_sha256=3ba46c3ecc22a6d4fca70275b3c086131fe6b1ff9cef42551c989224ec0acfc2`, `version=0.2.0-lifecycle`, `installed_at=2027-01-02T09:46:59Z`, `status=installed`, 17 payload files; `vpmtestctl validate-manifest` rc 0.
- Installed payload hashes/modes verified: `/usr/sbin/vpnmand` 0755 `b8c73587...`; `/usr/bin/xray` 0755 `1d2987a9...`; `/usr/libexec/vpnmanager/vpmtestctl` 0755 `9686cbb4...`; `/etc/init.d/vpnmanager` 0755 `4795e711c776100fef0d321d6775211fa5aa1c81223acab3c283368e8109cb5c`; `/www/luci-static/resources/view/vpnmanager/profiles.js` 0644 `bd2a759b...`; admission include 0644 `93067419...`.
- Build layout and installed state contain no `/etc/rc.d` startup link (autostart disabled); not an APK. Log: `/home/user/work/task266-work/build.log`.

## 10. Old build removal and new build installation results

PASS after owner-authorized firewall reload and controlled unload of the owned admission include:

- Old Test Build `20270102T012323Z-f334fce` removed with ordinary `tools/test-remove.sh` (no `--all`, no data deletion) after dry-run rc 0 and `fw4` admission absence. Removal rc 0; log `/home/user/work/task266-work/remove.log`. Post-remove state: old manifest gone, payload files and admission include gone, service stopped/inactive, no Xray process, no rc links, admission absent, all data hashes unchanged (`post-remove-state.log`).
- New Test Build `20270102T093631Z-1b4e1e8` installed with designated `tools/test-install.sh` after dry-run rc 0. Install rc 0; log `/home/user/work/task266-work/install.log`. Installer reported `service was not started, autostart was not enabled, firewall was not reloaded`; post-install state: manifest valid, payload hashes/modes match, service inactive/stopped, no process, no rc links, admission absent, data hashes unchanged (`post-install-state.log`).
- VPN Manager was then started explicitly only for authorized Chrome/UI verification (`/etc/init.d/vpnmanager start`, pre-existing intent `disabled`): service running, `vpnmand` PID 2193, no Xray process, only `inet fw4` table, default IP rules, admission absent, no rc links. After Chrome verification, VPN Manager was stopped (`/etc/init.d/vpnmanager stop`): status `inactive`/`STOPPED`, no processes. No activation, Apply, Xray start, firewall reload after install, routing/DNS/UCI/conntrack change, subscription update, GeoData download, traffic test or reboot occurred.

## 11. Persistent-data preservation

No persistent data changed across reload, removal, install, Chrome Preview or stop. Hashes were identical at initial preflight, before removal, after removal, after install, after Chrome and after final stop:

- `settings.json 262123e1b9001251a864e9981e83ac4b4017101bda1ee6d85de835a75058c6a0`
- `settings.candidate.json 6ca34b5d8b47155c550ee1cddd959c0697a6bade5b49c0547b4f4d9920870379` (historical stale `intent=enabled`, untouched)
- `settings.confirmed.json bc2b40dda2961e3c77cfb3ef8f0673d19ac1c55865902c72faa3dfd8e682c55d`
- `profiles.json e84379118c7884c7423e5499c2ccbf59f6186dec44322666f34ec3f2092a04d9`
- `devices.json 9e9b6e4926ec61d0c388ae2d882ea79a87f934f64868fcd94c8c283d31b7b9b6`
- `servers.json cb77cdb2d76f8aa788da93a6e926c8bb59a2a50fb624fb9c22b3137223dbff78`
- `subscriptions.json 0ac3e557df9a7bc78aa5fd2d158790dd498e5164863bd3ec1212ceebfd6fa975`
- `geodata.json bf01dc01bb8586d8c3e52b38d1669713cced941757a9d0b74edb9b762ee9f265` (empty dataset registry preserved)
- `audit.jsonl 5b262870f6ba874f207e7486f0068d28deaeef94e5c9743f2c4e8eec6890fb56`

Profiles remained `Restricted` and `Default` at revision 1; active profile remained `prf_default`; server assignments empty and unchanged; `intent=disabled`.

## 12. Real Chrome version, scenarios, results, errors and redacted screenshot/log references

- Browser: real Google Chrome `Chrome/159.0.8154.113` installed on Windows, headless with a fresh temporary profile, Puppeteer-core from the existing project workflow, and a temporary authenticated rpcd session (per-method ubus grants from installed ACL, access groups, username/token set) that was destroyed after the run.
- Result: PASS. Evidence: `/home/user/work/task266-work/preview-results.json` (redacted: profile summaries only, no session ID or credentials), screenshots `/home/user/work/task266-work/screens/01-open.png` through `06-reloaded-unchanged.png` (not committed to repository; inspected `03-preview-success.png` and `04-preview-invalid.png` for redaction).
- Scenario results:
  1. Profiles page opened in Chrome — PASS (`VPN Manager: профили`, rows `Restricted` and `Default` revision 1, `Default` active).
  2. Builder opened for `Default` and editor worked — PASS.
  3. Meaningful unsaved edit made without Save (name `Task266 Unsaved`, mode `selective`, default `proxy`, strategy `IPOnDemand`, rule 1 `direct` exact domain `preview.example`) — PASS.
  4. Generated-Xray-config Preview ran — PASS.
  5. Request used current unsaved values — PASS (captured RPC request body profile: `Task266 Unsaved`, `selective`, `proxy`, `IPOnDemand`, rule 1 direct `preview.example`).
  6. Redacted generated Xray config displayed — PASS (valid JSON, 13 sensitive fields all `[REDACTED]`, 0 non-redacted, 0 UUID patterns, rule/strategy/outbounds visible).
  7. Actual pinned Xray v26.11.9 validation displayed — PASS (`Проверка Xray 26.11.9 (run -test): успешно. Xray 26.11.9 (Xray, Penetrates Everything.) Custom (go1.27.4 linux/arm64)`).
  8. Invalid input (`rule_2` added with no matcher condition) produced a useful error and preserved unsaved edits — PASS (`Ошибка предпросмотра (Неверный профиль или правило): VM_ERR_VALIDATION: ... rule 2 (rule_2) ... rule has no matcher condition`; editor kept name/mode/strategy and both rules; validation text said Xray check failed and edits preserved in editor; config empty).
  9. Restored valid input (removed invalid rule) and ran Preview successfully again — PASS (same success status/validation, redacted config with `preview.example` and `IPOnDemand`).
  10. Preview did not invoke Save or Apply — PASS (observed RPC methods only `vpnmanager.profiles.geodata_list`, `vpnmanager.profiles.list`, `vpnmanager.profiles.preview`, `vpnmanager.servers.list`, `vpnmanager.status`; no save/apply/assign/remove/transaction).
  11. Saved profile data and revision unchanged — PASS (profiles.json hash unchanged; Chrome page reload showed original `Default` revision 1 active and no `Task266 Unsaved` profile).
  12. Active profile, server assignments, VPN intent, Xray process and Policy Manager state unchanged — PASS (`settings.json` hash and `intent=disabled`/`active_profile_id=prf_default` unchanged; assignments empty; no Xray PID; no policy/eval state change; audit hash unchanged).
  13. Preview did not start Xray or interception — PASS (no Xray process, only `inet fw4`, no admission rule, no `inet vpnmanager` table, default IP rules, no route table 1000).
  14. No unexpected browser console errors, page errors or failed requests — PASS (all lists empty; no dialogs).
- Canonical RoscomVPN `DEFAULT.JSON`: not run in Chrome because router GeoData datasets remain empty (`/etc/vpnmanager/geodata.json` `datasets: []`; `/usr/share/xray` empty) and Task 266 forbids GeoData downloads/changes. The successful end-to-end Preview used the valid built-in `Default` profile edited as above; HAPP import preview is a separate feature and was not used as evidence.

## 13. Final router state: installed build, service, intent, Xray, interception and autostart

Verified by read-only final check (`/home/user/work/task266-work/final-state.log`):

- Installed build: Test Build `20270102T093631Z-1b4e1e8` (source `1b4e1e816a24a7efb40bfbe9430624b2da5a60fd`), manifest valid rc 0, 17 payload files matching hashes/modes.
- Service: VPN Manager stopped (`/etc/init.d/vpnmanager status` = `inactive`); no `vpnmand` or Xray process.
- Intent: `disabled`; active profile `prf_default`; profiles `Restricted`/`Default` revision 1.
- Xray: not running; not started by this task.
- Interception: inactive; only `table inet fw4` exists, no owned admission rule (`ADMISSION_ABSENT`), no `inet vpnmanager` table, default IP rules, no route table 1000.
- Autostart: no matching `/etc/rc.d` links; unchanged/disabled.
- Cleanup: temporary authenticated rpcd session destroyed (only unauthenticated session remains); router `/tmp/vpm266*`/`/tmp/t266*` staging removed; Windows browser temp removed; persistent data hashes unchanged (§11).

## 14. Skipped checks, limitations and unresolved risks

- Canonical RoscomVPN `DEFAULT.JSON` Chrome Preview was not run because required GeoData is unavailable on the router and Task 266 forbids downloading or altering GeoData. The successful Chrome scenario used a valid unsaved edit of the built-in `Default` profile; this is not evidence for RoscomVPN category/GeoData preview.
- No Apply/activation, VPN intent enable, Xray runtime start, policy/nftables/routing/firewall/DNS/conntrack mutation (other than owner-authorized admission-rule unload reload), subscription update, GeoData download, traffic test, reboot or APK was performed.
- The owner-authorized firewall reload initially re-added the admission rule due to the installed static include; the owned include file was temporarily moved aside and restored byte-for-byte before ordinary removal. This controlled step was necessary to satisfy `test-remove.sh` admission-absent preflight; it touched no foreign resource and preserved all data.
- `check-artifacts.js` has 2 pre-existing allowlist-block failures unrelated to Task 266 (§8); full Go suite has the documented 5 environment-dependent `cmd/vpnmand` permission failures.
- Pinned host Xray result (`e305...`) and target ARM64 pinned Xray Preview result (`eaa6...`/Chrome validation) are separate evidence; router validation covers the valid Preview scenario, while host tests cover rejection/missing/wrong-binary cases and temp-file cleanup.
- No independent audit, hardware/owner acceptance or Phase 6 acceptance is claimed.
- No router address, credentials, UUIDs, subscription URLs, server addresses or session identifiers are included in this report; no screenshots were committed.

## 15. Status fields

- Implemented: PASS
- Host-tested: PASS (with documented environment/pre-existing failures in §8)
- Pinned-Xray-validated: PASS (real pinned v26.11.9 host validation and real target ARM64 validation through Chrome Preview)
- Built: PASS (`20270102T093631Z-1b4e1e8`, source `1b4e1e816a24a7efb40bfbe9430624b2da5a60fd`)
- Installed: PASS (old `20270102T012323Z-f334fce` removed; new build installed)
- Router-verified: PASS (replacement, manifest/payload/autostart, data preservation and final state; no traffic test)
- Chrome-tested: PASS (real Chrome 159.0.8154.113 against installed router build; scenarios 1–14 PASS)
- Independently audited: NOT PERFORMED
- Hardware-tested: NOT PERFORMED
- Owner-accepted: NOT CLAIMED

Phase 6: NOT ACCEPTED.

READY FOR OWNER REVIEW
