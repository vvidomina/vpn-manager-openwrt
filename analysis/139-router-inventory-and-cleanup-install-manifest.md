# Task 139 — AX3000T read-only inventory and cleanup/install manifest

**Date:** 2026-12-14
**Branch:** `work` (HEAD `a456708`)
**Status:** READ-ONLY. No router change has been made. This document is the
approval gate for the Task 139 Test Build cleanup and installation.
**Device:** Xiaomi AX3000T, OpenWrt 25.12.6 `r33311-981c978eff`,
`aarch64_cortex-a53`, kernel `6.12.112`.

No real traffic, tunnel, balancing or failover test is part of this plan.
Production autostart stays disabled. WAN/PPPoE/LAN, DNS, UCI, fw4/nftables,
routes, services, LuCI and SSH must remain unchanged.

---

## 1. Protected items (must not change)

| Item | Baseline value |
|---|---|
| `/etc/config/network` SHA-256 | `bbe52b60917bbe17e23a0151e306220ba637fb38bf984e78566629ee17342ba4` |
| `/etc/config/firewall` SHA-256 | `552ad5f7663f651e0cace65591961d2057cb25b9996f8e9bab5934a7242d09c1` |
| `/etc/config/dhcp` SHA-256 | `024d98b73351eba780ca79bb4d85c3545d4b9366a82a841893b3139edf009744` |
| `/etc/config/wireless` SHA-256 | `74437a31c58a233d9ee2880394db3e8c85f995fa47d9ff3fdbf4c68d86ebb50c` |
| nft tables | `table inet fw4` only |
| Default route | `default via 95.55.24.1 dev pppoe-wan proto static` |
| DNS | `127.0.0.1`, `::1` (search `lan`) |
| WAN | up, proto `pppoe`, device `wan` |
| WAN IPv4 | `178.66.70.101` |
| LuCI | HTTP 200 on `:80`, mount `/cgi-bin/luci` |
| SSH | dropbear, authorized_keys unchanged (2 keys) |
| `/etc/vpnmanager/settings.json` SHA-256 | `fcbea99124d6790cb3e8428f133fc8cc334a914c3ba13b8bb3de96f13e038d3b` |
| `/etc/vpnmanager/servers.json` SHA-256 | `abd81e48aa75e4ce41386ce564b5fbfb2f43637613c776de5bdd32607144460a` |
| `/etc/vpnmanager/subscriptions.json` SHA-256 | `4261802fe868ba163aacf6b3747ec4437600d2a7023f6c2e446e0ed66c79a998` |
| `/etc/vpnmanager/profiles.json` SHA-256 | `89139879c5e75d3662b6daf8b0e345db5856e0a4ac998d59aa39b8efa47bdb60` |
| `/etc/vpnmanager/assignments.json` SHA-256 | `97868ecc5db57668026336f6252f5bda37ebc4d7ff2bca0c59671bc3f375f492` |
| `vpnmand` PID | `25333` |
| `vpnmand` cmdline | `/usr/sbin/vpnmand -config /etc/vpnmanager/settings.json -runtime-dir /tmp/vpnmanager -log-level info` |
| `vpnmand` state | `DISABLED_BY_USER` (intent=disabled) |
| Xray | stopped, no listener, no route |
| Autostart | disabled (`/etc/init.d/vpnmanager enabled` returns `1`) |

---

## 2. Read-only inventory

### 2.1 Device

| Field | Value |
|---|---|
| Model | Xiaomi Mi Router AX3000T |
| OpenWrt | 25.12.6 `r33311-981c978eff` |
| Kernel | `6.12.112` |
| Arch | `aarch64_cortex-a53` |
| Uptime (at inventory) | ~190731 s |
| Overlay | `/dev/ubi0_1`, 57.6 MB, 23.7 MB used (43%) |
| Xray binary | `/usr/bin/xray`, `Xray 26.11.9`, SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |

### 2.2 Installed Test Build (Task 138, to be replaced)

| Field | Value |
|---|---|
| Manifest | `/etc/vpnmanager-test/manifest.json` (mode 0600, uid 0) |
| Build ID | `20261214T054927Z-b7dcb7b` |
| Source commit | `b7dcb7b621809cca583f53616262ba4eaba18bef` |
| Version | `0.2.0-lifecycle` |
| build_sha256 | `a26c199bf66a2833eca6d1b6d85db563ba4507aa7142a22ee45822580277c646` |
| Installed at | `2026-12-14T05:50:15Z` |
| Status | `installed` |
| Files | 12 (payload list below) |
| Helper | `/usr/libexec/vpnmanager/vpmtestctl` (mode 0755) |
| Autostart | disabled (`enabled_rc=1`, no `/etc/rc.d/*vpnmanager*` link) |

Installed payload paths (all mode 0755 for executables, 0644 for data):

| # | Path | Mode | SHA-256 |
|---|---|---|---|
| 1 | `/etc/init.d/vpnmanager` | 0755 | `030385362527b449e3f0bea623fa0061b076e1a214564db8258fc6add05d6756` |
| 2 | `/lib/upgrade/keep.d/vpnmanager` | 0644 | `3a3e34c01329a82f17856b3e3458be47a687fd9be7e9dd9bf90572fec29b7431` |
| 3 | `/usr/bin/xray` | 0755 | `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |
| 4 | `/usr/libexec/vpnmanager/vpmtestctl` | 0755 | `e9d3ac7a3c0ed11b6dc4b7d5c685aac58916309f1b05f0852087a9ac81392cbf` |
| 5 | `/usr/sbin/vpnmand` | 0755 | `9777fde8668b513e6f774e4f0fa35b724b8a5e9d39ef1472872349e17b6eb66a` |
| 6 | `/usr/share/luci/menu.d/luci-app-vpnmanager.json` | 0644 | `4247669ae76197bb3269aef3deca346526df005969051decd8c4fbc47b19ed18` |
| 7 | `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json` | 0644 | `626819397767796551fea7ba90b3d947570959e1ad4d2d52ac0ade11fff35f7b` |
| 8 | `/usr/share/vpnmanager/defaults/settings.json` | 0644 | `a10ca2f93529748e6f3418768f78b225c404154db48bfc4abad9066f488cb86f` |
| 9 | `/www/luci-static/resources/view/vpnmanager/overview.js` | 0644 | `980717171524809959b842991cb1e014ab6c84f5f53f7ee70aba05a1523c0306` |
| 10 | `/www/luci-static/resources/view/vpnmanager/profiles.js` | 0644 | `3794137fdf61f8b4cd8e159ee2f43baa8481b53eff629deee128b5e4027e5ad6` |
| 11 | `/www/luci-static/resources/view/vpnmanager/server.js` | 0644 | `bc67c92851e0c2960749bcf002e5b421ef3d94a8fb7aaabd196409224b6e6264` |
| 12 | `/www/luci-static/resources/view/vpnmanager/subscriptions.js` | 0644 | `029bbd72645bac4b49e6c56dc83394ea0c72736852a52efea767176238b1005d` |

### 2.3 Running processes

| PID | Command | Note |
|---|---|---|
| 25333 | `/usr/sbin/vpnmand -config /etc/vpnmanager/settings.json -runtime-dir /tmp/vpnmanager -log-level info` | VPN Manager daemon; state DISABLED_BY_USER |
| 2038 | `/usr/sbin/uhttpd -f -h /www ...` | LuCI/uHTTPd (system, do not touch) |
| (none) | xray | Xray stopped |

Lock files present (do not delete while service runs):
`/var/run/vpn-manager/xray.lock` (0 bytes), `/var/run/vpn-manager/subscriptions.lock` (0 bytes).

### 2.4 Managed roots

| Path | Owner | Mode | Contents |
|---|---|---|---|
| `/etc/vpnmanager` | root:root | 0700 | product data (settings, servers, subscriptions, profiles, assignments, backup, last-good, xray) |
| `/etc/vpnmanager-test` | root:root | 0700 | manifest only |
| `/tmp/vpnmanager` | root:root | 0700 | `runtime.json`, `tx/` (active runtime; keep) |
| `/var/log/vpnmanager` | root:root | 0755 | `xray/` (empty) |
| `/var/run/vpn-manager` | root:root | 0700 | lock files |
| `/tmp/vpnmanager-test` | — | — | absent |

### 2.5 Task 138 temporary artifacts (M138-02, pending cleanup)

These are not covered by any manifest. They are safe to remove after the
service is stopped and the build is verified.

| Path | Owner | Size | Purpose |
|---|---|---|---|
| `/tmp/vpm138-build/` | uid 1000:1000 | ~43 MB (incl. xray 30 MB) | Staged Task 138 Test Build (same build as installed) |
| `/tmp/vpm138-tools/` | root:root | ~42 KB | Copies of `test-install.sh`, `test-remove.sh`, `common.sh` |
| `/tmp/t138-luci.html` | root:root | 3253 B | Browser session artifact |
| `/tmp/t138-overview.html` | root:root | 3761 B | Browser session artifact |
| `/tmp/t138-profiles.html` | root:root | 3219 B | Browser session artifact |
| `/tmp/t138-server.html` | root:root | 3168 B | Browser session artifact |
| `/tmp/t138-subscriptions.html` | root:root | 3253 B | Browser session artifact |
| `/tmp/t138-sid` | root:root | 33 B | Temporary rpcd session id |
| `/tmp/t138-token` | root:root | 33 B | Temporary browser token |

No `/tmp/vpm138-key` SSH key is present on the router (it was a WSL-side
artifact). `/tmp/lock/procd_vpnmanager.lock` and `/tmp/log/vpnmanager/` are
system/procd artifacts and must not be removed.

### 2.6 LuCI and RPC state

| Item | Value |
|---|---|
| LuCI mount | `/www/cgi-bin/luci` (mode 0755) |
| ucode runtime | active |
| ACL file | `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json` (installed) |
| Menu file | `/usr/share/luci/menu.d/luci-app-vpnmanager.json` (installed) |
| ubus objects | 13 `vpnmanager.*` (listed in report 138) |
| rpcd | running |

---

## 3. Cleanup plan (execute only after approval)

Order is fixed. Each step is read-only until the commands are run.

### Step C0 — Pre-change snapshot (read-only)

```sh
ssh ax3000t 'sha256sum /etc/config/network /etc/config/firewall /etc/config/dhcp /etc/config/wireless; \
  sha256sum /etc/vpnmanager/*.json; \
  ubus call network.interface.wan status | head -5; \
  ip route show default; \
  nft list tables'
```

Expected effect: record baseline; no change.

### Step C1 — Stop the VPN Manager service

```sh
ssh ax3000t '/etc/init.d/vpnmanager stop; echo rc=$?; \
  for i in 1 2 3 4 5; do pidof vpnmand >/dev/null 2>&1 || break; sleep 1; done; \
  echo "vpnmand_pid=$(pidof vpnmand || echo none)"; \
  echo "xray_pid=$(pidof xray || echo none)"'
```

Expected effect: vpnmand exits (PID 25333 gone), Xray stays stopped, no
listener, no route. Runtime dir `/tmp/vpnmanager` may remain (keep).

### Step C2 — Verify no active Xray and free lock

```sh
ssh ax3000t 'pidof xray && echo "BLOCKED: xray running" || echo "xray: none"; \
  command -v flock && flock -n /var/run/vpn-manager/xray.lock true && echo "lock: free" || echo "lock: held or flock missing"'
```

Expected effect: confirms safe removal. If Xray is running or lock held,
stop and report; do not continue.

### Step C3 — Remove the old Test Build payload (ordinary removal, keep data)

The manifest matches the installed files (12/12 hashes). Ordinary removal
removes only the payload files and rc.d links; `/etc/vpnmanager/` data is
preserved.

```sh
ssh ax3000t 'cd / && tools/test-remove.sh --dry-run'
```

Review the printed plan. Then, if approved:

```sh
ssh ax3000t 'cd / && tools/test-remove.sh'
```

Expected effect:
- All 12 payload paths removed (binaries, LuCI views, ACL/menu, init script,
  keep.d, defaults).
- `/etc/vpnmanager-test/` and manifest removed.
- `/etc/vpnmanager/` data preserved.
- `/etc/rc.d/*vpnmanager*` links removed (none currently).
- `/tmp/vpnmanager-test` and staging removed if present (absent).
- `vpnmand` ubus objects gone after removal.
- Exit code 0.

Note: `tools/test-remove.sh` on the router is the installed copy at
`/usr/libexec/vpnmanager/vpmtestctl`? No — the shell script itself is not
installed. The installed copy is under `/tmp/vpm138-tools/`. Use that copy for
removal:

```sh
ssh ax3000t 'cp /tmp/vpm138-tools/test-remove.sh /tmp/test-remove.sh && \
  cp /tmp/vpm138-tools/common.sh /tmp/test-remove-common.sh 2>/dev/null; \
  /tmp/vpm138-tools/test-remove.sh --dry-run'
```

Actually `test-remove.sh` sources `lib/common.sh` relative to its own dir.
The cleanest is to run the copy already placed at `/tmp/vpm138-tools/`:

```sh
ssh ax3000t 'cd / && /tmp/vpm138-tools/test-remove.sh --dry-run'
```

Then without `--dry-run` for execution. Expected output lists 12 payload
deletes and no data deletion.

### Step C4 — Remove Task 138 temporary artifacts (M138-02)

Run only after C3 succeeds and the service is stopped.

```sh
ssh ax3000t 'rm -rf /tmp/vpm138-build /tmp/vpm138-tools; \
  rm -f /tmp/t138-luci.html /tmp/t138-overview.html /tmp/t138-profiles.html \
        /tmp/t138-server.html /tmp/t138-subscriptions.html /tmp/t138-sid /tmp/t138-token; \
  echo "removed"; \
  ls -d /tmp/vpm138-build /tmp/vpm138-tools 2>&1; \
  ls /tmp/t138-* 2>&1'
```

Expected effect: all listed paths gone; `/tmp/vpnmanager` runtime kept;
`/tmp/log/vpnmanager` and `/tmp/lock/procd_vpnmanager.lock` kept.

### Step C5 — Verify clean state (read-only)

```sh
ssh ax3000t 'echo "--- roots ---"; for r in /etc/vpnmanager-test /tmp/vpnmanager-test; do [ -e "$r" ] && echo "LEFTOVER: $r" || echo "absent: $r"; done; \
  echo "--- payload ---"; for p in /usr/sbin/vpnmand /usr/bin/xray /etc/init.d/vpnmanager; do [ -e "$p" ] && echo "LEFTOVER: $p" || echo "absent: $p"; done; \
  echo "--- procs ---"; pidof vpnmand || echo "vpnmand: none"; pidof xray || echo "xray: none"; \
  echo "--- ubus ---"; ubus list | grep -c vpnmanager; \
  echo "--- protected hashes ---"; sha256sum /etc/config/network /etc/config/firewall /etc/config/dhcp /etc/config/wireless /etc/vpnmanager/*.json'
```

Expected effect: no leftover payload, no vpnmand/xray, 0 vpnmanager ubus
objects, protected hashes identical to baseline.

---

## 4. Install plan (Task 139 Test Build)

### 4.1 Build to install

Built on WSL2 from `work` HEAD `a456708` with pinned Xray
`v26.11.9` commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`
(SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`).

| Field | Value |
|---|---|
| Build ID | `20261214T139` |
| Version | `0.2.0-task139` |
| Source commit | `a456708ebe4d47ad8473455580379c51ca0389db` |
| BUILT_AT | `2026-12-14T07:43:46Z` |
| GOOS / GOARCH | `linux` / `arm64` |
| CGO_ENABLED | `0` |
| build_sha256 (computed) | `332dfcfb4fd3669b40d7683c0db99d677d9a8f366e403abc21dc8155bd534835` |
| Files | 12 |

Host-side build location (WSL2): `/tmp/vpm-testbuild/test/`
(`BUILD`, `install-manifest.txt`, `root/`). This directory is not in the
repository and is not tracked.

Payload to install (paths, modes, SHA-256):

| # | Target path | Mode | SHA-256 (new where changed) |
|---|---|---|---|
| 1 | `/etc/init.d/vpnmanager` | 0755 | `030385362527b449e3f0bea623fa0061b076e1a214564db8258fc6add05d6756` |
| 2 | `/lib/upgrade/keep.d/vpnmanager` | 0644 | `3a3e34c01329a82f17856b3e3458be47a687fd9be7e9dd9bf90572fec29b7431` |
| 3 | `/usr/bin/xray` | 0755 | `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |
| 4 | `/usr/libexec/vpnmanager/vpmtestctl` | 0755 | `f6bf4375fa0b83f222bf24a5dc559b2971d674110d69e3614101ccecbca99b68` |
| 5 | `/usr/sbin/vpnmand` | 0755 | `d99b6548b71cce9003477b3fdfa591b2e66e8c4a99bdcb7bb5a3b47bbf577ad2` |
| 6 | `/usr/share/luci/menu.d/luci-app-vpnmanager.json` | 0644 | `4247669ae76197bb3269aef3deca346526df005969051decd8c4fbc47b19ed18` |
| 7 | `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json` | 0644 | `626819397767796551fea7ba90b3d947570959e1ad4d2d52ac0ade11fff35f7b` |
| 8 | `/usr/share/vpnmanager/defaults/settings.json` | 0644 | `a10ca2f93529748e6f3418768f78b225c404154db48bfc4abad9066f488cb86f` |
| 9 | `/www/luci-static/resources/view/vpnmanager/overview.js` | 0644 | `980717171524809959b842991cb1e014ab6c84f5f53f7ee70aba05a1523c0306` |
| 10 | `/www/luci-static/resources/view/vpnmanager/profiles.js` | 0644 | `3794137fdf61f8b4cd8e159ee2f43baa8481b53eff629deee128b5e4027e5ad6` |
| 11 | `/www/luci-static/resources/view/vpnmanager/server.js` | 0644 | `bc67c92851e0c2960749bcf002e5b421ef3d94a8fb7aaabd196409224b6e6264` |
| 12 | `/www/luci-static/resources/view/vpnmanager/subscriptions.js` | 0644 | `113e6a0fe0fa3e89935042a3ebd8f206f99dd6896f69ae634adaf1bf562a8cfd` (changed) |

Changed from Task 138: `vpnmand` (Task 139 code), `vpmtestctl`, `subscriptions.js`
(M138-M1 auto-update fix plus Task 139 import UX). All other hashes identical.

### 4.2 Transfer the build to the router

```sh
# From WSL2, copy the build directory to the router.
scp -r /tmp/vpm-testbuild/test root@192.168.1.1:/tmp/vpm139-build
ssh ax3000t 'ls -l /tmp/vpm139-build/BUILD /tmp/vpm139-build/install-manifest.txt; \
  sha256sum /tmp/vpm139-build/root/usr/sbin/vpnmand /tmp/vpm139-build/root/usr/bin/xray'
```

Expected effect: `/tmp/vpm139-build/` present on router with `BUILD`,
`install-manifest.txt`, `root/`. No change to product data.

### 4.3 Install

```sh
ssh ax3000t 'cd / && VPNM_TEST_SRC=/tmp/vpm139-build /tmp/vpm138-tools/test-install.sh --dry-run'
```

Review the printed plan (12 files, modes, hashes). Then execute:

```sh
ssh ax3000t 'cd / && VPNM_TEST_SRC=/tmp/vpm139-build /tmp/vpm138-tools/test-install.sh'
```

Note: `test-install.sh` is the copy left in `/tmp/vpm138-tools/` (removed in
C4). If C4 already ran, use a fresh copy transferred with the build, or
re-copy from the repository. Recommended: transfer `tools/test-install.sh`,
`tools/test-remove.sh` and `tools/lib/common.sh` together with the build into
`/tmp/vpm139-tools/` before C4, or skip C4 until after install.

Expected effect:
- Manifest written to `/etc/vpnmanager-test/manifest.json` with status
  `installed`, build_id `20261214T139`, build_sha256 as computed.
- 12 payload files installed with the hashes above.
- Service not started; autostart not enabled.
- No APK package touched.
- `/etc/vpnmanager/` data preserved.
- Exit code 0.

### 4.4 Post-install verification (read-only)

```sh
ssh ax3000t 'echo "=== manifest ==="; \
  jsonfilter -e "@.build_id" -e "@.build_sha256" -e "@.status" < /etc/vpnmanager-test/manifest.json; \
  echo "=== helper validate ==="; /usr/libexec/vpnmanager/vpmtestctl validate-manifest /etc/vpnmanager-test/manifest.json && echo "manifest OK"; \
  echo "=== payload hashes ==="; \
  sha256sum /usr/sbin/vpnmand /usr/bin/xray /www/luci-static/resources/view/vpnmanager/subscriptions.js; \
  echo "=== autostart ==="; /etc/init.d/vpnmanager enabled; echo "enabled_rc=$?"; \
  echo "=== processes ==="; pidof vpnmand || echo "vpnmand: none (expected)"; pidof xray || echo "xray: none (expected)"'
```

Start the service for validation (separate approved step, not part of this
manifest's automatic install):

```sh
ssh ax3000t '/etc/init.d/vpnmanager start; sleep 2; \
  echo "vpnmand_pid=$(pidof vpnmand)"; \
  ubus list | grep -c "^vpnmanager"; \
  ubus call vpnmanager status "{}"'
```

Expected effect: service starts, registers 13 ubus objects, Xray stays stopped,
no listener/route created. Autostart remains disabled.

### 4.5 Post-install protected-state comparison (read-only)

```sh
ssh ax3000t 'sha256sum /etc/config/network /etc/config/firewall /etc/config/dhcp /etc/config/wireless; \
  sha256sum /etc/vpnmanager/*.json; \
  ip route show default; nft list tables; \
  cat /etc/resolv.conf'
```

Expected effect: all protected hashes and network state identical to the
baseline in section 1.

---

## 5. Approval gate

No change has been made to the router by this document. Approval is required
before executing steps C1–C5 and 4.2–4.4.

Owner approval phrase requested: `APPROVE TASK 139 CLEANUP AND INSTALL`

On approval, execution order is:
1. C0 snapshot
2. C1 stop service
3. C2 safety check
4. C3 remove old payload
5. C4 remove Task 138 temp artifacts
6. C5 verify clean
7. 4.2 transfer build
8. 4.3 install
9. 4.4 post-install verification
10. 4.5 protected-state comparison

If any step fails, stop and report; do not continue. In particular:
- If `test-remove.sh` reports changed payload files, do not use `--all`;
  escalate to the owner.
- If any protected hash changes, stop immediately.
- If Xray is running or the lock is held, do not remove anything.

---

## 6. Execution result (2026-12-14)

Approved and executed. Outcome: PASS.

| Step | Result |
|---|---|
| C0 snapshot | Protected hashes recorded; identical to baseline |
| C1 stop service | vpnmand PID 25333 stopped; exit 0; Xray none |
| C2 safety | Xray none; lock free |
| C3 remove old payload | 12 paths removed; `/etc/vpnmanager/` preserved; exit 0 |
| C4 remove Task 138 temp artifacts | `/tmp/vpm138-build`, `/tmp/vpm138-tools`, `t138-*` removed; runtime kept |
| C5 verify clean | No leftover payload, 0 vpnmanager ubus objects, protected hashes unchanged |
| 4.2 transfer build | `/tmp/vpm139-build` created on router; vpnmand sha matches |
| 4.3 install | 12 files installed; manifest status `installed`; build_id `20261214T139`; build_sha256 `332dfcfb4fd3669b40d7683c0db99d677d9a8f366e403abc21dc8155bd534835`; exit 0; service not started; autostart disabled |
| 4.4 post-install verify | Manifest valid; helper validate OK; vpnmand sha `d99b6548...`, Xray sha `1d2987a9...`, subscriptions.js sha `113e6a0f...`; autostart `enabled_rc=1`; no rc.d links; service started on demand: PID 2876, 13 ubus objects; Xray stayed stopped |
| 4.5 protected state | All protected hashes, routes, nft, DNS, WAN unchanged |

Staging directories (`/tmp/vpm139-build`, `/tmp/vpm139-helperdir`, `/tmp/vpm139-tools`, `/tmp/test`) were removed after install. `/tmp/vpnmanager` runtime kept.

Final router state:

| Item | Value |
|---|---|
| Service | running, PID 2876 |
| Xray | stopped |
| Autostart | disabled |
| Build | `20261214T139` (`0.2.0-task139`, source `a456708`) |
| Manifest | `/etc/vpnmanager-test/manifest.json`, status `installed` |
| Subscriptions / servers | 0 / 0 (product data preserved, hashes unchanged) |
| Protected state | unchanged |

## 6. Rollback note

If installation fails part-way, `test-install.sh` writes status
`partial-install` and the manifest remains. Recovery uses the same script
re-run with the same build (it detects the partial state). If removal is
needed, `test-remove.sh` handles `partial-remove`/`partial-install` states.
`/etc/vpnmanager/` product data is never removed by ordinary removal. Full
data removal (`--all`) is out of scope for this task and requires a separate
owner decision.
---

## Task 139-C1 actual results (2026-12-14)

### Cleanup

- `tools/test-remove.sh --all --confirm-delete-data` completed successfully.
- Removed all Test Build payload and `/etc/vpnmanager`, `/etc/vpnmanager-test`, `/var/log/vpnmanager`,
  `/tmp/vpnmanager`, `/var/run/vpn-manager`.
- Protected OpenWrt configuration and network state were not changed by cleanup.

### Build

- Source commit: `cfaefc07b9ba1e5dd919301b1598a05b6254634a`
- Build ID: `20261214T094552Z-cfaefc0`
- Version: `0.2.0-task139`
- vpnmand SHA-256: `b67072917463d96027b6970bbd45a3f09a2cd80eb605111633763e56d150e4cd`
- Build hash (install-manifest): `f59b7ebca0c603a69abf33055a6be936ab0c12f4fc208c1f972488dc575c501f`
- Xray SHA-256: `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`

### Installation

- Installed on AX3000T via `tools/test-install.sh`.
- Manifest: `/etc/vpnmanager-test/manifest.json` (build ID `20261214T094552Z-cfaefc0`).
- Installed vpnmand SHA-256 matches build: `b67072917463d96027b6970bbd45a3f09a2cd80eb605111633763e56d150e4cd`.
- Autostart: disabled (`/etc/rc.d/*vpnmanager` absent, `/etc/init.d/vpnmanager enabled` returns 1).

### Runtime validation

- `vpnmand` started on demand; PID present; Xray remained stopped.
- `ubus` API reachable with session grant; `vpnmanager.subscriptions` preview/confirm/cancel exercised.
- Single URI preview/import succeeded.
- XHTTP Extra: valid JSON accepted; invalid JSON rejected (`vless: invalid xhttp extra`).
- Hysteria2: invalid ALPN rejected; absent ALPN defaults to `h3`.
- Subscription list API did not expose UUID/password/XHTTP Extra.
- Auto-update defaults: `enabled=false`, `interval_hours=24`.
- Test data cleaned up after validation (subscriptions removed).

### Final state

- `vpnmand` stopped after validation.
- Xray stopped.
- Autostart disabled.
