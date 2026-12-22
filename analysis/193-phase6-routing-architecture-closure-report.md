# Report 193 — Task 187 Completion Report: Phase 6 Routing Architecture, RoutingService Closure and RoscomVPN Geodata

Date: 2026-12-22  
Task: 187 (documentation, architecture, source verification and audit only)  
Branch: `work`; base/HEAD before task changes: `ef400831d009b8ee862433d9beecb82fec1ebb1d`  
Pinned Xray: `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`  
Audit report: `analysis/192-phase6-routing-architecture-independent-audit-report.md`  
Verdict: **READY WITH ACCEPTED LIMITATIONS for owner review and subsequent implementation authorization**. No code, router, package, network, firewall, DNS or Xray runtime change was made; Phase 6 is NOT implemented or accepted.

## 1. Findings closed from the audit of `ef400831`

| Prior finding | Severity | Resolution |
|---|---|---|
| RoutingService override cleanup and fallback could leave an unavailable forced target bypassing native fallback | Major | **CLOSED.** Complete state machine in D-35, `analysis/10` §16.9, `analysis/11` §10, `analysis/20` §4.4 and scenarios 257–261/275–277/291. Pinned source verifies `OverrideBalancerTarget(target="")` as the de-facto clear; controller clears and confirms via `GetBalancerInfo`, preserves manual P, allows native `fallbackTag` per `direct_on_failure`, and never restarts Xray merely for target changes. |
| P6-01 scope inconsistent and left as blocker | Major | **CLOSED.** D-34 approves built-in `RoutingService` with only `GetBalancerInfo`/`OverrideBalancerTarget` callable by VPN Manager; D-38 closes P6-01 as an owner-decision blocker, records its historical scope (REQ-205/REQ-206 and final acceptance only; never independent TPROXY/Policy/Transaction work), keeps REQ-205/206 mandatory for final acceptance, and preserves report 191's historical BLOCKED verdict. |
| Scenario 263 typo `TROPXY` | Minor | **CLOSED.** Corrected to `TPROXY`; no remaining active `TROPXY`; scenario numbering preserved. |

Task 187's own independent audit found two Major issues (Global Proxy/Direct exception semantics; HAPP `RouteOrder` exact semantics/default ambiguity) and two Minor issues; all Major and bounded Minor issues were fixed in `work` and re-audited. **Zero unresolved Critical/Major findings.**

## 2. Owner decisions documented (D-34…D-45, `analysis/14` §1.13)

- **D-34** — Built-in `RoutingService` approval; only `GetBalancerInfo`/`OverrideBalancerTarget`; `AddRule`/`RemoveRule` unused/unapproved; literal IPv4 loopback `127.0.0.1:<port>`; no LuCI/LAN/WAN exposure; registering the service exposes all methods to local processes and loopback is not process authorization/auth (accepted risk).
- **D-35** — Manual preference P, temporary backup B, verified empty-target override clear, native fallback when B/no server unavailable, `direct_on_failure` DIRECT/blocking mapping, P return only after three consecutive successful five-minute Observatory checks, no restart for runtime target changes, deletion cleanup.
- **D-36** — Automatic selection controller: no persistent manual preference, native initial strategy, available replacement, no auto-return to recovered former server, override cleanup when no eligible replacement remains.
- **D-37** — Server/subscription/no-server lifecycle: update applies automatically or preserves last-known-good on failure; deletion/removal cleans preference/override; subscription removal preserves profiles/rules; last subscription may be deleted; no servers → Xray stopped/autostart cannot start/adding subscription does not autostart; autostart preserved across upgrade; warn/control restart-causing changes; no unnecessary restart.
- **D-38** — P6-01 closure and corrected scope; REQ-205/206 remain mandatory.
- **D-39** — One normalized VPN Manager profile/rule model; Xray-only runtime engine; AND across condition types, OR within values, explicit order, first match, actions DIRECT/PROXY/BLOCK (BLOCK→`blackhole`), explicit deterministic catch-all; no accidental first-outbound default; Global Proxy/Global Direct/Selective preserve existing semantics; no nested/NOT/scripts/keyword/regexp/process/device-identity matching; v1 required conditions domain exact/suffix, IP/CIDR, GeoIP, GeoSite, port/range; strict validation and pinned Xray validation.
- **D-40** — HAPP input/reference only; preserve `RouteOrder` group precedence; map routing lists/GlobalProxy/default/DomainStrategy; exact RouteOrder string semantics; flag absent/unrecognized order instead of guessing; report imported/ignored/unsupported/attention fields and semantic differences; DNS/FakeDNS/UseChunkFiles excluded from Phase 6; no raw HAPP persistence.
- **D-41** — Mihomo/Clash and sing-box permanently excluded (no imports, rule providers, `.srs`, adapters, dependencies or future commitments).
- **D-42** — RoscomVPN selected source (GeoIP/GeoSite/routing repos); native `.dat` artifacts and canonical URLs; category/integrity/licensing limits; no `.mrs`/`.srs`/conversion.
- **D-43** — Native Xray geodata updater ownership; configurable `@every 24h` initial schedule; HTTPS canonical URLs; `outbound: "direct"`; `/usr/share/xray` assets; no parallel downloader/updater/cron/conversion.
- **D-44** — Native updater limitations accepted/documented: no checksum/signature, non-atomic asset pair/mixed partial reload, no fsync, hard-kill risk, no status API/metrics/last-result, no immediate startup run/catch-up, info-log visibility limits, missing initial files fatal; honest observable status only.
- **D-45** — TPROXY sniffing with explicit `routeOnly: true`, unknown-domain fallback to ordered IP/port rules and explicit default (never implicit DIRECT), verified `domainStrategy` semantics only; no DNS interception/DNS policy in Phase 6; D-32 boundary preserved.

## 3. Exact-version verified facts (source-confirmed)

- **Xray routing:** AND across non-empty condition fields; OR within values; first match; domain `full:` exact, `domain:` label-boundary suffix, `keyword:` substring, `regexp:` Go regexp; `geosite:CODE[@attr]`; missing geosite/geoip file/code fails at parse/startup; no `geoip:private` unless present in loaded `.dat`; no ASN field; process matching does not expose LAN-client processes; unknown network/protocol/sniff result does not match; no rule match returns first configured outbound; matched missing outbound fails connection without fallback. Product uses explicit catch-all and validates with pinned `xray run -test -c`.
- **Sniffing:** HTTP/TLS/QUIC supported (unknown `destOverride` error); 200 ms TCP/QUIC sniff window; `routeOnly` uses sniffed domain for routing only; `AsIs` no DNS, `IpOnDemand` lazy resolution, `IpIfNonMatch` second pass; unknown strategy silently maps to `AsIs` upstream (product rejects); DNS lookup errors fall back to original IPs; no DNS policy in Phase 6.
- **Balancer/Observatory:** selector is prefix-based (`strings.HasPrefix`); strategies `random`, `roundRobin`, `leastPing`, `leastLoad`; `fallbackTag` unconditional last resort requiring Observatory; default probe interval is 10 s when unset, product sets 300 s; HTTP/TLS timeout 5 s constant; success is any non-error HTTP response; failure sets `Alive=false`/`Delay=99999999`; strategy does not itself enforce freshness thresholds; override wins over strategy/liveness/fallbackTag; override state is runtime-only and lost on restart.
- **RoutingService:** service exposes 7 methods (`SubscribeRoutingStats`, `TestRoute`, `GetBalancerInfo`, `OverrideBalancerTarget`, `AddRule`, `RemoveRule`, `ListRule`); legacy alias also registered; `OverrideBalancerTarget` stores target without validation; empty target is the de-facto clear; no dedicated clear RPC; `AddRule` can rebuild/clear balancers; `RemoveRule` does not touch balancers; API commander does not enforce loopback/auth/TLS; registering the service exposes all methods to any local process reaching loopback.
- **Geodata updater:** top-level `geodata {cron,outbound,assets}`; cron `ParseStandard` with `@every` ≥ 1 min; no startup immediate run/catch-up; `SkipIfStillRunning`; HTTPS-only; 256 MiB cap; no checksum/signature/content validation; sequential same-directory temp/backup swap; reload order GeoIP then GeoSite; per-registry atomic but pair not atomic; no fsync; no status API/metrics; logs info/error only; missing initial files fatal; works without Xray restart for new connections.
- **RoscomVPN (2026-12-21/22 inspection):** repos/URLs verified; `geoip.dat` ~436,390 B and `geosite.dat` ~68,403 B; GeoIP categories limited (`direct`, `whitelist`, `private`); GeoSite categories include `category-ru`, `category-geoblock-ru`, `whitelist`, `private`, `youtube`, `telegram`, `github` and others; `.sha256` sidecars unsigned; GeoIP/routing licensing unverified; GeoIP daily/GeoSite irregular cadence; jsDelivr copy can lag.
- **HAPP (official docs/generator/builder inspected 2026-12-22):** `GlobalProxy` bool or `"true"`/`"false"`; `RouteOrder` dash-joined group string of `block`/`proxy`/`direct`, six permutations, repeats ignored, group covers Sites+Ip, first matching group wins; official default profile omits `RouteOrder` and secondary sources conflict on default; DNS fields, `FakeDNS`, `UseChunkFiles` are HAPP/DNS extensions not Phase 6 routing behavior.

## 4. Documentation and test reconciliation

- Updated: `AGENTS.md`, `ROADMAP.md`, `analysis/00`, `10`, `11`, `12`, `13`, `14`, `17`, `18`, `20`, `21`, `22`, `23`, `52`.
- Requirements: REQ-133/REQ-168 updated; REQ-205/206 unblocked with cleanup; new REQ-215…REQ-230; matrix summary updated to 137 active IDs.
- Scenarios: existing IDs preserved; 257–261 updated; 263 typo fixed; new 274–291 added (RoutingService boundary/exposure, override cleanup, deletion/restart reconciliation, routing model/AND/OR/order/actions/default/BLOCK/validation/sniffing/GeoIP/GeoSite/HAPP/exclusion, geodata success/failure/target resources).
- New reports: `analysis/192` (independent audit with exact source audit, capability matrix, HAPP/RoscomVPN/updater/resource assessment, findings) and this `analysis/193` completion report.
- No new parallel source of truth; historical reports/decisions retained and superseded text marked.

## 5. Unresolved technical questions and accepted risks

**Unresolved technical questions (non-blocking; explicit next verification):**

- AX3000T geodata resource behavior: exact overlay/temp/backup space, peak Xray/vpnmand RAM/CPU during download/swap/reload, low-memory/storage behavior, reload time, live/established connection impact, hard-kill mid-swap recovery, restart/missed-schedule behavior (scenario 286).
- Target reachability/content integrity of RoscomVPN artifacts under actual router conditions; exact target category catalog; no native checksum verification.
- Target verification that the compiled Xray build exposes the approved RoutingService methods and native geodata updater as expected (source-confirmed only).
- HAPP absent-`RouteOrder` default semantics if future import chooses to accept it without explicit user order; current rule is to flag/require explicit order.

**Accepted risks/limitations:**

- Local processes able to reach loopback can call all registered RoutingService methods, including unapproved `AddRule`/`RemoveRule`; loopback is not process authorization. VPN Manager calls only the two approved methods.
- Native geodata updater limitations listed in D-44; no parallel downloader/checksum verifier/updater is introduced.
- RoscomVPN GeoIP/routing licensing/provenance unverified; unsigned checksum sidecars; mutable latest URLs/CDN lag.
- HAPP DNS/FakeDNS/UseChunkFiles are excluded from Phase 6; FakeDNS requires separate approval; DNS remains Phase 7.
- All prior accepted risks remain: early-boot leak risk (D-25), no automatic Xray restart (D-16/D-26), Policy Manager failure/rollback behavior (D-23), TPROXY target gates.

## 6. Target-only checks still pending

- `TV-01` br_netfilter/bridge path; `TV-02` Flow Offload compatibility; `TV-03` firewall4 INPUT/lifecycle; `TV-04` TPROXY module/table/mark/hook validation; `TV-05` exact affected-flow termination — all **NOT TESTED** with safe refusal on unsafe/unknown conditions.
- All new Phase 6 scenarios 233–291 remain **NOT TESTED** (implementation not authorized; target only within authorized windows).
- Geodata AX3000T measurements (scenario 286) are target-only and NOT TESTED.

## 7. Remaining implementation dependencies

- Explicit owner authorization for a Phase 6 implementation task (no code changes were made here).
- Implement normalized profile/rule model and compiler, HAPP preview importer, RoutingService selection controller with override cleanup, server/subscription/no-server lifecycle, native geodata configuration/status, explicit catch-all/sniffing/BLOCK mapping.
- Implement Policy Manager (`inet vpnmanager` TPROXY, fwmark/ip rule/route staging, effective class/DNS interface, safe refusal, cleanup), Transaction Manager P0–P8, exact-flow termination, and target gate verification.
- No parallel health manager/probe, no parallel geodata updater/cron, no Mihomo/sing-box compatibility, no DNS Manager implementation before Phase 7.

## 8. Recommended next Roadmap task

**Phase 6 implementation — Part A (explicit owner authorization required):** implement the normalized routing profile/rule model and pinned-Xray-validated compiler, HAPP import preview/report, RoutingService selection controller with mandatory override cleanup, server/subscription/no-server lifecycle cleanup, and native Xray geodata configuration/honest status, with host/integration tests for scenarios 274–285 and 287–291. Then implement Policy Manager/TPROXY/Transaction Manager (scenarios 233–273) and target gates in an authorized AX3000T window. This keeps the approved architecture ordered and testable; Phase 6 is not marked complete or accepted here.
