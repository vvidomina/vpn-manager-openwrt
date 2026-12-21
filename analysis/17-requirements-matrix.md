# Document 17. Requirements Matrix, Dependencies and Acceptance Criteria

**U9 actualization (26.11.2026, revision 2).** Sections §3–§5 and §7 have been replaced: custom failover, DNS Manager, Quick Block/three UDP modes and Blocklists are not implemented in U9. Statistics, the general event log, analytics export and resource monitoring have additionally been removed (REQ-092…REQ-095, REQ-098, REQ-102). The router-traffic requirement received the active ID **REQ-165**; the previous revision REQ-035 remains superseded. The superseded registry is §15; active U9 requirements are §16. IDs of previous requirements are not reused or renumbered.

Date: 22.11.2026
Basis: specification v1.0 §18.8 (requirements matrix) and §19 (acceptance criteria); decisions No. 1–82 (Document 16).
Statuses: **[У]** approved, **[П]** proposed by the agent, **[Т]** requires measurement/test, **[О]** open question.
Scope class: **v1** — mandatory; **lite** — reduced implementation; **meas** — after measurements; **defer** — deferred (Document 22).
Stages follow specification §16: 0 actualization, 1 skeleton (daemon + LuCI, without real network functions), 2 local development/emulation, 3 controlled network functions, 4 tests on AX3000T.

---

## 1. Platform, boundaries, ownership

| ID | Requirement | Source | Module | Dependencies | Acceptance criterion | Stage | Class |
|---|---|---|---|---|---|---|---|
| REQ-001 | Target environment: OpenWrt 25.12.6, APK, aarch64_cortex-a53, fw4/nftables, rpcd+libubus, LuCI without Lua | No. 1 | package | — | Package builds and installs on AX3000T; no Lua dependencies | 1 | v1 |
| REQ-002 | Account for RAM/CPU/overlay/`/tmp`/conntrack/flowtable; estimates only by measurement | No. 2 | Core | W-02, W-03, W-09 | Measurements recorded; limits in configuration match measured values | 4 | meas |
| REQ-003 | Do not assume `jq`, `python3`, `openssl` CLI, `iptables`, `https-dns-proxy` | No. 3 | all | — | `grep` over package dependencies finds none of these utilities | 1 | v1 |
| REQ-004 | One daemon — single source of truth for configuration and state | No. 4 | Core | — | No second process writing state; review + restart test | 1 | v1 |
| REQ-005 | LuCI does not execute shell commands and does not control policy directly | No. 5 | LuCI | REQ-006 | No shell calls in JS; all actions are ubus methods | 1 | v1 |
| REQ-006 | ubus/rpcd is the only channel; ACL + repeated authorization in the daemon | No. 6 | API | — | No TCP/UDP listeners; methods protected by ACL; direct calls bypassing ACL are rejected | 1 | v1 |
| REQ-007 | Policy Manager is the sole owner of nft/fwmark/ip rule/ip route | No. 7 | Policy | REQ-004 | Inventory shows one writer; foreign rules are only read | 3 | v1 |
| REQ-008 | DNS is the router's/OpenWrt's standard DNS for all devices; no own DNS subsystem | U9 (26.11.2026) | Policy | — | The application does not intercept or redefine DNS; no project DNS settings in the UI | 3 | v1 |
| REQ-009 | Xray does not own system policy | No. 9 | Xray | REQ-007 | No TProxy/iptables emulation in the Xray configuration; routes are set by Policy | 3 | v1 |
| REQ-010 | v1 processes user VPN traffic only over IPv4 | No. 10 | Policy | — | No IPv4 policy applied to IPv6 addresses; no project IPv6 chains | 3 | v1 |
| REQ-011 | The IPv6 bypass risk is accepted; IPv6 subsystem and settings are not changed; IPv6 Guard/detection is not implemented | No. 11–14 | — | — | The project does not write to `network`/`dhcp` for IPv6; the risk is recorded in documentation (no mandatory IPv6 warning in the v1 UI) | 0 | v1 |
| REQ-012 | Read-only inventory of tables/fwmark/ip rule before assignment; free values are proposed | No. 15 | Policy, preflight | W-02 | Inventory report before first apply; conflict blocks apply | 3 | v1 |
| REQ-013 | No kernel-object set is considered atomic; sequence, intermediate states, anti-leak and rollback are described | No. 17 | Transaction | — | Every phase has a state and rollback; test of interruption at every phase | 3 | v1 |
| REQ-014 | Caller identity: only a valid rpcd SID in `ubus_rpc_session` (SID-only); SID is required for HTTP and local CLI; without SID — refusal, including local root; UID/GID, `SO_PEERCRED`, `UBUS_ATTR_USER`/`UBUS_ATTR_GROUP` and `req.acl.*` grant no authority; the Go daemon checks permissions itself; `user`, `username`, `actor`, `uid` fields in JSON are ignored; no additional daemon token is introduced (**OQ-11 closed 24.11.2026, variant A; W-11 PASSED 12/12 — No. 69 §17.4**) | No. 9 (specification §4), OQ-11 decision | API | W-11 PASSED (12/12, 50/0/0, 13 objects/48 methods); L-2 (login with ACL file) remains [Т] | A method without SID/with another session is rejected; local root without SID is rejected; UID and peer credentials do not raise rights; the `user` field does not affect authorization; no silent fall-back to a weaker scheme on unreliable identity transfer | 1 | v1 |
| REQ-015 | System UCI zones — read-only only; writing is forbidden | No. 9 | all | — | Diff of `uci show` before/after work does not change | 3 | v1 |

## 2. Subscriptions, servers, profiles

| ID | Requirement | Source | Module | Dependencies | Acceptance criterion | Stage | Class |
|---|---|---|---|---|---|---|---|
| REQ-020 | One active subscription; multiple servers inside it | No. 18 | Subscription | — | A second subscription is not active at the same time; status is unambiguous | 3 | v1 |
| REQ-021 | Server selection is separated from subscription selection; servers and profiles are independent entities | No. 19 | Subscription, Profile | — | Changing the server does not change the subscription and vice versa | 3 | v1 |
| REQ-022 | Profile priority: assigned user profile → subscription profile → no profile; Always DIRECT above DIRECT/PROXY profile rules | U9 (26.11.2026) | Profile, Device | REQ-063, REQ-154 | Matrix of profile combinations; Always DIRECT above subscription profile and user profile | 3 | v1 |
| REQ-023 | Profiles are independent of subscriptions and survive subscription/server deletion and update | No. 21 | Profile, Storage | — | Deleting a subscription does not delete any profile; server assignments are removed | 3 | v1 |
| REQ-024 | Internal server ID (`srv_id`) serves only as a reference to a server in the current set; on a successful subscription replacement the set and IDs are recreated; `identity_fields` and `credential_fingerprint` are not used; for override preservation only an exact comparison of the normalized connection configuration within the current update is allowed (No. 13 §3.1) | U9 (26.11.2026); replaces OQ-03 in the matching part | Subscription, Storage | — | Subscription update requires no global matching; no fingerprint is stored between versions | 3 | v1 |
| REQ-025 | Global matching of servers between subscription versions and automatic transfer of assignments and priorities is not performed; the only exception is exact comparison of the selected server's configuration for override preservation (REQ-133) | U9 (26.11.2026); **superseded**: previous matching algorithm cancelled | Subscription | REQ-024, REQ-133 | Successful update replaces the set atomically; references to disappeared IDs are rejected | 1 | v1 (description) |
| REQ-026 | Restricted JSON: ≤1 provider profile, immutable; creation/copy/import/edit/switch/rename/manual assignment forbidden; Restricted forbids switching **only the active profile**, but not the subscription (**OQ-10 closed 24.11.2026, variant A**) | No. 24–25, OQ-10 decision | Profile, API | format indicator [Т] | Attempt to change a provider profile or switch a profile → `VM_ERR_FORBIDDEN`; subscription switching is allowed; the UI explains the unavailable reason | 3 | v1 |
| REQ-027 | Provider DnsHosts are ignored; tunnel DNS fields do not override global DNS | No. 26 | Subscription, DNS | — | Import with DnsHosts does not change DNS policy; event in the log | 3 | v1 |
| REQ-028 | A profile requiring missing Geo data (for example after restore without Geo) receives `Invalid` status with a warning and reason; Geo rules are not silently excluded; the profile is not applied until Geo is present; after Geo is restored — revalidation; the last working network policy is preserved; automatic PROXY→DIRECT is forbidden (**OQ-12 closed 24.11.2026, variant A**) | OQ-12 decision | Profile, Storage, UI | — | Restore without Geo does not change routing unnoticed; the profile is marked `Invalid`, warning visible; after Geo is added the profile is revalidated. Task 144: the API presents such a profile as `invalid`; activation returns `VM_ERR_NOT_FOUND` with the asset name and expected path; profiles without geo rules remain usable; geodata delivery/update is a later Roadmap item with an unassigned phase | 3 | v1 |
| REQ-173 | v1 parses URI/share links for VLESS, VMess, Trojan, `hysteria2://` and `hy2://`; every supported connection parameter survives parse → typed model → persistence → compiler; unsupported or ambiguous parameters are rejected with a reason, never silently dropped | D-04 extension, 14.12.2026; No. 14 §14 | Subscription, Xray Manager | REQ-174 | Positive and negative URI fixtures for all four protocols; `spx`, VLESS encryption, Vision UDP443 flow, gRPC authority/multiMode, XHTTP mode, HTTPUpgrade, mKCP, Hysteria2 auth/TLS/ECH/pin are preserved or explicitly rejected | 3 | v1 |
| REQ-174 | Xray JSON import accepts one outbound, an outbound array or a full configuration with `outbounds`; expands every `vnext` endpoint/user and every Trojan server; ignores system sections with a visible warning; known system outbounds are skipped; unknown proxy outbounds and unsupported connection-affecting fields are rejected | D-04 extension, 14.12.2026; No. 14 §14 | Subscription | REQ-173 | Fixtures cover multi-endpoint, multi-user, full configuration, duplicate keys, deep nesting, oversized input, unknown protocols, `proxySettings`, `sendThrough`, mux, sockopt and unsupported TLS fields; no system section enters the model or generated configuration | 3 | v1 |
| REQ-175 | Xray JSON import uses a non-mutating preview and one-shot confirmation bound to the authorized rpcd SID, whether the document is pasted, fetched from a URL or read from a file; `add` rejects every fetched Xray JSON shape without writing product state; a confirmed Xray JSON import is static and persists no URL/file update source or raw JSON; previews expire after 5 minutes, are never persisted, survive no daemon restart and cannot be reused; partial import requires explicit confirmation | No. 12 §3.4; D-05; Tasks 136–137 | API, Subscription, UI | REQ-174 | Preview and cancel leave `servers.json`/`subscriptions.json` unchanged; `add` over URL/file JSON leaves servers, subscriptions, settings and assignments unchanged; confirm imports exactly the previewed set and clears the source; `update` of a confirmed JSON import starts an asynchronous operation and returns its `op_id`; the operation fails with `VM_ERR_VALIDATION`, is observed through `vpnmanager.operation.status`, and performs no fetch or mutation; ordinary URI subscriptions keep their source and update; foreign SID, reuse, expiry and restart are refused; no credentials appear in preview, report or logs | 3 | v1 |
| REQ-176 | The typed `Server` model carries all supported protocol and transport fields; `servers.json` gains additive optional fields without a schema-version increment because legacy records load with documented zero defaults; a failed write preserves the previous files | No. 13 §3; D-09 | Subscription, Storage | REQ-173 | Round-trip persistence tests cover every new field; legacy records load; secrets remain protected; API views expose no credentials | 3 | v1 |
| REQ-177 | The Xray compiler generates VLESS, VMess, Trojan and Hysteria2 from typed data only; Hysteria2 uses `protocol: hysteria`, `settings.version: 2`, `streamSettings.network: hysteria`, `security: tls`, `tlsSettings` and `hysteriaSettings.version: 2` with `auth`; output is deterministic and contains no imported system section | D-15, D-04 extension; No. 18 §7 | Xray Manager | REQ-176 | Compiler fixtures for every supported transport/security combination are accepted by pinned Xray `v26.11.9` `run -test`; static invariants reject unsupported combinations and missing mandatory fields before Xray starts | 3 | v1 |
| REQ-178 | Unsupported protocol/transport/security combinations, arbitrary routing/DNS/API/logging/policy sections, outbound chaining, listeners, `allowInsecure`, Hysteria obfs and multi-port hopping are rejected; they are not converted, ignored or weakened | D-04 extension; No. 22 §5 | Subscription, Xray Manager | REQ-173, REQ-174 | Negative fixtures fail closed with a non-secret reason; no `allowInsecure`, inbound or routing input reaches the generated configuration | 3 | v1 |
| REQ-179 | LuCI exposes the existing source inputs plus a pasted or selected Xray JSON file, preview, ignored sections, rejections, cancel and confirm; RPC failures are shown as errors, not empty success; no raw Xray editor or unsupported setting is exposed | D-05; No. 11 §13 | LuCI | REQ-175 | Sandbox and artifact checks cover preview, partial confirm, cancel, expiry/error and credential absence; the ACL grants only the registered methods | 3 | v1 |
| REQ-180 | Host evidence for Task 134 separates `Implemented`, `Host-verified`, `Build-verified` and `Target-verified`; pinned-Xray configuration validation is mandatory, target Hysteria2 verification requires explicit owner authorization | No. 23; No. 134 report | all | REQ-173…REQ-179 | `go test ./...`, race checks, static checks and `xray run -test` results are recorded; target status is BLOCKED when authorization is absent | 3 | v1 |

## 3. Server availability and states (U9)

**U9 actualization.** Custom failover has been removed. Availability is determined by the standard Xray Observatory; service states are No. 20 §2–§3.

**Superseded (not in force):** REQ-029, REQ-030, REQ-031, REQ-032, REQ-034, REQ-036 (custom failover, 2/3-failure thresholds, `server_health`, `last_working_server`, per-device `PROXY_FALLBACK_DIRECT`). REQ-033 is preserved in meaning (WAN separately from server) and reformulated below.

| ID | Requirement | Source | Module | Dependencies | Acceptance criterion | Stage | Class |
|---|---|---|---|---|---|---|---|
| REQ-130 | In the UI one strategy dropdown: “Random choice” (`random`, default), “Distribute in turn” (`roundRobin`), “By minimum ping” (`leastPing`), “`leastLoad` — selection by Xray's available estimate” (`leastLoad`); no ordered server priority list | U9 (26.11.2026); `leastLoad` label clarified 27.11.2026 (OQ-15, variant A) | Xray Manager, UI | supported Xray version [Т] | All four values are passed to the configuration; labels contain no internal identifiers; `roundRobin` is described as round-robin distribution; the `leastLoad` label does not promise load or server-stability measurement (scenarios 126–127) | 3 | v1 |
| REQ-131 | Observatory: `enableConcurrency: true`, `probeInterval: "300s"`, `probeUrl`; `subjectSelector` covers only subscription server outbound | U9 (26.11.2026) | Xray Manager | Xray version [Т] | Configuration passes `xray -test`; foreign outbound are not captured; 300 s described as a pause after a set of probes | 3 | v1 |
| REQ-132 | `direct_on_failure` is a global setting, default `true`; when `true` `fallbackTag` = DIRECT, when `false` = `blackhole`; fail-open and implicit fallback to default outbound are forbidden | U9 (26.11.2026) | Xray Manager, Settings | `fallbackTag` in the target version [Т] | When `false` no VPN-intended traffic exits to DIRECT; Always DIRECT, UDP DIRECT and router traffic are not captured by the balancer rule | 3 | v1 |
| REQ-133 | Manual selection of one server is an override: immediate apply, balancer restricted to the selected server, no trying the rest; if unavailable — `fallbackTag`. The override is implemented by **narrowing the balancer `selector`** to the pinned server's tag; Xray runtime override (`SetOverrideTarget`) is not used because it bypasses `fallbackTag` (No. 18 §7.4.1). After a successful subscription update the override is preserved if the selected server is found in the new set by exact match of the normalized connection configuration, and is reset to `auto` only when it disappears | U9 (26.11.2026; clarified 26.11.2026, U9-14; mechanism — U9-H1) | Xray Manager, Subscription, UI | REQ-132 | The UI shows whether automatic mode is active or a server is pinned; if the server remained in the subscription — override preserved; if it disappeared — `auto` mode; in the configuration `selector` contains only the pinned server, `SetOverrideTarget` is not called (scenario 109) | 3 | v1 |
| REQ-033 | WAN L3/link/default route are checked separately from server availability; on WAN loss servers are not treated as guilty | No. 30 (preserved) | Core, Diagnostics | — | `WAN_DOWN` has priority over `FALLBACK_*`; no mass “all servers dead” | 3 | v1 |
| REQ-165 | The router's own traffic is not intercepted by the VPN application and uses OpenWrt's standard routing; verification is read-only only, without changing UCI, `network`, `firewall`, routes or DNS on the router | U9 (26.11.2026); replaces the previous revision of REQ-035 | Policy, Xray Manager | — | A read-only audit records that local router connections (subscription, probe, tunnel's external connection, DNS upstream) do not enter interception or the balancer; if entry is found implementation stops until a separate decision | 4 | v1 |
| REQ-166 | Fail-closed invariants of `FALLBACK_BLOCK` (G1–G7, No. 18 §7.3.1): final catch-all rule in `balancerTag`, absence of a DIRECT rule for VPN-intended traffic, non-DIRECT default outbound, `selector` exactly from subscription servers without prefix collisions and without DIRECT/`blackhole`/technical outbound, `fallbackTag=blackhole` when `false` and existence of an outbound with that tag | U9-H (26.11.2026; checks G3–G5 clarified U9-H1) | Xray Manager, Policy, Diagnostics | REQ-132 | Mandatory static checks of the generator: G3 (scenario 113), G4 accounting for tag prefix matching (114), G5 including outbound existence (115), G1–G2 (101); when `false` no intercepted VPN-intended stream exits to DIRECT; `xray -test` passes. After implementation these checks become unit tests of the generator | 3 | v1 |
| REQ-167 | DNS remains outside Xray and outside `FALLBACK_BLOCK`: the router's standard DNS keeps working when all servers are unavailable; the application does not claim DNS blocking or promise name hiding | U9-H (26.11.2026) | — (boundary), UI | REQ-140, REQ-132 | Scenario 102: VPN traffic blocked, DNS responses arrive; no UI text asserts DNS blocking | 3 | v1 |
| REQ-168 | Xray state observability (OQ-14, variant B): the only source of outbound data is local gRPC `ObservatoryService.GetOutboundStatus`; listener only on `127.0.0.1`; only `ObservatoryService` in `api.services`; `metrics`, `/debug/vars` and an HTTP listener are not used; access from LAN/WAN is forbidden; no new external application API is created. `servers` are published as received observations with freshness; `fallback` is published only as a computed derived state with an explicit mark, not as a direct observation | U9-H (26.11.2026); OQ-14 closed 27.11.2026 (variant B) | Core, Xray Manager, UI, Diagnostics | REQ-130, REQ-132 | `status` distinguishes absence of results, API call error with Xray running, and engine start/stop failure; listener creation error is treated as start failure (`ENGINE_DOWN`), not `api_error`; no assertion about actual `fallbackTag` use; the listener is unavailable from LAN/WAN; local access recorded by fact (process owner, UID/GID, actual TCP/gRPC connection ability; TCP listeners have no file permissions), protection from local processes is not claimed; statically rejected are empty `api.tag`, empty `api.listen`, `localhost`, IPv6 and `0.0.0.0`, LAN/WAN address, unix socket, invalid port and a service list different from a single `ObservatoryService`; the `observatory` block is mandatory; RPC deadline is 2 s for the whole call without automatic retries; freshness is computed from `last_try_time` by the formula in No. 20 §7.2 (`TTL = T_cycle + grace`, with `N` and mode), mixed freshness by the rules of §7.2 items 1–7; `max_probe_time` is the calculated boundary of one probe's time, not a configuration field (in v26.11.9, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`, the HTTP client timeout is a 5 s implementation constant covering the whole request including TLS handshake; it is not a JSON configuration field), `probeInterval` is the effective one (v26.11.9 uses 10 s on zero; U9 sets 300 s explicitly); with `enableConcurrency: true` all outbound matched by `SubjectSelector` are probed in parallel, the interval is a pause after the complete set, and there is no three-probe limit or 3-attempt counter; `grace` approved as 2 s: up to 1 s covers second-level truncation of `last_try_time`, the remainder is margin for overhead; this is a design value not confirmed by target-build measurements; estimates are not presented as strict real-time guarantees; on unavailable API `observability=error` with code `unimplemented`/`deadline_exceeded`/`api_error`, not VPN failure; `engine_down` is a process state, not an API error code (scenarios 119–125, 131–143); technical checks remain [Т] | 3 | v1 |
| REQ-169 | Restart and recovery: one Xray instance, idempotent rules, preservation of `intent` and last-good, `interrupted` for interrupted operations, no automatic DIRECT on failure; uniqueness is ensured by stopping the old process before starting a new one, not by checking a free port (`SO_REUSEPORT`); a failed rollback to last-good for the same reason is not declared successful; `EMERGENCY_DIRECT` is enabled only by a separate explicit emergency action and is not a consequence of a failed rollback | No. 20 §8.1, §8.2 | Core, Policy | REQ-038 | Scenarios 107, 108, 131, 137: after restart no duplicate rules and no second process; on start failure and failed rollback to last-good — `DEGRADED/ENGINE_DOWN`, policy preserved, no unplanned DIRECT, `EMERGENCY_DIRECT` not set, last-good not declared working merely because the file was written (scenario 131 — bind-listener failure and repeated failure for the same reason) | 3 | v1 |
| REQ-170 | Allowlist-UDP has no DIRECT rule: on missing UDP support by the server there is no silent DIRECT; when all servers are unavailable `fallbackTag` applies | No. 18 §5, §7.3.1 | Xray Manager, Policy | REQ-151, REQ-132 | Scenario 106: behavior recorded, no leak to DIRECT | 3 | v1 |
| REQ-134 | Subscription auto-update: disabled by default; intervals 6 / 12 / 24 hours, default 24; first scheduled run is after the selected interval (immediate first request not approved), then standard `crond`; manual download is always available; the schedule is not shown in the UI; no own scheduler | U9 (26.11.2026; clarified 26.11.2026) | Subscription, UI | presence of `crond` [Т] | Setting survives reboot; after enabling there is no unplanned immediate request; after an error there is no retry loop. The managed entry is anchored to the enable minute plus one interval, a restart reuses the stored anchor, and `next_run` is derived from the same schedule (host tests, Task 104 audit correction; `crond` on the device remains W-15) | 3 | v1 |
| REQ-135 | Subscription update: a successful non-empty response atomically replaces the set; error, HTTP error, parse error and 0 servers preserve the previous set | U9 (26.11.2026) | Subscription, Storage | — | The previous set is used after an error; incomplete data is not applied | 3 | v1 |
| REQ-136 | Display the three approved VPN Manager logs (`vpnmanager.log`, Xray `access.log`, Xray `error.log`) read-only with fixed source names, `logLevel` with standard values, selection of 20/50/100 lines, and bounded retrieval; no arbitrary file browse; Task 146 adds the daemon application log writer and the Logs API/LuCI page | U9 (26.11.2026; **superseded part**: original “two Xray logs only, application log not shown” replaced by Task 146) | Xray Manager, UI | — | Exactly three fixed sources; system logging and application events are not an arbitrary file browser; `logLevel=none` disables both Xray journals; `vpnmanager.log` is written by `vpnmand` and readable only through fixed-source bounded API; Logs API and real-browser target checks **PASS** on AX3000T (16.12.2026, final `daf0d21` Test Build; `analysis/146` §7). Task 146 follow-up (17.12.2026, code commit `277cdd7`): user-visible timestamps use the shared `DD.MM.YYYY HH:mm:ss UTC±H[:MM]` format in the router timezone from `luci.getTimezones` active zone with explicit UTC fallback; raw Xray lines stay unchanged; real Chrome verified with browser timezone overrides (`analysis/146` §8). Corrective rotation timestamp fix (17.12.2026, code commit `19da809`): `logs.get_rotation.last_run` converts the router-local logrotate status wall clock through effective `/etc/TZ` POSIX timezone to the actual RFC 3339 instant; status `20:00` MSK returns `2026-12-16T20:00:00+03:00` and displays `20:00:00 UTC+3`; AX3000T API/real Chrome verified, regression tests pass (`analysis/146` §9) | 3 | v1 |
| REQ-137 | Rotation of the daemon journal and both Xray logs by standard `logrotate`: separate configuration, `daily` + `minsize` (not `size`), fixed 1 MB threshold for each file (O-2, 29.11.2026; not configurable), one compressed archived copy per file, `copytruncate`, without restarting Xray; loss of part of the records in the `copytruncate` window is not denied | U9 (26.11.2026; clarified 26.11.2026) | Package, Xray Manager | `logrotate` in the build, flash space [Т] | Rotation occurs no more than once per day and only when the threshold is exceeded; `size` is not used; both files rotate independently; global `logrotate.conf` is not changed; Xray keeps writing after truncation. Task 144: the package installs exactly one marked `/etc/crontabs/root` entry through standard `crond`, preserves unrelated entries, collapses duplicates, removes only the owned line, and reloads a running cron service. Task 146: `vpnmand` actually writes and keeps open `vpnmanager.log` across `copytruncate`, and the host logrotate and lifecycle checks cover the application log; target follow-up W-15 real rotation **PASS with limitations** (16.12.2026: archives verified, inode/`vpnmand` PID unchanged, API bounded, no restart; Xray stopped so its PID check N/A; first-run missing-state `daily` semantics documented; flash/RAM measurement and rotation while Xray runs remain open; `analysis/146` §7). Corrective rotation timestamp fix (17.12.2026, code commit `19da809`): logrotate status wall time is converted using the effective router `/etc/TZ` POSIX timezone to the actual RFC 3339 `get_rotation.last_run` instant; invalid/missing status behavior and `time.Local` fallback are preserved; AX3000T verification and report `analysis/146` §9 | 3 | v1 |
| REQ-138 | Manual log cleanup and a separate delete button are absent | U9 (26.11.2026) | UI | — | No cleanup operations in the UI; volume is regulated by threshold and rotation | 3 | v1 |
| REQ-139 | Dashboard shows only critical Xray service errors (stopped/crashed, did not start after apply); `error.log` lines do not become an emergency status | U9 (26.11.2026) | Core, UI | — | Server and subscription errors are visible in their own sections | 3 | v1 |
| REQ-037 | `DISABLED_BY_USER` is not equal to Xray failure or daemon crash; the state is computed from a set of signs (process, configuration, policy, traffic) | D-14 (preserved) | Core | — | Manual shutdown does not produce `DEGRADED` and does not start recovery | 1 | v1 |
| REQ-038 | On daemon crash the policy is preserved, procd restarts the daemon, rules are not removed | D-14 (preserved) | Core, Policy | — | `kill -9` of the daemon does not break traffic and does not leave the system without rules | 3 | v1 |
| REQ-039 | General status: normal / connecting / partial failure / critical error / disabled by user / maintenance | specification §7 (preserved) | Core, UI | — | Values are distinguishable in UI and API | 1 | v1 |

## 4. DNS (U9)

**U9 actualization.** The DNS subsystem is excluded. **Superseded:** REQ-040, REQ-041, REQ-042, REQ-043, REQ-044, REQ-045, REQ-046, REQ-047, REQ-049 (DNS Manager, DoH chains, fallback, port 53 interception, DoT/DoH blocking, NXDOMAIN filtering, TTL). REQ-048 (FakeDNS) remains `defer`.

| ID | Requirement | Source | Module | Dependencies | Acceptance criterion | Stage | Class |
|---|---|---|---|---|---|---|---|
| REQ-140 | All devices, including Always DIRECT, use the router's/OpenWrt's standard DNS; the application does not intercept or redefine DNS | U9 (26.11.2026) | — (boundary) | — | No application operation changes a DNS answer or upstream | 3 | v1 |
| REQ-141 | The following are not created: DNS Manager, own DNS fallback, `https-dns-proxy` as the v1 scheme, Xray DNS as the active scheme, a separate DNS cache and its invalidation, DNS filtering, individual DNS attribution | U9 (26.11.2026) | — | — | No DNS subsystem in configuration and code; no DNS settings in the UI | 1 | v1 |
| REQ-142 | Before release — a non-blocking reminder to reconsider DNS architecture (DoH, Xray native DNS vs `https-dns-proxy`, Google/Cloudflare/Quad9, Yandex for RU/Always DIRECT, ISP DNS as a reserve); this is a list for evaluation, not a provider choice | U9 (26.11.2026) | Documentation, UI (reminder) | — | The reminder is recorded; alternative DNS is not introduced | 0 | v1 (reminder) |
| REQ-048 | FakeDNS is not implemented in v1 (deferred) | decision No. 44 (preserved) | — | — | Absent in v1 | — | defer |

## 5. UDP (U9)

**U9 actualization.** The three UDP modes and Quick Block have been removed. **Superseded:** REQ-050, REQ-051, REQ-052, REQ-053, REQ-054, REQ-055.

| ID | Requirement | Source | Module | Dependencies | Acceptance criterion | Stage | Class |
|---|---|---|---|---|---|---|---|
| REQ-150 | UDP by default is not sent through the VPN/Xray tunnel; UDP not included in the allowlist goes DIRECT and is not blocked by the firewall | U9 (26.11.2026) | Policy | — | UDP outside the allowlist exits DIRECT; no firewall blocking of UDP | 3 | v1 |
| REQ-151 | The user may allow separate UDP ports and port ranges for sending through the tunnel; values are validated | U9 (26.11.2026) | Policy, UI | server UDP support [Т] | Allowed ports go to the tunnel when supported by the server; invalid ranges are rejected | 3 | v1 |
| REQ-152 | Always DIRECT has priority over the UDP allowlist: for such a device all traffic remains DIRECT | U9 (26.11.2026) | Policy | REQ-150, REQ-063 | An Always DIRECT device receives no tunnel for any UDP port | 3 | v1 |
| REQ-153 | TCP and DNS do not change their behavior because of the UDP rule; there is no separate default UDP/443 exception | U9 (26.11.2026) | Policy | — | QUIC without allowlist goes DIRECT; TCP routing is unchanged | 3 | v1 |

## 6. Devices (reconciled for Phase 5, D-17…D-20, 2026-12-20)

**Status.** REQ-060…REQ-068 are preserved. The old text of each ID remains visible below as history where it is replaced. D-17…D-20 set the active model: exactly `follow` and `always_direct`; no groups, group bulk operations, device profile assignment or MAC merging; finite Temporary DIRECT 1/6/12/24 hours with absolute UTC expiry; no indefinite overlay; offline records retained indefinitely with no auto-cleanup or tombstone. Obsolete IDs are marked **superseded** and never reused. New IDs REQ-181…REQ-187 make the remaining Phase 5 obligations verifiable. Every active ID has a module and testable acceptance criterion; **planned**, not executed, scenarios are in `analysis/23` §9 (162–219). Phase 5 is not implemented or accepted.

| ID | Requirement | Source | Module | Dependencies | Acceptance criterion | Stage | Class |
|---|---|---|---|---|---|---|---|
| REQ-060 | **Active (refined).** Device identity is the canonical normalized MAC address. A valid device is identified by MAC across DHCP leases, neighbour/ARP, Wi-Fi association and bridge FDB. Only unicast MACs are accepted; locally administered unicast MACs are accepted; zero, broadcast, multicast and malformed addresses are rejected. IP and hostname are attributes, not identity. Duplicate observations of one MAC merge into one record. | No. 51; D-17/D-20; `analysis/11` §7.2–§7.4 | Device | REQ-181 | A valid MAC normalizes to one lowercase colon-separated ID; malformed/zero/broadcast/multicast input is rejected with `VM_ERR_INVALID_ARGUMENT`; a locally administered unicast MAC is accepted; same MAC from several sources yields one record; IP/hostname change creates no new record (scenarios 162–178). **Old text (No. 51):** “Device ID is the MAC; sources: DHCP leases, ARP/neigh, Wi-Fi association, bridge FDB; a device is found from each source.” | 3 | v1 |
| REQ-061 | **Active (refined).** A new MAC creates a new device record. Neither automatic nor manual MAC merging is supported; a different MAC is a new identity. MAC randomisation may create multiple records and the UI explains this. Offline records are retained indefinitely until explicit deletion; an undiscovered device cannot appear by itself. | No. 52; D-17/D-19 | Device, UI | REQ-183, REQ-186 | A second MAC creates a second record; no merge API/UI exists; labelled randomisation note is shown; offline records remain after daemon restart and reboot until deletion (scenarios 166, 168, 200–207). **Old text (No. 52):** “Offline devices are preserved; automatic MAC merging is forbidden; an invisible device is not detected; warning about randomization.” | 3 | v1 |
| REQ-062 | **SUPERSEDED by D-17 (2026-12-20).** Manual MAC merging with selection of preserved values and history/statistics merge. Neither automatic nor manual merging exists; old IDs/fields are not restored. | No. 53 | — | — | No active acceptance criterion. History only: a new MAC is a new record; no merge workflow, API, transfer of label/mode/overlay or hidden merge data exists. | — | superseded |
| REQ-063 | **Active (refined).** A device has exactly two permanent modes: `follow` (Follow routing) and `always_direct` (Always DIRECT). There is no device-level profile assignment or third permanent mode. Always DIRECT bypasses DIRECT/PROXY profile rules, the UDP allowlist and the VPN balancer; traffic is never blocked by VPN Manager because it bypasses VPN routing; DNS remains standard OpenWrt DNS. Device Manager stores only desired mode and changes no firewall, nftables, fwmark, `ip rule`, route or DNS state; Policy Manager owns enforcement. | U9 (26.11.2026); D-17; `analysis/18` §3–§4 | Device, Policy, API | REQ-152, REQ-022, REQ-154, REQ-187 | Only `follow` and `always_direct` are accepted; `default` and invalid values are rejected; Always DIRECT wins over profile rules, UDP allowlist and balancer and is never blocked; DNS remains standard; Device Manager performs no network-resource change; Policy Manager receives effective mode and applies it in Phase 6 (scenarios 179–184). | 3 | v1 |
| REQ-064 | **Active (refined).** Rename changes the user label only with precedence user label > current DHCP hostname > MAC fallback. Renaming preserves MAC identity, permanent mode and Temporary DIRECT overlay. IP and DHCP hostname are dynamic observations, not persistent identity; clearing a label restores hostname/MAC fallback. | No. 55; D-17; `analysis/11` §7.4 | Device, API, UI | REQ-060, REQ-184 | Rename does not change MAC, mode or overlay; display name uses label, then hostname, then MAC; clearing the label restores fallback; IP/hostname changes update display without new record; rename survives restart (scenarios 175–176, 208). **Old groups/statistics/assignment wording superseded by D-17/U9.** | 3 | v1 |
| REQ-065 | **SUPERSEDED by D-17 (2026-12-20).** Device groups (user-defined, manual membership, one group per device, no own routing rules). Groups, group IDs, membership, group routing, group UI/API and bulk group operations are excluded from v1 and Phase 5. | No. 56 | — | — | No active acceptance criterion. History only: no group entity, field, API method, UI control or routing effect exists. | — | superseded |
| REQ-066 | **SUPERSEDED by D-17 (2026-12-20).** Bulk operations with Dry Run/dependency/audit and device profile assignment/removal. No bulk device operations, group/profile bulk operations or device-level profile assignment exist. | No. 57 | — | — | No active acceptance criterion. History only: device API/UI contains no bulk, group or profile-assignment operation. | — | superseded |
| REQ-067 | **Active (refined).** Temporary DIRECT is a finite overlay on the permanent device mode, not a third mode. Available durations are exactly 1, 6, 12 and 24 hours; no indefinite option and no `expires: null` exist. Persistent expiry is an absolute UTC timestamp (`expires_at`); `mode` stays unchanged; remaining time is derived; early cancel and replacement work; a manual permanent mode change clears the overlay; expiry returns effective behaviour to permanent mode. Untrusted clock rejects a new enable and suspends an existing overlay without applying or extending it; restart preserves expiry; reboot suspends until clock trust; the overlay never becomes permanent. Expiry is evaluated by Device Manager without the UI and exposed to Policy Manager. | No. 57; **D-18**; `analysis/11` §7.6; `analysis/20` §6 | Device, API, UI, Policy | REQ-184, REQ-185 | Each of 1/6/12/24 hours is accepted and other values rejected; expiry = trusted commit time + hours; permanent mode unchanged; remaining time derived from absolute expiry; cancel/replace/mode-change transitions act as specified; daemon restart keeps expiry; reboot suspends safely until NTP trust; enable with untrusted clock returns `VM_ERR_CLOCK_UNTRUSTED` without change; no indefinite representation can be stored; expiry works with UI closed and Policy Manager resolves effective mode (scenarios 185–199). **Old OQ-04/5–60 min/unlimited wording superseded by D-18.** | 3 | v1 |
| REQ-068 | **SUPERSEDED by D-19 (2026-12-20).** Inactive 90-day cleanup candidates, 30-day tombstone and deletion blocking by assignments/rules. Offline records are now retained indefinitely with no automatic cleanup/tombstone; explicit offline deletion removes the complete device-owned record; Policy Manager reconciles stale policy. Active replacement: REQ-183. | No. 57 | — | — | No active acceptance criterion. History only: no 90-day cleanup, no 30-day tombstone, no automatic deletion and no assignment-based deletion rule. | — | superseded |
| REQ-181 | **Active (new, Phase 5).** Deterministic read-only discovery and classification from DHCP leases, neighbour table, Wi-Fi association and optional bridge FDB on OpenWrt 25.12.6. Distinguish source unavailable, successful empty result, stale hint, fresh positive observation, online, offline and unknown/insufficient information. DHCP lease alone and stale neighbour alone never prove online. Any unavailable source prevents offline classification; one source failure cannot mass-mark devices offline. Duplicate observations merge; conflicting IP/hostname resolves deterministically. No hidden monitoring daemon or invented polling; refresh is request-driven and coalesced; source outages cause no unjustified routing decision. | D-20; `analysis/11` §7.3–§7.5; `analysis/175` | Device, API | REQ-060, REQ-187 | Classification truth table passes: fresh Wi-Fi/REACHABLE neighbour/dynamic LAN FDB = online; DHCP-only/stale neighbour = not online; one failed source yields unknown, not offline; empty successful source differs from failure; duplicate MAC yields one record; IP/hostname conflict matches defined priority; no background polling or extra daemon exists; no source failure changes desired mode (scenarios 162–178, 208–212). | 3 | v1 |
| REQ-182 | **Active (new, Phase 5).** Device list API/UI returns Online section above Offline, with Online first. Each item shows display name, MAC, current IP if available, hostname if available, permanent mode, Temporary DIRECT state/expiry/remaining time, deletability and discovery uncertainty. Ordering is deterministic (Online first; offline before unknown inside Offline; name then MAC). An unavailable source never makes the page unusable and never silently presents a verified empty list. | D-19/D-20; `analysis/11` §7.5, §13.1; `analysis/12` §3.6 | Device, API, UI | REQ-181, REQ-186 | `devices.list` returns `discovery` plus ordered items with all fields; online before offline; unknown distinguishable from offline and not deletable; degraded discovery shows a warning and still lists persisted/best-available records; empty list is never shown as verified when discovery is unavailable (scenarios 170–175, 200–201, 216). | 3 | v1 |
| REQ-183 | **Active (new, Phase 5).** Offline records are preserved indefinitely until explicit deletion. No automatic cleanup, TTL, cleanup candidate or tombstone exists. Deletion is allowed only for confirmed-offline devices (not online or unknown), requires admin permission and confirmation, and removes the complete device-owned record (label, mode, overlay, persisted metadata). Rediscovery of the same MAC creates a new default record (`label=""`, `mode="follow"`, `temp_direct=null`); no settings are restored implicitly. Policy Manager reconciles its own state from desired state after deletion. | D-19; `analysis/11` §7.7–§7.9; `analysis/12` §3.6 | Device, API, Storage, Policy | REQ-061, REQ-184, REQ-185, REQ-187 | Offline records survive restart/reboot and time passage with no cleanup; online/unknown delete returns `VM_ERR_CONFLICT`; admin delete removes full record; re-observed deleted MAC has defaults and no old label/mode/overlay; read-only/control users cannot delete; Policy Manager removes stale enforcement through its own reconciliation (scenarios 200–207, 213–219). | 3 | v1 |
| REQ-184 | **Active (new, Phase 5).** `/etc/vpnmanager/devices.json` is the persistent file, owned logically by Device Manager and written only by Storage atomically. Persistent fields are only canonical MAC ID, label, permanent mode and finite `temp_direct.expires_at` (schema version 2). Dynamic presence/IP/hostname/source observations/remaining time are never persisted. `last_seen` and `first_seen` are not stored. No full-file write on UI refresh or unchanged discovery; new records are batched; no periodic write. Migration preserves valid settings, removes superseded group/profile/tombstone fields and indefinite overlay without inventing expiry or changing mode; corrupt/unreadable/migration-failed file returns `VM_ERR_STORAGE` and never an empty list. Limit 256 records; overflow is an explicit warning with no deletion of existing records. | D-17…D-20; `analysis/13` §4.4, §9; `analysis/52` §9 | Device, Storage | REQ-100 | Schema v2 validates; migration from old schema preserves label/mode/finite expiry, maps `default`→`follow`, drops superseded fields and `expires:null` without changing mode; refresh with unchanged persistent data causes zero Storage writes; new MAC batch writes once; 257th record is refused with `limit_reached=true` and old records remain; failure leaves original file and returns `VM_ERR_STORAGE`; no empty list is returned on read failure (scenarios 196–212). | 3 | v1 |
| REQ-185 | **Active (new, Phase 5).** Device API registry is exactly `list`, `rename`, `set_mode`, `enable_temp_direct`, `cancel_temp_direct`, `delete` on `vpnmanager.devices`; merge/group/profile/bulk/old-mode methods are absent. All mutating methods are synchronous, validated by the daemon, idempotent via optional `client_token`, and atomic on persistence. Permissions: `list` read/control/admin; rename/mode/temporary control; delete admin only. Errors are structured and distinguishable; no direct UCI/shell. Audit uses existing settings audit with verified SID actor and no secrets/dynamic discovery data; automatic expiry has no fabricated user actor. | D-17…D-20; `analysis/12` §3.6, §6; `analysis/11` §7.9 | API, ACL, Audit | REQ-014, REQ-096 | Registry/ACL matrix matches the six methods; old `merge`/`forget`/`default` rejected or absent; daemon validates all input; read-only/control/admin separation tested; invalid requests cause no partial change; identical `client_token` returns same response and conflicting payload returns `VM_ERR_CONFLICT`; audit entries contain actor and old/new setting values only; no secrets or IP/hostname/source data (scenarios 213–219). | 3 | v1 |
| REQ-186 | **Active (new, Phase 5).** LuCI Devices page uses existing compact design system and only `vpnmanager.devices`. Online section first, Offline second; clear empty state; display name, MAC, available IP/hostname; permanent mode indicator; Always DIRECT bypass explanation; Temporary DIRECT active/suspended indicator, remaining time and Cancel; Rename; mode selection; duration selection 1/6/12/24 hours; deletion only in Offline section for confirmed-offline cards; useful sanitized degraded/limited discovery warning; MAC randomisation note; no groups/profiles/bulk/merge/statistics/DNS/blocking/discovery raw dump; no direct system file access or business-rule reconstruction. | D-17…D-20; `analysis/11` §13.1; `analysis/22` §1 | LuCI | REQ-182, REQ-185 | UI test scenarios 200–202, 214–218 show sections/order, all controls, uncertainty/degraded warning, timestamp/remaining-time formatting, permission-gated controls, no excluded controls, no direct source access, and error state not shown as empty list. | 3 | v1 |
| REQ-187 | **Active (new, Phase 5).** Device Manager owns only desired device state. `Resolve` passes canonical MAC, persistent mode, effective mode (`direct` for `always_direct` or active Temporary DIRECT; `follow` otherwise) and Temporary overlay state to Policy Manager; no nftables/firewall/fwmark/`ip rule`/route/DNS changes occur in Device Manager. Policy Manager reconciles from `Resolve` and `devices` events, removes enforcement for deleted devices, does not read `devices.json` or compute expiry itself, and treats a failed `Resolve` as unavailable (never as an empty device set). | D-17/D-18/D-19; `analysis/10` §9; `analysis/11` §7.7; `analysis/18` §3 | Device, Policy | REQ-063, REQ-183 | Resource ownership check finds no Device Manager nft/route/DNS writes; `Resolve` returns exact deterministic desired state; suspended/expired overlay never yields `direct`; deletion/expiry triggers Policy Manager reconciliation without Device Manager editing system policy; Resolve failure does not apply or withdraw policy as empty (scenarios 179–184, 199–207). | 3 | v1 |

## 7. Blocklists — **excluded (superseded U9)**

The custom Blocklists subsystem is not implemented in U9 and is not retained as a deferred feature. **Superseded, not in force:** REQ-070, REQ-071, REQ-072, REQ-073, REQ-074, REQ-075, REQ-076, REQ-077, REQ-078, REQ-079, REQ-080, REQ-081, REQ-082, REQ-083, REQ-084, REQ-085, REQ-086, REQ-087, REQ-088.

Reasons: Blocklists (AdBlock, ads/trackers, Malware/Phishing, whitelist, `temp_blocklist_off`, DNS filtering, individual sets, statistics, Quick Block) are excluded by owner decision U9; P4/User BLOCK and System Protected List are also excluded. IDs are preserved as history and are not reused.

Replacement: the user installs specialized OpenWrt packages (Adblock, AdGuard Home) independently; VPN Manager is not a DNS filter. The active model is No. 18 (L1–L4, without blocking levels).

## 8. Diagnostics and audit

**U9 actualization.** Statistics, analytics export, the general event log, the event feed and anomalies have been removed from v1. **Superseded:** REQ-092, REQ-093, REQ-094, REQ-095, REQ-098 (registry — §15.1). Active requirements of the section: REQ-090, REQ-091, REQ-096, REQ-097, REQ-099. Audit of settings is not an event log.

| ID | Requirement | Source | Module | Dependencies | Acceptance criterion | Stage | Class |
|---|---|---|---|---|---|---|---|
| REQ-090 | External service checks are configurable, separately DIRECT and PROXY, throttled; one failure does not change routing | No. 67 | Diagnostics | — | The check does not affect failover | 3 | v1 |
| REQ-091 | Device diagnostics: effective policy, reason, profile, rules, Always DIRECT, UDP, errors and warnings; information only, without statistics and DNS states | No. 67 (clarified U9) | Diagnostics | No. 18 | Reproducible calculation for any device | 3 | v1 |
| REQ-096 | Audit of settings: old/new, time, setting, source (LuCI/import/automatic/recovery), result; masking; audit is not a general event log | No. 70 | Audit | — | Every change has a record with a source | 3 | v1 |
| REQ-097 | Undo of safe changes with dependency check; critical auto-rollback is a separate mechanism | No. 70 | Transaction, Audit | — | Undo is unavailable with dependencies; rollback is logged | 3 | lite |
| REQ-099 | Notifications only inside VPN Manager (Overview, indicator, Diagnostics); without event log, Telegram/push/popups | No. 71 (clarified U9) | UI | — | No external channels and no event feed | 1 | v1 |
| REQ-171 | Diagnostic export: fixed composition, only on user confirmation, no auto-send; masking IP is not considered removal of domain names; `access.log` is not included by default | U9-H (26.11.2026) | Diagnostics | REQ-110 | Preview shows the composition; names are removed separately; no network recipient or schedule | 3 | v1 |
| REQ-172 | Single managed Xray instance: launch only through the single launcher with kernel `flock(LOCK_EX \| LOCK_NB)` on `/var/run/vpn-manager/xray.lock`, the lock is held through `execve` for the whole process lifetime; a second instance is not launched, a running one is not terminated; the PID file is diagnostics only, not a lock and not proof of life; procd manages one instance with the approved `respawn 3600 5 5`; after retry exhaustion the service remains stopped, state `DEGRADED/ENGINE_DOWN`, policy is preserved, DIRECT is not enabled, the reason and fact of exhaustion are visible, recovery is only by explicit action | Owner decisions No. 3 and No. 4 (27.11.2026); U9-H3 | Core, Xray Manager | REQ-169 | Scenarios 137, 142–152: parallel launch produces no second process; the lock is released after termination and reacquired; the PID file is not used as a lock; the sixth fast failure stops respawn at `DEGRADED/ENGINE_DOWN` with preserved policy; after ≥3600 s of operation the counter resets; preservation of the FD through exec, holding the lock by the Go process and delivery of the failure reason to the application — [Т] | 3 | v1 |

## 9. Reliability, backup, update, security

| ID | Requirement | Source | Module | Dependencies | Acceptance criterion | Stage | Class |
|---|---|---|---|---|---|---|---|
| REQ-100 | JSON configuration: temp + check + atomic replacement; schema version and migrations; protection from parallel writes; on corruption — the last valid copy, otherwise safe mode without an “invented” policy | No. 72 | Storage | — | A corrupted file does not lead to an arbitrary policy | 1 | v1 |
| REQ-101 | On reboot the intent is restored; a VPN disabled by the user is not enabled; WAN not ready → repeated checks, not `ACTIVE`; PROXY does not silently go to DIRECT | No. 73 | Core | — | Reboot with `intent=disabled` does not raise VPN | 3 | v1 |
| REQ-103 | Optimistic configuration locking by version | No. 75 | API, Storage | — | Stale write → `VM_ERR_CONFLICT` | 1 | v1 |
| REQ-104 | Dangerous operations: plan, consequences, confirmation, check, audit; Dry Run with the same validator without side effects | No. 76 | Transaction, API | — | Dry Run and apply give the same verdict | 3 | v1 |
| REQ-105 | Maintenance Mode: preserves configuration and policy, limits operations, on exit checks daemon/Xray/policy; does not turn off VPN itself | No. 76 | Core, UI | — | Enter/exit does not change policy | 3 | v1 |
| REQ-106 | Auto-copy before critical changes + manual backup/export; copy limit, the single working copy is not deleted; without encryption with a warning; schema/integrity check; Geo is not included | No. 77 | Backup | W-08 | Invalid archive restore is rejected; warning is visible | 3 | v1 |
| REQ-107 | Permissions: directory 0700, secrets 0600 root, temporary files 0600 | No. 78 | Storage | — | Check with `ls -l` on the device | 3 | v1 |
| REQ-108 | Self-update: preflight, compatibility, backup, installation, daemon/config/health check, rollback of binaries/data/migrations; no silent change of settings | No. 78 | Update | R3-05 | Failed update returns the previous version | 3 | v1 (limited) |
| REQ-109 | Trust in packages: official source, version/architecture/integrity check; signature/provenance deferred, risk documented | No. 78 | Update | — | Risk is in the documentation; version and architecture checks exist | 3 | v1 |
| REQ-110 | Diagnostic export manually, with preview and masking of secrets/IP/domains/identifiers | No. 78 | Diagnostics | — | No auto-send; masking verified | 3 | v1 |
| REQ-111 | Access only for admin/root subjects confirmed by rpcd; rpcd ACL + repeated authorization; UID root alone grants no rights; no role model in v1 | No. 78 | API | REQ-014 (W-11 PASSED; technical groups rpcd `read`/`control`/`admin` verified through `session.grant`; login with ACL file — L-2) | No other roles; access without rights is rejected | 1 | v1 |

## 10. UI

| ID | Requirement | Source | Module | Dependencies | Acceptance criterion | Stage | Class |
|---|---|---|---|---|---|---|---|
| REQ-120 | Six tabs: Overview, Subscriptions & Servers, Devices, Routing, Diagnostics, System; no separate DNS tab (DNS is standard) | U9 (26.11.2026) | UI | — | Exactly six; no Blocklists and DNS settings sections | 1 | v1 |
| REQ-121 | Permanent top status (compact on mobile); one source of truth for a setting; no Quick Block elements | U9 (26.11.2026) | UI | — | No two controls for one setting; Quick Block absent | 1 | v1 |
| REQ-122 | Saved / Applied / Pending reconnect; warning before interruption; time estimates only after measurements; audit trail | No. 81 | UI | W-04 | States are distinguishable; no estimates without measurements | 1 | v1 |
| REQ-123 | Adaptive update intervals: 2–5 s / ~5 s / 5–10 s / 30–60 s | No. 76 | UI | W-13 | Intervals match status; no excessive polling | 3 | meas |
| REQ-124 | The server list shows what Xray reports through gRPC `ObservatoryService` (availability, delay, time of last check), the selected strategy and the pinned server; ping affects selection only with the “By minimum ping” strategy (`leastPing`), in other modes selection is determined by the selected Xray strategy; when there are no fresh data — “Unknown”, not “available”/“unavailable”; a manual check does not change the strategy and does not pin a server | U9 (26.11.2026; clarified 26.11.2026; data source — OQ-14 variant B, 27.11.2026) | UI, Xray Manager, Diagnostics | REQ-168 | No display of stale ping as current; selection is performed by Xray; the list does not treat absence of data as unavailability (scenarios 122, 129) | 3 | v1 |

**Actualization (U9-H3).** The data source is approved: OQ-14, variant B — local gRPC `ObservatoryService.GetOutboundStatus`. REQ-124 is implemented from received data: availability and `delay` are shown with check time and freshness indicator; when there are no fresh data — “Unknown”, not “available”/“unavailable”. No own probe is created. The previous wording “until the owner's decision the UI shows ‘Unknown’ and does not display ping” refers to the period before 27.11.2026 and is no longer in force.

---

## 11. Matrix summary (before U9; active — §15–§16)

| Class | Count | Comment |
|---|---|---|
| v1 | 93 | Mandatory for the first version (including REQ-011, 025, 028, 029, 049, 124, 039 with clarifying notes) |
| lite | 7 | Reduced implementation (REQ-047, 066, 082, 085, 092, 097, 098) |
| meas | 5 | Requires measurements before enabling (REQ-002, 046, 084, 088, 123) |
| defer | 1 | FakeDNS (REQ-048); IPv6 Guard/detection absent from v1 by specification §5 |
| **Total** | **106** | Every requirement has an acceptance criterion and a stage |

Stage breakdown (specification §16):

| Stage | Requirements | Meaning |
|---|---|---|
| 0 | REQ-011, 025, 039 | Documentation, decisions, open questions |
| 1 | REQ-001, 003–006, 014, 037, 039, 100, 103, 111, 120–122 | Skeleton: structure, API, ACL, models, logging — without real routes/nft/DNS/Xray |
| 2 | — (skeleton tests) | Local development and emulation |
| 3 | Most network and UI requirements | Controlled network functions, each window separately |
| 4 | REQ-002, 084, 088, 123 + all [Т] | Tests on AX3000T under approved plans |

### 11.1 Machine and manual matrix check (second review, 23.11.2026)

| Check | Command/method | Result |
|---|---|---|
| Number of requirement definitions | `grep -cE '^\| REQ-[0-9]{3}'` over tables §1–§10 (before §11) | **106** — matches the stated value (REQ-028, 029, 049, 124 added) |
| Unique REQ IDs | `sort -u` over definitions | **106**, no duplicate definitions |
| Duplicates in the file | `uniq -d` | 7 matches are **cross-references** in the §12 table (REQ-002, 012, 032, 046, 084, 088, 123), not second definitions |
| References from No. 22 and No. 23 | set comparison | all REQ IDs from No. 22/No. 23 exist in the matrix |
| References to non-existent REQs | `comm -13` | one found: REQ-054 referenced non-existent REQ-058 → corrected to REQ-050, REQ-053 |
| Classes v1/lite/meas/defer | count by “Class” column | v1 **93** (90 clean + 3 with clarification), lite **7**, meas **5**, defer **1** = 106 |
| Correspondence to stages of specification §16 | check of the “Stage” column against §16 | stages 0, 1, 3, 4 are filled; stage 2 — skeleton tests — requires no requirements |
| Gaps in numbering | list of IDs | gaps (016–019, 028–029, 049, 056–059, 067, 086–089, 112–119 etc.) are the result of refusing to add new requirements during review, not lost rows |

**Limitation:** the check is machine-based over Markdown markup; semantic correspondence of each requirement to the specification section was checked selectively (all rows affected by review comments) and was not rechecked line by line.

---

## 12. Requirements depending on measurements (do not present as confirmed)

| Requirement | Parameter | Measured by | What changes on a negative result |
|---|---|---|---|
| REQ-002 | RAM/CPU/Flash limits | W-03, W-09 | Entity limits and polling frequency are reduced |
| REQ-012 | Free mark/table/priority values | preflight (read-only) | Other values are chosen; policy does not change |
| REQ-130/REQ-131 | Support for `observatory`, `probeUrl`, `enableConcurrency`, four strategies and exact cycle periodicity | W-03 | If the function is absent, part of the implementation stops until a separate decision; no own manager is introduced |
| REQ-132 | Support for `fallbackTag` and outbound `blackhole` | W-03 | If absent — stop of the failure implementation without fail-open |
| REQ-137 | `logrotate`: package, `daily` + `minsize`, `copytruncate`, flash space | W-15 | The package exists in the official feed; if installation is impossible — a separate decision, no own rotation is created |
| REQ-134 | Presence of standard `crond` and a suitable schedule | build check | If absent — auto-update is not enabled; no own scheduler is created |
| REQ-123 | UI intervals | W-13 | Intervals are increased |

---

## 13. Acceptance criteria of specification §19 — what confirms them

| Specification criterion | Confirmed in this package by |
|---|---|
| All decisions No. 1–82 are accounted for or marked as conflicting | No. 16 (82 rows) + No. 21 (C3-xx, OQ-xx); number check — No. 16 §4 |
| No independent change of the approved architecture | No. 15 §3.2: every change is attributed to a specification section |
| One owner of the zone per module | No. 10 §9, No. 11 §15 |
| For new functions there are dependencies, constraints and criteria | No. 17 (this table), No. 22 |
| Unconfirmed items are marked | statuses [Т] in No. 10–No. 23; no open [О] — all OQs closed 24.11.2026 |
| No implementation, build, installation, router change, tests | report: no command was executed on the device |
| The old project and router files are unchanged | `router/`, `reports/` were not touched; added to `.gitignore` |
| No secrets in documentation and Git | check of secret templates; `.gitignore` excludes dumps and attachments |
| Documents are consistent, README references all current ones | No. 0 (32 documents), cross-references checked |

---

## 14. Traceability of owner decisions 24.11.2026 (OQ-01…OQ-13) — **history; part of the requirements superseded by U9**

The table shows where the decision was recorded on 24.11.2026. Requirements marked superseded in §15 are not used for the active architecture; active U9 requirements are §16.

| OQ | Requirements | Where details are |
|---|---|---|
| OQ-01 | REQ-010, REQ-011 | No. 5 D-01, No. 22 §5, No. 23 W-01 |
| OQ-02 | — (meta-decision on numbering, not a functional requirement) | No. 16 §4 |
| OQ-03 | REQ-024, REQ-025 | No. 13 §3 |
| OQ-04 | REQ-067, REQ-080 | No. 18 §4, No. 20 §6 |
| OQ-05 | REQ-079, REQ-081 | No. 18 §3.0, No. 19 §6 |
| OQ-06 | REQ-052, REQ-053, REQ-054 | No. 18 §6 |
| OQ-07 | REQ-085 | No. 19 §6, No. 23 W-14 |
| OQ-08 | REQ-049, REQ-073, REQ-075 | No. 18 §5, No. 19 §6.2 |
| OQ-09 | REQ-063, REQ-078, REQ-080 | No. 18 §3.0/§4, No. 19 §6.1 |
| OQ-10 | REQ-026 | No. 12 §9 |
| OQ-11 | REQ-014, REQ-111 | No. 12 §9 |
| OQ-12 | REQ-028 | No. 20 §2 |
| OQ-13 | REQ-029, REQ-036, REQ-124, REQ-032 | No. 20 §2.1/§3/§11/§12 |

**C3-15 (closed 24.11.2026, variant B):** REQ-029/REQ-032, D-02 in No. 14 §1.1, No. 20 §2.1/§3/§11/§12, scenarios 42–44 in No. 23. C3-15 has no separate OQ number.

**Corrective diff 24.11.2026 (R-01…R-10), U8 history (part of wording replaced by U9):** R-01 — P4 above P1 (REQ-022/063/078); R-02/R-04 — `last_working_server` and separation of `server_health`/`excluded` (REQ-029/032); R-06 — P0 not proven until the technical gate (REQ-035); R-07 — negative-answer TTL undefined (REQ-049); R-05 — existing UDP sessions remain an open question (REQ-029, No. 21 §8).

**Limitation:** traceability shows where the decision was recorded in requirements; it does not mean the behavior is implemented or verified on the device.

---

## 15. Superseded registry (U9, 26.11.2026)

The requirements below **are not in force**. IDs are preserved, not reused and not renumbered.

| Group | ID | Reason | Replacement |
|---|---|---|---|
| Blocklists and related | REQ-070…REQ-088 | subsystem excluded entirely | none (external OpenWrt packages) |
| P0 as a subsystem | REQ-035 (previous revision) | no subsystem | REQ-165 |
| DNS Manager and chains | REQ-040…REQ-047, REQ-049 | DNS is the router's standard DNS | REQ-140…REQ-142 |
| Quick Block and UDP modes | REQ-050…REQ-055 | model replaced | REQ-150…REQ-153 |
| Custom failover | REQ-029…REQ-032, REQ-034, REQ-036 | replaced by Observatory and strategies | REQ-130…REQ-133 |
| Server matching | REQ-025 (previous revision) | not performed | REQ-024/REQ-025 in the U9 revision |
| Per-device `proxy_fallback` | included in REQ-029/REQ-036 | global `direct_on_failure` | REQ-132 |

### 15.1 Registry by ID

Every ID has a status record; active requirements are §3–§4, §16.

| ID | Status | What it was | Replacement |
|---|---|---|---|
| REQ-029 | superseded | custom failover and fallback state | REQ-130…REQ-133 |
| REQ-030 | superseded | preferred/active of custom failover | REQ-130…REQ-133 |
| REQ-031 | superseded | automatic server switching | REQ-130…REQ-133 |
| REQ-032 | superseded | 2/3-failure thresholds and `server_health` | REQ-130…REQ-133 |
| REQ-034 | superseded | service probes as a failure criterion | REQ-130…REQ-133 |
| REQ-036 | superseded | per-device `PROXY_FALLBACK_DIRECT` | REQ-130…REQ-133 |
| REQ-035 | superseded | P0 as a subsystem (previous revision) | REQ-165 |
| REQ-040 | superseded | DNS Manager and DNS chains | REQ-140…REQ-142 |
| REQ-041 | superseded | DNS Manager and DNS chains | REQ-140…REQ-142 |
| REQ-042 | superseded | DNS Manager and DNS chains | REQ-140…REQ-142 |
| REQ-043 | superseded | DNS Manager and DNS chains | REQ-140…REQ-142 |
| REQ-044 | superseded | DNS Manager and DNS chains | REQ-140…REQ-142 |
| REQ-045 | superseded | DNS Manager and DNS chains | REQ-140…REQ-142 |
| REQ-046 | superseded | DNS Manager and DNS chains | REQ-140…REQ-142 |
| REQ-047 | superseded | DNS Manager and DNS chains | REQ-140…REQ-142 |
| REQ-049 | superseded | NXDOMAIN filtering, TTL and cache invalidation | REQ-140…REQ-142 |
| REQ-050 | superseded | Quick Block and three UDP modes | REQ-150…REQ-153 |
| REQ-051 | superseded | Quick Block and three UDP modes | REQ-150…REQ-153 |
| REQ-052 | superseded | Quick Block and three UDP modes | REQ-150…REQ-153 |
| REQ-053 | superseded | Quick Block and three UDP modes | REQ-150…REQ-153 |
| REQ-054 | superseded | Quick Block and three UDP modes | REQ-150…REQ-153 |
| REQ-055 | superseded | Quick Block and three UDP modes | REQ-150…REQ-153 |
| REQ-070 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-071 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-072 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-073 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-074 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-075 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-076 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-077 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-078 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-079 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-080 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-081 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-082 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-083 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-084 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-085 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-086 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-087 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-088 | superseded | Blocklists and related functions | none (external OpenWrt packages) |
| REQ-092 | superseded | traffic statistics | none (defer, outside v1) |
| REQ-093 | superseded | storage and aggregation of statistics | none (defer, outside v1) |
| REQ-094 | superseded | analytics export CSV/JSON | none (defer, outside v1) |
| REQ-095 | superseded | RAM-first event log and Flash | none (defer, outside v1) |
| REQ-098 | superseded | anomalies by thresholds | none (defer, outside v1) |
| REQ-102 | superseded | RAM/CPU/conntrack monitoring | none (defer, outside v1) |

Preserved without change of meaning: REQ-001…REQ-007, REQ-009…REQ-023, REQ-026…REQ-028, REQ-033, REQ-037…REQ-039, REQ-048, REQ-090…REQ-111, REQ-122, REQ-123. Device requirements REQ-060…REQ-068 were reconciled by D-17…D-20 (2026-12-20): obsolete IDs remain marked superseded in §6 and active replacements/extensions are REQ-181…REQ-187; Phase 5 is specification only.

## 16. U9 requirements (active)

| ID | Requirement | Class | Stage |
|---|---|---|---|
| REQ-130 | Four Xray strategies in one list; `random` by default; no priority list | v1 | 3 |
| REQ-131 | Observatory: `enableConcurrency: true`, `probeInterval: "300s"`, `probeUrl` (the decoder also accepts `probeURL`), correct selector prefix | v1 | 3 |
| REQ-132 | `direct_on_failure` default `true`; when `false` — `blackhole`; no fail-open | v1 | 3 |
| REQ-133 | Manual override of one server; preserved if the server remained in the subscription, reset only when it disappears | v1 | 3 |
| REQ-134 | Auto-update: disabled by default; 6 / 12 / 24 hours; first run by interval; `crond`; schedule not in UI | v1 | 3 |
| REQ-135 | Atomic subscription replacement; preservation of the previous set on error/empty response | v1 | 3 |
| REQ-136 | Two Xray logs, `logLevel`, 20/50/100 lines | v1 | 3 |
| REQ-137 | `logrotate`: `daily` + `minsize`, fixed 1 MB threshold for the daemon journal and two Xray logs (O-2), `rotate 1`, compression, `copytruncate` | v1 | 3 |
| REQ-138 | No manual log cleanup | v1 | 3 |
| REQ-139 | Dashboard — only critical Xray errors | v1 | 3 |
| REQ-140 | Router's standard DNS for all devices | v1 | 3 |
| REQ-141 | No DNS subsystem, filtering or attribution | v1 | 1 |
| REQ-142 | Non-blocking reminder to reconsider DNS before release | v1 | 0 |
| REQ-150 | UDP by default DIRECT, without firewall blocking | v1 | 3 |
| REQ-151 | UDP allowlist of ports/ranges | v1 | 3 |
| REQ-152 | Always DIRECT above UDP allowlist | v1 | 3 |
| REQ-153 | TCP and DNS do not change because of the UDP rule | v1 | 3 |
| REQ-154 | Model L1–L4 (No. 18) and Dry Run with U9 conflict codes | v1 | 3 |
| REQ-160 | Two Xray logs are displayed; no manual cleanup (combines REQ-136/REQ-138 in traceability) | v1 | 3 |
| REQ-161 | Size threshold is fixed (1 MB, O-2) and not set by the user; `get_rotation` read-only, `set_rotation` absent; threshold is not a hard real-time limit | v1 | 3 |
| REQ-162 | Exactly one compressed archived copy per file; number of archives is not configurable | v1 | 3 |
| REQ-163 | Rotation error does not damage the log and does not stop Xray; recorded in diagnostics | v1 | 3 |
| REQ-164 | Monitoring of RAM/CPU/conntrack, event feed, Telegram, analytics are not implemented in v1 (defer; separate decision) | defer | — |
| REQ-165 | The router's own traffic is not intercepted by the VPN application; standard OpenWrt routing; verification read-only only | v1 | 4 |
| REQ-166 | Fail-closed invariants `FALLBACK_BLOCK` G1–G7 | v1 | 3 |
| REQ-167 | DNS outside Xray and outside `FALLBACK_BLOCK`; no claims about DNS blocking | v1 | 3 |
| REQ-168 | Xray state observability from local gRPC (`ObservatoryService`); `fallback` is derived; start failure is separated from API error | v1 | 3 |
| REQ-169 | Restart: one instance, idempotent rules, `intent`, last-good, without automatic DIRECT | v1 | 3 |
| REQ-170 | Allowlist-UDP without a DIRECT rule; no silent DIRECT when UDP support is absent | v1 | 3 |
| REQ-171 | Composition of diagnostic export, user confirmation, masking of names separately from IP | v1 | 3 |
| REQ-172 | Singleton Xray through the single launcher and `flock`; PID file only for diagnostics; `respawn 3600 5 5` and behavior after retry exhaustion | v1 | 3 |
| REQ-173 | Four-protocol URI parsing with no silent parameter loss | v1 | 3 |
| REQ-174 | Xray JSON import with expansion, ignored-system reporting and strict rejection | v1 | 3 |
| REQ-175 | Non-mutating preview and SID-bound one-shot confirmation | v1 | 3 |
| REQ-176 | Typed model and additive persistence migration | v1 | 3 |
| REQ-177 | Four-protocol compiler and pinned-Xray validation | v1 | 3 |
| REQ-178 | Explicit rejection of unsupported combinations and fields | v1 | 3 |
| REQ-179 | LuCI preview/confirm workflow and ACL | v1 | 3 |
| REQ-180 | Evidence levels and target authorization status | v1 | 3 |
| REQ-181 | Phase 5 deterministic read-only device discovery and classification; source failure/empty/stale/fresh/online/offline/unknown distinction; no polling daemon (2026-12-20, D-20) | v1 | 3 |
| REQ-182 | Phase 5 device list: Online above Offline, deterministic order, metadata/uncertainty, page usable with degraded discovery (D-19/D-20) | v1 | 3 |
| REQ-183 | Phase 5 offline retention indefinite, no cleanup/tombstone, explicit offline-only admin deletion, rediscovery defaults, Policy reconciliation (D-19) | v1 | 3 |
| REQ-184 | Phase 5 `devices.json` v2 persistence, migration, flash-write safety, 256-record explicit limit (D-17…D-20) | v1 | 3 |
| REQ-185 | Phase 5 `vpnmanager.devices` API/ACL/validation/idempotency/audit (D-17…D-20) | v1 | 3 |
| REQ-186 | Phase 5 canonical LuCI Devices page and controls (D-17…D-20) | v1 | 3 |
| REQ-187 | Phase 5 Device Manager desired-state-only boundary with Policy Manager as sole networking owner (D-17…D-19) | v1 | 3 |

**Summary (revision 4, 14.12.2026; Phase 5 specification additions 20.12.2026).** Revision 4 had 92 active definitions: 31 new U9/U9-H (REQ-130…REQ-142, REQ-150…REQ-154, REQ-160…REQ-172) and 8 Task 134 (REQ-173…REQ-180). Phase 5 reconciliation marks REQ-062, REQ-065, REQ-066 and REQ-068 superseded (history preserved) and adds active REQ-181…REQ-187, giving 95 active IDs; the superseded registry now contains 51 IDs. The historical count 106 referred to the revision before U9 and is not used as an arithmetic base. Every active requirement has an acceptance criterion and a stage.

**Task 140 corrective implementation traceability (not a change of requirement meaning).** REQ-168: freshness formula with the approved values `probeInterval=300s`, `max_probe_time=5s`, `grace=2s`, `enableConcurrency=true` gives `TTL = 300 + 2×5 + 2 = 312 s`; diagnostics evaluate the effective selected set of the running configuration (including manual override), distinguish cold start / no data / stale / unavailable, follow the pinned v26.11.9 `alive` semantics for each strategy, and suppress a derived fallback claim when settings are unreadable. REQ-137: `/etc/logrotate.d/vpnmanager` and the `logrotate` package dependency are shipped; Task 144 adds the standard `crond` entry through `postinst`/`postrm`, and the pinned packages feed provides `logrotate`. Target follow-up W-15 real rotation **PASS with limitations** (16.12.2026; flash/RAM measurement and rotation while Xray runs remain open), with no custom timer. Profile API validation and built-in Default deletion protection are documented in No. 12 §3.5 and No. 13 §4.3. Task 146 implements the approved M-10 semantics: `domain` is exact match mapped to Xray `full:`, `suffix` is domain and subdomains mapped to Xray `domain:` with mandatory domain boundary matching; validation rejects malformed domains and matcher prefixes; no `keyword`/`regexp` types are added. Task 146 also adds the `vpnmand` application log writer, bounded read-only logs API and LuCI Logs page for the three fixed approved logs; See No. 12 §3.10, No. 13 §8.1, No. 52 §9.6 and `analysis/146`. Target follow-up (16.12.2026): Logs API, real-browser Logs UI, real rotation and Test Build lifecycle **PASS** on AX3000T with documented limitations; M-10 profile validation, compiled `full:`/`domain:` rules and pinned `xray run -test` **PASS** while real traffic routing was **BLOCKED** (later target-verified in Task 148 below); production APK lifecycle is **NOT RUN / BLOCKED** (`analysis/146` §7).

**Task 146 timestamp follow-up traceability (17.12.2026, code commit `277cdd7`).** REQ-136 and REQ-137: all user-visible Logs metadata (`mtime`), rotation `last_run`, refresh/stale timestamps, Overview `observed_at` and Subscriptions `updated_at` use the shared `view.vpnmanager.datetime` helper with format `DD.MM.YYYY HH:mm:ss UTC±H[:MM]` (or `UTC`). The router timezone comes from the single active `luci.getTimezones` entry; denied/failed/ambiguous/invalid timezone data falls back to explicit UTC, never browser time. API/stored timestamps and raw Xray `access.log`/`error.log` lines are unchanged. All three read ACL groups grant read-only `luci.getTimezones`. Focused tests cover offsets, DST, fallback, invalid values, view consistency and raw-line preservation; real Chrome on AX3000T verified Logs and Overview timestamps, stale notification, raw line preservation, and independence from `America/New_York`/`Asia/Tokyo` browser zones. Final Test Build `20261217T040726Z-277cdd7` (15 files) is installed; see `analysis/146` §8 and `analysis/147` §7.

**Task 148 M-10 real-routing verification (17.12.2026).** The approved semantics are now target-verified by actual traffic on AX3000T, not only by config validation. Temporary product-API profiles `domain:cloudflare.com` (`full:cloudflare.com`) and `suffix:cloudflare.com` (`domain:cloudflare.com`) with `global_proxy:false` generated an explicit DIRECT catch-all; Task 119-style loopback SOCKS test copies passed pinned `xray run -test` and ran under `vpmtestctl serve`. Real HTTPS `/cdn-cgi/trace` requests showed: exact apex -> VPN (`45.136.116.241`, `LT`), www/blog subdomains and `notcloudflare.com` -> DIRECT (`178.66.70.101`, `RU`); suffix apex, `www` and `blog` -> VPN, lookalike -> DIRECT; Xray access-log outbound tags matched trace egress for every case. A missing matched destination failed without killing Xray; recovery and direct WAN/DNS succeeded. `/etc/vpnmanager` and `/etc/config` hashes were restored byte-for-byte, processes/state returned to baseline, no reboot or unrelated change occurred. No code defect; Phase 4 was not yet accepted at the time of Task 148 (historical; Phase 4 was later accepted by the owner on 20.12.2026, Task 169, `analysis/14` §1.7, `analysis/173`). See `analysis/148`, `analysis/149`; No. 23 scenario 160 PASS.

**Task 154 `OBS-152-01` fix and Phase 4 closure traceability (18.12.2026, code commit `748dee0`).** REQ-168: `vpnmanager.status` now returns an explicit `observability` map (`state`, `error_code`, `last_ok_ts`, `observed_at`, `cold_start`, `strategy`, `engine_down`, `servers[]`, optional `fallback`) with no silent struct drop; the ubus boundary regression test fails on old code and passes after the fix. REQ-130, REQ-131: **PASS** for the Phase 4 compiler/status scope (all four strategies generated and product-reported; Observatory config validated with pinned Xray; target traffic evidence from Task 152 reused). REQ-132: **PARTIAL** — `direct_on_failure` compiler logic and host `TestDirectOnFailureFalseUsesBlackhole` pass, and Task 152 test-copy blackhole failed closed, but the product has no `direct_on_failure=false` path: `vpnmanager.config` returns `VM_ERR_UNSUPPORTED: vpnmanager.config.get: method is not implemented in this phase`. REQ-133: **PARTIAL** — manual override pin/clear verified on AX3000T (selector narrowed to pinned server, no fallback, config hash restored); subscription-update override preservation is host-only. REQ-166: **PARTIAL** — static fail-closed invariants and host tests pass; no product `fallbackTag=blackhole` target path. REQ-168: **PARTIAL** — product cold-start, fresh `ok`, engine-down `error`, dead row and derived fallback verified on target; stale beyond 312 s and API-error-while-alive not safely induced. REQ-169/REQ-172: **PARTIAL** — single-instance and recovery boundary tests pass; remaining target recovery rows open. REQ-170: **NOT APPLICABLE** to Phase 4 (Stage 6 allowlist UDP). REQ-173/REQ-177: **PASS** for the Phase 4 compiler scope (host tests and pinned `xray run -test`); broader VMess/Trojan target tunnels remain separate. Full closure classification and the historical **BLOCKED** Phase 4 recommendation at Task 154 are in `analysis/156`; see `analysis/154`, `analysis/155`. Phase 4 was later accepted by the owner on 20.12.2026 (Task 169, `analysis/14` §1.7, `analysis/173`).

**Task 150 Hysteria2 target-verification traceability (17.12.2026).** REQ-173/REQ-177/REQ-180 Hysteria2 target behavior is now verified on AX3000T: imported `srv_9d03e7828e6d` (`protocol:hysteria`, `transport:hysteria`, TLS/SNI/ALPN `h3`, auth present) generated only the Hysteria2 outbound (`protocol:hysteria`, v2, `network:hysteria`, TLS, no TCP transport/alternate server) and passed pinned `xray run -test`; a Task 119/148-style loopback SOCKS copy with `fallbackTag:blackhole` carried real HTTPS traffic under `vpmtestctl serve`. Actual UDP/QUIC was evidenced by Xray-owned UDP socket and conntrack flow `178.66.70.101:54891 -> 45.136.116.241:443` with growing counters; VPN egress `45.136.116.241` (`LT`) differed from DIRECT `178.66.70.101` (`RU`); access log named `srv-srv-9d03e7828e6d`; stable `/robots.txt` SHA-256 matched direct; failure/recovery succeeded; persistent state restored. No code defect; Phase 4 was not yet accepted at the time of Task 150 (historical; Phase 4 was later accepted by the owner on 20.12.2026, Task 169, `analysis/14` §1.7, `analysis/173`). See `analysis/150`, `analysis/151`; `analysis/141` T-06 PASS.
