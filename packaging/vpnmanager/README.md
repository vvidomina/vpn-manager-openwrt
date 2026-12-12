# APK packaging

`packaging/vpnmanager/Makefile` is the OpenWrt package definition for
`vpnmanager` (release 3). It declares `CONFLICTS:=xray-core`, adds the
apk-native conflict dependency, installs the Test Build payload and adds the
install/upgrade/remove hooks.

## Payload

The payload is **not committed**. Generate it from the repository and copy it in:

```sh
sh tools/build-test.sh
cp -a build/test/root packaging/vpnmanager/root
# copy packaging/vpnmanager into the SDK package tree and build there
```

`packaging/vpnmanager/root/` is generated output and must be removed again.

The payload contains:

- `/usr/sbin/vpnmand` and, for the release package, `/usr/bin/xray`;
- `/etc/init.d/vpnmanager`;
- `/usr/share/vpnmanager/defaults/settings.json`;
- `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json`;
- `/usr/share/luci/menu.d/luci-app-vpnmanager.json`;
- `/www/luci-static/resources/view/vpnmanager/{overview,profiles,subscriptions,server}.js`;
- `/lib/upgrade/keep.d/vpnmanager`.

`Package/vpnmanager/install` deletes the test helper `vpmtestctl` from the APK
payload. The package does not ship `/etc/vpnmanager/`, `settings.json`, Xray
runtime config, logs or locks: they are created by the application. `logrotate`
is not a dependency because W-15 is still open. The complete inventory, with
modes, ownership and removal behaviour, is Appendix A.1 of `analysis/71`.

There is no ucode controller. The LuCI menu model resolves each `view` entry to
a JavaScript file; the stage 1 `controller.uc` was removed in Task 114 because
it added a duplicate top-level menu node.

## Hooks

The generated `post-install` runs `default_postinst` first (enable and start),
then the package hook. The hook does not create or overwrite user data.

On upgrade the hook reads the autostart state with
`/etc/init.d/vpnmanager enabled`, which still describes the state before the
upgrade because `default_postinst` does not change autostart on upgrade:

- enabled: `restart`, so the new binary replaces the running one;
- disabled: `stop`, so a disabled service stays disabled and stopped;
- restart failure: `stop`, then a nonzero exit, so no unintended process is
  left running.

On a fresh installation the hook only warns when the service is not running.
`prerm` verifies that `vpnmand` stopped and does not delete data.

## Conflict with `xray-core`

`CONFLICTS:=xray-core` is kept for the ipk path. OpenWrt 25.12.6 does not
translate it into apk metadata: `include/package-pack.mk` passes no conflict
field to `apk mkpkg`, and `apk-tools 3.0.5` rejects a `conflicts` info field.
The apk-native conflict is a negative dependency, so the Makefile appends
`!xray-core` to the generated dependency list:

```make
Package/vpnmanager/DEPENDS += $(comma)!xray-core
```

Verified with the SDK 25.12.6 tool: the built APK carries
`depends: libc, !xray-core`; with `xray-core` installed, `apk add` refuses the
transaction (`breaks: vpnmanager-0.2.0-r3[!xray-core]`) and installs no
vpnmanager file. The refusal happens before any package script, so no service
starts before the conflict is detected.

## Line endings

`Makefile` and everything under `packaging/` must be LF (`.gitattributes`). A CR
in the hook body reaches the generated hook script and breaks its shebang.
`tools/build-test.sh` refuses a payload that contains CR.

## Known limits

The package was built with the OpenWrt 25.12.6 mediatek/filogic SDK as
`vpnmanager-0.2.0-r3.apk` (release 3). The build used a payload without
`/usr/bin/xray` because no pinned Xray binary was passed through `XRAY_BIN`; the
release build must include it. The APK metadata, the conflict refusal, a clean
`apk add` and `apk del` were exercised in an isolated apk root on the host. The
upgrade hook logic was exercised in a chroot with a stub `functions.sh` and a
stub init script. Hook order and service state on a real router, the LuCI pages
in a browser, rpcd ACL for a non-root login and `sysupgrade` retention were not
exercised.
