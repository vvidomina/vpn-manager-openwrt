# Task No. 154 — Observability API Fix and Verification Report

**Date:** 18.12.2026 (target evidence 17–18.12.2026 UTC). **Branch:** `work`. **Base HEAD:** `daa4d4113115ad5c8058428d601ba2df4b45ead9`. **Code commit:** `748dee015cf9e158cb2f1cbccc1c237bbe548fba` (parent `daa4d4113115ad5c8058428d601ba2df4b45ead9`, message `Fix observability status serialization and UI diagnostics`). **Main:** unchanged (`4652df690ad83a3323c0f4e9ad917ddf88a85d6f`). The documentation commit that contains this report is reported in the task response.

## 1. Result summary

Task 154 fixes Major product defect `OBS-152-01`: `vpnmanager.status` omitted the entire `observability` block because `internal/api/features.go` placed a Go struct (`engine.ObservatoryView`) into the ubus result and the ubus encoder silently skipped Go structs. The fix converts the view, each observation and the optional fallback explicitly to ubus-supported maps and slices at the API boundary. The response schema, states, fallback semantics, ordering and secret boundaries are preserved; no generic reflection serializer was added.

The ubus-dispatcher/API regression test fails against the old assignment in all seven subtests and passes after the fix. A directly related LuCI defect was also fixed: the dead-probe delay sentinel `99999999` is no longer displayed as a delay. The observability UI states are covered by the host sandbox checks.

On AX3000T the new Test Build `20261217T065958Z-748dee0` was installed and verified with product-owned Xray: initial disabled/engine-down status, fresh `leastPing` observations, manual override pin/clear (C-03), an unavailable server row, cold-start fallback, all-dead direct fallback, all four strategy statuses, and engine-down after disable. Task 152 traffic evidence for the four strategies and DIRECT/blackhole was reused as authorized; T-06 and M-10 were not retested. The router and all persistent files were restored byte-for-byte to the pre-test baseline; final state has only the new `vpnmand` running and no Xray/harness listener.

**Phase 4 closure:** `OBS-152-01` is fixed and no Critical/Major defect remains in the Task 154 diff, but Phase 4 as a whole is **BLOCKED**, not `READY FOR OWNER ACCEPTANCE`, because mandatory criteria outside this fix remain PARTIAL, BLOCKED or NOT TESTED (T-03 dynamic selected-server loss, T-05 stale/API-error-while-alive/unreadable-settings branches and missing product `direct_on_failure=false` path, T-07 live-browser validation on the new build, APK lifecycle, and other corrective target rows). See `analysis/156`.

## 2. Sources and authority

- Mandatory Skill `.freebuff/skills/openwrt-development-workflow/SKILL.md` was read and followed: Windows development, Git transfer only, WSL2 build/test, SDK and pinned Xray contract, router safety and restoration limits.
- Read: `AGENTS.md`, `analysis/00-README.md`, Phase 4 of `ROADMAP.md`, `analysis/141`, `analysis/152`, `analysis/153`, `analysis/12` §4.1, `analysis/18` §7, `analysis/23` W-03, `analysis/17`, `analysis/22`, `analysis/76` §13, `analysis/143`–`analysis/145`.
- Pinned Xray: `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`, SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` (30,015,648 bytes).

## 3. Implementation

### 3.1 Root cause and API fix

- Before the fix, `internal/api/features.go` set `res["observability"] = s.runtime.Observe(ctx)`. The returned value is `engine.ObservatoryView` with nested `[]engine.Observation` and `*engine.Fallback`.
- `internal/ubus/values.go` (`tableFromMap`/`addValue`) accepts only primitive values, `[]string`, `[]any` and `map[string]any`; unsupported Go types are silently skipped. The whole block therefore disappeared from the ubus reply.
- `internal/api/features.go` now converts the view with explicit `observatoryMap` and `observationMap` helpers. The fixed output fields are:
  - top level: `state`, `error_code`, `last_ok_ts`, `observed_at`, `cold_start`, `strategy`, `engine_down`, `servers` (always an array, empty `[]` when there are no rows);
  - `fallback` is omitted when nil; otherwise `{active, mode, source, basis}`;
  - each server row: `server_id`, `outbound_tag`, `alive`, `delay_ms`, `last_seen_ts`, `last_try_ts`, `fresh`, `selected`.
- No fields are added or dropped silently at this boundary; adding a field to the engine view requires an explicit mapping and a boundary test. No generic reflection serializer and no ubus encoder change were made.

### 3.2 Regression tests

- Added `internal/ubus/status_observability_test.go` with `TestStatusObservabilitySerializedAtUbusBoundary`, invoking the real `api.Service` through the ubus dispatcher and parsing the blobmsg reply. Seven subtests cover:
  1. cold start with empty `servers` and direct fallback (`basis=cold_start`);
  2. fresh observations with live and dead rows and omitted fallback;
  3. stale observations with `fresh=false` and no fallback claim;
  4. Observatory API error while the engine is alive (`error_code=deadline_exceeded`, `engine_down=false`);
  5. engine down (`engine_down=true`, no fallback, stopped process);
  6. all-dead `block` fallback (`mode=block`, `source=derived`, `basis=no_alive_outbound`);
  7. nil server slice and zero optional fields (`servers=[]`, no fallback).
- Old-code proof: the previous `res["observability"] = s.runtime.Observe(ctx)` assignment was temporarily restored. `go test ./internal/ubus -run TestStatusObservabilitySerializedAtUbusBoundary -count=1` failed all seven subtests with `status reply has no observability table`. The fix was restored and the test passed. The repository was not left with the old code.

### 3.3 LuCI correction and checks

- `luci/htdocs/luci-static/resources/view/vpnmanager/overview.js`: the dead-probe sentinel is no longer rendered as a delay. The row now shows a delay only for `rec.alive && rec.delay_ms`; otherwise it shows `—`. This is a one-line correction directly related to the API defect; no redesign was made.
- `tools/luci/check-rpc-errors.js`: added observability-state sandbox cases for cold start, fresh/dead rows (including the sentinel-hiding assertion), stale rows with no fallback claim, Observatory API error, engine down, direct fallback and blackhole fallback. The sandbox executes the real view code against RPC stubs; it does not run a browser, uhttpd or rpcd.

## 4. Host verification

All commands were run on the repository at `work` with the fix applied.

| Check | Result |
|---|---|
| `go vet ./...` | PASS |
| `go test ./internal/api ./internal/ubus ./internal/engine ./internal/xray -count=1` | PASS |
| `go test ./internal/engine -run 'TestObserve' -count=1 -v` | PASS — all 11 Observe tests, including manual override, cold start, fallback direct/blackhole, stale and unreadable-settings suppression |
| `go test ./internal/xray -run 'TestFreshnessTTL|TestParseObservationResult|TestDirectOnFailureFalseUsesBlackhole' -count=1 -v` | PASS |
| `node tools/luci/check-*.js tools/luci/test-artifacts.js` | PASS — all LuCI checks, including the new observability-state cases |
| WSL2 `go test ./...` at exact SHA `748dee0` | PASS — all packages |
| `git diff --check` | PASS |

WSL2 environment: Ubuntu 24.04, Go `go1.27.4 linux/amd64`, SDK `~/toolchains/openwrt-25.12.6/openwrt-sdk-25.12.6-mediatek-filogic_gcc-14.3.0_musl.Linux-x86_64`, `CGO_ENABLED=0`; Xray binary SHA-256 verified as `1d2987...` (30,015,648 bytes).

## 5. Build identity and AX3000T installation

- Test Build built from exact source commit `748dee015cf9e158cb2f1cbccc1c237bbe548fba`:
  - `build_id`: `20261217T065958Z-748dee0`
  - `SOURCE_COMMIT=748dee015cf9e158cb2f1cbccc1c237bbe548fba`
  - `BUILT_AT=2026-12-17T07:00:02Z`
  - `build_sha256`: `3dcbfaad1eafed35ad4d14e45ddca8747733be22b67d806f130872bda77285e4`
  - build layout `install-manifest.txt` SHA-256: `daecbd6b5ccb1bf2b9903a678f0b436c680f1f4dc36a75fed31233fa3b3de13c`
- Installed manifest `/etc/vpnmanager-test/manifest.json`: status `installed`, `installed_at=2026-12-17T07:01:39Z`, 15 files. Installed hashes match the manifest:
  - `/usr/sbin/vpnmand`: `580c0fad52032f3c4435036c1650eb32f39461f162866c2db3fa032d32e829ef`
  - `/www/luci-static/resources/view/vpnmanager/overview.js`: `a16b31d8ff265bf6163baf634bcf826a74dd4c51ef9d044d76869f2f06642873`
  - `/usr/libexec/vpnmanager/vpmtestctl`: `e44930bc430de9c423dbf76ecda8b2b90e4caca69cc219ffd741c4f434b63ae8` (unchanged)
  - `/usr/bin/xray`: `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` (unchanged)
- Lifecycle: the previous Test Build `20261217T042831Z-19da809` was removed with `test-remove.sh` (persistent data preserved); the new Test Build was installed with the project Test Build installer. The installer needs `VPNM_TEST_HELPER=<build helper path>` when no old helper is installed; no production APK/opkg install was performed. `/etc/rc.d/*vpnmanager` autostart remains absent. The new `vpnmand` was started manually through `/etc/init.d/vpnmanager start`.

## 6. AX3000T environment and baseline

- Target: Xiaomi AX3000T, OpenWrt 25.12.6 `r33311-981c978eff`, `mediatek/filogic`, `aarch64_cortex-a53`.
- Pre-test installed build: `20261217T042831Z-19da809`, `build_sha256=91869242c67cd8619c88bf022c9a7905466f4f8d9ecd5f1357d2d550ccdabb6b`; `/usr/sbin/vpnmand` `228ab1a0...`; `/www/luci-static/resources/view/vpnmanager/overview.js` `29234aee...`; Xray and `vpmtestctl` as above. Pre-test process: only `vpnmand` PID 8766; no Xray; no autostart.
- Baseline persistent files and hashes:
  - `profiles.json`: `89139879c5e75d3662b6daf8b0e345db5856e0a4ac998d59aa39b8efa47bdb60`
  - `servers.json`: `9ca89fb61acd56e35daeeef069c9f14c856b039bf1d6a7225eeaa42fb6382a0a`
  - `settings.json`: `6abd5d247144cba8f404ec4e14c9a82d523326948b8a016535f896e217780e6f`
  - `subscriptions.json`: `442840767dd49b8b22cd5215923f298948d0b77a1cad8b62b59a9263f937cbd5`
  - `xray/config.json`: `c4592689ffa908c06f6d1126210d4fc43208a926435246e2a702e548d46af1b8`
  - `assignments.json`: absent.
- Baseline `/etc/config` hashes: `network` `bbe52b60...`, `firewall` `552ad5f7...`, `wireless` `74437a31...`, `dhcp` `024d98b7...`, `uhttpd` `139afe79...`. Crontab SHA-256 `8dfa29bc752c7231ce94803f4a653530a8f6ac22c9a26d41d1bf942967265b28` with the baseline two lines (logrotate, then autoupdate). `nft` only `table inet fw4`, 157 lines. `/tmp` used 2,148 kB; `/tmp/vpmtools` present. Baseline logs: application log 135 lines / 18,509 bytes; Xray access log 65 / 8,016; Xray error log 21 / 1,344.

## 7. Target verification results

All product status calls were authenticated with a temporary ubus session (destroyed after testing; never included in this report). Product enable/disable was performed through the product API; Xray was product-owned under `vpnmand`. Temporary product profiles, assignments and one temporary dead VLESS fixture were used only on the router and removed by baseline restoration.

### 7.1 Initial disabled state and engine down

With the new daemon running and no Xray, `vpnmanager.status` returned `state=DISABLED_BY_USER`, `reason=intent=disabled`, `process.running=false`, `selection.strategy=leastPing`, `mode=auto`, `application_state=not_applied`, and:

```json
"observability": {
  "state": "error", "error_code": "", "last_ok_ts": 0,
  "cold_start": false, "strategy": "", "engine_down": true,
  "servers": []
}
```

The `observability` block is now present before any Xray start; `engine_down=true` and empty `servers` are delivered as required.

### 7.2 Product-owned Xray, fresh observations and manual override (C-03)

- Temporary product profile `prf_7824e6c0212df852` (“Task154 observability”, suffix `cloudflare.com`, `global_proxy:false`, `route_order:["direct","proxy"]`) was created through `vpnmanager.profiles save` and assigned to `srv_3f780010a56f` and `srv_9d03e7828e6d` through `vpnmanager.profiles assign`.
- Enable completed; product Xray ran as PID 15726 with parent `vpnmand` PID 15579, command line `/usr/bin/xray run -config /tmp/vpnmanager/.xray-...json`, lock fd `/tmp/run/vpn-manager/xray.lock`, and only loopback listener `127.0.0.1:18085`. Product config SHA-256 `673100abd82a371f3b82532f04ab949c60e68ff03ecf57eb1b9220cffd9fb969` matched the Task 152 leastPing config.
- Fresh status returned `state=ok`, `strategy=leastPing`, `engine_down=false`, `cold_start=false`, `fallback` absent, and both server rows `alive=true`, `fresh=true`, `selected=true` with delays 425 ms and 1129 ms.
- Manual override flow:
  1. `vpnmanager.servers set_override` pinned `srv_3f780010a56f` (op-2). Status reported `selection.mode=manual`, `override_server_id=srv_3f780010a56f`, `pending_reconnect=true`; applied still auto; running observations still had both rows selected.
  2. `vpnmanager disable` (op-3) stopped Xray; status returned `observability.state=error`, `engine_down=true`, `servers=[]`, `process.running=false`, `state=DISABLED_BY_USER`; no test listener remained.
  3. `vpnmanager enable` with the profile (op-4) returned fresh status: two rows, pinned `srv_3f780010a56f` `selected=true`, other `srv_9d03e7828e6d` `selected=false`; both `alive=true`, `fresh=true`; no fallback. `selection.mode=manual`, applied `manual_server_id=srv_3f780010a56f`; generated config SHA-256 `3b92fc0654ccd09e7749598030b5ea1d500ad600308d0e8dbe55ade5e2e63f31` had balancer `selector:["srv-srv-3f780010a56f"]`, strategy `leastPing`, `fallbackTag:direct`.
  4. Clearing the override (`set_override` without `server_id`, op-5) reported `selection.mode=auto`, `pending_reconnect=true`, applied still manual; running observations still had the pinned row selected. Disable (op-6) and enable (op-7) produced fresh auto status with both rows `selected=true`, `mode=auto`, no override, and config SHA-256 back to `673100ab...`; Xray PID 15916, parent `vpnmand` 15579.
- **C-03 target verification: PASS** for selection/override/clear, effective selected rows, unselected observations kept, no false fallback claim, and narrowed selector config.

### 7.3 Unavailable server observation

A temporary product API preview/confirm import created subscription `sub_d9e7baf7` with dead server `srv_2c99efc8bf45` (temporary VLESS outbound to `127.0.0.1:9`; no existing owner data was overwritten). The server was assigned to the temporary profile, then disable/enable was performed through the product API. After the probe cycle, product status returned:

- `observability.state=ok`, `strategy=leastPing`, `engine_down=false`, `cold_start=false`, `fallback` absent;
- two live rows `srv_3f780010a56f` (219 ms) and `srv_9d03e7828e6d` (273 ms), both `alive=true`, `fresh=true`, `selected=true`;
- dead row `srv_2c99efc8bf45`: `alive=false`, `delay_ms=99999999`, `last_seen_ts=0`, `last_try_ts=1797491450`, `fresh=true`, `selected=true`.

Xray PID 16018 had parent `vpnmand` PID 15579. This confirms the product API reports an unavailable outbound honestly and does not mark it healthy.

### 7.4 Cold start and all-dead DIRECT fallback

A dead-only temporary profile `prf_479695569b1b23fe` was assigned only the dead fixture and enabled through the product API. A tight status polling loop captured the cold-start response at the first iterations:

```json
"process": {"running": true, "pid": 16101},
"observability": {
  "state": "no_data", "last_ok_ts": 0, "cold_start": true,
  "strategy": "leastPing", "engine_down": false, "servers": [],
  "fallback": {"mode": "direct", "source": "derived", "basis": "cold_start", "active": true}
}
```

After the probe cycle the status returned `observability.state=ok`, one dead row (`alive=false`, `delay_ms=99999999`, `last_seen_ts=0`, `fresh=true`, `selected=true`) and:

```json
"fallback": {"mode": "direct", "source": "derived", "basis": "no_alive_outbound", "active": true}
```

with `engine_down=false`; Xray PID 16101 had parent `vpnmand` PID 15579. This verifies product-owned Xray cold-start/no-data and all-dead DIRECT fallback diagnostics with `source=derived`.

### 7.5 Product status for all four strategies

After the fix, product status was captured on the target for each strategy with the temporary profile and both live servers (fresh observations after the probe cycle):

| Strategy | `observability.strategy` | `state` | Rows | Selected flags | Fallback | Product Xray |
|---|---|---|---|---|---|---|
| `random` | `random` | `ok` | 2 live/fresh (211 ms, 269 ms) | both `true` | absent | PID 17616, parent `vpnmand` 17430 |
| `roundRobin` | `roundRobin` | `ok` | 2 live/fresh (197 ms, 251 ms) | both `true` | absent | PID 17700, parent `vpnmand` 17430 |
| `leastPing` | `leastPing` | `ok` | 2 live/fresh (425/1129, 200/271, 219/273 ms in runs) | both `true` in auto; pinned row only under override | absent while live; direct on cold start/all-dead fixture §7.4 | PIDs 15726, 15832, 15916, 16018, 16101, parent `vpnmand` 15579 |
| `leastLoad` | `leastLoad` | `ok` | 2 live/fresh (188 ms, 256 ms) | both `true` | absent | PID 17781, parent `vpnmand` 17430 |

`selection.strategy` and applied configuration matched each selected strategy; the status did not invent a per-connection chosen outbound or a server priority list. Task 152 traffic evidence for `random`, `roundRobin`, `leastPing`, `leastLoad`, DIRECT and blackhole was reused as authorized and not rerun.

### 7.6 Engine-down and baseline status after disable/restore

After each disable the product status returned `state=DISABLED_BY_USER`, `process.running=false`, `observability.state=error`, `engine_down=true`, `servers=[]`, with no fallback. The final baseline status on the restored router was identical (`selection.leastPing/auto/not_applied`, `config=Saved`, `ready=true`, `observability.engine_down=true`).

### 7.7 LuCI verification scope

The observability UI logic was verified in the host sandbox through the real view code for cold start, fresh rows, dead rows and sentinel hiding, stale rows, API error, engine down, direct fallback and blackhole fallback. **The live LuCI page was not viewed in a browser on the new build**; no screenshot or browser-rendered claim is made. Task 121's earlier authenticated browser checks applied to an earlier build and do not validate the changed `overview.js` line in this task.

## 8. Defects, limitations and stop events

1. **`OBS-152-01` (Major) — FIXED.** Explicit API-boundary conversion; regression test fails old code and passes fixed code; target status verified.
2. **LuCI dead-probe sentinel (Minor) — FIXED.** `99999999 ms` is hidden; sandbox assertion added. Live-browser visual check remains unperformed.
3. **`direct_on_failure=false` product path — PARTIAL/BLOCKED for Phase 4 closure.** `vpnmanager.config.get` returns `VM_ERR_UNSUPPORTED: vpnmanager.config.get: method is not implemented in this phase`; the product API cannot set `direct_on_failure=false`. Task 152's test copy with `fallbackTag:blackhole` verified fail-closed Xray traffic, and host `TestDirectOnFailureFalseUsesBlackhole` passes, but the product-generated false configuration path is missing/unverified on target. No API or feature was added to test it.
4. **T-03 dynamic selected-server loss — PARTIAL.** Not induced; no safe sanctioned method was available without changing remote/server or router firewall/routing/DNS. The all-dead fixture and cold-start fallback tests verify the failure boundary but do not replace loss of a previously selected endpoint.
5. **Target stale, Observatory API-error-while-alive and unreadable-settings branches — PARTIAL.** Host tests (`TestObserveStaleObservationsDoNotClaimFallback`, freshness TTL, settings-read failure, observe tests) and the new ubus-dispatcher boundary tests cover them; they were not safely induced on the target. `engine_down` was target-verified after disable and baseline; Task 152 verified child-kill `DEGRADED/ENGINE_DOWN` process state before the fix.
6. **Phase status strings.** Product status still reports `state=STARTING` with the phase-1 S2–S6 `not_implemented` reason while observability reports `state=ok`; this is existing Phase 4 semantics, not a Task 154 defect.
7. **Test Build version string.** Installed Test Build manifest version is `0.2.0-lifecycle` while the daemon logs `0.2.0-r3`; binary and UI hashes match the new manifest, so this is an existing version-label inconsistency, not evidence of an old install.
8. No stop event occurred for WAN/DNS, routes, firewall, unexpected DIRECT egress in fail-closed traffic, process ownership ambiguity or persistent-file integrity. Runtime logs and nft counters changed as expected from test traffic; it was not a stop event.

## 9. AX3000T restoration and final state

| Item | Before Task 154 | Final state |
|---|---|---|
| Install | old Test Build `20261217T042831Z-19da809` | new Test Build `20261217T065958Z-748dee0`, manifest `installed`; hashes match; autostart absent |
| `vpnmand` | PID 8766 | PID 17874 (new build); only running product process |
| Xray / harness | none | none; no `vpmtestctl`; no `18085`/`10810` listener |
| `/etc/vpnmanager` | 5 files with baseline hashes | exact baseline five files and hashes; `assignments.json` absent; temp profile/subscription/server removed |
| `/etc/crontabs/root` | `8dfa29bc...` with logrotate then autoupdate lines | same SHA-256 and exact line order |
| `/etc/config` | `network bbe52b60...`, `firewall 552ad5f7...`, `wireless 74437a31...`, `dhcp 024d98b7...`, `uhttpd 139afe79...` | identical |
| `nft` | only `inet fw4`, 157 lines | only `inet fw4`, 157 lines; counters advanced by test traffic, rules unchanged |
| Ubust sessions | baseline system session | only the system unauthenticated session remains; temporary sessions destroyed |
| `/tmp` | 2,148 kB used; `/tmp/vpmtools` present | 2,152 kB used; `/tmp/vpmtools` present; `/tmp/vpm154*` and `/tmp/vpm154b` removed |
| Logs | app 135/18,509; access 65/8,016; error 21/1,344 | app 242/32,980; access 65/8,016; error 29/1,856 (expected test output; retained) |
| Memory | used 75,536 kB of 239,024 kB | used 80,104 kB (expected runtime/test activity; no pressure) |

During the first cleanup, the backup archive extracted its relative `vpnmanager/...` paths into `/vpnmanager`; this was detected before finalization, the tree was moved back to `/etc/vpnmanager`, and all five baseline hashes and modes were verified. The stray `/vpnmanager` directory was removed. No owner data was lost. No reboot, package installation, firewall/network/DNS/WAN/wireless/DHCP/autostart change occurred. The new Test Build remains installed; old Test Build payload was removed.

## 10. Closure classification pointer

- **Task 154 fix:** PASS (`OBS-152-01` fixed; old-code regression fails; host/WSL/LuCI sandbox checks pass; target verification and restoration complete).
- **C-03:** PASS (manual override target-verified).
- **C-04:** PARTIAL (cold start/no_data, ok, dead unavailable, engine_down target-verified; stale and API-error-while-alive target branches not induced; host/boundary tests pass).
- **C-05:** PARTIAL (product cold-start direct and all-dead direct fallback target-verified; blackhole fail-closed test copy and host compiler/boundary tests pass; product `direct_on_failure=false` path missing; unreadable-settings target branch not induced).
- **T-01, T-02, T-04:** PASS using Task 152 traffic/config evidence plus Task 154 product status for each strategy and product dead-row diagnostics.
- **T-03, T-05:** PARTIAL as detailed in §8.
- **Final Phase 4 recommendation:** **BLOCKED** — see `analysis/156` for the complete mandatory-criteria classification; this does not reopen the fixed `OBS-152-01`.

## 11. Traceability updates

- Created this report, `analysis/155-task154-independent-audit-report.md`, and `analysis/156-phase4-closure-report.md`.
- Updated `analysis/141` rows C-03–C-05 and T-01–T-05; `analysis/23` W-03 status; `analysis/17` Task 154 traceability; `ROADMAP.md` Phase 4 status; `analysis/00-README.md` status and report index.
- Preserved protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch`; no new branch, no merge to `main`, no deletion of `work`, normal fast-forward push to `origin/work` only.

## 12. Acceptance criteria check

| # | Criterion | Conclusion |
|---|---|---|
| 1 | `OBS-152-01` fixed with explicit conversion, no silent drop, schema/states/secrets preserved | **PASS** |
| 2 | Regression tests at ubus-dispatcher/API boundary fail on old implementation and pass after fix | **PASS** |
| 3 | LuCI cold start/no data/fresh/stale/API error/engine down/server rows/fallback verified; related defect fixed | **PASS for host sandbox logic**; live browser view **NOT TESTED** |
| 4 | Host, WSL2 and build checks pass at exact commit | **PASS** |
| 5 | AX3000T product-owned Xray diagnostics verified; Task 152 traffic reused; T-06/M-10 not retested | **PASS** |
| 6 | C-03 manual override target-verified | **PASS** |
| 7 | T-03 dynamic loss safely handled or recorded as limitation | **Recorded limitation; T-03 PARTIAL** |
| 8 | `direct_on_failure=false` product path classified honestly | **PARTIAL/BLOCKED — missing product config API path** |
| 9 | Router/persistent config restored byte-for-byte; temp state removed; safety records complete | **PASS** |
| 10 | Reports and traceability updated | **PASS at handover** |
| 11 | Phase 4 final recommendation exact and defensible | **BLOCKED** (`analysis/156`) |
| 12 | `main` unchanged; no merge/branch deletion; protected untracked files preserved | **PASS** |
