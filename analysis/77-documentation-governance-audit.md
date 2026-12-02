# Task 77 — Documentation Governance Audit

Status: **increment 1 — governance foundation complete; normative translation
in progress (1 of 14 documents). Task 77 is not yet complete.**
Date: 2026-12-02.
Base: `main` @ `30bf1334e3fe8099709c8abd9caa8e6fcaf9b613`.
Branch: `task-77-documentation-governance`.
Scope: documentation only. No source, build, runtime, Xray or router change.

## 1. Method

1. Enumerated every tracked human-readable file with `git ls-files`.
2. Classified each document by role and assigned one canonical owner per
   technical subject.
3. Scanned for Cyrillic content with a Unicode-aware check
   (`perl -CSD -ne '$c++ if /\p{Cyrillic}/'`). Byte-range `grep` was rejected
   because it reports false positives on em dashes and arrows in UTF-8.
4. Checked repository-relative Markdown links, requirement and scenario ID sets,
   decision references and status claims.
5. Rewrote `AGENTS.md`, created the root `README.md`, replaced
   `analysis/00-README.md`, and migrated document 22 to English.
6. Recorded historical/current-state notices in reports 73, 75 and 76.

## 2. Inventory

### 2.1 Navigation, instructions, decisions

| Document | Class | Language | Canonical owner |
|---|---|---|---|
| `AGENTS.md` | Agent instructions | EN (rewritten) | Operating rules, language, safety, Git |
| `README.md` | Project entry point | EN (new) | Introduction and links to the internal map |
| `analysis/00-README.md` | Navigation and status | EN (rewritten) | Project status and document ownership |
| `analysis/07-approved-decisions.md` | Decision-impact register | RU | Historical decision waves; partly superseded |
| `analysis/14-stage2-decisions.md` | Decision register (normative) | RU | D-, Q-, O-, D-15 decisions and status |
| `analysis/16-user-decisions-1-82.md` | User decision register | RU | Rows 1–82 and superseded markers |

### 2.2 Current normative specification

| Document | Lines | Cyrillic lines | Language status |
|---|---:|---:|---|
| `10-stage2-architecture.md` | 543 | 269 | RU — pending |
| `11-stage2-component-contracts.md` | 458 | 234 | RU — pending |
| `12-stage2-ubus-api.md` | 519 | 207 | RU — pending |
| `13-stage2-data-models.md` | 374 | 177 | RU — pending |
| `14-stage2-decisions.md` | 323 | 231 | RU — pending |
| `16-user-decisions-1-82.md` | 216 | 149 | RU — pending |
| `17-requirements-matrix.md` | 365 | 262 | RU — pending |
| `18-priority-model.md` | 376 | 251 | RU — pending |
| `20-state-machines.md` | 395 | 249 | RU — pending |
| `21-conflicts-risks-open-questions.md` | 334 | 223 | RU — pending |
| `22-scope-v1.md` | 143 | 0 | **EN — translated** |
| `23-test-plan.md` | 1018 | 760 | RU — pending |
| `52-runtime-integration-plan.md` | 1185 | 768 | RU — pending |
| `71-lifecycle-scripts-spec.md` | 1303 | 851 | RU — pending |
| `76-project-build-flags-audit.md` | 387 | 0 | EN — current contract |

### 2.3 Historical analyses and superseded designs

`01-tz-analysis.md`, `02-legacy-audit.md`, `03-technical-risks.md`,
`04-development-plan.md`, `05-open-questions.md`, `06-router-logs.md`,
`08-stage1-report.md`, `09-stage1-network-window-plan.md`,
`15-actualization-audit.md`, `19-blocklists-architecture.md` — RU, historical or
superseded; Blocklists design is explicitly not normative.

### 2.4 Plans, matrices and reports

| Documents | Class | Language |
|---|---|---|
| 24–28 | Review correction reports | RU |
| 29–33 | OQ research and integration reports | RU |
| 34–37, 39, 41 | U9 actualization and hardening reports | RU |
| 44 | Stage 1 Go skeleton plan (implemented) | RU |
| 45 | Implementation readiness matrix (status snapshot) | RU |
| 46–47 | Documentation synchronization and closure reports | RU |
| 48–51 | Stage 1 implementation and router-cleanup reports | RU |
| 53–56 | Runtime plan and owner-decision reports | RU |
| 60–70 | W-11, E2, E3, integration and documentation-release reports | RU |
| 71-report | Lifecycle specification report | RU |
| 73 | Xray build comparison (historical study) | RU + EN status notice |
| 75 | R3 Storage/procd implementation report | EN |
| 76 | Build flags audit and contract | EN |
| e1, e2-e3 | Read-only precheck and integration reports | RU |

Reports 38, 40, 42 and 43 are referenced as external material and are not tracked.

### 2.5 Non-Markdown human-readable text

`Makefile`, `files/init.d/vpnmanager`, `stage1/collect.sh`,
`luci/ucode/controller.uc`, `luci/htdocs/.../overview.js`,
`files/usr/share/vpnmanager/defaults/settings.json` and the LuCI JSON files were
inspected for comments and user-facing strings. Code changes were out of scope;
no runtime UI string was translated. Product localization follows the product
model and is not part of this documentation program.

## 3. Ownership matrix

The authoritative matrix is in `analysis/00-README.md` §3. Subject ownership in
summary:

| Subject | Owner |
|---|---|
| Navigation, status, ownership map | `00-README.md` |
| Agent rules, language, safety, Git | `AGENTS.md` |
| Architecture, staged apply, resource ownership | 10 |
| Component contracts | 11 |
| ubus API and ACL registry | 12 |
| Data models, schemas, limits, persistent paths | 13 |
| Decisions and statuses | 14 |
| User decision rows 1–82 | 16 |
| Requirements and acceptance traceability | 17 |
| Traffic model, Xray selection, DNS/UDP | 18 |
| VPN/subscription/device/maintenance states | 20 |
| Conflicts, risks, open questions | 21 |
| v1 scope | 22 |
| Test plan, windows and scenarios | 23 |
| Runtime integration, paths, procd, packaging | 52 |
| Lifecycle scripts and APK lifecycle | 71 |
| Build flags and toolchain | 76 |
| Historical Xray build evidence | 73 |
| Historical R3 implementation evidence | 75 |

## 4. Findings and actions

| ID | Finding | Action |
|---|---|---|
| F-01 | `AGENTS.md` was a 568-line, 86 KB technical specification duplicating paths, Xray configuration, strategies, release gates and test values. | Rewritten as 211 lines / 11.6 KB of operating rules; detailed values moved to owners 13, 18, 52, 71 and 76. |
| F-02 | `00-README.md` was stale: dated Task 70, named branch `task-70-docs-release-rules`, SHA `4c27171`, and reported an outdated package/test count. | Replaced with current status at `30bf133`, current blockers and an ownership map. |
| F-03 | Cross-references to old `AGENTS.md` section numbers existed in 21, 52, 71 and 76. | Updated to the new sections or to the canonical owner documents. |
| F-04 | Report 73 could be read as the current Xray build decision after D-15. | Added an English status notice: historical study, not build authority; Minimal rejected. |
| F-05 | Report 75 could be read as procd-verified. | Added a current-state note: E-05 remains BLOCKED; `term_timeout 20` is configured but unproven. |
| F-06 | Report 76 mixed audit-time measurements with the accepted contract. | Added a current-state note: §1–§12 are audit evidence, §13 is the contract; host and cross contracts are separate. |
| F-07 | Project paths and log limits are restated in several documents. | Ownership assigned to 13 and 52 §9; `AGENTS.md` now references them instead of repeating values. |
| F-08 | No root `README.md` existed. | Created a concise English entry point that links to the internal map. |
| F-09 | `go 1.22` was still referenced by older text. | Already corrected in Task 76 (`go 1.27.4`); 76 now states it is a minimum, not a maximum. |
| F-10 | `analysis/52` §11.3 item 2 still lists `DEPENDS:=+libubus +libubox +libblobmsg-json`, contradicting the pure-Go transport. | **Left unresolved.** This requires SDK verification and an owner/architecture decision; it is not silently resolved. |
| F-11 | Fourteen normative documents are still Russian. | Migration started (22 translated). The remaining 13 are listed in §5. |
| F-12 | Historical reports and `AGENTS.md` status blocks repeated W-11/L-1…L-5 claims with drifting detail. | Current status now lives only in `00-README.md`; reports keep execution-time evidence. |

## 5. Normative English migration (Phase 5)

Translation preserves IDs, decision statuses, tables, examples and technical
semantics. It is performed document by document so each result can be reviewed.

| Document | Source Cyrillic lines | Status | Notes |
|---|---:|---|---|
| 22 | 103 | **Done** | All 30 distinct REQ IDs and all W-window references preserved (verified set equality) |
| 10 | 269 | Pending | Architecture |
| 11 | 234 | Pending | Component contracts |
| 12 | 207 | Pending | API/ACL registry; 48-method table must remain intact |
| 13 | 177 | Pending | Schemas and paths |
| 14 | 231 | Pending | Decision register; decision statuses must remain verbatim in meaning |
| 16 | 149 | Pending | 82 user decision rows |
| 17 | 262 | Pending | REQ registry and superseded list |
| 18 | 251 | Pending | Traffic model |
| 20 | 249 | Pending | State machines |
| 21 | 223 | Pending | Risks and open questions |
| 23 | 760 | Pending | Largest normative document; 152+ scenarios |
| 52 | 768 | Pending | Runtime integration and paths |
| 71 | 851 | Pending | Lifecycle contracts and 30-scenario matrix |

Task 78 (historical documents) must not start until Task 77 is reviewed and
accepted.

## 6. Verification results

| Check | Command / method | Result |
|---|---|---|
| Whitespace errors | `git diff --check` | exit 0 |
| Changed files | `git diff --stat`, `git status` | Documentation only; no source, build, script, LuCI or configuration file changed |
| Links in changed files | repository-relative `.md` link scan | No broken links; three placeholder patterns `NN-*.md` in historical reports 25–27 are intentional examples, not links to files |
| Requirement IDs in 22 | set comparison against `HEAD` | identical: 30 before, 30 after |
| Scenario/window IDs in 22 | set comparison against `HEAD` | identical |
| Cyrillic in new English files | Unicode-aware Perl scan | 0 in `AGENTS.md`, `README.md`, `00-README.md`, 22, 75, 76 |
| D-04 and D-15 | `AGENTS.md` §5, document 14 unchanged | unchanged |
| Task 72 | branch and ruleset | not touched; no Git operation on it |
| Xray | diff and grep | no Xray source, version, flag or document changed |

Not run: Markdown/Mermaid lint (no linter in the environment), translation
quality review by a second reader, and any build or runtime check (not needed for
a documentation-only increment).

## 7. Remaining work and open items

1. Translate normative documents 10, 11, 12, 13, 14, 16, 17, 18, 20, 21, 23, 52
   and 71, then re-run link, ID and Cyrillic checks.
2. Complete Phase 6 synchronization: report 73 still has a Russian body and must
   be translated in Task 78; 75 and 76 are English and carry current-state notes.
3. Obtain owner review and acceptance of Task 77 before starting Task 78.
4. Package dependency contradiction (`libubus`/`libubox`/`libblobmsg-json`) stays
   open until verified in the OpenWrt SDK.
5. The pull request could not be opened: `gh` is unavailable and no GitHub token
   is configured. The branch is pushed for review.

## 8. Corrective pass (F-13…F-18)

An independent review of the first Task 77 increment raised findings F-13…F-18.
This pass addressed them on the same branch, without starting the document
translation work.

| Finding | Change |
|---|---|
| F-13 | `AGENTS.md` reduced to eight rule categories. Exact Xray version, strategies and manual override, storage paths, log parameters, `flock`/singleton details, build flags and the excluded-feature list were replaced by references to their normative owners. D-04 and D-15 remain as short prohibitions with links. |
| F-14 | `analysis/00-README.md` §4 no longer repeats technical values; it is a constraint-to-owner navigation table. |
| F-15 | `AGENTS.md` §8 states explicitly that the agent performs branch, commit, push and pull-request work, that review does not authorize a merge, that merge and branch deletion need separate owner confirmation, that history is never rewritten, and that the Task 72, 76 and 77 branches are protected. |
| F-16 | The root `README.md` separates approved architecture, planned package contents and actual implementation status; no claim that an APK exists or that Xray is integrated. |
| F-17 | `analysis/00-README.md` §3 records document type and document currency as independent properties, with per-document currency rows. |
| F-18 | The product-purpose paragraph uses the standard OpenWrt DNS formulation and denies a project-owned DNS subsystem. |

Checks for this pass: `git diff --check` exit 0; every relative Markdown link in
the three changed files resolves; Cyrillic count 0 in all three; `22-scope-v1.md`
unchanged (no diff, identical REQ/D/Q/O/W/C3 sets); no source, build, script,
LuCI or configuration file changed.

`AGENTS.md` is 182 lines. The 140–170 line orientation was not reached because
F-15 added explicit Git-authority rules; safety and workflow completeness were
given priority over line count. Remaining translation of normative documents
still waits for acceptance of Task 77.
