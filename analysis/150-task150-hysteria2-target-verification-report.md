# Task No. 150 — Real Hysteria2 QUIC Tunnel Verification on AX3000T Report

**Date:** 17.12.2026. **Branch:** `work`. **Base HEAD:**
`f8918d8ad2166e1df34fac9b8a8db2d3486f95f7` (verified parent of Task 150 commit `eb6deddb83f4b1c42be80f503330b1cc784b2781`). **Main:**
unchanged (`4652df690ad83a3323c0f4e9ad917ddf88a85d6f`). No code changes were
made in Task 150. Only repository documentation is changed.

## 1. Summary

Task 150 closed target scenario **T-06** by proving a real Hysteria2/QUIC HTTPS
tunnel on the AX3000T through the imported server `srv_9d03e7828e6d`
(subscription `sub_6ab25742`) with the installed pinned Xray 26.11.9 and the
existing `vpmtestctl serve` / `ProcessManager` harness.

The product-generated config contained only the imported Hysteria2 outbound,
with `protocol: hysteria`, settings version 2, `network: hysteria`, TLS with SNI
`vidomina.pasmaksot.lt` and ALPN `h3`, a non-empty imported authentication
value, and no TCP transport or alternate server. It passed pinned
`xray run -test`. The test copy added one loopback SOCKS inbound
(`127.0.0.1:10810`) and changed the balancer fallback to `blackhole`.

Real HTTPS traffic through SOCKS returned external egress `45.136.116.241`
(`LT`, `VNO`) while direct WAN egress was `178.66.70.101` (`RU`), and the Xray
access log named `srv-srv-9d03e7828e6d` for every matched request. During the
transfer, the Xray child owned a UDP socket on port `54891`, and conntrack
showed real UDP packets between `178.66.70.101:54891` and
`45.136.116.241:443` with growing packet/byte counters. A static HTTPS payload
(`/robots.txt`, 1,099 bytes) matched the direct baseline SHA-256 exactly.
A failed matched destination stayed on the Hysteria2 outbound and did not
escape DIRECT; Xray stayed alive and the next request recovered. All persistent
files, processes and router configuration returned to the recorded baseline.

**Decision: PASS for T-06 / Task 150.** No Critical, Major or Minor product
defect was found. Phase 4 remains not accepted; `main` is unchanged.

## 2. Preconditions and sources

- Mandatory project skill `.freebuff/skills/openwrt-development-workflow/SKILL.md`,
  `AGENTS.md`, `analysis/00-README.md`, the Phase 4 Roadmap section,
  `analysis/141`, `analysis/134`, `analysis/119` and the Xray compiler/config
  contract were read before router operations.
- Repository preflight: branch `work`, HEAD and `origin/work` `f8918d8`, `main`
  and `origin/main` `4652df6`. Only the protected untracked files
  `.wsl_tmp_config` and `task77-documentation-corrections.patch` were present.
- Installed Test Build manifest: `build_id=20261217T042831Z-19da809`,
  `build_sha256=91869242c67cd8619c88bf022c9a7905466f4f8d9ecd5f1357d2d550ccdabb6b`,
  status `installed`. No reinstall or rebuild was done.
- Pinned binary on the router: `Xray 26.11.9 (Xray, Penetrates Everything.)
  Custom (go1.27.4 linux/arm64)` at `/usr/bin/xray`.
- Router baseline at 08:30 MSK (UTC+3): uptime 5 days 2 h 49 min;
  `vpnmand` PID 8766; Xray stopped; settings intent `disabled`, strategy
  `leastPing`, selection `auto`, `direct_on_failure=true`, UDP allowlist empty,
  autoupdate every 6 h; no VPN interception listeners; only `table inet fw4`
  and the standard `ip rule` entries; `/etc/crontabs/root` unchanged. Memory
  used 79,912 kB of 239,024 kB; load 0.00. WAN direct egress `178.66.70.101`.
- Baseline `/etc/vpnmanager` hashes (all matched after testing):

| File | SHA-256 |
|---|---|
| `subscriptions.json` | `442840767dd49b8b22cd5215923f298948d0b77a1cad8b62b59a9263f937cbd5` |
| `settings.json` | `6abd5d247144cba8f404ec4e14c9a82d523326948b8a016535f896e217780e6f` |
| `profiles.json` | `89139879c5e75d3662b6daf8b0e345db5856e0a4ac998d59aa39b8efa47bdb60` |
| `servers.json` | `9ca89fb61acd56e35daeeef069c9f14c856b039bf1d6a7225eeaa42fb6382a0a` |
| `xray/config.json` | `c4592689ffa908c06f6d1126210d4fc43208a926435246e2a702e548d46af1b8` |

`assignments.json` was absent at baseline and is absent again. `/etc/config`
hashes were unchanged: `network bbe52b60...`, `firewall 552ad5f7...`,
`wireless 74437a31...`, `dhcp 024d98b7...`, `uhttpd 139afe79...`.

## 3. Imported server confirmation through the product API

`vpnmanager.subscriptions.list` returned only `sub_6ab25742` (name `1`, state
`ok`, 3 servers, updated `2026-12-17T04:45:24Z`). `vpnmanager.servers.get` for
`srv_9d03e7828e6d` returned the sanitized fields:

```json
{
  "id": "srv_9d03e7828e6d",
  "name": "🇱🇹 hysteria2",
  "subscription_id": "sub_6ab25742",
  "protocol": "hysteria",
  "transport": "hysteria",
  "security": "tls",
  "host": "vidomina.pasmaksot.lt",
  "port": 443,
  "sni": "vidomina.pasmaksot.lt",
  "alpn": "h3",
  "enabled": true,
  "restricted": false,
  "has_credentials": true,
  "first_seen": 1797482719251,
  "last_seen": 1797482719251
}
```

Router DNS resolved `vidomina.pasmaksot.lt` to `45.136.116.241`; an HTTPS root
request to the host returned HTTP 200 from `45.136.116.241`. No credential or
server parameter was invented, read into reports or manually changed.

## 4. Configuration generation and validation

A temporary product-API profile `Task150 test hysteria2 cloudflare.com`
(`prf_569e70b1f0f0ac12`) was saved with `domain_strategy: IPIfNonMatch`,
`global_proxy: false`, `route_order: ["direct", "proxy"]`, empty direct rules
and one proxy rule `suffix:cloudflare.com`. Only `srv_9d03e7828e6d` was
assigned to it. `vpnmanager.enable` with `server_id=srv_9d03e7828e6d` and that
profile produced `/etc/vpnmanager/xray/config.json`; the product operation
completed, the file was copied to `/tmp/vpm150/generated.json`, and
`vpnmanager.disable` completed. The persistent files were then restored
byte-for-byte before any traffic test.

Sanitized structure of the generated configuration:

```json
{
  "inbounds": [],
  "outbounds": [
    {
      "tag": "srv-srv-9d03e7828e6d",
      "protocol": "hysteria",
      "settings": {"version": 2, "address": "vidomina.pasmaksot.lt", "port": 443},
      "streamSettings": {
        "network": "hysteria",
        "security": "tls",
        "tlsSettings": {
          "serverName": "vidomina.pasmaksot.lt",
          "alpn": ["h3"],
          "fingerprint": "",
          "hasPin": false,
          "hasEch": false
        },
        "hysteriaSettings": {"version": 2, "hasAuth": true}
      }
    },
    {"tag": "direct", "protocol": "freedom"},
    {"tag": "blackhole", "protocol": "blackhole"}
  ],
  "routing": {
    "domainStrategy": "IPIfNonMatch",
    "balancers": [{
      "tag": "vpn",
      "selector": ["srv-srv-9d03e7828e6d"],
      "strategy": {"type": "leastPing"},
      "fallbackTag": "direct"
    }],
    "rules": [
      {"domain": ["domain:cloudflare.com"], "balancerTag": "vpn"},
      {"network": "tcp,udp", "outboundTag": "direct"}
    ]
  }
}
```

This confirms only the imported Hysteria2 server outbound is present, with
`protocol: hysteria`, settings version 2, `network: hysteria`, TLS and a
non-empty auth value; no TCP transport and no alternate server outbound exist.
`hasAuth` is shown instead of the secret value.

**Test copy changes (only two):**

1. Add one `test-socks` SOCKS inbound, `listen: 127.0.0.1`, port `10810`,
   `udp: false`; no LAN/WAN listener.
2. Change the balancer `fallbackTag` from `direct` to `blackhole` so a failed
   balancer cannot silently send matched traffic DIRECT.

The test copy was `/tmp/vpm150/test-hysteria.json`, mode `0600`, SHA-256
`a3d4e84fdb2263dffba6fdb59de63db789a682ec2a4c779ecec28be8cc468391`.
Pinned validation:

```text
/usr/bin/xray run -test -config /tmp/vpm150/test-hysteria.json
Configuration OK.
```

Exit code 0; Xray banner and normal config-read log only. The final DIRECT
catch-all remains for unmatched traffic because `global_proxy: false`.

## 5. Process and listener ownership

The harness was started with the existing Task 119/148 procedure:

```text
/usr/libexec/vpnmanager/vpmtestctl serve \
  --binary /usr/bin/xray \
  --config /tmp/vpm150/test-hysteria.json \
  --runtime-dir /tmp/vpm150/runtime \
  --lock /tmp/vpm150/xray.lock \
  --pid /tmp/vpm150/xray.pid \
  --state /tmp/vpm150/state.json
```

Observed ownership:

- Harness `vpmtestctl` PID `10277`; Xray child PID `10285`; parent of Xray
  (`/proc/10285/status` `PPid`) = `10277`.
- `/proc/10285/cmdline`: `/usr/bin/xray run -config /tmp/vpm150/runtime/.xray-195124301.json`.
- `/proc/10285/fd` included `/tmp/vpm150/xray.lock` (ProcessManager singleton).
- `netstat -lntp`: `127.0.0.1:10810` and `127.0.0.1:18085` both owned by
  `10285/xray`; no wildcard, LAN or WAN listener.
- Only one `xray` and one `vpmtestctl` process existed. `vpnmand` PID `8766`
  continued running and owned no Xray child.

The harness state was `{"running":true,"pid":10285,"started_at":"2026-12-17T05:36:37Z","state":"DISABLED_BY_USER"}` during tests.

## 6. Real UDP/QUIC and HTTPS traffic evidence

### 6.1 Actual UDP transport evidence

During an HTTPS transfer through the SOCKS proxy, polling `/proc/<xray>/fd`,
`/proc/net/udp6`, `netstat -unap` and `/proc/net/nf_conntrack` captured:

- `netstat -unap`: UDP socket local port `54891` owned by `10285/xray`.
- `/proc/10285/fd` socket inode `3584117` matched `/proc/net/udp6` entry with
  local port `D66B` (`54891`) and inode `3584117`.
- `netstat -tnap` showed no TCP connection from Xray to `45.136.116.241:443`
  (only loopback listeners), so the server connection was not TCP.

Sanitized conntrack excerpts (same UDP flow, counters increased during the
transfer):

```text
ipv4 2 udp 17 59 src=178.66.70.101 dst=45.136.116.241 sport=54891 dport=443 packets=2 bytes=2556 [UNREPLIED] src=45.136.116.241 dst=178.66.70.101 sport=443 dport=54891 packets=0 bytes=0 mark=0 zone=0 use=2
ipv4 2 udp 17 179 src=178.66.70.101 dst=45.136.116.241 sport=54891 dport=443 packets=290 bytes=29000 src=45.136.116.241 dst=178.66.70.101 sport=443 dport=54891 packets=446 bytes=1080742 [ASSURED] mark=0 zone=0 use=2
```

This is runtime evidence that actual UDP packets went from the router WAN
(`178.66.70.101:54891`) to the selected server endpoint
(`45.136.116.241:443`), not merely a server label or inferred configuration
field. No packet-capture package was installed.

### 6.2 Fresh HTTPS requests and egress

All client requests ran on the router with `curl --socks5-hostname`, so the
destination name was sent to the proxy (proxy-side DNS); each request used a
fresh curl process and `Connection: close`. Router DNS records were also
collected for the test names.

| Case | Time (UTC) | Host / URL | DNS A records | Result | Egress trace | Xray access decision |
|---|---|---|---|---|---|---|
| `hysteria-trace-1` | 05:37:29 | `https://www.cloudflare.com/cdn-cgi/trace` | `104.16.124.96`, `104.16.123.96` | curl 0 | `h=www.cloudflare.com ip=45.136.116.241 loc=LT colo=VNO http=http/2` | `[test-socks -> srv-srv-9d03e7828e6d]` |
| `unmatched-control` | 05:43:53 | `https://notcloudflare.com/cdn-cgi/trace` | `172.67.211.12`, `104.21.53.90` | curl 0 | `h=notcloudflare.com ip=178.66.70.101 loc=RU colo=ARN` | `[test-socks -> direct]` |
| `recovery` | 05:43:56 | `https://www.cloudflare.com/cdn-cgi/trace` | `104.16.124.96`, `104.16.123.96` | curl 0 | `h=www.cloudflare.com ip=45.136.116.241 loc=LT colo=VNO http=http/2` | `[test-socks -> srv-srv-9d03e7828e6d]` |

VPN egress `45.136.116.241` (`LT`, `VNO`) differs from the router's direct WAN
egress `178.66.70.101` (`RU`, `ARN`). The Xray access log identified the
Hysteria2 outbound `srv-srv-9d03e7828e6d` for every matched request.

### 6.3 Payload integrity

Primary stable payload: `https://www.cloudflare.com/robots.txt` (HTTP 200,
1,099 bytes). Direct baseline was downloaded before and after the tunnel
request; the tunnel request used the loopback SOCKS endpoint.

| Transfer | Time (UTC) | HTTP | Size | Time | SHA-256 |
|---|---|---|---|---|---|
| Direct baseline before | 05:41:58 | 200 | 1,099 B | 0.155 s | `c6e360cc6e931ea35c33ae917ff9e2194eb55f79f68e949ec54bcd4533324d98` |
| Via Hysteria2 SOCKS | 05:41:58 | 200 | 1,099 B | 0.400 s | `c6e360cc6e931ea35c33ae917ff9e2194eb55f79f68e949ec54bcd4533324d98` |
| Direct baseline after | 05:41:58 | 200 | 1,099 B | 0.153 s | `c6e360cc6e931ea35c33ae917ff9e2194eb55f79f68e949ec54bcd4533324d98` |

`cmp` reported `PAYLOAD_IDENTICAL`; the access log recorded
`accepted tcp:www.cloudflare.com:443 [test-socks -> srv-srv-9d03e7828e6d]`.
The direct baseline was byte-stable before and after.

An additional large HTTPS transfer of `https://www.cloudflare.com/` through
SOCKS completed with HTTP 200, 1,374,166 bytes in 13.44 s and was used to poll
the UDP/conntrack evidence above. The direct baseline for that dynamic home
page was 1,374,163 bytes (SHA-256
`f4ba6067f842a74abf7fca24889937fbf11a5050ac919b10c677bf0f0f465a60`); the
tunnel copy SHA-256 was
`805e0712a8e616ee0d7604ec88f508cdc8b8febc4ea2a22939711aec10db481d`
(3-byte size difference). That page is dynamic/edge-dependent and was not
used for the exact checksum criterion; the byte-stable `robots.txt` above
provided the integrity comparison.

## 7. No silent fallback, failure and recovery

- The test copy has `fallbackTag: "blackhole"`; no DIRECT fallback is
  configured for a failed balancer.
- A matched missing destination `https://task150-missing.cloudflare.com/cdn-cgi/trace`
  returned no DNS answer and curl exit 35
  (`ssl_handshake returned ... SSL - The connection indicated an EOF`). The Xray
  access log recorded
  `accepted tcp:task150-missing.cloudflare.com:443 [test-socks -> srv-srv-9d03e7828e6d]`.
  No `direct` line was recorded for that request; traffic did not escape
  DIRECT. Xray PID `10285` stayed alive and harness state stayed
  `running:true`.
- The next fresh request (`www.cloudflare.com`) recovered through the same
  Hysteria2 tunnel with egress `45.136.116.241` (`LT`).
- Router WAN and DNS remained healthy after the failure: direct
  `cloudflare.com/cdn-cgi/trace` returned `ip=178.66.70.101`, `loc=RU`, and
  `nslookup cloudflare.com 192.168.1.1` returned A records.
- **Limitation:** a full Hysteria2 transport outage was not induced because
  that would require stopping the remote server, changing credentials/server
  parameters or altering WAN/network configuration, which the task prohibits.
  The failed matched request proved failure without DIRECT escape; the
  `blackhole` fallback was verified in the validated test configuration.

## 8. Sanitized Xray diagnostics and log changes

Task 150 appended 6 access-log lines (access log now 16 lines, 1,941 bytes;
baseline from Task 148 was 10 lines, 1,194 bytes):

```text
2026/12/17 05:37:29.035161 from tcp:127.0.0.1:39338 accepted tcp:www.cloudflare.com:443 [test-socks -> srv-srv-9d03e7828e6d]
2026/12/17 05:40:44.528994 from tcp:127.0.0.1:44138 accepted tcp:www.cloudflare.com:443 [test-socks -> srv-srv-9d03e7828e6d]
2026/12/17 05:41:58.968013 from tcp:127.0.0.1:38964 accepted tcp:www.cloudflare.com:443 [test-socks -> srv-srv-9d03e7828e6d]
2026/12/17 05:43:53.997542 from tcp:127.0.0.1:53982 accepted tcp:notcloudflare.com:443 [test-socks -> direct]
2026/12/17 05:43:54.169319 from tcp:127.0.0.1:53984 accepted tcp:task150-missing.cloudflare.com:443 [test-socks -> srv-srv-9d03e7828e6d]
2026/12/17 05:43:56.443962 from tcp:127.0.0.1:53990 accepted tcp:www.cloudflare.com:443 [test-socks -> srv-srv-9d03e7828e6d]
```

Error log grew from 6 lines (384 bytes) to 8 lines (512 bytes) with only two
Xray start warnings (`05:35:12` for the product enable path and `05:36:37` for
the harness). No credentials, UUIDs, tokens, auth values or private
configuration appear in the diagnostics. Harness state ended
`{"running":false,"state":"STOPPED"}` after graceful `SIGTERM` to `vpmtestctl`.

## 9. Restoration and post-test state

After testing, the harness was stopped gracefully, `/tmp/vpm150` was removed,
the temporary ubus session was destroyed, and no `xray` or `vpmtestctl`
process or temporary listener remained. Final state at 08:45 MSK:

- All five `/etc/vpnmanager` file hashes match the baseline table in §2
  byte-for-byte; `assignments.json` is absent again; temporary profile
  `prf_569e70b1f0f0ac12` is removed from `profiles.json` (only
  `prf_restricted` and `prf_default` remain, no assignments).
- `/etc/config/network`, `firewall`, `wireless`, `dhcp` and `uhttpd` hashes are
  identical to preflight. `nft list tables` shows only `table inet fw4`; `ip
  rule` shows only the standard `local`, `main`, `default` entries;
  `/etc/crontabs/root` is unchanged.
- `vpnmand` is running with the same PID `8766`; Xray and `vpmtestctl` are
  stopped; ports `10810`/`18085` are closed; `vpnmanager.status` reports
  `DISABLED_BY_USER`, intent `disabled`, `process.running=false`.
- Ordinary WAN and DNS work: direct `cloudflare.com/cdn-cgi/trace` returned
  `ip=178.66.70.101`, `loc=RU`; DNS resolved `cloudflare.com`. Memory was
  82,176 kB used of 239,024 kB; load 0.03; uptime continued without reboot
  (5 days 3 h 04 min).
- Runtime Xray logs were left as evidence (§8); all temporary files were
  removed and `/tmp/vpmtools` was preserved.

## 10. Findings, limitations and acceptance recommendation

No Critical, Major or Minor product defect was found.

Accepted limitations/observations:

1. **Test-only loopback inbound and harness (accepted scope boundary).** As in
   Tasks 119 and 148, the production compiler emits `inbounds: []`; the test
   copy added one loopback SOCKS inbound and changed the balancer fallback to
   `blackhole`. This verifies the real Hysteria2/QUIC outbound and traffic path
   under the existing ProcessManager harness; it does not test future Phase 6
   system-wide interception.
2. **No forced transport outage (accepted limitation).** The failed matched
   request proved failure without DIRECT escape, but a complete Hysteria2
   transport outage was not induced because stopping the server, changing
   credentials/parameters or altering network configuration is prohibited.
3. **Dynamic homepage checksum differs by 3 bytes (accepted observation).** The
   large `https://www.cloudflare.com/` transfer was used for UDP/conntrack
   polling; its dynamic/edge-dependent body is not suitable for exact checksum
   equality. The static `robots.txt` payload matched the direct baseline
   exactly.
4. **Runtime logs appended (accepted).** Only sanitized access lines and start
   warnings were added; persistent files were restored byte-for-byte.

**Recommendation:** **ACCEPT Task 150; T-06 PASS.** The imported Hysteria2
configuration passes pinned Xray validation, real HTTPS traffic traverses the
Hysteria2/QUIC outbound, actual UDP transport is supported by conntrack and
process-socket evidence, VPN egress, Xray outbound decision and payload
integrity agree, failed matched traffic does not escape DIRECT, failure/recovery
is stable, and the router/persistent state is restored. Phase 4 remains not
accepted; no merge to `main`.

## 11. Traceability

- `analysis/141-phase4-target-evidence-matrix.md` T-06: **PASS** (Task 150);
  C-16 updated to reflect Hysteria2 target verification and the remaining
  separate scope.
- `ROADMAP.md` and `analysis/00-README.md`: Task 150 status added.
- `analysis/17-requirements-matrix.md` and `analysis/134-four-protocol-and-xray-json-import-report.md`:
  target Hysteria2 follow-up recorded; historical evidence kept.
- Independent audit: `analysis/151-task150-independent-audit-report.md`.
