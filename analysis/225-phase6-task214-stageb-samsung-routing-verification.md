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

The exact chat approval record supports the Stage B test window and cleanup operations 1–10 (see §8.1 for the exact wording and timestamp). Authorization for installing/replacing the corrected Test Builds (`7fa71af`, `5c15cf6`) was not found in the available record and is recorded as **NOT VERIFIED** in §8.1. Executed work:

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

## 8. Task 214 completion — outstanding Stage B verification (2026-12-28; host/WSL2/ARM64 only)

This completion pass performed **no router operation**, no Test Build installation/removal, no `fw4` operation, no device-mode/traffic test and no commit/push/merge. Code, tests, traceability and reports were updated in the Windows working tree on `work` at `ccba6bb86dc7e0f95d6ac633b4c4595716ec651c`; changes remain uncommitted for owner review.

### 8.1 Authorization record resolution

- **Exact record found in chat history:** assistant message at `2026-12-26T22:51:25` listed ten numbered target operations and asked for explicit confirmation; the owner replied `1-10 можно` at `2026-12-27T02:15:53`. No repository document contains a signed approval record; the chat record is the only exact approval evidence.
- **Operations supported by that record (1–10):** (1) `fw4 check`/`fw4 reload` without UCI/sysctl change to activate the already-installed admission file; (2) temporary rpcd sessions scoped to used methods, destroyed afterwards, SID not stored; (3) set 11 non-Samsung devices to `always_direct` and restore all 12 to `follow`; (4) temporary `vpnmanager.config set` changes to UDP allowlist and `direct_on_failure`, restored afterwards; (5) one temporary profile with domain/suffix/IP-CIDR/port rules and assignment, removed afterwards; (6) enable/disable through `vpnmanager.enable`/`vpnmanager.disable`; (7) traffic generated only from Samsung SM-A500F through ADB; (8) controlled Xray `kill -9` failure tests and negative checks; (9) read-only evidence including scoped conntrack reads only; (10) cleanup via `vpnmanager.disable`, restored modes/settings/profile, one `/etc/init.d/vpnmanager stop` and `start`, and final baseline verification.
- **Authorization discrepancy:** the original Task 214 instruction required separate explicit owner authorization for installing a corrected build or replacing the target service. Operations 1–10 do not include installing or replacing Test Builds, and no separate explicit approval for the intermediate `20261227T022900Z-7fa71af` or final `20261227T031657Z-5c15cf6` install/replacement was found in the available chat record. Therefore authorization for those build replacement/install operations is recorded as **NOT VERIFIED**. Target evidence obtained after those replacements is reported as observed evidence, not as retroactively authorized. No legal or disciplinary conclusion is made.
- **This completion pass** is authorized for repository code/tests/documentation, host/WSL2 tests, race/static checks and ARM64 cross-build only; no router or Git write operation was performed.

### 8.2 Confirmed defect 3 — compiler accepted an empty domainStrategy (Minor, compiler boundary)

- **Symptom/risk:** `internal/xray.validateInput` accepted `Ruleset.DomainStrategy == ""` together with the three approved values. The compiler then emitted a configuration with the `routing.domainStrategy` field omitted; Xray would use its native default (`AsIs`) instead of the required explicit profile value. This contradicts the strict three-value contract of REQ-222/D-50 and scenario 280 (unknown values must be rejected, not silently mapped).
- **Reachability:** the product API/profile path normalizes empty values to `IPIfNonMatch` and rejects invalid values, so no product API path to the defect was found. The defect is at the internal compiler boundary and is fixed as strict validation hardening.
- **Fix:** `internal/xray/compiler.go` `validateInput` now accepts only `AsIs`, `IPIfNonMatch`, `IpOnDemand`; empty and unknown values are rejected with `VM_ERR_VALIDATION: xray.build: unsupported domain strategy`.
- **Regression test:** `TestTask214DomainStrategyStrictAndNoDNS` in `internal/xray/compiler_test.go` verifies all three accepted values are emitted in `routing.domainStrategy`, no top-level `dns` section is emitted, and `""`, `Asis`, `IPIfNonMatch2`, `IPOnDemand ` and `unknown` are rejected.

### 8.3 Added regression and integration tests

| Test | Layer | Coverage |
|---|---|---|
| `TestTask214RoutingConditionMatrixOrderAndDefaults` (`internal/xray/compiler_test.go`) | Host/WSL2 unit | All six current condition types map exactly (`domain`→`full:`, `suffix`→`domain:`, `IP/CIDR`→`ip`, `geoip`→`geoip:`, `geosite`→`geosite:`, `port`→`port`); authored rule order is preserved; explicit catch-all is emitted for `global_proxy=true` (balancer) and `false` (`direct`); no Phase 6 `dns` section; `routing.domainStrategy` emitted. |
| `TestTask214DomainStrategyStrictAndNoDNS` (`internal/xray/compiler_test.go`) | Host/WSL2 unit | Defect 3 regression: three values accepted/emitted; empty/invalid rejected; no `dns` section. |
| `TestNamespaceTask214Exclusions` (`internal/policy/namespace_task214_linux_test.go`) | WSL2 Linux network namespace | LAN-to-LAN bridged TCP/UDP from a proxied MAC on an allowlisted port reaches the second LAN client without TPROXY when bridge netfilter is disabled; router-originated TCP and UDP (same OUTPUT path as Xray upstream, Hysteria2 UDP/QUIC and Observatory probes) bypass TPROXY even for proxied TCP and allowlisted UDP. |
| `TestNamespaceTask214UDPProxyRetainedOnAllowlistRemoval` (`internal/policy/namespace_task214_linux_test.go`) | WSL2 Linux network namespace | Existing UDP PROXY flow retains PROXY after the allowlist is removed while a new UDP flow follows the new DIRECT default (D-56/reconciliation). |

### 8.4 Outstanding Stage B assessment matrix

| Stage B item | Status | Evidence / classification |
|---|---|---|
| D-56 TCP affinity (existing TCP retains class; new TCP follows new policy) | PASS on target; PASS host/WSL2 | Task 214 TV-06 target evidence (mark `0x20000000` retained across `follow`→`always_direct`; new flow `0x10000000`); `TestNamespaceAffinityDirectToProxyAndProxyToDirect`, `TestNamespaceAffinityDeviceChangesAndMultipleDevices`. |
| D-56 UDP affinity, including existing UDP PROXY flow after policy change | PASS in WSL2 namespace; target partial | Existing PROXY UDP retained across PROXY→DIRECT and after allowlist removal (`TestNamespaceAffinityDirectToProxyAndProxyToDirect`, new `TestNamespaceTask214UDPProxyRetainedOnAllowlistRemoval`); target TV-06 tested TCP retention and C-01 UDP allowlist reconciliation, but not an established UDP PROXY flow across the change — remains a target-only matrix row. |
| New connections follow the new policy generation | PASS on target; PASS host/WSL2 | Target TCP/new-flow marks and generations; namespace tests; C-01 tests. |
| BLOCK behavior and existing connection affinity | Policy-level PASS host/WSL2; target fail-closed PASS; per-rule BLOCK unsupported | `TestNamespaceAffinityBlockTransitions`; target `direct_on_failure=false` fail-closed verified. Target manual stop with `direct_on_failure=false` (ModeBlock) remains target-only. Per-rule `block` action is absent from the current legacy profile model (`direct`/`proxy` lists only); D-39 normalized ordered model scenarios 278/279/288 remain unimplemented/unsupported and open. |
| LAN-to-LAN exclusion | PASS WSL2 namespace (bridge netfilter disabled); target NOT TESTED | New `TestNamespaceTask214Exclusions`; production preflight refuses enabled `br_netfilter`; AX3000T bridge/TV-01 packet-path proof remains target-only. |
| Router-local/management-plane exclusion | PASS on target; PASS host/WSL2 | Target SSH/LuCI endpoint and local bypass; `fib daddr type local return` order tests and namespace local-service tests (Task 203/214). |
| Router-originated TCP exclusion | PASS on target; PASS WSL2 | Task 201/214 target control check; namespace new test for TCP. |
| Router-originated UDP exclusion | PASS in WSL2 namespace; target NOT TESTED | New `TestNamespaceTask214Exclusions` sends router-originated UDP on allowlisted port 9999 directly; target-only row remains. |
| Xray upstream, Hysteria2 UDP/QUIC and Observatory exclusions | Source review + WSL2 router-originated pattern PASS; target no-loop NOT TESTED | There is no OUTPUT interception; TPROXY is limited to `iifname br-lan` IPv4 prerouting. New namespace test covers router-originated TCP/UDP; actual Hysteria2/QUIC and Observatory probes on AX3000T (scenario 265/266) remain target-only. |
| HTTP/TLS/QUIC sniffing and selective routing | HTTP/TLS PASS on target; config/invariant PASS host; QUIC target NOT TESTED | Defect 2 fix in `5c15cf6`; target `api.ipify.org` DIRECT via WAN and proxy catch-all verified; `quic` override configured and invariant-checked but target QUIC domain test not performed. |
| Unknown/unavailable sniffing information falls through to IP/port rules/default, never implicit DIRECT | Source/config PASS; target NOT TESTED | Explicit catch-all invariant and new routing matrix test; native sniff-failure path requires target/harness traffic. |
| All three `domainStrategy` values; unknown rejected; no Phase 6 `dns` | PASS host/WSL2; target live behavior NOT TESTED | New `TestTask214DomainStrategyStrictAndNoDNS`; profiles validation tests; Defect 3 fix. Native Xray behavior for `IPIfNonMatch`/`IpOnDemand` on target remains target-only. |
| IP/CIDR, port and ordered-rule routing (current model) | Host/WSL2 compile PASS; target selective IP/CIDR/port NOT TESTED | New matrix/order test; `profiles.Compile` honors `route_order` and saved list order. Target selective IP/CIDR/port behavior remains target-only. D-39 normalized ordered rule list (AND across condition types, OR within values, duplicate-group rejection, per-rule BLOCK) is not implemented; scenarios 278/279/288 remain open. |
| C-01 desired/applied synchronization | PASS on target; PASS host/WSL2 | Task 214 target UDP allowlist reconciliation; dedicated host/WSL2 tests (`TestC01*`), `analysis/m05-correction-c01-report.md`. Target persistence fault injection remains target-only. |
| Failed mutation, failed rollback and recovery | PASS host/WSL2; target fault injection NOT TESTED | `TestNamespaceAffinityTransactionFailureAndRollback`, `TestNamespaceTPROXYListenerGatingStalePartialFailureAndRollback`, `TestRollbackSuccessAndFailure`, Task 202/211 tests. Target injected persistence/rollback failure remains target-only. |
| Management-plane protection | PASS on target for observed endpoints | SSH sessions, ubus, LuCI static endpoint; `fib daddr type local` active in generated plans. |

### 8.5 Residual data and conntrack assessments (no router action)

- **Lingering DIRECT conntrack affinity after temporary `always_direct` changes:** during the Task 214 window 11 non-Samsung LAN devices were set to `always_direct` and later restored to `follow`. Under D-56, any flows from those devices established while `always_direct` was active retain the `DIRECT` class (`0x10000000`) until natural termination or conntrack expiry; flows created after restoring `follow` use the then-applied Capture policy. No flush, deletion, termination or Xray restart is permitted for policy application. The final target conntrack count (`131`) was natural. Exact per-flow inspection was not performed in this completion pass because no router operation was authorized. This is an expected D-56 residual effect, not a product defect; clients may close connections or wait for expiry if immediate classification change is desired.
- **Empty `assignments.json` residual:** the baseline had no `/etc/vpnmanager/assignments.json`; the product created `{"schema_version":1,"assignments":[]}` during the temporary profile test. It contains no assignment or dangling reference and has no runtime policy effect; the profile/assignment store treats it as a valid empty document. It was not removed because no router operation is authorized. Removal is optional in a future authorized cleanup window after confirming the empty document.

### 8.6 Remaining target-only verification matrix

All rows require a separate explicit owner authorization for exact router operations; none was performed in this completion pass.

| Target check | Procedure | Expected result |
|---|---|---|
| D-54 Flow Offload refusal variants | With Flow Offload software and hardware separately enabled, then with unknown/unreadable state, attempt VPN enable through API; inspect `inet vpnmanager`/rules/routes and UCI | Refusal with explicit capability error; no project table/rule/route; Flow Offload UCI/runtime unchanged; no false active claim |
| TV-01 bridge/`br_netfilter` and LAN-to-LAN on AX3000T | Read-only bridge/sysctl state; with controlled LAN test client send LAN-to-LAN traffic while capture is active; check no TPROXY counters; never change sysctl | LAN-to-LAN is L2-switched and not intercepted; enabled/unknown `br_netfilter` refuses activation; no sysctl write |
| D-56 target UDP PROXY retention | Establish persistent UDP PROXY flow on allowlisted port; change mode/allowlist through product API; continue existing flow and open new flow; inspect conntrack marks/scoped reads only | Existing UDP keeps `0x20000000`; new flow uses new class (`0x10000000` for DIRECT); no flush/termination/Xray restart |
| Target BLOCK mode (manual stop with `direct_on_failure=false`) | `direct_on_failure=false`, VPN active, call disable through product API; send controlled client TCP/allowlisted UDP/Always DIRECT traffic | VPN-intended traffic blocked; Always DIRECT works; state `DISABLED_BY_USER` (not crash); policy mode block/direct replacement as designed; no automatic Xray restart |
| Target router-originated UDP and upstream no-loop | Safe router-originated control check and selected Hysteria2/QUIC/Observatory test in authorized window (scenario 265/266); inspect listeners/Xray logs/conntrack scoped reads | Xray-originated UDP/QUIC and probes do not enter TPROXY inbound; no loop; client allowlist does not capture upstream; no secret logging |
| Target QUIC and unknown-domain sniffing | Controlled client HTTPS/HTTP/QUIC and unknown/encrypted protocol flow against profile with domain rule + IP/port rule + explicit default; inspect Xray access log | HTTP/TLS/QUIC matching uses sniffed domain with original destination; unknown domain falls through to IP/port/catch-all, never implicit DIRECT |
| Target all three `domainStrategy` values | Create/apply profiles with `AsIs`, `IPIfNonMatch`, `IpOnDemand`; invalid value via API must be rejected; inspect generated config | Unknown rejected; all three emitted only in `routing.domainStrategy`; no `dns` section; native behavior observed |
| Target selective IP/CIDR/port rules (current model) | Use temporary profile with IP/CIDR and port rules; controlled client requests; inspect Xray access log and egress | Matching traffic uses configured action; ordered rule precedence behaves as compiled; no accidental DIRECT |
| Target persistence fault injection / failed rollback | Only with a bounded, explicitly authorized method; inject mutation/rollback failure; inspect policy status, marks, rules/routes | Failed mutation cannot leave silent desired/applied divergence; failed rollback enters `POLICY_EMERGENCY`, preserves protective policy and does not switch to DIRECT |
| Reboot/autostart restoration (scenarios 242/243) | Authorized reboot window with autostart enabled/disabled and both `direct_on_failure` values | After `vpnmand` initialization policy/state follows approved behavior; no protection claim before initialization; early-boot leak risk remains accepted |
| Authenticated LuCI re-check | Authenticated browser session on current installed Build after any payload change | Pages load with honest states and no console/network errors; Task 213 evidence admissible only while UI/payload unchanged |
| Geodata updater and provisioning (281, 284–286) | With pre-provisioned `.dat` files and controlled schedule, exercise update/failure/resource scenarios; initial provisioning method is an owner decision | Native Xray updater behavior and documented limitations; no parallel downloader; owner risk acceptance recorded |
| RoutingService/manual override boundary (274–277, 287) | Audit generated `api.services`, listener, call sites; exercise two approved methods when implemented | Only approved methods called by VPN Manager; loopback listener; local-process exposure documented; implementation remains pending |
| Optional residual cleanup | In an authorized window optionally remove empty `/etc/vpnmanager/assignments.json` and let remaining DIRECT conntrack entries expire naturally | No dangling assignment; no manual conntrack deletion |

### 8.7 Verification evidence for this completion pass

| Layer | Exact command/environment | Result |
|---|---|---|
| Windows host focused | `gofmt -w` on changed Go files; `go test -count=1 ./internal/xray ./internal/profiles`; `git diff --check` | PASS: `xray` ok 0.172s, `profiles` ok 0.443s; diff check clean |
| WSL2 static | Clone `/home/user/task214-wsl-verify` at `5c15cf6` plus the four changed files copied from the Windows working tree (SHA-256 verified identical); `gofmt -l cmd internal tools`; `go vet ./...` | `gofmt` no output; `go vet` exit 0 |
| WSL2 full suite | `go test -count=1 ./...` in the clone | All packages PASS except three pre-existing environment-dependent `cmd/vpnmand` baseline failures (`TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown/enabled`) caused by no `br-lan` interface in the WSL root environment (`policy.preflight: interface br-lan probe failed`); no new failure |
| WSL2 namespace focused | `go test -count=1 -v ./internal/policy -run "TestNamespaceTask214|TestNamespaceAffinity"` | PASS: 7 affinity tests + 2 new Task 214 tests (9/9) |
| WSL2 race | `go test -race -count=1 ./internal/xray ./internal/profiles`; `go test -race -count=1 ./internal/policy -run "TestNamespaceTask214"` | PASS: `xray` 8.460s, `profiles` 1.021s, `policy` 14.046s |
| ARM64 cross-build | WSL2: Go `go1.27.4 linux/amd64`; OpenWrt SDK 25.12.6 GCC `aarch64-openwrt-linux-musl-gcc (OpenWrt GCC 14.3.0 r33311-981c978eff) 14.3.0`; `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build -trimpath -buildvcs=false -ldflags "-s -w" -o /tmp/task214-verify-vpnmand ./cmd/vpnmand`; same env `go build ./...`; `file`, `readelf -d` | PASS: static stripped `ELF 64-bit LSB executable, ARM aarch64`, no `NEEDED`; 13,172,896 bytes; SHA-256 `d3ffc165a85c8d230d0038a7a58cf7a790404ca6c0ba60fe72c96d615a8707bd`; build evidence only, not target execution |
| Target hardware | None in this completion pass | Prior Task 214 target results recorded in §5; new tests/code changes do not alter packet paths and are not claimed as target-verified |

The WSL2 copy is a temporary verification snapshot outside the repository; the existing WSL2 repository was not modified. No commit or push was performed.

### 8.8 Final working-tree status for this completion pass

- Branch: `work`, HEAD `ccba6bb86dc7e0f95d6ac633b4c4595716ec651c`; `main` and `origin/main` unchanged `4ce3471c5468049f7b92ef388629e0520783b4af`. No commit, push, merge, reset, rebase, amend, force-push, branch deletion or history rewrite performed.
- Modified tracked files (uncommitted): `internal/xray/compiler.go`, `internal/xray/compiler_test.go`, `internal/policy/namespace_linux_test.go`, `analysis/225-phase6-task214-stageb-samsung-routing-verification.md`, `analysis/23-test-plan.md`, `ROADMAP.md`, `analysis/00-README.md`.
- New untracked file: `internal/policy/namespace_task214_linux_test.go`.
- Protected existing untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` were preserved untouched and were not read, hashed, staged or modified.

### 8.9 Final classification for Task 214 completion

- Host/WSL2/ARM64 completion verification: **PASS for the executed scope**, with the new tests and Defect 3 regression passing.
- Target Stage B: **PASS WITH LIMITATIONS**, now with the explicit authorization caveat in §8.1 for corrected-build replacement and the remaining target-only matrix in §8.6.
- Phase 6 remains **not accepted/not complete**: D-06 Transaction Manager (P0–P8), D-39 normalized ordered routing model and per-rule BLOCK (scenarios 278/279/288), D-54 target refusal variants, remaining target-only packet/failure/reboot scenarios, RoutingService/manual override implementation, geodata target resource verification and Phase 7 DNS remain open.
