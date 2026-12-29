# Task 227 — Fail-closed Test Build resource diagnostics and removal report (2026-12-29)

## 1. Task outcome and status

- Task 226 remained historically complete on `work` but its independent audit confirmed one **Major** defect: fail-open diagnostics. Task 226's historical verdict is preserved in `analysis/235` and in this report; it is not rewritten as if the defect never existed.
- Task 227 implements the correction: explicit PRESENT / ABSENT / UNKNOWN diagnostics for every owned Test Build kernel/firewall resource, corrected installer/remover callers, deterministic command-stub lifecycle tests, and documentation/Roadmap updates.
- Task 227 is ready for owner review only. **Task 226 acceptance, Task 227 acceptance and Phase 6 acceptance are not claimed**; owner acceptance remains separate.
- No router operation, router service operation, UCI/firewall/routing/DNS/conntrack change, target test, network traffic, APK/IPK build or publication, or merge into `main` was performed.
- No Go source, build input, Xray/Core/Transaction Manager code, or official package lifecycle hook was changed.

## 2. Root cause and corrected diagnostic contract

### 2.1 Root cause

- `tools/lib/common.sh` `policy_residuals()` treated a failed `nft list table inet vpnmanager` command as "table absent", and failed `ip -4 rule show` / `ip -4 route show table 1000` commands as empty output. A failed or incomplete diagnostic therefore produced the same empty residual list as conclusive absence.
- `tools/test-remove.sh` used `if fw4_admission_loaded; then ...` which collapsed status `1` (absent) and status `2` (inspection failed / UNKNOWN) into the same "not present" branch.
- Command error output was discarded with `2>/dev/null`; exit status through pipelines/command substitution was not preserved as a distinct state; `nft list table` cannot by itself distinguish "table missing" from "inspection failed" because both return a generic error.
- The same class existed for `/etc/rc.d` link inspection: a failed `find`/`readlink` could collapse to an empty link list.

### 2.2 Corrected contract

All owned-resource inspections now use one explicit tri-state contract in `tools/lib/common.sh`:

- `0` — **PRESENT**: inspection succeeded and the owned resource was found.
- `1` — **ABSENT**: inspection succeeded and conclusively established that the owned resource is absent.
- `2` — **UNKNOWN**: inspection failed, a required tool is missing, or output could not be reliably classified.

Resource checks:

- `nft_table_state` — runs `nft list tables`, captures exit status and output, validates every non-empty line against `^table [a-z0-9]+ [A-Za-z0-9_.-]+$`, and classifies exact `table inet vpnmanager`. Non-zero status or malformed output is UNKNOWN; successful complete listing without the exact table is ABSENT; exact table line is PRESENT.
- `ip_rule_table_state` — runs `ip -4 rule show`, validates each non-empty line has the priority prefix, classifies lines containing the owned `lookup 1000` rule. Command failure or malformed lines are UNKNOWN.
- `ip_route_table_state` — runs `ip -4 route show table 1000`, validates route line prefixes, treats non-empty valid route output as PRESENT, successful empty output as ABSENT, command failure/malformed output as UNKNOWN.
- `fw4_admission_loaded` — returns PRESENT/ABSENT/UNKNOWN. It runs `nft list chain inet fw4 input`, requires a successful exit and validates the `table inet fw4 { ... chain input { ... } }` structure before accepting absence; the exact `comment "vpnmanager:tproxy-input"` marks PRESENT. Missing `nft`, non-zero exit, empty/malformed/wrong-structure output is UNKNOWN.
- `verify_no_policy_residuals` — compound check over the three dynamic resources: UNKNOWN from any sub-check propagates as UNKNOWN, PRESENT is still reported alongside UNKNOWN, and ABSENT is returned only when every required query succeeded and established absence.
- `rc_autostart_links` / `require_no_rc_autostart` — failed `find`/`readlink` or symlinked `/etc/rc.d` now refuses instead of behaving as an empty link list.

Command stderr is captured together with stdout for status/format validation and is not printed; only resource names and state are reported, so diagnostics cannot leak sensitive values. No fixed sleeps, polling loops, second firewall/routing owner, or new abstractions were introduced.

## 3. Changed files and why

- `tools/lib/common.sh` — replaced text residual detection with tri-state helpers (`nft_table_state`, `ip_rule_table_state`, `ip_route_table_state`, `fw4_admission_loaded`), compound fail-closed `verify_no_policy_residuals`, command-status/output validation, test-root command-stub support (`VPNM_TEST_POLICY_BIN`, `STUB_*`) and fail-closed `/etc/rc.d` inspection.
- `tools/test-install.sh` — explicit handling of `verify_no_policy_residuals` status and new preflight check of the owned fw4 admission rule: PRESENT and UNKNOWN refuse with exit `8` before any manifest/payload/cron change.
- `tools/test-remove.sh` — explicit handling of `verify_no_policy_residuals`: non-zero refuses before cleanup; post-reload admission check uses `case` for PRESENT/ABSENT/UNKNOWN. UNKNOWN sets recoverable `partial-remove` where cleanup already started, keeps the manifest, does not report success, and permits retry.
- `tools/test-lifecycle.sh` — added deterministic `nft`/`ip` command stubs and scenario 18 covering complete installer/remover behavior for present, absent, failed, malformed, missing-command, reload success+inspection failure, reload failure, retry, false-success, manifest retention, ownership preservation and clean idempotent removal.
- Documentation: `analysis/14` §21 correction note, `analysis/235` preserved Task 226 verdict with audit addendum, `analysis/52` §17/§18 tri-state clarification, `analysis/17` Task 227 traceability, `analysis/23` scenarios 386–391, `ROADMAP.md`, `analysis/00-README.md`, this report.

## 4. Installer and remover behavior by state

| Result | `tools/test-install.sh` | `tools/test-remove.sh` |
|---|---|---|
| PRESENT | Refuses (exit 8) before changes, including dynamic policy resources or an already-loaded owned fw4 admission rule; no adoption or deletion. | Refuses dynamic residual before deletion (exit 8), or after include removal/reload refuses completion if owned admission rule remains; manifest/recovery info retained. |
| ABSENT | Proceeds only when every required query succeeded and established absence; clean/foreign-only listings proceed. | Proceeds to ownership-aware cleanup only after all required ABSENT results. |
| UNKNOWN | Refuses (exit 8) before any change; reports the resource that could not be inspected; no manifest/payload created. | Refuses with non-zero result and no success report; pre-deletion UNKNOWN leaves manifest `installed` and payload/data intact; post-reload UNKNOWN records `partial-remove` and retains valid manifest; retry after diagnostics recover completes safely. |

Ownership rules remain: only exact owned names/queries are classified; foreign nft tables, foreign ip rules, unrelated crontab lines, foreign/APK-owned files, and unowned `/etc/rc.d` symlinks are never adopted or deleted.

## 5. Manifest and retry behavior after partial failure

- UNKNOWN before any cleanup: manifest remains valid with status `installed`, payload and user data remain, ownership information intact; retry with restored diagnostics succeeds.
- UNKNOWN after include removal/reload (or reload failure): manifest changes to `partial-remove`, remains valid with payload/created-dir ownership entries, and retry with `--all` completes cleanup after diagnostics recover. Cleanup steps that depend on the unknown admission state (final verification and manifest removal) are not performed.
- Clean removal remains successful and repeated clean removal is idempotent.

## 6. Fault-injection scenarios and actual results

All scenario 18 tests use command stubs in the isolated `VPNM_TEST_ROOT`; they exercise the real `tools/test-install.sh` and `tools/test-remove.sh` scripts, not the helper in isolation. Results are in the lifecycle run: `RESULT pass=919 fail=0 blocked=0`.

Mapping to the required cases:

1. nft table present (`STUB_NFT_TABLES=present`) — removal refused exit 8, state kept, retry after absent success.
2. nft table absent (`STUB_NFT_TABLES=absent`) — installer and remover proceed.
3. nft table command failure (`fail`) — UNKNOWN refusal exit 8, manifest/payload/data kept, retry success.
4. admission rule present (`STUB_FW4_ADMISSION=present`) — installer refusal; remover `partial-remove` refusal, retry success.
5. admission rule absent — proceed.
6. admission chain command failure (`fail`) — UNKNOWN refusal, no false success, retry success.
7. ip rule present (`STUB_IP_RULE=present`) — refusal exit 8, state kept, retry success.
8. ip rule absent (foreign local/main rules in output only) — proceed.
9. ip rule command failure (`fail`) — UNKNOWN refusal, state kept, retry success.
10. route table present (`STUB_IP_ROUTE=present`) — refusal exit 8, state kept, retry success.
11. route table absent — proceed.
12. route query failure (`fail`) — UNKNOWN refusal, state kept, retry success.
13. required diagnostic command missing (`policy-bin-no-nft`, `policy-bin-no-ip`) — UNKNOWN refusal on install and removal, retry success.
14. malformed output for nft tables, ip rule, route and fw4 admission chain — UNKNOWN refusal, state kept, retry success.
15. firewall reload succeeds but subsequent admission inspection fails — UNKNOWN refusal, valid manifest retained, retry success.
16. firewall reload fails (`VPNM_TEST_FW4_RELOAD_FAIL=1` and scenario 17) — refusal, manifest retained, retry success.
17. retry after previous UNKNOWN — every scenario above completes after diagnostics restored.
18. manifest and ownership information remain after UNKNOWN — valid manifest checks, status checks, payload/data preservation assertions, recovery retry.
19. foreign `/etc/rc.d` symlink preserved — existing scenario 15 still passes; scenario 18 also verifies foreign resources in successful listings do not trigger owned-resource refusal or deletion.
20. clean fully verified removal successful and idempotent — scenario 18.1 and 18.9 repeated clean removal pass.

For every UNKNOWN/refusal scenario the test asserts non-zero exit `8`, absence of the script's success messages, preserved manifest/data, no foreign deletion, and successful retry.

## 7. Verification commands, results and logs

Environment: Windows Freebuff workspace with uncommitted edits committed/pushed to `work` and verified in WSL2 Ubuntu 24.04 isolated `VPNM_TEST_ROOT`. Logs are in the WSL2 home directory (`/home/user/t227-*.log`), not committed.

| Command | Result |
|---|---|
| `sh -n tools/lib/common.sh tools/test-install.sh tools/test-remove.sh tools/test-lifecycle.sh` | exit 0 (also in WSL2) |
| `git diff --check` | exit 0 before each commit |
| `sh tools/test-lifecycle.sh` (WSL2, log `~/t227-lifecycle4.log`) | exit 0; **PASS 919 / FAIL 0 / BLOCKED 0**; includes all prior scenarios and new scenario 18 |
| `XRAY_BIN=<pinned> sh tools/test-build-guard.sh` (WSL2, log `~/t227-build-guard.log`) | exit 0; **PASS 84 / FAIL 0 / BLOCKED 0** |
| `sh tools/test-harness.sh` (WSL2, log `~/t227-harness.log`) | exit 0; **PASS 28 / FAIL 0 / BLOCKED 1** (target-only `/proc` check requires the router; same expected block as Task 226) |
| `sh tools/test-logrotate.sh` (WSL2, log `~/t227-logrotate.log`) | exit 0; **PASS 46 / FAIL 0 / BLOCKED 0** |
| `sh tools/test-package-prerm.sh` (WSL2, log `~/t227-prerm.log`) | exit 0; **PASS 70 / FAIL 0** |

What these tests prove: the complete host/isolated lifecycle behavior of the installer/remover under present, absent, failed, malformed, missing-command, reload and retry conditions, with the existing ownership/autostart/package-lifecycle assertions intact. What they do not prove: AX3000T/OpenWrt 25.12.6 real `nft`/`ip`/fw4 output formats and behavior, or any real router state change.

Task 226 Go/race/ARM64/non-APK build evidence is reused because this task changed no Go source, build input, manifest payload list or package hook; `git diff` confirms only `tools/` shell scripts and documentation changed.

## 8. Regression checks and limitations

- D-58 ownership checks are strengthened, not weakened; D-59 non-APK Test Build separation and D-60 disabled autostart behavior are unchanged; official APK hooks and `packaging/vpnmanager/Makefile` untouched.
- Existing lifecycle scenarios 1–17 still pass unchanged in the full run.
- Remaining limitation: output-format validation is deliberately conservative. If the target OpenWrt `nft list tables`, `nft list chain inet fw4 input`, `ip rule` or `ip route` format differs from the validated pattern, the tooling fails closed (UNKNOWN refusal) rather than proceeding; this needs separately authorized target validation.
- No new Critical or Major defect was found in the corrected tooling workflow; Task 225 `op-4` remains an unrelated open target-observability item and was not investigated.

## 9. Documentation and Roadmap changes

- `analysis/14` §21 — Task 227 correction note (D-58 diagnostic clarification; D-57–D-60 preserved).
- `analysis/235` — Task 226 history preserved; audit finding and correction recorded in §6a.
- `analysis/52` §17/§18 — tri-state contract and installer/remover behavior clarified.
- `analysis/17` — Task 227 traceability table.
- `analysis/23` — scenarios 386–391.
- `ROADMAP.md` — Task 227 status and evidence reference; Task 226 and Task 225 historical entries retained.
- `analysis/00-README.md` — current task status updated.
- `analysis/236-task227-fail-closed-diagnostics-report.md` — this report.

## 10. Scope deviations and findings

- No scope deviation. No router, target, APK/IPK, Go, Xray/Core/Transaction, or package-hook change.
- Findings after correction: Critical 0; Major 0 in the corrected tooling workflow; Minor/Informational: conservative output validation may refuse on an unexpected target format (safe fail-closed direction), and target behavior remains unverified.

## 11. Explicit statement

No router install/remove/update, router service operation, router reboot, UCI/firewall/routing/DNS/conntrack change, VPN activation/interception, target network traffic or hardware test, APK/IPK build/publication, or merge into `main` was performed by Task 227.

## 12. Git state

- Starting `work` SHA: `ab5e847b6c8277a661b9b9b2c360c99156c6ebcc` (Task 226).
- Task 227 implementation commits on `work`: `d01b51e702d44835bab615ac7f323294f07bbfb3` (fail-closed diagnostics + scenario 18), `54e28f7ad1a92e646f194bff38f1940fa608694a` (stub dispatch/environment fix), `45430bab43a72a2f117dfaed3d39391d57c1736c` (reload-failure injection preservation and failure diagnostics).
- Documentation/report commit follows these; the final local/remote `work` SHA is verified after push and reported in the owner-facing summary.
- `main` remains unchanged at `4ce3471c5468049f7b92ef388629e0520783b4af`; no merge into `main`.
- Working tree is clean after the documentation/report commit; branch remains the existing `work`; no branch created, reset, rebased, amended, force-pushed or deleted.

## 13. Unverified scenarios and residual risks

- AX3000T/OpenWrt 25.12.6 real `nft`, `ip`, `ip rule`, route-table and fw4 chain output formats; real `fw4 reload` behavior; real nftables/fw4/ip-rule/route cleanup remain **NOT TESTED** and require separate owner authorization with all Task 202 incident and Samsung SM-A500F-only network-traffic restrictions.
- Task 226 I-1/I-2/I-3 target validation and Task 225 `op-4` remain outside this task and unverified.
- Task 227 and Phase 6 acceptance remain separate owner decisions and are not claimed.

## 14. Task 228 corrective addendum (2026-12-29; Task 227 history preserved)

The independent Task 227 audit confirmed three Major defects in the delivered tooling: M-01 removal without a manifest could clean the crontab and report a clean state without inspecting dynamic resources; M-02 the already-installed/same-build install path could change the crontab and report success before the new diagnostics; and M-03 malformed or truncated nft/ip/fw4 output could still be classified as ABSENT. This report is preserved as historical: Task 227 is not accepted and its findings are not rewritten. Task 228 corrects these defects in `tools/lib/common.sh`, `tools/test-install.sh`, `tools/test-remove.sh` and `tools/test-lifecycle.sh` and records evidence in `analysis/237-task228-complete-fail-closed-diagnostics-report.md`. D-58/D-59/D-60 are unchanged; Phase 6 remains NOT ACCEPTED; no router operation, target test or APK build was performed.
