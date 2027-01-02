# Task 267 — Phase 6 Remaining Verification and Preview Error Classification

Date: 2027-01-02. Branch: `work`. Repository: `vvidomina/vpn-manager-openwrt` (WSL worktree `/home/user/work/vpn-manager-openwrt`).

## 1. Baseline, scope and changed files

- Starting branch: `work`; starting HEAD `22e2428c0c3c6d615db24e279485ef1e2672da4c`; `origin/work` was the same commit; worktree clean at start.
- `main` and `origin/main`: `4ce3471c5468049f7b92ef388629e0520783b4af` (unchanged, not pushed).
- Task 266 accepted M-01 disposition is preserved and was not reopened. Task 266 reports and accepted Preview implementation are present in the starting baseline.
- The Windows local checkout had pre-existing unrelated modified/untracked files and was not used for task changes; all task work and commits are on `work` in the WSL worktree.
- Implementation commit: `854cf31f8d5c41328fe7983f9ea15a1beaaa7d14` (`fix: classify Builder preview validation errors by origin`).
- Report/documentation commit: `23ee038b496cb402073da99536001f5f11a205f6` (a follow-up commit only records its SHA).
- Changed files: `luci/htdocs/luci-static/resources/view/vpnmanager/profiles.js`; `tools/luci/check-routing-editor.js`; this report; `ROADMAP.md` (Task 267 status entry only).
- No router state-changing operation, traffic test, UCI/firewall/routing/DNS change, service start/stop/restart, installation/removal, reboot, GeoData download, subscription update or persistent-data change was performed.
- `AGENTS.md`, `tools/build-test.sh`, `tools/test-install.sh`, `tools/test-remove.sh` and `main` were not edited. No secrets are included.

## 2. Normative references for the remaining Phase 6 items

| Item | Normative references |
|---|---|
| Preview error classification | Task 267 owner decision to correct the Task 266 minor Preview error-classification issue; Task 266 accepted Preview contract (`analysis/11`, `analysis/12`, `analysis/266-routing-profile-builder-xray-preview-report.md`) |
| D-49 / Scenario 286 | `analysis/14-stage2-decisions.md` D-42, D-43, D-44, D-48, D-49; `analysis/17-requirements-matrix.md` REQ-225–REQ-231; `analysis/23-test-plan.md` Scenarios 285–286; `analysis/10-stage2-architecture.md` §16.11; `analysis/256-geodata-filename-ownership-and-lifecycle-report.md` |
| D-54 Flow Offload | `analysis/14-stage2-decisions.md` D-27, D-54; REQ-233, REQ-203, REQ-213; `analysis/23-test-plan.md` D-54 capability scenarios |
| Scenario 290 | `analysis/14-stage2-decisions.md` D-37, D-46, D-47, D-56; REQ-219, REQ-133, REQ-217, REQ-229; `analysis/20-state-machines.md` §5 / no-server lifecycle; `analysis/23-test-plan.md` Scenarios 276, 290, 291 |
| LAN-to-LAN / router-originated exclusion | `AGENTS.md` §4 (capture exclusions) and §6 (Samsung SM-A500F only; other devices passive-check only; router-originated traffic restriction); D-55/REQ-239; `analysis/225-phase6-task214-stageb-samsung-routing-verification.md`; `analysis/263-happ-router-verification-report.md` |
| Task 264 restart deviation | `AGENTS.md` §6; `analysis/264-canonical-roscomvpn-source-verification-report.md`; `analysis/263-happ-router-verification-report.md` (Task 264 correction and restoration section); `ROADMAP.md` Task 263/264 entries; `/home/user/work/task263-work/restore.py` and `results/restore.json` |

## 3. Installed router read-only inspection

Read-only SSH inspection only; no remote command changed files, services, firewall, routing, UCI or data.

- Installed Test Build: `20270102T093631Z-1b4e1e8`; manifest `build_sha256=3ba46c3ecc22a6d4fca70275b3c086131fe6b1ff9cef42551c989224ec0acfc2`; `installed_at=2027-01-02T09:46:59Z`; manifest status `installed`; 17 payload files. This is the Task 266 build.
- Service: `/etc/init.d/vpnmanager status` = `inactive` (rc 3); no `vpnmand` and no `xray` process.
- Persistent settings: `intent=disabled`; `active_profile_id=prf_default`; `selection_mode=auto`. Profiles: `Restricted`, `Default` only. `servers.json` / `subscriptions.json` are preserved pre-existing data; count-only read shows 3 server records and 1 subscription record; their hashes match the Task 266 final baseline.
- Data hashes match the Task 266 final values: `settings.json 262123e1...`, `settings.candidate.json 6ca34b5d...`, `settings.confirmed.json bc2b40dd...`, `profiles.json e8437911...`, `devices.json 9e9b6e49...`, `servers.json cb77cdb2...`, `subscriptions.json 0ac3e557...`, `geodata.json bf01dc01...`, `audit.jsonl 5b262870...`.
- GeoData: `/etc/vpnmanager/geodata.json` has `datasets: []`; `/usr/share/xray` is empty. No owned GeoData asset exists on the target.
- Interception/policy: only `table inet fw4`; no `vpnmanager:tproxy-input` admission rule (`ADMISSION_ABSENT`); default IP rules only; no route table 1000; no `/etc/rc.d` vpnmand/vpn manager autostart links.
- Flow Offload: `/etc/config/firewall` contains no `flow_offloading` or `flow_offloading_hw` directive (read as disabled for both by the implemented probe); `nft list ruleset` contains no flowtable. This is a read-only observation of the disabled state only, not a refusal test.

## 4. Preview error-classification correction and regression results

- Problem: the Preview catch handler always set the validation line to `Проверка Xray не пройдена` even when profile parsing/validation failed before Xray verification or validation ran.
- Change (`854cf31`): added `previewValidationText(err)` in `profiles.js` and used it in the Preview error handler:
  - profile/config validation codes (`VM_ERR_VALIDATION`, `VM_ERR_INVALID_ARGUMENT`, `VM_ERR_FORBIDDEN`) without an Xray validation invocation show `Профиль или правило не прошли проверку. Проверка Xray не выполнялась. Внесённые изменения сохранены в редакторе.`;
  - actual `xray run -test rejected` errors show `Проверка Xray не пройдена.`;
  - Xray version/missing-binary and other non-validation failures show `Проверка Xray не выполнена.` and do not claim a profile rejection or an Xray rejection.
- Existing `previewErrorKind` behavior, redaction, unsaved Builder payload, non-mutating Preview semantics and API/compiler/Apply paths are unchanged.
- Focused regression tests added in `tools/luci/check-routing-editor.js`: one pre-Xray profile validation error and one real Xray rejection, asserting distinct status/validation text, preserved unsaved edits, and no Save/Apply RPC calls. Existing Preview success, redaction, GeoData failure, non-mutation and builder checks still pass.
- Result: `node tools/luci/check-routing-editor.js` PASS (`PASS LuCI routing editor (visual/JSON sync, GeoData, HAPP, transactional apply)`); `node --check profiles.js` PASS; `go test -count=1 -run TestTask266 ./internal/api ./internal/engine` PASS; `git diff --check` PASS.
- No new ARM64 Test Build was built in Task 267: no Go/Xray code changed, target installation is not authorized, and the UI-only correction is covered by the focused host UI check. A future authorized target window must build a Test Build containing `854cf31` before target UI verification.

## 5. D-49 / Scenario 286 — GeoData target lifecycle

### Existing host/source evidence mapped to required behavior

| Required behavior | Implementation inspected | Existing/new evidence | Environment | Result |
|---|---|---|---|---|
| Explicit user-initiated Download; no automatic bootstrap | `internal/geodata/download.go` `Download`; `internal/api/profiles.go` `geodata_download`; `luci/.../profiles.js` Download action | `TestDownloadExplicitOnlyAndAtomicSharedLibraryPublication` (rerun); test proves no network activity before explicit `Download`; Task 253/265 evidence unchanged | Host | PASS |
| Resource location and owned filename convention | `geodata.DefaultAssetsDir=/usr/share/xray`; `OwnedFileName` = `ovpnmngr_<kind>_<id>.dat`; `library.go` validation | `TestOwnedNamingValidationRejectsLegacyAndOtherNames`; `TestDownloadExplicitOnlyAndAtomicSharedLibraryPublication` (rerun); Task 256 host evidence | Host | PASS |
| Registry consistency | `library.go` load/save validation, atomic registry writes, delete/recovery guards | `TestSharedLibraryRegistrationUploadReferencesAndDeleteGuards`; `TestDeleteRegistrySaveFailureRestoresDatasetAndPreservesRecovery` (rerun); Task 256 evidence | Host | PASS |
| Resource availability to pinned Xray v26.11.9 and native updater reload | `internal/xray/compiler.go` `ext:<file>:<category>` and geodata asset mapping; `internal/xray/geodata_runtime_test.go` | Reused valid host evidence: `TestRealPinnedAssetsAcceptedByHostXray`, `TestHostXrayNativeUpdaterReplacesPrefixedAssets` (Task 256/253; source unchanged); native updater accepted prefixed filenames, downloaded/replaced both assets and reloaded | Host (pinned Xray v26.11.9) | PASS (reused) |
| Download failure preserves previously usable resource/registry and recovery after failure removal | `download.go` temp-file validation/publication; tests | `TestDownloadFailuresPreservePreviousValidDataset` (HTTP error, invalid data, interrupted transfer, size limit, timeout, redirect rejection; prior dataset/registry survive; rerun) | Host | PASS |
| Target resources, overlay/temp space, updater schedule/reload, failure injection, recovery, RSS/CPU/live-traffic behavior (Scenario 286) | Native Xray updater ownership; no custom updater | No target test executed; target GeoData registry is empty and `/usr/share/xray` is empty; download/asset mutation and service/updater operations are not authorized | Target | NOT TESTED / BLOCKED |

Remaining risk/decision: target-only D-49/Scenario 286 behavior (file/space measurements, updater reload, low-memory/storage and hard-kill behavior, live-traffic impact) remains unverified. No GeoData asset, registry entry or service state was changed. Scenario 286 exact operation-specific permissions are listed in §10.

## 6. D-54 — Flow Offload refusal

- Implementation inspected: `internal/policy/capability.go` (`FlowOffload`, shared read-only UCI + nftables probe; unknown when either probe fails; never reports unknown as disabled), `internal/policy/exec.go` (`FlowOffloadConfig`, read-only `/etc/config/firewall` parser; malformed/missing/unreadable values are errors), `internal/policy/backend.go` Stage/Apply capability preflight and revalidation, `internal/api/features.go` status projection.
- Host tests independently checked and rerun:
  - `TestFlowOffloadCapabilityStates` covers both disabled, software enabled, hardware enabled, UCI probe error/unknown, runtime flowtable, nft inspect error/unknown; asserts `FlowOffload` result, warning and Stage refusal with `VM_ERR_CAPABILITY`.
  - `TestStagePreflightCapabilityRefusals` covers software/hardware enabled and UCI probe failure/malformed UCI; asserts refusal and no kernel mutation (`nft`/`ip` not invoked).
  - `TestCriticalCapabilityRevalidation` covers enabled/unknown before and during Apply, asserts refusal and no kernel resource publication/mutation; status detects runtime flowtable/offload without modifying it.
  - `TestFlowOffloadConfigProbeStates` covers UCI parser states; source inspection confirms no UCI write path.
- Result: `go test -count=1 -run 'TestFlowOffloadCapabilityStates|TestStagePreflightCapabilityRefusals|TestCriticalCapabilityRevalidation|TestFlowOffloadConfigProbeStates' ./internal/policy` PASS.
- Target read-only observation: both settings are not present in `/etc/config/firewall` and no runtime flowtable exists (disabled state, §3). This does not test refusal.
- Target refusal for enabled hardware/software and unknown/unreadable state: **NOT TESTED / BLOCKED** pending separate permission for UCI modification/fault injection, firewall reload if needed, service start and Apply attempt. It is not hardware-tested. No UCI setting was changed.

## 7. Scenario 290 — subscription/server/no-server lifecycle

- Exact Scenario 290 requirements (`analysis/23-test-plan.md` 290; D-37; REQ-219) mapped below. No router subscription/server/profile/service state was changed.

| Scenario 290 behavior | Implementation inspected | Existing/new evidence | Environment | Result |
|---|---|---|---|---|
| Update success applies updated set and preserves manual preference/valid override | `internal/subscriptions/manager.go` `updateLocked`, `reconcileOverride` | `TestUpdateReplacesSetAndPreservesOverride`; `TestUpdateResetsOverrideWhenServerIsGone` (rerun) | Host | PASS |
| Update failure preserves last-known-good set, manual selection and records failure | `updateLocked`, `failUpdate`, candidate writes | `TestUpdateFailurePreservesPreviousSet`; `TestTask265UpdateFailureModesPreservePreviousSetAndSelection` (unsupported, empty, malformed JSON, network failure); selection compensation tests (rerun) | Host | PASS |
| Subscription removal deletes its servers and leaves profiles/rules untouched | `Manager.Remove`; profiles are not touched by subscription store publication | `TestRemoveDeletesServers`; `TestRemoveServersWriteFailureChangesNothing` (rerun); source review confirms no profile/rules mutation path | Host | PASS (source + test; no dedicated profile-preservation assertion) |
| Last subscription may be deleted; no-server state keeps Xray stopped; autostart cannot start; adding subscription later does not auto-start; preference/override not dangling | `engine.Enable` refuses no enabled server (`no enabled server to activate`); subscriptions Add/Remove do not call engine start; Test Build installer rejects/creates no `/etc/rc.d` links and does not start service | Source inspection; Task 266/263 target observations of disabled-intent/no-autostart/test-install refusal; no dedicated host daemon lifecycle test for zero servers | Host source; target NOT TESTED | NOT TESTED / BLOCKED (target) |
| Individual active/inactive server deletion | Registry exposes `subscriptions.update/remove` (no separate server-delete method); disappearance cleanup is implemented through update/removal | Existing tests above cover disappearance/reset; no literal per-server delete API exists in the current contract | Host | NOT TESTED (literal per-server deletion not applicable to current API; owner may clarify if intended) |
| Warning before restart-causing change and controlled Apply | D-56 warning + confirm exists in `overview.js` (enable/disable) and `devices.js` (mode/delete); `profiles.js` Profile `Применить` calls `vpnmanager.profiles.apply` without a pre-call `window.confirm` warning | Source inspection; Scenario 331 partially records only overview/devices warning source evidence; no target UI test | Host source; target NOT TESTED | NOT TESTED / possible gap reported for owner decision (not changed in Task 267) |
| Target service/Xray lifecycle transitions and autostart across upgrade | Requires router service start/stop, Apply/activation, subscription data changes and possibly Test Build/reboot | No router operation authorized | Target | NOT TESTED / BLOCKED |

Remaining risk/decision: Scenario 290 target lifecycle (update/add/remove/persistent-data effects, no-server start/stop, autostart across upgrade, controlled restart warning) remains unverified and requires separate named permissions. The missing pre-call warning on the Profiles `Применить` action is reported as a source-level Scenario 290 observation; Task 267 did not silently change Apply UI behavior. No router subscription, server, profile or service state was changed.

## 8. LAN-to-LAN and router-originated traffic exclusions

- Source-level exclusions inspected: `internal/policy/affinity.go` / generated prerouting policy starts with `iifname != "br-lan" return`, then `fib daddr type local return`; attachment is only `inet prerouting`, so router-originated OUTPUT traffic and non-`br-lan` ingress do not enter capture; L2-switched LAN-to-LAN frames do not reach `inet prerouting`.
- Host integration evidence: `TestNamespaceTask214Exclusions` in `internal/policy/namespace_task214_linux_test.go` uses isolated Linux network namespaces with virtual client peers/upstream and confirms LAN-to-LAN TCP/UDP delivery direct and router-originated TCP/UDP bypass. This is host namespace evidence, not AX3000T physical traffic evidence, and was not rerun in Task 267.
- Target evidence reused from Task 263: LAN-to-LAN capture exclusion is structurally verified only; router-originated traffic was not captured; target traffic-level exclusion was not completed. Actual traffic-level target verification remains **NOT TESTED / BLOCKED** under current `AGENTS.md` §6 restrictions: network tests must use only Samsung SM-A500F, other devices are passive-check only, and router-originated traffic must not be generated. A second LAN peer for LAN-to-LAN or a router-originated probe would violate the current restriction; no permitted substitute topology exists without changing router/device state or restrictions.
- No prohibited traffic test was performed. Owner decision is required: authorize an explicit compliant procedure/exception (for example a named additional LAN source and router-originated probe procedure) or explicitly accept the existing structural/host namespace evidence as residual risk. The requirement is not relabeled PASS.

## 9. Task 264 historical service-restart authorization deviation

- Exact operation: `/etc/init.d/vpnmanager restart` in `/home/user/work/task263-work/restore.py` step 6 ("Restart service to clear stop-state DIRECT-fallback policy and return to clean disabled state"); `results/restore.json` records `service_restart: "RC:0"` and final state has disabled intent, no Xray and vpnmand present. The operation cycled service state; exact pre/post PIDs are not recorded in the available result file, so no PID-change claim is made.
- Authorization at the time: Task 263 report constraints mention "service start/stop/restart", but the Task 263 ROADMAP entry does not state restart authorization and no verbatim owner-approved Task 263 instruction/decision explicitly authorizing this exact restart is preserved in repository history. `AGENTS.md` §6 requires explicit approval for service restart and named scope; approval for start/stop is not approval for restart. The report statement is implementer-authored, not independent owner approval.
- Conclusion: the operation exceeded the documented scope; success, Task 263 completion and later Task 266 acceptance do not establish authorization. It is not a product defect and no history was rewritten.
- Owner disposition remains **BLOCKED (owner decision)**. Smallest decision needed: record explicitly whether the Task 263 step-6 `/etc/init.d/vpnmanager restart` is accepted as an approved historical deviation or confirmed as an unauthorized deviation; no retroactive authorization is assumed.

## 10. Exact target-test procedures and operation-specific permission requests

These procedures were NOT executed. Each requires separate explicit owner permission for the named operations; a generic permission request does not cover them.

- **D-49 / Scenario 286 GeoData target lifecycle.** Preconditions: record `/etc/vpnmanager/geodata.json`, `/usr/share/xray` contents/free space and hashes; owner grants separately: (a) explicit Builder `geodata_download` for named public RoscomVPN GeoIP/GeoSite URLs (downloads/replaces assets and updates `/etc/vpnmanager/geodata.json`); (b) service start and profile Apply using those datasets; (c) temporary owned updater schedule change if the 24h schedule must be shortened; (d) controlled fault injection (invalid/corrupt payload, interrupted download, missing asset, updater reload failure/kill mid-swap) and any required service/Xray restart; (e) restore/delete test GeoData datasets and registry to pre-test state and stop the service; explicit reboot only if the owner separately authorizes it (not recommended). Steps: baseline hashes/space; Download; verify owned filenames/registry and no Apply/restart; start/Apply profile and observe reload/logs/time/RSS/CPU and new-vs-established behavior; inject each approved failure and verify last-known-good/registry behavior and recovery; restore hashes/state and verify final disabled/inactive/no-interception state.
- **D-54 enabled/unknown refusal.** Preconditions: owner separately grants (a) manual change to `/etc/config/firewall` `flow_offloading` / `flow_offloading_hw` (operator change; VPN Manager must not change UCI) and firewall reload to create enabled/unknown state; (b) service start and profile Apply attempt; (c) restore the original firewall configuration/reload and stop the service. Steps: record original UCI/runtime state; set one setting enabled (software and hardware cases), attempt Apply and verify `VM_ERR_CAPABILITY` refusal, actionable diagnostic, and no nft/ip policy mutation; induce unknown via malformed/unreadable config or probe failure and verify refusal without treating unknown as disabled; restore original values, reload firewall, verify disabled state and unchanged hashes.
- **Scenario 290 target lifecycle.** Preconditions: owner separately grants (a) subscription update/add/remove and persistent server/subscription/settings changes; (b) service start/stop and profile Apply/activation; (c) restore pre-test persistent data from pre-recorded hashes/copies and stop the service; (d) if traffic assertions are required, complete the per-scenario Samsung SM-A500F preflight in `AGENTS.md` §6 and obtain separate traffic-test permission. Steps: record hashes/selection/override; perform update success/failure with safe fixture and verify last-known-good/manual selection; remove subscription and verify servers removed while profiles/rules remain; delete last subscription and verify Xray stopped/no autostart/no dangling preference; add subscription later and verify no automatic start; verify autostart preference and across-upgrade behavior only in an authorized install/upgrade window; confirm Profile Apply restart warning behavior (including the source gap in §7); restore data/state and stop service.
- **LAN-to-LAN / router-originated exclusion.** Owner must either explicitly authorize a named additional LAN-to-LAN test topology and a router-originated probe procedure as exceptions to `AGENTS.md` §6 restrictions, or explicitly accept current structural/host namespace evidence as residual risk. No procedure is performed under Task 267.

## 11. Reproducible commands and outputs for new evidence

Run from `/home/user/work/vpn-manager-openwrt` unless noted.

- Preview/UI: `node tools/luci/check-routing-editor.js` — PASS (Windows Node v26.13.1; executed from a temporary Windows copy of the checked files because Windows Node cannot resolve a WSL UNC cwd; temp copy removed); `node --check luci/htdocs/luci-static/resources/view/vpnmanager/profiles.js` — PASS.
- `go test -count=1 -run TestTask266 ./internal/api ./internal/engine` — `ok internal/api`, `ok internal/engine`.
- `go test -count=1 -run 'TestFlowOffloadCapabilityStates|TestStagePreflightCapabilityRefusals|TestCriticalCapabilityRevalidation|TestFlowOffloadConfigProbeStates' ./internal/policy` — ok 0.056s.
- `go test -count=1 -run 'TestUpdateReplacesSetAndPreservesOverride|TestUpdateResetsOverrideWhenServerIsGone|TestUpdateFailurePreservesPreviousSet|TestRemoveDeletesServers|TestTask265UpdateFailureModesPreservePreviousSetAndSelection|TestUpdateFailureBeforePublicationKeepsSelection|TestUpdateCompensationFailureDoesNotRetainInvalidSelection|TestRemoveServersWriteFailureChangesNothing' ./internal/subscriptions` — ok 0.547s.
- `go test -count=1 -run 'TestDownloadExplicitOnlyAndAtomicSharedLibraryPublication|TestDownloadFailuresPreservePreviousValidDataset|TestSharedLibraryRegistrationUploadReferencesAndDeleteGuards|TestOwnedNamingValidationRejectsLegacyAndOtherNames|TestDeleteRefusesExistingBackupAndPreservesRecoveryData|TestDeleteRegistrySaveFailureRestoresDatasetAndPreservesRecovery' ./internal/geodata` — ok 0.473s.
- Hygiene: `git diff --check` — PASS; staged diff reviewed for secrets — none.
- Router read-only commands (configured SSH host alias; no writes): manifest `cat`; `/etc/init.d/vpnmanager status`; process list; targeted settings `grep`; data `sha256sum`; `geodata.json`/`/usr/share/xray` listing; firewall `flow_offloading` grep; `nft list tables`; `nft list ruleset` flowtable grep; `nft list chain inet fw4 input` admission grep; `ip rule show`; `ip route show table 1000`; `/etc/rc.d` link check; profile name list and count-only subscription/server check.
- Historical Task 263 evidence inspected: `/home/user/work/task263-work/restore.py` step 6; `/home/user/work/task263-work/results/restore.json` line 94; Task 263 final raw output.

## 12. Skipped checks and safety confirmation

- D-49/Scenario 286 target GeoData resource/download/updater/reload/failure/recovery/RSS/CPU/live-traffic: not authorized; target GeoData registry/assets are empty and service inactive.
- D-54 target enabled/unknown refusal: not authorized to change UCI, induce probe failure, reload firewall, start service or execute Apply; only read-only disabled-state observation was possible.
- Scenario 290 target subscription server lifecycle, no-server service/autostart and autostart across upgrade: not authorized to update subscriptions, change persistent data, start/stop service, Apply/activate, install a Test Build or run traffic.
- LAN-to-LAN and router-originated target traffic-level exclusion: no permitted topology/test source exists under current Samsung SM-A500F-only and no-router-originated-traffic restrictions; not performed.
- ARM64 Test Build: not built because the task change is UI-only, no Go/Xray binary changed, and installation/activation is not authorized; no build was required for the focused Node verification.
- Existing pinned-host Xray native updater runtime test was reused rather than rerun because `internal/geodata`/`internal/xray` source is unchanged since Task 256/265; Task 267 focused Go and Node checks cover the changed/risk areas. Independent audit and owner acceptance were not performed/claimed.
- No unauthorized router state change occurred: no installation/removal/update, service start/stop/restart, reboot, UCI/firewall/routing/DNS/conntrack change, GeoData download/deletion/replacement, subscription update/modification, profile apply/activation, Xray start or traffic test. Only read-only SSH inspection commands were run; data hashes, service state, intent, policy tables/rules/routes, autostart links and GeoData registry/assets remain as in §3.
- No secrets, router address or session IDs were exposed in source, tests, report, logs or commits. Temporary Windows copy used for Node verification was removed. No unrelated cleanup or files were changed; pre-existing Windows checkout changes were preserved.

## 13. Final status

- Preview minor error-classification issue: **CORRECTED** (host-tested; target/Chrome verification of this correction NOT PERFORMED because no Test Build/install/service operation is authorized).
- Task 267 authorized scope: **READY FOR OWNER REVIEW**.
- Phase 6: **NOT ACCEPTED** (owner acceptance not claimed).
- Remaining Phase 6 blockers/owner decisions: (1) explicit operation-specific authorization for D-49/Scenario 286 target window; (2) separate authorization for D-54 enabled/unknown refusal testing; (3) separate authorization for Scenario 290 target subscription/no-server/service/autostart lifecycle and owner review of the missing Profiles Apply pre-call warning; (4) owner decision/exception or residual-risk acceptance for LAN-to-LAN and router-originated target traffic evidence; (5) evidence-based owner disposition of the Task 263/Task 264 historical service restart. No target PASS, hardware PASS, independent audit or owner acceptance is claimed.
