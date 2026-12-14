# Document 80. E-05 Target Integration Test Plan

**Status:** plan for the full window; **executed through C-1, C-2 and C-3 in Task
103** and **ready for owner acceptance** of those stages. Task 94 executed C-1 on
2026-12-08 and its record was not accepted; Task 103 re-observed the respawn with
the owner-approved `ubus instance.respawn` evidence and the approved 7 s
`Δ_submit` criterion, added the missing product start path (C-3, closing B-2),
and ran C-2 with the harness. Result: `analysis/103-e05-completion-report.md`.
**Task 103-Final (2026-12-09)** then ran PF-07, PF-08, the seven protocol and
transport rows of §9.2 through the product start path, O-11 and the RB cleanup
rows. **Task 103-Final-2 (2026-12-09)** executed the three rows that still had a
recorded deviation — L-01, L-09 and L-12 — on the same target, so every
mandatory row of §11 now has a target result and no row carries a deviation; the
report is `analysis/103` §5.4–§5.5. Reboot and autostart were still not run: the
window forbids a reboot and an `enable`. B-7 is
closed: the frozen `3fde361` bundle is pinned and PF-03 matched it on the device
in Task 90 (`analysis/90` §6–§7).
**Date:** 2026-12-07.
**Revision:** 9 — Task 103-Final-2 target execution of L-01, L-09 and L-12, and
the C-1/C-2/C-3 reconciliation. No test definition changed. Revision 8 was the
PF-06 method consistency revision. Revision 6 was the readiness audit,
revision 5 the M-04 diagnostic-classification fix. Revision 6 closed B-10 (Task 79
is merged into `main`), corrected the stale blocker text for B-1, B-3, B-6 and B-7
against the current repository state, recorded the evidence level of every blocker,
aligned PF-06 and RB-03 with the Test Build scripts, and stated a recommendation
for the owner decision in §16 without making that decision.
Revision 7 is the Task 84 review before merge: it corrects the pinned `vpnmand`
digest and the tooling commit (`3b16e83`), states that both PF-06 methods need the
`vpmtestctl` harness and that a manual copy leaves no manifest for removal, and
records the LF-checkout requirement for the artifact identity (`analysis/82` §13).
Revision 8 is the Task 93 follow-up: the owner selected PF-06 Method A
(`tools/test-install.sh` with ordinary `tools/test-remove.sh`), the manual copy is
no longer an open alternative and remains only as the rejected historical option in
§16.2, and the plan states that an actual installation still needs the separate
owner approval inside the approved window. §1.5, §5, §5.1, §8 and §16.2 carry that
wording.
No test was executed for any revision.
**Task:** 80 (E-05 target integration test preparation).
**Base:** `main` `995ceceeeecf9c72be1b6d0e27750aa2bbf16817`; readiness branch
`task-81-e05-readiness`, merged into `main` in `77f72d8`.
**Implementation under test:** `main` `995cece` (Task 79, source
`92fd90e86df04654df5e45556c5e2b701894f9e8`), merged. The Test Build tooling and
the §7 harness are `cmd/vpmtestctl` and `tools/*` in `main` (`56f385c`, source
`3b16e83`).
**Post-merge status (Task 86, 2026-12-07):** both branches are repository state.
Task 72 was merged into `main` in `56f385c` (source `3b16e83`); this plan was
merged in `77f72d8` (source `cb435ce`). Merging the plan neither executes nor
accepts E-05: no router command has run, B-1 and B-3 are closed by the merge,
and B-2, B-5, B-6, B-8 and B-9 keep the state recorded in §5; B-7 was open then and
was closed later by Task 90.
**Target:** Xiaomi AX3000T, OpenWrt 25.12.6 `r33311-981c978eff`, Linux
6.12.112, `mediatek/filogic`, `aarch64_cortex-a53_musl`.

This document defines the test window that `analysis/00-README.md` and
`analysis/23-test-plan.md` recorded as **E-05 BLOCKED** at revision 8. Task 103,
Task 103-Final and Task 103-Final-2 executed the window; E-05 is *verified on
target router* for the executed rows and awaits owner acceptance, which is the
only step that closes it.

## 1. Purpose, scope and boundaries

### 1.1. Purpose

Prepare an executable, reversible test window that answers one question:

> Does the Task 79 Xray `ProcessManager` behave on the real OpenWrt router the
> way the specifications require — for every approved protocol configuration and
> for the shared process-management mechanism?

### 1.2. In scope

- The seven Task 78 **Xray integration configurations** (§4.2), each driven
  through the Task 79 `ProcessManager`: start, liveness, a real payload
  transfer, stop, lock release, runtime-configuration removal. These are engine
  and manager fixtures, **not** the approved VPN Manager product protocol scope;
  a PASS adds no protocol or transport to it (M-05, §4.2).
- The shared lifecycle and failure semantics of `ProcessManager`: refused second
  launch, held lock, foreign/orphaned Xray, `/proc` inspection failure, failed
  start cleanup, unexpected child exit, D-16, repeated cycles.
- OpenWrt-specific behaviour: ARM64 execution, `/proc`, BusyBox/musl, `flock`
  and descriptor inheritance, process ownership, procd boundaries, runtime
  paths, permissions, flash-write absence, network availability.

### 1.3. Out of scope

- TProxy, nftables/fw4, `ip rule`/`ip route`/fwmark, DNS/dnsmasq, policy
  routing, subscription parsing, configuration compilation, LuCI, package
  installation as a product feature, `sysupgrade`.
- Any change to the owner's current VPN or network configuration.
- Any Task 79 implementation change.
- Any claim that Task 78 or the Task 79 host tests already prove target
  behaviour.

If a test cannot run without leaving this scope, it is marked **requires separate
owner approval** and is not executed as part of E-05.

### 1.4. What E-05 is not

E-05 is the *procd integration test* level of `analysis/52-runtime-integration-plan.md`
§16.2. It is **not** the Release Candidate gate, not an APK install test, not a
network-policy test and not a throughput measurement. A PASS here raises the
`ProcessManager` and `vpnmand` lifecycle to *verified on target router* only for
the exact scenarios executed and recorded.

### 1.5. Three separate coverage claims

E-05 never merges the following claims. Each test row states which one it
supports, and a PASS raises only that claim.

| Claim | What a PASS means | Tests | Status today |
|---|---|---|---|
| **C-1 — procd service lifecycle** | procd supervises only `vpnmand`: start, stop, restart and respawn of the daemon, and it neither starts nor restarts Xray | O-06, O-07 (run 1), O-08 | **Verified on target in Task 103** (`analysis/103` §2): one `vpnmanager` instance, `ubus instance.respawn` evidence, `Δ_submit` 4.99–5.01 s against the 7 s limit, no Xray service object |
| **C-2 — `ProcessManager` lifecycle** | The `ProcessManager` API starts, refuses, stops and reports as specified, exercised by the test harness `vpmtestctl` | L-01…L-10, L-12, O-01…O-05, O-09…O-11 | **Verified on target through the harness in Task 103 and Task 103-Final-2** (`analysis/103` §3, §5.5); the harness is `cmd/vpmtestctl` in `main` (`56f385c`, source `3b16e83`) |
| **C-3 — product integration** | The complete `procd → vpnmand → Component.Start() → ProcessManager.Start() → Xray` path | P-01…P-07, O-05, O-07 (product variant), L-03, L-11 (product variant) | **Implemented and verified on target in Task 103 and Task 103-Final** (`analysis/103` §4, §5.2): `Component.Start` launches the engine from `/etc/vpnmanager/xray/config.json`; B-2 is closed |

A harness-level PASS is *code-path equivalent* evidence and is never reported as
`vpnmand` verification. C-3 is claimed only by the rows listed for it: P-01…P-07
ran through the product path in Task 103-Final and are C-3 evidence, not harness
evidence. A row belongs to exactly one claim.

## 2. Authority and relationship to existing evidence

| Source | What it establishes | What it does not establish |
|---|---|---|
| `analysis/78-xray-build-integration.md` §19 | Seven protocol configurations transferred a 1 MiB payload on this router through a SOCKS client run under `setsid timeout` | Nothing about `ProcessManager`, procd, service supervision, locks or orphans |
| Task 79 host tests (reported, not re-run by Task 80) | Launcher, lock, orphan refusal, identity race, cleanup, D-16 logic on Linux with fake and real Xray | Nothing about ARM64, BusyBox, musl, OpenWrt `/proc` or procd |
| `analysis/52-runtime-integration-plan.md` §7–§8, §9, §16.2 | Normative procd lifecycle, singleton, paths and the Level 2 test contract | Execution on the device |
| `analysis/71-lifecycle-scripts-spec.md` §4 | Init-script actions, signals, `respawn`, `term_timeout`, lock ownership, orphan policy | Actual firmware behaviour |
| `analysis/23-test-plan.md` scenarios 146–152, REQ-172, D-16 | Acceptance conditions for singleton, lock, FD inheritance, PID file and bypass paths | Any executed result |

Task 78 proved protocol compatibility. E-05 proves the *manager* around the
engine. The two are complementary and neither substitutes for the other.

## 3. Coverage matrix

| Area | Verified by Task 78 on target | Verified by Task 79 host tests (as reported) | Still requires real-router verification |
|---|---|---|---|
| Seven Task 78 Xray integration configurations (server side, transport, payload checksum) — engine/manager fixtures, **not** the D-04 product scope (§4.2) | Yes — one 1 MiB transfer each, loopback SOCKS client | — | Re-run **through `ProcessManager`**, with manager start/stop and cleanup |
| ARM64 Xray execution | Yes — the same binary ran | Build-verified only for `vpnmand` | `vpnmand` and the E-05 harness on target |
| Launcher, `flock`, FD inheritance | No | Yes, including `TestLockDescriptorIsInheritedByTheChild` | OpenWrt kernel/BusyBox behaviour, real `/proc/<pid>/fd` |
| Start/Stop/Status, startup window, SIGKILL escalation | No | Yes | On-target timing and signals |
| Orphan/foreign refusal, lock-held refusal | No | Yes | Real `/proc` scan and a real second process |
| TOCTOU identity re-inspection | No | Yes, deterministic injection | Real `/proc` on the device |
| Runtime-config cleanup on failure | No | Yes | Real filesystem and permissions |
| D-16 (`DEGRADED/ENGINE_DOWN`, no restart) | No | Yes (`core` + manager) | Product-level path **verified in Task 103** (`analysis/103` §4.3); the harness row keeps its own claim level |
| procd owns only `vpnmand`, `respawn`, `term_timeout`, syslog | No | No | Yes — full E-05 procd section |
| Paths, permissions, no flash writes | No | No | Yes |

## 4. Environment and topology

### 4.1. Topology (reuses Task 78 Stage 2B)

```text
Xiaomi AX3000T (OpenWrt 25.12.6, aarch64)
  /tmp/e05-<token>/            test binary, harness, client config, logs
  ProcessManager (harness or vpnmand)
      -> xray child (ARM64, static)
      -> SOCKS listener 127.0.0.1:1080x
  curl --socks5-hostname 127.0.0.1:1080x http://<WSL2>:19090/payload.bin
        |
        | LAN 192.168.1.0/24
        v
WSL2 Ubuntu 24.04 (build and helper host)
  Xray server inbound on <WSL2_LAN_IP>:1844x  (TCP, or UDP for Hysteria2)
  HTTP helper 127.0.0.1:19090 -> 1 MiB payload
  TLS masquerade 127.0.0.1:19091
```

The WSL2 address is resolved on the host by `tools/xray/preflight-wsl.sh` and
re-checked before every scenario. It is never derived on the device. All client
listeners bind `127.0.0.1`; no listener binds `0.0.0.0`.

### 4.2. Ports and configs

Ports come from `tools/xray/matrix.json`; templates from `tools/xray/configs/`.
Client configs are rendered with the Task 78 renderer using
`--bind <WSL2_LAN_IP> --server-addr <WSL2_LAN_IP> --inline-client-certs`, so the
client config is self-contained on the device and no certificate file is copied.

| Test | Scenario id | Server port | SOCKS port | Transport |
|---|---|---|---|---|
| E05-P-01 | `vless-reality-xhttp` | 18443 | 10801 | TCP |
| E05-P-02 | `vless-reality-tcp-vision` | 18444 | 10802 | TCP |
| E05-P-03 | `vless-tls-xhttp` | 18445 | 10803 | TCP |
| E05-P-04 | `vless-grpc-tls` | 18446 | 10804 | TCP |
| E05-P-05 | `vmess-ws-tls` | 18447 | 10805 | TCP |
| E05-P-06 | `trojan-tls` | 18448 | 10806 | TCP |
| E05-P-07 | `hysteria2` | 18449 | 10807 | UDP |

Only the seven rows above are E-05 protocol and transport tests. Shadowsocks,
SOCKS, HTTP, WireGuard and TPROXY are configuration-compatibility entries of
Task 78 and are not part of this window.

**These seven are Task 78 Xray integration configurations, not seven supported
VPN Manager protocols (M-05).** The approved product protocol scope at the time
of this plan was D-04: VLESS + REALITY, VMess and Trojan — three protocols. Task
134 (2026-12-14) extended D-04 with Hysteria2 and typed Xray JSON import; this
historical plan and its seven fixtures are not rewritten by that extension, and
no transport is added to the product scope by this window. The rows exist because Task 78 already built
and ran them; they are the fixtures that exercise Xray plus the Task 79
`ProcessManager` across different transports.

| Row | Why it is in the fixture set | Effect on product scope |
|---|---|---|
| P-01 VLESS + REALITY + XHTTP | REALITY share of D-04 with an HTTP-framed transport; exercises the manager's TCP listener path | None |
| P-02 VLESS + REALITY + TCP + Vision | The canonical D-04 REALITY transport | None |
| P-03 VLESS + TLS + XHTTP | TLS/XHTTP without REALITY; separates transport from security layer | None — VLESS + TLS + XHTTP is not an approved product profile |
| P-04 VLESS + gRPC + TLS | gRPC transport; long-lived HTTP/2 stream child behaviour | None — gRPC is not an approved product transport |
| P-05 VMess + WebSocket + TLS | VMess share of D-04 over WebSocket | None |
| P-06 Trojan + TLS | Trojan share of D-04 | None |
| P-07 Hysteria2 + QUIC | UDP/QUIC child; exercises a non-TCP engine path and its stop semantics | None — this was **not** a D-04 protocol when the plan was written; Task 134 later added Hysteria2 to D-04, without changing this fixture's evidence level |

A PASS on any row proves that the engine and the manager handle that
configuration. It does not add a protocol or transport to the product scope, and
the execution report must not present the results as a supported-protocol
statement. D-04 is not modified by this plan.

## 5. Prerequisites and blockers

These are real gaps, not test details. Each must be closed before the window can
start; none is closed by this document.

| ID | Blocker | Consequence | Resolution required |
|---|---|---|---|
| **B-1** | *(closed)* The Test Build tooling is **merged into `main`** (`56f385c`, source `3b16e83`): `tools/build-test.sh`, `tools/test-install.sh`, `tools/test-remove.sh`, the install manifest and `cmd/vpmtestctl` are repository state, host-verified and independently reviewed (`analysis/82` §7, §12) | A supported installer exists in `main`; PF-06 can use it | Closed by the Task 85 merge on 07.12.2026. The owner selected PF-06 Method A (`tools/test-install.sh`, §16.2) on 08.12.2026; the selection is not an authorization, and the installation itself still needs the separate approval named in §8 PF-06 and the window decision of §16.7. The `vpmtestctl` harness is still needed for C-2 |
| **B-2** | *(closed by Task 103)* `xray.Component.Start` now reads the approved persistent engine configuration and calls `ProcessManager.Start`; configuration generation and `xray run -test` validation remain in the configuration phase | Full `procd → vpnmand → Xray` E-05 is possible, and D-16 was observed through `vpnmand` (`analysis/103` §4.3). The original blocker text: `xray.Component.Start` only probes the lock; there is no configuration compiler, transaction or ubus handler that calls `ProcessManager.Start` | Owner decision (§16.1), approved on 08.12.2026: E-05 ran in the split form (C-1 plus C-2, harness-level manager verification and procd-level daemon verification), which this plan was written for. Task 103 then added the product start path, so C-3 is executed and the split is no longer a technical limit; C-1, C-2 and C-3 keep separate evidence and are never merged |
| **B-3** | *(closed)* The E-05 harness is **merged into `main`** as `cmd/vpmtestctl` (`56f385c`, source `3b16e83`): manifest commands plus `serve`, `once`, `cycle`, `lockprobe`, `--version`; exit codes 0/2/3/4/5. It is host-verified (`PASS=28 FAIL=0 BLOCKED=1`) and was independently reviewed | Protocol and failure tests can invoke `ProcessManager` on the device from `main` | Closed by the Task 85 merge on 07.12.2026. No second harness is needed (§16.3); the `BLOCKED` row still requires the real `/proc` on the device |
| **B-4** | *(closed)* The 8 000-character limit named in the original Task 80 statement was confirmed by the owner not to apply to `AGENTS.md` | No longer a blocker | Closed by owner decision in the Task 80 correction round; the file is updated in place and no approved rule is removed (§17). The ID is retained, never reused |
| **B-5** | The router was not inspected in Task 80 (no SSH permitted) | Current service, package, VPN and network state are unknown | PF-01…PF-05 in the approved window |
| **B-6** | BusyBox `flock` **applet** availability on OpenWrt 25.12.6 is not recorded; Task 78 confirmed `curl`, `sha256sum`, `jsonfilter`, `hexdump`, `find`, `netstat`, `timeout`, `setsid`, and recorded that `od` and `stat` are missing | Only a shell convenience is affected. This is **not** evidence about the kernel: the singleton uses the implemented Go `syscall.Flock` path in `internal/xray/lock_unix.go` on `main`, which is host-tested, and no E-05 step invokes the applet. The §7 harness `lockprobe` is separate test tooling, now in `main` as `cmd/vpmtestctl` | PF-02 records the applet as present or absent and nothing more. PF-04's `lockprobe` step uses that harness (§16.3) |
| **B-7** | *(closed)* The frozen test source `3fde361` has pinned, reproducible ARM64 artifacts, and PF-03 matched all ten payload files, `BUILD` and `install-manifest.txt` on the device | A binary from another commit would invalidate the result, and a digest attributed to the wrong commit is not usable evidence | Closed 08.12.2026 by Task 90 (`analysis/90` §6–§7). Three identities stay distinct: `b9b75c3` is the earlier measured source, `3b16e83` the Task 72 tooling adaptation head, `56f385c` the merge into `main` (`analysis/82` §13.3); none of those is the pin. The pin is the frozen `3fde361`: `vpnmand` 3 473 568 B `eb5db89…`, Xray `1d2987a9…`, harness `192ce0f6…`, `BUILD` `21b9eccd…`, `install-manifest.txt` `8a2da2f5…`. PF-03 repeats the same digests at the start of each window because the bundle lives on `tmpfs` |
| **B-8** | **Owner confirmation received (08.12.2026); PF-05 in the approved window remains.** The owner confirmed that no active VPN tunnel exists that the window could affect and that SSH management does not depend on the engine under test. What is *not* yet verified is the target's actual state at the start of the future window | If the network state changed after the confirmation, tests could disrupt user traffic or depend on the path being tested | PF-05 in the approved window: record WAN, default route, `ip rule`, tunnels and the management path against the PF-01 baseline and abort if an active third-party VPN or tunnel appears or the SSH path depends on the engine. The confirmation does not replace that capture |
| **B-9** | Reboot and package operations are outside E-05 | Boot-time autostart and flash persistence of a package cannot be claimed | Separate owner-approved window |
| **B-10** | *(closed)* Task 79 is merged into `main` (`995cece`, source `92fd90e`), and after the Task 85 merge the Test Build **tooling** (`cmd/vpmtestctl`, `tools/*`) is `main` state too (`56f385c`, source `3b16e83`) | Both the daemon source and the tooling are repository state in `main`; the earlier text that either lives only on a branch is superseded | Closed on 07.12.2026, refined by Task 86. The run report still names three identities: the daemon source (`main` `995cece`, Task 79 source `92fd90e`), the tooling source (`3b16e83`, merge `56f385c`) and the measured artifact (`b9b75c3`) |

### 5.1. Evidence per blocker (Task 83 audit, 07.12.2026)

Status levels are those of `AGENTS.md` §7; **host-verified never means target-verified**.
Both branches are now repository state (`56f385c`, `77f72d8`); the rows below keep
the Task 83 review-time record, and §5 carries the current closure.

| ID | State today | Evidence | Closure condition |
|---|---|---|---|
| B-1 | **Closed**: merged into `main` in `56f385c` (source `3b16e83`) | `analysis/82` §5, §7, §12: 61 output-guard checks, `pass=212 fail=0 blocked=0` lifecycle, allowlist and symlink-parent rejections | Closed 07.12.2026; PF-06 Method A is selected (§16.2), while the installation itself is not authorized by that selection |
| B-2 | **Closed by Task 103** (review-time record: open by design) | `cmd/vpnmand/main.go` at review time: `xray.Component.Start` only probed the lock. Since Task 103 it reads the persistent configuration and calls `ProcessManager.Start` (`analysis/103` §4) | Closed by the product start path; see §5 for the current status |
| B-3 | **Closed**: harness merged in `56f385c` (source `3b16e83`) | `cmd/vpmtestctl`; `tools/test-harness.sh` `PASS=28 FAIL=0 BLOCKED=1` | Closed 07.12.2026; the `BLOCKED` row still needs the real `/proc` on the device |
| B-4 | Closed | §17.2 | — |
| B-5 | Open | No router access in any task so far | PF-01…PF-05 inside the approved window |
| B-6 | Kernel side implemented and host-tested; BusyBox applet unknown | `internal/xray/lock_unix.go` (`syscall.Flock`), `TestLockDescriptorIsInheritedByTheChild` | PF-02 records the applet; the probe uses the harness that is now in `main` |
| B-7 | **Closed** 08.12.2026 by Task 90: frozen `3fde361`, PF-03 matched on the device | `analysis/90` §6–§7: 10/10 payload files, `BUILD` `21b9eccd…`, `install-manifest.txt` `8a2da2f5…`, all equal to the Task 89 report and the manifest; `analysis/82` §13 for the earlier `b9b75c3` measurement | PF-03 repeats the same digests at each window start |
| B-8 | **Owner-confirmation part closed** 08.12.2026; PF-05 in the approved window is the remaining verification | Owner statement: no active VPN tunnel that the window could affect, and SSH management independent of the engine under test. PF-05 records the target state at window start; that capture does not exist for the future window yet | §16.5; abort on an unexpected active VPN/tunnel or a dependent SSH path |
| B-9 | Out of scope | — | Separate owner-approved window |
| B-10 | Closed | `main` `995cece` contains Task 79 `92fd90e` | The run report names the daemon and tooling identities |

## 6. Safety contract

### 6.1. Baseline and permitted effects

Before any change, capture the read-only baseline of E05-PF-01 and store it
outside the repository. The window may create or change only:

- `/tmp/e05-<token>/` — test binaries, configs, logs, state;
- `/tmp/vpnmanager/` and `/tmp/vpnmanager/tx/` — runtime directory, mode 0700;
- `/var/run/vpn-manager/` — lock and PID file, mode 0700, file 0600;
- `/var/log/vpnmanager/` — directory only, mode 0755;
- `/etc/vpnmanager/` with `settings.json`, `last-good/` and `backup/` — created
  by the daemon's Bootstrap on first start, only when the procd tests run; the
  exact created list is recorded and removed in rollback. This is allowed only
  when PF-01 recorded all four shared paths **absent**; if any of them already
  exists, the procd tests that would let Bootstrap write there are not run and
  the condition is reported (§6.4);
- the test-installed files listed in PF-06, only with separate approval;
- procd instance state for `vpnmanager` (start/stop/restart only), only with
  separate approval.

Nothing else. In particular: no UCI write, no `nft`/`fw4` change, no `ip rule`,
no `ip route`, no DNS/dnsmasq change, no interface change, no package
add/remove, no reboot, no cron change, no `/etc/config` write, no persistent
Xray configuration.

### 6.2. Stop conditions

Stop the window immediately and run the rollback of §13 if any of these occurs:

1. Three consecutive failed SSH connections, or loss of the management path for
   more than 15 s.
2. `boot_id` changes (unexpected reboot).
3. WAN down, default route lost, or DNS resolution failing on the router for
   more than one sample.
4. Any `nft` table, `ip rule` or route differs from the baseline beyond the
   recorded test effects.
5. An Xray process appears that the test cannot identify by binary path and
   start time.
6. A second `vpnmand` or a second Xray appears where the test expects one.
7. `MemAvailable` falls below 32 MB, or `/tmp` free space below 8 MB.
8. Any write under `/etc` or to the overlay, other than the approved PF-06
   installation and the recorded Bootstrap creation of
   `/etc/vpnmanager/{settings.json,last-good/,backup/}`. Any Xray configuration
   under `/etc` is itself a stop condition.
9. A lock remains held after every test process is known to have exited.
10. Any user-visible network disruption not caused by a declared test step.
11. A command output contains a secret that is not a generated test secret.

A stop condition is not retried. The window is abandoned, rolled back and
reported.

### 6.3. Interruption and lost access

The E-05 runner must be fail-closed: every cleanup step returns a status, no step
can skip the next, and the report is written even when cleanup fails. On lost
SSH, the runner does not retry a destructive step; it performs one bounded
read-only residue check, records the result as unconfirmed and stops. Recovery of
router access uses the approved path; a reboot requires separate owner approval.

### 6.4. Runtime-directory inventory and cleanup rules (M-01)

`/tmp/vpnmanager/`, `/var/run/vpn-manager/`, `/var/log/vpnmanager/` and
`/etc/vpnmanager/` are **shared runtime locations**. They may already hold state
belonging to another process, to an earlier run or to the owner. A cleanup step
never deletes such a directory or its contents wholesale merely because the path
looks like a product path.

Before the first scenario, for every one of those paths, record in
`baseline/runtime-inventory.txt`:

1. whether the path existed at all — absent, directory or file;
2. its mode, owner and group;
3. the complete recursive listing of its contents (`find PATH -exec ls -ld {} +`;
   `stat` is not available on the device);
4. the size, mtime and SHA-256 of every regular file found — an identity and
   integrity record that detects an unexpected change, **not** a restoration
   mechanism;
5. which entries the test itself creates, recorded at creation time in `run.log`.

**A test never modifies pre-existing state (M-01).** It does not open a
pre-existing file — configuration, runtime file or log — for writing, and does
not overwrite, truncate, rename, move or delete one. A SHA-256 proves identity; it
**cannot restore content**, so this plan contains no backup-and-restore step and
never claims that a file can be restored from its hash.

Every file a test creates has a unique, test-owned path:

- scratch files, binaries, rendered configs, logs and harness state live under
  `/tmp/e05-<token>/`, created by the test;
- the two fixed product names `xray.lock` and `xray.pid` are used **only** when
  PF-01 recorded both absent; if either exists, the window stops at PF-04 and the
  file is neither reused nor overwritten;
- a runtime configuration always uses the manager's own unique per-run name
  (`.xray-<unique>.json`), never a shared fixed name.

If a test cannot run without changing a pre-existing file, it **aborts before the
change** and reports the requirement as a separate blocker that needs explicit
owner approval. This plan grants no such approval and no test row contains one.

Cleanup rules, applied by every test row and by RB-03:

- **Files.** Remove only the exact paths the current test created, named
  individually. No wildcard, no `find -delete`, no `rm -rf` against a shared
  directory, no `rm -f DIR/*`.
- **Directories.** Remove a directory only when all three hold: it did not exist
  in the pre-test inventory, the test created it, and it is empty after the
  test's own files were removed.
- **Preserve.** Pre-existing files, unknown files, files modified after the
  inventory, active runtime state (a lock held by a live process, the PID file of
  a running process) and anything owned by another process.
- **Unknown or unexpected entries.** Stop cleanup immediately, preserve them,
  record the listing and report the condition. An unexpected entry is never
  classified as test residue without evidence.
- **Unexpected modification.** If the post-test SHA-256 of a pre-existing file
differs from the inventory, a rule above was broken: report it as an unexplained
structural change (§13.3), stop the window and do **not** attempt a repair.
Repairing it would require exactly the backup-and-restore operation this plan
does not authorize.

Measurable results and evidence are attached to PF-01 (inventory), O-09 (modes)
and RB-03 (removal). A cleanup step that cannot name the exact file it removes is
a defect in the run, not a permitted shortcut.

## 7. Test harness contract (implemented and merged)

Task 79 exposes `ProcessManager` only as a Go API. E-05 therefore needs a small
ARM64 harness, compiled from the same commit, that is **not** part of the product.

The contract below is implemented as `cmd/vpmtestctl` in `main` (`56f385c`,
source `3b16e83`) on top of the merged `ProcessManager`; the same binary also
holds the manifest commands used by the installer and the remover. It is
host-verified (`analysis/82` §7, §12) and independently reviewed. It is test
tooling, not a product component: `tools/build-test.sh` places it in a Test
Build, and it is not part of the APK or of any release path. The command names
below are the contract; the shipped tool is `vpmtestctl`, and there is one
harness binary, not two.

Required operations and observable contract:

```text
vpmtestctl serve  --binary PATH --config PATH --runtime-dir DIR --lock PATH
                  --pid PATH --startup-wait DUR --stop-timeout DUR --state PATH
vpmtestctl once   <same options> [--state PATH]
vpmtestctl cycle  <same options> [--count N]
vpmtestctl lockprobe --lock PATH [--hold DURATION]
vpmtestctl --version
```

| Requirement | Contract |
|---|---|
| `serve` | Starts the manager, writes `{"running":true,"pid":N,"started_at":"..."}` to `--state`, waits for `SIGTERM`/`SIGINT`, then calls `Stop`; appends one JSON line per exit event with `pid`, `code`, `unexpected` |
| `once` | Start, print the returned `Status` as JSON, `Stop`, print the stop error (if any), exit |
| `cycle` | `N` start/stop cycles; prints per-cycle PID and a final residue count |
| `lockprobe` | Tries a non-blocking exclusive `flock` and exits 0 only if it succeeded (the lock is free); with `--hold` it keeps the lock for the given duration instead of releasing it |
| `--version` | Prints the harness version and exits 0 |
| Exit codes | 0 success; 2 usage; 3 start refused or failed; 4 stop failed or timed out; 5 identity unresolved |

The harness must use the exported `ProcessManager` API unchanged. It must not
reimplement the manager's launcher, lock acquisition, process inspection or
cleanup, and it must not start Xray by any other path; `lockprobe` is an
independent external `flock` probe, not the manager's lock. The binary is built
for `linux/arm64` with `CGO_ENABLED=0`, static and stripped, from the tooling
commit that sits on the tested `main` commit, and its SHA-256 is pinned in the
run log.

The manager's `/proc` root and inspector are package-internal test hooks, so the
harness cannot inject an inspection failure. E05-L-08 and E05-L-10 therefore run
the cross-compiled test binary of §7, which is inside the package; they do not
add a production hook.

**Blocked variant.** A cross-compiled `go test -c` binary of `internal/xray` can
run the existing 26 tests on the device. Build it from the Task 79 commit with
`CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go test -c -o xray.test ./internal/xray`.
It is the fallback for E05-L-01…L-12 assertions that do not need a real payload,
and the required runner for E05-L-08 and E05-L-10. It cannot replace the protocol
tests and it still does not prove the `vpnmand` wiring. Both binary and harness
must be recorded as test tooling, not product.

## 8. Preflight tests

| ID | Test | Procedure | Measurable expected result | Evidence |
|---|---|---|---|---|
| E05-PF-01 | Read-only baseline and complete pre-test inventory (**M-01, M-04, M-07**) | **Identity and resources:** `cat /proc/sys/kernel/random/boot_id`; `uptime`; `free`; `df -h /tmp /overlay`; `uname -a`; `netstat -ltnup`. **Complete network state:** `nft list ruleset` (full text, not a line count); `ip -details addr show`; `ip rule show`; `ip route show table all`; `cat /etc/resolv.conf`; `ubus call network.interface dump`. **Service state:** `ubus call service list`; `ls -l /etc/init.d /etc/rc.d`. **Runtime inventory:** for each of `/tmp/vpnmanager`, `/var/run/vpn-manager`, `/var/log/vpnmanager`, `/etc/vpnmanager` — existence, `ls -ld`, complete `find … -exec ls -ld {} +` listing, `sha256sum` of every regular file. **Process inventory:** `ps w`; match `/proc/*/comm` for `xray` and `vpnmand`; `ls -l /proc/<pid>/exe` for every match. **Locks, PID files and temp configs:** `ls -l /var/run/vpn-manager/`; `ls -l /tmp/vpnmanager/.xray-*.json`; `ls -l /tmp/e05* /tmp/xray*`. **Existing VPN state:** `ip route show default`; `pgrep -f 'xray'`; `pgrep -f 'openvpn'` | Every command completes and **all output is stored verbatim**, including empty results. Absent paths are recorded as absent, never as a failure. Concretely: (a) `nft list ruleset` full text archived as `baseline/nft-before.txt` with its SHA-256; (b) `baseline/runtime-inventory.txt` names every pre-existing entry under the four shared paths with per-file SHA-256; (c) `baseline/proc-inventory.txt` lists every `xray`/`vpnmand` PID with `/proc/<pid>/exe` and start time, or states explicitly that there are none; (d) no pre-existing `xray`; no `vpnmand`; no held lock; no listener on 18443–18449 or 10801–10807; (e) PF-01 is captured **twice, a short interval apart** and the two pre-test captures are compared **only to assess baseline stability**: a difference confined to a field listed in §13.1 is the expected dynamic churn and is reported as such; a difference in any **structural** field means the baseline is unstable — repeat the capture once if the difference can reasonably be transient, and if stability still cannot be established, **stop before installation or any change** and report the condition. The double capture never adds, removes or reorders an exception: a field not listed in §13.1 is structural, and observing it vary is **not** a licence to normalize it | `baseline/` files with a SHA-256 manifest, timestamps, per-command exit codes, and the pre-test `diff -u` |
| E05-PF-02 | Tool inventory | `command -v curl sha256sum jsonfilter hexdump find netstat timeout setsid flock`; `ls -l /bin/sh /bin/sleep`; `uname -m` | `aarch64`; all required tools present except those explicitly recorded as absent; the BusyBox `flock` applet is recorded as present or absent, and its absence is not a failure and says nothing about the `flock(2)` kernel syscall, which the product uses directly | Command output |
| E05-PF-03 | Artifact identity | `sha256sum` of ARM64 Xray, `vpnmand`, the harness, client configs, payload | Xray matches `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` (re-verified, not assumed); `vpnmand` is 3 473 568 B with SHA-256 `eb5db8932c69cdeed37bc151d4f24389eb4d8b204ad72387f68026dde1cfb3c6` and `vpmtestctl` is 3 211 424 B with SHA-256 `192ce0f671fd23705c6bccaa6cc427f505bf6727918d61180b562466ae9a0697`, both measured from the source tree of `b9b75c3` at tooling head `3b16e83`, in an LF checkout and byte-identical across two builds (`analysis/82` §13), and reproducible from `main` after `56f385c`; the frozen `3fde361` bundle was hashed on the device in Task 90 with the same digests (`analysis/90` §6); every other hash, including each of the ten manifest entries, equals the one recorded at build time. A digest taken from a CRLF checkout differs and **stops** the window rather than being accepted | Hash list, manifest and build log |
| E05-PF-04 | Absence of engine and lock | `ps`; `lockprobe /var/run/vpn-manager/xray.lock`; `netstat -ltnup` | No Xray process; lock free; no test port in use | Output |
| E05-PF-05 | Service, package and VPN inventory (**M-07**) | All read-only: `ubus call service list`; `ubus call service list '{"name":"vpnmanager"}'`; `ls -l /etc/rc.d`; `ls -ld /etc/vpnmanager`; `apk info -W /usr/bin/xray`; `apk info -e xray-core`; `ps w`; `pgrep -f 'xray'`; `ip route show default`; `cat /etc/config/network` | Output recorded verbatim and **explicitly enumerated**: no `vpnmanager` service instance; no `vpnmand` process; no `xray` process; no `/etc/rc.d/` link for this service unless this window created it; `/usr/bin/xray` either unowned or owned by a foreign package. **Any** of the following **aborts before installation or modification**: a pre-existing `vpnmanager` service or `vpnmand` process; a pre-existing `xray` process; a lock file held by a live process; an unexpected entry under a shared runtime path; an active third-party VPN or tunnel in the default path; a foreign owner of `/usr/bin/xray`. The router is never assumed clean or unused | `baseline/service-inventory.txt`, `baseline/proc-inventory.txt`; an explicit `abort`/`proceed` decision line with its reason |
| E05-PF-06 | Test-build installation (**separate approval**) | **Method A is selected (§16.2); method (b) is recorded only as the rejected historical option, not an open choice.** (a) `tools/build-test.sh` on the tested commit, then `tools/test-install.sh`: it installs only the ten allowlisted targets, records `/etc/vpnmanager-test/manifest.json`, sets 0755/0644, creates no `/etc/rc.d` link, starts nothing and refuses (`exit 4`) if a target already exists without a manifest; LuCI files are installed as well and are harmless for E-05. (b) A manual copy of exactly `/usr/sbin/vpnmand`, `/usr/bin/xray`, `/etc/init.d/vpnmanager` and `/usr/share/vpnmanager/defaults/settings.json`, after recording `ls -l` of each path and aborting if it exists. **Both methods also need the §7 harness**, because C-2 runs through it: `vpmtestctl` is built from the tooling commit and copied **only** to `/tmp/e05-<token>/vpmtestctl`, never installed under `/usr`, and its size and SHA-256 are recorded with the other artifacts. Only method (a) creates `/etc/vpnmanager-test/manifest.json`; method (b) creates no manifest, so `tools/test-remove.sh` cannot be used with it and RB-03 removes the recorded manual list by exact path. Both methods verify every SHA-256 after the copy | Every target was absent before, or is listed in the Test Build manifest with a matching SHA; only allowlisted paths are created; modes as §6.1 and `analysis/71` §5; **nothing is backed up, moved or overwritten** — a pre-existing unmanaged target aborts before the copy and is reported, not repaired. The remover is **never** run with `--all` while `/etc/vpnmanager` pre-existed (RB-03) | Manifest or `/etc/vpnmanager-test/manifest.json` with path, mode, owner, SHA-256 and pre-existing `no` for every line; for method (b) the recorded four-path copy list and the harness digest |
| E05-PF-07 | WSL2 helper preflight | `tools/xray/preflight-wsl.sh`; `tools/xray/stage2b/wsl-side.sh preflight`; `wsl-side.sh status` | Address printed and reachable from router; payload 1 048 576 bytes with SHA-256 `12d9e67b4f0b0852b2fb420a26018649ffce47bd4da3712ff882cd93754e0f92`; no scenario unit or port active | Output; address re-checked per scenario |
| E05-PF-08 | Monitor | `wsl-side.sh monitor-start`; read `monitor.status` | `state=ok`, `reason=none`, fresh control cycle, no reboot sentinel | `monitor.status`, `monitor.log` |

PF-06 is the only install step. This plan does not authorize it; the installation
ran in Task 103 under the separate owner approval and was removed in the same
window (`analysis/103` §5.1, §7). It does not run `enable`: no `/etc/rc.d` link is
created, and the service is started manually as `analysis/52` §16.2 requires.
Without PF-06, only E05-L tests that use `/tmp` paths and no init script can run.

## 9. Protocol and transport tests (seven Task 78 configurations)

These are the Task 78 Xray integration configurations of §4.2 — engine and
manager fixtures, not the approved D-04 product scope. A PASS here adds no
protocol and no transport (M-05).

### 9.1. Shared procedure

Every E05-P test performs the same steps; only the scenario, ports and config
change.

1. Re-check the WSL2 address and start that scenario's server helpers with
   `wsl-side.sh start <token> <scenario> <server_port>`; wait until active and
   check `monitor.status`.
2. Render the client config for the scenario with the WSL2 address and inline
   certificate; validate both server and client config with the real Xray binary
   (`run -test -c`). Record PASS/FAIL per config.
3. Create `/tmp/e05-<token>/`; transfer the ARM64 Xray, the harness and the
   client config; verify every SHA-256 on the device.
4. Confirm no Xray process and a free lock. Run
   `vpmtestctl serve --binary /tmp/e05-<token>/xray --config /tmp/e05-<token>/client.json
   --runtime-dir /tmp/vpnmanager --lock /var/run/vpn-manager/xray.lock
   --pid /var/run/vpn-manager/xray.pid --startup-wait 2s --stop-timeout 5s
   --state /tmp/e05-<token>/state.json`.
5. Wait for `state.json` with `running=true`; record PID and start time.
6. Verify the SOCKS listener accepts a TCP connection; fetch
   `http://<WSL2_LAN_IP>:19090/payload.bin` with
   `curl --socks5-hostname 127.0.0.1:<socks>`; record HTTP code, byte count and
   `sha256sum` of the downloaded file.
7. Check the Xray process is alive, its parent is the harness, and its `/proc`
   identity matches the recorded `(pid, starttime)`.
8. Send `SIGTERM` to the harness; wait up to 15 s. Record the stop result and
   the exit event.
9. Verify: no Xray process, lock free, no `xray.pid`, no
   `/tmp/vpnmanager/.xray-*.json`, no listener on the SOCKS port.
10. Stop the WSL2 helpers and verify no unit, cgroup, listener or helper Xray
    remains.

### 9.2. Test matrix

The expected result column is the same PASS condition for every row, with the
row-specific values.

| ID | Protocol configuration | Client config | Expected result |
|---|---|---|---|
| E05-P-01 | VLESS + REALITY + XHTTP | `vless-reality-xhttp.client.json` | Start returns `running=true`; SOCKS 10801 accepts; HTTP 200; 1 048 576 bytes; SHA-256 equals the payload; stop exits 0 within 15 s; PID gone; lock free; temp config absent |
| E05-P-02 | VLESS + REALITY + TCP + Vision | `vless-reality-tcp-vision.client.json` | Same, SOCKS 10802, port 18444 |
| E05-P-03 | VLESS + TLS + XHTTP | `vless-tls-xhttp.client.json` | Same, SOCKS 10803, port 18445 |
| E05-P-04 | VLESS + gRPC + TLS | `vless-grpc-tls.client.json` | Same, SOCKS 10804, port 18446 |
| E05-P-05 | VMess + WebSocket + TLS | `vmess-ws-tls.client.json` | Same, SOCKS 10805, port 18447 |
| E05-P-06 | Trojan + TLS | `trojan-tls.client.json` | Same, SOCKS 10806, port 18448 |
| E05-P-07 | Hysteria2 + QUIC | `hysteria2.client.json` | Same, SOCKS 10807, UDP peer 18449; the TCP SOCKS listener still accepts; transfer checksum matches |

### 9.3. Evidence per protocol test

- Rendered server and client config SHA-256 (secrets are generated test values;
  still do not paste them into the repository).
- `run -test` result for both configs.
- Harness `Status` JSON and PID/start time.
- `curl` exit code, HTTP status, `%{size_download}`, downloaded-file SHA-256.
- `ps`/`/proc` snapshot during the transfer; `ls -l /proc/<pid>/fd` for the lock.
- Harness stop result, exit event, final residue listing.
- WSL2 cleanup result and `monitor.status` at start and end.

### 9.4. Cleanup per protocol test

Stop the harness and, if it does not exit, stop only the identified child by PID
and start time, then the harness. Stop the WSL2 helpers. Remove
`/tmp/e05-<token>/` — a directory this test created. Clean the shared runtime
directories only by the named-file rules of §6.4: the runtime configuration this
scenario created, the PID file this scenario created, and no pre-existing or
unknown entry. Re-check lock, ports and processes against the pre-test
inventory. The repository receives no test configuration.

## 10. Lifecycle and failure tests

These concern the shared mechanism and use one representative configuration
(E05-P-01) unless a scenario depends on transport. They are executed with the
harness. Product-level D-16 through `vpnmand` is a separate C-3 row and was
verified in Task 103 (`analysis/103` §4.3).

| ID | Scenario | Setup and procedure | Measurable expected result | Evidence |
|---|---|---|---|---|
| E05-L-01 | Xray exits during the startup window | `once` with a fake Xray that exits 1 immediately, `--startup-wait 2s`; and with a real invalid config | Exit code 3; no `running=true` state; error names the exit code; no PID file; lock free; no `.xray-*.json` | Harness output, state file, residue listing |
| E05-L-02 | Xray exits unexpectedly after successful startup | `serve` with a real config; after `running=true`, `kill -KILL <xray_pid>`; observe 30 s | Exit event has `unexpected=true` and the child's code; harness stays alive; no new Xray | Event JSON, `ps` samples, start counter |
| E05-L-03 | Daemon stays alive and publishes `DEGRADED/ENGINE_DOWN` | Same run as L-02; harness uses `core.New` + the same `OnExit → Degrade` wiring as `cmd/vpnmand/main.go` | Harness process alive; state file/callback shows `state=DEGRADED`, reason contains `DEGRADED/ENGINE_DOWN` and the PID | Status JSON, log line. **Product-level `vpnmand` path: available since Task 103** and executed (`analysis/103` §4.3); the harness row keeps its own claim level |
| E05-L-04 | No automatic Xray restart | Continue L-02 for 30 s | Start counter still 1; no Xray process; no lock holder; no new runtime config | Start counter, `ps`, lockprobe |
| E05-L-05 | A second manager cannot launch a second Xray | Start two `serve` instances with the same lock and different state files | First runs; second exits 3 with `VM_ERR_CONFLICT` / `lock_held`; exactly one Xray; first unaffected | Outputs, `ps`, lock probe |
| E05-L-06 | Foreign Xray without the lock is refused | Start Xray directly with `setsid`, no lock; then `serve` | `serve` exits 3 with `orphan_xray`; foreign PID alive; lock still free; no second Xray | Outputs, `/proc` identity, `ps` before/after |
| E05-L-07 | An existing lock prevents a second launch | Hold the lock with `lockprobe --hold` in a separate process; then `serve` | `serve` exits 3 with `lock_held`; holder alive and unaffected; no Xray | Outputs |
| E05-L-08 | `/proc` inspection error causes a safe refusal | On target run `xray.test -test.run '^TestUnverifiableInspectionRefusesStart$' -test.v` (the package-internal `procRoot` is substituted in the test) | PASS; the test reports `VM_ERR_INTERNAL` and `cannot verify`; 0 child processes; lock free; no runtime config left | Test log; residue listing |
| E05-L-09 | Launch failure releases the lock and removes the temp config | Replace the binary with an executable non-program (`exec format error`); keep one unrelated `.json` in the runtime dir | Exit 3 with `VM_ERR_INTERNAL` naming the exec error; no child; no PID file; lock free; the attempt's `.xray-*.json` gone; unrelated file unchanged | Output, residue listing |
| E05-L-10 | Cleanup failure is logged without hiding the primary error | On target run the cross-compiled `xray.test -test.run '^TestRefusalReportsConfigCleanupFailure$' -test.v` | PASS; output shows the primary `VM_ERR_CONFLICT`/`orphan_xray` preserved and the removal failure added; the blocked path still exists | Test log |
| E05-L-11 | **Lock persistence** after unexpected parent termination via the inherited descriptor (M-02) | `serve` with a real Xray; confirm `running=true`; `kill -KILL <harness_pid>`; immediately check Xray alive and `ls -l /proc/<xray_pid>/fd` for the inherited lock descriptor; run `lockprobe /var/run/vpn-manager/xray.lock`; start a second `serve`; then `SIGTERM` the identified Xray and re-probe | Xray survives the parent and **keeps the inherited lock descriptor open**; `lockprobe` reports the lock **held**; the second `serve` exits **3 with `lock_held`** — a refusal at **lock acquisition**, reached before any `/proc` scan; the manager does **not** signal, adopt or kill the Xray; after Xray exits and every inherited reference closes, `lockprobe` succeeds and a further start proceeds normally | `/proc/<pid>/fd` before and after, the three `lockprobe` results with exit codes, both `serve` outputs with their error codes, `ps` timeline |
| E05-L-12 | Repeated cycles do not accumulate | `cycle --count 20` with the real config, then 60 s observation | 20 starts and 20 stops; final count of Xray processes 0; lock free; no `.xray-*.json`, no PID file, no listener; process count and free memory stable within the recorded range | Per-cycle output, final residue, `free` before/after |

**L-11 verifies lock persistence, not orphan detection (M-02).** Task 79 passes
the lock descriptor to the Xray child, so a surviving Xray keeps the `flock`
held. A `lock_held` refusal therefore proves that the singleton lock still
protects the state; it is **not** proof that the manager inspected `/proc` and
recognised an orphan — in this scenario the second start may never reach orphan
inspection at all. The mechanisms are verified by separate scenarios:

| Scenario | Mechanism actually exercised | What a PASS proves |
|---|---|---|
| L-06 | `/proc` orphan inspection with the lock **free** — a foreign Xray started without the manager's lock | The manager identifies an unmanaged engine by `/proc` identity, refuses with `orphan_xray`, and neither adopts nor kills it |
| L-07 | Lock acquisition while an **unrelated** process holds the lock | A second launcher is refused at `flock` before touching any process |
| L-11 | Lock acquisition while a **child of the dead manager** inherits the descriptor | The lock outlives its acquirer while a holder remains; the refusal is `lock_held`; no adoption and no killing |

L-11 must never be cited as evidence of orphan detection, and L-06 must never be
cited as evidence of lock persistence after parent death. Before Task 103, L-03
and the L-11 product variant were the only tests whose literal product path was
unavailable; since Task 103 the product path exists and the product-level D-16
row was executed (`analysis/103` §4.3).

**Target results of L-01, L-09 and L-12 (Task 103-Final-2, 2026-12-09).** The
harness was the `7504b47` build (`vpmtestctl` SHA-256
`434b5058780180e1a8cdb56a8e5db991ae8ab82a90719963987c86d0c18e203e`), the engine
the pinned Xray `1d2987a9…`, and the configuration the P-01 client file
(SHA-256 `5863a2c2…`).

| Row | Result | Evidence |
|---|---|---|
| L-01 | **PASS.** Fake engine that exits 1: exit 3, `VM_ERR_INTERNAL: xray (pid N) exited during startup with code 1`, state `START_FAILED` with no `running=true`, no PID file, lock free, no `.xray-*.json`. Real Xray with an invalid configuration: exit 3, `… exited during startup with code 23`, same residue result | `analysis/103` §5.5 |
| L-09 | **PASS.** Executable non-program: exit 3, `VM_ERR_INTERNAL: fork/exec …: exec format error`, no child, no PID file, lock free, the attempt's runtime configuration gone, the unrelated `.json` unchanged (SHA-256 `a4072c85…` before and after) | `analysis/103` §5.5 |
| L-12 | **PASS.** `cycle --count 20` exit 0 with 20 PIDs and `residue 0`; lock free, no PID file, no runtime configuration, no listener; 12 samples over 60 s all `xray=0`, `socks10801=0`; available memory 54 932 kB before and 62 776 kB after | `analysis/103` §5.5 |

### 10.1. Shared cleanup for lifecycle tests

Unless the row states otherwise: stop the harness with `SIGTERM`; if it does not
exit, stop only the identified Xray child by PID and start time, then the
harness; remove `/tmp/e05-<token>/`; verify no Xray process, a free lock, no
`/tmp/vpnmanager/.xray-*.json`, no PID file and no test listener. Specific cases:

- L-06: the foreign Xray was started by the test and is stopped manually after
  the refusal is recorded.
- L-07: the lock holder is stopped only after the refusal is recorded.
- L-11: the surviving Xray is stopped manually by the identified PID and start
  time; the lock release is then verified with `lockprobe` before any further
  start. Its inherited descriptor and the lock file are handled by §6.4.
- L-12: cleanup is the residue assertion itself; no extra step.

Preflight and OpenWrt tests change no state except the runtime directories and,
when separately approved, the PF-06 installation. Their cleanup is the same
residue check, followed by §13.

## 11. OpenWrt-specific checks

Preconditions: PF-01…PF-05 passed; PF-06 ran when the test needs `vpnmand`; the
monitor is active. A row whose product path is blocked says so explicitly.

| ID | Check | Procedure | Measurable expected result | Evidence |
|---|---|---|---|---|
| E05-O-01 | ARM64 execution | `uname -m`; run `/tmp/e05-<token>/xray version`, `vpnmand -version`, `vpmtestctl --version` | `aarch64`; each binary executes and prints its version; no `Exec format error` | Output, `hexdump -C` of the ELF header's first 20 bytes if needed |
| E05-O-02 | `/proc` inspection | `cat /proc/self/stat`; `readlink /proc/self/exe`; `hexdump -C /proc/self/cmdline`; while Xray runs, `cat /proc/<xray_pid>/stat` and `readlink /proc/<xray_pid>/exe`; then the L-06 refusal must name that PID | Start-time field 22 parses for self and for Xray; `exe` resolves to the test binary; `cmdline` is NUL-separated; the manager identifies the live Xray without the PID file | Outputs; L-06 error text |
| E05-O-03 | BusyBox and musl compatibility | Start and stop the harness and Xray; run the init script's `start`/`stop` path if PF-06 ran; `ls -l /lib/ld-musl*` | No missing-library or missing-applet error; no BusyBox syntax error; binaries are static (no dynamic loader needed) | `logread`, harness log, `ls` output |
| E05-O-04 | `flock` and inherited descriptor (**M-03**) | With Xray running: `ls -l /proc/<xray_pid>/fd`; `lockprobe /var/run/vpn-manager/xray.lock` from an independent process; `cat /proc/locks` recorded as **supplementary diagnostics only**; stop, then probe again | (1) A descriptor resolving to the lock file is **open** in the Xray process; (2) an independent non-blocking `flock` on that file **fails** while Xray holds the inherited descriptor; (3) after Xray exits and every inherited reference closes, the same independent probe **succeeds**. **`/proc/locks` is not used as proof and no PID representation is asserted**: the parent acquires the lock and only the descriptor is inherited, so a `FLOCK` row naming the Xray PID is neither required nor accepted as evidence, and its absence is not a failure | `ls -l /proc/<pid>/fd` before and after, the three probe results with exit codes, `cat /proc/locks` marked supplementary |
| E05-O-05 | Process ownership and parent/child | `cat /proc/<xray_pid>/stat` (field 4 PPID); `readlink /proc/<xray_pid>/exe` | PPID equals the harness PID; `exe` equals the test Xray path; start time matches. **`vpnmand` as parent: verified in Task 103** — PPID equals the `vpnmand` PID (`analysis/103` §4.3) | `stat`, `exe`, `ps` |
| E05-O-06 | procd controls only `vpnmand` (**M-06**) | `ubus call service list '{"name":"vpnmanager"}'`; `ubus call service list`; `ls /etc/init.d`; `ps`; `/proc/<vpnmand_pid>/task/<tid>/children` for every thread | Exactly one `vpnmanager` instance with the approved command; no `xray` service object; no Xray init script; no Xray process started by procd. **In Task 79 no Xray is a child of `vpnmand` at all**, because `xray.Component.Start` starts nothing (§11.1) — the expected child set is empty and its emptiness is recorded, not treated as a failure | ubus JSON, `ls`, `ps`, children file |
| E05-O-07 | Xray ownership: procd boundary versus manager behaviour (**M-06**) | **Run 1 — procd, C-1:** with the service running, sample `ps`, the children file of the `vpnmand` PID and `ubus call service list '{"name":"vpnmanager"}'`; confirm no `xray` child exists (Task 79 starts none); `kill -KILL <vpnmand_pid>`; sample the same commands plus `logread` for 60 s. **Run 2 — manager, C-2, harness:** separately, with a harness-owned Xray, kill that Xray and observe 60 s (L-02…L-04) | **C-1:** no `xray` process exists as a child of `vpnmand` before or after the kill; procd respawns `vpnmand` only (O-08) and never starts or restarts Xray; no Xray appears at any sample. **C-2 (harness only):** the manager publishes `DEGRADED/ENGINE_DOWN` and does not restart. **C-3, `procd → vpnmand → Xray`: available since Task 103** — with a configuration present the daemon starts and owns the child, and an unexpected child exit degrades without restart (`analysis/103` §4.3). The runs are still reported separately, each with its own claim level | `ps` and children samples, `ubus` JSON, `logread` window, harness state file; the claim level stated per run |
| E05-O-08 | procd service lifecycle of `vpnmand` only (**M-06**) | `/etc/init.d/vpnmanager start`; `status`; `running`; `stop` (measure duration); `start`; `restart`; `kill -KILL <vpnmand_pid>` and observe procd respawn. Additionally, with a harness-owned Xray alive, run `stop` and check that the Xray is untouched; then stop it **through the harness** as a separate C-2 step | Stop completes within `term_timeout 20` and exits 0; `vpnmand` gone; `start`/`restart` yields exactly one instance; respawn yields a new `vpnmand` within the approved 7 s measured as `Δ_submit` (`analysis/103` §2.3), still one instance. **Xray is not part of this procd claim.** The Task 79 run started and owned no Xray, so `stop` there removed none; since Task 103 the daemon does own the child, and shutdown stops that child as a **product** result (`analysis/103` §4.3), which is a different claim from procd supervision. A harness-owned Xray alive across `stop` must still be alive afterwards, and its shutdown is recorded separately as harness-level evidence | Timestamps, `ubus service list`, `ps`, exit codes; the harness Xray stop as its own line |
| E05-O-09 | Runtime paths and permissions | `ls -ld /tmp/vpnmanager /tmp/vpnmanager/tx /var/run/vpn-manager /var/log/vpnmanager /var/log/vpnmanager/xray`; `ls -l /var/run/vpn-manager/xray.lock /var/run/vpn-manager/xray.pid`; `ls -l /tmp/vpnmanager/.xray-*.json` | Directories `0700` except `/var/log/vpnmanager` `0755`; lock and PID `0600`; runtime config `0600` while running and absent after stop; `/var/log/vpnmanager/xray` is absent in Task 79 (the child writes to the daemon's stderr/syslog) and is recorded as such, not invented | `ls -ld`, `ls -l` |
| E05-O-10 | Persistent Xray configuration on flash | Create a marker in `/tmp`; after every scenario: `find /etc -newer <marker>`; `df /overlay`; `ls -l /etc/vpnmanager/xray`; compare the PF-01 baseline | **Since Task 103 (C-3)** the only engine configuration under `/etc` is the approved `/etc/vpnmanager/xray/config.json` (`0600`, Q-3), and a start adds nothing new under `/etc`; no `/etc/xray` and no other Xray configuration anywhere; the only new persistent paths, when the service runs, are the recorded Bootstrap files `settings.json`, `last-good/` and `backup/`; overlay use is accounted for and removed in rollback | `find`, `df`, baseline diff |
| E05-O-11 | Router network availability | Before, during and after: `ping -c 3 1.1.1.1`; resolver query against `127.0.0.1`; HTTPS 204 check with `curl` | All three succeed at every sample; no route, DNS or WAN change | Outputs with timestamps; monitor status |
| E05-O-12 | No bypass launch path | `ls /etc/init.d`; `ls /etc/rc.d`; `crontab -l`; `ps`; `grep '/usr/bin/xray' /etc/init.d/* /etc/rc.local 2>/dev/null` (read-only) | No Xray init script, rc.d link, cron entry or script that launches Xray; only the single launcher exists in the product | Outputs |

### 11.1. Source-verified limitation of Task 79 (M-06) — superseded by Task 103

**Task 103 status:** the limitation below was true at `92fd90e` and is kept as
history. Since `5294f21` the component starts the engine from the approved
persistent configuration, so `xray` can be a child of `vpnmand` and the C-3 rows
above are executable; the measurement in `analysis/103` §4.3 is the record.

The separation above is not a test-design choice; it follows from the code at
`92fd90e86df04654df5e45556c5e2b701894f9e8`, inspected for this correction:

1. `internal/xray/process.go` — `ProcessManager.Start` is the only code that
   launches Xray, and it is reachable only through a direct call.
2. `internal/xray/process.go` — `Component.Start` does **not** call it. It checks
   the paths, acquires the lock, runs the foreign-process check and releases the
   lock: it starts nothing, because Task 79 has no generated configuration.
3. `cmd/vpnmand/main.go` — the daemon registers `xray.NewComponent(xrayMgr)` and
   calls `core.Start`, so the Xray entry point the daemon actually invokes is
   `Component.Start`. No product code path calls `ProcessManager.Start`.
4. `Component.Stop` forwards to `ProcessManager.Stop`, which stops only a child
   that instance started; with no child the call is a no-op.

Consequences carried into this plan:

- The complete product path `procd → vpnmand → Xray` is **not implemented**, so
  Xray start and stop through `vpnmand` is **no longer blocked** (Task 103) and is verified separately (`analysis/103` §4.3); a harness row still does not claim
  it.
- A `vpnmanager` service stop cannot be evidence that Xray stopped, and a
  `vpnmanager` respawn cannot be evidence that Xray restarted.
- Xray start, stop, lock and temporary-configuration behaviour is verified only
  through the explicitly identified harness (C-2, §7), and is labelled
  harness-level.
- `ProcessManager.Start()` *can* start Xray when called; that capability is what
  the harness exercises. It is not a product launch path.

No test in this plan invents a launch path, and Task 79 is not modified to create
one. D-16 is unchanged.

## 12. Execution sequence and budget

| Phase | Tests | Estimated time |
|---|---|---|
| 1. WSL2 preflight and monitor | PF-07, PF-08 | 10 min |
| 2. Device preflight | PF-01…PF-05 | 10 min |
| 3. Install (separate approval) | PF-06 | 10 min |
| 4. Protocol tests | P-01…P-07 | 7 × 4 min ≈ 28 min |
| 5. Lifecycle tests | L-01…L-12 | 25 min |
| 6. OpenWrt tests | O-01…O-12 | 25 min |
| 7. Rollback and baseline verification | RB-01…RB-05 | 15 min |
| **Total** | | **≈ 2 h** |

Rules: one scenario at a time; no parallel scenarios; a failed scenario is not
retried in the same window; the next scenario does not start until cleanup
verified. A failed preflight ends the window before any change.

## 13. Rollback and baseline restoration

| ID | Step | Expected result |
|---|---|---|
| E05-RB-01 | Stop the harness-owned Xray first (§9.4), then the service if it was started: `/etc/init.d/vpnmanager stop`; wait up to 25 s; verify no `vpnmand`, no lock holder, and that no Xray remains anywhere | Service stopped; no `vpnmand`; lock free; the runtime configuration of this run gone. **Before Task 103 the service started no Xray** (§11.1); since Task 103 it owns the child, and its `stop` stops that child as a product result (`analysis/103` §4.3). A surviving Xray would be a harness or manual process and is handled by the harness/probe steps, not by procd |
| E05-RB-02 | Stop WSL2 helpers and monitor: `wsl-side.sh stop <token> <scenario> <port>`; `monitor-stop`; verify units, cgroups, listeners and helpers absent | Clean WSL2 side |
| E05-RB-03 | Remove test-created state exactly and preserve everything pre-existing (**M-01**). Read `baseline/runtime-inventory.txt`. (1) Delete by exact path only the files PF-06 recorded — the Test Build manifest entries — **and** the runtime files created by this run, each matched against the inventory first. (2) Remove `/tmp/e05-<token>/`, created by this window. (3) For `/tmp/vpnmanager`, `/var/run/vpn-manager`, `/var/log/vpnmanager`, `/etc/vpnmanager`: remove a directory **only** if it was absent in the inventory, was created by this run and is empty; otherwise leave the directory and remove nothing but the named test files. (4) **Restore nothing:** this plan never modifies a pre-existing file, so no backup or restore step exists. If a post-test SHA-256 of a pre-existing file differs from the inventory, record it as an unexplained structural change (§13.3), stop and do not repair it. (5) Do **not** use `rm -rf`, `find -delete`, globs or `rm -f DIR/*` on any shared directory. (6) On any unknown or unexpected entry: stop, preserve, record, report | Every manifest path and every test-created runtime file is gone; every pre-existing entry still exists with its recorded SHA-256; every pre-existing directory not created by this run still exists; **no pre-existing, unknown or active-state file was removed**; any unexpected entry is listed as `preserved` with its reason; the post-cleanup inventory equals the pre-test inventory for every path the test did not own. **Evidence:** pre- and post-`runtime-inventory.txt` diff; a removal log naming each exact path with the inventory entry that justified it; a post-test re-hash of every pre-existing file compared with its inventory value; `recovery.log` |
| E05-RB-04 | Verify network state in **two layers** against the baseline (**M-04**). Repeat the full PF-01 capture verbatim: `nft list ruleset` complete text → `baseline/nft-after.txt`; `ip -details addr show`; `ip rule show`; `ip route show table all`; `cat /etc/resolv.conf`; `ubus call service list`; `ubus call network.interface dump`; `netstat -ltnup`; `free`; `df -h /tmp /overlay`; `boot_id` | **Layer A (structural) passes:** every table, chain, hook, priority, policy, rule, interface, address, link flag, route, `ip rule`, resolver entry and configuration key is identical; **no** layer-A difference remains. **Layer B (dynamic) reported:** only the fields explicitly listed in §13.1 may differ — nftables packet/byte counters, `valid_lft`/`preferred_lft`, route `expires`, ubus `uptime`/`statistics`, service `pid`/`uptime` — and each difference is attributed to its listed field. **Diagnostic-only captures of §13.2** (`netstat -ltnup`, `free`, the `df -h` usage figures) are retained and reviewed separately; they create **no** dynamic exception, are not layer-B fields and cannot authorize a difference. `boot_id` unchanged; no `vpnmand`, no lock holder, no test listener. **A correct run must not fail because a counter or a PID moved, and normalization must not be able to hide a structural change.** Each remaining difference is classified per §13.3. **Evidence:** the full unmodified before/after files, the unmodified raw `diff -u` output, the normalized layer-A files and their diff, and `baseline/README.txt` naming each layer-B field and each structural verdict |
| E05-RB-05 | Write the recovery report: every step's status, residue found, verdict `ok` or `incomplete:<steps>` | Report exists even if a step failed; unconfirmed items are named, not hidden |

**Tooling note (Task 83, updated in revision 8).** PF-06 uses
`tools/test-install.sh`, so rollback uses `tools/test-remove.sh` in its ordinary mode: it removes only payload whose
SHA-256 still matches and leaves `/etc/vpnmanager`, logs and runtime files in
place. `tools/test-remove.sh --all` is **not** an RB-03 step, because it deletes
the six managed roots including `/etc/vpnmanager`; it is permitted only when
PF-01 recorded all six roots as absent and this window created them. Either way
the RB-03 removal log still names each path, and no script substitutes for
matching every deletion against the inventory. Since Task 95 the remover reads a
managed root's numeric owner through the platform-native BusyBox `ls -n` instead of
the `stat` binary this firmware does not provide, and refuses when no numeric uid can
be read (`analysis/95-e05-audit-reconciliation.md` §3).

### 13.1. Two comparison layers (M-04)

Every capture is stored **raw and unmodified**, before and after, and is the
evidence of record. Comparison happens in two separate layers on top of that raw
evidence; no raw file is edited and no capture is replaced by a summary.

**Layer A — structural state. Must be identical.**

- nftables tables, chains, hooks, priorities, policies and every rule;
- interface existence, configuration, addresses and link state;
- routing tables and every route;
- policy-routing rules;
- the resolver configuration;
- relevant network and service configuration.

After the window, every structural field is compared against the stable PF-01
baseline. Any layer-A difference is a test failure and a stop condition (§6.2),
with one exception only: the fields explicitly listed in layer B below.

**Layer B — dynamic observations. Raw retained, equality not required.**

These are inherently volatile; a correct run must not fail because they moved.
Only the named field is excluded, and every exclusion keeps a structural check.

**The table below is the sole dynamic-field allowlist.** It is fixed before the
window and is the only authority on which fields may differ without being treated
as structural. §13.2 and §13.3 add no exception, and no observation made during
the baseline capture or during a run may extend, narrow or reorder it.

| Capture | Exact excluded field | Why it is dynamic | Layer-A check that still applies |
|---|---|---|---|
| `nft list ruleset` | the numbers in `counter packets N bytes M` | Counters advance with any traffic | Tables, chains, hooks, priorities, policies, rule order, match and target expressions and `# handle` values must all be identical; a changed handle means a chain or rule was recreated and **stops** the window |
| `ip -details addr show` | `valid_lft` / `preferred_lft` values | Lease timers count down | Interface, address, prefix, flags, link state and the *presence* of the lifetime fields must be identical |
| `ip route show table all` | `expires Nsec` values | Cached-route timers count down | Table ids, destinations, gateways, devices, protocols and metrics must be identical |
| `ubus call network.interface dump` | `uptime` and the `statistics` sub-objects | Interface age and traffic counters advance | Every other key — interface names, `up`, `proto`, `device`, addresses, routes, DNS — must be identical |
| `ubus call service list` | `pid` and `uptime` arrays | PIDs and process age change | Service names, instances, command lines, triggers and respawn configuration must be identical |
| `cat /etc/resolv.conf`, `boot_id` | none | Static, or unique by definition | Must be byte-identical; any change is layer A |

Rules for every excluded field:

1. It is named exactly as above; no other field may be excluded. The list is
   closed: it is fixed before the window and is never extended by a difference
   observed during baseline capture or during a run (PF-01, §13.3).
2. Its layer-A counterpart is still checked, so the exclusion cannot hide a
   removed or altered table, chain, rule, address, route, interface or
   configuration key.
3. Normalization is a substitution of a **named field value**, never a deletion of
   lines and never a narrowed diff range. Deleting output could hide a structural
   change and is forbidden.
4. The normalized files exist only to compute the layer-A verdict; the raw files
   remain the evidence.
5. A field that cannot be normalized reliably is not normalized — see §13.2.

### 13.2. Captures with no reliable normalization

For these, no line-by-line equality is required and no normalization is attempted:
the raw output is retained **for investigation**, and the layer-A claim rests
entirely on the separate structural check in the third column. Diagnostic-only
status creates **no** exception to structural equality and does **not** qualify as
an expected dynamic change (§13.3): diagnostic evidence may **explain** a
difference but can never **authorize** one. Memory and disk-usage figures are
not layer-B fields and are not added to §13.1.

| Capture | Classification | Separate structural check |
|---|---|---|
| `netstat -ltnup` | Diagnostic only — queues, inodes, PIDs, program names and socket state change constantly and cannot be normalized safely; not a layer-B field | `netstat -ltn` reduced to the sorted set of `local address:port` for LISTEN sockets, compared as a set before and after; the raw `-ltnup` file is retained unmodified |
| `free` | Diagnostic only — memory usage is volatile by nature and is **not** a layer-B field | None needed for equality; the resource bound remains the stop condition on `MemAvailable` (§6.2) |
| `df -h /tmp /overlay` | Diagnostic only for the usage figures, which are **not** layer-B fields | Filesystem identity and mount point (`df /tmp /overlay`, first two fields) must be identical; the usage figures are retained as diagnostic evidence and exclude nothing |

A capture is diagnostic-only because no reliable normalization exists for it —
never because a difference was observed in it. Diagnostic status does not relax
equality for any structural field: the separate structural check above carries the
layer-A claim, and no command may be moved into this table to accommodate an
observed difference. A claim of restoration is never based on one of these
captures alone.

### 13.3. Classification of observed differences

Every remaining difference is classified before restoration is declared:

| Class | Definition | Action |
|---|---|---|
| **Expected dynamic change** | A difference confined strictly to a field explicitly listed in §13.1, and to nothing else | Permitted only in that field; recorded with the field name and the reason it is dynamic. A diagnostic capture of §13.2 may explain a difference but cannot authorize one, and this class never covers a field that §13.1 does not list |
| **Permitted temporary test-owned change** | A change this plan declares: a test-created runtime file, a test listener, the transient harness-owned `xray` process, the PF-06 installed files | Must be gone after RB-01/RB-03; if still present, rollback is **incomplete** |
| **Unexplained structural change** | Any layer-A difference with no declaration above — an `nft` rule, handle, address, route, `ip rule`, resolver entry, interface or service state; also a pre-existing file whose SHA-256 changed | **Stop.** Investigate before any retry; the window is not reported as restored; the difference is named in the report |
| **Pre-existing state that must be preserved** | State recorded in the stable baseline that the test did not create — for example an existing table, interface or service configuration reported by the owner | Must still be present and unchanged after the window; it is not itself a permitted difference and never becomes an exception. A field that keeps differing across the two pre-test captures is baseline instability, handled by PF-01 before any change, not by this class |

The double PF-01 capture assesses baseline **stability only**. It never defines,
widens or reorders the layer-B allowlist: §13.1 is fixed before the window, and a
structural field that varies between the two captures makes the baseline unstable,
which is repeated once and then reported as a stop condition before installation —
never reclassified as dynamic. Because no class above adds an exception, an
unexplained structural difference always remains a failure and a stop condition
(§6.2). The window never claims full network restoration from line counts or
partial summaries; it claims exactly what the layer-A comparison shows.

If the router was reachable only through the tested path and access is lost, do
not reboot. Record the state as unconfirmed, wait for the approved access path
and repeat only the read-only residue check. A reboot needs separate approval.

## 14. Evidence and reporting

The repository receives this plan and, after execution, a separate English
execution report. Raw evidence stays outside the repository (the full capture
files, not summaries, are the evidence of record for M-01 and M-04):

- `run.log` — every command, exit code and timestamp;
- `baseline/` — PF-01 outputs before and after, `nft-before.txt` and
  `nft-after.txt` in full, `runtime-inventory.txt`, `proc-inventory.txt`,
  `service-inventory.txt`, the unmodified `diff -u` results and `README.txt`
  classifying each difference per §13.1;
- `configs/` — rendered configs and their SHA-256 (test-generated secrets; do not
  publish);
- `per-test/<ID>/` — status JSON, process and `/proc` snapshots, curl output,
  downloaded hash, logs, residue listing;
- `monitor.log`, `monitor.status` — the external observer;
- `install-manifest.txt` — path, mode, owner, SHA-256, pre-existing flag;
- `recovery.log` — RB results and verdict.

The execution report must state, per test: PASS / FAIL / BLOCKED / NOT RUN, the
actual measured values, the evidence path, and any deviation from this plan. It
must not use a PASS for a test that was skipped, and must keep *verified in test
environment* separate from *verified on target router*.

Secret handling: all UUIDs, passwords, REALITY keys and certificates in this
window are generated test values. They are still not committed, not pasted into
the report, and not included in screenshots. User subscription data is never
used.

## 15. Traceability

| Requirement / specification | Covered by |
|---|---|
| REQ-172 — single managed Xray, `flock`, FD through `execve`, PID file diagnostics only, `respawn 3600 5 5`, retry exhaustion at `DEGRADED/ENGINE_DOWN` | O-04, O-06, O-08, L-05, L-07, L-11, L-12 |
| D-16 — unexpected child exit, daemon survives, no automatic restart, explicit recovery | L-02, L-03, L-04, O-07 |
| `analysis/52` §7.1, §7.4 — procd configuration, service states, `term_timeout 20` | O-06, O-08 |
| `analysis/52` §8.2, §8.2.1 — lock, descriptor, second launcher, orphan refusal | L-05, L-06, L-07, L-11, O-04 |
| `analysis/52` §9.1, §9.3 — runtime paths, modes, absence of a permanent configuration in `/tmp` | O-09, O-10 |
| `analysis/52` §16.2 — Level 2 procd Integration Test limits | PF-06, O-06, O-08, RB-01…RB-04 |
| `analysis/71` §4.2–§4.7 — init actions, signals, respawn, reload, lock ownership | O-06, O-08, O-12 |
| `analysis/23` scenarios 146–152 — concurrent launch, held lock, release/reacquire, PID file, FD, permissions | L-05, L-07, L-11, L-12, O-04, O-09, O-12 |
| `analysis/23` W-06 — protocol checks | P-01…P-07 |
| `analysis/78` §19 — seven protocol baselines and the WSL2 helper topology | P-01…P-07, PF-07 |
| Task 79 TOCTOU and cleanup review | L-08, L-09, L-10 |
| M-01 — no modification of pre-existing files; exact-path cleanup only | PF-01 (inventory), PF-04, PF-06, O-09, RB-03, §6.4 |
| M-02 — lock persistence kept apart from orphan detection | L-11, L-06, L-07, §10 |
| M-03 — inherited descriptor; `/proc/locks` supplementary only | O-04 |
| M-04 — layer-A structural equality with named layer-B dynamic exclusions | PF-01, RB-04, §13.1–§13.3 |
| M-05 — Task 78 Xray integration configurations are not product scope | §4.2, P-01…P-07 |
| M-06 — procd service lifecycle, harness lifecycle and product integration separated | §1.5, §11.1, O-06, O-07, O-08, L-03, L-11 |
| Task 79 source inspected for M-06 (`92fd90e`) | §11.1 — historical: at that source `Component.Start` started nothing and no product path called `ProcessManager.Start`; superseded by Task 103 (`analysis/103` §4) |
| M-07 — preflight detects existing processes, locks and runtime state | PF-01, PF-05 |
| D-04 — approved product protocol scope, unchanged by this plan; extended separately by Task 134 (Hysteria2 and Xray JSON) | §4.2 — no test row widens it |

## 16. Open questions and approval gates

1. **Combined E-05 vs split E-05 (B-2) — decided: split (a), approved by the
owner on 08.12.2026.** Task 103 then added the product start path, so the split
is no longer a technical necessity; the decision and its scope stand as approved,
   and C-3 now has its own executed rows. C-1 and C-2 are separate verification stages;
   Task 103 added the product launch path and executed C-3. Options considered:
   - (a) split window: harness-level `ProcessManager` verification plus
     procd-level `vpnmand` verification, with the combined
     `vpnmand → Xray` path deferred to the phase that adds a start entry point;
   - (b) postpone E-05 until that phase exists.
   The plan was written for (a) and now follows the approved decision.
   Trade-offs, kept as the rationale for the choice: **(a)** opens the window
   now and gives C-1 and C-2 evidence for the singleton, lock, orphan refusal,
   startup window, stop escalation and the D-16 code path, but it never observes
   `procd → vpnmand → Xray` and cannot raise the product integration claim;
   **(b)** produces one combined result later, at the cost of keeping E-05
   BLOCKED through the whole product-launch task and of a larger, riskier
   window. The split does not widen either stage: C-2 and C-3 keep the scope in
   §1.5, and `analysis/93-e05-c1-execution-task.md` states the C-1 steps.
2. **Installation (B-1) — decided: PF-06 Method A, the Test Build tooling.**
   The selected method is `tools/test-install.sh` for installation and ordinary
   `tools/test-remove.sh` for removal; both are in `main` (`56f385c`, source
   `3b16e83`). The manual PF-06 copy is **not** a pending alternative and is not
   offered as a choice: it remains here only as the rejected historical option
   described below. The selection is a method decision, not an installation
   authorization — PF-06 still runs solely inside an owner-approved test window,
   under the separate installation approval §6.1 names.
   Trade-off that decided it: the tooling records a manifest, refuses unmanaged
   targets, verifies SHA-256, preserves data on ordinary removal and is
   host-tested, but it installs ten paths (including LuCI) rather than four; a
   manual copy would be minimal and reviewable by hand but leaves no manifest and
   no tested recovery. Both methods would need the `vpmtestctl` harness for C-2,
   which is copied to `/tmp` and never installed.
3. **Harness (B-3) — closed.** The §7 contract is `cmd/vpmtestctl` in `main`
   (`56f385c`, source `3b16e83`; `PASS=28 FAIL=0 BLOCKED=1`). It was independently
   reviewed and merged in Task 85, so no second harness is needed; a new one would
   only be justified by a documented defect in this tool.
4. **`AGENTS.md` size (B-4) — closed.** The 8 000-character limit named in the
   original Task 80 statement does not apply to `AGENTS.md`. The file is updated
   with the code and comment language rule (§17) and no approved rule is
   shortened or removed; nothing further is required here.
5. **Owner's active network path (B-8).** Confirm that the router has no active
   VPN/tunnel that the window may disturb, and that the SSH path does not depend
   on the engine under test. **The owner confirmed both on 08.12.2026**, which
   closes the confirmation part of B-8; PF-05 still records the actual state at the
   start of the approved window, and an unexpected active VPN/tunnel or a dependent
   SSH path aborts the window.
6. **Reboot, autostart, package operations (B-9).** Not part of E-05; a separate
   window is required.
7. **Time and access.** Confirm the maintenance window, the alternative access
   path and the person available to restore access.

## 17. `AGENTS.md` review and update

`AGENTS.md` was reviewed and **updated** in Task 80. That change is approved and
is imported unchanged into this branch, so the rule below is current repository
state, not a proposal.

### 17.1. Change made

Task 80 added the subsection `2. Language policy → Code and comment language`. It
requires English for all Go comments (inline, doc and exported API
documentation), prohibits Russian comments in Go files, keeps identifiers, log
messages, error messages and test names in English except for approved localized
UI strings, and prohibits unrelated mass rewrites while requiring that Russian
comments touched by a change be converted.

It is a general repository rule and lives in `AGENTS.md`, not only in this plan.

### 17.2. Existing rules preserved

No approved instruction was shortened, reordered or removed; the file grew. The
8 000-character limit named in the original Task 80 statement was confirmed by
the owner not to apply to `AGENTS.md`, closing B-4. The new subsection sits
inside §2, which already required English for source comments, and does not
duplicate or contradict any other rule.

### 17.3. Go source scan

The rule already existed in substance in §2 and is currently **violated by the
existing code**. The scan at the Task 80 baseline found:

| Metric | Count |
|---|---|
| Go files scanned (`find . -name '*.go'`, excluding `.git`) | 57 |
| Go files containing Cyrillic | 41 |
| Lines containing Cyrillic | 895 |
| Of those, comment lines (`//`, `/*`, leading `*`) | 593 |
| Of those, non-comment lines (string literals, format strings, test messages) | 302 |
| Go files corrected by this task | 0 |

**No Go file was modified.** Converting 593 comments across 41 files is a mass
rewrite: it is forbidden by the rule this task adds, forbidden by the task's own
instruction not to rewrite unrelated files, and it would alter user-visible
error strings and test failure messages among the 302 non-comment lines, which
needs its own verification pass. The backlog is recorded here and carried as an
open item for a dedicated migration task, applied under the new rule to files
that are edited anyway.

This is a reported, deliberate deferral — not a claim that the repository is
compliant today.

## 18. What this document does not establish

**Superseded for execution status by Task 103 and Task 103-Final-2.** The
statements below described revision 8, before the window ran; they are kept as
history. The executed results are in `analysis/103`.

- It is not evidence that any test was executed. No router command was run.
- It does not raise E-05 above BLOCKED.
- It does not verify `vpnmand`, Xray, procd, `/proc`, BusyBox, musl or ARM64 on
  the device.
- It does not change Task 79, `main`, the router, the WSL2 configuration,
  Windows, Hyper-V or any app.
- It does not authorize installation, service changes or the test window. Each
  remains an explicit owner decision.

## 19. Readiness checklist and recommended follow-ups (Task 83)

Nothing below is approved by this document; each row is a proposal.

| Order | Task | Why first | Depends on |
|---|---|---|---|
| 1 | *(done in Task 85)* Merge of `task-72-testbuild-adapt` (Test Build installer/remover and `vpmtestctl`) | Closed B-1 and B-3 and made the window reproducible from `main` | — |
| 2 | *(done in Task 90)* Freeze the E-05 commit and record the artifact pins | B-7 named the exact tested commit `3fde361` and PF-03 matched it on the device (§5) | — |
| 3 | Owner decision §16.7 | Still needed: the access path only. §16.1 (split form) was approved on 08.12.2026; §16.2 (installation) and §16.5 (B-8) were decided and confirmed earlier | — |
| 4 | *(done in Task 103, Task 103-Final and Task 103-Final-2)* The E-05 window itself | Executed C-1, C-2 and C-3, then the remaining mandatory rows (`analysis/103`) | 1–3 |
| 5 | *(done in Task 103)* The product launch path (`Component.Start`) | C-3 and the combined product test now exist and were executed | Separate architecture task |

Still requiring owner approval: the E-05 window
and its date, and the alternative access path (§16.7). The split form (§16.1) was
approved on 08.12.2026; the installation method (§16.2) and the B-8 confirmation
(§16.5) were decided earlier. **Owner confirmation that no active VPN or affected path
is disturbed was received on 08.12.2026** and is recorded in §§5, 5.1 and 16, so it
is no longer outstanding. PF-05 still captures the target state at the start of the
actually approved window, and an unexpected active VPN/tunnel or an SSH path that
depends on the tested engine aborts that window rather than being accepted.
