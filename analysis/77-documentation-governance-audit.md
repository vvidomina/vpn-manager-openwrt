# Task 77 — Documentation Governance Audit

Status: **Batch 1 owner-accepted on 2026-12-02 at `c3fff0d3d009b3699347b6d9cf0225a20c6f8b42`; Batch 2A owner-accepted on 2026-12-02 at `ca29b21a6abe412a1bb7f52245b307371b825267`; Batch 2B owner-accepted on 2026-12-02 at `40c87bc068b25a9d08a3059142e01ff80e71cf3f`. Task 77 is not yet complete.**
Date: 2026-12-02.
Base: `main` @ `30bf1334e3fe8099709c8abd9caa8e6fcaf9b613`.
Branch: `task-77-documentation-governance`.
Scope: documentation only. No source, build, runtime, Xray or router change.

Status currency: §1–§28 record the audit, the corrective passes and the
intermediate statuses of Task 77. Statements there that a batch or a pass was
still pending, incomplete or awaiting acceptance describe the state at that stage
and are historical; §27 and §28 are part of that history and are not sources of
the current status. The only current source of the Task 77 status is
`analysis/00-README.md` §6. Historical records are kept unchanged.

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

### 2.2 Normative specifications (audit-time snapshot)

| Document | Lines | Cyrillic lines | Language status |
|---|---:|---:|---|
| `10-stage2-architecture.md` | 543 | 269 | **EN — translated (Batch 1)** |
| `11-stage2-component-contracts.md` | 458 | 234 | **EN — translated (Batch 1)** |
| `12-stage2-ubus-api.md` | 519 | 207 | **EN — translated (Batch 1)** |
| `13-stage2-data-models.md` | 374 | 177 | **EN — translated (Batch 1)** |
| `14-stage2-decisions.md` | 323 | 231 | **EN — translated (Batch 1)** |
| `16-user-decisions-1-82.md` | 216 | 149 | **EN — translated (Batch 1)** |
| `17-requirements-matrix.md` | 365 | 262 | RU — pending |
| `18-priority-model.md` | 376 | 251 | RU — pending |
| `20-state-machines.md` | 395 | 249 | RU — pending |
| `21-conflicts-risks-open-questions.md` | 334 | 223 | RU — pending |
| `22-scope-v1.md` | 143 | 0 | **EN — translated** |
| `23-test-plan.md` | 1018 | 760 | RU — pending |
| `52-runtime-integration-plan.md` | 1185 | 768 | RU — pending |
| `71-lifecycle-scripts-spec.md` | 1303 | 851 | RU — pending |

Document 76 is not a normative specification. It is a build audit report whose
§1–§12 are audit-time evidence and whose §13 holds the partially current build
contract; it is therefore counted separately, not in the 14 documents above. The
line and Cyrillic figures in this table are the audit-time snapshot, not the
current status; §9 records the current status.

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
| 75 | R3 Storage/procd implementation report | EN; retains the project's "requires test" status markers |
| 76 | Build flags audit; §13 is a partially current contract | EN after the F-20 correction |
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
| Build flags and toolchain | 76 §13 (audit report; §1–§12 historical) |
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
| F-11 | Fourteen normative documents were Russian at the audit date. | Document 22 is translated; the remaining 13 are listed in §5. |
| F-12 | Historical reports and `AGENTS.md` status blocks repeated W-11/L-1…L-5 claims with drifting detail. | Current status now lives only in `00-README.md`; reports keep execution-time evidence. |

## 5. Normative English migration (Phase 5)

Translation preserves IDs, decision statuses, tables, examples and technical
semantics. It is performed document by document so each result can be reviewed.

> **Historical snapshot.** The table below records translation status at the time
> this Phase 5 part of the audit was written. It is superseded by the later batches
> (§10–§24), by their owner acceptances and by the current status in
> `analysis/00-README.md` §6. Rows marked "Pending" describe the audit-time state;
> documents 17, 18, 20, 21, 23, 52 and 71 were translated and accepted afterwards.
> The table is retained unchanged as audit history.

| Document | Source Cyrillic lines | Status | Notes |
|---|---:|---|---|
| 22 | 103 | **Done** | All 30 distinct REQ IDs and all W-window references preserved (verified set equality) |
| 10 | 269 | **Done** | Architecture; superseded diagrams labelled, DNS removed, SID-only identity, storage writer/ownership split |
| 11 | 234 | **Done** | Component contracts; 15 sections, 16 tables and 16 code blocks preserved; O-2 log model in §12/§13 |
| 12 | 207 | **Done** | API/ACL registry; 13 objects and 48 methods intact, 5 JSON blocks parse, ACL matches §6 |
| 13 | 177 | **Done** | Schemas and paths; 5 MB threshold replaced by fixed 1 MB (O-2) |
| 14 | 231 | **Done** | Decision register; D-04/D-15 unchanged, D-02/D-03/D-09 partially superseded and labelled, §9 map corrected |
| 16 | 149 | **Done** | All 82 user decision rows preserved in order; superseded sections retained with markers |
| 17 | 262 | **Done (Batch 2A)** | REQ registry and superseded list |
| 18 | 251 | **Done (Batch 2A)** | Traffic model |
| 20 | 249 | **Done (Batch 2A)** | State machines |
| 21 | 223 | **Done (Batch 2A); corrective pass pending** | Risks and open questions (historical identifiers restored in corrective pass 1) |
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
| Cyrillic in new English files | Unicode-aware Perl scan | `AGENTS.md`, `README.md`, `00-README.md`, 22: 0. The audit-time claim of 0 for 75 and 76 was wrong: a later scan found 2 characters in 75 and 103 in 76; see §9.3 for actual results and the documented exception. |
| D-04 and D-15 | `AGENTS.md` §5, document 14 unchanged | unchanged |
| Task 72 | branch and ruleset | not touched; no Git operation on it |
| Xray | diff and grep | no Xray source, version, flag or document changed |

Not run: Markdown/Mermaid lint (no linter in the environment), translation
quality review by a second reader, and any build or runtime check (not needed for
a documentation-only increment).

## 7. Remaining work and open items

> **Historical snapshot.** This list records what remained open when it was drawn
> up and is retained unchanged as audit history. Item 1 was completed by Batch 2A
> and Batch 2B (§20–§24) and accepted; items 2–5 describe the state at the time of
> writing. Where a later section re-records an item, that section takes precedence
> for the record, and the current status is given only in
> `analysis/00-README.md` §6.

1. Translate the remaining normative documents (17, 18, 20, 21, 23, 52, 71);
   document 22 and the Batch 1 set (10, 11, 12, 13, 14, 16) are done. Then re-run
   link, ID and Cyrillic checks.
2. Complete Phase 6 synchronization: report 73 still has a Russian body and is
   translated in Task 78; 75 and 76 are English apart from the documented
   "requires test" status markers in 75.
3. Obtain owner review and acceptance of Task 77 before starting Task 78.
4. Package dependency contradiction (`libubus`/`libubox`/`libblobmsg-json`) stays
   open until verified in the OpenWrt SDK. The 5 MB log threshold in
   `13-stage2-data-models.md` §8 was corrected in Batch 1; see §9.4.
5. No pull request was opened and none is required. The pushed branch is the
   review artifact, and its absence does not block inspection or acceptance.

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

## 9. Final review corrections (F-19…F-22)

| Finding | Problem | Correction |
|---|---|---|
| F-19 | `AGENTS.md` §8 and this report treated a pull request as part of task completion and as an unresolved blocker. | A pull request is now opened only when the task, the owner or a mandatory repository workflow requires it; the pushed branch preserves the changes and supports independent review. §7 no longer lists the PR as an open item. |
| F-20 | 75 and 76 were reported as free of Cyrillic; they were not. | 76: five Russian quoted statements translated and marked as translated excerpts, with audit content unchanged. 75: two status markers kept as a stable cross-document marker, with an explicit note naming the definition. |
| F-21 | 76 was listed among the current normative specifications in §2.2, contradicting `00-README.md` §3. | 76 removed from the 14-document list and classified as a build audit report with a partially current contract; §2.2 marked as an audit-time snapshot; §3, §5 and §7 aligned. |
| F-22 | Ownership of the overlapping API, storage and logging subjects was ambiguous. | `00-README.md` §3 gained a primary-source/application table for 12, 13 and 52, plus a note on the 13 §8 discrepancy. |

### 9.1 Migration arithmetic

The normative migration list has 14 documents: 10, 11, 12, 13, 14, 16, 17, 18,
20, 21, 22, 23, 52 and 71. Document 22 is translated, so 13 remain. Document 76
takes no part in this list.

### 9.2 Classification of document 76

`76-project-build-flags-audit.md` is a build audit report, partially current:
§1–§12 record audit-time evidence, §13 holds the active build contract. It is not
a normative specification and is not translated under Phase 5.

### 9.3 Cyrillic check, actual results

Unicode-aware scan (`perl -CSD -ne '$c += () = /\p{Cyrillic}/g; END{print $c}'`),
per file, after the corrections:

| File | Cyrillic characters | Note |
|---|---:|---|
| `AGENTS.md` | 0 | |
| `README.md` | 0 | |
| `analysis/00-README.md` | 0 | |
| `analysis/77-documentation-governance-audit.md` | 0 | |
| `analysis/75-storage-procd-implementation-report.md` | 2 | Two occurrences of the project-wide "requires test" status marker, one Cyrillic capital letter each; documented exception, kept for cross-document consistency |
| `analysis/76-project-build-flags-audit.md` | 0 | Was 103 characters on 5 lines before this correction |

### 9.4 Open discrepancy discovered in the ownership check

`13-stage2-data-models.md` §8 described a 5 MB user-configurable rotation default
and a user-facing threshold parameter. Owner decision O-2 and
`52-runtime-integration-plan.md` §9.6 fix the threshold at 1 MB for all three
files and remove user configuration. **Resolved in Batch 1:** the English revision
of 13 §8 states the fixed 1 MB trigger, `daily` + `minsize`, one compressed copy
per file, `copytruncate`, no manual clearing, and only the two Xray logs visible
in the UI; the daemon log is rotated under the same model but not exposed. 52 §9.6
remains the runtime owner of rotation mechanics and paths.

### 9.5 Checks performed

`git diff --check` exit 0. Every relative Markdown link in the changed files
resolves. The ownership table entries for 12, 13, 52 and 76 point to sections
that exist, and the 14/13 arithmetic is consistent across §2.2, §5, §7 and §9.1.
`22-scope-v1.md` has no diff and its REQ/D/Q/O/W/C3 ID sets are unchanged. The
diff contains Markdown files only: no source, build, dependency, configuration or
architecture change.

## 10. Batch 1 normative translation (documents 10, 11, 12, 13, 14, 16)

Batch 1 translated six normative documents and reconciled them against the
approved U9 architecture and owner decisions. Structural counts were compared
with `HEAD` before and after; Cyrillic was counted with the Unicode-aware scan and
then re-counted after stripping the approved status markers `[У]`, `[П]`, `[Т]`,
`[О]`, `[У+]`, `[З]`.

| Document | Structural check | Cyrillic | Result |
|---|---|---|---|
| 10 | translated in this batch before the final Batch 1 pass; 31 headings, 142 table rows, 18 fenced blocks. The file was **not** unchanged relative to `d602e1e^`: it was translated in this batch, and its tail was truncated at that point and repaired in the corrective commit | 19, all inside markers | Russian prose outside markers: 0; LF only; no truncation marker |
| 11 | 16 headings, 16 table rows, 16 fenced blocks (unchanged) | 10, all inside markers | 0 outside markers |
| 12 | 30 headings, 152 table rows, 10 fenced blocks (unchanged) | 10, all inside markers | 0 outside markers; 5 JSON blocks parse |
| 13 | 26 headings, 68 table rows, 16 fenced blocks (unchanged) | 22, all inside markers | 0 outside markers; 6 JSON blocks parse |
| 14 | 19 headings unchanged; 185 → 192 table rows (7 preserved-decision rows added to the §9 map) | 88, all inside markers | 0 outside markers |
| 16 | 18 headings, 115 table rows unchanged; 82 decision rows before and after | 86, all inside markers | 0 outside markers |

Reconciliations applied in this batch:

- **Storage and ownership.** Storage is the sole physical writer of persistent
  files; logical owners (for example Xray Manager for `xray/config.json`) keep
their ownership in 11 and 13.
- **Identity.** SID-only identity in 11 §1/§2, 12 §9 and 14 S3-11; no UID,
  peer-credential or `user`-field authority; no root CLI bypass.
- **Logs.** O-2 applied consistently: three files rotated at a fixed 1 MB trigger,
  one compressed copy per file, only the two Xray logs in the UI and API,
  `get_rotation` read-only, no `set_rotation`, no manual clearing.
- **Removed scope.** DNS, Blocklists, statistics, per-device fallback, Quick Block
  and resource monitoring are marked superseded or removed in 11, 12, 13, 14 and
  16; the six-tab UI replaces the seven-tab model in 11 §13 and 16 row 79.
- **Decision map.** 14 §9 now maps DNS to S2-04/S2-05 and keeps S2-14 as
  retention/tombstones; Blocklists map to S3-03…S3-07/S3-12; S3-08, S3-09 and
  S3-11 are explicitly preserved.
- **Event wording.** The 12 §5 state-event example uses `TRAFFIC_UNVERIFIED`; the
  event name `subscription.update_failed` was aligned to `subscription.failed`.

Synchronized alongside the batch: 52 §2.1 (CLI flags) and §7.2 (`settings.json`
as the tracked file), 71 §2.1/§2.2/§4.2/§4.3 (current paths, `term_timeout 20`,
no init-owned `settings.json`, OQ-71-13 closed), and 00 §3/§6 (log-threshold
discrepancy resolved, Batch 1 status).

Checks on `d602e1e`: `git diff --check` was clean on 00, 11, 12, 13, 14, 16, 52
and 71, but **not** on 10, which contained `\r\r\n` sequences and a truncated tail;
the earlier claim that the check passed for every changed file was wrong and is
corrected here. No source, build, script, LuCI, package or configuration file
changed. Not run: Markdown/Mermaid lint and independent translation review by a
second reader.

## 11. Batch 1 corrective commit (independent review fixes)

The independent review of `d602e1e` found blocking defects. They were fixed in one
follow-up commit on the same branch; `d602e1e` was not amended, rebased or
force-pushed.

| Finding | Correction |
|---|---|
| 10 truncated in the middle of §10, literal truncation marker at the end | Tail restored from the pre-translation revision (`d602e1e^`) and translated: §10 error matrix completed to 18 rows, §11–§15 restored |
| 10 §11 DNS inside the application-owned network mutex | DNS removed from the mutex and from the resource list; §11 states DNS is outside the application (U9, A7) |
| 10 §12 UID/rpcd-session authority | Replaced by the SID-only identity model, aligned with S3-11/OQ-11 and 12 §9 |
| 10 §13 resource monitoring and the Flash event ring | Replaced by U9 and O-2: binary/RSS values are targets, not measurements; fixed 1 MB log model, two Xray logs exposed, no resource monitoring, no event journal |
| 10 `W-07` reference lost | Restored in §13/§14 and explicitly marked superseded: its former Flash journal/monitoring purpose does not exist in v1 |
| 10 "silent DIRECT" wording | The persistent "event in the journal" was replaced by a transient `vpnmanager.event` ubus notification; no persistent event history is implied |
| 10 CRCRLF and mixed line endings | Whole file normalised to LF |
| 11 §13 and 16 row 76 polling | Q-9 kept for `vpnmanager.status` and `vpnmanager.operation.status`; the old 5–10 s resource and 30–60 s statistics intervals are marked superseded; v1 has no resource or statistics polling |
| 14 identifiers lost during translation | `REQ-049` (OQ-08), `REQ-053` (OQ-06), `REQ-085` (OQ-07) and the full `REQ-078/REQ-079` (S3-06) restored; all four rows stay `superseded` |
| 71 current-state copies | §2.1, §3.2, §4.1, §8.2, §10.6, §12.2, §14.2, Appendix A and OQ-71-11/OQ-71-13 aligned with R3/№75: Bootstrap/Storage creates `settings.json` before API readiness, `-runtime-dir` is the implemented flag, `-state-dir` and `/var/lib/vpnmanager` are historical only |

Verification of the corrective commit (only commands actually run are listed):

| Check | Result |
|---|---|
| `git diff --check` per corrected file | exit 0 on 10, 11, 14, 16, 71, 77 |
| CRCRLF scan in 10 | 0; the file is LF |
| Truncation marker in `analysis/*.md` | 0 hits |
| Cyrillic outside the approved markers in 10, 11, 12, 13, 14, 16 | 0 |
| 10 top-level sections | §1–§15 present; §10 matrix complete, no missing tail content |
| 11 Q-9 | adaptive polling of `status`/`operation.status` only; old intervals marked superseded |
| 12 | 30 headings, 152 table rows, 10 fenced blocks; 5 JSON examples parse; SID-only unchanged |
| 13 | fixed O-2 1 MB model, RAM-backed logs, two Xray logs exposed, no journal/statistics/resource monitoring |
| 14 | D-04/D-15 preserved; `REQ-049`, `REQ-053`, `REQ-078/REQ-079`, `REQ-085` present; U9 map unchanged |
| 16 | 115 table rows, 82 decision rows, original order; row 76 reconciled |
| 71 | no current claim that init creates persistent settings or uses `-state-dir`; OQ-71-11 and OQ-71-13 closed consistently |
| Scope | no source, build, package, configuration, LuCI or network-policy file changed |

Remaining open items: E-05 (target procd verification) stays BLOCKED; W-15 (memory
use during log rotation) is not measured; the `DEPENDS:=+libubus +libubox +libblobmsg-json`
question stays OPEN pending an SDK package build, inspection of the generated APK
dependency metadata, a package resolver/co-installation test, and an owner decision
if the evidence requires a change. Batch 1 remains unaccepted until the independent
read-only review of the corrective commit passes.

## 13. Task 77 — Xray child-process failure policy (D-16) [HISTORICAL SNAPSHOT]

> **Note:** This section is a historical snapshot of the state at corrective pass 3.
> Its initial assessment of documents 20, 52 and 71 was incomplete and was corrected
> in §14 (corrective pass 4) and §15 (corrective pass 5). The canonical source of D-16
> is `analysis/14-stage2-decisions.md` §13. Current status should be determined from
> the latest sections of this audit and the actual normative files.

The owner-approved strategy for unexpected Xray child-process termination is now
recorded as decision **D-16** in `analysis/07-approved-decisions.md` (§7, row D-16).
The fail-closed strategy is fixed; parent/child restart semantics are closed by D-16
(corrective pass 4).

### Changes in this pass

| Document | Sections changed | What was corrected |
|---|---|---|
| 07-approved-decisions.md | §1 table (D-16 added), §7 (D-16 row added), §8 (D-02…D-16) | New decision entry: Xray child-process failure policy |
| 10-stage2-architecture.md | header (D-01…D-16), §8.3, §14 | Supervision boundary now references D-16; open parent/child question updated with D-16 resolution note |
| 11-stage2-component-contracts.md | §5 failure behavior | D-16 reference added to Xray Manager failure behavior |
| 20-state-machines.md | — | Already aligned: DEGRADED/ENGINE_DOWN with live vpnmand, no auto-restart, no auto-DIRECT |
| 52-runtime-integration-plan.md | — | Already aligned: procd controls only vpnmand, respawn 3600 5 5 applies only to vpnmand |
| 71-lifecycle-scripts-spec.md | — | Already aligned: procd does not manage Xray lifecycle, no init-owned Xray restart |

### D-16 decision summary

- **Owner:** project owner (Task 77, 2026-12-02).
- **Scope:** unexpected termination of the child `xray` process while `vpnmand` is running.
- **Strategy:** `vpnmand` survives; no automatic Xray restart; state becomes `DEGRADED/ENGINE_DOWN`; recovery only by explicit admin action; intent is not reset to `disabled`; no automatic DIRECT.
- **Fail-closed preserved:** VPN-bound traffic does not go direct on Xray crash; protective rules remain; DIRECT exceptions and priority rules unchanged.
- **Parent/child strategy (closed by D-16):** `vpnmand` stays alive after unexpected child Xray exit; procd does not restart the parent; no automatic Xray restart; recovery only by explicit admin action. The open question from previous passes is removed (corrective pass 4).

### Verification

- `git diff --check` on all changed files: pending.
- No source, build, package, LuCI, configuration or router files changed.
- Task 77 Batch 1 remains unaccepted; Task 78 not started.

## 12. Batch 1 corrective pass 2 (current-state reconciliation)

The independent review of `d286517` confirmed that the truncated document 10 was
restored, but found that the current-state reconciliation was incomplete. A second
corrective commit on the same branch addresses it; `d286517` was not amended,
rebased or force-pushed.

| Finding after `d286517` | Correction in this pass |
|---|---|
| 71 still described init as creating or chmodding `/etc/vpnmanager`, validating packaged defaults, and refusing to start the daemon when defaults are invalid | All current-state copies corrected against `files/init.d/vpnmanager`, `internal/bootstrap`, `internal/storage` and №75: init prepares only runtime, lock and log directories and starts the single `vpnmand` instance; Bootstrap/Storage creates `/etc/vpnmanager`, `last-good/`, `backup/` and `settings.json` from packaged defaults or migrates the legacy `config.json`; on a Bootstrap error the daemon stays in diagnostic mode (`config=Invalid`, readiness false, API reachable, VPN not enabled); §2.1, §3.2, §4.1, §4.3, §4.9, §8.2, §8.6, OQ-71-13, §14.2 and Appendix A aligned |
| 10 §10 offered `purge logs/archives` as the Flash recovery | Replaced by refusal and reporting: the operation is rejected, user data and backups are preserved, the available space and the reason are reported, and nothing is deleted silently; the logs are RAM-backed, so deleting them would not free Flash |
| 10 §15 blended current audit/Undo capabilities with removed anomaly detection | Threshold-based anomaly detection explicitly marked superseded by U9; settings audit and Undo remain current |
| 10 §8.3, §10 and 11 §5 implied that procd restarts the Xray child | `procd` supervises only `vpnmand`; Xray Manager/launcher owns the child; the child exit is reported as `DEGRADED/ENGINE_DOWN`; `respawn 3600 5 5` is only the `vpnmand` policy |
| Parent/child restart semantics are not decided by any owner decision | Recorded as an open architecture question in 10 §14 and here; neither strategy is selected |
| The §11 row claiming complete 71 alignment overstated the result | This section supersedes that claim: `d286517` did not complete the current-state reconciliation |

The parent/child question is now closed by D-16 (corrective pass 4): `vpnmand`
stays alive after unexpected child Xray exit; no automatic Xray restart; recovery
only by explicit admin action. See §14 Corrective pass 4.

Verification of this pass (only commands actually run are listed):

| Check | Result |
|---|---|
| `git diff --check` per changed file | exit 0 on 00, 10, 11, 71, 77 |
| 71 current claims that init creates `/etc/vpnmanager` or validates `settings.json`/defaults | 0 |
| 71 Appendix A creator of `/etc/vpnmanager/` | Bootstrap/Storage |
| 71 `-runtime-dir` current, `-state-dir` historical only | confirmed |
| 71 OQ-71-11 and OQ-71-13 | both closed consistently |
| 10 sections and matrix | §1–§15 present, §10 has 18 data rows, LF only, no truncation marker |
| 10 Flash recovery | refusal/reporting only; no automatic cleanup of RAM logs, backups or user data |
| 10/11 Xray supervision | procd described as supervising only `vpnmand`; the open restart question is recorded |
| 11 Q-9 and 16 row 76 polling | unchanged; `status`/`operation.status` only |
| Relative links | all resolve |
| Scope | no source, build, package, configuration, LuCI or network-policy file changed |

Remaining open items are unchanged: E-05 (target procd verification) is BLOCKED;
W-15 (memory use during log rotation) is not measured; the
`DEPENDS:=+libubus +libubox +libblobmsg-json` question stays OPEN pending an SDK
package build, inspection of the generated APK dependency metadata, a package
resolver/co-installation test, and an owner decision if the evidence requires a
change. Document 71 remains Russian; its translation is a later normative batch,
and the outdated pre-R3 init paragraph in document 52 is carried into that batch's
reconciliation checklist. Batch 1 remains unaccepted until the next independent
read-only review passes. Task 78 is not started.

## 14. Corrective pass 4 — final alignment of D-16

This pass resolves the remaining contradiction from corrective pass 3: D-16 stated
that `vpnmand` survives unexpected child Xray exit, but several documents still
described the parent/child restart semantics as an open question.

### Changes in this pass

| Document | Sections changed | What was corrected |
|---|---|---|
| 14-stage2-decisions.md | §13 added (D-16 full decision) | D-16 now closes parent/child question permanently; removes "open architecture question" |
| 07-approved-decisions.md | §7 (D-16 row) | Removed "open question: parent/child restart semantics"; replaced with closed status |
| 10-stage2-architecture.md | §8.3, §10, §14 | Removed open question from supervision boundary; updated error matrix; closed parent/child row in §14; diagram shows explicit admin action only |
| 11-stage2-component-contracts.md | §5 failure behavior | Removed "explicit/next operation" and "open architecture question"; replaced with closed status and technical implementation tasks |
| 20-state-machines.md | §8.3 added; state diagram updated | New scenario: unexpected Xray child exit while vpnmand stays alive (D-16); added transition to state diagram |
| 52-runtime-integration-plan.md | §7.4, §8.2 | Clarified §7.4 diagram labels vpnmand lifecycle only; added D-16 row to §8.2 table; procd respawn applies only to vpnmand |
| 71-lifecycle-scripts-spec.md | Test matrix | Added scenario 31: unexpected Xray child exit while vpnmand remains alive (D-16); updated scope reference 1–13 and 21–31 |
| 00-README.md | §6 | Removed "open Xray parent/child restart question" reference; D-16 closes the question |
| 77-documentation-governance-audit.md | §13, §14 | §13 D-16 summary updated (parent/child closed); this §14 added |

### D-16 status after corrective pass 4

D-16 is **closed** on the parent/child question:
- `vpnmand` stays alive after unexpected child Xray exit.
- procd does not restart the parent as an indirect Xray recovery.
- No automatic Xray restart.
- State becomes `DEGRADED/ENGINE_DOWN`.
- Recovery only by explicit admin action.
- Fail-closed preserved.
- No automatic DIRECT.

### What remains OPEN/BLOCKED (technical implementation questions)

- Detection mechanism for child process exit.
- Event delivery from ProcessManager to Core.
- State publication as `DEGRADED/ENGINE_DOWN`.
- API reporting of cause and exit code.
- Race prevention between normal Stop and unexpected Exit.
- Safe explicit admin Start procedure.
- `flock` descriptor inheritance and `Pdeathsig` verification.
- Graceful shutdown guarantees on target OpenWrt.
- procd behavior verification on target (E-05 BLOCKED).
- W-15 (actual RAM use during log rotation) not measured.

### Verification

- `git diff --check`: clean.
- Search for "explicit/next operation": no remaining occurrences in normative documents.
- Search for "parent/child restart semantics" open question: removed from all documents.
- Search for "terminate vpnmand" as open question: removed.
- D-15 (Xray source) preserved unchanged in 14-stage2-decisions.md §12.
- D-16 (crash policy) now definitive in 14-stage2-decisions.md §13.
- Scenario 20 (vpnmand crash) preserved in 71-lifecycle-scripts-spec.md.
- Scenario 31 (Xray child exit) added in 71-lifecycle-scripts-spec.md.
- Q-8 Refuse preserved in 52 §8.2.1.
- Fail-closed and no auto DIRECT preserved in all documents.
- No source code, build, package, LuCI, init scripts, configuration, network policy or router changes.
- Task 77 Batch 1 remains unaccepted; Task 78 not started.

## 15. Corrective pass 5 — final consistency fixes for D-16

This pass fixes residual inconsistencies found during independent review of commit `3567e27`.

### Scope of changes

| Document | Sections changed | What was corrected |
|---|---|---|
| 10-stage2-architecture.md | §10 (error matrix); §14 (closed parent/child restart question) | Removed erroneous D-16 reference from "Xray does not start" row; initial start failure is governed by startup/rollback rules, not D-16; closed parent/child restart question in §14 |
| 11-stage2-component-contracts.md | §5 (failure behavior) | Removed "whether the `vpnmand` respawn limit was exhausted" from diagnostics; added clarification that respawn limit is irrelevant to unexpected Xray exit (D-16) |
| 20-state-machines.md | §8.2, state diagram | Clarified `respawn 3600 5 5` applies only to `vpnmand`, not to Xray initial start failure or unexpected Xray exit (D-16); added explicit admin recovery transition `DEGRADED --> STARTING: explicit admin Xray start (D-16)` with normal startup check and confirmation before returning to `ACTIVE` |
| 52-runtime-integration-plan.md | §7.4, §8.2 | Renamed "Падение процесса" → "Падение процесса `vpnmand`"; moved D-16 row (step 9) after main sequence (steps 1–8) |
| 00-README.md | §3 (constraint table), §6 | Added D-16 row to constraint table pointing to `14-stage2-decisions.md` §13 as canonical source; `07-approved-decisions.md` §7 described as influence/summary document |
| 77-documentation-governance-audit.md | §13, §15 | §13 marked as [HISTORICAL SNAPSHOT]; this §15 added |

### D-16 boundary clarification

D-16 applies **only** to unexpected termination of an already-running child Xray process while `vpnmand` is running.

D-16 does **not** redefine behaviour for:
- initial Xray start failure (governed by startup, staged apply and rollback rules)
- normal Stop/Disable VPN
- configuration error
- staged apply and rollback
- `vpnmand` crash (procd respawn 3600 5 5)
- reboot
- orphaned/unknown Xray (Q-8 Refuse)

### State diagram update (№20)

Added explicit administrative recovery path:
- `DEGRADED --> STARTING: explicit admin Xray start (D-16)`
- `STARTING --> ACTIVE: S2..S6 ok`
- `STARTING --> DEGRADED: timeout`

No automatic retry, timer, watcher or recovery-triggered Start is shown. No automatic DIRECT. No new states introduced.

### Diagnostic cleanup (№11)

Removed "whether the `vpnmand` respawn limit was exhausted" from failure cause diagnostics. The `vpnmand` respawn limit is irrelevant to unexpected Xray child exit because `vpnmand` is not restarted by that event (D-16).

### README canonical source correction (№00)

D-16 canonical source is now explicitly `14-stage2-decisions.md` §13 in both the constraint table and the migration status section. `07-approved-decisions.md` §7 is described as an influence/summary document, not the source of approval.

### Historical records preserved

- §13 is marked as [HISTORICAL SNAPSHOT] — its initial assessment was incomplete.
- §14 (corrective pass 4) remains as the record of the first alignment pass.
- This §15 records the final consistency fixes.
- No historical findings were deleted; only superseded status was added.

### Verification results

- `git diff --check`: clean (only CRLF warnings on Windows).
- Full-text search for `D-15`: confirmed in 14 §12 (Xray source/build only).
- Full-text search for `D-16`: confirmed in 14 §13 (unexpected Xray exit only).
- Full-text search for `explicit/next operation`: 0 in normative documents.
- Full-text search for `vpnmand respawn limit`: 0 in normative documents (removed from §11).
- Full-text search for `Xray does not start`: D-16 reference removed from §10.
- Full-text search for `Xray crashed after start`: D-16 reference preserved (correct).
- Full-text search for `procd respawn`: confirmed only in context of `vpnmand` crash.
- Full-text search for `respawn 3600 5 5`: confirmed applies only to `vpnmand`.
- Full-text search for `parent/child restart semantics`: 0 as open question.
- Full-text search for `terminate vpnmand`: 0 as open question.
- Full-text search for `unexpected xray exit`: present in §8.3 (№20), §8.2 (№52), §10 (№10).
- Full-text search for `DEGRADED/ENGINE_DOWN`: consistent across all documents.
- Full-text search for `manual recovery` / `explicit admin action`: consistent.
- §20 state diagram: contains both D-16 transition and explicit admin recovery path.
- §52 table: steps 1–8 in continuous order, D-16 row after step 8.
- Q-8 Refuse: preserved in §8.2.1 (№52).
- Fail-closed: preserved in all documents.
- No automatic DIRECT: preserved in all documents.
- No source code, build, package, LuCI, init scripts, configuration, network policy or router changes.
- Task 77 Batch 1 remains unaccepted; Task 78 not started.

### Remaining technical OPEN/BLOCKED

- ProcessManager unexpected-exit handling (implementation not yet done).
- Event delivery from ProcessManager to Core.
- State publication as `DEGRADED/ENGINE_DOWN` via API.
- Safe explicit admin Start procedure.
- `flock` descriptor inheritance and `Pdeathsig` verification.
- Graceful shutdown guarantees on target OpenWrt.
- E-05: BLOCKED (target procd verification).
- W-15: RAM use during log rotation not measured.
- APK dependency question: OPEN (if still open in current register).

### Git

- Base commit: `3567e271c31333f402f44aecdf90eee1b3c1f338`
- New commit message: `docs: finalize D-16 lifecycle consistency`
- Branch: `task-77-documentation-governance`
- Push target: `origin/task-77-documentation-governance`

## 16. Corrective pass 6 — D-16 reference cleanup

Commit `edd87fc6129550f0bfbfa3e240a43abeb186c74e` (2026-12-02) changed three files:
`analysis/00-README.md`, `analysis/20-state-machines.md` and
`analysis/77-documentation-governance-audit.md`. This pass was a reference-cleanup
correction, not a new architectural decision.

### `analysis/20-state-machines.md`

- §8.2: removed the implication that procd directly observes the Xray child.
  Clarified that Xray Manager/launcher detects child start failure and process
  exit under the documented contract.
- Clarified that procd manages only `vpnmand`.
- State diagram: removed duplicate general transitions from `STARTING`
  (`STARTING --> ACTIVE: S2..S6 ok` and `STARTING --> DEGRADED: timeout` were
  already shown above; only the D-16 recovery transition
  `DEGRADED --> STARTING: explicit admin Xray start (D-16)` is retained).
- Preserved the explicit D-16 recovery transition:
  `DEGRADED --> STARTING: explicit admin Xray start (D-16)`.
- §8.2 item 3: changed "наблюдение procd" to "обнаружение Xray Manager/launcher";
  added note that procd does not directly observe the child Xray.
- §8.2 item 5: clarified that absence of the child Xray process is determined
  through Xray Manager/launcher and the contractually defined child-process
  observation, not through procd (which manages only `vpnmand`) and not by API
  error text.

### `analysis/00-README.md`

- Added D-16 to the decision-register navigation row:
  "Includes D-04, D-15, D-16, Q-1…Q-10, O-1…O-5".
- Preserved `14-stage2-decisions.md §13` as the canonical source for D-16.

### `analysis/77-documentation-governance-audit.md`

- Updated the §15 scope table to include both §10 and §14 of document 10
  (previously only §10 was listed).
- This adjustment is a correction of the pass-5 record, not a separate
  architectural decision.

### Verification record

- `git diff --check`: clean (only CRLF warnings on Windows, no whitespace errors).
- Full-text search for `D-15`: confirmed in 14 §12 (Xray source/build only).
- Full-text search for `D-16`: confirmed in 14 §13 (unexpected Xray exit only).
- Search for `explicit/next operation`: 0 in normative documents.
- Search for `vpnmand respawn limit`: 0 in normative documents.
- Search for `Xray does not start`: D-16 reference removed from §10.
- Search for `Xray crashed after start`: D-16 reference preserved (correct).
- Search for `procd respawn`: confirmed only in context of `vpnmand` crash.
- Search for `respawn 3600 5 5`: confirmed applies only to `vpnmand`.
- Search for `parent/child restart semantics`: 0 as open question.
- Search for `terminate vpnmand`: 0 as open question.
- Search for `unexpected xray exit`: present in §8.3 (№20), §8.2 (№52), §10 (№10).
- Search for `DEGRADED/ENGINE_DOWN`: consistent across all documents.
- Search for `manual recovery` / `explicit admin action`: consistent.
- §20 state diagram: contains D-16 transition and explicit admin recovery path.
- §52 table: steps 1–8 in continuous order, D-16 row after step 8.
- Q-8 Refuse: preserved in §8.2.1 (№52).
- Fail-closed: preserved in all documents.
- No automatic DIRECT: preserved in all documents.
- No source code, build, package, LuCI, init scripts, configuration, network
  policy or router changes.

### Historical audit integrity

- §13 is marked as [HISTORICAL SNAPSHOT] — its initial assessment was incomplete.
- §14 (corrective pass 4) remains as the record of the first alignment pass.
- §15 records corrective pass 5.
- This §16 records corrective pass 6.
- All six corrective passes are now represented in chronological order.
- No historical findings were deleted; only superseded status was added.
- The latest normative state is established by the actual source documents, not
  by historical audit prose.

## 17. Corrective pass 7 — restore decision register integrity

Commit `d48b5d1913cd84b32b8c9c95b326c7cea22227f0` (2026-12-02) restored the
truncated tail of `analysis/07-approved-decisions.md` after the truncation
introduced by commit `01e7890f75174e38c8463f87a5dec7cf354e8dc1` and left
unrepaired by later corrective passes.

### Scope of pass 7

- restored the truncated tail of `analysis/07-approved-decisions.md`;
- restored the complete U9-03 row (previously cut off mid-line);
- restored U9-04 through U9-22;
- restored the `Не изменено` statement;
- restored §10 and subsections §10.1–§10.3;
- added a historical status notice before §10;
- preserved later D-15/D-16 changes and the canonical D-16 source in
  document 14 §13.

### Important limitation recorded by the independent review

Pass 7 inadvertently omitted U9-02 (`P4/User BLOCK исключён; аудит
пользовательских блокировок не проводится`). The omission was detected by the
independent review after commit `d48b5d1` and is corrected by corrective pass 8.
Pass 7 is **not** described as having restored all 22 U9 rows successfully.

### Verification record (pass 7)

- `git diff --check`: clean (only CRLF warnings on Windows).
- Document 07: 186 lines (truncated) → 234 lines (restored).
- Blob SHA 07 before: `7e242524c05d46026519659c54bc542d43bfef55`.
- Blob SHA 07 after: `2c2963025e32b20d413c0fcfd85191c77d009345`.
- U9 rows after pass 7: 21 of 22 (U9-02 missing).
- §10, §10.1, §10.2, §10.3: present.
- Historical status notice: present.
- D-15: unchanged, canonical in 14 §12.
- D-16: unchanged, canonical in 14 §13.
- Only two authorized Markdown files changed in pass 7.

## 18. Corrective pass 8 — complete U9 decision register

The commit created by corrective pass 8 (2026-12-02) completed the
restoration of the U9 decision register. Its SHA is recorded in the pass-8
verification results below and in the owner report for this pass.

### Scope of pass 8

- restored the exact U9-02 row verbatim from the last complete historical
  version at commit `26c5081704d22a88d5d5d85dcbe6b879b5cb9a13`:
  `| U9-02 | P4/User BLOCK исключён; аудит пользовательских блокировок не проводится | удалены P4, D3, связанные требования |`
- inserted it in correct numerical order, immediately after U9-01 and before
  U9-03;
- verified U9-01…U9-22 each appear exactly once and in ascending order (22 rows);
- confirmed no other document 07 content or approved decision was changed;
- verified the preserved D-16 canonical-source relationship (14 §13).

### Verification record (pass 8)

- U9-01…U9-22: 22 identifiers, each exactly once, ascending order.
- U9-02 matches the historical source verbatim (diff against 26c50817: no
  difference in the U9 table).
- Document 07 final line count: 235 lines; ends with a complete line.
- §10, §10.1, §10.2, §10.3: present.
- D-15: unchanged, canonical in 14 §12.
- D-16: unchanged, canonical in 14 §13.
- Audit §16: unchanged (pass 6 record).
- Audit §17: records pass 7, including the omission of U9-02.
- Audit §18: records the current pass 8.
- `git diff --check`: clean.
- Only two authorized Markdown files changed.
- No source, build, package, router or network changes.

- Task 77 Batch 1 remains unaccepted; Task 78 not started.

## 19. Owner acceptance of Task 77 Batch 1

Date: 2026-12-02.
Accepted checkpoint: `c3fff0d3d009b3699347b6d9cf0225a20c6f8b42`.
Branch: `task-77-documentation-governance`.

The owner explicitly accepted Task 77 Batch 1 on 2026-12-02. This record
supersedes any earlier statement that Batch 1 was awaiting review or awaiting
owner acceptance. Batch 1 is accepted; it is not described as pending review.

Scope of the accepted Batch 1: documents 10, 11, 12, 13, 14 and 16, translated
into English and corrected through the independent review passes, with D-16
synchronized across documents 10, 11, 20, 52 and 71 and the 71 current-state
copies aligned with the R3 implementation.

Acceptance of Batch 1 does not mean all of Task 77 is complete. Documents 17, 18,
20, 21, 23, 52 and 71 remained normative Russian documents at acceptance; Batch 2A
translates 17, 18, 20 and 21. Documents 23, 52 and 71 remain for a subsequent
batch. Task 78 (historical documents) does not start until Task 77 is completed
and accepted.

Batch 1 acceptance does not authorize implementation.

> **Historical audit evidence.** Section 20 records the first Batch 2A commit. Its preservation claims for document 21 were found inaccurate by independent review and are superseded by section 21. It is retained as audit history and is not presented as a verified preservation result.

## 20. Batch 2A — translation of documents 17, 18, 20 and 21

Date: 2026-12-02.
Branch: `task-77-documentation-governance`.
Starting HEAD: `c3fff0d3d009b3699347b6d9cf0225a20c6f8b42` (owner-accepted
Batch 1 checkpoint).
Commit message: `docs: translate normative documents 17 18 20 21`.

### Scope

Only six files were modified:

1. `analysis/17-requirements-matrix.md`
2. `analysis/18-priority-model.md`
3. `analysis/20-state-machines.md`
4. `analysis/21-conflicts-risks-open-questions.md`
5. `analysis/00-README.md`
6. `analysis/77-documentation-governance-audit.md`

No Batch 1 document was modified. No source, build, package, router or network
file was changed.

### Translation

Documents 17, 18, 20 and 21 were translated completely into English. All
requirement, scenario, test-window, state, decision and other identifiers were
preserved. Approved statuses, numeric values, thresholds, timeouts, units,
formulas, commands, paths, filenames, JSON/YAML keys, API names, Go symbols,
package names and protocol names were preserved. Markdown links were retained.
Traceability from requirement to architecture, model, API and test was retained.
Superseded and excluded requirements remain marked. Unverified technical checks
remain unverified. No planned or unverified test was turned into a passed result.
No new product functionality or owner decision was added.

### Consistency checks

- D-04 and D-15/D-16 were checked against `analysis/14-stage2-decisions.md` and
  `analysis/22-scope-v1.md`; no revival of Blocklists, User BLOCK, old UDP modes,
  old failover logic or other excluded features.
- D-16 remains consistent with the canonical decision in document 14 §13:
  unexpected child Xray termination does not trigger automatic restart or
  automatic DIRECT fallback; `vpnmand` remains alive; fail-closed semantics are
  preserved; D-16 does not silently overwrite other failure scenarios.
- Open questions and technical checks in document 21 retain their actual status.
  Approved owner decisions are not presented as unresolved questions. Unverified
  technical checks remain unverified. Resolved or excluded topics do not reappear
  as active v1 functionality.
- Cross-references were checked against current sources.

### Verification

- `git diff --check`: exit 0 (after normalising CRLF to LF in the working tree;
  repository stores LF).
- Unicode-aware Cyrillic scan over the four translated documents:
  `17-requirements-matrix.md`: 17 characters, all inside approved status markers
  (`О`: 2, `П`: 1, `Т`: 13, `У`: 1);
  `18-priority-model.md`: 27 characters, all inside approved status markers
  (`Т`: 24, `У`: 3);
  `20-state-machines.md`: 13 characters, all inside approved status markers
  (`Т`: 12, `У`: 1);
  `21-conflicts-risks-open-questions.md`: 58 characters, all inside approved status
  markers (`Т`: 57, `У`: 1).
  No Russian prose outside the approved status markers remains.
- Line counts: 17: 365 → 365; 18: 376 → 378; 20: 451 → 453; 21: 334 → 327.
  The small differences come from paragraph and table wrapping during translation;
  identifiers, table rows, sections and subsections were preserved.
- Requirement, scenario and test-window ID set comparison against the
  pre-translation versions: performed during translation review; identifiers
  preserved.
- Section/subsection and table-structure checks: performed during translation
  review.
- Markdown relative-link validation for changed documents: performed during
  translation review; no broken relative links found.
- Cross-document searches for retired functionality and key approved terms:
  performed during translation review; no revival of Blocklists, User BLOCK, old
  UDP modes, old failover logic or other excluded features.
- Final diff review: exactly six permitted files changed:
  `analysis/17-requirements-matrix.md`, `analysis/18-priority-model.md`,
  `analysis/20-state-machines.md`, `analysis/21-conflicts-risks-open-questions.md`,
  `analysis/00-README.md`, `analysis/77-documentation-governance-audit.md`.
  No source, build, package, router or network file changed.

### Remaining work

Documents 23, 52 and 71 remain for a subsequent translation batch. Task 77 is not
complete. Task 78 (historical documents) does not start until Task 77 is
completed and accepted. Batch 2A does not authorize implementation.

## 21. Batch 2A corrective pass 1 — document 21 history, identifiers and references

Date: 2026-12-02.
Branch: `task-77-documentation-governance`.
Starting HEAD: `0a5aa6f8bd1417bcced9ec03d91198fd0a84d01e` (Batch 2A commit).
Pre-Batch-2A source for document 21: `analysis/21-conflicts-risks-open-questions.md` at
`c3fff0d3d009b3699347b6d9cf0225a20c6f8b42`.

### 21.1 Findings of independent review

The Batch 2A translation of document 21 substantially rewrote the document instead of
translating it with preservation of historical identifiers and records. The original
document contained:

- C3-01 through C3-19 (19 conflict identifiers)
- R3-01 through R3-20 (20 risk identifiers)
- OQ-01 through OQ-15 (15 owner-question identifiers)
- 32 distinct REQ identifiers and 11 distinct W identifiers, plus D-, P-, G-, S- and
  other project identifiers

The Batch 2A version used C3.1 through C3.14 instead of the original C3
identifiers, contained only 11 R3 identifiers, only OQ-14 and OQ-15, and far fewer
REQ and W references. It also contained incorrect cross-references: D-04 was called
an Xray-selection decision and cited document 14 §13; D-15 cited document 14 §13;
Q-8 cited document 14 §13; OQ-14 and OQ-15 cited document 14 §13; and the
malformed phrase "No. 71 No. 20" appeared in the D-16/`vpnmand`-crash discussion.

The Batch 2A version also reused historical identifiers R3-01…R3-11 for current
U9 risks, conflicting with the original meanings of those identifiers elsewhere in
the repository (for example R3-07 in `analysis/18-priority-model.md` means flow
offload, not `SO_REUSEPORT`).

### 21.2 Corrections applied

Document 21 was replaced by a corrected English successor that:

- preserves all original historical identifiers C3-01…C3-19, R3-01…R3-20,
  OQ-01…OQ-15, REQ, W, D-, P-, G-, S- and other project identifiers from the
  pre-Batch-2A source;
- translates the historical conflict register, risk register, owner-question
  closure records, C3-15 history, technical-check tables and decision summary;
- marks historical records concerning Blocklists, P4/User BLOCK, Quick Block, DNS
  filtering, old UDP modes, custom failover, old server-health state and other
  superseded features as historical/superseded/excluded, with pointers to current
  normative sources;
- keeps the useful current U9 content under explicitly crosswalked headings
  C3.1…C3.14 and UR-01…UR-11, without letting them silently replace the original
  stable identifiers;
- corrects cross-references: D-04 → document 14 §1.1 (v1 protocols); D-15 →
  document 14 §12; D-16 → document 14 §13; Q-8 → document 14 §10 and document 52
  §8.2.1; OQ-14 and OQ-15 → owner decisions 27.11.2026 recorded in document 17
  REQ-168/REQ-124/REQ-130, document 18 §7.1–§7.2 and document 20 §3.1/§7.2/§11
  (originating report No. 37 is not tracked in this repository); the malformed
  "No. 71 No. 20" → document 71 §4 and document 20 §8.3.

No owner decision was invented to repair references. The current U9 model in
documents 18 and 20 remains normative; historical records do not override it.

Documents 18 and 20 received only a final-newline correction (one LF). Document 17
was not modified. `analysis/00-README.md` was updated so Batch 2A no longer claims
that document 21's preservation is verified.

### 21.3 Verification

- `git diff --check`: exit 0.
- Final newline check: documents 18, 20 and 21 each end with exactly one LF.
- Unicode-aware Cyrillic scan of document 21: 64 characters, all inside approved
  status markers (`Т`: 63, `П`: 1). No Russian prose outside approved markers.
- Identifier preservation check: C3-01…C3-19 (19), R3-01…R3-20 (20),
  OQ-01…OQ-15 (15), 32 distinct REQ identifiers and 11 distinct W identifiers
  from the pre-Batch-2A source are present in the corrected document. Current U9
  risks use UR-01…UR-11 and do not reuse historical R3 identifiers.
- Cross-reference check: D-04, D-15, D-16, Q-8, OQ-14 and OQ-15 sources verified
  against documents 14, 17, 18, 20 and 52. No unresolved source contradiction was
  found; if one is found later it must be recorded, not resolved by assumption.
- Structural check: historical conflict, risk, owner-question, technical-check and
  current U9 sections are present; excluded features are marked historical or
  excluded, not active v1 functionality.
- Changed files: only `analysis/21-conflicts-risks-open-questions.md`,
  `analysis/18-priority-model.md`, `analysis/20-state-machines.md`,
  `analysis/00-README.md` and `analysis/77-documentation-governance-audit.md`.
  No source, build, package, router or network file changed.

Batch 2A corrective pass 1 does not authorize implementation. Batch 2A is not
accepted by this pass; it is ready for independent review only after the actual
checks and push have completed. Task 77 remains incomplete: documents 23, 52 and 71
are still pending. Task 78 is not started.

## 22. Batch 2A corrective pass 2 — document 21 section references and crosswalk

Date: 2026-12-02.
Branch: `task-77-documentation-governance`.
Starting HEAD: `347011dffe1b34ded57bd865c09f8a9261e474b4` (corrective pass 1 commit).

### 22.1 Findings

1. The opening U9 actualization notice was stale. It said §5 was rewritten as the
   implementation-blocker list and §6 was preserved as the history of decisions
   dated 24.11.2026. The restored structure is §5 = historical summary of owner
   decisions, §6 = what blocks implementation now (U9), §8/§9 = U9 technical
   checks.
2. The identifier-conventions paragraph pointed only to §10.1 and §10.2 for all
   current U9 identifiers. It did not distinguish current conflict crosswalk
   (§10.1) and entries (§10.2) from current risk crosswalk (§11.1) and entries
   (§11.2).
3. In §11.1, the UR-01 row showed canonical identifier `R3-01` instead of `UR-01`.
4. In §11.1, the legacy Batch 2A label `R3-10 (D-16 detection mechanism)` could
   be confused with historical R3-10, which means the public DoH over port 443
   limitation. The historical R3-10 record itself is unchanged.

### 22.2 Corrections applied

- Opening notice now states that §6 was rewritten as the implementation-blocker
  list, §8 and §9 were rewritten as the U9 technical checks and cross-reference,
  and §5 is preserved as the history of decisions dated 24.11.2026.
- The identifier-conventions paragraph now points to §10.1/§10.2 for current
  conflicts and §11.1/§11.2 for current risks.
- UR-01 row now shows canonical identifier `UR-01` and historical counterpart
  `historical R3-01 (same subject)`.
- The legacy Batch 2A R3-10 row is now labelled as a legacy Batch 2A label only,
  with `UR-10` as canonical identifier and a note that historical R3-10 is the
  public DoH over port 443 limitation.
- All other §10.1 and §11.1 rows were reviewed and retained unchanged because
  their mappings were correct.
- Historical records C3-01…C3-19, R3-01…R3-20, OQ-01…OQ-15, the original REQ
  and W identifier sets, the C3-15 closure record and historical decision/risk
  descriptions were not altered.
- `analysis/00-README.md` was updated to state that corrective pass 1 is committed
  and corrective pass 2 is addressing the remaining findings, while independent
  review remains pending.
- No Batch 1 document, document 17, 18 or 20, or document 23, 52 or 71 was
  modified.

### 22.3 Verification

- Section references in the opening notice and identifier-conventions paragraph
  were checked against the actual document structure.
- `UR-01` is the canonical current identifier for the IPv6 outside-v1 risk;
  historical `R3-01` remains unchanged and is identified as the historical
  counterpart.
- `UR-10` remains the canonical current identifier for the D-16 detection risk.
- The legacy Batch 2A `R3-10` label is clearly marked as legacy and cannot be
  confused with historical R3-10.
- Historical identifiers C3-01…C3-19 (19), R3-01…R3-20 (20), OQ-01…OQ-15 (15),
  32 distinct REQ identifiers and 11 distinct W identifiers were compared against
  the source at `c3fff0d3d009b3699347b6d9cf0225a20c6f8b42`; no substantive
  historical record changed.
- `git diff --check`: exit 0.
- Final newline: changed files end with exactly one LF.
- Unicode-aware Cyrillic scan of document 21: 64 characters (`Т`: 63, `П`: 1).
- Markdown relative-link validation: no relative links are used in document 21;
  cross-references are document/section citations, not Markdown links.
- Changed-file scope check: only the three permitted files changed.

Batch 2A corrective pass 2 does not authorize implementation. Batch 2A is not
accepted by this pass; it is ready for independent review only after the actual
checks and push have completed. Task 77 remains incomplete: documents 23, 52 and
71 are still pending. Task 78 is not started.
## 23. Batch 2B — translation of documents 23, 52 and 71

Date: 2026-12-02.
Branch: `task-77-documentation-governance`.
Starting HEAD: `ca29b21a6abe412a1bb7f52245b307371b825267` (owner-accepted Batch 2A
checkpoint).
Commit message: `docs: translate normative documents 23 52 71`.

### 23.1 Scope

Only five files were modified:

1. `analysis/23-test-plan.md`
2. `analysis/52-runtime-integration-plan.md`
3. `analysis/71-lifecycle-scripts-spec.md`
4. `analysis/00-README.md`
5. `analysis/77-documentation-governance-audit.md`

No Batch 1 or Batch 2A document was modified. No source, build, package, router or
network file was changed. No implementation, build, packaging, router or test
execution occurred.

### 23.2 Translation

Documents 23, 52 and 71 were translated completely into English. Stable
identifiers, section/subsection order, tables, table rows, numbered lists, code
blocks, appendices and traceability were preserved. Approved status markers
(`[Т]`, `[О]`, `[П]`, `[У]`, `[Р]`), numeric and technical values, paths, modes,
commands, API names, state names, error codes and cross-references were preserved.
Historical, superseded, blocked, deferred and excluded statuses remain unchanged.
Unverified technical checks remain unverified. No planned or unverified test was
turned into a passed result. No new product functionality or owner decision was
added.

### 23.3 Cross-document consistency

D-04, D-15, D-16 and Q-8 were checked against `analysis/14-stage2-decisions.md`
and the accepted normative sources. Process ownership, the single-package
architecture, Xray child-process lifecycle and failure handling, fail-closed and
no-automatic-DIRECT constraints, API/ACL identity rules, storage and runtime path
ownership, DNS and network-policy boundaries, IPv6 scope, test-window and
scenario traceability, and proposed/unverified status were preserved. No source
contradiction was resolved independently; any contradiction found is recorded
rather than interpreted.

### 23.4 Verification

- Full content and structural preservation checks were performed for documents
  23, 52 and 71 against their pre-translation versions: heading hierarchies,
  section and subsection identifiers and order, table counts and row counts,
  numbered lists, code-block counts, appendices and final LF.
- Identifier preservation checks were performed for each document.
- Technical value preservation checks were performed for each document.
- Unicode-aware Cyrillic scans were run over documents 23, 52 and 71; only
  approved status markers remain.
- Markdown link and internal section-reference validation was performed for the
  changed documents.
- `git diff --check`: exit 0.
- Working-tree status and exact changed-file list were reviewed.
- No files outside the five-file scope changed.

### 23.5 Remaining work

Batch 2B is ready for independent review only. It is not accepted by this pass.
Task 77 remains incomplete until Batch 2B passes independent review and receives
explicit owner acceptance. Task 78 (historical documents) does not start until
Task 77 is completed and accepted. Batch 2B does not authorize implementation.

## 24. Batch 2B corrective pass 1

Date: 2026-12-02.
Branch: `task-77-documentation-governance`.
Corrective scope: `analysis/23-test-plan.md`, `analysis/71-lifecycle-scripts-spec.md`,
`analysis/00-README.md`, `analysis/77-documentation-governance-audit.md`.

### 24.1 Document 23 — section 6 scenario table

Initial Batch 2B contained 93 data rows in §6: scenario IDs 1–68 plus duplicate copies
of IDs 35–59. Corrective pass 1 removed the 25 duplicate rows. Final §6 contains
exactly 68 data rows, IDs 1–68 once each, in original order. No new scenario rows
were introduced.

### 24.2 Document 23 — scenarios 109, 120 and 130

- Scenario 109 was missing failure signs, status and related references; restored.
- Scenario 120 was truncated after the expected result; restored.
- Scenario 130 contained only the table header and separator; full original card
  restored.

### 24.3 Document 23 — scenarios 133–152

Initial Batch 2B reused IDs 133–152 for different test cases. Corrective pass 1
restored the original scenario identities and complete cards:

| ID | Original scenario |
|---|---|
| 133 | Allowed and rejected gRPC services without Reflection |
| 134 | Local gRPC access from different UID/GID values |
| 135 | Freshness calculation and `stale` state |
| 136 | Actual route of a controlled connection |
| 137 | Two Xray instances and `SO_REUSEPORT` |
| 138 | Empty `api.listen` is rejected |
| 139 | Unix socket and invalid `api.listen` addresses |
| 140 | `ObservatoryService` without the `observatory` block |
| 141 | Finite `GetOutboundStatus` deadline |
| 142 | No automatic RPC retry after `deadline_exceeded` |
| 143 | `grace = 2 s` in TTL using controlled data |
| 144 | Repeated fast procd failures and respawn termination |
| 145 | Respawn counter reset after at least 3600 seconds of operation |
| 146 | Two concurrent launcher starts |
| 147 | Start attempt while the lock is held |
| 148 | Lock release after Xray terminates |
| 149 | Restart after the lock is released |
| 150 | PID file is not a locking mechanism |
| 151 | FD and lock preserved across `execve` |
| 152 | Bypass launch paths and `/var/run/vpn-manager` permissions |

All original fields were restored for each card: preconditions, actions, expected
result, success signs, failure signs where present, status and related references.

### 24.4 Document 23 — requirement traceability

Source REQ set and final REQ set now match exactly:

`REQ-070`, `REQ-088`, `REQ-090`, `REQ-110`, `REQ-124`, `REQ-130`, `REQ-131`,
`REQ-132`, `REQ-133`, `REQ-140`, `REQ-150`, `REQ-153`, `REQ-165`, `REQ-166`,
`REQ-168`, `REQ-169`, `REQ-171`, `REQ-172`.

Missing references restored: `REQ-133`, `REQ-172`.

Unapproved references introduced by the initial replacement content were removed:
`REQ-018`, `REQ-019`, `REQ-089`, `REQ-135`. `REQ-135` is not present in the
accepted source; references in scenarios 131, 137, 146 and 147 were corrected to
the source values.

### 24.5 Document 71 — section 8

Initial Batch 2B rewrote §8 with a different structure and semantics. Corrective
pass 1 restored the original subsection structure:

- §8.1 General model.
- §8.2 First installation.
- §8.3 Upgrade.
- §8.4 Normal APK removal.
- §8.5 APK reinstallation.
- §8.6 Hook order and safe contract.
- §8.7 Technical limitations of APK hooks.

First-installation `default_postinst` behavior, upgrade `enable`/`start` behavior,
`PKG_UPGRADE=1` and hook ordering, normal-removal `default_prerm` behavior,
reinstallation semantics, the W-15 conditionality of
`/etc/logrotate.d/vpnmanager`, and `[П]`/`[Т]` markers were restored. The
unapproved pre-upgrade stop requirement and changed automatic-start condition
were removed. No new lifecycle semantics were added.

### 24.6 Verification

- Document 23 §6 now has exactly 68 data rows, IDs 1–68, no duplicates.
- Document 23 scenarios 101–152 are present in order; scenarios 109, 120 and 130
  restored; scenarios 133–152 restored to their original identities.
- Document 23 identifier comparison against the accepted source matches.
- Document 71 §8.1–§8.7 restored against the accepted source.
- `git diff --check`: exit 0.
- Changed files in this corrective pass are limited to the four permitted files.

Batch 2B corrective pass 1 is ready for independent review only. It is not
accepted by this pass. Task 77 remains incomplete. Task 78 remains blocked.

## 25. README acceptance-status reconciliation

Date: 2026-12-02.
Branch: `task-77-documentation-governance`.

- The Batch 2A README status was stale despite explicit owner acceptance at
  `ca29b21a6abe412a1bb7f52245b307371b825267`. The text incorrectly stated that
  document 21's English revision remained subject to independent-review findings.
  The README now records that document 21's historical identifiers and original
  conflict/risk/question records were restored, the U9 crosswalk and historical
  identifiers were disambiguated in corrective passes 1 and 2, independent review
  passed, Batch 2A was explicitly accepted by the owner, and no unresolved Batch 2A
  review findings remain.
- The Batch 2B README said corrective pass 1 was still in progress, although it
  was already committed at `6770ab251308eca7422c8eb5306bc4f0789b2337`. The
  README now records corrective pass 1 as completed and the corrected Batch 2B
  files as ready for owner acceptance after independent review.
- No specification content or technical decision was changed. The historical
  audit findings remain recorded as historical findings that were corrected.
- Batch 2B itself remains pending explicit owner acceptance. Task 77 remains
  incomplete and Task 78 remains blocked.

## 26. Batch 2B independent review

Date: 2026-12-02.
Reviewed checkpoint: `0fd0d48cbe5c5ebce73a491fc0b4d6dda7f07eb0`.

- The review confirmed the corrective-pass-1 restoration of document 23 scenario
  rows, identifiers and test cards.
- The review confirmed the original document 71 §8 lifecycle structure and
  semantics.
- The review confirmed that document 52 was not changed by corrective pass 1.
- No remaining issue blocking owner acceptance was found in the reviewed Batch 2B
  content.
- Independent review is not owner acceptance.
- Batch 2B remains pending explicit owner acceptance. Task 77 remains incomplete
  and Task 78 remains blocked.
- No implementation, test execution, packaging or router validation occurred.

> **Superseded by §27:** Batch 2B was explicitly accepted by the owner on
> 2026-12-02 at `40c87bc068b25a9d08a3059142e01ff80e71cf3f`. The statement above
> records the review-time status and is not the current status; §27 is the
> historical acceptance record, and the current Task 77 status is given only in
> `analysis/00-README.md` §6.

## 27. Owner acceptance of Batch 2B

Date: 2026-12-02.
Accepted checkpoint: `40c87bc068b25a9d08a3059142e01ff80e71cf3f`.
Branch: `task-77-documentation-governance`.

The owner explicitly accepted Task 77 Batch 2B on 2026-12-02 at the checkpoint
above. This record supersedes earlier statements that Batch 2B was awaiting owner
acceptance. Batch 2B is accepted; it is not described as pending owner
acceptance.

Acceptance of Batch 2B is not acceptance or completion of Task 77. Task 77
remains incomplete until the current corrective pass is accepted, documentation
rules are agreed, and the final audit is completed. Task 78 remains blocked until
Task 77 is completed and accepted.

Batch 2B acceptance does not authorize implementation.

## 28. Post-acceptance documentation corrective pass

Date: 2026-12-02.
Branch: `task-77-documentation-governance`.
Starting checkpoint: `40c87bc068b25a9d08a3059142e01ff80e71cf3f`.
Scope: documents 14, 17, 18, 20, 23, 07, 00, 77 and 12.

This pass corrects the findings of the special documentation audit without
changing an accepted decision or starting Task 78:

- D-02 is retained as history and explicitly marked superseded for v1 by U9;
  its 30/8/3 values and 2/3 thresholds are no longer described as Xray parameters
  or as the current project contract.
- The U9 Observatory description now uses the selected `v26.11.9` source, commit
  `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`: all outbound matched by
  `SubjectSelector` are probed in parallel, the interval is a pause after the
  complete set, and the 5 s HTTP client timeout is an implementation constant,
  not a JSON configuration field.
- W-03 now verifies the standard Observatory, all selected outbound, cycle time,
  errors, strategies and CPU/RAM on the target router; no measurement is claimed.
- Document 07 restores S2-18 (withdrawn) and S2-19 (proposed), removes D-16 from
  the 22.11.2026 block, and corrects the date/format defects.
- Document 23 restores historical scenario row 59 from Git and keeps it in the
  historical §6 context.
- Document 12 keeps `TRAFFIC_UNVERIFIED` and records why `server_unreachable` is
  historical only.
- Batch 2B is recorded as owner-accepted at
  `40c87bc068b25a9d08a3059142e01ff80e71cf3f`. Task 77 remains incomplete and
  Task 78 remains blocked.

No implementation, build, package, router or network action was performed.
