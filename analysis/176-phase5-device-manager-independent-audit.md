# Phase 5 — Independent Audit of Device Manager Specification and Documentation Reconciliation

| Parameter | Value |
|---|---|
| Audit date | 2026-12-20 |
| Audit type | Independent documentation-only desk audit (not implementation, target or runtime verification) |
| Audited baseline | `work` at `2721d068f1c93a2056fdc319aedc0c709590647f` plus uncommitted documentation diff |
| Owner decisions under audit | D-17…D-20 (`analysis/14` §1.8) |
| Audit verdict | **No Critical, Major or unresolved Minor findings; READY FOR OWNER REVIEW** |
| Implementation status | **Not implemented, not accepted, not release-ready**; no executable/ACL/router change |

## 1. Audit scope and method

The audit reviewed the Phase 5 documentation diff and the affected normative chain:

- `analysis/14` §1.8, `16` rows 51–57, `21` OQ-04/C3-08/UR-12;
- `analysis/11` §7 and §13.1 (canonical Device Manager and LuCI contracts);
- `analysis/12` §1/§3.6/§4.4/§5/§6/§8 (API/ACL registry);
- `analysis/13` §1/§4.4/§5.5/§6/§8.2/§9/§10 (data model, migration, limits, audit);
- `analysis/17` §6/§16 (requirements), `analysis/18` §3–§4 (priority semantics), `analysis/20` §6/§8 (states);
- `analysis/22` §1–§6 (scope/exclusions), `analysis/23` §6/§9/§9.2 (test scenarios);
- `analysis/10`, `analysis/52`, `analysis/00-README.md`, `ROADMAP.md`, and reports 175/176;
- `analysis/71` assessment (no change required for specification-only scope).

Method: requirement-to-document-to-test traceability walk, contradiction search against D-17…D-20 and explicit exclusions, stale-wording grep, API/ACL matrix reconciliation, source-evidence-level review, and `git diff --check`/changed-file scope check. This is an independent documentation audit only; it does not execute scenarios or claim target behaviour.

## 2. Audit findings

### 2.1 Owner decisions and product model

| Check | Result | Evidence |
|---|---|---|
| Exactly two permanent modes `follow`/`always_direct`; no third mode; no device profile assignment | Pass | `14` D-17; `11` §7.1/§7.4/§7.10; `12` §3.6; `13` §4.4; `17` REQ-063; `18` §3–§4; `20` §6.1 |
| No groups, group IDs, membership, group routing/UI/API/bulk | Pass | `11` §7.1/§7.10/§13.1; `12` §3.6 removed methods; `13` removed DeviceGroup; `17` REQ-065 superseded; `22` §5 item 16; `23` old rows noted historical |
| No automatic or manual MAC merging; new MAC is new record; MAC randomisation note | Pass | `14` D-17; `11` §7.2/§7.10/§13.1; `13` §4.4; `17` REQ-061/REQ-062 superseded; `21` UR-12; scenarios 166, 174, 204 |
| Locally administered unicast MAC accepted; zero/broadcast/multicast/invalid rejected | Pass | `11` §7.2; `17` REQ-060/REQ-181; scenarios 173–174, 178 |
| Temporary DIRECT finite overlay only 1/6/12/24 h; no indefinite; no `expires: null`; `mode` unchanged; absolute UTC expiry | Pass | `14` D-18; `11` §7.6; `12` §3.6; `13` §4.4/§5.5; `18` §4; `20` §6.2; `17` REQ-067; scenarios 185–199 |
| Early cancel, replace, mode-change clear, restart/reboot, untrusted clock, timer ownership, Policy resolve with UI closed | Pass | `11` §7.6–§7.7; `12` §3.6; `13` §5.5; `20` §6.2; scenarios 189–199 |
| Online above Offline; offline retained indefinitely; no auto-cleanup/90-day/30-day tombstone; deletion only confirmed-offline admin; rediscovery defaults | Pass | `14` D-19 and S2-14 superseded; `11` §7.5/§7.8–§7.9; `12` §3.6; `13` §4.4/§6; `17` REQ-068 superseded/REQ-183; `22` §5 items 19; scenarios 200–207 |
| Discovery deterministic; DHCP lease/stale neighbour not proof; source failure vs empty; one failure not mass offline; duplicate/conflict rules; no second daemon/polling | Pass | `11` §7.3–§7.5; `20` §6.3–§6.4; `21` §8/UR-12; `17` REQ-181; scenarios 162–178, 208–212 |
| Always DIRECT priority/never blocked/DNS standard; Device Manager no firewall/nft/fwmark/ip-rule/route/DNS changes; Policy Manager sole networking owner | Pass | `10` §9/Device row; `11` §7.1/§7.7/§7.9; `18` §3–§4; `17` REQ-063/REQ-187; scenarios 181–184, 199, 205 |

### 2.2 API, ACL, persistence, audit and UI

| Check | Result | Evidence |
|---|---|---|
| API methods exactly six, old methods/modes removed, schemas complete, required/optional/validation/errors/idempotency/persistence/audit/sync-vs-op_id specified | Pass | `12` §3.6, §4.4, §6; `11` §7.9; `52` §5.1–§5.2 |
| Error codes structured and distinguishable; new codes justified (`VM_ERR_CLOCK_UNTRUSTED`, `VM_ERR_DEVICE_LIMIT` existing component contract) | Pass | `12` §1, §3.6; `11` §7.9; scenarios 180, 186, 195, 216 |
| Permissions: `list` read/control/admin; rename/mode/temp control; delete admin only; matrix/JSON/52 text agree; old ACL file explicitly not edited | Pass | `12` §3.6/§6; `52` §5.1–§5.3; `17` REQ-185; scenario 214 |
| Daemon validation; no direct UCI/shell ACL; SID-only authorization; invalid request no partial change | Pass | `11` §7.2/§7.9; `12` §3.6/§9; `22` §5; scenarios 213–216 |
| Persistence `devices.json` schema v2; Storage sole writer; persistent/dynamic split; no `last_seen`/`first_seen`; no writes on dynamic refresh; batched registration; 256 limit explicit no silent deletion; no cleanup/tombstone | Pass | `13` §4.4/§6/§9; `11` §7.8; `17` REQ-184; scenarios 196, 201, 207–212 |
| Migration preserves label/mode/finite expiry, handles old `default`/superseded fields/indefinite `expires:null` explicitly, backs up and fails closed without empty list | Pass | `13` §9; `11` §7.9; scenarios 196, 216 |
| Existing settings audit only; SID actor for user actions; automatic expiry no fabricated actor; no secrets/dynamic data; no separate event history | Pass | `11` §7.9; `12` §3.6; `13` §8.2; scenario 218 |
| Canonical LuCI specification updated (no parallel spec); Online first/Offline second; all required controls/states; no groups/profiles/bulk/merge/stats/DNS/blocking/source dump; degraded warning not verified empty; no direct files | Pass | `11` §13.1; `12` §3.6; `23` scenarios 200–202, 214–219; `00-README` ownership row |

### 2.3 Evidence levels, history preservation and scope

| Check | Result | Evidence |
|---|---|---|
| OpenWrt 25.12.6 claims distinguish documented, exact-version source inspected, repository source inspected, and **not yet verified on AX3000T**; no source inspection presented as target execution | Pass | `175` §4–§4.1; `21` §8 rows; `11` §7; `13` §10; scenarios all marked not executed |
| Historical decisions/IDs preserved; superseded markers present; no ID deleted or reused | Pass | `14` §1.8/§8/S2-14; `16` rows 51–57; `17` §6/§16; `21` OQ-04/C3-08; `13` removed fields explicitly preserved as superseded |
| Explicit exclusions not reintroduced (Policy networking rules, DNS, Xray, IPv6, Blocklists, stats, groups, merge, profile assignment, auto-cleanup, indefinite Temporary DIRECT, extra daemons/watchdogs/cron) | Pass | `22` §5 items 16–22; `17` superseded IDs; `23` §9.2; `11` §13.1 |
| No unrelated subsystem redesign; `analysis/71` assessed with no required change; `52` updated only for device methods/ACL/event/runtime integration affected by contract | Pass | Changed-file diff; `52` §5.1–§5.4; `175` §3 |
| Documents/reports in English; no executable changes; protected files intact; no router/build/test actions | Pass | `git diff --stat` only docs/ROADMAP; `git status --short` shows modified documentation files, the two new report files, and the two untouched protected untracked files only; no test execution claimed |

### 2.4 Technical-review observations (non-defects)

1. **NTP trust integration is source-verified, not target-executed.** The spec deliberately treats absent/unverified clock trust as untrusted (enable refused, existing overlay suspended, never extended). The future hotplug handler and wake route are implementation artifacts; target verification remains scenarios 194–198. This is recorded as a technical uncertainty, not a spec blocker.
2. **Optional bridge FDB capability gap.** Because target `ip-bridge` presence is not confirmed, `not_installed` is explicitly a `limited` coverage state and not a source failure; offline classification remains possible while the user receives a coverage note. If the package is present and fails, it becomes `unavailable` and degrades discovery. This prevents a missing optional tool from making the page unusable or blocking offline deletion.
3. **Automatic expiry audit identity.** User-initiated device changes use the existing SID-only actor model. Automatic overlay expiry has no SID and is recorded as `source=automatic` with no fabricated user actor, matching the existing audit source model; no secret or dynamic discovery data is recorded.
4. **No background polling.** Discovery refresh is request-driven (list/Resolve) with concurrent bounded reads; the only background wake is the single overlay expiry timer inside `vpnmand`, justified by the inspected gap (Core has no general timer scheduler). No invented polling interval or extra daemon/cron/watchdog/scheduler exists. The 2 s source timeout is a bound, not a polling interval.
5. **Phase 6 boundary remains intact.** Always DIRECT and Temporary DIRECT desired state are specified; actual networking enforcement is explicitly assigned to Policy Manager/Phase 6 and is not claimed implemented or verified here.

## 3. Audit checks executed

- Read changed diff across 17 documentation files (15 normative/support files plus reports 175 and 176).
- `git diff --check` pass (exit 0).
- `git diff --stat` confirms only documentation files changed; no Go, Lua, shell, ACL, package, build, configuration or router change.
- Stale-wording search across active documents for groups, merge, `profile_id`, `expires: null`, 90/30-day cleanup/tombstone, indefinite, `last_seen`/`first_seen`, `temp_direct.expires`, old durations, `forget`: remaining hits are historical/superseded markers, exclusions, unrelated server/Observatory fields, or negative requirements.
- API/ACL/52 cross-check: six `vpnmanager.devices` methods, permission groups and removed methods agree across No. 12, No. 52 and No. 11; the old repository ACL file is explicitly left unchanged for Phase 5 implementation.
- Requirement/test traceability: active requirements REQ-060, 061, 063, 064, 067, 181–187 map to contracts/data/API/UI and scenarios 162–219; superseded REQ-062, 065, 066, 068 retained; all scenarios marked not executed.
- Git refs/status: `work` at `2721d068f1c93a2056fdc319aedc0c709590647f`; changed tracked files are documentation-only; reports 175–176 are the two new untracked deliverables; `.wsl_tmp_config` and `task77-documentation-corrections.patch` remain untracked and untouched; no commit, push, merge, reset or branch deletion occurred.

## 4. Audit findings and severity

| Severity | Count | Findings |
|---|---|---|
| Critical | 0 | None |
| Major | 0 | None |
| Minor | 0 | None unresolved (draft wording/consistency issues found during preparation were corrected before this audit: suspended-overlay replacement wording, device-limit explicit error code integration, stale method/count notes, report index rows) |

## 5. Audit conclusion

The Phase 5 Device Manager specification and reconciled normative documentation satisfy the owner decisions D-17…D-20 and the task acceptance criteria for documentation review. No active normative document requires device groups, MAC merging or device profile assignment; no active model permits indefinite Temporary DIRECT or automatic offline cleanup/tombstones; discovery has a deterministic, evidence-backed algorithm with source-failure safety; persistence avoids unnecessary flash writes; Device Manager and Policy Manager ownership is unambiguous; API/ACL/data/UI/tests agree; evidence levels are honest; and no executable file was modified.

No unresolved Critical or Major defect exists. A passing documentation audit does **not** prove implementation, target-hardware compatibility or runtime behaviour. Phase 5 is not implemented, accepted or release-ready.

**Final audit verdict: `READY FOR OWNER REVIEW`.**
