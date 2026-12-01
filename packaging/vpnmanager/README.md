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

The actual APK metadata, resolver conflict with `xray-core`, hook order and
upgrade behavior were not verified in №72 unless the report records a successful
SDK build. Do not treat this skeleton as a tested package.
