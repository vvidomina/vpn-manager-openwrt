# Document №14. Stage 2: decisions, contradictions, measurement dependency, readiness

Date: 2026-11-22
Basis: stage 2 assignment, items 5.3, 6, 7.
Statuses: **[У]** approved, **[П]** proposed, **[Т]** requires testing, **[О]** open question.
No coding was performed and the router was not modified.

---

## 1. Decision registry

### 1.1 Previously approved (unchanged)

| № | Decision | Status |
|---|---|---|
| D-01 | IPv4-only for external routing; the IPv6 subsystem is not modified | [У] for the IPv4-only part; **the IPv6 part (detection + guard) is replaced by decision №11 of the v1.0 specification** |
| D-02 | Monitoring 30 s / 8 s / ≤3; **2 consecutive failures → server `DEGRADED` (no failover), 3 → unavailability and switchover** (refined 2026-11-24, C3-15 variant B) | [У] as historical D-02 (intervals [Т]); **superseded for v1 by U9**: this own monitoring model, its 30 s / 8 s / ≤3 attempts parameters and the 2/3 thresholds are historical values only — they are not Xray parameters and not a current project contract. Current U9 uses standard Xray Observatory and strategies (№18 §7) |
| D-03 | Manual selection immediately; auto-return 3 × 5 min; failure does not break the current one | [У]; **reworded by U9**: manual selection is an override of one server (№18 §7.4); there is no auto-return timer. **Updated 2026-12-21 by D-29/D-30:** manual preference is persistent, temporary failover to another available server and return after the approved recovery threshold are required; the U9 “no trying other servers” part is superseded |
| D-04 | VLESS+REALITY, VMess, Trojan work in v1 (historical wording, 22.11.2026). **Extended 14.12.2026:** Hysteria2 (`hysteria2://`, `hy2://`, Xray `protocol: hysteria` version 2 over the Hysteria transport with TLS) is the fourth v1 protocol. Xray JSON import is approved only as a parse → typed-model conversion; arbitrary Xray configuration execution remains outside v1 | [У] (historical part confirmed by D-15; extension approved by the owner on 14.12.2026) |
| D-05 | ubus/rpcd + ACL, no network port | [У] |
| D-06 | Staged apply: validation, preflight, trial with traffic verification, commit/rollback | [У]; **phase boundary fixed 2026-12-19 (Task 165, Option 1):** full staged apply/trial/commit/rollback is assigned to Phase 6 with the Transaction Manager; Phase 4 does not implement it; `config.apply`/`config.discard` return `VM_ERR_UNSUPPORTED` until Phase 6; Stop/Start is not a substitute (see §1.5) |
| D-07 | Restricted — an explicit flag or the user's choice, without heuristics | [У] (formats — [Т]) |
| D-08 | Pre-flight only detects; cleanup is separate, with confirmation and a backup | [У] |
| D-09 | RAM — detailed logs; Flash — a 256 KB ring + 1, rate limit, no secrets | [У] (volume — [Т]); **partially superseded by U9**: the Flash ring journal is replaced by the log model of O-2/№20 §7 (three rotated files, one compressed copy, no event ring) |
| D-10 | Backup composition; unencrypted; Geo/logs/time excluded | [У] |
| D-11 | Conntrack — diagnostics only | [У] |
| D-12 | Do not disable offload globally without proven necessity | [У] |
| D-13 | Subscription/server order is the user's; Restricted does not assign a profile; Pending reconnect | [У] |
| D-14 | "VPN disabled by the user" is a separate normal state; state from six signals | [У] |

### 1.2 Stage 2 design decisions

| № | Decision | Status | Basis / what depends on it |
|---|---|---|---|
| S2-01 | Own `inet vpnmanager` table; fw4 is not modified | **[П]** | A2/A9, D-08; ordering with fw4 — [Т] |
| S2-02 | Routing table 1000, fwmark `0x1000` (occupancy check in preflight) | **[П]** | 100 is taken by `zeroblock`; if occupied, choose the next free one |
| S2-03 | Prerouting hook priority −150 (TPROXY); forward −5 is **not used** — there are no forward chains in v1 | **[Т]** | Verify only for conflicts with fw4 and offload (W-02) |
| S2-04 | DoH transport — the project's own in Go (no `https-dns-proxy`) | **[П]**; **superseded by U9**: there is no DNS subsystem, DNS is the standard router DNS (№18 §6) | the package is not installed; dependence on APK is reduced |
| S2-05 | DNS chain switching without a full dnsmasq restart (reload/SIGHUP), restart only as a last resort with rate limiting | **[Т]**; **superseded by U9**: no DNS chains | P-05 of the old project; to be verified on firmware |
| S2-06 | VPN state is derived; `ACTIVE` only with six fresh signals | **[У]** | D-14 |
| S2-07 | `DISABLED_BY_USER` is not an error and does not start recovery | **[У]** | D-14 |
| S2-08 | Data are JSON files in `/etc/vpnmanager`, atomic writes; UCI is read-only (except the project's own dnsmasq section) | **[П]**; **corrected by U9/decision №62**: UCI is read-only with no exception, there is no dnsmasq section of the project, and the ACL grants no UCI permissions | no `jq`, Go is available; LuCI does not write UCI |
| S2-09 | Stable server ID — a hash of a normalized deterministic canonical string; stable identity attributes documented; mutable parameters (IP) do not change the ID while identity is preserved; a material change → old record + a separate new one; ambiguity → stop and report without moving assignments | **[У]** (OQ-03, 2026-11-24); **superseded by U9**: `srv_id` is an identifier within the current set, re-created on every successful update; identity history and fingerprints are not used; override preservation uses an exact comparison of the normalized connection configuration (№13 §3) | №13 §3, №17 REQ-024/REQ-025 |
| S2-10 | One queue of mutating operations + one network mutex | **[П]** | A10, spec §17.3 |
| S2-11 | Last-good snapshot + phase journal + recovery at startup | **[П]** | D-06; verification T-06 |
| S2-12 | API version 1, `client_token` for idempotency, long operations via `op_id` | **[П]** | Document №12 |
| S2-13 | Limits: 512 servers, 16 subscriptions, 64 profiles, 256 devices | **[Т]** | Verify RAM/startup time |
| S2-14 | Offline devices 90 days, server tombstone 30 days | **[П]**; **superseded by D-17 (2026-12-20) for devices**: offline device records are retained indefinitely, with no automatic cleanup and no tombstone; the server tombstone is not used under U9 per-set `srv_id` semantics | assignment integrity |
| S2-15 | Diagnostics read-only and without secrets; backup/restore is a separate ACL group | **[П]** | D-09/D-10 |
| S2-16 | IPv6 Guard and global IPv6 detection — **deferred (outside v1)** | **[З]** by decision №11 (spec §5) | v2 reserve; risk R3-01 |
| S2-17 | ~~`PRESENT_UNGUARDED`/`GUARD_UNKNOWN`~~ — these states do not exist in v1 | **[З]** by decision №11 | — |

### 1.3 Open questions

| № | Question | Why it is open | What is needed |
|---|---|---|---|
| ~~P-01~~ | ~~Client IPv6 restriction option~~ — **closed as "outside v1"** | spec §5 excludes the Guard and detection; the risk is accepted | on return in v2 — from scratch (W-01) |
| P-02 | AAAA DNS policy | **not applied in v1**: AAAA is not filtered (decision №11) | v2 reserve |
| P-03 | Restricted JSON | no real provider formats | T-07 |
| P-04 | Trial duration and rollback budget | not measured | W-04 |
| ~~P-06~~ | ~~Size/format of the ring journal~~ — **superseded by U9: there is no event journal**; the log model is fixed by O-2 (three files, 1 MB, one compressed copy) and the actual RAM use is W-15 | the event ring is excluded | W-15 |
| ~~OQ-09~~ | ~~Always DIRECT and external Blocklists~~ — **closed 2026-11-24** | approved: ordinary categories are bypassed; `Malware`/`Phishing` are not. **Superseded by U9**: Blocklists are excluded | — |
| ~~OQ-06~~ | ~~Quick Block: UDP or all traffic~~ — **closed 2026-11-24, variant A** | approved at the time: only UDP of the selected device. **Superseded by U9**: Quick Block is excluded; UDP is DIRECT-by-default + allowlist | — (№17 REQ-053) |

### 1.4 Owner decisions on Xray

| № | Decision | Status |
|---|---|---|
| D-15 | Xray is shipped only as the complete standard upstream build `XTLS/Xray-core` (`v26.11.9`, commit `676eaf66…`, registry `main/distro/all`, no local patches); trimmed builds, including the Minimal one from №73, are rejected; the product component is called `xray` | [У] (2026-12-01, details — §12) |
| D-16 | Unexpected Xray child-process termination strategy: `vpnmand` survives, no automatic Xray restart, state becomes `DEGRADED/ENGINE_DOWN`, recovery only by explicit admin action; fail-closed preserved; no implicit automatic DIRECT; parent/child restart semantics are closed — `vpnmand` stays alive, no indirect respawn via parent exit | [У] (2026-12-02, details — §13); **rules 10–11 refined 2026-12-21 by D-22/D-26:** with `direct_on_failure=true` the configured DIRECT fallback applies on engine failure; with `false` VPN-intended traffic stays protected; no restart or implicit bypass is introduced |

### 1.5 D-06 Phase 6 boundary (owner Option 1, Task 165, 2026-12-19)

D-06 remains approved. Its full staged apply/trial/commit/rollback functionality is assigned to Phase 6, together with the Transaction Manager:

- Phase 4 does not implement a partial Transaction Manager and does not claim D-06 is satisfied or implemented in Phase 4.
- Until Phase 6, `vpnmanager.config.apply` and `vpnmanager.config.discard` remain explicitly unsupported and must return the documented predictable `VM_ERR_UNSUPPORTED` result (`method is not implemented in this phase`). They must not pretend to apply staged configuration.
- Stop/Start (`vpnmanager.disable`/`vpnmanager.enable`) is the Phase 4 lifecycle for applying saved settings; it is **not** an approved substitute for `config.apply`/`config.discard` or D-06 semantics.
- The existing Phase 6 Transaction Manager scope is preserved (prepare, validate, outbound preflight, stage policy, start engine, apply policy, trial, commit, rollback, journal/last-good recovery).

### 1.6 Task 165-F1 acceptance and C-11 `apk-tools` platform decision (owner, 2026-12-20; Task 167)

- **Task 165-F1 is accepted** by the owner. Reference: commit `93c512e045f4ef48b4cebb7475bf4f5b593e774a` on `work`, completion report `analysis/167-task165-f1-completion-report.md`, independent audit `analysis/168-task165-f1-independent-audit-report.md`. Original test results and limitations are preserved unchanged.
- C-11's original target test result remains historically **FAIL**. The original target expectation (unsafe package removal refuses with exit 1 and leaves files/data) was not met on OpenWrt 25.12.6 with `apk-tools 3.0.5`; this historical result is not rewritten as PASS.
- The failure of `pre-deinstall` cancellation on the target OpenWrt `apk-tools` implementation is classified as an **external `apk-tools` platform issue, not a VPN Manager implementation defect**, and is accepted as an external platform limitation for the current development stage. This is not a claim that the original C-11 requirement passed.
- Do not implement a custom package manager, package-removal workaround, or changes to `apk-tools` as part of VPN Manager. No `apk-tools` patch, rebuild, installation or upgrade is authorized.
- Until release, use the available **test-install and test-uninstall workflows** (`tools/test-install.sh`, `tools/test-remove.sh` and the existing lifecycle tests) for package lifecycle verification.
- Reassess the target package-manager behavior **before release**; do not assume that the issue has been fixed. Do not claim that Alpine Linux or a later `apk-tools` release has fixed it without exact-version source or reproducible test evidence.
- Residual risk is retained and not silently removed: if an operator runs `apk del` in an unsafe state despite the `pre-deinstall` refusal, package files can be removed, `apk del` can return 0, and a live process can remain until stopped manually. User data and logs remain preserved, and the hook does not kill by PID file or delete lock/PID state.
- Do not perform firmware upgrades, sysupgrade, package-manager upgrades, router reboots or destructive package-removal experiments for this decision.

### 1.7 Phase 4 acceptance (owner, 2026-12-20; Task 169)

- **Phase 4 is ACCEPTED BY THE OWNER** on 2026-12-20. Acceptance covers the Phase 4 work merged from `work` into `main` by Task 169 (completion report `analysis/173-task169-completion-report.md`, independent audit `analysis/174-task169-independent-audit-report.md`). It does not accept Phase 5 or any later phase.
- Acceptance is given **with the explicitly accepted external `apk-tools 3.0.5` limitation** recorded in §1.6. C-11's historical target result remains **FAIL** and is not relabelled PASS; it is not a VPN Manager implementation defect. T-08 and T-14 remain **PARTIAL** under their normative criteria; acceptance does not silently weaken those criteria or turn them PASS. Historical reports keep their time-of-writing results and recommendations.
- **Residual risk retained:** a failed `pre-deinstall` hook may not prevent package removal on target `apk-tools 3.0.5`, and a live process may remain after package files are removed (user data and logs are preserved; the hook never kills by PID file or deletes lock/PID state).
- **Before release:** verify the exact target package-manager version and the upstream fix status, and repeat the relevant package lifecycle test. Do not assume a fix or claim that the external defect is fixed. Acceptance does not claim the external defect has been fixed.
- D-06 and the Phase 6 boundary in §1.5 are unchanged; the W-03 numeric resource threshold and other OUT OF PHASE items are not changed by this acceptance.

### 1.8 Device Manager product decisions for Phase 5 (owner, 2026-12-20; updated 2026-12-21)

These decisions are approved and are not reopened as ordinary design questions. They govern the Phase 5 Device Manager contract. The Phase 5 implementation was prepared and host-tested on `work`; at the time of §1.8 target-router validation had not been executed and Phase 5 was not accepted. The owner accepted Phase 5 on 2026-12-21 in §1.9.

| № | Decision | Status |
|---|---|---|
| **D-17** | **Device identity and model.** A device has exactly two permanent modes: `follow` and `always_direct`. There is no device-level profile assignment and no third permanent mode. A MAC address is the device identity; the canonical form is a lowercase colon-separated unicast MAC. Locally administered unicast MAC addresses are accepted. A new MAC creates a new device record. Neither automatic nor manual MAC merging is supported; a device that appears with a different MAC is a new record. Device groups, group IDs, membership, group routing, group UI/API and bulk operations are excluded from v1 and Phase 5. The UI explains that MAC randomisation can create several records. | **[У]** |
| **D-18** | ~~**Temporary DIRECT.** Finite overlay for 1/6/12/24 hours with absolute UTC expiry, clock trust and one timer.~~ **SUPERSEDED by D-21 (2026-12-21): Temporary DIRECT is removed from v1 and Phase 5 completely.** History preserved only; no field, API, UI, timer, hotplug handler, runtime marker, audit or test exists or is reserved. | **superseded** |
| **D-19** | **List, offline retention and deletion.** The device list has two sections: Online above Offline. Offline records are retained indefinitely until explicit user deletion. There is no automatic expiration or cleanup, no 90-day cleanup candidate and no 30-day tombstone. Deletion is available only in the Offline section and removes the complete device-owned record and settings. A deleted MAC discovered again is created as a new record with default values; old settings are not restored. Deletion is an administrative permission. Device Manager owns desired device state only: it does not write nftables, firewall, fwmark, `ip rule`, routing or DNS. Policy Manager remains the sole owner of project networking resources. | **[У]** |
| **D-20** | **Discovery and safety.** Discovery uses DHCP leases, neighbour information, Wi-Fi association and optional bridge FDB as defined in `analysis/11` §7. DHCP lease alone, stale neighbour information and a dynamic bridge FDB entry never prove current online presence. FDB dynamic entries can persist until the bridge ageing timeout and are supporting/recent-activity evidence only; no invented freshness interval is used. A source failure is distinguishable from a successful empty result and cannot mark all devices offline. An unavailable source must not make the device page unusable or silently show a verified empty list. Device Manager must not create a second daemon, monitoring subsystem, timer daemon, cron job or watchdog. | **[У]**, corrected 2026-12-21 |
| **D-21** | **Temporary DIRECT removed; SIGHUP correction.** Temporary DIRECT is excluded completely from v1 and Phase 5 under the owner decision of 2026-12-21: no `temp_direct`, `expires_at`, temporary state, activation/cancellation API, UI control, timer, NTP hotplug handler, runtime marker/boot ID, related audit or test; no dormant code or reserved methods. Discovery uses only the existing daemon lifecycle and manual/list refresh; the existing `waitForSignals()` SIGHUP handling is logged and ignored and is not a wake-up or reload mechanism. No SIGHUP behaviour change and no NTP hotplug handler are introduced. | **[У]** |

**Superseded device provisions (history preserved, not active).** The following earlier provisions are replaced by D-17…D-21 and remain in the documents only as history: Temporary DIRECT in all forms (superseded by D-21; D-18 and OQ-04 variant A are historical); old temporary durations 5/15/30/60 minutes or unlimited and the old “temporary DIRECT without expiry” UI wording (superseded by D-18/D-21); manual MAC merging and the merge API (superseded by D-17); device groups and group bulk operations (superseded by D-17); device profile assignment through device records and bulk profile operations (superseded by D-17); 90-day offline cleanup, 30-day tombstone and S2-14 device retention (superseded by D-19); device DNS attribution and blocking references (already superseded by U9). Requirement IDs REQ-060…REQ-068, historical decisions №51–№57 and OQ-04 are preserved with superseded markers in the owning documents.

### 1.9 Phase 5 acceptance (owner, 2026-12-21; Task 181)

- **Phase 5 Device Manager is ACCEPTED BY THE OWNER** on 2026-12-21. The accepted source HEAD is `6ec0227c04ea6b8dc6c9b200590f69e304af48ec` on `work`, the nine-commit difference from `main` `2721d068f1c93a2056fdc319aedc0c709590647f`; Task 181 records this acceptance, verifies the final candidate and merges the accepted `work` into `main` with history preserved. Acceptance covers only Phase 5 and the reviewed fixes recorded below; it does not accept Phase 6 or any later phase.
- The accepted implementation includes the fixes in commits `587e274` (sysfs `br-lan` symlink handling in LAN-scope discovery) and `5a92ce4` (stored XSS in the Devices view), together with their regression tests (`TestLanScopeFollowsSysfsSymlink`, `check-devices.js`/`rpc-sandbox.js`).
- The shell quoting corrections in `analysis/179` are included (commits `0ef1b8a`, `9d44e21`): variable expansion and JSON quoting for device/Wi-Fi examples and `/etc/init.d/vpnmanager restart` commands.
- AX3000T target verification is documented in `analysis/180` for the exact Test Build from `5a92ce4` (`20261221T045848Z-5a92ce4`, `build_sha256` `57a5f172…`); that report's execution-time conclusions are preserved unchanged.
- The following remaining limitations are explicitly retained as **accepted residual verification risks** and are not silently reclassified as PASS:
  1. Controlled successful rename, `set_mode` and offline deletion and their audit records were not performed on a dedicated test record.
  2. Real router-side v1 migration was not performed because no genuine v1 fixture was available; migration remains host-tested only.
  3. Separate real non-root LuCI accounts and a genuinely empty live database were not tested.
  4. Destructive fault injection remains host-tested only and was not performed on the live router.
  5. `bridge_fdb` (`/sbin/bridge`) is not installed on the target; it remains an optional discovery source reported as `not_installed` (`limited`).
- Historical reports retain their original execution-time conclusions and are not rewritten to appear accepted at the time. This acceptance does not imply overall product release readiness or acceptance of later phases. D-06 and the Phase 6 boundary in §1.5 remain unchanged, and no Phase 6 work is authorized by this acceptance.

### 1.10 Task 185 acceptance (owner, 2026-12-21; Task 186)

- **Task 185 is ACCEPTED BY THE OWNER** on 2026-12-21. The accepted scope is audit journal parser integrity and validation only; it does not extend the parser implementation scope or authorize later phases.
- Accepted source commit: `1d970bd25c5d7a640d9e4978615d1ed9da34326c` on `work`, containing Tasks 182–185 and their required documentation and reports.
- Independent audit result: no Critical or Major findings in the Task 185 scope.
- Host and WSL2 verification reported PASS: `go test -count=1 ./internal/audit ./internal/devices ./internal/api ./internal/ubus`, `go test -race -count=1 ./internal/audit ./internal/devices`, `go vet ./...`, `gofmt -l` with no files listed, and `git diff --check`.
- Target-router testing was not performed and is not claimed.
- Merge commit: `e0a531e96916c740c2964829159136636ee6ccb3` (`--no-ff`), pushed to `origin/main`.
- Final verified refs: `main` and `origin/main` both `e0a531e96916c740c2964829159136636ee6ccb3`; `work` preserved at `2d50b1796058a65b655c113f108e7956d9f20896`, `origin/work` at `2d50b1796058a65b655c113f108e7956d9f20896`.
- Historical reports for Tasks 182–184 and Task 185 retain their original conclusions and are not rewritten.

### 1.11 DNS Manager included in v1 (owner decision, 2026-12-21; supersedes the former U9 DNS exclusion)

**The previous U9 exclusion of DNS Manager from v1 is superseded.** DNS Manager is included in the v1 product scope and is scheduled for Phase 7, after Phase 6 Routing & Policy Manager and before Phase 8 product UX completion, Phase 9 packaging and Phase 10 Release Candidate acceptance. DNS Manager is an implementation phase, not a post-release reminder or a deferred v2 feature.

**Phase 6 must define the routing/DNS integration contract before routing implementation is finalized. Phase 7 implements DNS Manager using the approved contract. Policy Manager remains the sole owner of nftables, fwmarks, ip rules and routing tables; DNS Manager must not become a competing network-policy owner.**

**This decision does not restore Blocklists, AdBlock, Malware/Phishing filtering, DNS filtering, FakeIP or IPv6 functionality. It does not authorize implementation by itself; implementation remains subject to a separate approved task and its acceptance criteria.**

Consequences recorded in the normative documents:
- `AGENTS.md`, `README.md`, `ROADMAP.md`, `analysis/00-README.md`, `analysis/10`, `analysis/11`, `analysis/12`, `analysis/13`, `analysis/17`, `analysis/18`, `analysis/20`, `analysis/21`, `analysis/22`, `analysis/23`, `analysis/52` are reconciled to this decision.
- The former U9 DNS exclusion (standard OpenWrt DNS for all v1 traffic; DNS Manager absent from architecture/API/model/scope) is explicitly superseded; historical documents retain their original evidence and meaning.
- Retired requirement IDs REQ-040…REQ-049 are not reused; new DNS requirements receive new IDs after the latest active ID.
- The former reminder-only decision to revisit DNS architecture before release is superseded by this implementation-phase decision.

### 1.12 D-187-01 — DNS ownership and temporal behavior clarification (owner decision, 2026-12-21)

**DNS Manager is included in v1 and scheduled for Phase 7. Until Phase 7 is implemented and accepted, standard OpenWrt DNS remains the current behavior and VPN Manager does not manage DNS.**

**DNS Manager owns VPN Manager DNS policy and its approved DNS runtime configuration. It does not automatically acquire write access to `/etc/config/dhcp` or general OpenWrt UCI configuration. Any change to the existing UCI read-only ownership decision requires a separate owner decision.**

**After Phase 7 acceptance, Local and Always DIRECT traffic use the approved DIRECT/local DNS path, while VPN-routed traffic uses the DNS path selected by the approved routing and DNS policy. Bootstrap is governed by a separately defined policy.**

**DNS fallback is independent of traffic fallback. DNS Manager must not silently bypass a selected PROXY DNS policy by using DIRECT/WAN DNS.**

**The existing navigation structure does not require a dedicated DNS top-level tab. DNS settings and diagnostics must be accessible in LuCI after Phase 7, with their placement determined during Phase 8 UX integration.**

**The previous UCI read-only ownership decision, existing traffic-routing priorities, client DoT policy and other approved restrictions remain unchanged unless separately superseded by an explicit owner decision.**

This decision clarifies D-186 and does not supersede it.

### 1.13 Phase 6 owner decisions (2026-12-21; architecture and documentation closure)

These decisions are owner-approved normative input for Phase 6. They do not authorize implementation, router changes, package changes or Phase 7 DNS implementation. Where they refine an earlier decision, the refined scope is stated explicitly and the historical text remains in this register.

| ID | Decision | Status |
|---|---|---|
| **D-22** | **DIRECT setting behavior during VPN failure and manual stop.** The user-facing setting is the Russian UI label `Разрешить DIRECT при сбое VPN` with description `Если VPN-серверы недоступны или Xray аварийно завершился, VPN-предназначенный трафик может идти напрямую через провайдера.` The setting governs all VPN servers unavailable, unexpected Xray termination, explicit user stop, and VPN restoration after `vpnmand` starts at boot. Enabled: VPN-intended traffic may use DIRECT in those situations. Disabled: VPN-intended traffic must be blocked. Always DIRECT devices remain DIRECT in both cases. VPN engine failure and Policy Manager failure are separate failures; `direct_on_failure` never authorizes DIRECT for a Policy Manager or transaction failure. D-16 rules 1–9 and 12 remain unchanged; D-16 rules 10–11 are refined as stated in §13 and D-26: with `false` protective routing remains and traffic is blocked; with `true` the approved configured DIRECT fallback is applied, not an implicit bypass. | **[У]** |
| **D-23** | **Policy Manager, transaction and rollback failure.** If applying a new policy fails, the Transaction Manager preserves or restores the last successfully applied policy. If no previously working policy exists, VPN remains inactive and is not reported protected or active. If restoration of the previous policy fails, the system enters an explicit emergency state (`DEGRADED/POLICY_EMERGENCY`), reports a critical policy error and must not silently remove interception or transition VPN-intended traffic to DIRECT. `direct_on_failure` does not authorize DIRECT fallback for a Policy Manager or transaction failure. Recovery is explicit, observable and consistent with the last verifiably applied network state. A failed policy application is never reported as success. | **[У]** |
| **D-24** | **WAN_DOWN is separate and higher priority than VPN fallback.** `WAN_DOWN` has higher priority than VPN fallback. The system does not switch to DIRECT merely because WAN is unavailable; it preserves network policy. After WAN recovery, VPN operation resumes without a VPN Manager restart. WAN failure is not treated as an unavailable VPN server. | **[У]** |
| **D-25** | **Router boot limitation.** The approved DIRECT/blocking behavior is applied after VPN Manager starts. No separate early-boot protection mechanism, additional init script, daemon or watchdog is introduced before VPN Manager starts. The early-boot traffic-leak risk is explicitly recorded; documentation and UI must not claim VPN traffic is protected before VPN Manager has initialized its policy. After Manager start, behavior follows the approved autostart and DIRECT settings. | **[У]** |
| **D-26** | **Automatic Xray restart postponed; D-16 preserved.** Automatic Xray restart is postponed until after the first release. No retry settings, watchdog or restart loop are implemented. On unexpected Xray termination, the approved DIRECT/blocking behavior from D-22 is applied, `vpnmand` stays available for diagnostics, and recovery requires explicit administrative action. Bounded automatic recovery through the existing ProcessManager/procd is recorded as a future TODO, not implemented or authorized. | **[У]** |
| **D-27** | **Flow Offload compatibility gate.** Software and hardware Flow Offload compatibility with TPROXY is a mandatory compatibility gate. Flow Offload is not automatically disabled or modified. If incompatibility is detected, the Dashboard shows a persistent warning. If compatibility testing demonstrates unsafe traffic bypass, TPROXY activation is refused. **Refined by D-54 (Task 200):** both software and hardware settings must be disabled before TPROXY activation; the warning is shown when either setting is enabled or unknown; Policy Manager refuses Apply when either is enabled or unknown; the Dashboard explains manual disabling in OpenWrt. | **[У]**; refined by **D-54** |
| **D-28** | **Immediate policy changes and affected connections.** Policy changes apply immediately. Only existing connections affected by the change are terminated; there is no global conntrack flush and unrelated devices are not affected. Before confirmation the UI shows the approved warning `Изменение применится немедленно. Текущие соединения устройства могут быть разорваны, после чего трафик будет обрабатываться по новым правилам.` The exact affected-flow identification and termination mechanism is specified and technically verified in Phase 6. | **[У]** |
| **D-29** | **Server health thresholds and selection settings.** The existing Xray Observatory remains the only probe source with `probeInterval: 300s`, the source-fixed 5 s probe timeout, and `enableConcurrency: true`. No parallel server-health manager or own probe is introduced. Availability used for selection treats a server as unavailable after two consecutive failed checks and recovered after three successful checks at five-minute intervals (three consecutive successful Observatory cycles). The raw Xray observation remains visible with its existing freshness semantics. | **[У]** (native limitation recorded in `analysis/21`; mechanism approved by D-34; implementation not authorized) **Superseded in part by D-46/D-51 (Task 188, 2026-12-22):** the two-failure/three-success thresholds and the claim of exact five-minute timestamp intervals are superseded; native Observatory and strategy semantics apply, with single-observation availability and cycle timing as recorded in D-46/D-51. `probeInterval: 300s`, the source-fixed 5 s timeout, `enableConcurrency: true` and "Observatory is the only probe source" remain approved |
| **D-30** | **Manual server preference and recovery.** The manually selected server is a persistent preference. If it is unavailable, the system temporarily uses another available server. When the preferred server recovers according to D-29, the system automatically returns to it. Temporary failover never overwrites the user's manual preference. | **[У]** (override cleanup and fallback lifecycle completed by D-35) **Superseded in part by D-46/D-47 (Task 188, 2026-12-22):** automatic backup/return driven by superseded thresholds is replaced by native selection semantics (D-46) and the manual-selection boundary/gap recorded in D-47; the persistent preference concept remains |
| **D-31** | **Automatic server selection and no-return.** The selected strategy applies during initial server selection. The system does not continuously move between healthy servers. If the active automatically selected server fails, an available replacement is used. When the original server recovers, the system remains on the currently working server and does not automatically return to the previously active server. Existing strategy meanings are not changed. | **[У]** (mechanism approved by D-34; controller behavior completed by D-36) **Superseded in part by D-46 (Task 188, 2026-12-22):** automatic selection is native Xray Balancer/strategy behavior; no manager controller, threshold, sticky-replacement or no-return promise beyond what the exact native strategy provides. Native strategies do not guarantee one persistent active server (`random`/`roundRobin` choose per connection decision) |
| **D-32** | **Phase 6 → Phase 7 effective routing class contract.** Phase 6 owns effective routing decisions. DNS Manager consumes the already computed effective routing class `DIRECT` or `PROXY` through the Policy Manager interface defined in `analysis/11` §3.4. DNS Manager must not implement a duplicate device/profile/routing classifier, must not own nftables/fwmarks/`ip rule`/routes, and must submit DNS interception requests through the Policy Manager interface. No DNS daemon, client, dependency, interception or manager is implemented in Phase 6. | **[У]** |
| **D-33** | **Firewall4 ownership, TPROXY boundary and UDP/QUIC exclusion.** VPN Manager owns a separate nftables table `inet vpnmanager`; it does not modify the internal `inet fw4` table and does not change global OpenWrt firewall configuration. Hook priorities, INPUT acceptance, cleanup and lifecycle follow `analysis/10` §16 and `analysis/11` §3/§3.4. Client TCP follows routing through TPROXY; UDP defaults DIRECT; the user may allow UDP ports/ranges; Always DIRECT outranks the UDP allowlist; DNS is outside the UDP allowlist and belongs to Phase 7; Hysteria2 uses its own UDP/QUIC transport; Xray upstream connections and Observatory probes bypass client interception. No unapproved UDP/443 or application-specific defaults are enabled. | **[У]** |
| **D-34** | **Built-in Xray RoutingService approval and API boundary (P6-01 closure).** The owner approves the built-in Xray `RoutingService` as an internal VPN Manager integration for the existing Xray Manager selection controller. VPN Manager may call only `GetBalancerInfo` and `OverrideBalancerTarget`; `AddRule`, `RemoveRule` and every other RoutingService method remain unused and require a separate owner decision. The listener must be literal IPv4 loopback `127.0.0.1:<port>`; `0.0.0.0`, LAN/WAN addresses, `localhost`, IPv6 loopback, an empty listen value and Unix sockets are forbidden. The service is not exposed to LuCI or LAN/WAN clients. Xray service registration exposes all methods of the registered service, not an arbitrary method allowlist; therefore `AddRule`/`RemoveRule` remain callable by any local process that can reach the loopback gRPC endpoint. Loopback is a transport restriction, not process-level authorization or authentication. This exposure is documented as an accepted security limitation; it is not claimed that unapproved methods are disabled. | **[У]** |
| **D-35** | **Manual preference override cleanup and native fallback lifecycle.** With manually preferred server `P` available, the runtime override targets `P`. When `P` is unavailable, `P` remains the persistent preference and an eligible available backup `B` is used as the temporary runtime override. If `B` becomes unavailable, or no eligible server remains, the runtime override is cleared before native fallback is relied on; no unavailable forced target remains. The exact verified v26.11.9 clear operation is `OverrideBalancerTarget` with `target=""` (the only native RPC clear mechanism; no dedicated clear RPC exists). `P` stays preserved; native balancer `fallbackTag` then resolves according to `direct_on_failure` (`true` DIRECT, `false` blocking). `P` returns only after three consecutive successful five-minute Observatory checks, by setting the override back to `P`; Xray is not restarted for runtime target changes. If `P` is deleted or removed from a subscription, preference and override are cleared, an approved available alternative is selected if one exists, and no dangling target is retained. Override state is runtime-only and is lost on Xray restart; the controller re-derives it from preference and observations. | **Superseded in part by D-46/D-47 (Task 188/192):** the automatic backup/return and three-success recovery contract is replaced by native selection semantics (D-46) and Option B (D-47); the source-confirmed clear operation, restart-loss and deletion cleanup remain valid |
| **D-36** | **Automatic selection controller and no forced return.** In automatic mode no persistent manual preference is created and no target is forced to return to an earlier automatically selected server. The configured native strategy applies to initial selection; on unavailability an eligible available replacement is selected. The controller may use the approved override to keep the replacement stable, but when the replacement becomes unavailable and no eligible server remains it clears the override and allows native `fallbackTag` behavior. When a former server recovers, the controller remains on a working replacement; it never auto-returns. If no override is required by the native strategy for stable selection, the controller does not create one. | **[У]** **Superseded by D-46 (Task 188, 2026-12-22)** for automatic selection: no manager-side selection controller, threshold or forced replacement is added; exact native strategy/Observatory semantics apply. The D-34 RoutingService method/security boundary remains unchanged |
| **D-37** | **Server, subscription and no-server lifecycle.** Subscription update automatically applies the updated server set; on update failure the last-known-good configuration is preserved. If a manual preferred server disappears, an available alternative is selected (random available alternative when no other approved choice exists); the runtime override is cleaned, never dangling. A change requiring Xray restart warns about possible disruption and uses controlled application. Deleting an inactive server is immediate. Deleting the active server selects a random available remaining server (or, for an active manual preference, the approved alternative) and cleans the override. Deleting a subscription removes its servers but preserves profiles and routing rules; the last subscription may be deleted. If no server remains, Xray stays stopped, autostart cannot start it, no dangling preference or override remains, and adding a subscription later does not automatically start Xray. Autostart preference is preserved across upgrade; unnecessary Xray restarts are forbidden. | **[У]** |
| **D-38** | **P6-01 closure and corrected blocker scope.** P6-01 is closed as an owner-decision blocker by D-34. Historically it affected REQ-205/REQ-206 and final Phase 6 acceptance only; it never blocked independent TPROXY, Policy Manager or Transaction Manager work except where a concrete dependency existed. REQ-205/REQ-206 remain mandatory implementation and verification requirements; final Phase 6 acceptance still requires all mandatory routing and selection requirements to pass. Closing P6-01 does not implement, accept or mark complete Phase 6 or any requirement. Report 191 retains its historical BLOCKED conclusion; this decision supersedes only the blocker status. | **[У]** |
| **D-39** | **Normalized routing-rule model and bounded semantics (Phase 6 target).** Xray is the only runtime routing engine. VPN Manager owns and validates one normalized profile/rule model, provenance and generated Xray configuration. Rule semantics are bounded: different condition types in one rule are AND; multiple values in one condition are OR; rules have explicit priority order and identity; first match determines the action; actions are DIRECT, PROXY and BLOCK with exact Xray outbound mapping; every generated configuration has an explicit deterministic default/catch-all and never relies on Xray's accidental first-outbound default. Global Proxy (explicit default PROXY with optional ordered exceptions), Global Direct (explicit default DIRECT with optional ordered exceptions) and Selective Routing (ordered rules plus explicit default DIRECT/PROXY) preserve existing product semantics over one compiled rule/default structure; no preset discards rules; no default silently becomes BLOCK. Nested AND/OR, arbitrary NOT, user expressions/scripts, keyword/regexp conditions and LAN-client process/application matching are excluded. Source/device identity and Always DIRECT remain Policy Manager responsibilities. BLOCK is an approved rule action for Phase 6 and supersedes earlier U9 text that profiles have no blocking category; Always DIRECT and L1/L2 precedence remain above profile rules. Invalid or ambiguous rules are rejected, not reinterpreted. Phase 6 implementation must validate generated config with the pinned Xray binary before activation. | **[У]** **Refined by D-52 (Task 188, 2026-12-22):** one condition group per condition type per rule; duplicate groups of the same condition type in one rule are rejected (never merged or guessed), so each rule maps unambiguously to one flat Xray rule object |
| **D-40** | **HAPP routing input boundary and DSL boundary.** HAPP is an approved input/reference profile format, not a runtime routing engine. Import maps supported HAPP routing fields into the normalized VPN Manager model, preserves declared group precedence and rule order rather than flattening to unordered arrays, and reports imported, ignored, unsupported and attention-requiring fields plus semantic differences. HAPP site/IP lists map to DIRECT/PROXY/BLOCK rules; `GlobalProxy` sets the explicit default while rules remain exceptions; `RouteOrder` is a dash-joined group order string of `block`/`proxy`/`direct` (six permutations, repeats ignored, first matching group wins; group covers Sites+Ip), and an absent/unrecognized value is flagged rather than guessed; `DomainStrategy` maps only to verified native values; `Geoipurl`/`Geositeurl` are provenance/source checks, not permission to download arbitrary URLs; `LastUpdated` is metadata. HAPP DNS fields (`RemoteDNS*`, `DomesticDNS*`, `DnsHosts`), `FakeDNS` and `UseChunkFiles` are not implemented in Phase 6: DNS belongs to Phase 7 and FakeDNS/chunk files are unsupported until separately approved. No silent dropping or reinterpretation of fields is allowed. Mihomo and sing-box are not HAPP inputs. | **[У]** |
| **D-41** | **Mihomo and sing-box permanent exclusion.** Mihomo/Clash and sing-box are permanently excluded from project compatibility: no import, no Mihomo rule providers, no sing-box formats, no `.srs` support, no conversion adapters, no runtime dependencies and no future compatibility commitment. They may be used only as background research and never shape the architecture into compatibility obligations. No new external routing format is added without a separate owner decision. | **[У]** |
| **D-42** | **RoscomVPN data source and artifact boundary.** RoscomVPN is the selected source for GeoIP, GeoSite and approved routing inputs: `hydraponique/roscomvpn-geoip`, `hydraponique/roscomvpn-geosite`, `hydraponique/roscomvpn-routing`. The product uses the native Xray/V2Ray `.dat` GeoIP/GeoSite artifacts; `.mrs`/`.srs` and other community formats are not used. Canonical mutable release URLs are `https://github.com/hydraponique/roscomvpn-geoip/releases/latest/download/geoip.dat` and `https://github.com/hydraponique/roscomvpn-geosite/releases/latest/download/geosite.dat`; versioned release tags are valid pinned inputs where configured. RoscomVPN GeoIP categories are limited to the published set (`direct`, `whitelist`, `private`) and GeoSite categories use RoscomVPN names (`category-ru`, `category-geoblock-ru`, `whitelist`, `private`, `youtube`, `telegram`, `github`, and others); standard `geoip:ru` or `geosite:google` categories must not be assumed. Public `.sha256` sidecars are unsigned (accepted limitation). Bundling `.dat` files in the VPN Manager package is not approved (D-48); the package-shipped seed option is eliminated; initial provisioning remains an open owner decision (manual placement or a separately approved bootstrap). Source selection is not reopened without a concrete defect. | **[У]** |
| **D-43** | **Native Xray geodata updater ownership and initial 24-hour schedule.** RoscomVPN publishes data; Xray downloads, replaces and reloads it through native `geodata` configuration (`cron`, `outbound`, `assets[].url/file`); VPN Manager configures supported URLs/schedule and exposes honest status/errors. VPN Manager introduces no parallel downloader, updater daemon, cron job, conversion pipeline or data manager. Initial normative schedule is `@every 24h` (24 hours), suitable for GeoIP's daily cadence and low update volume; it is configurable through the native `geodata.cron` field (standard cron or `@every` >= 1 minute), not fixed in Xray. The updater uses HTTPS; configured URLs must be asset locations, initial `.dat` files must already exist in the asset directory `/usr/share/xray`, and the generation uses the existing `direct` outbound for deterministic non-tunnel download. Native updater runs only at scheduled times (no immediate startup run) and has no catch-up. Target resource acceptance remains a separate gate. | **[У]** |
| **D-44** | **Native geodata updater limitations and honest status.** Verified v26.11.9 native updater limits are normative constraints: no checksum/signature/content-protobuf validation at download; assets update sequentially, not as an atomic pair; reload of GeoIP then GeoSite can leave mixed in-memory versions if the second reload fails; per-registry rollback restores files but does not prove pair atomicity; no fsync; hard kill mid-swap can lose a target file; no status API/metrics/last-result; info-level logs may be invisible at default level; missing initial files/startup fatal; no startup cleanup of temp files; no retry loop. Last-known-good files are preserved on download/reload failure where the native swap permits; no stronger claim is made. VPN Manager reports only observable file presence/size/mtime and sanitized observed Xray errors, never invented success. No workaround downloader or patch is introduced. | **[У]** |
| **D-45** | **Sniffing, domain strategy and routing safety.** Phase 6 uses native Xray sniffing on the TPROXY inbound for routing, with `routeOnly: true` (set explicitly; verified native field) so the original destination is not rewritten; sniffing protocols are limited to verified HTTP/TLS/QUIC behavior. When sniffing fails or the destination protocol/domain cannot be determined, domain rules do not match and ordered IP/port rules then the explicit default apply; unknown domain information must not create an accidental DIRECT path. Profile `domain_strategy` remains a native Xray routing setting with verified values `AsIs`, `IPIfNonMatch`, `IpOnDemand` and existing semantics; it does not install DNS interception, DNS Manager or DNS policy. DNS remains Phase 7. No DNS lookup is invented as a routing feature, and no arbitrary NOT/regexp shortcut is added. | **[У]** **Refined by D-50 (Task 188, 2026-12-22):** all three values remain in the model/API/HAPP/UI; the Phase 6 → Phase 7 Xray `dns` section ownership/integration contract is defined in D-50; Phase 7 is not implemented |

**Relationship to earlier decisions.** D-29/D-30 restore a bounded form of D-03's preferred-server return for manual selection, but only through the D-29 thresholds and the D-30 preference contract; the U9 per-connection no-other-server rule is superseded for manual preference. D-22 and D-26 refine the literal D-16 no-DIRECT clause only for the explicitly configured `direct_on_failure=true` fallback; D-16's no-restart, explicit-recovery, diagnostic availability and Policy Manager failure boundaries remain in force. D-29/D-30/D-31 supersede the U9 statement that the application has no health interpretation and no selection controller; the source of probes is still Xray Observatory, not an own probe. D-34 closes P6-01 and supersedes the earlier `api.services` single-service limitation; the two approved methods are bounded by D-34. D-35/D-36 complete D-30/D-31 with mandatory override cleanup. D-38 closes the P6-01 blocker without changing report 191 history. D-39 supersedes the U9 statement that profiles have no BLOCK action; it does not introduce nested logic or a second routing engine. D-42/D-43/D-44 supersede the Task 144 note that geodata update management had no assigned owner/phase. D-45 preserves D-32 and Phase 7 DNS ownership.

### 1.14 Task 188 owner decisions (2026-12-22; exact-version Phase 6 corrections)

These decisions correct the Phase 6 architecture after the independent audit of Task 187 and the owner's 2026-12-22 decisions. They refine or supersede earlier decisions only where stated; all other decisions remain unchanged. Documentation/architecture only: no implementation, router, package or runtime change is authorized.

| ID | Decision | Status |
|---|---|---|
| **D-46** | **Automatic server selection is native Xray Balancer/strategy behavior.** Automatic selection belongs to the native Xray Balancer and the selected native strategy; native Observatory observations determine candidate availability exactly as implemented. No custom health manager, polling loop, timer, controller, probe source or parallel selection subsystem is added. The two-consecutive-failure and three-success recovery thresholds (D-29) and the Xray Manager automatic controller/no-return contract (D-31/D-36) are superseded. A single failed observation can make an outbound unavailable to native strategies (for `random`/`roundRobin` Observatory filtering applies only when `fallbackTag` is configured; unobserved candidates are treated as alive; `leastPing`/`leastLoad` use observed alive candidates). `random` and `roundRobin` choose per outbound/connection decision and do not promise one persistent active server. No automatic return, no sticky replacement and no "no continuous movement" promise is made beyond the exact native strategy behavior; existing strategy meanings are not reinterpreted. Manual preference remains a separate concept (D-47). | **[У]** |
| **D-47** | **Manual selection and RoutingService boundary; CLOSED — owner-approved Option B for v1.** VPN Manager may call only `GetBalancerInfo` and `OverrideBalancerTarget`; `AddRule`/`RemoveRule` remain unused/unapproved; the listener stays literal IPv4 loopback `127.0.0.1:<port>`; service registration exposes the full service to local processes and loopback is not process authorization (D-34 unchanged). Source-confirmed manual capabilities are: set override P; see override and principle target via `GetBalancerInfo`; clear with `OverrideBalancerTarget(target="")`; override wins over strategy/liveness/`fallbackTag`; target is not validated; override is lost on Xray restart; changes affect new connections, not promised to migrate existing connections. The Task 187 manual lifecycle (P available → P; P unavailable → temporary backup B; recovery after three consecutive five-minute checks → return P; automatic cleanup on B unavailability) is **superseded** as a source-native behavior: it requires manager-side selection control/thresholds and availability-driven override changes that D-46 forbids without explicit owner approval. **Limitation recorded by Task 192 (Option B):** an override to an unavailable server can bypass `fallbackTag` until the user clears it; no automatic cleanup is provided. **Task 192 resolution (evidence-based):** Option A's automatic backup/return requires a manager-side controller that reads Observatory status and calls `OverrideBalancerTarget` on availability changes; that is a custom health controller/timer, which D-46 forbids. Native Xray `override` is a static string: `PickOutbound` uses it whenever it is non-empty without checking liveness, and no native backup/return/recovery exists. Therefore **Option B is selected for v1**: manual mode is a runtime override set and cleared by explicit user action; it is cleaned on server removal, subscription change, config apply and Xray restart. An override to an unavailable server can bypass `fallbackTag` until the user clears it; no automatic backup/return is provided. Automatic backup and return move to the post-v1 TODO list. This is not a subjective difficulty judgment; the exact missing native capability is health-aware automatic override replacement and recovery, which the two approved RPC methods cannot provide without a custom controller. | **[У]** — **CLOSED** (Task 192, owner-approved Option B for v1; Option A superseded/not selected; automatic backup/return moved to post-v1 TODO) |
| **D-48** | **GeoIP/GeoSite installation bootstrap conflict (owner UX vs exact v26.11.9 source).** The approved UX is: the LuCI Routing tab offers installation of standard RoscomVPN GeoIP/GeoSite datasets; the user explicitly confirms; Xray's native geodata updater is the only download/update mechanism; no parallel `wget`, helper downloader, seed supplied by a hidden mechanism, separate process/daemon/cron or conversion pipeline without explicit owner approval. Exact v26.11.9 source shows Xray **cannot** download missing initial assets: `infra/conf/geodata.go` validates only URL/cron; `app/geodata.New` rejects any asset whose path fails `filesystem.ResolveAsset` (`os.Stat`; missing/non-regular file is an error), and routing geodata matchers also fail at startup when referenced `.dat`/codes are missing; `Instance.Start` only starts cron and the first run occurs at the first scheduled instant (no immediate run/catch-up). Therefore the UI-confirmed initial installation cannot be satisfied by Xray itself when one or both `.dat` files are absent. **Task 192 resolution:** bundling the initial `.dat` files in the VPN Manager package is **not approved**; neither `.dat` is shipped in the package. The package-shipped seed option is eliminated. Initial provisioning remains an open owner decision between (1) explicit operator/manual placement or (3) a separately approved one-time bootstrap downloader outside Xray. The native Xray updater remains the only download/update mechanism once files exist. Upstream references: roscomvpn-geoip commit `4f524cff7da1a52312d7cf78ff12bc0d4bdfb3b4` (2026-12-21); roscomvpn-geosite commit `aa059fc6ac00fa381d474896c7e959873d9bdc59` (2026-11-25); roscomvpn-routing commit `f0fad01b4bc00a2a1b80644db1c3aa1c117f8c40` (2026-12-22). No workaround is implemented or implied; GeoIP/GeoSite rules are unavailable until the assets exist and the engine has loaded them. | **[У]** — **CLOSED for bundling** (Task 192: bundling not approved; package-shipped seed eliminated; only the initial-provisioning choice remains open: manual placement or a separately approved bootstrap) |
| **D-49** | **Native updater resource risk and AX3000T evidence boundary.** Keep the native Xray geodata updater; do not replace it pre-emptively and add no custom downloader/updater. Exact v26.11.9 source facts: 30 s read-idle timeout and 30 s TLS handshake timeout; **no total download deadline**; 256 MiB post-decompression cap; sequential per-asset download to same-directory temp files; no free-space preflight; `SkipIfStillRunning`; no checksum/signature/content validation; no fsync; sequential non-atomic pair swap/reload (rollback is file-only; both `IPReg.Reload` and `DomainReg.Reload` are invoked before errors are combined); no status API/last-result; no startup run/catch-up; missing initial files fatal; info logs may be invisible at default level. Existing OpenWrt/platform capabilities may be used only for read-only preflight/monitoring (file presence/size/mtime, free-space and storage observation, sanitized Xray logs) and must not become a second updater or interfere with Xray ownership. File size is not RAM; AX3000T peak RAM/CPU/storage/reload/live-traffic/hard-kill behavior remains NOT TESTED until an authorized scenario 286 window. Residual risk may be accepted by the owner after that evidence; no target value is invented. | **[У]** |
| **D-50** | **`domainStrategy` values and stable Phase 6 → Phase 7 DNS integration contract.** All three native values `AsIs`, `IPIfNonMatch`, `IpOnDemand` remain in the normalized model, API, HAPP import and UI; no restriction to `AsIs`. Exact v26.11.9 source: `RouterConfig.getDomainStrategy` lowercases and maps only `ipifnonmatch`/`ipondemand`, every other value silently becomes `AsIs` (the product rejects non-whitelisted values); `Router.Init` receives the `dns.Client` feature; without a `dns` app the core injects `localdns` (system resolver); `IpOnDemand` attaches the DNS client before the first rule pass, `IpIfNonMatch` runs a second pass after DNS resolution when the first pass did not match; lookup errors fall back to existing/nil IPs; `skipDNSResolve` prevents recursion for DNS-owned outbound resolution. **Contract:** Phase 6 routing compiler emits only `routing.domainStrategy` and never owns DNS policy or emits a `dns` section; the generated Xray configuration reserves the top-level `dns` section as the sole Phase 7 DNS Manager integration point (DNS Manager supplies this section through config generation as its owner; Phase 6 validates the merged config with pinned `xray run -test` without interpreting it). Data flow: DNS Manager policy/config → generated Xray `dns` section → Xray routing's `IPIfNonMatch`/`IpOnDemand` lookups; DNS interception/traffic steering requests go through Policy Manager `RequestInterception`; DNS Manager remains sole owner of DNS policy/runtime and never owns nftables/fwmarks/`ip rule`/routes; Policy Manager remains sole owner of those resources. Until Phase 7, no `dns` section is emitted and lookups use the standard default system resolver as current behavior; invalid Phase 7 DNS configuration fails validation/startup and must not be masked or given a silent DIRECT fallback. Phase 7 implementation is not authorized or claimed by this contract; the routing model/API/HAPP/UI remain stable when Phase 7 adds `dns` configuration. | **[У]** |
| **D-51** | **Observatory interval wording correction (MIN-01).** Exact v26.11.9 source (`app/observatory/observer.go`): with `enableConcurrency: true`, a cycle starts all probes, waits for all results, then sleeps the configured `probeInterval`; `last_try_time`/`last_seen_time` are set when a probe result is recorded (completion time), not at cycle start. There is no fixed start-to-start interval guarantee. Normative wording uses "consecutive successful Observatory cycles at the configured probe interval (300 s)" and distinguishes cycle completion, next-cycle delay and observation timestamps; exact "five-minute intervals" between observation timestamps is not promised. Discovery/cycle timing remains `analysis/20` §7.2 and §11. | **[У]** |
| **D-52** | **Normalized rule condition uniqueness (MIN-02).** A rule has at most one condition group per condition type; duplicate groups of the same type in one rule are rejected by validation (not merged, not guessed). Different condition types in one rule are AND; values inside one group are OR; this maps unambiguously to one flat Xray rule object. No nested AND/OR, NOT, expressions or general rule engine is added. | **[У]** |
| **D-53** | **Xray internal routing DNS lookup context (M-01; CLOSED by owner-approved Option A, Task 192).** Exact pinned v26.11.9 source (`app/router/router.go`, `features/routing/dns/context.go`, `app/dns/dns.go`) establishes that Xray routing can perform internal DNS lookups for `IPIfNonMatch` and `IPOnDemand`, but the routing DNS context calls `LookupIP(domain, dns.IPOption)` and the Xray DNS client interface does not receive the originating LAN client's identity or effective routing class. Therefore Xray internal routing DNS lookups are router-originated lookups and must be governed by a separately defined router-global DNS policy; they must not be represented as per-client DNS requests or assumed to inherit the per-client DNS path selected by Policy Manager. The DNS Manager must distinguish router-originated Xray internal routing lookups from DNS requests originating from LAN clients; the resolver policy for Xray internal lookups was a separate architecture decision; it is resolved by the owner-approved Option A below. **Task 192 resolution (owner-approved Option A):** Phase 6 does not implement router-global DNS policy, DNS interception or DNS redirection for router-originated traffic. Router-originated traffic remains DIRECT. Phase 6 provides the stable effective client routing-class contract (`DIRECT` / `PROXY`) required by Phase 7. DNS Manager in Phase 7 owns DNS policy and DNS runtime behavior. DNS Manager must use the approved Policy Manager integration interface (`RequestInterception`) for any required interception/routing-policy requests. No temporary DNS mechanisms, duplicate DNS ownership or unnecessary dependencies are introduced in Phase 6. Option B (reconsider architecture with custom Xray DNS context propagation or a client-aware DNS subsystem) is not selected; it would require new technical evidence and may introduce additional complexity or dependencies. The Phase 6 / Phase 7 DNS integration contract is now defined at the architecture level by this decision; Phase 7 implementation remains a separate authorized task. All three `domainStrategy` values remain supported; their semantics are not removed or silently altered. | **[У]** — **CLOSED** (Task 192, owner-approved Option A; Option B not selected) |

**Task 188 supersession summary.** D-46 supersedes D-29 thresholds, D-31 automatic controller/no-return and D-36; D-47 supersedes D-35's manual backup/return controller and selects Option B (CLOSED by Task 192, owner-approved); D-48 refines D-43 for initial installation (bundling not approved; CLOSED for bundling by Task 192, only the initial-provisioning choice remains an owner decision); D-49 records native updater resources/limits under D-44; D-50 refines D-45 for `domainStrategy`/DNS integration; D-53 records the Xray internal routing DNS lookup context limitation and is CLOSED by Task 192 owner-approved Option A (M-01); D-51 corrects interval wording; D-52 refines D-39. D-49 is clarified by Task 189: native updater resource risks are documented known limitations with owner risk acceptance pending AX3000T target verification (M-02). D-34, D-37, D-38, D-39 (except D-52), D-40, D-41, D-42, D-43 (except D-48), D-44, D-45 (except D-50) and D-22…D-33 otherwise remain in force. Historical report `analysis/192` and completion report `analysis/193` retain their time-of-writing conclusions; Task 188 report `analysis/194` records the corrections and source-verification matrix.

### 1.15 Task 192 consolidation (2026-12-22; P6-02/P6-03/P6-04)

These decisions consolidate the owner's 2026-12-22 positions with exact-version source verification. They refine D-47, D-48 and D-53 only; all other decisions remain unchanged. **Status:** D-47 (Option B) and D-53 (Option A) are **CLOSED** by owner-approved decisions; D-48 is **CLOSED for bundling** (not approved) and leaves only the initial `.dat` provisioning method as an owner decision. Documentation only: no implementation, router, package or runtime change is authorized.

| ID | Resolution |
|---|---|
| **D-47** | **CLOSED — Option B selected for v1 (owner-approved).** Option A is superseded/not selected. Option A's automatic backup/return requires a manager-side controller that reads Observatory status and calls `OverrideBalancerTarget` on availability changes; that is a custom health controller/timer, which D-46 forbids. Native Xray `override` is a static string with no health-aware fallback. Manual mode is a runtime override set and cleared by explicit user action; cleaned on server removal, subscription change, config apply and Xray restart. An override to an unavailable server can bypass `fallbackTag` until the user clears it. Automatic backup and return move to the post-v1 TODO list. |
| **D-48** | **CLOSED for bundling — bundling of initial `.dat` files is not approved.** Initial `.dat` files are not bundled in the VPN Manager package; the package-shipped seed option is eliminated. Only the initial-provisioning method remains an open owner decision: explicit operator/manual placement or a separately approved one-time bootstrap. The native Xray updater remains the only download/update mechanism once files exist. |
| **D-53** | **CLOSED — Option A selected (owner-approved).** Option B is not selected. Phase 6 does not implement router-global DNS policy, DNS interception or DNS redirection for router-originated traffic. Router-originated traffic remains DIRECT. Phase 6 provides the stable effective client routing-class contract (`DIRECT` / `PROXY`) required by Phase 7. DNS Manager in Phase 7 owns DNS policy and DNS runtime behavior and uses the approved Policy Manager integration interface for any required interception. No temporary DNS mechanisms, duplicate DNS ownership or unnecessary dependencies are introduced in Phase 6. |

**Relationship to earlier decisions.** D-47 refines D-35 and supersedes the D-30/D-35 automatic backup/return contract; the persistent preference concept and D-34 RoutingService boundary remain. D-48 refines D-42/D-43 and eliminates the package-shipped seed option. D-53 is CLOSED by owner-approved Option A (Task 192), resolving the owner decision recorded in Task 188/189 and closing the architecture-level DNS integration contract; Phase 7 implementation remains a separate authorized task. Minor finding m-03 from `analysis/192` is resolved: bundling is not approved; the unsigned checksum sidecar remains an accepted limitation.

### 1.16 Task 200 decisions (2026-12-24; TPROXY integration, firewall4, Xray readiness, AX3000T validation)

These decisions were owner-approved for Task 200 and are implemented without reopening D-47, D-48, D-53 or DQ-09.

| ID | Resolution |
|---|---|
| **D-54** | **Flow Offload prerequisite.** Both Software Flow Offload and Hardware Flow Offload must be disabled before TPROXY activation. The user disables them manually in OpenWrt; VPN Manager never changes UCI or either setting. The Dashboard reads the same Policy Manager capability result and shows both states separately; it warns when either setting is enabled or unknown, never presents unknown as disabled, and explains that both must be disabled manually in OpenWrt. Policy Manager refuses Stage/Apply (server-side, even if the UI is bypassed or stale) when either setting is enabled or unknown. After both are confirmed disabled, Apply may proceed if all other prerequisites pass. Selective Flow Offload for DIRECT traffic is deferred to the post-v1 TODO list. |
| **D-55** | **Router management-plane protection (Task 203, 2026-12-24).** LAN traffic addressed to the router itself is never routed into the client TPROXY path. Policy Manager applies `fib daddr type local return` before every set lookup and TPROXY rule in its own table, covering all router-local IPv4 destinations and services (SSH, LuCI and other local TCP/UDP). This does not exempt forwarded client traffic or alter Always DIRECT, DNS/53, UDP policy or router-originated DIRECT behavior. The rule is installed atomically with the policy generation, read back and verified; missing, malformed or unverifiable protection fails Apply and restores/removes the table. API/ubus registration completes before any component can apply interception; failed registration prevents component startup. Clarified in Task 204 (2026-12-25): an explicitly empty `-ubus-socket` is not a successful registration; with effective intent enabled, startup refuses before `Core.Start`, and ubusd connection failure, object registration rejection, partial registration, registration timeout or cancellation refuse in the same way and release the transport. With effective intent disabled, an empty socket remains a non-intercepting diagnostic mode: Xray does not start because intent is disabled and Policy Manager does not Apply because no Xray process is running. D-16, D-22, D-23, D-25 and D-26 are unchanged. This corrects the previous Policy Manager implementation, which omitted the local-destination exclusion. | **[У]** (Task 203; clarified Task 204) |
| **Xray listener and readiness contract** | Xray Manager owns one fixed transparent inbound: Xray v26.11.9, `dokodemo-door`, `followRedirect: true`, TCP and UDP, `sockopt.tproxy: "tproxy"`, wildcard IPv4 bind (`listen: 0.0.0.0`), fixed port `18081` defined once in `internal/xray` and passed through the component contract. Ordinary access is prevented by firewall policy, not by the bind address. Readiness is a structured snapshot, not a boolean: Xray PID and start time, active config generation and SHA-256 hash, expected address/port, separate TCP/UDP socket results, separate TCP/UDP `IP_TRANSPARENT` results, evidence, snapshot ID and observation time. A positive result requires matching running process identity, matching active configuration identity, both expected wildcard sockets owned by that Xray process at the expected port, and `getsockopt(IP_TRANSPARENT)==1` for both. Socket ownership/options are verified with approved `pidfd_open`/`pidfd_getfd` (no added capabilities, no privileged helper); unavailable, unsupported, permission-denied, stale, partial or contradictory evidence is UNKNOWN/not-ready and Apply is refused. The pinned binary creates a dual-stack wildcard socket for `0.0.0.0`; readiness accepts it only as an IPv4 wildcard listener when the address is `::` and `IPV6_V6ONLY==0` (no IPv6 interception is added), otherwise it refuses. |
| **Firewall4 integration** | The package ships `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft` with the single rule `meta mark 0x1000 iifname "br-lan" meta l4proto { tcp, udp } accept comment "vpnmanager:tproxy-input"`. Installed firewall4 renders it at `chain-prepend` of `inet fw4` `input`. Policy Manager verifies the exact admission rule exists before any blocking/diverting rule and never edits `inet fw4`, zones or unrelated rules. There is no port exception, no separate-table ACCEPT assumption and no takeover of `inet fw4`; the file is package-owned and removable with the package. |
| **Lifecycle and local failure** | Planned disable/stop/restart removes interception before the listener stops (Xray start then policy Apply on enable; policy Remove then Xray stop on disable; reverse component stop order on shutdown). Unexpected Xray process loss immediately invalidates readiness; the kernel policy, including terminal drop for selected PROXY traffic, stays in place and no automatic PROXY-to-DIRECT/WAN fallback is performed solely because of local Xray failure. Interception resumes only after fresh structured readiness and a successful Apply. The separately approved server-unavailable fallback policy is not overridden. No persistent journal or new transaction subsystem is introduced. |
| **TPROXY wording correction** | TPROXY does not rewrite the packet's destination IP address or port. The original destination is preserved and the packet is delivered to the local transparent socket through policy routing and `IP_TRANSPARENT`. |

**Operational context (not VPN Manager runtime behavior).** The owner authorized the Task 200 agent to disable/apply/restore both Flow Offload settings on the AX3000T as a test-only operation. The original persistent values were `flow_offloading=1` and `flow_offloading_hw=1` with a live `flowtable ft` (`flags offload`). The test set both to `0`, committed firewall UCI, ran `fw4 check` and `fw4 reload`, verified rendered/runtime flowtable absence while `inet fw4` INPUT remained `policy drop` and connection state was not flushed, then restored `1`/`1` with `fw4 check`/`fw4 reload` and verified the runtime flowtable returned. No policy remained active. No reboot, networking restart, conntrack flush/deletion, package operation, WAN/LAN change or unrelated firewall/zone change was performed. Target activation of the new product build was NOT TESTED because Task 200 §7 forbids package install/remove and the router runs the previous `vpnmand` build without the new listener.

---

## 2. Contradictions and unresolved points

| № | What contradicts / does not add up | Assessment | How to close |
|---|---|---|---|
| C2-01 | D-01 (guard) ↔ spec §5 (no guard in v1) | **Closed:** the newer decision №11 | №21 C3-01, R3-01 |
| C2-02 | D-08 forbids changing firewall; in v1 nothing is written into forward | **Withdrawn:** there are no forward chains | S2-03 |
| C2-03 | Offload may bypass per-device/Guard | not verified | W-02 |
| C2-04 | An unencrypted backup contains tokens (D-10) | approved, but the risk remains | warning + mode 0600 |
| C2-05 | Restore excludes Geo, but profiles reference Geo | `Invalid` is possible after a restore | check that geo is present at restore |
| C2-06 | Spec §13 speaks of three configuration states, D-14 adds system states | different axes, not a conflict | terminology in document №10 §5 |
| C2-07 | DNS switching without a dnsmasq restart is not proven | a restart may be required. **Superseded by U9**: no DNS chains | S2-05, test |
| C2-08 | "PRESENT_GUARDED" depends on the correctness of the project's own rule | the rule itself may fail to install. **Outside v1** (decision №11) | — |
| C2-09 | Entity limits are not verified for RAM | OOM risk | S2-13, test |
| C2-10 | The Restricted flag may be absent from a provider | manual selection — approved | T-07 |

---

## 3. Architecture dependency on W-02…W-09 (W-01 is forbidden in v1 and conditions nothing)

| Test | Which decision depends on it | Can the design variant be adopted temporarily | What changes on a negative result |
|---|---|---|---|
| **W-01** client IPv6 egress | ~~P-01/S2-16~~ — **forbidden in v1** (spec §5; OQ-01 closed) | there is no test in v1 and none is planned | on return of the IPv6 guard — from scratch, v2 only |
| **W-02** offload A/B | D-12, per-device | yes: design without globally disabling offload | targeted exclusion of traffic from the flowtable; chain priority changes |
| **W-03** standard Xray Observatory load and behavior | U9 (Observatory and strategies); D-02 historical only | yes: the approved U9 configuration `enableConcurrency: true` and `probeInterval: 300s`; no old 30/8/3 values are current | record actual parallel-probe load, cycle time, CPU and RAM on AX3000T; if resources are insufficient, a separate owner decision is required; W-03 verifies the selected upstream implementation and its resource cost, not the old project timers |
| **W-04** trial and Xray startup time | D-06, P-04, rollback budget | yes: a conservative window as a configuration parameter | change of trial duration, phase timeouts, waiting UX |
| **W-05** manual switchover | D-03, S2-11 | yes: "without a disconnect" as the goal | if a disconnect is unavoidable — an explicit warning and a short window; edit the Switch contract |
| **W-06** protocols | D-04 | no: the functionality is approved | on a problem — limit the protocol in v1 with an explicit status (requires agreement) |
| **W-07** journal | D-09, S2-15 | yes: 256 KB + 1 — **superseded by U9**: the log model is O-2 (1 MB, one compressed copy, no ring) | another size/format, more frequent rotation |
| **W-08** backup size | D-10 | yes: ≤ 1 MB | limit/warning, possibly excluding part of the data |
| **W-09** throughput/MTU | S2-13, UX | yes: no speed promises | UI limitations, other limits; almost no effect on the architecture |

**Rule:** no W-02…W-09 result is considered obtained; W-01 is not executed in v1 and yields no result (the row above is kept only as a v2 archive); all related parameters are marked [Т] in the documents and are not presented as confirmed.

---

## 4. Requirements and acceptance criteria matrix

| Requirement | Component | Criterion | Verification |
|---|---|---|---|
| One daemon, one resource owner (spec §3.1/§3.4) | Core, Policy, Xray | no second writer of nft/route/config | review + T-06 |
| VPN disabled by the user is a normal state (D-14) | Core, UI | `DISABLED_BY_USER` is displayed, recovery is not started | T-14 |
| State from six signals (D-14) | Core | `ACTIVE` only with fresh signals | T-14 |
| Deliberate shutdown ≠ failure (D-14) | Core, Journal | `disabled_by_user` event, no `DEGRADED` | T-14 |
| Client IPv6 egress **is not restricted** (risk accepted) | — | the risk is recorded in the documentation; there is no mandatory IPv6 UI warning in v1 | №21 R3-01 |
| Absence of a route is not protection (S1-01) | — (Guard outside v1) | not tracked in v1; protection is not provided, the risk is accepted | — (T-01 not executed) |
| Internal IPv6 unchanged (D-01) | — | the project writes no IPv6 settings; LAN→LAN IPv6 keeps working | review + UCI snapshot |
| Staged apply with trial and rollback (D-06) | Transaction, Xray, Policy | **OUT OF PHASE for Phase 4 — assigned to Phase 6 (Option 1, Task 165):** the new configuration is not persistent before success; rollback works; Phase 4 provides no partial Transaction Manager and `config.apply`/`config.discard` return `VM_ERR_UNSUPPORTED` | T-06 (Phase 6) |
| No traffic to a dead port (B-05) | Policy, Xray | no rule pointing at a closed port | T-06 |
| ubus/rpcd + ACL (D-05) | API | no network port; rights are separated | T-05 |
| Secrets do not leak (spec §17.1) | API, Journal, Backup | no secrets in API/logs/reports | T-09 |
| RAM/Flash logs (D-09) | Journal | **superseded by U9**: the O-2 log model (three rotated files, 1 MB, one compressed copy) applies; no secrets | T-09, W-15 |
| Backup per D-10 | Backup | composition, modes, warning, restore validation | T-10, W-08 |
| Conntrack is diagnostics (D-11) | Failover, Diagnostics | does not affect switchover | T-11 |
| Offload is not disabled globally (D-12) | Policy | the policy is correct, or a targeted exclusion | T-12, W-02 |
| Subscriptions and priorities (D-13) | Subscription, Profile | the order is respected, Pending is preserved | T-13 |
| VLESS/VMess/Trojan/Hysteria2 protocols (D-04, extended 14.12.2026) | Xray, Subscription | the four protocols work; Hysteria2 target verification is pending | T-04, W-06, Task 134 |
| Restricted without heuristics (D-07) | Profile, Subscription | an explicit flag or the user's choice | T-07 |
| Devices and Always DIRECT (spec §7/§8) | Device, Policy | Always DIRECT bypasses the profile's DIRECT/PROXY rules; **the user BLOCK part is superseded by U9** — there is no user BLOCK level | tests №11–13, №51 |
| DNS: single owner, observable upstream (spec §9) | DNS | **superseded by U9**: DNS is the standard router DNS, the application does not manage it (№18 §6) | — |
| Failover 30/8/3 (historical D-02 model); 2 failures → `DEGRADED`, 3 → switchover; manual selection (D-02/D-03) | Historical failover | **superseded by U9**: availability and switching are provided by Xray Observatory, balancer strategies and the single-server override (№18 §7) | T-02, T-03, scenarios 42–44 |
| Diagnostics read-only (spec §19) | Diagnostics | does not change state | T-09 |
| LuCI without duplicated settings (test №27) | UI | one source of truth | №27 |

---

## 5. What must be approved before implementation

| № | Question | Options | Recommendation |
|---|---|---|---|
| 1 | ~~IPv6 Guard option~~ | withdrawn | outside v1 (decision №11) |
| 2 | ~~Loss of IPv6 egress for DIRECT devices~~ | withdrawn | there is no IPv6 policy at all in v1 |
| 2a | ~~OQ-09: does Always DIRECT bypass external Blocklists?~~ | — | **CLOSED 2026-11-24; superseded by U9** — Blocklists are excluded from the project |
| 2b | ~~OQ-06: Quick Block — UDP only?~~ | — | **CLOSED 2026-11-24; superseded by U9** — Quick Block is excluded; UDP is DIRECT-by-default + allowlist |
| 3 | Table number and mark | 1000/0x1000 or others | **1000/0x1000** with an occupancy check |
| 4 | nft chain priorities | −150/−5 or others | **−150 only** (there are no forward chains); confirm by test |
| 5 | DoH: own client or a package | Go / `https-dns-proxy` | **none** — DNS is not managed by the application (U9) |
| 6 | DNS without a dnsmasq restart | reload / restart | **not applicable** (U9); retained as history |
| 7 | Entity limits | proposed / others | **proposed** after the test |
| 8 | Offline device TTL and tombstone | 90/30 days | **none** — superseded by D-17 (2026-12-20): offline records retained indefinitely; no cleanup or tombstone |
| 9 | Allow reading UCI zones in the ACL | yes / no | **no**: decision №62 forbids any UCI permissions in the application ACL (read or write); supersedes the earlier "yes" |
| 10 | Add W-10 (DNS reload without a restart) | yes / no | **no**: DNS is not managed (U9); W-10 is retained as the DNS-related window only in the historical sense |

---

## 6. Architecture readiness for review

| Condition | State |
|---|---|
| Architecture diagram | **present** (№10 §3) |
| Interaction and sequence diagrams | **present** (№10 §7–§8: 6 scenarios + apply) |
| Contracts of 13 components across 9 aspects | **present** (№11) |
| API and ACL | **present** (№12); the ACL file has been parsed and cross-checked both ways against №12 §6 (13 objects, 48 methods, no discrepancies); ACL loading at login — [Т], L-2 |
| Data and state models | **present** (№13) |
| Resource ownership table | **present** (№10 §9) |
| Error and recovery matrix | **present** (№10 §10) |
| Requirements and acceptance matrix | **present** (§4 above) |
| Decision list with statuses | **present** (§1, §5) |
| Coding | Go skeleton, E2 (ubus transport) and E3 (`session.access`) are implemented and verified; the remaining components (full procd integration, Xray Manager, gRPC, network policy, Storage) are not started; a basic procd init script exists |
| Router changes | **none** |
| W-02…W-09 (W-01 forbidden in v1) | **not started** |
| Does anything block the start of implementation | Nothing for stage 1 and the completed E2/E3: W-11 PASSED (12/12, №69 §17.4), the architecture and permission for stage 1 are in place. Separate technical windows W-02, W-10, W-15 and the Xray/procd/packaging checks remain; [Т] parameters do not block the skeleton |

**Conclusion (actualization №70).** The architecture has been reviewed by the owner; stage 1 is authorized and accepted, E2/E3 are implemented, W-11 PASSED (№69 §17.4). The next components are implemented under separate assignments; parameters depending on W-02…W-15 remain design assumptions until the test window. The historical wording prohibiting coding referred to the revision before the stage 1 authorization.

---

## 7. Actualization for specification v1.0 (decision wave №1–82)

The document was extended on 2026-11-22. Decisions S2-01…S2-19 are **not revoked**, except S2-16/S2-17 (IPv6, outside v1). New design decisions follow.

| № | Decision | Status | Basis / dependency |
|---|---|---|---|
| S3-01 | Server auto-switch on by default, subscriptions off; on a complete failure with subscriptions off — `PROXY_FALLBACK_DIRECT` with a permanent banner; the mode boundaries were approved 2026-11-24 (OQ-13) | **[У]** (spec §7, OQ-13); **superseded by U9**: `PROXY_FALLBACK_DIRECT` and the mode are replaced by `direct_on_failure` / `FALLBACK_DIRECT` (№18 §7.3, №20 §3) | №20 §2.1, §11, §12 |
| S3-02 | Priority model S1–S3 (protected contour) + P0–P9 (L3) and D0–D5 (DNS), First Match Wins | **[У]** for the S contour and the Always DIRECT↔Blocklists relation (2026-11-24); **[П]** for the rest of the model; **superseded by U9**: the contour reduces to router traffic not tunneled + Always DIRECT + UDP allowlist; there are no L3 lists or DNS levels | №18; №30 |
| S3-03 | Blocklists — an Routing subsystem, enforcement only through DNS/Policy Manager | **[У]** (decision №58); **superseded by U9**: the subsystem is excluded | №19 |
| S3-04 | Versioning of lists with an `active.json` pointer, at least one previous version kept | **[П]**; **superseded by U9** | №19 §5 |
| S3-05 | Update anomalies → `needs_confirmation`, automatic apply forbidden | **[У]** (decision №60); **superseded by U9** | №19 §4 |
| S3-06 | The whitelist does not override a user BLOCK, `Malware`, `Phishing`; the system list is undeletable and has priority (OQ-05 closed) | **[У]** (decisions №63–64; 2026-11-24); **superseded by U9** | №18 §3, №17 REQ-078/REQ-079 |
| S3-07 | Statistics: hourly 48 h, daily 30 days, older aggregated; recording controlled by a flash budget | **[У]** (decision №68); **superseded by U9**: statistics are excluded (№13 §8.3) | №13 §8a |
| S3-08 | Settings audit with source and masking; Undo only for `undoable` without dependencies | **[У]** (decision №70); **preserved** (№13 §8.2) | №13 §8b |
| S3-09 | Maintenance Mode is an explicit mode; it does not disable the VPN and does not clean rules | **[У]** (decision №76); **preserved** (№20 §5) | №20 §5 |
| S3-10 | The internal state model is the only source; the UI shows the six spec §13 labels | **[П]** | №21 §3 |
| S3-11 | Caller identity is only a valid rpcd SID (SID-only); UID/GID, peer credentials and `req.acl.*` grant no authority; the `user` field in a request is ignored; no additional daemon token is introduced; a SID is mandatory for the CLI as well. The original OQ-11 wording mentioned the UID; SID-only applies | **[У]** as architecture (OQ-11, 2026-11-24); W-11 **PASSED** 12/12 (№69 §17.4); L-2 (login with the ACL file) remains | №12 §9 |
| S3-12 | L3 blocking by lists (nft sets) — only after W-12 | **[Т]**; **superseded by U9** | REQ-084 |

**What changed in the acceptance matrix:** the IPv6 guard rows are replaced by "risk accepted"; Blocklists, priorities, statistics/audit, Maintenance and `PROXY_FALLBACK_DIRECT` rows were added at the time — see №17. Under U9 the Blocklists, priorities, statistics and `PROXY_FALLBACK_DIRECT` rows are struck from the v1 scope.

---

## 8. Owner decisions on OQ-01…OQ-13 (2026-11-24)

All design questions are closed. Below is only a traceability summary; the decision wording and detail locations are in №21 §4/§6, and the profile documents are named in the table. On the decision date (2026-11-24) coding had not started; as of 2026-11-30 the Go skeleton, E2 and E3 are implemented and W-11 PASSED (№69).

| OQ | Decision (variant) | What changes in this document and related ones |
|---|---|---|
| OQ-01 | IPv4-only; the IPv6 subsystem is not modified; W-01 forbidden; risk accepted | §1.1 D-01, §1.2 S2-16/S2-17, §3 W-01 — unchanged (already closed) |
| OQ-02 | Variant B: the restored numbering №1–82 — working identifiers with caveats | "№N" references remain row numbers of №16; №16 §4 |
| OQ-03 | Variant A with limitations: stable ID, ambiguity report, no automatic transfer | S2-09 — [У]; **superseded by U9** (№13 §3: identity within the current set) |
| OQ-04 | Variant A: overlay with `expires=null`, `mode` unchanged, no third mode — **historical; superseded by D-17, D-18 and finally D-21 (2026-12-21): Temporary DIRECT removed completely from v1/Phase 5** | history only; see №17 §6
| OQ-05 | The system protected list has priority over a user BLOCK | S3-06 — [У]; **superseded by U9** (both functions excluded) |
| OQ-06 | Variant A: UDP only, TCP is not blocked, system traffic untouched | §1.3, §5 2b; №17 REQ-053; **superseded by U9** (Quick Block excluded) |
| OQ-07 | Variant B: only common Blocklists with unreliable attribution; individual ones after **W-14** (W-11 is identity) | №19 §6, №17 REQ-085, №23 W-14; **superseded by U9**; W-14 is not in the v1 scope |
| OQ-08 | Variant A: `NXDOMAIN`, limited TTL, targeted cache invalidation | №17 REQ-049, №19 §6.2; **superseded by U9** (DNS is not managed) |
| OQ-09 | Always DIRECT bypasses ordinary categories but not S1/S2/S3 | S3-02/S3-06 — [У]; **superseded by U9** |
| OQ-10 | Variant A: Restricted forbids only changing the active profile | №17 REQ-026, №12 §9 (preserved) |
| OQ-11 | Variant A: SID-only; UID/GID and peer credentials are not authority; `user` is ignored; no token. The original wording mentioned the UID; refined by E3/W-11 | S3-11 — [У]; W-11 PASSED 12/12 (№69 §17.4) |
| OQ-12 | Variant A: `Invalid` + warning, re-validation after Geo, no automatic PROXY→DIRECT | №17 REQ-028, №20 §2 |
| OQ-13 | Variant B + parameters (scope, failover, connections, duration, right to disable, checks, audit, manual control, exclusions, ping). The unavailability threshold was refined by C3-15 (variant B): 2 failures → `DEGRADED` without failover, 3 → unavailability and switchover | S3-01 — [У] with boundaries, **superseded by U9**; D-02 partially superseded; №20 §2.1/§3/§11/§12, №17 REQ-029/032/036/124, №23 scenarios 42–44 |

**Statuses.** Closed OQs are no longer marked [О]. W-11 is verified and PASSED (12/12, №69 §17.4); this does not revoke L-1…L-5 and does not extend to API business logic. Technically unverified points (W-02, W-10, W-15, [Т] parameters) keep the [Т] status and are not turned into "verified" because an architectural decision was approved.

---

## 9. U9 actualization (2026-11-26)

The S2/S3 decisions of previous revisions are preserved except for those listed below. The replacements were made by an owner decision, not by the agent.

| Previous decision/construct | U9 status | Replacement |
|---|---|---|
| S2-04/S2-05: DoH transport of its own and DNS chain switching (plus DNS Manager and DNS chains generally) | **superseded** | standard router DNS; the application has no DNS API or state (№18 §6) |
| S2-09: stable cross-version server identity, identity history, fingerprints | **superseded** | `srv_id` within the current set, re-created on update; exact comparison of the normalized connection configuration for the override (№13 §3) |
| S3-03…S3-07 and related: Blocklists subsystem, list versioning, update confirmation, whitelist/system list, statistics | **superseded** | no such functions; Blocklists and statistics are excluded (№22 §5, №13 §8.3) |
| S3-01/S3-02: `PROXY_FALLBACK_DIRECT` mode, S1–S3/P0–P9/D0–D5 priorities, First Match Wins, Always DIRECT↔Blocklists relation | **superseded** | `direct_on_failure` / `FALLBACK_DIRECT`; router traffic not tunneled + Always DIRECT + UDP allowlist (№18 §2, §7.3) |
| S3-12: L3 blocking by lists (nft sets) | **superseded** | no list blocking in v1 |
| Own failover, the 2/3 thresholds, `server_health`, `last_working_server` (D-02, C3-15) | **superseded** | Xray Observatory and strategies (№18 §7) |
| Per-device `proxy_fallback` | **superseded** | global `direct_on_failure` (№18 §7.3) |
| Quick Block and three UDP modes (OQ-06) | **superseded** | UDP DIRECT-by-default + allowlist (№18 §5) |
| Manual log clearing keeping N lines, Flash ring journal (D-09) | **superseded** | daily `logrotate`, fixed 1 MB threshold (O-2), `copytruncate` (№20 §7) |
| Subscription auto-update once per 24 hours without a choice | **superseded** | choice of 6 / 12 / 24 hours, default 24 (№20 §5) |
| P0 as a subsystem | **superseded** | one requirement "router traffic is not tunneled" (№18 §2) |
| P4/User BLOCK, System Protected List | **superseded** | no such functions |
| Manual server selection as part of failover | **refined** | override of one server (№18 §7.4) |
| S2-14: offline devices 90 days, server tombstone 30 days | **preserved** | retention/tombstones only — not Blocklists (№13 §6) |
| S3-08: settings audit with source and masking, Undo | **preserved** | №13 §8.2 |
| S3-09: Maintenance Mode | **preserved** | №20 §5 |
| S3-11: SID-only identity | **preserved** | №12 §9 |

Preserved: D-01 (IPv6 outside v1), D-04 (protocols, extended on 14.12.2026 with Hysteria2 and Xray JSON import), D-05 (ubus/rpcd), D-06 (staged apply), D-07 (Restricted JSON), D-08 (leftovers of third-party stacks), D-10 (backup), D-11 (conntrack), D-12 (offload), D-13 (subscriptions/profiles), D-14 (user shutdown), D-15 (full Xray build), D-16 (Xray child-process failure policy).

---

## 10. Owner decisions on runtime integration Q-1…Q-10 (2026-11-29)

Assignment №57. The decisions below **replace** the corresponding proposals and open questions of documents №52 and №20; code, init script, ACL and UCI were not changed. Details — №52 (rev. 2).

| ID | Question | Owner decision | Status | Where recorded |
|---|---|---|---|---|
| Q-1 | The "enabled" separation | UCI `option enabled` as a separate switch is removed; autostart is standard rc.common; intent is only `/etc/vpnmanager/settings.json`; state through Snapshot; autostart is enabled on the first installation of the operational APK and preserved on upgrade; with `intent=disabled` the daemon runs and the VPN is not enabled | **[У]** | №52 §7.3, §9.5 |
| Q-2 | Xray ownership | `procd → vpnmand → Xray Manager → launcher → xray`; Xray is built by the project from the official upstream `XTLS/Xray-core` (tag + commit SHA + source checksum); no own fork without proven necessity; there is no independent procd service and no `xray.enabled`; Xray Manager is the only lifecycle owner; `flock` is preserved, the PID file is diagnostics only | **[У]**; one APK `vpnmanager` with embedded Xray, a conflict with an external `xray-core` (№52 §11.6) | №52 §8.3, §11.3.1, §11.6; №20 §8.1 (corrected) |
| Q-3 | Xray configuration path | `/etc/vpnmanager/xray/config.json` — the permanent generated configuration; `root:root`, `0600`, explicit `-config`, atomic replacement after validation with the same Xray version; the path choice was closed by the owner decision of 2026-11-29 | **[У]** for the path; measuring recovery after a reboot — **[Т]** | №52 §9.4 (ADR-01), §9.4.1 |
| Q-4 | Logs | `/var/log/vpnmanager/` with `vpnmanager.log` and `xray/{access,error}.log`; on OpenWrt `/var` maps to `/tmp` → RAM; `persistent-var` is not enabled; simple rotation and limits; no secrets in logs | **[У]** path and limits (O-2: 1 MB per file) | №52 §9.6 |
| Q-5 | gRPC/protobuf | `google.golang.org/grpc` and `google.golang.org/protobuf` are allowed; versions and transitive dependencies are pinned in `go.mod`/`go.sum`; stubs are generated from the `.proto` of the selected Xray version and kept in Git; no generators are needed on the router; reflection and extra services are not added | **[У]**; compatibility with the Go toolchain of the SDK, licences, size and reproducibility — **[Т]** | №52 §10.4 |
| Q-6 | Memory and size | Targets: `vpnmand` binary 12 MB, `vpnmand` RSS 25 MB; these are budgets, not permitted limits; on a miss — a report with the stripped binary size, APK size, idle and peak RSS, Xray RSS, total peak and feature contribution; exceeding them is a separate owner decision | **[У]** targets; measurement — **[Т]** | №52 §11.5 |
| Q-7 | Local root CLI and W-11 | The **historical Q-7 direction** allowed a local root CLI without a SID only for a reliably confirmed local root; that direction was not implemented. LuCI/uhttpd — always a valid rpcd session plus a re-check in the daemon; the `user` field is untrusted; the uhttpd root process does not automatically gain CLI rights; when safe distinction is impossible — a strict fallback: a session is required for all operations, including the CLI | **[У]** direction; W-11 **PASSED**; the strict mode is in effect — a SID is mandatory for the CLI as well, there is no root CLI bypass; a possible bypass remains separate question Q-7 for a future explicit decision | №52 §6.3, §6.5 |
| Q-8 | Orphaned Xray | Variant C — Refuse: a second instance does not start, the existing one is neither adopted nor terminated, the PID file does not prove ownership, state `DEGRADED`, the cause is in the Report, recovery is an explicit administrator action; the daemon stays available and there is no endless respawn loop | **[У]**; FD inheritance, a vpnmand crash, parent-death signal and the manual stop procedure — **[Т]** | №52 §8.2.1 |
| Q-9 | LuCI and events | Polling: `vpnmanager.status` and `vpnmanager.operation.status`; adaptive rate, no parallel identical requests, a full status request after connectivity is restored; ubus events remain for local subscribers; no HTTP API, SSE or WebSocket is added; there is no event history | **[У]** | №52 §5.5 |
| Q-10 | Paths | `/etc/vpnmanager/` — persistent data; `/var/log/vpnmanager/` — logs; `/tmp/vpnmanager/` — runtime; `/var/run/vpn-manager/` — locks; `/var/lib/vpnmanager` is not used; Storage is the only writer; the only proof of an applied change is not kept only in RAM (`tx/` in `/tmp` → recovery from last-good) | **[У]** | №52 §9.1, §9.3 |

### 10.1. What these decisions replaced

| Previous construct | Status | Replacement |
|---|---|---|
| `option enabled` in `/etc/config/vpnmanager` (C-6) | **superseded** | rc.common + `settings.json` (Q-1) |
| Independent procd service for Xray, wording of №20 §8.1 | **superseded** | procd manages `vpnmand`, Xray is a child process of the launcher (Q-2) |
| `xray-core` from the feed as the binary source | **superseded** | the project's own build from upstream at the pinned tag (Q-2) |
| `/var/lib/vpnmanager` | **superseded** | `/tmp/vpnmanager`; `-state-dir` → `-runtime-dir` in the implementation (Q-10) |
| `/var/log/Xray/*` (AGENTS §6) and `/tmp/vpnmanager/logs/*` (№13) | **superseded** | `/var/log/vpnmanager/{vpnmanager.log,xray/*}` (Q-4) |
| Orphaned Xray: the open adopt/stop/refuse choice | **closed** | Refuse (Q-8) |
| UI subscription to ubus events | **closed** | Polling (Q-9) |

### 10.2. What remains open

1. ~~**Q-3** — final Xray configuration path~~ — **closed 2026-11-29** (see §11): the path `/etc/vpnmanager/xray/config.json`. Measuring recovery after a reboot (№52 §9.4.1) remains mandatory.
2. ~~**Package separation**~~ — **closed 2026-11-29** (§11, O-1): one APK `vpnmanager`.
3. ~~**Log limits**~~ — **closed 2026-11-29** (§11, O-2): 1 MB for each of the three files.
4. **W-11** — **PASSED** (12/12, №69 §17.4); the blocking condition is removed. The strict mode is in effect: `session.access` is mandatory, a SID is mandatory for the CLI as well, and there are no root powers without a SID; L-2 (a full login with the ACL file) remains a separate check.
5. **Test Build tooling** (`test-install.sh`, `test-remove.sh`, a common install manifest) — the requirements are fixed, implementation is a separate assignment.
6. **Xray version** — the tag `v26.11.9` and commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9` are approved and recorded; the source archive SHA-256 is recorded in report №73. The Release APK build and router verification were not performed. This remains a precondition for the build, but not an open architectural question.
7. **Unverified O-1…O-5 requirements** — package conflict, defaults/migrations, `sysupgrade` preservation, RAM use during rotation: checks on the SDK and the router were not performed.

---

## 11. Owner decisions on packaging, storage and logs O-1…O-5 (2026-11-29)

Assignment №59. The decisions below **replace** the earlier preliminary variants and close O-1…O-3; code, Makefile, ACL, procd, UCI and `test-install`/`test-remove` were not changed, and no build or router action was performed. Details — №52 (rev. 3).

| ID | Question | Owner decision | Status | Where recorded |
|---|---|---|---|---|
| O-1 | Package composition | One APK `vpnmanager`: it contains `vpnmand` and the project's own Xray build from the official upstream (`tag` + commit SHA + source checksum; no fork without a separate decision). There is no separate `xray-core` APK for our Xray and no separate procd service for Xray. The package must conflict with the external OpenWrt `xray-core` package; co-installation is forbidden at the level of the actual package manager, and a single `CONFLICTS` declaration is not enough. Automatic removal of someone else's `xray-core` is not implied — the conflict gives a clear installation refusal. The syntax of the record that ends up in APK 25.12.6 metadata is not declared verified | **[У]** composition; metadata and resolver verification — **[Т]** | №52 §11.3, §11.4, §11.6 |
| O-2 | Logs | For all three files (`/var/log/vpnmanager/vpnmanager.log`, `xray/access.log`, `xray/error.log`) — a fixed rotation threshold of 1 MB and one compressed archive copy; the user does not change the threshold; `get_rotation` is read-only; `set_rotation` is removed from the API contract and LuCI. 1 MB is the rotation trigger condition (`daily` + `minsize`), not a strict maximum file size | **[У]**; actual RAM use — **[Т]** (W-15) | №52 §5.1, §9.6; №12 §3.10, §6; №20 §7 |
| O-3 | `/etc/config/vpnmanager` | Not created and not shipped in v1. The only configuration source of VPN Manager is the JSON in `/etc/vpnmanager/`: `settings.json` holds `intent` and the main settings, the rest of the data is in the corresponding files of the directory. UCI is not a second source; LuCI manages settings through the ubus API; `procd` manages the lifecycle; autostart via `enable`/`disable` is not mixed with the VPN intent; the `enabled` parameter does not return | **[У]**; removing the file from the package and the init — R3 | №52 §7.3, §9.5, §11.4 |
| O-4 | Defaults and settings migrations | Defaults are shipped in the APK: `/usr/share/vpnmanager/defaults/settings.json`; the working file is `/etc/vpnmanager/settings.json`. It is created from the defaults on the first installation; on upgrade an existing file is not overwritten; if it is unexpectedly missing it may be restored; a corrupted JSON is not replaced automatically (the file is kept and the error is reported); schema changes are versioned migrations with a backup; the defaults contain no secrets; the settings are ready before the standard `vpnmand` start | **[У]**; the install hook and procd ordering — **[Т]** | №52 §9.7 |
| O-5 | Preservation across `sysupgrade` | `/etc/vpnmanager/` (settings, subscriptions, servers, profiles and assignments, devices, audit, `last-good/`, `xray/config.json` and other persistent data) must be preserved by a standard `sysupgrade`. The target mechanism is `/lib/upgrade/keep.d/vpnmanager` containing `/etc/vpnmanager/`. The data is not deleted on upgrade or on a normal APK removal; deletion is a separate, explicitly confirmed administrative operation | **[У]**; `sysupgrade -l`, `sysupgrade -b`, restore — **[Т]** | №52 §11.4 |

**Task 146 implementation note (2026-12-16).** Q-4 and O-2 are implemented on `work`: `vpnmand` writes `/var/log/vpnmanager/vpnmanager.log` (mode `0600`, directory `0755`, same line to stderr and the file), the read-only `vpnmanager.logs` API serves `list`, `tail` and `get_rotation` for the three fixed approved sources with bounded reads and stable errors, and LuCI includes a dedicated Logs page and menu item. `get_rotation` returns the fixed `threshold_mb: 1` and an optional `last_run` from `/var/lib/logrotate.status`; `set_rotation` remains absent. No threshold, path or rotation mechanics changed. Target W-15 remains blocked. M-10 (`domain`/`suffix`) was approved and implemented in Task 146: `domain` = exact = Xray `full:`, `suffix` = domain and subdomains = Xray `domain:`; see No. 13 §4.3 and report 146.

**What remains open after №69:** O-1…O-5 checks on the target SDK and router, `sysupgrade` and the package resolver, Test Build tooling, procd/Xray/gRPC/network policy, audit persistence, L-2 (login with the ACL file) and Xray integration. The Xray commit SHA is fixed, and the ARM64 build plus host checks were performed in study №73 (D-15, §12); ARM64 runtime on the router, an end-to-end connection and the Release APK were not verified. W-11 PASSED; C-7 was closed in №70 after a two-way check of the ACL file against №12 §6 (13 objects, 48 methods, no discrepancies). No unverified requirement is turned into "verified" because a decision was approved.

---

## 12. Owner decision on the single Xray variant D-15 (2026-12-01)

An addition to assignment №73. The decision records the choice of the Xray build variant following study №73 and does **not** authorize Xray integration into the product, a Release APK build or continuation of lifecycle №72.

| Parameter | Value |
|---|---|
| Source | the official upstream `XTLS/Xray-core`; no own fork is created |
| Version | tag `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9` |
| Registry | the standard upstream `main/distro/all` |
| Local patches | none applied; protocols and features are not excluded |
| Product binary | `xray`, path `/usr/bin/xray` |
| Variant name | "Xray"; `Full Xray`, `Xray Full`, `xray-full` are not used |

**D-15 [У].** Only the complete standard Xray build from the official upstream is used for VPN Manager. Trimmed builds, local registries, exclusion of VMess, Trojan or other modules and local feature-removal patches are not allowed. The Minimal variant from study №73 was considered, measured and **rejected**; it remains historical study material and is not part of the product.

**D-04 is preserved for the historical three protocols.** VLESS + REALITY, VMess and Trojan work in v1; the complete Xray build is a reason not to narrow the protocols, not a reason to revisit the v1 feature set. **Superseded in part on 14.12.2026 by the D-04 extension:** Hysteria2 and Xray JSON import are now in v1, see the D-04 row and `analysis/134`.

**Basis.** Study №73: the saving from the trimmed build is 655 360 bytes of binary (1.99 %) and 197 499 bytes of the test APK (1.63 %) at the cost of losing two approved protocols and introducing a patch that must be maintained on every upstream update.

**Verification state.** The ARM64 build on the host and the host checks (`xray -test`, process start, `ObservatoryService.GetOutboundStatus`) were performed in study №73. ARM64 runtime on the router, an end-to-end connection to a VLESS+REALITY+XHTTP server, the Release APK, procd integration and the lifecycle were not verified. Report №73 is not an integration verification.

## 13. Owner decision on Xray child-process failure policy D-16 (2026-12-02)

An addition to Task 77. The decision records the approved strategy for unexpected
termination of the child `xray` process while `vpnmand` is running. It does **not**
authorize implementation work, integration of the Task 72 prototype into `main`, or
any router-side change.

**D-16 [У].** When an already running child `xray` process terminates unexpectedly:

1. `vpnmand` continues to run and does not terminate because of this event.
2. `procd` must not receive `vpnmand` termination as a way to recover Xray.
3. Automatic Xray restart is forbidden.
4. VPN Manager state becomes `DEGRADED/ENGINE_DOWN`.
5. The daemon remains available for diagnostics and administrative management.
6. The cause and result of Xray termination must be available for diagnostics within
   the approved contract.
7. User `intent=enabled` is not automatically reset to `disabled`.
8. Xray restart is allowed only after an explicit administrative action.
9. Before such action, no automatic retry/restart or recovery that results in a
   new Xray start is allowed.
10. Fail-closed is preserved. Xray termination does not allow VPN-bound traffic
    to go to `DIRECT` automatically.
11. The protective routing policy is not removed solely because Xray terminated.
12. Existing user DIRECT exceptions remain within their previously approved scope.

**This decision closes the following questions permanently:**

- Whether `vpnmand` should terminate because of unexpected child Xray termination:
  **No.** `vpnmand` stays alive.
- Whether `procd` should restart `vpnmand` as an indirect way to restart Xray:
  **No.** Procd respawn of the parent is not a recovery path for Xray.
- Whether the system should wait for the next operation or perform automatic recovery:
  **No automatic recovery.** Recovery requires explicit admin action.
- Whether keeping `vpnmand` alive after Xray crash is an owner choice:
  **Yes, it is the approved strategy.**

The parent/child restart semantics are no longer an open question. The approved
answer is fixed: `vpnmand` stays alive, Xray is not restarted automatically,
recovery requires explicit admin action.

**Scope boundary.** D-16 applies only to unexpected termination of an already
running child `xray` process while `vpnmand` is running. It does not override
existing behavior for: initial Xray start failure, normal Xray stop, explicit
Stop/Disable VPN, `vpnmand` crash, system reboot, orphaned/unknown Xray
discovery, or staged apply errors. Those cases keep their own scenarios and
existing decisions.

**Relation to Q-8.** Unknown or orphaned Xray is still handled by Refuse: no
adopt, no automatic kill, no automatic second Xray. D-16 does not change Q-8.

**Relation to outbound selection.** D-16 does not cancel the approved Xray
Observatory and routing/balancer logic inside a running Xray. Switching
outbound/server inside a live Xray according to approved configuration is not
the same as restarting the Xray process. D-16 forbids only automatic process
restart after unexpected termination.

**Basis.** Task 77, owner approval 2026-12-02. Reviewed in corrective passes 1-4.
