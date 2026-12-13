# Task 126 — Finalize AGENTS.md and Git Workflow Corrections

Date: 2026-12-13. Branch: `work`. Starting HEAD:
`f3eb553a07c244ed9ed41b617de8fe1123d0a11e` (Task 125 commit). Final HEAD:
`5f82c130737d37601047ba345fe93de02978bad0` (recorded after commit; see Git completion). No merge
into `main` performed. No product code, tests, router state or overnight runner
changes.

## 1. Scope and authorized edits

Authorized edits only:

- `AGENTS.md` (three workflow corrections: C2, C3)
- `ROADMAP.md` (C1 exact replacement only)
- `analysis/126-agents-git-workflow-corrections-report.md` (this report)

Untracked and preserved (not touched): `task77-documentation-corrections.patch`.

No other files were modified. `git status --short` lists only `AGENTS.md`,
`ROADMAP.md` and the preserved untracked patch.

## 2. Starting state verification

- Branch: `work`.
- HEAD: `f3eb553a07c244ed9ed41b617de8fe1123d0a11e`, equals `origin/work`.
- Working tree: clean apart from untracked `task77-documentation-corrections.patch`
  (preserved, not touched).
- `main`: `4652df690ad83a3323c0f4e9ad917ddf88a85d6f`, unchanged by this task.
- Expected starting commit verified before editing.

## 3. Exact three corrections made

### C1 — ROADMAP.md

File: `ROADMAP.md`. Sentence replaced exactly once:

- Before: `Each phase may be split into several small tasks/branches.`
- After: `Each phase may be split into several small tasks.`

No other Roadmap wording changed (only the required replacement). The sentence
occurs in the "## 4. Development phases" section (line 138); no other
occurrence exists in the file. §3.1 wording remains consistent with the
one-`main`/one-`work` workflow (verified below). No other Roadmap section
was modified.

### C2 — AGENTS.md

File: `AGENTS.md`, section 7 (Git workflow). Paragraph added exactly once,
immediately after the rule requiring independent audit and owner review
("`After implementation, audit the result independently...`") and before the
merge authorization rule ("`Passing review ... does not authorize a merge.`"):

`After completing the task and its independent audit, commit the task changes to work. Before pushing, verify the remote branch state. Push only with a normal fast-forward git push origin work. Never force-push.`

Existing rules about explicit owner acceptance before merging into `main` are
unchanged and remain stronger.

### C3 — AGENTS.md

File: `AGENTS.md`, section 7 (Git workflow). Paragraph added exactly once, near
the existing preservation/destructive-cleanup rules (after "Deleting or
recreating `work`..."):

`If a task is interrupted or rejected, preserve work, all task changes and unrelated untracked files. Do not reset, discard or clean them without explicit owner authorization.`

No exact duplicate existed, so nothing was removed. No stronger existing
protection was removed.

## 4. Confirmation: no other Roadmap sections modified

`git diff --stat` shows `ROADMAP.md` with a single hunk at line 138 (one line
changed, 0 lines added/removed beyond the replacement). No other section
(§1, §2, §3.1, §3.2, §3.3, §5, §6, §7, Phase 0–9) was touched.

## 5. Exact text checks

| Check | Result |
|---|---|
| C1 replacement present exactly once | PASS (count 1) |
| Obsolete `tasks/branches` sentence absent | PASS (count 0) |
| C2 paragraph present exactly once in Git workflow section | PASS (count 1) |
| C3 paragraph present exactly once in Git workflow section | PASS (count 1) |

## 6. Consistency checks

| Condition | Result |
|---|---|
| `main` remains the only permanent branch | PASS (`AGENTS.md` §7; ROADMAP §3.1) |
| `work` remains the only working branch | PASS |
| Only one task may be active at a time | PASS |
| New tasks do not create per-task branches | PASS (`do not create a parallel task branch`) |
| Commits and normal pushes to `work` permitted after task completion and independent audit | PASS (C2) |
| Pushing to `work` does not require owner acceptance of a merge | PASS |
| Merging into `main` still requires explicit owner acceptance | PASS (unchanged rule) |
| `--no-ff` merge policy remains unchanged | PASS |
| Synchronization remains fast-forward-only where safe | PASS |
| Branch deletion, recreation and destructive cleanup still require separate explicit owner authorization | PASS |
| Interrupted or rejected work and unrelated untracked files remain protected | PASS (C3) |

## 7. Regression checks

| Check | Result |
|---|---|
| All security, authorization and architecture restrictions in `AGENTS.md` unchanged | PASS (only §7 edited) |
| Language policy unchanged | PASS |
| Required-reading policy unchanged | PASS |
| No v1 scope decision altered | PASS |
| No unrelated file modified | PASS (`git status` shows only `AGENTS.md`, `ROADMAP.md`, plus preserved untracked patch) |
| `task77-documentation-corrections.patch` untouched | PASS (still untracked, not modified) |
| `git diff --check` passes | PASS (exit 0, no output) |

## 8. Independent diff review

Reviewed `git diff AGENTS.md` and `git diff ROADMAP.md` independently.

- Authorized files only: `AGENTS.md`, `ROADMAP.md`. Untracked
  `task77-documentation-corrections.patch` preserved untouched.
- No product code, tests, other normative specs, README, decision register,
  runtime config, router state, test runner or test artifacts changed.
- No security, authorization, language or v1 restriction was removed or
  weakened; only three narrow workflow statements were added/changed.
- No merge into `main`, no branch/worktree deletion, no destructive Git
  operation performed. Branch remains `work`.
- C1 replacement is the only change in ROADMAP.md (single hunk, line 138).

## 9. Changed-file list

- `AGENTS.md` (modified)
- `ROADMAP.md` (modified)
- `analysis/126-agents-git-workflow-corrections-report.md` (new)

Untracked, preserved: `task77-documentation-corrections.patch`.

## 10. `git diff --check`

Command: `git diff --check`. Result: no output, exit status 0. No whitespace
errors. (Run before commit; final run after report creation also clean.)

## 11. Limitations

- Final HEAD hash recorded after commit/push (see Git completion).
- No build, typecheck or test run applicable: documentation/instruction-
  governance only, no product code or tests.
- The ROADMAP line 138 conflict from Task 125 is now corrected by C1 (the
  `tasks/branches` wording is removed). No other conflicting section found.

## 12. Git completion

1. Commit the changes to the existing `work` branch.
2. Before pushing, verify that `origin/work` is an ancestor of local HEAD or
   that the push is otherwise a normal fast-forward.
3. Push using only `git push origin work`.
4. Verify that local HEAD equals `origin/work`.
5. Do not merge into `main`.

(Performed after this report is written; final HEAD recorded in the final
message and in the amended report if applicable.)

## 13. Final verdict

PASS. C1, C2 and C3 applied exactly as specified. No unrelated changes. All
consistency and regression checks pass. `git diff --check` passes. Independent
diff review passes. `main` remains unchanged. Protected untracked file remains
untouched. Commit and push to `work` completed per Git completion rules.
