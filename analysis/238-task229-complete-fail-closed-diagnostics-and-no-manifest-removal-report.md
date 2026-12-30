# Task 229 — Complete fail-closed diagnostics and no-manifest process checks report (2026-12-30)

## 1. Task outcome and status

- Task 229 corrects the three remaining independent Task 228 audit Major findings: M-03.1 (fw4 parser accepted malformed chain content), M-03.2 (ip rule/route parsers accepted invalid typed field values) and M-04 (no-manifest removal skipped process/PID/lock checks).
- Implemented on `work`: complete machine-readable fw4 JSON/schema validation, typed ordered ip rule/route grammars, read-only no-manifest process/PID/lock preflight, and deterministic lifecycle fault-injection sections 22–24.
- Task 228 is not accepted; Task 227, Task 226 and Phase 6 remain **NOT ACCEPTED**. Historical reports are preserved; nothing is relabelled.
- No router operation, target test, target traffic, APK/IPK build or publication, or merge into `main` was performed.
- No Go source, Xray/Core/Transaction/Policy Manager product code, package hook or package Makefile was changed. D-58, D-59 and D-60 are unchanged.

## 2. Confirmed root causes

### M-03.1 — fw4 text parsing accepted malformed inner content

- Call path: `tools/lib/common.sh` `fw4_admission_loaded` used textual `nft list chain inet fw4 input` and checked only the outer table/chain braces, a `chain input {` marker and a closing `}`.
- Confirmed gap: balanced but semantically malformed inner/nested statements, duplicate keys, wrong object order, trailing data or an unrelated statement containing the marker text could not be reliably rejected under the Task 228 text checker.
- The supported platform guarantees machine-readable output: OpenWrt 25.12.6 `firewall4` depends on `nftables-json`, and nftables 1.1.6 provides `nft -j`.

### M-03.2 — ip rule/route parsers accepted invalid typed field values

- Call path: `ip_rule_table_state` and `ip_route_table_state` accepted arbitrary valid-looking tokens for fields after the destination/priority.
- Confirmed gap: invalid typed values (for example tos/mark ranges, malformed CIDR, out-of-range ports/protocols, invalid metrics/MTU, invalid addresses/prefixes/scopes/preferences, bad via/hoplimit/nexthop weight) and invalid field order or combinations could be accepted; malformed foreign lines outside table 1000 could still yield ABSENT.
- The route helper must still use `ip -4 route show table all` (not `route show table 1000`) because iproute2 6.18.0 reports a missing FIB table as a failed dump, which would otherwise remain UNKNOWN forever under the fail-closed contract.

### M-04 — no-manifest removal skipped process/PID/lock checks

- Call path: `tools/test-remove.sh` missing-manifest/all-roots-absent branch ran APK, rc.d, dynamic policy, fw4 admission and include checks, but not process, PID or lock inspection.
- Confirmed gap: a live `vpnmand` or unknown-owner `xray`, a malformed/live PID file, a held/uninspectable lock, missing `pidof`/`flock` or unavailable `/proc` did not block crontab cleanup or the clean-state report.
- Additional fail-open details fixed: `lock_is_free` previously checked `flock` only if a lock file existed, and `pidfile_state_check` checked `/proc` only if a PID file existed; both now fail closed when the inspection tool or `/proc` is unavailable regardless of file presence.

## 3. Final diagnostic and no-manifest contract

`tools/lib/common.sh` preserves the tri-state contract: `0` PRESENT, `1` ABSENT, `2` UNKNOWN. UNKNOWN always fails closed and is never collapsed to ABSENT.

### fw4 admission (`fw4_admission_loaded`)

- Runs `nft -j list chain inet fw4 input`; non-zero exit or missing command is UNKNOWN.
- A strict Awk JSON parser validates the complete document: no trailing data, no invalid escapes/numbers/quotes, no duplicate keys, and complete object/array nesting.
- Schema validation requires one top-level `nftables` array with `metainfo` first (exactly `version`, `release_name`, `json_schema_version: 1`), one complete `inet fw4 input` `chain` object second (filter/input, drop/accept policy, typed optional comment/dev), then zero or more complete `rule` objects with `family/table/chain/handle`, optional typed comment, and a non-empty `expr` array of single-key supported statements.
- Any malformed inner statement, nested value, unknown or unsupported statement, wrong order, duplicate key or trailing content is UNKNOWN.
- PRESENT only when a rule object has exact rule-level `"comment":"vpnmanager:tproxy-input"`. The same text in an unrelated log string or chain comment is ignored.

### IPv4 rule (`ip_rule_table_state`)

- Runs `ip -4 rule show`; every non-empty line must match the complete iproute2 6.18.0 `print_rule` field order: priority, optional `not`, mandatory `from` (`all`/`0`/IPv4/CIDR), optional `to`, tos, fwmark/mask, iif/`[detached]`, oif/`[detached]`, `lookup`/`l3mdev` table, uidrange, ipproto, sport, dport, tun_id, lookup/suppress fields, realms, action/map-to/goto/nop/blackhole/unreachable/prohibit, proto, dscp, flowlabel.
- Values are type/range checked (IPv4 octets and prefixes, hex mark/mask, ports/ranges/hex masks, protocol names or `ipproto-N`, uid ranges, DSCP/flowlabel, realms, table marks). Field order and combinations are enforced; trailing/duplicate/misordered fields are rejected.
- Only a fully validated line with `lookup 1000` is PRESENT. Any malformed line, even a foreign rule outside table 1000, makes the result UNKNOWN. A fully valid foreign/complex listing without table 1000 is ABSENT.

### IPv4 route (`ip_route_table_state`)

- Runs `ip -4 route show table all`; every non-empty line must match the complete iproute2 6.18.0 `print_route` order: optional route type, destination/default, optional `from`, `nhid`, `as to`, tos, via (IPv4 or `via inet/inet6 <addr>`), dev, table, proto, scope, src, priority metric, flags in fixed order, mark, realms, uid, ordered metrics (`mtu`, `window`, `rtt`, `rttvar`, `ssthresh`, `cwnd`, `advmss`, `reordering`, `hoplimit`, `initcwnd`, `features`, `rto_min`, `initrwnd`, `quickack`, `congctl`, `fastopen_no_cookie`, numeric `metric` and optional `lock`), iif, pref and `ttl-propogate`.
- Multipath `\tnexthop` lines validate `as to`, via, realms, dev, weight (1–256) and flags. Unsupported encap/cache forms fail closed as UNKNOWN.
- Typed values, ranges, combinations, fixed order and numeric overflow are checked. Only a fully validated listing with explicit `table 1000` is PRESENT; malformed foreign lines make it UNKNOWN; valid complex/foreign/multipath output is ABSENT.

### No-manifest removal process/PID/lock checks

`require_clean_no_manifest_removal_state` now calls `process_state_check` before policy/fw4/include checks and before any crontab change or clean-state report. All checks are read-only; nothing is stopped, killed, adopted or deleted.

- `proc_inspection_ok`: `/proc` (or test proc dir) must be present, a real readable/executable non-symlink directory; unavailable/ambiguous `/proc` fails closed.
- `process_lookup_present`: missing/failed/ambiguous `pidof` (or empty success) is UNKNOWN; a running process returns PRESENT. In test root the explicit PIDOF state models ok/present/missing/error.
- `lock_is_free`: missing `flock`, unknown state, symlink, directory/non-regular file, or held lock refuses even when no lock file exists; only a free regular lock or confirmed absence passes.
- `pidfile_state_check`: symlink/directory/non-regular PID path, unavailable `/proc`, empty/zero/leading-zero/non-numeric/overlong/out-of-range PID, or a PID whose `/proc/<pid>` exists all refuse. A syntactically valid stale PID naming a dead process does not block and is preserved, not adopted.
- `process_state_check`/`orphan_state_check`: a live `vpnmand` or unknown-owner `xray` (and active/orphan test hooks) refuses exit 5; the no-manifest path never calls service stop/kill.
- Test-only hooks are confined to `is_test_root`: `VPNM_TEST_PIDFILE_PATH`, `VPNM_TEST_LOCK_PATH`, `VPNM_TEST_PROC_DIR`, `VPNM_TEST_PROC_STATE`, `VPNM_TEST_PIDOF_STATE`, `VPNM_TEST_LOCK_TOOL_MISSING`, `VPNM_TEST_LOCK_UNKNOWN`, `VPNM_TEST_LOCK_HELD`, `VPNM_TEST_ACTIVE`, `VPNM_TEST_ORPHAN`.

Clean no-manifest `--all`: dry-run validates and changes nothing; confirmed clean run removes only the exact owned `# vpnmanager-logrotate` cron line, preserves every unrelated line byte-for-byte, and reports clean state only after all diagnostics pass.

## 4. Integrated correction and call paths

- `tools/lib/common.sh`
  - Replaced `fw4_admission_loaded` with `nft -j` strict JSON/schema validation and exact rule-level comment matching.
  - Replaced `ip_rule_table_state` with typed ordered field validation covering all supported rule fields/actions.
  - Replaced `ip_route_table_state` with typed ordered route/metrics/multipath validation.
  - Added/strengthened process/PID/lock helpers and test hooks; `require_clean_no_manifest_removal_state` calls `process_state_check` first.
- `tools/test-remove.sh`
  - No flow change required: existing no-manifest branch calls `require_clean_no_manifest_removal_state` before dry-run/cleanup/report; it now performs process/PID/lock checks first.
- `tools/test-lifecycle.sh`
  - Replaced old fw4 text stubs with JSON responses for present/absent/foreign set/marker-in-string/chain comment and malformed inner, nested, bad escape, duplicate key, reordered, trailing cases.
  - Added typed valid/invalid rule/route stubs and sections 22–24 covering fw4 strict validation, typed ip validation and all no-manifest process/PID/lock fault states plus clean/stale acceptance and cron preservation.
- No Go/product/Policy/Xray/package-hook files changed; no new dependency (`jq`, Python, etc.) added; parsers use BusyBox-compatible Awk.

## 5. Source and version evidence

Exact target metadata verified from the OpenWrt 25.12.6 SDK (read-only):

- `nftables` `1.1.6-r2`; OpenWrt provides `nftables-nojson` and `nftables-json`.
- `firewall4` `2025.03.17~b6e5157527d361f99ad52eaa6da273cb0f2dfd59-r2` depends on `nftables-json`, so `nft -j` is target-guaranteed when firewall4 is present.
- `iproute2` `6.18.0-r2`; OpenWrt `/etc/iproute2/rt_tables` (`unspec`, `local`, `main`, `default`, `prelocal` plus numeric), `/etc/protocols` and `rt_protos` name lists inspected.

Exact upstream sources inspected read-only (temporary copies outside the repository, removed):

- nftables 1.1.6 tarball SHA-256 `372931bda8556b310636a2f9020adc710f9bab66f47efe0ce90bff800ac2530c`; `src/rule.c` JSON chain/rule output: top-level `nftables` array with `metainfo`, `chain`, rules; `rule_print_json` puts the rule comment at rule-object `comment`; statements are single-key expression objects; `do_list_chain_json` is the `-j list chain` path.
- iproute2 6.18.0 tarball SHA-256 `6ba520e1975e4c50dc931eeae91ea37c198b8a173744885f8895b84325f9d456`; `ip/iprule.c` `print_rule` field/action order; `ip/iproute.c` `print_route`, route metric order, flags order and multipath `\tnexthop` output.

Host/WSL2 isolated stubs model this output shape deterministically; they are not claimed as target execution evidence.

## 6. Tests and actual results

Environment: WSL2 Ubuntu 24.04, existing repository checkout `/home/user/work/vpn-manager-openwrt`, isolated `VPNM_TEST_ROOT` and deterministic command stubs. Raw logs are under `/home/user/` and not committed.

| Command | Exit | Result | Log |
|---|---|---|---|
| `sh -n tools/lib/common.sh tools/test-install.sh tools/test-remove.sh tools/test-lifecycle.sh` | 0 | syntax OK (Windows and WSL2) | terminal |
| `sh tools/test-lifecycle.sh` (final test commit `236b651`) | 0 | **PASS 2452 / FAIL 0 / BLOCKED 0** | `/home/user/t229-lifecycle3.log` |
| `XRAY_BIN=/home/user/task225-build/build/task225-2277128/root/usr/bin/xray sh tools/test-build-guard.sh` | 0 | PASS 84 / FAIL 0 / BLOCKED 0 | `/home/user/t229-build-guard.log` |
| `sh tools/test-harness.sh` | 0 | PASS 28 / FAIL 0 / BLOCKED 1 (expected target-only `/proc` block) | `/home/user/t229-harness.log` |
| `sh tools/test-logrotate.sh` | 0 | PASS 46 / FAIL 0 / BLOCKED 0 | `/home/user/t229-logrotate.log` |
| `sh tools/test-package-prerm.sh` | 0 | PASS 70 / FAIL 0 | `/home/user/t229-prerm.log` |
| `git diff --check` | 0 | clean | terminal |

The first lifecycle run exposed test-fixture issues only, not product-behavior gaps: the strict-fw4 and typed-ip loops needed the owned cron line reseeded per case, the `badquote` fixture had a double backslash (valid JSON escape) instead of one invalid escape, and process fault hooks were passed as arguments rather than environment assignments. Those were fixed together with the test state-directory creation in `063ea6a`; the second run exposed that the fixture reset used `rm -f` on a lock directory, fixed in `236b651`. The final run at `236b651` passed 2452/0/0. Supporting shell tests were run on `063ea6a`; the final commit changed only `tools/test-lifecycle.sh`, not the tooling exercised by those supporting tests.

Scenario coverage added:

- **Section 22 (M-03.1)**: JSON present/absent/foreign set; marker only inside unrelated log string or chain comment treated as ABSENT and accepted for install/remove/cleanup; malformed inner statement, malformed nested value, invalid escape, duplicate key, swapped rule/chain order and trailing data refused as UNKNOWN on no-manifest remove, normal remove and install.
- **Section 23 (M-03.2)**: invalid typed rule fields (tos, mark, CIDR, port, protocol, field order) refused on no-manifest remove, install and normal remove; invalid typed route fields (priority metric, mtu, address, prefix, scope, proto, pref, mark, via, hoplimit, nexthop weight, field order, numeric overflow) refused on all paths; valid complex foreign rule and route/multipath/local output accepted for install/remove without being classified as owned.
- **Section 24 (M-04)**: no-manifest refusal with exit 5 and no false success for pidof present/missing/error, active/orphan hooks, `/proc` unavailable/ambiguous, missing flock without lock file, unknown/held/symlink/directory lock, PID symlink/directory/empty/zero/leading-zero/non-numeric/overflow/live; asserts unchanged crontab and owned line, roots absent, sentinel unchanged, no service stop log, and preserved PID/lock files after refusal; live PID+lock preserved; dry-run refuses without change; dead stale PID allows clean removal while preserving the PID file; only exact owned cron line removed with unrelated line kept.

What the tests prove: isolated shell workflow behavior across the specified fault states and validation coverage. What they do not prove: AX3000T/OpenWrt 25.12.6 real `nft -j`, `ip rule`, `ip route`, `/proc`, `pidof`/`flock` or fw4 behavior, or target compatibility.

## 7. Remaining limitations

- Target AX3000T/OpenWrt 25.12.6 real command output and no-manifest removal remain **NOT TESTED**; separate owner authorization and Samsung SM-A500F-only network-traffic preflight rules are required for any target test.
- Validation is deliberately conservative for the supported platform: unknown or newer fw4 statements/fields, JSON schema changes, or unsupported route attributes fail closed as UNKNOWN until explicitly supported and verified.
- The JSON/schema validator is hand-written in BusyBox-compatible Awk to avoid adding `jq`/Python; recursion depth is bounded by actual nft chain output.
- A stale PID naming a dead process is allowed by design (PID file is diagnostics, not ownership proof) and is neither deleted nor adopted.
- Task 228 acceptance, Task 227 acceptance, Task 226 acceptance and Phase 6 acceptance are not claimed.
- Task 225 `op-4` and historical Task 226 target validation remain outside this task.

## 8. Documentation and Roadmap changes

- `analysis/14` §21 — Task 229 D-58 clarification note.
- `analysis/17` — Task 229 traceability table.
- `analysis/23` — scenarios 400–405.
- `analysis/52` §17/§18 — Task 229 clarification.
- `analysis/00-README.md` and `ROADMAP.md` — Task 229 status and report reference; prior task history preserved, no acceptance claimed.
- `analysis/238-task229-complete-fail-closed-diagnostics-and-no-manifest-removal-report.md` — this report.

## 9. Git state

- Base `work` SHA (Task 228 target): `f576ac26ff011aa987c2e93ad4ea5971b3412fb1`.
- Task 229 implementation/test commit on `work`: `9eb819d7baa4c766fbdbe618b8cd28191a5cf2ae` (`tools/lib/common.sh`, `tools/test-lifecycle.sh`).
- Lifecycle test-fixture commits on `work`: `063ea6aaf4eebfcf3b3cea122fccc4ff4f9f2ff6` (process fault hooks/fixture seeding/bad JSON escape fixture) and `236b6511d1d5d91a56041b20fd941d513c92b3c8` (recursive reset for PID/lock directory fixtures).
- Documentation/report commit follows on `work`; final local and remote `work` SHA are verified and reported in the owner-facing summary.
- `main` remains unchanged at `4ce3471c5468049f7b92ef388629e0520783b4af`; no merge into `main`.
- Existing `work` branch only; no reset, rebase, amend, force-push or branch change.

## 10. Explicit statement

No router install/remove/update, router service operation, router reboot, UCI/firewall/routing/DNS/conntrack change, VPN activation or interception, target traffic, hardware test, APK/IPK build or publication, or merge into `main` was performed by Task 229.
