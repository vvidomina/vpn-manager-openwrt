# Task 194 — Final Phase 6 Documentation Consistency Closure

**Date:** 2026-12-23
**Scope:** documentation only. No code, package, router, network or DNS changes.
**Branch:** `work` (starting HEAD `7cb1f77b1ca0365932abef30ab7d6febc45b625b`). `main` remained `4ce3471c5468049f7b92ef388629e0520783b4af`.
**Protected untracked files preserved:** `.wsl_tmp_config`, `task77-documentation-corrections.patch`.

## 1. Goal

Close the remaining active documentation contradictions found after Tasks 192 and 193. This is a corrective closure task only; no architecture, licensing, geodata or DNS research was performed and no decision was reopened.

## 2. Final decision status

| Item | Status | Canonical source |
|---|---|---|
| **P6-02 / D-47** | **CLOSED** — owner-approved Option B for v1. Manual mode is a runtime override set and cleared by explicit user action; cleaned on server removal, subscription change, config apply and Xray restart. `PickOutbound` uses a non-empty override without a liveness check; an unavailable forced override can bypass `fallbackTag` until cleared. Automatic backup/return and unavailable-override cleanup are not provided in v1 (post-v1 TODO). Option A (manager-side controller) is superseded/not selected. | `analysis/14` §1.14 D-47, §1.15 |
| **P6-03 / D-48** | **CLOSED for bundling** — bundling initial `.dat` files is not approved; package-shipped seed is eliminated. Only the initial-provisioning method remains an owner decision: (1) manual placement or (3) separately approved one-time bootstrap. Native Xray updater remains the only download/update mechanism once files exist. | `analysis/14` §1.14 D-48, §1.15 |
| **P6-04 / D-53** | **CLOSED** — owner-approved Option A. Phase 6 implements no router-global DNS policy, DNS interception or DNS redirection for router-originated traffic; router-originated traffic remains DIRECT; Phase 6 provides the effective client routing-class (`DIRECT`/`PROXY`) contract for Phase 7; DNS Manager in Phase 7 owns DNS policy/runtime and uses the Policy Manager interface. Option B is not selected. | `analysis/14` §1.14 D-53, §1.15 |
| **DQ-09** | **CLOSED** by D-53 Option A (Task 192). No open owner choice remains. | `analysis/21` §13.3 |

## 3. Files changed

- `analysis/14-stage2-decisions.md` — D-47, D-48 and D-53 marked CLOSED in §1.14 and §1.15; Option A for D-47 and Option B for D-53 marked superseded/not selected; D-48 narrowed to the initial-provisioning decision; supersession summary updated.
- `analysis/21-conflicts-risks-open-questions.md` — actualization note, selection table, manual-selection resolution, consistency table, §13.3 DQ-09, §13.6 P6-02/P6-03/P6-04 rows and status paragraph, §13.7 resolution paragraph, acceptance criterion 16 updated; no open Option A/B choice remains.
- `analysis/10-stage2-architecture.md` — §16.8/§16.9/§16.11: D-47 and D-53 marked CLOSED with approved options; D-48 marked CLOSED for bundling with only initial provisioning open; removed stale pending-decision wording.
- `analysis/11-stage2-component-contracts.md` — §3/§5/§10: D-47/D-53 CLOSED; D-48 bundling closed and package-shipped seed eliminated.
- `analysis/12-stage2-ubus-api.md` — replaced the unresolved D-47 Option A/B wording with the closed Option B behavior and limitation.
- `analysis/17-requirements-matrix.md` — REQ-205, REQ-229, REQ-231, REQ-232 stale "until owner decides"/pending wording removed.
- `analysis/18-priority-model.md` — D-47/D-53 closed status; removed the contradictory statement that no unavailable forced target remains.
- `analysis/20-state-machines.md` — §4.4/§11: D-47/D-53 CLOSED; D-48 bundling closed with initial provisioning open.
- `analysis/22-scope-v1.md` — removed the stale Option A offer for manual mode; D-48 bundling closed and initial provisioning narrowed.
- `analysis/23-test-plan.md` — scenarios 257, 261, 275, 280, 281, 284, 292 wording and status columns aligned to closed decisions.
- `analysis/52-runtime-integration-plan.md` — DNS contract marked CLOSED by D-53 Option A.
- `ROADMAP.md` — Phase 6 selection, geodata and DNS dependency/exit-gate rows record D-47/D-53 as CLOSED and D-48 as CLOSED for bundling with only initial provisioning open.
- `analysis/198-phase6-task192-decision-consolidation-report.md` — historical status note added; content preserved.
- `analysis/199-phase6-task193-decision-consistency-closure-report.md` — historical status note added; content preserved.
- `analysis/00-README.md` — Task 194 status added; Phase 7 dependency note updated.
- `analysis/200-phase6-task194-final-documentation-consistency-closure-report.md` — this report.

No change was made to `AGENTS.md`: it is an operating-rules document and no contradiction with its operating rules was found.

## 4. Validation

- Repository-wide searches confirm no active "open owner decision", "unresolved owner decision", Option A/B choice, package-shipped seed offer, or contradiction about unavailable forced overrides remains in the active normative documents (`analysis/10`, `11`, `12`, `13`, `14`, `17`, `18`, `20`, `21`, `22`, `23`, `52`, `ROADMAP.md`, `analysis/00-README.md`).
- Historical task-status notes and reports remain historical and are not presented as current decisions.
- `git diff --check` passed.
- No code, package, router configuration, network state, or unrelated product decision was changed.
- `main` remained unchanged.

## 5. Remaining blockers

- The initial-provisioning method for absent `.dat` files remains an owner decision between manual placement and a separately approved one-time bootstrap. It blocks the LuCI-confirmed GeoIP/GeoSite installation workflow only.
- Phase 6 implementation and target verification remain not authorized and NOT TESTED.

## 6. Final status

`READY FOR OWNER REVIEW`. Phase 6 is not implemented or accepted.
