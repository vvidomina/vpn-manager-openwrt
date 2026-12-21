# Phase 5 — Device Manager Implementation Report

| Parameter | Value |
|---|---|
| Date | 2026-12-21 |
| Task | Phase 5 Device Manager implementation, documentation reconciliation, host verification and independent audit preparation |
| Branch / baseline | `work`; task start baseline `3f59b803e80dfd5e2710df372468baa820b1e11f`; `main` remains `2721d068f1c93a2056fdc319aedc0c709590647f` |
| Commit | Task commit on `work` containing this report; hash is reported in the owner-facing final message after commit and push |
| Phase 5 status | Implemented on `work`, host-tested, target validation pending; **not accepted, not release-ready** |
| Final status | `READY FOR OWNER REVIEW` |

## 1. Objective and decision boundary

This task implements the Phase 5 Device Manager under owner decisions D-17…D-21 (`analysis/14` §1.8). D-21 removes **Temporary DIRECT completely** from v1 and Phase 5: no `temp_direct`, `expires_at`, temporary state, activation/cancellation API, UI control, timer, NTP hotplug handler, runtime marker/boot ID, related audit, dormant code or tests exist. The existing `waitForSignals()` SIGHUP handling remains logged and ignored and is not a wake-up or reload path.

D-20 is applied with its correction: dynamic bridge-FDB entries can remain until the bridge ageing timeout and are supporting/recent-activity evidence only. They never prove current presence. A fresh positive observation is an authorized associated Wi-Fi client or an `ip neigh` `REACHABLE` LAN entry.

The task does not modify `main`, does not perform router operations, does not install packages or run target tests, and does not mark Phase 5 accepted. Protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` were not modified or committed.

## 2. Implemented functionality

### 2.1 Identity, labels and modes

- Canonical identity is a lowercase colon-separated unicast MAC. Colon/hyphen separators and letter case are normalized; zero, broadcast, multicast and malformed addresses are rejected. Locally administered unicast addresses are accepted. A different MAC is a new record; duplicate observations of one MAC merge.
- Exactly two permanent modes exist: `follow` and `always_direct`. Old `default` is not accepted by the API and is mapped to `follow` only during migration.
- Display name precedence is stored label, then current DHCP hostname, then canonical MAC. Rename changes only the label and preserves MAC identity and mode.
- Labels are trimmed UTF-8, at most 64 bytes, with control characters rejected. Dynamic IP and hostname are never persisted.

### 2.2 Read-only discovery and classification

- Production sources: `/tmp/dhcp.leases` (metadata/hint only), `ip neigh show` restricted to LAN interfaces from `/sys/class/net/br-lan/brif` (`REACHABLE` only is fresh), Wi-Fi through the existing pure-Go ubus caller (`hostapd.<iface>.get_clients` and `iwinfo.devices`/`assoclist`; authorized association only is fresh), and optional `/sbin/bridge fdb show` (`dynamic master br-lan` unicast rows as supporting hints only).
- Each source is bounded by a 2 s timeout and a 256 KiB read cap. No source uses a shell. Invalid/multicast/malformed observations are discarded without making the source fail.
- Each source result distinguishes `ok` (including a valid empty result), `unavailable`, and `not_installed` (optional bridge tool only). `discovery.state` is `complete`, `limited` or `degraded`.
- Presence is `online` only with a fresh positive observation. Without fresh evidence, any unavailable source makes the device `unknown`; otherwise it is `offline`. Source failure cannot mark devices offline, delete records or rewrite desired state.
- Concurrent `list` requests coalesce onto one in-flight refresh. There is no background polling loop, daemon, timer or scheduler.

### 2.3 Persistence and lifecycle

- `/etc/vpnmanager/devices.json` is schema version 2 with only `id`, `label` and `mode`. Dynamic presence, IP, hostname, observations, `first_seen` and `last_seen` are not stored.
- Storage is the sole writer and uses atomic writes. A refresh or unchanged mutation causes no device-file write. New records from one refresh are registered in one batched atomic write, capped at 256 records. Overflow sets `discovery.limit_reached=true` and `discovery.limit_error="VM_ERR_DEVICE_LIMIT"` without evicting or deleting existing records.
- Missing schema version or schema version 1 is migrated to version 2: the original is backed up as `devices.json.pre-migration`, valid MAC/labels/modes are preserved, `default` maps to `follow`, and superseded group/profile/temporary/observation fields are dropped. Duplicate MACs, invalid/unknown modes, unknown v2 fields, malformed JSON and duplicate JSON keys are refused with `VM_ERR_STORAGE` without overwriting the original.
- Offline records are retained indefinitely with no TTL, automatic cleanup or tombstone. `delete` is accepted only for confirmed-offline devices (online and unknown return `VM_ERR_CONFLICT`), removes the complete device record atomically, and a later rediscovery creates defaults (`label=""`, `mode="follow"`).
- `Resolve` returns only persisted `{mac, mode}` assignments sorted canonically. Device Manager changes no nftables, firewall, fwmark, `ip rule`, route, DNS or system network resource.

### 2.4 Settings audit

- A bounded settings-audit JSONL writer appends through Storage to `audit.jsonl` (`seq`, `ts`, `actor`, `source`, `object`, `field`, `old`, `new`, `result`, `undoable`, optional `tx_id`). At 20 000 entries the previous content rotates once to `audit.jsonl.1`.
- Malformed existing audit content is refused without overwriting. Device rename, mode change and deletion record the verified SID actor and old/new setting values only; no IP, hostname, source output, secrets or discovery metadata are written.
- If the audit write fails after the device write, Device Manager restores the previous `devices.json` bytes and returns `VM_ERR_STORAGE`, so no partial persistent change remains when rollback succeeds.

### 2.5 API, ACL and LuCI

- The `vpnmanager.devices` registry has exactly four methods: `list`, `rename` (`mac`, `label`), `set_mode` (`mac`, `mode`), `delete` (`mac`, `confirm:true`). `enable_temp_direct`/`cancel_temp_direct`, `merge`, `forget` and old mode semantics are absent or return `VM_ERR_UNSUPPORTED`.
- The daemon validates all input, rejects unknown fields and wrong types, returns structured errors, and enforces permissions. `list` returns `discovery`, ordered `items` and `permissions:{control,admin}` from the existing session access check. `rename`/`set_mode` are idempotent no-ops without a write or audit when unchanged.
- ACL grants `list` to all read groups, `rename` and `set_mode` to `control`, and `delete` to `admin`. The LuCI Devices page uses only these four RPC methods and provides Online first then Offline sections, empty/error/degraded/limited states, cards with display name/MAC/IP/hostname/mode, rename and permanent-mode controls gated by `control`, offline-only delete gated by `admin`, Always DIRECT bypass/DNS/non-blocking explanation, MAC randomisation note, and no Temporary DIRECT, group, profile, bulk, merge, statistics, DNS, blocking or source-dump controls. No unsolicited polling is added.
- `cmd/vpnmand/main.go` wires the Device Manager component, settings-audit writer, Wi-Fi ubus adapter, audit actor resolver and device access checker. SIGHUP behaviour is unchanged.

## 3. Temporary DIRECT removal verification

Active implementation code, API registry, ACL, LuCI view, package scripts and new tests contain no Temporary DIRECT feature. References in tests are negative assertions and historical migration fixtures only. Normative documents keep superseded identifiers and history with explicit markers: D-18, OQ-04 and REQ-067 are marked superseded; scenarios 185–199 are marked superseded/not applicable; active device API/UI/data/state/priority/test text describes permanent modes only. Historical Report 175 has a dated correction note pointing to D-21, D-20 correction and Reports 177–178.

## 4. Changed files

Implementation and package wiring:
- `internal/devices/model.go`, `internal/devices/discovery.go`, `internal/devices/manager.go` (new); old stub `internal/devices/devices.go` removed.
- `internal/devices/devices_test.go` (rewritten for Phase 5).
- `internal/audit/audit.go`, `internal/audit/audit_test.go` (new).
- `internal/api/devices.go`, `internal/api/devices_test.go` (new); `internal/api/api.go`, `internal/api/features.go`.
- `internal/requestctx/requestctx.go` (new); `internal/ubus/systemcall.go` (new); `internal/ubus/dispatch.go`, `internal/ubus/registry.go`, `internal/ubus/registry_test.go`.
- `internal/vmerrors/vmerrors.go` (`VM_ERR_DEVICE_LIMIT`).
- `cmd/vpnmand/main.go`.
- `luci/htdocs/luci-static/resources/view/vpnmanager/devices.js` (new); `luci/menu.d/luci-app-vpnmanager.json`; `luci/acl.d/luci-app-vpnmanager.json`.
- `tools/luci/check-devices.js` (new); `tools/build-test.sh`, `tools/lib/common.sh`, `tools/test-lifecycle.sh`.

Documentation:
- `analysis/10-stage2-architecture.md`, `analysis/11-stage2-component-contracts.md`, `analysis/12-stage2-ubus-api.md`, `analysis/13-stage2-data-models.md`, `analysis/14-stage2-decisions.md`, `analysis/16-user-decisions-1-82.md`, `analysis/17-requirements-matrix.md`, `analysis/18-priority-model.md`, `analysis/20-state-machines.md`, `analysis/21-conflicts-risks-open-questions.md`, `analysis/22-scope-v1.md`, `analysis/23-test-plan.md`, `analysis/52-runtime-integration-plan.md`, `analysis/175-phase5-device-manager-specification-report.md` (dated correction note), `analysis/00-README.md`, `ROADMAP.md`, plus new Reports 177 and 178.

## 5. Host checks executed and results

Executed on the development host on 2026-12-21:

| Check | Result |
|---|---|
| `go test ./internal/devices ./internal/audit ./internal/api ./internal/ubus` | PASS |
| `go vet ./...` | PASS |
| `gofmt -l` on changed Go files and `git diff --check` | PASS (clean) |
| `go test ./...` | All packages PASS except `cmd/vpnmand`: 3 tests fail on Windows because kernel flock is unavailable (`xray.lock: kernel flock is not available on this platform`) and state stays `DEGRADED` instead of expected STARTING/ready. Failure is in pre-existing Xray lock platform code, not Device Manager; reported honestly, not suppressed. |
| `CGO_ENABLED=1 go test -race ...` | Not run: no C compiler (`gcc`) on host. Plain focused tests passed. |
| `node tools/luci/check-devices.js` | PASS (sections/order, modes, actions, permissions, offline-only delete, degraded/empty/error states, exclusions) |
| `node tools/luci/check-artifacts.js` | PASS (menu, views, ACL, allowlist, build copy, removal mapping, package paths) |
| `node tools/luci/test-artifacts.js` | PASS (5 pass, 0 fail) |
| `node tools/luci/check-rpc-contract.js` | PASS |
| `node tools/luci/check-ui-hygiene.js` | PASS |
| `node tools/luci/check-datetime.js` | PASS |
| `node tools/luci/check-profiles-assign.js` | PASS |
| `node tools/luci/check-profile-state.js` | PASS |
| `node tools/luci/check-logs.js` | PASS |
| `node tools/luci/check-rpc-errors.js` | FAIL at the pre-existing overview assertion `no error on success` (`недоступно` present in rendered text). The script covers the overview and profiles views only; neither view was changed by Phase 5. Reported honestly and not silently fixed outside scope. |
| `make fmt-check` | Not available: `make` is not installed on the host. Equivalent `gofmt -l` check passed. |

Focused Device Manager host tests cover MAC/label validation, identity merge and locally administered MACs, display-name precedence, discovery hints/source failures/empty sources, FDB supporting-only parsing including multicast/invalid rows, Wi-Fi authorized/unauthorized/fallback/partial-interface failure, online delete conflict and offline rediscovery defaults, no-write refresh, idempotent rename/mode, device limit without eviction, schema v2 migration/backup and malformed/duplicate-key refusal, audit rollback on audit failure, audit writer rotation and malformed preservation, API shape/strict arguments/permissions/audit actor/removed methods, and registry/ACL method surface.

## 6. Target status and accepted risks

- **Target-router validation: NOT EXECUTED.** No AX3000T window was requested or authorized for this task. Host tests do not claim target verification. Target scenarios 162–219 (excluding superseded 185–199) remain pending: real `/tmp/dhcp.leases`, `ip neigh`, Wi-Fi ubus objects, LAN bridge scope, optional `bridge` package/flag output, flash writes/migration, ubus/rpcd ACL enforcement and real browser LuCI rendering require an authorized window.
- **Cross-file audit rollback residual risk:** if the device write succeeds, the audit write fails, and the rollback write of the original device file also fails (for example storage I/O failure), the device change can remain while the API returns `VM_ERR_STORAGE`. Normal rollback is host-tested. Recorded as an accepted residual failure risk.
- **Audit source label:** authenticated ubus requests record `source=luci`; the API falls back to `api` without a session SID (which the SID-only dispatcher rejects for normal calls). This matches the documented audit convention.
- **Host platform failures:** Windows `cmd/vpnmand` flock tests and the pre-existing overview assertion in `check-rpc-errors.js` remain as honest host limitations unrelated to this task. Race detector was not runnable without `gcc`.

## 7. Final status

`READY FOR OWNER REVIEW`

Phase 5 remains **not accepted**. The owner review should include the independent audit report `analysis/178` and decide whether to authorize target validation and acceptance.

## 8. Dated correction (2026-12-21, follow-up verification)

Follow-up source verification confirmed the five Major fixes of Report 178 and
found a remaining storage-outcome defect in this report's audit rollback design:
`WriteAtomic` errors were collapsed into "device storage cannot be written", a
successful rollback was still described as "device change was saved", failed
rollbacks were not logged as documented, and the audit writer discarded the
publication outcome. Fixed in commit
`a927b29dfe13f24a5bde440d5d10caa801c843d1`: device, migration, rollback and
audit writes use `WriteAtomicOutcome`; published-unconfirmed content is never
reported as unchanged; audit append/rotation report the actual outcome; error
messages and sanitized warning logs state the actual restore outcome; an audit
entry already published without confirmed durability is not rolled back away
from the device change. Focused outcome tests were added. Host checks were
rerun and WSL2 race tests passed for `internal/devices`, `internal/audit`,
`internal/api` and `internal/ubus` at the exact pushed commit. The cross-file
residual risk remains accepted and is documented precisely in `analysis/179`
§2.2, together with the final verification, audit and target-router procedure.
The original text above is preserved as the implementation report at commit
`5b953dba2be06c622a85e2e3f03511a3ab9e03be`.
