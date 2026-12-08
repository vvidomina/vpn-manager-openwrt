# E-05 PF-03 artifact transfer and verification (Task 90)

**Date:** 2026-12-08.
**Task:** 90 — transfer the frozen Test Build bundle to the target router and complete PF-03.
**Base:** `3fde361379b5441a7c6ee93851af3f66785c22f9` (`origin/main` at branch creation).
**Branch:** `task-90-e05-pf03-verification`.

Owner confirmations applied: **B-8 is confirmed** (no active VPN tunnel the window may
disturb; SSH management does not depend on the engine under test) and **PF-06 method A**
is selected (`tools/test-install.sh` + `tools/test-remove.sh`). Neither confirmation
authorizes installation or E-05 execution, and neither was started.

Only the temporary transfer and read-only verification described below were performed.

## 1. Commits

| Item | Value |
| --- | --- |
| Base commit | `3fde361379b5441a7c6ee93851af3f66785c22f9` = `origin/main` after `git fetch --prune` |
| Frozen test source | `3fde361379b5441a7c6ee93851af3f66785c22f9` |
| Branch | `task-90-e05-pf03-verification` |
| Report commit | recorded in the final chat report and in `git log` |

`analysis/88-e05-target-preflight.md` and `analysis/89-e05-artifact-readiness.md` are not
in `main` yet; they exist on `task-88-e05-preflight` and `task-89-e05-artifact-readiness`
and were reviewed there. This branch adds only this report and the B-7 status update
described in §8.

## 2. Local frozen bundle

The bundle is the Task 89 build `build/e05-r1` of the WSL2 checkout
`/home/user/work/vpn-manager-openwrt`, detached at `3fde361`, with
`BUILD_ID=e05-3fde361-r1`. It was re-verified before transfer, not rebuilt:

```
BUILD_ID=e05-3fde361-r1
VERSION=0.2.0-lifecycle
SOURCE_COMMIT=3fde361379b5441a7c6ee93851af3f66785c22f9
GOOS=linux
GOARCH=arm64
CGO_ENABLED=0
BUILT_AT=2026-12-08T02:12:35Z
```

It was copied to a Windows temporary staging directory
`C:/Users/user/AppData/Local/Temp/e05-pf03-3fde361` (12 files: 10 payload, `BUILD`,
`install-manifest.txt`) and hashed there before the transfer. `BUILD` itself is
`21b9eccd172e498e2fa4bc3bf920bd69cbd65afcd7130c770c15a9812fe93017`,
`install-manifest.txt` is
`8a2da2f5d04c34b4bf25b99bcb6c40dcaf9f8eb8ab7320a975a1c6ad4d26196f`. All ten payload
digests equal the Task 89 report and the manifest.

## 3. Router identity and connection

- Approved alias `ax3000t`, key-only, `BatchMode=yes`, `ConnectTimeout=10`,
  `SSH_CONNECTION=192.168.1.132 55344 192.168.1.1 22`.
- `uname -n` → `OpenWrt`; model → `Xiaomi Mi Router AX3000T`;
  `DISTRIB_RELEASE=25.12.6`, `DISTRIB_REVISION=r33311-981c978eff`,
  `DISTRIB_ARCH=aarch64_cortex-a53`; `boot_id=31cbfd90-db27-4603-a4d3-a26342d1db37`
  (unchanged since Task 88, so no reboot happened in between).
- Session user `uid=0(root)`; `/tmp` is `tmpfs` with 116.4 MB free before the transfer.

## 4. Temporary destination

`/tmp/e05-pf03-3fde361` — verified absent before the transfer
(`ls: No such file or directory`, exit 1) and no other `/tmp/e05*` path existed. The
directory was created by a plain `mkdir` inside the same `ssh` command, so a
pre-existing directory would have aborted the transfer instead of being written into.

## 5. Commands

Local staging and hash check:

```
wsl cp -a /home/user/work/vpn-manager-openwrt/build/e05-r1 \
        /mnt/c/Users/user/AppData/Local/Temp/e05-pf03-3fde361
cd /c/Users/user/AppData/Local/Temp/e05-pf03-3fde361
sha256sum root/usr/sbin/vpnmand root/usr/libexec/vpnmanager/vpmtestctl root/usr/bin/xray \
          install-manifest.txt BUILD
find root -type f -exec sha256sum {} +
```

Transfer (tar stream over the approved SSH connection, compressed):

```
set -o pipefail
cd /c/Users/user/AppData/Local/Temp/e05-pf03-3fde361
tar czf - BUILD install-manifest.txt root \
  | ssh -o BatchMode=yes -o ConnectTimeout=10 ax3000t \
      'mkdir /tmp/e05-pf03-3fde361 && tar xzf - -C /tmp/e05-pf03-3fde361 && echo EXTRACTED'
# EXTRACTED, pipelineRc=0
```

Router-side verification (read-only):

```
D=/tmp/e05-pf03-3fde361
find $D -type f | wc -l
find $D -mindepth 1 | sort
wc -c $D/BUILD $D/install-manifest.txt $D/root/usr/sbin/vpnmand \
      $D/root/usr/libexec/vpnmanager/vpmtestctl $D/root/usr/bin/xray
find $D -type f -exec sha256sum {} +
cat $D/BUILD
sha256sum $D/install-manifest.txt
ls -l /usr/bin/xray /usr/sbin/vpnmand /etc/init.d/vpnmanager /etc/vpnmanager-test
for c in /proc/[0-9]*/comm; do ... xray|vpnmand ...; done
netstat -ltnup | grep -E ':(1844[3-9]|1080[1-7]) '
ubus call service list '{"name":"vpnmanager"}'
```

## 6. Verified identities on the router

`fileCount = 12`; the tree contains exactly `BUILD`, `install-manifest.txt` and
`root/` with the ten allowlisted payload paths, no symlinks and no extra file.

| File | Bytes | SHA-256 |
| --- | ---: | --- |
| `root/usr/sbin/vpnmand` | 3 473 568 | `eb5db8932c69cdeed37bc151d4f24389eb4d8b204ad72387f68026dde1cfb3c6` |
| `root/usr/libexec/vpnmanager/vpmtestctl` | 3 211 424 | `192ce0f671fd23705c6bccaa6cc427f505bf6727918d61180b562466ae9a0697` |
| `root/usr/bin/xray` | 30 015 648 | `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |
| `root/etc/init.d/vpnmanager` | 1 473 | `ab0ca091f1dbc3a8ca808c0150887a9d77c68edab56b22f7f483f9eaba76e788` |
| `root/lib/upgrade/keep.d/vpnmanager` | 92 | `3a3e34c01329a82f17856b3e3458be47a687fd9be7e9dd9bf90572fec29b7431` |
| `root/usr/share/vpnmanager/defaults/settings.json` | 339 | `a10ca2f93529748e6f3418768f78b225c404154db48bfc4abad9066f488cb86f` |
| `root/usr/share/rpcd/acl.d/luci-app-vpnmanager.json` | 2 868 | `55963fe95531b01c3cc835930068b260009a97022061188ae21cc0f09a5e9c56` |
| `root/usr/share/luci/menu.d/luci-app-vpnmanager.json` | 204 | `9048da0f0ed4353b95aa6d3e4c8da303aaff41a0de549b4868b941dd4610877c` |
| `root/usr/share/ucode/luci/controller/vpnmanager.uc` | 1 276 | `eaebadd24e550da467a19a94c491d2a43446d0210f1cd872abeca04154b1082d` |
| `root/www/luci-static/resources/view/vpnmanager/overview.js` | 1 996 | `a4f800a538d95a400b9f9490d9bcbfa279af4d1ef9482262b58e00f2357650ce` |
| `BUILD` | 171 | `21b9eccd172e498e2fa4bc3bf920bd69cbd65afcd7130c770c15a9812fe93017` |
| `install-manifest.txt` | 1 456 | `8a2da2f5d04c34b4bf25b99bcb6c40dcaf9f8eb8ab7320a975a1c6ad4d26196f` |

Every value equals the local staging copy, the Task 89 report and the manifest rows.
`BUILD` names `SOURCE_COMMIT=3fde361…` and `BUILD_ID=e05-3fde361-r1`, so the identity is
established from content, not from file names or timestamps.

**Ownership and modes after extraction.** The tar stream came from a Windows staging
copy, so the extracted files are owned by `197609:197121` and the binaries are `0644`
rather than `0755`; `BUILD` and `install-manifest.txt` are `0644`, directories `0755`.
This does not affect PF-06 method A: `tools/test-install.sh` reads each source file by
path, verifies its SHA-256 against the manifest, copies it to a staging file, applies the
mode from the manifest (`0755`/`0644`) and `chown 0:0` on the target, and never inherits
the source mode or owner. It is recorded here because a reader could otherwise mistake
the `/tmp` modes for the installed modes.

**State outside the destination.** `/usr/bin/xray`, `/usr/sbin/vpnmand`,
`/etc/init.d/vpnmanager` and `/etc/vpnmanager-test` are still absent; no `xray` or
`vpnmand` process exists; `/var/run/vpn-manager` does not exist; nothing listens in
18443–18449 or 10801–10807; `ubus call service list '{"name":"vpnmanager"}'` is empty;
`boot_id` is unchanged, `/tmp` usage grew from 364 KB to 35.4 MB, which is the bundle
itself.

## 7. PF-03 result — PASS

PF-03 ("artifact identity") requires that Xray matches `1d2987a9…` (re-verified, not
assumed), that `vpnmand` and `vpmtestctl` match their pinned sizes and digests, that
every manifest entry equals its digest, and that the source identity is unambiguous.
All four conditions were verified on the target in this task: ten payload files, the
manifest and `BUILD` match byte for byte, from the frozen source `3fde361`. PF-03 →
**PASS**. B-7's closure condition ("the frozen commit's artifacts are pinned and PF-03
matches them on the target") is met.

This does not raise any C-claim: C-1, C-2 and C-3 still require their own runs, and
PF-03 is repeated at the start of each window because the bundle lives on `tmpfs`.

## 8. Normative update

`analysis/80-e05-target-integration-test-plan.md` §5 is updated only for B-7, because its
own rule closes that blocker when the frozen commit's artifacts are pinned and PF-03
matches them on the device. The row and the §5.1 evidence entry now record the closure
with `analysis/90` as evidence and state that PF-03 still repeats per window. B-5 stays
open (no full PF-01…PF-05 capture of an approved window). The owner's B-8 confirmation was
given at the start of this task and is recorded in the header above; the plan's B-8 rows are
reconciled in Task 91 (`analysis/80` §5, §5.1), which keeps PF-05 in the approved window as
the remaining verification. This task does not change the other rows.

## 9. Non-actions

`tools/test-install.sh` and `tools/test-remove.sh` were not run on the router; no payload
was copied to a final system path; `vpmtestctl` was not copied to `/tmp/e05-<token>/` and
was not executed; no Xray lock was created or acquired; no service was started, stopped,
restarted, reloaded, enabled or disabled; no C-1, C-2 or C-3 test ran; no UCI, firewall,
nftables, route, fwmark, DNS, interface or IPv6 change was made; no APK operation ran; no
existing file, log or runtime state was modified; the router was not rebooted; the
evidence directory `/tmp/e05-pf03-3fde361` was left in place; nothing was merged and no
branch was deleted. The only router writes are the new `/tmp/e05-pf03-3fde361` directory
and its 12 files.

## 10. Prerequisites for the installation window

1. Owner acceptance of this PF-03 result and of the B-7 closure in §8.
2. Explicit approval to run `tools/test-install.sh` on the target, with the bundle already
   present at `/tmp/e05-pf03-3fde361` (or a fresh copy re-verified the same way), and to
   copy `vpmtestctl` to `/tmp/e05-<token>/` for C-2.
3. The window itself, the rollback decision (ordinary removal; never `--all`), and the
   approval for the C-1 procd start/stop/respawn observations.
4. `PF-07`/`PF-08` WSL2 helper and monitor preflight, still not performed.
5. `C-3` remains deferred until `procd → vpnmand → Xray` exists in the product.
