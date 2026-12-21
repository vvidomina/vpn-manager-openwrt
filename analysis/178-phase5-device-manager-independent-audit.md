# Phase 5 — Device Manager Independent Audit Report

| Parameter | Value |
|---|---|
| Date | 2026-12-21 |
| Audit scope | Complete uncommitted Phase 5 diff on `work`: implementation, package wiring, ACL, LuCI, tests, normative documentation and reports |
| Baseline | `work` task start `3f59b803e80dfd5e2710df372468baa820b1e11f`; `main` unchanged `2721d068f1c93a2056fdc319aedc0c709590647f` |
| Audit verdict | No open Critical or Major defect; Minor findings fixed or recorded as accepted risks |
| Final status | `READY FOR OWNER REVIEW` (Phase 5 is not accepted by this audit) |

## 1. Audit method

The audit reviewed the full diff and new files against owner decisions D-17…D-21, the canonical Device Manager contract (`analysis/11` §7/§13.1), API/ACL (`analysis/12`), data/migration (`analysis/13`), priority/states (`analysis/18`, `analysis/20`), requirements/tests (`analysis/17`, `analysis/23`) and runtime ownership (`analysis/10`, `analysis/52`). It included targeted source inspection, adversarial reasoning about discovery inputs and persistence failures, host test execution and documentation searches for contradictory active wording. No target-router operation was performed.

## 2. Findings and fixes

### Major findings — fixed

1. **Bridge-FDB parser turned invalid/multicast rows into source failure.** Production `bridge fdb show` output contains multicast/broadcast and malformed rows. The original parser returned an error for any invalid MAC, marking the whole `bridge_fdb` source unavailable and degrading discovery on the target. Fixed in `internal/devices/discovery.go`: invalid/multicast rows are discarded as invalid observations, never a source failure; valid dynamic `master br-lan` unicast rows remain supporting hints only (`Fresh=false`). Added parser regression rows for multicast and malformed input. Documentation updated (`analysis/11` §7.3).
2. **Audit write failure left a partial persistent device change.** `rename`, `set_mode` and `delete` wrote `devices.json` and then called audit; an audit failure returned `VM_ERR_STORAGE` but left the device change persisted, contradicting the documented no-partial-change contract (`analysis/12` §3.6). Fixed with `saveAuditedLocked`: the original device bytes are restored when audit fails, and the API returns `VM_ERR_STORAGE`. Host test now asserts the file bytes are unchanged after audit failure. A residual double-failure risk (rollback write itself fails) is recorded in `analysis/177` §6 and `analysis/11` §7.9.
3. **Wi-Fi authorization override could be bypassed by MAC spelling and partial AP failure.** Hostapd client keys were stored as raw strings while the iwinfo authorization lookup used the canonical MAC, so an uppercase/hyphenated hostapd key could miss the `authorized=false` override and mark a client fresh. Also, one failed AP interface could be hidden by another interface's success, allowing clients on the failed AP to be marked offline. Fixed by canonicalizing hostapd keys and returning `wifi` unavailable when both hostapd and iwinfo calls fail for an existing interface. Tests cover mixed MAC spelling and per-interface double failure.
4. **Ambiguous duplicate JSON keys were accepted.** Go's JSON decoder silently uses the last duplicate key. The requirement is to reject malformed/ambiguous device files without overwriting. Added a token-level duplicate-key scanner used before v2 and migration parsing; duplicate top-level or record keys now return `VM_ERR_STORAGE` without touching the original file. Tests cover duplicate top-level and duplicate record keys.
5. **Concurrent `list` refreshes did not coalesce.** The documented scenario 210/212 expects concurrent request-driven refreshes to coalesce and remain bounded. The original mutex serialised them, causing each waiter to run discovery again. Added a single-flight `listFlight` join: concurrent `list` callers share one in-flight refresh, with context-timeout handling; added a blocking-source concurrency test. No background refresh or polling was added.

### Minor findings — fixed

- **D-21 clock/lease wording mismatch:** DHCP lease expiry/priority text still referenced trusted-clock ordering that no longer exists after Temporary DIRECT removal. Reconciled to one hint class with no clock-trust state (`analysis/11` §7.3–§7.4); implementation never used clock trust and already treated all leases as hints.
- **Stale active Temporary DIRECT and FDB text in normative docs:** updated `analysis/11`, `18`, `20`, `21`, `22`, `23` active rows and added a dated correction note to historical `analysis/175`; superseded IDs/scenarios retained with explicit markers.
- **Audit schema:** added optional `tx_id` to the settings-audit entry structure to match `analysis/13` §8.2; removed dead `fmt` placeholder from the audit writer.
- **Limit wording:** removed an unimplemented “condition is logged” claim from `analysis/13` §4.4; the explicit `limit_reached`/`limit_error` response is the implemented contract.
- **Documentation consistency:** corrected `analysis/00-README.md`, `ROADMAP.md`, report index and requirement summary counts (active 94, superseded 52; REQ-067 superseded by D-21).

## 3. Security and ownership review

- **Identity/authorization:** device methods use the existing SID-only dispatcher authorization; the SID enters API context only after dispatcher validation (`internal/requestctx`). `user`/`actor` fields do not grant authority. ACL read/control/admin split is consistent with the registry: `list` all groups, `rename`/`set_mode` control, `delete` admin only. UI permission flags only affect visibility; the daemon remains authoritative.
- **Input validation:** MAC, mode, label, `confirm`, unknown fields and wrong types are validated in the daemon before mutation; `delete` requires `confirm:true`; online/unknown delete is refused with `VM_ERR_CONFLICT`. LuCI text is rendered through `E(...)`, avoiding HTML injection.
- **Discovery safety:** all source access is read-only, shell-free, bounded by 2 s and 256 KiB, restricted to LAN scope; symlinked/non-regular lease files and symlinked LAN bridge path are refused. Source errors become `unavailable`/`unknown`, not deletions or offline mass transitions. FDB is supporting only; lease/stale neighbour/unauthorized Wi-Fi never prove online.
- **Persistence:** only canonical MAC, label and permanent mode persist; Storage is the only writer with atomic writes. Corrupt/unsupported/duplicate/malformed/duplicate-key files are not overwritten. Migration backs up and verifies the original before publishing v2. Device limit 256 never evicts existing records. No transient observations or timestamps are written on refresh.
- **Audit:** device mutations emit verified actor, source, device object, field and old/new values only; no discovery metadata or secrets. Audit is bounded and malformed content is preserved. Rollback prevents partial device changes on audit failure. No separate event history or analytics subsystem is introduced.
- **Ownership:** Device Manager has no firewall/nftables/fwmark/ip-rule/route/DNS/UCI/system-network writer and no timer/polling daemon; SIGHUP handling is untouched. `Resolve` exposes desired state only for Policy Manager (Phase 6).
- **Temporary DIRECT removal:** no active implementation, API, ACL, UI, timer, hotplug handler, runtime marker or audit remains. Only historical/superseded markers and negative test fixtures remain.

## 4. Test and documentation audit

- Focused Go tests for devices/audit/api/ubus pass; `go vet ./...` passes; `gofmt` and `git diff --check` are clean.
- LuCI sandbox/artifact checks pass: `check-devices`, `check-artifacts`, `test-artifacts` (5/0), `check-rpc-contract`, `check-ui-hygiene`, `check-datetime`, `check-profiles-assign`, `check-profile-state`, `check-logs`.
- Two unrelated host limitations are recorded honestly and not hidden: (a) three `cmd/vpnmand` tests fail on Windows because kernel flock is unavailable and state stays `DEGRADED`; (b) pre-existing `tools/luci/check-rpc-errors.js` fails its overview `no error on success` assertion; it does not cover the Devices view and neither overview nor profiles was changed. The race detector was not runnable because `gcc` is absent; `make fmt-check` was unavailable because `make` is absent (direct `gofmt -l` passed).
- Requirement IDs, scenario IDs and superseded history were preserved; D-21/REQ-067/scenarios 185–199 are marked superseded; FDB is consistently supporting-only; SIGHUP is consistently logged/ignored; active docs match the four-method API, schema v2 migration and LuCI page.

## 5. Open risks and verdict

- **Target validation pending:** AX3000T runtime checks for all four discovery sources, LAN bridge scope, optional `bridge` package, ubus/rpcd ACL, flash migration/write counts and real browser rendering were not executed. No target claim is made.
- **Accepted residual risks:** rollback double-failure after audit failure; host platform lock test failures and unrelated pre-existing LuCI RPC-errors script failure; target validation dependency for acceptance.
- No open Critical or Major finding remains in the audited scope. Minor findings were fixed. The implementation is suitable for owner review, but this audit does **not** mark Phase 5 accepted.

**Final status: `READY FOR OWNER REVIEW`**

## 6. Dated correction (2026-12-21, follow-up verification)

Follow-up source verification confirmed the findings and fixes recorded above.
It additionally found a storage-outcome reporting defect left in the audit
rollback path: published-unconfirmed writes were reported as unchanged, a
successful rollback error still said the change was saved, failed rollbacks
were not logged, and the audit writer discarded publication state. Fixed in
commit `a927b29dfe13f24a5bde440d5d10caa801c843d1` with outcome-aware device,
migration, rollback and audit writes and focused tests. Host checks were rerun;
WSL2 race tests passed for `internal/devices`, `internal/audit`, `internal/api`
and `internal/ubus` at the exact pushed commit. No open Critical or Major
finding remains. Target verification remains **BLOCKED** pending an authorized
AX3000T window and is not claimed as PASS. The complete final verification and
target procedure are in `analysis/179`; the original audit text above is
preserved.
