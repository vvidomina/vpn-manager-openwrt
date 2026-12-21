# Task 188 — Final DNS Requirements and Priority Model Reconciliation

Date: 2026-12-21
Branch: `work`
Baseline before edits: `40c664db2ba94211608df1c7abf3fbb3b27ac555`

## 1. Summary

Corrected the remaining normative inconsistencies found after Task 187. The changes are documentation-only.

- Removed REQ-140, REQ-141 and REQ-142 from the active requirements list in Section 16.
- Clarified that Always DIRECT DNS behavior is phase-dependent.
- Defined Section 6.1 as interim pre-Phase 7 DNS behavior only.
- Added the post-Phase 7 DNS failure boundary to Section 6.2.
- Recalculated and corrected the active and superseded requirement counts.

No product code, package, router, UCI, DNS, firewall or network state was changed.

## 2. Changed files

- `analysis/17-requirements-matrix.md`
- `analysis/18-priority-model.md`
- `analysis/188-final-dns-requirements-priority-model-reconciliation-report.md`

## 3. Corrections applied

- C-01: REQ-140–REQ-142 are no longer active in Section 16. Their identifiers and historical wording remain in Section 4 and the superseded registry.
- C-02: Always DIRECT DNS behavior in Section 4, points 7 and 8, is now phase-dependent.
- C-03: Section 6.1 is explicitly limited to pre-Phase 7 interim behavior.
- C-04: Section 6.2 now states that interim DNS guarantees do not automatically carry over to Phase 7 and that DNS failure behavior remains subject to DQ-04.
- C-05: The summary now states 102 active IDs, 56 superseded IDs and 2 deferred IDs, recalculated from the actual unique requirement IDs in the matrix.

## 4. Counting method

Counted unique REQ IDs from requirement rows in `analysis/17-requirements-matrix.md`. Excluded:

- IDs listed in the superseded registry.
- IDs whose requirement text explicitly marks them superseded.
- deferred-class IDs.
- the non-requirement dependency row `REQ-130/REQ-131`.

Result after C-01:

- Active IDs: 102
- Superseded IDs: 56
- Deferred IDs: 2

REQ-140–REQ-142 are already classified as superseded and are not counted as active. REQ-188–REQ-195 are active.

## 5. Consistency audit

Repository-wide Markdown searches found no remaining active normative statement that treats REQ-140–REQ-142 as current requirements. Remaining references are historical evidence, superseded statements or scope history.

No statement was found that implies standard OpenWrt DNS is the permanent post-Phase 7 architecture, that DNS must always work under `FALLBACK_BLOCK`, or that DNS Manager may silently bypass a selected PROXY DNS policy.

## 6. Verification

- `git diff --check`: passed.
- Protected untracked files remain untouched: `.wsl_tmp_config`, `task77-documentation-corrections.patch`.

## 7. Unchanged decisions and open questions

- D-186 remains in force.
- D-187-01 remains in force.
- DQ-04, DQ-06A and DQ-06B remain open.
- UCI read-only ownership remains unchanged.
- Policy Manager remains the sole owner of nftables, fwmarks, `ip rule` and routing tables.

## 8. Branch and commit state

- Branch: `work`.
- Commit and push follow this report. No merge into `main`.