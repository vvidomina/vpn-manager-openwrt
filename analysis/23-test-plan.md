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
| Criterion | policy (Always DIRECT, UDP allowlist, balancer) is correct with offload **or** the need for a targeted exception is proven; global disable is not performed; no blocking levels |
| Rollback | restore offload settings; remove temporary rules; compare ruleset with snapshot |
| Risk | R3-07 |

### W-03. Observatory, strategies, and fallback (T-02) — U9 edition

**Goal:** confirm that standard Xray provides a consistent availability model without a custom health manager, and record fail-closed boundaries.
**Method:** read-only inventory of the Xray version; check support for `observatory`, `probeUrl`/`probeURL`, `enableConcurrency`, four strategies, `fallbackTag`, outbound `blackhole`; on an isolated build — configuration with several servers, `probeInterval: "300s"`; observation of the first and subsequent cycles; separate checks of `random`, `roundRobin`, `leastPing`, `leastLoad` and their actual differences; empty and mismatched `subjectSelector`; start without `observatory` with `fallbackTag` set; one server failing immediately after a successful check; all servers unavailable with `direct_on_failure=true` and `false`; server recovery and fate of open connections; cycle duration measurement on a large subscription (scenario 105); check of local gRPC `ObservatoryService.GetOutboundStatus`: listener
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

The window is not executed: there is no common event journal or ring Flash journal in v1. Logging is reduced to two Xray logs and is checked in W-15. The card is retained as U8 history.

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
| Goal | confirm package, directives, schedule, and location for rotation of two Xray logs |
| Method | read-only check of feed and installed package; on an isolated build — `daily` + `minsize`, `rotate 1`, `compress`, `copytruncate`; check `crond` startup; free-space control |
| Impact | flash write; on insufficient space — rotation error |
| Interruption | none |
| Criterion | package available in the official feed and installed as a dependency; rotation no more than once per day and only when threshold is exceeded; `size` is not used; Xray is not restarted; on insufficient space the log remains intact; threshold range confirmed |
| Rollback | restore rotation configuration and previous threshold |
| Risk | insufficient space; loss of part of records in the `copytruncate` window |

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
| T-09 | Logging (two Xray logs) | W-15 | not executed |
| T-10 | Backup/restore | W-08 | not executed |
| T-11 | Conntrack — **superseded U9** | not executed | not executed |
| T-12 | Flowtable | W-02 | not executed |
| T-13 | Subscriptions and auto-update | W-06 / stage 3 | not executed |
| T-14 | VPN states (including `FALLBACK_*`) | stage 3 + W-04/W-05 | not executed |
| — | `logrotate` of two Xray logs | W-15 | not executed |
| — | Router traffic exclusion | read-only audit (§4.2) | not executed |

**Removed:** W-12 (Blocklists), W-14 (DNS-to-device accuracy) — windows are not executed, functions excluded. **Also removed:** W-07 (ring journal) — there is no common event journal in v1; logging is checked by W-15.

## 6. Functional acceptance scenarios (without a separate window, stages 2–3) — **U8 history; current scenarios are in §9**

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
| 59 | Return from fallback: last working server available | `last_working_server` is used, not primary or the hig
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
| gRPC `ObservatoryService` | **not checked** | Xray version, loopback listener, service set, response fields | W-03 / scenarios 119–124 |
| `leastLoad` semantics and label | **not checked on device** | selection by available delay, absence of `burstObservatory`, honest UI text | W-03 / scenarios 126–130 |
| W-01 (IPv6) | **forbidden in v1** | not performed |
| Build, functional tests, tests on AX3000T | **not performed** | after documentation approval and separate permission |

**Removed in U9:** W-12 (Blocklists), W-14 (DNS↔device accuracy), P0 gate, `identity_fields` specification, inclusion of `Malware`/`Phishing`, manual-selection priority and `last_working_server` — corresponding functions or mechanisms do not exist in U9.

## 9. Current-architecture U9 scenarios (described, not executed)

Numbering continues the existing sequence; scenarios from previous editions related to excluded functions (Blocklists, Quick Block, P4, P0 subsystem, DNS Manager, custom failover) are considered historical and are not used for U9 acceptance.

| No. | Scenario | Expected result |
|---|---|---|
| 69 | Router’s own connection (subscription update, probe) | not intercepted, follows normal OpenWrt routing |
| 70 | Client device with VPN | traffic goes through the balancer with the selected strategy |
| 71 | Always DIRECT | traffic DIRECT, tunnel not used, DNS shared |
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
| 84 | Manual override | only the pinned server used; others not tried |
| 85 | Pinned server down | with override via narrowing `selector` the strategy yields no candidate and `fallbackTag` fires (DIRECT or `blackhole` per `direct_on_failure`); other servers not tried; Xray runtime override not used (No. 18 §7.4.1, scenario 109) |
| 86 | Return to automatic mode | selected strategy applies |
| 87 | Successful subscription update with manual override | server present in new subscription — override preserved and points to new `srv_id`; server absent — mode `auto` |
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

Numbering continues §9. Each scenario includes preconditions, actions, expected result, diagnostic signs and status. **None was executed**; W windows were not started.

**Unified status format (clarified after U9-H3 review).** For all scenarios 101–152 one record is used: `**not executed** [Т]`. The first part states that the scenario was not run; `[Т]` denotes a technical-check requirement, not a successful test. Statuses `PASS` and equivalents are not used for any scenario. Scenarios 109–118 added from independent U9-H review (U9-H1); scenarios 119–130 from OQ-14 (variant B) and OQ-15 (variant A), report No. 37; scenarios 131–136 from review No. 38 (U9-H2, report No. 39); scenarios 137–141 from independent U9-H2 review (U9-H3, report No. 41); scenarios 142–152 from four owner decisions (gRPC deadline 2 s, `grace` 2 s, `respawn 3600 5 5`, singleton via `flock`) and task No. 46 (report No. 43).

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

#### 109. Manual override and failure of the pinned server

| Field | Value |
|---|---|
| Preconditions | VPN active; one server pinned; balancer config with `selector` containing only the pinned server tag; `direct_on_failure=false` |
| Actions | check config: composition of `selector`, absence of `SetOverrideTarget` calls; take down the pinned server; wait for Observatory cycle; send a new VPN-intended flow; repeat with `direct_on_failure=true`; check that other servers are not selected |
| Expected result | with `false` the flow does not go DIRECT and is rejected; other servers not used; with `true` standard DIRECT from `fallbackTag` applies; the local Xray API for override is not required |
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
| Preconditions | client DNS is standard router DNS (No. 18 §6.1); then port 53 added to `udp.allowlist` |
| Actions | before enabling allowlist check client UDP/53 to external resolver (expected L2 DIRECT); add 53 to allowlist; repeat; separately check router DNS and `dnsmasq`; check with unavailable servers and `direct_on_failure=false` |
| Expected result | without allowlist UDP/53 goes DIRECT; with allowlist — to VPN balancer under general UDP policy; no hidden DNS-port exception; router DNS (`dnsmasq`) unaffected |
| Success signs | UDP/53 route changes only when allowlist changes; router DNS works in both cases |
| Failure signs | UDP/53 always excluded regardless of allowlist; router DNS stops working; separate DNS rule appears |
| Status | **not executed** [Т] |
| Related | REQ-150–REQ-153; No. 18 §5/§6.1 |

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
| Expected result | connections from LAN/WAN rejected or time out; firewall rule for port ab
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
#### 131. Listener bind error before Xray start

| Field | Value |
|---|---|
| Preconditions | two independent cases: **A** — port from `api.listen` occupied by listener **without** `SO_REUSEPORT` (ordinary process); **B** — port occupied by listener **with** `SO_REUSEPORT` (for example another Xray instance of same UID). In both: last-good configuration exists; `intent=enabled` |
| Actions | case A: start Xray with config; check process exit code, stderr/log, `xray -test`; check that last-good config and policy are not replaced; check `status`/events. Case B: start Xray; check whether both processes bind the same port; send controlled request; check listener owner and port owner; check `status`/events; check that no second instance is used |
| Expected result | case A: process does not start, error recorded, last-good preserved, `intent=enabled` remains, state not `ACTIVE`, no automatic DIRECT. Case B: both bind the same port; the second instance is not considered primary; ownership ambiguity recorded; no silent use of the second process; `status` shows `api_error` or `engine_down`, not `ok`; no automatic DIRECT |
| Success signs | case A: nonzero exit code, clear error, unchanged last-good, no application of new config. Case B: both owners visible, ambiguity recorded, no successful use of the second instance, no DIRECT |
| Failure signs | case A: error hidden; new config applied despite failure; `intent` reset; state becomes `ACTIVE`. Case B: second instance used silently; ambiguity not recorded; DIRECT arises |
| Status | **not executed** [Т] |
| Related | REQ-169, REQ-135; No. 20 §7.2; scenario 133 |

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

#### 133. Xray stopped: `ENGINE_DOWN`, not `api_error`

| Field | Value |
|---|---|
| Preconditions | VPN active; Xray running; then Xray stopped |
| Actions | stop Xray; attempt `GetOutboundStatus` (expected transport error); check `status` and Dashboard; send controlled flow; restart Xray |
| Expected result | `observability=error`, `error_code=connection_refused` or equivalent; `ENGINE_DOWN` set; traffic stopped or rejected; after restart — `ok` |
| Success signs | engine failure recorded; traffic not declared working; after restart state restored |
| Failure signs | `api_error` instead of `ENGINE_DOWN`; traffic declared working; state not restored |
| Status | **not executed** [Т] |
| Related | REQ-168, REQ-169; No. 20 §7.2; scenario 123 |

#### 134. `api.listen` on `0.0.0.0`

| Field | Value |
|---|---|
| Preconditions | config with `api.listen: "0.0.0.0:<port>"`, Xray running |
| Actions | inspect listening sockets; attempt connection from LAN and WAN; check firewall rules |
| Expected result | listener on `0.0.0.0`; connections from LAN and WAN succeed (if no firewall); firewall may block, but config is defective |
| Success signs | defect detected by static check; no use of such config |
| Failure signs | defect not detected; config applied; listener accessible from network |
| Status | **not executed** [Т] |
| Related | REQ-168; No. 21 §4.2; scenario 119 |

#### 135. Stale data (TTL)

| Field | Value |
|---|---|
| Preconditions | API available; `last_try_time` older than TTL; several servers |
| Actions | call `GetOutboundStatus`; compare `last_try_time` with current time; check `stale` flag; check diagnostics |
| Expected result | `stale=true` if `last_try_time` older than TTL; `stale=false` otherwise; values shown with caveat |
| Success signs | stale correctly determined; no false positives/negatives |
| Failure signs | stale always false or always true; caveat absent |
| Status | **not executed** [Т] |
| Related | REQ-090; No. 20 §7.2; scenario 129 |

#### 136. `no_candidate` ≠ `no_data`

| Field | Value |
|---|---|
| Preconditions | API returns empty list but Xray is alive; or API returns records but no candidate matches |
| Actions | call `GetOutboundStatus`; check `status` and Dashboard; compare with `no_data` case |
| Expected result | `no_candidate` when records exist but no candidate; `no_data` when list empty; states distinct |
| Success signs | states distinguishable; no conflation |
| Failure signs | `no_candidate` and `no_data` mixed; wrong state shown |
| Status | **not executed** [Т] |
| Related | REQ-090, REQ-168; No. 20 §7.2; scenario 129 |

#### 137. `connect_timeout` and `probe_interval` at boundary values

| Field | Value |
|---|---|
| Preconditions | config with `connect_timeout` and `probe_interval` at minimum/maximum values |
| Actions | build config; run `xray -test`; start Xray; measure probe duration; check timeout behavior |
| Expected result | values within approved range; Xray accepts config; probes time out as configured |
| Success signs | `xray -test` passes; measured timeout matches config |
| Failure signs | config rejected; timeout not enforced; values outside range |
| Status | **not executed** [Т] |
| Related | REQ-130, REQ-131; No. 18 §7.2 |

#### 138. `enableConcurrency` false: sequential probes

| Field | Value |
|---|---|
| Preconditions | config with `enableConcurrency: false`; several servers |
| Actions | start Xray; measure cycle duration; check CPU usage; compare with `true` case |
| Expected result | probes run sequentially; cycle duration = sum of probe durations; CPU lower |
| Success signs | cycle duration matches sum; no concurrency |
| Failure signs | probes overlap; cycle shorter than sum; concurrency despite false |
| Status | **not executed** [Т] |
| Related | REQ-130, REQ-131; No. 18 §7.2 |

#### 139. `subjectSelector` with special characters

| Field | Value |
|---|---|
| Preconditions | server tags containing special characters (dots, hyphens) |
| Actions | build config; check selector matching; verify no regex injection |
| Expected result | selector matches exact tags; no unintended matches |
| Success signs | exact match only; no regex behavior |
| Failure signs | partial match; regex injection possible |
| Status | **not executed** [Т] |
| Related | G4; REQ-166; No. 18 §7.2 |

#### 140. Empty subscription (0 servers)

| Field | Value |
|---|---|
| Preconditions | subscription update returns 0 servers; last-good set exists |
| Actions | trigger update; check state; verify last-good preserved |
| Expected result | previous set preserved in full; no empty config applied; state unchanged |
| Success signs | last-good intact; no apply of empty set |
| Failure signs | empty config applied; state broken; crash |
| Status | **not executed** [Т] |
| Related | REQ-088, REQ-089; No. 20 §2.2 |

#### 141. Concurrent subscription updates

| Field | Value |
|---|---|
| Preconditions | two update requests arrive simultaneously |
| Actions | trigger both; check responses; verify no corruption |
| Expected result | second request → `VM_ERR_BUSY` with `retry_after`; first completes; no corruption |
| Success signs | busy error; retry_after present; data consistent |
| Failure signs | both proceed; corruption; crash |
| Status | **not executed** [Т] |
| Related | REQ-018, REQ-019; No. 20 §2.2 |

#### 142. gRPC deadline 2 s

| Field | Value |
|---|---|
| Preconditions | config with gRPC deadline 2 s; Xray running; slow server |
| Actions | call `GetOutboundStatus` with slow server; measure response time; check timeout |
| Expected result | call completes within 2 s or times out; no hang |
| Success signs | response within deadline or clean timeout |
| Failure signs | hang; no timeout; crash |
| Status | **not executed** [Т] |
| Related | REQ-168; No. 20 §7.2 |

#### 143. `grace` 2 s

| Field | Value |
|---|---|
| Preconditions | Xray with `grace` 2 s; shutdown signal sent |
| Actions | send SIGTERM; measure shutdown time; check connections |
| Expected result | graceful shutdown within 2 s; connections closed cleanly |
| Success signs | shutdown within grace; no abrupt kill |
| Failure signs | hang beyond grace; abrupt termination; connection leak |
| Status | **not executed** [Т] |
| Related | REQ-169; No. 20 §7.2 |

#### 144. `respawn 3600 5 5`

| Field | Value |
|---|---|
| Preconditions | procd config with `respawn 3600 5 5`; Xray crashes repeatedly |
| Actions | crash Xray 6 times; check procd behavior; verify respawn stops after 5 attempts in 3600 s |
| Expected result | procd respawns up to 5 times in 3600 s, then stops; state reflects failure |
| Success signs | respawn count ≤5 per 3600 s; state shows failure |
| Failure signs | infinite respawn; no limit; crash loop |
| Status | **not executed** [Т] |
| Related | REQ-169; No. 52 §7 |

#### 145. Singleton via `flock`

| Field | Value |
|---|---|
| Preconditions | two vpnmand instances started |
| Actions | start second instance; check lock file; verify refusal |
| Expected result | second instance refuses to start; error recorded; no duplicate |
| Success signs | lock prevents second instance; clear error |
| Failure signs | both start; duplicate processes; lock not checked |
| Status | **not executed** [Т] |
| Related | REQ-135; No. 52 §7 |

#### 146. `xray -test` on valid config

| Field | Value |
|---|---|
| Preconditions | valid generated config |
| Actions | run `xray -test`; check exit code and output |
| Expected result | exit code 0; no errors; config accepted |
| Success signs | exit 0; no warnings |
| Failure signs | nonzero exit; errors; config rejected |
| Status | **not executed** [Т] |
| Related | REQ-166; No. 18 §7.3.1 |

#### 147. `xray -test` on invalid config

| Field | Value |
|---|---|
| Preconditions | config with syntax error |
| Actions | run `xray -test`; check exit code and error message |
| Expected result | nonzero exit; clear error message; config rejected |
| Success signs | nonzero exit; error identifies problem |
| Failure signs | exit 0; no error; invalid config accepted |
| Status | **not executed** [Т] |
| Related | REQ-166; No. 18 §7.3.1 |

#### 148. Config with missing `outbounds[0]`

| Field | Value |
|---|---|
| Preconditions | config with empty outbounds array |
| Actions | run `xray -test`; check rejection |
| Expected result | config rejected; error about missing outbound |
| Success signs | nonzero exit; clear error |
| Failure signs | accepted; no error |
| Status | **not executed** [Т] |
| Related | G1; REQ-166; No. 18 §7.3.1 |

#### 149. Config with DIRECT as `outbounds[0]`

| Field | Value |
|---|---|
| Preconditions | config with DIRECT as first outbound |
| Actions | run `xray -test`; check behavior |
| Expected result | config may be syntactically valid but violates G1; static check must reject |
| Success signs | static check rejects; no apply |
| Failure signs | accepted and applied; G1 violated |
| Status | **not executed** [Т] |
| Related | G1; REQ-166; No. 18 §7.3.1 |

#### 150. Config with `balancerTag` referencing nonexistent outbound

| Field | Value |
|---|---|
| Preconditions | config with balancer referencing tag not in outbounds |
| Actions | run `xray -test`; check rejection |
| Expected result | config rejected; error about missing outbound |
| Success signs | nonzero exit; clear error |
| Failure signs | accepted; runtime error or silent failure |
| Status | **not executed** [Т] |
| Related | G5; REQ-166; No. 18 §7.3 |

#### 151. Config with `fallbackTag` referencing nonexistent outbound

| Field | Value |
|---|---|
| Preconditions | config with fallbackTag not in outbounds |
| Actions | run `xray -test`; check rejection |
| Expected result | config rejected; error about missing outbound |
| Success signs | nonzero exit; clear error |
| Failure signs | accepted; fallback never fires; silent failure |
| Status | **not executed** [Т] |
| Related | G5; REQ-166; No. 18 §7.3 |

#### 152. Config with empty `subjectSelector` but valid otherwise

| Field | Value |
|---|---|
| Preconditions | config with empty subjectSelector; all other fields valid |
| Actions | run static validation; check rejection |
| Expected result | static check rejects before `xray -test`; clear error about empty selector |
| Success signs | rejected by generator; no need for Xray |
| Failure signs | passes to Xray; Xray warning only; not caught |
| Status | **not executed** [Т] |
| Related | G4; REQ-166; No. 18 §7.2 |
