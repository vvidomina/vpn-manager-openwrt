# Task 165-F1 — Independent Audit Report

**Date:** 20.12.2026. **Branch:** `work`. **Audited base HEAD:** `2982b6f828857469fa483f8505d4274f987409fa`. **`main` / `origin/main`:** `4652df690ad83a3323c0f4e9ad917ddf88a85d6f` (unchanged).

**Audit recommendation: BLOCKED — Phase 4 is not ready for owner acceptance because C-11 remains an open Major platform blocker requiring an owner decision.**

## 1. Audit scope and method

This audit was performed as a separate review pass over the Task 165-F1 working tree, the affected normative documents, the evidence records and the actual target evidence. It did not rely on the completion statement alone. Reviewed:

- `analysis/167-task165-f1-completion-report.md` and its cross-references to `analysis/165`, `analysis/166`.
- `analysis/141-phase4-target-evidence-matrix.md`, `analysis/23-test-plan.md`, `ROADMAP.md`, `analysis/00-README.md`.
- Exact product configuration and structural diff, browser JSON/HTML evidence, W-03 variant outputs, C-14 output, C-11 source/doc extracts, router cleanup output and host check results.
- Host commands: WSL2 Go focused tests, WSL2 package hook test, Windows LuCI artifact check, `git diff --check`.

## 2. Findings

### Critical

None.

### Major

| ID | Finding | Evidence / impact | Status |
|---|---|---|---|
| M-165F1-01 (existing M-165-02 / C-11) | Original C-11 unsafe-removal requirement cannot be satisfied on installed OpenWrt 25.12.6 `apk-tools 3.0.5`. | Exact source `src/database.c:3222–3230` calls `pre-deinstall` at line 3227 and ignores its return; `src/package.c:738–815` sets `broken_script=1` and returns 1; purge proceeds through file removal, `post-deinstall`, database uninstall and returns 0. OpenWrt package docs promise abort via `prerm` false, while `apk-package(5)` makes no abort promise. Task 165 target cases showed refusal exit 1 ignored, files removed, rc 0, data preserved, no orphan killed. No supported package-script cancellation mechanism exists; apk-tools change is prohibited and none was made. C-11 remains **FAIL on target**; Option A cannot meet original wording; recommendation is Option C revised wording + Option B residual-risk acceptance. | **Open Major platform blocker — owner decision required**. No product code defect. |
| M-165F1-02 | Acceptance criteria 11/12 remain unmet while C-11 is open. | Criterion 11 allows PASS only if all mandatory Phase 4 criteria are PASS or owner-approved; criterion 12 requires no open Major audit finding. C-11 is not PASS and M-165F1-01 remains open, so READY FOR OWNER ACCEPTANCE is not allowed. | **Open — drives BLOCKED recommendation** |

### Minor

| ID | Finding | Status |
|---|---|---|
| m-165F1-01 | Clean stopped-package `apk del` printed `* Command failed: ubus call service delete { "name": "vpnmanager" } (Not found)` from the pre-deinstall hook because procd's instance was already absent; overall removal rc 0, files/cron removed, data preserved. Cosmetic output, no functional impact. | Documented; no code change needed |
| m-165F1-02 | No numeric W-03 CPU/RAM/cycle acceptance threshold is approved; measurements are recorded and threshold is OUT OF PHASE/open, not invented. | Documented; owner open question |
| m-165F1-03 | F1 did not repeat earlier Task 165 Minor (init start rc 0 on symlinked runtime dir) or repeated upgrade matrix; no related code changed and no new regression evidence. | Reused from Task 165; no new defect |

No new product code defect was found. No code, package or LuCI source changed, so no code fix/test update was required. The two earlier Task 165 Major gaps M-165-01 (fail-closed traffic untestable) and M-165-03 (C-14 scenario 154/current-build UI/W-03 gaps) are closed by F1 evidence; C-11 (M-165-02/M-165F1-01) remains open.

## 3. Independent verification of evidence

### Fail-closed test
- Original product config SHA-256 `cbdc29ae07af266da8ba6ad056fb78a0a3dd19f75ac6878e52f26d8be65cb6bd` (3169 B); test copy SHA-256 `e307d015580664e38b90abf3b02b7ed344ee5acc31bd00c8c7771bd78bacf14d` (3372 B).
- Independent reading of the JSON confirms `inbounds: []` in the product config and exactly one object at `/inbounds/0` in the test copy: tag `vpm165f1-test-socks`, listen `127.0.0.1`, port `10810`, protocol `socks`, `auth:noauth`, `udp:false`. All other top-level sections/values match; no routing/fallback/server change.
- Captured output files confirm healthy curl HTTP 200 and egress `45.136.116.241` LT/VNO vs direct `178.66.70.101` RU/DME; access log `[vpm165f1-test-socks -> srv-srv-3f780010a56f]`.
- Blocked run output confirms exact endpoint block `45.136.116.241` tcp/udp 443 only, curl rc 35/HTTP 000/0.034 s, access log `[vpm165f1-test-socks -> blackhole]`, direct test-destination counter `packets 0 bytes 0`, no conntrack entry, Xray PID 13352 alive in both blocked and recovery outputs.
- Recovery output confirms probes at epoch 1797712465 alive 250/251/360 ms, curl HTTP 200 0.522 s VPN egress, access log server tag, counter 0, same PID 13352.
- Later product recovery output confirms epoch 1797731240 `state=ok`, all three fresh/alive, delays 207/227/231, PID 15481; browser `d-recovery-final` JSON HTTP 200, expected present, forbidden absent, zero errors.
- Evidence supports the acceptance claim; no secrets are included in the report.

### C-11 source/documentation conclusions
- Exact installed source lineage verified: OpenWrt `package/system/apk/Makefile` `PKG_VERSION=3.0.5`, `PKG_RELEASE=3`, `PKG_SOURCE_VERSION=b5a31c0d865342ad80be10d68f1bb3d3ad9b0866` matches tag v3.0.5; patches 0001/0002/0010/0011/0100 do not touch deinstall code.
- Independent line check of local exact-source extract confirms 3.0.5 `database.c:3222–3230` ignores `apk_ipkg_run_script(...PRE_DEINSTALL...)` return at line 3227 and proceeds through purge/post-deinstall/uninstall. 3.0.8 has the same ignored call at line 3224 (context only; not used as proof for installed 3.0.5).
- `package.c:738–815` sets `broken_script=1` and returns 1 on script failure; `commit.c:480–499` errors are from `apk_db_install_pkg` return, with `broken_script` read at line 482 only for reinstall gating. The pre-deinstall error is not propagated for purge.
- `apk-package(5)` lists `pre-deinstall` and `post-deinstall` without promising abort on non-zero; OpenWrt Wiki `Creating packages` / `Package/prerm` says to abort removal the script returns false; `include/package-pack.mk` maps `prerm` to `pre-deinstall`. This supports the report's conclusion: discrepancy between OpenWrt documentation and exact apk-tools 3.0.5 implementation, not a documented apk-tools limitation.
- Option A cannot satisfy the original C-11 cancellation guarantee; Option B/C residual risk and exact proposed wording are stated; no risk acceptance is assumed; owner decision is explicitly required. The report confirms no apk-tools modification and no new target purge experiment.
- No package lifecycle code changed; existing host prerm test passes 70/70.

### C-14
- `c14-final-3600.out` records old PID 13299 with `/proc/13299/stat` start time `66828251`, uptime `688144.30`, procd respawn `{threshold:3600, timeout:5, retry:5}`, kill at epoch 1797731378, respawn after 5 s to PID 15718 at epoch 1797731383, stable at epoch 1797731390 with only PID 15718, Xray none, `DISABLED_BY_USER`, `engine_down:true`, log showing intent disabled and objects registered. Stable runtime from epoch 1797711516 to 1797731378 is 19,862 s > 3600 s. Five rapid kills are recorded in the temporary `c14-kills.log` evidence and Task 165 scenario 153 exhaustion/recovery is reused. This proves the reset condition and recovery without duplicate or loop; audit accepts C-14 PASS.

### LuCI fault-state browser evidence
- Reviewed all eight browser JSON files (`d-healthy`, `d-stale`, `d-api-error`, `d-deadline-exceeded`, `d-unreadable-settings`, `d-all-servers-unavailable`, `d-cold-start`, `d-recovery-final`) plus the two recovery files: all show HTTP 200, expected strings present, forbidden strings absent, `consoleErrors=[]`, `pageErrors=[]`, `failedRequests=[]`.
- UI labels match the API/process evidence in the completion report: API error/deadline labels include `(api_error)`/`(deadline_exceeded)` with Xray PID running and no false engine down; stale shows “данные устарели” and rows “доступен”/“устарело” without sentinel latency; unreadable shows “Настройки недоступны” and no specific fallback claim; all-dead shows blackhole note with “недоступен”/“—”/“актуально”; cold-start shows cold-start blackhole note; recovery shows fresh alive and no fault/fallback note. No UI semantics were changed in F1.
- Browser build is the installed production package r3; route and current views confirmed. D PASS accepted.

### W-03
- Individual criteria table covers all nine normative W-03 criteria plus empty/non-matching selector, sequential mode, large-list concurrency/cycle, open connection and measurements; no aggregate concealment and no invented numeric threshold (threshold marked OUT OF PHASE/open).
- Target empty-selector and non-matching-selector outputs confirm `state=no_data`, `statuses=[]`, no RPC error; access log/traffic confirms empty selector routes via VPN without fallback trigger while non-matching selector fails closed to blackhole; corrected selector recovers fresh alive and HTTP 200 via VPN. Error log shows `no outbound matches subjectSelector` warnings every 300 s only for non-matching. `e-large-cycle2.out` confirms 30/30 alive, `last_try` cycle advance +300 s; sequential output confirms updates ~300 s apart; open-connection outputs confirm plateau 2,637,779 B, drop counter 76/3955, blackhole for new connections, resume to 5,169,107 B on original server, recovery 200 and probes alive, no migration.
- Measurements are internally consistent: ~4.64–4.68 h variants; RSS 34.9 MB sequential, 41.5→44.4 MB large; CPU 29.07 s total large (~0.17% core); load 0.02–0.06; MemAvailable lowest 34,324 kB with parallel variants; no OOM/restart/crash. W-03 criteria PASS accepted for tested scope; threshold remains owner open question.

### Upgrade/sysupgrade scope reconciliation
- No upgrade, sysupgrade, sysupgrade restore, previous-release upgrade or reboot operation appears in the F1 evidence; all operations listed as forbidden were avoided.
- Scope table distinguishes install, clean removal, unsafe removal, package upgrade, firmware sysupgrade, retention, backup/restore and reboot; identifies Roadmap Phase 8 work/exit gate for previous-package upgrade, sysupgrade preservation and target install/upgrade/remove/sysupgrade tests, and Phase 9 for full boot/reboot/sysupgrade plan. Phase 4 work/exit gate does not explicitly require those operations; T-08/T-14 row wording overlap is recorded as scope overlap and the sub-items are marked OUT OF PHASE for Phase 4 without removing them from the project. C-11 remains the only Phase 4 blocker in this area. Audit accepts the reconciliation.

## 4. Documentation consistency and traceability

- `analysis/141` changed rows include requirement ID, phase ownership, previous/new status, evidence reference, exact tested scope and remaining limitation; C-11 is explicitly **FAIL on target** with owner decision required; C-14, T-03, T-05, C-04, C-05, T-07 and W-03 updates are consistent with evidence; T-08/T-14 remain PARTIAL only for C-11 after Phase 8/9 scope classification.
- `analysis/23` W-03 status records individual criterion results, measurements, no invented threshold and recovery outcome; `ROADMAP.md` top/Phase 4 latest status and Phase 8 scope note are consistent; `analysis/00-README.md` indexes reports 167/168.
- `git diff --stat` shows only Markdown documentation changes plus the protected untracked files; no source/package/script change. Claim “no code changes” is accurate.

## 5. Restoration and security check

- Router cleanup output verified after cleanup: `/etc/vpnmanager` five baseline hashes match (`profiles 89139879...`, `servers 9ca89fb6...`, `settings 6abd5d24...`, `subscriptions 44284076...`, `xray/config 504dad00...`); `/etc/config` five hashes match; `/etc/crontabs/root` `5976dd1e...`; package absent; no `vpnmand`/Xray/test helper processes; no test listeners; nft only `inet fw4` 157 lines; default route `pppoe-wan` unchanged; ping `1.1.1.1` rc 0 and DNS lookup through `127.0.0.1` succeeds; `/etc/shadow` mode 0600 untouched; `/tmp/vpm165f1`, `/tmp/vpnmanager`, `/var/run/vpn-manager` removed; `/tmp/vpm160-backup`, `/tmp/vpmtools`, `/var/log/vpnmanager` preserved; no reboot.
- No secrets, SID, UUID credentials or shadow content were printed in reports; evidence contains sanitized identifiers only.
- No reboot, firmware/package upgrade, WAN change, apk-tools modification or new target purge experiment occurred.

## 6. Host verification reviewed

- WSL2 Ubuntu 24.04 `go test -count=1 ./internal/xray ./internal/api ./internal/engine ./internal/ubus`: all **ok** (exit 0).
- WSL2 Ubuntu 24.04 `bash tools/test-package-prerm.sh`: **PASS=70 FAIL=0** (exit 0).
- Windows Node v26 `node tools/luci/check-artifacts.js`: **PASS** (exit 0).
- `git diff --check`: clean (exit 0).
- No full test suite, build or cross-build was claimed; no source was changed so focused checks are appropriate.

## 7. Conclusion

Task 165-F1 closes the technical closure gaps: fail-closed exact-config traffic, C-14 full reset, current-build LuCI fault states, W-03 remaining criteria, scope reconciliation, restoration and host checks are independently supported by the evidence. **Phase 4 must remain BLOCKED** because C-11 still fails against the original normative wording on `apk-tools 3.0.5` and M-165F1-01/M-165F1-02 remain open. The owner must decide on Option C revised wording plus Option B residual-risk acceptance (or confirm that Phase 4 remains blocked until a supported package-manager version is available). No apk-tools change is proposed or permitted, no merge into `main` is authorized, and explicit owner acceptance and separate merge authorization are required.
