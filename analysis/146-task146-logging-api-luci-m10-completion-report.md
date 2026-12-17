# Task No. 146 — Logging, Logs API/LuCI, Lifecycle and M-10 Completion Report

**Date:** 16.12.2026. **Branch:** `work`. **Base HEAD:**
`37c4583fb62b07de239733a988d539777bf41046` (Task 144). **Main:** unchanged
(`4652df690ad83a3323c0f4e9ad917ddf88a85d6f`).

Implementation commits on `work`:

- `e56be25e193235ff9180212850fb77103c31e60c` — application log writer, logs
  API/UI, ACL/menu/package/lifecycle integration, M-10, normative docs.
- `6e31a396a98271914486d6870fbcfcff303226bb` — lifecycle `--all` log test
  reinstall correction.
- The final documentation/audit commit contains this report; its hash is
  reported in the task response.

## 1. Completed work

### 1.1 Application log writer (M-LOG-01)

`vpnmand` now creates and writes `/var/log/vpnmanager/vpnmanager.log` while
keeping stderr for OpenWrt system logging (`procd` `stdout 1`/`stderr 1`).

- File mode `0600`; log directory mode `0755`. The daemon creates a missing
  directory and file safely and refuses a symlinked/non-regular directory or
  file. On Unix the final open uses `O_NOFOLLOW | O_CLOEXEC` (and `O_APPEND |
  O_CREAT`) to close the final-component symlink race; the existing file is
  re-checked as regular and chmodded to `0600`.
- The same formatted UTC RFC 3339 line is written to stderr and the file under
  one mutex; derived loggers share the same sink.
- Open failure: a warning is sent through the existing stderr/system logging
  path (`application log file is not available; using system logging only`) and
  the daemon continues; it does not claim file logging is available.
- Write failure: stderr logging continues; the first failure is reported once
  to stderr; later writes are retried and a recovery notice is emitted when the
  file is writable again. No crash or restart loop occurs.
- Shutdown closes the attached file through `defer`; after close, stderr logging
  still works and a write failure is reported.
- `logrotate copytruncate` keeps the same inode and the open writer stays valid;
  rotation does not restart `vpnmand` or Xray. No custom logging daemon,
  rotation process or scheduler was added.
- Secret handling: `Sanitize` masks sensitive structured keys (`token`,
  `password`, `secret`, `key`, `uuid`, `privatekey`, `url`); `RedactSecrets`
  masks secret query/pair values, Bearer tokens, UUIDs, proxy-scheme URIs and
  URIs with userinfo before writing. Error paths in the subscription fetch code
  do not include the subscription URL.
- Xray log paths were not changed:
  `/var/log/vpnmanager/xray/access.log` and `error.log`.

### 1.2 Logs API (M-LOG-02)

`vpnmanager.logs` implements the existing method names in
`internal/api/logs.go` and `internal/logs`:

| Method | Request | Response |
|---|---|---|
| `list` | `{}` | `{files:[{name,size,mtime?,available}]}` for all three fixed sources |
| `tail` | `{file, lines?}` | `{lines:[...]}`; `lines` defaults to 20 and accepts only 20/50/100 |
| `get_rotation` | `{}` | `{threshold_mb:1, last_run?}` |

- Fixed source names: `vpnmanager.log`, `access.log`, `error.log`. Callers
  never provide a path; traversal, unknown names and arbitrary files are
  refused.
- Bounds: at most 100 lines and 256 KiB read from the end of the file; the whole
  file is never loaded. A partial first line from a mid-line seek is dropped.
  Empty, missing, CRLF, partially written, large and concurrently truncated
  files are handled.
- Path safety: symlinked directories/files and non-regular files are refused;
  Unix opens use `O_NOFOLLOW | O_CLOEXEC | O_NONBLOCK` and the opened file is
  checked as regular. A FIFO swapped in cannot block the management API.
- Stable errors: invalid source/limit `VM_ERR_INVALID_ARGUMENT`; missing file
  `VM_ERR_NOT_FOUND`; symlink/traversal/unreadable `VM_ERR_FORBIDDEN`;
  unimplemented/unknown method and nil logs service `VM_ERR_UNSUPPORTED`;
  canceled context `VM_ERR_TIMEOUT`; other I/O `VM_ERR_INTERNAL`.
- Returned lines pass through `logging.RedactSecrets` as defense in depth. Raw
  Xray files remain untouched and sensitive.
- `get_rotation` returns the fixed `threshold_mb: 1`; optional `last_run` is
  parsed from the fixed `/var/lib/logrotate.status` (regular, non-symlink,
  bounded 1 MiB) for entries matching the three approved paths, formatted in
  RFC 3339. It never modifies rotation or accepts arbitrary status paths.
- `set_rotation` does not exist in the API, ACL or UI. ACL tests confirm
  `vpnmanager.logs` allows exactly `list`, `tail`, `get_rotation` in the three
  read groups, no write grant, and rejects denied/missing-SID calls.

### 1.3 LuCI Logs page (M-LOG-03)

New view `luci/htdocs/luci-static/resources/view/vpnmanager/logs.js` and menu
node `admin/services/vpnmanager/logs` (title `Логи`, order 40, view
`vpnmanager/logs`).

- Three sources: `vpnmanager.log` (VPN Manager daemon log), `access.log` and
  `error.log` (Xray access/error), with labels and concise descriptions.
- Manual refresh only; changing source or line count triggers one request.
  No timers or high-frequency polling.
- 20/50/100 lines selector; bounded display using a wrapping `<pre>` element so
  long and multiline entries do not break layout; narrow-screen friendly.
- Explicit empty state (`Записей нет. Журнал пуст.`), missing/unavailable source
  text, error state with first-line sanitized backend/transport error, and stale
  warning that keeps the last successful entries when a refresh fails.
- Read-only rotation display (fixed threshold and optional last run); rotation
  failure is shown as unavailable, not as success.
- No arbitrary file browse, delete, edit, search, log configuration editing,
  shell execution, charts or debug console output.
- Existing profiles page help and placeholder explain `domain` exact and
  `suffix` domain and subdomains.

`tools/luci/check-logs.js` exercises the view in the shared LuCI test sandbox
through RPC stubs: menu route/ACL read-only methods, all sources, limits,
refresh, empty/missing/permission/invalid/backend errors, stale state, rotation
failure, long/multiline wrapping, masked token and absence of polling/console
output. `check-artifacts.js` checks the exact read-only logs ACL methods.

### 1.4 Package, ACL, menu and lifecycle (M-LOG-04, M-LOG-05)

- ACL already declares the three read-only logs methods; no write method or
  `set_rotation` is granted. No UCI or file access was added.
- `tools/build-test.sh` copies and chmods `logs.js` (0644); `tools/lib/common.sh`
  maps and allowlists it for Test Build install/remove.
- `tools/test-lifecycle.sh` verifies five view files, one Logs menu entry, read
  ACL methods without `set_rotation`, logrotate configuration mode 0644 and
  coverage of all three logs, ordinary removal preserves logs, `--all` removes
  the log root, and unrelated crontab entries remain unchanged. Existing
  package-hook, install/remove and cron tests were preserved and rerun.
- The package payload still excludes `vpmtestctl` in production; no image
  items or custom services were added.

### 1.5 M-10 domain matching

- `domain` means exact domain match, compiled to Xray `full:`.
- `suffix` means the specified domain and all subdomains, compiled to Xray
  `domain:`; one optional leading dot is accepted and removed.
- Domain boundary matching is mandatory (`notexample.com` matches neither
  `full:example.org` nor `domain:example.org`).
- Validation enforces per-label DNS boundaries (non-empty labels, at most 63
  characters per label and 253 total, labels start/end alphanumeric, internal
  hyphen and underscore allowed, trailing dot rejected, matcher prefixes and
  path/space/colon characters rejected). `keyword` and `regexp` rule types are
  not added.
- Mixed case is preserved in stored data and compiled values; no migration or
  rewrite of stored profiles is performed.
- Verified against pinned Xray v26.11.9, commit
  `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`: `common/geodata/rule_parser.go`
  selects `Domain_Full` for `full:` and `Domain_Domain` for `domain:`;
  `common/geodata/domain_matcher.go` lowercases both pattern types and
  `app/router/condition.go` lowercases the requested domain;
  `common/geodata/strmatcher/matchers.go` implements exact equality for `full:`
  and dot-boundary suffix matching for `domain:`.
- Compiler and validation regression tests cover exact, root+subdomains,
  boundary-less suffix, different TLD, mixed case, trailing dot, malformed
  values, matcher prefixes and distinct generated matchers. No target routing
  test was executed.

## 2. Files and components changed

- Logging: `internal/logging/logging.go`, `redact.go`, `open_unix.go`,
  `open_windows.go`, `logging_file_test.go`.
- Logs service: `internal/logs/logs.go`, `open_unix.go`, `open_windows.go`,
  `logs_test.go`.
- API/ubus: `internal/api/logs.go`, `logs_test.go`, `api.go`, `features.go`,
  `internal/ubus/logs_auth_test.go`.
- Daemon: `cmd/vpnmand/main.go`, `main_test.go`.
- M-10: `internal/profiles/model.go`, `profiles_test.go`,
  `internal/xray/compiler.go`, `compiler_test.go`.
- LuCI: `luci/htdocs/luci-static/resources/view/vpnmanager/logs.js`,
  `profiles.js`, `luci/menu.d/luci-app-vpnmanager.json`.
- Package/tests: `tools/build-test.sh`, `tools/lib/common.sh`,
  `tools/luci/check-artifacts.js`, `tools/luci/check-logs.js`,
  `tools/test-lifecycle.sh`, `tools/test-logrotate.sh`,
  `packaging/vpnmanager/README.md`.
- Documentation: `analysis/00-README.md`, `06-router-logs.md`,
  `10-stage2-architecture.md`, `11-stage2-component-contracts.md`,
  `12-stage2-ubus-api.md`, `13-stage2-data-models.md`,
  `14-stage2-decisions.md`, `17-requirements-matrix.md`, `23-test-plan.md`,
  `52-runtime-integration-plan.md`, `71-lifecycle-scripts-spec.md`,
  `141-phase4-target-evidence-matrix.md`,
  `144-phase4-corrective-completion-report.md`,
  `145-task144-audit-report.md`, `ROADMAP.md`, plus reports 146/147.

Protected untracked files `.wsl_tmp_config` and
`task77-documentation-corrections.patch` were preserved and not committed.

## 3. Verification results

### 3.1 Passed

| Check | Environment | Result |
|---|---|---|
| `gofmt -l cmd internal` | Windows host and WSL | No output |
| `go vet ./...` | Windows host and WSL | Pass |
| Focused Go tests (`logging`, `logs`, `api`, `ubus`, `xray`, `profiles`) | Windows host | Pass |
| `go test -count=1 ./...` | WSL Ubuntu, commit `6e31a39` | All packages pass |
| `go test -race -count=1` on `logging`, `logs`, `api`, `ubus`, `xray`, `profiles`, `cmd/vpnmand` | WSL Ubuntu | Pass (one transient failure in an unchanged xray process-timeout test on the first combined run; focused rerun and full `./internal/xray` race rerun passed) |
| ARM64 static build (`CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0`, `-trimpath -buildvcs=false -ldflags "-s -w"`) | WSL Ubuntu | Pass; ELF 64-bit ARM aarch64 statically linked, stripped |
| `node --check logs.js` | Windows host | Pass |
| `node tools/luci/check-logs.js` | Windows host | Pass (menu, ACL, sources, errors, stale, wrapping) |
| `node tools/luci/check-artifacts.js` | Windows host | Pass (5 views/menu routes, read-only logs ACL) |
| `node tools/luci/test-artifacts.js` | Windows host | `RESULT pass=5 fail=0` |
| `node tools/luci/check-rpc-errors.js`, `check-ui-hygiene.js` | Windows host | Pass |
| `sh -n tools/test-lifecycle.sh tools/build-test.sh tools/lib/common.sh tools/test-logrotate.sh` | Windows host and WSL | Pass |
| `sh tools/test-package-prerm.sh` | WSL Ubuntu | `PASS=70 FAIL=0` |
| `sh tools/test-lifecycle.sh` | WSL Ubuntu, commit `6e31a39` | `RESULT pass=443 fail=0 blocked=1` |
| `sh tools/test-logrotate.sh` | WSL Ubuntu | `PASS=46 FAIL=0 BLOCKED=0` |
| `sh tools/test-build-guard.sh` | WSL Ubuntu | `PASS=78 FAIL=0 BLOCKED=1` |
| `git diff --check` | Windows host | Pass |

The single lifecycle blocked row is the pre-existing symlinked-crontab case
when the test platform cannot create the test symlink; it is not a code
failure. The build-guard blocked row is the positive pinned-Xray control when
`XRAY_BIN` is not supplied to that test; the actual pinned SDK build below used
the pinned binary.

### 3.2 SDK/package evidence (WSL Ubuntu, commit `6e31a39`)

- `tools/build-test.sh` with
  `XRAY_BIN=/home/user/work/task78-work/build/openwrt-arm64/xray` produced the
  Test Build layout; Xray 30,015,648 bytes SHA-256
  `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`.
- SDK: `openwrt-sdk-25.12.6-mediatek-filogic_gcc-14.3.0_musl.Linux-x86_64`;
  `make package/vpnmanager/compile V=s` produced
  `bin/packages/aarch64_cortex-a53/base/vpnmanager-0.2.0-r3.apk`
  (15,682,491 bytes, SHA-256
  `933202ad167dc5555d1f7ce08fb8870e88aeef6a4aa5a2ef4557ba2f8c8b176b`).
- `apk adbdump`: `name: vpnmanager`, `version: 0.2.0-r3`, `arch:
  aarch64_cortex-a53`, `license: MIT`, `depends: libc, logrotate,
  !xray-core`, `paths: 25 items` with five view files under
  `www/luci-static/resources/view/vpnmanager/` (`logs.js` 0644, 12,013 bytes;
  `overview.js`, `profiles.js`, `server.js`, `subscriptions.js`), `vpnmand`
  0755 (12,583,072 bytes, hash
  `0f8ffdc35caf0ed65287a66f01bcd754dac4e0722758e4fc287cc89e2cb2102a`),
  `/usr/bin/xray` 0755 (30,015,648 bytes, hash
  `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`),
  `/etc/logrotate.d/vpnmanager` 0644 and no `vpmtestctl`.
- Both packaged binaries are static ARM aarch64 ELFs; `readelf -d` reported no
  `NEEDED` entries.

### 3.3 Failed checks and corrections

- First lifecycle run (`e56be25`) failed two assertions: `--all` after ordinary
  removal is correctly refused with exit 6 because ordinary removal deletes the
  Test Build manifest while runtime data remains. The test was corrected in
  `6e31a39` to reinstall before testing `--all`; rerun passed
  `443/0/1`.
- The static `set_rotation` check in `tools/test-logrotate.sh` initially
  matched the new API test literal; it was scoped to production source
  (`--exclude="*_test.go"`), preserving the intent that no production UI/API
  contains or grants `set_rotation`.
- The first combined `-race` invocation hit the unchanged xray process test
  `TestStopReportsTimeoutAndEscalatesToKill` under parallel load; focused and
  full `./internal/xray` race reruns passed with no code change to that
  process code.

### 3.4 Blocked / not run (host-only stage; superseded by §7 for the authorized follow-up)

- **BLOCKED — owner authorization required:** all AX3000T target checks:
  actual application file logging, LuCI Logs page/backend in a real browser,
  real `crond` logrotate, retrieval during/after rotation, real rpcd ACL,
  M-10 routing with representative domains, package install/upgrade/remove/
  reinstall. Prepared as `analysis/141` T-09…T-14 and `analysis/23` scenarios
  158–161.
- **BLOCKED / not run:** real authenticated browser or `ubusd`/rpcd end-to-end
  UI check; the LucI test runs in the repository's Node sandbox with RPC stubs.
  Real `apk` transaction/hooks on a router and real `crond` were not run.
- **NOT RUN:** Windows `cmd/vpnmand` tests are not a Linux runtime proof; they
  fail on the Windows host baseline due to missing kernel `flock` support, so
  full daemon tests were run under WSL Linux. No router command was executed.

## 4. Documentation and traceability

Updated `analysis/00`, `06`, `10`, `11`, `12` §2/§3.5/§3.10/§8, `13`
§4.3/§8.1, `14` Task 146 note, `17` REQ-136/REQ-137 and Task 146 traceability,
`23` W-15/T-09/scenarios 158–161, `52` §7.2/§9.6/§11.4, `71` §8.1/Appendix A.1/
Appendices G–H, `141` C-15 and §2.2, Task 144 completion/audit reports
(correction notes superseding the old M-10 open state), `ROADMAP.md` and
`packaging/vpnmanager/README.md`. `analysis/06` is marked historical and links
to current logging contracts.

## 5. Remaining risks and accepted limitations

- `/var` maps to `/tmp` (RAM) on standard OpenWrt; application and Xray logs
  are lost on reboot by design (approved Q-4). Actual flash/RAM behavior and
  rotation while running on AX3000T remain W-15 and unmeasured.
- `copytruncate` can lose records written between copy and truncate; this is
  accepted and documented. A failed write/open does not stop the daemon by
  design; diagnostics stay in stderr/system logging.
- `logs.tail` returns bounded recent lines; lines longer than the byte window
  can be absent/truncated by design. Underscore inside labels remains accepted
  for compatibility with existing internal names; boundary labels still start
  and end alphanumeric.
- No target execution was authorized; all target verification remains
  blocked. Phase 4 is not accepted and is not merged into `main`.

## 6. Target validation cases

Prepared in `analysis/141` §2.2 (T-09 application file logging; T-10 Logs API
bounds/redaction/ACL; T-11 LuCI Logs page states; T-12 real `crond` rotation and
retrieval during/after; T-13 M-10 routing; T-14 package install/upgrade/remove/
reinstall with Logs integration) and `analysis/23` scenarios 158–161. Every
target row was **BLOCKED — owner authorization required** at the host-only
stage. The authorized Task 146 follow-up below supersedes that target status.

## 7. Task 146 follow-up — UI DOM correction, build provenance and target execution (16.12.2026)

### 7.1 UI defects fixed on `work`

- **Minor (source-switch timestamp):** after a successful refresh of one source,
a failed switch to another source kept the previous `lastSuccess` and could show
a stale refresh timestamp. `luci/htdocs/luci-static/resources/view/vpnmanager/logs.js`
now clears `state.lastSuccess` when the source changes; the regression test in
`tools/luci/check-logs.js` fails on the old view and passes on the fix. Commit
`8460b951ae1e05290080a7d05ea110ef3fc5f222`.
- **Major (real LuCI DOM):** the Logs page set `logEl.attrs.style = ...`. In a
real LuCI DOM the `<pre>` element has no `attrs` object, so the page threw a
TypeError in the browser. The fix assigns `logEl.style.cssText` instead and
keeps the bounded wrapping styles. The shared LuCI sandbox now exposes a
read-only `attrs.style` and rejects writes to it, matching the browser failure;
the regression test fails against the old code. Commit
`daf0d214326399ab75e66774603e6dc9e4384ef3` (final HEAD for the target build).

### 7.2 Final artifact provenance (resolved)

The final Test Build was rebuilt from `daf0d21` with the pinned Xray binary:

- `BUILD_ID=20261216T133625Z-daf0d21`, `VERSION=0.2.0-lifecycle`,
  `SOURCE_COMMIT=daf0d214326399ab75e66774603e6dc9e4384ef3`,
  `BUILT_AT=2026-12-16T13:36:28Z`.
- `build_sha256=4420280fd3856b41873defc1f373f54663ff6097c5e2117c7daf693b0356ff86`,
  14 files. `BUILD` file SHA-256
  `c8acad35aa26538668e7fc250fe5728ec4480db6d85e8c3529b321698f154427`; install
  manifest SHA-256
  `889b4a6b9e6cfc4d8319b81faa95397d8994385ed32978d8870a6acfae0787ca`
  (installed manifest `build_sha256` matched).
- Payload hashes: `vpnmand`
  `f2aca43451fa84bd8a229d28d52faa88713c3aa8f08f4da1dbc45d1139e2cf5d`; `xray`
  `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`;
  `vpmtestctl`
  `e44930bc430de9c423dbf76ecda8b2b90e4caca69cc219ffd741c4f434b63ae8`;
  `logs.js`
  `b0fbd26047b25029647809fa6a29fed5e85f9a6925e26e14325357771060d389`.
- SDK APK rebuilt at `daf0d21`: 15,682,493 bytes, SHA-256
  `7c4d37a4d12da75c716816b4907b06a808dd418fa37a68011a6adaa854fa4dd6`;
  `vpnmanager 0.2.0-r3`, `aarch64_cortex-a53`, depends
  `libc, logrotate, !xray-core`, 25 path records, `logs.js` present, no
  `vpmtestctl`. The APK was not installed on the router.
- **Earlier artifact discrepancy:** the host-only report recorded SDK APK
  `933202ad167dc5555d1f7ce08fb8870e88aeef6a4aa5a2ef4557ba2f8c8b176b`
  (15,682,491 bytes at `6e31a39`) and an intermediate SDK APK
  `75ec2b68...` at `85c282e`; the intermediate Test Build at `8460b95` had
  `build_sha256=b78036343625f64fa78c257b675def8848093889c11262fe2fb8e4c472142f4b`.
  Those are historical pre-follow-up artifacts, not the final target build.
  The final installed artifact is the `daf0d21` build above.

### 7.3 Authorized target execution on AX3000T

The router was used only after the owner's explicit follow-up authorization.
`logrotate 3.22.0-r1` was installed with `apk add logrotate` (related
dependencies `libattr 2.5.2-r3`, `libacl 2.3.2-r2`, `libpopt0 1.19-r1`); this is
the required T-12 dependency. No other packages were added.

**Final installed state:** Test Build `20261216T133625Z-daf0d21` is installed
(`/etc/vpnmanager-test/manifest.json` status `installed`, 0600 root in 0700
root dir), 14 payload files verified against manifest SHA-256/mode/owner;
`vpnmand` is running (final PID observed `31407`), Xray is stopped, autostart is
absent, 13 `vpnmanager*` ubus objects are registered, and `/etc/crontabs/root`
contains exactly the marked logrotate line (0600 root). `/etc/vpnmanager` is
0700 with restored `profiles.json` (SHA-256
`89139879c5e75d3662b6daf8b0e345db5856e0a4ac998d59aa39b8efa47bdb60`, 775 bytes)
and `settings.json`; `/var/log/vpnmanager` is 0755, `vpnmanager.log` is 0600
with startup entries, and both Xray logs are clean empty 0600 files.

| Case | Result | Evidence and limitations |
|---|---|---|
| T-09 / scenario 161 (logging part) | **PASS** | Application log exists at `0600` in directory `0755`; `logread` receives the same daemon lines; startup/shutdown events are written. Controlled open-failure test: service stopped, log path replaced by a 0700 directory, service started; `vpnmand` stayed up (PID 19541), 13 ubus objects stayed available, one warning `application log file is not available; using system logging only` was logged through system logging, and `logs.list` reported app log `available:false` while Xray logs stayed available. Path restored and normal start recreated the file. Write-failure injection was left to host tests to avoid risking router stability. |
| T-10 / scenario 158 | **PASS** | `target_api.js` on the final build: 41 assertions passed — three fixed sources and metadata, default 20 and 20/50/100 line tails, bounds rejections `10/0/101/-5`, invalid sources/traversal refused, exactly `list`/`tail`/`get_rotation` exposed and `set_rotation` unsupported, missing/invalid/ungranted SID and method-level grant denials, empty/missing/symlink/directory source cases, `token=***`/`uuid=***` masking, bounded concurrent reads (max 335 ms), and rotation threshold 1 MB. |
| T-11 / scenario 159 | **PASS** | Real Chrome session against HTTP 200 LuCI on the final build: three sources, 20/50/100, manual refresh only, missing/empty/stale/rotation-error states, source-switch failure cleared old entries and timestamp, 100/50 line limits, 5000-character line wrapping and 420 px narrow view without horizontal overflow, no raw secret/UUID, only the refresh control, read-only RPCs; `pageErrors=0`, console errors were only the intentional failure cases. This run found and verified the fix for the Major `attrs.style` DOM defect above. Screenshots: `logs-source-switch-error.png`, `logs-empty-state.png`, `logs-long-narrow.png`, `logs-stale-state.png`, `logs-final.png`. |
| T-12 | **PASS with documented limitations** | Marked command `/usr/sbin/logrotate /etc/logrotate.d/vpnmanager` under the installed config and standard `crond`. `crond` executed a temporary unrelated cron line (removed after the test), and the line plus the VPN Manager marker were preserved exactly once after rotation. Controlled logs >1 MB each (final pass: 1,343,152 / 1,258,000 / 1,241,000 bytes) rotated to `.1.gz` files that passed `gzip -t` and had matching uncompressed sizes; active files were truncated to 0 and kept the same inodes; `vpnmand` PID remained `19641`; Xray was not running by design, so its PID check is **N/A**. Fifteen API tail calls issued during rotation stayed successful and bounded (max 233 ms); status recorded current timestamps; `get_rotation.last_run` changed from `2026-12-15T16:54:39Z` to `2026-12-16T16:55:20Z`; a SIGHUP probe logged to the truncated active application log through the same inode without restart and the API read the new line. **First-run semantics:** with `/var/lib/logrotate.status` absent, the first invocation initializes state and `daily` skips rotation until the next day; the test simulated the next daily run by dating prior state entries to `2026-12-15`, then invoked the exact marked command. Test status/log artifacts were removed before final reinstall. |
| T-13 / scenario 160 | **PARTIAL — routing BLOCKED** | Target profile API accepted mixed-case `domain`/`suffix` and leading-dot `suffix`, preserved stored mixed case, rejected 13 invalid cases (trailing dot, `full:`/`domain:` prefixes, leading dot on `domain`, wildcard, space, leading underscore, empty labels, bare dot, `keyword` type) with `VM_ERR_VALIDATION`, and restored `profiles.json` byte-for-byte. Generated config at `daf0d21` contained `full:Example.ORG`, `domain:Example.NET`, `domain:MixedCase.Example`, `full:Exact.Sub.Example`; target `/usr/bin/xray run -test -config` (Xray 26.11.9) reported `Configuration OK`, exit 0. Real routing/access checks for representative domains are **BLOCKED**: no test server/harness was available and enabling VPN would require network/firewall changes outside the authorized window. |
| T-14 / scenario 161 (lifecycle part) | **PARTIAL — Test Build PASS; APK lifecycle NOT RUN** | Manifest and 14 files verified; repeated install reported no changes and kept PID/data; ordinary removal removed payload, manifest, service and owned cron line, removed ubus objects, and preserved `/etc/vpnmanager` data byte-for-byte and `/var/log/vpnmanager` active files/archives; reinstall of final build succeeded, service was manually started (installer intentionally does not start it or enable autostart), 13 ubus objects returned, cron marker is single and logs are clean. Manifestless `--all` behavior: fail-closed exit 6 with roots present; clean state with all roots absent returns 0 (`чистое состояние: удалять нечего`); no manifestless deletion extension was added. Production APK install/upgrade/remove/reinstall on the router was **NOT RUN / BLOCKED** (SDK inspection only). |

Additional checks: Build manifest validation helper passed; all 14 payload files matched installed manifest
SHA-256/mode/owner; config hashes unchanged (`/etc/config/network`
`bbe52b60...`, `firewall` `552ad5f7...`, `wireless` `74437a31...`,
`dhcp` `024d98b7...`, `uhttpd` `139afe79...`); WAN stayed `178.66.70.101`
via `95.55.24.1`; default route and LAN route unchanged; router uptime rose
from `381380.01` to `387643.02` without reboot (boot time unchanged);
memory 76,436 kB used of 239,024 kB, load ~0.10; gateway ping 0% loss, DNS
resolution works, static `logs.js` returned HTTP 200, `/cgi-bin/luci/` returned
authentication-gated HTTP 403. Test temporary paths
`/tmp/vpm146-followup`, `/tmp/vpm146-tools`, `/tmp/vpm146-debug-line` and
`/tmp/luci-test.html` were removed; `/tmp/vpmtools` was left untouched.

Target failures were harness/setup issues, not product defects: the first
API rerun assumed browser-reset log line counts; the first rotation invocation
hit standard missing-state `daily` behavior; earlier rotation/lifecycle
harness assertions expected the wrong JSON keys/modes and were corrected before
the recorded PASS runs.

### 7.4 Follow-up decision

Authorized target checks T-09, T-10 and T-11 pass; T-12 passes for the
application log and both Xray log files with the stated Xray-process/daily-state
limitations; T-13 is PARTIAL because real traffic routing is BLOCKED; T-14 is
PARTIAL because production APK lifecycle is NOT RUN. The final Test Build is
installed and `vpnmand` is running with Xray stopped; interface/firewall/DNS
configuration is unchanged; no reboot or WAN changes were made. Phase 4 is
still not accepted and `main` is unchanged.

## 8. Task 146 follow-up — UI timestamp formatting and router timezone (17.12.2026)

### 8.1 Scope and implementation

All user-visible VPN Manager timestamps now use one format:
`DD.MM.YYYY HH:mm:ss UTC±H[:MM]` (or `UTC` when the offset is zero).

The shared LuCI helper is
`luci/htdocs/luci-static/resources/view/vpnmanager/datetime.js`. It is a LuCI
`baseclass` module (the real loader rejects a plain object) and exposes
`resolveZone`, `load` and `format`.

- **Timezone source:** native `luci.getTimezones` (`rpc.declare`, empty-key
  `expect`). The helper accepts only the single entry with `active: true` and a
  valid IANA zone name. On AX3000T this is `Europe/Moscow` (`MSK-3`, UTC+3).
- **Fallback:** if the RPC is denied or fails, if there is no single active
  entry, or if the zone is invalid/unformattable, the helper returns `UTC` and
  displays an explicit `UTC` suffix. It never uses browser time or a hardcoded
  offset.
- **Offsets/DST:** `Intl.DateTimeFormat` with the explicit router zone and
  `hourCycle: 'h23'`; the offset is computed for the specific instant, so
  positive, negative, fractional offsets and DST transitions are correct.
- **Invalid values:** missing, empty, non-date, non-finite, out-of-range and
  year 0 values render `—`; Unix epoch zero remains a valid timestamp.

UI locations changed:

| View | User-visible timestamp | Source field |
|---|---|---|
| Logs | source metadata `изменение` | `logs.list.mtime` (Unix seconds × 1000) |
| Logs | rotation `Последний запуск` | `logs.get_rotation.last_run` |
| Logs | `Последнее успешное обновление` | browser load/refresh time, formatted in router zone |
| Logs | stale warning `Последнее успешное обновление` | last successful load time, formatted in router zone |
| Overview | `Наблюдение за состоянием` | `status.observed_at` |
| Subscriptions | `Обновлено` | `subscriptions.list.updated_at` |

`profiles.js` and `server.js` have no user-visible timestamps and were not
changed. Raw log lines in all three Logs sources are rendered unchanged;
inside Xray `access.log`/`error.log` timestamps are never parsed or reformatted.
API payloads, stored timestamps, log-file contents and protocol timestamps are
unchanged; no Go/API code was modified.

ACL: all three groups in `luci/acl.d/luci-app-vpnmanager.json` grant read-only
`"luci": ["getTimezones"]`. No UCI or file permission was added.

Build/test integration: `tools/build-test.sh`, `tools/lib/common.sh`,
`tools/test-lifecycle.sh`, `tools/luci/check-artifacts.js` and the LuCI sandbox
now include the helper; `check-artifacts.js` distinguishes view files from the
helper and requires the helper to return a `baseclass` constructor.

### 8.2 Tests and commits

- `6980be9b7a3487add5775b8435f62d85a8c9c74a` — initial formatter, view
  updates, ACL/build integration and focused tests.
- `277cdd74df8395d9b6e965646a54749843c3cd74` — corrects the real-browser
  Major: `datetime.js` now returns `baseclass.extend({...})`; the shared
  sandbox rejects a non-constructor factory like LuCI does, and
  `check-artifacts.js` guards the helper. This is the final code commit for the
  installed Test Build.

Focused tests added/updated:

- `tools/luci/check-datetime.js`: standard conversion; router vs browser
  timezone; positive/negative/fractional offsets; DST transitions; UTC fallback;
  invalid/missing/out-of-range/year 0; all affected views; raw Xray lines
  byte-for-byte unchanged; child process with `TZ=America/Los_Angeles`.
- `tools/luci/check-logs.js`: Logs metadata/rotation/refresh/stale in router
  timezone, UTC fallback, invalid metadata, raw app/access/error lines unchanged,
  ACL `luci.getTimezones`.
- `tools/luci/check-artifacts.js` / `test-artifacts.js`: helper inventory,
  baseclass requirement, ACL permission in all three read groups.
- `tools/luci/rpc-sandbox.js`: local helper loading and LuCI-compatible
  constructor validation; `check-rpc-errors.js` injects the helper.

Local checks passed on the final code: `node --check` on all affected
JS/helper/test files; `check-datetime.js`, `check-logs.js`, `check-artifacts.js`,
`test-artifacts.js` (5/5), `check-rpc-contract.js`, `check-rpc-errors.js`,
`check-ui-hygiene.js`, `check-profile-state.js`, `check-profiles-assign.js`;
`sh -n` on modified scripts; `git diff --check`. The old-view regression proof
still fails on old `HEAD` views at the Logs metadata assertion.

### 8.3 Final Test Build provenance

Built in WSL2 from exact commit `277cdd7` with the pinned Xray binary:

- `BUILD_ID=20261217T040726Z-277cdd7`, `VERSION=0.2.0-lifecycle`,
  `SOURCE_COMMIT=277cdd74df8395d9b6e965646a54749843c3cd74`,
  `BUILT_AT=2026-12-17T04:07:28Z`.
- `build_sha256=5a6d2b5ac5b7b6a33b75fc37c5029c8932df982c66b108bdba9b21ea06daabc4`,
  15 payload files. `BUILD` SHA-256
  `3839e6a51dd2adc4a2bde0afe193f6393b5a572460734839f5cfada31e8869b2`; install
  manifest SHA-256
  `bf8677d1ab9c599fa07bc04b1f2c0827ed5cfdb70cc89495d1b46ece88505b12`.
- Payload hashes: `datetime.js`
  `9845895de72515d51e50b4cecfd36add1de9fb5d7a4cd98f682afa7ea1c69a63`; `logs.js`
  `d44ab97abb034fbf065f17ebfa4abd01c6eb498241573fc1d0b3c7c38f4b4c44`;
  `overview.js` `29234aee294160d7067f7c9fcabf5796b61b6f818729397d81d39ee6cc0cccff`;
  `subscriptions.js`
  `4de9b7eb4b1d7661a1875c4efdbf9459c02824a6b6d9b2854c9f2aced6445c69`; ACL
  `9ee201af0982c66d895e258f33920a84362b9a6e399d83c5646dbb12b042d3cf`;
  `vpnmand` `f2aca434...`; `xray` `1d2987a9...`; `vpmtestctl` `e44930bc...`.
- The production SDK APK was not rebuilt for this follow-up; the APK hashes in
  §7 are historical for `daf0d21` and were not installed.

### 8.4 AX3000T verification (real Chrome)

Preflight: router date `Thu Dec 17 07:10:21 MSK 2026` (`+0300`), `/etc/TZ`
`MSK-3`, UCI `zonename=Europe/Moscow`, `timezone=MSK-3`, and
`ubus call luci getTimezones` returned `Europe/Moscow` as the single
`active: true` zone. The Test Build was installed with the standard ordinary
remove/install scripts (data and logs preserved), `vpnmand` started manually
(PID `5978`), Xray remained stopped.

Real Chrome session through LuCI `http://192.168.1.1/cgi-bin/luci/admin/services/vpnmanager/logs`
(HTTP 200), with browser timezone overridden to `America/New_York`, and a
second page overridden to `Asia/Tokyo`:

| Check | Observed value |
|---|---|
| Logs app metadata `mtime` | API `1797480531` → displayed `17.12.2026 07:08:51 UTC+3` in both browser zones |
| Logs rotation `last_run` | API `2026-12-16T20:00:00Z` → displayed `16.12.2026 23:00:00 UTC+3` in both browser zones |
| Logs access/error metadata | `17.12.2026 07:10:25 UTC+3` and `16.12.2026 17:49:09 UTC+3` |
| Logs refresh timestamp | formatted `17.12.2026 07:10:31 UTC+3` (initial), `07:10:32` (error source), `07:10:36` (Tokyo load); no raw ISO in metadata |
| Logs stale notice | after controlled tail abort: `Показанные данные могут быть устаревшими. Последнее успешное обновление: 17.12.2026 07:10:32 UTC+3.` |
| Logs raw app lines | 20 lines matched `vpnmanager.logs.tail` byte-for-byte |
| Logs raw access lines | controlled 2-line file matched byte-for-byte, including a raw ISO-looking line; restored to the original empty file |
| Logs raw error lines | existing 128-byte file matched byte-for-byte and remained unchanged on the router |
| Overview `Наблюдение за состоянием` | API `2026-12-17T04:08:51Z` → `17.12.2026 07:08:51 UTC+3` in both browser zones |
| Subscriptions page | HTTP 200, empty stored list (`Подписок нет.`); no live `updated_at` row exists; formatting covered by host view tests |
| Browser errors | `pageErrors=0`, console errors `0` |

The rotation-display test initialized `/var/lib/logrotate.status` with a
standard `/usr/sbin/logrotate /etc/logrotate.d/vpnmanager` run (`2026-12-16-20:0:0`
for the three files; log files were below 1 MB and not rotated). The test status
file was removed after verification to restore preflight. Note the pre-existing
API representation: the status file recorded `20:00` MSK, while
`vpnmanager.logs.get_rotation` returned `2026-12-16T20:00:00Z`; the UI formats
that API value as UTC per contract, displaying `23:00:00 UTC+3`. API time
handling was intentionally not changed in this task.

Final router state: manifest `build_id=20261217T040726Z-277cdd7`, status
`installed`, 15 files verified by the installer; `vpnmand` running (PID `5978`),
Xray stopped; `vpnmanager.log` 7205 bytes, `access.log` 0 bytes, `error.log`
128 bytes unchanged; config/data hashes identical to preflight (`network
bbe52b60...`, `firewall 552ad5f7...`, `wireless 74437a31...`, `dhcp 024d98b7...`,
`uhttpd 139afe79...`, `profiles 89139879...`, other `/etc/vpnmanager` files
unchanged). Own temporary paths `/tmp/vpm-date-src` and `/tmp/vpm-date-tools`
were removed; `/tmp/vpmtools` was preserved. No reboot, WAN/firewall/Wi-Fi/DNS
change or new daemon/timer/dependency was made.

### 8.5 Decision and remaining limitations

UI timestamp formatting PASSES for the authorized AX3000T scope. The real
browser run found and verified the fix for the Major baseclass-loader defect;
all focused/local checks pass and the final Test Build is installed.

Residual limitations:
- live Subscriptions `updated_at` was not exercised on AX3000T because stored
  subscriptions are empty; host view tests cover it and Overview provided the
  second live timestamp;
- the existing `get_rotation.last_run` API time representation (daemon
  `time.Local` vs router MSK) is unchanged by explicit task constraint; the UI
  displays the API value correctly as UTC converted to router time;
- production APK lifecycle remains **NOT RUN / BLOCKED**; real M-10 traffic
  routing remains **BLOCKED**; Phase 4 remains not accepted and `main` is
  unchanged.

## 9. Corrective task — logrotate `last_run` timezone conversion (17.12.2026)

### 9.1 Root cause

`logrotate` records status timestamps as router-local wall clock in
`/var/lib/logrotate.status`, because it uses libc and OpenWrt's effective
`/etc/TZ`. On the AX3000T preflight: router date `Thu Dec 17 07:29:03 MSK 2026`
(`+0300`); `/etc/TZ -> /tmp/TZ` contains `MSK-3`; UCI `system.@system[0]` has
`timezone='MSK-3'` and `zonename='Europe/Moscow'`; `/etc/localtime ->
/tmp/localtime` is dangling because `/usr/share/zoneinfo` is absent; `vpnmand`'s
environment has no `TZ`. Go's `time.Local` therefore resolves to UTC on the
target.

The old `internal/logs/logs.go` parsed the status wall clock with
`time.ParseInLocation("2006-1-2-15:4:5", fields[1], time.Local)` and serialized
it as RFC 3339. A local `20:00` status value became `2026-12-16T20:00:00Z`
(an incorrect instant) and LuCI correctly displayed it as `23:00:00 UTC+3`. The
defect was in the API-side conversion, not in the UI formatter. At the same
time, `vpnmand` could not use `time.LoadLocation("Europe/Moscow")` as a
portable target workaround without zoneinfo, and `time.LoadLocation` rejects the
POSIX `MSK-3` string itself; the platform-native effective timezone is
OpenWrt's `/etc/TZ`.

### 9.2 Corrected conversion semantics

- New `internal/logs/tz.go` reads a bounded (512-byte) `/etc/TZ` each rotation
  query and parses the OpenWrt POSIX TZ string, including fixed and fractional
  offsets, optional DST name/offset and `M`/`J`/`N` transition rules.
- Status-file wall-clock fields are converted to the actual instant and
  serialized as unchanged RFC 3339 with the explicit offset; local `20:00` under
  `MSK-3` is `2026-12-16T20:00:00+03:00` (17:00Z). DST transitions use the
  standard/dst offsets in effect on the requested date.
- Missing, invalid and unparseable status entries are skipped exactly as before;
  missing status file still returns the fixed threshold with no `last_run`.
- Missing, oversized or malformed `/etc/TZ` keeps the previous `time.Local`
  fallback behavior. No `Europe/Moscow`, UTC+3, fixed offset, browser timezone,
  dependency, daemon, timer or timezone manager is hardcoded or added.
- API schema, RFC 3339 contract, LuCI `datetime.js`/views, logrotate schedule,
  policy and file format, and raw application/Xray logs are unchanged.

### 9.3 Implementation and tests

Code commit `19da809ae17168a924558ceca761dc4a715b7dac` on `work`:

- `internal/logs/tz.go` — POSIX TZ parser and wall-time-to-instant conversion.
- `internal/logs/logs.go` — optional `Options.TimezoneFile` (default `/etc/TZ`)
  and status timestamp conversion.
- `internal/logs/tz_test.go` — RFC 3339 instant/offset check, same wall time
  under `MSK-3` and `EST5` (and fractional `IST-5:30`), DST on both sides of
  spring/autumn transitions for `CET-1CEST,M3.5.0,M10.5.0/3` with optional
  comparison against IANA `Europe/Berlin`, invalid/missing status entries and
  missing/invalid timezone fallback, parser acceptance/rejection.
- `internal/api/logs_test.go` — API `get_rotation` returns
  `2026-12-16T20:00:00+03:00` for router-local status `20:00`.
- `tools/luci/check-datetime.js` and `tools/luci/check-logs.js` — existing LuCI
  formatter parses the API RFC 3339 offset value and renders
  `16.12.2026 20:00:00 UTC+3`, not `23:00:00`.

Local/WSL checks passed: focused Go and API tests, full `go test ./...` on WSL
(all packages), `go vet` on `internal/logs`/`internal/api`, `node
check-datetime.js`, `node check-logs.js`, `gofmt` and `git diff --check`.

### 9.4 Final Test Build provenance

Built in WSL2 from exact commit `19da809`:

- `BUILD_ID=20261217T042831Z-19da809`, `VERSION=0.2.0-lifecycle`,
  `SOURCE_COMMIT=19da809ae17168a924558ceca761dc4a715b7dac`,
  `BUILT_AT=2026-12-17T04:28:33Z`.
- `build_sha256=91869242c67cd8619c88bf022c9a7905466f4f8d9ecd5f1357d2d550ccdabb6b`,
  15 payload files. `BUILD` SHA-256
  `21965febec3d0ff0f93891aad283dda21a092c7c78e7757449f9b1010bdf5db3`; install
  manifest SHA-256
  `7935cdf2d0474ba55b8013e7459fa300531c00a62c9a22e4285e92c972c6589e`.
- Payload hashes: `vpnmand`
  `228ab1a04d1b4ae747f30240c48d48dd34de7b3507c661a57d99676b4e6e44a4`;
  `xray` `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca`;
  `vpmtestctl` `e44930bc430de9c423dbf76ecda8b2b90e4caca69cc219ffd741c4f434b63ae8`.

### 9.5 AX3000T verification

Preflight: router date `Thu Dec 17 07:29:03 MSK 2026`, `/etc/TZ` `MSK-3`, UCI
`zonename=Europe/Moscow`, `/etc/localtime` dangling, `/var/lib/logrotate.status`
absent; config/data hashes recorded. The previous Test Build was removed
ordinarily (data and logs preserved) and `20261217T042831Z-19da809` installed
with the standard installer; `vpnmand` was started manually (PID `8766`), Xray
remained stopped, and manifest hashes matched.

Controlled status-file contents:

```text
logrotate state -- version 2
"/var/log/vpnmanager/vpnmanager.log" 2026-12-16-20:0:0
"/var/log/vpnmanager/xray/access.log" 2026-12-16-20:0:0
"/var/log/vpnmanager/xray/error.log" 2026-12-16-20:0:0
```

- Actual API call through rpcd/ubus JSON-RPC (authenticated read session):
  `{"threshold_mb":1,"last_run":"2026-12-16T20:00:00+03:00"}`. (An
  unauthenticated local ubus CLI call correctly returned `VM_ERR_FORBIDDEN`.)
- Real Chrome against the installed Logs page, with browser timezone overridden
  to `America/New_York`: title `OpenWrt | Логи`; rendered line
  `Порог ротации: 1 МБ на каждый из трёх файлов; ротация выполняется logrotate по расписанию. Последний запуск: 16.12.2026 20:00:00 UTC+3.`
  `23:00:00` was absent; screenshot reviewed.
- Test status file removed to restore preflight; temporary `/tmp/vpm19-src` and
  `/tmp/vpm19-tools` removed; `/tmp/vpmtools` preserved; config/data hashes
  identical to preflight; no reboot or WAN/Wi-Fi/firewall/DNS change.

Final router state: manifest build `20261217T042831Z-19da809` `installed`
(`build_sha256` above), `vpnmand` running (PID `8766`), Xray stopped, 13
objects registered, temporary paths removed. Production APK lifecycle and
M-10 real traffic routing remain outside this corrective task; Phase 4 is
not accepted and `main` is unchanged. This section supersedes the
`get_rotation.last_run` limitation recorded in §8.4–§8.5; the earlier
observations remain historical.

## 10. Task 148 follow-up — real M-10 traffic routing on AX3000T (17.12.2026)

The Task 146 T-13 BLOCKED state for real M-10 routing is superseded. Task 148
used the owner-imported subscription `sub_6ab25742` server
`srv_3f780010a56f` (VLESS TCP REALITY) and two temporary product-API profiles
for `cloudflare.com` (`domain` and `suffix`, `global_proxy:false`) to generate
`full:`/`domain:` rules with an explicit DIRECT catch-all. Test-only loopback
SOCKS copies (balancer `fallbackTag` `blackhole`, Task 119 method) ran under
`vpmtestctl serve`; real HTTPS trace requests proved exact apex -> VPN and
subdomains/lookalike -> DIRECT, and suffix apex plus `www`/`blog` subdomains ->
VPN with lookalike -> DIRECT. VPN egress `45.136.116.241` (`LT`) differed from
DIRECT `178.66.70.101` (`RU`), and the access log named the selected outbound
or `direct` for every request. A missing destination failed without
instability and recovery succeeded. All persistent hashes matched baseline
after cleanup; no code changes or reboot. See `analysis/148` and
`analysis/149`. Phase 4 remains not accepted; `main` is unchanged.
