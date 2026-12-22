# Task 188 — Phase 6 Routing Architecture Exact-Version Corrections and Closure Report

**Date:** 22.12.2026
**Type:** documentation/architecture correction, exact-version source verification, traceability reconciliation, independent-audit preparation. **Implementation NOT authorized.**
**Base:** `work` at Task 187 commit `b7f865e0e4d976d7a5740c8aa061d2b67f2cee42`; protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` preserved; `main` untouched.
**Pinned engine:** XTLS/Xray-core `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`, source verified from Go module cache `github.com/xtls/xray-core@v1.260327.1-0.20261109052709-676eaf66f8f0`. No online docs were used as proof of pinned behavior.
**Final status:** `READY WITH EXPLICIT OWNER BLOCKER` — independent audit of the actual Task 188 diff is still pending. No implementation, target access or acceptance is implied.

## 1. Owner decisions applied

| Decision | Content applied | Normative result |
|---|---|---|
| D-01 → **D-46** | Automatic selection is native Xray Balancer/strategy over native Observatory; single failed observation can make an outbound unavailable to a strategy that consults Observatory; `random`/`roundRobin` select per connection and do not promise one persistent active server; no custom controller/health manager/timer/probe/thresholds; no auto-return promise beyond native strategy. | D-29/D-31/D-36 superseded in part; REQ-133/196/205/206/217/218/220/221/222/226/227/229 reconciled where affected; scenarios 257–261, 277, 290–291 rewritten; architecture §16.2/16.9, component contract §10, API, models, priority model and state machines updated. |
| D-02 → **D-47** | Only `GetBalancerInfo`/`OverrideBalancerTarget`; literal `127.0.0.1:<port>`; full local-process exposure accepted; runtime override not persistent; empty target is source-verified de-facto clear; manual preference separate from automatic. Automatic manual backup/return and guaranteed no-unavailable-override cannot be delivered by two RPCs alone (`GetBalancerInfo` exposes no liveness/timestamps) and D-46 forbids a controller by default. | **Open owner blocker P6-02/D-47** with Option A (sticky manual override set/cleared explicitly, documented bypass limitation) or Option B (explicitly approved manual-only cleanup/backup/return controller reading raw `ObservatoryService.GetOutboundStatus` with native single-observation `Alive`, no new probe/timer/superseded thresholds). D-30/D-35/D-45 manual lifecycle superseded in part; no controller implemented or claimed. |
| D-03 → **D-48** | LuCI Routing tab offers installation of standard RoscomVPN datasets after explicit confirmation; only Xray native updater may download/update; no `wget`, seed, helper, daemon or conversion without owner approval. Verified: Xray cannot download missing initial assets. | **Open owner blocker P6-03/D-48**: `app/geodata.New` rejects missing/non-regular files via `filesystem.ResolveAsset` → `os.Stat`; routing geodata matchers also fail at startup when referenced files/codes are missing; cron has no immediate run/catch-up. Options for owner: manual operator placement; package-shipped seed; separately approved one-time bootstrap downloader. REQ-231 and scenario 292 added; no workaround exists. |
| D-04 → **D-49** | Keep native updater; source-verified size/timeout/temp/free-space/concurrency/failure/LKG/partial-reload/restart/missed-schedule/status facts documented; no file-size-equals-RAM claim; AX3000T target tests remain NOT TESTED. | Native updater limitations documented in `analysis/10` §16.11, `analysis/11`, `analysis/20`, `analysis/21`, `analysis/22`, `analysis/52`; scenarios 284–286/292 keep target behavior NOT TESTED; no replacement or workaround. |
| D-05 → **D-50** | Retain all three `domainStrategy` values (`AsIs`/`IPIfNonMatch`/`IpOnDemand`); Phase 6 compiler emits only `routing.domainStrategy`; top-level Xray `dns` section reserved as Phase 7 DNS Manager ownership/extension point merged during generation; no `dns` section in Phase 6 → Xray default `localdns` system resolver; lookup errors fall back; invalid DNS section fails `xray run -test`/startup, not masked. DNS Manager is sole Phase 7 DNS policy/runtime owner; Policy Manager remains sole owner of nftables/fwmark/ip rule/route; DNS Manager uses Policy Manager interface; no Phase 7 implementation claim. | REQ-232 and scenario 280 updated; architecture §16.8, component contract §5, data models, priority model updated; D-39/D-45 refined in part. |
| MIN-01 → **D-51** | Observatory cycle wording: with `enableConcurrency: true`, cycle starts all probes, waits for all results, then sleeps configured `probeInterval`; `last_try_time`/`last_seen_time` are completion timestamps; no fixed start-to-start five-minute guarantee. | Normative wording uses consecutive successful Observatory cycles at the configured probe interval (300 s); exact five-minute timestamp guarantee removed from active wording. |
| MIN-02 → **D-52** | Normalized model rejects duplicate condition groups of the same condition type in one rule (chosen simplest deterministic mapping to one Xray RuleObject); one group per condition type per rule; AND across types, OR within values remains. | Model validation, REQ-220/221, scenarios 278/279, AGENTS/ROADMAP updated; no nested AND/OR/NOT/expression engine added. |

## 2. Changed files (all documentation/report only)

- `analysis/14-stage2-decisions.md` — D-46…D-52 added in §1.14; supersession notes for D-29/D-30/D-31/D-35/D-36/D-39/D-45; other decisions unchanged.
- `analysis/10-stage2-architecture.md` — §16.2/16.3/16.8/16.9/16.10/16.11 rewritten (native selection, manual boundary, duplicate groups, all three `domainStrategy` + DNS contract, bootstrap and updater source facts).
- `analysis/11-stage2-component-contracts.md` — Xray Manager responsibilities, geodata lifecycle/DNS contract, §10 selection contract.
- `analysis/12-stage2-ubus-api.md` — §3.3 mode text, §4.1 observability/selection claims.
- `analysis/13-stage2-data-models.md` — settings line, §4.5 conditions/`domain_strategy`, §5.2 runtime state.
- `analysis/17-requirements-matrix.md` — REQ-133/168/196/205/206/217/218/220/221/222/226/227/229 amended; REQ-231/REQ-232 added; summary revision 7 (139 active IDs, 56 superseded, 2 deferred); all existing IDs preserved.
- `analysis/18-priority-model.md` — §7.4 rewritten, observability bullet, §7.2 table rows 22–24, §8 note, §9 item 6, §10 item 7; §7.2 limitations partially updated.
- `analysis/20-state-machines.md` — §4 table/source/§4.4/cold start, §3 fallback row, §5.1 bootstrap, §7.2 diagnostic wording, §11 items.
- `analysis/21-conflicts-risks-open-questions.md` — Task 188 note, open rows P6-02/P6-03, risk rows, §12.2, §13.6 paragraph, §13.7 rewritten; historical C3-15/§7 kept as history.
- `analysis/22-scope-v1.md` — server selection, geodata, manual preference, updater resources, §5 exclusions #6/#25, §6 item 5.
- `analysis/23-test-plan.md` — scenarios 257–261, 274–292 rows reconciled; scenario 292 added; static-check item 5 includes `ObservatoryService` and `RoutingService`; target rows remain NOT TESTED.
- `analysis/52-runtime-integration-plan.md` — selection/geodata responsibility rows, observability boundary, controller wording, source-verification row, component responsibilities.
- `ROADMAP.md` — Phase 6 server-selection, geodata, routing-model bullets; Phase 6/Phase 7 dependencies; exit gate (P6-02/P6-03 explicit blockers; scenarios 233–292; report 194).
- `AGENTS.md` — traffic/server-selection, RoscomVPN/geodata, routing-model operating bullets only (no full spec copied).
- `analysis/00-README.md` — Task 188 status note added; historical Task 187 note unchanged.
- `analysis/194-phase6-routing-architecture-exact-version-closure-report.md` — this report.

No Go/JS/shell/build/package/runtime/config/firewall/network/DNS files changed. No custom downloader/updater/controller/timer/dependency added. Protected untracked files untouched.

## 3. Superseded decisions, requirements and preserved IDs

- Decisions: D-29/D-30/D-31/D-35/D-36/D-39/D-45 marked superseded/refined in part; D-34/D-37/D-38/D-40–D-44 otherwise unchanged; D-32 remains Phase 6→7 contract baseline extended by D-50. No decision ID deleted or reused.
- Requirements: existing IDs preserved (no deletion or renumbering). Amended rows record supersession explicitly; REQ-231 (geo data bootstrap/installation UX, scenario 292) and REQ-232 (Phase 6→7 Xray DNS contract, scenario 280) are genuinely new. Matrix summary revision 7.
- Scenarios: IDs 233–291 preserved; scenario 292 added. Superseded expected outcomes rewritten in place with explicit “superseded/open owner decision” notes. Historical U2 scenarios 40–68 and old reports 191–193 are not rewritten.

## 4. Exact-version source-verification matrix (v26.11.9, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`)

Evidence classes: **S** source-confirmed (pinned source read); **D** documented/approved decision; **H** host-tested (not performed for Phase 6 runtime here); **T** target-tested (none); **A** accepted risk; **B** unresolved blocker.

| # | Claim / requirement | Exact source path and symbol | Observed behavior in v26.11.9 | Product requirement / limitation | Class | Further target test |
|---|---|---|---|---|---|---|
| 1 | Observatory cycle and `Alive` updates (MIN-01, D-46/D-51) | `app/observatory/observer.go` — `Observer.background`, `probe`, `updateStatusForResult` | Default probe interval 10 s when unset (product sets 300 s); HTTP client + TLS handshake timeout fixed 5 s; any non-error HTTP response = alive; failure sets `Alive=false`, `Delay=99999999`; concurrent cycle waits for all results then sleeps `probeInterval`; `LastTryTime` set at result completion; `GetObservation` reads `o.status` without `statusLock` (unsynchronized read); removed outbounds pruned each cycle; no timestamp/freshness guarantee. `burstObservatory` is a separate feature, not used. | Single failed observation can make outbound unavailable; successful observation restores it; no two-failure/three-success thresholds; wording distinguishes cycle completion, next-cycle delay and observation timestamps. | S | Target timing/runtime behavior; scenario 260/286 window |
| 2 | `random` selection and candidate filter (D-46) | `app/router/strategy_random.go` — `RandomStrategy.PickOutbound` | Uses Observatory only if `FallbackTag` non-empty; `dice.Roll`; unobserved candidates are alive. | `random` selects per connection; no persistent active server; no manager replacement. | S | Scenario 259 |
| 3 | `roundRobin` selection (D-46) | `app/router/balancing.go` — `RoundRobinStrategy` | Index cycling; Observatory filter only with non-empty `fallbackTag`; unobserved candidates alive. | Per-connection/outbound selection; no persistent active server; strategy name not reinterpreted. | S | Scenario 259 |
| 4 | `leastPing` / `leastLoad` (D-46) | `app/router/strategy_leastping.go`, `strategy_leastload.go` | Require Observatory; `leastPing` selects lowest delay among alive `<99999999`; `leastLoad` selects via `pickOutbounds`. | Native observed-alive behavior; no custom thresholds. | S | Scenario 259 |
| 5 | Override precedence, clearing, restart persistence, observation limits (D-02/D-47) | `app/router/balancing.go` — `Balancer.PickOutbound`, `SetOverrideTarget`, `GetOverrideTarget`, `GetPrincipleTarget`; `balancing_override.go`; `app/router/command/command.go`; `app/observatory/command/command.proto` | Override non-empty wins over strategy; empty tag → `fallbackTag` or error; override stored in memory only (lost on Xray restart); `GetOverrideTarget` returns raw string without validation; `GetPrincipleTarget` calls strategy `GetPrincipleTarget`; `GetBalancerInfo` exposes override/principle target only (no liveness/timestamps); empty target is de-facto clear; changes affect new connections. `RoutingService` exposes 7 methods + legacy alias; registration has no method allowlist, loopback listener is not auth/process authorization. `ObservatoryService.GetOutboundStatus` exists with alive/delay/last_error_reason/last_seen_time/last_try_time. | Only two methods called by VPN Manager; loopback literal; full local-process exposure accepted risk; manual override cannot be auto-cleaned via `GetBalancerInfo` alone; P6-02/D-47 open. | S + D (boundary) + A (exposure) + B (D-47) | Scenario 257/258/275/287/291; target loopback exposure check |
| 6 | Geodata initialization order and missing-file bootstrap (D-03/D-48) | `app/geodata/geodata.go` (`New`, `Start`, `execute`), `infra/conf/geodata.go`, `common/platform/filesystem/file.go` (`ResolveAsset`), routing matcher build (`common/geodata/ip_registry.go`, `domain_registry.go`, `geodat_loader.go`) | `geodata.New` uses `filesystem.ResolveAsset` → `os.Stat`: missing/non-regular initial asset is an error before updater starts; `infra/conf/geodata.go` validates only HTTPS URL/cron, not existence; routing geodata matchers also fail startup when referenced `.dat`/code missing; cron uses `SkipIfStillRunning`, no immediate run/catch-up; `New` max 100 assets, `.dat` extension; `@every` ≥1 min; cron with assets requires dispatcher feature. | Exact v26.11.9 cannot download missing initial assets; approved LuCI-confirmed installation UX is blocked by owner decision P6-03/D-48; no hidden workaround; GeoIP/GeoSite rules unavailable before assets load. | S + B (D-48) | Negative test scenario 292; target after provisioning |
| 7 | Native geodata download timeout/size/temp handling (D-04/D-49) | `app/geodata/download.go` | `idleTimeout=30s` per read; TLS handshake timeout 30 s (uTLS Chrome); no total download deadline (`http.Client` has no Timeout; request uses instance context); redirects HTTPS only, max 20; status must be 2xx; `ContentLength > 256 MiB` rejected; gzip magic detection; `io.LimitReader(body, 256 MiB+1)` after decompression; empty body error; no retry; no checksum/signature/content-type/protobuf validation; temp file `.<base>.*.tmp` in target dir (`tempFile`), writes `luaGuardHeader`, Chmod 0644, no fsync, no free-space check. | Documented limitations; file size ≠ RAM; no total-deadline/free-space/checksum guarantee; native updater retained; no replacement workaround. | S + A | Scenario 285 controlled fault cases; 286 target resource/restart window NOT TESTED |
| 8 | Updater concurrency, failure, LKG, partial replacement and reload (D-04/D-49) | `app/geodata/geodata.go` (`New`, `execute`), `download.go` (`swapOne`, `tx.commit`, rollback), `common/geodata/{ip_registry.go,domain_registry.go}` | Cron uses `SkipIfStillRunning`; download all assets sequentially before swap; `swapOne` target→`.bak`, temp→target, restore on failure; `tx.commit` removes backups; rollback restores files; errors logged `LogErrorInner`; `reload()` calls `IPReg.Reload()` and `DomainReg.Reload()` before `errors.Combine` (both registries attempt reload; build-all then swap per registry); file rollback can occur after partial in-memory mix; no startup temp/backup cleanup; no status API/metrics. | Accepted limitation: pair/reload not atomic, mixed in-memory versions possible, LKG preserved where swap permits; failure observable only via logs/file evidence to supported extent; missed schedule not caught up. | S + A | Scenario 285/286; target crash/kill recovery NOT TESTED |
| 9 | Xray DNS client construction/injection and all three `domainStrategy` values (D-05/D-50) | `infra/conf/router.go` (`getDomainStrategy`), `app/router/router.go` (`pickRouteInternal`, `Router.Init`), `core/xray.go`, `features/routing/dns/context.go`, `infra/conf/dns.go` | `getDomainStrategy` lowercases and accepts only `ipifnonmatch`/`ipondemand`; every other value → `AsIs`; `IpOnDemand` wraps DNS client before first pass; `IpIfNonMatch` adds second pass after first no-match for domain target and `!skipDNSResolve`; Router receives `dns.Client` feature; core injects `localdns.New()` if no `dns` app; default `localdns` uses system `net.LookupIP`; `LookupIP` enables IPv4+IPv6, Fake disabled; lookup error logs and falls back to existing target IPs then nil; `skipDNSResolve` prevents recursion; invalid `dns` section fails `xray run -test`/startup. | Product keeps all three values; product validation rejects unknown value rather than silent AsIs; Phase 6 emits only `routing.domainStrategy` and no `dns` section; top-level `dns` reserved as Phase 7 DNS Manager ownership extension point merged during generation; errors fall back, not masked as success; DNS Manager sole Phase 7 DNS policy/runtime owner, Policy Manager sole nftables/fwmark/ip rule/route owner, DNS Manager uses Policy Manager interface; no Phase 7 implementation claim. | S + D + B? (no DNS integration blocker remaining; Phase 7 contract stable) | Scenario 280; Phase 7 integration not tested and not implemented |
| 10 | Rule condition mapping, duplicate groups and default behavior (MIN-02/D-52) | `app/router/condition.go`, `config.go`, `router.go` — `NewConditionChan`, `pickRoute`/dispatcher | Xray rule conditions are flat AND across fields/condition groups; OR inside within-type matchers; empty rule errors `this rule has no effective fields`; first match wins; no match returns `ErrNoClue` and dispatcher uses `d.ohm.GetDefaultHandler()` (first outbound); matched missing outbound closes connection without fallback. | Product rejects duplicate condition groups of one type per rule (one group per type), emits explicit catch-all/default, never relies on accidental first-outbound default; no nested AND/OR/NOT/expression engine. | S + D | Scenario 278/279 |

Additional source checks supporting the above: `infra/conf/api.go` accepts `observatoryservice`/`routingservice` etc. and silently ignores unknown service names; `app/observatory/observer.go` file name replaces Task 187's inaccurate `simple_observer.go` reference; `app/router/balancing_override.go` stores overrides in memory only; `app/router/strategy_random.go` and `balancing.go` Observatory-filter condition verified as stated.

## 5. Unresolved blockers and accepted risks

### Open owner blockers

1. **P6-02 / D-47 — manual override automatic backup/return and unavailable-override cleanup.**
   - Source-confirmed: only `GetBalancerInfo`/`OverrideBalancerTarget`; `GetBalancerInfo` has no liveness/timestamps; override wins even if target is dead and can bypass `fallbackTag` until explicitly cleared; override lost on restart; empty target is clear.
   - Smallest owner decision:
     - **Option A:** manual mode is a sticky runtime override set/cleared by explicit action (and cleaned on server/subscription/config/restart transitions), with the documented limitation that an override to an unavailable server can bypass native fallback until the user clears it.
     - **Option B:** explicitly approve a manual-only cleanup/backup/return controller reading existing raw `ObservatoryService.GetOutboundStatus` observations with native single-observation `Alive` semantics (no custom probe, no added timer beyond existing status refresh, no superseded thresholds).
   - Until decided, automatic backup/return and a guaranteed no-unavailable-override transition are not claimed.

2. **P6-03 / D-48 — GeoIP/GeoSite initial installation bootstrap.**
   - Source-confirmed: exact v26.11.9 cannot download missing initial `.dat`; startup and routing matchers fail; cron has no immediate run/catch-up.
   - Smallest owner decision: choose initial provisioning method — manual operator placement; package-shipped seed; or a separately approved one-time bootstrap downloader (with scope and safety requirements). Approved LuCI-confirmed installation UX (REQ-231/scenario 292) is blocked until decided; no hidden downloader/seed exists.

### Accepted risks / unverified items

- RoutingService full local-process exposure with literal `127.0.0.1` and no method allowlist/auth (D-34): documented, accepted; VPN Manager uses only two methods.
- Native geodata updater limitations (no checksum/signature/content validation, non-atomic pair/mixed partial reload, no fsync/status API/catch-up, no total download deadline/free-space preflight, missing initial files fatal) (D-43/D-44/D-49): documented known limitations; owner risk acceptance is pending AX3000T target verification (M-02); no custom workaround.
- AX3000T resource behavior under native updater and all Phase 6 runtime behavior: NOT TESTED.
- RoscomVPN source selected (D-42), Mihomo/Clash and sing-box permanently excluded (D-40/D-41), unrelated decisions unchanged.

## 6. Checks performed in Task 188

- Verified branch/HEAD/remotes/working tree before editing (`work` = `origin/work` = `b7f865e0e4d976d7a5740c8aa061d2b67f2cee42`; protected untracked files present).
- Read pinned Xray source files listed in §4 (module cache path above); no online docs used as proof.
- Searched active normative docs for stale promises: two-consecutive/two-fail/three-success/five-minute threshold wording, persistent active server claims, controller/derived-selection claims, temporary backup/return claims, total deadline/free-space/atomic-pair/checksum claims, Phase 7 DNS implementation claims, duplicate-group ambiguity; historical-only hits remain in old historical documents/reports (01/05/07/09/16, C3-15 history, old reports 191–193) and are not normative.
- Checked requirement/scenario/decision IDs for duplicates, deletions and reuse: existing IDs preserved; REQ-231/232 and scenario 292 added; summary revision 7.
- `git diff --check` and final diff inspection (documentation/report files only).

No host runtime tests, no Xray execution, no target access, and no implementation were performed in Task 188. No PASS is claimed for any target test or Phase 6 requirement.

## 7. Explicit NOT TESTED items

- TV-01…TV-05 (target compatibility gates) remain NOT TESTED.
- Scenario 286 (AX3000T native geodata updater resource/restart/low-memory/low-storage behavior) remains NOT TESTED.
- Scenario 292 target bootstrap negative test and all new/changed Phase 6 scenarios 257–261, 274–292 remain NOT TESTED at target/host runtime level; only source/config specification review was performed.
- All Phase 6 implementation and target behavior: NOT TESTED; Phase 6 is not implemented or accepted.
- Phase 7 DNS Manager/Xray `dns` section runtime integration: not implemented and not tested; only the Phase 6→7 contract is defined.

## 8. Final verdict

**`READY WITH EXPLICIT OWNER BLOCKER`**

Completed: all four Task 187 Major findings are reconciled per D-46…D-50; both Minor findings are corrected (D-51/D-52); all three `domainStrategy` values remain with a stable Phase 6→7 DNS contract; active architectures/requirements/scenarios/API/models/Roadmap/AGENTS are internally consistent with source evidence; no unrelated decision was changed; no implementation or target test is claimed.

Remaining explicit blockers before the corresponding Phase 6 parts can be implemented:
- **P6-02 / D-47** — choose Option A or Option B for manual override backup/return and unavailable-override cleanup.
- **P6-03 / D-48** — choose initial GeoIP/GeoSite provisioning method.

Independent audit of the Task 188 diff is still required; this report is the agent's self-review, not the independent audit, and does not declare the task accepted or implementation-ready.
