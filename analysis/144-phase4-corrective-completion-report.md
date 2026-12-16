# Task No. 144 — Phase 4 Corrective Completion Report

**Date:** 15.12.2026. **Branch:** `work`. **Base HEAD:**
`c9367d460098bc94cd36cea0c2d0f1406248b7e2`. **Main:** unchanged.

## 1. Scope

Complete the Phase 4 corrective items left open by Task 140 without merging
`main` and without target-router execution:

- M-06: finish periodic log rotation through standard OpenWrt `crond`.
- Preserve GeoIP/GeoSite support while deferring geodata distribution.
- Verify package dependencies against the pinned OpenWrt 25.12.6 feed and
  inspect the built APK metadata.
- Update install, remove, package-hook and lifecycle tests.
- Expand the target matrix in `analysis/141` for all four strategies,
  health/fallback, Hysteria2 QUIC, the populated LuCI workflow and package
  lifecycle.
- Update the affected normative documents, Roadmap and packaging notes.

## 2. Implementation

### 2.1 M-06 — standard `crond` schedule

The package installs exactly one marked line in `/etc/crontabs/root`:

```
0 4 * * * /usr/sbin/logrotate /etc/logrotate.d/vpnmanager >/dev/null 2>&1 # vpnmanager-logrotate
```

- `postinst` preserves every unrelated line, collapses duplicate owned lines
  and reloads a running cron service. It never starts, stops, enables or
  disables `cron`.
- New `postrm` removes only the exact owned line and preserves unrelated
  entries. An empty crontab file is kept. It skips removal when `PKG_UPGRADE`
  is set because `postinst` repairs the entry during an upgrade.
- The write uses a temporary file in the same directory, mode `0600`, owner
  `root`, and an atomic rename. A symlinked crontab or crontab directory is
  refused.
- `tools/lib/common.sh` implements the same contract for the Test Build.
  `tools/test-install.sh` repairs the entry on a repeated install and fails
  with a recoverable `partial-install` manifest if the schedule cannot be
  installed. `tools/test-remove.sh` removes the owned line before the manifest
  is deleted.
- No project timer, daemon or custom scheduler is added.

### 2.2 GeoIP/GeoSite support and missing assets

- The model, validation, compiler and API keep `geoip` and `geosite` rule
  support. No `geoip.dat` or `geosite.dat` is bundled.
- `internal/engine` checks the pinned Xray v26.11.9 asset lookup order:
  `XRAY_LOCATION_ASSET` when set, `/usr/bin`, `/usr/local/share/xray`,
  `/usr/share/xray` and `/opt/share/xray`. The approved expected path remains
  `/usr/share/xray`.
- A missing asset returns `VM_ERR_NOT_FOUND` with the message
  `geo asset missing: <name> (expected at <path>)`. Validation fails before
  Xray start or configuration publication.
- `profiles.list` and `profiles.get` present a profile as `invalid` when a
  required asset is missing. Profiles without geo rules are unaffected.
- The LuCI profiles page shows a localized note that geo rules are supported
  but the data files are not packaged. No downloader, updater, timer or
  GeoData Manager is added. Geodata delivery is a later Roadmap item with an
  unassigned phase.

### 2.3 M-10 — `domain` and `suffix`

**Task 144 historical state:** no product change. Both rule types still compiled
to Xray `domain:`; `suffix` accepted an optional leading dot and `domain` did
not. Pinned Xray v26.11.9 matches the domain itself and its subdomains with
`domain:` and only the exact domain with `full:`. The owner had not yet decided
whether the types were aliases or mapped to distinct matchers.

**Correction (Task 146, 2026-12-16; supersedes this section):** the owner
approved the semantics and Task 146 implemented them. `domain` is exact match
mapped to Xray `full:`; `suffix` is the domain and all subdomains mapped to Xray
`domain:`; boundary matching is mandatory; validation rejects malformed domains
and matcher prefixes; no `keyword`/`regexp` types are added. See `analysis/146`.

### 2.4 Dependencies and feed

- `packaging/vpnmanager/Makefile` keeps `DEPENDS:=+logrotate` and the
  apk-native `!xray-core` conflict.
- `libubus`, `libubox` and `libblobmsg-json` are not runtime dependencies:
  both target binaries are static Go binaries with no `NEEDED` entries.
- The earlier SDK warning came from an incomplete feed configuration, not an
  unavailable package. After `./scripts/feeds update -a` and
  `./scripts/feeds install logrotate`, the pinned OpenWrt 25.12 packages feed
  (`093d551675b1119a06ef224d419905e8d6b2af1a`) supplied `utils/logrotate`
  3.22.0.

## 3. Checks and evidence

Host checks were run on WSL2 (Ubuntu, Linux) from the native repository.

| Check | Result |
|---|---|
| `gofmt -l cmd internal` | No output |
| `go test ./...` | Pass |
| `go test -race ./internal/engine ./internal/api ./internal/profiles ./internal/xray` | Pass |
| `go vet ./...` | Pass |
| `sh -n tools/lib/common.sh tools/test-install.sh tools/test-remove.sh tools/test-lifecycle.sh tools/test-package-prerm.sh` | Pass |
| `sh tools/test-package-prerm.sh` | `PASS=70 FAIL=0` |
| `sh tools/test-lifecycle.sh` | `pass=425 fail=0 blocked=1`; the blocked row is the cron symlink case because the test platform did not create the symlink |
| `sh tools/test-logrotate.sh` | `PASS=46 FAIL=0 BLOCKED=0` |
| `sh tools/test-build-guard.sh` | `PASS=78 FAIL=0 BLOCKED=1` |
| `node --check luci/htdocs/luci-static/resources/view/vpnmanager/profiles.js` | Pass |
| `git diff --check` | Pass |

SDK build (`openwrt-sdk-25.12.6-mediatek-filogic_gcc-14.3.0_musl.Linux-x86_64`):

- `tools/build-test.sh` produced the Test Build payload with the pinned Xray
  binary, SHA-256
  `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`.
- `make package/vpnmanager/compile V=s` produced
  `bin/packages/aarch64_cortex-a53/base/vpnmanager-0.2.0-r3.apk`
  (15 666 394 bytes).
- `apk adbdump` reports `depends: libc, logrotate, !xray-core`, 25 paths, and
  the generated `post-install`, `post-upgrade`, `pre-deinstall` and
  `post-deinstall` scripts. The cron install hook is present in `post-install`
  and `post-upgrade`; the cron removal hook is present in `post-deinstall`.
- `readelf -d` reports no `NEEDED` entries for `vpnmand` or `xray`.

## 4. Documentation updated

`analysis/52` §9.6/§11.3/§11.4/§11.6, `analysis/13` §4.3/§8, `analysis/17`
REQ-028/REQ-137, `analysis/12` §3.5, `analysis/23` W-15 and scenarios 155–157,
`analysis/71` §7.3/§8.1/Appendix A.1/Appendix G, `ROADMAP.md`,
`packaging/vpnmanager/README.md`, `analysis/00-README.md` and the expanded
matrix in `analysis/141` §2.1.

## 5. Findings and corrections before completion

- `tools/build-test.sh` did not reject a symlinked `OUT` path itself: the
  parent walk started above the target. The existing build-guard test caught
  this as exit 3 instead of exit 9. The script now checks `-L "$OUT_ABS"`
  before the parent walk; `tools/test-build-guard.sh` passes.
- Two test bugs were corrected while running the new cron tests: cron stub
  state was not passed explicitly to child shells, and the reload-failure case
  installed over an unchanged crontab, so no reload occurred. Both tests now
  force the intended condition and pass.

## 6. Target validation status

`analysis/141` §2.1 adds T-01…T-08 for the four strategies, health/fallback,
Hysteria2 QUIC, the populated LuCI workflow and package lifecycle. Every
AX3000T row remains `BLOCKED — owner authorization required`. No router
command was executed in this task. The existing C-01…C-16 rows remain
applicable; C-09 and C-10 were updated for the implemented cron entry and the
verified feed.

## 7. Open owner decisions and remaining risks

- **M-10 (closed in Task 146; supersedes the Task 144 open item):** the owner
  approved `domain` = exact = Xray `full:` and `suffix` = domain and subdomains
  = Xray `domain:`, with boundary validation and no `keyword`/`regexp`; this is
  implemented and host-verified in Task 146. Target routing validation remains
  blocked.
- **Geodata delivery:** decide whether and how `geoip.dat`/`geosite.dat` will
  be delivered. The current behavior only reports the missing asset.
- **Target authorization:** W-15 log rotation, all four strategies,
  health/fallback, Hysteria2 QUIC, LuCI browser workflow and package lifecycle
  still need an authorized AX3000T test window.
- **Risk:** `copytruncate` can lose lines written in the copy/truncate window;
  this is documented and not hidden. Rotation while the flash is full still
  needs target measurement.
- **Risk:** host tests use isolated roots and cron stubs; they do not replace
  real `apk` and `crond` behavior on OpenWrt.

Phase 4 is **not accepted**, `main` is unchanged and nothing was merged.
