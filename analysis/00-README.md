# VPN Manager for OpenWrt — Internal Project Overview

Authoritative internal navigation, current status and document ownership map.
Detailed specifications are not duplicated here; follow the links.

| Parameter | Value |
|---|---|
| Date of this revision | 2026-12-21 (Phase 5 Device Manager **ACCEPTED BY OWNER** on 21.12.2026 in Task 181; target verification is recorded in `analysis/180`; controlled mutation/audit, v1 migration, non-root accounts and live empty-database checks remain accepted residual verification risks, not reclassified as PASS; owner decision D-21 removes Temporary DIRECT completely; Phase 5 acceptance does not imply overall product release readiness or acceptance of later phases) |
| Permanent branch | `main` |
| Task 104 starting baseline | `bd3e234fab3ff1f13c769715701a758dac280164` (Task 103/E-05 merge; `main` before the Phase 3 merge) |
| Current `main` | Phase 3 merge `--no-ff` `c57e1d524a23e6af20a46ab0da4a0a238f2afc3c`, then the post-merge metadata commit `b0af12e06539d38d0e60086fd912902e1cb1464b` and a one-line follow-up; Phase 4 acceptance merge by Task 169 fast-forwards `main` to the accepted `work` commit (see `analysis/173`, final refs verified on push) |
| Task 104 implementation head | `33edbc8ab473dae8b3118f737e45dd74963d2219` (final code and test head); the final pre-merge documentation commit is `c6da67521b15c85653d72368332a7cbcc9b41dff`; the post-merge metadata commit is the last documentation-only commit on `main` |
| Working branch | `work` contains the 2026-12-20 Phase 5 specification and the 2026-12-21 Phase 5 Device Manager implementation, documentation, host tests, target verification fixes and Reports 177–180, committed on `work` (implementation corrections `a927b29`; target quoting `0ef1b8a`, `9d44e21`; LAN-scope fix `587e274`; Devices UI fix `5a92ce4`; final report commit on `work`). `main` was at the accepted Phase 4 commit `2721d068f1c93a2056fdc319aedc0c709590647f` before Task 181; Task 181 records owner acceptance of Phase 5 and merges the accepted `work` into `main` with history preserved (`--no-ff`, `analysis/14` §1.9). Earlier tasks remain recorded in Reports 105–176 and the report index |
| Product stage | Phase 2, Phase 3 and Phase 4 are accepted and merged. Phase 4 was accepted by the owner on 20.12.2026 with the accepted external `apk-tools 3.0.5` limitation and merged into `main` by Task 169 (`analysis/14` §1.7, `analysis/141`, `analysis/173`); Phase 5 was not accepted at that stage and was accepted by the owner on 21.12.2026 in Task 181 (`analysis/14` §1.9); later phases are not accepted. The Phase 4 status text below records implementation history: Phase 4 was implemented and host-verified on `work` (Reports 105, 106); its readiness statements describe the state at the time of each task and are superseded by the Task 169 acceptance. The Task 109–111 isolated target run has criteria 1–6, 8 and 9 as PASS; criterion 7 is PARTIAL on the device. The Task 113 second audit fixed two Major defects and recorded READY FOR REAL-SERVER INTEGRATION TESTING. Task 114 added the complete installed-artifact inventory, the Phase 4 LuCI pages in the package and a host-proven install/remove lifecycle. Task 115 added the inventory regression test, preserved the autostart state on APK upgrade and replaced the ineffective `CONFLICTS` metadata with the apk-native `!xray-core` dependency, verified with SDK 25.12.6. The Test Build decision is READY FOR INSTALLED-ROUTER VALIDATION; the release APK decision is READY FOR RELEASE SDK VALIDATION. Task 116 added the WSL2 overnight integration-test runner (`tools/overnight/`, 77 host tests) and installed the current Test Build on the AX3000T with the authorized checks passing; the overnight real-server run is PENDING OWNER RUN; Task 122 added the read-only harness observation mode that removes the 116-M1 runner blocker, while the production inbound seam remains absent. Task 117 removed the installed Test Build and all VPN Manager data from the AX3000T, fixed the complete LuCI RPC response-contract defect in all four affected views and added the regression test that fails against the previous views; the corrected Test Build is built but not installed. Task 118 installed that build on the AX3000T, fixed the BusyBox `sort -o` installer defect (390 lifecycle checks), verified the procd lifecycle, all four views in an authenticated browser, the empty states and RPC error handling; one Major defect (`/server` without an ID is sent as ID `server`) and two Minor UI defects. Task 120 fixed all three findings, added regression tests that fail against the Task 118 views, and built the new Test Build `20261213T055101Z-4f97c67` (source `4f97c67`, 12 files, `build_sha256` `ef3f9960…`); it is host-tested. Task 121 installed that build on the AX3000T, preserved the application data, verified the procd lifecycle, authenticated RPC and all four pages in a real Chromium session, including the missing-ID routes and the daemon-unavailable state; no Critical, Major or Minor defect was found. The daemon is running in its pre-task state and Xray is stopped; the build remains installed. Task 119 validated a real tunnel through both servers assigned to `Default`: the applied configuration was copied to `/tmp/vpm119` with one loopback SOCKS inbound, passed `xray run -test`, ran under the existing `ProcessManager` harness, and carried HTTPS and a 1 709 616-byte payload with a matching SHA-256 through each server. Egress was `5.181.22.124` (Finland) versus WAN `178.66.70.101`, and the access log named the selected outbound tags; no DIRECT fallback. Data and settings are unchanged. Task 119 decision: PASS. Task 122 added an explicit `--process-mode harness` to the overnight runner: it verifies the E-05 state/PID files plus the live `/proc` command line, parent, configuration hash, ProcessManager lock, loopback listener owner and process set, and fails closed on stale or competing owners. The default `vpnmand` mode is unchanged; the suite is 98 host tests, OK; no router action or overnight run was performed. Task 122 decision: PASS for host implementation; Phase 4 was not yet accepted at that time (superseded by the Task 169 owner acceptance on 20.12.2026). Not merged to `main`. |
| Language | Repository-authored content is English; agent replies to the owner are Russian |

**Dated status notes.** The status paragraphs below preserve the state at the time of their task. **Current Phase 4 status (20.12.2026, Task 169): ACCEPTED BY OWNER** with the accepted external `apk-tools 3.0.5` limitation; C-11 remains historical FAIL and T-08/T-14 remain PARTIAL (`analysis/14` §1.7, `analysis/173`). **Current Phase 5 status (21.12.2026, Task 181): ACCEPTED BY OWNER** (`analysis/14` §1.9). Target verification is recorded in `analysis/180`; controlled mutation/audit, v1 migration, separate real non-root LuCI accounts and a genuinely empty live database remain accepted residual verification risks, not reclassified as PASS. Temporary DIRECT is removed completely by D-21 (`analysis/14` §1.8). Normative documents `analysis/10`–`14`, `16`, `17`, `18`, `20`–`23`, `52`, this overview and `ROADMAP.md` are reconciled; implementation report `analysis/177`, independent audit report `analysis/178`, verification/audit and target procedure `analysis/179`, target verification report `analysis/180`. Phase 5 acceptance does not imply overall product release readiness or acceptance of later phases.

**Phase 6 architecture and documentation closure (21.12.2026, documentation only; implementation NOT authorized).** Owner decisions D-22…D-33 (`analysis/14` §1.13) are incorporated into the Phase 6 architecture, component contracts, requirements REQ-196…REQ-214, priority model, state machines, open questions and scenarios 233–273. Policy Manager/transaction failure now preserves the last applied policy, never silently removes interception or switches to DIRECT, and failed rollback enters `DEGRADED/POLICY_EMERGENCY`; `direct_on_failure` applies only to engine/all-servers-unavailable/manual-stop/boot-restoration situations and not to Policy Manager failure. WAN_DOWN is separate and higher than VPN fallback. D-16 remains with no automatic restart/explicit recovery; configured DIRECT/block behavior follows D-22/D-26. Early boot before Manager policy is an accepted leak risk. The Phase 6→7 DNS contract is closed by D-32 (DQ-01 closed); DQ-02…DQ-08 remain Phase 7. TPROXY/firewall4/Flow Offload/br_netfilter and exact affected-flow termination remain target-only gates `TV-01`…`TV-05` with safe refusal. **Verdict: BLOCKED** pending owner decision P6-01 because Xray v26.11.9 cannot natively provide the approved D-29/D-30/D-31 server-selection behavior; the smallest alternative (controller in Xray Manager using `RoutingService`, adding it to `api.services`) changes an approved API/security boundary. Report: `analysis/191-phase6-architecture-and-documentation-closure-report.md`. No code, router, package, network or service change was made; Phase 6 is not implemented or accepted.

**Task 195 status (23.12.2026, documentation only; implementation NOT authorized).** Final documentation correction before Phase 6 implementation: removed the remaining non-technical rationale from the D-48 and Phase 6 active documentation while preserving the approved technical decisions (initial `.dat` files are not bundled; package-shipped seed is eliminated; Xray v26.11.9 cannot download missing initial assets; initial provisioning remains an open owner decision between manual placement and a separately approved bootstrap; no bootstrap downloader/helper/parallel updater is authorized; native Xray updater ownership and limitations are unchanged). Historical Task 192/193 reports retain their historical evidence and are clearly marked as historical. Report: `analysis/201-phase6-task195-final-documentation-correction-handoff-report.md`. **Verdict: READY FOR PHASE 6 IMPLEMENTATION.**

**Task 196 status (23.12.2026, first Phase 6 production slice; not merged, Phase 6 not complete).** Implemented the real IPv4 Policy Manager kernel backend and guarded TPROXY lifecycle (`Stage`, `Apply`, `Rollback`, `Remove`, `Status`) in `internal/policy`; `internal/xray` was not changed and `cmd/vpnmand` still registers `policy.NewStub()`. Host unit/command tests (`go test -count=1 ./internal/policy`, race, vet) and WSL2 network-namespace integration tests pass, including original-destination preservation, precedence, DNS/router exclusion, listener gating, stale/partial/rollback failures and foreign-resource refusal. AX3000T was inspected read-only only; packet/router tests are NOT TESTED because Flow Offload software+hardware and a flowtable are enabled, fw4 INPUT policy is drop, and no production Xray listener exists; no router mutation was performed. Production integration is blocked by the absent approved Xray transparent-listener/readiness contract; the smallest owner decision is to approve an Xray Manager-owned listener readiness contract. TV-01…TV-05 remain NOT TESTED on the target; `main` is unchanged and protected untracked files are preserved. Report: `analysis/202-phase6-task196-policy-manager-backend-implementation-report.md`. **Verdict: IMPLEMENTED/BUILD-VERIFIED/HOST-INTEGRATION-VERIFIED for the initial IPv4 backend slice; TARGET NOT TESTED; PHASE 6 NOT COMPLETE; PRODUCTION INTEGRATION BLOCKED.**

**Task 197 status (23.12.2026, corrective task on `work`; not merged, Phase 6 not complete).** Resolved the three Major Task 196 audit findings in `internal/policy`: M-01 fail-closed capability probes (only confirmed absence is absence; permission, I/O, malformed values and unreadable module/sysfs paths are errors); M-02 Rollback accepts only a generation successfully applied by this backend instance with matching recorded plan/Applied identity (staged-only, modified, substituted and inconsistent records are rejected without kernel mutation); M-03 post-Install Apply verification and read-only Status revalidate critical platform capabilities (`br_netfilter`, Flow Offload SW/HW, nftables flowtable, `br-lan`/`lo`, TPROXY module, fw4 INPUT). Focused host tests, full WSL2 suite, WSL2 race and all three existing WSL2 namespace tests pass. No AX3000T access or router configuration/runtime change was made; `TV-01`–`TV-05` remain NOT TESTED, production Xray listener readiness remains BLOCKED on the absent approved contract, and `main` is unchanged. Report: `analysis/203-phase6-task197-policy-manager-backend-audit-fixes.md`. **Verdict: IMPLEMENTED/BUILD-VERIFIED/HOST-INTEGRATION-VERIFIED with audit fixes; TARGET NOT TESTED; PHASE 6 NOT COMPLETE; PRODUCTION INTEGRATION BLOCKED.**

**Task 198 status (23.12.2026, corrective task on `work`; not merged, Phase 6 not complete).** Closed the two remaining Task 197 audit Major findings in `internal/policy`: recognized `option flow_offloading`/`flow_offloading_hw` directives now require one explicit valid boolean and fail closed on missing/empty/malformed values without becoming disabled; proven-applied history is bounded to the current and immediately previous successful generation (`maxAppliedHistory=2`), with expired generations rejected before kernel mutation and `Remove` clearing history. Host tests, full WSL2 suite, WSL2 race and all three WSL2 namespace tests pass. No AX3000T or Xray/router change; target tests remain NOT TESTED and production listener readiness remains BLOCKED. Report: `analysis/204-phase6-task198-policy-manager-capability-parsing-and-bounded-history.md`.

**Task 199 status (23.12.2026, read-only compatibility audit; not merged, Phase 6 not complete).** Exact-version AX3000T inventory and firewall4 source audit confirmed installed firewall4 `2025.03.17~b6e51575-r2` includes `/usr/share/nftables.d/chain-pre/input/*.nft` at the start of `inet fw4` `input` as the native admission extension; identified D-54 Flow Offload prerequisite implications and kept target activation NOT TESTED. Report: `analysis/205-phase6-task199-firewall4-tproxy-flow-offload-compatibility-audit.md`.

**Task 200 status (24.12.2026, Phase 6 TPROXY integration; not merged, Phase 6 not complete).** Implemented the production `vpnmand` integration of the real IPv4 Policy Manager backend through `policy.Coordinator` (removing `policy.NewStub()` from the lifecycle), the Xray Manager-owned fixed transparent inbound (`dokodemo-door`, `followRedirect`, TCP+UDP, `sockopt.tproxy`, wildcard IPv4 port `18081`) and structured readiness snapshot with `pidfd_open`/`pidfd_getfd` proof of process/config identity and TCP+UDP `IP_TRANSPARENT`, D-54 shared Flow Offload capability with separate Dashboard states/warning and server-side refusal, package-owned firewall4 `chain-prepend/input` admission, and fail-closed planned/unexpected lifecycle ordering. AX3000T: read-only inventory; under owner test-only authorization Flow Offload was `1/1` → `0/0` via UCI + `fw4 check`/`fw4 reload` (verified rendered/runtime flowtable absence, fw4 INPUT `policy drop` preserved, no conntrack flush) and restored to `1/1` with runtime flowtable restored; no policy remained active. New-build target activation/readiness/firewall4/packet tests are NOT TESTED because Task 200 §7 forbids package install/remove and the router runs the old build; `TV-01`/`TV-04`/`TV-05` remain NOT TESTED. `main` unchanged. Report: `analysis/206-phase6-task200-tproxy-integration-firewall4-readiness-ax3000t-validation.md`. **Verdict: IMPLEMENTED/HOST+WSL-NAMESPACE VERIFIED; TARGET ACTIVATION NOT TESTED; PHASE 6 NOT COMPLETE.**

**Task M-05 status (2026-12-26, connection-affinity policy application; not merged, Phase 6 not complete).** Owner-approved D-56 supersedes D-28 mandatory exact selective termination: policy changes apply immediately to new connections while established TCP/UDP connections retain their DIRECT/PROXY/BLOCK class until natural termination/conntrack expiry; no existing connection termination, global flush, automatic Xray restart or reboot. Implemented Policy Manager conntrack-mark class bits (`0x30000000`), saved-class precedence, retained TPROXY chains/routing in all modes, fail-closed BLOCK, preflight refusal of foreign `ct mark` rules/missing support, synchronous device-mode/UDP-policy reconciliation with rollback, and the approved pre-confirmation warning with Russian localization. Host tests, WSL2 isolated Linux namespace packet tests at exact code commit `1e5bababacb6bbeaa6c68dc6a600a15272eab09b` and ARM64 OpenWrt SDK/Go cross-build (artifact SHA-256 `a1032f50c611d0fefe98b7c7609131baa2bc4cb38e58b4fda65fcc5b459627c6`) are recorded in `analysis/m05-task-connection-affinity-report.md`. TV-05 is retired; AX3000T target packet/occupancy verification (`TV-06`) and target activation remain NOT TESTED; Phase 6 and the Pre-deployment Safety Gate remain incomplete; no router operations were performed. `main` and protected untracked files remain untouched.

**Task 262 status (2027-01-02, Xray Apply lifecycle and HAPP compatibility; implementation stage, router verification NOT DONE pending owner authorization).** Owner-approved revised D-56 replaces the old connection-affinity guarantee for routing-policy/profile Apply with a controlled full Xray process restart: the complete candidate is validated before disruption, one restart follows, readiness is verified before success is published, established connections may be interrupted, new connections after success use the new policy, and failure/recovery remains fail-closed for PROXY traffic. GeoData category matching now accepts unique case-insensitive matches (matching pinned Xray v26.11.9) without rewriting category spelling or silently substituting unavailable categories; API operation status no longer overwrites the operation state with transaction state. See `analysis/262-xray-apply-and-happ-compatibility-report.md`. Router scenarios remain NOT TESTED pending separate explicit authorization.

**Task M-05-Correction status (2026-12-26, C-01 policy reconciliation; not merged, Phase 6 not complete).** Corrected C-01: policy-dependent persisted mutations (`set_mode`, offline `delete`, UDP allowlist `config.set`) now read back authoritative persisted state, reconcile actual persisted policy, guard rollback against newer mutations, reconcile deletion without restoring records, expose additive desired/applied synchronization status and degrade Health while recovery/unknown/mismatch, and recover active unsynchronized policy on idempotent requests. D-56 semantics unchanged. Code commit `c879f10b53dcaa20b82a9777dfd52a40e5a86130` is host/WSL2/ARM64-build verified; target AX3000T remains NOT TESTED and no router operations were performed. Report: `analysis/m05-correction-c01-report.md`.

**Task 214 Stage B status (2026-12-27/28, AX3000T controlled Samsung routing verification; not merged, Phase 6 not complete).** Stage B PASS WITH LIMITATIONS. Fixed two confirmed target defects on `work`: `7fa71af` (owned fw4 admission rule wrongly flagged as foreign fwmark `0x1000` by policy Status) and `5c15cf6` (missing D-45 routeOnly sniffing on TPROXY inbound broke selective domain rules; added `sniffing` with `http/tls/quic`, `routeOnly:true`, invariant and compiler tests). Authorized `fw4 check`/`fw4 reload` activated the package admission rule; final Test Build `20261227T031657Z-5c15cf6` (`0.2.0-task214-fix1`, source `5c15cf6`, manifest SHA-256 `3e88bd9d…`, `build_sha256=9cd18151…`) installed with data preserved. Samsung-only target tests PASS for TCP TPROXY, UDP allowlist and default-DIRECT, DNS/router-local exclusion, TV-06 TCP class retention, C-01 UDP allowlist reconciliation, fail-closed and DIRECT fallback with no automatic restart, explicit recovery, disable, selective domain DIRECT + proxy catch-all after the sniffing fix, port-53 allowlist refusal and invalid device mode refusal. Final state: `vpnmand` running `DISABLED_BY_USER`, all 12 devices `follow`, built-in profiles only, settings baseline hash `a10ca2f9…`, no Xray/listener, no project table/IP-rule/route, authorized admission rule remains, Flow Offload absent/empty, no autostart, boot ID and `/etc/config` hashes unchanged, WAN/SSH/LuCI endpoint available, conntrack never flushed. D-06 Transaction Manager, D-54 target refusal variants, reboot/autostart, router-originated UDP, QUIC domain sniffing, authenticated LuCI re-check and Phase 7 DNS remain open; Stage B is not Phase 6 acceptance. Report: `analysis/225-phase6-task214-stageb-samsung-routing-verification.md`.

**Task 214 completion status (2026-12-28, host/WSL2/ARM64 closure; no router operation or commit/push; not merged, Phase 6 not complete).** Exact chat approval record supports target operations 1–10; authorization for corrected-build install/replacement is NOT VERIFIED from the available record (report §8.1). Added compiler tests for the current condition matrix/order/explicit catch-all/no `dns`, fixed empty-`domainStrategy` compiler validation (Defect 3; three values only; regression test), and added WSL2 namespace tests for LAN-to-LAN exclusion, router-originated TCP/UDP bypass, and UDP PROXY retention after allowlist removal. WSL2 static/full/race pass with three known environment baseline failures; ARM64 build passes. Assessment matrix, remaining target-only matrix, DIRECT conntrack residual and empty `assignments.json` assessment are in `analysis/225` §8; D-39 ordered model/per-rule BLOCK remain unsupported and Phase 6 is not accepted.

**Task 213 Stage A status (2026-12-26, AX3000T clean reinstallation and non-interception safety verification; not merged, Phase 6 not complete).** Offline Gate PASS with no new Critical/Major; Task202 failure chain verified in current source/tests; Test Build `20261226T221728Z-3660c1d` (`0.2.0-task213`) built from exact `work` HEAD `3660c1dacfe843512c8392082d2f98d0da568b4d` with pinned Xray and installed by existing Test Build installer (manifest `installed`, 17 hashes matched). Removed only verified `/etc/vpnmanager` and the four exact Task201–203 backups without exposing or restoring contents; no APK/autostart. `vpnmand` started once (PID `10555`) and remains ready with `DISABLED_BY_USER`/`intent=disabled`, 13 ubus objects, authenticated API/LuCI, SSH and ubus available; no Xray/listener, no project nft table/mark/IP-rule/route, no server credentials; firewall/nftables/routes/DNS/UCI/Flow Offload hashes unchanged; no reboot, conntrack flush, VPN traffic, interception activation or Samsung test. Current running `inet fw4` was not reloaded (prohibited), so policy status reports fail-closed `VM_ERR_CAPABILITY`/`recovery_required=true` until an authorized firewall reload/boot; no policy state exists. Stage A is safe for owner manual configuration while disabled; D-06/Transaction Manager, D-56 `TV-06` and target-only Phase 6 checks remain open. Report: `analysis/224-phase6-task213-clean-reinstall-stage-a.md`.

**Task 201 Stage B status (24.12.2026, AX3000T validation; not merged, Phase 6 not complete).** After the owner added a server and disabled Flow Offload, two pre-activation integration defects were fixed on `work` in `733e603` (policy wrapper hid the engine config API; saved UDP allowlist was not passed to Policy Manager) and a corrected Test Build (`20261224T130844Z-733e603`) was installed with data preserved. Target tests passed for Xray readiness gate, single TCP+UDP TPROXY inbound, active firewall4 admission, TCP/UDP TPROXY, original destination, fail-closed on Xray loss, Always DIRECT, DNS exclusion, UDP default/allowlist, router-originated TCP exclusion, disable/rollback/recovery/repeated cycles and LuCI active/disabled states. D-54 enabled/unknown refusal, readiness and admission refusal variants, router-originated UDP and unknown-state Dashboard handling remain **NOT TESTED** on target (host tests retained); an open Major D-22/D-26 `direct_on_failure=true` discrepancy needs owner decision. Final target state: disabled, no Xray/policy, all device modes restored, Flow Offload left disabled, UCI and settings hashes match baseline, WAN intact. Report: `analysis/207-phase6-task201-ax3000-clean-install-and-validation.md`. **Verdict: Stage A PASS; Stage B PASS WITH LIMITATIONS; Task 201 not accepted/not merged.**

**Task 201 Stage A status (24.12.2026, clean reinstallation on AX3000T; historical stage; not merged, Phase 6 not complete).** Backed up the previous Test Build configuration outside package directories, disabled/stopped the old service, removed the old Test Build and its identified residual directories/stale autoupdate crontab entry, and installed the Task 200 Test Build built from exact `c0e18ff633bdde4e30891ee05a86623a2a6d80ff` (build `20261224T124328Z-c0e18ff`, version `0.2.0-task200`, 17 files, arm64, pinned Xray hash matched). `vpnmand` started under procd (PID `8975`) without autostart enablement; 13 ubus objects registered; temporary-SID API and authenticated headless-browser Dashboard checks passed (state `DISABLED_BY_USER`, no Xray, honest Flow Offload `enabled/enabled` warning and manual instruction, no page/console/network errors). No server was added or old configuration restored; no policy/Xray/listener remains; Flow Offload stayed `1/1`; WAN/LAN connectivity and baseline UCI hashes intact; conntrack was not flushed. Stage B (readiness, D-54 target gate, active firewall4 admission, TCP/UDP packet path, lifecycle/recovery) is **NOT TESTED** pending the owner adding a server in LuCI and explicitly authorizing continuation. Report: `analysis/207-phase6-task201-ax3000-clean-install-and-validation.md`. **Verdict: Stage A PASS; Task 201 IN PROGRESS — mandatory owner pause; Stage B NOT TESTED.**

**Task 194 status (23.12.2026, documentation only; implementation NOT authorized).** Final Phase 6 documentation consistency closure: P6-02/D-47 is recorded as **CLOSED** (owner-approved Option B: manual override set/clear by explicit action, cleaned on removal/subscription change/apply/Xray restart; unavailable forced override can bypass `fallbackTag` until cleared; no automatic backup/return in v1); P6-04/D-53 is recorded as **CLOSED** (owner-approved Option A: no router-global DNS policy, DNS interception or DNS redirection for router-originated traffic in Phase 6; router-originated traffic remains DIRECT; Phase 6 provides the effective client routing-class contract for Phase 7; Phase 7 DNS Manager owns DNS policy/runtime); DQ-09 is **CLOSED** by D-53; P6-03/D-48 is **CLOSED for bundling** (not approved; package-shipped seed eliminated) and only the initial `.dat` provisioning method remains an owner decision. Report: `analysis/200-phase6-task194-final-documentation-consistency-closure-report.md`. **Verdict: READY FOR OWNER REVIEW**. Phase 6 is not implemented or accepted.

**Task 193 status (22.12.2026, documentation/architecture/audit only; implementation NOT authorized).** Closed the Task 192 consistency pass: marked D-35 superseded by D-47, resolved the D-47 internal contradiction about unavailable override and `fallbackTag`, closed the stale DNS contract status in `analysis/10` and `analysis/21`, and updated geodata documentation wording. Updated stale wording in `analysis/12`, `13`, `17`, `21`, `22`, `23`. Report: `analysis/199-phase6-task193-decision-consistency-closure-report.md`. **Verdict: READY FOR OWNER REVIEW**. Phase 6 is not implemented or accepted.

**Task 192 status (22.12.2026, documentation/architecture/audit only; implementation NOT authorized).** Consolidated P6-02/P6-03/P6-04 with exact-version source verification: D-47 resolved to Option B for v1 (no automatic backup/return; manual override is explicit set/clear; automatic backup/return moves to post-v1 TODO); D-48 resolved (bundling initial `.dat` files is not approved; initial provisioning is manual placement or a separately approved bootstrap); D-53 resolved to Option A (Phase 6 does not implement router-global DNS policy, DNS interception or DNS redirection for router-originated traffic; router-originated traffic remains DIRECT; Phase 6 provides the stable effective client routing-class contract for Phase 7). Minor finding m-03 resolved. Report: `analysis/198-phase6-task192-decision-consolidation-report.md`. **Verdict: READY FOR OWNER REVIEW**. Phase 6 is not implemented or accepted.

**Task 191 status (22.12.2026, documentation/architecture/audit only; implementation NOT authorized).** Reconciled D-53/P6-04 across ROADMAP, AGENTS, `analysis/10`, `11`, `14`, `17`, `18`, `20`, `21`, `23`, `52` and README: base contract remains established by D-32/D-50, while the complete DNS integration contract stays open pending D-53/P6-04; no per-client DNS context is claimed for Xray internal lookups. D-47/P6-02, D-48/P6-03 and D-53/P6-04 remain open. Report: `analysis/197-phase6-task191-dns-contract-reconciliation-report.md`. **Verdict: READY FOR OWNER REVIEW**. Phase 6 is not implemented or accepted.

**Task 190 status (22.12.2026, documentation/architecture/audit only; implementation NOT authorized).** Propagated D-53/P6-04 consistently into ROADMAP Phase 6 and `analysis/20` section 11, and corrected Test Plan scenario 285 so the geodata updater limitation is not described as owner-accepted. D-47/P6-02, D-48/P6-03 and D-53/P6-04 remain open; Phase 6 DNS integration contract remains open pending D-53. Report: `analysis/196-phase6-task190-consistency-correction-report.md`. **Verdict: READY WITH EXPLICIT OWNER BLOCKER**. Phase 6 is not implemented or accepted.

**Task 189 status (22.12.2026, documentation/architecture/audit only; implementation NOT authorized).** Corrected Task 188 audit findings M-01 and M-02: Xray internal routing DNS lookups are now documented as router-originated with no per-client identity through the pinned Xray DNS interface, and the router-global versus per-client LAN DNS policy is an open owner decision **P6-04/D-53** (Option A/B); native geodata updater risks are documented known limitations with owner risk acceptance pending AX3000T target verification. All three `domainStrategy` values remain supported; native updater remains preferred; no implementation or router changes. Report: `analysis/195-phase6-architecture-audit-findings-m01-m02-correction-report.md`. **Verdict: READY WITH EXPLICIT OWNER BLOCKER** (P6-02/D-47, P6-03/D-48, P6-04/D-53 remain open). Phase 6 is not implemented or accepted.

**Task 188 status (22.12.2026, documentation/architecture/audit only; implementation NOT authorized).** Exact-version (`v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`) corrections of the Task 187 Phase 6 architecture: D-46 native automatic selection (single-observation availability, per-connection `random`/`roundRobin`, no manager controller/thresholds/timer), D-47 RoutingService manual boundary (only source-confirmed `GetBalancerInfo`/`OverrideBalancerTarget` set/empty-target clear/restart loss; temporary backup/return and unavailable-override cleanup are the open owner decision **P6-02/D-47**), D-48 native geodata bootstrap conflict (**open owner decision P6-03/D-48**; exact v26.11.9 cannot download missing initial assets), D-49 native updater limitations (no total deadline/free-space preflight/status API; AX3000T resource behavior NOT TESTED), D-50 all three `domainStrategy` values retained with a stable Phase 6→7 Xray `dns` section contract (no DNS Manager implementation), D-51 Observatory interval wording (MIN-01), D-52 duplicate condition groups rejected (MIN-02). Decisions in `analysis/14` §1.14; requirements REQ-231/REQ-232 added (scenario 292 added); all existing IDs preserved. Report: `analysis/194-phase6-routing-architecture-exact-version-closure-report.md` (includes exact-version source-verification matrix and NOT TESTED target items). **Verdict: READY WITH EXPLICIT OWNER BLOCKER — independent audit of the Task 188 diff is still required; Phase 6 is not implemented or accepted.**

**Task 187 status (22.12.2026, documentation/architecture/audit only; implementation NOT authorized).** All three findings from the audit of `ef400831` are closed: (1) RoutingService override cleanup/fallback state machine is specified with source-verified empty-target clear and no unavailable forced override; (2) P6-01 is closed as an owner-decision blocker by D-34/D-38, preserving the historical scope and requiring REQ-205/REQ-206 for final acceptance while not blocking independent TPROXY/Policy/Transaction work; (3) scenario 263 `TROPXY` corrected to `TPROXY`. Owner decisions D-34…D-45 (`analysis/14` §1.13) add built-in `RoutingService` approval with only `GetBalancerInfo`/`OverrideBalancerTarget` callable by VPN Manager, literal `127.0.0.1` listener, honest full-service/local-process exposure, manual preference/temporary backup/override cleanup, server/subscription/no-server lifecycle, normalized AND/OR/order/first-match DIRECT-PROXY-BLOCK routing model with explicit default and HAPP input boundary, permanent Mihomo/sing-box exclusion, RoscomVPN `.dat` source and native Xray geodata-updater ownership on configurable `@every 24h` schedule. Requirements REQ-215…REQ-230 and scenarios 274–291 were added; existing IDs 233–273 preserved. Native updater limitations (no checksum/signature, non-atomic asset pair/mixed partial reload, no fsync/status API/catch-up, missing initial files fatal) and RoscomVPN checksum/CDN risks are recorded as accepted limitations with no parallel workaround; AX3000T resource/restart behavior and TV-01…TV-05 remain NOT TESTED with safe refusal where defined. Reports: `analysis/192-phase6-routing-architecture-independent-audit-report.md` (independent audit, zero unresolved Critical/Major) and `analysis/193-phase6-routing-architecture-closure-report.md` (completion). **Verdict: READY WITH ACCEPTED LIMITATIONS for owner review and subsequent implementation authorization; Phase 6 is not implemented or accepted.** Previous report 191 retains its historical BLOCKED verdict.

**Task 181 status (21.12.2026, Phase 5 accepted and merged into `main`).** The owner explicitly accepted Phase 5 Device Manager on 2026-12-21. The accepted source HEAD is `6ec0227c04ea6b8dc6c9b200590f69e304af48ec` on `work`, including fixes `587e274` (sysfs LAN-scope symlink handling with regression test) and `5a92ce4` (Devices stored-XSS fix with regression tests), and the shell quoting corrections in `analysis/179`; AX3000T target verification is documented in `analysis/180`. The accepted residual verification risks are retained and not reclassified as PASS: controlled successful rename/set_mode/offline-delete and their audit on a dedicated test record, real router-side v1 migration, separate real non-root LuCI accounts, a genuinely empty live database, host-only destructive fault injection, and optional `bridge_fdb` absent on the target. Historical reports retain their execution-time conclusions. Task 181 verified the final candidate and merged the accepted `work` into `main` with history preserved (`--no-ff`); see `analysis/14` §1.9.

**Task 146 status (2026-12-16, `work`, not merged).** `vpnmand` now writes its application log to `/var/log/vpnmanager/vpnmanager.log` (mode `0600`, directory `0755`) while preserving stderr/system logging; failures are reported once through stderr and never stop the daemon. The read-only `vpnmanager.logs` API (`list`, `tail`, `get_rotation`) serves the three fixed approved sources with bounded reads, symlink/path protection, stable errors and secret redaction. LuCI has a dedicated Logs page and menu entry with manual refresh, empty/error/stale states and read-only ACL methods. Package/Test Build/lifecycle/logrotate and LuCI checks cover the new files and behavior. M-10 is implemented per the owner decision: `domain` = exact = Xray `full:`, `suffix` = domain and subdomains = Xray `domain:`, with boundary validation and no `keyword`/`regexp`. **Follow-up (authorized AX3000T window, final `daf0d21` Test Build):** fixed the source-switch refresh timestamp (Minor) and the real-DOM `logEl.attrs.style` TypeError (Major, now `style.cssText`); rebuilt the final Test Build at `daf0d21` (`build_sha256` `4420280f...`, 14 files) and SDK APK (`7c4d37a4...`, 15,682,493 bytes, not installed). On AX3000T: application file logging/open-failure recovery, Logs API (41 assertions), real Chrome Logs page, real `logrotate`/`crond` rotation with documented limitations, and Test Build install/idempotent reinstall/ordinary removal with data/log preservation/final reinstall **PASS**; M-10 validation, `full:`/`domain:` output and pinned `xray run -test` **PASS** but real traffic routing was **BLOCKED** (later target-verified in Task 148 below); production APK lifecycle is **NOT RUN / BLOCKED**. Final Test Build is installed, `vpnmand` is running, Xray is stopped, autostart absent, `/etc/config` hashes match preflight; temporary test paths were removed and `/tmp/vpmtools` preserved. Phase 4 was **not accepted** at that time, `main` was unchanged and nothing was merged then (superseded by the Task 169 owner acceptance on 20.12.2026). Reports: `analysis/146` §7, `analysis/147` §6. **Timestamp follow-up (17.12.2026, code commit `277cdd7`):** one shared LuCI baseclass helper `datetime.js` formats Logs metadata/rotation/refresh/stale timestamps, Overview `observed_at` and Subscriptions `updated_at` as `DD.MM.YYYY HH:mm:ss UTC±H[:MM]` in the router timezone from `luci.getTimezones` active zone with explicit UTC fallback; API/stored timestamps and raw Xray lines stay unchanged; all three read ACL groups grant read-only `luci.getTimezones`. Focused tests, sandbox class-loader guard and real Chrome on AX3000T passed, including browser timezone overrides (`America/New_York`, `Asia/Tokyo`). Final Test Build `20261217T040726Z-277cdd7` (`build_sha256` `5a6d2b5a...`, 15 files) is installed with `vpnmand` running and Xray stopped; config/data hashes match preflight, temporary paths were removed and `/tmp/vpmtools` preserved. Rotation `last_run` was verified after standard logrotate state initialization (test status file removed afterwards); stored subscriptions are empty so live `updated_at` was covered by host tests. Reports: `analysis/146` §8, `analysis/147` §7. **Corrective status (17.12.2026, code commit `19da809`, `work`, not merged):** `logs.get_rotation.last_run` now converts the router-local `/var/lib/logrotate.status` wall clock through the effective OpenWrt `/etc/TZ` POSIX timezone to the actual RFC 3339 instant with offset; the API schema, UI formatter and raw logs are unchanged. Root cause: `/etc/TZ` is `MSK-3`, `/etc/localtime` is dangling without zoneinfo, and Go `time.Local` was UTC, so local `20:00` was mislabeled as `20:00Z`. Focused Go/API/LuCI regression tests pass, full WSL `go test ./...` passes, and AX3000T verification on Test Build `20261217T042831Z-19da809` (`build_sha256` `91869242...`, 15 files) confirmed status `20:00` → API `2026-12-16T20:00:00+03:00` → real Chrome `16.12.2026 20:00:00 UTC+3` (not `23:00:00`). Test status and temporary paths were removed, config/data hashes unchanged, `vpnmand` running and Xray stopped; `/tmp/vpmtools` preserved. Reports: `analysis/146` §9, `analysis/147` §8.

**Task 148 status (17.12.2026, `work`, not merged).** Real traffic verified the owner-approved M-10 routing semantics on the AX3000T through the newly imported subscription `sub_6ab25742` and its first server `srv_3f780010a56f` (VLESS TCP REALITY, `vvidomina.pasmaksot.lt:443`). Temporary product-API profiles with `domain:cloudflare.com` and `suffix:cloudflare.com`, `global_proxy:false`, generated `full:`/`domain:` routing rules and an explicit final DIRECT catch-all. Test-only copies (one loopback SOCKS inbound; balancer `fallbackTag` changed to `blackhole`, Task 119 method) passed pinned `xray run -test` and ran under the existing `vpmtestctl serve` harness. Actual HTTPS `/cdn-cgi/trace` requests proved exact apex -> VPN (`45.136.116.241`, `LT`) and subdomains/lookalike -> DIRECT (`178.66.70.101`, `RU`); suffix apex and two subdomains -> VPN and lookalike -> DIRECT; the Xray access log named `srv-srv-3f780010a56f` or `direct` for every request. A missing destination failed without killing Xray, and a recovery request succeeded. All `/etc/vpnmanager` and `/etc/config` hashes were restored byte-for-byte, `assignments.json` is absent again, Xray/harness are stopped, `vpnmand` PID 8766 stayed running, no firewall/network/DNS/crontab change or reboot occurred, and temporary `/tmp/vpm148` was removed (`/tmp/vpmtools` preserved). No code changes; no Critical/Major/Minor defect. Phase 4 was not yet accepted at that time, `main` unchanged then (superseded by the Task 169 owner acceptance on 20.12.2026). Reports: `analysis/148`, `analysis/149`.

**Task 150 status (17.12.2026, `work`, not merged).** T-06 real Hysteria2/QUIC target verification PASS on AX3000T using imported server `srv_9d03e7828e6d` from `sub_6ab25742`. Product API confirmed `protocol:hysteria`, `transport:hysteria`, `security:tls`, host `vidomina.pasmaksot.lt:443`, SNI same, ALPN `h3`, credentials present. Product-API temporary profile generated only that outbound (`protocol:hysteria`, settings v2, `network:hysteria`, TLS/auth; no TCP transport/alternate server) with explicit DIRECT catch-all; test copy added loopback SOCKS `127.0.0.1:10810` and `fallbackTag:blackhole`, passed pinned Xray `run -test`, and ran under `vpmtestctl serve` (harness 10277, Xray 10285; listeners owned by Xray). Actual UDP/QUIC proved by Xray-owned UDP socket and conntrack `178.66.70.101:54891 -> 45.136.116.241:443` with growing packet/byte counts and no Xray TCP connection to the endpoint. Fresh HTTPS trace via SOCKS returned VPN egress `45.136.116.241` (`LT`, `VNO`) vs direct `178.66.70.101` (`RU`), access log named `srv-srv-9d03e7828e6d`; static `/robots.txt` SHA-256 matched direct baseline before/after. Failed matched destination stayed on Hysteria2 with no direct line, Xray stayed alive and recovery worked. All `/etc/vpnmanager` and `/etc/config` hashes restored byte-for-byte, `assignments.json` absent, Xray/harness stopped, `vpnmand` PID 8766 remained, `/tmp/vpm150` removed and `/tmp/vpmtools` preserved; no reboot or unrelated change; runtime Xray logs gained six sanitized access lines and two start warnings. No code changes; no Critical/Major/Minor defect. Phase 4 was not yet accepted at that time, `main` unchanged then (superseded by the Task 169 owner acceptance on 20.12.2026). Reports: `analysis/150`, `analysis/151`.

**Task 152 status (17.12.2026, `work`, not merged).** Xray strategy and fallback checks on AX3000T with Test Build `20261217T042831Z-19da809` (manifest hashes matched installed binaries; pinned Xray `v26.11.9` commit `676eaf66...`): product-generated configs with only the two imported servers in selector `["srv-"]` passed pinned `xray run -test`; loopback SOCKS test copies produced real HTTPS traffic and access-log attribution. **T-01–T-04 PARTIAL:** `random` handled dead Hysteria (`alive=false, delay=99999999`) and carried traffic on VLESS after observation (an early request before the dead record failed on Hysteria with no DIRECT line); `roundRobin` alternated 6/6 across 12 requests; `leastPing` picked 216 ms vs 275 ms in 8/8; `leastLoad` (`{"type":"leastLoad"}` only) picked 194 ms vs 272 ms in 8/8, with UI label “По доступной оценке Xray” and no load metric. **T-05 FAIL and Major product defect `OBS-152-01`:** raw Observatory `no_data`/`ok`/dead records, `DEGRADED/ENGINE_DOWN` process state and direct/blackhole fallback behavior (blackhole test copy failed closed, curl 35, no DIRECT access line/egress) were verified, but `vpnmanager.status` omits the whole `observability` block because `internal/ubus` skips the Go struct returned by `Engine.Observe` (`internal/api/features.go:118`); no code fix was authorized. Dynamic T-03 selected-server loss, target stale/API-error/unreadable-settings branches and product-generated `direct_on_failure=false` were not safely induced (`vpnmanager.config` was unimplemented; the blackhole fail-closed run used a disposable harness copy with a test-only modified `fallbackTag:blackhole`, which did **not** verify the product-generated `direct_on_failure=false` configuration; that exact product configuration was tested separately in Task 160/Task 165-F1, `analysis/167` §4; host tests cover stale/settings/compiler). C-03–C-05 remain PARTIAL. All five `/etc/vpnmanager` hashes restored byte-for-byte, `/etc/config`/crontab hashes unchanged, nft ruleset line count 157 with counters advanced by traffic, `vpnmand` PID 8766 running, Xray/harness stopped, temporary ubus session destroyed, `/tmp/vpm152` removed, `/tmp/vpmtools` preserved; no reboot. Task 150/151 base SHA corrected to `f8918d8ad2166e1df34fac9b8a8db2d3486f95f7`. Phase 4 was not yet accepted at that time, `main` unchanged then (superseded by the Task 169 owner acceptance on 20.12.2026). Reports: `analysis/152`, `analysis/153`.

**Task 154 status (18.12.2026, `work`, not merged).** Fixed Major product defect `OBS-152-01`: `internal/api/features.go` now converts `engine.ObservatoryView` explicitly to a fixed ubus map (`state`, `error_code`, `last_ok_ts`, `observed_at`, `cold_start`, `strategy`, `engine_down`, `servers[]` always array; `fallback` omitted when nil, otherwise nested map); no generic reflection serializer; LuCI hides the dead-probe sentinel delay only (`overview.js`: `rec.alive && rec.delay_ms`). Added ubus boundary regression test `internal/ubus/status_observability_test.go` (7 subtests; fails on old code, passes after fix) and observability sandbox cases in `tools/luci/check-rpc-errors.js`. Host/WSL checks pass at code commit `748dee015cf9e158cb2f1cbccc1c237bbe548fba` (parent `daa4d4113115ad5c8058428d601ba2df4b45ead9`). On AX3000T with Test Build `20261217T065958Z-748dee0` (build `install-manifest.txt` SHA `daecbd6b...`, `vpnmand` SHA `580c0fad...`, Xray unchanged `1d2987...` parent `vpnmand`): product status delivered cold start (`no_data`, `cold_start:true`), fresh `ok` observations, engine-down `error`, dead probe row (`alive:false, delay_ms:99999999, last_seen_ts:0`), derived fallback on cold start (`basis:cold_start`) and all-dead (`basis:no_alive_outbound`), manual override pin/clear (C-03 **PASS**), and all four strategies (`random`, `roundRobin`, `leastPing`, `leastLoad`). T-01, T-02, T-04 **PASS** (Task 152 traffic evidence reused); T-03 and T-05 **PARTIAL** (dynamic selected-server loss not safely induced; target stale/API-error/unreadable-settings not induced; `direct_on_failure=false` product path missing because `vpnmanager.config` returns `VM_ERR_UNSUPPORTED`); C-04, C-05 **PARTIAL**. All five `/etc/vpnmanager` files restored byte-for-byte, `/etc/config` and crontab hashes unchanged, no test listeners, temp profiles/subscriptions/sessions removed, `/tmp/vpm154*` removed, `/tmp/vpmtools` preserved; no reboot or package install. Final Phase 4 recommendation at that time: **BLOCKED** (`analysis/156`; superseded by the Task 169 owner acceptance on 20.12.2026). Reports: `analysis/154`, `analysis/155`, `analysis/156`.

**Task 157 status (18.12.2026, `work`, not merged).** Operational reliability verification on AX3000T with Test Build `20261217T065958Z-748dee0` and product-owned Xray: profile validation (valid save, 7 invalid saves rejected with unchanged hash, built-in protection, missing assignment refusal), subscription/override reconciliation (reorder, only-B, failed download, empty feed, restore; override preserved/rebound; stale assignments removed per REQ-025), dynamic server loss/recovery, manual override failure/recovery with derived direct fallback, unexpected child exit (`DEGRADED/ENGINE_DOWN`, `process.running=false`, `observability.engine_down=true`, no restart, recovery via disable/enable), harness traffic attribution (loss → B, recovery → A, manual failure → DIRECT, blackhole fail-closed), live authenticated LuCI overview in healthy/loss/manual-failure/engine-down states, and W-03 measurements (Xray RSS 30.7–31.8 MB, 8 threads, ~0.39 s CPU/268 s, loadavg 0.07–0.11, cycle ~300 s; `vpnmand` RSS ~18.5 MB). Host tests added for Observatory API/deadline/unimplemented errors while alive and gRPC classification. `direct_on_failure=false` product workflow remains missing (`vpnmanager.config` returns `VM_ERR_UNSUPPORTED`); target stale/API-error/unreadable-settings branches were not induced; W-03 remains PARTIAL. T-03 is PASS for dynamic loss/recovery and fallbackTag behavior; T-05, C-04, C-05 remain PARTIAL. All five `/etc/vpnmanager` hashes restored byte-for-byte, assignments absent, `/etc/config`/crontab unchanged, nft only `inet fw4` 157 lines, `vpnmand` PID 17874, no Xray/vpmtestctl/test listeners, temp sessions/files removed, `/tmp/vpmtools` preserved; no reboot or package install. Phase 4 readiness at that time was **BLOCKED**, not yet accepted; `main` was unchanged then (superseded by the Task 169 owner acceptance on 20.12.2026). Reports: `analysis/157`, `analysis/158`.

**Task 165-F1 acceptance and C-11 owner decision (2026-12-20, Task 167, `work`, not merged).** Task 165-F1 is **accepted** by the owner: commit `93c512e045f4ef48b4cebb7475bf4f5b593e774a`, completion report `analysis/167`, independent audit `analysis/168`; original results and limitations are preserved. C-11's original target result remains historically **FAIL** on OpenWrt 25.12.6 `apk-tools 3.0.5` and is not rewritten as PASS; the owner classified the `pre-deinstall` behavior as an external `apk-tools` platform issue, not a VPN Manager implementation defect, and accepted it as an external platform limitation for the current development stage. No custom package manager, removal workaround or `apk-tools` change; residual risk retained; test-install/test-uninstall are the required package lifecycle verification methods until release; reassess target package-manager behavior before release without assuming a fix. T-08/T-14 remain PARTIAL under their normative expected results; previous-release upgrade/sysupgrade/reboot remain OUT OF PHASE for Phase 4 (Phase 8/9). Task 165-F1 closure rows are closed and not outstanding. Phase 4 readiness at that time was **BLOCKED** for owner acceptance on remaining mandatory non-PASS rows C-01, C-02, C-07, C-08, C-10 (see `analysis/141`) and T-08/T-14 PARTIAL; Phase 4 was not accepted and `main` was unchanged then (superseded by the Task 169 owner acceptance and merge on 20.12.2026). Record: `analysis/14` §1.6, `analysis/169`; audit: `analysis/170`.

**Task 168 status (20.12.2026, `work`, not merged).** Safe target verification on AX3000T with production APK `vpnmanager-0.2.0-r3` (SHA-256 `7060c0cb…`): **C-01 PASS** (saved running config, disabled intent, service restarts: no Xray start, `DISABLED_BY_USER`, saved config preserved, no orphan/held lock); **C-02 PASS** (service-restart path with disabled intent and saved config: no brief Xray start, running owned Xray reported by process state never `DISABLED_BY_USER`, Profile Manager/preflight before Xray; package-upgrade ordering remains Phase 8/T-08 scope); **C-07 PASS** (authenticated API + real LuCI: Default/Restricted removal and Restricted edit refused `VM_ERR_FORBIDDEN` with unchanged `profiles.json`; Default edit/revert and temporary non-built-in profile create/edit/delete work; baseline restored); **C-08 PASS** (bounded target concurrency/lifecycle tests: one accepted operation and `VM_ERR_BUSY` for overlapping calls, no status/process contradiction, consistent restart under polling, explicit recovery, one `vpnmand`, no duplicate Xray; host `go test -race -count=1 ./internal/core ./internal/xray ./internal/api` clean at `e5db718`; target binary not race-instrumented); **C-10 PASS** (installed `/usr/bin/xray` exact 0755 30,015,648 B `1d2987a9…` arm64; package `V:0.2.0-r3`, `A:aarch64_cortex-a53`, `D:libc logrotate !xray-core`; no `vpmtestctl`; 0644 logrotate config; `logrotate-3.22.0-r1` resolves; clean stopped-state removal succeeded; external `xray-core` co-installation refusal not separately attempted on target). Historical Task 152 blackhole wording corrected: direct/blackhole fallback traffic was verified with disposable harness configurations; the blackhole harness test used a test-only modified `fallbackTag`; it did not verify product-generated `direct_on_failure=false` (tested separately in Task 160/Task 165-F1). Router restored and verified (all `/etc/vpnmanager`, `/etc/config` and crontab hashes match baseline; package/processes absent; nft only `inet fw4` 157 lines; WAN/DNS OK; temp sessions/files removed; `/tmp/vpmtools`, `/tmp/vpm160-backup` and `/var/log/vpnmanager` preserved). Remaining mandatory non-PASS rows: **T-08 and T-14 (PARTIAL)** under their normative expected results (C-11 historical FAIL with owner-accepted external `apk-tools` platform limitation; previous-release upgrade/sysupgrade/reboot OUT OF PHASE for Phase 4 → Phase 8/9). **Phase 4 readiness at Task 168 was **BLOCKED** — only T-08/T-14 remained; not READY FOR OWNER ACCEPTANCE at that time (historical; superseded by the Task 169 owner acceptance on 20.12.2026).** No production code change, no Phase 4 acceptance at Task 168, `main` unchanged at that time. Reports: `analysis/171`, `analysis/172`.

**Task 169 status (20.12.2026, accepted Phase 4 merged into `main`).** The owner explicitly accepted Phase 4 on 2026-12-20 with the accepted external `apk-tools 3.0.5` limitation (`analysis/14` §1.7). C-11 remains historical target **FAIL** (not a VPN Manager implementation defect; not relabelled PASS); T-08 and T-14 remain **PARTIAL** under their normative criteria; the accepted limitation does not weaken them. Residual risk retained: a failed `pre-deinstall` hook may not prevent package removal and a live process may remain. Before release, verify the exact target package-manager version and upstream fix status and repeat the relevant lifecycle test; acceptance does not claim the external defect is fixed. D-06/Phase 6, the W-03 numeric-threshold open question, Phase 8/9 obligations and Phase 5+ scope are unchanged. Task 169 independently audited the documentation, fast-forwarded `main` to the accepted `work` commit and pushed `origin/main`; `work` was not deleted and protected untracked files were preserved. Earlier dated status paragraphs describe the state at the time of their task; the Task 169 acceptance supersedes their readiness statements. Reports: `analysis/173`, `analysis/174`.

**Phase 5 specification prepared (20.12.2026, `work`, documentation only; not implemented or accepted).** The Phase 5 Device Manager specification was reconciled under owner decisions D-17…D-20 (`analysis/14` §1.8): exactly two permanent modes `follow` and `always_direct`; no groups, group bulk operations, device profile assignment or MAC merging; locally administered unicast MACs accepted; finite Temporary DIRECT only 1/6/12/24 hours with absolute UTC expiry and no indefinite option; Online/Offline sections with offline records retained indefinitely, no automatic cleanup/tombstone, and admin offline-only deletion; deterministic read-only discovery/classification with source-unavailable vs successful-empty distinction; Device Manager desired-state-only boundary with Policy Manager; Storage sole writer, atomic schema v2 migration and flash-write safety; canonical API/ACL/UI contracts and scenarios 162–219. Reports: `analysis/175-phase5-device-manager-specification-report.md` (technical evidence and cross-document consistency) and `analysis/176-phase5-device-manager-independent-audit.md` (independent audit). **No Go, Lua, shell, ACL, package, build, configuration or router change was made; no tests were executed; Phase 5 is not implemented, accepted or release-ready.**

**Task 144 corrective completion status (2026-12-15, `work`, not merged; M-10 statement superseded by Task 146).** The
Phase 4 audit findings M-01, M-02, M-03, M-04, M-06, M-07, M-08, M-09, M-11 and
M-12 are implemented/corrected and host-verified (reports 140, 142, 144). M-06
now uses standard OpenWrt `crond` through one marked `/etc/crontabs/root` entry
installed by `postinst` and removed by `postrm`. GeoIP/GeoSite model, compiler
and API support is preserved; geodata files are not bundled, and a missing asset
produces `VM_ERR_NOT_FOUND` with the expected path and an `invalid` profile
state. Geodata delivery is a later Roadmap item with an unassigned phase. The Task 144
wording that M-10 remained an open owner decision was superseded by Task 146.
Target-router tests and W-15 target log rotation remain blocked (expanded matrix
in report 141 and Task 146 target cases in report 146; audit in report 145 and
Task 146 audit in report 147). Phase 4 was **not accepted** at that time, `main` was unchanged then (superseded by the Task 169 owner acceptance on 20.12.2026)
and nothing was merged.

Task 104 Phase 3 started from `main` at
`bd3e234fab3ff1f13c769715701a758dac280164` and was accepted and merged into
`main` on 2026-12-10. The status statements below describe the post-merge
state.

## 1. Current status

### Completed and verified

- **Architecture and contracts.** U9 architecture, component contracts, ubus API
  registry, data models, traffic model, state machines, scope and decision
  register are approved and documented (Documents 10–22).
- **Go skeleton (Stage 1 implementation).** Project structure, configuration,
  lifecycle, logging, error handling and unit tests (Reports 48–50).
- **E2 — ubus transport.** Pure Go, no cgo; 13 objects and 48 methods
  (Report 67).
- **E3 — authorization.** Mandatory rpcd `session.access`, fail-closed, 2 s
  deadline, SID-only identity; audit actor via `session.get` (Report 68).
- **W-11 — identity and ACL on target.** 12/12 criteria in one sequential run on
  Xiaomi AX3000T (OpenWrt 25.12.6), 50 PASS / 0 FAIL / 0 ABORT; 13 objects on
  the real `ubusd` (Report 69).
- **R3 — persistent storage and procd script.** `/etc/vpnmanager` with defaults
  and one-time legacy migration, CLI and runtime paths, init script without
  UCI; H-08/H-09 PASS on host and Linux WSL2 (Report 75).
- **Build contract.** Host and cross `vpnmand` build contract, including the
  toolchain requirement and the `fmt-check` behaviour (Report 76 §13).
- **Xray build integration (Task 78).** Full upstream `v26.11.9`
  (`676eaf66f8f05d4d558ee7a74b4736623d3feeb9`) built reproducibly for
  `linux/arm64` and `linux/amd64` from one tree with the approved flag set;
  pinned archive and SDK checksums, static checks, a 22-configuration matrix and
  real loopback client ↔ server transfers on AMD64. `Build-verified` and
  `Host-verified`; its stage 2B seven scenarios were later `Target-verified` —
  see Report 78.
- **E-05 — procd lifecycle (owner-accepted).** Every mandatory row ran on the
  target through C-1, C-2 and C-3 in Task 103, Task 103-Final and Task
  103-Final-2 (`103-e05-completion-report.md`). C-1 is closed with `ubus
  instance.respawn` evidence and a 4.99–5.01 s `Δ_submit` interval against the
  approved 7 s limit; C-2 ran with the harness, including L-01, L-09 and all 20
  L-12 cycles; C-3 added the product start path (B-2 closed) and the seven
  protocol/transport rows. The owner accepted E-05 in Task 104, which meets the
  Phase 2 exit gate. Reboot and autostart were not exercised and remain a
  separate release blocker (B-9).
  Historical record: C-1 was executed in Task 94 and not accepted at that time
  because the plan required a `logread` record of the procd respawn
  (`95-e05-audit-reconciliation.md` §2); Task 103 produced that evidence. PF-03
  passed on the target in Task 90 (`90-e05-pf03-verification.md`), which closed
  blocker B-7 against the frozen source `3fde361` — artifact identity only, not
  a C-claim. The plan is `80-e05-target-integration-test-plan.md`, revision 9,
  merged into `main` at `77f72d8` (source `cb435ce`).
- **Subscription import and server registry (Task 104).** VLESS, VMess and Trojan
  parsing (historical Task 104; Task 134 adds Hysteria2 and Xray JSON import,
  see the Task 134 entry below); URL and local-file input with bounded size and timeouts; validation,
  normalization and accepted/rejected import reports without secrets; per-file
  atomic persistence for `servers.json` and `subscriptions.json`, with
  compensating handling and explicit storage errors for mixed or uncertain
  outcomes; U9 server IDs and the
  exact manual-override comparison; the real `subscriptions.*`, `servers.list`
  and `servers.get` handlers; the LuCI import/list/detail/update/remove flow; and
  the standard `crond` auto-update with an anchored first run. `subscriptions.update`
  is a long operation reported through `operation.status`. The independent audit
  corrections are in `3631297`, `c159f33` and `a923a25`: anchored scheduling, the long-operation contract,
  redirect downgrade refusal with secret-free errors, and fail-closed two-file
  persistence with the manual-override write. `a923a25` adds the explicit
  storage write outcome, so a directory-sync failure after publication is
  reported as unconfirmed durability instead of an unchanged file. `33edbc8`
  reconciles the manual selection with the server set actually published, so a
  durability or mixed-state error no longer leaves a stale reference. `go test ./...` and the race detector
  pass on Linux, and the `aarch64` cross build is `Build-verified`. The target
  router was not touched, no target test ran, and the LuCI screens were not opened
  in a browser.
- **Four-protocol support and safe Xray JSON import (Task 134, `work`, not merged).** D-04 is extended to Hysteria2, and accepted Xray JSON outbounds are converted to the typed `Server` model through a non-mutating, SID-bound preview and one-shot confirmation. URI and JSON parsers, the model and persistence fields, API/ACL and LuCI flow, compiler and invariants are implemented. Host evidence: `go test` and focused parser/preview/persistence/compiler tests pass; nine generated configurations, including Hysteria2, are accepted by pinned Xray `v26.11.9` `run -test`. Target Hysteria2 traffic verification was BLOCKED at that time and was target-verified in Task 150 (below). Details and exact evidence levels are in `134-four-protocol-and-xray-json-import-report.md`.

### Not implemented or not verified

- **Xray runtime.** The Xray Manager and single launcher are implemented and
  merged into `main` (Task 79, merge `995cece`, source `92fd90e`). Since Task 103
  the product path `procd → vpnmand → Component.Start() → ProcessManager.Start()
  → Xray` is implemented: `Component.Start` reads the approved persistent
  configuration (`/etc/vpnmanager/xray/config.json`) and launches the child. It is
  `Target-verified` for the executed E-05 scenarios (`analysis/103` §4.3, §5.2):
  start, stop, singleton, failure semantics, D-16 and the seven protocol and
  transport rows. **Implemented later (Reports 105, 106):** Xray configuration
  generation, `xray run -test` validation and the Observatory/gRPC client;
  host-verified on `work`. Reboot and autostart
  were not tested; they remain a separate owner-approved window (B-9).
- **Network policy.** nftables/fw4 rules, `ip rule`/`ip route`/fwmark, UDP
  allowlist, router-traffic exclusion: not implemented.
- **DNS Manager.** Approved for v1 as Phase 7 (after Phase 6 Routing & Policy
  Manager); not implemented. Current product uses standard OpenWrt DNS. DNS
  Manager owns DNS policy, DNS configuration and DNS runtime only; Policy
  Manager remains sole owner of nftables/fwmark/`ip rule`/routing tables.
- **Release lifecycle.** The Test Build installer, remover, install manifest and
  the E-05 harness (`cmd/vpmtestctl`) are merged into `main` (`56f385c`, source
  `3b16e83`): `Implemented` and host-verified. The Test Build was installed and
  removed on the target in Task 103 (`analysis/103` §5.1, §7).
- **Installation lifecycle and LuCI Services integration (Task 114, `work`).**
  The package now installs every Phase 4 artifact: the four view files, the
  Services menu, the ACL file, the init script, the defaults and the `keep.d`
  list. The stale ucode controller is gone. The installed-artifact inventory is
  Appendix A.1 of `analysis/71`; `tools/luci/check-artifacts.js` keeps the menu,
  views, ACL and Test Build allowlist consistent; the lifecycle harness passes
  `363/363` on an isolated root. `Implemented` and `verified in test environment`
  on the host only.
- **Test Build lifecycle (Task 115, `work`).** The installer and remover use one
  inventory; the lifecycle harness proves complete install and removal, data
  preservation and refusal of a new artifact without an allowlist entry
  (`385/385`). `tools/luci/test-artifacts.js` proves that the artifact checker
  detects an inventory omission. `Implemented` and `verified in test environment`
  on the host only.
- **Test Build removal and LuCI RPC contract (Task 117, `work`).** The installed
  Test Build and `/etc/vpnmanager/` were removed from the AX3000T with the
  documented `--all` path; the router audit found no application object and no
  change to unrelated configuration. Against the installed OpenWrt 25.12.6
  `rpc.js`, `expect: { items: [] }` returns the array, so all four list
  declarations now use `expect: { '': { items: [] } }`; failed reads are explicit
  errors, not empty lists, including the daemon's `{code, message}` error
  envelope in a successful reply. `tools/luci/rpc-sandbox.js` applies the real
  transformation and `tools/luci/check-rpc-contract.js` fails against every
  previous view. Removal `verified on target router`; UI fix `verified in test
  environment`; corrected Test Build `20261213T050223Z-ef2b70c` built, not
  installed. Report: `analysis/117`.
- **Corrected Test Build installation and browser validation (Task 118, `work`).**
  Test Build `20261213T050223Z-ef2b70c` is installed on the AX3000T and its
  installed manifest validates (12 files, `build_sha256` `12bd0b48…`). The
  installer produced duplicate `created_dirs` because BusyBox `sort` has no
  `-o`; `tools/test-install.sh` now sorts into a temporary file and
  `tools/test-lifecycle.sh` covers the BusyBox case (390 checks). The service
  starts and stops under procd, requests no Xray process, listener or route, and
  autostart stays disabled. Overview, profiles, subscriptions and server detail
  were loaded with a real rpcd session: empty states are honest and RPC failures
  render as errors. The hidden preview tab pauses `requestAnimationFrame`, so the
  real view `load()`/`render()` was invoked in the authenticated page; LuCI's own
  mount path was not observed. Findings: 118-M1 (Major, missing route parameter
  treated as ID `server`), 118-m1 (literal `null` text) and 118-m2 (stack traces
  in error text). Service stopped; Test Build installed; no data added. Report:
  `analysis/118`.
- **Task 118 LuCI findings fixed (Task 120, `work`).** The server page derives the
  ID only from segments after the `admin/services/vpnmanager/server` node, so
  `/server` and `/server/` show the missing-ID state without an RPC, while valid
  and unknown IDs still reach `servers.get`. Overview and subscriptions filter
  `null` optional children, so no literal `null` is rendered; `0` and `false`
  keep their meaning. All four views reduce a transport error to its first line,
  so no stack trace or source path reaches the user, and the `VM_ERR_*` code is
  preserved. The sandbox now models the LuCI `E()` null-child behaviour, and new
  tests cover the route states, null children, falsy values and error text; they
  fail against the Task 118 views. The new Test Build
  `20261213T055101Z-4f97c67` (source `4f97c67`, 12 files, `build_sha256`
  `ef3f9960…`) is built and host-tested but not installed. The router was not
  touched. Report: `analysis/120`.
- **Corrected Test Build installed and validated (Task 121, `work`).** Test Build
  `20261213T055101Z-4f97c67` is installed on the AX3000T with 12 verified files
  and `build_sha256` `ef3f9960…`. The previous build was removed with the normal
  data-preserving removal path; `settings.json` and `profiles.json` are
  unchanged. `vpnmand` starts under procd with 13 ubus objects, Xray stays
  stopped, no listener or route is created and autostart stays disabled. All
  four pages were loaded in a real authenticated Chromium with the real LuCI
  mount: no JavaScript errors, no literal `null`/`undefined`, no stack traces.
  `/server` and `/server/` show the missing-ID state without `servers.get`;
  `/server/srv_missing` sends the ID unchanged and shows `VM_ERR_NOT_FOUND`. A
  controlled daemon stop produced the expected concise RPC-unavailable message
  and a restart restored the page. No Critical, Major or Minor defect was found.
  Service stopped; Test Build installed; data unchanged. Report: `analysis/121`.
- **Real VPN tunnel validated (Task 119, `work`).** Both servers imported from the
  user's subscription and assigned to `Default` were tested without changing
  them. The product's enable path produced the applied configuration; a
  test-only copy in `/tmp/vpm119` added exactly one SOCKS inbound bound to
  `127.0.0.1` and changed the balancer fallback from `direct` to `blackhole`.
  Both copies passed `xray run -test` with the installed Xray 26.11.9 and ran
  under the existing `ProcessManager` harness, with the listener owned by the
  managed PID. Three HTTPS endpoints and a 1 709 616-byte jq payload with a
  published SHA-256 succeeded through each tunnel; the digest matched. Egress
  `5.181.22.124` (Finland) differed from WAN `178.66.70.101`, and the Xray access
  log named the selected outbound tags, so no DIRECT fallback occurred. Settings,
  servers, profiles and assignments are byte-identical; the generated
  configuration and all test files were removed. **Decision: PASS.** Phase 4
  remains not accepted. Report: `analysis/119`.
- **Overnight harness observation integrated (Task 122, `work`).** The runner
  has an explicit read-only `--process-mode harness`; the default `vpnmand` mode
  is unchanged. It verifies the harness state and PID files, the live Xray
  command line and parent, the configuration SHA-256, the ProcessManager lock,
  the loopback SOCKS listener owner and the complete process set. Stale PIDs,
  PID reuse, a second Xray, a product-owned Xray, a lost lock, a changed
  listener or a stopped harness fail closed and stop monitoring. The runner
  never starts, stops or signals any process, and `--skip-preflight` cannot
  bypass harness identity checks. 98 host tests pass; no router action or
  overnight run was performed. **Decision: PASS** for the host scope; target
  validation remains separate. Report: `analysis/122`.
- **Overnight harness target validation (Task 123, `work`).** The Task 122
  harness observer was run on the AX3000T with a real Xray child (PID 22100,
  harness PID 22092), a real VLESS TCP REALITY tunnel and a bounded 330-second
  observation. Preflight passed; identity, parent, configuration SHA-256, lock,
  listener ownership and the process set were independently verified. All 10
  HTTPS probes in the monitoring window succeeded with proxy-side DNS; no DIRECT
  bypass was suspected. Normal harness shutdown was detected as
  `harness_stopped: STOPPED`. One Minor documentation defect was fixed. Cleanup
  was verified and persistent data is unchanged. **Decision: PASS** for short
  target validation only; the full overnight run remains a separate owner
  decision. Report: `analysis/123`.
- **Overnight integration-test runner (Task 116, `work`).** `tools/overnight/`
  observes the installed application through ten read-only ubus methods, probes
  real HTTPS through a loopback SOCKS5h endpoint, records sanitized subscription
  snapshots and writes a scanned evidence package on Ctrl+C. 77 host tests pass.
  The current Test Build is installed and validated on the AX3000T for the
  authorized scope. The overnight run is PENDING OWNER RUN: the production
  compiler has no inbound, so the test-only probe path needs an owner decision
  (116-M1). `Implemented` and `verified in test environment`; installation
  `verified on target router` for the listed checks.
- **Packaging.** The APK definition, payload and hooks exist. Task 115 built
  `vpnmanager-0.2.0-r3.apk` with SDK 25.12.6: the metadata carries
  `depends: libc, !xray-core`, `apk add` refuses co-installation before any
  script, and `apk add`/`apk del` work in an isolated root. The upgrade hook
  preserves the autostart state. The APK was built without `/usr/bin/xray`, and
  hook order, `apk upgrade` with the target `functions.sh`, the LuCI pages in a
  browser, rpcd ACL for a non-root login and `sysupgrade` retention are not
  verified on the target.
- **Target operation.** The Test Build and the procd Integration Test (E-05) were
  performed on the target in Task 103, Task 103-Final and Task 103-Final-2; E-05
  is accepted. Trial operation and Release Candidate were not performed.

### Known limitations

- L-1: audit actor exists, audit persistence does not.
- L-2: ACL groups verified through `session.grant`, not a full login with the
  application ACL file.
- L-3: invalid `session.access` responses tested by mock fault injection, not by
  modifying real rpcd.
- L-4: `TestValidConfigStarts` is unstable; the instability predates Task 69.
- L-5: the installed `uhttpd` differs from the Task 66 pin.

W-11 verifies identity and ACL only. It does not verify method business logic,
procd, Xray, gRPC or routing.

## 2. Next planned work

Outstanding work only: finished items are removed rather than kept as context.
The order is the repository's dependency order, not a schedule.

1. Phase 4 real-server integration — the profile model, the deterministic
   compiler, `xray run -test` validation and the apply step are implemented and
   host-verified (Reports 105, 106); the second audit (Report 113) fixed two
   Major defects and records READY FOR REAL-SERVER INTEGRATION TESTING. The next
   step is an owner-approved window with a provider subscription. The isolated
   target run (Task 109/111) has criteria 1–6, 8 and 9 as PASS; criterion 7 stays
   PARTIAL because the product configuration has no inbound.
2. Observatory/gRPC client and honest observability states.
3. Network policy and routing implementation (Phase 6) and its target test windows.
4. DNS Manager implementation (Phase 7) after the Phase 6 routing/DNS integration contract is defined; D-53/P6-04 is CLOSED by owner-approved Option A (Task 192; Phase 6 provides the effective client routing-class contract; Phase 7 owns DNS policy/runtime).
5. Installed-router validation of the Task 114/115 lifecycle: an Xray-inclusive
   release build, hook order and `apk upgrade` with the target `functions.sh`,
   the LuCI pages in a browser, rpcd ACL enforcement for a non-root login,
   `sysupgrade` retention, trial operation, Release Candidate. Real OpenWrt
   `crond` behaviour for the Phase 3 auto-update remains unverified (W-15).

## 3. Document ownership, type and currency

One canonical owner per technical subject. Other documents reference it rather
than restating its values.

| Subject | Owner | Notes |
|---|---|---|
| Project navigation, status, ownership | `00-README.md` | This file |
| Agent operating rules, language, Git, safety | `../AGENTS.md` | Rules only; §2 carries the English-only Go comment rule |
| Architecture, staged apply, resource ownership | `10-stage2-architecture.md` | State axes summarized here, detailed in 20 |
| Component contracts and responsibilities | `11-stage2-component-contracts.md` | |
| ubus API, methods, ACL registry | `12-stage2-ubus-api.md` | Single API/ACL registry; 52 §5–§6 applies it |
| Data models, schemas, persistent storage, limits | `13-stage2-data-models.md` | Runtime path layout applied in 52 §9 |
| Decision register and decision status | `14-stage2-decisions.md` | Includes D-04, D-15, D-16, Q-1…Q-10, O-1…O-5 |
| User decision rows 1–82 | `16-user-decisions-1-82.md` | Register with superseded markers |
| Requirements and acceptance traceability | `17-requirements-matrix.md` | Single REQ registry |
| Traffic routing model, Xray selection, DNS/UDP | `18-priority-model.md` | |
| VPN, subscription, device and maintenance states | `20-state-machines.md` | |
| Conflicts, risks and open questions | `21-conflicts-risks-open-questions.md` | |
| v1 scope: must/lite/meas/defer/out | `22-scope-v1.md` | |
| Test plan, windows, scenarios, gates | `23-test-plan.md` | |
| Runtime integration, paths, procd, packaging | `52-runtime-integration-plan.md` | API/ACL application: §5–§6; runtime paths and storage: §9 |
| Lifecycle scripts and APK lifecycle contract | `71-lifecycle-scripts-spec.md` | |
| Device Manager discovery/classification, persistent model, API/UI/audit/test contracts | `11-stage2-component-contracts.md` §7, `12-stage2-ubus-api.md` §3.6/§6, `13-stage2-data-models.md` §4.4/§9, `23-test-plan.md` §9.2 | Owner decisions D-17…D-20 in `14` §1.8; Phase 5 specification prepared 2026-12-20, not implemented |
| Build flags and toolchain contract | `76-project-build-flags-audit.md` | Host and cross contracts separately |
| Xray source pin, build and its verification status | `78-xray-build-integration.md` | Pinned tag, commit, checksums, stage 1 results, stage 2B results |
| E-05 target integration test window | `80-e05-target-integration-test-plan.md` | Plan revision 9; C-1, C-2 and C-3 executed and verified on the target, including the protocol rows and L-01/L-09/L-12; E-05 is accepted and the Phase 2 exit gate is met; reboot/autostart not run |
| E-05 completion (C-1 closure, C-2 execution, C-3 integration) | `103-e05-completion-report.md` | Git consolidation, respawn events, timing bounds, harness results, product path, findings, cleanup |
| Phase 3 delivery (Task 104) | `104-phase3-delivery-report.md` | Subscription parsing, persistence, server IDs, API handlers, LuCI flow, `crond` auto-update, Git handover and test evidence |
| Four-protocol support and safe Xray JSON import (Task 134) | `134-four-protocol-and-xray-json-import-report.md` | Hysteria2 D-04 extension, typed Xray JSON conversion, preview/confirmation, model and persistence, API/ACL, LuCI, compiler and pinned-Xray validation, audit and target status |
| Profile application state and assignment read correction (Task 107) | `107-profile-application-state-report.md` | Full compiler-input snapshot comparison, derived profile states, assignment read errors, LuCI pending/applied presentation |
| Phase 4 corrective task (host, `work`) | `106-phase4-corrective-report.md` | Corrected assignment scope, truthful saved/applied state, start-before-publish, safe profile removal, end-to-end Engine.Enable test, LuCI assignment workflow, Observatory freshness and geo asset checks |
| Phase 4 delivery (host, `work`) | `105-phase4-delivery-report.md` | Profile manager and assignments, deterministic compiler, invariants, exact `xray run -test`, last-good publication, Observatory client, LuCI pages, host evidence and pending target/provider stages |
| Phase 4 second polish and independent audit (Task 113) | `113-phase4-second-polish-audit-report.md` | Coverage map, two Major fixes in `work` (`ConfigPath`, no-op crontab write), focused verification and the readiness decision |
| Phase 4 installation lifecycle and LuCI Services integration (Task 114) | `114-phase4-installation-lifecycle-report.md` | Installed-artifact inventory (also Appendix A.1 of `71`), missing-view and ucode-controller fixes, lifecycle and LuCI checks, readiness decision |
| Test Build lifecycle and release APK corrections (Task 115) | `115-test-build-and-apk-lifecycle-report.md` | Inventory regression, APK upgrade service state, apk-native `xray-core` conflict, SDK evidence and two readiness decisions |
| Overnight VPN tunnel integration test (Task 116) | `116-overnight-vpn-integration-test-report.md` | WSL2 runner, probe and sanitization design, 77 host tests, AX3000T installation evidence, the missing test-inbound decision and four readiness decisions |
| Test Build removal and LuCI RPC contract fix (Task 117) | `117-luci-rpc-contract-and-test-build-removal-report.md` | Complete AX3000T removal evidence, exact OpenWrt 25.12.6 `expect` semantics, the four affected views, error-versus-empty behaviour, regression tests and the corrected Test Build identity |
| Corrected Test Build installation and LuCI validation (Task 118) | `118-test-build-install-and-luci-validation-report.md` | Installation of `20261213T050223Z-ef2b70c`, BusyBox `sort -o` installer fix, procd lifecycle, authenticated browser checks of all four views, empty and error states, final router state and the three UI findings |
| Task 118 LuCI findings fixed and Test Build rebuilt (Task 120) | `120-luci-findings-fix-report.md` | Route parsing, null-child filtering, error-text sanitising, regression tests, the new Test Build identity and the audit |
| Corrected Test Build installed and validated (Task 121) | `121-test-build-luci-validation-report.md` | Installation with data preservation, procd and RPC checks, authenticated Chromium validation of all four pages, route states, daemon-unavailable state and final router state |
| Real VPN tunnel validated (Task 119) | `119-real-tunnel-validation-report.md` | Test-only loopback SOCKS inbound, `xray run -test`, ProcessManager lifecycle, HTTPS and integrity transfer through both servers, egress evidence, before/after state and PASS decision |
| Overnight harness observation (Task 122) | `122-overnight-harness-integration-report.md` | Read-only harness mode, state/PID/`proc`/parent/lock/hash/listener checks, fail-closed transitions, 98 host tests and compatibility |
| Overnight harness target validation (Task 123) | `123-overnight-harness-target-validation-report.md` | Real Xray child, REALITY tunnel, 330-second observer run, 10/10 HTTPS probes, proxy-side DNS, normal shutdown detection, cleanup and PASS decision |
| Phase 4 target integration evidence (Tasks 109, 111, 112) | `109-phase4-tmp-integration-preflight-report.md` | Isolated `/tmp` runtime run, Xray compatibility matrix, two Major fixes in `work`, post-reboot storage and residual-state audit |
| E-05 C-1 audit reconciliation | `95-e05-audit-reconciliation.md` | Respawn evidence status, rollback-tool compatibility fix, Russian log-message follow-up |
| E-05 target preflight and artifact readiness | `88-e05-target-preflight.md`, `89-e05-artifact-readiness.md` | Read-only preflight and frozen-bundle readiness; evidence only, no installation |
| E-05 PF-03 artifact verification | `90-e05-pf03-verification.md` | PF-03 PASS on the device; closes B-7; not a C-claim |
| E-05 C-1 execution | `94-e05-c1-execution-report.md` | Executed 2026-12-08, not accepted; respawn NOT VERIFIED |
| Git consolidation and E-05 evidence integration | `98-git-consolidation-report.md` | Task 80 five-commit review, integrated reports, B-7 closure, branch cleanup |
| Historical evidence (Xray build study) | `73-xray-build-comparison.md` | Not current build authority |
| Historical evidence (R3 implementation) | `75-storage-procd-implementation-report.md` | E-05 remains BLOCKED |

### Overlapping subjects: primary source and application

Some subjects appear in more than one document. In each case one document is the
primary source of the value or contract; the other applies that contract and must
not redefine it.

| Subject | Primary source (change here) | Applied in | On change |
|---|---|---|---|
| ubus objects, methods, ACL groups | `12-stage2-ubus-api.md` §6 | `52-...` §5–§6 runtime API/ACL integration | Change 12 first, then update the application text in 52 |
| Persistent data model, schemas, defaults, data-size limits | `13-stage2-data-models.md` | `52-...` §9 file layout and ownership | Change 13; update 52 §9 only if the path or layout changes |
| Runtime path layout, file owners, modes | `52-...` §9 | `13-...` §2 cross-reference; `71-...` appendix A | Change 52 §9, then the references in 13 and 71 |
| Log artifacts, masking, audit records (model) | `13-stage2-data-models.md` §8 | `52-...` §9.6 runtime paths and rotation | Change 13 §8; 52 §9.6 only for runtime mechanics |
| Log thresholds, rotation mechanics, paths | `52-...` §9.6 (owner decision O-2) | `71-...` §8 and §13 packaging of the logrotate file | Change 52 §9.6; update the packaging contract in 71 |
| procd lifecycle and script contracts | `71-lifecycle-scripts-spec.md` §4 | `52-...` §7–§8 | Change 71 §4, then the runtime description in 52 |

A single document remains the owner where it is genuinely the only source; the
second document describes application, not a competing definition.

**Log-threshold discrepancy (resolved in Batch 1).** `13-stage2-data-models.md`
§8 previously described a 5 MB user-configurable rotation default, while owner
decision O-2 and `52-...` §9.6 fix the threshold at 1 MB for all three files and
remove user configuration. The Batch 1 English revision of 13 §8 now states the
fixed 1 MB trigger and one compressed copy per file. Task 146 extends the read-only
Logs API and UI to all three approved logs, including `vpnmanager.log`; `52-...`
§9.6 remains the runtime owner of rotation mechanics and paths.

### Document type

Type describes what a document is. It does not by itself say whether the
document is current.

| Type | Documents |
|---|---|
| Normative specification | 10–13, 17, 18, 20–23, 52, 71 |
| Decision register | 14, 16; 07 is a partly superseded predecessor |
| Implementation report | 08, 44, 48–51, 53, 60–64, 67, 68, 70, 71-report, 75, 98 (Git consolidation), 114 |
| Verification report | 46, 49, 50, 54–56, 61–66, 69, 69-w11, 76 (build audit), 77 (governance audit), 90 (PF-03 artifact identity), 94 (C-1 executed, not accepted), 103 (E-05 completion) |
| Verification plan | 80 (E-05 target integration), 93 (C-1 task), 95 (C-1 audit reconciliation), 103 (E-05 completion) |
| Preflight and readiness evidence | 88 (read-only target preflight), 89 (frozen artifact readiness) |
| Technical study | 29, 37, 73 |
| Historical analysis | 01–06, 09, 15, 19, 24–28, 30–36, 39, 41, 45, 47 |
| Navigation and agent instructions | `../README.md`, this file, `../AGENTS.md` |

### Document currency

Currency describes whether a document, or part of it, may be used as a source
today. A document is not declared wholly obsolete when individual sections keep
normative force.

- `current` — an active source.
- `partially current` — contains both active and historical parts.
- `historical` — records the state at the time of execution.
- `superseded` — replaced by a newer decision or document.
- `archived` — kept for history, not a normative source.

| Document | Type | Currency | Note |
|---|---|---|---|
| 22 | Normative specification | `current` | v1 scope, including §5 exclusions |
| 14 | Decision register | `current` | |
| 16 | Decision register | `current` with superseded entries | Superseded rows keep their markers |
| 10–13, 17, 18, 20, 21, 23, 52, 71 | Normative specification | `current` | |
| 76 | Build audit report | `partially current` | §1–§12 are historical audit evidence; §13 holds the active build contract |
| 73 | Technical study | `historical` | Not a source for the current Xray build decision (D-15) |
| 75 | Implementation report | `historical` | E-05 remains BLOCKED |
| 07 | Decision register | `partially current` | Partly superseded by 14 and 16 |
| 01–06, 09, 15, 19 | Historical analysis | `archived` | Background only |
| 24–70, 71-report | Implementation and verification reports | `historical` | Record execution-time state |
| 77 | Governance audit report | `current` for Task 77 | |
| 80 | Verification plan (E-05 target integration) | `current` for §11 rows that ran | Revision 9: B-7 and B-2 closed; C-1, C-2 and C-3 executed and verified on the target (`103`), including the protocol/transport rows and L-01/L-09/L-12; E-05 accepted; reboot/autostart still unexecuted |
| 88, 89 | Preflight and readiness evidence | `historical` | Record the read-only preflight and the frozen-bundle readiness at execution time |
| 90 | Verification report (PF-03) | `current` for B-7 | PF-03 PASS on the target; repeats each window |
| 94 | Verification report (C-1) | `historical`, with `partially current` status | Execution record; acceptance status is `95` |
| 95 | Verification plan (C-1 reconciliation) | `current` | Classification of the C-1 evidence and the rollback fix |
| 114 | Implementation and verification report | `current` | Task 114 lifecycle, artifact inventory and LuCI integration evidence; host-side only |
| 115 | Implementation and verification report | `current` | Task 115 Test Build inventory regression, APK upgrade service state and apk-native conflict; host and SDK tool evidence only |
| 116 | Implementation and verification report | `current` | Task 116 overnight runner, host tests, AX3000T installation evidence and the open test-inbound decision |
| 117 | Implementation and verification report | `current` | Task 117 Test Build and data removal on the AX3000T, complete LuCI RPC contract fix, regression coverage and the corrected Test Build identity; host-side UI verification only |
| 118 | Implementation and verification report | `current` | Task 118 installation of the corrected Test Build, procd lifecycle, authenticated browser checks of all four views, empty and error states, final router state and the three UI findings (all fixed in Task 120) |
| 120 | Implementation and verification report | `current` | Task 120 fixes for 118-M1/m1/m2, regression tests, the new Test Build `20261213T055101Z-4f97c67` and the audit; host-side only |
| 121 | Implementation and verification report | `current` | Task 121 installation of `20261213T055101Z-4f97c67`, data preservation, procd and RPC checks, authenticated Chromium validation of all four pages and the final router state |
| 119 | Verification report | `current` | Task 119 real tunnel through both `Default` servers with a temporary loopback SOCKS inbound, ProcessManager lifecycle, HTTPS/DNS, payload integrity, egress evidence and cleanup; PASS |
| 122 | Implementation and verification report | `current` | Task 122 read-only overnight harness mode, independent process identity checks, fail-closed transitions, 98 host tests, documentation and host-scope PASS |
| 123 | Verification report | `current` | Task 123 real AX3000T harness validation, real Xray child, REALITY tunnel, 330-second observer run, 10/10 HTTPS probes, normal shutdown detection and cleanup |
| 140 | Implementation report | `current` | Task 140 Phase 4 corrective implementation for M-01..M-04, M-06..M-09, M-11, M-12; M-10 stopped; host and SDK package evidence; target blocked |
| 141 | Verification plan / evidence matrix | `current` | Task 140 target-test evidence matrix; earlier evidence classified as pre-corrective; target rows blocked |
| 142 | Audit report | `current` | Task 140 independent diff audit; packaging RSTRIP defect corrected; no open Critical/Major |
| 143 | Readiness report | `current` | Task 140 implementation versus target completion, blockers, risks and owner actions; not accepted |
| 144 | Implementation report | `current` | Task 144 completion of M-06 through standard `crond`, GeoIP/GeoSite diagnostics without bundled geodata, dependency/feed verification, expanded target matrix, host checks and remaining blockers |
| 145 | Audit report | `current` | Task 144 independent diff audit, findings and corrections; no open Critical/Major |
| 146 | Implementation report | `current` | Task 146 application log writer, bounded logs API, LuCI Logs page, ACL/menu/package/lifecycle integration, approved M-10 semantics, host checks and blocked target matrix |
| 147 | Audit report | `current` | Task 146 independent audit of logging, redaction, API bounds/symlinks, ACL, LuCI, package lifecycle, rotation and M-10; findings and decision |
| 148 | Verification report | `current` | Task 148 real M-10 domain/suffix routing verification on AX3000T: test plan, per-case DNS/trace/Xray evidence, failure/recovery and exact baseline restoration |
| 149 | Audit report | `current` | Task 148 independent audit of evidence, acceptance criteria and restored state; no product defect, acceptance recommendation |
| 150 | Verification report | `current` | Task 150 real Hysteria2/QUIC target verification on AX3000T: imported server config, UDP/conntrack evidence, HTTPS egress, payload checksum, failure/recovery and restoration |
| 151 | Audit report | `current` | Task 150 independent audit of Hysteria2 transport evidence, acceptance criteria and restored state; no product defect, acceptance recommendation |
| 152 | Verification report | `current` | Task 152 AX3000T strategy/Observatory/fallback target verification: T-01–T-04 PARTIAL (Major product defect `OBS-152-01` drops `observability` from `vpnmanager.status`), T-05 FAIL; raw Observatory/traffic/fallback/restoration evidence, Task 150/151 SHA correction |
| 153 | Audit report | `current` | Task 152 independent audit: unresolved Major `OBS-152-01`, T-01–T-04 PARTIAL, T-05 FAIL, restoration and scope verified, not accepted |
| 154 | Fix and verification report | `current` | Task 154 `OBS-152-01` fix: explicit observability serialization, ubus boundary regression test, LuCI sentinel fix, host/WSL checks and AX3000T product re-verification (C-03 PASS, T-01/T-02/T-04 PASS, T-03/T-05/C-04/C-05 PARTIAL), restoration |
| 155 | Audit report | `current` | Task 154 independent audit of the fix, regression proof, target evidence, cleanup and scope; restoration verified, Phase 4 closure inputs |
| 156 | Phase 4 closure report | `current` | Task 154 closure audit: full mandatory criteria classification (PASS/PARTIAL/BLOCKED/NOT TESTED/NOT APPLICABLE) and final Phase 4 recommendation **BLOCKED** at that time (historical; Phase 4 accepted in Task 169, `analysis/173`) |
| 165 | Task completion report | `current` | Task 165 Phase 4 final closure attempt: D-06 Phase 6 boundary, target Observatory faults, current-build LuCI, package/process lifecycle, W-03 measurements, host checks, restoration and final **BLOCKED** recommendation at that time (historical; Phase 4 accepted in Task 169, `analysis/173`) |
| 166 | Audit report | `current` | Task 165 independent audit of documentation, target evidence, lifecycle/security findings, traceability and Phase 4 exit criteria; **BLOCKED** recommendation at that time (historical; Phase 4 accepted in Task 169, `analysis/173`) |
| 167 | Task completion report | `current` | Task 165-F1 closure verification: exact-config fail-closed traffic, C-11 decision table/recommendation, C-14 full 19,862 s reset, current-build LuCI fault states, W-03 individual results, upgrade/sysupgrade scope reconciliation, restoration and **BLOCKED** (C-11 owner decision); Task 165-F1 was accepted by the owner in Task 167 (`analysis/169`) |
| 168 | Audit report | `current` | Task 165-F1 independent audit of evidence, C-11 source conclusions, C-14, LuCI, W-03, scope classification, restoration and Phase 4 exit criteria; **BLOCKED** on open C-11 Major at that time; superseded by the Task 167 owner decision record (`analysis/169`) and Task 169 Phase 4 acceptance (`analysis/173`) |
| 169 | Task completion report | `current` | Task 167: owner acceptance of Task 165-F1, C-11 recorded as accepted external `apk-tools` platform limitation with historical FAIL retained, T-08/T-14 remain PARTIAL, test-install/test-uninstall policy and pre-release reassessment, Phase 4 readiness verdict **BLOCKED** at that time (remaining C-01/C-02/C-07/C-08/C-10 and T-08/T-14; historical; superseded by Task 169 acceptance, `analysis/173`) |
| 170 | Consistency audit report | `current` | Task 167 independent documentation consistency audit: acceptance record, C-11 decision wording, lifecycle policy, T-08/T-14 statuses, Phase 4 verdict, historical-report immutability and Git scope; no Critical/Major inconsistency |
| 171 | Task completion report | `current` | Task 168 final Phase 4 target verification on production APK: Task 152 wording correction, C-01/C-02/C-07/C-08/C-10 PASS evidence, host race check, target safety/restoration, Phase 4 readiness BLOCKED on T-08/T-14 only (historical verdict; superseded by Task 169 acceptance, `analysis/173`) |
| 172 | Independent audit report | `current` | Task 168 independent audit of evidence, Task 152 correction, criterion statuses, restoration, documentation consistency and Git scope; no Critical/Major defects (historical verdict; superseded by Task 169 acceptance, `analysis/173`) |
| 173 | Task completion report | `current` | Task 169 Phase 4 acceptance by owner (2026-12-20) with accepted external `apk-tools 3.0.5` limitation; reconciliation, historical status preservation, independent audit summary, fast-forward merge of `work` into `main`, push and verification |
| 174 | Independent audit report | `current` | Task 169 independent audit of the acceptance record, documentation consistency, preserved C-11 FAIL and T-08/T-14 PARTIAL, scope boundaries, diff and merge prerequisites; no Critical/Major defects |
| 175 | Phase 5 specification completion and consistency report | `current` | Phase 5 Device Manager specification (2026-12-20, documentation only): owner decisions D-17…D-20, canonical component/API/data/UI contracts, OpenWrt 25.12.6 technical evidence with evidence levels, requirement/test traceability (scenarios 162–219, not executed), cross-document consistency checks, changed files and final status |
| 176 | Phase 5 independent audit report | `current` | Independent documentation-only audit of the Phase 5 specification against D-17…D-20, scope/exclusions, historical preservation, API/ACL/data/UI/test consistency, technical evidence claims, diff scope and blockers; final audit verdict and severity list |
| 177 | Phase 5 Device Manager implementation report | `current` | Phase 5 implementation report (2026-12-21, `work`): D-21 Temporary DIRECT removal, Device Manager/discovery/persistence/audit/API/ACL/LuCI/package changes, host test evidence, target status pending, changed files, accepted risks and final status |
| 178 | Phase 5 Device Manager independent audit report | `current` | Independent audit (2026-12-21, `work`) of the complete Phase 5 diff, security/ownership boundaries, discovery/FDB, persistence/migration, audit rollback, API/ACL/LuCI and documentation; findings, fixes, accepted risks and final audit verdict |
| 179 | Phase 5 Device Manager final verification and audit follow-up | `current` | Follow-up recheck of Reports 177–178, Storage outcome reassessment, outcome-aware persistence/audit correction (commit `a927b29`), host and WSL2 race test results, platform limitations, safe AX3000T target verification procedure (BLOCKED at that time; execution superseded by Report 180), final independent audit and final status |
| 180 | Phase 5 Device Manager AX3000T target verification report | `current` | Shell-quoting correction, exact Test Build `5a92ce4` on AX3000T, discovery/API/ACL/persistence/audit/LuCI/lifecycle/resource results, fixes for sysfs LAN-scope and Devices stored-XSS defects, blocked mutation/migration/account items, restoration and independent audit (READY FOR OWNER REVIEW; Phase 5 not accepted at that time) |
| 181 | Phase 5 owner-acceptance and merge record | `current` | Canonical Phase 5 owner-acceptance record in `analysis/14` §1.9: accepted fixes `587e274`/`5a92ce4`, quoting corrections in `analysis/179`, target report `analysis/180`; retained residual risks (dedicated-record mutation/audit, router-side v1 migration, real non-root accounts/live empty database, host-only fault injection, optional `bridge_fdb`); final candidate checks, `--no-ff` merge of `work` into `main`, verified refs and preserved `work`; no separate report file |
| 182 | Audit log full-integrity validation | `current` | Fixed `Append()` to validate every non-empty record in `audit.jsonl` before append or rotation; added regression tests for corruption, invalid fields, duplicate/decreasing sequences, empty and rotation-boundary cases; updated `analysis/13` §8.2; host checks passed |
| 183 | Validate required audit JSON fields | `current` | Closed Task 182 Minor finding by validating required JSON keys and types, including `old`, `new` and `undoable`; added focused regression tests; updated `analysis/13` §8.2 |
| 184 | Reject ambiguous audit JSON records | `current` | Added top-level duplicate JSON key rejection and enforced `tx_id` string-only/null-rejected contract; added regression tests; updated `analysis/13` §8.2 |
| 185 | Audit journal parser integrity and validation | `current` | Eliminated case-insensitive decode override by constructing `Entry` only from validated fields; added exact field allowlist, strict integer parsing and comprehensive regression tests; updated `analysis/13` §8.2 |

## 4. Where the constraints are defined

This file does not restate technical values. Each constraint has one normative
owner:

| Constraint | Normative owner |
|---|---|
| Xray source and version (D-15) | D-15 in `14-stage2-decisions.md` §12; `76-project-build-flags-audit.md` §13 |
| Xray child-process failure policy (D-16) | D-16 in `14-stage2-decisions.md` §13 (canonical source); `07-approved-decisions.md` §7 references D-16 |
| v1 protocols (D-04) | D-04 in `14-stage2-decisions.md`; Task 134 extension (Hysteria2 and typed Xray JSON import) in `134-four-protocol-and-xray-json-import-report.md` |
| Lifecycle ownership, procd, singleton | `52-runtime-integration-plan.md` §7–§8; `71-lifecycle-scripts-spec.md` §4 |
| Traffic model, Always DIRECT, UDP, DNS border, server selection | `18-priority-model.md` |
| Storage paths, limits and migration | `13-stage2-data-models.md`; `52-runtime-integration-plan.md` §9 |
| Logs and rotation | `52-runtime-integration-plan.md` §9; `13-stage2-data-models.md` §8 |
| Build flags and toolchain | `76-project-build-flags-audit.md` §13 |
| Packaging and APK lifecycle | `52-runtime-integration-plan.md` §11; `71-lifecycle-scripts-spec.md` §8 |
| Requirements, scope and exclusions | `17-requirements-matrix.md`; `22-scope-v1.md` §5 |
| States and state machines | `20-state-machines.md` |
| API and ACL | `12-stage2-ubus-api.md`; `52-runtime-integration-plan.md` §5–§6 |
| Test plan, windows and release gates | `23-test-plan.md` |

## 5. Documentation rules

- Repository-authored content is English (see `AGENTS.md` §2, including the
  English-only Go comment rule under "Code and comment language").
- Reports keep their execution-time state and must not be read as current
  status.
- Document type and currency are recorded independently (§3).
- Superseded decisions stay in the registers with an explicit marker.
- Requirement and scenario IDs are never reused or deleted.
- A change to a requirement updates its full traceability chain.

## 6. Documentation migration status

Task 77 establishes the governance model, English policy and navigation. **Batch 1
is owner-accepted on 2026-12-02 at `c3fff0d3d009b3699347b6d9cf0225a20c6f8b42`.**
Documents 10, 11, 12, 13, 14 and 16 are English, with decision status markers,
IDs, tables, JSON/YAML examples and code identifiers preserved and the approved
U9 reconciliation applied (Storage as sole physical writer with logical ownership
retained, SID-only identity, the O-2 log model, and the removed DNS, Blocklists,
statistics and resource-monitoring scope). The Batch 1 corrective commits restored
document 10 (truncated tail, §10–§15), repaired polling in 11/16 and restored the
REQ identifiers in 14; the second pass completed the 71 current-state
reconciliation against the R3 implementation. D-16 closed the parent/child restart
question (10 §14 updated in corrective pass 4). §11–§15 of 77 record all passes.
Decision D-16 (Xray child-process failure policy) is canonically defined in §13 of `14-stage2-decisions.md`.
`07-approved-decisions.md` §7 is an influence/summary document that references D-16.
D-16 was synchronized across documents 10, 11, 20, 52 and 71 (§13 of 77).
Document 71's current-state copies now match the R3 implementation and its
OQ-71-11/OQ-71-13 closures; the document itself remains Russian until its
normative translation batch.

**Batch 2A owner acceptance.** Batch 2A (documents 17, 18, 20 and 21) was
owner-accepted on 2026-12-02 at
`ca29b21a6abe412a1bb7f52245b307371b825267`. Documents 17, 18 and 20 remain
English with their identifiers preserved. Document 21 retains its original
historical identifiers and original conflict/risk/question records; the current
U9 crosswalk and historical identifiers were disambiguated in corrective passes 1
and 2. Independent review passed. Batch 2A was explicitly accepted by the owner
at the SHA above. No unresolved Batch 2A review findings remain. Batch 2A does not
authorize implementation.

**Batch 2B** translated documents 23, 52 and 71 into English.
The initial translation commit `ba7658ba2c5210bf6efd627684e9e359238bb823` is
historical. Independent review found document 23 scenario duplication, reuse and
missing content, and a non-faithful rewrite of document 71 §8. Corrective pass 1
was completed and committed at `6770ab251308eca7422c8eb5306bc4f0789b2337`. It
restored the original scenario rows, identifiers and test cards in document 23,
and restored the original APK lifecycle structure and semantics in document 71
§8. Document 52 was not changed by corrective pass 1. The corrected Batch 2B
documents passed independent review. **Batch 2B was explicitly accepted by the
owner on 2026-12-02 at `40c87bc068b25a9d08a3059142e01ff80e71cf3f`.** Their
identifiers, structure, tables, values, status markers and traceability were
preserved in translation. Acceptance of Batch 2B is not completion of Task 77.

**Current Task 77 status.** Task 77 is **accepted and integrated**. All corrective
documentation passes are complete, the documentation-governance rules are recorded
in `AGENTS.md`, the two remaining findings of the final audit were corrected in
`3cf6631525bbd8bc55da8d114514839ca1aa6e6c`, and the independent audit performed
after that correction passed. The owner accepted the task and it was merged into
`main` at `c34cea15202f06fa5e46fb43cb10b9ab3aef01a1`; the working branch was then
deleted. Documentation migration does not authorize implementation.

**Task 78 status at the time of Task 78 (2026-12-04; historical).** Task 78 (Xray
build integration) was in progress at that time on
`task-78-xray-build-integration`. Stage 1 was complete and was re-run after the
stage-1 audit corrections (report revision 2, 2026-12-04): the pinned upstream
Xray `v26.11.9` (`676eaf6`) is `Build-verified` for `linux/arm64` and `linux/amd64`
(reproducible rebuild) and `Host-verified` on AMD64 — 23/23 required
configurations accepted, 7/7 mandatory loopback transfers with matching
checksums, and a real `ObservatoryService.GetOutboundStatus` response. At that
time stage 2 on the AX3000T was **BLOCKED** on an owner decision about the
Windows/WSL2 network path; no router action had been taken. Report:
`78-xray-build-integration.md`.
**Task 72 continuation status at the time of Task 82 (2026-12-07; historical).**
The parked Task 72 implementation was adapted to `main` at
`995ceceeeecf9c72be1b6d0e27750aa2bbf16817` on branch `task-72-testbuild-adapt`, without merging, rebasing
or deleting `task-72-lifecycle-implementation`. The Test Build, install and removal scripts and the strict
manifest parser were reused; the Task 72 Xray manager and storage were not imported, because `main` already
carries the Task 79 launcher and a newer storage implementation. The §7 lifecycle harness of No. 80 is
implemented in the existing `cmd/vpmtestctl` on the real `ProcessManager`. At that point everything was
host-verified only: installation, removal, partial and repeated operations passed in an isolated root
(212 checks), the harness passed 28 checks with 1 blocked, the ARM64 Test Build was reproducible, and
E-05 had not been executed.
Report: `82-task72-testbuild-adaptation-report.md`. The branch was merged into `main` in
`56f385cf1554f2159c7ec826cc4b520ca78a5db1` (source `3b16e83`) after the Task 84 review. That merge
closed **B-1** (a supported Test Build installer is repository state) and **B-3** (the E-05 harness
is repository state) in `analysis/80-e05-target-integration-test-plan.md` §5. No other gate is
closed: B-2, B-5, B-6 and B-8 remain open at that point (B-7 was closed by Task 90), and B-9 is out of scope for E-05, not open:
reboot and package operations are not part of this window (`analysis/80` §5.1). At that point E-05 was still
unexecuted and nothing here was `Target-verified`; Task 103 executed it later.

**Current status of those two items (2026-12-09).** Task 78 is accepted and
merged (`c24f8c7`); its seven scenarios ran on the target, and the final E-05
transport evidence is in `analysis/103` §5.2. The Test Build from the Task 72
continuation was installed and removed on the target in Task 103, E-05 ran on
every mandatory row (`analysis/103` §5), and the product launch path is
implemented and verified on the target (`analysis/103` §4.3). The owner accepted
E-05 in Task 104; the Phase 2 exit gate is met.

## Current task status (2026-12-30, Task 230-R1)

- **Task 224:** accepted by the owner; merged history preserved. Phase 6 acceptance is not implied.
- **Task 225:** target test report supplied; its three Major findings (I-1 active-VPN Apply lock conflict, I-2 explicit recovery after partial component startup, I-3 immediate Stop→Start Xray lock race) remain open until Task 226 verification. Original report status and procedure deviation preserved in `analysis/234-task225-target-findings-record.md` (not independently re-verified here).
- **Task 226:** implementation, documentation, host/WSL2/race verification and non-APK Test Build/ARM64 builds complete on `work`; pending independent review and owner acceptance; see `analysis/235-phase6-task226-lifecycle-recovery-report.md`. The independent task 226 audit confirmed a Major fail-open diagnostic defect in the Test Build tooling; Task 226 historical status is preserved and is corrected by Task 227.
- **Task 227:** fail-closed PRESENT/ABSENT/UNKNOWN resource diagnostics implemented for Test Build installer/remover, with command-stub lifecycle tests; complete on `work`, pending independent review and owner acceptance; see `analysis/236-task227-fail-closed-diagnostics-report.md`. The independent Task 227 audit confirmed three Major defects (missing-manifest removal bypass, idempotent install bypass, incomplete output validation); Task 227 history is preserved and corrected by Task 228.
- **Task 228:** complete fail-closed diagnostics across missing-manifest removal, idempotent installation and strict nft/ip/fw4 output validation implemented on `work` with extended lifecycle scenarios 19–21; pending independent review and owner acceptance; see `analysis/237-task228-complete-fail-closed-diagnostics-report.md`.
- **Task 229:** complete fw4 JSON/schema validation, typed ordered ip rule/route validation and no-manifest process/PID/lock preflight implemented on `work` with lifecycle scenarios 22–24; pending independent review and owner acceptance; see `analysis/238-task229-complete-fail-closed-diagnostics-and-no-manifest-removal-report.md`. Task 228 history is preserved and corrected by Task 229.
- **Task 230:** Test Build lifecycle simplified on `work`: custom nft/ip text grammars and handwritten Awk JSON parser replaced with native `nft -j`/`ip -j` + target-present `jsonfilter` queries; process/PID/lock checks unified; missing/unusable-manifest `--all` uses fixed managed roots and payload allowlist with safety checks; lifecycle scenarios updated to focused JSON and missing-manifest coverage; pending independent review and owner acceptance; see `analysis/239-task230-simplified-test-build-lifecycle-report.md`. Task 229 history is preserved and its parser findings are eliminated by architectural replacement.
- **Task 230-R1:** audit findings M-230-01, M-230-02 and M-230-03 fixed on `work`: `/proc/self/mountinfo` mount-point protection in recursive cleanup and managed-root/preflight scanning (including bind mounts and fail-closed mount-table inspection); nested JSON structure/type validation using native `jsonfilter` type queries for nft tables/chains/rules, IPv4 rules and IPv4 routes; manifest directory removed last after cron cleanup and final checks. Pending independent review and owner acceptance; see `analysis/240-task230-r1-cleanup-safety-and-json-classification-report.md`. Task 230 history is preserved and remains not accepted.
- **Phase 6:** NOT ACCEPTED. No router operation, APK build or target traffic was performed by Task 226, Task 227, Task 228, Task 229, Task 230 or Task 230-R1. Router-side L1/L2/L3 validation remains pending.
