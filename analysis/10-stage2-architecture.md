# Document №10. Stage 2: Go daemon and subsystems architecture

**U9 actualization (2026-11-26, rev. 2), superseded in part by the owner decision recorded in `analysis/14` (DNS Manager approved for Phase 7).** Active components: Core/Supervisor, Policy Manager, Xray Manager (Observatory, balancer, `fallbackTag`, manual override generation), Subscription Manager, Profile Manager, Device Manager, Transaction Manager, Storage, audit, API/ACL, LuCI. **DNS Manager is approved for v1 as Phase 7** (after Phase 6 Routing & Policy Manager) and owns DNS policy, DNS configuration and DNS runtime only; it is not yet implemented. Policy Manager remains the sole owner of nftables, fwmarks, `ip rule` and routing tables. **Failover Manager and Blocklists Manager remain absent**; their descriptions in §4 are historical. There is no general event journal, analytics or resource monitoring in v1. The application does not store server availability state: the source is Xray Observatory (§5). The §8.4 diagram concerns removed failover and is historical; current behavior is in №20 §3.

**D-06 Phase boundary (owner Option 1, Task 165, 2026-12-19).** The Transaction Manager and full D-06 staged apply/trial/commit/rollback are **Phase 6** components and are not implemented in Phase 4. Phase 4 does not provide a partial Transaction Manager; until Phase 6, `vpnmanager.config.apply` and `vpnmanager.config.discard` return `VM_ERR_UNSUPPORTED`. Stop/Start is not an approved substitute for D-06.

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

`DEGRADED` has an underlying reason: `ENGINE_DOWN`, `POLICY_NOT_APPLIED`, `TRAFFIC_UNVERIFIED`, `CONFIG_STALE`, `STALE_SIGNALS`, `RESIDUAL`, `COLD_START`. The reasons `SERVER_UNREACHABLE` and `DNS_FAIL` were removed in U9: server availability is a subject of Observatory and is not stored by the application. DNS states were removed under U9 and are reintroduced at the approved contract level for Phase 7; until Phase 7, DNS is standard and is outside states (№18 §6.1, №20 §3.1, №14 §1.12).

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
    ROLLING_BACK --> DEGRADED: last-good not applied (ENGINE_DOWN)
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
| 2 | `intent=disabled` and process stopped and no rules | `DISABLED_BY_USER` |
| 3 | `intent=disabled`, but process/rules still present | `STOPPING` (until timeout), then `DEGRADED/RESIDUAL` |
| 4 | WAN/PPPoE without default route | `WAN_DOWN` |
| 5 | explicit emergency latch — a separate emergency action, not a consequence of launch failure or failed rollback | `EMERGENCY_DIRECT` |
| 6 | no live outbound among subscription servers (by Observatory), `direct_on_failure=true` | `FALLBACK_DIRECT` — computed from gRPC API data (OQ-14 B); the `fallbackTag` application fact is not observed |
| 6a | same, `direct_on_failure=false` | `FALLBACK_BLOCK` — same condition |
| 7 | process absent with `intent=enabled` | `STARTING` (within timeout) → `DEGRADED/ENGINE_DOWN` |
| 8 | process present, policy absent | `DEGRADED/POLICY_NOT_APPLIED` (UI must show “traffic goes direct”) |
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
| P8 `ROLLBACK` | restore policy/config/process from last-good, traffic verification | on failure — `DEGRADED/ENGINE_DOWN`, policy is preserved, no automatic DIRECT (§7.3, №20 §8.2) |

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
- If last-good is absent or invalid → `DEGRADED/ENGINE_DOWN`: intercept is not raised, policy is not removed, there is no automatic transition to DIRECT, UI shows the reason. `EMERGENCY_DIRECT` is not set in this case: it requires a separate explicit emergency action (§7.1 P8, №20 §8.2, REQ-169).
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
| Xray crashed after start | Xray Manager/launcher child exit + PID | rules are preserved; the listener is dead | `DEGRADED/ENGINE_DOWN` | the child exit is detected and reported as `DEGRADED/ENGINE_DOWN`; `vpnmand` survives (D-16); procd does not restart the child and `respawn 3600 5 5` applies to `vpnmand` only; no automatic retry loop; recovery only by explicit admin action (D-16) | brief intercept failure; with `direct_on_failure=false` DIRECT is not enabled |
| Configuration error | `xray -test` | cancel the apply | `config=Invalid` | last-good | none |
| No outbound connection | preflight/trial | rollback | `DEGRADED/TRAFFIC_UNVERIFIED` | last-good; server selection belongs to Xray, not to the application | none/brief |
| nft error | `nft -c`/exit | do not apply | `DEGRADED/POLICY_NOT_APPLIED` | last-good | DIRECT with a warning is possible |
| `ip rule`/route error | exit code | rollback the policy | `DEGRADED` | last-good | no dead port |
| WAN/PPPoE down | netifd/ubus | do not hold the server responsible | `WAN_DOWN` | wait for WAN + verification | there is no internet over WAN |
| DNS does not answer | external check (read-only) before Phase 7; DNS Manager diagnostics after Phase 7 | before Phase 7, do not intervene: DNS is standard OpenWrt DNS and outside VPN Manager DNS management; after Phase 7, DNS Manager handles it under the approved DNS contract | before Phase 7, the VPN service state does not change and DNS is outside VPN Manager states; after Phase 7, DNS state is owned by DNS Manager | before Phase 7, standard OpenWrt DNS or a user action; after Phase 7, DNS Manager recovery within its ownership boundary | sites do not open |
| `dnsmasq` crashed | procd/ubus | before Phase 7, outside the application's area: the application does not manage DNS; after Phase 7, DNS Manager handles it under the approved DNS contract | the VPN state does not change | before Phase 7, standard OpenWrt; after Phase 7, DNS Manager recovery within its ownership boundary, using the Policy Manager interface for any network-policy change | sites do not open |
| Daemon crash | procd | restart the daemon | `UNKNOWN` → recomputation | recovery from the transaction journal | the state may flicker |
| Reboot during apply | phase journal | discard the unfinished transaction | `ROLLING_BACK` → `ACTIVE` or `DEGRADED/ENGINE_DOWN` | last-good | brief DIRECT |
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
| Table number and fwmark | 1000 / `0x1000` proposed, availability to be checked | №14, preflight |
| nft chain priority | `prerouting −150` only; `forward −5` is not applied (no Guard) | №14, W-02 |
| Trial duration and rollback budget | requires testing (W-04) | №14 |
| ~~DoH transport (own vs `https-dns-proxy`)~~ | **superseded U9, then superseded again 2026-12-21**: DNS Manager approved for v1 as Phase 7 (owner decision `analysis/14` §1.11); DoH/DoT handling remains an open question for Phase 7, not a reminder | `analysis/14` §1.11, ROADMAP Phase 7 |
| Behavior under offload | requires testing (W-02) | №14 |
| Exact entity limits | proposed, verify against RAM | №13 |
| Priorities, Maintenance | **added** 2026-11-22 | №18, №20 |
| ~~Blocklists~~ | **superseded U9 (2026-11-26)**: the subsystem is excluded, №19 is a historical document | №22 §5 |
| ~~Ring journal size, rotation and retention (W-07)~~ | **superseded U9 / O-2**: no event journal; log limits are fixed by O-2, actual memory use is W-15 | №13 §8, №52 §9.6 |
| Parent/child failure propagation and the Xray restart trigger | **closed by D-16 (2026-12-02)**: `vpnmand` survives unexpected child Xray exit; procd does not restart the parent; no automatic Xray restart; state becomes `DEGRADED/ENGINE_DOWN`; recovery only by explicit admin action. The open question about terminating `vpnmand` is removed. Remaining technical questions (detection, event delivery, state publication, explicit restart) are listed in 14 §13. | owner decision (closed), then №71, №20, №52 |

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
