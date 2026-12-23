# Task 198 — Policy Manager Capability Parsing and Bounded Rollback History

**Date:** 2026-12-23
**Branch:** `work` (starting HEAD `115bfa0d95b9db4ab2e753f22b864c8b4e802c96`; `main` remained `4ce3471c5468049f7b92ef388629e0520783b4af`).
**Protected untracked files preserved:** `.wsl_tmp_config`, `task77-documentation-corrections.patch`.
**Status:** both Task 197 audit Major findings fixed and verified in host/WSL tests. AX3000T target verification and production Xray integration remain NOT TESTED/BLOCKED. Full Phase 6 is not complete or accepted.

## 1. Scope

Corrected only the two audit findings in `internal/policy`: fail-closed parsing of recognized Flow Offload UCI directives and bounded retention of successfully applied generations. Public API, packet precedence, nftables ownership identity, Rollback identity validation, emergency behavior, Xray integration, `cmd/vpnmand` stub usage, DNS, IPv6, packaging and router configuration were not changed.

## 2. Flow Offload UCI parsing correction

Changed `internal/policy/exec.go`:

- `FlowOffloadConfig` now examines every line whose first token is `option` and second token is exactly `flow_offloading` or `flow_offloading_hw` before deciding whether a value exists. A recognized directive with no value is no longer skipped as if absent.
- A local helper extracts the single value without introducing a general UCI parser or dependency. It accepts an unquoted or quoted value and an optional trailing comment, and rejects missing values, unterminated quotes and extra trailing data.
- The extracted value must pass the existing explicit boolean parser (`1/on/true/yes/enabled` or `0/off/false/no/disabled`, case-insensitive). Empty or unsupported values are errors.
- Missing, empty, malformed or unsupported values return an error from `OSProbe.FlowOffloadConfig`. The error propagates through `HostProbe` into `Backend.capabilityIssues`; preflight and post-install verification fail closed with `VM_ERR_CAPABILITY` before route/rule/nft mutation or `ACTIVE` publication.
- Valid enabled and disabled values for both software and hardware directives remain supported. Unrelated UCI directives, including malformed unrelated options, are ignored. A genuinely absent `/etc/config/firewall` still means no Flow Offload configuration; permission and I/O errors remain errors.

## 3. Bounded applied-generation history

Changed `internal/policy/backend.go`:

- Added explicit `maxAppliedHistory = 2`. The proven-applied map now retains only the current successfully applied generation and the immediately previous successfully applied generation.
- `recordApplied` replaces the map on each successful, verified Apply. If the same current generation is re-applied successfully, its record is replaced while the one previous generation is kept. Failed Apply and staged-only generations are never entered.
- `maxRememberedPlans = 32` continues to bound `knownPlans`. `rememberPlan` now also protects plans referenced by the bounded applied history, so staging many newer plans cannot evict the retained previous generation needed for Rollback. History-expired plans are no longer protected by history and age out through the existing bounded plan cache.
- Rollback identity and generation checks from Task 197 are unchanged: staged-only, unknown, modified, substituted and inconsistent records are rejected; the target must be in the bounded proven-applied history with matching plan and `Applied` record and must not be newer than the current applied generation. An expired generation is rejected before any kernel mutation (with `VM_ERR_INVALID_STATE` while its plan is still in the bounded plan cache; an evicted plan is rejected earlier by plan identity validation).
- Rollback to the current generation remains idempotent and mutates nothing. Rollback to the retained immediately previous generation restores and verifies it. Rollback to an expired older generation is rejected without mutating nftables or ip state.
- Failure/emergency behavior and ownership protections are unchanged. `Remove` clears the bounded history on both the resource-removal path and the clean no-resource path.
- No persistent journal, Transaction Manager, daemon, timer, background cleanup or new public API was added.

## 4. Regression tests

Changed `internal/policy/exec_test.go`:

- Missing value for both `flow_offloading` and `flow_offloading_hw`.
- Empty single-quoted and double-quoted values for both directives.
- Malformed/unsupported values for both directives, including unsupported text, embedded spaces, unterminated quotes, extra trailing tokens, a comment without a value, and a quote immediately followed by non-space data.
- Valid enabled and disabled boolean spellings for both directives, quoted/unquoted and with trailing comments; verifies software and hardware results separately.
- Unrelated directives and malformed unrelated options remain ignored.
- Existing permission-denied and unexpected I/O probe-error tests remain and pass.

Changed `internal/policy/backend_test.go`:

- Added Flow Offload malformed-UCI cases to preflight refusal and Stage-to-Apply capability revalidation tests; asserts `VM_ERR_CAPABILITY` and no kernel mutation.
- Added `TestBoundedAppliedGenerationHistory`: forty sequential successful Apply operations; checks history never exceeds `maxAppliedHistory` and ends with the current and immediately previous generations only; checks `knownPlans` remains within `maxRememberedPlans`; checks current-generation Rollback is valid and mutation-free; checks rollback to expired generation is rejected with `VM_ERR_INVALID_STATE` and no mutating nft/ip command; checks rollback to the retained previous generation succeeds and verifies readback; checks `Remove` clears history and later Rollback is rejected without mutation.
- Existing staged-only, unknown, modified plan, substituted `Applied`, mismatched generation, modified generation metadata, valid rollback, emergency and ownership tests remain intact and pass.

## 5. Verification

| Check | Environment | Result |
|---|---|---|
| `go test -count=1 ./internal/policy` | Windows Go 1.27.4 windows/amd64 | PASS (0.963s) |
| `go vet ./...` | Windows Go 1.27.4 | PASS |
| `gofmt -l internal/policy` | Windows | no output (PASS) |
| `git diff --check` | Windows Git Bash | PASS |
| `go test -count=1 ./...` | WSL2 Ubuntu 24.04, Go 1.27.4 linux/amd64 | PASS (all packages) |
| `go test -race -count=1 ./internal/policy` | WSL2 Ubuntu 24.04, Go 1.27.4 | PASS (2.065s) |
| `go vet ./...` | WSL2 Ubuntu 24.04, Go 1.27.4 | PASS |
| `go test -count=1 -v -run TestNamespaceTPROXY ./internal/policy` | WSL2 kernel `6.18.58.1-microsoft-standard-WSL2`, `unshare -rnm`, isolated client/router/upstream netns, nftables 1.0.9 wrapper | PASS: `TestNamespaceTPROXYPacketPath` (6.71s), `TestNamespaceTPROXYListenerGatingStalePartialFailureAndRollback` (1.55s), `TestNamespaceTPROXYForeignAndFW4Refusal` (0.72s); package 8.992s. |

Windows full-suite `cmd/vpnmand` kernel-flock limitation and unavailable Windows cgo for `-race` are unchanged environment limitations from Task 196; full-suite and race evidence are from WSL2 Linux.

## 6. Router, Xray and remaining limitations

- No AX3000T access, router configuration/runtime change, service restart, firewall/network/conntrack/sysctl/Flow Offload/UCI change, package operation or router packet-path test was performed. `TV-01`–`TV-05` remain NOT TESTED and no target PASS is inferred.
- Production Xray transparent-listener/readiness integration remains BLOCKED: `internal/xray` has no approved listener/readiness contract, `cmd/vpnmand` still uses `policy.NewStub()`, and the backend requires an injected `ListenerChecker`. The smallest owner decision remains approval of an Xray Manager-owned transparent listener/readiness contract.
- Applied-generation and plan records are in-memory; no persistent journal or restart recovery exists (Transaction Manager scope). History is intentionally bounded to two successful generations, so Rollback cannot target older expired generations.
- Full Phase 6 classifier/`Decide`, profiles/routing model, Transaction Manager P0–P8, exact conntrack termination, DNS integration, UI, geodata, selection implementation and packaging remain outside this slice and NOT TESTED.

## 7. Documentation updated

- `analysis/00-README.md` — Task 198 corrective status note.
- `ROADMAP.md` — Task 198 corrective status note.
- `analysis/11-stage2-component-contracts.md` — Task 198 implementation-status note.
- `analysis/17-requirements-matrix.md` — Task 198 partial implementation note; full requirements remain active.
- `analysis/23-test-plan.md` — Task 198 partial backend coverage note; target scenarios remain NOT TESTED.
- `analysis/204-phase6-task198-policy-manager-capability-parsing-and-bounded-history.md` — this report.

No decision register entry was added or changed; D-47, D-48 and D-53 were not reopened. `main` was not modified; protected untracked files remain untouched.
