# Task 211 — Complete M-04 Policy Manager Emergency Recovery

Date: 2026-12-25. Branch: `work`. Scope: M-04 only. M-05 remains OPEN.

## 1. Initial and final commits

- Initial commit: `7889f3efa76e0dae6970f18a2c731f4e4d1a6936`
- Final commit: recorded after publication.

## 2. Files changed in this correction

- `internal/policy/task211_test.go`: added recovery state-matrix tests.
- `internal/ubus/acl_consistency_test.go`: added ACL consistency test.
- `analysis/17-requirements-matrix.md`: updated REQ-236 traceability.
- `analysis/23-test-plan.md`: added scenarios 313–321.
- `analysis/223-phase6-task211-policy-manager-emergency-recovery.md`: this report.
- `ROADMAP.md`: corrected Task211 status.

Code behavior was not changed in this correction. The Task211 implementation remains:

- `internal/policy/coordinator.go`
- `internal/ubus/registry.go`
- `luci/acl.d/luci-app-vpnmanager.json`

## 3. M-01 revalidation

Conclusion: the audit finding is not substantiated under the normative recovery contract.

Evidence:

1. Persisted VPN intent is authoritative for startup. `Coordinator.Start` returns without applying interception when intent is disabled or unreadable.
2. `Coordinator.Recover` refuses before `Backend.Remove` when:
   - `c.Applied()` is true for the current coordinator instance;
   - `intentEnabled` is nil;
   - reading intent returns an error;
   - intent is enabled.
3. `Backend.Remove` does not rely only on `c.Applied()`. It inspects the actual kernel state and refuses ambiguous or foreign state:
   - an owned table without a valid ownership marker is refused;
   - a foreign mark or foreign routing-table conflict is refused;
   - exact project ip rule/route without an owned table is refused when no applied or emergency record exists;
   - missing owned table with no exact project resources is a safe no-op.
4. After a daemon restart, a fresh coordinator has `applied == false`, but an owned residual table still has its ownership marker. `Backend.Remove` permits cleanup only in that owned case. Routing remnants are cleaned only when ownership is established by the owned table or by an applied/emergency record from the same backend instance.
5. Unknown or unreadable kernel state fails before mutation. `Backend.Remove` returns errors from nft/ip inspection before any delete command.

Therefore, losing process-local `applied` state does not cause unsafe cleanup. The backend's ownership checks remain authoritative, and ambiguous state remains fail-closed.

## 4. Recovery state model

- Intent unavailable or invalid: recovery is refused.
- Intent enabled: recovery is refused.
- Intent disabled with active policy in the current coordinator: recovery is refused.
- Owned residual state after restart: safe to remove through ownership-checked `Backend.Remove`.
- State that cannot be classified: refused.
- Backend removal failure: retryable; process-local state is not cleared.
- Successful retry: clears process-local state only after backend success.

## 5. Tests

Policy tests:

- `TestTask211RecoveryRefusesWithoutBackendSideEffects`: nil resolver, resolver error, enabled intent, active policy.
- `TestTask211RecoveryRetriesAfterFailure`: backend failure and successful retry.
- `TestTask211RecoveryStateMatrix`: owned residual removal after restart, ambiguous residual refusal, foreign-owned table refusal.

Ubus tests:

- `TestACLConsistencyForPolicyRemove`: registry access level, ACL group grants, status access and absence of conflicting grants.

Requirements and test-plan traceability:

- REQ-236 acceptance criterion updated.
- Scenarios 313–321 added to `analysis/23-test-plan.md`.

## 6. Verification

Commands and results:

- `go test ./internal/policy/`: PASS
- `go test ./internal/ubus/`: PASS
- `go test ./internal/api/`: PASS
- `go vet ./...`: PASS
- `gofmt -l .`: clean
- `git diff --check`: clean
- `go test ./...`: PASS except four known environment-dependent `cmd/vpnmand` failures:
  - `TestFirstStartPublishesSettings`
  - `TestRuntimeSnapshotDoesNotTouchSettings`
  - `TestRestartRecomputesState`
  - `TestTask204EmptyUbusWithDisabledIntentPreservesDiagnosticStartup`
  These failures are unrelated to the changed code and are recorded as known environmental limitations.
- `GOOS=linux GOARCH=arm64 go build -o /tmp/vpnmand-task211-correction-arm64 ./cmd/vpnmand`: PASS
- Race tests: not run; CGO compiler is unavailable in this environment.

## 7. Remaining findings

- M-05 remains OPEN.
- Phase 6 remains incomplete.
- Target-hardware verification was not performed.
- No independent audit acceptance is claimed.