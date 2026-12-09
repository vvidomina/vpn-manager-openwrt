# E-05 documentation reconciliation and Git consolidation (Task 98)

**Date:** 2026-12-08.
**Task:** 98 — reconcile the remaining E-05 documentation, integrate the accepted
historical results into `main`, update the obsolete preservation rules, and reduce the
repository to the agreed `main` + `work` workflow.
**Branch:** `work` (the single active task branch).
**Base:** `2ced0ec7b544a2aeea5ec7255121e57159c89c25` (`main` = `origin/main` after the
Task 95 and Task 96 merges).

No router connection, installation, service action, package operation, artifact
transfer or test execution happened in this task. Only documentation changed, and the
existing host test suites were run to confirm that the repository still passes.

## 1. Scope

| Item | Action |
| --- | --- |
| Task 80 (five unique commits) | reviewed; nothing imported, because the current plan revision already carries the content (§2) |
| Task 88 and Task 89 | the two reviewed reports were added to `main` |
| Task 94 | the execution report was added to `main` with the Task 95 §5 amendment (§3) |
| Task 90 | B-7 was closed in `analysis/80` against the PF-03 result (§4) |
| `AGENTS.md` §8 | replaced with the `main` + `work` workflow; the obsolete branch-preservation rules were removed (§5) |
| `analysis/00-README.md` | navigation, status, document ownership and currency updated (§5) |
| Git | the `work` branch was merged into `main`; the authorized obsolete branches were deleted after the merge; the stale `.tmp-main` worktree record was pruned (§6–§7) |

## 2. Task 80 five-commit review

`task-80-e05-test-plan` carried five commits that are not reachable from `main`:
`292be63`, `b2ec9ab`, `56ab982`, `cf35341`, `892fef6`. They created the E-05 plan and
the dynamic-field allowlist rule, and added the English-only Go comment rule to
`AGENTS.md`.

| Commit | Subject | Where its content lives in `main` | Import needed |
| --- | --- | --- | --- |
| `292be63` | Plan the E-05 router test window for the Xray lifecycle | `analysis/80` revision 1 – 8, and `analysis/00-README.md` | No — superseded by later revisions in `main` |
| `b2ec9ab` | Correct the E-05 test plan and add the Go comment language rule | `analysis/80`; `AGENTS.md` §2 "Code and comment language" (present, verified by text) | No — the rule is already in `main` |
| `56ab982` | Make the E-05 plan non-destructive and lifecycle-accurate | `analysis/80` §6, §13, §16; the lifecycle wording of revision 8 | No — carried by later revisions |
| `cf35341` | Make the fixed dynamic-field allowlist the only network exception | `analysis/80` §13.1 ("the sole dynamic-field allowlist") and §13.2 | No — present in `main` |
| `892fef6` | Stop diagnostic captures from granting dynamic exceptions | `analysis/80` revision 5 (M-04 fix) and §13.1 | No — present in `main` |

Method: for each commit, the touched files were compared with `main`
(`git show --stat`, then `git diff task-80-e05-test-plan main -- analysis/80…`). The
52 lines that exist only on the branch are all superseded text: the revision-5 header,
the earlier B-1/B-3/B-6/B-7/B-10 blocker rows (B-1, B-3 and B-10 now closed), the
pre-review harness contract that `cmd/vpmtestctl` replaced, and the earlier four-file
PF-06 variant. No requirement, blocker decision or test result is unique to the branch.

**Conclusion:** nothing was imported. Importing the branch would reintroduce superseded
plan revisions that `main` already corrected, which the task explicitly excludes.

## 3. Integrated historical reports

| Document | Source | State |
| --- | --- | --- |
| `88-e05-target-preflight.md` | `task-88-e05-preflight` | added unchanged, as reviewed |
| `89-e05-artifact-readiness.md` | `task-89-e05-artifact-readiness` | added unchanged, as reviewed |
| `94-e05-c1-execution-report.md` | `task-94-e05-c1-execution` | added with the Task 95 §5 amendment |

The Task 94 amendment, taken from `analysis/95` §5:

1. The header no longer claims that all five C-1 criteria were met. It states executed,
   not accepted: four PASS, and the respawn criterion **NOT VERIFIED**.
2. §7 records `E05-O-08 (respawn half)` as **NOT VERIFIED** instead of PASS.
3. §7.3 adds the classification: the `logread` attribution record is absent, and the
   measured 5.00 s equals the configured `respawn … timeout 5` instead of falling inside
   it. `PPID=1` and procd's `ubus` state are consistent with a respawn but are not the
   artefact the criterion names. No measurement is a FAIL.
4. §9 states that the procd attribution is not verified, so the respawn half is not a
   PASS.
5. §10 D-1 marks the rollback defect fixed in Task 95 and Task 96, and states that the
   temporary `stat` shim is not evidence of native BusyBox support: `busybox stat`
   answers "applet not found".
6. §10 D-4 and §11 record that these reports are now in `main` and that `analysis/95`
   is the reconciliation of record.

C-1 stays **executed but not accepted**; C-2 and C-3 were not run and are not claimed;
E-05 remains BLOCKED.

## 4. B-7 closure (Task 90)

`analysis/80` §5 and §5.1 recorded B-7 as open, while `analysis/90` §8 stated that its
closure condition was met. That contradiction was the reason `analysis/90` was not
consistent with the plan.

Both rows now read closed on 08.12.2026 by Task 90. The evidence is the frozen source
`3fde361` with its pinned artifacts, verified on the device: ten payload files, `BUILD`
`21b9eccd…` and `install-manifest.txt` `8a2da2f5…`, all equal to the Task 89 report and
the manifest. The three identities stay distinct — the measured `b9b75c3`, the tooling
head `3b16e83` and the merge `56f385c` — and none of them is the pin. PF-03 repeats at
the start of each window because the bundle lives on `tmpfs`.

No other blocker changed: B-2 and B-5 stay open, B-6 keeps its recorded state, B-8 keeps
the owner confirmation with PF-05 as the remaining verification, B-9 stays out of scope.
PF-05, PF-06, C-1, C-2 and C-3 are untouched by the closure.

## 5. Navigation and rules

`analysis/00-README.md`:

- the revision date, the baseline `main` and the working branch now name this task,
  `2ced0ec…` and `work`;
- the E-05 status paragraph records the Task 90 PF-03 result, the closed B-7 and the fact
  that `88`, `89` and `94` are now in `main`;
- the document-ownership table has rows for `88`/`89`, `90` and `94`;
- the document-type table lists `90` and `94` as verification reports and `88`/`89` as
  preflight and readiness evidence;
- the currency table records `80` as `partially current`, and `88`, `89`, `90`, `94` and
  `95` in their own rows;
- §2 item 3 states that C-1 was executed in Task 94 and is not accepted.

`analysis/95` §7: finding T95-5 is marked resolved by this task.

`AGENTS.md` §8:

- `main` contains accepted changes only, and one task at a time is developed in a single
  temporary branch named `work`, created from the current `main`;
- one task per `work` branch, no mixing of independent tasks;
- after implementation an independent audit is performed and its findings are fixed in
  the same `work` branch;
- a merge requires a successful audit and the owner's explicit acceptance;
- after the accepted merge `work` is recreated from the updated `main`, and deleting the
  previous branch requires that the task is accepted, its useful work is integrated and
  the owner has authorized the cleanup;
- an interrupted or rejected task preserves `work`; no reset, overwrite, merge or
  deletion without authorization;
- no destructive Git operation runs automatically; unrelated untracked files, patches and
  worktrees are preserved;
- the obsolete preservation rules for `task-72-lifecycle-implementation`, the Task 76
  branch, the Task 77 branch and the retired `task-72-testbuild-adapt` name are removed,
  because those branches are either deleted by this task or already merged.

Unchanged: the pull-request rule, the rule that review alone does not authorize a merge,
the prohibition of force push, history rewriting and lossy resets, and the `--no-ff`
merge with a push and a local/remote equality check.

## 6. Verification

| Check | Result |
| --- | --- |
| `git diff --check` on the staged change | exit 0 |
| `git diff --check` after the merge | exit 0 |
| `sh -n` on `tools/lib/common.sh`, `tools/test-lifecycle.sh`, `tools/test-remove.sh`, `tools/test-install.sh` | all OK |
| `sh tools/test-lifecycle.sh` (WSL2 Ubuntu 24.04, `dash`, `work` at `0b1e5d2`) | `RESULT pass=331 fail=0 blocked=0`, exit 0 |
| `sh tools/test-remove.sh --help` | exit 0 |
| `git diff --name-status <base> <work>` | seven documentation paths only |

The documentation change contains no code, so the test run confirms that the repository
state still passes rather than exercising a changed behaviour. The BusyBox `ash` shell
was not available in the test environment; the run used `dash` only.

## 7. Branch cleanup

The branches in §8 of the task statement were deleted locally and on `origin` after the
merge, each after confirming that its content is integrated or explicitly obsolete.
The task statement authorized exactly this list; no other branch was deleted.

## 8. Preserved material

`task77-documentation-corrections.patch` is untouched. Untracked and ignored directories
(`.freebuff/`, `build/`, `reports/`, `router/`, `stage1/raw/`, `.cloud-attachments/`) were
not modified or removed.

## 9. Not verified

- No router action of any kind, so no statement in `analysis/90` or `analysis/94` was
  re-measured here; they are integrated as evidence of record.
- C-1 remains unaccepted and needs the owner evidence decision of `analysis/95` §2.5.
- The BusyBox `ash` path of the scripts was not exercised.
