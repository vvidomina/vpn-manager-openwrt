# VPN Manager Development Roadmap

**Status:** Execution roadmap. The historical baseline is `main` commit
`77f72d82aee7e9fd6b4afab1f46ed81d7f116737`. Phase 2 (Xray runtime and process
ownership), Phase 3 (subscription import and server registry) and Phase 4
(profile model and Xray configuration compiler) are accepted and merged into
`main`. Phase 4 was accepted by the owner on 20.12.2026 and merged by Task 169
(`analysis/14` §1.7, `analysis/141`, `analysis/173`). Task 165 (19.12.2026) recorded the D-06 Option 1 boundary (full staged
apply/trial/commit/rollback and Transaction Manager belong to Phase 6).
Task 165-F1 (20.12.2026) added the target closure evidence in
`analysis/167`: exact product-generated `direct_on_failure=false` traffic with
only one approved loopback SOCKS inbound (healthy VPN, all-down blackhole, no
WAN leak, recovery); C-14 full 19,862 s stable reset and respawn; current-build
LuCI Observatory fault states (8 scenarios, 0 console errors); W-03 remaining
criteria individually PASS with measurements and no invented threshold; and
upgrade/sysupgrade scope reconciliation without any upgrade/sysupgrade/reboot
operation. **Task 165-F1 is accepted by the owner** (20.12.2026, Task 167;
commit `93c512e`, `analysis/14` §1.6, `analysis/169`). C-11's original target
result remains historically **FAIL** (installed `apk-tools 3.0.5` ignores
`pre-deinstall` exit in purge); the owner classified it as an external
`apk-tools` platform issue, not a VPN Manager implementation defect, and
accepted it as an external platform limitation for the current development
stage, with test-install/test-uninstall as the required package lifecycle
verification methods until release and a pre-release reassessment; no
apk-tools change or workaround was made. T-08/T-14 remain PARTIAL under their
normative expected results (unsafe-removal refusal not met; full
sysupgrade/reboot and previous-release upgrade are Phase 8/9 scope).
Task 168 (20.12.2026) completed safe target verification on the production APK:
C-01, C-02, C-07, C-08 and C-10 are PASS within their recorded scopes, the
historical Task 152 blackhole wording is clarified (disposable harness copy
with test-only modified `fallbackTag`, not product-generated
`direct_on_failure=false`), and the router was restored and verified.
**Task 169 (20.12.2026) — Phase 4 ACCEPTED BY OWNER (acceptance date 2026-12-20):**
the owner accepted Phase 4 with the explicitly accepted external `apk-tools 3.0.5`
limitation (`analysis/14` §1.7), and Task 169 merged the accepted Phase 4 work from
`work` into `main` by fast-forward. C-11 remains a historical target FAIL (not a
VPN Manager implementation defect; not relabelled PASS); T-08 and T-14 remain
PARTIAL under their normative criteria (previous-release upgrade, sysupgrade and
reboot remain Phase 8/9 scope); the minimum Phase 4 engine-slice exit gate is
satisfied. Residual risk: a failed pre-deinstall hook may not prevent package
removal and a live process may remain. Before release, verify the exact target
package-manager version and upstream fix status and repeat the relevant lifecycle
test; acceptance does not claim the defect is fixed. Phase 5 and later phases were
not accepted at that stage; Phase 5 was accepted by the owner on 21.12.2026 in
Task 181 (`analysis/14` §1.9) and remains subject to its retained residual
verification risks. Later phases are not accepted (`analysis/141`, `analysis/171`,
`analysis/172`, `analysis/173`, `analysis/174`).
**Target:** Xiaomi AX3000T, OpenWrt 25.12.6, `mediatek/filogic`, `aarch64_cortex-a53`, APK package ecosystem.
**Product scope:** U9 v1. This roadmap sequences implementation; it does not amend approved requirements or authorize router-side changes.

## 1. Product outcome

Deliver a LuCI-based VPN Manager that lets a user import a subscription containing supported VLESS, VMess, Trojan and Hysteria2 links or Xray JSON outbounds, select a server strategy/profile, enable VPN for client devices, and understand the actual service and routing state without managing Xray or OpenWrt internals. Imported Xray JSON is converted into the typed server model; it is never executed as a configuration.

Xray is the VPN engine. VPN Manager owns subscription parsing, server/profile data, Xray configuration generation, process lifecycle, device policy, network policy, transactions, persistence, diagnostics, and the LuCI experience.

The first complete product path is:

`Subscription → Server Registry → Profile → Xray Config → Xray Validation → Xray Process → Transactional Network Policy → Verified Client Traffic`

The sequence is deliberate: do not build configuration-management UI or a large API surface ahead of a working Xray integration. Do not build installers for components that do not yet exist.

## 2. Verified starting point

The current `main` already contains a useful foundation:

- Go daemon `vpnmand`, Core/component contracts, state model, typed errors, logging, and configuration validation.
- Persistent Storage, atomic writes, bootstrap/default publication, legacy configuration migration, and runtime storage separation.
- Foreground init.d/procd integration and a pure-Go ubus transport.
- rpcd session-based authorization and ACL definitions. W-11 was reported PASS on the target router for its defined scope.
- LuCI ACL/menu files and a minimal Overview page.
- Go host/cross-build setup and tests. The build contract currently uses Go 1.27.4, `CGO_ENABLED=0`, and stripped binaries.

**Implemented and merged, but not verified on the target router:** the Test Build
installer, remover and lifecycle harness — `tools/build-test.sh`, `tools/test-install.sh`,
`tools/test-remove.sh`, the install manifest and the E-05 harness `cmd/vpmtestctl` — are
implemented, host-verified and part of `main` (Task 72 merge `56f385c`, source `3b16e83`).
Their evidence is the host test environment only: at that point no install, removal, lifecycle or harness
check had run on the AX3000T, and E-05 had not been executed. Host results are not target
verification.

**Status change, 2026-12-09 (Task 103):** E-05 was executed on the target through
C-1, C-2 and C-3 (`analysis/103-e05-completion-report.md`). Install, removal, the
procd lifecycle, the respawn and the harness all ran on the AX3000T, and the
product start path now launches Xray under `vpnmand`.

**Status change, 2026-12-09 (Task 103-Final):** the remaining mandatory rows ran
on the same router: PF-07/PF-08, the seven protocol and transport scenarios
through `Component.Start()`/`ProcessManager` (each 1 MiB, HTTP 200, SHA-256
match), O-11 at three samples, and the RB cleanup rows. Every mandatory row of
`analysis/80` §11 now has a result; at that point three of them still had a
recorded deviation (`analysis/103` §5.4: L-01 and L-09 host-only, L-12 reduced to
3 cycles), which Task 103-Final-2 then closed (§5.5). The router is back in its
stopped, clean state. E-05 is ready for owner acceptance;
Phase 2 is not marked complete here, and reboot/autostart were not exercised
because the window forbids them.

**Status change, 2026-12-09 (Task 103-Final-2):** the three rows that still had a
deviation ran on the target. L-01 (startup-window exit) and L-09 (launch failure)
returned exit 3 with the expected error, no child, no PID file, a free lock and
no runtime configuration; L-12 completed all 20 cycles with `residue 0` and a
60 s observation with no process or listener. No deviation remains, the router is
back in its stopped, clean state, and the `nft` ruleset with counters normalised
is byte-identical to the pre-run capture. **The owner accepted E-05 in Task 104;
the Phase 2 exit gate is met** (`analysis/103` §5.4–§5.5, `analysis/104`).

Phase 4 — profile persistence and compilation, deterministic Xray configuration generation, `xray run -test` validation, the Observatory gRPC client, product `observability` status and the `direct_on_failure` configuration path — was accepted by the owner on 20.12.2026 and merged into `main` by Task 169 (`analysis/141`, `analysis/173`). It is implemented and target-exercised within the scopes recorded there: C-01, C-02, C-07, C-08, C-09 (with limitations) and C-10 PASS; C-11 historical FAIL with the owner-accepted external `apk-tools` platform limitation; T-08/T-14 PARTIAL. The process lifecycle — the launcher and `ProcessManager` (`flock` singleton, Start/Stop/Status, D-16 handling) — **is implemented** and merged into `main` (Task 79, merge `995cece`). Since Task 103 the product path `procd → vpnmand → Component.Start() → ProcessManager.Start() → Xray` is implemented and `Target-verified` for the executed E-05 scenarios (`analysis/103` §4.3, §5.2).

The following are **not implemented** in current `main` and must not be treated as working features:

- Device discovery from OpenWrt and device-mode persistence.
- nftables/fwmark/ip-rule/route policy implementation.
- Transaction execution, trial, commit, rollback, and crash recovery.
- Later-phase business ubus handlers for profiles, devices, policy and other
  not-yet-implemented components. Phase 3 subscription and server methods are
  implemented and dispatched through their real handlers.
- Later-phase functional LuCI screens for profiles, devices, policy and other
  not-yet-implemented components. The Phase 3 subscription and server screens
  are implemented but have not been opened in a real browser or verified
  through uhttpd/rpcd on the target router.
- Product APK recipe, install/remove/upgrade scripts, and verified sysupgrade integration.

The historical baseline of this roadmap is `main` `77f72d8`; the latest accepted `main` before Task 104 was `4f175bb` (Task 101/102 merge, 2026-12-09). Task 103, Task 103-Final, Task 103-Final-2 and Task 103-Final-3 were accepted by the owner and merged into `main` in Task 104 (merge commit recorded in the Task 104 report). Task76, Task77 and Task78 have been integrated into `main`; Task77's documentation-governance rules and English documentation set are part of it. Task78 (Xray build integration) is accepted and merged (`c24f8c7`, source `3d1c97a`): stage 1 is `Build-verified` and `Host-verified`, and stage 2B executed the seven mandatory scenarios on the target router, with the limits recorded in Phase 1 below and in `analysis/78-xray-build-integration.md` §19–§20. Task79 is accepted and merged into `main` (`995cece`, source `92fd90e`): the Xray process lifecycle is `Implemented` and `Integration-verified` on the Linux host and `Build-verified` for `aarch64`, but **not** `Target-verified`, and no product path started Xray at that point. E-05 was pending and unverified then; it was executed later in Task 103. Task72's prototype branch `task-72-lifecycle-implementation` is an obsolete historical source branch, not a development base, and is pending deletion after separate owner authorization; nothing is to be taken from it. Its reviewed successor `task-72-testbuild-adapt` (`3b16e83`) holds the only Test Build installer/remover and the E-05 harness, host-verified and independently reviewed, and is merged into `main` in `56f385c`; the E-05 readiness plan is merged in `77f72d8` (source `cb435ce`).

## 3. Execution rules and completion evidence

### 3.1. Work-unit discipline

- `main` is the only permanent branch and contains accepted changes only. `work`
  is the only active task branch: exactly one task may be active at a time, and
  no new task starts while the previous one is unaccepted or unresolved.
- Every implementation task reuses the single `work` branch. Before starting a
  task, run the Git preflight and synchronize `work` with the latest
  `origin/main`; do not create a parallel task branch.
- One task should deliver one coherent, testable increment. Avoid combining
  independent subsystems.
- All code, tests, and directly relevant documentation changes belong in `work`.
- The independent audit reviews the actual diff, code, tests, security
  implications, regressions, and requirement traceability. An agent report is
  evidence to inspect, not proof of correctness.
- The owner explicitly accepts the task before it is merged into `main`.
  Merging requires a successful audit and the owner's explicit acceptance;
  passing review alone does not authorize a merge.
- Merge with history preserved (`--no-ff`), push `main`, and verify that local
  `main` equals `origin/main`. After a successful merge, align `work` with the
  updated `main` by fast-forward only.
- Deleting or recreating `work`, removing worktrees, or any other destructive
  cleanup requires separate explicit owner authorization. If `work` cannot be
  fast-forwarded safely or its state is ambiguous, stop and ask the owner;
  never reset, force-update, overwrite, or delete `work` automatically.
- No task may silently change an approved decision or expand scope. Raise a
  concrete decision request first.
- The owner retains control of router test windows and all changes to the
  target device.

### 3.2. Evidence levels

Use these labels precisely; one does not imply the next:

1. **Specified** — requirement and behavior are defined.
2. **Implemented** — code exists and unit tests cover it.
3. **Integration-verified** — real components interact successfully in a controlled environment.
4. **Build-verified** — reproducible target artifact builds with the intended SDK/toolchain.
5. **Target-verified** — the exact behavior is tested on the target OpenWrt router.
6. **Release-verified** — install, upgrade, removal, recovery, and sysupgrade behavior are verified for the actual package.

A UI control, API method, interface, stub, mock, generated file, or successful compilation alone is not evidence that the underlying feature works.

### 3.3. Vertical-slice rule

Every feature must be implemented through the layers it needs: business logic, persistence, API handler, LuCI interaction, tests, and relevant diagnostics. Add ubus handlers only when their real operation exists. Do not pre-register a broad collection of methods that all return `VM_ERR_UNSUPPORTED`.

Keep the UI incremental: add the real screen and user flow alongside the feature, then refine navigation and visual consistency as the product grows. Do not postpone all UI work to a final phase.

**Note on historical phase references.** Some historical task and phase notes use the phase numbering in effect when those records were written. Their original meaning is preserved. Current responsibilities and sequencing are defined by the active Phase 6–10 descriptions below.

## 4. Development phases

Phases are ordered dependencies, not fixed task numbers. Each phase may be split into several small tasks. Later work must not start by assuming an earlier phase passed its exit gate.

### Phase 0 — Baseline and integration contracts

**Purpose:** Start from the actual accepted code and remove ambiguity before implementing the engine.

Work:
- Reconfirm the current `main` SHA and inspect any newly merged work before each task.
- Use the approved U9 scope, architecture, component contracts, data models, state machines, ubus API/ACL, and test plan as normative sources.
- Reconcile implementation details only where current code demonstrably differs from those sources. Do not reopen closed product decisions.
- Confirm the exact Xray upstream revision and build contract from the accepted Xray build study.
- Define the minimal end-to-end test configuration and test harness needed for Xray runtime work. Keep test listeners loopback-only; do not expose a diagnostic proxy to LAN/WAN.
- Preserve the existing daemon, Storage, ubus transport, and procd foundation unless a concrete defect blocks integration.

**Exit gate:** A small, explicit implementation task can be started without unresolved architectural ambiguity. This phase is not a request for another broad documentation audit.

### Phase 1 — Xray build integration

**Purpose:** Produce and verify the actual engine before building manager features on top of it.

Work:
- Build the approved upstream Xray `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`, using the standard upstream `main/distro/all` registry. The reduced Minimal build was rejected: its measured savings (about 1.99% of the binary and 1.63% of the compressed APK) did not justify dropping VMess/Trojan support or maintaining a local feature-trimmed build.
- Pin and verify the source revision and source archive checksum; record provenance limitations honestly.
- Build the target ARM64 binary with the approved Go/toolchain settings and OpenWrt SDK context.
- Verify ELF architecture, static/dynamic linkage, version/build metadata, required VLESS, VMess, Trojan, REALITY, supported transports, TPROXY, and Observatory capabilities, and binary size.
- Run host-side functional checks and validate representative configurations with the real Xray binary using `xray run -test -c`.
- Verify that the exact target build exposes the required `ObservatoryService` and its expected response fields. Do not infer this from upstream documentation alone.
- Measure binary size and resource use where practical; do not claim throughput or router performance from a build-only test.

**Not in this phase:** APK packaging, install/remove scripts, network policy, or a full LuCI configuration interface.

**Exit gate:** Reproducible target binary; verified source identity; required features and config validation work; no unsupported claims about target runtime.

**Status (2026-12-04, Task 78, revision 2):** `Build-verified` — both architectures built reproducibly from the pinned tree, provenance and static checks recorded, build repeated after the audit corrections. `Host-verified` on AMD64 — 23/23 required configurations accepted by the real binary (including the TPROXY syntax check, which is now part of the mandatory matrix), 7/7 mandatory loopback transfers with matching checksums for VLESS+REALITY (XHTTP and TCP+Vision), VLESS+TLS+XHTTP, VLESS+gRPC+TLS, VMess+WS+TLS, Trojan+TLS and Hysteria v2 over QUIC, and a real `ObservatoryService.GetOutboundStatus` response.

**Status (2026-12-06, Task 78 Stage 2B, accepted and merged in `c24f8c7`):** the ARM64 binary was executed on the target Xiaomi AX3000T, so stage 2 is `Target-verified` for exactly the following scope. Seven mandatory scenarios (VLESS+REALITY XHTTP, VLESS+REALITY TCP+Vision, VLESS+TLS XHTTP, VLESS+gRPC+TLS, VMess+WS+TLS, Trojan+TLS, Hysteria 2 over QUIC) each fetched one 1 MiB payload from the device's loopback SOCKS client through the tunnel to a WSL2 helper; every download returned HTTP 200 and matched the payload SHA-256; both sides were verified clean after every scenario, and the read-only device survey before and after was identical (same `boot_id`, no reboot, unchanged `nft` table, rules, routes and DNS). The stop-condition and recovery corrections of `analysis/78` §20 carry their own host self-tests (53 checks) but were **not** repeated on the device: §19 remains the only record of the seven scenarios.
**Limitations, not to be read as more:** the client bound `127.0.0.1` only — no interception, `tproxy`, firewall, routing or DNS change was exercised; the client ran under `setsid timeout`, not under procd (no service integration, restart or supervision); one transfer per scenario, no repetition, no concurrency; no claim about WAN throughput, IPv6, or any scenario outside the seven. At that point the procd integration check E-05 remained a separate owner-approved test window, so the phase exit gate was not met; E-05 was executed later in Task 103.

### Phase 2 — Xray runtime and process ownership

**Purpose:** Make VPN Manager genuinely control one Xray process.

Work:
- Implement the real Xray Manager and launcher behind the existing contract.
- Define and enforce a single process owner: `vpnmand` owns the Xray child process; procd owns only `vpnmand`.
- Implement the approved singleton lock using `flock`, including descriptor inheritance/close-on-exec behavior required by the approved design.
- Implement start, stop, status, graceful shutdown, child exit detection, bounded waits, and cleanup of stale process state.
- Keep the daemon alive if an already-running Xray process unexpectedly exits. Follow the approved D-16 behavior: publish the defined degraded/engine-down state, do not silently restart Xray, and require an explicit administrator recovery action.
- Implement the local, loopback-only gRPC client for Xray `ObservatoryService`; no metrics endpoint, debug HTTP endpoint, or additional Xray API service.
- Exercise process crashes, invalid config, missing binary, lock contention, daemon shutdown, and restart/reboot recovery in controlled tests.
- *(done in Task 103, Task 103-Final and Task 103-Final-2)* Perform the target procd integration check (E-05) in an explicitly approved router test window.

**Status (2026-12-06, Task 79, merged into `main` in `995cece`, source `92fd90e`):** the real Xray Manager and the single launcher are implemented behind the existing contract. the launcher is the only code that starts Xray, and it opens `/var/run/vpn-manager/xray.lock`, takes a non-blocking `flock(LOCK_EX | LOCK_NB)` and passes the descriptor across `execve` without `FD_CLOEXEC`; the PID file is diagnostics only. Start, Stop and Status are real, with a bounded graceful stop, one SIGKILL escalation that is reported instead of hidden, a bounded startup window that prevents a false RUNNING, child exit detection, and cleanup of the run's runtime artefacts after confirmed termination. A held lock is refused without adopting or terminating the holder, and the daemon reports it as a diagnostic degraded state; a live Xray process found while the lock is free is refused the same way, identified from `/proc/<pid>/exe` and the kernel start time rather than from the PID file, and an inspection that cannot complete also refuses instead of permitting a second process. A start that fails after the runtime configuration was written removes that file and releases the lock. An unexpected child exit leaves `vpnmand` alive and publishes `DEGRADED/ENGINE_DOWN` (D-16) with no automatic restart; normal daemon shutdown stops only the owned child. **Product integration was still missing at that point:** `vpnmand` registered `xray.NewComponent`, whose `Start` only probed the lock, and no product code path called `ProcessManager.Start()`. Task 103 added that start path (`analysis/103` §4).
**Evidence:** `Implemented` and `Integration-verified` on the Linux host with real processes and the Task 78 AMD64 build (15 focused tests, race detector clean); `Build-verified` for `aarch64` (`CGO_ENABLED=0`, static, stripped, 3 408 032 B). **Not done in this task:** configuration generation and `xray run -test` validation (Phase 4), the Observatory gRPC client (separate task), and E-05 on the target router. **Not** `Target-verified` at that point, and the merge in `995cece` changed the integration state, not the verification level. The exit gate was therefore not met then; E-05 was executed later in Task 103.

**Exit gate:** Real Xray process starts and stops under daemon ownership; singleton and failure semantics pass; target procd behavior is verified or explicitly remains a release blocker.

**Exit-gate status (2026-12-09, evidence in `analysis/103`):**

| Exit criterion | Status | Evidence |
|---|---|---|
| Real Xray process starts and stops under daemon ownership | Met on the target | `analysis/103` §4.3: `vpnmand` owns the child; `service stop` leaves no `vpnmand` and no `xray` |
| Singleton and failure semantics pass | Met on the target | `analysis/103` §3, §5.5: lock, orphan refusal, startup-window failure, launch failure, 20 cycles, D-16 |
| Target procd behavior is verified or explicitly remains a release blocker | Verified for start, stop, restart and respawn; reboot and autostart explicitly remain a release blocker (B-9) | `analysis/103` §2; `analysis/80` §5 B-9 |

The owner accepted E-05 in Task 104, so **the Phase 2 exit gate is met**. Two
Phase 2 follow-up items are not named in that gate and remain open: the
Observatory/gRPC client (future work) and reboot/autostart recovery (separate
owner-approved window, B-9). Their lack of verification does not reopen the
gate, but both must be closed before Release Candidate.

### Phase 3 — Subscription import and server registry

**Status:** **Accepted and merged into `main` (Task 104, 2026-12-10).**
VLESS, VMess and Trojan parsing; URL and local-file input; validation,
normalization and import reports; per-file atomic persistence with explicit
compensation and storage-error reporting; U9 server IDs and exact manual
override comparison; real subscription and server ubus handlers; the LuCI
import/list/detail/update/remove flow; and standard `crond` auto-update are
implemented and host-tested. `subscriptions.update` is a long operation
reported through `vpnmanager.operation.status`. The anchored cron schedule
implements REQ-134. Linux/WSL2 full tests and race tests pass; the ARM64 static
build is Build-verified. No Phase 3 target-router test was run, the LuCI pages
were not browser-tested, and real OpenWrt `crond` behaviour remains unverified
(W-15). These limitations do not reopen the accepted Phase 3 host/build scope.

**Task 134 extension (2026-12-14, `work`, not merged):** the approved scope is now four protocols — `vless://`, `vmess://`, `trojan://`, `hysteria2://`/`hy2://` — plus Xray JSON import through a typed conversion and a non-mutating preview/confirm flow. Host evidence: URI and JSON parser tests, preview/confirmation tests, persistence round-trip, compiler tests, and nine generated configurations accepted by pinned Xray `v26.11.9` (`xray run -test`). Status is `Implemented` and `Host-verified` only; target Hysteria2 verification was BLOCKED at that time and was later target-verified in Task 150 (below). This extension does not change the accepted Phase 3 merge state.

**Purpose:** Turn user input into real, validated server records.

Work:
- Implement the approved v1 subscription scope: one active subscription with `vless://`, `vmess://`, `trojan://`, `hysteria2://`/`hy2://` and accepted Xray JSON outbounds. Parse and validate each supported format and its supported transport/security parameters against the approved Xray configuration model. Do not silently accept unsupported URI schemes or parameter combinations.
- Support URL, local-file and Xray JSON input as defined by the API contract; use preview and confirmation for manual JSON import.
- Parse, validate, normalize, and report accepted/rejected entries with actionable reasons.
- Generate stable server IDs using the approved canonical identity rules; preserve manual override semantics where required.
- Persist subscription metadata and server records atomically.
- Replace a server set only with a valid, non-empty update. On network, parse, or empty-response failure, preserve the last valid set.
- Mask subscription URLs, credentials, UUIDs, keys, and other secrets in logs, diagnostics, audit output, and UI.
- Implement only the real subscription/server ubus handlers and the corresponding LuCI import/list/detail flow.

**Exit gate:** Importing a real test subscription produces stable server records; malformed/empty updates cannot destroy working data; persistence and secret masking tests pass.

### Phase 4 — Profile model and Xray configuration compiler

**Current status (20.12.2026, Task 169): ACCEPTED BY OWNER** on 2026-12-20 with the accepted external `apk-tools 3.0.5` limitation and merged into `main` by fast-forward; C-11 historical FAIL and T-08/T-14 PARTIAL are preserved, and Phase 5+ is not accepted (`analysis/14` §1.7, `analysis/141`, `analysis/173`). Dated status-change entries in this section describe the state at the time of their task and are superseded by this acceptance.

**Purpose:** Convert a selected server and approved profile into a configuration that the integrated engine accepts.

**Status (2026-12-10, `work` branch, not merged):** `Implemented` and
`verified in test environment` on the host for the profile manager,
assignments and reconciliation, API methods, deterministic compiler,
static invariants, exact `xray run -test` validation, last-good publication,
Observatory client and the compact LuCI pages. 3/3 protocol configurations
passed `xray run -test`, 3/3 real loopback transfers matched SHA-256 and the
native Observatory answered from a real process (`analysis/105` §3). Task 134
adds Hysteria2 and the HTTPUpgrade, mKCP, XHTTP and gRPC field coverage; nine
generated configurations now pass pinned `xray run -test` (`analysis/134`). **Not**
`Target-verified`, real-provider tests are pending, the LuCI pages were not
browser-tested, and no system-wide traffic interception is implemented. The
exit gate is therefore not met; target testing requires separate owner
approval.

**Corrective task (2026-12-11, `work`):** the assignment scope, saved versus
applied settings, start-before-publish ordering and profile-removal ordering are
corrected; the full `Engine.Enable` path is verified on the host with real
storage, a real child process and the pinned Xray binary. See `analysis/106`.
Status is unchanged: host-verified, not target-verified, not merged.

**Status change, 2026-12-12 (Task 113):** the second polish and independent
final audit completed (`analysis/113`). Two Major defects were found and fixed
in `work`: `ProcessManager` did not follow the `-config` settings root for the
startup configuration, and a daemon start with auto-update disabled rewrote the
OpenWrt crontab without a content change. Focused Go, race, exact pinned
`xray run -test` (all four strategies) and LuCI checks pass. The recorded
decision is **READY FOR REAL-SERVER INTEGRATION TESTING**. Phase 4 remains not
accepted, not merged and not target-verified; real-server and router work need
a separate owner approval.

**Status change, 2026-12-12 (Task 114):** the installation lifecycle and the
LuCI Services integration are complete on the host (`analysis/114`). A Critical
defect was fixed: the package did not contain `profiles.js`, `subscriptions.js`
and `server.js`, although the menu pointed to the first two, so an installed
package had dead menu entries, and the server detail link rendered the parent
page because the menu had no node for its route. The stage 1 `controller.uc`
duplicate menu node was removed, the server detail page got a hidden `wildcard`
menu node, the package hooks are English, the payload refuses CRLF, the
init script refuses a symlinked runtime directory, and `tools/luci/check-artifacts.js`
now ties the menu, views, ACL and Test Build allowlist together. The complete
inventory is Appendix A.1 of `analysis/71`. Host evidence: lifecycle harness
`363/363`, build guards `61/61`, four LuCI checks PASS. The decision is
**READY FOR INSTALLED-ROUTER VALIDATION**. The APK was not built or installed in
this task; Phase 4 was not yet accepted, not yet merged and not yet target-verified at that time (superseded by the owner acceptance and merge on 20.12.2026, Task 169).

**Status change, 2026-12-12 (Task 115):** the Test Build and release APK paths
were completed and audited separately (`analysis/115`). The Test Build keeps one
inventory; a new regression test proves that a new artifact is installed and
removed only with an allowlist entry, and `tools/luci/test-artifacts.js` proves
that the checker detects an inventory omission. The lifecycle harness passes
`385/385`. On the release path, the upgrade hook no longer restarts a disabled
service: it reads the autostart state and restarts or stops. `CONFLICTS` is not
translated into apk metadata by SDK 25.12.6, so the package now carries the
apk-native `!xray-core` dependency; the built `vpnmanager-0.2.0-r3.apk` refuses
co-installation before any script. The APK was built without `/usr/bin/xray`.
The Test Build decision is **READY FOR INSTALLED-ROUTER VALIDATION**; the release
APK decision is **READY FOR RELEASE SDK VALIDATION**. Phase 4 was not yet accepted, not yet merged and not yet target-verified at that time (superseded by the owner acceptance and merge on 20.12.2026, Task 169).

**Status change, 2026-12-12 (Task 116):** the overnight integration-test runner
is implemented in `tools/overnight/` and host-verified with 77 tests
(`analysis/116`). The current Test Build (`20261212T194412Z-8e8d5ce`, 12 payload
files, pinned Xray `26.11.9`) is installed on the AX3000T; the authorized
installation checks pass: payload inventory, LuCI artifacts over HTTP, read-only
API/ACL behaviour, `vpnmand` lifecycle, no autostart and no side effects. The
runner uses only read methods and refuses to start without a test-only loopback
SOCKS inbound owned by the managed Xray process. The production compiler emits
`"inbounds": []`, so that inbound needs an owner decision (finding 116-M1); the
overnight real-server test is **PENDING OWNER RUN** and currently blocked. The
runner decision is **PASS** for host validation, the installation decision is
**PASS** for the authorized scope, and Phase 4 was not yet accepted, not yet merged and not yet target-verified at that time (superseded by the owner acceptance and merge on 20.12.2026, Task 169).

**Status change, 2026-12-13 (Task 117):** the Test Build
`20261212T194412Z-8e8d5ce` and all VPN Manager persistent data were removed from
the AX3000T with `test-remove.sh --all`. A post-removal audit found no payload,
process, procd instance, ubus object, listener, ACL, menu entry, runtime or
application data; unrelated OpenWrt configuration and network operation were
unchanged. The complete LuCI RPC contract was audited against the installed
OpenWrt 25.12.6 `rpc.js`: `expect: { items: [] }` returns the array, not the
response, and the mistake affected the subscriptions page, the profiles page and
the overview server list. All four list declarations now keep the whole response
with `expect: { '': { items: [] } }`; failed reads are explicit errors instead
of empty lists, including the daemon's `{code, message}` error envelope, which
arrives as a successful ubus reply; and the server detail page separates a
failed read from a missing server. The host sandbox now applies the real
`expect` transformation, and `tools/luci/check-rpc-contract.js` fails against
each previous view and passes against the corrected views. The corrected Test
Build `20261213T050223Z-ef2b70c` (12 payload files, source `ef2b70c`) is built
but not installed. The removal is `verified on target router`; the UI fix is verified in
the host test environment only. Phase 4 was not yet accepted, not yet merged and not yet target-verified at that time (superseded by the owner acceptance and merge on 20.12.2026, Task 169). Report: `analysis/117`.

**Status change, 2026-12-13 (Task 118):** the corrected Test Build
`20261213T050223Z-ef2b70c` (source `ef2b70c`, 12 files, `build_sha256`
`12bd0b48…`) was installed on the AX3000T through `tools/test-install.sh`; the
installed manifest validates and every payload hash matches. The installation
exposed a BusyBox `sort -o` defect that duplicated `created_dirs`; the installer
now sorts into a temporary file, `tools/test-lifecycle.sh` covers the BusyBox
case (390 checks pass), and the build was removed and reinstalled cleanly. The
service starts and stops under procd (13 ubus objects, no Xray process, no
listener, no route, autostart disabled). All four views were checked in an
authenticated browser session: honest empty states, two built-in profiles, no
subscriptions or servers, and RPC failures shown as errors. Three UI defects
remain (one Major: `/server` without an ID is sent as ID `server`, so a missing
parameter and an unknown ID look identical; two Minor: literal `null` text on
overview/subscriptions and stack traces in error text). The service is stopped,
the Test Build remains installed and no application data was added. The daemon
start removed one stale marked autoupdate line from the system crontab, as the
documented `syncCron` contract requires. Report: `analysis/118`.

**Status change, 2026-12-13 (Task 120):** all three Task 118 findings are fixed
on `work`. The server page now derives the ID only from segments after the
`admin/services/vpnmanager/server` node, so `/server` and `/server/` show the
missing-ID state without an RPC, while valid and unknown IDs still reach
`servers.get`. Overview and subscriptions filter `null` optional children, so no
literal `null` is rendered; `0` and `false` keep their meaning. All four views
reduce a transport error to its first line, so no stack trace or source path
reaches the user, and the `VM_ERR_*` code is preserved. The sandbox now models
the LuCI `E()` null-child behaviour, and new tests cover the route states, null
children, falsy values and error text; they fail against the previous views. The
new Test Build `20261213T055101Z-4f97c67` (source `4f97c67`, 12 files,
`build_sha256` `ef3f9960…`) is built and host-tested but not installed. The
AX3000T and its installed build were not touched. Report: `analysis/120`.

**Status change, 2026-12-13 (Task 121):** the Task 120 Test Build
`20261213T055101Z-4f97c67` is installed on the AX3000T. The previous build was
removed with the documented normal removal path, which preserved
`/etc/vpnmanager`; the data hashes are unchanged. The installed manifest names
12 files with `build_sha256` `ef3f9960…`, and every file hash and mode matches.
`vpnmand` starts under procd, registers 13 ubus objects and serves authenticated
RPC calls; Xray stays stopped, no listener or route is created, and autostart
stays disabled. All four pages were loaded in a real authenticated Chromium with
the real LuCI mount: no JavaScript errors, no literal `null`/`undefined`, no
stack traces. `/server` and `/server/` show the missing-ID state without
`servers.get`; `/server/srv_missing` sends the ID unchanged and shows
`VM_ERR_NOT_FOUND`. A controlled daemon stop produced the expected concise
RPC-unavailable message, and a restart restored the status page. No Critical,
Major or Minor defect was found. The service is stopped, the Test Build remains
installed and no application data was added. Report: `analysis/121`.

**Status change, 2026-12-13 (Task 119):** a real VPN tunnel through the user's
imported subscription was validated on the AX3000T. Both servers assigned to
`Default` were used unchanged. The applied configuration was produced by the
product's own enable path, then copied to `/tmp/vpm119` with exactly one
loopback SOCKS inbound (`127.0.0.1:10808` and `:10809`) and a `blackhole`
balancer fallback; the production configuration path and compiler output were
not changed. Both test configurations passed `xray run -test` with the installed
Xray 26.11.9. Xray ran as PID 19865 and 20010 under the existing `ProcessManager`
harness, with the listener owned by the managed PID and bound only to
`127.0.0.1`. Three HTTPS endpoints and a 1 709 616-byte jq payload with a
published SHA-256 succeeded through each tunnel; the digest matched. Egress was
`[VPS_IP_REDACTED]` (Finland) while the router WAN address was `178.66.70.101`, and
the Xray access log named the selected outbound tags, so no DIRECT fallback was
used. Data hashes, settings, assigned servers and profile are unchanged; the
service was left running and Xray stopped. **Task 119 decision: PASS.** Phase 4
remains not accepted. Report: `analysis/119`.

**Status change, 2026-12-13 (Task 122):** the overnight runner can now observe an
existing harness-managed Xray process without changing the product compiler, API,
ACL or lifecycle. The default `vpnmand` mode is unchanged; the explicit harness
mode reads the E-05 state and PID files and cross-checks the live process against
`/proc` command line, parent, configuration SHA-256, ProcessManager lock,
loopback listener owner and the full Xray process set. A stale PID, PID reuse,
second Xray, product-owned Xray, lost lock, changed listener or stopped harness
fails closed and stops monitoring. The runner remains read-only and never starts
or stops the harness. `--skip-preflight` cannot bypass harness identity checks.
The host suite is 98 tests, OK; no router action or overnight run was performed,
so target-router validation remains separate. **Task 122 decision: PASS** for the
host implementation. Phase 4 was not yet accepted at that time (superseded by the owner acceptance on 20.12.2026, Task 169). Report: `analysis/122`.

**Status change, 2026-12-13 (Task 123):** the Task 122 harness observer was
validated on the real AX3000T with a real Xray child (PID 22100, harness PID
22092), a real VLESS TCP REALITY tunnel and a bounded 330-second observation.
The real harness preflight passed; process identity, parent, configuration
SHA-256, ProcessManager lock, loopback listener ownership and the complete
Xray process set were independently verified. All 10 HTTPS probes in the
monitoring window succeeded through the tunnel with proxy-side DNS and no
suspected DIRECT bypass. Normal harness shutdown was detected as
`harness_stopped: STOPPED` with final state `STOPPED`, not a healthy tunnel.
One Minor documentation defect was fixed (123-M1): `--harness-pid` now clearly
names the ProcessManager PID file, and the README says to signal the
`vpmtestctl` parent. Cleanup was verified; persistent product data and router
configuration are byte-identical. **Task 123 decision: PASS** for short target
validation only. The full overnight run remains a separate owner decision.
Phase 4 was not yet accepted at that time (superseded by the owner acceptance on 20.12.2026, Task 169). Report: `analysis/123`.

**Status change, 2026-12-15 (Task 144):** the Phase 4 corrective scope is
completed on the host. Standard OpenWrt `crond` now runs the shipped
`/etc/logrotate.d/vpnmanager` through exactly one marked `/etc/crontabs/root`
entry installed by `postinst` and removed by `postrm`; unrelated entries are
preserved, duplicates are collapsed, a running cron service is reloaded and a
stopped one is not started. GeoIP/GeoSite model, compiler and API support is
preserved, but geodata files are not bundled: a profile with a missing asset is
presented as `invalid` and activation returns `VM_ERR_NOT_FOUND` with the asset
name and expected path. No downloader, updater, timer or GeoData Manager is
added; geodata delivery is a later Roadmap item with an unassigned phase. The
package dependency list is `libc, logrotate, !xray-core`; the earlier SDK
warning was a missing feed configuration, and the pinned OpenWrt 25.12 packages
feed contains `utils/logrotate` 3.22.0. Host Go, shell, package-hook and SDK
build checks pass. Target execution of the expanded matrix remains
**BLOCKED — owner authorization required**; the `domain`/`suffix` semantics
remained an open owner decision (M-10) at the time of Task 144. Phase 4 remains
not accepted, not merged and not target-verified. Report: `analysis/144`.

**Status change, 2026-12-16 (Task 146):** `vpnmand` now creates and writes the
approved `/var/log/vpnmanager/vpnmanager.log` (mode `0600`, directory `0755`)
while keeping stderr/system logging; failure is reported through stderr and
does not stop the daemon; `copytruncate` rotation keeps the writer valid without
restarting the daemon. The read-only `vpnmanager.logs` API (`list`, `tail`,
`get_rotation`) serves only `vpnmanager.log`, `access.log` and `error.log` with
bounded reads, symlink/path protection, stable errors and secret redaction. LuCI
adds a dedicated Logs page with manual refresh, empty/error/stale states and
read-only ACL methods; the package, menu, allowlist and lifecycle tests include
the new view. The owner-approved M-10 semantics are implemented: `domain` is
exact match mapped to Xray `full:`, `suffix` is the specified domain and all
subdomains mapped to Xray `domain:`; boundary matching is mandatory; malformed
domains and matcher prefixes are rejected; no `keyword`/`regexp` types are
added. This supersedes the earlier M-10 open-decision wording. Host Go, LuCI,
package-hook, lifecycle and SDK checks pass within their scope; AX3000T target
tests remain **BLOCKED — owner authorization required** (matrix in
`analysis/146`). Phase 4 was not yet accepted, not yet merged and not yet target-verified at that time (superseded by the owner acceptance and merge on 20.12.2026, Task 169).
Reports: `analysis/146`, `analysis/147`.

**Status change, 2026-12-16 (Task 146 follow-up):** the follow-up fixed the
source-switch refresh timestamp (Minor) and the real-LuCI-DOM `logEl.attrs.style`
TypeError (Major, now `style.cssText`); the regression tests fail on the old
view and the sandbox rejects `attrs.style` writes. The final Test Build was
rebuilt at `daf0d21` (`build_sha256` `4420280f...`, 14 files) and the SDK APK
at `7c4d37a4...` (15,682,493 bytes; not installed). Authorized AX3000T tests:
application file logging and controlled open-failure recovery, Logs API (41
assertions), real Chrome Logs page, real `logrotate`/`crond` rotation with
documented Xray-stopped/first-run-`daily` limitations, and Test Build
install/idempotent reinstall/ordinary removal preserving data/logs/final
reinstall **PASS**; M-10 profile validation, `full:`/`domain:` output and
pinned `xray run -test` **PASS** while real traffic routing was **BLOCKED** (no
test server/harness, network changes not authorized; later target-verified in
Task 148 below); production APK lifecycle
is **NOT RUN / BLOCKED**. Final Test Build is installed on AX3000T, `vpnmand`
running, Xray stopped, autostart absent, `/etc/config` hashes match preflight;
temporary test paths removed (`/tmp/vpmtools` preserved). Phase 4 remains not
accepted and not merged into `main`. Reports: `analysis/146` §7,
`analysis/147` §6.

**Status change, 2026-12-17 (Task 146 follow-up — UI timestamps):** all
user-visible VPN Manager timestamps now use `DD.MM.YYYY HH:mm:ss UTC±H[:MM]`
(or `UTC`) from one shared LuCI helper, `view.vpnmanager.datetime`. The router
timezone is the single `active: true` entry from native `luci.getTimezones`;
if that RPC fails or yields no single valid IANA zone, views show explicit UTC
and never browser time. API/stored timestamps and raw Xray `access.log` /
`error.log` lines remain unchanged; all three read ACL groups grant only the
additional read-only `luci.getTimezones`. Logs metadata mtime, rotation
`last_run`, refresh/stale timestamps, Overview `observed_at` and Subscriptions
`updated_at` use the helper. Focused tests cover offsets, DST, fallback,
invalid values, view consistency and byte-for-byte raw Xray lines; the first
real-browser run found a Major LuCI loader defect (plain object instead of a
`baseclass` constructor), fixed in code commit `277cdd7` with sandbox and
artifact guards. Real Chrome on AX3000T verified the Logs and Overview
router-time strings, unchanged raw Xray lines and identical results under
`America/New_York` and `Asia/Tokyo` browser timezones. Final Test Build
`20261217T040726Z-277cdd7` (`build_sha256`
`5a6d2b5ac5b7b6a33b75fc37c5029c8932df982c66b108bdba9b21ea06daabc4`, 15 files)
is installed; `vpnmand` is running, Xray is stopped, configuration/data hashes
match preflight, temporary paths were removed and `/tmp/vpmtools` preserved.
Rotation `last_run` was verified after a standard `logrotate` run initialized
status, then the test status file was removed to restore preflight. Stored
subscriptions are empty, so live `updated_at` was covered by host tests;
Overview supplied the second live timestamp. The existing
`get_rotation.last_run` API time basis is unchanged per scope. Phase 4 remains
not accepted, not merged and not target-verified. Reports: `analysis/146` §8,
`analysis/147` §7.

**Status change, 2026-12-17 (Task 146 corrective — rotation `last_run` timezone):**
`logs.get_rotation.last_run` now interprets the router-local wall clock in
`/var/lib/logrotate.status` through OpenWrt's effective `/etc/TZ` POSIX
timezone (`MSK-3` on AX3000T) and serializes the actual RFC 3339 instant with
its offset. Root cause was Go `time.Local` resolving to UTC on the target
(`/etc/localtime` dangling, no `/usr/share/zoneinfo`, no `TZ` in the daemon
environment) while logrotate wrote router-local wall time, so local `20:00` was
mislabeled as `20:00Z` and displayed as `23:00 UTC+3`. The fix adds only a
bounded `/etc/TZ` POSIX converter in `internal/logs`, with the previous
`time.Local` fallback and invalid/missing status behavior preserved; API
schema, RFC 3339 contract, UI formatter, rotation schedule, raw logs and
unrelated behavior are unchanged. Focused Go/API/LuCI regression tests cover
fixed/fractional offsets, two router timezones, DST transitions and invalid
input; full WSL `go test ./...` passes. Code commit `19da809` built as
`20261217T042831Z-19da809` (`build_sha256`
`91869242c67cd8619c88bf022c9a7905466f4f8d9ecd5f1357d2d550ccdabb6b`, 15 files)
and verified on AX3000T: status `2026-12-16-20:0:0` → API
`2026-12-16T20:00:00+03:00` → real Chrome Logs page
`16.12.2026 20:00:00 UTC+3` (not `23:00:00`) under browser timezone
`America/New_York`. Independent audit found no open Critical/Major/Minor
findings; Test Build is installed, `vpnmand` running, Xray stopped, temporary
status and paths removed, config/data hashes unchanged and `/tmp/vpmtools`
preserved. Phase 4 was not yet accepted, not yet merged and not yet target-verified at that time (superseded by the owner acceptance and merge on 20.12.2026, Task 169).
Reports: `analysis/146` §9, `analysis/147` §8.

**Status change, 2026-12-17 (Task 148 — real M-10 domain routing verification):**
real traffic on AX3000T verified the approved `domain`/`suffix` semantics using
the new subscription server `srv_3f780010a56f` and temporary product-API
profiles for `cloudflare.com`. Generated configs contained `full:cloudflare.com`
and `domain:cloudflare.com` plus an explicit DIRECT catch-all; Task 119-style
loopback SOCKS test copies passed pinned `xray run -test` and ran under
`vpmtestctl serve`. Actual HTTPS `/cdn-cgi/trace` requests proved: exact apex ->
VPN (`[VPS_IP_REDACTED]`, `LT`), exact subdomains and `notcloudflare.com` -> DIRECT
(`178.66.70.101`, `RU`); suffix apex, `www` and `blog` -> VPN, lookalike ->
DIRECT. Xray access-log tags (`srv-srv-3f780010a56f` / `direct`) matched trace
egress for every case. A missing destination failed without killing Xray;
recovery, WAN and DNS succeeded. All `/etc/vpnmanager` and `/etc/config` hashes
were restored byte-for-byte, `assignments.json` is absent again, Xray/harness
are stopped, `vpnmand` PID 8766 remained running, temporary `/tmp/vpm148` was
removed and `/tmp/vpmtools` preserved; no reboot or unrelated change occurred.
No code changes or product defects; independent audit accepted Task 148.
Phase 4 was not yet accepted and not yet merged into `main` at that time (superseded by the owner acceptance and merge on 20.12.2026, Task 169). Reports: `analysis/148`,
`analysis/149`.

**Status change, 2026-12-17 (Task 150 — real Hysteria2 QUIC target verification):**
T-06 is verified on AX3000T through imported server `srv_9d03e7828e6d` from
`sub_6ab25742` (protocol `hysteria`, transport `hysteria`, TLS, SNI
`vidomina.pasmaksot.lt`, ALPN `h3`, auth present). A temporary product-API
profile generated only that Hysteria2 outbound with an explicit DIRECT
catch-all; the Task 119/148-style loopback SOCKS test copy (`127.0.0.1:10810`,
`fallbackTag:blackhole`) passed pinned `xray run -test` and ran under
`vpmtestctl serve` (harness 10277, Xray 10285). Actual UDP was proved by an
Xray-owned UDP socket plus conntrack flow `178.66.70.101:54891 ->
[VPS_IP_REDACTED]:443` with growing packet/byte counts and no Xray TCP connection
to the server; HTTPS trace egress was `[VPS_IP_REDACTED]` (`LT`, `VNO`) versus
direct `178.66.70.101` (`RU`), and the Xray access log named
`srv-srv-9d03e7828e6d`. Static `/robots.txt` SHA-256 matched the direct
baseline before and after; failed matched traffic failed on Hysteria2 with no
DIRECT fallback line, Xray stayed alive and recovery worked. All persistent
hashes were restored byte-for-byte, Xray/harness stopped, `vpnmand` PID 8766
remained, temporary `/tmp/vpm150` removed and `/tmp/vpmtools` preserved; no
reboot or unrelated change. No code changes or product defects; independent
audit accepted Task 150. Phase 4 was not yet accepted and not yet merged into `main` at that time (superseded by the owner acceptance and merge on 20.12.2026, Task 169).
Reports: `analysis/150`, `analysis/151`.

**Status change, 2026-12-17 (Task 152 — Xray strategies, Observatory and fallback target verification):**
T-01–T-04 are **PARTIAL**, not PASS. On AX3000T, product-generated configs for
`random`, `roundRobin`, `leastPing` and `leastLoad` (two imported servers,
selector `["srv-"]`, no DIRECT/blackhole in selector) passed pinned `xray run
-test`; disposable loopback-SOCKS harness copies produced real HTTPS traffic
and access-log attribution: `random` used the reachable VLESS outbound after
the unavailable Hysteria probe reported `alive=false, delay=99999999` (an early
unobserved random pick failed on Hysteria with no DIRECT line); `roundRobin`
alternated exactly 6/6 across 12 requests; `leastPing` selected the lower
Observatory delay (216 vs 275 ms) in 8/8 requests; `leastLoad` with only
`{"type":"leastLoad"}` selected the lower delay (194 vs 272 ms) in 8/8 and
the UI label is “По доступной оценке Xray” with no invented load metric.
T-05 is **FAIL**: raw Observatory `no_data`/`ok`/dead records, product
`DEGRADED/ENGINE_DOWN` process state after child termination/recovery, and a
fail-closed `blackhole` test-copy run (curl 35, no DIRECT access line/egress)
were verified, but the installed `vpnmanager.status` omits the entire
`observability` block (Major product defect `OBS-152-01`: `internal/api`
places `engine.ObservatoryView` in the result, while the ubus encoder
silently skips Go structs). Consequently state distinctions, fallback claims,
C-03–C-05 diagnostics and T-01–T-04 diagnostics remain unverified; no code fix
was authorized. Dynamic T-03 selected-server loss, target stale/API-error/
unreadable-settings branches and product-generated `direct_on_failure=false`
were not safely induced (host tests cover stale/settings/compiler; **historical
clarification:** the blackhole fail-closed run used a disposable harness copy
with a test-only modified `fallbackTag:blackhole`, because the product
`vpnmanager.config` API was unimplemented then; it did **not** verify the
product-generated `direct_on_failure=false` configuration, which was tested
separately in Task 160/Task 165-F1, `analysis/167` §4; Task 152 results are
unchanged). All five `/etc/vpnmanager` hashes were restored
byte-for-byte, `assignments.json` absent, `/etc/config` and crontab hashes
unchanged, `vpnmand` PID 8766 running, Xray/harness stopped, `/tmp/vpm152`
removed, ubus session destroyed and `/tmp/vpmtools` preserved; no reboot.
Task 150/151 base SHA was corrected to `f8918d8ad2166e1df34fac9b8a8db2d3486f95f7`.
Phase 4 was not yet accepted and not yet merged into `main` at that time (superseded by the owner acceptance and merge on 20.12.2026, Task 169); separate code-fix
authorization is required. Reports: `analysis/152`, `analysis/153`.

**Status change, 2026-12-18 (Task 154 — `OBS-152-01` fix and Phase 4 closure):**
Fixed the Major product defect `OBS-152-01`: `vpnmanager.status` now returns an
explicit `observability` map (`state`, `error_code`, `last_ok_ts`,
`observed_at`, `cold_start`, `strategy`, `engine_down`, `servers[]`,
optional `fallback`); the ubus boundary regression test fails on the old code
(7/7 subtests) and passes after the fix; LuCI hides the dead-probe sentinel
delay. Code commit `748dee0` on `work`. On AX3000T with Test Build
`20261217T065958Z-748dee0`, product diagnostics were target-verified: cold
start/dead/fallback and all four strategies; manual override pin/clear C-03 is
**PASS**; T-01, T-02 and T-04 are **PASS** (Task 152 traffic evidence reused);
T-03 and T-05 are **PARTIAL** (dynamic selected-server loss not safely
induced; target stale/API-error/unreadable-settings not induced; product
`direct_on_failure=false` path missing); C-04 and C-05 remain **PARTIAL**.
Baseline restored byte-for-byte, no reboot or package install. Phase 4 closure
recommendation is **BLOCKED** (`analysis/154`, `analysis/155`, `analysis/156`).
Phase 4 was not yet merged into `main` at that time (merged by Task 169 on 20.12.2026).

**Status change, 2026-12-18 (Task 157 — operational reliability verification):** On AX3000T with Test Build `20261217T065958Z-748dee0`, product-owned Xray verified profile validation, subscription/override reconciliation, dynamic server loss/recovery, manual override failure/recovery, unexpected child exit (`DEGRADED/ENGINE_DOWN`, no restart, recovery), harness traffic attribution (loss → B, recovery → A, manual failure → DIRECT, blackhole fail-closed), live authenticated LuCI overview in four states, and W-03 resource/cycle measurements. Host tests added for Observatory API/deadline/unimplemented errors while alive and gRPC classification. `direct_on_failure=false` product workflow remains missing (`vpnmanager.config` returns `VM_ERR_UNSUPPORTED`); target stale/API-error/unreadable-settings branches were not induced; W-03 remains PARTIAL. T-03 is PASS for dynamic loss/recovery and fallbackTag behavior; T-05, C-04, C-05 remain PARTIAL. Baseline restored byte-for-byte, no reboot or package install. Phase 4 readiness at that time was **BLOCKED**, not yet accepted and not yet merged into `main` (superseded by the owner acceptance and merge on 20.12.2026, Task 169) (`analysis/157`, `analysis/158`).

**Status change, 2026-12-18 (Task 160 — Phase 4 acceptance blockers):** Implemented the product `direct_on_failure` path through `vpnmanager.config.get/set/validate`: strict boolean patch, integer `expected_revision`, saved-only semantics with `PendingReconnect` while Xray runs, and explicit Stop/Start application. Target Test Build `20261218T170000Z-e5db718` verified saved `false`, unchanged Xray PID and `PendingReconnect`, then applied config with `fallbackTag:blackhole` after disable/enable. Production APK `vpnmanager-0.2.0-r3.apk` (SHA-256 `7060c0cb...`, vpnmand `6428691c...`, pinned Xray `1d2987a9...`) installed, started, served `vpnmanager.config`, and removed cleanly with no residual process or `vpmtestctl`. Host tests pass for API/engine/ubus/config. Target stale >312 s, API-error-while-alive, deadline-exceeded-while-alive and unreadable-settings branches were not safely induced; W-03 remains PARTIAL using Task 157 measurements. Phase 4 readiness at that time was **BLOCKED**, not yet accepted and not yet merged into `main` (superseded by the owner acceptance and merge on 20.12.2026, Task 169) (`analysis/160-phase4-acceptance-blockers-report.md`, `analysis/161-task160-independent-audit-report.md`).

Work:
- Implement profile persistence, validation, assignment, and pending/applied semantics from the approved model.
- Implement a deterministic Xray config compiler using the approved architecture and U9 scope.
- Generate the required server outbounds, balancer, selector, routing rules, DIRECT/blackhole behavior, and Observatory configuration exactly as specified.
- Implement the approved strategies: `random` (default), `roundRobin`, `leastPing`, and `leastLoad`; use Xray's native mechanisms rather than a custom health/failover subsystem.
- Implement the single-server manual override by the approved selector narrowing mechanism. Do not introduce a user-defined server priority list.
- Respect `direct_on_failure` semantics and its approved default. Do not silently convert a blocked/failure state into DIRECT.
- Add static generator invariants for the approved routing guarantees (including balancer membership, final catch-all, selector contents, fallback target, and absence of unintended DIRECT routes).
- Validate every generated configuration with the real Xray binary before it can be applied.
- Implement the Observatory view with honest labels and freshness/error states. Do not claim that Xray's API identifies the actually selected outbound when it does not.

**Exit gate — first complete engine slice:** Import subscription → choose server/strategy/profile → generate config → validate with real Xray → start Xray → observe real process/outbound state. Use a loopback-only test path to verify a real connection before system-wide routing exists.

**Status change, 2026-12-19 (Task 165 — Phase 4 final closure attempt):** D-06 Option 1 boundary recorded in `analysis/10`, `11`, `12`, `14`. Target-verified: Observatory stale >312 s, API error while alive, RPC deadline exceeded while alive, unreadable settings, cold-start/all-dead and recovery; current-build LuCI workflow (18 steps, 0 failures); C-13 vpnmand crash with orphan lock/procd respawn refusal/recovery; C-14 scenario 153 respawn exhaustion/recovery; clean production APK reinstall/ordinary removal/startup-failure refusal/recovery/`sysupgrade -l/-b` retention/`r1` probe → `r3` upgrade mechanics. Remaining blockers at Task 165: exact product-generated `direct_on_failure=false` client traffic cannot be tested (`inbounds: []`, no interception policy/listener in Phase 4); C-11 unsafe removal FAIL because `apk-tools 3.0.5` ignores `pre-deinstall` failure in purge path; C-14 scenario 154 3600 s stable reset NOT TESTED; current-build UI during Observatory faults not browser-checked; W-03 remains PARTIAL (no numeric threshold invented); full sysupgrade restore/reboot and upgrade from a previous product release NOT TESTED. Router restored to baseline. Phase 4 readiness at that time was **BLOCKED**, not yet accepted; `main` was unchanged at that time (superseded by the owner acceptance and merge on 20.12.2026, Task 169) (`analysis/165-task165-completion-report.md`, `analysis/166-task165-independent-audit-report.md`).

**Status change, 2026-12-20 (Task 165-F1 — closure evidence and C-11 owner decision):** fail-closed exact product config (`cbdc29ae...`) tested with only one loopback SOCKS inbound (`127.0.0.1:10810`): healthy VPN egress vs direct, all-servers-down blackhole with no WAN leak, recovery; T-03/C-05/T-05 PASS. C-14 full 19,862 s stable reset with respawn after 5 s PASS. Current-build LuCI Observatory fault states (8 scenarios, zero console/page/RPC errors) and current recovery PASS; C-04/T-07 PASS. W-03 criteria 1–9 individually PASS with target empty/nonmatching selector, sequential, large-list concurrency/cycle, open-connection and resource measurements; numeric resource threshold remains an unapproved owner question (OUT OF PHASE, not invented). Upgrade/sysupgrade scope reconciled: no upgrade/sysupgrade/restore/reboot performed; those tests are OUT OF PHASE for Phase 4 and remain Phase 8/9 obligations; T-08/T-14 PARTIAL only for C-11. C-11 source investigation complete: `apk-tools 3.0.5` `src/database.c:3222–3230` ignores `pre-deinstall` exit in purge; OpenWrt `prerm` docs promise abort, exact implementation does not; Options A/B/C evaluated, recommendation Option C revised wording + Option B residual-risk acceptance; **owner decision required**, no apk-tools modification. Router restored to baseline; `main` unchanged. Phase 4 readiness at that time was **BLOCKED** on C-11 and acceptance criterion 11/12; not yet accepted (superseded by the owner acceptance on 20.12.2026, Task 169) (`analysis/167-task165-f1-completion-report.md`, `analysis/168-task165-f1-independent-audit-report.md`).

**Status change, 2026-12-20 (Task 167 — Task 165-F1 accepted; C-11 external platform decision):** Task 165-F1 is accepted (commit `93c512e`, reports 167/168; `analysis/14` §1.6, `analysis/169`). C-11's original target result remains historically FAIL; the owner classified the target `apk-tools` `pre-deinstall` behavior as an external platform issue, not a VPN Manager implementation defect, and accepted it as an external platform limitation for the current development stage (not a PASS); no custom package manager, removal workaround or `apk-tools` change; residual risk retained; test-install/test-uninstall required for package lifecycle verification until release; reassess target package-manager behavior before release without assuming a fix. T-08/T-14 remain PARTIAL under their normative definitions; previous-release upgrade/sysupgrade/reboot remain OUT OF PHASE (Phase 8/9). Task 165-F1 closure checks (T-03, C-04, C-05, C-14, T-05, T-07, W-03 criteria 1–9) are closed and not outstanding. Phase 4 readiness at that time was **BLOCKED** on remaining mandatory non-PASS rows C-01, C-02, C-07, C-08, C-10 (and T-08/T-14 PARTIAL); no Phase 4 acceptance was claimed at that time (superseded by the owner acceptance on 20.12.2026, Task 169) (`analysis/169-task167-completion-report.md`, `analysis/170-task167-consistency-audit-report.md`).

**Status change, 2026-12-20 (Task 168 — final Phase 4 target verification and Task 152 wording correction):** On AX3000T with production APK `vpnmanager-0.2.0-r3` (SHA-256 `7060c0cb…`): C-01 **PASS** (disabled intent with saved config across service restarts: no Xray, `DISABLED_BY_USER`, saved config preserved, no orphan/held lock); C-02 **PASS** (service-restart path with disabled intent and saved config: no brief Xray start, running owned Xray reported by process state never `DISABLED_BY_USER`, Profile Manager/preflight before Xray; package-upgrade ordering remains Phase 8/T-08 scope); C-07 **PASS** (API + real LuCI: Default/Restricted removal and Restricted edit refused `VM_ERR_FORBIDDEN` with unchanged `profiles.json`; Default edit/revert and temporary profile create/edit/delete work; baseline restored); C-08 **PASS** (bounded target concurrency/lifecycle tests, no status contradiction or duplicate process, `VM_ERR_BUSY` for overlapping operations, recovery; host `go test -race` clean at `e5db718`); C-10 **PASS** (installed `/usr/bin/xray` exact 0755 30,015,648 B `1d2987a9…` arm64, package `aarch64_cortex-a53` deps `libc logrotate !xray-core`, no `vpmtestctl`, `logrotate-3.22.0-r1` resolves; external `xray-core` co-installation refusal not separately attempted on target). Historical Task 152 wording corrected: direct/blackhole traffic was verified with disposable harness copies and a test-only modified `fallbackTag`; it did not verify product-generated `direct_on_failure=false` (tested separately in Task 160/Task 165-F1). Router restored and verified; `main` unchanged. Remaining mandatory non-PASS rows: **T-08 and T-14 (PARTIAL)** under their normative expected results; Phase 4 readiness at Task 168 was **BLOCKED — only T-08/T-14 remain** (historical readiness statement, superseded by the Task 169 owner acceptance below) (`analysis/171-task168-completion-report.md`, `analysis/172-task168-independent-audit-report.md`).

**Status change, 2026-12-20 (Task 169 — Phase 4 accepted by owner and merged):** The owner explicitly accepted Phase 4 on 2026-12-20 with the accepted external `apk-tools 3.0.5` limitation (`analysis/14` §1.7). C-11 remains historical target FAIL (not a VPN Manager implementation defect; not relabelled PASS); T-08/T-14 remain PARTIAL under their normative criteria. Residual risk retained; before release verify the exact target package-manager version and upstream fix status and repeat the relevant lifecycle test; acceptance does not claim the fix. Task 169 independently audited the documentation, fast-forwarded `main` to the accepted `work` commit and pushed `origin/main`; `work` was not deleted; protected untracked files untouched. Phase 5 and later phases are not accepted (`analysis/173-task169-completion-report.md`, `analysis/174-task169-independent-audit-report.md`).

### Phase 5 — Device Manager

**Purpose:** Discover and manage client devices without owning firewall policy.

**Current status (21.12.2026, Task 181): ACCEPTED BY OWNER and merged into `main`.** The accepted source HEAD is `6ec0227c04ea6b8dc6c9b200590f69e304af48ec`; the accepted implementation includes fixes `587e274` and `5a92ce4` with regression tests and the quoting corrections in `analysis/179`; target verification is in `analysis/180`. Residual verification risks remain accepted and are not reclassified as PASS (`analysis/14` §1.9). Acceptance does not imply product release readiness or acceptance of Phase 6 or later phases.

**Status change, 2026-12-21 (implemented on `work`, host- and race-tested on Linux; target validation pending and BLOCKED; NOT accepted):** Owner decision D-21 removes Temporary DIRECT completely from v1/Phase 5 (no `temp_direct`, `expires_at`, activation/cancellation API, UI, timer, NTP hotplug handler, runtime marker, audit or tests; SIGHUP remains logged and ignored). D-17…D-21 are recorded in `analysis/14` §1.8. The Device Manager, settings audit writer, four-method API, ACL, LuCI Devices page, package wiring, host tests and outcome-aware persistence/audit corrections (commit `a927b29dfe13f24a5bde440d5d10caa801c843d1`) are implemented on `work`; normative documents and Reports 175–179 are reconciled. WSL2 race tests passed for the affected packages. No router operation or target validation was performed; final status is `READY FOR OWNER REVIEW`, target verification is BLOCKED pending an authorized safe window, and Phase 5 remains unaccepted.

**Status change, 2026-12-21 (target verification completed on AX3000T; NOT accepted):** The authorized Test Build from `work` was verified on the AX3000T. Two confirmed defects were fixed on `work`: LAN-scope discovery rejected the sysfs `br-lan` symlink (`587e274`) and the Devices view rendered device/error text as HTML, causing stored XSS (`5a92ce4`). On the exact final build `5a92ce4` (`build_sha256` `57a5f172…`), real discovery (`dhcp_leases`, `neighbors`, `wifi` OK; `bridge_fdb` `not_installed`; state `limited`), LAN scope, classification, API/ACL matrix, persistence across restart, browser LuCI roles/states/error handling, lifecycle and resource checks passed. Controlled authorized mutation/audit, v1 migration, live empty database and real non-root account tests remain BLOCKED; destructive failure injection remains host-only. No network/UCI configuration changed. Details are in `analysis/180-phase5-device-manager-target-verification-report.md`; Phase 5 remained unaccepted and unmerged at that stage.

**Status change, 2026-12-21 (Task 181 — Phase 5 accepted by owner and merged into `main`):** The owner explicitly accepted Phase 5 Device Manager and authorized merging the reviewed work. The accepted implementation includes the fixes in `587e274` (sysfs LAN-scope/symlink handling) and `5a92ce4` (stored XSS), with their regression tests, and the shell quoting corrections in `analysis/179`; AX3000T verification is documented in `analysis/180`. Remaining limitations are retained as accepted residual verification risks and are not reclassified as PASS: controlled successful rename/set_mode/offline-delete and their audit on a dedicated test record were not performed; real router-side v1 migration was not performed (no genuine v1 fixture); separate real non-root LuCI accounts and a genuinely empty live database were not tested; destructive fault injection remains host-tested only; `bridge_fdb` is absent on the target and remains an optional discovery source. Historical reports keep their execution-time conclusions. Task 181 verified the final candidate and merged the accepted `work` into `main` with `--no-ff` (`analysis/14` §1.9). Phase 5 acceptance does not imply overall product release readiness or acceptance of later phases; no Phase 6 work is started.

Work (implemented specification):
- Read device identity and presence read-only from approved OpenWrt 25.12.6 sources: `/tmp/dhcp.leases`, `ip neigh`, Wi-Fi association (hostapd/iwinfo ubus) and optional bridge FDB; deterministic classification in `analysis/11` §7.4 distinguishes source unavailable, successful empty, stale/supporting hint, fresh positive (authorized Wi-Fi or REACHABLE neighbour), online, offline and unknown. Dynamic FDB is supporting evidence only and can remain until bridge ageing; no background polling or source failure causing mass offline.
- Canonical normalized MAC as the only identity; accept locally administered unicast MACs; a different MAC is a new record; no automatic or manual MAC merging.
- Exactly two permanent modes, `follow` and `always_direct`; no Temporary DIRECT, device groups, group bulk operations or device profile assignment. Rename uses label > current DHCP hostname > MAC fallback.
- Persist only canonical MAC, label and permanent mode in `/etc/vpnmanager/devices.json` through Storage (schema v2, atomic migration with backup, no `last_seen`/`first_seen`, no write on refresh or unchanged mutation, limit 256 with explicit `VM_ERR_DEVICE_LIMIT`). Retain offline records indefinitely; no automatic cleanup/tombstone; admin deletion only for confirmed-offline records; rediscovery creates defaults.
- Expose persisted desired state (`Resolve`) to Policy Manager; Device Manager owns no nftables rules, firewall/fwmark/ip-rule/route/DNS changes and publishes no device events in Phase 5.
- Real ubus handlers (`list`, `rename`, `set_mode`, `delete`), ACL reconciliation and canonical LuCI Devices page in `analysis/11` §13.1 (Online first, Offline second, rename, permanent mode, offline-only admin deletion, Always DIRECT explanation, degraded discovery warning, MAC randomisation note); no Temporary DIRECT, groups/profiles/bulk/merge/statistics/DNS/blocking UI.

**Exit gate:** Device identity remains stable across IP changes and reconnects; discovery classification is deterministic and source failures cannot mass-mark offline or change routing unjustifiably; offline records remain represented and retained until explicit deletion; always-direct state is deterministic and correctly persisted; Device Manager owns no networking resources; host checks pass and authorized target scenarios are verified before acceptance.

### Phase 6 — Routing & Policy Manager and Transaction Manager

**Purpose:** Implement predictable, recoverable routing of client traffic through VPN or DIRECT according to device modes, profile rules and approved priorities. Routing is the explicit primary deliverable of this phase, not a secondary detail behind Policy Manager.

**D-06 ownership (owner Option 1, Task 165, 2026-12-19):** the full staged apply/trial/commit/rollback lifecycle and the Transaction Manager (P0–P8, trial traffic verification, commit/rollback, journal/last-good recovery) belong to Phase 6. Phase 4 does not implement a partial Transaction Manager and does not claim D-06 satisfaction; until Phase 6, `vpnmanager.config.apply` and `config.discard` remain explicitly unsupported (`VM_ERR_UNSUPPORTED`). Stop/Start is not an approved substitute for D-06.

**Status change, 2026-12-23 (Task 196 — initial Phase 6 production slice, not complete).** Implemented the real IPv4 Policy Manager kernel backend and guarded TPROXY lifecycle in `internal/policy` (`Stage`/`Apply`/`Rollback`/`Remove`/`Status`), with host unit/command tests and WSL2 network-namespace integration tests passing. `cmd/vpnmand` still uses `policy.NewStub()`: production integration is blocked by the absent approved Xray transparent-listener/readiness contract; no Xray config/inbound or process ownership was changed. AX3000T was read-only preflight only; packet tests are NOT TESTED (Flow Offload software+hardware/flowtable, fw4 INPUT drop, no production listener) and no router mutation was made; TV-01…TV-05 remain NOT TESTED. Full Phase 6 routing/transaction/selection/geodata/UI work and acceptance remain open; Phase 6 is not complete or accepted. Report: `analysis/202-phase6-task196-policy-manager-backend-implementation-report.md`.

**Corrective status, 2026-12-23 (Task 197 — Task 196 audit fixes, not complete).** Closed Task 196 audit findings M-01, M-02 and M-03 in `internal/policy`: capability probes fail closed on unknown/unreadable/malformed state; Rollback requires a proven previously applied generation and matching Applied record; post-Apply verification and read-only Status revalidate critical platform capabilities. Host unit/command tests, WSL2 race and isolated WSL2 namespace tests pass. No AX3000T or production Xray integration change; target tests remain NOT TESTED and production integration remains BLOCKED by the absent approved Xray listener/readiness contract. Report: `analysis/203-phase6-task197-policy-manager-backend-audit-fixes.md`.

**Corrective status, 2026-12-23 (Task 198 — capability parsing and bounded rollback history, not complete).** Closed the remaining Task 197 audit findings in `internal/policy`: Flow Offload UCI directives fail closed on missing/empty/malformed values, and proven-applied generation history is bounded to the current and immediately previous successful generation; `Remove` clears it. Host tests, WSL2 race and isolated WSL2 namespace tests pass. No AX3000T or production Xray integration change; target tests remain NOT TESTED and production integration remains BLOCKED. Report: `analysis/204-phase6-task198-policy-manager-capability-parsing-and-bounded-history.md`.

**Task 199 status (23.12.2026 — firewall4/TPROXY/Flow Offload compatibility audit).** Read-only AX3000T inventory and exact-version audit confirmed installed firewall4 `2025.03.17~b6e51575-r2` renders `/usr/share/nftables.d/chain-pre/input/*.nft` at the start of `inet fw4` `input`, documented the native chain-prepend admission option, and separated Flow Offload concerns; no router or code change. Report: `analysis/205-phase6-task199-firewall4-tproxy-flow-offload-compatibility-audit.md`.

**Status change, 2026-12-24 (Task 200 — Phase 6 TPROXY integration, firewall4, Xray readiness, AX3000T validation; not merged, Phase 6 not complete).** Implemented and host/WSL-verified: production `vpnmand` wiring of the real Policy Manager backend/coordinator replacing `policy.NewStub()`; Xray Manager-owned transparent inbound/readiness snapshot with `pidfd_open`/`pidfd_getfd` verification of TCP+UDP sockets and `IP_TRANSPARENT`, stale identity/config and permission/unsupported negative handling; D-54 shared Flow Offload capability (both settings disabled prerequisite, separate Dashboard states and warning, server-side refusal when enabled/unknown, UI never changes UCI); package-owned firewall4 `chain-prepend/input` admission file with exact active-rule verification and no `inet fw4` edits; fail-closed planned/unexpected lifecycle ordering. Focused tests, API/UI/artifact checks, isolated WSL2 namespace tests and real pinned Xray v26.11.9 readiness test passed; full suite/race/static results are in the report. AX3000T: read-only inventory; under owner test-only authorization Flow Offload was changed `1/1` → `0/0` via UCI + `fw4 check`/`fw4 reload`, verified rendered/runtime flowtable absence with fw4 INPUT `policy drop` preserved, then restored `1/1` and verified runtime flowtable restored; no conntrack flush, reboot, networking restart, package operation or unrelated change. New-build target activation read/firewall4/listener/packet tests are NOT TESTED because §7 forbids package install/remove and the router runs the previous build; `TV-01`/`TV-04`/`TV-05` remain NOT TESTED. `main` unchanged; report `analysis/206-phase6-task200-tproxy-integration-firewall4-readiness-ax3000t-validation.md`.

**Stage B status, 2026-12-24 (Task 201 — AX3000T validation; not merged, Phase 6 not complete).** After owner server addition and manual Flow Offload disable, fixed two pre-activation defects in `733e603` (expose engine config API through `policyRuntime`; pass saved UDP allowlist into Policy Manager, configurable via `config.set`), installed corrected Test Build `20261224T130844Z-733e603` with data preserved, and validated target readiness gate, single TCP+UDP TPROXY inbound port 18081, active firewall4 admission, TCP/UDP TPROXY, original destination, fail-closed on Xray loss, Always DIRECT, DNS exclusion, UDP default/allowlist, router-originated TCP exclusion, rollback/recovery/repeated enable-disable and active/disabled LuCI states. D-54 enabled/unknown refusal, readiness/admission refusal variants, router-originated UDP and unknown-state Dashboard are **NOT TESTED** on target; open Major D-22/D-26 `direct_on_failure=true` discrepancy requires owner decision. Final state: VPN disabled, no Xray/policy, all device modes `follow`, Flow Offload left disabled, settings/UCI hashes match baseline, WAN intact, no reboot. Report: `analysis/207-phase6-task201-ax3000-clean-install-and-validation.md`. **Verdict: Stage A PASS; Stage B PASS WITH LIMITATIONS; owner review required; not merged.**

**Task 202 status, 2026-12-24 (explicit DIRECT fallback; target validation failed and build removed in Task 203; not merged, Phase 6 not complete).** Implemented and host/namespace verified explicit `ModeDirect` fallback for `direct_on_failure=true`, fail-closed capture for `false`, no automatic Xray restart, and policy-failure boundary in commit `72a0693`. Target validation on AX3000T was interrupted by management-plane lockouts: capture intercepted LAN TCP to the router itself, and starting the daemon with persisted `intent=enabled` reactivated capture before API registration. The installed build was removed in Task 203; Task 202 target validation is failed/incomplete, not PASS. Report: `analysis/208-phase6-task202-direct-fallback-and-validation-blocker.md`.

**Task 203 status, 2026-12-24 (management-plane protection and lockout remediation; host/namespace verified, target fix validation NOT TESTED; not merged, Phase 6 not complete).** Removed installed build `20261224T144538Z-72a0693` with manifest-owned removal, preserved `/etc/vpnmanager` and backups, and left AX3000T with no VPN Manager process, file, policy, rule or route. Fixed Policy Manager to apply `fib daddr type local return` before Always DIRECT/DNS/TPROXY in capture and DIRECT generations, with exact readback verification and rollback on missing/unverifiable protection. Fixed `vpnmand` to register API/ubus before component startup so failed registration cannot activate interception. Host full tests, race, vet, gofmt, arm64 cross-build and isolated namespace packet-path tests PASS; no new build was installed or activated on AX3000T, and corrected-build target/reboot validation is NOT TESTED. Report: `analysis/209-phase6-task203-management-plane-protection-and-remediation.md`.

**Task 207-R2 status, 2026-12-25 (Core cleanup ownership correction; host tests/build verified, target validation NOT TESTED; not merged, Phase 6 not complete).** Corrected Core ownership so a component is owned until `Stop()` succeeds; failed cleanup remains retryable and is joined with the original startup/publication error. Updated `internal/core`, `internal/vmerrors`, `cmd/vpnmand/main.go` comment, docs and tests. M-04 and M-05 remain unresolved. **Task 207-R2-Correction-R1 status, 2026-12-25 (Core lifecycle ownership finalization; host/WSL2/ARM64 verified, target validation NOT TESTED; not merged, Phase 6 not complete).** Fixed the remaining Core ownership defect: `Core.Start()` now rejects a new lifecycle while cleanup from a previous failed `Stop()` remains incomplete, preserving retained component ownership. Added regression test `TestCoreLifecycleFailedStopRejectsStartThenRetrySucceeds`. Full WSL2 suite result is recorded in `analysis/216-phase6-task207-r2-correction-r1-report.md`: PASS WITH 3 KNOWN BASELINE-REPRODUCED ENVIRONMENT-DEPENDENT FAILURES. No target-router installation or hardware validation performed. M-04 and M-05 remain unresolved and block the Pre-deployment Safety Gate. Report: `analysis/216-phase6-task207-r2-correction-r1-report.md`. **Task 207-R status, 2026-12-25 (startup fallback orchestration remediation; host tests/build verified, WSL2 environment-dependent daemon tests recorded, target validation NOT TESTED; not merged, Phase 6 not complete).** Remediated Task 207 audit findings M-01/M-02/M-03/m-01/m-02: Core retention now distinguishes component-start rollback (retain protected fallback) from final state-publication rollback (full rollback, no retained Capture); composite `vpn` component lifecycle and Xray stop errors are handled/joined; ProcessRunning=true transition to Capture is tested; focused Core/policy/xray/cmd tests added. M-04 and M-05 remain unresolved and block the Pre-deployment Safety Gate. Report: `analysis/213-phase6-task207-startup-fallback-orchestration.md`. **Task 204 status, 2026-12-25 (safe startup when ubus is disabled or unavailable; host/race/build verified, target validation NOT TESTED; not merged, Phase 6 not complete).** Closed Task 203 audit Major M-01: an explicitly empty `-ubus-socket` with enabled intent, ubusd connection failure, object registration rejection, partial registration, registration timeout and cancellation now refuse startup before `Core.Start`, Xray and Policy Manager, release the transport, leave settings unchanged and exit 1. With disabled intent, empty-socket diagnostic startup remains non-intercepting. Added deterministic tests with the real ubus transport and a mock ubusd, updated requirement traceability and `AGENTS.md` subsection formatting. Host full test suite, focused race tests, vet, gofmt, diff check and ARM64 cross-build PASS; no router installation, activation, reboot or target testing was performed; target validation is NOT TESTED. Report: `analysis/210-phase6-task204-safe-ubus-startup.md`.

**Task 208 status, 2026-12-25 (Policy Manager emergency recovery and observability; host/WSL2/ARM64 verified, target validation NOT TESTED; not merged, Phase 6 not complete).** Resolved M-04 by adding Coordinator.Status/Recover, API vpnmanager.policy.status and vpnmanager.policy.remove, and exposing Policy Manager status in vpnmanager.status. Recovery delegates to ownership-checked Backend.Remove, clears process-local state only after success, and never silently removes protective policy or creates DIRECT fallback. Full WSL2 suite passes with the three known environment-dependent failures; ARM64 cross-build passes. M-05 remains unresolved and blocks the Pre-deployment Safety Gate. Report: analysis/217-phase6-task208-policy-manager-emergency-recovery.md. **Task 211-Correction status, 2026-12-25 (M-04 recovery safety and traceability; host tests verified, independent audit and target validation pending; not merged, Phase 6 not complete).** Revalidated M-01 against the normative recovery contract: recovery is not a defect because Backend inspection and ownership checks remain authoritative and ambiguous state stays fail-closed. Added owned-residual, ambiguous-state, foreign-owned-table, nil-intent, resolver-error, enabled-intent, active-policy, retry and ACL-consistency tests. Updated REQ-236 traceability and test-plan scenarios 313-321. M-05 remains unresolved and blocks the Pre-deployment Safety Gate. Report: analysis/223-phase6-task211-policy-manager-emergency-recovery.md.

**Task212-R2-Correction status (2026-12-26 — D-28 mechanism audit and Tachyon/Xray comparison; documentation/research only, no implementation; not merged, Phase 6 not complete).** Corrected Task212-R1/R2 in `analysis/212-task212-r2-correction-d28-xray-tachyon-api.md` and added correction notices to both original reports. Established from exact source: conntrack-tools 1.4.8 suppresses per-entry ENOENT in `mnl_nfct_delete_cb` (exit status 0 when no other error occurs; other delete/dump errors terminate the process after possible partial irreversible deletion; ENOENT path prints an uninitialized buffer); libnetfilter_conntrack 1.1.0 builds delete requests without `CTA_ID`; Linux 6.12.112 validates `CTA_ID` only when present and only as an almost-unique 32-bit siphash pseudo-ID; Xray v26.11.9 has no active-connection enumeration or close API and its registered `RoutingService` is constructed with a nil routing-stats channel; Tachyon's 256-capped, error-ignoring Clash-API session deletion is not a D-28 mechanism and does not remove Linux conntrack entries. D-28 is preserved unchanged; endpoint-level TCP RST/FIN/QUIC CONNECTION_CLOSE is not a requirement; if exact safe identification/termination cannot be guaranteed the whole policy mutation must be refused without applying or persisting a new policy. Current VPN Manager production code still has no conntrack handling and device `set_mode` only persists/audits. **M-05 remains open; TV-05 is NOT TESTED; Phase 6 and the Pre-deployment Safety Gate remain incomplete/blocked.** Report: `analysis/212-task212-r2-correction-d28-xray-tachyon-api.md`.

**M05-Lab-01 status (2026-12-26 — isolated ctnetlink prototype and race verification; experimental lab only, no production or router change; not merged, Phase 6 not complete).** Built a standalone raw `NETLINK_NETFILTER` client under `tools/experiments/m05-ctnetlink/` that parses IPv4 TCP/UDP original/reply tuples, non-default `CTA_ZONE` and `CTA_ID`, refuses missing/malformed identity, defaults to dry-run, requires `-apply-test-delete`, and performs read-back verification. Linux 6.12.112 source confirms `CTA_ID` is a 32-bit siphash pseudo-ID of `nf_conn` address/master/net/original tuple with no generation counter, and `SLAB_TYPESAFE_BY_RCU` cache reuse can produce the same ID for a same-tuple replacement. WSL2 Ubuntu 24.04.5 (kernel 6.18.58.1-microsoft-standard-WSL2) root namespace tests passed scenarios A–J: 10 unit test functions / 30 subtests, 10 namespace subtests, 200 replacement attempts (27 equal-ID stale deletes deleted the replacement; 173 different-ID stale deletes returned `-ENOENT` with replacement surviving), 20 disappearance attempts all `-ENOENT`, 20 wrong-ID attempts all refused; partial failure left the first deletion irreversible and the failed second entry intact. **Recommendation: REJECT `CTA_ID` compare-and-delete as a strict D-28 identity guarantee.** **M-05 remains open; AX3000T and TV-05 remain NOT TESTED; Phase 6 and the Pre-deployment Safety Gate remain incomplete.** Report: `analysis/m05-lab-01-ctnetlink-prototype-report.md`.

**Task M-05 status (2026-12-26 — connection-affinity policy application replaces D-28 exact selective termination; not merged, Phase 6 not complete).** Owner-approved D-56 replaces mandatory exact selective termination with a new-connection-only policy model: policy changes apply immediately to new connections while established TCP/UDP connections retain their `DIRECT`/`PROXY`/`BLOCK` class until natural termination/conntrack expiry; no existing connection termination, global flush, automatic Xray restart or reboot. Implemented Policy Manager conntrack-mark class bits (`0x30000000`), saved-class classification before current policy, TPROXY chains/routing retained in all modes, fail-closed BLOCK, preflight refusal of foreign `ct mark` rules/missing support, device-mode and UDP-policy synchronous reconciliation with rollback, and the approved pre-confirmation warning with Russian UI localization. Host/unit tests, WSL2 isolated Linux namespace TCP/UDP/NAT/FTP-related/untracked/invalid/repeated-change tests at exact code commit `1e5bababacb6bbeaa6c68dc6a600a15272eab09b`, and ARM64 OpenWrt SDK/Go cross-build (artifact SHA-256 `a1032f50c611d0fefe98b7c7609131baa2bc4cb38e58b4fda65fcc5b459627c6`) are recorded in `analysis/m05-task-connection-affinity-report.md`. AX3000T target packet/occupancy behavior (`TV-06`) and target package install/activation remain NOT TESTED; TV-05 is retired; Phase 6 and the Pre-deployment Safety Gate remain incomplete. No router operations were performed.

**Task M-05-Correction status (2026-12-26 — C-01 desired/applied policy synchronization; not merged, Phase 6 not complete).** Corrected Critical C-01 so policy-dependent persisted changes (`set_mode`, offline device `delete`, UDP allowlist `config.set`) cannot silently diverge from applied Policy Manager policy. Implemented authoritative readback after success/error, canonical desired/applied projection comparison, synchronous actual-state Reapply, one narrow mutation lock, conditional UDP-only/expected-revision and device compare-before-restore rollback, verified persisted+applied rollback diagnostics, device deletion reconciliation without record restoration, idempotent active-policy recovery, additive status fields (`desired_policy`, `applied_policy`, `synchronized`, `sync_state`, `backend_mismatch`, `desired_applied_mismatch`, `recovery_required`, `reconcile_error`) and Health degradation while unsynchronized/unknown. D-56 semantics unchanged. Host tests, WSL2 focused/race/full verification and ARM64 OpenWrt SDK/Go cross-build at code commit `c879f10b53dcaa20b82a9777dfd52a40e5a86130` are recorded in `analysis/m05-correction-c01-report.md`; WSL2 full suite has only the three known environment-dependent `cmd/vpnmand` baseline failures (`br-lan`/`br_netfilter`/loopback environment); ARM64 artifact SHA-256 `b8f10883c4d329875a41abc0a168cde42ccc7820783e16b5695782b3285c3bd1`. AX3000T target verification (including TV-06) and target activation remain NOT TESTED; Phase 6 and the Pre-deployment Safety Gate remain incomplete; no router operations were performed. `main` and protected untracked files remain untouched.

**Task 214 Stage B status (2026-12-27/28 — AX3000T controlled Samsung routing verification; not merged, Phase 6 not complete).** Stage B PASS WITH LIMITATIONS for controlled routing, D-56 TV-06, C-01, failure semantics and selected negative checks. Two in-scope target defects were fixed on `work`: `7fa71af` (policy Status treated the owned fw4 admission rule `vpnmanager:tproxy-input` as a foreign fwmark `0x1000` conflict; regression test added) and `5c15cf6` (TPROXY inbound lacked native D-45 routeOnly sniffing, so selective domain rules did not match; `sniffing` with `http/tls/quic` and `routeOnly:true` added and invariant-enforced). Final corrected Test Build `20261227T031657Z-5c15cf6` (`0.2.0-task214-fix1`, source `5c15cf6`, manifest SHA-256 `3e88bd9d…`, `build_sha256=9cd18151…`, 17 matching files) was installed with data preserved after the owner-approved `fw4 check`/`fw4 reload` activated the admission rule. Samsung-only target tests passed: TCP TPROXY, UDP allowlist/default-DIRECT, DNS and router-local exclusion, TV-06 TCP class retention, C-01 UDP allowlist reconciliation, fail-closed (`direct_on_failure=false`) and DIRECT fallback (`true`) with no automatic restart, explicit recovery, disable, selective domain DIRECT (`api.ipify.org` via WAN) and proxy catch-all, port-53 allowlist refusal and invalid device mode refusal. Final state: `vpnmand` running `DISABLED_BY_USER`/intent disabled, all 12 devices `follow`, built-in profiles only, settings baseline hash `a10ca2f9…`, no Xray/listener, no `inet vpnmanager` table or owned IP rule/route, only authorized admission rule remains in `inet fw4 input`, Flow Offload absent/empty, no autostart, boot ID and `/etc/config` hashes unchanged, WAN/SSH/LuCI endpoint available, conntrack never flushed. D-06 Transaction Manager, D-54 refusal variants, reboot/autostart, router-originated UDP, QUIC domain sniffing, authenticated LuCI re-check and Phase 7 DNS remain open; Stage B is not Phase 6 acceptance. Report: `analysis/225-phase6-task214-stageb-samsung-routing-verification.md`.

**Task 214 Stage B completion status (2026-12-28 — host/WSL2/ARM64 closure of outstanding Stage B findings; no router operation, no commit/push; not merged, Phase 6 not complete).** Exact chat approval record supports target operations 1–10 (`1-10 можно`, 2026-12-27T02:15:53 after the numbered list of 2026-12-26T22:51:25); authorization for installing/replacing the corrected Test Builds (`7fa71af`, `5c15cf6`) was not found in the available record and is recorded as NOT VERIFIED in the report. Added compiler tests for all six current condition types, authored rule order, explicit catch-all and no Phase 6 `dns` section; fixed a compiler-boundary defect where an empty `domainStrategy` was accepted and emitted as an omitted field (now only `AsIs`/`IPIfNonMatch`/`IpOnDemand` accepted; regression test added); added WSL2 namespace tests proving bridged LAN-to-LAN delivery with bridge netfilter disabled, router-originated TCP/UDP bypass (Xray-upstream/Hysteria2/Observatory pattern), and existing UDP PROXY retention after allowlist removal. WSL2 static/full-suite/race results pass with the three known environment-dependent `cmd/vpnmand` baseline failures; ARM64 cross-build passes (static stripped AArch64, SHA-256 `d3ffc165…`). Assessment matrix, remaining target-only verification plan (including UDP TV-06, ModeBlock manual stop, QUIC/unknown sniffing, D-54 refusal, reboot/autostart, failed-rollback injection, Hysteria2/Observatory no-loop, RoutingService/manual override and geodata), lingering DIRECT conntrack affinity after temporary `always_direct` changes, and the empty `assignments.json` residual are recorded in `analysis/225` §8. D-39 normalized ordered model/per-rule BLOCK remain unimplemented (UNSUPPORTED; scenarios 278/279/288 open); Phase 6 is not accepted or complete. Changes remain uncommitted on `work` for owner review; `analysis/23` carries the coverage note.

**Task 218 status (2026-12-28 — LuCI browser-canary D-06 implementation BLOCKED at P6 contract gate; no implementation).** Recorded the owner's LuCI browser-canary and S-3 candidate-configuration decisions in `analysis/14` §15. Implementation stopped before product code because the approved mechanisms cannot reliably bind a browser request to a registered PROXY-eligible LAN device (the daemon receives only the rpcd SID; no trusted client IP/MAC reaches `vpnmand`; `canary_mac` is client-supplied) and cannot authoritatively validate the expected VPN egress (the server `Host` is an endpoint address, Observatory reports availability only, and an external IP-echo response proves only the observed egress). No Transaction Manager, candidate model, canary UI/API, tests or build were produced; `txn.NewStub()` remains; `config.apply`/`config.discard` remain unsupported. Pre-existing confirmed VPS IPv4 literals in this file were replaced with `[VPS_IP_REDACTED]` under the permanent rule. Phase 6 is not complete or accepted. Report: `analysis/227-phase6-task218-d06-browser-canary-blocked.md`.

**Task 219 status (2026-12-29 — S-3 candidate configuration model implemented and verified on host/WSL2; no router operations; Apply/Commit remain blocked).** Implemented the separate persistent candidate (`settings.candidate.json`, schema v1, bounded 1 MiB, deterministic, own revision) and confirmed-baseline marker (`settings.confirmed.json`); `config.get` reports candidate revision/state, confirmed state/revision and observed runtime state without secrets; `config.set` edits the candidate only with expected-revision serialization and never touches confirmed settings, runtime Xray, policy, last-good, rollback or intent; `config.discard` restores from a valid confirmed baseline only and fails explicitly when none exists; direct ubus/CLI `config.apply` validates the revision then returns `P6_BROWSER_CANARY_REQUIRED` without promoting or writing anything. Bootstrap migrates existing settings by creating a missing candidate atomically and idempotently, never overwrites an existing candidate, and never invents a confirmed baseline (conservative `confirmed_state=unknown` after migration). LuCI shows distinct candidate/confirmed/runtime states, disables Apply with the P6 note, and exposes Discard only when a confirmed baseline exists. ACL access for config methods is unchanged (get read; set/apply/discard/validate control-only) and verified by consistency tests. No Transaction Manager, canary UI, expected-egress verification, Commit, daemon/service, router operation or D-06 acceptance is claimed; the Task 218 P6 contract gate remains **BLOCKED** and Phase 6 is not complete or accepted. Report: `analysis/228-phase6-task219-d06-candidate-config.md`.

**Task 220 status (2026-12-29 — S-3 corrective completion; D-06 still BLOCKED at P6; no router operations).** Re-evaluated the owner direction to use the already configured VPN server as the P6 verification target: existing profiles contain connection parameters only, with no authoritative expected-egress metadata and no existing server capability that can attest a fresh browser canary or bind evidence to `trial_id`, operation, candidate revision and policy generation without server modification or a new service; trusted browser-to-device identity also remains unavailable. Therefore the P6 stop gate holds, `txn.NewStub()` remains, and no partial Transaction Manager is implemented. Completed the independent S-3 corrections: shared `config.CandidateStore` serializes all candidate edits across engine and subscriptions; `config_state` equals `candidate_state`; strategy, override, subscription manual-selection reconciliation and auto-update writers edit only the candidate and never `settings.json`/runtime/policy; approved `Enable`/`Disable` intent writes remain separate runtime-only control and do not apply the candidate; direct `config.apply` compares current candidate revision (`VM_ERR_CONFLICT` on mismatch) before `P6_BROWSER_CANARY_REQUIRED`; `config.discard` returns `VM_ERR_CONFLICT` without a confirmed baseline; candidate/confirmed marker parsing rejects missing fields, unknown fields, second JSON values and non-whitespace trailing bytes; concurrency test uses unique real changes and is deterministic under race. Future Commit must resolve the residual intent-in-confirmed-document marker boundary. Phase 6 remains incomplete and not accepted. Report: `analysis/229-phase6-task220-s3-corrections-d06-blocked.md`.

**Task 221 status (2026-12-29 — S-3 cross-process candidate serialization and runtime-intent revision boundary corrected; D-06 still BLOCKED; no router operations).** Corrected M-01 and M-02 within the approved S-3 scope. Every candidate read-modify-write (`config.CandidateStore.Load/Save/Update/Restore`, engine strategy/override, `config.set`, subscription manual-selection reconciliation on update/remove, auto-update policy, and bootstrap candidate initialization via `WithCandidateLock`) now takes the per-root in-process mutex plus a blocking exclusive Linux `flock(2)` on the dedicated stable-inode file `<persistent-root>/settings.candidate.lock`; the normal daemon and one-shot `-autoupdate` process share the same lock, including `-config` path overrides. The lock file is opened `O_NOFOLLOW|O_CLOEXEC`, validated as a regular file, mode `0600` inside the `0700` root, is never replaced or deleted, and is released by the kernel on process death; no stale-lock cleanup or network work is inside the critical section. The subscription lock is not reused because it protects subscription operations/downloads and is not a candidate boundary. Candidate and confirmed-baseline revisions and comparisons now use one canonical editable-settings projection excluding runtime-only `Intent` (`config.EditableRevision`); general full-document `config.Revision` keeps including `Intent`. `Enable`/`Disable` no longer change candidate revision, invalidate a valid confirmed marker, or change unchanged/modified state; stale candidate `Intent` is normalized to current confirmed runtime intent on read and is never authoritative; candidate save/discard preserve runtime intent; schema stays v1. Task 220 behavior is preserved: `config_state == candidate_state`, `config.apply` current-revision check then `P6_BROWSER_CANARY_REQUIRED`, stale Apply conflict, no-baseline discard conflict, strict parsing, unchanged ACL and no Xray/policy/firewall/runtime-intent side effects. Host-applicable, WSL2 focused/race/repeated cross-process/full-internal, ARM64 cross-build and OpenWrt SDK package-build verification passed (ARM64 binary SHA-256 `0c7e7c701f0bdd4b001f7d6a4bbc5c1ec4594b3730c1468ba762ab4cbf6bd011`; SDK APK `vpnmanager-0.2.0-r3.apk` 15,932,432 bytes SHA-256 `0b61069152cd40305153f00800aa206c5f9b51e9835f490711fbd860ce1fc31a`; CI run 52455962306 success at `3bd6dce`); WSL2 `cmd/vpnmand` retains the same three known environment-dependent baseline failures, not hidden. No router operations occurred; D-06/P6 remains **BLOCKED**, Phase 6 is incomplete and unaccepted. Report: `analysis/230-phase6-task221-candidate-serialization-and-revision-boundary.md`.

**Task 222 status (2026-12-29 — Task 221 M-01 corrected and verified; bounded P6 attempt stopped at the same trust gate; Phase 6 not accepted; no router operations).** Fixed the scheduled auto-update path propagation: the generated crontab command now passes the daemon's exact `-config` path plus the resolved `-lock-dir` and `-log-dir` overrides as POSIX-shell-quoted arguments, with `%`/`#` emitted through `printf` so the line is safe for OpenWrt 25.12.6 BusyBox 1.37.0 crond (`#` ends the line, `%` is literal) and standard crontabs; line breaks and relative paths are refused explicitly. The daemon and one-shot now derive the same persistent root, candidate lock inode, subscription lock and log directory. Regression tests cover quoting/escaping in shell execution, custom-root crontab generation, a real one-shot subprocess run with a custom root containing spaces/`%`/`#`/`'`, lock-inode stability and explicit failure on an unusable root; Task 220/221 candidate, revision, Intent and lock behavior is preserved and host/WSL2/race tests pass. The bounded P6 attempt confirmed from exact source that uhttpd/rpcd/ubus give `vpnmand` only the SID (no trusted LAN browser IP/MAC) and that existing profiles/Observatory/IP-echo/access logs provide no authoritative trial-correlated expected-egress proof; three mechanisms were evaluated, a loopback test-only nonce/evidence prototype was added and passes its negative cases, but production P6 is NOT implemented and P6 remains BLOCKED on the two owner decisions recorded in `analysis/14` §19. `txn.NewStub()` remains; full D-06 P0–P8 is not implemented; Phase 6 is incomplete and not accepted; ARM64/SDK builds are build-only; router target NOT TESTED. Report: `analysis/231-phase6-task222-task221-corrections-and-p6.md`.

**Task 223 status (2026-12-29 — production D-06 Transaction Manager integrated; revised `READY_LOCAL` P6; offline verification complete; not Phase 6 accepted; no router operations).** Replaced production `txn.NewStub()` with `internal/txn.Manager` implementing the complete P0–P8 Apply/Commit/Rollback/recovery workflow. Core keeps the single operation slot/idempotency; Xray Manager keeps Xray process/listener ownership; Policy Manager keeps sole nftables/fwmarks/ip rules/routes/interception ownership with a transaction guard; Storage performs durable writes. S-1 P2: initial activation without running managed Xray returns `SKIPPED / NO_RUNNING_MANAGED_XRAY`; already-running managed Xray uses Observatory PASS/FAIL; SKIPPED does not waive P6. Owner-approved revised S-2 P6 verifies local readiness only and returns `READY_LOCAL`, bound to operation/candidate revision/config hash/policy generation, checking active Xray config identity, process/readiness, TCP and UDP TPROXY sockets owned by managed Xray, `IP_TRANSPARENT==1` on both, applied policy generation/projection/invariants and absence of stale/unknown/contradictory state, with pre-Commit recheck; P6 never claims external VPN connectivity/egress. S-4 Commit publishes complete `last-good/<id>.json` snapshot first and v2 `settings.confirmed.json` marker last as the single commit point, with exact previous backups and deterministic crash recovery; v1 markers are legacy/rejected as confirmed baseline. S-5 allows at most one automatic recovery attempt per daemon start, no loop, diagnostics preserved, management plane available, explicit `Recover` or new daemon start for retry. LuCI, ubus and CLI `config.apply` invoke the same pipeline; expected revision/idempotency/ACL preserved; obsolete browser-canary requirement, `P6_BROWSER_CANARY_REQUIRED` and test-only prototype removed; LuCI waits for terminal Commit and discloses `READY_LOCAL` local-only scope. Host/WSL2 internal tests, fault-injection and real `os.Exit` crash/restart tests, race tests, ARM64 cross-build and OpenWrt 25.12.6 SDK package build recorded in `analysis/232-phase6-task223-transaction-manager.md`; physical router/hardware and real VPN egress **NOT TESTED**; Phase 6 remains unaccepted. Normative updates: `analysis/10`, `11` §11, `12` §3.2/§3.13, `13` §4.1.1/§5.4, `14` §20, `17`, `23`, `52`. Report: `analysis/232-phase6-task223-transaction-manager.md`.

**Task 223 independent audit and Task 224 status (2026-12-29 — four Major findings corrected; offline pre-deployment checks complete; Phase 6 not accepted; target validation NOT TESTED).** Independent audit of Task 223 found four Major findings: **M-01** Apply forced runtime Intent enabled (`workflow.go` and `config.go`), violating S-3/REQ-255; **M-02** recovery reconciliation compared against stale snapshot runtime inputs instead of authoritative persisted settings, Device Manager `Resolve` and Policy Manager actual state; **M-03** failed automatic recovery left `Manager.Start` returning nil so the VPN component could start with unconfirmed settings; **M-04** previous-policy capture in P0 and the Policy Coordinator transaction guard in P3 were not atomic, while device/UDP mutations used a separate API mutex. Task 224 corrects all four: runtime Intent is resolved from authoritative confirmed settings, preserved across Commit/rollback/recovery, and disabled-Intent Apply is refused with `VM_ERR_INVALID_STATE` before side effects; recovery derives Intent from restored `settings.json`, checks persisted Xray bytes against the snapshot hash, derives device/UDP policy through authoritative interfaces, and fails closed on unknown/mismatch; `Manager.Start` returns an error on unresolved recovery, `Core.RecoveryFail` withdraws readiness and blocks overwrite/intent changes while ubus/LuCI diagnostics remain available, and admin-only `vpnmanager.config.recover` performs recovery → `RetryStart` → `ReconcileRuntime`; the Policy Coordinator atomically captures the previous applied generation and owns one transaction lease/mutation boundary covering transactions, device/UDP/Enable/Disable/Reapply/Recover. Added host/WSL2 tests include M-01–M-04 regressions, deterministic concurrency barriers, Core+Transaction Manager composition, daemon ubus diagnostic composition, and API/ACL tests. Normative documentation (`analysis/10`, `11`, `12`, `13`, `14`, `17`, `23`, `52`), `AGENTS.md` obsolete-file cleanup and Task 223 correction notice are updated. ARM64 and OpenWrt 25.12.6 SDK APK artifacts were built from commit `7f53858`; no router operation, Samsung/ADB or traffic test was performed; physical AX3000T target tests remain a separate authorized task and the unresolved Task 214 PC Internet incident is disclosed in the target-test plan. Report: `analysis/233-phase6-task224-task223-audit-corrections.md`.

**Task 224 corrective continuation status (2026-12-29 — M-03 post-start recovery lifecycle and M-06 target-test preflight corrected; ready for independent audit; Task 224 remains unresolved/unaccepted; Phase 6 not accepted; target validation NOT TESTED).** Independent audit of Task 224 found M-03 still unresolved: final `ReconcileRuntime` ran after `Core.Start` published readiness, and failure left `Core.running=true` with owned started components so `RetryStart` refused same-daemon recovery. Corrective implementation makes final reconciliation a Core `StartupFinalizer` that runs after components start and before readiness publication; failure retains component ownership and protective/Capture policy, records `recovery_failed`, withdraws readiness and keeps ubus/API diagnostics available; explicit `RetryStart` retries only finalization against the existing component set without restarting components, and publishes readiness only after success. `main` no longer performs a separate post-Start reconciliation. M-06 adds the permanent per-scenario target-test preflight to `AGENTS.md` and the Task 224 report: before every individual router network-test scenario, every non-Samsung device must be set to `Always DIRECT`, re-read and verified authoritatively with redacted per-device evidence, or the scenario is aborted before traffic; Samsung SM-A500F remains the only permitted test VPN traffic device. Host/WSL2 composition tests cover post-start failure, same-daemon recovery, repeated Recover, protective policy and shutdown; target tests were not executed. Task 224 remains unaccepted pending independent audit and explicit owner acceptance; report addendum in `analysis/233-phase6-task224-task223-audit-corrections.md` Section 18.

**Task 224 corrective continuation status (2026-12-29 — M-07 Core lifecycle synchronization corrected; ready for independent audit; Task 224 remains unresolved/unaccepted; Phase 6 not accepted; target validation NOT TESTED).** Independent audit of Task 224 found M-07: `Core.Start`, `Core.RetryStart`, startup finalization and `Core.Stop` could concurrently manipulate component ownership and publish contradictory lifecycle states, and `main` stopped Core before draining ubus. Corrective implementation adds a Core-owned lifecycle handle with cancellation/completion and stale-publication guards; `Stop` cancels and waits (bounded) for in-flight finalization before cleanup, preserves ownership on timeout, and drains ubus before Core stop. Explicit same-daemon recovery still succeeds when shutdown has not superseded it; no duplicate component Start/Stop. Host/WSL2 and race tests pass; target tests not executed. Report addendum in `analysis/233-phase6-task224-task223-audit-corrections.md` Section 19.

**Task 224 corrective continuation status (2026-12-29 — M-07-R1 lifecycle admission, shutdown ownership and publication ordering corrected; ready for independent audit; Task 224 remains unresolved/unaccepted; Phase 6 not accepted; target validation NOT TESTED).** Independent audit of `f6306e6` found M-07-R1: `Core.Stop` released `shuttingDown` before component cleanup and `beginLife` split admission from handle installation, allowing `Start`/`RetryStart` to cancel Stop during cleanup; the cancellation test did not prove a blocked finalizer and no deterministic publication-versus-shutdown race test existed. Corrective implementation separates start work ownership from Stop ownership with atomic admission, keeps the shutdown gate authoritative through cleanup and terminal publication, makes concurrent Stop wait without duplicate cleanup, retains ownership and retryability on cleanup failure/timeout, and serializes guarded StateStore publication with authoritative pending shutdown repair so stale finalizers cannot leave READY or overwrite terminal state. New deterministic tests cover Start/RetryStart during cleanup, concurrent Stop, cleanup failure/timeout, blocked cancellation, state publication race and late finalizer success/error; host/WSL2 tests and race checks pass, ARM64 cross-build and OpenWrt 25.12.6 SDK package build pass. Task 224 remains unaccepted pending independent audit and explicit owner acceptance; report addendum in `analysis/233-phase6-task224-task223-audit-corrections.md` Section 20.

**Task 213 Stage A status (2026-12-26 — AX3000T clean reinstallation and non-interception safety verification; not merged, Phase 6 not complete).** Offline Gate PASS (no new Critical/Major), Task202 management-plane/startup failure chain verified in current source and focused tests, and Test Build `20261226T221728Z-3660c1d` (`0.2.0-task213`) built from exact `work` HEAD `3660c1dacfe843512c8392082d2f98d0da568b4d` with pinned Xray `1d2987a9…`; manifest SHA-256 `9c1c4467…`, `build_sha256=447c7728…`, 17 matching installed files. Removed only the verified previous `/etc/vpnmanager` data and the four exact Task201–203 backup directories after confirming manifest absence and Task203 clean payload state; no contents displayed or restored. Installed via existing `tools/test-install.sh` dry-run and normal run with `VPNM_TEST_HELPER`; no APK, autostart or service start by installer. Started `vpnmand` once via `/etc/init.d/vpnmanager start` (PID `10555`): ready `DISABLED_BY_USER`/`intent=disabled`, 13 ubus objects, authenticated API and headless LuCI page available, unauthenticated access denied, Xray absent, no `:18081` listener, no `inet vpnmanager` table/mark/IP-rule/route, autostart disabled, no server credentials. Firewall/nftables/routes/DNS/UCI/Flow Offload hashes unchanged; boot ID unchanged; conntrack never flushed. Observation: running `inet fw4` was not reloaded (prohibited), so policy status honestly reports fail-closed `VM_ERR_CAPABILITY`/`recovery_required=true` because the installed admission rule is not yet active; no interception state exists and future activation would refuse until an authorized firewall reload/boot. No VPN traffic, interception activation, reboot or Samsung test occurred; D-56 TV-06 and Phase 6 target-only/D-06 Transaction Manager items remain open. Stage A is safe for owner manual server configuration while disabled; Phase 6 is not accepted or complete. Report: `analysis/224-phase6-task213-clean-reinstall-stage-a.md`.

**Stage A status, 2026-12-24 (Task 201 — clean reinstallation and AX3000T validation; historical stage; not merged, Phase 6 not complete).** The previous Test Build was backed up outside package directories, disabled/stopped, removed with its identified residual directories and stale autoupdate crontab entry, then replaced by the Task 200 Test Build built from exact `c0e18ff633bdde4e30891ee05a86623a2a6d80ff` (build `20261224T124328Z-c0e18ff`, version `0.2.0-task200`, 17 files, arm64, pinned Xray hash matched). `vpnmand` started under procd (PID `8975`), 13 ubus objects registered, temporary-SID API and authenticated headless-browser Dashboard checks passed; no server was added or old configuration restored; no policy, Xray or listener remains; Flow Offload stayed `1/1`; WAN/LAN connectivity remained intact; conntrack was not flushed; no reboot or networking restart occurred. Stage B target validation is **NOT TESTED** pending the owner adding a server through LuCI and explicitly authorizing continuation. Report: `analysis/207-phase6-task201-ax3000-clean-install-and-validation.md`. **Stage A PASS; Task 201 in progress at the mandatory owner pause.**

This is the highest-risk phase. It must not be rushed or combined with unrelated UI/maintenance work.

Work:
- Implement Policy Manager as sole owner of `inet vpnmanager` (separate from `inet fw4`), fwmark, `ip rule`, policy routing table/local route, effective routing decision and TPROXY lifecycle. Do not compete with fw4/netifd or write UCI network/firewall configuration, global sysctls or Flow Offload settings.
- Implement LAN-client-only interception in PREROUTING with no general OUTPUT chain; explicit exclusion of router-originated traffic, Xray upstream connections, Hysteria2 UDP/QUIC and Observatory probes; no interception loop.
- Implement traffic interception (TPROXY with `IP_TRANSPARENT` and original-destination preservation), fwmark/`ip rule`/local route staging, and minimal rule/set design; no per-device/per-port rule explosion.
- Implement Policy Manager effective `DIRECT`/`PROXY` decisions and reason/generation, Always DIRECT first, UDP default DIRECT with explicit allowlist, profile routing rules and their approved order, and balancer/fallback behavior.
- Implement approved failure behavior (D-22/D-23/D-24): `direct_on_failure` for all-servers-unavailable, unexpected Xray exit, user stop and boot restoration; Policy Manager/transaction failure preserves last applied policy, never silently removes interception or switches to DIRECT; failed rollback enters `DEGRADED/POLICY_EMERGENCY`; `WAN_DOWN` outranks VPN fallback and preserves policy.
- Implement manual-stop behavior distinctly from engine failure; `direct_on_failure=true` goes DIRECT for VPN-intended traffic, `false` blocks it; Always DIRECT remains functional; UI identifies user-requested stop (D-22/D-25).
- Implement D-16/D-26 engine failure: `vpnmand` survives, no automatic Xray restart/timer/watchdog, explicit admin recovery; policy follows approved DIRECT/block behavior; bounded recovery via existing ProcessManager/procd is a future TODO only.
- Implement listener-readiness gating, atomic nft policy staging/apply, rollback and failed-rollback emergency, status/mismatch detection, cleanup and recovery. No rule points at a closed port; missing listener hits explicit terminal drop, not unintended DIRECT.
- Implement preflight checks for `kmod-nft-tproxy`, protocol support, conntrack-mark class capability (`CONFIG_NF_CONNTRACK_MARK`), foreign `ct mark` ownership, table/mark/hook occupancy, fw4 chain order/INPUT, `br_netfilter` compatibility and Flow Offload compatibility. Never overwrite unknown external state; refuse activation when unsafe/unknown incompatible conditions exist.
- Implement Flow Offload detection and Dashboard warning only after actual incompatibility detection (D-27; never auto-disable or modify Flow Offload); if unsafe bypass is demonstrated, refuse TPROXY activation.
- Implement connection-affinity policy application (D-56, supersedes D-28 exact selective termination): policy changes use the new generation immediately for new connections; existing TCP/UDP connections retain their DIRECT/PROXY/BLOCK class until natural termination or conntrack expiry; no connection termination, CTA_ID/tuple deletion, global conntrack flush, automatic Xray restart or reboot; show the approved warning before confirmation; fail closed on policy/mark-support errors and preserve transaction guarantees; reconcile policy-dependent persisted mutations from authoritative readback with guarded rollback and additive desired/applied status per REQ-248/C-01.
- Implement Transaction Manager phases P0–P8: prepare, validate, outbound preflight, stage policy, start engine, apply policy, trial, commit, rollback; persist intent/last-good and test failure injection at every phase.
- Implement server-selection behavior per D-34/D-38/D-46/D-47: Observatory remains the only probe source; automatic selection is exact native Xray Balancer/strategy behavior with native single-observation availability, no custom health manager/controller/timer/thresholds, and no promise of one persistent active server for `random`/`roundRobin` (D-46/D-51). P6-01 is closed by owner approval of built-in `RoutingService`; VPN Manager calls only `GetBalancerInfo`/`OverrideBalancerTarget`, listener literal IPv4 loopback `127.0.0.1:<port>`, with full local-service exposure documented (D-34). Manual preference and runtime override are limited to source-confirmed set/empty-target clear/`GetBalancerInfo`/restart loss; automatic backup/return and unavailable-override cleanup are not provided in v1 (D-47 Option B, CLOSED by Task 192 owner decision) and must not be invented. No parallel health manager or own probes; no Xray restart merely for runtime target changes.
- Implement the normalized Phase 6 routing profile/rule model (D-39/D-50/D-52): Global Proxy/Global Direct/Selective modes, ordered rule IDs, at most one condition group per condition type (duplicate groups rejected), AND across condition types, OR within values, first match, DIRECT/PROXY/BLOCK actions (BLOCK→`blackhole`), explicit deterministic default/catch-all, no accidental first-outbound default, strict validation and pinned `xray run -test`; v1 profile migration. Keep all three `domainStrategy` values; emit only `routing.domainStrategy`; reserve the Xray `dns` section for Phase 7 DNS Manager ownership (D-50). Conditions limited to approved v1 types; no nested/NOT/scripts/keyword/regexp/process/device-identity matching.
- Implement HAPP as approved input/reference format only (D-40): preserve `RouteOrder` group precedence, map routing lists/actions/default/domainStrategy, report imported/ignored/unsupported/attention fields and semantic differences, no raw HAPP persistence, no DNS/FakeDNS/UseChunkFiles in Phase 6. Permanently exclude Mihomo/Clash and sing-box (D-41): no imports/providers/`.srs`/adapters/dependencies.
- Implement RoscomVPN data source and native Xray geodata updater ownership (D-42/D-43/D-44/D-48/D-49): canonical `.dat` URLs, `/usr/share/xray` assets, `geodata.cron` initial `@every 24h` configurable, `outbound: direct`, HTTPS; Xray downloads/replaces/reloads; VPN Manager configures and exposes honest observable file/error status only; no parallel downloader/updater/cron/conversion. Record native limitations (no checksum, non-atomic pair/mixed partial reload, no total download deadline/free-space preflight, no fsync/status API/catch-up, missing initial files fatal) and validate AX3000T resource behavior under scenario 286 before claiming target suitability. **GeoIP/GeoSite initial installation bootstrap (D-48, CLOSED for bundling by Task 192; only initial provisioning remains an owner decision):** exact v26.11.9 cannot download missing initial assets (`app/geodata.New` rejects via `ResolveAsset`/`os.Stat`; cron has no immediate run). Bundling the initial `.dat` files is not approved. The package-shipped seed option is eliminated. The remaining owner decision is the initial-provisioning method: manual placement or a separately approved bootstrap. The LuCI-confirmed installation UX must not be claimed until provisioning is decided and in place.
- Implement server/subscription/no-server lifecycle (D-37): clean preference/override on deletion and subscription removal; preserve profiles/rules; no-server stops Xray and blocks autostart; adding subscription does not autostart; preserve autostart across upgrade; warn/control restart-causing changes; no unnecessary restart.
- Reconcile D-32 DNS contract with the routing model: Phase 6 remains DNS-free; Policy Manager owns effective class/reason/generation and DNS Manager consumes it in Phase 7 without duplicate classifier or direct network mutation.
- Implement the Phase 6 → Phase 7 contract (D-32): Policy Manager returns the already-computed `DIRECT`/`PROXY` class with reason/generation for `Context=dns`; DNS Manager consumes it without a duplicate classifier; DNS interception requests use the Policy Manager interface; no DNS implementation in Phase 6.
- Implement Dry Run and diagnostics that distinguish desired policy, applied generation, engine health, raw/derived server health and derived fallback; never claim active/protected from a running process or written file alone.
- Record the early-boot limitation (D-25): no separate pre-start protection, extra init script, daemon or watchdog; no protection claim before policy initialization; record leak risk as accepted.
- Build namespace/virtual-network tests and fault-injection tests before target-device testing. Run target checks only in owner-approved windows with a recovery path.

**Explicit Phase 6 exclusions:** DNS Manager implementation, DNS interception, DNS upstream management, DNS cache, FakeDNS/HAPP DNS settings, backup/restore, automatic Xray restart, watchdog/restart loop, full final UI redesign, packaging/sysupgrade work assigned to later phases, automatic Flow Offload disable/modification, global `br_netfilter`/sysctl changes, new daemons/dependencies without documented gap, Mihomo/Clash/sing-box compatibility (imports/providers/`.srs`/adapters), parallel VPN Manager geodata downloader/updater/cron/conversion, nested/NOT/script routing expressions and keyword/regexp conditions.

**Mandatory dependency on Phase 7 (base contract established by D-32, extended by D-50; complete DNS integration contract closed by D-53 Option A in Task 192; normative in `analysis/11` §3/§4 and `analysis/10` §16.8):** Policy Manager owns effective routing class; DNS Manager in Phase 7 consumes `DIRECT`/`PROXY` via the defined interface, owns DNS policy/runtime and the generated Xray `dns` section only, uses Policy Manager for firewall needs and does not reclassify. This preparation does not move DNS implementation into Phase 6. **P6-01 closure (D-34/D-38):** P6-01 is closed as an owner-decision blocker; REQ-205/REQ-206 remain mandatory and final Phase 6 acceptance still requires all mandatory requirements. P6-01 does not block independent TPROXY/Policy/Transaction work; report 191 keeps its historical BLOCKED conclusion. **Task 192 resolutions (CLOSED):** P6-02/D-47 is CLOSED by owner-approved Option B for v1 (manual override is explicit set/clear; an unavailable forced override can bypass `fallbackTag` until cleared; no automatic backup/return; automatic backup/return move to post-v1 TODO; Option A superseded/not selected). P6-03/D-48 is CLOSED for bundling: bundling initial `.dat` files is not approved and the package-shipped seed option is eliminated; only the initial-provisioning method remains an owner decision (manual placement or a separately approved bootstrap). P6-04/D-53 is CLOSED by owner-approved Option A: Phase 6 does not implement router-global DNS policy, DNS interception or DNS redirection for router-originated traffic; router-originated traffic remains DIRECT; Phase 6 provides the stable effective client routing-class contract (`DIRECT`/`PROXY`) for Phase 7; DNS Manager in Phase 7 owns DNS policy/runtime and uses the Policy Manager interface; Option B is not selected. Xray internal routing lookups do not carry the originating LAN client's identity or effective routing class through the pinned DNS lookup interface; the router-global DNS policy for these lookups is therefore not implemented in Phase 6. Phase 7 DNS implementation must not begin on the assumption that Xray internal routing lookups inherit per-client DNS policy.

**Required target checks:** G1–G7, TPROXY/firewall4 interaction (`TV-03`), Flow Offload/flowtable matrix (`TV-02`), `br_netfilter`/bridge path (`TV-01`), table/mark/hook/module occupancy (`TV-04`), router/Xray/Hysteria2 upstream exclusion, UDP behavior (W-06), connection-affinity conntrack-mark target packet behavior (`TV-06`; `TV-05` exact termination retired by D-56), fallback/DIRECT/block behavior, rollback/recovery (W-04), firewall lifecycle and resource limits. Target-only items remain NOT TESTED until executed; unsafe conditions refuse activation.

**Exit gate:** Host and integration tests prove ownership, ordered routing model (AND/OR/first-match/actions/default/catch-all, duplicate condition groups rejected), sniffing safety, HAPP translation, RoscomVPN category handling, native geodata updater configuration/limitations, source-confirmed manual override behavior within the D-47 decision, rollback, failure semantics, native automatic selection semantics and Phase 6→7 contract; AX3000T tests confirm fail-closed or approved DIRECT behavior, no unintended traffic leakage, correct firewall4 lifecycle, Flow Offload compatibility/refusal, Hysteria2/UDP bypass, rollback/recovery and geodata resource/restart behavior; every requirement and new scenario 233–292, M-05 scenarios 322–332 and M-05-Correction scenarios 333–340 is traced and status is accurate. Task M-05 connection-affinity implementation is host/WSL2-namespace/ARM64-build verified only; AX3000T target class-retention evidence (`TV-06`) is NOT TESTED and does not close Phase 6 or the Pre-deployment Safety Gate. Any unresolved release-blocking W/RB/TV item remains explicitly open; P6-01 is closed, REQ-205/REQ-206 remain mandatory. D-47 (Option B) and D-53 (Option A) are CLOSED by Task 192; D-48 is CLOSED for bundling (no bundling; package-shipped seed eliminated), with only the initial `.dat` provisioning method remaining an owner decision; their residual parts (manual override limitations, initial `.dat` provisioning, Phase 7 DNS implementation) remain explicitly scoped. The Phase 6 → Phase 7 DNS integration contract is closed at the architecture level by D-53 Option A. Phase 6 is not marked complete or accepted here. Native geodata updater limitations are documented known limitations in `analysis/10` §16.11 and report `analysis/194`; owner risk acceptance is pending AX3000T target verification (M-02/D-49); no target PASS is inferred from source/host checks.

### Phase 7 — DNS Manager

**Purpose:** Implement DNS management and its integration with the already implemented routing and policy system before the v1 release. This is a real implementation phase, not an architecture-review-only milestone.

Work:
- Implement DNS Manager responsibilities and the DNS resource ownership boundary.
- Implement DNS query interception and the integration required to direct queries through the correct DNS path, using the Phase 6 Policy Manager interface; DNS Manager must not directly modify Policy Manager-owned network resources.
- Implement DNS selection according to the effective traffic-routing policy.
- Implement Local/DIRECT and Always DIRECT DNS behavior.
- Implement DNS behavior for traffic routed through VPN according to the applicable profile/routing rules.
- Implement bootstrap resolution for VPN server and DNS upstream hostnames, including prevention of DNS dependency cycles.
- Implement DNS transport and upstream configuration.
- Implement DNS cache ownership and isolation where required by different DNS policies.
- Implement DNS-specific fallback and failure behavior, independently from traffic fallback; do not silently inherit `PROXY_FALLBACK_DIRECT` for DNS.
- Implement DNS service health, meaningful operational states, diagnostics and recovery.
- Implement the ubus API, ACL, persistent data model and required LuCI integration contracts.
- Implement tests for normal operation, DNS upstream failure, VPN unavailability, Bootstrap failure, routing interaction, loops, fallback and recovery.

Use the existing research and previously discussed architecture as input. Do not silently convert every historical proposal into an approved requirement. Assess platform-native OpenWrt mechanisms and existing components against the actual requirements and exact target versions before proposing a custom component or dependency; a custom component or dependency is justified only by a documented capability gap.

Resource ownership boundary: Policy Manager remains the sole owner of nftables, fwmarks, `ip rule` and routing tables; DNS Manager owns the approved DNS policy, DNS configuration and DNS runtime responsibilities; if DNS interception requires firewall rules, DNS Manager must use the defined Policy Manager interface. Do not create a second owner for dnsmasq configuration or another parallel system-DNS manager; do not add a daemon, timer, scheduler, health manager or dependency without demonstrated need.

DNS scope restrictions (remain out of v1 unless separately approved): AdBlock, AdGuard functionality and ads/tracker lists; Malware/Phishing filtering; domain blocking and DNS filtering; per-device DNS attribution and DNS-level statistics; FakeIP; IPv6 support, IPv6 Guard and IPv6 tests; broad claims that arbitrary DoH over HTTPS/443 can be blocked; any automatic DNS fallback that silently bypasses the selected VPN DNS policy.

**Phase 6 dependency (established contract; complete DNS integration CLOSED by owner-approved D-53 Option A in Task 192; P6-04/D-53 CLOSED; DQ-09 closed by D-53):** consume the effective routing class from Policy Manager (no duplicate classifier or network-resource ownership) and submit DNS interception requests through the Policy Manager interface. Phase 7 must not assume that Xray internal routing lookups inherit per-client DNS policy; the router-global DNS policy for those lookups is not implemented in Phase 6 (D-53 Option A).

**Exit gate:** DNS Manager is implemented and verified against Phase 6 routing; DNS API/ACL, data model, diagnostics and recovery are tested; no competing network-policy owner is introduced.

### Phase 8 — Product UX and operational LuCI

**Purpose:** Complete the product interface on top of implemented and stable routing and DNS APIs.

Implement only the U9 v1 items that remain in scope:
- Overview with actual daemon, Xray, routing/policy and DNS states; distinguish unavailable, stale, and API-error data.
- Subscription/server/profile screens, strategy selection, manual override, and explicit enable/disable/recovery actions.
- Device screens with Always DIRECT and clear effective-mode explanation. The Devices page and Device Manager API already exist from accepted Phase 5 work; reconcile existing functionality and identify only remaining integration or UX work.
- DNS settings and DNS diagnostics.
- Settings with Saved/Applied/Pending semantics and safe apply/discard flows.
- Logs: daemon and the two approved Xray log files, approved levels/tail sizes, and the approved OpenWrt `logrotate` mechanism. Do not create a custom log manager or manual clear feature.
- Diagnostics and masked export.
- Persistent settings audit and the approved limited Undo behavior.
- Backup/restore with integrity checks and the approved unencrypted-backup warning.
- Maintenance Mode and recovery UX.
- Self-update only after package lifecycle and rollback are implemented and verified.

Every screen must consume real API data. No placeholder buttons, fake state, unsupported controls, or claims that exceed measured behavior.

**Exit gate:** The principal user flows work end-to-end in LuCI; API/ACL permissions match the registry; accessibility, errors, pending state, and secret masking are tested.

### Phase 9 — Packaging and package lifecycle

**Purpose:** Package the real product only after its installed payload and runtime contract are stable, including completed DNS Manager and its actual runtime dependencies.

Work:
- Derive the APK manifest from the actual final components, paths, permissions, dependencies, services, defaults, and logrotate integration. Do not copy the parked Task72 manifest or scripts.
- Build the single approved `vpnmanager` APK containing the project's Xray build; verify the approved conflict with external `xray-core` using the real target SDK/package resolver.
- Validate dependencies against the actual OpenWrt 25.12.6 feeds and APK metadata. Do not infer package dependencies from host builds or old recipes.
- Implement install, upgrade, removal, and sysupgrade preservation only for files and state that actually exist.
- Ensure removal stops services, removes only package-owned runtime/network objects, preserves or deletes user data according to the approved uninstall policy, and never damages unrelated OpenWrt configuration.
- Generate a manifest/checksum from the real package payload and test it against installed files.
- Test fresh install, upgrade from previous package, interrupted install/upgrade, removal, reinstall, backup restore, and sysupgrade preservation.
- Create test-install/test-remove tooling only when it tests this real package and real file manifest.

**Status (2026-12-07, Task 72 continuation, merged into `main` in `56f385c`, source `3b16e83`):** the parked Test Build, install and removal tooling is adapted to `main` after Task 79. Reused unchanged: `tools/test-install.sh`, `tools/test-remove.sh`, `tools/test-lifecycle.sh`, `tools/lib/common.sh`, `internal/testmanifest`, `packaging/vpnmanager`. Restored: `files/lib/upgrade/keep.d/vpnmanager`. The §7 lifecycle harness of No. 80 is implemented in the existing `cmd/vpmtestctl` on the Task 79 `ProcessManager`; no second launcher, lock, manifest tool or harness was added. `tools/build-test.sh` builds `linux/arm64` with `CGO_ENABLED=0`, stripped, injects the version into `vpnmand`, refuses a layout with symlinks or manifest drift, and refuses to record permissions on a filesystem where `chmod` has no effect.
**Evidence:** `verified in test environment` on the host only — isolated-root install/remove lifecycle 212 checks passed, harness 28 passed with 1 blocked, complete ten-entry ARM64 Test Build reproducible; `vpnmand` measured from source `b9b75c3` (tooling head `3b16e83`, merge `56f385c`) is 3 473 568 B with SHA-256 `eb5db8932c69cdeed37bc151d4f24389eb4d8b204ad72387f68026dde1cfb3c6`, and the pinned Task 78 Xray is recorded in `analysis/82` §13 (B-7 evidence exists; the tested commit is still to be frozen). At that point no router action and no E-05 had been performed, and the product still had no call of `ProcessManager.Start()` (B-2). **Not** `Target-verified` then; E-05 was executed later in Task 103. Report: `analysis/82-task72-testbuild-adaptation-report.md`.
**Exit gate:** Reproducible APK; resolver and dependency checks pass; install/upgrade/remove/sysupgrade tests pass on the target; no missing payload files or orphaned system state.

**Scope reconciliation (2026-12-20, Task 165-F1):** previous-release package
upgrade, full sysupgrade preservation/restore, backup/restore and reboot
recovery remain obligations of Phase 8/9 (with full boot/reboot/sysupgrade
acceptance in Phase 10). They are OUT OF PHASE for Phase 4 and were not performed
in Task 165-F1 (no upgrade, sysupgrade, restore or reboot). Existing Task 165
`sysupgrade -l/-b` retention query and synthetic `r1` probe upgrade mechanics
remain recorded; full restore/reboot and previous-product-release upgrade are
NOT TESTED. This removes no requirement: the Phase 9/10 exit gates still require
them. Phase 4 matrix rows T-08/T-14 remain PARTIAL only for C-11; see
`analysis/167` §9. **Task 167 owner decision (20.12.2026):** C-11 is an accepted
external `apk-tools` platform limitation for the current development stage
(historical FAIL retained), not a VPN Manager implementation defect; T-08/T-14
remain PARTIAL under their normative expected results. Until release, use the
existing test-install/test-uninstall workflows for package lifecycle
verification and reassess target package-manager behavior before release
without assuming a fix. See `analysis/14` §1.6 and `analysis/169`.

### Phase 10 — Release Candidate and Xiaomi AX3000T acceptance

**Purpose:** Demonstrate that the complete product, including real routing and policy enforcement, DNS Manager operation and routing integration, and packaging, is safe and usable on the actual router.

Work:
- Build a clean Release Candidate from the accepted source revision and pinned SDK/toolchain.
- Run the full automated suite, static checks, security review, package checks, and end-to-end scenarios.
- Execute the complete target test plan on Xiaomi AX3000T: boot/reboot, service lifecycle, real VPN traffic, device modes, routing priorities, DNS Manager operation and routing integration, Bootstrap and DNS failure/recovery, UDP allowlist, server failure/fallback, Xray crash, daemon crash, rollback, backup/restore, logs/rotation, upgrade/removal, and sysupgrade.
- Measure RAM, CPU, flash, throughput, MTU, and recovery timing where required. Report actual values and limitations; do not extrapolate from a different device.
- Verify no IPv6 policy was introduced and no excluded U9 feature has reappeared.
- Review user-visible claims against observed behavior and close all release blockers.

**Exit gate:** Owner accepts the target-router evidence and Release Candidate. A successful host build or emulator test alone cannot satisfy this gate.

## 5. Explicitly excluded from this roadmap

Unless the owner makes a new decision, do not implement or plan as v1 work:

- IPv6 routing/Guard or changes to the router's IPv6 configuration.
- Blocklists, AdBlock, Malware/Phishing filtering, Quick Block, User BLOCK, or System Protected Lists.
- DNS filtering, AdBlock/AdGuard functionality, Malware/Phishing filtering, domain blocking, per-device DNS attribution and DNS-level statistics, FakeIP, and broad claims that arbitrary DoH over HTTPS/443 can be blocked (remain out of v1 unless separately approved; DNS Manager itself is approved for Phase 7).
- A custom server health/failover/failback manager, custom probe scheduler, server priority list, or automatic retry loop outside Xray's approved native behavior.
- A custom event bus, event journal, resource dashboard, traffic analytics, Telegram/push notifications, or custom log rotation.
- HTTP/REST listeners, WAN exposure, extra daemons, shell-command bridges, or UCI ownership of network/firewall configuration.
- Automatic MAC merging, subscription formats beyond VLESS/VMess/Trojan, or unapproved routing modes.

## 6. Cross-cutting acceptance requirements

Every implementation task must include the checks relevant to its scope:

- Unit tests for parsing, validation, deterministic generation, state transitions, and error paths.
- Integration tests against real Xray/OpenWrt interfaces where practical; mocks are supplemental, not substitutes.
- Negative tests: malformed input, missing dependencies, permission denial, partial writes, empty subscription response, stale state, process exit, lock contention, and interrupted operations.
- Security tests for secret redaction, path validation, permissions, authorization, loopback-only API exposure, and least privilege.
- Resource checks appropriate to the target router; avoid unbounded goroutines, retries, buffers, and persistent writes.
- Tests proving that failure never produces an unapproved DIRECT bypass or falsely reports ACTIVE.
- Documentation updates limited to the changed implementation and its verified status. Do not create documentation-only tasks unless the owner explicitly requests one.

## 7. Roadmap maintenance

This is a sequencing document, not a substitute for the normative requirements and architecture documents. When implementation changes the actual dependency order or exposes a material design constraint, update this roadmap in the same accepted task as the relevant code/documentation change. Record completed phases with evidence and commit references; do not mark a phase complete based only on task titles or agent summaries.

The roadmap does not authorize implementation, package installation, or router-side testing. Each task and each target-device test window still requires the owner's explicit approval.

**Status change, 2026-12-18 (Task 164 — Phase 4 audit reconciliation):** Reconciled the Phase 4 evidence baseline after Tasks 148–163. Updated `analysis/141` to reflect the Task 160 product `direct_on_failure=false` verification, Task 157 target evidence for C-06/C-07, and the remaining PARTIAL/BLOCKED statuses. `config.apply`/`config.discard` remain unsupported and are classified as a Phase 4/Phase 6 boundary question requiring an owner decision; no owner decision was invented. Remaining mandatory gaps include Observatory fault branches, actual fail-closed traffic through the exact product-generated `direct_on_failure=false` configuration (dynamic server loss/recovery is already verified in Task 157), production APK lifecycle, LuCI current-build browser validation, process lifecycle C-13/C-14, and W-03 measurements. `config.apply`/`config.discard` are an owner decision required — API contract / phase ownership mismatch; Stop/Start is not an approved substitute for D-06. Phase 4 readiness at that time was **BLOCKED**, not yet accepted and not yet merged into `main` (superseded by the owner acceptance and merge on 20.12.2026, Task 169) (`analysis/164-phase4-audit-reconciliation-report.md`).

**Status change, 2026-12-19 (Task 165 — Phase 4 final closure attempt):** owner Option 1 D-06 boundary is now recorded in the normative API/architecture/decision documents: full staged apply/trial/commit/rollback and the Transaction Manager belong to Phase 6; Phase 4 keeps `config.apply`/`config.discard` as `VM_ERR_UNSUPPORTED`; Stop/Start is not a substitute. Target-verified: Observatory fault branches (stale >312 s, API error alive, deadline exceeded alive, unreadable settings, recovery); current-build LuCI workflow; C-13 vpnmand crash → orphan Xray holding lock → procd respawn refusal (`DEGRADED`, no duplicate) → explicit recovery; C-14 scenario 153 respawn exhaustion/recovery; production APK clean reinstall, ordinary removal, startup-failure refusal/recovery, `sysupgrade -l/-b` retention and `0.2.0-r1` test-probe → `0.2.0-r3` upgrade mechanics. Open technical blockers: (1) exact product-generated `direct_on_failure=false` client traffic is not testable because Phase 4 config has `inbounds: []`, loopback API only and no interception policy/listener; (2) C-11 unsafe removal FAIL — OpenWrt 25.12.6 `apk-tools 3.0.5` ignores `pre-deinstall` exit 1 in the purge path (`src/database.c` lines 3222–3230), removes package files and returns 0; (3) C-14 3600 s stable reset NOT TESTED; (4) current-build UI during Observatory faults not browser-checked; (5) W-03 PARTIAL with remaining target criteria and no approved numeric threshold; (6) full sysupgrade restore/reboot and previous-product-release upgrade NOT TESTED. Phase 4 recommendation at that time: **BLOCKED** (superseded by the owner acceptance on 20.12.2026, Task 169). Router restored to baseline, `main` unchanged (`analysis/165-task165-completion-report.md`, `analysis/166-task165-independent-audit-report.md`).

**Status change, 2026-12-20 (Task 165-F1 — closure evidence and C-11 owner decision):** fail-closed exact product config, C-14 full 19,862 s reset, current-build LuCI fault states and W-03 remaining criteria are target-verified; upgrade/sysupgrade scope reconciled with Phase 8/9 ownership and no prohibited operations performed. C-11 remains **FAIL on target** because `apk-tools 3.0.5` ignores `pre-deinstall` exit in purge; Options A/B/C and recommendation Option C revised wording + Option B residual-risk acceptance require the owner's explicit decision. Router restored; `main` unchanged; Phase 4 readiness at that time was **BLOCKED** on acceptance criterion 11/12 (superseded by the owner acceptance on 20.12.2026, Task 169) (`analysis/167-task165-f1-completion-report.md`, `analysis/168-task165-f1-independent-audit-report.md`).

**Status change, 2026-12-20 (Task 167 — Task 165-F1 accepted; C-11 external platform decision):** Task 165-F1 accepted under commit `93c512e`; C-11 historical FAIL preserved and recorded as an accepted external `apk-tools` platform limitation for the current development stage (not an implementation defect, not PASS); test-install/test-uninstall required for lifecycle verification until release and target package-manager behavior reassessed before release without assuming a fix. T-08/T-14 remain PARTIAL; Phase 8/9 scope unchanged. Phase 4 readiness at that time was **BLOCKED** on remaining mandatory non-PASS rows C-01, C-02, C-07, C-08, C-10 and T-08/T-14 PARTIAL; no merge into `main` at that time (superseded by the owner acceptance and merge on 20.12.2026, Task 169) (`analysis/169-task167-completion-report.md`, `analysis/170-task167-consistency-audit-report.md`).

**Status change, 2026-12-20 (Task 168 — final Phase 4 target verification):** C-01, C-02, C-07, C-08 and C-10 are now PASS target-verified within their recorded scopes on production APK `vpnmanager-0.2.0-r3`; Task 152 blackhole wording corrected (disposable harness/test-only `fallbackTag`, not product config); router restored byte-for-byte. Remaining mandatory non-PASS rows are **T-08 and T-14 (PARTIAL)**; Phase 4 readiness at Task 168 was **BLOCKED — not READY FOR OWNER ACCEPTANCE** on those two rows only (historical statement, superseded by Task 169 acceptance below). No production code change, no Phase 4 acceptance at that time, no merge into `main` (`analysis/171-task168-completion-report.md`, `analysis/172-task168-independent-audit-report.md`).

**Status change, 2026-12-20 (Task 169 — Phase 4 acceptance and merge):** Owner accepted Phase 4 on 2026-12-20 with the accepted external `apk-tools 3.0.5` limitation (`analysis/14` §1.7); C-11 historical FAIL and T-08/T-14 PARTIAL are preserved and not relabelled; residual risk and pre-release exact-version/upstream-fix reassessment retained. Documentation reconciled and independently audited; `work` fast-forwarded into `main` (no merge commit, no rebase), `main` pushed to `origin/main`, `work` and protected untracked files preserved; Phase 5 not started or accepted (`analysis/173-task169-completion-report.md`, `analysis/174-task169-independent-audit-report.md`).

**Task 224 corrective continuation status (2026-12-29 — M-07-R2/R3 lifecycle delayed Start and canceled RetryStart publication corrected; ready for independent audit; Task 224 remains unresolved/unaccepted; Phase 6 not accepted; target validation NOT TESTED).** Independent audit of `cb4ba97` found M-07-R2: a delayed successful component Start could allow a displaced startup operation to initiate subsequent components; and M-07-R3: a canceled explicit RetryStart could still publish READY while StateStore publication was blocked. Corrective implementation adds lifecycle guards before and after each component Start so delayed completion records ownership without initiating later components, and makes RetryStart publication cancellation-aware and lifecycle-authoritative, repairing the StateStore to degraded recovery-required state when cancellation is observed before, during, immediately after, or concurrently with publication. The established canceled-context diagnostic startup contract remains unchanged. New deterministic tests cover delayed Start after Stop timeout and canceled publication during/immediately after Set; host/WSL2 tests and race checks pass. Task 224 remains unaccepted pending independent audit and explicit owner acceptance; report addendum in `analysis/233-phase6-task224-task223-audit-corrections.md` Section 21.

**Task 224 corrective continuation status (2026-12-29 — delayed failing Start timeout evidence corrected; production shutdown-snapshot overwrite fixed; Task 224 remains unresolved/unaccepted; Phase 6 not accepted; target validation NOT TESTED).** Independent audit of `b78ac92` found that `TestCoreLifecycleDelayedComponentStartErrorAfterStopTimeout` released the blocked component before receiving the first `Stop` timeout and made the first component itself fail, so it did not prove the claimed interleaving. The corrected deterministic test uses a successful first component, a second component blocked in Start with an injected error released only after the typed `VM_ERR_TIMEOUT` result is observed, and a third sentinel component; it asserts retained first-component ownership, no duplicate cleanup, no later Start, authoritative DEGRADED timeout state and exactly one cleanup by a later Stop. The corrected test exposed a production defect: a stale startup error publication after Stop timeout wrote the generic shutting-down snapshot over the authoritative timeout state. `internal/core/core.go` now records an authoritative shutdown-degraded snapshot and prevents `publishGuarded` from replacing it. Focused, full Core, race and Task 224 daemon composition tests pass on Windows and WSL2; fresh ARM64 cross-build and OpenWrt 25.12.6 SDK package build pass for implementation commit `4f1b356dab011ac02ceafc7c744cdc5be5d9d76e`. Task 224 remains unaccepted pending independent audit and explicit owner acceptance; Phase 6 is not accepted; target tests were not executed. Report addendum in `analysis/233-phase6-task224-task223-audit-corrections.md` Section 21.6.

**Task 224 acceptance status (owner, 2026-12-29):** Task 224 is accepted by the owner. Its acceptance does not accept Phase 6.

**Task 225 target findings status (2026-12-29 — report supplied; three Major findings open; Phase 6 NOT ACCEPTED; target evidence not independently re-verified).** The owner-supplied Task 225 target report records testing on Xiaomi AX3000T/OpenWrt 25.12.6 and three Major findings: I-1 `config.apply` while VPN active fails with `xray.lock: engine already running (lock_held)` and rollback fails with the same conflict; I-2 explicit `vpnmanager.config.recover` after component-start failure returns `core.start: ядро уже запущено`; I-3 immediate clean Stop→Start with `intent=enabled` intermittently hits the same lock conflict. The report also contains an unexplained `op-4` apply entry kept as an unresolved lead. Its procedure deviated from D-58/D-59/D-60 (Test Build assembled/installed as `vpnmanager-0.2.0-r3.apk`, package `postinst` enabling/starting the service, manual cleanup after `test-remove.sh`). History preserved in `analysis/234-task225-target-findings-record.md`.

**Task 226 status (2026-12-29 — implementation complete on `work`; verification recorded in report; Phase 6 NOT ACCEPTED; no router operation, no APK build, no target test).** Stages: (A) reconciled `AGENTS.md` (≤8000 characters) with four permanent owner requirements D-57–D-60 (version control, Test Build install/remove, APK/Test Build separation, Test Build autostart disabled by default) and updated `analysis/14` §21, `23`, `52` §16/17/18, `76` §14, `analysis/00-README.md`; (B) audited/corrected Test Build installer/remover/lifecycle tooling for ownership-aware `/etc/rc.d` handling, Policy Manager residual verification, firewall4 include reload verification and fail-closed recoverable partial removal, with lifecycle scenarios 15–17 plus existing coverage; (C) fixed I-1 (P4 reuses already-running managed candidate engine, rollback restores matching previous engine; no second start), I-2 (Core index-tracked partial startup resume; vpnComponent preserves retained fallback on retry; explicit `config.recover` works in same daemon lifetime), I-3 (Xray lock fd `FD_CLOEXEC` preserved so helper children cannot inherit singleton lock; Stop verifies kernel lock release; init script bounded wait after stop; no fixed sleep/retry/lock deletion). Regression tests: `internal/xray/task226_test.go`, `internal/core/task226_test.go`, `cmd/vpnmand/task226_test.go`, `internal/txn` tests. Verification commands/results: `analysis/235-phase6-task226-lifecycle-recovery-report.md`. Task 225 remains historical evidence; Phase 6 remains unaccepted.

**Task 227 status (2026-12-29 — fail-closed Test Build resource diagnostics implemented on `work`; verification recorded in report; Phase 6 NOT ACCEPTED; no router operation, no APK build, no target test).** The independent Task 226 audit confirmed a Major fail-open defect: `tools/lib/common.sh` treated failed `nft`/`ip` inspection commands as empty results and `fw4_admission_loaded()` UNKNOWN was handled as ABSENT by boolean callers. Task 227 replaces text residual detection with explicit tri-state helpers (`0` PRESENT, `1` ABSENT, `2` UNKNOWN) for the `inet vpnmanager` table, owned IPv4 policy rule, route table 1000 and fw4 INPUT admission rule, validates command status/output, and treats failed, malformed or missing-tool diagnostics as UNKNOWN. `tools/test-install.sh` refuses PRESENT/UNKNOWN before changes; `tools/test-remove.sh` refuses without false success, preserves manifest/recovery information and supports retry after diagnostics recover. `tools/test-lifecycle.sh` adds deterministic command-stub scenarios for present, absent, command failure, malformed output, missing command, reload success+inspection failure, reload failure, retry and clean idempotent removal, while preserving unowned rc.d refusal and foreign-resource safety. Docs: `analysis/14` §21 correction note, `analysis/52` §17/§18, `analysis/17` Task 227 traceability, `analysis/23` scenarios 386–391, `analysis/235` preserved Task 226 history with audit note, `analysis/00-README.md`; report `analysis/236-task227-fail-closed-diagnostics-report.md`. D-58 strengthened in implementation; D-59/D-60 unchanged; Go/package sources and official package hooks unchanged. Task 226 acceptance and Phase 6 remain separate owner decisions.

**Task 228 status (2026-12-29 — complete fail-closed Test Build diagnostics corrected on `work`; verification recorded in report; Task 227 not accepted; Phase 6 NOT ACCEPTED; no router operation, no APK build, no target test).** Independent Task 227 audit findings M-01/M-02/M-03 are corrected: `tools/test-remove.sh` now runs the full dynamic-resource, fw4 admission and owned-include diagnostics before crontab cleanup or clean-state reporting when the manifest and roots are absent (dry-run is read-only); `tools/test-install.sh` runs the same installer preflight in the already-installed/same-build branch before crontab repair or success reporting; `tools/lib/common.sh` validates complete `nft list tables`, `ip -4 rule show`, `ip -4 route show table all` and `nft list chain inet fw4 input` output, treating truncated, malformed, unbalanced or unsupported output as UNKNOWN (route inspection uses the complete `table all` dump because iproute2 6.18.0 reports a missing table 1000 as a failed dump). `tools/test-lifecycle.sh` sections 19–21 cover all fault states, manifest/crontab preservation, retry and foreign-resource safety; lifecycle result **PASS 1320 / FAIL 0 / BLOCKED 0**, supporting shell tests pass. Docs: `analysis/14` §21, `analysis/17`, `analysis/23` scenarios 392–399, `analysis/52` §18, `analysis/236` preserved Task 227 history with addendum, `analysis/00-README.md`, report `analysis/237-task228-complete-fail-closed-diagnostics-report.md`. D-58/D-59/D-60 unchanged; Go/package sources and official package hooks unchanged. Task 226/Task 227 acceptance and Phase 6 remain separate owner decisions.

**Task 229 status (2026-12-30 — complete fail-closed diagnostics and no-manifest process checks corrected on `work`; verification recorded in report; Task 228 not accepted; Phase 6 NOT ACCEPTED; no router operation, no APK build, no target test).** Independent Task 228 audit findings M-03.1/M-03.2/M-04 are corrected: `tools/lib/common.sh` now validates complete `nft -j list chain inet fw4 input` JSON and schema with exact rule-level comment matching for the owned admission rule; malformed inner/nested/duplicate/reordered/trailing/unknown output is UNKNOWN and marker text in unrelated strings/chain comments is not a match. `ip_rule_table_state` and `ip_route_table_state` use complete typed ordered grammars from iproute2 6.18.0, rejecting invalid typed values, ranges, combinations and field order even on foreign lines outside table 1000. No-manifest `--all` performs read-only process/PID/lock checks before any crontab change or clean-state report: live vpnmand or unknown-owner Xray, failed/missing/ambiguous pidof, missing/ambiguous/uninspectable `/proc`, missing flock, held/unknown/symlink/directory lock and malformed/symlink/directory/live/ambiguous PID refuse exit 5 without stopping, killing or adopting; clean confirmed runs remove only the exact owned cron line and preserve unrelated entries. `tools/test-lifecycle.sh` sections 22–24 cover fw4 strict JSON, typed ip and no-manifest process/lock/PID fault states; lifecycle results are recorded in `analysis/238-task229-complete-fail-closed-diagnostics-and-no-manifest-removal-report.md`. Docs: `analysis/14` §21, `analysis/17`, `analysis/23` scenarios 400–405, `analysis/52` §17/§18, `analysis/00-README.md`, report `analysis/238`. D-58/D-59/D-60 unchanged; Go/package sources and official package hooks unchanged. Task 228 acceptance and Phase 6 remain separate owner decisions.

**Task 230 status (2026-12-30 — simplified Test Build install/remove lifecycle on `work`; verification recorded in report; Task 229 not accepted; Phase 6 NOT ACCEPTED; no router operation, no APK build, no target test; router L1/L2/L3 validation remains PENDING).** `tools/lib/common.sh` removes the custom nft/ip text grammars and handwritten Awk JSON parser; policy inspection uses native `nft -j list tables`, `nft -j list chain inet fw4 input`, `ip -j -4 rule show` and `ip -j -4 route show table all`, filtered by the target-present OpenWrt `jsonfilter` utility with exact fields, accepting valid foreign entries and failing closed as UNKNOWN on command failure, malformed JSON, wrong shape, missing tool or parser failure. Process/PID/lock inspection is unified in one fail-closed helper with pre-stop Xray-only and full vpnmand+Xray modes. Ordinary removal still requires a valid manifest and preserves user data. `--all --confirm-delete-data` supports a missing or unusable manifest using only the six fixed managed roots and the 17-path payload allowlist with safe-parent, regular-file, root-owner and non-APK checks; unexpected object types are refused, symlinks are never followed, the exact owned cron line is removed, unrelated lines are preserved, native `fw4 reload` and exact admission verification apply, dry-run is immutable, confirmation is mandatory, and an unusable manifest is retained on partial failure. Historical Task 229 M-03.1/M-03.2 parser findings are eliminated by architectural replacement; M-04 process safety is retained. `tools/test-lifecycle.sh` replaces parser fixtures with focused JSON and missing-manifest scenarios; results and supporting suites are recorded in `analysis/239-task230-simplified-test-build-lifecycle-report.md`. Docs: `analysis/14` §21, `analysis/17`, `analysis/23` scenarios 406–412, `analysis/52` §18, `analysis/71`, `analysis/00-README.md`, report `analysis/239`. D-58/D-59/D-60 unchanged; Go/package sources and official package hooks unchanged. Router-side L1/L2/L3 validation remains pending and separate. Task 229 acceptance and Phase 6 remain separate owner decisions.

**Task 230-R1 status (2026-12-30 — cleanup safety and JSON classification corrected on `work`; verification recorded in report; Task 230 not accepted; Phase 6 NOT ACCEPTED; no router operation, no APK build, no target test; router L1/L2/L3 validation remains PENDING).** Audit findings M-230-01/M-230-02/M-230-03 are fixed without redesigning the Task 230 architecture: `tools/lib/common.sh` adds a small `/proc/self/mountinfo` guard used by `remove_tree` and managed-root scanning; preflight checks cover manifest/staging cleanup roots and nested managed roots, detect bind mounts as mountinfo entries, decode octal mount paths with POSIX `printf %b`, and fail closed when the mount table is unavailable or malformed. Native `jsonfilter` type-count validation checks only required nested structure and field types for nft table/chain/rule objects, IPv4 rule objects, IPv4 route objects and the exact fw4 rule comment; malformed nested objects, non-object entries, wrong required-field types, malformed/truncated JSON, parser failures and missing tools return UNKNOWN, while valid foreign entries with unrelated extra fields remain accepted. Missing/unusable-manifest `--all` removes the manifest directory only after payload/root cleanup, native firewall reload and exact admission verification, exact owned cron cleanup and final residual checks; injected cron cleanup failure keeps the manifest for retry. `tools/test-lifecycle.sh` adds focused mount fixtures, a real bind-mount check where user/mount namespaces are available, malformed nested JSON fixtures for all four resource types, and cron-failure manifest-order/retry coverage. Docs: `analysis/14` §21, `analysis/17`, `analysis/23` scenarios 413–419, `analysis/52` §18, `analysis/71`, `analysis/00-README.md`, report `analysis/240-task230-r1-cleanup-safety-and-json-classification-report.md`. D-58/D-59/D-60 and official APK lifecycle are unchanged; Go/package sources and package hooks are unchanged. Router-side L1/L2/L3 validation remains pending and separate. Task 230 acceptance and Phase 6 remain owner decisions.

**Task 231 status (2026-12-30 — Test Build lifecycle simplified on `work`; host verification recorded in report; Task 230-R1 and Phase 6 NOT ACCEPTED; no router operation, no APK build, no target test; router L1/L2/L3 validation remains PENDING).** `tools/lib/common.sh` removes the Task 230-R1 `/proc/self/mountinfo` parser and mount guard, the nested `jsonfilter -t` schema-validation pass and the PID-file/proc-directory state matrix. Policy inspection keeps one native `jsonfilter -e` equality query per owned resource with tri-state PRESENT/ABSENT/UNKNOWN; failed commands, malformed JSON, missing tools and parser failures stay UNKNOWN and fail closed, while valid foreign entries and extra fields remain accepted. Process safety keeps the live `vpnmand`/Xray `pidof` check and the `flock` lock check; test-only state hooks were removed and tests use command stubs. `tools/test-remove.sh` shares `DATA_ROOTS`, confirmation and admission-verification helpers, keeps the manifest-directory-last ordering and preserves all ownership, allowlist, symlink, APK, owner, cron and confirmation checks. `tools/test-lifecycle.sh` is reduced to a compact realistic lifecycle suite (install, autostart refusal, reinstall, ordinary removal, confirmed full removal, foreign/cron preservation, APK/symlink/owner refusals, policy tri-state and UNKNOWN refusals, missing/unusable-manifest cleanup, cron failure manifest retention/retry and process/lock refusal). `tools/test-install.sh` is unchanged. Docs: `analysis/71`, `ROADMAP.md`, report `analysis/241-task231-simplify-test-build-lifecycle-report.md`. D-58/D-59/D-60 and official APK lifecycle are unchanged; Go/package sources and package hooks are unchanged. Task 230-R1 acceptance and Phase 6 remain owner decisions.
**Task 234 status (2026-12-30 — explicit Test Build full-removal ownership on `work`; host verification recorded; Task 234 and Task 231 NOT OWNER-ACCEPTED; Phase 6 NOT ACCEPTED; no router operation, no APK build, no target test; router validation remains PENDING).** `tools/test-remove.sh` replaces recursive application-data/manifest/staging deletion with an explicit fixed storage-contract inventory, narrow direct-child last-good snapshot rule (`lg-<32 lowercase hex>.json` or `lg-<signed decimal ns>-<signed decimal s>.json`), parent-safety/root-owner/APK-ownership preflight, direct file removal, and empty-directory-only `rmdir`; unknown files, nested directories, symlinks and listed temporary patterns are preserved without traversal, known siblings are still removed, and incomplete cleanup exits 8 without a success message while keeping the manifest/recovery information for retry. The same semantics apply with valid, missing and unusable manifests; ordinary removal still preserves application data and logs. `tools/lib/common.sh` keeps native `jsonfilter` with minimal `-t` structural checks so valid empty collections are ABSENT, valid foreign records and extra fields are accepted, and malformed JSON, command failure, missing tools or unexpected structure are UNKNOWN; UNKNOWN blocks installer and remover before destructive changes or manifest changes. `remove_tree()` remains only for `tools/test-install.sh` staging cleanup; no mountinfo parser, mount framework, schema matrix or custom JSON parser is added. `tools/test-lifecycle.sh` covers the explicit inventory, snapshot rule, unknown preservation/retry, ordinary removal data preservation, ownership refusals, JSON tri-state and UNKNOWN refusals. Docs: `analysis/71`, `ROADMAP.md`, report `analysis/242-task234-complete-full-removal-ownership-report.md`. Go/package sources, `AGENTS.md`, D-58/D-59/D-60 and official APK lifecycle are unchanged.


**Task 237 status (2026-12-30 — dynamic last-good snapshot filename prefix on `work`; host verification recorded; Task 237 and Phase 6 NOT ACCEPTED; no router operation, no APK build, no target test; router deployment waits for the separately approved lifecycle-script work).** Newly published last-good snapshots use `last-good/ovpnmngr_lg-<snapshot-id>.json` through the existing `config.SnapshotFileName` and `internal/storage` atomic writes; snapshot ID, confirmed marker, journal references and snapshot content are unchanged. `config.ReadConfirmedSnapshot` tries the prefixed file first and falls back to legacy `last-good/lg-<snapshot-id>.json` only when the prefixed file is not found; other read errors, corruption, hash mismatch or validation failure return the error without fallback. Existing legacy files are never renamed, copied, rewritten or deleted. Fixed aggregate stores, `.tmp-*`, Xray runtime temporary configuration, Test Build `manifest.json` and lifecycle scripts are unchanged. No other persistent dynamically named application data file beyond last-good snapshots was found; the `backup/` migration backup and runtime mark are fixed, and Xray runtime/temp files, cron temporary files and validation temporary files are transient. Tests: `internal/config/task237_test.go`, `internal/txn/task237_test.go`; focused tests, `go vet ./...`, ARM64 `make cross OUTDIR=/tmp/t237-build` and `git diff --check` passed; `go test ./...` passed all packages except the three known environment-dependent `cmd/vpnmand` failures (`br-lan`/`br_netfilter`/root `nft` permission). Docs: `analysis/14` §21, report `analysis/243-task237-dynamic-last-good-filename-prefix-report.md`. `tools/test-remove.sh` still matches only legacy snapshot names until the separately agreed lifecycle-script work is authorized; router deployment is not allowed in this task.


**Task 238 status (2026-12-30 — offline inventory of previous VPN Manager installation evidence; report-only; no router operation or cleanup authorized).** Consolidated repository evidence from Task 213/214/225 and later lifecycle reports into 56 inventory rows across package/application, OpenWrt integration, network, user-data and preserved-system categories. Last detailed target report (`analysis/225` §9.6) records Test Build `20261228T051405Z-27b3507` installed with disabled intent, no Xray/policy/listener, preserved user data and the retained empty `/etc/vpnmanager/assignments.json`; the Task 214 §7 `20261227T031657Z-5c15cf6` observation is earlier and was superseded by replacement. Task 225 reports a non-standard APK install and manual cleanup but raw artifacts and final state are unavailable. The repository contains no raw router logs or backup archives; historical backups referenced by reports are outside the repository or were removed in Task 213. Confirmed ownership, shared/system boundaries, temporary artifacts, contradictions and the exact read-only inspection needed to establish current state are in `analysis/244-task238-offline-installation-evidence-inventory-report.md`. No cleanup is declared safe or authorized; no router, deletion, restoration or external state change occurred.


**Task 248 status (2026-12-30 — AX3000T Test Build installation and removal validation; hardware-tested Operations A–C; READY FOR OWNER REVIEW).** Re-verified the backup `/home/user/work/vpn-manager-backups/task246-20261230/router-baseline-shared-and-inventory.tar.gz` (SHA-256 `c888a8694ee8db9ca7339f5c198d56b98c23ffddb79602483d24bbf03a6d132c`), the Task 246 ARM64 artifact `build/task246` (`BUILD_ID=20261230T180640Z-b807b8d`, 17 files, hashes/modes and pinned Xray hash verified) and the clean read-only router baseline (Flow Offload disabled/absent; management access available). Under the explicit Operations A–C permission in Task 248: transferred the verified artifact to `/tmp/task248-run` (all hashes matched), ran `tools/test-install.sh` (exit 0; manifest `installed`, 17 root-owned payload files, no rc.d link, no process/listener, no active admission rule/table/policy, shared hashes unchanged), ran ordinary `tools/test-remove.sh` (exit 0; payload/manifest removed, crontab restored empty, shared hashes and `fw4.state` unchanged, no firewall reload, management intact), and ran `tools/test-install.sh` again (exit 0; final manifest `installed`, build `20261230T180640Z-b807b8d`, 17 payload hashes/modes/ownership verified, no service start/autostart/listener/interception/policy route, Flow Offload unchanged, SSH/ubus/HTTP available). No user data existed before or after removal, so preservation of non-empty data was not hardware-proven. Full removal and Task 247 firewall reload were excluded and **not hardware-tested**. Temporary transfer directory removed. No code, scripting or host-test changes. Report: `analysis/248-ax3000t-test-build-installation-removal-validation-report.md`; not independently audited, not owner-accepted; Phase 6 NOT ACCEPTED.

**Task 247 status (2026-12-30 — restore full-removal firewall admission cleanup; implemented, host-tested; no router operation).** Restores `analysis/71-lifecycle-scripts-spec.md` §7.6 step 9 for confirmed `tools/test-remove.sh --all --confirm-delete-data`: after the owned `90-vpnmanager-tproxy.nft` include is removed as payload, the script reloads the native firewall when the include or exact `vpnmanager:tproxy-input` admission rule is present (test root: `/etc/init.d/firewall reload`; target: `fw4 check` then `fw4 reload`), verifies the rule is absent, and keeps manifest/helper recovery with `partial-remove` and exit 8 on reload failure or post-reload PRESENT/UNKNOWN. Retry rechecks state and reloads only when needed; include and rule already absent skip reload. Installer and ordinary removal keep Task 246 no-reload behavior; ordinary removal still requires admission absent. No direct nft deletion, `/var/run/fw4.state` edit, UCI change or router action. Host suite: 336 PASS, 0 FAIL, 0 BLOCKED in WSL2 dash with isolated root/stubs (not router proof). No ARM64 rebuild was needed because payload source, layout and `tools/build-test.sh` are unchanged. Report: `analysis/247-restore-full-removal-firewall-cleanup-report.md`; not audited, not hardware-tested, not owner-accepted; Phase 6 NOT ACCEPTED.

**Task 246 status (2026-12-30 — Test Build lifecycle scripts rebuilt and router validation prepared; implemented, host-tested, built; router Stages B–E not executed).** `tools/lib/common.sh`, `tools/test-install.sh`, `tools/test-remove.sh` and `tools/test-lifecycle.sh` were rewritten from the approved lifecycle requirements and current source. Ownership uses the fixed payload allowlist, explicit storage/runtime/log/lock inventory, exact cron lines, read-only policy admission checks and both legacy `lg-*` and Task237 `ovpnmngr_lg-*` snapshot formats; no second ownership registry, APK operation, service start, autostart link, UCI/firewall/routing/DNS change or firewall reload/restart is performed, and `/var/run/fw4.state` is left untouched. Ordinary removal removes only the exact logrotate cron line and preserves data, both snapshot formats, logs/runtime/locks and the exact autoupdate line; full removal requires `--all --confirm-delete-data` and removes both snapshot formats and the exact autoupdate line. Host suite: 222 PASS, 0 FAIL, 0 BLOCKED in WSL2 dash with isolated root/stubs (not router proof). ARM64 Test Build layout built from HEAD `b807b8d7e5c926a61ee2dbcdfabbf920dc52a870` with pinned Xray SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`; output ignored, 17 files. Read-only Stage A baseline re-verified clean on AX3000T and application-scoped backup created at `/home/user/work/vpn-manager-backups/task246-20261230/router-baseline-shared-and-inventory.tar.gz` (mode 0600, 5204 bytes, SHA-256 `c888a8694ee8db9ca7339f5c198d56b98c23ffddb79602483d24bbf03a6d132c`), with shared snapshots and 57 application-path absence markers; `/var/run/fw4.state` recorded only as shared passive state. Stages B–E (install, ordinary removal, reinstall, full removal) were not executed because named per-operation owner permission is required; no firewall reload/reboot/traffic/activation occurred. L1/L2 historical evidence is not revalidated; L3 remains host only. Report/runbook: `analysis/246-lifecycle-scripts-rebuild-and-router-validation-report.md`. Phase 6 remains NOT ACCEPTED.


**Task 239 status (2026-12-30 — manual removal and clean-state verification on AX3000T; `CLEAN — READY FOR NEW SCRIPT TESTING`; report-only repository change; no reboot, shared service restart, traffic test or new installation).** The previously registered APK `vpnmanager 0.2.0-r3` and its 17 package-owned payload files were removed with the inspected native `apk del` hooks; `/etc/vpnmanager` (12 files, including the legacy last-good snapshot), VPN Manager logs, runtime directories and `/tmp/lock/procd_vpnmanager.lock` were deleted. The exact owned logrotate line was removed from `/etc/crontabs/root` (now empty), and the active `vpnmanager:tproxy-input` firewall4 admission rule was deleted by exact nftables handle without a firewall reload or shared service restart. Backup was streamed off-router outside Git to `/home/user/work/vpn-manager-backups/task239-20261230/etc-vpnmanager-and-logs.tar.gz` (mode 600, SHA-256 `53fd5135c542f54fdb09f3eb23ae4a7ab85c3bc2bef2053ce309a10918a05b60`, 12 data files and 3 logs verified). Post-cleanup checks passed for package/payload/data/runtime/init/procd/ubus/firewall/routing/cron/LuCI/persistent references; shared config hashes, Flow Offload and management access were preserved. `/var/run/fw4.state` is a shared transient cache with a stale removed-include reference and was not edited; no persistent VPN Manager reference or active owned resource remains. Details: `analysis/245-task239-manual-cleanup-and-clean-state-report.md`; new scripts were not tested and Phase 6 remains NOT ACCEPTED.

 **Task 249 status (2026-12-30 — AX3000T L1/L2/L3 revalidation and confirmed full removal attempt; NOT READY).** Verified installed Test Build `20261230T180640Z-b807b8d` (`0.2.0-lifecycle`, 17 payload files hashes/modes/ownership valid), Flow Offload disabled, owner-added subscription with 3 enabled servers in the registry, and 13 Device Manager records. L1 PASS: authorized `fw4 check`/`fw4 reload` rc 0 activated the owned `vpnmanager:tproxy-input` rule; `vpnmanager.policy.status` reported `mismatch=false`, `backend_mismatch=false`, `recovery_required=false`, empty details. L2 PASS: temporary DIRECT-`api.ipify.org`/PROXY-default profile; generated Xray config had exact `sniffing {enabled:true,destOverride:[http,tls,quic],routeOnly:true}`; with all 12 non-Samsung devices `always_direct` and Samsung SM-A500F the only traffic source, Samsung `api.ipify.org` matched router WAN with `[tproxy-in -> direct]`, and unmatched `ifconfig.me/ip` used the selected owner-added server with `[tproxy-in -> srv-[REDACTED]]` and non-WAN egress; original destinations preserved, TPROXY mark `0x20000000`. L3 PASS: empty `domainStrategy` rejected with `VM_ERR_VALIDATION: profiles.validate: unsupported domain_strategy: ""` with no mutation; `AsIs`, `IPIfNonMatch`, `IPOnDemand` accepted and emitted unchanged; no sniffing/DNS change. VPN disabled and `vpnmand` stopped via init; no process/listener; management intact. Confirmed full removal `sh tools/test-remove.sh --all --confirm-delete-data` **refused exit 4 before mutation** with `symlink in a parent directory of data path: /var/log/vpnmanager/vpnmanager.log` because target `/var -> tmp` is relative while `tools/lib/common.sh` allows only `/var:/tmp`; no manual cleanup performed, so Test Build/data/admission rule remain and post-removal clean state is **not achieved**. Temporary files removed; only report/ROADMAP changed; not independently audited, not owner-accepted; Phase 6 NOT ACCEPTED. Report: `analysis/249-ax3000t-l1-l2-l3-revalidation-and-full-removal-report.md`.

 **Task 250 status (2026-12-30 — OpenWrt relative `/var` symlink fix and AX3000T full removal; READY FOR OWNER REVIEW).** Baseline `work` `1c5f85d`, `main` `4ce3471` unchanged. Corrected `tools/lib/common.sh` `system_symlink_allowed()` to accept the exact standard relative `/var -> tmp` mapping alongside `/var -> /tmp` and `/var/run -> /tmp/run`; added focused isolated-root regression tests in `tools/test-lifecycle.sh`. Host suite `sh tools/test-lifecycle.sh`: `RESULT pass=379 fail=0 blocked=0` (43 new checks); `sh -n` and `git diff --check` clean; no payload rebuild. Corrected `common.sh` SHA-256 `2595573f...2d2a` and unchanged `test-remove.sh` SHA-256 `df425cd1...e18d` transferred to `/tmp/task250-run` with matching hashes. Read-only AX3000T preflight passed (OpenWrt 25.12.6, Test Build `20261230T180640Z-b807b8d` `0.2.0-lifecycle` installed, 17 payload files, VPN/Xray/vpnmand stopped, Flow Offload disabled, `/var -> tmp`, owned include/admission rule present, backup hash matched). Single authorized `sh tools/test-remove.sh --all --confirm-delete-data` exited 0 with `full cleanup complete; all owned resources were removed`; native firewall reload completed and the owned admission rule was verified absent. Read-only post-check: manifest and all 17 payload files absent; `/etc/vpnmanager`, logs (`vpnmanager.log`), `/tmp/vpnmanager`, `/var/run/vpn-manager` absent; no `vpnmand`/`xray`/listener/ubus object; include/admission rule/table absent; `fw4 check` rc 0; crontab 0 bytes mode 0600 with no owned lines; 0 rc.d links; shared config unchanged (`/var/run/fw4.state` regenerated by native reload, 0 `vpnmanager` references); management intact; `/tmp/task250-run` removed. No retry, manual cleanup, reboot, VPN activation or traffic test; not independently audited, not owner-accepted; Phase 6 NOT ACCEPTED. Report: `analysis/250-openwrt-relative-var-symlink-fix-and-ax3000t-full-removal-report.md`.
 **Task 251 status (2026-12-31 — Phase 6 Routing Engine and Shared GeoData Library; READY FOR OWNER REVIEW).** Baseline `work` `79f524e` (`main` `4ce3471` unchanged). Implemented normalized routing profiles/modes with ordered DIRECT/PROXY/BLOCK rules and strict Xray-flat-rule validation, native Xray routing generation with preserved `AsIs`/`IPIfNonMatch`/`IPOnDemand`, sniffing/`routeOnly`/native Balancer/Observatory/override and fail-closed `direct_on_failure:false`; shared GeoData library with embedded pinned XTLS/Xray-rules-dat release `20261230232635` / commit `0f8082e3b11bbe8ee65f26de86cbd2e0d510c983` assets, GPL/MIT/IPinfo attribution notices, local `.dat` import, URL registration, category/reference tracking and deletion guards using only native Xray geodata updater; HAPP import diagnostics/confirmation; synchronized visual/JSON editor; transactional profile apply through the existing Transaction Manager with confirmed-state active ID and candidate restoration on failure. Host-tested Go/Node suites pass except pre-existing environment failures documented in `analysis/251-phase6-task251-routing-engine-geodata-report.md`; ARM64 Test Build `20261231T013039Z-3a1aafd` (`0.2.0-task251`, 17-file payload) built via unchanged `tools/build-test.sh`. No router operation, installation, hardware test or independent audit; not owner-accepted; Phase 6 NOT ACCEPTED.

**Task 252 status (2026-12-31 — Phase 6 corrective routing semantics, HAPP GeoData status and apply rollback; partial correction, owner decision required; Phase 6 NOT ACCEPTED).** Baseline `work` `f90e3f2` (`main` `4ce3471` unchanged); code/test commit `be31d214`. Corrected exact-domain + domain-suffix AND by exact finite intersection reduction (preserving AND, ports, actions and first-match ordering); exact+GeoSite, suffix+GeoSite and IPv4/CIDR+GeoIP remain rejected because exact pinned Xray v26.11.9 flat rules cannot express them, and require owner decision (no approximation, rule splitting or custom engine). HAPP import now returns `geodata_ready`/`geodata_pending` with reason and next action, and LuCI warns instead of showing plain success when RoscomVPN `.dat` files are missing; URL metadata is not treated as installed, Apply remains blocked until local `.dat` import, and no downloader/updater mechanism was added. Missing RoscomVPN bootstrap remains an unresolved owner decision because native Xray cannot bootstrap absent files and pinned XTLS system assets are not substitutes. Corrected failed profile Apply candidate rollback to remove only the staged `active_profile_id` with revision re-read/retry, preserving concurrent unrelated candidate edits; deterministic concurrent-edit test and later-Apply check pass. Host `go build`, `go vet`, focused Go tests and all relevant LuCI checks pass except known environment-only/pre-existing baseline failures; no ARM64 Test Build was run because M-01/M-02 owner decisions remain unresolved; no router operation, hardware test or independent audit. Report: `analysis/252-phase6-task252-routing-semantics-geodata-rollback-report.md`.

**Task 253 status (2026-12-31 — Phase 6 exact matcher intersections, HAPP/JSON import and explicit GeoData Download; M-01 partially implemented, owner decision required; Phase 6 NOT ACCEPTED).** Baseline `work` `80288d9` (`main` unchanged). Implemented compile-time exact intersections with `CompileWith`/`GeoDataResolver`: exact-domain AND GeoSite for all real GeoSite entry types (`full`, `domain`, `regex`, `substr`); domain-suffix AND GeoSite exactly for categories containing only `full`/`domain`; IPv4/CIDR AND GeoIP; exact+suffix reduction preserved. Suffix+GeoSite for real categories containing `regex`/`substr` entries (47 regex and 2 substr categories in pinned `geosite.dat`, e.g. GOOGLE with 2 regex entries) remains unrepresentable in one unmodified Xray v26.11.9 flat rule and is rejected without approximation; reverse GeoIP categories are rejected (0 in real `geoip.dat`). Added one normalized HAPP URI/provider JSON import path with strict type/trailing rejection, preview before commit, explicit Phase 7 DNS deferral, unsupported-field visibility and mandatory confirmation for every supported URL source including canonical RoscomVPN. Added explicit user-triggered GeoData Download using Go `net/http` (target OpenWrt 25.12.6 default `uclient-fetch` wget lacks a bounded-size option) with URL/redirect validation, TLS verification, timeout, 5-redirect and 64 MiB limits, temporary download, shared validation/decompression, atomic publication preserving previous valid datasets on failure, download states/UI/API, and no automatic download, Apply, Xray restart or traffic change; native updater remains `@every 24h`, outbound `direct`, with the limitation that expanded intersection rules snapshot category contents until profile recompile/re-apply. Task 252 rollback behavior and `TestProfileApplyRollbackPreservesConcurrentCandidateEditAndLaterApply` preserved and passing. Test-only x86_64 host Xray v26.11.9 built from pinned source; real pinned assets accepted by `xray run -test`, missing category rejected, and host runtime verified AND matching, ports, first-match order, default action, and non-broadening for real categories (`CAVPORN`, `0X0`, `CHINAPOWER`, `PRIVATE`). Host `go build`, `go vet`, focused Go tests and four relevant LuCI Node checks pass; full Go suite has the 3 known environment-dependent `cmd/vpnmand` policy-preflight failures. ARM64 Test Build was not built because the unresolved M-01 suffix+GeoSite regex/substr blocker requires an owner decision before the implementation is ready; no router operation, hardware test, independent audit or owner acceptance was performed. Report: `analysis/253-phase6-task253-routing-geodata-import-download-report.md`.

**Task 254 status (2026-12-31 — Task 253 security and exactness corrections; READY FOR INDEPENDENT REVIEW; independent audit and hardware test NOT PERFORMED; owner acceptance NOT ACCEPTED; Phase 6 NOT ACCEPTED).** Baseline `work` `0ccca5d` (`main` `4ce3471` unchanged), implementation commit `69d1789`. GeoData Download now validates DNS immediately before every new connection, rejects any non-public/mixed answer set, dials only validated IP literals, preserves TLS hostname/certificate verification, validates redirects with the existing public-HTTPS URL rules and ignores environment proxies. M-01 suffix+GeoSite now accepts a rule suffix only when exactly covered by a category `domain` entry or a covering `substr` value, making unrelated regex/substr entries irrelevant for that suffix; GOOGLE covered suffix `google.com` and real GFWLIST-CN substr-covered `sub.pimg.tw` are accepted and host-runtime verified with real pinned assets, while uncovered suffixes with valid regex/substr entries remain rule-specifically rejected with rule/dataset/category/suffix/matcher diagnostics (concrete limitation retained, no approximation). Added real substr evidence, HAPP pending operational-error propagation tests, GeoData deletion backup ownership/rollback tests, and compile-time snapshot limitation text. Task 252 rollback behavior passes; `go build`, `go vet`, affected package tests, pinned host-Xray runtime tests and unchanged ARM64 `tools/build-test.sh` build `20261231T090047Z-69d1789` (`SOURCE_COMMIT=69d1789...`, 17-file layout, pinned Xray hash `1d2987a9...54ca`, `vpnmand` `ed6a58c5...f46e0`) pass; full Go suite passes except the 3 known unprivileged-WSL `cmd/vpnmand` policy-preflight failures. No router operation, installation, activation, reboot, configuration change, traffic test, independent audit or hardware test; `main`, `AGENTS.md` and `tools/build-test.sh` unchanged. Report: `analysis/254-task253-security-exactness-corrections-report.md`.

**Task 255 status (2026-12-31 — M-01 GeoSite per-entry suffix intersection and M-02 IPv6 download classification; READY FOR INDEPENDENT REVIEW; independent audit and hardware test NOT PERFORMED; owner acceptance NOT ACCEPTED; Phase 6 NOT ACCEPTED).** Baseline `work` `fed3aa5` (`main` `4ce3471` unchanged), implementation commit `562490f`. M-01 suffix+GeoSite evaluates each rule suffix and category entry: a suffix covered by a `domain`/covering `substr` entry is emitted unchanged; an end-anchored `regex` with a fixed literal tail proven disjoint by bounded Go `regexp/syntax` reasoning is ignored for that suffix; finite `full`/`domain` intersections stay exact; potentially intersecting or unknown `regex` entries and non-covering `substr` entries reject only the specific rule with rule/dataset/category/suffix/matcher/entry diagnostics; invalid regex is ignored; rule order, actions, ports, default action, `domainStrategy` and empty-intersection elimination are preserved; no custom matcher, regex engine or automata intersection was added. The mandatory unrelated-regex scenario (`domain:other.example.com` + `regex:^ads[0-9]+\.other\.invalid$`, rule suffix `example.com`) compiles exactly to suffix `other.example.com` and is host-Xray runtime verified (`other.example.com`/subdomain blocked; `example.com`, `sub.example.com`, lookalike, `ads1.other.invalid` and port mismatch direct); real pinned GOOGLE suffix `unrelated.test` is empty-eliminated while suffix `com` rejects with regex-entry evidence; GFWLIST-CN substr-covered `sub.pimg.tw` accepted and apex `pimg.tw` rejected with entry evidence. M-02 adds `2001:2::/48` to blocked downloader prefixes with classifier, dial-refusal, mixed IPv6 answer and public IPv6 control tests; existing SSRF controls are preserved. `gofmt`, focused tests, pinned host-Xray runtime tests, `go vet ./...`, `go build ./...`, affected package tests and rollback test pass; full suite passes except the 3 known unprivileged-WSL `cmd/vpnmand` policy-preflight failures. Unchanged ARM64 `tools/build-test.sh` build `20261231T094725Z-562490f` (`SOURCE_COMMIT=562490f...`, 17-file layout, pinned Xray hash `1d2987a9...54ca`, `vpnmand` `ef1cddfc...30d46`) passes. No router operation, installation, activation, reboot, configuration change, traffic test, independent audit or hardware test; `main`, `AGENTS.md` and `tools/build-test.sh` unchanged. Report: `analysis/255-geosite-intersection-and-downloader-ipv6-validation-report.md`.

**Task 256 status (2026-12-31 — GeoData filename ownership and Test Build lifecycle integration; READY FOR INDEPENDENT REVIEW; independent audit and hardware test NOT PERFORMED; owner acceptance NOT ACCEPTED; Phase 6 NOT ACCEPTED).** Baseline `work` `5bb706d` (`main` `4ce3471` unchanged), implementation commit `61a63b9`. All VPN Manager-owned GeoIP/GeoSite assets now use deterministic `ovpnmngr_<kind>_<stable-dataset-id>.dat` names, including RoscomVPN examples and embedded XTLS assets `ovpnmngr_geoip_system_geoip.dat` / `ovpnmngr_geosite_system_geosite.dat`; local imports, uploads and downloads publish under owned names. Legacy registered datasets and exact built-in paths migrate with no-overwrite moves, registry rollback/recovery, collision/symlink/ambiguity refusal and idempotence, preserving IDs, metadata, profile references and bytes; foreign `/usr/share/xray` files are untouched and no second inventory or custom updater was added. Xray compilation uses `ext:<file>:<category>` and prefixed `geodata.assets[].file` entries; pinned Xray v26.11.9 host runtime tests verify both prefixed GeoIP/GeoSite loading and native updater replacement/reload (observed 3-byte `12 01 00` header prefix). Test Build install preserves GeoData with dry-run indication and pre-mutation refusal of unsafe/ambiguous objects; ordinary removal preserves all GeoData; confirmed `--all --confirm-delete-data` removes the registry, owned prefixed/legacy files and registry-proven legacy files using native `jsonfilter`, preserving unknown/foreign objects and refusing matching prefixed symlinks/directories/APK/non-root objects before mutation. Host checks: `gofmt` clean, focused Go tests PASS, pinned host Xray tests PASS, `go vet ./...` and `go build ./...` PASS, `sh tools/test-lifecycle.sh` `RESULT pass=469 fail=0 blocked=0`. Unchanged ARM64 `tools/build-test.sh` build `20261231T110141Z-61a63b9` (`SOURCE_COMMIT=61a63b9...`, 17-file layout, pinned Xray hash `1d2987a9...54ca`, `vpnmand` `8fbe93f5...acfbf`) passes; artifact not installed. Strictly read-only AX3000T inspection found OpenWrt `25.12.6 r33311-981c978eff` with absent VPN Manager binaries/packages/processes/manifest/dirs/GeoData/Xray assets, no vpnmanager ubus objects or procd service instances, only `fw4` nft table, zero table-1000 IP rules/routes, and flow-offload UCI keys unset; state remains clean after Task 250. No router state-changing operation, installation, activation, reboot, traffic test, independent audit or hardware test; `main`, `AGENTS.md` and `tools/build-test.sh` unchanged. Report: `analysis/256-geodata-filename-ownership-and-lifecycle-report.md`.

**Task 256-R1 correction status (2026-12-31 — native `/usr/share/xray` GeoData storage and lifecycle correction; READY FOR INDEPENDENT REVIEW; independent audit and hardware test NOT PERFORMED; owner acceptance NOT ACCEPTED; Phase 6 NOT ACCEPTED).** Supersedes the Task 256 separate GeoData directory, embedded `.dat` seed/materialization, legacy migration and lifecycle design. Baseline `work` `db3ab79` (`main` `4ce3471` unchanged), implementation commit `266cda6`. All VPN Manager-owned GeoIP/GeoSite assets live directly in `/usr/share/xray` under `ovpnmngr_<kind>_<stable-dataset-id>.dat`; registry stays `/etc/vpnmanager/geodata.json`; no separate GeoData directory is created or used. Embedded `.dat.gz` assets, `go:embed` payloads, `SeedEmbedded` and automatic materialization are removed; missing initial assets remain unavailable/not-ready, and no legacy migration is invented because repository evidence shows no supported on-device legacy state. Xray `ext:`, `geodata.assets[].file` and native updater use the same directory/names; foreign `/usr/share/xray/geoip.dat` and `geosite.dat` are never adopted or deleted. Test Build installer/ordinary removal preserve `/etc/vpnmanager/geodata.json`, all `/usr/share/xray` contents and the shared directory; full `--all --confirm-delete-data` removes the registry and only demonstrably owned direct-child prefixed files using native utilities and ownership checks, preserves unknown/foreign files, never deletes `/usr/share/xray`, and refuses unsafe/ambiguous objects before mutation. Host checks: `gofmt` clean, focused Go tests PASS, pinned host Xray v26.11.9 runtime tests PASS, `go vet ./...` and `go build ./...` PASS, `sh tools/test-lifecycle.sh` `RESULT pass=479 fail=0 blocked=0`. Unchanged ARM64 `tools/build-test.sh` build `20261231T115218Z-266cda6` (`SOURCE_COMMIT=266cda6...`, 17-file layout, pinned Xray hash `1d2987a9...54ca`, `vpnmand` `fa5efd6f...73f23`) passes; artifact not installed. No router operations were performed; `main`, `AGENTS.md` and `tools/build-test.sh` unchanged. Report: `analysis/256-r1-geodata-native-resource-directory-correction-report.md`.
**Task 260 status (2027-01-01 — AX3000T Test Build replacement and limited routing verification; READY FOR OWNER REVIEW; real-server routing NOT TESTED due missing configured server/subscription; Phase 6 NOT ACCEPTED).** Baseline `work` `e999c4f` (`main` `4ce3471` unchanged). Replaced installed Test Build `20270101T040007Z-4116dbb` with ARM64 Test Build `20270101T122717Z-e999c4f` (source `e999c4f`, code identical to Task259 `2099e4f`; 17 files; manifest validates; autostart disabled; data preserved) using only dry-run/ordinary `tools/test-remove.sh` and `tools/test-install.sh`. Authorized `fw4 check`/`fw4 reload` loaded only the owned `vpnmanager:tproxy-input` admission rule; UCI firewall hash unchanged; Flow Offload UCI keys unset. API/storage showed 0 servers and 0 subscriptions (`servers.json`/`subscriptions.json`/`assignments.json` absent), so no profile could be activated and real-server Global Direct/Global Proxy/selective/rule-order/UDP/D-56 scenarios and subscription-URL investigation were NOT TESTED; no synthetic server was substituted. Samsung-only isolation/readback (13 other devices `always_direct`) and one controlled DIRECT request matched router WAN egress; baseline management access passed; all device modes and persistent data hashes restored; final state intent disabled, service stopped, no Xray/table/IP rule, owned admission rule only. No implementation changes, no reboot/conntrack flush/UCI/DNS changes. Report: `analysis/260-real-server-routing-and-subscription-investigation-report.md`.
