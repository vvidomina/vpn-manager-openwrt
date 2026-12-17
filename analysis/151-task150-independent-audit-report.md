# Task No. 151 — Task 150 Independent Audit Report

**Date:** 17.12.2026. **Branch:** `work`. **Audited task:** Task 150, real
Hysteria2/QUIC tunnel verification on AX3000T. **Base HEAD:**
`f8918d8ad2166e1df34fac9b8a8db2d3486f95f7` (verified parent of Task 150 commit `eb6deddb83f4b1c42be80f503330b1cc784b2781`). **Main:** unchanged
(`4652df690ad83a3323c0f4e9ad917ddf88a85d6f`). No code changes were in scope.

## 1. Audit scope and method

Independent review of Task 150 evidence against the task requirements and T-06
acceptance criteria:

- Preconditions: Git branch/HEAD/untracked files, installed Test Build manifest,
  pinned Xray version, router baseline hashes, processes, settings, WAN/DNS,
  nftables, `ip rule` and crontab.
- Server identity: product API subscription and server data for
  `sub_6ab25742` / `srv_9d03e7828e6d`, actual imported protocol, transport,
  TLS/SNI/ALPN, auth presence and endpoint DNS/HTTPS reachability.
- Configuration: sanitized generated config confirmed only the selected
  Hysteria2 outbound (`protocol: hysteria`, settings version 2, `network:
  hysteria`, TLS, non-empty auth), no TCP transport, no alternate server, a
  narrow `domain:cloudflare.com` proxy rule and explicit DIRECT catch-all.
- Test copy integrity: only one loopback `test-socks` inbound (`127.0.0.1:10810`,
  UDP disabled) and balancer fallback `direct` -> `blackhole`; pinned
  `xray run -test` returned `Configuration OK`.
- Harness ownership: `vpnmand` stayed PID 8766; harness PID 10277 / Xray PID
  10285 parent relationship, cmdline, ProcessManager lock fd and `netstat -lntp`
  ownership of `127.0.0.1:10810` and `127.0.0.1:18085` by Xray; only one Xray.
- Actual UDP evidence: during HTTPS transfer, `netstat -unap` showed UDP socket
  owned by Xray PID 10285; Xray fd socket inode matched `/proc/net/udp6`;
  `/proc/net/nf_conntrack` showed a router-origin UDP flow
  `178.66.70.101:54891 -> 45.136.116.241:443` with growing outbound and inbound
  packet/byte counters and `[ASSURED]`; no Xray TCP connection to the server
  endpoint was present.
- HTTPS/egress/payload: fresh `curl --socks5-hostname` requests; trace returned
  `ip=45.136.116.241 loc=LT colo=VNO` versus direct WAN `178.66.70.101 RU`;
  Xray access log named `srv-srv-9d03e7828e6d`; static `/robots.txt` payload
  matched direct baseline SHA-256 before and after; large homepage transfer
  used for UDP polling.
- Failure/recovery and restoration: missing destination failed with curl exit
  35 on the Hysteria2 outbound and no `direct` access line; Xray stayed alive;
  recovery request worked; WAN/DNS worked; harness gracefully stopped; all
  `/etc/vpnmanager` and `/etc/config` hashes restored; no leftover process,
  port or `/tmp/vpm150`; no reboot.
- Documentation consistency: Task 150 report, T-06/C-16, Roadmap, overview and
  traceability updates.

The audit reviewed the recorded outputs, sanitized config/log excerpts and
repository diff. It did not repeat router operations.

## 2. Findings

No Critical, Major or Minor product defect was found.

### A-150-O1 — Informational, accepted: test-only loopback inbound

The production compiler emits `inbounds: []` by design. The test copy added one
loopback SOCKS inbound and changed the balancer fallback to `blackhole` (Task
119/148 method). This verifies the real Hysteria2 transport/outbound and
ProcessManager harness; future Phase 6 system-wide interception is outside
scope. Disposition: accepted.

### A-150-O2 — Minor observation, accepted: transport outage not forced

The failed matched request (`task150-missing.cloudflare.com`) failed on the
Hysteria2 outbound without DIRECT escape, and the test config had
`fallbackTag: "blackhole"`. A full Hysteria2 transport outage was not induced
because doing so would require stopping the remote server, changing
server/credentials or altering network configuration, all prohibited by the
task. Disposition: accepted limitation; no product defect.

### A-150-O3 — Minor observation, accepted: dynamic homepage checksum

The large `https://www.cloudflare.com/` transfer completed HTTP 200 through the
tunnel (1,374,166 bytes) and was used for UDP/conntrack evidence. Its dynamic
edge-dependent body differed by 3 bytes from the direct baseline (1,374,163
bytes), so it was not used for exact checksum equality; the static
`https://www.cloudflare.com/robots.txt` payload matched the direct baseline
SHA-256 exactly before, during and after. Disposition: accepted; checksum proof
uses the stable payload as required.

### A-150-O4 — Informational, accepted: runtime logs changed

Access log grew from 10 lines / 1,194 bytes to 16 lines / 1,941 bytes with six
sanitized Task 150 decisions; error log grew from 6 lines / 384 bytes to 8
lines / 512 bytes with two start warnings. Persistent files were restored
byte-for-byte and no secrets appear in logs. Disposition: retained as evidence;
no action.

## 3. Verification of acceptance criteria

| Criterion | Audit conclusion |
|---|---|
| Imported Hysteria2 configuration passes pinned Xray validation | **PASS** — generated config contains only `srv-srv-9d03e7828e6d` Hysteria2 outbound; `xray run -test` reported `Configuration OK`. |
| Actual HTTPS traffic traverses Hysteria2/QUIC outbound | **PASS** — fresh HTTPS requests returned VPN egress `45.136.116.241` (`LT`) and Xray access log named `srv-srv-9d03e7828e6d`. |
| UDP transport supported by runtime evidence | **PASS** — Xray-owned UDP socket plus conntrack flow `178.66.70.101:54891 -> 45.136.116.241:443` with increasing UDP packet/byte counters; no Xray TCP connection to endpoint. |
| VPN egress, Xray decision and payload integrity agree | **PASS** — trace egress `45.136.116.241` vs direct `178.66.70.101`; access log matches; stable `robots.txt` SHA-256 identical before/after and through tunnel. |
| No DIRECT fallback for failed VPN traffic | **PASS** — test copy has `blackhole` fallback; failed matched request took `srv-srv-9d03e7828e6d` and failed without a `direct` access line; transport-outage limitation recorded in A-150-O2. |
| Failure/recovery stable | **PASS** — Xray PID 10285 alive and harness state running after failure; recovery request and direct WAN/DNS succeeded. |
| Router and persistent product state restored | **PASS** — all five `/etc/vpnmanager` hashes match baseline, `assignments.json` absent, `/etc/config` hashes unchanged, Xray/harness stopped, `vpnmand` PID 8766 unchanged, no temporary files/listeners, no reboot. |
| No open Critical or Major audit defects | **PASS** — none found; Minor observations documented with disposition. |
| Evidence sufficient for T-06 | **PASS** — configuration, UDP runtime, HTTPS egress, checksum, failure/recovery and restoration are all evidenced. |

## 4. Audit decision

**ACCEPT Task 150; T-06 PASS.** No code fix is required. The imported
Hysteria2 server works through the pinned Xray binary and ProcessManager
harness, with actual UDP/QUIC transport and HTTPS traffic verified and baseline
restored. Phase 4 remains not accepted for release; `main` remains unchanged
pending the owner's acceptance.
