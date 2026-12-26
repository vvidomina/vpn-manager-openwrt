# Task 213 — Phase 6 AX3000T Test Build Stage A: Clean Reinstallation and Non-Interception Safety Verification

Date: 2026-12-26. Branch: `work`. Starting `work` / `origin/work` HEAD: `3660c1dacfe843512c8392082d2f98d0da568b4d`. `main` / `origin/main` remained `4ce3471c5468049f7b92ef388629e0520783b4af` (unchanged). The final `work` commit is the commit containing this report; its exact SHA is verified on push and reported to the owner. Protected untracked `.wsl_tmp_config` and `task77-documentation-corrections.patch` were preserved and were not read, hashed, staged or modified.

## 1. Summary and verdict

- **Roadmap task ID:** Task 213.
- **Stage A verdict: PASS** for clean reinstallation and non-interception safety verification only.
- **Offline Pre-deployment Safety Gate: PASS** — no new Critical or Major defect found in the reviewed management-plane, startup, lifecycle, policy, failure, D-56 or cleanup scope.
- **Build: PASS** — Test Build built from exact `work` HEAD `3660c1dacfe843512c8392082d2f98d0da568b4d` with the pinned Xray binary.
- **Cleanup, clean-state verification and Test Build installation: PASS.**
- **Safe target state: PASS** — `vpnmand` is running, administrable, and effective intent is `disabled`; no Xray process/listener, policy table, mark, IP rule, route, TPROXY rule, autostart or server credentials exist; SSH, LuCI and ubus are available.
- **No production Go, LuCI, script, package or build-recipe changes were made.**
- **No release APK was built or installed.**
- **No VPN traffic test, interception activation, TPROXY activation, reboot, power cycle, network restart, conntrack flush or Samsung test was performed.**
- **Phase 6 is not accepted or complete.** D-06/Transaction Manager and target-only Phase 6 checks remain open. D-56 `TV-06` remains NOT TESTED.

## 2. Preflight and repository verification

Repository verified before changes:

- Current branch `work`; local `work` = `origin/work` = `3660c1dacfe843512c8392082d2f98d0da568b4d`.
- `main` = `origin/main` = `4ce3471c5468049f7b92ef388629e0520783b4af`.
- Working tree contained only the two protected untracked files.
- M-05-Correction code commit `c879f10b53dcaa20b82a9777dfd52a40e5a86130`; `git diff c879f10..3660c1d` is documentation/report only, so existing M-05-Correction host/WSL2/race/ARM64 evidence remains applicable to unchanged code.

Mandatory Skill `.freebuff/skills/openwrt-development-workflow/SKILL.md` was read and followed. The existing WSL2 `work` branch was at unrelated commit `376d4136b1363a179d976374a4cdea06ec0ac2da` and `.git/worktrees` was root-owned; the existing WSL branch was not changed. A temporary isolated detached clone `/home/user/task213-wsl-verify` was created from the local Git object at exact `3660c1dacfe843512c8392082d2f98d0da568b4d`, verified clean, and used only for focused tests and the build.

Target preflight, read-only:

- Xiaomi AX3000T, OpenWrt `25.12.6` (`r33311-981c978eff`), `mediatek/filogic`, `aarch64_cortex-a53`, Linux `6.12.112`; boot ID `871a81da-fda7-46d3-beea-0f320bc47c92`; uptime 2 days.
- No `vpnmanager` or `xray-core` APK; `firewall4` and `logrotate` present.
- No `vpnmand` or `xray` process; no VPN Manager service, init script, manifest, payload, ubus object, `inet vpnmanager` table, mark, IP rule, routing table `1000` or `:18081` listener.
- Remaining previous-version state: `/etc/vpnmanager` (real directory, root:root, mode `0700`) and the four exact historical backup directories (real directories, root:root, mode `0700`): `/root/task201-backup-20261224`, `/root/task201-stageb-backup-20261224`, `/root/task202-backup-20261224`, `/root/task203-backup-20261225`. No manifest existed.
- `/etc/crontabs/root` existed and contained no VPN Manager line (unrelated-line SHA-256 was the empty-stream value `e3b0c442…`).
- Baseline network: only `table inet fw4`; no project table; normalized nftables SHA-256 `5db877f8a19c49ce32052e58eeef0c0e753b39b4592d1fc402b20837db1a6a45`; IP-rule SHA-256 `03d2c31fd2120382b3e6285f7409129b5bb93c56841dd3df92b5116e5cb5ccea`; route SHA-256 `4ad681b5f625a6c8ba6092cf12a640c04f71825b3071074e1c544482fa19e93f`; table `1000` absent; Flow Offload UCI options absent and `nft list flowtables` only empty `table inet fw4 {}`; default route via `pppoe-wan`; WAN ping OK; `fw4 check` OK.
- Baseline `/etc/config` hashes: firewall `8facf175…`, dhcp `024d98b7…`, network `bbe52b60…`, system `637af637…`; all-config aggregate `47ef1273eec59955b1526d7a47528cc86b79b3c2e044fd675ccf0118100c1736`; `/tmp/resolv.conf` hash `7d6806759821bb1b18ad3ce81edec5f082c2c0dda30f17907016591fb4d6e84c`.

## 3. Offline Pre-deployment Safety Gate

### 3.1 Root-cause chain and current source review

The complete Task 202 failure chain was traced through `procd → vpnmand → bootstrap/intent → ubus/API registration → Core.Start → composite vpn component → Xray readiness → Policy Manager → shutdown/cleanup`.

1. **Incident 1 — LAN client TPROXY intercepted traffic to the router itself.** Task 203 code changes (`c478112fda3f105ba77032a722f5666e511d6ff9`, `ca5d3a01fcac55c371adff31b715334833d475da`) added router-local exclusion. Current `internal/policy/affinity.go` emits IPv4 scope guard, LAN ingress restriction, `fib daddr type local return`, DNS exclusions, invalid/untracked fail-closed handling and saved conntrack-mark class handling before TPROXY; there is no general OUTPUT chain. No regression reintroducing local interception was found.
2. **Incident 2 — persisted `intent=enabled` activated capture before management API registration.** Task 203/204 fixes (`91ef6669961aa46cb445c5c3298d26a22f8082be`, `6ea44de135773ea309e4ef6524c03cf369d349a9`) made startup wait for complete registration of all 13 ubus objects, install the API handler only after readiness, refuse invalid/empty/partial/timeout ubus startup before `Core.Start`, and refuse empty ubus with enabled intent. Current `cmd/vpnmand/main.go` and `startup_component.go` preserve this ordering; fallback/recovery ownership is retained on failures.
3. **Subsequent remediation reviewed and retained:** Task 206 (`a474ef9e7c3e667b88d58a765529b28b8c4ec6a7`, IPv4 policy scope and D-22 lifecycle), Task 207/207-R/R2 (startup fallback orchestration and Core retained-component cleanup), Task 208/211-Correction (`e33b183…`/`ea0a72f…`, ownership-checked emergency recovery and observability), M-05 D-56 (new-connection affinity, conntrack class bits `0x30000000`, no CTA_ID/tuple deletion or connection flush) and M-05-Correction C-01 (`c879f10…`, desired/applied reconciliation, rollback diagnostics and additive status).
4. **Safety invariants verified in source/tests:** no interception before Xray readiness; Flow Offload enabled/unknown refusal without changing Flow Offload; foreign mark/table/hook refusal; desired/applied mismatch visible/unhealthy; policy/transaction failure keeps protective state or fails closed and never silently switches to DIRECT; D-56 semantics preserved and retired D-28 exact-termination mechanism not reintroduced.

Remaining uncertainty: target packet behavior and destructive negative variants are not exercised by this Stage A; they remain target-only Phase 6 items listed in §10.

### 3.2 Focused tests at exact HEAD

Reused valid existing M-05-Correction WSL2 focused/race/full and ARM64 evidence because code is unchanged since `c879f10`. Additional focused tests on exact `3660c1d`:

- `go test -count=1 ./internal/policy -run "Test(Task202|Task203|FlowOffloadCapabilityStates|CoordinatorStartup|CoordinatorLifecycleAndReadiness|ConntrackMarkProbeStates|ConnectionAffinityMarksPreserveForeignBits|Task211|C01CoordinatorStatus|StagePreflightCapabilityRefusals)"` — PASS.
- `go test -count=1 ./cmd/vpnmand -run "Test(Task203|Task204|VPNComponent|PolicyRuntime|C01|HandleUnexpected)"` — one known environment-dependent baseline failure `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown/enabled` (no `br-lan`, `br_netfilter` and non-root `nft` in WSL2), matching the recorded baseline.
- Same `cmd/vpnmand` focused run with `-skip "^TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown$"` — PASS.

No new Critical or Major Gate finding was identified.

## 4. Test Build provenance

- Source commit: `3660c1dacfe843512c8392082d2f98d0da568b4d` (exact `work` HEAD).
- Build command (WSL2, temporary isolated clone): `OUT=build/task213-3660c1d XRAY_BIN=/home/user/work/task78-work/build/openwrt-arm64/xray VERSION=0.2.0-task213 sh tools/build-test.sh`.
- Build ID: `20261226T221728Z-3660c1d`; version `0.2.0-task213`; `BUILT_AT=2026-12-26T22:17:32Z`; `GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`.
- Toolchain: `go version go1.27.4 linux/amd64`; OpenWrt 25.12.6 SDK for `mediatek/filogic` / GCC 14.3.0 musl verified at `/home/user/toolchains/openwrt-25.12.6/openwrt-sdk-25.12.6-mediatek-filogic_gcc-14.3.0_musl.Linux-x86_64`. The existing `tools/build-test.sh` performs the approved static Go cross-build (`GOOS=linux GOARCH=arm64 CGO_ENABLED=0`) and does not invoke the SDK C compiler.
- Pinned Xray: `/home/user/work/task78-work/build/openwrt-arm64/xray`, 30,015,648 bytes, SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`, matching `tools/xray/manifest.json` (`openwrt-arm64`).
- Install manifest SHA-256: `9c1c4467bb84e258fa2448c7bde39ef322d24cf17f5c92f5e2dd530b1433b70d`; installer-computed `build_sha256`: `447c772809f646a429ee6c8c8d0bd4c0fdf730087fd555d97b5b2db64cf2b224`.
- Key binary hashes (ELF 64-bit LSB, ARM aarch64, statically linked, stripped): `vpnmand` `7496c654f4d7ad89d1053d10fb4065477f900709d618308ffd9309141eae35eb` (13,172,896 B); `vpmtestctl` `230fe5435ca40790b9ec8db587819557a864600e1b345e011659157cdf8743d6` (10,485,920 B); `xray` `1d2987a9…` (30,015,648 B).

Payload (17 files, modes enforced by installer):

| Path | Mode | Bytes | SHA-256 |
|---|---:|---:|---|
| `/etc/init.d/vpnmanager` | 0755 | 1731 | `030385362527b449e3f0bea623fa0061b076e1a214564db8258fc6add05d6756` |
| `/etc/logrotate.d/vpnmanager` | 0644 | 429 | `42260253265f8f6e851aa6aea6d11a1fc8944d78c4b39d413275ee0ddf12fcc8` |
| `/lib/upgrade/keep.d/vpnmanager` | 0644 | 92 | `3a3e34c01329a82f17856b3e3458be47a687fd9be7e9dd9bf90572fec29b7431` |
| `/usr/bin/xray` | 0755 | 30015648 | `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |
| `/usr/libexec/vpnmanager/vpmtestctl` | 0755 | 10485920 | `230fe5435ca40790b9ec8db587819557a864600e1b345e011659157cdf8743d6` |
| `/usr/sbin/vpnmand` | 0755 | 13172896 | `7496c654f4d7ad89d1053d10fb4065477f900709d618308ffd9309141eae35eb` |
| `/usr/share/luci/menu.d/luci-app-vpnmanager.json` | 0644 | 1243 | `d868a4714d2c633f10fab2de58f52bf3e7522465dddcf1a5e32bbe13ec4417ec` |
| `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft` | 0644 | 342 | `93067419ab56af05b0d5d42ffe245f77089e66e45b7ea0d611f9ea35d42cc9be` |
| `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json` | 0644 | 3036 | `307fc034afff8887456fa380b6e1d683d8fd6c9daa9cf858b71be8ecc79a3718` |
| `/usr/share/vpnmanager/defaults/settings.json` | 0644 | 339 | `a10ca2f93529748e6f3418768f78b225c404154db48bfc4abad9066f488cb86f` |
| `/www/luci-static/resources/view/vpnmanager/datetime.js` | 0644 | 4411 | `9845895de72515d51e50b4cecfd36add1de9fb5d7a4cd98f682afa7ea1c69a63` |
| `/www/luci-static/resources/view/vpnmanager/devices.js` | 0644 | 11028 | `6f09afb8aed0add120c69254b64b3d825f6079985394be14aa4f4d471c98881d` |
| `/www/luci-static/resources/view/vpnmanager/logs.js` | 0644 | 12013 | `d44ab97abb034fbf065f17ebfa4abd01c6eb498241573fc1d0b3c7c38f4b4c44` |
| `/www/luci-static/resources/view/vpnmanager/overview.js` | 0644 | 22656 | `d51b9aaec1893786fb64279cb4ee403c3d6540eeb914d7353e642631396bbb22` |
| `/www/luci-static/resources/view/vpnmanager/profiles.js` | 0644 | 18374 | `f510e980b106d75d444e97b25e0d6143a24e4e4fd9f372f633fd2393fe0b9876` |
| `/www/luci-static/resources/view/vpnmanager/server.js` | 0644 | 4623 | `bc67c92851e0c2960749bcf002e5b421ef3d94a8fb7aaabd196409224b6e6264` |
| `/www/luci-static/resources/view/vpnmanager/subscriptions.js` | 0644 | 22705 | `4de9b7eb4b1d7661a1875c4efdbf9459c02824a6b6d9b2854c9f2aced6445c69` |

The build was copied to router staging `/tmp/task213-stage`; target-side hashes matched. Staging was removed after installation.

## 5. Previous-version cleanup

No valid previous manifest existed, so the authorized manifest-absence fallback was used after verifying the known Task 203 post-removal state:

1. Re-verified exact paths are real directories (not symlinks), owned by uid 0, and the other four managed roots are absent.
2. Removed only the exact verified paths:
   - `/etc/vpnmanager`
   - `/root/task201-backup-20261224`
   - `/root/task201-stageb-backup-20261224`
   - `/root/task202-backup-20261224`
   - `/root/task203-backup-20261225`
3. No contents of old configuration or backups were displayed, copied or restored. No wildcard deletion was used.
4. No crontab removal was necessary because zero VPN Manager lines existed; `/etc/crontabs/root` unrelated-line hash stayed unchanged.
5. No APK, foreign package, firewall, UCI, routing, DNS, Flow Offload or sysctl state was changed; no conntrack flush/deletion occurred.

Clean-state verification after removal: all six managed roots and four backups absent; all known payload paths absent; no `vpnmand`/`xray` processes, init script, rc.d link, ubus object, manifest, project nft table, mark, IP rule, route or `:18081` listener; crontab unchanged; nftables, IP-rule, route, resolv and all `/etc/config` hashes matched baseline; boot ID unchanged; conntrack count increased naturally from `77` to `283` (no flush).

## 6. Test Build installation

- `tools/test-install.sh --dry-run` used router copy of exact `3660c1d` scripts with `VPNM_TEST_SRC=/tmp/task213-stage/task213-3660c1d` and `VPNM_TEST_HELPER=.../root/usr/libexec/vpnmanager/vpmtestctl`. Plan listed exactly 17 payload files and the single managed logrotate crontab line; dry-run made no changes (verified roots/manifest absent afterward).
- Actual install through the same existing installer succeeded; it reported `Test Build установлена; сервис не запускался и autostart не включался`.
- Installed manifest `/etc/vpnmanager-test/manifest.json`: mode `0600`, owner root, directory mode `0700`, `validate-manifest` rc 0, `status=installed`, build ID/version/build SHA as above; all 17 files reported `installed` and every installed file hash matched the manifest.
- No `vpnmanager`/`xray-core` APK existed; no autostart link; service was not started by installer.
- `/etc/crontabs/root` received exactly one owned logrotate line; unrelated-line SHA-256 remained `e3b0c442…`.
- The installer contract deliberately does not create `/etc/vpnmanager/settings.json`. Before first start `/etc/vpnmanager` was absent, no legacy `config.json` existed, and installed defaults (SHA-256 `a10ca2f9…`) had `"intent": "disabled"`. Bootstrap publishes settings from defaults before ubus/Core startup; first start created it as the only fresh state.

## 7. Safe target startup and target verification

- Started once through normal path: `/etc/init.d/vpnmanager start` — `START_RC=0`.
- `vpnmand` PID `10555`; `/etc/init.d/vpnmanager running` rc 0; `enabled` rc 1; zero `/etc/rc.d/*vpn*` links.
- Fresh state: `/etc/vpnmanager/settings.json` (SHA-256 `a10ca2f9…`, `"intent": "disabled"`) and `/etc/vpnmanager/profiles.json`; `backup/` and `last-good/` directories; no `servers.json`, `subscriptions.json` or `devices.json`; no server/subscription credentials.
- Log showed `settings file published ... migrated=false`, `intent=disabled: xray is not started`, `ядро готово ... components=5 intent=disabled config=Saved`, `state=DISABLED_BY_USER ready=true`; no errors/warnings/panic in selected startup lines.
- `pidof xray` none; no `:18081` TCP/UDP listener; RSS at final check `16664 kB`.
- 13 ubus objects registered: `vpnmanager`, `.audit`, `.backup`, `.config`, `.devices`, `.diagnostics`, `.logs`, `.maintenance`, `.operation`, `.policy`, `.profiles`, `.servers`, `.subscriptions`.
- Temporary rpcd session with exact read method grants (destroyed afterward; SID not recorded):
  - `session.access` for `vpnmanager.status` true; for `vpnmanager.enable` false.
  - `vpnmanager status`: `state=DISABLED_BY_USER`, `reason=intent=disabled`, `config=Saved`, `ready=true`, `process.running=false`, `process.pid=0`, `selection.application_state=not_applied`, `observability.engine_down=true`, Flow Offload `software=disabled`, `hardware=disabled`, `warning=false`.
  - `vpnmanager.servers.list`: total 0, empty items; `subscriptions.list`: empty; `profiles.list`: only built-in `Restricted` and `Default`; no assignments.
  - Unauthenticated call and call after session destruction: `VM_ERR_FORBIDDEN`.
- Authenticated LuCI:
  - Unauthenticated `/cgi-bin/luci/admin/services/vpnmanager/overview` returned `403`; static `overview.js` returned `200`.
  - Authenticated temporary session returned HTTP `200`, title `OpenWrt | VPN Manager`, no login form, and rendered body with `DISABLED_BY_USER`, `intent=disabled`, `Процесс Xray остановлен`, applied configuration `нет; Xray не запущен`, Flow Offload software/hardware `выключено`.
  - Headless Chrome check: no console errors, no page exceptions, no failed requests, no `SessionError`/`RPCError` banner; temporary session destroyed and subsequent authenticated request returned `403`.
- New SSH connection from Windows succeeded; existing SSH session stayed open throughout mutations.
- Eventual policy state: `present=false`, `owned=false`, `rules=0`, `generation=0`, `listener_ready=false`, `desired_applied_mismatch=false`, `backend_mismatch=true`, `recovery_required=true`, `sync_state=inactive`, `details=["VM_ERR_CAPABILITY: policy.preflight: inet fw4 INPUT chain has a blocking or diverting rule before the VPN Manager admission rule (chain \"input\", rule index 2)"]`.
  - Cause: Task 213 prohibits firewall reload; installed `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft` (hash `93067419…`) is not present in the currently running `inet fw4 input` chain, so fail-closed preflight reports a backend/capability mismatch even while intent is disabled. No policy table/rule/listener exists. An enable attempt in this state would refuse activation rather than install interception. `fw4 check` returns 0 and includes the packaged file for the next reload.

## 8. Before/after network and system comparison

| Item | Before | After |
|---|---|---|
| Boot ID / uptime | `871a81da…` / 2 days | `871a81da…` / 2 days (no reboot) |
| nftables tables | only `inet fw4` | only `inet fw4`; no `inet vpnmanager` |
| Normalized nftables SHA-256 | `5db877f8…` | `5db877f8…` (identical) |
| Consumer conntrack-mark rule count | 0 | 0 |
| IP-rule SHA-256 | `03d2c31f…` | `03d2c31f…` (identical) |
| Route SHA-256 | `4ad681b5…` | `4ad681b5…` (identical) |
| Table `1000` | absent | absent |
| Flow Offload UCI (`sw`/`hw`) | absent/absent | absent/absent |
| Flowtables | only empty `table inet fw4 {}` | only empty `table inet fw4 {}` |
| `/etc/config` firewall/dhcp/network/system | `8facf175…`/`024d98b7…`/`bbe52b60…`/`637af637…` | identical |
| All `/etc/config` aggregate | `47ef1273…` | `47ef1273…` |
| `/tmp/resolv.conf` SHA-256 | `7d680675…` | `7d680675…` |
| `fw4 check` / WAN ping | rc 0 / rc 0 | rc 0 / rc 0 |
| Conntrack count | `77` (then `283` after cleanup) | `414` (natural increase; never flushed/deleted) |
| `:18081` listeners / Xray PIDs | 0 / none | 0 / none |
| Autostart | disabled | disabled (`enabled` rc 1; 0 rc.d links) |
| APK `vpnmanager` / `xray-core` | absent | absent |
| VPN Manager service | absent | `vpnmand` PID `10555` running, intent disabled |

## 9. Findings and limitations

- **Critical:** none.
- **Major:** none in the reviewed/executed scope.
- **Minor / Stage A observation — firewall admission not active until future reload:** running `inet fw4 input` does not yet contain the installed VPN Manager admission rule because Task 213 forbids firewall reload. Policy status honestly reports `VM_ERR_CAPABILITY` / `recovery_required=true`; no interception state exists, and future activation would fail closed until firewall reload/boot in a separately authorized stage.
- **Environment limitation (not a product defect):** WSL2 full/focused baseline has the known `cmd/vpnmand` environment-dependent failures because `br-lan`/root `nft` are unavailable; the exact-HEAD focused run excluding that baseline test passed, and unchanged M-05-Correction full/WSL2/race evidence is reused.
- **Not target-verified in this Stage A:** D-56 `TV-06`, target packet/TProxy traffic, D-54 enabled/unknown refusal variants, readiness/admission negative variants, destructive foreign-resource refusal, real server/subscription import, reboot/autostart persistence and real traffic.

## 10. Tests deliberately not executed

- No production code/script change, release APK build or APK install/remove.
- No VPN enable, `intent=enabled`, TPROXY activation, packet interception, real server import or subscription restore.
- No Samsung or household-device traffic test; no real VPN traffic test; no `TV-06` target test.
- No Flow Offload, UCI, firewall reload, nftables, routing, IP-rule, mark, DNS or sysctl change.
- No reboot, power cycle, sysupgrade, network restart, global conntrack flush/delete or old backup/data restoration.
- No full M-05-Correction suite repetition (only focused Gate tests at exact HEAD; unchanged-code evidence reused).
- No manifest-driven `test-remove.sh --all` execution was possible because no previous manifest existed; the authorized exact-path fallback was used.

## 11. Remaining Phase 6 blockers and owner handoff

Phase 6 remains incomplete and is not accepted. Remaining blockers include D-06/Transaction Manager staged apply/trial/commit/rollback work and target-only Phase 6 verification (including D-56 `TV-06`, D-54 enabled/unknown refusal, negative readiness/admission/ownership variants, router-originated UDP and real-traffic/reboot checks). `TV-05` remains retired by D-56; do not reintroduce exact connection termination.

**Stage A is safe for the owner to proceed with manual server/subscription configuration while `vpnmand` remains running with `intent=disabled`.** The owner should not expect VPN activation to succeed until the firewall admission rule is loaded by a separately authorized firewall reload/boot and the remaining Phase 6 target checks are authorized. Autostart remains disabled and no old configuration or credentials were restored.

## 12. Final target state and recovery status

Final target state: Test Build `20261226T221728Z-3660c1d` (`0.2.0-task213`) installed with manifest `installed` and all 17 hashes matching; `vpnmand` running as PID `10555`, ready, intent `disabled`, 13 ubus objects, API/LuCI/SSH available; no Xray process/listener, no project policy table/mark/IP-rule/route, no autostart, no server credentials; only `table inet fw4`, Flow Offload disabled/absent, `/etc/config` hashes and routes unchanged; no reboot or conntrack flush.

Recovery status: **no recovery action was needed.** The existing SSH session remained open throughout all mutations; temporary sessions, staging and local temporary files were removed. Defined recovery paths for cleanup failure, partial install, manifest failure, startup/ubus failure, unexpected Xray/policy state or lost new SSH connection were not triggered because these failures did not occur. Background `vpnmand` remains running in the authorized disabled diagnostic state for owner inspection.

## 13. Publication

- Starting `work` / `origin/work`: `3660c1dacfe843512c8392082d2f98d0da568b4d`.
- `main` / `origin/main`: `4ce3471c5468049f7b92ef388629e0520783b4af` (unchanged).
- Final commit: the commit containing this report and the directly required `ROADMAP.md` / `analysis/00-README.md` status updates; normal push to existing `work`, exact remote SHA verified after push.
- Protected untracked `.wsl_tmp_config` and `task77-documentation-corrections.patch` preserved; not read, hashed, staged or modified.
