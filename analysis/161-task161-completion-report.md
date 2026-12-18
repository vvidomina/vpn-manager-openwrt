# Task No. 161 — Completion Report (Audit Findings Closure)

**Date:** 18.12.2026. **Branch:** `work`. **HEAD at start:** `715ae14f03d3a922c438b875e68e73fd68558f5b`. **Main:** unchanged (`4652df690ad83a3323c0f4e9ad917ddf88a85d6f`).

## 1. Scope and result

Task 161 closed the mandatory findings of the Task 160 independent audit to the extent that the approved contracts, repository state and available evidence permit. Phase 4 remains BLOCKED, not accepted, not merged into `main`.

Summary of outcomes:

- Workstream A (config apply/discard): BLOCKED. The approved API contract (analysis/12 §3.2) requires `apply` and `discard` with trial semantics (D-06), but the staged-apply subsystem (txn, policy, trial traffic verification) is not implemented and is not authorized. The current Stop/Start workflow is not an approved substitute under D-06. No owner decision was invented. The conflict is reported exactly in §2.
- Workstream B (evidence matrix): C-12 corrected to PASS for the exact Task 157 scope only. C-13 and C-14 retain their actual BLOCKED status.
- Workstream C (production package lifecycle): no router operations were performed in this session (no router access/authorization available). Host-side packaging inspection and the existing Task 160 evidence were reused. Upgrade/reinstall/unsafe-removal matrix and production APK lifecycle remain PARTIAL/BLOCKED with the exact reason in §4.
- Workstream D (router restoration): no router operations were performed in this session. The Task 160 restoration evidence is reused and cited; re-verification on the router remains BLOCKED with the exact reason in §5.
- Workstream E (documentation and independent audit): updated `analysis/141`, created this report and the independent audit report `analysis/162-task161-independent-audit-report.md`.

## 2. Workstream A — config apply/discard contract

### 2.1 What the approved contract requires

`analysis/12-stage2-ubus-api.md` §3.2 defines:

- `apply` `{expected_revision, canary_mac?, client_token?}` -> `{op_id}`; `apply` with `expected_revision` != current -> `VM_ERR_CONFLICT`; "Success means `Applied` only after the trial (D-06)."
- `discard` `{expected_revision}` -> `{revision}`.

D-06 (analysis/14 §1.1) requires staged apply: validation, preflight, trial with traffic verification, commit/rollback. The ACL registry (analysis/12 §6) grants `set`, `apply`, `discard`, `validate` to the control group.

### 2.2 What is implemented

- `internal/engine/config.go`: `GetConfig`, `SaveConfig` (revision check, validation, persistence, no Xray start/stop). `ConfigRevision` is a non-negative int32-compatible FNV-1a content hash.
- `internal/api/config.go`: `configCall` handles `get`, `set`, `validate`. `apply` and `discard` fall through to the unsupported branch (`VM_ERR_UNSUPPORTED`).
- `internal/txn` and `internal/policy` are stage-1 stubs: every operation returns `VM_ERR_UNSUPPORTED`. No trial traffic verification, no rollback, no policy staging exists in the product.
- The only implemented apply mechanism is explicit Stop/Start (`Engine.Enable`/`Engine.Disable`), which regenerates, validates, starts Xray and publishes the configuration. Saved settings (including `direct_on_failure`) become active only after that explicit reconnect; `config_state` reports `PendingReconnect` while Xray runs.

### 2.3 Conflict and stop condition

Implementing `apply`/`discard` as the contract requires would need the staged-apply subsystem (transaction manager, policy staging, trial traffic verification, rollback and recovery), which is not implemented and is not authorized by this task. Redefining the contract to accept Stop/Start as the apply mechanism would be an unapproved requirements/API change, and no owner decision authorizing it exists. Per the Task 161 stop conditions, this workstream is stopped and reported as a blocker rather than resolved.

### 2.4 What was verified

- Host tests: `go test ./internal/api ./internal/engine ./internal/ubus ./internal/config -count=1` pass (unchanged from Task 160).
- `gofmt` and `git diff --check` pass.
- No code change was made in this workstream; no regression was introduced.

### 2.5 Required owner decision

One of:

1. Authorize implementation of the staged-apply subsystem (txn, policy, trial, rollback, recovery) and the `apply`/`discard` RPCs against it; or
2. Record an explicit owner decision that explicit Stop/Start is the approved apply mechanism for settings, and update `analysis/12` §3.2, `analysis/14` (D-06 scope), `analysis/17`, `analysis/23` and traceability accordingly.

Until one of these is chosen, `config.apply` and `config.discard` remain `VM_ERR_UNSUPPORTED` and Phase 4 remains BLOCKED on this point.

## 3. Workstream B — evidence matrix correction

Updated `analysis/141-phase4-target-evidence-matrix.md`:

- C-12 corrected to PASS for the exact Task 157 scope only: unexpected Xray child exit while `vpnmand` remains alive; `DEGRADED/ENGINE_DOWN` publication; `process.running=false`; `observability.engine_down=true`; no automatic Xray restart; recovery through explicit disable/enable. Lock/config release and longer waits were not separately asserted and remain outside the verified scope.
- C-13 and C-14 retain their actual BLOCKED status and are kept separate.
- T-03 and other criteria were not inflated; T-03 remains PASS only for the verified dynamic loss/recovery and `fallbackTag` scope recorded in Task 157.
- Added a "Task 161 additions" section recording Workstreams A, C and D status.

Task 157/159/160 statuses in the matrix were checked against their reports (`analysis/157`, `analysis/158`, `analysis/159`, `analysis/160-phase4-acceptance-blockers-report.md`, `analysis/161-task160-independent-audit-report.md`) and found consistent.

## 4. Workstream C — production package lifecycle

### 4.1 Host-side inspection performed

- Packaging contract inspected: `packaging/vpnmanager/Makefile` (package `vpnmanager` 0.2.0-r3, `DEPENDS:=+logrotate`, `CONFLICTS:=xray-core`, APK negative dependency `!xray-core`, RSTRIP disabled, pinned Xray SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`).
- Production APK from Task 160: `vpnmanager-0.2.0-r3.apk`, SHA-256 `7060c0cb5a32e049fa85ee14f1052ac8aafd7b162b5bed08e97e6146cab0ea3e`; vpnmand SHA-256 `6428691cca9e696be55d657dd11d9ac6ca030c57ab7700e82258a0f4ab835d36`; no `vpmtestctl`.
- `prerm` hook inspected: waits up to 5 s for `vpnmand` to stop, refuses removal while `xray` runs or while the singleton lock/PID file describes a live or ambiguous process, never kills by PID file, never removes locks/state/data.
- Task 160 evidence reused: production APK installed, started, served `vpnmanager.config`, removed cleanly; no residual `vpnmand` or Xray.

### 4.2 Blocked items and exact reason

No router operations were performed in this session because no router access, credentials or authorized test window are available in this environment (AGENTS.md §4 and the OpenWrt workflow skill prohibit SSH/install/remove/restart without explicit authorization). Consequently the following remain PARTIAL/BLOCKED and are not claimed as verified:

- upgrade from a prior production package version (no prior production artifact available in this workspace for comparison);
- removal in a clean stopped state on the router beyond the Task 160 single run;
- reinstall and package-owned file/service/ACL/cron/process verification on the router;
- unsafe `prerm` induction on the router (would risk orphaned Xray or loss of access; not attempted);
- `sysupgrade` retention.

Host-side `prerm` tests (`tools/test-package-prerm.sh`, 40/40) and lifecycle PID checks (405/405) are reused as host evidence only and are not substituted for target evidence.

## 5. Workstream D — router restoration

No router operations were performed in this session (same reason as §4.2). The Task 160 restoration evidence is reused and cited:

- `/etc/vpnmanager` hashes matched the pre-test backup; no `vpnmand` or Xray running; temporary root password removed; temporary test files removed.
- `/tmp/vpm160-backup` and `/tmp/vpmtools` remain.

Re-verification of `/etc/vpnmanager` content and SHA-256, `/etc/config`, crontab, process state, temporary users/passwords, listeners, temporary files, sessions, subscriptions, package state, firewall/routes/DNS against the pre-test baseline, and inspection/cleanup of `/tmp/vpm160-backup` could not be performed in this session and remain BLOCKED. No unrelated file was modified.

## 6. Workstream E — documentation and independent audit

- Updated `analysis/141-phase4-target-evidence-matrix.md` (Workstream B + Task 161 additions).
- Created `analysis/161-task161-completion-report.md` (this report).
- Created `analysis/162-task161-independent-audit-report.md`.
- No normative specification was changed in this task: Workstream A's contract conflict is reported, not silently resolved, and no owner decision was invented.

## 7. Host verification

- `go test ./internal/api ./internal/engine ./internal/ubus ./internal/config -count=1`: pass (no code change).
- `gofmt -l` on touched Go files: none (no Go change).
- `git diff --check`: pass.

## 8. Git

- Branch: `work`. Task 161 documentation changes were committed as
  `61d451e6db64b666a4ee02e5ccbefafcda44d7e5` and pushed to `origin/work`.
  The commit contains documentation only; no code change.
- `main` unchanged (`4652df690ad83a3323c0f4e9ad917ddf88a85d6f`). No merge,
  rebase, force-push or branch deletion performed.
- Protected untracked files `.wsl_tmp_config` and
  `task77-documentation-corrections.patch` preserved.

## 9. Conclusion

Task 161 partially closed the Task 160 audit findings: C-12 is corrected to PASS for its exact verified scope, and the Workstream A contract conflict, the Workstream C/D router-test gaps and the Workstream D restoration re-verification gap are reported as blockers with exact reasons. Phase 4 remains BLOCKED, not accepted, not merged into `main`.

**Final recommendation: PARTIALLY COMPLETE / BLOCKED.**
