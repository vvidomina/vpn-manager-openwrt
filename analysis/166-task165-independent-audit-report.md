# Task 165 — Independent Audit Report

**Date:** 19.12.2026. **Branch:** `work`. **Audited base HEAD:** `f226d4bd084eb91374ca9aa73db03cf3630ba87e`. **`main`:** `4652df690ad83a3323c0f4e9ad917ddf88a85d6f` (unchanged).

**Audit recommendation: BLOCKED — Phase 4 is not ready for owner acceptance.**

## 1. Audit scope and method

This audit was performed as a separate review pass after the completion report
and target verification. It checked the actual repository diff, the affected
normative documents, `analysis/141`, `analysis/23`, `ROADMAP.md`, the completion
report, target evidence records, host test results and router restoration state.
It did not rely on the completion statement alone.

Reviewed:

- D-06 Option 1 wording in `analysis/10`, `11`, `12`, `14` and `ROADMAP.md`,
  compared with `internal/api/config.go`.
- Task 165 updates to `analysis/141` and `analysis/23`.
- Target evidence for fail-closed traffic, Observatory faults, current-build
  LuCI, package lifecycle, C-13/C-14 and W-03.
- Host checks: Go focused tests, package prerm hook test in WSL2, LuCI artifact
  check, `git diff --check`.
- Router/WSL restoration records and cleanup results.

## 2. Findings

### Major

| ID | Finding | Evidence / impact | Status |
|---|---|---|---|
| M-165-01 | Exact product-generated `direct_on_failure=false` client traffic cannot be tested in Phase 4. | Applied product config has `inbounds: []`, loopback API only (`127.0.0.1:18085`) and no interception policy/listener. Generating client traffic requires modifying the config, which is forbidden as proof; Task 157 used a modified harness copy. T-03/C-05/T-05 stay PARTIAL. | Open technical blocker — owner decision on test seam or Phase 6 boundary needed |
| M-165-02 | C-11 unsafe package removal does not stop file removal on target. | Target `apk del vpnmanager` printed the hook's exit-1 refusal for orphan Xray, held lock, invalid PID, live PID and symlinked PID, but `apk-tools 3.0.5` purge path (`src/database.c` lines 3222–3230) ignores `pre-deinstall` return, runs `post-deinstall`, removes package files and returns 0. Data preserved, no orphan killed. Host tests pass because they simulate the hook, not apk's purge behaviour. | Open platform blocker — fix/upgrade apk-tools or owner decision; no safe product-side workaround found |
| M-165-03 | Mandatory verification gaps remain. | C-14 scenario 154 (3600 s stable reset) NOT TESTED; current-build LuCI during Observatory fault branches not browser-checked; W-03 target criteria (empty/non-matching selector bypass, sequential mode, large-subscription concurrency/cycle boundary, open-connection fallback behaviour) not completed; full sysupgrade restore/reboot and previous-product-release upgrade NOT TESTED. No numeric resource threshold is approved. | Open — cannot mark Phase 4 complete |

### Minor

| ID | Finding | Status |
|---|---|---|
| m-165-01 | `/etc/init.d/vpnmanager start` printed `cannot prepare runtime directories` but returned rc 0 when `/tmp/vpnmanager` was a symlink. No `vpnmand` or Xray started and no false RUNNING state appeared; recovery was clean. | Documented; no evidence invalidation |
| m-165-02 | Local Windows Git Bash run of `tools/test-package-prerm.sh` fails because `flock` is unavailable there; WSL2 Ubuntu run passed 70/70. | Environment limitation documented |
| m-165-03 | Only a synthetic `0.2.0-r1` test probe was available for upgrade mechanics; it is not a previous product release. | Limitation recorded in matrix/Roadmap |
| m-165-04 | D-06 `config.apply`/`config.discard` remain unsupported in Phase 4. | Approved Option 1 scope; OUT OF PHASE, not a defect |

No Critical findings were found. No product code defect was fixed in this task
because no code change was needed for the D-06 boundary and the two Major
product-side issues found are platform/phase-boundary blockers.

## 3. Traceability and consistency check

- D-06 is consistently described as Phase 6 work in the decision register,
  architecture, component contract, API contract and Roadmap; no document claims
  Stop/Start is a substitute for D-06; `config.apply`/`discard` are marked
  unsupported/OUT OF PHASE.
- `analysis/141` row statuses match the underlying evidence: C-04/C-05/T-05/
  T-03/T-07/T-08/T-14/W-03 are not overstated; C-11 is explicitly **FAIL on
  target**; C-13 is PASS only for the verified scope; C-14 is PARTIAL.
- W-03 status keeps the missing criteria explicit and introduces no numeric
  CPU/RAM/cycle threshold.
- Documentation claim "no code changes" matches `git diff --stat`: only Markdown
  files changed.

## 4. Security, stability and restoration check

- No secrets, credentials, shadow content or test keys are included in the
  reports or diff.
- Router tests used reversible faults and verified backups; no reboot, WAN
  change or external package install occurred.
- Final state verified: package absent; no `vpnmand`/Xray/test listeners; nft
  only `inet fw4` with 157 lines; `/etc/vpnmanager` five hashes match baseline;
  `/etc/config` five hashes and crontab hash match baseline; `/etc/shadow`
  restored and byte-identical to backup with mode 0600; WAN ping and DNS lookup
  OK; router temp test directory and WSL fixture removed; `/tmp/vpm160-backup`
  and `/tmp/vpmtools` preserved.
- `git diff --check` passes; no reset, clean, rebase, merge or branch deletion
  was performed.

## 5. Host verification reviewed

- WSL2 Go 1.27.4 focused tests PASS: `internal/xray`, `internal/api`,
  `internal/engine`, `internal/ubus`.
- WSL2 `tools/test-package-prerm.sh`: PASS=70 FAIL=0.
- `node tools/luci/check-artifacts.js`: PASS.
- No build artifact was changed or rebuilt; no claim is made for an unrun full
  suite or full cross-build.

## 6. Conclusion

Phase 4 must remain **BLOCKED**. The owner decision is required at least for
M-165-01 (approved fail-closed test path or explicit phase boundary) and
M-165-02 (platform `apk-tools` defect or accepted platform limitation), and the
remaining mandatory checks M-165-03 must be completed or separately decided.
`main` remains unchanged and no merge is authorized.
