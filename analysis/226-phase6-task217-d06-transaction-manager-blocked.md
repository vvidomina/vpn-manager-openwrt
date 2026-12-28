# Task 217 — Phase 6: D-06 Transaction Manager blocked at P6 design gate

Date: 2026-12-28
Task: 217
Branch: `work`
Verdict: **BLOCKED**

This report records the Task 217 design-gate result and the safe documentation/governance changes that were made. No Transaction Manager code, API implementation, tests or build were produced. No router operation was performed.

---

## 1. Executive summary

The mandatory P6 design gate failed. The approved production architecture provides no autonomous way to generate and prove fresh real user traffic through the required path:

`LAN client → Policy Manager TPROXY → managed Xray → VPN server → external destination`

The current production Xray configuration has exactly one inbound (the TPROXY listener). Policy Manager intercepts only LAN-bridge prerouting; router-originated traffic, Xray upstream traffic and Xray Observatory probes never enter the intercepted path. The Xray Manager `VerifyTraffic` contract exists only as planned documentation and has no implementation. Every possible production traffic-proof mechanism would require a new inbound, virtual interface/traffic generator, external test service or router-originated interception, all of which Task 217 forbids without a separate owner decision.

A second contract conflict was found for S-3: `config.set` persists settings immediately and there is no draft or unsaved-editable-configuration model, so "discard only unsaved editable configuration changes" cannot be mapped to the current revision/draft model without an owner decision.

Per the Task 217 stop conditions, no partial Transaction Manager was implemented. The safe owner-decision and governance updates were made:

- Recorded owner decisions S-1–S-5 and the blocker in `analysis/14` §14.
- Added the permanent VPS IP protection rule to `AGENTS.md`.
- Added this report.

A Roadmap status note was prepared but not published: the candidate-file IPv4 scan found pre-existing addresses in `ROADMAP.md` (lines 436, 588–589 and 608–611, not added by Task 217), so the file was not staged under the permanent VPS IP rule. The file was restored to its starting content; the status is recorded in `analysis/14` §14 and this report.

## 2. Starting Git state

- `origin/work` and local `work` HEAD: `09d6e460a3d114b1c1f5afa1585043ece6a77433`
- `origin/main` and local `main`: `4ce3471c5468049f7b92ef388629e0520783b4af`
- `main` is an ancestor of `work`.
- Working tree contained only the protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch`; both were left untouched and were never read, copied, staged or modified.

## 3. Dependency map (current source)

1. **Desired configuration:** `/etc/vpnmanager/settings.json`, read and written through `internal/storage` (`WriteAtomicOutcome`: not published / published-unconfirmed / published). Revision is a hash of the canonical saved document (`internal/engine/config.go`, `ConfigRevision`).
2. **Saved vs applied state:** `internal/engine` derives `Saved` / `PendingReconnect` / `Applied` by comparing the running child's inputs with the saved selection. There is no durable `last-good/` writer; `last-good/` is created by `internal/bootstrap` and referenced by storage tests only.
3. **Command path:** `internal/ubus` registry declares `vpnmanager.config.{get,set,validate,apply,discard}`, `vpnmanager.operation.{status,cancel}` and the existing ACL groups. `internal/api/config.go` implements `get`, `set`, `validate`; `apply` and `discard` fall through to `VM_ERR_UNSUPPORTED`. `vpnmanager.operation.cancel` is declared in the registry but not handled in `internal/api/features.go`.
4. **Operation coordination:** `internal/core` owns one long-operation slot, client-token idempotency and operation status. `cmd/vpnmand/main.go` registers `txn.NewStub()` as the transaction component; no Transaction Manager exists.
5. **Engine lifecycle:** `internal/engine` compiles the candidate Xray configuration, starts/stops the managed child through `internal/xray` and exposes Observatory status. Startup uses `procd → vpnmand → Xray Manager → launcher → xray` and the single `flock`.
6. **Policy Manager:** `internal/policy` Coordinator/Backend owns `Stage`, `Apply`, `Rollback`, `Remove`, `Status`, `Recover`; staging uses `nft -c`; apply verifies readback and generation; failed restoration is handled under the approved emergency rules.
7. **Xray Manager:** `internal/xray` builds, validates (`xray run -test`), starts, stops, reports readiness (process identity, config hash/generation, TCP+UDP sockets, `IP_TRANSPARENT`) and reads Observatory over loopback gRPC. It has no `VerifyTraffic` method.
8. **Transaction model:** `internal/txn/txn.go` contains only phases P0–P8, operation states, interfaces and a `Stub` returning `VM_ERR_UNSUPPORTED`. There is no journal, snapshot, commit protocol or recovery implementation.
9. **Crash vs reboot:** runtime files (`/tmp/vpnmanager/`) are volatile; persistent `/etc/vpnmanager/**` is written only by `internal/storage`. No durable transaction commit record exists.
10. **Process ownership on daemon crash:** the launcher `flock` is inherited by the Xray child, so an orphan Xray holds the lock; a later start refuses (`orphan_xray`) without adopting or killing it (Q-8). Core keeps failed-cleanup ownership retryable and refuses a new lifecycle while cleanup is incomplete.

## 4. P6 architecture gate — FAILED

### 4.1 Required P6 proof

P6 must prove that real user traffic associated with the current unique `trial_id` traversed `LAN client → Policy Manager TPROXY → managed Xray → VPN server → external destination` and that the observed egress is the VPN path, not WAN/DIRECT. The request must complete successfully and the evidence must be fresh. Process, listener, policy generation, Observatory status and static `xray run -test` alone cannot pass P6. An ordinary product Apply must work without Samsung, ADB, PC or a permanently attached test device.

### 4.2 Inspected mechanisms and source

- `tools/xray/upstream.lock.json`: pinned upstream Xray `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`, registry `main/distro/all`, source archive SHA-256 `d5a47bed1b85e1cdfe3cb2f88a02e2db7144f0f8bee541d20b84fafa8fdf6c8d`. The upstream source tree is not vendored in the repository; only pinned provenance and tooling are present.
- `internal/xray/tproxy.go`: the only production inbound is `tproxy-in`, `dokodemo-door`, `0.0.0.0:18081`, `tcp,udp`, `followRedirect: true`, `sockopt.tproxy: tproxy`, sniffing `http/tls/quic` with `routeOnly: true`.
- `internal/xray/compiler.go`: `BuildConfig` always emits `Inbounds: []Inbound{TProxyInbound()}` and `api.services` contains only `ObservatoryService`.
- `internal/xray/invariants.go`: `invariantTProxyInbound` rejects any configuration whose inbound count is not exactly one TPROXY inbound.
- `internal/policy/affinity.go`: prerouting rules begin with `iifname != "br-lan" return` and `fib daddr type local return`; attachment is LAN-bridge prerouting only. `analysis/10` §16.1 confirms router-originated traffic, Xray upstream traffic, Hysteria2 transport and Observatory probes bypass interception; no general OUTPUT interception exists.
- `internal/xray/observatory.go`: loopback gRPC client for `ObservatoryService.GetOutboundStatus`; returns outbound observations (`alive`, delay, last error, timestamps). It owns no probe loop and starts from inside the running managed Xray.
- `internal/xray/process.go`, `validate.go`: process ownership, `flock` singleton, `xray run -test` static validation and readiness; no traffic verification method.
- `internal/ubus/registry.go`: `config.apply` arguments `{expected_revision, canary_mac, client_token}` and `config.discard` `{expected_revision}`; `canary_mac` has no defined semantics or evidence contract in source or normative docs.
- `analysis/11` §5: the only `VerifyTraffic(ctx) (TrafficProof, error)` contract is a planned interface; no Go symbol `VerifyTraffic`, `TrafficProof` or `trial_id` exists anywhere in source.

### 4.3 Why existing mechanisms are insufficient

- Xray Observatory probes are made by the running Xray process itself and therefore bypass Policy Manager TPROXY and LAN-client ingress. They can show that an outbound appears reachable while LAN interception is broken, and they cannot be attributed to a `trial_id`, a LAN client or an external user destination. The task explicitly excludes Observatory status as P6 proof.
- `xray run -test`, process presence and listener readiness are static/local checks; they prove neither traffic traversal nor VPN egress.
- Implementing a `VerifyTraffic` method from Xray Manager would still need an approved traffic source that enters the intercepted LAN path and completes to an external destination with evidence. No such source exists in the approved architecture: the router's own traffic is excluded, no production test inbound is approved, and the only approved pre-release path is the Samsung ADB test device, which may not be a production dependency and is not tested in this task.
- The optional `canary_mac` field identifies a device in the API contract only; it creates no traffic and has no approved evidence semantics.

### 4.4 Smallest viable architecture alternatives (for owner decision)

1. **Trial-only loopback Xray inbound plus router-local probe through Xray.** Add a temporary loopback-only inbound in the candidate configuration, probe it from the router during the trial and remove it on commit/rollback. Consequences: smallest addition, but proves only that managed Xray can reach the VPN egress during the trial, not the LAN → TPROXY → Xray path; requires approval of a new production inbound (forbidden by Task 217) and strict loopback/allowlist lifecycle, cleanup and invariant changes; rollback cleanup failure would need fail-closed handling.
2. **Trial-only synthetic LAN client path.** Create a temporary virtual LAN-side peer (for example a veth pair attached to the bridge or an approved policy ingress source) and generate a request that traverses the real Policy Manager TPROXY → managed Xray → VPN server → external destination path. Consequences: the only alternative that proves the full stated path autonomously, but introduces a production virtual-interface/traffic-generator mechanism, new lifecycle and resource ownership, cleanup/rollback and loop-prevention requirements, and potential fail-closed risk if the peer or rules linger.
3. **Explicit administrative trial confirmation instead of automatic P6.** Keep automatic P2/P4/P5 and require an operator/external verification step before commit. Consequences: smallest code change, but weakens S-2/D-06 autonomy and makes apply dependent on an administrator or external client; requires the owner to revise the accepted S-2/D-06 requirement.
4. **External test service or device during production Apply.** Not authorized and conflicts with production autonomy; it would create an external dependency and network traffic from a non-product device.

### 4.5 Exact owner decision required

The owner must choose one production P6 mechanism and evidence contract, or explicitly revise S-2/D-06 P6. In particular, the owner must decide whether to authorize either:

- a trial-only loopback inbound with a probe contract limited to the Xray outbound/VPN egress path (alternative 1), or
- a trial-only synthetic LAN-side traffic path that proves the full TPROXY path (alternative 2), or
- a non-autonomous administrative trial confirmation that changes the accepted autonomy requirement (alternative 3).

No production mechanism is implemented while this decision is open.

## 5. S-3 `config.discard` contract conflict

S-3 requires `config.discard` to discard only unsaved editable configuration changes while preserving running VPN state, applied policy, last-good, transaction rollback state and VPN enable/disable intent. In current `work`:

- `vpnmanager.config.set` calls `Engine.SaveConfig`, which validates and immediately persists `/etc/vpnmanager/settings.json`.
- `ConfigRevision` is an FNV hash of the canonical saved document; there is no draft document, draft revision or unsaved-edit store.
- No `discard` handler exists in `internal/api/config.go`.

Therefore there is no unsaved editable state to discard, and implementing S-3 would require inventing a draft storage model and its API/revision semantics, which is outside the accepted architecture. **Owner decision required:** where unsaved editable configuration lives (for example a draft document/field managed by Storage, which would change persistence and revision semantics) or an explicit revision of S-3.

## 6. Implemented behavior

None. No source code, Go package or API handler was changed. `txn.NewStub()` remains registered in `cmd/vpnmand/main.go`; `config.apply` and `config.discard` remain `VM_ERR_UNSUPPORTED`; `operation.cancel` remains declared in the registry but unhandled. No Transaction Manager, journal, last-good commit protocol or recovery code exists.

S-1, S-4 and S-5 remain accepted requirements for the future implementation; they are not blocked by their own contracts, but they cannot produce an accepted D-06 implementation while P6 and S-3 are unresolved.

## 7. Requirement traceability status

- D-06 and Phase 6 ownership: unchanged; D-06 **BLOCKED**, Phase 6 not complete.
- S-1 P2 skip semantics: approved and recorded; implementation NOT IMPLEMENTED.
- S-2 P6 real-traffic proof and production autonomy: approved and recorded; production mechanism OPEN; implementation BLOCKED.
- S-3 discard-only semantics: approved semantics recorded; mapping to current model OPEN; NOT IMPLEMENTED.
- S-4 durable snapshot/commit: approved and recorded; NOT IMPLEMENTED.
- S-5 one recovery attempt per daemon start: approved and recorded; NOT IMPLEMENTED.
- D-16, D-22/D-23/D-26, D-54, D-56, Task 204 ordering, Task 207 ownership, Policy Manager sole ownership, Storage sole-writer, SID-only API/ACL, operation cancellation/idempotency: unchanged; no code change.

## 8. Documentation and AGENTS.md updates

- `AGENTS.md`: added the permanent VPS IP protection rule under Security and non-negotiable restrictions (prohibition in all tracked/published artifacts, logs, test artifacts, commit messages, branch names; mandatory use of `[VPS_IP_REDACTED]`; candidate and staged-diff scans; stop-and-report rule without reproducing the address; no history rewrite or force-push; existing no-secrets rule preserved; protected `.wsl_tmp_config` never inspected or staged).
- `analysis/14-stage2-decisions.md` §14: recorded owner decisions S-1–S-5 dated 2026-12-28, the P6 gate evidence, the S-3 conflict and the required owner decisions.
- This report.

`ROADMAP.md` was not changed or staged. The prepared status note was removed after the candidate scan found pre-existing IPv4 addresses in that file at lines 436, 588–589 and 608–611 (not introduced by Task 217); the permanent VPS rule requires stopping before staging such a file. The status and blocker are recorded in `analysis/14` §14 and this report only.

No normative architectural contract was weakened or rewritten to make the blocker disappear.

## 9. Tests and checks

- No Go source changed; no unit test, `go test`, race test, `go vet`, gofmt or ARM64 build was required or performed.
- `git diff --check` was run on the documentation changes and passed.
- A VPS IPv4/IPv6 address scan over every changed/added file was run; no VPS address was found.
- The three known environment-dependent `cmd/vpnmand` baseline failures were not re-run and their status is unchanged.

## 10. ARM64 build

Not performed. No source code changed; no build artifact or SHA-256 is produced by this task.

## 11. Security and resource review

- No router, firewall, nftables, routing, DNS, UCI, Flow Offload, sysctl, package or rebooting action was performed.
- No secret, credential, subscription URL or VPS IP was added to any artifact.
- Protected untracked files were not read, copied, modified or staged.
- No new daemon, timer, inbound, virtual interface or traffic generator was introduced.

## 12. Remaining risks and NOT TESTED items

- D-06 remains unimplemented; P0–P8 are not available in production.
- Autonomous P6 production traffic proof is unresolved and requires an owner decision.
- S-3 discard semantics require an owner decision on the draft/unsaved-configuration model.
- S-4 last-good/commit protocol, crash recovery and S-5 one-attempt recovery remain unimplemented.
- No target, WSL2 namespace, integration, race or ARM64 build verification applies to this blocked task.
- Task 214 target evidence remains unchanged; Phase 6 is not accepted or complete.

### 12.1 Candidate file scan note

The candidate-file IPv4/IPv6 scan over the changed/added files found only loopback/wildcard addresses in the accepted files and pre-existing public IPv4 occurrences in `ROADMAP.md` (lines 436, 588–589, 608–611). No VPS address was added by Task 217 and no address value is reproduced here. `ROADMAP.md` was left at its starting content and excluded from the commit.

## 13. Router status

No router operation was performed. No router connection, traffic test, service restart, package action or configuration change occurred.

## 14. Git

- Starting `work` HEAD: `09d6e460a3d114b1c1f5afa1585043ece6a77433`.
- Starting `main` HEAD: `4ce3471c5468049f7b92ef388629e0520783b4af`; `main` was not changed.
- Task 217 changes were committed on the existing `work` branch and pushed with a normal fast-forward `git push origin work`; the final commit SHA is reported separately in the task response because this report is part of that commit.
- Changed files: `AGENTS.md`, `analysis/14-stage2-decisions.md`, `analysis/226-phase6-task217-d06-transaction-manager-blocked.md`. `ROADMAP.md` is unchanged.
- Publication to `work` is for owner review and is not owner acceptance of D-06, Phase 6 or any other work.
