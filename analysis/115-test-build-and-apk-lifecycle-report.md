# Task No. 115 — Test Build Installation Lifecycle and Release APK Corrections

**Date:** 12.12.2026. **Branch:** `work`. **Base:** `9ab4e713bfc59f758bc5104f7d28cbd5989037be`
(Task 114). **Repository content:** English. **Owner report:** Russian.

**Status.** The Test Build installation and removal path is `Implemented` and
`verified in test environment` on the host. The release APK path is
`build passed` with the exact OpenWrt 25.12.6 SDK tool and `verified in test
environment` in an isolated apk root. The router was not touched, no provider
was contacted, `main` was not changed and nothing was merged.

## 1. Scope

Task 114 delivered the installed-artifact inventory and the Phase 4 LuCI pages.
This task audited the two distribution paths separately:

- **Test Build** — the current development and AX3000T validation path:
  `tools/build-test.sh`, `tools/test-install.sh`, `tools/test-remove.sh`,
  `tools/lib/common.sh` and `tools/test-lifecycle.sh`.
- **Release APK** — the future release path: `packaging/vpnmanager/Makefile`
  and the OpenWrt 25.12.6 SDK.

Constraints kept: `work` only, no new branch, no reset/rebase/force-push, no
merge into `main`, `task77-documentation-corrections.patch` untouched
(SHA-256 `a8ca9457a3ec6ceb9c20d86f85c203bdc49a4af34dc7c1babddd290b20feed6d`).

## 2. Test Build audit

The installer and the remover already used one inventory: the allowlist and the
source→target mapping in `tools/lib/common.sh`, the generated
`install-manifest.txt`, and the same mapping again before every removal. The
audit confirmed, and the new tests re-prove:

- every payload file is installed from the manifest, and the manifest must match
  `root/` exactly;
- a target outside the allowlist, a duplicate target, a wrong mode, a missing
  payload file, an unlisted payload file, an unexpected directory, a symlink and
  an unsupported file type are refused before any change;
- an installed `vpnmanager` or `xray-core` APK, an APK-owned target and an
  unknown owner are refused before any change;
- the service is not started and autostart is not enabled;
- normal removal deletes only payload with a matching SHA, preserves
  `/etc/vpnmanager/`, and removes the manifest last;
- `--all` requires the confirmation phrase and removes only the six approved
  roots.

No installer or remover logic change was required. The gap was evidence: the
inventory had no regression test that a new artifact is installed and removed,
and the artifact checker had no test that it detects an omission.

### 2.1. Inventory regression

`tools/test-lifecycle.sh` section 13 adds a new artifact
(`usr/share/vpnmanager/extra/inventory-probe.txt`) to a copy of the tools and a
copy of the fixture. The unmodified installer refuses it (exit 3), the extended
installer installs it, the unmodified remover refuses the manifest (exit 6), and
the extended remover removes it while user data stays. This proves that a
payload file cannot be installed or orphaned without an allowlist entry.

`tools/luci/test-artifacts.js` copies the tree the checker reads and proves:

- the unmodified copy passes;
- a view that `build-test.sh` no longer copies fails;
- a view that the allowlist no longer lists fails;
- a new view wired through the menu, the build, the allowlist and the removal
  mapping passes;
- a new view dropped into the repository without the other steps fails.

## 3. Release APK findings

| ID | Severity | Finding | Disposition |
|---|---|---|---|
| 115-M1 | Major | The upgrade hook restarted `vpnmand` unconditionally. A service that was disabled before the upgrade was started by `default_postinst` and then restarted, so it kept running until reboot. | Fixed: the hook reads the autostart state with `/etc/init.d/vpnmanager enabled`. Enabled → `restart`; disabled → `stop`; restart failure → `stop` and exit 1. |
| 115-M2 | Major | `CONFLICTS:=xray-core` is not translated into apk metadata by SDK 25.12.6, and the post-install `apk info -e xray-core` check ran after `default_postinst` had already started the service. | Fixed: the package appends the apk-native negative dependency `!xray-core` to the generated dependency list. The built APK carries it, and `apk add` refuses the transaction before any file or script. The late `apk` call was removed from the hook. |
| 115-m1 | Minor | No regression test proved that a new Test Build artifact is installed and removed. | Fixed: lifecycle section 13. |
| 115-m2 | Minor | No test proved that the artifact checker detects an inventory omission. | Fixed: `tools/luci/test-artifacts.js`. |

No unresolved Critical or Major finding remains in the audited scope.

### 3.1. SDK evidence

Environment: OpenWrt SDK 25.12.6 mediatek/filogic, `apk-tools 3.0.5`.

- `include/package-pack.mk` passes name, version, tags, description, arch,
  license, origin, url, maintainer, provides, provider-priority, scripts and
  depends to `apk mkpkg`. It passes no conflict field.
- `apk mkpkg --info conflicts:xray-core` fails with
  `invalid info field: conflicts`.
- `apk mkpkg --info depends:!xray-core` is accepted, and `apk add` refuses a
  package that conflicts with an installed one
  (`breaks: vpnmanager-0.2.0-r3[!xray-core]`).
- The built `vpnmanager-0.2.0-r3.apk` metadata contains
  `depends: libc, !xray-core`.
- The generated `post-upgrade` script is `export PKG_UPGRADE=1` followed by the
  `post-install` body: `default_postinst`, then the package hook.

## 4. Changes

| File | Change |
|---|---|
| `packaging/vpnmanager/Makefile` | `PKG_RELEASE:=3`; upgrade hook preserves the autostart state and stops on failure; apk-native `!xray-core` dependency; the late `apk` check removed. |
| `tools/test-lifecycle.sh` | Missing-payload and unlisted-payload refusals; inventory regression section 13. |
| `tools/luci/test-artifacts.js` | New: checker regression for build, allowlist, menu and removal mapping. |
| `analysis/71-lifecycle-scripts-spec.md` | §8.3 upgrade behaviour, §8.6 hook table, §8.7 note, new §8.8 conflict mechanism. |
| `analysis/52-runtime-integration-plan.md` | §11.6 conflict constraint now records the verified apk mechanism. |
| `packaging/vpnmanager/README.md` | Release 3, upgrade hook, conflict evidence, known limits. |
| `analysis/00-README.md`, `ROADMAP.md` | Status and next work. |
| `analysis/114-phase4-installation-lifecycle-report.md` | Pointer to this corrective report. |

## 5. Commands and results

Host: Windows 11, Node 26.13.1. Linux checks: WSL2 Ubuntu 24.04, Go 1.27.4.

| Command | Result |
|---|---|
| `sh -n` on the changed shell tools | exit 0 |
| `node tools/luci/check-artifacts.js` | PASS |
| `node tools/luci/test-artifacts.js` | `RESULT pass=5 fail=0` |
| `sh tools/test-lifecycle.sh` | `RESULT pass=385 fail=0 blocked=0` |
| `sh tools/test-build-guard.sh` | `PASS=61 FAIL=0 BLOCKED=0` |
| `OUT=/tmp/vpm-testbuild/vpm115 sh tools/build-test.sh` | exit 0; 11 payload files, four views |
| `make package/vpnmanager/compile` in SDK 25.12.6 | exit 0; `vpnmanager-0.2.0-r3.apk` |
| `apk adbdump vpnmanager-0.2.0-r3.apk` | `depends: libc, !xray-core`; 24 paths |
| `apk add` with `xray-core` installed | exit 3; `breaks: vpnmanager-0.2.0-r3[!xray-core]`; no vpnmanager file |
| `apk add` without `xray-core` | exit 0; nine payload files, four views, no `vpmtestctl` |
| `apk del vpnmanager` | exit 0; payload removed, `/etc/vpnmanager/settings.json` kept |
| post-upgrade hook in a chroot with stub `functions.sh` and init | enabled → `restart`; disabled → `stop`; restart failure → `stop`, exit 1; fresh → no upgrade branch |

The lifecycle harness runs against a temporary root (`VPNM_TEST_ROOT`). The apk
transactions ran against temporary roots under `/tmp`; no host `/etc`, `/usr`
or `/var` state was used.

## 6. Not verified

- The release APK was built without `/usr/bin/xray`: no pinned Xray binary was
  passed through `XRAY_BIN`. The release build must include it.
- A real `apk upgrade` transaction with the target `functions.sh` and procd was
  not run. The hook logic was exercised with the exact generated script in a
  chroot; hook order on a router is not verified.
- The LuCI pages in a browser, rpcd ACL for a non-root login and `sysupgrade`
  retention were not exercised.
- No AX3000T installation, upgrade or removal was performed.
- The Test Build host evidence does not prove target-router behaviour.

## 7. Decisions

**Test Build: READY FOR INSTALLED-ROUTER VALIDATION.** Host evidence proves
complete and safe install and removal of the current payload, including all four
LuCI pages, the menu, the ACL and the init script, with one inventory and a
regression test for a new artifact.

**Release APK: READY FOR RELEASE SDK VALIDATION.** The exact SDK tool proves the
generated metadata, the native conflict refusal before any script, a clean
install and a clean removal. The remaining release steps are the Xray-inclusive
build and the real upgrade transaction on the target.

Neither decision is Phase 4 acceptance, and neither authorizes installation on
the AX3000T.
