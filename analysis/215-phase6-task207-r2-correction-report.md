# Phase 6 Task 207-R2-Correction Report

## 1. Starting Git state

- Repository: `vvidomina/vpn-manager-openwrt`.
- Branch: `work`.
- Starting HEAD: `00f964992ffddb319b3a68872b37edfeb06b5392`.
- `origin/work`: `00f964992ffddb319b3a68872b37edfeb06b5392`.
- `main` / `origin/main`: `4ce3471c5468049f7b92ef388629e0520783b4af`.
- Preserved untracked files: `.wsl_tmp_config`, `task77-documentation-corrections.patch`.

## 2. Root cause of each finding

- M-01: `internal/core/core.go` used `Component` interface values as map keys
  (`failed := make(map[Component]struct{})`) and compared them with `r == comp`.
  A `Component` implementation whose dynamic value is non-comparable (for example
  a struct containing a slice) would panic on those operations.
- M-02: Retryable `vpnComponent` cleanup after partial `Stop()` was not covered by
  explicit tests; `vpnComponent.Stop()` had no memory of which sub-operations had
  already succeeded.
- m-01: `cmd/vpnmand/startup_component_test.go` contained an `errors.Is`
  assertion with an empty body, so a missing joined error did not fail the test.
  `internal/vmerrors.CodeOf` already traversed joined errors, but lacked focused
  tests.
- m-02: `analysis/214-phase6-task207-r2-cleanup-ownership-correction.md`
  identified the gofmt cleanup commit `4ae72a1` as the implementation commit.
- Test plan: scenario 311 was marked `PASS` without naming the exact retry tests.

## 3. Core ownership changes

- `closeStarted()` no longer uses `map[Component]` or interface comparison.
  Cleanup failures are tracked by index into the started-component snapshot.
- Ownership is rebuilt from the same snapshot in original order, keeping retained
  components and components whose `Stop()` failed.
- `Stop()` success removes ownership; `Stop()` failure keeps ownership and the
  error is joined with other failures.
- Repeated `Core.Stop()` retries only remaining owned components.

## 4. Non-comparable component test results

- Added `uncomparableComponent` whose dynamic value contains a slice and is
  therefore non-comparable.
- Added B1-B4 tests in `internal/core/core_retention_test.go` covering rollback
  cleanup failure, multiple components, cleanup order, retryable cleanup, and
  state-publication failure.
- No panic occurred; all tests pass.

## 5. vpnComponent partial cleanup retry test results

- `vpnComponent.Stop()` now records `policyRemoved` and `xrayStopped` and skips
  sub-operations that already succeeded.
- Added C1-C4 tests in `cmd/vpnmand/startup_component_test.go` covering policy
  success/Xray failure, policy failure/Xray success, both failing, and repeated
  success.
- Verified call counts and absence of side effects on repeated `Stop()`.

## 6. errors.Join and CodeOf test results

- Fixed the ineffective `errors.Is` assertion in
  `TestVPNComponentCaptureFailureXrayStopErrorJoined`.
- Added `TestCodeOfJoined`, `TestCodeOfJoinedLaterMember`,
  `TestCodeOfNestedJoined`, `TestCodeOfJoinedNoCode`, and `TestCodeOfNilAndPlain`
  to `internal/vmerrors/vmerrors_test.go`.
- `CodeOf` traverses joined and nested joined errors and returns the first
  available VM code.

## 7. Documentation and Roadmap changes

- Corrected commit references in
  `analysis/214-phase6-task207-r2-cleanup-ownership-correction.md`.
- Updated scenario 311 in `analysis/23-test-plan.md` to name the exact retry
  tests.
- Created this report.

## 8. Exact test commands and results

Windows:
- `go test -count=1 -timeout 300s ./internal/...` — PASS.
- `go vet ./...` — exit 0.
- `gofmt -l .` — no files.
- `git diff --check` — OK.
- `go build ./...` — exit 0.

WSL2 Ubuntu 24.04:
- `go test -count=1 -timeout 300s ./internal/core/` — PASS.
- `go test -count=1 -timeout 300s ./internal/vmerrors/` — PASS.
- `go test -count=1 -timeout 300s ./internal/policy/` — PASS.
- `go test -count=1 -timeout 300s ./internal/xray/` — PASS.
- `go test -count=1 -timeout 300s ./cmd/vpnmand/` — 3 environment-dependent
  failures only:
  `TestRuntimeSnapshotDoesNotTouchSettings`,
  `TestRestartRecomputesState`,
  `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown`.
- `go test -race -count=1 -timeout 300s ./internal/core/ ./internal/vmerrors/ ./internal/policy/ ./internal/xray/` — PASS.
- `go test -race -count=1 -timeout 300s ./cmd/vpnmand/` — same 3
  environment-dependent failures only.
- `go test -count=1 -timeout 300s ./...` — PASS except the same 3 cmd failures.
- `go vet ./...` — exit 0.
- `gofmt -l .` — no files.
- `git diff --check` — OK.
- `go build ./...` — exit 0.

Environment limitations: WSL2 lacks `br-lan`, `br_netfilter` and root access
required by the policy preflight; these failures occur on the baseline too and
are not regressions.

## 9. ARM64 artifact and SHA-256

- Command: `tools/build-test.sh /tmp/vpn-verify-repo/build/test` with
  `GOOS=linux GOARCH=arm64` and pinned Xray v26.11.9
  (`XRAY_BIN` = SDK pinned binary, SHA-256
  `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`).
- Result: SUCCESS.
- Binary path: `/tmp/vpn-verify-repo/build/test/root/usr/sbin/vpnmand`.
- SHA-256: `4af63b77ba2c411045c68a2849000d0133a16c226bf58e4a8c851342ce21c935`.
- Toolchain: Go 1.27.4 linux/amd64; OpenWrt SDK 25.12.6 mediatek filogic,
  `aarch64_cortex-a53`, GCC 14.3.0 musl; CGO disabled.
- Xray version: v26.11.9, SHA-256
  `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`.

## 10. Independent review result

A read-only independent subagent review was not available in this environment.
Only the main-agent audit was performed; its findings were verified against the
tests and diff. No independent review is claimed.

## 11. Implementation and report commit SHAs

- Implementation commit: `c10431267d78d0c6a21aea45c0b38d8ce40eee01`.
- This report commit: recorded in the final response after commit.

## 12. Remote work verification and main unchanged

- `work` pushed normally to `origin/work`.
- `main` / `origin/main` remain `4ce3471c5468049f7b92ef388629e0520783b4af`.
- No merge into `main` was performed.

## 13. Confirmation that no router operations were performed

No router operations, package installation, service restart, reboot, UCI,
firewall, nftables, routing, DNS, or Flow Offload changes were performed.

## 14. Remaining limitations

- M-04 and M-05 remain outside this task.
- Phase 6 is not complete and the Pre-deployment Safety Gate is not passed.
- Target/router verification remains unauthorized and unperformed.
- Three `cmd/vpnmand` tests remain environment-dependent failures on WSL2.
