# APK packaging

`packaging/vpnmanager/Makefile` is the OpenWrt package definition for
`vpnmanager` (release 3). It declares `DEPENDS:=+logrotate`,
`CONFLICTS:=xray-core`, adds the apk-native conflict dependency, installs the
Test Build payload and adds the install/upgrade/remove hooks. Task 140 makes
both the pinned Xray binary and `/etc/logrotate.d/vpnmanager` mandatory package
artifacts. Task 144 adds the standard `crond` schedule through one marked
`/etc/crontabs/root` line managed by `postinst` and `postrm`. Task 146 adds the
fifth LuCI view `logs.js`, the Logs menu entry and the read-only `vpnmanager.logs`
ACL methods (`list`, `tail`, `get_rotation`; no `set_rotation`). Task 146
timestamp follow-up adds the shared LuCI helper `datetime.js` and read-only
`luci.getTimezones` ACL permission for router-time display of Logs, Overview
and Subscriptions timestamps.

## Payload

The payload is **not committed**. Generate it from the repository with the
pinned arm64 Xray binary and copy it in:

```sh
OUT=/tmp/vpm-testbuild/vpm140 \
XRAY_BIN=/path/to/pinned/openwrt-arm64/xray \
  sh tools/build-test.sh
cp -a /tmp/vpm-testbuild/vpm140/root packaging/vpnmanager/root
# copy packaging/vpnmanager into the SDK package tree and build there
rm -rf packaging/vpnmanager/root
```

`XRAY_BIN` is required. `tools/build-test.sh` rejects an unset, missing,
unreadable, non-executable, non-64-bit-ELF, wrong-architecture or
non-pinned binary before it removes the output directory. The openwrt-arm64
target must match the SHA-256 in `tools/xray/manifest.json`
(`1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` for Xray
v26.11.9, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`).

`packaging/vpnmanager/root/` is generated output and must be removed again.

The payload contains:

- `/usr/sbin/vpnmand` and the mandatory pinned `/usr/bin/xray` (0755);
- `/etc/init.d/vpnmanager`;
- `/etc/logrotate.d/vpnmanager` (0644);
- `/usr/share/vpnmanager/defaults/settings.json`;
- `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json`;
- `/usr/share/luci/menu.d/luci-app-vpnmanager.json`;
- `/www/luci-static/resources/view/vpnmanager/{overview,profiles,subscriptions,logs,server}.js`
  and the shared helper `/www/luci-static/resources/view/vpnmanager/datetime.js`;
- `/lib/upgrade/keep.d/vpnmanager`.

`Package/vpnmanager/install` deletes the test helper `vpmtestctl` from the APK
payload. The package does not ship `/etc/vpnmanager/`, `settings.json`, Xray
runtime config, logs or locks: they are created by the application. `vpnmand`
creates `/var/log/vpnmanager/vpnmanager.log` (mode `0600`, directory `0755`) and
writes the same formatted line there and to stderr/OpenWrt system logging; a
logging failure is reported through stderr and never stops the daemon. The
approved Logs LuCI page and bounded read-only API expose only the three fixed
sources (`vpnmanager.log`, `access.log`, `error.log`). User-visible timestamps
use `DD.MM.YYYY HH:mm:ss UTC±H[:MM]` from the router timezone (`luci.getTimezones`
active zone, explicit UTC fallback); stored/API timestamps and raw Xray log
lines are unchanged. The timestamp follow-up built and verified the Test Build;
the production APK was not rebuilt or installed for that follow-up. The package
declares the `logrotate` dependency and ships the rotation stanza. `postinst`
installs exactly one marked line in `/etc/crontabs/root`
(`0 4 * * * /usr/sbin/logrotate /etc/logrotate.d/vpnmanager >/dev/null 2>&1 # vpnmanager-logrotate`),
preserves unrelated entries and reloads a running `crond`; `postrm` removes only
that line. No project-owned timer or scheduler is added. Target daily invocation,
install/flash space and peak RAM during rotation remain W-15 target verification.
The complete inventory, with modes, ownership and removal behaviour, is
Appendix A.1 of `analysis/71`.

`Build/Prepare` and `Package/vpnmanager/install` fail closed when `/usr/bin/xray`
or `/etc/logrotate.d/vpnmanager` is missing or not executable; the Makefile
also checks the pinned Xray SHA-256 before and after copying the payload.
`RSTRIP:=:` disables the SDK's default package stripping for this package:
both binaries are already built with `-ldflags "-s -w"`, and the default
RSTRIP rewrites static ELF files and would silently change `/usr/bin/xray` away
from its pinned hash.

There is no ucode controller. The LuCI menu model resolves each `view` entry to
a JavaScript file; the stage 1 `controller.uc` was removed in Task 114 because
it added a duplicate top-level menu node.

## Hooks

The generated `post-install` runs `default_postinst` first (enable and start),
then the package hook. The hook does not create or overwrite user data.
`vpnmand` checks the persistent `intent` before any Xray start; with
`intent=disabled` it never launches Xray, even when a saved configuration exists
or `default_postinst` briefly starts the daemon during an upgrade.

On upgrade the hook reads the autostart state with
`/etc/init.d/vpnmanager enabled`, which still describes the state before the
upgrade because `default_postinst` does not change autostart on upgrade:

- enabled: `restart`, so the new binary replaces the running one;
- disabled: `stop`, so a disabled service stays disabled and stopped;
- restart failure: `stop`, then a nonzero exit, so no unintended process is
  left running.

On a fresh installation the hook only warns when the service is not running.

`postrm` removes only the exact owned crontab line, preserves every unrelated
line and keeps an empty file. It does nothing when `PKG_UPGRADE` is set, because
`postinst` repairs the entry during an upgrade. A running `crond` is reloaded;
a stopped service is never started, stopped, enabled or disabled.

`prerm` (after `default_prerm`) verifies that `pidof` and `flock` are available,
that `vpnmand` and `xray` are not running, that
`/var/run/vpn-manager/xray.lock` is a regular non-symlink file and is not held,
and that `xray.pid` is a regular non-symlink file with strict decimal content
that does not name a live `/proc/<pid>` process. A live, foreign, orphaned or
ambiguous state — including an invalid PID or lock path, a held or inherited
lock, or a missing prerequisite tool — causes a fail-closed refusal (exit 1).
The hook never kills a process and never deletes PID, lock or user data.

## Conflict with `xray-core`

`CONFLICTS:=xray-core` is kept for the ipk path. OpenWrt 25.12.6 does not
translate it into apk metadata: `include/package-pack.mk` passes no conflict
field to `apk mkpkg`, and `apk-tools 3.0.5` rejects a `conflicts` info field.
The apk-native conflict is a negative dependency, so the Makefile appends
`!xray-core` to the generated dependency list:

```make
Package/vpnmanager/DEPENDS += $(comma)!xray-core
```

Task 146 builds with the SDK 25.12.6 tool the APK metadata
`depends: libc, logrotate, !xray-core`, 25 path records with five LuCI view files
including `/www/luci-static/resources/view/vpnmanager/logs.js`, `/usr/bin/xray`
0755 with the pinned SHA-256, `/etc/logrotate.d/vpnmanager` 0644 and no
`vpmtestctl`.
Negative SDK builds with missing Xray, wrong Xray SHA-256 and missing logrotate
stanza fail before packaging. Task 115 separately proved the `!xray-core`
refusal in an isolated apk root; the conflict refusal was not repeated in
Task 140.

## Line endings

`Makefile` and everything under `packaging/` must be LF (`.gitattributes`). A CR
in the hook body reaches the generated hook script and breaks its shebang.
`tools/build-test.sh` refuses a payload that contains CR.

## Known limits

- The earlier SDK warning (`has a dependency on 'logrotate', which does not
  exist`) came from a missing `packages` feed configuration, not from an
  unavailable package. The pinned OpenWrt 25.12 packages feed
  (`093d551675b1119a06ef224d419905e8d6b2af1a`) contains `utils/logrotate` 3.22.0.
  Installing the package on a target and verifying the `crond` schedule and
  rotation remain W-15 target work.
- The host-built APK includes the pinned Xray, but installation, upgrade
  removal and hook order on a real OpenWrt 25.12.6 router were not exercised in
  Task 140.
- The LuCI pages in a browser, rpcd ACL for a non-root login and `sysupgrade`
  retention were not exercised by Task 140.
- Hook logic was exercised on the host (`tools/test-package-prerm.sh`) with
  isolated paths and process/lock/PID states, including cron install, repeat,
  removal, stopped cron, reload fallback, upgrade skip and symlink refusal; a
  real `apk` transaction with target `functions.sh` and procd remains a target
  test.
