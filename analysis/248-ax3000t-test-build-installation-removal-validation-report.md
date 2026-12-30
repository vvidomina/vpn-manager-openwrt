# Task 248 — AX3000T Test Build Installation and Removal Validation

Date: 2026-12-30. Branch: `work`. Baseline: `583fe6a5c758b264bad80d329d0ce28bfd3468df` (`origin/work` at Stage A; Task 247 owner-accepted). `main` remained `4ce3471c5468049f7b92ef388629e0520783b4af` and was not changed. This task performed the read-only Stage A preflight only. No state-changing router operation was executed because explicit owner permission naming the operations in Task 248 §7 could not be established.

## 1. Status

- **Implemented:** no new implementation changes. Current `work` baseline (Task 246 + Task 247) was used unchanged.
- **Host-tested:** Task 247 lifecycle suite evidence (`RESULT pass=336 fail=0 blocked=0`, WSL2 dash) applies unchanged; no host suite was rerun because no script or test changed in Task 248.
- **Built:** existing Task 246 ARM64 Test Build artifact verified and reused; no rebuild was performed because payload source and build inputs are unchanged.
- **Hardware-tested:** read-only Stage A preflight passed on AX3000T. Stages B–E were **not executed** (blocked by missing named owner permission); no installation, removal, reinstall, full removal or firewall reload occurred.
- **Independently audited:** no.
- **Owner-accepted:** Task 248 not accepted (Task 247 is owner-accepted; Phase 6 remains **NOT ACCEPTED**).

**Verdict: NOT READY** — hardware validation was not completed because Stages B–E require explicit owner permission that is absent from the current instructions and conversation.

## 2. Permissions decision (stop before Stage B)

Task 248 §7 lists these state-changing operations as requiring explicit owner permission applicable to this workflow: first Test Build installation, ordinary Test Build removal, second Test Build installation, confirmed full removal, and the native firewall reload required by Task 247 when the owned admission effect is present. It states: “A task assignment or passing host test is not router-operation permission. If the applicable permission cannot be established from the current owner instructions/conversation, stop before that operation.”

The current task assignment names the desired workflow but does not grant the named per-operation permission. The only general owner line found in history (`работу на роутере разрешаю`, Task 246) was already treated as insufficient under `AGENTS.md` §6, which requires approval naming the operations and scope. No later owner message naming these Stage B–E operations was found. Therefore the task stopped after read-only Stage A, before any transfer directory creation or state-changing router command. This follows `AGENTS.md` §6 and §10 and Task 248 §5/§7.

No router state was changed: no files were transferred to the router; no install/remove/reload/start/stop/reboot/UCI/APK/DNS/routing/conntrack/traffic operation was performed; `/var/run/fw4.state` and `/etc/config/*` were read only; no service was started; no VPN was activated.

## 3. Stage A — read-only preflight results

Repository state (WSL2 repo `/home/user/work/vpn-manager-openwrt`, and local Windows workspace files matched `origin/work` content hashes):

| Check | Command / method | Result |
|---|---|---|
| Branch/HEAD/status | `git status --short --branch`, `git rev-parse HEAD`, `git rev-parse origin/work`, `git rev-parse main` | `work` at `583fe6a5c758b264bad80d329d0ce28bfd3468df`; clean tree; `origin/work` same; `main` `4ce3471c5468049f7b92ef388629e0520783b4af`; 0 tracked diffs; 0 untracked files |
| Payload source unchanged | `git diff --name-only b807b8d..HEAD -- cmd internal files packaging luci tools/build-test.sh tools/xray Makefile go.mod go.sum` | 0 files; no payload/build input changed since Task 246 build commit |
| Backup exists | `ls -l /home/user/work/vpn-manager-backups/task246-20261230/router-baseline-shared-and-inventory.tar.gz`, `gzip -t`, `sha256sum` | Present, 5204 bytes, mode 0600, gzip OK; SHA-256 `c888a8694ee8db9ca7339f5c198d56b98c23ffddb79602483d24bbf03a6d132c` — matches required value; not overwritten or recreated |

Existing Test Build artifact `build/task246` verified against the current approved payload:

- `BUILD_ID=20261230T180640Z-b807b8d`, `VERSION=0.2.0-lifecycle`, `SOURCE_COMMIT=b807b8d7e5c926a61ee2dbcdfabbf920dc52a870`, `GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`, `BUILT_AT=2026-12-30T18:06:43Z`.
- 17 payload files, 0 symlinks; `install-manifest.txt` has 17 entries; every artifact root file matched its manifest SHA-256 and mode.
- Immutable payload sources (init, logrotate, keep.d, defaults, nft include, ACL, menu) and all 7 LuCI views matched the manifest hashes in current `work`; built binary hashes: `vpnmand` `2f353aeaa9fc2e95ce9076c175c2a3e854bfd0159f6651558fef034450242890`, `xray` `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`, `vpmtestctl` `3ca53ed78c445056cb8c816a73801558a6bc4145b374cfd02f1ef6dd04739f08`; `xray` hash matches pinned `openwrt-arm64` entry in `tools/xray/manifest.json`.
- No rebuild was needed.

AX3000T read-only inspection (over existing SSH alias, exit status 0 for the inspection script):

| Baseline item | Observed result |
|---|---|
| Platform | `aarch64`; OpenWrt `25.12.6 r33311-981c978eff` |
| Packages | `apk info -e vpnmanager` rc 1; `apk info -e xray-core` rc 1 (both absent) |
| Managed roots | `/etc/vpnmanager`, `/etc/vpnmanager-test`, `/tmp/vpnmanager-test`, `/var/log/vpnmanager`, `/tmp/vpnmanager`, `/var/run/vpn-manager` all absent |
| Payload paths | All 17 payload paths absent |
| Autostart/cron | 0 `/etc/rc.d` links to VPN Manager; `/etc/crontabs/root` 0 bytes; exact logrotate line count 0; exact autoupdate marker line count 0 |
| Firewall/policy | `table inet vpnmanager` count 0; `vpnmanager:tproxy-input` occurrence in `inet fw4 input` count 0; no `90-vpnmanager-tproxy.nft` include; `fw4 check` rc 0 |
| Routing | `ip -4 rule show` lookup 1000 count 0; `ip -4 route show table 1000` lines 0 |
| Processes/lock/listener | `vpnmand` PIDs 0; `xray` PIDs 0; `/var/run/vpn-manager/xray.lock` absent; listener port 18081 count 0 |
| Flow Offload | `uci -q get firewall.@defaults[0].flow_offloading` unset; `flow_offloading_hw` unset; `/etc/config/firewall` lines matching `flow_offloading\|flowtable` count 0 — disabled/absent |
| Shared config hashes | firewall `8facf175...06e`, network `bbe52b60...2ba4`, dhcp `024d98b7...9744`, system `637af637...3bba`, crontab `e3b0c442...b855` (empty), `/var/run/fw4.state` `de9f2a4a...eee6` — all match the Task 246 backup/report baseline |
| Management access | SSH session works; `ubus call system board` rc 0; `dropbear`, `uhttpd`, `rpcd`, `crond` running; local HTTP root returned 200 |

These observations reconcile with Task 239 (clean state) and Task 246 (absent package/payload/data, passive stale `fw4.state`, working management access); current router state was verified directly, not assumed from history.

## 4. Stages B–E — not executed

All state-changing stages remain unexecuted and require explicit owner permission naming the operation(s):

- **Stage B — first installation:** not executed (`tools/test-install.sh` not transferred or run).
- **Stage C — ordinary removal:** not executed (`tools/test-remove.sh` not run); user data preservation on hardware was not tested. At Stage A `/etc/vpnmanager` and all other user-data roots were absent, so there was no actual user data to preserve; no synthetic product data was created.
- **Stage D — second installation:** not executed.
- **Stage E — confirmed full removal:** not executed; target native `fw4 check`/`fw4 reload`, post-reload exact-rule absence, failure/retry behavior and final clean-state verification remain unverified on hardware. Task 247 host stub evidence is not target proof.

No transfer directory `/tmp/task246-run` was created on the router. No firewall reload/restart, reboot, UCI/firewall/routing/DNS/conntrack change, APK/IPK operation, service start, VPN activation or traffic test was performed. No final post-removal clean-state check was performed because no removal was authorized or executed.

## 5. Files changed

- `analysis/248-ax3000t-test-build-installation-removal-validation-report.md` — this report.
- `ROADMAP.md` — minimal Task 248 status entry.

No product source, lifecycle scripts, tests, `tools/build-test.sh`, `AGENTS.md`, backup archive or `main` were changed.

## 6. Remaining limitations and next step

To complete Task 248, the owner must give explicit permission naming the state-changing operations for this workflow (first Test Build installation, ordinary removal, second installation, confirmed full removal, and the native firewall reload required by Task 247 when include or owned admission rule is present). After permission is recorded, repeat Stage A preflight (verify baseline/backup/artifact are still unchanged), then execute Stages B–E in order with the designated scripts and record commands, exit statuses, data-preservation evidence, firewall reload evidence, final clean-state and management-access checks. Phase 6 remains **NOT ACCEPTED**.
