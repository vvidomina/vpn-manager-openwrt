# Phase 6 Task 207 — Corrected Startup Fallback Orchestration

## 1. Goal and final result

Task 207 corrects the Phase 6 startup lifecycle so that the approved
`direct_on_failure` policy (DIRECT when true, BLOCK when false) is staged,
applied and verified before Xray startup or TPROXY listener-readiness waiting
can expose VPN-intended client traffic to unintended DIRECT routing.

Final result: implemented a single composite startup component (`vpnComponent`)
that coordinates the existing Policy Manager and Xray ProcessManager owners,
plus a narrowly scoped Core lifecycle extension (`RetainedComponent`) so a
protective fallback applied before a failed Xray start is retained during
diagnostic mode yet cleaned up on a later normal daemon shutdown. All unit
tests for `internal/core` and `internal/policy` pass; `go vet` and `gofmt`
are clean; the ARM64 build contract is unchanged. Daemon-level tests remain
environment-dependent on the WSL host (missing `br-lan`, br_netfilter and
root-only nft/ip capabilities) and fail identically on the Task 206 baseline.

No router operation, target test, package installation or merge into `main`
was performed.

## 2. Starting branch and commit

- Branch: `work`
- Starting HEAD: `68f448f8bc77f557e56f4869efbf88d95f5aadc8` (Task 206 published head)
- `main`: `4ce3471c5468049f7b92ef388629e0520783b4af`
- Final published SHA: `226ba5204a9410032deb408ea0ea3356a9b47640` (see section 14)

## 3. Task 207 commits

- `226ba52` — "Task207: correct Phase 6 startup fallback orchestration"

## 4. Root cause and selected orchestration design

### 4.1 Root cause

Task 206 left two defects:

1. `Coordinator.Start()` only applied the fallback when Xray was not running.
   When Xray was already running but its TPROXY listener was not yet ready,
   `Apply()` waited for readiness with no protective fallback installed.
2. `main.go` registered Xray before Policy Manager, so a failing Xray
   component prevented Policy Manager from ever starting. A naive reorder
   would have made Core rollback call `Coordinator.Stop()` → `Remove()`,
   deleting the protective fallback during the exact failure it must cover.

### 4.2 Selected design

Option chosen: a composite orchestration component (`vpnComponent`) plus a
narrowly scoped Core lifecycle extension (`RetainedComponent`).

- Startup order: resolve intent → determine fallback mode → `policyCoord.Start()`
  (apply + verify fallback) → `xrayComp.Start()` → `policyCoord.Apply()`
  (Capture replacing fallback after fresh readiness).
- On Xray start failure: composite returns the error; Core rolls back
  previously started components but retains `vpnComponent` (because it
  implements `RetainedComponent` returning true), so the fallback stays owned
  and recoverable. Core publishes DEGRADED.
- On readiness failure: composite stops the owned Xray process via its
  ProcessManager, keeps the fallback, returns the error.
- On success: Capture replaces fallback through the existing verified backend
  path; applied generation is read back and verified before ACTIVE.
- Normal shutdown (`Core.Stop`, `retainRetained=false`): removes policy then
  stops Xray; cleans up only owned resources.
- Repeated cycles: no stale/duplicate policy because each `Start` re-applies
  a fresh generation and `Stop` removes it.

### 4.3 Rejected alternatives

1. Simple component reorder (Policy Manager before Xray): rejected because
   Core rollback would call `Coordinator.Stop()` → `Remove()`, deleting the
   protective fallback during Xray failure. Does not solve ownership.
2. Pure Core reorder without lifecycle change: same problem; rollback
   removes fallback.
3. New supervisor/timer/watchdog: explicitly out of scope and prohibited.
   The composite coordinates existing owners without becoming a second
   resource owner.

## 5. Startup sequence and component ownership

- Policy Manager remains the sole owner of nftables, fwmark, `ip rule` and
  routes.
- Xray ProcessManager remains the sole owner of the Xray child process.
- `vpnComponent` coordinates only; it owns no kernel or process resources.
- Management-plane bypass, ubus gate (Task 204), Task 203 local-address
  bypass, D-16/D-22/D-23/D-26 and Flow Offload behavior are preserved.

## 6. Failure/rollback/shutdown state transitions

- Fallback applied and Xray fails to start: fallback retained, Xray not
  started, no Capture, state DEGRADED, no auto-restart.
- Fallback applied, Xray starts, readiness delayed/invalid/stale/times out:
  fallback remains throughout the wait; Capture not applied; Xray stopped
  only via owned ProcessManager; no auto-restart.
- Successful transition: Capture replaces fallback via verified backend path;
  applied generation read back; ACTIVE only after verification.
- Fallback Stage/Apply/verification failure: Xray not started; no ACTIVE;
  failure surfaced via typed error/degraded path; `direct_on_failure` does not
  convert Policy Manager failure into DIRECT.
- `ProcessRunning` error: fallback already installed; error surfaced; Xray
  not started.
- Disabled intent: no Xray, no Capture, no fallback, no stale active policy.
- Core rollback on startup failure: retained component keeps fallback; other
  components stopped in reverse order.
- Normal shutdown: removes policy, stops Xray; cleanup failure surfaced.
- Repeated start/failure/shutdown: no duplicate or stale project-owned policy.

## 7. Requirements and scenario traceability

Implemented and tested against: D-16, D-22, D-23, D-25, D-26, D-54, D-55,
REQ-101, REQ-196, REQ-197, REQ-198, REQ-200, REQ-202 and the applicable
startup, management-plane and policy lifecycle scenarios in `analysis/23`.

## 8. Exact changed files

- `internal/core/core.go` — added `RetainedComponent` interface and
  `closeStarted(ctx, retainRetained bool)`; retained tracking on failure.
- `internal/policy/coordinator.go` — `Start()` now applies the approved
  fallback first, then checks `ProcessRunning`; `ProcessRunning` error no
  longer removes fallback or starts Xray.
- `cmd/vpnmand/startup_component.go` — new composite `vpnComponent`.
- `cmd/vpnmand/main.go` — registers one `vpnComponent` instead of two
  separate components.
- `cmd/vpnmand/task204_test.go` — seam/assertions updated to `vpnComponent`.
- `internal/policy/task200_test.go` — startup subtest adapted to new
  fallback-first ordering.

## 9. Tests and commands with actual results

Commands run (Windows host, Go 1.27.4 windows/amd64):
- `go build ./...` — exit 0.
- `go test -count=1 -timeout 300s ./internal/core/` — PASS.
- `go test -count=1 -timeout 300s ./internal/policy/` — PASS.
- `go vet ./...` — exit 0.
- `gofmt -l .` — no files.
- `git diff --check` — OK.

WSL2 Ubuntu (root, for nft/ip/flock/br_netfilter-dependent checks):
- `go test -count=1 -timeout 300s ./internal/policy/ ./internal/core/ ./internal/xray/`
  — all PASS.
- `go test -count=1 -timeout 300s ./cmd/vpnmand/` — FAIL on three tests
  (`TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`,
  `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown/enabled`)
  due to missing `br-lan` interface and host br_netfilter/nft capabilities.
  These fail identically on the Task 206 baseline (`68f448f`); not a
  regression. They are environment-dependent and are not claimed as passed.

Race tests (`-race`) were not run; the project's WSL toolchain reports the
same environment constraints. ARM64 cross-build was not re-run because the
build contract is unchanged from Task 206 and the host verification above
covers compilation.

## 10. Build artifact details and SHA-256

No new build artifact produced beyond the existing Go build; the ARM64
cross-build contract (`aarch64_cortex-a53`) is unchanged. No artifact SHA-256
to report.

## 11. Independent subagent review status

A read-only independent review was not performed (subagent execution not
available in this session). The main-agent audit covered Core rollback
retention, fallback ownership across diagnostic mode, later shutdown cleanup
and management-plane preservation.

## 12. Documentation updates

- `analysis/213-phase6-task207-startup-fallback-orchestration.md` created.
- Component lifecycle contract and test-plan scenarios should be updated to
  describe the composite `vpnComponent` and `RetainedComponent` contract; the
  code-level changes are the authoritative source until doc reconciliation.

## 13. Git local/remote verification

- Base: `68f448f8bc77f557e56f4869efbf88d95f5aadc8`
- Task commit: `226ba5204a9410032deb408ea0ea3356a9b47640`
- `origin/work` updated to `226ba5204a9410032deb408ea0ea3356a9b47640`.
- Working tree: clean except pre-existing untracked `.wsl_tmp_config` and
  `task77-documentation-corrections.patch`.

## 14. Confirmation that no router operation or target test occurred

No router access, package installation, service restart, UCI/firewall/nftables/
routing/DNS/Flow Offload change, target traffic test, conntrack flush or
household-device test was performed. No installation on AX3000T.

## 15. Remaining M-04/M-05 blockers

M-04 (general emergency cleanup/recovery API) and M-05 (targeted conntrack
termination) remain unresolved Major findings and continue to block the
overall Pre-deployment Safety Gate. Task 207 did not change them.

## 16. Explicit statement

Task 207 host/offline completion does not mean Phase 6 acceptance, target
verification, installation authorization or merge permission. Task 206 is not
marked accepted. Phase 6 is not complete.
