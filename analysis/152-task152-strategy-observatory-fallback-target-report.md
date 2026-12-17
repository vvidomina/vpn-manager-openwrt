# Task No. 152 — Xray Server Strategies, Observatory Health and Fallback Target Verification Report

**Date:** 17.12.2026. **Branch:** `work`. **Base HEAD:** `eb6deddb83f4b1c42be80f503330b1cc784b2781` (Task 150; its verified parent is `f8918d8ad2166e1df34fac9b8a8db2d3486f95f7`). **Main:** unchanged (`4652df690ad83a3323c0f4e9ad917ddf88a85d6f`). No product code, tests, firewall, routing, DNS, WAN, wireless, DHCP or autostart changes were made.

## 1. Result summary

Task 152 found a product defect in the target `vpnmanager.status` response: the whole `observability` block is absent. The engine builds `engine.ObservatoryView`, but the ubus encoder does not serialize Go structs and silently skips it (`OBS-152-01`, §6). The raw Observatory gRPC service, the running Xray configuration and real traffic worked; product API Observatory diagnostics were not delivered.

| Row | Result | Target-verified evidence | Limitation / blocker |
|---|---|---|---|
| T-01 `random` | **PARTIAL** | Product config used `random` with exactly the two server outbounds; pinned `xray run -test` OK; real traffic reached the reachable server after the dead probe; unavailable outbound was observed `alive=false, delay=99999999`; random cold-start request failed on the unavailable outbound with no DIRECT escape | Product status omitted `observability` (`OBS-152-01`), so API availability/fallback diagnostics could not be checked |
| T-02 `roundRobin` | **PARTIAL** | Product config used `roundRobin`; pinned `xray run -test` OK; 12 independent requests alternated exactly between both server outbounds, matching sorted-tag `index % n`; status exposed no selected server or priority list | Product status omitted `observability` (`OBS-152-01`) |
| T-03 `leastPing` | **PARTIAL** | Product config used `leastPing`; pinned `xray run -test` OK; Observatory reported 216 ms vs 275 ms; all 8 requests used the lower-delay outbound; all-dead test copy fell back to `direct` or `blackhole` as configured | Dynamic loss of the selected remote endpoint was not induced (no safe sanctioned method); product status omitted `observability` (`OBS-152-01`) |
| T-04 `leastLoad` | **PARTIAL** | Product config used `leastLoad` with only `{"type":"leastLoad"}`; pinned `xray run -test` OK; default code used delay as deviation cost and selected 194 ms vs 272 ms; all 8 requests used the lower-delay outbound; UI label is “По доступной оценке Xray” and no load metric is displayed | Product status omitted `observability` (`OBS-152-01`); no real load metric exists to demonstrate |
| T-05 health/fallback | **FAIL** | Raw Observatory showed `no_data` before the first cycle and `ok`/dead records after probes; product status showed `DEGRADED/ENGINE_DOWN` with `process.running=false` after child kill; DIRECT and blackhole traffic behavior matched the running `fallbackTag`; no fail-closed DIRECT leak | Required product state distinctions, fallback claims and engine-down observability field are not delivered (`OBS-152-01`); stale, API-error-while-alive and unreadable-settings target sub-checks were not safely induced; `direct_on_failure=false` product config API is unimplemented |

**C-03/C-04/C-05:** new target evidence is **PARTIAL** only; see `analysis/141`. **Phase 4 exit gate is not met.** T-06 remains **PASS** from Task 150; Task 152 did not retest T-06. Independent audit: `analysis/153`.

## 2. Sources and authority

- Mandatory Skill `openwrt-development-workflow` was read and followed.
- Read: `AGENTS.md`, `analysis/00-README.md`, Phase 4 of `ROADMAP.md`, `analysis/141`, `analysis/18`, `analysis/20`, `analysis/23` W-03, `analysis/12`, `analysis/22`, `analysis/14`, `analysis/76` §13, and Task 150/151.
- Exact pinned upstream source: Xray `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`, at `~/work/task78-work/source/Xray-core` with `.task78-source` (`task=78`, `tag=v26.11.9`).
- Xray runtime source behavior checked: `app/router/strategy_random.go`, `app/router/balancing.go` (`RoundRobinStrategy`), `app/router/strategy_leastping.go`, `app/router/strategy_leastload.go`, `app/router/config.go`, `app/observatory/observer.go`, `app/observatory/command/command.go`, `app/proxyman/outbound/outbound.go` (`Select` sorts tags at line 184). Product behavior checked in `internal/engine/engine.go`, `internal/xray/observatory.go`, `internal/xray/compiler.go`, `internal/ubus/values.go`, `internal/api/features.go`, `luci/htdocs/luci-static/resources/view/vpnmanager/overview.js`.

## 3. Git preflight and Task 150/151 SHA correction

- Repository branch: `work`; HEAD and `origin/work`: `eb6deddb83f4b1c42be80f503330b1cc784b2781`; local and `origin/main`: `4652df690ad83a3323c0f4e9ad917ddf88a85d6f`; `main` is an ancestor of `work`; no divergence or ambiguous state.
- Only protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` were present; they were not touched.
- Task 150 was explicitly accepted by the owner before Task 152.
- Git parent verification: `git rev-parse eb6deddb83f4b1c42be80f503330b1cc784b2781^` = `f8918d8ad2166e1df34fac9b8a8db2d3486f95f7`.
- Corrected the erroneous base-commit SHA (one wrong character in the final segment of the header hash) in `analysis/150` and `analysis/151` headers only. The repository now contains no occurrence of the old erroneous SHA. No commit history was rewritten and Task 150 was not retested.

## 4. Target environment, baseline and server fixtures

- Target: Xiaomi AX3000T, OpenWrt 25.12.6 `r33311-981c978eff`, `mediatek/filogic`, `aarch64_cortex-a53`.
- Installed Test Build manifest `/etc/vpnmanager-test/manifest.json`: `build_id=20261217T042831Z-19da809`, `build_sha256=91869242c67cd8619c88bf022c9a7905466f4f8d9ecd5f1357d2d550ccdabb6b`, status `installed`.
- Hashes match the manifest and Task 150 baseline:
  - `/usr/bin/xray`: `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` (30,015,648 B).
  - `/usr/sbin/vpnmand`: `228ab1a04d1b4ae747f30240c48d48dd34de7b3507c661a57d99676b4e6e44a4`.
  - `/usr/libexec/vpnmanager/vpmtestctl`: `e44930bc430de9c423dbf76ecda8b2b90e4caca69cc219ffd741c4f434b63ae8`.
  - `/www/luci-static/resources/view/vpnmanager/overview.js`: `29234aee294160d7067f7c9fcabf5796b61b6f818729397d81d39ee6cc0cccff`.
- Xray: `26.11.9 (Xray, Penetrates Everything.) Custom (go1.27.4 linux/arm64)`.
- Pre-test process state: `vpnmand` PID 8766, no `xray`, no `vpmtestctl`; no VPN Manager autostart entry; `/tmp/vpmtools` preserved.
- Persistent hashes before testing: `subscriptions.json` `442840767dd49b8b22cd5215923f298948d0b77a1cad8b62b59a9263f937cbd5`; `settings.json` `6abd5d247144cba8f404ec4e14c9a82d523326948b8a016535f896e217780e6f`; `profiles.json` `89139879c5e75d3662b6daf8b0e345db5856e0a4ac998d59aa39b8efa47bdb60`; `servers.json` `9ca89fb61acd56e35daeeef069c9f14c856b039bf1d6a7225eeaa42fb6382a0a`; `xray/config.json` `c4592689ffa908c06f6d1126210d4fc43208a926435246e2a702e548d46af1b8`; `assignments.json` absent.
- OpenWrt config hashes: `network` `bbe52b60...`, `firewall` `552ad5f7...`, `wireless` `74437a31...`, `dhcp` `024d98b7...`, `uhttpd` `139afe79...`; crontab `8dfa29bc...` (two lines: logrotate and autoupdate); nft only `inet fw4`, 157 lines; standard `ip rule` and `pppoe-wan` route; WAN `178.66.70.101`, direct trace `ip=178.66.70.101 loc=RU colo=ARN`; DNS via `127.0.0.1` worked; RAM used 74,256 kB of 239,024 kB; `/tmp` 2.1M/116.7M; overlay 23.6M/57.6M.
- Product baseline: state `DISABLED_BY_USER`, `reason=intent=disabled`, config `Saved`; selection `leastPing`/`auto`/`not_applied`; subscription `sub_6ab25742` with three servers; profiles only `prf_restricted` and `prf_default`; assignments empty.
- Server fixtures used (verified through `vpnmanager.servers get`):
  - `srv_3f780010a56f`: VLESS, transport `tcp`, security `reality`, endpoint `vvidomina.pasmaksot.lt:443`, SNI `vidomina.pasmaksot.lt`, credentials present.
  - `srv_9d03e7828e6d`: Hysteria2, transport `hysteria`, security `tls`, endpoint `vidomina.pasmaksot.lt:443`, SNI `vidomina.pasmaksot.lt`, ALPN `h3`, credentials present.
  - Both imported records were valid and reachable. They exit through the same observed VPN IP `45.136.116.241` (`LT`, `VNO`), so egress trace alone does not distinguish the two outbounds; Xray access-log tags provide outbound attribution.

## 5. Test architecture and isolation

- Product API created temporary profile `prf_033b00af57d8bfd6` (“Task152 test strategies cloudflare.com”, `suffix:cloudflare.com`, `global_proxy:false`, `route_order:["direct","proxy"]`) and assigned only `srv_3f780010a56f` and `srv_9d03e7828e6d`. All four strategies were set through `vpnmanager.servers set_strategy`; enable/disable used `vpnmanager enable` / `vpnmanager disable` with this profile. No product compiler changes.
- Product-generated configs (secrets not reproduced; config hashes only): `random` `b29e5102e3583bc1c13d9a9573443b1c25a2b1e5b87e0f975160aa9b415c8969`; `roundRobin` `07d948779ff77ef04d288016a3c9be2709ef1cf65f7ed1a7361de11cde6d33dd`; `leastPing` `673100abd82a371f3b82532f04ab949c60e68ff03ecf57eb1b9220cffd9fb969`; `leastLoad` `a4c81e439ddfbf8597352649a5e30b9c80696efa90a111858f1d2524641b047d`.
- Each product-generated config had `inbounds: []`, loopback API `127.0.0.1:18085` with only `ObservatoryService`, `observatory.probeURL=http://cp.cloudflare.com/generate_204`, `probeInterval=300s`, `enableConcurrency=true`, `subjectSelector:["srv-"]`, two server outbounds (`srv-srv-3f780010a56f`, `srv-srv-9d03e7828e6d`), `direct` (`freedom`), `blackhole`, balancer `selector:["srv-"]`, strategy as selected, `fallbackTag:"direct"`, and matched `domain:cloudflare.com` -> balancer `vpn` plus DIRECT catch-all. Neither DIRECT nor blackhole enters the selector.
- Harness test copies were disposable files under `/tmp/vpm152`, mode `0600`, validated with pinned `/usr/bin/xray run -test` (all `Configuration OK`, exit 0), and served through existing `/usr/libexec/vpnmanager/vpmtestctl serve` with ProcessManager. Test-copy differences:
  1. One loopback-only `test-socks` SOCKS inbound, `listen:127.0.0.1`, port `10810`, `udp:false`; no LAN/WAN listener.
  2. T-01 only: Hysteria outbound endpoint overridden to `127.0.0.1:9` (`test-random-unavail.json`, SHA `d3aeb3c66c12f8c7784445dd87bd8bc0e5109687a5a9c534c8dd21e1d8e6eaeb`).
  3. T-05 F only: both server endpoints overridden to `127.0.0.1:9`; fallback held at `direct` (`test-lp-all-dead-direct.json`, SHA `eb3f99d5a6366a64641c44a34b2007d7a63dc6171ca27f01ec3981968742e8e6`) or changed in the test copy to `blackhole` (`test-lp-all-dead-blackhole.json`, SHA `049f5f2fb4a572e540d5962b58f61bce59015132c051ff2d67af8329d433181c`). No product API exists to set `direct_on_failure=false` (`vpnmanager.config` methods return `VM_ERR_UNSUPPORTED`); the product compiler path is covered by host test `TestDirectOnFailureFalseUsesBlackhole`.
- Other test copies: `test-roundRobin.json` `f2fa3e760baa6c7ef11fa12af4e347cd0b369ce196600f94f8399d00cf901a2a`; `test-leastPing.json` `3e92c1841a6ac41ca0b70b738d99da124433f438be4c528859cd581861c530da`; `test-leastLoad.json` `73dd16897454daec5c07e5628c9cbc3f37c358e17914fb7fa67822057d5be895`; `test-random-all-dead-direct.json` `36684ac6880b6c6ecafe713335b64257cbae1cf65d35a3dc035def160436c712` (validated but not run).
- Raw Observatory evidence used a static linux/arm64 build of project `tools/xray/testdata/obs-client` (SHA `0cdd6df52acd58aa2d1e8796b5bdf60fdd66cc7a391c5e15ad1fc7e3c33ed653`, temporary `/tmp/vpm152/obs-client`, removed with temp dir). It calls the native loopback gRPC service and printed `state`, `error_code`, `count`, `Tag`, `Alive`, `DelayMS`, `LastError`, `LastSeen`, `LastTry`.
- Each harness run verified `vpmtestctl` PID, Xray PID, Xray parent `PPid`, cmdline under `/tmp/vpm152/runtime-*`, ProcessManager lock fd, and `netstat -lntp` showing only `127.0.0.1:10810` and `127.0.0.1:18085` owned by Xray. No firewall, nftables, route, `ip rule`, WAN, wireless, DHCP or DNS changes were made.

## 6. Product defect OBS-152-01 — missing `observability` in `vpnmanager.status`

**Severity: Major. Unresolved; no product code fix authorized in Task 152.**

Target evidence:

- While product-owned Xray was running and raw Observatory returned `state:"ok", count:2` (for example 17.12.2026 06:19:35 UTC, `random`), `ubus call vpnmanager status` returned `ready`, `state`, `reason`, `config`, `process{running,pid}`, `api_version` and `selection`, but **no `observability` key**. `grep -c observability` on the response was `0` for every strategy, after disable, before kill and after engine-down.
- Raw `obs-client` through loopback returned the expected states, fields and observations (§7).
- Installed binary hash matches manifest (`228ab1a0...`); repository source at the installed Test Build commit contains the defect path:
  - `internal/api/features.go:118`: `res["observability"] = s.runtime.Observe(ctx)` stores a Go struct `engine.ObservatoryView` (`internal/engine/engine.go:399`).
  - `internal/ubus/values.go:57-95`: `tableFromMap` / `addValue` supports only `nil`, string, bool, int, int32, int64, float64, `[]string`, `[]any` and `map[string]any`; any other Go type, including the struct, is **silently skipped**. Nested `[]Observation` and `*Fallback` structs would also need conversion.
- Impact: LuCI (`overview.js:215` reads `status.observability`) and API clients never receive `state`, `error_code`, `cold_start`, `engine_down`, `servers[]`, `fallback`, `fresh`, or `selected`. T-05 required diagnostics are absent; T-01–T-04 observability criteria cannot be target-verified. Selection and process fields still work; raw Xray/fallback behavior still works.
- Smallest required correction: in `statusResult`, convert `ObservatoryView`, each `Observation`, and `Fallback` to explicit `map[string]any`/`[]any` values (or add struct/typed-slice handling to `addValue`), add an ubus-dispatcher regression test that asserts the serialized `observability` object, and rerun the affected target checks. No schema, architecture or threshold change is needed.
- **Stop condition:** affected acceptance rows were stopped for PASS. Owner authorization for separate product code changes is required before T-01–T-05 can be accepted.

## 7. Per-scenario evidence

### 7.1 T-01 — `random`

- Product API run: `set_strategy random`; enable op-8 completed 06:19:32 UTC; Xray PID 11306; status `selection.strategy=random`, `applied.servers=2`, `application_state=applied`; status omitted `observability`. Raw Observatory 06:19:35 UTC: `state=ok, count=2`, `srv-srv-3f780010a56f` alive 464 ms, `srv-srv-9d03e7828e6d` alive 494 ms, `last_try=1797488373` for both. Product disabled after capture.
- Test copy `test-random-unavail.json` (Hysteria endpoint overridden to `127.0.0.1:9`): validation `Configuration OK`.
- Harness run A (06:23): harness 11631, Xray 11641, parent 11631; only loopback 10810/18085 owned by Xray. At 06:23:21 raw Observatory returned `state=ok, count=1` (only VLESS alive 207 ms; Hysteria probe had not completed the 5 s timeout). The first request at 06:23:21 was routed by `random` to `srv-srv-9d03e7828e6d` and failed (`curl: (35) Recv failure: Connection reset by peer`); access log recorded `[test-socks -> srv-srv-9d03e7828e6d]`, **not** `direct`. Then 7 requests succeeded through VLESS (`45.136.116.241`, `LT`, `VNO`) with access tag `srv-srv-3f780010a56f`.
- Harness run B (06:24): harness 11711, Xray 11721. Early raw Observatory 06:24:10: `state=ok, count=1`, VLESS alive 231 ms. Early request selected VLESS by chance and returned VPN egress. After 7 s, raw Observatory at 06:24:18: `count=2`; VLESS alive 231 ms `last_try=1797488650`; Hysteria `Alive=false, DelayMS=99999999, LastError` contains `context deadline exceeded (Client.Timeout exceeded while awaiting headers)`, `LastSeen=0, LastTry=1797488654`. Eight fresh HTTPS requests at 06:24:18–20 all returned VPN egress and all access-log lines were `[test-socks -> srv-srv-3f780010a56f]`.
- Pinned source check: `RandomStrategy.PickOutbound` filters observed `Alive=false` candidates, treats missing candidates as alive, and picks `candidates[dice.Roll(count)]`; an empty set returns `""` to fallback. This matches the observed cold-start behavior. A small sample is not proof of distribution and no distribution claim is made.
- **Result: PARTIAL.** Strategy, selector, validation, real traffic, dead-status honesty and no-DIRECT-escape were target-verified; product diagnostics were not delivered (`OBS-152-01`).

### 7.2 T-02 — `roundRobin`

- Product API run: enable op-11 completed 06:22:23 UTC; Xray PID 11489; status `selection.strategy=roundRobin`, applied servers 2; omitted `observability`. Raw Observatory 06:22:26 UTC: `state=ok, count=2`, VLESS 217 ms, Hysteria 272 ms, same `last_try=1797488543`. Test copy `test-roundRobin.json` validation `Configuration OK`.
- Harness: 11812 / Xray 11822, parent 11812; loopback listeners only; lock fd present. Raw Observatory 06:24:54 UTC: `state=ok, count=2`, VLESS 212 ms, Hysteria 264 ms, same `last_try=1797488686`.
- 12 independent `curl --http1.1 --socks5-hostname` requests at 06:24:54–57 each returned HTTP trace egress `45.136.116.241` (`VNO`, `LT`), rc 0. Access-log outbound tags were exactly:
  `3f780010a56f`, `9d03e7828e6d`, `3f780010a56f`, `9d03e7828e6d`, `3f780010a56f`, `9d03e7828e6d`, `3f780010a56f`, `9d03e7828e6d`, `3f780010a56f`, `9d03e7828e6d`, `3f780010a56f`, `9d03e7828e6d`.
- Pinned source check: `RoundRobinStrategy.PickOutbound` filters observed dead and missing-alive candidates, then uses `tags[s.index%n]` with increment modulo `n` under mutex; `Manager.Select` returns sorted tags (`3f78...` before `9d03...`). The observed alternation matches that implementation for new connections. `GetPrincipleTarget` returns the tag list, and product status did not expose a persistent selected server or priority list.
- **Result: PARTIAL.** Distribution, config and truthful absence of a priority list were target-verified; product Observatory diagnostics were not delivered (`OBS-152-01`).

### 7.3 T-03 — `leastPing`

- Product API run: enable op-14 completed 06:22:40 UTC; Xray PID 11537; status `selection.strategy=leastPing`; omitted `observability`. Raw Observatory 06:22:43 UTC: `state=ok, count=2`, VLESS 205 ms, Hysteria 289 ms, same `last_try=1797488561`. Test copy `test-leastPing.json` validation `Configuration OK`.
- Harness: 11944 / Xray 11954, parent 11944; loopback listeners only; lock fd present. Raw Observatory 06:25:59 UTC: `state=ok, count=2`, VLESS 216 ms, Hysteria 275 ms, both `last_try=1797488751`.
- Eight fresh requests at 06:25:59–06:26:01 all returned VPN egress `45.136.116.241` and all access-log tags were `[test-socks -> srv-srv-3f780010a56f]`.
- Pinned source check: `LeastPingStrategy.PickOutbound` scans statuses and selects an alive candidate in the selector with the strict minimum `Delay`; ties keep the first status; it does not check freshness. Xray `probe` timeout is 5 s and failure delay is `99999999`.
- Selected-server loss: no safe approved method existed to stop the remote selected server dynamically or alter firewall/routing/network policy. This was **not** claimed as verified. The all-dead test copy (§7.5 F) confirmed dead statuses (`Alive=false`, `99999999`) and fallback `direct`/`blackhole` from the running `fallbackTag`, but it did not simulate loss of a previously selected endpoint. Smallest missing prerequisite: an owner-authorized isolated endpoint fixture or remote server stop that does not change router firewall/routing/DNS, together with a working product diagnostics API.
- **Result: PARTIAL.** Latency-consistent selection was target-verified; dynamic selected-server loss remains a recorded blocker; product diagnostics were not delivered (`OBS-152-01`).

### 7.4 T-04 — `leastLoad`

- Product/pinned source check: compiler emits only `{"type":"leastLoad"}` — no `expected`, `baselines`, `maxRTT`, `tolerance`, `costs` or custom manager. With defaults, `Expected=0` becomes 1, `Baselines` is empty, `HealthPing` is nil, `RTTDeviationCost` is the probe `Delay` in milliseconds, filters are disabled (`MaxRTT=0`, `Tolerance=0`), and `leastloadSort` orders by cost, average, fail count, all count, then tag; `PickOutbound` calls `dice.Roll(1)` after selecting the top expected node. There is no CPU, bandwidth, socket-count or server-load input and no `burstObservatory`.
- Product API run: enable op-17 completed 06:22:47 UTC; Xray PID 11583; status `selection.strategy=leastLoad`; omitted `observability`. Raw Observatory 06:22:49 UTC: `state=ok, count=2`, VLESS 210 ms, Hysteria 268 ms, same `last_try=1797488567`. Test copy `test-leastLoad.json` validation `Configuration OK`.
- Harness: 12035 / Xray 12045, parent 12035; loopback listeners only; lock fd present. Raw Observatory 06:26:20 UTC: `state=ok, count=2`, VLESS 194 ms, Hysteria 272 ms, same `last_try=1797488772`.
- Eight fresh requests at 06:26:20–22 all returned VPN egress `45.136.116.241`; access-log tags were all `[test-socks -> srv-srv-3f780010a56f]`, consistent with the lower delay as default deviation cost.
- Target UI text check: installed `/www/luci-static/resources/view/vpnmanager/overview.js:286` labels `leastLoad` as “По доступной оценке Xray”; no load percentage, CPU, bandwidth or stability metric appears in the view or API. The label does not promise a load measurement. (The normative caveat in `analysis/18` is not repeated verbatim in the view; no unsupported claim was found.)
- **Result: PARTIAL.** Strategy parameters, algorithm, real selection and honest label were target-verified; product observability/fallback diagnostics were not delivered (`OBS-152-01`), and no meaningful real load metric exists to demonstrate.

### 7.5 T-05 — health, freshness, API error, engine-down and fallback boundaries

**A. Cold start.** In harness runs with both endpoints overridden to `127.0.0.1:9`, raw Observatory before the first probe completion returned `state=no_data, count=0` at 06:27:00 UTC (direct-fallback test) and 06:27:10 UTC (blackhole test). T-01 early runs returned `count=1` while one probe was still pending, not a fabricated record for that candidate. Host tests `TestObserveRandomAndRoundRobinNoObservationsAreColdStartWithoutFallback` and `TestObserveLeastPingAndLeastLoadColdStartFallsBack` passed. Product API cold-start output could not be observed because `observability` is absent (`OBS-152-01`). **PARTIAL/blocked by product defect.**

**B. Fresh observations.** Raw Observatory after a probe cycle returned `state=ok, count=2` with `Alive`, `DelayMS`, `LastSeen`, `LastTry` for both server tags in every strategy and fallback run (§7.1–§7.4, §7.5 F). Product API returned `selection` applied/servers/strategy but omitted the Observatory block. **PARTIAL/blocked by product defect.**

**C. Stale observations.** Current source defines `FreshnessTTL = 312 * time.Second` (`300s + 2×5s + 2s`) in `internal/xray/observatory.go:42-44`; `Fresh` compares `last_try_time` (Unix seconds or milliseconds) to `now`. Host regression tests passed: `TestFreshnessTTL`, `TestFreshnessTTLIs312Seconds`, and `TestObserveStaleObservationsDoNotClaimFallback` (313 s age -> `state=stale`, no fallback claim). A live 300 s probe cycle keeps observations fresh within 312 s; target product stale state could not be measured through the product API (also omitted by `OBS-152-01`). **PARTIAL — host-verified only for stale boundary; target product stale not verified.**

**D. Observatory API error.** Source `classifyError` maps gRPC `Unimplemented` -> `unimplemented`, `DeadlineExceeded`/`Canceled` -> `deadline_exceeded`, other errors -> `api_error`; `Engine.Observe` checks process first, so a stopped process is `engine_down`, not `api_error`. Raw `obs-client` against a stopped Xray returned `state=error, error_code=api_error, count=0` with `observatory: api_error`. No safe target method was used to induce an error while product-owned Xray remained alive, and product `observability.error_code` is absent (`OBS-152-01`). No dedicated host regression test for API-error mapping was found; evidence is source inspection plus raw client. **PARTIAL — target API-error while alive not verified.**

**E. Engine down.** Product enable leastLoad op-19 completed 06:27:37 UTC; Xray PID 12278, parent `vpnmand` PID 8766; raw Observatory 06:27:40 UTC `state=ok, count=2` (214 ms / 273 ms). `kill -TERM 12278` stopped only the owned child; `vpnmand` stayed PID 8766. Product status at 06:27:42 UTC: `state=DEGRADED`, `reason=DEGRADED/ENGINE_DOWN: xray exited unexpectedly (pid 12278, exit code 0)`, `process{running:false,pid:0}`, `selection.application_state=not_applied`, no `observability` key (so `engine_down=true` field not delivered). Recovery used explicit disable op-20 and enable op-21 (Xray PID 12325); raw Observatory 06:27:47 UTC `state=ok, count=2` (222 ms / 267 ms); status `STARTING`, `process.running=true`, applied servers 2; final disable op-22 left only `vpnmand`. **Product process state PASS; observability `engine_down` field BLOCKED by `OBS-152-01`.**

**F. DIRECT versus blackhole.**

- `direct_on_failure=true` product config (running `fallbackTag:direct`) and test copy with both endpoints overridden to `127.0.0.1:9`: validation OK. Harness 12166 / Xray 12176. Early raw Observatory 06:27:00 UTC: `state=no_data, count=0`; request at 06:27:00 returned direct WAN egress `ip=178.66.70.101 loc=RU colo=ARN` (rc 0), access `[test-socks -> direct]`. After 7 s raw Observatory 06:27:07 UTC: both statuses `Alive=false, DelayMS=99999999`, errors `context deadline exceeded`/`io: read/write on closed pipe`, `LastTry=1797488821`/`1797488824`; request at 06:27:07 again returned direct egress and access `[test-socks -> direct]`. No VPN-intended traffic reached a server while all candidates were dead; this is the configured direct fallback.
- Test copy with `fallbackTag:blackhole` (test-only; product API cannot set `direct_on_failure=false`): validation OK. Harness 12214 / Xray 12225. Early raw Observatory 06:27:10 UTC: `state=no_data, count=0`; request at 06:27:10 failed with `curl: (35) SSL - The connection indicated an EOF`, access `[test-socks -> blackhole]`. After 7 s raw Observatory 06:27:17 UTC: both dead (`LastTry=1797488831`/`1797488834`); request at 06:27:17 failed identically; access `[test-socks -> blackhole]`. No `[test-socks -> direct]` line and no DIRECT egress occurred for matched traffic. **Fail-closed behavior is target-verified with the test-only fallbackTag; product-generated `direct_on_failure=false` config and product fallback diagnostics are not target-verified (`vpnmanager.config` unimplemented, `OBS-152-01`).** Host test `TestDirectOnFailureFalseUsesBlackhole` passed.

**G. Unreadable settings.** Target fault injection would require changing permissions/removing real persistent settings, which the task prohibits; not performed. Host test `TestObserveSettingsReadFailureSuppressesFallbackClaim` passed (cold start still reported, `fallback == nil` when settings cannot be read). Product API cannot expose this branch because `observability` is omitted (`OBS-152-01`). **PARTIAL — host-verified only; target not tested.**

**T-05 overall: FAIL.** Required state distinctions and derived DIRECT/blackhole claims are not exposed by the installed product API due `OBS-152-01`; several fault states were not safely induced. No unplanned DIRECT egress occurred in the fail-closed test.

## 8. Cross-scenario checks, resources and logs

- Every generated and test config passed pinned `/usr/bin/xray run -test` (`Configuration OK`) and had only the two intended server outbounds matched by selector `["srv-"]`; no DIRECT/blackhole/technical outbound entered the selector.
- No unsupported Observatory fields were added; `observatory` remained the approved fields (`subjectSelector`, `probeURL`, `probeInterval:300s`, `enableConcurrency:true`).
- No performance benchmark or CPU/RAM acceptance threshold was introduced. End-of-test memory was 81,556 kB used of 239,024 kB (baseline 74,256 kB), `/tmp` 12,304 kB used, overlay 24,200 kB used; no pressure or instability was observed.
- Runtime logs were retained and classified as expected test output: `/var/log/vpnmanager/vpnmanager.log` 135 lines / 18,509 bytes; `/var/log/vpnmanager/xray/access.log` 65 lines / 8,016 bytes (added 49 Task 152 access decisions, including direct/blackhole/strategy checks); `/var/log/vpnmanager/xray/error.log` 21 lines / 1,344 bytes (added start warnings for product/harness Xray starts). No secrets appear in these logs.

## 9. Restoration verification

- Stopped all task-owned harness/Xray processes; `ps w` shows only `/usr/sbin/vpnmand` PID 8766.
- Restored all five `/etc/vpnmanager` files from a pre-test backup; `sha256sum -c` returned OK for all five baseline hashes:
  - `subscriptions.json` `442840...`; `settings.json` `6abd5d...`; `profiles.json` `891398...`; `servers.json` `9ca89f...`; `xray/config.json` `c45926...`.
- Removed temporary `assignments.json`; `/etc/vpnmanager` again has exactly the five baseline files. Post-restore product API: `DISABLED_BY_USER`, `reason=intent=disabled`, process `running=false`, selection `leastPing`/`auto`/`not_applied`, profiles only Restricted/Default, assignments empty.
- `/etc/config/network`, `firewall`, `wireless`, `dhcp`, `uhttpd` hashes match baseline (`bbe52b60...`, `552ad5f7...`, `74437a31...`, `024d98b7...`, `139afe79...`); crontab hash `8dfa29bc...` with the same two lines; no VPN Manager autostart entry.
- `nft list ruleset` remains only `table inet fw4` with 157 lines; no firewall edits were made. The ruleset hash differs from the pre-test capture because standard fw4 packet/byte counters advanced during test traffic; line count and rules are unchanged. `ip rule` is the standard three-rule set; default route remains `pppoe-wan` via `95.55.24.1`; WAN up at `178.66.70.101`; direct trace `178.66.70.101/RU/ARN`; DNS resolution works.
- Listeners returned to the standard set (dnsmasq, uhttpd, dropbear); no `10810` or `18085`; no harness/Xray orphan.
- Destroyed the temporary ubus session (verified absent from `session list` with exit 0); removed `/tmp/vpm152` including test configs, backup, helper binary and ubus SID; preserved `/tmp/vpmtools`. Local temporary helper files outside the repository were removed. No reboot or package installation occurred.

## 10. Deviations, limitations and stop events

1. **OBS-152-01 (Major product defect):** `vpnmanager.status` omits `observability` (§6). This stops T-05 PASS and blocks full PASS for T-01–T-04. Product code changes are outside Task 152; owner authorization is required.
2. `vpnmanager.config` methods are registered but unimplemented (`VM_ERR_UNSUPPORTED`), so `direct_on_failure=false` product configuration was exercised only by a test copy changing `fallbackTag` and by host compiler test; the product compiler path was not generated target-side.
3. T-03 selected-server dynamic loss was not induced; no sanctioned remote/server or router firewall/routing method was available. The all-dead fallback test and dead-status observation cover the failure boundary but do not replace dynamic loss.
4. T-05 stale target product state, API-error-while-alive and unreadable-settings target branch were not safely induced; host tests cover stale/settings, source inspection covers API mapping, raw Observatory covers `no_data`/`ok`/`api_error` with stopped process.
5. The random harness run selected the unavailable outbound once before its probe timeout completed, producing a curl 35 failure with no DIRECT line; this is the pinned source behavior (“unfound candidate is considered alive”), not a DIRECT leak.
6. No stop event for WAN/DNS, routes, firewall, unexpected DIRECT leak in fail-closed traffic, unstable process, ownership ambiguity or persistent-file change occurred. Runtime logs and nft counters changed as expected from test traffic and are retained/documented.

## 11. Traceability updates

- Created `analysis/152-task152-strategy-observatory-fallback-target-report.md` (this report) and `analysis/153-task152-independent-audit-report.md`.
- Updated `analysis/141` rows T-01–T-05 and C-03–C-05 with target evidence and the product defect; host-only evidence remains distinguishable.
- Updated `ROADMAP.md` Phase 4 status/task-152 evidence (Phase 4 not accepted), `analysis/00-README.md` status/report index, and `analysis/23-test-plan.md` W-03 status only; untested W-03 criteria remain open.
- Corrected the Task 150/151 base SHA to `f8918d8ad2166e1df34fac9b8a8db2d3486f95f7` (documentation-only Minor).

## 12. Acceptance criteria check

| # | Criterion | Conclusion |
|---|---|---|
| 1 | T-01 target-verified with real traffic and honest diagnostics | **PARTIAL** — traffic/config/raw observations verified; product diagnostics missing (`OBS-152-01`) |
| 2 | T-02 target-verified with real distribution evidence | **PARTIAL** — 12/12 alternating requests verified; product diagnostics missing |
| 3 | T-03 target-verified against Observatory latency; loss proven or recorded blocker | **PARTIAL** — latency selection verified; dynamic loss blocker recorded; product diagnostics missing |
| 4 | T-04 target-verified against exact pinned implementation, no invented load metrics | **PARTIAL** — algorithm/config/traffic/label verified; product diagnostics missing |
| 5 | T-05 target-verified for all safely testable states/fallback | **FAIL** — required product state diagnostics absent; several target sub-checks PARTIAL |
| 6 | No unintended DIRECT egress in fail-closed scenarios | **PASS** — blackhole test copy failed closed with no direct access line/egress |
| 7 | Router and persistent config restored | **PASS** — hashes, processes, network, DNS, listeners, temp cleanup verified |
| 8 | Documentation/traceability consistent | **PASS** — updated with honest PARTIAL/FAIL and defect |
| 9 | Task 150/151 base SHA corrected | **PASS** — verified parent and no remaining wrong occurrence |
| 10 | Independent audit no unresolved Critical/Major defects | **NOT MET** — unresolved Major `OBS-152-01` documented; code fix requires separate authorization |
| 11 | Task 152 changes committed and pushed to `origin/work` fast-forward | Documentation-only changes committed/pushed at handover; `main` unchanged |
| 12 | `main` unchanged | **PASS** — `4652df...` before and after |

**Task 152 is not accepted** while `OBS-152-01` remains unresolved and T-05 fails. T-01–T-04 require the observability serialization fix (or an explicit owner scope decision) and a repeat of the affected target diagnostic checks; T-03 dynamic loss and the remaining T-05 fault branches need separate targeted authorization. No product fix was attempted in this task.
