# APK packaging

`packaging/vpnmanager/Makefile` is the OpenWrt package definition for
`vpnmanager` (release 2). It declares `CONFLICTS:=xray-core`, installs the
Test Build payload and adds the install/upgrade/remove hooks.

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
then the package hook. The hook does not create or overwrite user data. On
upgrade it restarts the service so the new binary replaces the running one.
`prerm` verifies that `vpnmand` stopped and does not delete data.

## Line endings

`Makefile` and everything under `packaging/` must be LF (`.gitattributes`). A CR
in the hook body reaches the generated hook script and breaks its shebang.
`tools/build-test.sh` refuses a payload that contains CR.

## Known limits

OpenWrt 25.12.6's SDK does not yet translate `CONFLICTS` into apk metadata (the
upstream backport landed after this SDK). `postinst` reports an error when
`apk info -e xray-core` succeeds, but apk 3.0.5 still leaves the package and its
payload installed after that error. A `pre-install` guard was tested and did not
prevent extraction; it was removed. Native conflict is therefore **BLOCKED** on
this SDK, not provided by `postinst`. Build with an SDK containing the backport
to obtain the real apk dependency.

Hook order and upgrade behaviour on a router were not exercised. The package was
built with the OpenWrt 25.12.6 mediatek/filogic SDK as
`vpnmanager-0.2.0-r1.apk`; release 2 adds the three Phase 4 view files and the
English hooks and has not been built in the SDK yet.
