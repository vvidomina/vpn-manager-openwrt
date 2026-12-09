# E-05 artifact freeze and installation readiness (Task 89)

**Date:** 2026-12-08.
**Task:** 89 — B-7 artifact freeze, Task 88 status corrections and PF-06 Method A audit.
**Base:** `3fde361379b5441a7c6ee93851af3f66785c22f9` (`origin/main` after the Task 86 merge).
**Branch:** `task-89-e05-artifact-readiness`.
**Owner decision applied:** PF-06 method (a), `tools/test-install.sh` + `tools/test-remove.sh`.

Preparation and audit only. Nothing was installed or copied to the router, no service
was started, and no E-05 test (C-1, C-2, C-3) was executed.

## 1. Commits

| Item | Value |
| --- | --- |
| Base commit | `3fde361379b5441a7c6ee93851af3f66785c22f9` = `origin/main` at branch creation |
| Frozen test source | `3fde361379b5441a7c6ee93851af3f66785c22f9` |
| Branch | `task-89-e05-artifact-readiness` |
| Report commit | recorded in the final chat report and in `git log` |

The frozen source is the current accepted `main`: it contains the merged Test Build
tooling (`56f385c`, source `3b16e83`) and the Task 86 documentation reconciliation,
and it is not a historical Task 72/79/80 branch. No product code differs between
`b9b75c3` and `3fde361` in any way the artifacts depend on — and that is not assumed
here: the digests were measured again from `3fde361`, not carried over.

## 2. Artifact inventory (B-7)

Build environment: WSL2 Ubuntu 24.04, repository `/home/user/work/vpn-manager-openwrt`
fast-forwarded through `git fetch` and checked out detached at `3fde361` (clean tree,
no CRLF files in `tools/`, `cmd/`, `files/`, `luci/`, `internal/`), Go 1.27.4 linux/amd64,
`GOOS=linux GOARCH=arm64 CGO_ENABLED=0`, `tools/build-test.sh` with
`XRAY_BIN=/home/user/work/task78-work/build/openwrt-arm64/xray`,
`VERSION=0.2.0-lifecycle`, `BUILD_ID=e05-3fde361-r1`, `OUT=build/e05-r1`.

```
BUILD_ID=e05-3fde361-r1
VERSION=0.2.0-lifecycle
SOURCE_COMMIT=3fde361379b5441a7c6ee93851af3f66785c22f9
GOOS=linux
GOARCH=arm64
CGO_ENABLED=0
```

| Path in layout | Target | Bytes | Mode | SHA-256 |
| --- | --- | --- | --- | --- |
| `usr/sbin/vpnmand` | `/usr/sbin/vpnmand` | 3 473 568 | 0755 | `eb5db8932c69cdeed37bc151d4f24389eb4d8b204ad72387f68026dde1cfb3c6` |
| `usr/libexec/vpnmanager/vpmtestctl` | `/usr/libexec/vpnmanager/vpmtestctl` | 3 211 424 | 0755 | `192ce0f671fd23705c6bccaa6cc427f505bf6727918d61180b562466ae9a0697` |
| `usr/bin/xray` | `/usr/bin/xray` | 30 015 648 | 0755 | `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |
| `etc/init.d/vpnmanager` | `/etc/init.d/vpnmanager` | 1 473 | 0755 | `ab0ca091f1dbc3a8ca808c0150887a9d77c68edab56b22f7f483f9eaba76e788` |
| `lib/upgrade/keep.d/vpnmanager` | `/lib/upgrade/keep.d/vpnmanager` | 92 | 0644 | `3a3e34c01329a82f17856b3e3458be47a687fd9be7e9dd9bf90572fec29b7431` |
| `usr/share/vpnmanager/defaults/settings.json` | same | 339 | 0644 | `a10ca2f93529748e6f3418768f78b225c404154db48bfc4abad9066f488cb86f` |
| `usr/share/rpcd/acl.d/luci-app-vpnmanager.json` | same | 2 868 | 0644 | `55963fe95531b01c3cc835930068b260009a97022061188ae21cc0f09a5e9c56` |
| `usr/share/luci/menu.d/luci-app-vpnmanager.json` | same | 204 | 0644 | `9048da0f0ed4353b95aa6d3e4c8da303aaff41a0de549b4868b941dd4610877c` |
| `usr/share/ucode/luci/controller/vpnmanager.uc` | same | 1 276 | 0644 | `eaebadd24e550da467a19a94c491d2a43446d0210f1cd872abeca04154b1082d` |
| `www/luci-static/resources/view/vpnmanager/overview.js` | same | 1 996 | 0644 | `a4f800a538d95a400b9f9490d9bcbfa279af4d1ef9482262b58e00f2357650ce` |

`vpnmand` and `vpmtestctl` are static `ELF 64-bit LSB executable, ARM aarch64`,
stripped. The Xray pin is unchanged and independently re-verified from two copies
(`task78-work/build/openwrt-arm64/xray` and `build-repro/openwrt-arm64/xray`), both
30 015 648 B and `1d2987a9…`, matching the pinned value in `analysis/80` §8.

**Reproducibility.** Two builds of the same commit into separate output directories
(`e05-r1`, `e05-r2`) produced identical bytes for all three binaries and a
byte-identical `install-manifest.txt`. The only difference between the two `BUILD`
files is `BUILT_AT` (one second apart), so `build_sha256`, which hashes the `BUILD`
content, differs between runs; the payload digests do not. This is a provenance
observation, not a build defect: the installer compares `build_sha256` consistently
within one tree, and nothing in E-05 compares two builds by that field.

**B-7 status.** The tested source is now unambiguous (`3fde361`), the artifact
identities are measured, and the two builds agree, so B-7 is **ready for target
verification**. It is not closed: PF-03 must still re-hash the transferred files on
the router inside an approved window. `analysis/80` was not edited by this task, so
its B-7 row still reads "open" — that row needs the owner's normative update; this
report is evidence, not a status change by itself.

## 3. Host checks

Run in the same WSL2 checkout at `3fde361`:

| Check | Command | Result |
| --- | --- | --- |
| Go tests | `CGO_ENABLED=0 go test ./...` | all packages `ok`, exit 0 |
| Build-contract guard | `sh tools/test-build-guard.sh` | `PASS=61 FAIL=0 BLOCKED=0`, exit 0 |
| Harness contract | `sh tools/test-harness.sh` | `PASS=28 FAIL=0 BLOCKED=1`, exit 0 (same blocked case as before: a foreign `xray` cannot be provoked safely) |
| Lifecycle suite | `sh tools/test-lifecycle.sh` | `RESULT pass=212 fail=0 blocked=0`, exit 0 |

The scripts are committed without the executable bit in this checkout, so they were
invoked through `sh`; this is a checkout-mode detail, not a script defect.

**Installer/remover against the frozen layout** (isolated `VPNM_TEST_ROOT`,
host-built `vpmtestctl` as the manifest helper, `VPNM_TEST_SRC=build/e05-r1`):

| Scenario | Observed |
| --- | --- |
| `test-install.sh --dry-run` | Plan lists exactly the ten paths with modes `0755`/`0644`, `build_sha256=26e9999928f8f6bc6a83c93d63d6a1b487411e3a14672f18254b9231629ba7cf`, "изменения не выполнялись" |
| `test-install.sh` | exit 0; ten payload files at the target modes; `/etc/vpnmanager-test/manifest.json` written `0600` with `status: installed`; no service started |
| `test-remove.sh` (normal) | exit 0; all ten payload files and the manifest removed; an unrelated `/etc/vpnmanager/settings.json` sentinel kept intact |
| `test-remove.sh` after the payload was tampered | exit 8; the changed file is preserved, the manifest becomes `partial-remove`, nothing else is deleted |
| `test-remove.sh --all --confirm-delete-data` | exit 0; payload, manifest, manifest dir and created dirs removed; no files left under the test root |

## 4. Task 88 report corrections

`analysis/88-e05-target-preflight.md` is not yet in `main` (it lives on
`task-88-e05-preflight`), so the reviewed file was imported into this branch for the
two corrections only:

1. **PF-04.** Section 6 now separates the confirmed baseline from the unexecuted
   probe: the clean process/lock baseline is confirmed, the `vpmtestctl lockprobe`
   step is **NOT VERIFIED**, and the section no longer reads as a passed lock probe.
2. **B-8.** Section 7 and §9 now state explicitly that B-8 stays open until the owner
   confirms the network-path conditions; PF-05 observations do not close it.

No other PF result was changed.

## 5. PF-06 method A audit

### 5.1. Paths, modes and ownership

The installer does not trust the manifest: it maps every `source` through
`testbuild_target_for()` and `testbuild_mode_for()` in `tools/lib/common.sh` and
rejects any pair outside this table. The ten targets are exactly the ten sources of
`testbuild_sources()`, and the frozen build contains no other file:

| Target | Mode | Owner |
| --- | --- | --- |
| `/usr/bin/xray` | 0755 | 0:0 |
| `/usr/sbin/vpnmand` | 0755 | 0:0 |
| `/usr/libexec/vpnmanager/vpmtestctl` | 0755 | 0:0 |
| `/etc/init.d/vpnmanager` | 0755 | 0:0 |
| `/usr/share/vpnmanager/defaults/settings.json` | 0644 | 0:0 |
| `/lib/upgrade/keep.d/vpnmanager` | 0644 | 0:0 |
| `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json` | 0644 | 0:0 |
| `/usr/share/luci/menu.d/luci-app-vpnmanager.json` | 0644 | 0:0 |
| `/usr/share/ucode/luci/controller/vpnmanager.uc` | 0644 | 0:0 |
| `/www/luci-static/resources/view/vpnmanager/overview.js` | 0644 | 0:0 |

No other path can be installed: a manifest line with a different target, mode,
`uid`/`gid` other than 0:0, an unknown `source`, a duplicate path/source, a symlink,
a fifo or an extra directory is rejected with code 3 before any write. `uid`/`gid`
are forced to 0:0 with `chown` on the real device (`is_test_root` skips it only in
host tests).

### 5.2. Preflight before write

Validation order: build metadata format, manifest line count/fields, allowlist
match, `safe_abs_path`/`safe_rel_path`, existence and SHA-256 of every source file,
`root/` ↔ manifest equality, `testbuild_parents_safe` for every target, APK
ownership of every existing target, the `vpnmanager`/`xray-core` package conflict,
`process_state_check` (no running `vpnmand`, no foreign `xray`, lock free), and only
then the manifest and staging directories are created. An existing manifest with a
different `build_id`/`build_sha256` aborts with code 4; an existing target without a
manifest aborts with code 4 and is never overwritten.

### 5.3. Writes, interruption and rollback

Each file is copied to `$STAGE`, re-hashed, copied to a `.vpmtmp.$$` sibling, `chmod`ed,
`chown`ed, `sync`ed and `mv`ed into place; the manifest is written as `installing`
before the loop and as `installed` afterwards. A failure switches it to
`partial-install` and exits 8; a rerun recognises `installing`/`partial-install` and
resumes only when every already-present file matches its digest. Ordinary removal
deletes only payload files whose digest matches, keeps `/etc/vpnmanager`, logs and
runtime, removes `/etc/rc.d` links that point at the test init script, and on any
mismatch preserves the file, sets `partial-remove` and exits 8. `--all` deletes the
six approved roots, requires `--confirm-delete-data` without a TTY, and restores
nothing.

### 5.4. Gaps and residual risks

- **`vpmtestctl` has two roles.** Method (a) installs it at
  `/usr/libexec/vpnmanager/vpmtestctl` because the installer uses it as the manifest
  helper; the C-2 run copies the same binary to `/tmp/e05-<token>/vpmtestctl` as
  `analysis/80` §8 requires. The installed path is inside the approved ten-path
  allowlist, so the allowlist is not expanded — but the window brief must state both
  roles so the `/tmp` copy is not mistaken for a second, unapproved install.
- **SIGKILL between `cp` and `mv`** can leave a `.vpmtmp.<pid>` file beside a target.
  Neither `test-remove.sh` mode deletes such a file (it is not in the manifest and not
  under an `--all` root). The window is one `mv` wide, and PF-01/PF-06 record the
  directory listing before and after; a stale file would be visible and must be
  reported, not silently removed.
- **`--all` is dangerous with pre-existing data.** If `/etc/vpnmanager` existed before
  the window, `--all` would delete owner data. It cannot pre-exist here (PF-01 recorded
  it absent), and `analysis/80` RB-03 forbids `--all` in that case; the window must
  still use ordinary removal, not `--all`.
- **Empty directories remain after ordinary removal.** `created_dirs` are removed only
  by `--all`; normal removal leaves the created directories in place. This is
  cosmetic and matches RB-03's "remove a directory only if it was created and empty",
  but it means "everything is gone" is only true for files.
- **`build_sha256` includes `BUILT_AT`**, so it is not reproducible across builds
  (§2). Only the payload digests and the manifest are reproducible.
- No gap was found that could overwrite an unmanaged file, remove an unmanaged file,
  or leave a partial payload undetected on the target.

## 6. Remaining blockers and prerequisites for the installation window

B-7 is ready for target verification, but the window is still not authorized and
needs, in order:

1. Owner acceptance of this report and the frozen identity `3fde361` with the digests
   in §2; owner confirmation that B-8's network-path conditions hold.
2. Transfer of the `build/e05-r1` tree to the router by the approved method — `scp`
   is unavailable on this device (no `sftp-server`), so the existing tar-over-ssh
   stream is the only path — with SHA-256 re-verified there (PF-03).
3. Explicit approval for `test-install.sh` on the target and for the `/tmp` copy of
   `vpmtestctl`; then approval for the C-2 and C-1 runs, the window and rollback.
4. `PF-07`/`PF-08` WSL2 helper and monitor preflight, which was not part of this task.

C-3 remains deferred until `procd → vpnmand → Xray` exists in the product.

## 7. Explicit non-actions

No router installation, removal, upgrade or package operation; no binary, script,
harness or configuration copied to the router; no procd/service start, stop, restart,
reload, enable or disable; no C-1, C-2 or C-3 test; no router file, log, lock, process
or configuration change; no UCI, firewall, nftables, routing, fwmark, DNS, interface or
IPv6 change; no reboot; no product-code or installer-code change; no merge and no
branch deletion. Builds and tests ran only on the WSL2 host, and the router was not
contacted in this task.
