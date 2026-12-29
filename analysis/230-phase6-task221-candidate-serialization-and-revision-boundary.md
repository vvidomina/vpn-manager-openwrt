# Task 221 — Cross-process candidate serialization and runtime-intent revision boundary

Date: 2026-12-29
Status: **S-3 CROSS-PROCESS/REVISION CORRECTED; D-06 BLOCKED; PHASE 6 INCOMPLETE**

## 1. Task ID and exact scope

Task 221 corrects the two S-3 candidate-configuration consistency defects identified after Task 220:

- M-01: candidate read-modify-write was serialized only by a process-local mutex, so the normal daemon and the one-shot `vpnmand -autoupdate` process could silently overwrite each other's candidate changes.
- M-02: candidate and confirmed-baseline revisions included the runtime-only `Intent`, so approved `Enable`/`Disable` runtime control could invalidate a confirmed marker or make an unchanged candidate appear modified.

Delivered scope:

- Cross-process candidate serialization through one blocking OS `flock(2)` per persistent root, shared by every candidate reader/writer and bootstrap.
- One canonical editable-settings revision projection excluding runtime-only `Intent`, with stale candidate `Intent` normalized to current confirmed runtime intent.
- Regression tests for both defects and for lock failure, process death, subscription network scope, bootstrap and strict Task 220 behavior.
- Updated normative data-model, architecture, API, decisions, requirements, test-plan and storage/runtime-ownership documents, plus the Roadmap and this report.
- No D-06, Commit, rollback, last-good, browser-canary, Transaction Manager, S-4, S-5, new daemon, timer, service, dependency or router operation.

## 2. Initial branch, HEAD, remote refs and working-tree status

- Branch: `work`.
- Initial `HEAD` / `origin/work`: `08064bf64519f1f71a081f9dd49983f0e671706f` (Task 220 report).
- Initial `main` / `origin/main`: `4ce3471c5468049f7b92ef388629e0520783b4af`.
- Initial working tree: clean except the two protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch`.
- No unexpected commits, divergence or unrelated work; Task 213–220 history preserved.
- Task 221 implementation was explicitly approved by the owner, including host/WSL2 verification, ARM64 cross-build, OpenWrt SDK package build, commits and normal fast-forward push to `work`.

## 3. Task 221 implementation and report commits

Implementation and tests (all pushed to `origin/work`):

- `668a084086346ee5d047c5417ca783c7e089875a` — Serialize candidate edits across processes and exclude runtime intent from revisions.
- `36971caadb6f3235968d8046de7c0cf697efe7b3` — Fix the candidate lock death test to use the effective candidate snapshot.
- `18574e81898e804a76ce536d2cc50c46e80d76c1` — Fix subscription cross-process lock test server conversion.
- `3bd6dce025e061a9bfa8dc49c34ea3076e395184` — Prepare the lock-unavailable engine test path explicitly.

Final documentation/Roadmap/report commit: follow-up documentation commit on `work`; its exact SHA and verified `origin/work` SHA are recorded in the final owner response after the normal fast-forward push.

`main` remains `4ce3471c5468049f7b92ef388629e0520783b4af`; no merge to `main`.

## 4. Complete changed files

Implementation and tests (implementation commit range `08064bf..3bd6dce`):

- `internal/config/candidate_store.go`: candidate owner now takes a per-root local mutex plus blocking OS lock for `Load`, `Save`, `Update` and `Restore`; exposed `WithCandidateLock`; explicit lock errors; candidate `Intent` normalized to confirmed runtime intent; editable revision used; no-op update/restore preserved; Storage outcomes preserved.
- `internal/config/candidate_lock_unix.go` (new, `//go:build unix`): blocking exclusive `flock(2)` on the dedicated lock file with safe open, regular-file validation, mode `0600`, `EINTR` retry and close-on-release.
- `internal/config/candidate_lock_other.go` (new, `//go:build !unix`): no-op fallback for the Windows development host only; Linux product target always uses `flock`.
- `internal/config/candidate.go`: added `CandidateLockFileName = "settings.candidate.lock"`.
- `internal/config/config.go`: added `EditableProjection` and `EditableRevision` (exclude `Intent`); kept full-document `Revision` including `Intent`.
- `internal/engine/config.go`: `ConfigRevision` now uses `config.EditableRevision`.
- `internal/bootstrap/bootstrap.go`: `ensureCandidate` runs under `config.WithCandidateLock`; existing validation/idempotent creation logic moved to `ensureCandidateLocked`.
- `internal/config/candidate_lock_unix_test.go` (new): subprocess helper, cross-process orderings, contention, kill-release and lock-file metadata tests.
- `internal/config/candidate_store_test.go`: stale candidate `Intent`, explicit lock failure/no mutation, and storage outcome preservation tests.
- `internal/config/config_test.go`: editable revision excludes `Intent`; full-document revision keeps it.
- `internal/engine/candidate_test.go`: `Enable`/`Disable` revision/marker/unchanged-state tests, stale candidate `Intent` test, and explicit lock-unavailable writer failures.
- `internal/bootstrap/candidate_test.go`: bootstrap candidate initialization participates in the candidate lock.
- `internal/subscriptions/candidate_lock_test.go`: explicit lock-failure behavior for subscription candidate writers with no change/rollback checks.
- `internal/subscriptions/candidate_lock_unix_test.go`: cross-process subscription lock wait and network-outside-candidate-lock tests.
- `internal/api/config_test.go`: direct `config.set` patch of `intent` remains rejected.

Normative documentation, Roadmap and report:

- `analysis/10-stage2-architecture.md`
- `analysis/11-stage2-component-contracts.md`
- `analysis/12-stage2-ubus-api.md`
- `analysis/13-stage2-data-models.md`
- `analysis/14-stage2-decisions.md` (§18 Task 221 decision record; Task 220 residual boundary marked superseded in part)
- `analysis/17-requirements-matrix.md` (REQ-254 and REQ-255 traceability)
- `analysis/23-test-plan.md` (scenarios 356–360)
- `analysis/52-runtime-integration-plan.md` (candidate/lock/confirmed-marker storage rows)
- `ROADMAP.md` (Task 221 status)
- `analysis/230-phase6-task221-candidate-serialization-and-revision-boundary.md` (this report)

The historical Task 220 report `analysis/229-phase6-task220-s3-corrections-d06-blocked.md` was not rewritten.

## 5. Root-cause analysis and candidate writer/process map

### Root causes

- `CandidateStore` used only `sync.Map` + `sync.Mutex` keyed by root. Separate `vpnmand` processes (daemon and scheduled `-autoupdate`) therefore held unrelated mutexes while reading and replacing the same `settings.candidate.json`; last atomic rename could discard the other process's change.
- `config.Revision` hashed the full canonical `Config`, including `Intent`. `Enable`/`Disable` write `Intent` into `settings.json`, so a whole-document revision used as a confirmed marker would go stale without any editable candidate change.

### Processes and persistent root

- Persistent root is `filepath.Dir(*cfgPath)` in `cmd/vpnmand/main.go` (`-config` overrides it). The candidate lock is `<persistent-root>/settings.candidate.lock`, so the daemon and scheduled process use the same lock for the same root, including path overrides.
- Normal daemon: `bootstrap.InitPersistent` runs candidate initialization; one `config.CandidateStore` is created from `persistent.Store.Root()` and passed to both `subscriptions.Options.Candidate` and `engine.Options.Candidates`.
- Scheduled `vpnmand -autoupdate`: same startup/bootstrap and CandidateStore creation, then `subMgr.AutoupdateAll(ctx)`. Its subscription update reconciliation uses the same per-root OS lock.
- Bootstrap candidate initialization uses `config.WithCandidateLock(store.Root(), ...)`; there is no other direct candidate-file writer.

### Candidate read/write entry points

| Entry point | Owner call | Process/path |
|---|---|---|
| `config.get` / engine view | `CandidateStore.Load` | daemon/API; consistent confirmed+candidate snapshot under lock |
| `config.set` | `CandidateStore.Save(expected_revision)` | daemon/API; validates expected revision under lock, writes candidate only |
| `config.discard` | `CandidateStore.Restore(confirmed, expected_revision)` | daemon/API; requires valid confirmed baseline, writes candidate only |
| strategy change | `CandidateStore.Update` | daemon/API; candidate only |
| manual override change | `CandidateStore.Update` | daemon/API; validates server before update; candidate only |
| subscription manual-selection reconciliation on update | `CandidateStore.Update` (`reconcileOverride`) | daemon/API or scheduled `-autoupdate` after download/publication |
| subscription manual-selection reconciliation on remove | `CandidateStore.Update` | daemon/API after removal publication |
| auto-update policy change | `CandidateStore.Update` | daemon/API; candidate only |
| `GetAutoUpdate`, `GetStrategy`, `Selection` | `CandidateStore.Load` | daemon/API; reads under the same lock |
| `config.apply` | candidate revision check/read; no candidate write | daemon/API; stale revision `VM_ERR_CONFLICT`, current revision `P6_BROWSER_CANARY_REQUIRED` |
| bootstrap missing-candidate creation | `WithCandidateLock` + `WriteAtomicIfAbsent` | daemon and scheduled startup; same lock, never overwrites existing candidate |

The audit found no candidate-file writer outside `CandidateStore` and bootstrap `ensureCandidate`. The subscription lock remains a separate lock owned by the subscriptions manager; it is not the candidate serialization boundary.

## 6. Lock primitive, path, permissions and lifecycle

- Primitive: Linux/Unix blocking exclusive kernel `flock(2)` (`syscall.LOCK_EX`), selected as the platform-native mechanism already used by the project.
- Path: `<persistent-root>/settings.candidate.lock`, a dedicated stable lock-file inode. It is never replaced or deleted and is independent of the atomically replaced `settings.candidate.json`.
- Open/validation: `os.OpenFile(path, O_RDWR|O_CREATE|O_NOFOLLOW|O_CLOEXEC, 0600)`; `f.Stat()` must report a regular file; `f.Chmod(0600)` enforces restrictive mode; `O_NOFOLLOW` prevents following a symlink at the lock path; `O_CLOEXEC` prevents descriptor inheritance. The persistent root is the root-owned `0700` Storage root (`storage.DirMode = 0700`, files `0600`).
- Release: `flock(LOCK_UN)` then close; `defer` releases on every return. The kernel releases the lock when a process exits or is killed, so no stale-lock cleanup or recovery daemon exists.
- Ordering: process-local mutex per root is still taken first, then the OS lock; both are released on all paths. Lock acquisition occurs before loading confirmed settings/candidate and stays through expected-revision check, mutation, validation, revision calculation and atomic candidate publication.
- Critical-section bound: only bounded local file reads, validation, revision calculation and one atomic candidate publication. No network request, subscription download, external process wait or unrelated work is inside the candidate lock.
- Error behavior: empty/invalid root is `VM_ERR_INVALID_ARGUMENT`; permission failures on open are `VM_ERR_FORBIDDEN`; other open/stat/non-regular/chmod/flock failures are `VM_ERR_STORAGE`. Callers return the error without silently skipping a mutation or publishing a candidate. Stale expected revisions keep `VM_ERR_CONFLICT`.
- Non-Unix: the `!unix` file is a no-op used only on the Windows development host. The product target (Linux/OpenWrt) always builds the `flock` implementation; no process-local-only fallback exists on Linux.

## 7. Why the subscription lock is not reused

The subscriptions manager lock is a different ownership boundary: it uses non-blocking `LOCK_EX|LOCK_NB`, protects subscription-store operations and is held across subscription update/network activity. Reusing it as the candidate lock would couple candidate API writers to subscription download duration, could block API candidate operations during network work, and would not cover engine/bootstrap candidate writers without making unrelated components share subscription ownership. Task 221 keeps the subscription lock for subscription state and adds one dedicated candidate lock owned by `config.CandidateStore`/`WithCandidateLock`; subscription network work runs outside the candidate lock, and only the short reconciliation candidate update acquires it.

## 8. Candidate/confirmed revision projection and `Intent` semantics

- `config.EditableProjection(cfg)` replaces `Intent` with the fixed `IntentDisabled` value and preserves every other field.
- `config.EditableRevision(cfg)` computes the deterministic non-negative revision of `EditableProjection(cfg)` by hashing the canonical `Marshal` output (existing FNV-1a document revision function, masked to 31 bits).
- `config.Revision(cfg)` remains the general full-document revision including `Intent`; its semantics and unrelated callers are unchanged.
- `engine.ConfigRevision` uses `config.EditableRevision`, so candidate revision, confirmed-baseline revision and candidate-versus-confirmed comparison all use the same Intent-free projection.
- `CandidateStore.loadLocked` reads confirmed `settings.json`, parses the candidate if present, then forces `candidate.Intent = confirmed.Intent` before calculating the effective revision. A legacy or stale candidate `Intent` is never authoritative.
- `Save`, `Update` and `Restore` force `cfg.Intent = snap.Confirmed.Intent` before validation/publication. A callback or submitted document cannot change runtime intent; discard also cannot change runtime intent.
- `Enable`/`Disable` still persist runtime intent in `settings.json` as the approved runtime-only control. Because candidate and confirmed revisions exclude `Intent`, they do not change candidate revision, do not invalidate a valid confirmed marker, and do not turn an unchanged candidate into `modified` or a modified candidate into unchanged.
- Candidate schema remains v1; no schema migration was needed. A future Commit must use the CandidateStore snapshot (editable projection plus current confirmed runtime intent) and must not promote a stale candidate `Intent`.

## 9. Preserved Task 220 behavior

- `config_state` remains equal to `candidate_state` in the API view.
- User-editable settings remain candidate-only; confirmed runtime activation still reads `settings.json`.
- `config.apply` still checks the current candidate revision first (`VM_ERR_CONFLICT` on stale revision) and then refuses with `P6_BROWSER_CANARY_REQUIRED`; it does not apply, commit or write.
- `config.discard` without a valid confirmed baseline still returns `VM_ERR_CONFLICT` and leaves the candidate untouched.
- Strict candidate and confirmed-marker parsing remains strict; schema remains v1; bounded 1 MiB candidate and atomic Storage writes remain.
- Candidate mutations and discard do not alter Xray, Policy Manager, nftables, last-good, rollback state or VPN intent; no new runtime side effect was added.
- ACL/authorization behavior is unchanged; no API method or LuCI behavior was added.
- No new daemon, service, timer, dependency, inbound, virtual interface, firewall/routing/DNS rule or server modification was introduced.

## 10. Tests added, risks covered and results

| Test area | Risk covered | Result |
|---|---|---|
| `internal/config/config_test.go`: `TestEditableRevisionExcludesIntentWhileFullRevisionKeepsIt` | Intent changes do not alter editable revision; full-document revision preserves old semantics | PASS (host and WSL2) |
| `internal/config/candidate_store_test.go`: `TestCandidateStoreStaleIntentIsNotAuthoritative` | Legacy/stale candidate `Intent` cannot override confirmed runtime intent or revision | PASS (host and WSL2) |
| `internal/config/candidate_store_test.go`: `TestCandidateLockFailureIsExplicitAndChangesNothing` | Lock path failure returns explicit error and does not mutate candidate | PASS on WSL2 Linux; skipped/limited on Windows host where Unix lock-failure setup is not applicable |
| `internal/config/candidate_store_test.go`: `TestCandidateStorePreservesStorageOutcomeOnFailure` | Published-but-unconfirmed and not-published Storage outcomes are not weakened or reported as success | PASS (host and WSL2) |
| `internal/config/candidate_lock_unix_test.go`: `TestCandidateStoreCrossProcessOrdering`, `TestCandidateStoreCrossProcessContention` | Two independent OS processes with separate `CandidateStore` instances changing `Strategy` and subscription-style `ManualServerID`; both operation orderings; stale revision conflict and fresh-retry preservation; repeated contention | PASS (WSL2 Linux; `-count=5`, race repeated) |
| `internal/config/candidate_lock_unix_test.go`: `TestCandidateLockReleasedOnProcessDeath` | Killing a lock-holding process releases the OS lock for a subsequent process; no stale cleanup | PASS (WSL2 Linux; `-count=5`, race repeated) |
| `internal/config/candidate_lock_unix_test.go`: `TestCandidateStoreLockFileMetadata` | Dedicated regular `0600` lock file, stable inode, distinct from candidate data and not replaced by publication | PASS (WSL2 Linux; `-count=5`) |
| `internal/engine/candidate_test.go`: `TestEnableDisableDoNotChangeCandidateRevisionOrConfirmedMarker`, `TestStaleCandidateIntentCannotOverrideRuntimeIntent`, `TestCandidateWritersFailExplicitlyWhenCandidateLockUnavailable` | Enable/Disable do not change candidate revision, confirmed marker or unchanged/modified state; stale candidate Intent is not authoritative; engine/API candidate writers report lock failure explicitly | PASS (host applicable and WSL2; lock-unavailable path verified on WSL2) |
| `internal/bootstrap/candidate_test.go`: `TestCandidateInitializationParticipatesInCandidateLock` | Bootstrap candidate initialization uses the same shared lock and fails explicitly when unavailable | PASS (WSL2 Linux; host applicable) |
| `internal/subscriptions/candidate_lock_test.go`: `TestSubscriptionCandidateWritersFailWhenCandidateLockUnavailable` | `SetAutoUpdate`, `GetAutoUpdate`, update and remove candidate writers report lock failures explicitly with no silent mutation/rollback | PASS (WSL2 Linux; host applicable where supported) |
| `internal/subscriptions/candidate_lock_unix_test.go`: `TestSubscriptionSetAutoUpdateWaitsForCandidateLock`, `TestSubscriptionUpdateNetworkDoesNotHoldCandidateLock` | Subscription candidate writers wait for the same OS lock; HTTP download starts while another process holds candidate lock, while reconciliation waits until the holder is killed | PASS (WSL2 Linux) |
| `internal/api/config_test.go` | `config.set` patch of `intent` is rejected; existing Apply/discard/ACL tests remain | PASS (host and WSL2) |

Existing Task 219/220 candidate, discard, Apply-conflict/P6 gate, ACL, strict parsing and no-side-effect tests remain in the passing suites.

## 11. Verification commands, environments, results and limitations

### Windows host (Git Bash, Freebuff Desktop)

| Check | Result |
|---|---|
| `gofmt` on changed Go files / formatting check | PASS |
| `go vet ./...` | PASS |
| `go test ./internal/... ./cmd/vpmtestctl` | PASS |
| `go test ./cmd/vpnmand -run 'TestPolicyRuntimeCandidateWritesNeverTouchPolicy|TestConfig' -count=1` | PASS |
| Full `go test ./cmd/vpnmand` | Not used as a pass: known Windows platform limitation from Task 220 (missing kernel `flock` for Xray lock) affects `TestFirstStartPublishesSettings`, `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204EmptyUbusWithDisabledIntentPreservesDiagnosticStartup`; not weakened or hidden. Not rerun in full after Task 221 change. |
| Host `-race` | Not available on this Windows environment (CGO disabled); race verification was run in WSL2. |

### WSL2 Ubuntu 24.04 (Linux, exact clean clone at `/home/user/t221-verify`)

Exact commit verified: `3bd6dce025e061a9bfa8dc49c34ea3076e395184`.

| Command | Result |
|---|---|
| `go vet ./...` | PASS |
| `go test -count=1 ./internal/config ./internal/bootstrap ./internal/engine ./internal/subscriptions ./internal/api` | PASS |
| `go test -count=5 ./internal/config -run 'TestCandidateStoreCrossProcess|TestCandidateLockReleased|TestCandidateStoreLockFileMetadata'` | PASS |
| `go test -race -count=1 ./internal/config ./internal/bootstrap ./internal/engine ./internal/subscriptions ./internal/api` | PASS |
| `go test -race -count=3 ./internal/config -run 'TestCandidateStoreCrossProcess|TestCandidateLockReleased'` | PASS |
| `go test -count=1 ./internal/... ./cmd/vpmtestctl` | PASS |
| `go test -count=1 ./cmd/vpnmand` | FAIL with the same three known environment-dependent baseline failures as Task 219/220: `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown`. Failure is `DEGRADED` from the environment capability probe: `interface br-lan probe failed`, `br_netfilter` state, and `nft -j list ruleset` `Operation not permitted` (not root / no br-lan in WSL). Remaining `cmd/vpnmand` tests pass. No product test was weakened. Log: `/home/user/t221-cmd.log`. |

The three `cmd/vpnmand` failures are environment-dependent baseline failures already recorded in Task 219/220; WSL2 is the primary host evidence for the Linux `flock` implementation.

### ARM64 cross-build

Command (WSL2, exact clone):

`CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o /tmp/t221-vpnmand-arm64 ./cmd/vpnmand`

Result: PASS. ELF 64-bit LSB executable, ARM aarch64, statically linked, stripped; `readelf -d` showed no `NEEDED` entries. Artifact: 13,238,432 bytes, SHA-256 `0c7e7c701f0bdd4b001f7d6a4bbc5c1ec4594b3730c1468ba762ab4cbf6bd011`.

### OpenWrt SDK package build

Approved SDK: `/home/user/toolchains/openwrt-25.12.6/openwrt-sdk-25.12.6-mediatek-filogic_gcc-14.3.0_musl.Linux-x86_64`.

- Built Test Build payload from exact commit `3bd6dce025e061a9bfa8dc49c34ea3076e395184` with `XRAY_BIN=/home/user/t220-sdk-backup/root/usr/bin/xray` (pinned Xray v26.11.9 arm64 SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`), `VERSION=0.2.0-r3`, `OUT=/tmp/vpm-testbuild/t221-arm64`; `tools/build-test.sh` exit 0. Payload `vpnmand` SHA-256 `9e63e10f56b13430e74033d044f2815c79c766d130f27b13a483a103c8acc506`.
- Temporarily staged current `packaging/vpnmanager/Makefile` and payload root into the SDK `package/vpnmanager`; the previous SDK package directory was backed up to `/home/user/t221-sdk-backup/vpnmanager` and restored afterward.
- Command: `make package/vpnmanager/clean package/vpnmanager/compile -j1 V=s`; exit 0 (`SDK_BUILD_OK`).
- Artifact: `bin/packages/aarch64_cortex-a53/base/vpnmanager-0.2.0-r3.apk`, 15,932,432 bytes, SHA-256 `0b61069152cd40305153f00800aa206c5f9b51e9835f490711fbd860ce1fc31a`.
- `apk adbdump` metadata: package `vpnmanager`, version `0.2.0-r3`, arch `aarch64_cortex-a53`, depends `libc logrotate !xray-core`; scripts present. Dependency list is unchanged; no new runtime dependency or daemon was introduced.
- SDK package build proves packaging only, not AX3000T hardware compatibility; no target install or target execution occurred.

### CI

- GitHub Actions `VPN Manager CI`, run `52455962306`, attempt 1, run number 51, head SHA `3bd6dce025e061a9bfa8dc49c34ea3076e395184`, branch `work`, conclusion **success**.
- URL: `https://github.com/vvidomina/vpn-manager-openwrt/actions/runs/52455962306`.
- The follow-up documentation/Roadmap/report commit is checked after push; no CI result is claimed for a run not observed.

## 12. Artifact sizes and hashes

- ARM64 cross-build binary (`/tmp/t221-vpnmand-arm64`): 13,238,432 bytes, SHA-256 `0c7e7c701f0bdd4b001f7d6a4bbc5c1ec4594b3730c1468ba762ab4cbf6bd011`; statically linked stripped AArch64, no dynamic `NEEDED` entries.
- Payload `vpnmand` inside the SDK package build: SHA-256 `9e63e10f56b13430e74033d044f2815c79c766d130f27b13a483a103c8acc506`.
- SDK package `vpnmanager-0.2.0-r3.apk`: 15,932,432 bytes, SHA-256 `0b61069152cd40305153f00800aa206c5f9b51e9835f490711fbd860ce1fc31a`.
- Pinned Xray binary used in both builds: 30,015,648 bytes, SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` (unchanged from Task 220).

## 13. VPS/secret scan

- Full diff and added lines were scanned before commit; no VPS IPv4/IPv6 literals, credentials, tokens or secret values were added. `[VPS_IP_REDACTED]` remains the only placeholder convention for historical redactions.
- Protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` were never read, copied, staged, modified or deleted.
- No sensitive values appear in this report, test output, build logs or artifacts.

## 14. Local and remote Git state

- Before this report commit: local `work` = `origin/work` = `3bd6dce025e061a9bfa8dc49c34ea3076e395184`; `main` = `origin/main` = `4ce3471c5468049f7b92ef388629e0520783b4af`.
- Task 221 implementation commits were published with normal fast-forward pushes; no reset, rebase, amend, force-push or history rewrite occurred.
- This report and the normative docs/Roadmap are committed as a follow-up documentation commit and pushed normally to `origin/work`; the exact final local `HEAD` and verified remote SHA are recorded in the final owner response.
- `main` remains unchanged; no merge to `main`.

## 15. Router/server operations

**NONE.** No SSH/router connection, router package install/removal, service start/stop/restart, reboot, UCI/firewall/routing/DNS/Flow Offload/VPN change, target traffic test, ADB operation or VPN-server modification/deployment was performed. WSL2 use was local host verification and build only. No router state or traffic was changed.

## 16. Remaining limitations and risks

- **D-06 remains BLOCKED** at the P6 contract gate: trusted router-observed browser-to-device identity is unavailable in the existing ubus request context, and the existing selected VPN server has no authoritative expected-egress/trial-correlation capability under the approved restrictions. No Commit, rollback, last-good, browser-canary implementation or Transaction Manager was added; `txn.NewStub()` remains.
- **Phase 6 remains incomplete and unaccepted.** S-4 and S-5 remain future work. Target AX3000T compatibility, firmware behavior and real traffic are **NOT TESTED**; ARM64 cross-build and SDK package build are build-only evidence.
- WSL2 `cmd/vpnmand` has the three known environment-dependent baseline failures described in §11; they are not hidden or reclassified as passes.
- The Windows development host uses a no-op non-Unix lock fallback and skips Unix `flock` tests; the Linux product target uses kernel `flock`. Inter-process locking evidence is from WSL2 Linux, not Windows.
- The candidate lock is an advisory OS lock and relies on the single-owner rule: all candidate writers must go through `CandidateStore` or bootstrap `WithCandidateLock`. No other direct candidate writer was found, but future code must preserve this ownership rule.
- This report commit itself is a documentation follow-up; exact final remote SHA is verified in the owner response after push.

## 17. Final verdict

**S-3 CROSS-PROCESS/REVISION CORRECTED; D-06 BLOCKED; PHASE 6 INCOMPLETE.**

Task 221 corrects M-01 and M-02 within the approved scope, preserves Task 220 behavior and API contracts, and passes host-applicable, WSL2 focused/race/full-internal, ARM64 cross-build and OpenWrt SDK package-build checks with the stated environment limitations. D-06/P6 remains blocked, Phase 6 is not complete or accepted, and no router operation or target acceptance is claimed.
