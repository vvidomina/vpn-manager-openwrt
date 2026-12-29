# Task 220 — S-3 corrective completion and D-06 P6 blocker report

Date: 2026-12-29
Status: **S-3 CORRECTED; D-06 BLOCKED**

## 1. Task ID and exact scope

Task 220: complete the approved Phase 6 D-06 Transaction Manager workflow only if the existing selected VPN server can provide trustworthy, trial-correlated P6 browser-canary evidence under the approved restrictions; otherwise correct all mandatory Task 219 S-3 defects, stop D-06 at the P6 gate, publish only the complete S-3 correction, and report D-06 as BLOCKED.

Delivered scope:

- Corrected the independent S-3 candidate/confirmed/runtime defects identified by the Task 219 audit.
- Re-evaluated the selected-server P6 evidence gate under the Task 220 owner direction.
- Kept D-06, Commit, rollback, last-good, browser canary, the Transaction Manager, S-4 and S-5 unimplemented because P6 remains blocked.
- Updated implementation, tests and normative documentation in the same task.

## 2. Initial branch, base SHA and initial working-tree status

- Branch: `work`.
- Initial `HEAD` / `origin/work`: `878146de88dc6d2f68064ccbc7168ec430260d70` (Task 219 report commit).
- `main` / `origin/main`: `4ce3471c5468049f7b92ef388629e0520783b4af`.
- Initial working tree: clean except the two protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch`.
- No unexpected commits or divergence; Task 219 history preserved.

## 3. Final implementation and report commit SHAs

- Implementation/documentation commit: `321d39a7b7876f60fbbfc91c35c0e5eb1bf11d41`.
- Report commit: follow-up documentation commit on `work`; its SHA is verified in the final owner response and after the normal fast-forward push.
- `main` is unchanged; no merge to `main`.

## 4. Files changed and why

Core implementation:

- `internal/config/candidate.go`: strict JSON end-of-document checks; confirmed marker now requires mandatory fields (`schema_version`, `state`, `revision`), rejects unknown fields, second JSON values, `null`/negative revision and non-whitespace trailing bytes; candidate parser also rejects a second JSON value or trailing bytes.
- `internal/config/config.go`: shared deterministic `Revision(Config)` function used by candidate and confirmed state.
- `internal/config/candidate_store.go` (new): shared `CandidateStore` with one process-wide mutex per persistent root; locked `Load`, `Save`, `Update` and `Restore`; no-op updates perform no write; expected-revision conflicts return `VM_ERR_CONFLICT`; Storage outcomes preserved with candidate filename in diagnostics.
- `internal/engine/config.go`, `internal/engine/engine.go`: engine uses the shared candidate owner; `GetConfig` reports `config_state == candidate_state`; `SetStrategy` and `SetOverride` edit only the candidate; `Selection`/`GetStrategy` read candidate values while runtime activation still reads confirmed `settings.json`; `DiscardCandidateConfig` returns `VM_ERR_CONFLICT` without a valid confirmed baseline; approved `Enable`/`Disable` intent writes and the internal `SaveConfig` seam remain separate.
- `internal/subscriptions/manager.go`, `internal/subscriptions/store.go`: subscription update/remove manual-selection reconciliation and `SetAutoUpdate` edit only the candidate through the shared owner; `GetAutoUpdate` reports the candidate policy and publishes `next_run` only when the confirmed schedule matches; no candidate write touches confirmed settings, stored schedule anchor, crontab or runtime state.
- `cmd/vpnmand/main.go`: creates one shared `config.CandidateStore` per persistent root and passes it to both engine and subscription manager.
- `internal/api/config.go`: direct `config.apply` validates `expected_revision`, compares it with the current candidate revision when runtime is available (`VM_ERR_CONFLICT` on mismatch), and then returns `P6_BROWSER_CANARY_REQUIRED`; no write or promotion occurs.

Tests changed:

- `internal/config/candidate_test.go`: missing/unknown marker fields, second JSON values and trailing data; whitespace acceptance.
- `internal/api/candidate_config_test.go`, `internal/api/config_test.go`: `config_state == candidate_state`, Apply revision conflict, no-baseline discard conflict.
- `internal/engine/candidate_test.go`, `internal/engine/config_test.go`, `internal/engine/engine_test.go`: corrected discard/Apply state expectations, unique real changes in the concurrency test, candidate-only strategy/override writers, confirmed state unchanged and runtime pending semantics.
- `internal/subscriptions/manager_test.go`, `persist_test.go`, `persist_sync_test.go`, `selection_test.go`: candidate-only selection and auto-update semantics, shared fault injection through the candidate owner, no confirmed/crontab mutation from candidate setters, explicit confirmed-state seeding helper for runtime-focused tests.

Normative documentation:

- `analysis/14-stage2-decisions.md` §17: Task 220 owner direction, P6 re-evaluation, S-3 corrections, residual intent/marker boundary.
- `analysis/10-stage2-architecture.md`, `analysis/11-stage2-component-contracts.md`, `analysis/12-stage2-ubus-api.md`, `analysis/13-stage2-data-models.md`, `analysis/52-runtime-integration-plan.md`: candidate writer ownership, Apply/discard semantics, strict marker parsing, candidate-only selection/auto-update and runtime separation.
- `analysis/17-requirements-matrix.md`: REQ-250/REQ-251 updated; new REQ-252/REQ-253.
- `analysis/23-test-plan.md`: scenarios 345/346 corrected; new scenarios 351–355.
- `ROADMAP.md`: Task 220 status; Phase 6 remains incomplete and D-06 BLOCKED.

## 5. Root-cause analysis and dependency map

- `config.get` used the old runtime/application helper for `config_state`, while the approved API contract defines `config_state` as the candidate state. Fixed by mapping `ConfigState` directly from `candidate_state` inside the engine view; runtime/application state remains in the separate `runtime` object.
- Two independent candidate read-modify-write implementations existed (engine and subscriptions), and several user-editable settings still wrote confirmed `settings.json` directly (`SetStrategy`, `SetOverride`, subscription manual-selection reconciliation, `SetAutoUpdate`). One shared candidate owner now serializes all candidate edits and keeps confirmed settings untouched. Runtime activation remains confirmed-input driven; `Enable`/`Disable` intent writes are the only approved runtime-only settings write; `SaveConfig` is an internal confirmed-write seam for C-01/future Commit, not a public API.
- Direct `config.apply` checked only argument shape. It now compares expected and current candidate revisions before the P6 rejection.
- `config.discard` used `VM_ERR_INVALID_STATE` without a baseline; the normative error is `VM_ERR_CONFLICT`.
- Marker parsing used a struct with non-pointer fields, so missing fields decoded as zero values, and it did not check for a second JSON value or trailing bytes. Strict decoding with mandatory-field checks and JSON EOF validation fixes both candidate and marker parsers.
- The concurrency test included no-op writes, so multiple writers could legitimately succeed with the same expected revision. Competing writers now each produce a unique canonical change while preserving mutex/revision guarantees.

Dependency chain verified: API `config.*` -> `policyRuntime` -> engine `ConfigRuntime` -> shared `CandidateStore` -> `Storage.WriteAtomicOutcome`; strategy/override API -> engine `Selection`/candidate owner; subscription API -> subscription manager -> same `CandidateStore`; activation/Enable/Disable/startup -> confirmed `settings.json`; commit path -> absent (no public writer publishes a confirmed marker).

## 6. S-3 audit findings and resolution

| Audit finding | Resolution |
|---|---|
| `config.get` `config_state` did not equal `candidate_state` | `GetConfig` now sets both from the same candidate state; host API/engine tests assert equality for `modified`, `unchanged` and `unknown`. |
| Existing settings writers bypassed candidate/Commit | `SetStrategy`, `SetOverride`, subscription override reconciliation and `SetAutoUpdate` use the shared candidate owner only. Confirmed `settings.json`, runtime, policy, crontab and intent are not changed by those writers. Approved `Enable`/`Disable` intent control remains separate and does not apply/discard the candidate. |
| Apply did not compare current candidate revision | Direct Apply now checks expected revision against the live candidate revision and returns `VM_ERR_CONFLICT` on mismatch before `P6_BROWSER_CANARY_REQUIRED`. |
| Discard returned wrong error without baseline | Returns `VM_ERR_CONFLICT`, preserves candidate and does not change runtime/policy/intent. |
| Confirmed marker accepted trailing JSON/bytes | Strict parser rejects missing mandatory fields, unknown fields, second JSON value and non-whitespace trailing bytes; candidate parser rejects trailing data too. |
| Flaky concurrency test | Every competing writer proposes a unique canonical change; `-race -count=20` passed on Linux; host `-count=20` passed. |
| Other S-3 invariants | Candidate JSON remains bounded to 1 MiB, deterministic, corruption-isolated; bootstrap migration unchanged and never creates a confirmed marker; API responses remain secret-free; LuCI checks pass and still cannot report candidate as applied/confirmed. |

Residual boundary recorded for the future Commit task: `settings.json` still contains `intent`; a future whole-document confirmed marker would need an explicit rule for approved `Enable`/`Disable` intent writes after Commit (for example, separating or explicitly versioning runtime intent from committed configuration). No D-06 commit marker was invented now.

## 7. P6 evidence model and selected-server verification result

Required browser-canary evidence model under S-2:

1. The browser itself originates a fresh, uncached, new-connection external HTTPS request from the LAN client.
2. The trusted backend generates a single-use unpredictable `trial_id`, bound to operation ID, candidate revision, policy generation and short expiry.
3. The request runs only after candidate policy is active and P6 trial-ready is published.
4. The browser device must be PROXY-eligible in that policy; Always DIRECT/DIRECT-exempt clients fail.
5. Evidence must prove the path LAN client -> TPROXY -> managed Xray -> selected VPN server -> external destination, with trusted expected egress and response authenticity.
6. Duplicate, replayed, expired, wrong-operation, wrong-revision, stale-connection and browser-closed/timeout cases must fail and forbid Commit.
7. Direct ubus/CLI Apply must remain rejected; a client-supplied PASS boolean or MAC is not proof.

Selected existing-server result (owner direction: use the already configured VPN server, no second server):

- The server profile contains only connection parameters (protocol, endpoint `Host`/port, transport/security). It has no authoritative expected-egress value, no trusted attestation and no trial-correlated response capability.
- The configured VPN protocol carries browser traffic, but existing server behavior cannot reflect or sign a fresh `trial_id`, prove traversal through that selected server, or bind evidence to operation/candidate/policy generation without modifying the server, adding an inbound/service or introducing a prohibited verification mechanism.
- The endpoint `Host` is not proof of public egress; an ordinary external IP echo is only an observed value and does not prove which outbound served it. No VPS address was used or hardcoded; placeholders are `[VPS_IP_REDACTED]`.
- The second blocker is unchanged: the existing ubus request context does not provide a trusted browser-to-LAN-device identity to `vpnmand`; client-supplied IP/MAC/`canary_mac` is not authority.

**P6 gate result: BLOCKED.** No router or VPN-server operation was performed to inspect or alter the server. Minimum owner decisions/capabilities still needed: (1) a trusted router-observed browser device identity mechanism; (2) an authorized authoritative expected-egress/trial-correlation contract that works without modifying the selected server, adding an inbound/service or deploying a separate verification service.

## 8. P0–P8 implementation status

P0–P8 D-06 workflow: **NOT IMPLEMENTED** (stop gate at P6). `internal/txn` remains `NewStub()`; there is no staged Apply, trial/canary operation, Commit, rollback, durable generation/last-good, recovery or operation-status transition implementation. Direct Apply remains rejected. Phase 6 is not complete or accepted.

## 9. S-4 Commit protocol and crash-boundary results

**NOT IMPLEMENTED** (D-06 blocked). No new confirmed generation, generation directory, commit marker creation, multi-file protocol, crash recovery or last-good implementation was added. Existing Storage three-outcome behavior was only reused for candidate writes; candidate writes are not described as a multi-file atomic transaction.

## 10. S-5 recovery-attempt behavior

**NOT IMPLEMENTED** (D-06 blocked). No transaction recovery loop or automatic Xray restart was added; D-16/D-22/D-23/D-26 behavior is unchanged. S-5 remains a future D-06 requirement.

## 11. Requirements and scenario traceability

- S-1–S-5: S-1/S-2/S-4/S-5 remain approved and unimplemented where applicable; S-3 corrected and verified at host/WSL level; P6 remains blocked.
- D-06 and P0–P8: blocked/not implemented; direct Apply cannot succeed.
- D-16, D-22, D-23, D-26, D-54, D-56: unchanged; no automatic Xray restart, no direct fallback for Policy/transaction failure, Flow Offload enforcement untouched, no conntrack work.
- REQ-249–REQ-253: REQ-249/250/251 updated and verified for corrected S-3; REQ-252/253 added for writer reconciliation and deterministic concurrency. Apply/Commit end-to-end remains BLOCKED.
- Detailed rows are in `analysis/17` and scenarios 345/346/351–355 in `analysis/23`.

## 12. Tests, commands, environment, results and limitations

### Windows host (Git Bash, Freebuff Desktop)

Implementation commit verified: `321d39a7b7876f60fbbfc91c35c0e5eb1bf11d41` (working tree after commit; docs follow-up only).

| Command | Exit | Result |
|---|---|---|
| `gofmt -w internal/config internal/engine internal/subscriptions internal/api cmd/vpnmand` | 0 | Formatting applied for changed Go packages. |
| `go vet ./...` | 0 | PASS. |
| `go test ./internal/config ./internal/engine ./internal/subscriptions ./internal/api` | 0 | PASS. |
| `go test -count=20 ./internal/engine -run TestCandidateConcurrentUpdatesDoNotOverwrite` | 0 | PASS, 20 runs. |
| `go test $(go list ./... \| grep -v '^github.com/vvidomina/vpn-manager-openwrt/cmd/vpnmand$')` | 0 | PASS for all non-`cmd/vpnmand` packages (17 `ok`, no-test packages reported). |
| `go test ./cmd/vpnmand` | 1 | FAIL with known Windows platform limitation: missing kernel `flock` for xray.lock (`TestFirstStartPublishesSettings`, `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204EmptyUbusWithDisabledIntentPreservesDiagnosticStartup`); not hidden or weakened. |
| `node tools/luci/check-*.js` (all 10 checks) | 0 | PASS, including `check-config-candidate.js`, RPC contract/errors and UI hygiene. |
| `git diff --check` | 0 | PASS. |

Host `-race` is unavailable because CGO is disabled in this Windows environment (`go: -race requires cgo`); race verification was run in WSL2.

### WSL2 Ubuntu 24.04 (Linux, `/usr/bin/go` 1.27.5, Go index/network via Git clone)

Exact clean clone of `321d39a7b7876f60fbbfc91c35c0e5eb1bf11d41` at `/home/user/t220-verify` (temporary verification directory):

| Command | Exit | Result |
|---|---|---|
| `go vet ./...` | 0 | PASS. |
| `go test -race -count=20 ./internal/engine -run TestCandidateConcurrentUpdatesDoNotOverwrite` | 0 | PASS, 20 race runs. |
| `go test -race ./internal/config ./internal/engine ./internal/subscriptions ./internal/api` | 0 | PASS. |
| `go test ./internal/... ./cmd/vpmtestctl` | 0 | PASS for all internal packages + vpmtestctl. |
| `go test ./cmd/vpnmand` | 1 | Same three known baseline failures as Task 219: `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown`; failure log preserved at `/home/user/t220-cmd.log`. Remaining `cmd/vpnmand` tests pass. |
| `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o /tmp/t220-vpnmand-arm64 ./cmd/vpnmand` | 0 | PASS; ELF 64-bit LSB ARM aarch64, statically linked, stripped; SHA-256 `7f382753067109033632e3d0e4a996b050ea5d1b98cf0ae59a2e8fa8c9669b19`; `readelf -d` showed no `NEEDED` entries. |

The three `cmd/vpnmand` failures are environment-dependent baseline failures already recorded in Task 219; no test infrastructure was weakened to force them to pass.

### OpenWrt SDK package build

Approved SDK: `/home/user/toolchains/openwrt-25.12.6/openwrt-sdk-25.12.6-mediatek-filogic_gcc-14.3.0_musl.Linux-x86_64`.

- Built Test Build payload from exact commit `321d39a...` with pinned Xray v26.11.9 arm64 binary SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`; payload exit 0.
- SDK package was staged temporarily from current `packaging/vpnmanager/Makefile` and payload root; the previous SDK `package/vpnmanager` directory was backed up and restored afterward.
- Command: `make package/vpnmanager/clean package/vpnmanager/compile -j1 V=s`; exit 0.
- Artifact: `bin/packages/aarch64_cortex-a53/base/vpnmanager-0.2.0-r3.apk`, 15,929,738 bytes, SHA-256 `0d8f7ecfcb43e831de6fb4bf712eb042aee4764153f1506db2adc11d8db05b27`.
- `apk adbdump` metadata showed package `vpnmanager-0.2.0-r3`, `aarch64_cortex-a53`, depends `libc logrotate !xray-core`, and the package list/scripts include `vpnmand`.
- SDK package build does not prove AX3000T hardware compatibility; no target install or target execution occurred.

## 13. CI job results and logs

- GitHub Actions workflow: `VPN Manager CI`, run `52450976746`, attempt 1, run number 46, head SHA `321d39a7b7876f60fbbfc91c35c0e5eb1bf11d41`, branch `work`.
- URL: `https://github.com/vvidomina/vpn-manager-openwrt/actions/runs/52450976746`
- Overall conclusion: **success** (completed 2026-12-29T04:44:59Z).
- Job: `Go checks and ARM64 cross-build`, job id `162256742210`, conclusion **success**; steps formatting, static analysis, host build, tests excluding the three known environment-dependent cases, and ARM64 cross-build all success.

## 14. ARM64 and SDK build results

- ARM64 host cross-build: PASS (exact artifact details in §12; tested only as a build, not on hardware).
- SDK APK build: PASS (artifact details in §12; package build verification only).
- No target installation, boot, traffic or package lifecycle test was authorized.

## 15. Target hardware NOT TESTED

Xiaomi AX3000T, OpenWrt 25.x, `aarch64_cortex-a53` target tests are **NOT TESTED** in Task 220. No router access, install/removal, service start/stop/restart, reboot, UCI/firewall/routing/DNS change, Flow Offload change, VPN activation, traffic test, ADB or Samsung dependency occurred. Host/WSL2 tests and the ARM64/SDK builds do not establish target compatibility or acceptance.

## 16. Security, resource and recovery review

- No secrets, credentials, tokens or VPS IP addresses were added; diff and new-file scan for IPv4-like literals returned none; `[VPS_IP_REDACTED]` remains the placeholder convention.
- No new daemon, service, timer, controller, journal, inbound, virtual interface, dependency or privilege was added.
- Candidate writes remain bounded to 1 MiB, deterministic, atomic through Storage; strict parsing rejects extra/trailing/reordered/unknown content; shared owner serializes engine and subscription updates.
- Candidate writes cannot change confirmed settings, runtime Xray, Policy Manager/nftables, last-good, rollback state or enable/disable intent.
- Management-plane and policy ownership are unchanged; no conntrack flush/deletion, no automatic Xray restart, Flow Offload rules unchanged.
- Recovery: no new runtime recovery code was added because D-06 is blocked; S-5 remains future work.

## 17. Remaining risks and blockers

- D-06 remains **BLOCKED** at P6; Phase 6 is incomplete and not accepted.
- Trusted browser-to-device identity is still unavailable in the existing ubus request context.
- Authoritative expected-egress/trial-correlated evidence from the existing selected VPN server is still unavailable without server modification, a new inbound/service or an approved alternative proof contract.
- Future Commit must resolve the residual `intent` inside whole-document `settings.json` marker boundary and the pending-candidate semantics for approved runtime-only `Enable`/`Disable` intent writes.
- Real router/LuCI browser behavior, real ubus ACL login, target network-namespace/traffic tests for new changes and target firmware behavior remain **NOT TESTED**.
- Existing WSL repository state limitation from Task 219 remains; verification used temporary exact-SHA clones and did not alter the user's WSL working repository (only temporary SDK package staging was restored).

## 18. Router/server operations

**NONE.** No SSH/router connection, package install/removal on a router, router service operation, reboot, UCI/firewall/routing/DNS/Flow Offload/VPN change, traffic test, ADB or server modification/deployment was performed. WSL use was local host verification/build only.

## 19. Final local and remote Git state

- Implementation/documentation commit `321d39a7b7876f60fbbfc91c35c0e5eb1bf11d41` was pushed to `origin/work` with normal fast-forward (`878146d..321d39a`); no force push, rebase, amend or history rewrite.
- `main` and `origin/main` remain `4ce3471c5468049f7b92ef388629e0520783b4af`.
- This report is committed as a follow-up documentation commit on `work`; the final local `HEAD`, `origin/work` SHA and clean tree status except the two protected untracked files are verified in the final owner response.

## 20. Final verdict

**S-3 CORRECTED; D-06 BLOCKED.**

S-3 candidate/confirmed/runtime corrections are implemented and host/WSL2/LuCI/SDK-build verified within the stated limits. P6 cannot be proven through the already selected existing VPN server under the approved restrictions, so D-06 remains blocked and no partial Transaction Manager, Commit, rollback, S-4 or S-5 implementation is claimed. Phase 6 is not complete, target compatibility is NOT TESTED, and no owner acceptance is claimed.
