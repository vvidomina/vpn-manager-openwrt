# Task 204 — Safe Startup When ubus Is Disabled or Unavailable

Date: 2026-12-25. Branch: `work`. Starting HEAD: `ca85716642c2f9ba9c71dc050de66ef5978eb071`. Code commits: `91ef6669961aa46cb445c5c3298d26a22f8082be` and `6ea44de135773ea309e4ef6524c03cf369d349a9` (documentation commit follows). `main` remained `4ce3471c5468049f7b92ef388629e0520783b4af`; `origin/work` was updated only by fast-forward push. Preserved untracked `.wsl_tmp_config` and `task77-documentation-corrections.patch` were not modified or committed.

## 1. Goal and result

Goal: close Task 203 audit Major M-01. A daemon with persisted `intent=enabled` must not start Xray, Policy Manager or any interception operation when the management API/ubus transport is explicitly disabled or has not completed registration of all required ubus objects.

Result: `vpnmand` now enforces one startup gate before `Core.Start`:

- non-empty `-ubus-socket`: startup waits for complete registration of all 13 ubus objects (`srv.Ready()`); ubusd connection failure, object registration rejection, partial registration, registration timeout or cancellation exits 1 before `Core.Start`, waits for the transport goroutine/socket to stop, and leaves settings unchanged;
- empty `-ubus-socket` with effective intent enabled: exits 1 before `Core.Start`; this is not a successful registration;
- empty `-ubus-socket` with effective intent disabled or invalid-config diagnostic mode: retains the documented non-intercepting diagnostic startup (Xray does not start because intent is disabled; Policy Manager does not Apply because no owned Xray process is running);
- the API handler is installed only after complete registration, so partially registered objects cannot run API side effects before the gate;
- successful complete registration allows normal startup and ordered shutdown (policy removed before Xray stop by the existing component order; ubus objects removed by the transport).

Task 203 router-local management-plane protection and Task 202 DIRECT/fail-closed semantics are unchanged. Host, race, vet, formatting, diff and ARM64 cross-build checks pass. No router action was performed. Target validation is **NOT TESTED**.

## 2. Startup behavior before and after the fix

Traced path: settings load/bootstrap → effective intent evaluation → menu/config managers and engine/API construction → ubus transport creation → object registration → `Ready` → `Core.Start` → Xray component → Policy Manager component.

Before (Task 203 HEAD `ca85716`):

- non-empty ubus: API constructed and ubus `Ready` waited before `c.Start`, but failure paths returned without waiting for the transport goroutine to exit;
- empty `-ubus-socket`: logged "ubus transport disabled" and continued to `c.Start` even with persisted `intent=enabled`, so Xray/Policy Manager could activate without the management API;
- handler was installed before registration completed, so objects added before a partial failure were callable (core operation gate refused mutations, but API side effects were not structurally excluded).

After (`6ea44de`):

- effective intent comes from the startup snapshot: enabled only when configuration is valid and `cfg.Intent == intentEnabled`;
- non-empty ubus: waits on `srv.Ready()`, `ctx.Done()` or the bounded 5 s registration deadline; on failure/cancellation stops the transport and waits for its goroutine/socket before returning 1; `SetHandler(svc)` runs only after the `Ready` success and context check;
- empty ubus + enabled intent: logs `ubus transport is disabled by -ubus-socket but intent is enabled; components are not started`, returns 1 before `Core.Start`;
- empty ubus + disabled/invalid config: logs ubus disabled, runs the existing diagnostic startup; invalid configuration returns from `Core.Start` before any component starts;
- `Core.Start` remains the only component activation entry and is called only after the gate.

## 3. Files changed and reasons

- `cmd/vpnmand/main.go`: added `startupOptions` test seams (`readyTimeout`, ubus server factory, `startCore`, Xray/Policy component wrappers); added empty-socket enabled-intent refusal; refactored ubus readiness wait to stop and wait for the transport on refusal; added context recheck after `Ready`; moved `SetHandler` after complete registration; made `ubusShutdownTimeout` handling shared.
- `cmd/vpnmand/task204_test.go`: wire-level fake ubusd using the real `internal/ubus` transport and 13-object registry, activation probe, helpers, and deterministic tests for all required paths; shared startup helper used by existing enabled-intent snapshot tests.
- `cmd/vpnmand/main_test.go`: `TestRuntimeSnapshotDoesNotTouchSettings` and `TestRestartRecomputesState` use the complete-registration helper because empty ubus + enabled intent is now correctly refused.
- `internal/ubus/server_test.go`: mock ubusd failure injection (attempt/reject/silent hooks, connection-close tracking) without changing production transport.
- `internal/ubus/task204_test.go`: server-level tests for connection failure, object rejection, partial registration and request timeout not closing `Ready`; failed connections close.
- `AGENTS.md`: corrected the subsection to `### Subagent delegation` under `## 5`, immediately after the Task execution efficiency paragraph and before `Authorization and scope:`.
- `analysis/14`, `17`, `18`, `20`, `23`, `ROADMAP.md`: D-55 clarification, REQ-241 clarification, new REQ-244, registration/startup behavior, scenarios 299–306 and Task 204 status.
- `analysis/210-phase6-task204-safe-ubus-startup.md`: this report.

## 4. Requirement traceability

- **REQ-241** (safe startup ordering): implemented by the ubus gate and covered by `TestTask204EmptyUbusWithEnabledIntentPreventsStartup`, `TestTask204UbusServerCreationFailurePreventsStartup`, `TestTask204UbusdConnectionFailurePreventsStartup`, `TestTask204ObjectRegistrationRejectionPreventsStartup`, `TestTask204PartialRegistrationPreventsStartup`, `TestTask204RegistrationTimeoutPreventsStartup`, `TestTask204CancellationDuringRegistrationPreventsStartup`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown`, and `TestTask203UbusRegistrationFailurePreventsActivation`. Target boot validation remains NOT TESTED.
- **REQ-244** (explicitly disabled ubus with disabled intent): covered by `TestTask204EmptyUbusWithDisabledIntentPreservesDiagnosticStartup`, `TestTask204InvalidSettingsWithEmptyUbusStaysDiagnostic`, `TestFirstStartPublishesSettings` and `TestInvalidSettingsDiagnosticMode`.
- **REQ-239/REQ-240** (management-plane protection): unchanged packet-path/readback/rollback code; focused `TestTask203*` tests pass; Task 203 namespace packet-path results are reused because policy code/tests did not change.
- **REQ-242** (no fragile recovery helpers): no helper, watchdog or retry controller added.
- **D-55**: clarified in `analysis/14` with the empty-socket and registration-failure rules; no weakening of the decision.
- **D-16, D-22, D-23, D-25, D-26**: unchanged; Task 202 `direct_on_failure=true` DIRECT fallback, `false` fail-closed, policy-failure boundary, no automatic Xray restart and existing startup/shutdown ordering remain covered by passing tests.

## 5. Tests executed

WSL2 Ubuntu 24.04, repository `/home/user/work/vpn-manager-openwrt`, Go `1.27.4 linux/amd64`, exact code commit `6ea44de135773ea309e4ef6524c03cf369d349a9`.

Focused tests:

- `go test -count=1 -timeout 120s -run "^(TestTask202|TestTask203|TestNamespaceTask202|TestNamespaceTask203)" -v ./internal/policy` — PASS for `TestTask202UnexpectedExitDirectFallback`, `TestTask202UnexpectedExitFailClosed`, `TestTask202PolicyFailureBoundary`, `TestTask202RecoveryAndStaleCallback`, `TestTask203ManagementPlaneBypassInCaptureAndDirect`, `TestTask203MissingLocalBypassFailsApplyAndRollsBack`, `TestTask203UnsupportedFibFailsStageBeforeKernelChange`, `TestTask203RepeatedGenerationsDoNotAccumulateBypassRules`. `TestNamespaceTask202DirectFallbackAndRecovery` was SKIP as non-root; Task 203 root namespace evidence is reused (no policy code change).
- `go test -count=1 -timeout 120s -run "TestTask203|TestTask204" -v ./cmd/vpnmand` — PASS for `TestTask203UbusRegistrationFailurePreventsActivation`, all Task 204 tests (empty ubus enabled/disabled, server creation failure, invalid-settings diagnostic, connection failure, object rejection, partial registration, timeout, cancellation, complete registration with ordered shutdown for disabled and enabled intent).
- `go test -count=1 -timeout 120s -run "TestTask204" -v ./internal/ubus` — PASS for `TestTask204ConnectionFailureDoesNotCloseReady`, `TestTask204ObjectRegistrationRejectionPreventsReady`, `TestTask204PartialRegistrationPreventsReady`, `TestTask204RegistrationTimeoutDoesNotCloseReady`.

Full/static checks:

- `go test -count=1 -timeout 300s ./...` — PASS.
- `go test -race -count=1 -timeout 300s ./cmd/vpnmand ./internal/ubus ./internal/policy ./internal/xray` — PASS.
- `go vet ./...` — PASS.
- `gofmt -l cmd internal` — no output.
- `git diff --check` — PASS.
- `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /tmp/vpnmand-task204-arm64 ./cmd/vpnmand` — PASS; ELF 64-bit LSB executable, ARM aarch64, statically linked; SHA-256 `819e5ee019d44ee91c3df8410abffd0b56787a08b1c70beb53482f5619661295`; 19 077 054 bytes. Build verification only; not installed or run on AX3000T.

## 6. Evidence that no prohibited path reaches `Core.Start`

`Core.Start` is called only through the default `startCore` seam inside `runWithOptions` after the entire gate:

- empty `-ubus-socket` with enabled effective intent returns 1 in the `else if intentEnabled` branch;
- new ubus server error returns 1 before the goroutine starts;
- `ctx.Done()` or registration timeout calls `stopUbus()` and `waitTransportStop()` then returns 1;
- `Ready()` with a cancelled context is rechecked and returns 1;
- successful `Ready()` is the only path that reaches `startCore(c, ctx)`;
- `-version`, `-autoupdate`, flag errors and path errors return before the gate and before any component;
- no other call site of `c.Start`/`startup.startCore` exists in `cmd/vpnmand`.

Every rejected-path test uses an activation probe that counts `Core.Start`, Xray component `Start` and Policy component `Start`; all rejected paths assert `core=0, xray=0, policy=0`. Disabled diagnostic startup asserts Xray refuses via `intent=disabled: xray is not started` and Policy Manager does not Apply because no Xray process runs; runtime state is `DISABLED_BY_USER`. The handler is installed only after `Ready`, and a nil handler returns `VM_ERR_UNSUPPORTED` in the dispatcher without side effects.

## 7. Independent audit

A separate read-only subagent audit **was actually performed** using `researcher-web` over HTTPS raw files of the public repository commits `91ef666` and `6ea44de`. It had no shell/execution access and did not modify files, branch, router or system state. Its conclusions are leads; the main agent reproduced and verified the relevant code paths and test results.

Findings and disposition:

- **Critical:** none.
- **Major:** none confirmed. Potential M-0 (partially registered objects callable before `Ready` with handler installed early) was verified as not an activation bypass because `Core.SubmitOperation` refuses until Core is running and ready; fixed in `6ea44de` by installing `SetHandler(svc)` only after complete `Ready`. Follow-up independent review confirmed M-0 resolved and found no new Critical/Major defect, alternative activation path or regression.
- **Minor m-1:** production 5 s total registration deadline versus 5 s per-request timeout / 13 sequential objects could refuse a pathologically slow ubusd; fail-closed (exit 1) and procd may respawn later. Accepted as documented residual risk; no timing workaround added.
- **Minor m-2:** shutdown wait budget (5 s) equals the transport's internal removal (3 s) + handler grace (2 s) bound, so a refusal can log a cosmetic transport-did-not-stop warning. Process exits; no functional leak observed in tests (connections close). Accepted.
- **Minor m-3:** refusal paths do not rewrite `runtime.json`; it remains the computed view marker and no component starts. Accepted; no activation consequence.
- **Minor m-4:** shared test fixtures live in `task204_test.go` and are used by two existing enabled-intent snapshot tests; race suite passes. Accepted as test organization.
- **Minor m-5:** test coverage gaps for ubus server creation failure and invalid-settings empty-ubus diagnostic mode were fixed by new tests in `6ea44de`; slow-registration boundary and a daemon-level invoke during partial registration remain unexercised (compositionally covered by `Ready`-only-after-all-objects and nil-handler `VM_ERR_UNSUPPORTED` tests). Accepted limitation.
- **Informational:** single `Core.Start` entry confirmed; `Ready()` is one-shot after full registration and reconnect re-registers under the existing server contract; intent is resolved fail-closed; partial-object cleanup relies on ubusd connection ownership (standard libubus behavior); invalid-config diagnostic log does not distinguish unverified intent; production starts without `-ubus-socket` override. No action required.

Independent audit limitation: the subagent did only static review and did not execute builds/tests; the main agent ran and observed all listed commands. No Critical or Major defect remains unresolved.

## 8. Unverified scenarios and residual risks

- AX3000T target validation of the corrected build (real ubusd at boot, autostart with persisted `intent=enabled`, LuCI/SSH during startup, Task 202/203 target checks): **NOT TESTED**; Task 204 is offline-only and no installation, activation, reboot or target traffic occurred.
- Real hardware ubusd timing under cold boot (m-1) and real procd respawn behavior after refusal: NOT TESTED.
- Task 203 isolated namespace packet-path tests were not rerun in Task 204 because policy code/tests are unchanged; valid root runs from `analysis/209` are reused.
- Host tests use a wire-level fake ubusd, not the router's real ubusd; object-removal-on-disconnect behavior is assumed from standard ubus semantics.

## 9. Router status

No router commands, SSH access, installation, update, removal, service start/stop, TPROXY activation, firewall/routing/DNS/UCI change, networking restart, conntrack flush, reboot, power cycle or target traffic were performed in Task 204. AX3000T remains as recorded in Task 203: no installed VPN Manager build and no active VPN Manager policy.

## 10. Git and final recommendation

- Branch: `work`; starting HEAD `ca85716642c2f9ba9c71dc050de66ef5978eb071`.
- Code commits: `91ef6669961aa46cb445c5c3298d26a22f8082be`, `6ea44de135773ea309e4ef6524c03cf369d349a9`; documentation commit follows and is pushed only to `origin/work`.
- `main`: unchanged at `4ce3471c5468049f7b92ef388629e0520783b4af`.
- Working tree: only documentation changes before the documentation commit; preserved untracked files remain untracked.

**Recommendation: ACCEPTANCE READY** for this offline Task 204 implementation, tests, documentation and audit, with target validation explicitly NOT TESTED.
