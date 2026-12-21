# Task 189 — Final DNS Matrix and Priority Model Corrections

Date: 2026-12-21
Branch: `work`
Baseline before edits: `45f9f6a3d47c2d7c5b3aa5f927cce74fc06e6c3a`

## 1. Summary

Corrected the remaining documentation inconsistencies found after Task 188. The changes are documentation-only.

- Restored REQ-188 through REQ-195 as active entries in Section 16 of the requirements matrix.
- Removed duplicate Section 6.1 numbering and updated affected references.
- Made the remaining DNS statements in the priority model explicitly phase-dependent.
- Recalculated requirement counts from actual unique matrix records.

No product code, package, router, UCI, DNS, firewall or network state was changed.

## 2. Changed files

- `analysis/17-requirements-matrix.md`
- `analysis/18-priority-model.md`
- `analysis/21-conflicts-risks-open-questions.md`
- `analysis/23-test-plan.md`
- `analysis/45-implementation-readiness-matrix.md`
- `analysis/189-final-dns-matrix-priority-model-corrections-report.md`

## 3. Authoritative sources used for REQ-188…REQ-195

- `analysis/17-requirements-matrix.md`, Section 4, "New DNS requirements (Phase 7, approved scope)".
- `analysis/14-stage2-decisions.md` §1.11.
- `ROADMAP.md`, Phases 6–10.

The compact Section 16 entries were derived from those approved definitions without changing their meaning, acceptance criteria, stages or dependencies.

## 4. Corrections applied

### C-01. Phase 7 DNS requirements restored

REQ-188 through REQ-195 are now present as actual active entries in Section 16. REQ-140, REQ-141 and REQ-142 remain historical and superseded.

### C-02. Duplicate section numbering removed

In `analysis/18-priority-model.md`:

- `### 6.1 Interim DNS behavior — before Phase 7 acceptance` remains Section 6.1.
- `### 6.1 DNS route and FALLBACK_BLOCK boundaries` is now `### 6.2 Interim DNS route and FALLBACK_BLOCK boundaries`.
- `### 6.2 DNS path selection and device modes (Phase 7 contract)` is now `### 6.3 DNS path selection and device modes (Phase 7 contract)`.

Affected references in active documents were updated to the new numbering.

### C-03. FALLBACK_BLOCK DNS guarantees corrected

Section 7.3.1 now states that interim DNS behavior applies before Phase 7 acceptance, while post-Phase 7 DNS behavior under `FALLBACK_BLOCK` is determined by the approved DNS failure policy. DNS availability during `FALLBACK_BLOCK` is not guaranteed until DQ-04 is resolved.

### C-04. Model acceptance criteria corrected

Section 11, criterion 4, now distinguishes interim DNS behavior from Phase 7 DNS behavior and states that DNS is not part of the traffic `decide()` priority levels. Criterion 11 now treats interim DNS availability as a non-guarantee after Phase 7 until DQ-04 is resolved.

### C-05. Always DIRECT UI wording corrected

Section 12 now uses phase-dependent DNS wording and no longer implies that standard OpenWrt DNS is the permanent architecture.

### C-06. Requirement totals recalculated

From actual unique requirement records:

- Active IDs: 102
- Superseded IDs: 56
- Deferred IDs: 2

REQ-140, REQ-141 and REQ-142 are counted as superseded. REQ-188 through REQ-195 are counted as active. No identifier is counted in more than one status.

## 5. Repository-wide search

Searched Markdown files for active normative statements that:

- describe standard OpenWrt DNS as the permanent DNS model;
- promise DNS availability under `FALLBACK_BLOCK` after Phase 7;
- describe Always DIRECT as permanently using standard OpenWrt DNS;
- refer to the old Section 6.1 numbering;
- treat REQ-140 through REQ-142 as active;
- claim REQ-188 through REQ-195 are active without corresponding matrix entries.

Historical reports and superseded decisions were left unchanged unless they contained broken active references. No active normative contradiction remains in the audited DNS scope.

## 6. Verification

- `git diff --check`: passed.
- Protected untracked files remain untouched: `.wsl_tmp_config`, `task77-documentation-corrections.patch`.

## 7. Unchanged decisions and open questions

- D-186 remains in force.
- D-187-01 remains in force.
- DQ-04, DQ-06A and DQ-06B remain open.
- S2-08 / REQ-015 UCI read-only boundary remains unchanged.
- Policy Manager remains the sole owner of nftables, fwmarks, `ip rule` and routing tables.
- DNS Manager does not become a UCI writer.
- Phase order remains Phase 6 → Phase 7 → Phase 8 → Phase 9 → Phase 10.

## 8. Branch and commit state

- Branch: `work`.
- Commit and push follow this report. No merge into `main`.