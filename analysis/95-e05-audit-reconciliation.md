# E-05 C-1 audit reconciliation (Task 95)

**Date:** 2026-12-08.
**Task:** 95 — reconcile the Task 94 C-1 respawn evidence and its acceptance status,
fix the rollback compatibility defect, and correct the documentation status.
**Branch:** `task-95-e05-audit-findings`.
**Base:** `b50025abc68fe20e873eae1b284ee60261c23cd3` (`main`).
**Audited report:** `analysis/94-e05-c1-execution-report.md` on branch
`task-94-e05-c1-execution` at `2f12500677d85bf70c7dc1c25c42db2f9c9cc878`.

No router connection, installation, service action, artifact transfer, rebuild or test
execution happened in this task. Everything below is derived from evidence already
captured by Task 94, from the normative documents, and from host-side tests of the
tooling.

**Outcome in one paragraph.** C-1 was executed, but its respawn criterion cannot be
accepted on the evidence of record: the plan requires a `logread` record of the procd
respawn and no such record exists, so the criterion is **NOT VERIFIED** rather than
PASS, and C-1 stays unaccepted. The rollback defect is real and is now fixed in the
tooling: `tools/test-remove.sh` reads the managed-root owner through the
platform-native BusyBox `ls -n` instead of the `stat` binary that this firmware does
not provide, and still refuses when no numeric owner can be read. The Russian
log-message observation is carried as a separate, non-blocking follow-up (§6).

## 1. Evidence availability

The Task 94 raw evidence directory **is present** in this environment at
`C:/Users/user/AppData/Local/Temp/e05-c1-window/e05-c1-evidence/`, with the `T1`,
`T2`, `T3`, `pf06`, `pre1`, `pre2`, `pre3`, `post`, `rollback` and `support`
subdirectories. Nothing in this document reconstructs, normalizes or re-captures
evidence: every value quoted below is read from a file that Task 94 stored on the
device and copied off it unmodified.

One structural finding about the record itself: `analysis/94-e05-c1-execution-report.md`
exists only on `task-94-e05-c1-execution`; it is **not in `main`** (only
`analysis/93-e05-c1-execution-task.md` is). This document therefore cannot edit that
report in place without forking it on a second branch; §5 instead carries the exact
amendment that must be applied to it when its own branch is reviewed or merged.

## 2. Respawn evidence reconciliation

### 2.1. The normative requirement, exactly as written

| Source | Requirement |
| --- | --- |
| `analysis/93` §1, criterion 4 | "`kill -KILL <vpnmand_pid>` is followed by a procd respawn within 5 s, still exactly one instance, still no Xray child." |
| `analysis/93` §7, T3 expectation | "a new `vpnmand` PID within 5 s, exactly one `vpnmanager` instance at every sample, **`logread` showing the procd respawn**, and no Xray process or Xray child at any sample." |
| `analysis/80` §11, E05-O-08 | "respawn yields a new `vpnmand` within 5 s, still one instance"; §11 E05-O-07 requires "`logread` for 60 s" and "procd respawns `vpnmand` only". |
| `analysis/80` §11, E05-O-06 | `respawn 3600 5 5`, `term_timeout 20`, "no `xray` service object". |

The `logread` record is not decoration: the plan uses it to attribute the new process
to procd rather than to an inference from process identity.

### 2.2. What the captured evidence contains

| File (`T3/`) | Content | What it establishes |
| --- | --- | --- |
| `calm.txt` | `calm_pid=14850`; `.children` empty for all seven threads; `ubus` `"running": true, "pid": 14850`; `xray_pidof_calm=[]` | The pre-kill state and the target PID |
| `kill-at.txt` | `2026-12-08T04:28:55Z`, `kill_target=14850`, `kill_rc=0` | One deliberate `kill -KILL`, accepted by the kernel |
| `samples.txt` | 60 samples; `uptime` span `1198733.48` → `1198794.13` (60.65 s, ≈1.03 s per sample) | Sampling window and per-sample instance/Xray state |
| `starttime.txt` | `ppid=1 starttime_ticks=119873848`, `clk_tck=100`, `start_seconds_after_boot=1198738.480` | Kernel start time and parent of the replacement process |
| `logread.txt` | vpnmand lines for PIDs 14398, 14782, 14850, 15153 only | Daemon start records; **no procd entry** |
| `logread-procd.txt` | **0 bytes** (`logread -e procd` returned nothing) | The procd record is absent from the log |
| `logread-window.txt` | `07:28:55`–`07:31:17` | The complete window: dropbear, vpnmand[15153], hostapd; no procd respawn line |

Per-sample distribution, from `samples.txt`:

| Samples | `vpnmand` count | PID | `ubus` instance pid | `xray` |
| --- | --- | --- | --- | --- |
| 0–4 (`1198733.48`–`1198737.60`) | 0 | — | — | absent |
| 5–59 (`1198738.62`–`1198794.13`, 55 samples) | 1 | 15153 | 15153 | absent |

### 2.3. The five questions, answered from the evidence

1. **Was `vpnmand` killed?** *Yes, as an observed state change.* `kill -KILL 14850`
   returned 0, samples 0–4 show no `vpnmand` process, and PID 14850 never appears
   again. The daemon for that PID logs nothing after `04:28:55`.
2. **Did procd restart it?** *Consistent with the evidence, but not proven to the
   standard the plan sets.* The replacement (PID 15153) has `PPID=1`, and procd's own
   `ubus` instance state reports `pid: 15153` as `instance1`, i.e. procd registered
   this process as its instance; the delay equals the configured `respawn … 5`. But
   `PPID=1` alone does not distinguish "procd forked it" from "a process reparented to
   pid 1", and no log line attributes the start to procd. The plan named the log
   record as the attribution evidence, and that record does not exist.
3. **Within the 5-second limit?** *At the boundary, not under it.* The replacement
   started at boot + `1198738.480` s; the last pre-restart sample was read at
   `1198733.48` s immediately after the kill. The measured delay is therefore
   **5.00 s** (bounded at ≈5.08 s by the sampling instant), and `respawn … timeout 5`
   makes a shorter delay unachievable under the approved policy. The observation matches
   the configured policy; it cannot be reported as comfortably inside a strict
   "within 5 s".
4. **Exactly one instance at each sample?** *Yes.* All 60 samples recorded 0 (before the
   respawn) or exactly 1; no sample recorded two, and the `ubus` instance count agreed
   with `pidof` in every sample that had a process.
5. **Xray absent throughout?** *Yes.* `pidof xray` was empty in the calm sample, in all
   60 samples, and in the post-kill supporting captures. No Xray service object existed
   in the full `ubus` dump (`0` matches).

### 2.4. Classification against the normative criterion

| Sub-requirement | Classification | Basis |
| --- | --- | --- |
| Daemon killed by exactly one `kill -KILL` | **PASS** | `kill-at.txt`, samples 0–4 |
| procd respawn demonstrated by a `logread` record | **NOT VERIFIED** | `logread-procd.txt` is empty; no procd line in `logread-window.txt` |
| Respawn observed within 5 s | **NOT VERIFIED (boundary)** | 5.00 s measured; equals the configured 5 s timeout, does not fall clearly inside the limit |
| Exactly one instance at every sample | **PASS** | 60/60 samples |
| No Xray process or child at any sample | **PASS** | 60/60 samples and the calm capture |
| No second forced kill in the window | **PASS** | one `kill -KILL` in the record |

**C-1 status: executed, not accepted.** Four of the five `analysis/93` §1 criteria are
PASS on direct evidence. Criterion 4 is **NOT VERIFIED**: two of its three components
(the `logread` attribution and a delay strictly inside 5 s) are not satisfied by the
evidence of record, even though the observed behaviour is consistent with a procd
respawn and no contrary explanation is supported by any capture. Nothing here is a
FAIL: no measurement contradicts the requirement; the required artefact is missing.

C-2 and C-3 were not executed, and no Xray process was started, in Task 94 or in this
task. C-3 remains BLOCKED (B-2).

### 2.5. Smallest safe next step

The gap is evidential, so the smallest resolution is an evidence decision, not a new
test run:

- **Option A (recommended, no device work):** the owner accepts, as an amendment to
  `analysis/93` §7 T3, that the procd attribution may be evidenced by procd's own
  `ubus` instance state plus the kernel `PPID` and start time, records why the log
  record is unavailable on this firmware at the default procd verbosity, and accepts
  the 5 s boundary as the configured policy rather than a strict upper bound.
- **Option B:** a separately approved, narrowly scoped observation re-reads the same
  respawn with procd logging raised so that a procd record exists. That is a router
  action with its own approval and is **not** authorized by this task; it is also not
  a C-1 rerun of the other criteria.

Neither option may be taken by the agent alone, and C-1 must not be marked accepted
until one of them is recorded.

## 3. Rollback compatibility (finding D-1)

### 3.1. Root cause

`tools/test-remove.sh` listed `stat` in its mandatory tool check and used it once, to
confirm that a pre-existing managed root is owned by uid 0 before anything is deleted:

```
tools/test-remove.sh:33  for cmd in ... find readlink stat; do require_cmd "$cmd"; done
tools/test-remove.sh:80  [ "$(stat -c '%u' "$target")" = "0" ] || fail 4 "корневой путь принадлежит не root: $root"
```

OpenWrt 25.12.6 on the AX3000T provides neither a `stat` binary nor a BusyBox `stat`
applet (`analysis/80` §5, B-6; re-confirmed on the device in Task 94, where
`require_cmd` aborted the remover with exit 3 before any removal, and where
`busybox stat` answered "applet not found"). Every other mandatory tool in that list is
present on the target.

Complete inventory of `stat` use in the tooling:

| Location | Use | Target relevance |
| --- | --- | --- |
| `tools/test-remove.sh:33` | mandatory-tool check | **Blocks rollback on the target** |
| `tools/test-remove.sh:80` | managed-root owner uid | **Blocks the ownership check on the target** |
| `tools/lib/common.sh` | none | — |
| `tools/build-test.sh:171,191` | `stat -c '%a'` with a `stat -f '%Lp'` fallback | Host-side build only; never runs on the router |

### 3.2. Selected mechanism

The replacement is the **platform-native BusyBox `ls` applet** with the numeric
option: `ls -lnd PATH`, whose third field is the numeric owner uid. It is already part
of every OpenWrt image this project targets, introduces no binary, package or
dependency, and reads the same inode metadata that `stat` would have read. Task 94
exercised exactly this form on the device with a temporary shim: it returned `0` for
root-owned paths that were in fact root-owned, and the unmodified remover then
completed the rollback with exit 0.

The lookup is ordered and fail-closed: `stat -c '%u'` is used when the tool exists and
returns a numeric value, `ls -lnd` is used otherwise, and **if neither yields a
numeric uid the remover refuses** with exit 4 before any deletion. The ownership check
is never skipped and never assumed.

### 3.3. What changed

| File | Change |
| --- | --- |
| `tools/lib/common.sh` | New `owner_uid PATH`: `stat` → `ls -lnd` → failure; rejects empty and non-numeric output. New `managed_root_uid ROOT`: uses `owner_uid` on a real root and the isolated-root fault-injection value (`VPNM_TEST_ROOT_UID`, default 0) on a test root. |
| `tools/test-remove.sh` | `stat` removed from the mandatory-tool list, `ls` added; the managed-root ownership check now calls `managed_root_uid` and has two distinct refusals — "cannot resolve the owner" (exit 4) and "not owned by uid 0" (exit 4). |
| `tools/test-lifecycle.sh` | New section 11 covering the owner and tool-failure paths. |

Behaviour that did **not** change: exact-path deletion, manifest parsing and SHA-256
matching, `testbuild_parents_safe` symlink refusal, payload-parent revalidation after
service stop, APK-ownership refusals, orphan/lock checks, `partial-remove` status
handling, `--all` confirmation, and the rule that a changed payload is preserved rather
than deleted. One deliberate difference: the ownership check now also runs on an
isolated test root (it was skipped there before), which is what makes the refusal paths
testable; on a real root the observable behaviour is unchanged apart from the uid
source.

### 3.4. Tests

`tools/test-lifecycle.sh` on WSL2 Ubuntu 24.04, `sh` = `dash`, at commit `2117f81`:

```
RESULT pass=327 fail=0 blocked=0
```

New cases, all PASS:

| Case | Expectation | Result |
| --- | --- | --- |
| Expected owner (default) | ordinary removal proceeds | PASS |
| Root owned by another uid (`VPNM_TEST_ROOT_UID=1000`) | exit 4, tree byte-identical, payload/manifest/data preserved | PASS |
| Ownership unreadable (non-numeric injection) | exit 4, nothing changed | PASS |
| Missing managed root | not an ownership failure; removal proceeds | PASS |
| Managed root is a regular file | exit 4 before any deletion, tree unchanged | PASS |
| `stat` absent, `ls -n` available | uid read through `ls -n`, equals `id -u` | PASS |
| `stat` fails, `ls -n` available | falls back to `ls -n` | PASS |
| `stat` and `ls` both fail | lookup fails (exit 1), i.e. the caller refuses | PASS |
| Owner field non-numeric | lookup fails (exit 1) | PASS |
| Partial-removal recovery | changed payload preserved by ordinary removal, `--all` completes it | PASS |

The suite was also green before this change (`pass=323`), so the new owner checks did
not displace existing coverage; the four additional passes are the new probe cases.

Limitation of the test run: the suite supports `VPNM_TEST_SHELL`, but this WSL2 image
has no BusyBox, so the shell side was exercised with `dash` only. The `ls -n` form
itself was exercised on the actual device in Task 94 (§3.2); no new device run was
authorized here.

## 4. Documentation changes

| Document | Change |
| --- | --- |
| `analysis/80-e05-target-integration-test-plan.md` | Top-level status no longer claims the plan is unexecuted; it now distinguishes the executed C-1 stage, its unaccepted evidence and the never-executed remainder. The §13 rollback tooling note records that the remover no longer depends on `stat`. |
| `analysis/00-README.md` | The E-05 status paragraph and the document-ownership row no longer say "not executed"; they name the executed C-1 stage, this reconciliation and the still-blocked C-2/C-3. |
| `analysis/95-e05-audit-reconciliation.md` | This document. |

Not changed: the C-1/C-2/C-3 scope, the coverage claims of `analysis/80` §1.5, the
acceptance criteria of `analysis/93`, and the Task 94 branch or commit.

## 5. Amendment to the Task 94 report

`analysis/94-e05-c1-execution-report.md` is not in `main`, so this section states the
amendment instead of forking the file on a second branch. When that branch is reviewed
or merged, the report must carry:

1. **§7 summary table** — the rows `E05-O-08 (respawn half)` and the sentence "All five
   C-1 acceptance criteria were observed and met" become: four criteria PASS; the
   respawn criterion **NOT VERIFIED**, because the normative `logread` record of the
   procd respawn does not exist (`logread -e procd` empty) and the measured 5.00 s sits
   on the configured 5 s bound rather than inside it.
2. **§7.3** — keep the measurements exactly as recorded and add the classification from
   §2.4 of this document. The behavioural conclusion stays: no capture contradicts a
   procd respawn, and no other explanation is supported.
3. **§8/§10 D-1** — mark the rollback compatibility defect as **fixed in Task 95**
   (`tools/test-remove.sh` no longer requires `stat`; see §3 of this document), keeping
   the record that the original Task 94 rollback used a temporary shim and that the
   final state was clean.
4. **Evidence** — add this document to the evidence map as the reconciliation of record.

## 6. Separate follow-up: Russian log messages

Observed in `T3/logread-window.txt`: the daemon logs `ядро готово`,
`подключение к ubus установлено` and `объекты зарегистрированы`, which contradicts
`AGENTS.md` §2 (log messages stay in English). This is pre-existing Task 79 behaviour
in `cmd/vpnmand`, unrelated to C-1, to the remover or to this task's scope. It is
recorded here as a separate, non-blocking follow-up for a dedicated task that also
converts the remaining Russian comments under the existing backlog recorded in
`analysis/80` §17.3. No code was changed for it here.

## 7. Remaining findings and risks

| ID | Item | Status |
| --- | --- | --- |
| T95-1 | C-1 respawn criterion lacks the normative `logread` artefact | **Open** — NOT VERIFIED; needs the owner evidence decision of §2.5 |
| T95-2 | C-1 not accepted; E-05 stays BLOCKED | **Open** — follows from T95-1 |
| T95-3 | `tools/test-remove.sh` required an absent tool on the target | **Fixed** in this task; no device re-run was done |
| T95-4 | BusyBox `ash` not available in the host test environment | **Recorded** — `ls -n` form verified on the device in Task 94 |
| T95-5 | `analysis/88`, `analysis/89` and `analysis/94` are branch-only, not in `main` | **Resolved** in Task 98 — all three documents are in `main`, and the Task 94 report carries this document's §5 amendment |
| T95-6 | Russian log messages in `cmd/vpnmand` | **Open** — separate non-blocking follow-up (§6) |
| T95-7 | 5.00 s respawn against a "within 5 s" wording | **Open** — boundary; covered by the same evidence decision |

## 8. Confirmation of scope boundaries

- No router connection or command; no PF-01…PF-08 execution; no artifact transfer or
  rebuild; no C-1 rerun; no C-2 or C-3 execution; no Xray execution; no package,
  service, process, lock, network, firewall, DNS, UCI or routing operation.
- Task 94 branch and commit `2f12500` untouched; `main` untouched; no merge and no
  branch deletion.
- The only product-side change is the rollback tooling and its tests; no runtime
  behaviour of `vpnmand`, Xray or the init script changed.
