# Task 239 — Manual Cleanup of Previous VPN Manager Installation and Clean-State Verification

Date: 2026-12-30. Branch: `work`. Baseline commit: `573a0e2742c281b4a3aa25cbde1a7e7def1fe6e4`. This task manually removed the old VPN Manager installation from the AX3000T and verified the clean state. It did not use or modify project installation/removal scripts.

## 1. Summary and verdict

**Verdict: `CLEAN — READY FOR NEW SCRIPT TESTING`**

- The APK package `vpnmanager` `0.2.0-r3` was registered and owned 17 payload files. The package was purged with the inspected native APK hooks. Package registration, metadata, hooks and all payload paths are now absent.
- Complete application data was deleted from `/etc/vpnmanager/`, including settings, devices, profiles, subscriptions, servers, Xray configuration, audit data, the legacy last-good snapshot and transaction state. The full data tree was backed up off-router and outside the Git repository before deletion.
- VPN Manager logs, runtime directories, the procd lock and the exact owned cron line were removed. The active firewall4 admission rule was deleted by its exact nftables handle. No other firewall or routing object was present.
- Post-cleanup checks passed for every resource class: package, payload, data, logs/runtime, init/procd, ubus, firewall, routing, listeners, cron, LuCI, persistent references and shared-file preservation.
- SSH, LuCI and ubus management access remained available. The boot ID was unchanged, no shared service was restarted, no reboot occurred, no traffic test ran and no new installation was performed.
- One shared transient firewall cache, `/var/run/fw4.state`, still contains a descriptor for the removed include path. It is generated shared state, not a VPN Manager-owned resource; it was left untouched because firewall reload/restart and shared-state reset were excluded. No active VPN Manager firewall rule remains.

## 2. Router identity and inspection time

- Device: Xiaomi Mi Router AX3000T (`xiaomi,mi-router-ax3000t`).
- OpenWrt: `25.12.6 r33311-981c978eff`, target `mediatek/filogic`, architecture `aarch64_cortex-a53`.
- Kernel: `6.12.112`, `aarch64`.
- Boot ID: `871a81da-fda7-46d3-beea-0f320bc47c92` (unchanged after cleanup).
- Initial read-only inspection: `2026-12-30T14:44:26Z`; final post-cleanup check: `2026-12-30T14:57:19Z`.
- Connection used: existing SSH access.

## 3. Pre-cleanup package and application state

- Package database: `/lib/apk/db/installed` contained `P:vpnmanager`, version `0.2.0-r3`, architecture `aarch64_cortex-a53`, package `vpnmanager-any`.
- `apk info -e vpnmanager` returned `vpnmanager` (rc 0). `xray-core` was not installed (rc 1).
- Package file list `/lib/apk/packages/vpnmanager.list` contained 17 paths:
  - `/usr/sbin/vpnmand`, `/usr/bin/xray`
  - `/etc/init.d/vpnmanager`
  - `/etc/logrotate.d/vpnmanager`
  - `/lib/upgrade/keep.d/vpnmanager`
  - `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft`
  - `/usr/share/vpnmanager/defaults/settings.json`
  - `/usr/share/luci/menu.d/luci-app-vpnmanager.json`
  - `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json`
  - `/www/luci-static/resources/view/vpnmanager/{datetime,devices,logs,overview,profiles,server,subscriptions}.js`
- Package hooks inspected in `/lib/apk/db/scripts.tar.gz`: `post-install`, `pre-deinstall`, `post-deinstall`, `post-upgrade`.
  - `pre-deinstall` calls `default_prerm` (disables and stops the init script), waits for `vpnmand` to exit, refuses if Xray runs or ownership is ambiguous, and checks `xray.lock` and `xray.pid`.
  - `post-deinstall` removes only the exact marked logrotate crontab line; if it finds no owned line, it returns without calling cron reload.
  - `post-install`/`post-upgrade` can enable/start service and manage the exact cron line; no package files are user data.
- Service state: `/etc/init.d/vpnmanager running` returned rc 0; `vpnmand` was running with PID 12147; runtime state was `DISABLED_BY_USER`; `xray` was not running. `/etc/init.d/vpnmanager enabled` returned rc 1; no `/etc/rc.d/*vpnmanager*` links existed.
- Ubus: 13 objects were registered: `vpnmanager`, `.audit`, `.backup`, `.config`, `.devices`, `.diagnostics`, `.logs`, `.maintenance`, `.operation`, `.policy`, `.profiles`, `.servers`, `.subscriptions`.
- No `/etc/vpnmanager-test/manifest.json`, `/etc/vpnmanager-test/`, or `/tmp/vpnmanager-test/` existed.
- Historical paths `/root/task201*`, `/root/task201-stageb*`, `/root/task202*`, `/root/task203*`, `/root/task205-src`, `/tmp/task205-src`, `/tmp/vpmtools`, `/tmp/vpm160-backup` and `/tmp/task214*` were absent.

## 4. Pre-cleanup resource inventory and ownership evidence

All paths below were observed directly on the router before deletion.

### A. Application data tree — `/etc/vpnmanager/`

- Directory mode `0700`, uid/gid 0:0, no symlinks.
- 12 regular files with mode `0600`:
  - `/etc/vpnmanager/settings.json`
  - `/etc/vpnmanager/settings.candidate.json`
  - `/etc/vpnmanager/settings.confirmed.json`
  - `/etc/vpnmanager/settings.candidate.lock` (empty)
  - `/etc/vpnmanager/devices.json`
  - `/etc/vpnmanager/profiles.json`
  - `/etc/vpnmanager/subscriptions.json`
  - `/etc/vpnmanager/servers.json`
  - `/etc/vpnmanager/audit.jsonl`
  - `/etc/vpnmanager/xray/config.json`
  - `/etc/vpnmanager/tx/journal.json`
  - `/etc/vpnmanager/last-good/lg-460670fb2593ed9e849b70d3608fc05b.json` (legacy snapshot name; no `ovpnmngr_`-prefixed snapshot existed)
- Directories: `tx/`, `xray/`, `last-good/`, `backup/` (empty `backup/`). `/etc/vpnmanager/assignments.json` was not present.
- Ownership evidence: fixed application data paths and storage contract from Task 238 / `analysis/71`; complete tree belongs to `/etc/vpnmanager/` and was created by the application. No symlinks or foreign entries were present.

### B. Logs, runtime and service-specific locks

- `/var/log/vpnmanager/vpnmanager.log`, `/var/log/vpnmanager/xray/access.log`, `/var/log/vpnmanager/xray/error.log`.
- `/tmp/vpnmanager/runtime.json`, `/tmp/vpnmanager/tx/` (empty).
- `/var/run/vpn-manager/xray.lock`, `/var/run/vpn-manager/subscriptions.lock`; no `xray.pid`.
- `/tmp/lock/procd_vpnmanager.lock` (zero-byte regular file, service-specific procd runtime lock).
- Ownership evidence: generated by the installed VPN Manager daemon/package and fixed storage/runtime contract; `vpnmand` was the only running VPN Manager process.

### C. OpenWrt integration and shared files

- `/etc/crontabs/root` contained exactly one line, the VPN Manager-owned line with `# vpnmanager-logrotate`; no unrelated entries.
- `/etc/logrotate.d/vpnmanager` was the package-owned logrotate definition.
- No `/etc/config/vpnmanager` and no VPN Manager entries in `/etc/config/*`.
- No VPN Manager files in `/etc/hotplug.d/`, `/etc/uci-defaults/`, `/etc/rc.local`, or `/etc/rc.d/` startup links.
- LuCI/rpcd integration was limited to the installed package payload: menu, ACL and seven view files.
- Shared files `/etc/config/firewall`, `/etc/config/dhcp`, `/etc/config/network`, `/etc/config/system` and `/tmp/resolv.conf` matched Task 213/214 reference hashes before cleanup.

### D. Network runtime

- `nft list tables` showed only `table inet fw4`; no `inet vpnmanager` table existed.
- `inet fw4 input` contained exactly one VPN Manager admission rule:
  `meta mark 0x00001000 iifname "br-lan" meta l4proto { tcp, udp } accept comment "vpnmanager:tproxy-input"`, handle `3148`.
- No IPv4 table-1000 `ip rule` and no table-1000 route existed.
- No TCP/UDP listener on `:18081` or loopback API `:18085`; no Xray process.
- Flow Offload UCI options were absent/disabled and no flowtable was active.

### E. Ownership confidence

- **High:** all 17 payload paths from the APK package list/database; complete `/etc/vpnmanager/` tree; logs/runtime generated by the running package; exact cron line; active admission rule generated by the installed include; service-specific procd lock after process stop.
- **Shared/system:** `/etc/config/*`, `/tmp/resolv.conf`, `/etc/crontabs/root` as a file (only one owned line removed), procd framework and base services. Shared files were not replaced.

## 5. Backup location, integrity verification and sensitive data

- Backup path: `/home/user/work/vpn-manager-backups/task239-20261230/etc-vpnmanager-and-logs.tar.gz`.
- This path is outside the router and outside the Git repository. Directory mode `0700`; file mode `0600`. The archive was created by streaming from the router over SSH; no backup file or temporary copy was left on the router.
- Archive size: 8785 bytes.
- Archive SHA-256: `53fd5135c542f54fdb09f3eb23ae4a7ab85c3bc2bef2053ce309a10918a05b60`.
- Verification:
  - `gzip -t` passed.
  - Archive listing contains only relative paths; no absolute paths or `..` entries.
  - Extracted into a disposable `/tmp` directory (removed after verification).
  - All 12 `/etc/vpnmanager/` file hashes matched the pre-cleanup router hashes.
  - All 3 log file hashes matched the router log hashes.
- The archive contains user data and may contain credentials, subscription data or server addresses. Its contents were not printed, extracted into the repository, committed or summarized in this report. It must remain protected and outside Git.

## 6. Cleanup operations performed

1. **Exact cron entry removal:** verified `/etc/crontabs/root` was a regular file with exactly one owned line, filtered only that exact line atomically into a same-directory temp file, set mode `0600`/owner 0:0, and replaced the file. The result is an empty regular file. This was done before package purge so the package `post-deinstall` hook found no owned line and did not call `reload_cron` on the running cron service.
2. **Native APK removal:** inspected package hooks first, then ran `apk del vpnmanager`. Result: `Purging vpnmanager (0.2.0-r3)`, `pre-deinstall` and `post-deinstall` executed, `OK: 28.8 MiB in 186 packages`, rc 0. The service stopped and all package-owned files and package DB records were removed.
3. **App payload check:** verified all 17 package paths absent; verified no `vpnmand` or `xray` process; verified app-specific directories were removed by the package or already absent.
4. **Data/runtime deletion:** verified each root was a real directory and contained no symlinks, then removed `/etc/vpnmanager`, `/var/log/vpnmanager`, `/tmp/vpnmanager` and `/var/run/vpn-manager`. Removed the exact service-specific `/tmp/lock/procd_vpnmanager.lock` regular file. `/etc/vpnmanager-test/` and `/tmp/vpnmanager-test/` were already absent.
5. **Firewall runtime cleanup:** `inet vpnmanager` table was absent. Verified exactly one `vpnmanager:tproxy-input` rule in `inet fw4 input` with matching expression and handle `3148`, then ran `nft delete rule inet fw4 input handle 3148`. No `fw4 reload`, firewall restart or routing state reset was performed.
6. **No other cleanup:** no unrelated cron entries, UCI settings, firewall rules, routes, DNS settings, Flow Offload settings or user/system files were removed.

## 7. Shared OpenWrt files edited

- `/etc/crontabs/root`: removed only the exact VPN Manager logrotate line. File remains a regular `0600` root file; it now has 0 lines and SHA-256 `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`.
- No other shared OpenWrt file was edited. Shared hashes before and after:
  - `/etc/config/firewall`: `8facf175…` unchanged.
  - `/etc/config/dhcp`: `024d98b7…` unchanged.
  - `/etc/config/network`: `bbe52b60…` unchanged.
  - `/etc/config/system`: `637af637…` unchanged.
  - `/tmp/resolv.conf`: `7d680675…` unchanged.
  - `/etc/crontabs/root`: `88059fb6…` before, `e3b0c442…` after (only owned line removed).

## 8. Post-cleanup verification method and results

All checks were read-only after cleanup. `FAIL_COUNT=0`.

| Resource class | Verification | Result |
|---|---|---|
| Package registration | `apk info -e vpnmanager`; `/lib/apk/db/installed`; `/lib/apk/packages/vpnmanager.*`; `/lib/apk/db/scripts.tar.gz`; `/etc/apk/world` | Absent everywhere; no package metadata or hook entries. **PASS** |
| Payload files | Checked all 17 package paths and app directories | All absent. **PASS** |
| Persistent data | Checked `/etc/vpnmanager`, `/etc/vpnmanager-test` | Absent; complete data tree deleted. **PASS** |
| Logs/runtime/locks | Checked `/var/log/vpnmanager`, `/tmp/vpnmanager`, `/var/run/vpn-manager`, `/tmp/vpnmanager-test`, `/tmp/lock/procd_vpnmanager.lock` | All absent; no cron temp files. **PASS** |
| Init/procd/service | Checked `/etc/init.d/vpnmanager`, `/etc/rc.d` links, `ps`/`pidof vpnmand`, `pidof xray` | Init absent, no links, no process. **PASS** |
| Ubus | `ubus list` filtered for vpnmanager | No vpnmanager objects. **PASS** |
| Xray/listeners | `ps`, `netstat -lntup` for 18081/18085/vpnmand/xray | No process or listener. **PASS** |
| nftables | `nft list tables`, `nft list table inet vpnmanager`, `nft list ruleset` filtered for vpnmanager, `inet fw4 input` admission check | Only `inet fw4` exists; no vpnmanager table/rule/admission match. **PASS** |
| Policy routing | `ip -4 rule show`; `ip -4 route show table 1000` | No table-1000 rule or route. **PASS** |
| Cron | Checked exact owned line, full crontab, temp files | Owned line absent; file empty; no temp files. **PASS** |
| LuCI integration | Checked payload paths and persistent reference search | Files absent; no vpnmanager text match in searched persistent locations. **PASS** |
| Persistent reference search | `grep -RIl -i` for `vpnmanager`, `vpn-manager`, `vpn_manager` across `/etc`, LuCI menu/ACL/view dirs, nftables includes, keep.d, APK package metadata and installed DB; name search in `/etc`, `/root`, `/var/log`, `/var/run`, `/tmp`, `/usr/share`, `/www`, `/lib/upgrade`, `/lib/apk/packages` | No matches; no vpnmanager-named files. **PASS** |
| Shared configuration | Hashes of firewall, dhcp, network, system, resolv.conf; Flow Offload UCI | Hashes unchanged; Flow Offload still absent/disabled. **PASS** |
| Management | SSH session; boot ID; `pidof`/init checks; listening ports 22/80/443; `ubus call system board`; local LuCI HTTP GET | SSH connected, boot ID unchanged, dropbear/uhttpd/rpcd/cron running, crond PID unchanged at 3672, ubus OK, local LuCI HTTP 200. **PASS** |

## 9. Remaining matches and unresolved ownership

- `/var/run/fw4.state` is a shared transient firewall state cache. It still contains a text reference to the removed include path `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft`. It is not a VPN Manager-owned file and contains no active owned rule. It was left untouched because this task excluded firewall reload/restart and shared firewall-state reset. A later normal firewall reload or reboot regenerates this cache from the current configuration, with the include absent. No persistent OpenWrt configuration contains a VPN Manager record.
- `/etc/crontabs/root` remains as an empty shared system file; this is expected and unrelated content is preserved.
- No unresolved VPN Manager ownership questions remain for the resources identified in the pre-cleanup inventory.

## 10. Failures and partial-cleanup conditions

- No cleanup operation failed or partially succeeded. `apk del vpnmanager` returned 0; all payload, data and runtime removals succeeded; the exact nftables rule deletion succeeded.
- One intermediate inspection script stopped after package purge because `set -e` met the expected nonzero `apk info -e vpnmanager` result. This was only a verification-script early exit; the package purge had already succeeded and all follow-up checks ran and passed. It had no router-side side effect.
- No cleanup failure or ambiguity remains.

## 11. Explicit non-change statement

No router reboot, network restart, firewall reload/restart, DNS change/restart, Flow Offload change, global conntrack flush, factory reset, VPN traffic test, new installation or script test was performed. No project install/remove script was used or modified. Only the authorized VPN Manager package, owned payload, owned data/logs/runtime/locks, exact owned cron line and exact owned admission rule were removed. No unrelated system configuration or user data was removed. New install/remove scripts were not tested and Phase 6 remains NOT ACCEPTED.
