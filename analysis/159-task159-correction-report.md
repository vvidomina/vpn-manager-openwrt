# Task No. 159 — Observatory Error Classification Correction and Task 157 Audit Closure

**Date:** 18.12.2026. **Branch:** `work`. **Base HEAD:** `a46ce348db8cb8ebf364107d650988e102a63333`. **Implementation commit SHA:** `76c39717afec3dcc15bb7c5eea0de09d57f124ad`. **Main:** unchanged (`4652df690ad83a3323c0f4e9ad917ddf88a85d6f`). **Installed Test Build:** `20261217T065958Z-748dee0` (not changed; no router tests repeated).

## 1. Scope

Task 159 resolves the two Minor findings from the independent audit of Task 157:

- **A-157-M1 (Minor):** `codes.Canceled` was classified as `deadline_exceeded` in `internal/xray/observatory.go`.
- **A-157-M2 (Minor):** the introductory status in `ROADMAP.md` still reflected Task 154 and did not record Task 157 evidence.

The owner authorized the minimal production-code correction. No other production behavior, API, settings, architecture, approved requirement or target state was changed. No AX3000T tests were repeated.

## 2. Changed files

| File | Change |
|---|---|
| `internal/xray/observatory.go` | `classifyError` maps only `codes.DeadlineExceeded` to `ErrorDeadlineExceeded`; `codes.Canceled` and other non-`Unimplemented` RPC errors map to `ErrorAPI`. |
| `internal/xray/observatory_test.go` | `TestClassifyErrorCodes` expects `Canceled` → `api_error`, keeps `DeadlineExceeded` → `deadline_exceeded` and `Unimplemented` → `unimplemented`, and covers `Unavailable`, `Internal` and `Aborted` → `api_error`. |
| `internal/engine/observe_test.go` | Added `TestObserveEngineDownTakesPrecedenceOverObservatoryError`; existing alive-error test continues to cover `api_error`, `deadline_exceeded` and `unimplemented`. |
| `ROADMAP.md` | Introductory status and active “not implemented” bullet aligned with Task 157 evidence: T-03 PASS for the verified dynamic loss/recovery and `fallbackTag` scope; T-05, C-04, C-05 and W-03 PARTIAL; Phase 4 BLOCKED, not accepted, not merged into `main`. Historical Task 154 and Task 157 blocks preserved. |
| `analysis/158-task157-independent-audit-report.md` | Added §5 recording the two original Minor findings, corrections, exact checks, closure and unchanged limitations. Historical Task 157 audit text preserved. |
| `analysis/141-phase4-target-evidence-matrix.md` | Updated the active scenario introduction to record Task 157 evidence and the T-03 PASS scope; historical Task 152/154 status blocks preserved. |
| `analysis/159-task159-correction-report.md` | This completion report. |

The implementation commit `76c39717afec3dcc15bb7c5eea0de09d57f124ad` contains the code, tests, Roadmap and audit-record changes. This report and the `analysis/141` consistency update are added in the immediately following documentation commit.

## 3. Correction detail

### 3.1 gRPC error classification

The normative contract in `analysis/12-stage2-ubus-api.md` §4.1 states:

- `DeadlineExceeded` → `deadline_exceeded`;
- other Observatory RPC errors while Xray is running → `api_error`;
- process absence → `engine_down`, handled by process-state logic, not RPC error classification.

`classifyError` now has:

```go
switch st.Code() {
case codes.Unimplemented:
    res.ErrorCode = ErrorUnimplemented
case codes.DeadlineExceeded:
    res.ErrorCode = ErrorDeadlineExceeded
default:
    res.ErrorCode = ErrorAPI
}
```

Cancellation can occur during daemon shutdown or caller-context cancellation. It is now reported as `api_error` when the process is running, not as `deadline_exceeded`. `Engine.Observe` still checks `process.Status` first and returns `engine_down` before calling the Observatory when the process is absent. Thus an Xray process failure is not misrepresented as an API error, and a genuine RPC error is not hidden.

### 3.2 Roadmap status

`ROADMAP.md` now states:

- T-03 is PASS for the verified dynamic server loss/recovery and `fallbackTag` scope;
- T-05, C-04 and C-05 remain PARTIAL;
- W-03 remains PARTIAL;
- Phase 4 remains BLOCKED, not accepted and not merged into `main`.

This matches `analysis/141-phase4-target-evidence-matrix.md` and `analysis/157-operational-reliability-verification-report.md`. No unverified criterion was promoted to PASS.

## 4. Verification

| Check | Result |
|---|---|
| `go test ./internal/xray ./internal/engine -count=1` | **PASS** — both packages pass |
| `go test ./internal/xray -run TestClassifyErrorCodes -count=1 -v` | **PASS** — `TestClassifyErrorCodes` |
| `go test ./internal/engine -run 'TestObserveObservatoryErrorWhileProcessAliveIsNotEngineDown|TestObserveEngineDownTakesPrecedenceOverObservatoryError' -count=1 -v` | **PASS** — all three alive-error subtests and engine-down precedence test |
| `gofmt -l` on changed Go files | No output |
| `git diff --check` | Clean |
| Diff review | Only the seven files listed in §2 changed; no unrelated production behavior or approved decision changed |

No router tests, builds, package operations, service changes or network changes were performed in Task 159. Task 157 target evidence is reused unchanged.

## 5. Audit conclusions

- **A-157-M1: CLOSED.** `Canceled` is no longer misreported as `deadline_exceeded`; deadline expiry remains `deadline_exceeded`; process absence remains distinct as `engine_down`; regression tests pass.
- **A-157-M2: CLOSED.** Roadmap introductory status and active wording are consistent with Task 157 evidence, `analysis/141` and the Task 157 report.
- **Phase 4 remains BLOCKED, not accepted and not merged into `main`.**

## 6. Remaining limitations

- Product `direct_on_failure=false` workflow remains missing: `vpnmanager.config` returns `VM_ERR_UNSUPPORTED`.
- Target stale >312 s, API-error-while-alive, deadline-exceeded-while-alive and unreadable-settings branches were not induced on AX3000T; host tests cover them.
- C-04, C-05, T-05 and W-03 remain PARTIAL.
- No target verification was repeated or added by Task 159.
- Protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` remain untouched.
