# Task 191 — Complete D-53 DNS Contract Reconciliation Across Phase 6/7 Documentation

**Date:** 22.12.2026
**Type:** documentation-only reconciliation. No implementation, code, package, router, Xray, firewall, network, DNS runtime or target-test changes.
**Base:** `work` at Task 190 commit `b638a6812146832989ff51213e7fb3a24729515d`.
**Final status:** `READY FOR OWNER REVIEW`

## 1. Canonical contract used in this reconciliation

### A. Already established responsibilities

- Policy Manager owns effective traffic-routing classification and the relevant network-policy resources.
- DNS Manager owns DNS policy and DNS runtime configuration.
- DNS Manager must use the Policy Manager interface for firewall/interception requests.
- DNS Manager must not independently write Policy Manager-owned nftables, marks, routing rules or routes.
- Phase 6 does not implement DNS Manager or DNS interception.

### B. Established integration direction

- Phase 7 must consume the routing decision through the defined Policy Manager integration boundary.
- Phase 7 must not implement a duplicate traffic classifier.
- Per-client LAN DNS policy and Xray router-originated internal routing lookups are not interchangeable.
- The pinned Xray lookup interface does not provide the originating LAN client identity or effective routing class for those internal lookups.

### C. Unresolved D-53 decision

- A separate router-global DNS policy for Xray internal routing lookups is required.
- Option A/B remains an explicit owner decision.
- No document may silently select an option or claim the complete DNS contract is closed.
- The precise consequences for Phase 7 implementation remain blocked where they depend on that policy.

D-47/P6-02 and D-48/P6-03 remain separate open owner decisions and were not changed.

## 2. Changed files

- `ROADMAP.md`
- `AGENTS.md`
- `analysis/00-README.md`
- `analysis/10-stage2-architecture.md`
- `analysis/11-stage2-component-contracts.md`
- `analysis/17-requirements-matrix.md`
- `analysis/18-priority-model.md`
- `analysis/20-state-machines.md`
- `analysis/21-conflicts-risks-open-questions.md`
- `analysis/23-test-plan.md`
- `analysis/52-runtime-integration-plan.md`
- `analysis/197-phase6-task191-dns-contract-reconciliation-report.md` (this report)

No code, package, Xray configuration, router, firewall, network, DNS runtime or target-test changes were made. Protected untracked files remain untouched.

## 3. Stale or contradictory statements found and corrected

### ROADMAP.md

- Changed the Phase 6 dependency heading from "contract closed by D-32" to "base contract established by D-32, extended by D-50; the complete DNS integration contract remains open pending D-53/P6-04".
- Changed the Phase 7 dependency wording from "closed contract, D-32" to "established contract; complete DNS integration remains open pending D-53/P6-04" and added the requirement that Phase 7 must not assume Xray internal routing lookups inherit per-client DNS policy.
- D-53/P6-04 wording from Task 190 remains in place.

### AGENTS.md

- Changed "The contract is closed by D-32" to state that the base contract is established by D-32 while the complete DNS integration contract remains open pending D-53/P6-04.
- Changed "(contract closed by D-32)" to "(base contract established by D-32; complete DNS integration remains open pending D-53/P6-04)".

### analysis/00-README.md

- Added D-53/P6-04 as keeping the complete DNS integration contract open.
- Added Task 191 status.

### analysis/10-stage2-architecture.md

- Clarified that, without a `dns` section, Xray uses native default lookup behavior for `IPIfNonMatch`/`IpOnDemand` as source-observed behavior, not an approved router-global DNS policy and not per-client DNS context.
- Added that the complete Phase 6 → Phase 7 DNS integration contract remains open pending D-53/P6-04.
- Marked the D-53 section as unresolved.

### analysis/11-stage2-component-contracts.md

- Changed the Phase 6 integration contract heading from "closed by D-32" to "established by D-32 and extended by D-50; complete DNS integration remains open pending D-53/P6-04".
- Added that Xray internal routing lookups do not carry originating LAN client identity or effective routing class and that D-53/P6-04 remains unresolved.

### analysis/14-stage2-decisions.md

- No decision meaning was changed. D-32 and D-50 remain approved decisions; D-53 remains open and states that the complete contract is not fully closed until the owner decides.

### analysis/17-requirements-matrix.md

- Amended REQ-232 to state that D-53/P6-04 remains an open owner decision, that the requirement does not resolve router-global DNS policy, and that it does not claim the complete DNS integration contract is closed.

### analysis/18-priority-model.md

- Added that Xray internal routing DNS lookups are router-originated, do not carry per-client context, and that their router-global DNS policy is unresolved under D-53/P6-04; the priority model does not select it.

### analysis/20-state-machines.md

- Corrected the D-53/D-48 reference error in item 8.
- Kept D-47, D-48 and D-53 in the open-decision list exactly once each.
- Retained the statement that D-53 prevents closure of the DNS integration contract while not blocking independent Phase 6 work without a dependency on the unresolved DNS policy.

### analysis/21-conflicts-risks-open-questions.md

- Qualified DQ-01 as base contract closed by D-32 while the complete DNS integration contract remains open pending D-53/P6-04.
- Retained P6-04/D-53 as an open owner decision and Option A/B as unresolved.

### analysis/23-test-plan.md

- Corrected scenario 280 so that Xray native default lookup behavior is described as source-observed behavior, not an approved router-global DNS policy or per-client DNS context.
- Added D-53 to scenario 280 dependencies and stated that the complete DNS integration contract remains unresolved.
- Preserved scenario 280 and scenario 285 as `NOT TESTED`.
- Scenario 285 wording from Task 190 remains unchanged.

### analysis/52-runtime-integration-plan.md

- Added that the complete DNS integration contract remains open pending D-53/P6-04 and that Xray internal routing lookups must not be assumed to inherit per-client DNS policy.

## 4. Repository-wide consistency audit

Checks performed:

- Searched normative documents for `contract closed by D-32`, `routing lookups use default system resolver`, `D-22…D-52 fully close`, and `accepted limitation` in the affected documents.
- Verified D-53 appears as unresolved in ROADMAP, AGENTS, `analysis/10`, `analysis/11`, `analysis/14`, `analysis/17`, `analysis/18`, `analysis/20`, `analysis/21`, `analysis/23` and `analysis/52`.
- Verified D-47 and D-48 remain separate open owner decisions.
- Verified no current normative text claims that Xray internal routing lookups inherit per-client DNS identity or routing class.
- Verified no document silently selects Option A or B.
- Verified Phase 6 DNS exclusions remain intact.
- Verified independent Phase 6 work is not unnecessarily blocked.
- Verified all three `domainStrategy` values remain supported.
- Verified the Xray `dns` section remains reserved for Phase 7.
- Verified native geodata updater risk acceptance remains pending AX3000T verification and explicit owner acceptance.
- Verified no target test status was changed without evidence.

Historical statements that use "accepted limitation" (Task 187 status and loopback exposure) remain historical/accepted-risk records and were not rewritten.

## 5. Validation

- `git diff --check`: PASS.
- Repository-appropriate Markdown checks: no dedicated linter found; `git diff --check` is the available whitespace/check.
- Targeted searches performed for D-53, D-32, D-50, DNS-contract closure statements and D-47/D-48/D-53 references.
- Complete final diff reviewed.

No source-code, package, build, runtime or router changes were made.

## 6. Independent audit of this task's diff

Reviewed against owner decisions, the canonical contract in Section 1, the affected-document list and the acceptance criteria.

Findings:

- Critical: none.
- Major: none.
- Minor: none introduced by this task.

Verdict: no unresolved Critical or Major finding.

## 7. Explicit remaining owner decisions

- D-47/P6-02 — manual override automatic backup/return and unavailable-override cleanup.
- D-48/P6-03 — GeoIP/GeoSite initial installation bootstrap.
- D-53/P6-04 — Xray internal routing DNS policy.

## 8. NOT TESTED items

- TV-01…TV-05 remain NOT TESTED.
- Scenario 280 remains NOT TESTED.
- Scenario 285 remains NOT TESTED.
- Scenario 286 remains NOT TESTED.
- Scenario 292 remains NOT TESTED.
- All Phase 6 implementation and target behavior remain NOT TESTED.
- Phase 7 DNS Manager / Xray `dns` section runtime integration remains not implemented and not tested.

## 9. Confirmation

- No implementation, package, runtime or router changes occurred.
- `main` remains unchanged.
- Protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` remain unchanged.
- Phase 6 is not implemented or accepted.
- Task 191 documentation acceptance criteria are met. Remaining owner decisions are expected and do not prevent completion of this documentation task.
