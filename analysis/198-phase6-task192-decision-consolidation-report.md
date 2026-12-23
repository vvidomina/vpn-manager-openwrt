# Task 192 — Phase 6 Decision Consolidation and Documentation Corrections

**Date:** 2026-12-22
**Historical status note (Task 194/195, 2026-12-23):** this report records the Task 192 state at its time of writing. D-47 (Option B) and D-53 (Option A) are now CLOSED; D-48 is CLOSED for bundling (not approved) and only the initial-provisioning method remains an owner decision. Earlier open-decision wording, and the licensing/EULA evidence recorded below, are historical evidence only; they are not active requirements or unresolved legal blockers.
**Scope:** documentation and source verification only. No code, package, router or network changes.
**Branch:** `work` (HEAD `738993e` before this task). Protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` preserved.

## 1. P6-02 / D-47 — manual preferred server and unavailable backup

**Selected option for v1: Option B.**

**Xray v26.11.9 evidence (pinned commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`):**
- `app/router/balancing.go` `Balancer.PickOutbound`: when `b.override.Get()` is non-empty, `tag = o` and no liveness check is performed; the override is returned even if that server is dead. When the override is empty, the native strategy filters candidates by Observatory `Alive` (single observation; unobserved candidates treated as alive).
- `app/router/balancing_override.go`: `override` is a `sync.RWMutex`-guarded string (`target string`). `Put`/`Get`/`Clear` only. No health awareness, no timer, no automatic replacement.
- `app/router/command/command.go` `OverrideBalancerTarget`/`GetBalancerInfo`: `SetOverrideTarget(tag, target)` stores the string; `GetBalancerInfo` returns `Override.Target` and `PrincipleTarget.Tag`, with no liveness or timestamps.
- Native strategies (`random`, `roundRobin`, `leastPing`, `leastLoad`) consult Observatory only; none implements preferred-server backup/return.

**Why Option A is not natively achievable under the approved constraints:** automatic backup/return requires a manager-side controller that reads Observatory status and calls `OverrideBalancerTarget` on availability changes. That is a custom health controller/timer, which D-46 forbids. The two approved RPC methods expose no liveness or timestamps, so the manager cannot detect P/B unavailability without a custom controller. This is not a subjective difficulty judgment; the exact missing native capability is health-aware automatic override replacement and recovery.

**V1 behavior:** manual mode is a runtime override set and cleared by explicit user action; cleaned on server removal, subscription change, config apply and Xray restart. An override to an unavailable server can bypass `fallbackTag` until the user clears it. Automatic backup/return and the no-unavailable-override guarantee move to the post-v1 TODO list.

**Canonical location:** `analysis/14` §1.14 D-47 (amended) and §1.15.

## 2. P6-03 / D-48 — initial GeoIP/GeoSite `.dat` distribution

**Licensing conclusion: bundling the initial `.dat` files in the VPN Manager package is not approved.**

**Evidence:**
- `hydraponique/roscomvpn-geoip` (commit `4f524cff7da1a52312d7cf78ff12bc0d4bdfb3b4`, 2026-12-21): no `LICENSE` file. README lists data sources including GeoLite2 (MaxMind, CC BY-SA 4.0), IPinfo, DB-IP, Re:filter, Antifilter, CDN-RuleSet, russia-whitelist and others. GeoLite2 CC BY-SA 4.0 requires attribution and share-alike for derivative databases; the repository grants no redistribution permission.
- `hydraponique/roscomvpn-geosite` (commit `aa059fc6ac00fa381d474896c7e959873d9bdc59`, 2026-11-25): MIT License, Copyright (c) 2018-2019 V2Ray, covering the compiler/output format. Categories mix manually curated and third-party domain data; provenance is not fully established.
- `hydraponique/roscomvpn-routing` (commit `f0fad01b4bc00a2a1b80644db1c3aa1c117f8c40`, 2026-12-22): no declared license; used only as routing reference/input, not bundled.

**Decision:** the package-shipped seed option is eliminated. Initial provisioning remains an owner decision between (1) explicit operator/manual placement or (3) a separately approved one-time bootstrap downloader outside Xray (which itself requires legal clearance). The native Xray updater remains the only download/update mechanism once files exist. No workaround is implemented.

**Canonical location:** `analysis/14` §1.14 D-42 (amended) and D-48 (amended), §1.15.

## 3. P6-04 / D-53 — router-global DNS policy

**Selected option: Option A (owner-approved).**

Phase 6 does not implement router-global DNS policy, DNS interception or DNS redirection for router-originated traffic. Router-originated traffic remains DIRECT. Phase 6 provides the stable effective client routing-class contract (`DIRECT` / `PROXY`) required by Phase 7. DNS Manager in Phase 7 owns DNS policy and DNS runtime behavior and uses the approved Policy Manager integration interface (`RequestInterception`) for any required interception. No temporary DNS mechanisms, duplicate DNS ownership or unnecessary dependencies are introduced in Phase 6. Option B (reconsider architecture with custom Xray DNS context propagation or a client-aware DNS subsystem) is not selected. The Phase 6 / Phase 7 DNS integration contract is closed at the architecture level; Phase 7 implementation remains a separate authorized task.

**Canonical location:** `analysis/14` §1.14 D-53 (amended) and §1.15.

## 4. Minor finding

Minor finding **m-03** from `analysis/192` ("GeoIP license and RoscomVPN checksum sidecar are unsigned") is resolved for licensing: bundling is not approved (see §2). The unsigned checksum sidecar remains an accepted limitation. No other open Minor finding remains.

## 5. Files changed

- `analysis/14-stage2-decisions.md` — D-35/D-42/D-47/D-48/D-53 amended; §1.15 added.
- `AGENTS.md` — D-47/D-48/D-53 wording updated.
- `ROADMAP.md` — Phase 6 outcomes and exit gate updated.
- `analysis/00-README.md` — Task 192 status added.
- `analysis/10-stage2-architecture.md` — §16.9/§16.10/§16.11 updated.
- `analysis/11-stage2-component-contracts.md` — §3/§5/§10 updated.
- `analysis/17-requirements-matrix.md` — REQ-205/REQ-217/REQ-226/REQ-231/REQ-232 updated.
- `analysis/18-priority-model.md` — §7.4 and table rows updated.
- `analysis/20-state-machines.md` — §4.4 and §11 updated.
- `analysis/21-conflicts-risks-open-questions.md` — §13.7 rows updated.
- `analysis/22-scope-v1.md` — server selection and geodata rows updated.
- `analysis/23-test-plan.md` — scenarios 257/275/280/292 updated.
- `analysis/52-runtime-integration-plan.md` — geodata and DNS rows updated.
- `analysis/198-phase6-task192-decision-consolidation-report.md` — this report.

## 6. Validation

- `git diff --check` passed.
- No code, Go, Lua, shell, ACL, package, build, configuration or router changes.
- Protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` preserved.
- `main` not modified; all changes on `work`.

## 7. Remaining limitations / residual risks

- AX3000T geodata resource/restart behavior remains NOT TESTED (M-02/D-49).
- Manual override bypass limitation remains (D-47 Option B).
- Initial `.dat` provisioning is not implemented (D-48).
- Phase 7 DNS implementation remains a separate authorized task (D-53 Option A).

## 8. Final status

`READY FOR OWNER REVIEW`. Phase 6 is not implemented or accepted. Implementation remains not authorized.