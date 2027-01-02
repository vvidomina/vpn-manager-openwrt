# Document 22. v1 Scope (U9): required, lite, measured, deferred, excluded

Date: 2026-11-26 (U9 revision).
Basis: owner decisions U9 (2026-11-26); specification v1.0 §1, §18.10; matrix 17;
model 18; states 20.
Purpose: state unambiguously what is in the first release, what is implemented in
a simplified form, what must not be included before measurement, and what is not
done. The classification does not change approved decisions; it defines
implementation order and depth.

Classes: **v1** — required; **lite** — simplified implementation with an explicit
limitation; **meas** — only after measurements/a test window; **defer** — deferred
(v2 candidate); **out** — fundamentally outside v1.

**Change from U8:** project-owned Blocklists (AdBlock, Malware/Phishing, lists,
whitelist, DNS filtering, statistics, Quick Block), P4/User BLOCK as a separate
user-blocking subsystem, P0 as a
subsystem, System Protected List, project-owned
failover/server_health/last_working_server and manual log clearing are **excluded
completely**, not deferred. DNS Manager is no longer excluded: it is approved for
v1 as Phase 7 (owner decision `analysis/14` §1.11). **Task 187 (D-39):** Phase 6
routing rules have an approved per-rule BLOCK action mapped only to Xray
`blackhole`; this is not Quick Block, a blocklist or P4 User BLOCK, and does not
reintroduce blocking/statistics/whitelist subsystems. No "for the future" stubs for
excluded features exist.

---

## 1. Required for v1

| Block | Content | Requirements |
|---|---|---|
| Daemon and ownership | one Go daemon, procd, single source of truth; Policy Manager (nft/fwmark/ip rule/route), Xray Manager, Storage, audit. DNS Manager is approved for Phase 7 and is not implemented yet; no general event log | REQ-004, 007, 009, REQ-188 |
| API and security | ubus/rpcd without a network port, standard rpcd ACL, caller identity, idempotency, optimistic locking | REQ-006, 014, 103, 111 |
| Configuration | JSON, atomic write, schema version and migrations, last-good, safe mode | REQ-100 |
| States | D-14 (six attributes), `DISABLED_BY_USER` (user stop; DIRECT or blocking per `direct_on_failure`), `FALLBACK_DIRECT`, `FALLBACK_BLOCK`, `WAN_DOWN`, `EMERGENCY_DIRECT` (explicit only), `MAINTENANCE`, `DEGRADED/ENGINE_DOWN`, `DEGRADED/POLICY_NOT_APPLIED`, `DEGRADED/POLICY_EMERGENCY`; early boot before Manager policy is an accepted leak risk | REQ-037–039, REQ-196–REQ-214 |
| Staged apply | phases, `xray -test`, trial, commit/rollback, recovery after reboot | REQ-013, 104 |
| Subscriptions and servers | one active subscription; server set from the subscription; atomic replacement by a non-empty response; retain the previous set on error/empty response; URI and Xray JSON import for VLESS, VMess, Trojan and Hysteria2; typed conversion of accepted Xray outbounds; non-mutating preview and confirmation | REQ-020, 021, 023, 026–028, 130–135, 171–178 |
| Server selection | exact native Xray Observatory/balancer strategies: `random` (default), `roundRobin`, `leastPing`, `leastLoad`; single-observation native availability, per-connection `random`/`roundRobin`, no manager controller/thresholds/timer (D-46/D-51); manual persistent preference with source-confirmed runtime override set/clear only (D-47 boundary); automatic backup/return is not provided in v1 (D-47 Option B, Task 192); approved built-in `RoutingService` with only `GetBalancerInfo`/`OverrideBalancerTarget` callable by VPN Manager (D-34; P6-01 closed by D-38). No parallel health manager or own probe | REQ-130, REQ-131, REQ-133, REQ-205, REQ-206, REQ-215–REQ-219, REQ-229 |
| Observatory | `enableConcurrency: true`, `probeInterval: "300s"`, `probeUrl`; `fallbackTag` to DIRECT or `blackhole` | REQ-130–132 |
| `direct_on_failure` | global setting `Разрешить DIRECT при сбое VPN`, enabled by default; governs all-servers-unavailable, unexpected Xray exit, manual stop and boot restoration: enabled permits DIRECT for VPN-intended traffic, disabled blocks it; never authorizes DIRECT for Policy Manager/transaction failure; Always DIRECT unaffected; no fail-open | REQ-132, REQ-196–REQ-201, REQ-212 |
| DNS | Before Phase 7 acceptance: standard router DNS for all devices. After Phase 7 acceptance: DNS Manager applies the approved DNS policy (Local/DIRECT and Always DIRECT use the DIRECT/local DNS path; VPN-routed traffic uses the DNS path selected by the effective routing and DNS policy). DNS Manager is approved for v1 as Phase 7 and owns DNS policy, DNS configuration and DNS runtime only, using the Policy Manager interface for firewall rules | REQ-140–142 (historical), REQ-188–REQ-195 |
| UDP | DIRECT by default; only allowlisted ports/ranges enter the tunnel; Always DIRECT outranks the allowlist; no firewall blocking of UDP | REQ-150–153 |
| Devices | MAC identity, offline records retained indefinitely, exactly `follow` / `always_direct`, rename, offline-only admin deletion; **no Temporary DIRECT in any form, groups, merge, device profile assignment, bulk operations, automatic cleanup or tombstone** | REQ-060, 061, 063, 064, 181–187 (062, 065, 066, 067, 068 superseded) |
| Logs | daemon log and two Xray files, `logLevel`, 20/50/100 lines, standard `logrotate` (`daily` + `minsize`, fixed 1 MB threshold per file, O-2), one compressed copy, `copytruncate` without restart; threshold is not configurable | REQ-137, REQ-160–REQ-163 |
| Dashboard | only critical Xray service errors and outbound observability from gRPC `ObservatoryService` (`alive`/`delay`/freshness; `fallback` as a derived value); selection preference/runtime override/fallback and honest geodata file/error status are separate blocks | REQ-164, REQ-168, REQ-212, REQ-226, REQ-227 |
| Diagnostics | effective policy and reason, observability states (`no_data`/`stale`/`api_error`), `leastLoad` limitations, recent log lines, masked export | REQ-090, 091, REQ-168 |
| Audit and Undo | settings audit with source and masking; Undo for safe changes | REQ-096, 097 |
| Reliability | Maintenance Mode, intent recovery, standard procd | REQ-101, 105 |
| Backup | automatic before critical changes, manual, copy limit, unencrypted with a warning, integrity check | REQ-106, 107 |
| Self-update | preflight, backup, post-install verification, rollback | REQ-108, 109 |
| UI | tabs without separate sections for removed subsystems; DNS settings and diagnostics accessible after Phase 7 with placement determined in Phase 8; persistent status; Saved/Applied/Pending; audit trail; no external notifications | REQ-099, 120–122 |
| Routing | model 18: P0 `WAN_DOWN`, L1–L4, Always DIRECT, UDP, normalized ordered profiles (AND across condition types, OR within values, first match, DIRECT/PROXY/BLOCK per rule, explicit default/catch-all; D-39), balancer/fallback; TPROXY interception `inet vpnmanager`; Flow Offload/br_netfilter/fw4 compatibility gates with refusal; connection-class and policy Apply model (D-56 revised Task 262, supersedes D-28 exact termination): non-Apply policy changes apply to new connections immediately while existing connections retain DIRECT/PROXY/BLOCK until termination/expiry without flush or reboot; routing-policy/profile Apply uses one controlled full Xray restart after candidate validation, may interrupt established connections, and new connections after success use the new policy; Phase 6→7 effective class contract; Dry Run | REQ-022, REQ-154, REQ-196–REQ-214, REQ-220–REQ-222, REQ-245–REQ-247 |
| Routing profile input | HAPP is an approved input/reference format only, translated with preserved order and explicit import reporting; no HAPP runtime engine; no FakeDNS/DNS settings in Phase 6 (D-40); Mihomo/Clash and sing-box permanently excluded (D-41) | REQ-223, REQ-224 |
| GeoIP/GeoSite | RoscomVPN selected source (`roscomvpn-geoip`, `roscomvpn-geosite`, `roscomvpn-routing`), native `.dat` assets; Xray native geodata updater owns download/replace/reload on configurable schedule (`@every 24h` initial) through `direct` outbound; VPN Manager configures and reports honest observable status only; no parallel updater/cron/conversion (D-42–D-44); **initial installation bootstrap: D-48 is CLOSED for bundling by Task 192 (not approved; package-shipped seed eliminated); initial provisioning is explicit user-triggered Download or explicit local import/manual placement (Task 253/265 clarification)** because exact v26.11.9 cannot download missing initial assets; no automatic download, hidden bootstrap or automatic Apply; the LuCI-confirmed installation UX requires assets to exist and be loaded | REQ-225–REQ-229, REQ-231 |

**v1 principle:** everything listed is implemented without IPv6 policy, without
roles, without external integrations, without project-owned health/log managers
and without promises that cannot be measured. DNS Manager is approved for Phase 7
and must not become a competing network-policy owner.

### 1.1 Protocol and transport capability matrix (Xray v26.11.9, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`)

`Host-verified` means the repository tests and the pinned binary accepted the
configuration; it does not mean real traffic on the target. `Target-verified`
remains separate and is not claimed here.

| Capability | URI | Xray JSON | Typed model | Compiler | Pinned `run -test` | Runtime evidence |
|---|---|---|---|---|---|---|
| VLESS | yes | yes | yes | yes | yes | existing TCP/REALITY and XHTTP loopback evidence; new fields host-only |
| VMess | yes | yes | yes | yes | yes | existing WS/TLS loopback evidence |
| Trojan | yes | yes | yes | yes | yes | existing TLS loopback evidence |
| Hysteria2 | `hysteria2://`, `hy2://` | `protocol: "hysteria"` v2 | yes | yes | yes | **target-verified** in Task 150 (17.12.2026; real HTTPS over QUIC through imported server on AX3000T; see `analysis/150`); earlier BLOCKED/PENDING superseded |
| RAW/TCP | `type=tcp/raw` | `network: "tcp"` | yes | yes | yes | existing evidence |
| WebSocket | `type=ws` | `network: "ws"` | yes | yes | yes | existing evidence |
| gRPC | `type=grpc/gun` | `network: "grpc"` | yes (service, authority, multiMode) | yes | yes | host-only |
| XHTTP | `type=xhttp/splithttp` | `network: "xhttp"` | yes (path, host, mode; no `extra`) | yes | yes | existing XHTTP evidence |
| HTTPUpgrade | `type=httpupgrade` | `network: "httpupgrade"` | yes (path, host; no other headers) | yes | yes | host-only |
| mKCP | `type=kcp/mkcp` | `network: "kcp"` | yes (bounded MTU/TTI/capacity/window) | yes | yes | host-only |
| Hysteria transport | only Hysteria2 | `network: "hysteria"` | yes (version 2, auth) | yes (dual-level outbound) | yes | **not target-verified** |

**Explicitly rejected:** Shadowsocks, SOCKS, HTTP, WireGuard, MASQUE, TUIC,
sing-box/Mihomo documents, `hysteria2+realm`, Hysteria `obfs`/Salamander and
`obfs=gecko` (the pinned Hysteria transport has no obfuscation parameter), Hysteria
multi-port/port hopping, `insecure=1`, unsupported `flow`, malformed ML-KEM
encryption, unknown URI query parameters, VMess `scy=none` and non-zero `alterId`,
VLESS XHTTP `extra`, simultaneous `xhttpSettings` and `splithttpSettings`, non-Host WebSocket/HTTPUpgrade headers, `proxySettings`,
`sendThrough`, mux, sockopt, user `inbounds`/`routing`/`dns`/`api`/logging/policy.

For each supported field, the source spelling, internal Go field, generated Xray
field, validation and regression fixture are recorded in `analysis/13` §4.2 and
`analysis/134`. A field is not supported merely because an upstream documentation
page mentions it; the pinned source and the pinned binary are the authority.

---

## 2. Simplified implementation (lite)

| Feature | What is done | What is **not** done | Why | Requirement |
|---|---|---|---|---|
| Undo | only safe changes, with dependency checks | no retroactive "undo" of network operations | risk | REQ-097 |
| UDP allowlist | port/range list, validation | no "smart" application detection | not required | REQ-151 |
| Manual server preference | persistent preferred server; source-confirmed runtime override set/clear via approved RoutingService boundary (P6-01 closed); automatic backup/return is not provided in v1 (D-47 Option B, Task 192) | no group server pinning or ordered priority list; no separate health manager/probe/controller by default | D-34/D-38/D-46/D-47 | REQ-133, REQ-205, REQ-206, REQ-217 |
| Subscription auto-update | toggle + 6 / 12 / 24 hours | no schedule UI and no project-owned scheduler | standard `crond` | REQ-134 |

---

## 3. Requires measurement (meas) — do not include before measuring

| Feature / parameter | What is unknown | Check | Behaviour before measurement |
|---|---|---|---|
| IPv4 table, fwmark, nft priorities | value occupancy, ordering with fw4; table `1000`/mark `0x1000`/priority `-145` proposals | preflight + `TV-04` | values are proposed, not assigned; refuse on conflict/missing `kmod-nft-tproxy` |
| Offload and per-device policy | whether flowtable bypasses rules and counters | `TV-02` Flow Offload matrix | policy is designed without globally disabling offload; unsafe bypass refuses TPROXY activation and shows warning only after detection |
| Trial window, Xray start time, rollback budget | durations | W-04 | conservative values |
| Manual switch "without interruption" | actual interruption | W-05 | goal is "without interruption", otherwise a warning |
| Backup | size, content, restore | W-08 | ≤ 1 MB guideline |
| Throughput/MTU | actual numbers | W-09 | no speed promises |
| rpcd/ACL identity | actual behaviour of standard ACL | W-11 (narrow check) | contract, without security claims |
| UI refresh intervals | responsiveness vs load | W-13 | 2–5 / 5 / 5–10 / 30–60 s |
| Router traffic exclusion | actual behaviour on AX3000T | read-only audit within W-02…W-09 (separate permission) | requirement approved but unconfirmed |
| Xray behaviour before first Observatory results | cold start | W-03 / scenarios 116, 128 | `COLD_START` in diagnostics; empty API list ≠ error; with `leastPing`/`leastLoad`, `fallbackTag` may apply, i.e. DIRECT when `direct_on_failure=true` (18 §7.2) |
| gRPC `ObservatoryService` on the target build | Xray version, actual listener binding, response fields | W-03 / scenarios 119–124 | not considered confirmed; without the API observability = `error` |
| `leastLoad` semantics on the target build | match with lowest latency | W-03 / scenarios 126–129 | the label stays honest regardless of measurement; `burstObservatory` is not added |
| Existing connections during fallback and recovery | whether they migrate | W-03 / D-56 | migration is not promised; established connections retain their DIRECT/PROXY/BLOCK class until termination/expiry, only new connections use the new policy; target packet proof NOT TESTED |
| Server UDP support | actual | W-06 | the allowlist does not guarantee tunnelling |
| `logrotate` in the target build | package exists in the official feed; verify installation as a dependency, `daily` + `minsize`, `crond`, `copytruncate`, flash space | W-15 (new) | not considered confirmed |
| Native geodata updater resources on AX3000T | overlay `/usr/share/xray` + temp/backup storage, peak RAM/CPU during download/swap/reload, low-memory/storage, live traffic impact, hard-kill recovery; file sizes (~493 KiB total) are not RAM; no total download deadline or free-space preflight in source | scenario 286; D-43/D-44/D-49 | target values NOT TESTED; no RAM estimate from file size; safe refusal/no parallel updater; read-only preflight/monitoring only |

Rule: no parameter in this table is presented as confirmed; in documents 10–20
they are marked [T].

**No longer in the table:** W-12 (Blocklists) and W-14 (DNS↔device accuracy) are
removed from the active plan — U9 has no corresponding features; the historical
cards remain in 23 as history only.

---

## 4. Deferred (defer) — v2 candidates

| Capability | Why deferred | What is needed to return |
|---|---|---|
| **IPv6 Guard and global IPv6 detection** | specification §5 explicitly excludes it from v1; a prefix-emulation test is **forbidden** in v1 | a separate v2 requirements wave + its own test plan |
| IPv6 VPN / TProxy / NAT66 | specification §5 | a separate requirements wave |
| DNS Manager | v1 Phase 7 implementation (not deferred) | approved by owner decision `analysis/14` §1.11; standard router DNS remains current behavior until Phase 7 |
| Event feed, Telegram/push, analytics | owner decision U9 | a separate decision + delivery channel |
| RAM/CPU/conntrack monitoring, resource panel, automatic server limits, auto-disable | owner decision U9 | a separate decision |
| Role-based access model | specification §14: not needed in v1 | role requirements |
| Package signing/provenance | specification §14 | signing infrastructure |
| Geo databases as part of backup | specification §14 | size/licence |
| FakeDNS | decision 44 | a separate decision + Xray compatibility |
| MAC merging (automatic or manual) | excluded by D-17 (2026-12-20); historical decision 52/53 | not planned |

Settings audit and Undo remain in v1 (REQ-096, REQ-097): this is an audit of
configuration changes, not an event feed; it is not moved to `defer`.

---

## 5. Fundamentally outside v1 (out)

1. **Project-owned Blocklists:** AdBlock, advertising/tracker lists,
   Malware/Phishing, list download/update/deduplication/validation, whitelist,
   `temp_blocklist_off`, per-device and per-group sets, list statistics and
   history, Quick Block.
2. **P4 / User BLOCK and any user-blocking subsystem/Quick Block** (distinct from
the approved per-rule L3 BLOCK action in D-39, which maps only to Xray
`blackhole` and has no blocklist/whitelist/statistics subsystem); no separate audit
of the existence or management of User BLOCK.
3. **P0 as a subsystem:** project-owned marking of service traffic, `SO_MARK`,
   static sets of "service" addresses, a dedicated `output` chain as an
   application feature. Only the requirement "router's own traffic does not go
   through the tunnel" remains.
4. **System Protected List** and project-owned lists of system domains/IPs/mirrors.
5. **DNS subsystem (excluded parts):** Xray DNS as the v1 scheme, DoH/DoT
   interception and blocking, `https-dns-proxy`, project-owned DNS fallback,
   DNS filtering, per-device DNS attribution and DNS-level statistics, FakeIP.
   DNS Manager itself is approved for v1 as Phase 7 and is not in this excluded
   list; its scope restrictions are recorded in `analysis/14` §1.11 and
   `ROADMAP.md` Phase 7.
6. **Project-owned failover daemon/probe/priority subsystem:** `server_priority`,
   ordered priority list, `server_health`, `last_working_server`, per-device
   `proxy_fallback`, custom probe/health manager, manager selection controller,
   timers and derived availability thresholds. D-46 (Task 188) supersedes the
   Task 187 D-29 thresholds and D-31/D-36 controller: automatic selection is exact
   native Xray Balancer/strategy behavior. Manual preference/runtime override
       uses only the approved RoutingService methods within the D-47 boundary; D-47
    is resolved to Option B (Task 192): sticky manual override with documented
    bypass limitation, no automatic backup/return in v1.
7. **Manual log clearing** with retention of N lines, a separate delete-logs
   button, Xray restart for clearing/rotation.
8. **IPv6 policy**, IPv6 filters, IPv6 tests; OpenWrt IPv6 settings are not
   changed.
9. **OpenWrt system logs**, `logread`, application events in the UI.
10. A daemon network port, HTTP API, WAN access.
11. Changing the system UCI `network`/`firewall` zones; writing UCI from LuCI.
12. Speed/latency promises without measurement; automatic network "healing"
    (conntrack clearing, sysctl changes, killing services).
13. Malware/Phishing protection and any DNS-blocking promises.
14. **Arbitrary Xray JSON execution and a generic Xray configuration editor:**
    imported JSON is parsed into the typed server model only. System sections
    (`inbounds`, `routing`, `dns`, `api`, `policy`, `stats`, `reverse`, logging)
    are never imported or generated from input; outbound chaining, listeners,
    custom socket options and unknown connection-affecting fields are rejected.
15. **`metrics`, `/debug/vars` and a project-owned HTTP interface** for reading
    Xray state are not used (OQ-14, variant B). D-34 allows exactly the local gRPC
    `ObservatoryService` and built-in `RoutingService` on literal IPv4 loopback
    `127.0.0.1:<port>`; VPN Manager calls only `GetBalancerInfo` and
    `OverrideBalancerTarget`, while `AddRule`/`RemoveRule` remain unused/unapproved.
    Registering RoutingService exposes all its methods to local processes reaching
    loopback; loopback is not process authorization and this is documented as an
    accepted exposure, not claimed disabled. LAN/WAN/LuCI access is forbidden; no
    project-owned probe, health mechanism or daemon network port is created. Other
    Xray API services require a separate owner decision. Static generator checks
    reject forbidden listeners/services (empty, `localhost`, IPv6, `0.0.0.0`, LAN/WAN,
    unix socket, invalid port, wrong service set) and create no new features.
16. **Device groups, group IDs, membership, group routing, group UI/API and
    group bulk operations** (D-17): excluded from v1 and Phase 5.
17. **MAC merging (automatic or manual), merge workflows/API and transfer of
    labels or modes between MAC records** (D-17; Temporary DIRECT removed by D-21): excluded. A new MAC
    is a new record; locally administered unicast MACs are accepted and may
    create several records, explained in the UI.
18. **Device-level profile assignment and device/group/profile bulk
    operations** (D-17): excluded; a device has only `follow` or
    `always_direct` and no `profile_id`.
19. **Automatic offline-device cleanup, TTL deletion, 90-day cleanup
    candidates and 30-day tombstones** (D-19): excluded; offline records remain
    until explicit offline deletion.
20. **Temporary DIRECT in any form** (D-21; historical D-18 superseded):
    excluded completely from v1 and Phase 5 — no `temp_direct`, `expires_at`,
    temporary state, API, UI, timer, NTP hotplug handler, runtime marker or
    audit.
21. **A second device manager, monitoring daemon, timer daemon, watchdog,
    cron job or scheduler for Device Manager** (D-20/D-21): excluded; the
    existing `vpnmand` lifecycle and request-driven refresh are used; SIGHUP
    remains logged and ignored.
22. **Device Manager changes to nftables, firewall, fwmark, `ip rule`,
    routing, DNS, Xray config or system network configuration** (D-17…D-21):
    excluded; Device Manager passes desired state only and Policy Manager
    remains the sole networking owner.
23. **Mihomo/Clash and sing-box compatibility** (D-41): permanently excluded — no imports, no Mihomo rule providers, no `.srs` support, no conversion adapters, no runtime dependencies and no future compatibility commitments.
24. **HAPP as runtime engine or HAPP DNS/FakeDNS in Phase 6** (D-40): HAPP is an approved input/reference format only; `RemoteDNS*`, `DomesticDNS*`, `DnsHosts`, `FakeDNS` and `UseChunkFiles` are not implemented in Phase 6 (DNS is Phase 7; FakeDNS/chunk support requires separate approval).
25. **VPN Manager parallel geodata downloader/updater/cron/conversion pipeline** (D-42–D-44, D-48): excluded; native Xray updater owns download/replace/reload, VPN Manager configures URLs/schedule and exposes honest observable status. `.mrs`/`.srs` and non-RoscomVPN conversion are not used. **Resolved by Task 192 and clarified by Task 265 (D-48, CLOSED for bundling):** initial provisioning of missing `.dat` assets cannot be done by Xray itself; bundling is not approved and the package-shipped seed option is eliminated; explicit user-triggered Download or explicit local import/manual placement is the approved initial provisioning method; no automatic download, hidden seed/downloader or automatic Apply exists.
26. **Nested arbitrary AND/OR, NOT expressions, scripts, custom expression engine, keyword/regexp rules or LAN-client process/application matching in routing profiles** (D-39): excluded; per-rule BLOCK is the only added action.

---

## 6. What the user sees in the MVP scenario

1. Installed the package → Overview shows `DISABLED_BY_USER` (the VPN does not
   start by itself).
2. Imported a subscription → server list with availability from Xray; selected
   one of four strategies; `random` by default; labels are honest: `leastLoad`
   is "selection by the available Xray estimate".
3. Enabled the VPN → `STARTING` → traffic check → `ACTIVE`; on infrastructure
   failure — `DEGRADED` with a reason.
4. All servers unavailable → Xray sends VPN-bound traffic to DIRECT (if
   `direct_on_failure` is enabled) or to `blackhole` without a DIRECT escape.
   The application distinguishes and does not conflate: an **Xray process error**
   (S2/S3), the **service state** (S1–S4, S6), **outbound observation**
   (`alive`/`delay` from gRPC) and the **derived fallback expectation**. The UI
   shows a warning marked "derived" and does not claim to know the actually
   selected Xray outbound (OQ-14, variant B).
5. Selected a preferred server manually → it is a persistent preference; the
   runtime override can be set to it and cleared with the verified empty target;
   override is lost on Xray restart. D-47 is CLOSED by owner-approved Option B (Task 192): the manual override is
   sticky, set and cleared by explicit user action, with the documented
   `fallbackTag` bypass limitation when the forced server is unavailable;
   automatic backup/return and automatic cleanup are not provided in v1
   (post-v1 TODO); Option A (manager-side cleanup/backup/return controller) is
   superseded/not selected. Returning to automatic mode clears the override and
   restores the selected strategy. Automatic selection uses exact native
   Balancer/strategy behavior (D-46/D-47; old selector-narrowing note 18 §7.4.1 is
   historical).
6. Enabled subscription auto-update → selected 6 / 12 / 24 hours; the first
   scheduled run follows the selected interval, manual download is always
   available; the schedule is not shown.
7. A "TV" device → Always DIRECT: traffic does not enter the tunnel, DNS stays
   shared, no blocking. The card shows the permanent mode and can be renamed or
   switched between Follow routing and Always DIRECT. Offline records remain
   listed until explicit offline deletion. MAC randomisation can produce
   several records; no merge, group or Temporary DIRECT exists.
8. A UDP port outside the allowlist → DIRECT (not blocked); a port in the
   allowlist → the tunnel, if the server supports UDP.
9. Opened logs → two Xray files, 20/50/100 lines; no manual clearing; volume is
   governed by the threshold and daily rotation.
10. Diagnostics explains: device, level (Always DIRECT / UDP / profile rule /
    balancer), rule and reason.
11. Exported a backup → warning about secrets; exported diagnostics → secrets
    masked.

---

## 7. Alignment with specification §16 stages

| Stage | Included | Not included |
|---|---|---|
| 0. Actualization | documents 00–23 in the U9 revision, decisions, conflicts, test plan | code |
| 1. Skeleton | structure, modules, interfaces, ubus API, ACL, models, logging, basic tests | real nft/Xray/routes |
| 2. Local development | unit/integration, emulation | router as a dev station |
| 3. Controlled network features | Policy/Xray/subscriptions/logs within v1 | everything in §3 (meas) until separate windows |
| 4. Tests on AX3000T | W-02…W-11, W-13, W-15 per plan 23 (W-01 **forbidden**; W-12 and W-14 removed) | anything not separately approved |

---

## 8. Task 200 scope notes and post-v1 TODO

- **D-54 in v1:** both Software and Hardware Flow Offload must be disabled manually by the user in OpenWrt before TPROXY activation; VPN Manager never changes UCI or either setting. The Dashboard reads the shared Policy Manager capability result, shows both states separately, never shows unknown as disabled, and warns when either is enabled or unknown. Policy Manager refuses Apply server-side for enabled or unknown state. The agent's AX3000T Flow Offload disable/reload/restore test was a one-time test-only operation under owner authorization, not VPN Manager runtime behavior; original values were restored because no TPROXY policy remains.
- **Post-v1 TODO:** selective Flow Offload for DIRECT traffic (exclude only VPN-managed/intercepted flows while keeping acceleration for DIRECT) is deferred; it is not implemented and must not be assumed by v1 docs or UI.
- **No scope expansion:** Task 200 does not add DNS Manager, router-global DNS policy, IPv6, Transaction Manager, profile management, geodata provisioning, server selection, a parallel firewall manager, automatic Flow Offload changes, automatic PROXY-to-DIRECT fallback on local Xray failure, global conntrack flush or a new privileged helper/CAP_SYS_PTRACE.
