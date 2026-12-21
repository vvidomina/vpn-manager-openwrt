# Report 191 — Phase 6 Architecture and Documentation Closure

Date: 2026-12-21
Task: Phase 6 — Traffic Interception and Policy Enforcement: documentation, architecture reconciliation, technical verification and readiness assessment.
Status: documentation and architecture only. Phase 6 implementation is **NOT AUTHORIZED**. Router modification is **NOT AUTHORIZED** and was not performed.
Verdict: **BLOCKED** (one owner decision required: P6-01 server-selection controller/API boundary).

## 1. Starting repository state

| Item | Verified value |
|---|---|
| Repository | `vvidomina/vpn-manager-openwrt` |
| Branch | `work` |
| Local `main`, `origin/main`, local `work`, `HEAD` | `4ce3471c5468049f7b92ef388629e0520783b4af` |
| `origin/work` | `0a858b88ccfc38b01bb3ccf2692af471ffb54e29` (one merge commit behind local `work`; expected after Task 181 merge into `main`) |
| Protected untracked files | `.wsl_tmp_config`, `task77-documentation-corrections.patch` (preserved) |
| Target | Xiaomi AX3000T, OpenWrt 25.12.6, mediatek/filogic, aarch64_cortex-a53, APK |
| Authorization | no code/tests/package/router/network changes; documentation only |
| Final report file | `analysis/191-phase6-architecture-and-documentation-closure-report.md` (186–190 occupied) |

The starting worktree had no tracked modifications. All work below is on `work`; nothing was merged into `main`.

## 2. Files inspected

Normative and source documents: `AGENTS.md`; `ROADMAP.md` (Phase 5 tail, Phase 6, Phase 7); `analysis/00-README.md`; `analysis/10-stage2-architecture.md`; `analysis/11-stage2-component-contracts.md`; `analysis/12-stage2-ubus-api.md`; `analysis/13-stage2-data-models.md`; `analysis/14-stage2-decisions.md`; `analysis/17-requirements-matrix.md`; `analysis/18-priority-model.md`; `analysis/20-state-machines.md`; `analysis/21-conflicts-risks-open-questions.md`; `analysis/22-scope-v1.md`; `analysis/23-test-plan.md`; `analysis/52-runtime-integration-plan.md`; reports 186–190 for numbering and historical evidence; Phase 4/5 acceptance evidence (including baseline Hysteria2/QUIC target evidence, report 150/151) as historical evidence only.

Technical primary sources inspected: OpenWrt 25.12.6 target data and package feeds; firewall4 `2025-03-17-b6e51575-r2` template/script/fw4 source; nftables 1.1.6-r2 documentation and TPROXY semantics; Linux 6.12 bridge/netfilter/flowtable/TPROXY documentation and kernel behavior; OpenWrt procd/firewall4 lifecycle; Xray `v26.11.9` source; conntrack 1.4.8-r1 package/interface; existing project Phase 4 Xray compiler, Observatory, launcher/ProcessManager and Transaction Manager contracts.

The three reference projects named in the task (v2rayA, Podkop, Tachyon, NetShift, shunt) were treated only as comparison references; no architecture or dependency was copied.

## 3. Owner decisions incorporated

All section 4 decisions were recorded in `analysis/14` §1.13 as D-22…D-33 without deleting historical decisions:

| ID | Decision summary |
|---|---|
| D-22 | `direct_on_failure` UI label/description and DIRECT/block behavior for all servers unavailable, unexpected Xray exit, manual stop and boot restoration; Always DIRECT unaffected; never applies to Policy Manager failure. Refines D-16 rules 10–11 only for explicitly configured `true`. |
| D-23 | Policy/transaction failure: preserve/restore last applied policy; no previous policy → VPN inactive/not active; failed rollback → explicit `DEGRADED/POLICY_EMERGENCY`, critical error, no silent interception removal or DIRECT; `direct_on_failure` does not authorize it; explicit recovery. |
| D-24 | `WAN_DOWN` separate and higher than VPN fallback; no DIRECT switch merely because WAN is down; preserve policy; resume after recovery without Manager restart. |
| D-25 | Early-boot limitation accepted: no protection before Manager initializes policy; no extra init/watchdog/daemon; record leak risk; after start follow autostart/DIRECT. |
| D-26 | Automatic Xray restart postponed; D-16 preserved (no restart/retry/watchdog/loop, `vpnmand` diagnostics, explicit recovery); apply approved DIRECT/block behavior on unexpected exit; bounded recovery via existing ProcessManager/procd is future TODO only. |
| D-27 | Flow Offload compatibility gate; no automatic disable/modify; persistent Dashboard warning only after actual detection with exact approved wording; refuse TPROXY activation on demonstrated unsafe bypass. |
| D-28 | Immediate policy changes; terminate only affected existing connections; no global conntrack flush; unrelated devices unaffected; exact approved warning before confirmation. |
| D-29 | Observatory remains only probe source: 300 s interval, 5 s source-fixed timeout, concurrency; derived 2 consecutive failures → unavailable, 3 successful five-minute checks → recovered. |
| D-30 | Manual server persistent preference; temporary backup while unavailable; automatic return after recovery threshold; preference never overwritten. |
| D-31 | Automatic selection applies strategy at initial selection; no continuous movement between healthy servers; replacement on failure; no automatic return when original recovers; strategy meanings unchanged. |
| D-32 | Phase 6 → 7 effective routing class contract: Policy Manager owns `DIRECT`/`PROXY`; DNS Manager consumes it without duplicate classifier or nft/fwmark/ip-rule/route ownership; typed interception requests use Policy Manager interface; no DNS implementation in Phase 6. |
| D-33 | Separate `inet vpnmanager` table, no `inet fw4` modification; TPROXY/lifecycle/INPUT/cleanup; UDP default DIRECT, explicit allowlist, Always DIRECT precedence, DNS outside UDP policy, Hysteria2 UDP/QUIC upstream bypass, Xray upstream/probe exclusion. |

## 4. Documents changed and why

| File | Change and reason |
|---|---|
| `AGENTS.md` | Minimal alignment: Phase 6 DNS contract closed by D-32; D-16/fail-closed wording scoped by D-22/D-23/D-26 so it does not contradict the new owner decisions. |
| `ROADMAP.md` | Phase 6 Work, exclusions, Phase 7 dependency and exit gate updated for TPROXY, Policy/Transaction ownership, failure behavior, selection, Flow Offload/fw4/br_netfilter gates, Hysteria2/UDP, diagnostics and contract. Phase 6 is **not** marked complete/accepted. |
| `analysis/00-README.md` | Added dated Phase 6 documentation-closure status and BLOCKED verdict; preserves Phase 5 accepted status. |
| `analysis/10-stage2-architecture.md` | Added normative §16: complete path, priority/separate failure conditions, component ownership matrix, staging/rollback, fw4/bridge/offload boundaries, UDP/Hysteria2, target gates, Phase 6→7 contract; updated §14 proposals (`-145` priority, `-150` tie superseded). |
| `analysis/11-stage2-component-contracts.md` | Replaced Policy Manager failure paragraph with exact approved contract; added stage/apply/rollback/engine-failure/ownership/TPROXY/lifecycle contract and §3.1; added Policy Manager `Decide`/`RequestInterception` interface; updated Xray Manager failure behavior, §4 DNS contract, §10 selection/Observatory limitation and §11 Transaction Manager failure/rollback. |
| `analysis/12-stage2-ubus-api.md` | Updated manual preference semantics, additive policy/engine/fallback diagnostics, warning/Flow Offload status, observatory API-service wording and Phase 6→7 internal-interface boundary. No new ubus methods added. |
| `analysis/13-stage2-data-models.md` | Updated settings/preference semantics, derived runtime-only thresholds/counters, no persisted health entity, and transaction/journal last-applied/emergency fields. |
| `analysis/14-stage2-decisions.md` | Added D-22…D-33; marked D-03 and D-16 affected scopes as refined/superseded in part; preserved history. |
| `analysis/17-requirements-matrix.md` | Refined REQ-132/133/168/169; added REQ-196…REQ-214 with owner decision, module, dependency, acceptance and scenario traceability; summary now 121 active IDs (19 new). |
| `analysis/18-priority-model.md` | Reworked order to P0 WAN_DOWN → L1 Always DIRECT → L2 explicit UDP → L3 profile → L4 balancer/fallback; separated desired/applied/engine/observed/derived facts; updated direct_on_failure, DNS contract, selection model and scenarios; historical §7.4.1 marked superseded where conflicting. |
| `analysis/20-state-machines.md` | Distinguished user stop, engine failure, all servers unavailable, WAN_DOWN, apply failure, rollback failure (`POLICY_EMERGENCY`), initial activation failure, boot restoration and early boot; ACTIVE requires applied policy + ready listener + proof; D-16 refined behavior and manual stop policy. |
| `analysis/21-conflicts-risks-open-questions.md` | Closed DQ-01; retained DQ-02…DQ-08 for Phase 7; added P6-01 implementation blocker and TV-01…TV-05 target gates with evidence/missing/impact/next step/blocking level; updated blockers, checks, consistency tables and acceptance criteria. |
| `analysis/22-scope-v1.md` | Updated states, server-selection scope (P6-01), direct_on_failure, routing/TProxy gates and lite/meas rows. |
| `analysis/23-test-plan.md` | Marked old manual-only scenarios 84–87/109 superseded in part; added scenarios 233–273 with preconditions/actions, expected, success/failure evidence, REQ/decision, environment and status; all new scenarios NOT TESTED (245 accepted risk); covers policy/rollback, boot, WAN, Flow Offload, fw4, selection, UDP/Hysteria2, connection changes, cleanup, listener, DNS contract, br_netfilter, capabilities and conflicts. |
| `analysis/52-runtime-integration-plan.md` | Added §15.2 Phase 6 runtime ownership/gates/lifecycle closure. |
| `analysis/191-...` | This consolidated report. |

No unrelated historical report was rewritten; no code, tests, package, router, network, firewall, DNS or service change was made.

## 5. Technical sources and exact revisions

| Area | Exact source/revision | What it proves | What it does not prove |
|---|---|---|---|
| Target | OpenWrt 25.12.6, mediatek/filogic, aarch64_cortex-a53, Linux 6.12.112 (`profiles.json`); APK | target kernel/package baseline | target state of modules/sysctls/rules |
| firewall4 | `2025-03-17-b6e51575-r2`, commit `b6e5157527d361f99ad52eaa6da273cb0f2dfd59`; fw4 script/templates | `inet fw4`; raw prerouting `-300`, mangle `-150`, dstnat `-100`, filter `0`; `fw4 reload` flushes/rebuilds `inet fw4`; `fw4 restart` removes/recreates `inet fw4`; `/etc/init.d/firewall stop`/`fw4 flush` deletes all nft tables | target INPUT acceptance, reload/restart/stop effects with VPN table, foreign rule interactions |
| nftables | `1.1.6-r2` (`nftables-json`); nftables TPROXY documentation/source | TPROXY only in ip/ip6/inet prerouting; MAC match available in inet prerouting; missing transparent listener returns `NFT_BREAK` and continues; policy routing needs fwmark rule + local route; `IP_TRANSPARENT` required | target module presence, hook behavior, counters, conflicts |
| Kernel/bridge | Linux 6.12 bridge/netfilter/TPROXY/flowtable documentation; OpenWrt 25.12.6 default config | `br_netfilter` affects whether bridged traffic enters inet hooks; OpenWrt installs `/etc/sysctl.d/11-br-netfilter.conf` with bridge-nf-call-* = 0; `kmod-br-netfilter` not default | target module/sysctl/per-bridge state and packet path |
| Flow Offload | fw4 defaults `flow_offloading=0`, `flow_offloading_hw=0`; flowtable/forward semantics | offloaded flows bypass later netfilter hooks; `flow add`/offload applies to forward; TPROXY is prerouting/local | target software/hardware compatibility and reliable detection |
| Xray | `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`; `infra/conf/observatory.go`, `infra/conf/api.go`, `app/router/balancing.go`, `app/observatory/observer.go`, `app/observatory/command/*`, `app/commander/commander.go`, `transport/internet/hysteria/dialer.go`, `system_dialer.go` | native strategies `random`/`roundRobin`/`leastPing`/`leastLoad`; prefix selector; unconditional `fallbackTag`; Observatory raw alive/freshness semantics; no 2-fail/3-success thresholds; no manual preferred return or automatic no-return memory; `OverrideBalancerTarget` bypasses health/fallback; `api.services` currently only `ObservatoryService`; full config change needs restart; Hysteria2 uses normal userspace UDP/QUIC sockets | target selection measurements, controller behavior, target `RoutingService` operation |
| conntrack | OpenWrt 25.12.6 package `conntrack` 1.4.8-r1 (`/usr/sbin/conntrack`; not default) | exact-filter deletion support; separate from conntrackd; global flush is avoidable | safe affected-MAC/tuple identification and target behavior |
| Packages | OpenWrt 25.12.6 default filogic package list | `kmod-nft-tproxy` (CONFIG_NFT_TPROXY) and `kmod-br-netfilter` not default; `kmod-nft-offload` present; `conntrack` utility not default | installation outcome or Phase 9 package set |

Evidence levels used: **A** official documentation/primary source-confirmed; **B** host/integration evidence; **C** actual AX3000T target evidence. No new C-level evidence was produced in this task (router not authorized).

## 6. Technical conclusions and evidence levels

| ID | Conclusion | Level | Handling |
|---|---|---|---|
| TC-01 | Separate `inet vpnmanager` table is required; never modify `inet fw4`. `fw4 reload`/restart and firewall stop/flush have different scope; firewall stop/flush can delete all tables, so external removal must be detected and recovered. | A (source), C missing | Specified; TV-03; safe failure/recovery; activation gate |
| TC-02 | Proposed hook `-150` ties fw4 `mangle_prerouting`; numeric `-145` after fw4 mangle and before dstnat avoids tie. Table `1000`, mark `0x1000` remain proposals. | A/B (source reasoning), C missing | Specified as proposal; TV-04; refuse on conflict/missing module |
| TC-03 | `kmod-nft-tproxy` is required for nft TPROXY and is not default in target package list; preflight must refuse if absent. Package dependency belongs Phase 9. | A, C missing | REQ-214; TV-04 |
| TC-04 | nft `tproxy` with no transparent listener returns `NFT_BREAK` rather than drop; explicit terminal VPN-intended drop is required for fail-closed behavior. | A | Normative in 11 §3; scenarios 238/239/269 |
| TC-05 | Bridged LAN traffic may not enter `inet` prerouting depending on `br_netfilter`/sysctls; target state is unknown; global sysctl changes are forbidden. Without proven safe path, refuse TPROXY activation. | A, C missing | TV-01; REQ-211 |
| TC-06 | Flow Offload can bypass TPROXY/policy for offloaded forwarded flows. Never auto-disable; detect; warning only after detection; refuse activation on demonstrated unsafe bypass. | A/B, C missing | TV-02; REQ-203 |
| TC-07 | TPROXY-delivered packets traverse INPUT; an `accept` in an earlier base chain cannot override a later fw4 drop. Verify fw4 INPUT; refuse activation if unsafe without separately approved native fw4 integration. | A, C missing | TV-03; REQ-209 |
| TC-08 | Xray v26.11.9 cannot natively provide D-29 thresholds, D-30 manual preferred return, or D-31 automatic no-return. Runtime changes need `RoutingService`; current approved `api.services` allows only `ObservatoryService`; config changes require restart. | A | **P6-01 blocker**; smallest alternative proposed, not implemented |
| TC-09 | Hysteria2 is client-independent Xray upstream UDP/QUIC; it must bypass client interception and must not loop into TPROXY inbound. No automatic TPROXY immunity exists; rule/ownership exclusion needed. | A | Specified; scenarios 265/266 |
| TC-10 | `conntrack` exact-filter utility is not default; targeted deletion requires proven MAC/tuple identification; global flush is forbidden. | A/B, C missing | TV-05; REQ-204; refuse if unsafe |
| TC-11 | Policy Manager failure and engine failure are different: failed rollback enters `POLICY_EMERGENCY` and never DIRECT; configured `direct_on_failure` applies only engine/all-servers-unavailable/manual-stop/boot cases. | Normative decision / A for mechanism semantics | Incorporated; exact paragraph in 11 §3; D-22/D-23 |
| TC-12 | DQ-01 can close because effective routing class is a Policy Manager internal `Decide(Context="dns")` contract; DNS Manager consumes `DIRECT`/`PROXY` and uses `RequestInterception` for firewall needs. | Normative contract | Closed; REQ-207; scenario 270 |

## 7. Conflicts resolved

1. **Policy Manager failure vs DIRECT (Critical, fixed).** Old `analysis/11` §3 said apply failure removes interception and sets DIRECT; old §11/20 rolled failed rollback into engine-down wording. Replaced with the exact owner-approved paragraph and explicit `DEGRADED/POLICY_EMERGENCY`; `direct_on_failure` explicitly excluded from Policy Manager/transaction failure. Text is normative, not implemented.
2. **D-16 vs D-22 DIRECT on Xray exit (Critical, resolved by scoped refinement).** Literal old D-16 “no automatic DIRECT” conflicted with `direct_on_failure=true` on unexpected exit. D-22/D-26 scope this: false preserves fail-closed blocking; true applies the explicitly configured DIRECT fallback; no restart, explicit recovery, diagnostics and no-silent-removal remain. Historical text preserved and marked refined.
3. **U9 manual-only override vs D-30/D-31 (Major, fixed).** Old REQ-133, `analysis/18` §7.4.1, `analysis/20` §4, `analysis/22`, AGENTS traffic bullet and old scenarios 84–87/109 said manual selection never tries another server and automatic return is forbidden. New model preserves a persistent manual preference with temporary backup and recovery return, and automatic initial selection with replacement/no automatic return; strategy meanings unchanged. Old wording marked superseded; D-03 history preserved.
4. **Hook priority tie (Major, fixed).** Old proposed `-150` collided with fw4 mangle. New normative proposal is numeric `-145`, before dstnat `-100`; target validation remains TV-04.
5. **TPROXY dead listener leak (Major, fixed).** `NFT_BREAK` would fall through to later accept/DIRECT; explicit terminal drop is now required for fail-closed behavior.
6. **WAN_DOWN vs VPN fallback (Major, fixed).** Added P0 WAN_DOWN precedence: no DIRECT switch merely because WAN is down; policy preserved; resume without Manager restart.
7. **Manual stop vs Xray crash (Major, fixed).** `DISABLED_BY_USER` now explicitly carries USER_STOP and DIRECT/block stop policy; engine failure is `DEGRADED/ENGINE_DOWN`.
8. **Phase 6→7 interface gap (Major, closed).** DQ-01 closed by Policy Manager effective class contract; no DNS responsibilities moved into Phase 6.
9. **Toml-like hook/table/mark assumptions (Major, corrected).** Values are proposals pending TV-04, not treated as verified allocations.
10. **Old Firewall/offload/br_netfilter “to be checked” generalities (Major, converted).** Replaced by explicit target gates TV-01…TV-05 with safe refusal; not falsely marked PASS.

## 8. Remaining open questions

- **P6-01 (implementation blocker):** Owner approval needed to add `RoutingService` to Xray `api.services` for a selection controller inside existing Xray Manager (no new daemon/probe/dependency), or a decision to use config-regeneration with restart (rejected recommendation; breaks connections) / accept limitation. Until decided, REQ-205/REQ-206 implementation is blocked.
- **DQ-02…DQ-08 (Phase 7 only):** DNS interception mechanism/capability gap, cache isolation, DNS fallback, bootstrap, client DoT/DoH policy, DNS API/model, DNS health thresholds. They do not block Phase 6 and were not solved here.
- **Target-only verification items (not phase design questions):** see §9.

## 9. Target verification blockers

All are **NOT TESTED** on AX3000T in this task. Safe refusal is defined so implementation may carry them only with the refusal path enforced.

| ID | Item | Available evidence | Missing | Impact | Next step | Blocks implementation or activation? |
|---|---|---|---|---|---|---|
| TV-01 | `br_netfilter`/bridge path | OpenWrt 25.12.6 defaults and sysctl file; kernel bridge docs | module/sysctls/per-bridge state and real bridged packet path on target | TPROXY may miss bridged LAN clients or give false protection | Authorized read-only target check; no sysctl writes | Activation blocked; refuse if incompatible/unknown |
| TV-02 | Flow Offload compatibility | fw4 defaults, flowtable/kernel semantics | software/hardware on/off matrix for new/existing TCP, UDP allowlist, Always DIRECT, Follow routing, policy changes; detection check | Offloaded flows may bypass TPROXY/policy changes | Authorized target matrix (scenarios 248–252) | Activation blocked on demonstrated unsafe bypass; never auto-disable |
| TV-03 | firewall4 INPUT and lifecycle | Exact firewall4 source/revision | target TPROXY-delivered INPUT acceptance; reload/restart/stop/flush effects; removal detection/recovery | Separate table may be deleted; fw4 INPUT may drop traffic | Authorized target check; no fw4 modification | Activation blocked if INPUT unsafe without approved native integration; lifecycle gap blocks acceptance |
| TV-04 | TPROXY target validation (module/table/mark/hook) | `kmod-nft-tproxy` not default; proposed table `1000`, mark `0x1000`, priority `-145` | target package/module presence, protocol/neighbour support, occupancy/conflicts, hook order | Apply failure, conflict, bypass or miss | Authorized read-only inventory + `nft -c`; refuse on conflict | Activation blocked until verified; package dependency Phase 9 |
| TV-05 | Exact affected-flow termination | `conntrack` 1.4.8-r1 exact-filter interface; not default | target MAC/tuple identification and exact deletion with unrelated device preserved | Global flush would break unrelated devices; guessed filters may over/under-terminate | Authorized target test with two devices and one policy change | Activation/acceptance of immediate termination blocked; never global flush |

## 10. Requirements and test traceability

| Requirement | Owner decision | Component/contract | State/priority | Scenarios (new/historical) |
|---|---|---|---|---|
| REQ-196 | D-22 | 11 §3/§5; 18 §3/§7.3 | 20 §2/§3 | 196→237,238,240–243,261 |
| REQ-197 | D-23 | 11 §3/§11; 10 §16.4 | 20 §2/§8 | 233,234,239 |
| REQ-198 | D-23 | 11 §3/§11 | 20 §2/§8 | 235,236,239 |
| REQ-199 | D-24 | 18 P0; 10 §16.2 | 20 §2/§10 | 246,247 |
| REQ-200 | D-22, D-26 | 11 §5; 10 §16.2 | 20 §8.3 | 237,238 |
| REQ-201 | D-22 | 18 §3; 11 §3 | 20 §2 | 240,241 |
| REQ-202 | D-25 | ROADMAP; 10 §16.2 | 20 §2 | 245 (accepted risk), 242,243 |
| REQ-203 | D-27 | 10 §16.5; 11 §3.1 | 20 §2 derived | 248–252 |
| REQ-204 | D-28 | 10 §16.6; 11 §3.1 | 20 §2 | 267 |
| REQ-205 | D-29, D-30 | 18 §7.4; 11 §10 | 20 §4 | 257,258 |
| REQ-206 | D-29, D-31 | 18 §7.4; 11 §10 | 20 §4 | 259–261 |
| REQ-207 | D-32 | 11 §3/§4; 10 §16.8 | 20 §3.1/§10a | 270 |
| REQ-208 | D-33 | 11 §3.1; 10 §16.6 | 18 §5 | 262–266 |
| REQ-209 | D-33 | 10 §16.5; 11 §3.1 | 20 §8 | 253–256,268 |
| REQ-210 | D-33 | 11 §3.1; 10 §16.4 | 20 §8 | 269 |
| REQ-211 | D-33 | 10 §16.7; 21 TV-01 | 20 §11 | 271 |
| REQ-212 | D-22/23/29/32 | 12 §4.1; 10 §16.2 | 20 §2/§3.1 | 233,236,237,270 |
| REQ-213 | D-27/D-33 | 10 §16.7; 21 TV-01…05 | — | 248–256,271,273 |
| REQ-214 | D-33 | 10 §16.5/§16.7; 21 TV-04/05 | — | 269,272,273 |

All 19 new requirements have at least one scenario. All new scenarios reference at least one requirement and decision. New scenarios are `NOT TESTED`; scenario 245 is an accepted-risk row and is never PASS. Existing scenarios were not renumbered or deleted and historical unexecuted scenarios were not converted to PASS. Old manual-only rows 84–87/109 were marked historical/superseded in part.

## 11. Independent audit findings

| Severity | Finding | Status |
|---|---|---|
| Critical | Old Policy Manager failure behavior in 11 §3 removed interception and went DIRECT; contradicted D-23 and leaked VPN-intended traffic. | Fixed in one pass with exact normative paragraph; old wording gone from current contracts. |
| Critical | P6-01: approved D-29/D-30/D-31 behavior cannot be implemented natively by Xray v26.11.9; requires changing approved `api.services` or disruptive restarts. | **Open owner decision**; smallest alternative documented; not implemented; causes BLOCKED verdict. |
| Major | D-16 no-DIRECT wording conflicted with D-22 `direct_on_failure=true` on engine exit. | Fixed by scoped D-22/D-26 refinement preserving no-restart/no-implicit-bypass; historical text preserved. |
| Major | U9 manual-only override contradicted D-30/D-31 across REQ-133, 18, 20, 22, AGENTS, scenarios. | Fixed and marked superseded in part; current selection model consistent. |
| Major | `-150` priority tied fw4 mangle; old project value treated implicitly as final. | Corrected to `-145` proposal and TV-04 occupancy validation. |
| Major | TPROXY `NFT_BREAK` on dead listener could fall through to DIRECT. | Explicit terminal drop/refuse specified; no dead-port success claim. |
| Major | WAN_DOWN vs VPN fallback and manual stop vs engine crash were conflated. | Separated in priority, states, requirements and tests. |
| Major | Flow Offload, br_netfilter, fw4 INPUT/lifecycle and exact conntrack termination were general checks without explicit refusal/evidence levels. | Converted to TV-01…TV-05 with evidence, missing, impact, next step and activation blocking. |
| Major | Requirement/scenario traceability lacked Phase 6 closure coverage. | Added REQ-196…214 and scenarios 233–273 with full traceability. |
| Minor | `analysis/00-README.md`, `ROADMAP.md` and `52` needed dated closure notes to avoid stale status wording. | Added. |
| Minor | Assorted U9 headings still call documents “U9”; retained for history, with closure notes and superseded markings. | Acceptable; no misleading current claim. |

Unresolved **document** Critical/Major inconsistencies: none found after the audit. Unresolved **implementation** blocker: P6-01 only. Target-only gates remain NOT TESTED by design.

## 12. Final readiness recommendation

# **BLOCKED**

Phase 6 documentation is internally consistent and incorporates all owner decisions. DQ-01 is closed. The failure contract, priority model, state machines, firewall4/TPROXY ownership, Flow Offload/br_netfilter gates, UDP/Hysteria2 boundary and test plan are defined. Target-only items have explicit safe refusal.

Phase 6 **cannot** be declared ready for implementation because the approved server-selection behavior D-29/D-30/D-31 is not achievable with verified native Xray v26.11.9 behavior under the currently approved API/security boundary. The exact conflict is:

1. Xray Observatory marks a server failed after one failed probe and has no 2-fail/3-success thresholds; native balancers have no manual preferred failover with automatic return and no automatic no-return memory.
2. Runtime target changes require `RoutingService` (`OverrideBalancerTarget`/`AddRule`); the approved `api.services` allows only `ObservatoryService`.
3. Full config regeneration requires Xray restart, breaks active connections, and conflicts with the no-unnecessary-restart/transaction intent.

**Smallest owner decision needed:** approve or reject P6-01 — add `RoutingService` to `api.services` for a selection controller inside the existing Xray Manager (no new daemon, no new probe, no new dependency), using existing Observatory results and D-29 thresholds. If rejected, either explicitly accept the limitation (no automatic return/no-return/thresholds as specified) or approve a different mechanism. Until then, Phase 6 implementation is blocked; TPROXY activation additionally remains gated by TV-01…TV-05 until target verification or safe refusal.

No implementation, router modification, package installation, network configuration change, DNS implementation, merge into `main`, or completion claim was made.
