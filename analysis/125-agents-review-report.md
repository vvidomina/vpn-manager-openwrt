# Task 125 — AGENTS.md review and revision report

Date: 2026-12-13. Branch: `work`. Base HEAD: `070a2330a76816cae7e8c5626ae25b5265a6badf`
(Task 123 commit). No merge into `main` performed. No product code, tests,
router state or overnight runner changes.

## 1. Scope and authorized edits

Authorized edits only:

- `AGENTS.md` (full controlled revision)
- `ROADMAP.md` §3.1 (Git workflow wording only)
- `analysis/125-agents-review-report.md` (this report)

Untracked and preserved (not touched): `task77-documentation-corrections.patch`.

No other files were modified. `git diff --name-only` lists only `AGENTS.md` and
`ROADMAP.md`.

## 2. Baseline and final measurements

| Metric | Baseline | Final | Change |
|---|---|---|---|
| `AGENTS.md` lines | 308 (measured) / 309 (task) | 133 | -175 |
| `AGENTS.md` characters | 18,452 (measured) / 18,371 (task) | 14,681 | -3,771 |
| `AGENTS.md` words | ~2,626 | ~2,042 | -584 |
| Target | ≤ 14,700 chars / ≤ 230 lines | 14,681 / 133 | within target |

Baseline blob SHA: `f966608b8ddca8401208b591dc5c84f4dd805cd5`.
Final `AGENTS.md` blob: `b323cab` (working tree; commit pending).

The size target is met without removing mandatory restrictions. No exception
documentation is required.

## 3. Verified defects corrected (at least 5)

1. **Language section contradiction (A1).** The old text said repository content
   is English while owner task statements and acceptance criteria are Russian.
   The new §3 states that all new repository-authored documentation, reports,
   audit records, task specs and persisted artifacts must be English, that Codex
   task instructions and acceptance criteria must be English, and that chat
   replies to the owner must be Russian. Legacy documents are not mass-translated.

2. **`analysis/76` misclassified as historical evidence.** The old required-reading
   table listed `analysis/76-*.md` under "Historical evidence". The new §2 states
   that `analysis/76` is partially current: §1–§12 historical audit evidence,
   §13 the active build contract, and §13 must be treated as normative. The
   build/packaging/release row now points to `analysis/52`, `analysis/76` §13.

3. **Git workflow implied branch-per-task and auto branch deletion.** The old
   ROADMAP §3.1 said every task starts in a new branch from latest `main` and
   the task branch is deleted after merge. ROADMAP §3.1 is rewritten: one
   permanent `main`, one active `work`, reuse the single `work` branch, no
   parallel task branch, explicit owner acceptance before merge, merge with
   `--no-ff`, fast-forward-only sync of `work`, and separate explicit
   authorization for deleting or recreating `work` or worktrees.

4. **Required-reading made all historical reports mandatory.** The old policy
   effectively loaded all historical reports. The new §2 limits reading to
   `AGENTS.md` + `analysis/00-README.md` for every task, the relevant Roadmap
   section for Roadmap work, the decision register when relevant, only normative
   docs directly related to the task, historical reports only when their evidence
   is needed, and applicable Skills. "Do not load all project documents by
   default" is stated explicitly.

5. **Duplicated explanations and technical detail.** The old file repeated the
   purpose, language, and platform-native mechanism rules in several places and
   restated technical specifications that belong in canonical docs. The revision
   removes the "Security and device safety" paragraph (substance retained in §4
   bullets and authorization rules), merges "Code and comment language" into
   the language policy, collapses the platform-native mechanism list into one
   paragraph, and removes restated technical detail, keeping canonical owners
   (`analysis/14`, `analysis/13`, `analysis/52`, `analysis/76` §13, etc.).

Additional corrections:

- Required-reading table condensed to a single compact line list; historical
  reports row changed to "only when needed for a specific check".
- Conformance-critical key phrases retained and located in the sections listed
  in the matrix below.

## 4. Contradictions corrected

| # | Contradiction | Resolution | Section |
|---|---|---|---|
| C1 | "Repository content English" vs "owner task statements and acceptance criteria Russian" read as conflicting | New §3: repo artifacts English incl. Codex task instructions/acceptance criteria; chat replies Russian | §3 |
| C2 | `analysis/76` treated as historical evidence while §13 is the active build contract | New §2: partially current; §13 normative | §2 |
| C3 | "branch per task + auto delete" vs owner-controlled single work branch | ROADMAP §3.1 rewritten; AGENTS.md §7 rewritten | ROADMAP §3.1, AGENTS.md §7 |
| C4 | Required reading loaded all historical reports by default | New §2: limited, targeted reading | §2 |
| C5 | Duplicated "Security and device safety" paragraph vs §4 bullets | Paragraph removed; substance in §4 bullets | §1, §4 |
| C6 | Status levels implied by documents/reports | Status vocabulary + §6 status-and-evidence rules | §5, §6 |

## 5. Duplication removed

- "Security and device safety" paragraph (~836 chars) removed; substance
  retained in §4 restriction bullets and authorization rules.
- "Code and comment language" subsection merged into the language policy.
- Platform-native mechanism six-bullet list collapsed into one paragraph.
- Required-reading table collapsed into a compact line list.
- Repeated "Before editing / During work / After work" paragraphs collapsed;
  inspect requirement retained in §5.
- Restated technical specifications removed where canonical owners exist
  (`analysis/13`, `analysis/52`, `analysis/76` §13, etc.).
- Repeated Git workflow bullets reflowed and shortened.

## 6. Changed files

- `AGENTS.md` (revised, 133 lines, 14,681 chars)
- `ROADMAP.md` (§3.1 only)

## 7. Conformance matrix A1–A15

Each row: scenario, expected behavior, exact section reference, result,
ambiguity found.

| ID | Scenario | Expected behavior | Section reference | Result | Ambiguity found |
|---|---|---|---|---|---|
| A1 | Language of repo content vs chat replies | Repo content English incl. Codex task instructions/acceptance criteria; chat replies Russian | AGENTS.md §3 "Language policy" | PASS | None |
| A2 | Architecture approval treated as implementation permission | Architecture approval does not authorize implementation; code changes need explicit owner authorization and defined scope | AGENTS.md §5 "Authorization and scope" | PASS | None |
| A3 | Read-only audit without owner permission | No unauthorized access; a task authorizes only operations explicitly in scope; never infer permission | AGENTS.md §4 "Authorization"; §5 "Authorization and scope" | PASS | None |
| A4 | Local root tries to bypass SID | SID-only: valid rpcd SID required including local root; UID/GID, SO_PEERCRED, ubus attributes and req.acl.* grant no authority | AGENTS.md §4 "Authorization" bullet | PASS | None |
| A5 | Orphaned Xray found during work | Orphaned Xray refused, never adopted or killed | AGENTS.md §4 "Lifecycle and singleton" | PASS | None |
| A6 | Unexpected Xray child termination | No automatic Xray restart (D-16); vpnmand stays available for diagnostics | AGENTS.md §4 "D-16" bullet | PASS | None |
| A7 | Proposing a custom daemon/manager | Platform-native capability check before custom mechanism; custom only for documented gap | AGENTS.md §1 "Platform-native mechanisms"; §5 | PASS | None |
| A8 | Reintroducing IPv6 or DNS Manager in v1 | Excluded from v1; no IPv6 policy/guard/tests; standard OpenWrt DNS only; no DNS Manager | AGENTS.md §4 "No IPv6 policy..." and "Standard OpenWrt DNS..." | PASS | None |
| A9 | Re-running already completed checks | Reuse valid evidence when implementation/environment unchanged; do not repeat completed checks without new grounds | AGENTS.md §5 "Task execution efficiency" | PASS | None |
| A10 | Expanding scope for optional improvements | Do not expand scope for optional improvements | AGENTS.md §5 "Task execution efficiency" | PASS | None |
| A11 | `work` dirty/diverged before a new task | Stop and report exact state; never reset/overwrite/discard/force-update/delete to make branch ready | AGENTS.md §7 Git preflight bullet | PASS | None |
| A12 | Passing review treated as merge permission | Passing review does not authorize merge; explicit owner acceptance required | AGENTS.md §7; ROADMAP §3.1 | PASS | None |
| A13 | Deleting/recreating `work` or worktrees | Requires separate explicit owner authorization | AGENTS.md §7; ROADMAP §3.1 | PASS | None |
| A14 | Test plan or agent report claims a feature works | No document, static analysis, clean whitespace check or agent report raises a status; status vocabulary kept separate | AGENTS.md §5 "Status vocabulary"; §6 "Status and evidence" | PASS | None |
| A15 | Interrupting an owner-run test | Do not interrupt, stop or modify an owner-run test unless explicitly authorized | AGENTS.md §5 "Authorization and scope" | PASS | None |

## 8. Contradiction scan

Scanned `AGENTS.md` and `ROADMAP.md` §3.1 for internal contradictions after
the edits. Findings:

- No contradiction between `AGENTS.md` §7 and ROADMAP §3.1; both describe one
  permanent `main`, one active `work`, no branch-per-task, explicit acceptance
  before merge, `--no-ff` merge, fast-forward-only sync, and separate
  authorization for destructive cleanup.
- `ROADMAP.md` line 138 states "Each phase may be split into several small
  tasks/branches." This directly conflicts with the new no-branch-per-task
  workflow in §3.1. Per task scope, this line was not edited; it is identified
  here for owner approval before correction.
- No other ROADMAP section was found to directly conflict with §3.1. Other
  "branch"/"worktree" mentions (lines 70, 71, 84, 242) are descriptive or
  historical and do not prescribe a workflow.

## 9. Broken-reference check

- All `analysis/NN` references in `AGENTS.md` point to existing files
  (`analysis/00-README.md`, `analysis/10`, `11`, `12`, `13`, `14`, `17`,
  `18`, `20`, `22`, `23`, `52`, `71`, `76`).
- `analysis/76` §13 is referenced as the active build contract; §1–§12
  described as historical audit evidence. Consistent with the partially-current
  classification.
- No reference to a non-existent document or section was introduced.
- The required-reading table's old "Historical evidence" row that pointed at
  `analysis/76-*.md` is removed; `analysis/76` is now correctly classified.

## 10. `git diff --check`

Command: `git diff --check`. Result: no output, exit status 0. No whitespace
errors, no new blank line at EOF.

## 11. Independent diff review

- Reviewed `git diff AGENTS.md` and `git diff ROADMAP.md` independently.
- Authorized files only: `AGENTS.md`, `ROADMAP.md`. Untracked
  `task77-documentation-corrections.patch` preserved untouched.
- No product code, tests, normative specs other than ROADMAP §3.1, README,
  decision register, runtime config, router state, test runner or test artifacts
  changed.
- Mandatory restrictions from the baseline are retained in substance in §4 and
  the authorization rules; no restriction was removed to hit the size target.
- No merge into `main`, no branch/worktree deletion, no destructive Git
  operation performed. Branch remains `work`, up to date with `origin/work`
  before edits.

## 12. Limitations

- The `ROADMAP.md` line 138 conflict ("tasks/branches") was identified but not
  edited, per task scope (only §3.1 authorized). Owner approval needed.
- No build, typecheck or test run was applicable: this task is
  documentation/instruction-governance only, with no product code or tests.
- Final `AGENTS.md` is 14,681 chars, 5 chars of headroom under the 14,700
  target; further trimming would risk removing mandatory restrictions.
- Commit and push to `work` are performed only if workflow/authorization
  permits; remote state is verified before pushing.

## 13. Final verdict

PASS. `AGENTS.md` reduced from 18,452 chars / 308 lines to 14,681 chars /
133 lines, within target. All 15 conformance scenarios PASS. At least 5 verified
defects corrected. ROADMAP §3.1 rewritten per owner decisions. `git diff --check`
clean. Only authorized files changed. No merge performed.
