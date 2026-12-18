# Task No. 158 — Task 157 Independent Audit Report

**Date:** 18.12.2026. **Branch:** `work`. **Audited task:** Task 157 — operational reliability verification of the Phase 4 engine slice on AX3000T. **Base HEAD:** `886f7b19241b6c5f53b4f8a3970511f7ad06fe27`. **Main:** unchanged (`4652df690ad83a3323c0f4e9ad917ddf88a85d6f`). **Installed Test Build:** `20261217T065958Z-748dee0`.

## 1. Scope and method

Independent review of the Task 157 diff, host tests, target evidence, browser results, W-03 measurements, restoration audit and closure conclusions:

- **Git and scope:** branch `work`, base HEAD, protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch`, no new branch, no merge to `main`, normal fast-forward push only. Only two test files changed; no production code, API, settings or architecture change.
- **Host tests:** reviewed `internal/engine/observe_test.go` and `internal/xray/observatory_test.go` additions; ran `go test ./internal/engine ./internal/xray`; checked existing stale/unreadable-settings/blackhole tests and `git diff --check`.
- **Target evidence:** reviewed profile/subscription logs, engine 24-check log, child-kill log, harness 23-check log, browser results, W-03 `/proc` measurements, baseline hashes and final restoration output. Verified that no credentials, UUIDs, keys or SIDs appear in reports.
- **Honesty check:** checked every PASS/PARTIAL claim against available evidence; no claim that product `direct_on_failure=false` was target-verified; no claim that target stale/API-error/unreadable branches were induced; no claim that W-03 is complete; no claim that Phase 4 is accepted.
- **Limitation:** the auditor did not independently operate the router; the audit reviews the recorded repository and target evidence, including the final restoration audit.

## 2. Findings

### A-157-O1 — Informational/blocker: product `direct_on_failure=false` workflow is missing

`vpnmanager.config.get/set` returns `VM_ERR_UNSUPPORTED`. The model default, compiler `fallbackTag`, invariants G5, host test `TestDirectOnFailureFalseUsesBlackhole`, pinned-Xray validation of a generated false config and the harness blackhole fail-closed copy are valid evidence, but the product API cannot set `direct_on_failure=false`. This is a genuinely missing product workflow and a Phase 4 closure blocker, not a defect in the Task 157 test changes. **No action required in Task 157 beyond honest classification.**

### A-157-O2 — Informational/limitation: target stale, API-error-while-alive, deadline-exceeded-while-alive and unreadable-settings branches not induced

These branches were covered by host tests (`TestObserveObservatoryErrorWhileProcessAliveIsNotEngineDown`, `TestClassifyErrorCodes`, existing stale/settings tests) and boundary tests, but not safely induced on target. C-04, C-05 and T-05 remain PARTIAL. **Accepted limitation; no target claim is made.**

### A-157-O3 — Informational: W-03 measurements are partial

Xray RSS 30.7–31.8 MB, 8 threads; `vpnmand` RSS ~18.5 MB, 10 threads; ~0.39 s CPU over 268 s; loadavg 0.07–0.11; observed probe cycle ~300 s. Other W-03 criteria (empty/non-matching `subjectSelector`, sequential mode, large-subscription concurrency, first/subsequent cycle boundary, open-connection behavior, unreadable-settings and product `direct_on_failure=false` boundaries) remain open. **W-03 remains PARTIAL; no threshold invented.**

### A-157-O4 — Informational: test-driver assertion errors were corrected

Initial profile/subscription checks expected assignments to survive ID regeneration and expected a still-running feed to fail; child-kill expected an underscore tag instead of the hyphenated tag; the first harness runs had wrong JSON field name, wrong tag spelling, missing A stop between cases, BusyBox fractional `sleep` and orphan cleanup errors. Corrected runs passed (reconcile 13/13, engine 24/24, harness 23/23). The child-kill log retains one assertion FAIL for the tag spelling; the actual config selector `["srv-srv-dca543c3deb1"]` was correct and the corrected check passed in the harness run. **No product defect; evidence is transparent about the test-side errors.**

### A-157-O5 — Informational: LuCI synthetic-session UCI error

The authenticated browser session was created with `session.grant` and lacks UCI ACL, so LuCI core `uci/get` produced a permission error in the console. The VPN Manager overview rendered HTTP 200 with no product page exceptions or failed requests in all four states. **Test-session artifact; not a product defect.**

### A-157-O6 — Informational: baseline server count

The restored `servers.json` contains three baseline servers (`srv_3f780010a56f`, `srv_3bbe03581b37`, `srv_9d03e7828e6d`) and matches the baseline hash. The restore script initially expected two; the restored file hash proves the baseline state. **No impact; restoration PASS.**

## 3. Verification of audit checks

| Audit item | Independent conclusion |
|---|---|
| Scope and Git | **PASS** — only two host test files changed; protected untracked files untouched; no production/API/settings change; `main` unchanged |
| Host tests | **PASS** — `go test ./internal/engine ./internal/xray` passes; new API/deadline/unimplemented and gRPC classification tests are meaningful; `git diff --check` clean |
| Profile validation | **PASS** — valid save, 7 invalid saves rejected with unchanged hash, built-in protection, missing assignment refusal, no Xray started |
| Subscription/override reconciliation | **PASS** — reorder/only-B/failed/empty/restore behavior matches REQ-025 and override preservation; corrected checks pass |
| Dynamic loss/recovery | **PASS** — product-owned Xray, fresh dead/alive rows, PID unchanged, no false fallback while B alive, auto recovery |
| Manual override failure/recovery | **PASS** — narrowed selector, unselected B kept, derived direct fallback on fresh dead A, fallback cleared on recovery, PID unchanged |
| Child exit | **PASS** — `DEGRADED/ENGINE_DOWN`, `process.running=false`, `observability.engine_down=true`, no restart, `vpnmand` alive, recovery new PID |
| Harness traffic | **PASS** — pinned `run -test` OK; loopback-only listeners; B attribution on loss, A attribution on recovery, DIRECT on manual failure, blackhole fail-closed with no DIRECT/B line |
| Live browser | **PASS** — HTTP 200 authenticated overview in four states; expected text; sentinel hidden; no product exceptions/failed requests |
| `direct_on_failure` path | **PARTIAL as honest limitation** — missing product config API; compiler/invariants/host/pinned-Xray/harness evidence present; not target-verified through product |
| W-03 | **PARTIAL** — measurements recorded; open criteria remain open |
| Restoration and safety | **PASS** — five hashes byte-for-byte, assignments absent, `/etc/config`/crontab unchanged, nft only `inet fw4` 157 lines, `vpnmand` 17874, no Xray/vpmtestctl/test listeners, temp sessions/files removed, `/tmp/vpmtools` preserved, no reboot/package install |
| Evidence honesty and secret hygiene | **PASS** — reports use IDs, tags, hashes and sanitized fields; no UUID/key/SID; no unsupported PASS claims |
| Documentation/traceability | **PASS at handover** — reports 157–158 created; affected rows in `analysis/141`, `analysis/23`, `ROADMAP.md`, `analysis/00-README.md` updated |

## 4. Audit decision

**Task 157 verification is COMPLETE within its authorized scope.** No Critical or Major product defect was found in the Task 157 diff or target evidence. The operational reliability checks that could be safely performed passed: profile validation, subscription/override reconciliation, dynamic server loss/recovery, manual override failure/recovery, unexpected child exit, harness traffic attribution, live LuCI overview and baseline restoration.

**Phase 4 is not accepted.** The missing product `direct_on_failure=false` workflow, target stale/API-error/unreadable-settings branches and open W-03 criteria remain non-PASS. `main` remains unchanged; no merge to `main` is authorized by this audit.
