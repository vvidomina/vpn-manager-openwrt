# Task No. 140 — Phase 4 Corrective Implementation Report

**Date:** 15.12.2026. **Branch:** `work`. **Base HEAD:** `a23c9822e478a4f8be87242fc514ab9c16ca01a6`.
**Repository content:** English. **Owner report:** Russian.

**Status:** implementation, host checks and SDK package build are complete.
On-target router tests remain **BLOCKED — owner authorization required**.
W-15 on-target rotation scheduling/measurement remains **BLOCKED — technical
prerequisite missing** and owner authorization. The normative `domain`/`suffix`
question (M-10) remains **BLOCKED — owner decision required**. Phase 4 is
**not accepted** and `main` is not changed.

## 1. Scope and constraints

One consolidated corrective task for audit findings M-01, M-02, M-03, M-04,
M-06, M-07, M-08, M-09, M-11 and M-12, the approved M-09 semantics and the
documented M-10 stop. Work stayed on the existing `work` branch. No branch was
created or switched, no reset/rebase/force-push was done, `main` was not merged
or modified, and the untracked files `.wsl_tmp_config` and
`task77-documentation-corrections.patch` were preserved. No Phase 5 work was
added; absent geodata is not treated as a Phase 4 defect. Xray remains pinned to
v26.11.9, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`.

## 2. Findings and resolution

| Finding | Result | Implementation and evidence |
|---|---|---|
| M-01 — start/upgrade intent authority | Fixed | `internal/core/core.go` reads the persistent `intent` and takes locked configuration snapshots in `Start`, `Stop`, `Degrade` and `SetIntent`. `internal/xray/process.go` adds `NewComponentWithIntent`; the intent check runs **after** ownership/PID/lock/orphan probes and before any start. A disabled intent never starts Xray even when a saved configuration exists. A read error returns `VM_ERR_STORAGE`. `cmd/vpnmand/main.go` reads persistent `settings.json` for the intent closure and requires both the persistent store and Profile Manager; Profile Manager is registered before Xray. Status does not report `DISABLED_BY_USER` while an owned Xray is running. Covered by `internal/xray/intent_test.go` (including the held-lock degraded case) and `internal/core/core_race_test.go`. |
| M-02 — effective observations and fallback diagnostics | Fixed | `internal/engine/engine.go` reads the selector, strategy and `fallbackTag` from the **running** Xray configuration, not saved settings. Observations are marked `selected`; all observed rows are preserved. Freshness uses each row's `LastTry`; stale records enter neither alive nor dead verdicts. Cold start, no data, stale, API error and engine-down states are distinct. `leastPing`/`leastLoad` cold start derives a fallback with `basis=cold_start`; no fresh/stale alive outbound gives `no_alive_outbound` only where pinned Xray semantics allow it. `random`/`roundRobin` do not claim fallback while candidates are unobserved or missing. Unreadable settings suppress any DIRECT/block fallback claim. Every fallback remains `source=derived`. `luci/.../overview.js` shows selected rows, cold-start explanation, DIRECT versus blackhole wording, and never asserts DIRECT when settings are unreadable. Covered by `internal/engine/observe_test.go`. |
| M-03 — freshness TTL | Fixed | `internal/xray/observatory.go` sets `FreshnessTTL = 312 * time.Second` (`300 s probe interval + 2 × 5 s maximum probe time + 2 s grace`). Probe interval and timeout are unchanged. Tests check 307/311/312/313 s boundaries, milliseconds, missing data and forward clock skew. No. 12, 17, 20 and 13 document 312 s. |
| M-04 — strict profile input | Fixed | `internal/api/profiles.go` requires `name`, `domain_strategy`, `global_proxy`, `route_order`, `lists.direct` and `lists.proxy`; every rule requires `type` and `value`; `port` is required for a port rule and forbidden otherwise. Missing fields, wrong JSON types, invalid enums and invalid lists return `VM_ERR_VALIDATION`. `id` is optional on create but a wrong type is rejected. `expected_revision` is optional and must be a non-negative integer, otherwise `VM_ERR_INVALID_ARGUMENT`. `Profile.Validate` runs before persistence; a failed request does not partially change persistent state. Covered by `internal/api/profiles_strict_test.go`. |
| M-06 — standard logrotate | Fixed (artifact); target W-15 blocked | Added `files/etc/logrotate.d/vpnmanager` with one stanza for `/var/log/vpnmanager/vpnmanager.log`, `xray/access.log` and `xray/error.log`: `daily`, `minsize 1M` (not `size`), `compress`, `rotate 1`, `copytruncate`, `missingok`, `notifempty`; mode 0644. No custom daemon, timer or global `logrotate.conf` edit. `packaging/vpnmanager/Makefile` adds `DEPENDS:=+logrotate`; `tools/build-test.sh` packages the file at 0644; `tools/lib/common.sh` allowlists it. `tools/test-logrotate.sh` passes 46/46 and `tools/test-build-guard.sh` checks the manifest/mode. OpenWrt logrotate has no crond entry; target scheduling, flash/RAM measurement and on-target rotation remain W-15 and are not claimed. |
| M-07 — mandatory pinned Xray artifact | Fixed | `tools/build-test.sh` requires `XRAY_BIN` before deleting the output directory and rejects unset, missing, unreadable, non-executable, non-ELF, non-64-bit-little-endian, wrong-type, wrong-architecture and hash-mismatched binaries against `tools/xray/manifest.json` (`openwrt-arm64`: `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`; `wsl2-amd64`: `a16afe3ab9d10bb06c06f4a7a7d4747d65e60c8ea367971ac0dda7a7df000771`). `packaging/vpnmanager/Makefile` refuses to package without an executable pinned `/usr/bin/xray`, checks the hash before and after copy and after install, keeps `CONFLICTS:=xray-core`, installs `/usr/bin/xray` at 0755 and removes `vpmtestctl` from the production package. `RSTRIP:=:` disables SDK stripping so the pinned Xray bytes are not rewritten. `tools/test-build-guard.sh` passes 84/84; SDK positive and negative builds are recorded in §4. |
| M-08 — synchronized `Core` configuration reads | Fixed | `internal/core/core.go` uses one locked configuration snapshot for lifecycle and intent paths. `internal/core/core_race_test.go` runs concurrent `SetIntent`, `Degrade`, `Stop`, exit-callback and repeated lifecycle operations under `go test -race`; all packages pass. |
| M-09 — Default deletion semantics | Fixed per approved semantics | `internal/profiles/model.go` defines the built-in Default and Restricted identifiers. `internal/profiles/profiles.go` protects `prf_default` and `prf_restricted` from removal with `VM_ERR_FORBIDDEN` (and protects any built-in profile). Default remains editable; Restricted remains read-only. Covered by `internal/profiles/profiles_test.go` and direct RPC tests in `internal/api/profiles_strict_test.go`. |
| M-10 — `domain` versus `suffix` semantics | Not changed; owner decision requested | The normative model lists `domain` and `suffix` without distinct matching semantics; the compiler currently maps both to Xray's `domain:` prefix after validation. Task 140 did not guess a change. Recorded in No. 12 §4.3, No. 13 §4.3 and this report. Smallest owner decision: state whether `domain` and `suffix` are aliases, or give the exact Xray matcher mapping for each (for example `full:` versus `domain:`). |
| M-11 — package `prerm` ownership safety | Fixed | `packaging/vpnmanager/Makefile` `prerm` verifies `pidof` availability, `pidof vpnmand`, `pidof xray`, regular non-symlink lock path, `flock` availability and a free lock when the lock exists, regular non-symlink PID path, `/proc` availability, strict decimal PID (no empty/zero/leading-zero/non-digit value) and refuses when `/proc/<pid>` exists. It never kills, never deletes lock/PID/state and never deletes user data; unverifiable state fails closed. The same PID-state rules are in `tools/lib/common.sh` (`process_state_check`, `orphan_state_check`, `pidfile_state_check`). `tools/test-package-prerm.sh` passes 40/40; `tools/test-lifecycle.sh` includes the PID-state regression and passes 405/405. |
| M-12 — ownership scenarios 144–145 | Fixed in test plan | `analysis/23-test-plan.md` rewrites scenario 144 (unexpected Xray exit while `vpnmand` remains alive: no automatic restart because procd owns `vpnmand`, not Xray) and scenario 145 (`vpnmand` crash with live Xray: inherited lock/orphan refusal, no second Xray, no adoption/kill). New scenarios 153–154 preserve the old procd `vpnmand` respawn-limit/reset coverage. All remain `**not executed** [Т]`. |

## 3. Files changed

- **Go code:** `cmd/vpnmand/main.go`, `internal/core/core.go`,
  `internal/xray/process.go`, `internal/xray/observatory.go`,
  `internal/engine/engine.go`, `internal/api/profiles.go`,
  `internal/profiles/model.go`, `internal/profiles/profiles.go`.
- **Regression tests:** `internal/xray/intent_test.go`,
  `internal/xray/observatory_test.go`, `internal/core/core_race_test.go`,
  `internal/engine/observe_test.go`, `internal/api/profiles_strict_test.go`,
  `internal/profiles/profiles_test.go`.
- **UI:** `luci/htdocs/luci-static/resources/view/vpnmanager/overview.js`.
- **Packaging/tooling:** `files/etc/logrotate.d/vpnmanager`,
  `tools/build-test.sh`, `tools/lib/common.sh`, `tools/test-build-guard.sh`,
  `tools/test-lifecycle.sh`, `tools/test-logrotate.sh`,
  `tools/test-package-prerm.sh`, `packaging/vpnmanager/Makefile`,
  `packaging/vpnmanager/README.md`.
- **Documentation:** `analysis/12-stage2-ubus-api.md`,
  `analysis/13-stage2-data-models.md`, `analysis/17-requirements-matrix.md`,
  `analysis/20-state-machines.md`, `analysis/23-test-plan.md`,
  `analysis/52-runtime-integration-plan.md`,
  `analysis/71-lifecycle-scripts-spec.md`, plus reports 140–143 and the
  navigation note in `analysis/00-README.md`.

## 4. Executed checks and results

Environment: Windows host Git Bash; WSL2 Ubuntu 24.04, Go `go1.27.4
linux/amd64`; Windows Node `v26.13.1`; host `logrotate 3.21.0`; pinned Xray
binaries under `/home/user/work/task78-work/build/`; OpenWrt SDK 25.12.6
`mediatek-filogic` (`gcc-14.3.0_musl`).

| Check | Command | Result |
|---|---|---|
| Formatting | `gofmt -l cmd internal` | No output |
| Focused tests | `go test -count=1 ./internal/xray ./internal/core ./internal/engine ./internal/api ./internal/profiles` | Pass |
| Race detector | `go test -race -count=1 ./internal/core ./internal/xray ./internal/engine ./internal/profiles ./internal/api` | Pass |
| Full Go suite | `go test ./...` (WSL2/Linux) | All packages pass |
| Vet | `go vet ./...` | Pass |
| ARM64 static build | `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build -trimpath -buildvcs=false -ldflags "-s -w" ./cmd/vpnmand` | Pass; ELF aarch64 |
| Lifecycle host suite | `sh tools/test-lifecycle.sh` | `RESULT pass=405 fail=0 blocked=0` |
| Logrotate host suite | `sh tools/test-logrotate.sh` | `PASS=46 FAIL=0 BLOCKED=0` |
| `prerm` host suite | `sh tools/test-package-prerm.sh` | `PASS=40 FAIL=0` |
| Build-guard suite | `XRAY_BIN=/home/user/work/task78-work/build/openwrt-arm64/xray sh tools/test-build-guard.sh` | `PASS=84 FAIL=0 BLOCKED=0` |
| LuCI artifact check | `node tools/luci/check-artifacts.js` | Pass |
| LuCI artifact mutation test | `node tools/luci/test-artifacts.js` | `RESULT pass=5 fail=0` |
| Overview syntax | `node --check luci/htdocs/luci-static/resources/view/vpnmanager/overview.js` | Pass |
| Whitespace/conflict check | `git diff --check` | Pass |
| Task 138 corpus verifier | `go run ./tools/task138/verify tools/task138/corpus/fixtures.json <out>` | `fixtures PASS: valid_uri=27 invalid_uri=40 valid_json=18 invalid_json=29 configs=45` |

The Windows `cmd/vpnmand` tests that rely on kernel `flock` are an existing
platform limitation (three tests fail under Windows); the Linux/WSL2 full
suite passes. Host checks are not target proof.

### 4.1 Test Build payload

`OUT=/tmp/vpm-testbuild/vpm140 XRAY_BIN=/home/user/work/task78-work/build/openwrt-arm64/xray sh tools/build-test.sh`
succeeded with BUILD_ID `20261215T123349Z-a23c982`, VERSION
`0.2.0-lifecycle`, SOURCE_COMMIT
`a23c9822e478a4f8be87242fc514ab9c16ca01a6`. The payload contains the mandatory
pinned `/usr/bin/xray` at 0755 with SHA-256
`1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` and
`/etc/logrotate.d/vpnmanager` at 0644; `install-manifest.txt` matches `root/`.

### 4.2 Release APK in the OpenWrt 25.12.6 SDK

Final command: `make package/vpnmanager/clean package/vpnmanager/compile -j1 V=s`
in the SDK package tree — exit 0.

| Artifact property | Observed value |
|---|---|
| APK | `bin/packages/aarch64_cortex-a53/base/vpnmanager-0.2.0-r3.apk` |
| Size | 15 663 763 bytes |
| SHA-256 | `5bf2e56b0efb4e1dc25c53638b39fec839334cdb586128a0e70ff2f43e9338b8` |
| `apk adbdump` depends | `libc, logrotate, '!xray-core'` |
| Package paths | 25 paths; `vpmtestctl` absent |
| `/usr/bin/xray` | 0755, 30 015 648 bytes, SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |
| `/usr/sbin/vpnmand` | 0755, 12 517 536 bytes, SHA-256 `f07cc00df85f008d681fe232b9f5ddab06b7f70a6e2a025a1e7e60ca5f86f0e3` |
| `/etc/logrotate.d/vpnmanager` | 0644, 429 bytes, SHA-256 `42260253265f8f6e851aa6aea6d11a1fc8944d78c4b39d413275ee0ddf12fcc8` |

The SDK build initially exposed a packaging integrity defect: the SDK's
default `RSTRIP` rewrote static ELF files, changing Xray to SHA-256
`ca580edd...` and 29 992 258 bytes. `RSTRIP:=:` was added and the final APK
above was rebuilt and dumped; Xray again matches the pinned hash and size. The
empty `RSTRIP:=` variant failed with `Error 126`, so the no-op `:` form is
required.

Negative SDK builds all failed closed with clear messages:

- missing `/usr/bin/xray`: `vpnmanager: mandatory engine /usr/bin/xray is missing from the payload; refusing to package without Xray`;
- wrong architecture/hash Xray (amd64): `... does not match the pinned Xray v26.11.9 arm64 binary`;
- missing `/etc/logrotate.d/vpnmanager`: `... /etc/logrotate.d/vpnmanager is missing from the payload`.

The SDK package tree is only the base feed, so the SDK printed that
`logrotate` is not present locally; `apk adbdump` still records the dependency.
Target `apk` installation and `apk add`/dependency resolution were not run.

## 5. Not executed, limitations and owner decisions

- **No router was touched.** No install, upgrade, service restart, failure
  injection, traffic test, Hysteria2 target tunnel, LuCI browser session or
  log-rotation runtime test was executed. All target scenarios remain
  `BLOCKED — owner authorization required` (see report 141).
- **W-15 target log rotation** needs the `logrotate` package available on the
  target and a scheduling decision/approved standard `crond` invocation, plus
  flash/RAM and on-target measurement. No cron/timer was invented; status is
  `BLOCKED — technical prerequisite missing`.
- **M-10** needs the owner decision described in §2; no product behavior was
  changed.
- **SDK `logrotate` feed gap:** the SDK package build records the dependency but
  cannot resolve it from the local base-only feed. A complete OpenWrt feed or
  target package availability is required for a target APK install test.
- The LuCI overview change was syntax/artifact-checked only; no browser or
  screenshot verification was done in this task.
- Existing target evidence from earlier builds (reports 109, 116, 118, 119,
  121, 123, 133, 138, 139) is pre-corrective evidence, not proof of the Task 140
  changes; it is classified separately in report 141.

**Decision:** corrective implementation is ready for owner review and
independent audit (report 142). It is **not** target acceptance; target
verification and the open owner decisions remain before Phase 4 acceptance.
