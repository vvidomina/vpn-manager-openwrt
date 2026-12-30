# Task 237 — Prefix New Dynamic Last-Good Snapshot Files

## Baseline and commits

- Repository: `vvidomina/vpn-manager-openwrt`, branch `work`.
- Base commit: `388c9990670f16c5f5b894f3a18a2ce58ed5269b` (`origin/work` and local `work` matched after fetch; working tree clean).
- Implementation commit: `03df4a274e1a2e21019ec758275f5fa896d9b9dd` (code, tests, `ROADMAP.md`, `analysis/14`).
- Final report commit: the commit on `work` that adds this report and the test-file mode cleanup.
- `main` remains `4ce3471c5468049f7b92ef388629e0520783b4af`; not modified or pushed.

## New filename format and legacy read behavior

- Newly published last-good snapshots use `last-good/ovpnmngr_lg-<snapshot-id>.json`.
  - `config.SnapshotFileName` now adds the `ovpnmngr_` prefix; `config.SnapshotFilePrefix` records it.
  - The snapshot ID itself (`lg-...`), confirmed marker, journal references, snapshot content, schema, hashes and commit ordering are unchanged.
  - Writes still go through `internal/storage` atomic publication in `internal/txn/workflow.go`.
- Legacy read compatibility:
  - `config.LegacySnapshotFileName` returns the existing `last-good/lg-<snapshot-id>.json` path.
  - `config.ReadConfirmedSnapshot` tries the prefixed file first.
  - It tries the legacy file only when the prefixed read reports `VM_ERR_NOT_FOUND`.
  - Any other prefixed read error (including an unreadable file or refused symlink), corruption, hash mismatch or validation failure returns the error without falling back.
  - Marker parsing, snapshot hash verification, snapshot ID/revision/hash matching, settings/Xray hash validation and policy generation validation are unchanged.
  - Existing legacy files are never renamed, copied, rewritten or deleted.
- Transaction cleanup in `internal/txn/workflow.go` uses `config.SnapshotFileName`, so rollback removes the newly created prefixed orphan snapshot. An unrelated legacy snapshot is preserved.
- Recovery, rollback, startup validation and engine confirmed-baseline checks all use `config.ReadConfirmedSnapshot`, so they share the same compatibility behavior.

## Scope, storage contract and other dynamic files

- Fixed aggregate files were not changed: `settings.json`, `settings.candidate.json`, `settings.confirmed.json`, `devices.json`, `profiles.json`, `assignments.json`, `subscriptions.json`, `servers.json`, `audit.jsonl`, `xray/config.json`.
- No dynamic-file JSON inventory or manifest was added.
- `.tmp-*` atomic-write naming and cleanup were not changed. Existing `.tmp-*` files are not renamed or deleted.
- Xray runtime temporary configuration naming/lifecycle was not changed.
- Test Build `manifest.json` and `tools/test-install.sh`, `tools/test-remove.sh`, `tools/lib/common.sh`, `tools/test-lifecycle.sh`, `tools/build-test.sh` were not changed.
- Source inspection found no other persistent dynamically named application data file:
  - `bootstrap/` migration backup and runtime mark are fixed names;
  - `internal/xray/process.go` runtime configuration, `internal/xray/validate.go` validation files, `internal/subscriptions/cron.go` temporary cron files and `internal/storage` atomic temporary files are transient or fixed-name artifacts.
- `tools/test-remove.sh` still matches only legacy snapshot names (`lg-...json`). This is intentional for part 1; router deployment must wait for the separately agreed lifecycle-script work.

## Changed files

Implementation commit `03df4a2`:

- `internal/config/lastgood.go` — prefix constant, new `SnapshotFileName`, `LegacySnapshotFileName`, strict not-found-only legacy fallback.
- `internal/config/task237_test.go` — new focused tests for filename generation, new/legacy reads and strict fallback.
- `internal/txn/task237_test.go` — new transaction tests for prefixed publication, rollback cleanup and legacy recovery without modification.
- `ROADMAP.md` — Task 237 status entry.
- `analysis/14-stage2-decisions.md` — Task 237 owner decision note for the dynamic filename prefix contract.

Final report commit adds this report and corrects the new test-file modes to `100644`.

## Verification (WSL2 Ubuntu 24.04, `go1.27.5 linux/amd64`)

- `go test ./internal/config -run TestTask237 -count=1 -v` — PASS, exit 0 (4 tests, including subtests).
- `go test ./internal/txn -run TestTask237 -count=1 -v` — PASS, exit 0 (3 tests).
- `go test ./... -count=1` — all packages passed except three known environment-dependent `cmd/vpnmand` tests that require target-like `br-lan`, `br_netfilter`, root `nft` permission or loopback setup:
  - `TestRuntimeSnapshotDoesNotTouchSettings`
  - `TestRestartRecomputesState`
  - `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown` (`VM_ERR_CAPABILITY: interface br-lan probe failed`, `br_netfilter` and `nft ... Operation not permitted`)
  These failures are unrelated to snapshot naming; the changed packages `internal/config` and `internal/txn` passed in the full run.
- `go vet ./...` — PASS, exit 0.
- `make cross OUTDIR=/tmp/t237-build` — PASS, exit 0; produced ARM64 `vpnmand-linux-arm64` with `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0`.
- `git diff --check` — PASS, exit 0.

## Status and limitations

- Host-tested and ARM64 cross-built only.
- No router operation, installation, activation, service restart, reboot, UCI/firewall/routing/DNS/conntrack change, network traffic test or hardware test was performed.
- No APK/IPK release build was performed.
- Task 237 is not owner-accepted, independently audited or hardware-tested; Phase 6 remains NOT ACCEPTED.
- Deployment to the existing router is deferred until the separately approved lifecycle-script work updates removal/ownership handling for the new prefixed names.
