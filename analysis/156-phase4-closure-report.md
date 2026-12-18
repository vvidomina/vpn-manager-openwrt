# Task No. 156 — Phase 4 Closure Report

**Date:** 18.12.2026. **Branch:** `work`. **Base HEAD before Task 154:** `daa4d4113115ad5c8058428d601ba2df4b45ead9`. **Task 154 code commit:** `748dee015cf9e158cb2f1cbccc1c237bbe548fba`. **Main:** unchanged (`4652df690ad83a3323c0f4e9ad917ddf88a85d6f`). The documentation commit containing this report is reported in the task response.

## 1. Final Phase 4 recommendation

**BLOCKED**

The Task 154 product defect `OBS-152-01` is fixed and independently audited; the minimum Phase 4 "first complete engine slice" exit gate is satisfied using combined Task 146/148/150/152/154 evidence. Phase 4 is nevertheless **not ready for owner acceptance** because mandatory Phase 4 criteria remain PARTIAL, BLOCKED or NOT TESTED. Mandatory security, recovery and product requirements are not waived. The most important open items are:

1. **T-03 dynamic selected-server loss** was not induced safely; the all-dead fixture and cold-start fallback do not replace loss of a previously selected endpoint.
2. **T-05 / C-04 / REQ-168 target fault branches**: stale observations, Observatory API error while Xray is alive, and unreadable settings were not induced on the target; host and API-boundary tests pass.
3. **REQ-132 / C-05 / T-05 `direct_on_failure=false` product path is missing**: `vpnmanager.config` methods return `VM_ERR_UNSUPPORTED`; Task 152's blackhole test copy and host compiler test verify adjacent behavior, but the product cannot generate and expose this path on the target.
4. **T-07 live LuCI browser validation on the current build** was not performed; observability states are host-sandbox tested only.
5. **Production APK lifecycle (T-08/T-14, C-10)** was not run on the target; Test Build install/remove lifecycle and SDK APK checks pass.
6. **Remaining corrective rows** C-01, C-02, C-06, C-07, C-08, C-11, C-12, C-13, C-14 and others are not all target-verified; see §4–§5.
7. **W-03 measurement criteria** (cycle boundary/concurrency timing, CPU/RAM/resource measurement, recovery visibility for a selected server) remain open/partial with no invented threshold.

## 2. Evidence base and status vocabulary

Evidence reused without rerun: Task 146 (logging/Logs API/LuCI/W-15 rotation/Test Build lifecycle), Task 148 (M-10 real domain routing), Task 150 (Hysteria2 QUIC tunnel), Task 152 (four strategy configs/real traffic/raw Observatory/DIRECT-blackhole test copy), Task 154 (OBS-152-01 fix, product status diagnostics, manual override, dead row, cold-start/all-dead fallback, new Test Build and restoration). Task 154 did not retest T-06 or M-10.

Status labels: **PASS** — evidence satisfies the defined criterion; **PARTIAL** — some required evidence or sub-criterion is missing/blocked; **BLOCKED** — requires authorization/prerequisite/unsafe test or missing product path; **NOT TESTED** — no target evidence; **NOT APPLICABLE** — outside the Phase 4 engine slice and assigned to a later phase.

## 3. Minimum Phase 4 exit gate — first complete engine slice

ROADMAP Phase 4 exit gate: import subscription → choose server/strategy/profile → generate config → validate with real Xray → start Xray → observe real process/outbound state; loopback-only test path verifies a real connection before system-wide routing exists.

| Gate item | Status | Evidence |
|---|---|---|
| Import real subscription/server | **PASS** | Task 148/150 imported `sub_6ab25742` with three servers; Task 154 preview/confirmed a temp VLESS fixture through the product API; baseline subscription preserved after restoration |
| Choose server/strategy/profile | **PASS** | Task 152 all four strategies and temporary profile; Task 154 manual override pin/clear and profile assignment through product API |
| Generate deterministic config | **PASS** | Task 152 product configs for all four strategies and Task 154 leastPing/manual configs have selected selector, strategy, fallbackTag and routing rules; hashes recorded; temp configs removed at baseline restoration |
| Validate with pinned real Xray | **PASS** | Task 152 pinned `xray run -test` `Configuration OK`; Task 154 product enable validates and starts product-owned Xray |
| Start product-owned Xray | **PASS** | Task 152/154 Xray parent `vpnmand`, cmdline `/usr/bin/xray run -config ...`, lock fd and loopback-only `127.0.0.1:18085` listener observed |
| Observe real process/outbound state | **PASS** | Task 154 product `vpnmanager.status` after fix returns `process` and full `observability` for all four strategies, manual override, dead row, cold start, fallback and engine-down |
| Loopback-only real connection | **PASS** | Task 148/150/152 real HTTPS traffic through loopback SOCKS test copies with access-log outbound attribution and VPN/direct egress evidence; reused, not rerun in Task 154 |

The minimum engine-slice gate passing is not full Phase 4 acceptance. The remaining mandatory requirements and target rows below determine the final recommendation.

## 4. Mandatory Phase 4-scope requirements

| Criterion | Status | Evidence | Requirement / gap and impact |
|---|---|---|---|
| REQ-130 four strategies and honest `leastLoad` label | **PASS** | Task 152 configs, traffic and label; Task 154 product status for `random`, `roundRobin`, `leastPing`, `leastLoad`; UI label text verified in Task 152 installed file | No open gap in Phase 4 scope |
| REQ-131 Observatory configuration and selectors | **PASS** | Configs show `subjectSelector:["srv-"]`, `probeURL`, `probeInterval:300s`, `enableConcurrency:true`; only server outbounds in selector; pinned validation; status rows from product-owned Xray | Exhaustive W-03 timing/resource measurements remain open; see §7 |
| REQ-132 `direct_on_failure` direct/blackhole | **PARTIAL** | Task 152 direct/blackhole test-copy traffic (blackhole fail-closed, no DIRECT); host `TestDirectOnFailureFalseUsesBlackhole`; Task 154 target direct fallback with `fallbackTag:direct` | Product `vpnmanager.config` is unimplemented (`VM_ERR_UNSUPPORTED`), so product-generated `direct_on_failure=false` path is missing and target-unverified; fail-closed product path is mandatory security/product behavior |
| REQ-133 manual override | **PARTIAL** | Task 154 C-03 pin/clear, selected flags, narrowed selector, mode manual/auto target-verified; host tests cover preservation/reset | Target subscription-update preservation/reset and disappearance rebinding were not exercised; host-only for those sub-criteria |
| REQ-166 fail-closed invariants G1–G7 | **PARTIAL** | Static generator invariants and host tests pass; Task 152 blackhole test copy fails closed; Task 154 direct fallback diagnostics | G5 product-generated `false` path missing; G1/G2/G7 full interception/engine policy belongs to Phase 6 and was not target-tested; no waiver |
| REQ-168 Observatory/status observability | **PARTIAL** | Task 154 fixed OBS-152-01; target status verified cold_start/no_data, ok, dead row, engine_down, manual override and all four strategies; ubus-dispatcher boundary tests cover stale/API-error/unreadable/block | Target stale, API-error-while-alive and unreadable-settings branches not induced; `engine_down` after child kill was verified as process state in Task 152, with field serialization verified in Task 154 disabled state/boundary tests; target product state distinctions incomplete |
| REQ-169 restart/recovery | **PARTIAL** | Task 152 child-kill `vpnmand` stayed alive, status `DEGRADED/ENGINE_DOWN`, process stopped, explicit disable/enable recovery; Task 154 disable/enable cycles clean | Full daemon crash with live orphan Xray (C-13), procd respawn limits (C-14), upgrade/start ordering (C-02) and idempotent recovery target checks not run |
| REQ-170 UDP no DIRECT rule | **NOT APPLICABLE** (Phase 4 slice) | Phase 4 emits routing rules and fail-closed fallback only; UDP allowlist/interception policy is Phase 6 | Must be verified in Phase 6 before its exit gate; not a Task 154 regression |
| REQ-172 singleton Xray/flock/respawn | **PARTIAL** | Product-owned Xray parent, single process, command line and lock fd observed Task 152/154; host singleton/race tests pass | Target orphan/parallel launch and procd respawn-exhaustion scenarios (C-13/C-14) not executed |
| REQ-173/REQ-177/REQ-180 Phase 4 protocol compiler and target scope | **PASS for Phase 4 compiler scope** | Task 134 host compiler/pinned run-test 9/9; Task 148 real VLESS routing; Task 150 real Hysteria2/QUIC target tunnel; Task 154 temp VLESS import/config; Task 152 four-strategy VLESS/Hysteria2 configs | Broader VMess/Trojan real target tunnels remain separate target scenarios (C-16 note); no Phase 4 compiler defect found |

## 5. Corrective target rows (analysis/141 §2)

| ID | Status | Evidence and remaining gap |
|---|---|---|
| C-01 disabled intent with saved config | **PARTIAL** | Task 154 baseline disabled service/start did not start Xray; disable after running temp profile left no Xray and status `DISABLED_BY_USER`; full "saved running config, disabled, service restart" scenario under procd was not run as defined |
| C-02 upgrade/start ordering | **NOT TESTED** | Test Build replacement was remove then install, not an upgrade-order run; Task 154 verified baseline start with disabled intent did not start Xray; ordering from disabled upgrade under procd remains unverified |
| C-03 selected set and manual override | **PASS** | Task 154 target pin/clear, selected true/false rows, unselected observations kept, narrowed selector config hash, no false fallback; manual override tested on target |
| C-04 freshness and state distinctions | **PARTIAL** | Task 154 target cold start/no_data, ok, dead row, engine_down; Task 152 child-kill process state; host/boundary tests cover stale, API error, unreadable-suppression; target stale/API-error-while-alive not induced |
| C-05 cold start and DIRECT vs blackhole fallback | **PARTIAL** | Task 154 product cold-start direct and all-dead direct fallback; Task 152 blackhole test copy fail-closed and direct egress; host compiler/boundary block fallback; product `direct_on_failure=false` path missing; unreadable target not induced; random/roundRobin cold-start fallback rule host-tested only |
| C-06 strict profile validation | **NOT TESTED** (target) | Host `profiles_strict_test.go` passes; no target RPC invalid-case sequence with persistent hash checks in Task 154 |
| C-07 Default/Restricted deletion | **NOT TESTED** (target) | Host tests pass; no target API deletion attempts in Task 154 |
| C-08 concurrent lifecycle/intent | **NOT TESTED** (target) | Host race tests pass; target binary not instrumented and no target concurrent run |
| C-09 logrotate artifact/cron/W-15 | **PASS with limitations** | Task 146 target rotation/CRUD and real `crond` verification; Xray stopped so its PID check N/A, first-run `daily` semantics and flash/RAM measurement open |
| C-10 mandatory Xray package artifact | **PARTIAL** | Installed target Xray hash `1d2987...` exact; SDK APK dump pinned hash/mode/deps/`!xray-core`/no helper; production APK installation NOT RUN |
| C-11 `prerm` safety | **NOT TESTED** (target) | Host `prerm` 40/40 and lifecycle 405/405 pass; no target package removal with live/orphan/invalid PID cases |
| C-12 unexpected Xray exit, daemon alive | **PARTIAL** | Task 152 target child kill: daemon stayed, status `DEGRADED/ENGINE_DOWN`, process stopped, explicit disable/enable recovery; no extended wait for auto-restart confirmation beyond observed window; observability `engine_down` field verified Task 154 with engine disabled, not after child kill; host/boundary tests cover error field |
| C-13 `vpnmand` crash with Xray live | **NOT TESTED** | Not executed; orphan/lock/refusal behavior target-unverified (host tests only) |
| C-14 procd respawn scenarios 153–154 | **NOT TESTED** | Not executed on target; host/procd behavior remains unverified for retry exhaustion/reset |
| C-15 M-10 domain/suffix semantics | **PASS** | Task 148 real target traffic: exact apex VPN, subdomains/lookalike DIRECT; suffix apex+subdomains VPN, lookalike DIRECT; access tags and egress matched; not retested in Task 154 |
| C-16 Hysteria2 / four-protocol tunnel | **PASS for Hysteria2** | Task 150 real Hysteria2/QUIC target tunnel, UDP/conntrack and payload match; not retested in Task 154. VMess/Trojan target tunnels remain separate and NOT TESTED |

## 6. Expanded target matrix rows (analysis/141 §2.1–§2.2)

| ID | Status | Evidence / remaining gap |
|---|---|---|
| T-01 `random` health/fallback | **PASS** | Task 152 product config/traffic/raw dead probe; Task 154 product status `random` fresh selected rows, plus product dead-row diagnostics and Task 152 failure trace with no DIRECT line; traffic evidence reused |
| T-02 `roundRobin` distribution | **PASS** | Task 152 12/12 exact alternation; Task 154 product status `roundRobin` two selected rows, no priority list or invented per-connection selection |
| T-03 `leastPing` health selection | **PARTIAL** | Task 152 8/8 lower-delay selection; Task 154 product status `leastPing`, manual override, cold-start direct fallback and all-dead direct fallback; dynamic loss of the selected remote endpoint not induced (no safe sanctioned method) — mandatory target procedure remains unverified |
| T-04 `leastLoad` health selection | **PASS** | Task 152 config `{"type":"leastLoad"}` only, pinned validation, 8/8 lower-delay selection, honest UI label; Task 154 product status `leastLoad` fresh rows, no invented load metric |
| T-05 health/fallback boundaries | **PARTIAL** | Target cold start/no_data, ok, dead row, engine_down and direct fallback verified after fix; Task 152 blackhole test-copy fail-closed; host stale/API-error/unreadable/block tests pass; target stale, API-error-while-alive and unreadable-settings not induced; product `direct_on_failure=false` path missing (`vpnmanager.config` unimplemented) |
| T-06 Hysteria2 QUIC real tunnel | **PASS** | Task 150 target real Hysteria2/QUIC tunnel, UDP conntrack, TLS/auth, HTTPS trace, payload hash, failure/recovery, restoration; not retested in Task 154 |
| T-07 populated LuCI workflow | **PARTIAL** | Task 121 authenticated browser validation was on an earlier build; Task 146 logs browser passed; Task 154 observability states pass host sandbox only; live authenticated browser on new build not run |
| T-08 package lifecycle and cron | **PARTIAL** | Test Build install/idempotent reinstall/ordinary removal with data/log preservation/reinstall PASS Task 146/154; production APK install/upgrade/remove/reinstall/reboot and unsafe removal target checks NOT RUN |
| T-09 actual application file logging | **PASS** | Task 146 target mode/owner, logread parity, open-failure recovery, daemon/API alive |
| T-10 Logs API fixed sources/bounds/redaction/ACL | **PASS** | Task 146 target 41 assertions; bounds, errors, redaction, ACL and concurrent reads |
| T-11 LuCI Logs page interaction/states | **PASS** | Task 146 real Chrome DOM/server states; fixed Major `attrs.style` and Minor timestamp |
| T-12 real crond rotation/retrieval | **PASS with limitations** | Task 146 real marked rotation, archives/inodes/PIDs, API reads; Xray stopped so its PID check N/A; first-run `daily` state semantics documented |
| T-13 M-10 routing with representative domains | **PASS** | Task 148 real HTTPS trace exact/suffix/lookalike, access tags, egress, failure tolerance, byte-for-byte restoration |
| T-14 package install/upgrade/removal/reinstall with Logs | **PARTIAL** | Test Build lifecycle PASS; production APK install/upgrade/remove/reinstall NOT RUN/BLOCKED |

## 7. W-03 test-card status

**PARTIAL.** Task 152 and Task 154 verify the pinned standard Observatory fields, selector membership (`["srv-"]` over only the server outbounds), pinned `xray run -test`, raw Observatory `no_data`/`ok`/dead fields, real new-connection selection for all four strategies, product status diagnostics after the fix, manual override, cold start and direct/blackhole fallback boundaries (blackhole via test copy). Remaining open W-03 criteria: empty/non-matching `subjectSelector` including bypassed pre-start check, sequential mode, large-subscription concurrency and cycle duration boundary measurement, immediate-failure/recovery visibility for a selected server, open-connection behavior at fallback, CPU/RAM/resource measurement on the target, and full unreadable-settings/`direct_on_failure=false` product diagnostics. No numeric resource threshold is invented; the threshold remains an owner question.

## 8. Non-PASS criteria — requirement, evidence, cause and impact

| Requirement/criterion | Available evidence | Cause of non-PASS | Impact / mandatory status |
|---|---|---|---|
| REQ-132 / C-05 / T-05 `direct_on_failure=false` | Host compiler test; Task 152 blackhole test-copy traffic fail-closed; `vpnmanager.config.get` returns `VM_ERR_UNSUPPORTED` | Product config API is unimplemented; no API/feature was added in Task 154 to test it | Fail-closed product configuration path is not target-verified; mandatory security/product boundary remains open. Test copy does not replace product path |
| REQ-168 / C-04 / T-05 stale, API error while alive, unreadable settings | Host Observe/TTL/settings tests; new ubus boundary stale/API-error tests; Task 154 target cold/ok/dead/engine-down | These fault states were not safely induced on the target; unreadable settings would alter real persistent files | Target product state distinction is incomplete; mandatory diagnostics requirement is PARTIAL |
| T-03 / REQ-168 dynamic selected-server loss | Task 152 latency selection; Task 154 cold-start/all-dead direct fallback; Task 152 all-dead blackhole test copy | No safe sanctioned method to stop the selected remote endpoint without changing remote/server or router firewall/routing/DNS | Loss of a previously selected endpoint and subsequent selection/fallback are not target-observed; stability/recovery criterion PARTIAL |
| REQ-133 override update preservation/reset | Task 154 target pin/clear and narrowed selector; host tests | Target subscription update containing/not containing the pinned server was not exercised in Task 154 | Override preservation/rebinding on real target update remains unverified; product requirement PARTIAL |
| REQ-169/172 C-12/C-13/C-14 recovery/respawn | Task 152 child-kill process state and recovery; Task 154 disable/enable; host singleton/race tests | Target daemon crash with live orphan Xray, lock/PID refusal, procd retry exhaustion and reset not run | Recovery/singleton mandatory stability boundary remains PARTIAL/BLOCKED |
| T-07 current-build browser UX | Task 121 browser validation on earlier build; Task 154 sandbox states for new view line | No authenticated browser session on the current Test Build | Live user-visible behavior of changed `overview.js` is not browser-verified; UI criterion PARTIAL |
| T-08/T-14/C-10 production APK lifecycle | Test Build install/remove PASS; SDK APK dump and host lifecycle/`prerm` tests pass | Production APK was not installed/upgraded/removed on the target; unsafe removal target cases not run | Packaging, upgrade and uninstall recovery criterion remains PARTIAL/NOT TESTED; Stage 4 release path unverified |
| C-01/C-02/C-06/C-07/C-08/C-11 target rows | Host tests for intent, strict profiles, built-in deletion protection, race, `prerm`; partial Task 154 disabled/start observation | Defined target procedures were not executed in Task 154 (upgrade ordering, invalid RPC sequence, target deletion attempts, target race, target `prerm` cases) | Mandatory corrective target coverage is incomplete; cannot claim Phase 4 target acceptance |
| W-03 resource/cycle measurement | Task 152/154 functional and config evidence | No approved measurement window/threshold; cycle boundary, concurrency and CPU/RAM measurements not recorded | Resource acceptance remains open; not a Task 154 defect but prevents full Phase 4 closure |

## 9. What is closed by Task 154

- **OBS-152-01 (Major):** fixed with explicit API-boundary conversion; seven-subtest ubus-dispatcher regression fails old assignment and passes fix; no generic serializer.
- **LuCI sentinel (directly related Minor):** dead delay sentinel hidden; sandbox checks added.
- **C-03:** manual override target-verified.
- **T-01, T-02, T-04:** product diagnostics and Task 152 traffic combined; PASS.
- **Target product diagnostics core:** cold-start/no_data, ok/fresh, dead unavailable row, engine-down, direct fallback, all-dead fallback and all four strategy statuses are delivered by the fixed product API.
- **Restoration:** router and persistent state restored byte-for-byte after every run; final state has new Test Build installed, only new `vpnmand` running, no Xray/listener, no temp data and `/tmp/vpmtools` preserved.

## 10. Conditions for `READY FOR OWNER ACCEPTANCE`

To change the recommendation in a later authorized task, all mandatory Phase 4 criteria must reach PASS or an explicit owner scope decision must change the requirement (not a silent waiver):

1. Provide a safe sanctioned T-03 dynamic selected-server loss test (for example owner-provided isolated endpoint fixture) and capture next-cycle selection, fallback and recovery.
2. Exercise target stale >312 s, API error with Xray alive, and unreadable-settings suppression safely, or explicitly approve a test method that does not damage owner data.
3. Decide/implement the product `direct_on_failure=false` path (or explicitly re-scope `vpnmanager.config` and accept the documented target limitation; without that it remains a mandatory fail-closed gap).
4. Run the defined C-01/C-02/C-06/C-07/C-08/C-11/C-12/C-13/C-14 target procedures, including target APK lifecycle and unsafe-removal cases.
5. Run a live authenticated browser validation of the current `overview.js` observability states and populated workflow (T-07).
6. Complete W-03 resource/cycle measurements or record the owner's decision that no numeric threshold is required while still recording actual measurements.

## 11. Final statement

Task 154 closes the product defect that blocked Task 152 and supplies strong target evidence for the engine slice. Phase 4 is **BLOCKED** for owner acceptance because mandatory target, recovery, product-path, live-UI and package-lifecycle criteria remain incomplete. `main` remains unchanged and nothing was merged. Reports: `analysis/154`, `analysis/155`, this report; evidence matrix updated in `analysis/141`.
