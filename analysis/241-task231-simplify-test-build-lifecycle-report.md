# Task 231 — Simplify Test Build lifecycle scripts report (2026-12-30)

## 1. Git state and scope

- Initial `work` state: clean at `a5a0bce` (`origin/work` was 5 commits ahead; only `AGENTS.md` changed).
- Fast-forward synchronization: `work` and `origin/work` matched at `94dc20d16aa172370f3f629217e9b8431e51be6d` before implementation.
- `AGENTS.md` was reread in full after synchronization; it was not changed.
- Implemented only on existing `work`; `main` and `origin/main` remain at `4ce3471c5468049f7b92ef388629e0520783b4af`. No branch was created.
- Task 230, Task 230-R1 and Phase 6 remain **NOT ACCEPTED**. No independent audit, hardware verification or owner acceptance is claimed.

## 2. Files changed and purpose

| File | Purpose |
|---|---|
| `tools/lib/common.sh` | Removed mountinfo parser/guard, nested JSON schema validator, PID-file/proc state matrix and several test-only hooks; simplified policy query, process/lock and owner helpers. |
| `tools/test-remove.sh` | Removed mount guards; added shared `DATA_ROOTS`, confirmation and admission-verification helpers; preserved ordinary/full removal semantics and manifest-last ordering. |
| `tools/test-lifecycle.sh` | Replaced the large audit-history harness with a compact realistic lifecycle suite using command stubs. |
| `analysis/71-lifecycle-scripts-spec.md` | Added Task 231 simplification note. |
| `ROADMAP.md` | Added Task 231 status with pending router validation and not-accepted status. |
| `analysis/241-task231-simplify-test-build-lifecycle-report.md` | This report. |

`tools/test-install.sh` was not changed. No Go source, package source, package hook, APK recipe or production VPN Manager component was changed.

## 3. Complexity removed and rationale

- **Mount subsystem removed.** `mountinfo_path`, `tree_mount_state`, `mount_tree_guard` and `VPNM_TEST_MOUNTINFO` fixtures were removed. Task 231 directs against a generic filesystem safety subsystem and custom mountinfo parsers. Cleanup remains limited to fixed managed roots and retains symlink non-following, unexpected-object-type refusal, path allowlist checks, root-owner checks and APK-ownership checks.
- **JSON schema validation removed.** `json_type_pass` (labeled multi-path `jsonfilter -t` pass with per-field type counts), `json_shape_is` and the large per-resource field matrices were removed. Each policy check now runs one native `jsonfilter -e` equality query with tri-state `0` PRESENT, `1` ABSENT, `2` UNKNOWN. Failed commands, malformed JSON, missing tools and parser failures remain UNKNOWN and fail closed. Valid foreign entries and unrelated extra fields remain accepted.
- **Process/lock matrix simplified.** The `pidof` check for `vpnmand`/Xray and the `flock` lock check remain. The PID-file diagnostics check, `/proc` state hooks and fault-injection variables were removed; tests use command stubs instead.
- **Test-only hooks removed.** Removed `VPNM_TEST_MOUNTINFO`, `VPNM_TEST_CRON_REMOVE_FAIL`, `VPNM_TEST_FW4_RELOAD_FAIL`, `VPNM_TEST_POLICY_RESIDUAL/UNKNOWN`, `VPNM_TEST_STOP_HOOK`, and process/lock/proc/PID hooks. Remaining test-only hooks are confined to `is_test_root`: isolated root/helper/source paths, APK ownership mocks, root-uid mock and deterministic policy command stubs.
- **Removal duplication reduced.** `DATA_ROOTS`, `confirm_delete_data` and `admission_absent` consolidate repeated root lists, confirmation input and firewall-admission verification. Missing/unusable-manifest `--all` still removes the manifest directory last and preserves it for retry.
- **Test harness reduced.** Removed tests for mount fixtures, real bind mounts, permission-shim sequences, ownership-tool shim sequences, stop-hook races and exhaustive malformed-JSON field permutations. Retained realistic lifecycle coverage for install, autostart refusal, reinstall, ordinary and full removal, user-data preservation, foreign files/cron, allowlist, APK/symlink/owner refusals, policy PRESENT/UNKNOWN refusal and retry, missing/unusable-manifest cleanup, cron-failure manifest retention/retry, and process/lock refusal.

## 4. Before/after sizes

| File | Before (lines) | After (lines) |
|---|---:|---:|
| `tools/test-install.sh` | 370 | 370 |
| `tools/test-remove.sh` | 545 | 500 |
| `tools/lib/common.sh` | 1093 | 693 |
| `tools/test-lifecycle.sh` | 1868 | 566 |
| **Total** | **3876** | **2129** |

Total reduction: 1747 lines (about 45%). The lifecycle harness alone is reduced by about 70%.

## 5. Preserved behavior

- Installation installs only the allowlisted Test Build payload, writes the manifest and one owned logrotate cron line, and does not create or enable `/etc/rc.d` autostart.
- Same-build reinstall is idempotent and preserves user data.
- Ordinary removal requires a valid manifest, removes owned payload/resources, preserves `/etc/vpnmanager` data, logs and unrelated resources, and keeps changed payload with `partial-remove`.
- Full removal requires `--all` and explicit confirmation (`--confirm-delete-data` or the interactive phrase); it removes all managed roots and data, including subscriptions and server configurations.
- Unrelated files and unrelated crontab lines are preserved.
- Cleanup failure does not report success; manifest and recovery information remain for retry.
- Policy inspection remains tri-state with UNKNOWN failing closed.

## 6. Verification

Environment: WSL2 Ubuntu 24.04, repository `/home/user/work/vpn-manager-openwrt`, isolated `VPNM_TEST_ROOT`, command stubs for `nft`/`ip`/`pidof`/`flock`, native `jsonfilter` from the host verification toolchain.

| Check | Command | Result |
|---|---|---|
| Shell syntax | `sh -n tools/test-install.sh && sh -n tools/test-remove.sh && sh -n tools/lib/common.sh && sh -n tools/test-lifecycle.sh` | exit 0 |
| Whitespace/conflict | `git diff --check` | exit 0 |
| Lifecycle suite | `sh tools/test-lifecycle.sh` | **RESULT pass=287 fail=0 blocked=0** (`/tmp/t231-lifecycle2.log`) |

Verified scenarios in the lifecycle suite:

1. Fresh Test Build installation succeeds; autostart link is absent and unowned `/etc/rc.d` links are refused for install and removal.
2. Same-build reinstall is idempotent and preserves user data.
3. Ordinary removal removes Test Build files and preserved user settings, subscriptions, servers and logs.
4. Full removal requires confirmation and removes all VPN Manager user data and managed roots.
5. Unrelated files and unrelated cron entries remain untouched.
6. Cleanup failure (cron cleanup failure on an unusable manifest) returns failure without a false success report, retains the manifest, then completes on retry with the manifest removed last.
7. Policy PRESENT, malformed/parser failure and missing-tool cases refuse install/removal; foreign valid resources with extra fields are accepted.
8. Process/lock refusals occur before mutation.

Limitations and unverified behavior:

- Host tests do not prove AX3000T/OpenWrt 25.12.6 compatibility.
- Removing the mountinfo guard means a mount point inside a managed root is not separately detected by the lifecycle scripts; this was an explicit Task 231 simplification.
- Removing nested JSON schema validation means valid JSON with an unexpected document shape may be classified ABSENT rather than UNKNOWN; malformed JSON and parser/command failures remain UNKNOWN.
- The PID-file contents are no longer inspected; live process detection relies on `pidof` for `vpnmand`/Xray and on the kernel lock check.
- Real target `nft -j`, `ip -j`, `jsonfilter`, `fw4 reload`, `pidof`, `flock`, removal and installation remain **NOT TESTED**.
- Router-side L1/L2/L3 validation remains **PENDING**; separate owner authorization is required.
- No full firmware or ARM64 build was run because no Go, product, package or integration code changed.

## 7. Commit, push and non-actions

- Implementation commits on `work`: `d4c655471de0d15fd4433977f529f49d680a42be` and `2bc906560f72e2d9e5fc6259a822743bba326011`; documentation/report commit follows on `work`.
- All commits were pushed to `origin/work` by normal fast-forward push; final local and remote SHA are verified in the owner-facing summary.
- No router install/remove/update, service operation, reboot, UCI/firewall/routing/DNS/conntrack change, VPN activation, test traffic, APK/IPK build, branch creation, reset/rebase/amend/force-push or merge to `main` occurred.
- `AGENTS.md` was not changed.
- Task 231 acceptance, independent audit, hardware verification and Phase 6 acceptance are not claimed.
