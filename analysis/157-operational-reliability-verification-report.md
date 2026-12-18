# Task No. 157 — Operational Reliability Verification Report

**Date:** 18.12.2026. **Branch:** `work`. **Base HEAD:** `886f7b19241b6c5f53b4f8a3970511f7ad06fe27`. **Main:** unchanged (`4652df690ad83a3323c0f4e9ad917ddf88a85d6f`). **Installed Test Build:** `20261217T065958Z-748dee0` (`build_sha256` `3dcbfaad…`; `vpnmand` `580c0fad…`, Xray `1d2987a9…`, `overview.js` `a16b31d8…`). **Code changes:** host tests only (`internal/engine/observe_test.go`, `internal/xray/observatory_test.go`); no production code, API, settings or architecture change.

## 1. Result summary

Task 157 exercised the Phase 4 engine slice on AX3000T with product-owned Xray and a disposable WSL2 fixture (two pinned Xray `v26.11.9` VLESS+REALITY servers on `192.168.1.132:20001` and `:20002`, plus a temporary HTTP subscription feed). No firewall, nftables, route, `ip rule`, WAN, DNS, DHCP, Wi-Fi or autostart change was made; no reboot or package install occurred.

| Area | Result | Evidence |
|---|---|---|
| Profile validation | **PASS** | Valid save `prf_ba9ea368a2da2c80` rev 1; 7 invalid saves rejected with unchanged `profiles.json`; Restricted edit/remove and Default remove `VM_ERR_FORBIDDEN`; missing server/profile assignment `VM_ERR_NOT_FOUND`; no Xray started |
| Subscription/override reconciliation | **PASS** | Reorder accepted 2, order B,A, server IDs regenerated, override preserved and rebound; only-B update reset override to auto; failed download (timeout) and empty feed (`no usable servers`) preserved servers/settings/profiles/override; restore completed and rebound override; stale assignments removed by design (REQ-025), profile preserved; final auto mode with both servers assigned |
| Dynamic server loss/recovery | **PASS** | Product `leastPing`, PID 19674 unchanged; A stopped → fresh dead `alive:false, delay_ms:99999999`, B fresh alive, state `ok`, no fallback; A restarted → fresh alive, both selected, no fallback |
| Manual override failure/recovery | **PASS** | Override A applied (`mode:manual`, selector narrowed to A, B `selected:false`); A stopped → fresh dead A, `fallback:{active:true,mode:direct,source:derived,basis:no_alive_outbound}`, state `ok`, PID 21247 unchanged; A restarted → fresh alive, fallback cleared |
| Unexpected child exit | **PASS** | `kill -9` product Xray PID 21247; `vpnmand` PID 17874 alive; `DEGRADED/ENGINE_DOWN` exit code 137; `process.running=false`; `observability.engine_down=true`, `state=error`, `servers=[]`; no restart after 10 s; disable/enable recovered new PID 22855, parent 17874, auto applied, fresh both alive |
| Harness traffic attribution | **PASS** | Disposable loopback SOCKS copies (`127.0.0.1:10810`, `127.0.0.1:18085`, `probeInterval:10s`) under `vpmtestctl serve`; pinned `xray run -test` OK; loss traffic used B, recovery traffic used A, manual failure used DIRECT, blackhole failed closed (curl 56, HTTP 000, tag `blackhole`, no DIRECT/B line) |
| Live LuCI browser | **PASS** | Authenticated headless Chrome HTTP 200 on overview for healthy, loss, manual-failure and engine-down states; expected Russian status/fallback text; dead sentinel `99999999` hidden; no product page exceptions or failed requests |
| `direct_on_failure` path | **PARTIAL / missing product workflow** | Model/compiler/invariants G5 and host test pass; generated `direct_on_failure=false` config validated `Configuration OK` by pinned Xray; `vpnmanager.config.get/set` returns `VM_ERR_UNSUPPORTED`; product cannot set `false`; harness blackhole copy verified fail-closed |
| Host fault-state tests | **PASS** | Added `TestObserveObservatoryErrorWhileProcessAliveIsNotEngineDown` (`api_error`, `deadline_exceeded`, `unimplemented`) and `TestClassifyErrorCodes`; `go test ./internal/engine ./internal/xray` passes; existing stale/unreadable-settings/blackhole tests pass |
| W-03 measurements | **PARTIAL** | Xray RSS 30.7–31.8 MB, 8 threads; vpnmand RSS ~18.5 MB, 10 threads; CPU ~0.39 s over 268 s (one probe cycle); loadavg 0.07–0.11; observed cycle ~300 s; other W-03 criteria remain open |
| Restoration | **PASS** | Five `/etc/vpnmanager` hashes match baseline byte-for-byte; assignments absent; `/etc/config` and crontab hashes unchanged; nft only `inet fw4` 157 lines; `vpnmand` PID 17874; no Xray/vpmtestctl/test listeners; temp objects/sessions/files removed; `/tmp/vpmtools` preserved |

**Phase 4 remains not accepted and not merged into `main`.** The missing product `direct_on_failure=false` workflow and the target stale/API-error/unreadable-settings branches remain non-PASS; W-03 remains PARTIAL. See `analysis/158`.

## 2. Sources and environment

- Mandatory Skill `.freebuff/skills/openwrt-development-workflow/SKILL.md` was followed: Windows development, Git transfer only, WSL2 build/test, pinned Xray `v26.11.9` commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`.
- Target: AX3000T, OpenWrt 25.12.6 `r33311-981c978eff`; baseline `vpnmand` PID 17874; no Xray; baseline settings `leastPing/auto/disabled/direct_on_failure=true/autoupdate 6h`; baseline subscription `sub_6ab25742`; baseline servers `srv_3f780010a56f`, `srv_3bbe03581b37`, `srv_9d03e7828e6d`; profiles only Restricted/Default; assignments absent.
- Baseline persistent hashes: `profiles.json` `89139879…`, `servers.json` `9ca89fb6…`, `settings.json` `6abd5d24…`, `subscriptions.json` `44284076…`, `xray/config.json` `c4592689…`.
- Fixture: WSL2 pinned Xray amd64 servers A (`:20001`) and B (`:20002`), temporary HTTP feed `192.168.1.132:18081`; temporary product subscription `sub_41ea59d4` and profile `prf_ba9ea368a2da2c80`; final server IDs `srv_dca543c3deb1` (A) and `srv_cc002b7ceb09` (B). Credentials and SID are not recorded.

## 3. Profile and subscription reconciliation

- Profile validation: valid save and retrieval; rejected missing name, wrong type, invalid `route_order`, invalid rule type, port on non-port rule, missing port on port rule (`VM_ERR_VALIDATION`), wrong-typed `expected_revision` (`VM_ERR_INVALID_ARGUMENT`); persistent hash unchanged after each rejection; Restricted edit/remove and Default remove refused; missing server/profile assignment refused; no Xray process started.
- Subscription updates: reorder accepted 2 with order B,A and new server IDs; manual override preserved and rebound to the new A ID; only-B update reset override to auto; stale assignments removed (REQ-025: no global matching/transfer except override preservation), profile preserved.
- Failure preservation: stopped feed produced `VM_ERR_TIMEOUT: subscriptions.fetch: download timed out` (subscription state `failed`, `last_error=download failed`); empty feed produced `VM_ERR_VALIDATION: subscriptions.update: no usable servers in the subscription`; both preserved servers, settings, profiles and manual override. Restore update completed, rebound the override, removed stale assignments and preserved the profile; both new servers were reassigned and override cleared to auto.
- Initial script assertions that expected assignments to survive ID regeneration and that a still-running feed would fail were test errors; corrected runs (`reconcile3`, `reconcile4`) passed 13/13.

## 4. Dynamic engine reliability

- Enable with profile `prf_ba9ea368a2da2c80`: cold start `no_data`, `cold_start:true`, derived direct fallback; then fresh `ok` for both servers (delays 1049/2109 ms), PID 19674, parent `vpnmand`.
- Automatic loss: A stopped; next probe marked A `alive:false, delay_ms:99999999, fresh:true, selected:true`, B `alive:true, fresh:true, selected:true`; state `ok`, no fallback, PID unchanged.
- Automatic recovery: A restarted; next probe marked A `alive:true, fresh:true`; B stayed alive; state `ok`, no fallback, PID unchanged.
- Manual override: saved override reported `pending_reconnect`; disable/enable applied `mode:manual`, selector `["srv-srv-dca543c3deb1"]`, A selected, B unselected but still observed; no fallback.
- Manual failure: A stopped; next probe marked A fresh dead, B unselected alive; state `ok`, `fallback:{active:true,mode:direct,source:derived,basis:no_alive_outbound}`, PID 21247 unchanged. A restarted; next probe marked A fresh alive, fallback cleared, PID unchanged.
- Clear override reported `mode:auto`, `pending_reconnect:true` while the child still used the manual configuration.
- Engine checks: 24/24 PASS.

## 5. Unexpected child exit and recovery

- `kill -9` product Xray PID 21247 (parent `vpnmand` 17874). `vpnmand` stayed alive; status became `DEGRADED` with reason `DEGRADED/ENGINE_DOWN: xray exited unexpectedly (pid 21247, exit code 137)`, `process.running=false`, `observability.state=error`, `engine_down=true`, `servers=[]`.
- No Xray process appeared after 10 s. Disable/enable recovered new PID 22855, parent 17874, `selection.mode=auto`, `application_state=applied`, fresh alive observations for both servers, no fallback; auto config hash `99049f1d…`.
- One child-kill assertion had a wrong expected tag spelling (underscore vs hyphen in `srv-srv-…`); the actual product config selector `["srv-srv-dca543c3deb1"]` was correct and the corrected check passed in the harness run. This was a test assertion typo, not a product defect.

## 6. Harness traffic copies

- Product configs were copied to `/tmp/vpm157/harness` and modified only in disposable test copies: one loopback SOCKS inbound `127.0.0.1:10810`, harness access/error logs, `probeInterval:10s` for accelerated cycles; manual copy kept the narrowed selector; blackhole copy changed `fallbackTag` to `blackhole`. All three copies passed pinned `/usr/bin/xray run -test` (`Configuration OK`).
- Each copy ran under `/usr/libexec/vpnmanager/vpmtestctl serve` with only `127.0.0.1:10810` and `127.0.0.1:18085` listeners; product Xray was stopped.
- Auto copy: A stopped → Observatory A dead/B alive; SOCKS request HTTP 204; access log tag `srv-srv-cc002b7ceb09` (B), no DIRECT. A restarted → Observatory A and B alive; SOCKS request HTTP 204; access log tag `srv-srv-dca543c3deb1` (A), no DIRECT.
- Manual copy: A stopped → Observatory A dead; SOCKS request HTTP 204; access log tag `direct`, no B tag.
- Blackhole copy: A stopped → Observatory A dead; SOCKS request failed (curl 56, HTTP 000); access log tag `blackhole`, no DIRECT and no B tag.
- Harness checks: 23/23 PASS. Initial harness failures were test-driver defects (wrong tag spelling, wrong JSON field name, missing A stop between cases, BusyBox fractional `sleep`, orphan cleanup); corrected rerun passed.

## 7. Live LuCI browser

- Authenticated headless Chrome loaded `/cgi-bin/luci/admin/services/vpnmanager/overview` with HTTP 200 in four states: healthy, automatic loss, manual failure, engine-down.
- Healthy: `данные получены`, two server rows, `доступен`, `актуально`, `выбран селектором`, no fallback warning, no `99999999`.
- Loss: one dead row (`недоступен`, `—`), one live row, no fallback warning, no `99999999`.
- Manual failure: direct fallback warning (`Выбранные серверы недоступны` and `DIRECT, direct_on_failure`), dead row with `—`, no `99999999`.
- Engine-down: `процесс Xray не запущен`, process row `остановлен`, no product page exceptions or failed requests.
- The synthetic root session lacks UCI ACL, so LuCI core `uci/get` produced a permission error in the browser console; this is a test-session artifact, not a VPN Manager page error, and no product exception occurred.

## 8. `direct_on_failure` path and host tests

- Model: `config.Config.DirectOnFail` defaults to `true`; `vpnmanager.config.get/set` returns `VM_ERR_UNSUPPORTED: method is not implemented in this phase`, so the product API cannot set `direct_on_failure=false`.
- Compiler: `DirectOnFailure=false` emits `fallbackTag:"blackhole"`; invariants G2–G6 enforce catch-all, selector membership, fallback target and no technical outbound in selector; `TestDirectOnFailureFalseUsesBlackhole` passes.
- A temporary generated config with `DirectOnFailure=false` (no geo rules, valid VLESS test outbound) passed pinned Xray `run -test` (`Configuration OK`) and contained `fallbackTag:"blackhole"` and `tag:"blackhole"`.
- Harness blackhole copy verified fail-closed traffic (no DIRECT line/egress); Task 152 blackhole evidence is reused as authorized.
- Added host tests: `TestObserveObservatoryErrorWhileProcessAliveIsNotEngineDown` covers `api_error`, `deadline_exceeded` and `unimplemented` with process alive (`engine_down=false`, no cold start/fallback); `TestClassifyErrorCodes` covers gRPC code classification. `go test ./internal/engine ./internal/xray` passes.
- Target stale >312 s, API-error-while-alive, deadline-exceeded-while-alive and unreadable-settings branches were not safely induced; host/boundary tests cover them and target parts remain PARTIAL.

## 9. W-03 measurements

- Probe configuration: `probeInterval:300s`, `enableConcurrency:true`, two selected outbounds; observed cycles ~300 s (12:15:02→12:20:04→12:25:04; manual failure matched after 304.8 s; manual recovery after 289.2 s).
- Xray PID 21247: RSS 30,676 kB at 12:26:04 and 31,832 kB at 12:30:32; 8 threads; CPU ticks utime 11→36, stime 7→21 over 268 s (~0.39 s total, ~0.15% of one core); loadavg 0.07–0.11; available memory ~87–89 MB.
- `vpnmand` PID 17874: RSS ~18.5 MB, 10 threads.
- W-03 remains **PARTIAL**: empty/non-matching `subjectSelector`, sequential mode, large-subscription concurrency, first/subsequent cycle boundary, open-connection behavior at `fallbackTag`, unreadable-settings and product `direct_on_failure=false` boundaries remain unverified. No CPU/RAM/cycle acceptance threshold is introduced.

## 10. Restoration and safety

- Temporary subscription and profile removed through the product API; baseline subscription `sub_6ab25742`, built-in profiles and three baseline servers restored.
- Five `/etc/vpnmanager` files restored from `/tmp/vpm157/backup`; hashes match baseline (`profiles.json` `89139879…`, `servers.json` `9ca89fb6…`, `settings.json` `6abd5d24…`, `subscriptions.json` `44284076…`, `xray/config.json` `c4592689…`); `assignments.json` absent; `backup`/`last-good` empty; `xray` contains only `config.json`.
- `/etc/config/network`, `firewall`, `wireless`, `dhcp`, `uhttpd` hashes unchanged; crontab hash `8dfa29bc…` unchanged; nft only `table inet fw4` with 157 lines; standard listeners only; `vpnmand` PID 17874 running; no Xray/vpmtestctl; no test listeners.
- Temporary ubus sessions destroyed; router `/tmp/vpm157` removed; WSL `/tmp/vpm157-fixture` removed; fixture processes stopped; `/tmp/vpmtools` preserved. No reboot, package install/removal or system network change occurred.

## 11. Defects, limitations and stop events

1. **Missing product `direct_on_failure=false` workflow (blocker for full path):** `vpnmanager.config` is unimplemented; no production API was added. Compiler/invariants/host test and pinned-Xray validation pass; harness blackhole copy fails closed. Product-generated false path remains unverified on target.
2. **Target fault branches not induced:** stale >312 s, API-error-while-alive, deadline-exceeded-while-alive and unreadable settings were not safely induced on target; host tests cover them. C-04/C-05/T-05 remain PARTIAL.
3. **W-03 remains PARTIAL:** measurements recorded, but several W-03 criteria remain open; no acceptance threshold invented.
4. **Test-driver assertion errors:** initial profile/subscription, child-kill and harness scripts had test-side expectation/field/cleanup errors; corrected checks passed. No product defect was found.
5. **LuCI synthetic-session UCI error:** `uci/get` permission error in browser console is a test-session artifact; no product page exception.
6. No stop event for WAN/DNS, routes, firewall, unexpected DIRECT leak in fail-closed traffic, unstable process, ownership ambiguity or persistent-file change.

## 12. Traceability updates

- Created this report and `analysis/158-task157-independent-audit-report.md`.
- Updated affected rows in `analysis/141` (C-03–C-05, T-03, T-05), `analysis/23` W-03 status, `ROADMAP.md` Phase 4 status and `analysis/00-README.md` status/report index.
- Protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` preserved; no new branch, no merge to `main`, no deletion of `work`; normal fast-forward push to `origin/work` only.

## 13. Acceptance criteria check

| # | Criterion | Conclusion |
|---|---|---|
| 1 | Profile validation and subscription/override reconciliation verified on target | **PASS** |
| 2 | Dynamic server loss/recovery and manual override failure/recovery verified with product-owned Xray | **PASS** |
| 3 | Unexpected child exit leaves `vpnmand` alive, reports engine-down, no auto-restart, recovers via disable/enable | **PASS** |
| 4 | Harness traffic copies verify loss/recovery attribution, DIRECT fallback and blackhole fail-closed | **PASS** |
| 5 | Live authenticated LuCI overview verified for healthy, loss, manual-failure and engine-down states | **PASS** |
| 6 | Full `direct_on_failure` path verified | **PARTIAL** — product config API missing; compiler/invariants/pinned-Xray/harness evidence present |
| 7 | Observatory fault states verified | **PARTIAL** — target stale/API-error/unreadable not induced; host tests pass |
| 8 | W-03 measurements recorded | **PARTIAL** — CPU/RSS/cycle measured; other W-03 criteria open |
| 9 | Router and persistent files restored byte-for-byte; temp state removed | **PASS** |
| 10 | Reports and affected documentation updated | **PASS at handover** |
| 11 | Phase 4 acceptance claimed | **NO** — remains BLOCKED/not accepted; `main` unchanged |
