# Task 186 — Documentation reconciliation: Routing & Policy Manager and DNS Manager

Date: 2026-12-21
Branch: `work`
Baseline HEAD before edits: `d61dc10285a6e40ea687362bad0632261850f5b4`
Scope: documentation and architecture consistency only. No product code, package, router or network change.

## 1. Summary

Updated `ROADMAP.md` and all 18 Markdown files listed in the task to establish the approved development sequence:

- Phase 6 — Routing & Policy Manager and Transaction Manager.
- Phase 7 — DNS Manager (real implementation phase before v1).
- Phase 8 — Product UX and operational LuCI.
- Phase 9 — Packaging and package lifecycle.
- Phase 10 — Release Candidate and Xiaomi AX3000T acceptance.

The former U9 DNS exclusion is superseded by a new owner decision recorded in `analysis/14` §1.11. DNS Manager is approved for v1 as Phase 7. Policy Manager remains the sole owner of nftables, fwmarks, `ip rule` and routing tables; DNS Manager must not become a competing network-policy owner. Blocklists, AdBlock, Malware/Phishing filtering, DNS filtering, FakeIP and IPv6 remain out of v1.

## 2. Changed Markdown files

1. `AGENTS.md` — product-purpose and v1 DNS boundary updated; platform-native-first rule and prohibition on unnecessary daemons/timers/managers preserved; DNS Manager approved for Phase 7 with separate authorized task still required.
2. `README.md` — current implementation state described accurately; DNS Manager planned for Phase 7; no claim that it is implemented.
3. `ROADMAP.md` — Phases 6–10 redefined; routing explicit in Phase 6; DNS Manager real Phase 7; Phase 6/7 integration prerequisite; LuCI Phase 8, packaging Phase 9, RC/target acceptance Phase 10; stale Phase 5 Device Manager statements corrected.
4. `analysis/00-README.md` — current phase sequence and DNS Manager status aligned with Roadmap; historical task records preserved.
5. `analysis/10-stage2-architecture.md` — DNS Manager restored as approved component with ownership boundary; former U9 DNS exclusion marked superseded; DoH row updated.
6. `analysis/11-stage2-component-contracts.md` — DNS Manager contract restored at approved level; inputs/outputs/ownership/failure boundaries defined.
7. `analysis/12-stage2-ubus-api.md` — DNS management API specified as Phase 7 contract/open questions; unauthorized access prohibited; no retired methods reactivated.
8. `analysis/13-stage2-data-models.md` — DNS persistence deferred to Phase 7 with open questions; no invented schema.
9. `analysis/14-stage2-decisions.md` — new owner decision §1.11 added; former U9 DNS exclusion explicitly superseded; history preserved.
10. `analysis/17-requirements-matrix.md` — DNS exclusion/reminder rows superseded; new REQ-188…REQ-195 added; retired IDs preserved; no ID reuse.
11. `analysis/18-priority-model.md` — DNS ownership and traffic/DNS policy sections reconciled; DNS path/modes and separation from traffic fallback defined.
12. `analysis/20-state-machines.md` — DNS Manager states added at contract level; distinct from Xray/routing states.
13. `analysis/21-conflicts-risks-open-questions.md` — obsolete DNS-exclusion conflicts superseded; DNS open questions DQ-01…DQ-08 added with closure conditions.
14. `analysis/22-scope-v1.md` — DNS Manager included in v1 as Phase 7; reminder-only/DNS-excluded statements removed from active scope; exclusions retained.
15. `analysis/23-test-plan.md` — Phase 7 DNS scenarios 220–232 added with requirement traceability; none marked executed.
16. `analysis/52-runtime-integration-plan.md` — runtime component list and ownership updated; DNS API no longer described as permanently absent; runtime interaction defined at contract level.
17. `analysis/04-development-plan.md` — superseded historical plan notice added; current sequence references Roadmap and new decision.
18. `analysis/45-implementation-readiness-matrix.md` — RD-01 and RD-06 marked superseded in part/as applicable; historical evidence preserved.
19. `analysis/186-documentation-reconciliation-routing-dns-report.md` — this report.

## 3. Consistency audit

Searched all Markdown files for active DNS-exclusion/reminder statements. Results:

- Active normative contradictions: none found in the 18 in-scope files after edits.
- Remaining matches are either:
  - explicit superseded statements in normative documents (`analysis/14`, `analysis/21`, `analysis/17`), or
  - historical evidence in historical reports (`analysis/125`, task reports) that must remain unchanged.

Verified:

- Phase 6 explicitly owns routing and the Transaction Manager.
- Phase 7 is actual DNS Manager implementation.
- Phase 8 owns product-complete LuCI, including DNS UI.
- Phase 9 owns packaging and package lifecycle.
- Phase 10 owns Release Candidate and target acceptance.
- Phase 6/7 integration has a defined ownership boundary.
- DNS Manager is not a competing nftables/routing owner.
- Existing Phase 5 Device Manager work is not duplicated.
- No retired requirement IDs are reused (REQ-040…REQ-049 preserved; new IDs start at REQ-188).
- No unsupported implementation or release status is introduced.
- `git diff --check` passes.

## 4. Open DNS architecture questions

Recorded in `analysis/21` §13.3 (DQ-01…DQ-08):

- DQ-01: exact routing/DNS integration contract interface (blocks Phase 6 finalization).
- DQ-02: DNS interception mechanism and platform-native capability assessment.
- DQ-03: DNS cache ownership and isolation mechanism.
- DQ-04: DNS fallback semantics independent of traffic fallback.
- DQ-05: bootstrap resolution and DNS dependency cycle prevention.
- DQ-06: DoH/DoT handling and scope of blocking arbitrary DoH over HTTPS/443.
- DQ-07: exact ubus method names, states, ACL groups and persistent model fields.
- DQ-08: DNS service health thresholds and retry policies.

## 5. Limitations

- No implementation, package, router or target verification was performed.
- No product code or configuration was changed.
- DNS Manager remains not implemented; standard OpenWrt DNS remains current behavior until Phase 7.
- Open technical choices remain open and are not silently approved.

## 6. Branch and commit state

- Branch: `work`.
- Baseline HEAD before edits: `d61dc10285a6e40ea687362bad0632261850f5b4`.
- Protected untracked files preserved: `.wsl_tmp_config`, `task77-documentation-corrections.patch`.
- Commit and push to `work` follow this report.