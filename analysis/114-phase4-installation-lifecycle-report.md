# Task No. 114 — Phase 4 Installation Lifecycle, LuCI Services Integration and Documentation Alignment

**Date:** 12.12.2026. **Branch:** `work`. **Base:** `af2822e23e3c8cfd1abdb14dd87b55df179c96d2`
(Task 113). **Repository content:** English. **Owner report:** Russian.

**Status.** The installation lifecycle and the LuCI Services integration are
`Implemented` and `verified in test environment` on the host. The APK was not
built or installed, the router was not touched, no provider was contacted and
nothing was merged into `main`. The recorded decision is **READY FOR
INSTALLED-ROUTER VALIDATION**.

## 1. Scope

The task audited the installation, upgrade and removal path of the current
Phase 4 implementation, integrated the product into the standard LuCI
**Services** menu, tied the build output to one installed-artifact inventory,
extended the host tests and aligned the documentation. No product behaviour was
changed, no parallel lifecycle mechanism was added, and procd remains the only
owner of `vpnmand`.

Constraints kept: `work` only, no reset/rebase/force-push, no merge into `main`,
`task77-documentation-corrections.patch` untouched
(SHA-256 `a8ca9457a3ec6ceb9c20d86f85c203bdc49a4af34dc7c1babddd290b20feed6d`).

## 2. Installed-artifact inventory

The maintained inventory is **Appendix A.1 of `analysis/71-lifecycle-scripts-spec.md`**.
It lists every installed path with its source, purpose, owner, mode, class
(immutable payload, generated, user data, runtime, Test Build only), install
step, normal-removal behaviour and upgrade/sysupgrade behaviour.

The inventory was derived from the actual build output, not from earlier file
lists: `tools/build-test.sh` was run and its `root/` and `install-manifest.txt`
were compared with the table. It is enforced by `tools/luci/check-artifacts.js`,
which fails when the repository files, the copy steps, the Test Build allowlist
in `tools/lib/common.sh`, the removal mapping, the menu view paths and the ACL
file disagree.

Ownership model:

- APK files: owned by the apk database. No second file list is kept.
- Test Build files: owned by `/etc/vpnmanager-test/manifest.json`, and every
  path and SHA is re-checked against the allowlist before removal.
- `/etc/vpnmanager/`: user data in both cases, never payload, never removed by
  package removal.
- `tools/test-remove.sh --all`: the only documented operation that deletes user
  data; it requires the confirmation phrase.

## 3. Findings

| ID | Severity | Finding | Disposition |
|---|---|---|---|
| 114-C1 | Critical | `tools/build-test.sh` copied only `overview.js`, and the allowlist listed only that file. Since `85cd171` the repository also holds `profiles.js`, `subscriptions.js` and `server.js`, and the menu points to `vpnmanager/profiles` and `vpnmanager/subscriptions`. An installed package therefore had two dead menu entries and an unreachable server detail page. | Fixed: build and allowlist install all four views at their exact paths and modes. |
| 114-M1 | Major | `/usr/share/ucode/luci/controller/vpnmanager.uc` was installed with a top-level `VPN Manager` node and a stage 1 message that the ubus backend did not exist, so the menu had a duplicate node with a false state. | Fixed: removed from the payload; the source file `luci/ucode/controller.uc` was deleted. |
| 114-M2 | Major | `packaging/vpnmanager/Makefile` hook comments and error messages were Russian, contrary to the repository language rule, and `PKG_RELEASE` still named the release without the Phase 4 files. | Fixed: English hooks, same behaviour; `PKG_RELEASE:=2`. |
| 114-M3 | Major | No check tied the repository UI files to the installed payload, so 114-C1 could recur silently. | Fixed: `tools/luci/check-artifacts.js`; lifecycle fixture now installs and removes the LuCI artifacts. |
| 114-M4 | Major | The server detail page was unreachable. `subscriptions.js` links to `admin/services/vpnmanager/server/<id>`, but the menu had no `server` node. Without a `wildcard` node the LuCI dispatcher stops at the parent and renders the parent view, so the link opened the subscriptions page and `server.js` was dead code. | Fixed: hidden menu node `admin/services/vpnmanager/server` with `wildcard: true` and no `title` (not shown in the menu); the check script now requires an exact menu node for every `L.url` target and a `wildcard` flag on hidden nodes. |
| 114-M5 | Major | The working tree held CRLF copies of `files/init.d/vpnmanager` and the packaging Makefile while the repository stores LF. A Test Build built from that tree installed `#!/bin/sh\r`, which `sh` rejects. | Fixed: `tools/build-test.sh` refuses a payload with CR (exit 8, files listed); `.gitattributes` covers `Makefile` and `packaging/**`; the working tree was normalized to LF. |
| 114-m1 | Minor | The init script created the runtime, lock and log directories without refusing a symlinked final component; `chmod` would follow it. | Fixed: `prepare_runtime_dirs` refuses a symlink before `mkdir`/`chmod` (spec section 4.3). |
| 114-m2 | Minor | The LuCI pages call write methods while the menu depends on the read ACL group, so a read-only account sees controls that rpcd will refuse. | Accepted: this is the approved least-privilege model (read access must render the page; the refusal is truthful). Recorded, not changed. |
| 114-m3 | Minor | The `vpnmanager` package does not depend on `luci-base`; the UI files would be inert without LuCI. | Accepted: `analysis/52` §11.3 keeps LuCI a separate package; recorded as a release note. |

No unresolved Critical or Major finding remains.

## 4. Changes

| File | Change |
|---|---|
| `tools/build-test.sh` | Copies all four Phase 4 views; no ucode controller; refuses a payload that contains CR. |
| `tools/lib/common.sh` | Allowlist and source→target mapping extended to the four views; ucode controller entry removed. |
| `luci/ucode/controller.uc` | Deleted (stage 1 placeholder, duplicate menu node). |
| `files/init.d/vpnmanager` | Refuses a symlinked runtime, lock or log directory before `mkdir`/`chmod`. |
| `packaging/vpnmanager/Makefile` | English hooks and error messages; `PKG_RELEASE:=2`; behaviour unchanged. |
| `.gitattributes` | `Makefile` and `packaging/**` are LF, so a CR cannot reach a generated hook. |
| `luci/menu.d/luci-app-vpnmanager.json` | Hidden `wildcard` node for the server detail route. |
| `tools/luci/check-artifacts.js` | New: menu, view, ACL and allowlist consistency; exact `L.url` route match and wildcard rule. |
| `tools/test-lifecycle.sh` | Fixture ships the LuCI artifacts; new section 12 checks install, removal, changed-view preservation and data preservation. |
| `analysis/71`, `analysis/52`, `analysis/00-README.md`, `ROADMAP.md`, `packaging/vpnmanager/README.md` | Inventory, contracts, status and packaging text aligned. |

## 5. Commands and results

Environment: Linux WSL2, Go 1.27.4, Node 26.13.1 (Windows).

| Command | Result |
|---|---|
| `node tools/luci/check-artifacts.js` | PASS — menu paths, four views, ACL groups, allowlist, removal mapping, `L.url` targets |
| `node tools/luci/check-rpc-errors.js` | PASS |
| `node tools/luci/check-profile-state.js` | PASS |
| `node tools/luci/check-profiles-assign.js` | PASS |
| `OUT=/tmp/vpm-testbuild/audit114 sh tools/build-test.sh` | exit 0; 11 payload files; four views; no ucode controller |
| `sh tools/test-lifecycle.sh` | `RESULT pass=363 fail=0 blocked=0` |
| `sh tools/test-build-guard.sh` | `PASS=61 FAIL=0 BLOCKED=0` |
| `sh -n files/init.d/vpnmanager` and the changed shell tools | exit 0 |

The lifecycle harness runs against a temporary root (`VPNM_TEST_ROOT`); it never
touches the host `/etc`, `/usr`, `/var` or `/tmp` state it does not own.

## 6. LuCI Services integration

- Menu file: `/usr/share/luci/menu.d/luci-app-vpnmanager.json`, four nodes:
  three visible nodes `admin/services/vpnmanager` (overview), `.../profiles`,
  `.../subscriptions`, and one hidden node `.../server` with `wildcard: true`
  and no `title`. All four are type `view` and are guarded by the
  `luci-app-vpnmanager` ACL group.
- Overview route: `admin/services/vpnmanager`; the subpages are tabs of the same
  node. The server detail page is `admin/services/vpnmanager/server/<id>`, is
  opened from the subscriptions page, and is not shown in the menu.
- Removal: the menu, ACL and view files are package payload and disappear with
  the package; no other Services entry is touched. The lifecycle harness checks
  the removal and the idempotent reinstall.
- RPC/ACL: the ACL file is unchanged. The read group (`status`, `config.get`,
  server, subscription, profile, device, policy, maintenance, audit, log,
  diagnostics, backup reads) and the two write groups are disjoint; the check
  script enforces this and rejects any section other than `read`/`write` with
  any resource other than `ubus`.

## 7. Still required on the installed router

- Build release 2 in the OpenWrt 25.12.6 SDK and inspect the APK payload and
  metadata (`apk info -L`), including the `CONFLICTS` limitation.
- `apk add`, `apk upgrade` with autostart on and off, `apk del`, `apk add`
  again: hook order, service state, `settings.json` unchanged.
- LuCI in a real browser: Services entry, page navigation, backend-unavailable
  state, ACL enforcement for a non-root login.
- `sysupgrade` retention of `/etc/vpnmanager/`.
- Real-server provider testing remains a separate owner-approved window.

## 8. Decision

**READY FOR INSTALLED-ROUTER VALIDATION.**

This decision covers the host-verified installation lifecycle and LuCI
integration only. It is not Phase 4 owner acceptance, not a target verification
and not an authorization to install on the AX3000T.

**Follow-up.** Task 115 completed the Test Build inventory regression and the
release APK corrections (upgrade service state and the apk-native `xray-core`
conflict); see `analysis/115-test-build-and-apk-lifecycle-report.md`.
