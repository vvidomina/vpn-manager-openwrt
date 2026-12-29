# Task 228 — Complete fail-closed Test Build diagnostics report (2026-12-29)

## 1. Task outcome and status

- Task 228 corrects the three Major Task 227 audit findings in Test Build install/remove tooling.
- Implemented on `work`: missing-manifest removal preflight, already-installed install preflight, complete output validation for nft/ip/fw4 diagnostics, and extended lifecycle fault-injection tests.
- Task 227 is not accepted. Task 226 is not accepted. Phase 6 remains **NOT ACCEPTED**. Task 227 history and its audit findings are preserved in `analysis/236`; nothing is relabelled.
- No router operation, target test, target traffic, APK/IPK build or publication, or merge into `main` was performed.
- No Go source, Xray/Core/Transaction/Policy Manager product code, package hook, or package Makefile was changed. D-58, D-59 and D-60 are unchanged.

## 2. Confirmed root causes

### M-01 — Removal without a manifest bypassed diagnostics

- Call path: `tools/test-remove.sh` missing-manifest branch → `[ "$ALL" -eq 1 ] && all_roots_absent` → `remove_logrotate_cron` → clean-state message → `exit 0`.
- Confirmed: the branch checked only the manifest and managed directories. It did not inspect `inet vpnmanager`, the owned IPv4 policy rule, route table 1000, the fw4 admission rule, or the owned firewall include. A stale owned crontab line could also be removed before any diagnostic ran.

### M-02 — Idempotent installation bypassed diagnostics

- Call path: `tools/test-install.sh` manifest `installed` branch with matching build ID, build hash and payload hashes → `ensure_logrotate_cron` → "already installed" message → `exit 0`.
- Confirmed: this branch returned before `require_no_apk_package`, `require_no_rc_autostart`, dynamic policy checks and fw4 admission checks. It could modify the crontab and report success while owned runtime resources were present or unknown.

### M-03 — Malformed or incomplete diagnostic output could be read as ABSENT

- `ip_rule_table_state` accepted any non-empty line with a numeric priority prefix; a malformed or truncated line outside table 1000 could pass.
- `fw4_admission_loaded` checked only the first line, presence of a `chain input {` marker and that the last line was `}`; truncated blocks, wrong nesting and extra closing braces could pass.
- `ip_route_table_state` accepted a line by its first token only; a valid-looking prefix followed by malformed fields could pass.
- `nft_table_state` used a broad family/name pattern and did not validate the exact supported family set.
- Additional platform defect found during exact-version review: `ip -4 route show table 1000` cannot prove absence on the supported iproute2 6.18.0. The kernel route dump reports a missing FIB table as an error (`Error: ipv4: FIB table does not exist.` / `Dump terminated`) and `iproute.c` returns failure. Under the fail-closed contract that result is UNKNOWN, so a clean system without table 1000 could never reach ABSENT. The helper now validates `ip -4 route show table all` (successful exit 0) and detects an explicit `table 1000` entry only after the complete dump is validated.

## 3. Final diagnostic contract (PRESENT / ABSENT / UNKNOWN)

`tools/lib/common.sh` keeps the Task 227 tri-state contract:

- `0` — **PRESENT**: inspection succeeded, complete output validated, owned resource found.
- `1` — **ABSENT**: inspection succeeded, complete output validated, owned resource conclusively absent.
- `2` — **UNKNOWN**: command failure, missing tool, malformed/truncated/unsupported output, or unclassifiable content. Callers fail closed.

Per helper:

- `nft_table_state` — `nft list tables`; every non-empty line must match `^table (ip|ip6|inet|arp|bridge|netdev) [A-Za-z0-9_.-]+$`; exact `table inet vpnmanager` is PRESENT; a complete valid listing without it is ABSENT.
- `ip_rule_table_state` — `ip -4 rule show`; every non-empty line must be a complete rule in the iproute2 6.18.0 emitted field order (`priority:`, optional `not`, mandatory `from <addr>`, optional selectors in order, a valid action/`lookup`, optional trailing protocol/dscp/flowlabel). Every line is validated before any `lookup 1000` match is accepted. Malformed or truncated rules, including rules outside table 1000, make the result UNKNOWN.
- `ip_route_table_state` — `ip -4 route show table all`; every non-empty line must be a complete route (`default` or IPv4 CIDR destination, optional route type, known field/value pairs and flags, optional leading `nexthop` continuation). A `table 1000` pair is classified PRESENT only after the whole output validates. A valid dump without table 1000 is ABSENT; foreign routes are ignored.
- `fw4_admission_loaded` — `nft list chain inet fw4 input`; the complete output must be one `table inet fw4 { ... }` block containing one complete `chain input { ... }` block, with balanced nested braces outside quoted strings and no trailing data. Only then is the exact `comment "vpnmanager:tproxy-input"` classified PRESENT; a complete valid chain without it is ABSENT.
- `verify_no_policy_residuals` — aggregate check: any UNKNOWN returns 2 (PRESENT is still reported), PRESENT returns 1, ABSENT returns 0 only when all required queries succeeded.
- `rc_autostart_links` / `require_no_rc_autostart` — unchanged fail-closed `find`/`readlink` handling.

Exact-version evidence (read-only inspection; temporary source copies outside the repository were removed):

- OpenWrt 25.12.6 SDK package metadata: firewall4 `2025.03.17~b6e5157527d361f99ad52eaa6da273cb0f2dfd59-r2`, nftables `1.1.6-r2`, iproute2 `6.18.0-r2`.
- nftables 1.1.6 `src/rule.c`: `do_list_tables` emits `table <family> <name>\n`; `do_list_chain`/`chain_print`/`table_print` emit the table and chain blocks with tab indentation and closing braces.
- iproute2 6.18.0 `ip/iprule.c` `print_rule`: field emission order and action names validated by the parser; `ip/iproute.c` missing-FIB-table failure and `ip -4 route show table all` output form.
- Project identical-format checks: host isolated network-namespace samples for nftables/iproute2 and `analysis/205` firewall4 source audit.

## 4. Integrated correction and call paths

- `tools/lib/common.sh`
  - Replaced the three parser loops with complete Awk validators.
  - Added `require_no_policy_resources_for_install` (installer contract: dynamic resources and fw4 admission must be conclusively absent; otherwise exit 8).
  - Added `require_clean_no_manifest_removal_state` (read-only no-manifest contract: dynamic resources, fw4 admission and owned firewall include must be conclusively absent; otherwise exit 8).
  - Switched route inspection to validated `ip -4 route show table all`.
- `tools/test-install.sh`
  - Calls `require_no_policy_resources_for_install` in the `installed`/same-build branch before `ensure_logrotate_cron`, the success note or `exit 0`.
  - Normal install path uses the same helper, keeping the previous refusal behavior and messages.
- `tools/test-remove.sh`
  - Missing-manifest `--all`/all-roots-absent branch now runs `require_no_apk_package`, `require_no_rc_autostart`, then `require_clean_no_manifest_removal_state` before any crontab change or clean-state report.
  - `--dry-run` in that branch performs the checks, reports dry-run and does not mutate the crontab.
  - Only the independently marked owned logrotate crontab line is removed after diagnostics pass.
  - Normal removal state machine is unchanged: pre-deletion refusal keeps `installed`; post-reload UNKNOWN/failure keeps `partial-remove` and retryability with `--all`.
- `tools/test-lifecycle.sh`
  - Extended the existing scenario 18 command stubs with truncated, unbalanced, overflow, bad-line and bad-field outputs and valid complex foreign nft/ip/route output.
  - Added sections 19–21 exercising the real scripts for missing-manifest removal, idempotent installation and strict output validation.

## 5. Tests and actual results

Environment: WSL2 Ubuntu 24.04, existing repository checkout `/home/user/work/vpn-manager-openwrt`, isolated `VPNM_TEST_ROOT` and deterministic command stubs. Raw logs are in `/home/user/` and not committed.

| Command | Exit | Result | Log |
|---|---|---|---|
| `sh -n tools/lib/common.sh tools/test-install.sh tools/test-remove.sh tools/test-lifecycle.sh` | 0 | syntax OK (Windows and WSL2) | terminal; syntax check repeated in WSL2 |
| `sh tools/test-lifecycle.sh` (final test commit `4a8db7a`) | 0 | **PASS 1320 / FAIL 0 / BLOCKED 0** | `/home/user/t228-lifecycle2.log` |
| `sh tools/test-lifecycle.sh` (implementation commit `a836e49`) | non-zero | PASS 1318 / FAIL 4 / BLOCKED 0; two test-only issues fixed in `4a8db7a` | `/home/user/t228-lifecycle.log` |
| `XRAY_BIN=/home/user/task225-build/build/task225-2277128/root/usr/bin/xray sh tools/test-build-guard.sh` | 0 | PASS 84 / FAIL 0 / BLOCKED 0 | `/home/user/t228-build-guard.log` |
| `sh tools/test-harness.sh` | 0 | PASS 28 / FAIL 0 / BLOCKED 1 (expected target-only `/proc` block) | `/home/user/t228-harness.log` |
| `sh tools/test-logrotate.sh` | 0 | PASS 46 / FAIL 0 / BLOCKED 0 | `/home/user/t228-logrotate.log` |
| `sh tools/test-package-prerm.sh` | 0 | PASS 70 / FAIL 0 | `/home/user/t228-prerm.log` |
| `git diff --check` | 0 | clean | terminal |

The first lifecycle run exposed two test-fixture issues, not product-behavior gaps: dry-run ran while the include fixture still existed, and an fw4 post-reload refusal was checked with the pre-deletion helper. Both were fixed in `4a8db7a`; the full lifecycle rerun passed 1320/0/0. Supporting shell tests were run once on the same code files (`common.sh`, `test-install.sh`, `test-remove.sh` were unchanged by the test-only fix commit).

Scenario coverage added:

- **Section 19 (M-01)**: missing manifest + absent roots with PRESENT, failure, malformed, truncated, overflow and missing-tool cases for nft tables, fw4 admission, IPv4 rules and route table; owned include present; dry-run no-mutation; clean retry removes only the marked crontab line and preserves unrelated entries.
- **Section 20 (M-02)**: installed/same-build path with the rotation entry removed; PRESENT, failure, malformed, truncated, overflow, unbalanced and missing-tool cases for every helper; asserts exit 8, no "already installed" report, unchanged crontab/manifest/payload and `installed` status; retry passes and repairs the entry.
- **Section 21 (M-03)**: normal install/remove paths refuse truncated nft output, unbalanced fw4 chain, malformed foreign IPv4 rule, truncated route line and unknown route field; valid complex foreign resources (braced fw4 set rule, complex IPv4 rule, foreign routes) proceed without being classified as owned.
- Existing scenarios 1–18 remain present and passing, including ownership, symlink, APK mock, cron, autostart, reload, partial-remove and retry coverage.

What the tests prove: the isolated shell workflow behavior across all specified fault states and the new test coverage. What they do not prove: AX3000T/OpenWrt 25.12.6 real command output, real nftables/fw4/ip behavior or target compatibility.

## 6. Remaining limitations

- Target AX3000T/OpenWrt 25.12.6 real `nft`/`ip`/fw4 output and cleanup remain **NOT TESTED**; separate owner authorization and Samsung SM-A500F-only network-traffic preflight rules are required for any target test.
- Output validation is deliberately conservative for the supported platform. An unexpected target or foreign output form fails closed as UNKNOWN rather than proceeding.
- Route inspection now depends on `ip -4 route show table all`; if a target route line uses an unsupported route attribute, it fails closed.
- Task 225 `op-4` was not investigated. Task 226 I-1/I-2/I-3 target validation remains outside this task.
- Task 227 acceptance, Task 226 acceptance and Phase 6 acceptance are not claimed.

## 7. Documentation and Roadmap changes

- `analysis/14` §21 — Task 228 D-58 clarification note.
- `analysis/17` — Task 228 traceability table.
- `analysis/23` — scenarios 392–399.
- `analysis/52` §17/§18 — Task 228 clarification.
- `analysis/235` — Task 226 history preserved; no change required by Task 228.
- `analysis/236` — Task 227 history preserved with Task 228 corrective addendum.
- `analysis/00-README.md` and `ROADMAP.md` — Task 228 status and evidence reference; Task 227 status preserved, no acceptance claimed.
- `analysis/237-task228-complete-fail-closed-diagnostics-report.md` — this report.

## 8. Git state

- Base `work` SHA (Task 227 target): `58fea75809da39e6a3827c32c1fd78db0c0a5eec`.
- Task 228 commits on `work`: `a836e49c69ae486954f35fbd2f8a2db5b14956b4` (tooling and lifecycle tests), `4a8db7a20aaa7638b67c2d513bbc81851696f16c` (lifecycle test fixture fix).
- Documentation/report commit follows; final local and remote `work` SHA are verified and reported in the owner-facing summary.
- `main` remains unchanged at `4ce3471c5468049f7b92ef388629e0520783b4af`; no merge into `main`.
- Existing `work` branch only; no reset, rebase, amend, force-push or branch change.

## 9. Explicit statement

No router install/remove/update, router service operation, router reboot, UCI/firewall/routing/DNS/conntrack change, VPN activation or interception, target traffic, hardware test, APK/IPK build or publication, or merge into `main` was performed by Task 228.
