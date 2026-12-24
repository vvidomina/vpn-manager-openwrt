# Task 201 — Clean Reinstallation and AX3000T Validation

Date: 2026-12-24. Branch: `work`. Starting `work` HEAD: `c0e18ff633bdde4e30891ee05a86623a2a6d80ff`. `main` remained `4ce3471c5468049f7b92ef388629e0520783b4af` (unchanged). Protected untracked `.wsl_tmp_config` and `task77-documentation-corrections.patch` were preserved. The final `work` commit is the commit containing this report; not merged into `main`.

## 1. Scope and result

Stage A (clean removal, Task 200 build installation and basic startup) is complete. After the owner added a server through LuCI, disabled Flow Offload manually and explicitly authorized continuation, Stage B (readiness, D-54, firewall4, real packet path, lifecycle/recovery and LuCI) was executed on the target.

Two production integration defects were found before traffic activation and fixed on `work` in commit `733e60345bf1dc98ee559226496b7e6b7b5cf0e2`: the policy runtime wrapper hid the engine config API, and the saved UDP allowlist was never passed into Policy Manager. A corrected Test Build from that commit was installed without deleting `/etc/vpnmanager` and all Stage B checks below were run on it.

**Overall Task 201 verdict: PASS WITH LIMITATIONS — Stage A PASS; Stage B tested paths PASS; D-54 enabled/unknown refusal, readiness refusal variants and firewall4 refusal variants remain NOT TESTED on target; one open Major contract discrepancy (D-22/D-26 `direct_on_failure=true` after unexpected Xray exit) requires owner decision. Not merged into `main`.**

No server credentials were added, imported or reproduced. No secret was written to reports or logs.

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
- Stage A observation: the "При недоступности серверов" section showed `VM_ERR_UNSUPPORTED: vpnmanager.config get: engine is not available` while no engine runtime/config surface was exposed. Stage B later confirmed this was a production wrapper defect, not an absent engine; it is fixed and the section now loads.
- Network/policy health: no VPN Manager nft table, mark, TPROXY rule or listener on port `18081`; only `table inet fw4`; `ip -4 rule` unchanged; no routing table `1000`; no Xray process. Flow Offload was not modified: UCI remains `1/1` and runtime `flowtable ft flags offload` is present. `/etc/config/{firewall,dhcp,network,system}` hashes still match baseline. `fw4 check` passed and automatically included the packaged `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft`; the running fw4 ruleset was intentionally not reloaded in Stage A, so activation of that admitted rule remained for Stage B B3.
- WAN connectivity remained intact (`ping 1.1.1.1` succeeded, 0% loss). Conntrack count was `250` at final check (continued; never flushed/deleted). Router uptime was unchanged; no reboot, networking restart, UCI Flow Offload change, firewall reload or unrelated service change was performed.
- Resource observation at final check: `vpnmand` RSS `14,916 kB`, 8 threads.

## 6. Owner pause and Stage B authorization

Stage A ended at the mandatory owner pause. The owner then added a subscription through LuCI with 3 servers (VLESS REALITY TCP, VLESS XHTTP, Hysteria2), manually disabled both Flow Offload settings, and explicitly authorized Stage B. The owner later connected a Samsung `SM-A500F` (Android 11) over USB debugging and explicitly directed the controlled tests to that device. The connected Samsung was used as the controlled test client after that instruction; the original OnePlus 15 was returned to `always_direct` for the controlled tests. No other household device was used as a test source.

## 7. Stage B results

### 7.1 Pre-activation gap and mandatory fix

Before enabling production capture, the target API showed:

- `vpnmanager.config get` returned `VM_ERR_UNSUPPORTED: engine is not available` even with the engine available; the Dashboard "При недоступности серверов" section could not load or save its setting. Cause: `policyRuntime` embedded `api.Runtime`, which hid the engine's `ConfigRuntime` methods.
- `vpnmanager.policy set_udp` returned `VM_ERR_UNSUPPORTED` (documented Task 200 scope note). More importantly, `config.set` accepted only `direct_on_failure`, and `policy.Coordinator.Apply` built `Desired` without the saved UDP allowlist. Thus an allowlisted UDP port was never passed to Policy Manager and all UDP would remain DIRECT.

Both were fixed in commit `733e60345bf1dc98ee559226496b7e6b7b5cf0e2` on `work`: pass `ConfigRuntime` methods through `policyRuntime`; pass saved UDP allowlist ranges from `settings.json` into `Coordinator` with refusal on resolver error; accept validated `udp.allowlist` entries (`from`/`to` or `port`) in `vpnmanager.config.set`. Focused tests passed: `go test ./internal/api ./internal/policy ./cmd/vpnmand -run 'TestConfigSetUDPAllowlist|TestConfigGetSetAndValidate|TestConfigSetRejectsBadInputAndConflicts|TestPolicyRuntime|TestCoordinatorLifecycleAndReadiness' -count=1`.

Corrected Test Build installed over the Stage A build using normal Test Build removal (data preserved) and verified installation:

- Build id `20261224T130844Z-733e603`; version `0.2.0-task201-fix1`; `SOURCE_COMMIT=733e60345bf1dc98ee559226496b7e6b7b5cf0e2`; `build_sha256=d6e7fdf8af82f9750b349521e2167e27c21625fb46ab5af4fe3927fd1d1b8654`; 17 payload files.
- Installed `/usr/sbin/vpnmand` SHA-256 `f70db84bdff5ca011b59edfb6fba92aeac87c08a9e6a71c3f5ebe1c7740dfa18`; `/usr/bin/xray` unchanged `1d2987a9…`; firewall4 admission file unchanged `93067419…`; manifest status `installed`; `/etc/vpnmanager/settings.json` preserved.
- `vpnmand` started as PID `13130`; autostart remained disabled; after the fix `vpnmanager.config get` returned revision `455562921` and settings, and the Dashboard config section loaded.

### 7.2 B1 — Server and Xray readiness: PASS (production gate; direct syscall recheck limitation)

- Owner server list had 3 enabled servers in one subscription; profiles were built-in `prf_default` and `prf_restricted`, assignments empty. Enable selected `srv_a78a8c8e141e` with `prf_default`.
- Enable operation completed; Xray was started by the implemented `ProcessManager` (`xray started ... pid=... config=/tmp/vpnmanager/.xray-...json`, `engine started from a validated configuration ... durable=true`). Status showed `process.running: true`, `selection.application_state: applied`, applied profile `prf_default`, 3 servers, `observability.state: ok`, 3 servers alive/fresh.
- Generated Xray config contained exactly one inbound: `tag: tproxy-in`, `listen: 0.0.0.0`, `port: 18081`, `protocol: dokodemo-door`, `followRedirect: true`, `network: tcp,udp`, `sockopt.tproxy: tproxy`. Target `netstat` showed both `tcp :::18081` and `udp :::18081` owned by the same Xray PID; `/proc/net/tcp6` and `/proc/net/udp6` showed the listening sockets.
- Policy Apply completed only after the coordinator's fresh readiness validation; the applied `inet vpnmanager` table carried policy generation comments and the follow/Always DIRECT sets. The daemon's readiness check verifies PID identity, process start time, active config hash/generation, TCP and UDP sockets and `IP_TRANSPARENT`; Apply acceptance is evidence that this gate passed on target. Independently re-reading `IP_TRANSPARENT` via a separate target helper was not available, so that individual flag was not re-read outside the daemon; the code check and WSL2 namespace tests remain the direct `IP_TRANSPARENT` evidence.
- Unknown/stale/partial/contradictory readiness refusal is covered by Task 200 host/namespace tests but was not induced on target: **NOT TESTED**.
- Unexpected Xray loss invalidated readiness and produced `DEGRADED/ENGINE_DOWN` with `process.running: false`; recovery required an explicit enable and produced a new Xray PID and policy generation (see B5).

### 7.3 B2 — Flow Offload gate (D-54): PARTIAL

- Status and Dashboard reported Software Flow Offload `disabled` and Hardware Flow Offload `disabled` separately, `warning: false`; runtime `nft list flowtables` contained only the empty `table inet fw4 {}`. UCI Flow Offload options were absent (owner-disabled).
- Both disabled allowed the capability check and Apply to proceed: PASS (repeated successful enable operations; policy applied; traffic tests passed).
- VPN Manager did not modify Flow Offload: PASS. UCI options stayed absent, no flowtable appeared, and no Flow Offload change was made by the agent.
- Enabled refusal and unknown refusal on target: **NOT TESTED**. Both Flow Offload settings were already manually disabled by the owner, and Task 201/D-54 forbid the agent from changing Flow Offload; inducing enabled or unknown state would require changing OpenWrt settings or breaking probes. Task 200 host/fake tests for enabled/unknown refusal remain retained evidence, not target verification.
- Dashboard disabled-state display was verified in B6; the enabled warning/remediation wording was verified in Stage A; unknown-state handling on target is **NOT TESTED**.

### 7.4 B3 — firewall4 admission: PASS for active admission; refusal variants NOT TESTED

- Installed extension file `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft` SHA-256 `93067419ab56af05b0d5d42ffe245f77089e66e45b7ea0d611f9ea35d42cc9be`.
- Active runtime `inet fw4` `input` chain had policy `drop`; the exact rule was at line 5, before conntrack, syn-flood, `input_lan` and `input_wan` jumps:
  `meta mark 0x00001000 iifname "br-lan" meta l4proto { tcp, udp } accept comment "vpnmanager:tproxy-input"`.
- The rule is restricted to ingress `br-lan`, mark `0x00001000`, and TCP/UDP only; no broad port exception or unrelated admission was introduced. `inet fw4` was not reloaded or edited; `/etc/config/firewall` SHA-256 stayed `8facf175…` (baseline matched).
- Missing, modified, late or ineffective admission refusal is covered by existing host/fake tests but was not induced on target: **NOT TESTED** (the test would require removing/altering firewall admission in the running ruleset, outside safe/authorized changes).

### 7.5 B4 — Real packet path: PASS for tested paths

Controlled tests used the USB-debuggable Samsung `SM-A500F` after the owner explicitly directed tests to it. OnePlus 15 and all other managed devices were set to `always_direct` before the controlled tests; the test client was the only `follow` device. Low-volume destinations were used.

1. **TCP TPROXY — PASS.** From the Samsung client, `curl https://api.ipify.org` returned the proxy server egress address, not the router WAN egress address (obtained by router-originated fetch; value not reproduced here). Xray access log recorded `from <test-client>:<port> accepted tcp:<destination-ip>:443 [tproxy-in -> srv-srv-a78a8c8e141e]`. `curl http://neverssl.com/` returned HTTP 200 and Xray logged `accepted tcp:100.20.100.155:80` via the same outbound. Conntrack showed the test client's connection NATed through the WAN to the proxy server path, while direct router-originated egress stayed WAN.
2. **UDP TPROXY — PASS.** With UDP allowlist `{3478}`, a controlled STUN binding request from the Samsung client to `162.159.207.0:3478` received a valid Binding Success response (`0x0101`, magic cookie `0x2112a442`), and the mapped address was the proxy egress address, not WAN egress. Xray access log recorded `accepted udp:162.159.207.0:3478 [tproxy-in -> srv-srv-a78a8c8e141e]`; conntrack showed the reply delivered to the client. Passive phone traffic also logged `udp:...:443` through `tproxy-in`.
3. **Original destination IP and port — PASS.** Xray access log preserved TCP destination ports `443`, `80`, `5222`, `5228` and UDP destination `162.159.207.0:3478` / `...:443`; no destination rewrite to the listener was used. The STUN reply reached the client with the proxy's external mapped address.
4. **PROXY fail-closed when Xray is unavailable — PASS (per Task 201 acceptance).** With policy generation active, Xray was killed with `SIGKILL`. The daemon logged `xray exited unexpectedly; no automatic restart` and status became `DEGRADED` (`DEGRADED/ENGINE_DOWN`, process running false). The `inet vpnmanager` table remained with both terminal `drop` rules, mark rule and table `1000` local route. From the Samsung client, HTTPS `api.ipify.org` and HTTP `http://1.1.1.1/` timed out (`curl` exit 28 / `http=000`), no new Xray access entry appeared, and no direct WAN conntrack flow to the controlled destination appeared. DNS resolution still worked (direct port 53 exclusion). No PROXY-intended traffic reached WAN directly.
5. **Always DIRECT bypass — PASS.** With all 13 managed devices in `always_direct` and a fresh policy generation, Samsung `curl https://api.ipify.org` returned the router WAN egress address (value not reproduced here), HTTP `neverssl.com` returned 200, no new Xray access entries for the client appeared, and conntrack showed direct WAN NAT to the WAN egress address. The test client was returned to `follow` after this test.
6. **DNS exclusion — PASS.** With policy active, controlled UDP DNS to `1.1.1.1:53` returned a valid DNS response, TCP `1.1.1.1:53` connected, and conntrack showed direct WAN NAT for both port 53 flows; Xray access log contained no `:53` entries. Runtime nftables prerouting had `udp dport 53 return` and `tcp dport 53 return` before TPROXY. DNS resolution also remained available while Xray was failed closed. No DNS Manager or router-global DNS policy was introduced.
7. **UDP policy and allowlist — PASS.** With allowlist empty / port `3478` not allowlisted, controlled UDP STUN to `162.159.207.0:3478` went DIRECT (valid response with WAN mapped address, no Xray access entry, conntrack WAN NAT). After adding `3478` to the saved allowlist, the same request was accepted by `tproxy-in` and returned the proxy mapped address. With `{443}` allowlist, nft `udp_allow` contained `443`; with `{443,3478}` it contained both. Non-allowlisted UDP default DIRECT and allowlisted UDP tunnelling both verified.
8. **Router-originated traffic — PASS (TCP; UDP not separately packet-tested).** Router-originated `wget https://api.ipify.org` returned the router WAN egress address (value not reproduced here); no new Xray access source appeared (only the test client sources), even though a proxy inbound was active. The policy PREROUTING hook is restricted to `iifname "br-lan"` and has no OUTPUT chain, so router-originated traffic is not intercepted; router-originated UDP was not separately packet-tested on target.

Test-isolation note: during the first policy generation after the Stage A snapshot, a newly appeared Samsung device record was not yet in the `always_direct` set and was briefly captured by the default `follow` behaviour before it was explicitly identified and isolated. The owner then authorized this Samsung as the test device. No connectivity failure or harm was observed; all 13 device modes were restored to `follow` at cleanup. This is a test-isolation limitation (the device list changed after the snapshot), not a claim that only OnePlus generated traffic during that interval.

### 7.6 B5 — Lifecycle and recovery: PASS for tested paths

- **Planned disable removes interception before Xray stops — PASS.** Repeated `vpnmanager.disable` operations completed; immediately after disable, `pidof xray` was empty, `inet vpnmanager` was absent, mark rule count was 0, routing table `1000` was absent, and WAN ping worked. The code path removes Policy first, then stops Xray; target state confirms no interception without a listener.
- **Apply failure rolls back safely — PASS.** After disabling, UDP allowlist was temporarily set to `{53}` (valid settings range but rejected by Policy Manager because DNS port 53 is excluded), then enable was attempted. Operation `op-12` ended `state: failed` with `VM_ERR_VALIDATION: policy.stage: DNS port 53 is excluded and cannot be allowlisted`. The daemon stopped the newly started Xray, created no policy table or routing state, returned to `DISABLED_BY_USER` with `process.running: false`, and WAN ping succeeded. Settings were restored to the allowlist values and enable worked again.
- **Unexpected Xray termination / fail-closed / readiness revocation — PASS (with D-22/D-26 open discrepancy below).** `SIGKILL` of Xray left protective policy in place, blocked controlled client traffic, and produced `DEGRADED/ENGINE_DOWN` with process not running. No automatic Xray restart occurred. Readiness was not accepted for recovery without a new start.
- **Recovery after unexpected loss — PASS.** Explicit `vpnmanager.enable` after the kill started a new Xray PID, passed fresh readiness and applied policy generation 6; there was still exactly one `inet vpnmanager` table, one mark rule and one table `1000` route. Samsung HTTPS/HTTP traffic again returned the proxy egress address and Xray logged new accepted TCP entries. No stale duplicate state remained.
- **Repeated enable/disable — PASS.** The run performed multiple enable/disable cycles (operations `op-1` through `op-14`, including one expected failed enable). Final active checks showed one Xray process, one project nft table, one mark rule and one routing table; final disable left zero project tables/rules/marks.
- **Ownership-safe removal — PASS.** Disable removed only VPN Manager ownership comments/table, mark rule and table route; `inet fw4` admission rule, foreign firewall state and `/etc/config/*` hashes were unchanged; no `fw4` reload occurred. Existing host tests cover foreign-resource protection; target destructive foreign-resource mutation tests were not run.

**Open Major discrepancy (D-22/D-26):** `direct_on_failure` was `true` in the saved settings, yet after unexpected Xray `SIGKILL` the target kept the fail-closed policy and blocked VPN-intended traffic; it did not apply an explicit DIRECT fallback. This meets Task 201 B4/B5 wording ("does not send PROXY traffic directly to WAN" / "PROXY fail-closed"), but conflicts with the current AGENTS/decision wording that `direct_on_failure=true` applies explicit DIRECT fallback after unexpected Xray exit. The agent did not change this behavior in Task 201; owner decision is required on which contract is normative and whether a follow-up implementation task is needed.

### 7.7 B6 — LuCI on target: PASS for tested states; unknown/enabled Flow Offload states NOT TESTED

- Read-only temporary `sysauth_http` sessions were created over SSH, with the same read grants as Stage A, and destroyed afterwards.
- **Active state:** `/cgi-bin/luci/admin/services/vpnmanager/overview` loaded HTTP `200`, title `OpenWrt | VPN Manager`, no login form, no console errors, no page errors, no failed requests. Screenshot checked: daemon state `STARTING` with legacy reason `признаки S2–S6 в этапе 1 не наблюдаются (not_implemented)`; Xray process `запущен, PID 14759`; applied configuration `применена: профиль prf_default, серверов: 3`; Flow Offload rows `Flow Offload (программный) — выключено` and `Flow Offload (аппаратный) — выключено`; no Flow Offload warning. "При недоступности серверов" loaded with an enabled checkbox (saved `direct_on_failure=true`); no `Настройки недоступны`/config unsupported error. Profiles page HTTP `200`, showed `Default` and `Restricted`, no service errors.
- **Disabled state after cleanup:** overview HTTP `200`, state `DISABLED_BY_USER`, Xray `остановлен`, applied configuration `нет; Xray не запущен`, separate Flow Offload rows both `выключено`, no warning, config checkbox loaded, no console/page/failed-request errors. Profiles page HTTP `200`; no service errors.
- **Warnings/remediation/refusal:** enabled-Flow-Offload warning and manual remediation instruction were verified in Stage A when Flow Offload was enabled; current disabled state correctly shows no warning. Unknown-state display/remediation and D-54 apply refusal messages on target are **NOT TESTED** (Flow Offload cannot be changed by the agent under Task 201/D-54). The API Apply-failure message for an invalid UDP allowlist (`VM_ERR_VALIDATION`) was shown with failed operation state, no policy, stopped Xray and `DISABLED_BY_USER`, so there was no misleading success indication.
- **Observation (Minor):** overview displays daemon state `STARTING` with the stage-1 `S2–S6 ... not_implemented` reason while Xray is running and applied config is shown. This is the known core state model behavior; Xray/applied/observation rows are accurate, but the top-level daemon state text is not a useful active-state label.

### 7.8 Stage B items not performed / blocked

- B1 unknown/stale/partial/contradictory readiness refusal on target: **NOT TESTED** (host/namespace tests retained).
- B2 enabled and unknown Flow Offload refusal on target, unknown-state Dashboard handling: **NOT TESTED** (owner had already disabled Flow Offload; changing it is forbidden for the agent).
- B3 missing/modified/late/ineffective firewall4 admission refusal on target: **NOT TESTED** (would require altering running firewall admission).
- B4 router-originated UDP packet test: **NOT TESTED** (TCP router-originated tested; prering hook excludes non-`br-lan` and no OUTPUT chain).
- B5 destructive foreign-resource/ownership tests on target: **NOT TESTED** (host/fake tests retained).

## 8. Findings

- **Critical:** none.
- **Major (found and fixed in branch): config API hidden by policy runtime.** `policyRuntime` embedded `api.Runtime` and did not expose `GetConfig`/`SaveConfig`, so `vpnmanager.config get/set` returned `VM_ERR_UNSUPPORTED: engine is not available`; the Dashboard server-failure setting section could not load. Fixed in `733e603`; target re-verified config get/set and Dashboard checkbox.
- **Major (found and fixed in branch): UDP allowlist not wired to Policy Manager and not settable.** `Coordinator.Apply` never received `settings.json` `udp.allowlist`, and `config.set` rejected `udp`; allowlisted UDP would always stay DIRECT. Fixed in `733e603`; target re-verified direct non-allowlisted STUN vs proxied allowlisted STUN, policy set contents, and error refusal for port 53.
- **Major (open, requires owner decision): D-22/D-26 `direct_on_failure=true` vs observed fail-closed after unexpected Xray exit.** See §7.6. Not changed in Task 201 because Task 201 acceptance explicitly requires fail-closed no-direct-leak behavior and changing fallback policy is outside the stated scope.
- **Minor (observation): `STARTING` daemon state label** with stage-1 `not_implemented` reason while Xray is running/applied in Dashboard; Xray and applied config rows are accurate.
- **Minor (Task 200 documented limitation): `vpnmanager.policy status` and `vpnmanager.policy set_udp` remain `VM_ERR_UNSUPPORTED`.** UDP allowlist is now configured through `vpnmanager.config.set` (`udp.allowlist`), which is validated and passed to Policy Manager on the next explicit enable.
- **Minor (test isolation limitation):** a newly discovered Samsung device appeared after the initial device snapshot and was captured under default `follow` until explicitly isolated; owner then authorized it as the test device. All modes were restored to `follow`.
- **Minor (runtime state divergence):** `/etc/vpnmanager/devices.json` now contains 13 device records (including the newly discovered Samsung), while the pre-Stage-B backup had 12; all 13 modes are `follow`. Settings and system config hashes match baseline.
- **No remaining Critical or fixed-Major defect was observed in the tested paths.** The open Major contract discrepancy above still requires owner resolution before acceptance.

## 9. Cleanup and retained state

- Stage B backup `/root/task201-stageb-backup-20261224/` (mode `0700`): `etc-vpnmanager.tar.gz` (mode `0600`, SHA-256 `36d36b2e0856abf0dc6cc8768c5714d8a471b6044cd0df179346f99890b46dc9`), `baseline-sha256.txt` and `baseline-diagnostics.txt` (mode `0600`, SHA-256 `139d61c59655eb550b9edbab0766826d1a967cc708a2d397b6b9397c53907c87`). Retained for recovery/comparison only; not restored.
- Temporary remote `/tmp/task201-stage` and local staging/build-transfer files, browser scripts/screenshots, temporary control script and device-mode state were removed. Temporary rpcd sessions created for API/browser tests were destroyed; one existing session remained in the session list (not touched). No temporary test files remain on the router.
- Final target state: corrected Test Build `20261224T130844Z-733e603` installed (`manifest status installed`), `vpnmand` PID `13130` running, no Xray process, no `inet vpnmanager` table, no mark rule, no routing table `1000`. All 13 managed devices are restored to `follow`; `settings.json` hash matches baseline (`a10ca2f9…`, revision `455562921`, allowlist empty, intent disabled, direct_on_failure true). The 3 owner servers, subscription, built-in profiles and empty assignments remain.
- Flow Offload remains disabled as the owner left it (UCI options absent; `nft list flowtables` only empty `table inet fw4 {}`); VPN Manager did not modify it. UCI hashes for firewall/dhcp/network/system match baseline (`8facf175…`, `024d98b7…`, `bbe52b60…`, `637af637…`). Packaged admission file hash and the one active `vpnmanager:tproxy-input` rule remain; no `fw4` reload occurred.
- WAN ping succeeded (0% loss); conntrack count was `191` at final check, never flushed/deleted; no reboot and no unrelated service restart occurred. Backup `/root/task201-backup-20261224/` from Stage A remains as well.

## 10. Final decision

- **Stage A: PASS.**
- **Stage B: PASS WITH LIMITATIONS.** Tested readiness/Xray, both-disabled D-54 path, active firewall4 admission, TCP/UDP TPROXY, original destination, fail-closed, Always DIRECT, DNS exclusion, UDP policy/allowlist, router-originated TCP exclusion, lifecycle/recovery/rollback/repeated cycles and LuCI active/disabled states passed on the corrected Test Build. Limitations: D-54 enabled/unknown refusal, B1 readiness refusal variants, B3 admission refusal variants, B4 router-originated UDP packet test and B6 unknown-state handling are **NOT TESTED** on target; one open Major contract discrepancy (D-22/D-26) requires owner decision.
- **Overall Task 201: PASS WITH LIMITATIONS — owner review required before acceptance; no merge into `main` is authorized by this report.**
