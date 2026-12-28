# Task 214 — Phase 6 AX3000T Test Build Stage B: Controlled Samsung Routing Verification

Date: 2026-12-27/28. Branch: `work`. Starting `work` / `origin/work` HEAD: `229a2077...` (after Task 213). `main` / `origin/main` remained `4ce3471c5468049f7b92ef388629e0520783b4af` (unchanged). Task 214 code commits: `7fa71afd4d0f84a609416d5b2a317e80f56d9f0e` (Defect 1) and `5c15cf6f161790b687c0c295f4b91499d4d2b080` (Defect 2); the final `work` commit contains this report and the status updates. Protected untracked `.wsl_tmp_config` and `task77-documentation-corrections.patch` were preserved and were not read, hashed, staged or modified.

## 1. Summary and verdict

- **Roadmap task ID:** Task 214 (Phase 6 Stage B, controlled AX3000T validation).
- **Stage B verdict: PASS WITH LIMITATIONS** — controlled routing, failure semantics, D-56 connection-class retention, C-01 reconciliation and selected negative checks passed on the AX3000T with the corrected Test Build. Two confirmed in-scope defects were found on target, fixed, rebuilt, reinstalled with data preserved and re-verified.
- **Defect 1 (fixed in `7fa71af`):** `policy.Backend.Status` treated the owned firewall4 admission rule (`vpnmanager:tproxy-input`, fwmark `0x1000`) as an unexpected foreign rule, leaving `recovery_required` / mismatch true after an authorized `fw4 reload`. Fixed and covered by a regression test.
- **Defect 2 (fixed in `5c15cf6`):** the generated Xray TPROXY inbound had no native sniffing block, so selective domain rules never matched on the TPROXY path (D-45 / REQ-222 / scenario 280). Fixed by adding `sniffing` with `enabled:true`, `destOverride:[http,tls,quic]`, `routeOnly:true`; the inbound invariant now requires this exact contract. Selective domain routing was re-verified on target.
- **No production secrets or subscription URLs are included in this report.** No release APK was built or installed. No package was installed or removed.
- **No reboot, power cycle, sysupgrade, UCI/network/DNS/sysctl change, Flow Offload change, conntrack flush/deletion or CTA_ID/tuple deletion occurred.** No automatic Xray restart occurred.
- **Final target state:** Test Build `20261227T031657Z-5c15cf6` (`0.2.0-task214-fix1`) installed; `vpnmand` running, intent `disabled`, state `DISABLED_BY_USER`; no Xray process/listener, no `inet vpnmanager` table, no owned IP rule/route; baseline hashes restored; admission rule remains as the only authorized firewall change; Flow Offload stays disabled/absent; autostart disabled; WAN, SSH and LuCI endpoints available.
- **Stage B is not Phase 6 acceptance.** D-06 Transaction Manager, target-only D-54 refusal variants, reboot/autostart, router-originated UDP, Phase 7 DNS and remaining per-rule BLOCK/ordered-routing work remain open.

## 2. Preconditions and authorized operations

Owner authorization covered the Stage B test window and cleanup (operations 1–10). Executed work:

1. Preflight read-only target/repository/baseline verification; confirmed Flow Offload UCI options absent and flowtable empty, boot ID `871a81da-fda7-46d3-beea-0f320bc47c92`, baseline `/etc/config` and `/etc/vpnmanager` hashes recorded.
2. Authorized `fw4 check` (rc 0) and `fw4 reload` (rc 0); the package-owned admission rule became active in `inet fw4 input` (`meta mark 0x00001000 iifname "br-lan" meta l4proto { tcp, udp } accept comment "vpnmanager:tproxy-input"`). No other firewall/UCI change was made.
3. Installed corrected Test Builds with the existing `tools/test-remove.sh` / `tools/test-install.sh` workflow, data preserved, service stopped before replacement and started after; old/new `/etc/vpnmanager` data preserved.
4. Isolated 11 non-Samsung LAN devices to `always_direct` through the product API; the Samsung SM-A500F (`a0:b4:a5:0c:0d:2b`, Android 11, ADB serial `0f42d0b0`, IP `192.168.1.219`) remained `follow` and was the only active traffic-generating client. All traffic tests used ADB on the Samsung; no household traffic was generated.
5. Ran controlled TCP/UDP/DNS/router-local, TV-06, C-01, failure-mode and profile tests through the product API and product policy path.
6. Fixed Defect 1 (`7fa71af`), rebuilt Test Build `20261227T022900Z-7fa71af` (`0.2.0-task214`), reinstalled with data preserved and repeated affected checks.
7. Fixed Defect 2 (`5c15cf6`), verified focused tests in WSL2, rebuilt Test Build `20261227T031657Z-5c15cf6` (`0.2.0-task214-fix1`), reinstalled with data preserved and re-verified selective domain routing plus negative checks.
8. Restored settings, device modes, profile/assignment state and service baseline; removed temporary files/sessions; stopped the ADB server; verified final state hashes and connectivity.

Operational note: the first attempt to install the final corrected build failed with `No space left on device` because two staged build copies filled the 116.7 MB `/tmp` tmpfs. The installer correctly entered `partial-install`; the old staging copy was removed, the same-build recovery path resumed the install, `validate-manifest` returned rc 0 with `status=installed`, and every installed payload hash matched. No data was lost and no product defect was found in the installer. Also, `/etc/init.d/vpnmanager stop` returned before the daemon's asynchronous shutdown completed in one check; the final verification waited for shutdown and confirmed removal of the owned table/rule/route.

## 3. Test Build provenance

### 3.1 Final corrected build (installed and verified)

- Source commit: `5c15cf6f161790b687c0c295f4b91499d4d2b080` (exact `work` HEAD before this report commit).
- Build command (WSL2, isolated clone `/home/user/task214-wsl-verify`): `OUT=build/task214-5c15cf6 XRAY_BIN=/home/user/work/task78-work/build/openwrt-arm64/xray VERSION=0.2.0-task214-fix1 sh tools/build-test.sh`.
- Build ID: `20261227T031657Z-5c15cf6`; version `0.2.0-task214-fix1`; `BUILT_AT=2026-12-27T03:17:00Z`; `GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`.
- Install manifest SHA-256: `3e88bd9ddd0d25e9e49095c0086ff3f94a5e9844a87e308f2027da23e73c5f79`; installer-computed `build_sha256`: `9cd18151b92b6a435ba6d18f7e625aabbf7aa01a0803f3aec94e90461609a662`.
- Key binary hashes: `vpnmand` `1f0b95efa4b8e317fee8c8067ecf0ffed075b960e91acc2159a8b49a095d37ab`; `vpmtestctl` `7b227d4b5f989e219f26533cd6763d4bb263e3f1762e9d24393724cbbc098e9a`; pinned `xray` `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` (30,015,648 bytes, unchanged).
- Other payload hashes remained the Task 213 values: init script `03038536...`, firewall4 admission file `93067419...`, LuCI/settings files unchanged; manifest `validate-manifest` rc 0, status `installed`, 17 files matched.
- Focused WSL2 tests at exact `5c15cf6`: `go test -count=1 ./internal/xray ./internal/profiles ./internal/api` — PASS (`xray` 6.801 s, `profiles`, `api`); changed files `gofmt` clean.

### 3.2 Intermediate fix build (Defect 1)

- Build ID `20261227T022900Z-7fa71af`, version `0.2.0-task214`, source `7fa71afd4d0f84a609416d5b2a317e80f56d9f0e`; manifest SHA-256 `056bea30640627b2c14b790651b3723c3ab0db39004131260f0969c1bc468f6d`; `build_sha256=db634a29ced376c29f8768b8c4ae0cff048d6306e12f356a47984f45d246f659`; `vpnmand` `abc79091060ae7a355940b6f23032d869dd24d5fde30fdd0345d403bf9461c26`; Xray unchanged.
- WSL2 verification: `go test -count=1 ./internal/policy` full PASS; focused Status/Preflight/C-01 tests PASS. This build was installed with data preserved and later replaced by the final corrected build.

The repository Skill `.freebuff/skills/openwrt-development-workflow/SKILL.md` was followed; the existing diverged WSL2 repo `~/work/vpn-manager-openwrt` was not modified.

## 4. Defects found and fixed

### 4.1 Defect 1 — owned firewall4 admission rule reported as foreign mark conflict

- **Symptom:** after the authorized `fw4 reload`, `vpnmanager.policy.status` reported `mismatch` and `recovery_required=true` with a foreign `fwmark 0x1000` rule detail, even though the only matching rule was the installed package-owned admission rule `vpnmanager:tproxy-input`.
- **Cause:** `Backend.Status` in `internal/policy/backend.go` scanned nftables rules for fwmark `0x1000` and did not exempt the owned fw4 input admission rule; `checkNftPreflight` already exempted it. As a result, status could not become clean after an authorized firewall reload.
- **Fix (`7fa71af`):** in the Status foreign-rule loop, skip the rule when `isFw4InputAdmission(r, st)` is true. Added regression subtest `owned fw4 admission rule is not a foreign mark conflict` in `TestStatusReadOnlyMismatchDetection` (`internal/policy/backend_test.go`).
- **Verification:** active policy after fix reported `mismatch=false`, `recovery_required=false`; disabled baseline reported `present=false`, `owned=false`, `mismatch=false`, `recovery_required=false`, `generation=0`, `details=[]`. Full `./internal/policy` and focused tests passed in WSL2.

### 4.2 Defect 2 — selective domain rules ineffective on TPROXY path (missing sniffing)

- **Symptom:** with a temporary profile containing a DIRECT rule for exact domain `api.ipify.org` and default proxy for everything else, a Samsung HTTPS request to `https://api.ipify.org` still used the proxy egress `45.136.116.241`. Generated routing contained `{"domain":["full:api.ipify.org"],"outboundTag":"direct"}`, but the Xray access log showed `accepted tcp:8.47.69.5:443 [tproxy-in -> srv-...]`; the TPROXY inbound had no `sniffing` block.
- **Normative basis:** D-45 (`analysis/14`), REQ-222 (`analysis/17`), scenario 280 (`analysis/23`), `analysis/10` §715 require native Xray sniffing on the TPROXY inbound with `routeOnly:true` and destination override limited to verified HTTP/TLS/QUIC.
- **Fix (`5c15cf6`):**
  - `internal/xray/config.go`: added `Sniffing *SniffingConfig` on `Inbound` and `SniffingConfig{Enabled, DestOverride, RouteOnly}`.
  - `internal/xray/tproxy.go`: `TProxyInbound()` now sets `Sniffing: &SniffingConfig{Enabled:true, DestOverride:[]string{"http","tls","quic"}, RouteOnly:true}`.
  - `internal/xray/invariants.go`: `invariantTProxyInbound` now requires enabled `routeOnly` sniffing with exactly the three verified protocols; missing sniffing or `routeOnly:false` fails `CheckInvariants`.
  - `internal/xray/compiler_test.go`: asserts the inbound fields, marshalled JSON (`sniffing`, `enabled:true`, `routeOnly:true`, `http`, `tls`, `quic`) and negative invariant cases.
- **Verification (target, final build):** generated config inbound sniffing is `{ "enabled": true, "destOverride": [ "http", "tls", "quic" ], "routeOnly": true }`; routing is `full:api.ipify.org` → `direct` with proxy catch-all. Samsung `curl https://api.ipify.org` returned WAN egress `178.71.161.58`; Xray access log recorded `accepted tcp:8.47.69.5:443 [tproxy-in -> direct]`. Samsung `curl http://neverssl.com/` and `curl http://example.com/` returned HTTP 200 through proxy `srv-srv-eff53acbc55d`, with access-log entries `[tproxy-in -> srv-srv-eff53acbc55d]`. The flow remained in the TPROXY path (conntrack mark `0x20000000`); sniffing changed routing only and preserved the original destination. Focused WSL2 tests `./internal/xray ./internal/profiles ./internal/api` passed at `5c15cf6`.

## 5. Stage B target results

All traffic tests used only the Samsung SM-A500F through ADB; router-originated requests were used only as a control check and created no Xray entries. Observed class marks: PROXY `0x20000000` (`536870912`), DIRECT `0x10000000` (`268435456`).

| Check | Result | Evidence |
|---|---|---|
| Authorized firewall admission | PASS | `fw4 check` rc 0; `fw4 reload` rc 0; admission rule active in `inet fw4 input`; final `fw4 check` rc 0; rule remains. |
| Policy status after fix | PASS | Disabled baseline: `present=false`, `owned=false`, `mismatch=false`, `recovery_required=false`, `generation=0`, `details=[]`; active generations synchronized with `mismatch=false`, `recovery_required=false`. |
| Enable and readiness | PASS | Product `enable` completed; Xray PID `15864`; policy generation 1 `capture` synchronized; listener `tcp/udp :::18081` owned by Xray; `inet vpnmanager` table, `ip rule 32765 fwmark 0x1000 lookup 1000`, route `local default dev lo`. |
| TCP TPROXY | PASS | Samsung `curl https://api.ipify.org` → proxy egress `45.136.116.241` vs router WAN `178.71.161.58`; access log `[tproxy-in -> srv-...]`; conntrack mark `0x20000000`. |
| UDP allowlist | PASS | STUN Binding Request to `162.159.207.0:3478` returned Binding Success with XOR-mapped address `45.136.116.241`; access log `accepted udp:... [tproxy-in -> srv-...]`; conntrack mark `0x20000000`. |
| UDP default DIRECT | PASS | NTP request to `162.159.200.1:123` returned a valid reply; no Xray entry; conntrack mark `0x10000000`; reply source `178.71.161.58`. |
| DNS exclusion | PASS | Samsung UDP DNS query to `1.1.1.1:53` received a valid DNS reply; no Xray `:53` entry. |
| Router-local and management traffic | PASS | Samsung `curl http://192.168.1.1/` returned HTTP 200 with conntrack mark `0`; fresh SSH worked; router-originated `curl https://api.ipify.org` returned WAN `178.71.161.58`; no Xray source other than the phone. |
| TV-06 TCP class retention (D-56) | PASS | Keep-alive TCP to `1.1.1.1:80` (`sport=56300`) established under generation 5 `follow` with mark `0x20000000`; changing the Samsung to `always_direct` produced generation 6 synchronized; the existing entry stayed `0x20000000` and a second HTTP GET succeeded; a new phone request used WAN with new flow mark `0x10000000`; Xray logged only the original connection setup (`02:52:36`). No flush, deletion or Xray restart. |
| C-01 UDP allowlist reconciliation | PASS | Generation 7 synchronized with port 3478: STUN proxied (mark `0x20000000`, access log `02:55:09`). Allowlist set to `[]` (revision `474338026` → `544420285`) produced generation 8 synchronized, nft `udp_allow` empty; STUN went DIRECT via WAN (`178.71.161.58`), new flow mark `0x10000000`, no new Xray entry; the old DIRECT UDP flow stayed `0x10000000`. Allowlist restored to `[{port:3478}]` (revision `544420285` → `474338026`) produced generation 9 synchronized, nft set `{3478}`, STUN proxied again (port 41435, mark `0x20000000`, access log `02:58:55`). |
| Failure, `direct_on_failure=false` | PASS | After `kill -9 15864`: no restart; state `DEGRADED`, reason `DEGRADED/ENGINE_DOWN ... FAIL_CLOSED verified protective policy generation 9`; policy generation 9 `capture`, `sync_state=mismatch`, `recovery_required=true`, `listener_ready=false`. Phone TCP/HTTP/STUN timed out; DNS and router-originated traffic worked; no new Xray or DIRECT conntrack flows. Explicit enable recovered Xray PID `16567`, generation 10 synchronized; phone proxy and STUN proxy passed. |
| Failure, `direct_on_failure=true` | PASS | Config changed while active (revision `474338026` → `913483099`, `config_state=PendingReconnect`; policy stayed generation 10 synchronized). After `kill -9 16567`: no restart; `DEGRADED/ENGINE_DOWN ... DIRECT_FALLBACK_ACTIVE`, reason `ENGINE_DOWN_DIRECT_FALLBACK`; policy generation 11 mode `direct`, reason `ENGINE_DOWN_DIRECT_FALLBACK`, synchronized; nft prerouting mode direct. Phone curl and STUN used WAN (`178.71.161.58`, mark `0x10000000`), DNS worked, no new Xray entries. Explicit enable recovered PID `16687`, generation 12 synchronized, phone proxy egress restored. |
| Disable | PASS | Product `disable` stopped Xray; state `DISABLED_BY_USER`; policy generation 13 mode `direct`, reason `MANUAL_STOP_DIRECT_FALLBACK`, synchronized; owned `ip rule 32765` and route table 1000 remained while service ran (D-22/Task 206). |
| Profile ID/assignment failure safety | PASS | `profiles save` generates its own IDs; wrong server/profile ID assignment returned `VM_ERR_NOT_FOUND`; enable with an invalid profile failed without starting Xray or changing policy. |
| Selective domain rule (Defect 2) | FAIL → PASS after `5c15cf6` | Before fix: `https://api.ipify.org` used proxy. After fix: sniffing block present; `api.ipify.org` routed `[tproxy-in -> direct]` with WAN egress `178.71.161.58`; `neverssl.com` and `example.com` routed through proxy `srv-srv-eff53acbc55d` with HTTP 200. |
| Port 53 allowlist refusal | PASS | `config.set` with `udp.allowlist:[{port:53}]` returned `VM_ERR_VALIDATION: policy.stage: DNS port 53 is excluded and cannot be allowlisted`; revision remained `455562921`, settings hash unchanged, Xray not started. |
| Invalid device mode refusal | PASS | `devices.set_mode` with `mode:"invalid_mode_xyz"` returned `VM_ERR_INVALID_ARGUMENT: vpnmanager.devices.set_mode: mode must be follow or always_direct`; device mode unchanged. |
| LuCI availability | PARTIAL | uhttpd running; static `/luci-static/resources/view/vpnmanager/overview.js` HTTP 200; unauthenticated `/cgi-bin/luci/...` HTTP 403 and root `/` HTTP 200 as in Task 213 baseline. Authenticated browser UI was not re-run in this Stage B routing window (Task 213 headless LuCI evidence remains applicable to unchanged UI/payload); this is a limitation, not a regression finding. |
| WAN / SSH | PASS | WAN interface `up=true`, `l3_device=pppoe-wan`, `proto=pppoe`; SSH sessions worked throughout; default route via `pppoe-wan`. |

## 6. Negative and limitation scope

- Tested negative checks: invalid profile/server ID, invalid device mode, port 53 allowlist refusal, unexpected Xray exit in both `direct_on_failure` modes with no automatic restart, and service cleanup.
- **Not tested on target in this task:** D-54 Flow Offload enabled/unknown refusal variants; persistence fault injection and failed-rollback `POLICY_EMERGENCY`; reboot/autostart startup restoration; router-originated UDP; IPv6 (prohibited); selective IP/CIDR/port rules and BLOCK/ordered-rule behavior beyond the tested domain/direct and default-proxy cases; QUIC domain sniffing behavior (the `quic` override is configured and invariant-checked, but target domain tests used HTTP and TLS only); authenticated LuCI browser rendering; geodata updater behavior; real third-party server failure/selection beyond the engine-kill tests.
- **Phase 6 not accepted:** D-06 Transaction Manager (P0–P8), per-rule BLOCK/ordered-routing gaps, D-54 target refusal variants, reboot/autostart and Phase 7 DNS Manager remain separate work.

## 7. Final state after cleanup

- Installed Test Build: `20261227T031657Z-5c15cf6`, version `0.2.0-task214-fix1`, manifest `status=installed`, `validate-manifest` rc 0; manifest SHA `3e88bd9d…`, `build_sha256=9cd18151…`; `vpnmand` `1f0b95ef…`, `vpmtestctl` `7b227d4d…`, `xray` `1d2987a9…`.
- Service: `vpnmand` started once after final cleanup and running (PID `24032` at verification); state `DISABLED_BY_USER`, reason `intent=disabled`; no `xray` process; no `:18081` listener; no autostart symlinks (`/etc/init.d/vpnmanager enabled` rc 1).
- Policy/routing/firewall: only `table inet fw4`; no `inet vpnmanager` table; no owned IP rule; table `1000` absent; admission rule `vpnmanager:tproxy-input` remains in `inet fw4 input` (authorized change); `fw4 check` rc 0. IP-rule hash `03d2c31fd2120382b3e6285f7409129b5bb93c56841dd3df92b5116e5cb5ccea` and route hash `4ad681b5f625a6c8ba6092cf12a640c04f71825b3071074e1c544482fa19e93f` match Task 213 baseline. The normalized nftables hash differs from the Task 213 pre-admission baseline only because the authorized admission rule is now active and retained; no project table, flowtable or owned rule remains.
- Flow Offload: UCI options absent (`uci -q get firewall.@defaults[0].flow_offloading` → absent); `nft list flowtables` only empty `table inet fw4 {}`. No Flow Offload change was made.
- Data/settings: `settings.json` SHA-256 `a10ca2f93529748e6f3418768f78b225c404154db48bfc4abad9066f488cb86f` matches baseline/defaults; revision `455562921`; `config_state=Saved`; `direct_on_failure=true`; UDP allowlist `[]`; intent `disabled`. Profiles: only built-ins `prf_restricted`, `prf_default`. Devices: all 12 `follow`. Assignments: none; `/etc/vpnmanager/assignments.json` remains as an empty `assignments: []` file created during the temporary profile test (baseline had no file; recorded honestly). Server/subscription data was preserved; no new server or credentials.
- `/etc/config` hashes: firewall `8facf17506c62bd19d537efaba50d9fd20a862688acf5158baac7191357cd06e`, dhcp `024d98b73351eba780ca79bb4d85c3545d4b9366a82a841893b3139edf009744`, network `bbe52b60917bbe17e23a0151e306220ba637fb38bf984e78566629ee17342ba4`, system `637af637795defc26d0febc4e7ac2bcf25e21b01154cab2ab90c094cc6203bba` — all unchanged. Boot ID unchanged `871a81da-fda7-46d3-beea-0f320bc47c92`.
- Conntrack was never flushed or deleted; final count `131` (natural). WAN `up=true` on `pppoe-wan`; SSH and ubus available; uhttpd/LuCI static endpoint available (unauthenticated API paths 403).
- Temporary router files `/tmp/task214*`, staged builds, the temporary rpcd session and Windows temp files were removed; the ADB server was stopped. WSL2 isolated clone `task214-wsl-verify` remains a temporary inspection workspace outside the repository; the existing WSL2 repo was untouched.
- Git: `work` / `origin/work` at `5c15cf6` before the final report commit; `main` / `origin/main` unchanged at `4ce3471c...`. Normal fast-forward push to `origin work` only; no reset, rebase, amend, force-push or merge.
