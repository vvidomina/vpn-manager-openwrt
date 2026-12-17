# Task No. 147 — Task 146 Independent Audit Report

**Date:** 16.12.2026. **Branch:** `work`. **Audited range:**
`37c4583fb62b07de239733a988d539777bf41046` through the Task 146 implementation
commits on `work` (implementation `e56be25`, lifecycle test correction
`6e31a39`, and the final documentation/report commit). **Main:** unchanged.

## 1. Audit scope and method

Independent review of the Task 146 diff against the task requirements and
normative documents:

- `vpnmand` application file logging, stderr/system logging preservation,
  permissions, safe creation and failure/recovery handling.
- Secret redaction in logger output and logs API responses.
- Logs API dispatch, fixed source allowlist, request validation, bounds,
  missing/empty/partial/concurrent cases and path traversal/symlink protection.
- ACL read-only permissions and SID authorization tests.
- LuCI Logs view/menu integration, RPC error handling, states, layout bounds,
  absence of polling/browse/delete/edit/search and secret exposure.
- Package artifacts, Test Build allowlist, install/remove/lifecycle hooks,
  cron/logrotate integration, production exclusion of test tools.
- M-10 validation, compiler mapping and pinned Xray v26.11.9 matcher behavior.
- Test quality, failures, documentation consistency and traceability.

The audit included static review, targeted Go/LuCI/shell checks, Linux WSL
tests and SDK APK inspection. It did not execute router commands. Target
behavior remains unverified and blocked by owner authorization.

## 2. Findings

### A-146-01 — Major, fixed

`internal/logging.OpenFile` checked an existing path with `Lstat` and then
opened it with `os.OpenFile` without `O_NOFOLLOW`. A final-component symlink
swapped between the two calls could be followed.

**Correction:** added Unix `openLogFile` using
`O_WRONLY|O_APPEND|O_CREAT|O_NOFOLLOW|O_CLOEXEC` with mode `0600`, then
re-checked the opened file as regular and applied `0600`. Windows keeps the
preceding `Lstat` checks and `os.OpenFile` for non-target tests. Symlink and
directory refusal tests pass.

### A-146-02 — Minor, fixed

`internal/logs.openNoFollow` used `O_NOFOLLOW|O_CLOEXEC` but not `O_NONBLOCK`.
A swapped-in FIFO could block the management API before the regular-file check.

**Correction:** Unix reads now add `O_NONBLOCK`; the bounded regular-file check
and tests still pass on Linux.

### A-146-03 — Minor, fixed

The added lifecycle assertion ran `test-remove.sh --all` after an ordinary
removal had already deleted the Test Build manifest while runtime logs were
retained. Correct fail-closed behavior refused with exit 6, so the test
wrongly failed two assertions.

**Correction:** commit `6e31a39` reinstalls the Test Build before the `--all`
case; the rerun passed `RESULT pass=443 fail=0 blocked=1` and still verifies
ordinary removal preserves logs.

### A-146-04 — Minor, fixed

The existing `tools/test-logrotate.sh` static check searched all files under
`internal/api`, including the new test that intentionally asserts
`set_rotation` is unsupported. This caused a false positive and conflicted with
required `set_rotation` rejection tests.

**Correction:** the check excludes `*_test.go` and tests production LuCI/API
source only. `sh tools/test-logrotate.sh` passes `PASS=46 FAIL=0 BLOCKED=0`.

### A-146-05 — Minor, fixed

Documentation initially described 26 APK paths. `apk adbdump` reports
`paths: 25 items` (25 path records) with five view files, including
`logs.js`; adding a file under an existing directory does not add a path
record.

**Correction:** `packaging/vpnmanager/README.md` and `analysis/141` now state
25 path records with five LuCI view files; the completion report records the
exact metadata.

### A-146-06 — Minor, fixed

The domain validator's boundary check was hardened to reject leading/trailing
underscore explicitly in the per-label loop and regression tests cover
`_example.com` and `example_.com`; the comment and No. 13 wording match the
actual rule (labels start/end alphanumeric, internal hyphen/underscore
allowed). Matcher prefixes, wildcards, trailing dots, empty labels and
overlong labels remain rejected.

### A-146-07 — Minor, fixed

The mixed-case M-10 description could be read as implying Xray matching is
case-sensitive. Pinned Xray v26.11.9 source confirms:
`common/geodata/rule_parser.go` maps `full:` to `Domain_Full` and `domain:` to
`Domain_Domain`; `common/geodata/domain_matcher.go` lowercases both patterns;
`app/router/condition.go` lowercases the requested domain;
`common/geodata/strmatcher/matchers.go` performs exact equality for `full:` and
dot-boundary suffix matching for `domain:`.

**Correction:** No. 12 §3.5 and No. 13 §4.3 now state that the application
preserves stored mixed case and pinned Xray lowercases patterns/domains
internally.

## 3. Checks reviewed

- Application file logging writes observable lines to the approved path and
  stderr; modes are `0600`/`0755`; open/write failures are diagnosed through
  stderr, preserve system logging, retry and report recovery; shutdown closes
  the writer; `copytruncate` keeps the writer alive without restart.
- Logs API has only three fixed source names; `lines` is strictly
  20/50/100 with default 20; maximum 100 lines and 256 KiB; missing/empty,
  symlink, traversal, permission, invalid, canceled and concurrent cases are
  covered; responses redact secrets; `get_rotation` is read-only and bounded.
- ACL grants exactly the three read methods in all three groups; no write
  method, no file/UCI access, no `set_rotation`; SID allow/deny/missing
  behavior tested.
- LuCI Logs view has a dedicated menu route, manual refresh, source/limit
  controls, sanitized first-line errors, empty/error/stale states, read-only
  rotation state, wrapping display and no polling/browsing/editing/deleting/
  searching/console output. Host Node integration tests pass; real browser
  verification remains blocked.
- Package/Test Build integration includes `logs.js`, menu and allowlist;
  lifecycle verifies Logs menu/ACL/view/logrotate/cron removal and log
  retention; production APK excludes `vpmtestctl`; metadata is
  `depends: libc, logrotate, !xray-core`.
- M-10: compiler emits distinct `full:` and `domain:` entries; validation
  enforces domain boundaries and rejects prefixes/trailing dots/malformed
  syntax; no `keyword`/`regexp`; stored profiles are not rewritten. Host
  compiler/validation tests pass; target routing remains blocked.
- SDK build at `6e31a39` produced `vpnmanager-0.2.0-r3.apk` (15,682,491 bytes,
  SHA-256 `933202ad167dc5555d1f7ce08fb8870e88aeef6a4aa5a2ef4557ba2f8c8b176b`),
  five LuCI views, pinned Xray SHA-256, no `NEEDED` libraries, no test helper.
- Normative docs, Roadmap, packaging README and Task 144 reports are
  consistent with the Task 146 changes; historical M-10 wording is marked
  superseded rather than erased.

## 4. Open findings

No open Critical or Major findings remain. All findings above were fixed and
rechecked on the host/WSL/SDK scope.

Accepted residual risks/limitations (not audit defects):

- `/var` is RAM-backed on standard OpenWrt; logs are lost on reboot by design.
- `copytruncate` can lose records in the copy/truncate window; documented.
- On a log open/write failure the daemon intentionally continues with system
  logging and does not fail startup.
- Internal underscore labels are accepted for stored-profile compatibility;
  boundary labels remain alphanumeric-first/last.
- W-15 flash/RAM measurement, real `crond` rotation, real browser/uhttpd/rpcd
  interaction, real APK install/upgrade/remove/reinstall and M-10 routing were
  not executed on AX3000T and remain **BLOCKED — owner authorization required**.

## 5. Decision

Task 146 is complete for the authorized host/build scope and ready for normal
review on `work`. It is not target-verified, not accepted for release and not
merged into `main`.

## 6. Follow-up audit (16.12.2026, authorized target execution)

This section audits the follow-up on `work` after independent real-browser and
target execution. It supersedes the host-only target limitations in §4; §2
findings A-146-01…07 remain closed.

### 6.1 New findings

- **A-146-F1 — Minor, fixed.** After a successful refresh of one Logs source, a
  failed switch to another source retained the previous success timestamp.
  `logs.js` now clears `state.lastSuccess` when the source changes; the
  regression in `tools/luci/check-logs.js` fails on the old view. Commit
  `8460b951ae1e05290080a7d05ea110ef3fc5f222`.
- **A-146-F2 — Major, fixed.** The Logs view assigned `logEl.attrs.style`; in
  the real LuCI browser DOM `<pre>` has no `attrs` object and rendering threw.
  The view now assigns `logEl.style.cssText`. The LuCI sandbox exposes a
  read-only `attrs.style` and rejects writes to it, matching the browser; the
  regression fails on the old code. Commit
  `daf0d214326399ab75e66774603e6dc9e4384ef3`.
- **A-146-F3 — Minor, resolved without code extension.** The owner authorized
  full Test Build cleanup even without a manifest. Verification showed the
  router state already clean (no manifest/payload/roots/processes), so the
  reviewed `test-remove.sh --all --confirm-delete-data` returned 0 with
  `чистое состояние: удалять нечего`. No manifestless deletion extension was
  added: `--all` still fails closed with exit 6 when roots exist without a
  manifest, and only removes the stale owned cron line in a clean state.
- **A-146-F4 — Minor, documentation/provenance resolved.** The host-only
  report cited the earlier SDK APK `933202ad...` (15,682,491 bytes at `6e31a39`)
  and an intermediate APK `75ec2b68...` at `85c282e` / Test Build at `8460b95`.
  The final artifact is the `daf0d21` Test Build
  (`BUILD_ID=20261216T133625Z-daf0d21`,
  `build_sha256=4420280fd3856b41873defc1f373f54663ff6097c5e2117c7daf693b0356ff86`,
  14 files, `BUILD` SHA-256
  `c8acad35aa26538668e7fc250fe5728ec4480db6d85e8c3529b321698f154427`, manifest
  SHA-256
  `889b4a6b9e6cfc4d8319b81faa95397d8994385ed32978d8870a6acfae0787ca`) and SDK APK `7c4d37a4...` (15,682,493 bytes).
  Report 146 preserves the old values explicitly as historical artifacts and
  records that the old artifact was not reinstalled.

### 6.2 Target scope audited

- Final Test Build installed from `daf0d21`; 14 payload files verified against
  manifest SHA-256/mode/owner; installed manifest status `installed`.
- T-09: application log mode `0600` in directory `0755`, matching system log
  lines, controlled open-failure warning with daemon/API alive, normal recovery.
- T-10: target API 41/41 assertions — fixed sources, line bounds, error classes,
  redaction, method-level ACL denials, read-only methods, concurrent reads.
- T-11: real Chrome session — all Logs states, source switch, line limits,
  wrapping/narrow view, secret hygiene, read-only controls, zero page errors;
  the Major DOM defect and Minor timestamp defect are fixed and regression-
  tested.
- T-12: controlled >1 MB logs rotated by exact marked logrotate command using
  installed config/status; `.1.gz` archives valid with matching sizes, active
  inodes and `vpnmand` PID unchanged, API reads bounded during rotation and
  after, daemon continued writing without restart, unrelated cron line and
  marker preserved exactly once. Xray was stopped, so its PID check is N/A;
  first-run missing-state `daily` behavior is documented.
- T-13: target profile API accepted mixed-case domain/suffix and rejected 13
  invalid forms with `VM_ERR_VALIDATION`; generated matchers were
  `full:Example.ORG`, `domain:Example.NET`, `domain:MixedCase.Example`,
  `full:Exact.Sub.Example`; target pinned Xray 26.11.9 `run -test` reported
  `Configuration OK`. Real traffic routing remains **BLOCKED** (no test server /
  harness; enabling VPN would change network/firewall outside the window).
- T-14: Test Build lifecycle PASS (idempotent reinstall, ordinary removal
  preserving `/etc/vpnmanager` byte-for-byte and log files/archives, owned cron
  line removal/preservation, reinstall final and manual start). Production APK
  lifecycle on router is **NOT RUN / BLOCKED**.
- Final state: `vpnmand` running (PID 31407 observed), Xray stopped, 13 ubus
  objects, cron marker once, config hashes identical to preflight
  (`network bbe52b60...`, `firewall 552ad5f7...`, `wireless 74437a31...`,
  `dhcp 024d98b7...`, `uhttpd 139afe79...`), WAN `178.66.70.101` via
  `95.55.24.1`, no reboot, no WAN/Wi-Fi/firewall/DNS/UDP changes. `logrotate`
  and its dependencies were the only packages added. Temporary test paths were
  removed; `/tmp/vpmtools` was preserved.

### 6.3 Follow-up open findings and decision

No open Critical or Major findings remain in the authorized scope. Residual
limitations are: real M-10 traffic routing is **BLOCKED**; production APK
install/upgrade/remove/reinstall on the router is **NOT RUN**; Xray was stopped
so the Xray PID check during rotation is N/A; first invocation with a missing
logrotate status file adopts standard `daily` state initialization and skips
rotation until the next day; `copytruncate` retains the approved small loss
window; `/var` logs are RAM-backed; no reboot/autostart was exercised.

Task 146 follow-up is complete for the authorized target scope. Phase 4 is
not accepted for release and `main` is unchanged.

## 7. Follow-up audit (17.12.2026 — UI timestamp formatting)

### 7.1 Scope and method

Independent review of the timestamp follow-up diff on `work` (`6980be9` and
`277cdd7`) plus documentation, focused tests, the WSL2 Test Build and the real
Chrome verification on AX3000T. Scope: format and timezone resolution, fallback,
offset/DST handling, invalid values, view coverage, raw log-line preservation,
ACL, build/test inventory and report/traceability consistency.

### 7.2 Findings

- **A-146-F5 — Major, fixed.** `datetime.js` initially returned a plain object
  from its LuCI module factory. The real LuCI 25.12 loader requires a
  `baseclass` constructor and failed on Logs/Overview/Subscriptions with
  `TypeError: "view.vpnmanager.datetime" factory yields invalid constructor`.
  **Correction:** commit `277cdd7` changes the helper to
  `'require baseclass'` and `return baseclass.extend({...})`. Real Chrome then
  loaded the pages with zero page errors; the final Test Build was rebuilt from
  that commit.
- **A-146-F6 — Minor, fixed.** The host sandbox accepted a plain object helper
  and therefore did not model the real LuCI loader requirement.
  **Correction:** `tools/luci/rpc-sandbox.js` now requires the module factory
  to return a constructor and instantiates it like LuCI;
  `check-artifacts.js` requires the helper to use `baseclass.extend`. This
  guard fails for the old helper and passes for the final one.
- **A-146-F7 — Minor, accepted out-of-scope backend issue.** The existing
  `vpnmanager.logs.get_rotation` API serializes the `logrotate.status` wall
  clock (`20:00` MSK) as `2026-12-16T20:00:00Z` because the daemon's Go
  `time.Local` is UTC on the target. The UI correctly formats that API value as
  UTC converted to router time (`23:00:00 UTC+3`). The task explicitly forbids
  changing API/stored timestamps, so no backend change was made. This is a
  pre-existing API timezone-basis limitation; a separate owner decision would
  be required to change the API contract. Documented in `analysis/146` §8.4–
  §8.5.
- **A-146-F8 — Minor, verification limitation only.** Stored subscriptions on
  AX3000T are empty, so the live `updated_at` cell was not rendered in the real
  browser. Host view tests cover it, and Overview `observed_at` provided the
  second live affected timestamp. No product defect found.

### 7.3 Checks reviewed

- Shared formatter: single `active: true` IANA zone; explicit UTC fallback on
  RPC denial/failure/no active/multiple active/invalid zone; no browser time or
  hardcoded offset; positive/negative/fractional offsets and DST verified;
  missing/invalid/out-of-range/year 0 render `—`, epoch zero valid.
- Views: Logs metadata mtime, rotation `last_run`, refresh timestamp and stale
  warning use the helper; Overview `observed_at` and Subscriptions `updated_at`
  use the same helper; Profiles/Server unchanged; API/stored timestamps and log
  files unchanged; raw Xray access/error lines byte-for-byte unchanged.
- ACL: all three read groups grant only read-only `luci.getTimezones`; no UCI or
  file access; artifact checks verify all three groups.
- Build/lifecycle: helper included in build copy, Test Build allowlist,
  install/remove mapping and artifact inventory; final Test Build has 15 files
  and matching manifest hashes.
- Real Chrome on AX3000T: Logs HTTP 200; `America/New_York` and `Asia/Tokyo`
  browser timezones produced identical router-time strings; Logs metadata,
  rotation, refresh and stale timestamps formatted; raw app/access/error lines
  matched byte-for-byte; Overview `observed_at` formatted; zero page errors;
  controlled access.log restored; error.log unchanged.
- Final router state: Test Build `20261217T040726Z-277cdd7` installed,
  `vpnmand` running, Xray stopped, config/data hashes identical to preflight,
  own temp paths removed and `/tmp/vpmtools` preserved; rotation test status
  file removed to restore preflight.

### 7.4 Decision

No open Critical or Major findings remain. A-146-F5 and A-146-F6 are fixed and
verified in real Chrome; A-146-F7 is a documented pre-existing API limitation
left unchanged by explicit scope; A-146-F8 is a documented verification
limitation. The timestamp follow-up is complete for the authorized scope. Phase 4
remains not accepted for release and `main` is unchanged.

## 8. Corrective audit — logrotate `last_run` timezone conversion (17.12.2026)

### 8.1 Scope and method

Independent review of corrective commit
`19da809ae17168a924558ceca761dc4a715b7dac` on `work`, its regression tests,
reports and target evidence. Scope: router timezone discovery through OpenWrt's
existing `/etc/TZ` mechanism, wall-time-to-instant semantics, offset/DST
handling, API RFC 3339 contract, preservation of invalid/missing behavior,
absence of hardcoded zones/offsets/browser time/dependency/subsystem, LuCI
formatter compatibility, target verification and documentation consistency.

Checks reviewed:

- `internal/logs/tz.go`: POSIX parser for fixed, fractional and DST rules (`M`,
`J`, `N` and transition times); standard vs DST offset selection; `time.Local`
fallback on missing/invalid timezone; no network, zoneinfo, daemon or dependency.
Follow-up `605f782` replaces `os.ReadFile` with `os.Open` plus
`io.LimitReader(maxTZBytes+1)` in `readRouterZone`; files at or below 512 bytes
are parsed, files above 512 bytes are rejected without reading the whole file.
- `internal/logs/logs.go`: `TimezoneFile` injection defaults to `/etc/TZ`; only
approved status entries are considered; invalid/unparseable entries are skipped;
`last_run` remains RFC 3339 with the explicit offset; ordering compares actual
instants.
- Tests: correct instant/offset/RFC 3339; same wall time under `MSK-3` vs `EST5`
and fractional `IST-5:30`; DST on both sides of spring/autumn transitions with
optional IANA `Europe/Berlin` comparison; invalid/missing status and
missing/invalid `/etc/TZ` fallback; parser rejection cases; API response with
router timezone; existing LuCI formatter/view assertions render
`16.12.2026 20:00:00 UTC+3` and reject `23:00:00`.
- Follow-up tests (`605f782`): exact 512-byte timezone input is accepted and
converted (`MSK-3`), 513-byte input is rejected; missing and unreadable paths
retain `time.Local` fallback; a counting reader with 8192 bytes asserts that
exactly 513 bytes are read, so an unbounded read fails the test. `J` rules
are tested in leap year 2028 and non-leap year 2027 (J60 is March 1; February
29 remains standard time in the leap year); `N` rules are tested with N59 and
N300 across leap/non-leap years; a southern-hemisphere zone crosses New Year
and is checked before/after both October and April transitions. Every new case
asserts the RFC 3339 string, the UTC instant and the numeric offset; existing
`M` and Europe/Berlin tests remain.
- Local/WSL evidence: focused `go test` for `internal/logs` and API Logs tests,
full WSL `go test ./... -count=1`, WSL `go vet ./...`, `gofmt`,
`git diff --check`, `node check-datetime.js` and `node check-logs.js` all pass.
Windows full `go test ./...` is limited only by the pre-existing
non-Linux `cmd/vpnmand` kernel-flock tests; the focused Windows packages pass.
WSL Test Build `build/test-605f782` was built from exact commit `605f782`
(`BUILD_ID=20261217T044714Z-605f782`, `SOURCE_COMMIT`
`605f782a35f5bd18c015c93598abd9bf05d6e5f0`, `vpnmand` SHA-256
`eb9e75846bdc4efa525bb140e093a13cf25219cb2a1c502ce5b93e9b3929736e`,
`BUILD` SHA-256
`df6179fb96ca648a6fdc3d9f0e767a07b30da0c161bcf8e6e7a11a1dd489f944`,
manifest SHA-256
`5ea1856fba361c43bd8f39a9fc7d30f74fcaecd409049446e9ab0a0a941f18fa`). It
was not installed on AX3000T because no target-specific regression was found
and the previous AX3000T result remains valid for the unchanged target path.
- Target evidence: actual `/var/lib/logrotate.status` content with
`2026-12-16-20:0:0`; authenticated rpcd/ubus API returned
`last_run: 2026-12-16T20:00:00+03:00`; real Chrome (browser timezone
`America/New_York`) rendered `16.12.2026 20:00:00 UTC+3`, with `23:00:00`
absent; screenshot reviewed; Test Build `20261217T042831Z-19da809` installed,
`vpnmand` running, Xray stopped, temporary status/paths removed, config/data
hashes unchanged.

### 8.2 Findings

Initial review of `19da809` found no Critical or Major findings. A focused
follow-up independent review of `19da809` identified two Minor findings, both
fixed in commit `605f782a35f5bd18c015c93598abd9bf05d6e5f0` and closed here:

- **A-146-F9 — Minor, fixed. `/etc/TZ` was loaded before enforcing the size
  limit.** `loadRouterZone()` used `os.ReadFile()` and checked
  `len(data) > maxTZBytes` afterwards, so a large file could be allocated
  before rejection despite the bounded-read claim. **Correction:** `605f782`
  opens the configured path and reads through `io.LimitReader(r, maxTZBytes+1)`
  in `readRouterZone`, rejecting more than 512 bytes without an unbounded
  allocation. Missing, unreadable, empty, malformed and oversized inputs still
  return nil and keep the `time.Local` fallback; no dependency or API change
  was added. Tests cover exact-limit acceptance, oversized rejection, missing
  and unreadable fallback, and a counting reader that fails if the file is
  consumed without the effective bound.
- **A-146-F10 — Minor, fixed. DST regression coverage missed `J`, `N` and
  southern-hemisphere rules.** The parser implemented `J`, `N` and `M`
  transitions, but tests covered only `M`/Europe/Berlin. **Correction:**
  `605f782` adds focused tests for `J` leap-year/non-leap-year boundaries
  (`J60` is March 1; February 29 stays standard), `N` zero-based boundaries
  (`N59` is February 29 in a leap year and March 1 otherwise; `N300` shifts
  between October 27/28), and southern-hemisphere DST (`AEST-10AEDT` with
  October/April transitions and New Year inside DST). Every case asserts the
  RFC 3339 string, UTC instant and offset. These tests fail if `J` counts a
  leap day, if `N` excludes it, or if southern boundaries use the northern
  interval check.

Previous finding **A-146-F7** (Minor, accepted out-of-scope API timezone-basis
limitation) is now fixed by `19da809` and is no longer open.

### 8.3 Decision

No open Critical, Major or Minor findings remain after `605f782`. The two
follow-up Minor findings A-146-F9 and A-146-F10 are fixed and rechecked on the
host/WSL scope with focused tests, full WSL `go test ./...`, WSL `go vet ./...`,
`gofmt`, `git diff --check` and the LuCI checks. The implementation preserves
the RFC 3339 API contract and unrelated behavior, uses the router's effective
OpenWrt timezone without hardcoding or a custom subsystem, and the previously
verified AX3000T API/UI behavior is unchanged (the target test was not repeated
because no target-specific regression was identified). Production APK lifecycle
and M-10 real traffic routing remain outside this task; Phase 4 remains not
accepted for release and `main` is unchanged.

## 9. Task 148 follow-up — M-10 real traffic verification audit (17.12.2026)

Task 149 independently audited Task 148's AX3000T evidence. The earlier M-10
real-traffic BLOCKED status is superseded: actual HTTPS trace traffic proved
exact (`full:`) and suffix (`domain:`) matching, label-boundary negatives,
distinct VPN/DIRECT egress, matching Xray access-log decisions, failure
recovery and byte-for-byte baseline restoration. No Critical, Major or Minor
product defect was found; three informational/accepted observations are
recorded in `analysis/149`. **Recommendation: ACCEPT Task 148.** Phase 4
remains not accepted for release and `main` is unchanged.
