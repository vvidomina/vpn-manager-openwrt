# Task No. 168 — Independent Audit Report

**Date:** 20.12.2026. **Branch:** `work`. **Audited base HEAD:** `5196b05e38bc685cc3ab564d2bc69ec3768e02d4`. **`main` / `origin/main`:** `4652df690ad83a3323c0f4e9ad917ddf88a85d6f` (unchanged).

**Audit verdict: no Critical or Major defect in the Task 168 documentation/evidence changes; Task 152 wording is corrected without rewriting history; C-01, C-02, C-07, C-08 and C-10 are evidence-backed PASS within their recorded scopes; target restoration is verified; Phase 4 readiness is correctly reported BLOCKED on T-08/T-14 only.**

## 1. Audit scope and method

This audit is a separate review pass over the Task 168 working-tree diff relative to `5196b05`, the new reports `analysis/171`/`analysis/172`, and the affected cross-references. It did not rely on the completion report alone.

Reviewed:

- `AGENTS.md`, `analysis/00-README.md` and the current `analysis/141` rows C-01/C-02/C-07/C-08/C-10, Task 152 paragraph and Task 168 additions.
- `ROADMAP.md` top Phase 4 summary, Task 152 status change, Task 168 Phase 4/maintenance status changes.
- `analysis/171-task168-completion-report.md` against the observed target command output and host test output.
- `analysis/152-task152-strategy-observatory-fallback-target-report.md` (historical, unchanged) for consistency with the Task 152 clarification.
- `analysis/167-task165-f1-completion-report.md` for the separate exact product-generated `direct_on_failure=false` test reference.
- Git state, diff scope, protected untracked files and `git diff --check`.

## 2. Findings

### Critical

None.

### Major

None.

### Minor

None open. During review, two wording/evidence precision points were corrected before completion: the C-08 snapshot count was corrected from an erroneous 80 to the observed 24 (8+8+8 across S1–S3), and the parent-process check wording was limited to S1 where it was actually recorded. The C-01/C-02 reports explicitly record the empty 0-byte `xray.lock` runtime path (unlocked, no PID/orphan) and the package-upgrade ordering limitation, so no evidence is overstated.

## 3. Criterion evidence checks

| Check | Result | Evidence |
|---|---|---|
| Task 152 historical wording accurate and complete | **PASS** | `analysis/141` Task 152 paragraph and Task 168 additions, `ROADMAP.md`, `analysis/00-README.md` distinguish disposable harness copies, test-only modified `fallbackTag`, unimplemented `vpnmanager.config` at Task 152, no product-generated `direct_on_failure=false` verification, and separate Task 160/Task 165-F1 exact-config test; `analysis/152` unchanged |
| Task 152 historical results preserved | **PASS** | T-01–T-04 PARTIAL, T-05 FAIL and `OBS-152-01` remain as historical Task 152 results; later Task 154/157/160/165-F1 superseding evidence is separately labeled |
| C-01 normative expected result and scenario covered | **PASS** | Production APK install, restored WAN/DNS, enable/disable through API, two service restarts under procd, `pidof xray`, status, logs, runtime/lock and saved config hash; target result PASS with exact limitations |
| C-02 normative expected result and scenario covered | **PASS** | Service-restart path (permitted alternative to package upgrade) with disabled intent and saved config; no brief Xray start; Profile Manager/preflight evidence via startup/object registration, profiles API before enable, validated profile configuration before Xray start; running owned Xray PID 18273 reported by process state never `DISABLED_BY_USER`; package-upgrade/reboot limits stated |
| C-07 real API and LuCI evidence | **PASS** | API `VM_ERR_FORBIDDEN` for Default/Restricted removal and Restricted edit with unchanged `profiles.json`; Default edit/revert accepted; temporary profile create/edit/delete accepted; real LuCI HTTP 200 row/buttons and edit/create/delete verified; synthetic-session `uci/get` errors recorded as test-session artifact |
| C-08 bounded concurrency/lifecycle plus host race | **PASS** | S1–S4 results and 24 poll snapshots consistent; `VM_ERR_BUSY` for overlapping calls; one `vpnmand`, no duplicate Xray; recovery and `Configuration OK`; host `go test -race -count=1 ./internal/core ./internal/xray ./internal/api` clean at `e5db718`; target race-instrumentation limitation stated |
| C-10 target artifact vs host/SDK evidence distinguished | **PASS** | Installed `/usr/bin/xray` exact 0755 30,015,648 B `1d2987a9…` arm64; package `A:aarch64_cortex-a53`, `D:libc logrotate !xray-core`, no `vpmtestctl`; `logrotate-3.22.0-r1` resolves; external `xray-core` co-install refusal explicitly recorded as not attempted on target; Task 115 SDK conflict check kept host/SDK |
| No host-only evidence promoted to target PASS | **PASS** | Target rows rely on AX3000T observations; host race test and Task 115 SDK conflict test are explicitly separated; Task 152 harness vs product distinction preserved |
| No production code/package/SDK/dependency change | **PASS** | Git diff is documentation only; no changes under `*.go`, `cmd/`, `internal/`, `luci/`, `tools/`, build files; installed APK SHA matches existing production artifact |
| No unsafe operation performed | **PASS** | No reboot, firmware/sysupgrade, package-manager upgrade, backup restore, destructive package removal or boot-config change; clean stopped-state removal of Task 168's installed package used for restoration |
| Target restoration verified | **PASS** | All `/etc/vpnmanager`, `/etc/config` and crontab hashes match baseline; package/binaries/LuCI/cron/logrotate files absent; no vpnmand/Xray/vpmtestctl/test listeners; nft `inet fw4` 157 lines; WAN ping and DNS OK; protected `/tmp/vpm160-backup`, `/tmp/vpmtools`, `/var/log/vpnmanager` preserved; temporary sessions destroyed and temp dirs removed |
| Evidence matrix, Roadmap, README agree | **PASS** | All three carry the same Task 152 correction, C-01/C-02/C-07/C-08/C-10 PASS statuses, T-08/T-14 PARTIAL and Phase 4 BLOCKED on T-08/T-14 only. The stale C-09 BLOCKED row was reconciled to the already-recorded Task 146/156/164 PASS with limitations (no new test; W-15 flash/RAM measurement open), removing the prior matrix/readiness inconsistency. |
| Completed tests not needlessly repeated | **PASS** | Task 157/160/165-F1 and earlier host/SDK evidence reused; only focused target checks and one focused host race confirmation added |
| `git diff --check` and scope | **PASS** | Passes; only Markdown files changed; protected untracked `.wsl_tmp_config` and `task77-documentation-corrections.patch` remain preserved |
| Git rules respected | **PASS** | Branch `work`; base HEAD `5196b05`; `main`/`origin/main` `4652df…` unchanged; no reset, clean, rebase, force-push, branch deletion or merge |

## 4. Residual notes

- T-08 and T-14 remain PARTIAL under their normative expected results even though C-11's historical FAIL is covered by the Task 167 owner-accepted external `apk-tools 3.0.5` platform limitation. The Task 168 text correctly does not turn them PASS and reports Phase 4 BLOCKED on those two rows only.
- C-02 covers the normative service-restart path; package-upgrade ordering was prohibited and remains Phase 8/T-08 scope. No reboot persistence is claimed.
- C-10 covers the installed production APK payload and metadata on target; actual external `xray-core` co-installation refusal on target was not attempted and is not claimed.
- C-01 observes an empty 0-byte `xray.lock` runtime path while `vpnmand` runs, but no lock is held (`flock -n` succeeds) and no PID/orphan is created; this is recorded rather than hidden.
- W-03 numeric resource threshold and D-06 staged apply/Transaction Manager remain OUT OF PHASE/open as previously recorded; Task 168 does not alter them.

## 5. Conclusion

The Task 168 changes are consistent and complete for the requested scope. C-01, C-02, C-07, C-08 and C-10 have evidence-backed target PASS statuses within their stated limits; the Task 152 historical wording is accurately corrected without rewriting results; the target was restored and verified. Phase 4 readiness is correctly reported **BLOCKED — not READY FOR OWNER ACCEPTANCE** because T-08 and T-14 remain PARTIAL; no Phase 4 acceptance or merge into `main` is authorized. No Critical or Major audit defect was found.
