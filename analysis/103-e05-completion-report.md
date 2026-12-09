# Document 103. E-05 completion report (C-1 closure, C-2 execution, C-3 integration)

**Date:** 2026-12-09.
**Task:** 103 — complete the approved E-05 milestone: close C-1, execute C-2 and
implement, build and verify C-3 on the target.
**Scope of this report:** Task 103, Task 103-Final and Task 103-Final-2 (target
execution), with the Task 103-Final-3 documentation reconciliation. It records
evidence only; the owner accepts E-05.
**Repository:** `main` after the Task 101/102 merge; work in `work`.
**Target:** Xiaomi Mi Router AX3000T, OpenWrt 25.12.6 (`r33311-981c978eff`), kernel
6.12.112, `mediatek/filogic`, `aarch64_cortex-a53`, reached only through the
approved SSH alias `ax3000t`.

This report describes what the E-05 test windows did. It is evidence, not a
normative requirement, and it does not by itself raise any status: the owner
accepts E-05.

## 1. Git consolidation (owner-authorized first step)

| Step | Result |
| --- | --- |
| Preflight | `work` = `1a95baa` (Task 102 head), `main` = `origin/main` = `24a95bb`, work 3 commits ahead, 0 behind, tree clean apart from the preserved patch |
| Preserved file | `task77-documentation-corrections.patch`, SHA-256 `a8ca9457a3ec6ceb9c20d86f85c203bdc49a4af34dc7c1babddd290b20feed6d` (unchanged before and after) |
| Merge | `git merge --no-ff work` into `main` → `4f175bb8150b3b9d32d8c7e2c9586394e42cc98d`, parents `24a95bb` and `1a95baa`; merged file `analysis/100-c1-evidence-gap-investigation.md` only |
| Push | `main` pushed and verified equal to `origin/main` |
| Branch set | old `work` deleted locally and on the remote as authorized, recreated from `main`, pushed; only `main` and `work` exist |

Task 103 work commits in `work`:

| Commit | Content |
| --- | --- |
| `0d73e081766578a8be54ea9ecd0dcfd13db0b3e0` | C-3: `Component.Start` launches the engine from the persistent configuration; four component tests |
| `bdf6c99d3824e34a1aa65909944810b479e375af` | gofmt alignment follow-up |
| `5294f213f37e8ad51aaaf2e8d90e18770b91ac9e` | Harness: one engine start path (`serve` uses the component) |
| `0704fda` | Test fixture TLS certificate lifetime corrected from 2 to 30 days (`tools/xray/render-configs.py`) |
| `5371c3b` | Task 103-Final target results, deviations and cleanup recorded |
| `2f59908` | Task 103-Final-2: L-01, L-09 and L-12 target results, C-1/C-2/C-3 reconciliation and final cleanup |
| `2250d81` | Task 103-Final-3: documentation reconciliation, historical labels and the Phase 2 exit-gate record |

## 2. C-1 — closed

### 2.1. procd identity and event semantics

| Item | Recorded value |
| --- | --- |
| Package | `procd-2026.03.13~58eb263d-r1` (+ `procd-seccomp`, `procd-ujail` of the same build) |
| Binary | `/sbin/procd`, 97 697 bytes, SHA-256 `36269ae10ae267b9753233bfecdea48bd6fed4b2f7980f722f96413bd2ca681a` |
| Event name in that binary | `strings /sbin/procd` contains `instance.start`, `instance.stop`, `instance.fail`, `instance.respawn`, `respawnlate` |
| Source of that build | `openwrt/procd` at `58eb263d`, `service/instance.c` line 882 and `service/service.c` line 1150–1153 |

Semantics confirmed from the source of the exact build: when the instance exits
without a stop request and `respawn` is armed, procd emits `instance.stop`, then
`instance.respawn`, then arms `respawn_timeout * 1000` ms; when the timeout fires,
`instance.start` is emitted for the new process. The events are object
notifications of the `service` object, received with `ubus subscribe service`.

### 2.2. Observed respawn

One `kill -KILL` of the running `vpnmand` (PID 21106), bracketed by two
`/proc/uptime` reads, captured with `ubus subscribe service`:

```
{ "instance.stop":    {"service":"vpnmanager","instance":"instance1"} }
{ "instance.respawn": {"service":"vpnmanager","instance":"instance1"} }
{ "instance.start":   {"service":"vpnmanager","instance":"instance1"} }
```

Correlation: the `ubus` instance state after the event reports
`{"running":true,"pid":21240,...,"term_timeout":20,"respawn":{"threshold":3600,"timeout":5,"retry":5}}`,
and `/proc/21240/stat` gives `PPID=1` and `comm=vpnmand` with the approved command
line. The new PID is not a PID change on its own: the event for the expected
service and instance names it, and the kernel parent of the replacement is PID 1.

### 2.3. Timing against the approved 7 s criterion

`CLK_TCK` was not assumed. `getconf` is absent on this firmware (`getconf: applet
not found`), so the tick rate was measured on the device from two kernel start
times 10.01 s apart: `H_est = (128884599 − 128883598) / (1288845.99 − 1288835.98)
= 100.0000`. This agrees with the `USER_HZ` of the arm64 ABI quoted in
`analysis/100` §5.2.

| Term | Value |
| --- | --- |
| `u_0`, `u_1` (uptime before/after the `kill(2)` call) | 1288847.06, 1288847.06 |
| `kill` exit status | 0 |
| `q` (replacement start time, field 22) | 128885206 ticks |
| `q/H` | 1288852.06 s |
| `q_u` (uptime quantum) | 0.01 s |
| `q_s` (tick quantum, `1/H`) | 0.01 s |

```
lower = q/H − u_1 − q_u = 1288852.06 − 1288847.06 − 0.01 = 4.99 s
upper = q/H + q_s − u_0 = 1288852.06 + 0.01 − 1288847.06 = 5.01 s
```

The measured interval for `Δ_submit` (successful return of `kill(2)` to
replacement start) is **4.99 s … 5.01 s**; the upper bound 5.01 s is below the
approved 7 s. The nominal difference of the two printed numbers is 5.00 s, which
is what the configured `respawn … timeout 5` predicts.

A second, independent observation in the same window (before the corrected event
subscriber was used) gave `u_0 = u_1 = 1288476.36`, `q = 128848137`, i.e.
`lower = 5.00 s`, `upper = 5.02 s`. Both observations are consistent.

### 2.4. C-1 criteria

| Criterion | Result | Evidence |
| --- | --- | --- |
| Exactly one `vpnmanager` instance with the approved command, no Xray service object | PASS | `T1/service-before.json` (empty), `T1/service-after.json`, `C2c/no-xray-service.txt` = 0 |
| No Xray process or child of `vpnmand` before and after the forced kill | PASS | `T1/xray.txt`, `T3b/calm-xray.txt`, 60 samples `xray_count=0` |
| `start`, `status`, `running`, `stop`, `start`, `restart` behave as specified | PASS | `T2/*`; `stop_rc=0`, no `vpnmand`, lock free (`lockprobe_rc=0`), one PID after each start |
| Respawn attributed to procd and within the approved 7 s | PASS | §2.2 and §2.3 |
| One instance at every sample | PASS | `T3b/samples.txt`: 0 before, exactly 1 in samples 5–59 |
| One forced kill only per observation; no second kill in the accepted record | PASS | `T3b/killed_pid.txt`, one `kill -KILL` |

**C-1 is closed as PASS under the owner-approved evidence rules**
(`ubus instance.respawn`, 7 s threshold, Task 102 interval). The Task 94
`logread` requirement recorded in `analysis/93` §7 T3 is superseded by that
decision and is not used here.

### 2.5. Two observations, honestly stated

The first forced kill (T3) was captured with `ubus listen`, which receives object
add/remove events but not the `service` object notifications; it produced the
process, `ubus` and timing evidence but no procd event. The subscriber method was
then verified against `restart` and a second forced kill (T3b) produced the
complete event chain above. Two kills were therefore performed in this window
instead of the one the Task 93 plan expected. The second kill is the accepted
evidence; the first is reported, not discarded.

`/proc/<pid>/task/<tid>/children` does not exist on this firmware
(`cat` returns `No such file or directory`; the kernel is built without
`CONFIG_PROC_CHILDREN`). The children-file step of the old criterion therefore
cannot be satisfied here. Parentage is proven instead by field 4 of
`/proc/<xray_pid>/stat` and by a full `/proc/*/comm` scan.

## 3. C-2 — executed on the target

C-2 exercises the real `ProcessManager` through the `vpmtestctl` harness; no
product code path is claimed.

| Case | Command | Result |
| --- | --- | --- |
| Start/stop | `vpmtestctl once` | exit 0, child started and stopped, no residue |
| Repeated cycles | `vpmtestctl cycle --count 3` | 3 PIDs, `residue 0`, exit 0. **Historical Task 103 result; superseded by §5.5, which ran 20 cycles** |
| Lock free before/after | `vpmtestctl lockprobe` | exit 0 |
| L-07 unrelated lock holder | `lockprobe --hold 8s` + `once` | `VM_ERR_CONFLICT … lock_held`, exit 3, no child created |
| L-06 foreign Xray without the lock | manual `/usr/bin/xray run` + `once` | `orphan_xray` names the PID, exit 3, foreign process untouched |
| D-16 through the harness | `serve`, then SIGKILL of the child | events `child-exit` with `unexpected:true`, state `DEGRADED`, reason `DEGRADED/ENGINE_DOWN`, no restart, `serve` exits 0 on SIGTERM |
| Lock held while the engine runs | `lockprobe` | exit 1, `resource temporarily unavailable` |
| Package-level `/proc` tests (L-08/L-10 fallback) | cross-compiled `xray.test` | 27 PASS, 2 SKIP, 2 non-pass (see §6) |

The three-cycle row is the historical Task 103 result and is kept unchanged. It is
**not** the final L-12 result: §5.5 is authoritative and records `cycle --count
20`, exit 0, 20 PIDs, `residue 0`, a free lock, and no PID file, runtime
configuration or listener.

## 4. C-3 — implemented and verified on the target

### 4.1. Implementation

`internal/xray/process.go`: `Component.Start` keeps the ownership probe (paths,
lock, foreign process), then reads `DefaultConfigPath`
(`/etc/vpnmanager/xray/config.json`, Q-3) and calls `ProcessManager.Start` with
that body. There is no second launcher, no new daemon, timer or manager, and no
generated configuration: the file is read, never written, and generation plus
`xray run -test` validation stay in the configuration phase. An absent file is
not an error (the daemon stays ready, the engine stays stopped); an unreadable or
empty file and a child that exits inside the startup window are reported as start
failures; `Stop` and D-16 behaviour are unchanged.

`cmd/vpmtestctl`: `serve` used to call `c.Start` and `m.Start`; with the component
now starting the engine that became a conflict, so `serve` starts through the
component and reads the child from `Status`. The manager also receives
`--config` as its `ConfigPath`.

### 4.2. Host tests

`go test ./...` in WSL2 Ubuntu 24.04 at `5294f21`: all packages `ok`.
`sh tools/test-lifecycle.sh`: `RESULT pass=331 fail=0 blocked=0`.
New component tests, all PASS: start from the persistent configuration;
no configuration means no start and no failure; start failure is reported and
leaves no lock or runtime file; unexpected exit publishes `DEGRADED/ENGINE_DOWN`,
does not restart, and only an explicit start recovers; shutdown stops the child.

### 4.3. Target verification

Build `e05-task103-r2`, `SOURCE_COMMIT=5294f213f37e8ad51aaaf2e8d90e18770b91ac9e`,
`GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`, built in WSL2 with the pinned Xray:

| Artifact | Bytes | SHA-256 |
| --- | ---: | --- |
| `vpnmand` | 3 604 640 | `3716e1f1529265f63fdd0884bf4ecac1b1ac8e5aee94dcab0919b8a86fc6b51c` |
| `vpmtestctl` | 3 211 424 | `434b5058780180e1a8cdb56a8e5db991ae8ab82a90719963987c86d0c18e203e` |
| `xray` | 30 015 648 | `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |
| `BUILD` | 171 | `f4c15bfaf716c22f4dbc844caa36a7369123d47df5773e1063f4429fe9dfb7c7` |
| `install-manifest.txt` | 1 456 | `4816518d9954a701dbe6722a8bcee814c129441a95eecfe13453073861d0d78e` |
| `xray.test` (not installed) | 5 594 137 | `49a63f16d8135871fd3a13364f55123fed56618044e3926db0e764634246a5ad` |

Observed with the engine configuration present:

| Check | Result |
| --- | --- |
| Engine launched by the daemon | `vpnmand` PID 23814, `/usr/bin/xray` PID 23846 |
| Parent | `/proc/23846/stat` field 4 = 23814 (the `vpnmand` PID), `exe` → `/usr/bin/xray` |
| Launcher command | `/usr/bin/xray run -config /tmp/vpnmanager/.xray-<random>.json` |
| Inherited lock | `/proc/23846/fd/3 -> /var/run/vpn-manager/xray.lock` |
| Singleton | independent `lockprobe` exit 1 while running, exit 0 after stop |
| Unexpected exit | SIGKILL of the child: daemon alive, log `xray exited unexpectedly; no automatic restart`, state `DEGRADED`, reason `DEGRADED/ENGINE_DOWN: … exit code 137`; 30 s of samples with no restart |
| Explicit recovery | `service restart` → new `vpnmand` and new `xray` child |
| Shutdown | `service stop` → no `vpnmand`, no `xray`, lock free |

No configuration present (C-1 run): the daemon logs `engine configuration is
absent: xray is not started` and stays healthy with no child. This is the
documented behaviour of the absent-file branch.

## 5. E-05 status

| Row | Result | Note |
| --- | --- | --- |
| E05-O-01 ARM64 execution | PASS | `aarch64`; `vpnmand 0.2.0-r3`, `vpmtestctl 0.2.0-testbuild`, `Xray 26.11.9`, all execute |
| E05-O-02 `/proc` inspection | PASS | start time parses for self and for Xray; `exe` and NUL `cmdline` as expected; L-06 refusal named the live PID |
| E05-O-03 BusyBox/musl compatibility | PASS | no missing library or applet; static binaries |
| E05-O-04 `flock` and inherited descriptor | PASS | descriptor in the Xray process, external probe fails while running, succeeds after exit; `/proc/locks` not used as proof |
| E05-O-05 ownership and parent/child | PASS | PPID equals the `vpnmand` PID, `exe` is the packaged Xray |
| E05-O-06 procd controls only `vpnmand` | PASS | one instance, approved command, no Xray service object, no Xray init script |
| E05-O-07 run 1 (procd) | PASS | no Xray child before or after the kill; procd respawns `vpnmand` only |
| E05-O-07 run 2 (manager, harness) | PASS | `DEGRADED/ENGINE_DOWN`, no restart |
| E05-O-07 product variant | PASS (new) | daemon owns the child; unexpected exit degrades without restart |
| E05-O-08 procd lifecycle | PASS | stop in 0.05 s (limit 20 s), one instance after start/restart, respawn upper bound 5.01 s (limit 7 s) |
| E05-O-09 runtime paths and permissions | PASS | `0700` directories, `0600` lock/PID/runtime config, runtime config absent after stop |
| E05-O-10 persistent Xray configuration | PASS with changed expectation | the only Xray configuration under `/etc` is the approved `/etc/vpnmanager/xray/config.json` `0600`; no `/etc/xray`, no init script; nothing new under `/etc` appeared during a start |
| E05-O-11 router network availability | PASS | three samples (before/during/after): ping 3/3, DNS through `127.0.0.1` answers, `https://www.gstatic.com/generate_204` returns **204**; route and resolver unchanged (§5.3) |
| E05-O-12 no bypass launch path | PASS | no Xray script, rc.d link, cron entry or launcher grep match |

### 5.1. Pre-flight rows (PF-01…PF-08)

| Row | Result | Evidence in this window |
| --- | --- | --- |
| E05-PF-01 baseline | PASS | captured 2026-12-09T06:25:07Z: `boot_id=31cbfd90-db27-4603-a4d3-a26342d1db37`, AX3000T / 25.12.6 / kernel 6.12.112, empty process inventory, no `/etc/vpnmanager`, `/usr/sbin/vpnmand`, `/usr/bin/xray`, `/etc/init.d/vpnmanager` or `/var/run/vpn-manager`, full `nft`/`route`/`rule`/`resolv`/`service list` text, `/tmp` 80.7 MB free, `/overlay` 54.4 MB free |
| E05-PF-02 tool inventory | PASS | every tool this window used worked on the target: `curl`, `sha256sum`, `tar`, `nft`, `netstat`, `ping`, `nslookup`, `time`, `pidof`, `df`; no missing-applet or syntax error appeared in any run |
| E05-PF-03 artifact identity | PASS | `xray` `1d2987a9…a54ca` (equals the frozen expectation), `vpnmand` `3716e1f1…fc6b51c`, `vpmtestctl` `434b5058…18e203e`, payload `12d9e67b…e0f92` / 1 048 576 B; the installer logged all ten targets with their digests |
| E05-PF-04 absence of engine and lock | PASS | no `xray` and no `vpnmand` in the pre-install inventory; `lockprobe` free after every one of the seven stops |
| E05-PF-05 service and package inventory | PASS | no `vpnmanager` service instance, no `vpnmand`, no `xray`, no rc.d link, `/usr/bin/xray` absent before install; the only tunnel interface was `pppoe-wan` |
| E05-PF-06 installation | PASS | `e05-task103-r3` from `7504b47`, `install_rc=0`, `status: installed`, ten files, no autostart, service not started by the installer |
| E05-PF-07 WSL2 helper | PASS | `preflight`: `SERVER_ADDR=192.168.1.132`, 23 configs PASS, payload SHA-256 `12d9e67b…e0f92` / 1 048 576 B, ARM64 and AMD64 Xray present, no scenario unit or port active; reachability proven at the transport layer by seven transfers of 1 MiB each (§5.2). ICMP echo to the helper address is blocked by the host firewall and is recorded as T103-10, not as a product result |
| E05-PF-08 monitor | PASS | `task78-2b-monitor.service` active; `monitor.status` `state=ok`, `reason=none`, `sample=ok`, `boot=31cbfd90-db27-4603-a4d3-a26342d1db37` (no reboot sentinel) |

### 5.2. Protocol and transport rows (P-01…P-07)

Every row ran through the **product** path, not a direct Xray invocation: the
device wrote the client configuration to `/etc/vpnmanager/xray/config.json`, then
`/etc/init.d/vpnmanager start` → `vpnmand` → `Component.Start()` →
`ProcessManager.Start()` → `xray`. The check was
`curl --socks5-hostname 127.0.0.1:<socks> http://127.0.0.1:19090/payload.bin`
against the WSL2 helper, followed by `service stop` and a residue check.

| Row | Scenario | SOCKS | HTTP | Bytes | SHA-256 | Xray PPID | Stop | Residue |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| P-01 | VLESS + REALITY + XHTTP | 10801 | 200 | 1 048 576 | match | `vpnmand` | rc 0 | none |
| P-02 | VLESS + REALITY + TCP + Vision | 10802 | 200 | 1 048 576 | match | `vpnmand` | rc 0 | none |
| P-03 | VLESS + TLS + XHTTP | 10803 | 200 | 1 048 576 | match | `vpnmand` | rc 0 | none |
| P-04 | VLESS + gRPC + TLS | 10804 | 200 | 1 048 576 | match | `vpnmand` | rc 0 | none |
| P-05 | VMess + WebSocket + TLS | 10805 | 200 | 1 048 576 | match | `vpnmand` | rc 0 | none |
| P-06 | Trojan + TLS | 10806 | 200 | 1 048 576 | match | `vpnmand` | rc 0 | none |
| P-07 | Hysteria2 + QUIC (UDP peer 18449) | 10807 | 200 | 1 048 576 | match | `vpnmand` | rc 0 | none |

"Residue none" means, for each row: `pidof xray` and `pidof vpnmand` empty after
the stop, `lockprobe` exit 0, and no `/tmp/vpnmanager/.xray-*.json`. The measured
stop duration on an instrumented run was **0.06 s** (limit 15 s). Each row's
client-config SHA-256 is recorded in its evidence file; the payload digest equals
the PF-07 value in all seven.

The fixtures were re-rendered from `0704fda` before these runs (T103-9). The
earlier attempt in this window failed P-03 and P-04 with `curl` exit 56 while the
tunnel was healthy; the cause was the fixture certificate, not the product.

### 5.3. O-11 network availability

Three samples, each with the same commands: **before** (service stopped),
**during** (service running with the P-01 configuration, `vpnmand=1 xray=1`) and
**after** (stopped, `0/0`).

| Sample | ping 1.1.1.1 | resolver `127.0.0.1` | `generate_204` | `openwrt.org` |
| --- | --- | --- | --- | --- |
| before | 3/3, 11.3 ms avg | answers | **204** | 301 |
| during | 3/3, 11.2 ms avg | answers | **204** | 301 |
| after | 3/3, 10.5 ms avg | answers | **204** | 301 |

`ip route` and `/etc/resolv.conf` are identical in all three samples. The
criterion asks for an HTTPS **204** check; `https://www.openwrt.org/` answers
**301** and is a redirect, so it is recorded as a control and is **not** accepted
as 204 evidence. `https://www.gstatic.com/generate_204` is the endpoint that
satisfies the criterion, and it did so at every sample. No owner decision is
needed: the earlier 301 came from an endpoint that does not return 204, not from
a criterion that cannot be met.

### 5.4. Audit of the row set

The plan defines 44 row IDs: L-01…L-12, O-01…O-12, P-01…P-07, PF-01…PF-08 and
RB-01…RB-05. This window executed PF-01…PF-08, P-01…P-07, O-11 and RB-01…RB-05;
O-01…O-10 and O-12 keep the results in the table above; L-02…L-08 and L-10…L-11
keep theirs in `analysis/79`, `analysis/82` and §3 of this report.

Task 103-Final left three rows with a **recorded deviation** rather than a target
result. **Task 103-Final-2 executed all three on the target**, so no deviation
remains:

| Row | Task 103-Final deviation | Task 103-Final-2 result |
| --- | --- | --- |
| L-01 startup-window exit | host tests only | **PASS on target** (§5.5) |
| L-09 launch failure releases the lock | host tests only | **PASS on target** (§5.5) |
| L-12 repeated cycles | `cycle --count 3` | **PASS on target, 20 cycles** (§5.5) |

These were the only rows without a target-level result. They are harness-lifecycle
rows; none of them touches the product start path that C-3 added.

**E-05 is therefore executed on every mandatory row with no remaining deviation,
and it is ready for owner acceptance.** Phase 2 is not marked complete here: that
is a programme decision that needs the owner's acceptance of this report, and
this task does not make it on the owner's behalf.

### 5.5. L-01, L-09 and L-12 on the target (Task 103-Final-2)

Executed 2026-12-09 between 07:16:36Z and 07:18:17Z on the same AX3000T
(`boot_id=31cbfd90-db27-4603-a4d3-a26342d1db37`). No product service was
installed or started: these are harness-level C-2 rows. The harness was the
`7504b47` build, `vpmtestctl` 3 211 424 B SHA-256
`434b5058780180e1a8cdb56a8e5db991ae8ab82a90719963987c86d0c18e203e`; the engine was
the pinned Xray 30 015 648 B SHA-256
`1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`; the
configuration was the P-01 client file, SHA-256 `5863a2c2…` (874 B). Runtime
directory `/tmp/vpnmanager`, lock `/var/run/vpn-manager/xray.lock`, PID file
`/var/run/vpn-manager/xray.pid`; all three paths were absent before the run.

| Row | Procedure | Observed result | Verdict |
| --- | --- | --- | --- |
| L-01a | `once` with an executable shell script that exits 1, `--startup-wait 2s` | exit 3; `VM_ERR_INTERNAL: xray.start: xray (pid 28768) exited during startup with code 1`; state `{"running":false,"state":"START_FAILED"}`; no PID file; `lockprobe` exit 0; 0 runtime configurations | PASS |
| L-01b | `once` with the real Xray and an invalid JSON configuration | exit 3; Xray exit code 23; `VM_ERR_INTERNAL: xray.start: xray (pid 28791) exited during startup with code 23`; state `START_FAILED`; no PID file; lock free; 0 runtime configurations | PASS |
| L-09 | `once` with an executable non-program (`exec format error`); one unrelated `.json` kept in the runtime directory | exit 3; `VM_ERR_INTERNAL: fork/exec /tmp/e05-task103g/badxray: exec format error`; no child; no PID file; lock free; the attempt's `.xray-*.json` gone; `unrelated.json` SHA-256 `a4072c85…` unchanged before and after | PASS |
| L-12 | `cycle --count 20` with the real configuration, then 12 samples over 60 s | exit 0; 20 PIDs (28853…28994); `residue 0`; lock free; no PID file; no `.xray-*.json`; no listener on 10801; every sample `xray=0`, `vpnmand=0`, `socks10801=0`; available memory 54 932 kB before and 62 776 kB after; process count 102 before and 102 after | PASS |

Evidence: `evidence/L01L09L12/` in the task evidence folder — `preflight.txt`,
`l01a*.txt`, `l01b*.txt`, `l09*.txt`, `l12.txt`, `l12-samples.txt`,
`post-state.txt`, `cleanup.txt`, `nft-before.txt`, `nft-after.txt`,
`net-before.txt`, `net-after.txt`. The raw files are the evidence of record; the
folder is outside the repository because it holds test-generated secrets in the
client configuration.

## 6. Findings

| ID | Class | Finding | Action |
| --- | --- | --- | --- |
| T103-1 | Critical (fixed) | The product path never started Xray (B-2) | C-3 implemented; target-verified |
| T103-2 | Major (fixed) | `serve` double-started the engine after C-3 and exited with `CONFLICT` | Harness uses the component start path |
| T103-3 | Major | `/proc/<pid>/task/<tid>/children` is absent on this firmware; the old criterion step cannot be satisfied | Parentage proven by field 4 PPID and a `/proc` scan; `analysis/93` amended |
| T103-4 | Minor | `getconf` and fractional `sleep` are absent on the target | `H` measured on the device instead of assumed; one package test (`delay` fixture) cannot run there and passes on the host |
| T103-5 | Minor | `TestNoLaunchPathBypassesTheLauncher` needs the source tree | Host-only test; not applicable on the target |
| T103-6 | Minor | First failed install attempt filled `/tmp` (ENOSPC) while the frozen Task 90 bundle was still cached | Fitted the window to the 116 MB tmpfs; the frozen bundle was left untouched |
| T103-7 | Minor | The daemon's `runtime.json` snapshot is written at start only, so a later DEGRADED state is visible in the log but not in that file | Recorded; the log line is the evidence; a live state read is out of scope here |
| T103-8 | Minor | Russian log messages in `cmd/vpnmand` (T95-6) remain | Unchanged, still a separate follow-up |
| T103-9 | Major (fixed) | The fixture TLS certificate was rendered with `-days 2`, so P-03 and P-04 failed three days later with `curl` exit 56 while the tunnel itself was healthy | `tools/xray/render-configs.py` now uses 30 days (`0704fda`); fixtures re-rendered; all seven scenarios re-run and passing |
| T103-10 | Minor | ICMP echo from the router to the WSL2 helper address `192.168.1.132` is blocked by the host firewall (100 % loss), although TCP to the scenario port works | PF-07's "reachable" is proven at the transport layer by seven 1 MiB transfers; no firewall, route or DNS change was made to obtain it |
| T103-11 | Minor | `tools/test-remove.sh` refused with "manifest absent" because `/etc/vpnmanager-test/manifest.json` was already gone, so it removed nothing | The two test directories it would have removed (`/usr/libexec/vpnmanager`, `/usr/share/vpnmanager`) were removed by exact path and the removal is recorded in §7 |
| T103-12 | Minor (closed) | L-01, L-09 and L-12 had no target result after Task 103-Final | Executed on the target in Task 103-Final-2; all three PASS (§5.5); no product defect found |

## 7. Cleanup and rollback

`service stop` (measured 0.06 s); `tools/test-remove.sh` refused because the
manifest was already absent (T103-11), so `/usr/libexec/vpnmanager` and
`/usr/share/vpnmanager` were removed by exact path; `/etc/vpnmanager`,
`/tmp/vpnmanager`, `/var/log/vpnmanager` and `/var/run/vpn-manager` removed;
`/tmp/e05-task103f` removed; the WSL2 helper and monitor stopped with
`WSL_CLEANUP=OK` for every token.

Task 103-Final-2 cleanup (2026-12-09T07:19:16Z): the harness was not running;
`/var/run/vpn-manager/xray.lock` was the only test-created file left, and it was
removed by exact path; `/tmp/vpnmanager` and `/var/run/vpn-manager` were empty and
were removed with `rmdir`; `/tmp/e05-task103g` was removed. After cleanup:
`boot_id` unchanged, `xray_pids=0`, `vpnmand_pids=0`, `/tmp/vpnmanager`,
`/var/run/vpn-manager`, `/etc/vpnmanager` and `/tmp/e05-task103g` all absent,
`/tmp` 82 544 kB free. `nft list ruleset` with counters normalised is
byte-identical to the capture taken before the run (157 lines, SHA-256
`e42adcd1…`), and `ip route`/`ip rule`/`resolv.conf` are identical.

Final capture of Task 103-Final (2026-12-09T06:45:26Z): `boot_id` unchanged
(`31cbfd90-db27-4603-a4d3-a26342d1db37`), no `vpnmand`, no `xray`, every test path
absent, `/tmp` 82.5 MB free, `ubus call service list '{"name":"vpnmanager"}'`
empty. The `nft` ruleset with packet counters normalised is **byte-identical** to
the baseline (`f80a9955…`, 157 lines, empty `diff`), and `ip route` is identical.
Only the counters themselves differ, as expected from the traffic this window
carried.

## 8. Status boundaries

- No APK, no package operation, no UCI write, no firewall, routing or DNS change,
  no reboot, no autostart, no `--all` removal.
- The seven protocol rows ran with the product path and a real transfer; the
  claim is limited to those seven configurations and to the WSL2 helper as the
  peer. No other protocol was added or tested.
- No ICMP reachability of the WSL2 helper is claimed (T103-10).
- Phase 2 is not marked complete by this task. All mandatory E-05 rows now have a
  target result with no deviation; acceptance and the Phase 2 decision remain the
  owner's.
- The changes are in `work` only; nothing was merged into `main` in this task.
