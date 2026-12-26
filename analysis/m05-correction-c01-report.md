# Task M-05-Correction — C-01 desired/applied policy reconciliation report

Date: 2026-12-26. Branch: `work`. Status: IMPLEMENTED / HOST-VERIFIED / WSL2-VERIFIED / ARM64-BUILD-VERIFIED; AX3000T target NOT TESTED. Phase 6 remains incomplete and is not accepted by this report.

## 1. Goal and actual result

Goal: close Critical C-01 from the independent M-05 audit so policy-dependent persisted state cannot silently diverge from applied Policy Manager policy. This includes device mode, UDP allowlist settings, device deletion, ambiguous publication errors, failed reapplication, concurrent mutations, rollback safety, status/health visibility and idempotent recovery, while preserving D-56 connection-affinity semantics exactly.

Actual result: implemented and verified on host and WSL2 Ubuntu 24.04; ARM64 OpenWrt SDK/Go cross-build produced a static ARM64 executable. No router operation was performed. AX3000T/TV-06 remain NOT TESTED. D-56 was not changed.

## 2. Confirmed root cause and dependency analysis

### Publication semantics

- `internal/storage.WriteAtomicOutcome` returns `WriteNotPublished` for failures before atomic rename. If the rename succeeds and the directory sync then fails, it returns an error with `WritePublishedUnconfirmed`: the new file is visible but durability is unconfirmed.
- Device persistence (`devices.Manager.SetMode`/`Delete`/audit path) can return `VM_ERR_STORAGE` after `devices.json` publication (directory sync or audit-publication uncertainty). A subsequent `Resolve` sees the published record state even though the caller received an error.
- Engine settings (`engine.SaveConfig`/`saveSettings`) uses the same atomic storage outcome for `settings.json`; a post-rename error or revision read error can be returned after publication. `GetConfig` is the authoritative readback.

### Defect chain

1. `cmd/vpnmand/policyRuntime.SaveConfig` returned immediately on a persistence error without reading back `GetConfig`; after success it compared the caller's `cfg.UDP.Allowlist` and called `Reapply` without checking actual persisted values or applied/desired mismatch.
2. `cmd/vpnmand/policyDeviceFeatures.SetMode` returned immediately on a persistence error; after success it called `Reapply` using the caller's requested mode and restored the previous mode unconditionally on failure.
3. `policyDeviceFeatures` embedded `api.DeviceFeatures`, so `Delete` bypassed policy reconciliation. Deleting an offline Always DIRECT device changed persisted desired policy without any reapply.
4. `Coordinator.Status` only delegated to backend kernel status. The backend compared kernel state with its recorded applied plan/generation and did not expose the applied semantic plan, so persisted desired policy could differ from applied policy while `mismatch=false`.
5. `api.Service.Health` did not consult policy synchronization or recovery diagnostics, so an unsynchronized/unknown policy could still report healthy.
6. Configuration rollback used the complete previous settings object with `saved.Revision`, which could overwrite unrelated newer settings or race with newer mutations. Device rollback was unconditional. Policy-dependent mutations (`SetMode`, UDP `SaveConfig`, `Delete`) were not serialized by one common boundary.
7. `analysis/18-priority-model.md` M-01 still described invalid/untracked traffic as “classified per packet”, contradicting the implemented/approved fail-closed behavior after common exclusions.

### Complete mutation-to-kernel path

- Device mode: `vpnmanager.devices.set_mode` → `policyDeviceFeatures.SetMode` → `devices.Manager.SetMode` → `devices.json`/audit → authoritative `Resolve` → canonical Always DIRECT projection → `Coordinator.Reapply` → backend `Stage`/`Apply` kernel nftables/routing/TPROXY lifecycle → `Status` verification.
- Device deletion: `vpnmanager.devices.delete` → `policyDeviceFeatures.Delete` → `devices.Manager.Delete` → `devices.json`/audit → `Resolve` remaining set → reconcile only if Always DIRECT projection changed or active policy is unsynchronized.
- Settings UDP allowlist: `vpnmanager.config.set` → `policyRuntime.SaveConfig` → `Engine.SaveConfig` → `settings.json` → `GetConfig` readback → canonical UDP projection → `Coordinator.Reapply` → backend apply → verification.
- Other callers checked: `Rename`/`List` do not change policy inputs; `SetStrategy`/`SetOverride` remain saved/PendingReconnect; `Enable`/`Disable` stay on the existing lifecycle path and coordinator/backend locks. No other API caller mutates Always DIRECT or UDP allowlist.

## 3. Functional chain investigated

- API validation/dispatch and wrappers: `internal/api/features.go`, `internal/api/config.go`, `internal/api/devices.go`, `cmd/vpnmand/policy_integration.go`, `cmd/vpnmand/main.go`.
- Device publication/audit and resolution: `internal/devices/manager.go`, `internal/storage/storage.go`.
- Engine settings publication/recovery/revision: `internal/engine/engine.go`, `internal/engine/config.go`.
- Policy desired state, application, rollback and status: `internal/policy/policy.go`, `internal/policy/coordinator.go`, `internal/policy/backend.go` (including existing `Stage`/`Apply`/`Rollback`/`Remove`, emergency and capability handling).
- Status/Health: `internal/api/api.go`, `internal/api/features.go`; ubus/API compatibility tests.
- Concurrency/revision mechanisms: Coordinator mutex, backend mutex, Device Manager mutex, Storage atomic outcomes and settings revision.

## 4. Implementation summary by file/component

- `internal/policy/policy.go`: added `PolicyProjection` (Always DIRECT MACs + UDP allowlist), canonical MAC/UDP normalization and equality; added `PolicySyncState` (`inactive`, `synchronized`, `mismatch`, `unknown`); extended `Status` additively with `DesiredPolicy`, `AppliedPolicy`, `Synchronized`, `SyncState`, `RecoveryRequired`, `ReconcileError`, `BackendMismatch`, `DesiredAppliedMismatch`.
- `internal/policy/backend.go`: `Status` now exposes `AppliedPolicy` from the actual recorded applied plan/generation and records `BackendMismatch` from kernel-vs-applied comparison.
- `internal/policy/coordinator.go`: `Status` is read-only, compares authoritative persisted desired inputs with applied plan policy, keeps backend/kernel mismatch distinct from desired/applied mismatch, handles inactive/inactive-unknown/active mismatch/emergency/reconciliation error, and sanitizes diagnostics. Added process-local `RecordReconcileError`/`ClearReconcileError`; successful `Apply`/`Reapply`/`Remove`/`Recover` clear obsolete diagnostics, failed `Reapply` records the failure. No new persisted state or background worker.
- `cmd/vpnmand/policy_integration.go`: rewrote `SaveConfig` and `SetMode`; added `Delete` wrapper; implemented readback-based reconciliation, no-op detection, preserved persistence errors, guarded UDP/device rollback with verification, idempotent active-policy recovery, readback-failure diagnostics and shared mutation lock. Device mode rollback uses `SetModeIfCurrent` when available and verifies readback; settings rollback restores only UDP with current expected revision. Deleted device records are never restored.
- `cmd/vpnmand/main.go`: added one narrow `sync.Mutex` shared by `policyRuntime` and `policyDeviceFeatures`; no coordinator/backend code acquires it (lock order mutation lock → coordinator/backend/manager locks).
- `internal/devices/manager.go`: added `SetModeIfCurrent` compare-before-restore helper; stale/missing records return `matched=false` without writing.
- `internal/api/features.go`: additive status serialization of new fields and canonical desired/applied policy projections; existing fields preserved.
- `internal/api/api.go`: `Health` returns `OK=false` when policy status is unavailable or reports `mismatch`, `recovery_required`, or sync state `mismatch`/`unknown`; normal inactive policy stays healthy.
- Tests: new `cmd/vpnmand/policy_c01_test.go` (deterministic publication-aware fakes for settings/device/delete/concurrency), `internal/policy/c01_status_test.go`, `internal/api/c01_status_test.go`, `internal/devices/c01_conditional_test.go`; updated existing device resolver fake to model persisted readback linkage.

## 5. Desired/applied synchronization design

Flow: `Persist → Read back actual state → Compare canonical desired projection with applied policy → Reapply actual state only if changed or active state unsynchronized → Verify persisted/applied → Publish synchronized or mismatch/recovery-required status`.

- `desired_policy`: canonical sorted/lowercased/deduplicated Always DIRECT MAC list and sorted/merged UDP port ranges; no secrets or unrelated device information.
- `applied_policy`: derived only from backend recorded applied plan (`b.applied.plan.desired`), never copied from desired settings.
- `synchronized=true` only when projections are equal and no backend mismatch, emergency or unresolved reconciliation error exists.
- `mismatch=true` for desired/applied divergence or unknown desired readback; `backend_mismatch` and `desired_applied_mismatch` distinguish kernel drift from input divergence.
- `recovery_required=true` for mismatch/unknown/emergency or failed/superseded/unverifiable rollback.
- Readback failure is never replaced by an in-memory value; it returns an error and leaves unknown/recovery-required status.
- Diagnostics are process-local and sanitized (whitespace collapsed, 512-character bound); successful verified reconciliation clears them. Restart recomputes desired/applied comparison from authoritative state.
- Inactive policy with readable desired inputs reports `sync_state=inactive`, no mismatch/recovery, and does not call `Reapply`.

## 6. Concurrency and rollback guarantees

- One shared narrow mutex serializes all policy-dependent API mutations: device mode, device deletion and UDP settings. Lock order is mutation lock → coordinator/backend/manager; no reverse path exists. Other manager/coordinator paths are not serialized by this lock.
- Pre-publication persistence error with unchanged readback: no `Reapply`, no new generation, original error returned.
- Post-publication error detected by readback: actual persisted state is reapplied; original persistence error is still returned (joined with later failures when more than one occurs, preserving the original error identity first for `vmerrors.CodeOf`).
- Reapply failure: record failed persisted state; check current persisted state against the failed state; rollback only when still current. Settings: compare canonical UDP against failed UDP, reread current settings/revision, restore only UDP on current settings with current `expectedRevision`, preserving unrelated newer settings. Devices: compare current record mode against failed mode and use `SetModeIfCurrent`; missing/changed/newer state refuses restore.
- Rollback is verified by persisted readback and applied-policy verification. Visible previous state with a persistence rollback error/unconfirmed durability is not reported as confirmed success; diagnostics remain recovery-required. Failed/superseded/unverifiable rollback exposes mismatch/recovery-required.
- A newer mutation is never overwritten by an older operation. No general transaction framework, journal, persistence owner or background loop was added.

## 7. Device deletion behavior

- `Delete` is wrapped and serialized with mode/UDP mutations. When active policy exists, the wrapper reads previous assignments with `Resolve`, executes `Delete`, then reads back the actual remaining set regardless of delete success/error.
- If the Always DIRECT projection changed, or active policy is already unsynchronized, it reconciles from readback. Post-publication deletion errors still reconcile actual remaining state and return the original deletion error.
- Deletion readback failure or Reapply failure records sanitized reconciliation diagnostics and leaves mismatch/recovery-required visible in status/Health.
- Deleted records are never restored and no Device Manager restore API was added. Non-policy deletion skips Reapply. Inactive policy keeps its existing deletion behavior.

## 8. API/status/Health changes

- `vpnmanager.policy.status` and `vpnmanager.status.policy` remain backward-compatible maps. Existing fields (`present`, `table`, `rules`, `mismatch`, `owned`, `generation`, `expected_generation`, `mode`, `reason`, `listener_ready`, `emergency`, `details`) are preserved.
- Additive fields: `backend_mismatch`, `desired_applied_mismatch`, `synchronized`, `sync_state`, `recovery_required`, `reconcile_error`, `desired_policy`, `applied_policy`.
- Status is read-only. No new ubus resource or status subsystem was added and ACL/registry shape is unchanged.
- `Health` becomes not `OK` when policy status read fails, `mismatch=true`, `recovery_required=true`, or `sync_state` is `mismatch`/`unknown`; normal inactive policy remains healthy.

## 9. Requirements and test-plan traceability

| Requirement / scenario | Implementation | Tests | Evidence |
|---|---|---|---|
| C-01; REQ-248; scenarios 333–339 | `internal/policy/policy.go`, `coordinator.go`, `backend.go`; `cmd/vpnmand/policy_integration.go`, `main.go`; `internal/devices/manager.go`; `internal/api/features.go`, `api.go` | `TestC01ConfigPersistenceAndReconciliation`, `TestC01DeviceModePersistenceAndReconciliation`, `TestC01DeviceDeleteReconciliation`, `TestC01SharedMutationLockSerializesDeviceModeAndUDP`, `TestC01CoordinatorStatusTracksDesiredAndAppliedPolicy`, `TestC01CoordinatorStatusInactiveIsDistinct`, `TestC01PolicyStatusAdditiveFieldsAndHealth`, `TestC01SetModeIfCurrentCompareBeforeRestore` | Host focused PASS; WSL2 focused/race PASS; WSL2 full suite PASS except documented baseline environment failures; target NOT TESTED |
| Ambiguous publication (pre/post rename, directory sync/audit uncertainty) | Readback in `SaveConfig`/`SetMode`/`Delete`; preserve original errors; readback failure diagnostics | Config/device/delete subtests with `c01ConfigRuntime`/`c01Device` publication-state fakes | Host PASS; WSL2 PASS |
| Conditional rollback and concurrency; scenarios 333–336 | Shared `sync.Mutex`; UDP expected-revision UDP-only restore; `SetModeIfCurrent`; newer-mutation checks | Rollback success/failure/unconfirmed, stale UDP mutation, stale device mutation, shared-lock test | Host PASS; WSL2 race PASS |
| Device deletion without restoration; scenario 335 | `policyDeviceFeatures.Delete` readback + reconcile; no restore path | Delete success/post-error/pre-error/readback failure/Reapply failure/concurrent/non-policy/inactive subtests | Host PASS; WSL2 PASS |
| Desired/applied status, Health, diagnostics; scenarios 338–339 | Coordinator projection comparison; API map; Health check | Policy coordinator status tests; API additive/Health tests | Host PASS; WSL2 PASS |
| Idempotent recovery and no unnecessary Reapply; scenarios 333/334/337 | `policyNeedsReconcile`/`reconcileAndVerify`; clear only after verification | Idempotent config/device subtests; unchanged/inactive subtests | Host PASS; WSL2 PASS |
| D-56 unchanged; REQ-245/REQ-247; scenario 340; existing 322–330 | No D-56 mark/rule/TPROXY semantic changes; backend status additive only | Existing affinity/namespace/rollback tests rerun in WSL2 full/race | WSL2 PASS; target NOT TESTED |
| M-01 correction | `analysis/18-priority-model.md` corrected wording | Documentation inspection; existing fail-closed namespace/host tests | Docs checked; existing tests PASS; target NOT TESTED |
| New requirement/traceability and scenarios 333–340 | `analysis/17` REQ-248; `analysis/23` scenarios 333–340 | Documentation consistency check | Updated; IDs 322–332 not reused |

## 10. Tests executed and results

Host (Windows, Git Bash; Go toolchain):

- `gofmt -w` on all changed Go files; `go vet ./...` — PASS (no findings).
- `go test ./...` — all packages PASS except four pre-existing Windows-only `cmd/vpnmand` startup tests that require kernel `flock` (`xray.lock: kernel flock is not available on this platform`): `TestFirstStartPublishesSettings`, `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204EmptyUbusWithDisabledIntentPreservesDiagnosticStartup`. These are environment limitations, not new failures.
- `go test -race ./cmd/vpnmand -run TestC01` on Windows could not run because `-race requires cgo` in this host environment; race verification was run in WSL2.

WSL2 Ubuntu 24.04, worktree `/home/user/m05-wsl-verify` at exact code commit `c879f10b53dcaa20b82a9777dfd52a40e5a86130` (source transferred by Git fetch; no source edit in WSL):

- `go test -count=1 ./internal/policy ./internal/api ./internal/devices` — PASS.
- `go test -count=1 ./cmd/vpnmand -run "TestC01|TestPolicy|TestHandleUnexpected"` — PASS.
- `go test -race -count=1 ./internal/policy ./internal/api ./internal/devices ./internal/engine` — PASS.
- `go test -race -count=1 ./cmd/vpnmand -run "TestC01|TestPolicy|TestHandleUnexpected"` — PASS.
- `go test -count=1 ./...` — PASS for all packages except three environment-dependent baseline `cmd/vpnmand` failures reproduced from the documented baseline: `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown/enabled` (environment lacks `br-lan` / `br_netfilter` prerequisites; error in output: `policy.preflight: interface br-lan probe failed: route ip+net: no such network interface`). No new failures were classified as baseline.

Deterministic coverage includes both original persistence paths (pre-publication error, post-publication error, persisted value differing from caller value, successful Reapply after ambiguous publication, Reapply failure with verified rollback, failed rollback, readback failure, newer concurrent mutation, idempotent retry, unchanged no-op, inactive policy), device deletion (success, post-error deletion, pre-error, readback failure, Reapply failure/recovery-required, concurrent mutation, no restoration, non-policy/inactive), concurrency serialization, status/API fields, health degradation/recovery and compare-before-restore.

## 11. WSL2 full-suite result

Exact command: `wsl.exe -d Ubuntu-24.04 -u root -- bash -lc 'cd /home/user/m05-wsl-verify && go test -count=1 ./...'` at commit `c879f10b53dcaa20b82a9777dfd52a40e5a86130`. Result: all packages PASS except the three known environment-dependent `cmd/vpnmand` failures listed above. Focused and race runs at the same commit passed. The environment-dependent failures are not hidden or reclassified.

## 12. ARM64 build evidence

Exact command executed in WSL2 at commit `c879f10b53dcaa20b82a9777dfd52a40e5a86130`:

```
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build -trimpath -buildvcs=false -ldflags "-s -w" -o /home/user/m05-correction-c01-vpnmand-linux-arm64 ./cmd/vpnmand
```

- Go: `go1.27.4 linux/amd64`.
- Approved toolchain/SDK: OpenWrt SDK `25.12.6` `mediatek-filogic` GCC 14.3.0 musl (`aarch64-openwrt-linux-musl-gcc (OpenWrt GCC 14.3.0 r33311-981c978eff) 14.3.0`), located under `/home/user/toolchains/openwrt-25.12.6/openwrt-sdk-25.12.6-mediatek-filogic_gcc-14.3.0_musl.Linux-x86_64/`; build is CGO-disabled static Go executables.
- Artifact: `/home/user/m05-correction-c01-vpnmand-linux-arm64`, size `13,172,896` bytes.
- ELF: `ELF 64-bit LSB executable, ARM aarch64, statically linked, stripped` (`Machine: AArch64`).
- SHA-256: `b8f10883c4d329875a41abc0a168cde42ccc7820783e16b5695782b3285c3bd1`.
- Cross repository build: `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build ./...` — exit 0.

A successful cross-build is build evidence only, not AX3000T compatibility or target safety proof.

## 13. Reused earlier evidence and validity

- Prior Task M-05 connection-affinity host/namespace evidence at earlier commits remains historical evidence for D-56 and its packet model; for this correction the relevant existing tests were rerun in the WSL2 full/race run at `c879f10`, so D-56 regression evidence is current for the unchanged mark/classification/TPROXY code paths.
- Prior Task 208/211/207 recovery/management-plane evidence remains applicable to unchanged routines; the affected policy status/API tests were rerun in the focused/full WSL2 runs. No target management-plane safety is inferred from host/WSL tests.
- No old ARM64 artifact is reused: the new artifact above was built from the exact corrected code commit.

## 14. Known defects, residual risks and untested behavior

- Critical/Major within the corrected scope: none found by the implemented tests and source review; independent audit remains required.
- AX3000T target behavior, including TV-06 connection-class packet proof, target activation, target package lifecycle and real router recovery remain NOT TESTED; no router operation was authorized or performed.
- Windows host cannot run kernel `flock` startup tests; WSL2 cannot reproduce the three baseline `cmd/vpnmand` failures because `br-lan`/`br_netfilter` prerequisites are absent. These limitations are unchanged environment limits.
- Policy status remains read-only; readback and backend status commands can fail and are surfaced as unknown/unhealthy rather than assumed.
- Reconciliation is synchronous and scoped to the existing API mutation paths; it is not a background watchdog and does not detect external edits to `settings.json`/`devices.json` outside the mutation path. A later repeated mutation or lifecycle operation is required to observe/repair such external changes. No new reconciliation daemon was introduced by design.
- Rollback that is visibly restored but returned a persistence error (unconfirmed durability) is reported as recovery-required until a later verified operation clears diagnostics; this is conservative by design.
- The policy projection compares semantic policy inputs (AlwaysDirect MACs + UDP allowlist); mode/fallback state is reported separately through existing mode/reason/health fields and is not collapsed into the input projection.

## 15. Router operations

No router operation was performed: no SSH/router access, installation, removal, VPN activation, reboot, service restart, UCI, firewall, routing, DNS, Flow Offload or test traffic changes. All verification was host/WSL2/software cross-build + Git only.

## 16. Git evidence and final state

- Starting verified state before work: `work` and `origin/work` `f18ea6483df4bf0e2c7f0034fc4f6391a17e5144`; `main` and `origin/main` `4ce3471c5468049f7b92ef388629e0520783b4af`.
- Code/test implementation commit: `c879f10b53dcaa20b82a9777dfd52a40e5a86130` (`Task M-05-Correction: reconcile persisted policy state with applied policy`).
- Normative documentation/roadmap commit: `1b4677da345c2614d94f52287277120d775c5463` (`Task M-05-Correction: document desired/applied policy reconciliation`).
- This report is added in a subsequent documentation commit on `work`; final published SHA is reported in the owner-facing completion message after normal push verification.
- All commits are normal fast-forward commits on existing `work`, pushed normally to `origin/work`; no force-push, reset, rebase, amend, merge, discard, overwrite or branch deletion was used.
- `main` was not changed (`4ce3471c5468049f7b92ef388629e0520783b4af`). Protected pre-existing untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` were preserved untouched and were not read, staged or committed. No unrelated changes were included.

## 17. Final classification

- Within implemented/verified scope: Critical C-01 corrected at code/test/documentation level; no known Critical/Major defect remains in the task scope based on host/WSL2 evidence.
- Target status: AX3000T and TV-06 remain NOT TESTED; Phase 6 and the Pre-deployment Safety Gate remain incomplete/blocked from target acceptance.
- Verification classification: IMPLEMENTED / HOST-VERIFIED / WSL2-VERIFIED / ARM64-BUILD-VERIFIED, with documented environment limitations and target NOT TESTED.
