# Task 208 — Policy Manager Emergency Recovery and Observability

Date: 2026-12-25.
Branch: work. Scope: M-04 only; M-05 and unrelated Phase 6 features are not implemented.

## 1. Objective and scope

Resolve Phase 6 Major finding M-04 by implementing a complete, safe, observable and retryable recovery path for Policy Manager emergency and residual kernel state. The change is limited to Policy Manager recovery, status/observability and directly affected API/ACL contracts.

## 2. Git state

- Initial local work HEAD before sync: 2207dd77b3b0883cc0f6b920926770a7e8844923 (origin/work).
- origin/main: 4ce3471c5468049f7b92ef388629e0520783b4af (unchanged).
- Local work was clean except preserved untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch`; it was fast-forwarded to origin/work.
- Final HEAD after implementation and push: 9e6311a15fe10cc1711640b3acc1bb34cd4a59ce (work and origin/work).

## 3. Root cause

`Coordinator.Remove()` returns nil without consulting the backend when `c.applied == false`. After a failed initial Apply or daemon restart, residual owned kernel state cannot be recovered through the normal lifecycle path, even though `Backend.Remove()` already performs ownership-safe removal and `Backend.Status()` can detect owned residual state without process-local state. Process-local emergency state alone is not sufficient after restart.

## 4. Chosen recovery mechanism

Recovery is exposed as an explicit administrative operation, `vpnmanager.policy.remove`, instead of changing the automatic `Coordinator.Remove()` safeguard. `Coordinator.Remove()` remains a no-op when `c.applied == false`, preserving Core/Task207 lifecycle and protection behavior. `Coordinator.Recover()` (plus aliases) delegates to `Backend.Remove()`, which performs ownership checks, and only then clears process-local `applied`, `mode`, engine-down and fail-closed state. This makes recovery observable, retryable and safe: foreign or ambiguous resources are refused by the backend, no DIRECT fallback is created, and no automatic background retry loop is introduced.

## 5. Implementation summary

Changed files:

- `internal/policy/coordinator.go`: added `Status`, `Recover`, `RecoverPolicy`, `RecoverResidual`, `RemoveResidual`, `CleanupResidual` and internal `recoverResidual`.
- `internal/api/api.go`: added `PolicyStatusProvider` interface, `Service.policy` field and `SetPolicy`.
- `internal/api/features.go`: added `vpnmanager.policy` dispatch for `status` and `remove`, `policyStatusMap`, `policyStatusResult`, and Policy Manager status in `vpnmanager.status`.
- `cmd/vpnmand/main.go`: registered the coordinator as `svc.SetPolicy(policyCoord)`.
- `internal/ubus/registry.go`: added `vpnmanager.policy.remove` (control access).
- `internal/ubus/registry_test.go`, `internal/ubus/sessionauth_test.go`: updated method counts.
- `analysis/12-stage2-ubus-api.md`: documented `remove`.
- `ROADMAP.md`: recorded Task 208 status.
- `analysis/217-phase6-task208-policy-manager-emergency-recovery.md`: this report.

## 6. API and ACL

- `vpnmanager.policy.status` remains read-only.
- `vpnmanager.policy.remove` is a control-level mutating recovery operation.
- Read-only callers cannot invoke `remove`.
- Status returns observed facts: table presence/ownership, generation, expected generation, rules, mismatch, mode, reason, listener readiness, emergency and details.
- Status performs no kernel mutation.

## 7. Tests and verification

Windows / Freebuff:
- `gofmt -l .`: no output.
- `go vet ./...`: passed.
- `go build ./...`: passed.
- `git diff --check`: passed.
- Focused `go test -count=1 -timeout 300s ./internal/policy/ ./internal/api/ ./internal/ubus/`: passed.

WSL2 Ubuntu 24.04:
- Focused `go test -count=1 -timeout 300s ./internal/policy/ ./internal/api/ ./internal/ubus/`: passed.
- Full `go test -count=1 -timeout 300s ./...`: PASS WITH 3 KNOWN BASELINE-REPRODUCED ENVIRONMENT-DEPENDENT FAILURES:
  - `TestRuntimeSnapshotDoesNotTouchSettings`
  - `TestRestartRecomputesState`
  - `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown`
- No new failures observed.
- ARM64 cross-build: `GOOS=linux GOARCH=arm64 go build -o /tmp/vpnmand-arm64 ./cmd/vpnmand` succeeded.
  - SHA-256: 30e5352fd81fd235198bace5d8a2e6a659271282d6c402f9913b479e9e737a00
  - Artifact: ELF 64-bit LSB executable, ARM aarch64.

## 8. Residual risks

- Target hardware verification was not performed; no router operation occurred.
- M-05 remains unresolved and continues to block the Pre-deployment Safety Gate.
- Phase 6 is not complete and work is not merged into main.

## 9. Confirmation

No router access, package installation, service restart, reboot, UCI, firewall, routing, DNS, Flow Offload change, conntrack flush, target traffic or household device use occurred. No merge into main was performed.
EOF
echo done