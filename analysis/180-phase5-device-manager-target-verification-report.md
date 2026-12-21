# Phase 5 — Device Manager AX3000T Target Verification Report

| Parameter | Value |
|---|---|
| Date | 2026-12-21 |
| Scope | Minor shell-quoting correction in `analysis/179`, real AX3000T target verification of the Phase 5 Device Manager, fixes for confirmed target defects, final independent audit |
| Branch / start | `work`; start `2ec56efaf8f870289e6f0f5fda4ab7860091defe` |
| Commits | `0ef1b8a` and `9d44e21` (documentation quoting); `587e274` (LAN-scope symlink fix); `5a92ce4` (Devices UI text rendering fix); report commit at `work` HEAD |
| Tested Test Build | `20261221T045848Z-5a92ce4`, source commit `5a92ce498715f65f532a69a5f8e5ce6f602171da`, `build_sha256` `57a5f172843fa60c25754df1a881f41ff5539dfa6ecbced81a35e52b4e3573db` |
| `main` / `origin/main` | `2721d068f1c93a2056fdc319aedc0c709590647f` (unchanged) |
| Phase 5 status | Target-verified for the items below; controlled mutation and migration items remain **BLOCKED**; **not accepted, not release-ready** |
| Final status | `READY FOR OWNER REVIEW` |

Status vocabulary: **PASS**, **FAIL**, **BLOCKED**, **NOT APPLICABLE**. A target
test is PASS only when the expected result was observed on the target. Host
tests and synthetic browser replies do not count as target backend results.
No household MAC address, hostname, IP address, session ID, token, credential
or WAN address is recorded in this report.

## 1. Router and baseline

| Item | Observed |
|---|---|
| Model | Xiaomi Mi Router AX3000T |
| Firmware | OpenWrt 25.12.6 `r33311-981c978eff`, `mediatek/filogic`, `aarch64_cortex-a53` |
| Baseline package | No VPN Manager package, no `/usr/sbin/vpnmand`, no Xray binary, no LuCI files, no `vpnmanager.devices` ubus object, no `/etc/init.d/vpnmanager` |
| Baseline data | `/etc/vpnmanager` existed with `settings.json`, `profiles.json`, `servers.json`, `subscriptions.json`, `backup/`, `last-good/`, `xray/`; no `devices.json`, no `audit.jsonl` |
| Backup before changes | `/tmp/vpm5-backup` with copies of `/etc/config`, `/etc/vpnmanager`, `/etc/crontabs` and SHA-256 hashes |
| LAN bridge | `br-lan`; `/sys/class/net/br-lan` is a symlink to `../../devices/virtual/net/br-lan`; `brif` ports: `lan2`, `lan3`, `lan4`, `phy0-ap0`, `phy1-ap0` |
| Discovery tools | `ip-full` 6.18.0-r2 (`/sbin/ip` -> `/usr/libexec/ip-full`); `/sbin/bridge` absent; `rpcd-mod-iwinfo` present; hostapd APs `phy0-ap0` and `phy1-ap0` |
| Storage | Overlay 57.6 MB total; free 54.2 MB before installation; `/tmp` 116.7 MB with 114.3 MB free after cleanup |
| Service baseline | Not installed; autostart absent |

The matching Test Build was built in WSL2 from the exact pushed commit, using
the pinned ARM64 Xray binary (`1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`).
The Test Build install/remove scripts and the existing `/tmp/vpmtools` recovery
path were used; no APK installation was performed.

## 2. Documentation and Phase 5 corrections

1. **Shell quoting Minor (documentation).** `analysis/179` now uses shell
   variables for interface names and double-quoted escaped JSON so `$SID`
   expands: `IFACE=phy0-ap0`, `ubus call hostapd.$IFACE get_clients`,
   `ubus call iwinfo assoclist "{\"device\":\"$IFACE\"}"`,
   `ubus call vpnmanager.devices list "{\"ubus_rpc_session\":\"$SID\"}"`.
   Both `service vpnmanager restart` examples now use
   `/etc/init.d/vpnmanager restart`. Commits `0ef1b8a` and `9d44e21`.
2. **Major target defect `587e274` — LAN scope rejected the sysfs symlink.**
   On the target `/sys/class/net/br-lan` is a symlink. `lanScope` and
   `BridgeFDBSource` used `os.Lstat` and rejected a symlink, so `neighbors` and
   `bridge_fdb` returned `lan_scope_unavailable` and discovery was `degraded`.
   The fix follows the sysfs path with `os.Stat` and checks that it is a
   directory. Regression test `TestLanScopeFollowsSysfsSymlink` added.
   Confirmed on target: before the fix both sources failed; after the fix both
   path checks passed and `neighbors` reported `ok`, `bridge_fdb`
   `not_installed`, and discovery `limited`.
3. **Major security defect `5a92ce4` — stored XSS in the Devices view.**
   LuCI `E()` treats a bare string child as HTML (`innerHTML`). Device labels,
   DHCP hostnames and RPC error text were passed as bare strings, so a label
   with HTML markup was inserted as markup; the browser test executed the
   injected handler. Dynamic values now use a text-node array helper. The
   sandbox records bare-string HTML (`rawHtml`), and `check-devices.js` tests
   HTML-like labels and error text. Confirmed on target after the fix: the
   markup renders as escaped text, no element is created and no handler runs.
4. No Critical defect remains. No known Critical or Major Phase 5 defect is open
   after these two fixes.

## 3. Installed build verification

| Check | Result |
|---|---|
| Installed manifest | `build_id=20261221T045848Z-5a92ce4`; `build_sha256` matches |
| Source commit | `5a92ce498715f65f532a69a5f8e5ce6f602171da` in `BUILD` |
| Payload | 16 files installed; `vpnmand` `954ed73d…`; `devices.js` `0eb5cf8b…`; `vpnmand` binary unchanged from the LAN-scope fix build |
| ACL file | Installed; declares `list`, `rename`/`set_mode`, and `delete` in separate groups |
| Data preservation | `settings.json`, `profiles.json` unchanged during install/remove; `devices.json` and `audit.jsonl` preserved across the second install |
| Service | Running; 13 `vpnmanager*` ubus objects; autostart disabled (`/etc/rc.d` has no link) |
| Network state | Xray not running; no VPN route or listener; `network`, `firewall`, `wireless`, `dhcp`, `rpcd`, `system` hashes equal baseline |

## 4. Discovery verification

### 4.1 Sources on the target

| Source | Existence and API/command | Returned data and status | Role | Result |
|---|---|---|---|---|
| `dhcp_leases` | `/tmp/dhcp.leases` read | 9 leases; hostnames and IPv4 values parsed; `ok` | Hint only, never presence | PASS |
| `neighbors` | `/sbin/ip neigh show`; LAN scope from `br-lan` and `brif` ports | IPv4 and IPv6 entries, states `REACHABLE`, `STALE`, `FAILED` and flag `router`; LAN devices only; `ok` after fix | Authoritative only for `REACHABLE` | PASS |
| `wifi` | Pure-Go ubus calls: `iwinfo devices`, `hostapd.<iface> get_clients`, `iwinfo assoclist` for `phy0-ap0` and `phy1-ap0` | Real hostapd output includes `assoc` and `authorized`; associated/authorized clients confirm online; `ok` | Authoritative for associated and authorized clients | PASS |
| `bridge_fdb` | Optional `/sbin/bridge`; path check only | Binary absent; `not_installed`, reason `optional_tool_absent`; state `limited` | Supporting only; never fresh | PASS |

### 4.2 Classification observed on target

- Final state: `discovery.state = limited`, sources `dhcp_leases=ok`,
  `neighbors=ok`, `wifi=ok`, `bridge_fdb=not_installed` with
  `reason=optional_tool_absent`.
- Final list: 12 stored devices, 6 `online` in the Online section and 6
  `offline` in the Offline section.
- `REACHABLE` LAN neighbours confirmed online (for example the plug, the
  vacuum and the desktop client).
- Authorized Wi-Fi association confirmed online for clients whose neighbour
  entry was `STALE`; both AP interfaces were exercised through the real
  hostapd/iwinfo output.
- `STALE`, `FAILED`, DHCP-only and neighbour-hint records were never marked
  online. The six offline records included DHCP-only entries and stale
  neighbour-only entries.
- **Partial source failure observed:** before the symlink fix, the real
  `degraded` state was observed (`neighbors` and `bridge_fdb` both
  `unavailable` with `lan_scope_unavailable`). The three DHCP-only clients were
  `presence=unknown`, `deletable=false`; they were not marked offline and no
  mass offline transition or deletion occurred. Fresh WiFi/neighbour evidence
  remained online.
- **LAN scope:** all 12 stored MACs came from DHCP leases or `br-lan`
  neighbours. No WAN interface MAC, router-local MAC, multicast address or
  `self` bridge entry appeared. Host tests cover WAN and non-LAN neighbour
  exclusion.
- **Dynamic FDB:** no live FDB data exists because the tool is absent. Host
  tests verify that dynamic FDB is supporting only and `permanent`/`self`/
  `local` rows are excluded.
- **Timeout/failure:** source timeout is 2 s and failures are sanitized to
  fixed codes (`timeout`, `read_failed`, `call_failed`, `parse_error`,
  `lan_scope_unavailable`, `optional_tool_absent`); host tests cover these.
  No destructive failure was injected on the live router.
- **No network changes:** none of the four sources writes DHCP, Wi-Fi, bridge,
  firewall or routing configuration.

## 5. API and ACL verification

Temporary rpcd sessions were created over SSH with per-role `session grant`
entries matching the installed ACL groups. They also received the baseline
`luci-base` capabilities (`uci.get`, `uci.changes`, `luci.getFeatures`,
`file.list`, `session.access`, `uci` read `luci`) that real LuCI accounts
receive; without these, the standard LuCI header emits unrelated
`Access denied` session errors. Sessions were destroyed after the test.

| Check | Observed result | Status |
|---|---|---|
| `list` permissions | read: `control=false, admin=false`; control: `control=true, admin=false`; admin: `control=false, admin=true` | PASS |
| `session.access` matrix | list allowed for all three groups; rename/set_mode only for control; delete only for admin; all other combinations `false` | PASS |
| No SID / invalid SID / forged `user` without SID | `VM_ERR_FORBIDDEN` | PASS |
| read `rename`, `set_mode`, `delete` | `VM_ERR_FORBIDDEN`; no change | PASS |
| control `delete` | `VM_ERR_FORBIDDEN` | PASS |
| admin `rename`, `set_mode` | `VM_ERR_FORBIDDEN` | PASS |
| Unknown argument (`user`, `actor`) with valid SID | `VM_ERR_INVALID_ARGUMENT`; structured code and message; actor cannot be forged | PASS |
| Malformed MAC, missing argument, non-string argument | `VM_ERR_INVALID_ARGUMENT` | PASS |
| Invalid label (control character) | `VM_ERR_VALIDATION` | PASS |
| Invalid mode (including `temporary_direct`) and unknown MAC for mode | `VM_ERR_INVALID_ARGUMENT` / `VM_ERR_NOT_FOUND` | PASS |
| `delete` missing `confirm`, `confirm:false`, non-boolean `confirm` | `VM_ERR_INVALID_ARGUMENT` | PASS |
| `delete` unknown MAC | `VM_ERR_NOT_FOUND` | PASS |
| Admin `delete` on an online device | `VM_ERR_CONFLICT`; record unchanged | PASS |
| Authorized no-op `rename` (`""`) and `set_mode` (`follow`) | Success, item returned, `devices.json` hash and mtime unchanged, no audit entry | PASS |
| Authorized real rename/set_mode/offline delete | Not executed on household records; no dedicated test record | **BLOCKED** |
| Error safety | Errors contain only code/message, no SID, MAC list, IP or stack | PASS |

## 6. Persistence, audit, storage and migration

| Check | Observed result | Status |
|---|---|---|
| Initial file creation | `/etc/vpnmanager/devices.json` created by discovery, schema v2, file mode 0600, directory 0700, only `id`, `label`, `mode` per record; 12 records; all modes `follow`; no timestamps/observations | PASS |
| Repeated refresh without new MAC | Repeated `list` calls left SHA-256 `14a6d518…` and mtime unchanged; no temporary files in `/etc/vpnmanager` | PASS |
| Restart persistence | `/etc/init.d/vpnmanager restart` changed the PID; `devices.json` byte-identical; list after restart returned the same 12 items (6 online, 6 offline); first list after restart did not rewrite the file | PASS |
| Atomic publication | No `.tmp-*` or `.pre-migration` leftovers; single file replacement through Storage; host tests cover outcome handling | PASS |
| Audit JSONL format | `/etc/vpnmanager/audit.jsonl` present with 2 valid JSONL records; fields include `seq`, `ts`, `actor`, `source`, `object`, `field`, `old`, `new`, `result`, `undoable`; no IP, hostname or secret | PASS (observed) |
| Audit source | The two records came from concurrent external root LuCI activity during the test window: one existing device mode changed `follow` → `always_direct` and back `follow` at `04:32:59Z` and `04:33:18Z`; not initiated by verification tooling | Observed |
| Audit persistence | Audit file hash stayed `cf5427a6…` across service stop/start and restart | PASS |
| Controlled mode/rename/delete audit | Not executed on household devices; no dedicated approved test record | **BLOCKED** |
| v1 migration on target | No real v1 `devices.json` fixture exists in `/etc/vpnmanager` backups; replacing the live file with an artificial fixture is prohibited | **BLOCKED** |
| Migration and malformed file handling | Host tests pass (invalid/duplicate/ambiguous file refused without overwrite; backup verified; write outcome cases) | PASS (host only) |
| Device limit | Host test covers 256-record limit and no eviction; alive limit reached not induced on target (would require adding many records) | PASS (host only) |

## 7. LuCI browser verification

Real headless Google Chrome `159.0.8154.108` against the router, with the real
LuCI mount and authenticated `sysauth_http` session cookies. No view module was
called manually. Screenshots and scripts were temporary and are removed.

| Check | Result | Status |
|---|---|---|
| Devices page loads for read, control and admin roles | HTTP 200; no login form; 12 cards; Online section before Offline; 6 online/6 offline | PASS |
| Labels, MAC, IP, hostname, mode | All cards render display name, MAC, `Follow routing`; IP and hostname shown when known; no literal `null`/`undefined` | PASS |
| Limited banner | `Дополнительный источник данных об устройствах недоступен; основные данные получены.` shown | PASS |
| Always DIRECT explanation and MAC randomization note | Both present on every role page | PASS |
| Role controls | read: no rename/mode/delete; control: rename and mode on every card, no Delete; admin: Delete only on the 6 offline cards | PASS |
| Delete confirmation | Admin dialog shows device display name and data-loss warning; dismissing sends no delete RPC | PASS |
| No unsupported controls | No Temporary DIRECT, groups, profile assignment, merge, bulk, statistics, blocklist controls | PASS |
| Requests and polling | Only `uci.changes` and `vpnmanager.devices.list`; one list call per page open; no polling in 3.5 s wait | PASS |
| Console/page/network errors | 0 page exceptions, 0 failed requests, 0 console errors for all roles | PASS |
| Real error state | With service stopped, page shows `Не удалось загрузить устройства: RPC call to vpnmanager.devices/list failed with error -32000: Object not found`; no stack or source path; page errors 0; service restarted afterwards | PASS |
| Empty, degraded, limit reached | Real browser with only the `devices.list` reply replaced in the browser (router data not changed): distinct empty/limited and empty/degraded messages, degraded unknown hint with no Delete, limit warning, created-data unchanged | PASS (UI only; synthetic reply) |
| Always DIRECT card and HTML-like label | Synthetic card shows `Always DIRECT`, bypass explanation, select options `follow`/`always_direct`, literal HTML-like label escaped as text, no element created, no script execution; no page errors | PASS (UI only; synthetic reply) |
| Live empty database | Not produced; live `devices.json` was not replaced | **BLOCKED** |
| Real non-root OS/LuCI users | Only the root account exists; role separation tested with temporary rpcd sessions and installed ACL file | **BLOCKED** |

## 8. Lifecycle, resources and failure handling

| Check | Observed result | Status |
|---|---|---|
| Start and restart | Start/restart via `/etc/init.d/vpnmanager`; PID changes; 13 ubus objects; persistent records and audit file intact | PASS |
| Own daemon/timer/polling | Only `vpnmand` runs; no Xray process; no new daemon, timer or poller; browser observes one list per page open | PASS |
| Network/UCI effects | No firewall, routing, DNS, Xray or UCI changes; Xray remains stopped (`intent=disabled`); no listener | PASS |
| Resource observations | `VmRSS` 15,540 kB; 7 threads; single `list` ~20 ms; 5 list calls + 4 s idle used 4 user and 3 system clock ticks; overlay 23.7 MB used / 30.9 MB free with package | PASS (observed) |
| Host failure handling | `go test` passes for `internal/devices`, `internal/audit`, `internal/api`, `internal/ubus`; covers source timeout/failure, malformed data, corrupt/ambiguous file, limit, storage publication, audit failure and rollback outcomes | PASS (host only) |
| Live destructive failure injection | Not performed; prohibited for live router | **NOT APPLICABLE** on target |

## 9. Changes made to the target and restoration

- Installed the Test Build through the documented install script; the previous
  state had no package. The installer added the marked logrotate crontab line;
  the pre-existing marked autoupdate crontab line was already present and was
  preserved. Automatic start remains disabled.
- Discovery created `/etc/vpnmanager/devices.json` with 12 records. External
  root LuCI activity during the test window changed two existing
  subscription-related files and toggled one device mode twice; these are not
  verification changes and were preserved. External changes changed
  `servers.json` and `subscriptions.json` from the baseline hashes.
- All temporary rpcd sessions except the built-in session and the existing root
  session were destroyed. Temporary `/tmp/vpm5`, build directories, browser
  scripts, screenshots and npm modules were removed. `/tmp/vpm5-backup` remains
  as the pre-change backup; `/tmp/vpmtools` and `/tmp/vpm160-backup` were not
  touched.
- Final state: Test Build `20261221T045848Z-5a92ce4` installed; service running;
  Xray stopped; autostart disabled; overlay 23.7 MB used; `/tmp` 114.3 MB free.
- Final hashes equal the baseline for `network`, `firewall`, `wireless`, `dhcp`,
  `rpcd` and `system`; `settings.json` and `profiles.json` unchanged from
  baseline. The added logrotate line, `devices.json`, `audit.jsonl` and the
  external subscription/server changes remain.

## 10. Result summary

| Area | Status | Note |
|---|---|---|
| Documentation quoting correction | PASS | `0ef1b8a`, `9d44e21` |
| Exact build installed and verified | PASS | `5a92ce4`, matching manifest/hashes |
| Discovery sources and LAN scope | PASS | `neighbors` symlink defect fixed |
| Classification and partial source failure | PASS | Real degraded observation before fix; final `limited` state |
| API and ACL matrix | PASS | Temporary sessions with installed ACL groups |
| Validation, delete confirmation and conflict | PASS | No household record changed |
| Controlled authorized mutation and audit | BLOCKED | No dedicated test record; no household mutation |
| Storage creation, refresh and restart persistence | PASS | Schema v2, unchanged after restart |
| Audit JSONL format and restart persistence | PASS | Observed external root mode-change entries |
| v1 migration on target | BLOCKED | No real v1 fixture; live replacement prohibited |
| Browser LuCI normal, roles and error state | PASS | Chrome 159; real target data and real error |
| Browser synthetic empty/degraded/limit/AlwaysDIRECT/XSS | PASS | UI-only interception; no target data change |
| Live empty database and real non-root accounts | BLOCKED | Not available without changing live state/data |
| Lifecycle, resource and no-network-change checks | PASS | No Xray, no timers, no UCI changes |
| Failure handling destructive injection | NOT APPLICABLE on target | Host tests PASS |
| Phase 5 out-of-scope features (IPv6 policy, DNS, interception, groups, etc.) | NOT APPLICABLE | Excluded by D-21 and Phase 5 scope |

## 11. Host and independent audit evidence

- Host Go checks after the LAN-scope fix: `go test -count=1 ./internal/devices
  ./internal/audit ./internal/api ./internal/ubus`, `go vet ./...`,
  `gofmt -l internal/devices` (empty) and `git diff --check` all passed.
- WSL2 race check: `go test -race -count=1 ./internal/devices` passed at
  `587e274`.
- LuCI host checks after the XSS fix: `check-devices.js`, `check-artifacts.js`,
  `test-artifacts.js`, `check-rpc-contract.js`, `check-ui-hygiene.js`,
  `check-datetime.js`, `check-profiles-assign.js`, `check-profile-state.js` and
  `check-logs.js` all passed. The known pre-existing `check-rpc-errors.js`
  overview assertion and Windows `cmd/vpnmand` flock failures from Report 179
  were not rerun; they are outside the changed files.
- Independent diff review: the final code changes are limited to the LAN-scope
  symlink handling and its regression test (`587e274`) and Devices view text
  rendering, sandbox HTML tracking and regression test (`5a92ce4`). The rest is
  documentation. No architecture, API, ACL, storage contract, mode set or
  networking behavior was expanded.

## 12. Remaining limitations and accepted risks

1. Controlled successful rename/set_mode/offline deletion and their audit
   records were not run on the live router because no dedicated test record was
   approved. The authorized no-op path, permission denial, validation, conflict
   and external root mode-change audit evidence cover the remaining surface.
2. v1 migration was not run on the target because no real v1 fixture exists.
   It remains covered by host tests only.
3. Live empty, degraded and limit states were not produced against the live
   database; they were verified in the real browser with an intercepted list
   reply and in the host sandbox. The real degraded source failure was observed
   at the API level before the symlink fix.
4. The router has only the root LuCI account; ACL groups were tested with
   temporary rpcd sessions carrying the same grants as the installed ACL file.
5. The external root LuCI activity during the test window changed subscription
   data and audited two mode changes. It was not caused by verification; those
   user changes were preserved and are not part of the test result.
6. The cross-file residual risk between `devices.json` and `audit.jsonl`
   described in Report 179 §2.2 remains as documented; no new failure was
   observed.
7. The Test Build remains installed and the service remains running for owner
   review; autostart is disabled and Xray is stopped. The installer's marked
   logrotate line remains.

**Final status: `READY FOR OWNER REVIEW`.** Phase 5 is not accepted and is not
merged into `main`. Controlled mutation, migration and real non-root account
tests remain **BLOCKED** as stated above.
