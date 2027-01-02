# Document 20. State Schemes: VPN Service, Subscription, Devices, Maintenance (U9)

Date: 26.11.2026 (U9 revision).
Basis: specification v1.0 §7 (VPN states), §13 (reliability, Maintenance Mode); owner decisions U9 (26.11.2026); D-14 and the six signs (No. 10 §5.2) are preserved.
Status: **[У]** consolidated model. The previous U8 revision (server failover states, `last_working_server`, Blocklists) has been replaced: these entities do not exist in U9. DNS states were removed under U9 and are reintroduced at the approved contract level for Phase 7 by the owner decision recorded in `analysis/14` §1.11; they are distinct from Xray and routing states.

**Phase 6 closure note (2026-12-21; D-22…D-33; Task 187 update 2026-12-22 D-34…D-45; Task 188 correction 2026-12-22 D-46…D-52).** This revision supersedes the U9 statements that `direct_on_failure` never allows DIRECT on Xray exit, that failed rollback is only `ENGINE_DOWN` with no separate policy emergency, and the old selection-controller model. The source of probes remains Xray Observatory; automatic selection is native Xray Balancer/strategy behavior (D-46) and manual mode uses approved `RoutingService` methods `GetBalancerInfo`/`OverrideBalancerTarget` within the D-47 boundary (P6-01 closed by D-38/D-46). Internal per-device failover states and custom probes remain removed. `FALLBACK_*` describes the all-servers-unavailable selection condition while Xray runs; engine failure, manual stop, policy apply failure, failed rollback, WAN_DOWN and early boot are represented separately as specified below. Routing rule modes/actions (including per-rule BLOCK) and the Xray-native geodata updater are not VPN service states; they are defined in §4.4 and §5.1.

**What was removed from the model:** custom `server_health` probing, `SWITCHING`, per-device `PROXY_FALLBACK_DIRECT`, custom probe thresholds, `last_working_server`, Blocklists states, “server health” as a stored entity. DNS states and DNS fallback remain Phase 7 concerns under the owner decision recorded in `analysis/14` §1.11.

---

## 1. Three independent axes (do not mix)

| Axis | What it describes | Where stored | Who changes it |
|---|---|---|---|
| **Intent** (`intent`) | whether the user wants VPN or not | Flash (`settings.json`) | only the user through the API |
| **Configuration** (`config_state`) | saved / applied / pending / invalid | Flash | Transaction Manager |
| **Actual state** (`runtime_state`) | what is really happening now | computed, `/tmp` is only a hint | Core from signs |

**Invariant:** `runtime_state` is never derived from a written flag. `state.json` with `config_state=Applied` does not make the system `ACTIVE` (D-14, specification §7).

Separate from the three axes there are:

- **server selection mode** — `auto` (exact native strategy/Observatory semantics, D-46) or `manual` (persistent preferred server with runtime override; automatic backup/return is not provided in v1, D-47 Option B, Task 192); no derived availability thresholds; raw Observatory remains the only probe source;
- **subscription operation state** — `idle` / `updating` / `ok` / `error` (with preservation of the previous set);
- **auto-update setting** — disabled (by default) or 6 / 12 / 24 hours.

These entities are not VPN service states and do not change `runtime_state` by themselves.

---

## 2. Actual VPN service states

| State | Meaning | Condition (by priority, first match) |
|---|---|---|
| `APPLYING` / `ROLLING_BACK` | a transaction is running | active apply/rollback phase |
| `MAINTENANCE` | explicit maintenance mode | `maintenance=on` (does not cancel policy) |
| `DISABLED_BY_USER` | user-requested stop (not a crash) | `intent=disabled`, no Xray process, and the approved stop policy is applied: `direct_on_failure=true` → VPN-intended traffic DIRECT (interception removed); `false` → VPN-intended traffic blocked (fail-closed policy retained); Always DIRECT devices continue DIRECT. UI reason `USER_STOP`, distinct from `ENGINE_DOWN` |
| `STOPPING` | shutdown in progress | `intent=disabled`, but process/old policy still exist (until timeout) |
| `WAN_DOWN` | no external channel; separate from server failure | no default route / L3 / link; has priority over VPN fallback; preserve network policy, do not switch to DIRECT merely because WAN is down; resume after WAN recovery without Manager restart |
| `EMERGENCY_DIRECT` | explicit emergency removal of interception | historical explicit emergency action only; **not** an automatic consequence of Xray start failure, engine failure, failed rollback or Policy Manager failure (D-23, REQ-169, REQ-198) |
| `FALLBACK_DIRECT` | all suitable servers unavailable while Xray runs, `direct_on_failure=true` | Observatory provides no available outbound; VPN-intended client traffic goes DIRECT. **Derived model state**, not directly observed (§3.1) |
| `FALLBACK_BLOCK` | all suitable servers unavailable while Xray runs, `direct_on_failure=false` | same, but VPN-intended traffic is blocked (`fallbackTag` = `blackhole` plus Policy Manager fail-closed policy); no exit to DIRECT. **Derived model state** (§3.1) |
| `STARTING` | startup | no process with `intent=enabled` (within the timeout) |
| `DEGRADED` | partial failure | sub-reason below |
| `ACTIVE` | everything confirmed | six signs fresh and positive |
| `UNKNOWN` | insufficient signs | signs stale/unavailable |

`DEGRADED` sub-reasons: `ENGINE_DOWN`, `POLICY_NOT_APPLIED`, `POLICY_EMERGENCY`, `TRAFFIC_UNVERIFIED`, `CONFIG_STALE`, `STALE_SIGNALS`, `RESIDUAL`, `COLD_START`. `POLICY_EMERGENCY` is entered only when restoration of the previous policy fails: report a critical policy error and do not silently remove interception or transition VPN-intended traffic to DIRECT (D-23). There is no persisted “server unavailable” service state: outbound availability is the derived view of Observatory, not a custom service state machine.

**Separate conditions, not duplicate states:**
- **Xray engine failure** (`DEGRADED/ENGINE_DOWN`, D-16/D-26): `vpnmand` survives, no automatic Xray restart/timer/watchdog, explicit admin recovery; policy behavior follows `direct_on_failure` (D-22): `true` → explicit DIRECT fallback for VPN-intended traffic, `false` → fail-closed blocking. Running Xray alone never yields `ACTIVE`.
- **All servers unavailable** while Xray runs: `FALLBACK_DIRECT` or `FALLBACK_BLOCK` by `direct_on_failure`; native selection/`fallbackTag` applies per D-46 (and the D-47 boundary for manual override); no target from the native strategy triggers the same approved fallback.
- **Policy application failure** (`DEGRADED/POLICY_NOT_APPLIED` or preserved last-good working state): if a previous working policy exists it is preserved/restored; if none exists VPN is inactive and not reported active/protected; failed apply is never success.
- **Rollback failure** (`DEGRADED/POLICY_EMERGENCY`): critical error, no silent DIRECT, explicit recovery consistent with last verifiably applied state.
- **Initial activation failure:** no previously working policy → VPN inactive (`DEGRADED/POLICY_NOT_APPLIED` or `STARTING` timeout), never `ACTIVE`; no silent DIRECT.
- **VPN restoration after Manager start at boot:** follows autostart and `direct_on_failure`; until policy is successfully applied it is not protected. Policy Manager's applied generation always includes the router-local destination bypass (`fib daddr type local return`) before TPROXY, so applying capture policy never blocks SSH/LuCI/other router-local services. API/ubus registration is completed before component startup; if registration fails, components do not start and no interception is applied (Task 203, D-55; clarified in Task 204). This includes an explicitly empty `-ubus-socket`, ubusd connection failure, object registration rejection, partial registration, registration timeout and cancellation: startup exits non-zero and releases the transport. With effective intent disabled, an empty ubus socket remains a non-intercepting diagnostic mode (Xray is not started, Policy Manager does not Apply). Startup remains observable and recoverable through the normal management path.
- **Early boot before Manager initializes policy:** accepted leak risk (D-25); no early-boot protection state/claim, no extra init/watchdog. It is not `ACTIVE`/protected.

**Invariants:**

1. `ACTIVE` is impossible without fresh traffic proof (S6) and confirmed applied policy (S4/gen). Running Xray alone, or writing last-good, is insufficient.
2. `DISABLED_BY_USER` is not an error, does not start recovery and does not create `DEGRADED`; with `direct_on_failure=false` the stop policy blocks VPN-intended traffic and this is intentional, not a failure.
3. Any state in which VPN-intended traffic goes DIRECT with `intent=enabled` must have a warning and an event; Policy Manager failure never transitions to DIRECT.
4. The six signs (S1–S6) and their TTLs are No. 10 §5.2; they are not redefined here.
5. Raw Observatory data is not stored as a custom health entity. Phase 6 publishes raw `alive`/delay/freshness as observation only and implements no derived multi-failure/multi-success counters (D-46/D-51); no own probe, timer or parallel health daemon exists.

---

## 3. `FALLBACK_DIRECT` and `FALLBACK_BLOCK`

| Aspect | `FALLBACK_DIRECT` | `FALLBACK_BLOCK` |
|---|---|---|
| Condition | `direct_on_failure=true` and no available server while Xray runs | `direct_on_failure=false` and no available server while Xray runs |
| What happens | VPN-intended traffic goes DIRECT (`fallbackTag` = DIRECT, plus explicit Policy Manager fallback on engine failure) | VPN-intended traffic is blocked (fail-closed policy; `fallbackTag` = blackhole), safe failure |
| What does not change | Always DIRECT remains DIRECT; UDP by default DIRECT remains DIRECT; router system traffic is not affected; `intent`, configuration, profiles, strategy do not change | same |
| Warning | permanent, visible on all tabs, not hidden | permanent; wording “VPN unavailable, traffic blocked” |
| Exit | Xray Observatory again provides available outbound → traffic returns to the balancer | same |
| Who determines it | Native Xray Observatory/balancer/strategy (D-46) plus approved `GetBalancerInfo`/`OverrideBalancerTarget` for manual mode (D-34/D-47); native `fallbackTag` applies when override is empty and strategy yields no target; Policy Manager applies explicit fallback on engine failure | same |
| How the application learns | from local gRPC `ObservatoryService.GetOutboundStatus` raw observations and derived fallback (`source=derived`); no D-29 thresholds; actual selected outbound/`fallbackTag` use is not directly observed (§3.1) | same |

**What is not in the model:**

1. Per-device failover states or per-device `proxy_fallback`; `direct_on_failure` is global.
2. A parallel server-health daemon, own probes or an ordered server priority list.
3. Manual selection: the Task 187 temporary-backup/return-after-three-successes lifecycle is superseded by D-46/D-47. Only source-confirmed behavior is specified (override set/clear via the two RPC methods, persistence of preference, cleanup on deletion, loss on Xray restart); automatic backup/return is not provided in v1 (D-47 Option B, Task 192).
4. Automatic selection: no manager controller or no-return/sticky promise exists; exact native strategy behavior applies (D-46), and `random`/`roundRobin` are not promised to keep one persistent active server.
5. Treating Policy Manager failure as `FALLBACK_*`: policy failure preserves last applied policy or enters `DEGRADED/POLICY_EMERGENCY`; it never uses `direct_on_failure`.

**What is approved and preserved:** with `direct_on_failure=true`, VPN-intended traffic may go DIRECT in the approved engine/all-servers-unavailable/manual-stop/boot-restoration situations, with warning and event; with `false` it is blocked. A silent PROXY→DIRECT transition without warning/event is impossible.

The boundaries of this guarantee (what is blocked and what is not) are defined in No. 18 §7.3.1; observability of state by the application is OQ-14 (§3.1).

### 3.1 Observability of `FALLBACK_*` (OQ-14, variant B — closed 27.11.2026)

`FALLBACK_DIRECT`/`FALLBACK_BLOCK` is actual Xray behavior, not a state measurable by the application. In U9 there is no standard channel through which the daemon learns “all servers are unavailable”: the custom probe was removed together with failover, and `fallbackTag` is internal Xray logic.

**Five levels that must not be mixed:**

| Level | What it is | Who determines it | Available to the application |
|---|---|---|---|
| 1. Model state | the rule “no live outbound among subscription servers → traffic goes to `fallbackTag`” | U9 architecture and Xray configuration | yes, as a description (No. 18 §7.3) |
| 2. Actual Xray state | which outbound is actually selected for a particular flow | Xray at connection time | **no**: the API does not report the selected outbound |
| 3. Observed state | `alive`, `delay`, `last_try_time`, `last_seen_time` per outbound | gRPC `ObservatoryService.GetOutboundStatus` | **yes** (OQ-14, variant B) |
| 4. Computed state | “no live outbound in the subscription set” → `fallbackTag` is expected to trigger | daemon from level-3 data | yes, only with the mark “derived” |
| 5. Published state | `status` fields (`servers`, `fallback`, `observability`), Dashboard banners | application daemon | yes, with separation “observation / derived” |

Hence: `FALLBACK_*` in tables and diagrams is level 1, while the published state is level 4. The application computes the expected state from level 3, but does not observe the fact of level 2. Therefore observation (`alive`, `delay`, freshness) and separately the derived `fallback` with an explicit mark are published; the wording “Xray applied `fallbackTag`” is forbidden.

**OQ-14 decision (27.11.2026, variant B).** Source — gRPC `ObservatoryService.GetOutboundStatus`; listener only on `127.0.0.1`; only this service is included in `api.services`; `metrics`, `/debug/vars` and a separate HTTP listener are not used; access from LAN/WAN is forbidden. Technical details and response fields are No. 21 §4.3, REQ-168.

| Variant | What it gives | Limitation |
|---|---|---|
| gRPC `ObservatoryService.GetOutboundStatus` | status of each outbound: `alive`, `delay`, `last_error_reason` | requires enabling the Xray API with `api.listen` on loopback; no separate inbound is needed (clarified in U9-H2) |
| `metrics` listener, `/debug/vars` | the same status in the `observatory` section | requires a local HTTP listener |
| Own daemon probe | does not require an Xray interface | contradicts U9: return of an own health mechanism and extra traffic |

**Variant B is chosen.** None of the variants reports which outbound is selected right now: availability is an observation, fallback is a computation. Variants `metrics`/`/debug/vars` and an own probe are rejected: the first creates an unauthenticated HTTP interface, the second returns an own health mechanism.

**Publication rules after OQ-14:**

1. `servers` is observation: `alive`, `delay`, `last_try_time`/`last_seen_time` and a freshness indicator. The `fallback` field is derived: `{active: bool, mode: direct|block, source: "derived", basis: "no_alive_outbound"}`. It is not presented as a direct observation of Xray's actual selection.
2. The Dashboard separates three independent things: Xray process status (S2), Observatory results (S3 — only when the API is available) and service state by signs (S1–S6). An API read error is `observability=error`, not Xray failure and not VPN failure.
3. An empty status list is a valid API response, not an error: it means “no results yet” or “the selector matched nothing”. “Unknown”/`observability=no_data` is published, not `unavailable`.
4. When there are no fresh data, `alive` is not rewritten as `healthy` or `unavailable`; the time of the last check is shown.
5. The server list shows what the API reports (REQ-124) and does not attribute to the application knowledge of the selected server or the fact of fallback.

```mermaid
stateDiagram-v2
    [*] --> DISABLED_BY_USER: intent=disabled
    DISABLED_BY_USER --> STARTING: enable
    STARTING --> ACTIVE: S2..S6 ok
    STARTING --> DEGRADED: timeout
    STARTING --> UNKNOWN: signs unavailable
    %% dotted — model transition; entry/exit computed from Observatory data (OQ-14 B), not observed directly
    ACTIVE -.-> FALLBACK_DIRECT: no available outbound, direct_on_failure=true
    ACTIVE -.-> FALLBACK_BLOCK: no available outbound, direct_on_failure=false
    FALLBACK_DIRECT -.-> ACTIVE: Observatory again provides available outbound
    FALLBACK_BLOCK -.-> ACTIVE: Observatory again provides available outbound
    ACTIVE --> APPLYING: new config / strategy change / manual override
    APPLYING --> ACTIVE: trial ok
    APPLYING --> ROLLING_BACK: trial fail
    ROLLING_BACK --> ACTIVE: last-good
    ROLLING_BACK --> DEGRADED: last-good failed (ENGINE_DOWN, policy preserved)
    ACTIVE --> WAN_DOWN: WAN lost
    WAN_DOWN --> ACTIVE: WAN up
    ACTIVE --> MAINTENANCE: user enters
    MAINTENANCE --> ACTIVE: exit + checks ok
    MAINTENANCE --> DEGRADED: exit checks fail
    ACTIVE --> STOPPING: disable
    STOPPING --> DISABLED_BY_USER: process+policy gone
    STOPPING --> DEGRADED: timeout (RESIDUAL)
    DEGRADED --> DISABLED_BY_USER: disable
    %% D-16: unexpected child xray exit while vpnmand stays alive
    ACTIVE --> DEGRADED: unexpected xray exit (ENGINE_DOWN; vpnmand stays alive; no auto restart; direct_on_failure policy applied; explicit admin action only)
    %% D-16/D-22: explicit administrative recovery only (no timer, watcher or automatic retry); D-23 rollback failure enters POLICY_EMERGENCY
    %% General STARTING transitions above (STARTING --> ACTIVE / STARTING --> DEGRADED) apply after admin start too.
    DEGRADED --> STARTING: explicit admin Xray start (D-16)
```

**Note on `WAN_DOWN`.** On WAN loss servers are not treated as guilty: state `WAN_DOWN` has priority over `FALLBACK_*`, and outbound availability is not recomputed by the application.

---

## 4. Manual server selection and strategy

| Aspect | Rule |
|---|---|
| Mode `auto` (D-46) | exact native Xray Balancer/strategy selection using native Observatory observations (`random`, `roundRobin`, `leastPing`, `leastLoad`); default `random`; no persistent manual preference, no manager controller/timer/threshold |
| Manual preference (D-47 boundary) | preferred server P is persisted; explicit action sets runtime override P and confirms via `GetBalancerInfo`; empty-target clear returns to native strategy; override is lost on Xray restart; automatic backup/return is not provided in v1 (D-47 Option B, Task 192) |
| Automatic strategy (D-46) | native strategy semantics per connection; `random`/`roundRobin` choose per connection (no persistent active server; Observatory filter only with `fallbackTag`); `leastPing`/`leastLoad` use observed alive candidates; a single failed observation is sufficient for availability to such a strategy; no replacement/no-return/continuous-movement promise beyond exact native behavior |
| No target from native strategy | with empty override, native `fallbackTag` and D-22 approved engine-failure DIRECT/blocking behavior apply (`true` → DIRECT allowed; `false` → blocked); do not claim fallback active before actual state/policy confirmation; a stale manual override can bypass `fallbackTag` (D-47 limitation) |
| Return to `auto` | runtime override is cleared with `OverrideBalancerTarget(target="")` and confirmed; selected strategy restored; configuration change goes through `APPLYING`; no unnecessary restart for target changes only |
| Successful subscription update | manual preference preserved if selected server remains by exact normalized match; otherwise preference/override cleared and an approved available alternative (random available alternative when no other approved choice) selected; never dangling; failed update preserves last-known-good |
| Deletion / no servers (D-37) | inactive server delete immediate; active server delete selects random available remaining (or approved manual alternative) and cleans override; subscription delete removes its servers and preserves profiles/rules; last subscription may be deleted; with no servers Xray stays stopped, autostart cannot start it, adding a subscription later does not autostart; autostart preserved across upgrade |
| Display | UI shows automatic mode or manual preference, confirmed runtime override from `GetBalancerInfo`, native fallback expectation, and persistent preference separately; raw Observatory state is observation only (no derived thresholds); actual per-connection outbound is not reported by Xray |
| Storage | mode and preferred server identifier are settings; runtime override is runtime-only and lost on restart; no derived counters exist |

Source: existing Xray Observatory is the only probe source; no parallel health manager, own probe, timer or selection controller exists. Automatic selection is exact native Xray Balancer/strategy behavior (D-46); manual mode uses only `GetBalancerInfo`/`OverrideBalancerTarget` within the D-47 boundary (CLOSED, owner-approved Option B; automatic backup/return is not provided in v1). Registering `RoutingService` exposes all its methods to local processes reaching loopback; loopback is not process authorization; `AddRule`/`RemoveRule` are not called. The old U9 single-server-only override table and the Task 187 threshold controller are historical/superseded.

### 4.4 Override and selection-model boundary (D-39/D-46/D-47)

| Event | Persistent preference | Runtime override | Native fallback / action |
|---|---|---|---|
| User selects P | P stored | explicit action sets override P; confirm via `GetBalancerInfo` | override P wins |
| Return to auto | cleared | clear via `OverrideBalancerTarget(target="")`, confirm | native strategy applies |
| P deleted / subscription removed | clear P | clear and confirm; never dangling | choose approved available alternative or native fallback |
| Xray restart | P retained if valid | runtime override reset by Xray; no automatic re-apply in v1 (D-47 Option B) | no stale applied-override claim |
| P unavailable while override active | P retained | **no automatic change specified** | override P can bypass `fallbackTag`; D-47 Option B (Task 192) |
| Automatic mode | no manual preference | no override/controller created | exact native strategy + `fallbackTag`; no replacement/no-return promise beyond native behavior |

**D-47 CLOSED (Task 192, owner-approved Option B; Option A superseded/not selected).** Automatic manual backup/return and automatic cleanup of an unavailable forced override are not provided in v1. Manual mode is a runtime override set and cleared by explicit user action and cleaned on server removal, subscription change, config apply and Xray restart, with the documented limitation that an unavailable forced override can bypass `fallbackTag` until cleared. Automatic backup/return and the no-unavailable-override guarantee move to the post-v1 TODO list.

Routing profiles are separate configuration state: modes Global Proxy/Global Direct/Selective, ordered rules with ID/conditions/action DIRECT/PROXY/BLOCK, explicit default/catch-all; validation failures keep the previous applied profile and never activate an invalid ruleset (D-39). BLOCK maps only to `blackhole`; Always DIRECT/L2 UDP default remain Policy Manager priorities above profile rules.

**Server selection on cold start (native; D-46).** Until Observatory records a result, `random`/`roundRobin` consider unchecked outbound available (they consult Observatory only with `fallbackTag`); `leastPing`/`leastLoad` without observed alive candidates yield no target and may use `fallbackTag`. This native startup window is shown as `DEGRADED/COLD_START` only in diagnostics and is not a service error.

---

## 5. Subscription operation and auto-update

| Operation state | Meaning |
|---|---|
| `idle` | operation not running |
| `updating` | receiving and validating the response |
| `ok` | non-empty response applied atomically; the previous set is replaced |
| `error` | network/HTTP/parse/empty result; **the previous set is preserved entirely** |

Rules:

1. A successful non-empty response atomically replaces the server set; internal IDs are recreated.
2. An error and an empty result (0 servers) do not change the saved set.
3. After an error there is no own retry loop: the next attempt is a scheduled run or a user action.
4. A successful update preserves a manual preference if the selected server is found in the new set by exact match of the normalized connection configuration (No. 13 §3.1); if it disappeared, preference and runtime override are cleared, `override.reset` is published and an available alternative is selected (random available alternative if no other approved choice) so no dangling target remains (D-37). If the update requires Xray restart, the controlled-application warning/disruption rule applies; failed update preserves last-known-good.
5. Auto-update is disabled by default; when enabled intervals 6 / 12 / 24 hours are available, the default value is 24 hours; the first **scheduled** run is performed after the selected interval, an immediate first request is not approved; then it runs on OpenWrt's standard schedule (`crond`). Manual download is always available.
6. The schedule is not shown in the UI. Complex matching of servers between subscription versions, `identity_fields`, `credential_fingerprint` and history-based recovery are not used.
7. **No-server lifecycle (D-37):** deleting the last server or last subscription leaves Xray stopped; autostart cannot start Xray with no servers; adding a subscription after the VPN was stopped or the last subscription deleted does not automatically start Xray; profiles and routing rules survive subscription deletion; autostart preference survives upgrade. Runtime override and persisted preference never reference a deleted server.

### 5.1 Native Xray geodata updater (Xray-owned; not a VPN service state)

| State/event | Meaning and required behavior |
|---|---|
| `present` | `geoip.dat` and `geosite.dat` exist as regular files under `/usr/share/xray`; missing initial files are fatal at Xray startup (`app/geodata.New` rejects via `ResolveAsset`/`os.Stat`; routing geodata matchers also fail at startup when referenced files/codes are missing). Exact v26.11.9 offers no native bootstrap download for missing initial assets (D-48): bundling is not approved; initial provisioning is explicit user-triggered Download or explicit local import/manual placement (Task 192; Task 253/265 clarification) |
| `scheduled` | native `geodata.cron` initial `@every 24h`, configurable; no immediate startup run and no missed-schedule catch-up; no VPN Manager timer/cron |
| `updating` | Xray performs HTTPS download via `outbound: "direct"`; `SkipIfStillRunning`; VPN Manager does not duplicate or schedule the operation |
| `swap_reload` | Xray swaps files sequentially and calls reload; works without Xray restart; existing connections are not actively moved, new connections use reloaded registries |
| `failed_lkg` | download/swap/reload failure preserves last-known-good where native swap permits; partial pair/reload failure can leave mixed in-memory versions; no checksum/signature validation; error may be observable only via Xray logs/sanitized error |
| `missing_or_corrupt` | missing initial/incompatible file can fail startup/runtime; no startup temp cleanup; hard kill mid-swap can leave missing target; no invented recovery |
| `status_unknown` | native updater has no status API/metrics/last-result; VPN Manager exposes only file presence/size/mtime and observed error evidence; never fabricates success |

Target-only geodata resource checks (overlay/temp space, peak RAM/CPU, low-memory, live traffic impact, hard-kill recovery) remain NOT TESTED until authorized AX3000T scenario 286; file sizes are not RAM estimates.

```mermaid
stateDiagram-v2
    [*] --> idle
    idle --> updating: manual / scheduled
    updating --> ok: non-empty valid response
    updating --> error: network / HTTP / parse / 0 servers
    ok --> idle
    error --> idle: previous set preserved
```

---

## 6. Devices and discovery (Phase 5, D-17…D-21)

Phase 5 is implemented and host-tested (2026-12-21), target-verified on AX3000T within the `analysis/180` scope, and accepted by the owner on 2026-12-21 (`analysis/14` §1.9); residual verification risks are retained. Temporary DIRECT is removed completely by D-21. The canonical discovery algorithm is `analysis/11` §7.4; the persistent schema is `analysis/13` §4.4.

### 6.1 Permanent device states

| Field | Value | Transition |
|---|---|---|
| `mode` | `follow` \| `always_direct` | changed only by an explicit user API call; exactly two values exist; `default` is invalid |
| `label` | user label or empty | rename; does not change MAC or mode |
| Temporary DIRECT | **does not exist** | removed completely by D-21; no field, state, API, UI, timer, hotplug handler, marker or audit |
| group / profile assignment | **does not exist** | superseded by D-17; no group or profile field, API, UI or routing effect |
| merge / tombstone / TTL cleanup | **does not exist** | superseded by D-17/D-19; a new MAC is a new record; offline records remain until explicit deletion |

### 6.2 Temporary DIRECT — removed

Temporary DIRECT is removed completely from v1 and Phase 5 by D-21 (2026-12-21). There is no overlay state machine, duration, absolute expiry, clock trust, timer, NTP hotplug handler, runtime marker, API method, UI control or audit event. The existing SIGHUP handler remains logged and ignored and is not a wake-up or reload path.

Rules:

1. `mode` is changed only by an explicit user API call and has exactly two values: `follow` and `always_direct`.
2. Device Manager passes persisted desired state (`MAC`, `mode`) to Policy Manager and modifies no firewall/nftables/fwmark/ip rule/routing/DNS resource; Policy Manager reconciles from that state in its approved implementation phase.
3. Deletion is allowed only for a confirmed-offline record and removes the complete device-owned state; online or unknown records cannot be deleted. There is no automatic cleanup or tombstone. A deleted MAC observed again starts in `follow` with empty label.
4. There is no device DNS attribution as a separate Device Manager capability. Before Phase 7, devices use the existing standard OpenWrt DNS behavior. After Phase 7, DNS path selection is governed by DNS Manager and the effective routing/DNS policy, so different devices or traffic classes may use different DNS paths without introducing per-device DNS attribution into Device Manager.

### 6.3 Discovery source states

| Source state | Meaning | Effect on classification |
|---|---|---|
| `ok` (non-empty or empty) | source query/parse succeeded; an empty result is a valid empty result for that source | absence contributes only together with all other installed sources; it is not a source failure |
| `unavailable` | query failed, timed out, unreadable, malformed or LAN scope unavailable | contributes no positive/negative evidence; any device without a fresh positive observation becomes `unknown`, never `offline`; discovery state is `degraded` |
| `not_installed` | optional tool absent (`bridge_fdb` without `/sbin/bridge`) | coverage is `limited`; source is excluded from the available set and does not by itself block offline classification |

**Observation states:** fresh positive (Wi-Fi authorized association, `ip neigh` `REACHABLE`); stale/supporting hint (DHCP lease, `DELAY`/`PROBE`/`STALE`/`PERMANENT`/`NOARP` neighbour, unauthorized hostapd client, dynamic LAN bridge FDB entry). A dynamic FDB entry can remain until the bridge ageing timeout and never by itself proves current presence. A DHCP lease alone, a stale neighbour alone or an FDB entry alone never proves online. A successful empty source is not confused with failure.

### 6.4 Device presence state machine (dynamic, not persisted)

```mermaid
stateDiagram-v2
    [*] --> unknown
    unknown --> online: fresh positive observation
    online --> online: fresh positive still present
    online --> offline: all installed sources ok, no fresh positive
    offline --> online: fresh positive observation
    online --> unknown: source unavailable and no fresh positive
    offline --> unknown: source unavailable
    unknown --> offline: all installed sources ok, no fresh positive
```

A device record is not removed by any presence transition. Source failure therefore cannot delete a record or mass-mark records offline; a successful empty source is evaluated normally. Per-MAC evidence, metadata resolution and deterministic ordering are in `analysis/11` §7.4–§7.5. No background polling loop exists: status is refreshed on list/Resolve requests with concurrent source reads and a bounded timeout.

---

## 7. Logs and diagnostics

There are no log states. Settings and results apply:

| Entity | Value |
|---|---|
| `logLevel` | `debug`, `info`, `warning`, `error`, `none` — standard Xray values; on initial setup the standard Xray default value is used |
| Display | only `access.log` and `error.log`; 20 / 50 / 100 last lines |
| Rotation | standard `logrotate`, separate configuration for the daemon journal and two Xray files, daily run |
| Directives | `daily` + `minsize <threshold>M`; `size` is not used so as not to override the daily interval |
| Threshold | fixed 1 MB for each of the three files — `vpnmanager.log`, `xray/access.log`, `xray/error.log` (O-2, 29.11.2026); the user does not change the threshold |
| Reading parameters | `get_rotation` — read-only; `set_rotation` is absent from the API and LuCI |
| Threshold strictness | the threshold is a rotation trigger condition, not a strict maximum: with `daily` + `minsize` a file may grow beyond 1 MB until the next daily check; peak RAM consumption is not measured (W-15) |
| Archive | exactly one compressed copy per file; replaced on the next rotation |
| Mode | `copytruncate`; Xray is not restarted |
| Manual cleanup | absent; no separate log-deletion button |
| Rotation error | recorded in diagnostics; not turned into a critical Xray error; the original log is not damaged, Xray is not stopped |

Diagnostics may show the time of the last rotation run and its result, but that is not a service state. OpenWrt system logs (`logread`), the application event feed and other logs are not shown in the v1 UI.

### 7.1 Privacy of logs and diagnostic export

| Artifact | What it contains | Rule |
|---|---|---|
| `access.log` | destination addresses and domains, time, volume; with sniffing — extracted names | viewing the last lines in the UI; **not included by default** in export |
| `error.log` | Xray errors, server addresses, failure reasons | viewing in the UI; the last N lines are included in export |
| Diagnostic export | snapshot of status and signs, Xray and firmware version, configuration without secrets, rotation result, last lines of `error.log` | only on explicit user action, with preview and confirmation |
| Backup | configuration, including secrets | a separate artifact with a warning; not part of diagnostics |

**Rules:**

1. No automatic sending: no schedule, no network recipient, no “send to developer”.
2. **The application is not in the write chain** of `access.log`/`error.log`: they are written by the Xray process. Therefore “masking before writing” applies only to artifacts created by the daemon itself — settings audit, status snapshot, application error text, export fields. Raw Xray logs are sensitive regardless of content and are not rewritten by the application.
3. Masking on **display** and on **export** are different operations: display is limited to the last lines, export is limited by composition (REQ-171).
4. Masking IP addresses **does not remove domain names**. If names enter the export (from `access.log` or from error text), they are removed or generalized by a separate operation; “IP is masked” cannot be considered sufficient protection.
5. The user sees the export composition before confirmation and may refuse.
6. Export does not contain the whole `access.log` and does not become a hidden browsing log. Full anonymization is not promised.

### 7.2 Observability and diagnostics states (OQ-14)

Diagnostics distinguishes the following states; they are not interchangeable:

| State | Condition | What is shown |
|---|---|---|
| `strategy_selected` | strategy is saved and applied in the configuration | selected strategy and mode `auto`/`manual` |
| `results_received` | the API returned a non-empty list and it contains at least one fresh record (the same condition gives `observability.state=ok`, §7.2 item 3); freshness of the other records is not assumed | `alive`, `delay`, check time; stale rows are marked separately |
| `no_data` | the API returned an empty list | “No results yet” (not “unavailable”) |
| `no_candidate` | among **fresh** records of the effective selected set (including a manual override) there is no `alive` outbound; stale, missing and unselected records do not enter the verdict (§7.2 item 5); strategy-specific cold-start behavior is described below | “No live servers” (observation); does not prove unavailability of all servers if part of the data is stale or missing |
| `cold_start` | no fresh record of the effective selected set yet; for `leastPing`/`leastLoad` this is the period before the first suitable results | “No results yet” plus a cold-start warning; DIRECT or `blackhole` by `fallbackTag` is explained |
| `fallback_expected` | derived from the running balancer and fresh/stale observations per the strategy rules below | “VPN traffic is probably going DIRECT/blocked” with the mark “derived” |
| `stale` | the list contains no fresh record: for every record `now − last_try_time > TTL` (formula §7.2 accounting for mode and `N`) | “Data is stale” + time |
| `api_error` | gRPC call error with Xray running: `Unimplemented` (service not registered), `DeadlineExceeded`/request timeout | “No connection to the observability interface”; the Xray process is shown separately |

State `fallback_expected` does not mean that Xray actually applied `fallbackTag`: the selected outbound is not reported by the API. No own probe or own failover is created for these states.

**Task 140 diagnostic semantics (pinned Xray v26.11.9).** The verdict uses the running balancer's effective `selector` (a runtime override takes precedence over the candidate set rather than narrowing `selector`), strategy and `fallbackTag`, read from the running configuration; every observed server row remains in `servers[]` with `selected` marking membership. For `leastPing`/`leastLoad`, fallback is derived during cold start (`basis=cold_start`, even with no result yet) and when no fresh or stale selected outbound is alive (`basis=no_alive_outbound`). For `random`/`roundRobin`, fallback is derived only when every selected outbound has a status, at least one fresh record exists, and none is alive: unobserved candidates are considered alive by Xray, so cold start does not justify a fallback claim. Missing candidates, stale observations without an all-dead verdict, and an unreadable running configuration or settings suppress the fallback claim. The actual selected outbound remains unobserved; `source=derived` is preserved.

**Three different failures (U9-H2, report No. 39).** They must not be mixed:

1. **Listener creation error on Xray startup.** `net.ResolveTCPAddr` or `internet.ListenSystem` returns an error, `commander.Start` returns it and `Instance.Start` aborts startup on the first feature error. Xray **does not start**; the application receives an engine-start failure, state is `DEGRADED/ENGINE_DOWN`, rollback to last-good follows the invariants of §8.1. This is not `api_error` with Xray running.
2. **Listener works, but `ObservatoryService` is not registered** (for example a typo in `api.services`). Xray runs, `GetOutboundStatus` returns `Unimplemented`; `observability=error` is published with `error_code=unimplemented`. Xray process failure is not declared.
3. **RPC call error with Xray running** (timeout, `DeadlineExceeded`). `observability=error` is published; process state is taken from S2, not from the error text. `connection refused` by itself is not classified: first it is checked whether the process is running; if not, it is `ENGINE_DOWN`.

**Data freshness (U9-H2).** Freshness is computed from `last_try_time` (time of the last attempt), not `last_seen_time` (time of the last success). A record is fresh if `now − last_try_time ≤ TTL`, where `TTL = T_cycle + grace`. Estimate of the interval between two updates of the same record: with `enableConcurrency: true` — `T_cycle ≤ probeInterval + 2 × max_probe_time`; with `false` — `T_cycle ≤ N × (probeInterval + max_probe_time)`, where `N` is the number of outbound actually included in the `HandlerSelector.Select` sample after prefix matching of `subjectSelector` (not the number of literal array elements), `max_probe_time` is the calculated upper bound of one probe's time (not a configuration field): in v26.11.9 `http.Client.Timeout` is a 5 s constant covering the whole request together with TLS handshake, so `TLSHandshakeTimeout` is not added (No. 18 §7.2.1). `grace` is the approved design value **2 s**: up to 1 s covers truncation of the second-level `last_try_time`, the remainder is the initial margin for execution and scheduler overhead. This is a design value, not a measured characteristic of the target build (§8.2, scenario 135). A record with `last_try_time = 0` is treated as `no_data`, not `stale`. The numbers from the formula are not substituted as approved: `probeInterval` is taken from configuration, `N` from the selector composition. With the approved baseline values (`probeInterval=300s`, `max_probe_time=5s`, `grace=2s`, `enableConcurrency=true`) the calculated TTL is **312 s** (`300 + 2×5 + 2`), not 302 s; the probe interval and timeout are not changed.

**Why the factor 2 (U9-H3).** In concurrent mode all probes of the cycle are started simultaneously, the Observer waits for the last to finish, then performs `Sleep(probeInterval)`. The same outbound in cycle k may finish first and in cycle k+1 last, so the distance between its two updates does not exceed `probeInterval + 2 × max_probe_time`. The previous estimate `probeInterval + max_probe_time` was a lower bound, not an upper bound, and could not serve as a TTL basis. In sequential mode the pause is performed after each probe, including the last, so the cycle equals the sum of durations and `N` pauses. Both estimates are upper bounds for the configured parameters, not measured values.

**`max_probe_time` (clarified after U9-H3 review).** This is a **calculated designation** of the upper bound of one probe's time, not an Xray configuration setting. In the checked version v26.11.9, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9` (`app/observatory/observer.go`) the probe client is created with `http.Client.Timeout` = 5 s and `TLSHandshakeTimeout` = 5 s; there are no configuration fields to control these values. `Client.Timeout` covers the whole request, including TLS handshake, so the two 5 s values are not added; redirects are not performed (`ErrUseLastResponse`). The 5 s bound is a property of the checked source version, not a guarantee of the target build: the actual time of one probe on it is confirmed separately [Т]. No numeric value is assigned in the documentation.

**Strictness of estimates and `grace` (clarified after U9-H3 review).** The `T_cycle` formulas are calculated upper estimates under the accepted timeout assumptions, not strict real-time guarantees. The sources do not set a finite upper bound on scheduler overhead: goroutine startup delay, `Select` and related operations add time to the estimate. In addition, `last_try_time` is stored as a Unix timestamp in seconds, so truncation can understate the computed age of a record by roughly one second. Hence the requirements for `grace`: it must cover (1) the second-level timestamp error — at least one second, (2) target-build overhead, (3) any other confirmed margin needed for safe freshness determination. The approved value is **2 s** (`grace = 2s`): of these up to 1 s covers the timestamp error, the remainder is margin for overhead. The formulas with this value remain calculated upper estimates, not strict real-time guarantees; the value is not confirmed by target-build measurements. If the overhead measured on AX3000T beyond the timestamp error exceeds the remaining margin, the value is not changed by the agent: a separate proposal with measurement results is prepared for the owner (REQ-168, scenario 135).

**Effective `probeInterval` (clarified after U9-H3 review).** In v26.11.9, on zero `ProbeInterval` the Observer uses `sleepTime = 10s` (`app/observatory/observer.go`, `background()`); on a given value it uses that value. Therefore TTL calculation must use the effective interval from configuration and must not assume the default equals 300 s. U9 sets `probeInterval: "300s"` explicitly (REQ-131): absence of an explicit value is a configuration non-conformance, not a reason to accept 10 s as the calculated interval.

**Mixed freshness (U9-H3).** Freshness is assessed **per record**, by its own `last_try_time`; there is no aggregated “fresh list”. Rules:

1. A record is absent or `last_try_time = 0` → `no_data` for that outbound, not `stale`. Value `0` does not normally arise in v26.11.9 (the field is written on every probe) and is treated as a protective check of an incorrect/uninitialized state.
2. `now − last_try_time ≤ TTL` → the record is fresh (`fresh: true`); otherwise it is stale (`fresh: false`), regardless of `alive`.
3. `observability.state = ok` — the list contains at least one fresh record; `stale` — the list is non-empty but has no fresh records; `no_data` — the list is empty; `error` — the API call failed.
4. The list is not declared fresh as a whole because of one fresh record and is not declared stale as a whole if part of the records is fresh: stale rows are marked individually, the summary shows that part of the data is stale.
5. Availability (`no_candidate`, `fallback_expected`) is computed **only from fresh records**. A stale record is counted neither as `alive` nor as dead — it is excluded from the verdict. If there are no fresh records, the availability verdict is not published.
6. `delay = 99999999` is a sentinel “delay not measured”, not a measurement: it is not shown in the UI as a delay and does not participate in comparison.
7. No new external statuses are introduced: a mixed state is expressed through existing fields (`state` and `fresh` in each record). A separate aggregate “partially stale” would change the approved interface semantics and is not introduced without an owner decision.

---

## 8. Startup, recovery and degradation on start

1. **System start.** `intent` is read from `settings.json`. With `disabled` the service is not started: `DISABLED_BY_USER`. With `enabled` — `STARTING`.
2. **Configuration check.** Invalid configuration is not applied: the service remains `DISABLED_BY_USER` (if VPN was not enabled) or `DEGRADED/CONFIG_STALE` with the reason given.
3. **Xray start.** `xray run -test`, then launch through the single launcher inside Xray Manager (Xray is a child process of `vpnmand`, not a separate procd service; No. 52 §8.3). Start failure → `DEGRADED/ENGINE_DOWN`; policy is not removed; the attempt to roll back to last-good is described in §8.2 and is not declared successful merely because the file was restored.
4. **First Observatory results.** Until the first cycle the service remains `ACTIVE` with the diagnostic mark `COLD_START`; there is no own traffic blocking before the check. Through the API this is visible as an empty selected-result set (`observability=no_data` or `cold_start=true`), which is not an API error. For `leastPing`/`leastLoad` there are no suitable results in this window, so `fallbackTag` applies: with `direct_on_failure=true` VPN-intended traffic goes DIRECT until the first cycle, with `false` it is `blackhole`; diagnostics derive fallback with `basis=cold_start`. For `random`/`roundRobin` an unchecked outbound is considered alive, so cold start does not claim DIRECT fallback. This is a known consequence of the configuration, not confirmed protected VPN operation (No. 18 §7.2, scenario 116).
5. **Recovery after daemon failure.** procd restarts the daemon; rules and configuration are preserved; state is recomputed from signs.
6. **After reboot** VPN is not enabled by itself if the user disabled it. Device `mode` is restored from Flash. Temporary DIRECT is removed completely by D-21; no temporary overlay, expiry, clock trust or NTP hotplug state exists.
7. **All servers unavailable** → `FALLBACK_DIRECT` or `FALLBACK_BLOCK` by `direct_on_failure` (§3). This is a model transition: the application does not recompute availability by itself — the expected state is computed from fresh Observatory data (OQ-14 B), and the fact of applying `fallbackTag` is not observed (§3.1).

### 8.1 Invariants of restart and recovery

1. **Single instance (U9-H3).** Only one managed Xray instance runs at a time; the old process is stopped before a new one starts; parallel launch of two instances is not allowed. procd manages **one** `vpnmand` instance; Xray is a child process of `vpnmand`, launched by the single launcher, and does not duplicate rules (owner decision Q-2, 29.11.2026; No. 52 §8.3). **Basis:** the Xray listener sets `SO_REUSEPORT` (confirmed in v26.11.9: `transport/internet/system_listener.go` calls `setReusePort`, `transport/internet/sockopt_linux.go` sets `SO_REUSEPORT`), so port occupancy is not a reliable protection against a second instance: with the same effective UID a second process may successfully occupy the same `127.0.0.1:<port>`, and the kernel distributes incoming gRPC connections between processes. Checking “the port is free” by itself does not prove absence of a race, and the presence of a second listener with `SO_REUSEPORT` is not a safe way to share a port. **The lock contract was approved by the owner on 27.11.2026 (decision No. 4):** the single launcher opens `/var/run/vpn-manager/xray.lock` and takes `flock(LOCK_EX | LOCK_NB)`; launch is allowed only after successful acquisition; on conflict the second instance does not start and the running one is not terminated; the descriptor with the lock is not marked `FD_CLOEXEC` and survives `execve`, so the lock is held for the whole Xray lifetime; the kernel releases it after the last descriptor is closed. The PID file is diagnostics only: it is not a lock and does not prove the process is alive. procd manages one instance, but the fact of a single instance is not guaranteed by singleton alone. Preservation of the FD through exec, holding the lock by the Go process, permissions of `/var/run/vpn-manager` and absence of bypass launch paths are checked technically [`[Т]`], scenarios 137, 142–146, 150–152.
2. **Idempotence of rules.** Rules belong to one table and the project's chains; reapplying replaces them rather than adding duplicates. Verification — rule counters before and after [Т].
3. **Xray restart does not remove policy.** With a dead listener packets are dropped (fail-closed), not sent DIRECT [Т], scenario 107.
4. **Last-good.** The last applied configuration is stored on Flash; the daemon reads it on startup instead of rebuilding from partial data. The last-good file is a saved configuration, not proof of a working engine (§8.2).
5. **`intent` is the single source of the decision** “enabled/disabled”. A restart does not change `intent` and does not enable a VPN disabled by the user.
6. **An interrupted operation** is marked `interrupted`; there are no side effects or “guesses” about completion.
7. **`EMERGENCY_DIRECT` is only an explicit latch** on infrastructure failure, enabled by a separate emergency action. Xray crash, start failure and failed rollback to last-good by themselves do not give DIRECT: the state remains `DEGRADED/ENGINE_DOWN`, interception policy is preserved (§8.2, REQ-169).
8. Traffic preservation in the restart window **is not guaranteed** and is not claimed without scenario 107.

### 8.2 Xray start failure and failed rollback to last-good (U9-H3)

Eight entities that must not be mixed:

| No. | What | Confirmed by |
|---|---|---|
| 1 | Last-good configuration on Flash | last-good file, `config_state` |
| 2 | Attempt to start a new configuration | apply transaction, `xray run -test`, launch through the launcher (§8.1 item 1) |
| 3 | Xray process start error | absence of process, exit code and Xray log, detection by Xray Manager/launcher (see §52 §7–§8); procd does not directly observe child Xray |
| 4 | Attempt to restore last-good | reapplication of the last-good file and repeated launch |
| 5 | Repeated failure for the same external reason | the same occupied `api.listen` → the same error |
| 6 | State `ENGINE_DOWN` | S2: no process with `intent=enabled` |
| 7 | procd behavior | respawn according to init-script settings; the number and interval of attempts are not assigned arbitrarily |
| 8 | Preservation of network policy | rules, `ip rule`, route remain; no unplanned DIRECT |

**Invariants:**

1. The last effective protective policy is not removed because Xray did not start.
2. VPN-intended traffic is never switched to DIRECT on Policy Manager/transaction failure. Engine start failure follows D-22/D-26 separately: with `direct_on_failure=false` fail-closed policy is preserved; with `true` the approved explicit DIRECT fallback may be applied. A failed policy restoration enters `DEGRADED/POLICY_EMERGENCY` (D-23), which is distinct from `ENGINE_DOWN`.
3. Last-good is not obliged to be restored: if it uses the same occupied `api.listen`, a repeated attempt gives the same error. Rollback success is counted only as a confirmed launch, not as writing the file.
4. The last-good file on disk is not proof of a working engine: `config_state=Applied` does not make the service `ACTIVE`.
5. Absence of the child Xray process is determined through Xray Manager/launcher and the child-process observation provided by the contract, not through procd (which manages only `vpnmand`) and not by API error text. The procd state of `vpnmand` and the state of child Xray are different entities (Q-2, D-16).
6. While the process is absent, the failure is not published as `api_error`: `observability` is not an API call error when the engine is absent.
7. Repeated attempts are limited by the approved `respawn 3600 5 5` configuration, which applies **only to `vpnmand` itself** under procd: `threshold = 3600` s, `timeout = 5` s, `retry = 5`. It is not a mechanism for restarting child Xray on initial start failure (§8.2) and is not applied to unexpected termination of an already running Xray (D-16, §8.3). On a series of fast failures (less than 3600 s of operation) up to five repeated launches with a 5 s delay are allowed; the sixth fast failure stops automatic respawn (event `instance.fail`), the service remains stopped, state is `DEGRADED/ENGINE_DOWN`, policy is preserved, DIRECT is not enabled, the reason and the fact of exhausting the limit are visible, further recovery is only by explicit action. Continuous operation of at least 3600 s resets the counter. `retry = 0` (unlimited retries) is not used. This is a limited cycle, not an infinite series of apply/rollback. Delivery of the failure reason to the application by standard means of the target build is a technical check [Т]; automatic receipt of the original `commander.Start` error is not asserted.

**`api.listen` limitations (U9-H3; D-34).** Only an explicit IPv4 loopback listener `127.0.0.1:<port>` is allowed: this is an internal gRPC channel for local access to the Xray API, not an application API. The generator must reject an empty value, `localhost`, IPv6 (`[::1]`), `0.0.0.0`, LAN/WAN address, unix socket (`/path`, `@name`), invalid port and a service list different from exactly `ObservatoryService` and `RoutingService` (No. 21 §4.2 item 1, item 9; REQ-168, REQ-216). No additional inbound, HTTP API, dokodemo-door or separate routing for `api` is created. VPN Manager calls only `GetBalancerInfo`/`OverrideBalancerTarget`; registering `RoutingService` exposes all service methods to local processes reaching loopback, and loopback is not process authorization (D-34).

**gRPC deadline (owner decision No. 1, 27.11.2026).** Each `GetOutboundStatus` call is executed with a deadline of **2 s** for the whole RPC, with no automatic retries of one call. Expiry of the deadline gives `deadline_exceeded`, does not mean stopping the Xray process and is not mixed with `engine_down`: process state is determined separately from successful gRPC API (No. 12 §4.1, REQ-168, scenarios 141–142).

**How the application learns the reason.** Return of the `commander.Start` error inside the Xray process and termination of the external process are different events. Xray is a child process of `vpnmand` (Q-2), so the daemon receives the exit code and can read the child process's `stdout`/`stderr`; the original `commander.Start` error remains inside the Xray process and is not passed directly through the exit code. The exact mechanism of passing the reason (log parsing, exit code, separate channel) is not defined and remains a technical parameter [Т]; it cannot be asserted that the `Start` error is delivered to the application.

### 8.3 Unexpected termination of the child Xray process while `vpnmand` is running (D-16)

**Scenario (D-16, 2026-12-02):** an already running Xray terminated unexpectedly, `vpnmand` remains running.

**States before the event:** `ACTIVE` (vpnmand + xray), policy applied, `intent=enabled`.

**Event:** the child `xray` process terminated without a corresponding normal operation (not by a Stop/Disable command).

**Transition (D-16):**

```
ACTIVE (vpnmand + xray) → unexpected xray exit → ACTIVE(vpnmand) + DEGRADED/ENGINE_DOWN
```

**Properties of the transition (D-16):**

1. `vpnmand` remains running (same PID).
2. procd instance `vpnmanager` does not terminate because of Xray crash.
3. Xray Manager records the fact of unexpected termination and passes it to Core.
4. Core moves the system to `DEGRADED/ENGINE_DOWN`.
5. API/ubus remains available for diagnostics.
6. The reason and exit code are available within the contractually provided scope.
7. A new Xray is not started automatically (no retry, timer, watcher, recovery-triggered Start).
8. The approved DIRECT/blocking policy for engine failure is applied by Policy Manager (D-22): `direct_on_failure=false` preserves fail-closed interception/terminal drop; `true` applies explicit observable DIRECT fallback for VPN-intended traffic. A failed fallback application leaves the previous fail-closed policy and reports failure.
9. Policy Manager failure is a separate failure and never uses `direct_on_failure` (D-23). Policy transitions including engine-down fallback apply the D-56 model: non-Apply transitions retain the saved class for existing connections until termination/expiry while only new connections use the fallback policy, without flush, per-flow deletion or reboot; a routing-policy/profile Apply uses the approved controlled full Xray restart after candidate validation (revised D-56, Task 262).
10. `intent` does not change to `disabled`.
11. A new Xray is started only after an explicit administrative action.
12. A second Xray is not created (singleton/lock).
13. `vpnmand` remains available for diagnostics; UI differentiates this engine failure from user-requested stop.

**What does NOT happen (D-16/D-22/D-26):**

- `vpnmand` does not terminate.
- procd does not restart `vpnmand` as a way to recover Xray.
- No automatic retry/restart/watchdog is performed.
- `intent=enabled` is not reset.
- With `direct_on_failure=false`, VPN-intended traffic is not switched to DIRECT; with `true`, DIRECT is the approved configured fallback, not an unconfigured bypass.
- A failed policy rollback never sets `EMERGENCY_DIRECT`; it enters `DEGRADED/POLICY_EMERGENCY` with critical error.

**Difference from other scenarios:**

- Differs from initial Xray start failure (§8.2): there Xray was not started, here it was running and terminated.
- Differs from normal stop: there termination is caused by an explicit command.
- Differs from `vpnmand` crash (scenario No. 20 in No. 71): there the managing daemon terminates and procd performs respawn.
- Differs from orphaned Xray (Q-8): there the parent died and Xray remained; here the parent is alive and Xray died.

**Technical implementation questions (remain OPEN):**

- By what mechanism ProcessManager detects child-process termination.
- How the Wait/termination handler passes the event to Core.
- How Core publishes `DEGRADED/ENGINE_DOWN`.
- How the API reports the reason and exit code.
- How a race between normal Stop and unexpected Exit is excluded.
- How absence of automatic repeated Start is ensured.
- How safe explicit administrative Start is performed.

---

## 9. Adaptive UI refresh (after measurements)

Status-refresh intervals remain **[Т]**: 2–5 s with an open operation window, 5 s on the main page, 5–10 s on lists, 30–60 s in the background. Values are confirmed by measurement (W-13), not assigned finally.

---

## 10. Consolidated transition table (verification)

| From | Event | To | Condition/note |
|---|---|---|---|
| `DISABLED_BY_USER` | enable by user | `STARTING` | `intent=enabled` |
| `STARTING` | signs normal | `ACTIVE` | S2–S6 |
| `STARTING` | timeout | `DEGRADED` | `ENGINE_DOWN` / `POLICY_NOT_APPLIED` |
| early boot | before `vpnmand` policy initialization | (not protected) | accepted leak risk D-25; no early-boot protection claim, no extra init/watchdog |
| `STARTING` | policy apply fails, no previous working policy | `DEGRADED/POLICY_NOT_APPLIED` | VPN inactive, not active/protected; never success |
| `ACTIVE` | policy apply fails, previous working policy exists | previous applied state preserved | no silent DIRECT; failed apply never success; failed restoration → `POLICY_EMERGENCY` |
| `ACTIVE` | unexpected Xray exit, `direct_on_failure=true` | `DEGRADED/ENGINE_DOWN` + DIRECT fallback policy | D-22/D-26; `vpnmand` survives; no restart; explicit recovery |
| `ACTIVE` | unexpected Xray exit, `direct_on_failure=false` | `DEGRADED/ENGINE_DOWN` + fail-closed policy | D-22/D-26; VPN-intended traffic blocked; no DIRECT |
| `ACTIVE` | user stops VPN, `direct_on_failure=true` | `STOPPING` → `DISABLED_BY_USER` | DIRECT for VPN-intended; Always DIRECT unaffected; reason USER_STOP |
| `ACTIVE` | user stops VPN, `direct_on_failure=false` | `STOPPING` → `DISABLED_BY_USER` | blocking stop policy retained; Always DIRECT works; not a crash |
| `ACTIVE` | no target from native strategy / no available outbound, `direct_on_failure=true` | `FALLBACK_DIRECT` | computed from Observatory raw data (OQ-14 B) and native strategy/fallback (D-46); actual selection not observed |
| `ACTIVE` | no available outbound, `direct_on_failure=false` | `FALLBACK_BLOCK` | same; VPN-intended traffic blocked |
| `FALLBACK_DIRECT` | available outbound appeared | `ACTIVE` | after the next native Observation cycle updates `Alive` (D-46); no threshold/controller; manual override behavior follows D-47 Option B (Task 192) |
| `FALLBACK_BLOCK` | available outbound appeared | `ACTIVE` | same |
| `ACTIVE` | strategy change / manual override / new configuration | `APPLYING` | transaction |
| `APPLYING` | trial ok | `ACTIVE` | — |
| `APPLYING` | trial fail | `ROLLING_BACK` | — |
| `ROLLING_BACK` | last-good applied | `ACTIVE` | — |
| `ROLLING_BACK` | last-good not applied | `DEGRADED` | `POLICY_EMERGENCY` when policy restoration fails (critical error, no silent DIRECT, explicit recovery); `ENGINE_DOWN` when only engine start fails; last-good not declared restored (§8.2, REQ-169, D-23) |
| `ACTIVE` | WAN lost | `WAN_DOWN` | servers are not guilty |
| `WAN_DOWN` | WAN restored | `ACTIVE` | recheck signs |
| `ACTIVE` | maintenance | `MAINTENANCE` | policy not cancelled |
| `MAINTENANCE` | exit, checks ok | `ACTIVE` | — |
| `MAINTENANCE` | exit, checks fail | `DEGRADED` | — |
| `ACTIVE` | disable by user | `STOPPING` | `intent=disabled` |
| `STOPPING` | process and rules removed | `DISABLED_BY_USER` | — |
| `STOPPING` | timeout | `DEGRADED` | `RESIDUAL` |
| any | insufficient signs | `UNKNOWN` | not equated to failure |

**D-56 connection-class and Apply note for transitions (revised Task 262).** Non-Apply policy transitions in this table (enable/capture, disable, direct/fail-closed fallback, recovery, device mode or rule change) commit a new generation for new connections while existing connections retain their previous `DIRECT`/`PROXY`/`BLOCK` class until natural termination or conntrack expiry; these transitions do not flush conntrack, delete per-flow entries or reboot the router. A routing-policy/profile Apply uses one controlled full Xray process restart through the existing transaction lifecycle: the complete candidate configuration is compiled and validated before disruption; one full restart follows; readiness is verified before success is published; established connections may be interrupted and no guarantee is made that they survive Apply; new connections after successful Apply use the new policy; Apply must not leave a mixed or partially updated routing policy. Candidate validation failure leaves the running Xray process and effective policy intact; start/readiness failure does not publish success and attempts recovery of the previous known-good configuration; recovery failure is reported distinctly and remains fail-closed for PROXY traffic with no implicit DIRECT fallback. The status/UI does not claim all traffic switched immediately. Failed rollback remains `DEGRADED/POLICY_EMERGENCY`. No Xray RoutingService hot rule mutation or second runtime routing-rule owner is used.

**Desired/applied policy synchronization and recovery states (Task M-05-Correction, C-01).** Policy status carries an additive synchronization state distinct from the service state: `inactive` (no applied interception; normal inactive policy is not a mismatch), `synchronized` (confirmed persisted desired projection equals applied plan projection and no backend/kernel mismatch or unresolved diagnostic exists), `mismatch` (desired and applied projections differ, or a backend/kernel mismatch/emergency exists), and `unknown` (desired state or reconciliation could not be read/verified reliably). `mismatch=true` for divergence or unknown desired state; `recovery_required=true` for mismatch/unknown/emergency or unresolved rollback; `Health` is not healthy while recovery is required or mismatch/unknown is reported. Transitions: an ambiguous persistence result (published or not) reads back authoritative state; unchanged synchronized inputs stay in their state, a published change or an idempotent request against an already mismatched active policy enters Reapply verification, and readback failure transitions to `unknown`/recovery-required without applying guessed state. Reapply failure records the failed persisted state, checks for a newer mutation, and conditionally rolls back only the policy-dependent UDP field (expected revision) or device mode (compare-before-restore); verified restored persisted and applied policy clears diagnostics, while failed, superseded or unverifiable rollback remains mismatch/recovery-required. Device deletion reconciles the actual remaining Always DIRECT set and never restores the deleted record. Successful verified reconciliation returns to `synchronized` and clears obsolete reconciliation diagnostics; no daemon restart, enable/disable cycle, background loop or conntrack change is required.

---

## 10a. DNS Manager states (Phase 7, approved scope; distinct from Xray and routing states)

DNS Manager states are approved at the contract level only; exact numeric thresholds, retry policies and method names are not invented here and remain open questions (`analysis/21`). DNS states are separate from Xray process states, routing/policy states and device states.

| State | Meaning | Notes |
|---|---|---|
| `DNS_UNCONFIGURED` / `DNS_STANDARD` | DNS Manager not yet active; standard OpenWrt DNS is used | current behavior until Phase 7 |
| `DNS_READY` | DNS Manager is configured and its runtime is healthy | normal operation |
| `DNS_DEGRADED` | DNS upstream failure, Bootstrap failure or partial failure; degraded operation with diagnostics | includes upstream failure, Bootstrap failure, degraded operation and recovery |
| `DNS_RECOVERING` | recovery in progress | after upstream/Bootstrap recovery |
| `DNS_FAILED` | DNS Manager cannot operate and requires attention | safe failure; no silent bypass of selected VPN DNS policy |

Transitions and retry/timeout parameters are to be specified during Phase 7 using platform-native mechanisms and the approved routing/DNS integration contract. DNS fallback semantics are defined independently from traffic fallback (`direct_on_failure`/`fallbackTag`).

---

## 11. What is not defined

1. Exact delay of detecting server failure: depends on the position of the failure relative to the Observatory cycle, HTTP probe time (5 s timeout) and the 300 s pause; instant failover is not promised.
2. Behavior of already open connections on transition to `fallbackTag` and after server recovery — technical check [Т].
3. Behavior of `leastPing`/`leastLoad` before the first suitable observation results — [Т]. For `leastLoad` the label is clarified (OQ-15, variant A): with standard Observatory selection relies on available delay data (No. 21 §4.4).
4. Exact cycle periodicity (D-51; source-confirmed in `app/observatory/observer.go` v26.11.9): with `enableConcurrency: true` a cycle launches all probes, waits for all results, then sleeps the configured `probeInterval`; in sequential mode the interval follows each probe. `last_try_time` is recorded when a probe result completes. There is no fixed start-to-start guarantee; "five-minute intervals" between observation timestamps is not promised and `probeInterval: 300s` is a configured pause, not a period guarantee.
5. UI update parameters are measured.
6. Observability of `FALLBACK_*` and server availability — OQ-14, variant B: source gRPC `ObservatoryService` on loopback; the API does not report the selected outbound or triggering of `fallbackTag` (§3.1).
7. Completeness of interception, target gates and the route of the router's own connections — [Т], `analysis/21`; No. 23 §9 new scenarios.
8. Server-selection mechanism: automatic selection is exact native Xray Balancer/strategy behavior (D-46); D-34 approves the built-in `RoutingService` boundary and D-38 closes P6-01 as an owner-decision blocker. Manual override automatic backup/return/unavailable-cleanup is not provided in v1 (D-47 Option B, Task 192); GeoIP/GeoSite initial bootstrap bundling is not approved (D-48, Task 192); Xray internal routing DNS lookups are router-originated and their router-global policy is resolved to Option A (D-53, Task 192) and not implemented in Phase 6. Task 196 implements only the initial IPv4 Policy Manager backend slice (`internal/policy`); full Phase 6 implementation remains incomplete and the production Xray listener/readiness contract is still absent (`analysis/202`).
9. Target-only states for `br_netfilter`, Flow Offload, fw4 INPUT/lifecycle, TPROXY table/mark/hook validation and connection-class conntrack-mark packet behavior (`TV-01`–`TV-04`, `TV-06`); `TV-05` exact affected-flow termination is retired by D-56. Safe refusal is defined, target values NOT TESTED. WSL2 network-namespace evidence (bridge netfilter disabled in the isolated namespace) is host-integration evidence only, not target verification.
10. Early-boot period before `vpnmand` policy initialization is an accepted leak risk (D-25); no protection is claimed and no extra init/watchdog is introduced.
11. Geodata native updater target resource behavior (overlay/temp/backup space, peak RAM/CPU, low-memory, live traffic impact, hard-kill recovery) and exact RoscomVPN category contents are technical checks/host or AX3000T evidence; limitations are documented, target values NOT TESTED.

**Decision status:** D-47/P6-02 is **CLOSED** by owner-approved Option B (Task 192): manual override is set and cleared by explicit user action, with the documented limitation that an unavailable forced override can bypass `fallbackTag` until cleared; automatic backup/return and unavailable-override cleanup are not provided in v1 (post-v1 TODO). D-53/P6-04 is **CLOSED** by owner-approved Option A (Task 192): Phase 6 implements no router-global DNS policy, DNS interception or DNS redirection for router-originated traffic; router-originated traffic remains DIRECT; Phase 6 provides the effective client routing-class contract; DNS Manager in Phase 7 owns DNS policy/runtime; the Phase 6 → Phase 7 DNS integration contract is closed. D-48/P6-03 is **CLOSED for bundling** (not approved; package-shipped seed eliminated); initial GeoIP/GeoSite provisioning is explicit user-triggered Download or explicit local import/manual placement (Task 253/265 clarification), so the LuCI-confirmed installation workflow is no longer blocked by a provisioning-method decision; it requires the assets to exist and be loaded before Xray startup. These decisions do not block independent Phase 6 state-machine work. **Open model questions from P6-01:** OQ-14 and OQ-15 are closed; D-22…D-53 resolve or explicitly mark blocked the Phase 6 failure/selection/priority/interface/routing/geodata/DNS-contract questions. P6-01 is closed by D-34/D-38. Technical checks [Т] and target gates remain not PASS until executed on AX3000T.

## 12. Core cleanup ownership (Task 207-R2)

Core does not treat a component as stopped merely because `Stop()` was called.
Ownership remains until `Stop()` succeeds, and a later `Core.Stop()` may retry
failed cleanup. Startup rollback retains protected fallback components as
before; final state-publication rollback stops all components, including retained
ones, and retains only those whose cleanup failed.

**Lifecycle serialization (Task 224 M-07-R1).** `Core` admits one lifecycle
operation at a time. `Start`/`RetryStart` are refused while an active `Stop`
owns shutdown; a new start or recovery cannot cancel Stop or replace its handle.
Concurrent `Stop` calls wait for the active Stop result and do not duplicate
cleanup. The shutdown gate remains authoritative through component cleanup and
terminal publication. Cleanup failure or timeout keeps the gate and component
ownership incomplete; later `Stop` retries cleanup, while `Start`/`RetryStart`
remain refused. Readiness and degraded state are published only under the
current lifecycle guard; serialized StateStore publication plus pending
authoritative shutdown repair prevents a stale finalizer from leaving READY or
overwriting the terminal shutdown state. Successful Stop clears the gate and
allows a fresh lifecycle; repeated successful Stop remains idempotent.

**Delayed Start and canceled RetryStart (Task 224 M-07-R2/R3).** A delayed successful component Start that returns after lifecycle displacement records component ownership but cannot initiate the next component; a later Stop waits for and cleans that component. Explicit RetryStart publication is cancellation-aware and lifecycle-authoritative: cancellation before, during, immediately after, or concurrently with publication prevents READY and repairs the StateStore to the authoritative degraded/recovery-required state; publication may complete before cancellation is observed, but readiness is not set and the store is repaired afterward. The established canceled-context diagnostic startup exception for initial daemon startup remains unchanged.
