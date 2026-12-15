# Task No. 140 — Phase 4 Independent Audit Report

**Date:** 15.12.2026. **Branch:** `work`. **Base HEAD:** `a23c9822e478a4f8be87242fc514ab9c16ca01a6`.

**Scope:** adversarial review of the Task 140 working-tree diff against the
approved corrective findings (M-01, M-02, M-03, M-04, M-06, M-07, M-08, M-09,
M-11, M-12), the approved M-09 semantics, the M-10 stop, the normative
documents and the target test plan. Host checks and the OpenWrt 25.12.6 SDK
package build were re-read together with their outputs.

## 1. Audit result

No **Critical** or **Major** defect remains open in the diff after the
corrections below. Two packaging defects were found and corrected during build
verification; both are recorded because they affected M-07 integrity. Open
items are target-test/owner-decision blockers, not unverified code claims.
Verdict: **READY FOR OWNER REVIEW**; not accepted and not merged.

## 2. Findings found during the audit/build

| ID | Severity | Finding | Evidence | Fix and re-check |
|---|---|---|---|---|
| A-140-01 | Major | OpenWrt SDK `RSTRIP` rewrote the static binaries in the package. The first APK build changed `/usr/bin/xray` from pinned SHA-256 `1d2987a9...` (30 015 648 bytes) to `ca580edd...` (29 992 258 bytes), violating M-07's pinned artifact requirement even though the source payload was correct. | SDK `make package/vpnmanager/compile -j1 V=s`; initial `apk adbdump` showed the changed Xray size/hash; SDK `package-pack.mk` applies `$(RSTRIP)` to `$(IDIR)`. | Added `RSTRIP:=:` with rationale in `packaging/vpnmanager/Makefile` (empty `RSTRIP:=` caused `Error 126`, so the no-op `:` is required). Rebuilt cleanly; final APK `/usr/bin/xray` is 30 015 648 bytes and SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`; `vpnmand` hash recorded in report 140. |
| A-140-02 | Minor | The first Makefile SHA check used Make-level `$(...)` syntax around the shell command, which is subject to Make expansion; a wrong-binary negative test could pass/fail for the wrong reason. | Initial Make recipe review and negative SDK test. | Replaced with a plain recipe `sha256sum ... | grep -q '^<pinned hash> '` check; re-ran missing-Xray, wrong-Xray and missing-logrotate negative builds; all refused with the intended messages, then final clean build succeeded. |
| A-140-03 | Minor (environmental) | Under native Windows, three `cmd/vpnmand` tests fail because the Windows kernel lacks Linux `flock`; the Linux/WSL2 suite passes. | Existing platform limitation noted in earlier task reports; not introduced by Task 140. | Not changed in Task 140; recorded as a limitation in report 140 and readiness report 143. |

No other Critical or Major finding was found. No residual issue was hidden by
weakening a test or removing a check.

## 3. Adversarial checks performed

| Area | What was checked | Result |
|---|---|---|
| M-01 intent authority | Intent gate is after ownership/PID/lock/orphan probes; disabled intent cannot start with saved config; read error is fail-closed; Profile Manager/store registration precedes Xray; status does not label a running Xray `DISABLED_BY_USER`; locks cover lifecycle reads/writes | Pass on inspection and tests (`intent_test.go`, `core_race_test.go`) |
| M-02 diagnostics | Effective running selector includes manual override; stale/missing/unobserved records do not fabricate availability; strategy-specific cold-start rules match the documented pinned Xray behavior; unreadable settings suppress DIRECT/blackhole fallback; `source` remains `derived`; UI distinguishes cold start and does not assert DIRECT without settings | Pass on inspection and `observe_test.go`; UI browser not viewed |
| M-03 TTL | `FreshnessTTL` is 312 s, not 302; probe interval/timeout unchanged; boundary, ms and no-data tests; normative docs updated | Pass |
| M-04 profile validation | Required fields, enums, lists, port cardinality, `id`/`expected_revision` typing; validation before writes; invalid request cannot partially persist; direct RPC path checked | Pass (`profiles_strict_test.go`) |
| M-06 logrotate | One stanza for the three logs; `daily` + `minsize 1M` (no `size`); `compress`, `rotate 1`, `copytruncate`; 0644 path; dependency and allowlist; no invented timer/daemon | Pass host and manifest checks; W-15 target prerequisite remains open |
| M-07 package artifact | Build-test rejects unset/missing/invalid/wrong-arch/wrong-hash `XRAY_BIN` before deleting `OUT`; Makefile checks presence/executable/pinned hash before/after copy and install; `CONFLICTS:=xray-core`/`!xray-core` retained; 0755; `vpmtestctl` removed from production; `RSTRIP` disabled; negative SDK builds refuse; no stub path into payload | Pass host and SDK evidence |
| M-08 races | Locked snapshot used across Start/Stop/Degrade/SetIntent; concurrent race tests cover intent/lifecycle | Pass (`go test -race`) |
| M-09 Default | Default and Restricted cannot be removed; Default editable; Restricted read-only; direct RPC and manager tests | Pass |
| M-10 | No speculative product change; ambiguity and smallest owner question recorded in No. 12/13 and reports 140–141 | Open owner decision; not a code defect |
| M-11 `prerm` | Verifies `pidof`, manager and Xray absence, regular lock, free lock when present, regular PID file, `/proc`, strict decimal PID and live PID refusal; never kills/deletes; shared PID-state check in Test Build tools | Pass host suites (`test-package-prerm.sh` 40/40; lifecycle 405/405); target removal not run |
| M-12 test plan | 144/145 match actual `procd`/ProcessManager ownership and orphan refusal; old respawn coverage retained as 153/154; all remain not executed | Pass inspection of `analysis/23` |
| Documentation | Normative docs agree on TTL 312, diagnostics fields, validation, Default protection, logrotate, package dependency, `prerm`, ownership; navigation note added | Pass inspection; no contradictions found |
| Git/constraints | Only `work`; protected untracked files preserved; no generated SDK tree or payload copied into the repository; `git diff --check` clean | Pass |

## 4. Checks re-run after the last edits

The final checks after the last test/Makefile edits were:

- WSL2: `go test -count=1 ./internal/xray ./internal/core ./internal/engine ./internal/api ./internal/profiles`, `go test -race -count=1 ./internal/core ./internal/xray ./internal/engine ./internal/profiles ./internal/api`, `go test ./...`, `go vet ./...` — all pass.
- `gofmt -l cmd internal` — empty.
- Host: `sh tools/test-logrotate.sh` (46/46), `sh tools/test-lifecycle.sh` (405/405), `sh tools/test-package-prerm.sh` (40/40), `XRAY_BIN=... sh tools/test-build-guard.sh` (84/84); LuCI `check-artifacts.js`, `test-artifacts.js` (5/5) and `node --check overview.js` pass; `git diff --check` clean.
- Task 138 corpus verifier: `valid_uri=27 invalid_uri=40 valid_json=18 invalid_json=29 configs=45` pass.
- Final SDK `apk` rebuild and negative builds are recorded in report 140; `apk adbdump` confirmed pinned Xray hash, 0755, logrotate 0644, `!xray-core`, `logrotate` dependency and absence of `vpmtestctl`.

## 5. Remaining risk statement

1. No target-router test was run. The corrective runtime behavior is proven on
   host tests and the package build, not on the AX3000T.
2. W-15 target scheduling/measurement and target `logrotate` package
   availability are open prerequisites; the SDK base feed lacks `logrotate`.
3. M-10 needs an owner decision on `domain`/`suffix` semantics.
4. The overview UI change was not viewed in an authenticated browser in this
   task; only syntax and artifact checks were run.

These risks block Phase 4 acceptance but do not reopen a Critical/Major code
finding in the Task 140 diff.
