# Report 192 — Task 187 Independent Audit: Phase 6 Routing, RoutingService and RoscomVPN Geodata

Date: 2026-12-22  
Task: 187 (documentation, architecture, exact-version source verification and independent audit only)  
Branch: `work`  
Baseline audited for the three prior findings: `ef400831d009b8ee862433d9beecb82fec1ebb1d`  
Pinned Xray: `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`, upstream `XTLS/Xray-core`, `main/distro/all`, no local patches  
Status: independent audit report — **zero unresolved Critical/Major findings; READY WITH ACCEPTED LIMITATIONS for owner review and subsequent implementation authorization**. No implementation, router, package, network, firewall, DNS or Xray runtime change was made.

## 1. Scope, method and evidence levels

This audit independently checks the Task 187 documentation changes against the owner decisions D-34…D-45, the three prior findings against `ef400831`, the pinned Xray v26.11.9 source, the published RoscomVPN/HAPP sources inspected on 2026-12-21/22, and the existing AX3000T evidence already recorded in the repository.

Evidence levels are kept separate and are never promoted by this report:

1. **Source-confirmed** — read directly in the pinned Xray revision or in the inspected external publisher/generator source.
2. **Documented/approved** — normative owner decision or normative project document.
3. **Host/emulation evidence** — existing repository tests or measurements; not target proof.
4. **Target evidence** — actual AX3000T execution in an authorized window; all new target scenarios remain NOT TESTED.
5. **Accepted limitation / unverified** — recorded with its exact boundary; no claim of correctness or compatibility.

The audit checked the complete mandatory document set: `AGENTS.md`, `ROADMAP.md`, `analysis/00`, `10`, `11`, `12`, `13`, `14`, `17`, `18`, `20`, `21`, `22`, `23`, `52`, plus the previous closure report `analysis/191` (historical) and new reports `192`/`193`. It also checked REQ IDs, scenario IDs, decision IDs, cross-references and removal of the `TROPXY` typo.

## 2. Closure of the three prior audit findings

| Prior finding | Severity | Affected sections (Task 187) | Evidence and required correction | Resolution status |
|---|---|---|---|---|
| **1. RoutingService override cleanup and fallback** — an active override to an unavailable target can bypass native balancer fallback | Major | `analysis/10` §16.9; `analysis/11` §10; `analysis/12` §3.3/§4.1; `analysis/13` §4.1; `analysis/14` D-34…D-36; `analysis/17` REQ-205/REQ-206/REQ-217/REQ-218; `analysis/18` §7.4; `analysis/20` §4/§4.4; `analysis/23` 257–261, 274–277, 291; `analysis/52` §10 | Pinned v26.11.9 source verified: `OverrideBalancerTarget` stores a target without validation; non-empty override wins over strategy/liveness/fallbackTag; empty target is the de-facto clear; no dedicated clear RPC; override is lost on restart. The lifecycle is now explicit: P available→override P; P unavailable→preserve P, override eligible B; B unavailable or no eligible server→clear with `OverrideBalancerTarget(target="")`, confirm via `GetBalancerInfo`, preserve P, allow native `fallbackTag` per `direct_on_failure`; P returns only after exactly three consecutive successful five-minute checks; no Xray restart for runtime target changes; deleted/removed P clears preference/override; automatic mode never auto-returns and clears override when no replacement remains. Scenario 261 now explicitly proves no unavailable override remains and native DIRECT/blocking fallback actually applies. | **CLOSED — verified by source and document cross-check** |
| **2. P6-01 blocker scope and owner approval** — inconsistent description of P6-01 as blocking all Phase 6 work while actually scoped to server selection/final acceptance | Major | `ROADMAP.md`; `AGENTS.md`; `analysis/00`; `10` §16.3/§16.9; `11` §10; `12` §3.3/§4.1; `14` D-34/D-38; `17` REQ-205/REQ-206/REQ-215…; `18` §7.4; `20` §4/§11; `21` §6/§13.6; `22` §1/§2; `23` 257–261; `52` §10 | Owner approval of built-in `RoutingService` recorded in D-34: VPN Manager calls only `GetBalancerInfo`/`OverrideBalancerTarget`; literal IPv4 loopback listener; service registration exposes all methods to local processes and loopback is not process authorization; `AddRule`/`RemoveRule` remain unused. D-38 closes P6-01 as an owner-decision blocker, records its historical scope (REQ-205/REQ-206 and final acceptance only; never independent TPROXY/Policy/Transaction work), keeps REQ-205/REQ-206 mandatory and keeps final Phase 6 acceptance dependent on all mandatory requirements. Report 191 retains its historical BLOCKED verdict. No remaining active document calls P6-01 an implementation blocker. | **CLOSED — owner decision recorded and scope corrected** |
| **3. Scenario 263 typo `TROPXY`** | Minor | `analysis/23` scenario 263 | Corrected to `TPROXY`; active-document search finds no remaining `TROPXY`. Scenario numbering preserved. | **CLOSED** |

No prior finding was closed by merely repeating an earlier agent's conclusion; each was re-checked against the changed documents and, where applicable, the pinned source.

## 3. Exact Xray v26.11.9 source audit

### 3.1 Source revisions and inspected paths

All claims below refer to `XTLS/Xray-core` tag `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`, unless marked as external/HAPP/RoscomVPN evidence. Main inspected paths:

- Routing rules and matching: `app/router/config.proto`, `app/router/config.go`, `app/router/condition.go`, `app/router/router.go`.
- Balancers and override: `app/router/balancing.go`, `app/router/balancing_override.go`, `app/router/strategy_random.go`, `app/router/strategy_leastping.go`, `app/router/strategy_leastload.go`.
- Router configuration: `infra/conf/router.go`, `infra/conf/router_strategy.go`.
- Geodata matchers: `common/geodata/rule_parser.go`, `common/geodata/strmatcher/matchers.go`, `common/geodata/geodat_loader.go`, `common/geodata/ip_matcher.go`.
- Sniffing/dispatch: `app/dispatcher/default.go`, `app/dispatcher/sniffer.go`, `app/proxyman/inbound/*`.
- RoutingService: `app/router/command/command.proto`, `app/router/command/command.go`; API wiring in `infra/conf/api.go`, `app/commander/*`.
- Observatory: `app/observatory/command/command.proto`, `app/observatory/config.proto`, `app/observatory/simple_observer.go` (and related files).
- Geodata updater: `app/geodata/*`, `infra/conf/geodata.go`.

Current online Xray documentation and current `main` were not treated as proof of v26.11.9 behavior.

### 3.2 Rule conditions and semantics

Common semantics verified in `app/router/condition.go` and `app/router/config.go`: a rule is the logical **AND** of its non-empty condition fields; values inside one condition list/matcher are alternatives (**OR**). Rules are evaluated in configuration order; first match wins. `RuleTag`/duplicate tag errors are enforced. No rule match returns `ErrNoClue`, after which the default is the **first outbound added in configuration**, not a fixed safe outbound; a matched rule pointing to a nonexistent outbound closes the connection and does not fall back to the default. Therefore the product must generate an explicit catch-all rule and must not rely on the implicit first-outbound default.

Classification key: **(1)** supported by pinned source/implementation; **(2)** documented but not confirmed in pinned source; **(3)** unsupported; **(4)** supported but unsuitable for this product/topology; **(5)** supported only under a specific runtime condition. Product column: required for v1 / optional / excluded / deferred.

| Condition / field | Pinned v26.11.9 source behavior | Class | Product v1 decision |
|---|---|---|---|
| Domain exact `full:name` | Exact case-insensitive match after lowercasing pattern/target (`geodata/rule_parser.go`, `strmatcher/matchers.go`, `condition.go`) | 1 | **Required**: profile `domain` exact → `full:` |
| Domain suffix `domain:name` | Domain and subdomains with DNS label boundary | 1 | **Required**: profile `suffix` → `domain:` |
| Domain keyword `keyword:text` | Substring match; bare domain entry defaults to keyword/substring in router | 1 | **Excluded** (existing M-10 decision; ambiguous/substring bypass risk) |
| Domain regexp `regexp:expr` | Go regexp matched against lowercased target domain | 1 | **Excluded** (complexity, abuse/ReDoS and non-bounded model) |
| GeoSite `geosite:CODE[@attr]` | Loads category; `@attr` filters attributes (AND over multiple attrs); missing `geosite.dat` or code fails at config parse/startup | 1 | **Required**, with RoscomVPN category validation; category must exist in loaded `.dat` |
| IP/CIDR `ip` | IPv4/IPv6/CIDR or loaded geoip matcher; IP reverse matching exists (`!`) but product excludes arbitrary negation | 1 | **Required** IP/CIDR; arbitrary NOT **excluded** |
| GeoIP `geoip:CODE` | Loads `.dat` category; missing file/code fails at parse/startup; no special private routing without the category present | 1 | **Required**, with RoscomVPN category validation; `private` works only if published |
| Private/local IP category | No built-in `geoip:private`; it is a normal category only if present in loaded `.dat` | 1 | **Required via validated GeoIP category**, not hard-coded |
| Port/range | Single port or `N-M` range; invalid-range edge behavior must not be relied on | 1 | **Required** single port/range; strict validation |
| Network (`tcp`/`udp`/`unix`) | Matches transport network; unknown network maps to unknown and never matches | 1 | **Excluded** as user condition: Policy Manager owns TCP/UDP interception policy (L2 allowlist) |
| Source IP / source port | Available from connection; TPROXY preserves the LAN client source IP | 5 | **Excluded** as user condition: device identity/Always DIRECT belong to Policy Manager; no per-device Xray rule model |
| Local/destination IP and port | Available as local/route target; `localIP` has a warning for all-interface UDP inbounds and is not a device identity | 5 | **Excluded** as user condition (engine/Policy plumbing; original destination preserved by TPROXY) |
| `inboundTag` | Exact inbound tag match; useful for engine plumbing, not a user traffic category | 1 | **Excluded** as user condition (generator owns inbound tag) |
| `protocol` | Sniffed protocol condition; set only when sniffing succeeds, empty/unknown does not match | 5 | **Excluded/deferred** as user condition; native sniffing is still used to populate domain rules |
| `user`/email | Exact email or `regexp:`; invalid regex silently ignored | 1 | **Excluded** (no multi-user inbound model) |
| `process` | `net.FindProcess` matching; requires local source IP/port and is not visibility of processes on LAN clients | 4 | **Excluded**; does not provide LAN-client application matching |
| `attrs` | Key/value regex matching, keys lowercased; invalid regex can panic at config build | 4 | **Excluded** (not part of bounded model) |
| `localOS` | Host Xray OS, not client OS | 4 | **Excluded** |
| `vlessRoute` | VLESS inbound routing field, not a general product condition | 4 | **Excluded** |
| `webhook` | Upstream extension, not part of approved architecture | 4 | **Excluded** |
| ASN | No ASN field in pinned rule config | 3 | **Excluded** (no verified support/data format) |
| Arbitrary nested AND/OR, NOT expressions, scripts, custom expressions | Xray has flat rule fields; no nested expression language | 3 | **Excluded** by owner decision |
| Rule action / balancer | Rule matches outbound tag or `balancerTag`; duplicate outbound/balancer rules are rejected | 1 | **Required** for DIRECT/PROXY/BLOCK mapping with explicit outbound tags |

Additional verified edge behavior: unknown geometry/domain matcher prefixes or invalid syntax are not silently tolerated at product level; the generator validates before pinned `xray run -test`. Xray silently maps an unknown `domainStrategy` string to `AsIs`, so the product rejects non-whitelisted values instead of relying on that fallback.

### 3.3 Sniffing, transparent traffic and domainStrategy

Verified in `app/dispatcher/sniffer.go`, `app/dispatcher/default.go` and `infra/conf/xray.go`:

- Sniffing supports HTTP, TLS and QUIC (`destOverride` accepts `http`, `tls`, `quic`, `fakedns`; an unknown protocol in `destOverride` is an error). TCP sniff wait is 200 ms; QUIC/UDP sniff has a 200 ms window. Protocol is set only when sniffing succeeds; empty/unknown does not match a protocol rule.
- `routeOnly: true` places the sniffed domain in the route target for routing decisions only and does not rewrite the actual destination; without `routeOnly` the target is rewritten. For transparent TPROXY traffic the product sets `routeOnly: true` explicitly (verified native field) and preserves the original destination.
- `domainsExcluded`, `ipsExcluded`, `metadataOnly` exist as native controls; they are not exposed as user routing features in v1.
- If sniffing fails or the destination is encrypted/unknown, domain rules do not match and ordered IP/port rules and the explicit default apply. Unknown domain information must not cause an implicit DIRECT path.
- `domainStrategy`: `AsIs` (default; no DNS resolution), `IpOnDemand` (lazy resolution when an IP rule needs it), `IpIfNonMatch` (second pass only if the first pass did not match). DNS lookup errors are logged and fall back to original IPs (nil for domain). An unknown string is silently treated as `AsIs` upstream; the product validates allowed values. No DNS interception, DNS Manager, DNS policy or custom resolver is introduced in Phase 6 (D-32/D-45).
- QUIC sniffing exists but is not a guarantee for every QUIC/encrypted flow; encrypted/unknown domains fall through to the ordered rules/default. Exact QUIC internals beyond the sniff window/routeOnly behavior were not treated as verified.
- No rule match reaches `ErrNoClue` and Xray's first-outbound default; the product's explicit catch-all prevents that accidental behavior. Matched rules with missing outbound fail the connection; generator validation rejects missing outbound/balancer references before activation.

### 3.4 Balancer and Observatory

Verified in `app/router/balancing.go`, `balancing_override.go`, `strategy_*.go`, `app/observatory/*`:

| Mechanism | Pinned source behavior | Role in approved architecture |
|---|---|---|
| Selector matching | `strings.HasPrefix` over sorted outbound tags; no delimiter awareness; empty selector matches all; cache invalidated on handler add/remove | Generator must avoid prefix collisions and exclude DIRECT/blackhole/technical tags from selector (existing fail-closed invariants) |
| `random` | Picks random candidate; uses Observatory only when `fallbackTag` non-empty; unobserved candidates are treated as alive | Native strategy; no staleness/threshold logic in strategy |
| `roundRobin` | Round-robin over candidates; same Observatory/fallback behavior | Native strategy |
| `leastPing` | Requires Observatory; selects observed alive candidates by delay (`< 99999999`); no suitable result can yield empty selection/fallback | Native strategy; cold-start limitation documented |
| `leastLoad` | Requires Observatory; observed alive candidates, RTT/tolerance/health-ping selection; random pick among selected | Native strategy; UI label honest (“available Xray estimate”) |
| `fallbackTag` | Unconditional last resort when strategy yields no target; non-empty `fallbackTag` requires Observatory feature | Failure fallback only, not a health threshold/priority mechanism |
| Observatory simple | `subjectSelector`, `probeURL`, `probeInterval`, `enableConcurrency`; default probe interval is 10 s when unset, product explicitly sets 300 s; HTTP/TLS timeout is a 5 s constant; probe GET default `https://www.google.com/generate_204`; redirects not followed; success is any non-error HTTP response (no 204 check); failure sets `Alive=false`/`Delay=99999999`; concurrent mode probes in parallel then sleeps; strategy does not itself check staleness; `GetObservation` is an unsynchronized read; removed outbounds are pruned | Only probe source; raw `alive`/delay/freshness shown separately; D-29 derived thresholds live in Xray Manager controller, not Observatory |
| Runtime override | Non-empty override wins over strategy/liveness/fallbackTag; empty override falls to strategy; strategy empty then `fallbackTag`; no target validation; no persistence across restart; new connections use the selected outbound, existing connections are not moved by a target change | Approved D-35/D-36 controller owns explicit cleanup; no unavailable forced target may remain |

What is implemented by Xray: raw probes, native strategies, native fallback, selector resolution and runtime override storage. What is implemented by the existing Xray Manager controller: D-29 consecutive two-failure/three-success derivation from existing Observatory observations on the existing 300 s cycle, persistent manual preference, temporary backup choice, override cleanup/fallback confirmation, three-success return, automatic replacement retention and no-return. No custom probe and no parallel health manager exist.

### 3.5 RoutingService API and security

Verified in `app/router/command/command.proto`, `app/router/command/command.go`, `infra/conf/api.go` and the commander/API wiring:

- Service `xray.app.router.command.RoutingService` exposes seven methods: `SubscribeRoutingStats`, `TestRoute`, `GetBalancerInfo`, `OverrideBalancerTarget`, `AddRule`, `RemoveRule`, `ListRule`; the legacy alias `v2ray.core.app.router.command.RoutingService` is also registered. `api.services` recognizes service names; an unknown service name is silently ignored. Registering `routingservice` enables the whole service; there is no per-method allowlist or authentication in the service/commander path.
- `OverrideBalancerTargetRequest { balancerTag, target }`; response is empty. `SetOverrideTarget` stores `target` through `override.Put(target)` without validating balancer membership, outbound existence or liveness. `GetBalancerInfo` returns override and `principle_target` (the latter error is logged; unknown balancer returns an RPC error). There is **no dedicated clear/reset RPC**; internal `override.Clear()` is not exposed. In `PickOutbound`, a non-empty override wins; **empty target is the de-facto clear**. An invalid/stale target persists until cleared or Xray restart; override is lost on Xray restart. `AddRule` can rebuild/clear balancer state; `RemoveRule` does not touch balancers. Neither may be called by VPN Manager (D-34).
- `api.listen` only restricts the listener address in configuration; commander does not enforce loopback, authentication or TLS. A literal IPv4 loopback listener `127.0.0.1:<port>` limits transport exposure to local processes, not to the VPN Manager process. Any local process able to connect to that loopback gRPC endpoint can call the registered service, including unapproved `AddRule`/`RemoveRule`. The project documents this actual exposure; it does not claim those methods are disabled.
- VPN Manager uses only `GetBalancerInfo` and `OverrideBalancerTarget`, with `OverrideBalancerTarget(target="")` as the verified clear followed by `GetBalancerInfo` confirmation. No config regeneration/restart is used merely to change the target.
- Existing TCP connections stay on their already-selected outbound when the override changes; new connections use the new selection. No traffic-migration or immediate existing-flow termination is claimed for a balancer target change.

## 4. Routing profile/rule model, HAPP translation and Mihomo/sing-box exclusion

### 4.1 Normalized model and generated configuration

`analysis/13` §4.5, `analysis/10` §16.10 and `analysis/11` §9 define one VPN Manager-owned configuration/validation model, not a second runtime engine. It preserves mode, explicit rule ID/order, condition groups/values, action, GeoIP/GeoSite references, ownership, HAPP provenance/import report, validation errors and unsupported-import reporting. Modes Global Proxy (default PROXY with optional ordered exceptions), Global Direct (default DIRECT with optional ordered exceptions) and Selective (explicit ordered rules and explicit default DIRECT/PROXY) share one compiled structure; presets never discard rules; no default becomes BLOCK. Legacy v1 profiles migrate deterministically to default action from `global_proxy` and ordered rules in existing `route_order` expansion order.

AND across different condition types, OR within values, explicit total order, first match, actions DIRECT→`direct` outbound, PROXY→approved balancer/proxy outbound, BLOCK→`blackhole` (`protocol: blackhole`), and an explicit catch-all are normative. BLOCK is never mapped to DIRECT. The generated config has no reliance on Xray's first-outbound default and is validated by the pinned `xray run -test -c <path>` before activation. Invalid/ambiguous/duplicate/conflicting/unsupported rules, missing/unknown Geo categories, missing final default, accidental DIRECT path and invalid selectors are rejected, never reinterpreted. Source IP/port, local IP/port, inbound tag, protocol-condition, user/email, process, attrs, localOS, vlessRoute, webhook, ASN, keyword/regexp, nested/NOT/scripts are excluded/deferred as recorded in §3.2.

### 4.2 HAPP field and translation specification

Inspected official HAPP developer documentation (`https://www.happ.su/main/dev-docs/routing`), `Happ-proxy/routing_generator` (`index.php`, `lang.en.php`) and live builder `https://routing.happ.su/` on 2026-12-22. HAPP is a profile/generator format; no public routing engine was found. The stale PHP generator omits `RouteOrder`/`UseChunkFiles`, while the current builder exposes them; this difference is recorded, not silently normalized.

| Field | Verified meaning/type | Phase 6 handling | Report class |
|---|---|---|---|
| `Name` | Profile name string | Profile name/provenance only, never routing semantics | Imported metadata |
| `GlobalProxy` | Bool or `"true"`/`"false"`; true default proxy, false default direct when no rule matches; rules still apply | Maps to explicit default PROXY/DIRECT (Global Proxy/Global Direct preset) with rules retained as exceptions | Imported |
| `RouteOrder` | Dash-joined group order string of `block`/`proxy`/`direct`; six permutations (`block-proxy-direct`, `block-direct-proxy`, `proxy-direct-block`, `proxy-block-direct`, `direct-proxy-block`, `direct-block-proxy`); repeats ignored; each group covers its Sites+Ip lists; first matching group wins; official default profile omits it and secondary sources disagree on default | Preserve declared group precedence by expanding groups into ordered rules; within-group array order preserved in provenance; absent/unrecognized value flagged for explicit user attention/order, never guessed; no flattening | Imported with attention if absent/invalid |
| `DirectSites` / `DirectIp` | Domain/IP lists for direct action; site entries may use forms such as `domain:`, `full:`, `geosite:`; IP entries CIDR/`geoip:` | Map entries to normalized conditions (exact/suffix/IP/GeoIP/GeoSite as syntax allows); unsupported matcher syntax flagged/rejected; action DIRECT | Imported |
| `ProxySites` / `ProxyIp` | Domain/IP lists for proxy action | Same mapping, action PROXY | Imported |
| `BlockSites` / `BlockIp` | Domain/IP lists for block action | Same mapping, action BLOCK (`blackhole`, never DIRECT) | Imported |
| `DomainStrategy` | `AsIs`, `IPIfNonMatch`, `IPOnDemand` | Map only verified values to profile `domain_strategy`; other values rejected/flagged; no DNS interception | Imported validated |
| `Geoipurl` / `Geositeurl` | URLs of `.dat` files used by HAPP; not automatically canonical RoscomVPN URLs | Provenance/source check; compare with canonical RoscomVPN source; non-RoscomVPN/arbitrary URL flagged, never fetched implicitly; actual updates stay native Xray/RoscomVPN | Imported with attention/semantic difference |
| `LastUpdated` | Update timestamp metadata (seconds/milliseconds or empty) | Metadata only, not update success proof, not used for scheduling | Ignored/metadata |
| `RemoteDNSType`, `RemoteDNSDomain`, `RemoteDNSIP` | Remote DNS settings (DoH/DoU) | Not applied in Phase 6; reported to user; Phase 7 DNS scope only | Ignored/deferred Phase 7 |
| `DomesticDNSType`, `DomesticDNSDomain`, `DomesticDNSIP` | Direct/domestic DNS settings | Same as above | Ignored/deferred Phase 7 |
| `DnsHosts` | Static domain→IP map | Not applied in Phase 6; reported | Ignored/deferred Phase 7 |
| `FakeDNS` | Bool/string Happ extension for fake DNS | Explicitly excluded from Phase 6 DNS scope; reported; requires separate approval | Unsupported/deferred |
| `UseChunkFiles` | Bool/string builder extension to make shorter geo files retaining used sections, reduce RAM | Not implemented without native support/separate approval; reported; no `.srs`/chunk conversion | Unsupported/deferred |
| Unknown fields/tokens | Unknown JSON keys, unknown RouteOrder words, malformed values | No silent dropping/reinterpretation; report ignored/unsupported or reject with validation error | Reported/rejected |

Import reports must list imported fields, ignored fields, unsupported fields, fields requiring user attention and semantic differences that can alter routing. Raw HAPP JSON is never persisted. No HAPP runtime engine, FakeDNS or DNS settings are added in Phase 6.

### 4.3 Mihomo and sing-box exclusion

D-41 and `analysis/22` §5 exclude Mihomo/Clash and sing-box permanently: no import, no Mihomo rule providers, no sing-box formats, no `.srs` support, no conversion adapters, no runtime dependencies and no future compatibility commitment. They may be used only as background research. A new external format requires a separate owner decision. The negative test scenarios 282/283 and static doc/code/package checks keep this boundary testable.

## 5. RoscomVPN data source and artifact verification

Inspected on 2026-12-21/22: `https://github.com/hydraponique/roscomvpn-geoip` (branch `master`), `https://github.com/hydraponique/roscomvpn-geosite` (`master`), `https://github.com/hydraponique/roscomvpn-routing` (`main`). The source selection is retained by D-42; no concrete compatibility defect was found that reopens it.

| Aspect | Verified evidence | Consequence / limitation |
|---|---|---|
| Canonical artifacts | `geoip.dat` and `geosite.dat`, native Xray/V2Ray `.dat`, plain files (no `.gz` variant needed) | Compatible with pinned Xray geodata loader; `.mrs`/`.srs` not used |
| Mutable release URLs | `https://github.com/hydraponique/roscomvpn-geoip/releases/latest/download/geoip.dat` and `https://github.com/hydraponique/roscomvpn-geosite/releases/latest/download/geosite.dat` | Suitable for native periodic updater; URLs can change content over time; no pinning guarantee from `latest` |
| Versioned release examples (2026-12-21) | GeoIP tag `202612211026`, `geoip.dat` ~436,390 bytes, SHA-256 `20d436f31cd67179053a97e8680336e661da2589c52e346e88026bcd36926286`; GeoSite tag `202612050716`, `geosite.dat` ~68,403 bytes, SHA-256 `e0677a9d…` | Versioned tags can be used as pinned URLs in special deployments; default remains canonical latest for native updates |
| CDN behavior | jsDelivr copy can lag latest (observed GeoIP mirror 417,362 bytes with different hash) | HAPP pinned jsDelivr links may not equal current release; importer reports provenance difference, does not fetch/convert |
| Categories (GeoIP) | Published categories limited to `direct`, `whitelist`, `private`; no standard `geoip:ru`/`google` categories | Validation must resolve categories against loaded `.dat`; assuming common names fails; profile using missing code/asset is invalid/refused |
| Categories (GeoSite) | Includes `category-ru`, `category-geoblock-ru`, `whitelist`, `private`, `youtube`, `telegram`, `github`, etc.; README naming can differ (`epic-games` vs actual `epicgames`; `origin` present in data) | Category catalog must be verified from actual artifact/test window, not README alone |
| Cadence | GeoIP workflow daily 03:10 UTC plus pushes; GeoSite rebuilds on push/manual (observed weeks apart); release tags `UTC YYYYMMDDHHMM` | `@every 24h` update is at least as frequent as GeoIP daily cadence and cheap for small files; no claim of daily GeoSite change |
| Integrity | `.sha256` sidecars exist for `geoip.dat`/`geosite.dat`, unsigned; no signature | Native Xray updater does not verify checksum/signature; no parallel verifier/downloader introduced; risk accepted/recorded |
| Licensing/provenance | GeoSite repository MIT (V2Ray lineage); GeoIP repository has no LICENSE in inspected source; routing repo has no declared LICENSE | Unverified licensing/provenance risk recorded, not silently claimed as cleared; source not reopened without concrete defect |
| HAPP references | HAPP profiles commonly use pinned jsDelivr URLs and may use other sources (e.g. `Loyalsoldier` default profile) | HAPP `Geoipurl`/`Geositeurl` are not guaranteed RoscomVPN; importer flags differences; product does not download from arbitrary HAPP URLs |
| Format conversion | Native `.dat` compatible; no converter needed | No conversion pipeline, no `.mrs`/`.srs`, no Mihomo/sing-box format |

## 6. Native Xray geodata updater audit (v26.11.9)

Inspected `app/geodata/*` and `infra/conf/geodata.go` at the pinned commit. Verified behavior:

- Config is top-level `geodata { cron, outbound, assets[{url,file}] }`. `cron` is parsed with `robfig/cron` v3 `ParseStandard`: standard five-field cron or `@every` with intervals >= 1 minute; schedule is configurable, not fixed in Xray. Initial normative product value is `@every 24h`; asset count limit is 100; assets are `.dat` files only and must already exist as regular files in the asset directory (`ResolveAsset`); missing initial files/startup are fatal. There is **no immediate startup run** (first run at first scheduled instant) and **no missed-schedule catch-up**. `SkipIfStillRunning` prevents concurrent update runs.
- Download uses Xray's HTTPS HTTP/2-over-uTLS client; the JSON builder restricts URLs to HTTPS; redirects are followed up to the source limit (≤20). There is no host allowlist, no checksum/hash/signature/content-type/protobuf validation at download, and a 256 MiB post-decompression cap; gzip magic detection exists. No retry loop beyond native behavior.
- `outbound` empty uses normal routing/default (which can depend on the first/default outbound); a nonexistent named outbound fails asynchronously and logs. Product sets `outbound: "direct"` (existing direct outbound) for deterministic non-tunnel download. File paths are `/usr/share/xray/geoip.dat` and `/usr/share/xray/geosite.dat`.
- Replacement uses same-directory temp `.dat.*.tmp` and `.bak` files; sequential download/swap/reload; rollback on reload error; reload order is `IPReg.Reload()` then `DomainReg.Reload()`. Per-registry swap is atomic, but the pair is **not atomic as a pair**: a failed second reload can leave new GeoIP matchers active while files roll back to the old pair. There is no fsync; hard kill mid-swap can leave a missing target or leftover temp/backup with no startup cleanup/recovery. Graceful close waits for the task.
- There is no status API, metrics or last-update result; logs are info/error only (info may be invisible at default warning level). VPN Manager can expose only observable file presence/size/mtime, configured schedule/URLs and sanitized observed error logs; it must never fabricate update success or pair atomicity.
- Updater works without Xray restart; affects new connections, not established connections. Memory docs warn about low-memory/GC per file; this is not a measured target guarantee.

Failure behavior matrix (source-verified boundaries; target execution remains scenario 286 where applicable):

| Case | Native behavior / limitation | Product handling |
|---|---|---|
| Timeout / connection failure / invalid URL | Download fails/logs; last-known-good files remain; no auto-retry loop | Report observable error only; no parallel downloader/retry daemon |
| Non-HTTPS URL | Rejected by config builder | Generator emits HTTPS RoscomVPN URLs only |
| Corrupted/incompatible file | No checksum/protobuf validation before swap; may swap then fail reload/config usage | Last-known-good reload rollback where native handles; risk of mixed state recorded; validation of actual artifact limited to startup/reload behavior |
| Partial update / failed reload | Sequential assets; GeoIP may reload while GeoSite fails; mixed in-memory versions possible; files roll back per native behavior | Accepted limitation D-44; no claim of atomic pair; operator-visible error/log |
| Missing initial files | Fatal at Xray startup | Preflight checks files exist; activation refused; initial installation must provide assets |
| Low storage/memory | Temp/backup need same-dir space; large/GC pressure may fail; no invented target numbers | Target gate scenario 286; refuse/record failure; no estimate from file size |
| Xray restart during update / hard kill | In-process task stops; temp/backup may remain; hard kill mid-swap can lose target; no startup cleanup | Document limitation; target scenario verifies recovery; no custom cleanup daemon |
| Extended stop / missed schedule | No catch-up; next run only after restart + next schedule | Document; no parallel scheduler |
| Xray down | No updater activity | Native only; no VPN Manager updater |

Ownership (D-43/D-44): RoscomVPN publishes; Xray downloads/replaces/reloads; VPN Manager configures supported URLs/schedule and exposes honest status/errors. No parallel downloader, updater daemon, cron job, conversion pipeline or data manager is introduced. The existing standard subscription auto-update `crond` path remains for subscriptions only and is unrelated to geodata.

## 7. AX3000T resource assessment (measured vs unverified)

Measured/existing evidence available in the repository:

- File sizes from actual RoscomVPN artifacts on 2026-12-21: `geoip.dat` ~436,390 B; `geosite.dat` ~68,403 B; total ~504,793 B (~493 KiB). These are **file sizes, not RAM**.
- Existing AX3000T baseline (Task 157, `analysis/157`): Xray RSS ~30.7–31.8 MB, `vpnmand` RSS ~18.5 MB, 8 threads, ~0.39 s CPU/268 s, load average 0.07–0.11, Observatory cycle ~300 s. This baseline did not run the geodata updater/reload and does not measure its peak.

Unverified/not tested on AX3000T (no estimate inferred from file size):

- Persistent overlay requirement for `/usr/share/xray/geoip.dat` + `geosite.dat` and free overhead for transient `.tmp`/`.bak` (at least one asset file duplicated during swap, plus possible leftovers after hard kill).
- Peak Xray/vpnmand RAM and CPU during HTTPS download, temp write, sequential swap and GeoIP/GeoSite reload; GC behavior under low memory; reload wall time and impact on new connections; behavior of established connections; packet loss/CPU on live traffic.
- Actual low-memory/low-storage failure behavior, hard-kill mid-swap recovery, corrupt/missing file startup failure, and Xray restart/missed-schedule behavior under router conditions.
- RoscomVPN GitHub/CDN reachability from the target network and via `direct` outbound; actual category catalog loaded on target.

Bounded future AX3000T test procedure and acceptance criteria are defined by scenario 286: authorized window only; preflight record artifact hashes/sizes, overlay/tmp free space, current Xray/vpnmand RSS/CPU; run native update/reload with a temporary controlled interval; sample peak RSS/CPU and reload time; test new vs established TCP/allowlisted UDP and live traffic; test low storage/memory conditions safely; restart/kill during update; extended stop/missed schedule; corrupt/missing file startup; verify last-known-good/limitations; no router/package/sysctl change outside the approved window. Acceptance requires recorded values, no silent corruption/loss beyond documented native limits, safe refusal or explicit failure when storage/memory/build cannot support the updater, and no invented PASS based on host/source evidence. This task performed no router tests or modifications.

## 8. DNS boundary, TPROXY and Policy Manager reconciliation

- D-32 is unchanged: Policy Manager owns the effective `DIRECT`/`PROXY` class, reason, policy generation, profile/rule and separate fallback/engine/WAN facts. DNS Manager consumes that result through `Decide(Context="dns")`; the DNS context excludes the UDP allowlist; DNS Manager must not duplicate the classifier or write nftables/fwmarks/`ip rule`/routes; DNS interception requests use the typed Policy Manager interface. Phase 6 adds no DNS interception, DNS daemon/DoH client, DNS package, DNS-specific ubus methods, FakeDNS or DNS filtering. Phase 7 owns upstream selection, interception, cache, bootstrap, DNS fallback/health/diagnostics/API/model and approved DoH/DoT scope.
- Phase 6 TPROXY architecture is preserved: separate `inet vpnmanager` table, no `inet fw4` modification, no general OUTPUT interception, LAN-client traffic only, router-originated traffic defaults DIRECT, Always DIRECT highest client-policy priority, TCP Follow routing intercepted, UDP default DIRECT with explicit allowlist only, DNS excluded from Phase 6 interception, Xray upstream/QUIC/Hysteria2 and Observatory probes excluded, IPv6 excluded.
- D-22…D-33 are preserved: `direct_on_failure` applies only to approved engine/all-unavailable/manual-stop/boot-restoration situations; Policy Manager failure never authorizes DIRECT; failed rollback produces `DEGRADED/POLICY_EMERGENCY`; no automatic Xray restart; no global sysctl/Flow Offload changes; unsafe/unknown TPROXY conditions refuse activation; only affected existing flows may be terminated; no global conntrack flush.
- D-39 adds per-rule BLOCK at L3 but does not alter L1/L2 precedence: Always DIRECT remains DIRECT even against a BLOCK rule; non-allowlisted UDP never reaches profile rules. BLOCK maps only to `blackhole` and is not Quick Block, a blocklist or P4 User BLOCK.
- Target-only gates `TV-01`…`TV-05` remain NOT TESTED. Unsafe/unknown conditions must refuse activation; source inspection and host tests are not target PASS.

## 9. Documentation reconciliation matrix

| Document | Task 187 changes | Consistency result |
|---|---|---|
| `AGENTS.md` | P6-01 closed; RoutingService method/security boundary; routing model/HAPP/Mihomo/sing-box; RoscomVPN/native updater | Aligned with D-34…D-45; no P6-01 blocker wording remains |
| `ROADMAP.md` | Phase 6 work/exclusions/dependency/exit gate updated; P6-01 closed; REQ-205/206 mandatory; scenarios 233–291 | Aligned; Phase 6 still not implemented/accepted |
| `analysis/00-README.md` | Dated Task 187 status; reports 192/193; previous 191 verdict preserved historically | Aligned; historical note retained |
| `analysis/10` | §16.2/§16.3 updated; §16.9 RoutingService/override lifecycle; §16.10 routing model/HAPP; §16.11 RoscomVPN/native updater/resource | Aligned; source facts and limitations |
| `analysis/11` | Xray Manager geodata/ownership; Profile Manager normalized model/HAPP; §10 controller/override cleanup/security | Aligned; no P6-01 blocker |
| `analysis/12` | Selection lifecycle; `profiles.preview_import`; normalized schema/HAPP/geodata status; two approved API services; exposure wording | Aligned; additive `preview_import` contract explicitly Phase 6/not implemented |
| `analysis/13` | Runtime-only override/preferences; Phase 6 profile schema; §4.5 normalized model/HAPP/geodata; BLOCK supersedes old no-blocking note; §4.6 state.json | Aligned; legacy v1 preserved and deterministic migration defined |
| `analysis/14` | D-34…D-45; D-29…D-31 status/relationship text preserves history | Aligned; supersession explicit |
| `analysis/17` | REQ-133/168 updated; REQ-205/206 unblocked with cleanup; REQ-215…REQ-230 added; counts updated (137 active) | Aligned; all new scenarios traced |
| `analysis/18` | L3/L4, profile order, selection cleanup, fallback, observability updated | Aligned; historical U9 mechanism retained as superseded |
| `analysis/20` | Phase 6 note; override cleanup §4.4; no-server §5; geodata §5.1; api service/§11 updated | Aligned; target checks NOT TESTED |
| `analysis/21` | P6-01 closed in §6/§13.6; API service row; §13.7 technical items; acceptance criteria | Aligned; unresolved target values remain explicit |
| `analysis/22` | v1 scope rows; BLOCK distinction; P6 closure; HAPP/Mihomo/sing-box/parallel updater exclusions | Aligned; historical thresholds wording superseded |
| `analysis/23` | Scenarios 257–261 updated; 263 typo fixed; 274–291 added; target/host separation | Aligned; existing IDs preserved, none renumbered/deleted |
| `analysis/52` | Responsibility table; Observatory/RoutingService/gRPC; observability; §10.8 geodata runtime; phase status | Aligned |
| `analysis/191` | Not rewritten | Historical BLOCKED verdict preserved |
| `analysis/192`/`193` | New audit and completion reports | Current task deliverables |

## 10. Independent audit findings on the Task 187 changes

| ID | Severity | Affected file/section | Finding and evidence | Required correction | Resolution status |
|---|---|---|---|---|---|
| **M-01** | Major | `analysis/10` §16.10; `analysis/13` §4.5; `analysis/23` scenario 288; `analysis/14` D-39 initial wording | Initial Task 187 draft defined Global Proxy/Global Direct as modes with “no selective exceptions”. That contradicted existing Phase 4 profile semantics (`global_proxy` plus `lists`) and HAPP semantics where `GlobalProxy` sets the default but `DirectSites/ProxySites/BlockSites` exceptions still apply. Left unfixed, generated configs could discard exceptions or change traffic paths. | Redefine all modes over one compiled structure: Global Proxy default PROXY with optional ordered exceptions, Global Direct default DIRECT with optional exceptions, Selective explicit rules/default; presets never discard rules; update legacy migration and scenario 288. | **FIXED and re-audited**: wording corrected in 10/13/14/23; no remaining “no selective exceptions” statement |
| **M-02** | Major | `analysis/14` D-40; `analysis/13` §4.5; `analysis/21` §13.7; `analysis/23` scenario 282 | Initial draft described HAPP `RouteOrder` only as generic precedence/tokens and left absent-value behavior unspecified. Official HAPP docs/builder and `routing_generator` inspected on 2026-12-22 show `RouteOrder` is a dash-joined group string of `block`/`proxy`/`direct` (six permutations, repeats ignored, group covers Sites+Ip, first match wins), while the default profile omits it and secondary sources disagree on default. Without correction, import could flatten precedence or guess an order. | Record exact string/permutations/group semantics; preserve declared order; flag absent/unrecognized value for explicit attention/order instead of guessing; retain within-group provenance; report unsupported tokens. | **FIXED and re-audited**: exact semantics recorded; scenarios 282/279 require flag/reject, no silent flattening |
| **m-01** | Minor | `analysis/14` D-45; `analysis/10` §16.10; `analysis/17` REQ-222; `analysis/23` scenario 280; report 192 | Draft said `routeOnly: true` “where supported/applicable”. Pinned v26.11.9 source confirms the field exists and is effective; vague wording could let generation omit it. | State that generation sets `routeOnly: true` explicitly and records verified source semantics. | **FIXED**: wording normalized in all affected documents |
| **m-02** | Minor | `analysis/13` §4.5; `analysis/12` §3.5 | `profiles.preview_import` is a new Phase 6 contract method not present in current Phase 4 implementation; document clearly marks it not implemented and non-mutating. | Keep explicit “Phase 6 contract, not implemented” status; validate no current-code claim. | **ACCEPTED/FIXED as documentation boundary**: clearly labelled planned API contract; no implementation claim |
| **m-03** | Minor | `analysis/21` §13.7; `analysis/10` §16.11 | HAPP `RouteOrder` absent default cannot be conclusively established from official default profile plus secondary source disagreement; GeoIP license and RoscomVPN checksum sidecar are unsigned. | Record as accepted limitation/unverified; importer flags absent/unrecognized order; no checksum/license claim; no source reopening without concrete defect. | **ACCEPTED LIMITATION** with explicit rationale and no security/correctness claim beyond documented native behavior |

No Critical findings were identified. All Major findings M-01 and M-02 were fixed in `work` and re-checked; no unresolved Critical/Major finding remains.

### 10.1 Accepted risks and limitations

1. RoutingService service registration exposes all registered methods (including unapproved `AddRule`/`RemoveRule`) to any local process that can reach `127.0.0.1:<port>`; loopback is not process authorization/auth. VPN Manager itself calls only the two approved methods. This is an accepted D-34 risk; Xray has no per-method allowlist or authentication in this path.
2. Native geodata updater has no checksum/signature/content validation, sequential non-atomic asset pair reload (possible mixed in-memory versions on second-reload failure), no fsync, no status API/metrics/last-result, no immediate startup run/catch-up, info-log visibility limits, missing-initial-file fatality, and hard-kill mid-swap risk. No workaround downloader/verifier/patch is introduced (D-44).
3. RoscomVPN GeoIP/routing licensing/provenance is unverified; `.sha256` sidecars are unsigned; mutable `latest` URLs and CDN lag mean artifact content can change/lag. No source reopening without concrete defect (D-42).
4. HAPP `RouteOrder` absent default remains unasserted because official default profile omits it and public secondary sources disagree; importer flags it rather than guessing. HAPP DNS/FakeDNS/UseChunkFiles are excluded from Phase 6.
5. AX3000T geodata resource/restart/live-traffic behavior remains NOT TESTED; existing RSS baseline is not a peak-update measurement. Target gates TV-01…TV-05 remain NOT TESTED with safe refusal.
6. Early-boot leak risk (D-25), no automatic Xray restart (D-16/D-26), Policy Manager failure handling (D-23) and all previously accepted risks are unchanged.

### 10.2 Unresolved technical questions (non-blocking, explicit)

- AX3000T measured peak RAM/CPU/storage/reload time/live-traffic impact and hard-kill recovery for the native geodata updater (scenario 286).
- Exact RoscomVPN category contents on the target artifact build and target reachability/content integrity under actual router conditions; no checksum mechanism native to Xray.
- Exact HAPP absence-default behavior if a future implementation chooses to import profiles without `RouteOrder`; current normative handling is to flag and require explicit order.
- Target availability/behavior of the compiled Xray build's `RoutingService` and geodata updater (source has them; built binary target verification remains a technical check).
- TV-01…TV-05 target checks remain pending; no target PASS claimed.

## 11. Audit conclusion

Task 187 documentation changes reconcile the Phase 6 architecture, routing model, RoutingService security/lifecycle, HAPP boundary, RoscomVPN source/native updater ownership, DNS boundary and TPROXY/Policy constraints. The three prior audit findings are closed; Task 187's own Major findings were fixed and re-audited; no unresolved Critical/Major finding remains. The result is ready for owner review and a subsequent explicit implementation authorization, with the accepted limitations and target gates above. Phase 6 is **not** implemented, target-verified or accepted by this report.
