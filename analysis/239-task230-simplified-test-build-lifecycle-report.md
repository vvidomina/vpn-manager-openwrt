# Task 230 — Simplify Test Build install/remove lifecycle report (2026-12-30)

## 1. Task outcome and status

- Task 230 restores the small Test Build lifecycle purpose: remove an old Test Build predictably, install a new one without leftovers, preserve user data during ordinary removal, delete all VPN Manager data with `--all --confirm-delete-data`, never delete foreign/shared resources, and refuse when ownership or state is ambiguous.
- Implemented on existing `work` only. No branch was created; `main` was not changed.
- Task 229 remains not accepted; Task 226, Task 227, Task 228 and Phase 6 remain **NOT ACCEPTED**. Historical reports are unchanged.
- No router operation, target test, target traffic, APK/IPK build, UCI/firewall/routing/DNS change or merge to `main` was performed.
- D-58, D-59 and D-60 are unchanged in meaning. The Test Build still never enables autostart, starts the service, or becomes a release APK; official APK lifecycle is unchanged.

## 2. Architecture replacement (Task 230)

- `tools/lib/common.sh` no longer contains custom nft/ip text grammars or the handwritten Awk JSON parser.
- Policy inspection uses native machine-readable output and the target-present OpenWrt `jsonfilter` utility:
  - `nft -j list tables` with a query for the exact `inet vpnmanager` table;
  - `nft -j list chain inet fw4 input` with a query for the exact rule-level comment `vpnmanager:tproxy-input`;
  - `ip -j -4 rule show` with a query for table `1000` (string or numeric table value);
  - `ip -j -4 route show table all` with a query for table `1000` (string or numeric table value).
- Only the fields required for the presence/absence check are queried. Valid foreign entries and unrelated extra fields are accepted. A failed command, malformed JSON, wrong document shape, missing tool or parser failure returns UNKNOWN (2), never ABSENT.
- Tri-state remains `0` PRESENT, `1` ABSENT, `2` UNKNOWN; UNKNOWN fails closed everywhere.
- `cmd/vpmtestctl` remains the sole manifest parser/serializer; no second manifest parser was added.
- No new dependency, daemon, supervisor, watchdog, timer or package manager was added. `jsonfilter` is the verified target-present `/usr/bin/jsonfilter`; no `jshn` or new package is required.
- Process/PID/lock inspection is implemented once in `process_safety_check`, with `process_state_check` (all: vpnmand + Xray) and `orphan_state_check` (pre-stop verified service: Xray only) as small wrappers sharing `/proc`, `pidof`, `flock`, lock-file and PID-file checks.
- Test-only hooks remain confined to `is_test_root` and `VPNM_TEST_*`.

### Verification of native JSON behavior

- OpenWrt `jsonfilter` is built from `project/jsonpath` (`package/utils/jsonfilter/Makefile` in `openwrt/openwrt`). The host verification built `jsonpath` from the OpenWrt source and exercised the exact fixed expressions and exit codes used by `common.sh`:
  - valid matching query returns 0; no match returns 1; malformed JSON returns 126;
  - `-t` type checks distinguish root object/array and `@.nftables` array;
  - `nft -j` fixtures were shaped from OpenWrt nftables 1.1.6 JSON output; `ip -j` fixtures were shaped from iproute2 JSON output (`table` printed as a string, numeric form also accepted).
- Host JSON test evidence is isolated host/WSL2 evidence only. AX3000T/OpenWrt 25.12.6 real command output remains **NOT TESTED**.

## 3. Removal semantics

### Ordinary removal (`tools/test-remove.sh`)

- Still requires a valid manifest (`manifest_validate`); absent, invalid or unsafe manifest path refuses (6).
- Still removes only eligible Test Build payload with matching SHA (changed payload is preserved and reported; manifest becomes `partial-remove` and remains).
- Preserves `/etc/vpnmanager/` data, logs and runtime data; removes only the exact owned cron line; reloads native firewall and verifies the owned admission rule is absent.
- Refuses on APK ownership, unowned rc.d link, symlink in a payload path/parent, unsafe crontab, live/ambiguous processes/PID/lock, residual policy or reload/verification failure.
- Partial failure keeps the manifest and recovery state.

### Full cleanup (`--all --confirm-delete-data`)

- With a valid manifest: behavior is preserved, plus `--all` root scanning now rejects unexpected object types (fifo/socket/device) and checks APK ownership before any deletion. Manifest directory is removed last.
- With a missing or unusable (invalid) manifest: uses only the six approved managed roots and the 17-path fixed Test Build payload allowlist:
  - roots: `/etc/vpnmanager`, `/etc/vpnmanager-test`, `/tmp/vpnmanager-test`, `/var/log/vpnmanager`, `/tmp/vpnmanager`, `/var/run/vpn-manager`;
  - for each allowlisted payload path: safe absolute path, safe non-symlink parents, regular non-symlink file, owner uid 0, and not APK-owned; otherwise refuse (4);
  - roots must be real non-symlink directories owned by uid 0; nested entries must be regular files, directories or symlinks (unlinked, never followed); any unexpected object type refuses (4);
  - APK-owned or unknown-ownership objects inside roots refuse (4) before deletion;
  - process/PID/lock check (exit 5), dynamic policy residuals (exit 8), APK package check, unowned rc.d links and crontab safety checks run before mutation;
  - no service is stopped without a verified manifest; a running or ambiguous service refuses;
  - read-only dry-run performs the same checks and plans without mutation; confirmed non-dry-run requires `--confirm-delete-data` or the exact interactive phrase (7 otherwise);
  - owned firewall include removal uses native `fw4 reload` and verifies the exact admission rule is absent; an unusable manifest is retained until final success and retry after reload failure succeeds;
  - only the exact owned cron line is removed; unrelated crontab lines are preserved byte-for-byte;
  - repeated clean `--all` is an idempotent no-op (0).
- Limited ownership assumption for missing-manifest payload cleanup: allowlist path + regular file + safe non-symlink parents + uid 0 owner + non-APK check is treated as eligible cleanup ownership. This is **not** proof of historical file provenance and is documented as such. Parent directories created by an earlier installer are not removed without a manifest's `created_dirs`, because arbitrary parent deletion is not safe without that record.

## 4. Historical findings replaced or retained

Task 229 report and earlier reports are preserved unchanged. Task 230 records:

- M-03.1 (fw4 parser accepted malformed chain content): the custom schema parser is eliminated by architectural replacement; `nft -j` output is filtered by native `jsonfilter`, and malformed/unknown output fails closed.
- M-03.2 (ip rule/route typed grammars accepted invalid values): the custom text grammars are eliminated; `ip -j` output is filtered by native `jsonfilter`, and malformed/wrong-shape/unknown output fails closed. Foreign entries with unrelated fields are not rejected.
- M-04 (no-manifest removal skipped process/PID/lock checks): retained and strengthened through the single `process_safety_check` path used by the missing-manifest `--all` branch; refusal preserves PID/lock files, does not stop/kill/adopt, and performs no mutation.
- Obsolete text-grammar and handwritten JSON parser fixtures were removed from `tools/test-lifecycle.sh` and replaced with focused JSON fixtures for present, absent, foreign-with-extra-fields, malformed, wrong-shape, missing-tool and missing-jsonfilter cases.

## 5. Complexity comparison

| File | Before Task 230 | After Task 230 | Change |
|---|---:|---:|---|
| `tools/lib/common.sh` | 1677 lines | 911 lines | -766 lines; custom nft/ip text grammars and handwritten JSON parser removed; small `jsonfilter` helpers and single process safety check added |
| `tools/test-remove.sh` | 344 lines | 515 lines | +171 lines; missing/unusable-manifest `--all` fixed roots/allowlist support, root scanning and retention/reload checks added |
| `tools/test-lifecycle.sh` | 1488 lines | 1654 lines | +166 lines; parser-specific fixtures replaced with focused JSON and missing-manifest scenarios |
| `tools/test-install.sh` | 370 lines | 370 lines | unchanged CLI and install flow; uses simplified shared helpers |

`common.sh` is the main complexity reduction target and was reduced by about 46%. The remover grew because it now implements the requested missing/unusable-manifest `--all` cleanup using fixed roots and the allowlist instead of only refusing; no generic framework or resource manager was introduced.

## 6. Tests and actual results

Test host: WSL2 Ubuntu 24.04, isolated verification checkout, deterministic command stubs for `nft`/`ip`, and a host-built `jsonfilter` from the OpenWrt `jsonpath` source. Raw logs are outside the repository.

| Check | Command | Result | Log |
|---|---|---|---|
| Shell syntax (Windows and WSL2) | `sh -n tools/lib/common.sh tools/test-install.sh tools/test-remove.sh tools/test-lifecycle.sh` | exit 0 | terminal |
| Whitespace/conflict check | `git diff --check` | exit 0 | terminal |
| Full lifecycle | `sh tools/test-lifecycle.sh` | **PASS 1762 / FAIL 0 / BLOCKED 0** | `/home/user/t230-lifecycle.log` |
| Logrotate/shared cron suite | `sh tools/test-logrotate.sh` | PASS=46 FAIL=0 BLOCKED=0 | `/home/user/t230-logrotate.log` |
| Harness suite | `sh tools/test-harness.sh` | PASS=28 FAIL=0 BLOCKED=1 (expected target-only `/proc` check) | `/home/user/t230-harness.log` |
| Package prerm suite | `sh tools/test-package-prerm.sh` | PASS=70 FAIL=0 | `/home/user/t230-prerm.log` |
| Build OUT guard | `XRAY_BIN=... sh tools/test-build-guard.sh` | PASS=84 FAIL=0 BLOCKED=0 | `/home/user/t230-build-guard.log` |

Coverage added/updated in `tools/test-lifecycle.sh`:

- native JSON inspection for nft table, fw4 admission rule, IPv4 rule and IPv4 route: present, absent, foreign entries with extra fields, numeric table value, malformed JSON, wrong root/nftables shape, command failure, missing `nft`/`ip`, missing `jsonfilter`;
- marker text in unrelated log strings/chain comments is not a match; exact rule-level comment is PRESENT;
- missing-manifest `--all` policy/admission refusals with unchanged crontab/cron preservation; dry-run immutability;
- missing-manifest ordinary removal refusal (6); missing-manifest `--all` confirmation refusal (7); invalid/unusable manifest handling;
- missing-manifest cleanup of all six managed roots and allowlisted payload with foreign sibling/outside files preserved, exact cron removal and unrelated-cron preservation, repeated idempotent cleanup;
- APK-owned payload/root entry and unknown ownership refusals; payload owner uid/unreadable owner refusals; symlink payload/root/parent refusals; unexpected fifo type refusal;
- owned include removal with native reload and admission verification; reload failure retains an unusable manifest and retry completes;
- already-installed/same-build diagnostic refusals before crontab/manifest/payload change and repair retry;
- all prior process/PID/lock fault states before no-manifest mutation, preserving files and never stopping/killing.

What was not verified: real AX3000T/OpenWrt 25.12.6 `nft -j`, `ip -j`, `jsonfilter`, `fw4 reload`, `pidof`/`flock`/`/proc` behavior and target removal/install; no target test was authorized or performed. Host tests do not prove target compatibility.

## 7. Remaining risks and target-only validation

- Target-side verification of actual JSON output versions and `jsonfilter` expressions on AX3000T OpenWrt 25.12.6 is still required. If a target output cannot be parsed or classified, the helpers fail closed as UNKNOWN until verified/supported.
- Missing-manifest payload cleanup relies on the documented limited ownership assumption (allowlist + regular file + safe parents + root owner + non-APK). It is not provenance proof.
- Parent directories created by an old test build may remain empty after missing-manifest `--all` cleanup; this is intentional because without a manifest's `created_dirs` record they are not safe arbitrary deletion targets.
- A stale owned fw4 admission rule with no include can only be retried when no other managed roots/payload remain; otherwise data is preserved and removal refuses first.
- Router-side L1/L2/L3 validation work remains **PENDING**; Task 230 host verification does not complete it and does not accept Phase 6.
- Target validation remains separate and requires owner authorization plus the Samsung SM-A500F-only network-traffic preflight rules where applicable.

## 8. Git and explicit non-actions

- Base `work` SHA: `82d5bbdad70d19f7b1daf6061509aab43b7f0d37`.
- Task 230 final commit on `work` is reported in the owner-facing summary after verification; `main` remains at `4ce3471c5468049f7b92ef388629e0520783b4af` and was not changed.
- No router install/remove/update, service operation, reboot, UCI/firewall/routing/DNS/conntrack change, VPN activation/interception, target traffic, APK/IPK build or publication, branch creation, reset/rebase/amend/force-push or merge to `main` was performed.
- Task 230 acceptance and Phase 6 acceptance are not claimed.
