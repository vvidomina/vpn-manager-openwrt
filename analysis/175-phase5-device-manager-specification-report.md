# Phase 5 — Device Manager Specification Completion and Consistency Report

| Parameter | Value |
|---|---|
| Date | 2026-12-20 |
| Task | Phase 5 Device Manager: implementation-ready technical specification and documentation reconciliation |
| Branch / baseline | `work` at `2721d068f1c93a2056fdc319aedc0c709590647f` (same as `main`, `origin/main`, `origin/work` at task start) |
| Scope | Documentation only: no Go, Lua, shell, ACL, package, build, configuration or router change; no tests executed; no service or network operation |
| Phase 5 status | Specification prepared for owner review; **not implemented, not accepted, not release-ready** |
| Final status | `READY FOR OWNER REVIEW` |

> **Correction note (2026-12-21).** This report is historical evidence of the 2026-12-20 specification task. Owner decision D-21 (2026-12-21) removes Temporary DIRECT completely (including scenarios 185–199, clock trust, timers and NTP hotplug) and confirms D-20's correction that dynamic bridge-FDB entries are supporting evidence only and never prove current presence. The implemented Phase 5 has four device API methods (`list`, `rename`, `set_mode`, `delete`). Current normative documents and Reports 177–178 supersede the Temporary DIRECT and FDB-fresh wording below; the original text is preserved as history.

## 1. Objective and boundary

This task prepares the complete Phase 5 Device Manager specification and reconciles every affected normative document with the latest approved owner decisions. Device identity, discovery, classification, persistence, Temporary DIRECT, offline retention/deletion, API/ACL, audit, LuCI behaviour and test scenarios are specified so a later implementation task does not need to invent product behaviour.

No executable file was changed. Protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` were not touched. No router access, installation, build or service operation was performed.

## 2. Owner decisions applied

Owner decisions D-17…D-20 are recorded in `analysis/14` §1.8 and are treated as mandatory:

- **D-17:** exactly two permanent modes `follow` and `always_direct`; no device groups, group IDs, membership, group routing/UI/API/bulk operations, device profile assignment or third mode; MAC is identity; no automatic or manual merging; locally administered unicast MACs accepted; a different MAC is a new record.
- **D-18:** Temporary DIRECT is a finite overlay for exactly 1, 6, 12 or 24 hours; no indefinite option and no `expires: null`; absolute UTC `expires_at` is the persistent representation; permanent `mode` unchanged; remaining time derived; early cancel and replace supported; permanent mode change clears the overlay; untrusted clock rejects enable and suspends an existing overlay without applying/extending it; restart/reboot and Policy Manager resolution are defined; overlay never becomes permanent.
- **D-19:** Online section above Offline; offline records retained indefinitely until explicit deletion; no automatic cleanup, TTL, 90-day candidate or 30-day tombstone; deletion only for confirmed-offline records and only by admin permission; deletion removes the whole device-owned record; rediscovery creates defaults; Device Manager owns desired state only, Policy Manager remains the sole networking owner.
- **D-20:** read-only discovery from DHCP leases, neighbour table, Wi-Fi association and bridge FDB; deterministic classification distinguishing source unavailable, successful empty, stale hint, fresh positive, online, offline and unknown; DHCP lease alone and stale neighbour alone never prove online; source failure cannot mass-mark offline; no second hidden manager/daemon or invented polling; source outages never cause unjustified routing decisions.

Superseded provisions are retained as history, not deleted: OQ-04 indefinite `expires=null`, old 5/15/30/60/unlimited durations, manual MAC merge (№53), device groups (№56), bulk/device-profile assignment (№57 old final part), 90/30-day device retention/tombstone (S2-14, REQ-068), and old API methods `merge`/`forget`/`default` mode. Historical IDs REQ-060…REQ-068, №51…№57, OQ-04 remain traceable.

## 3. Completed deliverables and changed files

| File | Change summary |
|---|---|
| `analysis/14-stage2-decisions.md` | Added §1.8 D-17…D-20 and superseded device provisions; marked S2-14 and OQ-04 superseded; updated old offline TTL decision row |
| `analysis/16-user-decisions-1-82.md` | Annotated historical rows 51–57 with D-17…D-20 refinements/superseded status; original text preserved |
| `analysis/11-stage2-component-contracts.md` | Rewrote §7 Device Manager contract (§7.1–§7.10): ownership, MAC validation, exact discovery sources, LAN scope, deterministic classification, ordering/API view, Temporary DIRECT lifecycle/clock trust/one timer, Policy Manager desired-state boundary, persistence summary, events/errors/audit/failure, acceptance criteria; added canonical LuCI Devices page §13.1; updated contract matrix |
| `analysis/12-stage2-ubus-api.md` | Replaced §3.6 with six-method registry (`list`, `rename`, `set_mode`, `enable_temp_direct`, `cancel_temp_direct`, `delete`), full request/response schemas and validation/errors/idempotency/audit/persistence semantics; added `VM_ERR_DEVICE_LIMIT` and `VM_ERR_CLOCK_UNTRUSTED`; added list example; updated events, ACL matrix and ACL JSON example; noted old repository ACL file is not edited by this task |
| `analysis/13-stage2-data-models.md` | Updated entities (removed DeviceGroup/separate Overlay), rewrote §4.4 `devices.json` schema v2 with persistent/dynamic separation, no `last_seen`/`first_seen`, write-frequency/flash safety, 256 limit with explicit overflow, deletion semantics; updated §5.5 presence/overlay state machine; updated §6 limits; added device audit rules; added v1→v2 migration; added verification rows |
| `analysis/17-requirements-matrix.md` | Reconciled §6 REQ-060…REQ-068 (active refined IDs, four marked superseded, history preserved), added active REQ-181…REQ-187 with module/dependency/testable criteria, added §16 summary rows, preserved ID history |
| `analysis/18-priority-model.md` | Updated L1 and §4 Always DIRECT/Temporary DIRECT semantics: finite 1/6/12/24 hours, absolute UTC expiry, no indefinite/`expires=null`, clock suspension, Device Manager desired-state-only vs Policy enforcement, no groups/merge; updated UI warning/Temporary DIRECT/discovery notes |
| `analysis/20-state-machines.md` | Rewrote §6: permanent device states, Temporary DIRECT overlay states (`none`/`active`/`suspended`) and transitions, discovery source states, presence state machine (online/offline/unknown), restart/reboot notes; removed groups/indefinite overlay; updated §8 reboot rule |
| `analysis/21-conflicts-risks-open-questions.md` | Marked OQ-04/C3-08 historical decisions superseded by D-18; added device technical-check rows to §8; added UR-12 device discovery/randomisation/source-failure/clock risk and mitigation; updated decision and cross-document consistency rows |
| `analysis/22-scope-v1.md` | Updated Devices v1 row; removed bulk device management from lite; added explicit exclusions 16–22 (groups, merge, device profile assignment/bulk, automatic cleanup/tombstone, indefinite overlay, second daemon/scheduler, Device Manager network/DNS changes); updated MVP device scenario |
| `analysis/23-test-plan.md` | Marked old U8 device rows as historical/superseded; added §9.2 Phase 5 scenarios 162–219 (58 scenarios) covering discovery, data, permanent modes, Temporary DIRECT, offline/deletion, resource safety, API/security/audit/LuCI, with host/emulation/target level columns and traceability; every scenario marked **not executed** |
| `analysis/52-runtime-integration-plan.md` | Updated device methods in §5.1, device ACL groups in §5.2, noted old ACL file to update during Phase 5 implementation (not edited here), updated device event/clock-timer/hotplug runtime note in §5.4 |
| `analysis/10-stage2-architecture.md` | Updated Device Manager architecture row to read-only discovery/desired state only and marked device groups/bulk historical row superseded, finite overlay specified |
| `analysis/00-README.md` | Updated revision date/status, working-branch note, added Phase 5 specification-prepared status paragraph, added Device Manager ownership row, added Reports 175–176 rows |
| `ROADMAP.md` | Added Phase 5 status change (specification prepared, not implemented/accepted), replaced old work bullets with current D-17…D-20 specification work and updated exit gate |
| `analysis/175-phase5-device-manager-specification-report.md` | This technical evidence and consistency report |
| `analysis/176-phase5-device-manager-independent-audit.md` | Independent documentation audit report |

Assessed with no change required: `analysis/71-lifecycle-scripts-spec.md` (current lifecycle, storage and `/etc/vpnmanager/` ownership statements are compatible; its installed-artifact appendix will need the future hotplug handler entry only when Phase 5 implementation adds package files).

## 4. OpenWrt 25.12.6 technical evidence summary

Evidence levels are kept separate; source inspection is not target execution.

| Claim | Evidence level | Evidence and consequence |
|---|---|---|
| dnsmasq DHCP lease file is `/tmp/dhcp.leases`; record format is `<expiry> <mac> <ip> <hostname> <client-id>` | **Officially documented + exact-version source inspected** | OpenWrt 25.12.6 dnsmasq package configuration (`package/network/services/dnsmasq/files/dhcp.conf`) and dnsmasq lease documentation; a valid lease is cached and does **not** prove current presence. Treated as metadata hint only; never fresh positive. |
| `ip neigh` is available from `iproute2`; target inventory earlier reported `ip-full 6.18.0`; states include `REACHABLE`, `STALE`, `DELAY`, `PROBE`, `FAILED`, `INCOMPLETE`, `PERMANENT`, `NOARP` | **Exact-version/package source and earlier target inventory inspected; Phase 5 runtime not executed on AX3000T** | Read-only `ip neigh show` or equivalent netlink; only `REACHABLE` is fresh positive; `STALE`/`PERMANENT`/`NOARP` are hints only; `FAILED`/`INCOMPLETE` give no positive. No shell; 2 s timeout; output capped. |
| OpenWrt 25.12.6 hostapd/wpad builds ubus support; hostapd registers `hostapd.<iface>` with `get_clients` (clients keyed by MAC; fields include `assoc`, `authorized`) | **Exact-version source inspected; Phase 5 target query not yet executed** | Checked `package/network/services/hostapd/Makefile`, hostapd `src/src/ap/ubus.c` and `hostapd.uc`; fresh positive requires associated and authorized (or authorized field absent); unauthorized client is a hint. |
| `rpcd-mod-iwinfo` ubus plugin exposes read-only `iwinfo` object with `devices`/`assoclist` using libiwinfo nl80211; earlier target inventory reports `rpcd-mod-iwinfo`/`libiwinfo` installed; CLI `iwinfo` depends on a scripts variant | **Exact-version source/package inspected; earlier target inventory; Phase 5 target query not yet executed** | Used as read-only ubus fallback through the existing pure-Go ubus client mechanism; no CLI `iwinfo` dependency. `iwinfo.assoclist` positive is overridden by hostapd `authorized=false`. |
| Bridge FDB utility `bridge` belongs to separate package `ip-bridge`; dynamic FDB entries age out (Linux default ageing 300 s); entries include `dynamic`, `permanent`, `static`, `self`, `master`, `router`, `offload` flags | **Officially documented + package/source inspected; target installation of `ip-bridge` not confirmed** | Treated as **optional** source. Absent `/sbin/bridge` → `not_installed` (`discovery.state=limited`), not a failure; present but failing → `unavailable` (degraded). Only dynamic LAN `master br-lan` unicast entries are fresh positive; local/self/permanent/static/multicast/router entries excluded. Dynamic learned entry is accepted only within bridge ageing semantics; target runtime verification pending. |
| The existing daemon has a pure-Go ubus client usable for read-only system calls | **Repository source inspected** | `internal/ubus/sessionauth.go` uses `caller.Lookup`/`caller.Call` for rpcd session methods. This mechanism can be reused for read-only hostapd/iwinfo ubus reads without a new daemon, shell or dependency. Not exercised for device sources on target yet. |
| Core currently has no general timer/event-loop scheduler; components implement only `Start`/`Stop`; `vpnmand` handles termination signals and SIGHUP | **Repository source inspected** | Gap documented: Device Manager owns at most one wall-clock timer for the earliest overlay inside existing `vpnmand`; no ticker, polling loop, per-device goroutine, cron, watchdog or standalone timer process. A missed timer cannot make an overlay permanent because every evaluation uses absolute expiry + trusted clock. |
| OpenWrt standard time sync: `sysfixtime` establishes an initial time; busybox `sysntpd` runs `ntpd` with `-S /usr/sbin/ntpd-hotplug`; `ntpd-hotplug` calls procd `hotplug.ntp`, which invokes `/etc/hotplug.d/ntp/*` with `ACTION=step|stratum` and related variables | **Exact-version/branch source inspected and official hotplug documentation consulted; target runtime behaviour not yet executed** | Verified raw `openwrt-25.12/package/utils/busybox/files/ntpd-hotplug` calls `ubus call hotplug.ntp call` with the environment; sysntpd/hotplug mechanism is the platform-native evidence for clock trust. Planned small handler `/etc/hotplug.d/ntp/90-vpnmanager-clock` writes only a `/tmp/vpnmanager/` runtime marker (boot ID + event time, no flash) and wakes `vpnmand`; no new daemon/cron/watchdog/scheduler. Clock trust starts false after boot; untrusted clock rejects enable and suspends existing overlay. Exact handler/wake and SIGHUP route are not target-verified yet. |
| Storage provides atomic write contract (`WriteAtomic`, outcomes, `0700`/`0600`, symlink/path confinement); Bootstrap performs versioned defaults/migration with backup; persistent directory is `/etc/vpnmanager/` | **Repository source inspected** | `internal/storage/storage.go`, `internal/bootstrap/bootstrap.go`, `internal/profiles/store.go`; Device Manager will own `devices.json` logically and write only through Storage. New schema v2 migration is documented with backup and fail-closed behavior; no Storage code changed. |
| Existing implementation still has the old device stub/registry/ACL (`ModeDefault`/`Merge`, `devices.set_mode/merge/forget`, old ACL names) | **Repository source inspected** | Confirms this is a specification-only change: no Go/ACL file was modified. Phase 5 implementation must replace the stub, registry handlers and ACL together and reconcile with No. 12 §3.6/§6 (53 registry methods after implementation). |
| Policy Manager is sole writer of nftables/firewall/fwmark/ip rule/routing; Device Manager must not change them | **Current normative architecture + repository source inspection** | `analysis/10` §9, `analysis/11` §3/§7; Device Manager passes `Resolve` desired state and transient `devices` events only. Policy enforcement is Phase 6 work and is not implemented here. |

### 4.1 Explicitly not yet verified on AX3000T

- Runtime results of `/tmp/dhcp.leases`, `ip neigh`, hostapd/iwinfo ubus and bridge FDB reads on the target build.
- Exact LAN bridge interface/port discovery (`br-lan`, `/sys/class/net/br-lan/brif`) on the target configuration.
- Presence/absence and path of the optional `ip-bridge` package (`bridge`) on the target.
- NTP hotplug event delivery, runtime marker, wake route and actual clock-trust transitions across target reboot.
- Actual expiry timer wake, restart/reboot suspension and clock-step behaviour.
- Flash write counts and migration behaviour for `devices.json` v2.
- API handlers, ACL file loading and LuCI Devices page in a real browser/uhttpd session.
- All scenarios 162–219 in `analysis/23` §9.2 are **not executed**.

## 5. Specification summary

- **Identity:** canonical lowercase colon-separated unicast MAC; input colon/hyphen case-insensitive normalized; zero/broadcast/multicast/malformed rejected; locally administered unicast accepted; duplicates merge to one record; label/IP/hostname are not identity.
- **Sources:** DHCP leases (hint only, IP/hostname/expiry metadata), `ip neigh` (`REACHABLE` fresh positive; other states hints/no positive), hostapd ubus `get_clients` + `iwinfo` ubus fallback (authorized association fresh positive; unauthorized hint), optional `bridge` FDB (dynamic LAN entry fresh positive; absent tool `not_installed`/limited). All read-only, bounded (2 s per source, 256 KiB cap), no shell, LAN scope only.
- **Classification:** `online` = any fresh positive; `unknown` = no fresh positive and any source unavailable (or LAN scope unavailable); `offline` = no fresh positive and all installed sources successfully queried. A successful empty source differs from failure; source failure never causes offline classification; persisted records stay listed. IP/hostname conflict resolution and ordering are deterministic (see No. 11 §7.4–§7.5).
- **Metadata/UI:** display name label > current DHCP hostname > MAC fallback; Online section above Offline; unknown marked inside Offline and not deletable; all required fields and user explanations in No. 11 §13.1; no groups/profiles/bulk/merge/statistics/DNS/blocking/discovery raw dump.
- **Temporary DIRECT:** exactly 1/6/12/24 hours; trusted UTC commit time + duration stored as RFC 3339 UTC `expires_at`; `mode` unchanged; remaining time derived; early cancel, active replace, same-mode no-op/mode-change clear; clock trust starts false after boot and is established by NTP `step`/`stratum` hotplug evidence; untrusted clock rejects enable (`VM_ERR_CLOCK_UNTRUSTED`) and suspends existing overlay (not applied, not extended, not permanent); restart preserves absolute expiry; reboot suspends until trust; one timer inside Device Manager plus on-demand Resolve/list evaluation; Policy Manager resolves effective mode with UI closed.
- **Persistence:** `/etc/vpnmanager/devices.json`, schema v2, Storage sole writer, atomic; persistent only `schema_version`, `devices[].id`, `label`, `mode`, finite `temp_direct.expires_at`; dynamic fields never persisted; no `last_seen`/`first_seen`; writes only on persistent change (batched new MAC registration once per refresh; one write per user mutation/expiry batch); 256 record limit with `VM_ERR_DEVICE_LIMIT` explicit in discovery (`limit_reached`/`limit_error`) and RPC when applicable; no cleanup/TTL/tombstone; migration backup + atomic transform + fail-closed on error, preserves label/mode/finite overlay, maps `default`→`follow`, drops superseded fields and indefinite overlay without inventing expiry or changing mode.
- **API/ACL:** `vpnmanager.devices` exactly `list`, `rename`, `set_mode`, `enable_temp_direct`, `cancel_temp_direct`, `delete`; synchronous, no `op_id`; strict daemon validation; idempotency via optional `client_token`; errors include `VM_ERR_INVALID_ARGUMENT`, `VM_ERR_VALIDATION`, `VM_ERR_NOT_FOUND`, `VM_ERR_CONFLICT`, `VM_ERR_BUSY`, `VM_ERR_CLOCK_UNTRUSTED`, `VM_ERR_DEVICE_LIMIT`, `VM_ERR_STORAGE`, `VM_ERR_FORBIDDEN`; permissions read/control/admin as specified; old `merge`/`forget`/`default` removed.
- **Audit:** existing settings audit only; user operations use verified SID actor and old/new setting values only; Temporary DIRECT expiry is `source=automatic` with no fabricated user actor; no IP/hostname/source output/secrets/dynamic discovery data; no separate event history.
- **Ownership:** Device Manager desired state only (`Resolve`: MAC, persistent mode, effective mode, temp state); Policy Manager owns enforcement/reconciliation and treats `Resolve` failure as unavailable (not empty); Device Manager never writes nftables/firewall/fwmark/ip rule/routes/DNS/system config; LuCI only calls `vpnmanager.devices`.

## 6. Requirement and test traceability

| Owner decision | Requirements | Component/contracts | Data/API/UI | Scenarios |
|---|---|---|---|---|
| D-17 identity/modes/no groups/no merge/profile assignment | REQ-060, 061, 063, 064, 181, 185; REQ-062/065/066 superseded | No. 11 §7.1–§7.5/§7.7; No. 18 §3–§4; No. 20 §6.1 | No. 13 §4.4; No. 12 §3.6; No. 11 §13.1 | 162, 166, 169–170, 173–176, 179–184, 213–219 |
| D-18 finite Temporary DIRECT/clock/expiry | REQ-067, 184, 185, 187 | No. 11 §7.6–§7.7; No. 20 §6.2; No. 18 §4 | No. 13 §4.4; No. 12 §3.6 | 185–199, 206 |
| D-19 list/retention/deletion/Policy boundary | REQ-061, 182, 183, 186, 187; REQ-068 superseded | No. 11 §7.5/§7.7–§7.9; No. 10 §9; No. 18 §4 | No. 13 §4.4/§5.5; No. 12 §3.6/§6; No. 11 §13.1 | 200–207, 213–219 |
| D-20 deterministic discovery/source failure/no polling daemon | REQ-060, 181, 182, 184, 185 | No. 11 §7.3–§7.5; No. 20 §6.3–§6.4; No. 21 §8/UR-12 | No. 12 §3.6 | 162–178, 208–212 |
| Persistence/migration/flash/limits | REQ-184 | No. 11 §7.8; No. 13 §4.4/§9 | No. 13 §4.4/§6; No. 52 §9 note | 196, 201, 207–212 |
| API/ACL/audit | REQ-185 | No. 11 §7.9; No. 12 §3.6/§6 | No. 13 §8.2; No. 52 §5 | 178, 213–218 |
| LuCI UX | REQ-182, 186 | No. 11 §13.1 | No. 11 §13.1; No. 12 §3.6 | 200–202, 214–219 |

### 6.1 Test scenarios added

Scenarios **162–219** (58 scenarios) were added to `analysis/23` §9.2, all marked `not executed`:

- Discovery 162–178 (17): DHCP-only, stale neighbour, valid Wi-Fi, valid wired/FDB, duplicate MAC merge, source failure, empty-vs-failure, dynamic IP/hostname, deterministic conflict, LAN scope, invalid MAC filtering, locally administered MAC/new record, display-name precedence, restart/reboot persistence, source outage desired-state stability, MAC syntax.
- Device data/permanent modes/ownership 179–184 (6): two modes, invalid input no change, Always DIRECT priority/non-blocking, global settings independence, no network/DNS resource change, desired-state boundary.
- Temporary DIRECT 185–199 (15): four durations/absolute expiry, rejected durations, permanent mode unchanged, derived remaining time, cancel/idempotence, replace, mode-change clearing, UI-closed expiry timer, restart, reboot/clock suspension, untrusted clock, no indefinite storage/migration, missed timer safety, clock step/NTP wake, Policy resolve with UI closed.
- Offline/deletion 200–207 (8): section ordering/unknown, indefinite retention, delete availability, complete deletion, rediscovery defaults, Policy reconciliation, overlay removal, no return after restart/backup/migration.
- Resource safety 208–212 (5): no write on dynamic refresh, batched new records, no failure write/event storm, 256 limit explicit no eviction, bounded resources/no extra scheduler.
- API/security/audit/LuCI 213–219 (7): registry/read-only, control vs admin, invalid SID/unauthorized delete, invalid input/Storage failure atomicity, idempotency/concurrency/restart, audit actor/content/automatic expiry, LuCI interaction/degraded states/scope.

## 7. Consistency checks performed

- `git diff --check` → exit 0 (no whitespace errors).
- `git diff --stat` → only documentation files under `analysis/` and `ROADMAP.md` changed; no Go, Lua, shell, ACL, package, config or build file changed.
- Stale-active-wording scan across changed active documents for `merge`, `group`, `profile_id`, `expires: null`, `90 days`, `30 days`, `tombstone`, `indefinite`, `last_seen`, `first_seen`, `temp_direct.expires`, `5/15/30`, `forget`: remaining matches are either explicit superseded/historical text, exclusions, unrelated server/profile/Observatory fields, or new definitions stating the behaviour does not exist.
- Old vs new identifiers checked: REQ-060…REQ-068 preserved; superseded IDs retained and marked; new IDs REQ-181…REQ-187 added; OQ-04, №51–№57 and S2-14 history preserved with superseded markers.
- API/ACL reconciliation: No. 12 §3.6, §6 matrix and ACL example agree with No. 52 §5.1–§5.2 and No. 11 §7.9; repository ACL file intentionally not edited and explicitly marked for Phase 5 implementation.
- Requirements/test map: each active Device Manager requirement has component, dependencies and acceptance criterion pointing to scenarios 162–219; traceability table in this report and `analysis/23` §9.2.
- Protected files `.wsl_tmp_config` and `task77-documentation-corrections.patch` remain untracked and untouched; branch `work` at `2721d068f1c93a2056fdc319aedc0c709590647f` with uncommitted documentation-only changes; no commit, push, merge, reset or branch operation was performed.

## 8. Unresolved blockers and technical uncertainties

**Blocking blockers: none.** The specification is complete enough for a later Phase 5 implementation task. The following are genuine technical uncertainties, not owner decisions and not spec blockers:

| Item | Why not resolved from current sources | Missing evidence | Blocks spec? | Smallest next step |
|---|---|---|---|---|
| Target runtime behaviour of all four discovery sources and LAN scope on AX3000T | Source inspection and earlier inventory are not target execution | Actual target outputs/call availability, bridge/FDB utility presence, interface names | No — source contract treated source-absent as `not_installed`/limited and source-failure as `unknown` | During Phase 5 implementation, run read-only source probes and scenarios 162–178 in an authorized window |
| NTP hotplug handler/wake route on target | OpenWrt 25.12 branch source verified; target handler installation, event fields and SIGHUP/pidof wake not executed | Real `step`/`stratum` hotplug events and vpnmand reaction on AX3000T | No — failing/unavailable marker leaves clock untrusted and Enable refused; overlay suspends | Implement handler during Phase 5 and execute controlled NTP/clock tests 194–198 |
| Clock jump/backward detection threshold and timer behaviour | Design uses >5 s backward monotonic mismatch and NTP wake; target clock tools/kernel behaviour not measured | Target clock-step tests with controlled NTP | No — fail-safe suspension/refusal specified | Verify scenarios 195–198 on target/host with controlled clock |
| Device limit 256 RAM/startup and flash write measurements | Specification fixes 256 and write-on-change; actual target flash/RAM cost not measured for Device Manager | Target measurements of 256-record list, storage write counts, refresh CPU/RAM | No — limit and explicit overflow are defined | Execute scenarios 208–212 in Phase 5 verification |
| Policy Manager enforcement integration | Policy Manager networking rules are Phase 6 and excluded from this task | Phase 6 implementation of `Resolve` consumer and reconciliation | No — desired-state interface is defined; no network change claimed now | Phase 6 implementation task consumes `Resolve`/`devices` and tests scenarios 181, 184, 199, 205 |
| Repository ACL and Go Device Manager remain old | Documentation-only task; explicit prohibition on executable/ACL edits | Implementation of six methods, storage model and ACL update | No — marked for Phase 5 implementation | Phase 5 implementation task updates code + ACL together and reconciles |

## 9. Final statement

All required Phase 5 documentation deliverables are complete and internally reconciled. No implementation was performed: no Go, Lua, shell, ACL, package, build, configuration or router file was modified, and no test was executed. Phase 5 is **not implemented, not accepted and not release-ready**.

Final status: **`READY FOR OWNER REVIEW`**.
