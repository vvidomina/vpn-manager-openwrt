# Task 260 — Test Build replacement and real-server routing verification

## 1. Summary and result

Task 260 replaced the installed Task 258 Test Build with a fresh ARM64 Test Build built from the current `work` source and verified the installation, firewall admission activation, Device Manager isolation/restore and limited router traffic behavior on the Xiaomi AX3000T.

**The real-server routing scenarios could not be performed.** The router has no saved server and no saved subscription:

- `vpnmanager.servers.list`: `total: 0`, `items: []`.
- `vpnmanager.subscriptions.list`: `items: []`.
- `/etc/vpnmanager` contains only `settings.json`, `profiles.json`, `devices.json`, `settings.candidate.json`, `geodata.json`, the empty `backup/`, `last-good/` and `tx/` directories, and the lock file. `servers.json`, `subscriptions.json` and `assignments.json` do not exist; a bounded read-only search under `/etc`, `/root`, `/tmp`, `/opt`, `/srv`, `/www` and `/usr/share` found none.
- Only the built-in `Restricted` and `Default` profiles exist; `active_profile_id` and `applied_profile_id` are empty.
- The engine requires at least one enabled server and enabled runtime intent to activate any profile; no synthetic or substituted server was created.

Therefore INSTALLATION passed, but ROUTING VERIFICATION is **PARTIAL / NOT TESTED** for the real-server, Global Direct, Global Proxy, selective BLOCK/PROXY, rule-order, UDP and D-56 scenarios. A working DIRECT request and management access do not prove those scenarios.

No production code, API, ACL, routing semantics, subscription parsing, HAPP import, UI or Test Build tooling was changed. Only this report and a minimal `ROADMAP.md` status entry were added in the documentation commit containing this report.

## 2. Baseline and final commits

- Repository: `vvidomina/vpn-manager-openwrt`, branch `work` only.
- `work` HEAD at task start: `e999c4f0ca3b151c6dda46dae251fb21d073b206`.
- Task259 source code commit: `2099e4f14878ea8ba13a71087b035cc29970037b`. The only difference between `2099e4f` and task-start `e999c4f` is the Task259 report, so the built source code matches Task259 source. Task259 host evidence is reused where source and environment are unchanged.
- `main` and `origin/main`: `4ce3471c5468049f7b92ef388629e0520783b4af` (unchanged; not modified or pushed).
- Final `work` commit: the documentation commit that contains this report; no implementation commit was made in Task260.
- No reset, rebase, amend or force-push. `AGENTS.md` and `tools/build-test.sh` were not changed.

## 3. Previous installed Test Build and new Test Build

### 3.1 Previously installed Test Build

Read-only preflight before removal:

- `/etc/vpnmanager-test/manifest.json`: `build_id=20270101T040007Z-4116dbb`, `version=0.2.0-lifecycle`, `build_sha256=2bfb0a3a508070ebc98d2773db05b7b033fe05f91b9f4c9bb89ab6283cb76e8b`, `status=installed`, `installed_at=2027-01-01T04:02:15Z`.
- `vpmtestctl validate-manifest` returned rc 0.
- Installed payload included `profiles.js` SHA-256 `d51978a66a9cdcb023947a26ec437de86c7b69d7ef783296df96afa96a8f5535`, `vpnmand` `fa5efd6fa108c9fc4559cfcec60849f46df35255ef1518438f2a7a0429b73f23`, `xray` `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`.
- Service `inactive`; no `vpnmand` or `xray` process; no VPN Manager nftables table or IP rule; persistent intent `disabled`.

### 3.2 New Test Build

Built with the unchanged existing workflow, new output directory `build/task260-test`, without installing anything first:

- Command: `XRAY_BIN=/home/user/t220-sdk-backup/root/usr/bin/xray OUT=build/task260-test VERSION=0.2.0-lifecycle GOOS=linux GOARCH=arm64 CGO_ENABLED=0 sh tools/build-test.sh` (rc 0).
- `BUILD_ID`: `20270101T122717Z-e999c4f`
- `SOURCE_COMMIT`: `e999c4f0ca3b151c6dda46dae251fb21d073b206`
- `VERSION`: `0.2.0-lifecycle`
- `GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`
- `BUILT_AT`: `2027-01-01T12:27:21Z`
- `BUILD` SHA-256: `9231198d6ee19e038bd6dd81f7c1e721c98d9bb16d3c7d51957c0ee89b78292d`
- `install-manifest.txt` SHA-256: `8d75c12b50fc20b1e387d5914e065741ac4dc22af2d20dd9d9e1c14950d6c763`
- Built and installed `profiles.js` SHA-256: `10be60ee3e519b5368e6334cd85ae732025b942c1d754ba723a4e7beea73f646`
- Built and installed `xray` SHA-256: `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` (30,015,648 bytes)
- Number of payload files: 17.

No focused host test was rerun: the source files are byte-identical to Task259 commit `2099e4f`, whose focused Go, pinned-Xray and DOM-sandbox checks passed; the new build was validated directly by the successful build and install manifest verification.

## 4. Removal and installation results

All router operations used only the designated scripts after dry-run checks. The staging directory was `/tmp/vpm260-src` on the router; it was a new task-specific directory and was removed at the end.

- `tools/test-remove.sh --dry-run`: rc 0; listed the 17 payload files to delete; stated ordinary removal preserves `/etc/vpnmanager/`, GeoData, logs, runtime and locks; no changes made.
- `tools/test-remove.sh` (ordinary mode, no `--all`, no `--confirm-delete-data`): rc 0. Removed 17 payload files and the manifest; `/etc/vpnmanager/` data and `/usr/share/xray/` remained; owned logrotate cron line was removed as documented.
- `tools/test-install.sh --dry-run` with `VPNM_TEST_SRC=/tmp/vpm260-src/build/task260-test`: rc 0; 17 files; build `20270101T122717Z-e999c4f`; no changes made.
- `tools/test-install.sh`: rc 0. Installed the payload and manifest; service was not started, autostart was not enabled and firewall was not reloaded by the installer.

Post-install verification:

- `/etc/vpnmanager-test/manifest.json` SHA-256 `8056f94037fcee48c3bed8ddef9406a25a2eb720e46ff8459d405919bf76137a`; `build_id=20270101T122717Z-e999c4f`, `build_sha256=a970c586466fc83b5407ba127c988a69ec7b88661b7aa8b8b1755ddce5221bef`, `status=installed`, `installed_at=2027-01-01T12:29:01Z`; `validate-manifest` rc 0.
- All 17 installed file SHA-256 values match the manifest; modes are correct; owner/group are `root:root` (uid/gid 0). Key hashes: init script `4795e711…`, logrotate `42260253…`, keep.d `3a3e34c0…`, xray `1d2987a9…`, vpmtestctl `29262abb…`, vpnmand `fa5efd6f…`, menu `d868a471…`, admission include `93067419…`, ACL `a4f013a6…`, defaults settings `a10ca2f9…`, profiles.js `10be60ee…` (short prefixes).
- Service `inactive`; `enabled` returns nonzero; no `/etc/rc.d` VPN links; no `vpnmand`/`xray` processes; no VPN Manager nftables rules; IP rules default.
- Persisted data hashes before removal, after removal, after installation, and after final restore are identical:
  - `settings.json` `a10ca2f93529748e6f3418768f78b225c404154db48bfc4abad9066f488cb86f`
  - `profiles.json` `e84379118c7884c7423e5499c2ccbf59f6186dec44322666f34ec3f2092a04d9`
  - `devices.json` `d6cff9d986db621f6b6ad4787b80d08ff628b35c8d25418a15d6fffd221437f9`
  - `settings.candidate.json` `949d45dd6333c049e2e0532e21093b68733a7186807e80461c119cc3f7a1af56`
  - `geodata.json` `bf01dc01bb8586d8c3e52b38d1669713cced941757a9d0b74edb9b762ee9f265`
- `/usr/share/xray` remained empty; `geodata.json` remained `{"schema_version":1,"datasets":[]}`; `/etc/crontabs/root` contains only the owned logrotate line after install.

## 5. Preflight and offline recovery findings

### 5.1 Router preflight (read-only)

- OpenWrt `25.12.6 r33311-981c978eff` (aarch64), uptime 7 days, target Xiaomi AX3000T.
- `/etc/openwrt_release`, CPU architecture and installed manifest matched the installed ARM64 Test Build.
- VPN Manager service inactive, no Xray, no policy nftables/table/IP rules; nftables tables only `inet fw4`.
- Management access available: SSH login worked; uhttpd listening on 22/80/443; LuCI `/` HTTP 200, `/cgi-bin/luci/...` 403 without session, static `profiles.js` 200; rpcd/ubus working.
- Flow Offload UCI keys `firewall.@defaults[0].software_flow_offloading` and `hardware_flow_offloading` were unset; the API reported `software=disabled`, `hardware=disabled`, `warning=false`.
- Device Manager had 14 records (11 online, 3 offline), all mode `follow`; Samsung SM-A500F was present and was the only permitted test client.
- No saved server/subscription/profile beyond the two built-ins; GeoData registry had no datasets; `/usr/share/xray` was empty.
- Owned firewall admission include `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft` was present (SHA-256 `93067419ab56af05b0d5d42ffe245f77089e66e45b7ea0d611f9ea35d42cc9be`) but was not yet loaded into runtime `inet fw4 input` (no reload had occurred since the previous install).

### 5.2 Offline failure/recovery analysis before installation/activation

No activation was performed in Task260 because no server exists. Before the state-changing operations, the following recovery properties were checked from the installed service script, authoritative persistent settings, manifest and existing lifecycle workflow:

- **Autostart/reboot:** Test Build autostart is disabled; no `/etc/rc.d` link exists or is created by install. `settings.json` has `intent: disabled`; a reboot or service start would keep Xray stopped and create no interception. `procd` owns only `vpnmand`; the service script has bounded stop waits (20 s for daemon exit and 10 s for Xray singleton lock). Installation/removal never starts the service.
- **Management plane:** SSH, LuCI (uhttpd) and rpcd/ubus are independent system services. Firewall4 input keeps `policy drop` with loopback, established/related, LAN and WAN management chains intact; the owned admission include only accepts packets marked `0x1000` on `br-lan` for TCP/UDP and adds no listener exception. If activation were attempted later, SSH/LuCI remain reachable and `vpnmand` stays available for diagnostics because `procd` supervises `vpnmand`, not Xray.
- **Partial initialization/failure:** With intent disabled, start creates only runtime/ubus objects and does not start Xray or policy. If later enabled-intent initialization or apply fails, the existing fail-closed transaction/Policy Manager behavior and admin `vpnmanager.config.recover` path are the recovery mechanisms; no automatic Xray restart or implicit DIRECT bypass is introduced. These enabled-intent failure paths were not exercised here because activation was blocked by the missing server.
- **Removal/install recovery:** The designated scripts are ownership-aware, preserve `/etc/vpnmanager` and `/usr/share/xray`, validate the manifest before payload operations, and keep the previous data intact; ordinary removal was dry-run first. No manual package commands, ad-hoc cleanup or `--all` were used.
- **Firewall reload:** The only firewall change was the authorized native `fw4 reload` needed to load the installed owned admission include. `fw4 check` passed before and after; UCI firewall configuration hash was unchanged (`64aab98c69d7ff0ed35a60c359063ea29c387fe8fb4aec669f7eafe9515af277`). Runtime ruleset pre-hash `9ce2eb3c8e065565baddcff9f42fd63dcdc0f552b2cb6aeaba24b2f0c2f49f7d` became `5860b750a10326fe6344449bd07d7b6dcf2f0b886d50cfe925855999403ca151`; the diff added only the owned rule `meta mark 0x00001000 iifname "br-lan" meta l4proto { tcp, udp } accept comment "vpnmanager:tproxy-input"` plus firewall counter resets. No unrelated rule or config changed. After reload, policy preflight details became empty and `mismatch`, `backend_mismatch`, `recovery_required` were false.

## 6. Device isolation and traffic evidence

Before traffic generation, all 14 Device Manager records were enumerated through the API, including offline records. Samsung SM-A500F was identified unambiguously as one record; all other 13 devices were set to `always_direct` through the supported API and read back as `13/13` `always_direct`. Samsung's mode was set per scenario and read back. No MAC addresses, household hostnames or personal identifiers are recorded in this report.

Isolation was performed and verified before Scenario 1 and again before the management-plane check (Scenario 8). Other devices were passive-check only; no traffic was generated from the PC, router or other devices. After tests, all 14 records were restored to `follow`; readback was `14/14 follow`, `desired_always_direct` count 0, and `devices.json` returned to baseline hash `d6cff9d9…`.

| Scenario | Preconditions and result | Verdict |
|---|---|---|
| 1 — DIRECT baseline and Always DIRECT device override | 14 devices enumerated; 13 others `always_direct`; Samsung set to `always_direct` and read back. No server exists, so no profile was active (`active_profile_id` empty; `intent=disabled`; Xray not running; policy inactive). One controlled ADB-shell request from Samsung to `https://api.ipify.org` returned an IPv4 literal whose SHA-256 `c5336ae1…e6693d` exactly matched the router `pppoe-wan` local address hash; stderr was empty. This proves the Samsung DIRECT egress path. The required check that Always DIRECT overrides an active selected profile's PROXY rules could not be run because no profile could be selected/activated without a server. | **PARTIAL** |
| 2 — Global Direct | Cannot apply any profile: `vpnmanager.servers.list` reports 0 servers, and the engine refuses activation with no enabled server; `profiles.apply` also requires enabled runtime intent. No traffic generated. | **NOT TESTED** — blocked by missing configured server |
| 3 — Global Proxy through real server | No real server or subscription exists on the router; no synthetic server was substituted. No Xray start or proxy readiness possible; no traffic generated. | **NOT TESTED** — blocked by missing configured server |
| 4 — Selective PROXY/DIRECT/BLOCK | No active selective profile could be applied for the same reason; no BLOCK/PROXY rule was exercised. | **NOT TESTED** — blocked by missing configured server |
| 5 — Rule order and condition matching | No active profile could be applied; no rule-order, AND/OR, port-match or catch-all traffic test was performed. | **NOT TESTED** — blocked by missing configured server |
| 6 — UDP behavior | No active policy or UDP allowlist test possible; no allowlist entry was created. | **NOT TESTED** — blocked by missing configured server |
| 7 — D-56 connection affinity | No policy change could be applied and no persistent-flow test was performed; no conntrack flush or connection termination occurred. | **NOT TESTED** — blocked by missing configured server |
| 8 — Management-plane protection | Isolation verified again. No tested VPN policy was active (blocked by missing server), so this is a pre-activation baseline check only. From Samsung: router HTTP `/` = 200, LuCI profiles endpoint = 403 (authentication required; reachable), static `profiles.js` = 200, router SSH banner = `SSH-2.0-`; router-side localhost HTTP = 200/403/200; `vpnmand` exposed 13 ubus objects while running. Read-only nft inspection showed only `inet fw4` with the owned admission rule, no `inet vpnmanager` table, no TPROXY chains and no VPN OUTPUT path. | **PARTIAL** — baseline management access passed; active-policy protection not tested |

No `FAIL` result was observed in the scenarios that could run. Conclusive real-server routing verification is blocked, not passed.

## 7. Final state, management access and cleanup

- New Test Build `20270101T122717Z-e999c4f` remains installed; manifest validates (rc 0); installed `profiles.js` hash matches built artifact; 17 files match.
- `vpnmand` stopped; `/etc/init.d/vpnmanager status` = `inactive`; `enabled` returns nonzero; no `/etc/rc.d` VPN links; no `vpnmand` or `xray` process after stop.
- VPN intent remains `disabled`; no Xray process/config; no `/etc/vpnmanager/xray`; no `inet vpnmanager` table or chain; IP rules default; flow-offload UCI keys unchanged/unset. Only the owned firewall4 admission rule remains active.
- Persisted data restored to exact baseline hashes (section 4); all 14 device modes restored to `follow`; no temporary profiles were created or removed; built-in profiles only; GeoData intact.
- `/etc/vpnmanager/audit.jsonl` was created by the product during the authorized device-mode operations; it is the normal owned audit log and no data files were changed by it.
- Management access at final state: SSH login works; LuCI `/` = 200, profiles endpoint = 403 without session (reachable), static `profiles.js` = 200; rpcd/ubus session get returned rc 0 before destroy.
- Temporary rpcd session destroyed; `sid.txt` removed; router staging `/tmp/vpm260-src` and task temporary files removed; no task `/tmp` leftovers.
- No reboot, no conntrack flush, no UCI/DNS/IPv6 change, no Flow Offload change, no manual package operation, no full removal, no traffic test from the router or any non-Samsung device.

## 8. Subscription-to-HAPP routing investigation (research only)

The complete subscription URL was **not accessible from existing saved application data**: there is no saved subscription or server record on the router (API lists are empty and the files are absent). The URL was not guessed or requested again. No subscription URL, token, UUID, credential or sensitive response content is included here.

1. **Does the actual subscription contain or reference routing data?** Unknown — the saved subscription record and URL do not exist on the router, so its response could not be inspected.
2. **Can the current implementation discover and retrieve it?** No. Current subscription parsing handles server entries and server settings only; it contains no routing metadata, `DEFAULT.JSON` reference detection or HAPP routing retrieval. HAPP/provider JSON import is a separate explicit user action (`happ://routing/onadd/...` link or raw provider JSON such as the RoscomVPN `DEFAULT.JSON` schema) through `happ_preview`/`happ_import`.
3. **Can the existing HAPP importer represent its rules without semantic loss?** From code inspection, the importer maps known fields (`Name`, `GlobalProxy`, `RouteOrder`, `DomainStrategy`, `DirectSites/ProxySites/BlockSites` and IP lists, GeoIP/GeoSite URLs) into the normalized ordered profile model, preserving `RouteOrder` when present (or requiring explicit user confirmation when missing/unrecognized) and preserving `DomainStrategy`. Known differences and limits remain: `GlobalProxy=true` is mapped to an explicit PROXY default with rules retained as exceptions and flagged as a semantic difference; HAPP DNS fields (`RemoteDNS*`, `DomesticDNS*`, `DnsHosts`, `FakeDNS`) are deferred to Phase 7 and not applied; `UseChunkFiles` is unsupported. Without the actual payload, its specific field set and GeoData references remain unknown.
4. **Can the resulting profile be associated with the subscription's servers without manual user assignment?** No automatic association exists. Imported HAPP profiles are saved as ordinary normalized profiles; the normalized model selects one active profile in settings, while server-to-profile assignments remain a legacy/manual mapping exposed by `vpnmanager.profiles.assign` (with restricted-profile matching rules). There is no subscription-to-routing-profile linkage or automatic server association.
5. **Smallest compatible implementation path and unknown product decision:** the smallest future path would be to detect an optional routing reference in the subscription response, fetch it only through an explicit user confirmation using the existing HAPP preview/import pipeline, and then offer/associate the imported profile with the imported server set through the existing profile/selection model—no new routing engine or parser semantics. The exact subscription response format and whether it exposes routing metadata at all are unknown; also unknown is how the provider associates routing profiles with individual servers (restricted vs normal) and whether the referenced `DEFAULT.JSON` uses only importer-supported fields. This task did not implement any part of that path.

No subscription parsing, HAPP import, profile semantics, server assignments, APIs or UI were changed.

## 9. Non-blocking Phase 8 UX observations

These are design inputs only and did not affect Task260 scope or acceptance:

- Multi-value routing conditions still use comma-separated text input; a future visual multi-value selector/chips design would reduce syntax errors.
- Rule construction should make condition grouping, AND across condition types, OR within one condition type, order and resulting action understandable without requiring Xray terminology knowledge.
- Ordinary profile construction should stay task-focused; raw JSON, rule technical IDs and diagnostics should remain available only in advanced/closed details.
- Keep the Task259 task-oriented navigation and the Imported / Deferred / Unsupported HAPP result classification.

## 10. Remaining defects, limitations and risks

- **Blocking for real-server verification:** no configured server or subscription exists on the router. The owner must restore/add the configured server or subscription (or provide access through the supported application workflow) before Scenarios 2–7 and the active-policy part of Scenarios 1 and 8 can be verified. No credentials were invented or substituted.
- **Subscription investigation blocked:** the saved subscription URL is unavailable, so actual subscription routing discovery and association remain unresolved research questions.
- **Firewall admission rule:** the owned `vpnmanager:tproxy-input` rule is now active in `inet fw4 input` after the authorized reload. It accepts only mark `0x1000` on the LAN bridge; no interception or VPN policy is active while intent is disabled. This matches the Task214 target state.
- **No production changes:** Task259 Builder UX was exercised only through host DOM checks; no real-Chrome smoke or visual review was performed in Task260. The installed `profiles.js` is served (HTTP 200) but its rendered UI was not visually checked.
- Task259's documented limitations remain: no user-facing generated-config Preview; HAPP DNS deferred/`UseChunkFiles` unsupported; GeoData not auto-downloaded; subscription-to-HAPP association not automatic.
- The router's `audit.jsonl` records the authorized device-mode test operations; persistent settings/profiles/devices/candidate/geodata hashes are unchanged.

## 11. Statuses

Statuses are kept separate; none implies another.

- **Implemented:** NOT APPLICABLE for product code — no production implementation change in Task260; report and minimal roadmap status only.
- **Host-tested:** Task259 host evidence reused because source is unchanged from `2099e4f`; no new host test run for Task260.
- **Built:** PASS — ARM64 Test Build `20270101T122717Z-e999c4f`, `SOURCE_COMMIT=e999c4f…`, 17 files, hashes recorded in section 3.
- **Installed:** PASS — ordinary remove and install both rc 0 after dry-runs; manifest validates rc 0; all 17 installed files match hashes/modes/ownership; autostart disabled; data preserved.
- **Router-tested:** PARTIAL — replacement install, owned firewall admission reload, device isolation/restore, DIRECT egress baseline and baseline management-access checks passed on AX3000T; real-server PROXY/Global Direct/selective/order/UDP/D-56 scenarios and active-policy checks NOT TESTED because no server/subscription exists.
- **Browser-tested:** NOT PERFORMED — only HTTP availability of the installed static view was checked (200); no real-browser interaction or visual review.
- **Independently audited:** NOT PERFORMED.
- **Hardware-tested:** PARTIAL — installation and limited DIRECT/management checks passed on AX3000T; full real-server routing verification NOT TESTED.
- **Owner-accepted:** NOT ACCEPTED.
- **Phase 6:** NOT ACCEPTED.

## 12. Evidence

Task evidence is outside the repository in `/home/user/work/task260-work/`: build logs, preflight logs, removal/install dry-run and real logs, post-install hash/state logs, firewall pre/post reload logs and ruleset hashes, API status/config/servers/subscriptions/profiles/devices/policy responses, device isolation/restore logs, DIRECT egress hash comparison, final-state log and cleanup log. Temporary session secret and router staging files were removed. No credentials, session IDs, router credentials, MAC addresses, subscription URLs, UUIDs, VPS addresses or sensitive response content are recorded in this report.
