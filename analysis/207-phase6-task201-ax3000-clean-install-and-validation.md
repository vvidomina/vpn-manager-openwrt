# Task 201 — Clean Reinstallation and AX3000T Validation

Date: 2026-12-24. Branch: `work`. Starting `work` HEAD: `c0e18ff633bdde4e30891ee05a86623a2a6d80ff`. `main` remained `4ce3471c5468049f7b92ef388629e0520783b4af` (unchanged). Protected untracked `.wsl_tmp_config` and `task77-documentation-corrections.patch` were preserved. The final `work` commit is the commit containing this report; not merged into `main`.

## 1. Scope and result

Stage A (clean removal, Task 200 build installation and basic startup) is complete. Stage B was not started because Task 201 requires the owner to add a server through LuCI and explicitly authorize continuation.

**Overall Task 201 verdict: IN PROGRESS — Stage A PASS, mandatory owner pause; Stage B NOT TESTED.**

No production TPROXY traffic, packet-path, failure-injection or target lifecycle testing was performed. No server credentials were added, imported or reproduced.

## 2. Target and starting state (A1)

Target verified before any change:

- Xiaomi AX3000T, OpenWrt `25.12.6` (`r33311-981c978eff`), `mediatek/filogic`, `aarch64_cortex-a53`, Linux kernel `6.12.112`.
- Installed related packages: `firewall4-2025.03.17~b6e51575-r2`, `logrotate-3.22.0-r1`. No `vpnmanager` APK and no `xray-core` APK were installed; the previous installation was a Test Build.
- Previous Test Build: build `20261221T045848Z-5a92ce4`, version `0.2.0-lifecycle`, manifest `build_sha256` `57a5f172843fa60c25754df1a881f41ff5539dfa6ecbced81a35e52b4e3573db`, 16 payload files. Installed `/usr/bin/xray` SHA-256 `1d2987a9…` matched pinned Xray v26.11.9; `/usr/sbin/vpnmand` was running as PID `31917`; no Xray process was running.
- No VPN Manager policy state existed: only `table inet fw4`; no project mark/table/TPROXY rule; `ip -4 rule` only `local`/`main`/`default`; routing table `1000` absent.
- Flow Offload was enabled at baseline: UCI `flow_offloading='1'`, `flow_offloading_hw='1'`; runtime `flowtable ft` with `flags offload` was present. `fw4` INPUT policy was `drop`.
- Ordinary WAN connectivity worked (`ping 1.1.1.1` succeeded); default route via `pppoe-wan` was present; conntrack count was `280` (not flushed or deleted).
- Config hashes recorded: `/etc/config/firewall` `552ad5f7…`, `/etc/config/dhcp` `024d98b7…`, `/etc/config/network` `bbe52b60…`, `/etc/config/system` `637af637…`.

Backup created outside package-owned directories before removal:

- `/root/task201-backup-20261224/` (mode `0700`), containing `etc-vpnmanager.tar.gz` (mode `0600`, SHA-256 `920b6b0fbe1e88969a9b4f2fcca8f30dc1e78b45a0c005e634aa084a8c2520a8`), the old Test Build `manifest.json` (mode `0600`, SHA-256 `b9f6ec779c30b70536fbf0ae5bdbf6219b11e01717df072f8530559b69f8556d`), and a diagnostic `baseline.txt` (mode `0600`, SHA-256 `92b37f8defcd08bc22d22f24658801e99d1c8ec76776b948184e73b84526cd39`).
- The backup includes the old VPN Manager configuration and state for recovery/comparison only. It was not restored into the clean installation. It remains on the router; no secret was written to reports or logs.

## 3. Safe stop and removal (A2–A3)

- The old service was stopped and disabled through its installed init script. `vpnmand` PID `31917` exited; `pidof xray` was empty; the Xray lock was free; `enabled`/`running` both returned non-zero.
- No VPN Manager policy remained after stop: only `table inet fw4`, no project rule/mark/table, no project `ip rule`, no routing table `1000`; WAN ping still succeeded.
- Full removal used the Task 201 Test Build remover (`test-remove.sh --all --confirm-delete-data`) after a dry-run that listed exactly the owned roots and 16 payload files. It removed the manifest payload, the six managed roots (`/etc/vpnmanager`, `/etc/vpnmanager-test`, `/tmp/vpnmanager-test`, `/var/log/vpnmanager`, `/tmp/vpnmanager`, `/var/run/vpn-manager`), rc.d links and the owned logrotate crontab line.
- Residual cleanup after the remover: three empty directories positively identified as VPN Manager-owned (`/usr/share/vpnmanager/defaults`, `/usr/share/vpnmanager`, and previously removed empty `/usr/libexec/vpnmanager`/view directory) were removed with `rmdir`; one stale VPN Manager-owned autoupdate crontab line (`/usr/bin/vpnmand -autoupdate … # vpnmanager-autoupdate`) was removed while preserving the file and every unrelated line. The resulting `/etc/crontabs/root` is empty (system file kept). No broad wildcard deletion was used.
- Removal verification: no VPN Manager payload, manifest, root, directory, ubus object or process remained; no APK package was installed; `/etc/config/{firewall,dhcp,network,system}` hashes matched baseline; firewall table/flowtable and WAN connectivity were unchanged; conntrack count was `220` (continued).

## 4. Build verification and installation (A4)

Exact Task 200 source `c0e18ff633bdde4e30891ee05a86623a2a6d80ff` was synced to the WSL2 repository by Git fast-forward and built there with the pinned Xray binary:

- Build command: `OUT=build/task201-c0e18ff XRAY_BIN=/home/user/work/task78-work/build/openwrt-arm64/xray VERSION=0.2.0-task200 sh tools/build-test.sh`
- Lay out: `/home/user/work/vpn-manager-openwrt/build/task201-c0e18ff`
- Build id: `20261224T124328Z-c0e18ff`; version label `0.2.0-task200`; `SOURCE_COMMIT=c0e18ff633bdde4e30891ee05a86623a2a6d80ff`; `GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`.
- `install-manifest.txt` SHA-256: `e37c4d154f8c1e495c0fc0f2d941837069ebeeacb4cf98595ca059f7a99af4c8`; installer-computed `build_sha256`: `6ac07fd5ade5f7efbdae740d6ab6c3d25cdbea282799c58da6e68371abc0b933`.
- Payload: 17 ordinary files, all arm64/aarch64 static ELF where executable, modes checked against the Test Build allowlist.
- Key SHA-256 values: `/usr/sbin/vpnmand` `29ec1e213d86dd55f02a64770f1780062fc053f1ec9bef59283011a3a6bfaa59`; `/usr/libexec/vpnmanager/vpmtestctl` `c2c8e8f64bdccb8241a79c6619101896c79ecf0ce807432ce4fbec2f4750fc83`; `/usr/bin/xray` `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`; packaged firewall4 admission file `93067419ab56af05b0d5d42ffe245f77089e66e45b7ea0d611f9ea35d42cc9be`; `/www/luci-static/resources/view/vpnmanager/overview.js` `9ac53746cd1d60ecb896f91e8d867fda04c8086b32a0a5226de0d7471a51675e`.
- `xray version` on target: `Xray 26.11.9 (Xray, Penetrates Everything.) Custom (go1.27.4 linux/arm64)`.
- Installation used the verified Test Build installer (`test-install.sh`) with `VPNM_TEST_HELPER` pointing at the build's manifest helper; installer reported success, manifest status `installed`, all installed hashes matched the manifest, and autostart was not enabled. No APK was built or installed, matching the previous installation method and the existing test-install/test-remove workflow.

## 5. Initial startup and health (A5)

- `/etc/init.d/vpnmanager start` succeeded; procd started one `/usr/sbin/vpnmand` (PID `8975`) and it remained running. `/etc/init.d/vpnmanager running` returned `0`; `enabled` returned non-zero and no `/etc/rc.d/*vpn*` autostart link was created. No Xray process was started.
- Log: `/var/log/vpnmanager/vpnmanager.log` shows healthy start, `intent=disabled: xray is not started`, state `DISABLED_BY_USER`, 13 ubus objects registered; no error/fail/panic lines.
- Fresh state was created by the daemon, not restored from backup: `/etc/vpnmanager/settings.json` and `/etc/vpnmanager/profiles.json` only at startup; a later read-only device discovery call created `/etc/vpnmanager/devices.json`. No server, subscription or old configuration was imported. Servers list is empty (`total: 0`); profiles contain only the built-in `Restricted` and `Default`; subscriptions list is empty.
- RPC/API verification used a temporary rpcd session created over SSH and destroyed afterwards. `session.access` returned `true`; `vpnmanager status` returned `state: DISABLED_BY_USER`, `reason: intent=disabled`, `config: Saved`, `process.running: false`, `observability.engine_down: true`, and `flow_offload: {warning: true, software: enabled, hardware: enabled}`. Without a SID and after session destruction the API returned `VM_ERR_FORBIDDEN`. All 13 `vpnmanager*` ubus objects were registered.
- LuCI: unauthenticated `/cgi-bin/luci/` returned the expected login-required `403`; static `overview.js` returned `200`. A headless Chrome check with a temporary read-only authenticated `sysauth_http` session loaded `/cgi-bin/luci/admin/services/vpnmanager/overview` with HTTP `200`, no login form, no console/page errors and no failed requests; the temporary session was destroyed.
- Dashboard observations (screenshot checked): status `DISABLED_BY_USER`, Xray `остановлен`, applied configuration `нет; Xray не запущен`, observation `процесс Xray не запущен`, Flow Offload (software) `включено`, Flow Offload (hardware) `включено`, warning `Обнаружена несовместимость Flow Offload`, and the explicit manual remediation instruction were displayed. No literal `null`/`undefined` appeared.
- Non-critical UI observation: the "При недоступности серверов" section shows the honest warning `Настройки недоступны: VM_ERR_UNSUPPORTED: vpnmanager.config get: engine is not available` while Xray is stopped/no server is configured; the section disables the unavailable control and does not claim success. No page exception occurred.
- Network/policy health: no VPN Manager nft table, mark, TPROXY rule or listener on port `18081`; only `table inet fw4`; `ip -4 rule` unchanged; no routing table `1000`; no Xray process. Flow Offload was not modified: UCI remains `1/1` and runtime `flowtable ft flags offload` is present. `/etc/config/{firewall,dhcp,network,system}` hashes still match baseline. `fw4 check` passed and automatically included the packaged `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft`; the running fw4 ruleset was intentionally not reloaded in Stage A, so activation of that admitted rule remains for Stage B B3.
- WAN connectivity remained intact (`ping 1.1.1.1` succeeded, 0% loss). Conntrack count was `250` at final check (continued; never flushed/deleted). Router uptime was unchanged; no reboot, networking restart, UCI Flow Offload change, firewall reload or unrelated service change was performed.
- Resource observation at final check: `vpnmand` RSS `14,916 kB`, 8 threads.

## 6. Mandatory owner pause

Stage A is complete. No Stage B action was performed, no production TPROXY traffic was tested, and no server was added by the agent.

**"Stage A completed. VPN Manager is installed and basic startup has been checked. Waiting for the owner to add a server through LuCI and explicitly authorize continuation."**

Before Stage B, the owner must add and save a server through LuCI, review the configuration, and explicitly confirm continuation. Flow Offload is currently enabled (`1/1`). D-54 requires both Flow Offload settings to be disabled manually by the owner before Apply can succeed; VPN Manager must refuse Apply while either is enabled or unknown and must never change these settings itself.

## 7. Stage B — NOT TESTED (awaiting explicit owner confirmation)

All Stage B items remain **NOT TESTED**:

- B1 server/Xray readiness, daemon-spawned Xray, production `pidfd_getfd` readiness on AX3000T: NOT TESTED.
- B2 D-54 target gate (enabled/unknown refusal, both-disabled proceed): NOT TESTED.
- B3 firewall4 admission active runtime and ordering on target: NOT TESTED (packaged file installed and `fw4 check` passed; running ruleset not reloaded).
- B4 real packet-path tests with OnePlus 15 only (TCP/UDP TPROXY, original destination, fail-closed, Always DIRECT, DNS exclusion, UDP policy/allowlist, router-originated exclusion): NOT TESTED.
- B5 lifecycle/recovery tests: NOT TESTED.
- B6 LuCI target verification beyond basic Stage A Dashboard health: NOT TESTED.

## 8. Findings

- **Critical:** none.
- **Major:** none.
- **Minor (observation, no fix required for Stage A):** with no server/Xray, the Dashboard's server-failure-configuration section displays the honest `vpnmanager.config get: engine is not available` warning; functionality and status remain accurate and the page has no exceptions.
- **Minor (observation, pre-existing version-label nuance):** the build/manifest label is `0.2.0-task200` while the runtime log reports `version=0.2.0-r3`; installed binary SHA-256 matches the Task 200 manifest, so build identity is proven by hash.
- **Minor (scope note):** the packaged firewall4 admission file is installed and passes `fw4 check`, but the running `inet fw4` ruleset was not reloaded in Stage A; B3 must verify the active rule after Stage B authorization.
- **Mandatory fixes:** none in Stage A.

## 9. Cleanup and retained state

- Temporary remote `/tmp/task201-stage`, `/tmp/task201-tools`, local transfer files, temporary browser script/output and temporary rpcd sessions were removed; no temporary test files remain on the router.
- Backup `/root/task201-backup-20261224/` is intentionally retained for recovery/comparison only and is not restored automatically.
- Final router state: Task 200 Test Build installed, one healthy `vpnmand` PID `8975`, no Xray, no policy interception, Flow Offload unchanged `1/1` and live, WAN/LAN connectivity intact, autostart disabled.

## 10. Final decision

- **Stage A: PASS.**
- **Stage B: NOT TESTED — BLOCKED pending owner server configuration and explicit continuation authorization.**
- **Overall Task 201: IN PROGRESS (mandatory owner pause).** Stage B completion, owner acceptance and any merge into `main` remain separate decisions.
