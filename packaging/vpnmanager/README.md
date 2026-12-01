# APK packaging skeleton

`packaging/vpnmanager/Makefile` is an OpenWrt package skeleton. It declares the
required `CONFLICTS:=xray-core` and install/upgrade/remove hooks.

The payload is **not committed**. Before building an APK in the target SDK:

```sh
sh tools/build-test.sh
cp -a build/test/root packaging/vpnmanager/root
# copy packaging/vpnmanager into the SDK package tree and build there
```

`root/` must then be removed again; it is generated output. The package does not
ship `/etc/vpnmanager/`, `settings.json`, Xray runtime config, logs or locks.
`logrotate` is not a dependency because W-15 is still open.

OpenWrt 25.12.6's SDK does not yet translate `CONFLICTS` into apk metadata
(the upstream backport landed after this SDK). `postinst` therefore fails closed
when `apk info -e xray-core` succeeds. A target image built from an SDK with the
backport gets the native conflict dependency as well. The test helper
`vpmtestctl` is removed from the APK payload.

The package was built with the OpenWrt 25.12.6 mediatek/filogic SDK as
`vpnmanager-0.2.0-r1.apk`; payload contents were extracted and checked. The
25.12.6 SDK still lacks the upstream `CONFLICTS`→apk backport, so the APK metadata
does not contain a native conflict; `postinst` performs a fail-closed
`apk info -e xray-core` check instead. Do not claim a native resolver conflict on
this SDK. Hook order and upgrade behavior on a router were not exercised.
