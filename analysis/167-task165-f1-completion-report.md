# Task 165-F1 — Phase 4 Closure: Fail-Closed Test, C-11 Decision, C-14 Reset, LuCI Fault States, W-03 and Scope Reconciliation

**Completion report. Date:** 20.12.2026. **Branch:** `work`. **Base HEAD:** `2982b6f828857469fa483f8505d4274f987409fa`. **`main` / `origin/main`:** `4652df690ad83a3323c0f4e9ad917ddf88a85d6f` (unchanged).

**Final Phase 4 recommendation: BLOCKED — C-11 owner decision required.**

This report is the Task 165-F1 completion section linked to `analysis/165-task165-completion-report.md` and `analysis/166-task165-independent-audit-report.md`. It is separately numbered because it records a new target window, new evidence and the C-11 platform decision. All new work was documentation and evidence only; no Go, shell, package or LuCI source file was changed.

## 1. Scope and starting Git state

- Branch: `work`; base HEAD `2982b6f828857469fa483f8505d4274f987409fa`; `main` and `origin/main` `4652df690ad83a3323c0f4e9ad917ddf88a85d6f`.
- Protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` were left untouched.
- No merge into `main`, no branch deletion, reset, clean, rebase, force-push or push to `main`.
- **No firmware upgrade, no sysupgrade, no sysupgrade restore, no VPN Manager package upgrade and no reboot** were performed. No WAN configuration was changed.
- No apk-tools file, package, patch or installed base-system package was modified, downgraded or upgraded. No new target purge experiment was run.
- No production inbound or system-wide interception policy was added. Fail-closed traffic used a temporary test-only copy with one loopback SOCKS inbound on `127.0.0.1`.

## 2. Environment and versions

- Target: Xiaomi AX3000T, OpenWrt 25.12.6 (`r33311-981c978eff`), `mediatek/filogic`, `aarch64_cortex-a53`, APK package ecosystem.
- Installed production package: `vpnmanager-0.2.0-r3.apk`, SHA-256 `7060c0cb...` (Task 160 artifact, unchanged); installed payload contained pinned Xray and the current production LuCI views.
- Pinned Xray: `XTLS/Xray-core` `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`, SHA-256 `1d2987a9...`, standard `main/distro/all` build.
- `apk-tools` `3.0.5` (OpenWrt 25.12.6 `package/system/apk/Makefile`: `PKG_VERSION=3.0.5`, `PKG_RELEASE=3`, source `b5a31c0d865342ad80be10d68f1bb3d3ad9b0866`).
- Host: Windows Git Bash; WSL2 Ubuntu 24.04, Go `go1.27.4`; Windows Node.js v26 for LuCI artifact check; headless Google Chrome 159 with CDP for the current-build browser checks.
- Browser route: `/cgi-bin/luci/admin/services/vpnmanager/overview` on `http://192.168.1.1`, authenticated through a temporary ubus/LuCI session created for the test and destroyed during cleanup.
- Baseline router state: production package absent, no `vpnmand`/Xray, five files in `/etc/vpnmanager`, no test nftables table, nft ruleset only `table inet fw4` (157 lines).

## 3. Acceptance criteria result

| Area | Requirement / criterion | Result |
|---|---|---|
| Fail-closed | Exact product config + only loopback SOCKS inbound; healthy, all-down, no WAN leak, recovery | **PASS** (F1 A1–A6) |
| C-11 | Source-backed apk-tools analysis and recommendation; no apk-tools change; no invented PASS | **FAIL on target original requirement**; investigation complete; **owner decision required**; no apk-tools modification |
| C-14 | Full ≥3600 s stable period, reset and recovery on target | **PASS** (19,862 s stable; reset verified) |
| LuCI Observatory | Current-build browser fault states, API/process correlation, console and recovery | **PASS** (8 scenarios, 0 console/page/failed-request errors) |
| W-03 | Every remaining scenario and individual criterion | **PASS per criterion**; measurements recorded; no numeric threshold invented; resource threshold remains an owner question (OUT OF PHASE) |
| Upgrade/sysupgrade | No prohibited operation; scope reconciled | **PASS for no-operation and reconciliation**; full sysupgrade/reboot/previous-release upgrade are Phase 8/9 scope (OUT OF PHASE for Phase 4) |
| Mandatory Phase 4 criteria | All PASS or owner-approved scope decision | **BLOCKED**: C-11 remains FAIL and no owner-approved scope/risk decision exists |
| Audit | No Critical or Major open findings | **BLOCKED**: open Major platform blocker C-11 remains; no new product defect found |
| Host checks | Focused Go, prerm hook, LuCI artifact, `git diff --check` | **PASS** |
| Router restoration | Hashes, processes, listeners, nft, WAN/DNS, preserved files | **PASS** |

## 4. Workstream A — exact product-generated fail-closed traffic test

### 4.1 Baseline configuration (A1)

Using the installed product API and the supported Phase 4 disable/enable lifecycle (not D-06 staged apply), the saved product setting `direct_on_failure=false` was applied. The exact product-generated configuration was captured before any test change:

- Original product configuration `/tmp/vpm165f1/product-config.json`, 3169 bytes, SHA-256 **`cbdc29ae07af266da8ba6ad056fb78a0a3dd19f75ac6878e52f26d8be65cb6bd`**.
- Structure: top-level keys `log`, `api`, `observatory`, `inbounds`, `outbounds`, `routing`; `inbounds: []`; API listener only `127.0.0.1:18085`; Observatory `subjectSelector: ["srv-"]`, `probeInterval: "300s"`, `enableConcurrency: true`; balancer `fallbackTag: "blackhole"`; no client interception listener or policy.
- Applied configuration identity: product status reported `selection.application_state: "applied"`, same `fallbackTag: "blackhole"`, applied profile `prf_default`, three servers. Task 160/165 evidence of save/PendingReconnect/applied blackhole is reused and was re-confirmed in the capture.
- Test Xray: pinned `/usr/bin/xray` `v26.11.9` SHA-256 `1d2987a9...`; test process PID **13352**, started only with the test copy described below.

### 4.2 Test-only inbound and structural diff (A2)

The original product config was kept unchanged. A temporary copy `/tmp/vpm165f1/test-config.json` (3372 bytes, SHA-256 **`e307d015580664e38b90abf3b02b7ed344ee5acc31bd00c8c7771bd78bacf14d`**) added exactly one object under `/inbounds`:

```json
{
  "tag": "vpm165f1-test-socks",
  "listen": "127.0.0.1",
  "port": 10810,
  "protocol": "socks",
  "settings": {"auth": "noauth", "udp": false}
}
```

Normalized structural diff against the product config:

- **`/inbounds`:** `[]` → one element at `/inbounds/0` with the object above.
- **No other JSON path changed:** API, Observatory, outbounds, routing rules, balancer/selector, `fallbackTag`, server settings, logs and `direct_on_failure` were byte-equal at their JSON paths.
- Listener: loopback only `127.0.0.1:10810`; no LAN/WAN listener, no routing rule for client traffic, no port collision.

### 4.3 Healthy traffic (A3)

- Xray PID 13352 started with the test copy; the SOCKS listener was loopback-only.
- Direct baseline egress (WAN): `ip=178.66.70.101`, `loc=RU`, `colo=DME`.
- HTTPS request through `127.0.0.1:10810` succeeded: curl rc 0, HTTP 200, egress `ip=45.136.116.241`, `loc=LT`, `colo=VNO`.
- Xray access log: `[vpm165f1-test-socks -> srv-srv-3f780010a56f]`.
- Temporary nft rule counter for direct test destination `1.1.1.1 tcp dport 443`: `packets 0 bytes 0`.

### 4.4 All-servers-unavailable fail-closed result and WAN leakage evidence (A4)

The only induced restriction was a narrow temporary nftables table `inet vpm165f1` blocking the exact configured server endpoint **`45.136.116.241` tcp/udp 443** (both transport protocols used by the configured servers). No unrelated traffic, WAN interface or route was altered. Before the restriction, the test table and counters were recorded; cleanup was `nft delete table inet vpm165f1`.

- All three Observatory probe rows became `alive: false`, `delay_ms: 99999999`, updated `last_try` timestamps.
- New HTTPS request through `127.0.0.1:10810`: **curl rc 35**, HTTP code `000`, total time **0.034 s**, SSL handshake EOF; no successful response body.
- Xray access log: **`[vpm165f1-test-socks -> blackhole]`**.
- **WAN leakage evidence:** no direct WAN egress occurred through the product/Xray path:
  - the nft output counter for the test destination `1.1.1.1 tcp dport 443` remained **`packets 0 bytes 0`**;
  - there was **no conntrack entry** for `1.1.1.1:443`;
  - the access log attributed the request to the `blackhole` outbound, not `direct`;
  - the expected direct WAN address `178.66.70.101` was not used; the only allowed test egress target in this path was the server endpoint, which was blocked.
- Xray PID 13352 remained alive. Unrelated router traffic (SSH/management) continued normally; no abort condition was reached.
- Product API status during the all-dead state showed fresh dead rows, `state=ok`, `engine_down=false`, and `fallback:{active:true, mode:"block", source:"derived", basis:"no_alive_outbound"}`; current-build UI showed the corresponding all-servers-unavailable blackhole note (section 7).

### 4.5 Recovery (A5)

- The temporary block was removed with `nft delete table inet vpm165f1`; the table was later deleted entirely.
- Probe at epoch 1797712465: all three servers `alive: true`, delays **250 / 251 / 360 ms**, `state=ok`.
- New HTTPS request through `127.0.0.1:10810`: **curl rc 0, HTTP 200**, egress `ip=45.136.116.241`, `loc=LT`, `colo=VNO`; access log `[vpm165f1-test-socks -> srv-srv-3f780010a56f]`.
- The direct test-destination nft counter remained `packets 0`.
- Same test Xray PID 13352 stayed alive throughout.
- Later product recovery after the cold-start fault also returned `state=ok` with all three rows `fresh:true`, `alive:true`, delays **207 / 227 / 231 ms** at `last_try=1797731240`; browser recovery check passed (section 7).

### 4.6 Restoration (A6) and acceptance (A7)

Test Xray PID 13352 and all temporary test Xrays were stopped; no listener remained on test ports; `inet vpm165f1` was deleted; product config and persistent settings were restored from baseline; service was stopped/removed during cleanup; WAN and DNS were verified normal. **A1–A7 PASS** using the exact product configuration with only the one loopback inbound addition; this also satisfies the Phase 4 exit-gate sentence “Use a loopback-only test path to verify a real connection before system-wide routing exists.”

## 5. Workstream B — C-11 apk-tools 3.0.5 investigation and decision proposal

### 5.1 Exact versions, sources and installation integration (B1)

- Target OpenWrt 25.12.6; installed `apk-tools` `3.0.5`. OpenWrt `package/system/apk/Makefile` specifies `PKG_NAME:=apk`, `PKG_VERSION=3.0.5`, `PKG_RELEASE:=3`, `PKG_SOURCE_VERSION:=b5a31c0d865342ad80be10d68f1bb3d3ad9b0866`, matching upstream tag `v3.0.5`.
- OpenWrt package patches `0001`, `0002`, `0010`, `0011`, `0100` do not touch the deinstall path or `src/database.c` purge branch. Source line references below are from the exact 3.0.5 source (`src/database.c`, `src/package.c`, `src/commit.c`); they were taken from the router's package metadata and the exact source tree, not inferred from a newer release.
- OpenWrt v25.12.6 `include/package-pack.mk` maps package `prerm` to the apk script type `pre-deinstall` (via `default_prerm` and `prerm-pkg`); packaging hook `packaging/vpnmanager/Makefile` uses that mapping.
- Installed package scripts and Task 165 target observations were used as the integration and observed-behaviour evidence.

### 5.2 Removal lifecycle traced in exact source (B2)

Purge path in `src/database.c`, `/* Just purging? */` branch at lines **3222–3230** (3.0.5):

```c
if (oldpkg != NULL && newpkg == NULL) {
    ipkg = oldpkg->ipkg;
    if (ipkg == NULL) goto ret_r;
    apk_ipkg_run_script(ipkg, db, APK_SCRIPT_PRE_DEINSTALL, script_args);  // line 3227
    apk_db_purge_pkg(db, ipkg, true, NULL);                                // line 3228
    apk_ipkg_run_script(ipkg, db, APK_SCRIPT_POST_DEINSTALL, script_args); // line 3229
    apk_pkg_uninstall(db, oldpkg);                                         // line 3230
    goto ret_r;
}
```

- Lifecycle sequence: `pre-deinstall <old-version>` → `apk_db_purge_pkg` (package file removal) → `post-deinstall <old-version>` → `apk_pkg_uninstall` (package database removal) → returns success.
- Non-zero exit handling: `src/package.c` lines 738–815, `apk_ipkg_run_script`, executes the script with `apk_db_run_script`; on non-zero/failed execution it sets `ipkg->broken_script = 1` and returns `ret = 1` (lines 810–811). The caller at `database.c:3227` **ignores the return value**. The purge continues to `apk_db_purge_pkg`, `post-deinstall` and `apk_pkg_uninstall`, and the purge branch returns 0.
- `src/commit.c` lines 480–499: commit errors are collected from `apk_db_install_pkg` return; the preceding `broken_script` read at line 482 is used only to gate a reinstall attempt for an old package, not to abort this purge. No error is propagated from the ignored pre-deinstall return.
- Ordinary removal and purge both enter this `oldpkg != NULL && newpkg == NULL` branch in the installed version; there is no separate ordinary-removal path that honours the pre-deinstall return. Upgrade (`newpkg != NULL`) is a different branch and was not tested or changed here.
- Persistent data: package removal does not remove `/etc/vpnmanager/*` or `/var/log/vpnmanager`; Task 165 and F1 cleanup confirmed all five baseline data files and logs remain after clean `apk del`. `post-deinstall` removes package-owned objects/cron line via package hooks; data preservation is independent of script exit handling.
- Upstream v3.0.8 still has the same ignored call at `src/database.c:3224` (observed during source comparison); this is recorded only as context. It does not change the conclusion for installed 3.0.5 and no package upgrade was performed.

### 5.3 Documented contract versus exact implementation (B3)

1. **Does official documentation promise that a non-zero pre-deinstall exit aborts package removal?** `apk-package(5)` Scripts (exact 3.0.5 source document) lists the script types including `pre-deinstall <old-version>` and `post-deinstall <old-version>` and says scripts are executed before/after removal, but makes **no promise** that a non-zero exit aborts removal. `apk(8)` documents environment, not an abort contract. OpenWrt's package documentation (`https://openwrt.org/docs/guide-developer/packages`, section `Package/prerm`) states: “If you need to abort removal, have the script return `false`.” OpenWrt's `package-pack.mk` maps `prerm` to `pre-deinstall`. Thus OpenWrt's documented package-script contract promises abort-on-non-zero; apk-tools' own installed manual does not document that promise.
2. **Does exact 3.0.5 implement that promise?** **No.** Exact 3.0.5 ignores the `pre-deinstall` return in the purge branch (`src/database.c:3227`), proceeds with file removal and returns 0.
3. **Is the observed behaviour a documented limitation or a discrepancy?** It is a **discrepancy between OpenWrt's documented `prerm` contract and the exact apk-tools 3.0.5 implementation**. It is not documented in `apk-package(5)` as an intentional limitation of script exit handling.
4. **Is there a supported package-script mechanism to prevent unsafe removal without changing apk-tools?** **No.** The only pre-removal hook is `pre-deinstall`, and its failure return is ignored in this path. `post-deinstall` runs after files are already removed; no other documented package-script control point can cancel removal. No package-manager wrapper, guard service or undocumented behaviour was introduced.
5. **Can VPN Manager preserve all required user data and avoid orphan processes even when removal cannot be aborted?** User data/logs are preserved on target (package files removal does not delete `/etc/vpnmanager` or `/var/log/vpnmanager`), and no process is killed by PID file. Avoiding orphan processes is **not guaranteed** if the package manager proceeds while an unsafe/live state exists: the hook detects and refuses with exit 1, but apk-tools removes package files and the running process can survive; the observed cases did not kill the orphan. Clean removal when service is stopped avoids orphans.
6. **Guarantees technically enforceable by VPN Manager:** clean-state removal succeeds; user data and logs are preserved per policy; the hook detects live `vpnmand`, Xray, orphan Xray/lock, invalid/symlinked PID states and prints a clear refusal; it exits 1; it does not kill processes by PID file and does not delete lock/PID state; cron/menu/ACL/package payload cleanup works in clean state; host tests prove hook logic. These are necessary but do **not** cancel an unsafe purge.
7. **Guarantees outside VPN Manager's control:** whether apk-tools honours a package-script failure and aborts purge/package-file removal; atomic cancellation on unsafe state; system package-manager upgrade/removal policy; the order in which apk-tools invokes hooks (`pre-deinstall` before file purge, `post-deinstall` after file purge); persistence of a live process after its files are uninstalled.

### 5.4 Observed target behaviour (reused, not re-run)

Task 165 target unsafe-removal cases (orphan Xray, held lock, invalid PID, live PID, symlinked PID) all showed the hook detecting the condition, printing a refusal and exiting 1; `apk-tools 3.0.5` still ran `post-deinstall`, removed package files and returned `apk del` rc 0. Persistent data were preserved; the orphan was not killed; lock/PID files were not deleted. F1 did not repeat the destructive purge experiment. F1 clean removal with service stopped returned rc 0, removed package files/init/logrotate config and the owned logrotate cron line, and preserved data.

### 5.5 Evaluated alternatives and decision table (B4/B5)

| Option | Platform support / source evidence | Ordinary removal and purge | Failure cases | Router / user-data impact | Satisfies exact C-11 wording? | Product or normative change |
|---|---|---|---|---|---|---|
| **A — product-level mitigation** | No documented package-script control point cancels purge; `pre-deinstall` return ignored (`database.c:3227`). A product hook could attempt safe shutdown/state preservation, but cannot stop apk-tools from removing files after hook returns. | Hook executes before purge; even an added shutdown/preserve step cannot cancel file removal. | Live/foreign/orphan state: files still removed; unsafe condition cannot be refused atomically; possible surviving process. | Data/logs can be preserved; router may keep a former process until manual stop; cleanup is not guaranteed. | **No** — cancellation guarantee is absent. | Product change would be required but still insufficient; normative relaxation would still be required. Not implemented. |
| **B — accept narrowly defined platform limitation** | Source and target evidence above: pre-deinstall refusal is unenforced on 3.0.5; clean removal and data preservation work. | Refusal message is printed but removal proceeds and returns 0; clean stopped removal works. | Unsafe/live removal removes package payload despite exit 1; an orphan/process can survive; operator must stop service/process before `apk del`. | User data/logs preserved; no PID-file kill; lock/PID state not deleted; residual operational cleanup needed. | **No** — original abort guarantee not met. | No product change now; **owner risk acceptance and normative acknowledgement required**. |
| **C — requirement clarification** | Same source/platform evidence; exact proposed revised wording below. | Requirement would explicitly define enforceable guarantees and the documented limitation. | Residual risk remains as in Option B, but is no longer an unmet hidden guarantee. | Data preservation and administrative preflight become the stated safety boundary. | **Only under owner-approved revised wording**, not by proving the original wording. | Normative wording change; no product change now. |

**Recommendation: Option C, combined with explicit Option B residual-risk acceptance.** The owner should approve a narrowly revised C-11 wording that records the platform limitation and the enforceable guarantees. Option A alone is rejected because no documented mechanism satisfies the original cancellation guarantee and adding speculative hooks would not change apk-tools behaviour. The original C-11 requirement is currently **FAIL on target** and is not marked PASS. If the owner does not approve revised wording/risk acceptance, Phase 4 remains BLOCKED on C-11 until a target platform/package-manager version that honours the documented `pre-deinstall` failure exists; changing apk-tools on this target is prohibited and was not done.

**Proposed revised C-11 wording for owner approval (not yet normative):**

> On the supported target (OpenWrt 25.12.6 with `apk-tools 3.0.5`), package removal safety is limited to the following enforceable guarantees: in a clean stopped state, `apk del` removes only package-owned files, removes the owned cron line and preserves `/etc/vpnmanager` user data and `/var/log/vpnmanager` logs; the `pre-deinstall` hook detects live `vpnmand`, live/orphan Xray, held locks and invalid or symlinked PID state, prints a clear refusal and exits non-zero, must not kill processes by PID file and must not delete lock/PID state; host hook tests cover these cases. Because `apk-tools 3.0.5` ignores the `pre-deinstall` exit status in the purge path (`src/database.c:3222–3230`), cancellation of package-file removal is **not enforceable** on this platform. Unsafe removal must be prevented by the documented administrative preflight: stop the VPN Manager service and confirm no live/orphan Xray before invoking `apk del`. The residual risk is that an unsafe `apk del` removes package files despite the refusal and may leave a running process requiring manual stop/cleanup; VPN Manager does not kill by PID file or delete user data.

**Residual risk under Option B/C:** if an operator runs `apk del` while the daemon/Xray/orphan/lock/PID state is unsafe despite the hook refusal, package files are removed, `apk del` can return 0, the refusal is not enforced, and a live process may remain until stopped manually. Data/logs remain preserved and no PID-file kill occurs.

**Owner decision required:** approve Option C exact revised C-11 wording and Option B residual-risk acceptance, or require Phase 4 to remain blocked until a supported package-manager version that enforces `pre-deinstall` failure is available. No decision is assumed here.

**Confirmation:** no apk-tools file, source, patch, binary or installed package was modified, rebuilt, downgraded or replaced; no package-manager upgrade or new purge experiment was performed in F1. Analysis used read-only source copies and existing Task 165 target evidence.

## 6. Workstream C — C-14 full 3600-second stable-period reset

- Normative source: installed init script uses procd `respawn {threshold: 3600, timeout: 5, retry: 5}`; procd's instance exit logic counts rapid respawns against `retry` within `threshold`, and once runtime reaches the threshold the counter is reset, allowing a later respawn. This matches `analysis/23-test-plan.md` scenario 154 (REQ-169).
- Task 165 scenario 153 exhaustion/recovery evidence is reused: repeated fast kills exhausted procd respawn after the configured attempts; no Xray was started by procd; manual start recovered; no infinite loop.
- F1 setup: with product Xray disabled (`intent=disabled`, no Xray), **five** rapid `SIGKILL`s of `vpnmand` moved the respawn sequence to the retry limit, producing PIDs `12789 → 13126 → 13167 → 13213 → 13256 → 13299` (log `/tmp/vpm165f1/c14-kills.log` in the temporary test directory).
- Stable period: PID **13299** started at epoch **1797711516** and ran untouched with no kill until **1797731378** — **19,862 seconds (5.52 h)**, far beyond the required 3600 s. `top`/`/proc/13299/stat` start time `66828251` and router uptime were recorded before the final kill.
- Reset test: at epoch **1797731378** PID 13299 was killed once with `SIGKILL` while `engine_down=true`, `intent=disabled`, no Xray running. Procd respawned a new **`vpnmand` PID 15718 after 5 seconds** at epoch **1797731383**. Because the prior respawn count was at the retry limit, a respawn proves the counter reset after the ≥3600 s stable runtime; without reset this failure would have exhausted procd respawn.
- After 7 more seconds (epoch 1797731390): only PID **15718** was running, no Xray, `service list` showed one `vpnmanager` instance `running:true`, `pid:15718`, respawn `{threshold:3600, timeout:5, retry:5}`; API status `running:false`, `state:DISABLED_BY_USER`, `engine_down:true`; log showed `intent=disabled: xray is not started` and `daemon started ... state=DISABLED_BY_USER ready=true`; no duplicate, no restart loop, no resource accumulation observed.
- Intended service state was then handled by cleanup: product disabled, service stopped, clean package removal; router baseline restored (section 12). **C-14 PASS** for full 3600 s stable reset and recovery; scenario 153 remains PASS from Task 165.

## 7. Workstream D — current-build LuCI Observatory fault states

All checks used the installed production build (`vpnmanager-0.2.0-r3.apk`) and the current production views, route `/cgi-bin/luci/admin/services/vpnmanager/overview`, headless Chrome 159, temporary authenticated LuCI session. API responses and process state were captured for every scenario. Evidence: JSON/HTML/PNG in the temporary `/tmp/vpm165f1/browser-out/` directory (removed during cleanup); no secrets are recorded here.

| Scenario | API / process evidence | UI text observed | Recovery / errors |
|---|---|---|---|
| Healthy baseline (`d-healthy`) | `observability.state=ok`; 3 rows `fresh:true`, `alive:true`; Xray PID 13657 alive; `engine_down:false`; no fallback | “Наблюдение — данные получены”; rows “доступен”, real delays, “актуально” | HTTP 200; 0 console/page/RPC errors |
| Stale >312 s (`d-stale`) | Pure stale final: Xray 13657 was SIGSTOPed after `last_try=1797730261` and resumed at 1797730618 with an input-drop rule so all probes hung ~5 s; API `state=stale`, all rows `fresh:false`, `alive:true`, `engine_down:false`, no fallback claim | “данные устарели”; each row “доступен” with old delay and “устарело”; no `99999999` shown as latency; no false engine down | Fault removed; recovery healthy checked separately; 0 errors |
| API error while Xray alive (`d-api-error`) | nft reject on loopback `127.0.0.1:18085`; API `error_code=api_error`, `engine_down:false`, `process.running:true`, PID 13657 | “служба наблюдения недоступна (api_error)”; Xray shown running; no server-dead rows or false engine-down | Fault removed; healthy recovery; 0 errors |
| RPC deadline exceeded while alive (`d-deadline-exceeded`) | Input drop on loopback API; API `error_code=deadline_exceeded`, `engine_down:false`, Xray alive PID 13657 | “служба наблюдения недоступна (deadline_exceeded)”; no false engine down/dead server | Fault removed; recovery; 0 errors |
| Unreadable settings (`d-unreadable-settings`) | Settings moved aside and later restored to exact baseline hash `acc89db...`; API fallback omitted, selection omitted, Xray still running | “Настройки недоступны: VM_ERR_NOT_FOUND…”, “Сохранённое значение `direct_on_failure` не загружено; изменение недоступно”, strategy “—”, mode “нет данных”; no specific DIRECT/blackhole fallback claim | Settings restored byte-identical; fallback returned; 0 errors |
| All servers unavailable (`d-all-servers-unavailable`) | All probes dead with sentinel; API `fallback:{active:true, mode:"block", basis:"no_alive_outbound"}`, `engine_down:false`, Xray PID 13657 | “Выбранные серверы недоступны. Трафик, предназначенный для VPN, не выходит напрямую (blackhole).”; rows “недоступен”, delay “—”, “актуально”; no `99999999` | Restriction removed; healthy recovery; 0 errors |
| Cold start / no data (`d-cold-start`) | Product Xray restarted with input-drop active; API at epoch 1797730935: PID 15481, `state=no_data`, `cold_start:true`, fallback `{active:true, mode:"block", basis:"cold_start"}`, `engine_down:false` | “холодный старт: наблюдений для выбранного набора серверов ещё нет”; cold-start blackhole fallback note; no false success/dead server | Input drop removed; probes recovered at 1797731240; 0 errors |
| Recovery (`d-recovery-healthy`, final `d-recovery-final`) | After fault removal, API `state=ok`, all 3 rows `fresh:true`, `alive:true`, `last_try=1797731240`, delays 207/227/231 ms, no fallback, PID 15481 alive | “Наблюдение — данные получены”; rows “доступен”, “актуально”; fallback and fault notes absent | HTTP 200; expected strings all present, forbidden fault strings absent; 0 console/page/RPC errors |

All final runs returned HTTP 200, expected labels present, no forbidden fault labels, **zero console errors, zero page errors, zero failed requests/RPC errors**. Each fault was induced reversibly through isolated loopback/API or input restrictions; no UI semantics were changed. **D PASS.**

## 8. Workstream E — W-03 remaining resource and stability scenarios

All variants used the pinned `v26.11.9` Xray, the same product three-server configuration basis, loopback SOCKS/API test copies only, and `probeInterval:"300s"`. Test-only listeners were `127.0.0.1` only. The four long-running variants stayed alive for about **4.64–4.68 h** (epoch ~1797712607 to ~1797729297–1797729439) with no crash, OOM, restart loop or router instability.

### 8.1 Individual criterion results

| W-03 criterion / required condition | Result | Evidence and exact scope |
|---|---|---|
| 1 — Observation scope | **PASS** | Product 3-server config and large variant produced statuses exactly for the outbounds matching `subjectSelector: ["srv-"]` (3 and 30 statuses); empty and non-matching prefix variants produced zero statuses and no unrelated outbound; DIRECT/blackhole/technical outbounds never observed. Under manual override, unselected server observations stay listed with `selected:false` per C-03 expected behavior and do not affect the verdict. |
| 2(a) — empty selector pre-start check | **PASS** | Static invariant `internal/xray/invariants.go:230` rejects an empty `subjectSelector` before start; compiler always emits non-empty `["srv-"]`; host/static tests pass; no target API bypass of the product pre-start check was used. |
| 2(b) — empty selector with check bypassed | **PASS** | Target empty-selector random variant (`variant-empty.json`, API 18086/SOCKS 10811) ran ~4.64 h: Observatory `state=no_data`, `statuses:[]` with **no RPC error**; no probe statuses, no crash; real SOCKS traffic returned HTTP 200 through VPN (`vpm165f1-empty -> srv-3f780010a56f`, later `srv-9d03e7828e6d`); `fallbackTag` did not trigger. Xray warning was confirmation only. Process stopped. |
| 2(b) — non-matching selector | **PASS** | Target non-matching variant (`selector:["nomatch-"]`, API 18087/SOCKS 10812) ran ~4.64 h: `state=no_data`, `statuses:[]`, no RPC error; error log warned `no outbound matches subjectSelector [nomatch-]` every 300 s; new SOCKS traffic failed closed with curl rc 35/HTTP 000 and access log `vpm165f1-nonmatch -> blackhole`; no accidental server selected. Corrected selector variant `["srv-"]` (PID 14580) recovered fresh alive statuses and SOCKS HTTP 200 via `srv-3f780010a56f`. |
| 3 — Concurrent probes | **PASS** | Large variant with **30 selected outbounds** (3 original + 27 cloned `srv-load-01..27`) had 30/30 statuses alive; one complete probe set wrote all 30 `last_try` timestamps within about 1 s (`1797729131/132→1797729432`); no three-probe limit or serial behavior. |
| 4 — Cycle boundary and sequential mode | **PASS** | Concurrent large-list cycles advanced from `last_try` 1797729131/132 to 1797729432, i.e. +300 s after the full set completed; no overlapping/accumulating cycle. Sequential variant (`enableConcurrency:false`, PID 13781) updated `3f78` at 1797728217→1797729118, `9d03` at 1797728517, `3bbe` at 1797728817: one outbound at a time ~300 s apart, no unexpected concurrency; per-outbound interval ~900 s for a 3-server pass, consistent with sequential mode. |
| 5 — Unavailable outbound and recovery | **PASS** | A4 all-dead probes showed `alive:false`, `delay_ms:99999999`, updated `last_try`; A5 recovery showed all alive 250/251/360 ms. Open-connection test probes dead at `last_try` 1797730570 (TCP) and 1797730565 (Hysteria2), then recovered fresh alive at 1797730871 with delays 217/227/231 ms. Failures were not reported as alive or hidden. |
| 6 — Strategy data | **PASS** | T-01–T-04 target evidence covers `random`, `roundRobin`, `leastPing`, `leastLoad`; ordinary `observatory` only (no `burstObservatory`); static configs contain only supported fields; no `HealthPing`/packet-loss/stability metric is used or claimed. |
| 7 — Honest availability | **PASS** | Current-build browser checks distinguish healthy, stale, API error, deadline, unreadable settings, cold start and all-dead; dead sentinel is not displayed as latency (`—`); no false engine down; no fallback claim when settings are unreadable; “no data”/“no live candidates”/API error remain distinct. |
| 8 — Resource measurement | **PASS** (measurement); numeric threshold **OUT OF PHASE** | CPU, RAM, load, concurrency, interval, duration, cycle duration, failures/recoveries recorded on target (section 8.2). No numeric CPU/RAM/cycle acceptance threshold is defined by W-03 or approved by the owner; none was invented or used as a PASS/FAIL limit. The threshold remains an open owner question, not a hidden PASS. |
| 9 — Fallback boundary | **PASS** | Exact-config all-server-down traffic (F1 A4) resulted in `blackhole` with no DIRECT WAN leak (curl 35, access log blackhole, no conntrack/direct counter); `direct_on_failure=true` DIRECT evidence is reused from Task 154/157; product API/browser show fallback as derived, not as a confirmed observation. |
| Open connection during fallback | **PASS** | See 8.3: existing stream stalled (retained, alive) while blocked; new connections went to blackhole; restrictions removed → existing stream resumed on the original server; no migration inferred or promised. |
| Connection migration | **OUT OF PHASE** | Not required by the contract; not promised. |

**W-03 summary:** all nine normative criteria have PASS evidence for the exact tested scope, with no aggregate concealment; the only non-PASS row is the unapproved numeric resource threshold (OUT OF PHASE/owner open question). Each scenario is individually accounted for in 8.2–8.3.

### 8.2 Measurements and resource headroom (E3)

| Measurement | Value / evidence |
|---|---|
| Configured servers / concurrency | Product 3 selected outbounds; large test 30 selected outbounds, 30 concurrent probes; sequential mode 1 at a time; `probeInterval=300s` |
| Probe timeout / interval | `probeInterval:"300s"`; observed probe hangs about 5 s when input-drop active (HTTP client timeout internal to pinned Xray); Hysteria2 TCP/UDP failure visible as closed pipe |
| Test duration | Four variants ~4.64–4.68 h (≈16.7–16.8 ks); open-connection stream ~23 min (epoch 1797729488→1797730880) |
| Cycle duration | Concurrent 30-outbound cycle: full set within ~1 s; next cycle +300 s after completion; sequential 3-server pass: per-outbound updates ~300 s apart, full pass ~900 s; product 3-server cycle ~300 s |
| Xray RSS | Empty ~30.4 MB; non-matching ~29.5 MB; sequential ~34.9 MB (34,856 kB); large-list 41.5→44.4 MB (41,500→44,416 kB) for 30 outbounds; Task 157/Task 165 baseline steady ~30–31 MB for 2–3 outbounds |
| `vpnmand` RSS | Task 165 baseline 12.1–18.7 MB; F1 long-run sample 16,244 kB (~16 MB); no growth trend observed |
| Xray CPU | Sequential total 681 ticks = 6.8 s over ~4.64 h; large-list total 2,907 ticks = 29.07 s since start (~0.17% of one core over ~4.68 h); low load |
| Router load / memory | Load average 0.02–0.06 during long runs (baseline 0.02–0.04); MemAvailable 34,324 kB lowest during the parallel four-variant + product run, 52,668 kB in the large-list sample; Task 157/165 baseline without parallel variants was ~84–104 MB available |
| Failures / recoveries | A4/A5 all-dead→recovery; open-connection block→recovery; non-matching corrected-selector recovery; all successful; no OOM, crash, unexpected restart or duplicate Xray; no interference with router management |
| Resource headroom | Even with four extra Xray processes running in parallel plus product, ~34 MB MemAvailable remained, load ≤0.06 and Xray CPU for 30 outbounds ≈0.17% of one core; normal single-product operation has larger headroom. No numeric threshold was approved or proposed as a requirement. |
| Material difference vs Task 157 | Large-list Xray RSS is higher (~44 MB vs ~30–31 MB baseline at 2–3 outbounds), explained by 27 additional cloned outbounds; parallel test variants lowered available memory from ~84–104 MB to ~34 MB; no instability. |

### 8.3 Open connection during fallback

- Controlled 20 MB stream at 20 kB/s through SOCKS `127.0.0.1:10815` started healthy at epoch 1797730373; access log `[vpm165f1-openconn -> srv-srv-3f780010a56f]`; at block time stream had **122,880 bytes**.
- Temporary output/input restrictions blocked the exact server endpoint `45.136.116.241` tcp/udp 443; nft drop counter recorded **76 packets / 3,955 bytes**; all probes became dead at last_try 1797730570/1797730565.
- The **existing stream remained alive** but stalled at **2,637,779 bytes** across samples at epochs 1797730588, 1797730618, 1797730736 and 1797730751 (samples repeated 2,637,779 bytes). It was not killed or reset by the fault.
- **New** SOCKS connection during fallback: curl rc 35, HTTP 000, 0.0338 s; access log `[vpm165f1-openconn -> blackhole]`; no direct WAN use.
- After restrictions were removed at 1797730736, the existing stream was still 2,637,779 bytes at +15 s (1797730751), then resumed on the **original server path** and reached **5,169,107 bytes** alive by epoch 1797730879. It did **not** migrate to another server; no migration is promised by the normative contract. The stream was terminated manually after recording.
- Recovery probe at 1797730871: all 3 fresh alive, delays 217/227/231 ms; new SOCKS curl HTTP 200 in 0.308 s via VPN egress `45.136.116.241` (`LT`/`VNO`). Test process stopped; no test Xray remained.

## 9. Workstream F — upgrade/sysupgrade scope reconciliation

**No upgrade or sysupgrade operation was performed:** no firmware upgrade, no sysupgrade image write, no sysupgrade restore, no VPN Manager package upgrade, no reboot-based recovery/upgrade experiment. Only `sysupgrade -l/-b` retention query evidence from Task 165 is reused (it lists the five `/etc/vpnmanager` files and `/etc/logrotate.d/vpnmanager` in the backup list; no restore/reboot).

| Item | Normative owner / exact requirement | Phase 4 explicit target-upgrade requirement? | Existing evidence | F1 status / classification |
|---|---|---|---|---|
| Package install / clean reinstall | Phase 8 Roadmap work and exit gate (“install/upgrade/remove/sysupgrade tests pass on the target”); Task 144/165 matrix T-08/T-14 | No normative Phase 4 work/exit-gate requirement for a new install; Phase 4 exit gate is subscription→config→Xray→loopback real connection | Task 165 clean reinstall production r3 PASS; F1 package remained installed from Task 165 and no new install/upgrade was done | **PASS/covered for existing evidence; Phase 8 owner**; no prohibited operation |
| Package removal (clean/ordinary) | Phase 8; C-11 safety criterion in Phase 4 matrix | Clean removal is part of safe lifecycle and C-11 evidence; no new removal behavior required | Task 165 ordinary removal PASS; F1 clean removal with service stopped PASS (files/cron removed, data preserved) | **PASS for clean scope; Phase 8 owner** |
| Unsafe removal / `pre-deinstall` | C-11 (Phase 4/platform criterion); package lifecycle hooks in `packaging/vpnmanager/Makefile` | Yes — C-11 is in the Phase 4 evidence matrix and acceptance criteria 4/11 | Task 165 target hook exit 1 ignored in purge path; F1 source investigation complete; no new purge experiment | **FAIL on target original wording; owner decision required**; not solvable by sysupgrade/upgrade tests |
| Package upgrade from previous product release | **Phase 8 explicitly:** Roadmap work “upgrade from previous package”; exit gate target install/upgrade/remove/sysupgrade tests. Matrix T-08/T-14 procedure also mentions upgrade. | Roadmap Phase 4 exit gate does **not** require it. Matrix row T-08/T-14 includes an upgrade step — this is a scope overlap, not a distinct Phase 4 exit-gate requirement. | Task 165 `0.2.0-r1` synthetic test probe → `0.2.0-r3` mechanics PASS (not a previous product release); no actual previous product release artifact available in workspace | **NOT TESTED — OUT OF PHASE for Phase 4 (Phase 8 owner)**; requirement retained, no operation performed |
| Firmware sysupgrade | **Phase 8:** Roadmap “sysupgrade preservation” and exit gate; Phase 9 full target plan includes sysupgrade | No explicit Phase 4 exit-gate requirement; C-11/package retention evidence only | Task 165 `sysupgrade -l/-b` retention query PASS (list only); full sysupgrade restore/reboot NOT TESTED; F1 none | **OUT OF PHASE for Phase 4 (Phase 8/9 owner)**; retention query PASS, full restore/reboot NOT TESTED |
| Backup/restore | Phase 8 “backup restore”; Phase 9 full target plan | No explicit Phase 4 requirement | Not tested in Phase 4; no F1 operation | **OUT OF PHASE (Phase 8/9 owner)** |
| Reboot recovery/autostart | Phase 9 target plan “boot/reboot”; matrix T-08 procedure mentions “reinstall and reboot” | No explicit Phase 4 exit-gate requirement; no reboot authorized | No reboot performed; Task 165 startup-failure/recovery evidence is not a reboot test | **OUT OF PHASE for Phase 4 (Phase 9 owner)** |

**Scope reconciliation conclusion:** the exact remaining normative conflict is limited to scope overlap: Phase 4 evidence matrix rows T-08/T-14 list upgrade/sysupgrade/reboot procedures, while Roadmap Phase 8 explicitly owns package upgrade from a previous package, sysupgrade preservation and target install/upgrade/remove/sysupgrade tests, and Phase 9 owns full boot/reboot/sysupgrade acceptance. No work or exit-gate wording of Phase 4 itself requires a router upgrade, sysupgrade or reboot. Those items are therefore marked **OUT OF PHASE for Phase 4** without removing them from the project; they remain recorded obligations for Phase 8/9. The only Phase 4 blocker in this area is C-11 unsafe removal under the prohibited apk-tools version, not the excluded upgrade/sysupgrade operations. No owner decision is required merely to keep them in Phase 8, but the owner/system owner must complete them in Phase 8/9 before release.

## 10. Changed matrix rows — traceability

| Requirement ID | Phase ownership | Previous status | New status | Evidence reference | Exact tested scope | Remaining limitation |
|---|---|---|---|---|---|---|
| C-04 | Phase 4 | PARTIAL | **PASS** | This report §7; `analysis/141`; browser-out evidence | Target API/process + current-build browser for cold-start/no_data, ok, stale >312 s, api_error alive, deadline_exceeded alive, unreadable settings, all-dead, engine-down (Task 157 scope) and recovery | None within tested scope |
| C-05 | Phase 4 | PARTIAL | **PASS** | This report §4, §7; Task 154/157/160 reuse | Exact product `direct_on_failure=false` config; loopback client traffic healthy/all-down blackhole/no leak/recovery; cold-start DIRECT (Task 154) and blackhole (F1); unreadable suppression; target UI; random/roundRobin unobserved non-claim host/raw-Xray evidence | No separate product-API random/roundRobin cold-start run was repeated in F1 |
| C-11 | Phase 4 / platform | FAIL on target | **FAIL on target (unchanged); investigation complete — owner decision required** | This report §5; Task 165 target evidence; exact apk-tools 3.0.5/3.0.8 source | Source/contract analysis, clean removal, preserved data, alternatives A/B/C, recommendation Option C+B | Original cancellation guarantee not enforceable on apk-tools 3.0.5; owner must approve Option C/B or keep blocked; no apk-tools change |
| C-14 | Phase 4 | PARTIAL | **PASS** | This report §6; Task 165 scenario 153 | Scenario 153 exhaustion/recovery reused; scenario 154 full 19,862 s stable, reset, respawn within 5 s, no duplicate/Xray/loop | None |
| T-03 | Phase 4 | PARTIAL | **PASS** | This report §4; Task 157/160 reuse | Exact product config hash `cbdc29ae...`, only `/inbounds/0` loopback SOCKS `127.0.0.1:10810`; healthy VPN, all-down blackhole, WAN leak evidence, recovery | None within tested scope |
| T-05 | Phase 4 | PARTIAL | **PASS** | This report §4, §7; Task 154/157/160/165 reuse | All Observatory states and fallback DIRECT/blackhole distinctions; current-build browser fault states + API/process correlation; recovery | None within tested scope |
| T-07 | Phase 4 | PASS (workflow; fault UI open) | **PASS (workflow + current-build fault-state UI)** | Task 165 run3; this report §7 | Task 165 18-step populated workflow; F1 8 Observatory fault/recovery browser scenarios | None within tested scope |
| T-08 | Phase 4/8 | PARTIAL | **PARTIAL (C-11 only)** | Task 165 lifecycle; F1 clean removal + §9 | Clean removal, data/cron policy, retention query, probe upgrade mechanics; no new upgrade/sysupgrade/reboot | C-11 FAIL; previous-release upgrade, full sysupgrade restore/reboot, backup/restore/reboot tests OUT OF PHASE for Phase 4 → Phase 8/9 |
| T-14 | Phase 4/8 | PARTIAL | **PARTIAL (C-11 only)** | Task 165 lifecycle; F1 clean removal + §9 | Clean production reinstall/removal/startup refusal/recovery/retention/probe upgrade; Logs integration unchanged | C-11 FAIL; previous-release upgrade and full sysupgrade/reboot tests OUT OF PHASE for Phase 4 → Phase 8/9 |
| W-03 | Phase 4 | PARTIAL | **PASS per criterion 1–9; numeric resource threshold OUT OF PHASE/open** | This report §8; `analysis/23` W-03 status | Empty/nonmatching selector, sequential, large 30-outbound concurrency/cycle, open connection fallback, measurements, all criteria individually assessed | Numeric CPU/RAM/cycle threshold not approved (owner open question, not invented); connection migration not required |

No other matrix rows changed. Requirement IDs, owners, previous/new status, evidence, tested scope and remaining limitations are recorded above; `analysis/141` and `analysis/23` contain the linked updates.

## 11. Defects

### Critical
None.

### Major
| ID | Defect / blocker | Status |
|---|---|---|
| M-165F1-01 (existing M-165-02 / C-11) | `apk-tools 3.0.5` ignores non-zero `pre-deinstall` in purge path (`src/database.c:3222–3230`), so package files are removed and `apk del` can return 0 despite hook refusal. Original normative C-11 cannot be met without changing the package manager, which is prohibited. | **Open platform blocker — owner decision required** (recommend Option C + Option B). Not a product code defect; no new product defect found. |

Task 165 Major M-165-01 (fail-closed traffic untestable) is **resolved** by the approved exact-config loopback inbound test; Task 165 Major M-165-03 verification gaps (C-14 scenario 154, current-build UI fault states, W-03 remaining cases) are **resolved** by F1 evidence. Upgrade/sysupgrade items are reclassified per section 9, not silently removed.

### Minor
| ID | Finding | Status |
|---|---|---|
| m-165F1-01 | During F1 clean `apk del vpnmanager` with service already stopped, the package `pre-deinstall` hook printed `* Command failed: ubus call service delete { "name": "vpnmanager" } (Not found)` because procd's instance was already absent; overall removal returned 0, package files/init/logrotate config and owned logrotate cron line were removed, and data were preserved. Cosmetic output only; no functional defect. | Documented; no code change needed |
| m-165F1-02 | No numeric W-03 resource threshold exists; measured values and headroom are recorded, threshold remains an owner open question. Not invented. | Documented; OUT OF PHASE/open question |
| m-165F1-03 | F1 did not rerun Task 165's existing Minor (init `start` rc 0 on symlinked runtime dir) or repeated probe-upgrade matrix; no regression observed and no relevant code changed. | Reused from Task 165; no new finding |

No product code was changed, so no code fix/test update was required. The existing host checks were re-run and pass (section 13).

## 12. Router restoration and cleanup

Verified after cleanup at epoch 1797731451 (UTC 2026-12-20 04:50):

- **Configuration/data hashes** (all OK against `/tmp/vpm165f1/backup/hashes.txt`, restored from baseline backup with `cp -a`, modes preserved):
  - `/etc/vpnmanager/profiles.json` `89139879c5e75d3662b6daf8b0e345db5856e0a4ac998d59aa39b8efa47bdb60`
  - `/etc/vpnmanager/servers.json` `9ca89fb61acd56e35daeeef069c9f14c856b039bf1d6a7225eeaa42fb6382a0a`
  - `/etc/vpnmanager/settings.json` `6abd5d247144cba8f404ec4e14c9a82d523326948b8a016535f896e217780e6f`
  - `/etc/vpnmanager/subscriptions.json` `442840767dd49b8b22cd5215923f298948d0b77a1cad8b62b59a9263f937cbd5`
  - `/etc/vpnmanager/xray/config.json` `504dad00d522feb4efd88570ce7a814d8d75ba467d08a135d6fb0151e999af54`
  - `/etc/config/network` `bbe52b60...`, `firewall` `552ad5f7...`, `wireless` `74437a31...`, `dhcp` `024d98b7...`, `uhttpd` `139afe79...` all match baseline hashes.
  - `/etc/crontabs/root` `5976dd1e3fd85f4da413b302eb5dbfcb043b1cfbc5fb27600a7f1f20228e93b3` (mode 0600; baseline one autoupdate line, owned logrotate line removed by package cleanup).
  - `/etc/vpnmanager` tree contains the five baseline files and empty `backup`, `last-good`, `xray` directories; no test profiles/assignments; settings is baseline 340-byte file.
- **Service/process state:** package absent (`apk info -e vpnmanager` rc 1); no `/usr/sbin/vpnmand`, `/usr/bin/xray`, init script, logrotate config or rc.d links; no `vpnmand`, Xray or test helper processes; no test listeners on ports 10810–10815 or 18085–18090.
- **Firewall/network:** temporary nft table `inet vpm165f1` deleted; nft tables only `table inet fw4`; ruleset 157 lines (baseline); default route unchanged `default via 95.55.24.1 dev pppoe-wan proto static`, LAN route unchanged; no firewall/network/UCI/DNS configuration changes.
- **WAN/DNS:** ping `1.1.1.1` rc 0; DNS via `127.0.0.1` resolved `openwrt.org` normally (authoritative answer returned; router DNS working).
- **Temporary objects:** temporary ubus/LuCI session destroyed; router `/tmp/vpm165f1`, `/tmp/vpnmanager`, `/var/run/vpn-manager` (and `/tmp/run/vpn-manager`) removed; test nft table removed; all test Xray/PIDs stopped; local `/tmp/vpm165f1` evidence directory is removed before publication.
- **Preserved:** `/tmp/vpm160-backup`, `/tmp/vpmtools`, pre-existing `/var/log/vpnmanager` directory and logs; `/etc/shadow` mode 0600 untouched (no content printed/recorded).
- No reboot was performed. No firmware, sysupgrade, upgrade or package-manager operation was performed; cleanup removed VPN Manager in a clean stopped state (`apk del vpnmanager` rc 0) and restored baseline.

## 13. Host and documentation checks

Run from the repository on `work` after the documentation/evidence updates (no source code changed):

- WSL2 Ubuntu 24.04 `go test -count=1 ./internal/xray ./internal/api ./internal/engine ./internal/ubus` — all four packages **ok** (exit 0).
- WSL2 Ubuntu 24.04 `bash tools/test-package-prerm.sh` — **PASS=70 FAIL=0** (exit 0).
- Windows Node v26 `node tools/luci/check-artifacts.js` — **PASS** artifact/LuCI consistency (exit 0).
- `git diff --check` — clean (exit 0).
- `git status --short` — only the intended Markdown edits plus the two protected untracked files.

## 14. Git state

- Branch `work`; base HEAD `2982b6f828857469fa483f8505d4274f987409fa`; final Task 165-F1 documentation commit is the HEAD of `work` after this report (reported with its SHA-256 in the owner reply and in `git log -1`).
- Normal fast-forward push to `origin work` only; **no merge, no force-push, no reset/clean/rebase, no branch deletion**.
- `main` / `origin/main` remains `4652df690ad83a3323c0f4e9ad917ddf88a85d6f`; no merge into `main`.

## 15. Final recommendation

**BLOCKED — owner decision required for C-11.**

All F1 technical closure work passed: the exact product-generated fail-closed path was target-verified with only the approved loopback SOCKS addition and showed no direct WAN leakage; recovery was verified; C-14 full 3600 s stable reset and respawn passed; current-build LuCI fault states matched API/process state with zero console/page errors; all W-03 criteria are individually accounted for with measurements and no invented threshold; upgrade/sysupgrade scope is reconciled without performing prohibited operations; router cleanup and WAN/DNS are verified; host checks pass; no Critical/Major **new** defect exists.

Acceptance criterion 11/12 is still not met because **C-11 remains FAIL against the original normative wording** on installed `apk-tools 3.0.5`, and no owner-approved requirement change or risk acceptance exists. Smallest next step: the owner explicitly approves Option C (revised C-11 wording in section 5.5) together with Option B residual-risk acceptance, or confirms Phase 4 remains blocked until a supported platform/package-manager version that honours `pre-deinstall` failure is available. No apk-tools modification is proposed or permitted. Do not merge into `main`; wait for explicit owner acceptance and separate merge authorization.
