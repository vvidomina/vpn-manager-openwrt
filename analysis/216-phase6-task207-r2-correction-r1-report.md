# Phase 6 Task 207-R2-Correction-R1 Report

## Objective and scope

Fix the remaining Core lifecycle ownership defect: after a failed `Core.Stop()`,
a subsequent `Core.Start()` could discard retained component ownership and
create an overlapping lifecycle.

## Verified root cause

`Core.Stop()` sets `running=false` while retaining components whose `Stop()`
failed. The previous `Core.Start()` only rejected a start when `running` was
true, so it could proceed while `started` was non-empty, reset `started=nil`,
and lose references to components that were still running.

## Behavior before and after

Before: failed Stop -> running false, retained started non-empty -> Start allowed
and cleared started.

After: failed Stop -> running false, retained started non-empty -> Start returns
`VM_ERR_INVALID_STATE` ("cleanup of previous lifecycle is incomplete...") and
does not mutate ownership or start components. Retry Stop clears ownership only
after all retained components stop. Then Start succeeds.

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

WSL2 and ARM64 verification to be recorded in the final response after push.

## Findings

No Critical or Major findings remain. Minor: the three known environment-dependent
cmd/vpnmand failures remain unrelated to this change.

## Remaining Phase 6 blockers

M-04 and M-05 remain outside this task. Phase 6 is not complete and the
Pre-deployment Safety Gate is not passed.
