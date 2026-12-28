# Task 218 — Phase 6 D-06: Transaction Manager with LuCI Browser Canary — BLOCKED at P6 contract gate

Date: 2026-12-28
Task: 218
Branch: `work`
Verdict: **BLOCKED**

This report records the Task 218 narrow P6 contract-gate result. Product code, API/candidate/UI/canary implementation, Transaction Manager, tests and ARM64 build were not started. No router operation was performed.

---

## 1. Status

**BLOCKED.** The owner approved the LuCI browser-originated production canary (S-2 update) and the separate candidate configuration model (S-3 update). Implementation stopped before product code because two mandatory P6 validations cannot be implemented with the approved existing mechanisms:

1. Reliable browser-to-device identity: the daemon cannot obtain a trusted LAN client IP/MAC for the browser request.
2. Authoritative expected VPN egress: no approved source or proof contract can establish that the observed egress is the expected VPN egress rather than only an observed public IP.

Per the Task 218 stop conditions, no weaker proof or partial Transaction Manager was implemented.

## 2. Initial Git state

- `work` and `origin/work` HEAD: `2d59e755f9781c187e492aa9384131d918a5c800`.
- `main` and `origin/main`: `4ce3471c5468049f7b92ef388629e0520783b4af`; `main` is an ancestor of `work`.
- Working tree contained only the protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch`; both were not read, copied, staged or modified.

## 3. Dependency map and source inspected

1. **LuCI UI:** static browser JavaScript views in `luci/htdocs/luci-static/resources/view/vpnmanager/*.js`; they call `rpc.declare` over the existing LuCI/rpcd ubus path. No LuCI server-side controller exists in this project.
2. **ACL:** `luci/acl.d/luci-app-vpnmanager.json` grants read/control/admin ubus method groups through rpcd sessions; no new method or ACL change was made.
3. **ubus transport:** `internal/ubus/dispatch.go` extracts only `ubus_rpc_session`, validates it through `session.access`, and calls the handler with `requestctx.WithSessionSID`. `Invoke.Peer` is the ubus client id of the rpcd connection, not a browser network address.
4. **API/config:** `internal/api/config.go` implements `get`, `set`, `validate`; `apply` and `discard` remain unsupported. `vpnmanager.operation.cancel` is declared in the registry but has no handler. `internal/engine/config.go` persists `config.set` immediately; revision is a hash of the saved document; there is no candidate document.
5. **Core:** `internal/core` owns the single operation slot, client-token idempotency and operation status. `cmd/vpnmand/main.go` still registers `txn.NewStub()`.
6. **Xray Manager:** `internal/xray` owns compile, `xray run -test` validation, single-launcher process lifecycle, TCP/UDP socket and `IP_TRANSPARENT` readiness, and the loopback Observatory gRPC client. The compiler enables only `ObservatoryService`. There is no `VerifyTraffic`, `TrafficProof` or `trial_id` implementation.
7. **Policy Manager:** `internal/policy` owns staging (`nft -c`), apply, readback, rollback, remove, status and recovery. Prerouting excludes non-`br-lan` ingress and router-local destinations; no router-originated interception exists.
8. **Storage:** `internal/storage` provides single-file atomic publication with three outcomes (not published, published-unconfirmed, published). No multi-file generation/commit protocol exists.
9. **Devices:** `internal/devices` reads DHCP leases and the neighbour table (`ip neigh show` for LAN interfaces) to map an observed IP/MAC pair to a device record; it requires a trusted IP to perform the mapping.

## 4. P6 browser-to-device identity gate — FAILED

### 4.1 Requirement

P6 requires that the browser request be reliably associated with a registered LAN device that is eligible for PROXY under the candidate policy. Always DIRECT and other DIRECT-exempt devices cannot pass. `canary_mac` or any client-supplied claim cannot prove browser identity. A new source-IP/MAC identity mechanism must not be invented.

### 4.2 Evidence

- The LuCI views are browser-side JavaScript. They cannot report their own LAN IP or MAC through a trusted channel; browsers do not expose a trustworthy MAC, and self-reported values are untrusted.
- The daemon's only inbound network context is the ubus connection from rpcd/ubusd. `internal/ubus/dispatch.go` parses only the SID from the request data and authorizes through `session.access`; the handler context carries only that SID (`internal/requestctx/requestctx.go`). The incoming ubus message's `Peer` field is an ubusd client identifier (rpcd), not the browser's LAN address.
- `internal/devices/discovery.go` can map an IP to a MAC from the LAN neighbour table only when a trusted IP is supplied. No trusted browser IP reaches `vpnmand`.
- There is no LuCI server-side (uhttpd-side) component in this project that observes the HTTP peer address and supplies it through an authenticated router-local mechanism. The project has only static LuCI views. Adding such a controller or a new identity method would be a new architecture/ACL component and is not approved by Task 218.
- SID-only authorization rules forbid trusting UID/GID, `SO_PEERCRED`, ubus attributes, request-body identity fields or user-supplied `canary_mac` as authority.

**Conclusion:** the browser cannot be reliably associated with a registered PROXY-eligible LAN device using the approved existing mechanisms.

## 5. Expected VPN egress validation gate — FAILED

### 5.1 Requirement

P6 must establish that the observed egress is consistent with the expected VPN path and that the request did not use an unverified WAN/DIRECT path. A successful HTTPS response or an observed public IP alone is insufficient. Hardcoding a VPS address, inferring from a guessed WAN address, or treating Observatory/proxy status as proof is forbidden.

### 5.2 Evidence

- **No authoritative expected-egress metadata.** `settings.json`, server records and profile records contain the configured VPN endpoint `Host` (server address or domain), not an authoritative outbound/egress address. The endpoint address is not proof of the egress address (NAT, provider routing, CDN/multi-address or different exit can change it).
- **Xray Observatory is availability only.** `internal/xray/compiler.go` enables only `ObservatoryService`; `internal/xray/observatory.go` decodes outbound status (`alive`, `delay`, `last_error_reason`, timestamps). It reports neither the egress address nor proof that a particular browser request traversed the managed Xray.
- **Existing external endpoints return only observed data.** The approved Observatory probe URL (`http://cp.cloudflare.com/generate_204`) returns a status code for outbound probing. Existing test evidence used public IP-echo endpoints to observe an egress address. Such a response contains only the IP observed by that endpoint; it has no approved nonce/trial reflection, no route attestation and no binding to the `trial_id`. A non-approved external service or new nonce-echo endpoint dependency is not authorized.
- **Xray access logs cannot bind the trial or prove expected egress.** Log entries identify the destination and outbound tag but not the LAN source identity or a URL query nonce, cannot be tied deterministically to a single browser trial, and still do not establish that the outbound's egress matches an authoritative expected value.
- **No authoritative server/provider metadata is present.** Subscriptions and profiles contain connection parameters only; no provider-published expected egress address or signed egress statement exists in the project.

**Conclusion:** P6 cannot authoritatively validate expected VPN egress with approved existing mechanisms. Reporting `PASS` from an IP-echo response alone would weaken P6 and is forbidden.

## 6. S-3 and owner decisions recorded

The owner decisions were recorded in `analysis/14` §15:

- **S-2 update:** LuCI browser-originated real-traffic P6 canary is the approved production mechanism; direct ubus/CLI Apply must return `P6_BROWSER_CANARY_REQUIRED`. The exact browser-identity and expected-egress validation contracts remain open.
- **S-3 update:** separate confirmed applied configuration, persistent editable candidate configuration and runtime/applied state; `config.set` edits only the candidate, `config.get` distinguishes candidate/applied revisions, `config.apply` requires and snapshots the exact candidate revision, Commit promotes the candidate, failed Apply keeps the candidate and rolls back runtime, and `config.discard` resets the candidate to the last confirmed applied configuration without changing live Xray, policy, last-good, rollback state or intent.

No candidate model or API change was implemented because the P6 gate blocks the coherent D-06 implementation.

## 7. Smallest owner decisions required

1. **Trusted browser-to-device identity binding.** Approve a specific mechanism by which a router-side component observes the trusted client address of the authenticated LuCI request and binds it to the trial, for example an approved LuCI server-side controller path with uhttpd-observed peer address plus a defined authenticated daemon method/ACL that notifies `vpnmand` of the trial client address, with neighbour-table IP→MAC mapping to a registered device and candidate-policy eligibility check. State the component owner, authentication, ACL method, freshness and anti-spoofing rules. Client-supplied IP/MAC/`canary_mac` must remain untrusted.
2. **Authoritative expected-egress contract.** Approve either:
   - explicit per-server/profile expected-egress metadata (operator-entered or imported) with a stated trust model (configuration assertion, not cryptographic attestation), or
   - an approved verification endpoint contract that reflects a single-use trial nonce and returns the observed egress, with exact allowed destination(s), TLS/CORS/response schema, nonce binding and trust model, together with the value compared as the expected egress, or
   - an explicit revision of the S-2/D-06 P6 proof definition.

Both decisions are required before product implementation. Approve only if the resulting proof meets S-2; do not weaken P6 silently.

## 8. Work completed and not started

Completed (documentation/governance only):

- `analysis/14-stage2-decisions.md` §15: recorded the Task 218 owner decisions and the P6 contract-gate findings.
- `ROADMAP.md`: classified existing IPv4 literals, replaced the confirmed pre-existing VPS IPv4 literals (lines 436, 588, 609, 610) with `[VPS_IP_REDACTED]`, and added the Task 218 blocked status. Values are not reproduced here. The remaining non-VPS literals are loopback (`127.0.0.1`), wildcard (`0.0.0.0`), a WSL kernel version and the previously documented router WAN address (not classified as a VPS address).
- This report.

Not started:

- Transaction Manager P0–P8 implementation and `txn.NewStub()` replacement.
- Candidate configuration storage/revisions and `config.discard`.
- `config.apply`, `operation.cancel` and browser canary proof API/UI.
- Durable generation snapshots, commit marker, journal and recovery.
- Unit, integration, fault-injection, WSL2 namespace tests and ARM64 build.

## 9. Tests, checks and ARM64 build

- No Go or JavaScript source changed; no `gofmt`, `go vet`, Go tests, race tests, LuCI checks, WSL2 tests or ARM64 build were required or performed for the unchanged implementation.
- `git diff --check` passed on the changed documentation.
- Candidate and staged-diff VPS IPv4/IPv6 scans passed after the Roadmap redaction; no VPS address was added. No address value is reproduced in this report.
- No assertion of build, integration, target or release verification is made.

## 10. Security and resource review

- No router, firewall, nftables, routing, DNS, UCI, Flow Offload, package, reboot or traffic action was performed.
- No new daemon, inbound, virtual interface, listener, callback endpoint or external service was introduced.
- SID-only authorization, fail-closed behavior, D-54/D-56 semantics and existing component ownership were not changed.
- Protected untracked files were not read, copied, modified or staged.

## 11. Remaining limitations and NOT TESTED

- D-06 Transaction Manager, browser canary, candidate configuration and durable recovery remain unimplemented.
- Reliable browser-to-device identity and authoritative expected-egress validation remain open owner decisions.
- Phase 6 remains incomplete and not accepted; Task 217's historical report is unchanged.
- Router behavior, target hardware, packet path and release readiness were not tested in this task.

## 12. Router operations

NONE. No router connection, traffic test, service restart, package action or configuration change occurred.

## 13. Git

- Base commit: `2d59e755f9781c187e492aa9384131d918a5c800` on `work`.
- Task 218 documentation commit is made on the existing `work` branch and pushed normally to `origin/work`; the exact commit SHA and verified remote SHA are reported in the task response (this report is part of the commit).
- `main` was not changed.
- Changed files: `analysis/14-stage2-decisions.md`, `ROADMAP.md`, `analysis/227-phase6-task218-d06-browser-canary-blocked.md`.
- Push to `work` is publication for review, not owner acceptance of D-06, Phase 6 or any other work.
