# Document 103. E-05 completion report (C-1 closure, C-2 execution, C-3 integration)

**Date:** 2026-12-09.
**Task:** 103 — complete the approved E-05 milestone: close C-1, execute C-2 and
implement, build and verify C-3 on the target.
**Repository:** `main` after the Task 101/102 merge; work in `work`.
**Target:** Xiaomi Mi Router AX3000T, OpenWrt 25.12.6 (`r33311-981c978eff`), kernel
6.12.112, `mediatek/filogic`, `aarch64_cortex-a53`, reached only through the
approved SSH alias `ax3000t`.

This report describes what one test window did. It is evidence, not a normative
requirement, and it does not by itself raise any status: the owner accepts E-05.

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

One `kill -KILL` of the running `vpnmand` (PID 21240 window), bracketed by two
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
| Repeated cycles | `vpmtestctl cycle --count 3` | 3 PIDs, `residue 0`, exit 0 |
| Lock free before/after | `vpmtestctl lockprobe` | exit 0 |
| L-07 unrelated lock holder | `lockprobe --hold 8s` + `once` | `VM_ERR_CONFLICT … lock_held`, exit 3, no child created |
| L-06 foreign Xray without the lock | manual `/usr/bin/xray run` + `once` | `orphan_xray` names the PID, exit 3, foreign process untouched |
| D-16 through the harness | `serve`, then SIGKILL of the child | events `child-exit` with `unexpected:true`, state `DEGRADED`, reason `DEGRADED/ENGINE_DOWN`, no restart, `serve` exits 0 on SIGTERM |
| Lock held while the engine runs | `lockprobe` | exit 1, `resource temporarily unavailable` |
| Package-level `/proc` tests (L-08/L-10 fallback) | cross-compiled `xray.test` | 27 PASS, 2 SKIP, 2 non-pass (see §6) |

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
| E05-O-11 router network availability | PASS | ping 3/3, DNS through `127.0.0.1` resolves, HTTPS reachable (`301` from `www.openwrt.org`, not a 204) |
| E05-O-12 no bypass launch path | PASS | no Xray script, rc.d link, cron entry or launcher grep match |

PF-06 used `tools/test-install.sh` with `VPNM_TEST_SRC` and `VPNM_TEST_HELPER`;
the manifest reached `status: installed` for `e05-task103-r2`. Protocol and
transport tests (the seven rows of `analysis/80` §3) were **not** run: they need a
subscription and a working outbound, and they are outside the C-1/C-2/C-3 scope of
this task.

**E-05 is therefore satisfied on every criterion that this window covers, and it
is ready for owner acceptance.** It is not "verified on target router" for the
protocol rows, which remained out of scope.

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

## 7. Cleanup and rollback

`service stop`; `tools/test-remove.sh` in ordinary mode (exit 0); removal of
`/etc/vpnmanager/xray/config.json` and exactly the Bootstrap files this window
created; removal of `/tmp/vpnmanager`, `/var/log/vpnmanager` and
`/var/run/vpn-manager` (all absent in the baseline and created by this run).

Post-capture differs from the baseline in packet counters of two LAN `accept`
rules only; the rule structure, `ip route`, `ip rule`, `/etc/resolv.conf`,
`boot_id` and the `ubus` service list are identical. No `vpnmand`, no `xray`, no
lock, no rc.d link. The frozen `/tmp/e05-pf03-3fde361` bundle was not modified.

## 8. Status boundaries

- No APK, no package operation, no UCI write, no firewall, routing or DNS change,
  no reboot, no autostart, no `--all` removal.
- The protocol and transport rows of E-05 did not run; no traffic claim is made.
- The changes are in `work` only; nothing was merged into `main` in this task.
