# Document №10. Stage 2: Go daemon and subsystems architecture

**U9 actualization (2026-11-26, rev. 2), superseded in part by the owner decision recorded in `analysis/14` (DNS Manager approved for Phase 7).** Active components: Core/Supervisor, Policy Manager, Xray Manager (Observatory, balancer, `fallbackTag`, manual override generation), Subscription Manager, Profile Manager, Device Manager, Transaction Manager, Storage, audit, API/ACL, LuCI. **DNS Manager is approved for v1 as Phase 7** (after Phase 6 Routing & Policy Manager) and owns DNS policy, DNS configuration and DNS runtime only; it is not yet implemented. Policy Manager remains the sole owner of nftables, fwmarks, `ip rule` and routing tables. **Failover Manager and Blocklists Manager remain absent**; their descriptions in §4 are historical. There is no general event journal, analytics or resource monitoring in v1. The application does not store server availability state: the source is Xray Observatory (§5). The §8.4 diagram concerns removed failover and is historical; current behavior is in №20 §3.

**D-06 Phase boundary (owner Option 1, Task 165, 2026-12-19).** The Transaction Manager and full D-06 staged apply/trial/commit/rollback are **Phase 6** components and are not implemented in Phase 4. Phase 4 does not provide a partial Transaction Manager; until Phase 6, `vpnmanager.config.apply` and `vpnmanager.config.discard` return `VM_ERR_UNSUPPORTED`. Stop/Start is not an approved substitute for D-06.

**S-3 candidate configuration model (owner decision in `analysis/14` §15; implemented in Task 219 and corrected in Task 220 and Task 221, 2026-12-29).** The architecture separates three things: the confirmed/working canonical document `settings.json`, a persistent editable candidate `settings.candidate.json` with its own revision, and observed runtime/applied state. One shared candidate owner (`config.CandidateStore`) serializes candidate reads and read-modify-write updates for engine, subscriptions and bootstrap through a process-local mutex per root plus a blocking exclusive OS `flock(2)` on the dedicated stable-inode file `<persistent-root>/settings.candidate.lock`; the normal daemon and the one-shot `-autoupdate` process therefore share the lock, and the critical section contains only bounded local file work. The scheduled crontab command receives the daemon's exact `-config` path and the `-lock-dir` and `-log-dir` overrides as shell-quoted arguments (Task 222), so crond derives the same persistent root, candidate lock, subscription lock and log directory; the generated line contains no raw `%` or `#` from a path, which avoids BusyBox crond `#` comment truncation and standard crontab `%` expansion. Candidate and confirmed-baseline revisions and candidate-versus-confirmed comparison use one canonical editable-settings projection that excludes the runtime-only `Intent`; `Enable`/`Disable` change runtime intent without changing the candidate revision or invalidating a valid confirmed marker, and a stale candidate `Intent` is never authoritative. Bootstrap creates a missing candidate from existing settings under the same lock without creating a confirmed baseline. `vpnmanager.config.get` reports `config_state == candidate_state` and separate confirmed-baseline/runtime states; `config.set`, strategy/override setters, subscription manual-selection reconciliation and auto-update policy edit only the candidate and invoke no Policy Manager path; runtime activation reads confirmed settings, while `Enable`/`Disable` intent writes remain an approved separate runtime-only control. `config.discard` restores the candidate from a valid confirmed baseline only, returning `VM_ERR_CONFLICT` without one, and never changes runtime Xray, policy, last-good, rollback or intent. The Task 219–221 limitation on `vpnmanager.config.apply` and the absence of a Transaction Manager are historical and superseded by the Task 223 current normative status below and the Task 224 audit corrections; the unified P0–P8 Apply contract is authoritative.

**Task 223 current normative status (2026-12-29; supersedes the Apply/browser-canary and "no Transaction Manager" clauses above and the corresponding clauses in `analysis/11` §11 and `analysis/12` §3.2).** The owner revised S-2: P6 verifies local runtime readiness only and reports `READY_LOCAL`; it does not verify external VPN traffic or VPN egress. The obsolete browser identity/canary requirement, callback listener and `P6_BROWSER_CANARY_REQUIRED` refusal are removed from the production contract. Production `txn.Manager` now implements D-06 P0–P8 and owns the transaction journal, complete last-good snapshots, confirmed marker v2, rollback, startup reconciliation and S-5 one-attempt-per-daemon-start recovery. Core owns the single operation slot/idempotency, Xray Manager owns the Xray process/listeners, Policy Manager owns nftables/fwmarks/ip rules/routes/interception, and Storage owns durable writes. LuCI, ubus and CLI Apply invoke the same pipeline; no entry point bypasses validation, P6, Commit safeguards or rollback. The confirmed marker is written only by P7 Commit after `READY_LOCAL` and durable snapshot publication. Details: `analysis/11` §11, `analysis/12` §3.2/§3.13, `analysis/13` §4.1.1/§5.4, `analysis/14` §20, `analysis/232-phase6-task223-transaction-manager.md`.

Date: 2026-11-22
Basis: owner authorization for Stage 2 (architecture and contracts). Coding, build, installation and router modification **were not performed and are not authorized**.
Agreed with: D-01…D-16 (document №7), Stage 1 (document №8), plan (document №4).
Decision statuses used in this document: **[У]** approved, **[П]** proposed, **[Т]** requires testing, **[О]** open question.

---

## 1. Stage 2 boundaries

**Done:** architecture, contracts, data and state models, API, ownership matrix, error matrix, acceptance criteria.
**Not done:** code, build, APK, installation, router configuration change, W-02…W-09 execution (W-01 is forbidden in v1, spec §5).
**Document principle:** approved requirements are not mixed with recommendations; everything unverified is marked **[Т]** or **[О]**.

---

## 2. Architecture principles

| № | Principle | Basis | Consequence for code |
|---|---|---|---|
| A1 | One daemon, one owner per resource | spec §3.1, §3.4; A-01/A-02 | No separate scripts that change nft/route/DNS |
| A2 | State is derived from signals, not a stored flag | D-14, D-06; S1-03 | `ACTIVE` only after traffic verification; six signals |
| A3 | Any network change is a transaction with rollback | D-06; A-03 | Phase journal, last-good snapshot, recovery after reboot |
| A4 | User intent is a separate entity | D-14 | `intent=disabled` is not an error |
| A5 | Fail-safe by default: no traffic to a dead port | B-05; spec §13 | Order “port ready → rules → verification” |
| A6 | No daemon network port | D-05 | Only ubus/rpcd; ACL + check inside daemon |
| A7 | DNS policy is owned by the approved DNS Manager (Phase 7); platform-native OpenWrt mechanisms are preferred and no competing DNS owner is introduced | B-03/B-04; spec §9; U9 (2026-11-26) superseded for v1 scope by the new owner decision | DNS Manager is approved for Phase 7 and owns DNS policy, DNS configuration and DNS runtime only. Policy Manager remains sole owner of nftables/fwmark/`ip rule`/routing tables; DNS Manager must use the Policy Manager interface for any firewall rule it needs. No second dnsmasq owner, custom DNS daemon, DoH client, timer or dependency without a documented platform-capability gap. DNS remains outside `decide()` traffic decisions except through the approved routing/DNS integration contract |
| A8 | Secrets do not leave the daemon | spec §17.1 | Masking in logs/API/diagnostics; files 0600 |
| A9 | IPv4-only by external routing; IPv6 subsystem is not changed; IPv6 Guard and global IPv6 detection **are outside v1** | D-01 + decision №11 (spec §5) | No IPv6 chains, no IPv6 rules; bypass risk accepted (№21 R3-01) |
| A10 | Idempotency and operation serialization | spec §17.3 | Operation queue, one mutex for network changes |
| A11 | Minimal surface: listeners on loopback/LAN | S1-09, S1-07 | TPROXY only on br-lan; dnsmasq does not listen on WAN |
| A12 | Diagnostics does not change state | spec §19 | Diagnostics — read-only, separate rights |

---

## 3. Overall diagram

```mermaid
graph TD
    subgraph UI["LuCI (JavaScript, no Lua)"]
        V1[Overview / status]
        V2[Servers and profiles]
        V3[Subscriptions]
        V4[Devices]
        V5[Routing / UDP]
        V6[Diagnostics / backup]
    end

    subgraph RPC["rpcd + ACL"]
        ACL[acl.d/vpnmanager.json]
        OBJ[ubus objects vpnmanager.*]
    end

    subgraph D["vpnmand (Go, procd)"]
        CORE[Core: supervisor, event bus,<br/>operation queue, single lock]
        TX[Transaction Manager<br/>staged apply / rollback / recovery]
        POL[Policy Manager]
        XM[Xray Manager]
        DEV[Device Manager]
        SUB[Subscription Manager]
        PROF[Profile Manager]
        DNS[DNS Manager<br/>(Phase 7, planned)]
        ST[Storage / repositories]
        J[Audit + Diagnostics + Backup]
    end

    subgraph SYS["OpenWrt system"]
        NFT[(nftables: inet vpnmanager)]
        RULE[(ip rule / table 1000)]
        XR[[xray process]]
        PROC[(/proc, netlink, ubus system)]
        FS[(/etc/vpnmanager, /tmp/vpnmanager)]
        DNSINT[(approved system DNS<br/>integration mechanism<br/>(Phase 7))]
    end

    V1 & V2 & V3 & V4 & V5 & V6 --> ACL --> OBJ --> CORE
    CORE --> TX
    TX --> POL & XM
    CORE --> DEV & SUB & PROF
    CORE --> ST & J
    POL --> NFT & RULE
    CORE --> DNS
    DNS -.-> POL
    DNS --> DNSINT
    XM --> XR
    DEV --> PROC
    ST --> FS
    J --> FS
```

**DNS Manager note.** DNS Manager is shown as planned Phase 7 architecture. Current pre-Phase 7 behavior uses standard OpenWrt DNS and does not include DNS Manager. DNS Manager does not directly modify Policy Manager-owned resources; it uses the Policy Manager contract for DNS-related network policy requirements. Policy Manager remains the sole writer of nftables, fwmarks, `ip rule` and routing tables.

**Flows:**
- UI → rpcd (ACL check) → ubus method → Core → operation queue → module → system adapter.
- The application has no own monitoring (U9): outbound observation is done by the standard Xray `observatory`, candidate selection is by `routing.balancers` with `fallbackTag`. There is no background verification goroutine and no own switching mechanism; the application only publishes observations received through gRPC `ObservatoryService`.
- Events (`vpnmanager.event`) are sent to all ubus subscribers; the UI does not poll more often than once every 2 s.

---

## 4. Modules and their place

| Module | Role | Changes system | Owns |
|---|---|---|---|
| Core | lifecycle, queue, lock, events | no (coordinates) | operation order, runtime state |
| Transaction Manager | staged apply, rollback, recovery | through modules | transaction journal, last-good |
| Policy Manager | nft, fwmark, ip rule, route | **yes** | `inet vpnmanager`, table 1000, mark |
| Xray Manager | config generation, process, validation, checks | **yes** | `/etc/vpnmanager/xray/config.json`, Xray process |
| DNS Manager | **approved Phase 7** — DNS policy, DNS configuration and DNS runtime; uses Policy Manager interface for firewall rules; does not own nftables/fwmark/`ip rule`/routing tables | **yes, through Policy Manager interface only** | DNS policy, DNS configuration, DNS runtime state |
| ~~Blocklists Manager~~ | **superseded U9** — subsystem excluded | — | — |
| ~~IPv6 Guard~~ | ~~global IPv6 detection, forward restriction~~ | — | **outside v1** (spec §5); component is not created |
| Device Manager | read-only discovery and classification, MAC identity, persistent user label and permanent mode (`follow` / `always_direct`), device list/offline deletion | no (desired state only; Policy Manager enforces) | device model and desired device state |
| Subscription Manager | load, parse, update | no | subscriptions, servers |
| Profile Manager | profiles, rules, compilation | no | profiles, assignments |
| ~~Failover Manager~~ | **superseded U9** — availability is at Xray | — | W-03, W-05 |
| Audit | settings audit, Undo | project files | `audit.jsonl` |
| Storage | atomic write, schemas, migrations | project files | `/etc/vpnmanager` |
| Diagnostics/Backup | reports, copies | project files | archives |
| ubus API | contract with UI | no | objects and ACL |

Detailed contracts are in document №11; API is in №12; data is in №13.

---

## 5. VPN state model (D-14)

### 5.1 Two independent axes

1. **Intent and configuration state** (what the user wants and what is stored):

| State | Meaning |
|---|---|
| `intent=enabled` / `intent=disabled` | explicit user intent, stored on Flash |
| `config=Saved` | changes saved, not applied |
| `config=Applied` | applied and confirmed by verification |
| `config=PendingReconnect` | profile waits for the next reconnection (D-13) |
| `config=Invalid` | saved configuration fails validation |

2. **Actual system state** (computed, not stored as truth):

`DISABLED_BY_USER`, `STARTING`, `ACTIVE`, `DEGRADED`, `EMERGENCY_DIRECT`, `WAN_DOWN`, `FALLBACK_DIRECT`, `FALLBACK_BLOCK`, `APPLYING`, `ROLLING_BACK`, `STOPPING`, `MAINTENANCE`, `UNKNOWN`. The `SWITCHING` state was removed with own failover (U9): strategy change and manual override are a transaction `APPLYING`.

`DEGRADED` has an underlying reason: `ENGINE_DOWN`, `POLICY_NOT_APPLIED`, `POLICY_EMERGENCY`, `TRAFFIC_UNVERIFIED`, `CONFIG_STALE`, `STALE_SIGNALS`, `RESIDUAL`, `COLD_START`. `POLICY_EMERGENCY` is a failed rollback with critical error, no silent DIRECT and explicit recovery (D-23). The reasons `SERVER_UNREACHABLE` and `DNS_FAIL` were removed in U9: server availability is a subject of Observatory and is not stored by the application. DNS states were removed under U9 and are reintroduced at the approved contract level for Phase 7; until Phase 7, DNS is standard and is outside states (№18 §6.1, №20 §3.1, №14 §1.12).

### 5.2 Six signals (required minimum)

| № | Signal | Source | Freshness |
|---|---|---|---|
| S1 | User intent | Storage (`intent`) | permanent |
| S2 | Xray process | procd/ubus service, PID+start time | ≤ 5 s |
| S3 | Configuration | file hash + `xray -test` + match with generator | at apply, then ≤ 60 s |
| S4 | Network policy | presence/counters of chains, `ip rule`, route | ≤ 10 s |
| S5 | Observable server availability (optional signal) | Xray Observatory via gRPC `ObservatoryService.GetOutboundStatus` on `127.0.0.1` (OQ-14, variant B); no own probe | by the formula in №20 §7.2 (`probeInterval` + 2 × `max_probe_time` — concurrent; `N × (probeInterval + max_probe_time)` — sequential; `TTL = T_cycle + grace`); estimates are calculated, not a strict guarantee of real time: `grace = 2 s` (approved 2026-11-27: down to 1 s — truncation of second-precision `last_try_time`, the remainder is a margin for overhead), gRPC deadline — 2 s; on API error or absence of fresh records the signal is not used |
| S6 | Real traffic | probe request through the tunnel + counters | at apply and ≤ 60 s |

**Rule:** if any signal is older than its TTL, the state cannot be `ACTIVE` — `DEGRADED/STALE_SIGNALS` or `UNKNOWN` is set. A stored value (`mode=vpn`, `alive=1`) is not a signal.

**S5 limitation.** OQ-14 is closed by variant B: the source is gRPC `ObservatoryService` on loopback. S5 still **does not enter the required minimum** (`ACTIVE` does not require it), but is now computed from received data, not “by eye”: with `observability=ok` the `alive`/`delay` values and check time are shown; with `no_data`/`stale`/`error` — an indeterminate state. The five required signals are S1–S4 and S6.

### 5.3 Computation priority

```mermaid
stateDiagram-v2
    [*] --> DISABLED_BY_USER: intent=disabled
    DISABLED_BY_USER --> STARTING: user enable
    STARTING --> ACTIVE: S2..S6 ok
    STARTING --> DEGRADED: timeout / engine down
    ACTIVE --> DEGRADED: policy lost / traffic fail
    %% dashed — modeled transition; computed from Observatory data (OQ-14 B), the Xray selection fact is not observed
    ACTIVE -.-> FALLBACK_DIRECT: no live outbound, direct_on_failure=true
    ACTIVE -.-> FALLBACK_BLOCK: no live outbound, direct_on_failure=false
    FALLBACK_DIRECT -.-> ACTIVE: Observatory again gives outbound
    FALLBACK_BLOCK -.-> ACTIVE: Observatory again gives outbound
    ACTIVE --> APPLYING: new configuration
    APPLYING --> ACTIVE: trial ok
    APPLYING --> ROLLING_BACK: trial/validation fail
    ROLLING_BACK --> ACTIVE: last-good restored
    ROLLING_BACK --> DEGRADED: policy restoration failed (POLICY_EMERGENCY) or engine start failed (ENGINE_DOWN)
    ACTIVE --> EMERGENCY_DIRECT: explicit emergency removal of intercept (separate action)
    EMERGENCY_DIRECT --> STARTING: recovery
    ACTIVE --> WAN_DOWN: WAN/PPPoE down
    WAN_DOWN --> ACTIVE: WAN up + verification
    DEGRADED --> DISABLED_BY_USER: user disable
    ACTIVE --> STOPPING: user disable
    STOPPING --> DISABLED_BY_USER: process and rules removed
```

Order on signal conflict (first match):

| # | Condition | State |
|---|---|---|
| 1 | apply/rollback is in progress | `APPLYING` / `ROLLING_BACK` |
| 2 | `intent=disabled`, process stopped and approved stop policy applied (`true` → interception removed/DIRECT; `false` → fail-closed blocking policy retained) | `DISABLED_BY_USER` (USER_STOP, not crash) |
| 3 | `intent=disabled`, but process/old policy transition still present | `STOPPING` (until timeout), then `DEGRADED/RESIDUAL` |
| 4 | WAN/PPPoE without default route | `WAN_DOWN` |
| 5 | explicit emergency latch — a separate emergency action, not a consequence of launch failure or failed rollback | `EMERGENCY_DIRECT` |
| 6 | no live outbound among subscription servers (by Observatory), `direct_on_failure=true` | `FALLBACK_DIRECT` — computed from gRPC API data (OQ-14 B); the `fallbackTag` application fact is not observed |
| 6a | same, `direct_on_failure=false` | `FALLBACK_BLOCK` — same condition |
| 7 | process absent with `intent=enabled` | `STARTING` (within timeout) → `DEGRADED/ENGINE_DOWN` |
| 8 | process present, policy not applied / no previous working policy | `DEGRADED/POLICY_NOT_APPLIED` (VPN inactive, not reported active/protected; failure visible; no false protection claim) |
| 9 | traffic not confirmed | `DEGRADED/TRAFFIC_UNVERIFIED` |
| 10 | all signals fresh and positive | `ACTIVE` |
| 11 | insufficient signals | `UNKNOWN` |

**Requirement:** “silent DIRECT” is impossible: any state in which traffic goes direct with `intent=enabled` must have a nonzero warning code in the status and a transient `vpnmanager.event` ubus notification (no persistent event history).

**U9-H clarification.** The wording concerns observed behavior: with `FALLBACK_BLOCK` the absence of DIRECT is ensured by the Xray configuration (№18 §7.3.1), not by own daemon blocking. Signal S5 does not enter the required minimum, but after OQ-14 (variant B) it is computed from gRPC `ObservatoryService` data, not “by eye” (§5.2).

---

## 6. IPv6 Guard (P-01, S1-01) — **OUTSIDE v1, deferred**

> **Status as of 2026-11-22 (actualization per spec v1.0 §5, decision №11).** spec v1.0 directly excludes from the first version IPv6 VPN, IPv6 TProxy, IPv6 Guard, **global IPv6 detection**, IPv6 filters and special IPv6 rules, as well as IPv6 testing; the IPv6 bypass risk is accepted by the user (decision №14). Therefore this section **is not a description of v1 functionality**: it is kept as a v2 project reserve to avoid losing the analysis. Document №11 section №6 and S2-16 in №14 have the same status. In v1 **zero** IPv6 objects are created; IPv6 state is not computed and is not published in the API. Rationale and conflict — №15 §3.2, №21 C3-01.

### 6.1 What was found (Stage 1 facts)

- No global IPv6 from the provider; `wan6 up=false pending=true`; no addresses/prefixes/default route.
- Internal IPv6 exists: ULA `fd0a:9818:c7b2::/60`, RA `server` + `ra_slaac` + managed/other-config, DHCPv6 server, 13 neighbor entries.
- `forwarding=1`; in fw4 `accept_to_wan` does not restrict the family; `masquerade` is only `nfproto ipv4`.
- **Absence of a default route is not a protection** (S1-01).

### 6.2 Guard contract — v2 archive (not implemented in v1)

> Everything in §6.2 and §6.3 is an archived project exploration for v2: not a v1 contract, not an acceptance criterion and not a required check.

**Inputs:** `ubus network.interface` (`wan`, `wan6`), `ip -6 addr`, `ip -6 route`, odhcpd prefixes, `ra_lifetime` fact.
**Outputs:** `ipv6_wan_present` (bool), `ipv6_wan_sources` (address/prefix/route), `client_ipv6_egress` (`blocked|allowed`), `guard_installed` (bool), trigger counter.
**States:** `ABSENT` (no global IPv6), `PRESENT_UNGUARDED` (present, rule not in place — emergency), `PRESENT_GUARDED` (present, forward closed), `GUARD_UNKNOWN` (failed to verify).
**Rule:** with `PRESENT_GUARDED` and `PRESENT_UNGUARDED` the UI shows a persistent warning; `PRESENT_UNGUARDED` is critical.

### 6.3 Client IPv6 restriction options — v2 archive (not chosen in v1)

| Option | Essence | LAN and internal IPv6 | RA/DHCPv6 | Router system traffic | Assessment |
|---|---|---|---|---|---|
| **A** | In own `forward` table: IPv6 from `iifname br-lan` to `oifname != br-lan` → `drop` + counter | Internal LAN→LAN IPv6 is not affected | Unchanged | Not affected (`output` is not filtered) | **Recommended [П]**; simple, explicit, observable; DIRECT devices also lose IPv6 egress — an intentional consequence of D-01 |
| **B** | Do not announce RA-default / do not issue prefix | Internal IPv6 works | odhcpd behavior changes | Not affected | Does not protect against static configuration and route appearance; rejected as the only mechanism |
| **C** | `filter_aaaa=1` in dnsmasq | Breaks internal AAAA names | Unchanged | Not affected | Not egress control; false sense of protection |
| **D** | `disable_ipv6=1` on `br-lan` | Breaks internal IPv6 and LuCI over IPv6 | RA/DHCPv6 stop | Breaks service IPv6 | Violates D-01; rejected |
| **E** | Option A + separate rule for router traffic (if global IPv6 appears) | As A | Unchanged | Requires a separate NAT66/router routing solution | [О] outside v1; do not implement |

**Archived v2 recommendation (not a v1 decision):** option A in its own table, `ipv6_guard` chain in the `forward` hook. Priority and exact placement — **[Т]** (checked only if the topic returns in v2; in v1 W-01 and any IPv6 tests are forbidden). In v1 the chain is not created.
**Fail-closed (v2 reserve requirement, not applicable in v1):** on rule installation failure the guard is not considered working (`GUARD_UNKNOWN`). In v1 there is no guard, so this requirement is also absent.
**What is not done:** IPv6 tunneling, IPv6 TProxy, NAT66, IPv6 subsystem disable.

---

## 7. Staged Apply and rollback

### 7.1 Transaction phases

| Phase | Action | Rollback on failure |
|---|---|---|
| P0 `PREPARE` | lock, preflight check (binary, geo, free space, mark/table occupancy, D-08 conflicts) | nothing changed |
| P1 `VALIDATE` | assemble config in `/tmp`, `xray -test`, hash comparison | delete temporary config |
| P2 `PREFLIGHT_OUTBOUND` | check selected server without policy change | nothing changed |
| P3 `STAGE_POLICY` | prepare nft transaction (`nft -c`), check ip rule/route | remove prepared objects |
| P4 `START_ENGINE` | start Xray, wait for listeners with timeout | stop process |
| P5 `APPLY_POLICY` | atomically: route/rule → nft (never leave rules on a dead port) | return previous policy |
| P6 `TRIAL` | verify real traffic through the tunnel; optionally canary device | remove policy, return last-good |
| P7 `COMMIT` | write `config=Applied`, last-good, event, release lock | — |
| P8 `ROLLBACK` | restore policy/config/process from last-good, traffic verification | policy restoration failure — `DEGRADED/POLICY_EMERGENCY`, critical error, no silent interception removal or DIRECT; engine-only start failure — `DEGRADED/ENGINE_DOWN`, policy preserved; `EMERGENCY_DIRECT` is not set (D-23; №20 §8.2) |

Durations: `xray -test`, trial window and full rollback budget — **[Т]** (W-04). Until measurement, conservative values from configuration are used with explicit status “project assumption”.

### 7.2 Apply sequence

```mermaid
sequenceDiagram
    participant UI
    participant API as ubus API
    participant TX as Transaction Mgr
    participant XM as Xray Mgr
    participant PM as Policy Mgr
    participant J as Journal
    UI->>API: config.apply(token)
    API->>TX: begin(op_id)
    TX->>J: phase PREPARE
    TX->>TX: preflight (bin, geo, mark, table, conflicts)
    TX->>XM: build + validate
    XM-->>TX: hash, ok
    TX->>XM: preflight outbound
    XM-->>TX: reachable
    TX->>J: phase STAGE
    TX->>PM: stage (nft -c)
    TX->>XM: start engine
    XM-->>TX: listeners ready
    TX->>PM: apply route+rule+nft
    TX->>XM: verify traffic (trial)
    alt trial ok
        TX->>J: COMMIT
        TX-->>API: applied
    else trial fail
        TX->>PM: rollback policy
        TX->>XM: restore last-good
        TX->>J: ROLLBACK
        TX-->>API: rolled_back (reason)
    end
```

### 7.3 Recovery after failure/reboot

- The transaction journal is written before and after each phase (atomic write).
- On start: if the last transaction is not in `COMMIT`, it is considered unfinished → last-good recovery, removal of “orphaned” rules, event `recovered_after_crash`.
- If last-good is absent or invalid → initial activation is not successful: VPN remains inactive/not protected (`DEGRADED/POLICY_NOT_APPLIED` or `ENGINE_DOWN` as applicable), failure is reported, no success is claimed, and `EMERGENCY_DIRECT` is not set. If restoring an existing previous policy fails, enter `DEGRADED/POLICY_EMERGENCY` with a critical error and explicit recovery; never silently remove interception or switch to DIRECT (D-23; §7.1 P8, №20 §8.2, REQ-169/REQ-198).
- Cycle limit: no more than N recovery attempts within an interval (value — **[Т]**), then manual intervention.

---

## 8. Main scenario diagrams

### 8.1 VPN enabled by user

```mermaid
sequenceDiagram
    participant U as UI
    participant C as Core
    participant XM as Xray Mgr
    participant PM as Policy Mgr
    U->>C: vpn.enable
    C->>C: intent=enabled (Saved)
    C->>XM: build config (balancer, strategy or override, fallbackTag)
    XM-->>C: artifact — outbound is chosen by Xray, not the application
    C->>XM: start(artifact)
    XM-->>C: listeners ok
    C->>PM: apply policy
    C->>XM: verify traffic
    XM-->>C: ok
    C-->>U: state=ACTIVE, config=Applied
```

### 8.2 Disabled by user (normal)

```mermaid
sequenceDiagram
    participant U as UI
    participant C as Core
    participant PM as Policy Mgr
    participant XM as Xray Mgr
    U->>C: vpn.disable
    C->>C: intent=disabled (persist)
    C->>PM: remove policy (idempotently)
    C->>XM: stop engine
    C->>C: state=DISABLED_BY_USER
    C-->>U: ok, "VPN disabled by user"
```

Key point: this is **not** an error, not `DEGRADED`, not a reason for recovery. A transient `vpnmanager.event` `disabled_by_user` carries the initiator; no persistent event history is kept.

### 8.3 Unexpected Xray crash

> **Supervision boundary (D-16).** `procd` supervises only `vpnmand`; there is no separate procd service for Xray and no procd respawn of the child. The child `xray` process is owned by Xray Manager and started through the single launcher. `respawn 3600 5 5` is the `vpnmand` process policy and applies only when `vpnmand` exits. On unexpected Xray exit: `vpnmand` survives (D-16), no automatic Xray restart, state becomes `DEGRADED/ENGINE_DOWN`, recovery only by explicit admin action. The decision to keep `vpnmand` alive after Xray crash is closed by D-16; it is not an open architecture question.

```mermaid
sequenceDiagram
    participant XM as Xray Mgr
    participant C as Core
    participant PM as Policy Mgr
    XM->>C: child xray exited (unexpected)
    C->>C: state=DEGRADED/ENGINE_DOWN
    C->>PM: rules are preserved; listener is dead (fail-closed)
    C->>C: check WAN; outbound availability is from Observatory
    alt explicit admin action (D-16)
        C->>XM: start Xray through the launcher (flock)
        XM->>C: started
        C->>C: verify traffic → ACTIVE
    else no admin action
        C->>C: remains DEGRADED/ENGINE_DOWN + event; policy preserved, DIRECT not enabled; no automatic retry loop
    end
```

### 8.4 Server unavailable and recovered — **historical (U9: see №20 §3)**

> **Superseded — superseded U9; not a current requirement.** The diagram describes the removed own Failover Manager (2/3 failure thresholds, priorities, `SWITCHING`, `DEGRADED/SERVER_UNREACHABLE`) and is kept only as history. Current behavior is in №18 §7.1–§7.3 and №20 §3: observation and selection are done by Xray, the application does not initiate switching and does not store server availability state.

```mermaid
sequenceDiagram
    participant FO as Failover
    participant C as Core
    participant XM as Xray Mgr
    FO->>FO: 2 fail → DEGRADED (without switching)
    FO->>FO: 3rd fail → server unavailable (D-02/C3-15)
    FO->>C: server_unavailable(current)
    C->>C: state=DEGRADED/SERVER_UNREACHABLE
    C->>FO: choose next by priority
    FO-->>C: candidate
    C->>XM: switch (without break: new port/exinstance)
    C->>C: SWITCHING → verify → ACTIVE
    Note over FO: previous server is checked less often;<br/>return — by D-03, without resetting preferences
```

### 8.5 Manual switching — **clarified U9: override, see №18 §7.4**

> **The mechanics in the diagram are superseded — superseded U9; not a current requirement.** There is no `servers.select` method and no own “check now” check in U9: manual selection is an override, implemented by narrowing the balancer `selector` (№18 §7.4.1); selection remains with Xray. The diagram is kept as history and does not describe API, ACL or v1 behavior.

```mermaid
sequenceDiagram
    participant U as UI
    participant C as Core
    participant FO as Failover
    participant XM as Xray Mgr
    U->>C: server.select(id)
    C->>FO: check now (immediately, D-03)
    alt server available
        C->>XM: switch
        C-->>U: ACTIVE
    else unavailable
        C-->>U: error, current server preserved
    end
```

### 8.6 Global IPv6 appearance — **v2 archive** (diagram does not describe v1 behavior)

The diagram below is kept as v2 project material and **does not describe v1 behavior**. In v1, when global IPv6 appears, nothing happens automatically: the Guard does not exist, the event and warning are not formed, global IPv6 presence is not detected and is not shown — neither on Overview nor in diagnostics (spec §5, decision №11). The risk is accepted (decision №14, №21 R3-01); the only mention of the scenario in v1 is the line “Global IPv6 appeared” in §10. All transitions and warnings on the diagram relate only to the future v2 component.

```mermaid
sequenceDiagram
    participant G as IPv6 Guard
    participant C as Core
    participant PM as Policy Mgr
    participant U as UI
    G->>G: detect global addr/prefix/route on WAN
    G->>PM: ensure ipv6_guard rule
    alt rule installed
        G-->>C: PRESENT_GUARDED
        C-->>U: warning "IPv6 on WAN, client egress closed"
    else error
        G-->>C: GUARD_UNKNOWN
        C-->>U: critical warning
    end
```

---

## 9. System resource ownership matrix

| Resource | Sole writer | Who reads | Transaction / rollback |
|---|---|---|---|
| `table inet vpnmanager` (nft) | Policy Manager | Diagnostics | `nft -c` → apply → prev snapshot |
| ~~`ipv6_guard` chain~~ | **outside v1** — chain is not created (decision №11) | — | — |
| `ip rule` (fwmark) | Policy Manager | Diagnostics | prev snapshot, restoration |
| Routing table 1000 | Policy Manager | Diagnostics | prev snapshot |
| Xray process | Xray Manager | Supervisor, Diagnostics | stop/start, last-good config |
| `/etc/vpnmanager/xray/config.json` | Xray Manager | Xray | temporary file, prev copy, atomic replacement |
| `/etc/config/dhcp` (dnsmasq section) | **OpenWrt system configuration owns this UCI file; VPN Manager components must not directly modify it.** DNS Manager owns VPN Manager DNS policy and its approved DNS runtime configuration only. Integration with dnsmasq requires an explicitly defined and approved mechanism without a second UCI writer or conflict with OpenWrt configuration ownership. Any proposal to modify `/etc/config/dhcp` requires a separate owner decision and architecture review. | dnsmasq, LuCI, DNS Manager | no direct UCI write; approved integration mechanism required |
| ~~DNS policy include `/etc/vpnmanager/dnsmasq.d/*.conf`~~ | **not created** (U9) | — | — |
| `/etc/config/network` | **none** (read-only) | Diagnostics | not changed |
| `/etc/config/firewall` | **none** (read-only) | preflight, Diagnostics | not changed (D-08 — report only) |
| `/etc/vpnmanager/**` | Storage | all modules | tmp+rename+fsync, prev |
| `/tmp/vpnmanager/**` | Core/modules | Diagnostics | does not survive reboot |
| ~~Flash journal~~ | **superseded U9** | — | no general event journal |
| Backup archive | Backup | user | created on request |
| ubus objects `vpnmanager.*` | ubus API | LuCI | registration at start |
| `/etc/init.d/vpnmanager` | package (not daemon) | procd | outside transactions |

Rule: **two writers of one resource are forbidden**. If a module needs to change another's resource, it calls the owner.

**Storage/writer distinction.** Storage is the sole physical persistence writer for managed project files. Logical resource ownership stays with the responsible component:
- Xray Manager logically owns `/etc/vpnmanager/xray/config.json`;
- Transaction Manager logically owns the transaction and last-good lifecycle;
- Audit logically owns audit records;
- Bootstrap owns first-run initialization and schema migration decisions;
- Storage performs the corresponding persistent file operations.

No component may bypass Storage and write managed persistent files directly. The init script, package hooks and Storage must not become competing writers of persistent user data.

---

## 10. Error and recovery matrix

| Failure | Detection | Immediate action | State | Recovery | Risk to user |
|---|---|---|---|---|---|
| Xray does not start | exit code / no listeners | do not raise intercept | `DEGRADED/ENGINE_DOWN` | Xray Manager/launcher: no automatic retry loop; the state remains `DEGRADED/ENGINE_DOWN`; initial start failure and its rollback/retry behaviour are governed by the approved startup, staged apply and rollback rules, not by D-16 | Internet is present, VPN is absent; policy is preserved |
| Xray crashed after start | Xray Manager/launcher child exit + PID | apply approved D-22 policy: `false` fail-closed drop/block; `true` explicit DIRECT fallback for VPN-intended traffic; listener dead | `DEGRADED/ENGINE_DOWN` | child exit detected/reported; `vpnmand` survives (D-16); no automatic restart/retry/watchdog; procd does not restart Xray; recovery only by explicit admin action; Policy Manager failure is separate and never uses `direct_on_failure` | brief intercept failure; with `false` no DIRECT; with `true` approved DIRECT fallback |
| Configuration error | `xray -test` | cancel the apply | `config=Invalid` | last-good | none |
| No outbound connection | preflight/trial | rollback | `DEGRADED/TRAFFIC_UNVERIFIED` | last-good; server selection belongs to Xray, not to the application | none/brief |
| nft error | `nft -c`/exit | do not apply; preserve/restore last applied policy; no previous policy → VPN inactive | `DEGRADED/POLICY_NOT_APPLIED` (or `POLICY_EMERGENCY` if restoration fails) | last applied policy only if verified; failed restoration → `DEGRADED/POLICY_EMERGENCY`, critical error, explicit recovery | no success claim; no silent interception removal or DIRECT; `direct_on_failure` not applied |
| `ip rule`/route error | exit code | rollback the policy | `DEGRADED` / `POLICY_EMERGENCY` on failed restoration | last applied policy if verified; otherwise critical emergency | no dead port; no silent DIRECT |
| WAN/PPPoE down | netifd/ubus | do not hold the server responsible | `WAN_DOWN` | wait for WAN + verification | there is no internet over WAN |
| DNS does not answer | external check (read-only) before Phase 7; DNS Manager diagnostics after Phase 7 | before Phase 7, do not intervene: DNS is standard OpenWrt DNS and outside VPN Manager DNS management; after Phase 7, DNS Manager handles it under the approved DNS contract | before Phase 7, the VPN service state does not change and DNS is outside VPN Manager states; after Phase 7, DNS state is owned by DNS Manager | before Phase 7, standard OpenWrt DNS or a user action; after Phase 7, DNS Manager recovery within its ownership boundary | sites do not open |
| `dnsmasq` crashed | procd/ubus | before Phase 7, outside the application's area: the application does not manage DNS; after Phase 7, DNS Manager handles it under the approved DNS contract | the VPN state does not change | before Phase 7, standard OpenWrt; after Phase 7, DNS Manager recovery within its ownership boundary, using the Policy Manager interface for any network-policy change | sites do not open |
| Daemon crash | procd | restart the daemon | `UNKNOWN` → recomputation | recovery from the transaction journal | the state may flicker |
| Reboot during apply | phase journal | discard unfinished transaction; restore last applied policy before `ACTIVE` | `ROLLING_BACK` → `ACTIVE`, `DEGRADED/ENGINE_DOWN` (engine), or `DEGRADED/POLICY_EMERGENCY` (policy restore failure) | last-good only if verified | early boot before Manager policy is an accepted leak risk (D-25); no false active/protected claim |
| No free space on Flash | statfs at prepare | reject the operation that needs Flash space; do not start cleanup | `DEGRADED/CONFIG_STALE` | refuse and report the available space and the reason; user data and backups are preserved; logs are RAM-backed (`/var/log` → `/tmp`), so deleting them does not free Flash; no automatic cleanup | none |
| OOM | kernel/procd | restart, reduce log detail | `UNKNOWN` | recomputation | brief failure |
| Global IPv6 appeared | — (not tracked in v1) | no action | the state does not change | — | accepted risk R3-01: the client may egress over IPv6 |
| Foreign rule conflict | preflight | report only | `DEGRADED` | user decision (D-08) | depends on the conflict |
| Mass false "servers unavailable" | Observatory (only with an allowed source, OQ-14) | do not intervene: Xray makes the choice | `FALLBACK_*` — with an allowed source | the next `probeInterval` pause | temporary DIRECT or `blackhole` per configuration |
| Corrupted geo file | size/hash check | do not apply the profile | `config=Invalid` | restore from the package | none |
| Incompatible backup version | restore validation | refuse | — | manual analysis | none |

---

## 11. Concurrency and locking

- One queue of change operations (enable/disable/apply/switch/restore); a parallel request receives `VM_ERR_BUSY` with `retry_after`.
- One mutex for a network change (nft/rule/route/process). DNS changes made by DNS Manager (Phase 7) are serialized through the same network-change ownership boundary where they touch Policy Manager-owned resources; DNS Manager must not write nftables/fwmark/`ip rule`/routing tables directly.
- Monitoring and diagnostics — read-only, without the mutex.
- Per-phase timeouts; on expiry — rollback rather than waiting indefinitely.
- Forbidden: holding the lock during a network request to the server (preflight is moved outside the critical section, with a configuration revision check before commit).

---

## 12. Security

**Identity is SID-only (S3-11, OQ-11).** A valid rpcd SID is required on every call, including for local root. UID/GID, `SO_PEERCRED`, ubus attributes and `req.acl.*` grant no authority; the `user` field in a request is ignored; no additional daemon token is introduced. W-11 PASSED 12/12 (№69 §17.4).

| Requirement | Implementation |
|---|---|
| No network port | ubus/rpcd only; the daemon has no listeners |
| ACL | `acl.d/vpnmanager.json`, separation of read/change/diagnostics |
| Repeated authorization | the daemon requires a valid rpcd SID on every call and does not trust the UI; a missing or all-zero SID is refused, including for local root |
| Secrets | files 0600, masking in the API/logs/diagnostics, the subscription URL is not written to the log |
| Input validation | strict schemas, size limits, no shell interpolation |
| File writes | atomic, owner root, not world-readable |
| Backup | unencrypted (D-10), mode 0600, warning in the UI |
| Dangerous operations | purge (D-08), restore — only with confirmation and recording of the initiator (there is no Guard in v1) |

---

## 13. Resources and placement

The values below are **targets**, not measured results; the status column says what is actually confirmed.

| Parameter | Target | Status |
|---|---|---|
| Daemon binary | aim for ≤ 12 MB (strip, `-s -w`) | [Т] measure at build |
| Daemon RAM at rest | ≤ 25 MB RSS | [Т] target |
| Flash: daemon + schemas | ≤ 15 MB | [Т] target |
| Logs in `/var/log/vpnmanager/` | 3 files × 1 MB + one compressed copy per file; `/var` is tmpfs, so logs live in RAM | [У] O-2 (fixed threshold, not a user setting); actual RAM use is W-15 |
| Rotation | standard `logrotate`, `daily` + `minsize 1M`, `copytruncate`; all three approved logs (`vpnmanager.log`, `xray/access.log`, `xray/error.log`) are exposed read-only in the API and LuCI Logs page (Task 146) | [У] O-2 |
| Runtime | `/tmp/vpnmanager/`, locks in `/var/run/vpn-manager/`; RAM, does not survive reboot | [У] |
| Start | `vpnmand`: procd, one instance, `respawn 3600 5 5`. Child `xray`: only through the single launcher with `flock`; procd neither starts nor supervises Xray (closed by D-16; see 10 §14 and 14 §13) | [У] owner decisions №3, №4; implementation and technical checks — [Т] |

**Superseded by U9 and O-2.** The former rows for resource monitoring (RAM/CPU/conntrack thresholds, a 30 s monitoring cycle, RAM ≤ 35 MB "during monitoring") and for the Flash event ring journal are not current requirements: v1 has no resource monitoring and no general event journal. Conntrack remains diagnostics-only (D-11). The historical `W-07` test (ring-journal volume, rotation, retention) is **superseded** as well — its former Flash journal/monitoring purpose does not exist in v1; the log model is O-2 and the remaining log question is memory use during rotation (W-15).

Free space measured on the device (Stage 1): overlay 40.8 MB, `/tmp` 116.7 MB, RAM available 122.9 MB. There is headroom, but the Xray binary alone already occupies 28.3 MiB.

---

## 14. What is not resolved in this document

| Question | Status | Where it is resolved |
|---|---|---|
| ~~IPv6 Guard variant (A/B/C/D/E)~~ | **closed**: outside v1 (decision №11) | №21 C3-01, R3-01 |
| Table number and fwmark | `1000` / `0x1000` proposed [П]; target occupancy/conflict check `TV-04` required before use | §16, `analysis/21` |
| nft chain priority | dedicated prerouting base chain at numeric priority `-145` (after fw4 mangle `-150`, before fw4 dstnat `-100`), subject to target verification; old `-150` conflicts with fw4's chain and is superseded; `forward -5` is not applied (no Guard) | §16, `TV-04` |
| Trial duration and rollback budget | requires testing (W-04) | №14 |
| ~~DoH transport (own vs `https-dns-proxy`)~~ | **superseded U9, then superseded again 2026-12-21**: DNS Manager approved for v1 as Phase 7 (owner decision `analysis/14` §1.11); DoH/DoT handling remains an open question for Phase 7, not a reminder | `analysis/14` §1.11, ROADMAP Phase 7 |
| Behavior under offload | mandatory compatibility gate; no automatic disable; unsafe bypass refuses TPROXY activation and shows warning only after detection; target matrix `TV-02` | §16, D-27, REQ-203 |
| Exact entity limits | proposed, verify against RAM | №13 |
| Priorities, Maintenance | **added** 2026-11-22 | №18, №20 |
| ~~Blocklists~~ | **superseded U9 (2026-11-26)**: the subsystem is excluded, №19 is a historical document | №22 §5 |
| ~~Ring journal size, rotation and retention (W-07)~~ | **superseded U9 / O-2**: no event journal; log limits are fixed by O-2, actual memory use is W-15 | №13 §8, №52 §9.6 |
| Parent/child failure propagation and the Xray restart trigger | **closed by D-16 (2026-12-02), refined by D-22/D-26 (2026-12-21)**: `vpnmand` survives unexpected child Xray exit; procd does not restart the parent; no automatic Xray restart; state becomes `DEGRADED/ENGINE_DOWN`; recovery only by explicit admin action. With `direct_on_failure=true` the approved DIRECT fallback is applied; with `false` VPN-intended traffic stays blocked. Remaining technical questions (detection, event delivery, state publication, explicit restart) are listed in 14 §13. | owner decisions (closed), then №71, №20, №52 |

## 15. What was added during the actualization for specification v1.0

> **Historical section.** The additions listed below belonged to the specification v1.0 revision and were partly cancelled in U9: Blocklists, the DNS subsystem, own failover, statistics and threshold-based anomaly detection are removed. The current architecture is №17 §16, №18, №20, №22.

| Addition | Document |
|---|---|
| ~~Blocklists subsystem (sources, versions, diff, rollback, whitelist, statistics)~~ — **superseded U9** | №19 (historical) |
| Formal priority model (P0–P9, D0–D5) — **replaced by the L1–L4 model in U9** | №18 |
| States `PROXY_FALLBACK_DIRECT`, `MAINTENANCE`, DNS, Blocklists — **replaced in U9 (`FALLBACK_*`) or removed** | №20 |
| ~~Statistics (48 h/30 days)~~, settings audit, Undo, ~~threshold-based anomaly detection~~ — **anomaly detection superseded U9**; settings audit and Undo remain current | №13 §8–§10 |
| Device groups, bulk operations, per-device profile assignment and MAC merging — **superseded by D-17 and excluded**; Temporary DIRECT — **superseded by D-21 (2026-12-21) and removed from v1/Phase 5**. Active model: `follow` / `always_direct` only; implemented, target-verified within the `analysis/180` scope, and accepted by the owner (`analysis/14` §1.9) | №11 §7, №13 §4.4, №18 §4, №14 §1.8 |
| Requirements and v1 scope | №17, №22 |

---

## 16. Phase 6 traffic interception and policy enforcement architecture (2026-12-21 closure)

This section is the consolidated Phase 6 architecture. It is normative for the future implementation and is **not implemented** by this documentation task. Component details are in `analysis/11` §3, priorities in `analysis/18`, transitions in `analysis/20`, scenarios in `analysis/23`, and verified technical evidence in `analysis/191`.

### 16.1 Complete traffic path

```text
LAN client (br-lan)
  → inet vpnmanager prerouting (priority -145, after fw4 mangle, before fw4 dstnat)
      ├─ router-originated / OUTPUT / Xray upstream / Observatory probe → bypass (never enters path)
      ├─ Always DIRECT device → DIRECT (no TPROXY)
      ├─ WAN_DOWN → preserve policy; no VPN-fallback DIRECT switch
      ├─ client UDP not in allowlist (including DNS) → DIRECT
      ├─ client UDP in allowlist → TPROXY
      ├─ client TCP Follow routing → TPROXY
      └─ terminal VPN-intended rule: TPROXY when listener ready; explicit drop when blocked/listener absent
  → fwmark + ip rule lookup + local default route (table allocated by Policy Manager)
  → Xray TPROXY inbound (IP_TRANSPARENT, original destination preserved)
  → Xray routing / effective profile decision
  → Xray balancer / selected outbound (VLESS, VMess, Trojan, Hysteria2)
```

Always DIRECT devices, non-allowlisted UDP and DNS bypass TPROXY and retain DIRECT behavior. Xray upstream TCP and its own UDP/QUIC transport (including Hysteria2) are excluded from client interception by ownership and rule design; Observatory probes use the same exclusion. Router-originated traffic is excluded by ingress scope (LAN bridge prerouting only), not by a general OUTPUT chain. No general OUTPUT interception exists.

### 16.2 Priority order and separate failure conditions

Effective decision order for client traffic in Phase 6:
1. **WAN_DOWN** — separate condition, higher priority than VPN fallback; preserve network policy, do not switch to DIRECT because WAN is down, resume VPN after WAN recovery without Manager restart.
2. **Always DIRECT** — highest traffic rule; unaffected by UDP policy, VPN engine failure or `direct_on_failure`.
3. **Explicit client UDP policy** — default DIRECT; user allowlist ports/ranges may use PROXY; Always DIRECT outranks it; DNS is outside this policy (Phase 7).
4. **Profile routing decisions** — Follow-routing TCP and allowlisted UDP evaluated through the approved Xray profile/routing rules: AND across condition types, OR within values, explicit order, first match, actions DIRECT/PROXY/BLOCK, and an explicit deterministic default; Global Proxy/Global Direct/Selective and Restricted semantics remain as approved (D-39; §16.10).
5. **VPN balancer and fallback** — Xray balancer/outbound selection; `fallbackTag` is not a health threshold or priority mechanism.

Desired policy, applied policy, engine health, observed server health and derived fallback state are five separate facts. Policy Manager owns desired/applied policy and the effective `DIRECT`/`PROXY` class; Xray Manager owns engine health and publishes raw Observatory observations; Observatory is the only server-health/probe source. Automatic selection uses exact native Balancer/strategy semantics (D-46); the application derives no multi-failure/multi-success availability thresholds. `direct_on_failure` applies only to VPN engine/all-servers-unavailable/manual-stop/boot-restoration situations, never to Policy Manager or transaction failure. Policy Manager failure keeps the last successfully applied policy; no previously working policy means VPN inactive; failed rollback enters `DEGRADED/POLICY_EMERGENCY` with a critical error and no silent DIRECT. The early-boot period before `vpnmand` initializes policy is an accepted leak risk: no early-boot protection is claimed or added.

**Connection class and policy Apply (D-56, revised Task 262).** Before the current-policy classification is evaluated, the base chain checks the connection class saved in the Policy Manager-owned conntrack mark bits: `DIRECT` returns; `PROXY` continues through the retained TPROXY chains (or drops fail-closed for an unexpected protocol); `BLOCK` drops. This saved-class branch precedes Always DIRECT/current-policy rules, so established connections keep their prior `DIRECT`/`PROXY`/`BLOCK` decision after non-Apply mode, Always DIRECT, proxy-scope, UDP-allowlist or fallback policy changes. Unmarked established traffic from before the mechanism existed is marked DIRECT; unmarked new/related traffic is classified under the currently applied generation; forwarded invalid/untracked traffic is dropped fail-closed after the universal exclusions. `BLOCK` is terminal and never falls back implicitly to DIRECT. New connections use the newly applied policy after success. A routing-policy/profile Apply uses the approved controlled full Xray restart: the complete candidate is compiled and validated first, one full restart follows, readiness is verified before success is published, established connections may be interrupted and no guarantee is made that they survive, and Apply must not leave a mixed or partially updated routing policy. No Xray RoutingService hot rule mutation, global conntrack flush or router reboot is used. The model does not claim to prevent conntrack exhaustion.

### 16.3 Component responsibility matrix

| Resource | Sole owner |
|---|---|
| Xray process | Xray Manager / ProcessManager (launcher with `flock`; procd supervises `vpnmand` only) |
| Xray configuration | Xray Manager (Storage is physical writer) |
| Server probe source and raw observations | Xray Observatory (generated/read by Xray Manager) |
| Automatic server selection | Native Xray Balancer + selected native strategy using native Observatory observations (D-46); no manager controller, threshold, timer or probe |
| Manual preference and runtime override | Xray Manager using approved RoutingService methods `GetBalancerInfo`/`OverrideBalancerTarget` (D-34/D-47); no separate daemon/probe; automatic backup/return is not provided in v1 (D-47 Option B, Task 192) |
| nftables `inet vpnmanager` | Policy Manager |
| fwmark | Policy Manager |
| `ip rule` | Policy Manager |
| Policy routing table and local route | Policy Manager |
| Transaction lifecycle and last-good recovery | Transaction Manager |
| Effective routing decision (`DIRECT`/`PROXY`) | Policy Manager |
| DNS policy/runtime | DNS Manager, Phase 7 |
| DNS interception requests | Policy Manager interface (`RequestInterception`, Phase 7 schema) |
| WAN state observation | Core/network observation; read by Policy Manager and state machine |
| Flow Offload configuration | OpenWrt system (never modified by VPN Manager) |
| br_netfilter/sysctls | OpenWrt system (never modified by VPN Manager) |

No resource has two owners. If DNS Manager needs a firewall rule it calls Policy Manager; if Xray Manager changes selection it changes only its own Xray runtime/API, not Policy Manager resources.

### 16.4 Staging, atomic apply and rollback

Transaction Manager coordinates P0–P8 and holds the single network lock. Policy Manager stages nftables (`nft -c`) and policy-routing changes without effect; checks table/mark/hook occupancy, required kernel/userspace capabilities, TPROXY listener readiness, br_netfilter/Flow Offload gates and fw4 INPUT acceptance; then applies the policy-routing rule/route and the atomic nft batch. Listener readiness precedes any interceptor rule. Verification checks presence, counters, mismatches and applied generation. A failure preserves/restores the last applied policy; no previous policy leaves VPN inactive and never reports success. Failed restoration is `DEGRADED/POLICY_EMERGENCY` with a critical error and explicit recovery; no silent interception removal, no DIRECT fallback from `direct_on_failure`. With D-56, staging and failed apply never alter existing per-connection marks; apply replaces the whole table atomically, and rollback restores the previous verified generation without deleting/rewriting conntrack marks. Connections first classified during a brief failed-apply window retain that class until their state ends; no per-flow deletion is part of rollback. A successful policy update is applied synchronously after a device mode change or UDP-policy settings change when a policy is active; a routing-policy/profile Apply performs one controlled full Xray restart in P4 only after P1 candidate validation, verifies listener readiness before P5/P6 and publishes success only after commit. No Xray RoutingService hot rule application is used.

Engine failure follows D-22/D-26 separately: `direct_on_failure=false` keeps fail-closed TPROXY+terminal-drop policy and blocks VPN-intended traffic; `direct_on_failure=true` applies explicit DIRECT fallback for VPN-intended traffic and leaves Always DIRECT unchanged. If fallback application fails, previous fail-closed policy remains and failure is reported. Policy Manager never claims active without an applied generation, ready listener and traffic proof.

### 16.5 Firewall4, bridge and Flow Offload boundaries

- `inet vpnmanager` is separate from `inet fw4`. `fw4 reload`/restart and `/etc/init.d/firewall stop` behaviour are target-verified gates; `firewall stop`/`fw4 flush` can remove all tables, so external removal must be detected and recovered explicitly.
- Hook priority is numeric `-145` after fw4 mangle (-150) and before dstnat (-100), avoiding a tie at `-150`; table `1000`, mark `0x1000` and priority remain proposed until `TV-04` target validation.
- **Firewall4 INPUT admission (Task 200).** TPROXY-delivered packets traverse INPUT. Policy Manager does not modify `inet fw4`, zones or unrelated rules. The package ships `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft`; installed firewall4's native extension includes it at chain-prepend of `inet fw4` `input`: `meta mark 0x1000 iifname "br-lan" meta l4proto { tcp, udp } accept comment "vpnmanager:tproxy-input"`. This admits only mark-scoped LAN TPROXY traffic (TCP/UDP as actually redirected), keeps fw4 INPUT `policy drop` for unrelated traffic, adds no listener-port exception, does not rely on a separate-table ACCEPT, and leaves the file identifiable/removable with the package. Policy Manager verifies this exact active rule exists in fw4 INPUT before any blocking/diverting rule; missing, empty, late/after-block or foreign-modified fw4 stays refused. Generated and active rules are verified; `TV-03` target activation remains NOT TESTED because the new build was not installed on the router. Audit: `analysis/205`, implementation: `analysis/206`.
- **TPROXY destination wording.** TPROXY does not rewrite the packet's destination IP address or port. The original destination is preserved; policy routing with the project mark and local route delivers the packet to the local transparent socket (`IP_TRANSPARENT`). NAT/REDIRECT is not used.
- **Xray listener/readiness and lifecycle (Task 200).** Xray Manager owns the single transparent inbound and fixed port (defined once in `internal/xray`, passed over the component contract): wildcard IPv4 bind, `dokodemo-door`, `followRedirect: true`, TCP and UDP, `sockopt.tproxy: "tproxy"`. Readiness is a structured snapshot carrying PID/start time, active config generation/hash, expected address/port, separate TCP/UDP socket and `IP_TRANSPARENT` verification, evidence, snapshot ID and observation time. Ownership and socket options are proven with `pidfd_open`/`pidfd_getfd` without added capabilities or helpers; unsupported/permission-denied/stale/partial evidence is UNKNOWN and Apply is refused. Planned disable/stop/restart removes interception before the listener stops; startup reapplies only after fresh readiness. Unexpected local Xray loss invalidates readiness immediately, leaves fail-closed policy (including terminal drop) in place and never causes automatic PROXY-to-DIRECT/WAN fallback; recovery requires fresh readiness plus successful Apply. Server-unavailable fallback policy is separate.
- `br_netfilter` state is `NOT TESTED` on the target. Module/sysctls affect whether bridged traffic reaches `inet` prerouting. On kernel 6.18 (WSL2 host integration test and the known OpenWrt socket-orphan interaction), enabled IPv4 bridge netfilter runs TPROXY early in `br_nf_pre_routing()` and the later receive path orphans the socket association, so a transparent listener never receives bridged traffic. Policy Manager preflight therefore refuses enabled `br_netfilter` without changing sysctls; absent/disabled bridge netfilter is accepted for routed LAN traffic through the `br-lan` gateway (normal IP prerouting path), verified in isolated network namespaces, while L2-bridged frames not addressed to the router are outside interception. Target packet-path proof remains `TV-01` NOT TESTED (`analysis/202`).
- **Flow Offload prerequisite D-54 (Task 200).** Both Software Flow Offload and Hardware Flow Offload must be disabled before TPROXY activation. VPN Manager never changes UCI/firewall or either setting. Policy Manager evaluates one shared capability result from UCI (`flow_offloading`, `flow_offloading_hw`, fail-closed on unknown/malformed) plus live nftables flowtables; any enabled or unknown state refuses Stage/Apply. The Dashboard uses the same result, shows software and hardware states separately, never presents unknown as disabled, warns when either is enabled or unknown, and explains manual disabling in OpenWrt. Selective Flow Offload for DIRECT traffic is a post-v1 TODO. The approved D-27 warning wording remains. `TV-02`: target Flow Offload disable/reload/restore was performed under test-only authorization and verified in persistent and runtime state; target TPROXY activation matrix remains NOT TESTED.

### 16.6 Connections, UDP and Hysteria2

**Connection-class and policy Apply model (D-56, revised Task 262; supersedes D-28 exact selective termination).** Non-Apply policy changes are committed and become effective for new connections immediately after successful application; established TCP and UDP connections retain their previous `DIRECT`/`PROXY`/`BLOCK` class until natural termination or conntrack expiry, without global conntrack flush or per-flow deletion. A routing-policy/profile Apply uses one controlled full Xray process restart as the approved mechanism: the complete candidate configuration is compiled and validated before disruption, the new process uses the complete candidate, readiness is verified before success is published, and new connections after successful Apply use the new policy. Established connections may be interrupted by Apply and no guarantee is made that they survive Apply; Apply must not leave a mixed or partially updated routing policy. Candidate validation failure leaves the running process and effective policy intact; start/readiness failure does not publish success and attempts recovery of the previous known-good configuration; recovery failure is reported distinctly and remains fail-closed for PROXY traffic with no implicit DIRECT fallback. No Xray RoutingService hot rule mutation, second runtime rule owner, global conntrack flush or router reboot is used. The approved warning shown before confirmation is: `Policy changes may interrupt established connections: applying a routing profile restarts Xray with the new configuration. New connections after a successful Apply use the new policy. The current configuration stays active until the new configuration passes validation.` Russian localization: `Изменения политики могут прервать установленные соединения: применение профиля маршрутизации перезапускает Xray с новой конфигурацией. Новые соединения после успешного применения используют новую политику. Текущая конфигурация сохраняется до успешной проверки новой конфигурации.`

**Mechanism and ownership.** The Policy Manager owns conntrack mark bits `0x30000000` in its separate table: `DIRECT=0x10000000`, `PROXY=0x20000000`, `BLOCK=0x30000000`, unclassified `0`; writes preserve non-project bits (`ct mark set ct mark & 0xCFFFFFFF | <class>`), matches use `ct mark & 0x30000000 == <class>`. The TPROXY packet fwmark `0x1000` is a separate kernel namespace and is not reused for connection state. Preflight refuses any foreign nft rule using `ct mark` and refuses missing conntrack-mark support (`CONFIG_NF_CONNTRACK_MARK=y`); it adds no module/package. The TPROXY chains, mark, ip rule and local route stay in all modes including DIRECT and BLOCK so established PROXY flows keep their class or drop fail-closed; established BLOCK flows always drop. New connections are classified under the current policy; unmarked established pre-activation connections become DIRECT; unmarked unidirectional UDP cannot be distinguished from new UDP at first activation and is classified under the current policy, then marked. NAT preserves the conntrack mark; related flows are separate entries classified independently; forwarded invalid/untracked traffic has no stable class storage and is dropped fail-closed after the universal exclusions; a tuple reused while its entry exists is the same connection state; after expiry a fresh entry starts unmarked. No conntrack monitoring, polling, counters, dashboard, timeout tuning, IPv6 interception or DNS Manager is added. The model does not prevent conntrack table exhaustion and does not diagnose the earlier conntrack growth. `CTA_ID` compare-and-delete and tuple-only deletion are rejected/retired (TV-05); the M05-Lab-01 prototype is historical evidence only and is not integrated.

**Policy updates and Xray profile rules.** Device mode changes and Policy Manager rule changes (mode, Always Direct, proxy scope, UDP allowlist, engine fallback) trigger synchronous policy reconciliation while a policy is active; a failed reconcile preserves the previous applied policy and restores the previous device mode where applicable. A routing-policy/profile Apply performs the approved controlled full Xray restart through the P0–P8 transaction: P1 validates the complete candidate before P4 stops/starts Xray, P4 waits for listener readiness, P5 applies policy and P6 verifies local readiness before commit. No hot Xray rule reload is implemented or claimed.

**Published desired state versus applied policy (Task M-05-Correction, C-01).** A persistence call may publish new state and still return an error (for example directory-sync failure after atomic rename or audit-publication uncertainty). Persistent desired policy inputs are therefore authoritative only through readback (`GetConfig`/`Resolve`), not through a caller's proposed value or an error string. Active-policy mutations serialize through one narrow mutation lock and follow: persist → read back actual state → compare canonical desired (Always DIRECT MACs + UDP allowlist) with applied plan → reapply actual persisted state when changed or unsynchronized → verify → publish synchronized or mismatch/recovery-required diagnostics. A pre-publication error with unchanged readback returns the original error and creates no generation. A post-publication error reconciles actual state but still returns the original error. Readback failure marks desired state unknown and unhealthy. On Reapply failure, only a still-current persisted state may be rolled back (UDP-only settings restore with expected revision; device compare-before-restore), and both persisted and applied state must be verified; otherwise mismatch/recovery-required remains. Device deletion reconciles the remaining Always DIRECT set and never restores deleted records. Idempotent mode/UDP requests repair an unsynchronized active policy. Status exposes desired/applied projections, synchronized/sync_state, recovery_required and sanitized reconcile_error additively; backend/kernel mismatch remains distinct from desired/applied mismatch. No background reconciliation loop, journal or new persistence owner is added.

Client UDP defaults DIRECT; allowlist is explicit; no silent 443/application defaults. Hysteria2 is client-independent Xray upstream UDP/QUIC and must not be intercepted by the client UDP path or loop into the TPROXY inbound; server change/failure/recovery and UDP allowlist changes must preserve this.

### 16.7 Target verification gates and safe refusal

| Gate | Evidence status | Required safe handling |
|---|---|---|
| `TV-01` br_netfilter/bridge path | Source/package evidence; AX3000T read-only preflight observed `br_netfilter` absent; WSL2 namespace tests pass with bridge netfilter disabled in the isolated namespace; target packet path NOT TESTED | Refuse TPROXY activation when bridge netfilter is enabled (known TPROXY socket-orphan interaction) or the path cannot be proven compatible; never change `br_netfilter` or sysctls |
| `TV-02` Flow Offload compatibility | Source/defaults only; target matrix NOT TESTED | Refuse activation on demonstrated unsafe bypass; never auto-disable; warning only when detected |
| `TV-03` firewall4 INPUT/lifecycle | Exact fw4 source/revision inspected; target behaviour NOT TESTED | Verify reload/restart/flush/INPUT; refuse activation if fw4 INPUT drops TPROXY traffic without approved integration |
| `TV-04` TPROXY target validation (table/mark/hook/module) | Source/spec evidence; target occupancy NOT TESTED | Refuse activation on mark/table/hook conflict or missing `kmod-nft-tproxy` |
| `TV-05` exact affected-flow termination — **RETIRED/SUPERSEDED by D-56** | Historical: `conntrack` 1.4.8-r1 exact filters exist, but M05-Lab-01 proved `CTA_ID` compare-and-delete is not a strict identity mechanism (27/200 stale deletes removed a same-tuple replacement); tuple-only deletion cannot prove identity; target NOT TESTED | Not required in v1: no explicit conntrack termination mechanism; Apply may interrupt connections through the approved full Xray restart; no `conntrack` utility dependency, no CTA_ID/tuple deletion, no global flush |
| `TV-06` connection-class conntrack mark and target packet behavior | OpenWrt 25.12.6 `kmod-nf-conntrack` guarantees `CONFIG_NF_CONNTRACK_MARK=y`; firewall4 commit `b6e51575` uses no `ct mark`; WSL2 namespace packet tests pass; target occupancy/packet class retention NOT TESTED | Preflight refuses missing conntrack-mark support or any foreign nft rule using `ct mark`; never installs modules; target packet proof remains required before target activation/acceptance |

Target-only unknowns are not PASS. Safe refusal is mandatory; implementation may carry a gate only with the refusal path above.

### 16.8 Phase 6 → Phase 7 DNS interface

Policy Manager `Decide(ctx, RoutingQuery{Context: "dns", ...})` returns the already-computed `DIRECT` or `PROXY` class with reason, policy generation, profile/rule and separate fallback/engine/WAN facts. DNS Manager consumes that result; it does not duplicate classification, own nftables/fwmarks/`ip rule`/routes, or create a second policy path. DNS interception requests use typed `RequestInterception` on Policy Manager. Phase 6 implements no DNS interception, DNS Manager, DNS daemon, DoH client or DNS package. DQ-01 is closed by this contract; DQ-02…DQ-08 remain Phase 7.

**Xray DNS-lookup integration contract for `domainStrategy` (D-50; stable Phase 6 → Phase 7 boundary).** All three native `domainStrategy` values `AsIs`, `IPIfNonMatch`, `IpOnDemand` remain in the normalized model, API, HAPP import and UI. Pinned v26.11.9 source (`infra/conf/router.go` `getDomainStrategy`, `app/router/router.go` `pickRouteInternal`/`Init`, `features/routing/dns/context.go`, `core/xray.go` essential features): the product rejects any non-whitelisted value because upstream silently maps unknown values to `AsIs`; `IpOnDemand` attaches the DNS client before the first pass, `IpIfNonMatch` runs a second pass after resolving the target domain when the first pass did not match; lookup errors fall back to existing/nil IPs; without a `dns` config app the core injects `localdns` (system resolver); `skipDNSResolve` prevents recursion for DNS-owned outbound resolution. **Ownership and extension point:** the routing compiler emits only `routing.domainStrategy`; it never owns DNS policy and never emits or interprets a `dns` section. The top-level `dns` section of the generated Xray configuration is reserved for Phase 7 DNS Manager as its sole owner (a DNS Manager-owned config fragment merged during generation; Phase 6 validates the merged config with pinned `xray run -test` without reinterpreting it). Data flow: DNS Manager policy/config → generated Xray `dns` section → Xray routing lookups for `IPIfNonMatch`/`IpOnDemand`; DNS traffic steering still goes through Policy Manager `RequestInterception`. Until Phase 7, no `dns` section is emitted; Xray then uses its native default lookup behavior for `IPIfNonMatch`/`IpOnDemand` as source-observed behavior, not an approved router-global DNS policy and not per-client DNS context. An invalid Phase 7 `dns` section fails validation/startup and must not be masked or given a silent DIRECT fallback. Phase 7 implementation is not authorized or claimed; the Phase 6 model/API/HAPP/UI do not change when Phase 7 adds the `dns` section. The complete Phase 6 → Phase 7 DNS integration contract is CLOSED at the architecture level by owner-approved D-53 Option A (Task 192); Phase 7 implementation remains a separate authorized task.

**Xray internal routing DNS lookup context (M-01; D-53; CLOSED by owner-approved Option A, Task 192).** Xray internal routing DNS lookups are router-originated lookups and do not carry the originating LAN client's identity or effective routing class through the pinned Xray DNS lookup interface. They must therefore be governed by a separately defined router-global DNS policy. They must not be represented as per-client DNS requests or assumed to inherit the per-client DNS path selected by Policy Manager. The DNS Manager must distinguish router-originated Xray internal routing lookups from DNS requests originating from LAN clients. Resolution (Task 192, owner-approved Option A, CLOSED): Phase 6 does not implement router-global DNS policy, DNS interception or DNS redirection for router-originated traffic; router-originated traffic remains DIRECT. Phase 6 provides the stable effective client routing-class contract (`DIRECT` / `PROXY`) required by Phase 7. DNS Manager in Phase 7 owns DNS policy and DNS runtime behavior and uses the approved Policy Manager integration interface for any required interception. No temporary DNS mechanisms, duplicate DNS ownership or unnecessary dependencies are introduced in Phase 6. Option B (reconsider architecture with custom Xray DNS context propagation or a client-aware DNS subsystem) is not selected. The Phase 6 / Phase 7 DNS integration contract is closed at the architecture level by this decision; Phase 7 implementation remains a separate authorized task.

### 16.9 RoutingService, manual preference and override cleanup

D-34 approves the built-in Xray `RoutingService` as an internal VPN Manager integration; D-38 closes P6-01; D-47 (CLOSED, owner-approved Option B) keeps that boundary and defines the manual-selection limitation. VPN Manager calls only `GetBalancerInfo` and `OverrideBalancerTarget`. `AddRule`/`RemoveRule` and all other methods remain unused and require separate approval. The generated `api` block uses a literal IPv4 loopback listener `127.0.0.1:<port>` and `api.services` contains exactly `ObservatoryService` and `RoutingService`; forbidden listeners and extra services are rejected by the generator. Xray registers the whole service, so any local process able to reach loopback can call all registered methods, including `AddRule`/`RemoveRule`; loopback is a transport restriction, not process authorization or authentication. This exposure is accepted and documented, not hidden.

Verified v26.11.9 source semantics (`app/router/command/command.proto`, `app/router/balancing.go`, `balancing_override.go`, `strategy_*.go`, `app/observatory/*`, `infra/conf/api.go`): `OverrideBalancerTarget {balancerTag,target}` stores the target without validating membership/liveness/outbound existence; an empty target is the de-facto clear (no dedicated clear RPC; internal `override.Clear()` is not exposed). An override wins over strategy/liveness/fallbackTag; an invalid or stale override persists until cleared or Xray restart; override state is runtime-only; `GetBalancerInfo` returns the current override and principle target; selector matching is prefix-based (`strings.HasPrefix`); `PickOutbound` falls to `fallbackTag` only when the override is empty and strategy yields no target. Native strategies and Observatory return raw alive/delay data; strategies do not implement multi-failure/multi-success thresholds or sticky selection. No new probe, health manager, daemon, timer or scheduler is introduced.

**Automatic selection (D-46; supersedes the Task 187 controller).** Automatic mode belongs to the native Xray Balancer and the selected native strategy. Native Observatory `Alive` (updated on each probe result) determines candidate availability exactly as implemented: `random`/`roundRobin` filter by Observatory only when `fallbackTag` is configured and treat unobserved candidates as alive; `leastPing`/`leastLoad` select only observed alive candidates; a single failed observation is sufficient for a strategy to treat an outbound as unavailable; a later successful observation makes it available again. `random`/`roundRobin` select per outbound/connection decision and do not promise one persistent active server; no strategy provides a general automatic no-return/sticky behavior. Automatic mode sets no persistent manual preference and the manager creates no override/controller for automatic replacement; `fallbackTag` remains an unconditional last resort when the override is empty and the strategy yields no target. Any former "two failures unavailable / three successes recovered", controller-selected replacement and "never auto-returns" statements are superseded.

**Manual preference and override (D-47; CLOSED — owner-approved Option B; source-confirmed boundary only).** Manual preference is separate from automatic selection. Source-confirmed behavior with the approved APIs is: set runtime override `P`; `GetBalancerInfo` shows the override and principle target; empty target clears the override; override wins even if `P` is dead; override does not survive Xray restart; changes affect new connections only. The Task 187 manual lifecycle (temporary backup `B`, return after three consecutive five-minute checks, automatic override cleanup when `P`/`B` becomes unavailable) is superseded: it needs a manager-side selection/observation controller and thresholds that D-46 forbids. Option A (manual-only automatic backup/return controller reading raw Observatory observations) is superseded/not selected. Option B is the approved v1 behavior: manual mode is a runtime override set and cleared by explicit user action, cleaned on server removal, subscription change, config apply and Xray restart. Without a controller the manager cannot detect `P`/`B` unavailability through `GetBalancerInfo` alone (which reports no liveness/timestamps); an unavailable forced override can bypass `fallbackTag` until cleared, and no automatic cleanup or backup/return is provided in v1.

| Situation | Persistent preference | Runtime override (source-confirmed only) | Fallback / limitation |
|---|---|---|---|
| User selects P | P stored as preference | user/approved action sets override P; confirm via `GetBalancerInfo` | override P wins |
| User returns to auto | cleared | clear via `OverrideBalancerTarget(target="")`; confirm | native strategy applies |
| P deleted / removed from subscription | cleared | clear before deletion/apply; never dangling | choose approved available alternative or native fallback |
| P unavailable while override P active | P retained | **no automatic change specified** | override P can bypass `fallbackTag`; documented limitation (D-47 Option B, Task 192) |
| Xray restart | P retained if still valid | runtime override lost by Xray | no stale applied-override claim; no automatic re-apply without approved mechanism |
| No servers at all | cleared | clear before stopping Xray | no dangling target |

**CLOSED owner decision D-47 (Task 192, owner-approved Option B).** Manual mode is a runtime override set and cleared by explicit user action and cleaned on server removal, subscription change, config apply and Xray restart, with the documented limitation that an unavailable forced override can bypass native `fallbackTag` until cleared. Automatic manual backup/return and guarantee of no unavailable forced override are not provided in v1; they move to the post-v1 TODO list. Option A is superseded/not selected.

Runtime target changes use `OverrideBalancerTarget` only, never config regeneration/restart. Existing connections are not moved by a runtime override change; new connections use the selected outbound. When the override is cleared, Policy Manager applies the approved engine/all-unavailable fallback policy (`direct_on_failure=true` explicit DIRECT; `false` blocking); Xray `fallbackTag` is not assumed active until actual runtime state/policy is confirmed, and the UI does not claim direct observation of a connection's selected outbound.

Server/subscription lifecycle (D-37) cleans preference/override on deletion and subscription removal; deleting a subscription preserves profiles/rules; no servers means Xray stopped, autostart unable to start it, adding a subscription later does not autostart, and no dangling target exists. Autostart preference is preserved across upgrade and unnecessary Xray restarts are forbidden.

### 16.10 Normalized routing profile, rule model and HAPP boundary

VPN Manager owns one normalized profile/rule model (D-39) and compiles it deterministically into Xray JSON; this is configuration/validation data, not a second runtime engine. All modes share one compiled structure of ordered rules plus explicit default; mode is a preset/UI distinction that preserves existing semantics: Global Proxy has explicit default PROXY with optional ordered exceptions (e.g. DIRECT/BLOCK rules), Global Direct has explicit default DIRECT with optional ordered exceptions (e.g. PROXY/BLOCK rules), Selective Routing has explicit ordered rules and explicit default DIRECT or PROXY. A global preset never discards user rules. Legacy v1 profiles (`route_order`, `global_proxy`, `lists.direct`, `lists.proxy`) migrate deterministically: `global_proxy` sets default PROXY/DIRECT, existing lists are retained as ordered rules in existing `route_order` expansion order; migration never changes outcomes. No mode or default silently becomes BLOCK; BLOCK is available as a per-rule action.

Every rule has an ID, explicit order, condition groups and action. Different condition types in one rule are AND; multiple values in one condition are OR; **duplicate condition groups of the same condition type in one rule are rejected** (D-52; never merged or guessed), so each rule maps unambiguously to one flat Xray rule object; rules execute in explicit order; first match wins. Actions map to fixed internal outbounds: DIRECT → `direct` (freedom), PROXY → the approved balancer/proxy outbound, BLOCK → `blackhole` (`protocol: blackhole` tag `blackhole`). Every configuration includes an explicit catch-all rule for the mode/default and a non-accidental outbound order; no traffic can fall through to Xray's implicit first-outbound default. Invalid, ambiguous, duplicate or unsupported rules are rejected, not reinterpreted. Pinned `xray run -test -c <path>` validates the generated configuration before activation.

Condition capability/necessity (details and source classification in report `analysis/192`): v1 user-exposable required conditions are domain exact (`full:`), domain suffix (`domain:`), IP/CIDR, GeoIP category, GeoSite category and port/range. Keyword, regular expression, nested AND/OR, arbitrary NOT, protocol condition, source IP/port, local IP/port, inbound tag, user/email, process, attrs, vlessRoute, webhook, localOS and ASN are excluded or deferred. Source IP is technically present for TPROXY-preserved LAN clients but is not exposed: device identity, per-device mode and Always DIRECT belong to Policy Manager, not Xray rules. Process matching is not LAN-client visibility and is excluded. Native sniffing is used on the TPROXY inbound with `routeOnly: true` set explicitly to populate domain rules without rewriting the original destination; sniff failure/unknown domain falls through to ordered IP/port rules and the explicit default, never implicit DIRECT. All three native `domainStrategy` values (`AsIs`, `IPIfNonMatch`, `IpOnDemand`) remain in the model, API, HAPP import and UI; no DNS interception or DNS policy is installed in Phase 6. The reserved Xray `dns` section and the Phase 7 DNS Manager integration contract are defined in §16.8 and D-50.

HAPP is an approved input/reference format only (D-40). The importer preserves `RouteOrder` group precedence by expanding declared groups into ordered rules (never flattening to three unordered arrays), maps `GlobalProxy` to explicit default, `DirectSites/DirectIp/ProxySites/ProxyIp/BlockSites/BlockIp` to rule conditions/actions, checks `Geoipurl`/`Geositeurl` as provenance/source references, treats `LastUpdated` as metadata, and reports all imported, ignored, unsupported and attention-requiring fields plus semantic differences. DNS fields (`RemoteDNS*`, `DomesticDNS*`, `DnsHosts`), `FakeDNS` and `UseChunkFiles` are not implemented in Phase 6; unknown matcher syntax or unrecognized `RouteOrder` tokens are rejected/flagged, not guessed. HAPP DNS/FakeDNS belongs to Phase 7/separate approval only. Mihomo/Clash and sing-box (including `.srs` and rule providers) are permanently excluded (D-41).

### 16.11 RoscomVPN data source, native geodata updater and AX3000T assessment

RoscomVPN is the selected data source (D-42): `hydraponique/roscomvpn-geoip`, `hydraponique/roscomvpn-geosite`, `hydraponique/roscomvpn-routing`. Verified artifacts are native Xray/V2Ray `.dat` files; canonical mutable release URLs are `https://github.com/hydraponique/roscomvpn-geoip/releases/latest/download/geoip.dat` and `https://github.com/hydraponique/roscomvpn-geosite/releases/latest/download/geosite.dat`. RoscomVPN GeoIP publishes only its own categories (`direct`, `whitelist`, `private`); GeoSite uses `category-ru`, `category-geoblock-ru`, `whitelist`, `private`, `youtube`, `telegram`, `github` and others; standard `geoip:ru`/`geosite:google` are not assumed. `.sha256` sidecars are unsigned (accepted limitation); bundling of initial `.dat` files is not approved and the package-shipped seed option is eliminated (D-48); CDN mirrors can lag; no `.mrs`/`.srs` or conversion pipeline is used. Source selection is not reopened without a concrete defect.

Ownership (D-43/D-44): RoscomVPN publishes; Xray downloads/replaces/reloads through native top-level `geodata {cron, outbound, assets[{url,file}]}`; VPN Manager only configures URLs/schedule and exposes honest status/errors. Initial normative schedule is `@every 24h` (24 hours, configurable via `geodata.cron`, which accepts standard cron or `@every` >= 1 minute), using the existing `direct` outbound for deterministic non-tunnel download. Assets are `/usr/share/xray/geoip.dat` and `/usr/share/xray/geosite.dat`, which must exist before startup. No parallel downloader, updater daemon, cron entry, conversion pipeline or data manager is introduced. Native updater has no immediate startup run and no missed-schedule catch-up; `SkipIfStillRunning` prevents overlap; HTTP/2-over-uTLS HTTPS download, 256 MiB post-decompression cap, same-directory temp/backup swap, sequential asset replacement, and reload of GeoIP then GeoSite are source-confirmed.

**Initial installation/bootstrap conflict (D-48; CLOSED for bundling by Task 192; initial provisioning method clarified by Task 265: explicit user-triggered Download or explicit local import/manual placement).** The approved UX (LuCI Routing tab offers installation of standard RoscomVPN GeoIP/GeoSite datasets after explicit user confirmation, downloaded by Xray's native updater) cannot be satisfied by Xray v26.11.9 when one or both `.dat` files are absent: `infra/conf/geodata.go` validates only URL/cron; `app/geodata.New` rejects any asset failing `filesystem.ResolveAsset` (`os.Stat`; missing/non-regular file error); routing geodata matchers also fail at startup when referenced `.dat`/codes are missing; `Instance.Start` only starts cron and the first run is at the first scheduled instant (no immediate run/catch-up). Task 192 (owner-approved, CLOSED for bundling) decided: bundling the initial `.dat` files is not approved; the package-shipped seed option is eliminated. Initial provisioning is the explicit user-triggered Download action in the shared GeoData Library (approved by the Task 253 assignment and recorded in `analysis/14` §23), or explicit local import/upload/manual placement: Download requires an explicitly confirmed registered URL and explicit user action, validates and atomically publishes the local `.dat`, never runs automatically and never triggers Apply or Xray restart; no hidden bootstrap or parallel updater exists. No parallel `wget`, helper downloader, hidden seed, process or conversion pipeline is added without explicit approval. GeoIP/GeoSite rules are unavailable until the assets exist and the engine has loaded them.

Native limitations are normative: no checksum/signature/content validation before replacement; assets are not an atomic pair (a failed second reload can leave new GeoIP matchers with rolled-back files); per-registry atomic swap does not prove pair rollback; no fsync; hard kill mid-swap can leave a missing target; no status API/metrics/last-result; info logs may be invisible at default level; missing initial files/startup fatal; no startup temp cleanup; no retry loop. Source-confirmed download details: 30 s read-idle timeout and 30 s TLS handshake timeout; **no total download deadline**; 256 MiB post-decompression cap; sequential per-asset download to same-directory temp files; no free-space preflight; `SkipIfStillRunning`; `reload()` invokes both `IPReg.Reload` and `DomainReg.Reload` before errors are combined and file rollback does not undo registry updates. Last-known-good files are preserved on download/reload failure where native swap permits; no stronger guarantee is claimed. Observability is limited to file presence/size/mtime, free-space/storage observation and sanitized observed Xray errors — never an invented success or update timestamp; read-only platform preflight/monitoring must not become a second updater (D-49).

Resource assessment: verified current artifact sizes as of 2026-12-21 are `geoip.dat` ~436,390 B and `geosite.dat` ~68,403 B (~493 KiB total); these are file sizes, not RAM. Existing AX3000T measurements show Xray RSS ~30.7–31.8 MB and `vpnmand` ~18.5 MB (Task 157), but peak RAM/CPU during download/swap/reload, overlay/temp/backup storage headroom, low-memory behavior, live traffic impact and hard-kill recovery are NOT TESTED on AX3000T. `/usr/share/xray` on overlay and transient `.tmp`/`.bak` space are required; no RAM estimate is inferred from file size. Bounded target procedure and acceptance criteria are in scenario 286 and report `analysis/192`; target-only values remain NOT TESTED.
