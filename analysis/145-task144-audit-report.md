# Task No. 145 — Task 144 Independent Audit Report

**Date:** 15.12.2026. **Branch:** `work`. **Audited range:**
`c9367d460098bc94cd36cea0c2d0f1406248b7e2` through the Task 144 commits.

## 1. Audit scope

The audit covered the Task 144 diff: cron integration in the package hooks and
Test Build scripts, geo asset diagnostics and API profile state, the LuCI
note, build and package changes, tests, and the affected normative documents
and target matrix.

## 2. Findings

### A-01 — Major, fixed

`tools/build-test.sh` did not reject a symlinked `OUT` path itself. The path
walk checked parent components only, so `OUT=build/guard-link` reached the
later `XRAY_BIN` check and exited 3 instead of the required path-refusal code
9. The existing build-guard test detected this.

**Correction:** `tools/build-test.sh` now checks `-L "$OUT_ABS"` before the
parent walk. `tools/test-build-guard.sh` reports `PASS=78 FAIL=0 BLOCKED=1`.

### A-02 — Minor, fixed

The new cron lifecycle tests assigned `CRON_STUB_RELOAD_FAIL` and
`CRON_STUB_RUNNING` as function-call prefixes, but the child shell did not
receive `CRON_STUB_RELOAD_FAIL`. The reload-failure assertions therefore did
not exercise the restart fallback.

**Correction:** the test helpers pass both variables explicitly to the child
shell. `tools/test-package-prerm.sh` reports `PASS=70 FAIL=0` and the lifecycle
test passes `425` checks with no failures.

### A-03 — Minor, fixed

The reload-failure case installed over a crontab that already contained the
owned entry. `postinst` correctly returned without a reload because the file
did not change, so the test did not test a failed reload.

**Correction:** the tests remove the owned entry before the reload-failure
install. The restart fallback is now observed.

## 3. Checks reviewed

- `postinst`/`postrm` preserve unrelated crontab lines, collapse duplicates,
  remove only the owned line, keep an empty file, reload a running cron
  service and do not start or stop a stopped service.
- The Test Build installer and remover apply the same rules and record a
  recoverable `partial-install` manifest if the schedule cannot be written.
- The cron line is written atomically with mode `0600` and owner `root`;
  symlinked crontab files and directories are refused.
- Missing geo assets are checked in the Xray lookup order, produce
  `VM_ERR_NOT_FOUND` with the asset name and expected path, and do not reach
  Xray start or configuration publication.
- Profiles without geo rules are not marked invalid. Invalid rule syntax is
  still `VM_ERR_VALIDATION`.
- The package metadata is `libc, logrotate, !xray-core`; both target binaries
  have no `NEEDED` libraries; the Xray SHA-256 matches the pin.
- The target matrix in `analysis/141` covers all four strategies,
  health/fallback, Hysteria2 QUIC, the populated LuCI workflow and package
  lifecycle, with preconditions, procedure, expected result, pass/fail signs,
  host evidence and blocked AX3000T status.
- The normative documents, Roadmap, packaging README and report index agree
  with the implementation.

## 4. Open findings

No open Critical or Major findings remain in the Task 144 scope.

**Correction note (Task 146, 2026-12-16):** the M-10 (`domain`/`suffix`
semantics) open item recorded here was decided by the owner and implemented in
Task 146: `domain` = exact = Xray `full:`, `suffix` = domain and subdomains =
Xray `domain:`, boundary validation required, no `keyword`/`regexp`. Geodata
delivery and target execution remain open/blocked as stated. The `copytruncate`
record-loss window and the lack of target flash/RAM measurement remain
documented risks.

Open items at the time of Task 144 were: M-10 (`domain`/`suffix` semantics,
now superseded by Task 146) and geodata delivery. Target execution remains
blocked by the absence of explicit owner authorization.

## 5. Decision

Task 144 is complete for the authorized host/build scope. It is not
target-verified, not accepted and not merged into `main`.
