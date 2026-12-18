# Task No. 164 — Phase 4 Audit Reconciliation and Acceptance Gap Closure

**Date:** 18.12.2026. **Branch:** `work`. **HEAD before this task:** `2fc51b648d9cc6d71d327545842c904cc004801f`. **Main:** unchanged (`4652df690ad83a3323c0f4e9ad917ddf88a85d6f`).

## 1. Task objective and scope

Task 164 reconciles the Phase 4 acceptance baseline after Tasks 148–163. It is a documentation and evidence-reconciliation task only. No production code, API, ACL, LuCI, package, process-manager, transaction-manager or policy-manager implementation was changed. No router operation was performed. No normative requirement or approved decision was changed.

## 2. Repository baseline

- Branch: `work`.
- HEAD: `2fc51b648d9cc6d71d327545842c904cc004801f`.
- Upstream: `origin/work` at the same commit.
- `main`: `4652df690ad83a3323c0f4e9ad917ddf88a85d6f`, unchanged.
- Working tree: only protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch`.
- Historical references: Task 161 `61d451e6db64b666a4ee02e5ccbefafcda44d7e5`; Task 163 `2fc51b648d9cc6d71d327545842c904cc004801f`.

## 3. Sources inspected

Normative and status sources: `AGENTS.md`, `analysis/00-README.md`, `analysis/12-stage2-ubus-api.md`, `analysis/14-stage2-decisions.md`, `analysis/17-requirements-matrix.md`, `analysis/22-scope-v1.md`, `analysis/23-test-plan.md`, `analysis/141-phase4-target-evidence-matrix.md`, `analysis/143-phase4-acceptance-readiness-report.md`, `analysis/156-phase4-closure-report.md`, `analysis/157-operational-reliability-verification-report.md`, `analysis/160-phase4-acceptance-blockers-report.md`, `analysis/161-task161-completion-report.md`, `analysis/162-task161-independent-audit-report.md`, `analysis/163-task163-documentation-corrections-report.md`, and `ROADMAP.md`.

Implementation and tests inspected: `internal/api/config.go`, `internal/engine/config.go`, `internal/txn/txn.go`, `internal/policy/policy.go`, `internal/api/features.go`, `internal/api/profiles` strict-validation path referenced by host tests, and the relevant target reports for profile validation, subscription reconciliation, Observatory, process lifecycle and package lifecycle.

## 4. Evidence methodology

Evidence levels used in this report:

- Implemented: code exists.
- Host-tested: behavior passed on a host/WSL environment.
- Build-verified: target binary/package was built successfully.
- Target-tested: behavior was tested on the actual AX3000T/OpenWrt environment.
- Production-package-tested: the actual production APK was tested, not only a Test Build.
- Partially tested: only a clearly defined subset was verified.
- Not tested: no sufficient evidence exists.

No PASS in this report means only "implementation exists" or "host tests pass." Target PASS requires target evidence.

## 5. Current status of Phase 4 criteria

### Fully satisfied for the exact verified scope

- C-03 selected set and manual override: PASS (Task 154 target).
- C-12 unexpected Xray child exit while `vpnmand` remains alive: PASS for the exact Task 157 scope only (no auto-restart; recovery via disable/enable).
- C-06 strict profile validation: PASS for the exact Task 157 target scope (7 invalid saves rejected with unchanged hash; valid save succeeded).
- C-15 M-10 `domain`/`suffix` semantics: PASS (Task 148 real target traffic).
- C-16 Hysteria2 / four-protocol tunnel: PASS for Hysteria2 (Task 150); VMess/Trojan target tunnels remain separate and NOT TESTED.
- T-01 `random`, T-02 `roundRobin`, T-04 `leastLoad`: PASS.
- T-03 `leastPing`: PASS for dynamic loss/recovery and `fallbackTag` behavior (Task 157; Task 152 traffic reused).
- T-06 Hysteria2 QUIC real tunnel: PASS (Task 150).
- T-09, T-10, T-11: PASS (Task 146).
- T-12: PASS with documented limitations.
- T-13: PASS (Task 148).

### Partially satisfied

- C-01 disabled intent with saved config: PARTIAL.
- C-04 freshness and state distinctions: PARTIAL (target cold start/ok/dead/engine-down; host/boundary tests for stale/API-error/unreadable).
- C-05 cold start and DIRECT vs blackhole fallback: PARTIAL (derived fallback diagnostics and harness fail-closed verified; unreadable settings and target stale/API-error/deadline branches not induced; product `direct_on_failure=false` path target-verified in Task 160).
- C-07 Default/Restricted deletion: PARTIAL (target verified built-in protection and removal refusal; Default edit acceptance recorded by host tests only).
- C-09 logrotate artifact/cron/W-15: PASS with limitations.
- C-10 mandatory Xray package artifact: PARTIAL (target Xray hash exact; production APK lifecycle not run).
- T-05 health/fallback boundaries: PARTIAL.
- T-07 populated LuCI workflow: PARTIAL (browser validation on an earlier build; current-build sandbox only).
- T-08 package lifecycle and cron: PARTIAL.
- T-14 package install/upgrade/removal/reinstall with Logs: PARTIAL.
- REQ-132 `direct_on_failure`: now target-verified for the product false path through Task 160, but the unreadable-settings branch remains host-only.
- REQ-133 manual override: target evidence covers preservation/rebinding on reorder and reset to auto when the pinned server disappears; remaining sub-criteria are host-tested.
- REQ-168 Observatory/status observability: PARTIAL (target fault branches not induced).
- REQ-169 restart/recovery: PARTIAL (C-12 verified; C-13/C-14 not run).
- REQ-172 singleton Xray/flock/respawn: PARTIAL (C-13/C-14 not run).
- W-03: PARTIAL (measurements recorded; open criteria remain).

### Blocked or not tested

- C-02 upgrade/start ordering: NOT TESTED on target.
- C-08 concurrent lifecycle/intent: NOT TESTED on target (host race tests pass).
- C-11 `prerm` safety: NOT TESTED on target (host tests pass).
- C-13 `vpnmand` crash with Xray live: NOT TESTED.
- C-14 procd respawn scenarios 153–154: NOT TESTED.
- Production APK upgrade/reinstall/unsafe-removal/failure-recovery/sysupgrade: NOT VERIFIED.
- `config.apply` and `config.discard`: unsupported; phase-boundary question.

## 6. Changes made to the matrix and Roadmap

- `analysis/141-phase4-target-evidence-matrix.md`: corrected C-05/T-05 wording to reflect the Task 160 product `direct_on_failure=false` verification; corrected C-06 to PASS for the exact Task 157 scope; corrected C-07 to PARTIAL with the exact limitation; added the Task 164 additions section.
- `ROADMAP.md`: added the Task 164 status change.
- `analysis/164-phase4-audit-reconciliation-report.md`: created this report.

Historical reports were not rewritten to pretend that later evidence existed at the time they were written.

## 7. Phase 4 versus Phase 6 scope analysis

`config.apply` and `config.discard` are defined in `analysis/12` §3.2 and D-06 requires staged apply with trial traffic verification, commit/rollback. Current implementation returns `VM_ERR_UNSUPPORTED` for both methods, and `internal/txn`/`internal/policy` are stage-1 stubs. The Roadmap assigns the Transaction Manager and the P0–P8 model, including prepare, validate, stage policy, trial, commit, rollback and recovery, to Phase 6.

Confirmed facts:

- The API contract names `apply` and `discard`.
- D-06 requires staged apply.
- Current code does not implement them.
- Phase 6 explicitly includes the transaction subsystem.

Interpretation: the contract may describe the overall product API while the Roadmap schedules implementation across phases. The available documents do not contain an explicit owner decision stating that Phase 4 must implement staged apply. Therefore Task 164 does not treat this as a silently resolved Phase 4 blocker, does not modify the contract, and does not implement the subsystem. The smallest owner decision needed is whether Phase 4 requires `apply`/`discard` implementation or whether explicit Stop/Start remains the approved Phase 4 apply mechanism until Phase 6.

## 8. Confirmed implementation defects

No confirmed mandatory implementation defect was found during Task 164. The previously known `config.apply`/`config.discard` gap is a scope/owner-decision question, not a newly discovered defect. The Task 157 test-driver assertion errors were test-side errors, not product defects. No code change was made.

## 9. Missing target evidence

The remaining mandatory target evidence is:

1. Observatory fault branches: stale beyond 312 s, API error while Xray is alive, finite deadline expiry while alive, unreadable settings, and correct status/fallback suppression for each.
2. T-03 dynamic selected-server loss using a safe sanctioned method.
3. Production APK upgrade, separately verified reinstall, unsafe-removal/prerm matrix, failed upgrade recovery, configuration/data retention, and sysupgrade behavior.
4. Live authenticated browser validation of the current build, including observability states and populated workflow.
5. Process lifecycle C-13/C-14: `vpnmand` crash with live Xray, orphan detection, second-start behavior, procd respawn exhaustion and counter reset.
6. W-03 resource and cycle verification: empty/non-matching `subjectSelector`, sequential mode, large-subscription concurrency, cycle boundary, open-connection behavior at fallback, and resource measurements.

## 10. Production APK lifecycle status

Task 160 verified the production APK `vpnmanager-0.2.0-r3.apk` installation, service start, `vpnmanager.config` response, ordinary removal, absence of residual `vpnmand` and `vpmtestctl`, and package/binary hashes. This is described as "installed", not as a proven clean/fresh installation. Upgrade, separately verified reinstall, unsafe-removal matrix, failed upgrade recovery, data/configuration retention and sysupgrade remain NOT VERIFIED. T-14 remains PARTIAL.

## 11. LuCI status

Task 121 performed authenticated browser validation on an earlier build. Task 146 performed real Chrome validation of the Logs page. Task 157 performed authenticated headless Chrome validation of the overview page in four observability states on the current build. Current-build populated workflow validation for all views remains PARTIAL. No complete visual retest of unrelated pages is required unless relevant code changed.

## 12. W-03 status

W-03 remains PARTIAL. Task 157 recorded Xray RSS 30.7–31.8 MB, 8 threads, ~0.39 s CPU over 268 s, loadavg 0.07–0.11, and `vpnmand` RSS ~18.5 MB. Open criteria are empty/non-matching `subjectSelector`, sequential mode, large-subscription concurrency, cycle boundary, open-connection behavior at fallback, unreadable settings, and product `direct_on_failure=false` boundaries. No numeric acceptance threshold was invented; the threshold remains an owner question.

## 13. Router restoration and backup risk

Task 160 reported restoration to the pre-test state: `/etc/vpnmanager` hashes matched, no `vpnmand` or Xray running, temporary root password removed, temporary test files removed. `/tmp/vpm160-backup` and `/tmp/vpmtools` remain. Their contents were not inspected in Task 164. They may contain credentials or private configuration. They must not be deleted without owner authorization. An authorized read-only inspection is required to establish file names, metadata, permissions, hashes and whether secret-bearing content may exist. No such inspection was performed in this task.

## 14. Findings

- MINOR-164-01: The historical Task 154 summary in `analysis/141` stated that the product `direct_on_failure=false` path was absent. This was corrected to reflect Task 160.
- MINOR-164-02: C-06 was still marked `HOST VERIFIED ONLY` although Task 157 provided target evidence. Corrected to PASS for the exact Task 157 scope.
- MINOR-164-03: C-07 was still marked `HOST VERIFIED ONLY` although Task 157 provided partial target evidence. Corrected to PARTIAL with the exact limitation.
- MAJOR-164-01: Mandatory Phase 4 target evidence remains incomplete for Observatory fault branches, T-03 dynamic loss, production APK lifecycle, LuCI current-build browser validation, C-13/C-14 and W-03.
- MAJOR-164-02: `config.apply`/`config.discard` remain unsupported and require an owner decision on the Phase 4/Phase 6 boundary.

No Critical finding was identified.

## 15. Accepted limitations and unresolved owner decisions

- No numeric CPU/RAM/cycle threshold is approved for W-03.
- The staged-apply versus Stop/Start decision for `config.apply`/`config.discard` remains unresolved.
- Production APK upgrade/reinstall/unsafe-removal/sysupgrade evidence remains missing.
- `/tmp/vpm160-backup` and `/tmp/vpmtools` remain unreviewed.

## 16. Exact remaining acceptance checklist

1. Authorize and run the Observatory fault-branch target procedure (stale, API error while alive, deadline expiry, unreadable settings).
2. Provide a safe sanctioned T-03 dynamic selected-server loss test and record next-cycle selection, fallback and recovery.
3. Run the production APK lifecycle matrix: upgrade, reinstall, unsafe removal, failed upgrade recovery, data/configuration retention, sysupgrade.
4. Run live authenticated browser validation of the current build, including observability states and populated workflow.
5. Run C-13/C-14 process lifecycle procedures.
6. Complete W-03 measurements or record the owner decision that no numeric threshold is required while still recording actual measurements.
7. Record the owner decision on `config.apply`/`config.discard` phase ownership.

## 17. Final acceptance recommendation

Task 164 is complete as a reconciliation and documentation task. Phase 4 remains BLOCKED, not accepted, not merged into `main`. The matrix and Roadmap now reflect the current evidence, including the Task 160 product `direct_on_failure=false` verification and the Task 157 target evidence for C-06/C-07. Phase 4 acceptance requires the remaining mandatory target evidence and explicit owner acceptance.

**Final status: COMPLETED — READY FOR OWNER REVIEW.**