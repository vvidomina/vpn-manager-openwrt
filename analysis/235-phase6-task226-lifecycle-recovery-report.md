# Task 226 — Test Build lifecycle safety and Transaction/Xray recovery report (2026-12-29)

## 1. Task and Roadmap status

- Task 224: accepted by the owner. Its acceptance does not accept Phase 6.
- Task 225: owner-supplied target report preserved; its three Major findings are addressed in code by Task 226 C-01/C-02/C-03, but the target report's raw evidence was not independently re-verified. The unexplained `op-4` (`config.apply`) entry remains an open observability/concurrency lead for target review.
- Task 226: implementation, documentation and host/WSL2/race/build verification complete on `work`; awaiting independent review and owner acceptance.
- **Phase 6 remains NOT ACCEPTED.** No router operation, APK build, APK installation, service restart on a router, UCI/firewall/routing/DNS change or target network traffic was performed.

## 2. Git baseline and final state

- Baseline: `work` `227712860a2a44a1efd5ed982aadce850578f93d`; `main` `4ce3471c5468049f7b92ef388629e0520783b4af`; `work` 106 commits ahead of `main`, 0 behind; remote matched local before edits.
- Final branch: `work` only. `main` unchanged (not merged).
- Implementation commits on `work` (all pushed):
  - `d1ecbb65ba9865ae3e79f3d68bc636bd1c64df3b` — Stages A/B/C implementation, docs, regression tests.
  - `6dc25bc4b2f75c5637bc32cf468b4d1acd2371ae` — lock-verification test path and rc.d lifecycle test setup fixes.
  - `923a826b9700fa417c497b8acd748f363289abef` — rc.d lifecycle test directory setup fix.
  - `e360a52` — cron symlink test setup fix.
  - `6092798` — crontab safety preflight before any install changes (found by unblocking the symlink regression scenario).
- The report commit follows these; final remote `work` SHA is verified in the owner-facing summary. No changes committed outside Task 226 files; no unrelated/untracked files discarded.

## 3. Files changed and why

Documentation:
- `AGENTS.md` — rewritten as an operational-rules document, **7,999 characters including whitespace** (≤8,000), with D-57–D-60 permanent owner requirements and preserved security/Git/router/Samsung/VPS/subagent/evidence/stop rules.
- `analysis/14-stage2-decisions.md` — §21 records D-57 version control, D-58 Test Build install/removal, D-59 APK/Test Build separation, D-60 Test Build autostart disabled by default; Task 225 history note.
- `analysis/23-test-plan.md` — Task 226 scenarios 378–385 (no-autostart lifecycle, rc.d ownership, policy residual refusal, firewall reload, I-1/I-2/I-3, artifact separation).
- `analysis/52-runtime-integration-plan.md` — reconciled Test Build/procd/release delivery model, no-autostart wording, rc.d ownership supersession, RC APK clarification and daemon-autostart-vs-VPN-intent distinction (§18).
- `analysis/76-project-build-flags-audit.md` — §14 official APK vs non-APK Test Build artifacts and `PKG_VERSION`/`PKG_RELEASE` progression; existing §13 build flags unchanged.
- `analysis/17-requirements-matrix.md` — Task 226 traceability table.
- `ROADMAP.md` — Task 224 acceptance, Task 225 findings/procedure deviation, Task 226 sequence/status; historical notes preserved.
- `analysis/00-README.md` — current task/report status (Task 224 accepted; Task 225 findings recorded; Task 226 in progress; Phase 6 not accepted).
- `analysis/234-task225-target-findings-record.md` — new historical record preserving Task 225 report status, I-1/I-2/I-3, `op-4` lead and procedure deviation without rewriting history.
- `analysis/235-phase6-task226-lifecycle-recovery-report.md` — this report.

Stage B tooling:
- `tools/lib/common.sh` — `rc_autostart_links`, `require_no_rc_autostart`, `policy_residuals`, `verify_no_policy_residuals`, `fw4_admission_loaded`, `reload_firewall`, `crontab_preflight_check`; shared inventory of owned paths remains the manifest/source allowlist.
- `tools/test-install.sh` — refuses pre-existing unowned `/etc/rc.d` links before changes, verifies no policy residuals, validates crontab path before changing files, never creates/enables autostart or starts the service.
- `tools/test-remove.sh` — refuses unowned rc.d links and never deletes them; refuses installation with residual policy; verifies lock/process release through existing mechanisms; removes only manifest-owned payload and owned firewall include; invokes native firewall reload; fails closed (`partial-remove`) if reload or admission-effect verification fails or policy residual remains; keeps recoverable manifest/payload for retry.
- `tools/test-lifecycle.sh` — new scenarios 15–17 (rc.d ownership, policy residual refusal, firewall reload failure/retry); fixed setup for rc.d and cron symlink scenarios; no autostart start/enable assertions remain and are strengthened.

Stage C product:
- `internal/xray/lock_unix.go` — removed `clearCloseOnExec`; parent lock descriptor keeps `FD_CLOEXEC`; Xray child receives lock via `ExtraFiles`; added `lockIsHeld` using non-blocking `flock` and treating unverifiable checks as errors. `lock_other.go` added explicit unsupported `lockIsHeld`.
- `internal/xray/process.go` — `Stop` verifies kernel lock release after the child is reaped; held/unverifiable lock is a conflict/internal error, never success. `ExtraFiles` comment updated.
- `internal/core/core.go` — `startedIdx`/`failedIdx` track partial startup; `RetryStart` resumes only the failed component and keeps successfully owned components; ownership order restored before finalizers; `closeStarted` keeps indices in sync; readiness only after successful finalization.
- `cmd/vpnmand/startup_component.go` — preserves an already-owned protective fallback across retry (`RetainOnFailure` contract), skips duplicate policy `Start`; flags cleared after successful `Stop`.
- `internal/txn/workflow.go` — P4 checks `engineMatchesCandidate` and reuses a running managed engine that already serves the validated candidate (no second start); changed candidates perform controlled Stop/Start; rollback `restoreEngine` skips transition when the engine already matches the previous artifact; P4 stop errors wrapped.
- `files/init.d/vpnmanager` — added `service_stopped()` bounded wait (≤20 s for `pidof vpnmand` exit, ≤10 s for lock free) after stop so the next start does not race asynchronous procd stop/lock release; no fixed sleep, retry loop or lock deletion.
- New tests: `internal/xray/task226_test.go`, `internal/core/task226_test.go`, `cmd/vpnmand/task226_test.go`; `cmd/vpnmand/task224_recovery_lifecycle_test.go` fake boundaries gained running-conflict/start-failure/policy-failure injection.

## 4. Owner decisions and documentation reconciliation

- Added D-57 (version control), D-58 (Test Build installation/removal), D-59 (APK/Test Build separation), D-60 (Test Build autostart disabled). Existing D-06, D-16, D-23, D-25, D-26, D-54, D-56, S-4, S-5, VPS IP protection and Samsung-only isolation rules were not weakened.
- Superseded old wording: Release Candidate APK as ordinary next Test Build step; removal of matching `/etc/rc.d` links; permissive rc.d link cleanup in `analysis/52` §17; Test Build autostart ambiguity.
- Official APK `postinst`/`prerm`/`postrm` and `packaging/vpnmanager/Makefile` were not modified.

## 5. Task 225 findings and root causes

- **I-1.** During active VPN, P4 always called Xray `Start`; the existing managed Xray still owned the singleton lock, so the second start failed with `lock_held`; rollback tried to start the previous engine again while the candidate/lock state conflicted, leading to `rollback_failed`/`DEGRADED`. Fix: P4 reuses a managed process whose verified TPROXY listener/config hash already matches the candidate; otherwise it performs an explicit Stop (verified lock release) then Start; rollback restores the previous engine only when it does not already match previous bytes. P0–P8 and role ownership are unchanged; no silent DIRECT fallback was added.
- **I-2.** Core kept `running=true` with retained partial component ownership after a component start failure, and `RetryStart` returned `core.start: ядро уже запущено`; `vpnComponent.Start` also reset its retained fallback flag on retry, causing duplicate fallback work. Fix: index-tracked partial resume in Core (`startedIdx`/`failedIdx`) retries only the failed component, preserves owned components and does not duplicate ownership; `vpnComponent` keeps the owned fallback across retry; `config.recover` → `Recover` → `RetryStart` → `ReconcileRuntime` completes in the same daemon lifetime; repeated recovery is idempotent and readiness is published only after successful finalization.
- **I-3.** The Xray lock fd had `FD_CLOEXEC` cleared so every child helper (`nft`, `ip`, `xray run -test`, etc.) inherited the singleton lock; an exited managed Xray could therefore leave the lock held by an unrelated helper. In addition, OpenWrt init `stop` is asynchronous, so an immediate start could race the old process/lock release. Fix: keep `FD_CLOEXEC` in the parent and pass the lock only to the managed Xray child through `ExtraFiles`; `Stop` reaps the child and verifies kernel lock release via non-blocking flock; init `service_stopped` waits boundedly for process exit and free lock before returning. No fixed sleep, retry loop, competing lock manager or lock-file deletion is used.
- `op-4` from the Task 225 report is not explained by available artifacts; it is retained as an unresolved target observability lead, not dismissed.

## 6. Verification commands and results

Environment: Windows Freebuff workspace; WSL2 Ubuntu 24.04 (`go1.27.x`, cgo for race available); isolated `VPNM_TEST_ROOT`; pinned Xray `v26.11.9` ARM64 binary (`sha256 1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`).

| Command | Location | Result |
|---|---|---|
| `wc -c AGENTS.md` | Windows | **7999** characters |
| `git diff --check` | Windows/WSL2 | exit 0 before each commit |
| `sh -n tools/lib/common.sh tools/test-install.sh tools/test-remove.sh tools/test-lifecycle.sh files/init.d/vpnmanager` | WSL2 | exit 0 |
| `gofmt -l $(git ls-files '*.go')` | WSL2 | no output (exit 0) |
| `go vet ./...` | WSL2 | exit 0 |
| `go test ./internal/... -count=1` | WSL2 | exit 0; all packages `ok` (api, audit, bootstrap, config, core, devices, diagnostics, engine, logging, logs, policy, profiles, requestctx, state, storage, subscriptions, testmanifest, txn, ubus, vmerrors, xray) |
| `go test ./cmd/vpnmand -run "TestTask226\|TestTask224PostStart\|TestTask224RecoveryGate" -count=1 -v` | WSL2 | exit 0; all four tests PASS (Task 224 recovery gate/post-start, Task 226 I-1 and I-2) |
| `go test ./... -count=1` | WSL2 | **exit 1**: only `cmd/vpnmand` baseline environment-dependent failures: `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown/enabled` (expected `STARTING`, got `DEGRADED`; reproduced on baseline `2277128` when Xray/policy binaries/tooling are absent in WSL; not caused by Task 226) |
| `go test -race ./internal/core ./internal/xray ./internal/txn -count=1` | WSL2 | exit 0 |
| `go test -race ./cmd/vpnmand -run "TestTask226\|TestTask224PostStart" -count=1` | WSL2 | exit 0 |
| `sh tools/test-lifecycle.sh` | WSL2 isolated root | exit 0; **PASS 504 / FAIL 0 / BLOCKED 0** (includes scenarios 15–17 and unblocked cron symlink refusal) |
| `sh tools/test-build-guard.sh` (with `XRAY_BIN`, unique `BUILD_ID`, `VERSION`) | WSL2 | exit 0; **PASS 84 / FAIL 0 / BLOCKED 0** |
| `sh tools/test-harness.sh` | WSL2 | exit 0; PASS 28 / FAIL 0 / BLOCKED 1 (real router `/proc` check requires target; expected) |
| `sh tools/test-logrotate.sh` | WSL2 | exit 0; PASS 46 / FAIL 0 / BLOCKED 0 |
| `sh tools/test-package-prerm.sh` | WSL2 | exit 0; PASS 70 / FAIL 0 |
| `XRAY_BIN=... BUILD_ID=task226-<sha> VERSION=0.2.0-task226.<sha> OUT=build/test/task226-<sha> sh tools/build-test.sh` | WSL2 | exit 0; non-APK layout `BUILD`, `install-manifest.txt`, `root/`; `root/usr/bin/xray` sha matches pinned manifest; manifest hashes match all files, modes 0755/0644 match; no `.apk`/`.ipk` files |
| `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build -trimpath -ldflags "-s -w" -o ~/vpnmand-task226-linux-arm64 ./cmd/vpnmand` | WSL2 | exit 0; ELF 64-bit LSB ARM aarch64, statically linked, stripped |
| `go test ./internal/... ./cmd/vpnmand` | Windows | Environment-dependent failures in `cmd/vpnmand` due `lock_other.go` having no kernel flock on Windows (expected platform limitation); Linux-only xray lock tests correctly skipped by build tag; WSL2 results above are authoritative for lifecycle/lock behavior |

No SDK APK packaging path was run. No APK was built or published. A successful host build/test does not prove AX3000T compatibility.

## 6a. Independent audit finding and Task 227 correction (added 2026-12-29, history preserved)

The independent Task 226 audit confirmed a **Major** defect in the Task 226 tooling: `policy_residuals()` in `tools/lib/common.sh` treated failed `nft list table` and `ip` inspection commands as empty results, and `fw4_admission_loaded()` could return status `2` (inspection failed) while `tools/test-remove.sh` callers used boolean conditionals that treated any non-zero status as ABSENT. A failed diagnostic could therefore be read as proof that an owned resource was gone. This report's Task 226 verdict is preserved as historical: implementation was complete and awaited review, but the delivered tooling contained this confirmed Major finding. Task 227 corrects the diagnostic contract to explicit PRESENT/ABSENT/UNKNOWN (fail-closed UNKNOWN), updates all installer/remover callers, adds command-stub fault-injection lifecycle tests, and records evidence in `analysis/236-task227-fail-closed-diagnostics-report.md`. Task 226 acceptance and Phase 6 acceptance remain separate owner decisions and are not claimed here.

## 7. Known findings and remaining unverified behavior

- Task 226 does not independently re-verify Task 225's raw target evidence; the `op-4` entry remains unexplained and should be investigated if target logs become available.
- I-1/I-2/I-3 regression fixes are verified on host/WSL2 with deterministic fault injection and race tests, not on AX3000T. Real-router validation remains `NOT TESTED` and requires separate owner authorization (with Samsung SM-A500F-only network-traffic preflight rules if traffic is involved).
- `TestTask204EmptyUbusWithDisabledIntentPreservesDiagnosticStartup` etc. pass in WSL2; Windows daemon tests that require kernel flock fail by platform limitation. No test was weakened or skipped to hide a failure.
- No new Critical or Major findings were identified in the affected host workflow. The baseline daemon tests fail only under WSL/Windows environments lacking required Xray/policy runtime fixtures, confirmed on baseline commit `2277128`.
- Phase 6 acceptance and target compatibility are not claimed.
