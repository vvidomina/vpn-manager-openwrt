# Task No. 140 — Phase 4 Acceptance Readiness Report

**Date:** 15.12.2026. **Branch:** `work`. **Base HEAD:** `a23c9822e478a4f8be87242fc514ab9c16ca01a6`.

**Decision:** **READY FOR OWNER REVIEW — NOT ACCEPTED.** The corrective
implementation is complete and host/SDK-build verified; target verification
and two owner-level prerequisites remain open. `main` was not changed and no
merge was done.

**Task 144 update (15.12.2026).** M-06 now installs the standard `crond` entry
through `postinst`/`postrm`; the pinned packages feed provides `logrotate`, and
GeoIP/GeoSite diagnostics are implemented without bundled geodata. The
remaining target rows and owner decisions are recorded in `analysis/144` and
`analysis/145`. The Task 140 statements below remain as its historical evidence.

## 1. Implementation versus target completion

| Area | Implementation | Host/SDK evidence | Target status |
|---|---|---|---|
| M-01 intent authority | Complete | Intent/race tests pass; Profile Manager before Xray | Not verified on target — owner authorization required |
| M-02 effective diagnostics | Complete | Engine observation and UI syntax/artifact checks pass | Not verified on target — owner authorization required; UI not browser-viewed |
| M-03 TTL 312 s | Complete | Boundary/ms/no-data tests pass; docs aligned | Not verified on target — owner authorization required |
| M-04 strict profile API | Complete | Strict API/RPC tests pass; atomicity checked | Not verified on target — owner authorization required |
| M-06 logrotate artifact | Complete | 46/46 host tests; manifest 0644; APK dependency recorded | Target W-15 blocked — technical prerequisite missing (logrotate package feed/availability and approved standard scheduling) and owner authorization |
| M-07 mandatory pinned Xray | Complete | 84/84 guard tests; SDK positive/negative builds and final APK dump confirm pinned hash/0755/`!xray-core`/no `vpmtestctl` | Not installed on target — owner authorization required; target APK dependency resolution blocked for missing feed |
| M-08 synchronized Core reads | Complete | Race detector passes | Host-only proof; no target race instrumentation |
| M-09 Default deletion protection | Complete | Manager + direct RPC tests pass | Not verified on target — owner authorization required |
| M-10 `domain`/`suffix` | Not changed by design | Ambiguity documented in No. 12/13 and report 140 | Owner decision required before product/test change |
| M-11 `prerm` safety | Complete | 40/40 `prerm` tests; 405/405 lifecycle tests | Target package removal not tested — owner authorization required |
| M-12 scenarios 144–145 | Test plan corrected; 153–154 preserved | Document review | All remain not executed — owner authorization required |
| Task 134 Hysteria2 target tunnel | Existing implementation | Host + pinned Xray `run -test` 9/9 from report 134 | Target still blocked — owner authorization required |

## 2. Host and package evidence summary

- Go: `go test ./...`, `go vet ./...`, focused `-race` packages and `gofmt`
  pass on WSL2 Go 1.27.4; ARM64 static build passes.
- Host suites: lifecycle 405/405, logrotate 46/46, `prerm` 40/40, build-guard
  84/84; LuCI artifact checks 5/5 and `node --check overview.js` pass;
  `git diff --check` clean.
- Corpus verifier: `valid_uri=27 invalid_uri=40 valid_json=18 invalid_json=29
  configs=45`.
- Test Build payload generated with pinned arm64 Xray and logrotate 0644.
- OpenWrt 25.12.6 SDK APK built after disabling `RSTRIP`; final APK SHA-256
  `5bf2e56b0efb4e1dc25c53638b39fec839334cdb586128a0e70ff2f43e9338b8`,
  15 663 763 bytes; dump confirms pinned Xray hash/size, 0755, logrotate 0644,
  `libc, logrotate, '!xray-core'`, no `vpmtestctl`. Negative builds for
  missing/wrong Xray and missing logrotate all refused.
- These are host/SDK results, not router evidence.

## 3. Blockers

1. **Target authorization:** install/upgrade/restart/failure-injection/traffic
   tests on AX3000T were not authorized in Task 140. All corrective target rows
   are `BLOCKED — owner authorization required` (matrix in report 141).
2. **W-15 target log rotation:** OpenWrt `logrotate` package installs the tool
   and config but no crond entry; the SDK base-only feed does not provide the
   package. A standard scheduling decision/approved invocation and package
   availability are needed; no custom daemon/timer was invented. Target
   scheduling, flash/RAM and runtime rotation remain `BLOCKED — technical
   prerequisite missing` plus owner authorization.
3. **M-10 owner decision:** normative `domain` versus `suffix` matching
   semantics are ambiguous. Required decision: whether they are aliases, or
   the exact Xray matcher mapping for each (for example `full:` versus
   `domain:`). No product change was made.
4. **Target evidence gap:** earlier target reports 109/116/118/119/121/123/133/138/139
   are pre-corrective evidence and do not close Task 140 target rows.

## 4. Risks

- Runtime behavior of the new intent gate, diagnostics, strict profile parser
  and `prerm` is host-verified only; target-specific BusyBox/procd/apk
  interactions remain unobserved.
- Target `logrotate` package availability and cron scheduling are unresolved;
  runtime rotation could not be measured.
- The overview UI change was not rendered in a browser; syntax/artifact checks
  pass, visual text placement remains to be checked by the owner.
- Windows local `cmd/vpnmand` tests still fail three Linux-`flock` tests; the
  Linux/WSL2 suite passes and this is an existing platform limitation.
- The final APK records `logrotate` as a dependency but the SDK build cannot
  resolve it from the base feed; target installation may require a complete
  feed.

## 5. Recommended owner actions before acceptance

1. Review reports 140–142 and decide on the M-10 question.
2. Authorize a bounded target test window for the Task 140 Test Build and the
   rows in report 141 (starting with C-01..C-05, C-06..C-07, C-12..C-13).
3. Decide the standard W-15 scheduling mechanism and provide/approve the
   target `logrotate` package source before C-09/C-10 target tests.
4. After target results are recorded, update the matrix and repeat acceptance
   review; until then keep Phase 4 **not accepted**.

**Readiness statement:** Task 140 corrective implementation is complete and
ready for owner inspection; target verification is incomplete. Phase 4
remains **not accepted** and `main` remains unchanged.
