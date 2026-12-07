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
(the upstream backport landed after this SDK). `postinst` reports an error when
`apk info -e xray-core` succeeds, but apk 3.0.5 still leaves the package and its
payload installed after that error. A `pre-install` guard was tested and did not
prevent extraction; it was removed. Native conflict is therefore **BLOCKED** on
this SDK, not provided by `postinst`. Build with an SDK containing the backport
to obtain the real apk dependency. The test helper `vpmtestctl` is removed from
the APK payload.

The package was built with the OpenWrt 25.12.6 mediatek/filogic SDK as
`vpnmanager-0.2.0-r1.apk`; payload contents were extracted and checked. The
25.12.6 SDK still lacks the upstream `CONFLICTS`→apk backport, so the APK metadata
does not contain a native conflict; `postinst` performs a fail-closed
`apk info -e xray-core` check instead. Do not claim a native resolver conflict on
this SDK. Hook order and upgrade behavior on a router were not exercised.
