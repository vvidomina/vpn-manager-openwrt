# C-1 evidence gap investigation (Task 100)

**Date:** 2026-12-09.
**Task:** 100 — static investigation of the two C-1 evidence gaps found by the Task 95
audit: the missing procd respawn `logread` record and the respawn timing criterion.
**Branch:** `work` (recreated from `main` after the accepted Task 99 merge).
**Base:** `24a95bb9f9b650e6aa694e358a43bd6062b3fd9d` (`main`, Task 99 merge).

**Status of C-1: EXECUTED, NOT ACCEPTED. Status of E-05: BLOCKED.** This document
changes neither status. It records why the two gaps exist, separates what is proven
from what is assumed, and proposes the smallest verification that would close them.

## 1. Scope and non-actions

| In scope | Out of scope |
| --- | --- |
| Reading the normative criteria, the Task 93/94/95 records and the Task 94 captures | Any router connection or command |
| Reading the procd source for instance exit and respawn handling | Installation, removal, service or package action |
| Re-deriving the Task 94 timing measurement from the recorded numbers | A C-1 rerun, C-2 or C-3 |
| Reviewing the Task 95/96 rollback-tooling fix from source and tests | Code changes, acceptance changes, plan revisions |

No router was contacted. No artifact was built, transferred or executed. No repository
code or test was changed. Only this report was added.

## 2. Versions and source references

### 2.1. Target

| Item | Value | Source of the value |
| --- | --- | --- |
| Device | Xiaomi Mi Router AX3000T | `analysis/88` §1, `analysis/90` §3 |
| Firmware | OpenWrt 25.12.6, `DISTRIB_REVISION=r33311-981c978eff` | `analysis/94` §3, `analysis/88` §1 |
| Kernel | 6.12.112 | `analysis/80` header |
| Architecture | `aarch64_cortex-a53`, `mediatek/filogic` | `analysis/80` header |
| `boot_id` during the window | `31cbfd90-db27-4603-a4d3-a26342d1db37` | `analysis/94` §3 |

**The exact procd package revision on the target is not recorded anywhere in the
repository.** No task captured `apk info -v procd`, the package control file, or the
`/sbin/procd` binary hash. This is a real evidence gap and it bounds every claim below:
the source behaviour is established for named upstream revisions, not proven for the
target binary.

### 2.2. procd source examined

| Revision | File | Relevant content |
| --- | --- | --- |
| `2db836553e8fc318143b38dbc6e12b8625cf5c33` | `service/instance.c` | `instance_exit()` logs with `DEBUG(2, "Instance %s::%s exit with error code %d after %ld seconds\n", …)`; the respawn branch only adjusts `respawn_count` and arms `uloop_timeout_set(&in->timeout, in->respawn_timeout * 1000)`, and the only unconditional `LOG()` line is the crash-loop message |
| `58eb263d` (short SHA as published) | `service/instance.c` | same structure with `P_DEBUG(2, …)`; respawn scheduling is followed by `service_event_instance_exit("instance.respawn", …)` or `service_event("instance.stop", …)`, an ubus notification |
| `66d3d15c27e258fe51ef27267a1ddb004137dd65` | `instance.c` | `DEBUG(1, "Started instance %s::%s\n")` and `DEBUG(1, "Instance %s::%s exit with error code %d after %ld seconds\n")`; respawn branch identical in shape |
| `master` | `service/instance.c` | `instance_respawn_schedule()` sends `service_event_instance_exit("instance.respawn", …)` and, when retries are exhausted, `LOG("Instance %s::%s s in a crash loop %d crashes, %ld seconds since last crash\n")` |
| `master` | `log.h` | `#define DEBUG(level, fmt, …) do { if (debug >= level) { ulog(LOG_NOTICE, …); } } while (0)`; `P_DEBUG` behaves the same unless udebug is enabled; `#define LOG ULOG_INFO` |
| `master` | `procd.c` | `unsigned int debug;` is zero unless `DBGLVL` is set or `-d <level>` is given; `ulog_open(ulog_channels, LOG_DAEMON, "procd")` with `ulog_channels = ULOG_KMSG` by default |

## 3. Normative criteria and their locations

| Criterion | Wording | Location |
| --- | --- | --- |
| Respawn observation | “a new `vpnmand` PID within 5 s, exactly one `vpnmanager` instance at every sample, **`logread` showing the procd respawn**, and no Xray process or Xray child at any sample” | `analysis/93` §7, T3 |
| C-1 acceptance | “`kill -KILL <vpnmand_pid>` is followed by a procd respawn within 5 s, still exactly one instance, still no Xray child” | `analysis/93` §1, criterion 4 |
| O-07/O-08 | “`logread` for 60 s”, “procd respawns `vpnmand` only”, `respawn 3600 5 5`, `term_timeout 20` | `analysis/80` §11 |
| Service policy | `procd_set_param respawn 3600 5 5`, `procd_set_param term_timeout 20` | `files/init.d/vpnmanager` (in `main`) |

The word `logread` is load-bearing in `analysis/93` §7: the plan uses it to attribute
the new process to procd rather than inferring attribution from process identity.

## 4. Gap A — why the required `logread` record is absent

### 4.1. What procd does on instance exit (source-derived)

1. `instance_exit()` computes the runtime and emits the exit line through `DEBUG(1)` or
   `DEBUG(2)`. `DEBUG` prints only when the process-wide `debug` variable is at least the
   requested level, and `debug` is zero unless `procd` was started with `-d` or with
   `DBGLVL` in its environment.
2. The respawn decision changes counters and arms a timeout. There is no `LOG()` call on
   the normal respawn path; the observable event is the ubus notification
   `instance.respawn` (newer revisions) or the `instance.stop` event, which carries
   `service`, `instance`, `pid`, `exit_code`, `respawn_count` and `next_restart`.
3. The only unconditional `LOG()` line in the respawn area is
   “Instance … s in a crash loop …”. It requires `respawn_count > respawn_retry`, i.e.
   the sixth fast failure. One deliberate kill cannot reach it.
4. procd opens ulog with `ULOG_KMSG`, so even an emitted line goes to the kernel log
   first; it reaches `logread` only through logd's kernel-log ingestion.

### 4.2. Application to the Task 94 window

- Service definition: `respawn 3600 5 5`, `term_timeout 20`, `USE_PROCD=1`, one instance.
- One `kill -KILL` was issued (`T3/kill-at.txt`: `kill_rc=0`).
- Runtime of the killed instance was far below the 3600 s threshold, so
  `respawn_count` became 1, which is not greater than `retry = 5`.
- Therefore no `LOG()` line was produced, and the `DEBUG` exit line required a verbosity
  that the stock procd does not run with.
- The captures agree exactly: `T3/logread-procd.txt` is 0 bytes, and
  `T3/logread-window.txt` (07:28:55 – 07:31:17) contains dropbear, `vpnmand[15153]` and
  hostapd lines only — no procd line at all, not even at start.

### 4.3. Classification

| Statement | Classification |
| --- | --- |
| procd logs the instance exit only through a debug-level macro gated by its `debug` variable | **Confirmed from source** for the four revisions in §2.2 |
| procd emits a ubus notification, not a syslog line, when it schedules a respawn | **Confirmed from source** for the revisions that contain `service_event_instance_exit` / `service_event` |
| The crash-loop line is the only unconditional log message on the failure path | **Confirmed from source** |
| Stock OpenWrt runs procd without `-d`, so the exit line is not printed | **Documented and source-indicated**; the exact default command line of `/etc/init.d/procd` on 25.12.6 was not captured |
| The Task 94 window produced no procd log line | **Demonstrated on the target** by the two captures |
| No procd log line exists for a *normal* respawn on the exact target build | **Not proven for the target binary** — the package revision is unknown (§2.1) |

### 4.4. Why the evidence was missed

Not timing, not buffer retention, not filtering. The capture method was adequate and
broad: the full `logread` window for the interval was retained and `logread -e procd`
was run as a dedicated capture. The record is absent because **the expected message does
not exist at the default verbosity**: the criterion asked for an artefact that this
manager does not produce for a single respawn. The Task 93 expectation was written from
the intent (“show that procd did it”) without confirming against the procd source that a
`logread` line is the artefact that mechanism produces.

## 5. Gap B — the timing criterion

### 5.1. The two events the criterion needs

| Event | Meaning | What Task 94 recorded |
| --- | --- | --- |
| Start | the return of the `kill(2)` call with status 0: the instant the signal was **submitted**, not the instant it was delivered and not the instant the old process exited | `T3/kill-at.txt`: wall clock `2026-12-08T04:28:55Z`, resolution 1 s; `T3/timeline.txt` sample 0 `uptime=1198733.48` read **after** the kill |
| End | the instant the replacement process started | `T3/starttime.txt`: `/proc/15153/stat` field 22 = `119873848` ticks at `CLK_TCK=100` → `1198738.480` s after boot; the value is quantized to one tick (see section 5.2) |

### 5.2. Clock properties and what the numbers prove

Both quantities in the interval are quantized by the kernel, and neither is a continuous
timestamp.

| Quantity | Produced by | Reported form | Where the true instant lies |
| --- | --- | --- | --- |
| `u` — uptime | `/proc/uptime`, `fs/proc/uptime.c` in Linux 6.12: `seq_printf("%lu.%02lu", sec, nsec / (NSEC_PER_SEC / 100))` | an integer number of 0.01 s steps, **truncated**; the remainder of `tv_nsec / 10 000 000` is discarded | `[u, u + 0.01)` s |
| `q` — start time | `/proc/<pid>/stat` field 22: `fs/proc/array.c` computes `nsec_to_clock_t(timens_add_boottime_ns(task->start_boottime))`, and `nsec_to_clock_t(x)` is `div_u64(x, NSEC_PER_SEC / USER_HZ)` | an integer number of ticks, **truncated** | `[q/H, (q+1)/H)` s, with `H = USER_HZ` |
| `H` — ticks per second | `USER_HZ`; `include/uapi/asm-generic/param.h` defines `__USER_HZ` as 100, and `arch/arm64/include/uapi/asm/param.h` includes that header; `sysconf(_SC_CLK_TCK)` returns `USER_HZ` | `CLK_TCK = 100` for this ABI | must be read on the device, not assumed (§8.2) |

Both values come from the same clock: `ktime_get_boottime*`, i.e. `CLOCK_BOOTTIME`, which
includes suspend time. These are properties of the 6.12 kernel source, not observations
on the target.

Now apply the quantization to the Task 94 record: `u_0 = 1198733.48` (sample 0, read
after the kill), `q = 119873848`, `H = 100`, so `q/H = 1198738.480` exactly.

- The submission instant is `t_sub < u_0 + 0.01 = 1198733.49` because the printed value
  is the floor of a read taken after the call.
- The replacement start is `t_s ≥ q/H = 1198738.480`.
- Therefore `Δ_submit = t_s − t_sub > 1198738.480 − 1198733.49 = 4.99 s`, using the
  submission-to-start interval defined in §8.2.

The nominal difference of the two printed numbers is 5.00 s, but the defensible statement
from the record is **Δ_submit > 4.99 s**, and even that is a bound, not a measurement. No upper
bound follows: `t_sub` has no lower bound in the evidence, because the only other stamp is
wall-clock time with 1 s resolution on a different epoch. The Task 94 evidence therefore
still cannot show `Δ_submit ≤ 5 s`. The audit conclusion is unchanged, and 5.00 s must not be
presented as an exact bound or as an equal-to-threshold result.

### 5.3. The structural conflict

`respawn 3600 5 5` means procd waits `timeout = 5` s after the exit before it forks the
replacement. Fork, `execve` and scheduler latency add to that. A delay **strictly below
5 s is therefore unachievable** under the approved policy; 5.00 s is the floor, not a
suspicious result. The criterion as written (“within 5 s”) and the approved policy
contradict each other.

### 5.4. Classification

| Statement | Classification |
| --- | --- |
| The nominal interval is 5.00 s and sits on the configured bound | **Demonstrated on the target** (Task 94 numbers), but the quantized lower bound is only > 4.99 s (§5.2) |
| The evidence proves only a lower bound | **Derived from the recorded timestamps** |
| procd waits `respawn_timeout` before restarting, so the delay cannot be below the configured timeout | **Confirmed from source** (timeout armed with `respawn_timeout * 1000`) |
| The submission instant can be recovered from the existing captures | **No** — it was never timestamped on the monotonic clock |

`5.00 s` must not be rounded or reinterpreted as PASS.

## 6. Root cause

- **Gap A:** the criterion names a `logread` record, but procd emits no such record on a
  normal respawn at the default verbosity; its exit line is debug-gated and its respawn
  notification is a ubus event. The expected artefact was specified without checking the
  mechanism, so no capture method could have produced it.
- **Gap B:** the measurement brackets the start of the interval loosely (sample taken
  after the kill, 1 s wall-clock stamp) and the criterion asks for a strict bound that
  the approved 5 s respawn timeout makes impossible. The measurement is correct; the
  criterion is not measurable as written.

## 7. Unresolved questions and decisions needed

| ID | Question | Owner decision needed |
| --- | --- | --- |
| Q100-1 | Which artefact proves procd attribution: the ubus `instance.respawn` event, procd's `ubus service list` instance state, or a raised-verbosity procd log? | Yes — changes `analysis/93` §7 T3 wording |
| Q100-2 | Should the timing criterion read “delay ≤ configured `respawn_timeout` + tolerance”, and what tolerance and clock are approved? | Yes — changes `analysis/93` §1 criterion 4 |
| Q100-3 | Is a raised procd verbosity (`DBGLVL`/`-d`) acceptable on the target for one window, or is the ubus event preferred? | Yes — the first changes PID 1 start options |
| Q100-4 | Which procd revision does 25.12.6 `r33311-981c978eff` ship? | No owner decision; a read-only capture is enough |

## 8. Proposed minimal verification for a future window

The existing PASS evidence stays valid and is not repeated: one instance with the
approved argv, `stop` in 1.08 s under `term_timeout 20`, 60/60 samples with one instance,
no Xray, rollback clean, layer-A identical. Only the two missing observations are added.

### 8.1. Gap A — attribution

1. Record the procd identity read-only: `apk info -v procd` (or the package control file)
   and `sha256sum /sbin/procd`, so the version claim becomes checkable.
2. Start `ubus listen` (or `ubus subscribe`) before the kill and keep its output for the
   whole T3 window; require one `instance.respawn` (or documented equivalent) event with
   `service: "vpnmanager"`, the killed `pid` and the `respawn_count`.
3. Record `ubus call service list '{"name":"vpnmanager"}'` immediately after the event and
   keep the existing `PPID` and start-time capture.
4. Optionally capture `logread -e procd` and `dmesg | grep -i procd` unchanged, and report
   them as expected-empty at default verbosity rather than as a failure.

This needs no service change and no verbosity change. If the owner keeps the `logread`
wording, then Q100-3 must be answered first, because only raised verbosity produces a
procd log line — and raising verbosity changes PID 1's options.

### 8.2. Gap B — timing

The interval must be bounded on both sides and must carry the quantization of both files.
First obtain the tick rate on the device; do not assume it:

```sh
H=$(getconf CLK_TCK 2>/dev/null || busybox getconf CLK_TCK 2>/dev/null)
[ -n "$H" ] || echo "CLK_TCK unavailable: the interval cannot be bounded"
```

**Metric.** This procedure measures one interval only:

> Δ_submit = (instant the replacement process started) − (instant the `kill(2)` call
> returned 0)

The start event is **successful signal submission**. It is not signal delivery and not the
death of the old process: `kill(2)` returns when the signal is queued, the target may keep
running for a while, and the kernel reaps it at an instant this procedure never observes.

Then, in one shell, bracket that call with two reads so that no login latency sits between
them, and let a failed submission abort the metric:

```sh
read u0 _ < /proc/uptime      # 0.01 s step, truncated
kill -KILL "$pid" || { echo "kill failed: no submission instant"; exit 1; }
read u1 _ < /proc/uptime
# after the replacement appears:
ticks=$(sed 's/^.*) //' "/proc/$newpid/stat" | awk '{print $20}')
```

The two reads bracket the call because the same shell executes them before and after it, and
a zero exit status is checked before any interval is computed. With `q_u = 0.01` s (uptime
quantum) and `q_s = 1/H` s (tick quantum):

```
lower  = ticks/H − u1 − q_u
upper  = ticks/H + q_s − u0        (strict upper bound)
width  = (u1 − u0) + q_u + q_s
```

The interval contains `Δ_submit` because the submission instant lies between the two
printed readings; it does not locate that instant more precisely than the width allows.

`comm` is stripped first because it may contain spaces or parentheses, which would
shift a fixed field number; after `") "` the start time is field 20 of the remainder
(field 22 of the whole line). The Task 94 capture used field 22 directly and was safe only
because that `comm` is `vpnmand`.

The bounds follow only from ordering and truncation: `u0` is printed before the call can
return, `u1` after it, each printed value is the floor of the true instant, and the stat
value is the floor of the start instant in ticks. Slow reads or a slow shell widen
`(u1 − u0)`; they cannot make the bounds wrong.

**What this metric does not measure.** It does not observe the signal-delivery instant, the
instant the old process exited, the instant procd noticed the exit, or the instant procd
armed its respawn timer. The procd delay starts when the manager processes the exit, which
is after the old process is reaped, so `Δ_submit` contains signal handling, exit, reaping
and procd scheduling as one sum. It is a submission-to-start interval, not a pure procd
respawn delay, and it proves the respawn timing only if the approved acceptance criterion
is written in exactly these terms. If the criterion keeps the wording "respawn within N
seconds of the signal", an owner decision is still required and this metric alone does not
decide it.

Assumptions to record, not to assume silently:

1. `H` comes from `getconf CLK_TCK` on the device. If it is not 100, `q_s` changes.
2. `/proc/uptime` prints two decimals by truncation on this kernel; the source is quoted
   in §5.2. If a capture shows another precision, recompute `q_u`.
3. Both values are `CLOCK_BOOTTIME` in the initial time namespace. A namespace offset
   would shift the stat value.
4. Only the `kill` call occurs inside the bracket: no `restart`, `stop` or `reload` between
   the two reads, and no second signal.

The comparison still needs the owner-approved threshold from Q100-2, for example
`Δ_submit ≤ respawn_timeout + T`. The interval itself cannot choose `T`: procd's fork, `execve`
and scheduler latency after the timer expires are not characterized on the target, so `T`
must exceed the interval width plus that latency. If `width` is already comparable to
`T`, the run reports the bounds and no PASS — the measurement would not decide the
criterion.

### 8.3. Controls, safety and rollback

- Read-only captures only; one `kill -KILL`, exactly as before; no second kill.
- No package, service, UCI, network, firewall or DNS change; no reboot.
- The window keeps the same abort conditions and the two-layer baseline comparison.
- Rollback uses the ordinary `tools/test-remove.sh` with exact-path cleanup; `--all` is
  still not a rollback step.
- Evidence files are copied off the device unmodified; nothing is normalized in place.

## 9. Rollback tooling readiness (Task 95/96)

Reviewed in `main` at `24a95bb`:

| Check | Result |
| --- | --- |
| `tools/test-remove.sh` mandatory-tool list | `cp mv rm mkdir chmod sha256sum sync awk sed grep sort mktemp find readlink ls` — **no `stat`** |
| Managed-root owner check | `managed_root_uid`; on failure `fail 4 "cannot resolve the owner of managed root"`, then `[ "$root_uid" = "0" ]` or `fail 4 "managed root is not owned by uid 0"` |
| `owner_uid()` in `tools/lib/common.sh` | accepts `stat` output only when its exit status is 0 and the value is numeric; falls back to `ls -lnd` captured separately with its own exit status; returns 1 when neither yields a numeric uid — never assumes 0 |
| Tests | section 11 of `tools/test-lifecycle.sh` covers missing, failing and non-zero-exit `stat`, non-zero-exit `ls`, non-numeric output and a failed lookup; `RESULT pass=331 fail=0 blocked=0` on `dash` |

Limits: this is host evidence. The `ls -lnd` third-field form was exercised on the device
in Task 94 with a temporary shim only; native BusyBox compatibility is **not** proven, and
the `ash` path was never run. A future window must treat the remover's first real run on
the target as a checked step, not an assumption.

## 10. Summary

| Gap | Cause | Provable now | Needs |
| --- | --- | --- | --- |
| A — missing procd `logread` record | the manager emits no such line at default verbosity; exit logging is debug-gated and respawn is a ubus event | source behaviour for four revisions; absence of the line on the target | owner decision on the attribution artefact (Q100-1/Q100-3), then a ubus-event capture plus a read-only procd version capture |
| B — 5.00 s timing | the interval start was not timestamped on the monotonic clock, and the approved 5 s timeout makes “strictly below 5 s” impossible | a lower bound of > 4.99 s after quantization; the structural conflict | owner decision on the timing definition and tolerance (Q100-2), then a bracketed measurement |

**No acceptance status changed.** C-1 remains EXECUTED, NOT ACCEPTED; E-05 remains
BLOCKED; C-2 and C-3 were not run; PF-03, PF-05 and PF-06 statuses are unchanged.

## 11. Checks performed

| Check | Result |
| --- | --- |
| `git diff --check` | exit 0 |
| `git diff --name-only` against the base | this report only |
| `sh tools/test-lifecycle.sh` (WSL2 Ubuntu 24.04, `dash`, `24a95bb`) | `RESULT pass=331 fail=0 blocked=0`, exit 0 |
| Evidence files read | `T3/kill-at.txt`, `T3/starttime.txt`, `T3/timeline.txt`, `T3/samples.txt`, `T3/logread.txt`, `T3/logread-procd.txt` (0 bytes), `T3/logread-window.txt`, the PF-01 `capture.sh` |
| Interval formula re-derived | `lower = ticks/H − u1 − q_u`, `upper = ticks/H + q_s − u0`; applied to the Task 94 numbers it gives 4.99 s, not 5.00 s |
| Router actions | none |
