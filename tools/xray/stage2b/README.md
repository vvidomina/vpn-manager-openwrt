# Stage 2B — driving the router run

Three scripts execute the Stage 2B sequence of
`analysis/78-xray-build-integration.md` 13.5 on the device and around it. They add
no test of their own: the scenarios, ports, configs and helpers are the ones
Stage 2A produced and the owner accepted.

| Script | Runs in | Role |
|---|---|---|
| `stage2b.sh` | Windows workspace (Git Bash) | orchestrator; drives both environments, one scenario per invocation |
| `wsl-side.sh` | WSL2 | phase 0 (address, hashes, render, config tests) and phases 2/6 (server helpers, fail-closed cleanup) |
| `monitor.sh` | WSL2, as one systemd transient unit | external monitor that keeps its log on the build host |

Commands are never crossed between environments: WSL2 work goes through
`wsl.exe`, device work through the approved `ssh ax3000t` alias.

## Usage

```sh
bash tools/xray/stage2b/stage2b.sh preflight
bash tools/xray/stage2b/stage2b.sh monitor-start
bash tools/xray/stage2b/stage2b.sh run vless-reality-xhttp task78b1 18443 10801 tcp
bash tools/xray/stage2b/stage2b.sh status
bash tools/xray/stage2b/stage2b.sh monitor-stop
```

`run` executes phases 2–6 for one scenario and ends with `PASSED` only when the
data check, the device cleanup and the WSL2 cleanup all verified. Any failure
takes the recovery path (below): this scenario's device directory, PID record and
processes are stopped through `cleanup.sh`, its units are stopped and verified,
the monitor is left running, and the exit status is non-zero. `recover TOKEN
SCENARIO PORT` runs that path explicitly.

A successful run takes `sh tools/xray/stage2b/selftest.sh` with it before it is
used: the test drives this orchestrator and the monitor against stand-in `ssh`,
`scp`, `wsl.exe` and `ping` commands, a loopback listener and temporary
directories, and covers every stop condition and recovery branch described here.
It contacts no router, starts no Xray and creates no unit.

## Stop conditions and recovery

Two exit paths exist, and which one is used is decided by one flag:

* before the first temporary resource (`die`): usage errors, a stale preflight
  record, a monitor that cannot vouch for the router. Nothing to clean up, exit 1
  or 2;
* from the moment the WSL2 units are requested (`abort_run`): the single recovery
  path, exit 2 when it verified and 3 when it did not.

The monitor publishes `monitor.status` (key/value: `ts`, `state`, `reason`,
`ping_streak`, `ssh_streak`, `sample`, `sample_age`, the device fields) and the
orchestrator decides on it, not on the heartbeat — the heartbeat is written every
iteration, including the ones whose control cycle failed. A cycle is successful
only when it returned and every mandatory indicator is present, well-formed and in
its allowed set: `boot` is a boot id in UUID form, `8-4-4-4-12` hexadecimal
characters (36 characters including the hyphens),
`wan_up` is `0` or `1`, `wanping` and `dns` are `yes` or `no`. An absent, empty or
malformed value fails the cycle (`sample=failed`, the published values become `-`),
which is missing evidence, not a fault: it never raises `wan-down`, `wan-ping-failed`
or `dns-failed`. `state` is `ok` only with such a successful control cycle no older
than 90 s; `unknown` when the monitor cannot vouch for the router; `critical` once
one of these was observed and stays
latched: `icmp-loss` (3 consecutive ICMP misses), `ssh-loss` (3 consecutive failed
connects to the SSH port), `ssh-sample-failed` (2 consecutive failed cycles),
`wan-down`, `wan-ping-failed`, `dns-failed`, `reboot`. One missed ICMP reply with
the management path intact is not a stop condition; WAN, the direct ping and DNS
are reported on the first observation. `monitor-start` reports `MONITOR=STARTED`
only after such a status exists.

The orchestrator checks that status before the scenario and after every dangerous
step (device preflight, unit start, transfer, client start, data check), and it
requires an active monitor unit and no reboot sentinel.

The recovery runs three steps in a fixed order, each with its own result, and no
step can skip the next: device cleanup, WSL2 unit stop, then the report — body,
verdict, and the copy to the WSL2 diagnostics directory. The verdict is `ok` or
`incomplete:device,wsl2,diagnostics`, computed from those results. A cleanup
already attempted in the same run is not retried, so an unreachable router is
contacted once for the cleanup and once for a read-only residue probe, and the
report then states that the remote cleanup is unconfirmed. The recovery runs at
most once per invocation; `SIGINT`/`SIGTERM` take the same path.

From the moment that path is chosen, and for its whole duration, the process sets
`INT` and `TERM` to ignore — in the signal handler's first statement, in
`abort_run`, in `recover_all` and in `recover`. A repeated signal is therefore
discarded by the kernel before any handler can run: it cannot end the process
between two cleanup steps, cannot interrupt the device cleanup, the unit stop or
the diagnostics copy, and cannot start a second recovery. The run always finishes
the fixed order and exits 2 or 3.

## What the scripts deliberately do not do

- They never change router configuration, UCI, firewall, routing or DNS, and they
  never install anything: everything on the device lives in `/tmp`.
- They never stop an unidentified process: the device side is `cleanup.sh`, which
  requires the ownership marker, the kernel-resolved `exe` and the start-time
  guard; the WSL2 side verifies its own units, cgroups, ports and the
  scenario-scoped Xray identity and fails closed.
- They never continue after a failure, never retry a scenario and never start the
  next one before the previous cleanup verified.

## Two environment facts that shaped these scripts

- **WSL2 shuts the distribution down when the last session ends**, and a
  transient unit ends with it. The monitor and the helpers therefore need a live
  WSL2 session for the duration of the run (the run keeps one open).
- **The Windows working tree has CRLF**, which BusyBox `sh` rejects, and
  `wsl.exe` rewrites Unix-looking arguments. The payload is therefore staged from
  the WSL2 clone into a directory both sides can see, and every path that crosses
  the boundary is built explicitly.

## Diagnostics

Written to `/home/user/work/task78-stage2b` on the build host, outside `/tmp` and
outside any directory a cleanup removes: `monitor.log`, `monitor.status`,
`monitor.heartbeat`, `boot-id`, `REBOOT-DETECTED`, `logs/logread-*.log` and
`logs/run.log`, plus `host/` with the per-phase captures. The orchestrator copies
its transcript after every phase, so a lost device or a lost Windows process does
not take the evidence with it.

A failed run also writes `recovery.log` next to its other `.task78-2b/out`
captures and copies it to the same place: the abort reason, the monitor status and
its last control cycle, the critical events, both cleanup results, the residue
found on each side, the transcript tail and the verdict. A failed write or copy is
recorded and makes the recovery `incomplete:diagnostics`; the diagnostics are
never reported as saved when the write failed.
