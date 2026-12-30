# Task 250 — OpenWrt Relative `/var` Symlink Fix and AX3000T Full Removal

Date: 2026-12-30 (UTC). Branch: `work`. Baseline: `1c5f85da545be7be64e59ae9b3ba05896201303b` (Task 249 report commit); `origin/work` was the same; `main` remained `4ce3471c5468049f7b92ef388629e0520783b4af` and was not changed. The WSL2 repository `/home/user/work/vpn-manager-openwrt` was clean before task edits. This task corrected the shared lifecycle symlink allowlist for the standard OpenWrt relative `/var -> tmp` link, ran the host lifecycle suite, and performed the single authorized confirmed full removal on the Xiaomi AX3000T. Full removal completed and the router is clean of VPN Manager resources.

## 1. Status and verdict

- **Implemented:** `tools/lib/common.sh` recognizes the exact relative `/var -> tmp` mapping; `tools/test-lifecycle.sh` adds focused regression tests. No product source, LuCI, init/procd, package metadata, `tools/build-test.sh`, `tools/test-install.sh`, `tools/test-remove.sh` or `AGENTS.md` changed.
- **Host-tested:** complete `tools/test-lifecycle.sh` in WSL2 with `/bin/sh` (dash): `RESULT pass=379 fail=0 blocked=0` (43 new checks; previous 336 checks unchanged and passing). `sh -n` passed for changed shell files; `git diff --check` clean.
- **Built:** no rebuild. The correction is shell-only and the installed Test Build `20261230T180640Z-b807b8d` (`0.2.0-lifecycle`, 17 payload files) was reused unchanged.
- **Independently audited:** no.
- **Hardware-tested:** read-only AX3000T preflight, one authorized `sh tools/test-remove.sh --all --confirm-delete-data` invocation, and read-only post-removal verification passed. The owned firewall include was removed, native firewall reload completed, and the exact admission rule was verified absent.
- **Owner-accepted:** no. Task 250 and Phase 6 remain **NOT ACCEPTED**.

**Verdict: READY FOR OWNER REVIEW** — the demonstrated path-safety blocker is fixed, the host suite passes, the single authorized full-removal command completed with exit 0, and read-only verification shows no remaining VPN Manager payload, data, log, runtime, lock, firewall, cron or startup resource.

## 2. Exact baseline and files changed

- Baseline: `work` `1c5f85da545be7be64e59ae9b3ba05896201303b`, clean worktree, equal to `origin/work`; `main` `4ce3471c5468049f7b92ef388629e0520783b4af`.
- Changed files:
  - `tools/lib/common.sh`
  - `tools/test-lifecycle.sh`
  - `analysis/250-openwrt-relative-var-symlink-fix-and-ax3000t-full-removal-report.md` (this report)
  - `ROADMAP.md` (minimal Task 250 status paragraph)
- No untracked or unrelated work existed in the WSL2 task repository and none was changed.

## 3. Root cause, correction and preserved safeguards

Task 249 refused exit 4 before mutation with `symlink in a parent directory of data path: /var/log/vpnmanager/vpnmanager.log`. On the AX3000T `readlink /var` returns the relative target `tmp` (`/var -> tmp`), while `system_symlink_allowed()` in `tools/lib/common.sh` allowed only `/var:/tmp` and `/var/run:/tmp/run`.

Correction: add the exact pair `/var:tmp` alongside the existing `/var:/tmp`; `/var/run:/tmp/run` is unchanged. The relative target `tmp` is resolved from the parent of `/var`, which is `/`, so it identifies `/tmp`. No generic resolver, mount discovery, traversal, recursive cleanup or bypass for the VPN Manager log was added.

Why protection remains:

- Only exact parent/target pairs are accepted. Arbitrary relative targets, traversal strings, targets for other paths and unrelated system links still fail `system_symlink_allowed()`.
- `path_parents_safe()` still checks every logical parent component and refuses any symlink not matching the allowlist.
- `plan_data_cleanup()` and `delete_regular_file()` still require expected regular-file type, root ownership, non-APK ownership and no symlink final component before deleting `/var/log/vpnmanager/vpnmanager.log` or any other fixed data path.
- Fixed cleanup inventory, non-recursive `rmdir`, unknown/foreign resource preservation, manifest/recovery preservation on incomplete cleanup and mandatory native firewall cleanup are unchanged in `tools/test-remove.sh`.

## 4. Host regression evidence

Added tests in `tools/test-lifecycle.sh` section C3 use the existing isolated-root and stub mechanisms; no host system directory or host firewall was touched:

1. Standard isolated-root `$ROOT/var -> tmp` is accepted by the allowlist and parent-safety checks for `/var/log/vpnmanager/vpnmanager.log` and `/var/run/vpn-manager/xray.lock`.
2. Existing `/var -> /tmp` and `/var/run -> /tmp/run` allowlist behavior remains valid; arbitrary relative, traversal, relative `/var/run` and unrelated system links are rejected.
3. Full-removal dry-run succeeds, includes `/var/log/vpnmanager/vpnmanager.log`, and changes nothing.
4. Confirmed full removal with relative `/var -> tmp` completes the existing cleanup and firewall-reload verification sequence: known log/data/payload/directories removed; owned include removed; reload occurred once after include removal; admission rule absent after reload; `fw4.state` unchanged.
5. Known log deletion is refused when it is APK-owned, APK-ownership-unknown or a final-component symlink; data and symlink target sentinel remain unchanged.
6. Arbitrary `/var -> etc` is refused exit 4 before destructive mutation; an external sentinel, user data, payload and manifest remain unchanged.
7. Existing symlinked-parent refusal, foreign-resource preservation and firewall recovery scenarios still pass.

Commands and results (WSL2 Ubuntu 24.04):

- `sh -n tools/lib/common.sh tools/test-lifecycle.sh tools/test-remove.sh tools/test-install.sh` → rc 0.
- `git diff --check` → clean.
- `sh tools/test-lifecycle.sh` → `RESULT pass=379 fail=0 blocked=0`, rc 0.

## 5. Build and artifact decision

No rebuild was required: only the shell lifecycle helper and its host tests changed; the installed Test Build payload and its build inputs are unchanged. The router already had build `20261230T180640Z-b807b8d`, version `0.2.0-lifecycle`, with 17 payload files; that manifest and payload were reused.

Corrected script hashes transferred to the router under `/tmp/task250-run` (only `tools/test-remove.sh` and `tools/lib/common.sh`):

- `tools/test-remove.sh`: `df425cd177215e619e9c98e521c8a033633385af84ca695b2b2bdbc9ae4ce18d` (unchanged)
- `tools/lib/common.sh`: `2595573ff7ab54f050116cce41072295ec8afdbe574153bfcb1fd98826e72d2a` (corrected)

Remote SHA-256 values matched the host values exactly (`HASHES_MATCH`).

## 6. Read-only router preflight

The following were verified before the single removal invocation:

| Check | Observed result |
|---|---|
| Platform | `aarch64`; OpenWrt `25.12.6 r33311-981c978eff` |
| Packages | `apk info -e vpnmanager` rc 1; `xray-core` rc 1 |
| Manifest | `/etc/vpnmanager-test/manifest.json` present, mode 0600, only entry in directory; `validate-manifest` rc 0; status `installed`; build `20261230T180640Z-b807b8d`; version `0.2.0-lifecycle`; 17 files |
| Processes/listeners | `vpnmand` rc 1 (absent), `xray` rc 1 (absent); 0 VPN Manager ubus objects; 0 listener on 18081 |
| Flow Offload | both UCI options unset; 0 `flow_offload`/`flowtable` lines in `/etc/config/firewall` |
| Firewall | owned include present; exact `vpnmanager:tproxy-input` admission rule count 1; no `table inet vpnmanager` |
| `/var` mapping | `/var -> tmp` (relative target) |
| Owned data | `/etc/vpnmanager`, `/etc/vpnmanager-test`, `/tmp/vpnmanager`, `/var/log/vpnmanager` (including `vpnmanager.log`), `/var/run/vpn-manager` present; `/tmp/vpnmanager-test` absent |
| Cron/startup | `/etc/crontabs/root` 97 bytes; owned logrotate line count 1; autoupdate count 0; 0 `/etc/rc.d` VPN Manager links |
| Management | SSH worked; `ubus call system board` rc 0; HTTP root rc 0; dropbear/uhttpd/rpcd/crond running |
| Shared hashes | firewall `8facf175...06e`, network `bbe52b60...2ba4`, dhcp `024d98b7...9744`, system `637af637...3bba`, crontab `88059fb6...e976`, `/var/run/fw4.state` `de9f2a4a...eee6` |
| Backup | `/home/user/work/vpn-manager-backups/task246-20261230/router-baseline-shared-and-inventory.tar.gz` present, 5204 bytes, mode 0600, `gzip -t` OK, SHA-256 `c888a8694ee8db9ca7339f5c198d56b98c23ffddb79602483d24bbf03a6d132c` (matches required value) |

All preflight conditions passed; no router state was changed during preflight.

## 7. Single authorized full-removal invocation

Executed exactly once from `/tmp/task250-run` using the established SSH workflow:

`sh tools/test-remove.sh --all --confirm-delete-data`

- Result: SSH exit status 0; script output ended with `vpnmanager-test: full cleanup complete; all owned resources were removed`.
- The plan listed all 17 payload files and the fixed known data/log/runtime/lock files, including `/var/log/vpnmanager/vpnmanager.log`, plus the owned logrotate cron line.
- Firewall result printed by the script: `firewall: native firewall reloaded; owned admission rule verified absent`.
- No retry, second invocation, manual cleanup or script bypass was used.

## 8. Read-only post-removal verification

| Area | Observed result |
|---|---|
| Manifest / Test Build | `/etc/vpnmanager-test` absent; manifest absent; 0 of 17 payload paths present |
| Application data and logs | `/etc/vpnmanager`, `/etc/vpnmanager-test`, `/tmp/vpnmanager-test`, `/var/log/vpnmanager` (including `vpnmanager.log`), `/tmp/vpnmanager`, `/var/run/vpn-manager` all absent |
| Processes / listeners | `vpnmand` and `xray` absent (rc 1); 0 VPN Manager ubus objects; 0 listener on 18081 |
| Firewall | owned include absent; `fw4 check` rc 0; exact `vpnmanager:tproxy-input` admission rule count 0; no `table inet vpnmanager`; no ip rule or route table 1000 |
| Cron / startup | `/etc/crontabs/root` is 0 bytes, root-owned, mode 0600; owned logrotate and autoupdate line counts 0; 0 `/etc/rc.d` VPN Manager links |
| Packages | `apk info -e vpnmanager` rc 1; `xray-core` rc 1 |
| Shared configuration | firewall `8facf175...06e`, network `bbe52b60...2ba4`, dhcp `024d98b7...9744`, system `637af637...3bba` unchanged; crontab changed to empty SHA-256 `e3b0c442...b855` as expected after owned line removal |
| Transient firewall state | `/var/run/fw4.state` changed from `de9f2a4a...eee6` to `550747b5...4603` because the authorized native firewall reload regenerated it; it was not edited by the script or manually; grep count for `vpnmanager` in the file is 0 |
| Flow Offload | both UCI options still unset |
| Management | SSH, ubus and HTTP root available; dropbear/uhttpd/rpcd/crond running |
| Temporary transfer | `/tmp/task250-run` contained only the two transferred tool files; removed after verification; absence confirmed |

No VPN Manager resource or recovery requirement remains. No unknown or foreign resource was deleted or modified.

## 9. Permissions, restrictions and limitations

- No second full-removal attempt, manual VPN Manager cleanup, reboot, VPN activation, Xray start, traffic test, UCI/DNS/routing/conntrack/Flow Offload change or direct nft mutation was performed.
- The temporary `/tmp/task250-run` transfer directory was removed after the successful run; this was not VPN Manager cleanup.
- The remote command wrapper's variable echo for the exit code printed blank, but the SSH client returned status 0, the script printed full success, and read-only post-state independently confirmed complete cleanup.
- Host tests use isolated roots and stubs; they do not prove target behavior. Target behavior was hardware-verified in this task.
- No independent audit was performed. Task 250 and Phase 6 remain unaccepted until the owner reviews and accepts them.
