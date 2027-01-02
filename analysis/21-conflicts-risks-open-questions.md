# Document 21. Conflicts, Risks and Open Questions (U9, with preserved history)

**U9 actualization (26.11.2026).** Section §6 was rewritten: blockers related to W-12, W-14, P0-gate, `identity_fields`, inclusion of `Malware`/`Phishing` and manual-selection priority were removed together with the corresponding functions. §8 and §9 were rewritten as the U9 technical checks and their cross-reference. §5 is preserved as the history of decisions dated 24.11.2026.

**Tasks 188/189 exact-version correction actualization (2026-12-22; D-46…D-53) and Task 194 closure (2026-12-23).** Automatic server selection is exact native Xray Balancer/strategy behavior (D-46): single-observation availability, native strategy per-connection semantics, no manager controller/timer/thresholds. Manual selection is limited to source-confirmed `GetBalancerInfo`/`OverrideBalancerTarget` behavior; **P6-02/D-47 is CLOSED by owner-approved Option B (Task 192)**: automatic manual backup/return and unavailable-override cleanup are not provided in v1, and an unavailable forced override can bypass `fallbackTag` until cleared. **P6-03/D-48 is CLOSED for bundling (Task 192)**: bundling initial `.dat` files is not approved and the package-shipped seed is eliminated; initial provisioning is explicit user-triggered Download or explicit local import/manual placement (Task 253/265 clarification), because exact v26.11.9 cannot download missing initial `.dat` files. **P6-04/D-53 is CLOSED by owner-approved Option A (Task 192)**: Phase 6 implements no router-global DNS policy, DNS interception or DNS redirection for router-originated traffic; router-originated traffic remains DIRECT; Phase 6 provides the effective client routing-class contract for Phase 7; Phase 7 DNS Manager owns DNS policy/runtime. `domainStrategy` keeps all three values and the Xray `dns` section is reserved for Phase 7 DNS Manager ownership (D-50); `MIN-01`/`MIN-02` are corrected (D-51/D-52). Source-verification matrix: report `analysis/194`.

**Phase 6 closure actualization (2026-12-21; D-22…D-33).** DQ-01 is closed by the Policy Manager effective-routing-class contract (`analysis/11` §3, `analysis/10` §16.8). DQ-02…DQ-08 remain Phase 7 questions. The new open implementation blocker is P6-01: Xray v26.11.9 cannot natively provide the approved D-29/D-30/D-31 server-selection behavior; the smallest alternative needs owner approval to add `RoutingService` to `api.services`. Target-only `TV-01`…`TV-05` are recorded in §13.6 with safe refusal. U9 statements that manual selection never tries another server and that Xray exit never permits DIRECT are superseded in part by D-30 and D-22/D-26 as scoped in `analysis/14` §1.13.

Date: 24.11.2026 (updated after owner decisions on OQ-01…OQ-13; integration — document No. 31).
Basis: specification v1.0 §2 (rules for working with decisions), §17 (risk zones), §18.9, §21; wave 2 — sections §3–§15 (registry No. 16, where the numbers are row identifiers, see No. 16 §4); owner decisions of 24.11.2026 on OQ-01…OQ-13.
Status: **no open questions OQ-01…OQ-13.** All 13 questions are closed by owner decisions; the agent did not choose variants. The document keeps the history of question statements and agent recommendations, which are marked as unapproved or superseded by an owner decision.

Notation: **C3-xx** — conflict/ambiguity; **R3-xx** — risk; **OQ-xx** — owner question (all closed); **N-x** — requirement not fully built in (list — No. 15 §5).

The current U9-only identifiers introduced by the Batch 2A translation are retained only as supplementary headings. Current conflict identifiers C3.1…C3.14 are crosswalked in §10.1 and listed in §10.2; current risk identifiers UR-01…UR-11 are crosswalked in §11.1 and listed in §11.2. They do not replace the historical C3-xx and R3-xx identifiers.

---

## 1. Purpose and identifier conventions

This document is both:

- a preserved historical register of conflicts, risks and owner questions from the 24.11.2026 decision wave; and
- the current U9 register of conflicts and risks that remain relevant after removal of Blocklists, DNS filtering, P0, user BLOCK, Quick Block, old UDP modes, custom failover and old server-health state.

Historical identifiers are never reused, renumbered or deleted. Where a historical record concerns an excluded feature, it is preserved as history and marked as historical, superseded or excluded by the current U9 decision, with a pointer to the current normative source where available.

The current U9 model in documents 18 and 20 remains normative. Historical appendices in this document do not override it.

---

## 2. Historical conflict register (C3-01…C3-19)

| ID | Where | Conflict | Assessment | Closure / what is needed |
|---|---|---|---|---|
| **C3-01** | Spec §5 ↔ D-01 (No. 5) and No. 10 §6, No. 14 S2-16/P-01 | D-01 (previous wording, replaced by Spec §5) required **detecting** global IPv6 and **safely restricting** client egress; Spec §5 explicitly forbids IPv6 Guard, global IPv6 detection, IPv6 filters and IPv6 rules in v1 | Not an error but a **newer decision**: Spec v1.0 (wave No. 1–82) narrows v1 and accepts the risk | Spec §5 has priority. P-01 **closed as “outside v1”**, S2-16 → “deferred”, §6 of No. 10/No. 11 marked, `vpnmanager.ipv6` removed from the v1 API. Replacement of D-01 recorded as a consequence of the newer decision; **no repeated confirmation of the IPv6 bypass risk is required** (already accepted by Spec §5) |
| **C3-02** | Spec §5 ↔ Spec §16 | §5: “do not perform IPv6 testing in v1”; §16: the test sequence starts with **W-01**, which is the IPv6 measurement | Internal contradiction of the Spec itself. **Resolved in favour of the prohibition:** §5 is an explicit ban, §16 is only a preliminary sequence | **W-01 is forbidden in v1** (not “deferred until allowed”). The discrepancy with §16 is recorded as an internal defect of the Spec and reported to the owner as information, **not as a request to run**. OQ-01 closed |
| **C3-03** | Spec §17 ↔ Spec §10/§11 | §17 requires “separately define” whether the Always DIRECT bypass extends to **external Blocklists**; §10 says “bypasses all project user rules” | **CLOSED by owner decision 24.11.2026 (OQ-09):** Always DIRECT bypasses **ordinary** categories (ads, trackers, other) and does not cancel system restrictions, `Malware` and `Phishing` | Approved: No. 18 §3.0 (S1–S3), §4; No. 19 §6.1; No. 17 REQ-063/078/080; tests No. 23. **Clarified R-01 (24.11.2026): Always DIRECT does not cancel user BLOCK (P4 above P1)** |
| **C3-04** | Spec §9 (Quick Block) ↔ title and “emergency” nature | The section is titled “UDP and Quick Block”; not stated whether Quick Block blocks only UDP or all client traffic | **CLOSED by owner decision 24.11.2026 (OQ-06, variant A):** Quick Block blocks only UDP traffic of the selected device; TCP follows normal routing | Model: No. 18 §6; requirement: No. 17 REQ-053; UI does not promise full TCP and UDP blocking. Impact on already existing UDP sessions is checked during implementation (see §8) |
| **C3-05** | Spec §7 (“PROXY temporarily DIRECT”) ↔ Spec §13 (“PROXY must not silently go to DIRECT”) and former principle B-07 | The §7 requirement was checked verbatim and **exists**; there is no contradiction with §13 while the transition is visible (banner + event). But mode boundaries are not defined in the Spec | **CLOSED by owner decision 24.11.2026 (OQ-13, variant B):** approved §7 behaviour retained, mode parameters defined separately | Model and parameters: No. 20 §2.1, §11, §12; requirement: No. 17 REQ-029/REQ-036; tests: No. 23 |
| **C3-06** | Spec §13 (general status: normal, connecting, partial failure, critical error, disabled by user, maintenance) ↔ D-14 (11 states) | Two different taxonomies of the same phenomenon | Not a conflict: different detail levels | Internal model — D-14; UI shows the six labels of Spec §13; mapping — table §3 below |
| **C3-07** | Spec §6 (Restricted: “prohibited … switching”) ↔ D-13 (Restricted does not block subscription switching) | Unclear what switching is prohibited: profile or subscription/server | **CLOSED by owner decision 24.11.2026 (OQ-10, variant A):** Restricted prohibits switching only the active profile; subscription switching is not prohibited by the mode itself | Model: No. 12 §9, No. 17 REQ-026; UI explains the reason the profile is unavailable. Administrative restrictions and authorization are regulated separately |
| **C3-08** | Spec §10 (temporary DIRECT … or indefinite) ↔ “this is a temporary overlay, not a third permanent mode” | An indefinite overlay behaves like a permanent mode | **CLOSED 24.11.2026 (OQ-04, variant A); SUPERSEDED by owner decision D-18 (2026-12-20):** Temporary DIRECT is a finite overlay for exactly 1/6/12/24 hours with absolute UTC expiry; no indefinite option and no `expires: null`; base `mode` unchanged; clock distrust suspends, never makes permanent | Model: No. 13 §4.4, No. 18 §4, No. 20 §6; requirement: No. 17 REQ-067 (refined); owner decision: No. 14 §1.8. History only for the old variant A wording |
| **C3-09** | Spec §3 (“do not fix limits before measurements”) ↔ No. 13 §6 and S2-13 (512/16/64/256) | Numbers already present in documents | Not a conflict: they are marked [П]/[Т] | Numbers remain project guidelines, not requirements; in the API they are configurable with a RAM check (REQ-002) |
| **C3-10** | Spec §11 (statistics “network blocks”) ↔ v1 = DNS level | L3 blocks require nft sets; not measured | Implementation limitation | Split: DNS statistics — v1; L3 — meas (REQ-084), no promises |
| **C3-11** | Spec §13 (“do not declare VPN active before dependencies are ready”) ↔ Spec §7 (PROXY→DIRECT) | On startup without WAN: fallback or wait? | **CLOSED by owner decision 24.11.2026 (OQ-13):** `WAN_DOWN` has priority; fallback is enabled only with working WAN and unavailable VPN servers | Model: No. 20 §2.1; recorded as approved in §6 below |
| **C3-12** | Spec §14 (backup without encryption contains tokens) ↔ §14 (diagnostic export masks secrets) | Different artifacts with different rules | Not a conflict, but easy to confuse | Recorded: backup — with secrets and a warning; diagnostics — always masked (R3-04) |
| **C3-13** | Spec §4 (“cannot trust the username from the browser”) ↔ actual rpcd/ubus behaviour | Mechanism not verified on firmware | **Owner decision accepted (OQ-11, variant A); current model is SID-only:** identity is a valid rpcd SID; UID/GID, peer credentials and `req.acl.*` grant no authority; the `user` field is ignored; no additional token is introduced. The initial wording mentioned UID; clarified E3/W-11 | **CLOSED in the verified part:** W-11 PASSED 12/12 on AX3000T, 50 PASS / 0 FAIL / 0 ABORT (No. 69 §17.4). The residual part — L-2 (full login with an ACL file) — is tracked separately as [Т]. Silent transition to a weaker scheme remains prohibited |
| **C3-14** | Spec §8 (Remote DNS through VPN) ↔ Spec §5 (no IPv6 in v1) | A DNS response AAAA may return an IPv6 address that the client tries to use | Consequence of an accepted risk | AAAA is not filtered (hidden behaviour change); risk R3-01 covers the scenario. There is **no** mandatory IPv6 warning in the v1 UI (REQ-011): the scenario is recorded in project documentation, no separate permanent IPv6 warning is created in the v1 UI |
| **C3-16** | No. 10 §5.2 (S5 “Failover (probe through the selected outbound)”, TTL 30 s, D-02) ↔ U9 (own failover removed, availability via Observatory) | The attribute describes a removed mechanism inside the current document | Contradiction within the set, no owner decision required | **Fixed:** S5 redefined as an optional observable attribute sourced from OQ-14; own probe forbidden; mandatory minimum is S1–S4 and S6 (No. 10 §5.2, REQ-168) |
| **C3-17** | No. 20 §2–§3, No. 12 `service.fallback_*`, No. 22 MVP item 4 require knowing “all servers unavailable” ↔ D-05 (daemon port not opened) and removal of the own probe | Gap between the stated state and the data available to the application | **Closed 27.11.2026** | **OQ-14, variant B:** local gRPC `ObservatoryService.GetOutboundStatus` on `127.0.0.1`; `metrics` and `/debug/vars` rejected; `FALLBACK_*` computed from fresh data and published as derived (No. 20 §3.1, §7.2; §4.3). Technical checks remain [Т] |
| **C3-18** | `probeUrl` (§18 §7.2, REQ-131) ↔ `probeURL` | Official documentation uses `probeUrl`; the JSON tag in source v26.9.9 is `probeURL`; the Go decoder matches names case-insensitively | Not a conflict, but the earlier categorical wording was wrong | **Fixed:** both spellings are used; configuration keeps `probeUrl`; `xray -test` is mandatory; the claim “`probeURL` is wrong” was removed (No. 18 §7.2.1) |
| **C3-19** | Label “By connection stability” (`leastLoad`, REQ-130, No. 18 §7.1) ↔ actual mechanism with ordinary `observatory` | `leastLoad` takes stability from `OutboundStatus.HealthPing`, which is filled only by `burstObservatory`; with ordinary `observatory` sorting is by delay and one node is selected | **Closed 27.11.2026** | **OQ-15, variant A:** `leastLoad` remains in v1, label “selection by Xray's available estimate”, `burstObservatory` not added; see §4.4 and No. 18 §7.1 |

---

## 3. Historical risk register (R3-01…R3-20)

| ID | Risk | Probability/impact | What has been done | What remains |
|---|---|---|---|---|
| **R3-01** | Global IPv6 appears at the provider → client IPv6 egress bypasses policy (S1-01) | low / **high** | risk **accepted** by the decision on Spec §5; absence of a route is not treated as protection | no protection or monitoring of the fact in v1 (both outside v1); protection plan — v2 |
| **R3-02** | Blocklists: RAM/Flash/reload with large lists | medium / high | limits, warnings, staged+rollback | measurements W-12; final limits unknown |
| **R3-03** | Growth of statistics and logs on Flash (wear, overlay fill) | medium / medium | hourly 48 h, daily 30 days, aggregation, rate limit | write budget and overlay behaviour not measured |
| **R3-04** | Backup without encryption contains tokens/UUID/keys | medium / high | warning, mode 0600, separate ACL group | user accepted the risk; archive leak = compromise of all servers |
| **R3-05** | Self-update without digital signature: package substitution if the source is compromised | low / critical | official source, version/architecture/integrity check | signature/provenance deferred by the Spec; risk documented |
| **R3-06** | A device that has never appeared on the network is not discovered; MAC randomization creates duplicates | high / low | manual merging, offline records | automatic merging forbidden — some devices remain “invisible” |
| **R3-07** | Flow offload bypasses per-device policy and counters | medium / high | D-12: do not disable globally, targeted exception | W-02; without it policy correctness is not proven |
| **R3-08** | dnsmasq reload does not switch the actual upstream (P-05 of the old project) | medium / high | decision: reload + path check, restart as last resort | W-10 |
| **R3-09** | Accuracy of binding a DNS query to a device with DoH/DoT/cache | high / medium | **OQ-07 closed (variant B):** with unreliable binding only common Blocklists are available; individual sets are not enabled until accuracy is verified (**W-14**; W-11 is a different check) | W-14; until it succeeds individual sets are disabled; approximate identification is not presented as reliable |
| **R3-10** | Public DoH over 443 cannot be blocked reliably | high / medium | honest limitation in the UI | do not promise absolute blocking |
| **R3-11** | Restore backup without Geo → profiles with Geo dependencies become invalid | medium / medium | **OQ-12 closed (variant A):** profile gets `Invalid` + warning with reason; Geo rules are not silently dropped; profile is not applied; after Geo is restored — revalidation; last working policy preserved; automatic PROXY→DIRECT prohibited | no way to guarantee Geo presence; behaviour fixed, implementation not started |
| **R3-12** | rpcd ACL/identity: wrong trust model | medium / high | contract (No. 12 §9); decision OQ-11 (SID-only); model verified W-11 — 12/12 (No. 69 §17.4) | **CLOSED in the verified part.** Remains L-2: loading the ACL file during full login was not checked; fail-closed/SID/2 requirements remain |
| **R3-13** | Resources: Xray 29.7 MB + daemon + lists + statistics on 239 MB RAM | medium / high | guidelines, limits [Т] | W-03, W-09, W-12 |
| **R3-14** | UI time estimates without measurements mislead | medium / low | prohibition on showing estimates before W-04 | — |
| **R3-15** | Discrepancy between stated and actual state under manual intervention (S1-03) | medium / high | D-14, six signs | remains dependent on correctness of signs |
| **R3-16** | Fail-open at the rule boundary: no catch-all rule or default outbound → DIRECT → leak with `direct_on_failure=false` | medium / **critical** | No. 18 §7.3.1 (G2, G6), REQ-166, scenario 101 | check on an isolated build and on the device not performed |
| **R3-17** | `FALLBACK_BLOCK` wrongly interpreted as blocking DNS or all traffic → false promises in UI and documentation | medium / medium | No. 18 §6.2 and §7.3.1, No. 20 §7.1, REQ-167 | UI wording to be checked during implementation; prohibition recorded |
| **R3-18** | Repeated capture of Xray's external connection or Observatory probes by a transparent proxy → loop and false “servers unavailable” picture | medium / **high** | No. 18 §3.2, REQ-165, scenario 103; warning exists in Xray documentation | exclusion mechanism not chosen, check [Т] |
| **R3-19** | DNS names go to the upstream resolver; IP masking does not hide domains in logs and export | high / medium | No. 18 §6.2, No. 20 §7.1, REQ-171 | accepted as a v1 limitation; no automatic sending, export composition fixed |
| **R3-20** | False picture of server availability with no data source or stale data → user makes decisions on wrong information | medium / medium | REQ-168 | OQ-14 B: availability published as an observation with freshness, `fallback` as derived; stale data not presented as current (No. 20 §7.2) |

---

## 4. Historical owner questions (OQ-01…OQ-15)

### 4.1 OQ-01…OQ-13 closure records

All rows are closed by owner decisions of 24.11.2026. The original question statement and the agent recommendation are kept for history; **agent recommendations are not approved requirements**. Full parameters for OQ-13 and OQ-06/07/08/03/04/12 are in the profile documents (see §6).

| ID | Question (historical statement) | Variants (history) | Agent recommendation (not approved) | Owner decision and status |
|---|---|---|---|---|
| ~~**OQ-01**~~ | ~~W-01 (IPv6 measurement) in the v1 test window?~~ | — | prohibit W-01 (matched the decision) | **CLOSED earlier:** W-01 forbidden in v1 (Spec §5); IPv6 bypass risk accepted; W-01 is only a v2 archive, not a condition for other tests |
| ~~**OQ-02**~~ | ~~Confirm numbering of decisions No. 1–82~~ | (a) compare with transcript; (b) accept restored numbering No. 16 | (a) if transcript available | **CLOSED 24.11.2026, variant B:** restored numbering No. 1–82 accepted as the working reference system. Numbering restored from available documents; no transcript in the folder, comparison not performed; numbers are working identifiers; a separate comparison when a transcript appears is allowed; correcting numbering does not change decision content. **Not considered transcript-verified** |
| ~~**OQ-03**~~ | ~~Server matching algorithm on subscription update~~ | (a) stable ID (canonical hash); (b) ID + name; (c) manual confirmation on ambiguity | (a) + report on ambiguous cases | **CLOSED 24.11.2026, variant A with limitations:** stable ID by hash of the normalized deterministic canonical; stable attributes documented; mutable parameters (for example IP) do not change the ID if identity is preserved; a material change → old record preserved, new one created separately; ambiguity stops matching and produces a report; automatic transfer of assignments and priorities is prohibited. Hashing the whole configuration as an ID without isolating stable fields is prohibited. Details — No. 13 §3, No. 17 REQ-024/REQ-025 |
| ~~**OQ-04**~~ | ~~Indefinite temporary DIRECT — overlay or mode?~~ | (a) overlay with `expires=null`; (b) prohibit indefinite | (a) | **CLOSED 24.11.2026, variant A; SUPERSEDED by D-18 (2026-12-20):** the indefinite `expires=null` variant is no longer active. Temporary DIRECT is a finite 1/6/12/24-hour overlay with an absolute UTC `expires_at`, early cancel, replacement and mode-change clearing; no third permanent mode; untrusted clock does not apply or extend it. The original variant A text is preserved as history only. Details — No. 14 §1.8, No. 18 §4, No. 20 §6, No. 17 REQ-067 |
| ~~**OQ-05**~~ | ~~Can user BLOCK block a system domain?~~ | — | no | **CLOSED 24.11.2026:** the protected system list has priority; an attempt to block is rejected by validation (S1, No. 18 §3.0); not extended to other categories |
| ~~**OQ-06**~~ | ~~Does Quick Block block only UDP or all client traffic?~~ | (a) UDP; (b) all traffic except system | (a) | **CLOSED 24.11.2026, variant A:** Quick Block blocks only UDP traffic of the selected device; TCP continues normal routing; system service traffic is not affected; UI does not promise full TCP and UDP blocking; impact on existing UDP sessions is checked during implementation. Details — No. 18 §6, No. 17 REQ-053 |
| ~~**OQ-07**~~ | ~~Per-device Blocklists with unreliable DNS binding~~ | (a) allow with warning; (b) common set only | (a) as lite feature — **not accepted** | **CLOSED 24.11.2026, variant B:** with unreliable DNS↔device binding only common Blocklists are available; individual sets are not applied without reliable identification; guessing the device and applying someone else's set is prohibited; the same restriction applies to Always DIRECT; return of individual sets only after successful accuracy verification on AX3000T (**W-14**; W-11 is a separate check). Until successful W-14 individual Blocklists are not enabled. Details — No. 19 §6, No. 17 REQ-085, No. 23 W-14 |
| ~~**OQ-08**~~ | ~~DNS response form on block~~ | (a) NXDOMAIN; (b) 0.0.0.0; (c) configurable | (a) | **CLOSED 24.11.2026, variant A:** on block DNS Manager returns `NXDOMAIN`; `0.0.0.0` is not used; configurable format is outside v1; negative-response TTL is limited; on Blocklist changes only DNS records related to the changed policy are invalidated; full cache reset without need is not performed; established connections are not forcibly closed. Details — No. 18 §5, No. 19 §6.2, No. 17 REQ-049 |
| ~~**OQ-09**~~ | ~~Always DIRECT and external Blocklists~~ | — | — | **CLOSED 24.11.2026:** Always DIRECT bypasses ordinary external Blocklists (ads, trackers, other ordinary categories) and does not cancel system restrictions, `Malware` and `Phishing`; ordinary profiles and VPN for the device are not applied; protected categories are only `Malware` and `Phishing`; whitelist and temporary disabling of lists apply only to ordinary categories. Details — No. 18 §3.0/§4/§5/§11, No. 19 §6.1, No. 30 |
| ~~**OQ-10**~~ | ~~Restricted: what exactly is prohibited from switching~~ | (a) profile only; (b) profile and subscription | (a) | **CLOSED 24.11.2026, variant A:** Restricted prohibits the user from switching only the active profile; subscription switching is not prohibited by the mode itself; administrative restrictions and authorization are regulated separately; UI explains the reason the profile switch is unavailable; Restricted is not a full ban on subscription management. Details — No. 17 REQ-026, No. 12 §9 |
| ~~**OQ-11**~~ | ~~rpcd identity trust model~~ | — | — | **CLOSED in the verified part (OQ-11, variant A):** SID-only: a valid rpcd SID; UID/GID and peer credentials grant no authority; the daemon checks rights itself; the `user` field is ignored; no token introduced; SID required including for CLI; W-11 PASSED 12/12. Residual L-2 (login with ACL file) is tracked separately. Details — No. 12 §9, No. 17 REQ-014/REQ-111, No. 69 §17.4–§17.5 |
| ~~**OQ-12**~~ | ~~Profile without Geo~~ | — | — | **CLOSED 24.11.2026, variant A:** profile without Geo → `Invalid` + warning; Geo rules are not silently dropped; revalidation after Geo is restored; last working policy preserved; automatic PROXY→DIRECT prohibited. Details — No. 17 REQ-028, No. 20 §2 |
| ~~**OQ-13**~~ | ~~PROXY temporarily DIRECT (§7) and its boundaries~~ | — | — | **CLOSED 24.11.2026, variant B plus parameters:** approved §7 behaviour retained; scope, failover, connections, duration, disable rights, recovery checks, audit, manual control, server exceptions, ping display. **Threshold clarified by C3-15 (variant B):** 2 failures → `DEGRADED` without failover; 3 → unavailable and switching by admin priority. Details — No. 20 §2.1/§11/§12, No. 17 REQ-029/REQ-036/REQ-124/REQ-032, No. 23 scenarios 42–44 |

#### 4.1.1 Historical note: OQ-13 model replaced by U9

The result of OQ-13 in its original form describes **custom failover**, which does not exist in U9. The OQ-13 row is kept as owner-decision history and is not current architecture.

Not current: `server_health`, sequential failover by admin priority, 2/3 failure thresholds, `last_working_server`, own recovery and “three successful checks × 5 minutes”, server checks once per minute / excluded servers every 5 minutes, ping and manual check of the own manager as an auto-selection factor, per-device `PROXY_FALLBACK_DIRECT`.

Current replacement — standard Xray mechanisms: `observatory` (outbound availability), `routing.balancers` with four strategies and `fallbackTag` to DIRECT or `blackhole`. The limitations of this replacement were formalized as OQ-14 and OQ-15 and **closed 27.11.2026** by variants B and A (§4.3, §4.4, report No. 37); technical checks remain [Т]. Current requirements — REQ-130…REQ-133, REQ-168; models — No. 18 §7, No. 20 §3.

#### 4.2 Security requirements for the local interface (approved 27.11.2026)

These relate to the chosen variant B and are mandatory for implementation:

1. **IPv4 loopback only.** Listener address is the literal `127.0.0.1:<port>`; not `0.0.0.0`, not a LAN/WAN address, not `localhost` (may resolve to `::1`), not `[::1]`. **An empty value is prohibited:** with `listen=""` Xray does not raise a TCP listener but switches to the `OutboundListener` path and registers an outbound with tag `api.tag` — not approved architecture. **Unix socket is prohibited:** values with prefix `/` or `@` are treated by Xray as `net.UnixAddr` (confirmed in `app/commander/commander.go`). Port number is an implementation parameter.
2. **Only `ObservatoryService`.** `api.services` contains one value — `ObservatoryService`; `StatsService`, `LoggerService`, `HandlerService`, `RoutingService`, `ReflectionService` are not included. Other services only by separate owner decision. The name is checked statically: an unknown name is silently ignored (`switch` without `default` in `infra/conf/api.go`), so a typo is not a configuration error and is detected only by a call.
3. **No `metrics` and `/debug/vars`.** No HTTP metrics listener is created; `metrics`/`debug` are absent from configuration.
4. **No LAN/WAN access.** The listener is not opened into `lan`/`wan` zones, no firewall rule is created, system UCI zones are not changed, rpcd ACL does not extend to it.
5. **No new external application API.** Xray gRPC is an internal local channel; the daemon's own network port remains prohibited (D-05).
6. **Loopback is not authentication.** Binding to `127.0.0.1` limits network access but does not protect against other local processes with access to that port. A separate check of UID/GID and actual access on target OpenWrt is required (scenario 134); until it is performed security is not claimed proven and protection from local processes is not promised.
7. **Minimal surface.** Only the required gRPC service `ObservatoryService` is enabled; other services are not registered. Service registration and registration of individual RPC methods are not mixed: the method set is defined by the enabled service. A configuration error in services must not lead to publication of unconfirmed fields.
8. **Failure without boundary degradation.** The application does not switch to a network port and does not create its own probe on any observability failure (REQ-168). A listener creation error is an Xray start failure (`DEGRADED/ENGINE_DOWN`, rollback by lifecycle invariants), not `api_error` with a running engine. An API call error with Xray running (`Unimplemented`, timeout) is published as `observability=error` and is not presented as VPN failure. `connection refused` is not classified by itself: process state is checked first.
9. **Static checks of the `api` block (U9-H3).** The generator must reject: empty `api.tag`; empty `api.listen`; an address other than an IPv4-loopback literal; invalid port; unix socket; a service list different from exactly one `ObservatoryService`; enabled `ReflectionService`; missing `observatory` block. Checks are static and mandatory — starting the core is not a way to detect bad configuration. `api.tag` is additionally checked by Xray itself (empty tag — error `API tag can't be empty.`), but the generator's own check is still mandatory.
10. **Single Xray instance (U9-H3).** Only one managed instance runs at a time; the old process is stopped before a new one starts. Reason — `SO_REUSEPORT`: Xray sets it on the TCP listener unconditionally (`setReusePort` in `transport/internet/system_listener.go`, `SO_REUSEPORT` in `sockopt_linux.go`), so a second instance with the same effective UID can occupy the same `127.0.0.1:<port>`, and the kernel will distribute gRPC connections between processes. Shared use of the port by two instances is unacceptable; a “port is free” check does not exclude a race. The locking mechanism (lock/PID contract) is a requirement of future implementation, verified in the launch layer and by scenario 137 [Т]; it is not declared existing.

### 4.3 OQ-14: integration of variant B (27.11.2026)

**Approved by the owner.** The source of outbound state is local gRPC `ObservatoryService.GetOutboundStatus`. Listener — only IPv4 loopback `127.0.0.1`; only service `ObservatoryService` is enabled in Xray; `metrics`, `/debug/vars` and a separate HTTP listener are not used; access from LAN/WAN is forbidden; no new external HTTP API of the application is created; other Xray API services only by separate owner decision.

**Confirmed against source `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`:**

1. The service is declared in `app/observatory/command/command.proto`: `service ObservatoryService { rpc GetOutboundStatus(GetOutboundStatusRequest) returns (GetOutboundStatusResponse) }`; the request is empty, the response is `GetOutboundStatusResponse { ObservationResult status = 1 }`.
2. Implementation — `app/observatory/command/command.go`: `GetOutboundStatus` calls `s.observatory.GetObservation(ctx)`, returns the result without additional filtering and without balancer information, and returns an error if `GetObservation` fails. The standard Observer itself returns a nil error (see below), so an empty list is still a successful RPC.
3. Configuration — `infra/conf/api.go`: `APIConfig` contains `tag`, `listen`, `services`; service names are compared case-insensitively. **An unknown service name is silently ignored** (`switch` has no `default` branch), so a typo is not a configuration error.
4. Listener — `app/commander/commander.go`: with non-empty `listen`, a value starting with `/` or `@` is treated as a unix socket; otherwise `net.ResolveTCPAddr("tcp", listen)` is used. In both cases `internet.ListenSystem` is executed and the gRPC server is raised directly. The project configuration allows only an IPv4 loopback TCP literal.
5. Consequence: in the minimal configuration **no** dokodemo-door inbound, routing rule on `api` and outbound `api` are needed. One `api` block with `listen` is enough.

Minimal configuration:

```json
"api": {
  "tag": "api",
  "listen": "127.0.0.1:<port>",
  "services": ["ObservatoryService"]
}
```

Port number is an implementation parameter (not assigned in this document): chosen from a free range with a conflict check and bound only to `127.0.0.1`. The literal `localhost` must not be used: it may resolve to `::1` and create an IPv6 listener.

**Fields and behaviour of `GetOutboundStatus`:**

| Field `OutboundStatus` | Meaning | Limitation |
|---|---|---|
| `outbound_tag` | outbound tag | — |
| `alive` | result of the last probe | does not mean “selected by the balancer” |
| `delay` | probe delay, ms | sentinel `99999999` for a dead node |
| `last_error_reason` | text of the last error | marked `NotMachineReadable` in proto — do not parse |
| `last_seen_time` | time of the last successful probe, unix | not updated on failure |
| `last_try_time` | time of the last attempt, unix | basis for freshness assessment |
| `health_ping` | `all`, `fail`, `deviation`, `average`, `max`, `min` | filled only by `burstObservatory`; absent with ordinary `observatory` |

Behaviour established from `app/observatory/observer.go`:

1. A record appears only after the first probe (`updateStatusForResult`), so **before the first cycle the list is empty**. Outbounds removed from the selector are removed from the list.
2. `GetObservation` of the standard Observer always returns `nil` as the error. Therefore **an empty list is a successful RPC, not an error**.
3. The API cannot distinguish “the cycle has not run yet” from “`subjectSelector` matched nothing”: in both cases the list is empty. The difference is possible only from the generated configuration and logs, so the interpretation is marked as computed.
4. API call errors with Xray running: `Unimplemented` (service not registered, for example a typo in `api.services`) and timeout/`DeadlineExceeded`. This is an observability error, not an Xray failure and not a VPN failure. Separately: a listener creation error (`ResolveTCPAddr`/`ListenSystem`) is returned from `commander.Start` and aborts `Instance.Start` — Xray does not start, so that case belongs to start failure (`ENGINE_DOWN`), not `api_error`. `connection refused` by itself proves neither: process state is checked first.

**What the API does not report:** the outbound selected for a flow, balancer state and the fact of applying `fallbackTag`. These cannot be published as direct observations.

**Atomicity limitation of the snapshot (U9-H3).** `GetObservation` returns `o.status` without taking `statusLock` (`app/observatory/observer.go`), while `updateStatusForResult` mutates the same records under that mutex and may add new ones. Therefore the API response cannot be treated as a guaranteed atomic snapshot of the whole list: individual records may be updated while the response is being formed. Freshness and availability are assessed per record (No. 20 §7.2), not by “a snapshot of the list”. A confirmed memory race was not established in this check and is not claimed: the limitation is formulated as a contract property, not as a found defect.

**Approved observability parameters (owner decisions No. 1 and No. 2, 27.11.2026).** Deadline for each `GetOutboundStatus` call — **2 s** for the whole RPC, no automatic retries; `deadline_exceeded` does not mean the process stopped and is not mixed with `engine_down`. Initial `grace` value for freshness TTL — **2 s**: up to 1 s covers truncation of second-precision `last_try_time`, the remainder is margin for overhead. Both values are normative and are not an open parameter; they are not confirmed by measurements of the target build, so exceeding the margin is formalized as a separate proposal to the owner, not a self-directed edit (REQ-168, No. 20 §7.2).

**State-level correspondence:**

| Information | Source | How to publish |
|---|---|---|
| Xray process status | procd/ubus, sign S2 | observation |
| Observatory results | `GetOutboundStatus` | observation |
| Outbound availability | `alive` + `last_try_time` | observation with freshness |
| Assumed balancer state | computed from `alive` among subscription outbounds | derived, `source=derived` |
| Actual use of `fallbackTag` | not reported | do not publish as fact |
| Service state | S1–S6 | computed from signs |

When fresh data are absent, an indeterminate state (“Unknown”/`observability=stale`) is published, not `healthy` or `unavailable`.

### 4.4 OQ-15: integration of variant A (27.11.2026)

**Approved by the owner:** `leastLoad` remains in v1; `burstObservatory` is not added; the active mechanism is ordinary `observatory`; the UI does not promise load or stability measurement; limitations are shown in the UI and diagnostics. Label — “`leastLoad` — selection by Xray's available estimate” with the explanation that with standard Observatory selection is based on available delay data.

**Confirmed against source `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`** (`app/router/strategy_leastload.go`, `infra/conf/router_strategy.go`):

1. `HealthPing` is taken from `OutboundStatus`; with ordinary `observatory` the field is not filled, so `RTTDeviation` = `delay`, `RTTAverage` = `delay`, and `CountAll`/`CountFail` start at `1`/`1`.
2. With default cost settings sorting is by `RTTDeviationCost` (with ordinary Observatory — by delay), then by average delay, number of failures, number of attempts and tag. Configured `costs` can change the first key; the default configuration does not add stability data.
3. `expected` defaults to `0` → treated as `1`; empty `baselines` → `nodes[:1]` is selected, i.e. one node; `maxRTT=0` disables the RTT filter. `tolerance` applies only when `HealthPing` is present with `all > 0`; with ordinary `observatory` that filter is inactive, so `tolerance` must not be described as a working failure-rate filter.
4. With no suitable nodes an empty tag is returned → `fallbackTag`.
5. Consequence: with standard U9 parameters and default costs selection is effectively by minimum delay. Full equivalence to `leastPing` cannot be claimed: filters, traversal order and tie-breaking differ. The standard Observatory does not provide `HealthPing` or any `burstObservatory` data.

**Diagnostics distinguish:** strategy selected; Observatory results received; results not yet present; candidate not found; `fallbackTag` applied (computed); data stale; gRPC read error. The states are not interchangeable: “no data” ≠ “no available servers” ≠ “API unavailable”.

### 4.5 Owner decisions on the Xray lifecycle (27.11.2026)

**Approved by the owner, not subject to re-approval:**

| Parameter | Value | Normative location | What remains [Т] |
|---|---|---|---|
| procd `respawn` | `3600 5 5` (`threshold`, `timeout`, `retry`) | No. 10 §10/§13, No. 11 §5, No. 20 §8.2, No. 18 §7.2.1, analysis/52 §7 | actual delivery of the failure reason to the application and `instance.fail` in the target build |
| Singleton | single launcher, kernel `flock(LOCK_EX | LOCK_NB)`, `/var/run/vpn-manager/xray.lock`, PID file for diagnostics only | No. 11 §5, No. 20 §8.1, REQ-172 | `flock` support in the target system, FD retention across `execve`, lock held by the Go process, directory permissions, absence of bypass launch paths |

**Semantics of `respawn 3600 5 5` from the procd source** (`service/instance.c`, parsing of the `threshold timeout retry` array, defaults are the same): the fast-failure counter grows on every failure with runtime below `threshold`, resets when `runtime >= threshold`; when `count > retry` (`retry > 0`) `instance.fail` is called, `respawn` and `restart` are reset and automatic attempts stop. `retry = 0` means unlimited retries and is not used. The initial launch is not counted in `retry`: five repeated launches are allowed, the sixth fast failure stops respawn. The check was performed against upstream procd; the procd version in the target OpenWrt 25.12.6 build and the actual event-delivery mechanism to the application remain technical [Т].

**Boundaries that the decision does not change:** after retry exhaustion the state is `DEGRADED/ENGINE_DOWN`, the interception policy is preserved, DIRECT is not enabled automatically, `EMERGENCY_DIRECT` requires a separate explicit emergency action. A `flock` conflict does not allow a second instance to start and does not terminate the running one.

---

## 5. Historical summary of owner decisions 24.11.2026 and documentation addresses — **historical (some decisions replaced by U9)**

| OQ | Decision (short) | Where the details are |
|---|---|---|
| OQ-01 | IPv4-only for user VPN traffic; IPv6 VPN/TProxy/Guard/detection/filters/tests are not implemented; OpenWrt IPv6 settings are not changed; W-01 forbidden and not a condition for other tests; IPv6 bypass risk accepted and not presented as protection | No. 17 REQ-010/REQ-011, No. 22 §5, No. 23 W-01 |
| OQ-02 | Restored numbering No. 1–82 — working reference system with caveats (no transcript, comparison not performed) | No. 16 §4, No. 0 |
| OQ-03 | Stable ID by normalized canonical; stable attributes documented; IP does not change the ID when identity is preserved; material change — new record; ambiguity — stop and report; no automatic transfer of assignments | No. 13 §3, No. 17 REQ-024/REQ-025 |
| OQ-04 | **Historical (superseded by D-18, 2026-12-20):** indefinite temporary DIRECT was an overlay with `expires=null`; `mode` did not change; manual removal or mode change; no third mode. Current: finite 1/6/12/24-hour overlay with absolute UTC expiry | No. 18 §4, No. 20 §6, No. 17 REQ-067, No. 14 §1.8 |
| OQ-05 | User BLOCK does not block protected system domains; priority to the system list | No. 18 §3.0, No. 19 §6, No. 17 REQ-079 |
| OQ-06 | Quick Block — only UDP of the selected device; TCP by normal routing; system traffic not affected; UI does not promise full blocking; impact on existing UDP sessions checked during implementation | No. 18 §6, No. 17 REQ-053, No. 23 |
| OQ-07 | With unreliable binding — only common Blocklists; individual sets disabled until successful **W-14** (not W-11); guessing prohibited | No. 19 §6, No. 17 REQ-085, No. 23 W-14 |
| OQ-08 | `NXDOMAIN`; `0.0.0.0` not used; format not configurable in v1; limited TTL; targeted invalidation of DNS cache; connections not forcibly closed | No. 18 §5, No. 19 §6.2, No. 17 REQ-049 |
| OQ-09 | Always DIRECT bypasses ordinary Blocklists but not S1, `Malware`, `Phishing`; protected categories are only those two | No. 18 §3.0, No. 19 §6.1, No. 17 REQ-063/078/080 |
| OQ-10 | Restricted prohibits only switching the active profile; subscription — no; UI explains the reason | No. 17 REQ-026, No. 12 §9 |
| OQ-11 | SID-only: valid rpcd SID; UID/GID and peer credentials grant no authority; daemon checks rights itself; `user` field ignored; no token; SID mandatory including for CLI; W-11 PASSED 12/12. Residual L-2 (login with ACL file) tracked separately | No. 12 §9, No. 17 REQ-014/REQ-111, No. 69 §17.4–§17.5 |
| OQ-12 | Profile without Geo → `Invalid` + warning; Geo rules not silently dropped; revalidation after Geo restored; last working policy preserved; auto PROXY→DIRECT prohibited | No. 17 REQ-028, No. 20 §2 |
| OQ-13 | Variant B plus parameters for scope, failover, connections, duration, disable rights, recovery checks, audit, manual control, server exceptions, ping display. **Threshold clarified by C3-15 (variant B):** 2 failures → `DEGRADED` without failover; 3 → unavailable and switching by admin priority | No. 20 §2.1/§11/§12, No. 17 REQ-029/REQ-036/REQ-124/REQ-032, No. 23 scenarios 42–44 |

Report on integration of these decisions — document No. 31.

---

## 6. What blocks implementation now (U9)

| Blocker | What exactly | Who removes it |
|---|---|---|
| No permission to code | Spec §1, §21: first an independent review of U9 documentation | owner |
| **Technical checks OQ-14/OQ-15** | listener, `GetOutboundStatus` fields, inaccessibility from LAN/WAN and local UID/GID access not checked on the target build; actual behaviour of `leastLoad` not measured. Architectural questions closed 27.11.2026 (variants B and A) | isolated build + AX3000T (scenarios 119–136) |
| **Fail-closed gates G1–G7** | catch-all rule, non-DIRECT default, completeness of interception and absence of repeated capture not checked | read-only audit + isolated build |
| **L-1…L-5 (residual limits of W-11)** | W-11 PASSED 12/12; remain: no persistent audit (L-1); ACL groups checked via `session.grant`, login with ACL file not checked (L-2); incorrect `session.access` responses — mock fault-injection (L-3); flaky `TestValidConfigStarts` (L-4); `uhttpd` version differs from the pin in No. 66 (L-5) | separate tasks; do not block W-11 |
| **Xray version and feature support** | presence of `observatory`, `probeUrl`/`probeURL`, `enableConcurrency`, four strategies, `fallbackTag`, outbound `blackhole` | read-only inventory / isolated build |
| **`logrotate` in the target build** | package presence, directives, daily run, `copytruncate`, Flash space | W-15 |
| **W-02, W-10** | offload parameters and dnsmasq reload behaviour as standard DNS | test window |
| **R-05 — existing UDP sessions** | no approved behaviour on transition to `fallbackTag`; TCP rules do not transfer to UDP | technical check |
| **Exclusion of router traffic** | actual behaviour on AX3000T not confirmed; separately — risk of repeated capture of the Xray connection | read-only audit with separate permission |
| ~~**P6-01 server-selection controller/API boundary**~~ — **CLOSED 2026-12-22 by D-34/D-38** | Historical blocker: Xray v26.11.9 has no native two-fail/three-success thresholds, manual preferred failover/return, or automatic no-return memory; approved `api.services` allowed only `ObservatoryService`. Owner approved built-in `RoutingService` with only `GetBalancerInfo`/`OverrideBalancerTarget` callable by VPN Manager, literal IPv4 loopback listener and documented full-service exposure; override cleanup/fallback life cycle D-35; automatic selection D-36; no restart for runtime target changes | **Owner decision recorded; P6-01 removed as blocker.** REQ-205/REQ-206 remain mandatory implementation/verification requirements and final acceptance still depends on them. It does not block independent TPROXY/Policy/Transaction work; implementation is not authorized by this documentation task |
| **TV-01 br_netfilter/bridge path** | AX3000T read-only preflight observed `br_netfilter` absent; WSL2 namespace tests pass with bridge netfilter disabled in the isolated namespace; enabled bridge netfilter is refused (known TPROXY socket-orphan interaction); target packet path NOT TESTED; no sysctl changes allowed | read-only target packet-path verification; refuse enabled/incompatible bridge path without sysctl changes |
| **TV-02 Flow Offload compatibility** | source/defaults only; target software/hardware matrix NOT TESTED; no auto-disable | target compatibility matrix; refuse on unsafe bypass; warning only after detection |
| **TV-03 firewall4 INPUT/lifecycle** | fw4 source inspected; target INPUT/reload/restart/stop/flush NOT TESTED | target verification; refuse activation if INPUT drops TPROXY traffic without approved native integration |
| **TV-04 TPROXY target validation** | `kmod-nft-tproxy` not default; table `1000`/mark `0x1000`/priority `-145` proposals unverified on target | read-only occupancy/module/hook check; refuse on missing module/conflict |
| **TV-05 exact affected-flow termination** | `conntrack` 1.4.8-r1 interface known from package/source; target exact-filter termination NOT TESTED; not default-installed | target verification; refuse change if exact safe termination cannot be guaranteed; never global flush |

**Removed blockers (U9):** W-12 (Blocklists), W-14 (DNS↔device accuracy), P0-gate, `identity_fields` specification, inclusion of `Malware`/`Phishing`, manual-selection priority and `last_working_server`, negative DNS response TTL — the corresponding functions or mechanisms are excluded from the project, so the questions no longer block implementation.

**History:** U8 blockers are listed in reports No. 31 and No. 33; they concerned functions that do not exist in U9.

Other parameters (timeouts, limits, intervals) are **not blockers**: they are marked [Т] and are replaced by measured values without changing approved logic.

---

## 7. C3-15 — history and closure (not an open question)

> **Status: closed 24.11.2026 by owner decision (variant B).** The section is kept only as history; it is not an open contradiction.

| ID | Where | What the discrepancy was | Owner decision | Where it was applied |
|---|---|---|---|---|
| **C3-15** | D-02/REQ-032 (No. 14 §1.1, No. 17 §3) ↔ decision on OQ-13 of 24.11.2026 (No. 20 §2.1) | “2 failures” and “3 failures” described one event differently | **CLOSED by owner decision 24.11.2026, variant B:** 2 consecutive failures → server `DEGRADED` without failover; 3 consecutive failures → unavailable for failover and sequential switching by admin priority; a successful check resets the counter; return to `ACTIVE` only after 3 successful checks × 5 minutes and VPN/DNS/routing checks | D-02, REQ-032, REQ-029, §3 No. 20, §11 No. 20 and No. 23 aligned to variant B; no open wording “2 failures = failover” remains |

Other OQ-13 parameters with previously approved decisions do not conflict: the return threshold (three consecutive successful checks at 5-minute intervals) matches D-03; the prohibition on automatic PROXY→DIRECT on restore (OQ-12) concerns profile restoration and does not cancel the approved fallback under Spec §7 (OQ-13).

---

## 8. U9 technical checks (not owner questions)

| Item | Status | What to check | Where recorded |
|---|---|---|---|
| Xray version and fields | **not checked** | `observatory`, `probeUrl`/`probeURL` (decoder accepts both), `enableConcurrency`, `probeInterval`, four strategies, `fallbackTag`, outbound `blackhole` | No. 18 §7.2.1, No. 23 W-03 |
| Fail-closed configuration | **not checked** | G1–G7: catch-all rule, non-DIRECT default, absence of DIRECT rules for VPN traffic, `selector` composition | No. 18 §7.3.1, REQ-166, scenario 101 |
| gRPC observability listener | **not checked** | binding only to `127.0.0.1`, absence of IPv6/`0.0.0.0`, inaccessibility from LAN/WAN | No. 21 §4.2, REQ-168, scenarios 119–120 |
| Xray API service set | **approved by D-34; target/service availability NOT TESTED on built binary** | approved `api.services` are `ObservatoryService` and `RoutingService`; VPN Manager calls only `GetBalancerInfo`/`OverrideBalancerTarget`; literal loopback listener; service registration exposes all methods to local processes reaching loopback (accepted limitation); P6-01 closed by D-34/D-38; `ObservatoryService.GetOutboundStatus` exists as an existing read-only observation source for the D-47 option B | No. 21 §4.2, REQ-168, REQ-215/REQ-216, scenario 121, report 194 |
| `GetOutboundStatus` | **not checked** | response fields, empty result vs API error, behaviour with stopped listener | No. 21 §4.3, scenarios 122–124 |
| Semantics of `leastLoad` | **confirmed against source, not measured** | with standard parameters selection by available delay, `HealthPing` absent | No. 18 §7.2.1, OQ-15, scenarios 126–130 |
| Static generator checks | **not implemented** | G3 (113), G4 with prefix collisions (114), G5 with outbound existence (115), non-empty `subjectSelector` (110–111) | No. 18 §7.2/§7.3.1, REQ-166 |
| Manual/automatic selection mechanism | **checked against source, not on device; Task 188 correction D-46/D-47** | `Balancer.PickOutbound`: override bypasses `fallbackTag` and liveness; native strategies lack thresholds/return/sticky memory; `random`/`roundRobin` choose per connection and filter by Observatory only with `fallbackTag`; `leastPing`/`leastLoad` need observed alive candidates. Automatic selection is native only (no controller); manual backup/return and unavailable-override cleanup are not provided in v1 (D-47 Option B, CLOSED by Task 192) | No. 18 §7.4/§7.4.1, REQ-205/REQ-206/REQ-217/REQ-218, P6-02, scenarios 257–261/275/277/291 |
| DNS route with `FALLBACK_BLOCK` | **not checked** | router DNS and upstream `dnsmasq` outside Xray; DNS keeps working with `blackhole` | No. 18 §6.2, REQ-167, scenario 102 |
| Repeated capture of probes and tunnel | **not checked** | Xray's external connection to the server and probes must not enter interception | No. 18 §3.2, scenario 103 |
| Observatory observability | **not checked** | architectural source approved (OQ-14, variant B): gRPC `ObservatoryService` on loopback. `/debug/vars` and `metrics` are a **rejected historical alternative**, not the current variant | No. 21 §4.3, REQ-168, scenarios 119–121 |
| `leastLoad` vs `leastPing` | **not checked** | difference with ordinary `observatory`; honest label when absent | OQ-15, W-03 |
| Observatory cold start | **not checked** | before first results `random`/`roundRobin` consider outbounds available; `leastPing`/`leastLoad` do not | No. 18 §7.2.1, No. 20 §4 |
| Exact cycle periodicity | **not checked** | 300 s is a pause after completion of a probe set, not a strict interval between starts; upper estimate of record update interval — `probeInterval + 2 × max_probe_time` (concurrent) and `N × (probeInterval + max_probe_time)` (sequential) | No. 18 §7.2.1, No. 20 §7.2 |
| `SO_REUSEPORT` and second instance | **confirmed against source, not measured** | `SO_REUSEPORT` is set on the TCP listener; a second process with the same UID can occupy the same port; a port check does not exclude a race | No. 20 §8.1, scenario 137 |
| Failed rollback to last-good | **not checked** | repeated failure for the same reason; policy preserved; `ENGINE_DOWN` or `POLICY_EMERGENCY` when policy restoration fails; no unplanned DIRECT; `EMERGENCY_DIRECT` not set | No. 20 §8.2, scenarios 107, 108, 131, 233–239 |
| Observatory snapshot atomicity | **confirmed against source, not measured** | `GetObservation` returns `o.status` without locking; the response is not an atomic snapshot of the list | No. 21 §4.3, No. 20 §7.2 |
| Static checks of `api` | **not implemented** | `api.tag`, non-empty `api.listen`, only IPv4-loopback, valid port, unix socket prohibited, exactly one service, presence of `observatory` | No. 21 §4.2 item 9, REQ-168, scenarios 138–140 |
| Absence of the Observatory feature | **confirmed against source, not measured** | `ObservatoryService` without an `observatory` block leaves the dependency unresolved; `core.New` returns an error, the process does not start (panic not confirmed) | No. 18 §7.2.1, scenario 140 |
| Final gRPC deadline | **not checked** | approved 2 s for the whole call; `context.WithTimeout`; `deadline_exceeded` ≠ `unimplemented` ≠ process failure; no automatic retries | No. 12 §4.1, No. 20 §8.2, scenarios 141–142 |
| `grace` TTL | **value approved, not measured** | `grace = 2 s`; formulas remain calculated upper estimates | No. 20 §7.2, REQ-168, scenario 135 |
| `respawn 3600 5 5` | **value approved, behaviour verified against upstream** | order `threshold timeout retry`, counter reset when runtime ≥ 3600 s, respawn stops when `count > 5`, `instance.fail` | No. 20 §8.2, No. 21 §4.5, scenarios 144–145 |
| Delivery of the failure reason to the application | **not checked** | standard procd status/events in the target build; automatic receipt of the `commander.Start` error is not claimed | No. 20 §8.2, No. 21 §4.5 |
| Singleton through `flock` | **decision approved, implementation not checked** | single launcher, `LOCK_EX | LOCK_NB`, `/var/run/vpn-manager/xray.lock`, FD retained across `execve`, lock held by the Go process, directory permissions | No. 20 §8.1, REQ-172, scenarios 137, 146–152 |
| Xray PID file | **not checked** | used only for diagnostics; not a lock and does not prove the process is alive | No. 20 §8.1, scenario 150 |
| RPC methods `HandlerService` | **confirmed against source** | `ListInbounds` and `ListOutbounds` exist, `ListHandlers` is absent (`app/proxyman/command/command.proto`) | No. 23 scenarios 121, 133 |
| Open connections on fallback | **not checked** | transition to `fallbackTag` and return; connection migration is not promised | No. 20 §11, No. 23 |
| Exclusion of router traffic | **not checked** | router's own traffic does not go through the tunnel; standard routing | No. 18 §2, No. 23 §4.2 |
| `logrotate` | **not checked** | package, directives, daily run, `copytruncate`, Flash space, no Xray restart | No. 17 REQ-137, No. 23 W-15 |
| `crond` and auto-update schedule | **not checked** | standard scheduling mechanism available in the build | No. 17 REQ-134 |
| Standard rpcd ACL | **not checked** | client cannot call a privileged operation without rights | No. 12 §9, No. 23 W-11 |
| UDP support by the server | **not checked** | allowlist does not guarantee a tunnel; silent DIRECT must not occur | REQ-170, scenario 106 |
| UI intervals | **measured** | 2–5 / 5 / 5–10 / 30–60 s | W-13 |
| Device discovery: `/tmp/dhcp.leases` format and lease cache semantics | **confirmed against exact OpenWrt 25.12.6 source/docs; target lease read verified in `analysis/180`** | dnsmasq lease format expiry/mac/ip/hostname/client-id; a valid lease is cached and does not prove current presence | `analysis/11` §7.3, `analysis/175`; scenario 162 |
| Device discovery: `ip neigh` states and `ip-full` availability | **source-verified mechanism; `ip-full 6.18.0` present and target neighbours query verified on AX3000T (`analysis/180`)** | `REACHABLE` fresh; `STALE`/`PERMANENT`/`NOARP` hints only; `FAILED`/`INCOMPLETE` no positive | `analysis/11` §7.3–§7.4; scenarios 162–163 |
| Device discovery: hostapd/iwinfo ubus objects and read-only calls | **source-verified in OpenWrt 25.12.6; target Wi-Fi query verified on AX3000T (`analysis/180`)** | `hostapd.<iface>.get_clients` (`assoc`, `authorized`) and `iwinfo.devices`/`assoclist` via `rpcd-mod-iwinfo`; no CLI `iwinfo` required | `analysis/11` §7.3; scenarios 164, 170; `analysis/175` |
| Device discovery: bridge FDB optional package and parsing | **source-verified; `/sbin/bridge` absent on AX3000T, reported `not_installed`/`limited` (`analysis/180`)** | `bridge fdb show` dynamic LAN entries; absent tool is `not_installed` (`limited`), failure is `unavailable` | `analysis/11` §7.3; scenarios 165, 172; `analysis/175` |
| Device discovery: source failure vs empty result, duplicate/conflict resolution | **host tests executed; real partial source failure observed on AX3000T before the symlink fix; final state `limited` (`analysis/180`)** | one unavailable source forces `unknown` (not offline); successful empty ok; duplicate MAC one record; deterministic IP/hostname priority | `analysis/11` §7.4; scenarios 167–174; `analysis/177` |
| Device clock trust via NTP hotplug and reboot/restart expiry | **superseded by D-21 (2026-12-21)** | Temporary DIRECT removed completely; no clock trust, NTP hotplug handler, timer, expiry or SIGHUP wake path exists | `analysis/14` D-21; `analysis/11` §7.6; scenarios 185–199 not applicable |
| Device persistence flash-write count and migration | **host tests executed; target persistence/restart verified (`analysis/180`); router-side v1 migration and aggregate flash-write stress remain accepted residual risks (`analysis/14` §1.9)** | no write on dynamic refresh; batched new records; one write per persistent change; migration backup/fail-closed; audit failure rolls back device change | `analysis/13` §4.4, §9; scenarios 196–212; `analysis/177` |
| Device policy boundary and LuCI controls | **host view tests and real Chrome target browser verification executed (`analysis/180`); synthetic empty/degraded/limit states UI-only** | Device Manager desired state only; Policy Manager owns enforcement; LuCI uses only `vpnmanager.devices` four methods | `analysis/11` §7.7, §13.1; scenarios 179–184, 200–219; `analysis/177` |

**Historical U8 discrepancies** (C3-15, R-01…R-07, S1–S3, D0–D5, P0–P9) are preserved in reports No. 24–No. 33 and document No. 16 as history. They are not current: the corresponding levels and mechanisms are excluded or replaced (No. 18 §1).

---

## 9. U9 technical checks (cross-reference)

### 9.1 API and observability

| No. | Check | Source | Status |
|---|---|---|---|
| 1 | `api.listen` must be a non-empty IPv4 loopback literal `127.0.0.1:<port>`; empty value, `localhost`, IPv6, `0.0.0.0`, unix socket, invalid port and a service list different from exactly one `ObservatoryService` are rejected | No. 18 §7.2, No. 20 §8.2 | [Т] |
| 2 | Empty `subjectSelector` stops the Observatory cycle; a non-matching value gives the same result without a sign in the configuration | No. 18 §7.2 | [Т] |
| 3 | Prefix collisions in `subjectSelector`/`selector` capture foreign outbound | No. 18 §7.2 | [Т] |
| 4 | `probeUrl` availability through Xray on the target build | No. 18 §7.2 | [Т] |
| 5 | Actual HTTP probe time (5 s timeout) on the target build | No. 18 §7.2.1, No. 20 §7.2 | [Т] |
| 6 | `leastPing`/`leastLoad` behaviour before the first suitable results | No. 18 §7.2, scenario 116 | [Т] |
| 7 | Fate of already open connections on transition to `fallbackTag` | No. 18 §7.3.1, No. 20 §11 | [Т] |
| 8 | Completeness of interception (zones, interfaces, offload) | No. 18 §7.3.1, R3-07 | [Т] |
| 9 | gRPC listener on loopback, local access, response fields, error handling | No. 20 §3.1, §7.2, REQ-168 | [Т] |
| 10 | Sufficiency of the `grace` margin on the target build | No. 20 §7.2, scenario 135 | [Т] |
| 11 | Actual behaviour of `leastLoad` with standard Observatory | No. 18 §7.1, OQ-15 | [Т] |

### 9.2 Network and routing

| No. | Check | Source | Status |
|---|---|---|---|
| 1 | Standard mechanism for excluding router traffic (§2) | No. 18 §2 | [Т] |
| 2 | Tracing one connection to a server: leaves to WAN without an interception mark | No. 18 §2 | [Т] |
| 3 | Protection from repeated capture of Xray's external connection | No. 18 §2 | [Т] |
| 4 | IPv6 behaviour (outside v1, accepted risk) | No. 18 §7.3.1, R3-01 | [Т] |
| 5 | Sniffing mode for L3 domain rules (necessity, `routeOnly`/`destOverride`) | No. 18 §6 | [Т] |

### 9.3 Observability and diagnostics

| No. | Check | Source | Status |
|---|---|---|---|
| 1 | gRPC `GetOutboundStatus` response fields on the target build | No. 20 §3.1, REQ-168 | [Т] |
| 2 | Freshness computation: `last_try_time` vs `last_seen_time`, TTL formula | No. 20 §7.2 | [Т] |
| 3 | Mixed freshness: per-record assessment, not aggregated | No. 20 §7.2 | [Т] |
| 4 | Empty status list handling: `no_data`, not `unavailable` | No. 20 §7.2 | [Т] |
| 5 | `api_error` vs `ENGINE_DOWN` distinction on the target build | No. 20 §7.2, §8.2 | [Т] |

### 9.4 Server selection

| No. | Check | Source | Status |
|---|---|---|---|
| 1 | Actual behaviour of `leastLoad` with standard Observatory | No. 18 §7.1, OQ-15 | [Т] |
| 2 | `leastPing`/`leastLoad` before first suitable results | No. 18 §7.2, scenario 116 | [Т] |
| 3 | Manual override: narrowing `selector` preserves `fallbackTag` | No. 18 §7.4.1 | [Т] |
| 4 | Manual override: prefix collisions in pinned server tag | No. 18 §7.4.1, G4 | [Т] |
| 5 | Cold start: `random`/`roundRobin` consider unchecked outbound available | No. 18 §7.2 | [Т] |

### 9.5 State machine and recovery

| No. | Check | Source | Status |
|---|---|---|---|
| 1 | Xray start failure: detection via Xray Manager/launcher, not procd | No. 20 §8.2 | [Т] |
| 2 | Failed rollback to last-good: not declared successful | No. 20 §8.2, REQ-169 | [Т] |
| 3 | procd `respawn 3600 5 5`: behaviour on target build | No. 20 §8.2 | [Т] |
| 4 | D-16: unexpected Xray termination detection mechanism | No. 20 §8.3 | [Т] |
| 5 | D-16: no automatic restart, no retry, no watcher | No. 20 §8.3 | [Т] |
| 6 | D-16: policy preserved, fail-closed | No. 20 §8.3 | [Т] |
| 7 | Singleton lock: `/var/run/vpn-manager/xray.lock`, `flock`, FD without `FD_CLOEXEC` | No. 20 §8.1 | [Т] |
| 8 | Idempotence of rules: no duplicates on reapply | No. 20 §8.1 | [Т] |
| 9 | Xray restart does not remove policy: fail-closed | No. 20 §8.1, scenario 107 | [Т] |
| 10 | Last-good: stored on Flash, read on startup | No. 20 §8.1 | [Т] |
| 11 | `EMERGENCY_DIRECT`: only explicit latch, not automatic on Xray failure | No. 20 §2, REQ-169 | [Т] |

---

## 10. Current U9 conflict register

The following conflicts were introduced by the U9 actualization and are current. They are kept in addition to the historical register above. Headings C3.1…C3.14 are retained from the Batch 2A translation and are crosswalked to historical identifiers below.

### 10.1 Crosswalk: current conflicts ↔ historical identifiers

| Current heading | Historical counterpart | Note |
|---|---|---|
| C3.1 | related to C3-04 | U9 clarification of Quick Block vs actual UDP behaviour |
| C3.2 | new U9-only | Always DIRECT vs UDP allowlist |
| C3.3 | new U9-only | Always DIRECT vs profile rules |
| C3.4 | new U9-only | `direct_on_failure` vs Always DIRECT |
| C3.5 | new U9-only | `FALLBACK_BLOCK` vs standard DNS |
| C3.6 | new U9-only | `route_order` vs global order |
| C3.7 | new U9-only | manual server selection vs strategy |
| C3.8 | new U9-only | manual server selection vs subscription update |
| C3.9 | related to C3-14 | `FALLBACK_BLOCK` vs IPv6 |
| C3.10 | new U9-only | `FALLBACK_BLOCK` vs established connections |
| C3.11 | new U9-only | `FALLBACK_BLOCK` vs traffic outside interception |
| C3.12 | related to C3-19 | `leastPing`/`leastLoad` vs cold start |
| C3.13 | new U9-only | D-16 vs normal Xray stop |
| C3.14 | new U9-only | D-16 vs `vpnmand` crash |

### 10.2 Current conflict entries (C3.1…C3.14)

#### C3.1. “Block UDP” versus actual behaviour (closed by U9)

- **Conflict.** Earlier material treated “Block UDP” as blocking traffic; the U9 model makes UDP go DIRECT by default and allows only allowlist ports into the tunnel.
- **Resolution.** U9: UDP is not blocked by the firewall; “Block UDP” means “do not send UDP through the tunnel” (No. 18 §5). Ports not in the allowlist go DIRECT. Always DIRECT has priority over the allowlist.
- **Status.** Closed.

#### C3.2. Always DIRECT versus UDP allowlist

- **Conflict.** An Always DIRECT device has a UDP port that is in `udp.allowlist`.
- **Resolution.** L1 has priority: even if the port is in the allowlist, all traffic of an Always DIRECT device remains DIRECT (No. 18 §3, level L1). Dry Run shows the conflict (No. 18 §9).
- **Status.** Closed.

#### C3.3. Always DIRECT versus profile rules

- **Conflict.** A profile contains `proxy`/`direct` rules that match traffic of an Always DIRECT device.
- **Resolution.** L1 has priority over L3: Always DIRECT bypasses profile rules. Dry Run shows the conflict (No. 18 §9).
- **Status.** Closed.

#### C3.4. `direct_on_failure` versus Always DIRECT

- **Conflict.** The user enables `direct_on_failure=false` (`FALLBACK_BLOCK`) and expects all traffic to be blocked.
- **Resolution.** `direct_on_failure` applies only to traffic that in normal mode is intended for VPN. Always DIRECT, UDP outside the allowlist and router system traffic remain DIRECT. The UI does not write “all traffic is blocked” (No. 18 §7.3, §7.3.1, §12).
- **Status.** Closed.

#### C3.5. `FALLBACK_BLOCK` versus standard DNS

- **Conflict.** When all VPN servers are unavailable with `direct_on_failure=false`, does standard DNS stop working?
- **Resolution.** No: `dnsmasq` and router DNS are outside Xray (§2 of this document's U9 model), so DNS keeps working. Only intercepted VPN-intended traffic is blocked (No. 18 §6.2, §7.3.1). This depends on G1: router traffic must not be intercepted.
- **Status.** Closed as an architectural guarantee; the technical gate is G1 [Т].

#### C3.6. `route_order` versus global order

- **Conflict.** The user sets `route_order` so that a `proxy` rule is checked before Always DIRECT.
- **Resolution.** Legacy `route_order` changes only order inside one profile (L3) and never moves a rule above L1/L2. Phase 6 D-39 replaces grouped category order with one explicit ordered rule list, including per-rule BLOCK; the global sequence L1 → L2 → L3 → L4 is fixed (No. 18 §3).
- **Status.** Closed; Phase 6 refinement recorded in D-39 and `analysis/13` §4.5.

#### C3.7. Manual server selection versus strategy

- **Conflict.** The user pins one server and also has an automatic strategy selected.
- **Resolution.** Historical U9 resolution: manual selection and strategy were independent modes. Phase 6 D-34/D-46/D-47 supersede the “restrict selector to one server” mechanism: automatic selection is exact native strategy behavior; manual selection is a persistent preference with source-confirmed runtime override set/clear only; automatic backup/return and unavailable-override cleanup are not provided in v1 (D-47 Option B, CLOSED by Task 192); return to `auto` clears the override and restores the strategy (No. 18 §7.4).
- **Status.** Closed as historical conflict; D-47 is CLOSED by owner-approved Option B (Task 192).

#### C3.8. Manual server selection versus subscription update

- **Conflict.** The pinned server disappears after a subscription update.
- **Resolution.** The override is preserved if the selected server is found in the new set by exact match of the normalized connection configuration; if the server disappeared — `auto` mode and the selected strategy. Fuzzy matching is not used (No. 18 §7.4).
- **Status.** Closed.

#### C3.9. `FALLBACK_BLOCK` versus IPv6

- **Conflict.** With `direct_on_failure=false` does IPv6 traffic of clients get blocked?
- **Resolution.** IPv6 is outside v1: client IPv6 traffic is not intercepted and goes by standard routing. `FALLBACK_BLOCK` does not close this risk; it is accepted (No. 18 §7.3.1, R3-01).
- **Status.** Closed as a v1 limitation; risk remains accepted.

#### C3.10. `FALLBACK_BLOCK` versus established connections

- **Conflict.** On transition to `blackhole` are already open connections moved?
- **Resolution.** No: already established connections are not moved. Their fate is a technical check (No. 18 §7.3.1, No. 20 §7.1 item 3).
- **Status.** Open technical check [Т].

#### C3.11. `FALLBACK_BLOCK` versus traffic outside interception

- **Conflict.** Does `FALLBACK_BLOCK` block traffic that bypassed netfilter (offload of established flows)?
- **Resolution.** No: it blocks only intercepted VPN-intended traffic. Completeness of interception is a technical check (No. 18 §7.3.1, R3-07, W-02).
- **Status.** Open technical check [Т].

#### C3.12. `leastPing`/`leastLoad` versus cold start

- **Conflict.** The user expects protection from the first connection, but before the first Observatory cycle there are no suitable results.
- **Resolution.** `leastPing`/`leastLoad` do not work like `random` before suitable results; `fallbackTag` applies. This is shown as a limitation and verified by scenario 116 (No. 18 §7.2).
- **Status.** Closed as an accepted limitation; technical verification [Т].

#### C3.13. D-16 versus normal Xray stop

- **Conflict.** An unexpected termination of the child Xray process can be mistaken for a normal stop.
- **Resolution.** D-16 distinguishes them: unexpected termination moves the system to `DEGRADED/ENGINE_DOWN` with policy preserved; a normal stop is initiated by the user and moves the system to `DISABLED_BY_USER`/`STOPPING`. The lock and singleton exclude a race (No. 20 §8.3, §8.1).
- **Status.** Closed architecturally; technical implementation questions remain open [Т].

#### C3.14. D-16 versus `vpnmand` crash

- **Conflict.** Unexpected termination of Xray can be mistaken for a daemon crash.
- **Resolution.** D-16: `vpnmand` remains running, procd does not restart it. A `vpnmand` crash is a separate scenario (No. 71 §4, No. 20 §8.3) with respawn. Difference in parent/child roles (No. 20 §8.3).
- **Status.** Closed architecturally; technical implementation [Т].

---

## 11. Current U9 risk register

Batch 2A incorrectly reused historical identifiers R3-01…R3-11 for current risks. The historical identifiers above are the canonical ones and keep their original meaning. Current U9 risks are therefore recorded under the distinct prefix UR-01…UR-11. Where a current risk is the same subject as a historical risk, the historical identifier is cited as the counterpart.

### 11.1 Crosswalk: Batch 2A labels ↔ canonical identifiers

| Batch 2A label | Canonical identifier | Historical counterpart |
|---|---|---|
| R3-01 (IPv6 outside v1) | UR-01 | historical R3-01 (same subject) |
| R3-02 (repeated capture / loop) | UR-02 | R3-18 |
| R3-03 (incompleteness of interception) | UR-03 | R3-07, R3-16 |
| R3-04 (delayed failure detection) | UR-04 | none |
| R3-05 (Observatory selector collisions) | UR-05 | none |
| R3-06 (`probeUrl` availability) | UR-06 | none |
| R3-07 (`SO_REUSEPORT` and single instance) | UR-07 | none |
| R3-08 (observability of `FALLBACK_*`) | UR-08 | R3-20 |
| R3-09 (`leastLoad` label) | UR-09 | R3-19 |
| legacy Batch 2A label `R3-10` (D-16 detection mechanism; not historical R3-10) | UR-10 | none — historical R3-10 is the public DoH over port 443 limitation |
| R3-11 (`grace` and TTL margin) | UR-11 | none |

### 11.2 Current risk entries (UR-01…UR-12)

#### UR-01. IPv6 outside v1 (historical R3-01)

- **Risk.** Client IPv6 traffic is not intercepted and goes by standard routing; with `direct_on_failure=false` it is not blocked.
- **Mitigation.** Accepted by decision on specification §5. OpenWrt IPv6 settings are not changed. Documented as a v1 limitation.
- **Status.** Accepted risk, not a defect.

#### UR-02. Repeated capture (loop) (related to R3-18)

- **Risk.** Xray's external connection to the VPN server may enter its own transparent proxy, creating a loop.
- **Mitigation.** Mandatory technical check: trace one connection to a server and confirm it leaves to WAN without an interception mark. The exclusion mechanism is not chosen (No. 18 §2).
- **Status.** [Т], No. 23 §4.2.

#### UR-03. Incompleteness of interception (related to R3-07, R3-16)

- **Risk.** Zones, interfaces, established flows under offload may bypass netfilter.
- **Mitigation.** Technical check of completeness. `FALLBACK_BLOCK` does not guarantee blocking of such traffic (No. 18 §7.3.1).
- **Status.** [Т], R3-07, W-02.

#### UR-04. Delayed failure detection

- **Risk.** Instant failover is not possible: detection depends on the position of the failure relative to the Observatory cycle, HTTP probe time (5 s timeout) and the 300 s pause.
- **Mitigation.** Documented limitation. No promise of instant failover (No. 18 §7.2, No. 20 §11).
- **Status.** Accepted limitation.

#### UR-05. Observatory selector collisions

- **Risk.** `subjectSelector`/`selector` match tags by prefix: an empty or non-matching value stops the cycle; collisions capture foreign outbound; non-server outbound may be captured.
- **Mitigation.** Mandatory static check: the final candidate set must match the subscription server set exactly (G4). Empty `subjectSelector` is a configuration defect (No. 18 §7.2).
- **Status.** [Т], scenario 114.

#### UR-06. `probeUrl` availability

- **Risk.** The initial probe endpoint `http://cp.cloudflare.com/generate_204` may not be available through Xray on the target build.
- **Mitigation.** Technical check on the target build. `xray -test` is mandatory (No. 18 §7.2).
- **Status.** [Т].

#### UR-07. Xray `SO_REUSEPORT` and single instance

- **Risk.** `SO_REUSEPORT` allows a second Xray process to occupy the same port; port checking does not protect against a race.
- **Mitigation.** Lock contract: `/var/run/vpn-manager/xray.lock` with `flock(LOCK_EX | LOCK_NB)`, FD without `FD_CLOEXEC`, held for the whole Xray lifetime (No. 20 §8.1). PID file is diagnostics only.
- **Status.** [Т], scenarios 137, 142–146, 150–152.

#### UR-08. Observability of `FALLBACK_*` (related to R3-20)

- **Risk.** The application cannot directly observe Xray's actual selection; `FALLBACK_*` is a computed state.
- **Mitigation.** OQ-14 closed by variant B: local gRPC `ObservatoryService` on loopback. Publication rules separate observation and derived state (No. 20 §3.1, §7.2).
- **Status.** [Т], REQ-168.

#### UR-09. `leastLoad` label (related to R3-19)

- **Risk.** `leastLoad` with standard Observatory does not measure load or stability; describing it as “most stable” would be misleading.
- **Mitigation.** OQ-15 closed by variant A: label “selection by Xray's available estimate”. UI and diagnostics show the caveat (No. 18 §7.1).
- **Status.** Closed by variant A.

#### UR-10. D-16 detection mechanism

- **Risk.** The technical mechanism of detecting unexpected child Xray termination is not defined.
- **Mitigation.** Technical implementation questions remain open; the architectural contract (D-16) is fixed (No. 20 §8.3).
- **Status.** [Т], open technical questions.

#### UR-11. `grace` and TTL margin

- **Risk.** The `grace = 2 s` value may be insufficient if target-build overhead exceeds the remaining margin.
- **Mitigation.** Approved design value. If measured overhead exceeds the margin, a separate proposal with measurement results is prepared for the owner; the agent does not change the value (No. 20 §7.2, scenario 135).
- **Status.** [Т].

#### UR-12. Device discovery gaps, randomisation and source failure (related to historical R3-06)

- **Risk.** A device that has never appeared on the network cannot be discovered. MAC randomisation can create several records. DHCP leases, stale neighbour entries and dynamic bridge FDB entries do not prove current presence; Wi-Fi, neighbour and bridge-FDB availability can differ; an idle wired client may have no recent fresh observation; the optional `ip-bridge` tool may be absent; a source can fail.
- **Mitigation.** D-17…D-21 and `analysis/11` §7: MAC is identity; no automatic or manual merge (historical R3-06 “manual merging” is superseded); UI explains randomisation; strict discovery classification distinguishes fresh positive (authorized Wi-Fi association or REACHABLE neighbour), stale/supporting hint (including dynamic FDB, which ages out only after the kernel bridge timer), empty success and source failure; unavailable source yields `unknown`, never offline; request-driven refresh with no background polling; optional FDB absent is `limited`/`not_installed`, not a failure; Storage write-on-change only. Temporary DIRECT and its clock/timer risks are removed by D-21.
- **Status.** Phase 5 implemented, host-tested and target-verified within the `analysis/180` scope; accepted by the owner on 2026-12-21 (`analysis/14` §1.9) with retained residual verification risks (controlled dedicated-record mutation/audit, router-side v1 migration, real non-root accounts/live empty database, host-only fault injection, optional `bridge_fdb` absent). Temporary DIRECT scenarios 185–199 are superseded. No new daemon, timer service or merge mechanism is introduced.

---

## 12. Cross-document consistency

### 12.1 Consistency with approved decisions

| Decision | Source | Consistent with | Status |
|---|---|---|---|
| D-04 (v1 protocols) | No. 14 §1.1 | No. 18 §7, No. 20 §4 | Consistent |
| D-14 (state from signs) | No. 10 §5.2 | No. 20 §1, §2 | Consistent |
| D-15 (XTLS/Xray-core v26.11.9) | No. 14 §12 | No. 18 §7.2.1, No. 20 §7.2 | Consistent |
| D-16 (unexpected Xray termination) | No. 14 §13; refined by D-22/D-26 | No. 20 §8.3, No. 11 §5, No. 10 §16 | Consistent within refined scope: no restart, explicit recovery, configured DIRECT/block behavior |
| D-22…D-33 (Phase 6 closure) | No. 14 §1.13 | No. 10 §16, No. 11 §3/§4/§5/§10/§11, No. 17 §3/§16.1, No. 18, No. 20, No. 22, No. 23, ROADMAP, report 191 | Consistent; P6-01 closed by D-34/D-38 (historical scope preserved; REQ-205/REQ-206 remain mandatory for final acceptance); D-29/D-30/D-31 superseded in part by D-46/D-47/D-51 |
| D-34…D-45 (Task 187) and D-46…D-53 (Tasks 188/189) | No. 14 §1.13/§1.14 | No. 10, 11, 12, 13, 17, 18, 20, 21, 22, 23, 52, ROADMAP, AGENTS, reports 194/195 | Consistent after Task 194 closure; D-47 (Option B) and D-53 (Option A) CLOSED by Task 192 owner decisions; D-48 CLOSED for bundling (not approved; package-shipped seed eliminated) with only the initial `.dat` provisioning method remaining an owner decision; no hidden blocker |
| OQ-14 (variant B) | Owner decisions 27.11.2026; recorded in No. 17 REQ-168, No. 18 §7.1–§7.2, No. 20 §3.1/§7.2. The originating report No. 37 is not tracked in this repository | No. 18 §7.2, No. 20 §3.1, §7.2 | Consistent |
| OQ-15 (variant A) | Owner decisions 27.11.2026; recorded in No. 17 REQ-124/REQ-130, No. 18 §7.1, No. 20 §11. The originating report No. 37 is not tracked in this repository | No. 18 §7.1, No. 20 §11 | Consistent |
| D-17…D-21 (Device Manager, 2026-12-20/21) | No. 14 §1.8, §1.9 | No. 11 §7/§13.1, No. 12 §3.6/§6, No. 13 §4.4/§9, No. 17 §6, No. 18 §3–§4, No. 20 §6, implementation and tests | Consistent (implemented, target-verified within `analysis/180` scope, accepted by owner; residual risks retained) |
| Q-8 (orphaned Xray) | No. 14 §10 and No. 52 §8.2.1 | No. 20 §8.3 | Consistent |
| U9 (owner decisions 26.11.2026) | No. 16 | No. 17, No. 18, No. 20, No. 21 | Consistent |
| DNS Manager v1 scope (owner decision 2026-12-21) | No. 14 §1.11 | No. 10, 11, 12, 13, 17, 18, 20, 22, 52, ROADMAP, AGENTS, README | Consistent (Phase 7; historical DNS exclusion superseded) |

### 12.2 Consistency with scope

| Scope item | Source | Status |
|---|---|---|
| IPv6 outside v1 | No. 22 §5 | Consistent with No. 18 §7.3.1, R3-01 |
| Blocklists excluded | No. 22 §5 | Consistent: no Blocklists in No. 17, No. 18, No. 20 |
| DNS filtering absent (as approved v1 exclusion) | No. 22 §5 | Consistent: no DNS filtering/Blocklists in v1; DNS Manager is approved for Phase 7 (No. 18 §6) |
| No user blocking subsystem | No. 22 §5 | Consistent with D-39: no P4/User BLOCK, Quick Block or Blocklist subsystem; the approved per-rule L3 BLOCK action maps only to `blackhole` and is not a blocklist/whitelist/statistics feature (No. 18 §1/§3) |
| No own failover daemon/probe | No. 22 §5 | Consistent: Xray Observatory remains the only probe source; automatic selection is exact native Balancer/strategy behavior (D-46); manual mode uses only `GetBalancerInfo`/`OverrideBalancerTarget` within D-47; no derived controller, threshold, timer, parallel health daemon or own probe |
| No parallel geodata downloader/seed | No. 22 §5 | Consistent: native Xray updater only; D-48 CLOSED for bundling (not approved; package-shipped seed eliminated); initial `.dat` provisioning is explicit user-triggered Download or explicit local import/manual placement (Task 253/265); no automatic download, hidden seed/downloader/cron or automatic Apply |

### 12.3 Consistency between documents

| Check | Result |
|---|---|
| REQ identifiers preserved across No. 17 and cross-references | Consistent |
| State identifiers consistent between No. 18 and No. 20 | Consistent |
| `FALLBACK_DIRECT`/`FALLBACK_BLOCK` semantics consistent | Consistent |
| `direct_on_failure` default `true` consistent | Consistent |
| `FALLBACK_BLOCK` non-guarantees consistent with No. 18 §7.3.1 | Consistent |
| D-16 consistent with No. 14 §13 | Consistent |
| Device model: no groups/merge/profile assignment/Temporary DIRECT/automatic cleanup | Consistent across No. 11–13, 17–20, 22–23 and implementation; superseded IDs retained |
| Device discovery/persistence/API/UI/test traceability | Consistent: decisions D-17…D-21 → REQ-060…068/181–187 → No. 11 §7/§13.1 → No. 12/13 → scenarios 162–219 (host tests executed; target verification within `analysis/180` scope; residual risks retained under `analysis/14` §1.9) |
| OQ-14 variant B consistent across No. 18, No. 20, No. 21 | Consistent |
| OQ-15 variant A consistent across No. 18, No. 20, No. 21 | Consistent |

---

## 13. Open questions and unresolved technical items

### 13.1 Unresolved technical checks

All items listed in §9 remain [Т] and require verification on the target build (AX3000T). They are not resolved by this document.

### 13.2 Unresolved translation or source contradictions

None discovered during the Batch 2A corrective pass. If a contradiction is discovered later, it must be recorded here with exact source references rather than resolved by assumption.

### 13.3 DNS architecture open questions (Phase 6/7)

The following are unresolved DNS architecture and integration questions introduced by the owner decision recorded in `analysis/14` §1.11. Each has an impact and a closure condition. They are not approved requirements and must not be silently resolved.

| ID | Question | Impact | Closure condition | Affected phase |
|---|---|---|---|---|
| DQ-01 | **Base contract CLOSED 2026-12-21 by D-32/REQ-207; complete DNS integration contract CLOSED by D-53 Option A (Task 192).** Exact routing/DNS integration contract: Policy Manager owns and returns computed `DIRECT`/`PROXY` via `Decide(Context="dns")` with reason, policy generation, profile/rule and separate fallback/engine/WAN facts; `dns` context excludes UDP allowlist; DNS Manager consumes without duplicate classifier and uses typed `RequestInterception` for firewall needs; no DNS implementation or DNS-specific ubus methods in Phase 6; Phase 6 provides the stable effective client routing-class contract (`DIRECT`/`PROXY`) and does not implement router-global DNS policy, DNS interception or DNS redirection for router-originated traffic (router-originated traffic remains DIRECT); Phase 7 owns DNS policy/runtime | Closed; contract normative in `analysis/11` §3/§4 and `analysis/10` §16.8; D-53 Option A | Verified by traceability REQ-207 → scenario 270 and REQ-232; no Phase 7 implementation implied | Phase 6 → 7 |
| DQ-02 | DNS interception mechanism and platform-native capability assessment (OpenWrt 25.12.6 dnsmasq, firewall, nftables) | Determines whether a custom component is justified | Documented capability gap assessment against exact target versions | Phase 7 |
| DQ-03 | DNS cache ownership and isolation mechanism between policies | Prevents policy leakage | Specified and tested cache isolation | Phase 7 |
| DQ-04 | DNS fallback semantics independent of traffic fallback | Avoids silently inheriting `PROXY_FALLBACK_DIRECT` | Explicitly defined DNS failure behavior | Phase 7 |
| DQ-05 | Bootstrap resolution for VPN server and DNS upstream hostnames without dependency cycles | Prevents deadlocks during tunnel establishment | Bootstrap scenario tests pass | Phase 7 |
| DQ-06A | Client DoT policy: how DNS Manager handles client-originated DNS-over-TLS traffic, including interaction with the previously approved client DoT blocking policy | Existing DoT policy may be affected | Identify existing approved DoT policy; verify OpenWrt capabilities and exact target behavior; define enforcement, exceptions and failure behavior; add tests; obtain owner approval for any change | Phase 7 |
| DQ-06B | Client DoH policy: limits and supported enforcement mechanisms for client-originated DNS-over-HTTPS | Scope restriction; avoid overclaiming | Distinguish known DoH endpoints from arbitrary HTTPS; identify mechanisms and limitations; describe bypass/false-positive risks; define guarantees and non-guarantees; obtain owner approval | Phase 7 |
| DQ-07 | Exact ubus method names, states, ACL groups and persistent model fields for DNS Manager | API and data model completeness | Specified during Phase 7 without inventing methods early | Phase 7 |
| DQ-08 | DNS service health thresholds and retry policies | Avoid inventing numeric values | Defined with measurements, not guessed | Phase 7 |
| DQ-09 | **CLOSED by owner-approved D-53 Option A (Task 192).** **Xray internal routing DNS lookup policy (M-01; D-53).** Pinned v26.11.9 source shows Xray routing DNS lookups for `IPIfNonMatch`/`IpOnDemand` do not carry originating LAN client identity or effective routing class through `LookupIP(domain, dns.IPOption)`; therefore they are router-originated. Resolution: Phase 6 implements no router-global DNS policy, DNS interception or DNS redirection for router-originated traffic; router-originated traffic remains DIRECT; Phase 6 provides the stable effective client routing-class (`DIRECT`/`PROXY`) contract for Phase 7; DNS Manager in Phase 7 owns DNS policy/runtime and uses the approved Policy Manager interface. Option B is not selected | Closed by D-53 Option A; contract normative in `analysis/10` §16.8 and `analysis/11` §3 | Closed; traced by REQ-232 and scenario 280; Phase 7 implementation remains a separate authorized task | Phase 6 → 7 |

### 13.6 Phase 6 open items: server selection and target verification

| ID | Item | Evidence already available | What is missing | Why it matters | Smallest next verification/decision step | Blocks Phase 6 implementation or activation? |
|---|---|---|---|---|---|---|
| **P6-01** | Server-selection controller/API boundary for D-29/D-30/D-31 — **CLOSED 2026-12-22 by D-34/D-38** | Historical evidence: Xray v26.11.9 source has native strategies, prefix selector, unconditional `fallbackTag`, no thresholds/sticky/no-return; `RoutingService` override exists; previously only `ObservatoryService` was allowed. Owner approved built-in `RoutingService` (`GetBalancerInfo`/`OverrideBalancerTarget` only, literal loopback `127.0.0.1`, all-method exposure documented), override cleanup lifecycle D-35 and automatic selection D-36. Exact method/security checks updated in `analysis/11` §10, `analysis/12` §4.1, `analysis/10` §16.9, report `analysis/192` | Owner decision recorded; no remaining owner-decision blocker. REQ-205/REQ-206 remain mandatory for selection implementation and final Phase 6 acceptance; they do not block independent TPROXY/Policy/Transaction work. Historical report `analysis/191` retains its BLOCKED verdict | Selection implementation and tests 257–261, 274–277, 291 remain NOT TESTED until authorized implementation | **No longer blocks implementation by itself; final Phase 6 acceptance still requires all mandatory routing/selection requirements to pass** |
| **P6-02** | Manual preference observability/control gap — **CLOSED by owner-approved D-47 Option B (Task 192)** | Exact v26.11.9: `GetBalancerInfo` returns override and strategy principle target only, no liveness/timestamps; `PickOutbound` uses a non-empty override without a liveness check; empty target clears; override lost on restart. Owner-approved Option B for v1: manual mode is a runtime override set and cleared by explicit user action, cleaned on server removal, subscription change, config apply and Xray restart. Documented limitation: an override to an unavailable server can bypass `fallbackTag` until the user clears it. Automatic backup/return and unavailable-override cleanup are not provided in v1 (post-v1 TODO); Option A's custom manager-side controller is superseded/not selected (D-46 forbids it) | No unresolved owner decision; residual limitation documented; no guarantee of unavailable-override cleanup is claimed | Not an owner-decision blocker; manual override implementation and verification remain NOT TESTED until authorized (REQ-205/REQ-206/REQ-217, scenarios 257/258/275/291) |
| **P6-04** | Xray internal routing DNS lookup context — **CLOSED by owner-approved D-53 Option A (Task 192)** | Exact pinned v26.11.9: `app/router/router.go`, `features/routing/dns/context.go`, `app/dns/dns.go` show `LookupIP(domain, dns.IPOption)` with no client/session context; Xray internal routing DNS lookups are router-originated. Owner-approved Option A: Phase 6 does not implement router-global DNS policy, DNS interception or DNS redirection for router-originated traffic; router-originated traffic remains DIRECT; Phase 6 provides the stable effective client routing-class (`DIRECT`/`PROXY`) contract for Phase 7; DNS Manager in Phase 7 owns DNS policy/runtime and uses the approved Policy Manager interface. Option B is not selected | No unresolved owner decision; complete DNS integration contract closed at the architecture level (DQ-09 closed by D-53) | Not an owner-decision blocker; Phase 6 implementation remains NOT TESTED until authorized; Phase 7 DNS implementation remains a separate authorized task |
| **P6-03** | GeoIP/GeoSite initial installation bootstrap — **D-48 CLOSED for bundling (owner-approved, Task 192); initial provisioning method CLOSED by Task 253/265 (explicit user-triggered Download or explicit local import/manual placement)** | Approved UX: LuCI offers standard RoscomVPN dataset installation after explicit confirmation; native Xray updater is the only downloader. Exact v26.11.9 source: `app/geodata.New` rejects missing assets via `filesystem.ResolveAsset`/`os.Stat`; routing geodata matchers fail at startup when referenced files/codes are missing; cron has no immediate run/catch-up — Xray cannot download absent initial `.dat` files. D-48 decision: bundling initial `.dat` files is not approved; the package-shipped seed option is eliminated; no hidden seed/downloader is added | No owner decision remains for initial provisioning: the Task 253 assignment/record (`analysis/14` §23) authorizes the explicit user-triggered Download action (or explicit local import/manual placement); bundling and package-shipped seed remain eliminated; no automatic download or hidden bootstrap | The user-confirmed installation workflow cannot be delivered by Xray alone when one or both files are absent; GeoIP/GeoSite rules are unavailable until assets exist | Provisioning method resolved; explicit Download is implemented and host-tested (`analysis/265`); router-side download and Scenario 286 evidence remain NOT TESTED | Does not block the LuCI-confirmed installation workflow: explicit Download or local import/manual placement provides initial assets; D-49/Scenario 286 resource, reload and failure target evidence remains required separately |
| **TV-01** | `br_netfilter` state and bridged LAN traffic entering `inet` prerouting | OpenWrt 25.12.6 package feed/default config: `kmod-br-netfilter` not default; `/etc/sysctl.d/11-br-netfilter.conf` sets bridge-nf-call-* = 0; kernel docs on bridge netfilter; Task 196 AX3000T read-only preflight observed `br_netfilter` absent; WSL2 namespace tests prove routed `br-lan` traffic reaches TPROXY with bridge netfilter disabled in the isolated namespace; target packet path NOT TESTED | Read-only target packet-path proof on AX3000T using an isolated authorized client; no sysctl changes | Enabled bridge netfilter breaks TPROXY socket delivery (known socket-orphan interaction); L2-bridged frames not addressed to the router bypass IP interception; global sysctl changes are forbidden | Authorized read-only target packet-path check; preflight refuses enabled `br_netfilter` and accepts absent/disabled only for routed LAN traffic; no changes | **Blocks activation** if incompatible; enabled state refused; target packet path remains NOT TESTED |
| **TV-02** | Flow Offload compatibility with TPROXY | Task 200 D-54: both settings must be disabled for activation; target Flow Offload `1/1` → `0/0` via UCI + `fw4 check`/`fw4 reload` → restored `1/1` verified in persistent and runtime state (flowtable absent/restored) under test-only authorization; target TPROXY traffic matrix NOT TESTED | Software/hardware on/off with new/existing TCP, UDP allowlist, Always DIRECT, Follow routing and policy change; detection via UCI, `nft list flowtables`, conntrack `[OFFLOAD]` flags | Offloaded forwarded flows can bypass TPROXY/policy changes; unsafe activation could leak traffic | Authorized target test matrix (`analysis/23` 248–252); detect and refuse if unsafe bypass; D-54 refuses enabled/unknown state | **Blocks activation** when either setting enabled/unknown; never auto-disable; target activation matrix NOT TESTED |
| **TV-03** | firewall4 INPUT acceptance and lifecycle | Exact firewall4 `2025-03-17-b6e51575-r2`/commit `b6e5157527d361f99ad52eaa6da273cb0f2dfd59`: fw4 chains raw `-300`, mangle `-150`, dstnat `-100`, filter `0`; native `/usr/share/nftables.d/chain-pre/input/*.nft` extension confirmed in installed `fw4.uc`; Task 200 ships the exact mark-scoped admission file, Policy Manager refuses empty/drop/late/foreign-modified fw4, and isolated WSL2 namespace tests prove generated/active admission rule behavior; target admission-rule activation NOT TESTED (new build not installed) | TPROXY-delivered INPUT acceptance, behavior across reload/restart/stop/flush, external table removal detection/recovery | Separate table is not proof of survival; fw4 INPUT could drop TPROXY traffic; firewall stop can delete all tables | Authorized target test with one client and read-only nft counters; verify input path and lifecycle; no fw4 edits | **Blocks target activation verification** until new build is installed in an authorized window; generated/active rule logic host/namespace-verified, safe refusal enforced |
| **TV-04** | TPROXY target validation: module, table, fwmark, hook priority | `kmod-nft-tproxy` not in default target package list; project proposed table `1000`, mark `0x1000` and old priority `-150`; fw4 mangle tie at `-150`; target occupancy NOT TESTED | Presence of `kmod-nft-tproxy`, protocol/neighbour support, existing rules/tables/routes/marks, hook priority `-145` behavior, fw4 chain order | Missing module or occupied mark/table/hook causes apply failure or conflict; wrong priority can bypass/miss interception | Authorized read-only package/nft/ip inventory and `nft -c` validation; refuse on missing module/conflict | **Blocks activation** until module/table/mark/hook verified; package dependency belongs Phase 9 |
| **TV-05** | Exact affected-connection termination — **RETIRED/SUPERSEDED by D-56 (Task M-05, 2026-12-26)** | Historical evidence: OpenWrt 25.12.6 `conntrack` 1.4.8-r1 (`/usr/sbin/conntrack`, not default) has targeted `-D`; M05-Lab-01 proved raw `CTA_ID` compare-and-delete is not a strict identity guarantee (27/200 stale deletes removed a same-tuple replacement; Linux `CTA_ID` is a reusable 32-bit siphash pseudo-ID without generation identity); `conntrack 1.1.0` omits `CTA_ID`; tuple-only deletion cannot prove connection identity; Xray v26.11.9 has no active-connection termination API | No longer required in v1: existing connections are not terminated for policy application; no `conntrack` exact-filter tool or deletion mechanism is used | CTA_ID compare-and-delete and tuple-only deletion can over-delete unrelated/replacement flows; global flush breaks unrelated devices; termination is unnecessary for the approved connection-affinity model | None for v1; D-56 removes the mandate. Historical lab prototype remains unintegrated and is not to be repaired or extended | **No longer blocks activation/acceptance**; no termination, no global flush |
| **TV-06** | Connection-class conntrack mark ownership and target packet behavior | OpenWrt 25.12.6 `kmod-nf-conntrack` guarantees `CONFIG_NF_CONNTRACK_MARK=y`/`ZONES=y` (labels not required); exact fw4 commit `b6e51575` uses no `ct mark`; WSL2 kernel 6.18.58.1 isolated namespaces verify nft `ct mark` expressions, TCP/UDP class retention, BLOCK, NAT/untracked/repeated changes and foreign-mark refusal; target occupancy/packet path NOT TESTED | Target presence of conntrack-mark support, absence/refusal of foreign `ct mark` writers and real packet-class retention across policy changes on AX3000T | Foreign `ct mark` writers can overwrite project bits; missing mark support would make the mechanism fail; kernel-module/behavior mismatch could break affinity or fail closed | Authorized read-only target occupancy check and isolated-client packet proof in a later target window; preflight refuses missing support or foreign `ct mark`; never installs modules/packages | **Blocks target activation/acceptance verification** until target evidence exists; host/namespace evidence is not target verification |

**Task 196 implementation blocker resolved by Task 200 (not an owner decision on D-47/D-48/D-53).** The owner-approved Task 200 contract defines the Xray Manager-owned transparent inbound (`dokodemo-door`, `followRedirect`, TCP+UDP, `sockopt.tproxy`, wildcard IPv4, one fixed port `18081`) and the structured readiness snapshot (identity/start time, active config generation/hash, separate TCP/UDP socket and `IP_TRANSPARENT` results via `pidfd_open`/`pidfd_getfd`, snapshot identity/time). It is implemented in `internal/xray` and wired into the production `vpnmand` lifecycle with the real Policy Manager backend/coordinator replacing `policy.NewStub()`; no added capabilities or helpers are used, and unsupported/permission-denied/stale/partial evidence is UNKNOWN and refused. D-54 (both Flow Offload settings disabled, shared Dashboard warning, server-side refusal) and firewall4 native `chain-prepend/input` admission are implemented. Host, WSL2 race and isolated namespace tests pass, including real pinned Xray v26.11.9 readiness. AX3000T Flow Offload disable/verify/restore was performed under test-only authorization; target activation of the new product build and `TV-01`/`TV-04`/`TV-05` remain NOT TESTED because Task 200 §7 forbids package install/remove and no policy remains on the router (`analysis/206`).

DQ-02…DQ-08 remain Phase 7 concerns and do not block Phase 6. P6-01 is **CLOSED** by D-34/D-38; it originally affected REQ-205/REQ-206 and final Phase 6 acceptance only and no longer blocks independent TPROXY/Policy/Transaction work. **P6-02 is CLOSED by owner-approved D-47 Option B and P6-04 is CLOSED by owner-approved D-53 Option A (both Task 192)**; P6-02's manual-override bypass limitation is documented and automatic backup/return is not provided in v1; P6-04 closes the architecture-level DNS integration contract (DQ-09 closed). **P6-03/D-48 is CLOSED for bundling (not approved; package-shipped seed eliminated)**; initial provisioning is resolved by Task 253/265 as explicit user-triggered Download or explicit local import/manual placement, so it does not block the LuCI-confirmed GeoIP/GeoSite installation UX (assets must exist and be loaded before Xray startup). Automatic native selection and independent TPROXY/Policy/Transaction work are not blocked by these decisions. REQ-205/REQ-206 remain mandatory for final Phase 6 acceptance. TV-01…TV-04 and TV-06 block target activation verification until each is verified or its safe refusal path is enforced; TV-05 is retired by D-56 and no exact connection termination is required. TV-04/TV-06 preflight must refuse rather than install or assume.

### 13.7 Task 187/188 technical items (resolved by pinned source; remaining verifications and owner blockers)

| ID / item | Status and evidence | Remaining verification or accepted limitation |
|---|---|---|
| RoutingService override clear | **Verified pinned v26.11.9 source**: `OverrideBalancerTarget(target="")` is the de-facto clear; no dedicated clear RPC; `override.Clear()` internal only; `PickOutbound` checks non-empty override; invalid/unavailable targets accepted without validation; override lost on restart; `GetBalancerInfo` returns override + strategy principle target, no liveness/timestamps | Manual use limited to D-47 source-confirmed behavior; automatic backup/return and unavailable-override cleanup are not provided in v1 (D-47 Option B, Task 192); local-process exposure to all methods is accepted and documented (D-34) |
| Routing rule conditions / default | **Verified pinned v26.11.9 source**: AND across non-empty fields; OR within lists; first match; domain `full:`/`domain:`/`keyword:`/`regexp:`; geosite/geoip errors at startup; port ranges; network tcp/udp; source/local IP/port; process matching excludes LAN-client visibility; no rule match returns first configured outbound; empty-field rule rejected; duplicate condition groups of one type do not exist in flat Xray rules | Product model is bounded per D-39/D-52 (six required condition types for v1; duplicate condition groups of one type rejected; keyword/regexp/process/source IP/network condition excluded/deferred); generator must emit explicit catch-all/default and validate with pinned binary; no accidental first-outbound default |
| Sniffing/domainStrategy/DNS integration | **Verified pinned v26.11.9 source**: HTTP/TLS/QUIC sniffing; `routeOnly` uses sniffed domain for routing only; 200 ms TCP/QUIC sniff window; `getDomainStrategy` lowercases and maps only `ipifnonmatch`/`ipondemand`, every other value silently becomes `AsIs`; `Router.Init` receives the `dns.Client` feature; without a `dns` app the core injects `localdns` (system resolver); `IpOnDemand` attaches DNS before first pass, `IpIfNonMatch` second pass; lookup errors fall back; `skipDNSResolve` prevents recursion; unknown protocol/network no match | All three values remain supported (D-50); Phase 6 emits only `routing.domainStrategy`; top-level Xray `dns` section is reserved as sole Phase 7 DNS Manager ownership/extension point, no `dns` section in Phase 6; sniff failure/unknown domain falls to ordered rules/default; no DNS interception/DNS policy in Phase 6 |
| RoscomVPN artifacts/categories | **Verified live as of 2026-12-21**: repos, mutable release URLs, `.dat` files (~436,390 B geoip, ~68,403 B geosite), RoscomVPN-only category naming, unsigned `.sha256` sidecars (accepted limitation), CDN lag possible | Implementation must validate categories against loaded `.dat`/catalog and not assume `geoip:ru`/`geosite:google`; Task 192 decision: bundling not approved and package-shipped seed eliminated; initial provisioning method clarified by Task 253/265 (explicit user-triggered Download or explicit local import/manual placement; no automatic download); unsigned checksum sidecar remains an accepted limitation; re-check artifact SHA/size only when evidence is refreshed, not as a parallel updater |
| Native Xray geodata updater | **Verified pinned v26.11.9 source**: top-level `geodata {cron,outbound,assets}`; cron configurable (`@every` >=1m); no startup run/catch-up; HTTPS-only; 256 MiB post-decompression cap; 30 s read-idle timeout and 30 s TLS handshake timeout; **no total download deadline**; no free-space preflight; `SkipIfStillRunning`; sequential per-asset same-directory temp/backup swap; no checksum/signature/content validation; `reload()` calls both `IPReg.Reload` and `DomainReg.Reload` before combining errors and file rollback does not undo registry updates; no fsync; hard kill mid-swap can lose target; no status API/metrics/last-result; missing initial files fatal; logs only | VPN Manager configures schedule/URLs and reports only observable status; no parallel downloader/cron/updater; no stronger last-known-good/atomicity/deadline claim; target resource behavior NOT TESTED (scenario 286); D-48 bootstrap: bundling not approved; initial provisioning by explicit user-triggered Download or explicit local import/manual placement (Task 253/265) |
| HAPP ordering/schema | **Inspected official HAPP docs, `Happ-proxy/routing_generator` and live `routing.happ.su` builder on 2026-12-22**: flat arrays, `GlobalProxy` bool/`true`/`false`, `DirectSites/DirectIp/ProxySites/ProxyIp/BlockSites/BlockIp`, `RouteOrder` dash-joined group order string of `block`/`proxy`/`direct` (six permutations; repeats ignored; first matching group wins; group covers Sites+Ip), `DomainStrategy`, `Geoipurl`/`Geositeurl`, `LastUpdated`; stale `index.php` omits `RouteOrder`/`UseChunkFiles`; official default profile omits `RouteOrder` and secondary sources conflict on default | Importer maps GlobalProxy to explicit default with rules retained as exceptions; preserves declared RouteOrder group precedence by ordering expanded rules (never flattening); absent/unrecognized RouteOrder is flagged for explicit user attention/order rather than guessed; DNS/FakeDNS/UseChunkFiles excluded from Phase 6; unknown matcher syntax rejected/flagged |
| AX3000T geodata resources | Measured existing baseline: Xray RSS ~30.7–31.8 MB, `vpnmand` ~18.5 MB (Task 157); file sizes are not RAM. Overlay/temp/backup space, peak RAM/CPU during update/reload, low-memory/storage, live traffic impact, hard-kill recovery | **NOT TESTED on AX3000T**; bounded procedure/acceptance in scenario 286 and report `analysis/194`; no estimates fabricated; read-only preflight/monitoring allowed, no second updater |
| GeoIP/GeoSite bootstrap (Task 188) | **Verified pinned v26.11.9 source**: `app/geodata.New` rejects missing assets via `filesystem.ResolveAsset`/`os.Stat`; routing geodata matchers fail at startup when referenced files/codes are missing; cron has no immediate run/catch-up; Xray cannot download absent initial files | **Resolved by Task 192 and clarified by Task 265 (D-48):** bundling is not approved; initial provisioning is explicit user-triggered Download or explicit local import/manual placement; the package-shipped seed option is eliminated; no automatic download; rules unavailable until assets exist |
| Observatory cycle semantics (Task 188) | **Verified pinned v26.11.9 source** (`app/observatory/observer.go`): concurrent cycle launches probes, records each result on completion (`last_try_time` = completion time), waits for all results, then sleeps configured `probeInterval`; default 10 s when unset, product sets 300 s; HTTP/TLS 5 s timeout; any non-error HTTP response counts as success; failure sets `Alive=false`/`Delay=99999999`; single observation updates `Alive`; `GetObservation` returns status without freshness/staleness semantics | No two-failure/three-success threshold (D-46/D-51); wording uses consecutive successful cycles/configured interval, not exact five-minute timestamp intervals |

These items do not reopen D-34…D-45 except where Tasks 188/189 explicitly refine them (D-46…D-53). Unresolved target values remain NOT TESTED with safe refusal/limits where defined; P6-02 (Option B) and P6-04 (Option A) are CLOSED by Task 192; P6-03/D-48 is CLOSED for bundling (not approved; package-shipped seed eliminated), with only the initial `.dat` provisioning method remaining an owner decision. Residual parts remain scoped (manual override limitations, initial `.dat` provisioning, Phase 7 DNS implementation).

### DQ-06A — Client DoT policy

Define how DNS Manager handles client-originated DNS-over-TLS traffic, including the interaction with the previously approved client DoT blocking policy. Verify the available OpenWrt mechanisms and their side effects. Preserve the existing policy unless a concrete technical limitation requires an owner decision.

Closure conditions:

- Identify the existing approved DoT policy and its source.
- Verify the relevant OpenWrt capabilities and exact target-version behavior.
- Define enforcement, exceptions and failure behavior.
- Add test scenarios.
- Obtain owner approval for any change to the existing policy.

### DQ-06B — Client DoH policy

Define the limits and supported enforcement mechanisms for client-originated DNS-over-HTTPS. Do not claim that arbitrary DoH over HTTPS/443 can be reliably blocked without a specific, technically verified mechanism.

Closure conditions:

- Distinguish known DoH endpoints from arbitrary HTTPS traffic.
- Identify available mechanisms and their limitations.
- Describe bypass possibilities and false-positive risks.
- Define what the product can guarantee and what it cannot.
- Obtain owner approval for the final policy.

Do not automatically restore broad DoH blocking or introduce DPI, TLS interception or other new subsystems. Keep both questions assigned to Phase 7.

### 13.4 Superseded DNS-exclusion conflicts

The former DNS-exclusion conflicts (standard OpenWrt DNS as final v1 architecture; DNS Manager absent from architecture/API/model/scope; reminder-only DNS reconsideration) are superseded by the owner decision recorded in `analysis/14` §1.11. Historical documents retain their original evidence and meaning. No historical report is modified solely to eliminate text matches.

### 13.5 Remaining normative documents for translation

Documents 23, 52 and 71 remain for a subsequent translation batch (Task 77 Batch 3). Task 78 (historical documents) starts only after Task 77 is completed and accepted.

---

## 14. Acceptance criteria of this document

1. All conflicts listed in §2 and §10 are either closed or explicitly marked as open technical checks.
2. All risks in §3 and §11 are either accepted or marked [Т].
3. OQ-14 and OQ-15 are recorded as closed with their chosen variants.
4. No approved owner decision is presented as an unresolved question.
5. No unverified technical check is presented as passed.
6. All cross-references point to current sources (No. 14, No. 16, No. 18, No. 20, No. 22).
7. Resolved or excluded topics do not reappear as active v1 functionality.
8. History of U8 conflicts is preserved as replaced, not rewritten.
9. Original historical identifiers C3-01…C3-19, R3-01…R3-20 and OQ-01…OQ-15 remain recoverable with their meaning.
10. Batch 2A's reused R3 labels are not presented as canonical historical identifiers.
11. No code, build, package, router or network change is implied by this document.
12. The current U9 model remains normative; historical records do not override it.
13. Excluded features are not reintroduced as active v1 functionality.
14. D-04, D-15, D-16 and Q-8 source references are correct.
15. The malformed “No. 71 No. 20” reference is corrected to No. 71 §4 and No. 20 §8.3.
16. DQ-01 is closed by the D-32 contract; DQ-02…DQ-08 remain Phase 7; P6-01 is recorded as **CLOSED by D-34/D-38** (historical blocker preserved, no longer blocking independent Phase 6 work; REQ-205/REQ-206 remain mandatory for final acceptance); P6-02 (D-47 Option B) and P6-04 (D-53 Option A) are CLOSED by Task 192; DQ-09 is CLOSED by D-53 Option A; P6-03/D-48 is CLOSED for bundling (not approved; package-shipped seed eliminated), and initial provisioning is resolved by Task 253/265 as explicit user-triggered Download or explicit local import/manual placement; TV-01…TV-05 each include evidence, missing item, impact, next step and blocking level.
17. No target-only check is presented as PASS; safe refusal is defined for every TV gate. Task 188 source-verification matrix is report `analysis/194`; §13.7 keeps source-confirmed facts, accepted limitations, owner blockers and remaining verifications distinct.

---

## 15. Historical U9 conflict and risk registers from the Batch 2A commit

The Batch 2A commit contained U9 conflict entries C3.1…C3.14 and risk entries labelled R3-01…R3-11. Those entries are preserved above in §10 and §11 with corrected identifiers and cross-references. The Batch 2A commit's cross-reference table in §5.1 contained the following errors, which are corrected in §12.1:

1. D-04 was labelled as an Xray-selection decision and cited No. 14 §13. D-04 is the v1 protocol decision; its source is No. 14 §1.1.
2. D-15 cited No. 14 §13. Its canonical source is No. 14 §12.
3. D-16 correctly points to No. 14 §13 and is preserved.
4. Q-8 cited No. 14 §13. Q-8 (orphaned Xray / Refuse) is recorded in No. 14 §10 and applied in No. 52 §8.2.1.
5. OQ-14 and OQ-15 cited No. 14 §13. That section is D-16, not the OQ-14/OQ-15 closure source. The actual supporting sources are the owner decisions of 27.11.2026, recorded in No. 17 REQ-168/REQ-124/REQ-130, No. 18 §7.1–§7.2 and No. 20 §3.1/§7.2/§11; the originating report No. 37 is not tracked in this repository.
6. The phrase “No. 71 No. 20” in the D-16/`vpnmand`-crash discussion was malformed. The intended sources are No. 71 §4 (lifecycle contract) and No. 20 §8.3.
7. The Batch 2A risk labels R3-01…R3-11 reused historical identifiers R3-01…R3-11 for different current risks. This is corrected in §11.1 and §11.2.

No owner decision was invented to repair these references.

---

## 16. Translation and preservation note

This document is the corrected English successor of `analysis/21-conflicts-risks-open-questions.md` at commit `c3fff0d3d009b3699347b6d9cf0225a20c6f8b42`. It preserves the original historical identifiers and records, adds the current U9 conflict and risk registers, and corrects the cross-references listed in §15. It does not reintroduce excluded functionality as active v1 behaviour. The current U9 model in No. 18 and No. 20 remains normative.
