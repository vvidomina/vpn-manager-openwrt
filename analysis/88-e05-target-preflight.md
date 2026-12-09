# E-05 target preflight (Task 88)

**Date:** 2026-12-08.
**Task:** 88 — Task 86 merge and read-only E-05 target preflight (PF-01…PF-06).
**Base:** `3fde361379b5441a7c6ee93851af3f66785c22f9` (`main` after the Task 86 merge).
**Branch:** `task-88-e05-preflight`.
**Target:** Xiaomi Mi Router AX3000T, OpenWrt 25.12.6, reached with the approved SSH alias `ax3000t` (`root@192.168.1.1`, key-only).

This is a preflight record, not an E-05 run. No E-05 test (C-1, C-2 or C-3),
installation, service operation, build or router modification was performed. The
normative documents were not changed: `analysis/80-e05-target-integration-test-plan.md`
still carries B-5 as open and `main` still has no target evidence for it.

## 1. Task 86 merge (Part 1)

| Item | Value |
| --- | --- |
| Source branch | `task-86-doc-reconcile`, HEAD `bebae0143549d93803444ae6ad31b229271e018c` (the reviewed commit) |
| Reviewed base of `main` before the merge | `77f72d82aee7e9fd6b4afab1f46ed81d7f116737` (unchanged after `git fetch --prune`) |
| Merge commit | `3fde361379b5441a7c6ee93851af3f66785c22f9`, `--no-ff`, history preserved |
| `main` after push | local `3fde361379b5441a7c6ee93851af3f66785c22f9` = `origin/main` |
| Files in the merge | `ROADMAP.md`, `analysis/00-README.md`, `analysis/80-e05-target-integration-test-plan.md`, `analysis/82-task72-testbuild-adaptation-report.md` — 91 insertions, 70 deletions, documentation only |

The three unique commits were `8bc2bc9`, `3af1a54` and `bebae01`; the diff against
`77f72d8` contained no code, script, test, build, packaging or configuration change.
`task-80-e05-test-plan` (`892fef6`) was not merged and was not modified;
`task-86-doc-reconcile` and every other branch were retained. Part 2 was started
from the resulting `origin/main` (`3fde361`).

## 2. Method

- One SSH session per capture through the approved alias, key-only, `BatchMode=yes`,
  `ConnectTimeout=10`. All commands were read-only: `cat`, `ls`, `find … -exec ls`,
  `sha256sum`, `uname`, `uptime`, `free`, `df`, `ps`, `netstat`, `ip`, `nft list`,
  `ubus call … list/dump`, `apk info`, `command -v`, `readlink`, `grep`.
- No command wrote to the filesystem, changed configuration, started or stopped a
  service, touched a lock or a process, or changed network state. Captures were kept
  in the terminal output instead of files on the device, so not even a temporary
  capture directory was created there.
- Caveat for reproductions: `pgrep -f xray`, `pgrep -f vpnmand` and
  `pgrep -f openvpn` match the inspecting shell's own `ash -c` command line. Their
  hits in this session were the session itself (PIDs 11666 and 11785), not engines.
  The authoritative check used `/proc/*/comm` and `/proc/*/exe`, which cannot
  self-match; the exact-PID `pgrep -x xray` / `pgrep -x vpnmand` returned no hits.

## 3. Target identity (PF-01, read-only)

```
DISTRIB_RELEASE='25.12.6'  DISTRIB_REVISION='r33311-981c978eff'
DISTRIB_TARGET='mediatek/filogic'  DISTRIB_ARCH='aarch64_cortex-a53'
Linux OpenWrt 6.12.112 #0 SMP Sat Oct 17 21:45:38 2026 aarch64 GNU/Linux
board_name "xiaomi,mi-router-ax3000t"  rootfs_type "squashfs"
up 13 days, 18:22   Mem: 239024 total, ~115000 available   Swap: 0
overlayfs:/overlay 57.6M, 54.4M available; /tmp tmpfs 116.7M, 116.4M available
boot_id 31cbfd90-db27-4603-a4d3-a26342d1db37 (identical in both captures)
```

**Shared paths.** All six are absent; nothing pre-exists that E-05 could collide
with or would have to preserve:

```
/tmp/vpnmanager            No such file or directory
/var/run/vpn-manager       No such file or directory
/var/log/vpnmanager        No such file or directory
/etc/vpnmanager            No such file or directory
/etc/vpnmanager-test       No such file or directory
/tmp/e05*  /tmp/xray*  /tmp/vpnmanager/.xray-*.json   No such file or directory
/var/run/vpn-manager/xray.lock                        No such file or directory
```

**Processes and locks.** `/proc/*/comm` contains no `xray`, `vpnmand` or `openvpn`;
no `/proc/*/exe` resolves to such a binary; `pgrep -x xray` and `pgrep -x vpnmand`
return nothing. `/etc/init.d` has no `vpnmanager`, `/etc/rc.d` has no link for it,
`ubus call service list '{"name":"vpnmanager"}'` returns an empty object, and
`uci show vpnmanager` returns `Entry not found`.

**Network and services.** One nftables table, `inet fw4`, 157 lines, 30 tables and
chains; `ip rule` has only the three default entries (`local`, `main`, `default`);
`ip route show default` is `default via 95.55.24.1 dev pppoe-wan proto static`;
interfaces are `lo`, `eth0`, `wan`, `lan2`–`lan4`, `br-lan`, `phy0-ap0`, `phy1-ap0`,
`pppoe-wan` — no `tun*`, `tap*`, `wg*` or any other tunnel. Listeners:
dropbear `192.168.1.1:22` and `[fd0a:9818:c7b2::1]:22`, uhttpd `:80`/`:443`,
dnsmasq on `53` (loopback, LAN, WAN address), dnsmasq `:67`, odhcp6c `:546`,
odhcpd `:547`. Nothing listens in `18443–18449` or `10801–10807`. `/etc/resolv.conf`
points at `127.0.0.1` and `::1` (local dnsmasq). No `vpnmanager`-related UCI,
package, ACL, menu or LuCI file exists.

**Baseline stability.** The raw `nft list ruleset` SHA-256 differs between captures,
as expected from packet and byte counters; with counters normalized the digest is
identical in both captures (`bc9d45ba…`), and the normalized text of a third capture
4 s later is identical again. The listener set (proto, address, state, program) is
byte-identical between two captures. Nothing structural moved; boot_id, route table
and `ip rule` are unchanged. PF-01 → **PASS**.

## 4. Platform capabilities (PF-02, read-only)

```
curl=/usr/bin/curl  sha256sum=/usr/bin/sha256sum  jsonfilter=/usr/bin/jsonfilter
hexdump=/usr/bin/hexdump  find=/usr/bin/find  netstat=/bin/netstat
timeout=/usr/bin/timeout  setsid=/usr/bin/setsid  flock=/usr/bin/flock
/bin/sh -> busybox   /bin/sleep -> busybox   uname -m: aarch64
BusyBox v1.37.0 (2026-11-17 20:18:22 UTC) multi-call binary
```

Every tool the plan requires is present. The BusyBox `flock` **applet** is present
(`/usr/bin/flock` answers as an applet, not "applet not found"); B-6 asked only for
this record, and the product does not use the applet. `/proc` is mounted
`rw,nosuid,nodev,noexec,relatime` with no `hidepid`, so `readlink /proc/<pid>/exe`
and `/proc/<pid>/stat` are available to root — needed by PF-04. PF-02 → **PASS**.
Nothing was installed or updated.

## 5. Artifact identity (PF-03) — BLOCKED

Expected, from `analysis/80` §8 and `analysis/82` §13 (source `b9b75c3`, tooling head
`3b16e83`): Xray `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`,
`vpnmand` 3 473 568 B `eb5db8932c69cdeed37bc151d4f24389eb4d8b204ad72387f68026dde1cfb3c6`,
`vpmtestctl` 3 211 424 B `192ce0f671fd23705c6bccaa6cc427f505bf6727918d61180b562466ae9a0697`.

On the target none of them exists: `/usr/bin/xray`, `/usr/sbin/xray`,
`/usr/sbin/vpnmand`, `/usr/share/vpnmanager` are absent, `apk info -W /usr/bin/xray`
reports `Could not find owner package`, and no pinned artifact is staged anywhere.

The available off-device build output is old Task 72 material and does **not** match:

| Artifact | Size | SHA-256 | Provenance |
| --- | --- | --- | --- |
| WSL `build/vpnmand-linux-arm64` | 3 473 568 | `6edbda5ba652a5bb53f4e23cd225bfe3db66a7529fc6b8c4d2524b9d388405c6` | WSL clone at `92fd90e`, not the tested commit; size matches the pin, digest does not |
| WSL `build/test/root/usr/sbin/vpnmand` | 5 168 781 | `bdd0a34fa4f75dbe0ace0f9596837043749b58704af35b2b83e45951e4d2616e` | `BUILD_ID=20261201T115527Z-091d8d4`, `SOURCE_COMMIT=091d8d4…`, `VERSION=0.2.0-lifecycle` |
| WSL `build/test/root/usr/libexec/vpnmanager/vpmtestctl` | 4 121 737 | `396380defae5800dab0af540d2922d89ce0d05c46af5349e5de6f795aef54412` | same `091d8d4` build, manifest entries differ from the pin |

Neither the Xray artifact nor a `vpmtestctl`/`vpnmand` pair with the pinned digests is
available. PF-03 → **BLOCKED**. Building the frozen commit, recording its manifest,
and staging the binaries are separate, unauthorized work (see §8).

## 6. Lock and process safety (PF-04) — clean baseline confirmed, `lockprobe` NOT VERIFIED

There is no Xray process, no `vpnmand`, no lock file and no lock holder; the lock path
itself does not exist. `/proc` is fully visible to root (PF-02), so an owned engine can
be identified by `/proc/<pid>/exe`, `/proc/<pid>/stat` start time and its parent, and a
foreign one by the same fields. On this baseline there is nothing to disambiguate.

**Confirmed:** the clean process and lock baseline — no engine, no `vpnmand`, no lock
file, no lock holder, and the lock path absent in both captures. That absence is
structural and identical in the two pre-test captures, not dynamic churn.

**Not verified:** the `vpmtestctl lockprobe` step of PF-04 has never run. `vpmtestctl`
is not on the device and may only be copied as part of the separately approved PF-06
preparation, so the probe result is **NOT VERIFIED**, not PASS. The "lock free"
statement rests on the absence of the lock path and of any engine, not on a probe.
If an `xray` process or a held lock is present at the start of the real window,
PF-05's abort rule applies. No lock was acquired, no process was started, stopped,
killed or adopted.

## 7. Network and owner connectivity (PF-05) — PASS, with risks

- WAN: PPPoE `pppoe-wan`, address `178.71.250.132`, peer/gateway `95.55.24.1`,
  default route over it, `proto static`. IPv6 `fd0a:9818:c7b2::/64` on `br-lan`,
  `wan6` (`dhcpv6`) not up.
- Management: `br-lan` `192.168.1.1/24`; SSH is reached over the LAN from
  `192.168.1.132` and over `[fd0a:9818:c7b2::1]:22`. Neither path depends on the WAN.
- No VPN or tunnel of any kind is active; there is no third-party path that the test
  could disturb, and no owner-managed VPN is present to protect beyond the ordinary
  PPPoE service.
- **B-8 stays open.** These PF-05 observations describe the current network path; they
  do not close B-8. Only the owner can confirm that the window may use this path and
  that no VPN/tunnel it depends on will be disturbed.
- Risks: the router is the live gateway for its LAN (fw4 counters show ~705 k accepted
  LAN packets), so any test that rewrites routes, rules, `fwmark` or DNS would interrupt
  clients. The plan's C-1/C-2 scope does not touch those; the harness engine's own
  outbound traffic uses the WAN and is confined to the test. The management session is
  on the LAN and independent of the WAN, so an Internet-path failure would not lock the
  operator out. A reboot or a firewall/network reload would, and is out of scope. No
  network, firewall, route, rule, DNS or interface state was changed.

## 8. Installation and procd actions (PF-06) — NOT PERFORMED, approval required

Method (a), `tools/test-install.sh` with the Test Build tree, installs exactly the ten
allowlisted paths and nothing else:

```
/usr/bin/xray                                   /etc/init.d/vpnmanager
/usr/sbin/vpnmand                               /usr/share/vpnmanager/defaults/settings.json
/usr/libexec/vpnmanager/vpmtestctl              /lib/upgrade/keep.d/vpnmanager
/usr/share/rpcd/acl.d/luci-app-vpnmanager.json  /usr/share/luci/menu.d/luci-app-vpnmanager.json
/usr/share/ucode/luci/controller/vpnmanager.uc  /www/luci-static/resources/view/vpnmanager/overview.js
```

It sets 0755/0644, writes `/etc/vpnmanager-test/manifest.json`, creates no `/etc/rc.d`
link, starts nothing, and refuses (`exit 4`) if a target exists without a manifest.
All ten targets are currently absent, so the refusal path would not trigger — but the
installation was not run. Method (b) is a manual copy of `/usr/sbin/vpnmand`,
`/usr/bin/xray`, `/etc/init.d/vpnmanager` and `/usr/share/vpnmanager/defaults/settings.json`
after recording each path, plus `vpmtestctl` only under `/tmp/e05-<token>/`.

C-1 additionally needs procd actions that would be performed only inside the approved
window: `start`, `stop`, `restart` and respawn observation of the `vpnmanager`
instance. None of them was performed, and no procd instance, UCI file or init script
was created or changed.

## 9. Readiness and required approvals before E-05

The router itself is a clean, stable, well-identified target: nothing from a previous
run exists, all required tools are present, no engine or VPN is active, and the LAN
management path is independent of the WAN. C-1 and C-2 are **not** ready to run today
for one reason: PF-03 is blocked.

Before the split E-05 window the owner must separately approve and provide:

1. **B-7 resolution.** Freeze the exact test commit, build `vpnmand`, `vpmtestctl` and
   the ARM64 Xray from it with `tools/build-test.sh`, record the manifest and SHA-256
   values, and confirm the LF checkout. PF-03 then re-hashes them on the device.
2. **PF-06 method and installation approval** (method (a) or (b)), which is currently
   not authorized by the plan or by this task, including the copy of `vpmtestctl` to
   `/tmp/e05-<token>/`.
3. **Approval to run C-2** (harness and the harness-owned Xray) and **C-1** (procd
   start/stop/respawn), with the chosen window and rollback (RB-03/RB-04).
4. **PF-07/PF-08 WSL2 helper preflight and monitor** on the Windows/WSL2 side, which
   this task did not perform.
5. **B-8 owner confirmation** that the router has no active VPN/tunnel the window may
   disturb and that the SSH path does not depend on the engine under test. The PF-05
   observations above are evidence for that decision; they do not make it.
6. `C-3` stays deferred until the product path `procd → vpnmand → Xray` is implemented.

B-5 remains open in `analysis/80`: this preflight reduces its uncertainty but is not
the full PF-01…PF-05 capture of an approved window, and no test has run.

## 10. Explicit non-actions

No E-05 test, C-1, C-2 or C-3 run; no package installation, removal, upgrade or build;
no binary, test file or configuration copied to the router; no procd or service
operation; no reboot; no change to UCI, firewall/fw4/nftables, routes, rules, `fwmark`,
DNS, interfaces or IPv6; no modification of any existing file, log, lock or process;
no branch deletion; no merge other than the authorized Task 86 merge. The target was
inspected read-only over SSH, and the only Git operations were the authorized merge,
the push of `main`, and the creation and push of `task-88-e05-preflight`.
