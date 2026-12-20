# Task No. 169 — Phase 4 Owner Acceptance, Documentation Reconciliation and Fast-Forward Merge

**Completion report. Date:** 20.12.2026. **Branch:** `work`. **Base HEAD:** `38febb7b90cbfb8733f26aef385a5a74a551321a` (Task 168). **`main` / `origin/main` before the Task 169 merge:** `4652df690ad83a3323c0f4e9ad917ddf88a85d6f`.

**Task type:** documentation and Git integration only. No production code, LuCI, script, package, configuration, SDK, toolchain, dependency or router state was changed. No router access, target test, install, package operation, firmware change, sysupgrade, reboot, backup restore or new target test window occurred.

**Owner decision: Phase 4 is ACCEPTED BY OWNER on 2026-12-20**, with the explicitly accepted external `apk-tools 3.0.5` limitation. C-11 remains a historical target **FAIL** and is not relabelled PASS. T-08 and T-14 remain **PARTIAL** under their normative criteria. Phase 5 and later phases are not accepted.

## 1. Preflight and starting state

The preflight was executed before any modification:

- Local branch `work` at `38febb7b90cbfb8733f26aef385a5a74a551321a`; `origin/work` at the same commit.
- `main` and `origin/main` at `4652df690ad83a3323c0f4e9ad917ddf88a85d6f`.
- `main`, `origin/main` are ancestors of `work` (`git merge-base --is-ancestor` returned 0); 101 commits were between `main` and `work`; Task 168 (`38febb7`) is present in `work`; `main` has no unrelated changes.
- Worktree status showed no staged or unstaged changes and only the two preserved untracked files:
  - `.wsl_tmp_config` (2,492 bytes, SHA-256 `e77270a2f7723896be4cd5a10a0a6ce976cfeae224a07aae2362f224f75b3e64`);
  - `task77-documentation-corrections.patch` (64,818 bytes, SHA-256 `a8ca9457a3ec6ceb9c20d86f85c203bdc49a4af34dc7c1babddd290b20feed6d`).
- The complete `main..work` diff (234 files, 47,413 insertions, 1,011 deletions) is the accepted Phase 4 history plus earlier Phase 4 tasks; Task 169 changes only documentation and is fast-forwarded without a merge commit or rebase.

No stash, reset, clean, rebase, force-push, branch deletion or history rewrite was used.

## 2. Owner acceptance decision recorded

The owner's explicit Phase 4 acceptance was recorded in `analysis/14-stage2-decisions.md` §1.7 and reflected consistently in the canonical documents:

- **Phase 4 accepted by owner**, acceptance date **2026-12-20**.
- Acceptance is **with the explicitly accepted external `apk-tools 3.0.5` limitation** already recorded in `analysis/14` §1.6 (Task 167). `apk-tools 3.0.5` ignores the `pre-deinstall` exit status in the purge path; this is an upstream/platform defect outside VPN Manager, not a VPN Manager implementation defect.
- **C-11 remains a historical target FAIL.** It is not relabelled PASS. Acceptance does not claim the external defect is fixed or that the original C-11 requirement passed.
- **T-08 and T-14 remain PARTIAL** under their normative expected results. Their criteria are not weakened and the rows are not turned PASS.
- **Residual risk retained:** a failed `pre-deinstall` hook may not prevent package removal, and a live process may remain after package files are removed (user data and logs are preserved; the hook does not kill by PID file or delete lock/PID state).
- **Before release:** verify the exact target package-manager version and the upstream fix status, and repeat the relevant package lifecycle test. Do not assume a fix.
- **Scope boundary:** acceptance does not accept Phase 5 or later phases and does not change D-06/Phase 6, the W-03 numeric resource threshold question, Phase 8/9 upgrade/sysupgrade/reboot obligations, requirements, criteria or architecture.

## 3. Files changed

Documentation only:

- `analysis/14-stage2-decisions.md` — added §1.7 owner Phase 4 acceptance record (acceptance date, external limitation, historical statuses, residual risk, pre-release verification, unchanged scope).
- `ROADMAP.md` — updated the top status summary, Phase 4 current status and active implementation-status list, Phase 4 and Roadmap-maintenance Task 169 status changes; dated historical readiness statements in Phase 4/status entries were marked as past-state and superseded.
- `analysis/00-README.md` — updated revision status, current `main`/working-branch/product-stage fields, added the Task 169 status paragraph and dated-status note, updated report-index rows and added rows 173/174.
- `analysis/141-phase4-target-evidence-matrix.md` — recorded owner acceptance in the preamble and C-11/T-08/T-14 status cells, marked Task 167/168 readiness statements as historical/superseded, added Task 169 additions with preserved statuses and pre-release requirement.
- `README.md` — updated Phase 4 implementation status from "work branch, not merged" to accepted and merged, with the preserved C-11/T-08/T-14 statuses and accepted external limitation; updated the closing status paragraph.
- `analysis/11-stage2-component-contracts.md` — updated the Phase 4 implementation note from not merged to accepted and merged.
- `analysis/13-stage2-data-models.md` — updated the Phase 4 implementation note from not merged to accepted and merged.
- `analysis/17-requirements-matrix.md` — marked Task 148/154/150 historical Phase 4 readiness statements as superseded by the Task 169 acceptance; technical traceability unchanged.
- `analysis/23-test-plan.md` — marked the Phase 4 host-evidence section as historical and noted acceptance and merge.
- `analysis/52-runtime-integration-plan.md` — added the Phase 4 owner acceptance confirmation to the package-removal owner decision note.
- `analysis/71-lifecycle-scripts-spec.md` — added the Phase 4 owner acceptance confirmation to the §8.4 owner decision note.
- `analysis/173-task169-completion-report.md` — this report.
- `analysis/174-task169-independent-audit-report.md` — independent audit report.

Protected untracked files were not modified, staged or committed. No code, package, configuration, generated artifact, test or unrelated roadmap scope was changed.

## 4. Consistency audit result

- Phase 4 acceptance is recorded as **ACCEPTED BY OWNER** on 2026-12-20 with the accepted external `apk-tools 3.0.5` limitation in `analysis/14` §1.7, `ROADMAP.md`, `analysis/141`, `analysis/00-README.md`, `README.md` and the affected normative notes.
- C-11 historical target **FAIL** is preserved everywhere; no document relabels it PASS or claims the external defect is fixed.
- T-08 and T-14 remain **PARTIAL** in `analysis/141`, `ROADMAP.md`, `analysis/00-README.md` and reports; no criterion was deleted, reworded to weaken it or silently satisfied.
- Task 148/150/154/157/159/160/161/163/164/164-C1/165/165-F1/167/168 evidence remains represented as recorded. Task 152 harness-only direct/blackhole fallback evidence is distinguished from the Task 165-F1 exact product-generated `direct_on_failure=false` fail-closed verification.
- D-06 and the Phase 6 boundary are unchanged (`analysis/14` §1.5/§1.7, `analysis/10`, `analysis/11`, `analysis/12`, `ROADMAP.md`).
- Phase 4 acceptance does not imply acceptance of Phase 5 or later phases.
- Current-status text in active documents does not say Phase 4 is BLOCKED or awaiting owner acceptance. Dated historical entries and historical reports retain their time-of-writing readiness statements, explicitly marked as historical/superseded; historical test results (C-11 FAIL, T-08/T-14 PARTIAL, Task 152 results) are not rewritten.
- No document falsely claims every Phase 4 criterion is PASS: T-08/T-14 PARTIAL, C-11 historical FAIL, C-09 limitations, the accepted `apk-tools` limitation and W-03/D-06 OUT OF PHASE items remain explicit.

## 5. Checks

- `git diff --check` passes on the Task 169 working-tree diff and after staging (`git diff --cached --check`).
- Diff scope: only the intended Markdown documentation files above; no changes under code, LuCI, scripts, build/package sources, tests or configuration.
- Searches for stale current-status wording, C-11/T-08/T-14 status, Task 152 wording distinction, Phase 5 boundary and D-06 boundary were reviewed.
- Documentation checks prescribed by the task and repository were limited to consistency review, `git diff --check` and scope checks. No target tests, router operations, package operations or full broad test suites were run; Task 169 authorizes none of them and reuses the accepted evidence.
- Independent audit is recorded in `analysis/174-task169-independent-audit-report.md`; no Critical or Major finding remains open.

## 6. Git refs, merge and limitations

- Base: `work` = `38febb7b90cbfb8733f26aef385a5a74a551321a`; `main` = `origin/main` = `4652df690ad83a3323c0f4e9ad917ddf88a85d6f`.
- The Task 169 documentation commit is on `work`; it includes this report and `analysis/174`.
- **Merge result:** after the preflight and audit checks passed, `main` was fast-forwarded to the Task 169 `work` commit (fast-forward only, no merge commit, no rebase), `main` was pushed normally to `origin/main`, and `work` was pushed normally as a fast-forward. Final `main` and `origin/main` equality and the exact accepted commit SHA were verified after the push and reported in the owner reply.
- `work` remains present and aligned with `main`; no branch was deleted. Protected untracked files remain untouched.
- **Limitations:** the external `apk-tools 3.0.5` behavior is not fixed; before release the exact target package-manager version and upstream fix status must be reassessed and the relevant lifecycle test repeated. Acceptance covers Phase 4 only; release gates and later phases remain open. Historical reports keep their time-of-writing conclusions as history.
