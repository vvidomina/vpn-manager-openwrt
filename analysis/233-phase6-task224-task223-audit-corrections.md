# Task 224 — Task 223 Audit Corrections and Pre-deployment Readiness

Date: 2026-12-29. Branch: `work`. This is a corrective continuation of Task 223, not a new Transaction Manager design.

## 1. Executive summary and final status

The independent Task 223 audit identified four Major findings: M-01 Apply forced runtime Intent enabled; M-02 recovery reconciled against stale snapshot runtime inputs; M-03 failed recovery did not gate VPN startup; M-04 policy snapshot and transaction guard were not atomic. Task 224 corrects all four, adds regression, deterministic concurrency and Core/daemon composition tests, corrects active normative documentation, removes obsolete deleted-file references from `AGENTS.md`, records the Task 223 audit and Task 224 status in `ROADMAP.md`, and builds reviewable ARM64 and OpenWrt 25.12.6 SDK APK artifacts.

Verification results: Windows host formatting, `go vet ./...`, focused/full internal tests and all LuCI checks pass; WSL2 internal test suites and race suites pass; WSL2 `cmd/vpnmand` has only the three documented Task 222 environment-dependent baseline failures; ARM64 cross-build and SDK package build pass. No physical router operation, package installation, service change, Samsung/ADB test, household traffic test or real VPN egress test was performed. Phase 6 acceptance and target hardware compatibility are not claimed.

Final status:

`PASS — Task224 implementation and offline pre-deployment checks complete; ready for independent audit.`

## 2. Exact starting branch/SHA and final branch/SHA

Starting state (independently verified before edits):

- Branch: `work`
- `work` = `origin/work` = `37f7cca76f20cca3d9fc8a9e7757c5efee9a7fb4` (Task 223 documentation/report commit)
- `main` = `origin/main` = `4ce3471c5468049f7b92ef388629e0520783b4af`
- Working tree: clean

Final Task 224 history on `work`:

- Implementation commit: `ab4ffb210a4e32a4ed846111bb027559c26340de` — M-01–M-04 fixes, integration/concurrency tests, ACL/API/ubus changes.
- Test correction commit: `7f538581fccd94ef793e45093181eb9d8e71df5b` — diagnostic runtime snapshot assertion after daemon shutdown; this is the exact SHA built for ARM64/APK artifacts.
- Documentation/report commit: `418425d6c3f356462d6880763fe8e4258a45a307` (adds this report; a follow-up report-metadata addendum records that SHA after publication, as a commit cannot contain its own SHA).
- Push: normal fast-forward `git push origin work`; remote `origin/work` equals the final local `work` tip (verified after push; final tip reported in the Task 224 completion message).
- `main` / `origin/main` unchanged at `4ce3471c5468049f7b92ef388629e0520783b4af`; never merged to `main`.

## 3. Root cause of each M-01 through M-04 finding

**M-01 — Apply forced runtime Intent enabled.** `internal/txn/workflow.go` replaced candidate Intent with `IntentEnabled`; `internal/api/config.go` then published `Core.SetIntent(true)` after Commit. This violated S-3/REQ-255 and bypassed authoritative confirmed runtime Intent. Root cause: candidate data was treated as an activation input and API publication assumed success always meant enabled. Existing Task 223 tests encoded enabled-only Apply and did not test disabled Intent, stale candidate Intent, or Intent preservation across failure/rollback.

**M-02 — Recovery used stale snapshot runtime inputs.** `internal/txn/recovery.go` (`reconcileRuntimeLocked`) compared recovered runtime against `cp.Snapshot.Settings` and `cp.Snapshot.Policy`. Runtime Intent and device modes are intentionally not frozen into historical snapshots after later Disable or device/UDP changes, so valid current state could be rejected. Root cause: unrelated runtime-only state and policy-dependent runtime inputs were read from historical snapshot data instead of their authoritative owners (restored `settings.json`, Device Manager `Resolve`, confirmed UDP allowlist, Policy Manager actual generation/projection).

**M-03 — Failed recovery did not prevent VPN startup.** `Manager.Start()` recorded recovery failure but returned nil; Core continued component startup and could reach the VPN component with unconfirmed settings, even with persisted `intent=enabled`. `main.go` already keeps the daemon and ubus/API in diagnostic mode when Core startup fails, but no component/startup error closed the gate. Root cause: recovery failure was diagnostic-only and `Start` had no fail-closed error path; explicit `Recover` also lacked a deterministic Core resume path.

**M-04 — Policy snapshot and transaction guard were not atomic.** P0 captured `CurrentApplied()` before P3 installed the Policy Coordinator transaction guard; device mutations used a separate API-level `policyMutation` mutex. A competing device/UDP mutation could interleave after previous-policy capture and before P3, and a later rollback could restore a stale generation. Root cause: two owners/serialization points instead of one coordinator-owned atomic transaction lease covering capture through Commit/Rollback and all policy-affecting mutations. `Coordinator.Recover` also did not use the shared mutation boundary.

**Common missing ownership boundary.** All four findings shared missing single-owner invariants: runtime Intent needed one authoritative owner (`settings.json`); recovery needed authoritative current inputs instead of historical snapshot copies; startup needed Core to own a fail-closed recovery gate; policy serialization needed one Policy Coordinator-owned transaction lease and mutation boundary.

## 4. Unified implementation approach and component ownership

- **M-01 (Transaction Manager + API + Core):** P0 resolves `target.Intent = snap.Confirmed.Intent` and preserves confirmed Intent; if confirmed Intent is disabled, Begin refuses in P0 with `VM_ERR_INVALID_STATE` before backups/journal/Xray/policy side effects and preserves candidate/confirmed state. No unconditional `Core.SetIntent(true)`. After Commit, API publishes authoritative Intent from confirmed `GetConfig().Settings.Intent`. Commit/rollback and both recovery paths preserve current authoritative runtime Intent from `settings.json` while historical snapshot bytes remain unchanged. Candidate Intent normalization stays unchanged and never becomes authoritative.
- **M-02 (Transaction Manager):** `reconcileRuntimeLocked` reads restored `settings.json` for Intent, verifies persisted Xray bytes against the recovered snapshot hash, compares actual Xray process/TProxy readiness, and compares Policy Manager actual applied generation/projection against authoritative `Status.DesiredPolicy` (Device Manager `Resolve` + confirmed UDP). Unknown, emergency, mismatch, backend mismatch, reconcile error or unreadable authoritative state fails closed; historical snapshot-only runtime fields are not current truth.
- **M-03 (Core + Transaction Manager + API + daemon):** `Manager.Start` returns error on layout/journal/auto-recovery/gate failure and does not retry on repeated Start. `Core.RecoveryFail` sets a sticky recovery block, withdraws readiness and publishes DEGRADED; `Core.Degrade` and `Core.SetIntent` do not overwrite/bypass an unresolved recovery block. `main.go` wires `OnRecoveryFailed` to `Core.RecoveryFail`; ubus/API registration remains before `Core.Start` and diagnostic mode keeps management access. `Manager.Recover` validates recovered durable state and leaves reconciliation pending; admin-only `vpnmanager.config.recover` performs `Recover` → `RetryStart` if Core not ready → `ReconcileRuntime`. Journal, attempt count and sanitized reason are preserved; S-5 one automatic attempt per daemon start is unchanged.
- **M-04 (Policy Coordinator + txn + daemon wrappers):** `Coordinator.BeginTransaction` atomically acquires `txnActive` and captures previous applied generation; `AbortTransaction` releases an unused lease. `BeginMutation` uses coordinator `mutationMu`/`mutating` and refuses while `txnActive`; `BeginTransaction` refuses while a mutation is in progress. Transaction Manager acquires the lease at late P0 before journal write with defer abort and explicit release in commit/rollback. Device `set_mode`/`delete`, UDP `SaveConfig`, Enable/Disable and Reapply acquire the same coordinator guard before persisting desired state or changing runtime; the separate API-only policy mutex was removed. `Coordinator.Recover` uses the same mutation boundary. Rollback failure/cancellation still releases the guard; backend compare/verify behavior and C-01 authoritative readback remain.

No new daemon, listener, callback service, database, privilege or external dependency was added.

## 5. Files and interfaces changed

Production/API/ACL:

- `internal/txn/workflow.go`, `recovery.go`, `manager.go`, `components.go`, `txn.go` — Intent preservation/refusal, lease acquisition/release, authoritative reconciliation, fail-closed Start/Recover, `OnRecoveryFailed`, `ReconcileRuntime`, `Policy.BeginTransaction`/`AbortTransaction`.
- `internal/policy/transaction.go`, `coordinator.go` — transaction lease, mutation boundary, abort, recover serialization.
- `internal/core/core.go` — `RecoveryFail`, `RetryStart`, sticky recovery block, SetIntent/Degrade protection.
- `internal/api/api.go`, `config.go` — `RetryStart` interface, authoritative Intent publication, `config.recover`.
- `cmd/vpnmand/main.go`, `policy_integration.go` — coordinator mutation guard wiring, removal of API-only policy mutex, `OnRecoveryFailed` wiring.
- `internal/ubus/registry.go`, `luci/acl.d/luci-app-vpnmanager.json` — admin-only `vpnmanager.config.recover`; obsolete `canary_mac` argument removed from registry apply; registry now 13 objects / 53 methods (21 read, 27 control, 5 admin).

Tests:

- `internal/txn/manager_test.go`, new `internal/txn/core_integration_test.go`; `internal/policy/transaction_test.go`; `internal/api/api_test.go`, `candidate_config_test.go`; `internal/ubus/registry_test.go`, `acl_consistency_test.go`, `sessionauth_test.go`, `status_observability_test.go`; `cmd/vpnmand/policy_integration_test.go`, `policy_c01_test.go`, `task204_test.go`.

Documentation: `analysis/10-stage2-architecture.md`, `analysis/11-stage2-component-contracts.md`, `analysis/12-stage2-ubus-api.md`, `analysis/13-stage2-data-models.md`, `analysis/14-stage2-decisions.md`, `analysis/17-requirements-matrix.md`, `analysis/23-test-plan.md`, `analysis/52-runtime-integration-plan.md`, `analysis/232-phase6-task223-transaction-manager.md` (correction notice), `AGENTS.md`, `ROADMAP.md`, this report.

Interfaces changed: `txn.Policy` adds `BeginTransaction`/`AbortTransaction`; `txn.Transactions` adds `ReconcileRuntime`; `txn.Options` adds `OnRecoveryFailed`; `api.Core` adds `RetryStart`; Policy Coordinator adds `BeginMutation`/`BeginTransaction`/`AbortTransaction`; new ubus method `vpnmanager.config.recover` (admin only); no other ACL expansion.

## 6. Requirements traceability

| Requirement / decision | Change and evidence |
|---|---|
| D-06 / P0–P8 | Unified pipeline unchanged; P0 Intent resolution/refusal and atomic lease; `TestApply...`, `TestPolicyMutationBoundaryHeldFromPreparationThroughStaging`, full `internal/txn` suite |
| S-1 / P2 | No change; initial activation without running managed Xray remains `SKIPPED / NO_RUNNING_MANAGED_XRAY`; P2 SKIPPED does not waive P6; existing Task 223 tests remain passing |
| Revised S-2 / P6 `READY_LOCAL` | Local readiness only; no egress claim; browser-only refusal and `P6_BROWSER_CANARY_REQUIRED` removed from active docs/API; disabled Apply refused before P6 side effects without weakening P6/Commit |
| S-3 / REQ-250 / REQ-255 | Authoritative runtime Intent preserved across Apply/rollback/recovery; stale candidate Intent never authoritative; disabled refusal; `TestApplyPreserves...`, `TestApplyRefusesDisabled...`, `TestApplyCommitFailure...`, `TestConfigApplyNeverForcesRuntimeIntentEnabled`, `TestRecoveryUsesAuthoritativeRuntimeIntentAfterDisable` |
| S-4 / last-good and Commit | Historical snapshot not rewritten; recovery preserves runtime Intent, verifies Xray artifact hash, validates marker/snapshot integrity; `TestRecoveryUsesAuthoritative...`, existing crash/commit tests |
| S-5 / one recovery attempt | At most one automatic attempt per daemon start; repeated Start does not retry; unresolved failure gates VPN startup; explicit admin recover/new daemon start only; `TestRecoveryAtMostOnce...`, `TestCoreRecoveryGate...`, `TestTask224RecoveryGate...` |
| C-01 desired/applied synchronization | Coordinator lease/mutation boundary covers device/UDP/Enable/Disable/Reapply/Recover; compare-before-restore unchanged; `TestCoordinator...`, `TestPolicyMutationBoundary...`, `TestC01SharedMutationLockSerializesDeviceModeAndUDP` |
| D-54 Flow Offload refusal | Unchanged; existing policy preflight/refusal tests pass |
| D-56 connection affinity | Unchanged; no conntrack flush or forced connection termination; existing affinity tests pass |
| Management-plane protection/startup ordering | ubus/API registration before Core.Start retained; failed recovery keeps diagnostic API available; `TestTask224RecoveryGate...`; no router operations |
| API/ACL contracts | `vpnmanager.config.recover` admin only; registry 53 methods; ACL/registry/session tests and LuCI checks pass |

## 7. Tests added and the risk each test covers

Transaction Manager / API / Core / daemon:

- `TestApplyPreservesRuntimeIntentAndStaleCandidateIsNeverAuthoritative` — enabled Apply preserves Intent; stale candidate Intent does not change revision or become authoritative.
- `TestApplyRefusesDisabledRuntimeIntentBeforeAnySideEffect` — disabled confirmed Intent (with stale enabled candidate) refuses `VM_ERR_INVALID_STATE` before journal/marker/engine/Xray/policy side effects; candidate and settings unchanged; explicit enable restores Apply.
- `TestApplyCommitFailureRollbackPreservesRuntimeIntent` — Commit failure/rollback preserves Intent, marker and releases policy guard.
- `TestRecoveryUsesAuthoritativeRuntimeIntentAfterDisable` — disable-after-Commit crash recovery preserves disabled runtime Intent from settings, keeps historical snapshot enabled bytes unchanged, and does not activate runtime.
- `TestRecoveryUsesAuthoritativeDevicePolicyAfterAlwaysDirectChange` — recovery accepts current Device Manager/Policy Manager Always DIRECT projection that differs from historical snapshot.
- `TestRecoveryUsesAuthoritativeUDPAllowlistChange` — recovery accepts current confirmed UDP allowlist change.
- `TestRecoveryFailsClosedOnMismatchedOrUnknownAuthoritativePolicy` — mismatch, backend mismatch and unknown desired inputs fail closed with `recovery_failed`.
- `TestPolicyMutationBoundaryHeldFromPreparationThroughStaging` — asserts P0/P1 prepare interval holds the coordinator lease and refuses a competing device/UDP mutation; Commit releases it.
- `TestCoreRecoveryGateBlocksVPNStartupAndExplicitRecoveryResumes` — actual Core + Transaction Manager + fake VPN component composition: Start error, VPN not started with `intent=enabled`, Core DEGRADED/not ready, offline policy/Xray inactive, journal preserved, repeated Start no retry, Degrade/SetIntent blocked, explicit Recover + RetryStart + ReconcileRuntime resumes.
- `TestTask224RecoveryGateKeepsDiagnosticDaemonAndUbusAvailable` — actual daemon composition with corrupt journal: ubus objects registered, daemon stays diagnostic until stop, VPN component not started, journal/settings preserved, runtime snapshot DEGRADED after shutdown, ubus objects removed on orderly stop.
- `TestConfigApplyNeverForcesRuntimeIntentEnabled` — API never publishes `SetIntent(true)` after Apply with disabled runtime Intent.
- `TestConfigRecoverRetriesResumesCoreAndReconciles` — API recover invokes Recover, RetryStart and ReconcileRuntime.

Policy Coordinator / daemon wrappers:

- `TestCoordinatorBeginTransactionLeaseExcludesMutationsUntilRollbackOrCommit` — atomic capture + mutation refusal during lease + rollback restores previous generation + commit/abort releases boundary.
- `TestCoordinatorBeginTransactionRefusesWhileMutationInProgress` — transaction refuses while a non-transaction mutation holds the boundary, changes no applied policy; succeeds after release.
- `TestCoordinatorRollbackFailureStillReleasesMutationBoundary` — injected rollback failure still releases guard for explicit recovery/mutation.
- `TestCoordinatorCancelledTransactionAndRollbackReleasesBoundary` — failed P4/P5 apply rolls back previous generation and releases boundary; canceled context + abort releases boundary.
- `TestCoordinatorRecoverUsesMutationBoundaryAndRefusesActiveTransaction` — Recover refuses during active transaction and succeeds after abort.
- `TestPolicyMutationBoundaryRefusesBeforeAnyPersistenceOrRuntimeChange` — device mode, UDP SaveConfig, Enable and Disable refuse before persistence/Xray/policy side effects when boundary refuses.
- `TestC01SharedMutationLockSerializesDeviceModeAndUDP` — deterministic signal (no sleep) confirms device and UDP mutations share the same guard and do not interleave.

Existing Task 223 tests were retained; tests that encoded `Manager.Start` returning nil on failed recovery were corrected to assert the fail-closed error while still verifying `recovery_failed`, attempt count, diagnostics and management-plane availability. No failure was hidden or weakened.

## 8. Exact commands, environments and actual results

| Command / check | Environment | Result |
|---|---|---|
| `gofmt -w` on changed Go files; `gofmt` check | Windows host | PASS |
| `go vet ./...` | Windows host | PASS (`VET_EXIT=0`) |
| `go test ./...` | Windows host | `internal/*` packages PASS; `cmd/vpnmand` 4 environment failures (`TestFirstStartPublishesSettings`, `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204EmptyUbusWithDisabledIntentPreservesDiagnosticStartup`) all caused by Windows missing kernel `flock` for `xray.lock`; not product regressions |
| Focused Task 224 tests: `go test ./internal/txn ./internal/policy ./internal/ubus ./internal/api` and `go test ./cmd/vpnmand -run 'TestPolicyMutationBoundary|TestPolicyDeviceFeatures|TestPolicyRuntime|TestC01SharedMutationLock|TestTask224RecoveryGate'` | Windows host | PASS |
| All LuCI checks: `tools/luci/check-artifacts.js`, `check-config-candidate.js`, `check-datetime.js`, `check-devices.js`, `check-logs.js`, `check-profile-state.js`, `check-profiles-assign.js`, `check-rpc-contract.js`, `check-rpc-errors.js`, `check-ui-hygiene.js`, `test-artifacts.js` | Windows host (Node) | PASS |
| Clean Git clone of `work` (`ab4ffb2`, then `7f53858` after test-only correction) in WSL2; `go test ./...` | WSL2 Ubuntu 24.04 | All internal packages PASS; `cmd/vpnmand` same three known Task 222 baseline failures (Section 9); no other failures |
| `go test ./cmd/vpnmand -run TestTask224RecoveryGate` | WSL2 Ubuntu 24.04 | PASS |
| `go test -race ./internal/txn ./internal/config ./internal/engine ./internal/policy ./internal/core ./internal/storage ./internal/api ./internal/ubus` | WSL2 Ubuntu 24.04 | PASS, no race reports |
| `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o /tmp/task224-vpnmand-arm64 ./cmd/vpnmand` | WSL2 Ubuntu 24.04, Go 1.27.5 | PASS; ELF64 ARM aarch64 static stripped, 13,435,040 bytes, SHA-256 `55a414ccbbbe86294decd22bbe0e82aa1ea555d9fe972ca22f5b3b9c0b1f9d0c` |
| `OUT=/tmp/vpm-testbuild/vpm224 XRAY_BIN=<pinned xray> sh tools/build-test.sh` | WSL2 Ubuntu 24.04 | PASS; 17-file payload manifest; Xray pinned SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |
| SDK `make package/vpnmanager/clean package/vpnmanager/compile -j1 V=s` | OpenWrt 25.12.6 SDK `mediatek-filogic_gcc-14.3.0_musl.Linux-x86_64` in WSL2 | PASS; APK 16,015,105 bytes SHA-256 `0ec5d7c2f8006e9e6f244673b4e265dffa11098b4d6df1e6e408724397d698bd`; log `/tmp/t224-sdk.log`; prior SDK payload root backed up at `/tmp/t224-sdk-root-old` |
| `git diff --check`; staged diff scan for secrets/VPS IP patterns; payload scan | Windows host / WSL2 | PASS; no real VPS address, credential, subscription URL or private key found; payload scan hits were placeholder protocol scheme text and Go/Xray internal constants only |

WSL2 full-test exact result: `internal/api`, `audit`, `bootstrap`, `config`, `core`, `devices`, `diagnostics`, `engine`, `logging`, `logs`, `policy`, `profiles`, `state`, `storage`, `subscriptions`, `testmanifest`, `txn`, `ubus`, `vmerrors`, `xray` all `ok`; only `cmd/vpnmand` failures listed in Section 9.

## 9. Environment-dependent failures, with baseline evidence

Task 222 and Task 223 documented the same three WSL2 `cmd/vpnmand` environment-dependent baseline failures, independently reproduced again in Task 224:

- `TestRuntimeSnapshotDoesNotTouchSettings` — expects `STARTING` for enabled intent; WSL2 lacks `br-lan`/root nft/Flow Offload capability so VPN component startup legitimately degrades.
- `TestRestartRecomputesState` — same environment cause after restart.
- `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown/enabled` — same environment cause; error text reports missing `br-lan`, `br_netfilter`, Flow Offload probe and nft permission failures.

Windows host `cmd/vpnmand` has 4 startup failures because kernel `flock` is unavailable for `xray.lock` on Windows (`VM_ERR_UNSUPPORTED: xray.lock: kernel flock is not available on this platform`); Task 223 recorded the same Windows environment limitation. The new Task 224 daemon composition test passes on both environments because its corrupt-journal recovery gate fails closed before Xray lock startup. No failure was skipped, hidden or weakened.

## 10. ARM64 binary and SDK APK metadata, hashes and manifest

Built code commit: `7f538581fccd94ef793e45093181eb9d8e71df5b`.

ARM64 standalone binary:

- Path: `/tmp/task224-vpnmand-arm64` (WSL2)
- Size: 13,435,040 bytes; ELF 64-bit ARM aarch64, statically linked, stripped (Go, `CGO_ENABLED=0`)
- SHA-256: `55a414ccbbbe86294decd22bbe0e82aa1ea555d9fe972ca22f5b3b9c0b1f9d0c`

SDK package:

- Path: `/home/user/toolchains/openwrt-25.12.6/openwrt-sdk-25.12.6-mediatek-filogic_gcc-14.3.0_musl.Linux-x86_64/bin/packages/aarch64_cortex-a53/base/vpnmanager-0.2.0-r3.apk`
- Size: 16,015,105 bytes; apk-tools 3.0.5 v3 package (`file` reports binary data, `apk adbdump` parses it)
- SHA-256: `0ec5d7c2f8006e9e6f244673b4e265dffa11098b4d6df1e6e408724397d698bd`
- Metadata: name `vpnmanager`; version `0.2.0-r3`; arch `aarch64_cortex-a53`; license MIT; origin `feeds/base/vpnmanager`; installed-size 43,566,860; provides `vpnmanager-any`; depends `libc logrotate !xray-core`; package metadata hash `9e314fcd111f5ad438f9bfb1c043347bb5f1d23d`; scripts post-install, post-upgrade, pre-deinstall, post-deinstall from package Makefile (existing crontab/upgrade/removal behavior).
- Test Build metadata: `BUILD_ID=20261229T104356Z-7f53858`, `VERSION=0.2.0-lifecycle`, `SOURCE_COMMIT=7f538581fccd94ef793e45093181eb9d8e71df5b`, `GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`, `BUILT_AT=2026-12-29T10:43:58Z`.
- Payload vpnmand (`/usr/sbin/vpnmand`): size 13,435,040; SHA-256 `3250984e1c9169e51d651358057b905fe86d0eb9ceab0e68aa25e6903a023ccb` (build-test.sh injects VERSION/SOURCE_COMMIT ldflags; standalone binary hash differs for that reason).
- Payload Xray `/usr/bin/xray`: pinned 30,015,648 bytes; SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`.
- SDK package removes `vpmtestctl`; APK adds package-owned `lib/apk/packages/vpnmanager.list` (sha256 `94e183f96134de9042339da21aac750b728ecfef21cb9fd2f2eaa7f64d5f24a1`, size 700).

Payload manifest (path, mode, SHA-256):

| Path | Mode | SHA-256 |
|---|---|---|
| `/etc/init.d/vpnmanager` | 0755 | `030385362527b449e3f0bea623fa0061b076e1a214564db8258fc6add05d6756` |
| `/etc/logrotate.d/vpnmanager` | 0644 | `42260253265f8f6e851aa6aea6d11a1fc8944d78c4b39d413275ee0ddf12fcc8` |
| `/lib/upgrade/keep.d/vpnmanager` | 0644 | `3a3e34c01329a82f17856b3e3458be47a687fd9be7e9dd9bf90572fec29b7431` |
| `/usr/bin/xray` | 0755 | `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |
| `/usr/libexec/vpnmanager/vpmtestctl` (Test Build only, removed from APK) | 0755 | `6b0efdc4ff305a6c04cea0c5902a74abbe6f8586e8789f30bdf6ef9b74e093fb` |
| `/usr/sbin/vpnmand` | 0755 | `3250984e1c9169e51d651358057b905fe86d0eb9ceab0e68aa25e6903a023ccb` |
| `/usr/share/luci/menu.d/luci-app-vpnmanager.json` | 0644 | `d868a4714d2c633f10fab2de58f52bf3e7522465dddcf1a5e32bbe13ec4417ec` |
| `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft` | 0644 | `93067419ab56af05b0d5d42ffe245f77089e66e45b7ea0d611f9ea35d42cc9be` |
| `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json` | 0644 | `64d9e29acc2c2203e15c3fbcd23b7ff73723053efa7f22a5bf707d21e0d8d01c` |
| `/usr/share/vpnmanager/defaults/settings.json` | 0644 | `a10ca2f93529748e6f3418768f78b225c404154db48bfc4abad9066f488cb86f` |
| `/www/luci-static/resources/view/vpnmanager/datetime.js` | 0644 | `9845895de72515d51e50b4cecfd36add1de9fb5d7a4cd98f682afa7ea1c69a63` |
| `/www/luci-static/resources/view/vpnmanager/devices.js` | 0644 | `6f09afb8aed0add120c69254b64b3d825f6079985394be14aa4f4d471c98881d` |
| `/www/luci-static/resources/view/vpnmanager/logs.js` | 0644 | `d44ab97abb034fbf065f17ebfa4abd01c6eb498241573fc1d0b3c7c38f4b4c44` |
| `/www/luci-static/resources/view/vpnmanager/overview.js` | 0644 | `bdc61841c03112a09ef26d323f09cf103dc7d847069dbd79c640e709753953d5` |
| `/www/luci-static/resources/view/vpnmanager/profiles.js` | 0644 | `f510e980b106d75d444e97b25e0d6143a24e4e4fd9f372f633fd2393fe0b9876` |
| `/www/luci-static/resources/view/vpnmanager/server.js` | 0644 | `bc67c92851e0c2960749bcf002e5b421ef3d94a8fb7aaabd196409224b6e6264` |
| `/www/luci-static/resources/view/vpnmanager/subscriptions.js` | 0644 | `4de9b7eb4b1d7661a1875c4efdbf9459c02824a6b6d9b2854c9f2aced6445c69` |

Artifacts remain in the approved WSL2 verification/SDK locations; no large binary was added to Git.

## 11. Offline startup/recovery safety matrix

| # | Scenario | Offline result and evidence |
|---|---|---|
| 1 | `intent=disabled`, normal startup | PASS — existing Core/daemon disabled startup behavior and `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown/disabled` pass; policy/Xray inactive |
| 2 | `intent=enabled`, normal startup | PASS (component/unit composition) — Core + manager normal startup and existing Task 223 tests; WSL2 daemon enabled startup assertion remains subject to documented environment baseline Section 9 |
| 3 | `intent=enabled`, incomplete transaction with successful automatic recovery | PASS — existing crash/restart and recovery tests recover previous/committed state; `TestCoreRecoveryGate...` resumes |
| 4 | `intent=enabled`, unreadable journal | PASS — `TestTask224RecoveryGateKeepsDiagnosticDaemonAndUbusAvailable` corrupt journal: Start/Core gate fails, VPN component not started, journal preserved |
| 5 | `intent=enabled`, corrupt/missing previous snapshot | PASS — `TestRecoveryRejectsMarkerWithMissingOrCorruptSnapshot` fails closed and returns recovery error; explicit Recover refuses |
| 6 | `intent=enabled`, failed restoration of previous settings | PASS — `TestRecoveryAtMostOnce...` injected restore failure returns Start error, journal `recovery_failed`, attempt 1, diagnostics preserved |
| 7 | `intent=enabled`, failed runtime reconciliation | PASS — `TestRecoveryReconcileFailureDegradedAndExplicitRetry` and `TestRecoveryFailsClosedOn...` record `recovery_failed`, degraded diagnostic; fix + explicit recovery succeeds |
| 8 | ubus/API registered and available for diagnostic-mode cases | PASS — `TestTask224RecoveryGate...` registers all 13 ubus objects before Core.Start, daemon stays alive in diagnostic mode, orderly stop removes objects; existing Task 204 registration tests and API status tests pass |
| 9 | VPN component does not start when recovery gate unresolved | PASS — `TestCoreRecoveryGate...` asserts fake VPN not started and policy/Xray inactive; `TestTask224RecoveryGate...` asserts daemon VPN component count 0 |
| 10 | Core state cannot be overwritten DEGRADED → normal while recovery unresolved | PASS — `TestCoreRecoveryGate...` calls `Degrade` and `SetIntent`; state stays DEGRADED and SetIntent returns error |
| 11 | Explicit Recover succeeds after injected fault removed | PASS — `TestRecoveryAtMostOnce...` attempt 2; `TestCoreRecoveryGate...` Recover + RetryStart + ReconcileRuntime; `TestConfigRecover...` |
| 12 | Subsequent explicit administrator activation follows approved lifecycle | PASS (offline composition) — Core RetryStart resumes VPN component, ReconcileRuntime validates actual runtime; normal explicit Enable path remains covered by policy integration tests; target activation NOT TESTED |
| 13 | Shutdown after partial-start scenario cleans only owned resources and preserves recoverable diagnostics | PASS (daemon composition) — `TestTask224RecoveryGate...` exits 0 after stop, removes ubus objects, keeps corrupt journal and settings unchanged, runtime snapshot DEGRADED |

## 12. Pre-deployment Safety Gate result and remaining blockers

**Offline Pre-deployment Safety Gate criteria: PASS.** All mandatory offline recovery-gate, runtime-Intent, authoritative-reconciliation, policy-serialization, API/ACL and build/package criteria pass; no Critical or Major finding remains in Task 224 scope.

**Full target deployment/traffic safety gate: NOT PASSED / NOT TESTED.** No physical router installation, activation, reboot, traffic, Samsung/ADB or household network test was executed. Phase 6 acceptance and AX3000T compatibility are not claimed. A separately authorized target-testing task is required before any router state-changing operation.

## 13. Target-test plan (planned vs executed)

**Executed offline (this task):** source-level and host/WSL2 unit/integration/fault-injection/race tests, Core and daemon diagnostic composition tests, API/ACL/registry tests, LuCI JavaScript/contract/hygiene checks, ARM64 cross-build, pinned-Xray Test Build payload generation, OpenWrt 25.12.6 SDK APK build, APK metadata/manifest inspection and payload secret scan. **Not executed:** any router operation or target traffic test.

### 13.1 Read-only preflight checklist (planned; only after separate authorization)

1. Confirm target is Xiaomi AX3000T, OpenWrt 25.12.6, kernel 6.12.112, `aarch64_cortex-a53_musl`; record current package list/version and `vpnmanager` ownership state; verify no foreign `xray-core` conflict and `logrotate` dependency.
2. Read-only checks: `ubus list` for all 13 objects/53 methods and ACL files; service status; current `/etc/vpnmanager/settings.json`, candidate, marker, last-good list, journal existence/state and hashes; `nft list ruleset`/table ownership; Flow Offload software/hardware state (D-54); `br-lan`/br_netfilter and listener sockets; available Flash/RAM and current logs. Do not change UCI, firewall, routing, DNS or services.
3. Record backup locations/checksums for package-owned and user-data paths (`/etc/vpnmanager/`, last-good, backups) and a tested restoration procedure before any installation/upgrade.

### 13.2 Installation/removal/upgrade impact analysis (planned)

The APK is `vpnmanager-0.2.0-r3`, arch `aarch64_cortex-a53`, depends `libc logrotate !xray-core`, provides `vpnmanager-any`, installed-size 43,566,860 bytes. It installs the manifest files in Section 10 (Xray `/usr/bin/xray`, `vpnmand`, init/logrotate/defaults, LuCI menu/ACL/views, nftables chain-pre, keep.d) and package metadata; `vpmtestctl` is removed. Existing `postinst` installs one marked crontab logrotate line and handles service start/upgrade restart/disabled-stop behavior; `postrm` removes only the marked line/runtime-owned artifacts per existing package contract. `/etc/vpnmanager` user data is preserved, not shipped. Fresh install, upgrade from current installed build, removal and restore must each be checked on target under authorization; removal/upgrade must preserve unrelated settings and must not remove user data.

### 13.3 Planned target-test sequence and expected observations

Use an approved isolated test window; abort immediately on unexpected management-plane loss, bypass/DIRECT activation without authorization, unconfirmed candidate activation, policy emergency or uncontrolled traffic impact.

| Area | Planned scenarios | Environment |
|---|---|---|
| Safe installation/ownership | Verify container/package ownership, installed files/modes/hashes, no duplicate package, backup/restore user data, removal/upgrade behavior | AX3000T (authorized window) |
| Disabled baseline/API | `intent=disabled` startup, ubus/LuCI/SSH/WAN availability, no Xray/policy activation | AX3000T |
| Startup with `intent=enabled` | Normal startup ordering: ubus/API before components, VPN component starts only after Core readiness, no management lockout | AX3000T |
| Interrupted transaction/failed recovery gate | Inject/stage an incomplete journal or corrupt recovery input (test-safe method), verify daemon stays diagnostic, ubus/LuCI available, VPN component not started, Core DEGRADED, journal/attempt preserved | AX3000T (authorized, safety-controlled) |
| Explicit recovery | Remove fault, call admin-only `vpnmanager.config.recover`; verify `Recover` → `RetryStart` (retries only startup finalization when components are already started) → `ReconcileRuntime`, no duplicate component start, no policy removal, then explicit activation lifecycle. Mandatory per-scenario Always DIRECT preflight (Section 18.6) applies before every traffic scenario | AX3000T |
| P0–P8 Apply/Commit | LuCI, ubus and CLI entry points use same workflow; stale revision conflict; P2 SKIPPED/PASS behavior; P6 `READY_LOCAL` disclosure; durable Commit and marker/snapshot identity | AX3000T |
| Disabled Intent Apply | Refuse deterministically before side effects; candidate intact; no Xray/policy/traffic changes; explicit enable restores Apply | AX3000T |
| Rollback boundaries | Inject failures at P3, P4, P5, P6 and Commit boundaries; verify rollback restores previous policy/files/Intent, failed rollback reports emergency/DEGRADED, no silent DIRECT | AX3000T |
| TPROXY readiness/ownership | TCP and UDP transparent sockets owned by managed Xray, `IP_TRANSPARENT`, listener/config/PID identity, policy generation/projection | AX3000T |
| Management/LAN/router-originated traffic | Router-local SSH/LuCI/ubus traffic bypasses TPROXY; LAN-to-LAN direct; router-originated TCP/UDP bypass; WAN/management availability throughout | AX3000T + isolated client |
| D-54 Flow Offload | Enabled/unknown software or hardware Flow Offload causes refusal/warning and no UCI change | AX3000T |
| D-56 connection affinity | Established TCP/UDP retain previous class; new flows use new generation; no conntrack flush/forced termination; Always DIRECT and UDP allowlist reconciliation | Dedicated Samsung SM-A500F only |
| Failure/shutdown/restart | Unexpected Xray exit fail-closed/D-22 policy, service shutdown/restart, recovery after restart, clean resource ownership | AX3000T |

### 13.4 Task 214 PC Internet incident disclosure and test-traffic restriction

During Task 214 the owner observed that Internet access on the primary PC disappeared at some point; the cause and duration remain unverified. Task 224 neither confirms nor denies that VPN Manager caused or was unrelated to that event. **Do not use the primary PC or other household devices to generate target test traffic.** Use only the separately authorized dedicated Samsung SM-A500F/isolated test setup and approved test window. Do not flush conntrack, terminate existing connections, generate home-network traffic or claim the incident resolved.

### 13.5 Rollback/abort criteria and known limitations

Abort/restore if any of these occurs: management-plane SSH/LuCI/ubus/WAN unavailable; unexpected DIRECT/unprotected traffic; unconfirmed candidate activation; stale rollback overwriting newer desired state; automatic retry loop; policy emergency/failed restoration without explicit diagnostic; package ownership conflict or missing mandatory Xray/hash mismatch. Restore the previous package/user state using the approved backup plan and report without exposing secrets.

Known limitations/unsupported: target installation/activation and real VPN egress are NOT TESTED; offline tests use fake Xray/policy kernel boundaries except real storage/config/coordinator/API code; IPv6, Phase 7 DNS, D-39 ordered rules and BLOCK changes are out of scope; no new daemon/listener/database; host/WSL2 passing tests do not prove Linux kernel or AX3000T behavior.

### 13.6 Mandatory target-test traffic preflight (M-06 corrective addendum)

Before **every individual router network-test scenario**, and again before each separate later scenario, the operator/test agent must follow the permanent rule in `AGENTS.md` §5: enumerate all known Device Manager device records (including offline/stale/newly discovered managed records); identify Samsung SM-A500F; request `Always DIRECT` through the approved product interface for every other device; re-read authoritative state after each change; verify every non-Samsung device is actually `Always DIRECT`; record a per-device result with redacted identifiers (no real MAC addresses or household identifiers); confirm Samsung SM-A500F is the only device permitted to generate test VPN traffic; start only after all checks pass. Abort the scenario before generating traffic if any non-Samsung device cannot be set to `Always DIRECT`, is missing from authoritative verification, has unknown/contradictory state or cannot be verified. Offline/stale records whose actual mode cannot be established fail verification. The primary PC and all other household devices remain excluded as test-traffic sources. This plan update does not execute target tests.

## 14. Security/resource/compatibility assessment

- No new privilege, ACL broadening, daemon, listener, database, external service or dependency. New `vpnmanager.config.recover` is admin-only; read/control ACL groups were not expanded. Registry/ACL/session-auth consistency tests pass.
- Secrets/VPS IP protection: staged diff and generated payload were scanned; no real VPS IPv4/IPv6, credential, subscription URL or private key found. Generated payload scan hits were placeholder protocol scheme text and Go/Xray internal constants. Permanent redaction rule `[VPS_IP_REDACTED]` remains. Tests use synthetic MACs/IDs only; no real subscription/server data.
- File permissions/atomicity preserved: candidate/settings/marker/last-good/journal/snapshot writes use existing Storage atomic primitives; package modes in manifest remain 0755 for executables/scripts and 0644 for data/config/views. `settings.*` and snapshots preserve existing 0600/private persistent-root rules documented in `analysis/13`.
- Resource impact: no new persistent database/timer/process; journal/snapshot/previous backups are bounded existing protocol files; recovery holds only bounded local file work and existing Policy Coordinator/backend calls. Metrics: ARM64 binary 13,435,040 bytes; APK 16,015,105 bytes (installed-size 43,566,860 includes existing pinned Xray 30,015,648 bytes). AX3000T CPU/RAM/flash peak during install/rotation/operation remains target verification; no claim from host/SDK build.
- Compatibility: built with exact project SDK OpenWrt 25.12.6 mediatek-filogic GCC 14.3.0 musl and `CGO_ENABLED=0`; package arch `aarch64_cortex-a53`. Target runtime compatibility and Xray/nft/TPROXY behavior remain NOT TESTED.

## 15. Remaining Minor/Informational risks

- Target hardware, kernel nftables, real Xray listener/socket ownership, D-54/D-56 target behavior, real router-originated/LAN traffic and VPN egress remain unverified until a separately authorized target task.
- WSL2/Windows environment-dependent daemon startup failures remain baseline limitations (Section 9); they are not product regressions but must be accounted for in target/CI interpretation.
- Offline tests fake selected Xray/Policy Manager boundaries while keeping Transaction Manager, Storage, config candidate, API and Policy Coordinator logic real; kernel interaction is covered only by existing policy tests and target plan.
- The unresolved Task 214 primary-PC Internet incident remains disclosed and unverified; target testing must avoid primary PC/household devices.
- Pre-deployment package lifecycle behavior (fresh install/upgrade/removal/crontab hooks) is inherited from the existing package contract and not exercised on a router in this task.
- No Critical or Major defect is known within Task 224 scope; independent audit is still required before any target operation.

## 16. Commit list, push result and verified remote SHA

Task 224 commits on existing `work`:

1. `ab4ffb210a4e32a4ed846111bb027559c26340de` — Correct Task 223 transaction audit findings M-01 through M-04 (implementation, tests, API/ACL/ubus, docs not yet).
2. `7f538581fccd94ef793e45093181eb9d8e71df5b` — Check diagnostic runtime snapshot after daemon shutdown in Task 224 test (test-only correction; exact code commit built for artifacts).
3. `418425d6c3f356462d6880763fe8e4258a45a307` — Documentation, normative consistency, `AGENTS.md`, `ROADMAP.md`, Task 223 correction notice and this report. Follow-up report-metadata addendum records this SHA after publication; the addendum changes only this report and the final `origin/work` tip is verified after push.

Push result: each commit was pushed with normal fast-forward `git push origin work` to `https://github.com/vvidomina/vpn-manager-openwrt.git`; no force-push, reset, rebase, amend or history rewrite. Verified remote `origin/work` equals the final local `work` tip after publication; `main` / `origin/main` remain `4ce3471c5468049f7b92ef388629e0520783b4af`.

## 17. Confirmation that `main` was not changed and no router operation was performed

`main` and `origin/main` were not modified and equal `4ce3471c5468049f7b92ef388629e0520783b4af` before and after Task 224. Work stayed on the existing `work` branch; no merge to `main` occurred.

No router operation was performed: no SSH to the router, no package installation/removal/upgrade, no service start/stop/restart, no reboot, no UCI/firewall/nftables/routing/DNS/Flow Offload/interception change, no router VPN activation, no Samsung/ADB tests, no home-network test traffic, no conntrack manipulation and no primary-PC/household traffic generation. WSL2 and the SDK were used only for isolated build/test verification.

Final status (original completion note, superseded by the corrective addendum in Section 18): `PASS — Task224 implementation and offline pre-deployment checks complete; ready for independent audit.`

## 18. Corrective addendum (2026-12-29) — M-03 post-start recovery and M-06 target-test safety preflight

### 18.1 Original audit findings

Independent audit of Task 224 confirmed M-01, M-02 and M-04 but found two remaining Major issues. **M-03 (post-start lifecycle):** when final `ReconcileRuntime` failed after `Core.Start` had already started registered components (including the VPN component), `Core.RecoveryFail` withdrew readiness but left `Core.running=true` and the started component set owned; `RetryStart` then refused because `running && len(started)>0`, so explicit same-daemon recovery could never complete. **M-06 (target-test safety):** the target-test plan named Samsung SM-A500F as the only permitted test-traffic device but omitted the mandatory owner precondition to move, re-read, verify and record every other device as `Always DIRECT` before every individual scenario and to abort if any device cannot be moved or verified.

### 18.2 Root cause (M-03)

Production call order before this correction: `main.runWithOptions` registered components and ubus, then called `startCore` → `Core.Start` (component starts in registration order, including Transaction Manager `Start` and VPN component `Start` with protective fallback → Xray start → Capture), then published readiness, then `main` called `txnMgr.ReconcileRuntime` as a separate post-Start call. On failure `failRecoveryLocked` wrote `recovery_failed` and `OnRecoveryFailed` called `Core.RecoveryFail`, which set `recoveryBlock`, `ready=false` and published DEGRADED but did not stop components, clear `Core.started` or define a retry path. `configRecover` then called `Recover` → `Core.RetryStart`; `RetryStart` called `start(ctx, true)`, which refused `running` daemons with any `started` components or readiness. Readiness had also already been published before reconciliation, and the separate live call retried reconciliation outside the controlled lifecycle. The VPN component's `Stop` removes policy before stopping Xray, so blindly stopping it after failure would be unsafe (possible loss of protective/Capture policy) and could create an implicit DIRECT interval.

### 18.3 Chosen lifecycle design

Core owns a final startup step through optional `core.StartupFinalizer` (`FinalizeStartup`). Transaction Manager implements it by calling `ReconcileRuntime`; Core invokes finalizers after all registered components start and **before** operational readiness is published. On finalization failure Core retains `running=true` and all started components (no Stop/cleanup), records `startupPending`, withdraws readiness, publishes DEGRADED via `RecoveryFail` and keeps management-plane access. Explicit `Core.RetryStart` detects this post-start pending state and retries only finalization against the existing started component set, never calling component `Start` again; it publishes readiness only after finalization succeeds. Pre-start failures keep existing behavior (`RetryStart` resumes full startup only when no components are owned). `main.go` no longer performs a separate post-Start reconciliation, so no implicit second attempt exists. S-5 remains unchanged: one automatic attempt per daemon start, no loop, explicit admin `Recover` or new daemon start for retry. Explicit recovery with the fault still present fails closed and preserves state; with the fault removed it succeeds in the same daemon process; normal shutdown still stops components in reverse order and releases policy/Xray ownership through existing lifecycle paths.

### 18.4 Implementation summary

- `internal/core/core.go`: added `StartupFinalizer`, core startup finalization before readiness, panic-safe finalizer invocation, `startupPending` post-start retry path in `RetryStart`, finalization-only retry preserving ownership/readiness gating; Russian comments in the touched file converted to English.
- `internal/txn/recovery.go`: added `FinalizeStartup` delegating to existing `ReconcileRuntime`; recovery logic M-01/M-02 unchanged.
- `cmd/vpnmand/main.go`: removed standalone post-Start `ReconcileRuntime`; startup finalization now occurs only inside Core lifecycle. Existing `OnRecoveryFailed: c.RecoveryFail` wiring unchanged.
- `internal/api/config.go`: existing admin-only `config.recover` sequence `Recover` → `RetryStart` (if not ready) → `ReconcileRuntime` retained; post-start `RetryStart` now completes finalization safely and the following `ReconcileRuntime` is an idempotent no-op after success.
- `AGENTS.md`: added permanent per-scenario router network-test safety preflight in §5.
- `analysis/11`, `12`, `14`, `52`, `17`, `23`, `ROADMAP.md`: documented lifecycle/finalizer behavior, traceability, test rows and unresolved acceptance status.

### 18.5 Test evidence (host/WSL2; target NOT TESTED)

- `internal/core/core_startup_gate_test.go`: `TestStartupFinalizerFailureRetainsOwnershipAndExplicitRetryResumes` (finalizer failure → DEGRADED/no readiness/journal not applicable here/generic Degrade and SetIntent blocked/submit refused; failed retry no duplicate Start; canceled retry; success retry no duplicate Start and readiness only then; shutdown releases ownership), `TestStartupFinalizerSuccessPrecedesReadiness`, `TestStartupFinalizerPanicAndStopFailureRetainOwnership` (panic boundary and failed Stop ownership retention/retry).
- `cmd/vpnmand/task224_recovery_lifecycle_test.go`: `TestTask224PostStartReconcileFailureRecoversInSameDaemon` — real Core + real Transaction Manager + production `vpnComponent` lifecycle + real Storage + real `api.Service` `config.recover` path with controlled Xray/kernel policy boundaries. Reproduces crash at `after_P6`, automatic recovery + production VPN startup (fallback → Xray start → Capture) completed, then injected post-start reconciliation failure. Verifies exactly one component startup, journal `recovery_failed` attempt 1, Core not ready/DEGRADED, diagnostic `vpnmanager.status` API available, protective Capture policy retained with no Remove/DIRECT, explicit recovery failure with fault present (attempt 2, no duplicate starts/removes), explicit recovery success after fault removal in same daemon (attempt 3, readiness only after finalization, no duplicate Start/Apply), repeated Recover idempotent without S-5 bypass, health OK after recovery, clean shutdown removing policy and stopping Xray once.
- Existing M-01/M-02/M-04, pre-start Core gate, daemon ubus diagnostic, API/ACL and policy tests remain passing. Exact commands/results are recorded in Section 18.8.

### 18.6 Updated target-test preflight (M-06)

See Section 13.6 and `AGENTS.md` §5. Mandatory before each individual scenario: enumerate all Device Manager records including offline/stale/newly discovered managed records; identify Samsung SM-A500F; request `Always DIRECT` through approved interface for every other device; re-read authoritative state; verify all non-Samsung devices are `Always DIRECT`; record per-device redacted result; confirm Samsung is the only test VPN traffic source; start only when all pass. Abort before traffic on any failure/missing/unknown/contradictory/unverifiable device. Repeat fresh preflight for every separate scenario. No real MAC/household identifiers in Git or reports. No target test executed by this correction.

### 18.7 Remaining limitations and status

Original Task 224 evidence remains historical (Sections 1–17). This correction is implemented and host/WSL2 verified only; target hardware, real kernel networking, real Xray process and target traffic remain NOT TESTED. WSL2/Windows environment baseline failures remain as documented in Section 9. No Critical or Major defect is known in the corrective scope; independent audit is required and Task 224 remains unaccepted and not merged to `main`.

### 18.8 Exact corrective verification commands and results

All commands ran on branch `work`; source commit built: `99e64aa84f3e971200f7737da137e027fdc528e0`.

| Check | Exact command / environment | Result |
|---|---|---|
| Formatting/build/vet | Windows Git Bash: `gofmt -l internal/core internal/txn cmd/vpnmand`; `go build ./...`; `go vet ./...` | PASS; no gofmt files; build/vet clean |
| Focused internal suites | Windows: `go test ./internal/...` | PASS for all internal packages |
| Focused Core/daemon tests | Windows: `go test ./cmd/vpnmand -run 'TestStartupFinalizer|TestTask224PostStartReconcileFailureRecoversInSameDaemon|TestTask224RecoveryGateKeepsDiagnosticDaemonAndUbusAvailable|TestPolicyMutationBoundaryRefusesBeforeAnyPersistenceOrRuntimeChange|TestVPNComponent' -count=1` | PASS |
| Full Windows suite | Windows: `go test ./...` | Internal packages PASS; `cmd/vpnmand` has 4 known Windows flock/environment baseline failures: `TestFirstStartPublishesSettings`, `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204EmptyUbusWithDisabledIntentPreservesDiagnosticStartup`; not product regressions |
| Full WSL2 suite | WSL2 Ubuntu 24.04, `/home/user/t224-verify` at `99e64aa`: `go vet ./...`; `go test ./...` | PASS for all internal packages; `cmd/vpnmand` has 3 documented environment baseline failures: `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown`; all Task 224 tests PASS |
| WSL2 race targeted | WSL2: `go test -race ./internal/core ./internal/txn ./internal/api ./internal/policy ./cmd/vpnmand -run "TestStartupFinalizer|TestTask224PostStartReconcileFailureRecoversInSameDaemon|TestCoreRecoveryGate|TestPolicyMutationBoundary|TestPolicyMutationBoundaryRefusesBeforeAnyPersistenceOrRuntimeChange|TestC01SharedMutationLockSerializesDeviceModeAndUDP|TestTask224RecoveryGateKeepsDiagnosticDaemonAndUbusAvailable|TestConfigRecover|TestRecovery" -count=1` | PASS all listed packages (`internal/policy` no matching tests in filter) |
| WSL2 full affected-package race | WSL2: `go test -race ./internal/core ./internal/txn ./internal/api ./internal/policy -count=1` | PASS |
| ARM64 binary | WSL2: `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build -trimpath -ldflags="-s -w" -o /tmp/task224c-vpnmand-arm64 ./cmd/vpnmand` | PASS; ELF64 ARM aarch64 static stripped, 13,435,040 bytes, SHA-256 `2200adf20b8542398285c24052a238a01c82b8a454ef796ecda94f456507451b` |
| Test Build payload | WSL2: `OUT=/tmp/vpm-testbuild/vpm224c XRAY_BIN=<pinned SDK Xray> sh tools/build-test.sh` | PASS; 17-file payload; `usr/sbin/vpnmand` 13,435,040 bytes SHA-256 `bce8aa48f72de363f944ba04f3b5b7989ac9f4ede2501d9493491e7867e7c336`; Xray pinned SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` unchanged; log `/tmp/t224c-build-test.log` |
| SDK APK | WSL2 SDK `/home/user/toolchains/openwrt-25.12.6/openwrt-sdk-25.12.6-mediatek-filogic_gcc-14.3.0_musl.Linux-x86_64`: payload root backed up `/tmp/t224c-sdk-root-old`, new payload copied to `package/vpnmanager/root`, `make package/vpnmanager/clean package/vpnmanager/compile -j1 V=s` | PASS; `bin/packages/aarch64_cortex-a53/base/vpnmanager-0.2.0-r3.apk`, 16,017,342 bytes, SHA-256 `ebacce97692335e0bf2820d507ed667af561eb7fc18e8240e3e7d1e09d5e2202`; log `/tmp/t224c-sdk.log`; `apk adbdump`: name `vpnmanager`, version `0.2.0-r3`, arch `aarch64_cortex-a53`, installed-size `43,566,860`, package-owned `usr/sbin/vpnmand` (no `vpmtestctl`) |
| Payload scan | WSL2: `grep -rEn` IPv4/credential/protocol patterns over Test Build root (excluding binaries) plus binary/payload review | PASS; only existing placeholder protocol scheme text in `subscriptions.js`; no VPS IP, credential, private key or real household identifier found |
| Diff/secret scan | Windows: `git diff --check`; staged diff and new files scanned for IPv4/VPS/credential/protocol patterns | PASS; clean |

Note: the `TestTask224RecoveryGateKeepsDiagnosticDaemonAndUbusAvailable` test had a scheduler-dependent immediate log check exposed under `-race`; commit `99e64aa` replaced it with a bounded wait for the same assertion. No product behavior changed in that commit.

### 18.9 Corrective commits and Git state

- `14f2585c7edf2ada22a52a9b0e43521b59ba9a0e` — Correct Task 224 post-start recovery lifecycle and test preflight (implementation, tests, `AGENTS.md`, normative docs, report addendum).
- `99e64aa84f3e971200f7737da137e027fdc528e0` — Wait for diagnostic startup log under race test scheduling (test-only correction; exact code commit built and WSL2 verified).
- Branch `work`; pushed with normal fast-forward `git push origin work`; `origin/work` equals final local `work` tip at verification. `main` and `origin/main` remain `4ce3471c5468049f7b92ef388629e0520783b4af`; no merge to `main`, no force-push/reset/rebase/amend/history rewrite.
- No router operation or target test was performed in this corrective continuation.

Corrective status: `READY FOR INDEPENDENT AUDIT` (Task 224 is not accepted by this report; owner acceptance remains separate).

## 19. Corrective addendum (2026-12-29) — M-07 Core lifecycle synchronization

### 19.1 Original audit finding

Independent audit of Task 224 commit `410625e0210abea8b96b3ee928ac53770da0175f` found Major finding M-07: `Core.Start`, `Core.RetryStart`, startup finalization and `Core.Stop` could concurrently manipulate component ownership and publish contradictory lifecycle states. In the reviewed code, `retryFinalization` published readiness and cleared recovery diagnostics without a lifecycle-wide synchronization primitive, so a finalizer running after shutdown started could overwrite the stopped state. `main` also stopped Core before draining the ubus transport, so active recovery handlers were not guaranteed to finish before component cleanup.

### 19.2 Root cause and interleaving

Shared state involved: `running`, `ready`, `startupPending`, `recoveryBlock`, `started`, `currentLife`, `shuttingDown`, daemon context cancellation, state-store publication and component ownership. `start()` acquired `c.mu` only for short flag transitions, then ran component starts and finalizers without holding it. `Stop()` set `running=false`, `ready=false`, `startupPending=false`, then called `closeStarted` without excluding an in-flight finalizer. Therefore:

1. daemon cancellation/startup finalization in progress;
2. administrator `config.recover` invokes `RetryStart` → `retryFinalization`;
3. finalizer reconciles runtime;
4. daemon shutdown starts and `Stop` publishes stopped state;
5. finalizer returns and publishes success or DEGRADED after Stop.

No single primitive serialized these paths. A generation token alone could not stop component cleanup during finalization; a plain mutex alone could not bound shutdown when a finalizer ignored cancellation.

### 19.3 Chosen lifecycle synchronization design

Core now owns an explicit lifecycle operation handle (`lifeHandle`) with a per-operation generation, cancellation function and completion channel. `beginLife` installs the handle as `currentLife`, cancels any previous handle, and returns it. `endLife` clears it and closes completion. `waitForLife` bounds waiting on a previous handle.

- `Start` and `RetryStart` enter through `beginLife("start")`, wait for any previous operation, then run. They refuse while shutdown has superseded the lifecycle.
- `Stop` sets `shuttingDown`, cancels the active handle, waits bounded for its completion, then enters `beginLife("stop")` and performs cleanup. On timeout it preserves ownership and publishes degraded cleanup-incomplete state instead of a false clean state.
- `runStartupFinalizers` and `retryFinalization` check `shuttingDown` and `currentLife != h` before and after finalization and before every state publication. A stale finalizer cannot publish readiness, clear recovery diagnostics or overwrite stopped state.
- Context cancellation is checked at finalizer boundaries and immediately before publication; it supplements, but does not replace, the lifecycle handle.
- `c.mu` is never held across component calls, Transaction Manager calls, state-store I/O or callbacks. The lifecycle handle serializes lifecycle ownership; `c.mu` protects only fields.
- Repeated Stop after successful cleanup is idempotent. Repeated Stop after failed or incomplete cleanup retries cleanup and preserves ownership.
- `main` now drains the ubus transport before `Core.Stop`, so active recovery handlers complete or cancel before component cleanup. ubus shutdown draining remains bounded by `ubusShutdownTimeout`.

### 19.4 Requirements traceability (M-07)

- M-07: Core RetryStart/Stop lifecycle race eliminated by handle cancellation/completion plus stale publication guards.
- M-03: post-start reconciliation failure remains DEGRADED, retains component ownership and permits explicit same-daemon recovery when shutdown has not superseded it.
- S-5: no automatic retry loop; explicit recovery or new daemon start remains the retry boundary.
- Management-plane availability: diagnostics and administrative recovery remain available while recovery is unresolved, until shutdown supersedes them.
- Startup readiness: readiness published only after all startup finalizers succeed for the current lifecycle.
- Shutdown safety: no component is stopped concurrently with a finalizer that still owns or inspects it.
- State consistency: stopped lifecycle cannot be overwritten by an obsolete recovery result.
- M-06: per-scenario Always DIRECT preflight remains documented and unchanged.

### 19.5 Tests added

`internal/core/core_lifecycle_race_test.go` (deterministic, channel/barrier based, no sleeps as primary synchronization):

- `TestCoreLifecycleStopSupersedesBlockedRetryFinalization` — RetryStart enters finalizer and blocks; Stop begins before finalizer returns; finalizer succeeds after shutdown requested; success is discarded; no readiness; component stopped once.
- `TestCoreLifecycleStopSupersedesBlockedRetryFinalizationWithError` — error finalizer result after shutdown does not overwrite stopped state.
- `TestCoreLifecycleStopTimeoutWhileFinalizerUnresponsive` — Stop reaches configured timeout while finalizer unresponsive; no component Stop; ownership retained.
- `TestCoreLifecycleStartRacingStop` — initial Start racing Stop.
- `TestCoreLifecycleCanceledContextDuringFinalization` — context canceled while finalizer boundary is reached.
- `TestCoreLifecycleRepeatedStopAfterSuccessfulCleanup` — idempotent repeated Stop.
- `TestCoreLifecycleRepeatedStopAfterFailedCleanup` — retry after failed/incomplete cleanup.
- `TestCoreLifecycleExplicitRecoveryWithoutShutdown` — ordinary post-start recovery succeeds when shutdown has not superseded it.
- `TestCoreLifecycleNoDuplicateStartDuringRecovery` — no duplicate component Start during recovery.

Existing `core_startup_gate_test.go` and production-composition `task224_recovery_lifecycle_test.go` remain passing.

### 19.6 Verification (host/WSL2; target NOT TESTED)

- Windows: `gofmt`, `go build ./...`, `go vet ./...` PASS; `go test ./internal/core/` PASS; `go test ./cmd/vpnmand/ -run TestTask224` PASS.
- WSL2: `go test ./...` internal packages PASS; `cmd/vpnmand` has the same three documented environment baseline failures (`TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown`); Task 224 tests PASS.
- WSL2 race: `go test -race ./internal/core/ ./internal/txn/ ./internal/api/ ./internal/ubus/ ./cmd/vpnmand/` PASS.
- No router operation or target test was performed.

### 19.7 Git

This corrective continuation is committed on existing `work` and pushed with normal fast-forward. `main` and `origin/main` remain unchanged. Task 224 remains unaccepted pending independent audit; owner acceptance is separate.

## 20. Corrective addendum (2026-12-29) — M-07-R1 lifecycle admission, shutdown ownership and publication ordering

### 20.1 Confirmed audit findings at `f6306e6`

Independent audit of commit `f6306e6cb19adefe3c53fa707ef2b66d2869050e` confirmed **M-07-R1**: `Core.Stop` cleared `shuttingDown` before calling `closeStarted`, so a new `Start`/`RetryStart` could enter during component cleanup, replace the lifecycle handle and cancel the active Stop context. `beginLife` checked admission and installed a new handle in separate critical sections, leaving an admission/installation race. The cancellation test canceled before proving the finalizer was entered and contained an empty conditional. There was no deterministic StateStore publication-versus-shutdown race test.

### 20.2 Root cause and corrected lifecycle protocol

Shared lifecycle state remained protected by `c.mu`, but lifecycle ownership was split between a replaceable handle and a boolean gate that was cleared too early. The correction separates start/retry work ownership from stop ownership:

- `currentLife` is the single active Start or RetryStart work handle. A new Start or RetryStart is admitted only when no shutdown owns the lifecycle and no work handle is active; admission is refused atomically rather than superseding an active operation.
- `stopLife` is the single active Stop handle. Stop admission atomically sets `shuttingDown`/`shutdownIncomplete` and installs `stopLife`. A concurrent Stop waits on the active `stopLife.done`; it never replaces or cancels the active Stop and never duplicates cleanup.
- Stop cancels and waits (bounded by the existing stop timeout) for the active work handle before touching components. It keeps `shuttingDown` true through cleanup and terminal publication. A stale finalizer checks both `shuttingDown` and `currentLife == h` and cannot publish READY or clear recovery diagnostics.
- After successful cleanup and publication of the stopped snapshot, Stop clears the gate and resets per-lifecycle recovery state. After cleanup failure or timeout, `shuttingDown`/`shutdownIncomplete` and component ownership remain; Start/RetryStart are refused with a cleanup-incomplete diagnostic, and a later Stop retries the remaining owned components.
- `main` keeps the existing ubus drain before `Core.Stop`; no ubus contract change was needed.

### 20.3 Allowed lifecycle transitions

| From | Event | Result |
|---|---|---|
| idle | Start | components start in order; finalizers run; READY only after success |
| startup | finalizer failure | running with retained components, `startupPending`, DEGRADED/not ready; explicit RetryStart only |
| startup | Stop | cancel/wait work; cleanup owned components; terminal stopped state or retained cleanup failure |
| pending finalization | RetryStart | finalization-only retry; no duplicate component Start |
| pending finalization | Stop | cancel/wait finalizer; then cleanup and terminal state |
| cleanup | Start/RetryStart | refused atomically; cannot cancel active Stop |
| cleanup | concurrent Stop | waits for active Stop result; no duplicate cleanup |
| cleanup failure | Stop | retries only still-owned components |
| shutdown timeout | Start/RetryStart | refused; timeout degraded state and ownership retained; later Stop may complete cleanup |
| stopped (successful Stop) | Start | allowed as a fresh lifecycle; per-lifecycle recovery state is reset |

### 20.4 State publication ordering

All Core StateStore writes are serialized by a publication token. Lifecycle writes run through a guard that executes under `c.mu` and are rechecked after `state.Set` returns. Stop timeout/failure records an authoritative pending shutdown snapshot. If a stale publication is blocked inside `state.Set` when shutdown times out, the token holder observes the pending snapshot before releasing the token and writes the authoritative shutdown state, so the stale operation cannot leave READY or overwrite the timeout state. Stop terminal publication waits for the token within its context; if blocked, it records the terminal snapshot as pending and the current token holder publishes it. The ordering guarantee is: lifecycle ownership/mutation and shutdown gate under `c.mu`, then serialized StateStore publication, then readiness mutation only while the lifecycle guard still holds; terminal shutdown publication is the last authoritative write for that lifecycle.

Context cancellation is respected for explicit RetryStart and Stop synchronization without replacing lifecycle ownership: an already-canceled daemon context still permits the established immediate-start diagnostic/disabled startup publication contract, while a canceled in-progress RetryStart does not publish readiness and preserves the existing degraded reason. Stop uses cancellation plus bounded wait and lifecycle ownership to prevent stale results.

### 20.5 Files changed

- `internal/core/core.go` — separated `stopLife` from `currentLife`; atomic admission; shutdown gate retained through cleanup/terminal state; concurrent Stop wait; timeout/failure ownership retention; serialized guarded publication and pending authoritative repair; cancellation and stale-publication guards. No API/ubus/contract change.
- `internal/core/core_lifecycle_race_test.go` — rewritten deterministic lifecycle tests with concurrency-safe component barriers and a blocking StateStore test double.
- `internal/core/core_startup_gate_test.go` — existing behavior preserved and still passing.
- `analysis/233-phase6-task224-task223-audit-corrections.md`, `analysis/11`, `analysis/17`, `analysis/20`, `ROADMAP.md` — this addendum, lifecycle/traceability/state-machine clarifications and status.

`cmd/vpnmand/main.go` was inspected again; the existing ubus drain before `Core.Stop` remains correct and was not changed.

### 20.6 New/updated tests and risk mapping

| Test | Risk covered |
|---|---|
| `TestCoreLifecycleStartDuringComponentCleanup` | Start cannot enter, cancel Stop or duplicate cleanup during component Stop; fresh Start works after completed Stop |
| `TestCoreLifecycleRetryStartDuringComponentCleanup` | RetryStart cannot enter or replace active shutdown during cleanup |
| `TestCoreLifecycleConcurrentRepeatedStop` | Second Stop waits/times out without canceling first Stop; concurrent successful Stop has no duplicate cleanup |
| `TestCoreLifecycleCleanupFailure` | Failed component cleanup retains ownership, publishes degraded state, rejects Start with cleanup diagnostic and retries only failed Stop |
| `TestCoreLifecycleShutdownTimeoutWhileFinalizerUnresponsive` | Bounded Stop timeout, retained ownership, authoritative degraded timeout state, late finalizer cannot overwrite state, later Stop completes cleanup |
| `TestCoreLifecycleCleanupTimeoutRetainsOwnership` | Bounded per-component cleanup timeout retains ownership and allows retry |
| `TestCoreLifecycleStatePublicationRaceAtShutdownTimeout` | Blocked finalization StateStore publication is repaired to authoritative timeout state; stale finalizer leaves no READY and cannot overwrite shutdown |
| `TestCoreLifecycleCanceledContextDuringFinalization` | Finalizer proven entered and blocked before cancellation; canceled retry fails, preserves ownership and existing degraded reason, no stale readiness/publication, later recovery succeeds without duplicate Start |
| `TestCoreLifecycleStartRacingStop` | Initial Start racing Stop is superseded safely |
| `TestCoreLifecycleStopSupersedesBlockedRetryFinalization` / `...WithError` | Late finalizer success and error after shutdown cannot publish stale READY/DEGRADED or overwrite stopped state |
| `TestCoreLifecycleStartWithAlreadyCanceledContextStillPublishes` | Preserves established daemon immediate-stop/diagnostic startup behavior while explicit retry cancellation is guarded |
| `TestCoreLifecycleRepeatedStopAfterSuccessfulCleanup` | Idempotent repeated Stop |
| `TestCoreLifecycleExplicitRecoveryWithoutShutdown` / `TestCoreLifecycleNoDuplicateStartDuringRecovery` | M-03 same-daemon recovery and no duplicate component Start |

### 20.7 Verification evidence (host/WSL2; target NOT TESTED)

Starting audited base: `f6306e6cb19adefe3c53fa707ef2b66d2869050e`. Implementation commits on existing `work`: `fe5d590b9abbc463003949ca2c53f2bb9c847c19`, `fb8fdd60a2250e47bceac69d721f4fd1b623690e`, `c396a39fe36cd04e8b2bb0004ad53e67c31e5b9c`.

| Check | Command / environment | Result |
|---|---|---|
| Formatting, vet, build | Windows Git Bash: `gofmt -l internal/core cmd/vpnmand`; `go vet ./...`; `go build ./...` | PASS; no gofmt files; vet/build clean |
| Windows internal suite | Windows: `go test ./internal/... -count=1` | PASS all internal packages |
| Repeated lifecycle tests | Windows: `go test ./internal/core/ -run 'TestCoreLifecycle' -count=10`; `go test ./internal/core/ -count=1` | PASS |
| Task224 daemon composition | Windows: `go test ./cmd/vpnmand/ -run 'TestTask224|TestStartupFinalizer' -count=1` | PASS |
| WSL2 internal suite | WSL2 Ubuntu 24.04, Go 1.27.5 at `c396a39`: `go vet ./...`; `go test ./internal/... -count=1` | PASS all internal packages |
| WSL2 race affected packages | WSL2: `go test -race ./internal/core ./internal/state ./internal/txn ./internal/api ./internal/ubus -count=1` | PASS, no race reports |
| WSL2 race daemon composition | WSL2: `go test -race ./cmd/vpnmand -run 'TestTask224|TestStartupFinalizer' -count=1` | PASS no race reports |
| WSL2 full daemon suite | WSL2: `go test ./cmd/vpnmand -count=1` | Only the three documented environment baseline failures: `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown/enabled` (missing `br-lan`/root nft/Flow Offload capability); all Task224 tests PASS |
| ARM64 cross-build | WSL2: `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build -trimpath -ldflags="-s -w" -o ... ./cmd/vpnmand` | PASS; ELF64 ARM aarch64 static stripped, 13,435,040 bytes, SHA-256 `4745a75702bdd51efcc12186c572cf651db0b8072504a5143e3fc7e7e6aa0f5e`; artifact `/home/user/t224-m07-artifacts/vpnmand-arm64` |
| Test Build payload | WSL2: `OUT=/tmp/vpm-testbuild/t224-m07 XRAY_BIN=/home/user/t223-sdk-backup/root/usr/bin/xray VERSION=0.2.0-r3 sh tools/build-test.sh` | PASS; 17-file payload; `vpnmand` SHA-256 `0516cbbc8e9fa0db6c5e620372f46fcbdb5e2c83abd3b5b2f80e13be9fd4df7d`; pinned Xray SHA-256 unchanged |
| OpenWrt SDK package build | WSL2 SDK 25.12.6 mediatek-filogic: current payload/Makefile staged, `make package/vpnmanager/clean package/vpnmanager/compile -j1 V=s` | PASS; APK 16,025,100 bytes, SHA-256 `7b953e3e149ecbd9998fca94e597a72913d0af10cb8331bdc7701273cf36aeb8`; artifact `/home/user/t224-m07-artifacts/vpnmanager-0.2.0-r3.apk`; SDK package staging restored from prior backup |
| Diff/secret scan | Windows: `git diff --check`; changed Go files scanned for IPv4/VPS patterns | PASS; no VPS IP or secret introduced |

ARM64 and SDK builds verify compilation/package construction only; they do not establish Xiaomi AX3000T hardware runtime compatibility. No router operation, package installation/removal, service change, firewall/routing/DNS change or target network test was performed.

### 20.8 Remaining limitations and status

WSL2 full `cmd/vpnmand` retains the documented three environment-dependent failures; no failures were skipped or weakened. Target behavior and target traffic remain NOT TESTED. WSL2 `/tmp` was cleaned during verification, so final artifacts are retained under `/home/user/t224-m07-artifacts/`.

Corrective status: `READY FOR INDEPENDENT AUDIT` on existing `work`; Task 224 is not accepted by this report and Phase 6 acceptance is not claimed. `main` was not changed and no router operation was performed.

## 21. Corrective addendum (2026-12-29) — M-07-R2 delayed component Start and M-07-R3 canceled RetryStart publication

### 21.1 Confirmed audit findings at `cb4ba97`

Independent audit of commit `cb4ba971cb883018795eb6b67e819c78f1db0f1b` confirmed two further Major issues after M-07-R1:

- **M-07-R2:** `Core.Start` recorded a component after `safeStart` returned success and proceeded to the next component without a lifecycle-ownership check. A component that ignored cancellation or completed late could therefore allow a displaced startup operation to initiate subsequent component side effects. Ownership of a component that actually started was recorded, but late completion was not bounded before the next component.
- **M-07-R3:** explicit `RetryStart` checked its context before publication, but publication waited and wrote using a non-cancellable path. A RetryStart canceled while StateStore publication was blocked could still complete publication and leave READY. The publication guard established lifecycle ownership but did not independently establish that RetryStart remained authorized to publish after cancellation.

### 21.2 Root cause and corrected handling

Lifecycle ownership and operation cancellation are separate events. `Stop` cancels a startup operation, but context cancellation does not forcibly terminate a Go component method. Therefore:

- `Core.Start` now checks the lifecycle guard before each `safeStart` and again after a successful component Start. A displaced or shutting-down operation records ownership of the component that actually started, then returns `errLifecycleStale` instead of initiating the next component. `endLife` closes the handle, so a waiting or later `Stop` can coordinate with and clean the late-started component.
- `Core.retryFinalization` now treats cancellation as fatal to readiness publication at every boundary: before finalization, after finalization, while waiting for publication, during `StateStore.Set`, and immediately after publication returns. A canceled RetryStart sets `startupPending=true`, `ready=false`, preserves the recovery block and existing degraded reason, and does not clear ownership.
- Because `StateStore.Set` may already have completed with READY before cancellation is observed, `repairCanceledRetryState` publishes the authoritative degraded recovery-required snapshot after the original publication, but only while the same lifecycle operation still owns the transition and shutdown has not superseded it. If shutdown or a newer lifecycle owner has taken over, the repair is skipped and the authoritative owner retains state.
- The guard-false path in `publishGuarded` no longer invents a shutting-down snapshot for a merely displaced or canceled operation; it writes the shutdown snapshot only when shutdown is actually in progress. Pending authoritative snapshots continue to be flushed first.
- The established diagnostic startup contract is preserved: initial daemon startup with an already-canceled caller context still publishes diagnostic startup state through the non-cancellable publication path. Only explicit RetryStart publication is cancellation-aware.

### 21.3 Files changed

- `internal/core/core.go` — delayed-Start guard in the startup loop; cancellation-aware RetryStart publication and repair; guard-false publication refinement.
- `internal/core/core_lifecycle_race_test.go` — deterministic delayed-Start and canceled-publication tests; race-safe component Start blocking fields; blocking StateStore `onSet` hook.
- `analysis/11-stage2-component-contracts.md`, `analysis/17-requirements-matrix.md`, `analysis/20-state-machines.md`, `ROADMAP.md`, this report Section 21 — contract, traceability, state-machine and status updates.

`cmd/vpnmand/main.go` was not changed; the existing ubus drain before `Core.Stop` remains correct.

### 21.4 Tests added

| Test | Risk covered |
|---|---|
| `TestCoreLifecycleDelayedComponentStartAfterStopTimeout` | First component Start blocks, Stop reaches timeout, delayed Start returns success, second component is not started, first component remains owned, no READY, later Stop cleans exactly once |
| `TestCoreLifecycleDelayedComponentStartErrorAfterStopTimeout` (corrected in Section 21.6) | First component succeeds, second Start blocks and returns its injected error only after the typed Stop timeout is observed, third sentinel is not started, first component remains owned, authoritative timeout state is not overwritten, later Stop cleans exactly once |
| `TestCoreLifecycleRetryStartCancellationDuringPublication` | StateStore.Set blocked, RetryStart canceled, publication repaired to degraded recovery-required, no READY, subsequent fresh RetryStart recovers |
| `TestCoreLifecycleRetryStartCancellationImmediatelyAfterPublication` | Cancellation as Set completes does not leave READY and is repaired |
| `TestCoreLifecycleCanceledContextDuringFinalization` | Cancellation during finalization remains guarded and repairable |
| Existing M-07-R1 tests | Admission, concurrent Stop, cleanup failure/timeout, stale publication and late finalizer behavior remain covered |

### 21.5 Verification evidence (host/WSL2; target NOT TESTED)

Implementation base for this correction: `cb4ba971cb883018795eb6b67e819c78f1db0f1b`.

| Check | Command / environment | Result |
|---|---|---|
| Formatting, vet, build | Windows Git Bash: `gofmt -w internal/core/core.go internal/core/core_lifecycle_race_test.go`; `go vet ./...`; `go build ./...` | PASS; vet/build clean |
| Windows Core suite | Windows: `go test ./internal/core/ -count=1` | PASS |
| Windows race (via WSL2 mount) | WSL2: `go test -race ./internal/core/ -count=1` | PASS, no race reports |
| WSL2 Core suite | WSL2 Ubuntu 24.04, Go 1.27.5: `go test ./internal/core/ -count=1` | PASS |
| WSL2 race Core | WSL2: `go test -race ./internal/core/ -count=1` | PASS, no race reports |
| Documentation checks | `git diff --check`; scan changed docs for IPv4/VPS patterns | PASS; no VPS IP or secret introduced |

ARM64 and SDK artifacts from the previous M-07-R1 correction remain valid for that code state; this correction additionally changes only `internal/core/core.go` and tests/docs. A fresh ARM64/SDK build is not claimed for this final diff until it is run if required by audit.

Task 224 remains unaccepted pending independent audit and explicit owner acceptance. Phase 6 is not accepted. No router operation, package installation/removal, service change, firewall/routing/DNS change or target network test was performed.

### 21.6 Corrective continuation (2026-12-29) — delayed failing Start timeout evidence and authoritative shutdown snapshot

#### 21.6.1 Evidence defect and corrected test

Independent audit of `b78ac92ab1278e327972900f13b8d043a7d1f207` found a Major evidence defect in `TestCoreLifecycleDelayedComponentStartErrorAfterStopTimeout`: the test released the blocked component as soon as the shutdown gate was set, before the first `Stop` returned. It also made the first component itself fail, so it did not prove that Stop timed out before the delayed Start error or that a previously successful component remained owned and was later cleaned by shutdown.

The corrected test uses three registered components:

- `first`: Start succeeds and becomes owned by Core.
- `second`: Start blocks at a deterministic barrier and returns a known injected error only after the test releases it.
- `third`: sentinel proving that no later component starts after lifecycle displacement.

Corrected deterministic sequence:

1. `Start` runs asynchronously and reaches the blocked `second` Start; `first` has already started successfully.
2. `Stop` runs asynchronously with the configured 100 ms stop timeout.
3. The test receives the first `Stop` result while `second` is still blocked and asserts `VM_ERR_TIMEOUT` through `vmerrors.Is`.
4. Before releasing `second`, the test asserts `first` starts=1/stops=0, `second` starts=1/stops=0, `third` starts=0, `first` is the sole owned component in `c.started`, `shuttingDown=true`, `shutdownIncomplete=true`, `running=false`, no READY, and the StateStore holds `DEGRADED` with the shutdown-timeout reason.
5. Only then the barrier is released. The original `Start` returns the injected error through wrapping; `errors.Is` proves the injected error is preserved.
6. After the delayed error, the test asserts `first` was not stopped, `third` did not start, `first` remains the sole owned component, shutdown remains authoritative and incomplete, Core is not READY, and the StateStore still holds the shutdown-timeout state.
7. A later `Stop` with a fresh bounded context cleans `first` exactly once. `second` remains starts=1/stops=0 (a component that failed Start was never owned for cleanup), `third` remains 0/0, shutdown flags and ownership clear consistently, and the final StateStore snapshot is `UNKNOWN` with the stopped reason.

The test uses bounded channel waits, a `sync.Once` release and a failure-safe cleanup that releases the blocked goroutine and calls a bounded Stop. No timing-only synchronization is used.

#### 21.6.2 Production defect exposed and fixed

The corrected test failed on its first run because the delayed startup error path called `publishGuarded` after the first Stop had already published the authoritative timeout snapshot. With the shutdown gate active, the guard-false branch wrote a generic `DEGRADED: daemon is shutting down` snapshot over the more specific timeout state. This violated the requirement that a displaced startup must not overwrite authoritative shutdown/degraded state.

Root fix in `internal/core/core.go`: add `shutdownDegraded` to record that an authoritative timeout or cleanup-error snapshot is published for the current shutdown. Set it on Stop timeout and cleanup failure, clear it only when shutdown clears, and skip the generic shutting-down replacement in `publishGuarded` while it is set. This is a minimal production correction inside the approved Core lifecycle scope; no API, ubus, component contract or architecture change was made.

Files changed by this corrective continuation: `internal/core/core.go` (production guard fix), `internal/core/core_lifecycle_race_test.go` (deterministic test and `setStartErr` helper), this Section 21 update and `ROADMAP.md`. All other production code remained unchanged.

#### 21.6.3 Verification (commit `4f1b356dab011ac02ceafc7c744cdc5be5d9d76e`; target NOT TESTED)

Starting base for this continuation: `b78ac92ab1278e327972900f13b8d043a7d1f207`.

| Check | Exact command / environment | Result |
|---|---|---|
| Formatting, focused tests, Core suite, vet, build | Windows Git Bash: `gofmt -w internal/core/core.go internal/core/core_lifecycle_race_test.go`; `go test ./internal/core -run 'TestCoreLifecycleDelayedComponentStartErrorAfterStopTimeout|TestCoreLifecycleDelayedComponentStartAfterStopTimeout' -count=5`; `go test ./internal/core -count=1`; `go vet ./...`; `go build ./...`; `git diff --check` | PASS |
| WSL2 focused and full Core | WSL2 Ubuntu 24.04, Go 1.27.5: `go test ./internal/core -run 'TestCoreLifecycleDelayedComponentStartErrorAfterStopTimeout|TestCoreLifecycleDelayedComponentStartAfterStopTimeout' -count=5`; `go test ./internal/core -count=1` | PASS |
| WSL2 race suite | WSL2: `go test -race ./internal/core ./internal/state ./internal/txn ./internal/api ./internal/ubus -count=1` | PASS; no race reports |
| WSL2 Task 224 daemon composition | WSL2: `go test ./cmd/vpnmand -run 'TestTask224|TestStartupFinalizer' -count=1` | PASS |
| ARM64 cross-build | WSL2: `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build -trimpath -ldflags="-s -w" -o /home/user/t224-final-correction-artifacts/vpnmand-arm64 ./cmd/vpnmand` | PASS; ELF64 ARM aarch64 static stripped, 13,435,040 bytes, SHA-256 `30d2277d1795458c6df8af4caab4d5359ec3bfa565ee27af224b5203f9feb5e9` |
| Test Build payload | WSL2: `XRAY_BIN=/home/user/t220-sdk-backup/root/usr/bin/xray GO=/usr/bin/go OUT=/tmp/vpm-testbuild/t224-error-final tools/build-test.sh` | PASS; pinned Xray SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |
| OpenWrt SDK package build | WSL2 OpenWrt 25.12.6 SDK `mediatek-filogic_gcc-14.3.0_musl.Linux-x86_64`: payload staged into `package/vpnmanager/root`; `make package/vpnmanager/clean package/vpnmanager/compile -j1 V=s`; log `/tmp/t224-error-final-sdk.log` | PASS; APK 16,025,924 bytes, SHA-256 `1c92dd45826f13032564eec4010bac8a35288b0432f882c3fc94ed7d43c402a7`; artifact `/home/user/t224-final-correction-artifacts/vpnmanager-0.2.0-r3.apk` |
| Docs/secret scan | Windows: `git diff --check`; changed/staged files scanned for IPv4/VPS patterns | PASS; no VPS IP or secret introduced |

This Section 21.6 verification supersedes the earlier note in Section 21.5 that fresh ARM64/SDK builds had not yet been run for the final diff. Existing M-07-R1/R2/R3 tests were retained and passed; no test was skipped, weakened, deleted or made less strict. Task 224 remains unaccepted pending independent audit and explicit owner acceptance. Phase 6 is not accepted. Target behavior remains NOT TESTED and no router or network operation was performed.
