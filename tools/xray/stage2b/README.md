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
takes the recovery path: this scenario's device directory, PID record and
processes are stopped through `cleanup.sh`, its units are stopped and verified,
the monitor is left running, and the exit status is non-zero. `recover TOKEN
SCENARIO PORT` runs that path explicitly.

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
outside any directory a cleanup removes: `monitor.log`, `monitor.heartbeat`,
`boot-id`, `logs/logread-*.log` and `logs/run.log`, plus `host/` with the
per-phase captures. The orchestrator copies its transcript after every phase, so
a lost device or a lost Windows process does not take the evidence with it.
