# Phase 6 Task 207-R2-Correction-R1 Report

## Objective and scope

Fix the remaining Core lifecycle ownership defect: after a failed `Core.Stop()`,
a subsequent `Core.Start()` could discard retained component ownership and
create an overlapping lifecycle.

## Verified root cause

`Core.Stop()` sets `running=false` while retaining components whose
`Stop()` failed. The previous `Core.Start()` only rejected a start when
`running` was true, so it could proceed while `started` was non-empty, reset
`started=nil`, and lose references to components that were still running.

## Behavior before and after

Before: failed Stop -> running false, retained started non-empty -> Start allowed
and cleared started.

After: failed Stop -> running false, retained started non-empty -> Start returns
`VM_ERR_INVALID_STATE` ("cleanup of previous lifecycle is incomplete...")
and does not mutate ownership or start components. Retry Stop clears ownership
only after all retained components stop. Then Start succeeds.

## Implementation details

- `internal/core/core.go`: `Start()` now also rejects a new lifecycle when
  `len(c.started) > 0`, before setting `running=true` or clearing `started`.
- No change to `Stop()` retry semantics; `closeStarted()` already retains
  failed components.

## Regression tests

- `TestCoreLifecycleFailedStopRejectsStartThenRetrySucceeds`
  (`internal/core/core_retention_test.go`): full failed Stop -> rejected Start ->
  successful cleanup retry -> successful Start sequence, with call counters.

## Concurrency analysis

The Start guard is evaluated under `c.mu`. The supported lifecycle contract
remains serialized caller-driven Start/Stop; no new lifecycle manager or
background worker was added. The guard prevents ownership loss on repeated
Start attempts after incomplete cleanup.

## Verification

Windows:
- `go test -count=1 -timeout 300s ./internal/core/` — PASS.
- `go vet ./...` — exit 0.
- `gofmt -l .` — no files.
- `git diff --check` — OK.
- `go build ./...` — exit 0.

WSL2:
- `go test -count=1 -timeout 300s ./internal/core/` — PASS.
- `go test -count=1 -timeout 300s ./internal/vmerrors/ ./internal/policy/ ./internal/xray/` — PASS.
- `go test -count=1 -timeout 300s ./cmd/vpnmand/` — 3 environment-dependent failures only:
  TestRuntimeSnapshotDoesNotTouchSettings, TestRestartRecomputesState,
  TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown.
- `go test -race -count=1 -timeout 300s ./internal/core/` — PASS.
- `go vet ./...`, `gofmt -l .`, `git diff --check`, `go build ./...` — PASS.

ARM64:
- Command: `tools/build-test.sh /tmp/vpn-verify-repo/build/test` with GOOS=linux
  GOARCH=arm64 and pinned Xray v26.11.9.
- Result: SUCCESS.
- Binary: `/tmp/vpn-verify-repo/build/test/root/usr/sbin/vpnmand`.
- SHA-256: `c76bee160f3a748004c4ba8cd847f3cfc5f43c8bb2f2a95c48c1a42109f2f8ab`.

## Findings

No Critical or Major findings remain. Minor: the three known environment-dependent
cmd/vpnmand failures remain unrelated to this change.

## Remaining Phase 6 blockers

M-04 and M-05 remain outside this task. Phase 6 is not complete and the
Pre-deployment Safety Gate is not passed.

## Finalization (Task207-R2-Correction-R1-Finalization)

### Roadmap update summary

`ROADMAP.md` now records Task207-R2-Correction-R1 on `work`, including the
Core ownership fix, the regression test, the full WSL2 suite classification,
and the remaining M-04/M-05 blockers. No deployment or Phase 6 acceptance is
implied.

### Final verification environment

- Final pre-commit implementation HEAD tested: `2ab5f119edb43141afae8dc480b35d0f91f0b533`.
- Working directory: `/tmp/vpn-verify-repo` (fresh clone of `work`).
- Go version: `go1.27.4 linux/amd64`.
- WSL2 Ubuntu 24.04.

### Full-suite command and result

Command: `go test -count=1 -timeout 300s ./...`

Result: `PASS WITH 3 KNOWN BASELINE-REPRODUCED ENVIRONMENT-DEPENDENT FAILURES`.
Exit code: `1`.

Package outcomes: all packages `ok` except
`github.com/vvidomina/vpn-manager-openwrt/cmd/vpnmand` (`FAIL`).

### Exact known failures

1. `TestRuntimeSnapshotDoesNotTouchSettings`
   (`cmd/vpnmand/main_test.go:313`): state = "DEGRADED", expected STARTING for
   a valid enabled intent.
2. `TestRestartRecomputesState`
   (`cmd/vpnmand/main_test.go:347`): state = "DEGRADED", expected STARTING after
   restart.
3. `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown`
   (`cmd/vpnmand/task204_test.go:838`): runtime snapshot state DEGRADED instead
   of STARTING; policy preflight fails because `br-lan` is absent,
   `br_netfilter` IPv4 bridge hook is enabled and incompatible with TPROXY, and
   nft is not permitted (root required).

### Baseline comparison

`analysis/214-phase6-task207-r2-cleanup-ownership-correction.md` records the same
three failures on both Task 207-R2 and its baseline. The current failures have
the same test names and the same root cause: missing WSL host capabilities
(`br-lan`, `br_netfilter`, root/nft access). No materially different failure
or new regression was found.

### Final implementation status

No Go implementation changes were made in this finalization task. The Core
lifecycle fix and regression test from R1 remain in place.

### Final Git state

- Final commit SHA: `ee247121e55302f41af6ea763013288cc30ae4a9`.
- `origin/work` points to the final commit after push.
- `main` remains unchanged at `4ce3471c5468049f7b92ef388629e0520783b4af`.
- No router or household network operations were performed.
