# Task 238 — Offline Inventory of Previous VPN Manager Installation Evidence

Date: 2026-12-30. Branch: `work`. Base commit: `c5b22d1f3cf41fd9600f5f537f9d361223b73cb0`. This is an offline, evidence-only inventory. It did not connect to the router and did not change any router or external filesystem state.

## 1. Executive summary

- The repository contains reports, documentation, scripts and local build artifacts, but it contains **no raw router logs, command captures or backup archives**. The evidence is historical and comes mainly from the Task 213, Task 214 and Task 225 reports.
- The last detailed target observation is in `analysis/225` §9 (2026-12-28): Test Build `20261228T051405Z-27b3507` (`0.2.0-task214-27b3507`) was installed; `vpnmand` was running with `intent=disabled` and `DISABLED_BY_USER`; no Xray process, listener, `inet vpnmanager` table, owned IP rule or route was present; the package-owned firewall4 admission rule `vpnmanager:tproxy-input` remained active; user data was preserved and matched recorded baseline hashes; `/etc/vpnmanager/assignments.json` remained as an empty test-created file.
- The Task 214 §7 observation of Test Build `20261227T031657Z-5c15cf6` is earlier than §9. Section 9.6 records that `5c15cf6` was replaced by `27b3507` on 2026-12-28. Both observations are preserved.
- The Task 225 record (2026-12-29) reports a non-standard APK install (`vpnmanager-0.2.0-r3.apk`) and manual residual cleanup after `tools/test-remove.sh`. Raw Task 225 evidence is not in the repository and the final router state after that cleanup is not recorded. Current router state is therefore **not established** by repository evidence.
- 56 inventory rows were consolidated in five groups: package/application files (10), OpenWrt integration (11), network resources (10), user/application data (14) and preserved/unrelated resources (11). Rows overlap where a payload file also implements an integration mechanism; counts are inventory rows, not unique paths.
- Confirmed ownership from the historical contract: the 17-file Test Build payload, Test Build manifest/staging, and application-created persistent/runtime/log files are VPN Manager-owned. Shared OpenWrt configuration, procd internals, firewall4/logrotate/DNS system state and unrelated files are system-owned. Historical existence is not proof of current existence.
- No cleanup is declared safe or authorized. A separate read-only router inspection is required before any ownership or cleanup decision.

## 2. Evidence sources inspected

Repository sources used in this task:

- `AGENTS.md` — current project rules; no change made.
- `ROADMAP.md` — Task 213/214/225/226–237 status history.
- `analysis/225-phase6-task214-stageb-samsung-routing-verification.md` — primary Task 214 target evidence (§5–§9, including §9.6 final state and §8 residual caveats).
- `analysis/224-phase6-task213-clean-reinstall-stage-a.md` — Task 213 clean removal, fresh install and baseline hashes.
- `analysis/234-task225-target-findings-record.md` — preserved owner-supplied Task 225 report summary and procedure deviation.
- `analysis/235-phase6-task226-lifecycle-recovery-report.md` — Task 225 findings/root causes, Task 226 tooling changes and no-target-execution record.
- `analysis/236-task227-fail-closed-diagnostics-report.md`, `analysis/237-task228-complete-fail-closed-diagnostics-report.md`, `analysis/238-task229-complete-fail-closed-diagnostics-and-no-manifest-removal-report.md`, `analysis/239-task230-simplified-test-build-lifecycle-report.md`, `analysis/240-task230-r1-cleanup-safety-and-json-classification-report.md`, `analysis/241-task231-simplify-test-build-lifecycle-report.md`, `analysis/242-task234-complete-full-removal-ownership-report.md`, `analysis/243-task237-dynamic-last-good-filename-prefix-report.md` — later tooling/storage changes; all state no router operation or target test.
- `analysis/207-phase6-task201-ax3000-clean-install-and-validation.md`, `analysis/209-phase6-task203-management-plane-protection-and-remediation.md`, `analysis/117-luci-rpc-contract-and-test-build-removal-report.md`, `analysis/139-router-inventory-and-cleanup-install-manifest.md`, `analysis/51-beta-v1-router-cleanup-report.md` — earlier installation, backup and cleanup evidence.
- `analysis/71-lifecycle-scripts-spec.md`, `analysis/14-stage2-decisions.md` — approved ownership/storage/lifecycle contracts.
- `tools/lib/common.sh`, `tools/test-install.sh`, `tools/test-remove.sh` — current static path allowlist, fixed data inventory, manifest and cleanup rules. These scripts are repository versions; reports show the target has not run the post-Task-225 versions.

Search for raw artifacts inside the project directory found no `.log`, `.bak`, `.backup`, `.tar`, `.tar.gz`, `.tgz`, `.zip` or extracted router backup. The only `.txt`/`.json` artifacts found were source/config files and ignored local Test Build artifacts under `build/test/task226-923a826/` and `build/test/task226-ab5e847/` (`BUILD`, `install-manifest.txt`, payload `root/`). These are local Task 226 build outputs, not router backups or target evidence.

## 3. Chronological installation/update/cleanup timeline

| Date | Event and observed state | Evidence |
|---|---|---|
| 2026-11-28 | Earlier beta-v1/Xray cleanup on AX3000T; external router backup taken outside the repository and removed from router `/tmp`. Not VPN Manager Test Build installation data. | `analysis/51` |
| 2026-12-13–2026-12-24 | Earlier Test Build installations, upgrades, LuCI validation and removals (12/16/17 payload phases). Backups referenced by Task 117 were outside the repository. | `analysis/117`, `analysis/139` |
| 2026-12-24 | Task 201 clean install after full removal; backups `/root/task201-backup-20261224/` and later `/root/task201-stageb-backup-20261224/` created. Test Builds installed with data preserved; `manifest.json` and payload verified. | `analysis/207` |
| 2026-12-24/25 | Task 203 created `/root/task203-backup-20261225/` (verified archive of `/etc/vpnmanager` and manifest), removed installed Test Build payload with manifest-driven uninstall; `/etc/vpnmanager` and existing backups preserved. | `analysis/209` |
| 2026-12-26 | Task 213 removed exact old `/etc/vpnmanager` and four `/root/task20*` backups, verified clean state, installed fresh Test Build `20261226T221728Z-3660c1d` (17 payload files), started daemon in disabled intent; fresh `/etc/vpnmanager` had settings and profiles, `backup/` and `last-good/` directories; no manifest existed before install. Admission include installed but not active until later reload. | `analysis/224` |
| 2026-12-27 | Task 214 Stage B installed/replaced corrected Test Builds `7fa71af` and `5c15cf6` with data preserved; authorized `fw4 reload` activated the admission rule; controlled tests ran; final state had `20261227T031657Z-5c15cf6` installed, `vpnmand` running disabled, no Xray/table/rule/route, baseline data hashes restored, admission rule remains, empty `/etc/vpnmanager/assignments.json` created during temporary profile test. Corrected-build install authorization recorded as NOT VERIFIED. | `analysis/225` §1–§8 |
| 2026-12-28 | Task 214 §9 replaced `5c15cf6` with Test Build `20261228T051405Z-27b3507` (17/17 files, manifest installed); tests completed; final state restored to disabled intent, 3 servers/12 devices/profiles preserved, admission rule remains, temporary `/tmp/task214*` files/profiles/sessions removed; standard router logs and installed Test Build remain. | `analysis/225` §9 |
| 2026-12-29 | Task 225 owner-supplied report: Test Build assembled/installed as `vpnmanager-0.2.0-r3.apk`, package `postinst` enabled/started service; three Major findings; manual removal of empty directories and a lock file plus `fw4 reload` after `tools/test-remove.sh` completed. Raw artifacts unavailable; final state not recorded. | `analysis/234` |
| 2026-12-29–2026-12-30 | Tasks 226–237 changed repository code, tests, documentation and Test Build tooling only. All reports state no router operation, target test, activation or cleanup. Task 237 changed new snapshot filename code to `ovpnmngr_`; it is not deployed to the router. | `analysis/235`–`analysis/243`, `ROADMAP.md` |

## 4. Consolidated resource inventory

Legend for ownership: **App** = confirmed VPN Manager-owned; **User** = user/application data; **Temp** = temporary/test artifact; **Shared** = confirmed shared/system-owned; **Hist** = historical only; **Unc** = uncertain.

### A. Package and application files

| ID | Exact path/identifier or group | Type / first known | Last known evidence | Recorded operation | Ownership / confidence |
|---|---|---|---|---|---|
| A1 | `/usr/sbin/vpnmand`, `/usr/bin/xray`, `/usr/libexec/vpnmanager/vpmtestctl` | Payload binaries; earlier installs, fresh Task 213 install | Task 214 §9.6: 17/17 payload matched; xray pinned SHA `1d2987a9…` | Installed/replaced by Test Build; vpmtestctl is Test Build-only helper (removed from official APK payload) | **App**, high for payload identity; current presence **Unc** after Task 225 |
| A2 | `/etc/init.d/vpnmanager`, `/etc/logrotate.d/vpnmanager`, `/lib/upgrade/keep.d/vpnmanager`, `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft`, `/usr/share/vpnmanager/defaults/settings.json` | Integration payload; Task 213 | Task 214 §9.6; admission hash `93067419…` | Installed; old build replaced; payload removal preserves data | **App**, high; current presence **Unc** after Task 225 |
| A3 | `/usr/share/luci/menu.d/luci-app-vpnmanager.json`, `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json`, `/www/luci-static/resources/view/vpnmanager/{overview,profiles,subscriptions,server,devices,logs,datetime}.js` | LuCI/rpcd payload; Task 117 onward | Task 213/214 installed 17 files; LuCI viewed Task 213 | Installed/replaced; serves LuCI views | **App**, high; current presence **Unc** |
| A4 | `/etc/vpnmanager-test/manifest.json` (directory `/etc/vpnmanager-test/`) | Test Build manifest; Task 201 onward | Task 214 §9.6: manifest `installed`, SHA `35e24c63…`; Task 225 unknown | Written by installer; removed on cleanup only after checks | **App/Test Build**, high; current presence **Unc** |
| A5 | `/tmp/vpnmanager-test/` staging and `.vpmtmp.*` temporary files | Installer staging/temporary; Task 213/214 | Task 213 says staging removed; Task 214 says `/tmp/task214*` staging removed | Created and removed by installer/update | **Temp**, high; current presence **Unc** |
| A6 | `/etc/vpnmanager/` persistent root (`0700`) | Application data root; Task 201/213 | Task 214 §9.6 exists with data; Task 225 unknown | Created/preserved; fresh Task 213 state | **User/App**, high ownership; current presence **Unc** |
| A7 | `/tmp/vpnmanager/runtime.json`, `/tmp/vpnmanager/.xray-*.json`, `/tmp/vpnmanager/tx/{journal.json,previous-settings.json,previous-xray.json,previous-marker.json}`, `/var/run/vpn-manager/xray.pid`, `/etc/crontabs/.vpnmanager-cron.*` | Runtime/temporary files; created by daemon/installer as needed | Task 214 final daemon running; Xray temp only while running; temp cron files are transient | Generated at runtime; transaction backups/cleanup; Xray temp removed on stop | **Temp/App runtime**, high ownership; current presence **Unc** |
| A8 | `/var/log/vpnmanager/vpnmanager.log` (+ `.1.gz`), `/var/log/vpnmanager/xray/access.log`, `error.log` (+ `.1.gz`) | Logs; earlier installs/Task 213 onward | Task 214 reports standard router logs remain; rotation configured | Created by daemon/logrotate; ordinary removal preserves | **App runtime/log**, high; current presence **Unc** |
| A9 | `.tmp-*` files inside managed directories and `/etc/crontabs/.vpnmanager-cron-*` | Atomic/temporary artifacts; storage/cron code | Task 237 report confirms naming unchanged; Task 234 preserves `.tmp-*` | Created/removed by atomic writer; no inventory; not automatically deleted | **Temp**, high; current presence **Unc** |
| A10 | `/root/task201-backup-20261224/`, `/root/task201-stageb-backup-20261224/`, `/root/task202-backup-20261224/`, `/root/task203-backup-20261225/` | Router-side backup directories; Task 201/203 | Task 213 explicitly removed all four; no later report recreates them | Created for recovery/comparison; removed Task 213 | **Hist**, high for removal at Task 213; current presence **Unc** if later restored externally |

### B. OpenWrt integration

| ID | Resource | First known / last known | Operation and evidence | Ownership / confidence |
|---|---|---|---|---|
| B1 | procd service instance `vpnmanager` managed by `/etc/init.d/vpnmanager` | Task 201 onward; Task 214 final `vpnmand` PID `31898`, state `DISABLED_BY_USER` | Started/stopped by init; installer never creates autostart; Task 214 boot ID unchanged | **App service**, high; current status **Unc** after Task 225 |
| B2 | `/etc/rc.d/*vpnmanager*` autostart links | Task 117 noted none; Task 213/214 enabled rc 1, no links | Test Build installer forbids/never creates; official APK `postinst` may enable service; Task 225 procedure deviation makes current link **Unc** | **Shared/uncertain ownership**; never infer owned link from target path |
| B3 | `/etc/crontabs/root` exact owned logrotate line: `0 4 * * * /usr/sbin/logrotate /etc/logrotate.d/vpnmanager ... # vpnmanager-logrotate` | Task 213/214 single line; unrelated-line hash unchanged | Added by installer/APK; exact line removed on cleanup; Task 225 unknown | **App-owned entry inside shared file**, high contract; current presence **Unc** |
| B4 | `/etc/logrotate.d/vpnmanager` rotation stanza | Task 213/214 installed payload | Installed/removed with payload; points to `/var/log/vpnmanager` logs | **App**, high; current presence **Unc** |
| B5 | `/etc/hotplug.d/` VPN Manager files | No VPN Manager hotplug file in repository payload or target reports | None created by current lifecycle contract | **Shared/none**, high; preserve unrelated files |
| B6 | `/etc/uci-defaults/` VPN Manager files | None found in payload/reports | No uci-defaults integration; `/etc/config/vpnmanager` not used | **Shared/none**, high |
| B7 | `/etc/config/vpnmanager` | Explicitly not created; Task 139/213/AGENTS storage contract | Never introduced; single config source is JSON in `/etc/vpnmanager` | **Confirmed absent by design**; preserve unrelated `/etc/config` |
| B8 | `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft` | Task 213 installed; Task 214 admission rule observed active | Installed payload; activated by `fw4 reload`; removal requires native reload and exact admission disappearance | **App payload**, high; current include/admission **Unc** after Task 225 |
| B9 | rpcd/LuCI integration: ACL/menu/views (A3), temporary rpcd sessions | Task 117 onward; Task 214 sessions destroyed | Payload installed/removed with Test Build; temporary sessions destroyed after tests | **App payload**, high; temporary sessions **Temp** |
| B10 | ubus objects: `vpnmanager`, `.audit`, `.backup`, `.config`, `.devices`, `.diagnostics`, `.logs`, `.maintenance`, `.operation`, `.policy`, `.profiles`, `.servers`, `.subscriptions` | Task 213/214 13 objects registered while daemon running | Registered by daemon at startup; disappear when daemon stops/removed | **App runtime**, high; current presence **Unc** |
| B11 | `/tmp/lock/procd_vpnmanager.lock` | Task 117 found and manually removed after removal; procd-managed service runtime | Generated by procd when service registered; not in app static payload; later reports do not mention it | **Shared/procd runtime, uncertain ownership**; do not delete automatically |

### C. Network resources

| ID | Resource | First known / last known evidence | Operation and ownership | Confidence / caveat |
|---|---|---|---|---|
| C1 | `inet vpnmanager` nftables table, chains and sets (including TPROXY/udp_allow/always_direct policy structures) | Active during Task 214 tests; absent at Task 214 §9.6 final | Created/removed by Policy Manager; no table remains in disabled final state | **App runtime policy**, high; current presence **Unc** |
| C2 | `inet fw4 input` admission rule comment `vpnmanager:tproxy-input` (matches owned fwmark, LAN ingress, TCP/UDP accept) | Task 213 include installed; Task 214 active count 1 at final | Package-owned include loaded by `fw4 reload`; only authorized firewall change reported | **App-owned effect in shared fw4 table**, high; current presence **Unc** |
| C3 | TPROXY listener TCP/UDP `:18081` (observed `tcp/udp :::18081`) | Only while Xray active in Task 214; absent final | Owned by Xray Manager; no second listener; absent with disabled intent | **App runtime**, high; current presence **Unc** |
| C4 | Policy routing mark/fwmark `0x1000` and lookup table `1000`; conntrack class bits `0x10000000`/`0x20000000` observed | Task 214 active tests; conntrack entries observed naturally, never flushed | Policy Manager owns fwmark/ip rules/marks; entries expire naturally | **App runtime policy**, high contract; current runtime state **Unc** |
| C5 | `ip rule` for table `1000` (observed priority `32765`) | Active during Task 214; absent final | Policy Manager installs/removes; `ip rule` baseline hash matched Task 213 after cleanup | **App runtime**, high; current presence **Unc** |
| C6 | route table `1000` entry `local default dev lo` and table 1000 absence at baseline | Active during Task 214; absent final | Policy Manager owns; baseline route hash matched | **App runtime**, high; current presence **Unc** |
| C7 | Conntrack entries/marks for test traffic and IPv4 NAT/conntrack state | Read-only observations during Task 214; no flush/delete | Not persistent policy; natural expiry; no manual deletion reported | **Shared kernel runtime**, not owned persistent data; current entries **Unc** |
| C8 | Xray loopback API/Observatory `127.0.0.1:18085` | Observed while Xray active Task 214; absent with no Xray | Xray Manager owns listener; loopback-only contract | **App runtime**, high; current presence **Unc** |
| C9 | DNS: `/tmp/resolv.conf`, no router-global DNS manager/policy | Task 213 baseline hash `7d680675…`; Task 214 no DNS policy change | Shared OpenWrt DNS remains; no VPN Manager DNS files; Phase 7 not implemented | **Shared**, high; preserve |
| C10 | Flow Offload UCI options (`firewall.@defaults[0].flow_offloading`, `flow_offloading_hw`) and flowtables | Task 213 baseline absent/disabled; Task 214 temporarily changed and restored absent/disabled | Owner/shared firewall setting; app refuses activation if enabled/unknown and never changes it | **Shared**, high; preserve; current state should be confirmed read-only |

### D. User and application data

| ID | Exact path/identifier | First known / last known evidence | Recorded operation and ownership | Confidence / caveat |
|---|---|---|---|---|
| D1 | `/etc/vpnmanager/settings.json` | Task 213 fresh default hash `a10ca2f9…`; Task 214 final same hash, revision `455562921`, intent disabled | App-created/authoritative user data; preserved across reinstall; never deleted by ordinary removal | **User**, high; current value **Unc** after Task 225 |
| D2 | `/etc/vpnmanager/settings.candidate.json` | Storage/candidate contract; exact target report presence not stated | Candidate config data; owned by engine through Storage | **User**, high contract; current presence **Unc** |
| D3 | `/etc/vpnmanager/settings.confirmed.json` | Confirmed marker contract; exact target report presence not stated | Confirmation marker data; written by transaction/engine | **User/App data**, high contract; current presence **Unc** |
| D4 | `/etc/vpnmanager/settings.candidate.lock` | Candidate store contract; no target report detail | Runtime lock for candidate serialization; not user content | **Temp/App runtime**, current presence **Unc** |
| D5 | `/etc/vpnmanager/devices.json` (and `.pre-migration` historical) | Task 201/203 had device records; Task 214 final 12 devices, all `follow`, hash `06b21f7b…` | Device Manager data; restored after temporary `always_direct` changes; preserved | **User**, high; current content **Unc** |
| D6 | `/etc/vpnmanager/profiles.json` | Task 213 fresh built-in profiles; Task 214 final built-in only, hash `89139879…` | Profile data; temporary profile removed; preserved | **User**, high; current content **Unc** |
| D7 | `/etc/vpnmanager/assignments.json` | Absent Task 213 baseline; created as empty `assignments: []` during Task 214 temporary profile test; hash `97868ecc…` at final | Temporary/test-created empty file left in persistent data; Task 214 explicitly records it was not removed | **Temp residual / User-data location**, high existence at Task 214 final; current presence **Unc**; preserve until authorized owner decision |
| D8 | `/etc/vpnmanager/subscriptions.json` | Earlier imports; Task 214 final hash `15cb17b6…` | Subscription data preserved; Task 214 reports 3 servers/subscriptions state unchanged | **User**, high; current content **Unc** |
| D9 | `/etc/vpnmanager/servers.json` | Earlier imports; Task 214 final 3 servers, hash `8c10d334…` | Imported server data; preserved; no credentials reproduced in reports | **User**, high; current content **Unc** |
| D10 | `/etc/vpnmanager/audit.jsonl` (+ `.1`) | Task 203 backup included audit; fixed storage contract | Audit log data; preserved by ordinary removal; rotation/use owned by app | **User/App data**, current presence **Unc** |
| D11 | `/etc/vpnmanager/xray/config.json` | Task 203 backup covered xray config; fixed storage contract | Generated/confirmed Xray configuration data; preserved with data | **User/App data**, current presence **Unc** |
| D12 | `/etc/vpnmanager/last-good/` and legacy `lg-<snapshot-id>.json` snapshots | Task 213 fresh empty `last-good/` directory; Task 214 no snapshot file listed; Task 237 changes new writes only in code | Dynamic snapshots are app-owned user data; legacy files must remain readable/untouched; new `ovpnmngr_lg-*.json` not deployed to router | **User**, high directory ownership; snapshot contents/presence **Unc**; Task 234 rule frozen |
| D13 | `/etc/vpnmanager/backup/` and `/etc/vpnmanager/backup/config.json.pre-migration` | Task 213 fresh empty `backup/` directory; Task 203 backup included backup domain | App-owned backup directory; migration backup only if legacy `config.json` exists; no legacy migration in Task 213 | **User/App data**, high directory; current contents **Unc** |
| D14 | `/etc/vpnmanager/config.json` legacy migration input | Historical migration path; Task 213 explicitly no legacy config before fresh install | Would be migrated once with backup; not created by current install | **Hist/absent**, high for Task 213; current presence **Unc** |

### E. Preserved or unrelated system resources

| ID | Resource | Evidence and recorded operation | Ownership / preservation |
|---|---|---|---|
| E1 | `/etc/config/firewall` | Task 213 baseline hash `8facf175…`; Task 214 temporary Flow Offload UCI values restored and firewall hash matched | **Shared/system**, preserve; app does not own UCI file |
| E2 | `/etc/config/dhcp` | Task 213 baseline `024d98b7…` unchanged; Task 214 baseline comparison | **Shared/system**, preserve |
| E3 | `/etc/config/network` | Task 213 baseline `bbe52b60…`; Task 214 unchanged | **Shared/system**, preserve |
| E4 | `/etc/config/system` | Task 213 baseline `637af637…`; Task 214 unchanged | **Shared/system**, preserve |
| E5 | `/etc/crontabs/root` unrelated lines | Task 213/214 unrelated-line hash `e3b0c442…` unchanged | **Shared/system** except exact owned line; preserve unrelated entries |
| E6 | `/tmp/resolv.conf` | Task 213 baseline hash `7d680675…`; Task 214 no DNS change | **Shared/system**, preserve |
| E7 | OpenWrt packages/services: `firewall4`, `logrotate`, `uhttpd`, `dnsmasq`, `network`, `firewall`, SSH/LuCI/ubus | Task 213 preflight and final checks; Task 214 final management endpoints available | **Shared/system**, preserve; do not treat as app-owned |
| E8 | Old beta-v1/Xray components (`/etc/xray`, beta scripts, `/root/xray-backups`, old `xray-core` package) | Task 55 cleanup removed them; historical only, not current VPN Manager installation | **Hist/shared**, do not resurrect or remove as current app data |
| E9 | Previous `/root/task20*` backup directories | Created Task 201–203, removed Task 213; no repo copies | **Hist**, preserve only if unexpectedly present and owner confirms; not current app payload |
| E10 | Test/verification tooling paths `/tmp/vpmtools`, `/tmp/vpm160-backup`, `/tmp/task205-src`, `/root/task205-src` and isolated WSL clones | Mentioned as preserved/external in older reports; no later confirmation of cleanup; not in current static app inventory | **Temp/uncertain, not app payload**, do not infer current presence or ownership |
| E11 | External router backup archives referenced by reports (`C:\Users\user\vpn-manager-router-backups\...`, Task 117 `router-backup.tar.gz`, Task 201/203 `/root/task20*` archives) | Reports state not in repository; contents not inspected; not restored | **External/historical**, not project files; no credentials copied |

## 5. Ownership classification and confidence

- **Confirmed VPN Manager-owned (historical contract):** 17 Test Build payload paths, Test Build manifest/staging, `/etc/vpnmanager` subtree and its fixed/dynamic data files, application-created runtime/lock/log paths, managed firewall4 include and its admission-rule effect, app-owned ubus objects, and exact crontab line. Confidence is high for the contract and for observations at Task 213/214; **not** high for current presence after Task 225.
- **Confirmed user data:** `settings.json`, candidate/confirmed files, `devices.json`, `profiles.json`, `assignments.json`, `subscriptions.json`, `servers.json`, `audit.jsonl`, `xray/config.json`, `last-good/`, `backup/`. Ordinary removal must preserve these.
- **Confirmed shared/system-owned:** `/etc/config/{firewall,dhcp,network,system}`, unrelated crontab lines, `/tmp/resolv.conf`, procd internals, base packages/services, Flow Offload settings and kernel conntrack state. VPN Manager interaction does not make them app-owned.
- **Temporary/test artifacts:** installer staging, atomic temp files, Xray runtime temp config, transaction backups, cron temp files, Task 214 temporary profiles/files/sessions, and the empty `assignments.json` residual. Only the residual is persistent; its removal is not authorized by this inventory.
- **Historical only:** beta-v1 cleanup, old `/root/task20*` backups, prior Test Build versions, Task 214 temporary test files and Task 225 APK-install state.
- **Uncertain:** current installed package/Test Build state, current payload/manifest presence, rc.d link, procd lock, current `/etc/vpnmanager` file contents, current admission rule/policy/process state, and whether Task 225 cleanup removed all app resources.

## 6. Backup coverage and comparison

- **No backup files are present in the project directory.** Searches for common backup/archive/log extensions found only ignored local `build/test/task226-*` Test Build outputs; source reports state Task 117 and Task 201/203 backups are outside the repository.
- **Task 201 backup (`/root/task201-backup-20261224/`):** created before Task 201 clean reinstall; recorded contents were `etc-vpnmanager.tar.gz` (archive of prior `/etc/vpnmanager`), old `manifest.json` and `baseline.txt`; report gives hashes/sizes but no extracted contents. It is a pre-clean-install backup of the prior Test Build state, not the current Task 214 state. Task 213 removed it.
- **Task 201 Stage B backup (`/root/task201-stageb-backup-20261224/`):** post-Stage-A/pre-correction snapshot with `etc-vpnmanager.tar.gz` and baseline files; partial/backup-for-comparison, not restored. Task 213 removed it.
- **Task 202 backup (`/root/task202-backup-20261224/`):** present before Task 213 and recorded as removed there; no contents or completeness details are in the repository.
- **Task 203 backup (`/root/task203-backup-20261225/`):** report states 11 archive entries covering settings, servers, subscriptions, profiles, devices, audit, backup, last-good and xray config, plus `manifest.json`, `contents.txt`, `SHA256SUMS` verified OK. It is an intermediate pre-removal recovery backup, not a Task 214 post-install state; Task 213 removed it.
- **Task 117 router backup (`router-backup.tar.gz`):** external backup of four application files and manifest, not in repository, not restored; historical earlier phase.
- **Task 55 beta backup:** external sysupgrade-style backup of old beta state, contains secrets and is not in repository; unrelated to current VPN Manager data.
- Because no extracted backup is available in the project, direct content comparison is impossible. The only comparison possible is metadata and reported path lists: Task 213/214 reports consistently record a 17-file Test Build payload; current repository allowlist in `tools/lib/common.sh` also lists 17 payload files. Exact per-file hashes from Task 214 are not available for comparison; local `build/test/task226-*` manifests belong to a later repository build and do not represent the router.

## 7. Contradictions and unresolved questions

1. **Task 214 final build appears as two values.** `analysis/225` §7 (2026-12-27 end) records `20261227T031657Z-5c15cf6` installed. §9.6 (2026-12-28) records that `5c15cf6` was replaced by `20261228T051405Z-27b3507`. The later observation supersedes it only for the installed Test Build at that time; both are preserved.
2. **Task 214 summary says baseline hashes restored, but `assignments.json` was created during testing.** Report clarifies the file was absent from baseline and remained as an empty valid document; it is a recorded residual, not a hidden mismatch. Its current presence is unverified.
3. **Task 225 cleanup is incomplete in the historical record.** The preserved report says manual removal of empty directories and a lock file plus `fw4 reload` was needed after `tools/test-remove.sh`. Raw Task 225 artifacts and final router state are absent. Task 226 tooling changes were not installed on the router, so they cannot be assumed to describe the state after Task 225.
4. **APK versus Test Build state after Task 225 is uncertain.** Task 225 installed the Test Build as an APK (`vpnmanager-0.2.0-r3.apk`), contrary to D-58/D-59/D-60. The repository has no verified final state showing whether the package, rc.d link, manifest, data or residual files remain.
5. **Current scripts differ from the scripts used on target.** Tasks 226–234 changed install/remove checks and Task 237 changed last-good code writes, but every later report states no router operation. Repository behavior is not evidence of router behavior.
6. **No raw target logs/backups.** The repository has no `.log`, archive or router command capture to resolve the above; only reports and local build artifacts exist.
7. **Task 225 `op-4` unexplained.** The Task 225 record keeps an unexplained `config.apply` entry as an open observability lead; it does not establish current state or ownership.

## 8. Resources that must be preserved

- All `/etc/vpnmanager/` user/application data, especially `settings.json`, `settings.candidate.json`, `settings.confirmed.json`, `devices.json`, `profiles.json`, `assignments.json`, `subscriptions.json`, `servers.json`, `audit.jsonl`, `xray/config.json`, `last-good/` (including legacy files), and `backup/` contents.
- Existing legacy last-good snapshots (`lg-*.json`); Task 237 requires them readable and untouched. Do not rename, migrate or delete them.
- All shared OpenWrt/system files: `/etc/config/*`, unrelated `/etc/crontabs/root` lines, `/tmp/resolv.conf`, system packages/services, procd internals and Flow Offload/DNS settings.
- Unknown files, symlinks, directories and temporary patterns inside managed roots; Task 234’s ownership rules preserve them. This inventory does not authorize deleting any of them.
- Existing logs/runtime/locks on ordinary removal only as provided by the approved workflow; no ad hoc cleanup from this analysis.

## 9. Resources that may be candidates for later cleanup (not authorized)

- Installed Test Build payload/manifest/staging if a later read-only inspection finds them still present after Task 225; candidate evidence: Task 214 installed build and Task 225 claims cleanup, but final state is not recorded. Caveat: first prove current package/process/manifest ownership and use only the approved lifecycle path.
- Empty `/etc/vpnmanager/assignments.json` created by the Task 214 temporary profile test; Task 214 explicitly says it has no runtime policy effect and optional removal requires an authorized window after confirming it is empty. Caveat: it is inside user data and ordinary removal must preserve user data.
- Legacy `/etc/vpnmanager/last-good/lg-*.json` files or unexpected `.tmp-*` files: candidates only if present and owner-authorized; Task 234 rule is frozen and current script only recognizes legacy snapshot names. Do not delete unknown or near-match names.
- Router-side `/root/task20*` backup directories or `/tmp/task214*` files: reports say removed by Task 213/214; if present, they are historical artifacts and require separate owner decision, not automatic app cleanup.
- `/tmp/lock/procd_vpnmanager.lock`, `/tmp/vpmtools`, `/tmp/vpm160-backup`, `/tmp/task205-src` and similar helper artifacts: historical/tooling or procd-owned, not confirmed VPN Manager payload; do not delete as part of application cleanup without ownership proof.

## 10. Exact evidence still required to establish current router state

A separate explicit read-only router inspection is required. At minimum, inspect only these narrowly scoped resources:

1. Package/service state: `apk info -e vpnmanager`, `apk info -e xray-core`; `/etc/init.d/vpnmanager` presence and `enabled`/`running`; `pidof vpnmand`, `pidof xray`; `/etc/rc.d` links targeting the init script.
2. Test Build state: `/etc/vpnmanager-test/manifest.json` presence/status/validation, helper presence, and `/tmp/vpnmanager-test`; compare current payload path presence/hashes with the manifest or fixed 17-path allowlist.
3. Filesystem inventory: exact `/etc/vpnmanager` file list (including `last-good/` direct children, `backup/`, `.tmp-*`, hidden files), `/var/log/vpnmanager`, `/tmp/vpnmanager`, `/var/run/vpn-manager`, `/etc/crontabs/root`, and only the specific historical backup/helper paths named above.
4. Network state: `nft` table `inet vpnmanager` and admission rule in `inet fw4 input`; IPv4 rules/routes for table `1000`; listener `:18081`; loopback API `:18085`; Flow Offload UCI/flowtable state; `/tmp/resolv.conf`; optional read-only conntrack mark observations. Do not modify or flush any of them.
5. Data integrity: read-only hashes/validity of fixed data files and current settings status; confirm whether `assignments.json` is still empty and whether any legacy last-good snapshot exists; do not display secrets.
6. Management safety: confirm SSH, LuCI and ubus remain available and record exact commands/results; no writes, reloads, kills, restores or deletions during inspection.

## 11. Explicit non-change statement

No router connection, router inspection, installation, removal, update, activation, service restart, reboot, UCI/firewall/routing/DNS/conntrack change, traffic test or hardware test was performed by Task 238. No file outside the project directory was modified; no backup was extracted, restored or overwritten. This report records evidence only. Cleanup is not declared safe or authorized; the owner must review this inventory before any later step.
