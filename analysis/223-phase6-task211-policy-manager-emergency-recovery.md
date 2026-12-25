# Task 211 — Complete M-04 Policy Manager Emergency Recovery

Date: 2026-12-25. Branch: `work`. Scope: M-04 only. M-05 remains open.

## 1. Implementation summary

Task 208 provided the initial recovery path, but its fail-closed guards were insufficient. Task 211 adds those guards without changing normal `Coordinator.Remove()` semantics.

Changed code:

- `internal/policy/coordinator.go`: `recoverResidual` now refuses before `Backend.Remove()` when:
  - an active policy is present in this coordinator instance;
  - the persisted VPN intent resolver is nil;
  - reading persisted VPN intent returns an error;
  - persisted VPN intent is enabled.
- `internal/ubus/registry.go`: `vpnmanager.policy.remove` is now `AccessAdmin`.
- `luci/acl.d/luci-app-vpnmanager.json`: `vpnmanager.policy.remove` is granted only to the admin ACL group.

Changed tests:

- `internal/policy/task211_test.go`: refusal and retry tests with backend call-count assertions.
- `internal/ubus/registry_test.go`: access split and admin-only method expectations updated.

## 2. Recovery behavior

- Nil resolver: error, zero backend removal calls.
- Resolver error: error, zero backend removal calls.
- Intent enabled: refusal, zero backend removal calls.
- Active policy: refusal, zero backend removal calls.
- Disabled intent with owned residual state: delegates to ownership-checked `Backend.Remove()`.
- Backend failure: process-local state is retained for retry.
- Successful retry clears process-local state only after backend removal succeeds.
- Recovery does not create DIRECT fallback or alter protective policy.

## 3. Authorization

- `vpnmanager.policy.status` remains read-only and `AccessRead`.
- `vpnmanager.policy.remove` is `AccessAdmin`.
- Read and control ACL groups do not receive `remove`.
- The daemon-side `SessionAuthorizer` continues to enforce SID-only authorization.

## 4. Verification

- `go test ./internal/policy/`: PASS
- `go test ./internal/ubus/ ./internal/api/`: PASS
- `go vet ./...`: to be recorded with the full verification run
- `gofmt -l .`: to be recorded with the full verification run
- `git diff --check`: to be recorded with the full verification run

## 5. Limitations

- M-05 remains open.
- Phase 6 remains incomplete.
- Target hardware verification was not performed.
- Independent audit and owner acceptance are still required.