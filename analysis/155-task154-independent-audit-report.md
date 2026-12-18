# Task No. 155 — Task 154 Independent Audit Report

**Date:** 18.12.2026. **Branch:** `work`. **Audited task:** Task 154 — observability API serialization fix, LuCI correction, regression coverage and AX3000T verification. **Base HEAD:** `daa4d4113115ad5c8058428d601ba2df4b45ead9`. **Code commit:** `748dee015cf9e158cb2f1cbccc1c237bbe548fba`. **Main:** unchanged (`4652df690ad83a3323c0f4e9ad917ddf88a85d6f`).

## 1. Scope and method

Independent review of the Task 154 diff, tests, target evidence and closure conclusions:

- **Git and scope:** branch `work`, code commit parent, protected untracked files `.wsl_tmp_config` and `task77-documentation-corrections.patch`, no new branch, no merge to `main`, normal fast-forward push only.
- **Code review:** explicit `observatoryMap`/`observationMap` conversion in `internal/api/features.go`; no generic reflection serializer; no ubus encoder change; schema fields and optional fallback behavior checked against `analysis/12` §4.1 and the engine view.
- **Test quality:** read `internal/ubus/status_observability_test.go`; confirmed it invokes the real `api.Service` through the ubus dispatcher and parses the blobmsg reply; checked that it fails on the previous assignment and passes after the fix; read `tools/luci/check-rpc-errors.js` observability cases and `overview.js` sentinel change.
- **Target evidence:** reviewed host/WSL outputs, target status captures, manual override flow, unavailable row, cold-start/all-dead fallback, four-strategy status runs, process ownership/listeners, restoration hashes and final router audit. Verified that no credentials, UUIDs, keys or SIDs appear in reports.
- **Honesty check:** checked every status claim against available evidence; no claim that T-06/M-10 were retested; no claim that live browser or non-induced target branches were verified; no claim that Phase 4 is ready for owner acceptance.
- **Limitation of this audit:** the target router was not used by the auditor; the audit reviews the recorded repository and target evidence, including the final restoration audit.

## 2. Findings

### A-154-O1 — Informational: encoder still silently skips unsupported Go types outside this boundary

`internal/ubus/values.go` remains unchanged: an unsupported Go type placed anywhere in a ubus response is still silently skipped. Task 154 fixes the known product defect at the explicit API boundary and adds a boundary regression test for all required fields. This is acceptable for the task and avoids an unrequested generic encoder change. Future code that puts a Go struct directly into a response can repeat the mistake; the explicit mapping and test reduce that risk. **No action required in Task 154.**

### A-154-O2 — Informational/limitation: live LuCI page not browser-tested on the new build

The changed `overview.js` line and the observability states are covered by the host RPC sandbox using the real view code. No authenticated browser session was run on the new Test Build. The Task 121 browser evidence predates this view change. **Accepted limitation; T-07 remains PARTIAL for browser validation on the current build.**

### A-154-O3 — Informational/blocker for closure: product `direct_on_failure=false` path is missing

`vpnmanager.config` methods return `VM_ERR_UNSUPPORTED` in this phase. Task 152's blackhole test copy and host compiler test prove actual Xray fail-closed behavior and compiler output, but the product cannot set `direct_on_failure=false` through its API and that product-generated path was not target-verified. Task 154 correctly did not add an API or feature to test it. **Classified as a genuinely missing product path and a Phase 4 closure blocker/partial criterion, not a defect in the Task 154 fix.**

### A-154-O4 — Informational/limitation: T-03 dynamic selected-server loss not induced

No safe sanctioned method was used to stop a previously selected remote endpoint without changing router firewall/routing/DNS or remote infrastructure. The dead fixture, cold-start fallback and Task 152 latency/traffic evidence cover adjacent behavior, but do not replace dynamic loss. **Accepted limitation; T-03 remains PARTIAL; mandatory criterion not waived.**

### A-154-O5 — Informational/limitation: target stale, API-error-while-alive and unreadable-settings branches not induced

These branches were verified on host and/or ubus-dispatcher boundary tests; they were not safely induced on the target. The target `engine_down` field was verified with the engine disabled and at baseline, and Task 152 verified the child-kill `DEGRADED/ENGINE_DOWN` process state before the fix. **Accepted limitation; C-04/T-05 remain PARTIAL; no target claim is made.**

### A-154-O6 — Informational: temporary backup path during restoration was corrected

During the first cleanup attempt, the backup archive extracted its relative paths to `/vpnmanager` instead of `/etc/vpnmanager`. The tree was found before finalization, moved to `/etc/vpnmanager`, the stray root directory was removed, and all five persistent file hashes, modes and the baseline product status were verified byte-for-byte. The final restoration audit shows no extra files, no assignments, unchanged config/crontab hashes and only the new `vpnmand` running. **No lasting impact; restoration PASS.**

### A-154-O7 — Informational: Test Build helper installation prerequisite and version string

The project Test Build installer requires `VPNM_TEST_HELPER=<build helper path>` when no old helper is installed; this was used and documented. The Test Build manifest version is `0.2.0-lifecycle` while the daemon logs `0.2.0-r3`; installed binary and UI hashes match the new manifest, so the build identity is proved by hashes. **Existing tooling/version-label nuance; no Task 154 defect.**

## 3. Verification of audit checks

| Audit item | Independent conclusion |
|---|---|
| `OBS-152-01` root cause and fix | **PASS** — old assignment returned `engine.ObservatoryView`; explicit `observatoryMap`/`observationMap` emits all required fields; nil fallback omitted; `servers` always array; no generic reflection/encoder change |
| Regression test at ubus boundary | **PASS** — test uses real `api.Service` + ubus dispatcher + blobmsg parsing; seven subtests cover cold start, fresh/dead, stale, API error, engine down, block fallback and nil/zero fields; old code fails all seven, fixed code passes |
| LuCI correction and checks | **PASS for sandbox logic** — sentinel hidden only for dead rows; state cases cover cold/fresh/dead/stale/error/engine-down/direct/block; no live browser verification (limitation recorded) |
| Host/WSL checks | **PASS** — `go vet`, focused Go tests, Observe tests, freshness/fallback tests, all LuCI checks, WSL `go test ./...`, `git diff --check`; exact commit `748dee0` |
| Target build identity | **PASS** — Test Build `20261217T065958Z-748dee0`, source commit matches, installed manifest hashes match `/usr/sbin/vpnmand`, Xray, helper and `overview.js`; old Test Build removed; no autostart |
| Target product-owned Xray evidence | **PASS** — Xray parent `vpnmand`, loopback Observatory listener only, product config hashes and selectors; fresh leastPing, manual override pin/clear, dead row, cold-start direct fallback, all-dead direct fallback, all four strategy statuses, engine-down status |
| Manual override C-03 | **PASS** — pin pending, disable/enable manual with only pinned row selected and narrowed config selector, clear pending, disable/enable auto both selected; no false fallback |
| Evidence honesty and secret hygiene | **PASS** — reports use IDs, tags, hashes and sanitized fields; no UUID/key/SID; no unsupported browser/load/dynamic-loss/branch claims |
| `direct_on_failure=false` classification | **PASS as honest limitation** — missing product `vpnmanager.config` API path explicitly classified, not hidden or waived |
| Restoration and safety | **PASS** — five `/etc/vpnmanager` hashes byte-for-byte, assignments absent, `/etc/config` and crontab hashes/order baseline, nft only `inet fw4` 157 lines, no Xray/helper/listener, only new `vpnmand`, temp sessions destroyed, `/tmp/vpm154*` removed, `/tmp/vpmtools` preserved, logs recorded, no reboot/package install |
| Documentation/traceability | **PASS at handover** — reports 154–156 created; matrix, Roadmap, README, test-plan and requirements traceability updated with honest PASS/PARTIAL/BLOCKED states; final Phase 4 recommendation `BLOCKED` |
| Scope/Git | **PASS** — only Task 154 code/test/UI files in code commit; docs commit contains only related docs; no merge to `main`; protected untracked files untouched |

## 4. Audit decision

**Task 154 implementation and target verification are COMPLETE and ACCEPTED for the task scope.** No Critical or Major defect remains open in the Task 154 diff. The Major `OBS-152-01` defect is fixed with failing-on-old/passing-on-new boundary tests; the directly related LuCI sentinel is fixed and sandbox-tested; target verification was performed with product-owned Xray and the router was restored byte-for-byte.

**Phase 4 is not accepted.** The independent audit agrees with the closure decision **BLOCKED** in `analysis/156`: the Task 154 defect is closed, but mandatory Phase 4 criteria remain non-PASS (T-03 dynamic loss, T-05 target fault branches and missing product `direct_on_failure=false` path, T-07 live-browser validation on the new build, APK lifecycle, and other corrective target rows). `main` remains unchanged.
