# Task No. 153 — Task 152 Independent Audit Report

**Date:** 17.12.2026. **Branch:** `work`. **Audited task:** Task 152, Xray server strategies, Observatory health and fallback target verification on AX3000T. **Base HEAD:** `eb6deddb83f4b1c42be80f503330b1cc784b2781` (verified parent `f8918d8ad2166e1df34fac9b8a8db2d3486f95f7`). **Main:** unchanged (`4652df690ad83a3323c0f4e9ad917ddf88a85d6f`). No product code changes were in scope.

## 1. Audit scope and method

Independent review of the Task 152 repository diff, target evidence and conclusions:

- **Git and scope:** branch `work`, HEAD/origin state before the docs commit, protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch`, no code/test/build/package changes, `main` unchanged, normal fast-forward push only.
- **Task 150/151 SHA correction:** compared `git rev-parse eb6deddb83f4b1c42be80f503330b1cc784b2781^` against both corrected headers and searched the repository for the old wrong SHA.
- **Pinned source:** checked repository source at installed Test Build `20261217T042831Z-19da809` (manifest hashes match installed binaries) and pinned Xray `v26.11.9` commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9` for `random`, `roundRobin`, `leastPing`, `leastLoad`, Observatory probing/status/freshness, and product `statusResult`/ubus serialization.
- **Target evidence:** reviewed per-run configuration metadata, sanitized config excerpts, `xray run -test` results, product status/outputs, raw Observatory results, harness ownership/listener checks, access-log snippets, HTTPS trace egress, failure traces, and final restoration outputs recorded in `analysis/152`.
- **Honesty check:** looked specifically for claims that exceed the data (distribution guarantees, selected outbound reported by Xray, load metrics, egress attribution, stale/API-error/unreadable-settings target claims, and restoration).
- **Limitations of this audit:** the target router was not touched again; the audit evaluates the recorded target evidence and repository state. Where the audit could not independently prove a target branch, it is marked PARTIAL/BLOCKED rather than accepted as PASS.

## 2. Findings

### A-152-M1 — Major, unresolved: `vpnmanager.status` drops `observability` (`OBS-152-01`)

**Evidence verified:**

- Installed `/usr/sbin/vpnmand` hash `228ab1a04d1b4ae747f30240c48d48dd34de7b3507c661a57d99676b4e6e44a4` matches `/etc/vpnmanager-test/manifest.json` (`20261217T042831Z-19da809`, `build_sha256=91869242...`).
- Target `ubus call vpnmanager status` responses for all four strategies and engine-down/disabled states contain `state`, `reason`, `config`, `process` and `selection` but no `observability` key; `grep -c observability` was 0. Raw `obs-client` through loopback returned `state=ok, count=2` or `no_data`/`api_error` as recorded.
- Source at the installed commit: `internal/api/features.go:118` stores `s.runtime.Observe(ctx)` (Go struct `engine.ObservatoryView`); `internal/ubus/values.go:57-95` (`tableFromMap`/`addValue`) has cases only for primitive values, `[]string`, `[]any` and `map[string]any`; unsupported Go types are silently skipped. The `ObservatoryView` struct and its nested `[]Observation`/`*Fallback` structs are therefore omitted.
- Impact: LuCI Overview (`overview.js:215`) and API clients cannot see any Observatory state, `cold_start`, `engine_down`, freshness flag, fallback claim or `servers[]` row. T-05 required diagnostics are absent; T-01–T-04 diagnostics cannot be target-verified. This is not a cosmetic issue: it defeats the Task 140 M-02 diagnostic contract on the installed target.

**Smallest required correction:** convert `ObservatoryView` (and nested observations/fallback) to explicit `map[string]any`/`[]any` in `statusResult`, or add typed struct/slice support to `addValue`; add an ubus dispatcher regression test that asserts the serialized `observability` object; rebuild/reinstall under separate authorization and rerun affected target checks. **No code change is authorized by Task 152; the finding remains open.**

**Disposition:** Mandatory in-scope fix impossible under Task 152's documentation-only authorization. Acceptance rows affected: T-05 FAIL, T-01–T-04 PARTIAL (diagnostics not delivered). This finding blocks Task 152 acceptance.

### A-152-O1 — Informational, accepted limitation: test-only fallback and endpoint overrides

T-01 used a disposable test copy overriding the Hysteria endpoint to `127.0.0.1:9`; T-05 F overrode both endpoints and, for the fail-closed case, changed `fallbackTag` to `blackhole` because no product API exists to set `direct_on_failure=false` (`vpnmanager.config` methods return `VM_ERR_UNSUPPORTED`). The production compiler was not changed; the `direct_on_failure=false` compiler behavior is host-tested (`TestDirectOnFailureFalseUsesBlackhole`). The evidence supports actual Xray runtime behavior on the test copy, not product-generated `direct_on_failure=false` configuration. **Accepted limitation; product config API gap and target compiler path remain unverified.**

### A-152-O2 — Informational, accepted limitation: T-03 dynamic selected-server loss not induced

The target report records 8/8 lower-delay selections for `leastPing` against raw Observatory delays and records the all-dead fallback test copy. It does not claim dynamic loss of the previously selected endpoint was verified; no sanctioned remote endpoint or router firewall/routing change was available. The blocker and smallest next step are documented. **Accepted limitation; T-03 remains PARTIAL.**

### A-152-O3 — Informational, accepted limitation: untested T-05 fault branches

- Stale target state was not measured through the product API; host tests `TestFreshnessTTL*` and `TestObserveStaleObservationsDoNotClaimFallback` passed, and `FreshnessTTL=312s` was verified in source.
- API error while Xray is alive was not induced; source `classifyError` and raw `api_error` against stopped Xray were reviewed, but no dedicated host regression test was found and the product API omits `observability`.
- Unreadable settings were not induced on the target (would alter real persistent permissions); host `TestObserveSettingsReadFailureSuppressesFallbackClaim` passed.
The report marks each branch PARTIAL/BLOCKED rather than claiming PASS. **Accepted limitation.**

### A-152-O4 — Informational, accepted nuance: egress trace does not distinguish outbounds

Both imported server outbounds exited through the same observed VPN IP `45.136.116.241` (`LT`, `VNO`). The HTTPS trace therefore proves VPN egress versus direct WAN egress (`178.66.70.101`, `RU`), while outbound attribution depends on Xray access-log tags plus the generated config and finite test conditions. The report explicitly states this; no claim of per-server unique egress is made. **Accepted; evidence is adequate for outbound-tag attribution.**

### A-152-O5 — Informational, accepted: runtime logs and nft counters changed

Task 152 appended expected test decisions/warnings to the three runtime logs and advanced standard fw4 packet/byte counters. Persistent `/etc/vpnmanager` and `/etc/config` hashes were restored byte-for-byte, the nft ruleset remains `inet fw4` with 157 lines, no rules were changed, and the logs were retained and classified. No secrets appear in the logged lines or the report. **Accepted.**

## 3. Verification of audit checks

| Audit item | Independent conclusion |
|---|---|
| Task 150/151 SHA correction | **PASS** — parent of `eb6ded...` is `f8918d8ad2166e1df34fac9b8a8db2d3486f95f7`; both headers corrected; old wrong SHA absent from repository |
| Pinned Xray behavior accurately described | **PASS** — `random` missing-alive/filter-dead and random roll; `roundRobin` sorted-tag modulo; `leastPing` strict minimum delay; `leastLoad` single-delay default with `Expected=0→1`, no baselines, no load metric; Observatory 5 s timeout/failure `99999999` and `GetOutboundStatus` fields match source |
| Configuration-to-runtime consistency | **PASS for strategy/traffic scope** — product configs and test copies had `strategy` matching selected setting, selector `["srv-"]` over exactly the two server outbounds, no DIRECT/blackhole in selector, `fallbackTag` as stated, pinned `run -test` OK; test-copy differences documented |
| Real traffic and outbound attribution | **PASS for recorded tests** — 7/8+ requests per strategy, access tags match expected strategy behavior; one early random request selected the unavailable outbound and failed without DIRECT; 12-request roundRobin alternation exact; T-03/T-04 lower-delay outbound used; egress trace same VPN IP noted |
| Honest diagnostics / product defect | **FAIL (OBS-152-01)** — product `observability` block absent despite raw data; T-05 FAIL and T-01–T-04 PARTIAL correctly reported; no unsupported load or stability claim |
| Freshness and state transitions | **PARTIAL** — raw `no_data`/`ok`/dead fields and host 312 s/stale/settings tests verified; product API states unobservable; target stale and API-error-alive not induced |
| DIRECT/blackhole fail-closed boundary | **PASS for actual Xray behavior** — direct test copy took DIRECT egress; blackhole test copy failed closed with no direct line/egress; product `direct_on_failure=false` generated config and diagnostics unverified |
| Secret masking and report hygiene | **PASS** — report uses server IDs, endpoint host, config hashes and masked descriptions only; no UUID, key, auth token, SID or full secret config reproduced |
| Router restoration and ownership | **PASS as recorded** — five `/etc/vpnmanager` hashes restored byte-for-byte; `assignments.json` absent; `/etc/config` and crontab hashes match; only `vpnmand` PID 8766 remains; standard listeners; temp ubus session destroyed; `/tmp/vpm152` removed; `/tmp/vpmtools` preserved; no reboot |
| Matrix, Roadmap, README and test-plan status | **PASS after task edits** — T-01–T-04 PARTIAL and T-05 FAIL; C-03–C-05 remain PARTIAL/not overclaimed; W-03 status updated without closing untested criteria; Phase 4 not marked accepted |
| Scope and regression | **PASS** — diff is documentation-only plus the required Task 150/151 SHA lines; no product code, dependency, firewall, route, DNS, WAN, wireless, DHCP, autostart or package change |
| Commit/push and `main` | **PASS at handover** — docs committed to `work` and pushed normally to `origin/work`; `main` remains `4652df690ad83a3323c0f4e9ad917ddf88a85d6f` |

## 4. Audit decision

**Task 152 is NOT ACCEPTED.** The strategy and fallback experiments produced useful target evidence, and router restoration is complete, but unresolved Major finding `OBS-152-01` removes the entire product Observatory diagnostics block on the installed target. Consequently T-05 is **FAIL**, T-01–T-04 are **PARTIAL**, and C-03–C-05 are **PARTIAL**. The Phase 4 exit gate is not met.

A separate owner-authorized implementation task is required to fix the ubus serialization of `ObservabilityView` and add regression coverage. After that fix, T-01–T-05 diagnostics and the remaining fault branches (dynamic selected-server loss, stale target state, API error while alive, unreadable settings, and product-generated `direct_on_failure=false`) require the smallest targeted rerun documented in `analysis/152`. `main` remains unchanged.
