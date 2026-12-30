# Task 248 — AX3000T Test Build Installation and Removal Validation

Date: 2026-12-30. Branch: `work`. Baseline: `583fe6a5c758b264bad80d329d0ce28bfd3468df` (Task 247 owner-accepted). Stage A report was committed as `9f2b983285c169fc87d926ebc256703ccbf4a2ed`. `main` remained `4ce3471c5468049f7b92ef388629e0520783b4af` and was not changed. This task executed the authorized Operations A, B and C on the AX3000T: first Test Build installation, ordinary removal, second installation, and final read-only verification. Confirmed full removal and firewall reload were outside this task and were not executed.

## 1. Status

- **Implemented:** no new implementation changes. Current `work` baseline (Task 246 + Task 247) was used unchanged.
- **Host-tested:** Task 247 lifecycle suite evidence (`RESULT pass=336 fail=0 blocked=0`, WSL2 dash) applies unchanged; the suite was not rerun because no script or test changed in Task 248.
- **Built:** existing Task 246 ARM64 Test Build artifact verified and reused; no rebuild was performed because payload source and build inputs are unchanged.
- **Hardware-tested:** Stage A preflight and Operations A, B and C completed on AX3000T. First installation succeeded, ordinary removal succeeded, and the second installation is installed and inactive. Task 247 full-removal firewall reload was **not** executed or hardware-tested.
- **Independently audited:** no.
- **Owner-accepted:** Task 248 not accepted (Task 247 is owner-accepted; Phase 6 remains **NOT ACCEPTED**).

**Verdict: READY FOR OWNER REVIEW** — all three authorized operations completed in order, and the final state is the second Test Build installed but inactive.

## 2. Permissions and scope

The Task 248 instruction explicitly authorizes Operations A (first installation), B (ordinary removal with no `--all` and no `--confirm-delete-data`) and C (second installation), including the minimum temporary file transfer. It explicitly excludes full removal, firewall reload, service start/enable, VPN/Xray activation, traffic tests, reboot, UCI/DNS/routing/conntrack/Flow Offload changes, APK/IPK operations and manual payload copying.

Only the designated scripts `tools/test-install.sh` and `tools/test-remove.sh` were used on the router. Full removal and firewall reload were not run. No excluded operation was performed.

## 3. Stage A — read-only preflight (repeated immediately before mutation)

Repository state (WSL2 repo `/home/user/work/vpn-manager-openwrt`):

| Check | Result |
|---|---|
| Branch/HEAD/status | `work` at `9f2b983285c169fc87d926ebc256703ccbf4a2ed`; clean tree; `origin/work` same; `main` `4ce3471c5468049f7b92ef388629e0520783b4af` |
| Payload source unchanged | `git diff --name-only b807b8d..HEAD -- cmd internal files packaging luci tools/build-test.sh tools/xray Makefile go.mod go.sum` = 0 files |
| Backup | `/home/user/work/vpn-manager-backups/task246-20261230/router-baseline-shared-and-inventory.tar.gz`: 5204 bytes, mode 0600, `gzip -t` OK, SHA-256 `c888a8694ee8db9ca7339f5c198d56b98c23ffddb79602483d24bbf03a6d132c` (matches required); not overwritten or recreated |

Artifact `build/task246`:

- `BUILD_ID=20261230T180640Z-b807b8d`, `VERSION=0.2.0-lifecycle`, `SOURCE_COMMIT=b807b8d7e5c926a61ee2dbcdfabbf920dc52a870`, `GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`, `BUILT_AT=2026-12-30T18:06:43Z`.
- 17 payload files, 0 symlinks, 17 manifest lines with 6 valid fields; every artifact file matched manifest SHA-256 and mode (`artifact_bad=0`).
- Pinned Xray hash `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` matched `tools/xray/manifest.json`.

AX3000T read-only inspection (SSH alias, exit status 0):

| Baseline item | Observed result |
|---|---|
| Platform | `aarch64`; OpenWrt `25.12.6 r33311-981c978eff` |
| Packages | `apk info -e vpnmanager` rc 1; `xray-core` rc 1 |
| Managed roots | `/etc/vpnmanager`, `/etc/vpnmanager-test`, `/tmp/vpnmanager-test`, `/var/log/vpnmanager`, `/tmp/vpnmanager`, `/var/run/vpn-manager` all absent |
| Payload paths | 0 of 17 present |
| Autostart/cron | 0 `/etc/rc.d` VPN Manager links; `/etc/crontabs/root` 0 bytes; logrotate and autoupdate marker counts 0 |
| Firewall/policy | no `table inet vpnmanager`; no `vpnmanager:tproxy-input` in `inet fw4 input`; include absent; `fw4 check` rc 0; no table-1000 ip rule/route |
| Processes/listener/lock | 0 `vpnmand`, 0 `xray`, 0 listener on 18081, lock absent |
| Flow Offload | both UCI options unset; 0 `flow_offloading`/`flowtable` lines in `/etc/config/firewall` |
| Shared hashes | firewall `8facf175...06e`, network `bbe52b60...2ba4`, dhcp `024d98b7...9744`, system `637af637...3bba`, crontab `e3b0c442...b855` (empty), `/var/run/fw4.state` `de9f2a4a...eee6` — all match Task 246 backup baseline |
| Management | SSH works; `ubus call system board` rc 0; dropbear/uhttpd/rpcd/crond running; local HTTP root rc 0 |

Stage A passed, including management access and Flow Offload disabled/absent. Findings reconciled with the previous Stage A report.

## 4. Temporary transfer

Command: tar stream from WSL repo to new `/tmp/task248-run`, then rename `build/task246` to `build/test`. All 22 transferred files (3 tool files + 19 artifact files) matched local source SHA-256 (`HASHES_MATCH`). The directory was later removed (`rm -rf /tmp/task248-run`) after confirming its exact contents (`build`, `tools`); absence was verified and the installed manifest remained present.

## 5. Stage B — first installation

Commands (on router in `/tmp/task248-run`):

- `sh tools/test-install.sh --dry-run` → exit 0; listed 17 installs and reported no changes.
- `sh tools/test-install.sh` → exit 0; output ended with `Test Build installed; service was not started, autostart was not enabled, firewall was not reloaded`.

Post-install verification:

- `/etc/vpnmanager-test/manifest.json` exists (mode 0600), `vpmtestctl validate-manifest` rc 0; status `installed`; build `20261230T180640Z-b807b8d`; version `0.2.0-lifecycle`; 17 files; directory contains only `manifest.json`.
- All 17 payload hashes and modes matched the verified artifact (`4795e711...`, `42260253...`, `3a3e34c0...`, `1d2987a9...`, `3ca53ed7...`, `2f353aea...`, `d868a471...`, `93067419...`, `64d9e29a...`, `a10ca2f9...`, `9845895d...`, `6f09afb8...`, `d44ab97a...`, `bdc61841...`, `f510e980...`, `bc67c928...`, `4de9b7eb...`).
- `apk info -e vpnmanager` rc 1 and `xray-core` rc 1; no APK database change.
- 0 `/etc/rc.d` VPN Manager links; no autostart.
- 0 `vpnmand`/`xray` processes, 0 listener on 18081, lock absent.
- Crontab now 97 bytes, mode 0600, containing exactly the owned logrotate line: `0 4 * * * /usr/sbin/logrotate /etc/logrotate.d/vpnmanager >/dev/null 2>&1 # vpnmanager-logrotate`; logrotate marker count 1, autoupdate marker count 0.
- Payload include file present, but no active `table inet vpnmanager`, no `vpnmanager:tproxy-input` admission rule; no table-1000 rule/route; `fw4 check` rc 0; shared config and `fw4.state` hashes unchanged.
- SSH, ubus (`rc 0`), LuCI/uhttpd/dropbear/rpcd/crond and local HTTP (`rc 0`) available.

## 6. Stage C — ordinary removal

Commands (on router in `/tmp/task248-run`):

- `sh tools/test-remove.sh --dry-run` → exit 0; planned deletion of the 17 payload files, confirmed no firewall reload and preservation of user data/logs/runtime/locks and autoupdate cron line.
- `sh tools/test-remove.sh` → exit 0; output ended with `Test Build removed; /etc/vpnmanager/, logs, runtime and locks were preserved`.

Post-removal verification:

- `/etc/vpnmanager-test/manifest.json` absent; `/etc/vpnmanager-test` and `/tmp/vpnmanager-test` absent; 0 of 17 payload paths present; include file absent.
- User-data/log/runtime/lock roots `/etc/vpnmanager`, `/var/log/vpnmanager`, `/tmp/vpnmanager`, `/var/run/vpn-manager` were absent before installation and remained absent after removal. **There was no existing user data to preserve; preservation of non-empty user data was not hardware-proven. No synthetic application data was created.**
- Crontab back to 0 bytes, mode 0600; logrotate and autoupdate marker counts 0.
- 0 rc.d links; 0 `vpnmand`/`xray` processes; 0 listener; lock absent.
- No active VPN table or admission rule; no policy rule/route; `fw4 check` rc 0; `apk info -e` rc 1 for both packages.
- Shared config and `/var/run/fw4.state` hashes unchanged from backup (`fw4.state` `de9f2a4a...eee6`), and no firewall reload or shared service restart was performed by ordinary removal (output explicitly confirmed no `fw4` reload/restart).
- SSH, ubus, HTTP and management daemons remained available.

## 7. Stage D — second installation and final verification

Commands (same verified artifact in `/tmp/task248-run`):

- `sh tools/test-install.sh --dry-run` → exit 0; listed 17 installs, no changes.
- `sh tools/test-install.sh` → exit 0; ended with `Test Build installed; service was not started, autostart was not enabled, firewall was not reloaded`.

Final read-only verification:

| Item | Observed result |
|---|---|
| Manifest | `/etc/vpnmanager-test/manifest.json` present, only entry in directory; `validate-manifest` rc 0; status `installed`; build `20261230T180640Z-b807b8d`; version `0.2.0-lifecycle`; build SHA-256 `1bf906507d06a17e5ba1002db94ce07c0e7fdc51bd1eda7dca6f22f870de07ee`; 17 files |
| Payload | All 17 files exist as regular files, root-owned (`0:0`), modes `0755`/`0644` as specified, and all SHA-256 hashes match the verified artifact |
| Packages | `apk info -e vpnmanager` rc 1; `xray-core` rc 1 |
| Autostart/cron | 0 rc.d VPN Manager links; crontab 97 bytes mode 0600 with exactly one owned logrotate line and 0 unrelated lines; logrotate marker 1; autoupdate marker 0 |
| Firewall/routing | Payload include file present; no active `table inet vpnmanager`; no `vpnmanager:tproxy-input` admission rule; no table-1000 ip rule/route; `fw4 check` rc 0 |
| Processes/listener | 0 `vpnmand`, 0 `xray`, 0 listener on 18081, no lock under `/var/run/vpn-manager` |
| Flow Offload | UCI options unset; 0 flow lines in firewall config |
| Shared hashes | firewall `8facf175...06e`, network `bbe52b60...2ba4`, dhcp `024d98b7...9744`, system `637af637...3bba`, `/var/run/fw4.state` `de9f2a4a...eee6` — all unchanged from baseline |
| Management | SSH, `ubus call system board` rc 0, local HTTP rc 0; dropbear, uhttpd, rpcd and crond running |
| User-data roots | `/etc/vpnmanager`, `/var/log/vpnmanager`, `/tmp/vpnmanager`, `/var/run/vpn-manager` remain absent (no user data was created) |

Final state: **second Test Build installed and inactive**; no service start, Xray process/listener, active interception, policy routing, APK change, reboot, UCI change or excluded operation occurred.

## 8. Limitations and excluded work

- Task 247 confirmed full-removal native firewall reload and final clean-state verification were **not executed** and are **not hardware-tested** by this task.
- Ordinary-removal preservation of non-empty user data/snapshots/logs/autoupdate cron line was not hardware-proven because no such data existed and no synthetic data was created.
- No traffic test, VPN activation, reboot, service start or management-service restart was performed.
- No independent audit was performed; Task 248 and Phase 6 remain unaccepted.

## 9. Files changed

- `analysis/248-ax3000t-test-build-installation-removal-validation-report.md` — this report.
- `ROADMAP.md` — minimal Task 248 status update.

No product source, lifecycle scripts, tests, `tools/build-test.sh`, `AGENTS.md`, backup archive or `main` were changed.
