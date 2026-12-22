# Task 189 — Correction of Phase 6 Architecture Audit Findings M-01 and M-02

**Date:** 22.12.2026
**Type:** documentation and architecture clarification only. No implementation, code, package, router, Xray, firewall, network, DNS runtime or target-test changes.
**Base:** `work` at Task 188 commit `aeeda853ec6b6d9b4cfd513811da0d90d3c01af7`.
**Pinned engine:** XTLS/Xray-core `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`.
**Final status:** `READY WITH EXPLICIT OWNER BLOCKER` — M-01 and M-02 are corrected, but P6-02/D-47, P6-03/D-48 and P6-04/D-53 remain open owner decisions. Independent audit of this diff is still required before acceptance.

## 1. Correction record

### Finding M-01 — Xray internal DNS lookup context

- **What was wrong:** earlier Phase 6 / Phase 7 DNS wording could be read as implying that Xray internal routing lookups automatically inherit the per-client DNS policy selected by Policy Manager.
- **Verified source fact:** pinned v26.11.9 source (`app/router/router.go`, `features/routing/dns/context.go`, `app/dns/dns.go`) shows that Xray routing can perform internal DNS lookups for `IPIfNonMatch` and `IPOnDemand`, but the routing DNS context calls `LookupIP(domain, dns.IPOption)` and the Xray DNS client interface does not receive the originating LAN client's identity or effective routing class.
- **What was changed:** the contract now states that Xray internal routing DNS lookups are router-originated lookups, must be governed by a separately defined router-global DNS policy, must not be represented as per-client DNS requests, and must not be assumed to inherit the per-client DNS path selected by Policy Manager. The DNS Manager must distinguish router-originated Xray internal routing lookups from LAN-client DNS requests. The resolver policy for Xray internal lookups is a separate architecture decision and must be explicitly defined before Phase 7 implementation. Option A and Option B are recorded as an open owner decision (D-53/P6-04); neither option is selected by this task.
- **Why:** this matches the verified native Xray interface and does not add a custom DNS subsystem, daemon, client or Xray patch.

### Finding M-02 — Native geodata updater risk acceptance status

- **What was wrong:** updater resource risks were described as accepted/documented limitations, implying owner acceptance before target-hardware verification.
- **Corrected status:** the native Xray geodata updater remains the approved preferred mechanism. Its documented resource and update limitations are known, but the associated operational risks have not yet been accepted by the owner. Owner risk acceptance is pending verification on the target AX3000T hardware.
- **What was changed:** AGENTS, component contracts, Roadmap, report 194 and the report section below now describe these as documented known limitations with owner risk acceptance pending AX3000T target verification. No updater mechanism was changed and no custom timeout, downloader, free-space manager, rollback subsystem or alternative updater was added.

## 2. Changed files

- `analysis/10-stage2-architecture.md` — added the M-01/D-53 Xray internal routing DNS lookup context wording and owner-decision alternatives to §16.8.
- `analysis/14-stage2-decisions.md` — added D-53; updated the Task 188 supersession summary to include D-53 and the M-02 clarification.
- `analysis/21-conflicts-risks-open-questions.md` — added DQ-09 and P6-04; updated cross-references and open-decision wording.
- `AGENTS.md` — corrected geodata updater risk status.
- `analysis/11-stage2-component-contracts.md` — corrected geodata updater risk status.
- `analysis/194-phase6-routing-architecture-exact-version-closure-report.md` — corrected geodata updater risk status.
- `ROADMAP.md` — corrected geodata updater risk status.
- `analysis/00-README.md` — added Task 189 status note.
- `analysis/195-phase6-architecture-audit-findings-m01-m02-correction-report.md` — this report.

No code, package, Xray configuration, router, firewall, network, DNS runtime or test changes were made. Protected untracked files remain untouched.

## 3. Owner decisions recorded

- **D-53 / P6-04 (M-01):** open owner decision between Option A (router-global DNS policy for Xray internal lookups; LAN-client DNS remains per-client) and Option B (reconsider architecture with verified evidence). Neither option is selected by this task. Until decided, the Phase 6 / Phase 7 DNS integration contract is not fully closed.
- **M-02:** no owner decision was made; owner risk acceptance remains pending AX3000T target verification and explicit owner acceptance.

All three `domainStrategy` values remain supported. The native Xray updater remains the preferred mechanism.

## 4. Independent audit of this task's diff

Reviewed the complete Task 189 diff against the acceptance criteria:

1. No normative document promises per-client DNS selection for Xray internal routing lookups through the current Xray interface.
2. Router-global DNS policy for Xray internal lookups is explicitly distinguished from per-client LAN DNS policy.
3. The owner decision between Option A and Option B remains open and blocks final DNS integration closure.
4. All three `domainStrategy` values remain supported in the approved model.
5. Native Xray updater remains the preferred mechanism.
6. No document describes updater resource risks as owner-accepted before target verification and explicit owner acceptance.
7. Target-hardware scenarios remain `NOT TESTED` unless actual evidence exists.
8. No implementation or router changes were made.
9. Approved decisions in Section 3 of Task 189 were not changed.
10. All changes remain in `work`; `main` is untouched.

**Verdict:** no unresolved Critical or Major finding introduced by Task 189. M-01 and M-02 are corrected. Open owner decisions P6-02/D-47, P6-03/D-48 and P6-04/D-53 remain visible and are not marked resolved.

## 5. Checks performed

- `git diff --check` after the edits: PASS.
- Searched active normative documents for contradictory wording about per-client DNS selection, accepted versus pending updater risks and unverified target-hardware behavior: only historical reports and explicitly marked historical statements remain; active normative wording now matches M-01 and M-02.
- Verified protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` remain present and unmodified.
- Verified `main` was not changed and no router operations were performed.

## 6. Explicit NOT TESTED items

- TV-01…TV-05 remain NOT TESTED.
- Scenario 286 (AX3000T native geodata updater resource/restart behavior) remains NOT TESTED.
- Scenario 292 target bootstrap negative test remains NOT TESTED.
- All Phase 6 implementation and target behavior remain NOT TESTED.
- Phase 7 DNS Manager / Xray `dns` section runtime integration remains not implemented and not tested.

## 7. Final status

`READY WITH EXPLICIT OWNER BLOCKER`

Remaining explicit owner decisions:
- P6-02 / D-47 — manual override backup/return and unavailable-override cleanup.
- P6-03 / D-48 — GeoIP/GeoSite initial installation bootstrap.
- P6-04 / D-53 — Xray internal routing DNS lookup policy.

This report is the agent's review of the actual diff. It does not constitute owner acceptance or implementation authorization. No merge into `main` is performed.
