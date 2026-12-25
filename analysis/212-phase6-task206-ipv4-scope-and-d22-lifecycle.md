# Task206 — IPv4 Policy Scope and D-22 Manual Stop / Startup Fallback Lifecycle

## Summary and verdict

Task206 corrects M-01, M-02 and M-03 from the Task205 gate. IPv4 capture rules are now explicitly IPv4-scoped. Manual stop applies an explicit replacement policy (`ModeDirect` for `direct_on_failure=true`, `ModeBlock` for `false`) instead of removing interception. Startup with enabled intent applies the same fallback before Xray readiness and only transitions to capture after successful Apply. M-04 and M-05 remain unresolved; Phase 6 is not complete.

## Starting commit

`3de795a4b1b8629b82c1819782166366011b1b29`

## Code commit

`a474ef9`

## Root causes

- M-01: generic `inet` capture rules lacked an explicit IPv4 protocol guard.
- M-02: `policyRuntime.Disable` called `Coordinator.Remove`, deleting interception without a replacement policy.
- M-03: `Coordinator.Start` applied capture only when Xray was already running and left no protective fallback otherwise.

## Changed production files

- `internal/policy/plan.go`: IPv4 guard in direct, prerouting and TPROXY chains; `ModeBlock` rendering and validation.
- `internal/policy/policy.go`: `ModeBlock` treated as a supported explicit mode.
- `internal/policy/backend.go`: routing/listener/IP-count handling for `ModeBlock`.
- `internal/policy/coordinator.go`: `IntentEnabled`, `Disable`, `applyMode`, fallback-aware `Start`.
- `cmd/vpnmand/main.go`: pass `IntentEnabled` to the coordinator.
- `cmd/vpnmand/policy_integration.go`: manual stop now calls `coord.Disable` before engine stop.

## Changed tests

- `internal/policy/backend_test.go`, `nft_test.go`, `task200_test.go`, `task203_test.go`: rule counts and lifecycle expectations updated for IPv4 guards and fallback.
- `cmd/vpnmand/policy_integration_test.go`: manual stop now verifies `policy.disable` ordering.

## Verification

- `go test -count=1 -timeout 300s ./internal/policy/` passed.
- `go test -race -count=1 -timeout 300s ./internal/policy/` passed.
- `go vet ./internal/policy/ ./cmd/vpnmand/` passed.
- `gofmt -l` clean.
- `git diff --check` clean.

## Remaining risks

- M-04 and M-05 remain unresolved Major findings.
- cmd/vpnmand daemon tests that require router-like capabilities (br-lan, nft access) are environment-dependent and were not claimed as passed in this WSL2 run. No router operation or target test was performed.
