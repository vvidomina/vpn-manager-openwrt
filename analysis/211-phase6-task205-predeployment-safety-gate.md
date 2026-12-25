# Task 205 — Phase 6 Pre-Deployment Safety Gate (Tasks 202–204)

Date: 2026-12-25. Branch: `work`. Audited target: `4557c76003753d1ade6e073d8b19beb267d14fcf` (`work` = `origin/work`). Audit type: read-only, independent, evidence-based pre-deployment safety gate. No router access, no installation, no activation, no reboot, no project source/test/document change other than this report.

**Final verdict: FAIL.** The current combined Tasks 202–204 implementation is **not safe to install or activate on the Xiaomi AX3000T** in its present state. Confirmed Major defects exist in the IPv6 client packet path and in the approved fail-closed behavior (manual stop and startup/boot restoration with `direct_on_failure=false`), and mandatory recovery/observability and affected-connection requirements are not satisfied. This is a stop-condition outcome: defects are documented, not fixed, as required by the assignment.

## 1. Audit target and Git state

| Item | Value |
|---|---|
| Repository (Windows workspace) | `C:\Users\user\.config\freebuff-desktop\local-projects\5ff852a1-bd68-4c16-aaa9-537bcd63a909` |
| Branch / tracking | `work` tracking `origin/work` |
| Target HEAD | `4557c76003753d1ade6e073d8b19beb267d14fcf` ("Document Task 204 safe ubus startup and audit closure") |
| Remote `origin/work` | `4557c76003753d1ade6e073d8b19beb267d14fcf` (verified with `git ls-remote --heads origin work main`) |
| `main` / `origin/main` | `4ce3471c5468049f7b92ef388629e0520783b4af` (unchanged by this audit) |
| Audit range base | `5fe33de326960e46e945ad430fd32d8d4c4bb1b2` (parent of first Task 202 commit `72a0693`) |
| Working tree (start) | No tracked modifications; only preserved untracked `.wsl_tmp_config` and `task77-documentation-corrections.patch` |
| Working tree (end) | Same two untracked files preserved; this report is the only new file |

`work` still points to the accepted Task 204 state; no commits exist beyond `4557c76`. The accepted Tasks 202–204 state is therefore exactly the audited target. No unrelated or uncommitted tracked changes exist in the audited range.

### Commits in the audited range (`5fe33de..4557c76`)

| Commit | Subject |
|---|---|
| `72a069355978e49070ac71ea8727af4f543ec78c` | Implement verified DIRECT fallback on unexpected Xray exit (Task 202) |
| `c478112fda3f105ba77032a722f5666e511d6ff9` | Protect router-local management traffic and order API before activation (Task 203) |
| `ca5d3a01fcac55c371adff31b715334833d475da` | Fix namespace local-bypass test variable shadowing |
| `91ef6669961aa46cb445c5c3298d26a22f8082be` | Refuse component startup without a registered management API (Task 204) |
| `6ea44de135773ea309e4ef6524c03cf369d349a9` | Harden ubus handler installation until registration completes |
| `ca85716642c2f9ba9c71dc050de66ef5978eb071` | Document Task 203 management-plane remediation and incident evidence |
| `4557c76003753d1ade6e073d8b19beb267d14fcf` | Document Task 204 safe ubus startup and audit closure |

### Changed files (`git diff --name-status 5fe33de..4557c76`)

28 files changed, +2671 / −103:

- Production: `cmd/vpnmand/main.go`, `cmd/vpnmand/policy_integration.go`, `internal/policy/backend.go`, `internal/policy/coordinator.go`, `internal/policy/plan.go`, `internal/policy/policy.go`.
- Tests: `cmd/vpnmand/{main,policy_integration}_test.go`, `cmd/vpnmand/task203_test.go`, `cmd/vpnmand/task204_test.go`, `internal/policy/{backend,fake,namespace_linux,nft}_test.go`, `internal/policy/task202_test.go`, `internal/policy/task203_test.go`, `internal/ubus/server_test.go`, `internal/ubus/task204_test.go`.
- Documentation: `AGENTS.md`, `ROADMAP.md`, `analysis/{14,17,18,20,23,208,209,210}`.
- **Not changed by Tasks 202–204:** `internal/xray/*`, `files/init.d/vpnmanager`, firewall4 admission payload, and Flow Offload probe/exec code. Target evidence for those unchanged pieces is reused only where stated in §12.

### Reproduction environment

- Independent copy of the exact `4557c76` workspace in WSL2 at `/root/task205-src` (the existing WSL repository `/home/user/work/vpn-manager-openwrt` was stale at `6ea44de` and was not used for the new runs; `/tmp` was not persistent across WSL invocations).
- WSL2 Ubuntu 24.04.5, `Linux 6.18.58.1-microsoft-standard-WSL2`, Go `1.27.4 linux/amd64`.
- Namespace and packet tests ran as root inside a fresh `unshare -n` network namespace with only `lo` enabled; the host WSL network namespace was not used for packet tests. WSL host state was checked clean after the earlier non-isolated attempt: no project links/tables; `ip_forward=0`, `all/rp_filter=0`, `default/rp_filter=2`, `bridge-nf-call-iptables=1`.
- Target AX3000T (OpenWrt 25.12.6, aarch64 Cortex-A53, kernel 6.12.112) was **not accessed** in Task 205.

## 2. Executive conclusion

**Verdict: FAIL.**

The Task 203/204 management-plane startup gate is correctly implemented: ubus registration of all 13 objects completes before `Core.Start`, the API handler is installed only after `Ready`, every refused startup path exits non-zero before `Core.Start`, and the IPv4 prerouting chain performs `fib daddr type local return` before any set lookup, mark, TPROXY statement or terminal drop. Host full/race tests, isolated namespace tests and the ARM64 cross-build pass. Normal IPv4 forwarding, UDP allowlist, DNS exclusion, Always DIRECT bypass, firewall4 admission, Flow Offload refusal, rollback on normal failures, and the unexpected-Xray-exit DIRECT/fail-closed paths are source-confirmed and reproduced in host/namespace tests.

However, the gate fails because confirmed Major defects remain:

1. **M-01 (Major, confirmed by source and isolated namespace reproduction):** the `inet vpnmanager` capture/DIRECT table applies IPv4 TPROXY rules to IPv6. Forwarded IPv6 TCP and allowlisted IPv6 UDP enter `tproxy_tcp`/`tproxy_udp`, the IPv4-family `tproxy ip to` expression breaks, and the next rule is terminal `drop`. VPN-intended IPv6 TCP and allowlisted UDP are blackholed while capture is active, contrary to the approved IPv6 exclusion. Isolated namespace counters recorded 1 dropped IPv6 TCP packet and 1 dropped IPv6 UDP packet; baseline (without the table) passed.
2. **M-02 (Major, confirmed by source and existing test):** manual stop (`vpnmanager.disable`) with `direct_on_failure=false` unconditionally removes interception and then stops Xray. VPN-intended traffic becomes DIRECT instead of blocked. This violates D-22, REQ-196, REQ-201 and scenario 241; the existing test asserts the unconditional removal.
3. **M-03 (Major, confirmed by source):** with intent enabled and `direct_on_failure=false`, startup has no fail-closed policy until capture Apply succeeds. Traffic is DIRECT during the startup window and remains DIRECT indefinitely when Xray configuration is absent or Xray start fails (daemon remains degraded/not-ready or ready without capture). This violates D-22, REQ-196, REQ-202 and scenario 242.
4. **M-04 (Major, confirmed by source):** after a failed initial Apply whose cleanup also fails (`POLICY_EMERGENCY`), `Coordinator.applied` stays false, so `Coordinator.Remove`/`Stop` is a no-op and `Core.Start` does not stop the failed policy component. The backend's own error says "explicit Remove is required", but no API/ubus path can invoke it; a restart sees a pre-existing owned table and refuses Apply. The same coordinator no-op leaves residual project table/routing after an unexpected daemon exit; only reboot or manual kernel cleanup clears it. `vpnmanager.status` exposes no policy generation/applied/emergency/mismatch fields. This is a partial-initialization/rollback/recovery defect (REQ-197/198/212/236, scenario 268 untested).
5. **M-05 (Major, missing mandatory implementation):** D-28/REQ-204 affected-connection termination is absent. Production code contains no `conntrack` handling (grep of `internal` and `cmd` production Go files is empty), so policy changes affect packets/flows only through nft/conntrack behavior; no exact affected MAC/tuple termination mechanism and no refusal-when-unverifiable path exists. Target `TV-05` was never tested.

In addition, target validation of the current combined Tasks 202–204 build is **NOT TESTED** on the AX3000T (no router access authorized). Passing host, race, namespace and ARM64 build checks do not establish target safety, and do not override the confirmed Major defects. Per the task stop conditions, the audit stops at FAIL; fixes and target re-audit require separate owner authorization.

**Deployment recommendation:** Do **not** install, enable, start or activate the current `4557c76` build on the AX3000T. Fix M-01–M-05 (or obtain an explicit, documented owner risk decision where a defect is accepted as a known limitation, which has not been given here), then repeat an independent safety gate including target validation.

## 3. Git scope and changed-file summary

- Base `5fe33de326960e46e945ad430fd32d8d4c4bb1b2` → target `4557c76003753d1ade6e073d8b19beb267d14fcf`.
- 7 commits: Task 202 (`72a0693`), Task 203 (`c478112`, `ca5d3a0`, docs `ca85716`), Task 204 (`91ef666`, `6ea44de`, docs `4557c76`).
- Scope of production behavior changes:
  - Task 202: `handleUnexpectedXrayExit` explicit `ModeDirect`/fail-closed transition, `Coordinator.HandleUnexpectedExit`, backend direct plan.
  - Task 203: prerouting `fib daddr type local return`, readback/verification of the bypass, startup API ordering.
  - Task 204: startup ubus gate, handler installation after `Ready`, transport cleanup on refusal, health/readiness tests.
- No code change to `internal/xray`, `internal/api` (status/Flow Offload field behavior), Flow Offload capability probes, `files/init.d/vpnmanager`, or packaging in this range. The API still does not implement `vpnmanager.policy.status` or `set_udp` (registry entries exist; dispatcher has no `vpnmanager.policy` case).
- Working tree contains no tracked edits; `.wsl_tmp_config` and `task77-documentation-corrections.patch` remain untracked and untouched. This report `analysis/211-phase6-task205-predeployment-safety-gate.md` is the only file created by Task 205.

## 4. Normative requirements traceability

Requirement text below is taken from `analysis/14-stage2-decisions.md` (D-16, D-22, D-23, D-25, D-26, D-28, D-54, D-55) and `analysis/17-requirements-matrix.md` (REQ-010/011, REQ-196…REQ-244). Only existing IDs are used.

| ID | Requirement (exact text or meaning) | Implementation location | Evidence (Task 205 or reused) | Result | Remaining gap |
|---|---|---|---|---|---|
| D-16 | Unexpected Xray termination: `vpnmand` survives, no automatic Xray restart, state `DEGRADED/ENGINE_DOWN`, recovery only by explicit admin action; D-22/D-26 refine rules 10–11 for configured `direct_on_failure` | `internal/xray/process.go` wait/OnExit; `cmd/vpnmand/policy_integration.go` 78–145; `internal/policy/coordinator.go` HandleUnexpectedExit | Full/race tests; `TestTask202UnexpectedExit*`, `TestNamespaceTask202DirectFallbackAndRecovery`; source `no automatic restart` log and no watchdog | PASS | Target current build NOT TESTED; M-02/M-03 affect manual stop/start, not unexpected-exit path |
| D-22 | DIRECT setting governs all servers unavailable, unexpected Xray termination, explicit user stop and boot restoration after `vpnmand` starts; enabled allows DIRECT, disabled blocks VPN-intended traffic; Always DIRECT remains DIRECT; never authorizes DIRECT for Policy Manager failure | `policy_integration.go` `Enable`/`Disable`; `coordinator.go` `Start`/`HandleUnexpectedExit`; `backend.go` | Source and `TestPolicyRuntimeDisableRemovesInterceptionBeforeStoppingListener` (asserts unconditional removal); startup source; grep no conntrack | FAIL | M-02 manual stop false leaks DIRECT; M-03 boot/startup false has no fail-closed policy; unexpected-exit path itself passes |
| D-23 | Apply failure preserves/restores last policy; no previous → inactive, not reported protected; failed rollback → explicit `POLICY_EMERGENCY`, never silently remove interception/DIRECT; recovery explicit, observable, consistent | `internal/policy/backend.go` Apply/failApply/setEmergency/Remove | `TestNamespaceTPROXYListenerGatingStalePartialFailureAndRollback`, fake backend tests, full suite | PARTIAL | Normal rollback PASS; emergency residual is unreachable from API (`Coordinator.Remove` no-op when `!applied`, M-04); recovery requires reboot/manual cleanup; emergency state not in status |
| D-26 | Automatic Xray restart postponed; no retry/watchdog/loop; approved DIRECT/blocking behavior on unexpected exit; `vpnmand` available; recovery explicit | `internal/xray/process.go`, `policy_integration.go`, `main.go` OnExit | Source; Task 202 tests; full/race suite | PASS | Target current build NOT TESTED |
| D-54 | Both Software and Hardware Flow Offload disabled before TPROXY; user disables manually; VPN Manager never changes UCI; Dashboard warns on enabled/unknown, never shows unknown as disabled; Policy Manager refuses Stage/Apply when either enabled or unknown | `internal/policy/capability.go`, `exec.go` FlowOffloadConfig, `backend.go` capabilityIssues; `internal/api/features.go` flowOffloadResult | `TestFlowOffloadCapabilityStates`, `TestStatusFlowOffloadMatchesCapabilityResult`; full suite; Task 201 target (old build) both-disabled allowed and warning shown | PASS (host/source) | Target enabled/unknown refusal and malformed/unknown config on target NOT TESTED; current code unchanged in this area since Task 201 |
| D-55 | Router-local traffic never routed into client TPROXY; `fib daddr type local return` before set lookups/TPROXY, installed atomically, read back/verified, failure rolls back/removes; ubus completes before any component; failed registration prevents startup; empty `-ubus-socket` enabled intent refuses; disabled diagnostic mode non-intercepting | `internal/policy/plan.go` 296–300, 333–337; `backend.go` verifyPlanStatus/checkFw4Input; `cmd/vpnmand/main.go` ubus gate | `TestTask203*`, `TestTask204*`, namespace tests, full/race; source | PASS (implemented/verified host+namespace) | Target current build NOT TESTED; startup diagnostic mode `Ready` claim nuance in Task 204 report (`analysis/210` m-2) accepted |
| REQ-010 | "v1 processes user VPN traffic only over IPv4"; acceptance: "No IPv4 policy applied to IPv6 addresses; no project IPv6 chains" | `internal/policy/plan.go` uses `table inet vpnmanager` and IPv4-family TPROXY inside `inet` chains | Source lines 19, 270–373; isolated IPv6 namespace experiment: counters `1 packets/80 bytes drop` TCP, `1 packets/49 bytes drop` UDP | FAIL | **M-01**: IPv6 forwarded TCP and allowlisted IPv6 UDP are matched and dropped by project policy |
| REQ-011 | IPv6 bypass risk accepted; IPv6 subsystem/settings not changed; Guard not implemented; `analysis/18` §7.3.1: "client IPv6 traffic is not intercepted and goes by standard routing" | No UCI IPv6 writes; `plan.go` inet rules | Source; `analysis/18`; IPv6 experiment | PARTIAL | No IPv6 config change, but IPv6 client traffic is intercepted/dropped instead of standard routing (M-01) |
| REQ-196 | VPN failure/manual-stop DIRECT or blocking behavior: setting governs all servers unavailable, unexpected Xray termination, explicit user stop, VPN restoration after start; disabled blocks; Always DIRECT remains DIRECT; engine failure distinct from Policy Manager failure | `policy_integration.go`; `coordinator.go`; engine `fallbackTag`/blackhole | Task 202 unexpected-exit tests; source for manual stop/startup | FAIL | M-02, M-03; unexpected-exit and Policy Manager failure boundary pass |
| REQ-197 | Policy application failure: preserve/restore last policy; no previous → inactive, not reported active/protected; failed apply never success; no silent removal/DIRECT | `backend.go` Apply/failApply; `policy_integration.go` Enable | Fake/namespace rollback tests; source | PARTIAL | Failed update restores last policy; initial failure leaves no interception (inactive) but no fail-closed policy for `direct_on_failure=false` (M-03); emergency cleanup gap M-04 |
| REQ-198 | Failed rollback: explicit `DEGRADED/POLICY_EMERGENCY`, report critical error, never silently remove interception or transition to DIRECT; `direct_on_failure` not used; recovery explicit/observable/consistent | `backend.go` setEmergency/messages; `coordinator.go`; `main.go`; API status | Backend tests/source; API status has no policy fields | PARTIAL | Backend enters emergency and preserves/tries to preserve policy; `Coordinator.Remove` no-op makes "explicit Remove" unreachable; no policy emergency/generation/mismatch fields in status (M-04, m-01) |
| REQ-200 | Xray engine failure: no automatic restart/retry/watchdog; `vpnmand` survives for diagnostics; explicit recovery; approved DIRECT/blocking behavior | `process.go`, `policy_integration.go` | Task 202 tests, namespace direct fallback/recovery, full/race | PASS | Target current build NOT TESTED |
| REQ-201 | Manual VPN stop: enabled → VPN-intended DIRECT; disabled → blocked; Always DIRECT continues; UI identifies user stop, not crash | `policy_integration.go` Disable; `features.go` disable; `coordinator.go` Remove | Source; `TestPolicyRuntimeDisableRemovesInterceptionBeforeStoppingListener`; no test for `false`; scenario 241 NOT TESTED | FAIL | M-02: disabled setting removes interception and goes DIRECT |
| REQ-202 | Early-boot limitation: approved behavior applies after VPN Manager starts; no pre-start protection; no protection claim before policy initialized; after start follow autostart/DIRECT settings | `coordinator.go` Start; `main.go`; D-25 | Source; scenario 242 NOT TESTED | FAIL | M-03: after start with intent enabled and `direct_on_failure=false`, no fail-closed policy while Xray not running/not ready or failed |
| REQ-204 | Immediate policy changes with termination of only affected existing connections; no global conntrack flush; exact affected MAC/tuple identification and termination verified; refuse if exact safe termination cannot be guaranteed | No production implementation (`grep -rn conntrack internal cmd --include='*.go'` excluding tests: no matches) | Source grep; `ROADMAP.md` line 762; `analysis/11` §3 item 8; TV-05 not tested | FAIL | M-05: mandatory mechanism absent; no global flush either |
| REQ-209 | Firewall4 lifecycle: own `inet vpnmanager`, never modify `inet fw4`/global config; specify/verify priority, INPUT acceptance, `fw4 reload/restart`, firewall stop/flush, cleanup on shutdown, recovery after daemon failure and foreign modification | `internal/policy/fw4.go`, `backend.go`; package file `files/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft` | Host/fake/namespace fw4 refusal tests; Task 201 target old build; source | PARTIAL | Target `fw4 reload/restart`, firewall flush, daemon-crash orphan cleanup NOT TESTED for current build; M-04 residual cleanup |
| REQ-210 | TPROXY listener readiness/no dead port: verify listener ready before apply; re-check in status; `IP_TRANSPARENT`, original destination, fwmark/ip rule/local route; missing listener → explicit terminal drop; clean shutdown order | `internal/xray/tproxy_readiness.go`; `coordinator.go` waitForReadiness; `plan.go` tproxy + drop; component order policy before Xray stop | `TestRealXrayTProxyReadiness` PASS (host namespace, AMD64 Xray 26.11.9); namespace listener gating/rollback; Task 201 target old build | PASS (host/namespace) | Target current build NOT TESTED; status does not re-expose structured listener mismatch (m-01) |
| REQ-211 | `br_netfilter` compatibility gate: inspect module/sysctls and bridged path; never modify; refuse activation if incompatible; target state recorded until authorized | `backend.go` capabilityIssues (refuses enabled `br_netfilter`) | Source; namespace tests; Task 200 read-only target inventory observed absent (reused as historical) | PASS (source/host) | Target current build packet path with real bridge/AP NOT TESTED (`TV-01`) |
| REQ-212 | Separate state/diagnostic facts: desired policy, applied generation, engine health, observed health, derived fallback distinct; expose reason, generation, last applied, listener/policy mismatch, fallback cause | `internal/api/features.go` statusResult/flowOffloadResult; `vpnmanager.status` | Source inspection: status has state/reason/process/observability/selection/flow_offload; no policy generation/applied/emergency/mismatch; `vpnmanager.policy` registered in ACL but unimplemented | PARTIAL | m-01: policy generation/applied/listener mismatch/fallback cause/emergency not exposed through API/status |
| REQ-235 | Structured listener readiness snapshot: PID/start time, active config generation and SHA-256, expected address/port, separate TCP/UDP socket and `IP_TRANSPARENT`, snapshot ID/time; positive only with all proofs | `internal/xray/tproxy_readiness.go`, `tproxy_linux.go` | `TestRealXrayTProxyReadiness` PASS (WSL namespace, real Xray 26.11.9 AMD64 main build); namespace tests; Task 201 target old build readiness gate passed | PASS (host/namespace) | Target current build NOT TESTED; target ARM64 `IP_TRANSPARENT` direct helper not available in Task 201 either |
| REQ-236 | Policy Manager production integration/lifecycle: real backend; Stage side-effect-free; Apply validates plan/generation/ownership/capabilities/fresh readiness; safe ordering/atomic batch/verify; ownership-safe idempotent Remove; planned Xray stop/restart removes interception before listener stops; unexpected Xray loss leaves fail-closed policy; recovery only after fresh readiness + Apply | `cmd/vpnmand/main.go` 364–404; `internal/policy/{backend,coordinator,plan}.go` | Full/race; Task 203 namespace tests; Task 204 lifecycle tests | PARTIAL | Normal lifecycle PASS; manual stop false behavior (M-02) and unreachable emergency Remove (M-04) violate lifecycle completeness; target NOT TESTED |
| REQ-237 | Firewall4 INPUT admission: package-owned chain-pre file, single narrow rule `meta mark 0x1000 iifname "br-lan" meta l4proto { tcp, udp } accept comment "vpnmanager:tproxy-input"`; exact rule verified before blocking/diverting; no broad accept/fw4 ownership; target activation NOT TESTED | `files/.../90-vpnmanager-tproxy.nft`; `internal/policy/fw4.go`; `backend.go` | Namespace fw4 refusal/admission tests; fake fw4 exact-rule tests; Task 201 target old build verified active rule at line 5 before LAN jumps; source | PASS (host/namespace; reused target old build) | Target current build admission rule/fw4 reload NOT TESTED |
| REQ-239 | Router-local exclusion: `fib daddr type local return` after ingress matching and before Always DIRECT/DNS/TPROXY; all router-local IPv4 destinations bypass; forwarded traffic, Always DIRECT, DNS/53, UDP policy, router-originated DIRECT unchanged | `plan.go` 295–300 (Direct), 333–337 (Capture); verified in verifyPlanStatus | `TestTask203ManagementPlaneBypassInCaptureAndDirect`, namespace path/rollback/refusal tests, full suite; IPv6 local packet experiment | PASS (IPv4 router-local) | Target current build NOT TESTED; M-01 is forwarded IPv6, not router-local bypass |
| REQ-240 | Bypass installed atomically with generation and read back; missing/malformed/unsupported/unverifiable protection fails Apply safely; failed initial Apply removes table/routing; failed update restores previous verified generation; rollback/removal preserve foreign state | `backend.go` verifyPlanStatus, failApply, cleanupFailedInitialApply, Remove; `internal/policy/plan.go` | `TestTask203MissingLocalBypassFailsApplyAndRollsBack`, `TestTask203UnsupportedFibFailsStageBeforeKernelChange`, namespace listener gating/rollback and foreign/fw4 refusal | PARTIAL | Normal failure/rollback PASS; failed cleanup emergency path cannot be cleaned via API (M-04); target NOT TESTED |
| REQ-241 | Safe startup ordering: complete API/ubus registration before `Core.Start`, Xray, Policy Manager; failed/unavailable registration (empty socket, connection failure, rejection, partial, timeout, cancellation) prevents startup/interception, exits non-zero, releases transport, settings unchanged; persisted enabled cannot apply before bypass; failures observable | `cmd/vpnmand/main.go` 475–575; `internal/ubus/server.go`; `cmd/vpnmand/task204_test.go` | Full suite; focused `TestTask203/TestTask204` PASS; source `Core.Start` single call after `Ready` | PASS (host tests) | Target cold boot/real procd/ubusd timing NOT TESTED |
| REQ-242 | Recovery must not depend on `nohup`/`setsid`/arbitrary sleep/SSH race; uses supported OpenWrt lifecycle/API paths; Task 203 emergency reboot was recovery action only | No helpers installed; procd init script; docs | Source/packaging inspection; Task 203 report | PASS (design) | Recovery from emergency residual/crash relies on reboot/manual cleanup rather than API (M-04); target untested |
| REQ-244 | Explicitly disabled management API with disabled intent: empty `-ubus-socket` + disabled/invalid intent preserves diagnostic startup without ubus; Xray not started; Policy Manager does not Apply; no `Ready` claim/interception activation; settings unchanged | `cmd/vpnmand/main.go` 517, 566–585; tests | `TestTask204EmptyUbusWithDisabledIntentPreservesDiagnosticStartup`, `TestTask204InvalidSettingsWithEmptyUbusStaysDiagnostic`; full suite | PASS (host tests) | Target NOT TESTED |

## 5. Packet-path analysis

Generated project rules (capture mode) in `internal/policy/plan.go`, table `inet vpnmanager`, chain `prerouting`, hook `prerouting`, priority `-145` (after fw4 mangle `-150`, before dstnat `-100`), policy `accept`. There is **no OUTPUT chain**; router-originated traffic is not intercepted. The capture chain applies the following tests in order:

1. `iifname != "br-lan" return` — only LAN ingress is intercepted.
2. `fib daddr type local return` — all router-local destinations bypass before sets/mark/TPROXY.
3. `ether saddr @always_direct return` — Always DIRECT devices bypass.
4. `udp dport 53 return` and `tcp dport 53 return` — DNS always DIRECT.
5. `ether saddr != @proxy_clients return` only when ProxyMACs is non-empty (production is empty).
6. `udp dport @udp_allow goto tproxy_udp` — allowlisted UDP.
7. `meta l4proto udp return` — all other UDP DIRECT.
8. `meta l4proto tcp goto tproxy_tcp`.
9. `return`.

`chain tproxy_tcp` and `chain tproxy_udp` each contain:
- `meta l4proto tcp/udp tproxy ip to 127.0.0.1:18081 meta mark set 0x1000 accept`
- `drop` (terminal).

Routing: `ip rule fwmark 0x1000 lookup 1000`; table 1000 contains `local default dev lo` (local route), so marked packets are delivered to the transparent Xray socket. `fw4` chain-pre file renders the exact admission rule `meta mark 0x1000 iifname "br-lan" meta l4proto { tcp, udp } accept comment "vpnmanager:tproxy-input"` at the start of `inet fw4 input`, so TPROXY-delivered traffic is not dropped by fw4's input policy.

### Path-by-path results

| # | Path | Result | Evidence |
|---|---|---|---|
| 1 | LAN client TCP/UDP intended for PROXY | PASS (IPv4): goto tproxy chain, mark 0x1000, local table 1000, Xray `tproxy-in`, original destination preserved | Namespace `TestNamespaceTPROXYPacketPath`; Task 201 target old build TCP/UDP TPROXY; REQ-238 |
| 2 | LAN client traffic intended for DIRECT | PASS: non-allowlisted UDP returns and is accepted by policy; profile DIRECT rules are applied by Xray for PROXY-classified flows | Namespace and Task 201 target old build |
| 3 | Always DIRECT devices | PASS: `always_direct` return before mark/TPROXY | Namespace; Task 201 target old build |
| 4 | Traffic addressed to router LAN IPv4 addresses (SSH, LuCI, other local TCP/UDP) | PASS: `fib daddr type local return` before set lookup/mark/TPROXY; no mark assigned; local delivery | `TestTask203ManagementPlaneBypassInCaptureAndDirect`; namespace `TestNamespaceTPROXYForeignAndFW4Refusal`; IPv6 local experiment also passed via `fib daddr type local` |
| 5 | Traffic addressed to other local addresses | PASS: bypassed when `fib` reports local; forwarded client traffic to non-local addresses is unaffected and can be captured | Source and namespace tests |
| 6 | Router-originated traffic | PASS: no OUTPUT chain; router egress uses main table and is DIRECT; Xray upstream/observatory probes are not seen on br-lan ingress | Source; Task 201 target old build |
| 7 | DNS port 53 exclusions | PASS: UDP/TCP 53 return before TPROXY | Namespace; Task 201 target old build |
| 8 | UDP default DIRECT and configured allowlist | PASS (IPv4): non-allowlisted UDP returns and is accepted; allowlisted ports goto tproxy_udp | Namespace; Task 201 target old build |
| 9 | Traffic when Xray is unavailable | PASS for unexpected exit with fail-closed policy: terminal `drop` remains and marked traffic is dropped (no listener → TPROXY expression breaks and the terminal drop applies); DNS/Always DIRECT still work | `TestNamespaceTPROXYListenerGatingStalePartialFailureAndRollback`; Task 201 target old build (policy table remained, traffic timed out) |
| 10 | Traffic when Policy Manager is degraded or unavailable | PARTIAL: existing capture table stays fail-closed; a failed initial Apply leaves no table, so traffic is DIRECT (inactive). This is the intended REQ-197 inactive state, but for `direct_on_failure=false` the same condition leaves VPN-intended traffic DIRECT until successful Apply (M-03) | Source and tests |
| 11 | Existing connections during apply, disable, failure and recovery | NOT VERIFIED: no conntrack termination mechanism exists in production code; policy changes affect packets through nft/conntrack behavior only; affected-flow termination is not implemented (M-05) | Production grep empty; TV-05 not tested |

### IPv6 finding (M-01)

The table family is `inet`, so the same prerouting chain matches IPv6 packets. In capture mode the final rules are `meta l4proto tcp goto tproxy_tcp` and `udp dport @udp_allow goto tproxy_udp`. Both tproxy chains contain `tproxy ip to 127.0.0.1:18081 ... accept`, followed by `drop`. For IPv6 packets:

- `fib daddr type local` still returns for router-local IPv6, so router-local IPv6 management traffic is not dropped (isolated experiment showed no counter increment in the tproxy chains for local traffic).
- Always DIRECT, DNS/53, non-allowlisted UDP and router-originated traffic are unaffected.
- **Forwarded IPv6 TCP and allowlisted IPv6 UDP enter the tproxy chain, the IPv4-family TPROXY expression breaks, and the next rule is terminal `drop`.**

Isolated namespace experiment (`unshare -n`, exact capture rules, no Xray listener): baseline forwarded TCP6 to `fd00:2::2:8080` succeeded and allowlisted UDP6 6000 succeeded. After loading the project capture rules, both timed out. Counters after the experiment: `chain tproxy_tcp ... counter packets 1 bytes 80 drop`, `chain tproxy_udp ... counter packets 1 bytes 49 drop`. The same experiment also showed local router TCP6 to `fd00:1::1:2222` did not increment the counter (earlier run with a server present showed it succeeding), confirming that `fib daddr type local return` works for IPv6 local delivery.

This violates REQ-010 ("No IPv4 policy applied to IPv6 addresses; no project IPv6 chains"), REQ-011 and `analysis/18` §7.3.1 ("client IPv6 traffic is not intercepted and goes by standard routing"). It also violates the stated IPv6 v1 exclusion: no IPv6 subsystem/settings are changed, but IPv6 client traffic is blackholed rather than left to standard routing.

## 6. Management-plane analysis

### IPv4 management plane

- SSH TCP/22 and LuCI HTTP/HTTPS to router IPv4 LAN addresses match `fib daddr type local return` before any set lookup, mark or TPROXY; no mark is assigned, so the packet is delivered locally through the main table and fw4 input rules. The INPUT admission rule is not the safety proof: management traffic never receives mark 0x1000.
- `fib daddr type local` is read back and verified in `verifyPlanStatus`; missing/malformed/unverifiable protection fails Apply and restores/removes the table (`TestTask203MissingLocalBypassFailsApplyAndRollsBack`, `TestTask203UnsupportedFibFailsStageBeforeKernelChange`).
- Startup gate (`REQ-241`) prevents any component from running when ubus is disabled/unavailable/partial/timed out/cancelled/empty with enabled intent, so no interception can be applied without the management API.
- Direct-mode and capture-mode both contain the local bypass (`TestTask203ManagementPlaneBypassInCaptureAndDirect`).
- Always DIRECT, DNS/53 and non-allowlisted UDP are unaffected.

### IPv6 management plane

- Router-local IPv6 bypass also works (isolated experiment: no counter increment in tproxy chains; earlier run showed local TCP6 succeeding). However, target kernel 6.12 behavior for `fib daddr type local` with IPv6 is not verified on the AX3000T.
- Forwarded IPv6 client traffic is dropped (M-01), so IPv6 management to non-router destinations and IPv6-only services are affected while capture is active.

### Firewall4 admission and reload

- Package file SHA-256 `93067419...` (Task 201 target evidence, old build) renders the exact admission rule at the start of `inet fw4 input`; Policy Manager verifies the exact active rule before any blocking/diverting rule and exempts only that exact rule from foreign mark scan.
- If the project table remains but the admission rule later disappears (for example package removal or a fw4 reload that no longer includes the package file), marked TPROXY traffic reaches fw4 input and is dropped (fail-closed for VPN-intended traffic; management traffic, which is not marked, remains deliverable). The current code verifies the admission rule only at Apply time; no runtime re-check or fw4 change notification exists. Target current-build fw4 reload/restart was not tested.

### Partial initialization and startup failure

- Apply is atomic per backend: routing support first, one atomic nft batch, then readback verification; missing local bypass or malformed admission fails Apply and restores/removes the table.
- If the initial Apply fails, `failApply` removes only what that attempt created and verifies kernel state; foreign resources are never touched.
- If that cleanup also fails, the backend enters `POLICY_EMERGENCY` and keeps the residual state (M-04). The coordinator's `applied` flag remains false, so `Remove`/`Stop` cannot clean it, and the next start refuses the pre-existing owned table.
- The daemon publishes a DEGRADED reason containing the policy error text, but status has no policy generation/applied/emergency fields (m-01).

## 7. Startup and full lifecycle analysis

Component order in `main.go`: `deviceMgr`, `sub`, `profiles`, `txn`, `xray`, `policy`. Stop order is reverse, so policy is removed before the Xray listener stops.

| Lifecycle state | Processes alive | Xray running? | Policy/nft state | Traffic | Management access | Observable | Recovery |
|---|---|---|---|---|---|---|---|
| Intent disabled at boot | vpnmand only | No | No project table/rule/route | DIRECT | Available (no interception) | `DISABLED_BY_USER`, reason `intent=disabled` | Enable operation |
| Intent enabled, ubus complete, Xray starts, policy applies | vpnmand + xray | Yes | Capture table generation N with local bypass and mark/route | PROXY for follow devices, DIRECT for Always DIRECT/DNS/non-allowlisted UDP | Available | `ACTIVE` after readiness proof; process/observability/selection status | Disable operation / unexpected exit path |
| Intent enabled, Xray config absent | vpnmand only | No | No project table/rule/route | DIRECT (M-03) | Available | `intent=enabled` with no capture policy; Core ready | Add config then explicit enable |
| Intent enabled, Xray start fails | vpnmand | No | No project table/rule/route (if failure before policy) | DIRECT (M-03) | Available | Core returns degraded, component error logged | Fix cause and restart |
| ubus unavailable/empty with enabled intent | vpnmand exits 1 before `Core.Start` | No | No project table/rule/route | DIRECT (no interception) | Available (daemon exits, procd respawn) | Exit 1, refusal log, settings unchanged | Fix ubus/socket or reboot |
| Partial ubus registration | vpnmand exits 1 at 5 s deadline | No | No project table/rule/route | DIRECT | Available | Timeout log, settings unchanged | Fix ubusd |
| Apply failure with cleanup success | vpnmand (+ xray if started) | Yes (started before Apply) | Previous policy restored or no table (initial) | Previous policy or DIRECT | Available | Error returned to operation; DEGRADED if component start fails | Retry enable |
| Apply failure with cleanup failure | vpnmand + xray | Yes until stopped by Enable rollback | Residual project table/routing (emergency) | Fail-closed if residual table remains; management bypass remains | Available | DEGRADED reason; no policy fields (M-04) | Reboot or manual kernel cleanup |
| Unexpected Xray exit, `direct_on_failure=true` | vpnmand | No | ModeDirect table (terminal accept for tcp/udp) | DIRECT fallback | Available | `DEGRADED/ENGINE_DOWN` | Explicit enable |
| Unexpected Xray exit, `direct_on_failure=false` | vpnmand | No | Capture table with terminal drop remains | Blocked | Available | `DEGRADED/ENGINE_DOWN` | Explicit enable |
| Manual disable, `direct_on_failure=false` | vpnmand | No | **Interception removed** (M-02) | DIRECT (fail-open) | Available | `DISABLED_BY_USER` | None while state is disabled |
| Daemon crash with residual table | procd respawns vpnmand; orphan xray may hold lock | Orphan may remain | Residual project table/routing | Fail-closed or orphan policy, depending on orphan | Available | Degraded refusal names lock/orphan; no policy fields | Reboot or manual cleanup (scenario 145/268 NOT TESTED) |
| Shutdown/disable | vpnmand stops | Stopped | Table/rule/route/mark removed by `Coordinator.Stop` | DIRECT (no interception) | Available | `DISABLED_BY_USER` | Enable operation |

Procd owns only `vpnmand` (`respawn 3600 5 5`, `term_timeout 20`). Xray is a child of `vpnmand` and is not respawned independently. The Xray child is not killed automatically when `vpnmand` dies; it can survive as an orphan holding the lock, and a new daemon refuses to adopt or kill it. This is the approved Q-8 behavior, but it makes daemon-crash recovery depend on reboot or manual cleanup for both the orphan process and the residual project table (M-04).

## 8. DIRECT fallback and fail-closed analysis

### Unexpected Xray exit

- Source: `xray.OnExit` calls `handleUnexpectedXrayExit`, which calls `coord.HandleUnexpectedExit`; `coord.DirectOnFailure` reads the saved setting; `Outcome.FailClosed`/`ModeDirect` is verified by the backend before state is published. `vpnmand` does not restart Xray; `m.logError("xray exited unexpectedly; no automatic restart")`. No retry/watchdog/timer exists.
- `direct_on_failure=true`: backend applies `ModeDirect` policy; VPN-intended TCP/UDP accept (DIRECT), Always DIRECT and DNS/53 unchanged; state `DEGRADED/ENGINE_DOWN`.
- `direct_on_failure=false`: capture policy remains with terminal drop; VPN-intended traffic is blocked; Always DIRECT still works; state `DEGRADED/ENGINE_DOWN`.
- Policy Manager failure never uses `direct_on_failure`: `EngineDownOutcome` is separate from `Coordinator.Apply` failure; failed apply never becomes DIRECT and never reports success (REQ-197/198).
- Evidence: `TestTask202UnexpectedExitDirectFallback`, `TestTask202UnexpectedExitFailClosed`, `TestTask202PolicyFailureBoundary`, `TestTask202RecoveryAndStaleCallback`, `TestNamespaceTask202DirectFallbackAndRecovery`; Task 201 target old build fail-closed test.

### Manual stop (M-02)

`policyRuntime.Disable` (`cmd/vpnmand/policy_integration.go` lines 178–188) calls `coord.Remove` and then `Runtime.Disable`. `Coordinator.Remove` deletes the project table/rule/route/mark regardless of `direct_on_failure`. Consequently:

- With `direct_on_failure=true`, manual stop correctly produces DIRECT for VPN-intended traffic.
- With `direct_on_failure=false`, manual stop removes interception and stops Xray, so VPN-intended traffic becomes DIRECT. This contradicts D-22, REQ-196 and REQ-201, and scenario 241, which requires VPN-intended traffic to be blocked by retained fail-closed policy while Always DIRECT continues.
- The existing test `TestPolicyRuntimeDisableRemovesInterceptionBeforeStoppingListener` asserts the unconditional `policy.remove,engine.disable` order and therefore encodes the defective behavior.

### Startup and boot restoration (M-03)

- `Coordinator.Start` applies capture policy only when the Xray process is already running; if Xray is not running it returns nil without applying any policy. With intent enabled and an absent configuration, the Xray component returns nil and leaves Xray stopped, so no capture policy is ever applied; traffic is DIRECT even with `direct_on_failure=false`.
- With a present but failed Xray start, `Core.Start` stops already-started components, returns an error, and the daemon remains running in DEGRADED state with no capture policy; traffic is DIRECT.
- During the normal startup window after `vpnmand` starts and before capture Apply completes, traffic is DIRECT regardless of the setting.
- This violates D-22, REQ-196, REQ-202 and scenario 242, which require fail-closed behavior for `direct_on_failure=false` after the Manager starts and until the tunnel is ready. The early-boot leak before `vpnmand` starts is accepted under D-25; the post-start indefinite leak is not.

## 9. Flow Offload analysis

- Implementation is read-only: VPN Manager never writes UCI or disables Flow Offload. `FlowOffloadConfig` parses `/etc/config/firewall` options `flow_offloading` and `flow_offloading_hw`; missing/empty/malformed/unsupported values are errors and never treated as disabled; unrelated directives are ignored.
- Runtime state is inspected from nftables flowtables; a flowtable with the `offload` flag marks hardware offload as enabled.
- `Backend.FlowOffload` reports each setting separately and sets `Warning` when either is not `disabled` or when a probe failed; unknown is never reported as disabled.
- `capabilityIssues` refuses Stage/Apply when either software or hardware is enabled or unknown, with an explicit message that VPN Manager does not change Flow Offload.
- Dashboard status (`vpnmanager.status`) uses the same Flow Offload provider as Policy Manager, so the UI and Apply cannot disagree (`TestStatusFlowOffloadMatchesCapabilityResult`).
- Tests: `TestFlowOffloadCapabilityStates`, `TestStatusFlowOffloadMatchesCapabilityResult`; full suite PASS.
- Target evidence: Task 201 old build showed both settings disabled allowed Apply and both enabled produced a warning; enabled/unknown refusal and malformed/unknown config states were NOT TESTED on target, and no target test was run for the current build. Flow Offload probe/exec code was not changed by Tasks 202–204.

## 10. Rollback and recovery analysis

### Normal paths

- Failed initial Apply with no previous policy: `failApply` removes what that attempt created and verifies kernel state; foreign resources are not touched. Test evidence: namespace listener gating/rollback test and `TestTask203MissingLocalBypassFailsApplyAndRollsBack`.
- Failed update with a previous applied policy: `restorePlanKernel` restores the previous generation; if restoration also fails, the backend enters `POLICY_EMERGENCY`.
- `Backend.Remove` is ownership-safe and idempotent: owned table and exact project rule/route are removed; foreign state is refused and preserved; exact ownership can be established by an instance record when the table was externally lost.
- Planned shutdown order removes interception before Xray stops.

### Emergency path (M-04)

- If the initial Apply fails and cleanup also fails, `Backend.Apply` calls `setEmergency` and returns `CodePolicyEmergency`. The backend's own message requires "explicit Remove".
- `Coordinator.Apply` has already returned before setting `c.applied = true`, so `Coordinator.applied` remains false.
- `Coordinator.Remove` returns nil immediately when `!c.applied`; it never calls `Backend.Remove`. `Coordinator.Stop` calls `Remove`, so it is also a no-op.
- `Core.Start` does not register a component whose `Start` failed, so `Core.closeStarted` does not call `PolicyCoordinator.Stop` during a failed startup. Thus the residual project table/routing created by the failed attempt is never cleaned automatically.
- `policyRuntime.Disable` calls `coord.Remove` (no-op) and then `Runtime.Disable`; on the API path it returns nil, so disable reports success while residual state remains. On the next daemon start, `Backend.Apply` sees a pre-existing owned table without a recorded generation and refuses Apply, leaving the daemon in DEGRADED state with VPN-intended traffic fail-closed (if the residual table remains) and no API cleanup path.
- `vpnmanager.status` exposes no policy generation, applied state, listener mismatch, fallback cause or emergency flag, so the residual/emergency state is only visible in the daemon log reason string.
- Recovery is therefore limited to reboot or manual kernel cleanup (`nft delete table inet vpnmanager`, `ip rule`/`ip route` cleanup). This is a supported OpenWrt lifecycle path (REQ-242) but is not an API path and was not tested (`TV-05`, scenario 268 NOT TESTED).

### Existing connections

- No global conntrack flush is performed (good: unrelated devices are not affected).
- No exact affected-flow termination mechanism exists (M-05), so mode changes (for example follow to Always DIRECT) do not terminate existing connections; they continue under the previous classification.

## 11. Tests and commands actually executed

All commands ran on the exact target commit `4557c76003753d1ade6e073d8b19beb267d14fcf` in the independent WSL copy `/root/task205-src`, unless stated otherwise.

| Command | Environment | Exit | Result / what it proves | What it does not prove |
|---|---|---|---|---|
| `git status --porcelain=v1`, `git rev-parse HEAD`, `git ls-remote --heads origin work main` | Windows repo, Git Bash | 0 | Exact target HEAD and remotes; only preserved untracked files | Target safety |
| `go vet ./...` | WSL2 root, `unshare -n`, Go 1.27.4 | 0 | Static analysis passes | Runtime behavior |
| `gofmt -l cmd internal` | WSL2 | 0, no output | Formatting passes | — |
| `git diff --check` | WSL2 copy | 0 | No whitespace errors | — |
| `go test -count=1 -timeout 300s ./...` | WSL2 root, `unshare -n`, Go 1.27.4 | 0 | 21 packages `ok`; includes full policy/api/ubus/xray tests | Target behavior, isolation of real network |
| `go test -race -count=1 -timeout 300s ./cmd/vpnmand ./internal/ubus ./internal/policy ./internal/xray` | WSL2 root, `unshare -n` | 0 | No data races in lifecycle/ubus/policy/xray | Concurrency under target load |
| `go test -count=1 -timeout 180s -run "^(TestTask203\|TestTask204)" -v ./cmd/vpnmand ./internal/ubus ./internal/policy` | WSL2 root, `unshare -n` | 0 | 1 Task 203 + 10 Task 204 cmd tests, 4 ubus Task 204 tests, 4 policy Task 203 tests | Target behavior |
| `XRAY_TEST_BINARY=/home/user/work/task78-work/build/wsl2-amd64/xray go test -count=1 -timeout 90s -run TestRealXrayTProxyReadiness -v ./internal/xray` | WSL2 root, `unshare -n`, `ip link set lo up` | 0 (1.089 s) | Real pinned Xray v26.11.9 main build (SHA a16afe3a...) becomes ready; structured TCP/UDP `IP_TRANSPARENT`, stale identity handling | Target ARM64 binary; target kernel/firewall4; `TestRealXray` is a host/Xray-version check, not a project safety proof |
| `go test -count=1 -timeout 180s -run "TestNamespaceTPROXYPacketPath\|TestNamespaceTPROXYListenerGatingStalePartialFailureAndRollback\|TestNamespaceTPROXYForeignAndFW4Refusal\|TestNamespaceTask202DirectFallbackAndRecovery" -v ./internal/policy` | WSL2 root, `unshare -n`, `ip link set lo up` | 0 | Four isolated namespace integration tests pass; packet path, listener gating/rollback, foreign/fw4 refusal, direct fallback/recovery | Target kernel/firewall4/br_netfilter path; real household traffic |
| IPv6 namespace experiment `t205-ipv6-counter.sh` and earlier `t205-ipv6.sh` | WSL2 root, fresh `unshare -n`, synthetic veth/bridge, forwarding enabled | 0 (script) | Baseline TCP6/UDP6 passed; exact project capture rules dropped 1 TCP6 and 1 UDP6 packet; local TCP6 did not enter tproxy chain | Target kernel/firewall4; real LAN/AP path |
| `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o .../vpnmand-task205-arm64-plain ./cmd/vpnmand` | WSL2 | 0 | 19,077,398 bytes, SHA-256 `10b0562382d68718fbbbc97038a5bce50694c43b0228772e8b8a3aef28fdd661`, ELF ARM aarch64 static not stripped | Target installation/execution; hash differs from Task 204 recorded hash because build path differs (path embedded by Go; not a source difference) |
| `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o .../vpnmand-task205-arm64-trimpath ./cmd/vpnmand` | WSL2 | 0 | 12,976,288 bytes, SHA-256 `8b85fda07d84d30270a39f7eb2c94cc75c80460eb8466010e01988443af14765`, stripped | Target installation/execution |
| WSL host state check (`ip_forward`, `rp_filter`, bridge-nf-call-iptables`, project links/tables) | WSL2 root host netns | 0 | Host netns clean; no project state; earlier non-isolated attempt is superseded | Target state |

Commands not rerun because they were already verified against the same source and unchanged conditions: Task 204 startup tests and Task 203 namespace tests were rerun as part of the full suite/focused lists above; the Task 201 target Stage B commands are reused only as historical context, not as current-build proof. No router command was run.

## 12. Reused previous evidence and why it remains valid

- Task 204 report (`analysis/210`): valid for commit `6ea44de` and for the accepted `4557c76` documentation commit. Task 205 reran the full suite, race tests, vet, formatting, diff check and startup-focused tests at `4557c76`; no policy/plan/fw4 code changed after `6ea44de`.
- Task 203 report (`analysis/209`): valid for the local-bypass and startup-ordering implementation. Task 205 reran all four isolated namespace tests at `4557c76`; `plan.go` and `backend.go` are unchanged from Task 203 except documentation. The Task 203 target cleanup evidence remains historical only.
- Task 202 report (`analysis/208`): valid for unexpected-Xray-exit behavior. `internal/xray` was not changed by Tasks 202–204, and Task 205 reran Task 202 unit/namespace tests.
- Task 201 Stage B target evidence (`analysis/207`): valid only as historical target context for the older `733e603` build. It is **not** valid proof for the current `4557c76` build because Tasks 202–204 changed `plan.go` (local bypass), `main.go` (startup gate), and policy integration. It remains useful evidence that Xray v26.11.9 and the ARM64 listener work on the target, that fw4 admission is at line 5 before LAN jumps, and that Flow Offload behavior is as designed.
- Task 200 target read-only inventory (`analysis/206`): reused only for `br_netfilter` absent and Flow Offload baseline on the target; these are read-only facts and do not imply current-build safety.
- Real Xray readiness test: reused the host AMD64 main-build binary; it is not the target ARM64 artifact and does not prove target kernel/firewall4 behavior.

## 13. Unverified scenarios and environment limitations

- AX3000T target validation of the current combined Tasks 202–204 build: NOT TESTED (no router access authorized). This includes cold boot with persisted intent enabled, real procd respawn after refusal, real ubusd timing, Flow Offload enabled/unknown refusal, fw4 reload/restart, bridge/AP path, and all Stage B packet paths.
- Real target kernel 6.12.112 behavior of `fib daddr type local` for IPv6 was not verified on the AX3000T (WSL kernel 6.18.58 was used; isolated experiment only).
- `br_netfilter` target packet path (`TV-01`) and real bridge/AP traffic remain NOT TESTED.
- Firewall4 reload/restart, firewall flush and daemon-crash orphan cleanup on target (`TV-03`, scenario 268) remain NOT TESTED.
- Flow Offload enabled/unknown refusal on target (`TV-02`) remains NOT TESTED.
- Affected-connection termination (`TV-05`) is not implemented and was not tested.
- Manual stop with `direct_on_failure=false` (scenario 241), boot autostart with false (scenario 242), and policy emergency rollback failure (scenario 236) were not executed on host or target.
- WSL namespace tests use synthetic veth/bridge and kernel 6.18; they are not the target's br-lan/AP path and do not include real OpenWrt firewall4 rendering.
- The Real Xray readiness test used the main-build AMD64 Xray 26.11.9, not the pinned ARM64 target artifact (SHA 1d2987a9...).
- `/root/task205-src` and `/root/t205-logs` were created outside the project and contain the audit copy and logs; Windows temporary IPv6 scripts were created in the system temp folder.

## 14. Findings by severity

### Critical

None confirmed.

### Major

#### M-01 — Project capture policy drops forwarded IPv6 TCP and allowlisted IPv6 UDP

- Severity: Major (confirmed defect).
- Location: `internal/policy/plan.go`, lines 19 (`TableFamily = "inet"`), 270–273 (`table inet vpnmanager`), 353–358 (capture prerouting: `udp dport @udp_allow goto tproxy_udp`, `meta l4proto tcp goto tproxy_tcp`), 362–373 (`tproxy ip to 127.0.0.1:18081 ... accept`, then `drop` in both tproxy chains). `internal/policy/backend.go` Apply installs this plan atomically.
- Reproducible scenario: enable VPN capture with at least one follow device and an allowlist containing a UDP port. From a LAN client, send TCP to an IPv6 destination (for example an IPv6-capable HTTPS site) or the allowlisted UDP port to an IPv6 destination. The packet is dropped and the connection times out.
- Cause: the table family is `inet`, so the l4proto rules match IPv6. The TPROXY statement uses the IPv4 family (`tproxy ip to 127.0.0.1:...`), which breaks for IPv6 packets; the next statement in the same chain is terminal `drop`. Local/router-originated, Always DIRECT, DNS/53 and non-allowlisted UDP paths are not affected.
- Evidence: source lines above; isolated namespace experiment with exact capture rules produced `chain tproxy_tcp ... counter packets 1 bytes 80 drop` and `chain tproxy_udp ... counter packets 1 bytes 49 drop`; baseline without the table passed for both TCP6 and UDP6. `TestNamespaceTPROXYPacketPath` covers IPv4 only.
- Impact: while capture is active, LAN IPv6 TCP and allowlisted IPv6 UDP are blackholed for follow devices. This disrupts IPv6-capable services and unrelated household IPv6 devices even though v1 is supposed to leave IPv6 to standard routing. It violates REQ-010, REQ-011 and `analysis/18` §7.3.1.
- Minimum required correction: make the capture path IPv6-neutral (for example restrict the capture rules to IPv4 with `ip`/`ip6` family separation or a family-qualified match, or use the approved IPv6 exclusion design) without implementing IPv6 interception or changing IPv6 subsystem settings. The approved v1 behavior is that IPv6 client traffic goes by standard routing.
- Verification procedure: isolated namespace test with IPv6 veth/bridge, exact generated capture rules, forwarded TCP6 and allowlisted UDP6 must pass or be explicitly excluded by family; add counters or packet capture; then target verification under authorized window.
- Classification: confirmed defect.

#### M-02 — Manual stop with `direct_on_failure=false` leaks DIRECT

- Severity: Major (confirmed defect).
- Location: `cmd/vpnmand/policy_integration.go`, `Disable` (lines 178–188); `internal/policy/coordinator.go`, `Remove` (lines 205–228); `internal/api/features.go`, disable handler (lines 62–72). Test: `cmd/vpnmand/policy_integration_test.go:155` `TestPolicyRuntimeDisableRemovesInterceptionBeforeStoppingListener` asserts the unconditional removal.
- Reproducible scenario: VPN is active with `direct_on_failure=false`. The user calls `vpnmanager.disable`. The daemon removes the project table/rule/route/mark and stops Xray. VPN-intended traffic then goes DIRECT instead of being blocked.
- Cause: `Disable` always calls `coord.Remove` before `Runtime.Disable`; `Coordinator.Remove` unconditionally removes interception and does not retain a fail-closed policy. There is no branch for `direct_on_failure=false`.
- Evidence: source lines above; D-22 explicitly says disabled setting blocks VPN-intended traffic on explicit user stop; scenario 241 requires retained fail-closed policy. No test covers the false case.
- Impact: explicit user stop violates the approved fail-closed behavior and exposes VPN-intended traffic directly. It also contradicts the UI distinction between user stop and crash.
- Minimum required correction: for `direct_on_failure=false`, manual stop must retain/apply a fail-closed policy (or a blocking mode) for VPN-intended traffic while stopping Xray and marking intent disabled; Always DIRECT must remain functional. For `true`, the current DIRECT behavior remains correct. The decision must be read from the same source as `HandleUnexpectedExit`.
- Verification procedure: unit test with a fake coordinator/backend that records `Mode` and asserts blocked vs DIRECT for each setting; namespace test sending VPN-intended traffic after manual disable; scenario 241 on target under authorized window.
- Classification: confirmed defect.

#### M-03 — Startup and boot restoration with `direct_on_failure=false` has no fail-closed policy

- Severity: Major (confirmed defect).
- Location: `internal/policy/coordinator.go`, `Start` (lines 116–133); `internal/xray/process.go`, `Component.Start` (lines 670–714); `internal/core/core.go`, `Start` (lines 140–211); `cmd/vpnmand/main.go` component registration and order (around 403–405 and 466).
- Reproducible scenario: settings have `intent=enabled` and `direct_on_failure=false`. Start the daemon with an absent Xray configuration, or with an Xray start failure, or during the normal startup window before capture Apply completes. VPN-intended traffic is DIRECT instead of blocked.
- Cause: `Coordinator.Start` applies capture policy only when the Xray process is already running; otherwise it returns nil. `Component.Start` returns nil when configuration is absent. `Core.Start` marks the daemon ready after all components succeed. No fail-closed policy is applied before or without Xray. D-25 accepts the early-boot leak before `vpnmand` starts, but not an indefinite post-start leak.
- Evidence: source lines above; scenario 242; D-22 and REQ-196/202. No test covers these states.
- Impact: a configured fail-closed setting does not protect VPN-intended traffic during startup or when Xray cannot start, contrary to the approved behavior.
- Minimum required correction: either apply a fail-closed policy before Xray readiness when `direct_on_failure=false`, or define and document an explicit non-protected startup state that is not reported as protected and is bounded to the approved early-boot window. Any change must preserve D-26 (no automatic Xray restart) and must not weaken management-plane safeguards.
- Verification procedure: unit tests with absent/failed Xray and both settings; namespace test measuring traffic during startup; scenario 242 on target.
- Classification: confirmed defect.

#### M-04 — Failed initial Apply with failed cleanup is unrecoverable through the API; residual state and missing policy observability

- Severity: Major (confirmed defect).
- Location: `internal/policy/backend.go`, `Apply` and `failApply` (initial cleanup failure calls `setEmergency`); `Coordinator.Apply` (does not set `c.applied` on error); `Coordinator.Remove` (lines 205–228, no-op when `!c.applied`); `Core.Start` (failed component is not stopped); `internal/api/features.go`, `statusResult` (no policy fields); `internal/ubus/registry.go` registers `vpnmanager.policy.status` but the dispatcher has no policy case.
- Reproducible scenario: initial VPN enable fails during Apply and cleanup also fails, or the daemon crashes with a residual project table. On the next start or disable attempt, the residual table/routing cannot be removed through the API; `Backend.Apply` refuses the pre-existing owned table; the daemon stays DEGRADED. Status shows only a reason string, not emergency/generation/mismatch.
- Cause: the backend's error message says "explicit Remove is required", but the coordinator blocks `Remove` whenever `applied` is false, and no API/ubus method exposes backend removal. `Core` also does not stop a component whose `Start` failed. Status lacks policy fields required by REQ-212.
- Evidence: source lines above; backend `cleanupFailedInitialApply` and `setEmergency`; `analysis/23` scenarios 236 and 268 (NOT TESTED); no test at coordinator/daemon level for emergency cleanup.
- Impact: partial firewall/routing state can persist after a failed initial activation or daemon crash; recovery requires reboot or manual kernel cleanup. Operators cannot observe or clear the emergency state through the management API. This conflicts with REQ-197, REQ-198, REQ-212, REQ-236 and scenario 268.
- Minimum required correction: either make coordinator `Remove` safely adopt and remove a pre-existing owned table when the instance is in emergency or when explicitly requested, or add a documented explicit recovery operation/API path; always stop/clean failed components during `Core.Start` failure; expose policy generation, applied state, emergency, listener mismatch and fallback cause through `vpnmanager.status` or `vpnmanager.policy.status`.
- Verification procedure: unit test injecting cleanup failure and asserting `Remove` clears the backend emergency/table; daemon-level test asserting failed component cleanup; API test asserting status fields; scenario 236/268 in isolated namespace and target.
- Classification: confirmed defect.

#### M-05 — Affected-connection termination (D-28/REQ-204) is not implemented

- Severity: Major (missing mandatory implementation).
- Location: no production implementation; `grep -rn conntrack internal cmd --include='*.go'` excluding tests returns no matches. Contract reference: `analysis/11` §3 item 8; `ROADMAP.md` line 762; requirement `REQ-204`; target check `TV-05`.
- Reproducible scenario: change a device from follow to Always DIRECT, or remove a UDP allowlist port, while an existing connection is active. The existing connection is not terminated by an exact affected-flow mechanism; it continues under the previous classification.
- Cause: the codebase performs no conntrack inspection or exact-flow termination. Only nft/routing changes are applied.
- Evidence: source grep above; `analysis/23` scenarios 248–250 and 267 reference affected-flow termination; TV-05 not tested. No global conntrack flush exists, so unrelated devices are not affected, but the required exact termination is absent.
- Impact: policy changes are not immediate for existing connections, and the refusal-when-unverifiable path required by D-28/REQ-204 does not exist. This is a mandatory Phase 6 requirement before target acceptance.
- Minimum required correction: implement exact affected MAC/tuple identification and termination through the approved conntrack mechanism, or explicitly refuse policy changes when exact safe termination cannot be guaranteed. Do not add a global conntrack flush.
- Verification procedure: host/namespace test proving only affected flows are terminated; TV-05 on target under authorized window.
- Classification: missing mandatory implementation (not introduced by Tasks 202–204, but present in the audited build).

### Minor

- **m-01 (Minor):** `vpnmanager.status` does not expose policy generation, applied policy, listener/policy mismatch, emergency state or fallback cause; `vpnmanager.policy.status` is registered in the ACL registry but the dispatcher has no `vpnmanager.policy` case. This limits observability required by REQ-212 and compounds M-04. Severity Minor because core state/reason and daemon logs still expose degradation, but recovery verification is impaired.
- **m-02 (Minor):** Task 204 report records an ARM64 build size of 19,077,054 bytes and hash `819e5ee...`; Task 205 reproduction with the same flags and a different build path produced 19,077,398 bytes and hash `10b05623...`. This is a build-path/path-embedding difference, not a source difference, but the report should state the build path and flags needed for byte-for-byte reproduction. Task 205's trimmed build (12,976,288 bytes, `8b85fda0...`) is the reproducible stripped artifact.
- **m-03 (Minor):** `Coordinator.Start` comment describes a pre-existing owned table as "protective terminal-drop policy", but does not distinguish a table left by a prior emergency where backend removal is required. This wording could mislead operators and auditors; align it with M-04.
- **m-04 (Minor):** Task 204 report's m-2 notes that slow-registration boundary and daemon-level invoke during partial registration remain unexercised. Task 205 did not add tests (out of scope), so these remain unverified. Compositionally covered by `Ready`-only-after-all-objects and nil-handler `VM_ERR_UNSUPPORTED` tests.

### Informational

- No automatic Xray restart, watchdog or retry controller exists; `OnExit` callback and procd respawn policy are as designed.
- `internal/xray` was not changed by Tasks 202–204; listener/readiness code is unchanged from Task 200.
- Flow Offload probe/exec code was not changed by Tasks 202–204.
- The API still does not implement `vpnmanager.policy.set_udp` (documented Task 200 scope note); saved UDP allowlist is passed into Policy Manager separately.
- Task 204 build size/hash discrepancy is not a safety defect.

## 15. Residual risks

- IPv6 client connectivity is broken while capture is active (M-01). This affects all follow devices and any IPv6-capable service, including household devices not designated as test clients.
- Manual stop and startup/boot paths with `direct_on_failure=false` can expose VPN-intended traffic (M-02, M-03).
- Failed initial activation or daemon crash can leave residual project table/routing with no API cleanup path (M-04).
- Policy changes are not immediate for existing connections (M-05).
- Target validation of the current combined build is entirely untested; WSL namespace tests do not exercise OpenWrt firewall4 rendering, procd, real ubusd, or the AX3000T bridge/AP path.
- `br_netfilter` state on target and its interaction with bridged traffic remain unverified (`TV-01`).
- Flow Offload enabled/unknown refusal on target remains unverified (`TV-02`).
- Firewall4 reload/restart and orphan cleanup on target remain unverified (`TV-03`, scenario 268).
- Early-boot traffic before `vpnmand` starts remains an accepted leak under D-25.

## 16. Explicit deployment decision

**Do not install, enable, start, activate or reboot for the current `4557c76` build on the AX3000T.**

The gate fails because confirmed Major defects M-01–M-05 remain. Host, race, namespace and ARM64 build checks passing does not override them, and target validation of this combined build was not performed. A PASS would not have authorized installation anyway; this FAIL explicitly withholds it.

Required next steps (outside Task 205 scope; require separate owner authorization):

1. Fix M-01 so IPv6 client traffic is left to standard routing.
2. Fix M-02 so manual stop with `direct_on_failure=false` retains fail-closed policy.
3. Fix M-03 so startup/boot restoration with `direct_on_failure=false` does not leave VPN-intended traffic DIRECT after `vpnmand` starts.
4. Fix M-04 so failed initial Apply/cleanup and daemon-crash residual state have a supported, observable cleanup path, or document an accepted reboot-only recovery with owner approval.
5. Implement or explicitly defer D-28/REQ-204 affected-connection termination with owner decision.
6. Run an independent safety gate at the corrected commit, including host/namespace tests and authorized AX3000T target validation.

Task 205 is complete as a read-only audit. No code, tests, documentation other than this report, Git state, branch, router state or network state was changed.
