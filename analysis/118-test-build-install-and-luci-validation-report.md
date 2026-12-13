# Task 118 — Corrected Test Build installation and authenticated LuCI validation

**Date:** 2026-12-13
**Branch:** `work` (not merged)
**Base:** `737586190ded5b672b9b72504782a8c8c66148f2`
**Installed Test Build:** `20261213T050223Z-ef2b70c`
**Source commit:** `ef2b70c726c00680372209a6884b149682292c50`
**Router:** Xiaomi AX3000T, OpenWrt 25.12.6 `r33311-981c978eff`, `aarch64_cortex-a53`

Status vocabulary used below:

- **verified on target router** — the command ran on the AX3000T and its output was read;
- **verified in an authenticated browser** — the real LuCI page was loaded with a valid
  rpcd session cookie and the real view module ran against the live daemon;
- **not verified** — not executed or not observed.

## 1. Result

1. The exact Test Build `20261213T050223Z-ef2b70c` is installed on the AX3000T.
   The installed manifest names 12 payload files, `build_sha256` is
   `12bd0b48da63e515d145775adf1946a855aa0dbcd6fed0174492dd1f84d43bc2`, and every
   file hash matches the build artifact. Xray SHA-256 is
   `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`.
2. The service starts and stops under procd. `vpnmand` ran as procd instance
   `instance1` (PID 15616) with 13 ubus objects; Xray was not started, no listener
   and no route was created, and autostart stayed disabled.
3. All four views were loaded in an authenticated browser session: overview,
   profiles, subscriptions and server detail. Application RPC calls returned
   HTTP 200 with real data; unauthenticated calls stayed denied.
4. Empty states are honest: no server is offered, no subscription is invented, the
   two built-in profiles are shown, and a failed RPC is displayed as an error, not
   as an empty list or a missing server.
5. Three UI defects were found (one Major, two Minor, §7). The Major defect is the
   missing-route-parameter classification on the server page. It was **not fixed**
   in this task: the build identity is frozen and a fix requires a new build.
   Acceptance criterion 11 is therefore **not met**.
6. The service is stopped and the Test Build remains installed. No subscription,
   server, profile, autostart, VPN connection or network configuration was added
   or changed by this task.

## 2. Build identity and artifact verification

| Item | Value |
|---|---|
| Build ID | `20261213T050223Z-ef2b70c` |
| Source commit | `ef2b70c726c00680372209a6884b149682292c50` |
| Payload files | 12 |
| Expected Xray SHA-256 | `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |
| Installed `build_sha256` | `12bd0b48da63e515d145775adf1946a855aa0dbcd6fed0174492dd1f84d43bc2` |
| Installed manifest | `/etc/vpnmanager-test/manifest.json`, valid, 12 files |

The artifact was built in WSL2 at `/tmp/vpm-testbuild/vpm117`, checked for build
identity and all 12 file hashes, and copied to the router in
`/tmp/vpm118-src/vpm117-build`. Every hash matched after the transfer. The helper
needed `chmod 0755` after the transfer; the payload files kept their manifest
modes.

## 3. Stage A — preflight (summary)

- Router identity, firmware and architecture matched the task.
- Task 117 removal was complete: no payload, service, process, procd instance,
  ubus object, package ownership or `/etc/vpnmanager` directory remained.
- Free overlay was 55 676 KiB and `/tmp` had 119 124 KiB free.
- No conflicting `vpnmanager` or `xray-core` package was installed.
- Autostart was disabled and `/etc/rc.d` had no VPN Manager link. The crontab
  contained one stale marked line (see §8.2).
- `/etc/vpnmanager` was absent before installation.

## 4. Stage B — installation and installer defect

### 4.1 Defect found during installation

The first installation produced a manifest with duplicate `created_dirs`
entries: `/www/luci-static/resources/view/vpnmanager` appeared four times and
`validate-manifest` failed. Cause: `tools/test-install.sh` used
`sort -o`, which BusyBox `sort` does not support, so the deduplicated list was
never written while the exit status was ignored.

Recovery followed the documented path, not manual replacement:

1. Only `created_dirs` in the installed manifest was repaired; payload hashes and
   `build_sha256` were not touched.
2. `tools/test-install.sh` was corrected to sort into a temporary file and
   `mv` it into place, without `sort -o`.
3. `tools/test-lifecycle.sh` gained a regression test that runs the installer
   with a BusyBox-like `sort` and checks a valid manifest with unique
   `created_dirs`.
4. The installation was removed with `test-remove.sh --all` and repeated with the
   corrected installer.

Host lifecycle result after the fix: `RESULT pass=390 fail=0`.

### 4.2 Installed state

| Check | Result |
|---|---|
| Installer exit status | 0 |
| Manifest validation | 0 (valid) |
| Installed payload files | 12, all hashes match |
| Duplicate `created_dirs` | none |
| `/etc/vpnmanager` | created with `settings.json` and `profiles.json` only |
| File modes | payload per manifest; `settings.json` and `profiles.json` `0600` |
| Init script, rpcd ACL, LuCI menu, four views | installed |
| Xray binary | installed, SHA-256 matches |

Data after installation: built-in profiles `prf_default` and
`prf_restricted` only, `assignments: []`, no subscriptions, no servers,
`backup/` and `last-good/` empty. `settings.json` was published with
`intent: disabled` and `subscription.autoupdate.enabled: false` (bootstrap
defaults).

## 5. Stage C — service lifecycle

| Check | Result |
|---|---|
| `/etc/init.d/vpnmanager start` | exit 0 |
| `vpnmand` under procd | `instance1`, PID 15616, respawn 3600/5/5 |
| ubus objects | 13 |
| Xray process after daemon start | not started (`engine configuration is absent`) |
| Listeners created | none |
| Route changes | none |
| Autostart | `disabled`, `/etc/rc.d` empty |
| VPN enabled automatically | no; state `DISABLED_BY_USER`, reason `intent=disabled` |
| `/etc/init.d/vpnmanager stop` | exit 0 |
| `vpnmand` after stop | absent (`pidof` exit 1) |
| Xray after stop | absent (`pidof xray` exit 1, no `/proc/*/comm` match) |
| ubus objects after stop | 0 |
| Listeners after stop | none |

RPC authorization:

- Without a session: `{"error":{"code":-32002,"message":"Access denied"}}`.
- With a granted session: `vpnmanager.status` returned `DISABLED_BY_USER`,
  `process.running=false`, `selection.application_state=not_applied`;
  `subscriptions.list` returned `{items: []}`; `servers.list` returned
  `{items: [], total: 0}`; `profiles.list` returned two built-in profiles and
  `assignments: []`; `servers.get srv_missing` returned the
  `VM_ERR_NOT_FOUND` envelope.

## 6. Stage D — authenticated browser validation

### 6.1 Method and environment limitation

A real rpcd session was created as root over SSH, granted the VPN Manager ubus
methods and the LuCI access groups, and installed as the `sysauth_http` cookie.
The browser tab loaded `http://192.168.1.1/cgi-bin/luci/...` with HTTP 200.

The preview browser tab is **hidden** (`document.visibilityState === "hidden"`),
and Chromium pauses `requestAnimationFrame` in that state. LuCI batches RPC
calls and flushes the batch from `requestAnimationFrame`
(`luci.js`, `flushRequestQueue`), so the framework's own `view.load()` never
completed and the page stayed at “Loading view…”. A direct `noframe` check
confirmed `requestAnimationFrame` did not fire within 3 s.

To validate the application without changing it, a test-only shim
(`window.requestAnimationFrame = cb => setTimeout(cb, 0)`) was injected into the
authenticated page, then the real view module's `load()` and `render()` were
called and the result was mounted into `#view`. This exercises the real view
code, the real `rpc.declare` declarations, the real session and the live daemon,
but **not** LuCI's own mount path. Consequently “page loads without JavaScript
errors” is verified only for the view code, not for the framework-driven mount.
The console of a fresh tab showed no VPN Manager exceptions; it showed LuCI core
`uci/get` permission errors caused by the synthetic root session (the session has
no UCI ACL), which is a test-harness artifact, not an application fault.

Application RPC requests were HTTP 200 (`POST /ubus/`). No session token, cookie
or credential is recorded in this report.

### 6.2 Overview

| Check | Observed |
|---|---|
| Status RPC | handled; `DISABLED_BY_USER`, reason `intent=disabled`, config `Saved` |
| Process state | `остановлен` (Xray not run) |
| Applied configuration | `нет; Xray не запущен` |
| VPN claimed active/applied | no |
| Server list | 0 servers; selector contains only `Автоматически (по стратегии)` |
| Strategy | `random`, mode `автоматически` |
| Observatory | `нет данных` |
| Console errors from the view | none |

Defect: five literal `null` text nodes are rendered — one after the status table
(pending-reconnect note when null), three in the server-selection section (the
three conditional warnings when absent) and one in the observatory section
(fallback note when absent). Cause: `E()` appends a `null` child as the string
`null`; the view passes `null` ternaries directly in children arrays. Minor
(§7). Task 120 corrected the count: this report first said four and missed the
observatory note.

### 6.3 Profiles

| Check | Observed |
|---|---|
| Profiles RPC | `{items: [Restricted, Default], assignments: [], ...}` |
| Built-in profiles | 2; Restricted is read-only (`ограниченный провайдером`) |
| Assignments | 0; server/profile table shows only its header |
| Application state note | `Xray не запущен. Сохранённые настройки не действуют.` |
| Stale assignments | none shown |
| Editing controls | enabled (profile editing does not depend on server data) |
| `null` text | none |

No profile was created or modified.

### 6.4 Subscriptions

| Check | Observed |
|---|---|
| List RPC | `{items: []}` |
| Empty state | `Подписок нет.` |
| Autoupdate RPC | `{enabled: false, interval_hours: 24}` |
| Autoupdate controls | checkbox unchecked, interval 24 h, editable, save enabled |
| Failed read vs empty | list error branch renders an explicit danger message |
| `null` text | one literal `null` under the “Автообновление” heading |

No subscription was created or modified.

### 6.5 Server detail

`L.env.requestpath` is used as the server ID. Observed:

| Route | Result |
|---|---|
| `/server` (no ID) | `path = [... "server"]`, ID becomes `server`; RPC returns `VM_ERR_NOT_FOUND: servers.get: unknown server`; page shows `Не удалось загрузить сервер: VM_ERR_NOT_FOUND: ...` |
| `/server/srv_missing` | same `VM_ERR_NOT_FOUND` error text |
| RPC failure (daemon stopped) | `RPC call to vpnmanager.servers/get failed with error -32000: Object not found`; page shows the RPC error, not “Сервер не найден.” |
| Missing-ID branch (`result.missing_id`) | unreachable through the router because the node name is always the last path segment |

So the page distinguishes an RPC failure from a missing server, but it does not
distinguish a **missing route parameter** from an **unknown ID**. This is the
Major finding (§7). The error text also includes the JavaScript stack trace
(`at ClassConstructor.handleCallReply ...`) because `errorText()` falls back to
`err.toString()`; Minor.

No server was added, so the populated-detail state was not exercised; this is the
documented limitation of the empty dataset.

## 7. Findings

| ID | Severity | Finding | Smallest corrective step |
|---|---|---|---|
| 118-M1 | **Major** | `/server` without an ID is treated as server ID `server`, so “missing parameter” and “unknown server” render the same `VM_ERR_NOT_FOUND` error. The `missing_id` render branch cannot be reached. Requirement 6.4 is not met. | In `luci/.../view/vpnmanager/server.js`, treat the last path segment equal to the node name (`server`) as missing, or take the ID only from a path segment after `server`; add a sandbox test for `/server` and `/server/<id>`; rebuild and reinstall. |
| 118-m1 | Minor | Literal `null` text nodes on overview (5) and subscriptions (1), because `E()` stringifies `null` children. | Filter null children (`.filter(Boolean)`) or use empty arrays in the conditional slots. |
| 118-m2 | Minor | RPC error text includes the JS stack trace in the page. | Use `err.message` only in `errorText()` for transport errors. |

**Task 120 follow-up (2026-12-13):** all three findings are fixed on `work` in
commit `4f97c676b4cb680b204b534ea6da8334b1f998e0`. The new Test Build
`20261213T055101Z-4f97c67` (`build_sha256` `ef3f9960…`) is built and host-tested
but not installed. See `analysis/120`.

The Major defect is a display/classification defect; it does not expose data,
write data or start anything. It was unresolved in the installed build at the
time of Task 118, so acceptance criterion 11 (“no unresolved Critical or Major
defects”) was not met then; Task 120 resolves it.

## 8. Stage E — final router state

### 8.1 State

| Check | Result |
|---|---|
| Test Build | installed, manifest `20261213T050223Z-ef2b70c`, 12 files |
| Service | stopped; `pidof vpnmand` exit 1 |
| Xray | not running; `pidof xray` exit 1 |
| ubus VPN Manager objects | 0 |
| Listeners | none |
| Autostart | disabled (`/etc/init.d/vpnmanager enabled` exit 1), `/etc/rc.d` empty |
| Application data | `settings.json`, `profiles.json` only; hashes below |
| Subscriptions / servers | none |
| Profiles | 2 built-in, no assignments |
| `backup/`, `last-good/` | empty |

Data hashes at the end: `settings.json`
`a10ca2f93529748e6f3418768f78b225c404154db48bfc4abad9066f488cb86f`,
`profiles.json` `89139879c5e75d3662b6daf8b0e345db5856e0a4ac998d59aa39b8efa47bdb60`.
The settings hash differs from the Task 117 state because the file was published
from bootstrap defaults during this fresh installation; no setting was edited by
this task.

### 8.2 Crontab change (must be reported)

Before the task the system crontab contained one line owned by the previous
installation:

```
0 2,8,14,20 * * * /usr/bin/vpnmand -autoupdate >/dev/null 2>&1 # vpnmanager-autoupdate
```

After the daemon start the file `/etc/crontabs/root` is empty (0 bytes, mtime
2026-12-13 08:19). The daemon's documented `syncCron` contract
(`internal/subscriptions/cron.go`) removes every line that contains the
`# vpnmanager-autoupdate` marker when autoupdate is disabled, and leaves all
other lines untouched. The removed line was the only line; no unrelated cron
entry was lost. This is a verified lifecycle side effect, not an unrelated
configuration edit, but it changes the system crontab and is recorded here.

### 8.3 Network integrity

| Check | Result |
|---|---|
| Routes | `default via 95.55.24.1 dev pppoe-wan`, `192.168.1.0/24 dev br-lan`; no VPN route |
| WAN | `up=true`, PPPoE address present |
| ICMP to 1.1.1.1 | 2/2 replies, 0% loss |
| DNS via 127.0.0.1 | `openwrt.org` resolved |
| `/etc/config/network`, `firewall`, `dhcp`, `wireless` | mtimes 2025-08-08 … 2026-11-28, all before this task; no UCI write was issued |

### 8.4 Cleanup

Removed: `/tmp/vpm118`, `/tmp/vpm118-src`, `/tmp/vpm118-sid` on the router; the
local temporary RPC-check script, the WSL artifact copy and the local manifest
copy. The installed manifest `/etc/vpnmanager-test/manifest.json` and the
payload remain, as required. The test rpcd session was destroyed at the end of
the run.

## 9. Evidence (representative commands)

```sh
ssh ax3000t 'jsonfilter -e "@.build_id" -e "@.build_sha256" < /etc/vpnmanager-test/manifest.json'
# 20261213T050223Z-ef2b70c
# 12bd0b48da63e515d145775adf1946a855aa0dbcd6fed0174492dd1f84d43bc2

ssh ax3000t '/etc/init.d/vpnmanager start; echo $?; ubus list | grep -c vpnmanager'
# 0
# 13

ssh ax3000t '/etc/init.d/vpnmanager stop; echo $?; pidof vpnmand; pidof xray'
# 0
# (no output, exit 1)
# (no output, exit 1)

ssh ax3000t 'crontab -l; ls -l /etc/crontabs/root'
# (empty)
# -rw------- 1 root root 0 Dec 13 08:19 /etc/crontabs/root
```

Browser evidence: authenticated tab on `192.168.1.1`, session cookie accepted,
`POST /ubus/ → 200` for status, servers, strategy, profiles, subscriptions and
autoupdate; console of the view code free of VPN Manager exceptions; view texts
and control states as recorded in §6. The tab was hidden, so the framework mount
was reproduced with the documented `requestAnimationFrame` shim; this limitation
is part of the result.

## 10. Limitations and audit

- The populated server-detail page, VPN enable and real tunnel traffic were not
  tested: no server exists and the task forbids adding one.
- LuCI's own mount path could not complete in the hidden preview tab; the view
  module was exercised directly in the authenticated page instead.
- The synthetic root session has no UCI ACL; LuCI core logs `uci/get` permission
  errors. VPN Manager RPC calls are authorized and succeed.
- Independent audit by a separate agent was not available in this environment.
  A self-review of the installer diff, the four views and the final router state
  found the three findings above and no additional Critical defect. Acceptance
  criterion 11 was not met at the time of Task 118 because 118-M1 was
  unresolved; Task 120 fixes it.
- No real server connectivity or tunnel operation is claimed.

## 11. Git

- `work` before this task: `737586190ded5b672b9b72504782a8c8c66148f2`.
- `main` = `origin/main`: `4652df690ad83a3323c0f4e9ad917ddf88a85d6f`.
- `origin/work` before the task commit: `737586190ded5b672b9b72504782a8c8c66148f2`.
- This task commits the installer/manifest fix, its regression test and this
  report to `work` only. No merge into `main`; no force-push.
