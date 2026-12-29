# Task 222 — Task 221 audit correction and bounded D-06 P6 attempt

Date: 2026-12-29
Status: **TASK 221 M-01 CORRECTED; P6 BLOCKED (PROTOTYPE-ONLY; NOT IMPLEMENTED); FULL D-06 NOT IMPLEMENTED; PHASE 6 INCOMPLETE AND NOT ACCEPTED**

## 1. Task scope and status vocabulary

This report records two independent work packages:

- **Part A — Task 221 audit correction:** independently verify the Task 221 candidate lock/revision implementation, correct the known Major audit finding M-01 (the scheduled `-autoupdate` command did not preserve a custom `-config` path), add regression/integration tests, and preserve Task 220 behavior.
- **Part B — bounded D-06 P6 attempt:** perform one targeted source-analysis pass, evaluate at most three candidate mechanisms, build one practical prototype, and either implement P6 within the approved architecture or stop with a concrete blocker and an exact owner decision request.

Explicit status distinctions:

- Task 221 candidate serialization/revision work is **corrected and host/WSL2-verified** for the Part A scope.
- The P6 nonce/evidence mechanism is **prototype-only** (test-only loopback prototype); it is **not implemented in production**, not wired to the daemon/API/UI, and proves no real VPN egress or trusted browser identity.
- P6 remains **BLOCKED** at the owner-decision gate.
- Full D-06 P0–P8 is **NOT IMPLEMENTED**; `txn.NewStub()` remains.
- Phase 6 is **incomplete and not accepted**.
- Router/target behavior is **NOT TESTED**; builds are **build-only** evidence.

## 2. Starting Git state and protected files

Verified before editing:

- Branch `work`; `HEAD` = `origin/work` = `fe3dce49ff09f594c44cd545caacde8f4dfa25e4` (Task 221 documentation/report commit).
- `main` = `origin/main` = `4ce3471c5468049f7b92ef388629e0520783b4af`.
- Working tree clean except the two protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch`.
- No unexpected commits, divergence or unrelated changes; Task 213–221 history preserved.
- Protected files were never read, copied, staged, modified or deleted.

## 3. Part A — independent Task 221 audit result

### 3.1 Audit verdict

The Task 221 lock/revision implementation is sound within its scope, but **M-01 was confirmed**: the scheduled crontab command did not propagate the configured settings path. The correction is implemented and tested in Task 222.

No additional Critical or Major defect was found in the Task 221 candidate lock, editable revision, Intent boundary, or preserved Task 220 API/ACL/strict-parsing behavior.

### 3.2 M-01 root cause and full lifecycle

Exact lifecycle:

`vpnmand daemon startup` → `bootstrap.InitPersistent(Root = filepath.Dir(*cfgPath))` → `config.CandidateStore(store.Root())` → `subscriptions.New(...)` → `Manager.Start` → `syncCron` → `updateCrontab` → `cronLine` → `/etc/crontabs/root` → `crond` → `vpnmand -autoupdate` → `bootstrap.InitPersistent(Root = filepath.Dir(*cfgPath))` → `CandidateStore.Load/Update` → candidate lock.

Defect: `cronLine` emitted only `<binary> -autoupdate >/dev/null 2>&1 # vpnmanager-autoupdate`. `vpnmand` derived the persistent root from `-config` for the daemon, but the scheduled process started without `-config`, so it used the CLI default `/etc/vpnmanager/settings.json` root. It therefore selected a different persistent root and a different candidate lock inode when the daemon ran with a custom `-config`. The existence of `flock` did not prevent the root mismatch.

### 3.3 Correction

- `internal/subscriptions/manager.go`: `Options` now carries `ConfigPath` (the daemon's exact `-config` path), `LockDir` and `LogDir`. When `ConfigPath` is empty for direct library/test callers, the settings file is derived from the store root, never from the package default. Relative paths and line breaks in these values are refused explicitly. The manager stores these values for cron generation.
- `cmd/vpnmand/main.go`: passes `ConfigPath: *cfgPath`, `LockDir: env.lockDir`, `LogDir: env.logDir` to the subscription manager, so the one-shot process receives the same persistent root, subscription lock directory and log directory.
- `internal/subscriptions/cron.go`: `cronCommand` builds `-autoupdate -config <exact path> -lock-dir <dir> -log-dir <dir>` (the latter two when set). Every argument, including the binary path, is POSIX-shell single-quoted. Line breaks are rejected (crontab lines cannot carry them safely). `cronLine` keeps the existing five-field schedule, output redirection and trailing marker.

Crontab/shell semantics accounted for from exact OpenWrt 25.12.6 source:

- OpenWrt 25.12.6 ships BusyBox 1.37.0; BusyBox `crond.c` calls `config_read(..., "# \t", PARSE_NORMAL | PARSE_KEEP_COPY)` and executes the command through `<shell> -c`.
- In BusyBox 1.37.0 `libbb/parse_config.c`/`crond.c`, `#` starts a comment/terminates the command anywhere, a trailing `\` continues the next line, and `%` has no special meaning. Standard cron (`cronie`/OpenBSD cron) instead expands unescaped `%` to a newline/standard input.
- Therefore a path byte `%` or `#` is never written raw in the crontab line: it is closed out of the single-quoted run and emitted as `"$(printf '\ooo')"` (octal byte). Thus the generated line works under BusyBox crond and standard crontabs, and a path containing `#` is not truncated. Spaces, quotes, backslashes, `$`, `;`, `&`, parentheses etc. are protected by POSIX single quotes, with embedded `'` emitted as `'\''`.
- The crontab line always ends with ` >/dev/null 2>&1 # vpnmanager-autoupdate`, so a trailing backslash in an argument cannot become a physical line continuation; the marker comment is still the only comment.

### 3.4 Candidate writer/process ownership map (verified)

| Writer/process | Candidate operation | Lock protocol |
|---|---|---|
| Daemon startup / one-shot `-autoupdate` startup | `bootstrap.InitPersistent` → `ensureCandidate` | `config.WithCandidateLock(store.Root())` → per-root mutex + `flock` on `<root>/settings.candidate.lock` |
| `config.get`, strategy/selection reads, `GetAutoUpdate` | `CandidateStore.Load` | same per-root lock |
| `config.set` | `CandidateStore.Save(expected_revision)` | same lock, complete read-check-validate-write |
| `config.discard` | `CandidateStore.Restore(confirmed, expected_revision)` | same lock |
| `SetStrategy`, `SetOverride` | `CandidateStore.Update` | same lock |
| Subscription update/remove manual-selection reconciliation and `SetAutoUpdate` | `CandidateStore.Update` | same lock; subscription download/network work remains outside the candidate lock |
| `config.apply` | candidate revision read only, then refusal | no candidate write; stale revision `VM_ERR_CONFLICT`, current revision `P6_BROWSER_CANARY_REQUIRED` |

The scheduled one-shot now resolves the same `filepath.Dir(-config)` persistent root as the daemon, so both open the same `<root>/settings.candidate.lock` inode and the same subscription lock (`<lock-dir>/subscriptions.lock`). The lock file is opened `O_RDWR|O_CREATE|O_NOFOLLOW|O_CLOEXEC`, validated as regular, mode `0600`; it is never replaced or deleted; the kernel releases it on process exit/kill; no stale cleanup exists. Lock failures are explicit; no writer silently skips its mutation.

### 3.5 Revision and Intent boundary verification

- `config.EditableProjection` fixes `Intent` to disabled; `config.EditableRevision` hashes the canonical editable projection; `config.Revision` keeps full-document including-Intent semantics.
- `engine.ConfigRevision` uses `config.EditableRevision`; candidate revision, confirmed-baseline revision and candidate-versus-confirmed comparison use it.
- `CandidateStore.loadLocked` forces effective `candidate.Intent = confirmed.Intent`; `Save`, `Update` and `Restore` force the current confirmed runtime intent before validation/write. Stale candidate `Intent` is never authoritative.
- `Enable`/`Disable` write runtime intent in `settings.json` only; they do not change the candidate revision, do not invalidate a valid confirmed marker, and do not change `unchanged`/`modified` state. Candidate schema stays v1.
- Task 220 behavior preserved: `config_state == candidate_state`; candidate-only editing; Apply revision check then `P6_BROWSER_CANARY_REQUIRED`; stale Apply conflict; discard without baseline `VM_ERR_CONFLICT`; strict candidate/confirmed-marker parsing; unchanged ACL; no Xray/policy/firewall/routing/DNS/intent side effects from candidate edits or discard.

## 4. Part A tests, commands, environments and results

### 4.1 New/affected tests

- `internal/subscriptions/cron_test.go`: configured path and `-lock-dir`/`-log-dir` propagation; schedule preserved; no raw `%`/`#` in command; line-break rejection; relative config path rejection.
- `internal/subscriptions/cron_unix_test.go` (`//go:build unix`): byte-exact execution of the generated command through `/bin/sh` with spaces, single/double quotes, backslashes, shell metacharacters, `%` and `#`; full line with redirection/marker runs through `sh`.
- `cmd/vpnmand/scheduled_integration_test.go`: deterministic real subprocess test — daemon-side subscription manager writes the crontab line for a custom root containing spaces, `%`, `#` and `'`; `/bin/sh` executes the line; the test binary runs the real `-autoupdate` CLI path via an init-time helper; the scheduled process updates the subscription set and reconciles the pinned candidate under the same custom-root candidate lock inode; an unavailable configured root exits non-zero with an explicit storage error and does not fall back to the default root.

### 4.2 Windows host (Git Bash, Freebuff Desktop; Go 1.27.4 windows/amd64)

Working tree after Part A and prototype commits:

| Command | Exit | Result |
|---|---|---|
| `gofmt -l internal/subscriptions cmd/vpnmand` | 0 | No output after formatting. |
| `go vet ./...` | 0 | PASS. |
| `go test ./internal/... ./cmd/vpmtestctl -count=1` | 0 | PASS (all internal packages). |
| `go test ./cmd/vpnmand -run 'TestPolicyRuntimeCandidateWritesNeverTouchPolicy\|TestConfig\|TestScheduledAutoupdate' -count=1` | 0 | PASS, including the new scheduled integration tests. |
| `go test ./internal/subscriptions -run 'TestCronLine\|TestShellCronQuote\|TestNewRejects\|TestAutoUpdate' -count=1` | 0 | PASS. |
| `go test ./internal/txn -count=1` | 0 | PASS, including the P6 prototype tests. |
| `git diff --check` | 0 | PASS. |

Host `-race` is unavailable in this environment (CGO disabled); race checks were run in WSL2. Full Windows `cmd/vpnmand` is not used as a pass because of the known Windows platform `flock` limitation from Task 220.

### 4.3 WSL2 Ubuntu 24.04 — exact commit `dc73ccfa184627b10211bf8b1658b8bd95d44236`

Verification clone `/home/user/t221-verify` fetched `origin/work` and detached at exact commit `dc73ccfa184627b10211bf8b1658b8bd95d44236`; clean tree.

| Command | Exit | Result |
|---|---|---|
| `go vet ./...` | 0 | PASS. |
| `go test -count=1 ./internal/... ./cmd/vpmtestctl` | 0 | PASS. |
| `go test -count=1 ./cmd/vpnmand -run "TestScheduledAutoupdate|TestPolicyRuntimeCandidateWritesNeverTouchPolicy|TestPathFlagsOverrideDefaults|TestProcessOptionsConfigFollowsSettingsRoot"` | 0 | PASS. |
| `go test -race -count=1 ./internal/config ./internal/bootstrap ./internal/engine ./internal/subscriptions ./internal/api ./internal/txn` | 0 | PASS. |
| `go test -race -count=3 ./internal/config -run "TestCandidateStoreCrossProcess|TestCandidateLockReleased"` | 0 | PASS (3 race repetitions). |
| `go test -race -count=1 ./internal/txn -run TestP6Prototype` | 0 | PASS. |
| `go test -count=1 ./cmd/vpnmand` | 1 | FAIL with the same three known environment-dependent baseline tests as Tasks 219–221: `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown` (environment capability probe: `br-lan`/`br_netfilter`/`nft` permission in WSL). Remaining tests pass. Log: `/home/user/t222-cmd.log`. |

### 4.4 Builds (build-only evidence; exact commit `dc73ccfa184627b10211bf8b1658b8bd95d44236`)

- **ARM64 cross-build** (WSL2):
  `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o /tmp/t222-vpnmand-arm64 ./cmd/vpnmand`
  PASS. ELF64 AArch64 executable, statically linked, stripped, `readelf -d` showed no `NEEDED` entries. Size 13,238,432 bytes; SHA-256 `f4edeb522acc645537eb1cf10dc2915e3f6559029078a8d42398c6b2c97fd676`.
- **Test Build payload** (`tools/build-test.sh`, pinned Xray v26.11.9 arm64 SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`):
  PASS. Payload `vpnmand` 13,238,432 bytes; SHA-256 `e98b74e91b507f93ad9644c05f0a1431f35f2b1a8727e43dbc977a6d92d30400`.
- **OpenWrt 25.12.6 SDK package build** (`make package/vpnmanager/clean package/vpnmanager/compile -j1 V=s`, current `packaging/vpnmanager/Makefile` and payload root staged temporarily; previous SDK package restored from `/home/user/t222-sdk-backup`): PASS.
  Artifact `bin/packages/aarch64_cortex-a53/base/vpnmanager-0.2.0-r3.apk`: 15,936,655 bytes; SHA-256 `81020622c0ec5c85366f82ee44bed7f3b687b33d25324ac5313c1ce9c89e62d5`.
  `apk adbdump` metadata: `name: vpnmanager`, `version: 0.2.0-r3`, `arch: aarch64_cortex-a53`, `depends: libc, logrotate, !xray-core`, `provides: vpnmanager-any`. No new runtime dependency or daemon.
- **CI:** GitHub Actions `VPN Manager CI` run `52466629146`, run number 53, head `dc73ccfa184627b10211bf8b1658b8bd95d44236`, conclusion **success**; URL `https://github.com/vvidomina/vpn-manager-openwrt/actions/runs/52466629146`. CI is supporting evidence only, not target evidence.

## 5. Part B — bounded P6 source/dependency map and result

### 5.1 Exact request and evidence flow

Current browser/backend path:

`LuCI browser JavaScript (rpc.declare) → HTTP POST /ubus → uhttpd ubus plugin (uh_ubus_send_request) → ubus invoke vpnmand object → internal/ubus.Dispatcher.Handle → session access check (rpcd session.access) → requestctx.WithSessionSID → api.Service.Invoke → handler`.

Exact findings:

- OpenWrt uhttpd `ubus.c` (`uh_ubus_send_request`) iterates client arguments, rejects a client-supplied `ubus_rpc_session`, copies the remaining client arguments, adds `ubus_rpc_session = sid` and calls `ubus_invoke_async`. It does **not** add the HTTP peer IP, MAC or any client address.
- rpcd `session.c` uses the SID only for session ACL checks (`rpc_session_pre_invoke` reads `ubus_rpc_session`; `rpc_session_access` checks the session ACL). It does not convert a browser network address into a trusted request attribute.
- `internal/ubus/dispatch.go` extracts only `ubus_rpc_session`, validates SID format, calls the authorizer, and passes only the SID via `internal/requestctx`. `Invoke.Peer` is the ubus client identifier of the forwarding connection (uhttpd/rpcd), not a LAN browser IP or MAC.
- The project has only static LuCI views (browser JavaScript); there is no LuCI/rpcd server-side controller that observes and authenticates the HTTP client address to `vpnmand`.
- Device Manager can map a trusted LAN IP to a MAC through the neighbour table, but no trusted browser IP reaches `vpnmand`; client-supplied IP/MAC/`canary_mac` is untrusted. No policy-eligibility check for the browser's device can be made without that identity.
- Expected egress authority: server profiles/subscriptions contain connection parameters only (protocol, endpoint host/port, transport/security/credentials). The endpoint `Host` is not an expected public egress. Xray Observatory (`internal/xray/observatory.go`, only `ObservatoryService`) reports outbound availability/delay, not egress or a particular browser flow. An ordinary external IP-echo response reports only one observed IP; it has no trial nonce binding, no route attribution and no authoritative expected value. Xray access logs do not bind a browser request/trial to an outbound and do not establish expected egress. The configured VPN server has no nonce-reflection, signing or trial-correlation capability and must not be modified.
- Policy generation, operation ID and candidate revision exist as local state only; no P6 canary operation/API/UI, policy-generation publish/consume contract or trial-ready phase exists because `txn.NewStub()` remains.

### 5.2 Candidate mechanisms evaluated (3) and rejection

| Mechanism | Assessment | Result |
|---|---|---|
| A. Existing SID-only LuCI/uhttpd/rpcd/ubus path, with browser-reported or `canary_mac` identity and ordinary IP echo | No trusted browser-to-device provenance reaches the daemon; IP echo is not trial/path-bound and has no authoritative expected egress; client PASS/MAC is not proof | **Rejected** |
| B. Explicit per-server/profile expected-egress metadata (operator/import assertion) plus an ordinary external IP-echo endpoint | Metadata is an assertion, not a cryptographic attestation; observed IP is not bound to the trial or to Xray traversal; trusted browser identity still missing; ordinary endpoint still not trial-correlated | **Rejected under current S2/approved architecture** |
| C. Dedicated external nonce-attesting verification endpoint or a VPN-server-side attestation capability | Could reflect a trial nonce and observed egress, but requires a new external verification service/dependency or VPN-server modification, which is currently unapproved; trusted browser identity is still unresolved and the endpoint's trust contract is undefined | **Rejected without new owner decision** |

No mechanism satisfies the approved P6 contract using only existing approved components. No production endpoint, service, daemon, inbound, virtual interface, callback listener or server change was introduced.

### 5.3 Practical prototype (test-only, one iteration)

`internal/txn/p6_prototype_test.go` is a test-only prototype, not production code:

- `p6TrialManager` generates a 32-byte random hex nonce (`crypto/rand`) bound to operation ID, candidate revision, policy generation and a short TTL; it validates one endpoint reply against the backend-owned trial under a mutex; it rejects unknown trial, replay/duplicate, expiry, wrong operation/revision/generation, invalid/missing endpoint evidence, client-invented `pass`/`canary_mac`, direct-path observed-egress mismatch, and any failure/timeout.
- A loopback `httptest.NewServer` mock endpoint simulates an authoritative endpoint and expected egress; a loopback HTTP client simulates the browser request with `Cache-Control: no-cache`.
- Tests cover: valid nonce lifecycle; wrong operation; wrong revision; wrong generation; expired nonce; replay; concurrent duplicate evidence (exactly one PASS); invalid endpoint evidence; client PASS/MAC ignored; direct-path mismatch; endpoint failure; missing evidence; timeout/cancellation; every failure never produces PASS.

Reproducible command (host or WSL2): `go test -count=1 ./internal/txn -run TestP6Prototype -v`; race: `go test -race -count=1 ./internal/txn -run TestP6Prototype` (WSL2 PASS).

**Prototype limitations:** the loopback endpoint and expected egress are simulated fixtures; the prototype does not prove a real VPN path, Xray traversal, TPROXY policy eligibility, a trusted LAN browser identity, a real policy generation, or authoritative expected egress. It is not wired into the daemon, API, ACL, LuCI or transaction lifecycle and cannot authorize Commit. No mocked egress is claimed as actual VPN egress.

### 5.4 Transaction integration honesty

`cmd/vpnmand/main.go` still registers `txn.NewStub()`; `internal/txn` has no Apply/staging/trial/Commit/rollback/recovery implementation. The prototype is intentionally isolated and does not establish a P0–P5 transaction pipeline or a production P6. Even if the two P6 owner decisions were supplied, integrating P6 into operational Apply still requires the real D-06 P0–P8 Transaction Manager work, which this task explicitly excludes. Therefore no operational Apply/P6 completion is claimed.

### 5.5 Exact P6 status and blocker

- **Implemented (production):** none for P6.
- **Prototype-only:** test-only nonce lifecycle and evidence-validation prototype in `internal/txn/p6_prototype_test.go`.
- **Blocked:** trusted browser-to-device identity and authoritative expected-egress/trial-correlation evidence; full D-06 transaction lifecycle absent.
- **`config.apply`:** remains refused with `P6_BROWSER_CANARY_REQUIRED` after current-revision check; no direct ubus/CLI bypass.

### 5.6 Minimum owner decision required

Two decisions are required before production P6 implementation:

1. **Trusted browser-to-device identity.** Approve a router-observed identity mechanism that binds the authenticated LuCI browser request to a registered LAN device and effective policy class (for example an approved LuCI server-side controller path using the uhttpd-observed peer address plus an authenticated daemon method/ACL with neighbour-table IP→MAC mapping, freshness and anti-spoofing rules). The decision must name the component owner, authentication, ACL method, freshness and anti-spoofing rules. Client-supplied IP/MAC/`canary_mac` must stay untrusted.
2. **Authoritative expected-egress/trial-correlation contract.** Choose one:
   - explicit per-server/profile expected-egress metadata (operator-entered or imported) with a stated trust model (configuration assertion, not cryptographic attestation), or
   - an approved nonce-attesting verification endpoint contract with exact allowed destinations, TLS/CORS, response schema, nonce binding and trust model, together with the value compared as expected egress, or
   - an explicit revision of the S-2/D-06 P6 proof definition.

Trade-offs for the alternatives:

- Expected-egress metadata + IP echo is the cheapest and uses existing components, but is not cryptographic attestation and still needs the trusted browser identity contract; the observed IP remains only a comparison value unless trial/path correlation is defined.
- A nonce-reflecting endpoint gives stronger trial/evidence binding, but requires owner approval for a new external verification service/destination, TLS/CORS/trust rules and privacy/availability considerations, and still needs trusted browser identity.
- Revising S-2/P6 would reduce implementation scope, but would weaken/changes an approved security proof contract and must be an explicit owner decision, not an agent choice.

Without these decisions, P6 must remain BLOCKED and no production canary or weakened proof may be added.

## 6. Project and Git state

### 6.1 Source commits in this task

- `fb59164` — Part A: propagate the configured settings root to the scheduled auto-update process (source + regression/integration tests).
- `dc73ccf` — Part B prototype: test-only P6 trial nonce prototype against a loopback mock endpoint.
- This report and the normative documentation/Roadmap updates are committed as the final documentation follow-up commit on `work`; its exact SHA and the verified `origin/work` SHA are recorded in the final owner response after the normal fast-forward push.

### 6.2 Changed files (implementation/prototype)

- `cmd/vpnmand/main.go`
- `internal/subscriptions/manager.go`
- `internal/subscriptions/cron.go`
- `internal/subscriptions/cron_test.go` (new)
- `internal/subscriptions/cron_unix_test.go` (new)
- `cmd/vpnmand/scheduled_integration_test.go` (new)
- `internal/txn/p6_prototype_test.go` (new)

Documentation/report follow-up commit:

- `analysis/10-stage2-architecture.md`
- `analysis/11-stage2-component-contracts.md`
- `analysis/12-stage2-ubus-api.md`
- `analysis/13-stage2-data-models.md`
- `analysis/14-stage2-decisions.md` (§19)
- `analysis/17-requirements-matrix.md` (REQ-256 and P6 status traceability)
- `analysis/23-test-plan.md` (scenarios 361–364)
- `analysis/52-runtime-integration-plan.md`
- `ROADMAP.md` (Task 222 status)
- `analysis/231-phase6-task222-task221-corrections-and-p6.md` (this report)

Historical Task 220/221 reports were not rewritten.

### 6.3 Branch and remote

- Implementation/prototype commits were pushed with a normal fast-forward push to `origin/work` (`fe3dce4..dc73ccf`); no reset, rebase, amend, force-push or history rewrite.
- `main` and `origin/main` remain `4ce3471c5468049f7b92ef388629e0520783b4af`; no merge to `main`.
- The documentation/report follow-up commit is pushed normally to `origin/work`; final local/remote SHA equality is verified in the owner response.
- Working tree remains clean except the two protected untracked files.

### 6.4 Security scan and restrictions

- Changed files and the staged diff were scanned for secrets, credentials and VPS IPv4/IPv6 literals; no VPS address was added and no concrete VPS value is reproduced in this report. Test fixtures use reserved/example hostnames only.
- `git diff --check` PASS.
- Protected files were untouched.
- No new daemon, service, timer, inbound, virtual interface, callback listener, external verification service, runtime dependency or VPN-server change was added.
- No management-plane, Xray lifecycle, Policy Manager ownership, D-56 affinity, firewall/routing/DNS or intent semantics were changed.

## 7. Router/server operations and target status

**NONE.** No router SSH connection, package install/removal, service start/stop/restart, reboot, UCI/firewall/routing/DNS/Flow Offload/TPROXY/VPN change, household/Samsung/ADB traffic test or VPN-server modification occurred. WSL2 was used only for local verification and build. AX3000T target behavior remains **NOT TESTED**; ARM64 cross-build and SDK package build are build-only evidence.

## 8. Final verdict

**TASK 221 M-01 CORRECTED; P6 PROTOTYPE-ONLY; P6 BLOCKED; FULL D-06 NOT IMPLEMENTED; PHASE 6 INCOMPLETE AND NOT ACCEPTED.**

Part A is complete, tested and published within its scope. Part B produced the exact source/dependency map, three evaluated mechanisms, one passing loopback prototype and a concrete two-decision owner request; production P6 and full D-06 remain blocked/unimplemented, and no operational Apply, Phase 6 acceptance or target verification is claimed.
