# Task 230-R1 — Cleanup mount-point safety, nested JSON validation and manifest-last order report (2026-12-30)

## 1. Task outcome and status

- Task 230-R1 fixes the three independent-audit findings in the Task 230 Test Build lifecycle tools:
  - M-230-01: recursive cleanup could descend across mount points or separate filesystems;
  - M-230-02: malformed nested JSON objects could be classified ABSENT instead of UNKNOWN;
  - M-230-03: the unusable manifest could be removed before all cleanup steps succeeded.
- Implemented on the existing `work` branch only. No branch was created; `main` was not changed.
- Task 230, Task 229 and Phase 6 remain **NOT ACCEPTED**. Historical Task 227–230 reports are unchanged.
- No router operation, target test, target traffic, APK/IPK build, UCI/firewall/routing/DNS change or merge to `main` was performed.
- The simplified Task 230 architecture is preserved: no custom text parser, no handwritten JSON parser, no generic mount/JSON schema framework, no new dependency, daemon or owner. `cmd/vpmtestctl` remains the sole manifest parser.
- D-58/D-59/D-60 and official APK lifecycle are unchanged; the mount guard strengthens D-58 cleanup safety.

## 2. Changed files and rationale

| File | Change |
|---|---|
| `tools/lib/common.sh` | Added `mountinfo_path`, `tree_mount_state`, `remove_tree` mount guard, and `json_type_pass` native `jsonfilter -t` type validator; applied nested structure/type validation to `nft_table_state`, `fw4_admission_loaded`, `ip_rule_table_state` and `ip_route_table_state`; added a test-only `VPNM_TEST_CRON_REMOVE_FAIL` failure injection in `remove_logrotate_cron` (only under `is_test_root`). |
| `tools/test-remove.sh` | Added `mount_tree_guard`; applied mount checks in managed-root scanning, manifest/staging directory preflight, and before manifest removal; reordered missing/unusable-manifest cleanup so the manifest directory is removed last after crontab cleanup and final residual checks. |
| `tools/test-lifecycle.sh` | Added mountinfo fixtures and tests for root/nested/bind/manifest-directory mount points, unavailable and malformed mount tables, a real bind-mount check under `unshare -Ur -m`, malformed nested JSON fixtures for all four policy resource types, and injected cron failure manifest-retention/retry coverage; forwarded test-only mount/cron hooks in lifecycle runners. |
| `analysis/14-stage2-decisions.md` | Added Task 230-R1 correction note covering mount checks, JSON validation and manifest order. |
| `analysis/17-requirements-matrix.md` | Added Task 230-R1 traceability rows for M-230-01, M-230-02, M-230-03 and preservation evidence. |
| `analysis/23-test-plan.md` | Added scenarios 413–419 for mount guards, real bind mount, nested JSON, valid foreign JSON and manifest-last cron retry. |
| `analysis/52-runtime-integration-plan.md` | Added Task 230-R1 clarification for §18 lifecycle. |
| `analysis/71-lifecycle-scripts-spec.md` | Added Task 230-R1 mount, JSON and manifest-order note. |
| `analysis/00-README.md` | Updated current task status to Task 230-R1, preserving Task 230/Phase 6 not-accepted status. |
| `ROADMAP.md` | Added Task 230-R1 status with pending independent review, pending router L1/L2/L3 validation and not-accepted status. |
| `analysis/240-task230-r1-cleanup-safety-and-json-classification-report.md` | This report. |

No Go source, package source, package hook, APK recipe or target artifact was changed.

## 3. Mount-point protection (M-230-01)

- `tree_mount_state PATH` reads `/proc/self/mountinfo` (or `VPNM_TEST_MOUNTINFO` only in an isolated test root) and returns:
  - `0` — no mount point at or below `PATH`;
  - `1` — a mount point equals `PATH` or is below `PATH/`;
  - `2` — cannot inspect (unreadable/missing file, malformed mountinfo line, invalid path).
- The check does not rely on device numbers or `find -xdev`. Bind mounts are separate mountinfo entries and are therefore detected as mounts at their mount point regardless of device number.
- Every mountinfo line is validated in `awk`: numeric fields 1/2, `major:minor` field 3, absolute mount root and mount point fields 4/5, field count, and a `-` separator present before the filesystem type. An invalid line makes the whole inspection UNKNOWN rather than silently ignored.
- Mount point field 5 is decoded with POSIX `printf %b` (handles mountinfo octal escapes such as `\040` spaces and `\134` backslashes). `PATH=/` is treated as containing a mount point (refuse).
- `remove_tree` runs `tree_mount_state` before any `find`/deletion; a mount or inspection failure returns 8 with a specific diagnostic and performs no mutation.
- `tools/test-remove.sh` `mount_tree_guard` fails 4 for a mount or inspection failure; it is used before managed-root scanning, in the main preflight for manifest/staging cleanup directories, and immediately before manifest removal in both valid-manifest and missing-manifest `--all`/ordinary paths.
- Detection failure and mount detection both refuse **before** mutation: data, payload, manifest, crontab and staged directories are preserved.

## 4. JSON classification (M-230-02)

- Classification remains tri-state: `0` PRESENT, `1` ABSENT, `2` UNKNOWN; UNKNOWN fails closed everywhere and is never collapsed into ABSENT.
- `json_type_pass` runs one native `jsonfilter -t` pass over labeled paths and validates the reported value types with one `awk` pass. It rejects malformed/truncated JSON, parser or tool failure, non-zero unexpected `jsonfilter` status, unknown labels and wrong types. `jsonfilter` rc 0 and 1 are accepted (no match means count 0); all other rc values return UNKNOWN.
- Validation covers only structure required to classify the owned resource:
  - **nftables table** (`nft -j list tables`): root object, `.nftables` array, every element object, every table object; required `family` and `name` strings and `handle` integer with counts equal to the table count.
  - **fw4 admission** (`nft -j list chain inet fw4 input`): root object, `.nftables` array, every element object; every chain object with string `family`/`table`/`name` and integer `handle`; every rule object with string `family`/`table`/`chain`, integer `handle`, array `expr` whose elements are objects; optional rule `comment` must be string with count not greater than the rule count.
  - **IPv4 rule** (`ip -j -4 rule show`): root array, every element object; required integer `priority` and string `src` with counts equal to the element count; optional `table` must be string or integer with count not greater than the element count.
  - **IPv4 route** (`ip -j -4 route show table all`): root array, every element object; required string `dst` with count equal to the element count; optional `table` must be string or integer with count not greater than the element count.
- Valid foreign entries and unrelated extra fields are accepted. Exact ownership matching is unchanged (`inet vpnmanager` table, exact rule-level comment `vpnmanager:tproxy-input`, table `1000` string or numeric).
- Malformed relevant objects, non-object array entries, missing required fields, wrong required-field types, malformed/truncated JSON, command failure, parser failure and missing tools (`nft`, `ip`, `jsonfilter`) classify UNKNOWN. Tests cover each resource type on install/removal/idempotent-install refusal paths and valid foreign/extra-field PRESENT/ABSENT paths.

## 5. Manifest ordering and retry (M-230-03)

For missing/unusable-manifest `--all --confirm-delete-data`, `remove_all_without_valid_manifest` now performs:

1. preflight ownership/path/process/APK/crontab/safety checks and mount guards;
2. managed root and allowlisted payload cleanup;
3. owned firewall include removal, native `fw4 reload`, and exact admission-rule absence verification;
4. orphan and policy residual checks;
5. exact owned cron cleanup (`remove_logrotate_cron`);
6. final residual and managed-root absence checks;
7. removal of the unusable manifest directory **last**, then sync and final root-absence confirmation.

If an owned cron cleanup failure is injected (`VPNM_TEST_CRON_REMOVE_FAIL=1`, test-only), removal returns 8, leaves the unusable manifest and its content intact, leaves the crontab unchanged (including the owned line), and does not remove unrelated cron entries. A clean retry removes the exact owned cron line, preserves unrelated cron entries, removes the manifest last and completes cleanup. The valid-manifest `--all` path also keeps its existing manifest-last behavior with the mount guard before manifest removal.

## 6. Tests and actual results

Test host: WSL2 Ubuntu 24.04, isolated verification checkout `/home/user/verify-task230-r1`, deterministic `nft`/`ip` command stubs, WSL2 `/proc/self/mountinfo`, and host-built `jsonfilter` from OpenWrt `jsonpath`. Raw logs are outside the repository.

| Check | Command | Result | Log |
|---|---|---|---|
| Shell syntax | `sh -n tools/lib/common.sh tools/test-remove.sh tools/test-lifecycle.sh` | exit 0 | terminal |
| Whitespace/conflict check | `git diff --check` | exit 0 | terminal |
| Full lifecycle | `sh tools/test-lifecycle.sh` | **RESULT pass=2194 fail=0 blocked=0** | `/home/user/t230-r1-lifecycle.log` |
| Logrotate/shared cron suite | `sh tools/test-logrotate.sh` | PASS=46 FAIL=0 BLOCKED=0 | `/home/user/r1-test-logrotate.log` |
| Harness suite | `sh tools/test-harness.sh` | PASS=28 FAIL=0 BLOCKED=1 (expected target-only `/proc` check) | `/home/user/r1-test-harness.log` |
| Package prerm suite | `sh tools/test-package-prerm.sh` | PASS=70 FAIL=0 | `/home/user/r1-test-package-prerm.log` |
| Build OUT guard | `sh tools/test-build-guard.sh` | PASS=78 FAIL=0 BLOCKED=1 (expected pinned-Xray positive control; `XRAY_BIN` was not set in this run) | `/home/user/r1-test-build-guard.log` |

Focused coverage added/confirmed in `tools/test-lifecycle.sh`:

- mount point at the managed root itself, nested descendant, bind-mount entry in mountinfo, mount table absent/unreadable, malformed mount table lines, mount point in the manifest directory, missing-manifest root mount point, and preserved data/payload/manifest/crontab on every refusal;
- real bind mount inside an unprivileged user+mount namespace (`unshare -Ur -m`; WSL2 support confirmed): `remove_tree` refused and preserved ordinary root files and bind-source content (0 BLOCKED in the final lifecycle run);
- malformed nested JSON for nft tables (bad entry, wrong field type, missing field, non-object), fw4 chains/rules/expr/comment (wrong types, bad object, non-object array entries), IPv4 rules (bad entry/table/priority, non-object) and IPv4 routes (bad entry/dst, non-object); malformed/truncated JSON and parser/tool failures;
- valid foreign entries and unrelated extra fields accepted;
- cron cleanup failure returns 8 with manifest retention and unchanged crontab, then retry succeeds and removes manifest last while preserving unrelated cron;
- prior ordinary removal, `--all`, dry-run, confirmation, tri-state, APK/foreign safety, partial recovery, idempotency and process/PID/lock tests remain passing.

## 7. Limitations, risks and pending validation

- Target-side verification on AX3000T/OpenWrt 25.12.6 of real `/proc/self/mountinfo` format, `nft -j`/`ip -j` output, `jsonfilter` behavior, `fw4 reload`, `pidof`/`flock`/`/proc`, and actual install/removal remains **NOT TESTED**. Host tests do not prove target compatibility.
- Mountinfo format is assumed to be Linux `/proc/self/mountinfo` with fields 4/5 absolute paths and a `-` separator. A target kernel that emits an unexpected format would fail closed as UNKNOWN until verified.
- The mount guard checks mount points at or below the cleanup root; it does not attempt filesystem-wide device enumeration. Bind mounts are covered by their mountinfo entry, which is the required mechanism.
- JSON validation checks only the nested types/fields needed for classification; unrelated foreign fields and valid entries are intentionally not validated. If the target emits a different required-field type or shape for an owned resource, classification becomes UNKNOWN until verified/supported (fail closed).
- Missing-manifest payload cleanup still relies on the documented limited ownership assumption from Task 230 (fixed allowlist + safe parents + regular file + root owner + non-APK); it is not proof of historical file provenance.
- Router-side L1/L2/L3 validation work remains **PENDING**; Task 230-R1 does not complete it and does not accept Phase 6.
- Target validation requires separate owner authorization and the applicable device/network preflight rules.

## 8. Git and explicit non-actions

- Base `work` SHA: `ab2e39d4f4c17c5acb55fecfc6b19739adda5a85` (`origin/work` matched base before this task).
- Task 230-R1 final commit on `work` is reported in the owner-facing summary after verification; report commit is the Task 230-R1 documentation commit on `work`. `main` remains at `4ce3471c5468049f7b92ef388629e0520783b4af` and was not changed.
- No router install/remove/update, service operation, reboot, UCI/firewall/routing/DNS/conntrack change, VPN activation/interception, target traffic, APK/IPK build or publication, branch creation, reset/rebase/amend/force-push or merge to `main` was performed.
- Task 230-R1, Task 230, Task 229 and Phase 6 acceptance are not claimed.
