# Task No. 167 — Task 165-F1 Acceptance and apk-tools C-11 Decision Record

**Completion report. Date:** 20.12.2026. **Branch:** `work`. **Base HEAD:** `93c512e045f4ef48b4cebb7475bf4f5b593e774a` (Task 165-F1 closure). **`main` / `origin/main`:** `4652df690ad83a3323c0f4e9ad917ddf88a85d6f` (unchanged).

**Task type:** documentation only. No production code, package, configuration, router state, or runtime state was changed. No router access, test execution, package operation, reboot, sysupgrade or `apk-tools` operation was performed.

**Phase 4 readiness verdict: BLOCKED — not READY FOR OWNER ACCEPTANCE.** Task 165-F1 is accepted and C-11 is now an accepted external platform limitation, but remaining mandatory Phase 4 target rows are not PASS (C-01, C-02, C-07, C-08, C-10; T-08/T-14 remain PARTIAL).

## 1. Owner decisions recorded

The owner decisions were recorded in `analysis/14-stage2-decisions.md` §1.6, `analysis/52-runtime-integration-plan.md` §11.4, `analysis/71-lifecycle-scripts-spec.md` §8.4, `analysis/141-phase4-target-evidence-matrix.md`, `analysis/23-test-plan.md` (scenario 161), `ROADMAP.md` and `analysis/00-README.md`:

1. **Task 165-F1 is accepted.** Reference: commit `93c512e045f4ef48b4cebb7475bf4f5b593e774a` on `work`; completion report `analysis/167-task165-f1-completion-report.md`; independent audit `analysis/168-task165-f1-independent-audit-report.md`. Original results and limitations are preserved unchanged; the historical reports are not rewritten.
2. **C-11 historical target result remains FAIL.** The original expected result (unsafe-state package removal refused with exit 1 and files/data left intact) was not met on OpenWrt 25.12.6 `apk-tools 3.0.5`: the hook detects the unsafe state, prints a refusal and exits 1, but `apk-tools` ignores the `pre-deinstall` return in the purge path (`src/database.c:3222–3230`), removes package files and returns 0. Data/logs were preserved; no process was killed by PID file. This is not rewritten as PASS.
3. **Classification:** the failure of `pre-deinstall` cancellation is an **external `apk-tools` platform issue, not a VPN Manager implementation defect**, accepted as an external platform limitation for the current development stage. This is not a claim that the original C-11 requirement passed.
4. **No workaround:** do not implement a custom package manager, package-removal workaround, or changes to `apk-tools` as part of VPN Manager. No `apk-tools` patch, rebuild, installation or upgrade.
5. **Lifecycle verification until release:** use the available test-install and test-uninstall workflows (`tools/test-install.sh`, `tools/test-remove.sh` and the existing lifecycle tests).
6. **Pre-release reassessment:** reassess target package-manager behavior before release; do not assume it is fixed. Do not claim Alpine Linux or a later `apk-tools` release fixed it without exact-version source or reproducible test evidence.
7. **Residual risk retained:** an unsafe `apk del` can remove package files and return 0 while a live process remains until stopped manually; user data/logs remain preserved and the hook still never kills by PID file or deletes lock/PID state.
8. **No prohibited operations:** no firmware upgrade, sysupgrade, package-manager upgrade, router reboot or destructive package-removal experiment was performed for this task.

## 2. Files changed

Documentation only:

- `analysis/14-stage2-decisions.md` — added §1.6 owner decision record (acceptance, C-11, lifecycle policy, residual risk, prohibited operations).
- `analysis/52-runtime-integration-plan.md` — added dated owner decision note to §11.4 package update/removal rules.
- `analysis/71-lifecycle-scripts-spec.md` — added dated owner decision note to §8.4 normal APK removal.
- `analysis/141-phase4-target-evidence-matrix.md` — updated the Task 165-F1 preamble, C-11 row, T-08 row, T-14 row and added Task 167 additions; C-01/C-02/C-07/C-08/C-10 rows remain at their evidence-supported statuses.
- `analysis/23-test-plan.md` — updated package lifecycle scenario 161 status with Task 165/165-F1 evidence and the Task 167 owner decision; W-03 status unchanged.
- `ROADMAP.md` — updated the top Phase 4 summary, added Task 167 status change to Phase 8 scope note, Phase 4 section and maintenance section.
- `analysis/00-README.md` — updated revision date, added Task 165-F1 acceptance/C-11 status paragraph, annotated report rows 167/168 and added rows 169/170.
- `analysis/169-task167-completion-report.md` — this report.
- `analysis/170-task167-consistency-audit-report.md` — independent consistency audit.

No source, test, package, LuCI, shell or build file was changed. Protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` were left untouched.

## 3. C-11, T-08 and T-14 status rationale

### C-11

- The target test result stays historically **FAIL**. The owner decision changes attribution and acceptance, not the result.
- Recorded as an accepted external `apk-tools` platform limitation for the current development stage, not a VPN Manager implementation defect and not a PASS.
- Test-install/test-uninstall are the required package lifecycle verification methods until release.
- Target package-manager behavior must be reassessed before release without assuming a fix.
- The residual risk (process may remain after a failed removal hook) is explicitly retained.
- No claim is made that Alpine Linux or a later `apk-tools` release fixed the behavior.
- No `apk-tools` modification or new purge experiment was performed.

### T-08 and T-14

Under the normative definitions in `analysis/141` §2.1, T-08 expects "unsafe removal refuses; reboot keeps the schedule", and T-14 expects "unsafe removal refuses; reinstall works; failed install leaves no misleading active UI". On the target, unsafe removal does not refuse because of the `apk-tools 3.0.5` behavior. The owner's acceptance of the platform limitation does not change the normative expected result and does not turn either row PASS automatically. Therefore:

- **T-08 remains PARTIAL.** Clean reinstall, stopped-state removal, probe upgrade mechanics and `sysupgrade -l/-b` retention query PASS; unsafe-removal refusal expectation is FAIL on target (C-11 historical FAIL, accepted external limitation); previous-release upgrade and full sysupgrade/reboot remain OUT OF PHASE for Phase 4 and Phase 8/9 obligations.
- **T-14 remains PARTIAL.** Production APK clean reinstall, ordinary removal, startup-failure refusal/recovery, retention query, Logs integration and probe upgrade mechanics PASS; unsafe-removal refusal expectation is FAIL on target (same accepted limitation); previous-release upgrade and full sysupgrade/reboot remain OUT OF PHASE for Phase 4 and Phase 8/9 obligations.

## 4. Phase 4 readiness verdict

**BLOCKED — not READY FOR OWNER ACCEPTANCE.**

The minimum Phase 4 exit gate (import subscription → choose server/strategy/profile → generate config → validate with real Xray → start Xray → observe real process/outbound state; loopback-only real connection) is satisfied by combined Task 146/148/150/152/154/157/160/165/165-F1 evidence. Task 165-F1's closure items are accepted and are no longer outstanding work: T-03, C-04, C-05, C-14, T-05, T-07 and W-03 criteria 1–9 are PASS/closed within their recorded scope.

However, Phase 4 acceptance requires all mandatory Phase 4 criteria to be PASS or owner-approved, plus explicit owner acceptance of Phase 4 itself. The following mandatory rows remain non-PASS in `analysis/141`:

| ID | Current status | Exact remaining gap | Smallest next step |
|---|---|---|---|
| C-01 | `BLOCKED — owner authorization required` | Disabled-intent saved-config procedure under procd (including service restart) was not executed as defined | One authorized AX3000T window to execute the C-01 procedure |
| C-02 | `BLOCKED — owner authorization required` | Disabled-intent upgrade/start ordering and status not tested | Same authorized window: authorized test-build upgrade/restart order check |
| C-07 | `PARTIAL` | Built-in protection/removal refusal verified on target; Default edit acceptance recorded only by host tests | Authenticated RPC check that Default edit is accepted on target |
| C-08 | `HOST VERIFIED ONLY` | Host race tests pass; no target concurrent lifecycle/intent run (target binary not race-instrumented) | Authorized target concurrency/status procedure C-08 |
| C-10 | `HOST VERIFIED ONLY` (SDK) | Host build-guard and SDK APK metadata verified; the target row (including target refusal/conflict check with external `xray-core`) is not marked PASS | Authorized target package metadata/conflict check or explicit owner scope decision |
| T-08 | `PARTIAL` | Unsafe-removal refusal expectation not met (accepted external platform limitation, historical FAIL retained); previous-release upgrade/reboot out of Phase 4 scope | Remains PARTIAL; Phase 8/9 obligations tracked separately |
| T-14 | `PARTIAL` | Same as T-08; previous-release upgrade/sysupgrade/reboot out of Phase 4 scope | Same as T-08 |

Additional recorded status notes:

- **C-11:** historical FAIL; owner-accepted external platform limitation for the current development stage. No longer an open owner-decision blocker, but the original requirement is not PASS.
- **C-16:** PASS for Hysteria2; broader VMess/Trojan target tunnels remain separate, as recorded.
- **W-03 numeric resource threshold:** still an unapproved owner question (OUT OF PHASE; measurements recorded, no threshold invented). W-03 criteria 1–9 are PASS.
- **D-06 / `config.apply` / `config.discard`:** OUT OF PHASE, assigned to Phase 6 (owner Option 1).

No Phase 4 acceptance is claimed. `main` remains unchanged and no merge is authorized.

## 5. Consistency and validation

- `git diff --check` passes.
- Only Markdown files are changed; no production code, package, configuration or runtime change.
- Historical reports `analysis/165`, `analysis/166`, `analysis/167` and `analysis/168` remain unchanged; their time-of-writing BLOCKED recommendations are preserved as history, and report rows 167/168 plus `ROADMAP.md`/`analysis/00-README.md` point to the dated Task 167 owner decision record.
- Searches for stale C-11/T-08/T-14 wording show consistent owner-decision wording across `analysis/14`, `analysis/52`, `analysis/71`, `analysis/141`, `analysis/23`, `ROADMAP.md` and `analysis/00-README.md`.
- Independent consistency audit: `analysis/170-task167-consistency-audit-report.md`.

## 6. Git state

- Branch: `work`.
- Base HEAD: `93c512e045f4ef48b4cebb7475bf4f5b593e774a`.
- Task 167 documentation commit is the HEAD of `work` after this report (reported with its SHA in the owner reply and `git log -1`), pushed with a normal fast-forward `git push origin work`.
- `main` / `origin/main` remains `4652df690ad83a3323c0f4e9ad917ddf88a85d6f`; no merge, force-push, reset, clean, rebase or branch deletion.
- Working tree contains only the Task 167 Markdown changes committed in this task plus the preserved untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch`.
