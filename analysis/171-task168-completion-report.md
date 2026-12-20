# Task No. 168 — Final Phase 4 Target Verification and Task 152 Wording Correction

**Completion report. Date:** 20.12.2026. **Branch:** `work`. **Base HEAD:** `5196b05e38bc685cc3ab564d2bc69ec3768e02d4`. **`main` / `origin/main`:** `4652df690ad83a3323c0f4e9ad917ddf88a85d6f` (unchanged).

**Task type:** safe target verification and documentation only. No production code, LuCI, script, build recipe, SDK, toolchain, dependency or package-manager file was changed. Protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` were preserved.

**Phase 4 readiness verdict: BLOCKED — not READY FOR OWNER ACCEPTANCE.** C-01, C-02, C-07, C-08 and C-10 are now PASS target-verified within their recorded scopes. The only remaining mandatory non-PASS rows are **T-08 and T-14 (PARTIAL)** under their normative expected results; the owner-accepted C-11 external `apk-tools` platform limitation does not turn those rows PASS. No Phase 4 acceptance and no merge into `main` is claimed.

## 1. Environment, build and sources

- Mandatory Skill `openwrt-development-workflow` was followed: Windows Git Bash for repository work, Git as code transfer, WSL2 Ubuntu 24.04 for host tests, pinned OpenWrt SDK only for the existing production APK.
- Target: Xiaomi AX3000T, OpenWrt 25.12.6 `r33311-981c978eff`, `aarch64_cortex-a53`, `apk-tools 3.0.5`; baseline: `vpnmanager` absent, no `vpnmand`/Xray process, nft only `inet fw4` (157 lines), default route `pppoe-wan`, WAN ping and DNS OK.
- Production build under test: `vpnmanager-0.2.0-r3.apk`, SHA-256 `7060c0cb5a32e049fa85ee14f1052ac8aafd7b162b5bed08e97e6146cab0ea3e`, copied from the pinned SDK package path and installed with `apk add --allow-untrusted`; installed `vpnmand` SHA-256 `6428691cca9e696be55d657dd11d9ac6ca030c57ab7700e82258a0f4ab835d36`; installed `/usr/bin/xray` SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`. The WSL2 source tree at `e5db718` is the production APK source; `git diff e5db718..5196b05` has no changes under `*.go`, `cmd/`, `internal/`, `luci/`, `tools/` or build/dependency files.
- Normative sources read before execution: `AGENTS.md`, `analysis/00-README.md`, the current `analysis/141` rows C-01/C-02/C-07/C-08/C-10, `analysis/12` API contract, `analysis/157`/`analysis/140` historical evidence, and the Task 152 report `analysis/152`. No requirement was inferred from criterion names or prior summaries.
- Product API calls used a temporary rpcd session with exact `vpnmanager.*` method grants; the real LuCI page used a separate temporary session with `ubus`/`luci` access and the three installed VPN Manager access groups, plus `session.set` token/username required by LuCI `sysauth_http`. Both sessions were destroyed and verified absent; no SID is recorded in this report.
- Host race check environment: WSL2 Ubuntu 24.04, Go `1.27.4`; browser check: Windows Node.js `v26.13.1` with a temporary `puppeteer-core 24.31.0` install and headless Google Chrome `159` (removed with local temporary files).

## 2. Task 152 historical wording correction

The Task 152 description in `analysis/141` was corrected without rewriting its historical results or `analysis/152`:

- Task 152 verified DIRECT/blackhole fallback **traffic** only with disposable harness configurations (`test-lp-all-dead-direct.json` and the blackhole copy), using loopback SOCKS and modified harness inputs.
- The blackhole harness copy used a **test-only modified `fallbackTag: "blackhole"`** (`test-lp-all-dead-blackhole.json`); the product API could not set `direct_on_failure=false` at that time (`vpnmanager.config` returned `VM_ERR_UNSUPPORTED`).
- Consequently Task 152 did **not** verify the product-generated `direct_on_failure=false` configuration. Its historical T-01–T-04 **PARTIAL**, T-05 **FAIL** and `OBS-152-01` results are preserved.
- The later exact product-generated configuration test is documented separately in Task 165-F1 (`analysis/167` §4; the product path was added in Task 160). The Task 152 paragraph, C-05 context and Task 168 additions in `analysis/141`, the Task 152 summary in `ROADMAP.md` and the Task 152 status paragraph in `analysis/00-README.md` carry the same clarification.

## 3. C-01 — disabled intent with saved config

- **Normative expected result (`analysis/141` §2):** `vpnmand` runs, no Xray process starts despite a saved config, status is `DISABLED_BY_USER` (not `RUNNING`/`ACTIVE`); no lock/orphan created.
- **Exact scenario executed on target:** production APK installed; enabled through `vpnmanager.enable` with `server_id=srv_3f780010a56f`, `profile_id=prf_default` (operation completed, Xray PID 16528; saved config generated, 3,182 B, SHA-256 `b33539bea4b1fecd4baae300bd6bed82bf41c2a2d67362c2f9f6dc27c7068972`); disabled through `vpnmanager.disable` (`op-2` completed), leaving `settings.intent=disabled`, no Xray process and the saved config preserved; then `/etc/init.d/vpnmanager restart` twice under procd while polling `pidof xray`/`pidof vpnmand`, status, logs, runtime files, lock and config hash.
- **Evidence:** after restart 1, `vpnmand` changed 16243→16669; no Xray PID was observed during the watch or after settle; log line `intent=disabled: xray is not started`; status `DISABLED_BY_USER`, `reason=intent=disabled`, `process.running=false`; `settings.intent=disabled`; saved config hash `b33539be…` (3,182 B) unchanged; one `vpnmand`; no `/tmp/run/vpn-manager/xray.pid`; `flock -n /tmp/run/vpn-manager/xray.lock` succeeded (lock free). Restart 2 (and the clean-watch restart 16959→17550) repeated the same result: no Xray seen, log `intent=disabled: xray is not started`, status `DISABLED_BY_USER`, one `vpnmand`, saved config unchanged, lock free. A 0-byte `xray.lock` runtime path exists but no lock is held and no PID/orphan exists.
- **Result: PASS** (target-verified, production APK, exact scope).
- **Limitations/remaining risk:** no reboot was performed or required by this row; reboot/autostart persistence remains outside C-01 (Phase 8/9 scope). The runtime `xray.lock` path remains as an empty file while the daemon runs, but it is not held.

## 4. C-02 — disabled restart ordering and running-Xray status

- **Normative expected result (`analysis/141` §2):** with intent disabled and saved config, no brief Xray start while disabled; Profile Manager/preflight registered before Xray; actual running Xray is reported by process state, never `DISABLED_BY_USER`.
- **Exact scenario executed on target:**
  1. Normative procedure offers "authorized package/Test Build upgrade or service restart"; no package-manager upgrade or reboot was permitted, so the safe service-restart path was used: with `intent=disabled` and saved config present, `/etc/init.d/vpnmanager restart` under procd with tight `pidof xray` polling before, during and after startup. This was exercised three times (including the clean-watch restart); daemon logs at 02:39:03Z, 02:40:24Z and 02:43:49Z recorded `intent=disabled: xray is not started`.
  2. After a disabled restart, performed product `vpnmanager.enable` with `srv_3f780010a56f`/`prf_default`; while owned Xray PID 18273 was alive (`pidof xray`=18273, `PPid`=`vpnmand` 17550), queried `vpnmanager.status` through the product API.
- **Evidence:** no brief Xray start was observed in any disabled restart; Xray count stayed 0; status stayed `DISABLED_BY_USER`/`intent=disabled`; one `vpnmand`; saved config unchanged; lock free. Before the enable, the daemon had completed startup (`ядро готово components=6 intent=disabled config=Saved`, 13 objects registered, `profiles.list` returned both built-ins). At enable 02:43:54Z the log recorded `xray started pid=18273` followed by `engine started from a validated configuration … profile_id=prf_default servers=3 strategy=leastPing durable=true`; while Xray ran, `vpnmanager.status` returned `state=STARTING`, `process.running=true`, `process.pid=18273`, `selection.application_state=applied`, applied profile `prf_default`/3 servers/durable true, observability `state=ok` with all three servers fresh alive and `srv_3f780010a56f` selected; it never returned `DISABLED_BY_USER`. The subsequent disable returned `op-2 completed`, `DISABLED_BY_USER`, no Xray, saved config preserved.
- **Result: PASS** (target-verified, production APK, service-restart path).
- **Limitations/remaining risk:** package/Test-Build upgrade ordering and reboot were not tested (no package-manager upgrade or reboot; package-upgrade ordering remains Phase 8/T-08 scope). Component registration order is evidenced by unchanged source (M-01 design; Profile Manager required before Xray), daemon startup/object registration before enable, and the validated profile configuration logged before Xray start; the log does not individually label each registered component.

## 5. C-07 — Default Profile restrictions

- **Normative expected result (`analysis/141` §2):** Default and Restricted cannot be removed (`VM_ERR_FORBIDDEN`); Default remains editable; Restricted remains read-only; persistent profile list intact. Task instructions also require real product API and LuCI coverage, error/result semantics, persisted Default valid/unchanged after refusals, and normal permitted operations on other profiles.
- **Exact scenario executed on target (production APK):**
  - API: `vpnmanager.profiles.remove` for `prf_default` and `prf_restricted`; `vpnmanager.profiles.save` edit attempt on `prf_restricted`; `profiles.save` edit of `prf_default` and revert; create/edit/delete of a temporary non-built-in profile; `profiles.list`/`get`; `sha256sum` of `/etc/vpnmanager/profiles.json` after each step.
  - LuCI: authenticated headless Chrome on `/cgi-bin/luci/admin/services/vpnmanager/profiles`; row/action inspection; Default edit and revert through the form; temporary profile create and delete through the form; DOM/console/request capture.
- **Evidence:**
  - Default removal: `{"code":"VM_ERR_FORBIDDEN","message":"VM_ERR_FORBIDDEN: profiles.remove: the default profile cannot be removed"}`; hash remained `89139879c5e75d3662b6daf8b0e345db5856e0a4ac998d59aa39b8efa47bdb60`.
  - Restricted removal: `VM_ERR_FORBIDDEN: profiles.remove: the restricted profile cannot be removed`; hash unchanged.
  - Restricted edit: `VM_ERR_FORBIDDEN: profiles.save: the restricted profile cannot be modified`; hash unchanged; `get` returned the original Restricted profile.
  - Default edit: accepted, `{"id":"prf_default","revision":2}`, `get` showed the edited name; revert accepted, revision 3, original fields restored. Temporary profile `prf_561a5d821b21a622` created revision 1, edited revision 2, removed `{"ok":true}`; final `profiles.list` contained only the two built-ins and empty assignments; final hash `80a0c8ba…` reflected the revision increments only.
  - LuCI: HTTP 200, no login form. Restricted row had zero action buttons and the `ограниченный провайдером` marker; Default row had `Изменить` only and no `Удалить`. Default was edited via LuCI to `Default Task168 UI` (revision 4) and restored to `Default` (revision 5). A temporary profile `Task168 UI Temp` was created with `Изменить`/`Удалить` and deleted. `console_errors=[]`, `failed_requests=[]`; `page_errors` contained only `uci/get` permission-denied RPC errors from the synthetic session lacking UCI ACL (same known test-session artifact as Task 157), with no product page exception or product RPC error.
  - Baseline `profiles.json` was restored from the pre-test backup during cleanup (hash `89139879…`).
- **Result: PASS** (target-verified, production APK, API + LuCI; Task 157 refusals reused).
- **Limitations/remaining risk:** no replacement operation exists beyond delete/edit in the specified API; no replacement was invented. LuCI page console showed no product errors; only the synthetic-session `uci/get` permission errors were recorded.

## 6. C-08 — bounded concurrency and lifecycle verification

- **Normative expected result (`analysis/141` §2):** no inconsistent snapshot/status, no start when disabled, no status contradiction; race detector clean on host build (target binary is not race-instrumented).
- **Exact scenarios executed on target (production APK, bounded, no stress traffic):**
  1. **S1 concurrent enable + status polling:** two simultaneous `vpnmanager.enable` calls with distinct `client_token` while a status poll loop ran (8 snapshots, 1 s apart). One call returned `op-3`; the second returned `VM_ERR_BUSY: core.submit: уже выполняется операция op-3`. `op-3` completed. Poll snapshots moved from `DISABLED_BY_USER`/running=false/pid=0 to `STARTING`/running=true/pid=19028 with no contradiction. Final: one `vpnmand` 17550, one Xray 19028 with `PPid` 17550, intent `enabled`, status `STARTING`/running=true/pid=19028, `selection.application_state=applied`, profile `prf_default`, saved config hash `b33539be…` (3,182 B), lock held only by the running Xray.
  2. **S2 concurrent disable + status polling:** two simultaneous `vpnmanager.disable` calls while polling (8 snapshots). One returned `VM_ERR_BUSY` naming in-progress `op-4`; the other returned `op-4`, which completed. Poll snapshots moved from `STARTING`/running=true/pid=19028 to `DISABLED_BY_USER`/running=false/pid=0 with no contradiction. Final: one `vpnmand`, no Xray, intent `disabled`, status `DISABLED_BY_USER`/`intent=disabled`/`process.running=false`, `application_state=not_applied`, saved config hash unchanged, lock free.
  3. **S3 disabled-intent service restart under polling:** `/etc/init.d/vpnmanager restart` while polling (8 snapshots). The daemon PID changed 17550→19760; all 8 snapshots were `DISABLED_BY_USER`/running=false/pid=0/ready=true with zero RPC errors; final no Xray, one `vpnmand`, intent disabled, saved config unchanged, lock free.
  4. **S4 enable then immediate disable race + recovery:** `enable` returned `op-1`; the immediately issued `disable` returned `VM_ERR_BUSY: core.submit: уже выполняется операция op-1`; `op-1` completed with Xray PID 20133, intent enabled, applied profile, status running. Explicit recovery `disable` returned `op-2`, completed; final one `vpnmand`, no Xray, `DISABLED_BY_USER`, `intent=disabled`, saved config hash unchanged, lock free. Pinned `/usr/bin/xray run -test -config /etc/vpnmanager/xray/config.json` returned `Configuration OK`.
  - Total poll snapshots across S1–S3: 24; no `DISABLED_BY_USER`+running and no running+pid=0 contradiction; no duplicate Xray; no stale or partially applied final state.
- **Host race detector evidence:** WSL2 at `e5db718` (production APK source; no source/tool changes to current HEAD) ran `go test -race -count=1 ./internal/core ./internal/xray ./internal/api` — all PASS (`internal/core` 1.036 s, `internal/xray` 7.931 s, `internal/api` 1.189 s). Existing host race/API evidence from earlier tasks is consistent and was not needlessly expanded.
- **Result: PASS** (target-verified bounded concurrency/lifecycle, production APK; host race detector clean).
- **Limitations/remaining risk:** the target binary is not race-instrumented; Go race detector coverage is host-only. Tests were bounded (two concurrent operations, 8 poll iterations per scenario) and no uncontrolled stress was applied; no firewall/route/WAN/DNS state was changed.

## 7. C-10 — SDK/platform integration and installed artifact

- **Normative expected result (`analysis/141` §2):** installed release/Test Build payload has `/usr/bin/xray` 0755, exact pinned SHA-256 `1d2987a9…`, arm64, 30,015,648 bytes; package contains 0755 `/usr/bin/xray`, 0644 logrotate config, no `vpmtestctl`; `!xray-core` conflict present; `logrotate` resolves from the pinned feed.
- **Exact scenario executed on target (production APK):** installed `vpnmanager-0.2.0-r3.apk` with `apk add --allow-untrusted`; inspected `/usr/bin/xray`, `/etc/logrotate.d/vpnmanager`, package record `/lib/apk/db/installed`, package list, ownership and installed dependencies; then removed the package cleanly from a stopped state with `apk del vpnmanager`.
- **Evidence (target hardware):**
  - `/usr/bin/xray`: mode 0755, owner 0:0, size 30,015,648 B, SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` (matches the pinned arm64 Xray v26.11.9; no test stub or `vpmtestctl` in package).
  - `/etc/logrotate.d/vpnmanager`: mode 0644, 429 B, approved three-file stanza.
  - `/lib/apk/db/installed` package record: `P:vpnmanager`, `V:0.2.0-r3`, `A:aarch64_cortex-a53`, `S:15697303`, `D:libc logrotate !xray-core`; file list includes `etc/init.d/vpnmanager` (0755), `usr/bin/xray` (0755), `usr/sbin/vpnmand` (0755), logrotate config, LuCI view/ACL/menu files and update keep.d; no `vpmtestctl`.
  - Dependency resolution: `apk info -e logrotate` returns installed; `apk list --installed` shows `logrotate-3.22.0-r1 aarch64_cortex-a53 {feeds/packages/utils/logrotate}`; `apk info -e xray-core` rc 1 (absent); `apk info -e vpnmanager` rc 1 after clean removal.
  - Clean stopped-state `apk del vpnmanager` returned 0, removed package files, cron line, logrotate config, init/rc.d links, ACL/menu/views and binaries; `/etc/vpnmanager` data was preserved/restored.
- **Reused host/SDK evidence:** Task 160 build-guard and SDK APK dump; Task 115 SDK isolated-root `!xray-core` conflict check (host/SDK, not target hardware). No SDK, toolchain, OpenWrt release or dependency was updated.
- **Result: PASS** (target-verified, installed production APK scope).
- **Limitations/remaining risk:** actual co-installation refusal of the external `xray-core` package was not separately attempted on target; `!xray-core` conflict metadata is present and the Task 115 SDK conflict check remains host/SDK evidence, not target proof. No target-hardware claim is made for the unexecuted co-install attempt.

## 8. Target safety and restoration

- Baseline recorded before operations: `/etc/vpnmanager` five files, `/etc/config/{network,firewall,wireless,dhcp,uhttpd}`, `/etc/crontabs/root` hashes; no `vpnmanager` package, no `vpnmand`/Xray processes; nft `inet fw4` 157 lines; default route `pppoe-wan`; WAN ping and DNS `127.0.0.1` OK. Backup of all touched files was stored under `/tmp/vpm168/backup` before installation.
- Touched objects: installed package files (removed with clean stopped-state `apk del`); `/etc/vpnmanager` five persistent files (restored from backup); `/etc/crontabs/root` (restored from backup); runtime dirs `/tmp/vpnmanager`, `/tmp/run/vpn-manager`, `/var/run/vpn-manager` created by the test installation (removed after package removal; no daemon remained); temporary `/tmp/vpm168` and local temp files (removed); temporary rpcd sessions (destroyed, including the leftover anonymous session from the first failed grant call; only the unauthenticated session with timeout 0 remains).
- Final verification observed on router:
  - Hashes exactly equal baseline: `profiles.json` `89139879…`, `servers.json` `9ca89fb6…`, `settings.json` `6abd5d24…`, `subscriptions.json` `44284076…`, `xray/config.json` `504dad00…`; `/etc/config/network` `bbe52b60…`, `firewall` `552ad5f7…`, `wireless` `74437a31…`, `dhcp` `024d98b7…`, `uhttpd` `139afe79…`; `/etc/crontabs/root` `5976dd1e…` (contains only the pre-existing `vpnmand -autoupdate` marked line).
  - `/etc/vpnmanager` contains exactly the five baseline files; modes 0600; `/etc/vpnmanager/backup` and `last-good` directories present and empty; `/etc/vpnmanager/xray` contains only `config.json`.
  - `apk info -e vpnmanager` rc 1; `/usr/bin/xray`, `/usr/sbin/vpnmand`, `/etc/init.d/vpnmanager`, `/etc/logrotate.d/vpnmanager`, `/lib/upgrade/keep.d/vpnmanager`, `/etc/rc.d/*vpnmanager`, LuCI view and ACL/menu files absent; `logrotate` package remains installed (pre-existing).
  - No `vpnmand`, Xray, `vpmtestctl` or test-listener processes; no test listeners on 10808/10809/10810/18085/20001/20002; nft tables only `inet fw4`, ruleset 157 lines; default route `pppoe-wan`; WAN ping 2/2 received, 0% loss; DNS `127.0.0.1` resolves `example.com`.
  - Protected items preserved: `/tmp/vpm160-backup`, `/tmp/vpmtools`, `/var/log/vpnmanager` (`vpnmanager.log`, `xray/access.log`, `xray/error.log`). `/tmp/vpm168` removed; `/tmp/vpm*` shows only the protected directories; local temp directory removed at completion.
- No reboot, firmware upgrade, sysupgrade, package-manager upgrade, backup restore, destructive package removal experiment or boot-configuration change was performed. Clean stopped-state removal of the package installed by this task was part of restoration.

## 9. Documentation changes

- `analysis/141-phase4-target-evidence-matrix.md`: corrected Task 152 summary; updated C-01, C-02, C-07, C-08 and C-10 rows; reconciled the stale C-09 row to the already-recorded Task 146/156/164 **PASS with limitations** status (no new C-09 test; W-15 flash/RAM measurement remains open); appended Task 168 additions; kept C-11 historical FAIL with owner decision, T-08/T-14 PARTIAL and T-03/C-04/C-05/C-14/T-05/T-07 closures unchanged.
- `ROADMAP.md`: updated the top Phase 4 summary, corrected the Task 152 clarification, added Task 168 status changes in the Phase 4 and maintenance sections.
- `analysis/00-README.md`: updated revision/status line, corrected the Task 152 status clarification, added Task 168 status paragraph and report index rows 171/172.
- `analysis/171-task168-completion-report.md` and `analysis/172-task168-independent-audit-report.md`: created.

## 10. Acceptance criteria check

| # | Criterion | Conclusion |
|---|---|---|
| 1 | Task 152 historical evidence wording accurate | **PASS** — disposable harness vs product-generated distinction explicit; historical results and `analysis/152` unchanged |
| 2 | C-01, C-02, C-07, C-08, C-10 evidence-backed statuses | **PASS** — all five target-verified PASS within recorded scopes; host/SDK vs target evidence distinguished |
| 3 | No unsafe operation performed | **PASS** — no reboot, firmware/sysupgrade, package-manager upgrade, backup restore, destructive removal or boot-config change |
| 4 | Target state fully restored and verified | **PASS** — baseline hashes, absence of package/processes/listeners, nft/WAN/DNS, protected files verified |
| 5 | Evidence matrix, Roadmap and README agree | **PASS** — consistent Task 152 correction, Task 168 statuses, Phase 4 BLOCKED on T-08/T-14 only |
| 6 | Previously completed tests not needlessly repeated | **PASS** — Task 157/160/165-F1 and host evidence reused; only focused target checks and one host race confirmation run |
| 7 | `git diff --check` passes | **PASS** |
| 8 | Independent audit finds no Critical/Major defects | **PASS** — see `analysis/172` |

**Phase 4 readiness (separate conclusion): BLOCKED — not READY FOR OWNER ACCEPTANCE.** All mandatory Phase 4 target rows are PASS (C-09 records **PASS with limitations** from existing Task 146/156/164 evidence; W-15 flash/RAM measurement open) except **T-08 and T-14**, which remain **PARTIAL** under their normative expected results. C-11 remains historically FAIL with the owner-accepted external `apk-tools` platform limitation; previous-release upgrade, full sysupgrade/restore and reboot remain OUT OF PHASE for Phase 4 (Phase 8/9). W-03 numeric resource threshold remains an open owner question (OUT OF PHASE; no threshold invented). D-06 staged apply/Transaction Manager remains OUT OF PHASE (Phase 6). Phase 4 is not accepted and is not merged into `main`.

## 11. Git state

- Branch `work`; base HEAD `5196b05e38bc685cc3ab564d2bc69ec3768e02d4`; `main`/`origin/main` unchanged at `4652df690ad83a3323c0f4e9ad917ddf88a85d6f`.
- Task 168 changes are documentation only in `work`; protected untracked files preserved; no reset, clean, rebase, force-push, branch deletion or merge; ordinary fast-forward `git push origin work` after the audit.
