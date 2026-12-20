# Document №11. Stage 2: component contracts

**U9 actualization (2026-11-26, rev. 2).** The DNS Manager (§4), Failover Manager (§10) and Blocklists Manager (§14) contracts are removed from the current architecture. Active components: Core/Supervisor, API/ACL, Policy Manager, Xray Manager (including Observatory/balancer generation and manual override), Device Manager, Subscription Manager, Profile Manager, Transaction Manager, Storage, audit, LuCI. There is no general event journal, analytics or resource monitoring. The §15 matrix is aligned with this list.

Date: 2026-11-22
Basis: Stage 2 assignment, item 4. No coding was performed.
Statuses: **[У]** approved, **[П]** proposed, **[Т]** requires testing, **[О]** open question.

Each component is described by nine mandatory aspects: responsibility and boundaries; inputs/outputs; public methods and events; states and errors; interaction; ownership of configuration and resources; security; failure behavior; acceptance criteria. Overall architecture — document №10; API — №12; data — №13.

---

## 1. Daemon core (Core / Supervisor)

**Responsibility and boundaries.** Daemon lifecycle, module registration, change operation queue, single network mutex, internal event bus, VPN state computed from six signals (D-14). It does not perform system changes itself — it only coordinates.

**Inputs.** ubus calls from the API; module events (process, Observatory observations, policy, WAN); procd signals.
**Outputs.** Commands to modules; public events `state.changed`, `op.progress`; runtime snapshot for status.

**Public methods and events.**
- `vpn.enable`, `vpn.disable`, `vpn.status` (delegated to the API).
- Internal: `Submit(op) (opID, error)`, `State() Snapshot`, `Subscribe(topic) <-chan Event`.
- Events: `state.changed`, `intent.changed`, `op.started/finished/failed`, `recovery.started/finished`.

**States and errors.** System states — from §5 of document №10 (11 values). Errors: `VM_ERR_BUSY` (another operation is in progress), `VM_ERR_INVALID_STATE` (operation impossible in the current state), `VM_ERR_TIMEOUT`, `VM_ERR_INTERNAL`.

**Interaction.** Calls Transaction Manager for any change; obtains availability from Xray Observatory and does not store it; provides the snapshot to the API and Diagnostics.

**Ownership.** Operation queue, mutex, runtime state in `/tmp/vpnmanager`. Owns no system network resource.

**Security.** Accepts no commands from the network; all inputs are typed structures; the initiating subject is identified **only by a valid rpcd SID** (SID-only identity, №12 §9): UID/GID, `SO_PEERCRED` and ubus attributes grant no authority.

**Failure behavior.** A module panic is caught and turned into `DEGRADED` with an event; when a module becomes unreachable the state does not "stick" — signals age and yield `UNKNOWN`. A daemon restart leaves no intermediate system state: recovery runs before `ACTIVE` is published.

**Acceptance criteria.**
1. State is computed only from the six signals; deleting any state file does not make the system `ACTIVE`.
2. A concurrent second change request receives `BUSY`; the network is not changed twice.
3. With `intent=disabled` no component starts recovery.
4. The `state.changed` event contains the reason and the signals it was computed from.

---

## 2. ubus/rpcd API and ACL

**Responsibility and boundaries.** The only UI ↔ daemon channel (D-05). Schema validation, permission checks, idempotency, long-running operations via `op_id`. Contains no business logic.

**Inputs.** LuCI/CLI ubus requests; rpcd session and ACL.
**Outputs.** JSON responses per the schemas (§12); `vpnmanager.event` events.

**Public methods and events.** Objects: `vpnmanager` (status/enable/disable), `vpnmanager.config`, `vpnmanager.servers`, `vpnmanager.subscriptions`, `vpnmanager.profiles`, `vpnmanager.devices`, `vpnmanager.policy`, `vpnmanager.maintenance`, `vpnmanager.audit`, `vpnmanager.logs`, `vpnmanager.diagnostics`, `vpnmanager.backup`, `vpnmanager.operation`. Full list — document №12 §2 and §6 (single registry).
Events: `state`, `intent`, `config`, `servers`, `devices`, `operation`, `service.fallback_entered`/`service.fallback_left`, `subscription.*`, `strategy.changed`, `override.*`, `logrotate.*` (№12 §5).
The browser does not rely on a push subscription: per Q-9 the UI refreshes state by adaptive polling (§13); transient events only update the current status and are not history.
**Not registered and not published (U9):** `vpnmanager.dns`, `vpnmanager.blocklists` and the events `dns.*`, `blocklists.*`, `log`; `vpnmanager.ipv6` is reserved for v2.

**States and errors.** Codes `VM_OK`, `VM_ERR_INVALID_ARGUMENT`, `VM_ERR_NOT_FOUND`, `VM_ERR_CONFLICT`, `VM_ERR_BUSY`, `VM_ERR_FORBIDDEN`, `VM_ERR_UNSUPPORTED`, `VM_ERR_TIMEOUT`, `VM_ERR_INTERNAL`, `VM_ERR_STORAGE`, `VM_ERR_VALIDATION`, `VM_ERR_ROLLED_BACK`.

**Interaction.** rpcd → ACL → object → Core. The daemon re-checks authorisation and requires a valid SID; ACL is not the only protection. Identity is SID-only: UID/GID, `SO_PEERCRED`, ubus attributes and `req.acl.*` grant no authority.

**Ownership.** ubus objects and `acl.d/vpnmanager.json`. Opens no network ports.

**Security.** Least privilege: reading status is separate from changing it; diagnostics is separate; backup/restore and purge are separate. No "run command" methods. Request size and JSON depth are limited.

**Failure behavior.** Daemon unavailable → a clear UI error without hanging; a long operation timeout does not silently cancel it — `op_id` and the state are returned.

**Acceptance criteria.**
1. A browser with read-ACL cannot call a mutating method (T-05).
2. No method accepts an arbitrary shell command or path.
3. Long operations return `op_id`; the status remains available after the UI reconnects.
4. Errors are distinguished by code, not by text.

---

## 3. Policy Manager

**Responsibility and boundaries.** Sole owner of the project nftables table, fwmark, `ip rule` and routing table; applying/removing interception, per-device rules. There are no IPv6 chains in v1 (spec §5). It does not decide *which* server to use and does not write the Xray config.

**Inputs.** Desired policy from Transaction Manager: a rule set (LAN→proxy, DIRECT devices, UDP allowlist), TPROXY port, mark, table.
**Outputs.** Applied rule state; counters; `policy.applied/failed` event.

**Public methods and events.**
```go
type Policy interface {
    Stage(ctx context.Context, p Desired) (Plan, error) // nft -c, no changes
    Apply(ctx context.Context, plan Plan) (Applied, error)
    Rollback(ctx context.Context, prev Applied) error
    Remove(ctx context.Context) error
    Status(ctx context.Context) (Status, error) // presence, counters, mismatches
}
```
Events: `policy.applied`, `policy.removed`, `policy.mismatch`, `policy.apply_failed`.

**States and errors.** `absent`, `staged`, `applied`, `mismatch`, `failed`. Errors: `VM_ERR_NFT`, `VM_ERR_ROUTE`, `VM_ERR_RULE`, `VM_ERR_MARK_BUSY`, `VM_ERR_TABLE_BUSY`.

**Interaction.** Called only by Transaction Manager; read by Diagnostics; reports mismatches to Core.

**Ownership.** `table inet vpnmanager` (IPv4 chains only), `ip rule` with the project mark, table 1000 (the number is [П], occupancy must be checked; 100 is taken by `zeroblock`). It **does not change** `/etc/config/firewall`.

**Security.** Only atomic nft transactions; all interface/address names are validated; interpolating user strings into rules is forbidden.

**Failure behavior.** On apply failure — restore the previous snapshot; if that is impossible — remove interception (DIRECT) and set `DEGRADED/POLICY_NOT_APPLIED`; rules pointing at a dead port never remain (B-05). On reboot "orphaned" rules are removed by table mark.

**Acceptance criteria.**
1. Re-applying is idempotent: no duplicate chains/rules/routes.
2. An artificial nft error → the system is in DIRECT, with no "half-applied" rules.
3. There is no state "rule points at a closed port".
4. A mismatch (rule removed externally) is detected and reflected in the status.
5. v1 has no IPv6 rules; the order of IPv4 rules relative to fw4 and behaviour under offload — [Т] until W-02.

---

## 4. DNS — removed from the component set (**superseded U9**)

**Status: the component is not implemented.** In U9 DNS is the standard router/OpenWrt DNS for all devices, including Always DIRECT.

The DNS Manager contract (DoH/ISP/Remote chains, own DoH client, bootstrap, upstream switching, block response form, fallback state, `dns.*` events) **does not apply**. Not created: DNS Manager, own DNS fallback, `https-dns-proxy` as a v1 scheme, Xray DNS as the active scheme, a separate DNS cache and its invalidation, DNS filtering, per-device DNS attribution.

**What remains:** the application does not intercept or override DNS; does not alter DNS responses; keeps no DNS state. The reminder to revisit the DNS architecture before release is non-blocking (№22 §4). The `vpnmanager.dns.*` methods are absent from the U9 API (№12).

**Criteria:** no DNS TProxy/interception in the Xray or application configuration; no project DNS settings in the UI; changing a profile or subscription does not change DNS.

## 5. Xray Manager

**Responsibility and boundaries.** Xray config generation for VLESS, VMess, Trojan and Hysteria2, `xray -test` validation, process start/stop/restart, listener checks, outbound preflight, trial verification of real traffic, server switching without a "dead port". The compiler consumes only the typed `Server` model and never an imported raw JSON document or arbitrary Xray section. It rejects unsupported protocol/transport/security combinations, missing mandatory fields, outbound chaining, listeners and user-provided routing/DNS/API/logging/policy before Xray starts. It does not own nft/route and does not decide when to enable the VPN (that is Core/Transaction).

**Inputs.** Server + profile, UDP policy, TPROXY port, strategy/override settings and `direct_on_failure`. There is no DNS state: DNS is standard and is not part of the Xray configuration (U9); Guard is outside v1.
**Outputs.** Config file, PID/process state, validation and probe results, `xray.*` event.

**Public methods and events.**
```go
type Xray interface {
    Build(ctx, Selection) (Artifact, error)   // config in /etc/vpnmanager/xray/, hash
    Validate(ctx, Artifact) error             // xray -test
    Preflight(ctx, Artifact) (Probe, error)   // outbound check without policy
    Start(ctx, Artifact) (Instance, error)
    Stop(ctx) error
    VerifyTraffic(ctx) (TrafficProof, error)  // request through the tunnel specifically
    Switch(ctx, Artifact) error               // without a break, if possible
}
```
Events: `xray.started`, `xray.stopped`, `xray.exited`, `xray.validation_failed`, `xray.traffic_verified`, `xray.traffic_failed`.

**States and errors.** `absent`, `starting`, `running`, `listening`, `verifying`, `stopping`, `crashed`. Errors: `VM_ERR_XRAY_CONFIG`, `VM_ERR_XRAY_START`, `VM_ERR_XRAY_LISTEN`, `VM_ERR_XRAY_PROBE`, `VM_ERR_XRAY_TRAFFIC`.

**Interaction.** Transaction Manager — phases; Policy Manager — port/interception; Subscription/Profile — data. Outbound observation and candidate selection are performed by Xray's own standard `observatory` and `routing.balancers`; the application has no Failover component of its own, no own probes and no own switching (U9).

**Ownership.** Xray Manager is the **logical owner** of `/etc/vpnmanager/xray/config.json` — the persistent generated configuration. **Storage is the sole physical writer** of managed project files and performs the write: a temporary file in the same directory → validation by the same Xray version → atomic replacement, with no rewrite when content is unchanged; `root:root`, `0600`, explicit `-config`. No component, including the init script and package hooks, writes this file directly bypassing Storage. The Xray process is started only through the single launcher with `flock` (§5 below); temporary artefacts live in `/tmp/vpnmanager`. There is no separate Xray procd service and no separate UCI file. Listeners: TPROXY on `br-lan`; gRPC `api.listen` — `127.0.0.1` only (S1-09); the application creates no own probes and no own health listener (U9).

**Security.** Secrets (UUID/keys) never reach logs or the API; file mode 0600; the config contains no extra inbound on `0.0.0.0`; the generated config is verified against the generator version (hash). Hysteria2 generation requires both the `protocol: "hysteria"` outbound (`settings.version: 2`, address, port) and the Hysteria transport (`network: "hysteria"`, `security: "tls"`, `hysteriaSettings.version: 2` with `auth`); the compiler validates this dual-level structure itself because `xray run -test` is not the only safety gate.

**Failure behavior (D-16, clarified by assignment №46, F-01).** A validation error means apply does not start. A process crash does not remove the interception policy: rules remain, the state reflects `DEGRADED/ENGINE_DOWN`. The child `xray` exit is detected by Xray Manager/launcher and reported as `ENGINE_DOWN`; `procd` supervises only `vpnmand`, and the approved `respawn 3600 5 5` (up to five restarts with a 5 s delay; the counter resets after at least 3600 s of continuous operation) is the `vpnmand` process policy, not an Xray restart loop. On unexpected Xray exit: `vpnmand` survives (D-16), no automatic Xray restart, state becomes `DEGRADED/ENGINE_DOWN`, recovery only by explicit admin action (D-16). There is no automatic retry loop; the decision to keep `vpnmand` alive is closed by D-16 and is not an open architecture question. The technical questions of detecting the child exit, delivering the event to Core, publishing `DEGRADED/ENGINE_DOWN`, and performing the explicit restart safely remain implementation tasks under the approved contract. The Xray crash itself does not enable DIRECT, and a failed rollback does not set `EMERGENCY_DIRECT` (№20 §8.1, §8.2, REQ-169, REQ-172). If no traffic proof is obtained — rollback per P8 with the same rule: on failure `DEGRADED/ENGINE_DOWN`, policy is preserved. The failure cause (exit code, Xray log, and other available data such as PID and termination time where the contract provides them) remains available for diagnostics; there is no infinite automatic loop. The `vpnmand` respawn limit is not relevant to unexpected Xray child exit because `vpnmand` is not restarted by that event (D-16).

**Startup and singleton (owner decision №4).** Xray is started only by the single launcher, which opens `/var/run/vpn-manager/xray.lock` and takes a kernel `flock(LOCK_EX | LOCK_NB)`, keeping the descriptor across `execve`. Without the lock the start is refused; a second instance does not start and a running one is not terminated. The PID file is diagnostics only and is neither a lock nor proof the process is alive. Xray Manager does not start the binary bypassing the launcher (№20 §8.1, REQ-172).

**Acceptance criteria.**
1. `xray -test` is mandatory before every apply (T-06).
2. A successful process start alone does not yield `ACTIVE` — traffic proof is required (D-06).
3. In no scenario are there rules pointing at a non-working port.
4. Switching does not break the current connection when a new server is available (or the break is bounded and measured — [Т] W-05).
5. The config is reproducible: same input → same hash.

---

## 6. IPv6 Guard — **v2 archive** (not implemented in v1)

> **Status as of 2026-11-22.** spec v1.0 §5 (decision №11) excludes IPv6 Guard, global IPv6 detection and any IPv6 rules from the first version; the risk is accepted (decision №14). The contract below **is not implemented in v1** and is kept as a v2 reserve. The component does not exist in v1: no object, no events, no ACL. Rationale — №15 §3.2, №21 C3-01.

**Responsibility and boundaries (v2 reserve).** Detecting global IPv6 on WAN and enforcing a ban on client IPv6 forwarding. It does not disable the IPv6 subsystem, does not configure RA/DHCPv6, does not touch `network`/`firewall` UCI, and does not do NAT66.

**Inputs.** `ubus network.interface` (`wan`, `wan6`), `ip -6 addr`, `ip -6 route`, odhcpd prefixes, rule state in nft.
**Outputs.** `ipv6_wan_present`, sources (address/prefix/route), `guard_installed`, `client_ipv6_egress`, counter, event.

**Public methods.**
```go
type Guard interface {
    Detect(ctx) (Detection, error)
    Ensure(ctx, Policy) error   // idempotently installs/removes the rule via Policy Manager
    Status(ctx) (Status, error)
}
```
Events (v2 reserve only; not published in v1): `ipv6.present`, `ipv6.absent`, `ipv6.guard_failed`, `ipv6.guard_restored`.

**States and errors (v2 reserve).** `ABSENT`, `PRESENT_GUARDED`, `PRESENT_UNGUARDED`, `GUARD_UNKNOWN`. In v1 these states and the related warnings do not exist in the UI (REQ-011, spec §5): there is no mandatory IPv6 limitation warning in v1. Errors: `VM_ERR_GUARD_APPLY`, `VM_ERR_GUARD_VERIFY`.

**Interaction.** Policy Manager — rule installation; Core — state and warning; Diagnostics — report.

**Ownership.** Only the `ipv6_guard` chain (via Policy Manager). IPv6/RA/DHCPv6 configuration is **not its own**.

**Security.** Does not change addressing and does not disable IPv6; the rule does not affect LAN→LAN or router-originated traffic; an installation error is not masked.

**Failure behavior.** Rule installation failed → `GUARD_UNKNOWN` + critical warning, retry with backoff; IPv6 presence could not be verified → "absent" is not treated as proven; when IPv6 disappears the rule may remain (harmless) — decision [П].

**Acceptance criteria.**
1. When a global address/prefix appears, the client gets no IPv6 egress (a v2 reserve criterion; in v1 W-01 and any IPv6 tests are forbidden).
2. Internal LAN IPv6 and the router's service IPv6 work.
3. The absence of a default route is not considered protection: the state reflects exactly presence/absence of the rule.
4. On a rule failure the UI shows a critical warning, not "all good".

---

## 7. Device Manager

**Responsibility and boundaries.** Device discovery (DHCP leases, neigh/ARP, Wi-Fi association, bridge FDB), stable identity by MAC, offline records, record merging, Always DIRECT assignment. It does not apply rules itself — it hands assignments to Policy Manager.

**Inputs.** `/tmp/dhcp.leases`, `ip neigh`, `iwinfo`/ubus `hostapd`, `bridge fdb`; manual assignments.
**Outputs.** Device list (MAC, IP, hostname, online, last_seen, source), "device → mode" map, `devices.changed` event.

**Public methods.**
```go
type Devices interface {
    List(ctx, Filter) ([]Device, error)
    SetMode(ctx, mac string, mode Mode) error // default|always_direct
    Merge(ctx, macs []string) error
    Resolve(ctx) ([]Assignment, error)
}
```
Events: `device.online`, `device.offline`, `device.added`, `device.merged`, `device.mode_changed`.

**States and errors.** `online`, `offline`, `unknown`, `merged`. Errors: `VM_ERR_DEVICE_NOT_FOUND`, `VM_ERR_MAC_INVALID`, `VM_ERR_DEVICE_LIMIT`.

**Interaction.** Policy Manager — per-device rules; Core — events; Storage — offline records; Diagnostics — MAC randomisation report.

**Ownership.** The device model in `/etc/vpnmanager/devices.json`; the MAC source of truth is this module only.

**Security.** MAC is validated; names are never interpreted as code/commands; device data does not leave the router; record count is limited.

**Failure behavior.** A source disappears (for example `iwinfo`) — the remaining sources are used and the device is marked `unknown`, not deleted; offline records are kept with a TTL ([П]); on overflow — rejection with a clear error, without silent deletion.

**Acceptance criteria.**
1. A device with Always DIRECT bypasses the profile DIRECT/PROXY rules, the UDP allowlist and the VPN balancer; traffic is not blocked and DNS remains the standard router DNS (U9). U9 has no blocking levels, Quick Block or user BLOCK; verification — scenarios №71–№76 (№23 §9). When the mode is enabled the UI states that the device traffic does not go through the tunnel and shows a short permanent note in the card.
2. A reboot does not lose assignments.
3. MAC randomisation does not cause unbounded record growth (limit/TTL — [П]).
4. Merging records does not break assignments.

---

## 8. Subscription Manager

**Responsibility and boundaries.** Subscription loading (URL/file/JSON), format parsing for VLESS, VMess, Trojan and Hysteria2, typed conversion of accepted Xray JSON outbounds, non-mutating preview and one-shot confirmation, current set ID, transactional update, import report, preservation of an override by exact match of the normalised configuration (№13 §3.1). It never executes or persists the source JSON and never accepts system sections, listeners, routing, DNS or outbound chaining. It does not decide which server is active and does not assign profiles.

**Inputs.** URL (with token), local file, inline Xray JSON, provider response (JSON/Base64/link list), authorized rpcd SID for preview, user order.
**Outputs.** Subscriptions, servers, report "accepted N / rejected M / reasons", non-secret preview, event.

**Public methods.**
```go
type Subscriptions interface {
    Add(ctx, Source) (Subscription, error)
    Preview(ctx, sid string, Source) (Preview, error)
    Confirm(ctx, sid, previewID string, allowPartial bool) (Subscription, Report, error)
    CancelPreview(ctx, sid, previewID string) error
    Update(ctx, id string) (Report, error)
    Remove(ctx, id string) error
    Reorder(ctx, ids []string) error
    List(ctx) ([]Subscription, error)
}
```
Events: `subscription.updated`, `subscription.failed`, `subscription.import_report`.

**States and errors.** `never_updated`, `updating`, `ok`, `stale`, `failed`, `restricted`. Errors: `VM_ERR_FETCH`, `VM_ERR_PARSE`, `VM_ERR_EMPTY`, `VM_ERR_LIMIT`, `VM_ERR_SCHEMA`.

**Interaction.** Profile Manager — Restricted flag; Xray Observatory — availability (the application does not store it); Storage — data; Core — update event.

**Ownership.** `subscriptions.json`, `servers.json`; URLs/tokens — here only.

**Security.** HTTPS with certificate verification; the token is masked in the API/logs; response size and time limits; redirects to insecure schemes are forbidden; SSRF protection (do not contact localhost/metadata).

**Failure behavior.** A failed update does not erase previous servers; a partial parse keeps the valid entries and returns the report; an empty response is `VM_ERR_EMPTY`, not "delete everything"; a concurrent update and manual edit are serialised. A structurally invalid JSON document rejects the whole document without partial persistence. A preview is in memory only, expires after 5 minutes, is bound to the creating SID, is consumed once and is lost on restart; confirmation imports exactly the previewed set and never re-downloads it.

**Acceptance criteria.**
1. A failed update does not degrade the current connection.
2. The import report shows rejected entries and reasons.
3. The current set ID does not change on reordering or cosmetic edits.
4. The token is not visible in logs/diagnostics/UI after saving.
5. The user order is preserved after an update (D-13).

---

## 9. Profile Manager

**Responsibility and boundaries.** Storing profiles (routeOrder, 6 lists, DomainStrategy, GlobalProxy, UDP), compiling rules in a deterministic order, the Restricted flag, Pending reconnect. It does not generate the Xray config directly — it hands the compiled result to Xray Manager.

**Inputs.** Provider/user profile, priorities, assignments, subscription type.
**Outputs.** Compiled rule set, profile state, event.

**Public methods.**
```go
type Profiles interface {
    Save(ctx, Profile) error
    Assign(ctx, serverID, profileID string) error
    Compile(ctx, Profile) (Ruleset, error)
    SetPending(ctx, profileID string) error
    List(ctx) ([]Profile, error)
}
```
Events: `profile.saved`, `profile.compiled`, `profile.pending`, `profile.invalid`.

**States and errors.** `draft`, `saved`, `applied`, `pending_reconnect`, `invalid`. Errors: `VM_ERR_PROFILE_SCHEMA`, `VM_ERR_ROUTE_ORDER`, `VM_ERR_RESTRICTED`.

**Interaction.** Subscription Manager — source; Xray Manager — rules; Core — Pending reconnect; UI — editing.

**Ownership.** `profiles.json`, `assignments.json`.

**Security.** Domain/list validation; empty/cyclic rules are forbidden; Restricted cannot be bypassed by assigning a profile (D-07/D-13).

**Failure behavior.** An invalid profile is not applied and does not replace a working one; Pending reconnect persists until the next reconnection and is not lost on failure.

**Acceptance criteria.**
1. routeOrder is honoured (B-01).
2. GlobalProxy is honoured (B-02).
3. Restricted forbids profile assignment but does not block subscription switching (D-13).
4. Compilation is deterministic: same profile → same ruleset.

**Implementation note (Phase 4; accepted by the owner on 20.12.2026 and merged into `main` by Task 169, `analysis/173`).** The stub is
replaced by a real manager with `profiles.json` and `assignments.json`,
revision checks, deterministic compilation and the protected Restricted
profile. Server-to-profile assignments are reconciled when a subscription
replacement publishes a new server set; profiles survive. The compiled result
is consumed by the Xray configuration compiler, not generated by this package.
Evidence: `analysis/105`. **Task 106 correction:** one running configuration
has one active profile, and the compiler receives only the enabled servers
assigned to it; mixed assignments without an explicit profile are refused, not
guessed. Removal publishes assignments before profiles. Evidence: `analysis/106`.

---

## 10. Server availability — **removed from the component set (superseded U9)**

**Status: no own Failover Manager is implemented.** Server selection and availability checks are performed by standard Xray: `observatory`, `routing.balancers` (four strategies), `fallbackTag`.

**Removed:** application health-check (30 s / 8 s / ≤3), failure counters, `server_health` transitions, `Select`/`RequireSwitch`, `last_working_server`, the prioritised server list, the "3 × 5 minutes" auto-return, per-device fallback.

**What remains with the application:**
1. Generation of the Observatory and balancer configuration with correct `subjectSelector`, `probeUrl`, `probeInterval`, `enableConcurrency`.
2. `fallbackTag` driven by the `direct_on_failure` value.
3. Manual override of a single server: pinning, narrowing the balancer; it survives a successful update if the selected server is still in the set (exact match of the normalised configuration), otherwise it resets to `auto`.
4. Display of what Xray reports, without its own "healthy/unhealthy" interpretation and without promising instant failure detection.
5. Classification of `WAN_DOWN` separately from server unavailability.

**Criteria:** there is no own server health or failure counters in the code; when all servers are unavailable, behaviour is determined by `fallbackTag`; the UI does not claim that ping affects selection outside the `leastPing` strategy.

## 11. Staged Apply and rollback (Transaction Manager)

**Phase boundary (owner Option 1, Task 165, 2026-12-19).** This contract belongs to the Phase 6 Transaction Manager and is not implemented in Phase 4. Phase 4 does not provide a partial Transaction Manager; until Phase 6, `vpnmanager.config.apply` and `vpnmanager.config.discard` return `VM_ERR_UNSUPPORTED`. Stop/Start is not an approved substitute for D-06 staged apply/trial/commit/rollback.

**Responsibility and boundaries.** Running the "configuration + policy + process" transaction through phases P0–P8 (document №10 §7), the phase journal, the last-good snapshot, recovery after failure and reboot, loop protection. It does not generate the config and does not write rules itself.

**Inputs.** An apply/switch/restore request with the configuration revision; the current last-good; snapshots of previous rules.
**Outputs.** `op_id`, result (applied/rolled_back/failed), phase journal, new state.

**Public methods and events.**
```go
type Transactions interface {
    Begin(ctx, Request) (Operation, error)
    Status(ctx, opID string) (Operation, error)
    Rollback(ctx, opID string, reason string) error
    Recover(ctx) (RecoveryReport, error)
}
```
Events: `tx.started`, `tx.phase`, `tx.committed`, `tx.rolled_back`, `tx.recovered`.

**States and errors.** `preparing`, `validating`, `staging`, `starting`, `applying`, `trial`, `committed`, `rolling_back`, `rolled_back`, `failed`. Errors: `VM_ERR_BUSY`, `VM_ERR_PREFLIGHT`, `VM_ERR_TRIAL`, `VM_ERR_ROLLBACK_FAILED`.

**Interaction.** Xray Manager, Policy Manager, Storage, audit; called by Core only.

**Ownership.** The transaction journal and last-good snapshot (logical owner); Storage performs the physical writes; the network lock for the duration of the transaction.

**Security.** The initiator and reason are recorded; rollback requires no secrets; recovery performs no user input.

**Failure behavior (clarified by assignment №46, F-01).** A failure of any phase → rollback to last-good. If rollback is impossible (for example, last-good uses the same busy `api.listen`), the state is `DEGRADED/ENGINE_DOWN`: the interception policy is preserved, there is no automatic DIRECT, `EMERGENCY_DIRECT` is not set, last-good is not declared restored, and the cause of the failed rollback is recorded in the journal and diagnostics. `EMERGENCY_DIRECT` is possible only as a separate explicit emergency action (№20 §2, §8.2, REQ-169). A reboot in the middle of a transaction → the unfinished transaction is discarded and recovery runs.

**Acceptance criteria.**
1. The new configuration does not become permanent before a successful trial (D-06, T-06).
2. The previous working configuration is restored after any artificial failure.
3. After a reboot there is no "half-applied" state and no orphaned rules.
4. The apply/rollback cycle limit is honoured.
5. A failed rollback does not lead to automatic DIRECT and does not set `EMERGENCY_DIRECT` (scenario 131).

---

## 12. Backup, logging and diagnostics

**Responsibility and boundaries.** Three separate services in one module:
- **Backup** — creating/restoring a copy per D-10, schema version, restore validation.
- **Logs** — three files rotate under the approved O-2 model: `/var/log/vpnmanager/vpnmanager.log`, `xray/access.log`, `xray/error.log`; rotation trigger is a **fixed 1 MB** (a rotation trigger, `daily` + `minsize` with `copytruncate`, not a strict maximum file size), with one compressed archive copy per file. The user cannot change the threshold; `get_rotation` is read-only and `set_rotation` does not exist in the API or in LuCI. Task 146 makes `vpnmand` write `vpnmanager.log` (mode `0600`, directory `0755`, same line to stderr and the file) while preserving OpenWrt system logging, and exposes all three fixed sources read-only in the API and the LuCI Logs page with 20/50/100 line views, bounded reads and no arbitrary paths. There is no own event journal, no custom logging daemon and no manual log clearing.
- **Diagnostics** — read-only reports: state, rules, listeners, WAN, conflicts; there is no resource monitoring and no conntrack monitoring. IPv6 is **not part of** the current v1 diagnostics: global IPv6 presence is not detected, not computed and not displayed (spec §5, decision №11). The guard contract — §6, marked as a v2 archive.

**Inputs.** Module events, backup/restore request, report request.
**Outputs.** Archive, logs, report (text/JSON), event.

**Public methods and events.**
```go
type Ops interface {
    Backup(ctx, Options) (Archive, error)
    Restore(ctx, Archive, Confirm) error
    Report(ctx, Kind) (Report, error)
    ListLogs(ctx) ([]LogFile, error)
}
```
Events: `backup.created`, `backup.restored`, `logrotate.completed`, `logrotate.failed`, `diagnostics.ready`.

**States and errors.** `idle`, `running`, `done`, `failed`, `incompatible`. Errors: `VM_ERR_STORAGE`, `VM_ERR_BACKUP_SCHEMA`, `VM_ERR_NO_SPACE`, `VM_ERR_RESTORE_VALIDATION`.

**Interaction.** Storage — files; Core — events; UI — reports; Transaction — restore through apply.

**Ownership.** `/etc/vpnmanager/backup/*`, the `logrotate` configuration, reports in `/tmp`.

**Security.** Masking of URLs/tokens/UUIDs/keys; the archive is unencrypted (D-10) with mode 0600 and an explicit warning; diagnostics runs no mutating commands.

**Failure behavior.** No space — the backup is rejected before writing; a corrupted archive — restore is rejected with a reason; rotation does not damage the source log and does not stop Xray; partial record loss within the `copytruncate` window is not denied.

**Acceptance criteria.**
1. No secrets in logs and reports (T-09).
2. Rotation covers all three files at the fixed 1 MB trigger and does not restart Xray; one compressed copy per file.
3. Restore does not activate an invalid configuration (T-10).
4. The backup contents match D-10; Geo/logs/time are excluded.
5. Diagnostics works in `DEGRADED` and does not change state.

---

## 13. LuCI UI and interaction with the daemon API

**Responsibility and boundaries.** Displaying state and controlling it through ubus; no business logic and no direct system calls. Lua controllers are not used (they are absent from the firmware) — a JS view + ucode/rpcd.

**Inputs.** `vpnmanager.event` events, method responses, user actions.
**Outputs.** ubus calls; display of status, warnings, reports.

**Screens (minimum, exactly six tabs).** Overview; Subscriptions & Servers; Devices; Routing; Diagnostics; System (including intent).

**Public methods and events.** Only through `vpnmanager.*`. The browser holds no push subscription: per **Q-9** it uses adaptive polling of `vpnmanager.status` and `vpnmanager.operation.status` — critical status every 2–5 s, components ~5 s (values to be confirmed on hardware), without parallel duplicate requests, and with a full status request after connectivity is restored. The former resource-monitoring interval (5–10 s) and secondary-statistics interval (30–60 s) are **superseded**: v1 has no resource monitoring and no statistics block. Transient ubus events only refresh the current status and are not history.

**States and errors.** Displays all system states and `DEGRADED` reasons; API errors are human-readable with a code for diagnostics. Prominently and separately: `DISABLED_BY_USER` ("disabled by you"), `DEGRADED/POLICY_NOT_APPLIED` ("traffic goes direct"), `FALLBACK_DIRECT`/`FALLBACK_BLOCK`. There are no DNS states and no IPv6 Guard states in v1.

**Interaction.** rpcd/ACL → Core; does not access files or processes directly.

**Ownership.** Presentation only; no system resources.

**Security.** No secrets in the DOM/URL; confirmation for purge and restore; XSS protection when rendering device/server names; no arbitrary commands.

**Failure behavior.** Daemon unavailable — a clear screen instead of an empty status; stale data is marked with its timestamp; after reconnection the state is reloaded.

**Acceptance criteria.**
1. All D-14 states are displayed distinguishably; "disabled by the user" does not look like an error.
2. There are no IPv6 Guard states or warnings in the UI; v1 requires no mandatory permanent warning about unprotected IPv6 (spec §5).
3. No UI action runs without the corresponding permission.
4. Test №27 (no duplicated settings) passes.
5. Secrets do not reach the browser after saving.

---

## 14. Blocklists Manager — **excluded from the project (superseded U9)**

**Status: the subsystem is neither implemented nor deferred.** Removed: list sources and categories, loading/updating/deduplication/validation, list versions and rollback, whitelist, system exceptions, per-device and per-group sets, DNS-level statistics, Quick Block, `temp_blocklist_off`, DNS filtering.

If needed, the user installs specialised OpenWrt packages (Adblock, AdGuard Home) themselves; the application does not manage them and is not a DNS filter. Malware/Phishing protection is not promised.

The historical description is №19 (not a normative document). Places where the subsystem was mentioned (API, models, states, tests) are marked superseded.

## 15. Consolidated contract matrix

| Component | Owns | Key failure | Verification |
|---|---|---|---|
| Core | queue, runtime | loss of signals | T-14 |
| ubus API | objects, ACL | no permission / busy | T-05 |
| Policy Manager | nft, rule, route | nft error | T-06, T-12 |
| ~~DNS Manager~~ | **superseded U9** — DNS is standard | — | — |
| Xray Manager | config, process | crash / config error | T-04, T-06 |
| ~~IPv6 Guard~~ | ~~`ipv6_guard`~~ — **outside v1** | not created | — |
| Device Manager | device model | source loss | tests №11–13 |
| Subscription Manager | subscriptions, servers | failed update | T-13 |
| Profile Manager | profiles, assignments | invalid profile | tests №2–10 |
| ~~Failover Manager~~ | **superseded U9** — availability is at Xray | — | W-03, W-05 |
| Transaction Manager | journal, last-good | phase failure | T-06 |
| Backup/Logs/Diag | archives, three approved logs (application + two Xray), reports | no space / corrupt archive | T-10, W-15 |
| ~~Blocklists Manager~~ | **superseded U9** — excluded | — | — |
| Audit | settings audit, Undo | overflow, record loss | W-07 |
| LuCI | — | daemon unavailable | T-05, №27 |
