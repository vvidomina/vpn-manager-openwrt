# Task No. 116 — Overnight VPN Tunnel Integration Test Runner

**Date:** 12.12.2026. **Branch:** `work`. **Base:** `8e8d5ce3391a5ff3a73123dd7c791fd3d2ccabef`
(Task 115). **Repository content:** English. **Owner report:** Russian.

**Status.** The WSL2 Python runner is `Implemented` and `verified in test
environment` on the host (77 host tests). The current Test Build is installed on
the AX3000T and the authorized installation checks pass. The overnight
real-server test is **PENDING OWNER RUN**. Task 122 added the read-only harness
observation mode that removes the runner-side blocker; the production compiler
still has no inbound, so the test still uses the operator's test-only harness.
Phase 4 is not accepted by this task.

## 1. Scope and result

| Deliverable | Result |
|---|---|
| WSL2 Python 3 runner, manual start and stop | Implemented, host-tested |
| Real HTTPS probes through a loopback SOCKS5h endpoint | Implemented; cannot run without the test inbound (116-M1) |
| VPN Manager and Xray monitoring through the existing API | Implemented, exercised against the installed Test Build |
| Subscription snapshots and comparison | Implemented, host-tested |
| Ctrl+C finalization, sanitization, leak scan, package | Implemented, host-tested |
| Narrow, idempotent cleanup | Implemented, host-tested |
| Test Build installation and AX3000T validation | PASS for the authorized scope |
| Documentation | `tools/overnight/README.md`, this report, roadmap and overview |

Constraints kept: `work` only, no new branch, no reset/rebase/force-push, no
merge into `main`, `task77-documentation-corrections.patch` untouched
(SHA-256 `a8ca9457a3ec6ceb9c20d86f85c203bdc49a4af34dc7c1babddd290b20feed6d`).

## 2. Repository preflight

| Check | Result |
|---|---|
| Branch | `work` |
| HEAD before the task | `8e8d5ce` (Task 115) |
| Worktree | clean apart from the preserved untracked patch |
| `work` vs `origin/work` | equal |
| `main` | not changed |
| Router access | approved SSH alias `ax3000t`, read-only until the authorized install |

## 3. Runner design

Location: `tools/overnight/`. The repository keeps shell harnesses in `tools/`
and Node checks in `tools/luci/`; a self-contained Python package with its own
tests follows that convention without creating a parallel framework.

| Module | Responsibility |
|---|---|
| `vpmon/cli.py` | `preflight`, `run`, `cleanup`, `verify`; signal handlers |
| `vpmon/router.py` | SSH and ubus access, one read-only rpcd session |
| `vpmon/probes.py` | SOCKS5h HTTPS probe, failure classification |
| `vpmon/snapshots.py` | sanitized snapshots, comparison, update outcome |
| `vpmon/runner.py` | polling, probes, snapshots, Ctrl+C finalization |
| `vpmon/redact.py` | structured redaction, IP policy, leak scan |
| `vpmon/events.py` | append-only `events.jsonl` |
| `vpmon/report.py` | final Markdown report |
| `vpmon/package.py` | manifest, final scan, archive gate |
| `vpmon/cleanup.py` | baseline-driven narrow cleanup |

Design decisions:

- **No new mechanism.** The runner uses the approved SSH path, the existing ubus
  API and the standard `curl` SOCKS5h client. It adds no daemon, service, timer,
  supervisor or SOCKS implementation.
- **Read-only by construction.** The rpcd session is granted ten read methods and
  nothing else. `enable`, `disable`, `set_strategy`, `set_override`,
  `set_autoupdate`, `add`, `update` and `remove` are not in the allowlist, so the
  runner cannot change configuration. A host test asserts this.
- **Probe semantics.** Only an HTTP 2xx response through the proxy counts. The
  destination name is resolved at the proxy (`--socks5-hostname`), so local WSL
  DNS cannot produce a false positive. Two independent endpoints are used.
- **Ownership check.** `preflight` reads the listener PID on the SOCKS port from
  `netstat -lntp` and compares it with `vpnmanager.status.process.pid`. A
  listener with another owner is refused.
- **Bounded work.** Every SSH and ubus call has a timeout; consecutive failures
  back off up to 300 s and are recorded as a router outage; no probe or snapshot
  runs while the router is away.
- **Ctrl+C.** The handler only sets a flag. The loop stops scheduling, finishes
  the current bounded operation, collects the final status, a final snapshot and
  bounded logs, then sanitizes, scans and packages. It never stops VPN Manager or
  Xray and never deletes test records.
- **Sanitization gate.** Every record passes structured redaction before it is
  written. A final scan of every file checks known patterns and known literal
  values. A failed scan removes any stale archive, writes
  `SANITIZATION-FAILED.json` and creates no archive.

## 4. Host test evidence

`python3 -m unittest discover -s tools/overnight/tests -t tools/overnight`:
**77 tests, OK**. No router, provider or network is used.

| Area | Cases |
|---|---|
| Probe | success, HTTP error, DNS, connect, TLS, timeout, proxy failure, unknown code, hard timeout, SOCKS5h flags, loopback enforcement |
| API | malformed reply, empty reply, API error, wrapped reply, router outage, incomplete status |
| Runner | process, selection, application-state and Observatory transitions; one endpoint down; both down; stop before the loop; no service-control call |
| Subscriptions | unchanged, reordered, metadata-only, added/removed, connection change, download/persistence/validation failure, rejected-all, partial rejection |
| Sanitization | URI, UUID, subscription URL, private key, bearer, session ID, structured keys, stable pseudonyms, private/public IP, injected secret blocks the archive |
| Cleanup | baseline preserved, marked object removed, foreign object refused, idempotent |
| Access | read-only allowlist, session grant contents, session destroy |

## 5. Test Build and AX3000T evidence

### 5.1 Artifact

| Item | Value |
|---|---|
| Build ID | `20261212T194412Z-8e8d5ce` |
| Version | `0.2.0-lifecycle` |
| Payload | 12 files |
| Build SHA-256 | `dfb0fda5717d2f45669b8d2d06935ee24c7ba3b84dc33eef75a9614fa21a38ed` |
| `vpnmand` | 12 386 464 B, SHA-256 `f5417f8d1d00a21aa26f0ef4e799295713452fae99e1f164da4de6cd4504c1e6` |
| `xray` | 30 015 648 B, SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` (pinned Task 78 ARM64 build) |
| `vpmtestctl` | 10 420 384 B, SHA-256 `beffd2f01a83681614e488f7bd052607bbe32d624d389c5b79c48b0bb8eb1d20` |

The transfer was verified by SHA-256 on both sides
(`3665595563f009edafbc5e7adddca6f27d917e5f51d1e0906b8f08f3f8b1e1b9` for the
payload archive, `02fe61a8172c0a902cb2de96030b0ebc163709d58efb48547d2655be1bd428b0`
for the tools archive).

### 5.2 Baseline before installation

| Item | Value |
|---|---|
| Model | Xiaomi Mi Router AX3000T |
| OpenWrt | 25.12.6 `r33311-981c978eff`, `mediatek/filogic`, `aarch64_cortex-a53` |
| Installed packages | 182, none matching `vpn` or `xray` |
| Product paths | `/etc/vpnmanager`, `/usr/share/vpnmanager`, `/var/run/vpn-manager`, `/var/log/vpnmanager` absent |
| Processes | no `vpnmand`, no `xray` |
| ubus objects | no `vpnmanager.*` |
| ACL files | 9, no `vpnmanager` file |
| `/etc/crontabs/root` | 0 bytes, SHA-256 `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855` |
| `rc.d` | no VPN entry |
| Storage | overlay 208 KiB used / 55 688 KiB free; `/tmp` 328 KiB used |

### 5.3 Installation

`tools/test-install.sh --dry-run` listed the 12 payload files and the exact
modes and hashes. The real installation completed with
`Test Build установлена; сервис не запускался и autostart не включался`.

The first attempt failed with `cp: write error: No space left on device`
(116-m1). The installer stages the complete payload in `/tmp` and copies it to
the target, so a 52 MB payload needs about 104 MB of tmpfs. Removing the two
transfer archives freed enough space; the second attempt succeeded. The failed
attempt left a `partial-install` manifest and `/usr/bin/xray`; the rerun
replaced it and finished with an `installed` manifest.

After installation:

| Check | Result |
|---|---|
| Payload | 12 files at the documented paths and modes |
| Manifest | `/etc/vpnmanager-test/manifest.json`, mode 0600, status `installed` |
| Service | not started, autostart not enabled (`rc.d` has no VPN entry) |
| Processes | none |
| Storage | overlay 23 796 KiB used / 32 104 KiB free; `/tmp` 52 052 KiB used |

### 5.4 Service and API validation

`/etc/init.d/vpnmanager start` started `vpnmand` (PID 8361) under procd;
`status` returned `running`. Thirteen `vpnmanager.*` ubus objects were
registered. `/etc/vpnmanager/settings.json` and `profiles.json` were created,
`/var/run/vpn-manager` and `/var/log/vpnmanager` have the documented modes, and
`/var/log/vpnmanager/xray` exists (the Task 111 fix). No Xray process was
started, because no server and no intent exist. `/etc/crontabs/root` kept its
0-byte content and hash.

A temporary rpcd session with the runner's read methods returned:

| Call | Result |
|---|---|
| `session.access` `vpnmanager.status` | `true` |
| `session.access` `vpnmanager.enable` | `false` |
| `vpnmanager.status` | `state=DISABLED_BY_USER`, `reason=intent=disabled`, `process.running=false`, `selection.strategy=random`, `application_state=not_applied` |
| `vpnmanager.servers.list` | `total=0` |
| `vpnmanager.subscriptions.list` | `items=[]` |
| `vpnmanager.subscriptions.get_autoupdate` | `enabled=false`, `interval_hours=24` |
| `vpnmanager.servers.get_strategy` | `strategy=random`, `mode=auto` |
| `vpnmanager.profiles.list` | built-in `prf_default`, `state=saved` |
| `vpnmanager.logs.tail` | `VM_ERR_UNSUPPORTED` (116-m2) |
| `vpnmanager.status` without a session | `VM_ERR_FORBIDDEN` |
| `vpnmanager.status` after `session.destroy` | `VM_ERR_FORBIDDEN` |

LuCI artifacts over HTTP from the LAN: the four view files return `200`;
`/cgi-bin/luci/admin/services/vpnmanager` returns `403` without a login, which
is the expected authentication boundary. The menu and ACL files are installed at
their documented paths.

### 5.5 Runner preflight against the installed router

`python3 tools/overnight/vpmon.py preflight --ssh-target ax3000t --socks
127.0.0.1:1080` returned `ok: false` with:

| Check | Result |
|---|---|
| Router reachable | `true` |
| Identity | AX3000T, 25.12.6 `r33311-981c978eff`, `aarch64`, `/usr/bin/xray`, `/usr/sbin/vpnmand` |
| Build | `20261212T194412Z-8e8d5ce`, `vpnmand 0.2.0-r3`, `Xray 26.11.9 (go1.27.4 linux/arm64)` |
| Daemon reachable | `true` |
| Xray running | `false` |
| SOCKS listener | none |
| SOCKS owner matches the managed PID | `false` |
| SOCKS reachable from WSL2 | `false` |
| Probes | both endpoints `timeout` |

This is the expected result: no server was added and no test inbound exists. The
runner refused to start and did not substitute another mechanism.

### 5.6 Final state after validation

The service was stopped after the checks so that no daemon runs unattended:

| Check | Result |
|---|---|
| Service | `inactive` |
| Processes | no `vpnmand`, no `xray` |
| ubus objects | none |
| Payload | 12 files still installed; manifest status `installed` |
| Autostart | not enabled (`rc.d` has no VPN entry) |
| `/etc/vpnmanager` | kept: `settings.json`, `profiles.json`, `last-good/`, `backup/` |
| `/etc/crontabs/root` | unchanged, same SHA-256 |
| `/tmp` | `/tmp/vpm116` and the staging directory removed; 356 KiB used |
| Overlay | 23 796 KiB used / 32 100 KiB free |

The Test Build stays installed for the owner's overnight run. The owner starts
it with `/etc/init.d/vpnmanager start` after adding a server.

## 6. Findings

| ID | Severity | Finding | Disposition |
|---|---|---|---|
| 116-M1 | Major | The production compiler emits `"inbounds": []`, so the managed Xray process has no client entry point. A real tunnel probe needs a test-only loopback SOCKS inbound inside that process. Attaching it requires a product seam; a second Xray process or a host-side proxy would bypass `ProcessManager` ownership and is excluded. | **Runner observation blocker resolved by Task 122.** The runner can verify an existing `vpmtestctl serve` child without trusting its state file. The production seam remains open; no production change was made. |
| 116-m1 | Minor | The Test Build installer stages the complete payload in `/tmp` and copies it to the target, so a 52 MB payload needs about 104 MB of tmpfs. The first installation failed with `ENOSPC`. | Documented in this report and the runner README. No tooling change in this task. |
| 116-m2 | Minor | `vpnmanager.logs.tail` returns `VM_ERR_UNSUPPORTED` in this build, although the method is registered. | The runner collects bounded logs with SSH `tail` and `logread` instead. Documented. |
| 116-m3 | Minor | The Test Build manifest has no `source_commit` field; the commit is part of `build_id`. | The runner reports `build_id` and leaves `source_commit` empty. Documented. |

No Critical finding was found. 116-M1 is the only blocker for the overnight run.

## 7. Readiness decisions

1. **Runner host validation: PASS.** 77 host tests pass; the runner ran
   `preflight` against the installed Test Build, used only read methods, and
   refused to start without the test inbound.
2. **AX3000T Test Build installation and validation: PASS** for the authorized
   scope: identity, artifact provenance, storage, baseline, installation,
   payload inventory, LuCI artifacts, API/ACL read and write behaviour, `vpnmand`
   lifecycle, no autostart and no side effects. **Limitation:** Xray start and
   stop through `ProcessManager` were not exercised, because the task forbids
   adding a server and the product has no other way to start Xray.
3. **Overnight real-server test: PENDING OWNER RUN.** Task 122 removed the
   runner-side observation blocker. The owner still starts the test harness
   manually; the production inbound seam remains a separate decision.
4. **Phase 4: NOT ACCEPTED** by this task. Installation and host tests do not
   prove overnight reliability or real-server behaviour.

## 8. Smallest owner decision for 116-M1

Approve one test-only seam, or defer the overnight run:

- **Option A (recommended):** a Test-Build-only `vpnmand` flag, for example
  `-test-socks-inbound 127.0.0.1:PORT`, that appends exactly one loopback SOCKS
  inbound to the published configuration before `xray run -test` and start. The
  flag is off by default, refused for a non-loopback address, never passed by the
  APK, and the compiler output and invariants stay unchanged when it is off.
  `ProcessManager` remains the only owner of the single Xray process.
- **Option B:** defer the overnight run until the Phase 6 capture path exists and
  test through real device traffic.

Option A is the smallest change that keeps the approved lifecycle. It is a
production code change and needs explicit approval; it was not implemented here.

## 9. Not verified

- No real-server traffic, no overnight run, no provider behaviour.
- Xray start and stop through `ProcessManager` on this installation.
- LuCI pages in a browser with a logged-in session; only the HTTP boundary and
  the installed files were checked.
- rpcd ACL behaviour for a non-root login; the temporary session used the same
  read methods as the runner.
- `sysupgrade` retention and package removal after this installation.
- The runner's Ctrl+C path against the real router; it is covered by host tests
  with a fake transport.

## 10. Next step

The owner decides Option A or Option B. With Option A approved, the next window
builds the seam, runs `preflight` until it passes, and starts the overnight run
with one real server. The evidence package is then reviewed independently before
any Phase 4 acceptance statement.
