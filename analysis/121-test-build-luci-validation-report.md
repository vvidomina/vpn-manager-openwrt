# Task 121 — Corrected Test Build installed and validated on the AX3000T

**Date:** 2026-12-13
**Branch:** `work` (not merged)
**Base:** `af2d95f873c241f9cdada155af638fcc63228922`
**Installed Test Build:** `20261213T055101Z-4f97c67`
**Source commit:** `4f97c676b4cb680b204b534ea6da8334b1f998e0`
**Router:** Xiaomi AX3000T, OpenWrt 25.12.6 `r33311-981c978eff`, `aarch64_cortex-a53`

Status vocabulary: installation, daemon lifecycle, RPC and browser checks are
`verified on target router`. The three Task 118 fixes are `verified on target
router` in an authenticated browser. No VPN tunnel was tested.

## 1. Result

1. The exact Task 120 Test Build is installed. The installed manifest names 12
   files, `build_sha256` is
   `ef3f99602c1e2efbe3a296f7d73b02f910f45f90524eecbe08c52c3cd0389756`, and every
   installed file hash and mode matches the build.
2. The previous Task 118 build was removed with the documented normal removal
   path, which preserves `/etc/vpnmanager`. The data hashes are unchanged before
   and after the installation.
3. `vpnmand` starts under procd, registers 13 ubus objects and serves
   authenticated RPC calls. Xray stays stopped, no listener or route is created,
   and autostart stays disabled.
4. All four pages were loaded in a real authenticated Chromium with the real
   LuCI mount: overview, profiles, subscriptions and server detail. The pages
   render without JavaScript errors, without literal `null`/`undefined` text and
   without stack traces or source paths.
5. `/server` and `/server/` show the missing-ID state and issue no
   `servers.get`. `/server/srv_missing` sends the ID unchanged and shows the
   `VM_ERR_NOT_FOUND` error.
6. A controlled daemon stop produced the expected concise RPC-unavailable
   message; a restart restored the status page. This is a service condition, not
   a page defect.
7. No Critical, Major or Minor defect was found in the authorized scope.

## 2. Build identity and artifact

| Item | Value |
|---|---|
| Build ID | `20261213T055101Z-4f97c67` |
| Source commit | `4f97c676b4cb680b204b534ea6da8334b1f998e0` |
| Version | `0.2.0-lifecycle` |
| GOOS / GOARCH | `linux` / `arm64` |
| CGO | `0` |
| Payload files | 12 |
| `build_sha256` | `ef3f99602c1e2efbe3a296f7d73b02f910f45f90524eecbe08c52c3cd0389756` |
| Xray SHA-256 | `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |

The artifact was copied from WSL2 `/tmp/vpm-testbuild/vpm120` to
`/tmp/vpm121-src/vpm120-build` on the router. All 12 hashes matched after the
transfer (`sha256sum -c` exit 0), and the BUILD file named the exact build ID and
source commit.

## 3. Preflight

| Check | Result |
|---|---|
| Router identity | OpenWrt 25.12.6, `mediatek/filogic`, `aarch64_cortex-a53`, `aarch64` |
| Previous installed build | `20261213T050223Z-ef2b70c`, `build_sha256` `12bd0b48…`, status `installed` |
| Service | stopped; `pidof vpnmand` exit 1 |
| Xray | stopped; `pidof xray` exit 1 |
| ubus VPN Manager objects | 0 |
| Autostart | disabled (`/etc/init.d/vpnmanager enabled` exit 1) |
| Listeners | none |
| APK ownership | no `vpnmanager` or `xray-core` package |
| Overlay free | 32 104 KiB |
| `/tmp` free | 119 108 KiB |
| Crontab | empty, SHA-256 `e3b0c442…b855` |
| Data | `settings.json` `a10ca2f9…b86f`, `profiles.json` `89139879…bdb60`; `backup/` and `last-good/` empty |

Staging requirement: the payload is 51 776 KiB. The installer stages it in
`/tmp` (119 108 KiB free) and replaces each target through a temporary file in
the target directory. The largest file is Xray at 29 316 KiB; the overlay had
32 104 KiB free, so the peak temporary use fits with about 2.8 MiB margin. The
installation completed without a space error.

## 4. Installation

The installer refuses a different build ID while the old manifest exists, and
`test-remove.sh --all` would delete application data. The documented normal
removal path was used instead: it deletes only payload files whose SHA matches
the old manifest and preserves `/etc/vpnmanager`.

```sh
VPNM_TEST_HELPER=/tmp/vpm121-src/vpm120-build/root/usr/libexec/vpnmanager/vpmtestctl \
  sh /tmp/vpm121/tools/test-remove.sh
# exit 0; "Test Build удалена; /etc/vpnmanager/, логи и runtime сохранены"

VPNM_TEST_SRC=/tmp/vpm121-src/vpm120-build \
VPNM_TEST_HELPER=/tmp/vpm121-src/vpm120-build/root/usr/libexec/vpnmanager/vpmtestctl \
  sh /tmp/vpm121/tools/test-install.sh
# exit 0; 12 files installed; service not started; autostart not enabled
```

The dry run of the remover listed exactly the 12 payload files and stated that
`/etc/vpnmanager/` is preserved. The APK path was not used.

Installed manifest: `build_id=20261213T055101Z-4f97c67`,
`build_sha256=ef3f99602c1e2efbe3a296f7d73b02f910f45f90524eecbe08c52c3cd0389756`,
`status=installed`. All 12 installed files passed `sha256sum -c`; modes are
`0755` for the init script, `vpnmand`, `vpmtestctl` and Xray, and `0644` for the
menu, ACL, defaults and four views. No unexpected file is present in
`/www/luci-static/resources/view/vpnmanager`.

Data after installation is byte-identical to the preflight state:
`settings.json` `a10ca2f9…b86f`, `profiles.json` `89139879…bdb60`. No
subscription, server or profile was created.

## 5. Daemon and API

```sh
/etc/init.d/vpnmanager start   # exit 0
```

| Check | Result |
|---|---|
| procd instance | `instance1`, running, PID 18540 |
| Command | `/usr/sbin/vpnmand -config /etc/vpnmanager/settings.json -runtime-dir /tmp/vpnmanager -log-level info` |
| Respawn | threshold 3600, timeout 5, retry 5 |
| ubus objects | 13: `vpnmanager`, `.audit`, `.backup`, `.config`, `.devices`, `.diagnostics`, `.logs`, `.maintenance`, `.operation`, `.policy`, `.profiles`, `.servers`, `.subscriptions` |
| Xray process | absent (`pidof xray` exit 1) |
| Listeners | none |
| Autostart | disabled |
| Unauthenticated `ubus call vpnmanager status '{}'` | `VM_ERR_FORBIDDEN` (SID-only design) |
| Authenticated status | `DISABLED_BY_USER`, `process.running=false`, `application_state=not_applied`, `config=Saved` |
| `subscriptions.list` | `{items: []}` |
| `servers.list` | `{total: 0, items: []}` |
| `profiles.list` | two built-in profiles, `assignments: []` |

The CLI call without a session is denied by design; the task's “status succeeds”
check is met with an rpcd session, and unauthenticated access remains denied.

## 6. Authenticated browser validation

### 6.1 Method

The Local browser panel tab is hidden, and Chromium pauses
`requestAnimationFrame` in a hidden tab. LuCI batches RPC calls and flushes them
from `requestAnimationFrame`, so the panel tab stays at “Loading view…”. That is
a browser-visibility condition, not a page defect.

The pages were therefore loaded in a real headless Chromium
(`Chrome/158.0.8127.109`) through the DevTools protocol, with the real
`sysauth_http` session cookie and the real LuCI framework mount. Headless
Chromium runs `requestAnimationFrame`, so the framework loaded and rendered each
view itself; no view module was invoked manually. Console messages, exceptions,
failed requests and HTTP responses were recorded. The session cookie and token
are not recorded in this report.

### 6.2 Overview

| Check | Observed |
|---|---|
| Page | `VPN Manager: состояние` |
| Status RPC | `DISABLED_BY_USER`, reason `intent=disabled`, config `Saved` |
| Xray | `остановлен`; applied configuration `нет; Xray не запущен` |
| False active state | none |
| Server list | 0 servers; selector offers only `Автоматически (по стратегии)` |
| Literal `null`/`undefined` | none |
| Stack trace / source path | none |
| Console errors, exceptions, failed requests | none |

### 6.3 Profiles

| Check | Observed |
|---|---|
| Page | `VPN Manager: профили` |
| Built-in profiles | `Restricted` (read-only) and `Default` |
| Assignments | none; server table has only its header |
| Application note | `Xray не запущен. Сохранённые настройки не действуют.` |
| Literal `null`/`undefined` | none |
| Stack trace / source path | none |
| Console errors | none |

No profile was edited or assigned.

### 6.4 Subscriptions

| Check | Observed |
|---|---|
| Page | `VPN Manager: подписки` |
| Empty state | `Подписок нет.` |
| Autoupdate | `{enabled:false, interval_hours:24}`; checkbox unchecked, interval 24 h |
| Literal `null`/`undefined` | none |
| Stack trace / source path | none |
| Console errors | none |

No subscription was added or updated.

### 6.5 Server detail routes

| Route | Observed | `servers.get` |
|---|---|---|
| `/server` | `Сервер не указан.` | not issued |
| `/server/` | `Сервер не указан.` | not issued |
| `/server/srv_missing` | `Не удалось загрузить сервер: VM_ERR_NOT_FOUND: servers.get: unknown server` | issued with `srv_missing` unchanged |

No stack trace or source path is shown. A valid server ID was not available
without adding data, so the populated detail page is **not tested**.

### 6.6 Error presentation and daemon-unavailable state

With the daemon stopped, the overview showed:

```
Состояние VPN Manager недоступно: RPC call to vpnmanager/status failed with error -32000: Object not found
```

The message is one line, has no stack frame or source path, and is not presented
as a valid empty state. The browser console recorded the expected internal
`RPCError` debug entries with stacks; these are console diagnostics, not page
text. After `/etc/init.d/vpnmanager start`, the ubus objects returned and the
overview showed `DISABLED_BY_USER` again. No exception or failed request was
recorded on the normal pages.

## 7. Final router state

| Check | Result |
|---|---|
| Test Build | `20261213T055101Z-4f97c67`, status `installed` |
| Service | stopped; `pidof vpnmand` exit 1 |
| Xray | stopped; `pidof xray` exit 1 |
| ubus VPN Manager objects | 0 |
| Listeners | none |
| Autostart | disabled; `/etc/rc.d` has no VPN Manager link |
| Data | `settings.json` `a10ca2f9…b86f`, `profiles.json` `89139879…bdb60`; unchanged |
| Subscriptions / servers | none |
| Profiles | two built-in, no assignments |
| Crontab | empty, SHA-256 `e3b0c442…b855`; unchanged |
| Routes | default via `95.55.24.1 dev pppoe-wan`; `192.168.1.0/24 dev br-lan`; no VPN route |
| ICMP 1.1.1.1 | 2/2 replies, 0% loss |
| DNS via 127.0.0.1 | `openwrt.org` resolved |
| `/etc/config/network`, `firewall`, `dhcp`, `wireless` | mtimes 2025-08-08 … 2026-11-28; no UCI write |

Temporary files were removed: `/tmp/vpm121`, `/tmp/vpm121-src`, the checksum
files, the session file and the local browser script. The test rpcd session was
destroyed. The installed manifest and payload remain.

## 8. Findings

No Critical, Major or Minor defect was found in the authorized scope.

Observations, not defects:

- The CLI `ubus call vpnmanager status '{}'` without a session returns
  `VM_ERR_FORBIDDEN`; this is the approved SID-only authorization model.
- The daemon-down console contains internal `RPCError` debug entries with stacks;
  the page text is concise and clean.
- The populated server detail page was not tested because no server exists and
  adding one is outside this task.

## 9. Limitations

- No real server ID, subscription, profile assignment or VPN tunnel was tested.
- The browser was headless Chromium, not the user's interactive panel; the page
  DOM, console and network were inspected, and a screenshot of the unknown-server
  page was checked visually.
- The Local browser panel tab cannot render LuCI while it is hidden because
  Chromium pauses `requestAnimationFrame`; this is a browser condition, not an
  application defect.
- The installed JSON manifest is validated by the installer; the host-side
  lifecycle test covers its format.

## 10. Git

- Base: `af2d95f873c241f9cdada155af638fcc63228922`.
- Documentation commit: the commit that contains this report.
- `main` and `origin/main`: `4652df690ad83a3323c0f4e9ad917ddf88a85d6f`.
- No merge into `main`; no force-push; `task77-documentation-corrections.patch`
  was preserved.
