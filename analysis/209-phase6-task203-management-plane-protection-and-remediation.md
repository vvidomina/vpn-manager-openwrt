# Task 203 — Router Management Lockout: Root Cause, Removal and Complete Offline Remediation

Date: 2026-12-24. Branch: `work`. Starting HEAD: `72a069355978e49070ac71ea8727af4f543ec78c`. Code commits: `c478112fda3f105ba77032a722f5666e511d6ff9` and `ca5d3a01fcac55c371adff31b715334833d475da` (documentation commit follows). `main` remained `4ce3471c5468049f7b92ef388629e0520783b4af`. Protected untracked `.wsl_tmp_config` and `task77-documentation-corrections.patch` were preserved.

## 1. Result

- Router access was restored by the owner's controlled power cycle. SSH and LuCI responded (`HTTP 200`), WAN/LAN connectivity worked, and no VPN Manager process or policy was active.
- The installed Task 202 Test Build was backed up and removed safely. No new VPN Manager build was installed or activated on AX3000T in Task 203.
- All three incidents were investigated. The two code root causes are fixed on `work`: missing router-local destination exclusion from client TPROXY, and component activation before API/ubus registration with persisted enabled intent.
- The corrected implementation is host/namespace verified only. Target validation of the corrected build, including a reboot test, is **NOT TESTED** because Task 203 explicitly prohibits installing/activating a new build and prohibits another reboot without separate owner authorization.
- Accepted router state: no VPN Manager executable, integration file, service, policy table, mark, IP rule or route remains. `/etc/vpnmanager` user data and all backups remain intact. Persisted `settings.json` still has `intent=enabled` and `direct_on_failure=true` because removal must not silently rewrite user settings; no installed VPN Manager component can act on it.

## 2. Immediate recovery and installed-build removal (Stage A)

### 2.1 Verified recovery state

After the controlled power cycle:

- SSH worked as root; LuCI root page returned `HTTP 200`.
- `vpnmand` and `xray` processes: none. `/etc/init.d/vpnmanager status`: `inactive`.
- `/etc/rc.d/` had no VPN Manager links; `/etc/init.d/vpnmanager enabled` returned `1` (not autostart-enabled).
- No `inet vpnmanager` table; `ip -4 rule` contained only default `local`/`main`/`default` rules.
- Flow Offload UCI options were absent; WAN ping to `95.55.24.1` succeeded; `br-lan` had `192.168.1.1/24`.
- `/etc/vpnmanager/settings.json` contained `"intent": "enabled"` and `"direct_on_failure": true`.
- A residual package-owned fw4 input admission rule was present in the runtime ruleset from the boot-time include file; it was accepted only marked TPROXY traffic and was not the interception cause.

### 2.2 Backup and integrity

New backup `/root/task203-backup-20261225/` (mode `0700`, root-only):

- `etc-vpnmanager.tar.gz` — SHA-256 `aa4ddcf2d37b1e9366bfc4721522d4c9c04215219003a230e398e4fe4f257c04`, 11 archive entries covering all `/etc/vpnmanager` data (settings, servers, subscriptions, profiles, devices, audit, backup, last-good, xray config).
- `manifest.json` (copy of installed manifest) — SHA-256 `4427cc360ab0938a79a9a1684e2faa0d267c7292abe4bb8c532ffb559fb21cc5`.
- `contents.txt` and `SHA256SUMS`; `sha256sum -c SHA256SUMS` verified both files `OK`.
- Existing backups `/root/task201-backup-20261224`, `/root/task201-stageb-backup-20261224`, `/root/task202-backup-20261224` were preserved.

### 2.3 Removed build and files

Installed manifest: build `20261224T144538Z-72a0693`, version `0.2.0-task202`, source `72a069355978e49070ac71ea8727af4f543ec78c`; `/usr/sbin/vpnmand` SHA-256 matched `54abdf5a…`; `/usr/bin/xray` matched pinned `1d2987a9…`.

The manifest-driven `tools/test-remove.sh` normal mode was first dry-run and then run. It verified ownership/SHA and removed only manifest payload:

- `/etc/init.d/vpnmanager`
- `/etc/logrotate.d/vpnmanager`
- `/lib/upgrade/keep.d/vpnmanager`
- `/usr/bin/xray`
- `/usr/libexec/vpnmanager/vpmtestctl`
- `/usr/sbin/vpnmand`
- `/usr/share/luci/menu.d/luci-app-vpnmanager.json`
- `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft`
- `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json`
- `/usr/share/vpnmanager/defaults/settings.json`
- `/www/luci-static/resources/view/vpnmanager/*.js` (7 files)

The tool removed the manifest `/etc/vpnmanager-test/manifest.json`, `/etc/vpnmanager-test`, `/tmp/vpnmanager`, `/var/log/vpnmanager`, `/var/run/vpn-manager`, the staging copy `/tmp/task203-tools`, and the exact VPN Manager logrotate cron line. Empty owned directories `/usr/libexec/vpnmanager`, `/usr/share/vpnmanager/defaults`, `/usr/share/vpnmanager`, `/www/luci-static/resources/view/vpnmanager` were removed with `rmdir`; no broad deletion was used. `/etc/vpnmanager` was preserved unchanged.

After file removal, a residual runtime `vpnmanager:tproxy-input` rule still existed in `inet fw4 input` because firewall4 had loaded it at boot. `fw4 check` succeeded and `fw4 reload` regenerated the firewall from unchanged configuration, removing only that now-missing package include. No firewall configuration file, Flow Offload setting, network setting, route, package or unrelated service was changed; no conntrack entry was flushed manually.

### 2.4 Verified clean final router state

- No `vpnmand` or `xray` process; `/etc/init.d/vpnmanager` absent; no `/etc/rc.d` link; no VPN Manager cron line.
- No VPN Manager executable/payload remains under `/usr`, `/etc`, `/lib`, `/www` except persistent `/etc/vpnmanager`.
- No `inet vpnmanager` table, no `vpnmanager:tproxy-input` fw4 rule, no project mark, no table 1000 rule/route; `ip -4 rule` has only defaults.
- `/etc/vpnmanager` data still present; all `/root/task20*` backups present.
- Flow Offload UCI options remain absent; WAN ping succeeds; SSH works; LuCI root page returns `HTTP 200`.
- No reboot, WAN/LAN restart or conntrack flush occurred after recovery during cleanup.

## 3. Incident timelines and root causes (Stages B–E)

### 3.1 Facts, observations and hypotheses

- **Observed facts:** active capture had no router-local destination rule; new LAN TCP to router SSH port 22 and HTTP port 80 produced TCP accept/empty close; Samsung SM-A500F PROXY traffic still worked; existing SSH sessions did not survive capture activation reliably; after power cycle no service/policy was active and SSH/LuCI worked; starting the daemon with persisted `intent=enabled` re-applied capture and locked out new SSH/LuCI; nohup is absent (`ash: nohup: not found`); `/usr/bin/setsid` exists and a detached test script survived SSH disconnect; `ubus list vpnmanager` returns exit code 4 when the object is absent; after the `setsid` recovery attempt the router remained locked.
- **Source-confirmed facts:** the pre-fix plan's prerouting chain began with `iifname != "br-lan" return`, then Always DIRECT/DNS/optional proxy guard and TPROXY; no local-destination match existed. `main` called `c.Start(ctx)` (which starts Xray, then Policy Manager `Apply`) before constructing API and registering the ubus transport. `procd` autostart was not enabled on the target (no rc.d link). `ubus list` fails when absent. `fw4 input` admission accepts only marked TPROXY traffic and runs after prerouting; it cannot prevent local packets from entering TPROXY.
- **Unproven hypothesis:** the exact reason the detached `setsid` recovery script did not call `disable` cannot be proven: its log was on the locked router and was lost on the next power cycle. Likely candidates are startup/API-readiness timing or the script not running as expected. It is not needed for the permanent fix, and no background helper is retained.

### 3.2 Incident 1 — interception of router-local LAN traffic

Root cause: Policy Manager's prerouting chain matched `iifname br-lan` and forwarded selected TCP (and allowlisted UDP) to the TPROXY chain without first excluding packets whose destination is a local router address. Linux delivers LAN traffic addressed to `192.168.1.1` through the local routing table; TPROXY intercepted it before local delivery, so TPROXY-delivered SSH/LuCI traffic went to the Xray listener/TPROXY path instead of the local services. An INPUT accept rule is insufficient because prerouting interception happens before INPUT and because unmarked intercepted packets are not admitted by the fw4 admission rule.

Scope: all router-local IPv4 destinations and local TCP/UDP services (SSH, LuCI, DNS/local daemons), not merely one port. Router-originated traffic is a separate path and was not the cause. D-53's router-originated DIRECT decision does not exclude LAN-to-router traffic.

Fix: add `fib daddr type local return` in the project prerouting chain before any set lookup or TPROXY, in both capture and DIRECT plans. `fib daddr type local` uses the kernel local route and matches all local addresses without exempting forwarded client destinations. Existing Always DIRECT, DNS/53, UDP default/allowlist and router-originated DIRECT behavior are unchanged. The rule is part of the atomic nft generation; post-Apply readback verifies its exact JSON expression. Missing, malformed or unsupported verification fails Apply; initial failure cleans the project table/routing, update failure restores the previously verified protected generation.

### 3.3 Incident 2 — persisted `intent=enabled` reactivation and API ordering

Observed autostart state: disabled. Therefore the first power cycle restored access because no service started automatically. The lockout returned when the daemon was started with persisted `intent=enabled`: `c.Start` ran Xray start and Policy Manager `Apply` before `api.New`, engine wiring and ubus object registration. Even if the API had been registered, the missing local-destination rule blocked SSH/LuCI; with the API registered only after `c.Start`, an administrator had no supported API path to disable during startup. If procd autostart were enabled, the same startup path would lock out administration at boot.

Fix: construct the API/engine and start ubus registration before `c.Start`; wait for ubus `Ready()` (registration of all objects). If ubus creation fails, registration is cancelled or does not become ready within the bounded startup wait, return before starting any component, so Xray and Policy Manager cannot activate interception. With registration ready, startup proceeds with the management bypass in the atomic generation. Operations remain refused by core until startup is ready; after ready an explicit disable is accepted. No sleep-based or SSH-race recovery is used.

### 3.4 Incident 3 — failed background recovery script

- First attempt used `nohup`; target BusyBox lacks it (`ash: nohup: not found`), so nothing ran.
- Second attempt used `/usr/bin/setsid` with a detached `/tmp/t202-disable-boot.sh` loop that started the service and polled `ubus list vpnmanager` before calling `vpnmanager disable`. Setsid detachment itself works on the target (verified with an isolated delayed marker script). The recovery script did not restore access; its output file could not be read while locked. Root cause of its failure is not proven; regardless, relying on a post-lockout helper or SSH timing is architecturally wrong.
- Permanent remedy is the normal startup ordering and management-plane protection above; no emergency script/daemon/watchdog is part of the implementation.

## 4. Implementation summary

Changed files:

- `internal/policy/plan.go`: adds local-destination `fib daddr type local return` rule and exact JSON rule expectation in both capture and DIRECT prerouting chains.
- `cmd/vpnmand/main.go`: builds API/engine and registers ubus before `c.Start`; aborts startup before components on failed/unready registration.
- `internal/policy/task203_test.go`, `cmd/vpnmand/task203_test.go`: new focused regression tests.
- `internal/policy/backend_test.go`, `internal/policy/nft_test.go`, `internal/policy/namespace_linux_test.go`: updated rule counts/order and added real namespace local TCP 22/80 and UDP 6000 packet-path checks.
- `AGENTS.md`: adds `Subagent delegation` rules under task execution.
- `analysis/14`, `17`, `18`, `20`, `23`, `ROADMAP.md`, reports `208`/`209`: decisions, requirements, traceability, scenarios and incident evidence.

`internal/policy/backend.go` transaction/rollback logic was reused; its existing verification detects a missing or malformed local rule because the expected rule expression changed. `Coordinator` Task 202 DIRECT/fail-closed logic was not weakened. No new daemon, timer, watchdog, firewall manager or parallel policy owner was added.

## 5. Verification run in Task 203

WSL2 commands on code commit `ca5d3a0`:

- `go test -count=1 ./...` — PASS (`FULL_RC=0`).
- `go test -race -count=1 ./internal/policy ./cmd/vpnmand ./internal/xray` — PASS (`RACE_RC=0`).
- `go vet ./...` — PASS (`VET_RC=0`).
- `gofmt -l cmd internal` — no output.
- `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /tmp/vpnmand-task203-arm64 ./cmd/vpnmand` — PASS; statically linked ARM aarch64 ELF.
- Focused namespace tests as root: `TestNamespaceTPROXYPacketPath`, `TestNamespaceTask202DirectFallbackAndRecovery`, `TestNamespaceTPROXYListenerGatingStalePartialFailureAndRollback`, `TestNamespaceTPROXYForeignAndFW4Refusal` — all PASS. `TestNamespaceTPROXYPacketPath` now proves local TCP 22/80 and allowlisted local UDP 6000 bypass TPROXY while selected forwarded TCP/allowlisted UDP still intercept.
- Task 203 tests: capture/DIRECT bypass precedence and exact count; missing bypass mismatch; initial apply cleanup and update rollback; unsupported `nft -c` Stage refusal; repeated generations no accumulation; ubus registration failure prevents component startup.

No new Test Build was built/installed for AX3000T; the ARM64 cross-build is host verification only. Target results are limited to recovery, removal and cleanup evidence above. Target validation of the corrected fix and reboot startup are NOT TESTED.

## 6. Independent audit

The configured subagent tool was not available (spawn failed), so no subagent audit could be run. A main-agent read-only audit was performed on the diff and affected components:

- Packet path: local destination returns before Always DIRECT/DNS/UDP/TPROXY in both modes; forwarded traffic has non-local destinations and still enters policy; fw4 admission remains only for TPROXY-delivered marked traffic. No Critical/Major finding.
- Startup: API/ubus `Ready()` precedes `c.Start`; failed registration returns before components; core rejects operations until ready; policy remains last component so shutdown removes policy before Xray stop. No Critical/Major finding.
- Rollback/foreign state: existing backend ownership checks, failApply restore/cleanup and namespace foreign-state tests remain passing; local-bypass verification is exact. No Critical/Major finding.
- Task 202 behavior: all Task 202 host/namespace tests still pass with the new rule. No Critical/Major finding.
- Residual risk: `intent=enabled` still auto-restores capture at startup after API ready; if the daemon or ubusd is unavailable, service restart/recovery uses normal OpenWrt mechanisms, and until policy applies boot traffic is per D-25 unprotected. This is accepted/documented, not hidden.
- Minor: real ubus registration ordering is covered by a cancelled-registration unit test, not a live ubusd boot test; target validation is required in a later authorized task.

## 7. Limitations and remaining NOT TESTED items

- Corrected build target validation: SSH/LuCI during active filter change, Samsung traffic policy, Always DIRECT, DNS/UDP, router-originated traffic, Task 202 true/false fallback, explicit recovery, manual disable ordering — all NOT TESTED on AX3000T in Task 203.
- Reboot with enabled autostart/persisted intent — NOT TESTED (no reboot authorization for the fix).
- Target packet-path proof of `fib daddr type local return` on exact router kernel/nft — NOT TESTED on router; host isolated namespace PASS and exact generated nft syntax checked.
- No new build was installed on AX3000T, as required.

Backup: `/root/task203-backup-20261225/`. Report path: `analysis/209-phase6-task203-management-plane-protection-and-remediation.md`.
