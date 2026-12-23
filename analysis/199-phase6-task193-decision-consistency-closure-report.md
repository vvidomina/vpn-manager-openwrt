# Task 193 — Phase 6 Decision Consistency and Documentation Closure

**Date:** 2026-12-22
**Historical status note (Task 194/195, 2026-12-23):** this report records the Task 193 consistency pass. Its conclusion that no active contradictory wording remains was superseded by Task 194, which closed the remaining active P6-02/D-47, P6-04/D-53 and DQ-09 references and narrowed P6-03/D-48 to the initial-provisioning decision. The licensing/EULA evidence recorded below is historical evidence only; it is not an active requirement or unresolved legal blocker.
**Scope:** documentation and source verification only. No code, package, router or network changes.
**Branch:** `work` (HEAD `e164835` before this task).
**Pinned Xray:** `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`.
**Protected untracked files preserved:** `.wsl_tmp_config`, `task77-documentation-corrections.patch`.

## 1. Decisions preserved

- **D-47 / P6-02:** Option B for v1. Manual mode is a runtime override set and cleared by explicit user action; cleaned on server removal, subscription change, config apply and Xray restart. An unavailable forced override can bypass `fallbackTag` until cleared. Automatic backup/return and unavailable-override cleanup move to post-v1 TODO. No custom health manager/controller/timer.
- **D-48 / P6-03:** Bundling initial `.dat` files is not approved. Initial provisioning is manual placement or a separately approved bootstrap. Native Xray updater remains the only download/update mechanism once files exist.
- **D-53 / P6-04:** Option A. Phase 6 does not implement router-global DNS policy, DNS interception or DNS redirection for router-originated traffic. Router-originated traffic remains DIRECT. Phase 6 provides the stable effective client routing-class contract (`DIRECT` / `PROXY`) for Phase 7.

## 2. Source evidence

### 2.1 Xray v26.11.9 (pinned commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`)

- `app/router/balancing.go` `Balancer.PickOutbound`: non-empty override wins without liveness check; empty override falls to the native strategy; strategy empty then `fallbackTag`.
- `app/router/balancing_override.go`: `override` is a mutex-guarded string (`target string`); `Put`/`Get`/`Clear` only; no health awareness, timer or automatic replacement.
- `app/router/command/command.go`: `SetOverrideTarget` stores the string without validation; `GetBalancerInfo` returns `Override.Target` and `PrincipleTarget.Tag` with no liveness or timestamps; no dedicated clear RPC (empty target is the de-facto clear).
- Native strategies consult Observatory only; none implements preferred-server backup/return.

Conclusion: native Xray provides no health-aware automatic override replacement or recovery. Option A of D-47 requires a manager-side controller that D-46 forbids.

### 2.2 MaxMind GeoLite terms (authoritative)

- Source: MaxMind GeoLite End User License Agreement, updated 2026-02-12 (`https://www.maxmind.com/en/geolite2/eula`).
- The EULA incorporates CC BY-SA 4.0, the MaxMind Data Processing Addendum (DPA), Privacy Policy (PP) and Website Terms of Use (WT). The EULA controls in conflict, except personal data (DPA prevails); then priority DPA, PP, WT, CC.
- Section 3: copyrightable elements governed by CC BY-SA 4.0; attribution required ("This product includes GeoLite Data created by MaxMind, available from https://www.maxmind.com").
- Section 6.1: disclosure to a third party requires notifying MaxMind and obtaining prior written consent; the third party must be bound to the same or substantially similar duties; the discloser is responsible for third-party acts/omissions.
- Section 6.3: destroy old versions within 30 days of an updated release; destroy all data on termination.
- Commercial Redistribution License (`https://www.maxmind.com/en/geolite2-commercial-redistribution`): a separate paid annual per-product license that allows distributing GeoLite databases as part of a single product; requires holding downstream users to a EULA limiting use to internal purposes.

### 2.3 Upstream repositories

- `hydraponique/roscomvpn-geoip` commit `4f524cff7da1a52312d7cf78ff12bc0d4bdfb3b4` (2026-12-21): no LICENSE file; README lists sources including GeoLite2 (MaxMind, CC BY-SA 4.0), IPinfo, DB-IP, Re:filter, Antifilter, CDN-RuleSet, russia-whitelist and others. No redistribution permission granted.
- `hydraponique/roscomvpn-geosite` commit `aa059fc6ac00fa381d474896c7e959873d9bdc59` (2026-11-25): MIT License, Copyright (c) 2018-2019 V2Ray, for the compiler/output format; categories mix manually curated and third-party domain data; provenance not fully established.
- `hydraponique/roscomvpn-routing` commit `f0fad01b4bc00a2a1b80644db1c3aa1c117f8c40` (2026-12-22): no declared license.

### 2.4 Evidence classification

| Dataset / item | Classification |
|---|---|
| roscomvpn-geoip licensing | Partially verified (no LICENSE; GeoLite2 source identified, but derivative redistribution not established) |
| roscomvpn-geosite licensing | Partially verified (MIT for format; mixed data provenance not fully established) |
| roscomvpn-routing licensing | Missing / ambiguous (no declared license) |
| Unsigned `.sha256` sidecars | Accepted limitation |
| GeoLite EULA terms | Verified (authoritative MaxMind source, updated 2026-02-12) |
| Commercial Redistribution License | Verified (authoritative MaxMind source) |

## 3. Previous audit findings closure

| # | Finding | Resolution |
|---|---|---|
| 1 | D-35/D-47 normative contradiction | D-35 marked superseded in part by D-46/D-47 (Task 188/192); automatic backup/return contract replaced by native selection semantics and Option B; source-confirmed clear operation, restart-loss and deletion cleanup remain valid. |
| 2 | D-47 internal contradiction concerning unavailable override and `fallbackTag` | Removed the contradictory sentence "No unavailable forced target may bypass native fallback" from D-47 and replaced with the documented Option B limitation. REQ-217 corrected: an unavailable forced target can bypass native `fallbackTag` until the user clears it. |
| 3 | Stale DNS contract status in architecture documentation | `analysis/10` §16.10 and `analysis/21` DQ-01 row updated to state the complete DNS integration contract is closed by D-53 Option A (Task 192). |
| 4 | Incomplete GeoLite licensing rationale | Refined D-42, `analysis/10` §16.11 and `analysis/21` §13.7 with precise MaxMind EULA terms (attribution, third-party disclosure consent, 30-day destruction, commercial redistribution license) and evidence classification. |
| 5 | Stale geodata licensing/provenance status wording | Updated wording in `analysis/10`, `analysis/21` and related rows to distinguish verified facts from unresolved redistribution rights. |

## 4. Files changed

- `analysis/10-stage2-architecture.md` — DNS contract status (§16.10); GeoIP licensing wording (§16.11).
- `analysis/12-stage2-ubus-api.md` — D-47 wording in RoutingService section.
- `analysis/13-stage2-data-models.md` — D-47 wording in two places.
- `analysis/14-stage2-decisions.md` — D-35 status superseded; D-42 licensing precision; D-47 internal contradiction fix; D-48 EULA precision.
- `analysis/17-requirements-matrix.md` — REQ-133 (two rows) and REQ-217 wording.
- `analysis/21-conflicts-risks-open-questions.md` — D-48 wording; DQ-01 row; RoscomVPN licensing wording.
- `analysis/22-scope-v1.md` — D-48 wording.
- `analysis/23-test-plan.md` — scenarios 281 and 284 wording.
- `analysis/00-README.md` — Task 193 status added.
- `analysis/199-phase6-task193-decision-consistency-closure-report.md` — this report.

## 5. Validation

- `git diff --check` passed.
- No code, Go, Lua, shell, ACL, package, build, configuration or router changes.
- Protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` preserved.
- `main` not modified; all changes on `work`.
- Traceability search confirms no active contradictory wording for D-47/D-48/D-53 remains in normative documents (historical task-status notes intentionally retained).

## 6. Accepted residual risks

- AX3000T geodata resource/restart/live-traffic behavior remains NOT TESTED (M-02/D-49).
- Manual override bypass limitation remains (D-47 Option B).
- Initial `.dat` provisioning is not implemented (D-48).
- Phase 7 DNS implementation remains a separate authorized task (D-53 Option A).
- Unsigned checksum sidecars remain an accepted limitation.
- GeoSite mixed data provenance remains not fully established.

## 7. Final status

`READY FOR OWNER REVIEW`. Phase 6 is not implemented or accepted. Implementation remains not authorized. No unresolved Critical or Major findings.