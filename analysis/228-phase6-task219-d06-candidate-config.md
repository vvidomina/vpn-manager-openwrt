# Task 219 — Phase 6 D-06 S-3 candidate configuration model (2026-12-29)

## 1. Status

**PARTIAL / P6 GATE STILL BLOCKED.** The owner-approved S-3 candidate configuration model is implemented, documented, tested on Windows/host and WSL2, and cross-built for ARM64. The Transaction Manager, full D-06 staged Apply/trial/Commit/rollback, browser-originated P6 canary, expected-egress validation and production confirmed-baseline creation remain **NOT IMPLEMENTED / BLOCKED** at the Task 218 P6 contract gate. Phase 6 is not complete or accepted. No router operations were performed.

## 2. Starting state

- Branch `work`, starting local and remote SHA `cb874f1c2117426e311e422a5a0502448e60e0ee`.
- `main` and `origin/main` at `4ce3471c5468049f7b92ef388629e0520783b4af`; not touched.
- Protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch` were present and left untouched (not read, copied, staged, modified or deleted).
- Task 218 had recorded S-2/S-3 decisions and blocked the P6 browser-canary/Apply path (`analysis/227`). Task 219 implements only the S-3 storage/API/LuCI candidate surface.

## 3. Dependency map

| Dependency | Role in Task 219 |
|---|---|
| Owner S-3 decision (`analysis/14` §15) | Normative candidate/confirmed/runtime separation, `config.set/get/discard` semantics and no policy/runtime side effects |
| Task 218 P6 gate (`analysis/227`, `analysis/14` §15) | Direct Apply remains rejected with `P6_BROWSER_CANARY_REQUIRED`; no browser identity, expected egress, Commit or Transaction Manager is invented |
| D-06 Phase boundary | Full staged Apply/trial/Commit/rollback remains Phase 6 and unimplemented; Stop/Start is not a substitute |
| C-01 policy reconciliation (`analysis/11`, `analysis/12`) | Preserved for the retained confirmed-configuration `SaveConfig` seam and device mutations; superseded for candidate `config.set`, which never calls Policy Manager |
| D-16/D-22/D-23/D-26/D-54/D-56 and existing storage/atomic rules | Preserved unchanged; no new daemon/controller/service/dependency; Storage remains sole persistent writer |
| SID-only auth and ACL groups | Preserved; no client-supplied identity or new authority source |

## 4. Files changed

Implementation/tests:
- `internal/config/candidate.go`, `internal/config/candidate_test.go` — candidate and confirmed-marker schemas, strict parsing, deterministic marshalling, 1 MiB bound.
- `internal/bootstrap/bootstrap.go`, `internal/bootstrap/candidate_test.go` — idempotent no-overwrite candidate bootstrap/migration, recovery and corruption cases; never creates confirmed marker.
- `internal/engine/config.go`, `internal/engine/candidate_test.go` — candidate/confirmed/runtime view, candidate save/discard, revision/lock conflict handling, isolation tests.
- `internal/api/config.go`, `internal/api/config_test.go`, `internal/api/candidate_config_test.go` — API contract, P6 Apply rejection, response mapping, no-secret checks.
- `internal/vmerrors/vmerrors.go` — `CodeBrowserCanaryRequired`.
- `cmd/vpnmand/policy_integration.go`, `cmd/vpnmand/policy_integration_test.go` — direct candidate delegation, narrow confirmed seam, no-policy-touch test.
- `internal/ubus/acl_consistency_test.go` — config ACL/registry consistency.
- `luci/htdocs/luci-static/resources/view/vpnmanager/overview.js` — candidate/confirmed/runtime rows, Discard control, disabled Apply/P6 note, honest warnings.
- `tools/luci/check-config-candidate.js`; updated `check-rpc-contract.js`, `check-rpc-errors.js`, `check-ui-hygiene.js` harnesses.

Documentation:
- `analysis/12-stage2-ubus-api.md`, `analysis/13-stage2-data-models.md`, `analysis/10-stage2-architecture.md`, `analysis/11-stage2-component-contracts.md`, `analysis/17-requirements-matrix.md`, `analysis/23-test-plan.md`, `analysis/52-runtime-integration-plan.md`, `analysis/14-stage2-decisions.md` §16, `ROADMAP.md`.
- This report.

No protected file was staged or included.

## 5. State model

- `settings.json` remains the confirmed/working canonical document.
- `settings.candidate.json`: `{schema_version:1, settings:<canonical Config>}`, persistent, deterministic JSON, max 1 MiB, owned by engine/config and written only through Storage atomic writes. Candidate revision is the existing FNV settings-revision function applied to candidate settings and is independent of `settings.json` revision.
- `settings.confirmed.json`: `{schema_version:1, state:"confirmed", revision:N}`. `confirmed_state=confirmed` only when the marker parses strictly and its revision equals current `settings.json` revision; missing/corrupt/unsupported/mismatched marker yields `unknown`, never confirmed. Task 219 does not create this marker in bootstrap, migration or candidate writes; only a future approved Commit path may do so.
- `candidate_state` is `modified`/`unchanged` only when `confirmed_state=confirmed`, otherwise `unknown`.
- `config.get` returns `revision` (candidate), `settings` (safe candidate settings), `config_state` (candidate compatibility field), `candidate_revision`, `candidate_state`, `confirmed_state`, `confirmed_revision` (nullable), and observed `runtime:{process_running, application_state, applied_revision}`. No secrets are returned.
- Missing candidate is read as effective candidate equal to confirmed settings without writing; bootstrap writes it atomically only when absent and never overwrites an existing valid or corrupt candidate.

## 6. Migration evidence

- Existing `settings.json`, legacy `config.json` migration and fresh defaults all receive a candidate created from confirmed/working settings via `WriteAtomicIfAbsent`, mode `0600`, idempotent across restart/retry.
- Tests cover: fresh install (candidate yes, confirmed marker no), existing-settings migration, legacy migration, existing candidate preserved, corrupt/unsupported/schema-mismatched candidate preserved and surfaced, interrupted migration retry.
- Conservative invariant verified: valid `settings.json` is never treated as confirmed applied; after migration `confirmed_state` is `unknown` unless a valid matching marker already existed.

## 7. API, ACL and LuCI

- `config.set`: validates patch and `expected_revision`; writes candidate only under engine mutex; stale/concurrent conflicts return `VM_ERR_CONFLICT`; never changes confirmed settings, runtime Xray, policy, last-good, rollback or intent; performs no Policy Manager calls.
- `config.discard`: requires current candidate revision; restores candidate from a valid confirmed baseline only when it exists; fails explicitly with `VM_ERR_CONFLICT` and leaves candidate unchanged when no baseline exists; stale revision rejected; no runtime/policy/last-good/rollback/intent changes. Post-publication durability failure returns `VM_ERR_STORAGE` and keeps the visible candidate per documented Storage outcome.
- `config.validate`: side-effect-free validation.
- `config.apply`: validates `expected_revision` (malformed/missing → `VM_ERR_INVALID_ARGUMENT`), then always returns `P6_BROWSER_CANARY_REQUIRED`; never promotes candidate, writes confirmed marker, changes runtime/policy or claims success; candidate is preserved on rejection.
- ACL unchanged and verified: `config.get` read in all groups; `set/apply/discard/validate` control-only; read/admin have no config write. SID-only authority unchanged; no new object/method/ACL file.
- LuCI shows candidate revision/state, confirmed revision/state and runtime separately with warnings for unknown baseline; Discard is offered only with a valid confirmed baseline; Apply is disabled with the P6 boundary note; P6 rejection is handled honestly; existing status/selection/flow-offload UI preserved.

## 8. Tests and results

### Windows/host (task workspace)
- `go vet ./...` — PASS.
- Focused `go test ./internal/config ./internal/bootstrap ./internal/engine ./internal/api ./internal/vmerrors ./internal/ubus` — PASS.
- Full `go test -count=1 -timeout 300s -skip '^(TestRuntimeSnapshotDoesNotTouchSettings|TestRestartRecomputesState|TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown|TestFirstStartPublishesSettings|TestTask204EmptyUbusWithDisabledIntentPreservesDiagnosticStartup)$' ./...` — PASS for all packages. The skipped tests are the documented Windows host `xray.lock` flock-unavailable baseline failures; they are not hidden as passing.
- LuCI checks — all PASS: `check-config-candidate.js`, `check-rpc-errors.js`, `check-rpc-contract.js`, `check-ui-hygiene.js`, `check-profile-state.js`, `check-datetime.js`, `check-artifacts.js`. (Existing `check-rpc-errors.js` substring assertions were narrowed to actual fallback/error phrases because static page headings contain the substring `недоступно`/`DIRECT`/`blackhole`; no business-rule assertion was removed.)
- `git diff --check` — PASS; staged addition scan for IPv4/IPv6 literals — NONE.

### WSL2 (exact SHA `b769aa8db2977c3f0381cf578a40585997ff2055`, Go 1.27.5)
- `go vet ./...` — PASS.
- Focused `CGO_ENABLED=1 go test -count=1 -race ./internal/config ./internal/bootstrap ./internal/engine ./internal/api ./internal/ubus` — PASS (config 1.076s, bootstrap 1.267s, engine 2.816s, api 1.274s, ubus 9.011s).
- Full `CGO_ENABLED=0 go test -count=1 -timeout 600s ./...` — all packages PASS except `cmd/vpnmand` with the three known environment-dependent baseline failures: `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`, `TestTask204CompleteRegistrationAllowsStartupAndOrderedShutdown`. Re-running `./cmd/vpnmand` with exactly those three skipped — PASS. They are unrelated baseline tests not changed by Task 219.
- `make fmt-check` — PASS.

### Limitations
- No real AX3000T/browser target execution, no router operation, no package installation, no SDK `.apk` build and no real router fault injection.
- Host Windows race tests were not run (CGO disabled); WSL2 race tests passed.
- The existing WSL repository `~/work/vpn-manager-openwrt` is diverged (`work` ahead 12, behind 27), has root-owned/missing Git objects and could not fetch in place without destructive/ownership changes. It was not modified. Verification used a fresh temporary verification-only checkout from Git remote in `/tmp/vpnmanager-task219-verify` at the exact pushed SHA; this is a documented environment limitation, not a source pass.

## 9. Build, artifact and hash

- WSL2 ARM64 cross-build command: `make GO=/usr/bin/go cross` in `/tmp/vpnmanager-task219-verify` at exact SHA `b769aa8db2977c3f0381cf578a40585997ff2055`.
- Command executed: `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 /usr/bin/go build -trimpath -buildvcs=false -ldflags "-s -w" -o build/vpnmand-linux-arm64 ./cmd/vpnmand`.
- Artifact: `/tmp/vpnmanager-task219-verify/build/vpnmand-linux-arm64`, 13,172,896 bytes; SHA-256 `930d76e2e0fdd7ab69b632c5b7e8e52e14682ea82948d3db28ff743d53f582f8`.
- ELF: 64-bit LSB executable, ARM aarch64, statically linked, stripped; no `NEEDED` library entries. This is a cross-build outside the OpenWrt SDK packaging flow; no APK/package artifact or target-device execution was produced. WSL2 SDK path was verified present.

## 10. Regression, failure and recovery behavior

- Candidate save/discard preserves confirmed document, runtime/intent, last-good and policy (no Policy Manager calls in candidate path); C-01 legacy `SaveConfig` tests still pass, D-56 and existing engine/policy/device tests pass.
- Invalid patch, stale revision, concurrent writers (1 of 8 succeeds, 7 conflict), corrupt candidate, corrupt/mismatched marker, pre-publication read/write failure, no-baseline discard and missing runtime availability are explicitly handled without false success.
- Interrupted candidate bootstrap is retry-safe; existing candidate is never silently replaced; missing confirmed marker remains `unknown` after restart.
- Apply rejection and malformed Apply validation never mutate candidate, confirmed marker, runtime or policy.
- Existing `vpnmand` baseline environment failures remain unchanged and are reported, not masked.

## 11. Security and resource impact

- No secrets are added to candidate or confirmed-marker files and no secrets are returned by `config.get` (safe settings view only).
- Candidate/marker files are mode `0600`, directory `0700`; candidate input is bounded to 1 MiB with strict schema/unknown-field validation; atomic Storage writes only.
- No new daemon, controller, service, timer, journal, dependency, listening socket or privilege. ACL remains least privilege and SID-only; no client metadata is trusted as authority.
- No VPS IPv4/IPv6 values were added to tracked files, tests, docs, reports or outputs; staged addition scan returned NONE.

## 12. P6 and D-06 unchanged

- Task 218 P6 contract gate remains **BLOCKED**: no trusted browser-to-device identity and no authoritative expected-egress validation.
- No Transaction Manager, canary UI/API, trial/canary traffic test, Commit promotion, confirmed-baseline creation or rollback implementation was added; `txn.NewStub()` remains.
- Direct ubus/CLI Apply cannot succeed; Stop/Start is not an approved D-06 substitute.
- Phase 6 remains incomplete and not accepted.

## 13. Remaining defects and NOT TESTED

- Production `settings.confirmed.json` cannot yet be created because Commit is not implemented; confirmed state stays `unknown` until a future approved Commit path.
- No browser-to-device canary, expected-egress check, staged trial or Commit/rollback exists.
- Real router/LuCI browser behavior, real ubus ACL login, device-side fault injection, APK/SDK packaging and target boot/upgrade/reboot are **NOT TESTED**.
- Existing WSL repository needs a safe owner-approved cleanup of its diverged/root-owned state before normal in-place WSL builds can resume; Task 219 did not repair or alter it.
- No unresolved known defect was found in the implemented Task 219 code paths in host or WSL2 tests.

## 14. Router operations

**NONE.** No SSH/router connection, package install/removal, UCI/firewall/network/DNS/routing change, service restart, reboot, ADB or traffic test was performed.

## 15. Commit, branch and remote

- Branch: `work`.
- Implementation/documentation commit (built and tested): `b769aa8db2977c3f0381cf578a40585997ff2055`.
- Push: normal `git push origin work` (fast-forward `cb874f1..b769aa8`); no force push, rebase, amend or history rewrite; `main` untouched.
- This completion report is committed as a follow-up documentation commit on `work` after the verified implementation commit; its SHA and push verification are reported in the final owner response.

## 16. Push verification

- After implementation commit push: local `HEAD` and `origin/work` both read `b769aa8db2977c3f0381cf578a40585997ff2055` before the report commit.
- Final follow-up push status and final `origin/work` SHA are verified after committing this report; no merge to `main`.

## 17. Final tree status

- Source, tests, LuCI, docs and this report are committed on `work`; working tree clean except the two protected untracked files.
- `main` remains at `4ce3471c5468049f7b92ef388629e0520783b4af` (no merge).
- ARM64 build artifact and WSL logs remain only in WSL `/tmp` (`/tmp/vpnmanager-task219-verify/build/vpnmand-linux-arm64`, `/tmp/t219-full.log`, `/tmp/t219-focused-race.log`), not in the repository.

## 18. Protected files preserved

`.wsl_tmp_config` and `task77-documentation-corrections.patch` remain untracked and unmodified at their original paths. They were never read, copied, staged, included in a commit, modified or deleted.
