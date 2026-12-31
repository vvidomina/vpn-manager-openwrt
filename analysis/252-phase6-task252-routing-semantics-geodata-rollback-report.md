# Task 252 — Correct Phase 6 Routing Semantics, GeoData Bootstrap and Profile Apply Rollback Report

Date: 2026-12-31
Status: implementation and host verification complete for the safe, independent corrections; M-01 and M-02 still require owner decisions before the complete findings can be marked fixed. No router operation, installation, build, hardware test or independent audit was performed. Phase 6 remains NOT ACCEPTED until the owner accepts it.

## 1. Baseline and changed commits

- Repository: `vvidomina/vpn-manager-openwrt`; branch: `work`; base commit: `f90e3f2773075b444cc3de856a365964780c6663` (`docs: record Phase 6 routing engine and GeoData implementation report`).
- Code/test commit: `be31d2140d6df1efec2e3553e1fc69bb1ffe14e2` (`fix: correct routing AND, HAPP GeoData pending status and profile apply rollback`).
- This report and the directly affected decision/ROADMAP notes are in the documentation commit that contains this file, immediately after `be31d2140d6df1efec2e3553e1fc69bb1ffe14e2`.
- `main` remains `4ce3471c5468049f7b92ef388629e0520783b4af`; `AGENTS.md` and `tools/build-test.sh` were not changed. No reset, rebase, amend or force-push was used.
- Changed files:
  - `internal/profiles/model.go`: exact-domain + domain-suffix AND reduction; remaining genuinely unrepresentable cross-family combinations stay rejected.
  - `internal/profiles/profiles_test.go`: exact+suffix intersection and empty-intersection tests; rejection tests for exact+GeoSite, suffix+GeoSite and IP+GeoIP.
  - `internal/xray/compiler_test.go`: generated Xray configuration test for exact+suffix intersection, port AND and action preservation.
  - `internal/api/profiles.go`: field-level failed-Apply candidate rollback; HAPP pending-GeoData result reporting.
  - `internal/api/profile_apply_test.go`: deterministic concurrent candidate edit + failed Apply + later unrelated Apply regression test.
  - `internal/api/profiles_strict_test.go`: HAPP canonical source pending/available GeoData, apply-blocking and local-import tests.
  - `luci/htdocs/luci-static/resources/view/vpnmanager/profiles.js`: warning and pending diagnostics instead of plain HAPP success when GeoData is unavailable.
  - `tools/luci/check-routing-editor.js`: checks pending GeoData warning and diagnostics.

## 2. M-01 — routing semantics

### What is corrected and verified

- **Exact domain AND domain suffix** is exactly representable. The set of matching hosts is finite: it is the exact domains in the rule that equal a suffix or end with `.<suffix>` (case-insensitive). `Profile.Compile` now reduces such a rule to those exact domains and removes the suffix group. If the intersection is empty, the rule can never match and is omitted from the compiled rule set; this preserves first-match behavior. Ports and other permitted condition groups remain on the same rule and stay ANDed by Xray. This is not splitting into ordered rules and does not change OR within a group.
- Tests verify a matching subset, an empty intersection, case-insensitive suffix matching, preserved port/action, and generated Xray `full:` entries only (no `domain:` suffix matcher).
- Multiple values within one condition group remain OR; different Xray condition fields (`domain`, `ip`, `port`, `network`) remain AND; top-to-bottom first-match order and explicit default action are unchanged.

### Pinned Xray evidence

Exact upstream tag: `XTLS/Xray-core` `v26.11.9` (approved pinned version; D-15).

- `infra/conf/router.go`, `RawFieldRule` and `parseFieldRule`: one `domain` field and one `ip` field per rule. Each is parsed into one `rule.Domain` list or one `rule.Ip` list; there is no per-rule second domain matcher or second IP matcher.
- `common/geodata/rule_parser.go`, `ParseDomainRules`: `full:`, `domain:`, `geosite:` and `ext:` entries all parse into the same `[]*DomainRule` list. `ParseIPRules` similarly puts IPv4/CIDR and GeoIP entries into the same `[]*IPRule` list.
- `common/geodata/domain_matcher.go`, `BuildMatcher` / `MatchAny`: one matcher is built over the whole domain rule list; any matching entry makes the matcher true. `app/router/condition.go`, `DomainMatcher.Apply`, calls this `MatchAny`; `IPMatcher` calls its own `AnyMatch` for the IP list.
- `app/router/config.go` builds one `DomainMatcher` for a rule's domain list and one `IPMatcher` for its IP list, then adds them as separate conditions to `ConditionChan`; `ConditionChan.Apply` requires all separate conditions, which gives AND across fields. It does not create two domain conditions or two IP conditions per rule.
- Therefore a flat Xray rule gives AND across fields but only OR within the domain list and OR within the IP list. Exact-domain + GeoSite, suffix + GeoSite, and IPv4/CIDR + GeoIP cannot be represented by one flat rule with the approved semantics.

Pinned binary execution was not possible on this host: the pinned binary at `/home/user/t220-sdk-backup/root/usr/bin/xray` is ELF ARM aarch64, the WSL2 host is x86_64, and `qemu-aarch64` is not installed; direct execution returned `Exec format error`. Evidence is from the exact `v26.11.9` source, not a runtime trace.

### Unresolved limitation and owner decision required

The complete approved AND semantics are **not** implemented for these combinations:

- Exact domain + GeoSite.
- Domain suffix + GeoSite.
- IPv4/CIDR + GeoIP.

They remain rejected with `CodeValidation`; they are never approximated, compiled as OR, or split into ordered rules. Smallest viable alternatives requiring owner approval:

1. Keep rejection as the supported Phase 6 model and document these combinations as unsupported (current behavior; no new mechanism).
2. Approve a compile-time expansion/intersection mechanism that reads GeoData categories and emits concrete rules. This needs a new conversion/refresh path because the native updater can change category contents at runtime, and is not currently approved.
3. Approve a fork, patch or custom routing engine that supports nested AND across matcher families. This conflicts with the approved upstream unmodified Xray requirement.

Splitting into separate first-match rules is not equivalent and is not proposed as a fix. Owner approval is needed before any alternative is implemented.

## 3. M-02 — HAPP and GeoData

### Exact source, pin and bootstrap facts

- Selected upstream and build pin: `XTLS/Xray-rules-dat`, release `20261230232635`, commit `0f8082e3b11bbe8ee65f26de86cbd2e0d510c983`.
- Packaged system assets: `geoip.dat` and `geosite.dat`, materialized under `<persistent-root>/geodata` with the existing pinned provenance and GPL-3.0/MIT/IPinfo attribution notices. They are shared system datasets, not HAPP RoscomVPN datasets.
- Exact Xray v26.11.9 source: `app/geodata/geodata.go`, `New`, loops over configured assets and calls `filesystem.ResolveAsset(asset.File)`, rejecting a missing or non-regular file. `Start` only starts the cron tasker; the first update runs at the scheduled instant, not immediately. `app/geodata/download.go`, `downloadOne`, resolves the existing target before creating a same-directory temp file. `infra/conf/geodata.go` validates URL/cron only.
- Therefore native Xray updates existing `.dat` files and cannot bootstrap a missing RoscomVPN `.dat`. The pinned XTLS system assets do not substitute for RoscomVPN `happ_geoip_<hash>.dat` / `happ_geosite_<hash>.dat` because source and category contents are different and substitution would change semantics.
- Canonical RoscomVPN GitHub/raw/jsDelivr URLs are recognized and registered as URL metadata per D-40; unknown third-party URLs still require confirmation. Registration is not installation.

### What was corrected

- HAPP import now returns `geodata_ready` and `geodata_pending` after saving the normalized profile. Each pending item identifies the dataset, source URL when known, reason (missing local `.dat`; URL metadata only; native updater cannot bootstrap) and next supported action (import a matching local `.dat` through GeoData).
- The LuCI HAPP result now shows a warning and pending diagnostics when any required dataset is unavailable; it no longer displays plain success. The profile can still be saved so the user can complete local import, but Apply remains blocked by `ValidateProfileReferences` until the dataset is locally available.
- Tests cover canonical-only registration without confirmation, unknown-third-party confirmation, URL-only metadata not reported available, Apply rejection while pending, local `.dat` availability after import, and re-import reporting ready only after the local file exists.
- Native updater behavior is unchanged: it lists only available local assets, uses `@every 24h`/`direct`, and remains the only update mechanism. No downloader, daemon, cron, forced-update API or conversion pipeline was added.

### Unresolved owner decision

HAPP import for canonical/unknown RoscomVPN source URLs still cannot obtain the missing RoscomVPN `.dat` through an approved mechanism. M-02 is **not** marked fixed. Remaining unavailable assets are the HAPP-referenced RoscomVPN GeoIP and/or GeoSite `.dat` files until the operator supplies matching local files.

Why: Xray v26.11.9 native updater requires an existing file; the latest owner decision pins XTLS/Xray-rules-dat for initial system data; downloading RoscomVPN files would require a new custom bootstrap/downloader or a separately approved seed, neither of which is authorized. Owner decision required:

1. Accept manual local `.dat` import as the supported workflow for HAPP RoscomVPN sources (current safe behavior with explicit pending status), or
2. Approve a specific one-time bootstrap mechanism/source policy, including its reproducibility, provenance, license notices and updater interaction, or
3. Approve a defined mapping of canonical RoscomVPN sources to a pinned shared dataset, only with verified category compatibility and source/license review.

## 4. M-03 — Apply rollback

- **Root cause:** `restoreStagedProfileCandidate` restored the entire previous `config.Config` candidate only when `CandidateRevision` still equaled the staged revision and `ActiveProfileID` equaled the rejected profile. A concurrent unrelated candidate save bumped the revision, so the restore returned without removing the rejected staged `active_profile_id`; a later unrelated Apply could publish it.
- **Correction:** The restore now re-reads the current candidate and saves only `ActiveProfileID = previous.ActiveProfileID` when the current candidate still selects the rejected profile, using the current `CandidateRevision` as the expected revision. It preserves every concurrent unrelated field. On `CodeConflict`, it re-reads and retries up to 8 times; persistent conflict returns an explicit rollback error. It never writes a stale full snapshot over a newer one.
- **Deterministic regression test:** `TestProfileApplyRollbackPreservesConcurrentCandidateEditAndLaterApply` stages profile activation, changes unrelated `DirectOnFail` in the candidate while the Apply transaction runs, causes the transaction to roll back, and verifies: rejected profile is no longer selected; `DirectOnFail` survives; confirmed active profile stays previous; candidate revision advances through stage, concurrent save and rollback; a later unrelated `config.apply` publishes the preserved candidate with the previous active profile and the concurrent setting. Existing successful Apply, submit-refusal, ordinary rollback and real Transaction Manager rollback tests still pass.

## 5. Verification

Environment: WSL2 Ubuntu 24.04, Go 1.27.5, Node v26.13.1 for LuCI checks on a copied tree under `C:/Windows/Temp/vpn-js-check` (Windows Node cannot run directly on the WSL UNC path). Pinned Xray binary is ARM aarch64 and cannot execute natively on the x86_64 WSL host.

Host commands and exact results:

- `go build ./...` — **PASS**.
- `go vet ./...` — **PASS**.
- `go test ./internal/profiles ./internal/geodata ./internal/happ ./internal/xray ./internal/api ./internal/txn -count=1` — **PASS** (all six packages `ok`).
- `go test ./... -count=1` — all packages PASS except the 3 known environment-dependent `cmd/vpnmand` tests: `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown`. They fail in this unprivileged WSL environment because Policy Manager preflight cannot read nftables, `br-lan` is absent, and br_netfilter/Flow Offload state is unknown. These are the same failures reproduced against clean baseline `79f524e` in Task 251; `cmd/vpnmand` was not changed by Task 252.
- `node --check luci/htdocs/luci-static/resources/view/vpnmanager/profiles.js` — **PASS**.
- LuCI checks `check-config-candidate`, `check-datetime`, `check-devices`, `check-logs`, `check-profile-state`, `check-profiles-assign`, `check-routing-editor`, `check-rpc-contract`, `check-rpc-errors`, `check-ui-hygiene` — **PASS**. `check-routing-editor` now verifies the pending-GeoData warning and pending diagnostics.
- `check-artifacts` — **2 pre-existing baseline failures** (`Test Build allowlist is readable`, `Test Build target mapping is readable`), because unchanged `tools/build-test.sh`/`tools/lib/common.sh` lack the `testbuild_sources()`/`testbuild_target_for()` functions expected by the unchanged check; all other artifact checks pass.
- `git diff --check` — **PASS**; candidate/staged diff inspected for secrets before commit.

Statuses:

- **Host-tested:** yes for exact+suffix reduction, HAPP pending reporting and M-03 rollback, by the focused Go and Node checks above.
- **Built:** no. The ARM64 Test Build workflow was not run because M-01 and M-02 contain unresolved owner decisions; no build script or artifact was changed.
- **Pinned-Xray runtime validation:** not possible on this x86_64 host with the ARM64 pinned binary; source evidence only.
- **Independently audited:** not performed.
- **Hardware-tested:** not performed; no router operation, installation, activation, service restart, UCI/firewall/routing/DNS change or traffic test.

## 6. Requirements and limitations

- M-03 is corrected for the rejected-profile candidate rollback race, with unrelated concurrent candidate fields preserved and stale snapshots not restored.
- M-01 is corrected only for exact-domain + domain-suffix AND, which reduces exactly to finite exact domains. Exact+GeoSite, suffix+GeoSite and IPv4/CIDR+GeoIP remain unresolved and rejected; full approved AND semantics are not yet implemented for those combinations.
- M-02 is corrected only at the reporting/UI boundary: URL registration is no longer presented as installed/ready data, and pending status with next action is explicit. Missing RoscomVPN `.dat` bootstrap remains unresolved and requires an owner decision. Do not treat M-02 as fixed.
- The pinned Xray ARM64 binary was not executed; no target runtime validation was performed. No browser view of the LuCI editor was performed; only the Node stub check ran.
- No Test Build was produced; no new build evidence is claimed.

## 7. Final status

- **Implemented:** exact-domain + suffix AND reduction; HAPP pending-GeoData reporting/UI and tests; field-level failed-Apply candidate rollback with concurrent-edit preservation and deterministic test. **Not fully implemented:** M-01 remaining cross-family AND combinations; M-02 RoscomVPN missing-asset bootstrap.
- **Host-tested:** yes for the implemented changes (focused Go suites, `go build ./...`, `go vet ./...`, LuCI checks); full Go suite has the listed known environment-only failures; artifact check has the listed pre-existing baseline failures.
- **Built:** false (ARM64 Test Build not run because owner decisions remain unresolved).
- **Independently audited:** false.
- **Hardware-tested:** false.
- **Owner-accepted:** false. Phase 6 remains NOT ACCEPTED. Owner decision is required for the remaining M-01 combinations and the M-02 RoscomVPN GeoData bootstrap workflow before this task can be considered complete.
