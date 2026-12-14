# Task 133 — 10-hour tunnel stability test (harness mode)

**Date:** 2026-12-14
**Branch:** `work` (not merged)
**Base:** `d8dc7e0` (Task 132 follow-up)
**Installed Test Build:** `20261213T055101Z-4f97c67`
**Source commit:** `4f97c676b4cb680b204b534ea6da8334b1f998e0`
**Router:** Xiaomi Mi Router AX3000T, OpenWrt 25.12.6 `r33311-981c978eff`,
`mediatek/filogic`, `aarch64_cortex-a53`
**Xray:** 26.11.9, `go1.27.4 linux/arm64`
**vpnmand:** `vpnmand 0.2.0-r3`, PID 19496
**Observation mode:** `harness` (`vpmtestctl serve`)

**Decision: PASS.** The 10-hour run completed with 1180 successful HTTPS probes,
0 failed probes, 0 router outages, 0 process interruptions, 0 status failures,
and 0 harness failures. Cleanup and before/after checks passed.

## 1. Objective and scope

Run one 10-hour stability test of the existing test-only Xray harness on the
Xiaomi AX3000T, using the existing runner in `harness` mode. The test used one
real server imported from the working subscription and assigned to `Default`:

- Subscription: `sub_28d7c93b`, name `1`, state `ok`, 2 servers, updated
  `2026-12-13T06:08:35Z`
- Tested server: `srv_7cf13277625f`, VLESS, TCP, REALITY, enabled, order 1
- Profile: `prf_default` (`Default`), builtin, `global_proxy=true`
- Assignment: `srv_7cf13277625f` → `prf_default`

Authorized actions: read-only inspection, one temporary `/tmp/vpm-overnight`
directory, one test-only configuration derived from the applied configuration,
the loopback SOCKS inbound, managed Xray start/stop through the existing
harness, real traffic, cleanup, and read-only final verification.

Not used: product code changes, new scripts or services, production
routing/DNS/firewall/Xray changes, server/strategy/subscription changes,
automatic retries, Git merge, reset, force-push, or destructive Git operations.

## 2. Preconditions

- Test Build `20261213T055101Z-4f97c67` installed and verified.
- `vpnmand` running, PID 19496.
- Xray stopped before the test.
- Autostart disabled.
- 13 `vpnmanager` ubus objects registered.
- WAN address: `178.66.70.101`.
- Default route: `default via 95.55.24.1 dev pppoe-wan`.
- `/etc/vpnmanager/xray/config.json` absent before the authorized enable.

The test configuration was obtained with the product path: `vpnmanager.enable`
for `srv_7cf13277625f` and `prf_default` (`op-7`), then
`vpnmanager.disable` (`op-8`). The applied configuration hash was
`e77270a2f7723896be4cd5a10a0a6ce976cfeae224a07aae2362f224f75b3e64`.

## 3. Harness and test configuration

The test configuration was derived from the applied configuration and changed in
two ways only:

1. Added one `socks` inbound tagged `test-socks`, `listen: 127.0.0.1`,
   port `18088`, `udp: false`.
2. Changed the balancer `fallbackTag` from `direct` to `blackhole`.

No outbound, routing rule, observatory, stream settings, REALITY/TLS parameter,
or product API listener was changed.

| Item | Value |
|---|---|
| Test configuration SHA-256 | `32c6be5ca4968c55b006004cea702dbac2981731da031f903351781d58593eab` |
| Validation | `/usr/bin/xray run -test` returned `Configuration OK.` |
| Harness parent PID | 24384 |
| Xray child PID | 24392 |
| SOCKS listener | `127.0.0.1:18088` |
| Lock | `/tmp/vpm-overnight/xray.lock` |
| Runtime config | `/tmp/vpm-overnight/runtime/.xray-1512463905.json` |
| Harness state | `DISABLED_BY_USER`, `running: true` |
| SSH local forward | WSL `127.0.0.1:18088 -> 127.0.0.1:18088` |

The harness was started with the repository's `vpmtestctl serve` and owned the
Xray child through the repository's `xray.ProcessManager`.

## 4. Runner execution

Command:

```text
python3 tools/overnight/vpmon.py run --process-mode harness \
  --ssh-target ax3000t --ssh /usr/bin/ssh --socks 127.0.0.1:18088 \
  --harness-state /tmp/vpm-overnight/state.json \
  --harness-pid /tmp/vpm-overnight/xray.pid \
  --harness-lock /tmp/vpm-overnight/xray.lock \
  --harness-config /tmp/vpm-overnight/test-config.json \
  --harness-runtime /tmp/vpm-overnight/runtime \
  --xray-binary /usr/bin/xray --duration 10h \
  --out /home/user/VPN-Manager-Test-Results --yes
```

| Item | Value |
|---|---|
| Started | `2026-12-13T12:55:35.526Z` |
| Finished | `2026-12-13T22:55:39.360Z` |
| Duration | 10 h 0 m 3 s (`36000.0` s) |
| Stop reason | `duration_elapsed` |
| Evidence directory | `/home/user/VPN-Manager-Test-Results/20261213T125524Z` |
| Preflight | passed |
| Status polls | 2358, 0 failed |
| Snapshots | 61 |
| Router outages | 0 |
| Xray process interruptions | 0 |
| Harness failures | 0 |
| Exit-address changes | 1 (initial baseline only) |
| VPN bypass suspected | 0 |
| Evidence files | 70 |
| Secret-leak scan | PASS |
| Archive | `evidence.tar.gz`, SHA-256 `822e9222737f0f33d2c99b4e4a22d6d118435cddf31fcb37a038b840c4dd2c3b` |

## 5. Tunnel probe results

The probe is `curl --socks5-hostname`. Only an HTTP 2xx response through the
SOCKS endpoint counts as success.

| Item | Value |
|---|---|
| Attempts | 1180 |
| Successful HTTPS responses | 1180 |
| Failed attempts | 0 |
| Availability | 100.0% |

| Endpoint | Attempts | OK | Failed | Latency min/avg/median/max (ms) |
|---|---:|---:|---:|---|
| `https://api.ipify.org` | 590 | 590 | 0 | 223 / 344 / 275 / 2171 |
| `https://ifconfig.me/ip` | 590 | 590 | 0 | 266 / 376 / 319 / 2146 |

All 1180 probes used the same exit-address pseudonym
`public-ip-c01c7f6e15`. No probe matched the router WAN address
`178.66.70.101`, so no VPN bypass was suspected. The single recorded
exit-address change is the first probe establishing the baseline pseudonym; no
change occurred during the 10-hour window.

## 6. VPN Manager and Xray observations

- The product API reported `process.running=false` and `pid=0`, as expected in
  harness mode: `vpnmand` does not own the test child.
- Daemon state remained `DISABLED_BY_USER`.
- Selection remained `strategy=random`, `mode=auto`, `application_state=not_applied`,
  `pending_reconnect=false`.
- No selection change was observed.
- The harness state remained `DISABLED_BY_USER` with `running=true`.
- The harness configuration hash remained unchanged.
- Exactly one Xray process (`24392`) and one `vpmtestctl` process (`24384`)
  were observed during the run.

## 7. Observatory, subscriptions and updates

- Observatory: no state transition was observed. The runner recorded 0 fresh and
  0 stale observation records. This is expected in harness mode because the Xray
  child is not owned by `vpnmand`.
- Subscriptions: 1 subscription, `sub_28d7c93b`, state `ok`, 2 servers, updated
  `2026-12-13T06:08:35Z`.
- Subscription update attempts observed: 0.
- No server-set change, reorder, or metadata-only change was observed.

## 8. Before and after state

Persistent product data hashes, identical before and after:

| File | SHA-256 |
|---|---|
| `settings.json` | `8b238dd54fbd430a29451d1d8202399f2aabc9512bbf8f414ee880da2dd91332` |
| `profiles.json` | `89139879c5e75d3662b6daf8b0e345db5856e0a4ac998d59aa39b8efa47bdb60` |
| `servers.json` | `3b9157d3d48eb1b24e7ef616560145a97ca32c72b9012f6ffc647f98786a3632` |
| `subscriptions.json` | `70def63de14ec9832481287e7b399d4490c64a55b3aac83550899535157c67ce` |
| `assignments.json` | `8a80c1f9b17baee5bf1a32e5981c6b4308a029e0a36439b58fe685965c8e6b1a` |

Network configuration, unchanged:

| Item | Before | After |
|---|---|---|
| WAN IP | `178.66.70.101` | `178.66.70.101` |
| Default route | `178.66.70.101` via `95.55.24.1 dev pppoe-wan` | unchanged |

Runtime state after cleanup:

| Item | Value |
|---|---|
| `vpnmand` | running, PID 19496 |
| Xray | stopped |
| `vpmtestctl` | none |
| ubus objects | 13 |
| Autostart | disabled (no `/etc/rc.d/*vpn*` links) |
| `/etc/vpnmanager/xray/config.json` | present, SHA-256 `e77270a2f7723896be4cd5a10a0a6ce976cfeae224a07aae2362f224f75b3e64`; generated during the authorized enable, process stopped, application state `not_applied` |
| `/tmp/vpm-overnight` | absent |
| Test listeners | none on `18088`, `10808`, or `10809` |
| WSL SSH forward | stopped |

## 9. Cleanup verification

The harness was stopped through its parent process only:

```text
kill -TERM 24384
```

The parent PID was verified as the parent of Xray PID `24392` before the signal.
The Xray child was not signalled directly. The harness wrote `STOPPED` to its
state file at `2026-12-14T03:26:23Z`, and both processes exited.

Verified after cleanup:

- `pidof xray`: none.
- `pidof vpmtestctl`: none.
- `pidof vpnmand`: 19496.
- `/tmp/vpm-overnight`: absent.
- Lock file: absent.
- Test SOCKS listeners: none.
- WSL SSH forward PID 581: stopped.
- Evidence directory preserved:
  `/home/user/VPN-Manager-Test-Results/20261213T125524Z`.

No test process, listener, lock, or temporary file remains.

## 10. Failure handling

No required test failed, so the failure path was not exercised on the target.
The run completed by duration. The bounded policy remains: no automatic retries,
one redirect retry for GitHub only, and stop-and-cleanup on any non-2xx, timeout,
TLS, or integrity error.

## 11. Acceptance criteria

| # | Criterion | Result |
|---|---|---|
| 1 | 10-hour harness run completed | PASS — 10 h 0 m 3 s, stop reason `duration_elapsed` |
| 2 | Real HTTPS probes through the test SOCKS inbound | PASS — 1180/1180, 100.0% |
| 3 | No failed probe | PASS — 0 failed |
| 4 | No router outage or process interruption | PASS — 0 / 0 |
| 5 | No VPN bypass suspected | PASS — 0 matches with WAN address |
| 6 | Harness ownership verified for the full run | PASS — 0 harness failures |
| 7 | Product data unchanged | PASS — all 5 hashes identical |
| 8 | Network configuration unchanged | PASS — WAN IP and route identical |
| 9 | Harness stopped through parent process | PASS — PID 24384 signalled, child stopped by harness |
| 10 | No test residue | PASS — no process, listener, lock, or temp file remains |
| 11 | Evidence preserved and sanitized | PASS — 70 files, scan PASS |

## 12. Limitations and accepted risks

- One real server and one provider were used. This is not a compatibility
  statement for other providers or servers.
- The test uses the test-only SOCKS inbound as instrumentation, not a product
  feature.
- In harness mode, the runner observes only. It does not start or stop the
  harness, Xray, or `vpnmand`.
- Observatory data was not available because `vpnmand` does not own the test
  child.
- No UDP/QUIC, IPv6, TUN/TProxy, firewall, routing-table, or DNS behaviour was
  tested. SOCKS used `udp:false`.
- The egress address is represented by a stable pseudonym only.
- The generated `/etc/vpnmanager/xray/config.json` remains as the last
  configuration produced by the authorized enable. Xray is stopped and the
  product state is `not_applied`.

## 13. Evidence

- Runner report: `/home/user/VPN-Manager-Test-Results/20261213T125524Z/report.md`
- Evidence directory: `/home/user/VPN-Manager-Test-Results/20261213T125524Z`
- Archive: `evidence.tar.gz`, SHA-256
  `822e9222737f0f33d2c99b4e4a22d6d118435cddf31fcb37a038b840c4dd2c3b`
- Manifest and secret-leak scan: `manifest.json`, `scan.json`, `PACKAGE-READY.json`

## 14. Git

- Base: `d8dc7e0`.
- This task changes documentation only: `analysis/133-10h-tunnel-stability-report.md`.
- No code, compiler, ACL, package, or router payload changes.
- `main` and `origin/main` remain unchanged.
- No merge, reset, force-push, or branch deletion.
- The untracked `task77-documentation-corrections.patch` is preserved.
