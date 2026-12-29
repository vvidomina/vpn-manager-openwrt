# Task 223 — Production D-06 Transaction Manager and Local-Readiness P6

> **Correction notice (Task 224, 2026-12-29):** an independent Task 223 audit identified four Major findings (M-01 runtime Intent forced enabled; M-02 recovery used stale snapshot runtime inputs; M-03 failed recovery did not gate VPN startup; M-04 policy snapshot and transaction guard were not atomic). Task 224 corrects all four, adds regression/concurrency/composition tests, corrects normative documentation and records build/target-readiness evidence in `analysis/233-phase6-task224-task223-audit-corrections.md`. This Task 223 report remains the historical execution record; its earlier test claims are not rewritten as Task 224 results.

Date: 2026-12-29. Branch: `work`. Source baseline before Task 223: `6405c009984499b7a6d9d2caf406a65f554a05f5` (`work`/`origin/work`); `main`/`origin/main` was `4ce3471c5468049f7b92ef388629e0520783b4af`. No physical router operations, router service changes, Samsung/ADB tests, household traffic or external VPN egress tests were performed.

## Implementation

### Root causes addressed

- Production Apply dependency injection still registered `txn.NewStub()`; `config.apply` refused with `P6_BROWSER_CANARY_REQUIRED`. The obsolete browser-canary requirement is superseded by the owner-approved S-2 contract:
  - S-1 P2: initial activation without a running managed Xray is `SKIPPED / NO_RUNNING_MANAGED_XRAY`; an already-running suitable managed Xray uses the existing Observatory; PASS/FAIL/SKIPPED are distinct; P2 SKIPPED does not waive P6.
  - S-2 P6 (revised): verifies **local readiness only** and returns `READY_LOCAL`. It does not verify external VPN traffic, server egress, public IP change or end-to-end connectivity.
- No production P0–P8 workflow, no complete last-good snapshot/marker protocol, no crash-consistent Commit, no integrated S-5 recovery attempt limit existed. These are now implemented and wired.

### Architecture and ownership

- `internal/txn.Manager` (production, replacing `txn.NewStub()` in `cmd/vpnmand/main.go` through `txn_integration.go`) owns transaction journal, phases, last-good snapshots, rollback and startup reconciliation. `txn.NewStub` remains test-compatible only and is not on the production Apply path.
- Core remains the sole operation serialization/idempotency owner. `config.apply` validates expected revision synchronously, then runs `txn.Begin` under `SubmitOperation("vpnmanager.config.apply", token)`; LuCI, ubus and CLI entry points converge on this same handler.
- Xray Manager remains the sole Xray process/listener owner; Transaction Manager only calls its interfaces and reads authoritative readiness/socket status for P6.
- Policy Manager remains the sole owner of nftables, fwmarks, ip rules, routes and interception. `Coordinator` gained transaction methods (`StageTransaction`, `ApplyTransaction`, `VerifyTransaction`, `CommitTransaction`, `RollbackTransaction`, `CurrentApplied`) and guards competing policy mutations while a transaction is active. No direct nft/ip manipulation exists in Transaction Manager.
- Storage performs durable writes (`Store.Remove` added) with atomic publish and directory synchronization. Engine `confirmedBaseline` accepts only a valid v2 confirmed marker plus a valid matching complete snapshot.

### Phase flow P0–P8

- P0 Prepare: storage availability/writeability, revision/candidate consistency, previous-state validity, operation exclusivity, policy preconditions; failures happen before network side effects.
- P1 Validate: Engine `PrepareCandidate` builds and validates the candidate artifact through Xray Manager/native validation; temporary artifacts use the approved temporary root and are cleaned.
- P2 Preflight: S-1 behavior using existing Observatory observation; PASS/FAIL/SKIPPED recorded with reason.
- P3 Stage policy: Policy Manager only; staged generation recorded and safely discarded on later failure.
- P4 Start engine: Xray Manager only; bounded readiness; verifies active candidate identity.
- P5 Apply policy: Policy Manager only; applies staged generation after listener readiness, verifies applied generation.
- P6 Local readiness: verifies (1) active Xray config identity still equals candidate artifact; (2) managed process/readiness; (3) TCP and UDP TPROXY sockets present and owned by managed Xray; (4) `IP_TRANSPARENT == 1` on both sockets; (5) intended policy generation applied; (6) active generation matches the transaction; (7) no unknown/stale/failed/contradictory component state; (8) policy invariants/management-plane exclusions satisfied. Result is `READY_LOCAL`, bound to operation, candidate revision/config hash and policy generation. It is rechecked before Commit; any failure/timeout/mismatch blocks P7.
- P7 Commit: S-4 protocol. Writes complete snapshot `last-good/<id>.json` durably first; then `settings.json` and `xray/config.json`; then v2 `settings.confirmed.json` as the single commit point. Exact previous files are backed up under `tx/previous-*.json`. The marker binds snapshot id/file/SHA-256, config SHA-256, editable revision, transaction id and policy generation; it never points to a missing, partial, corrupt or mismatched snapshot. Runtime-only `Intent` is normalized out of the config hash and editable revision.
- P8 Rollback/recovery: restores previous policy generation and previous Xray runtime when present, removes transaction-owned partial resources, preserves fail-closed policy and never silently switches to DIRECT. Original failure and rollback failure are recorded separately; failed restoration yields explicit degraded/critical state. First activation without valid last-good never fabricates a previous confirmed state.
- Startup recovery: validates journal and snapshot; restores exact previous files before any marker; after a marker accepts only a valid target snapshot matching the journal; reconciles runtime Xray/Policy state after Core Start. S-5: at most one automatic attempt per daemon start (a repeated `Start` on the same Manager does not retry); failure leaves management plane available with diagnostic journal/log state; explicit `Recover` or a new daemon start retries.

### API, UI and Task 222

- `P6_BROWSER_CANARY_REQUIRED` removed from errors and API/UI; obsolete `internal/txn/p6_prototype_test.go` deleted. No browser canary, callback listener, external endpoint, new daemon, database or ADB dependency added.
- `vpnmanager.config.apply` returns operation/transaction details; `operation.status`/status enrich `transaction`, `p2`, `p6`, `rollback`, `commit`, `recovery` maps. LuCI enables Apply, polls until terminal Commit, shows phase/result/P2 reason/P6 `READY_LOCAL`/rollback/recovery, and explicitly states `READY_LOCAL` is local readiness only and does not verify external VPN connectivity. UI cannot report success from request acceptance or an intermediate phase.
- Task 222 Part A cron fix was preserved unchanged; no cron code was modified. Task 222 BusyBox crond evidence remains valid and was not repeated.
- Normative documents updated: `analysis/10`, `11` §3.1/§11, `12` §3.2/§3.13, `13` §4.1.1/§5.4, `14` §20, `17` Task 223 traceability, `23` tests 364–369, `52`, and `ROADMAP.md`. Historical reports keep their historical facts; Task 222 P6/browser-canary statements are marked superseded.

## Verification

All commands were run offline; no target router or real network traffic was used.

| Check | Environment | Result |
|---|---|---|
| `go vet ./...` | Windows host | PASS |
| `go test ./internal/... ./cmd/vpmtestctl` | Windows host | PASS |
| `go test ./internal/policy -run 'TestCoordinatorTransaction'` | Windows host | PASS |
| `go test ./internal/txn` (includes fault injection and real `os.Exit` subprocess crash/restart tests) | Windows host | PASS |
| `go vet ./...` | WSL2 Ubuntu 24.04 | PASS |
| `go test ./internal/... ./cmd/vpmtestctl` | WSL2 | PASS |
| `go test -race ./internal/txn ./internal/config ./internal/engine ./internal/policy ./internal/core ./internal/storage` | WSL2 | PASS; later `go test -race ./internal/policy ./internal/txn` PASS after adding Policy transaction tests |
| `go test ./cmd/vpnmand` | WSL2 | Same 3 known environment-dependent baseline failures as Task 222 (`TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown/enabled`), caused by missing `br-lan`/root nft/Flow Offload capability in WSL; not caused by Task 223 and not hidden |
| `go test ./cmd/vpnmand` | Windows host | Environment failure in 4 startup tests because kernel `flock` is unavailable on Windows for `xray.lock`; host cannot run these daemon integration tests, WSL2 is used for Unix evidence |
| `node --check luci/htdocs/luci-static/resources/view/vpnmanager/overview.js` + `check-config-candidate.js` + `check-rpc-contract.js` + `check-ui-hygiene.js` | Windows host | PASS |
| `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o /tmp/task223-vpnmand-arm64 ./cmd/vpnmand` | WSL2 | PASS; ELF64 ARM aarch64 static stripped; SHA-256 `f7974aa489e49491b6bd734a13855c9f170dacc642ce1e7b321e306d72c3e8a4` |
| OpenWrt 25.12.6 SDK (`mediatek-filogic_gcc-14.3.0_musl.Linux-x86_64`): `make package/vpnmanager/clean package/vpnmanager/compile -j1 V=s` with the Task 223 binary and LuCI JS staged in the package payload root | WSL2 | PASS; APK `vpnmanager-0.2.0-r3.apk`, 16,006,458 bytes, SHA-256 `1e28896b84b16e4017131d010bee71545a708640e195460531749d65a95612b3`; previous SDK package root restored from `/home/user/t223-sdk-backup`; log `/home/user/t223-sdk.log` |

### Test coverage added

`internal/txn/manager_test.go` uses the real storage/config/engine candidate code with controlled fake Xray/Policy boundaries and covers: successful initial activation with P2 `SKIPPED / NO_RUNNING_MANAGED_XRAY` and P6 `READY_LOCAL`; idempotency and same-token concurrency; stale revision rejection; P2 fail; P3 fail; P4 start failure/timeout rollback; P5 failure rollback; P6 failure matrix (missing TCP/UDP socket, `IP_TRANSPARENT` missing on either socket, wrong config identity, wrong/stale policy generation, unknown/contradictory state, emergency, projection mismatch, stale state before Commit); commit storage failures at snapshot/settings/xray/marker boundaries; failed rollback degraded state; candidate edit race; invalid legacy marker rejection; crash points across journal/phases/snapshot/marker/commit; real child-process `os.Exit` at `after_snapshot_write`, `before_marker_write`, `after_commit`; recovery before/after marker with previous confirmed state; S-5 one-attempt-per-daemon-start and explicit retry; recovery marker missing/corrupt snapshot rejection; reconciliation failure degraded and explicit retry; management plane remains available through failed recovery (Manager Start returns nil and diagnostics remain accessible).

`internal/policy/transaction_test.go` exercises the real Coordinator/Backend with fake command runner: transaction staging guard blocks competing stage and Disable; Apply/Verify PASS; wrong generation/projection rejected; rollback restores previous applied generation via backend verification; commit releases guard; first-activation rollback removes transaction-owned policy.

## Findings and risks

- P6 `READY_LOCAL` is local readiness only. No VPN egress, public IP, server reachability or end-to-end traffic test was performed or claimed.
- No physical AX3000T/router installation, upgrade, service restart, UCI/firewall/routing/DNS/TPROXY change, Samsung/ADB test or household traffic test was performed. ARM64 cross-build and SDK package build are build-only evidence and do not prove target compatibility.
- Host `cmd/vpnmand` failures are Windows `flock` environment limitations; WSL2 retains the same three known Task 222 environment baseline failures. Product behavior outside those environment-dependent startup assertions is covered by the passing internal/API/policy/txn suites.
- Real Xray binary, real nftables/kernel namespace and real listener socket ownership were not exercised in Task 223 offline tests; component boundaries were faked while the Transaction Manager, Policy Coordinator transaction guard, storage, candidate and recovery code were real. Target integration verification remains for an authorized router test task.
- No Critical or Major defect is known within Task 223 scope. Phase 6 acceptance is not claimed; independent audit is required.

## Final status

`PASS — Task223 implementation and offline verification complete; ready for independent audit.`
