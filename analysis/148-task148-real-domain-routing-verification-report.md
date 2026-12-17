# Task No. 148 — Real Domain-Based Routing Verification on AX3000T Report

**Date:** 17.12.2026. **Branch:** `work`. **Base HEAD:**
`a864e7c3a8875d4fb8824319df4485bfa8442e2f` (same as `origin/work`). **Main:**
unchanged (`4652df690ad83a3323c0f4e9ad917ddf88a85d6f`). No code changes were
made in Task 148. Only repository documentation is changed.

## 1. Summary

Task 148 verified the approved M-10 domain routing semantics with real traffic
on the AX3000T. Two temporary profiles were saved through the product API:
one with a `domain` rule for `cloudflare.com`, one with a `suffix` rule for
`cloudflare.com`. Both had `global_proxy: false`, so unmatched destinations fell
to the explicit final DIRECT catch-all. The generated configuration was copied
to `/tmp/vpm148`, a test-only loopback SOCKS inbound was added, the balancer
`fallbackTag` was changed from `direct` to `blackhole`, and the copy was
validated with pinned `/usr/bin/xray run -test` and run under the existing
`ProcessManager` harness `/usr/libexec/vpnmanager/vpmtestctl serve` (Task 119
method).

All 8 positive/negative routing cases and the failed-destination recovery case
matched their expected routes. DIRECT egress was `178.66.70.101` (`RU`), VPN
egress through the selected new server was `45.136.116.241` (`LT`, `VNO`). The
Xray access log named `srv-srv-3f780010a56f` or `direct` for every request.
Persistent `/etc/vpnmanager` files and `/etc/config` hashes were restored and
match the pre-test baseline byte-for-byte. Xray and the test harness were
stopped, `vpnmand` remained running, and the router did not reboot.

**Decision: PASS for Task 148 target verification of approved M-10 semantics.**
No Critical, Major or Minor product defect was found. Phase 4 remains not
accepted, and `main` is unchanged.

## 2. Baseline, server identification and approved semantics

### 2.1 Repository and router baseline

- Repository branch `work`; HEAD and `origin/work` were `a864e7c`; `main` and
  `origin/main` were `4652df6`. Only the protected untracked files
  `.wsl_tmp_config` and `task77-documentation-corrections.patch` were present.
- Installed Test Build manifest: `build_id=20261217T042831Z-19da809`,
  `build_sha256=91869242c67cd8619c88bf022c9a7905466f4f8d9ecd5f1357d2d550ccdabb6b`,
  status `installed`, 15 files. No new build or APK operation was performed.
- Router baseline on 17.12.2026 at 07:51 MSK (UTC+3): uptime 439833.66 s;
  `vpnmand` PID 8766; Xray stopped; settings intent `disabled`, strategy
  `leastPing`, selection `auto`, `direct_on_failure=true`, UDP allowlist empty,
  autoupdate enabled every 6 h; no VPN interception listeners; only `table
  inet fw4` and the standard `ip rule` entries; `/etc/crontabs/root` unchanged.
- Router WAN/direct egress: `178.66.70.101` (`cloudflare.com/cdn-cgi/trace`
  returned `ip=178.66.70.101`, `loc=RU`). Router DNS resolved the selected test
  names.

Baseline persistent `/etc/vpnmanager` file hashes:

| File | SHA-256 |
|---|---|
| `subscriptions.json` | `442840767dd49b8b22cd5215923f298948d0b77a1cad8b62b59a9263f937cbd5` |
| `settings.json` | `6abd5d247144cba8f404ec4e14c9a82d523326948b8a016535f896e217780e6f` |
| `profiles.json` | `89139879c5e75d3662b6daf8b0e345db5856e0a4ac998d59aa39b8efa47bdb60` |
| `servers.json` | `9ca89fb61acd56e35daeeef069c9f14c856b039bf1d6a7225eeaa42fb6382a0a` |
| `xray/config.json` | `c4592689ffa908c06f6d1126210d4fc43208a926435246e2a702e548d46af1b8` |

`assignments.json` was absent at baseline. `/etc/config` hashes were unchanged
before and after testing: `network bbe52b60...`, `firewall 552ad5f7...`,
`wireless 74437a31...`, `dhcp 024d98b7...`, `uhttpd 139afe79...`.

### 2.2 Newly added server identification

The product log showed the owner imported a new subscription at
`2026-12-17T04:45:24Z`: subscription `sub_6ab25742`, `accepted=3`,
`rejected=0`. The three servers are all from that new subscription and have
`first_seen` `1797482719251`:

| Order | Server ID | Name | Protocol / transport / security | Host:port |
|---|---|---|---|---|
| 1 | `srv_3f780010a56f` | `🇱🇹 reality-client-h238hfveewc7mnyv` | `vless` / `tcp` / `reality` | `vvidomina.pasmaksot.lt:443` |
| 2 | `srv_3bbe03581b37` | `🇱🇹 xhttp` | `vless` / `xhttp` / `tls` | `vvidomina.pasmaksot.lt:443` |
| 3 | `srv_9d03e7828e6d` | `🇱🇹 hysteria2` | `hysteria` / `hysteria` / `tls` | `vidomina.pasmaksot.lt:443` |

The selected test server is the first server in the new subscription:
`srv_3f780010a56f` (order 1, VLESS + TCP + REALITY, host
`vvidomina.pasmaksot.lt:443`). No credentials or server parameters were
invented or modified. Router DNS resolved both host names to `45.136.116.241`.
HTTPS root requests to both host names returned HTTP 200, and the generated
VLESS REALITY tunnel carried actual HTTPS traffic through this server with VPN
egress `45.136.116.241`. The other two servers from the same subscription were
not used.

### 2.3 Approved semantics (not reopened)

- `domain` = exact domain match = Xray `full:`.
- `suffix` = domain and all subdomains = Xray `domain:`.
- Domain boundaries are mandatory; no `keyword` or `regexp` types.

### 2.4 Test plan, domains and impact

Controlled test endpoint: `https://<host>/cdn-cgi/trace`. The trace response
contains `h=<host>`, `ip=<observed client egress>`, `loc=<country>` and
`colo=<Cloudflare location>`. These fields let us confirm the destination and
the external egress independently for every request. All test names resolved
through the router's standard DNS (`nslookup <host> 192.168.1.1`):

- Apex: `cloudflare.com` (A `104.16.132.229`, `104.16.133.229`).
- Subdomain 1: `www.cloudflare.com` (A `104.16.123.96`, `104.16.124.96`).
- Subdomain 2: `blog.cloudflare.com` (A `8.6.112.0`, `8.47.69.0`).
- Boundary lookalike: `notcloudflare.com` (A `104.21.53.90`,
  `172.67.211.12`); this name is outside the `cloudflare.com` label boundary
  and returns the trace endpoint.
- Missing destination: `task148-missing.cloudflare.com` (no DNS answer;
  request expected to fail).

The two temporary profiles had `domain_strategy: IPIfNonMatch`,
`global_proxy: false`, `route_order: ["direct", "proxy"]`, empty direct list,
and one proxy rule:

- Exact profile `Task148 test exact cloudflare.com`:
  `{"type":"domain","value":"cloudflare.com"}`.
- Suffix profile `Task148 test suffix cloudflare.com`:
  `{"type":"suffix","value":"cloudflare.com"}`.

The generated config for each profile had only the selected server outbound
(`srv-srv-3f780010a56f`), `direct` and `blackhole`. The routing section was:

```json
{
  "domainStrategy": "IPIfNonMatch",
  "balancers": [{
    "tag": "vpn",
    "selector": ["srv-srv-3f780010a56f"],
    "strategy": {"type": "leastPing"},
    "fallbackTag": "direct"
  }],
  "rules": [
    {"domain": ["full:cloudflare.com"], "balancerTag": "vpn"},
    {"network": "tcp,udp", "outboundTag": "direct"}
  ]
}
```

The suffix config was identical except for `"domain": ["domain:cloudflare.com"]`.
The final DIRECT catch-all came from `global_proxy: false`. It was placed after
the proxy rule, so a negative case reaches DIRECT only when the proxy rule does
not match; no direct rule for the lookalike masked the boundary result.

**Test-only copy changes (same method as Task 119):**

1. Add one SOCKS inbound tagged `test-socks`, `listen: 127.0.0.1`, `udp: false`
   (port `10808` for exact, `10809` for suffix). No LAN/WAN listener.
2. Change the balancer `fallbackTag` from `direct` to `blackhole`, so an
   unavailable server cannot silently fall back to DIRECT for matched traffic.
3. All outbounds, credentials, log settings and routing rules stayed as the
   product generated them.

Both test copies passed `/usr/bin/xray run -test -config` (`Configuration OK`,
Xray 26.11.9). The test client ran on the router through
`curl --socks5-hostname 127.0.0.1:<port>`; no Windows/Happ client traffic was
used. Each request used a fresh curl process and `Connection: close`, removing
connection reuse. No firewall, DHCP, wireless, DNS, system or autostart
configuration was changed. No global proxy was enabled. The temporary profiles
and assignments were restored before the traffic runs; the harness ran from
`/tmp/vpm148` only. Impact was limited to one new server, temporary loopback
listeners, short HTTPS trace requests and runtime Xray logs.

## 3. Per-case results

Expected routes: VPN means `balancerTag: vpn` to `srv-srv-3f780010a56f`
(external egress `45.136.116.241`, `LT`); DIRECT means the final catch-all
`outboundTag: direct` (external egress `178.66.70.101`, `RU`).

### 3.1 Exact `domain` profile (`full:cloudflare.com`)

| Case | Host | DNS resolved (A) | Expected | Observed trace | Access-log decision | Result |
|---|---|---|---|---|---|---|
| `exact-apex` | `cloudflare.com` | `104.16.132.229`, `104.16.133.229` | VPN | `h=cloudflare.com ip=45.136.116.241 loc=LT colo=VNO http=http/2`, curl exit 0 | `[test-socks -> srv-srv-3f780010a56f]` | **PASS** |
| `exact-subdomain-www` | `www.cloudflare.com` | `104.16.123.96`, `104.16.124.96` | DIRECT | `h=www.cloudflare.com ip=178.66.70.101 loc=RU colo=ARN http=http/2`, curl exit 0 | `[test-socks -> direct]` | **PASS** |
| `exact-subdomain-blog` | `blog.cloudflare.com` | `8.6.112.0`, `8.47.69.0` | DIRECT | `h=blog.cloudflare.com ip=178.66.70.101 loc=RU colo=DME http=http/2`, curl exit 0 | `[test-socks -> direct]` | **PASS** |
| `exact-lookalike` | `notcloudflare.com` | `104.21.53.90`, `172.67.211.12` | DIRECT | `h=notcloudflare.com ip=178.66.70.101 loc=RU colo=ARN http=http/2`, curl exit 0 | `[test-socks -> direct]` | **PASS** |

The exact rule matched the apex only. Both tested subdomains and the lookalike
outside the label boundary took the explicit DIRECT catch-all.

### 3.2 Suffix profile (`domain:cloudflare.com`)

| Case | Host | DNS resolved (A) | Expected | Observed trace | Access-log decision | Result |
|---|---|---|---|---|---|---|
| `suffix-apex` | `cloudflare.com` | `104.16.132.229`, `104.16.133.229` | VPN | `h=cloudflare.com ip=45.136.116.241 loc=LT colo=VNO http=http/2`, curl exit 0 | `[test-socks -> srv-srv-3f780010a56f]` | **PASS** |
| `suffix-subdomain-www` | `www.cloudflare.com` | `104.16.124.96`, `104.16.123.96` | VPN | `h=www.cloudflare.com ip=45.136.116.241 loc=LT colo=VNO http=http/2`, curl exit 0 | `[test-socks -> srv-srv-3f780010a56f]` | **PASS** |
| `suffix-subdomain-blog` | `blog.cloudflare.com` | `8.6.112.0`, `8.47.69.0` | VPN | `h=blog.cloudflare.com ip=45.136.116.241 loc=LT colo=VNO http=http/2`, curl exit 0 | `[test-socks -> srv-srv-3f780010a56f]` | **PASS** |
| `suffix-lookalike` | `notcloudflare.com` | `172.67.211.12`, `104.21.53.90` | DIRECT | `h=notcloudflare.com ip=178.66.70.101 loc=RU colo=ARN http=http/2`, curl exit 0 | `[test-socks -> direct]` | **PASS** |
| `suffix-recovery` | `cloudflare.com` | `104.16.133.229`, `104.16.132.229` | VPN | `h=cloudflare.com ip=45.136.116.241 loc=LT colo=VNO http=http/2`, curl exit 0 | `[test-socks -> srv-srv-3f780010a56f]` | **PASS** |

The suffix rule matched the apex and two subdomains. The lookalike outside the
boundary did not match and took the explicit DIRECT catch-all.

### 3.3 Failure and recovery

`task148-missing.cloudflare.com` has no DNS answer and matched the suffix rule.
Through the suffix harness it returned curl exit 35
(`ssl_handshake returned ... SSL - The connection indicated an EOF`). The Xray
access log recorded the attempt as
`accepted tcp:task148-missing.cloudflare.com:443 [test-socks -> srv-srv-3f780010a56f]`.
Xray PID `9727` stayed alive, the harness state stayed `running:true`, memory
stayed within the normal range (about 92 MB used of 239 MB during the run), and
the immediately following `cloudflare.com` recovery request succeeded through
the same server with egress `45.136.116.241` (`LT`). No router instability,
reboot or restart occurred.

## 4. Sanitized Xray diagnostics

Access log `/var/log/vpnmanager/xray/access.log` appended exactly 10 test lines
(1,194 bytes; baseline was empty). No credentials, UUIDs or tokens appear in
these lines:

```text
2026/12/17 05:06:42.557486 from tcp:127.0.0.1:46280 accepted tcp:cloudflare.com:443 [test-socks -> srv-srv-3f780010a56f]
2026/12/17 05:06:42.900422 from tcp:127.0.0.1:46292 accepted tcp:www.cloudflare.com:443 [test-socks -> direct]
2026/12/17 05:06:43.296595 from tcp:127.0.0.1:46294 accepted tcp:blog.cloudflare.com:443 [test-socks -> direct]
2026/12/17 05:06:43.503406 from tcp:127.0.0.1:46296 accepted tcp:notcloudflare.com:443 [test-socks -> direct]
2026/12/17 05:08:28.199425 from tcp:127.0.0.1:42392 accepted tcp:cloudflare.com:443 [test-socks -> srv-srv-3f780010a56f]
2026/12/17 05:08:28.542348 from tcp:127.0.0.1:42402 accepted tcp:www.cloudflare.com:443 [test-socks -> srv-srv-3f780010a56f]
2026/12/17 05:08:28.898843 from tcp:127.0.0.1:42408 accepted tcp:blog.cloudflare.com:443 [test-socks -> srv-srv-3f780010a56f]
2026/12/17 05:08:29.244391 from tcp:127.0.0.1:42414 accepted tcp:notcloudflare.com:443 [test-socks -> direct]
2026/12/17 05:08:29.399372 from tcp:127.0.0.1:42418 accepted tcp:task148-missing.cloudflare.com:443 [test-socks -> srv-srv-3f780010a56f]
2026/12/17 05:08:30.641139 from tcp:127.0.0.1:42430 accepted tcp:cloudflare.com:443 [test-socks -> srv-srv-3f780010a56f]
```

Error log `/var/log/vpnmanager/xray/error.log` contains only Xray start
warnings (384 bytes after the test; baseline 128 bytes); no connection or
credential errors were logged. The harness state files were `running:true` with
Xray PIDs `9628` (exact) and `9727` (suffix) and ended `running:false,
state:STOPPED` after graceful `SIGTERM` to `vpmtestctl`. Both temporary test
configs passed pinned `xray run -test` before launch.

## 5. Restoration and post-test baseline confirmation

After the traffic tests, `/tmp/vpm148` was removed, the temporary ubus session
was destroyed, and no test Xray or `vpmtestctl` process or temporary listener
remained. Post-test state on 17.12.2026 at 08:09 MSK:

- `/etc/vpnmanager` file hashes are identical to the baseline table in §2.1:
  `subscriptions.json`, `settings.json`, `profiles.json`, `servers.json` and
  `xray/config.json` match byte-for-byte; `assignments.json` is absent again.
- `/etc/config/network`, `firewall`, `wireless`, `dhcp` and `uhttpd` hashes are
  identical to preflight. `nft list tables` shows only `table inet fw4`; `ip
  rule` shows only the standard `local`, `main` and `default` entries;
  `/etc/crontabs/root` is unchanged.
- `vpnmand` is running with the same PID `8766`; Xray and `vpmtestctl` are
  stopped. `vpnmanager.status` reports `DISABLED_BY_USER`, intent `disabled`,
  `process.running=false`. `vpnmanager.profiles.list` shows only the built-in
  `Restricted` and `Default` profiles and no assignments.
- Ordinary WAN and DNS work: direct `cloudflare.com/cdn-cgi/trace` returned
  `ip=178.66.70.101`, `loc=RU`, and `nslookup cloudflare.com 192.168.1.1`
  returned its A records. Memory was 79,532 kB used of 239,024 kB; load was
  0.13; uptime continued without reboot (5 days 2 h 28 min).
- Runtime Xray logs were left as evidence (see §4); they are not persistent
  VPN Manager configuration. Temporary files on the router were removed;
  `/tmp/vpmtools` was preserved.

## 6. Findings, limitations and acceptance recommendation

No Critical, Major or Minor product defect was found. The approved semantics
are confirmed by real traffic and independent egress evidence.

Limitations recorded with disposition:

1. **Test-only loopback inbound (accepted scope boundary).** The production
   compiler still emits `inbounds: []` as designed for Phase 4; no system-wide
   transparent proxy exists yet. As in Task 119, this verification used a
   test-only copy with one loopback SOCKS inbound and `blackhole` fallback so an
   actual client flow could be observed under the real `ProcessManager` harness.
   It does not test the future Phase 6 transparent-policy path.
2. **Public test endpoints (accepted for this run).** The test names are public
   Cloudflare endpoints and the lookalike `notcloudflare.com` is not
   owner-controlled; all resolved and returned the trace endpoint while the
   test ran. They are suitable reproducible endpoints for M-10 matching, but
   availability depends on the external service.
3. **Runtime logs appended (accepted).** Xray access/error logs gained only the
   sanitized test lines and start warnings shown above; persistent files were
   restored byte-for-byte.

**Recommendation:** Accept Task 148. M-10 `domain` exact semantics, `suffix`
domain-and-subdomains semantics and domain-boundary negative cases are
target-verified on AX3000T by actual traffic with distinct VPN/DIRECT egress,
correlated Xray decisions, failure tolerance and restored baseline state.
Phase 4 remains not accepted, and no merge to `main` is performed without the
owner's explicit acceptance.

## 7. Traceability update

- `analysis/23-test-plan.md` scenario 160: **PASS on AX3000T (17.12.2026)**.
- `analysis/141-phase4-target-evidence-matrix.md` C-15 and T-13:
  **target-verified PASS** for M-10 routing semantics; remaining Phase 4 rows
  stay as recorded.
- `analysis/146-task146-logging-api-luci-m10-completion-report.md` and
  `analysis/147-task146-independent-audit-report.md`: Task 148 follow-up notes
  supersede the earlier M-10 routing BLOCKED status; earlier evidence remains
  historical.
- `analysis/17-requirements-matrix.md` M-10 traceability note updated.
- `ROADMAP.md` and `analysis/00-README.md` status updated.
- Independent audit: `analysis/149-task148-independent-audit-report.md`.
