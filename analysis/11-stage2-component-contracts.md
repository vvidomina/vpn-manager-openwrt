# Document №11. Stage 2: component contracts

**U9 actualization (2026-11-26, rev. 2), superseded in part by the owner decision recorded in `analysis/14` (DNS Manager approved for Phase 7).** The Failover Manager (§10) and Blocklists Manager (§14) contracts remain removed from the current architecture. DNS Manager (§4) is approved for v1 as Phase 7 and its contract is defined at the approved level; it is not yet implemented. Active components: Core/Supervisor, API/ACL, Policy Manager, Xray Manager (including Observatory/balancer generation and manual override), Device Manager, Subscription Manager, Profile Manager, Transaction Manager, Storage, audit, LuCI, and DNS Manager (Phase 7, not implemented). There is no general event journal, analytics or resource monitoring. The §15 matrix is aligned with this list.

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

**Responsibility and boundaries.** Sole owner of the project nftables table `inet vpnmanager`, fwmark, `ip rule`, routing table, effective routing decision and Policy Manager-owned TPROXY/routing lifecycle state. It applies/removes interception and per-device policy, stages and atomically applies nftables, manages policy routing, verifies listener readiness before rules point at it, and exposes the effective `DIRECT`/`PROXY` decision to Phase 7. There are no IPv6 chains in v1 (spec §5). It does not decide *which* VPN server to use, does not write the Xray config, does not own Xray process state and does not implement DNS.

**Inputs.** Desired policy from Transaction Manager (rule set: LAN→proxy, Always DIRECT, UDP allowlist, TPROXY port, mark, table, policy generation); approved engine-failure behavior (`direct_on_failure`); listener-readiness signal from Xray Manager; WAN state from Core/network observation; typed interception requests from DNS Manager in Phase 7.
**Outputs.** Applied rule state, effective policy generation, counters, mismatch and listener-availability facts, `policy.applied/failed` and `policy.mismatch` events, `Status` diagnostics, and the effective routing decision used by Phase 7.

**Public methods and events.**
```go
type RoutingClass string // "DIRECT" | "PROXY"

type RoutingContext string // "traffic" | "dns"

type RoutingQuery struct {
    Context         RoutingContext
    MAC             string
    SourceIP        net.IP
    Destination     net.IP
    Protocol        string // "tcp" | "udp" | "other"
    DestinationPort uint16
    Ingress         string // LAN bridge/interface, when known
}

type RoutingDecision struct {
    Class            RoutingClass // effective after priority, device mode and policy state
    Reason           string       // e.g. ALWAYS_DIRECT, UDP_DEFAULT_DIRECT, UDP_ALLOWLIST_PROXY, PROFILE_PROXY, PROFILE_DIRECT, BLOCK, ENGINE_DOWN_BLOCK, WAN_DOWN
    PolicyGeneration uint64
    ProfileID        string
    RuleID           string
    FallbackState    string       // "" | "POLICY_FALLBACK_DIRECT" | "POLICY_FALLBACK_BLOCK" | "POLICY_EMERGENCY"
    EngineState      string       // copied separately; never merged into Class
    WANState         string       // copied separately; never merged into Class
}

type Policy interface {
    Stage(ctx context.Context, p Desired) (Plan, error) // nft -c and route/rule validation, no changes
    Apply(ctx context.Context, plan Plan) (Applied, error) // only when TPROXY listener is verified ready
    Rollback(ctx context.Context, prev Applied) error
    Remove(ctx context.Context) error
    Status(ctx context.Context) (Status, error) // desired/applied generation, presence, counters, mismatches, lifecycles
    Decide(ctx context.Context, q RoutingQuery) (RoutingDecision, error) // stable Phase 6→7 contract; no DNS interception
    RequestInterception(ctx context.Context, req InterceptionRequest) (Plan, error) // typed request from DNS Manager, Phase 7
}
```
`Decide` is an internal Go interface, not a new ubus method. `Context=dns` uses the same device/Always DIRECT/profile/routing logic, excludes the UDP allowlist by definition, and returns the already-computed `DIRECT` or `PROXY` class; it does not classify DNS independently and does not add DNS interception. `RequestInterception` is the single Policy Manager boundary for Phase 7 firewall needs; the concrete typed request schema is defined in Phase 7 and must not be a raw nft/shell passthrough. No DNS-specific ubus methods are created.
Events: `policy.applied`, `policy.removed`, `policy.mismatch`, `policy.apply_failed`, `policy.rollback_failed`, `policy.emergency`.

**States and errors.** Desired policy state (`absent`, `staged`, `applied`, `rollback_failed`, `failed`); applied policy generation; engine state and WAN state are separate signals and are never inferred from desired policy. Errors: `VM_ERR_NFT`, `VM_ERR_ROUTE`, `VM_ERR_RULE`, `VM_ERR_MARK_BUSY`, `VM_ERR_TABLE_BUSY`, `VM_ERR_TPROXY_UNAVAILABLE`, `VM_ERR_CAPABILITY`, `VM_ERR_POLICY_EMERGENCY`.

**Interaction.** Called only by Transaction Manager for mutation; read by Diagnostics; reports mismatches and emergency to Core; consumes listener readiness from Xray Manager; exposes `Decide`/`RequestInterception` to Phase 7 DNS Manager. WAN_DOWN is reported as a separate condition and takes priority over VPN fallback; it does not change the applied policy by itself.

**Ownership.** `table inet vpnmanager` (IPv4 chains only; a separate table, never the internal `inet fw4`), `ip rule` with the project mark, policy routing table and its local route, fwmark allocation, TPROXY listener port contract (the port is defined once by Xray Manager and passed through the component contract), effective routing decision. Firewall4 INPUT admission is a single package-owned chain-prepend extension file installed by the package; Policy Manager only verifies the exact active rule and never edits `inet fw4`. Table number `1000`, fwmark `0x1000`, and hook priority remain proposals until target occupancy/conflict checks pass (`TV-04`); the normative hook point is a dedicated prerouting base chain after fw4 `mangle_prerouting` (`-150`) and before fw4 `dstnat` (`-100`), i.e. numeric priority `-145`, subject to target verification. The prior `-150` proposal conflicts with fw4's `mangle_prerouting` tie and is not treated as final. It **does not change** `/etc/config/firewall`, `inet fw4`, global sysctls or Flow Offload settings.

**Security.** Only validated atomic nft batches; all interface/address names are validated; interpolating user strings into rules is forbidden; mark/table/hook occupancy is checked before use; no rule may point at a closed listener; no global OUTPUT interception, no router-originated interception and no implicit DIRECT bypass.

**Implementation status (Task 196, initial IPv4 slice).** The real kernel backend exists in `internal/policy` and implements this contract's lifecycle with an injected `ListenerChecker` readiness boundary; `cmd/vpnmand` still uses `Stub` because no approved production Xray transparent-listener/readiness contract exists. Host unit/command tests and isolated WSL2 network-namespace tests cover the initial slice; AX3000T target verification remains NOT TESTED (`analysis/202`). Task 197 closed the Task 196 audit findings: capability probes fail closed on unknown/unreadable/malformed state, Rollback is limited to proven previously applied generations with matching plan/Applied records, and post-Install Apply verification plus read-only Status revalidate `br_netfilter`, Flow Offload, nftables flowtable, `br-lan`/`lo`, TPROXY module and fw4 INPUT capability state (`analysis/203`). Task 198 corrected Flow Offload directive parsing to fail closed on missing/empty/malformed values and bounded proven-applied history to the current and immediately previous successful generation, with expired rollbacks rejected before kernel mutation and `Remove` clearing history (`analysis/204`).

**Implementation status (Task 200, production integration; D-54).** `cmd/vpnmand` now registers the real Policy Manager backend through `policy.Coordinator` (component name `policy`, registered after Xray) and removes the `Stub` from the production lifecycle. The `PolicyRuntime` wrapper starts Xray then applies policy, and on disable removes policy before stopping Xray; shutdown uses reverse component order. `Coordinator.Apply` resolves Always DIRECT from Device Manager, waits boundedly for fresh structured listener readiness (PID/start time, config generation/hash, expected address/port, separate TCP/UDP sockets and `IP_TRANSPARENT`, snapshot identity/time), then stages and applies the next generation. Stale, partial, permission-denied or unsupported (`pidfd_getfd`) evidence is refused and never replaced with a weaker check. Policy Manager's shared `FlowOffload(ctx)` capability result is exposed to the Dashboard (separate software/hardware states and warning); D-54 requires both disabled and fails closed on enabled or unknown state. Firewall4 INPUT admission uses the package-owned native `chain-prepend/input` file `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft` (`meta mark 0x1000 iifname "br-lan" meta l4proto { tcp, udp } accept comment "vpnmanager:tproxy-input"`); Policy Manager verifies exactly this rule and never edits `inet fw4`. TPROXY preserves the original destination IP/port and delivers to the local transparent socket through policy routing; it does not rewrite the destination. Unexpected local Xray loss leaves the applied policy in place (fail-closed terminal drop) and never triggers automatic PROXY-to-DIRECT fallback; recovery requires fresh readiness and a successful new Apply. Report: `analysis/206`.

**Failure behavior.** If applying a new policy fails, the Transaction Manager must preserve or restore the last successfully applied policy. If no previously working policy exists, VPN must remain inactive and must not be reported as protected or active. If restoration of the previous policy fails, the system enters an explicit emergency state, reports a critical policy error and must not silently remove interception or transition VPN-intended traffic to DIRECT. The `direct_on_failure` setting does not authorize DIRECT fallback for a Policy Manager or transaction failure. Recovery must be explicit, observable and consistent with the last verifiably applied network state.

A failed policy application is never reported as successful (`ACTIVE` requires the successfully applied generation, a ready listener and traffic verification). Rules pointing at a dead port never remain silently active: TPROXY with no transparent listener returns `NFT_BREAK`, so the policy includes a terminal VPN-intended drop rule after the TPROXY rule; when `direct_on_failure=false` this yields fail-closed blocking on engine failure, and when `direct_on_failure=true` Policy Manager applies the separate approved DIRECT fallback policy. If that fallback application itself fails, the previous fail-closed policy remains and the failure is reported; no implicit bypass is created. On reboot orphaned project rules are cleaned by the explicit `inet vpnmanager` table identity; `fw4 flush`/firewall stop may remove all tables, including `inet vpnmanager`, and must be detected and recovered explicitly as specified in `analysis/10` §16.

**Acceptance criteria.**
1. Re-applying is idempotent: no duplicate chains/rules/routes; resource ownership is unique.
2. An artificial nft/route/rule error preserves the last applied policy; with no previous policy it leaves VPN inactive and never reports success.
3. There is no state "rule points at a closed port"; TPROXY listener readiness is verified before apply and re-checked in `Status`.
4. A mismatch (rule removed externally or by fw4 lifecycle) is detected and reflected in the status; recovery is explicit.
5. v1 has no IPv6 rules. The order relative to fw4, INPUT acceptance, br_netfilter behaviour and Flow Offload compatibility are mandatory target verification gates (REQ-203, REQ-209, REQ-211, REQ-213) and are not claimed verified here.
6. `Decide` returns one effective `DIRECT`/`PROXY` class with reason and policy generation for the same policy snapshot consumed by traffic interception; DNS never receives a second classifier.

### 3.1 Phase 6 interception path and lifecycle

1. **Ingress and ownership.** Only LAN client traffic on `br-lan` enters the policy path in `inet vpnmanager` prerouting. Router-originated traffic (OUTPUT) is outside interception. Xray upstream connections and Observatory probes are excluded by owner/UID/socket/mark rules so they cannot re-enter the TPROXY inbound; Hysteria2 upstream UDP/QUIC is ordinary Xray-originated userspace UDP and uses the same exclusion.
2. **Ordering in the policy chain.** Universal exclusions (IPv4, `br-lan` ingress, router-local destination, DNS/53) → saved connection class from conntrack mark (D-56: DIRECT returns; PROXY dispatches TCP/UDP to TPROXY or drops fail-closed for unexpected protocols; BLOCK drops) → Always DIRECT MAC match → WAN_DOWN preservation (no VPN fallback switch) → explicit UDP policy (UDP default DIRECT; allowlisted ports/ranges TPROXY; DNS excluded and Phase 7-owned) → TCP Follow routing to TPROXY → terminal VPN-intended handling (`tproxy` or explicit drop). New connections are classified under the current generation; established connections with a saved class keep it until termination/expiry. Unmarked established pre-activation traffic becomes DIRECT. Matching is by MAC in the L2 context where the frame is available plus the minimal sets needed for UDP ports and exclusions; no per-device and no per-port rule explosion.
3. **TPROXY delivery.** TPROXY preserves the original destination and requires `IP_TRANSPARENT`; policy routing uses the project fwmark, one `ip rule` and a local route (`local default dev lo table <id>`), not a NAT redirect. The transparent listener must be listening before the policy is applied. A missing listener yields `NFT_BREAK` and must hit the explicit terminal drop, never an unintended fallthrough to DIRECT.
4. **INPUT and fw4.** TPROXY-delivered packets traverse the local INPUT path. A separate base-chain `accept` cannot override a later fw4 drop. The existing fw4 input/LAN acceptance must therefore be verified on target; Policy Manager must not modify `inet fw4`. If fw4 INPUT drops TPROXY-delivered traffic, TPROXY activation is refused until a native fw4 integration is demonstrated necessary and separately approved (`TV-03`).
5. **Flow Offload.** Flows already offloaded, or offloaded after policy change, can bypass netfilter hooks. Policy Manager checks UCI settings, flowtables and conntrack offload flags. It never disables or modifies Flow Offload; if unsafe bypass is detected, TPROXY activation is refused and a persistent Dashboard warning is shown only after actual detection (`D-27`).
6. **Bridge gate.** L2-bridged LAN frames reach `inet` prerouting only when bridge netfilter is enabled, but enabled IPv4 bridge netfilter is incompatible with TPROXY socket delivery on the known kernel interaction (TPROXY runs in `br_nf_pre_routing()`, then the receive path orphans the socket association). Policy Manager preflight therefore refuses enabled `br_netfilter` without changing sysctls; absent/disabled bridge netfilter is accepted for L3-routed LAN traffic through the `br-lan` gateway, where normal IP prerouting runs. This routed path is verified in isolated WSL2 network namespaces; target-state proof remains `TV-01` NOT TESTED. L2-bridged frames not addressed to the router are outside interception.
7. **Lifecycle.** `fw4 reload`/restart and `/etc/init.d/firewall stop` behaviour must be verified (`TV-03`); the latter can flush all nft tables. Startup/reboot cleans orphaned `inet vpnmanager` state before apply. On VPN Manager shutdown, Policy Manager removes its own table, `ip rule`, route and project mark use only after Xray/listener shutdown ordering is safe; it never flushes conntrack globally and does not touch `inet fw4`. Per-connection conntrack marks are kernel state and are not deleted on table removal; flows expire naturally.
8. **Connection class and policy Apply (D-56, revised Task 262; supersedes D-28 exact termination).** Non-Apply policy changes apply immediately to new connections while established TCP/UDP connections retain their previous `DIRECT`/`PROXY`/`BLOCK` class until natural termination/expiry. Policy Manager stores the class in its owned conntrack-mark bits `0x30000000` (`DIRECT=0x10000000`, `PROXY=0x20000000`, `BLOCK=0x30000000`), preserves non-project bits and never reuses the TPROXY packet fwmark `0x1000` for connection state. Preflight refuses any foreign nft rule using `ct mark` and refuses missing `CONFIG_NF_CONNTRACK_MARK` support before kernel change. A routing-policy/profile Apply uses one controlled full Xray process restart through Xray Manager as the approved mechanism: the complete candidate configuration is compiled and validated before the working Xray process or effective policy is disrupted; one full restart follows; readiness is verified before success is published; new connections after successful Apply use the new policy. Established connections may be interrupted by Apply and no guarantee is made that they survive Apply; Apply must not leave a mixed or partially updated routing policy. Xray RoutingService hot rule mutation and a second runtime routing-rule owner are not used. Candidate validation failure leaves the running Xray process and effective policy intact; start/readiness failure does not publish success and attempts recovery of the previous known-good configuration through the existing lifecycle; recovery failure is reported distinctly and remains fail-closed for PROXY traffic with no implicit DIRECT fallback. No CTA_ID compare-and-delete, tuple-only deletion, global flush or router reboot is used. TPROXY chains/rule/route remain in all modes so saved PROXY flows keep their class or fail closed; BLOCK never implicitly becomes DIRECT. NAT preserves the mark; related flows are separate entries classified independently; forwarded invalid/untracked traffic has no stable class storage and is dropped fail-closed after the universal exclusions; unmarked established pre-activation traffic is marked DIRECT (unmarked unidirectional UDP is exposed as `ct state new` and is classified under current policy at first activation). The approved warning is shown before confirmation of mutating policy actions (device mode change, VPN enable/disable) with Russian UI localization per D-56. Device mode and UDP-policy settings changes reconcile an active policy synchronously; failure preserves the previous applied policy and restores the previous device mode where applicable. The model does not prevent conntrack exhaustion and does not diagnose earlier growth. `TV-05` is retired; target packet behavior is `TV-06` NOT TESTED.
9. **Capabilities.** `kmod-nft-tproxy` is not in the default target package list; `kmod-nf-conntrack` provides `CONFIG_NF_CONNTRACK_MARK=y` on OpenWrt 25.12 (no `conntrack` userspace utility dependency for connection affinity, and labels are not required). Preflight must detect missing `ct mark` support/foreign `ct mark` rules and refuse TPROXY activation/policy update before kernel change; package dependencies belong to Phase 9 packaging, not this documentation task.

**Desired/applied synchronization and ambiguous persistence (Task M-05-Correction, C-01).** Policy-dependent persisted mutations — `devices.set_mode`, `devices.delete` and UDP-allowlist `config.set` — serialize on one narrow mutation lock in `vpnmand`; the lock order is mutation lock → coordinator/backend locks and no coordinator/backend path takes the mutation lock. After persistence success or error (including directory-sync/audit publication uncertainty), the API orchestration layer reads authoritative persisted state back (`engine.GetConfig` for settings, `devices.Resolve` for devices) and never applies a caller's in-memory value. If readback confirms unchanged policy inputs and the active policy is synchronized, no generation is created; if persistence failed before publication, the original persistence error is returned without reapply. If readback confirms published policy-input change (even after an error), the actual persisted state is reconciled; the original persistence error is still returned and the failed save is never reported successful. Readback failure makes desired state unknown and exposes `mismatch=true`/`recovery_required=true`; no assumed state is applied.

On Reapply failure the failed persisted state is recorded, a newer mutation is checked before rollback, and rollback is conditional: settings restore only the UDP allowlist field using the current settings revision (preserving unrelated newer settings); device mode restore uses compare-before-restore and refuses when the current mode or record changed. The persisted rollback and the applied policy are both verified; failed, superseded or unverifiable rollback leaves mismatch/recovery-required diagnostics. Device deletion reconciles the actual remaining Always DIRECT device set from readback, including ambiguous deletion results, and never restores deleted records. A successful verified reconciliation clears obsolete diagnostics; an idempotent repeated `set_mode`/`config.set` for an already persisted value repairs an active unsynchronized policy without daemon restart or enable/disable. No new persistence owner, journal, timer, daemon or dependency is introduced; D-56 connection-affinity semantics are unchanged and Policy Manager remains the sole owner of applied kernel policy.

**S-3 candidate configuration boundary (Task 219, 2026-12-29; corrected in Task 220 and Task 221; supersedes C-01 only for candidate `config.set`).** Under the owner-approved candidate model (`analysis/14` §15, §17, §18), the API/engine path for `vpnmanager.config.set` validates and persists only `settings.candidate.json` with an independent candidate revision; it does **not** call Policy Manager, does not reconcile UDP policy and does not touch the confirmed `settings.json`, runtime Xray, last-good, rollback state or intent. Every candidate read-modify-write in the engine, subscription manager and bootstrap uses the shared `config.CandidateStore` per-root serialization: a process-local mutex plus a blocking exclusive OS `flock(2)` on the dedicated stable-inode `<persistent-root>/settings.candidate.lock`, shared by the daemon and the one-shot `-autoupdate` process, with explicit lock errors and no network work inside the candidate critical section. The scheduled command carries the exact configured `-config` path plus the lock and log directory overrides (Task 222), shell-quoted and safe for BusyBox crond and standard crontab parsing, so the one-shot process selects the same persistent root and lock inode. Candidate and confirmed-baseline revisions and candidate-versus-confirmed comparison use the canonical editable-settings projection that excludes runtime-only `Intent`; `Enable`/`Disable` change runtime intent without changing the candidate revision or invalidating a valid confirmed marker, and candidate writes/discard cannot change runtime intent or make a stale candidate `Intent` authoritative. `vpnmanager.config.discard` restores the candidate from a valid confirmed baseline only when that baseline exists and likewise never touches policy/runtime/last-good/intent. `vpnmanager.config.get` exposes separate candidate revision/state, confirmed state/revision and observed runtime state without secrets; `config.validate` stays side-effect-free. `vpnmanager.config.apply` validates the expected revision and runs the complete Task 223 P0–P8 transaction pipeline (`analysis/14` §20; `READY_LOCAL` is local readiness only); rejection or failure never promotes the candidate, writes a confirmed marker or claims success, and preserves the candidate. The C-01 synchronization contract above remains in force for the retained confirmed-configuration write seam (`SaveConfig`), `devices.set_mode` and `devices.delete`, and the future Commit/confirmed-write path; it no longer applies to candidate `config.set`. A future Commit must use the CandidateStore snapshot and preserve current confirmed runtime intent. No new persistence owner, journal, timer, daemon or dependency is introduced, and Policy Manager remains the sole owner of applied kernel policy.

---

## 4. DNS Manager — approved for Phase 7 (U9 DNS exclusion superseded)

**Status: approved component, not implemented.** The previous U9 exclusion of DNS Manager from v1 is superseded by the owner decision recorded in `analysis/14`. DNS Manager is a real Phase 7 implementation phase after Phase 6 Routing & Policy Manager and before Phase 8 product UX, Phase 9 packaging and Phase 10 Release Candidate acceptance. It is not a post-release reminder, research-only milestone or deferred v2 feature. Current product behavior remains standard OpenWrt DNS until Phase 7 is implemented.

**Responsibilities (Phase 7).** DNS Manager owns the approved DNS policy, DNS configuration and DNS runtime responsibilities: DNS query interception and integration required to direct queries through the correct DNS path; DNS selection according to the effective traffic-routing policy; Local/DIRECT and Always DIRECT DNS behavior; DNS behavior for VPN-routed traffic according to applicable profile/routing rules; bootstrap resolution for VPN server and DNS upstream hostnames with prevention of DNS dependency cycles; DNS transport and upstream configuration; DNS cache ownership and isolation where required by different DNS policies; DNS-specific fallback and failure behavior; DNS service health, meaningful operational states, diagnostics and recovery.

**Ownership boundary.** Policy Manager remains the sole owner of nftables, fwmarks, `ip rule` and routing tables. If DNS interception requires firewall rules, DNS Manager must use the defined Policy Manager interface and must not directly modify Policy Manager-owned network resources. Do not create a second owner for dnsmasq configuration or another parallel system-DNS manager. Do not add a daemon, timer, scheduler, health manager or dependency without demonstrated need. Platform-native OpenWrt mechanisms and existing components must be assessed against the actual requirements and exact target versions before any custom component or dependency is proposed; a custom component or dependency is justified only by a documented capability gap.

**System DNS integration boundary.** DNS Manager does not own the OpenWrt DHCP configuration or the general dnsmasq configuration. It may integrate with dnsmasq through an approved runtime mechanism, but must not assume write access to `/etc/config/dhcp`. The selected integration mechanism must be documented, validated against the exact OpenWrt target version, and tested for reload, failure and recovery behavior. If a suitable integration mechanism cannot be established from existing evidence, record it as an open question; do not invent an implementation.

**Temporal DNS behavior.** Before Phase 7 acceptance, VPN Manager does not manage or intercept DNS; all devices, including Always DIRECT devices, use existing standard OpenWrt DNS behavior. After Phase 7 acceptance, DNS Manager applies the approved DNS policy: Local and Always DIRECT traffic uses the DIRECT/local DNS path; VPN-routed traffic uses the DNS path selected by the effective routing and DNS policy; bootstrap follows its separately approved policy. The transition must not silently change approved traffic-routing priorities or introduce an unapproved VPN-to-DIRECT DNS fallback.

**Phase 6 integration contract (established by D-32 and extended by D-50; complete DNS integration CLOSED by owner-approved D-53 Option A (Task 192); normative in §3).** Phase 6 owns the effective routing decision. DNS Manager in Phase 7 consumes the already-computed effective routing class (`DIRECT` or `PROXY`) through Policy Manager's internal `Decide(ctx, RoutingQuery{Context: "dns", ...})` result; it must not implement a duplicate device/profile/routing classifier. DNS Manager does not own nftables, fwmarks, `ip rule` or routes. Any DNS interception request is submitted as a typed `InterceptionRequest` to Policy Manager, which alone stages/applies it; no raw nft/shell passthrough and no DNS-specific ubus method is added. The query context `dns` excludes the UDP allowlist by definition. Phase 6 implements no DNS interception, DNS Manager, DNS daemon, DoH client or DNS dependency. Xray internal routing lookups do not carry originating LAN client identity or effective routing class; D-53/P6-04 is CLOSED by owner-approved Option A (Task 192; Option B not selected) and the complete DNS integration contract is closed at the architecture level (Phase 6 does not implement router-global DNS policy, DNS interception or DNS redirection for router-originated traffic; router-originated traffic remains DIRECT; Phase 6 provides the effective client routing-class contract for Phase 7; DNS Manager in Phase 7 owns DNS policy/runtime and uses the Policy Manager interface).

**Inputs.** Effective routing policy, device mode, profile/routing rules, VPN state, upstream configuration, bootstrap requirements. **Outputs.** DNS policy state, DNS configuration, DNS runtime health, DNS diagnostics, `dns.*` events (method details to be specified in Phase 7).

**Unresolved contract details (open questions, not invented here).** Exact ubus method names and states, persistent model fields, cache isolation mechanism, DNS fallback semantics (independently defined from traffic fallback; `PROXY_FALLBACK_DIRECT` is not silently inherited), DoH/DoT handling, and platform-native capability assessment are recorded as open questions in `analysis/21` and must be closed before or during Phase 7. No API methods or model fields are invented in this document.

**Scope restrictions (remain out of v1 unless separately approved).** AdBlock/AdGuard functionality and ads/tracker lists; Malware/Phishing filtering; domain blocking and DNS filtering; per-device DNS attribution and DNS-level statistics; FakeIP; IPv6 support, IPv6 Guard and IPv6 tests; broad claims that arbitrary DoH over HTTPS/443 can be blocked; any automatic DNS fallback that silently bypasses the selected VPN DNS policy.

**Criteria (current).** Until Phase 7 is implemented: no DNS interception is added to the Xray or application configuration by Phase 4/5 work; no project DNS settings are claimed as implemented in the UI; changing a profile or subscription does not change DNS. After Phase 7: DNS Manager satisfies its approved contract and tests.

## 5. Xray Manager

**Responsibility and boundaries.** Xray config generation for VLESS, VMess, Trojan and Hysteria2, `xray -test` validation, process start/stop/restart, listener checks, outbound preflight, trial verification of real traffic, server switching without a "dead port". The compiler consumes only the typed `Server` model and never an imported raw JSON document or arbitrary Xray section. It rejects unsupported protocol/transport/security combinations, missing mandatory fields, outbound chaining, listeners and user-provided routing/DNS/API/logging/policy before Xray starts. The generated Xray configuration reserves the top-level `dns` section as the sole Phase 7 DNS Manager integration point; Phase 6 never owns or emits DNS policy (D-50); `routing.domainStrategy` keeps all three values `AsIs`/`IPIfNonMatch`/`IpOnDemand`. It does not own nft/route and does not decide when to enable the VPN (that is Core/Transaction).

**Inputs.** Server + profile, UDP policy, TPROXY port, strategy/override settings and `direct_on_failure`. DNS is not part of the Xray configuration; DNS Manager handles DNS in Phase 7, and until then standard OpenWrt DNS is used (U9); Guard is outside v1.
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

**Interaction.** Transaction Manager — phases; Policy Manager — port/interception; Subscription/Profile — data. Xray Observatory is the only probe source; Xray `routing.balancers` provides the native strategies/fallback. Automatic selection is exact native Xray Balancer/strategy behavior using native Observatory observations (D-46): no manager controller, threshold, timer, probe or scheduler exists. Manual preference/runtime override uses only `GetBalancerInfo`/`OverrideBalancerTarget` (D-34/D-47); automatic backup/return is not provided in v1 (D-47 Option B, Task 192). The generated `api` block uses literal IPv4 loopback and exactly `ObservatoryService` plus `RoutingService`; all other services and listeners are rejected, while the full-service local-process exposure of RoutingService is documented and accepted (D-34).

**Ownership.** Xray Manager is the **logical owner** of `/etc/vpnmanager/xray/config.json` — the persistent generated configuration. **Storage is the sole physical writer** of managed project files and performs the write: a temporary file in the same directory → validation by the same Xray version → atomic replacement, with no rewrite when content is unchanged; `root:root`, `0600`, explicit `-config`. No component, including the init script and package hooks, writes this file directly bypassing Storage. The Xray process is started only through the single launcher with `flock` (§5 below); temporary artefacts live in `/tmp/vpnmanager`. There is no separate Xray procd service and no separate UCI file. Listeners: TPROXY on `br-lan`; gRPC `api.listen` — literal `127.0.0.1:<port>` only; `api.services` contains exactly `ObservatoryService` and `RoutingService`; the application creates no own probes and no own health listener.

**Geodata updater ownership (D-42/D-43/D-44/D-48/D-49).** RoscomVPN publishes the `.dat` artifacts; Xray performs download, replacement and reload through native top-level `geodata` configuration generated by Xray Manager (`cron`, `outbound`, `assets`). The initial schedule is `@every 24h` (configurable), URLs are canonical RoscomVPN HTTPS release URLs, asset paths are VPN Manager-owned `/usr/share/xray/ovpnmngr_<kind>_<stable-dataset-id>.dat` files (RoscomVPN: `ovpnmngr_geoip_roscomvpn.dat` / `ovpnmngr_geosite_roscomvpn.dat`; registry `/etc/vpnmanager/geodata.json`; foreign `/usr/share/xray/geoip.dat` and `/usr/share/xray/geosite.dat` are never adopted or deleted; Task 256-R1), and `outbound` is the existing `direct` outbound. Xray Manager configures those values and exposes only observable status (file presence/size/mtime, free-space/storage observation, scheduled value, sanitized error evidence); it does not download, convert, schedule separately or claim update success. Native updater limitations (no checksum/signature, sequential non-atomic pair, no fsync, no total download deadline, no free-space preflight, no status API, no startup run/catch-up, missing initial files fatal) are documented known limitations in `analysis/10` §16.11 and report `analysis/194`; owner risk acceptance is pending AX3000T target verification (M-02/D-49); no parallel workaround is introduced. **Bootstrap (D-48, CLOSED for bundling by Task 192; initial provisioning method clarified by Task 265):** exact v26.11.9 cannot download missing initial assets because `app/geodata.New` rejects missing files and cron has no immediate run; bundling the initial `.dat` files is not approved and the package-shipped seed option is eliminated; initial provisioning is explicit user-triggered Download in the shared GeoData Library (Task 253/265) or explicit local import/manual placement, with explicit URL confirmation, shared validation and atomic publication and no automatic download or Apply/restart.

**Security.** Secrets (UUID/keys) never reach logs or the API; file mode 0600; the config contains no extra inbound on `0.0.0.0`; the generated config is verified against the generator version (hash). Hysteria2 generation requires both the `protocol: "hysteria"` outbound (`settings.version: 2`, address, port) and the Hysteria transport (`network: "hysteria"`, `security: "tls"`, `hysteriaSettings.version: 2` with `auth`); the compiler validates this dual-level structure itself because `xray run -test` is not the only safety gate.

**Failure behavior (D-16 as refined by D-22/D-26, and D-23).** A validation error means apply does not start. A process crash does not by itself remove the applied policy: the child `xray` exit is detected by Xray Manager/launcher and reported as `ENGINE_DOWN`; `procd` supervises only `vpnmand`, and the approved `respawn 3600 5 5` is the `vpnmand` process policy, not an Xray restart loop. `vpnmand` survives (D-16), no automatic Xray restart is performed, recovery requires explicit admin action, and `vpnmand` stays available for diagnostics. On unexpected Xray exit the approved DIRECT/blocking behavior from D-22 is applied by Policy Manager: with `direct_on_failure=false` the fail-closed interception policy remains and VPN-intended traffic is blocked (the TPROXY rule plus terminal drop, not a silent removal); with `direct_on_failure=true` Policy Manager applies the explicit, observable DIRECT fallback for VPN-intended traffic while Always DIRECT remains DIRECT. The configured fallback is not an implicit bypass; D-16's no-restart, explicit-recovery and no-silent-removal rules remain. If the DIRECT fallback itself cannot be applied, the previous fail-closed policy stays in force and the failure is reported; no success is claimed. A Policy Manager or transaction/rollback failure is a different failure and never follows `direct_on_failure` (D-23). The failure cause (exit code, Xray log, PID/termination time where available) remains available for diagnostics. Bounded automatic recovery through existing ProcessManager/procd is a future TODO, not implemented.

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

**Status.** Implemented and host-tested on 2026-12-21 under owner decisions D-17…D-21 (`analysis/14` §1.8), target-verified on AX3000T within the scope of `analysis/180`, and accepted by the owner on 2026-12-21 (`analysis/14` §1.9); residual verification risks are retained. Temporary DIRECT is removed completely by D-21. This section is normative for the implementation.

### 7.1 Responsibility and boundaries

Device Manager owns:
- device identity by normalized MAC address;
- persistent device records in `/etc/vpnmanager/devices.json` (logical owner; Storage is the sole physical writer);
- persistent user label and permanent mode (`follow` or `always_direct`);
- read-only discovery aggregation and the presence/uncertainty view exposed to the API;
- the device list, offline retention and explicit offline deletion behaviour;
- desired device state passed to Policy Manager.

Device Manager does **not** own or change nftables, firewall configuration, fwmark, `ip rule`, routing tables, DNS, Xray configuration, server selection, profile definitions, subscriptions, system network configuration or UCI. It never invokes firewall, routing or DNS commands and never writes system files. Policy Manager remains the sole owner of project networking resources.

There are exactly two permanent modes: `follow` (Follow routing) and `always_direct` (Always DIRECT). There is no device-level profile assignment. Device groups, group IDs, membership, group routing, group UI/API and bulk operations do not exist in v1 or Phase 5. Neither automatic nor manual MAC merging exists: a different MAC is a new device record. Rename changes only the label. Temporary DIRECT is **removed completely from v1 and Phase 5** (D-21): no field, state, API, UI, timer, hotplug handler, marker, audit or test exists or is reserved.

**Inputs.** Read-only discovery sources (§7.3), persisted records, authenticated API calls and Storage reads.
**Outputs.** Device list snapshot (§7.5), desired device state for Policy Manager (§7.7), persistent `devices.json` changes through Storage, and settings audit records.

### 7.2 Identity and validation

- The canonical device ID is the MAC address written as six lowercase hexadecimal octet pairs separated by colons: `aa:bb:cc:dd:ee:ff`.
- Accepted API input: six hex octets separated by `:` or `-`, case-insensitive. Input is trimmed of surrounding ASCII whitespace and normalized to the canonical form. Any other syntax is rejected with `VM_ERR_INVALID_ARGUMENT`; no partial normalization is attempted.
- Rejected addresses: zero `00:00:00:00:00:00`, broadcast `ff:ff:ff:ff:ff:ff`, any multicast address (least significant bit of the first octet is 1) and any address with a non-unicast bit pattern.
- Locally administered unicast addresses (bit `0x02` of the first octet set) are **accepted**. MAC randomisation is normal client behaviour. A new locally administered MAC creates a new record; it is never merged with another record.
- Duplicate observations of one canonical MAC from multiple sources merge into one device record. Duplicate records with the same canonical MAC do not exist. A DHCP hostname or IP change for the same MAC updates dynamic display data only and never creates a new record.
- MAC is the only identity. Label, hostname, IP, discovery source and discovery time are attributes, not identity.
- Label validation: UTF-8 string; leading/trailing ASCII whitespace is trimmed; maximum 64 bytes; control characters U+0000–U+001F and U+007F are rejected with `VM_ERR_VALIDATION`. An empty string clears the label. The label is data only and is never interpreted as a path, command or markup.

### 7.3 Discovery sources (OpenWrt 25.12.6)

All source access is read-only and bounded. No source call uses a shell. Each source query has a 2 s timeout; sources are queried concurrently; each output/file is read with a fixed size cap (256 KiB for the lease file and command output). A failed source does not abort the other sources. Concurrent `list` requests coalesce onto one in-flight refresh; no background refresh or polling loop exists.

| Source | Exact access on OpenWrt 25.12.6 | Status and evidence rules |
|---|---|---|
| `dhcp_leases` | Read-only regular-file read of `/tmp/dhcp.leases` written by dnsmasq; format: `<expiry> <mac> <ip> <hostname> <client-id>`. Refuse symlinks and non-regular files. Malformed lines are skipped. Missing, unreadable or invalid path/symlink → `unavailable`; readable file with no valid lease lines → `ok` empty. | Provides IP and hostname hints (ignore `*` and empty) and lease expiry metadata; never proves current online presence and is never used to make a device deletable. Lease entry is a hint only. Temporary DIRECT and its clock-trust mechanism are removed by D-21; all lease entries are handled in the same hint class and expiry is not used for presence or priority (no clock-trust state exists). |
| `neighbors` | Read-only `ip neigh show` through `/sbin/ip` from `iproute2` (`ip-full 6.18.0` in the target inventory), with no shell; equivalent direct read-only netlink `RTM_GETNEIGH` is allowed if it produces the same result. Restrict to LAN interfaces (§7.3.1). | Parses `lladdr <mac>` and state. `REACHABLE` = fresh positive. `DELAY`, `PROBE` = hint only. `STALE`, `PERMANENT`, `NOARP` = stale hint only. `FAILED`, `INCOMPLETE` = no positive and no online evidence. Entries without `lladdr` are ignored. Missing tool, non-zero exit, timeout or malformed output → `unavailable`; empty successful output → `ok` empty. |
| `wifi` | Read-only ubus calls through the existing pure-Go ubus client mechanism: `hostapd.<iface>.get_clients` for each hostapd AP object, supplemented by `iwinfo.devices`/`iwinfo.assoclist` from `rpcd-mod-iwinfo` when present. No CLI `iwinfo`, no shell. Restrict to AP interfaces. | `hostapd.<iface>.get_clients`: clients keyed by MAC; fresh positive only when `assoc=true` and `authorized` is absent or `true`; `assoc=true` with `authorized=false` is a hint only. `iwinfo.assoclist` non-empty valid MAC is fresh positive unless hostapd reports that same MAC as not authorized. If any enumerated AP interface has both its hostapd `get_clients` and `iwinfo.assoclist` calls fail, or no interface can be enumerated and `iwinfo.devices` fails → `unavailable`, so clients of a failed AP are never classified offline from another AP's successful result; if enumeration succeeds with no AP interface or no clients → `ok` empty. |
| `bridge_fdb` | Optional read-only `/sbin/bridge fdb show` from package `ip-bridge`, if `/sbin/bridge` exists; no shell. If the tool is absent → `not_installed`; if present but execution fails/times out → `unavailable`. Invalid/multicast/malformed FDB rows are discarded as invalid observations, not treated as a source failure. Restrict to the LAN bridge (§7.3.1). | Accept only valid unicast MAC entries marked `dynamic` and `master br-lan`, excluding `self`, `local`, `permanent`, `static`, `router` and multicast entries. A dynamic FDB entry can remain until the Linux bridge ageing timeout (kernel-dependent; no fixed Phase 5 freshness interval is invented). It is **supporting/recent-activity evidence only, never fresh positive presence**, and cannot make a device online. `not_installed` is a capability gap, not a failed source. |

#### 7.3.1 LAN scope

Only LAN client observations are device records. The LAN scope is the bridge `br-lan` and its bridge ports on the AX3000T default OpenWrt configuration: read `/sys/class/net/br-lan/brif` (read-only) for its port names; neighbour entries on those interfaces and the bridge, dynamic FDB entries with `master br-lan`, and AP wireless associations are in scope. Router WAN neighbours, router-owned interface MACs, multicast/broadcast entries and `self` bridge entries are excluded. If `br-lan` is absent, only successful Wi-Fi AP associations and leases that match an accepted MAC are used; bridge/neighbour LAN observations are then treated as unavailable (`lan_scope_unavailable`), which degrades discovery but does not produce offline classifications. The exact target bridge/interface names are a target verification item, not an assumption of the spec.

### 7.4 Deterministic classification algorithm

Definitions:
- **source unavailable**: the source could not be queried or parsed (status `unavailable`); it is not an empty result and contributes no evidence, positive or negative.
- **source successfully returned no matching device**: source status `ok` and the source returned valid data with no fresh observation for the MAC.
- **fresh positive observation**: a current observation proving presence: Wi-Fi associated/authorized client or neighbour with state `REACHABLE`. It establishes online status.
- **stale/supporting observation / hint**: DHCP lease, non-`REACHABLE` neighbour state, unauthorized hostapd client, dynamic bridge-FDB entry (recent activity within kernel ageing, not current-presence proof), or any metadata hint. It can create/populate a record and its dynamic metadata, but it never proves current presence.
- **online**: at least one fresh positive observation exists in the current refresh.
- **offline**: no fresh positive observation exists, no source is `unavailable`, and all installed sources were queried successfully (`ok` or `not_installed`).
- **unknown (insufficient information)**: no fresh positive observation exists and at least one source is `unavailable` (or LAN scope is unavailable). This is not offline.

Algorithm (all steps deterministic, independent of map or filesystem order):
1. Query all sources concurrently for one snapshot. Normalize MACs and discard invalid, multicast, zero, broadcast, out-of-scope and duplicate observations from the same source.
2. Candidate set = persisted records ∪ valid MACs in observations from sources with status `ok` (including hints). A candidate MAC with a valid observation and no persisted record is registered as a new record with default `label=""`, `mode="follow"`, subject to the device limit. Registration is one Storage write per refresh containing all new records, not one write per device.
3. For each candidate MAC:
   - if any source has a fresh positive observation for the MAC → `presence = online`;
   - else if any source is `unavailable` (including `lan_scope_unavailable`) → `presence = unknown`;
   - else → `presence = offline`.
4. Resolve IP deterministically: priority 1 — IP from a fresh positive `neighbors` `REACHABLE` entry; priority 2 — IP from a DHCP lease hint (all leases are in one hint class; expiry and clock trust are not used); priority 3 — IP from a non-fresh neighbour entry. Within one priority choose the numerically lowest IPv4 address; ties are broken by the canonical IP string. Never select an IP from a non-LAN interface.
5. Resolve hostname deterministically from the selected DHCP lease for the MAC; ignore `*` and empty values; maximum 253 bytes and no control characters. Hostname is dynamic and is not persisted.
6. `display_name` = non-empty stored `label`, else current DHCP `hostname`, else canonical MAC.
7. Do not persist dynamic metadata. There is no temporary overlay evaluation.
8. The API section is `online` when `presence=online`; `presence=offline` and `presence=unknown` are placed in the `offline` section with the distinction preserved in `presence`. `deletable` is true only for `presence=offline`.

A source failure never transitions a device to offline: if any source is `unavailable`, a device without fresh positive evidence is `unknown`, and all persisted records stay present. A successful empty source result is not a failure and is not shown as a failure. A DHCP lease alone or a stale neighbour entry alone produces `offline` (when all sources are healthy) or `unknown` (when discovery is degraded), never `online`.

### 7.5 List ordering and API view

The API (`analysis/12` §3.6) returns one `items[]` array in deterministic order, a `discovery` summary and session `permissions` (`control`, `admin`) used only to decide which controls to render. Online items come before offline-section items; within the online section sort by `display_name` case-insensitively ascending, then canonical MAC ascending; within the offline section confirmed `offline` items come before `unknown` items, then the same name/MAC order. The UI renders Online first and Offline second, with `unknown` items clearly labelled inside Offline. Each item contains: `mac`, `label`, `display_name`, `hostname` (or null), `ip` (or null), permanent `mode`, `presence`, `section`, `deletable`. The `discovery` block contains overall state (`complete`, `limited` when only an optional source is `not_installed`, or `degraded` when any source is `unavailable`), `max_devices`, per-source statuses with a sanitized reason code (never raw stderr), and the limit flag/error. An unavailable source never makes the page unusable and never produces a silent verified-empty list.

### 7.6 Temporary DIRECT — removed (D-21)

Temporary DIRECT is removed completely from v1 and Phase 5 by owner decision D-21 (2026-12-21). No `temp_direct` or `expires_at` field, temporary mode state, activation/cancellation API, UI control, timer, NTP hotplug handler, runtime marker/boot ID, related audit, dormant code or reserved method exists. The existing `waitForSignals()` SIGHUP handling is logged and ignored and is not used as a wake-up or reload path; signal handling is unchanged.

### 7.7 Desired state to Policy Manager

```go
type Mode string // "follow" | "always_direct"

type Assignment struct {
    MAC  string // canonical ID
    Mode Mode   // persistent permanent mode
}

type DeviceManager interface {
    List(ctx context.Context) (ListResult, error)
    Rename(ctx context.Context, mac, label string, meta Meta) (Item, error)
    SetMode(ctx context.Context, mac, mode string, meta Meta) (Item, error)
    Delete(ctx context.Context, mac string, meta Meta) error // offline records only
    Resolve(ctx context.Context) ([]Assignment, error)
}
```

`Resolve` returns every persisted device in deterministic MAC order with its permanent mode (`always_direct` takes priority in Policy Manager's future rule order). It performs no discovery writes and makes no network changes. Policy Manager must call `Resolve` when compiling or reconciling project policy and after a device change. Task M-05: when a policy is active, the API orchestration layer invokes `Coordinator.Reapply` synchronously after a successful `set_mode`; the new policy is verified before success is returned, and on policy failure the previous applied policy remains in effect and the previous device mode is restored through Device Manager. An idempotent no-op `set_mode` does not trigger an apply. The same reconciliation applies after a successful UDP allowlist/settings policy change; previous settings are restored if policy reapply fails. Device mode and UDP-policy reconciliations do not restart Xray; a routing-policy/profile Apply performs the approved controlled full Xray restart through the existing transaction lifecycle (revised D-56, Task 262), and no hot Xray rule reload is implemented. It must not read `devices.json` or retain a removed device's policy. If `Resolve` fails (Storage error, unreadable/migration-failed file), Policy Manager must treat desired device state as unavailable and must not reconcile as if the device set were empty. Device Manager never edits nftables/fwmark/ip rule/routes/DNS; Policy Manager reconciles its own device objects and removes stale enforcement for a MAC deleted from the desired set. Phase 5 does not add an event history or an online/offline event stream; the desired-state contract is the persisted assignment set returned by `Resolve`. Task M-05-Correction (C-01): policy-dependent `set_mode` and offline `delete` also reconcile the active policy from the actual persisted assignment set after success or ambiguous persistence errors; deletion never restores a deleted record and a failed deletion reconciliation is exposed as mismatch/recovery-required. Readback failure or a stale rollback attempt must not overwrite newer device state.

### 7.8 Persistence contract

Storage is the sole writer. `/etc/vpnmanager/devices.json` uses the schema and migration rules in `analysis/13` §4.4/§9. Only persistent changes write the file: new record registration (batched once per refresh), rename, permanent mode change and offline deletion. Dynamic presence, IP, hostname, per-source observations and errors are never written. A refresh that changes only dynamic values performs no Storage write. No `last_seen` or `first_seen` is stored: neither is required by an approved UI or policy function, and omitting them avoids periodic flash writes. Limits: 256 device records. When a new MAC would exceed the limit, it is not registered, existing records are untouched and the list reports an explicit `limit_reached` warning plus error code `VM_ERR_DEVICE_LIMIT` in `discovery`; no record is deleted automatically and the page remains usable. Offline records are retained indefinitely; there is no automatic cleanup, TTL, cleanup candidate or tombstone.

### 7.9 Events, errors, audit and failure behaviour

- **Events.** No new event journal or online/offline event stream; the persisted desired-state set is read through `Resolve`.
- **Errors.** Invalid syntax/arguments → `VM_ERR_INVALID_ARGUMENT`; invalid label → `VM_ERR_VALIDATION`; unknown MAC → `VM_ERR_NOT_FOUND`; delete of online or unknown device → `VM_ERR_CONFLICT`; Storage failure → `VM_ERR_STORAGE`; device-limit rejection returns `VM_ERR_DEVICE_LIMIT` (explicit in `discovery.limit_reached`/`limit_error` for list; registration beyond the limit is refused without deleting records). The API error table in `analysis/12` §1 includes `VM_ERR_DEVICE_LIMIT`; `VM_ERR_CLOCK_UNTRUSTED` is removed with Temporary DIRECT.
- **Audit.** Existing settings audit only; no separate history. Rename, permanent mode change and offline deletion create audit entries with the verified SID actor (`source` is `luci` for an authenticated session or `api` otherwise; actor is resolved through the existing session authorizer and falls back to a redacted SID). Entries contain device MAC/ID and old/new setting values only — no IP, hostname, source stdout, secrets or dynamic discovery data. Undo is not introduced for device deletion beyond the existing audit model rules.
- **Source unavailable.** Remaining sources are used; discovery is `degraded` with per-source sanitized reason; devices without fresh positive evidence become `unknown`, not offline and not deleted; the list remains available with a user-facing warning. No write storm occurs.
- **Storage or migration failure.** Device Manager returns `VM_ERR_STORAGE` from list/mutations/Resolve, retains the original file on a failure before publication and never presents an empty list as valid. Storage replaces one file at a time and provides no cross-file transaction; Device Manager reads every `WriteAtomicOutcome` and never reports a published file as unchanged. A directory-sync failure after rename (published, durability unconfirmed) is reported as published with unconfirmed durability in `VM_ERR_STORAGE`: for list registration the new records are already visible; for a mutation the device change is audited when possible and the error still reports the unconfirmed durability. A rename/mode/delete writes the device file and then the settings audit. If the audit write is not published, Device Manager restores the previous device bytes: on confirmed restore it returns `VM_ERR_STORAGE` stating that the previous settings were restored; on a restore that is published without confirmed durability it states that the previous settings were restored without confirmed durability; on a restore that is not published it states that the device change remains stored and could not be rolled back. Rollback failures and published-unconfirmed audit writes are logged with sanitized MAC/field fields. If the audit write itself is published without confirmed durability, the device change is kept so the visible audit entry and device file describe the same state, and `VM_ERR_STORAGE` reports unconfirmed durability. No claim of atomicity across `devices.json` and `audit.jsonl` is made. Migration failure follows §13 §9 (backup, no destructive replacement): a backup that is not confirmed durable stops migration without replacing the original; a migration published without confirmed durability returns `VM_ERR_STORAGE` and the v2 file is visible on the next start. Policy Manager must not withdraw or invent policy when desired state is unavailable.
- **No policy side effects.** Even on device source failure, Storage failure or deletion, Device Manager does not edit firewall, nftables, fwmark, ip rule, routes or DNS. Policy Manager reconciles from desired state and its own transaction/recovery rules.

### 7.10 Acceptance criteria

1. Device identity is the canonical MAC; IP/hostname changes and rename never change the ID or create a duplicate record; locally administered unicast MACs are accepted and new MACs create new records; no merge or group/profile-assignment capability exists (scenarios 162–178).
2. Only `follow` and `always_direct` are accepted; `always_direct` outranks profile DIRECT/PROXY rules, UDP allowlist and VPN balancer; traffic is not blocked and DNS stays standard OpenWrt; Device Manager modifies no network resource (scenarios 179–184).
3. Discovery distinguishes source-unavailable, successful-empty, stale hint, fresh positive, online, offline and unknown; DHCP lease alone and stale neighbour alone never prove online; one source failure cannot mass-transition devices to offline; duplicate observations merge; conflicting IP/hostname resolves deterministically; source outages produce no unjustified desired-state change (scenarios 162–175).
4. Temporary DIRECT is completely absent from implementation, API, ACL, UI, persistent model and tests; no dormant code, timer, hotplug handler or reserved method exists (D-21; scenarios 185–199 are historical/superseded).
5. Offline records are retained indefinitely; online appears before offline; no automatic cleanup/tombstone; deletion only for confirmed-offline records, requires admin rights and removes the entire device-owned record; rediscovery creates default settings (scenarios 200–207).
6. Refresh and repeated list requests do not rewrite persistent data when only dynamic values change; new-record registration is batched; limit overflow is explicit and never deletes existing records (scenarios 208–212).
7. Read-only users cannot mutate; unauthorized deletion is rejected; invalid requests cause no partial persistent change; audit entries identify the SID actor and contain no dynamic discovery data or secrets (scenarios 213–219).
8. Device Manager and Policy Manager ownership is unambiguous: only desired device state crosses the boundary; Policy Manager reconciles stale policy after deletion; Device Manager owns no nftables/firewall/fwmark/ip rule/routing/DNS changes (scenarios 179–184, 200–207).

**Verification map.** Phase 5 host tests were executed on 2026-12-21 (reports `analysis/177` and `analysis/178`); target verification was executed on AX3000T within the scope of `analysis/180`, and Phase 5 was accepted by the owner with retained residual verification risks (`analysis/14` §1.9). Unexecuted scenarios remain unexecuted in `analysis/23` §9 and are not reclassified as PASS. Source-verified platform behaviour is recorded in `analysis/175`.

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

**Responsibility and boundaries.** Storing normalized profiles, validating them, compiling rules in a deterministic order, the Restricted flag and Pending reconnect. It does not generate the Xray config directly — it hands the compiled result to Xray Manager. Phase 6 target model (D-39; `analysis/13` §4.6): modes Global Proxy, Global Direct and Selective; explicit ordered rules with ID, conditions and action DIRECT/PROXY/BLOCK; AND across condition types, OR within values, first match, explicit deterministic default; legacy v1 `route_order`/`global_proxy`/`lists` migrate deterministically. No nested AND/OR, NOT, scripts, keyword/regexp, process/device-identity matching or second runtime engine. HAPP import (D-40) translates approved fields with provenance/report and never persists raw HAPP JSON; DNS/FakeDNS/UseChunkFiles are not Phase 6 features; Mihomo/sing-box are permanently excluded (D-41).

**Inputs.** Provider/user normalized profile (Phase 6 schema; legacy v1 migrates), HAPP import document, priorities, assignments, subscription type.
**Outputs.** Compiled rule set, profile state, import report, event.

**Public methods.**
```go
type Profiles interface {
    Save(ctx, Profile) error
    Assign(ctx, serverID, profileID string) error
    Compile(ctx, Profile) (Ruleset, error)
    SetPending(ctx, profileID string) error
    List(ctx) ([]Profile, error)
    PreviewHAPP(ctx, raw []byte) (Profile, ImportReport, error) // non-mutating; no raw JSON persisted
}
```
Events: `profile.saved`, `profile.compiled`, `profile.pending`, `profile.invalid`, `profile.imported`.

**Validation and compilation.** Reject unknown condition/action/mode, malformed domain/IP/CIDR/port, unknown/missing GeoIP/GeoSite category, unsupported imported field, ambiguous/duplicate rule, conflicting order, missing or invalid outbound/balancer selector, missing explicit default/catch-all and accidental DIRECT path. Generated config is compiled deterministically and validated by pinned Xray before activation. BLOCK maps only to the `blackhole` outbound and never to DIRECT; Always DIRECT/L1/L2 remain Policy Manager priorities.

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

**Task 266 preview boundary.** The Profile Manager supplies normalized-profile
parsing/validation and compiled rules; the Xray Manager supplies the generated
configuration compiler, pinned binary version identity check and non-activating
`xray run -test` validation. A preview for unsaved Builder contents uses the
same compiler inputs and server scoping as Apply for equivalent inputs, but
never persists the profile, stages a candidate, starts a transaction, starts or
stops Xray, or mutates Policy Manager state. See `analysis/266-routing-profile-builder-xray-preview-report.md`.

---

## 10. Server availability and selection — native strategies and manual override boundary (D-34/D-46/D-47)

**Status: no separate Failover Manager, own probes, timers or selection controller.** Xray Observatory is the only probe source with approved settings: `probeInterval: 300s`, source-fixed 5 s timeout, `enableConcurrency: true`. Raw observation keeps Xray's exact semantics (`app/observatory/observer.go` v26.11.9): each cycle probes all selected outbounds (concurrently with `enableConcurrency: true`), records each result as it completes (`last_try_time` = completion time; success sets `Alive=true`, `Delay`, `last_seen_time`; failure sets `Alive=false`, `Delay=99999999`), then sleeps the configured probe interval before the next cycle; `last_try_time`/`last_seen_time` are observation timestamps, not a guaranteed fixed start-to-start schedule. A single failed observation makes an outbound unavailable to a native strategy that consults Observatory; a single successful observation makes it available again. No two-consecutive-failure or three-success threshold and no derived availability counters are implemented (D-46/D-51).

**Verified native source (Xray v26.11.9, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`).** Native balancers support `random`, `roundRobin`, `leastPing`, `leastLoad`; `fallbackTag` is an unconditional last resort when the override is empty and the strategy yields no target; selector matching is lexicographic tag prefix. `random`/`roundRobin` consult Observatory only when `fallbackTag` is configured (unobserved candidates are treated as alive; `random` uses a random roll, `roundRobin` a cycling index) and choose per outbound/connection decision — no persistent active server is promised. `leastPing`/`leastLoad` select among observed alive candidates with their documented delay/load rules. No native strategy implements multi-failure thresholds, manual preferred failover/return, sticky replacement or automatic no-return memory. `OverrideBalancerTarget` sets the balancer override without validating membership/outbound existence/liveness, wins over strategy/liveness/fallbackTag, and accepts an empty target as the de-facto clear; no dedicated clear RPC exists. Override state is runtime-only and lost on Xray restart. `GetBalancerInfo` returns override and principle target (strategy-dependent; no liveness/timestamps). `AddRule`/`RemoveRule` can mutate runtime rules/balancers and remain unapproved. `api.services` registration exposes all routing-service methods to any local process reaching loopback; loopback is not process authorization.

**Approved RoutingService boundary (D-34/D-38/D-47; P6-01 closed; not implemented).** VPN Manager uses only `GetBalancerInfo` and `OverrideBalancerTarget`; no `AddRule`/`RemoveRule`, no new daemon, no own probe and no new dependency. Listener/service generation is literal `127.0.0.1:<port>` with `ObservatoryService` and `RoutingService`; all other listeners/services are rejected. The full local-process exposure is accepted and documented in `analysis/10` §16.9 and report `analysis/194`.

**S-3 candidate boundary for selection and auto-update (Task 220).** User-editable `strategy`, `selection_mode`/`manual_server_id` preference and `subscription.autoupdate` settings are edited in the persistent candidate through the shared `config.CandidateStore`; subscription update/remove reconciles a stale candidate manual preference and `SetAutoUpdate` writes no crontab entry. Runtime selection/activation and the crontab schedule read the confirmed `settings.json`, so these edits become active only after the future approved Commit path and an explicit activation/startup. `Enable`/`Disable` remains a separate approved runtime-only intent control and does not apply the candidate.

**Automatic mode (D-46).** Automatic mode belongs entirely to native Xray Balancer/strategy and Observatory semantics. No persistent preference is created; the manager creates no override/controller for automatic selection; `random`/`roundRobin` may spread new connections across candidates; `leastPing`/`leastLoad` follow observed alive/delay candidates; `fallbackTag` applies only when override is empty and strategy returns no target. No replacement/no-return/continuous-movement promise beyond exact native behavior is made. Cold-start limitations stay as recorded in `analysis/18`.

**Manual mode (D-47; CLOSED by Task 192, owner-approved Option B; Option A superseded/not selected).** Source-confirmed behavior with the approved APIs: user-selected `P` is stored as a persistent preference; an explicit/approved action sets runtime override `P` and confirms via `GetBalancerInfo`; returning to automatic mode clears the override with `OverrideBalancerTarget(target="")` and confirms; deletion/removal of `P` clears preference/override; Xray restart loses the override; changes affect new connections only. The Task 187 lifecycle (temporary backup `B`, return after three consecutive successful five-minute checks, automatic override cleanup when `P`/`B` becomes unavailable) is superseded: it requires a manager-side controller/thresholds forbidden by D-46 and liveness data not exposed by `GetBalancerInfo`. **CLOSED (Task 192, owner-approved Option B):** manual mode is a runtime override set and cleared by explicit user action and cleaned on server removal, subscription change, config apply and Xray restart, with the documented limitation that an unavailable forced target can bypass `fallbackTag` until cleared. Automatic backup/return and a guaranteed no-unavailable-override transition are not provided in v1 and move to the post-v1 TODO list. The UI must show preference, confirmed runtime override and derived fallback separately; actual per-connection outbound is not reported by Xray.

**What remains with the application:**
1. Generation of Observatory, balancer, sniffing and TPROXY inbound configuration, including explicit routing catch-all and approved API services.
2. Publication of raw Observatory observations and honest observability states; no derived threshold view.
3. Manual preference persistence, explicit override set/clear and deletion cleanup within D-47 (Option B); automatic backup/return is not provided in v1.
4. Classification of `WAN_DOWN` separately from server unavailability; WAN_DOWN has priority over VPN fallback.
5. Applying `fallbackTag`/Policy Manager fallback per `direct_on_failure`; `fallbackTag` is not a health threshold or priority mechanism.
6. Server/subscription deletion and no-server cleanup (D-37); no dangling target, no unnecessary restart.

**Criteria:** no own probe, timer, health manager or selection controller; automatic selection matches exact native strategy behavior; a single failed observation is sufficient for native strategies that consult Observatory; `random`/`roundRobin` are not described as one persistent server; manual mode is limited to source-confirmed RPC/observable behavior (D-47 Option B, Task 192); UI distinguishes raw Observatory state, engine state and policy state.

## 11. Staged Apply and rollback (Transaction Manager)

**Phase boundary (owner Option 1, Task 165, 2026-12-19; implemented in Task 223, 2026-12-29).** This contract belongs to the Phase 6 Transaction Manager. Task 223 replaces the production stub with `internal/txn.Manager` and integrates the full P0–P8 workflow; Apply is no longer refused with `VM_ERR_UNSUPPORTED` or `P6_BROWSER_CANARY_REQUIRED`. Stop/Start is still not a substitute for D-06.

**Task 223 implementation contract (S-1/S-2 revised, 2026-12-29).** P0 verifies binaries/inputs, storage availability/writeability, revision and candidate consistency, mark/table ownership, policy preconditions, operation exclusivity/idempotency and validity of previous confirmed state. P1 builds and validates the candidate artifact through Engine/Xray Manager and cleans temporary artifacts. P2 follows S-1: initial activation with no running managed Xray returns `SKIPPED / NO_RUNNING_MANAGED_XRAY`; a suitable already-running managed Xray uses the existing Observatory; PASS/FAIL/SKIPPED are distinct and P2 SKIPPED does not waive P6. P3 stages policy only through Policy Manager. P4 starts/verifies managed Xray only through Xray Manager with bounded readiness. P5 applies the staged policy generation only through Policy Manager with readiness gating and authoritative verification. P6 verifies local readiness only and returns `READY_LOCAL` bound to operation, candidate revision/config hash and applied policy generation; it checks the active Xray config identity, managed process/readiness, TCP and UDP TPROXY sockets owned by the managed Xray, `IP_TRANSPARENT == 1` on both sockets, applied policy generation/projection/invariants and absence of unknown/stale/failed/contradictory state, and revalidates before Commit. P6 never sends external VPN test traffic and never claims VPN connectivity/egress; UI and API state that `READY_LOCAL` is local-only. P7 commits through the S-4 protocol: durable snapshot `last-good/<id>.json` first, then `settings.json`, then v2 `settings.confirmed.json` as the single marker commit point, with exact previous files backed up for rollback/recovery; a marker never points to a missing, partial, corrupt or mismatched snapshot. P8 rolls back side effects on failures, preserves fail-closed policy, reports original and rollback errors separately and enters explicit degraded state on failed restoration. Startup recovery validates the journal/snapshot and reconciles actual Policy/Xray state; S-5 allows at most one automatic recovery attempt per daemon start, no loop, management plane available, explicit `Recover` or new daemon start for retry. Xray Manager remains sole Xray process/listener owner; Policy Manager remains sole policy owner; Core remains sole operation-serialization owner; storage owns durable writes.

**Task 224 audit corrections (M-01–M-04, 2026-12-29; no S-1–S-5 decision change).** Runtime Intent is resolved from the authoritative confirmed `settings.json`, never from candidate data and never forced to enabled by Apply; P0 preserves confirmed Intent, refuses disabled-Intent Apply with `VM_ERR_INVALID_STATE` before journal/Xray/policy side effects, and Commit/rollback/recovery preserve it. P0 acquires the Policy Coordinator transaction lease atomically with previous-policy capture before the journal write; the lease covers capture through Commit/Rollback and excludes device, UDP, Enable, Disable, Reapply and Recover mutations through the same coordinator boundary (no separate API-only policy mutex). Recovery derives Intent from restored authoritative `settings.json`, verifies the persisted Xray artifact hash against the snapshot, derives device policy through Device Manager `Resolve` plus confirmed UDP allowlist, and compares the actual Policy Manager applied generation/projection; unknown/mismatch fails closed. Any unresolved automatic recovery failure returns an error from `Manager.Start` and `Core.RecoveryFail` closes the VPN startup gate even with `intent=enabled`; Core stays DEGRADED/not ready and cannot be overwritten by generic degradation or intent publication, while ubus/LuCI diagnostics remain available and journal/attempt/reason are preserved. Explicit admin `vpnmanager.config.recover` performs `Recover` → `RetryStart` (if Core not ready) → `ReconcileRuntime`; S-5 still allows only one automatic attempt per daemon start and no retry loop.

**Task 224 corrective continuation (M-03, 2026-12-29; no owner decision change).** Startup readiness publication is part of the controlled Core lifecycle: Core invokes each component's optional `StartupFinalizer` (`FinalizeStartup`, implemented by Transaction Manager as `ReconcileRuntime`) after all components start and before publishing readiness. Final reconciliation failure after component startup preserves component ownership and the active protective/Capture policy (no Stop/cleanup that could remove policy or expose DIRECT), records `recovery_failed` in the journal, withdraws readiness, publishes DEGRADED via `RecoveryFail`, keeps ubus/API diagnostics available and leaves `RetryStart` available. Explicit `RetryStart` after such a failure retries only startup finalization against the already-started component set; it does not start any component again, does not clear ownership and publishes readiness only after finalization succeeds. S-5 remains unchanged: no automatic retry loop, one automatic attempt per daemon start, further attempts only by explicit admin Recover or a new daemon start. The daemon performs no separate post-Start reconciliation call; a second reconciliation attempt cannot occur implicitly. Pre-start recovery failures keep the existing behavior (no components started, `RetryStart` resumes startup after explicit recovery). **M-07-R1 corrective continuation (2026-12-29, no owner decision change):** Core lifecycle admission is atomic; `Start`/`RetryStart` cannot enter or cancel an active `Stop`, and `Stop` owns the shutdown gate through component cleanup and terminal publication. Concurrent `Stop` calls wait for the active Stop instead of duplicating cleanup. Cleanup failure or timeout retains component ownership and the shutdown gate as incomplete; `Start`/`RetryStart` are refused and a later `Stop` retries cleanup. Startup/finalization/state publications are guarded by lifecycle ownership and serialized so stale work cannot publish READY or overwrite a terminal shutdown state. Evidence is in `analysis/233` Section 20. **M-07-R2/R3 corrective continuation (2026-12-29, no owner decision change):** a delayed component Start that completes after shutdown displacement is recorded as owned but cannot initiate subsequent components; RetryStart publication is cancellation-aware and lifecycle-authoritative, so a canceled or displaced RetryStart cannot leave READY or overwrite degraded/recovery-required state, while the established canceled-context diagnostic startup contract remains unchanged. Evidence is in `analysis/233` Section 21.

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
    ReconcileRuntime(ctx) error
}
```
Events: `tx.started`, `tx.phase`, `tx.committed`, `tx.rolled_back`, `tx.recovered`.

**States and errors.** `preparing`, `validating`, `staging`, `starting`, `applying`, `trial`, `committed`, `rolling_back`, `rolled_back`, `failed`. Errors: `VM_ERR_BUSY`, `VM_ERR_PREFLIGHT`, `VM_ERR_TRIAL`, `VM_ERR_ROLLBACK_FAILED`.

**Interaction.** Xray Manager, Policy Manager, Storage, audit; called by Core only.

**Ownership.** The transaction journal and last-good snapshot (logical owner); Storage performs the physical writes; the network lock for the duration of the transaction.

**Security.** The initiator and reason are recorded; rollback requires no secrets; recovery performs no user input.

**Failure behavior (D-23, superseding the old remove-interception/DIRECT wording).** A failure of any phase triggers rollback to the last successfully applied policy/config. If no previously working policy exists, VPN remains inactive and is not reported protected or active; a failed apply is never reported successful. If restoring the previous policy fails, the system enters `DEGRADED/POLICY_EMERGENCY`, reports a critical policy error and must not silently remove interception or transition VPN-intended traffic to DIRECT. `direct_on_failure` does not authorize DIRECT fallback for a transaction or Policy Manager failure, and `EMERGENCY_DIRECT` is not set by such failure. Recovery is explicit, observable and consistent with the last verifiably applied network state; the failed rollback cause is recorded in the journal and diagnostics. A reboot in the middle of a transaction discards the unfinished transaction and runs recovery before `ACTIVE` can be published.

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

**Screens (minimum, exactly six tabs).** Overview; Subscriptions & Servers; Devices; Routing; Diagnostics; System (including intent). The Devices page is part of VPN Manager, not an Xray panel; its Device Manager behaviour is defined in §13.1. DNS settings and diagnostics are added after Phase 7; their placement is determined during Phase 8 UX integration, and a dedicated top-level DNS tab is not mandatory.

**Task 266 Builder generated-Xray-config Preview.** The Routing Profile
Builder provides a clearly named **Preview Xray configuration** action, distinct
from HAPP/provider JSON import preview. It previews the current unsaved Builder
contents through `vpnmanager.profiles.preview` without saving and without
calling Apply. It displays the redacted generated Xray configuration and the
actual pinned Xray v26.11.9 validation result; invalid profile/rule, unavailable
GeoData, missing/wrong Xray binary, Xray rejection and internal/API errors are
shown as distinct causes. Builder edits are preserved on failure, and the UI
never implies the previewed configuration is saved, active or applied.

**Public methods and events.** Only through `vpnmanager.*`. The browser holds no push subscription: per **Q-9** it uses adaptive polling of `vpnmanager.status` and `vpnmanager.operation.status` — critical status every 2–5 s, components ~5 s (values to be confirmed on hardware), without parallel duplicate requests, and with a full status request after connectivity is restored. The former resource-monitoring interval (5–10 s) and secondary-statistics interval (30–60 s) are **superseded**: v1 has no resource monitoring and no statistics block. Transient ubus events only refresh the current status and are not history.

**States and errors.** Displays all system states and `DEGRADED` reasons; API errors are human-readable with a code for diagnostics. Prominently and separately: `DISABLED_BY_USER` ("disabled by you", user-requested stop, not a crash), `DEGRADED/POLICY_NOT_APPLIED` (VPN inactive/not protected, failure visible; no false protection claim), `DEGRADED/POLICY_EMERGENCY` (critical policy error; never shown as active or DIRECT fallback), `DEGRADED/ENGINE_DOWN` (Xray failure, distinct from user stop), `FALLBACK_DIRECT`/`FALLBACK_BLOCK`. UI must not claim VPN active merely because Xray runs or protected before policy is successfully applied. Debug/selection UI distinguishes desired policy, applied generation, engine state, raw vs derived server health and fallback. DNS states are introduced by DNS Manager in Phase 7; until Phase 7 there are no DNS states. IPv6 Guard states remain outside v1.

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

### 13.1 Devices page (Phase 5 canonical LuCI behaviour)

This subsection is the canonical LuCI behaviour for the Device Manager page. It uses the existing LuCI design system and compact mobile-VPN UX; it does not redesign other pages. LuCI calls only the `vpnmanager.devices` API and never reads `/tmp/dhcp.leases`, `ip neigh`, bridge FDB, hostapd, `/etc/vpnmanager/devices.json` or system files directly, and never reconstructs routing or discovery rules.

**Page structure.**
- Two sections in fixed order: **Online** first, **Offline** second. Offline contains confirmed `offline` cards first and `unknown` cards after them, with a clear “Status unknown” label and explanation; an `unknown` card is not shown as offline and has no delete control.
- A clear empty state: when no records exist, state that no devices have been discovered yet; when discovery is degraded, do not present the list as a verified empty list.
- A discovery warning area shows sanitized source failures as a useful user message (for example “Some device information is temporarily unavailable; shown status may be incomplete”), not raw command output. `limited` coverage (for example optional bridge FDB tool absent) is shown as a short coverage note. No technical DHCP/neighbour/FDB/hostapd internals are required to use the page.

**Device card.** Show:
- readable `display_name` (user label, else current DHCP hostname, else MAC) with the MAC visible;
- current IP if available and hostname if available; do not show `null` or a fake value;
- permanent mode indicator: `Follow routing` or `Always DIRECT`;
- for Always DIRECT, a clear explanation that the device bypasses VPN routing (does not receive VPN routing behaviour); DNS uses standard OpenWrt DNS behavior before Phase 7 and the approved DIRECT/local DNS path after Phase 7; traffic is not blocked;
- **Rename** action (label field, empty value allowed to clear the label);
- permanent mode selection with exactly `Follow routing` and `Always DIRECT`; before saving a changed mode, the UI shows a confirmation with the D-56 warning (localized Russian text) explaining that policy changes may interrupt established connections because applying a routing profile restarts Xray with the new configuration, that new connections after successful Apply use the new policy, and that the current configuration stays active until the new configuration passes validation; cancelling makes no API call;
- delete control only on a confirmed-offline card (admin ACL permission); no delete control on online or unknown cards. Deletion requires explicit confirmation and explains that all device settings will be lost and re-discovery will create a new default record;
- a short, honest note accessible on the page that MAC randomisation can create several device records; no merge action exists.

**No extra controls.** No device groups, profiles, bulk selection/actions, merge, traffic statistics, manufacturer data, DNS settings, blocking controls, discovery-source raw dump, or per-device policy editor. No unsolicited polling loop is added for this page: load on page open, manual refresh, and refresh after a mutation; existing LuCI status polling is not extended to the device source refresh.

**Errors and permissions.** A failed list returns a clear error state, not an empty device list. Read-only users see the page without mutation controls; control permission is required for rename and mode actions; admin permission is required for deletion. The list response includes session `permissions` derived by the daemon from the existing session authorizer; buttons are hidden when the caller lacks the right, but the daemon remains the authoritative authorization boundary. Confirmation is required before deletion. API error codes map to human-readable messages without raw storage paths or source stderr.

**Acceptance criteria (UI).** 1. Online section is always rendered above Offline; deterministic order matches the API; `unknown` cards are visibly uncertain and not deletable. 2. Both permanent modes are selectable with the exact labels and Always DIRECT explanation. 3. Temporary DIRECT controls, state, timers and fields do not exist. 4. Rename preserves MAC and mode; delete appears only on confirmed-offline cards and requires admin rights and confirmation. 5. Degraded/limited discovery produces a useful warning and never an empty success page. 6. No group, profile assignment, bulk, merge, statistics, DNS, blocking or source-detail controls exist. 7. No direct file/system access or shell command exists in LuCI; all actions use `vpnmanager.devices`.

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
| Policy Manager | nft, rule, route, conntrack-mark class bits | nft error | T-06, T-12 |
| DNS Manager | **approved Phase 7** — DNS policy, DNS configuration, DNS runtime; uses Policy Manager interface for firewall rules | Policy Manager (network resources), DNS Manager (DNS) | DNS policy, DNS configuration, DNS runtime state |
| Xray Manager | config, process | crash / config error | T-04, T-06 |
| ~~IPv6 Guard~~ | ~~`ipv6_guard`~~ — **outside v1** | not created | — |
| Device Manager | device identity, persistent modes, discovery view, list/deletion; desired state to Policy | source loss, Storage failure, audit rollback, migration failure | host tests executed; target verification within `analysis/180` scope; residual scenarios retained under `analysis/14` §1.9 (185–199 superseded by D-21) |
| Subscription Manager | subscriptions, servers | failed update | T-13 |
| Profile Manager | profiles, assignments | invalid profile | tests №2–10 |
| ~~Failover Manager~~ | **superseded U9** — availability is at Xray | — | W-03, W-05 |
| Transaction Manager | journal, last-good | phase failure | T-06 |
| Backup/Logs/Diag | archives, three approved logs (application + two Xray), reports | no space / corrupt archive | T-10, W-15 |
| ~~Blocklists Manager~~ | **superseded U9** — excluded | — | — |
| Audit | settings audit, Undo | overflow, record loss | W-07 |
| LuCI | — | daemon unavailable | T-05, №27 |

## 16. Phase 6 startup orchestration — composite `vpn` component and Core retention (Task 207-R)

### 16.1 Composite `vpn` component

`cmd/vpnmand` registers one composite component named `vpn` instead of
separate `xray` and `policy` components. The composite owns neither Xray nor
kernel policy resources; it coordinates their owners in the approved order:

1. Resolve persisted intent.
2. When intent is disabled, run the Xray ownership probes and publish the
   approved "not started" diagnostic. No policy is applied.
3. When intent is enabled:
   - apply and verify the protective fallback first (`policy.Coordinator.Start`);
   - start Xray only after fallback verification (`xray.Component.Start`);
   - replace the fallback with Capture only after fresh TPROXY readiness
     (`policy.Coordinator.Apply`).
4. On Capture apply failure, preserve the verified fallback, stop the owned
   Xray process through `ProcessManager`, and return the error. The original
   apply error and the Xray stop error are joined.
5. On normal shutdown, remove owned policy first, then stop Xray.

Fallback semantics are unchanged: `direct_on_failure=true` produces explicit
DIRECT fallback; `direct_on_failure=false` produces explicit BLOCK fallback.

### 16.2 Core retained-component semantics

`core.Component` implementations may optionally implement `RetainedComponent`
with `RetainOnFailure() bool`. Retention is decided by the component's own
state, not by the fact that `Start` was entered.

- Component-start rollback (`retainRetained=true`): retained components are
  skipped during rollback and remain in `started` for a later normal shutdown.
  A retained component that failed before applying its protected resources is
  not retained.
- Final state-publication rollback (`retainRetained=false`): every started
  component, including retained ones, is stopped. A retained component may have
  progressed beyond its protective fallback (for example to Capture) by the time
  all components reported success, so preserving it would leave an active,
  undocumented policy state.
- Normal `Core.Stop()` stops all tracked components, including retained ones.
- Repeated `Stop()` is idempotent.
- Cancellation during startup is treated as a component failure and rolled back.

A failed Core startup never reports success and never leaves an unowned
network policy or Xray process.

## 17. Core cleanup ownership after failed Stop (Task 207-R2)

Core owns a started component until that component's `Stop()` succeeds.

- A successful `Stop()` removes the component from Core's owned set.
- A failed `Stop()` keeps the component owned and retryable.
- Startup rollback and final state-publication rollback both follow this rule.
- Protected fallback retention is unchanged.
- Partial `vpnComponent` cleanup is safe: `Remove()` and `Xray Stop()` are retried
  independently on the next `Stop()` call.

### 17.1 Start while cleanup is incomplete

After a failed `Core.Stop()`, Core may retain components that still require
cleanup. In that state Core is not running, but its owned set is not empty.

- `Core.Start()` must reject a new lifecycle while the owned set is not empty.
- The rejection must not clear, replace, or otherwise lose the retained
  component references.
- The rejection must not start any new component.
- `Core.Stop()` remains retryable and clears the owned set only after all
  retained components stop successfully.
- After the owned set is empty, `Core.Start()` may start a new lifecycle
  normally.
