# Document 105. Phase 4 delivery report: profile model and Xray configuration compiler

Date: 2026-12-10.
Base: `main` = `work` = `4652df690ad83a3323c0f4e9ad917ddf88a85d6f` (accepted Phase 3).
Task: Phase 4, one vertical slice in the single `work` branch.
**Corrective task 106 (2026-12-11).** The publication order (§1.6), the profile
removal ordering (§1.2) and limitations 2–3 of §5 are corrected in
`analysis/106`; read that report together with this one.

Status: `Implemented` and `verified in test environment` on the host for the
listed scope. Target-router and real-provider stages are **pending explicit owner
authorization**; Phase 4 is not accepted and is not merged into `main`.

## 1. Delivered functionality

### 1.1 Profile Manager

- `internal/profiles` owns `profiles.json` and `assignments.json` through
  `internal/storage`, the only physical writer. A profile holds `route_order`,
  the `direct` and `proxy` rule lists, `domain_strategy`, `global_proxy`,
  `revision`, `state` and the `restricted` flag. It has no `server_id` and no
  VPN/Direct mode.
- Rule types follow document 18 level L3 only: `domain`, `suffix`, `ip`,
  `geoip`, `geosite`, `port`. No other rule type is invented.
- Validation rejects an invalid schema, a bad `route_order` (must be a
  permutation of `direct` and `proxy`), unsupported domain strategies, invalid
  rule values and over-limit profiles. An invalid profile never replaces a
  stored one.
- `Save` supports `expected_revision`; a stale revision returns `VM_ERR_CONFLICT`.
- States `draft`, `saved`, `applied`, `pending_reconnect`, `invalid` exist;
  `SetPending` persists `pending_reconnect` (D-13).
- The built-in `prf_restricted` profile cannot be edited, renamed or removed.
  `profiles.assign` refuses a restricted subscription server with a custom
  profile and a non-restricted server with the restricted profile. Subscription
  switching itself is not blocked.
- Compilation is deterministic: categories follow `route_order`, rules inside a
  category keep their saved order, and the same profile always yields the same
  `Ruleset`.

### 1.2 Assignments and server-set replacement

- `assignments.json` maps `server_id` to `profile_id`. Profiles are preserved
  when a subscription changes.
- After a successful subscription replacement or removal, the subscription
  manager calls the assignment owner with the published server IDs. Assignments
  that reference a server no longer present are removed; a profile is never
  deleted by this step.
- The hook runs only when the server set is actually published. Its failure is
  returned as a storage error and is not reported as success. It does not roll
  back the published server set, and this limitation is recorded in §5.
- Phase 3 manual-server reconciliation is unchanged.

### 1.3 API and ACL

Implemented through the existing registry and handler, with no new method names:

- `vpnmanager.profiles.list`, `.get`, `.save`, `.remove`, `.assign`.
- `vpnmanager.servers.get_strategy`, `.set_strategy`, `.set_override`.
- `vpnmanager.enable`, `vpnmanager.disable`, both as the Core's single long
  operation returning `op_id`.
- `vpnmanager.status` now also returns `process`, `selection` and
  `observability`. A missing engine keeps these blocks absent rather than
  inventing state.

The ACL file already contained the approved profile and server methods; no ACL
widening was needed. Request identity remains SID-only and client-supplied
identity fields are not read.

### 1.4 Xray Config Compiler

- `ProcessManager.Build` delegates to `internal/xray.Compiler`; the compiler
  performs no I/O and no process action.
- Generated elements: server outbounds for VLESS, VMess and Trojan (historical Task 105; Task 134 adds Hysteria2 and the new transport fields, `analysis/134`); the
  `direct` (freedom) and `blackhole` outbounds; one balancer with the standard
  strategy (`random`, `roundRobin`, `leastPing`, `leastLoad`), a `selector`, and
  a `fallbackTag`; the profile routing rules and the final catch-all; the local
  gRPC `api` block with exactly `ObservatoryService`; the standard
  `observatory` block with `subjectSelector`, `probeURL`, `probeInterval` and
  `enableConcurrency`; and the two approved Xray log paths.
- The production configuration has no inbound. Loopback traffic capture is
  Phase 6. A test-only SOCKS inbound is added by the isolated host harness only.
- Manual override narrows the balancer `selector` to the pinned server tag.
  Tag prefix collisions are refused.
- `direct_on_failure=true` produces `fallbackTag: direct`; `false` produces
  `blackhole`. The generator never converts a failed VPN path to DIRECT when
  the setting is false.
- Identical validated input produces byte-identical JSON.

### 1.5 Static invariants and validation

`CheckInvariants` proves, for the generated document:

- the `api` listener is an explicit IPv4 loopback address with a valid port;
- exactly one service, `ObservatoryService`;
- the observatory block exists and its selector is non-empty and does not match
  technical outbounds;
- exactly one balancer, a non-empty selector, no DIRECT/blackhole candidate, and
  an exact manual-override candidate set without prefix collisions;
- `fallbackTag` matches `direct_on_failure` and the outbound exists;
- the first outbound is a server outbound, never DIRECT (G6);
- the balancer candidate set equals the server outbound set (G4);
- the rule count equals compiled profile rules plus one catch-all (G2);
- every rule target matches the compiled profile; no unintended DIRECT appears;
- the routing `domainStrategy` equals the profile value.

`Validate` writes the configuration to a temporary file, runs the exact pinned
Xray binary with `run -test -config`, bounds the run with a timeout, always
removes the file and never returns Xray stderr, which can echo configuration
content.

### 1.6 Last-known-good publication and process lifecycle

`internal/engine` loads settings, servers and the selected profile, builds the
configuration, validates it, publishes it atomically to `xray/config.json` and
only then calls the existing `ProcessManager.Start`. A generation or validation
failure never replaces the published file. The engine owns no process, lock,
launcher or storage implementation; the accepted Phase 2 lifecycle is unchanged
and no automatic restart was added.

### 1.7 Observatory

`internal/xray.Observatory` calls the upstream
`xray.core.app.observatory.command.ObservatoryService/GetOutboundStatus` on
`127.0.0.1` with the approved 2 s whole-RPC deadline and no automatic retry. The
service and message definitions were read from the pinned source
(v26.11.9, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`). The response is
decoded by a small protobuf reader; no Xray module is linked.

States are `ok`, `no_data`, `stale`, `error`. Error codes are `unimplemented`,
`deadline_exceeded` and `api_error`; `engine_down` is process state and is
reported separately, so an RPC error is not presented as a VPN failure. Freshness
uses the per-record `last_try_time` and the 302 s bound (300 s cycle plus the
approved 2 s grace). Fallback is always marked `source: derived` with basis
`no_alive_outbound`; the selected outbound and the fact that `fallbackTag` was
applied are not claimed.

### 1.8 LuCI

- New `vpnmanager/profiles` page: list, create, edit and remove profiles,
  category order, domain strategy, global proxy, DIRECT/PROXY rule lists.
  Restricted and built-in profiles have no edit or delete controls.
- The overview keeps three things apart: configuration state, the Xray process
  and the Observatory observation. It shows the strategy, the automatic/manual
  mode and the pinned server, and it offers explicit start and stop actions.
  The page states that process and observation state do not prove that device
  traffic is routed through VPN.
- No separate web application and no new UI framework were added.

## 2. Changed files

New: `internal/profiles/{model,store}.go`, `internal/engine/engine.go`,
`internal/xray/{config,compiler,invariants,validate,observatory}.go`,
`internal/api/{profiles,runtime}.go`, LuCI `profiles.js`,
`tools/xray/{phase4-host-tests.sh,testdata/compiler-gen/main.go,testdata/obs-client/main.go,testdata/phase4-client.py,testdata/phase4-server.py}`,
this report.

Changed: `internal/profiles/profiles.go` (stub replaced by the manager),
`internal/subscriptions/manager.go` (assignment reconciliation hook),
`internal/xray/process.go` (Build delegates, Validate implemented),
`internal/api/{api,features}.go`, `cmd/vpnmand/main.go`, LuCI `overview.js`,
`menu.d/luci-app-vpnmanager.json`, `go.mod`, `go.sum`, tests.

## 3. Verification evidence

### 3.1 Host build and tests (Linux, WSL2 Ubuntu 24.04, Go 1.27.4)

- `go vet ./...` — pass.
- `go test ./...` — all packages pass.
- `go test -race ./internal/profiles ./internal/xray ./internal/api ./internal/subscriptions`
  — pass.
- `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build -trimpath -buildvcs=false -ldflags "-s -w" ./cmd/vpnmand`
  — pass; ARM64 static stripped ELF (final hash in §6).
- Windows host: `go test ./...` passes except three `cmd/vpnmand` tests that
  need `flock`. This is the known Windows limitation of the accepted Phase 2
  launcher and reproduces on the previous base; it is not a Phase 4 regression.
- `node --check` on the two new/changed LuCI views — pass.
- `git diff --check` — pass.

### 3.2 Real pinned Xray binary (v26.11.9) — compiler-generated configurations

`tools/xray/phase4-host-tests.sh` on the WSL2 host with the Task 78 AMD64 binary
and the Task 78 loopback fixtures:

| Check | Result |
|---|---|
| `xray run -test` — VLESS+REALITY TCP+Vision | PASS |
| `xray run -test` — VMess WS+TLS | PASS |
| `xray run -test` — Trojan TLS | PASS |
| 1 MiB loopback transfer, SHA-256 match — VLESS+REALITY | PASS |
| 1 MiB loopback transfer, SHA-256 match — VMess | PASS |
| 1 MiB loopback transfer, SHA-256 match — Trojan | PASS |
| `GetOutboundStatus` from a real running Xray process | PASS (1 record) |

The first runs exposed three real configuration defects that static checks alone
did not catch: `routing.balancers` must be a list of balancer objects, the
balancer definition belongs under `routing`, and the catch-all rule needs an
explicit network condition. All three were fixed and the full harness then
passed. The Task 78 fixture certificate had expired; the harness creates a
short-lived local certificate for both sides.

### 3.3 Not executed

- No target-router test (Stage 3): owner authorization was not given.
- No real provider server test (Stage 5): owner authorization was not given.
- The LuCI pages were not opened in a browser or through uhttpd/rpcd.
- No engine-level end-to-end test through `enable` with real storage and a real
  process is recorded; the compiler, validation, observatory and process
  components were verified separately.
- No system-wide interception, DNS, IPv6 or policy routing was exercised.

## 4. Audit findings

| Class | Finding | Resolution |
|---|---|---|
| Major | Balancer and catch-all JSON shape was rejected by the real binary | Fixed; verified by `run -test` and transfers |
| Major | Tag-to-server mapping was empty after restart and was read without a lock | Fixed: mapping is derived from the current server set and guarded by a dedicated lock |
| Minor | `enable` while Xray already runs returns `VM_ERR_CONFLICT` instead of restarting | Accepted: no implicit restart; documented limitation |
| Minor | Assignment reconciliation failure is reported after the server set is published | Documented residual mode |
| Minor | Compiler TLS settings rely on a trusted chain; the harness adds its test certificate | Test-only transformation, documented |
| Minor | The gRPC dependency raises the daemon binary to 12.3 MB | Documented; target flash impact is a Stage 3 check |

No unresolved Critical or Major finding remains for the host scope.

## 5. Accepted risks and limitations

1. The generated configuration has no production inbound; device traffic is not
   intercepted. The data-transfer evidence uses a test-only loopback inbound and
   does not prove system-wide routing.
2. Enabling or changing a profile or selection requires Xray to be stopped; an
   explicit restart/apply flow is not part of Phase 4.
3. `profiles.json` and `assignments.json` are separate atomic files, not one
   transaction. A failure after the profile write can leave the assignments file
   older; the API reports the storage error and no cross-file guarantee is made.
4. A reconciliation failure after a successful server-set publication is
   returned as an error but does not roll back the published set.
5. The Observatory probe uses the approved external `probeUrl`; in an isolated
   network the first cycle may report no data, and `leastPing`/`leastLoad` can
   then use `fallbackTag`.
6. `leastLoad` is labelled "Xray's available estimate", not a load measurement.
7. The LuCI pages are statically checked only.

## 6. Git state

`work` contains the Phase 4 commits on top of the accepted Phase 3 `main`.
Nothing was merged into `main`; no other branch was created; the protected
`task77-documentation-corrections.patch` (SHA-256
`a8ca9457a3ec6ceb9c20d86f85c203bdc49a4af34dc7c1babddd290b20feed6d`) is
untouched.

ARM64 static stripped build of `cmd/vpnmand`: 12 320 928 bytes, SHA-256
`31b23d5121fc831f5b9e524befb8265f8a3abe3b14b02cdfd505294816d7a52e`.

`google.golang.org/grpc` is the only new module dependency. The existing
project has no gRPC transport, and the native Observatory is a gRPC service; the
approved local client cannot be built without it. No Xray module is linked: the
service and message definitions were taken from the pinned source and decoded by
a small local reader. The dependency roughly triples the daemon binary size
(Phase 3 daemon was about 3.4 MB). Flash impact on the target is a Stage 3
measurement, not a proven figure, and must be checked against the package size
before release.

## 7. Stage status

| Stage | Status |
|---|---|
| 1. Implementation and host-side integration | Complete for the host scope in §1 and §3 |
| 2. Independent audit and first polishing round | Complete for the host scope; findings in §4 |
| 3. Target-router testing (Xiaomi AX3000T) | **Pending explicit owner authorization** |
| 4. Second polishing round | Pending Stage 3 |
| 5. Real-server testing | **Pending explicit owner authorization and credentials** |

No router or provider operation was performed. Phase 4 is ready for owner
review of the host-side slice; it is not accepted.
