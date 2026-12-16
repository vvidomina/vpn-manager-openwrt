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
