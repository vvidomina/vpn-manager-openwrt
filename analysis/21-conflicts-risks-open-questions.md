# Document 21. Conflicts, Risks and Open Questions (U9)

Date: 26.11.2026 (U9 revision).
Status: **[У]** consolidated, subject to technical verification. There are no open owner questions in U9: OQ-14 is closed by variant B (local gRPC `ObservatoryService` on `127.0.0.1`), OQ-15 by variant A (“`leastLoad` — selection by Xray's available estimate”); the closed variants are recorded in §4.3 and §4.4. Technical checks remain [Т].

Purpose: a single register of conflicts between requirements, technical risks and open questions. Updated only through explicit owner decisions or technical checks; an “open question” is not closed by an assumption of the author.

**What was removed from the register:** conflicts related to Blocklists, P0, DNS filtering and `https-dns-proxy`, `last_working_server`, failback and server health, per-device UDP modes and Quick Block, “server health” as an entity. These functions are excluded from U9 and do not need resolution.

---

## 1. Conflicts between requirements

### C3.1. “Block UDP” versus actual behavior (closed by U9)

- **Conflict.** Earlier material treated “Block UDP” as blocking traffic; the U9 model makes UDP go DIRECT by default and allows only allowlist ports into the tunnel.
- **Resolution.** U9: UDP is not blocked by the firewall; “Block UDP” means “do not send UDP through the tunnel” (No. 18 §5). Ports not in the allowlist go DIRECT. Always DIRECT has priority over the allowlist.
- **Status.** Closed.

### C3.2. Always DIRECT versus UDP allowlist

- **Conflict.** An Always DIRECT device has a UDP port that is in `udp.allowlist`.
- **Resolution.** L1 has priority: even if the port is in the allowlist, all traffic of an Always DIRECT device remains DIRECT (No. 18 §3, level L1). Dry Run shows the conflict (No. 18 §9).
- **Status.** Closed.

### C3.3. Always DIRECT versus profile rules

- **Conflict.** A profile contains `proxy`/`direct` rules that match traffic of an Always DIRECT device.
- **Resolution.** L1 has priority over L3: Always DIRECT bypasses profile rules. Dry Run shows the conflict (No. 18 §9).
- **Status.** Closed.

### C3.4. `direct_on_failure` versus Always DIRECT

- **Conflict.** The user enables `direct_on_failure=false` (`FALLBACK_BLOCK`) and expects all traffic to be blocked.
- **Resolution.** `direct_on_failure` applies only to traffic that in normal mode is intended for VPN. Always DIRECT, UDP outside the allowlist and router system traffic remain DIRECT. The UI does not write “all traffic is blocked” (No. 18 §7.3, §7.3.1, §12).
- **Status.** Closed.

### C3.5. `FALLBACK_BLOCK` versus standard DNS

- **Conflict.** When all VPN servers are unavailable with `direct_on_failure=false`, does standard DNS stop working?
- **Resolution.** No: `dnsmasq` and router DNS are outside Xray (§2), so DNS keeps working. Only intercepted VPN-intended traffic is blocked (No. 18 §6.1, §7.3.1). This depends on G1: router traffic must not be intercepted.
- **Status.** Closed as an architectural guarantee; the technical gate is G1 [Т].

### C3.6. `route_order` versus global order

- **Conflict.** The user sets `route_order` so that a `proxy` rule is checked before Always DIRECT.
- **Resolution.** `route_order` changes only the order of non-blocking categories inside one profile (L3). It cannot move a rule above L1/L2. The global sequence L1 → L2 → L3 → L4 is fixed (No. 18 §3).
- **Status.** Closed.

### C3.7. Manual server selection versus strategy

- **Conflict.** The user pins one server and also has an automatic strategy selected.
- **Resolution.** Two independent modes: manual override restricts the balancer to the selected server; return to `auto` restores the strategy. They are not combined into one list (No. 18 §7.4).
- **Status.** Closed.

### C3.8. Manual server selection versus subscription update

- **Conflict.** The pinned server disappears after a subscription update.
- **Resolution.** The override is preserved if the selected server is found in the new set by exact match of the normalized connection configuration; if the server disappeared — `auto` mode and the selected strategy. Fuzzy matching is not used (No. 18 §7.4).
- **Status.** Closed.

### C3.9. `FALLBACK_BLOCK` versus IPv6

- **Conflict.** With `direct_on_failure=false` does IPv6 traffic of clients get blocked?
- **Resolution.** IPv6 is outside v1: client IPv6 traffic is not intercepted and goes by standard routing. `FALLBACK_BLOCK` does not close this risk; it is accepted (No. 18 §7.3.1, R3-01).
- **Status.** Closed as a v1 limitation; risk remains accepted.

### C3.10. `FALLBACK_BLOCK` versus established connections

- **Conflict.** On transition to `blackhole` are already open connections moved?
- **Resolution.** No: already established connections are not moved. Their fate is a technical check (No. 18 §7.3.1, No. 20 §7.1 item 3).
- **Status.** Open technical check [Т].

### C3.11. `FALLBACK_BLOCK` versus traffic outside interception

- **Conflict.** Does `FALLBACK_BLOCK` block traffic that bypassed netfilter (offload of established flows)?
- **Resolution.** No: it blocks only intercepted VPN-intended traffic. Completeness of interception is a technical check (No. 18 §7.3.1, R3-07, W-02).
- **Status.** Open technical check [Т].

### C3.12. `leastPing`/`leastLoad` versus cold start

- **Conflict.** The user expects protection from the first connection, but before the first Observatory cycle there are no suitable results.
- **Resolution.** `leastPing`/`leastLoad` do not work like `random` before suitable results; `fallbackTag` applies. This is shown as a limitation and verified by scenario 116 (No. 18 §7.2).
- **Status.** Closed as an accepted limitation; technical verification [Т].

### C3.13. D-16 versus normal Xray stop

- **Conflict.** An unexpected termination of the child Xray process can be mistaken for a normal stop.
- **Resolution.** D-16 distinguishes them: unexpected termination moves the system to `DEGRADED/ENGINE_DOWN` with policy preserved; a normal stop is initiated by the user and moves the system to `DISABLED_BY_USER`/`STOPPING`. The lock and singleton exclude a race (No. 20 §8.3, §8.1).
- **Status.** Closed architecturally; technical implementation questions remain open [Т].

### C3.14. D-16 versus `vpnmand` crash

- **Conflict.** Unexpected termination of Xray can be mistaken for a daemon crash.
- **Resolution.** D-16: `vpnmand` remains running, procd does not restart it. A `vpnmand` crash is a separate scenario (No. 71 No. 20) with respawn. Difference in parent/child roles (No. 20 §8.3).
- **Status.** Closed architecturally; technical implementation [Т].

---

## 2. Technical risks

### R3-01. IPv6 outside v1

- **Risk.** Client IPv6 traffic is not intercepted and goes by standard routing; with `direct_on_failure=false` it is not blocked.
- **Mitigation.** Accepted by decision on specification §5. OpenWrt IPv6 settings are not changed. Documented as a v1 limitation.
- **Status.** Accepted risk, not a defect.

### R3-02. Repeated capture (loop)

- **Risk.** Xray's external connection to the VPN server may enter its own transparent proxy, creating a loop.
- **Mitigation.** Mandatory technical check: trace one connection to a server and confirm it leaves to WAN without an interception mark. The exclusion mechanism is not chosen (No. 18 §2).
- **Status.** [Т], No. 23 §4.2.

### R3-03. Incompleteness of interception

- **Risk.** Zones, interfaces, established flows under offload may bypass netfilter.
- **Mitigation.** Technical check of completeness. `FALLBACK_BLOCK` does not guarantee blocking of such traffic (No. 18 §7.3.1).
- **Status.** [Т], R3-07, W-02.

### R3-04. Delayed failure detection

- **Risk.** Instant failover is not possible: detection depends on the position of the failure relative to the Observatory cycle, HTTP probe time (5 s timeout) and the 300 s pause.
- **Mitigation.** Documented limitation. No promise of instant failover (No. 18 §7.2, No. 20 §11).
- **Status.** Accepted limitation.

### R3-05. Observatory selector collisions

- **Risk.** `subjectSelector`/`selector` match tags by prefix: an empty or non-matching value stops the cycle; collisions capture foreign outbound; non-server outbound may be captured.
- **Mitigation.** Mandatory static check: the final candidate set must match the subscription server set exactly (G4). Empty `subjectSelector` is a configuration defect (No. 18 §7.2).
- **Status.** [Т], scenario 114.

### R3-06. `probeUrl` availability

- **Risk.** The initial probe endpoint `http://cp.cloudflare.com/generate_204` may not be available through Xray on the target build.
- **Mitigation.** Technical check on the target build. `xray -test` is mandatory (No. 18 §7.2).
- **Status.** [Т].

### R3-07. Xray `SO_REUSEPORT` and single instance

- **Risk.** `SO_REUSEPORT` allows a second Xray process to occupy the same port; port checking does not protect against a race.
- **Mitigation.** Lock contract: `/var/run/vpn-manager/xray.lock` with `flock(LOCK_EX | LOCK_NB)`, FD without `FD_CLOEXEC`, held for the whole Xray lifetime (No. 20 §8.1). PID file is diagnostics only.
- **Status.** [Т], scenarios 137, 142–146, 150–152.

### R3-08. Observability of `FALLBACK_*`

- **Risk.** The application cannot directly observe Xray's actual selection; `FALLBACK_*` is a computed state.
- **Mitigation.** OQ-14 closed by variant B: local gRPC `ObservatoryService` on loopback. Publication rules separate observation and derived state (No. 20 §3.1, §7.2).
- **Status.** [Т], REQ-168.

### R3-09. `leastLoad` label

- **Risk.** `leastLoad` with standard Observatory does not measure load or stability; describing it as “most stable” would be misleading.
- **Mitigation.** OQ-15 closed by variant A: label “selection by Xray's available estimate”. UI and diagnostics show the caveat (No. 18 §7.1).
- **Status.** Closed by variant A.

### R3-10. D-16 detection mechanism

- **Risk.** The technical mechanism of detecting unexpected child Xray termination is not defined.
- **Mitigation.** Technical implementation questions remain open; the architectural contract (D-16) is fixed (No. 20 §8.3).
- **Status.** [Т], open technical questions.

### R3-11. `grace` and TTL margin

- **Risk.** The `grace = 2 s` value may be insufficient if target-build overhead exceeds the remaining margin.
- **Mitigation.** Approved design value. If measured overhead exceeds the margin, a separate proposal with measurement results is prepared for the owner; the agent does not change the value (No. 20 §7.2, scenario 135).
- **Status.** [Т].

---

## 3. Open questions (OQ)

### OQ-14. How does the application learn Observatory state? (closed 27.11.2026, variant B)

- **Question.** Which source does the daemon use to read outbound statuses?
- **Variants.**
  - A. gRPC `ObservatoryService.GetOutboundStatus` (requires enabling the Xray API on loopback).
  - B. `metrics` listener / `/debug/vars`.
  - C. Own daemon probe.
- **Decision.** Variant B (local gRPC `ObservatoryService` on `127.0.0.1`). Wait — correction: the owner chose variant B **named** “local gRPC `ObservatoryService`”. Variants `metrics`/`/debug/vars` and an own probe are rejected: the first creates an unauthenticated HTTP interface, the second returns an own health mechanism.
- **Status.** Closed 27.11.2026. Technical checks remain [Т]: gRPC listener on the target build, loopback access, response fields, error handling (REQ-168, No. 23 scenarios 119–136, 141–142).

### OQ-15. What does `leastLoad` mean? (closed 27.11.2026, variant A)

- **Question.** How to label and explain `leastLoad` to the user.
- **Variants.**
  - A. “Selection by Xray's available estimate” (with the caveat that with standard Observatory delay data is used).
  - B. “By minimum ping” (equating to `leastPing`).
- **Decision.** Variant A. `burstObservatory` is not added; the ordinary `observatory` applies. It is forbidden to describe `leastLoad` as “most stable server”, “least load” or “minimum load”.
- **Status.** Closed 27.11.2026. Technical check of actual behavior [Т].

### Other OQ (U8 and earlier) — status

All other disputed U8 points are closed by removal of functions (Blocklists, DNS filtering, P0, `last_working_server`, failover) or moved to technical checks [Т]. They are not reproduced here as open questions.

---

## 4. Technical checks (cross-reference)

### 4.1 API and observability

| No. | Check | Source | Status |
|---|---|---|---|
| 1 | `api.listen` must be non-empty loopback IPv4 `127.0.0.1:<port>`; empty value, `localhost`, IPv6, `0.0.0.0`, unix socket, invalid port and a service list different from exactly one `ObservatoryService` are rejected | No. 18 §7.2, No. 20 §8.2 | [Т] |
| 2 | Empty `subjectSelector` stops the Observatory cycle; non-matching value gives the same result without a sign in the configuration | No. 18 §7.2 | [Т] |
| 3 | Prefix collisions in `subjectSelector`/`selector` capture foreign outbound | No. 18 §7.2 | [Т] |
| 4 | `probeUrl` availability through Xray on the target build | No. 18 §7.2 | [Т] |
| 5 | Actual HTTP probe time (5 s timeout) on the target build | No. 18 §7.2.1, No. 20 §7.2 | [Т] |
| 6 | `leastPing`/`leastLoad` behavior before the first suitable results | No. 18 §7.2, scenario 116 | [Т] |
| 7 | Fate of already open connections on transition to `fallbackTag` | No. 18 §7.3.1, No. 20 §11 | [Т] |
| 8 | Completeness of interception (zones, interfaces, offload) | No. 18 §7.3.1, R3-07 | [Т] |
| 9 | gRPC listener on loopback, local access, response fields, error handling | No. 20 §3.1, §7.2, REQ-168 | [Т] |
| 10 | `grace` margin sufficiency on the target build | No. 20 §7.2, scenario 135 | [Т] |
| 11 | Actual behavior of `leastLoad` with standard Observatory | No. 18 §7.1, OQ-15 | [Т] |

### 4.2 Network and routing

| No. | Check | Source | Status |
|---|---|---|---|
| 1 | Standard mechanism for excluding router traffic (§2) | No. 18 §2 | [Т] |
| 2 | Tracing one connection to a server: leaves to WAN without an interception mark | No. 18 §2 | [Т] |
| 3 | Protection from repeated capture of Xray's external connection | No. 18 §2 | [Т] |
| 4 | IPv6 behavior (outside v1, accepted risk) | No. 18 §7.3.1, R3-01 | [Т] |
| 5 | Sniffing mode for domain rules L3 (necessity, `routeOnly`/`destOverride`) | No. 18 §6 | [Т] |

### 4.3 Observability and diagnostics

| No. | Check | Source | Status |
|---|---|---|---|
| 1 | gRPC `GetOutboundStatus` response fields on the target build | No. 20 §3.1, REQ-168 | [Т] |
| 2 | Freshness computation: `last_try_time` vs `last_seen_time`, TTL formula | No. 20 §7.2 | [Т] |
| 3 | Mixed freshness: per-record assessment, not aggregated | No. 20 §7.2 | [Т] |
| 4 | Empty status list handling: `no_data`, not `unavailable` | No. 20 §7.2 | [Т] |
| 5 | `api_error` vs `ENGINE_DOWN` distinction on the target build | No. 20 §7.2, §8.2 | [Т] |

### 4.4 Server selection

| No. | Check | Source | Status |
|---|---|---|---|
| 1 | `leastLoad` actual behavior with standard Observatory | No. 18 §7.1, OQ-15 | [Т] |
| 2 | `leastPing`/`leastLoad` before first suitable results | No. 18 §7.2, scenario 116 | [Т] |
| 3 | Manual override: narrowing `selector` preserves `fallbackTag` | No. 18 §7.4.1 | [Т] |
| 4 | Manual override: prefix collisions in pinned server tag | No. 18 §7.4.1, G4 | [Т] |
| 5 | Cold start: `random`/`roundRobin` consider unchecked outbound available | No. 18 §7.2 | [Т] |

### 4.5 State machine and recovery

| No. | Check | Source | Status |
|---|---|---|---|
| 1 | Xray start failure: detection via Xray Manager/launcher, not procd | No. 20 §8.2 | [Т] |
| 2 | Failed rollback to last-good: not declared successful | No. 20 §8.2, REQ-169 | [Т] |
| 3 | procd `respawn 3600 5 5`: behavior on target build | No. 20 §8.2 | [Т] |
| 4 | D-16: unexpected Xray termination detection mechanism | No. 20 §8.3 | [Т] |
| 5 | D-16: no automatic restart, no retry, no watcher | No. 20 §8.3 | [Т] |
| 6 | D-16: policy preserved, fail-closed | No. 20 §8.3 | [Т] |
| 7 | Singleton lock: `/var/run/vpn-manager/xray.lock`, `flock`, FD without `FD_CLOEXEC` | No. 20 §8.1 | [Т] |
| 8 | Idempotence of rules: no duplicates on reapply | No. 20 §8.1 | [Т] |
| 9 | Xray restart does not remove policy: fail-closed | No. 20 §8.1, scenario 107 | [Т] |
| 10 | Last-good: stored on Flash, read on startup | No. 20 §8.1 | [Т] |
| 11 | `EMERGENCY_DIRECT`: only explicit latch, not automatic on Xray failure | No. 20 §2, REQ-169 | [Т] |

---

## 5. Cross-document consistency

### 5.1 Consistency with approved decisions

| Decision | Source | Consistent with | Status |
|---|---|---|---|
| D-04 (Xray selection) | No. 14 §13 | No. 18 §7, No. 20 §4 | Consistent |
| D-14 (state from signs) | No. 10 §5.2 | No. 20 §1, §2 | Consistent |
| D-15 (XTLS/Xray-core v26.11.9) | No. 14 §13 | No. 18 §7.2.1, No. 20 §7.2 | Consistent |
| D-16 (unexpected Xray termination) | No. 14 §13 | No. 20 §8.3 | Consistent |
| OQ-14 (variant B) | No. 14 §13 | No. 18 §7.2, No. 20 §3.1, §7.2 | Consistent |
| OQ-15 (variant A) | No. 14 §13 | No. 18 §7.1, No. 20 §11 | Consistent |
| Q-8 (orphaned Xray) | No. 14 §13 | No. 20 §8.3 | Consistent |
| U9 (owner decisions 26.11.2026) | No. 16 | No. 17, No. 18, No. 20, No. 21 | Consistent |

### 5.2 Consistency with scope

| Scope item | Source | Status |
|---|---|---|
| IPv6 outside v1 | No. 22 §5 | Consistent with No. 18 §7.3.1, R3-01 |
| Blocklists excluded | No. 22 §5 | Consistent: no Blocklists in No. 17, No. 18, No. 20 |
| DNS filtering absent | No. 22 §5 | Consistent: no DNS level in `decide()` (No. 18 §6) |
| No user blocking | No. 22 §5 | Consistent: no P4/User BLOCK (No. 18 §1) |
| No own failover | No. 22 §5 | Consistent: standard Xray only (No. 18 §7) |

### 5.3 Consistency between documents

| Check | Result |
|---|---|
| REQ identifiers preserved across No. 17 and cross-references | Consistent |
| State identifiers consistent between No. 18 and No. 20 | Consistent |
| `FALLBACK_DIRECT`/`FALLBACK_BLOCK` semantics consistent | Consistent |
| `direct_on_failure` default `true` consistent | Consistent |
| `FALLBACK_BLOCK` non-guarantees consistent with No. 18 §7.3.1 | Consistent |
| D-16 consistent with No. 14 §13 | Consistent |
| OQ-14 variant B consistent across No. 18, No. 20, No. 21 | Consistent |
| OQ-15 variant A consistent across No. 18, No. 20, No. 21 | Consistent |

---

## 6. Unresolved items

### 6.1 Unresolved technical checks

All items listed in §4 remain [Т] and require verification on the target build (AX3000T). They are not resolved by this document.

### 6.2 Unresolved translation or source contradictions

None discovered during Batch 2A translation. If a contradiction is discovered later, it must be recorded here with exact source references rather than resolved by assumption.

### 6.3 Remaining normative documents for translation

Documents 23, 52, and 71 remain for a subsequent translation batch (Task 77 Batch 3). Task 78 (historical documents) starts only after Task 77 is completed and accepted.

---

## 7. Acceptance criteria of this document

1. All conflicts listed in §1 are either closed or explicitly marked as open technical checks.
2. All risks in §2 are either accepted or marked [Т].
3. OQ-14 and OQ-15 are recorded as closed with their chosen variants.
4. No approved owner decision is presented as an unresolved question.
5. No unverified technical check is presented as passed.
6. All cross-references point to current sources (No. 14, No. 16, No. 18, No. 20, No. 22).
7. Resolved or excluded topics do not reappear as active v1 functionality.
8. History of U8 conflicts is preserved as replaced, not rewritten.