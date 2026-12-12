# Document 113. Phase 4 second polish and independent final audit

**Date:** 2026-12-12.
**Task:** 113 — second polish and independent audit of Phase 4.
**Branch:** `work`.
**Base:** `b5f8756` (Task 112 post-reboot storage audit).
**Decision:** **READY FOR REAL-SERVER INTEGRATION TESTING.**
Phase 4 is not accepted and not merged; real-server and target-router work
require a separate owner decision.
**No router and no provider action was performed in this task.**

## 1. Scope and sources

The audit reused the evidence of Tasks 105, 106, 107, 109, 111 and 112 and read
the current implementation instead of repeating closed suites. Sources:

- `AGENTS.md`, `analysis/00-README.md`, `ROADMAP.md`;
- `analysis/52-runtime-integration-plan.md` §5–§11,
  `analysis/71-lifecycle-scripts-spec.md` §4 and §8,
  `analysis/12-stage2-ubus-api.md`, `analysis/13-stage2-data-models.md`,
  `analysis/18-priority-model.md`, `analysis/20-state-machines.md`;
- `analysis/105`, `106`, `107`, `109` (including §10 and §11), `110`;
- `internal/profiles`, `internal/xray`, `internal/engine`, `internal/api`,
  `internal/subscriptions/cron.go`, `cmd/vpnmand`, `luci/`, `luci/acl.d`,
  `tools/luci`.

Suites that already had valid evidence were not repeated. Tests ran again only
for changed code and for one uncovered requirement (see §4).

## 2. Coverage map

| Requirement area | Implementation | Existing evidence | Status after this audit | New verification |
| --- | --- | --- | --- | --- |
| Profile create/edit/delete, protected profile, revision conflicts | `internal/profiles/profiles.go` | `profiles_test.go`, Task 105 §3 | valid, no change | source review only |
| Assignments, reconciliation, restricted pairing | `profiles.go`, `api/profiles.go`, subscription hook in `main.go` | `profiles_test.go`, Task 106 | valid, no change | source review only |
| Saved / applied / pending / unknown states | `internal/engine/engine.go` `Selection`, `applicationState` | `engine_test.go` (strategy transitions), Task 106 | valid, no change | source review only |
| Four strategies, native balancer, manual override | `xray/compiler.go`, `engine.resolve` | `compiler_test.go`, `engine_test.go`, Task 109 matrix | valid; each strategy now also accepted by the pinned binary | `run -test` for `random`, `roundRobin`, `leastPing`, `leastLoad` |
| Observatory parsing, units, freshness | `xray/observatory.go`, `engine.Observe` | `observatory_test.go`, Task 105 §3 | valid, no change | source review only |
| Compiler determinism, invariants, protocol variants | `xray/compiler.go`, `invariants.go` | `compiler_test.go`, Task 109 10/10 transfers | valid, no change | source review only |
| Exact `run -test` before publish, last-good file | `xray/validate.go`, `engine.Enable` | `validate_test.go`, `engine_test.go`, Task 106 | valid, no change | source review only |
| Process lifecycle, lock, orphan refusal, D-16 | `xray/process.go` | `process_test.go`, Tasks 79/103/109 | one defect found (111-m1) | fixed, focused tests |
| Startup configuration path | `cmd/vpnmand/main.go` | Task 109 10.10 (Minor) | real defect, fixed | new unit tests |
| API and ACL | `internal/api`, `luci/acl.d` | Task 109 10.9, ACL read review | consistent; read group holds only read methods | source review only |
| LuCI pages, RPC failure handling, disabled controls | `luci/htdocs/.../vpnmanager/*.js` | `check-rpc-errors.js`, `check-profile-state.js`, `check-profiles-assign.js` | disabled selector state was untested | extended `check-rpc-errors.js` |
| Startup crontab write while auto-update is disabled | `internal/subscriptions/cron.go` | Task 109 §4.3, §10.14 F-1 | real defect, fixed | new unit tests |

## 3. Findings

| ID | Severity | Finding | Result |
| --- | --- | --- | --- |
| 113-M1 | Major | `ProcessManager.ConfigPath` was never set from `-config`. `processOptions` left it empty, so the manager fell back to `/etc/vpnmanager/xray/config.json`, while the engine publishes to `<storage root>/xray/config.json`. A daemon started with `-config` (the documented override, used for every isolated test) therefore read a different file at startup from the one it writes, and could not restore its own last-good configuration. | Fixed. `processOptions` now derives the path from the settings root and passes it as `ConfigPath`; `TestProcessOptionsConfigFollowsSettingsRoot` and the updated `TestProcessOptionsUsesOverrides` cover it. |
| 113-M2 | Major | With auto-update disabled, every daemon start rewrote `/etc/crontabs/root` through a temporary file and `rename`, even when the content was identical or the file did not exist (F-1). That is a flash write and a modification time change of an OpenWrt-owned file with no behaviour change. | Fixed. `updateCrontab` returns without writing when the resulting content equals the current content, and does not create an absent empty file. `TestStartDoesNotRewriteUnchangedCrontab` and `TestStartDoesNotCreateCrontabWhenDisabled` cover both cases; stale managed lines are still removed when the policy is disabled. |
| 113-m1 | Minor | The LuCI strategy and override selectors disable themselves when the state cannot be loaded, but no check asserted that behaviour. | `check-rpc-errors.js` now asserts the enabled state with loaded data and the disabled-or-absent state when `vpnmanager.status` fails. |
| 113-m2 | Minor | `analysis/00-README.md` and `ROADMAP.md` described Phase 4 without the second-audit result. | Updated in this task. |

No Critical finding was found. No accepted Minor risk blocks the readiness
decision.

### 3.1. `111-m1` disposition

`111-m1` described `ProcessManager.ConfigPath` as a test-only limitation. The
audit shows it is a **real functional defect** for the supported `-config`
override: the startup restore path and the publication path differed. It is
fixed as 113-M1. The package defaults are unchanged: for the standard
installation both paths are `/etc/vpnmanager/xray/config.json`.

### 3.2. F-1 disposition

F-1 remains a real system-integrity issue and is fixed as 113-M2. The fix adds
no scheduler and no new state: the managed line, the anchor and the removal of a
stale line keep the approved behaviour. A start with an enabled policy still
writes the line when the anchor, interval or content changed.

## 4. Fixes and tests

Changed files:

| File | Change |
| --- | --- |
| `cmd/vpnmand/main.go` | `processOptions` takes the settings root and sets `ConfigPath` to `<root>/xray/config.json` |
| `cmd/vpnmand/main_test.go` | new config-path test; existing options and override tests updated |
| `internal/subscriptions/cron.go` | no write for unchanged content; no empty file creation |
| `internal/subscriptions/manager_test.go` | two focused start tests |
| `tools/luci/check-rpc-errors.js` | disabled/enabled selector assertions |

Commands and results (Go 1.27.4, Linux WSL2):

| Command | Result |
| --- | --- |
| `gofmt -l cmd/vpnmand internal/subscriptions` | no output |
| `go vet ./...` | exit 0 |
| `go test ./...` | exit 0, all packages pass |
| `go test -race ./internal/subscriptions ./internal/engine ./cmd/vpnmand` | exit 0 |
| `VM_XRAY_BIN=…/wsl2-amd64/xray go test -run TestZZStrategyValidation ./internal/xray` (temporary test, removed) | `random`, `roundRobin`, `leastPing`, `leastLoad` accepted by `xray run -test`; binary SHA-256 `a16afe3a…0771` |
| `node tools/luci/check-rpc-errors.js` | PASS |
| `node tools/luci/check-profile-state.js` | PASS |
| `node tools/luci/check-profiles-assign.js` | PASS |
| `node --check` on the four LuCI views | exit 0 |
| `git diff --check` | clean |

The temporary strategy test was deleted before the commit; it is not repository
content. No provider request was made.

## 5. Evidence levels

1. **Implemented and source-reviewed:** all Phase 4 components listed in §2.
2. **Host-tested:** the packages above, including the two fixes.
3. **Validated by exact Xray `run -test`:** the four balancer strategies with
   the pinned binary. This proves configuration acceptance only.
4. **Verified through real loopback data transfer:** Task 109 §10.6 (10/10
   tunnels, 262144 bytes, matching SHA-256). Not repeated.
5. **Verified on AX3000T:** Task 109 §10.9 (import, assignment, enable,
   ProcessManager start, three REALITY probe connections). Not repeated; no
   router action in this task.
6. **Verified against a real provider:** not done, and not claimed.

## 6. Remaining limitations

- Real-server integration is not tested: no provider subscription, no public
  certificate, no real outbound selection over time.
- Criterion 7 of Task 109 stays PARTIAL on the device: payload transfer needs a
  production inbound, which Phase 4 does not create.
- The LuCI pages were not opened in a browser or through uhttpd/rpcd on the
  target; the checks run the view code in a sandbox.
- `leastPing` and `leastLoad` behaviour over time depends on the native
  observatory and is not observed here; only configuration acceptance is
  proven.
- L-2 remains: ACL groups were verified through `session.grant`, not a full
  login with the application ACL file.
- No ARM64 rebuild was made: no build input changed, and a static build would
  not prove installation or execution.

## 7. Readiness decision

**READY FOR REAL-SERVER INTEGRATION TESTING.** The second polish found and fixed
two Major defects; no unresolved Critical or Major issue remains in the audited
scope. The next step is an owner-approved real-server integration window with a
provider subscription and, separately, a target-router window for the managed
runtime. Phase 4 is not accepted, not merged into `main`, and not
`Target-verified` by this task.
