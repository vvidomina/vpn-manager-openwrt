# Task 187 — Corrective architecture and requirements reconciliation: Routing and DNS

Date: 2026-12-21
Branch: `work`
Baseline before edits: `bf06069f7948320be563d1fc7927ec36f91a05f2`

## 1. Summary

Corrected the inconsistencies identified by the independent audit of commit `bf06069`. The changes preserve D-186 and add D-187-01 to clarify DNS ownership, UCI read-only ownership, temporal DNS behavior, LuCI navigation, DoH/DoT separation and architecture diagram coverage.

No product code, package, router, UCI, DNS, firewall or network state was changed.

## 2. Changed files

- `analysis/10-stage2-architecture.md`
- `analysis/11-stage2-component-contracts.md`
- `analysis/13-stage2-data-models.md`
- `analysis/14-stage2-decisions.md`
- `analysis/17-requirements-matrix.md`
- `analysis/18-priority-model.md`
- `analysis/21-conflicts-risks-open-questions.md`
- `analysis/22-scope-v1.md`
- `analysis/52-runtime-integration-plan.md`
- `analysis/186-documentation-reconciliation-routing-dns-report.md`
- `analysis/187-corrective-architecture-requirements-reconciliation-report.md`
- `ROADMAP.md`

## 3. Corrections applied

- C-01: `/etc/config/dhcp` remains owned by OpenWrt system configuration; DNS Manager has no direct UCI write access. Integration with dnsmasq requires an approved mechanism.
- C-02: REQ-008 marked superseded by D-187-01 while preserving its identifier and historical text.
- C-03: REQ-120 refined to require compact navigation and DNS accessibility after Phase 7 without mandating a dedicated top-level DNS tab.
- C-04: REQ-063 and REQ-187 distinguish pre-Phase 7 standard DNS from post-Phase 7 approved DNS policy.
- C-05: REQ-167 no longer implies automatic DIRECT DNS fallback; DQ-04 remains open and must close before Phase 7.
- C-06: DQ-06 split into DQ-06A (DoT) and DQ-06B (DoH) with independent closure conditions.
- C-07: DNS Manager added to the architecture diagram with Policy Manager and approved system DNS integration relationships.
- C-08: duplicate subsection `13.3` renumbered to `13.5`.
- C-09: concise historical phase-reference note added to `ROADMAP.md`.

## 4. D-187-01

Added as `analysis/14` §1.12. It clarifies D-186 and does not supersede it. It preserves UCI read-only ownership, traffic-routing priorities, client DoT policy, DQ-04 openness and the approved scope restrictions.

## 5. Consistency audit

Searched Markdown files for conflicting active statements. Remaining matches are historical evidence or explicit superseded statements. No active normative contradiction was found in the reviewed files.

## 6. Verification

- `git diff --check`: passed.
- Protected untracked files remain untouched: `.wsl_tmp_config`, `task77-documentation-corrections.patch`.

## 7. Open questions

- DQ-01 remains open and blocks finalization of the Phase 6 routing/DNS integration contract.
- DQ-04 remains open and must close before Phase 7 implementation.
- DQ-06A and DQ-06B remain open and are assigned to Phase 7.
- Other DQ items remain open with their stated closure conditions.

## 8. Branch and commit state

- Branch: `work`.
- Commit and push follow this report. No merge into `main`.