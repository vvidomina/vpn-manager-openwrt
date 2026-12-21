# Document №16. Registry of user decisions №1–82 (actualization for specification v1.0)

**U9 actualization (2026-11-26).** Sections §5 (failover), §6 (DNS), §7 (UDP/Quick Block) and §9 (Blocklists) are marked as superseded: the corresponding mechanisms have been removed or replaced (№18, №20, №22 §5). The registry is preserved as the history of decisions; the valid requirements are in №17 §16.

Date: 2026-11-22
Basis: "VPN Manager — technical specification for the agent" v1.0, sections 3–15, 21.
Purpose: every user decision from wave №1–82 receives a number, wording, status and a location in the documentation. The table is a completeness check, not a replacement for the normative documents.

**Numbering caveat (important, honest):** the №1–82 approval transcript is not present in the working folder, and **no available primary source contains article-by-article numbering 1–82**: specification v1.0 names the volume "user decisions №1–82" but presents the decisions consolidated by section (§3–§15), while the approved wave 1 decisions have their own numbering Q-01…Q-13 and D-01…D-14. The numbers in the first column are therefore **not the original decision numbers but the ordinal row numbers of this registry**, restored following the order of the specification sections. The meaning and scope of each row are taken verbatim from the specification; no row was added by the agent.

**Reference rule (mandatory for all documents):** a reliable reference to a decision is **the specification section + the verbatim wording**. An entry such as "№33" means "row 33 of registry №16" and is **not** a confirmed reference to the original decision. Where precision matters, documents must reference the specification section (§7, §10, §17), not only a number. The original numbering is not confirmed by the transcript. **OQ-02 was closed 2026-11-24 (variant B):** the restored numbering №1–82 is accepted as a **working reference system** (the numbers are working identifiers; the normative reference is the specification section + wording); the transcript is absent from the folder and no reconciliation was performed; a separate reconciliation when the transcript appears is permitted and does not change the content of the decisions. The numbers must not be used as proof of approval (№21 §4, №31).

Statuses: **[У]** approved by the user (not changed without agreement), **[У+]** approved and additionally constrained by a newer decision from the same specification, **[З]** replaced by a newer specification decision (the replacement is named).

---

## 1. Platform and constraints (spec §3)

| № | Decision | Spec | Status | Where recorded |
|---|---|---|---|---|
| 1 | The first target platform is Xiaomi AX3000T: OpenWrt 25.12.6 r33311, kernel 6.12.112, APK, aarch64_cortex-a53, mediatek/filogic, fw4/nftables, rpcd + rpcd-mod-ucode + libubus; Lua controllers of LuCI are not assumed | §3 | [У] | №3 §1, №17 REQ-001 |
| 2 | Take into account limited RAM, CPU, overlay flash, temporary storage, conntrack and the enabled flowtable (including the effect of offload on observability and statistics) | §3 | [У] | №3 §3, №10 §13, №17 REQ-002 |
| 3 | Do not assume the presence of `jq`, `python3`, `openssl` CLI, `iptables`; do not fix final limits for servers/devices/domains/rules before measurements; confirm any performance estimates with measurements (RAM, CPU, config generation, nft apply, API latency, update robustness) | §3 | [У] | №3 §3.6, №13 §6, №17 REQ-003/REQ-060 |

## 2. Architectural principles and ownership (spec §4)

| № | Decision | Spec | Status | Where recorded |
|---|---|---|---|---|
| 4 | The Go daemon is the single control service with logical modules and a **single source of truth** for configuration and state | §4 | [У] | №10 §2 (A1), №11 §1 |
| 5 | LuCI is a JavaScript/ucode UI: it does not run shell commands and does not manage network policy directly | §4 | [У] | №10 §2 (A6), №11 §13 |
| 6 | ubus/rpcd is the LuCI↔daemon interface; the rpcd ACL is mandatory; a repeated server-side authorization in the daemon is additionally mandatory | §4 | [У] | №12 §6, №11 §2 |
| 7 | Policy Manager is the only owner of the project's network policy: nftables, fwmark, ip rule, ip route | §4 | [У] | №10 §9, №11 §3, №18 |
| 8 | DNS Manager is the single owner of DNS policy. **Superseded by U9:** there is no DNS subsystem; DNS is the standard router DNS (№18 §6) | §4 | [У] → **superseded by U9** | №10 §9 (historical), №11 §4, №18 §6 |
| 9 | Xray provides VPN outbounds and Xray's own routing; it does not become a second owner of system network policy. The identity of the calling subject must not be taken from the browser: the transport and verification mechanism must be documented. System UCI zones (network, firewall) are read-only. **U9/decision №62 correction:** the application ACL grants no UCI permissions at all; the UI gets network information through its own read-only ubus methods | §4 | [У] (identity part confirmed by S3-11); UCI part **corrected by decision №62** | №10 §9, №12 §9 (identity), №11 §5 |

## 3. IPv4, IPv6 and network rules (spec §5)

| № | Decision | Spec | Status | Where recorded |
|---|---|---|---|---|
| 10 | The approved v1 boundary: VPN Manager handles user VPN traffic **over IPv4 only** | §5 | [У] | №5 D-01, №17 REQ-010 |
| 11 | Do not implement in v1: IPv6 VPN, IPv6 TProxy, IPv6 Guard, global IPv6 detection, IPv6 filters, special IPv6 nftables rules | §5 | [У+] partially replaces D-01 (items "check for global IPv6" and "safely restrict") | №15 §3.2, №10 §6 (outside v1), №21 C3-01 |
| 12 | Do not change the existing OpenWrt IPv6 settings: DHCPv6, RA, internal IPv6 addressing and local IPv6 | §5 | [У] | №10 §9 (network — nobody writes) |
| 13 | Do not perform IPv6 testing in v1 | §5 | [У] | №9 and №23 (W-01 **forbidden**), №21 C3-02 (OQ-01 closed) |
| 14 | The user explicitly accepted the risk: if global IPv6 appears unexpectedly, v1 does not guarantee protection against IPv6 bypass | §5 | [У] | №21 R3-01, №17 REQ-011 |
| 15 | For IPv4 tables, fwmark and ip rule, first perform a read-only inventory of existing values; **propose** free values to the user and do not reassign automatically | §5 | [У] | №14 S2-02, №23 (preflight inventory) |
| 16 | Consider the preliminary nftables priorities prerouting −150 and forward −5 **temporary** until W-02 and verification of fw4, conntrack and flow offload | §5 | [У+] forward −5 is not used in v1 (there are no forward chains); W-01 is forbidden and is not a verification condition | №14 S2-03, №18 §7 |
| 17 | Do not treat several kernel objects as one atomic transaction: describe a safe apply sequence, intermediate states, anti-leak and rollback at every step | §5 | [У] | №10 §7, №20 §5 |

## 4. Subscriptions, servers, profiles (spec §6)

| № | Decision | Spec | Status | Where recorded |
|---|---|---|---|---|
| 18 | Only one subscription is active at a time; a subscription may contain several servers | §6 | [У] | №10 §4, №13 §3 |
| 19 | Server selection is separated from subscription selection; servers and routing profiles are independent entities | §6 | [У] | №10 §5, №11 §8/§9 |
| 20 | A subscription may have no profile; priority: the assigned user profile → the subscription profile → behaviour without a profile; Always DIRECT has higher priority | §6 | [У] | №18 §3 (formal model) |
| 21 | User profiles are independent of subscriptions and are preserved when a subscription is removed or updated; removing a server drops its assignments but does not delete profiles; removing a subscription does not delete user profiles | §6 | [У] | №11 §8/§9, №13 §5 |
| 22 | Stable server IDs are required to preserve priorities and assignments. **U9 correction:** identity is valid only within the current set (`srv_id` is re-created on update; №13 §3) | §6 | [У] (U9-scoped) | №13 §3 |
| 23 | Describe the server matching algorithm for subscription updates separately; on uncertainty — an open question, not a guess | §6 | [У]; closed by OQ-03, then **superseded by U9** (exact comparison of the normalized connection configuration, №13 §3.1) | №21 OQ-03, №13 §3.1 |
| 24 | Restricted JSON: no more than one provider-controlled profile; it is immutable | §6 | [У] | №5 D-07, №11 §9 |
| 25 | Restricted: manual creation, copying, import, editing, switching, renaming and manual assignment are forbidden | §6 | [У] | №5 D-07, №12 ACL |
| 26 | Provider DnsHosts are ignored; the provider's tunnel DNS fields do not override the global DNS. **Superseded by U9:** the application has no DNS policy | §6 | [У] → **superseded by U9** | №5 D-07, №11 §4 (historical) |

## 5. Failover and VPN states (spec §7) — **SUPERSEDED U9**

| № | Decision | Spec | Status | Where recorded |
|---|---|---|---|---|
| 27 | Separate the Preferred (intent) and Active (actual) subscription/server; failover does not overwrite the preference | §7 | [У]; **superseded U9**: selection is auto/manual within one subscription, with the Xray balancer and the single-server override | №10 §5 (historical), №13 §5, №18 §7.4 |
| 28 | Server auto-switching is on by default and the user sets the order; **subscription** auto-switching is off by default | §7 | [У]; **superseded U9**: there is no subscription auto-switch; server selection is the Xray strategy | №14 S3-01 (superseded), №13 §4.1 |
| 29 | Two consecutive failed checks = server unavailable; three successful checks with a 5-minute interval = recovery; return to preferred only after the stability threshold | §7 | [У]; **superseded U9**: availability is reported by Xray Observatory, the switchover is the balancer's, application thresholds do not exist | №5 D-02/D-03 (partially superseded), №20 §3 |
| 30 | Check WAN L3/link/default route and internet reachability **directly, bypassing Xray**; the VPN health check goes through a specific Xray outbound and the real proxied path, not just the TCP port | §7 | [У]; **reworded U9**: WAN checks remain; per-outbound availability comes from `ObservatoryService.GetOutboundStatus` (№12 §4.1) | №11 §10, №12 §4.1 |
| 31 | Telegram/Instagram/YouTube checks are diagnostic service checks, not the only criterion of server unavailability | §7 | [У]; **superseded U9**: outbound availability comes from Xray only; service checks are diagnostic | №11 §10 (historical), №13 §5.2 |
| 32 | Exclude failover control traffic from interception so loops are not created | §7 | [У]; **superseded U9**: there is no application failover; probe traffic is generated by Xray | №18 §7.3 (historical) |
| 33 | All servers of the active subscription are unavailable and subscription auto-switching is off → PROXY traffic temporarily goes DIRECT with a **permanent warning**; BLOCK stays BLOCK, DIRECT stays DIRECT | §7 | [У]; **superseded U9**: `direct_on_failure` / `FALLBACK_DIRECT` (№18 §7.3, №20 §3) | №20 §2 (historical wording) |
| 34 | If subscription auto-switching is on — try other subscriptions in the user's priority order | §7 | [У]; **superseded U9**: one active subscription, no subscription auto-switch | №14 S3-01 (superseded) |
| 35 | Distinguish DISABLED_BY_USER from an unexpected Xray failure and from a daemon crash; check the state by process, configuration, policy and traffic, not relying on a stale state file. On a daemon crash keep the last policy; procd restarts the daemon; nftables/routes are not removed | §7 | [У] (preserved under U9) | №5 D-14, №10 §5, №20 §1 |

## 6. DNS (spec §8) — **SUPERSEDED U9**

| № | Decision | Spec | Status | Where recorded |
|---|---|---|---|---|
| 36 | DNS is global and independent of routing profiles or subscriptions | §8 | [У]; **superseded U9** (DNS is the router DNS; the application does not manage it) | №11 §4 (historical), №18 §6 |
| 37 | Domestic DNS: Yandex DoH as primary, ISP DNS over WAN/DHCP as fallback | §8 | [У]; **superseded U9** | №13 §4.6 (historical) |
| 38 | Remote DNS for PROXY — through the VPN; the allowed chain: Remote through VPN → Yandex DoH directly → ISP DNS directly; DNS fallback does not move all traffic to DIRECT; DIRECT uses the Domestic chain | §8 | [У]; **superseded U9** | №20 §4 (historical) |
| 39 | The user accepted the possibility of a DNS leak on a direct fallback; when it is activated — a permanent visible warning | §8 | [У]; **superseded U9** | №20 §4, №22 (historical) |
| 40 | DoH bootstrap — through a static bootstrap IP or an internal map, not through the project's own DoH endpoint; DNS probes work independently of Remote DNS | §8 | [У]; **superseded U9** | №11 §4 (historical) |
| 41 | v1 — the project's own Go DoH client with TLS validation, timeout, bootstrap DNS and DNS loop protection; do not add `https-dns-proxy` | §8 | [У]; **superseded U9** | №14 S2-04 (superseded) |
| 42 | When switching DNS, first reload dnsmasq, then verify the actual new DNS path; restart only as a last resort | §8 | [У]; **superseded U9** | №14 S2-05 (superseded), №23 W-10 |
| 43 | Blocking client DoH/DoT: intercept ordinary DNS at the router, block DoT TCP/UDP 853 and known DoH endpoints where practically possible; do not promise absolute blocking of DoH over 443 | §8 | [У]; **superseded U9** (no DNS interception or filtering) | №19 §7 (historical), №21 N-6 |
| 44 | FakeDNS is deferred | §8 | [У]; **superseded U9** (no such function) | №22 (deferred, historical) |

## 7. UDP and Quick Block (spec §9) — **SUPERSEDED U9**

| № | Decision | Spec | Status | Where recorded |
|---|---|---|---|---|
| 45 | Mode 1 Controlled: the user specifies UDP ports/ranges through the VPN; DIRECT stays DIRECT, BLOCK stays BLOCK; PROXY goes through Xray only for allowed ports, the rest of UDP is blocked, **without DIRECT bypass** | §9 | [У]; **superseded U9** (three UDP modes removed) | №18 §5/§6 (current UDP model) |
| 46 | Mode 2 Block all UDP: client UDP is blocked; exceptions — DNS and explicitly defined essential system traffic | §9 | [У]; **superseded U9** | №18 §5/§6 |
| 47 | Mode 3 All UDP through VPN: PROXY UDP through Xray, DIRECT directly, BLOCK blocked | §9 | [У]; **superseded U9** | №18 §5/§6 |
| 48 | Quick Block is a separate emergency block; it does not change the saved mode and port list; switching it off restores the previous configuration | §9 | [У]; **superseded U9** (no Quick Block) | №11 §3 (historical), №12 §3.1 |
| 49 | Always DIRECT bypasses UDP settings and Quick Block | §9 | [У]; **superseded U9** in the Quick Block part; Always DIRECT outranks the UDP allowlist | №18 §4 |
| 50 | If the server does not support UDP or support is unconfirmed — the selectors are disabled, the saved settings remain, there is no automatic DIRECT bypass; QUIC UDP/443 obeys the chosen UDP policy; ports and ranges — with validation | §9 | [У]; **superseded U9**: UDP is DIRECT-by-default + allowlist; QUIC follows the same rule | №11 §3 (historical), №13 §4.1 |

## 8. Devices (spec §10)

| № | Decision | Spec | Status | Where recorded |
|---|---|---|---|---|
| 51 | The device identifier is the MAC; discovery sources: DHCP leases, ARP/neigh, Wi-Fi association, bridge FDB | §10 | [У]; **refined by D-17/D-20 (2026-12-20)**: deterministic discovery contract in `analysis/11` §7; MAC is the identity | №11 §7, №13 §4.4, №14 §1.8 |
| 52 | Offline devices are preserved; MAC randomization may create a new entity, automatic merging is forbidden; a device that has never appeared on the network cannot be discovered | §10 | [У]; **refined by D-17/D-19 (2026-12-20)**: offline records are retained indefinitely; neither automatic nor manual merging; a new MAC is a new record | №11 §7, №21 UR-12, №14 §1.8 |
| 53 | Manual MAC merge: show the records and settings, let the user choose the values to keep; define how history and statistics are merged. **U9:** there is no traffic statistics; the merge covers records and settings | §10 | **[У] historical; superseded by D-17 (2026-12-20)**: neither automatic nor manual MAC merging is supported | №13 §5.5, №14 §1.8 |
| 54 | Permanent modes: Follow common rules and Always DIRECT; Always DIRECT bypasses **all** user rules of the project and comes with a warning | §10 | [У]; **confirmed by D-17 (2026-12-20)**: exactly `follow` and `always_direct`; no profile assignment | №18 §4, №14 §1.8 |
| 55 | Renaming: the user label takes precedence over the DHCP hostname; the original name, MAC, internal ID, rules, groups, statistics and history are preserved. **U9:** no statistics | §10 | [У] for label precedence; **groups and merge wording superseded by D-17 (2026-12-20)**: rename preserves MAC and persisted settings; no groups | №13 §4.4, №14 §1.8 |
| 56 | Device groups: user-defined, manual membership, a device belongs to exactly one group; groups are for sorting, filtering and bulk management, **without their own routing rules in v1** | §10 | **[У] historical; superseded by D-17 (2026-12-20)**: device groups are excluded from v1 and Phase 5 | №13 §4.4, №22 §1/§5, №14 §1.8 |
| 57 | Bulk management: select several devices, move to a group and supported bulk changes through Dry Run, dependency checks and audit; assign an existing user profile to a device and remove the assignment (Always DIRECT outranks the profile); temporary DIRECT for 5/15/30/60 minutes or indefinitely with a timer and audit as an overlay, not a third mode; inactive devices are preserved, 90 days — cleanup candidates, tombstone 30 days, entities with assignments/rules/dependencies are not deleted | §10 | **[У] historical; superseded by D-17/D-18/D-19 (2026-12-20)**: no bulk/group/profile assignment; Temporary DIRECT is finite 1/6/12/24 hours with absolute UTC expiry and no indefinite option; offline records are retained indefinitely with no cleanup or tombstone | №11 §7, №13 §5.5, №20 §6, №14 §1.8 |

## 9. Blocklists (spec §11) — **SUPERSEDED U9: the function does not exist**

| № | Decision | Spec | Status | Where recorded |
|---|---|---|---|---|
| 58 | Blocklists is a managed subsystem inside the existing Routing tab; do not create an eighth main tab; Blocklists does not become an independent owner of nftables or a competing routing system | §11 | [У]; **superseded U9** (subsystem excluded) | №19 §1/§3 (historical), №18 §6 |
| 59 | Sources: import from a URL and local files, common text formats of domain lists; categories: advertising, trackers, malicious domains, phishing, user-defined; independent enabling of sources and categories; merging sources of one category with deduplication and **preservation of the origin** of each entry; separate storage of external sources and user rules | §11 | [У]; **superseded U9** | №19 §2 (historical), №13 §4.7 |
| 60 | Update validation: HTTP response, content, format, syntax, empty responses, suspicious changes, maximum size and entry count; intersections with the Whitelist and system exceptions; comparison with the previous version and detection of mass additions/removals and sharp category changes; on a critical anomaly — do not apply automatically, request manual confirmation | §11 | [У]; **superseded U9** | №19 §4 (historical) |
| 61 | Apply atomically only after successful validation; keep the previous working version; automatic rollback on a technical error and manual rollback after a bad result are mandatory | §11 | [У]; **superseded U9** | №19 §4/§5 (historical), №20 §7 |
| 62 | Change history by domain and source, a compact diff journal, search, filters, CSV/JSON export, manual restoration of the previous version through Dry Run | §11 | [У]; **superseded U9** | №19 §5 (historical) |
| 63 | A separate Whitelist by domain and subdomain, temporary and permanent exceptions; the Whitelist lifts **only** blocking from external lists and does not bypass user BLOCK rules or system restrictions; diagnostics show the blocking source and allow adding the domain to the Whitelist | §11 | [У]; **superseded U9** | №18 §6, №19 §6 (historical) |
| 64 | A system list of critical domains/addresses protects DNS bootstrap, VPN Manager resources, updates and recovery; system exceptions cannot be deleted through LuCI; the list is minimal, justified and documented | §11 | [У]; **superseded U9** | №19 §6 (historical), №21 OQ-05 |
| 65 | Temporary disabling of external blocking for a device: 5/15/30/60 minutes or indefinitely, with a timer, audit and automatic restoration; do not change Follow common rules / Always DIRECT and do not bypass a user BLOCK | §11 | [У]; **superseded U9** | №20 §6 (historical), №13 §5.5 |
| 66 | A single analysis of intersections of external lists with user rules, the Whitelist and system exceptions; show the source of each rule and the actual result taking order and priorities into account, warn before applying; source metadata (name, author, description, last successful update date, activity, entry count, dynamics, errors); a trust rating (trusted/normal/limited) does not change routing; false-positive analysis without declaring a domain safe. Statistics: DNS blocks, category, source, top domains, periods now/day/7/30 days, export; the number of DNS BLOCK answers must not be presented as the number of prevented connections; detailed collection is switchable. A panel inside Routing (overview, categories, sources, updates, statistics, history, rollback, conflicts, false positives, Whitelist, system exceptions, settings, emergency disable); fully disabling external lists — with confirmation, state in Overview, audit and quick restoration; user BLOCKs and system restrictions keep applying. Individual category sets for devices and groups — warn about accuracy limits (cache, DoH/DoT, multiplexing); control entry count, RAM, CPU, load/update/apply time, warn before heavy operations, postpone updates under high load, do not delete lists automatically to save memory, determine limits by measurement | §11 | [У]; **superseded U9** | №19 (as a whole, historical), №22 (classes), №21 N-2/N-3 |

## 10. Diagnostics, statistics, audit (spec §12)

| № | Decision | Spec | Status | Where recorded |
|---|---|---|---|---|
| 67 | External service checks are configurable, separately for DIRECT and PROXY, with throttling; one failed test does not cause failover and does not change routing. Device diagnostics shows the effective policy, reason, profile, rules, Always DIRECT, UDP, DNS, errors, statistics and warning history; information only. **U9:** DNS, statistics and history are outside the model; the effective policy view remains | §12 | [У] (partly superseded U9) | №11 §12, №12 §3.11 |
| 68 | Device statistics: inbound/outbound, DIRECT/PROXY/BLOCK, speed and cumulative volumes, periods now/day/7/30 days — only if the measurements are reliable; detailed collection is switchable. Storage: hourly 48 h, daily 30 days, older — aggregated; preserve across a reboot with flash control; CSV/JSON export on user request | §12 | [У]; **superseded U9**: traffic statistics are excluded (№13 §8.3) | №13 §8 (historical), №19 §8 |
| 69 | System journal RAM-first in `/tmp`; detailed events 30 days, important ones up to 90 days; size limit, rate limiting, rotation; do not record secrets | §12 | [У+]; **superseded U9**: replaced by the O-2 log model (three rotated files, 1 MB, one compressed copy, no 30/90-day RAM ring) | №13 §9 (historical), №20 §8 (current: №20 §7) |
| 70 | Settings audit: old/new value, time, setting, source (LuCI/import/automatic/recovery), result; mask secrets. Undo for safe changes with dependency checks; a critical automatic rollback — separately | §12 | [У] (preserved under U9; §13 §8.2) | №13 §8.2, №12 §3.9b |
| 71 | Anomaly detection by thresholds (device traffic, connection count, BLOCK, reconnects, DNS): explain the cause, do not block and do not change routing automatically. Notifications only inside VPN Manager: Overview, status indicator, Diagnostics and event log; no Telegram/push/system popups in v1 | §12 | [У]; **superseded U9**: there is no event log, no statistics and no threshold monitoring; only the status and diagnostics surface remains | №11 §12, №22 (historical) |

## 11. Reliability and configuration management (spec §13)

| № | Decision | Spec | Status | Where recorded |
|---|---|---|---|---|
| 72 | JSON configuration; writing through a temporary file, validation, atomic replacement; schema version and migrations; protection against concurrent writes. Corrupted configuration: restore the last valid copy; if there is none — safe mode, **do not invent a policy** | §13 | [У] | №13 §2/§11, №20 §9 |
| 73 | On reboot restore the last saved user intent and **do not enable the VPN if the user deliberately disabled it**. If WAN/DNS are not ready — the daemon starts and repeats checks, does not declare the VPN active before the dependencies are ready; PROXY must not silently fall to DIRECT | §13 | [У] (preserved; DNS readiness is now Xray/DNS availability, not project DNS policy) | №10 §5, №20 §1/§9 |
| 74 | Monitor RAM, CPU and conntrack; under load postpone optional tasks, limit parallelism, warn. Do not kill Xray and system services arbitrarily, do not flush all of conntrack, do not change sysctl automatically | §13 | [У]; **superseded U9**: resource monitoring (RAM/CPU/conntrack) is excluded from v1; conntrack remains diagnostics-only (D-11) | №5 D-11, №11 §12 |
| 75 | Optimistic configuration locking: the daemon validates the client version, a stale write is rejected with a request to refresh the data | §13 | [У] | №12 §7, №13 §4.1 |
| 76 | Dangerous operations: a change plan, consequences, confirmation, result verification and audit; Dry Run uses the same validator as the real apply, without side effects. Maintenance Mode is an explicit user mode: it preserves configuration and policy, restricts ordinary operations and on exit checks daemon/Xray/DNS/policy; by itself it does not disable the VPN and does not clean rules. The overall status is computed from real components: normal, connecting, partial failure, critical error, disabled by user, maintenance. Adaptive UI refresh per Q-9: `vpnmanager.status` and `vpnmanager.operation.status`, critical status 2–5 s, components ~5 s (values to be verified on hardware), without parallel duplicate requests, and with a full status request after connectivity is restored; the former resource-monitoring (5–10 s) and secondary-statistics (30–60 s) intervals are **superseded** — v1 has no resource monitoring and no statistics block. **U9:** the UI polls per Q-9 with adaptive frequency and exactly six tabs; there is no secondary statistics block | §13 | [У] (Maintenance preserved; status surfaces and polling per Q-9) | №20 §5/§10, №11 §13, №12 §3.1, №52 §5.5 |

## 12. Backup, updates, security (spec §14)

| № | Decision | Spec | Status | Where recorded |
|---|---|---|---|---|
| 77 | An automatic backup before critical changes and manual backup/export; a limited number of copies, **do not delete the only working one**; the backup is unencrypted — decided, with an explicit warning about secrets; validate the schema and integrity before restoring; do not include Geo files; determine the state of profiles with missing Geo without silently changing routing | §14 | [У] | №5 D-10, №13 §7 |
| 78 | Secrets in JSON with mode 600 and owner root, temporary files 600 — this protects against unprivileged users, not against root compromise. Self-update: preflight, compatibility, backup, installation, daemon/config/health verification, rollback of binaries, data and migrations; do not change settings silently. Package trust in v1 — the official project source, verification of version/architecture/available integrity; mandatory digital signature/provenance deferred, document the risk. Diagnostic export — manually only, with a preview, excluding/masking passwords, tokens, UUIDs, keys, sensitive IPs, domains and identifiers; access only for OpenWrt admin/root, rpcd ACL + repeated authorization in the daemon; no role model is needed in v1 | §14 | [У] | №13 §7, №11 §12, №21 R3-05 |

## 13. UI and navigation (spec §15)

| № | Decision | Spec | Status | Where recorded |
|---|---|---|---|---|
| 79 | Keep seven main tabs: 1 Overview, 2 Subscriptions & Servers, 3 Devices, 4 Routing (profiles, rules, UDP, router traffic, Blocklists, routing diagnostics), 5 DNS, 6 Diagnostics, 7 System | §15 | [У]; **superseded U9**: exactly six tabs — Overview, Subscriptions & Servers, Devices, Routing, Diagnostics, System (no DNS tab, no Blocklists, no Quick Block) | №11 §13 (current), №19 §9 (historical) |
| 80 | A permanent top status on all tabs, compact/collapsible on mobile; one source of truth for each setting (status and read-only data may be repeated, control elements only in one place); Quick Block — one state and one control element available globally. **U9:** Quick Block is removed; the single-source-of-truth rule and the top status remain | §15 | [У] (Quick Block superseded) | №11 §13 |
| 81 | Show Saved / Applied / Pending reconnect; before interrupting work — a warning; show a time estimate only after measurements on the AX3000T; keep an audit trail | §15 | [У] (preserved) | №10 §5, №12 §3.1 |

## 14. Assignment boundaries and process (spec §1, §2, §16, §19, §20) — control, not architecture

| № | Decision | Spec | Status | Where recorded |
|---|---|---|---|---|
| 82 | The assignment is documentation update only: no code, refactoring, build, package installation, router commands, changes to UCI/nftables/routes/DNS/IPv6/sysctl/services, no running W-01…W-10 without a separate plan and permission, no changing/deleting/moving the old project on Happ deeplinks; an approved decision cannot be changed without agreement, a recommendation does not automatically become a requirement; changes — in the `architecture` branch, without pushing to main and without a merge, publication only after agreement, no secrets in Git | §1, §2, §16, §19, §20 | [У] (historical process constraints of that assignment; the current branch and commit rules are set by the current assignment) | №15 §7, №23, the report at the end of the work |

---

## 2. Completeness check

| Check | Value |
|---|---|
| Total decisions in the registry | **82** |
| Specification sections covered | §1–§21 (architectural — §3–§15; process — §1, §2, §16, §19, §20) |
| Decisions added by the agent | **0** (all wordings come from the specification) |
| Decisions changed by the agent | **0**; №11, №16, №33, №69, №70 were only refined by newer decisions of the same specification, which is marked [У+] |
| Wave 1 decisions (D-01…D-14) revoked | **1 partially**: the IPv6 part of D-01 (detection + guard) is replaced by decision №11; D-02…D-14 apply (D-02, D-03 and D-09 are partially superseded by U9, see №14 §9) |
| Decisions whose numbering requires reconciliation | **all 82** — OQ-02 closed 2026-11-24 (variant B): the numbering is accepted as a working reference system; the transcript is absent and no reconciliation was performed (see §4) |
| Article-by-article numbering 1–82 in the primary sources | **not found** in specification v1.0, in Q-01…Q-13, or in document №5 (D-01…D-14) |
| Decisions not fully integrated | none; implementation limitations — №21 (N-1…N-8, R3-xx) |

### 2.1 Owner decision after the №1–82 wave

| № | Decision | Date | Status | Where recorded |
|---|---|---|---|---|
| 83 | Extend D-04 to Hysteria2 as the fourth v1 protocol and approve Xray JSON import only as parse → validate → preview → confirm → typed server model → persistence → compiler conversion. Hysteria2 uses `hysteria2://` / `hy2://` and the pinned Xray `protocol: hysteria` version 2 with the Hysteria transport and TLS. Arbitrary Xray JSON execution, system-section import, outbound chaining and a generic configuration editor remain forbidden. | 2026-12-14 | [У] | №14 D-04, №17 REQ-173…REQ-180, №22 §1/§5, №134 report |

## 3. Correspondence of decision waves

| Wave | Source | Decisions | Status after actualization |
|---|---|---|---|
| Wave 1 | Q-01…Q-13 (2026-11-22) | D-01…D-13 | Apply; the IPv6 part of D-01 is replaced by decision №11 |
| 1a | Stage 1/2 (2026-11-22) | D-14 | Applies, confirmed by spec §7 and §13 |
| Wave 2 | specification v1.0 (this assignment) | №1–82 | Apply; on a conflict wave 2 takes priority as the newer one; the U9 decisions narrow the scope further (§5, §6, §7, §9 and individual rows are superseded) |
| Design (agent) | stages 2–3 | S2-01…S2-19, S3-01…S3-12 | Remain proposals until approved; see №14 (partially superseded by U9) |

**Priority rule:** on a discrepancy between documents the newer approved decision applies; an agent's design decision yields to any approved one. No conflict is resolved by the agent on its own — see №21.

---

## 4. Numbering reconciliation against the primary sources (second review, 2026-11-23)

All primary sources available in the working folder were checked:

| Source | What it contains | Numbering | Usable for reconciling №1–82 |
|---|---|---|---|
| specification v1.0 "Unified technical specification for the agent" | consolidated decisions by section §3–§15, process constraints §1–§2, §16–§21 | no article numbers; only the declared volume "№1–82" | **no** — the sections are there, the numbers are not |
| "Approved decisions Q-01–Q-13" (2026-11-22) | 13 wave 1 decisions | Q-01…Q-13 | **no** — different numbering and different composition |
| Document №5 (revision 2026-11-22) | D-01…D-14, T-01…T-14 | D-xx / T-xx | **no** — different numbering |
| Approval transcript №1–82 | — | — | **absent from the folder** |

**Reconciliation conclusion:** it is impossible to match registry rows to the original numbers — there is nothing to reconcile against. Therefore:

1. Numbers 1–82 in №16 and in all cross-references are declared **local row identifiers of the registry**, not original decision numbers.
2. Statements such as "all 82 original numbers confirmed" are **not made** and must not appear in the documents.
3. For precise references the specification section and the verbatim wording are used; the number is only an auxiliary pointer to a row of №16.
4. The decision wordings were not changed: every row still corresponds verbatim to the specification text; only the interpretation of the number changed.
5. References to "decision №33" were replaced by "spec §7 (verbatim)" in №17, №20, №21; references to №11 and №14 were refined similarly — they point to the specification section (§5) as the primary source.

**OQ-02 — CLOSED 2026-11-24, variant B.** The owner accepted the restored numbering №1–82 as a working reference system. Mandatory caveats: the numbering was restored from the available documents; the original transcript is absent from the folder; no reconciliation against the transcript was performed; the numbers are used as working decision identifiers; if the transcript is found, a separate reconciliation is permitted; correcting the numbering must not automatically change the content of approved decisions. The numbering **is not considered confirmed by the original transcript**. Historical variants (a)/(c) and the agent's recommendation are kept only as history (№21 §4).
