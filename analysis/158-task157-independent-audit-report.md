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

## 5. Task 159 follow-up — original Minor findings and closure

Task 159 was authorized to resolve the two Minor findings from the independent audit of Task 157 without repeating AX3000T verification. The historical Task 157 evidence above is unchanged.

### 5.1 Original Minor findings

- **A-157-M1 (Minor) — `codes.Canceled` misclassified as `deadline_exceeded`.** `internal/xray/observatory.go` mapped both `codes.DeadlineExceeded` and `codes.Canceled` to `ErrorDeadlineExceeded`. The normative contract in `analysis/12-stage2-ubus-api.md` §4.1 maps only `DeadlineExceeded` to `deadline_exceeded`; other Observatory RPC errors while Xray is running map to `api_error`. Cancellation can occur during daemon shutdown or caller-context cancellation and must not be reported as a deadline expiry.
- **A-157-M2 (Minor) — Roadmap introductory status stale.** The `ROADMAP.md` introductory status still described the Task 154 state (`T-03` PARTIAL) and did not reflect Task 157 evidence: `T-03` PASS for the verified dynamic server loss/recovery and `fallbackTag` scope, `T-05`/`C-04`/`C-05` PARTIAL, `W-03` PARTIAL, and Phase 4 BLOCKED. The active “not implemented” bullet also repeated the old `T-03` PARTIAL wording.

### 5.2 Corrections

- **Code (`internal/xray/observatory.go`):** `classifyError` now maps only `codes.DeadlineExceeded` to `ErrorDeadlineExceeded`; `codes.Canceled` and other non-`Unimplemented` RPC errors fall through to `ErrorAPI`. No general error-handling redesign was made. `Engine.Observe` still checks process state first: process absence returns `engine_down` before any Observatory call, so an Xray process failure is not reported as an API error. Cancellation while the process is running is reported as `api_error`, not `deadline_exceeded` and not `engine_down`.
- **Tests (`internal/xray/observatory_test.go`):** `TestClassifyErrorCodes` now expects `codes.Canceled` → `api_error`; `codes.DeadlineExceeded` remains `deadline_exceeded`; `codes.Unimplemented` remains `unimplemented`; `codes.Unavailable`, `codes.Internal` and added `codes.Aborted` map to `api_error`.
- **Tests (`internal/engine/observe_test.go`):** added `TestObserveEngineDownTakesPrecedenceOverObservatoryError`, which sets the process to not running while the Observatory source returns `api_error` and verifies `engine_down=true`, no RPC error code, no servers and no fallback. Existing `TestObserveObservatoryErrorWhileProcessAliveIsNotEngineDown` continues to cover `api_error`, `deadline_exceeded` and `unimplemented` while the process runs.
- **Documentation (`ROADMAP.md`):** the introductory status now records Task 157 evidence and the active “not implemented” bullet no longer says `T-03` is PARTIAL. Historical Task 154 and Task 157 status blocks are preserved. `analysis/141` and the Task 157 report were not changed and remain consistent with this wording.

### 5.3 Checks performed

- `go test ./internal/xray ./internal/engine -count=1` — PASS (`internal/xray` and `internal/engine`).
- `go test ./internal/xray -run TestClassifyErrorCodes -count=1 -v` — PASS.
- `go test ./internal/engine -run 'TestObserveObservatoryErrorWhileProcessAliveIsNotEngineDown|TestObserveEngineDownTakesPrecedenceOverObservatoryError' -count=1 -v` — PASS, including all three alive-error subtests and the engine-down precedence test.
- `gofmt -l` on the three changed Go files — no output.
- `git diff --check` — clean.
- Diff review: only `internal/xray/observatory.go`, `internal/xray/observatory_test.go`, `internal/engine/observe_test.go`, `ROADMAP.md`, this audit report and the Task 159 report changed. No router tests were repeated; no target claim was added.

### 5.4 Closure and remaining limitations

- **A-157-M1: CLOSED** — `codes.Canceled` is no longer classified as `deadline_exceeded`; `DeadlineExceeded` remains correctly classified; process absence remains distinct as `engine_down`; focused regression tests pass.
- **A-157-M2: CLOSED** — `ROADMAP.md` introductory status and active wording now match Task 157 evidence, `analysis/141`, and the Task 157 report.
- **Remaining limitations unchanged:** product `direct_on_failure=false` workflow is missing (`vpnmanager.config` returns `VM_ERR_UNSUPPORTED`); target stale >312 s, API-error-while-alive, deadline-exceeded-while-alive and unreadable-settings branches were not induced; `C-04`, `C-05`, `T-05` and `W-03` remain PARTIAL. **Phase 4 remains BLOCKED, not accepted and not merged into `main`.**
