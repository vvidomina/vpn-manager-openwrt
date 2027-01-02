# Document 23. Test Plan: Admission Conditions, Windows, Risks, Rollback

**U9 actualization (26.11.2026).** W-12 (Blocklists) and W-14 (DNS-to-device binding accuracy) are removed; W-03 and W-05 are rewritten for standard Xray; §4.2 (P0 gate) and §4.3 (R-05) are rewritten. Current-architecture scenarios are in §9. U8 scenarios related to excluded functions are marked historical. No test was executed.

Date: 22.11.2026
Basis: Specification v1.0 §16 (stages and sequence), §19; documents No. 9 (W-02…W-09; W-01 is forbidden in v1 and is not part of the plan), No. 14 (W-10 proposal), No. 17 (criteria), No. 21 (OQ).
Status: **W-11 executed and PASSED** (12/12, 50 PASS / 0 FAIL / 0 ABORT; No. 69 §17.4). The other windows were not started; each requires a separate plan and separate permission (Specification §1, §16). The historical note below that no test was executed refers to the edition before No. 69.

Actualization 24.11.2026: all OQ-01…OQ-13 are closed by owner decisions. Scenarios 34–41 were added for the approved decisions (OQ-06/07/08/10/11/12/13). **After independent review the checks were separated:** W-11 covers only rpcd identity/ACL (C3-13), W-14 covers only DNS-to-device binding accuracy; passing one does not replace the other. Scenarios 42–50 were added (C3-15, P0, and combinations of DNS priorities). **Corrective diff 24.11.2026:** scenarios 51–61 were added (Always DIRECT + User BLOCK/S1/S2/S3/ordinary lists/Quick Block, fallback recovery, independence of `server_health` and `excluded`), §4.2 (technical P0 gate), and §4.3 (UDP sessions, R-05). The scenarios are only described; none was executed. **U7 (25.11.2026):** scenario 51 was clarified (DNS decision and policy check, independence from record order), scenario 62 was added (no suitable server), §4.1 was expanded with the list available before W-14, and §8 was expanded with open items `identity_fields` and inclusion of `Malware`/`Phishing`. **U8 (25.11.2026):** Quick Block (P2 — UDP only, outside DNS) and `temp_blocklist_off` (P3 — ordinary lists only) were separated; scenario 44 was split into server level and service level; scenarios 63–68 were added (two values of `route_order`, Quick Block TCP/DNS, D3 before/after W-14, one successful server response, manual-selection priority); scenarios depending on open questions are marked not final.

---

## 1. Admission conditions for any window (gate)

A window does not start until **all** of the following are true:

1. A written plan for this exact window is approved: goal, commands, expected results, stop criterion.
2. A “before” snapshot exists: `nft list ruleset`, `ip rule`, `ip route`, `uci export`, `ubus list`, service state, `df -h`, free RAM.
3. A tested rollback exists for each step, executable without network if the network is affected.
4. It is confirmed that short access degradation is acceptable; the maximum interruption time is defined.
5. Device access exists not only through SSH over the tested channel (alternative: local access/console); otherwise there is a “locked door” risk.
6. All secrets in output are masked by the same filter as in `stage1/collect.sh`; window logs do not enter Git.
7. It is explicitly stated which files/rules will be created and how they will be removed.
8. No step changes `network`/`firewall` UCI (Specification §4, §5); if a step requires it, it is not executed and is escalated for approval.

**Immediate window stop:** growing dnsmasq error count; loss of default route longer than the declared interruption; traffic to a dead port; unintended network-settings change, including IPv6 (v1 does not change or measure it); daemon crash without recovery; overlay fill.

---

## 2. Testing levels

| Level | Where | What is checked | Network |
|---|---|---|---|
| Unit | locally | priority model (21 examples in No. 18 §8), validators, schemas, migrations, state calculation from signs | none |
| Integration | locally/emulation | API↔modules, apply/rollback transaction with fake adapters, journal, audit, Dry Run | none |
| Emulation (stage 2) | Docker/OpenWrt emulation | ubus/rpcd, ACL, nft syntax, `xray -test`, failure behavior | isolated |
| Device (stage 4) | AX3000T | W-02…W-11, W-13, W-15 (W-01 forbidden) | real |
| Acceptance | device + UI | scenarios §6 | real |

The router is **not** used as a development workstation (Specification §16).

---

## 3. Window sequence (Specification §16 + proposals)

Specification §16 sequence: **W-01**, W-02, W-04, W-05, W-06, W-10, then W-03, W-07, W-08, W-09. **W-01 is excluded from it** — forbidden by Specification §5; the v1 window starts with W-02. **W-07 and W-10 are not performed in U9:** there is no common event journal, no DNS subsystems and no DNS chains. Current sequence: W-02, W-04, W-05, W-06, W-03, W-08, W-09, then W-11, W-13, W-15.
Proposed additional windows (require approval): **W-11** (identity/ACL), **W-13** (UI intervals), **W-15** (`logrotate` and `crond`). **W-12** (Blocklists) and **W-14** (DNS-to-device binding accuracy) are removed and are not proposed in the active sequence; their cards are retained only as history.

> **W-01 — forbidden in v1 (C3-02, OQ-01 closed).** Specification §5 literally forbids IPv6 testing in v1; the preliminary sequence in §16, where W-01 comes first, contradicts this, and the prohibition applies. W-01 is **not “awaiting permission”** but is excluded from v1 entirely (including the read-only part). The v1 window starts with W-02. The IPv6 bypass risk has already been accepted by the user (Specification §5) and is not reconfirmed.

---

## 4. Test cards

### W-01. Client IPv6 egress — **FORBIDDEN in v1 (not executed)**

> The card is retained only as v2 groundwork. It is not executed in v1 in whole or in part; no IPv6 commands, measurements, prefix emulation, or IPv6 settings changes.

| Field | Value |
|---|---|
| What was to be determined | actual IPv6 behavior of the client (diagnostics, not policy) |
| Method | **not provided**: IPv6 commands, measurements, and prefix emulation are forbidden in v1 |
| Impact | not performed in v1 |
| Interruption | none (window does not open) |
| Criterion | **absent**: v1 has no W-01 execution criteria |
| Rollback | not required |
| Status | **forbidden in v1** (Specification §5); not executed in any window, including the read-only part and prefix emulation; v2 groundwork — a separate test plan |

### W-02. Offload A/B (T-12)

| Field | Value |
|---|---|
| Goal | check whether flowtable bypasses per-device policy, Always DIRECT, the UDP allowlist, and counters |
| Method | A/B: offload on/off; identical DIRECT/PROXY/UDP scenarios with and without allowlist; nft counters; throughput |
| Impact | possible degradation/CPU growth during the window; project rules are temporary |
| Interruption | up to 30 min when switching offload |
| Criterion | policy (Always DIRECT, UDP allowlist, balancer) is correct with offload **or** the need for a targeted exception is proven; global disable is not performed; no blocklist/Quick Block subsystem (Phase 6 per-rule BLOCK per D-39 is separate) |
| Rollback | restore offload settings; remove temporary rules; compare ruleset with snapshot |
| Risk | R3-07 |

### W-03. Observatory, strategies, and fallback (T-02) — U9 edition

**Goal:** confirm that standard Xray provides a consistent availability model without a custom health manager, and record fail-closed boundaries.
**Target version:** `XTLS/Xray-core` `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`, standard `main/distro/all` build, without local patches or feature trimming.
**Basis:** D-15 (standard upstream, no local patches) and U9 (standard Xray Observatory without a custom health manager, `enableConcurrency: true`, `probeInterval: "300s"`).

**Method / Procedure:**
1. **Conditions.** Use an isolated standard build and the target Xiaomi AX3000T under the approved test window and separate permission. Use several servers and a large subscription, one generated configuration for all runs, `enableConcurrency: true`, `probeInterval: "300s"`, and the agreed `probeUrl`; record the exact binary, commit, configuration, router firmware and measurement method. Do not change the router beyond the approved window.
2. **Inventory and static pre-check.** Read-only confirm the Xray version, standard upstream build, `observatory`, `probeUrl`/`probeURL`, `enableConcurrency`, four strategies, `fallbackTag`, outbound `blackhole`, and the actual observatory configuration fields. Run the static checks below before starting the router test.
3. **Selection and concurrency.** Confirm that only outbound matched by `subjectSelector` are observed; record the actual selected set and the number of simultaneous probes. With `enableConcurrency: true`, confirm that probes of the selected outbound are started concurrently and that there is no three-probe limit and no `maxParallel=3`.
4. **Cycle boundary and sequence.** Observe first and subsequent cycles. Confirm that a new cycle does not start until the whole current probe set has finished and the configured `probeInterval` pause has elapsed after that completion. Separately observe sequential mode so its per-outbound pause is not mixed with concurrent mode. Record the actual number of probes and the cycle duration, including the large-subscription case (scenario 105).
5. **Errors and unavailability.** Make one server fail immediately after a successful check, make a selected server unreachable, and make all servers unavailable. Confirm that failures are reflected in Observatory results, that recovery is visible after the next successful cycle, and that no observation is fabricated for an outbound that was not probed.
6. **Strategies and fallback.** Check `random`, `roundRobin`, `leastPing`, `leastLoad`, their actual differences, and fallback where the configuration provides it. Confirm that selection uses only data the standard Observatory provides; `HealthPing` is absent with ordinary `observatory` and must not be treated as a ping or stability monitor. Check empty and non-matching `subjectSelector` separately: the VPN Manager pre-start rejection of the empty value, and the engine behaviour when that check is bypassed and Xray is started with an empty selector. Check start without `observatory` when `fallbackTag` is set, and all servers unavailable with `direct_on_failure=true` and `false`.
7. **API and recovery.** Check the local gRPC `ObservatoryService.GetOutboundStatus` listener, response fields, empty result versus API error, and recovery after a failed probe set. Record the fate of open connections; migration is not promised.
8. **Resources.** Measure and record CPU and RAM on the target router before, during and after load, together with cycle duration and the number of concurrent probes. No numeric CPU/RAM or performance threshold is approved; the acceptable threshold remains an **open question to the owner**. Until it is decided, only measured values and observed behaviour are recorded.

**Criteria / PASS–FAIL:**

| # | Criterion | PASS | FAIL |
|---|---|---|---|
| 1 | Observation scope | Only outbound matched by `subjectSelector` are probed; the observed set equals the selected set | Any unselected outbound is probed, or a selected outbound is silently absent |
| 2 | Empty `subjectSelector` — two independent mechanisms | **(a) VPN Manager pre-start check:** the generator rejects an empty `subjectSelector` before Xray starts (No. 18 §7.2; scenario 110). **(b) Xray with the check bypassed:** Xray starts with an empty selector, the Observatory does not run a probe cycle, `GetOutboundStatus` returns an empty list without an RPC error, and `fallbackTag` does not trigger (No. 18 §7.2.1). The Xray warning is confirmation only, not the detection method | **(a)** an empty selector reaches the generated configuration without a rejection, or the pre-check is inferred from Xray logs instead of a static result. **(b)** with an empty selector a probe cycle or statuses appear, the empty list is reported as an API error, or `fallbackTag` fires |
| 3 | Concurrent probes | With `enableConcurrency: true`, probes of the selected outbound overlap in time; the actual number is recorded | Probes are serial, or a fixed three-probe limit is assumed |
| 4 | Cycle boundary | The next cycle starts only after the current full probe set finishes and the configured pause elapses | A new cycle overlaps the current set, or the pause is applied per outbound in concurrent mode |
| 5 | Unavailable outbound | An unreachable outbound is reflected as not alive with its last error, delay sentinel and updated `last_try_time`; recovery appears after a successful probe | A failed outbound remains “alive”, disappears without explanation, or failure is reported as success |
| 6 | Strategy data | Selection is consistent with the data standard Observatory provides; `HealthPing` is absent with ordinary `observatory`; no `burstObservatory` data is assumed | The test or UI relies on `HealthPing`, stability, packet loss or another field the standard Observatory does not provide |
| 7 | Honest availability | Absence of `HealthPing` is not presented as full ping monitoring; “no data”, “no live candidates” and “API error” remain distinct | The UI or report claims ping monitoring, stability measurement or load balancing that was not observed |
| 8 | Resource measurement | CPU, RAM, cycle duration and concurrency are measured and recorded on the target AX3000T | Values are claimed without measurement, or an unapproved numeric threshold is presented as a criterion |
| 9 | Fallback boundary | With no live candidate the configured `fallbackTag` applies; with `direct_on_failure=false` the result is `blackhole`, not an unplanned DIRECT | DIRECT appears without an explicit decision, or fallback is reported as a confirmed observation |

**Static check:**

1. `subjectSelector` is non-empty, matches the intended server outbound, and its prefix semantics are accounted for; an empty or non-matching selector is a configuration defect.
2. Balancer `selector` contains exactly the intended subscription servers, without DIRECT, `blackhole`, technical outbound or prefix collisions.
3. `fallbackTag` is present, points to an existing outbound, and is `blackhole` when `direct_on_failure=false`.
4. The `observatory` block contains only actual fields: `subjectSelector`, `probeUrl`/`probeURL`, `probeInterval`, `enableConcurrency`. Reject non-existent JSON parameters such as `timeout`, `attempts` and `maxParallel`; do not add `burstObservatory` or a custom health manager.
5. `api.listen` is an IPv4 loopback literal, `api.services` contains exactly `ObservatoryService` and `RoutingService` (existing ObservatoryService for read-only raw observations; RoutingService approved for only `GetBalancerInfo`/`OverrideBalancerTarget`, D-34), and no other API service is enabled; full local-process exposure of RoutingService is documented.
6. The generated configuration passes `xray run -test -c <path>` on the built binary; a successful static check does not replace the target-router test.

**Limitations:**
- W-03 checks the standard Xray Observatory and its strategies, not a monitoring system of VPN Manager; no own probes, health manager or `burstObservatory` are added.
- The standard Observatory does not implement a counter of consecutive failed probes; failure history and “N failures in a row” are not available from `GetOutboundStatus`.
- The 5-second HTTP client timeout is an internal source constant of the checked version, not a configurable JSON parameter; the actual duration on the target build is measured, not assumed.
- The VPN Manager pre-start check of an empty `subjectSelector` is documented as mandatory (No. 18 §7.2, scenario 110). It is implemented as the static pre-start invariant in `internal/xray/invariants.go:230` (empty `subjectSelector` rejected before Xray starts), and the compiler emits `["srv-"]`; part (a) of criterion 2 is therefore PASS by static/host check. Part (b) was verified on the target in Task 165-F1 (empty and non-matching prefix variants); an Xray warning is confirmation only, not a substitute for the pre-check.
- Static analysis and `xray run -test` do not replace tests on the target router and do not prove runtime behaviour.
- Results apply to the tested AX3000T and firmware; they do not confirm universal performance on other OpenWrt models.
- No CPU/RAM or performance threshold is approved; a threshold requiring a separate owner decision is an open question, not a PASS/FAIL value invented by this plan.
- The previous `30/8/3` model and `2/3` thresholds are historical and do not apply to the current implementation; they are not test parameters.

**Status (20.12.2026, Task 165-F1): PASS per criterion 1–9; numeric resource threshold remains an unapproved owner question (OUT OF PHASE, no threshold invented).** Reuse Task 152/154/157/165 evidence plus Task 165-F1 target results. Individual results: (1) observation scope PASS — 3-server product and 30-server large list returned statuses for all outbounds matching `subjectSelector:["srv-"]`; empty/nonmatching produced zero statuses and no unrelated outbound; manual-override unselected rows remain listed with `selected:false` per C-03 and do not affect the verdict. (2a) PASS — static pre-start invariant `internal/xray/invariants.go:230` rejects empty selector before start; compiler emits `["srv-"]`. (2b) PASS — target empty-selector random variant ran ~4.64 h with Observatory `state=no_data`, `statuses:[]`, no RPC error; traffic curl 200 via VPN (`vpm165f1-empty -> srv-3f78...`, later `srv-9d03...`), `fallbackTag` did not trigger, Xray alive; non-matching `["nomatch-"]` variant ran ~4.64 h with `no_data`, `statuses:[]`, no RPC error, warning `no outbound matches subjectSelector` every 300 s, traffic curl 35/HTTP 000 `vpm165f1-nonmatch -> blackhole`; corrected selector `["srv-"]` recovered fresh alive and curl 200 via `srv-3f78...`; both stopped. (3) PASS — large list 30 selected outbounds (3 originals + 27 clones): 30/30 statuses alive, probes complete within ~1 s, no three-probe limit. (4) PASS — large-list cycle `last_try` 1797729131/132→1797729432 (+300 s after full set), no overlap; sequential mode updates ~300 s apart (`3bbe` 1797728817, `9d03` 1797728517, `3f78` 1797729118 after 1797728217), one at a time, no unexpected concurrency. (5) PASS — A4 dead rows sentinel/updated `last_try`, A5 recovery 250/251/360 ms; open-connection probes dead at 1797730570/565 then recovered alive 217/227/231 ms at 1797730871. (6) PASS — T-01–T-04 strategies; ordinary `observatory` only, no `burstObservatory`/HealthPing/stability claim. (7) PASS — current-build browser distinguishes healthy, stale, api_error, deadline_exceeded, unreadable settings, cold start and all-dead; dead sentinel shown as `—`; no false engine down. (8) PASS for measurements — see below; threshold OUT OF PHASE. (9) PASS — exact-config all-down traffic blackholed with no WAN leak (F1 §4); DIRECT for `direct_on_failure=true` reused Task 154/157; fallback shown as derived. Empty/nonmatching recovery was verified with corrected selector variant PID 14580 (fresh alive + VPN traffic 200); an in-place empty→valid reload was not a separate test. Open connection PASS for contract: stream retained but stalled at 2,637,779 B while blocked (nft drop 76 pkts/3955 B), new SOCKS blackholed, restrictions removed -> same stream resumed on original server to 5,169,107 B by epoch 1797730879, no migration; recovery probe alive and new SOCKS 200. Measurements: variants ran ~4.64–4.68 h with no crash/OOM/restart loop; Xray RSS empty ~30.4 MB, nonmatch ~29.5 MB, sequential ~34.9 MB (CPU 6.8 s), large 30-outbound 41.5→44.4 MB (CPU 29.07 s total ≈0.17% one core); `vpnmand` ~16 MB; load 0.02–0.06; MemAvailable lowest 34,324 kB during parallel 4-variant + product run, 52,668 kB in large sample; Task 157/165 baseline steady Xray ~30–31 MB, MemAvailable ~84–104 MB, cycle ~300 s. Higher large-list RSS is explained by 27 extra outbounds. No numeric CPU/RAM/cycle threshold is approved; measured values and headroom only. Migration is not required (OUT OF PHASE). See `analysis/167-task165-f1-completion-report.md` §8 and `analysis/168-task165-f1-independent-audit-report.md`.
### W-04. Trial window, Xray start, rollback budget (T-06)

| Field | Value |
|---|---|
| Goal | measure `xray -test`, start time, listeners-ready, trial duration, full rollback |
| Method | series of apply operations with artificial failures at each phase; measure each phase |
| Impact | short interruptions; possible DIRECT exit between phases |
| Interruption | several windows of 10–20 s; total up to 15 min |
| Criterion | no traffic to a dead port; rollback returns last-good; durations recorded |
| Rollback | last-good + traffic check; on failure — emergency |
| Risk | appearance of “silent DIRECT” is recorded as a defect |

### W-05. Manual server override (T-03) — U9 edition
**Goal:** check override of one server without custom failover.
**Method:** pin a server with VPN active; verify by config that override is implemented by narrowing the balancer `selector` (variant A), not `SetOverrideTarget` (variant B: `fallbackTag` does not fire, No. 18 §7.4.1); ensure the balancer uses only it; shut down the pinned server; check `fallbackTag` firing (DIRECT with `direct_on_failure=true`, `blackhole` with `false`) and absence of trying other servers; return to automatic mode — check restoration of the selected strategy; successfully update a subscription in which the selected server remained — check override preservation and rebind to the new `srv_id`; update a subscription without that server — check reset to `auto`; check an update with changed server order.
**Criteria:** no custom server retry; mode is unambiguous in the UI; override is preserved only on exact match of the normalized configuration; when the server disappears the mode becomes automatic; open-connection behavior is recorded but not promised.

### W-06. Protocols (T-04)

| Field | Value |
|---|---|
| Goal | VLESS+REALITY, VMess, Trojan: import, config, connection, health |
| Method | one server of each type; invalid links, missing fields |
| Impact | switching between servers |
| Interruption | short |
| Criterion | all three work; invalid data is not shown as ready; significant parameters are not lost |
| Rollback | return to the previous server |
| Dependency | available servers of each type are needed (request to owner) |

### W-07. Ring journal — **superseded U9**

The window is not executed: there is no common event journal or ring Flash journal in v1. Logging consists of the application log `vpnmanager.log` and the two Xray logs `access.log` and `error.log`, plus bounded read-only viewing and rotation; it is checked in W-15, T-09 and scenarios 158–161 (Task 146). The card is retained as U8 history.

### W-08. Backup/restore (T-10)

| Field | Value |
|---|---|
| Goal | composition, size, permissions, warning, restore with schema check, restore without Geo |
| Method | create, unpack (check composition), restore, try an incompatible version |
| Impact | project configuration (not system) |
| Interruption | none if VPN is not restarted; otherwise short |
| Criterion | composition per D-10; Geo/logs absent; invalid archive rejected; profiles with Geo dependencies are not applied silently |
| Rollback | restore the working copy created before the test |
| Risk | R3-11 |

### W-09. Throughput, MTU, offload (baseline)

| Field | Value |
|---|---|
| Goal | three numbers (DIRECT / PROXY / without offload) under identical conditions; MTU/PPPoE |
| Method | measurements without installing new packages if possible; `iperf3` only with separate permission |
| Impact | channel/CPU load |
| Interruption | none |
| Criterion | numbers obtained under comparable conditions; conclusion about a targeted exception is justified |
| Rollback | restore settings; remove temporary files |

### W-10. DNS without dnsmasq restart — **superseded U9**

The window is not executed: there are no DNS subsystems, DNS chains, or upstream switching in U9 — all devices use the router's standard DNS (REQ-140). The card is retained as U8 history.

### W-11. rpcd identity and ACL — **only C3-13** (T-05, **EXECUTED — PASSED**)

| Field | Value |
|---|---|
| Goal | check how the daemon learns the caller from a valid rpcd SID (SID-only); what an unprivileged process sees; whether rights are separated. UID/GID and peer credentials are not a source of authority. **Does not check** DNS attribution: it does not exist in U9, W-14 is removed |
| Method | calls from a LuCI session; `ubus call` as root without a SID (expected refusal) and with a valid SID; attempt a call without a right; check that the actor comes from `session.get`, not UID |
| Impact | none (API calls only) |
| Interruption | none |
| Criterion | rights are separated; substituting a name in the request body does not grant access; refusal reason is logged; result is recorded separately; no DNS attribution in U9 |
| Rollback | not required |
| Risk | R3-12, OQ-11 |
| Admission | **only** to functional API implementation; Blocklists and DNS attribution do not exist in U9, the window is not a condition for removed functions |
| Clarification No. 66 | 12 checks — No. 60 §9; timeouts: 2 s — `session.access` from the daemon, `script_timeout × 500` ms — uhttpd check; `session.access` extends the login session, so the expiry scenario requires a pause without SID access. Details — No. 66 §4, No. 60 §9.2 |
| **Result** | **PASSED 12/12** in a single sequential run on Xiaomi AX3000T, OpenWrt 25.12.6 r33311, kernel 6.12.112: 50 PASS, 0 FAIL, 0 ABORT. All 13 objects registered on real `ubusd`, 48 methods match the registry; actor 14/14; `SIGSTOP` rpcd → refusal in 2.00 s; watchdog restored rpcd; mock fault-injection — 19 pass. Binary `d87bf3b4…`. Source — No. 69 §17.3–§17.4, No. 67, No. 68 |
| **Limitations (L-1…L-5)** | L-1: no persistent audit, `vpnmanager.audit.*` are stubs. L-2: ACL groups checked through `session.grant`, login with an ACL file was not checked. L-3: invalid `session.access` responses — mock, not modification of real rpcd. L-4: `TestValidConfigStarts` is unstable (not a regression). L-5: `uhttpd` version differs from the No. 66 pin. Details — No. 69 §17.5 |

### W-12. Blocklists — **removed (superseded U9)**

The window is not executed: the Blocklists subsystem is excluded from the project. The card is retained as history; requirements REQ-070…REQ-088 are marked superseded (No. 17 §15).

### W-13. UI update intervals (proposed)

| Field | Value |
|---|---|
| Goal | choose intervals 2–5/5/5–10/30–60 s by load and responsiveness |
| Method | measure CPU/ubus requests at different intervals and numbers of open tabs |
| Impact | daemon load |
| Interruption | none |
| Criterion | intervals create no noticeable load and do not “stick” |
| Rollback | restore previous values |

### W-14. DNS-to-device binding accuracy — **removed (superseded U9)**

The window is not executed: there is no individual DNS attribution, DNS filtering, or Blocklists in U9; DNS is the router's standard DNS for all devices (No. 18 §6). The card is retained as history.

### W-15. `logrotate` and `crond` (U9)

| Field | Value |
|---|---|
| Goal | confirm package, directives, schedule, and location for rotation of the application log and two Xray logs |
| Method | read-only check of feed and installed package; on an isolated build or authorized target — `daily` + `minsize`, `rotate 1`, `compress`, `copytruncate`; check `crond` startup and the marked `/etc/crontabs/root` entry; write real entries to `vpnmanager.log` and both Xray logs; trigger rotation; retrieve logs through `vpnmanager.logs` and the LuCI Logs page before and during/after rotation; verify `vpnmand` and Xray stay running; free-space control |
| Impact | flash write; on insufficient space — rotation error |
| Interruption | none |
| Criterion | package available in the official feed and installed as a dependency; exactly one marked VPN Manager entry in `/etc/crontabs/root`; unrelated entries preserved; repeated install/upgrade does not duplicate; removal deletes only the owned entry; a running `crond` is reloaded and a stopped one is not started; `vpnmanager.log` is actually written by `vpnmand` at mode `0600`; rotation no more than once per day and only when threshold is exceeded; `size` is not used; `vpnmand` and Xray are not restarted; logs remain retrievable through the API/UI during and after rotation; on insufficient space the log remains intact; threshold range confirmed |
| Rollback | restore rotation configuration and previous threshold |
| Risk | insufficient space; loss of part of records in the `copytruncate` window |
| Status | **PASS with limitations on AX3000T (16.12.2026, final `daf0d21` Test Build)** — `logrotate 3.22.0-r1` installed by `apk add`; marked command rotated three >1 MB logs into valid `.1.gz` archives, truncated active files kept inodes, `vpnmand` PID unchanged, API reads bounded and post-rotation writes continued without restart; unrelated cron line preserved and executed by `crond`. Xray was stopped, so its PID check is N/A; first invocation with absent `/var/lib/logrotate.status` initializes daily state and skips until the next day (test dated prior state entries to simulate the next daily run). See `analysis/146` §7. **Corrective timestamp check (17.12.2026, `19da809` Test Build):** controlled status wall time `2026-12-16-20:0:0` under `/etc/TZ MSK-3` produced API `last_run: 2026-12-16T20:00:00+03:00` and real Chrome displayed `16.12.2026 20:00:00 UTC+3`; see `analysis/146` §9. |

### 4.1 Admission conditions (U9)

| Condition | What it checks | What success opens | What it does **not** open |
|---|---|---|---|
| **C3-13 / W-11** | identity transfer through rpcd: only a valid SID, field `user` ignored; UID/GID and peer credentials grant no authority; standard rpcd ACL | functional API implementation | nothing beyond the API: no separate identity system |
| **Read-only audit of the network part** | router traffic does not go through the tunnel; client routing matches the model | confirmation of network behaviour | encoding and publication |

**Rule:** success of one window is not success of another; results are recorded separately (window, date, criterion).

**Removed in U9:** previous condition W-14 (DNS-to-device binding accuracy) and the related inclusion of individual Blocklists/DNS part D3 no longer apply — these functions are absent in U9. The previous wording “what is available before W-14” (general set of Blocklists, whitelist, `temp_blocklist_off`, S2/S3, Quick Block) refers to removed mechanisms and is preserved only in history (No. 33).

### 4.2 Router traffic exclusion — **not verified (U9)**

There is no separate P0 gate and no marking subsystem for service traffic in U9. Requirement **REQ-165** remains: the router's own traffic is not directed through the application's VPN tunnel (No. 18 §2, §3.1).

**Method:** read-only audit as part of the VPN routing window, with separate owner permission. Each flow from the list in No. 18 §3.1 is checked:

1. subscription download and bootstrap;
2. scheduled update via `crond`;
3. Observatory probes;
4. the tunnel's own external connection;
5. `dnsmasq` DNS queries to upstream;
6. system OpenWrt requests (NTP, packages).

For each, the actual path is recorded (interface, table, presence of an interception mark) without changing settings.

**Criterion:** none of the flows enters interception or the balancer; it is separately confirmed that the Xray connection to the server is not captured again (scenario 103); if capture is found, implementation stops until a separate decision.

**Limitation:** absence of verification does not give the right to claim the requirement is met on the device. Presence of the requirement in the document is not proof of P0.

### 4.3 Existing UDP sessions on path change (R-05) — **not verified**

There is no approved behaviour; TCP rules are not transferred to UDP. In U9 the actual behaviour is checked on transition to `fallbackTag` (DIRECT or `blackhole`) and after server recovery: whether existing UDP sessions are preserved, whether they terminate, and whether a leak to DIRECT occurs with `direct_on_failure=false`.

**Criterion:** behaviour is described by fact, without promises; with `false` there is no UDP leak to DIRECT. Quick Block is absent in U9, so its influence is not checked.

## 5. Correspondence of T-01…T-14 and W-windows (U9)

| T | Topic | Window | Status |
|---|---|---|---|
| T-01 | IPv6 and policy bypass | W-01 forbidden in v1 | not executed and not planned |
| T-02 | Server availability (Observatory, strategies, fallback) | W-03 | not executed |
| T-03 | Manual server override | W-05 | not executed |
| T-04 | Protocols | W-06 | not executed |
| T-05 | ubus/rpcd/ACL | W-11 | **PASSED** 12/12 (No. 69 §17.4); limitations L-1…L-5 |
| T-06 | Staged apply/rollback | W-04 | not executed |
| T-07 | Restricted JSON | stage 3 (without a window, if formats exist) | not executed |
| T-08 | Third-party components | preflight, read-only | partially (stage 1) |
| T-09 | Logging (application log and two Xray logs; bounded API and LuCI Logs page) | W-15 | **PASS on AX3000T (16.12.2026)** for application log, real browser LuCI page and Logs API; rotation PASS with limitations (Xray stopped, first-run `daily` state semantics); rotation `last_run` timezone correction PASS on AX3000T (17.12.2026, `19da809`); see `analysis/146` §7, §9 |
| T-10 | Backup/restore | W-08 | not executed |
| T-11 | Conntrack — **superseded U9** | not executed | not executed |
| T-12 | Flowtable | W-02 | not executed |
| T-13 | Subscriptions and auto-update | W-06 / stage 3 | not executed on the target; host tests implemented in Task 104: parsing, import, update, remove, IDs and override, long-operation lifecycle, scheduling, redirect and secret handling, persistence failure injection |
| T-14 | VPN states (including `FALLBACK_*`) | stage 3 + W-04/W-05 | not executed |
| — | `logrotate` of application and two Xray logs, retrieval during/after rotation, real `crond` | W-15 | **PASS with limitations on AX3000T (16.12.2026)**; rotation `last_run` timezone correction PASS on AX3000T (17.12.2026, `19da809`); see W-15 and `analysis/146` §7, §9 |
| — | Router traffic exclusion | read-only audit (§4.2) | not executed |

**Removed:** W-12 (Blocklists), W-14 (DNS-to-device accuracy) — windows are not executed, functions excluded. **Also removed:** W-07 (ring journal) — there is no common event journal in v1; logging is checked by W-15.

## 6. Functional acceptance scenarios (without a separate window, stages 2–3) — **U8 history; current scenarios are in §9**

**Device-related history note (2026-12-20):** rows 16, 17, 33 and 51–57 of this historical U8 table use superseded device/Quick Block/Blocklists/group/merge/profile/temporary-TTL semantics. They are retained as history only and are replaced by D-17…D-20 and current scenarios 162–219 in §9.2 (for example, Temporary DIRECT is now finite 1/6/12/24 h only, groups and manual merging do not exist, and offline cleanup/tombstones do not exist).

| No. | Scenario | Expected result |
|---|---|---|
| 1 | First start, `intent=disabled` | `DISABLED_BY_USER`, VPN does not start, no errors |
| 2 | Enable | `STARTING → ACTIVE` only after traffic proof |
| 3 | Manual disable | `STOPPING → DISABLED_BY_USER`, event `disabled_by_user`, no `DEGRADED` |
| 4 | `kill -9` Xray | rules removed/not raised, `DEGRADED/ENGINE_DOWN`, backoff, no traffic to a dead port |
| 5 | `kill -9` daemon | policy is preserved, procd restarts it, state is recalculated |
| 6 | Reboot with `intent=disabled` | VPN does not start |
| 7 | WAN down | `WAN_DOWN`, server is not blamed, no switching |
| 8 | All servers unavailable, subscriptions off, device with `proxy_fallback=on` | `PROXY_FALLBACK_DIRECT` + permanent banner; new connections — DIRECT, established ones are not migrated; devices without permission remain blocked (OQ-13) |
| 9 | Apply with invalid config | refusal before apply, last-good remains active |
| 10 | Failure in the APPLY phase | rollback, traffic check, event |
| 11 | Restricted import | provider profile is immutable, attempted edit → `VM_ERR_FORBIDDEN` |
| 12 | Blocklists: empty/broken response | version not created/rejected, active version unchanged |
| 13 | Blocklists: mass deletion | `needs_confirmation`, not applied without confirmation |
| 14 | Blocklists: failure after apply | auto-rollback, previous version active |
| 15 | Whitelist + user BLOCK | BLOCK preserved (P4 > P5) |
| 16 | Quick Block on/off | only UDP of the device is blocked; TCP follows normal routing; system traffic unaffected; after off the configuration is byte-identical; Always DIRECT unaffected (OQ-06) |
| 17 | Temporary DIRECT, timer expired | previous mode restored, audit recorded |
| 18 | Parallel changes | second request → `VM_ERR_BUSY` with `retry_after` |
| 19 | Stale revision | `VM_ERR_CONFLICT`, data not overwritten |
| 20 | Call without right | `VM_ERR_FORBIDDEN`, action not performed |
| 21 | Restore of incompatible schema | refusal with reason, current configuration untouched |
| 22 | Maintenance Mode | operations restricted, policy preserved, exit checks components |
| 23 | Diagnostic export | secrets masked, no auto-send |
| 24 | Dry Run and apply | same verdict, Dry Run has no side effects |
| 25 | Always DIRECT + ordinary Blocklist (ads/trackers) | DIRECT; `DIRECT_VIA_LIST` in Dry Run; no blocking in DNS or L3 |
| 26 | Always DIRECT + `Malware` domain (with active category) | BLOCK; `PROTECTED_BLOCK_KEPT`; blocking in DNS and L3; scenario not final until the category-inclusion decision (No. 21 §8.1) |
| 27 | Always DIRECT + `Phishing` domain (with active category) | BLOCK; `PROTECTED_BLOCK_KEPT`; blocking in DNS and L3; scenario not final until the category-inclusion decision (No. 21 §8.1) |
| 28 | Whitelist + `Malware` | BLOCK preserved; attempted exclusion rejected or ineffective |
| 29 | Whitelist + `Phishing` | BLOCK preserved |
| 30 | Temporary Blocklists disable + `Malware` | BLOCK preserved; ordinary categories not applied |
| 31 | Temporary Blocklists disable + `Phishing` | BLOCK preserved |
| 32 | DNS and L3 consistency | For one domain the decision matches at both levels; divergence is a defect (except permitted D2/P6 for ordinary categories) |
| 33 | Enabling Always DIRECT — UI | Warning shown; explains bypassing ordinary lists and preserving `Malware`/`Phishing`; device card has a permanent short explanation |
| 34 | DNS blocking of a domain | Answer `NXDOMAIN`; `0.0.0.0` not used; format not configurable in UI (OQ-08) |
| 35 | Blocklists change and DNS cache | Only records of the changed policy are invalidated; full reset not performed; established connections are not closed (OQ-08) |
| 36 | Individual Blocklists before W-14 | Function unavailable (absent or rejected with explanation); only the common set applies; same for Always DIRECT (OQ-07) |
| 37 | Restore without Geo, profile with Geo rules | Profile `Invalid` + warning with reason; profile not applied; last working policy preserved; no auto PROXY→DIRECT; re-validation after Geo added (OQ-12) |
| 38 | Restricted: profile change and subscription | Active profile change rejected with explanation; switching subscription allowed (OQ-10) |
| 39 | Call without session / with `user` field | Call without session rejected; SID required even for CLI; `user` field does not affect authorization; fail-closed, deadline ≤2 s, no retries or cache (OQ-11; W-11 PASSED — No. 69 §17.4) |
| 40 | Return from fallback | Only after three consecutive successful checks with 5-minute interval and VPN/DNS/routing checks; failure resets the counter; auto-return solely due to primary server recovery does not occur (OQ-13) |
| 41 | Server list: ping and “Check now” | With no fresh data — “Unknown”; manual check does not change priorities and does not connect; result recorded in the log (OQ-13) |
| 42 | 2 consecutive server failures | Server `DEGRADED`/`SERVER_UNREACHABLE`; no automatic switching; event recorded (C3-15, variant B) |
| 43 | 3rd consecutive failure | Server unavailable for failover; sequential switching to the next server by administrator priority starts; event with reason (C3-15) |
| 44 | Successful server check after failures | **Server level:** consecutive failure counter reset, `server_health` → `healthy` (from `suspect`/`degraded`) or `suspect` (from `unavailable`); service state unaffected. **Service level:** `ACTIVE` only after three consecutive successful checks with 5-minute interval + VPN/DNS/routing checks; three successes within five minutes do not meet the threshold (C3-15, D-03, No. 20 §2.2/§3) |
| 45 | Service traffic and P0 | Probes, list updates, bootstrap and recovery are not blocked by S1–S3 or user rules; ordinary LAN/application traffic does not receive P0; client label substitution impossible (P0). Until §4.2 is passed the scenario is described but not confirmed on device |
| 46 | User BLOCK + Whitelist | Blocking preserved (P4/D3 above P5/D1) |
| 47 | User BLOCK + ordinary Blocklist | Blocking preserved; source — User BLOCK |
| 48 | Whitelist + ordinary Blocklist | Whitelist removes **only** ordinary blocking; S1–S3 and User BLOCK unaffected |
| 49 | Active `Malware`/`Phishing` + Whitelist | Protected category continues to block in DNS and L3 (with active category); scenario not final until inclusion decision (No. 21 §8.1) |
| 50 | `temp_blocklist_off` | Disables only ordinary external categories (P6/D2); User BLOCK, S1–S3 and whitelist logic are not bypassed |
| 51 | Always DIRECT + User BLOCK | BLOCK in both DNS and policy decision (P4/D3 checked before P1); Dry Run — BLOCK with reason P4; no terminal DIRECT; result **independent** of profile record order and independent of `route_order` (two values checked: `block → direct` and `direct → block`); Dry Run shows reason P4; before W-14 the L3 part is checked, the DNS part — after W-14 (No. 18 §3.1, §5 item 1a) (R-01) |
| 52 | Always DIRECT + ordinary Blocklist | DIRECT in DNS and L3; `DIRECT_VIA_LIST`; scenario 25 detailed at both levels |
| 53 | Always DIRECT + `Malware` (with active category) | BLOCK in DNS and L3 (`PROTECTED_BLOCK_KEPT`); scenario 26 detailed; not final until category inclusion decision |
| 54 | Always DIRECT + `Phishing` (with active category) | BLOCK in DNS and L3; scenario 27 detailed; not final until category inclusion decision |
| 55 | Always DIRECT + User BLOCK + `temp_blocklist_off` | BLOCK preserved (P4 above P1 and P3); disabling lists does not change the result |
| 56 | Always DIRECT + system protected domain (S1) | S1/D0 rule applies; Always DIRECT does not change it; user BLOCK on such a domain rejected by validation |
| 57 | Always DIRECT + Quick Block (UDP and TCP) | UDP → DIRECT (P1 above P2); TCP → normal routing; DNS unaffected |
| 58 | Primary server recovery | No automatic return: after primary recovery the device continues on the current server; event recorded (R-02) |
| 59 | Return from fallback: last working server available | `last_working_server` is used, not primary or the highest-priority server; condition — three consecutive successful checks with 5-minute interval + VPN/DNS/routing checks |
| 60 | Return from fallback: last working server excluded | Next eligible server selected by the ordinary sequential procedure; excluded server not used |
| 61 | Excluded server recovered | `server_health` = `healthy`, `excluded` preserved; no automatic connection; status and event updated in the list (R-04) |
| 62 | Return from fallback: no suitable server | Device remains in `PROXY_FALLBACK_DIRECT`; no transition to non-working PROXY; no auto-return to primary; checks continue, event with reason recorded (R-02, No. 20 §2.2 item 7) |
| 63 | `route_order` and R-01 | Two `route_order` values (`block → direct` and `direct → block`) and two record orders yield one result — BLOCK; no terminal DIRECT; Dry Run shows reason P4; global sequence unchanged (No. 18 §3.1, §5.2) |
| 64 | Quick Block: UDP, TCP and DNS | Device UDP blocked (except P0); TCP follows normal routing; DNS answer unchanged; Quick Block does not participate in `dns_verdict`; after disable configuration matches (No. 18 §5 item 0a, §6) |
| 65 | `temp_blocklist_off` + User BLOCK + protected categories | Ordinary lists not applied; User BLOCK preserved (BLOCK); S1–S3 preserved **with active category**; Quick Block unaffected (No. 18 §3, No. 19 §6) |
| 66 | Individual DNS part D3: before and after W-14 | **Before successful W-14:** L3 part P4 blocks, individual DNS part D3 not activated, device DNS attribution not considered confirmed, UI does not promise DNS blocking. **After successful W-14:** D3 allowed, DNS and L3 compared for consistency, User BLOCK + Always DIRECT checked. W-14 was not run, so the “after W-14” part is not executed |
| 67 | Exit from fallback: both current manual selection and `last_working_server` eligible | **Expected result not defined** — owner question (No. 20 §2.2); scenario not considered final and does not confirm exit from fallback until priority is resolved; auto-return to primary forbidden in any variant (R-02) |
| 68 | One successful server response during fallback | Service remains in `PROXY_FALLBACK_DIRECT`; server `server_health` updated; consecutive success counter = 1; service does not enter `ACTIVE` (No. 20 §2.2/§3) |


---

## 7. Window protocol format

For each item: date/time, firmware and package version, “before” snapshot, commands, output (masked), observations, criterion met/not met, rollback performed, residual changes, status **passed / not passed / requires additional test**.

Prohibited: treating a test as passed without recorded output; hiding partial success; leaving temporary rules after the window.

---

## 8. What is currently blocked (U9)

| Item | State | What is needed |
|---|---|---|
| Permission to code | **lifted for stage 1; E2/E3 implemented** | further components (Storage/procd, Xray, network policy) require separate tasks and checks |
| Technical checks OQ-14/OQ-15 | **not checked** | scenarios 119–136; listener, local access UID/GID, stale and `leastLoad` on target build |
| Fail-closed gates G1–G7 | **not checked** | isolated build + read-only audit; scenarios 101, 108 |
| DNS route at `FALLBACK_BLOCK` | **not checked** | scenario 102 |
| Re-capture of probes and tunnel | **not checked** | scenario 103 |
| Xray version and feature support | **not checked** | read-only inventory / isolated build |
| `logrotate` and `crond` in build | **not checked** | W-15 and schedule check |
| Standard rpcd ACL | **PASSED within W-11** (12/12); login with ACL file — **not checked** (L-2) | separate full login check (L-2) |
| Router traffic exclusion | **not checked** | read-only audit with separate permission |
| Open-connection behavior at `fallbackTag` | **not checked** | W-03 scenario; connection migration not promised |
| Server UDP support | **not checked** | W-06 / scenario 106 |
| gRPC `ObservatoryService` | **not checked** | Xray version, loopback listener, service set and response fields; W-03 / scenarios 119–124 |
| `leastLoad` semantics and label | **not checked on device** | selection by available delay, absence of `burstObservatory` and honest UI text; W-03 / scenarios 126–130 |
| W-01 (IPv6) | **forbidden in v1** | not performed |
| Build, functional tests, tests on AX3000T | **not performed** | after documentation approval and separate permission |

**Removed in U9:** W-12 (Blocklists), W-14 (DNS↔device accuracy), P0 gate, `identity_fields` specification, inclusion of `Malware`/`Phishing`, manual-selection priority and `last_working_server` — corresponding functions or mechanisms do not exist in U9.

## 9. Current-architecture U9 scenarios (described, not executed)

Numbering continues the existing sequence; scenarios from previous editions related to excluded functions (Blocklists, Quick Block, P4, P0 subsystem, DNS Manager, custom failover) are considered historical and are not used for U9 acceptance. **Phase 6 closure note (D-22…D-33):** in old scenarios 69–232, any wording “no automatic DIRECT” is read with the refined scope: `direct_on_failure=true` applies approved configured DIRECT fallback only for engine/all-servers-unavailable/manual-stop/boot-restoration situations; Policy Manager/transaction failure never transitions to DIRECT. Scenario 245 is an accepted early-boot leak risk and never PASS. New normative scenarios are 233–273.

| No. | Scenario | Expected result |
|---|---|---|
| 69 | Router’s own connection (subscription update, probe) | not intercepted, follows normal OpenWrt routing |
| 70 | Client device with VPN | traffic goes through the balancer with the selected strategy |
| 71 | Always DIRECT | traffic DIRECT, tunnel not used, DNS shared; device permanent mode is `always_direct` (Phase 5 API/UI scenarios 162–219) |
| 72 | UDP port outside allowlist | DIRECT, firewall does not block |
| 73 | UDP port in allowlist, server supports UDP | traffic in tunnel |
| 74 | UDP port in allowlist, server does not support UDP | traffic does not silently go DIRECT; limitation recorded |
| 75 | Always DIRECT + port in allowlist | DIRECT (L1 above L2) |
| 76 | TCP and DNS when changing UDP allowlist | TCP/DNS behavior unchanged |
| 77 | Four strategies in UI | all four available, passed to config; `random` by default |
| 78 | `roundRobin` on several servers | new connections distributed round-robin, not sequential failover |
| 79 | `leastPing`/`leastLoad` before first Observatory results | behavior not equated to `random`; limitation visible in diagnostics |
| 80 | Cold start | unchecked outbound considered available; `COLD_START` in diagnostics |
| 81 | All servers unavailable, `direct_on_failure=true` | VPN-intended traffic DIRECT, permanent warning |
| 82 | All servers unavailable, `direct_on_failure=false` | `blackhole`, no leak to DIRECT |
| 83 | Servers recovered | new connections follow the strategy; fate of open connections recorded |
| 84 | Manual override **— SUPERSEDED in part by D-30/D-31** | historical: only the pinned server used; others not tried. Current behavior: manual preference, temporary backup failover, return after D-29 threshold (scenarios 257–258) |
| 85 | Pinned server down **— SUPERSEDED in part by D-30** | historical: narrowing `selector` and `fallbackTag` only. Current behavior: temporary available backup, preference retained; `fallbackTag`/DIRECT/block only if no replacement exists (scenario 257) |
| 86 | Return to automatic mode | selected strategy applies (current) |
| 87 | Successful subscription update with manual preference | server present in new subscription — preference preserved and points to new `srv_id`; server absent — mode `auto` (current) |
| 88 | Subscription update: network/HTTP/parse/0 servers | previous set preserved in full |
| 89 | Successful subscription update | set replaced atomically, IDs recreated |
| 90 | Auto-update off by default | no scheduled runs |
| 91 | Auto-update on (6/12/24) | first scheduled run by selected interval (no immediate request), then on schedule; manual download always available; UI does not show cron |
| 92 | Auto-update error | no unplanned retry cycle; next attempt scheduled |
| 93 | Log display | only `access.log` and `error.log`, 20/50/100 lines |
| 94 | Manual log cleanup | operation absent from UI and API |
| 95 | `logrotate`: `daily` + `minsize` 1 MB | each of the three files rotated independently, one compressed copy, Xray not restarted; no rotation if threshold not reached in a day; `size` not used; threshold not configurable, `set_rotation` absent |
| 96 | `logrotate` with insufficient space | error recorded, source log intact, Xray works; partial record loss in `copytruncate` window not denied |
| 97 | `logLevel=none` | both logs disabled; other values control error log |
| 98 | Dashboard on server/subscription error | no emergency service status; error in its own section |
| 99 | Dashboard on Xray crash | critical status and reason visible |
| 100 | DNS on profile/subscription change | DNS unchanged; remains standard router DNS |

### 9.1 U9-H architectural hardening scenarios (described, not executed)

Numbering continues §9. Each scenario includes preconditions, actions, expected result, diagnostic signs and status. **None was executed**; W windows were not started. Phase 6 closure supersedes parts of 84–87/109 and refines old “no automatic DIRECT” wording as noted at §9; current failure/selection scenarios are 233–273.

**Unified status format (clarified after U9-H3 review).** For all scenarios 101–157 one record is used: `**not executed** [Т]`. The first part states that the scenario was not run; `[Т]` denotes a technical-check requirement, not a successful test. Statuses `PASS` and equivalents are not used for any scenario. Scenarios 109–118 added from independent U9-H review (U9-H1); scenarios 119–130 from OQ-14 (variant B) and OQ-15 (variant A), report No. 37; scenarios 131–136 from review No. 38 (U9-H2, report No. 39); scenarios 137–141 from independent U9-H2 review (U9-H3, report No. 41); scenarios 142–152 from four owner decisions (gRPC deadline 2 s, `grace` 2 s, `respawn 3600 5 5`, singleton via `flock`) and task No. 46 (report No. 43); scenarios 155–157 from Task 144 (cron lifecycle, missing geodata asset, dependency/feed verification).

#### 101. Rule did not match with `direct_on_failure=false`

| Field | Value |
|---|---|
| Preconditions | built Xray config with G1–G6 (No. 18 §7.3.1); VPN enabled; `direct_on_failure=false`; known rule set and `outbounds` order |
| Actions | generate a client flow that matches no explicit rule (for example a new TCP destination port); observe route and counters; separately check `outbounds[0]` and presence of final catch-all |
| Expected result | flow goes to `balancerTag`; with no live servers — `blackhole`; no packets in WAN DIRECT |
| Success signs | catch-all counter grows; no new flow to target address in WAN; `xray -test` passes; default outbound is not DIRECT |
| Failure signs | flow visible in WAN; catch-all counter does not grow; no final rule in config or `outbounds[0]` is DIRECT |
| Status | **not executed** [Т] |

#### 102. All VPN servers unavailable: actual DNS route

| Field | Value |
|---|---|
| Preconditions | VPN enabled; `direct_on_failure=false`; client uses router DNS; known `dnsmasq` upstream |
| Actions | make all servers unavailable; from client resolve a new name and open a TCP connection intended for VPN; check `dnsmasq` and its upstream; separately check client DNS over TCP/53 and DoH |
| Expected result | DNS through router answers; VPN-intended TCP connection does not pass; DNS over TCP/53 and DoH do not pass; `access.log`/`error.log` are not treated as proof of DNS failure |
| Success signs | DNS answer received; connection to VPN address absent; `dnsmasq` upstream query goes to WAN |
| Failure signs | DNS does not answer (sign of §2/G1 violation); VPN traffic goes DIRECT |
| Status | **not executed** [Т] |

#### 103. Observatory and transparent proxy: re-capture of probes

| Field | Value |
|---|---|
| Preconditions | transparent interception enabled; Observatory with several servers; `probeUrl` available |
| Actions | run the cycle; trace Xray connection to the server and the check HTTP request; match marks/rules and counters; check absence of a loop |
| Expected result | probe goes through the selected outbound; external connection to the server goes to WAN without repeated interception |
| Success signs | Observatory logs show alive/delay; no delay growth across cycles; interception counters do not grow on the server address |
| Failure signs | delay grows from cycle to cycle; servers marked dead while server is available; loop visible |
| Status | **not executed** [Т] |

#### 104. Dashboard receives state by an allowed method

| Field | Value |
|---|---|
| Preconditions | OQ-14 closed by owner decision (variant B): source is local gRPC `ObservatoryService` on `127.0.0.1`, only this service in `api.services`, `observatory` block present |
| Actions | stop Xray, then start it; simulate server unavailability; check `status` and events; attempt to reach the listener from LAN |
| Expected result | critical Xray state visible via S2/S3; availability and `FALLBACK_*` fields filled from Xray with “observation / derived” separation; stopped process — `engine_down`/`DEGRADED/ENGINE_DOWN`, not `api_error`; listener unreachable from LAN |
| Success signs | `status` has no unconfirmed fields; LAN access rejected; no own probe; with API unavailable — `observability=error`, not VPN refusal |
| Failure signs | availability or `FALLBACK_*` appear without source; listener reachable from LAN/WAN; own probe created; return to variants A/C |
| Status | **not executed** [Т] |

#### 105. Large subscription: actual Observatory cycle time

| Field | Value |
|---|---|
| Preconditions | subscription with many servers (for example 100+); `enableConcurrency: true`; `probeInterval: "300s"` |
| Actions | start the cycle; record start and end time of all probes; measure CPU, RSS and socket count; repeat 3 cycles |
| Expected result | cycle ≈ 300 s + duration of the slowest probe (5 s timeout); memory and sockets do not grow between cycles |
| Success signs | measured values recorded; no resource growth |
| Failure signs | cycle time grows linearly with N (sign of sequential mode); memory shortage; socket exhaustion |
| Status | **not executed** [Т] |

#### 106. UDP in allowlist, server does not support UDP

| Field | Value |
|---|---|
| Preconditions | port in `udp.allowlist`; selected server without UDP support; VPN enabled |
| Actions | send UDP datagrams to the allowed port; observe response, `access.log`/`error.log`, counters; check that TCP and DNS are unchanged |
| Expected result | no silent DIRECT; observed behavior (outbound error, drop, no response) recorded as fact |
| Success signs | no UDP flow to target address in WAN bypassing the tunnel; behavior described without promises |
| Failure signs | datagrams go DIRECT; TCP/DNS change |
| Status | **not executed** [Т] |

#### 107. Xray restart with VPN active

| Field | Value |
|---|---|
| Preconditions | VPN active; rules applied; `intent=enabled`; known number of rules and chains |
| Actions | restart Xray (procd), then the application daemon; check process count and port owner (`ss -lntp`), rules, `intent`, state, continued traffic; separately ensure the old process is stopped before the new one starts |
| Expected result | one instance (no second listener on the same port); rules not duplicated; `intent` preserved; state recalculated from signs; no automatic DIRECT |
| Success signs | rule counters match before/after; second process absent; `status` does not show `ACTIVE` without S6 |
| Failure signs | duplicated rules; two processes or two owners of one port; `intent` reset; transition to DIRECT |
| Status | **not executed** [Т] |

#### 108. Xray crash with `direct_on_failure=false`

| Field | Value |
|---|---|
| Preconditions | VPN active; `direct_on_failure=false`; interception enabled |
| Actions | terminate the Xray process; send a new VPN-intended flow; wait for respawn; repeat; check procd attempt count and rule preservation; with `intent=enabled` check that state is not `ACTIVE` |
| Expected result | during the failure window the flow is dropped (dead listener), not sent DIRECT; state — `DEGRADED/ENGINE_DOWN`; after respawn traffic restores |
| Success signs | no flow in WAN bypassing the tunnel; `ENGINE_DOWN` visible; rules, `ip rule` and route preserved; procd attempt count recorded factually, not assigned |
| Failure signs | traffic goes DIRECT; policy removed; state remains `ACTIVE`; response type asserted without measurement |
| Status | **not executed** [Т] |
| Related | G7 (No. 18 §7.3.1); REQ-166 |

#### 109. Manual override and failure of the pinned server (historical U9 scenario; manual-only behavior superseded by D-30/D-31)

| Field | Value |
|---|---|
| Preconditions | VPN active; one server pinned; balancer config with `selector` containing only the pinned server tag; `direct_on_failure=false` |
| Actions | check config: composition of `selector`, absence of `SetOverrideTarget` calls; take down the pinned server; wait for Observatory cycle; send a new VPN-intended flow; repeat with `direct_on_failure=true`; check that other servers are not selected |
| Expected result | with `false` the flow does not go DIRECT and is rejected; other servers not used; with `true` standard DIRECT from `fallbackTag` applies; the local Xray API for override is not required |
| Success signs | `selector` contains only the pinned server tag; no selection of another outbound in `access.log`/counters; with `false` no DIRECT; with `true` DIRECT only through `fallbackTag` |
| Failure signs | with `false` the flow goes DIRECT; another server is selected; `SetOverrideTarget` is used; with `true` fallback does not fire (sign of variant B) |
| Status | **superseded in part by D-30/D-31; not executed** [Т]; current scenarios 257–261 |
| Related | REQ-133, REQ-132, REQ-205, REQ-206; No. 18 §7.4/§7.4.1, §7.3.1; No. 20 §4; W-05 |

#### 110. Empty `subjectSelector`

| Field | Value |
|---|---|
| Preconditions | generated configuration; VPN enabled; `fallbackTag` set |
| Actions | remove `subjectSelector` (make it empty); build the configuration; check the generator's static validation; start Xray and observe statuses and traffic |
| Expected result | the generator rejects the configuration before start; if the configuration is nevertheless started, the Observatory cycle does not run, there are no statuses, and `fallbackTag` does not trigger |
| Success signs | static validation does not accept an empty selector; the Xray warning is reproduced only as confirmation, not as a detection method |
| Failure signs | the configuration is applied without error; the absence of statuses goes unnoticed; the error is discovered only from Xray logs |
| Status | **not executed** [Т] |
| Related | G4; REQ-166; No. 18 §7.2; W-03 |
#### 111. Non-empty but mismatched `subjectSelector`

| Field | Value |
|---|---|
| Preconditions | config with `subjectSelector` matching no outbound; `fallbackTag` set; `direct_on_failure=false` |
| Actions | apply config; check static validation; take down all servers; send VPN-intended flow; compare outbound composition with selector |
| Expected result | static validation detects the mismatch before apply; without validation the cycle does not run, no statuses, `fallbackTag` does not fire and fail-closed is not ensured with `false` |
| Success signs | mismatch detected by generator; no “silently non-working” selector in config |
| Failure signs | config applied, with `false` flow goes DIRECT due to absence of statuses; defect visible only in logs |
| Status | **not executed** [Т] |
| Related | G4; REQ-166; No. 18 §7.2; W-03 |

#### 112. Prefix collisions in `selector`

| Field | Value |
|---|---|
| Preconditions | server tags where one is a prefix of another (for example `srv` and `srv2`), and technical outbound |
| Actions | build config with selector by short prefix; compare `Select` set with subscription server set; check that `direct`/`blackhole`/technical outbound did not enter |
| Expected result | generator detects collision and does not release config; actual candidate set exactly equals subscription server set |
| Success signs | collision detected statically; no extra tags in candidate set |
| Failure signs | `srv2` or technical outbound enters candidates; check compares only “at least one server present” |
| Status | **not executed** [Т] |
| Related | G4; REQ-166; No. 18 §7.2/§7.4.1; scenario 114 |

#### 113. G3: no DIRECT rule for VPN-intended traffic

| Field | Value |
|---|---|
| Preconditions | generated config with profiles, Always DIRECT, UDP allowlist; `direct_on_failure=false` |
| Actions | statically iterate rules: for each VPN-intended flow check that the first matching rule leads to `balancerTag`; separately check that DIRECT rules apply only to Always DIRECT and UDP outside allowlist |
| Expected result | no rule matching VPN-intended traffic yields DIRECT or removes the flow from `balancerTag` |
| Success signs | per-rule check report; no counterexamples; `xray -test` passes |
| Failure signs | DIRECT rule found for VPN flow; check limited to manual review without rule iteration |
| Status | **not executed** [Т] |
| Related | G3; REQ-166; No. 18 §7.3.1, §3 |

#### 114. G4: exact composition of `selector`

| Field | Value |
|---|---|
| Preconditions | config with known subscription server set and technical outbound |
| Actions | statically compute candidate set from all `selector` with prefix matching; compare with server set; separately check absence of `direct`, `blackhole` and technical tags |
| Expected result | candidate set exactly equals subscription server set; no foreign tags |
| Success signs | check compares sets, not mere presence of at least one match; mismatch blocks apply |
| Failure signs | check passes with an extra tag; prefix collisions ignored |
| Status | **not executed** [Т] |
| Related | G4; REQ-166; No. 18 §7.2/§7.3.1; scenario 112 |

#### 115. G5: value of `fallbackTag` and existence of outbound

| Field | Value |
|---|---|
| Preconditions | two configs: `direct_on_failure=true` and `false` |
| Actions | statically check `fallbackTag` value and presence of an outbound with that tag; remove outbound with `blackhole` tag and repeat |
| Expected result | with `true` — DIRECT, with `false` — `blackhole`; absence of outbound with the specified tag always a defect |
| Success signs | check fails on missing outbound even with `true`; values match setting |
| Failure signs | missing outbound not detected; check reduced to “DIRECT did not arise” |
| Status | **not executed** [Т] |
| Related | G5; REQ-166; No. 18 §7.3/§7.3.1 |

#### 116. Cold start `leastPing` and `leastLoad`

| Field | Value |
|---|---|
| Preconditions | fresh Xray start; no Observatory results; strategy `leastPing` or `leastLoad`; `direct_on_failure=true`; `fallbackTag` = DIRECT |
| Actions | immediately after start send a VPN-intended flow; observe route before and after first cycle; repeat with `direct_on_failure=false`; check diagnostics `COLD_START` |
| Expected result | until first results no candidates and `fallbackTag` applies: with `true` flow goes DIRECT, with `false` — `blackhole`; after cycle traffic returns to balancer |
| Success signs | DIRECT/`blackhole` window reproduced and recorded; UI does not claim protected VPN operation in this window |
| Failure signs | behavior described as “VPN works” without caveat; DIRECT hidden in the window; values differ from `fallbackTag` |
| Status | **not executed** [Т] |
| Related | REQ-130, REQ-132; No. 18 §7.2, No. 20 §8; W-03 |

#### 117. Diagnostic export per REQ-171

| Field | Value |
|---|---|
| Preconditions | VPN active; logs contain addresses, domains and tokens; test secrets prepared |
| Actions | open export dialog; check composition preview; decline and repeat with confirmation; unpack archive and check files; separately check `access.log`, domain names, IP, tokens/UUID/keys/passwords; ensure no network send and no schedule |
| Expected result | composition fixed and visible before confirmation; `access.log` not included by default; names are not considered removed due to IP masking; secrets masked; no auto-send; full anonymity not promised |
| Success signs | preview before confirmation; no secrets in archive; no network requests; UI wording does not promise anonymity |
| Failure signs | export created without confirmation; `access.log` silently included; domains remain under “masked IP”; network recipient exists |
| Status | **not executed** [Т] |
| Related | REQ-171, REQ-110; No. 13 §8.1, No. 20 §7.1, No. 17 §8 |

#### 118. UDP/53 when enabling the port in allowlist

| Field | Value |
|---|---|
| Preconditions | client DNS is standard router DNS (No. 18 §6.1); then port 53 added to `udp.allowlist` (No. 18 §6.2) |
| Actions | before enabling allowlist check client UDP/53 to external resolver (expected L2 DIRECT); add 53 to allowlist; repeat; separately check router DNS and `dnsmasq`; check with unavailable servers and `direct_on_failure=false` |
| Expected result | without allowlist UDP/53 goes DIRECT; with allowlist — to VPN balancer under general UDP policy; no hidden DNS-port exception; router DNS (`dnsmasq`) unaffected |
| Success signs | UDP/53 route changes only when allowlist changes; router DNS works in both cases |
| Failure signs | UDP/53 always excluded regardless of allowlist; router DNS stops working; separate DNS rule appears |
| Status | **not executed** [Т] |
| Related | REQ-150–REQ-153; No. 18 §5/§6.1/§6.2 |

#### 119. gRPC listener only on `127.0.0.1`

| Field | Value |
|---|---|
| Preconditions | built config with `api.listen: "127.0.0.1:<port>"` and `api.services: ["ObservatoryService"]`; Xray running; port number known |
| Actions | inspect listening sockets: `ss -lntp`, if absent `netstat -lntp`, if both absent `/proc/net/tcp` and `/proc/net/tcp6` with address/port decoding; check absence of `0.0.0.0`, router LAN address and `[::]`; run `xray -test` |
| Expected result | single TCP listener on `127.0.0.1:<port>`; IPv4 loopback; no other addresses for this port |
| Success signs | only `127.0.0.1:<port>` (IPv4 loopback), not merely an open port; no `0.0.0.0` or `::`; `/proc/net/tcp6` does not contain this port; `xray -test` passes; no extra packages installed just for the check |
| Failure signs | listener on `0.0.0.0`, LAN address or `::`; multiple listeners; port assigned without conflict check |
| Status | **not executed** [Т] |
| Related | REQ-168; No. 21 §4.2/§4.3; scenario 120 |

#### 120. No gRPC access from LAN and WAN

| Field | Value |
|---|---|
| Preconditions | same config; client in LAN; WAN external address known; firewall unchanged |
| Actions | from LAN client attempt to open TCP to router LAN address on API port and to `127.0.0.1`; from WAN — to external address; read-only check absence of rule opening the port |
| Expected result | connections from LAN/WAN rejected or time out; firewall rule for port absent; access possible only from the router itself |
| Success signs | no connection from LAN/WAN; no rule for the port in nftables; system UCI zones unchanged |
| Failure signs | port accessible from LAN/WAN; firewall rule added; port opened in `lan` zone |
| Status | **not executed** [Т] |
| Related | REQ-168; No. 21 §4.2; scenario 119 |

#### 121. Only `ObservatoryService` in `api.services`

| Field | Value |
|---|---|
| Preconditions | generated config; **gRPC client specified explicitly** (existing test client, isolated external stand, or pre-prepared tool in an allowed environment); installing packages on the router for the test is not required and not assumed |
| Actions | statically check `api.services` list; call `ObservatoryService.GetOutboundStatus` and ensure RPC passes; call methods of non-included services (`StatsService.GetStats`, `HandlerService.ListInbounds`, `LoggerService.RestartLogger`); separately check config with a typo in `ObservatoryService` name; do not use Reflection |
| Expected result | exactly one value `ObservatoryService` in `services`; `GetOutboundStatus` executes; other service methods return `Unimplemented`; typo gives `Unimplemented` on `GetOutboundStatus`, not a config error |
| Success signs | allowed method call passes; foreign calls `Unimplemented`; service enumeration not required and not performed; application checks service presence by call, not by absence of config error |
| Failure signs | extra services in config; Reflection used; typo leads to `observability=ok` without data |
| Status | **not executed** [Т] |
| Related | REQ-168; No. 21 §4.2/§4.3 |

#### 122. `GetOutboundStatus` returns outbound information

| Field | Value |
|---|---|
| Preconditions | two or more servers; Observatory cycle completed; one server taken down |
| Actions | call `GetOutboundStatus`; compare tags with subscription set; check `alive`, `delay`, `last_seen_time`, `last_try_time`, `last_error_reason`; take down server and repeat after cycle |
| Expected result | one record per server outbound; live one — measured delay and updated `last_seen_time`; dead one — `alive=false`, `delay=99999999`, non-empty `last_error_reason`, `last_seen_time` not updated |
| Success signs | tag set matches subscription; fields consistent with source behavior; no records for DIRECT/`blackhole` |
| Failure signs | records for non-server outbound; fields absent; delay sentinel treated as real delay |
| Status | **not executed** [Т] |
| Related | REQ-124, REQ-168; No. 21 §4.3; scenario 114 |

#### 123. Empty results differ from API error

| Field | Value |
|---|---|
| Preconditions | fresh Xray start (cycle not yet run); then configuration with typo in `api.services` (scenario 132) and stopped Xray |
| Actions | immediately after start call `GetOutboundStatus` — RPC succeeds, list empty; apply config with service typo and repeat — expected `Unimplemented`; stop Xray and repeat — expected transport error with process absent |
| Expected result | empty list → `no_data`; `Unimplemented` with running Xray → `api_error`; `connection refused` with stopped process → `ENGINE_DOWN`, not `api_error`; states not mixed |
| Success signs | three distinct states; with empty list no “servers unavailable” text; `Unimplemented` not treated as engine failure |
| Failure signs | empty response treated as error or “all servers dead”; `Unimplemented` and `connection refused` treated the same; API error presented as VPN failure |
| Status | **not executed** [Т] |
| Related | REQ-168; No. 20 §3.1/§7.2; No. 21 §4.3; scenarios 132, 133 |

#### 124. API error with running Xray is not presented as VPN failure

| Field | Value |
|---|---|
| Preconditions | VPN active; traffic flowing; typo in `api.services` (`ObservatoryServce`), Xray running |
| Actions | check Xray process; call `GetOutboundStatus` (expected `Unimplemented`); open `status` and Dashboard; check controlled traffic; fix service name and restart Xray |
| Expected result | `observability=error` with `error_code=unimplemented`; `ENGINE_DOWN` not set; traffic continues; after fix — `ok` |
| Success signs | observability error in separate field; service not declared failed; traffic not declared non-working |
| Failure signs | VPN marked failed; `ENGINE_DOWN`; traffic declared non-working without grounds; `no_data` instead of error |
| Status | **not executed** [Т] |
| Related | REQ-168, REQ-169; No. 20 §7.2; scenario 132 |

#### 125. Dashboard does not present derived fallback as observation

| Field | Value |
|---|---|
| Preconditions | all server outbound dead according to Observatory; `direct_on_failure=false` |
| Actions | open Dashboard and `status`; check fields `servers`, `fallback`, `observability`; check wording; establish a controlled connection to a test recipient with logging of source/address/port (or packet capture) and determine actual path; do not use `access.log` as sole proof |
| Expected result | `servers` — observation; `fallback` — derived (`source=derived`, basis “no live outbound”); wording does not assert that Xray applied `fallbackTag` |
| Success signs | field marked derived; text includes caveat; `alive/delay` match API; path confirmed by network evidence, not application log |
| Failure signs | “fallback active” presented as fact; no mark; derived mixed with observation |
| Status | **not executed** [Т] |
| Related | REQ-168, REQ-124; No. 12 §4.1; No. 20 §3.1 |

#### 126. `leastLoad` available in UI and applied

| Field | Value |
|---|---|
| Preconditions | supported Xray version; VPN configured |
| Actions | open strategy list; select `leastLoad`; apply; check generated config |
| Expected result | strategy present and applied; `leastLoad` in config; `burstObservatory` absent |
| Success signs | selection saved and applied; one strategy `leastLoad` in config; no `burstObservatory` |
| Failure signs | strategy hidden or unavailable; `burstObservatory` enters config; another strategy applied |
| Status | **not executed** [Т] |
| Related | REQ-130, REQ-131; OQ-15 A; scenario 130 |

#### 127. `leastLoad` label does not promise stability or load

| Field | Value |
|---|---|
| Preconditions | UI with strategy list and hint; diagnostics screen |
| Actions | check label, hint and diagnostics text; search for forbidden wording in UI strings and UI documentation |
| Expected result | label “`leastLoad` — selection by Xray’s available estimate”; explanation about delay data and absence of guarantee of measuring load/stability; no forbidden wording |
| Success signs | texts match; limitation visible to user |
| Failure signs | “most stable server”, “minimum load”, “lowest load” |
| Status | **not executed** [Т] |
| Related | REQ-130; No. 18 §7.1; No. 21 §4.4 |

#### 128. Cold start `leastLoad` and `fallbackTag`

| Field | Value |
|---|---|
| Preconditions | strategy `leastLoad`; `direct_on_failure=true`; fresh Xray start |
| Actions | immediately send VPN-intended flow; call `GetOutboundStatus` (expected empty list); repeat after first cycle |
| Expected result | before results — `fallbackTag` → DIRECT; `observability=no_data`; after cycle — `results_received` and selection by available delay |
| Success signs | DIRECT window recorded; `no_data` not shown as “servers unavailable”; data appears after cycle |
| Failure signs | DIRECT hidden; empty result declared a failure; behavior described as protected VPN operation |
| Status | **not executed** [Т] |
| Related | REQ-130, REQ-132, REQ-168; No. 18 §7.2; scenario 116 |

#### 129. Diagnostics reflect actually received data

| Field | Value |
|---|---|
| Preconditions | several servers, some dead; API available |
| Actions | open diagnostics; compare `alive`/`delay`/time with API response; on isolated stand feed a snapshot with `last_try_time` older than TTL (scenario 135) and check `stale`; reproduce `api_error` via service typo (scenario 132); separately — `no_candidate` |
| Expected result | values match API; `stale` by TTL formula (No. 20 §7.2); `api_error` separate; `no_candidate` ≠ `no_data`; `fallback_expected` marked derived; engine failure shown separately |
| Success signs | states distinguishable and do not substitute each other; time of check shown |
| Failure signs | data invented or stale presented as current; “no data” = “no servers”; API error = Xray failure |
| Status | **not executed** [Т] |
| Related | REQ-168, REQ-090; No. 20 §7.2 |

#### 130. `burstObservatory` absent from configuration

| Field | Value |
|---|---|
| Preconditions | any profile and any of the four strategies |
| Actions | statically check the generated config for `burstObservatory`; check for `health_ping` in the API response |
| Expected result | `burstObservatory` absent; `health_ping` not populated; ordinary `observatory` with approved parameters applies |
| Success signs | search in config empty; `health_ping` absent; `probeInterval`/`enableConcurrency` parameters unchanged |
| Failure signs | `burstObservatory` appeared; UI or diagnostics rely on `HealthPing` |
| Status | **not executed** [Т] |
| Related | REQ-131; OQ-15 A; No. 21 §4.4; scenario 126 |

#### 131. Listener bind error before Xray start

| Field | Value |
|---|---|
| Preconditions | two independent cases: **A** — port from `api.listen` occupied by listener **without** `SO_REUSEPORT` (ordinary process); **B** — port occupied by listener **with** `SO_REUSEPORT` (for example another Xray instance of same UID). In both: last-good configuration exists; `intent=enabled` |
| Actions | case A: start Xray with config; check process exit code, stderr/log, `xray -test`; check that last-good config and policy are not replaced; check `status`/events. Case B: start Xray; check whether both processes bind the same port; send controlled request; check listener owner and port owner; check `status`/events; check that no second instance is used |
| Expected result | case A: process does not start, error recorded, last-good preserved, `intent=enabled` remains, state not `ACTIVE`, no automatic DIRECT. Case B: both bind the same port; the second instance is not considered primary; ownership ambiguity recorded; no silent use of the second process; `status` shows `api_error` or `engine_down`, not `ok`; no automatic DIRECT |
| Success signs | case A: nonzero exit code, clear error, unchanged last-good, no application of new config. Case B: both owners visible, ambiguity recorded, no successful use of the second instance, no DIRECT |
| Failure signs | case A: error hidden; new config applied despite failure; `intent` reset; state becomes `ACTIVE`. Case B: second instance used silently; ambiguity not recorded; DIRECT arises |
| Status | **not executed** [Т] |
| Related | REQ-168, REQ-169, REQ-172; No. 20 §7.2/§8.1/§8.2; No. 21 §4.2 item 10; scenarios 107, 137 |

#### 132. Typo in `api.services`

| Field | Value |
|---|---|
| Preconditions | config with `api.services: ["ObservatoryServce"]` (typo), Xray running, VPN active |
| Actions | call `GetOutboundStatus` (expected `Unimplemented`); check `status` and Dashboard; check controlled traffic; fix name and restart Xray |
| Expected result | `observability=error`, `error_code=unimplemented`; `ENGINE_DOWN` not set; traffic continues; after fix — `ok` |
| Success signs | error in separate field; service not declared failed; traffic not declared non-working |
| Failure signs | VPN marked failed; `ENGINE_DOWN`; traffic declared non-working without grounds; `no_data` instead of error |
| Status | **not executed** [Т] |
| Related | REQ-168, REQ-169; No. 20 §7.2; scenario 124 |

#### 133. Allowed and rejected gRPC services without Reflection

| Field | Value |
|---|---|
| Preconditions | generated config with `api.services` containing exactly `ObservatoryService` and `RoutingService` on literal IPv4 loopback (Phase 6 D-34; historical Phase 4 single-service expectations are superseded); Xray running; gRPC client specified explicitly (existing test client, isolated external stand, or a pre-prepared tool in an allowed environment); package installation on the router for the test is not required and not assumed |
| Actions | call `GetOutboundStatus` and confirm the RPC passes; call methods of non-included services (`StatsService.GetStats`, `HandlerService.ListInbounds`, `LoggerService.RestartLogger`); separately check a config with a typo in `ObservatoryService`; check that Reflection is not used; check that the API does not leak to the network |
| Expected result | exactly one value `ObservatoryService` in `services`; `GetOutboundStatus` executes; methods of other services return `Unimplemented`; a typo gives `Unimplemented` on `GetOutboundStatus`, not a config error |
| Success signs | allowed method call passes; foreign calls return `Unimplemented`; service enumeration is not required and is not performed; the application checks service presence by a call, not by absence of a config error |
| Failure signs | extra services in config; Reflection used; typo leads to `observability=ok` without data |
| Status | **not executed** [Т] |
| Related | REQ-168; No. 21 §4.2/§4.3 |

#### 134. Local gRPC access from different UID/GID values

| Field | Value |
|---|---|
| Preconditions | Xray running as root; config `api.listen: 127.0.0.1:<port>`; port known; test users with different UID/GID (including nobody/nogroup and root) |
| Actions | call `GetOutboundStatus` as root (expected success); call it as a non-root user (for example nobody) (expected success, because loopback has no authentication); check socket owner via `ss`/`/proc`; check that Xray performs no UID filtering |
| Expected result | both calls succeed; no UID/GID-based access control at the gRPC level; access is limited only by the `api.listen` bind address |
| Success signs | calls from both users succeed; no authentication error; socket belongs to the Xray process |
| Failure signs | call from non-root rejected; an extra authentication mechanism appeared; socket accessible from the network |
| Status | **not executed** [Т] |
| Related | REQ-168; No. 21 §4.2/§4.3; scenario 119 |

#### 135. Freshness calculation and `stale` state

| Field | Value |
|---|---|
| Preconditions | API available; several servers; known TTL threshold (No. 20 §7.2); controlled time (or `last_try_time` manipulation on an isolated stand) |
| Actions | call `GetOutboundStatus`; record `last_try_time` and current time; compute staleness by the TTL formula; check the `stale` flag; repeat with fresh and stale data; check diagnostics |
| Expected result | `stale=true` if `last_try_time` is older than TTL; `stale=false` otherwise; values shown with a caveat; no false positives or negatives |
| Success signs | staleness determined correctly; caveat present |
| Failure signs | stale always false or always true; caveat absent |
| Status | **not executed** [Т] |
| Related | REQ-090; No. 20 §7.2; scenario 129 |

#### 136. Actual route of a controlled connection

| Field | Value |
|---|---|
| Preconditions | VPN active; `direct_on_failure=false`; known rule set; ability to capture packets or log source/address/port |
| Actions | establish a controlled TCP connection to a test recipient; log source, destination and port; determine whether it goes through the tunnel or DIRECT; compare with the application decision; repeat with `direct_on_failure=true` |
| Expected result | with `false` and no live servers the flow is rejected/blackhole, not DIRECT; with `true` DIRECT via `fallbackTag`; route matches the policy decision |
| Success signs | route confirmed by network evidence; no mismatch |
| Failure signs | route differs from policy; DIRECT when it should not; blackhole when it should be DIRECT |
| Status | **not executed** [Т] |
| Related | REQ-168, REQ-124; No. 12 §4.1; No. 20 §3.1; scenario 125 |

#### 137. Two Xray instances and `SO_REUSEPORT`

| Field | Value |
|---|---|
| Preconditions | two Xray instances with the same config including `api.listen` on the same port with `SO_REUSEPORT`; different or same UID; controlled environment |
| Actions | start both; check bind success; send a controlled request; check which instance handles it; check listener owners and ports; check `status`/events |
| Expected result | both bind the same port; the second instance is not considered primary; ownership ambiguity recorded; no silent use of the second process; `status` shows `api_error` or `engine_down`, not `ok`; no automatic DIRECT |
| Success signs | both owners visible; ambiguity recorded; no successful use of the second instance; no DIRECT |
| Failure signs | second instance used silently; ambiguity not recorded; DIRECT arises |
| Status | **not executed** [Т] |
| Related | REQ-169, REQ-172; No. 20 §8.1; No. 21 §4.2 item 10; scenarios 107, 131, 146–147 |

#### 138. Empty `api.listen` is rejected

| Field | Value |
|---|---|
| Preconditions | generated config with `api.listen: ""`; Xray available |
| Actions | run `xray -test`; attempt to start Xray; check exit code, stderr and logs; check last-good config preservation |
| Expected result | config rejected before start; nonzero exit code; clear error; last-good preserved; no listener created |
| Success signs | static validation rejects an empty listen address; no process starts |
| Failure signs | Xray starts with an empty listen address; no error; listener on an unexpected address |
| Status | **not executed** [Т] |
| Related | REQ-168; No. 21 §4.2/§4.3; scenario 119 |

#### 139. Unix socket and invalid `api.listen` addresses

| Field | Value |
|---|---|
| Preconditions | config with `api.listen` set to a Unix socket path or an invalid address (for example `foo:bar`, `999.999.999.999:1234`, empty host); Xray available |
| Actions | run `xray -test` for each; attempt to start; check errors; check that no network listener is created for the Unix socket case |
| Expected result | invalid addresses rejected; a Unix socket (if supported) creates a socket file with proper permissions; unsupported address forms rejected clearly |
| Success signs | clear rejection for invalid addresses; socket file permissions correct for a Unix socket |
| Failure signs | invalid address accepted; socket file world-writable; no error |
| Status | **not executed** [Т] |
| Related | REQ-168; No. 21 §4.2/§4.3 |

#### 140. `ObservatoryService` without the `observatory` block

| Field | Value |
|---|---|
| Preconditions | config with `api.services: ["ObservatoryService"]` but no `observatory` block; Xray running |
| Actions | call `GetOutboundStatus`; check Xray logs; check `status` and Dashboard; check traffic |
| Expected result | `Unimplemented` or empty results; `observability=error` or `no_data`; no crash; traffic continues according to policy |
| Success signs | error in a separate field; no VPN failure declared; traffic not disrupted |
| Failure signs | crash; VPN declared failed; traffic disrupted; silent success with no data |
| Status | **not executed** [Т] |
| Related | REQ-168, REQ-169; No. 21 §4.2/§4.3 |

#### 141. Finite `GetOutboundStatus` deadline

| Field | Value |
|---|---|
| Preconditions | Xray running; gRPC deadline set to 2 s; server responding slowly or not at all |
| Actions | call `GetOutboundStatus`; measure response time; check timeout behavior; repeat with a fast server |
| Expected result | call completes within the deadline or times out cleanly; no hang; no indefinite wait |
| Success signs | response within the deadline or clean timeout; no hang |
| Failure signs | hang; no timeout; crash; indefinite wait |
| Status | **not executed** [Т] |
| Related | REQ-168; No. 20 §7.2 |

#### 142. No automatic RPC retry after `deadline_exceeded`

| Field | Value |
|---|---|
| Preconditions | Xray running; gRPC deadline 2 s; server not responding within the deadline |
| Actions | call `GetOutboundStatus`; measure the number of RPC attempts; check that there is no retry; check that `status` reflects the timeout |
| Expected result | single RPC attempt; no automatic retry; `observability=error` with a timeout code; no repeated requests |
| Success signs | one attempt; no retry; timeout recorded |
| Failure signs | multiple attempts; retry loop; no timeout recorded |
| Status | **not executed** [Т] |
| Related | REQ-168; No. 20 §7.2 |

#### 143. `grace = 2 s` in TTL using controlled data

| Field | Value |
|---|---|
| Preconditions | Xray with `grace` 2 s; controlled data with known `last_try_time`; TTL threshold |
| Actions | set `last_try_time` to current time minus grace; call `GetOutboundStatus`; check the `stale` flag; vary by 1 s increments |
| Expected result | `stale` flag changes according to the grace-inclusive TTL; boundary behavior documented |
| Success signs | stale correctly determined at the boundary; no off-by-one |
| Failure signs | stale always false or always true; boundary not tested |
| Status | **not executed** [Т] |
| Related | REQ-090; No. 20 §7.2 |

#### 144. Unexpected Xray exit while `vpnmand` remains alive (D-16)

| Field | Value |
|---|---|
| Preconditions | `vpnmand` is managed by `procd`; Xray is its child managed by ProcessManager; `intent=enabled`; running Xray child; controlled environment |
| Actions | terminate or kill only the Xray child (not `vpnmand`); observe the ProcessManager exit callback, `vpnmanager.status`, runtime files and logs; wait beyond the startup/respawn window; attempt recovery only by the approved explicit stop/enable lifecycle |
| Expected result | `vpnmand` stays alive; ProcessManager detects the exit; state reports `DEGRADED/ENGINE_DOWN`; `status.process.running=false`; no automatic Xray restart occurs (procd does not manage Xray); no false `RUNNING` state; the owned lock and runtime configuration are released; explicit recovery is required |
| Success signs | same `vpnmand` PID; degraded state; no new Xray PID after waiting; no lock held by an old child; explicit enable starts again |
| Failure signs | automatic Xray restart; `vpnmand` exits or procd is used to restart Xray; false `RUNNING`; stale lock or orphan left without a state |
| Status | **not executed** [Т] |
| Related | D-16; REQ-169; No. 52 §7–§8; No. 20 §8.3 |

#### 145. `vpnmand` crash while Xray remains alive (lock inheritance and orphan refusal)

| Field | Value |
|---|---|
| Preconditions | `vpnmand` runs under `procd` with `respawn 3600 5 5`; owned Xray child is running and holds the singleton lock through its inherited descriptor; `intent=enabled` |
| Actions | kill -9 only `vpnmand`; verify that the Xray child survives and still holds the lock; observe procd respawn and the new daemon startup; check lock/PID/foreign-process probes and `vpnmanager.status`; verify that no competing Xray starts and that the orphan is neither adopted nor killed; perform only the approved explicit recovery |
| Expected result | Xray keeps the inherited lock while it lives; procd respawns `vpnmand`; the new ProcessManager detects the held lock/foreign Xray and refuses to start a second Xray; state becomes diagnostic `DEGRADED` with ownership refusal; PID/lock/runtime state is not deleted or overwritten; recovery requires explicit owner action; no duplicate process |
| Success signs | old Xray PID alive with lock held; new `vpnmand` PID; no second Xray; degraded refusal names lock/orphan; stale PID file not used as proof; cleanup only after explicit action |
| Failure signs | second Xray starts; old Xray adopted or killed; lock or PID file deleted to make startup pass; false `RUNNING` or `ACTIVE`; unsafe automatic cleanup |
| Status | **not executed** [Т] |
| Related | D-16; REQ-169; No. 52 §7–§8; No. 71 §4.7; No. 20 §8.4 |

#### 146. Two concurrent launcher starts

| Field | Value |
|---|---|
| Preconditions | two launcher instances started simultaneously; lock file path known; isolated environment |
| Actions | start two launchers concurrently; check lock acquisition; verify that only one succeeds; check the error message of the other |
| Expected result | first acquires the lock and starts Xray; second fails with a clear error; no duplicate Xray process |
| Success signs | lock prevents the second instance; clear error; single process |
| Failure signs | both start; duplicate processes; lock not checked |
| Status | **not executed** [Т] |
| Related | REQ-172; No. 52 §7; No. 20 §8.1 |

#### 147. Start attempt while the lock is held

| Field | Value |
|---|---|
| Preconditions | Xray running and holding the lock; second launcher attempt |
| Actions | attempt to start a second instance while the lock is held; check refusal; verify that the first instance is unaffected; check the error |
| Expected result | second instance refuses to start; error recorded; no duplicate; first instance continues |
| Success signs | lock prevents the second instance; clear error; first unaffected |
| Failure signs | second starts; duplicate; lock ignored; first disrupted |
| Status | **not executed** [Т] |
| Related | REQ-172; No. 52 §7 |

#### 148. Lock release after Xray terminates

| Field | Value |
|---|---|
| Preconditions | Xray running with the lock; then Xray terminates normally |
| Actions | stop Xray; check lock file release; attempt to start a new instance; verify success |
| Expected result | lock released after termination; new instance can start; no stale lock |
| Success signs | lock released; new instance starts; no stale lock |
| Failure signs | lock remains held; new instance cannot start; stale lock persists |
| Status | **not executed** [Т] |
| Related | REQ-172; No. 20 §8.1; No. 21 §4.5; scenario 146 |

#### 149. Restart after the lock is released

| Field | Value |
|---|---|
| Preconditions | lock released after Xray termination; launcher available |
| Actions | start a new instance after release; check success; verify that Xray is running and the lock is held |
| Expected result | new instance starts successfully; lock reacquired; Xray running |
| Success signs | new instance running; lock held; no errors |
| Failure signs | start fails; lock not reacquired; error |
| Status | **not executed** [Т] |
| Related | REQ-172; No. 20 §8.1; scenario 148 |

#### 150. PID file is not a locking mechanism

| Field | Value |
|---|---|
| Preconditions | Xray running; lock held via flock; PID file exists |
| Actions | delete the PID file while Xray is running; check that Xray continues; attempt a second start; check refusal via flock; recreate the PID file |
| Expected result | Xray continues running; second start refused by flock, not the PID file; PID file absence does not affect singleton |
| Success signs | Xray unaffected by PID deletion; flock enforces singleton |
| Failure signs | Xray stops; second starts due to missing PID; PID file treated as a lock |
| Status | **not executed** [Т] |
| Related | REQ-172; No. 20 §8.1 |

#### 151. FD and lock preserved across `execve`

| Field | Value |
|---|---|
| Preconditions | isolated stand; launcher on the target language/build; access to `ls -l /proc/<pid>/fd` or equivalent; known Go Xray binary of the target build |
| Actions | start Xray via launcher; check presence of the inherited lock file descriptor and absence of `FD_CLOEXEC`; hold the process for an extended time; attempt to acquire the lock externally; check that the Go runtime does not close the descriptor on start |
| Expected result | descriptor persists after `execve`; lock held for the entire Xray lifetime; external acquisition impossible; after termination the lock is released |
| Success signs | descriptor visible in the Xray process; external flock fails; lock lives until termination |
| Failure signs | descriptor closed on start; lock released immediately after `execve`; singleton held only on a PID file or a port check |
| Status | **not executed** [Т] |
| Related | REQ-172; No. 20 §8.1; No. 21 §4.5; scenarios 146, 148 |

#### 152. Bypass launch paths and `/var/run/vpn-manager` permissions

| Field | Value |
|---|---|
| Preconditions | installed package and init script; runtime directory created on service start; access to the list of all Xray launch locations |
| Actions | check the init script, boot sequence, restart/respawn handlers and maintenance scripts for direct Xray launch; check owner and permissions of the directory and lock file; check behavior after reboot |
| Expected result | all standard launch and recovery paths use one launcher; no direct launch bypassing the launcher; runtime directory created with privilege-model permissions; after reboot the directory and file are recreated; lock file is not deleted while a holder may exist |
| Success signs | package search finds no bypass launch; permissions match the launcher; singleton preserved after boot |
| Failure signs | second launch path; world-writable directory; lock file deleted and recreated while a process is alive |
| Status | **not executed** [Т] |
| Related | REQ-172; No. 20 §8.1; No. 10 §13; scenario 146 |

#### 153. Repeated fast `vpnmand` failures and procd respawn termination

| Field | Value |
|---|---|
| Preconditions | procd config with `respawn 3600 5 5`; `procd` manages only `vpnmand`; controlled environment with no Xray orphan left between crashes (for example `intent=disabled` or no Xray configuration) |
| Actions | crash `vpnmand` 6 times rapidly; check procd respawn count; verify that respawn stops after 5 attempts in 3600 s; check that state is unavailable and no Xray is left |
| Expected result | procd respawns `vpnmand` up to 5 times in 3600 s, then stops; no infinite loop; no Xray process is created by procd; after respawn limit the service is down and observable |
| Success signs | respawn count ≤5 per 3600 s; procd stops respawning; no Xray process; no false active state |
| Failure signs | infinite respawn; procd configured to start Xray; crash loop with active state; orphan Xray ignored |
| Status | **PASS** (19.12.2026, Task 165, AX3000T: respawn `{threshold:3600, timeout:5, retry:5}`; procd respawned 5 times after rapid kills, stopped after kill #6; no Xray; manual start recovered; no loop; see `analysis/165`) |
| Related | REQ-169; No. 52 §7; No. 71 §8 |

#### 154. procd respawn counter reset after at least 3600 seconds of `vpnmand` operation

| Field | Value |
|---|---|
| Preconditions | procd config with `respawn 3600 5 5`; `vpnmand` running stably for ≥3600 s; no Xray orphan created by the test |
| Actions | let `vpnmand` run ≥3600 s; crash only `vpnmand`; check that the procd respawn counter resets; verify that `vpnmand` respawns again |
| Expected result | after ≥3600 s of stable `vpnmand` operation the respawn counter resets; `vpnmand` can be respawned again; Xray lifecycle is not controlled by procd |
| Success signs | counter reset; `vpnmand` respawns after the stable period; no Xray duplicate |
| Failure signs | counter not reset; no respawn after the stable period; counter stuck; Xray started twice |
| Status | **PASS** (20.12.2026, Task 165-F1, AX3000T: PID 13299 ran 19,862 s stable from epoch 1797711516 to kill at 1797731378 after five rapid kills; procd respawned PID 15718 after 5 s; no Xray/duplicate/loop; see `analysis/167` §6) |
| Related | REQ-169; No. 52 §7; No. 71 §8 |

#### 155. Log rotation cron entry lifecycle

| Field | Value |
|---|---|
| Preconditions | package or Test Build installed on an isolated root or an authorized target; `/etc/crontabs/root` contains at least one unrelated entry; `logrotate` package available |
| Actions | install; inspect the marked entry, mode and unrelated lines; repeat install/upgrade; stop and start `crond`; remove the package; inspect the crontab again |
| Expected result | exactly one `# vpnmanager-logrotate` entry invoking `/usr/sbin/logrotate /etc/logrotate.d/vpnmanager`; unrelated entries unchanged; repeated install/upgrade does not duplicate; removal deletes only the owned entry; a running `crond` is reloaded; a stopped `crond` is not started |
| Success signs | one owned line; unrelated lines byte-identical; no duplicate after repeat; no owned line after removal; no service state change when stopped |
| Failure signs | duplicate or missing entry; unrelated line lost; cron started or stopped by the package; removal leaves the owned line |
| Status | **not executed** [Т] |
| Related | REQ-137; No. 52 §9.6; No. 71 §8; W-15 |

#### 156. Missing GeoIP/GeoSite asset refuses activation

| Field | Value |
|---|---|
| Preconditions | installed package; a saved profile with a `geosite` or `geoip` rule; `geoip.dat`/`geosite.dat` absent from every Xray asset path; a second profile without geo rules |
| Actions | query `profiles.list`; attempt `enable` with the geo profile; inspect the error and persistent configuration; enable the profile without geo rules; add the asset and retry |
| Expected result | the geo profile is presented as `invalid`; activation returns `VM_ERR_NOT_FOUND` naming the asset and expected path; no Xray start and no configuration publication; the profile without geo rules works; after the asset is added the geo profile can be activated |
| Success signs | explicit missing-asset diagnostic; no process start; no persistent change; non-geo profile unaffected; retry succeeds after the asset appears |
| Failure signs | silent rule removal; successful activation claim; generic startup error only; non-geo profile blocked |
| Status | **not executed** [Т] |
| Related | REQ-028; No. 12 §3.5; No. 13 §4.3; No. 20 §5.3 |

#### 157. Package dependency and feed verification

| Field | Value |
|---|---|
| Preconditions | OpenWrt 25.12.6 SDK with the pinned `packages` feed; built `vpnmanager` APK |
| Actions | inspect `apk adbdump` metadata; inspect `readelf -d`/`NEEDED` of `vpnmand` and `xray`; verify `logrotate` exists in the pinned feed; attempt a negative build without Xray |
| Expected result | metadata `depends: libc, logrotate, !xray-core`; both binaries have no unexpected `NEEDED` libraries; `logrotate` 3.22.0 is present in the pinned feed; negative builds fail closed |
| Success signs | metadata matches the normative list; no undeclared runtime library; feed package present; negative build rejected |
| Failure signs | missing or extra dependency; undeclared shared library; feed package absent; negative build succeeds |
| Status | **not executed** [Т] |
| Related | REQ-137; No. 52 §11.3, §11.6; `analysis/144` |

#### 158. Logs API bounds, fixed sources and safety

| Field | Value |
|---|---|
| Preconditions | installed package or isolated Test Build; `vpnmanager.log` contains entries; Xray logs may be empty, missing, rotated or partially written; an authenticated read-only SID; a symlink/path-traversal probe is prepared |
| Actions | call `vpnmanager.logs.list`; call `tail` for each of the three approved sources with 20/50/100 lines and omitted `lines`; send invalid source names, path traversal, wrong types, unsupported limits and `set_rotation`; test missing, empty, unreadable, symlinked and oversized files; read during concurrent writes and during rotation; test unauthorized/missing SID; inspect returned lines for secrets |
| Expected result | all three fixed sources listed with `name`, `size`, optional `mtime`, `available`; missing sources report `available:false`; tail returns at most requested lines, maximum 100 lines and 256 KiB, with secret patterns/UUIDs masked; invalid source/limit returns `VM_ERR_INVALID_ARGUMENT`; missing file `VM_ERR_NOT_FOUND`; symlink/traversal/unreadable `VM_ERR_FORBIDDEN`; unsupported method `VM_ERR_UNSUPPORTED`; no arbitrary path can be read; unauthorized calls are rejected; reads never block indefinitely; `get_rotation.last_run` converts the router-local status wall clock to the actual RFC 3339 instant using the effective router timezone and skips invalid/missing entries |
| Success signs | stable documented errors; bounded response; no symlink follow; no secret disclosed; API remains responsive during writes/rotation; local `20:00` MSK yields `2026-12-16T20:00:00+03:00` |
| Failure signs | arbitrary file read; unbounded memory use; symlink followed; secret in response; wrong error class; unauthorized call succeeds; local wall time mislabeled as UTC |
| Status | **PASS on AX3000T (16.12.2026)** — final `daf0d21` Test Build, 41 target assertions passed; rotation timezone correction **PASS on AX3000T (17.12.2026, `19da809` Test Build)** — status `20:00` MSK → API `2026-12-16T20:00:00+03:00`, real Chrome `20:00:00 UTC+3`; see `analysis/146` §7, §9 |
| Related | REQ-006, REQ-014, REQ-136, REQ-137; No. 12 §3.10, §6, §9; No. 13 §8.1; `analysis/146` |

#### 159. LuCI Logs page interaction and states

| Field | Value |
|---|---|
| Preconditions | installed package on authorized target; authenticated browser session with the VPN Manager ACL; logs contain entries; empty/missing/unreadable/backend-error conditions can be produced in an authorized window |
| Actions | open Services → VPN Manager → Logs; switch among the three sources; select 20/50/100 lines; press refresh; test empty log, missing source, permission denied, unavailable backend and rotation-status failure; induce a refresh error after a successful load; display long and multiline entries; check narrow viewport and client console/network; verify metadata mtime, rotation `last_run`, refresh/stale timestamps with a browser timezone different from the router (for example `America/New_York` and `Asia/Tokyo`); check raw Xray access/error lines |
| Expected result | dedicated Logs menu item and page title; three fixed sources and 20/50/100 selection; manual refresh only, no automatic polling; bounded `pre` display with wrapping for long/multiline entries; explicit empty, missing, error and stale indications; rotation threshold/status shown read-only; backend errors shown clearly, not as empty success; no credential in DOM or console; no file browse/delete/edit/search controls; all user-visible timestamps use `DD.MM.YYYY HH:mm:ss` in router timezone with explicit `UTC±H[:MM]` suffix and do not change with browser timezone; a status-file `20:00` router-local rotation time displays as `20:00:00 UTC+3`; raw Xray log lines are unchanged byte-for-byte |
| Success signs | all three sources render; errors and stale state visible; no polling timer; no secret or debug output; router timestamps remain identical under another browser timezone; rotation `last_run` shows the original router-local wall time |
| Failure signs | dialogs/console errors; literal `null`; errors shown as empty; stale data unmarked; horizontal overflow from long lines; automatic polling; raw ISO timestamps in metadata; browser-timezone-dependent display; reformatted Xray lines; rotation display shifted by treating local wall time as UTC |
| Status | **PASS on AX3000T in real Chrome (17.12.2026)** — final `277cdd7` Test Build (`20261217T040726Z-277cdd7`); DOM `attrs.style` Major, source-switch timestamp Minor and helper baseclass Major fixed and regression-tested; timestamp follow-up verified with `America/New_York` and `Asia/Tokyo` browser zones; **rotation `last_run` timezone correction verified in real Chrome with `19da809` Test Build (17.12.2026): `16.12.2026 20:00:00 UTC+3`, not `23:00:00`**; see `analysis/146` §7–§9 |
| Related | REQ-005, REQ-136, REQ-137, REQ-138; No. 12 §3.10; `analysis/146` §7–§8 |

#### 160. M-10 exact domain versus suffix routing

| Field | Value |
|---|---|
| Preconditions | authorized target window; installed build with Task 146; two profiles or rule sets: one with `domain` rule `example.com`, one with `suffix` rule `example.com`; representative DNS/traffic probes for `example.com`, `www.example.com`, `mail.example.com`, `notexample.com`, `example.org`; pinned Xray generated config |
| Actions | inspect generated Xray rules (`domain` → `full:`, `suffix` → `domain:`); validate with pinned `xray run -test`; enable each profile and probe routing/access for the representative names; verify invalid domain syntax and matcher prefixes are rejected by validation; verify mixed case and trailing dot behavior |
| Expected result | `domain` matches only `example.com`; `suffix` matches `example.com` and all subdomains; `notexample.com` and `example.org` match neither; boundary matching holds; no `keyword`/`regexp`; invalid/trailing-dot/prefix input rejected with `VM_ERR_VALIDATION`; generated config shows distinct `full:` and `domain:` entries |
| Success signs | distinct config and routing results for every table row; validation rejects malformed input; mixed case preserved |
| Failure signs | both types compile identically; boundary-less suffix matches `notexample.com`; trailing dot or matcher prefix accepted; routing leaks to VPN/DIRECT contrary to rule |
| Status | **PASS on AX3000T (17.12.2026, Task 148)** — real traffic through the new subscription server `srv_3f780010a56f` verified: `domain:cloudflare.com` matched apex only (`cloudflare.com` -> VPN `45.136.116.241` `LT`), with `www.cloudflare.com`, `blog.cloudflare.com` and `notcloudflare.com` -> DIRECT (`178.66.70.101` `RU`); `suffix:cloudflare.com` matched apex and both subdomains -> VPN, with `notcloudflare.com` -> DIRECT; Xray access log named `srv-srv-3f780010a56f` or `direct` and trace `ip`/`loc` agreed; missing destination failed without destabilizing Xray and recovery succeeded; baseline restored byte-for-byte. Earlier Task 146 validation/config evidence remains valid. See `analysis/148`, `analysis/149` |
| Related | No. 12 §3.5; No. 13 §4.3; No. 18; `analysis/146` §7; `analysis/148`; `analysis/149` |

#### 161. Application log, real crond rotation and package lifecycle

| Field | Value |
|---|---|
| Preconditions | authorized AX3000T window; package or Test Build installed with `logrotate` and standard `crond`; unrelated crontab entry present; user data present; service can be started/stopped |
| Actions | fresh install; inspect artifacts and modes; start service; generate VPN Manager application log entries; retrieve through API and LuCI; exceed the 1 MB trigger; run the marked `crond` rotation (or wait for 04:00); retrieve logs during/after rotation; inspect archive; verify `vpnmand`/Xray PIDs unchanged; upgrade/reinstall and repeat crontab entry; stop and remove; verify menu/ACL/view/logrotate/crontab cleanup and data/log retention; reinstall and verify behavior; test missing directory/file and permission errors; test unsafe removal |
| Expected result | `vpnmanager.log` created at mode `0600` in directory `0755`, same lines also in `logread`; rotation rotates the application log without restarting `vpnmand`/Xray; logs readable during/after rotation; exactly one cron line preserved across upgrades; removal deletes package files/menu/ACL/cron line only, preserves user data and logs per policy; reinstall works; unsafe removal refuses; permission/missing errors are reported and do not crash silently |
| Success signs | real file contents, PIDs unchanged, clean UI/ACL/crontab after removal, data retained, reinstall succeeds |
| Failure signs | log absent; rotation restarts daemon; duplicate crontab line; dangling menu/ACL; user logs deleted contrary to policy; unsafe removal proceeds |
| Status | **PARTIAL on AX3000T (16.12.2026 Task 146; extended 19–20.12.2026 Tasks 165/165-F1; owner decision Task 167)** — application logging/open-failure recovery, real rotation with documented limitations and Logs API/LuCI PASS; Test Build install/idempotent reinstall/ordinary removal and production APK `vpnmanager-0.2.0-r3` clean reinstall, ordinary removal, startup-failure refusal/recovery, `sysupgrade -l/-b` retention query and `0.2.0-r1` probe → `0.2.0-r3` upgrade mechanics PASS; persistent data/logs/cron preserved. The normative expectation “unsafe removal refuses” remains **FAIL on target** (C-11 historical FAIL, not rewritten as PASS): the hook exits 1 but `apk-tools 3.0.5` ignores the `pre-deinstall` exit in purge. Owner decision (20.12.2026, Task 167; `analysis/14` §1.6, `analysis/169`): external `apk-tools` platform issue, not a VPN Manager implementation defect; accepted external platform limitation for the current development stage; residual risk retained; test-install/test-uninstall are the required package lifecycle verification methods until release; reassess target package-manager behavior before release without assuming a fix. Previous-release upgrade, full sysupgrade restore/reboot and backup/restore remain OUT OF PHASE for Phase 4 (Phase 8/9 obligations). See `analysis/146` §7, `analysis/167` §9 and `analysis/169` |
| Related | REQ-136, REQ-137, REQ-138; No. 52 §9.6, §11.4; No. 71 §8, Appendix A.1; W-15; `analysis/146` |

### 9.2 Phase 5 Device Manager scenarios (specified 2026-12-20; implementation update 2026-12-21)

**Status (2026-12-21).** Host-level Go tests and LuCI sandbox tests were executed on the development host for the implemented Device Manager, settings audit, API/validation/permissions and Devices view (`analysis/177` §5). Follow-up corrections and verification are recorded in `analysis/179`: outcome-aware persistence/audit failure handling is covered by Host tests, and WSL2 `go test -race` passed for `internal/devices`, `internal/audit`, `internal/api` and `internal/ubus`. Target verification was executed on AX3000T in the authorized window recorded in `analysis/180`; controlled successful rename/set_mode/offline-delete and their audit on a dedicated test record, real router-side v1 migration, separate real non-root LuCI accounts and a genuinely empty live database remain **BLOCKED** and are retained as accepted residual verification risks (`analysis/14` §1.9). Phase 5 was accepted by the owner on 2026-12-21; acceptance does not reclassify unexecuted or partial scenarios as PASS and does not imply overall product release readiness or acceptance of later phases. Scenario identifiers and historical text are preserved. Scenarios **185–199 (Temporary DIRECT) are superseded by D-21 and are not applicable**: Temporary DIRECT is removed completely and must not be implemented or tested. Levels: **Host** — Go unit/integration or storage/API tests on the development host; **Emulation** — isolated OpenWrt/ubus/rpcd emulation with controlled source adapters; **Target** — authorized AX3000T window with OpenWrt 25.12.6; **Host + Target** — both levels are required for confidence. No router operation is authorized by this test plan alone. For scenario 216, zero partial persistent change is required for validation failures and for write failures before publication; a restore that itself cannot be published is reported honestly as a remaining stored change and is the accepted cross-file residual risk in `analysis/11` §7.9 and `analysis/179` §2.2.

Traceability: REQ-060, REQ-181 → 162–178; REQ-061, REQ-064 → 166, 169–170, 175–176, 200–207; REQ-063, REQ-187 → 179–184, 199, 205; REQ-067 (superseded by D-21) → 185–199 (not applicable); REQ-182, REQ-183 → 200–207; REQ-184 → 196, 201, 207–212; REQ-185 → 213–218; REQ-186 → 200–202, 214–219. Owner decisions D-17…D-21 are recorded in `analysis/14` §1.8.

#### 9.2.1 Discovery (162–178)

| No. | Scenario | Preconditions and actions | Expected result | Level | Status / Related |
|---|---|---|---|---|---|
| 162 | DHCP lease only does not prove online | Host + Target: controlled `/tmp/dhcp.leases` has one valid lease for MAC A; all other sources return ok empty (or have no entry for A); call `devices.list`. Also probe an unreadable/missing lease file. | Lease gives IP/hostname metadata hint only; with all installed sources ok, A is `presence=offline` and in Offline section; when another source is unavailable A is `unknown`; never `online` from lease alone. Unreadable/missing file gives `dhcp_leases status=unavailable` and `discovery.state=degraded`. | Host + Target | not executed [Т]; REQ-060, REQ-181; `analysis/11` §7.3–§7.4 |
| 163 | Stale neighbour does not prove online | Host + Target: `ip neigh` fixture entries for MAC A in `REACHABLE`, `STALE`, `DELAY`, `PROBE`, `PERMANENT`, `NOARP`, `FAILED`, `INCOMPLETE`; other sources empty ok. | Only `REACHABLE` makes A online; `STALE`/`PERMANENT`/`NOARP` are hints only; `FAILED`/`INCOMPLETE` give no positive; all non-REACHABLE cases with healthy sources are offline, not online. | Host + Target | not executed [Т]; REQ-181 |
| 164 | Valid Wi-Fi association identifies device | Host + Emulation/Target: ubus fixtures and target AP with an authorized associated client; then unauthorized (`authorized=false`), then deauth; `iwinfo.assoclist` fallback; one ubus call fails while another succeeds. | Authorized associated client is fresh positive → online. Unauthorized client is hint only, not online. After deauth with all sources ok → offline. `iwinfo` fallback works; failure of both Wi-Fi paths → `wifi unavailable`, no mass offline. | Host + Target | not executed [Т]; REQ-181; scenarios 164, 170; `analysis/175` |
| 165 | Valid wired observation identifies device | Host + Emulation/Target: dynamic FDB entry for MAC A on `master br-lan`; then permanent/static/local/self/multicast/router entries; then `/sbin/bridge` absent; then bridge command fails. Neighbour/lease clean. | Dynamic LAN FDB entry is supporting/recent-activity evidence only and never proves current presence; it can remain in the bridge until the kernel ageing timeout. Excluded entry types never create positive/online. Absent tool → `bridge_fdb status=not_installed`, `discovery.state=limited`, not a failure; present tool failing → `unavailable` and degradation. | Host + Target | not executed [Т]; REQ-181; `analysis/11` §7.3 |
| 166 | Same MAC from multiple sources is one record | Host: MAC A with valid observations from DHCP lease, REACHABLE neighbour, Wi-Fi association and dynamic LAN FDB at the same time; also duplicates within one source. | Exactly one record for canonical MAC A; metadata merged by the deterministic rules; no duplicate item; repeated observations of one source do not duplicate. | Host | not executed [Т]; REQ-060, REQ-061, REQ-181 |
| 167 | One failed source does not mark all devices offline | Host + Emulation: MAC A online via Wi-Fi; MAC B online via REACHABLE neighbour; MAC C persisted offline; make `dhcp_leases` or `wifi` fail; refresh. Also fail all sources. | A/B with remaining fresh positive stay online; C becomes `unknown` (not offline) when any source is unavailable; persisted records stay listed; all-source failure gives `unknown` for all with `discovery.state=degraded`, never a verified empty list. | Host + Emulation | not executed [Т]; REQ-181, REQ-182 |
| 168 | Successful empty result is not source failure | Host + Emulation: readable zero-byte/whitespace lease file; successful `ip neigh` empty output; ubus Wi-Fi query succeeding with zero clients; then induce unreadable/malformed/timeout/non-zero exit for each source separately. | Empty successes are `status=ok` with empty observations; `discovery.state=complete` (or `limited` only for absent optional bridge tool); no warning presented as failure. Real failures are `unavailable`, `degraded` and a user-visible warning; empty and failed results are distinguishable in API and UI. | Host + Emulation + Target | not executed [Т]; REQ-181, REQ-182 |
| 169 | Dynamic IP change does not create device | Host + Target: DHCP lease and REACHABLE neighbour move MAC A from IP1 to IP2; restart source query. | One record for MAC A; `ip` updates to resolved current IP; no new record; canonical MAC ID unchanged. | Host + Target | not executed [Т]; REQ-060, REQ-064, REQ-181 |
| 170 | Dynamic hostname change does not create device | Host + Target: DHCP lease hostname for MAC A changes; with and without a user label. | Same record; `hostname` changes; `display_name` is label when set, otherwise new hostname, otherwise MAC; with a label, the label still wins; no new record. | Host + Target | not executed [Т]; REQ-064, REQ-181 |
| 171 | Conflicting IP and hostname resolve deterministically | Host: same MAC with conflicting REACHABLE neighbour IP, multiple DHCP leases (non-expired, expired, expiry 0, different hostnames, `*`), source order and file/map order permuted. | REACHABLE neighbour IP wins over lease hint; within a class, lowest IPv4 numeric then string; hostname comes from selected lease; `*`/empty ignored; output identical for all permutations and repeated runs. | Host | not executed [Т]; REQ-181 |
| 172 | LAN scope excludes WAN/router entries | Host + Target: neighbour entries on WAN interface and router gateway MAC; bridge `self`/local entries; dynamic client entry on `br-lan`; `br-lan` absent case. | WAN gateway, router-owned/local/self, multicast/broadcast entries are not device records and cannot be changed/deleted via device UI; LAN client entry is included. Absent `br-lan` gives `lan_scope_unavailable`, `degraded`, and no false offline classification. | Host + Target | not executed [Т]; REQ-181; `analysis/11` §7.3.1 |
| 173 | Invalid MAC observations are discarded | Host: source responses containing zero, broadcast, multicast, malformed MACs and valid locally administered unicast MAC; mixed valid/invalid source rows. | Zero/broadcast/multicast/malformed are never registered, never alter counts/order, and do not cause a source failure; valid rows in the same output are processed; total count excludes invalid rows. | Host | not executed [Т]; REQ-060, REQ-181 |
| 174 | Locally administered MAC accepted; new MAC is new record | Host + Target: client with locally administered unicast MAC (randomised); then same client reveals a different MAC. | First MAC accepted and registered; different MAC creates a second record; neither auto-merges nor transfers label/mode; no merge API/UI exists; UI note explains randomisation. | Host + Target | not executed [Т]; REQ-060, REQ-061, REQ-181 |
| 175 | Display-name precedence and label clearing | Host + API: record with label, hostname and MAC; rename; clear label; then remove hostname. | Order is label > current DHCP hostname > MAC fallback; rename preserves MAC ID and mode; clearing label restores hostname/MAC fallback; no record duplication or mode reset. | Host | not executed [Т]; REQ-064, REQ-181 |
| 176 | Label and mode survive daemon restart/reboot | Host + Target: set label and mode for known device; restart daemon; on target reboot in an authorized window; refresh discovery. | Persisted label/mode restored from Flash; dynamic IP/hostname recomputed; no duplicate record; no Temporary DIRECT state exists. | Host + Target | not executed [Т]; REQ-064, REQ-181, REQ-184 |
| 177 | Source outage causes no routing decision change | Host + Emulation: device is `follow` or `always_direct`; cause each source failure/degraded refresh; observe Device Manager desired state and Resolve output. | Desired mode unchanged; no policy-relevant event is emitted merely for source failure; no delete, no offline-driven policy change, no write to `devices.json`; UI shows uncertainty only. | Host + Emulation | not executed [Т]; REQ-181, REQ-187 |
| 178 | Canonical MAC syntax validation | Host + API unit: colon/hyphen/case variants normalize to lowercase colon form; invalid lengths, non-hex, spaces inside, zero, broadcast, multicast rejected; API errors structured. | Valid variants produce one canonical ID; invalid forms return `VM_ERR_INVALID_ARGUMENT`; no record created/changed on rejection; same canonical MAC cannot create duplicates. | Host | not executed [Т]; REQ-060, REQ-185 |

#### 9.2.2 Device data, permanent modes and ownership (179–184)

| No. | Scenario | Preconditions and actions | Expected result | Level | Status / Related |
|---|---|---|---|---|---|
| 179 | Only `follow` and `always_direct` accepted | Host + Target: `set_mode` with `follow` and `always_direct`; then `default`, empty, uppercase, unknown, number and null. | Valid modes persist atomically and return item; invalid values return `VM_ERR_INVALID_ARGUMENT` with no state change; `default` is absent from schema/API/UI. | Host + Target | not executed [Т]; REQ-063, REQ-185 |
| 180 | Invalid mode/state requests change nothing | Host: invalid MAC, unknown MAC, wrong typed mode, invalid label, bad duration, delete without confirm; compare `devices.json` hash and desired state before/after each failure. | Each returns a structured error (`INVALID_ARGUMENT`/`VALIDATION`/`NOT_FOUND`/`CONFLICT`); no persistent byte change, no event, no successful audit entry; daemon stays usable. | Host | not executed [Т]; REQ-063, REQ-185 |
| 181 | Always DIRECT priority and non-blocking semantics | Host: priority-model test for a `always_direct` device with profile DIRECT/PROXY rules, UDP allowlist and balancer; Device Manager desired state; Policy/Phase 6 test separately verifies enforcement. | L1 wins over profile rules, UDP allowlist and balancer; effective mode is direct; result is never BLOCK; DNS is standard OpenWrt until Phase 7; Device Manager does not alter DNS or profile config. Target traffic enforcement belongs to Phase 6, not Device Manager. | Host + Target (Phase 6 enforcement) | not executed [Т]; REQ-063, REQ-187; No. 18 §3–§4 |
| 182 | Always DIRECT does not affect global VPN settings | Host: change device mode to `always_direct`; inspect settings, strategies, `server_health` absence, `direct_on_failure`, service state and other devices. | Only the device mode/desired state changes; global settings, server selection, `direct_on_failure`, service state and other devices are unchanged. | Host | not executed [Т]; REQ-063, REQ-187; No. 18 §4 |
| 183 | Device Manager changes no network/DNS/system resource | Host + Target: instrument calls during list/rename/mode/delete and discovery refresh; snapshot nftables, firewall, `ip rule`, routes, DNS and system UCI before/after. | Device Manager invokes no nft/firewall/ip-rule/route/DNS/UCI/system-network writer; only `devices.json` (through Storage), runtime `/tmp`/logs and audit change per contract; nftables/firewall/routes/DNS/system files remain byte-identical. | Host + Target | not executed [Т]; REQ-063, REQ-187; No. 10 §9 |
| 184 | Desired-state boundary to Policy Manager | Host + Emulation: call `Resolve` with all persistent mode combinations (follow, always_direct, deleted); simulate Resolve failure. | `Resolve` returns canonical MAC and persistent mode only; deleted MAC omitted; Resolve failure is an error and Policy Manager does not treat it as empty desired set; no direct policy mutation by Device Manager. | Host + Emulation | not executed [Т]; REQ-063, REQ-187 |

#### 9.2.3 Temporary DIRECT (185–199) — **SUPERSEDED by D-21; not applicable**

**Historical text preserved below for traceability only.** Temporary DIRECT in all forms was removed completely from v1/Phase 5 by D-21 (2026-12-21). No scenario 185–199 is active, implemented or to be tested; no duration, expiry, clock trust, timer, hotplug handler, API, UI or audit exists.

| No. | Scenario | Preconditions and actions | Expected result | Level | Status / Related |
|---|---|---|---|---|---|
| 185 | Each approved duration accepted with absolute UTC expiry | Host + Target: trusted clock fixed at known UTC; `enable_temp_direct` with 1, 6, 12, 24 hours for follow-mode devices. | Each accepted; `expires_at = commit_time + hours × 3600 s` as absolute UTC; stored RFC 3339 UTC seconds; API returns Unix ms UTC; permanent mode remains `follow`; effective mode becomes direct. | Host + Target | not executed [Т]; REQ-067, REQ-185 |
| 186 | Unsupported durations rejected | Host + API: `duration_hours` = 0, -1, 5, 15, 30, 60, 25, 1.5, `"1"`, null, missing; mode `always_direct` with enable. | All unsupported values return `VM_ERR_INVALID_ARGUMENT`; `always_direct` enable returns `VM_ERR_CONFLICT`; no persistent change, timer, event or audit; no indefinite option. | Host | not executed [Т]; REQ-067, REQ-185 |
| 187 | Permanent mode unchanged by overlay | Host + Target: follow device with overlay; inspect `mode` while active, after expiry and after cancel. | `mode` stays `follow` in every step; effective mode is direct only while overlay active; no automatic conversion to `always_direct`; after expiry/cancel effective mode is follow. | Host + Target | not executed [Т]; REQ-067; No. 18 §4 |
| 188 | Remaining time derived, not persisted | Host + Target: active overlay; advance test clock by 1 s, 1 h, to near expiry; inspect `devices.json` and API. | `remaining_seconds` derives from `expires_at - trusted_now` (floor, max 0); file contains only absolute `expires_at`; no remaining/last_seen fields written; API shows active state, expiry and remaining. | Host + Target | not executed [Т]; REQ-067, REQ-184 |
| 189 | Early cancel and idempotent cancel | Host + Target: active overlay → `cancel_temp_direct`; inspect file/audit/event; cancel again; then cancel on never-overlaid device. | First cancel removes overlay, keeps mode, writes once, audits and publishes event; repeat with no overlay returns success with unchanged item, no write/audit; unknown MAC returns `VM_ERR_NOT_FOUND`. | Host + Target | not executed [Т]; REQ-067, REQ-185 |
| 190 | Replacing active overlay resets expiry | Host: active overlay with 1 h; immediately enable 6 h (and repeat with same duration); compare old/new expiry and mode. | New expiry = new trusted commit time + requested duration; old expiry replaced; permanent mode and MAC unchanged; previous timer re-armed to new earliest expiry; one write/audit/event per replacement. | Host | not executed [Т]; REQ-067, REQ-185 |
| 191 | Manual permanent mode change clears overlay | Host + Target: follow device with active overlay → set mode `always_direct`; then set same mode again; also overlay + cancel? Then always_direct → follow. | Changing mode clears `temp_direct` in the same atomic write and leaves no overlay; setting the same mode preserves an existing active overlay (no change); new mode is exactly requested; audit records mode change and cleared overlay when applicable. | Host + Target | not executed [Т]; REQ-067; No. 20 §6 |
| 192 | Expiry works with UI closed via single timer | Host + Emulation: active overlay for follow device; no UI/list calls; advance trusted clock to expiry and let the single timer callback run; inspect Resolve, event, file. | Device Manager clears overlay at expiry in one atomic write, keeps mode follow, emits `devices` event with expiry action, Resolve returns effective follow; exactly one timer exists, no ticker/polling loop; audit automatic entry has no user actor. | Host + Emulation | not executed [Т]; REQ-067, REQ-187; contrast 197 |
| 193 | Expiry survives daemon restart | Host: persist active overlay with known future expiry; restart daemon with trusted clock before expiry (remains active), then with trusted clock at/after expiry (cleared); test untrusted restart separately. | Unexpired overlay remains active with same absolute expiry and re-armed timer; expired overlay is cleared at startup/evaluation without changing mode; untrusted clock suspends it (not applied) and does not invent new expiry. | Host | not executed [Т]; REQ-067, REQ-184 |
| 194 | Reboot does not reset expiry and suspends until clock trust | Target (authorized reboot window) + Host simulation: active unexpired overlay at reboot; boot with untrusted clock; deliver NTP hotplug step before expiry; repeat with reboot lasting beyond expiry. | After boot overlay is `suspended`, effective mode is permanent `follow`, no direct application, no timer based on untrusted time. After NTP trust and before expiry → active with original absolute expiry; if already expired → cleared and mode remains follow. Never becomes permanent. | Host + Target | not executed [Т]; REQ-067; `analysis/11` §7.6; `analysis/175` |
| 195 | Untrusted clock refuses enable and suspends existing overlay | Host + Target: `clock_trusted=false`; `enable_temp_direct` on device; existing active overlay after trust loss; then restore trust before/after expiry. | Enable returns `VM_ERR_CLOCK_UNTRUSTED` with no file change/timer/audit; existing overlay is shown `suspended`, `remaining_seconds=null`, effective mode = permanent, Resolve returns permanent mode, no extension; after trust restore before expiry becomes active with original expiry, after expiry is cleared. | Host + Target | not executed [Т]; REQ-067, REQ-185; `analysis/175` |
| 196 | No indefinite override can be stored | Host: schema validator/parser and migration with old `temp_direct.expires:null`; API `duration_hours` null/missing/`"indefinite"`; manually crafted file with unknown fields. | Active schema accepts only `null` or object with `expires_at`; API rejects indefinite; old `expires:null` migrates to no overlay (not permanent mode, no invented expiry) with backup and notice; invalid new file is rejected with `VM_ERR_STORAGE`, not silently coerced. | Host | not executed [Т]; REQ-067, REQ-184; No. 13 §9 |
| 197 | Failed/missed timer cannot make overlay permanent | Host: active overlay; suppress/disable timer callback so it does not fire at expiry; advance trusted clock; call list/Resolve/effective state; restart daemon. | Until trusted evaluation, stored overlay remains but is not treated as permanently direct; on next trusted evaluation now>=expires clears overlay, returns follow effective mode, writes once/event; no mode change; timer re-armed for next expiry. | Host | not executed [Т]; REQ-067; No. 20 §6 |
| 198 | Clock step/backward handling and NTP wake | Host + Emulation: trusted overlay; simulate NTP step forward/backward and marker/SIGHUP wake; backward >5 s marks untrusted; NTP marker for current boot restores trust; boot ID mismatch ignored. | Forward step wakes, re-evaluates absolute expiry and re-arms timer; backward >5 s marks untrusted → suspended/not applied; next valid NTP event for current boot restores trust; wrong boot ID/absent marker stays untrusted; stale timer cannot apply expired overlay. | Host + Emulation | not executed [Т]; REQ-067; `analysis/175` |
| 199 | Policy Manager resolves effective mode with UI closed | Host + Emulation + Phase 6 integration: active overlay; no LuCI calls; call `Resolve` from Policy Manager before expiry and after expiry; listen for `devices`; combine with deletion. | Before expiry Resolve returns effective direct; at/after expiry Device Manager clears overlay and Resolve returns follow; Policy Manager reconciles from Resolve/event without reading `devices.json` or computing expiry; UI-open state is irrelevant. | Host + Emulation (Phase 6 enforcement: Target) | not executed [Т]; REQ-067, REQ-187; scenarios 192, 205 |

#### 9.2.4 Offline records and deletion (200–207)

| No. | Scenario | Preconditions and actions | Expected result | Level | Status / Related |
|---|---|---|---|---|---|
| 200 | Online before Offline; deterministic order; unknown distinct | Host + API/UI: several online, offline and unknown records with mixed-case names and MACs; permute input/source/map order; open Devices page. | Online section rendered first, Offline second; ordering is name case-insensitive then MAC ascending, offline before unknown in Offline; `unknown` cards visibly labelled and not deletable; all permutations give identical order. | Host + Emulation + Target UI | not executed [Т]; REQ-182, REQ-186 |
| 201 | Offline records retained indefinitely; no automatic cleanup | Host + Target: offline record persisted; advance simulated time and perform many refreshes/restarts (target: restart/reboot in authorized window); inspect code/schema for cleanup paths. | Offline record remains present with settings unchanged; no TTL/90-day candidate/30-day tombstone/automatic deletion; no timer or job deletes devices; only explicit `delete` removes record. | Host + Target | not executed [Т]; REQ-061, REQ-183, REQ-184 |
| 202 | Deletion unavailable for online/unknown; available for offline | Host + API/UI: try `delete` on online record, unknown record (degraded source) and confirmed-offline record; inspect UI controls. | Online and unknown return `VM_ERR_CONFLICT` with no change; UI has no delete control for online/unknown; confirmed-offline delete is available with admin permission and confirmation. | Host + Target UI | not executed [Т]; REQ-182, REQ-183, REQ-186 |
| 203 | Offline deletion removes complete device-owned record | Host + Target: offline record with label, non-default mode, active/suspended overlay; admin calls `delete` with confirm; inspect `devices.json`, API, audit and event. | Record disappears from file and list in one atomic write; label/mode/overlay/all persisted metadata removed; no tombstone/hidden assignment; event `deleted`; audit records admin SID actor and no dynamic data; existing other records unchanged. | Host + Target | not executed [Т]; REQ-183, REQ-184, REQ-185 |
| 204 | Rediscovery after deletion creates default record | Host + Target: after 203, source observes same MAC again; call list; inspect new record. | New record has canonical MAC, `label=""`, `mode="follow"`, `temp_direct=null`; old label/mode/overlay/audit-derived settings not restored; UI explains re-discovery creates new default record; no merge with any other MAC. | Host + Target | not executed [Т]; REQ-183; No. 13 §4.4 |
| 205 | Policy Manager reconciles stale policy after deletion | Host + Emulation (Phase 6 integration): follow/always_direct/overlay device has desired policy; admin deletes offline record; inspect Device Manager and Policy Manager calls/resources. | Device Manager does not edit nft/fwmark/rule/route; it emits event/Resolve omits MAC. Policy Manager treats removal as desired-state change and removes only its own enforcement during its reconciliation; if Policy Manager cannot reconcile, it reports failure and does not claim success. | Host + Emulation (Target Phase 6) | not executed [Т]; REQ-183, REQ-187 |
| 206 | Offline deletion removes overlay and cannot leave active override | Host: offline record with finite overlay (active/suspended); delete; inspect storage/timer/desired state; then rediscover. | Overlay is removed with record; no timer for deleted MAC; Resolve omits device; rediscovered record has `temp_direct=null`; no hidden override remains. | Host | not executed [Т]; REQ-183; No. 20 §6 |
| 207 | Deleted record does not return after restart or backup/migration | Host: delete offline record; restart daemon; migrate older file/backup attempt in controlled test where applicable; inspect file/API. | Deleted MAC remains absent across restart; no tombstone or hidden restore; a backup restore (existing separate administrative action) is not an implicit undelete path; a later discovery creates default only per 204. | Host | not executed [Т]; REQ-183, REQ-184 |

#### 9.2.5 Resource safety and flash writes (208–212)

| No. | Scenario | Preconditions and actions | Expected result | Level | Status / Related |
|---|---|---|---|---|
| 208 | Refresh with changed dynamic data does not rewrite persistent file | Host + Target: stable persisted records; repeatedly call `devices.list` (100+ times) while IP/hostname/presence change and source results vary; count Storage writes and compare `devices.json` hash/mtime. | Zero `devices.json` writes and unchanged file hash/mtime while persistent values unchanged; repeated list returns consistent data; no `last_seen` update; no flash write amplification. | Host + Target | not executed [Т]; REQ-184; No. 13 §4.4 |
| 209 | New-record registration is batched | Host + Target: empty/partial record file; one refresh observes N (e.g. 5) new valid MACs at once; count writes. | All new records registered in one atomic `devices.json` write per refresh, not N writes; each record has default label/mode; subsequent unchanged refresh performs zero writes. | Host + Target | not executed [Т]; REQ-184 |
| 210 | Source failure does not trigger write/event storm | Host + Target: induce repeated source failure and recovery while calling list/Resolve; monitor Storage writes, CPU, memory and event count. | No persistent write for source failure/recovery unless new valid MAC or persistent change; no online/offline event stream; refresh remains bounded by timeouts and size caps; concurrent calls coalesce without unbounded goroutines/memory; page stays responsive. | Host + Target | not executed [Т]; REQ-181, REQ-184 |
| 211 | Device limit enforced without silent deletion | Host + Target: populate 256 records (host fixture; target controlled if needed); observe a 257th valid MAC; then change/delete existing record. | 257th MAC not registered; `discovery.limit_reached=true` and user-visible warning; existing 256 records and settings unchanged; list still renders; explicit offline delete frees capacity and later observation registers new default; no automatic cleanup/eviction. | Host + Target | not executed [Т]; REQ-183, REQ-184; No. 13 §4.4 |
| 212 | Bounded refresh resources and no extra scheduler | Host + Target: measure repeated list/Resolve under many sources/clients; simulate one hanging source (2 s timeout), oversized output, and absent optional tool; enumerate goroutines/processes/timers. | Each source query is read-only and bounded (2 s, 256 KiB cap); total refresh stays bounded and concurrent requests coalesce; no new daemon/process/cron/watchdog/scheduler; no timer, hotplug handler or polling loop exists; memory/CPU growth bounded; no persistent write storm. | Host + Target | not executed [Т]; REQ-181, REQ-184; No. 20 §6 |

#### 9.2.6 API, security, audit and LuCI (213–219)

| No. | Scenario | Preconditions and actions | Expected result | Level | Status / Related |
|---|---|---|---|---|---|
| 213 | Registry and read-only authorization | Host + Emulation: query `vpnmanager.devices` methods; call `list` with read-only SID; call rename/set_mode/delete with same SID; try old methods `merge`, `forget`, Temporary DIRECT methods, and `set_mode` with `default`. | Registry exposes exactly `list`, `rename`, `set_mode`, `delete`; old methods absent/unsupported; read-only `list` succeeds (sanitized fields only); all mutations return `VM_ERR_FORBIDDEN`; no file/state change. | Host + Emulation | not executed [Т]; REQ-185; `analysis/12` §3.6, §6 |
| 214 | Control and admin permission separation | Host + Emulation: with control SID call rename/set_mode on follow/offline device; call delete; with admin SID call delete on confirmed-offline device and attempt rename; with read-only/control attempt delete. | Control actions succeed and persist; control delete returns `VM_ERR_FORBIDDEN`; admin delete succeeds on offline only; admin/read-only mutation rights match §6 matrix exactly; unprivileged actions leave file unchanged. | Host + Emulation | not executed [Т]; REQ-185; `analysis/12` §6 |
| 215 | Invalid/missing SID and unauthorized deletion rejected | Host + Emulation + Target (authorization check boundary): call every device method without SID, with all-zero SID, invalid/expired SID, wrong SID/session and fabricated `user`/`actor` fields; attempt deletion with insufficient rights. | Every protected call fails closed with `VM_ERR_FORBIDDEN` (existing SID-only model, 2 s deadline); no identity field grants authority; no deletion or other change occurs; denial appears in logs/audit per existing security contract without secrets. | Host + Emulation + Target | not executed [Т]; REQ-185, REQ-014; `analysis/12` §9 |
| 216 | Invalid requests and Storage failures cause no partial change | Host: for each method send malformed/unknown fields, bad MAC, wrong types, label too long/control chars, bad mode, missing confirm, unknown MAC; force Storage write/read/migration error; compare file hash, audit. | Structured distinguishable errors (`INVALID_ARGUMENT`/`VALIDATION`/`NOT_FOUND`/`CONFLICT`/`DEVICE_LIMIT`/`STORAGE`); zero partial persistent change, no success audit; list on corrupt/unreadable file returns error (never empty list); daemon remains available. | Host | not executed [Т]; REQ-184, REQ-185, REQ-186 |
| 217 | Idempotency, concurrency and restart token behavior | Host: repeat each mutation with identical values; send parallel mutations; restart daemon. | Unchanged rename/mode returns success without second write/audit; offline delete removes record once; parallel mutations serialize without partial state; after restart persisted state is intact and documented idempotent operations remain safe; no token cache exists. | Host | not executed [Т]; REQ-185; `analysis/12` §3.6, §7 |
| 218 | Device audit actor, content and automatic expiry | Host + Emulation: perform rename, mode change and offline deletion with known SID; inspect audit entries and logs/DOM/API responses. | User actions record verified SID actor and correct `luci`/`api` source, object/device ID, field, old/new setting values; entries contain no IP, hostname, source output, secrets or dynamic discovery data; audit is append-only with no separate event history. | Host + Emulation | not executed [Т]; REQ-185, REQ-096; No. 13 §8.2 |
| 219 | LuCI Devices page interaction, degraded states and scope | Target browser (real Chrome/uhttpd) + Host view tests: open Devices page; verify sections/order, empty state, degraded source warning, limited FDB note, Always DIRECT explanation, permanent mode selection, rename, delete only offline with admin confirmation, MAC randomisation note, long labels/names escaping; test read-only/control/admin UI visibility and backend error; inspect DOM/network/console and source access. | All required §13.1 controls and states render; Online first and Offline second; unknown labelled and not deletable; no Temporary DIRECT control or state exists; Always DIRECT explanation shows VPN bypass/DNS standard/no blocking; warnings are useful and sanitized, error is not empty list; only four `vpnmanager.devices` methods called; no groups/profiles/bulk/merge/statistics/DNS/blocking/raw source dump; no direct file/shell/system access; long/malicious names do not XSS or break layout; permissions gate controls while daemon enforces; no unsolicited polling loop added. | Host + Target UI | not executed [Т]; REQ-182, REQ-186; `analysis/11` §13.1 |

### 9.3 Phase 7 DNS Manager scenarios (planned, not executed)

**Status.** DNS Manager is approved for v1 as Phase 7 (owner decision `analysis/14` §1.11). The scenarios below are planned and have requirement traceability; none is executed. Levels: **Host**, **Integration**, **Target**. No router operation is authorized by this test plan alone. DNS Manager must not become a competing nftables/routing owner; Policy Manager remains sole owner of nftables, fwmarks, `ip rule` and routing tables.

Traceability: REQ-188 → phase sequence/scope; REQ-189 → ownership boundary; REQ-190 → DNS path selection; REQ-191 → bootstrap; REQ-192 → transport/upstream/cache/fallback/health; REQ-193 → API/ACL/model/LuCI; REQ-194/REQ-195 → scope/platform-native assessment.

| No. | Scenario | Preconditions and actions | Expected result | Level | Status / Related |
|---|---|---|---|---|---|
| 220 | DNS Manager included in Phase 7 sequence | Review roadmap/scope documents | DNS Manager is Phase 7, after Phase 6 and before Phase 8/9/10; not a reminder or deferred v2 feature | Host (doc) | not executed [Т]; REQ-188 |
| 221 | Policy Manager remains sole network-policy owner | Inspect DNS Manager implementation for direct nft/route/fwmark/ip-rule writes | No competing writer; DNS Manager uses Policy Manager interface for firewall rules | Host + Target | not executed [Т]; REQ-189 |
| 222 | Local/DIRECT and Always DIRECT use DIRECT/local DNS path | Configure Always DIRECT device; issue DNS queries | Queries use DIRECT/local DNS path; no VPN DNS | Host + Target | not executed [Т]; REQ-190 |
| 223 | VPN-routed traffic uses DNS selected by routing policy | VPN-routed client issues DNS queries under profile/routing rules | DNS selection matches applicable policy; no policy mismatch | Host + Target | not executed [Т]; REQ-190 |
| 224 | Bootstrap resolves VPN server and DNS upstream hostnames | Establish VPN with hostname-based server/upstream | Bootstrap succeeds without depending on the tunnel it helps establish; no DNS dependency cycle | Host + Target | not executed [Т]; REQ-191 |
| 225 | DNS upstream failure handling | Make DNS upstream unavailable | DNS Manager enters degraded/recovery state; behavior defined independently of traffic fallback; no silent bypass of selected VPN DNS policy | Host + Target | not executed [Т]; REQ-192 |
| 226 | VPN unavailable DNS behavior | Make VPN unavailable while DNS Manager active | DNS-specific fallback/failure behavior applies; `PROXY_FALLBACK_DIRECT` not silently inherited | Host + Target | not executed [Т]; REQ-192 |
| 227 | DNS cache isolation between policies | Obtain DNS result under one policy; switch policy; query same name | No leakage of cached result across policies | Host + Integration | not executed [Т]; REQ-192 |
| 228 | DNS Manager health, diagnostics and recovery | Induce upstream/Bootstrap failure and recovery | Meaningful operational states, diagnostics and recovery transitions; no invented numeric thresholds | Host + Target | not executed [Т]; REQ-192 |
| 229 | DNS Manager API and ACL | Call DNS methods as unauthorized caller | Unauthorized access/mutation rejected; exact methods specified in Phase 7 | Host + Emulation | not executed [Т]; REQ-193 |
| 230 | DNS Manager persistence and migration | Inspect persistent DNS configuration | Ownership, validation, defaults, migration and secret handling per approved requirements; no invented schema | Host | not executed [Т]; REQ-193 |
| 231 | DNS scope exclusions | Inspect implementation and UI for excluded features | No AdBlock/AdGuard, Malware/Phishing filtering, domain blocking/DNS filtering, per-device DNS attribution/statistics, FakeIP, IPv6, arbitrary DoH blocking claims, silent DNS fallback | Host + Target | not executed [Т]; REQ-194 |
| 232 | Platform-native assessment before custom component | Review any proposed custom DNS daemon/DoH client/timer/dependency | Documented capability gap against exact target versions; no unapproved daemon/timer/dependency | Host (doc) | not executed [Т]; REQ-195 |

### 9.4 Phase 6 traffic interception and policy enforcement scenarios (specified 2026-12-21; NOT TESTED)

**Status.** These scenarios are normative verification steps for the future Phase 6 implementation. None is fully executed as a complete scenario. All rows start as `NOT TESTED`; scenario 245 is an accepted early-boot limitation and must never be recorded as PASS. Old manual-only scenarios 84–87 and 109 are historical/superseded where they conflict with D-30/D-31. No router operation is authorized by this test plan. Each scenario records preconditions/actions, expected result, success evidence, failure evidence, related REQ/decision IDs, verification environment and status.

**Task 196 partial coverage note (23.12.2026).** The initial IPv4 Policy Manager backend (`internal/policy`) has host unit/command evidence and WSL2 isolated network-namespace integration evidence (`analysis/202`): policy generation/precedence, original-destination preservation, TCP/allowlisted-UDP interception, UDP/DNS/router exclusion, listener readiness/dead-listener terminal drop, stale/partial apply/rollback/emergency/Remove, foreign-resource refusal and `br_netfilter`-disabled routed path. These are partial backend-level evidence for scenarios 233–236, 239, 262–264, 268–269 and 271–273 only; the rows remain `NOT TESTED` where full vpnmand/transaction/state/traffic or AX3000T criteria are not executed. AX3000T packet/router scenarios remain NOT TESTED; no target PASS is inferred.

**Task 197 corrective coverage note (23.12.2026).** Added host unit/command tests for fail-closed capability probe states, Rollback rejection of staged-only/unknown/modified/substituted/inconsistent Applied records without kernel mutation, and Status/post-Apply revalidation of critical platform capabilities (`br_netfilter`, Flow Offload, flowtable, `br-lan`, probes). WSL2 race and the existing namespace tests pass; target scenarios remain NOT TESTED (`analysis/203`).

**Task 198 corrective coverage note (23.12.2026).** Added regression tests for missing, empty, malformed and valid Flow Offload UCI directive values on both software and hardware options, unrelated directive handling, preflight refusal before mutation, and bounded applied-generation history (current/previous retained, expired rollback rejected without mutation, current generation valid, `Remove` clears history). WSL2 race and existing namespace tests pass; target scenarios remain NOT TESTED (`analysis/204`).

| No. | Scenario | Preconditions and actions | Expected result | Success evidence | Failure evidence | Related REQ / decision | Environment | Status |
|---|---|---|---|---|---|---|---|---|
| 233 | Initial activation apply failure, no previous policy | No working last-good policy; configured server/listener valid; host/emulation injects nft or route/rule failure during first apply; start VPN. | Apply fails; no `ACTIVE`/protected claim; VPN inactive; no partial rules; failure reported; `direct_on_failure` not used. | Status `DEGRADED/POLICY_NOT_APPLIED` or inactive; status/audit shows failure; no rules/mark/route left; no success event. | `ACTIVE`, “protected/active” response, partial `inet vpnmanager` state, or silent DIRECT. | REQ-197, REQ-212; D-23; No. 11 §3/§11; No. 20 §2/§8 | Host + Integration (emulation); AX3000T authorized window later | NOT TESTED |
| 234 | Policy update failure with valid previous policy | VPN `ACTIVE` with applied generation A and passing traffic proof; trigger configuration/policy update; fail new apply at nft/route stage. | Last applied policy A remains or is restored; VPN remains on A only if still verified; failed apply is never success; no silent DIRECT. | Applied generation remains A; counters/rules match A; failure event/reason visible; no new success event. | New partial policy active, policy A lost, false `ACTIVE`, or DIRECT transition. | REQ-197; D-23; No. 11 §3/§11 | Host + Integration | NOT TESTED |
| 235 | Rollback success after apply failure | Previous policy A available; new policy B fails during trial/apply; rollback path available. | Rollback restores A atomically; listener-ready and traffic verification repeated; state reports restored A, never B. | Status generation A; diff of nft/rule/route matches A; traffic proof passes; rollback event recorded. | Partial A/B mix, duplicate rules, rollback reported without verification, dead port. | REQ-197, REQ-198; D-23 | Host + Integration | NOT TESTED |
| 236 | Rollback failure enters explicit emergency | Previous policy A exists; apply B fails; inject failure in restoration of A. | `DEGRADED/POLICY_EMERGENCY`; critical policy error; interception is not silently removed; VPN-intended traffic does not transition to DIRECT; last-good not declared restored; explicit recovery needed. | Emergency state/event and critical alert; rules still protective or failure observable; no DIRECT; explicit recovery action required. | Silent removal of interception, DIRECT fallback, `EMERGENCY_DIRECT`, success claim, last-good declared restored. | REQ-198, REQ-212; D-23; No. 20 §2/§8 | Host + Integration | NOT TESTED |
| 237 | Unexpected Xray exit with `direct_on_failure=true` | `ACTIVE`; policy applied; `direct_on_failure=true`; kill child Xray unexpectedly; observe daemon/state/traffic. | `vpnmand` survives; `DEGRADED/ENGINE_DOWN`; no auto restart/timer/watchdog; explicit Policy Manager DIRECT fallback for VPN-intended traffic; Always DIRECT unchanged; UI identifies crash. | Same `vpnmand` PID; no new Xray; state/event reason ENGINE_DOWN; VPN-intended traffic DIRECT; policy generation/reason observable. | Daemon exit, auto restart, no DIRECT fallback when enabled, Always DIRECT affected, UI says user stop. | REQ-196, REQ-200, REQ-212; D-22, D-26; No. 20 §8.3 | Host + Integration; AX3000T authorized window | NOT TESTED |
| 238 | Unexpected Xray exit with `direct_on_failure=false` | Same as 237 with `direct_on_failure=false`; send VPN-intended traffic after exit. | `vpnmand` survives; `DEGRADED/ENGINE_DOWN`; no auto restart; fail-closed policy remains/terminal drop blocks VPN-intended traffic; no DIRECT; Always DIRECT works; explicit recovery. | No Xray restart; no VPN-intended DIRECT egress; blocking counters/drop rule; diagnostics available. | Traffic exits DIRECT, rules silently removed, Xray restart, daemon exit. | REQ-196, REQ-200, REQ-210; D-22, D-26 | Host + Integration; AX3000T | NOT TESTED |
| 239 | No silent DIRECT on Policy Manager failure; dead-listener handling | Listener absent/dead or apply/rollback failure injected; `direct_on_failure=true` and `false`; send VPN-intended TCP. | Policy Manager failure never uses `direct_on_failure`; previous policy preserved or no previous → inactive; failed rollback → `POLICY_EMERGENCY`; nft `tproxy` with no listener hits explicit terminal drop, never unintended DIRECT fallthrough. | Fail-closed drop/previous policy evidence; no DIRECT; critical/failure status; no success. | Any Policy Manager failure leads to DIRECT; TPROXY `NFT_BREAK` falls through to accept; false active state. | REQ-197, REQ-198, REQ-210, REQ-212; D-23; §6.1 | Host + Integration | NOT TESTED |
| 240 | Manual stop with DIRECT enabled | VPN `ACTIVE`; `direct_on_failure=true`; user explicitly disables VPN. | State `DISABLED_BY_USER`, reason USER_STOP not crash; VPN-intended traffic goes DIRECT; Always DIRECT continues; UI distinguishes user stop. | State/reason/event USER_STOP; policy stop mode DIRECT; no `ENGINE_DOWN` banner. | Displayed as Xray crash, VPN-intended traffic blocked contrary to setting, Always DIRECT blocked. | REQ-196, REQ-201, REQ-212; D-22; §4.6 | Host + Integration; AX3000T | NOT TESTED |
| 241 | Manual stop with DIRECT disabled | VPN `ACTIVE`; `direct_on_failure=false`; user explicitly disables VPN; send VPN-intended traffic and Always DIRECT traffic. | State `DISABLED_BY_USER` (USER_STOP); VPN-intended traffic blocked by retained fail-closed policy; Always DIRECT works; not reported as crash. | Blocking rule/counters for VPN-intended; Always DIRECT pass; USER_STOP reason; no Xray process. | VPN-intended DIRECT leak; Always DIRECT blocked; state shown as crash. | REQ-196, REQ-201, REQ-210; D-22; §4.6 | Host + Integration; AX3000T | NOT TESTED |
| 242 | Boot autostart enabled and policy restoration | Router boot with VPN autostart enabled; `direct_on_failure` tested true then false; wait for `vpnmand` start; observe before/after initialization. | After Manager starts, approved autostart and DIRECT setting applied; VPN is not claimed protected before policy initialized; with false fail-closed, with true approved DIRECT fallback until tunnel ready; Always DIRECT preserved. | Logs show policy initialization before protection claim; state not `ACTIVE` before proof; configured behavior after start. | Claim of protection before policy init, no policy after start, wrong DIRECT/block behavior. | REQ-196, REQ-202; D-22, D-25; §4.3 | AX3000T authorized boot window | NOT TESTED |
| 243 | Boot autostart disabled | Router boot with VPN autostart disabled; `direct_on_failure` true/false; observe manager/policy. | VPN does not auto-start; no VPN interception claimed; standard routing applies; UI shows disabled/not active; no early protection claim. | No Xray start/policy apply; status disabled; no false protection text. | Auto-start despite disabled, policy applied unexpectedly, false active state. | REQ-202; D-25; No. 20 | AX3000T authorized boot window | NOT TESTED |
| 244 | Boot/restore with missing server or profile | Autostart enabled but effective server missing/invalid or profile invalid (e.g. missing Geo); restart Manager; observe. | VPN does not report active/protected; no Xray-to-dead-port; approved DIRECT/block behavior follows setting if applicable; explicit error names missing server/profile; no crash loop. | Failure reason visible; no `ACTIVE`; no dead listener rules; policy behavior matches setting. | Silent DIRECT claim, dead port, false success, restart loop. | REQ-196, REQ-197, REQ-202, REQ-212; D-22, D-23, D-25 | Host + AX3000T | NOT TESTED |
| 245 | Early-boot limitation before Manager initializes | Cold boot; capture LAN client traffic before `vpnmand` starts/applies policy; compare with after start; review docs/UI wording. | Before Manager starts there is no early-boot protection; this is an accepted leak risk, not PASS; no extra init script/watchdog added; after start behavior follows autostart/DIRECT. | Evidence records pre-start leak window; docs/UI do not claim pre-start protection; no extra boot mechanism. | Extra boot daemon/watchdog, claim of protection before init, or scenario marked PASS. | REQ-202; D-25; §4.3 | AX3000T authorized boot window + doc audit | ACCEPTED RISK — NOT TESTED (never PASS) |
| 246 | WAN_DOWN is separate and higher than VPN fallback | VPN `ACTIVE`, `direct_on_failure=true` then `false`; bring WAN link/route down (authorized isolated test); inspect state, policy, servers. | State `WAN_DOWN` outranks VPN fallback; no DIRECT switch merely because WAN is down; applied network policy preserved; servers not marked guilty; Always DIRECT unaffected. | WAN_DOWN reason; policy generation unchanged; no fallback-to-DIRECT event; server availability not falsely changed. | DIRECT transition caused by WAN loss; servers treated unavailable; policy removed. | REQ-199; D-24; No. 18 P0; No. 20 §2/§3 | Host + Integration; AX3000T authorized window | NOT TESTED |
| 247 | WAN recovery resumes VPN without Manager restart | From scenario 246, restore WAN link/route; do not restart `vpnmand` or Xray unless normal reconnection requires it per existing contract; verify traffic. | WAN_DOWN clears; VPN resumes according to applied policy/config without VPN Manager restart; tunnel/traffic proof returns; no duplicate policy. | Same `vpnmand` PID; WAN state clear; `ACTIVE` only after proof; traffic through VPN. | Manager restart required, stale WAN_DOWN, missing VPN, duplicate rules. | REQ-199; D-24 | Host + Integration; AX3000T | NOT TESTED |
| 248 | Flow Offload software enabled: existing/new TCP and policy change | Software Flow Offload on; VPN policy inactive then enabled; establish offloaded TCP flow; create new TCP, UDP allowlist, Always DIRECT and Follow-routing flows; change policy while flow exists; observe conntrack/nft counters/egress. | Compatibility is detected; if offloaded flows bypass TPROXY/policy change or leak, TPROXY activation refused and warning shown; no automatic disable; new/existing flow behavior recorded. | Evidence of offload flags, flowtable and egress; unsafe bypass triggers refusal + warning; safe case proves interception. | Offloaded VPN-intended flow silently bypasses without detection; automatic offload disable; false warning when safe. | REQ-203, REQ-213; D-27; TV-02; `analysis/10` §16.5 | AX3000T authorized window | NOT TESTED |
| 249 | Flow Offload hardware enabled: existing/new TCP and policy change | Hardware Flow Offload on where supported; repeat 248 matrix (TCP, UDP allowlist, Always DIRECT, Follow routing, policy change during existing flow). | Same safety gate and detection as 248; software/hardware combination recorded; unsafe bypass refuses activation; no auto-modification. | Hardware offload flags identified; bypass/refusal or proven safe interception; Dashboard warning only on detection. | Hardware-offloaded traffic silently bypasses TPROXY; VPN Manager changes Flow Offload settings. | REQ-203, REQ-213; D-27; TV-02 | AX3000T authorized window | NOT TESTED |
| 250 | Flow Offload disabled baseline | Both software and hardware Flow Offload disabled; run new/existing TCP, UDP allowlist, Always DIRECT, Follow routing and mid-flow policy change. | TPROXY path works as designed; no offload bypass; no warning shown; policy change terminates only affected connections (see 267). | Baseline counters/egress prove interception; Dashboard has no Flow Offload warning. | Baseline leak despite offload off; warning shown without detected incompatibility. | REQ-203, REQ-210; D-27; TV-02 | AX3000T authorized window | NOT TESTED |
| 251 | Flow Offload warning wording and detection-only display | With safe/no-incompatibility state and then with detected unsafe bypass, open Dashboard; inspect text, persistence and events. | Warning appears only after actual incompatibility detection, persists, uses exact approved Russian wording; explains OpenWrt system acceleration independent of VPN Manager; no warning when no incompatibility detected. | Screenshot/DOM/API text matches approved wording; warning absent in safe state; present/persistent in detected state. | Warning shown without detection, missing after detection, altered meaning, attribute to VPN Manager. | REQ-203, REQ-213; D-27; §4.9 | Host UI + AX3000T authorized window | NOT TESTED |
| 252 | Refuse TPROXY activation on unsafe Flow Offload bypass | Demonstrate offloaded VPN-intended flow bypasses TPROXY/policy (from 248/249); attempt activation. | TPROXY activation is refused; VPN is not reported active/protected; Flow Offload is not disabled/modified; Dashboard warning shown; diagnostics identify cause. | Activation error + no interceptor rules; offload config unchanged; warning/status present. | Activation succeeds despite demonstrated bypass; false active; automatic offload change. | REQ-203, REQ-209, REQ-213; D-27; TV-02 | AX3000T authorized window | NOT TESTED |
| 253 | firewall4 normal reload | VPN policy applied and traffic verified; run normal `fw4 reload`; inspect `inet vpnmanager` table, mark/rule/route, traffic and status. | Policy survives or is explicitly detected and recovered per contract; `inet fw4` untouched; no duplicate rules; traffic remains protected or failure reported; no silent DIRECT. | Table/rules/counters verified after reload; fw4 hash unaffected; status shows applied generation or explicit recovery. | Policy silently lost, traffic leaks, duplicate rules, `inet fw4` modified. | REQ-209, REQ-213; D-33; TV-03 | AX3000T authorized window | NOT TESTED |
| 254 | firewall4 restart | VPN policy applied and verified; run firewall4 restart; inspect cleanup/survival, duplicate tables, traffic and status. | Policy survives or is explicitly re-established without duplicates; no dead port; fw4 intact; failure observable and no silent DIRECT. | Post-restart nft/ip state and counters; recovery log if needed; traffic proof. | Stale/duplicate policy, unprotected traffic, silent failure, fw4 corruption. | REQ-209, REQ-213; D-33; TV-03 | AX3000T authorized window | NOT TESTED |
| 255 | firewall stop/flush cleanup and recovery | VPN active; run `/etc/init.d/firewall stop` or demonstrate `fw4 flush` (authorized window); observe all tables, Policy Manager status and recovery. | External deletion of `inet vpnmanager` is detected (not assumed impossible); policy mismatch reported; recovery explicit/transactional; no false `ACTIVE`; VPN Manager does not modify fw4 to prevent this. | Status mismatch/recovery evidence; no success claim while missing; rules restored only after listener ready. | Silent policy loss with `ACTIVE`, automatic unapproved fw4 integration, dead-port rules. | REQ-209, REQ-210, REQ-212, REQ-214; D-33; TV-03 | AX3000T authorized window | NOT TESTED |
| 256 | firewall4 INPUT acceptance for TPROXY-delivered packets | TPROXY listener ready; one LAN client; existing fw4 input policy; send TCP to TPROXY port; observe INPUT path and delivery. | Existing fw4 INPUT accepts TPROXY-delivered packets, or activation is refused; VPN Manager does not rely on earlier-chain accept overriding fw4 drop and does not modify `inet fw4`. | Traffic reaches transparent socket; input counters/status prove acceptance; or refusal recorded. | Packets dropped by fw4 INPUT while VPN claims active; unapproved fw4 edit; silent dead path. | REQ-209, REQ-210, REQ-213; D-33; TV-03; §5.5 | AX3000T authorized window | NOT TESTED |
| 257 | Manual preference: source-confirmed override set/clear and D-47 boundary | Manual preference P stored; explicit action sets `OverrideBalancerTarget` to P; observe `GetBalancerInfo` and raw Observatory; make P unavailable; clear override with empty target; inspect API/UI/storage. | `GetBalancerInfo` shows override P and strategy principle target; set and empty-target clear are confirmed; override wins over native strategy while set; single Observatory failure updates native `Alive` (no two-failure threshold); **automatic backup/return and automatic cleanup of an unavailable override are not provided in v1 (D-47 Option B, Task 192)**; UI shows persistent preference and runtime override separately. | Before/after `GetBalancerInfo`, raw Observatory rows, settings storage, no Xray restart for target change. | Claiming two-failure/three-success thresholds, automatic backup/return, or unavailability cleanup beyond D-47 Option B (CLOSED by Task 192). | REQ-133, REQ-205, REQ-212, REQ-215, REQ-217; D-34, D-46, D-47 | Host + Integration; AX3000T authorized window | NOT TESTED (implementation pending; D-47 Option B, Task 192) |
| 258 | Manual override clear, restart loss and deletion cleanup | With preference P and runtime override P set, test return to auto (empty-target clear), Xray restart, P deletion and subscription removal; inspect `GetBalancerInfo`, persisted settings and targets. | Empty target clears override and `GetBalancerInfo` shows empty; Xray restart resets runtime override; preference P remains stored only if still valid; P deletion/removal clears preference/override before selection; approved available alternative selected or native fallback applies; no stale applied-override claim; no Xray restart merely for target change. | Before/after `GetBalancerInfo`, persisted settings, Xray PID, access/traffic evidence. | Stale override claimed after restart, dangling preference/target, automatic re-apply/return without approved mechanism. | REQ-133, REQ-205, REQ-217, REQ-229; D-35 (superseded in part), D-37, D-46, D-47 | Host + Integration; AX3000T authorized window | NOT TESTED |
| 259 | Automatic selection: native strategy semantics, no persistent active server | Automatic mode with healthy A/B/C; test `random` and `roundRobin` across many new connections, then `leastPing`/`leastLoad` with Observatory observations; inspect overrides, preference and per-connection selections. | No persistent manual preference and no manager-created override/controller; native strategy applies per connection decision; `random`/`roundRobin` choose per connection and do not promise one persistent active server (Observatory filter only with `fallbackTag`; unobserved candidates treated alive); `leastPing`/`leastLoad` use observed alive candidates; no custom timer/threshold; `fallbackTag` only when override empty and strategy yields no target. | Access log/counters, `GetBalancerInfo` (override empty), no controller process/timer, native strategy config. | Controller moves/changes targets, one-persistent-server claim for random/roundRobin, strategy meanings altered, manual preference created, thresholds applied. | REQ-130, REQ-206, REQ-218; D-46, D-51 | Host + Integration; AX3000T | NOT TESTED |
| 260 | Automatic selection: single-observation availability, native fallback and no no-return promise | Automatic mode with a native strategy; fail one Observatory probe for server A and observe native candidate handling; make all candidates fail; test `fallbackTag` with `direct_on_failure` true/false; later let A succeed. | One failed observation sets `Alive=false` and can remove A from a strategy that consults Observatory; a later successful observation sets `Alive=true`; for `random`/`roundRobin` without `fallbackTag` behavior follows exact native code (unobserved candidates alive, dead candidates still selectable); `fallbackTag`/Policy fallback applies only when override empty and strategy yields no target; no manager replacement/sticky/no-return/roam promise beyond exact native behavior. | Raw Observatory `alive`/timestamps, access log, fallback policy evidence; no controller/timer. | Claiming two-failure threshold, managed replacement, sticky replacement, or guaranteed no-return/continuous-movement behavior. | REQ-196, REQ-206, REQ-218; D-46, D-51 | Host + Integration; AX3000T | NOT TESTED |
| 261 | Native fallback, override absence and `direct_on_failure` | No manual override (automatic mode) and after explicit empty-target clear in manual mode; no target from native strategy; test `direct_on_failure=true` then `false`; send VPN-intended traffic, Always DIRECT and non-allowlisted UDP; inspect `GetBalancerInfo`, policy/fallback status. | `GetBalancerInfo` shows empty override; native `fallbackTag` and Policy Manager apply actually: `true` → VPN-intended traffic uses DIRECT with permanent warning/event; `false` → blocked with no DIRECT; Always DIRECT and UDP default DIRECT unaffected; fallback marked derived, not falsely observed; persistent manual preference P may remain stored separately; no unavailable forced override is claimed as auto-cleared (D-47 Option B, CLOSED by Task 192). | `GetBalancerInfo` override empty; egress and policy/fallback evidence; warning/event; fail-closed evidence for false. | Silent DIRECT when false, blocked Always DIRECT/UDP, no warning/event, false direct-observation claim, stale override claimed auto-cleared. | REQ-196, REQ-206, REQ-212, REQ-215, REQ-217; D-22, D-46, D-47; No. 18 §7.3 | Host + Integration; AX3000T | NOT TESTED |
| 262 | Client UDP default DIRECT | Client UDP flow to non-allowlisted ports (including 443) under Follow routing and VPN active; inspect TPROXY/marks/egress. | UDP not in allowlist bypasses TPROXY and goes DIRECT (not firewall-blocked); no implicit UDP/443 VPN enablement; router/Xray traffic excluded. | Egress showing DIRECT; no TPROXY rule/mark on flow; allowlist unchanged. | Non-allowlisted UDP enters VPN or is blocked; UDP/443 silently enabled. | REQ-208; D-33; REQ-150; §4.8 | Host + Integration; AX3000T | NOT TESTED |
| 263 | Allowlisted client UDP passes VPN | Add specific UDP port/range to allowlist; send matching UDP from Follow device with server UDP support; inspect path/egress. | Matching UDP is intercepted/TPROXY and uses VPN; non-matching UDP remains DIRECT; DNS 53 is outside UDP allowlist policy; no application-specific defaults. | TPROXY counters/access log show VPN path for allowlisted flow; other UDP DIRECT. | Allowlist ignored, DNS captured by client UDP policy, extra ports enabled. | REQ-208; D-33; REQ-151; §4.8 | Host + Integration; AX3000T | NOT TESTED |
| 264 | Always DIRECT outranks UDP allowlist | Always DIRECT device sends UDP on an allowlisted port and TCP; Follow device sends same UDP. | Always DIRECT device remains DIRECT for all traffic; allowlist applies only to Follow device; no TPROXY for Always DIRECT MAC; L2/UDP cannot override L1. | Egress and nft/MAC match evidence: Always DIRECT bypasses; Follow allowlisted UDP uses VPN. | Always DIRECT device enters TPROXY; UDP allowlist overrides Always DIRECT. | REQ-208; D-33; REQ-152; No. 18 §5 | Host + Integration; AX3000T | NOT TESTED |
| 265 | Hysteria2/QUIC upstream bypass and no loop | Selected Hysteria2 server; VPN active with TPROXY; real HTTPS through tunnel and UDP/QUIC upstream observation; check Xray upstream UDP/QUIC vs client UDP policy. | Xray Hysteria2 upstream UDP/QUIC bypasses client interception and does not enter its own TPROXY inbound; client allowlist policy does not capture router/Xray upstream; traffic works without loop growth; Observatory probes also bypass. | Conntrack/socket/egress evidence: Hysteria2 UDP to server is Xray-originated, unmarked/not TPROXY; no self-loop; access log stable. | Hysteria2 connection enters TPROXY/loops, client UDP rule captures upstream, loop/timeout symptoms. | REQ-208, REQ-165; D-33; §5.7; `analysis/150` baseline | AX3000T authorized window | NOT TESTED |
| 266 | UDP allowlist change and server change preserve no-loop | VPN active with UDP allowlist and Hysteria2 or other outbound; modify allowlist; switch/fail/recover server; repeat UDP and tunnel traffic. | Policy change applies immediately; allowlist behavior updates without affecting DNS/DIRECT defaults; server change/failure/recovery never captures Xray upstream/QUIC; no loop; affected flows per 267. | Before/after egress and nft state; Hysteria2 upstream still bypasses; no loop/timeout. | Old allowlist remains, upstream captured after switch, loop appears on recovery. | REQ-208, REQ-204, REQ-210; D-28, D-33; §5.7 | Host + Integration; AX3000T | NOT TESTED |
| 267 | **SUPERSEDED by D-56 (Task M-05; historical only):** Policy change terminates only affected connections; no global flush | Two clients (A affected by change, B unrelated) with established TCP/UDP flows; apply policy change; capture conntrack before/after and A/B traffic; confirm warning text. | Policy applies immediately; only A's affected flows are terminated via exact filters/MAC tuple set; B remains connected; no global conntrack flush; UI shows exact approved warning before confirmation. | Conntrack diff shows only affected entries removed; B connection survives; warning text exact; event/audit recorded. | Global flush, B disconnected, A stale connection unaffected contrary to requirement, wrong warning. | REQ-204, REQ-212; D-28; REQ-213/TV-05; §4.10 | Host + Integration; AX3000T authorized window | SUPERSEDED by D-56/Task M-05; not applicable; replaced by scenarios 322–332 |
| 268 | Clean shutdown cleanup and orphan recovery | VPN active; gracefully stop VPN Manager or disable service; inspect `inet vpnmanager` table, mark rule/route, listener, Xray; then simulate daemon crash/reboot with orphan rules and start recovery. | Shutdown removes Policy Manager table/rule/route/mark use in safe order; no dead listener rules; Xray/manager stopped per contract; on crash/reboot orphan `inet vpnmanager` state is detected and cleaned/recovered before `ACTIVE`; no global conntrack flush; fw4 untouched. | Post-shutdown nft/ip state clean; pre-`ACTIVE` startup recovery evidence; no orphan after boot; no unrelated table change. | Orphan rules survive, duplicate rules after restart, dead port, fw4 modified, global flush. | REQ-209, REQ-210; D-33; No. 20 §8 | Host + Integration; AX3000T authorized window | NOT TESTED |
| 269 | TPROXY listener readiness and no dead-port rule | Start/apply with listener not yet ready; then with ready listener; kill listener unexpectedly while policy exists; send VPN-intended TCP. | Policy apply waits for verified ready listener; status re-checks readiness; no rule points at closed port while claiming active; missing listener after failure yields `NFT_BREAK` then explicit terminal drop, not DIRECT; readiness mismatch reported. | Ordering logs/state; nft/rule evidence only after listener ready; dead-listener test shows drop/no DIRECT; status mismatch. | Rule installed before listener/claims active, or dead listener falls through to DIRECT. | REQ-210, REQ-212, REQ-214; D-33; §5.3 | Host + Integration; AX3000T | NOT TESTED |
| 270 | Phase 6 → Phase 7 effective routing-class interface | Active applied policy generation G with Always DIRECT, Follow profile DIRECT/PROXY, UDP allowlist and engine/WAN/fallback states; call Policy Manager `Decide` for traffic and `Context=dns` queries; inspect DNS Manager boundary. | Same policy snapshot returns one computed class (`DIRECT`/`PROXY`) with reason, generation, profile/rule and separate engine/WAN/fallback facts; DNS context excludes UDP allowlist and consumes result; no duplicate classifier, no DNS nft/fwmark/ip-rule/route ownership; typed `RequestInterception` boundary exists; no DNS implementation or DNS-specific ubus method in Phase 6. | API/internal test matches decisions; DNS context ignores UDP allowlist; generation consistent; interface documented/traceable; DQ-01 closed. | DNS context affected by UDP allowlist, second classifier, DNS Manager writes nft/route directly, DNS-specific ubus method invented in Phase 6. | REQ-207, REQ-212; D-32; DQ-01; `analysis/11` §3/§4; `analysis/10` §16.8 | Host + Integration (Phase 6); Phase 7 boundary review | NOT TESTED |
| 271 | br_netfilter compatibility gate and safe refusal | Read target module/sysctl/per-bridge state; test one bridged LAN client packet reaches `inet` prerouting; attempt activation if incompatible/unknown; verify no sysctl writes. | Target state recorded with evidence; if bridged traffic cannot be proven to enter hooks and no proven safe workaround exists, TPROXY activation refused; no `br_netfilter`/global sysctl modification; no invented target value. | Read-only module/sysctl/per-bridge evidence; packet counter/trace on target; refusal error if unsafe. | Activation with unknown/incompatible bridge path, sysctl changed, target value invented. | REQ-211, REQ-213; D-33; TV-01; §5.2 | AX3000T read-only authorized check + Integration | NOT TESTED |
| 272 | **SUPERSEDED in part by D-56 (Task M-05; historical only for connection termination):** Capability preflight missing kernel module/tool | Test on image without `kmod-nft-tproxy` (or with module absent) and without `conntrack` utility; attempt TPROXY activation/policy change termination. | Preflight detects missing module/tool and refuses activation/affected-flow termination safely; no package installed automatically; no rules/partial state; clear diagnostic; Phase 9 packaging dependency recorded. | Explicit capability error; no TPROXY table/rules; no package mutation; no false active. | Activation proceeds without TPROXY support or connection termination hangs/fails silently. | REQ-214, REQ-210; D-33; TV-04, TV-05; §5.3–§5.5 | Host/emulation + AX3000T authorized window | SUPERSEDED in part by D-56/Task M-05; conntrack-utility/termination part retired; missing-module/fw4-checks remain in current scenarios |
| 273 | TPROXY table/mark/hook conflict refusal | Occupy proposed table 1000 or mark `0x1000` or create conflicting priority/chain in controlled target window; attempt preflight/apply. | Occupancy/conflict detected; apply refused; no overwrite of foreign rules; no partial project state; alternative only with explicit design/verification, not silent reuse. | Conflict report names resource; foreign rules unchanged; no project rules applied. | Foreign resource overwritten, duplicate/ambiguous interception, silent conflict. | REQ-214, REQ-209, REQ-213; D-33; TV-04; §5.3 | Host/emulation + AX3000T authorized window | NOT TESTED |
| 274 | RoutingService boundary, listener and call audit | Static audit generated config/API listener and call sites; inspect `api.listen`, `api.services`, logs/audit; exercise `GetBalancerInfo`/`OverrideBalancerTarget` in a host/integration harness. | Listener is literal `127.0.0.1:<port>`; services are exactly ObservatoryService and RoutingService; forbidden listeners/services (0.0.0.0, LAN/WAN, localhost, IPv6, empty, Unix socket) rejected; VPN Manager calls only the two approved methods; no AddRule/RemoveRule/other method call path exists; no LuCI/LAN/WAN exposure. | Generator negative tests for every forbidden listener/service; call-site/gRPC audit proves two-method allowlist; no runtime rule mutation; status shows runtime override from `GetBalancerInfo`. | Any forbidden listener/service accepted; call path invokes AddRule/RemoveRule; LuCI/LAN access exists; unapproved method claimed disabled. | REQ-215, REQ-216, REQ-229; D-34, D-38; `analysis/11` §10; report 192 | Host/Integration; AX3000T authorized window | NOT TESTED |
| 275 | Unavailable manual override limitation and explicit fallback (D-47) | Source/test check: manual override P set; P becomes unavailable; inspect `GetBalancerInfo` and native selection; then clear override explicitly with `OverrideBalancerTarget(target="")`; test `direct_on_failure=true` and `false` on VPN-intended traffic, Always DIRECT and non-allowlisted UDP. | Source-confirmed: `GetBalancerInfo` exposes override/principle target only (no liveness), override wins even if P is dead and can bypass `fallbackTag` until cleared; explicit empty-target clear is verified via `GetBalancerInfo` and native fallback applies (`true` DIRECT with warning/event, `false` blocked); **automatic cleanup/temporary backup/return is not provided in v1 (D-47 Option B, Task 192)** and must not be claimed. | Before/after `GetBalancerInfo`, raw Observatory, egress/policy evidence, same Xray PID. | Claiming automatic unavailable-override cleanup or temporary backup beyond D-47 Option B (CLOSED by Task 192); silent DIRECT when false; stale override falsely reported cleared. | REQ-196, REQ-205, REQ-212, REQ-217; D-22, D-34, D-46, D-47 | Host + Integration; AX3000T authorized window | NOT TESTED (D-47 Option B, Task 192) |
| 276 | Preferred server deletion and subscription removal cleanup | Manual preference P active; remove P through subscription update (absent), delete active P, delete inactive server, then remove its whole subscription; observe preference, override, server set, profiles/rules and selection. | Subscription update applies updated set; failed update preserves last-known-good; disappeared P clears preference/override before selection; no dangling target; approved available alternative selected (random available when no other approved choice); inactive delete immediate; active delete selects random remaining/approved alternative; subscription removal deletes its servers but preserves profiles/rules; no unnecessary restart. | Persisted preference/override and `GetBalancerInfo` clean; server/profile/rule model and API evidence; update failure preservation; no reference to deleted server; controlled restart warning if needed. | Dangling preference/override/target; profiles/rules lost on subscription removal; partial update corruption; silent restart without warning. | REQ-133, REQ-205, REQ-217, REQ-219; D-35, D-37; `analysis/13` §3/§4 | Host + Integration; AX3000T authorized window | NOT TESTED |
| 277 | Automatic selection has no controller: native behavior across candidate failures | Automatic mode; test candidate failures/recoveries across `random`, `roundRobin`, `leastPing`/`leastLoad`; inspect overrides, preference, traffic and runtime state. | No persistent manual preference and no manager-created override/controller; selection follows exact native strategy/Observatory semantics per connection; one failed observation can exclude an outbound from a strategy that consults Observatory; `fallbackTag` applies when strategy yields no target; no managed replacement, sticky selection, auto-return or continuous-movement promise; recovery produces no manager-triggered return. | `GetBalancerInfo` (override empty), access log, Observatory observations, no controller/timer evidence. | Manager replacement/override, auto-return or sticky claims, manual preference created, thresholds applied. | REQ-196, REQ-206, REQ-218; D-46, D-51 | Host + Integration; AX3000T | NOT TESTED |
| 278 | Normalized routing rule model: conditions, AND/OR, order and actions | Build profiles covering all six v1 condition types (domain exact, suffix, IP/CIDR, GeoIP, GeoSite, port/range), multiple values in one condition, multiple different conditions in one rule, explicit rule order, first-match overlap, DIRECT/PROXY/BLOCK actions, explicit default; compile and inspect Xray JSON with pinned binary. | Different condition types combine as AND; values in one condition are OR; at most one condition group per condition type (duplicate same-type groups rejected, D-52); rules execute in explicit order and first match wins; actions map exactly to `direct`, approved balancer/proxy, `blackhole`; explicit catch-all/default emitted; rule IDs/order preserved; deterministic same-input output; no nested/NOT/expression engine. | Unit/compiler tests and pinned `xray run -test`; generated routing JSON inspection; traffic/integration proves AND/OR/first-match and each action. | OR used across different conditions, AND within alternatives, wrong rule order/action/default, nondeterministic output. | REQ-220, REQ-221; D-39, D-52; `analysis/13` §4.5; `analysis/10` §16.10 | Host + Integration | NOT TESTED |
| 279 | Invalid, ambiguous and unsupported routing rules | Submit unknown condition type, malformed domain/IP/CIDR/port, unknown/missing GeoIP/GeoSite category, unsupported imported field, duplicate condition groups of the same condition type in one rule, duplicate/conflicting rule/order, missing explicit default/catch-all, invalid balancer selector, BLOCK mapping attempt to DIRECT; attempt save/activation; validate generated config with pinned Xray. | Invalid/ambiguous/unsupported input rejected with validation error, never silently reinterpreted or merged; duplicate condition groups of one type rejected (D-52); no partial persistent change; previous applied profile remains; invalid config never activates; pinned `xray run -test -c` rejects invalid config; valid config passes; BLOCK never maps to DIRECT. | Error cases and storage hash unchanged; pinned Xray test results; no Xray start/activation on invalid; diagnostics identify rule/field. | Silent reinterpretation/coercion, duplicate group merging, partial save, activation of invalid/ambiguous rules, implicit DIRECT or wrong default. | REQ-220, REQ-221; D-39, D-52; `analysis/13` §4.5 | Host + Integration | NOT TESTED |
| 280 | Sniffing, unknown domain, all three domainStrategy values and Phase 7 DNS boundary | Follow routing through TPROXY; test HTTP/TLS/QUIC sniff success, unknown/encrypted protocol or sniff failure, zone with IP/port rule and explicit default; test profiles with `AsIs`, `IPIfNonMatch`, `IpOnDemand` and an invalid value; inspect generated config for `routeOnly: true`, `routing.domainStrategy` and absence/reservation of `dns`; verify no DNS interception. | Native sniffing populates domain only for routing with `routeOnly: true` set explicitly; original destination preserved; sniff/unknown domain falls through domain rules to ordered IP/port rules and explicit default, never implicit DIRECT; all three `domainStrategy` values compile and behave per pinned source (unknown value rejected by product, not silently mapped to AsIs); generated config emits only `routing.domainStrategy` and no `dns` section in Phase 6; top-level `dns` section is reserved for Phase 7 DNS Manager ownership (D-50); without a `dns` section Xray uses its native default lookup behavior for `IPIfNonMatch`/`IpOnDemand`, which is source-observed behavior and not an approved router-global DNS policy or per-client DNS context; D-53/P6-04 is CLOSED by owner-approved Option A (Task 192) and the complete DNS integration contract is closed at the architecture level; Phase 6 implements no router-global DNS policy, DNS interception or DNS Manager; router-originated traffic remains DIRECT; Phase 6 provides the effective client routing-class contract for Phase 7; DNS context remains D-32 as closed by D-53. | Packet/traffic and access-log evidence for each case; config inspection for routeOnly/sniffing/domainStrategy and no `dns` section; unknown-domain path matches explicit rule/default; Phase 7 contract boundary review. | Sniffed domain rewrites destination incorrectly; unknown domain silently bypasses to DIRECT; DNS policy/interception/`dns` section introduced; unknown strategy silently AsIs; sniff failure causes unintended DIRECT. | REQ-220, REQ-222, REQ-232; D-32, D-39, D-45, D-50, D-53; `analysis/10` §16.8; `analysis/18` §6/§7 | Host + Integration; AX3000T authorized window | NOT TESTED |
| 281 | GeoIP/GeoSite RoscomVPN categories, missing assets and bootstrap | With actual RoscomVPN `.dat` files on host/isolated harness, validate `geoip` categories `direct`/`whitelist`/`private` and GeoSite categories such as `category-ru`/`category-geoblock-ru`/`whitelist`/`private`/`youtube`/`telegram`/`github`; try non-existent codes and standard `geoip:ru`/`geosite:google`; attempt startup/activation with missing/corrupt `.dat` (including both files absent). | Actual RoscomVPN artifacts are accepted by pinned Xray; category validation refuses missing/unknown codes instead of assuming standard names; missing asset refuses startup with asset path/error (`app/geodata.New` rejects via `ResolveAsset`/`os.Stat`; routing matchers also fail at startup); exact v26.11.9 cannot download missing initial assets, so the LuCI-confirmed installation workflow is blocked pending initial provisioning; D-48 is CLOSED for bundling (not approved; package-shipped seed eliminated); no conversion/downloader pipeline; no silent fallback. | Pinned `xray run -test` with actual artifacts; profile validation/activation errors; file presence and category list evidence; artifact hashes/sizes recorded; missing-file startup failure evidence. | Standard category assumed without check, missing code silently ignored, wrong source converted, missing asset activates, bootstrap download claimed. | REQ-221, REQ-225, REQ-231; D-42, D-48; `analysis/21` §13.7 | Host Integration with actual artifacts; AX3000T authorized window | NOT TESTED (D-48 CLOSED for bundling by Task 192; initial provisioning method clarified by Task 253/265: explicit user-triggered Download or explicit local import/manual placement) |
| 282 | HAPP import mapping, RouteOrder and reporting | Import HAPP profile fixture containing GlobalProxy, RouteOrder, DomainStrategy, DirectSites/DirectIp/ProxySites/ProxyIp/BlockSites/BlockIp, Geoipurl/Geositeurl, LastUpdated, RemoteDNS*/DomesticDNS*/DnsHosts, FakeDNS and UseChunkFiles, plus unknown field/matcher and non-RoscomVPN URL; inspect preview report and saved normalized profile. | Supported routing fields map into normalized ordered rules with declared RouteOrder group precedence preserved (not flattened); GlobalProxy sets explicit default; actions map correctly; DNS fields/FakeDNS/UseChunkFiles are ignored/deferred/unsupported and reported, never applied; source URLs checked as provenance; unknown fields/tokens rejected/flagged; raw HAPP JSON not persisted; semantic differences and attention items shown; no Mihomo/sing-box path. | `preview_import` report lists imported/ignored/unsupported/attention/semantic differences for every field; normalized profile compiles/validates; stored profiles.json contains no raw HAPP; RouteOrder order visible in generated rules. | Silent dropping/reinterpretation, flattened precedence, DNS/FakeDNS/UseChunkFiles applied, arbitrary URL fetched, raw JSON persisted. | REQ-223; D-40; `analysis/12` §3.5; `analysis/13` §4.5 | Host + Integration | NOT TESTED |
| 283 | Mihomo/sing-box permanent exclusion audit | Static audit source/packages/API/importers/UI/docs/tests and test sample Mihomo YAML/rule-provider, sing-box JSON and `.srs`; attempt import paths. | No Mihomo/Clash/sing-box import, rule-provider support, `.srs` support, converter/adapter or runtime dependency exists; unsupported formats rejected clearly, not detected as HAPP/Xray subscription; no future compatibility promise; background research only. | Code/dependency/schema search returns no support path; negative import tests reject each format; package contents unchanged. | Hidden import/provider/adapter/dependency or acceptance of `.srs`/Mihomo/sing-box as supported format. | REQ-224; D-41; `analysis/22` §5 | Host static audit + negative tests | NOT TESTED |
| 284 | Native geodata updater: pre-existing files, schedule and successful reload | Configure generated `geodata` block (cron `@every 24h`, outbound `direct`, RoscomVPN HTTPS URLs, `/usr/share/xray` assets); **pre-provision initial `.dat` files**; run pinned Xray on host/isolated harness with a reachable test mirror/RoscomVPN artifact, trigger schedule or accelerated test interval; inspect files, process, logs and traffic. | Generated config uses native top-level geodata only; initial files exist (bootstrap is an external prerequisite; exact v26.11.9 cannot download missing initial assets — D-48 resolved by Task 192: bundling not approved); cron is configurable; outbound direct; Xray downloads over HTTPS, swaps files, reloads without restart; new connections use updated data; existing connections not promised to migrate; no VPN Manager downloader/cron/updater/conversion exists; no startup immediate run/catch-up claim. | Xray config and process evidence; file hash/mtime/size changes; logs show native update/reload; same Xray PID; traffic/new-connection evidence; no parallel timer/process. | Config uses wrong schema/outbound/URL/path; custom downloader/cron/cron entry created; update claims success without evidence; Xray restart required; bootstrap claimed. | REQ-225, REQ-226, REQ-231; D-42, D-43, D-48; `analysis/10` §16.11 | Host/Integration with controlled mirror; RoscomVPN artifact compatibility | NOT TESTED (D-48 CLOSED for bundling by Task 192; initial provisioning method clarified by Task 253/265: explicit user-triggered Download or explicit local import/manual placement) |
| 285 | Native geodata updater failure matrix and limitations | Exercise timeout, stalled/slow download (no total deadline), connection failure, invalid/non-HTTPS URL, corrupt/incompatible `.dat`, partial swap with second asset failure, reload failure (both registry reloads attempted; file-only rollback), missing initial files, low storage/memory conditions (where safely emulated), Xray restart/missed schedule; inspect last-known-good files, in-memory state and observable status/logs. | Native behavior matches pinned source: download/reload failure preserves last-known-good files where swap permits; partial pair/reload may leave mixed in-memory versions; this is a documented known limitation, and owner risk acceptance is pending AX3000T target verification and explicit owner acceptance; no checksum/signature/content validation, no total deadline, no free-space preflight, no fsync/hard-kill guarantee, no status API means only file/error evidence; missing initial files fatal; no startup run/catch-up; no parallel workaround; failure observable via logs/status only to supported extent. | Controlled fault-injection results per case; file hashes/state; Xray logs; API/status shows only observable facts and never invented success; documented known limitations in report; owner risk acceptance pending AX3000T target verification. | Invented atomic pair/rollback/checksum/status/deadline guarantee; corrupt file silently accepted as valid; custom updater introduced; target-only behavior claimed PASS. | REQ-226, REQ-227, REQ-230; D-43, D-44, D-49; `analysis/10` §16.11 | Host/source/emulation; target unsafe cases deferred to 286 | NOT TESTED |
| 286 | AX3000T geodata resources, restart/missed schedule and live traffic | Authorized AX3000T window: record `/usr/share/xray` artifacts, overlay and tmp/backup free space; run native update/reload on 24h schedule via temporary controlled test interval; measure peak Xray/vpnmand RSS and CPU, reload time, new vs established connection behavior; test low storage/memory, Xray restart during update/kill mid-swap, extended stop/missed schedule, corrupt/missing file startup, and recovery. | Persistence/temp/backup space adequate for RoscomVPN `.dat` pair or activation/update refused safely; no RAM estimate from file size; peak memory/CPU and live traffic impact recorded; existing connections not claimed migrated; new connections use reloaded data when success; hard-kill/missed-schedule/missing-file behavior matches limitations with no invented recovery; no sysctl/package/router change outside approved window. | Measured sizes/free space, RSS/CPU sampling, timing, file hashes, connection/traffic evidence, logs and failure outcomes; target-only result recorded separately from host/source. | Routed RAM/CPU inferred from file size; target PASS claimed from host tests; low-memory/storage failure corrupts LKG silently; unapproved router changes. | REQ-228, REQ-230; D-43, D-44; `analysis/10` §16.11; `analysis/21` §13.7 | AX3000T authorized window only | NOT TESTED |
| 287 | RoutingService local-process exposure and no LuCI/LAN access | With Xray running with approved api block, attempt gRPC access from a local process/UID able to reach loopback and from LAN/WAN/LuCI; inspect listener binding, firewall/interface exposure and registered methods; review documentation/UI claims and D-47 boundary. | Listener only on literal `127.0.0.1:<port>`; no LAN/WAN/LuCI reachability; any able local process can call registered methods including `AddRule`/`RemoveRule` because registration has no method allowlist, and loopback is not process authorization/auth; this is documented as accepted risk, not claimed disabled; VPN Manager itself invokes only `GetBalancerInfo`/`OverrideBalancerTarget`; existing `ObservatoryService.GetOutboundStatus` supplies raw observations; no credentials added without approval. | Local access proof limited to loopback; LAN/WAN connection fails; documentation/status states actual exposure; method registry source evidence; no LuCI/API tunnel. | Claim that unapproved methods are disabled or loopback authorizes process; LAN exposure; hidden proxy/UI endpoint. | REQ-215, REQ-216, REQ-230; D-34, D-47; `analysis/11` §10; report 194 | Host/Integration + local exposure audit; AX3000T read-only authorized check | NOT TESTED |
| 288 | Routing modes: explicit default/catch-all, no accidental first-outbound | Create/compile Global Proxy, Global Direct and Selective profiles (including Global modes with DIRECT/PROXY/BLOCK exception rules and Selective with explicit DIRECT/PROXY defaults); inspect generated Xray rules/outbounds, test unmatched and exception traffic, deliberately remove catch-all in a negative harness; validate with pinned Xray. | All modes keep their ordered rules and emit explicit deterministic catch-all/default (Global Proxy → PROXY, Global Direct → DIRECT, Selective → explicit DIRECT/PROXY, never implicit BLOCK); global presets never discard exceptions; rules run before catch-all; `outbounds[0]` is not an accidental DIRECT/default bypass; negative missing catch-all rejected; legacy v1 migration preserves behavior. | Generated JSON and invariant tests; traffic/integration proves unmatched and exception actions for each mode; pinned `xray run -test`; negative test fails closed. | Unmatched traffic falls to accidental first outbound; wrong default/mode; exception rules discarded in Global modes; missing catch-all accepted; v1 migration changes behavior. | REQ-220; D-39; `analysis/18` §3/§7.3; `analysis/13` §4.5 | Host + Integration | NOT TESTED |
| 289 | BLOCK action: mapping, precedence and fail-closed | Profile with BLOCK rules for TCP and allowlisted UDP (domain/IP/port), overlapping DIRECT/PROXY rules, Always DIRECT device and non-allowlisted UDP; set `direct_on_failure=true` and `false`; send traffic and inspect access/egress. | BLOCK maps only to `blackhole` and never DIRECT; first-match order respected; Always DIRECT remains DIRECT even against BLOCK; non-allowlisted UDP remains DIRECT at L2 and never reaches profile BLOCK; allowlisted UDP/TCP matching BLOCK is dropped/blackholed; engine/all-server fallback never turns a BLOCK rule into DIRECT; no Quick Block/blocklist subsystem appears. | Egress/access-log evidence for blocked vs DIRECT/proxy; nft/Policy order for Always DIRECT/UDP; generated `blackhole` mapping; both fallback settings tested. | Blocked traffic leaks DIRECT; BLOCK overrides Always DIRECT or UDP default; fallback bypasses BLOCK; blocklist/Quick Block reintroduced. | REQ-196, REQ-220, REQ-221; D-22, D-39; `analysis/18` §3/§5/§7.3 | Host + Integration; AX3000T authorized window | NOT TESTED |
| 290 | Server/subscription/no-server lifecycle and autostart | Test update success/failure, active/inactive server deletion, subscription deletion preserving profiles/rules, deleting last subscription, starting/stopping Xray, autostart with no servers, adding subscription after stopped/deleted, autostart across upgrade simulation, restart-causing change warning and controlled apply; inspect preference/override. | Approved D-37 behavior for every case: update failure preserves last-known-good; active delete selects random available remaining/approved alternative and cleans override; inactive delete immediate; subscription delete removes servers only; last subscription may be deleted; no servers keeps Xray stopped and autostart cannot start it; adding subscription later does not auto-start; autostart preference preserved; warn before restart-causing change and apply controlled; no unnecessary restart; no dangling target; preference/override cleanup per D-47 source-confirmed boundary. | State/API/autostart/config evidence for each case; no Xray start without explicit enable; warning/log for restart; profiles/rules unchanged after subscription delete; preference/override clean. | Autostart starts with no servers or after adding subscription; Xray restarted unnecessarily; profiles/rules lost; dangling server reference; warning omitted. | REQ-133, REQ-217, REQ-219; D-35 (superseded in part), D-37, D-47; `analysis/20` §5; `analysis/13` §3/§4 | Host + Integration; AX3000T authorized window | NOT TESTED |
| 291 | Xray restart resets runtime override; no controller re-derivation | With manual preference P and runtime override set (P or another target), restart Xray normally/through controlled apply; inspect `GetBalancerInfo` before/after, persisted preference and native selection; also test automatic mode restart. | Xray restart resets runtime override; persistent manual preference P remains only if still valid and is reported separately from the runtime override; no controller re-applies or re-derives an override automatically without an approved D-47 mechanism; native strategy/fallback selection applies until explicit action; automatic mode creates no preference; no stale applied-override claim; no config regeneration merely to change target during normal operation. | Before/after `GetBalancerInfo`, Xray PID, persisted settings, API/status selection fields; no dangling target; fallback state honestly reported. | Stale override claimed after restart; dangling preference; manual preference in auto mode; automatic re-apply without approved mechanism; unnecessary restart for runtime change. | REQ-133, REQ-205, REQ-215, REQ-217, REQ-218, REQ-229; D-46, D-47; `analysis/11` §10; report 194 | Host + Integration; AX3000T authorized window | NOT TESTED |
| 292 | GeoIP/GeoSite installation bootstrap conflict (D-48) | Approve UX test attempt: LuCI Routing tab offers installation after explicit confirmation with both `.dat` files absent; try to start Xray/native updater; inspect config validation, startup error, logs and UI/status claims. | No false installation success: exact v26.11.9 cannot download missing initial assets (`app/geodata.New` rejects via `ResolveAsset`/`os.Stat`; routing matchers fail at startup; cron has no immediate run); start/installation is refused with clear diagnostic until initial assets exist; **no hidden/parallel downloader, seed or workaround exists**; the LuCI-confirmed installation UX requires initial assets, which cannot be obtained by Xray alone; D-48 is CLOSED for bundling (Task 192, not approved; package-shipped seed eliminated), and initial provisioning is explicit user-triggered Download or explicit local import/manual placement (Task 253/265 clarification); no automatic download or hidden bootstrap; GeoIP/GeoSite rules unavailable before asset load. | Startup/validation error and logs; absent/unchanged files; UI/status does not claim installed/updated; owner decision record. | Claimed successful Xray bootstrap download; hidden helper/wget/seed; rules/routing activated without assets; status claiming GeoIP installed. | REQ-225, REQ-226, REQ-231; D-42, D-43, D-48; `analysis/10` §16.11; `analysis/21` §13.6 | Host (source/config negative test); AX3000T authorized window | NOT TESTED (D-48 CLOSED for bundling by Task 192; initial provisioning method clarified by Task 253/265: explicit user-triggered Download or explicit local import/manual placement) |

---

## Phase 4 host evidence (2026-12-10, `work` branch; historical host evidence — Phase 4 was accepted by the owner on 20.12.2026 and merged by Task 169)

This section records executed evidence. It does not mark any scenario above as
passed on a target device.

| Check | Command / environment | Result |
|---|---|---|
| Unit and API tests for profiles, compiler, invariants, Observatory decoding and API shape | `go test ./...` on Linux WSL2, Go 1.27.4 | Pass |
| Race detector on affected packages | `go test -race ./internal/profiles ./internal/xray ./internal/api ./internal/subscriptions` | Pass |
| Static checks | `go vet ./...`, `git diff --check` | Pass |
| ARM64 static build | `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build -trimpath -buildvcs=false -ldflags "-s -w" ./cmd/vpnmand` | Pass |
| Exact pinned Xray validation of compiler output | `tools/xray/phase4-host-tests.sh`, Xray v26.11.9, VLESS+REALITY, VMess WS+TLS, Trojan TLS | 3/3 `run -test` pass |
| Real loopback data transfer | same harness, 1 MiB payload, SHA-256 compared | 3/3 match |
| Native Observatory readout | same harness, `GetOutboundStatus` on 127.0.0.1 from a real process | Pass, 1 record |

Not executed: target-router tests, real-provider tests, browser/uhttpd LuCI
checks, system-wide interception. See `analysis/105` §3.3 and §7.

---

## Task 134 host evidence (2026-12-14, `work` branch, not merged)

This section records executed host evidence for the four-protocol and Xray JSON
import slice. It does not mark target verification.

| Check | Command / environment | Result |
|---|---|---|
| URI parser: four protocols, positive and negative fixtures | `go test ./internal/subscriptions` | Pass |
| Xray JSON: single/array/full config, multi-endpoint, multi-user, duplicate keys, deep nesting, unsupported fields | `go test ./internal/subscriptions` | Pass |
| Preview/confirmation: no mutation, SID binding, cancel, expiry, restart, one-shot, partial confirmation | `go test ./internal/subscriptions` | Pass |
| Persistence round-trip and legacy defaults | `go test ./internal/subscriptions` | Pass |
| Compiler and static invariants for all four protocols and new transports | `go test ./internal/xray` | Pass |
| API/ACL registry and session authorization after adding preview/confirm/cancel | `go test ./internal/api ./internal/ubus` | Pass |
| Pinned Xray `run -test` of nine generated configurations, including Hysteria2 and both Vision flows | Xray 26.11.9, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`, WSL2 amd64 binary | 9/9 `Configuration OK` |
| Full Go suite, race detector, static checks, ARM64 cross-build | recorded in `analysis/134` | See report |

Not executed in Task 134: any AX3000T installation, process launch, network
change, real Hysteria2 tunnel or target test. That was **BLOCKED/PENDING** at
that time (REQ-180); Task 150 later verified the Hysteria2 target tunnel on
AX3000T (`analysis/150`, `analysis/151`).

## Task 160 target evidence (2026-12-18, `work` branch, not merged)

- Test Build: `20261218T170000Z-e5db718`, commit `e5db718`, Xray `1d2987a9...`.
- Production APK: `vpnmanager-0.2.0-r3.apk`, SHA-256 `7060c0cb5a32e049fa85ee14f1052ac8aafd7b162b5bed08e97e6146cab0ea3e`, vpnmand `6428691cca9e696be55d657dd11d9ac6ca030c57ab7700e82258a0f4ab835d36`.
- Workstream A: `vpnmanager.config.get/set` target-verified; saved `direct_on_failure=false`, Xray PID unchanged, `PendingReconnect`; after disable/enable `fallbackTag:blackhole` and `application_state:applied`.
- Workstream C: production APK installed, started, served `vpnmanager.config`, removed cleanly; no `vpmtestctl`; no residual vpnmand/Xray.
- Host: `go test ./internal/api ./internal/engine ./internal/ubus ./internal/config -count=1` pass.
- Not induced on target: stale >312 s, API-error-while-alive, deadline-exceeded-while-alive, unreadable settings; W-03 remains PARTIAL with Task 157 measurements.

## Task 200 test evidence (2026-12-24; TPROXY integration, D-54, firewall4, Xray readiness, AX3000T)

Task 200 extends scenarios 248–252 (Flow Offload), 263–269 (TPROXY preamble/precedence/listener gating) and 271–272 (fw4/bridge) with the following required coverage. Automated results and target NOT TESTED items are recorded in `analysis/206`.

| Area | Required cases | Result |
|---|---|---|
| D-54 Flow Offload | software enabled refusal; hardware enabled refusal; UCI/runtime unknown refusal; both disabled allowed; API status separate states/warning; UI warning and unknown never shown disabled; server-side refusal independent of UI | Host tests PASS; AX3000T Flow Offload `1/1`→`0/0`→`1/1` persistent+runtime verified under test-only authorization; target activation NOT TESTED |
| Xray listener/readiness | fixed config/port/wildcard/TCP+UDP/tproxy; real pinned v26.11.9 positive snapshot; stale process identity; config change; planned stop; unexpected process loss; pidfd permission-denied and unsupported; TCP-only; UDP-only; wrong `IP_TRANSPARENT`; port conflict/mismatch | Focused unit tests and real Xray isolated-namespace test PASS; target NOT TESTED |
| Policy Manager integration/lifecycle | production wiring; Apply requires fresh readiness; Stage side-effect-free/foreign protection preserved; planned enable/disable ordering; unexpected Xray loss keeps fail-closed policy (no PROXY→DIRECT leak); recovery requires new readiness + Apply; removal idempotent/ownership-safe | Coordinator, `cmd/vpnmand` wrapper, namespace, focused tests PASS; target NOT TESTED |
| Firewall4 admission | exact generated rule; active-drop admission accepted; empty/drop/refuse; late admission refused; foreign rule still refused; no fw4 modification; package payload/removal | Fake list and isolated namespace tests PASS; payload/tool checks PASS; target admission-rule validation NOT TESTED |
| Policy precedence | Always DIRECT; DNS/53 excluded; selected PROXY; UDP default DIRECT + allowlist; TCP selected; terminal drop; original destination preserved (TPROXY does not rewrite destination) | Existing isolated namespace packet-path tests retained and PASS |
| Static/regression | focused policy/xray/api/vpnmand, race affected packages, full suite, vet, gofmt, diff-check | Recorded in `analysis/206` |

Target limits (Task 200 §7): no package install/remove, no reboot, no networking restart, no conntrack flush/deletion, no WAN/LAN change, no unrelated firewall/UCI/sysctl/module changes, no household test sources. New product build was not installed on AX3000T; target activation/readiness/firewall4/packet/lifecycle tests are NOT TESTED with the exact blocker recorded in `analysis/206`.

## Task 203 regression scenarios (2026-12-24; D-55 management-plane protection and safe startup)

These scenarios are added for Task 203. They do not replace Task 202 scenarios; `direct_on_failure` behavior remains covered by the Task 202 tests. No new build was installed on AX3000T in Task 203, so target rows are NOT TESTED.

| ID | Scenario | Steps | Expected result | Evidence status |
|---|---|---|---|---|
| 293 | Router-local destination exclusion in generated policy | Stage capture and DIRECT plans; inspect prerouting rule order and JSON; apply to isolated namespace with local TCP services on ports 22 and 80 and allowlisted local UDP on 6000; send selected client traffic to router address | `fib daddr type local return` appears exactly once after ingress return and before Always DIRECT, DNS/53 and TPROXY; local TCP/UDP reaches local services; selected forwarded TCP still reaches TPROXY with original destination; forwarded allowlisted UDP still reaches TPROXY | Host/namespace PASS (`TestTask203ManagementPlaneBypassInCaptureAndDirect`, `TestNamespaceTPROXYPacketPath`); target NOT TESTED |
| 294 | Missing or unsupported management-plane protection fails safely | Inject nft syntax/check failure at Stage; remove the fib rule after nft apply in fake readback for initial apply and for update generation; observe cleanup/rollback | Stage changes no kernel state; initial apply leaves no project table, rule or route; failed update restores previous verified protected generation; no unprotected interception remains | Host PASS (`TestTask203UnsupportedFibFailsStageBeforeKernelChange`, `TestTask203MissingLocalBypassFailsApplyAndRollsBack`); target NOT TESTED |
| 295 | Safe startup ordering with persisted enabled intent | Start daemon with `intent=enabled`; verify ubus registration completes before component startup; simulate unavailable ubus registration and verify no component starts | Failed ubus registration exits before Xray/Policy startup and leaves settings unchanged; with registration ready, management bypass is in the same atomic plan as interception and is verified before a healthy generation is reported; no boot-time lockout | Host PASS (`TestTask203UbusRegistrationFailurePreventsActivation`, policy lifecycle/namespace tests); target reboot/startup NOT TESTED (no reboot authorized) |
| 296 | Repeated lifecycle and generation stability | Build multiple capture/DIRECT generations; perform repeated apply/remove cycles; count local-bypass rules and table resources | Each generation contains exactly one local-bypass rule; no rules, marks, routes or tables accumulate; removal preserves foreign state | Host PASS (`TestTask203RepeatedGenerationsDoNotAccumulateBypassRules`, existing rollback/foreign-state tests); target NOT TESTED |
| 297 | Task 202 fallback and recovery remain intact with new rule | Run Task 202 true/false unexpected-exit tests and namespace DIRECT/recovery test after adding local-bypass rule | `direct_on_failure=true` yields verified explicit DIRECT generation; `false` preserves fail-closed capture; policy/transaction/rollback failure never yields DIRECT; explicit recovery creates fresh generation; local bypass remains in both capture and DIRECT | Host/namespace PASS (`TestTask202*`, `TestNamespaceTask202DirectFallbackAndRecovery`); target NOT TESTED |
| 298 | Target cleanup without replacement build | Inspect manifest and files, back up `/etc/vpnmanager` to root-only directory, verify SHA-256, stop service, run manifest-owned Test Build removal, remove empty owned directories, reload fw4 from unchanged config to remove package-owned admission include, verify no procs/files/policy/rule/table, preserve data and backups | Installed build `20261224T144538Z-72a0693` removed; `/etc/vpnmanager` and all backups intact; no VPN Manager process, executable, integration file, table, mark, ip rule or route remains; WAN/LAN, SSH, LuCI and Flow Offload state preserved; no replacement build installed | Target evidence PASS with documented observations (`analysis/209`); corrected fix target validation NOT TESTED |

## Task 204 regression scenarios (2026-12-25; safe startup when ubus is disabled or unavailable)

These scenarios close Task 203 audit Major M-01. They do not replace Task 202 or Task 203 scenarios. No router installation, activation, reboot or target testing was performed in Task 204, so all target rows are NOT TESTED.

| ID | Scenario | Steps | Expected result | Evidence status |
|---|---|---|---|---|
| 299 | Empty ubus socket with enabled and disabled intent | Start daemon with `-ubus-socket ""` and persisted `intent=enabled`; repeat with `intent=disabled` | Enabled intent exits 1 before `Core.Start`, Xray and Policy Manager; no daemon-started or ubus-ready log; settings unchanged. Disabled intent retains diagnostic startup: daemon starts, logs ubus disabled, Xray does not start (`intent=disabled`), state is `DISABLED_BY_USER`, shutdown exits 0 | Host PASS (`TestTask204EmptyUbusWithEnabledIntentPreventsStartup`, `TestTask204EmptyUbusWithDisabledIntentPreservesDiagnosticStartup`); target NOT TESTED |
| 300 | ubusd connection failure and object registration rejection | Run daemon with missing ubusd socket; run fake ubusd rejecting the first ADD_OBJECT; observe exit and component probes | `Ready` does not close; daemon exits 1 before `Core.Start`; no Xray or Policy Manager start; failed connection closes; settings unchanged | Host PASS (`TestTask204UbusdConnectionFailurePreventsStartup`, `TestTask204ObjectRegistrationRejectionPreventsStartup`, `TestTask204ConnectionFailureDoesNotCloseReady`, `TestTask204ObjectRegistrationRejectionPreventsReady`); target NOT TESTED |
| 301 | Partial registration and registration timeout | Fake ubusd accepts the first object then rejects the second; fake ubusd accepts HELLO and never replies to ADD_OBJECT | Partial object set never closes `Ready`; daemon exits 1 via startup deadline before components; failed connection closes; timeout closes the transport without `Ready`, no Xray or Policy Manager start | Host PASS (`TestTask204PartialRegistrationPreventsStartup`, `TestTask204RegistrationTimeoutPreventsStartup`, `TestTask204PartialRegistrationPreventsReady`, `TestTask204RegistrationTimeoutDoesNotCloseReady`); target NOT TESTED |
| 302 | Cancellation during registration | Fake ubusd holds ADD_OBJECT; cancel daemon context after request observed | Startup logs cancelled registration, exits 1 before components, releases ubus transport goroutine/socket, leaves settings unchanged | Host PASS (`TestTask204CancellationDuringRegistrationPreventsStartup`); target NOT TESTED |
| 303 | Complete registration, normal startup and ordered shutdown | Fake ubusd accepts all 13 objects; run with disabled and enabled intent; wait for component startup, then request shutdown | All 13 objects register before `Ready`/components; `Core.Start`, Xray component and Policy component are invoked once; daemon logs started and stopped, exit 0; 13 objects are removed on shutdown; runtime snapshot is `DISABLED_BY_USER` or `STARTING`; no target activation | Host PASS (`TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown`); target NOT TESTED |
| 304 | Component activation boundary on rejected startup paths | Use startup probes recording `Core.Start`, Xray component Start and Policy component Start on every rejected path and on disabled diagnostic startup | Every prohibited path records zero `Core.Start`, Xray and Policy component calls; disabled empty-ubus diagnostic mode starts only with Xray refusing due disabled intent and Policy Manager not applying interception | Host PASS (activation probes in `TestTask204*`; disabled-intent behavior in `TestTask204EmptyUbusWithDisabledIntentPreservesDiagnosticStartup`); target NOT TESTED |
| 305 | Task 202 and Task 203 regression preservation | Run full Go test suite and focused race tests after startup changes; reuse valid Task 203 namespace evidence because packet-path code/tests are unchanged | Task 202 DIRECT/fail-closed, Task 203 local-bypass/rollback and existing ubus registration/reconnect tests pass; no unrelated API/ACL/UI/config regression | Host PASS (`go test -count=1 ./...`, `go test -race -count=1 ./cmd/vpnmand ./internal/ubus ./internal/policy ./internal/xray`, focused `TestTask202*`/`TestTask203*`); Task 203 namespace results reused; target NOT TESTED |
| 306 | ubus server creation failure and invalid-settings diagnostic mode | Force `ubus.NewServer` error with enabled intent; start with unparseable settings carrying `intent="enabled"` and empty ubus socket | Server creation failure logs refusal, exits 1 before components and leaves settings unchanged. Unparseable settings stay in non-ready diagnostic mode: no component Start, no ubus-ready log, exit 0 and settings unchanged | Host PASS (`TestTask204UbusServerCreationFailurePreventsStartup`, `TestTask204InvalidSettingsWithEmptyUbusStaysDiagnostic`); target NOT TESTED |
| 307 | Core retained component rollback and shutdown | Deterministic fakes for retained and non-retained components; component failure, state-publication failure, normal shutdown, failed startup cleanup, repeated Stop and cancellation | Retained component is not stopped on component-start rollback; all components including retained are stopped on state-publication failure; normal shutdown stops retained components; cleanup errors propagate; repeated Stop is idempotent; no unowned component remains | Host PASS (`internal/core` TestCoreRetention*) |
| 308 | vpnComponent startup ordering and failure retention | Fake Xray and Policy coordinator dependencies; success, Xray start failures, Capture apply failure, Xray stop failure, shutdown and repeated cycles | Fallback apply precedes Xray start; Capture follows readiness; fallback remains after Xray/readiness/Capture failures; Xray stop errors are joined with the original failure; normal and retained shutdown remove policy and stop Xray | Host PASS (`cmd/vpnmand` TestVPNComponent*) |
| 309 | Coordinator ProcessRunning=true transition to Capture | Coordinator with ready listener and ProcessRunning true/false/error | Fallback is applied before ProcessRunning; true transitions to Capture; error preserves fallback and surfaces the error; false keeps fallback | Host PASS (`internal/policy` TestCoordinatorStartupProcessRunning*) |
| 310 | Core cleanup ownership and retry | Component start failure or state-publication failure followed by failed and successful Stop | Failed cleanup remains owned and retryable; successful cleanup releases ownership; multiple failures are joined; cancellation preserves ownership | Host PASS (`internal/core` TestCoreOwnership*) |
| 311 | vpnComponent partial cleanup retry | Injected policy Remove and/or Xray Stop failures, then success | Failed cleanup is propagated; successful partial cleanup is not repeated incorrectly; later Stop retries remaining cleanup | Host PASS (`cmd/vpnmand` TestVPNComponentPartialCleanupPolicySuccessXrayFailureRetry, TestVPNComponentPartialCleanupPolicyFailureXraySuccessRetry, TestVPNComponentPartialCleanupBothFailRetry, TestVPNComponentPartialCleanupRepeatedSuccessIdempotent, plus TestVPNComponentPolicyCleanupFailureDuringShutdown and TestVPNComponentStopBothErrorsJoined) |
| 312 | Core Start rejected while cleanup incomplete | Start, failed Stop, rejected Start, retry Stop, successful Start | Start returns invalid state; no new Start calls occur; retained ownership survives; cleanup retry succeeds; later Start succeeds | Host PASS (`internal/core` TestCoreLifecycleFailedStopRejectsStartThenRetrySucceeds) |
| 313 | M-04 recovery refuses without persisted-intent resolver | Backend present; `IntentEnabled` nil; owned residual state may exist; call `Recover` | Recovery returns invalid state before backend removal; no nft delete, ip rule/route mutation or table change occurs | Host PASS (`internal/policy` `TestTask211RecoveryRefusesWithoutBackendSideEffects` nil-resolver subtest) | Host + Integration |
| 314 | M-04 recovery refuses on intent resolver error | `IntentEnabled` returns an error; call `Recover` | Recovery returns the resolver error; no backend removal side effect occurs | Host PASS (`internal/policy` `TestTask211RecoveryRefusesWithoutBackendSideEffects` resolver-error subtest) | Host + Integration |
| 315 | M-04 recovery refuses when VPN intent is enabled | `IntentEnabled` true; call `Recover` | Recovery returns invalid state before backend removal; no DIRECT fallback is created | Host PASS (`internal/policy` `TestTask211RecoveryRefusesWithoutBackendSideEffects` intent-enabled subtest) | Host + Integration |
| 316 | M-04 recovery refuses active policy in current coordinator | `c.Applied()` true; `IntentEnabled` false; call `Recover` | Recovery returns invalid state; no backend removal side effect occurs | Host PASS (`internal/policy` `TestTask211RecoveryRefusesWithoutBackendSideEffects` active-policy subtest) | Host + Integration |
| 317 | M-04 recovery removes owned residual state after process restart | Owned table plus exact project ip rule/route; backend has no applied/emergency record; `IntentEnabled` false; call `Recover` | Owned table, exact rule and route are removed; process-local state remains cleared; no foreign resource is touched | Host PASS (`internal/policy` `TestTask211RecoveryStateMatrix` fresh-coordinator subtest) | Host + Integration |
| 318 | M-04 recovery refuses ambiguous residual state | Exact project ip rule/route remain without an owned table; no applied/emergency record; call `Recover` | Recovery returns an error; no nft delete or routing mutation occurs | Host PASS (`internal/policy` `TestTask211RecoveryStateMatrix` unowned-residual subtest) | Host + Integration |
| 319 | M-04 recovery refuses foreign-owned table | VPN Manager table exists without a valid ownership marker; call `Recover` | Recovery returns an error; no removal occurs | Host PASS (`internal/policy` `TestTask211RecoveryStateMatrix` foreign-owned subtest) | Host + Integration |
| 320 | M-04 recovery retries after backend failure | Owned residual state; first `nft delete table` fails; second call succeeds | First call fails and leaves state for retry; second call succeeds and clears process-local state; no successful cleanup sub-operation is repeated incorrectly | Host PASS (`internal/policy` `TestTask211RecoveryRetriesAfterFailure`) | Host + Integration |
| 321 | M-04 ACL consistency for emergency recovery | Registry and actual ACL JSON | `vpnmanager.policy.remove` is `AccessAdmin`; all three ACL groups read `status`; only admin writes `remove`; no conflicting grant exists | Host PASS (`internal/ubus` `TestACLConsistencyForPolicyRemove`) | Host |

## Task M-05 regression scenarios (2026-12-26; D-56 connection-affinity policy application)

These scenarios implement the approved new-connection-only model. They do not reuse superseded IDs 267/272. Kernel-level checks run in isolated Linux network namespaces with synthetic clients/servers; host tests cover plan/ownership/transaction/API/UI wiring. Target rows remain NOT TESTED until an authorized AX3000T window; host/namespace evidence is not target verification. No router operation is authorized by these scenarios.

| ID | Scenario | Steps | Expected result | Evidence status |
|---|---|---|---|---|
| 322 | DIRECT → PROXY TCP and UDP affinity | Isolated namespace: apply DIRECT generation; establish persistent TCP and UDP DIRECT flows; switch policy to Capture (PROXY) with TCP selected and UDP allowlisted; send on old sockets and open new TCP/UDP flows. | Established DIRECT TCP/UDP continue DIRECT; new TCP/UDP use PROXY (TPROXY listener); no existing connection is terminated; no flush/Xray restart/reboot. | PASS — host/unit + WSL2 Linux namespace (`TestNamespaceAffinityDirectToProxyAndProxyToDirect`); AX3000T target NOT TESTED |
| 323 | PROXY → DIRECT TCP and UDP affinity | Isolated namespace: apply Capture with established PROXY TCP and allowlisted UDP flows; switch to DIRECT; continue old sockets and open new flows. | Established PROXY TCP/UDP continue through the retained PROXY path (or fail closed if listener absent); new TCP/UDP use DIRECT; existing class is not rewritten. | PASS — WSL2 Linux namespace (`TestNamespaceAffinityDirectToProxyAndProxyToDirect`); AX3000T target NOT TESTED |
| 324 | Device mode, proxy scope and UDP allowlist rule changes | Isolated namespace/host API: change `set_mode` AlwaysDirect↔Follow, proxy-client scope and UDP allowlist while flows exist; also inject policy apply failure. | Established flows retain class; new flows follow new rules; active policy reconciles synchronously; failed reconcile preserves previous policy and restores previous device mode; UDP allowlist change preserves existing DIRECT/PROXY flows and classifies new flows by new list. | PASS for Policy Manager device/proxy-scope/UDP rules (host `TestPolicyDeviceFeaturesReappliesAndRollsBackOnFailure`, `TestPolicyRuntimeSaveConfigReappliesUDPAllowlistAndRollsBack`; namespace `TestNamespaceAffinityDeviceChangesAndMultipleDevices`); routing-policy/profile Apply uses one controlled full Xray restart after candidate validation (revised D-56, Task 262; no Xray RoutingService hot rule reload); target NOT TESTED |
| 325 | BLOCK transitions and no implicit DIRECT | Isolated namespace: apply BLOCK with a selected client; establish/attempt TCP and allowlisted UDP flows; switch to Capture/DIRECT with new flows; keep an existing BLOCK flow and retry same tuple; existing DIRECT/PROXY flows present before BLOCK. | New blocked TCP/allowlisted UDP drop while BLOCK is applied; drop occurs in prerouting before conntrack confirmation, so blocked attempts have no confirmed saved entry and a same-tuple retry after leaving BLOCK is classified anew under the new policy (never implicit DIRECT); non-allowlisted UDP/AlwaysDirect remain DIRECT; existing DIRECT/PROXY retain their class; new flows after switch use the new policy. | PASS — WSL2 Linux namespace (`TestNamespaceAffinityBlockTransitions`); AX3000T target NOT TESTED |
| 326 | Multiple devices isolation | Isolated namespace with devices A and B (different MAC/IP); change A's mode/classification while established flows of A and B exist; open new flows for both. | Changing A does not alter B's established connection class; new flows of A and B follow their respective current policies; no cross-device conntrack metadata inheritance. | PASS — WSL2 Linux namespace (`TestNamespaceAffinityDeviceChangesAndMultipleDevices`); AX3000T target NOT TESTED |
| 327 | Transaction, failed apply and rollback | Host/isolated namespace: fail Stage nft check/apply before kernel change; fail post-apply verify/restore; inject failed rollback; inspect marks and packet paths. | Failed staging changes nothing; failed update restores previous verified generation and existing marks/classes; connections first classified during a failed window retain their class; failed rollback enters explicit emergency with no silent DIRECT; recovery preserves fail-closed/management-plane guarantees. | PARTIAL — host/backend rollback tests and namespace `TestNamespaceAffinityTransactionFailureAndRollback` pass for stage/apply failure and BLOCK fail-closed; older `TestNamespaceTPROXYListenerGatingStalePartialFailureAndRollback` covers rollback emergency, but live conntrack-mark inspection during a failed rollback was not performed; target NOT TESTED |
| 328 | Missing conntrack-mark support and foreign `ct mark` ownership | Host capability probe + namespace/backend preflight: report absent/unreadable conntrack-mark support; add a foreign nft rule matching or setting `ct mark`; attempt Stage/Apply. | Stage/Apply refuses before kernel change with explicit capability/mark-busy error; no project table/rules installed/overwritten; foreign rule/state preserved; no package/module installed. | PASS — host capability/foreign-ct-mark tests (`TestConntrackMarkProbeStates`, `TestStagePreflightCapabilityRefusals`, `TestStageResourceConflicts`, `TestRuleUsesCtMarkDetectsAllForms`) and WSL2 namespace foreign `ct mark` refusal (`TestNamespaceTPROXYForeignAndFW4Refusal`); missing-kernel-support injection is host-only; target NOT TESTED |
| 329 | NAT, related flows and untracked/invalid traffic | Isolated namespace: masquerade DIRECT/PROXY flows and change policy; use a conntrack helper related data flow (e.g. FTP) across a policy switch; mark a flow untracked with raw `notrack`; send invalid/untracked traffic across a policy change. | NAT preserves the class/mark for established flows; related flows are separate entries classified by current policy (no parent-class inheritance; FTP ALG test passed); untracked/invalid traffic has no stable class storage and is dropped fail-closed after universal exclusions (not forwarded DIRECT or proxied per packet); no crash/leak beyond documented behavior. | PASS — WSL2 Linux namespace (`TestNamespaceAffinityNATAndUntrackedTraffic`, `TestNamespaceAffinityRelatedFTPFlow`); other ALGs not individually tested; AX3000T target NOT TESTED |
| 330 | Repeated policy changes and no stale metadata | Isolated namespace: switch DIRECT→Capture→DIRECT→Capture multiple times with long-lived TCP/UDP flows from each generation and new flows after each commit; inspect conntrack marks/entries and responses. | Each old flow retains its original class; each new flow gets the class of its commit generation; no cross-connection stale/reused mark; fresh entry after expiry starts unclassified/new policy; no table/rule/route accumulation. | PASS — WSL2 Linux namespace (`TestNamespaceAffinityRepeatedChangesNoStaleInheritance`, `TestNamespaceAffinityDirectToProxyAndProxyToDirect`) and host repeated-generation test (`TestTask203RepeatedGenerationsDoNotAccumulateBypassRules`); AX3000T target NOT TESTED |
| 331 | Approved warning before confirmation | Host LuCI view/source tests: open Devices mode control and Overview enable/disable; cancel confirmation and accept it; inspect DOM/strings and API calls. | Exact revised D-56 English source and approved Russian localized warning shown before confirmation (policy changes may interrupt established connections because Apply restarts Xray; new connections after successful Apply use the new policy; current configuration stays active until the new configuration passes validation); cancel makes no `set_mode`/enable/disable call; accept proceeds; warning is not only a post-change notification. | PARTIAL — source check only: exact revised Russian warning and pre-call `window.confirm` guard exist in `devices.js` and `overview.js`; no LuCI/browser DOM execution or cancel/accept interaction was performed; target/browser NOT TESTED |
| 332 | Scope and forbidden mechanisms audit | Static/source/behavior audit of policy, daemon, API/UI and tests. | No CTA_ID compare-and-delete, tuple-only deletion, global conntrack flush, Xray RoutingService hot rule mutation or second runtime routing-rule owner, reboot, conntrack monitoring/polling/counters/dashboard/timeout tuning, new module/package dependency, IPv6 interception or DNS Manager; routing-policy/profile Apply uses the approved one controlled full Xray restart (revised D-56, Task 262) with no implicit DIRECT fallback; M05-Lab-01 prototype not integrated; no claim of conntrack-exhaustion prevention; main and protected untracked files preserved. | PASS — read-only self-audit (`git diff`, source grep, test review); independent reviewer agent was unavailable in this environment; no forbidden mechanism found; target NOT TESTED; no conntrack-exhaustion prevention claim |

## Task M-05-Correction regression scenarios (2026-12-26; C-01 desired/applied policy reconciliation)

These scenarios use deterministic fakes that model publication separately from returned errors and authoritative readback. They preserve D-56 semantics without changing decision D-56. IDs 322–332 are not reused. Target rows remain NOT TESTED; no router operation is authorized.

| ID | Scenario | Steps | Expected result | Evidence status |
|---|---|---|---|---|
| 333 | Device mode ambiguous publication and rollback | Simulate pre-publication error, post-publication error with changed persisted mode, persisted value different from caller value, Reapply failure with verified rollback, failed rollback, and readback failure. | Pre-publication error creates no generation; post-publication error reapplies actual readback and returns original error; caller value never applied; Reapply failure conditionally restores old mode, verifies persisted+applied, clears diagnostics; failed/readback failure exposes mismatch/recovery-required; no stale overwrite. | Host PASS (`TestC01DeviceModePersistenceAndReconciliation`), WSL2 focused/race PASS; target NOT TESTED |
| 334 | UDP allowlist ambiguous publication, guarded rollback and revision | Simulate pre/post-publication settings errors, transformed persisted value, Reapply failure with UDP-only rollback preserving unrelated newer settings, rollback failure/unconfirmed rollback, readback failure, concurrent newer UDP mutation. | Actual persisted UDP reconciled; original errors preserved; rollback uses current expected revision and restores only UDP; unrelated newer settings preserved; stale rollback refused; failed/unconfirmed rollback and readback failure leave recovery-required; idempotent/unchanged/inactive behaviors correct. | Host PASS (`TestC01ConfigPersistenceAndReconciliation`), WSL2 focused/race PASS; target NOT TESTED |
| 335 | Device deletion reconciliation and no record restoration | Delete Always DIRECT device with success, post-publication error, pre-publication error, Reapply failure, readback failure, concurrent mutation and non-policy device deletion. | Actual remaining device set read back and reconciled; ambiguous delete detected; failure visible in status/Health; deleted records are never restored; non-policy deletion skips Reapply; inactive policy bypasses reconciliation. | Host PASS (`TestC01DeviceDeleteReconciliation`), WSL2 focused/race PASS; target NOT TESTED |
| 336 | Concurrent policy mutations and stale rollback refusal | Shared narrow mutation lock across device mode and UDP settings; inject newer persisted mutation before rollback; race detector on affected packages. | Mutations serialize without deadlock; older operation cannot overwrite newer persisted UDP/device state; rollback refuses stale restore and exposes recovery-required. | Host PASS (`TestC01SharedMutationLockSerializesModeAndUDP`, concurrent cases), WSL2 race PASS (`internal/policy/api/devices/engine`, focused `cmd/vpnmand`); target NOT TESTED |
| 337 | Idempotent recovery without daemon restart | Leave active persisted desired state diverged from applied generation; repeat SetMode/SaveConfig with already-persisted value; recover success and verify diagnostics clear. | Repeated call reads actual persisted state, reapplies active policy, verifies synchronization and clears reconcile diagnostics without daemon restart/enable-disable/unrelated change; unchanged synchronized inputs skip generation; inactive policy remains inactive. | Host PASS (`TestC01*` idempotent subtests, `TestC01CoordinatorStatusTracksDesiredAndAppliedPolicy`), WSL2 focused/race PASS; target NOT TESTED |
| 338 | Policy status desired/applied representation and additive API | Inspect Coordinator.Status after Apply, desired-only change, backend drift/repair, unknown desired, recorded error and clear; invoke `vpnmanager.policy.status` and `vpnmanager.status`. | `desired_policy` canonical MACs/UDP, `applied_policy` from actual applied plan, synchronized/sync_state/recovery_required/reconcile_error accurate; backend mismatch distinct from desired/applied mismatch; sanitized error; existing fields/API remain compatible; no secrets/unrelated data. | Host PASS (`TestC01CoordinatorStatusTracksDesiredAndAppliedPolicy`, `TestC01CoordinatorStatusInactiveIsDistinct`, `TestC01PolicyStatusAdditiveFieldsAndHealth`), WSL2 focused/race PASS; target NOT TESTED |
| 339 | Health degradation, verified recovery and inactive distinction | Check Health for synchronized, mismatch, recovery_required, unknown sync, policy status error, cleared recovery and inactive normal policy. | Health not OK for recovery/mismatch/unknown/status read error; OK after verified recovery and for normal inactive policy; policy status stays read-only. | Host PASS (`TestC01PolicyStatusAdditiveFieldsAndHealth`, `TestC01CoordinatorStatus*`), WSL2 focused/race PASS; target NOT TESTED |
| 340 | D-56 regression preservation and compare-before-restore | Re-run existing conntrack-affinity/TCP/UDP/NAT/related/invalid/untracked/mark-preservation/rollback/namespace and repeated-generation tests; exercise `devices.Manager.SetModeIfCurrent` stale/missing/invalid cases. | D-56 semantics and mark bits/ownership unchanged; unrelated bits preserved; invalid/untracked fail-closed after exclusions; TPROXY/routing invariants intact; compare-before-restore refuses stale/missing modes. | Host PASS (`TestC01SetModeIfCurrentCompareBeforeRestore`, existing `internal/policy` suite); WSL2 full/race PASS with environment-dependent baseline failures documented in `analysis/m05-correction-c01-report.md`; target NOT TESTED |

## Task 214 Stage B closure verification note (2026-12-28; host/WSL2/ARM64 only; no router operations)

This note records completion-pass coverage without adding or reusing scenario IDs. Scenario statuses stay as recorded in their rows/reports; target-only rows stay NOT TESTED until an explicitly authorized AX3000T window.

- **Scenario 280 / REQ-222:** `TestTask214DomainStrategyStrictAndNoDNS` proves all three `domainStrategy` values compile into `routing.domainStrategy`, no top-level `dns` section is emitted, and empty/unknown values are rejected (Defect 3, compiler boundary). `TestTask214RoutingConditionMatrixOrderAndDefaults` covers the six current condition types, authored order, explicit catch-all and `global_proxy=false` DIRECT catch-all. Native sniff-failure, QUIC domain and live `IPIfNonMatch`/`IpOnDemand` behavior remain target-only.
- **Scenario 265/266 and management-plane exclusions:** `TestNamespaceTask214Exclusions` adds WSL2 namespace evidence that bridged LAN-to-LAN TCP/UDP is delivered directly with bridge netfilter disabled, and that router-originated TCP/UDP (the OUTPUT path used by Xray upstreams, Hysteria2 UDP/QUIC and Observatory probes) bypasses TPROXY even for proxied TCP and allowlisted UDP. Actual Hysteria2/QUIC and Observatory target no-loop tests remain NOT TESTED.
- **Scenarios 322–332 (D-56):** `TestNamespaceTask214UDPProxyRetainedOnAllowlistRemoval` adds WSL2 namespace evidence for an established UDP PROXY flow retaining PROXY after allowlist removal while a new UDP flow uses DIRECT. Target UDP PROXY retention and ModeBlock manual stop remain target-only; existing TCP target evidence in `analysis/225` §5 is reused for unchanged packet paths.
- **Scenarios 278/279/288 (D-39 normalized ordered model, AND across types, duplicate-group rejection, per-rule BLOCK):** still **UNSUPPORTED/NOT IMPLEMENTED** in the current legacy profile model (`direct`/`proxy` lists, single port only); not claimed as PASS. BLOCK remains verified at Policy Manager fail-closed level and via namespace tests as recorded.
- **Evidence:** full commands/results, assessment matrix, authorization record correction (corrected-build install/replacement NOT VERIFIED), lingering DIRECT conntrack affinity assessment and empty `assignments.json` assessment are in `analysis/225` §8. No commit/push or router operation occurred in this pass.

## Task 219 candidate configuration scenarios (2026-12-29; host/WSL2 + LuCI sandbox; no router operations)

This section adds verification coverage for the S-3 candidate configuration model without reusing older scenario IDs. Target (AX3000T/browser) rows stay **NOT TESTED** until an explicitly authorized window; Phase 6 Apply/Commit and browser-canary remain **BLOCKED** at the Task 218 P6 gate.

| No. | Scenario | Expected | Status |
|---|---|---|---|
| 341 | `config.set` with valid patch and current candidate revision | Only `settings.candidate.json` changes; confirmed `settings.json`, confirmed marker, runtime Xray, applied policy, last-good and intent unchanged; candidate revision changes; response reports candidate state | **PASS host/WSL2** (`internal/engine/candidate_test.go`, `internal/api/candidate_config_test.go`, `cmd/vpnmand/policy_integration_test.go`) |
| 342 | `config.set` with invalid patch, stale revision or concurrent writers | Invalid rejected without write; stale returns `VM_ERR_CONFLICT`; under concurrency exactly one of eight writers wins, seven conflict, final candidate matches winner | **PASS host/WSL2/race** (`internal/engine/candidate_test.go`, `internal/api/candidate_config_test.go`) |
| 343 | `config.get` with confirmed marker, missing marker, corrupt/mismatched marker, candidate missing and runtime states | Response separates candidate revision/state, confirmed state/revision and runtime `{process_running, application_state, applied_revision}`; no secrets; missing candidate does not write; markers never yield false `confirmed`; unresolved baselines show `unknown` | **PASS host/WSL2** (`internal/engine/candidate_test.go`, `internal/api/candidate_config_test.go`, `internal/config/candidate_test.go`) |
| 344 | `config.discard` with confirmed baseline and current candidate revision | Candidate restored to canonical confirmed settings; if already equal no write; confirmed/runtime/policy/last-good/rollback/intent unchanged | **PASS host/WSL2** (`internal/engine/candidate_test.go`, `internal/api/candidate_config_test.go`) |
| 345 | `config.discard` with stale revision, failed read/write, corrupt marker or no confirmed baseline | Stale or no confirmed baseline returns `VM_ERR_CONFLICT` without deleting or changing candidate; failed read fails without touching data; post-publication failure reports storage error and visible outcome; never changes runtime/policy/intent | **PASS host/WSL2 (Task 220 corrected)** (`internal/engine/candidate_test.go`, `internal/api/candidate_config_test.go`); simulated I/O failure, no real router fault injection |
| 346 | Historical Task 218/220 direct ubus/CLI `config.apply` refusal test (**SUPERSEDED by Task 223/224 unified Apply**): original wording — stale revision returns `VM_ERR_CONFLICT` before P6 rejection; valid revision returns `P6_BROWSER_CANARY_REQUIRED`; malformed/missing returns `VM_ERR_INVALID_ARGUMENT`; candidate preserved; no promotion, no confirmed marker | Historical only; current behavior is unified Core-serialized P0–P8 Apply (tests 365–374); `P6_BROWSER_CANARY_REQUIRED` is removed and never returned | **SUPERSEDED (Task 223)**; historical Task 220 pass record preserved |
| 347 | First install, existing-settings migration, legacy `config.json` migration, interrupted migration retry, existing candidate preservation, restart | Bootstrap creates candidate from confirmed/working settings only when absent via atomic no-overwrite write; mode `0600`; rerun/restart idempotent; existing (valid or corrupt) candidate never overwritten; no confirmed marker invented; candidate remains readable across restart | **PASS host/WSL2** (`internal/bootstrap/candidate_test.go`, `internal/engine/candidate_test.go`) |
| 348 | Corrupt/unsupported/oversized candidate or confirmed marker | Strict parse rejects unknown fields, wrong schema and >1 MiB candidate; corrupt candidate is surfaced without overwriting or resetting; corrupt/unsupported/mismatched marker yields `confirmed_state=unknown`; unaffected candidate/confirmed documents remain readable | **PASS host/WSL2** (`internal/config/candidate_test.go`, `internal/bootstrap/candidate_test.go`, `internal/engine/candidate_test.go`) |
| 349 | Candidate write/discard side-effect isolation | Confirmed document revision/content, runtime Xray state, Policy Manager calls, last-good and enable/disable intent remain byte/state-identical; no new daemon/controller/service; D-56/D-16/D-22/D-23/D-26/D-54 semantics preserved | **PASS host/WSL2** (`internal/engine/candidate_test.go`, `cmd/vpnmand/policy_integration_test.go`, existing policy/engine suites) |
| 350 | LuCI candidate/confirmed/runtime display, Discard and disabled Apply | UI shows candidate revision/state, confirmed revision/state and runtime separately; missing baseline shows warning and Discard disabled; Task 223 unified Apply waits for terminal Commit and discloses `READY_LOCAL`; Task 224 disabled-Intent Apply refuses deterministically with `VM_ERR_INVALID_STATE` before side effects and is presented honestly; no false applied/confirmed claim; existing status/selection/flow-offload behavior preserved; ACL get=read, set/apply/discard/validate=control-only and recover=admin-only | **PASS LuCI sandbox + ACL tests** (`tools/luci/check-config-candidate.js`, existing `tools/luci/check-*.js`, `internal/ubus/acl_consistency_test.go`); real AX3000T browser/ubus target **NOT TESTED** |
| 351 | `config.get` with confirmed baseline and modified/unchanged candidate | `config_state` equals `candidate_state` exactly (`modified`/`unchanged`/`unknown`); confirmed and runtime/application fields remain independent and truthful | **PASS host/WSL2 (Task 220)** (`internal/engine/candidate_test.go`, `internal/api/candidate_config_test.go`) |
| 352 | User-editable writers: strategy, override, subscription manual-selection reconciliation, auto-update policy | Each writer changes only the candidate through the shared candidate owner; confirmed `settings.json` byte/content, runtime Xray, policy input, crontab and intent are unchanged; candidate edits remain pending and are not applied by Enable or Start | **PASS host/WSL2 (Task 220)** (`internal/engine/engine_test.go`, `internal/subscriptions/*_test.go`) |
| 353 | Strict confirmed marker and candidate documents with missing fields, unknown fields, second JSON value and trailing bytes | All are rejected with `VM_ERR_VALIDATION`; whitespace after a single valid marker value is accepted; marker/candidate remain unmodified | **PASS host/WSL2 (Task 220)** (`internal/config/candidate_test.go`) |
| 354 | Concurrent candidate writers and repeated race run | Competing writers each propose a unique canonical change; exactly one succeeds and all others get `VM_ERR_CONFLICT`; repeated `-race -count=20` runs are deterministic; no lost update | **PASS host/WSL2 race (Task 220)** (`internal/engine/candidate_test.go`) |
| 355 | Selected already-configured VPN server as P6 verification target without server modification | Design re-evaluation confirms the existing profile lacks authoritative expected-egress metadata and trial-correlated server attestation; no P6 PASS evidence can be produced without a new server-side capability/owner decision; no Transaction Manager added | **BLOCKED design gate (Task 220)**; no router/server operation, no fabricated evidence |
| 356 | Two independent OS processes (separate `CandidateStore` instances, same persistent root) change `Strategy` and subscription-style `ManualServerID`, in both orderings and with contention | Both changes survive; a stale strategy save returns `VM_ERR_CONFLICT` and a fresh-revision retry preserves both; no silent lost update; killing a lock-holding process releases the OS lock for the next writer | **PASS (Task 221, WSL2 Linux)** (`internal/config/candidate_lock_unix_test.go`: `TestCandidateStoreCrossProcessOrdering`, `TestCandidateStoreCrossProcessContention`, `TestCandidateLockReleasedOnProcessDeath`); Windows host skips Unix `flock` tests |
| 357 | Subscription reconciliation, auto-update policy and engine/API candidate writers share the candidate lock; subscription download starts while another process holds the candidate lock; lock path failure | Subscription writer and API/engine writers wait for the same per-root OS lock; network fetch runs without the candidate lock; candidate reconciliation blocks until release; every writer reports explicit `VM_ERR_STORAGE`/`VM_ERR_FORBIDDEN` on lock failure and changes nothing | **PASS (Task 221, WSL2 Linux/host applicable)** (`internal/subscriptions/candidate_lock_unix_test.go`, `internal/subscriptions/candidate_lock_test.go`, `internal/engine/candidate_test.go`, `internal/config/candidate_store_test.go`, `internal/bootstrap/candidate_test.go`) |
| 358 | `Enable` and `Disable` runtime intent writes between confirmed-marker creation and candidate read/discard | Runtime intent persists in `settings.json`; candidate revision is unchanged; a valid confirmed marker remains valid; an `unchanged` candidate stays `unchanged` and a `modified` candidate stays `modified`; marker bytes and confirmed state stay truthful | **PASS (Task 221, host/WSL2)** (`internal/engine/candidate_test.go`: `TestEnableDisableDoNotChangeCandidateRevisionOrConfirmedMarker`) |
| 359 | Stale `Intent` in legacy candidate file; candidate save/discard with a different `Intent`; candidate-versus-confirmed comparison | Effective candidate and API view use current confirmed runtime intent; stale candidate `Intent` never changes revision/state/runtime; candidate save and discard write the current confirmed intent; candidate and confirmed revisions use the editable-settings projection excluding `Intent`; general full-document revision still includes `Intent` | **PASS (Task 221, host/WSL2)** (`internal/config/config_test.go`, `internal/config/candidate_store_test.go`, `internal/engine/candidate_test.go`: `TestStaleCandidateIntentCannotOverrideRuntimeIntent`) |
| 360 | Candidate lock file metadata, stable inode and bootstrap initialization under lock failure | Lock file is a regular `0600` file inside the `0700` root, distinct from candidate data and not replaced by candidate publication; bootstrap initialization acquires the same lock and fails explicitly without creating a candidate when the lock path is unavailable | **PASS (Task 221, WSL2 Linux)** (`internal/config/candidate_lock_unix_test.go`: `TestCandidateStoreLockFileMetadata`; `internal/bootstrap/candidate_test.go`, `internal/config/candidate_store_test.go`); Windows host skips Unix lock failure assertions |
| 361 | Scheduled auto-update command propagation and shell/crontab quoting for a custom persistent root containing spaces, quotes, backslashes, shell metacharacters, `%` and `#` | Generated crontab line passes the exact `-config`, `-lock-dir` and `-log-dir`; POSIX-shell execution returns byte-exact arguments; no raw `%`/`#` in the command; line breaks and relative paths are refused explicitly | **PASS (Task 222, host/WSL2)** (`internal/subscriptions/cron_test.go`, `internal/subscriptions/cron_unix_test.go`) |
| 362 | Real one-shot `-autoupdate` subprocess started from the generated crontab line with a non-default persistent root, plus an unusable configured root | Scheduled process reads and updates only the configured root, updates the subscription set and reconciles the pinned candidate under the same candidate-lock inode; an unusable configured root exits non-zero with no default-root fallback | **PASS (Task 222, host/WSL2)** (`cmd/vpnmand/scheduled_integration_test.go`); Windows host skips the inode assertion |
| 363 | P6 trusted browser identity and authoritative expected-egress source inspection (OpenWrt 25.12.6 uhttpd/rpcd/ubus, profiles, Observatory, Xray logs) | No trusted browser LAN IP/MAC reaches `vpnmand` (uhttpd/rpcd/ubus pass only the SID); no authoritative expected-egress/trial-correlated evidence exists; three candidate mechanisms rejected; P6 remains **BLOCKED** | **BLOCKED design gate (Task 222)** with exact source evidence; no router operation |
| 364 | Loopback P6 prototype nonce/evidence lifecycle (historical; superseded by Task 223 S-2 revision) | Removed; browser-canary contract superseded | **SUPERSEDED (Task 223)**; obsolete test-only prototype deleted |
| 365 | Production P0–P8 Apply: initial activation P2 SKIPPED, P6 READY_LOCAL, durable Commit, idempotency, stale revision, candidate race, P2/P3/P4/P5/P6 failure matrix, commit storage failures, rollback success/failure degradation | `go test ./internal/txn` | **PASS (Task 223, host/WSL2)** (`internal/txn/manager_test.go`) |
| 366 | Crash/fault injection at journal/snapshot/marker/commit boundaries and real process termination | Subprocess `os.Exit` at `after_snapshot_write`, `before_marker_write`, `after_commit`; restart recovery resolves previous/committed state deterministically; no fabricated marker; legacy/invalid marker rejected | **PASS (Task 223, host/WSL2)** (`TestCrash...`, `TestRecovery...`, `TestInvalidPreviousConfirmedBaseline...`) |
| 367 | S-5 one automatic recovery attempt per daemon start, failed recovery diagnostics, explicit retry, new daemon start retry, marker with missing/corrupt snapshot rejection, management plane available | Repeated `Start` does not retry; failed attempt leaves journal `recovery_failed`; explicit `Recover` retries; new Manager retries | **PASS (Task 223, host/WSL2)** (`TestRecoveryAtMostOncePerDaemonStartAndExplicitRetry`, `TestRecoveryReconcileFailureDegradedAndExplicitRetry`, `TestRecoveryRejectsMarkerWithMissingOrCorruptSnapshot`) |
| 368 | API/UI unified Apply and diagnostics, READY_LOCAL local-only disclosure, no canary refusal, LuCI waits for Commit | `internal/api` tests; `node --check`, `check-config-candidate.js`, `check-rpc-contract.js`, `check-ui-hygiene.js` | **PASS (host/sandbox)**; real browser/router target **NOT TESTED** |
| 369 | Existing regression suites, `go vet`, race tests (WSL2), ARM64 cross-build, OpenWrt SDK package build | See `analysis/232-phase6-task223-transaction-manager.md` for exact commands/results | **PASS (offline builds/tests)**; physical router/hardware **NOT TESTED** |
| 370 | Task 224 M-01 runtime Intent preservation: enabled Apply, disabled-Intent refusal before side effects, stale candidate Intent, Commit failure/rollback preservation, API never forcing `SetIntent(true)` | `internal/txn/manager_test.go`; `internal/api/candidate_config_test.go` (`TestApplyPreservesRuntimeIntent...`, `TestApplyRefusesDisabled...`, `TestApplyCommitFailure...`, `TestConfigApplyNeverForcesRuntimeIntentEnabled`) | **PASS (Task 224, host/WSL2)** |
| 371 | Task 224 M-02 authoritative recovery inputs: disable-after-Commit, Always-DIRECT-after-Commit, UDP allowlist change, mismatch/unknown fail-closed | `internal/txn/manager_test.go` (`TestRecoveryUsesAuthoritativeRuntimeIntentAfterDisable`, `TestRecoveryUsesAuthoritativeDevicePolicy...`, `TestRecoveryUsesAuthoritativeUDPAllowlistChange`, `TestRecoveryFailsClosedOn...`) | **PASS (Task 224, host/WSL2)** |
| 372 | Task 224 M-03 fail-closed startup gate: Core+Transaction Manager composition, daemon ubus diagnostic availability, `intent=enabled` blocked, journal/attempt preserved, explicit `config.recover` → `RetryStart` → `ReconcileRuntime` | `internal/txn/core_integration_test.go`; `cmd/vpnmand/task204_test.go` (`TestTask224RecoveryGate...`); `internal/api/candidate_config_test.go` | **PASS (Task 224, host/WSL2)**; target **NOT TESTED** |
| 373 | Task 224 M-04 policy serialization: atomic BeginTransaction lease, refused competing mutation between P0/P3, device/UDP/Enable/Disable/Recover boundary, rollback/commit/failed-rollback/cancellation guard release, shared device/UDP lock | `internal/policy/transaction_test.go`; `internal/txn/manager_test.go`; `cmd/vpnmand/policy_integration_test.go`; `cmd/vpnmand/policy_c01_test.go` | **PASS (Task 224, host/WSL2, race)** |
| 374 | Task 224 offline safety matrix, ARM64/SDK APK artifact checks, target-test plan (planned vs executed; Task 214 PC Internet incident disclosure) | `analysis/233-phase6-task224-task223-audit-corrections.md` | **PASS (offline)**; physical router and Samsung/household traffic **NOT TESTED** |
| 375 | Task 224 corrective M-03 post-start reconciliation failure and same-daemon recovery: readiness gate before finalization, component ownership/protective policy retained, journal diagnostics, diagnostic API available, no duplicate start, explicit recovery failure/success, repeated Recover, S-5, clean shutdown | `internal/core/core_startup_gate_test.go`; `cmd/vpnmand/task224_recovery_lifecycle_test.go` (`TestTask224PostStartReconcileFailureRecoversInSameDaemon`) | **PASS (Task 224 correction, host/WSL2)**; target **NOT TESTED** |
| 376 | Task 224 corrective M-03 Core finalizer panic/Stop-failure ownership, readiness ordering and canceled retry | `internal/core/core_startup_gate_test.go` | **PASS (Task 224 correction, host/WSL2)** |
| 377 | Task 224 corrective M-06 mandatory per-scenario Always DIRECT target-test preflight for every non-Samsung device, authoritative re-read/redacted recording, abort conditions, repeated before each scenario | `AGENTS.md` §5; `analysis/233-phase6-task224-task223-audit-corrections.md` §13.6/§18.6 | **DOCUMENTED (Task 224 correction)**; target **NOT TESTED** |
| 378 | Task 226 Test Build no-autostart lifecycle: clean install leaves no `/etc/rc.d` link and never calls init `start`/`enable`; repeated install/update preserves disabled autostart and does not start the service; simulated reboot remains stopped; explicit test start remains possible | `tools/test-lifecycle.sh` scenarios; `tools/test-install.sh` | **PASS (Task 226, isolated host/WSL2)**; target **NOT TESTED** |
| 379 | Task 226 ownership-aware rc.d: pre-existing matching but unowned `/etc/rc.d` symlink causes safe refusal and remains untouched on install and removal; remover never deletes unowned symlink | `tools/test-lifecycle.sh` scenario 15; `tools/lib/common.sh` | **PASS (Task 226, isolated host/WSL2)**; target **NOT TESTED** |
| 380 | Task 226 Policy Manager residual safety: successful stop/remove leaves no owned nftables table/chain, fwmark rule, `ip rule` or route table; residual policy causes fail-closed refusal without broad cleanup and retains recoverable manifest | `tools/test-lifecycle.sh` scenario 16; `tools/test-remove.sh` | **PASS (Task 226, isolated host/WSL2)**; target **NOT TESTED** |
| 381 | Task 226 firewall include safety: include removal plus native firewall4 reload removes only owned admission effect; failed reload refuses completion with partial-remove and safe retry; unrelated firewall state preserved | `tools/test-lifecycle.sh` scenario 17; `tools/test-remove.sh`; `tools/lib/common.sh` | **PASS (Task 226, isolated host/WSL2)**; target **NOT TESTED** |
| 382 | Task 226 I-1 active-VPN Apply: managed Xray already serving validated candidate is reused with no second start; changed candidate performs controlled Stop/Start; P5 failure restores previous engine/policy and last-good snapshot; all Apply entry points use P0–P8 | `cmd/vpnmand/task226_test.go`; `internal/txn/*`; `internal/api/*` | **PASS (Task 226, host/WSL2)**; target **NOT TESTED** |
| 383 | Task 226 I-2 explicit recovery after partial production component startup: retained fallback ownership, no duplicate fallback/Xray start, `vpnmanager.config.recover` resumes same daemon lifetime, failed recovery stays degraded, repeated recovery idempotent, readiness only after finalization, API diagnostics available | `cmd/vpnmand/task226_test.go`; `internal/core/task226_test.go`; `cmd/vpnmand/task224_recovery_lifecycle_test.go` | **PASS (Task 226, host/WSL2)**; target **NOT TESTED** |
| 384 | Task 226 I-3 Xray singleton lock race: child helper does not inherit lock fd; immediate Stop→Start with `intent=enabled` works with delayed child exit/lock release; held lock with live process blocks Start; stale lock file alone is not held-lock proof; Stop verifies kernel lock release; init stop waits bounded for process/lock release; no fixed sleep/retry/lock deletion | `internal/xray/task226_test.go`; `files/init.d/vpnmanager`; `tools/test-lifecycle.sh` scenarios 3–5 | **PASS (Task 226, host/WSL2, race)**; target **NOT TESTED** |
| 385 | Task 226 official APK vs non-APK Test Build separation and version progression: no Test Build APK generated, Test Build ID does not change official package release, official APK hooks unchanged | `tools/build-test.sh`; `packaging/vpnmanager/Makefile` untouched | **PASS (Task 226, host/WSL2 build)**; target **NOT TESTED** |
| 386 | Task 227 tri-state diagnostics for owned dynamic policy resources: nft `inet vpnmanager` table, owned IPv4 policy rule and route table 1000 each return PRESENT on valid match, ABSENT on successful validated absence, UNKNOWN on command failure, malformed output or missing `nft`/`ip`; UNKNOWN is never treated as ABSENT | `tools/lib/common.sh`; `tools/test-lifecycle.sh` scenario 18 command stubs | **PASS (Task 227, isolated host/WSL2)**; target **NOT TESTED** |
| 387 | Task 227 fw4 admission rule tri-state: PRESENT, ABSENT, failed listing and malformed listing; firewall reload success followed by failed inspection is UNKNOWN; reload failure is distinct refusal | `tools/lib/common.sh`; `tools/test-lifecycle.sh` scenario 17 and 18 | **PASS (Task 227, isolated host/WSL2)**; target **NOT TESTED** |
| 388 | Task 227 installer refusal: PRESENT or UNKNOWN dynamic policy resource or fw4 admission rule refuses before manifest/payload changes; clean/foreign-only listings proceed; retry succeeds after diagnostics restored | `tools/test-install.sh`; `tools/test-lifecycle.sh` scenario 18 | **PASS (Task 227, isolated host/WSL2)**; target **NOT TESTED** |
| 389 | Task 227 remover refusal/recovery: UNKNOWN or reload failure yields non-zero result, no false success report, preserved valid manifest and ownership data, recoverable `partial-remove` where cleanup began, retry completes after diagnostics restored; clean removal remains idempotent | `tools/test-remove.sh`; `tools/test-lifecycle.sh` scenario 17 and 18 | **PASS (Task 227, isolated host/WSL2)**; target **NOT TESTED** |
| 390 | Task 227 ownership preservation: foreign nft tables/rules visible in listings do not count as owned; unowned `/etc/rc.d` symlink remains refused/preserved; no foreign resource deleted | `tools/test-lifecycle.sh` scenarios 15 and 18; `tools/lib/common.sh` | **PASS (Task 227, isolated host/WSL2)**; target **NOT TESTED** |
| 391 | Task 227 scope preservation: D-59 non-APK Test Build unchanged, D-60 autostart disabled unchanged, official package hooks unchanged, Go sources unchanged | `git diff`; lifecycle autostart scenarios; Task 226 Go/ARM64 evidence reused | **PASS (Task 227, host/WSL2/documentation)**; target **NOT TESTED** |
| 392 | Task 228 missing-manifest removal with absent roots and no manifest: PRESENT or UNKNOWN in nft table, fw4 admission, IPv4 rule or route table, missing tool or owned include presence refuses non-zero with no clean success, no crontab mutation and no foreign deletion | `tools/test-remove.sh`; `tools/test-lifecycle.sh` section 19 | **PASS (Task 228, isolated host/WSL2)**; target **NOT TESTED** |
| 393 | Task 228 missing-manifest removal after diagnostics pass: dry-run makes no change; clean removal removes only the marked owned crontab line and preserves unrelated entries | `tools/test-lifecycle.sh` section 19 | **PASS (Task 228, isolated host/WSL2)**; target **NOT TESTED** |
| 394 | Task 228 idempotent install with matching manifest and payload: PRESENT, UNKNOWN, malformed, truncated, missing tool or unbalanced fw4 output refuses exit 8 without crontab/manifest/payload change or success report; retry repairs rotation entry | `tools/test-install.sh`; `tools/test-lifecycle.sh` section 20 | **PASS (Task 228, isolated host/WSL2)**; target **NOT TESTED** |
| 395 | Task 228 strict nft table validation: truncated or overflow listing returns UNKNOWN; valid complete listing without owned table is ABSENT; owned table is PRESENT | `tools/lib/common.sh`; `tools/test-lifecycle.sh` sections 19–21 | **PASS (Task 228, isolated host/WSL2)**; target **NOT TESTED** |
| 396 | Task 228 strict IPv4 rule validation: every rule line must be complete in emitted grammar; malformed or truncated line outside table 1000 returns UNKNOWN; valid complex foreign rule is ABSENT | `tools/lib/common.sh`; `tools/test-lifecycle.sh` sections 19–21 | **PASS (Task 228, isolated host/WSL2)**; target **NOT TESTED** |
| 397 | Task 228 strict route validation: `ip -4 route show table all` complete dump validated; table 1000 entry is PRESENT; valid dump without it is ABSENT; truncated line or unknown field returns UNKNOWN; foreign routes preserved | `tools/lib/common.sh`; `tools/test-lifecycle.sh` sections 19–21 | **PASS (Task 228, isolated host/WSL2)**; target **NOT TESTED** |
| 398 | Task 228 strict fw4 chain validation: complete balanced `inet fw4`/`input` structure required; truncated or unbalanced output returns UNKNOWN; valid braced foreign rule is ABSENT; owned exact admission comment is PRESENT | `tools/lib/common.sh`; `tools/test-lifecycle.sh` sections 19–21 | **PASS (Task 228, isolated host/WSL2)**; target **NOT TESTED** |
| 399 | Task 228 aggregate/recovery/scope: UNKNOWN and PRESENT never collapse to ABSENT; pre-deletion and post-reload states remain recoverable; D-58/D-59/D-60 and foreign-resource safety preserved; no router or APK operation | `tools/test-lifecycle.sh` sections 18–21; `git diff` | **PASS (Task 228, host/WSL2/documentation)**; target **NOT TESTED** |
| 400 | Task 229 fw4 JSON validation (M-03.1): complete `nft -j list chain inet fw4 input` JSON and schema required; malformed JSON, bad escapes, malformed nested value, unknown statement, duplicate key, wrong object order and trailing data return UNKNOWN and are refused on install and no-manifest removal; exact rule-level comment is PRESENT; complete valid chain without owned rule is ABSENT; marker in unrelated log string or chain comment is not a match | `tools/lib/common.sh` `fw4_admission_loaded`; `tools/test-lifecycle.sh` section 22 | **PASS (Task 229, isolated host/WSL2)**; target **NOT TESTED** |
| 401 | Task 229 fw4 valid foreign output: complete valid JSON with foreign set/log statements and comments is ABSENT and does not block install/remove; no foreign data is altered | `tools/lib/common.sh`; `tools/test-lifecycle.sh` section 22 | **PASS (Task 229, isolated host/WSL2)**; target **NOT TESTED** |
| 402 | Task 229 typed IPv4 rule validation (M-03.2): invalid tos, mark, address/CIDR, port, protocol or field order outside table 1000 returns UNKNOWN and is refused on install and no-manifest removal; valid complex foreign rule with selectors, actions and trailing fields is ABSENT | `tools/lib/common.sh` `ip_rule_table_state`; `tools/test-lifecycle.sh` section 23 | **PASS (Task 229, isolated host/WSL2)**; target **NOT TESTED** |
| 403 | Task 229 typed IPv4 route validation (M-03.2): invalid priority metric, mtu, address, prefix, scope, protocol, preference, mark, via, hoplimit, nexthop weight, field order and numeric overflow return UNKNOWN; valid complex foreign route, multipath nexthops and local route are ABSENT | `tools/lib/common.sh` `ip_route_table_state`; `tools/test-lifecycle.sh` section 23 | **PASS (Task 229, isolated host/WSL2)**; target **NOT TESTED** |
| 404 | Task 229 no-manifest process/PID/lock refusal (M-04): pidof present/missing/error, active/orphan hooks, unavailable/ambiguous `/proc`, missing/unknown/held/symlink/directory lock, and symlink/directory/empty/zero/leading-zero/non-numeric/overflow/live PID all refuse exit 5 before crontab change or clean report, with no false success, unchanged crontab/roots/sentinel, no service stop, and preserved PID/lock files; dry-run refuses identically without mutation | `tools/lib/common.sh` `process_state_check`, `pidfile_state_check`, `lock_is_free`, `proc_inspection_ok`, `process_lookup_present`; `tools/test-lifecycle.sh` section 24 | **PASS (Task 229, isolated host/WSL2)**; target **NOT TESTED** |
| 405 | Task 229 no-manifest clean/stale path: dead stale PID does not block clean removal and is preserved, not adopted; confirmed clean `--all` removes only the exact owned cron line and preserves unrelated entries; marker-in-string, chain-comment and foreign-set fw4 cases cleanly remove | `tools/test-remove.sh`; `tools/test-lifecycle.sh` sections 22 and 24 | **PASS (Task 229, isolated host/WSL2)**; target **NOT TESTED** |
| 406 | Task 230 native JSON policy inspection: valid present/absent states for `inet vpnmanager` table, exact `vpnmanager:tproxy-input` fw4 rule comment, IPv4 rule table 1000 and IPv4 route table 1000; valid foreign entries with unrelated fields are not rejected; malformed JSON, wrong root/nftables shape, command failure, missing `nft`/`ip` or missing `jsonfilter` return UNKNOWN and fail closed on install and removal | `tools/lib/common.sh` JSON helpers; `tools/test-lifecycle.sh` section 18 | **PASS (Task 230, isolated host/WSL2)**; target **NOT TESTED** |
| 407 | Task 230 missing-manifest ordinary removal refuses (6) without changes; missing-manifest `--all` without confirmation refuses (7); dry-run performs read-only planning/checks with no mutation | `tools/test-remove.sh`; `tools/test-lifecycle.sh` sections 18–19 | **PASS (Task 230, isolated host/WSL2)**; target **NOT TESTED** |
| 408 | Task 230 missing/unusable-manifest `--all` cleans only the six fixed managed roots and allowlisted payload; foreign/outside files and unrelated crontab preserved; exact owned cron line removed; repeated cleanup is an idempotent no-op (0); manifest directory removed last | `tools/test-remove.sh` `remove_all_without_valid_manifest`, `plan_missing_manifest_payload`, `scan_managed_root`; `tools/test-lifecycle.sh` section 19 | **PASS (Task 230, isolated host/WSL2)**; target **NOT TESTED** |
| 409 | Task 230 ownership and filesystem safety in missing-manifest `--all`: APK-owned payload or root entry, unreadable/non-root owner, payload/root/parent symlink, and unexpected fifo/socket/device types refuse (4) before deletion; symlinks are unlinked, never followed | `tools/test-remove.sh`; `tools/lib/common.sh` `remove_tree` pre-scan; `tools/test-lifecycle.sh` section 19 | **PASS (Task 230, isolated host/WSL2)**; target **NOT TESTED** |
| 410 | Task 230 firewall reload failure with unusable manifest retains the manifest and owned state; admission present without include is refused before data deletion unless retry state is clean; successful retry verifies exact admission absence and removes manifest last | `tools/test-remove.sh`; `tools/test-lifecycle.sh` section 19 | **PASS (Task 230, isolated host/WSL2)**; target **NOT TESTED** |
| 411 | Task 230 unified process/PID/lock safety (`all` and pre-stop `xray`) blocks active/orphan/ambiguous processes, missing/ambiguous `/proc`/pidof/flock, held/unknown/symlink lock and malformed/live/ambiguous PID with exit 5 before mutation; never stops, kills, adopts or unlinks; files preserved; dry-run refuses identically | `tools/lib/common.sh` `process_safety_check`; `tools/test-lifecycle.sh` sections 19 and 24 | **PASS (Task 230, isolated host/WSL2)**; target **NOT TESTED** |
| 412 | Task 230 idempotent install diagnostics and preservation: already-installed/same-build install with policy PRESENT/UNKNOWN refuses before crontab/manifest/payload change and repairs on clean retry; autostart remains disabled and service not started; D-58/D-59/D-60 and official APK lifecycle unchanged | `tools/test-install.sh` (unchanged flow using shared helpers); `tools/test-lifecycle.sh` section 20; `tools/test-build-guard.sh` | **PASS (Task 230, isolated host/WSL2)**; target **NOT TESTED**; Task 230/Phase 6 **NOT ACCEPTED** |
| 413 | Task 230-R1 mount-point refusal (M-230-01): managed root itself, nested descendant and bind-mount entry in `/proc/self/mountinfo` refuse exit 4 before any deletion; data, payload, manifest and crontab unchanged; fixture mount table decodes escaped paths | `tools/lib/common.sh` `tree_mount_state`; `tools/test-remove.sh` `mount_tree_guard`/`scan_managed_root`; `tools/test-lifecycle.sh` section 19b | **PASS (Task 230-R1, isolated host/WSL2)**; target **NOT TESTED** |
| 414 | Task 230-R1 mount-table inspection failure: unavailable or malformed mount table refuses exit 4 before mutation with all state preserved; manifest directory mount is rejected on ordinary removal preflight | `tools/lib/common.sh`, `tools/test-remove.sh`; `tools/test-lifecycle.sh` section 19b | **PASS (Task 230-R1, isolated host/WSL2)**; target **NOT TESTED** |
| 415 | Task 230-R1 real bind mount: in an unprivileged user+mount namespace where available, a real bind mount under the cleanup tree makes `remove_tree` return 8 before deleting ordinary root files or bind source content; unsupported environment is classified BLOCKED, not PASS | `tools/lib/common.sh` `remove_tree`; `tools/test-lifecycle.sh` section 19b | **PASS (Task 230-R1, WSL2 user namespace)**; target **NOT TESTED** |
| 416 | Task 230-R1 nested JSON structure validation (M-230-02): malformed non-object array entries, malformed nested objects, wrong required-field types, missing required fields and malformed fw4 expr/rule/chain/comment return UNKNOWN and refuse on install, idempotent install and removal; malformed/truncated JSON and command/parser/missing-tool failures remain UNKNOWN | `tools/lib/common.sh` `json_type_count` and policy helpers; `tools/test-lifecycle.sh` sections 18, 19, 20 | **PASS (Task 230-R1, isolated host/WSL2)**; target **NOT TESTED** |
| 417 | Task 230-R1 valid foreign JSON classification: valid PRESENT/ABSENT fixtures and valid foreign nft/fw4/IPv4 rule/IPv4 route entries with unrelated extra fields remain accepted; exact fw4 rule comment ownership unchanged | `tools/lib/common.sh`; `tools/test-lifecycle.sh` sections 18–19 | **PASS (Task 230-R1, isolated host/WSL2)**; target **NOT TESTED** |
| 418 | Task 230-R1 manifest-last order (M-230-03): injected owned-cron cleanup failure on missing/unusable-manifest `--all` returns 8, preserves the unusable manifest and crontab content; retry removes owned cron and manifest last, preserves unrelated cron and completes cleanup | `tools/test-remove.sh`; `tools/lib/common.sh` test-only cron failure hook; `tools/test-lifecycle.sh` section 19b | **PASS (Task 230-R1, isolated host/WSL2)**; target **NOT TESTED** |
| 419 | Task 230-R1 regression preservation: ordinary removal valid-manifest contract, missing/unusable-manifest `--all` allowlist/ownership/confirmation/dry-run behavior, firewall reload retry, process/PID/lock refusals, autostart-disabled install and idempotent repeat cleanup remain passing; Task 230 architecture preserved | `tools/test-lifecycle.sh` full suite; supporting shell suites | **PASS (Task 230-R1, isolated host/WSL2)**; target **NOT TESTED**; Task 230/230-R1/Phase 6 **NOT ACCEPTED** |


## Task 266 generated-Xray-config Preview verification criterion (2027-01-02)

This note records the verification criterion that replaces the Task 258 §7.3 blocker without creating a new requirement or scenario ID. The criterion is satisfied only when all three parts are evidenced: (1) the Builder exposes a distinct non-activating generated-Xray-configuration Preview for current unsaved contents; (2) host tests prove compiler-path equivalence with Apply, exact unredacted bytes passed to pinned Xray v26.11.9 validation, redaction only in returned output, distinct failure causes and no Save/Apply/transaction/Xray-lifecycle/Policy mutation; and (3) real Google Chrome against the newly installed router Test Build verifies unsaved preview, redacted display, pinned validation result, invalid-input preservation, no Save/Apply and unchanged saved/runtime state.

Evidence status: implementation and host/pinned-host-Xray verification PASS (`analysis/266-routing-profile-builder-xray-preview-report.md`). Real Chrome verification on the new Test Build is NOT TESTED: ordinary Test Build replacement was aborted at preflight because the owned `vpnmanager:tproxy-input` firewall4 admission rule is loaded and the designated `tools/test-remove.sh --dry-run` refuses removal until an authorized firewall reload or reboot; no such firewall operation is authorized by Task 266. Target verification remains open.


**Task 266 follow-up evidence (2027-01-02, owner-authorized firewall reload).** The Task 266 verification criterion above is now satisfied on target: after the owner authorized the firewall reload needed for Test Build replacement, the owned admission rule was unloaded via `fw4 check`/`fw4 reload` (with the owned static include temporarily moved aside and restored byte-for-byte before removal), the old Test Build was removed by ordinary `tools/test-remove.sh` with data preserved, the new ARM64 Test Build `20270102T093631Z-1b4e1e8` was installed by designated `tools/test-install.sh` and started only for UI verification, and real Google Chrome `159.0.8154.113` verified the complete Preview workflow: unsaved values in the Preview request, redacted generated Xray configuration, pinned Xray v26.11.9 validation result (`успешно`), invalid-rule error preserving edits, restored Preview success, no Save/Apply/transaction/operation RPC, unchanged saved profiles/revisions and unchanged runtime/Policy/nftables state, with no console/page/failed-request errors. Canonical RoscomVPN DEFAULT.JSON Preview was not run because GeoData is unavailable on the router and downloads are not authorized; the successful Chrome scenario used a valid unsaved edit of the built-in Default profile. Evidence: `analysis/266-routing-profile-builder-xray-preview-report.md`, `/home/user/work/task266-work/preview-results.json`, and redacted screenshots under `/home/user/work/task266-work/screens/` (not committed). Phase 6 remains NOT ACCEPTED; owner acceptance is NOT CLAIMED.
