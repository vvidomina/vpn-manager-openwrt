# Task 123 — AX3000T harness validation with real Xray and a short VPN run

**Date:** 2026-12-13
**Branch:** `work` (not merged)
**Base:** `de8f28ec491cee5985c19845d9d2a4956206ec17` (Task 122)
**Installed Test Build:** `20261213T055101Z-4f97c67`
**Router:** Xiaomi AX3000T, OpenWrt 25.12.6 `r33311-981c978eff`,
`mediatek/filogic`, `aarch64_cortex-a53`
**Xray:** 26.11.9, `go1.27.4 linux/arm64`, SHA-256
`1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`

**Decision: PASS** for the short target validation. The full overnight run remains
a separate owner decision. This task does not add a production inbound and does
not accept Phase 4.

## 1. Objective and result

Validate the Task 122 `--process-mode harness` observer on the real AX3000T,
against a real Xray child started by `vpmtestctl serve`, with real HTTPS traffic
through a test-only loopback SOCKS inbound.

| Item | Result |
|---|---|
| Real harness-mode preflight | PASS |
| Independent process, parent, config, lock and listener checks | PASS |
| Exactly one Xray and one harness during the run | PASS |
| Bounded observation with repeated identity checks | PASS |
| HTTPS probes through the real tunnel | PASS, 10 of 10 in the monitoring window |
| DNS resolved through the proxy | PASS |
| Normal harness shutdown reported as unavailable | PASS, final state `STOPPED` |
| Cleanup and persistent-data comparison | PASS |
| Full overnight run | NOT PERFORMED, separate owner decision |

The observer did not start, stop or signal any process. The only process-control
actions were the operator's documented harness start and its normal `SIGTERM`
stop.

## 2. Baseline

Repository and router were checked before any temporary action.

| Check | Value |
|---|---|
| `work` before the task | `de8f28ec491cee5985c19845d9d2a4956206ec17` |
| `origin/work` | same as `work` |
| `main` / `origin/main` | `4652df690ad83a3323c0f4e9ad917ddf88a85d6f` |
| Working tree | clean apart from the preserved untracked patch |
| Build ID | `20261213T055101Z-4f97c67`, status `installed` |
| Xray binary | `/usr/bin/xray`, hash above |
| `vpnmand` | running, PID 19496 |
| Xray / harness at baseline | absent |
| Autostart | disabled (`/etc/init.d/vpnmanager enabled` exits 1) |
| `/tmp` | 119 088 KiB free |
| Product config path | `/etc/vpnmanager/xray/config.json` absent |
| Ubus objects | 53 total, 13 `vpnmanager.*` |
| WAN | `pppoe-wan` up, address `178.66.70.101`, gateway `95.55.24.1` |
| Default route | `default via 95.55.24.1 dev pppoe-wan proto static` |
| `/tmp/vpm123` | absent |

Current product data, read through the existing LuCI API session:

| Item | Value |
|---|---|
| Subscription | `sub_28d7c93b`, state `ok`, 2 servers |
| Server used | `srv_7cf13277625f`, VLESS TCP REALITY, enabled, order 1 |
| Other server | `srv_eab960fb9f88`, VLESS WS TLS, enabled, order 2 |
| Profile | `prf_default` (`Default`), both servers assigned |
| Selection | `random`, `auto`, no manual override |
| Intent | `disabled`; application state `not_applied` |

The baseline matched Task 119. The installed build, subscription, servers,
assignments and strategy were not changed.

Persistent-data hashes before the test:

```text
8b238dd54fbd430a29451d1d8202399f2aabc9512bbf8f414ee880da2dd91332  settings.json
89139879c5e75d3662b6daf8b0e345db5856e0a4ac998d59aa39b8efa47bdb60  profiles.json
3b9157d3d48eb1b24e7ef616560145a97ca32c72b9012f6ffc647f98786a3632  servers.json
70def63de14ec9832481287e7b399d4490c64a55b3aac83550899535157c67ce  subscriptions.json
8a80c1f9b17baee5bf1a32e5981c6b4308a029e0a36439b58fe685965c8e6b1a  assignments.json
```

Network and firewall configuration hashes before the test:

```text
024d98b73351eba780ca79bb4d85c3545d4b9366a82a841893b3139edf009744  /etc/config/dhcp
552ad5f7663f651e0cace65591961d2057cb25b9996f8e9bab5934a7242d09c1  /etc/config/firewall
bbe52b60917bbe17e23a0151e306220ba637fb38bf984e78566629ee17342ba4  /etc/config/network
ba00bc8f9dbc7571a4be77828a02f8e1931fc9a4af15505de149a11b2aabe445  /etc/crontabs/root
51819eeb5510d0eacecbe28685913bc0ecff994612dc6bea040135b4dd676d07  default route text
```

## 3. Applied and test configuration

No safe read-only path produces the applied bytes, so the authorized minimum
product operation was used once, following Task 119:

```text
vpnmanager.enable  server_id=srv_7cf13277625f  profile_id=prf_default
```

The product started its own Xray as PID 20405 (`op-5`). The applied document was
copied to `/tmp/vpm123/applied.json`; then the product Xray was stopped with
`vpnmanager.disable` (`op-6`). The API returned `DISABLED_BY_USER`,
`process.running=false` and `application_state=not_applied`.

| File | SHA-256 | Notes |
|---|---|---|
| Applied config | `e77270a2f7723896be4cd5a10a0a6ce976cfeae224a07aae2362f224f75b3e64` | `"inbounds": []`, production fallback `direct` |
| Test config | `85ebefd889686ef7f8d594068ccab15aa0689644789945c91ae32a29782d27c6` | one SOCKS inbound, fallback `blackhole` |

The test copy changed exactly two things:

1. Added one `socks` inbound tagged `test-socks`, `listen: 127.0.0.1`, port
   `20808`, `udp: false`.
2. Changed the balancer `fallbackTag` from `direct` to `blackhole`.

No outbound, REALITY/TLS parameter, routing rule, Observatory setting or product
API listener changed. The API listener remained `127.0.0.1:18085`.

Validation with the installed binary:

```text
/usr/bin/xray run -test -config /tmp/vpm123/test-config.json
Configuration OK.
xray_test_rc=0
```

### Port choice

Port 10808 was not usable on the host: an unrelated Windows `xray` process
(PID 8964) already listened on `127.0.0.1:10808`. It was left untouched. Port
10808 would also have made a probe to a direct local proxy possible. The test
therefore used free loopback port 20808 on both the router and the WSL side. The
preflight correctly rejected the earlier mismatched 1080 setup instead of
accepting it.

## 4. Harness identity on the router

Second, authoritative run:

| Fact | Value |
|---|---|
| Harness command | `vpmtestctl serve ... --binary /usr/bin/xray` with the exact test paths |
| Harness PID | 22092 |
| Xray PID | 22100 |
| PID file | `22100` |
| State | `running:true`, `pid:22100`, state `DISABLED_BY_USER` |
| Xray command line | `/usr/bin/xray run -config /tmp/vpm123/runtime/.xray-428946098.json` |
| Parent of Xray | 22092 |
| Test / runtime config hash | `85ebefd889686ef7f8d594068ccab15aa0689644789945c91ae32a29782d27c6` |
| Lock | `/tmp/vpm123/xray.lock` held at fd 3 by both 22092 and 22100 |
| Listeners | `127.0.0.1:20808` and `127.0.0.1:18085`, both owner 22100/xray |
| Process set | one `xray` (22100), one `vpmtestctl` (22092) |
| Product Xray | `process.running=false` |

The same facts were checked again during the run. The Xray PID, parent, start
ticks, configuration hash, lock holders and listener owner did not change. No
wildcard, LAN, WAN or IPv6 listener existed.

Task 122 preflight command (paths abbreviated only in this report):

```text
vpmon.py preflight --process-mode harness \
  --ssh /tmp/vpm123-ssh --ssh-target root@192.168.1.1 \
  --harness-state /tmp/vpm123/harness.state \
  --harness-pid /tmp/vpm123/harness.pid \
  --harness-lock /tmp/vpm123/xray.lock \
  --harness-config /tmp/vpm123/test-config.json \
  --harness-runtime /tmp/vpm123/runtime \
  --xray-binary /usr/bin/xray --socks 127.0.0.1:20808 \
  --out /tmp/vpm123-evidence
```

Result: `"ok": true`, `"harness_ok": true`, `"socks_owner_matches": true`,
both HTTPS probes HTTP 200.

## 5. Real tunnel and observer results

The host forward used the same loopback port and forwarded to the router:

```text
ssh -N -L 127.0.0.1:20808:127.0.0.1:20808 root@192.168.1.1
```

Manual path check before the observer:

| Check | Value |
|---|---|
| Egress through SOCKS | `5.181.22.124` |
| Egress country | `FI` (Cloudflare trace, `colo=ARN`) |
| Router WAN | `178.66.70.101` |
| Access-log route | `test-socks -> srv-srv-7cf13277625f` |
| DIRECT route in access log | none |

The observer ran from 07:43:05Z. Monitoring lasted 330 s: a five-minute window
plus the shutdown-detection tail. Results:

| Metric | Value |
|---|---|
| Probes in monitoring window | 10 of 10 HTTP 200 |
| Probe pairs | 5, one every ~60 s from 07:43:13Z to 07:47:31Z |
| Latency range | 231–302 ms |
| Response size | 12 B per IP endpoint |
| Exit label | `public-ip-c01c7f6e15` |
| Proxy failures during monitoring | 0 |
| Status polls | 20, 0 failures |
| Snapshots | 2 |
| `bypass_suspected` | 0 |
| Resident memory / restart changes | none asked or observed |

Probe rows:

```text
07:43:13.605  api.ipify.org       200 ok 233 ms
07:43:13.883  ifconfig.me/ip      200 ok 300 ms
07:44:16.656  api.ipify.org       200 ok 247 ms
07:44:16.915  ifconfig.me/ip      200 ok 276 ms
07:45:23.281  api.ipify.org       200 ok 246 ms
07:45:23.565  ifconfig.me/ip      200 ok 302 ms
07:46:25.953  api.ipify.org       200 ok 242 ms
07:46:26.212  ifconfig.me/ip      200 ok 271 ms
07:47:31.526  api.ipify.org       200 ok 231 ms
07:47:31.792  ifconfig.me/ip      200 ok 282 ms
```

All requests used `--socks5-hostname`; the destination name went to Xray. The
access log shows the names, not resolved local addresses:

```text
accepted tcp:api.ipify.org:443 [test-socks -> srv-srv-7cf13277625f]
accepted tcp:ifconfig.me:443 [test-socks -> srv-srv-7cf13277625f]
```

This is proxy-side DNS. The test fallback was `blackhole`, and no probe used the
WAN address, so a DIRECT fallback cannot be mistaken for a successful VPN probe.
The egress address differs from the WAN address and is in Finland, consistent
with the subscription.

## 6. Normal shutdown detection

At 07:48:35Z the harness parent 22092 received `SIGTERM`. The harness called
`ProcessManager.Stop`; Xray exited and its listener disappeared. Observed state:

```json
{"running":false,"state":"STOPPED"}
```

The observer's next checks:

```text
07:48:37.541  api.ipify.org   proxy_failure  curl: (97) Connection reset by peer
07:48:37.558  ifconfig.me     proxy_failure  curl: (97) Connection reset by peer
07:48:42.059  harness_lost    harness_stopped: STOPPED
07:48:44.707  harness_final   running:false, state:STOPPED
```

The two failures are at the shutdown edge, after the harness stopped, and are
not counted against the monitoring window. The observer did not treat the
stopped harness as a healthy tunnel: it stopped the run, wrote the final
snapshot and package, and exited non-zero because the harness had ended.

`/tmp/vpm123/harness.pid` was removed by `ProcessManager.wait`; the runtime copy
was removed; the lock file remained without a holder; no Xray or harness process
remained.

### First attempt

The first five-minute run used the same method but the stop command signalled the
PID in `/tmp/vpm123/harness.pid`. That file contains the **Xray child** PID, not
the harness PID. Xray therefore exited directly, and the harness correctly
published `DEGRADED/ENGINE_DOWN`; the observer recorded `harness_lost` and final
state `DEGRADED`. This was an operator command error, not a false healthy report.
The harness parent was then stopped normally with a second `SIGTERM`.

This exposed misleading wording in the Task 122 README and CLI help: they called
`--harness-pid` the "harness PID file". Both now say it is the ProcessManager PID
file that contains the Xray child PID, and the README says to signal the
`vpmtestctl` parent. The second run is the acceptance evidence for normal
shutdown.

## 7. Cleanup and final state

Only task-owned objects were removed: `/tmp/vpm123`, its runtime copy, state,
PID and lock files, and the generated `/etc/vpnmanager/xray/config.json`. The
production configuration path was absent before the task and is absent again.
The `/etc/vpnmanager/xray` directory was removed because the task created it.
No product data, subscription, server, profile, assignment, strategy or
autostart setting changed.

| Check | After |
|---|---|
| `vpnmand` | running, PID 19496 (unchanged) |
| Xray | absent |
| `vpmtestctl` | absent |
| Listeners 20808 / 18085 | none |
| Autostart | disabled (`rc.d` exit 1) |
| `/tmp/vpm123` | absent |
| `/etc/vpnmanager/xray` | absent |
| WAN address | `178.66.70.101` |
| Default route | unchanged |
| Ubus objects | 53 |
| Product state | `DISABLED_BY_USER`, `not_applied`, no process |

Persistent hashes after cleanup are identical:

```text
8b238dd54fbd430a29451d1d8202399f2aabc9512bbf8f414ee880da2dd91332  settings.json
89139879c5e75d3662b6daf8b0e345db5856e0a4ac998d59aa39b8efa47bdb60  profiles.json
3b9157d3d48eb1b24e7ef616560145a97ca32c72b9012f6ffc647f98786a3632  servers.json
70def63de14ec9832481287e7b399d4490c64a55b3aac83550899535157c67ce  subscriptions.json
8a80c1f9b17baee5bf1a32e5981c6b4308a029e0a36439b58fe685965c8e6b1a  assignments.json
```

Network configuration hashes are also identical: DHCP
`024d98b7…`, firewall `552ad5f7…`, network `bbe52b60…`, crontab `ba00bc8f…`.
The default route hash is `51819eeb…`. `ip rule` has only the three standard
local/main/default rules; no task or Xray rule exists.

The raw `nft list ruleset` hash changed because the listing contains packet and
byte counters. A normalized hash with counters removed is
`bc9d45baa273661aab1931ddb013e5bb60f15150032f98dbc4ef43c732d62224`, and the
ruleset contains no `xray`, `vpnmanager`, `vpm123` or `fwmark` rule. Persistent
firewall configuration is byte-identical. No nftables, routing, DNS, interface,
IPv6 or WAN change was made.

The product access/error logs under `/var/log/vpnmanager/xray` keep the test
traffic records; they are product log files, not task-owned storage.

## 8. Findings

| ID | Severity | Finding | Disposition |
|---|---|---|---|
| 123-M1 | Minor | Task 122 README and CLI help called the ProcessManager PID file the "harness PID file". The file contains the Xray child PID, and using it to stop the harness can stop Xray directly. | Fixed in `work`: both now name the ProcessManager PID file and the README says to signal the `vpmtestctl` parent. |
| 123-m1 | Informational | An unrelated Windows `xray` process already listened on `127.0.0.1:10808`. | Not touched. The test used port 20808 and verified the router-side listener owner. |
| 123-m2 | Informational | The monitoring window was 330 s, not exactly 300 s: 300 s plus the shutdown-detection tail. | Reported exactly. All 10 probes in the window succeeded. |

No Critical or Major finding was found. The observer's rejection of the first
attempt's unexpected child exit matches the required fail-closed behaviour.

## 9. Acceptance criteria

| # | Criterion | Result |
|---|---|---|
| 1 | Task 122 commit and router baseline recorded | PASS — `de8f28e`, build and hashes above |
| 2 | Real harness preflight succeeds | PASS — `ok:true` on the AX3000T |
| 3 | Identity, parent, config, lock and listener independently verified | PASS — `/proc`, fd, hash, `netstat` and process set agree |
| 4 | One harness and one Xray; no product-owned Xray | PASS — 22092 / 22100; product `running:false` |
| 5 | Five-minute observer run without ownership ambiguity | PASS — 330 s bounded run, 20 status polls, no identity change |
| 6 | HTTPS and proxy DNS through the tunnel | PASS — 10/10 probes; access log names the REALITY outbound |
| 7 | Normal shutdown detected as unavailable | PASS — `harness_stopped: STOPPED`, final state `STOPPED`, exit non-zero |
| 8 | No persistent product or router change | PASS — data and config hashes unchanged; config path absent |
| 9 | Cleanup verified and state restored | PASS — no process, listener, file or directory remains |
| 10 | Report has commands, hashes, PIDs, probes, egress, timestamps and limitations | PASS — this report; no credentials or raw config |
| 11 | Short validation distinguished from overnight test | PASS — explicit below |

## 10. Limitations

- One router, one server and one short window. No long-run stability, throughput
  or provider behaviour claim.
- The production compiler still has no inbound. The test used the existing E-05
  harness and does not close the product seam decision 116-M1.
- The test used the VLESS TCP REALITY server only. The WS TLS server was not
  exercised in this task.
- The raw nftables listing includes counters, so its raw hash is not a stable
  configuration hash. No project rule exists and the persistent firewall file is
  unchanged.
- The first attempt was invalid for shutdown acceptance because it signalled
  Xray directly. It is documented as a finding and was repeated correctly.
- The access log is the path evidence; provider-side logs were not accessed.
- The full overnight run, with its planned selection/strategy/update changes and
  long observation, remains a separate owner decision. This task is a short
  target validation only.

## 11. Git

- Base: `de8f28ec491cee5985c19845d9d2a4956206ec17`.
- Documentation and harness wording changes are in `work`; no merge into `main`.
- No production compiler, compiler output, API, ACL, package or router payload
  change.
- `task77-documentation-corrections.patch` is preserved.
