# Task 196 — Phase 6 Initial IPv4 Policy Manager Backend and Guarded TPROXY Lifecycle

**Date:** 2026-12-23
**Branch:** `work` (starting HEAD `f79e56e58cc993681ac454990d9779c99315e914`; `main` remained `4ce3471c5468049f7b92ef388629e0520783b4af`).
**Protected untracked files preserved:** `.wsl_tmp_config`, `task77-documentation-corrections.patch`.
**Status:** initial IPv4 production backend slice implemented, build-verified and host-integration-verified in isolated WSL2 network namespaces; AX3000T target verification NOT TESTED; production Xray integration BLOCKED by the absent listener/readiness contract; full Phase 6 is NOT complete or accepted.

## 1. Scope and result

Implemented the real IPv4 Policy Manager kernel backend and guarded TPROXY lifecycle (`Stage`, `Apply`, `Rollback`, `Remove`, `Status`) in `internal/policy`, preserving the existing `Policy` interface and `Stub`. The slice owns only the project's `inet vpnmanager` table, fwmark `0x1000`, `ip rule`, routing table `1000` with its exact local route, and the initial `br-lan` IPv4 TPROXY policy.

`cmd/vpnmand` still registers `policy.NewStub()`. `internal/xray` configuration generation, process ownership and inbounds were not changed. No production transparent listener or readiness contract was invented; the backend uses an injected `ListenerChecker` boundary and refuses Apply without positive readiness.

## 2. Changed files and implementation summary

| File | Change |
|---|---|
| `internal/policy/policy.go` | Expanded existing contract types (`Desired`, `Plan`, `Applied`, `Status`, `ListenerChecker`); kept `Policy` interface and every operation of `Stub` returning `VM_ERR_UNSUPPORTED`; comments converted to English where touched. |
| `internal/policy/exec.go` | New argv-only `Runner`/`ExecRunner` (no shell), narrow `HostProbe`/`OSProbe` (interface/bridge detection with netns-aware fallback, TPROXY module availability, bridge-netfilter sysctl read, firewall UCI Flow Offload read). Read-only probes only. |
| `internal/policy/plan.go` | New validation/normalization, deterministic generation-bound `PlanID`, immutable plan metadata, nft script renderer, canonical nft JSON readback parser/verifier, mark-usage scanner. Inputs are validated/normalized; user strings never become nft/command syntax fragments. |
| `internal/policy/backend.go` | New `Backend` lifecycle, preflight/ownership/conflict checks, routing support installation/cleanup, atomic nft apply/delete, readback verification, rollback/previous restore, explicit emergency state, idempotent Remove and read-only Status mismatch detection. |
| `internal/policy/backend_test.go`, `fake_test.go`, `nft_test.go` | New host unit/command tests with injectable runner/probe/listener seams; covers validation, deterministic plan, side-effect-free Stage, capability/conflict refusals, stale plans, apply order/idempotency, listener gating, failure/rollback/emergency/cleanup, Remove ownership/order/idempotency, Status read-only mismatch detection, precedence/DNS, concurrency, exact nft script/check/args/no-shell/no-broad-delete checks. |
| `internal/policy/namespace_linux_test.go` | New Linux/WSL2 network-namespace integration tests (client/router/upstream namespaces, real `br-lan` bridge, real nftables/ip routes/rules, `IP_TRANSPARENT` TCP/UDP listeners, failure-injection runner). |
| `internal/vmerrors/vmerrors.go` | Added Phase 6 error codes `VM_ERR_NFT`, `VM_ERR_ROUTE`, `VM_ERR_RULE`, `VM_ERR_MARK_BUSY`, `VM_ERR_TABLE_BUSY`, `VM_ERR_TPROXY_UNAVAILABLE`, `VM_ERR_CAPABILITY`, `VM_ERR_POLICY_EMERGENCY`; package comment converted to English where touched. |
| `internal/xray/process_test.go` | Updated the launcher-guard allowlist to permit non-Xray tool-execution helpers (`internal/devices/discovery.go` pre-existing baseline false positive and new `internal/policy/exec.go`) only when the source contains no `xray` reference and no `os.StartProcess`; the Xray launch guard remains enforced for all other files and the check-only `validate.go` shape. |

No `cmd/vpnmand/main.go`, Xray config/process, UCI, sysctl, Flow Offload, DNS, packaging or LuCI changes were made.

## 3. Ownership, policy scope and lifecycle

- **Resource identity**: table `inet vpnmanager` (never `inet fw4`), fwmark `0x1000`, routing table `1000`, hook priority `-145`, exact rule `fwmark 0x1000 lookup 1000`, exact local route `local default dev lo table 1000`. Ownership marker is the table comment `vpnmanager:v1:owner:policy:gen:<gen>`; set/chain comments carry the generation. Existing foreign/unmarked tables, occupied mark/table/hook/routes, and ambiguous exact routing resources are refused without modification.
- **Initial slice**: only `ModeCapture`, IPv4, ingress `br-lan`, router OUTPUT excluded, DNS TCP/UDP port 53 excluded. Precedence is encoded as: Always DIRECT MAC set return first; DNS port 53 return; optional selected-for-PROXY MAC scope guard; UDP allowlist `goto tproxy_udp`; non-allowlisted UDP direct; selected TCP `goto tproxy_tcp`; unmatched `return`. Non-selected clients and non-allowlisted UDP are not intercepted.
- **Fail-closed TPROXY**: each TPROXY statement is followed immediately by a terminal `drop`. If the transparent listener is unavailable, TPROXY returns `NFT_BREAK` and the packet hits drop, never falling through to DIRECT. No general drop exists for traffic that was not selected as VPN-intended.
- **Stage**: validates input, probes capabilities/conflicts, runs `nft -c -f -` (check mode) and stores an immutable generation-bound plan without changing kernel tables/routes/rules.
- **Apply**: requires a positively ready listener via injected `ListenerChecker`; checks generation/ownership/conflicts; installs route and rule before the single atomic nft batch; verifies full readback, interface bridge status and listener readiness. Replacement of an existing owned generation is one atomic `delete table inet vpnmanager` + new table script. Failure restores/verifies the last applied generation, or for initial apply removes only resources created by that attempt; if an interception table may remain, cleanup preserves routing support rather than weakening policy. Failed restoration/cleanup enters explicit `POLICY_EMERGENCY` and blocks further Apply/Rollback until explicit Remove.
- **Rollback**: restores a known-good staged generation with routing support first, atomic nft apply and verification; failure enters emergency without removing protective resources.
- **Remove**: removes only positively owned resources in safe order (interception table first, then exact ip rule, then exact route), verifies absence, is idempotent and handles explicit emergency recovery. Foreign resources are untouched.
- **Status**: read-only comparison of applied generation, table/sets/chains/rules readback, routing resources, listener readiness, conflicts and emergency details; reports mismatch without repairing.

## 4. Preflight gates and `br_netfilter` finding

Preflight checks `nft`/`ip` tools, `br-lan` bridge and `lo`, TPROXY module loaded/available, `br_netfilter` state, `/etc/config/firewall` Flow Offload settings, any nftables flowtable, hook priority `-145`, foreign mark use, `inet fw4` INPUT policy/rules, foreign table ownership, ip rule mark/table occupancy and routing table `1000` occupancy. Missing capability/unknown/incompatible state refuses safely; no tool/module installation, sysctl, Flow Offload, fw4 or UCI mutation occurs.

During WSL2 namespace testing, TPROXY initially marked/routed traffic to INPUT but the transparent listener never received the connection. This matched the known `br_netfilter` + TPROXY socket-orphan kernel interaction: IPv4 bridge netfilter runs TPROXY early in `br_nf_pre_routing()`, then the IPv4 receive path orphans the socket association. In the isolated test network namespace only, setting `net.bridge.bridge-nf-call-iptables=0` made TCP/UDP TPROXY delivery work (original destination `10.20.0.2:8080`/`:6000` preserved). The host WSL sysctl remained `1` before and after (isolated netns only). Production preflight therefore refuses enabled IPv4 `br_netfilter` and accepts absent/disabled state for L3-routed `br-lan` traffic through the router gateway, where normal IP prerouting runs. L2-bridged frames not addressed to the router are outside interception. Target packet-path verification remains `TV-01` NOT TESTED.

## 5. Xray listener integration blocker and smallest owner decision

`internal/xray` currently enforces `inbounds: []` and only `ObservatoryService` in generated production configurations; there is no approved transparent listener creation or positive readiness API. Inventing one would change an unapproved Xray config/process/API boundary. Therefore the backend is not wired into `cmd/vpnmand`, and the production listener readiness checker is nil there.

**Blocker:** no approved Xray transparent listener/readiness contract. **Smallest owner decision:** approve an Xray Manager-owned transparent inbound/listener readiness contract (listener bind/port ownership plus a positive readiness query for the Policy Manager), then wire it into `vpnmand` without changing unrelated Xray process/config boundaries.

## 6. Tests and evidence

### Host / WSL commands

| Check | Environment | Result |
|---|---|---|
| `go test -count=1 ./internal/policy ./internal/vmerrors ./internal/xray` | Windows Go 1.27.4 windows/amd64 | PASS |
| `go vet ./...` | Windows Go 1.27.4 | PASS |
| `gofmt -l internal/policy internal/vmerrors internal/xray` | Windows | no output (PASS) |
| `git diff --check` | Windows Git Bash | PASS |
| `go test -count=1 ./...` | Windows | FAIL only in three pre-existing `cmd/vpnmand` tests because kernel `flock` is unavailable on Windows (`VM_ERR_UNSUPPORTED: xray.lock: kernel flock is not available on this platform`); all other packages pass. Known platform limitation (`analysis/00`/AGENTS). |
| `go test -race -count=1 ./internal/policy` | Windows | Could not run: `-race requires cgo; enable cgo by setting CGO_ENABLED=1`. |
| `go test -count=1 ./...` | WSL2 Ubuntu 24.04, Go 1.27.4 linux/amd64 | PASS (all packages, including `cmd/vpnmand` and `internal/xray`). |
| `go test -race -count=1 ./internal/policy` | WSL2 Ubuntu 24.04, Go 1.27.4 | PASS (1.456s). |
| `go test -count=1 -v -run TestNamespaceTPROXY ./internal/policy` | WSL2 kernel `6.18.58.1-microsoft-standard-WSL2`, `unshare -rnm`, isolated client/router/upstream netns, nftables 1.0.9 from `$HOME/.cache/nft-tool` wrapper | PASS: `TestNamespaceTPROXYPacketPath`, `TestNamespaceTPROXYListenerGatingStalePartialFailureAndRollback`, `TestNamespaceTPROXYForeignAndFW4Refusal`. |

### Namespace test coverage (host-integration evidence)

- Selected TCP reaches the transparent listener with original client source and original destination `10.20.0.2:8080` preserved; upstream receives no direct flow.
- Allowlisted UDP (`6000`) reaches the transparent listener with original destination preserved and payload intact; non-allowlisted UDP (`9999`) and DNS UDP/TCP (port 53) go DIRECT; router-originated TCP/UDP go DIRECT; non-selected client MAC traffic is DIRECT; Always DIRECT overrides both TCP selection and UDP allowlist.
- Listener loss causes terminal drop/no DIRECT on selected TCP and UDP, and `Status` reports listener mismatch; restarting the listener restores healthy status.
- Listener gating refuses Apply before ready; stale plan refused; partial initial Apply failure cleans created resources and retry succeeds; failed Apply preserves previous generation; failed rollback enters emergency with protective generation kept; explicit Remove recovers; repeated Apply/Remove are idempotent; foreign nft table, hook priority, mark, ip rule, routing table and route are untouched/refused; `fw4` INPUT drop refusal leaves fw4 unchanged and permissive empty fw4 INPUT passes.
- Isolated namespace disables bridge netfilter only inside the test netns; host WSL sysctl stayed `1`.

## 7. AX3000T verification status

Read-only preflight was completed with no router mutation. Observed:

- OpenWrt 25.12.6 r33311-981c978eff, kernel `6.12.112 aarch64`, nftables v1.1.6.
- Only `inet fw4` nftables table; `nft_tproxy` and `nf_tproxy_ipv4` loaded; routing table `1000` does not exist; default ip rules only; `br-lan` is a bridge.
- `br_netfilter` module/sysctls absent (`/sys/module/br_netfilter` absent, bridge-nf-call-iptables/ip6tables sysctls absent).
- Flow Offload software and hardware enabled (`firewall.@defaults[0].flow_offloading='1'`, `flow_offloading_hw='1'`) with flowtable `ft` in `inet fw4` (flags `offload`, devices including `br-lan`/`wan`).
- `inet fw4` `input` chain policy `drop` with rules.
- `vpnmand` PID 31917 running; no Xray process observed; no production transparent listener (and `ss`/`netstat` unavailable on target, so listener verification was not inferred).
- `/proc/net/nf_conntrack` baseline count 252 lines only; no flush or conntrack deletion performed.

**NOT TESTED / refused:** router packet-path tests, activation, Stage/Apply on target, firewall/Xray/vpnmand service restarts, Flow Offload changes, fw4 changes, UCI/network changes, package operations, conntrack changes and reboot were not performed. Safe refusal gates are effective: Flow Offload software/hardware + flowtable (`TV-02`), fw4 INPUT policy drop (`TV-03`), no production Xray listener (`REQ-210`/`VM_ERR_TPROXY_UNAVAILABLE`), and target table/mark/hook validation (`TV-04`) remains unexecuted. `TV-01`…`TV-05` remain NOT TESTED on the target. No non-interruption rule was weakened to obtain a PASS.

## 8. Skipped/blocked checks, limitations and residual risks

- Production integration is blocked by the absent approved Xray transparent-listener/readiness contract; `cmd/vpnmand` remains on `Stub`.
- Full Phase 6 requirements (classifier/`Decide`, profiles/routing model, Transaction Manager P0–P8, exact affected-flow conntrack termination, DNS integration, UI, geodata, selection implementation, packaging) are outside this slice and remain unimplemented/NOT TESTED; Phase 6 is not complete or accepted.
- Backend lifecycle records (`staged`, `applied`, `emergency`, plan memory) are in-memory; after process restart an existing owned table requires explicit Remove before a new Apply (pre-existing owned table without a recorded applied generation is refused), preventing adoption of unknown state but not providing journal recovery (Transaction Manager scope).
- `ProxyMACs` was added to `Desired` for selected-PROXY client scope; an empty list means all non-Always DIRECT clients. `TProxyLocalAddr` is loopback `127.0.0.1`; the eventual approved Xray listener must bind/be reachable consistently with the readiness contract.
- `br_netfilter` enabled is deliberately refused because of the socket-orphan interaction; L2-bridged frames not addressed to the router are not intercepted by this slice. Target routed packet-path proof remains pending an authorized safe window.
- Router Flow Offload/fw4 INPUT and missing production listener prevented router packet tests; no target PASS is inferred from host/WSL evidence.
- Windows `-race` requires cgo unavailable in this shell; race evidence is from WSL2 Linux with the same Go version. Windows full-suite failure is limited to the known `cmd/vpnmand` kernel-flock unavailability and is not a failure on Linux/WSL.

## 9. Documentation updated

- `analysis/00-README.md` — Task 196 status with evidence levels and blockers.
- `ROADMAP.md` — Phase 6 initial-slice status (Phase 6 not complete/accepted).
- `analysis/10-stage2-architecture.md` — `br_netfilter` behavior/preflight and `TV-01` evidence update.
- `analysis/11-stage2-component-contracts.md` — Task 196 implementation status note and precise bridge gate.
- `analysis/17-requirements-matrix.md` — Task 196 partial-implementation note; full requirements remain active/not complete.
- `analysis/20-state-machines.md` — Task 196 partial implementation and host-integration-only note.
- `analysis/21-conflicts-risks-open-questions.md` — `TV-01` evidence update and Xray listener contract blocker/smallest owner decision.
- `analysis/23-test-plan.md` — Task 196 partial coverage note; target scenarios remain NOT TESTED.
- `analysis/52-runtime-integration-plan.md` — Task 196 implementation/integration status note.
- `analysis/202-phase6-task196-policy-manager-backend-implementation-report.md` — this report.

No decision register entry was added or changed; D-47/D-48/D-53 were not reopened. `main` was not modified. Protected untracked files remain untouched.
