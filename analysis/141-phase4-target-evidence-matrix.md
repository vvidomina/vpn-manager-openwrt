# Task No. 140 — Phase 4 Target-Test Evidence Matrix

**Date:** 15.12.2026. **Branch:** `work`. **Base HEAD:** `a23c9822e478a4f8be87242fc514ab9c16ca01a6`.

**Purpose:** map the Task 140 corrective findings and the affected Phase 4
target scenarios to existing evidence, exact target procedures, expected
results and blockers. **No target-router command was executed in Task 140.**
Host results are not target proof. The router remained in its Task 139 final
state and no install, restart or traffic operation was performed.

**Status labels used below:**

- `BLOCKED — owner authorization required` — requires an explicitly authorized
  router test window and install/restart/failure-injection permission.
- `BLOCKED — technical prerequisite missing` — a missing artifact, feed,
  scheduling decision or other prerequisite must exist before the target test.
- `HOST VERIFIED ONLY` — host/SDK evidence exists, but it does not prove target
  behavior; the target row remains blocked.
- `PRE-CORRECTIVE EVIDENCE ONLY` — earlier target evidence on a prior build; it
  does not validate the Task 140 code.

## 1. Existing earlier target evidence (not current proof)

| Source | What was actually observed earlier | Why it is not Task 140 target proof |
|---|---|---|
| Report 109 / 116 / 118 | Installed earlier Test Builds, procd lifecycle, RPC and LuCI checks up to Task 121 | Built before the Task 140 corrective changes; no new intent gate, observation diagnostics, strict profile parser, logrotate file or `prerm` verification |
| Report 119 | Real tunnel through both `Default` servers on an earlier build; egress and payload checks | Older source, temporary harness inbound; not the Task 140 build or diagnostics |
| Report 121 | Authenticated Chromium validation of all four LuCI views on `20261213T055101Z-4f97c67` | Pre-corrective UI and daemon; overview.js changed in Task 140 and was not viewed in a browser |
| Report 123 | Short harness target validation on AX3000T | Harness mode, not product lifecycle; no Task 140 code |
| Report 133 | 10-hour harness stability run | Harness/tunnel evidence on an earlier build, not product ownership or Task 140 changes |
| Report 138 / 139 | Import validation on AX3000T and clean install of `20261214T094552Z-cfaefc0`; service started on demand with Xray stopped; final state service running (PID 2876), Xray stopped, autostart disabled | Build `cfaefc0` predates Task 140; proves earlier installation/import behavior only |

## 2. Corrective target scenarios and procedures

The procedures below are the exact target checks for the owner-authorized test
window. `vpnmand` must be installed from the Task 140 build; commands are to
be run only after an explicit owner authorization phrase and only in an
isolated test window. They are listed here for review, not executed.

| ID | Finding / scenario | Exact target procedure | Expected result | Existing evidence / actual | Status |
|---|---|---|---|---|---|
| C-01 | M-01 disabled intent with saved config | Install Task 140 Test Build (`test-install.sh`); save a running config; set intent to disabled through the product API with the service under procd; start/restart the service; check `pidof xray`, `vpnmanager.status`, runtime files and logs; repeat across a service restart | `vpnmand` runs, no Xray process starts despite saved config, status is `DISABLED_BY_USER` (not `RUNNING`/`ACTIVE`); no lock/orphan created | Not executed; Task 139 observed old build with autostart disabled and Xray stopped, which did not exercise the Task 140 intent gate | `BLOCKED — owner authorization required` |
| C-02 | M-01 upgrade/start ordering and status | With intent disabled, run an authorized package/Test Build upgrade or service restart while a saved config exists; observe processes/status from before stop through startup; verify a running owned Xray is not reported `DISABLED_BY_USER` | No brief Xray start while disabled; Profile Manager/preflight registered before Xray; actual running Xray is reported by process state, never `DISABLED_BY_USER` | Not executed; Task 139 only checked autostart after install | `BLOCKED — owner authorization required` |
| C-03 | M-02 selected set and manual override | Enable with two servers; select an override through the API; call the documented status/observability RPC (`analysis/12`); inspect `servers[].selected`, availability verdict, and fallback diagnostics; repeat after clearing override | Only effective selected outbounds (including manual override) enter the verdict; unselected observations stay listed but do not affect the verdict; no false fallback | Not executed; host tests only (`internal/engine/observe_test.go`) | `HOST VERIFIED ONLY`; target `BLOCKED — owner authorization required` |
| C-04 | M-02/M-03 freshness and states (scenarios 123, 135, 143) | Start fresh Xray; query immediately (`no_data`/cold start); let Observatory complete a cycle; query fresh; stop probe peer or wait beyond 312 s and query stale; induce API error with Xray running; stop Xray and query engine-down | `cold_start`/`no_data`, `ok`, `stale`, API `error` and `ENGINE_DOWN` are distinct; 312 s boundary uses `last_try_time`; no invented data, no API error presented as VPN failure | Not executed; host TTL tests only | `HOST VERIFIED ONLY`; target `BLOCKED — owner authorization required` |
| C-05 | M-02 cold start and fallback DIRECT vs blackhole | With `leastPing`/`leastLoad`, start before any probe cycle; query status; compare running config `fallbackTag` for `direct` and `blackhole`; repeat with settings unreadable and with `random`/`roundRobin` | Cold start explains DIRECT versus blackhole from the running `fallbackTag`; fallback is `source=derived`; settings unreadable suppresses the DIRECT/blackhole claim; random/roundRobin does not claim fallback while candidates are unobserved; never claims DIRECT if settings cannot be read | Not executed; host tests only | `HOST VERIFIED ONLY`; target `BLOCKED — owner authorization required` |
| C-06 | M-04 strict profile validation | Through an authenticated RPC, send profile `save` requests with: missing required field, wrong JSON type, invalid enum, invalid rule list, port on non-port rule, missing port on port rule, wrong-typed `expected_revision`; inspect response and `profiles.json` hash after each failure; then send a valid profile | Each invalid request returns `VM_ERR_VALIDATION` (or `VM_ERR_INVALID_ARGUMENT` for wrong `expected_revision` type); no partial persistent change; valid request succeeds | Not executed; host `internal/api/profiles_strict_test.go` only | `HOST VERIFIED ONLY`; target `BLOCKED — owner authorization required` |
| C-07 | M-09 Default/Restricted deletion | With an authenticated RPC, call profile delete for `prf_default` and `prf_restricted`; verify both remain; edit Default and verify edit is accepted; attempt edit of Restricted and verify refusal | Default and Restricted cannot be removed (`VM_ERR_FORBIDDEN`); Default remains editable; Restricted remains read-only; persistent profile list intact | Not executed; host profile/API tests only | `HOST VERIFIED ONLY`; target `BLOCKED — owner authorization required` |
| C-08 | M-08 concurrent lifecycle/intent | While the service is exercised through `SetIntent`, stop/enable and status polling under concurrency, inspect for data races or inconsistent status; race detector is host-only because target binary is not instrumented | No inconsistent snapshot/status, no start when disabled, no status contradiction; race detector clean on host build | Host `go test -race` passes; no target race instrumentation/run | `HOST VERIFIED ONLY`; target `BLOCKED — owner authorization required` |
| C-09 | M-06 logrotate artifact and target W-15 | Verify `/etc/logrotate.d/vpnmanager` exists at 0644 and contains the approved three-file stanza; check installed `logrotate` package; determine available scheduler (`crond`) and test rotation of the three logs with controlled >1 MB writes; inspect resulting archives and active files; measure flash/RAM behavior | Config and package dependency present; fixed 1 MB per-file threshold honored; `daily`/`minsize 1M`/`compress`/`rotate 1`/`copytruncate`; no custom daemon/timer; Xray not restarted | Host 46/46 and SDK metadata only; OpenWrt SDK base feed lacks `logrotate`; OpenWrt logrotate installs no crond entry; no target schedule approved/implemented | `BLOCKED — technical prerequisite missing` (feed/package availability and approved scheduling); target execution also `BLOCKED — owner authorization required` |
| C-10 | M-07 mandatory Xray package artifact | Inspect installed Task 140 Test Build and release APK payload (if installed): `/usr/bin/xray` 0755, exact pinned SHA-256; verify no host/test stub; verify `apk adbdump`/package metadata `!xray-core` and `logrotate`; attempt an install only in an authorized window | Xray is the exact `1d2987a9...` arm64 binary (30 015 648 bytes); package contains 0755 `/usr/bin/xray`, 0644 logrotate config, no `vpmtestctl`; `!xray-core` conflict present | Host build-guard 84/84 and SDK APK dump verified; Task 115 earlier host conflict test used an older package; no Task 140 APK install on target | `HOST VERIFIED ONLY` (SDK); target `BLOCKED — owner authorization required` and `BLOCKED — technical prerequisite missing` for target logrotate dependency resolution |
| C-11 | M-11 `prerm` safety | On an isolated target test install, attempt package removal while: vpnmand running; orphan xray running; lock held; PID file symlink/invalid/live-PID; then with a clean stopped service | Foreign/orphan/ambiguous state refuses removal with exit 1 and leaves files/data; never kills by PID file; clean state proceeds; test build files/data preserved | Host `tools/test-package-prerm.sh` 40/40 and lifecycle PID checks 405/405; no APK/target removal test in Task 140 | `HOST VERIFIED ONLY`; target `BLOCKED — owner authorization required` |
| C-12 | M-12 scenario 144 — unexpected Xray exit while `vpnmand` alive | On the target under procd, start product with running Xray; terminate only the Xray child; observe `vpnmanager.status`, runtime files/locks/logs; wait beyond a startup window; recover only by explicit stop/enable | `vpnmand` stays alive; state `DEGRADED/ENGINE_DOWN`; `process.running=false`; no automatic Xray restart; owned lock/config released; no false `RUNNING` | Scenario rewritten in `analysis/23`; not executed on target; Task 123/133 used harness, not this scenario | `BLOCKED — owner authorization required` |
| C-13 | M-12 scenario 145 — `vpnmand` crash while Xray live | Under procd `respawn 3600 5 5`, start owned Xray; `kill -9` only `vpnmand`; verify old Xray survives holding inherited lock; observe procd respawn; inspect lock/PID/foreign probes, status and process list; attempt explicit recovery | Old Xray keeps lock; new `vpnmand` refuses to start a second Xray; state `DEGRADED` with ownership refusal; PID/lock/runtime not overwritten or deleted; no adoption/kill; no duplicate | Not executed; Task 123/133 did not exercise product orphan state | `BLOCKED — owner authorization required` |
| C-14 | M-12 scenarios 153–154 (preserved procd manager coverage) | 153: make `vpnmand` fail repeatedly until procd respawn limit stops it; verify Xray is not controlled by procd. 154: keep `vpnmand` alive ≥3600 s after a failure, then repeat; verify respawn counter reset | procd controls only `vpnmand`; respawn limit terminates manager rather than starting Xray; counter resets after stable period; no duplicate Xray | Rewritten/preserved in `analysis/23`; not executed in Task 140 | `BLOCKED — owner authorization required` |
| C-15 | M-10 `domain`/`suffix` semantics | No target test can decide normative semantics; owner must first choose whether `domain` and `suffix` are aliases or map to distinct Xray matchers (e.g. `full:` vs `domain:`) | Owner decision recorded before any product/test change | No product change made; ambiguity recorded in No. 12/13 and report 140 | `BLOCKED — technical prerequisite missing` (owner decision) |
| C-16 | Hysteria2 / four-protocol target tunnel (Task 134 carry-over) | On an authorized test window, import a Hysteria2 server fixture, enable and validate the generated config with the pinned target Xray, run a real tunnel with SOCKS and transfer a payload | `xray run -test` passes; real tunnel uses the expected outbound; no DIRECT fallback; data preserved | Task 134 report: host tests and pinned Xray `run -test` 9/9 pass; target execution explicitly BLOCKED in report 134 | `HOST VERIFIED ONLY`; target `BLOCKED — owner authorization required` |

## 3. Summary of target gaps

- All router-execution rows above are unexecuted in Task 140. The router was
  not contacted, started, stopped, upgraded or modified.
- The Task 140 Test Build and release APK are host/SDK artifacts only; neither
  has been installed on AX3000T in this task.
- W-15 target log rotation needs both a resolvable `logrotate` package and an
  approved standard scheduling mechanism; the SDK base feed lacks the package
  and OpenWrt `logrotate` installs no crond entry.
- M-10 requires an owner decision before a target test could verify matching
  behavior.
- Earlier target evidence in §1 stays valid only for the earlier builds it
  actually exercised; it does not close any Task 140 target row.
