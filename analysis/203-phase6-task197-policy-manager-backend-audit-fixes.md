# Task 197 — Policy Manager Backend Audit Fixes (M-01, M-02, M-03)

**Date:** 2026-12-23
**Branch:** `work` (starting HEAD `53458625e4615848ab5ecde4706bb0c0f22829f4`; `main` remained `4ce3471c5468049f7b92ef388629e0520783b4af`).
**Protected untracked files preserved:** `.wsl_tmp_config`, `task77-documentation-corrections.patch`.
**Status:** corrective implementation complete for M-01, M-02 and M-03; host tests, WSL2 race tests and WSL2 namespace tests pass. AX3000T target verification and production Xray integration remain NOT TESTED/BLOCKED as before. Full Phase 6 is not complete or accepted.

## 1. Goal and scope

Resolve the three Major findings from the independent audit of Task 196 in the existing `internal/policy` implementation without redesigning the initial IPv4 Policy Manager backend. Changes are limited to capability probe error handling, proven-generation rollback records, and post-Apply/Status critical capability revalidation. No public API, packet precedence, nftables identity/ownership model, Xray integration, DNS behavior, UCI/router configuration, packaging or IPv6 behavior was changed.

## 2. Exact resolution

### M-01 — Fail-closed capability probes

Changed `internal/policy/exec.go`:

- `OSProbe.pathExists` (and sysfs/module paths using it) now treats only `fs.ErrNotExist` as confirmed absence. Permission, I/O and other stat errors are returned as errors.
- `OSProbe.BridgeNetfilter` treats only a genuinely absent sysctl path as absent/disabled. Readable `0` and `1` are accepted; permission errors, I/O errors and malformed values (not exactly `0` or `1`) are errors.
- `OSProbe.TProxyModule` keeps loaded-module and module-file checks, but uses directory reads with explicit absence handling; unreadable module/sysfs paths and unexpected errors are returned as errors. An empty or malformed kernel release is an error, and a missing/unreadable `modules.builtin` (when neither loaded nor `.ko` files prove support) is reported as unknown rather than collapsed into "unavailable".
- `OSProbe.FlowOffloadConfig` accepts only valid UCI boolean values (`1/on/true/yes/enabled` and `0/off/false/no/disabled`). Malformed values, permission errors and I/O errors are errors; a genuinely absent `/etc/config/firewall` still means no Flow Offload configuration.
- Optional unexported path/filesystem overrides on `OSProbe` exist only for focused unit tests; zero-value `OSProbe{}` uses production paths and os functions. No parallel probe implementation or capability subsystem was added.

Refusal behavior: `Backend.capabilityIssues` reports probe errors and malformed/incompatible state; `preflight` refuses with `VM_ERR_CAPABILITY` before any kernel mutation, and `Apply` refuses before route/rule/nft installation.

### M-02 — Rollback requires a previously applied generation

Changed `internal/policy/backend.go`:

- Added the smallest in-memory lifecycle record `appliedGenerations map[generation]*appliedRecord`, populated only after a successful and verified `Apply`. Staged-only and failed generations are never entered. `Remove` clears the record. No journal, persistent state or Transaction Manager was introduced.
- `Rollback` rejects before any kernel operation when: `Applied.Generation` is zero or differs from `Plan.Generation`; the plan is unknown or modified; the generation was never successfully applied by this backend instance; the recorded plan identity differs; `Applied` table/rules/generation/timestamp no longer match the recorded successful record; the target generation is newer than the current applied generation (existing rollback contract); or the plan fields/generation metadata were altered.
- A valid rollback restores the previously verified generation, verifies actual kernel state (including critical capabilities and listener readiness) and keeps the original recorded `Applied` identity. Failure behavior is unchanged: `POLICY_EMERGENCY` is entered/retained without removing protective resources.
- Existing namespace rollback coverage was corrected to pass the actual `Applied` record returned by generation 2 `Apply` instead of a synthetic `Applied{Plan, Generation}` value, so tests use the proven record required by M-02.

### M-03 — Revalidate critical platform capabilities

Changed `internal/policy/backend.go`:

- Extracted one read-only capability validation path (`capabilityIssues`) used by preflight, post-install verification and `Status`. It checks `br-lan` existence/bridge property, `lo`, TPROXY module availability, `br_netfilter` state, and software/hardware Flow Offload configuration; errors and malformed state are treated as mismatches/refusals. `checkFw4Input` is shared by nft preflight and `Status`.
- `verifyPlanStatus` (called after the atomic nft install/readback and during rollback) now revalidates critical platform capabilities before reporting success. If Flow Offload or `br_netfilter` becomes enabled/incompatible, a probe becomes unreadable, `br-lan` disappears, or nftables flowtable/fw4 state conflicts after kernel installation, Apply does not publish `ACTIVE`; it executes the existing restore/cleanup behavior, entering emergency when safe restoration/cleanup cannot be verified. Initial failed apply removes only resources created by that attempt; if an interception table may remain, routing support is preserved.
- `Status` performs read-only capability checks in addition to kernel resource inspection and reports explicit `Mismatch` details for Flow Offload enabled, `br_netfilter` enabled, unreadable probes, changed `br-lan` state, nftables flowtable state and incompatible fw4 INPUT state. It performs no repair and no mutation. No UCI, sysctl, Flow Offload, firewall4 or networking configuration is changed.

## 3. Changed files

| File | Change |
|---|---|
| `internal/policy/exec.go` | Fail-closed probe error/parse handling for sysfs, sysctl, module tree, kernel release, Flow Offload UCI values; focused test overrides in `OSProbe`. |
| `internal/policy/exec_test.go` | New probe-state tests: absent sysctl, enabled/disabled sysctl, permission denied, I/O error, malformed sysctl, absent module path, loaded/available/built-in modules, inaccessible sysfs/module tree, missing modules.builtin, malformed osrelease, Flow Offload enabled/disabled/malformed/permission/I/O. |
| `internal/policy/backend.go` | `appliedGenerations` proven-applied record, strict `Rollback` validation, shared `capabilityIssues`/`checkFw4Input`, post-Apply capability revalidation, read-only `Status` capability mismatch detection, generation history cleanup on `Remove`. |
| `internal/policy/backend_test.go` | New rollback negative/positive tests and capability revalidation tests; probe-error preflight cases; mutation/read-only command assertions. |
| `internal/policy/fake_test.go` | Per-probe error injection fields for focused capability tests. |
| `internal/policy/namespace_linux_test.go` | Rollback calls use actual `Applied` records returned by `Apply`. |

No changes to `cmd/vpnmand`, `internal/xray`, Xray configuration/process management, UCI, firewall4, package contents, DNS behavior or Phase 7 scope.

## 4. New and retained tests

- `TestRollbackRequiresPreviouslyAppliedGeneration`: staged-only plan, unknown plan, modified plan identity, mismatched `Applied.Generation`, substituted `Applied` fields, substituted `Applied` metrics/timestamp, modified generation metadata and valid previously applied generation. Rejected rollbacks assert no mutating nft/ip commands and unchanged applied generation/kernel status.
- `TestCriticalCapabilityRevalidation`: Apply succeeds with approved capabilities; Status detects Flow Offload SW/HW enabled after Apply, `br_netfilter` enabled after Apply, unreadable Flow Offload/`br_netfilter`/`br-lan` probes, `br-lan` disappearance/bridge loss, nftables flowtable after Apply; no non-read-only commands or repair during Status; capability changes or unreadable probes between Stage and Apply refuse with `VM_ERR_CAPABILITY` and no mutation; capability changes during Apply do not publish `ACTIVE` and clean up the failed initial attempt.
- `internal/policy/exec_test.go`: all M-01 positive and negative probe tests listed in section 3.
- Retained existing successful rollback, partial Apply failure, emergency/Remove recovery, listener gating, stale plan, ownership/conflict, packet-path and namespace tests.

## 5. Verification

| Check | Environment | Result |
|---|---|---|
| `go test -count=1 ./internal/policy` | Windows Go 1.27.4 windows/amd64 | PASS |
| `go vet ./...` | Windows Go 1.27.4 | PASS |
| `gofmt -l internal/policy` | Windows | no output (PASS) |
| `git diff --check` | Windows Git Bash | PASS |
| `go test -count=1 ./...` | WSL2 Ubuntu 24.04, Go 1.27.4 linux/amd64 | PASS (all packages) |
| `go test -race -count=1 ./internal/policy` | WSL2 Ubuntu 24.04, Go 1.27.4 | PASS (1.798s) |
| `go vet ./...` | WSL2 Ubuntu 24.04, Go 1.27.4 | PASS |
| `go test -count=1 -v -run TestNamespaceTPROXY ./internal/policy` | WSL2 kernel `6.18.58.1-microsoft-standard-WSL2`, `unshare -rnm`, isolated client/router/upstream netns, nftables 1.0.9 wrapper | PASS: `TestNamespaceTPROXYPacketPath` (6.51s), `TestNamespaceTPROXYListenerGatingStalePartialFailureAndRollback` (1.67s), `TestNamespaceTPROXYForeignAndFW4Refusal` (0.85s). |

Windows full-suite `cmd/vpnmand` kernel-flock limitation and unavailable Windows cgo for `-race` are unchanged environment limitations from Task 196; race evidence is from WSL2 Linux.

## 6. Router and integration status

No AX3000T connection, configuration, runtime, firewall, conntrack, sysctl, Flow Offload, UCI or package operation was performed for Task 197. The prior Task 196 read-only preflight evidence remains historical; `TV-01`–`TV-05` remain NOT TESTED and no target PASS is inferred.

Production Xray transparent-listener/readiness integration remains BLOCKED: `internal/xray` has no approved listener/readiness contract, `cmd/vpnmand` still uses `policy.NewStub()`, and the backend continues to require an injected `ListenerChecker`. The smallest owner decision remains approval of an Xray Manager-owned transparent listener/readiness contract.

## 7. Residual limitations

- Backend lifecycle records are in-memory; no persistent journal or restart recovery is added (Transaction Manager scope). An existing owned table without a recorded applied generation still requires explicit `Remove` before Apply.
- Proven rollback generation history is bounded by the backend lifecycle memory and known-plan retention; no persistent rollback history exists.
- Full Phase 6 classifier/`Decide`, profiles/routing model, Transaction Manager P0–P8, exact conntrack termination, DNS integration, UI, geodata, selection implementation and packaging remain outside this slice and NOT TESTED.
- `Status` reports platform capability mismatch read-only; it never disables Flow Offload/`br_netfilter` or repairs fw4.

## 8. Documentation updated

- `analysis/00-README.md` — Task 197 corrective status note.
- `ROADMAP.md` — Task 197 corrective status note.
- `analysis/11-stage2-component-contracts.md` — Task 197 implementation-status note.
- `analysis/17-requirements-matrix.md` — Task 197 partial implementation note; full requirements remain active.
- `analysis/23-test-plan.md` — Task 197 partial backend coverage note; target scenarios remain NOT TESTED.
- `analysis/203-phase6-task197-policy-manager-backend-audit-fixes.md` — this report.

No decision register entry was added or changed; D-47, D-48 and D-53 were not reopened. `main` was not modified; protected untracked files remain untouched.
