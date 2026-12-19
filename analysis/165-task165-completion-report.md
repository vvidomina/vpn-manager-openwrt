# Task 165 — Phase 4 Final Closure: Target Verification, Mandatory Fixes and Independent Acceptance Audit

**Completion report. Date:** 19.12.2026. **Branch:** `work`. **Base HEAD:** `f226d4bd084eb91374ca9aa73db03cf3630ba87e` (Task 164-C1, accepted). **`main` / `origin/main`:** `4652df690ad83a3323c0f4e9ad917ddf88a85d6f` (unchanged).

**Final Phase 4 recommendation: BLOCKED.**

## 1. Scope and starting Git state

Task 165 was authorized to close the remaining mandatory Phase 4 work, record the
owner-approved D-06 boundary, perform reversible target verification, fix only
Critical/Major defects found, and produce a completion report and an independent
audit report. No merge into `main`, branch deletion, reset, clean, rebase or
force-push was performed. Protected untracked files `.wsl_tmp_config` and
`task77-documentation-corrections.patch` were left untouched.

- Branch: `work`; base HEAD `f226d4bd084eb91374ca9aa73db03cf3630ba87e`.
- `main` and `origin/main`: `4652df690ad83a3323c0f4e9ad917ddf88a85d6f`.
- `origin/work` before Task 165 publication: `f226d4bd084eb91374ca9aa73db03cf3630ba87e`.
- Changes in this task are documentation/report changes only; no Go, shell,
  package or LuCI source file was changed. No production APK was rebuilt.

## 2. Environment and versions

- Target: Xiaomi AX3000T, OpenWrt 25.12.6 (`mediatek/filogic`,
  `aarch64_cortex-a53`), APK package ecosystem, `apk-tools 3.0.5`.
- Pinned Xray: `XTLS/Xray-core` `v26.11.9`, commit
  `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`, standard `main/distro/all`,
  SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`.
- Production package under test: `vpnmanager-0.2.0-r3.apk`, SHA-256
  `7060c0cb...` (Task 160 artifact, unchanged).
- Host: Windows Git Bash; WSL2 Ubuntu 24.04, Go `go1.27.4 linux/amd64`;
  Node v26; headless Google Chrome 159 with CDP.
- WSL test fixture: two local Xray servers (ports 20001/20002), local HTTP feed
  (port 18081), reverse SSH tunnel to the router; all stopped and removed.
- Router baseline: production package absent, no `vpnmand`/Xray, five files in
  `/etc/vpnmanager`, crontab hash `5976dd1e3fd85f4da413b302eb5dbfcb043b1cfbc5fb27600a7f1f20228e93b3`,
  nft ruleset only `table inet fw4` with 157 lines, `/tmp/vpm160-backup` and
  `/tmp/vpmtools` preserved.

## 3. Requirements and Phase 4 criteria covered

| Area | Requirement / criterion | Result |
|---|---|---|
| D-06 | Owner Option 1 Phase 6 boundary; interim unsupported API; no Stop/Start substitute | Documented consistently; `config.apply`/`config.discard` return `VM_ERR_UNSUPPORTED`; OUT OF PHASE |
| Fail-closed traffic | Exact product-generated `direct_on_failure=false` client traffic | **BLOCKED — technical blocker** (no product client traffic path in Phase 4) |
| Observatory faults | Stale >312 s, API error while alive, RPC deadline while alive, unreadable settings, recovery | Target API/process path **PARTIAL** (API verified; current-build UI not browser-checked during each fault) |
| LuCI current build | Mandatory workflow, PendingReconnect, error recovery | **PASS** for run3 scope; fault-state UI remains open |
| Package lifecycle | Clean reinstall, removal, prerm safety, startup failure/recovery, sysupgrade retention, upgrade | Mostly PASS; **C-11 FAIL**; previous-release upgrade and full restore/reboot NOT TESTED |
| Process lifecycle | C-13, C-14 scenarios 153–154 | **C-13 PASS**; **C-14 PARTIAL** (153 PASS, 154 NOT TESTED) |
| W-03 | Observatory/strategies/resources | **PARTIAL**; no numeric threshold invented |

## 4. Reused evidence

Reused without repetition: Task 148 (VLESS TCP REALITY real traffic/routing);
Task 150 (Hysteria2/QUIC real traffic); Task 154 (Observatory serialization and
product diagnostics, T-01/T-02/T-04); Task 157 (profile validation, built-in
protection, subscription reconciliation, override retention, dynamic A → B → A
loss/recovery, manual override failure/recovery, Xray child exit, harness traffic
attribution); Task 159 (RPC error classification); Task 160 (product
`direct_on_failure=false` persistence, `PendingReconnect`, applied
`fallbackTag:blackhole`, production APK lifecycle); Task 161/163/164/164-C1
(documented reconciliation). No previously verified VLESS, Hysteria2, dynamic
A → B → A, profile-protection or subscription-reconciliation test was repeated.

## 5. D-06 Phase boundary (Option 1)

The owner decision was recorded in `analysis/14-stage2-decisions.md` (§D-06,
§1.5, §4 matrix), with matching contract/architecture notes in
`analysis/10-stage2-architecture.md`, `analysis/11-stage2-component-contracts.md`
and `analysis/12-stage2-ubus-api.md`. Full staged apply/trial/commit/rollback
and the Transaction Manager (P0–P8, trial traffic verification, commit/rollback,
journal/last-good recovery) are Phase 6. Phase 4 does not implement a partial
Transaction Manager; `vpnmanager.config.apply` and `config.discard` remain
explicitly unsupported and return `VM_ERR_UNSUPPORTED` (`method is not
implemented in this phase`). Stop/Start is the Phase 4 lifecycle for applying
saved settings, not a substitute for D-06. Implementation `internal/api/config.go`
was code-reviewed against this boundary; no code change was needed. The D-06
matrix row is marked **OUT OF PHASE**, not PASS.

## 6. New target procedures and results (AX3000T, 19.12.2026)

All tests were performed on a verified backup of `/etc/vpnmanager`, `/etc/shadow`,
crontab and `/etc/config`. No reboot, WAN change or external package install was
performed. Temporary test data were restored after each group.

### 6.1 Product `direct_on_failure=false` path — technical blocker

Already verified and reused: product API persistence, wrong-revision
`VM_ERR_CONFLICT`, correct patch revision `1235780522` → `PendingReconnect` with
unchanged Xray PID; disable/enable applied config hash `56ff8eed...` with
`fallbackTag:blackhole`. Task 165 re-verified the saved/applied configuration and
captured the exact applied product config:

- `inbounds: []`;
- API listener only `127.0.0.1:18085`, service only `ObservatoryService`;
- `subjectSelector: ["srv-"]`, server outbounds and DIRECT/blackhole only as
  fallback targets;
- no interception listener, no nftables/ip-rule policy for client traffic.

Phase 4 provides no product client traffic path through this exact
configuration. Creating client traffic would require modifying the generated
configuration (for example adding a SOCKS inbound), which the task explicitly
forbids as proof of fail-closed behaviour. A harness copy with modified
`fallbackTag` from Task 157 is also not proof. Therefore the mandatory
end-to-end test could not be performed safely and no success was simulated.
This is a specific technical blocker for T-03/C-05/T-05; a generated
`fallbackTag:blackhole` is not accepted as end-to-end proof. WAN/DNS remained
normal during the configuration checks.

### 6.2 Observatory fault branches

Each fault was induced reversibly with Xray alive where applicable; product
status and process classification were checked, then normal operation was
restored.

| Branch | Observed product result | Recovery |
|---|---|---|
| API error while alive | Controlled loopback fault on the API path: `observability.state=error`, `error_code=api_error`, `engine_down=false`, `process.running=true` | Fault removed; status returned to normal |
| RPC deadline exceeded while alive | Controlled drop on the loopback API path: `error_code=deadline_exceeded`, elapsed ~2 s, process still alive | Fault removed; status returned to normal |
| Stale >312 s | Xray PID 5874 SIGSTOP for 319 s, resumed at epoch 1797707615: `state=stale`, `fresh=false`, `alive=true`, `engine_down=false`, last try timestamps 1797707293/96 | Resumed; `state=ok`, `fresh=true`, same PID alive |
| Unreadable settings | Settings temporarily unreadable: `fallback` omitted, `selection` omitted, process still running; no DIRECT/blackhole claim | Settings restored to exact hash; fallback returned |
| All-dead / cold start | `fallback:{active:true, mode:"block", source:"derived", basis:"cold_start" / "no_alive_outbound"}`, `servers:[]` or fresh dead rows | Normal fixture state restored |
| Engine down | Reused Task 157 evidence: `DEGRADED/ENGINE_DOWN`, `process.running=false`, `engine_down=true` | Explicit disable/enable recovery |

Xray was not killed to simulate an API error. Target API/process classification
and recovery are verified. The current-build LuCI page was not separately
browser-checked while each fault branch was active; this part of Task 165 §5.2
remains open (C-04/C-05/T-05 stay PARTIAL).

### 6.3 Current-build LuCI workflow

Headless Chrome 159 CDP run3 against the installed production build: **18 steps,
0 failures, 0 console errors**. Steps covered:

- overview applied/healthy/pending state; applied profile, strategy and server
  count consistent with API;
- strategy `roundRobin` plus manual override B saved → `PendingReconnect`
  shown, applied snapshot unchanged, Xray PID unchanged; override cleared;
- profiles page pending note; invalid rule `badrule` rejected with clear client
  error and recovery; create/edit profile (revision 2); assignment change and
  restore; delete confirmation and removal;
- subscriptions page fetch 404 error shown as error and recovery; add, update
  with report accepted 2/rejected 0, remove;
- server detail and unknown-ID `VM_ERR_NOT_FOUND`.

UI did not claim an unapplied configuration was active. Observatory fault-state
UI presentation was not part of this run. Evidence JSON (`luci-evidence.json`)
and run log were captured in the temporary test directory and removed with it.

### 6.4 Production package lifecycle and C-11

| Case | Observed result | Status |
|---|---|---|
| Clean reinstall r3 | `apk add --allow-untrusted` rc 0; package files, rc.d/keep.d links, init and cron present; `vpnmand` auto-started with baseline disabled intent, no Xray; all five data hashes unchanged | PASS |
| Ordinary removal while `vpnmand` running | rc 0; no processes; package files removed; owned logrotate cron line removed; autoupdate line preserved; data unchanged | PASS |
| Startup failure and recovery | Symlinked `/tmp/vpnmanager` refused: `vpnmanager: cannot prepare runtime directories`, no `vpnmand`/Xray, no false RUNNING; symlink removed, start rc 0, `vpnmand` PID 11137, no Xray | PASS with Minor: init `start` returned 0 despite refusal |
| Sysupgrade retention | `sysupgrade -l` and `-b` archive listed `/etc/logrotate.d/vpnmanager` and all five `/etc/vpnmanager/...` files; archive removed | PASS for retention query; full restore/reboot NOT TESTED |
| Upgrade mechanics | Valid test-probe package `0.2.0-r1` (not a previous product release) installed; service started PID 12055; upgrade to `0.2.0-r3` rc 0, post-upgrade hook ran, `vpnmand` PID 12346, no Xray, one cron line, data unchanged; final clean removal rc 0 | PASS for probe mechanics; previous-release upgrade NOT TESTED |
| C-11 unsafe removal | Orphan Xray, held lock, invalid PID, live PID and symlinked PID cases all detected by `pre-deinstall` with exit 1 and clear refusal message. OpenWrt 25.12.6 `apk-tools 3.0.5` still ran `post-deinstall`, removed package files and returned rc 0. Persistent data were preserved; no orphan was adopted or killed; lock/PID state was not deleted. | **FAIL on target** |

Root cause of C-11 target failure is in the platform package manager:
`apk-tools 3.0.5` `src/database.c` lines 3222–3230 ignore the return value of
`apk_ipkg_run_script(APK_SCRIPT_PRE_DEINSTALL)` in the purge path. The package
hook itself behaves as specified and refuses with exit 1. No product-side
workaround was invented; this needs a platform decision or `apk-tools` fix.

### 6.5 Process lifecycle C-13 and C-14

- **C-13 PASS (exact scope):** `vpnmand` PID 4182 → Xray PID 5874. `kill -9 4182`
  left Xray alive holding inherited lock `/tmp/run/vpn-manager/xray.lock`; procd
  respawned `vpnmand` PID 6514 after ~5 s. State became `DEGRADED`,
  `process.running=false`, `engine_down=true`, reason `VM_ERR_CONFLICT:
  xray.lock: engine already running (lock_held)`; no duplicate Xray, no
  adoption/kill, lock/PID/runtime not overwritten or deleted. Recovery: stop
  daemon, kill orphan, start service → `vpnmand` 6637, Xray 6670, fresh alive;
  disable/enable restored `application_state=applied`.
- **C-14 PARTIAL:** scenario 153 PASS with `respawn {threshold:3600, timeout:5,
  retry:5}`: repeated `kill -9` with intent disabled caused five procd respawns
  (PIDs 6853/6905/6956/7007/7048), stopped after kill #6 with `running:false`,
  exit 137 and no Xray; manual `/etc/init.d/vpnmanager start` recovered PID 7143
  with no restart loop. Scenario 154 (3600 s stable-period reset) was **NOT
  TESTED** because the available window was shorter than 3600 s.

### 6.6 W-03 measurements and remaining criteria

A target sampler took 120 samples at ~10 s intervals over ~1194 s, covering
healthy operation, stale freeze, `vpnmand` crash/respawn and respawn-exhaustion
recovery. Across samples with a running Xray: Xray RSS 19036–31060 kB (steady
about 30–31 MB; lower values are startup/restart samples), `vpnmand` RSS
12144–18712 kB, MemAvailable about 84–104 MB, load average at most 0.11;
first stable 191 s segment: Xray CPU 16→18 user ticks and 2→9 system ticks
(about 0.09 s total). No OOM, uncontrolled loop or interference with ordinary
router operation was observed. Reused Task 157 measurements: Xray 8 threads,
probe cycle ~300 s with two selected outbounds, `vpnmand` ~18.5 MB/10 threads.

W-03 remains **PARTIAL** against its normative criteria:

- empty `subjectSelector`: pre-start static invariant exists in
  `internal/xray/invariants.go:230` and compiler emits `["srv-"]`, but a target
  bypass test of Xray with an empty selector (criterion 2b) was not run;
- non-matching selector target case not run;
- sequential mode, large-subscription concurrency and complete cycle-boundary
  timing not run;
- immediate-failure/recovery visibility and open-connection behaviour at
  `fallbackTag` not separately measured in this task;
- no CPU/RAM/cycle numeric acceptance threshold is approved; no threshold was
  invented.

## 7. Host tests and build checks

- `go test -count=1 ./internal/xray ./internal/api ./internal/engine ./internal/ubus`
  in WSL2 Ubuntu 24.04 Go 1.27.4: PASS (xray 7.146 s, api 0.158 s,
  engine 1.456 s, ubus 7.540 s).
- `bash tools/test-package-prerm.sh` in WSL2: PASS=70 FAIL=0. A local Windows
  Git Bash run failed at `flock is unavailable` because Git Bash lacks the
  required `flock`; the WSL2 Linux run is the relevant environment and passed.
- `node tools/luci/check-artifacts.js`: PASS (rc 0).
- `git diff --check`: PASS (rc 0).
- No full `go test ./...` result is claimed (the WSL run exceeded the 295 s
  command timeout). No code or package changed, so no cross-build or APK rebuild
  was required; the production APK under test is unchanged from Task 160.
- Target evidence values were recorded in this report; temporary local and
  router evidence files were removed during cleanup.

## 8. Code and documentation changes

No code, test, package, LuCI or shell implementation change was made. Changed
repository documents:

- `analysis/10-stage2-architecture.md` — D-06 Phase 6 boundary.
- `analysis/11-stage2-component-contracts.md` — §11 Phase 6 Transaction Manager boundary.
- `analysis/12-stage2-ubus-api.md` — §3.2 `config.apply`/`discard` Phase 6-only and unsupported Phase 4 behaviour.
- `analysis/14-stage2-decisions.md` — D-06 row, §1.5 Option 1 boundary, §4 D-06 OUT OF PHASE.
- `analysis/141-phase4-target-evidence-matrix.md` — Task 165 status updates and additions.
- `analysis/23-test-plan.md` — W-03 status updated to Task 165 PARTIAL.
- `ROADMAP.md` — top status, Phase 4 status change, Phase 6 D-06 ownership, Task 165 status.
- `analysis/00-README.md` — reports 165/166 index rows.
- `analysis/165-task165-completion-report.md` (this report) and
  `analysis/166-task165-independent-audit-report.md`.

## 9. Restoration evidence

- `/etc/shadow` restored from baseline backup, mode `0600`, byte-identical
  (`cmp -s` matched); no shadow content was printed or recorded.
- `/etc/vpnmanager`: five baseline files verified by `sha256sum -c`:
  profiles `89139879...`, servers `9ca89fb6...`, settings `6abd5d24...`,
  subscriptions `44284076...`, xray/config `504dad00...`; tree contains only
  those five files (no assignments/test data).
- `/etc/config/network`, `firewall`, `wireless`, `dhcp`, `uhttpd` and
  `/etc/crontabs/root` all OK against baseline hashes (`5976dd1e...` for cron).
- Package absent (`apk info -e vpnmanager` empty); no residual `/usr/sbin/vpnmand`,
  `/usr/bin/xray`, init script, logrotate config, apk list or rc.d links.
- No `vpnmand` or Xray processes; no listeners on test ports 18085, 10810,
  10811, 28081, 20001, 20002.
- nft tables only `table inet fw4`; ruleset 157 lines (baseline count).
- Default route unchanged via `pppoe-wan`; ping to `1.1.1.1` OK; DNS lookup
  through `127.0.0.1` OK.
- WSL fixture processes and listeners removed; reverse tunnel closed; router
  forwarded ports closed; `/tmp/vpm165-fixture` removed.
- Router `/tmp/vpm165`, `/tmp/vpnmanager`, `/var/run/vpn-manager` removed;
  `/tmp/vpm160-backup` and `/tmp/vpmtools` preserved; pre-existing
  `/var/log/vpnmanager` preserved. No reboot was performed.

## 10. Remaining limitations and blockers

1. **Major technical blocker — exact fail-closed client traffic:** Phase 4
   product config has `inbounds: []` and no interception policy/listener;
   exact-config client traffic cannot be generated without a forbidden modified
   config. T-03/C-05/T-05 remain PARTIAL. Smallest next step: owner decision on
   an approved Phase 4 test seam or acceptance that this belongs to Phase 6
   (full policy path), not a silent PASS.
2. **Major platform blocker — C-11 unsafe removal:** `apk-tools 3.0.5` ignores
   `pre-deinstall` failure in the purge path; package files are removed and
   `apk del` returns 0. Smallest next step: fix/upgrade the platform package
   manager or obtain an explicit owner decision on this platform limitation;
   no supported product-side workaround was found.
3. **C-14 scenario 154 NOT TESTED:** 3600 s stable-period reset was not run.
4. **Current-build LuCI during Observatory faults not browser-checked:**
   API/process fault branches are verified; UI presentation check remains.
5. **W-03 PARTIAL:** empty/non-matching selector target bypass, sequential
   mode, large-subscription concurrency/cycle boundary, open-connection
   behaviour and additional recovery visibility remain unverified; numeric
   resource thresholds remain an owner question.
6. **NOT TESTED:** full sysupgrade restore/reboot; upgrade from a previous
   actual product release (only the `0.2.0-r1` test probe was available).

## 11. Final Phase 4 recommendation

**BLOCKED.** D-06 is consistently assigned to Phase 6, and substantial mandatory
target work is now verified. Phase 4 cannot be recommended for owner acceptance
while the exact fail-closed traffic path is untestable, C-11 unsafe removal fails
on the target platform, C-14 3600 s reset and LuCI fault-state UI checks are
open, and W-03 criteria remain incomplete. `main` is unchanged; no merge has
occurred.
