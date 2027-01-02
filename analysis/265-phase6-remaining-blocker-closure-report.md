# Task 265 — Phase 6 Remaining Blocker Closure Report

Date: 2027-01-02. Branch: `work`.
Starting HEAD: `e5a9328bd8a529d8bd3a0866dfa2d30c4f633c36`; `origin/work` was the same `e5a9328`; `main` / `origin/main` remain `4ce3471c5468049f7b92ef388629e0520783b4af` (unchanged).
Implementation commit: `1451ceccf20a49df668c252f4e9f56bf27dec934`.
Documentation/report commit: `e3c7c974b29d21fab44305903301d04d7cec8298` (a follow-up commit only records this SHA).
Test Build: `20270102T053224Z-1451cec` (ARM64 Test Build layout under `build/task265-test`, not installed).
Worktree: clean at the starting baseline; clean after the documentation commits; no untracked task files remain.

## 1. Status summary

| Status | Result |
|---|---|
| Implemented | Yes — Overview/status state derivation fixed at the status boundary; focused tests added for subscription update failures, Flow Offload read-only probing and exact canonical HAPP deeplink; D-48 normative text reconciled with the preserved Task 253 explicit Download approval |
| Host-tested | Yes — focused regression tests, `gofmt`, `go vet ./...`, `go build ./...`, full `go test ./...` with environment-dependent `cmd/vpnmand` failures separated below, `git diff --check` |
| Built | Yes — ARM64 Test Build `20270102T053224Z-1451cec`, source `1451cec`; no install or official APK |
| Independently audited | **NO** |
| Hardware-tested | **NO new hardware test in Task 265**; Task 263 target evidence is reused only within its recorded scope |
| Owner-accepted | **NO** — Phase 6 remains **NOT ACCEPTED** |

Conclusion for Task 265 authorized offline scope: **READY FOR OWNER REVIEW** (not Phase 6 acceptance).

## 2. Requirements reviewed and authoritative sources

Reviewed current `work` documents: `AGENTS.md`; `ROADMAP.md` Phase 6 and Tasks 251–264; Analysis 10 §16.11 (D-48/D-49 GeoData updater/bootstrap); Analysis 11 geodata updater ownership; Analysis 12 API/ubus status; Analysis 13 data models; Analysis 14 decisions D-42, D-48, D-49, D-52/D-54/D-56 and §23 Task 253 record; Analysis 17 REQ-219, REQ-225–REQ-231; Analysis 18 priority model; Analysis 20 state machines; Analysis 23 Scenarios 284–286/290/292; Analysis 253 report §6; Analysis 263 report; Analysis 264 report. Applicable owner decisions: D-06/D-56 Apply/rollback/recovery, D-37 subscription lifecycle, D-42/D-43/D-44/D-48/D-49 GeoData, D-54 Flow Offload, D-55 management-plane protection, D-56 Apply; GeoData storage decision of 2026-12-31.

## 3. Blocker matrix

| Item | Classification | Evidence / remaining action |
|---|---|---|
| Overview `STARTING`/`not_implemented` while Xray active | **Confirmed product defect — fixed** | Root cause and fix in §4.1; host regression test passed; no new hardware test |
| Subscription update success/failure preserves last valid set | **Implementation verified on host** | Existing tests plus new network/empty/malformed failure tests (§10); no router subscription update in Task 265; Scenario 290 router lifecycle remains NOT TESTED |
| D-54 Flow Offload enabled/unknown refusal and no UCI mutation | **Implementation verified on host** | Existing and new read-only tests (§8); Task 263 hardware evidence covers only both-disabled state; enabled/unknown refusal NOT router-tested |
| D-06/D-56 validation/start/policy/rollback/recovery paths | **Implementation verified on host**; Task 263 successful Apply is **Hardware-tested within exact recorded scope** | Reused Task 223/224/262 host evidence; `internal/txn` full suite passed; router failure injection/rollback/recovery remains NOT TESTED (host only) |
| Canonical RoscomVPN HAPP deeplink via existing preview/import path | **Implementation verified on host** | Exact upstream fixture test passed (§11); Task 263 router evidence covers semantic JSON-derived profile, not exact URI bytes |
| D-48 initial provisioning documentation versus Task 253 explicit Download approval | **Confirmed documentation conflict — fixed** | Approval trace and disposition in §6; D-48 dependent documents updated minimally; no new downloader and no storage change |
| D-49 / Scenario 286 native updater target resources, reload, failure/recovery | **Hardware evidence still required** | Procedure, permissions, stop conditions in §7; no router test performed |
| LAN-to-LAN and router-originated traffic exclusion end-to-end proof | **Hardware evidence still required / Owner decision required** | Task 263 structural nft/kernel evidence and incidental router curl observation only; end-to-end LAN-to-LAN and router-originated tests not completed and cannot be completed under Samsung-only/no-router-originated-traffic restrictions (§9) |
| Task 264 historical `/etc/init.d/vpnmanager restart` permission deviation | **Owner decision required** | Preserved without retroactive authorization; not a product defect (§12) |
| Task 261 connection-affinity blocker | **Not a Phase 6 blocker / superseded** | Superseded by D-56 revised full-restart Apply and Task 262/263 evidence |
| Pre-existing UI cosmetic findings from Task 263 (preview duplicate lines, vague GlobalProxy wording) | **Unresolved, outside Task 265 confirmed blocker scope** | Not fixed or claimed fixed by Task 265; retain as UI follow-up, not silently relabeled PASS |

## 4. Corrections

### 4.1 Overview/runtime status derivation

- **Root cause:** `state.NewSnapshot` published a Phase 1 placeholder (`STARTING` with `not_implemented`) for intent-enabled snapshots, and `vpnmanager.status` returned `snap.State`/`snap.Reason` directly without using the observed Xray process, policy synchronization, active transaction or runtime intent. LuCI Overview polls this status, so it displayed the stale placeholder while Xray was active.
- **Affected component:** status projection at `internal/api/features.go` (`statusResult`, new `deriveStatusState`/`snapshotIntent`/`statusObservations`) and honest Core snapshot reason text at `internal/state/state.go`.
- **Implementation:** status derives state from Core snapshot/config/failure states, active transaction phases (`APPLYING`, `ROLLING_BACK`), intent, Xray process observation and policy observation. A running Xray with an applied/synchronized local policy is `DEGRADED/TRAFFIC_UNVERIFIED` because real tunnel traffic (S6) is never probed; unknown process/policy is `UNKNOWN`; disabled with running process is `STOPPING`; enabled with stopped process is `STARTING` with an honest reason; policy not applied/unknown/emergency is `DEGRADED` with distinct reasons. Operation state remains separate in `vpnmanager.operation.status`; transaction state is never written over it. ACTIVE is never fabricated.
- **Regression test:** `internal/api/task265_overview_status_test.go` — `TestTask265OverviewStatusReportsDerivedRuntimeState` covers synchronized traffic-unverified, policy-not-applied, unknown policy sync/probe/provider, stopped process startup, process probe error/absent provider, disabled stopping/disabled, active transaction APPLYING, committed transaction not hiding unverified traffic, invalid config reason preservation and unresolved recovery failure preservation. Existing `TestTask262OperationStatusKeepsOperationStateDuringValidation` still passes.
- **Result:** passed on host. No router Overview re-test in Task 265; hardware verification remains available in the next separately authorized target window.

### 4.2 Subscription update failure gaps

- **Root cause:** no demonstrated defect; existing implementation/tests covered replace/preserve override, reset when gone, no cross-subscription rebind, unsupported-feed failure, storage/sync/compensation/selection failures and no-secret behavior. Distinct network failure, empty feed and malformed JSON update outcomes lacked explicit regression coverage.
- **Implementation:** no production change. Added `internal/subscriptions/task265_update_failure_test.go` — `TestTask265UpdateFailureModesPreservePreviousSetAndSelection` with subtests `invalid JSON feed`, `empty feed`, `network failure`. Each seeds two servers, pins manual selection, performs a failed Update and asserts unchanged server IDs/count, subscription state `failed`, manual selection preserved and zero secret-bearing test data.
- **Result:** passed on host.

### 4.3 D-54 read-only UCI probe

- Added subtest `probe does not modify the firewall configuration` to `internal/policy/exec_test.go` `TestFlowOffloadConfigProbeStates`; it asserts the UCI read command only (`-S firewall` read) and no commit/set/delete mutation. No production change; D-54 refusal behavior already implemented and covered by existing tests (§8).

## 5. Reused evidence and exact scope

- **Task 262 report** (`analysis/262-xray-apply-and-happ-compatibility-report.md`): host/WSL2/ARM64-build verification of revised D-56 Apply, GeoData unique case-insensitive lookup and API operation-status publication. Reused for transaction/Apply host evidence only; no new audit.
- **Task 223/224 tests in `internal/txn`** (`manager_test.go`, `core_integration_test.go`): P2/P3/P4/P5/P6 failure, rollback, recovery failure, crash/recovery, runtime-intent authority, policy serialization. The full `internal/txn` package passed in Task 265; not claimed as new tests.
- **Task 263 report** (`analysis/263-happ-router-verification-report.md`): AX3000T routing/profile/Apply evidence, Samsung-only isolation, structural management-plane/Flow Offload checks, and documented limitations. Reused only within that report's exact scope; router-originated/LAN-to-LAN end-to-end and Flow Offload refusal hardware tests were not completed there.
- **Task 253 report §6** (`analysis/253-phase6-task253-routing-geodata-import-download-report.md`): explicit user-triggered GeoData Download mechanism and its host tests; router-side download not tested.
- **Task 264 report** (`analysis/264-canonical-roscomvpn-source-verification-report.md`): canonical upstream hashes and historical Task 263 restart permission deviation.

## 6. D-48 approval trace and disposition

- Preserved source: `analysis/14-stage2-decisions.md` §23 `Task 253 — Phase 6 matcher intersections, unified HAPP/provider JSON and explicit GeoData Download (2026-12-31)`, bullet `D-52 explicit Download decision`, records that the Builder exposes an explicit Download action in the shared GeoData Library using Go `net/http`, validated public HTTPS URLs/redirects, TLS verification, timeout, redirect bound, 64 MiB cap, same-directory temporary file, shared validation/decompression and atomic publication; failure preserves the previous valid dataset; Download never triggers Apply, Xray restart or traffic change. Task 253 report §6 documents the same implemented mechanism and states Download is explicit-only (preview/import/Apply make zero network calls).
- **Disposition:** the preserved Task 253 assignment/decision authorizes explicit user-triggered Download as the one-time initial provisioning workflow (with explicit local import/upload/manual placement also supported). No new downloader was added; no package-bundled `.dat`, no automatic initial download, no hidden bootstrap, no automatic Apply/restart and no parallel updater exists. The native Xray updater remains the only periodic updater once assets exist. Storage contract is unchanged: `/usr/share/xray` with `ovpnmngr_<kind>_<stable-dataset-id>.dat` and registry `/etc/vpnmanager/geodata.json`; no `/etc/vpnmanager/geodata` and no embedded assets.
- **Documents updated minimally:** `analysis/14-stage2-decisions.md` (D-42/D-48 rows, Task 265 clarification note, supersession summary, later D-48 restatement); `analysis/10-stage2-architecture.md` §16.11; `analysis/11-stage2-component-contracts.md` geodata ownership (also corrected stale generic asset paths to the Task 256-R1 prefixed names); `analysis/17-requirements-matrix.md` REQ-226/REQ-231; `analysis/20-state-machines.md`; `analysis/21-conflicts-risks-open-questions.md` P6-03 rows/summary; `analysis/22-scope-v1.md`; `analysis/23-test-plan.md` Scenarios 284/292; `ROADMAP.md` current Phase 6 D-48 wording and Task 265 status. No `AGENTS.md` edit.

## 7. D-49 / Scenario 286 target procedure and missing evidence

Not performed in Task 265. Missing evidence: peak Xray/vpnmand RSS and CPU during native update/reload, storage/overlay/tmp/backup free space with real RoscomVPN `.dat` pair, actual update/reload timing and new-versus-established connection behavior, impact on active traffic, partial asset replacement/second-asset failure/reload failure/recovery, hard-kill or interruption mid-swap, missed schedule and missing/corrupt-file startup, and owner risk acceptance of documented native limitations.

Procedure (requires separate explicit owner authorization naming each state-changing operation and scope):

1. **Hypothesis:** with pre-existing owned datasets under `/usr/share/xray`, native Xray v26.11.9 `geodata` updater (`@every 24h`, outbound `direct`) updates/reloads without restart; measured RAM/CPU/storage remain within owner-accepted limits; failures match documented limitations and preserve last-known-good where the native swap permits.
2. **Read-only baseline first:** record `ovpn` Test Build identity, `/usr/share/xray` owned/foreign listing and hashes/sizes/mtime, `/etc/vpnmanager/geodata.json`, `df`/free space for `/usr/share/xray`, overlay, `/tmp`, `/var/backups`, baseline Xray/vpnmand RSS/CPU, Xray PID, policy/status/operation state, management-plane reachability and Samsung Always DIRECT preflight (complete per-device preflight before any traffic source use).
3. **Minimum authorized evidence:** use a separately authorized temporary controlled native update interval or approved target script to make the native updater run with real datasets; sample Xray/vpnmand RSS/CPU, reload time, logs, file hashes/mtimes, same Xray PID; verify new connections use updated data and existing connections are not promised migration; observe active traffic impact only from the authorized Samsung source with full preflight. Do not invent numeric RAM/CPU/storage thresholds; record measured values and owner acceptance status.
4. **Failure cases (if separately authorized):** simulate/observe partial pair replacement, second-asset failure, reload failure, corrupt/missing file startup, missed schedule, and hard-kill/interruption mid-swap; record file hashes, in-memory/observable state, logs and last-known-good outcome; no stronger atomic-pair/rollback/checksum/status/deadline claim may be invented.
5. **Stop conditions:** management access lost; policy `DEGRADED/POLICY_EMERGENCY`, unknown/mismatch or PROXY traffic leak; unexpected RAM/storage exhaustion or device instability; loss of last-known-good without safe recovery; any unapproved UCI/firewall/routing/DNS/conntrack mutation; any operation outside the named authorization.
6. **State-changing operations requiring separate owner authorization:** Test Build install/update/removal (only via existing `tools/test-install.sh`/`tools/test-remove.sh`), service start/stop/restart, Xray start/stop/restart, VPN activation/Apply/interception, GeoData download/deletion/replacement, subscription update or other router-originated network operation, temporary geodata cron/config change, fault injection/kill, reboot if required, and any traffic test (Samsung SM-A500F only with full Always DIRECT preflight; no router-originated traffic). None is authorized or performed by Task 265.

## 8. Flow Offload evidence and hardware limitation

- **Host evidence (D-54):** `internal/policy/exec_test.go` `TestFlowOffloadConfigProbeStates` covers both disabled, software/hardware enabled/unknown/missing/malformed/empty UCI values, runtime flowtable, probe permission/IO errors, unrelated directives and the new read-only probe subtest; `internal/policy/task200_test.go` `TestFlowOffloadCapabilityStates` checks warning/refusal for both disabled, software/hardware enabled, UCI probe error unknown, runtime software flowtable and nft inspect error unknown; `internal/policy/backend_test.go` `TestStagePreflightCapabilityRefusals`, `TestApplyFailureAndRecovery`/`TestCriticalCapabilityRevalidation` cover Stage/Apply refusal on enabled, unknown, malformed and changed-during-Apply states; `internal/api/flow_offload_test.go` `TestStatusFlowOffloadMatchesCapabilityResult` checks Dashboard honest states (`both disabled`, software/hardware enabled warnings, unknown never shown disabled, missing provider unknown warning). Missing/failed detection is never represented as disabled. No UCI mutation is performed by the application.
- **Exact hardware limitation:** Task 263 recorded software `disabled`, hardware `disabled`, warning false, and `uci show firewall` with no offload keys during target preflight. It did not exercise enabled/unknown refusal on the router; Task 265 performed no UCI or Flow Offload router test. Server-side refusal is host-tested only; no claim of router hardware test exists.

## 9. LAN-to-LAN and router-originated exclusion evidence and limitations

- Task 263 structural evidence: the `inet vpnmanager` prerouting policy rules include `meta nfproto != ipv4 return`, `iifname != "br-lan" return`, `fib daddr type local return`, and UDP/TCP 53 returns; `br_netfilter` was not loaded and `/proc/sys/net/bridge` did not exist, so bridged LAN-to-LAN traffic followed the bridge path rather than the IPv4 policy path. Task 263 also recorded an incidental router-originated `curl https://ipinfo.io/ip` returning WAN hash `c5336ae123487c4b`, while Samsung in `follow` returned VPN hash `1afbcebd79e84ccf`, consistent with router-originated traffic not being captured.
- **Limitation:** Task 263 did not complete an end-to-end second-host LAN-to-LAN traffic test and did not generate router-originated LAN-host test traffic. Under the binding Task 265/`AGENTS.md` restrictions, Samsung SM-A500F is the only permitted traffic source and router-originated test traffic must not be generated. Therefore end-to-end LAN-to-LAN exclusion and router-originated LAN-host exclusion remain **NOT TESTED** at traffic level. Task 265 did not perform traffic tests or weaken the requirements.
- **Owner decision required:** either authorize a separate target procedure with a second authorized LAN client and/or controlled router-originated read-only probe (with full per-device Always DIRECT preflight for the authorized traffic source and stop on any capture/leak/management loss), or explicitly decide how the Phase 6 acceptance treats the existing structural plus incidental evidence. Until then the traffic-level requirement stays open; structural evidence is not relabeled as an end-to-end traffic PASS.

## 10. Subscription update and last-known-good evidence

- Existing lifecycle tests cover successful update replacement, preserving manual override when still valid, resetting selection when removed, no cross-subscription rebind, unsupported-feed failure preserving the previous set/state, storage/sync/compensation/selection failures and no-secret expectations.
- New focused test `TestTask265UpdateFailureModesPreservePreviousSetAndSelection` proves malformed JSON, empty feed and network download failure each leave the last valid server set and IDs unchanged, mark subscription state `failed`, and preserve manual selection; it uses synthetic feed fixtures without real credentials or subscription secrets. `Update` retains candidate/persistence ownership through existing code; no redesign or second mechanism was added.
- Task 263's real three-server routing configuration does not prove update lifecycle; no router subscription update was authorized or performed in Task 265. Scenario 290 router lifecycle evidence remains not executed.

## 11. Exact canonical HAPP deeplink verification result

- Fixtures copied unchanged from verified upstream `hydraponique/roscomvpn-routing` commit `7246e852ac217c318c2ea1ff7cd0ebdaedac1b2b`: `internal/api/testdata/task265/DEFAULT.JSON` (1439 bytes, SHA-256 `2c5f6b2b3b183dd197f628bd492dfb9d423fc7347998a2c3e562129ae9dbf861`); `internal/api/testdata/task265/canonical_uri.txt` (1629 bytes, SHA-256 `4487588f9923836532092c6c3ac3f7d2c9f1b2674ce94f262e4eda300b531c4b`). Only the terminal file LF from `DEFAULT.DEEPLINK` was removed when creating the URI fixture; no payload byte was reconstructed or edited.
- `TestTask265CanonicalRoscomVPNDeeplink` (`internal/api/task265_canonical_test.go`) verifies: Base64 URI accepted by existing `happ_preview` (`input_format=happ_link`, URL confirmation required, route order from payload, last_updated `1798801082`); decoded payload 1205 bytes SHA-256 `f14e2fc5cea5ce7a2e13e47de85b736fc2a81d4734ea1aaecd2a85834428d4e2` ending in LF; payload without LF 1204 bytes SHA-256 `b258f92cfd05f5b1f08b72f258880a2302808302fb70b93ae298d2d7405fffa3`; semantic equality and identical 24-key top-level field order to `DEFAULT.JSON`; preview classification counts imported 10, source 2, metadata 1, deferred_phase7 8 (`DnsHosts`, `DomesticDNSDomain`, `DomesticDNSIP`, `DomesticDNSType`, `FakeDNS`, `RemoteDNSDomain`, `RemoteDNSIP`, `RemoteDNSType`), unsupported 3 (`UseChunkFiles`, `RemoteDns`, `DomesticDns`) explicitly reported; canonical source URLs `https://cdn.jsdelivr.net/gh/hydraponique/roscomvpn-geoip@202701011057/release/geoip.dat` and `https://cdn.jsdelivr.net/gh/hydraponique/roscomvpn-geosite@202612050717/release/geosite.dat` with confirmation flags; provider JSON preview normalizes identically; confirmed import registers two sources, saves one profile with 22 rules in exact block/proxy/direct order and RoscomVPN categories including `riot`/`escapefromtarkov`, and leaves both URL-only datasets pending (not auto-downloaded). No silent substitution or `escapefrotarkov`.
- Result: passed on host. No new router test; historical Task 261 URI reconstruction was not used.

## 12. Task 264 historical permission deviation

Preserved unchanged: `/etc/init.d/vpnmanager restart` occurred during Task 263 restoration without explicit owner authorization found in available records. Task 265 does not retroactively authorize, erase or repeat it; it remains a historical permission deviation requiring owner disposition. This is not a product-code defect and no code change addresses it.

## 13. Test and build results

- Focused: `go test ./internal/api ./internal/state ./internal/policy ./internal/subscriptions -run "Task265|FlowOffloadConfigProbeStates|StatusFlowOffload|C01PolicyStatus|Task262" -count=1` — passed (`api`, `state`, `policy`, `subscriptions`).
- Formatting/static/build: `gofmt -l internal cmd tools` empty; `go vet ./...` passed; `go build ./...` passed; `git diff --check` passed.
- Full suite: `go test ./... -count=1` — all packages passed except `cmd/vpnmand` environment-dependent failures. Five tests failed there because the test daemon initializes GeoData against `/usr/share/xray`, which does not exist and cannot be created by uid 1000 in this WSL2 environment: `TestFirstStartPublishesSettings`, `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204EmptyUbusWithDisabledIntentPreservesDiagnosticStartup`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown` (both enabled and disabled). The three previously documented policy-preflight environment failures (`TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown/enabled`) are among them; the same `/usr/share/xray` permission error accounts for the additional `cmd/vpnmand` failures. They are environment failures in daemon startup before status derivation, not product regressions from Task 265; all other packages, including `internal/api`, `internal/state`, `internal/policy`, `internal/subscriptions`, `internal/txn`, `internal/geodata`, `internal/happ`, passed. No `/usr/share/xray` was created and no sudo/elevation was used.
- No LuCI files were changed; no LuCI check was required or run. No secret values were found in the staged diff; canonical fixtures contain only public upstream data and synthetic test feed fixtures contain no real credentials.
- Build: `XRAY_BIN=/home/user/t220-sdk-backup/root/usr/bin/xray OUT=build/task265-test VERSION=0.2.0-lifecycle GOOS=linux GOARCH=arm64 CGO_ENABLED=0 GO=/usr/bin/go sh tools/build-test.sh` — exit 0; `BUILD_ID=20270102T053224Z-1451cec`, `SOURCE_COMMIT=1451ceccf20a49df668c252f4e9f56bf27dec934`; xray 30015648 bytes SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` (matches pinned manifest). `BUILD` SHA-256 `482c5174f93f5e6a0fe05a9773b5e74266dc1b98b1d777836ee3ddf00f4c65e0`; `install-manifest.txt` SHA-256 `325d342667af5050f479382ee38e27a12dd89f170d4a2b621adade3954ef5d4f`, 17 manifest entries; `usr/sbin/vpnmand` SHA-256 `071915bac6b12a305440255d3b28d608a64b67860b8ba73742f504833a220273`; `usr/libexec/vpnmanager/vpmtestctl` SHA-256 `cba9267845c3f7fa69c52d2f59a0987367c42149342c9c036b2017f3c13ae727`. Build was not installed; `tools/build-test.sh`, `tools/test-install.sh`, `tools/test-remove.sh` were not modified.

## 14. Files changed, commits and push status

- Implementation commit `1451ceccf20a49df668c252f4e9f56bf27dec934`: `internal/api/features.go`, `internal/state/state.go`, `internal/policy/exec_test.go`, `internal/api/task265_overview_status_test.go`, `internal/api/task265_canonical_test.go`, `internal/api/testdata/task265/DEFAULT.JSON`, `internal/api/testdata/task265/canonical_uri.txt`, `internal/subscriptions/task265_update_failure_test.go`, `analysis/10-stage2-architecture.md`, `analysis/11-stage2-component-contracts.md`, `analysis/14-stage2-decisions.md`, `analysis/17-requirements-matrix.md`, `analysis/20-state-machines.md`, `analysis/21-conflicts-risks-open-questions.md`, `analysis/22-scope-v1.md`, `analysis/23-test-plan.md`, `ROADMAP.md` (current Phase 6 D-48 wording).
- Documentation/report commit: `e3c7c974b29d21fab44305903301d04d7cec8298` adds this report and final `ROADMAP.md` Task 265 status; a follow-up commit only records this SHA. Push status is verified separately in the task completion output (fast-forward to `origin/work`); `main` remains unchanged.
- Worktree clean; no untracked task files remain; the Windows-side workspace was not used for the final changes.

## 15. Remaining owner decisions and separately authorized router operations

1. **Task 264 deviation:** owner disposition of the historical unauthorized `/etc/init.d/vpnmanager restart`; no retroactive authorization is assumed.
2. **D-49 / Scenario 286:** authorize a separate target window for the procedure in §7; operations needing named authorization: Test Build install/update/removal, service/Xray start/stop/restart, VPN activation/Apply/interception, GeoData download/deletion/replacement, temporary updater schedule/config change, fault injection/kill, reboot if required, and any traffic test (Samsung SM-A500F only with full Always DIRECT preflight, no router-originated traffic).
3. **Traffic exclusion:** owner decision on how to complete LAN-to-LAN and router-originated exclusion under the Samsung-only/no-router-originated-traffic restrictions (authorize a second source/router-originated probe procedure or explicitly accept structural/incidental evidence); no requirement is weakened or relabeled PASS.
4. **Hardware evidence still required:** D-49 resources/reload/failure/recovery; Flow Offload enabled/unknown refusal remains host-tested only and not router-tested; Scenario 290 subscription router lifecycle remains not executed. D-48 provisioning documentation now matches the preserved Task 253 approval; owner may confirm that reading during Phase 6 review, but no new product decision or downloader is required by Task 265.
5. **Owner acceptance:** Phase 6 remains NOT ACCEPTED; Task 265's conclusion applies only to its authorized offline scope.

## Conclusion

**READY FOR OWNER REVIEW**
