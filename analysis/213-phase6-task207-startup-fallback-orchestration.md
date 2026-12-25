# Phase 6 Task 207-R — Startup Fallback Orchestration Remediation

## 1. Goal and final result

Task 207-R remediates the independent Task 207 audit findings M-01, M-02,
M-03, m-01 and m-02 without changing approved product decisions or expanding
into unrelated Phase 6 work. The Core retention contract now distinguishes
component-start rollback from final state-publication rollback, the composite
`vpnComponent` lifecycle is tested, the `ProcessRunning=true` transition to
Capture is restored, and Xray stop failures are joined with the original error.

No router operation, target test, package installation or merge into `main`
was performed. M-04 and M-05 remain unresolved.

## 2. Starting branch and commit

- Branch: `work`
- Starting HEAD: `d1246e7aadf63442eefc3491d64aad127e1dc2ad` (audited Task 207)
- Task 206 base: `68f448f8bc77f557e56f4869efbf88d95f5aadc8`
- `main`: `4ce3471c5468049f7b92ef388629e0520783b4af`
- Implementation commit: `2561905a60909a1f900ed173dfe96dd68c2b9ac8`
- Report publication commit: recorded in the final response after this commit.

## 3. Task 207 and Task 207-R commits

- `226ba52` — "Task207: correct Phase 6 startup fallback orchestration"
- `13a2b96` — Task 207 report publication
- `2561905` — "Task207-R: remediate startup orchestration audit findings"
- report commit — this document

## 4. Root cause and corrections

M-01: `closeStarted()` used one `retainRetained` policy for both component
startup failure and Core state publication failure. A retained component could
therefore keep an active Capture after state publication failed. Corrected by
distinguishing the two rollback paths: component-start rollback retains
protected fallback; final state-publication rollback stops every started
component, including retained ones.

M-02: Core retention and composite lifecycle lacked tests; the
`ProcessRunning=true` coverage had been removed. Corrected by adding
`internal/core/core_retention_test.go`, `cmd/vpnmand/startup_component_test.go`
and `internal/policy/coordinator_processrunning_test.go`.

M-03: Component lifecycle contract, test plan and Roadmap were not updated.
Corrected by updating `analysis/11-stage2-component-contracts.md`,
`analysis/23-test-plan.md` and `ROADMAP.md`.

m-01: Xray `Stop` error after Capture apply failure was discarded. Corrected
by joining the original apply error with `xray.Component.Stop` error using
`errors.Join`.

m-02: The Task 207 report did not identify the final published commit. This
Task 207-R report records the actual implementation and report SHAs.

## 5. Final Core retention contract

- Component-start rollback (`retainRetained=true`): retained components are
  skipped during rollback and remain tracked for later normal shutdown.
- Final state-publication rollback (`retainRetained=false`): every started
  component, including retained ones, is stopped.
- Normal `Core.Stop()` stops all tracked components, including retained ones.
- Repeated `Stop()` is idempotent.
- Cancellation during startup is treated as a component failure and rolled back.
- A failed Core startup never reports success and never leaves an unowned
  network policy or Xray process.

## 6. Final vpnComponent lifecycle and failure behavior

Approved startup order is preserved:

intent=enabled
  -> apply and verify fallback
  -> start Xray
  -> wait for fresh readiness
  -> apply and verify Capture
  -> startup complete

- Xray start or readiness failure preserves the verified fallback, does not
  apply Capture, and does not start Xray through an alternate path.
- Capture apply failure preserves the fallback, stops the owned Xray process,
  joins the original and stop errors, and does not report success.
- Xray stop failure is not discarded and is exposed through the returned error.
- Normal shutdown removes owned policy first, then stops Xray.
- Shutdown after retained fallback removes owned policy and stops Xray.
- Diagnostic mode with disabled intent does not activate interception.

## 7. Changed files

Task 207-R implementation and tests:
- `internal/core/core.go`
- `internal/core/core_retention_test.go`
- `cmd/vpnmand/startup_component.go`
- `cmd/vpnmand/startup_component_test.go`
- `internal/policy/backend.go`
- `internal/policy/fake_test.go`
- `internal/policy/coordinator_processrunning_test.go`

Documentation:
- `analysis/11-stage2-component-contracts.md`
- `analysis/23-test-plan.md`
- `ROADMAP.md`
- `analysis/213-phase6-task207-startup-fallback-orchestration.md`

## 8. Verification

Commands and results:

- `go test -count=1 -timeout 300s ./internal/core/` — PASS (Windows host and WSL2).
- `go test -count=1 -timeout 300s ./internal/policy/` — PASS (Windows host and WSL2).
- `go test -count=1 -timeout 300s ./internal/xray/` — PASS (WSL2).
- `go test -count=1 -timeout 300s ./cmd/vpnmand/` — 3 environment-dependent
  failures on both Task 207-R and the Task 207 baseline:
  `TestRuntimeSnapshotDoesNotTouchSettings`,
  `TestRestartRecomputesState`,
  `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown`.
- `go test -race -count=1 -timeout 300s ./internal/core/ ./internal/policy/ ./internal/xray/` — PASS (WSL2).
- `go vet ./...` — exit 0.
- `gofmt -l .` — no files.
- `git diff --check` — OK.
- `go build ./...` — exit 0.
- ARM64 cross-build via `tools/build-test.sh` with `GOOS=linux GOARCH=arm64` and pinned Xray v26.11.9 — SUCCESS. Artifact:
  `/tmp/vpn-verify/build/test/root/usr/sbin/vpnmand`, SHA-256
  `44ba5f73d2fede3edd4c883484d21f280df17fec2819d875647d7914fd199eee`.
  Xray binary SHA-256: `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`.

Environment note: the three cmd failures are attributed to missing `br-lan`,
br_netfilter and nft/ip capabilities on the WSL host. They reproduce on the
unchanged Task 207 baseline and are not a regression.

## 9. Independent review

A read-only independent review was not performed because subagent execution
was not available in this session. The main-agent audit covered Core rollback
retention, fallback ownership across diagnostic mode, later shutdown cleanup
and management-plane preservation.

## 10. Git state

- Implementation commit: `2561905a60909a1f900ed173dfe96dd68c2b9ac8`
- `origin/work` updated to the implementation commit.
- `main` unchanged at `4ce3471c5468049f7b92ef388629e0520783b4af`.
- Working tree retains pre-existing untracked `.wsl_tmp_config` and
  `task77-documentation-corrections.patch`.

## 11. Remaining blockers

M-04 (Policy emergency cleanup/recovery API and observability) and M-05
(targeted conntrack termination) remain unresolved and continue to block the
overall Pre-deployment Safety Gate.

## 12. Explicit statement

Task 207-R host/offline completion does not mean Phase 6 acceptance, target
verification, installation authorization or merge permission. Phase 6 is not
complete.
EOF
echo done
## Task 207-R2 addendum

Task 207-R2 corrected Core cleanup ownership. Core now retains a component
until its `Stop()` succeeds, including after startup rollback and final
state-publication rollback. Failed cleanup is joined with the original error
and remains retryable through `Core.Stop()`. `internal/vmerrors.CodeOf` now
traverses joined errors. The stale `main.go` registration comment was
corrected. M-04 and M-05 remain unresolved.
