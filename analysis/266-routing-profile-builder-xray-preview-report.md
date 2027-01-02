# Task 266 — Routing Profile Builder Xray Configuration Preview, Test Build Replacement and Chrome Verification

Date: 2027-01-02
Workspace: `work` branch, repository `vvidomina/vpn-manager-openwrt` (WSL worktree `/home/user/work/vpn-manager-openwrt`).
Conclusion: **NOT READY**.

## 1. Starting branch, HEAD, worktree and baseline

- Starting branch: `work`; HEAD `8568a6f064e49f7af8357c67b5620c3bd2b2c433` (`origin/work` identical); worktree clean.
- `main` and `origin/main`: `4ce3471c5468049f7b92ef388629e0520783b4af` (unchanged, not pushed).
- Baseline sources inspected: `AGENTS.md`, `ROADMAP.md`, `analysis/258-phase6-iterative-router-chrome-verification-report.md` §7.3 (the Builder lacked a distinct generated-Xray-configuration Preview and `vpnmanager.profiles` lacked the operation), Task 257/261–265 reports, API/component contracts, architecture, data models, requirements and test plan, and actual `internal/profiles`, `internal/xray`, `internal/engine`, `internal/api/profiles.go` and LuCI Profiles/Builder view.
- Preserved constraints: pinned Xray v26.11.9; Profile Manager owns profile data/validation; Xray Manager owns generated configuration/validation; Policy Manager owns runtime policy/interception; Preview reuses the effective Apply compiler path; transactional Apply and revised D-56 semantics unchanged; Preview is not Apply; no DNS Manager or router-global DNS behavior.
- Baseline known environment issue: full Go suite has five environment-dependent `cmd/vpnmand` failures because the test daemon (uid 1000) cannot create `/usr/share/xray` on this host (`TestFirstStartPublishesSettings`, `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204EmptyUbusWithDisabledIntentPreservesDiagnosticStartup`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown`).
- Implementation commit: `1b4e1e816a24a7efb40bfbe9430624b2da5a60fd` (`feat: add non-activating Builder Xray config preview`).

## 2. Actual installed router Test Build identity and preflight results

Preflight was read-only except staging disposable copies to `/tmp` for the two dry-run plans; no VPN/service/firewall/routing/UCI/data state was changed. Evidence logs: `/home/user/work/task266-work/preflight.log`, `remove-dryrun.log`, `install-dryrun.log`.

- Actual installed build (verified, not assumed from Task 263): manifest `/etc/vpnmanager-test/manifest.json` has `build_id=20270102T012323Z-f334fce`, `build_sha256=d9b111f1e18549159d2ebd1303303614e9de9dbc0c52f5e756fc0fba7f042e92`, `version=0.2.0-lifecycle`, `installed_at=2027-01-02T01:44:16Z`, `status=installed`; `vpmtestctl validate-manifest` returned rc 0; checked payload SHA-256 hashes matched the manifest.
- Service/process: `/etc/init.d/vpnmanager status` = `running`; `vpnmand` PID 28845 (`/usr/sbin/vpnmand -config /etc/vpnmanager/settings.json ...`); no Xray process.
- VPN intent: `/etc/vpnmanager/settings.json` has `"intent": "disabled"`, `active_profile_id=prf_default`. Historical stale `settings.candidate.json` has `intent=enabled`; confirmed snapshot exists (`snapshot_id=lg-ca917a...`, `transaction_id=op-22`, `policy_generation=26`, `committed_at=2027-01-02T02:13:47Z`).
- Interception/nftables/routing: only `inet fw4` table exists; no `inet vpnmanager` table, no owned policy IP rule/route table 1000. The owned firewall4 admission rule is loaded in `inet fw4 input`:
  `meta mark 0x00001000 iifname "br-lan" meta l4proto { tcp, udp } accept comment "vpnmanager:tproxy-input"`.
- Autostart links: no `/etc/rc.d` link matching vpn exists (`no_rc_links`); init script has no `enabled()` alias; Test Build autostart remains disabled.
- Persistent data hashes recorded at preflight: `settings.json 262123e1...`, `settings.candidate.json 6ca34b5d...`, `settings.confirmed.json bc2b40dd...`, `profiles.json e8437911...`, `devices.json 9e9b6e49...`, `servers.json cb77cdb2...`, `subscriptions.json 0ac3e557...`, `geodata.json bf01dc01...`, `audit.jsonl 5b262870...`. GeoData datasets empty; `/etc/vpnmanager/geodata.json` has `"datasets": []`.
- Removal dry-run: `tools/test-remove.sh --dry-run` refused with rc 8:
  `vpnmanager-test: ERROR: the owned firewall4 admission rule is still loaded; an authorized firewall reload or reboot is required before removal; these scripts do not reload the firewall`.
- Install dry-run: after staging the new build payload to disposable `/tmp/vpm266-src`, `tools/test-install.sh --dry-run` refused with rc 4:
  `vpnmanager-test: ERROR: a different Test Build is installed: 20270102T012323Z-f334fce` (expected until ordinary removal succeeds).
- Offline recovery analysis: replacement did not start. If it had passed preflight, ordinary removal preserves `/etc/vpnmanager`, stops only the owned service, and refuses on retained admission/firewall residue; install creates payload without `/etc/rc.d`; the daemon with `intent=disabled` does not start Xray or interception; SSH/uhttpd/rpcd management access was not touched; shutdown remains `/etc/init.d/vpnmanager stop`. Because removal dry-run refused, no stop/remove/install/start/reload was attempted, in line with the instruction not to improvise a firewall reload/reboot or disable intent.
- Disposable `/tmp/vpm266-tools` and `/tmp/vpm266-src` staged for dry-runs were removed; router temp check returned `router_tmp_clean`.

## 3. Implementation summary and changed files

Added a distinct non-activating generated-Xray-configuration Preview with backend, RPC/ACL/ubus, UI, tests and normative docs (`1b4e1e8`):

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
- Normative docs: `analysis/11-stage2-component-contracts.md`, `analysis/12-stage2-ubus-api.md`, `analysis/23-test-plan.md` (Task 266 verification criterion), `analysis/258-phase6-iterative-router-chrome-verification-report.md` (historical-preserving Task 266 status note), `ROADMAP.md`, new report `analysis/266-routing-profile-builder-xray-preview-report.md`.

## 4. API behavior and proof unsaved Builder input is used

- Operation: `vpnmanager.profiles.preview` (read ACL), parameters `{profile}`, where `profile` is the current Builder profile object including unsaved edits. Response: `{valid, config, config_sha256, xray_version, validation{valid, tool, version, command, result, binary_version}}`; failures return structured codes/messages without secrets.
- Server path parses the supplied profile with the normalized-profile parser (same rules as Save), never substitutes stored profile data. Engine compiles the parsed supplied profile with current settings/servers/GeoData references and returns the preview.
- Proof: API tests with a recording previewer send a changed unsaved profile and assert the previewer receives the unsaved name/rules while the stored profile remains unchanged and no save call occurs. Engine tests preview unsaved edits and assert the resulting configuration contains the new unsaved values while the saved profile/revision remains unchanged. LuCI `check-routing-editor.js` edits the form without Save and asserts the preview request carries the unsaved `Work Changed` values.
- Equivalent full RoscomVPN canonical DEFAULT.JSON preview was not exercised in Chrome because replacement was blocked; canonical fixtures/HAPP behavior remain as previously recorded (Task 263/265) and the preview path has no HAPP-specific compiler behavior.

## 5. Compiler-path equivalence evidence

- `PreviewProfile` calls the same internal compilation functions as transactional Apply candidate preparation (`compileProfile`/settings scoping/manual pin compatibility/GeoData validation/`buildInput`/`process.Build`) and the same validation helper after pinned version verification; it does not duplicate compiler logic or use Apply/transaction staging as a shortcut.
- Engine test `Task266` compares preview output for equivalent inputs with `PrepareCandidate` output (generated bytes/config digest equivalence) and verifies the exact unredacted generated bytes are passed to Xray validation, with redaction applied only to the response copy.
- Existing protocol, domainStrategy, routing semantics, rule ordering and GeoData behavior are unchanged; no compiler changes were made outside the shared preview wrapper.

## 6. Pinned Xray binary identity/version and actual validation results

- Pinned host Xray binary: `/home/user/work/task253-work/bin/xray-host`, SHA-256 `afd3964c6fa5088792444091ecf1cbc55b16bbde248027010ea51cff9f968763`, reports `Xray 26.11.9 (Xray, Penetrates Everything.) Custom (go1.27.5 linux/amd64)`.
- Pinned production ARM64 binary: `build/task266-test/root/usr/bin/xray`, 30015648 bytes, SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` (matches the pinned binary recorded for Task 262/263).
- Real pinned host validation (not a mock) PASS: `XRAY_HOST_TEST_BIN=/home/user/work/task253-work/bin/xray-host GEODATA_REAL_ASSETS_DIR=/home/user/work/task253-work/assets go test -count=1 -run TestTask266PreviewValidatedByPinnedXrayHost -v ./internal/engine` produced config SHA-256 `e305b684508ccab9b3838a8a315e78c48fb5f1e36bdcd3ddefdeb7b7deeb044f` and output `Configuration OK.` (rc 0). Log: `/home/user/work/task266-work/pinned-xray.log`.
- Validation uses the exact generated unredacted bytes; temporary file mode 0600 and cleanup on success and genuine rejection were asserted in focused tests. Missing binary, wrong version and genuine Xray rejection are distinguished by tests; fake runner results are not treated as pinned-Xray validation evidence.
- Router-side pinned validation was NOT PERFORMED because the new Test Build was not installed and no router mutation was authorized/possible.

## 7. Redaction and non-mutation evidence

- Redaction replaces sensitive keys (credentials, UUIDs, server addresses/hosts/SNI, keys, short IDs, headers values, tokens, paths/service names, etc.) and residual UUID patterns with `[REDACTED]` in the returned UI configuration only; validation uses the unredacted bytes (tested: redacted response omits secrets and changes only the returned output, not validated bytes). No router address or session identifier is returned or logged.
- Non-mutation tests assert: preview success and failure (invalid profile, missing GeoData, binary/validation errors) do not call Save, do not start Apply/transaction, do not create/update candidate/confirmed/last-known-good/runtime config, do not start/stop/restart/reload Xray (runner lifecycle call counts remain zero), do not mutate Policy Manager state/generation, and do not change persistent data or temp leftovers. Handler tests use nil mutation dependencies and assert previewer is the only call. Temporary validation files are 0600 and removed after success/failure.

## 8. Host tests and exact commands/results

All commands run in the committed tree (implementation commit `1b4e1e8`; tree clean except report commit afterward):

- `gofmt -l internal cmd tools` — no output (PASS).
- `go vet ./...` — PASS (rc 0).
- `go build ./...` — PASS (rc 0).
- `go test -count=1 -run Task266 ./internal/xray ./internal/engine ./internal/api` — PASS.
- `go test -count=1 ./internal/api ./internal/ubus ./internal/xray` — PASS.
- `go test -count=1 ./internal/policy` — PASS (earlier focused run; full run also PASS).
- `go test -count=1 ./...` — all packages PASS except the five environment-dependent `cmd/vpnmand` tests listed in §1, failing solely on `/usr/share/xray: permission denied` as uid 1000; no other failures.
- Pinned host validation test (§6) — PASS (rc 0).
- `git diff --check` — PASS.
- LuCI checks run with `/mnt/c/Program Files/nodejs/node.exe` (Node v26.13.1) against a Windows temp copy of `tools` and `luci` (needed because Node is absent in WSL and UNC package lookup fails): `check-config-candidate.js`, `check-datetime.js`, `check-devices.js`, `check-logs.js`, `check-profile-state.js`, `check-profiles-assign.js`, `check-routing-editor.js` (PASS, includes Task 266 preview assertions), `check-rpc-contract.js`, `check-rpc-errors.js`, `check-ui-hygiene.js` — PASS.
- `check-artifacts.js` — menu/view/ACL/allowlist-source checks PASS, including `vpnmanager.profiles.preview` ACL coverage; 2 checks FAIL: `Test Build allowlist is readable` and `Test Build target mapping is readable`. These are pre-existing and unrelated to Task 266: the baseline `tools/lib/common.sh` (last changed Dec 31, not modified here) has no `testbuild_sources()`/`testbuild_target_for()` blocks that the script's regex expects. Log: `/home/user/work/task266-work/check-artifacts.log`.
- No new test framework added; tests reuse existing conventions.

## 9. Test Build ID, source commit, manifest and hashes

Built with `tools/build-test.sh` unchanged (no edits to build/install/remove scripts), pinned Xray v26.11.9:

- Build directory: `build/task266-test`; build command: `XRAY_BIN=/home/user/t220-sdk-backup/root/usr/bin/xray OUT=build/task266-test VERSION=0.2.0-lifecycle GOOS=linux GOARCH=arm64 CGO_ENABLED=0 GO=/usr/bin/go sh tools/build-test.sh` (rc 0).
- `BUILD_ID=20270102T093631Z-1b4e1e8`; `SOURCE_COMMIT=1b4e1e816a24a7efb40bfbe9430624b2da5a60fd`; `VERSION=0.2.0-lifecycle`; `GOOS=linux`; `GOARCH=arm64`; `CGO_ENABLED=0`; `BUILT_AT=2027-01-02T09:36:34Z`.
- Hashes: `BUILD` `8fbe62dc5e1904133ee310164bd434a0ad6f764dee27b532c595ec38ff05cb77`; `install-manifest.txt` `41b25eec44410fb0d78b4c5c1a4c5e2cb7fba71bcfca8bcf25b92dd7427b46dc` (17 entries); `root/usr/bin/xray` `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`; `root/usr/sbin/vpnmand` `b8c73587052815624bea6cd9b5f5b7c4102d30304b329afca5df94e60996bf37`; `root/usr/libexec/vpnmanager/vpmtestctl` `9686cbb43b43cf486627e4cb0bb19383deb7ee61269a26b9c35991a63d8a1c95`; `root/www/luci-static/resources/view/vpnmanager/profiles.js` `bd2a759b71b56fb424baa3ead8141a4f6cc10b045cbed7a3c0beff1a3f0bcec7`.
- Build layout contains no `/etc/rc.d` startup link (autostart disabled); not an APK. Build log: `/home/user/work/task266-work/build.log`.

## 10. Old build removal and new build installation results

NOT PERFORMED. Preflight aborted before any router mutation because the loaded owned firewall4 admission rule makes ordinary removal refuse (`remove-dryrun_rc=8`), and Task 266 authorizes neither firewall reload nor reboot and forbids improvising workarounds. Therefore:

- Old build `20270102T012323Z-f334fce` was not removed.
- New build `20270102T093631Z-1b4e1e8` was not installed (install dry-run additionally refused with `a different Test Build is installed` because removal had not happened).
- VPN Manager was not stopped, started, restarted or reconfigured; no Xray/interception/Policy/nftables/routing/DNS/UCI/conntrack operation occurred.

## 11. Persistent-data preservation

No persistent data changed. Preflight and post-check hashes are identical for all recorded files: `settings.json 262123e1b9001251a864e9981e83ac4b4017101bda1ee6d85de835a75058c6a0`, `settings.candidate.json 6ca34b5d8b47155c550ee1cddd959c0697a6bade5b49c0547b4f4d9920870379`, `settings.confirmed.json bc2b40dda2961e3c77cfb3ef8f0673d19ac1c55865902c72faa3dfd8e682c55d`, `profiles.json e84379118c7884c7423e5499c2ccbf59f6186dec44322666f34ec3f2092a04d9`, `devices.json 9e9b6e4926ec61d0c388ae2d882ea79a87f934f64868fcd94c8c283d31b7b9b6`, `servers.json cb77cdb2d76f8aa788da93a6e926c8bb59a2a50fb624fb9c22b3137223dbff78`, `subscriptions.json 0ac3e557df9a7bc78aa5fd2d158790dd498e5164863bd3ec1212ceebfd6fa975`, `geodata.json bf01dc01bb8586d8c3e52b38d1669713cced941757a9d0b74edb9b762ee9f265`, `audit.jsonl 5b262870f6ba874f207e7486f0068d28deaeef94e5c9743f2c4e8eec6890fb56`.

## 12. Real Chrome version, scenarios, results, errors and redacted screenshot/log references

- Windows Google Chrome installed version: `159.0.8154.113`.
- Real Google Chrome verification against the newly installed Test Build: **NOT PERFORMED**. The new build was not installed because replacement was blocked at preflight (§2, §10). Host DOM/stub checks are not browser evidence and are not claimed as such.
- Scenarios 1–14 (open Profiles, Builder editor, unsaved edit, Preview, current unsaved values, redacted display, pinned validation result, invalid input error/preservation, restore/success, no Save/Apply, unchanged saved data/revision, unchanged active/intent/Xray/Policy, no Xray/interception, clean console/requests): NOT EXECUTED; no results, browser console/page errors or failed requests were observed because no browser session was run, and no screenshots or browser logs were created. No secret-bearing screenshots/logs were committed.
- Canonical RoscomVPN DEFAULT.JSON Chrome scenario: NOT EXECUTED on target (GeoData on router remains empty; no download/alteration performed).

## 13. Final router state: installed build, service, intent, Xray, interception and autostart

Verified by read-only post-check after aborting replacement (log `/home/user/work/task266-work/final-router-state.log`):

- Installed build: unchanged `20270102T012323Z-f334fce`, manifest validates rc 0.
- Service: `vpnmand` still running (pre-existing PID 28845); not stopped or restarted by this task.
- Intent: `disabled` (`settings.json`); active profile unchanged `prf_default`; stale candidate snapshot left untouched.
- Xray: not running; no Xray process started.
- Interception: inactive; only `inet fw4` exists, containing the pre-existing owned admission rule `meta mark 0x00001000 ... comment "vpnmanager:tproxy-input"`; no VPN nft table/ip rule/route table created.
- Autostart: no matching `/etc/rc.d` links; unchanged.
- Persistent data hashes unchanged (§11); temporary `/tmp/vpm266*` router staging removed.

## 14. Skipped checks, limitations and unresolved risks

- Router replacement (ordinary removal, install, service start for verification, stop), target pinned-Xray validation and mandatory real Chrome verification are NOT PERFORMED, blocked by the loaded owned firewall4 admission rule and the Task 266 prohibition on firewall reload/reboot. Owner direction is required to authorize an `fw4 reload` window or reboot, or another approved resolution, before retry.
- Pre-existing router state notes: stale `settings.candidate.json` with `intent=enabled`, confirmed snapshot/last-good/runtime Xray data from earlier tasks, and a running `vpnmand` PID 28845; none were modified.
- `check-artifacts.js` has 2 pre-existing allowlist-block failures unrelated to Task 266 (§8); full Go suite has the documented 5 environment-dependent `cmd/vpnmand` permission failures.
- Pinned-Xray validation evidence is host-only (real pinned binary on host); router/ARM64 execution of the new build was not possible.
- No independent audit, hardware test, owner acceptance or Phase 6 acceptance is claimed.
- No router address, credentials, UUIDs, subscription URLs, server addresses or session identifiers are included in this report; no screenshots were produced.

## 15. Status fields

- Implemented: PASS
- Host-tested: PASS (with documented environment/pre-existing failures in §8)
- Pinned-Xray-validated: HOST PASS (real pinned v26.11.9 validation of exact unredacted bytes); ROUTER NOT TESTED
- Built: PASS (`20270102T093631Z-1b4e1e8`, source `1b4e1e816a24a7efb40bfbe9430624b2da5a60fd`)
- Installed: NOT PERFORMED (old build `20270102T012323Z-f334fce` remains installed)
- Router-verified: NOT PERFORMED
- Chrome-tested: NOT PERFORMED
- Independently audited: NOT PERFORMED
- Hardware-tested: NOT PERFORMED
- Owner-accepted: NOT CLAIMED

Phase 6: NOT ACCEPTED.

NOT READY
