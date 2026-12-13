# Task 119 — Real VPN tunnel validation with a temporary loopback SOCKS inbound

**Date:** 2026-12-13
**Branch:** `work` (not merged)
**Base:** `e79f96da4e63c70af16bbcdbdb29e3587625f1fd` (Task 121)
**Installed Test Build:** `20261213T055101Z-4f97c67`
**Source commit:** `4f97c676b4cb680b204b534ea6da8334b1f998e0`
**Router:** Xiaomi AX3000T, OpenWrt 25.12.6 `r33311-981c978eff`,
`mediatek/filogic`, `aarch64_cortex-a53`
**Xray:** 26.11.9, `go1.27.4 linux/arm64`, SHA-256
`1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`

**Decision: PASS.** All nine acceptance criteria are demonstrated on the target
router within the stated limitations.

## 1. Objective and scope

Validate a real end-to-end VPN tunnel from the AX3000T through the server that
the user imported from the working subscription and assigned to the `Default`
profile. The production compiler emits no inbound, so the test used one
temporary SOCKS inbound bound only to `127.0.0.1` in a test-specific copy of the
applied configuration. Xray was started and stopped only through the existing
`xray.ProcessManager`; the production compiler, production configuration path and
user data were not changed.

Authorized and used: read-only inspection, a dedicated `/tmp/vpm119` directory,
test-only configuration files, the loopback SOCKS inbound, managed Xray
start/stop, real traffic, cleanup and read-only final verification.

Not used: a second Xray owner, direct shell launch, TUN/TProxy, nftables,
iptables, firewall, routing-table, fwmark, WAN/LAN/DNS changes, package changes,
provider changes, autostart changes, or edits to the subscription, servers,
profiles, assignments or saved selection.

## 2. Preconditions and current data

`vpnmand` was already running before the task (PID 19496, procd `instance1`), and
Xray was stopped. Autostart was disabled. The installed manifest named
`20261213T055101Z-4f97c67`, status `installed`, 12 files. Thirteen
`vpnmanager.*` ubus objects were registered.

The current state was read through the product API with the existing
authenticated LuCI session; no identifier was taken from an earlier report.

| Item | Value |
|---|---|
| Subscription | `sub_28d7c93b`, name `1`, state `ok`, 2 servers, updated `2026-12-13T06:08:35Z` |
| Server 1 | `srv_7cf13277625f`, `vless`, `tcp`, `reality`, enabled, order 1 |
| Server 2 | `srv_eab960fb9f88`, `vless`, `ws`, `tls`, enabled, order 2 |
| Profile | `prf_default`, name `Default`, builtin, `global_proxy=true` |
| Assignments | both servers → `prf_default` |
| Saved selection | `random`, `auto`, no manual override |
| Intent | `disabled`; application state `not_applied` |

Both servers came from the same subscription and both were assigned to
`Default`. The product has no single "selected server" in `auto` mode, so **both**
were tested with the same method. No assignment or selection was changed.

## 3. Obtaining the applied configuration

No applied configuration existed at the start (`/etc/vpnmanager/xray/config.json`
was absent). The only supported product path that produces the real applied
bytes is the engine's `Enable`, which compiles, validates with the pinned Xray,
starts the owned process and then publishes the same bytes.

The test therefore used the existing API once per server:

```text
vpnmanager.enable  server_id=<server> profile_id=prf_default
```

`op-1` and `op-3` completed; Xray ran as PID 19694 and PID 19955 under
`vpnmand`. `vpnmanager.disable` (`op-2`, `op-4`) stopped each process. The
persistent generated configuration remained available for the test copy, and the
final state was restored.

This transient enable/disable cycle is product behaviour, not a workaround: it
used the same `ProcessManager`, the same compiler and the same validation path as
normal operation. It changed saved `intent` only for the duration; the final
`settings.json` hash equals the pre-task hash.

| Applied configuration | SHA-256 | Balancer selector |
|---|---|---|
| Server 1 | `e77270a2f7723896be4cd5a10a0a6ce976cfeae224a07aae2362f224f75b3e64` | `srv-srv-7cf13277625f` |
| Server 2 | `d603a35048581a63f5129de489bff9552c92e2eaa780d8b360da4053a4b4a950` | `srv-srv-eab960fb9f88` |

Both documents had `"inbounds": []`. Their routing rule sent all TCP/UDP to the
`vpn` balancer. The production balancer used `fallbackTag: "direct"`.

## 4. Test configuration

Each test copy was derived from the applied document and changed in three ways
only:

1. Added one `socks` inbound tagged `test-socks`, `listen: 127.0.0.1`,
   `udp: false`; server 1 used port 10808, server 2 used port 10809. Both ports
   were free and are not product ports.
2. Changed the balancer `fallbackTag` from `direct` to `blackhole`, so an
   unhealthy balancer cannot silently send test traffic DIRECT.
3. No change to outbounds, `streamSettings`, REALITY/TLS parameters, routing
   rule, observatory or API. The product API listener remained
   `127.0.0.1:18085`.

Validation used the installed, version-pinned binary:

```text
/usr/bin/xray run -test -config /tmp/vpm119/test-config.json
/usr/bin/xray run -test -config /tmp/vpm119/test-config2.json
```

Both returned `Configuration OK.` with exit code 0. The only output was the
version banner and two upstream deprecation warnings for the WebSocket transport
and its `host` header; no error.

| Test configuration | SHA-256 | SOCKS endpoint |
|---|---|---|
| Server 1 | `0476199fdb56557dbbbb9365305df83486625ebca988e31cc8cb1b89288888fe` | `127.0.0.1:10808` |
| Server 2 | `013e1b76c5741056844ef0c76263edadc18094dbefc2c7b48c3bfda434fe5e76` | `127.0.0.1:10809` |

The test files lived under `/tmp/vpm119`, mode 0600, and were removed.

## 5. Process lifecycle

The test configuration was started through the existing E-05 harness
`/usr/libexec/vpnmanager/vpmtestctl serve`. The harness constructs the real
`xray.ProcessManager` from this repository, uses its lock, launcher, startup
window and stop path, and does not launch Xray itself. This is the existing
supported test path; no new process-management mechanism was added.

The first attempt failed before Xray started because the runtime directory did
not exist:

```text
VM_ERR_STORAGE: open /tmp/vpm119/runtime/.xray-...json: no such file or directory
```

The directory was created with mode 0700 and the same command was retried once.
This is a harness usage requirement, not a product defect.

| Run | Harness PID | Xray PID | Parent of Xray | SOCKS listener |
|---|---|---|---|---|
| Server 1 | 19857 | 19865 | 19857 | `127.0.0.1:10808`, owner 19865/xray |
| Server 2 | 20003 | 20010 | 20003 | `127.0.0.1:10809`, owner 20010/xray |

Evidence for both runs:

- `/proc/<pid>/cmdline` was `/usr/bin/xray run -config
  /tmp/vpm119/runtime/.xray-<random>.json`.
- `/proc/<pid>/status` `PPid` equalled the harness PID.
- `/proc/<pid>/fd/3` pointed to `/tmp/vpm119/xray.lock`; the manager held its
  singleton lock for the whole child lifetime.
- `netstat -lntp` showed the SOCKS port and the product API port
  `127.0.0.1:18085`, both owned by the same Xray PID. No wildcard, LAN, WAN or
  IPv6 listener existed.
- Only one Xray process existed at a time. `vpnmand` stayed running but owned no
  Xray child during the test.

The harness state file recorded `RUNNING` with the PID, then `STOPPED` after
`SIGTERM`. Stop was performed by signalling the harness, which called
`ProcessManager.Stop`; Xray was never signalled directly.

## 6. Real tunnel tests

All requests ran on the router with `curl --socks5-hostname`, so the destination
name was sent to the proxy and resolved on the VPN side, not by local dnsmasq.
`curl 8.23.0` used mbedTLS. Every request had a bounded timeout (30 s for HTTPS,
180 s for the payload); no retry loop was used.

### 6.1 HTTPS endpoints

Server 1 (`srv_7cf13277625f`):

| Endpoint | UTC time | curl exit | HTTP | Time | Size |
|---|---|---|---|---|---|
| `https://api.ipify.org` | 06:23:58Z | 0 | 200 | 0.511 s | 12 B |
| `https://www.cloudflare.com/cdn-cgi/trace` | 06:23:58Z | 0 | 200 | 0.166 s | 208 B |
| `https://example.com/` | 06:23:58Z | 0 | 200 | 0.189 s | 577 B |

Server 2 (`srv_eab960fb9f88`):

| Endpoint | UTC time | curl exit | HTTP | Time | Size |
|---|---|---|---|---|---|
| `https://api.ipify.org` | 06:25:40Z | 0 | 200 | 0.402 s | 12 B |
| `https://www.cloudflare.com/cdn-cgi/trace` | 06:25:41Z | 0 | 200 | 0.230 s | 207 B |

No DNS, TCP, TLS, timeout, proxy or HTTP failure occurred. The `example.com`
response contained `<title>Example Domain`.

The first GitHub requests for the checksum and the payload, made without `-L`,
returned HTTP 302 with an empty body; that is a redirect, not a tunnel failure.
Both were retried once with `-L` and succeeded. No other retry was made.

### 6.2 Data transfer integrity

Payload: `jq-linux-arm64` from the `jq-1.7.1` GitHub release. The published
`sha256sum.txt` (2 129 B) was downloaded through the same proxy and gave the
expected digest.

| Server | UTC time | HTTP | Time | Size | Expected SHA-256 | Actual SHA-256 | Match |
|---|---|---|---|---|---|---|---|
| 1 | 06:24:25Z | 200 | 0.660 s | 1 709 616 B | `4dd2d8a0…b4a5` | `4dd2d8a0…b4a5` | yes |
| 2 | 06:25:41Z | 200 | 0.732 s | 1 709 616 B | `4dd2d8a0…b4a5` | `4dd2d8a0…b4a5` | yes |

Full digest: `4dd2d8a0661df0b22f1bb9a1f9830f06b6f3b8f7d91211a1ef5d7c4f06a8b4a5`.
The checksum file came from the same vendor release, not from the downloaded
binary; a random or cached local payload was not used.

### 6.3 VPN path confirmation

| Evidence | Server 1 | Server 2 |
|---|---|---|
| Egress IP (`api.ipify.org`) | `5.181.22.124` | `5.181.22.124` |
| Egress country (`cdn-cgi/trace`) | `FI` | `FI` |
| Router WAN IP before and after | `178.66.70.101` | same |
| Xray access-log route tag | `srv-srv-7cf13277625f` | `srv-srv-eab960fb9f88` |
| DIRECT route in access log | none | none |

The egress differs from the router WAN address and is in Finland, consistent
with the subscription's Finnish servers. Xray access log entries name the
destination domains, for example:

```text
accepted tcp:api.ipify.org:443 [test-socks -> srv-srv-7cf13277625f]
accepted tcp:www.cloudflare.com:443 [test-socks -> srv-srv-7cf13277625f]
accepted tcp:release-assets.githubusercontent.com:443 [test-socks -> srv-srv-eab960fb9f88]
```

Because the destination is a domain and the rule selects the VPN balancer, DNS
resolution happened on the proxy side. The test copy used `blackhole`, not
`direct`, as the balancer fallback, and no request produced a local WAN egress.

Server-side provider logs were not available: the provider panel was not
accessed and no server credentials exist for it. The access log, the two
independent egress observations, the TLS success and the integrity download are
the available path evidence. Both servers currently share one egress address;
this is consistent with one provider host and prevents distinguishing their
upstream beyond the Xray outbound tag.

## 7. Before and after state

| Item | Before | After |
|---|---|---|
| Test Build | `20261213T055101Z-4f97c67`, installed | unchanged |
| `vpnmand` | running, PID 19496 | running, PID 19496 |
| Xray | stopped | stopped |
| ubus objects | 13 | 13 |
| Autostart | disabled (`rc.d` exit 1) | disabled |
| Listeners | none | none |
| `/etc/vpnmanager/xray/config.json` | absent | absent |
| `/tmp/vpm119` | absent | absent |
| Generated test configs | absent | removed |
| WAN IP / default route | `178.66.70.101` via `95.55.24.1` | unchanged |

Persistent data hashes, identical before and after:

```text
8b238dd54fbd430a29451d1d8202399f2aabc9512bbf8f414ee880da2dd91332  settings.json
89139879c5e75d3662b6daf8b0e345db5856e0a4ac998d59aa39b8efa47bdb60  profiles.json
3b9157d3d48eb1b24e7ef616560145a97ca32c72b9012f6ffc647f98786a3632  servers.json
70def63de14ec9832481287e7b399d4490c64a55b3aac83550899535157c67ce  subscriptions.json
8a80c1f9b17baee5bf1a32e5981c6b4308a029e0a36439b58fe685965c8e6b1a  assignments.json
```

The installed `/etc/crontabs/root` contains the product-managed autoupdate line
with mtime 09:19, before the tunnel runs at 09:21 and 09:25; the tunnel test did
not rewrite it. The LuCI session used for API reads was left intact; the
anonymous session created during the first attempt was destroyed. The test
directory, both test configurations, both runtime copies, the state files, the
PID files and the lock file were removed. `/var/log/vpnmanager/xray` was left in
place; it is a product log path, not task-owned storage.

## 8. Failure handling

No required test failed, so the failure path was not exercised on the target.
The bounded policy was: one redirect retry for GitHub, no other retries, and a
stop-and-cleanup path on any non-2xx, timeout, TLS or integrity error. No
security verification setting was changed, and `fallbackTag` was narrowed to
`blackhole`, not widened to DIRECT.

## 9. Acceptance criteria

| # | Criterion | Result |
|---|---|---|
| 1 | Expected subscription, server and `Default` assignment used without modification | PASS — `sub_28d7c93b`, both assigned servers, `prf_default`; hashes unchanged |
| 2 | Test configuration passed the installed Xray `run -test` | PASS — both `Configuration OK.` |
| 3 | Xray started and stopped only through `ProcessManager` | PASS — product enable/disable and the E-05 harness built on the real manager |
| 4 | SOCKS listener loopback-only and owned by the managed PID | PASS — `127.0.0.1:10808/10809`, owner 19865/20010 |
| 5 | Two independent HTTPS requests through SOCKS with proxy-side DNS | PASS — ipify, Cloudflare trace, example.com on both servers |
| 6 | Real payload transferred; size and SHA-256 match | PASS — 1 709 616 B, digest match on both servers |
| 7 | Expected VPN egress/path; no DIRECT fallback | PASS — FI egress `5.181.22.124` ≠ WAN, access-log tags, blackhole fallback |
| 8 | Production configuration and user settings unchanged | PASS — hashes unchanged; generated config removed |
| 9 | Cleanup and final-state verification | PASS — no process, listener, file or data residue |

## 10. Limitations and accepted risks

- No provider-side logs; the provider panel was not accessed.
- Both servers share egress `5.181.22.124`; the outbound tag is the only
  per-server discriminator.
- The test used the existing E-05 harness because no product API accepts an
  arbitrary configuration. The harness uses the real `ProcessManager`; the
  production `ConfigPath` was not changed.
- A transient enable/disable cycle produced the applied configuration. It
  started and stopped the product Xray through the product path and restored
  `intent`; the final hashes prove no saved change.
- The product API listener `127.0.0.1:18085` was present in the applied
  configuration and stayed loopback-only.
- No UDP/QUIC, IPv6, TUN/TProxy, firewall, routing-table or DNS behaviour was
  tested. SOCKS used `udp:false`.
- The checksum file came from the same vendor release as the payload.
- One device, one network and one short time window; no long-run stability or
  throughput claim.
- The product-level test-only inbound seam requested in 116-M1 is still absent;
  this task used the existing harness and does not close that decision.

## 11. Git

- Base: `e79f96da4e63c70af16bbcdbdb29e3587625f1fd`.
- This task changes documentation only. No code, compiler, ACL, package or
  router payload changes.
- `main` and `origin/main` remain
  `4652df690ad83a3323c0f4e9ad917ddf88a85d6f`.
- No merge, reset, force-push or branch deletion.
  `task77-documentation-corrections.patch` is preserved.
