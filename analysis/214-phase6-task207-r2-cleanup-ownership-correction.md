# Phase 6 Task 207-R2 — Cleanup Ownership Correction

## 1. Original finding and root cause

Task 207-R could discard references to started components before their `Stop()`
operations succeeded. A failed cleanup during startup rollback or final
state-publication rollback could leave a component active while Core no longer
tracked it, so later `Core.Stop()` could not retry it.

## 2. Previous and corrected Core ownership behavior

Previously, `closeStarted()` copied the started list, cleared or replaced
`c.started`, and only then called `Stop()`. Failed components were therefore
removed from ownership.

Corrected behavior: `closeStarted()` now calls `Stop()` first and removes a
component from `c.started` only after `Stop()` succeeds. Failed components
remain owned and retryable.

## 3. Lifecycle matrix

- Successful component `Stop`: component removed from ownership.
- Failed component `Stop`: component remains owned; error returned.
- Startup rollback after a later component fails: eligible fallback retained;
  non-retained components stopped; failed cleanup retained.
- Final state-publication failure: all components, including retained ones, are
  stopped; failed cleanup remains owned.
- Normal `Core.Stop`: all owned components stopped in reverse order.
- Repeated `Core.Stop`: successful cleanup is not repeated; failed cleanup is
  retried.
- Cancellation: ownership is preserved; a fresh context can retry.
- Multiple failures: all failures are joined and only successful components are
  removed.

## 4. Partial vpnComponent cleanup

`vpnComponent.Stop()` removes policy first and then stops Xray. If policy
removal succeeds but Xray stop fails, the next `Stop()` does not repeat
policy removal because the coordinator is no longer applied. If policy removal
fails, it is retried. Failures are joined.

## 5. Error propagation and retry semantics

Startup and final state-publication errors are joined with cleanup errors using
`errors.Join`. `internal/vmerrors.CodeOf` now traverses joined errors. A failed
cleanup remains observable through the returned error and through ownership.

## 6. Composite vpnComponent behavior

Fallback retention and ordering are unchanged. Xray stop failures remain joined
with the original error. Partial cleanup remains safe and retryable.

## 7. Tests and verification

Added focused Core ownership tests in `internal/core/core_retention_test.go`.
Existing vpnComponent cleanup tests remain valid.

Commands and results:
- `go test -count=1 -timeout 300s ./internal/core/` — PASS (Windows and WSL2).
- `go test -count=1 -timeout 300s ./internal/policy/` — PASS (Windows and WSL2).
- `go test -count=1 -timeout 300s ./internal/xray/` — PASS (WSL2).
- `go test -count=1 -timeout 300s ./cmd/vpnmand/` — 3 environment-dependent failures on
  both the Task 207-R2 HEAD and the Task 207-R baseline; not a regression.
- `go test -race -count=1 -timeout 300s ./internal/core/ ./internal/policy/ ./internal/xray/ ./cmd/vpnmand/` —
  Core, policy and xray PASS; cmd has the same 3 environment-dependent failures.
- `go test -count=1 -timeout 300s ./...` — PASS except the same 3 cmd failures.
- `go vet ./...` — exit 0.
- `gofmt -l .` — no files.
- `git diff --check` — OK.
- `go build ./...` — exit 0.
- ARM64 cross-build via `tools/build-test.sh` (`GOOS=linux GOARCH=arm64`,
  pinned Xray v26.11.9) — SUCCESS.

ARM64 artifact:
- `/tmp/vpn-verify/build/test/root/usr/sbin/vpnmand`, SHA-256
  `a88d91d967e9d335054fa6c53da9dfe15a32c23bfd7461958ee9d1b9bf187e5f`.
- Xray binary SHA-256: `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`.

## 8. Documentation changes

Updated `analysis/11-stage2-component-contracts.md`,
`analysis/20-state-machines.md`, `analysis/23-test-plan.md`, `ROADMAP.md`,
`analysis/213-phase6-task207-startup-fallback-orchestration.md`, and this report.

## 9. Independent review

A read-only subagent review was not performed because subagent execution was
not available. A main-agent audit was performed and documented.

## 10. Commit references

- Implementation commit: `58554e9d4189e400b839af7143f2c240e39aedb9`
  ("Task207-R2: preserve component ownership after failed cleanup").
- Formatting-only commit: `4ae72a10ee0568f54c8011bea0c386c2fd9e88b5`
  ("Task207-R2: gofmt cleanup").
- Report commit: `00f964992ffddb319b3a68872b37edfeb06b5392`
  ("Task207-R2: add cleanup ownership correction report").

## 11. Explicit statements

No router operations were performed. M-04 and M-05 remain unresolved. Task
207-R2 does not complete Phase 6 or the Pre-deployment Safety Gate and does
not authorize installation.
EOF
echo done