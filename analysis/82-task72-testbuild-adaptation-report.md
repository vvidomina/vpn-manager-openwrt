# Task No. 72 (continuation) — Test Build adaptation to current `main` and Task 79

**Date:** 07.12.2026. Branch: `task-72-testbuild-adapt`. Base: `995ceceeeecf9c72be1b6d0e27750aa2bbf16817`
(`main` after the Task 79 merge). Source of the existing implementation:
`task-72-lifecycle-implementation` at `9d94e26c51e9c8de7633e484a42db1b925ff3d0b` (read only; not merged,
rebased or reset).

**Document status.** This is an implementation report. It records what was reused, adapted, added and
checked. It is not a normative document and it does not change any approved decision, contract,
requirement or scenario. E-05 was **not** executed and is **not** declared ready: every result below is a
host result.

## 1. Purpose and boundary

The task continued the parked Task 72 implementation instead of rewriting it. The existing Test Build,
install, removal and lifecycle tooling was inspected, the parts that still fit the current `main` were
kept, and only the parts that genuinely did not fit were changed. No second installer, remover, manifest
tool or harness was created.

Not done, by boundary: no router access, no commands on the router, no installation on the router, no UCI,
firewall, nftables, route, DNS or interface change, no reboot, no E-05 run, no WSL2/Windows/Hyper-V/Happ
change, no product launch path `Build → Validate → Apply`. B-2 (there is still no product call of
`ProcessManager.Start()`) was not addressed.

## 2. Reused components of Task 72

| Component | Verdict |
|---|---|
| `tools/test-install.sh` | Reused unchanged. Strict BUILD/manifest/SHA verification, staging, atomic install, `installing`/`installed`/`partial-install` manifest states, refusal of payload under `/etc/vpnmanager`, `/tmp/vpnmanager`, `/var/log/vpnmanager` already matched the current contract. |
| `tools/test-remove.sh` | Reused unchanged. Six cleanup roots, `--all`/`--confirm-delete-data`, symlink and APK-ownership checks, `partial-remove` handling already matched the current contract. |
| `tools/test-lifecycle.sh` | Reused unchanged; it now passes again because its `files/lib/upgrade/keep.d/vpnmanager` input was restored (see §4). |
| `tools/lib/common.sh` | Reused unchanged. `VPNM_TEST_ROOT` isolation, `safe_abs_path`, `remove_tree`, `lock_is_free` (a probe only, never the operation) and the `VPNM_TEST_*` mocks are still correct. |
| `internal/testmanifest` | Reused unchanged, including its tests. Its strict parser is independent of Task 79 and needed no adaptation. |
| `cmd/vpmtestctl` (manifest commands) | Reused unchanged in behaviour; the binary was extended, not replaced (§5). |
| `packaging/vpnmanager/{Makefile,README.md}` | Reused unchanged. They describe APK requirements and are not executed by the Test Build. |
| `files/lib/upgrade/keep.d/vpnmanager` | Restored; it was present in Task 72 and missing from `main` while both `build-test.sh` and `test-lifecycle.sh` require it. |
| `internal/xray` (Task 72) | **Not imported.** It uses the pre-Task 79 API (`ProcessConfig`, `Component{Manager, Enabled}`); `main` already has the real `ProcessManager` with `ProcessOptions` and the single launcher. Importing it would have put a second, superseded launcher on top of Task 79. |
| `internal/storage` (Task 72) | **Not imported.** The `main` version is newer (Task 72 is −760/+176 lines against it); keeping `main` is the safe choice. |
| `internal/paths` (Task 72) | **Not imported.** It was unused by any reused component and contained `XrayConfig = "/etc/vpnmanager/xray/config.json"`, a path that contradicts the current layout and the prohibition on a project-owned Xray config directory. |

## 3. Incompatibilities found against current `main`

1. **Xray lifecycle.** Task 72 launches Xray through its own manager. `main` (Task 79) owns the single
   launcher, `flock(2)` singleton with descriptor inheritance across `execve`, `/proc` identity checks and
   `DEGRADED/ENGINE_DOWN` (D-16). The Task 72 manager was therefore dropped, and the harness was written
   against the exported Task 79 API so that no behaviour is imitated.
2. **Missing `files/lib/upgrade/keep.d/vpnmanager`.** `main` never received it, but the Task 72 Test Build
   and lifecycle test both copy it. Restored with the Task 72 content (`/etc/vpnmanager/`).
3. **`cmd/vpmtestctl` was manifest-only.** It implemented `validate-manifest|get|files|dirs|set-status|set-file-state`
   and nothing of the §7 harness contract (`serve`, `once`, `cycle`, `lockprobe`, `--version`, exit codes
   0/2/3/4/5). Extending this binary was chosen over creating a second one, so the repository keeps one
   test harness.
4. **`build-test.sh` divergences from `analysis/76` §13.** It built without `-ldflags "-s -w"`, did not
   inject the version into `vpnmand`, recorded only `BUILD_ID/VERSION/SOURCE_COMMIT/BUILT_AT`, and did not
   guard the layout against symlinks or against drift between `root/` and `install-manifest.txt`.
5. **Line endings.** The imported Task 72 scripts and Go files were committed with CRLF, which breaks
   `sh` on the Linux host. They were normalised to LF; the repository stores LF.
6. **Permissions are not recordable on the Windows drive.** A build under `/mnt/c` (WSL2 9p) made
   `chmod` a no-op while still producing a manifest, which then claimed `0644` for executables. The
   layout is not a Test Build in that case, so `build-test.sh` now refuses it (exit 8) instead of
   recording a false mode.
7. **Strict `BUILD` parser rejected the build metadata.** `test-install.sh` refuses unknown `BUILD` keys,
   so the extended `BUILD` (target platform) was rejected with exit 3. The installer now accepts the three
   optional keys `GOOS`, `GOARCH`, `CGO_ENABLED`, validates their values, and still accepts an older
   `BUILD` without them. `LD_FLAGS` was not added to `BUILD`: its value contains a space, which the
   installer's value rule forbids, and stripping is observable from the artifacts themselves.
8. **Contract document location.** `analysis/80-e05-target-integration-test-plan.md` §7, which defines the
   harness contract, is **not** in `main`; it exists only on `task-80-e05-test-plan` and
   `task-81-e05-readiness`. It was read from that branch as reference (read-only); nothing from Task 80 or
   Task 81 was merged.

## 4. Changed and new files

| File | Change |
|---|---|
| `tools/build-test.sh` | `-ldflags "-s -w"`, `-X main.Version=<VERSION>` for `vpnmand`, extended `BUILD` (`GOOS`, `GOARCH`, `CGO_ENABLED=0`, `LD_FLAGS`), symlink guard, `root/`↔`install-manifest.txt` equality check, xray size/SHA-256 echo when `XRAY_BIN` is supplied, and a permission check that refuses a layout built on a filesystem where `chmod` is a no-op. |
| `cmd/vpmtestctl/main.go` | Added the harness commands on the real `xray.ProcessManager`; manifest commands kept with their existing output and exit codes. |
| `cmd/vpmtestctl/lockprobe_unix.go` | New. Independent non-blocking `flock(2)` probe (`syscall.Flock`, `LOCK_EX|LOCK_NB`), separate from the manager's lock. |
| `cmd/vpmtestctl/lockprobe_other.go` | New. Off unix the probe reports that it is unavailable instead of simulating it. |
| `tools/test-install.sh` | Accepts and validates the optional `BUILD` keys `GOOS`, `GOARCH`, `CGO_ENABLED`; all existing checks preserved. |
| `tools/test-harness.sh` | New. Host test of the harness against the real manager with a stub `xray`; isolated temporary root. |
| `files/lib/upgrade/keep.d/vpnmanager` | New (restored from Task 72): `/etc/vpnmanager/`. |
| `internal/paths/paths.go` | Removed from the working tree (never committed on this branch). |
| Imported Task 72 files | `tools/test-install.sh`, `tools/test-remove.sh`, `tools/test-lifecycle.sh`, `tools/lib/common.sh`, `internal/testmanifest/*`, `packaging/vpnmanager/*` — content unchanged, line endings normalised. |

No file outside `tools/`, `cmd/vpmtestctl/`, `internal/testmanifest/`, `internal/paths/`,
`packaging/vpnmanager/`, `files/lib/upgrade/keep.d/` and the documents named in §8 was touched.

## 5. Harness conformance to the §7 contract

The harness is the existing `vpmtestctl` binary. It uses the exported `ProcessManager` API unchanged and
does not reimplement the launcher, the lock, `/proc` inspection or cleanup.

| §7 requirement | Implementation |
|---|---|
| `serve --binary --config --runtime-dir --lock --pid --startup-wait --stop-timeout --state` | Implemented. Starts the manager, writes state (`running`, `pid`, `started_at`, plus the published `state`), waits for `SIGTERM`/`SIGINT`, then `Stop`. `OnExit` is wired to `core.Degrade` exactly as in `cmd/vpnmand/main.go` and appends one JSON line per exit event with `pid`, `code`, `unexpected`. |
| `once <same options>` | Implemented. Start, prints the returned `Status` as JSON, `Stop`, reports the stop error, exits. |
| `cycle <same options> --count N` | Implemented. N start/stop cycles, one `cycle <n> pid <pid>` line each, final `residue <n>` count of `.xray-*.json` and the PID file. |
| `lockprobe --lock PATH [--hold DURATION]` | Implemented. Exits 0 only when the non-blocking exclusive `flock` succeeded; `--hold` keeps it for the given duration (`--hold 3s`; Go duration syntax). |
| `--version` | Implemented. Prints `vpmtestctl <version>` and exits 0. |
| Exit codes | 0 success, 2 usage, 3 start refused or failed, 4 stop failed or timed out, 5 identity unresolved (`VM_ERR_INTERNAL` that could not inspect identity). |
| `/proc` inspection failure (E05-L-08, E05-L-10) | Not reachable from the harness: the manager's `/proc` root and inspector are package-internal test hooks. As §7 states, those cases need the cross-compiled `internal/xray` test binary; the harness adds no production hook. |
| Build | Built by `tools/build-test.sh` for `linux/arm64`, `CGO_ENABLED=0`, `-trimpath -buildvcs=false`, stripped. Its SHA-256 is recorded in §7. |

The harness test also confirms the semantics that the §7 contract implies but does not restate: while a
managed Xray is alive the lock is held at kernel level (an independent `flock` fails), and a second `Start`
is refused with `VM_ERR_CONFLICT` — the manager is not imitated or bypassed.

## 6. Checks and actual results

All commands were run on the host: Git Bash for Git, WSL2 Ubuntu 24.04 (Linux `x86_64`, Go 1.27.4) for
everything that needs unix semantics. Nothing was executed on the router.

| Check | Command | Result |
|---|---|---|
| Shell syntax | `sh -n` on `tools/build-test.sh`, `test-install.sh`, `test-remove.sh`, `test-lifecycle.sh`, `test-harness.sh`, `lib/common.sh`, `files/init.d/vpnmanager` | 7/7 ok |
| Build | `go build ./...` | exit 0 |
| Vet | `go vet ./...` | exit 0 |
| Unit and integration tests | `go test ./...` | all packages ok (18 packages, including `internal/xray` 5.4 s) |
| Race | `go test -race ./internal/xray ./internal/core ./internal/testmanifest` | ok |
| Formatting | `gofmt -l` on the new and changed Go files | clean for `cmd/vpmtestctl`, `internal/testmanifest` (pre-existing CRLF files outside this change are unchanged) |
| Test Build | `tools/build-test.sh` (`GOARCH=arm64`) on a Linux filesystem | exit 0; modes 0755/0644 as intended |
| Permission guard | `tools/build-test.sh` with `OUT` on `/mnt/c` | refused with exit 8; no manifest written |
| Real layout install | `tools/test-install.sh` with `VPNM_TEST_SRC` pointing at the real Test Build | exit 0; installed modes 0755 for `vpnmand` and the init script, 0644 for data files |
| Repeat install and removal | second `test-install.sh`, then `test-remove.sh` | repeat exit 0 (no changes); removal exit 0 and a foreign `user.json` under `/etc/vpnmanager` was preserved |
| Reproducibility | second build compared with `cmp` | byte-identical for both binaries |
| Install/remove lifecycle | `tools/test-lifecycle.sh` | `RESULT pass=143 fail=0 blocked=0` |
| Harness | `tools/test-harness.sh` | `PASS=28 FAIL=0 BLOCKED=1` |

Harness scenarios actually exercised (each on the real `ProcessManager`): `--version`; free-lock probe;
`once` start/stop with `STOPPED` state, no residue and no PID file; three `cycle` runs with three distinct
PIDs and `residue 0`; probe against a held lock (non-zero) and after release (0); a live managed Xray
holding the kernel lock with a second `Start` refused as `VM_ERR_CONFLICT` (exit 3); `serve` writing
`running`, stopping on `SIGTERM` with exit 0 and leaving no residue; and `serve` with a child that exits
unexpectedly — one `child-exit` event with `unexpected:true`, no restart, published
`DEGRADED/ENGINE_DOWN`.

The lifecycle test covers, in an isolated root, dry-run, basic install, repeat install, partial install and
recovery, resumption of a partial removal, orphan refusal with data and manifest preserved, retry after
refusal, and absence of all six roots at the end. It does not touch `/etc` or `/var`.

`BLOCKED` in the harness run: the "foreign Xray process" case needs the real `/proc` and the router kernel;
it is not reproducible on a host whose stub never matches a foreign executable.

## 7. ARM64 Test Build artifacts

`BUILD_ID=20261207T003732Z-995cece`, `VERSION=0.2.0-lifecycle`, `SOURCE_COMMIT=995ceceeeecf9c72be1b6d0e27750aa2bbf16817`,
`GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`, `LD_FLAGS=-s -w`.

| Artifact | Size (bytes) | SHA-256 |
|---|---|---|
| `build/test/root/usr/sbin/vpnmand` | 3 473 568 | `09931cbcc7c7f89fa3ec2dd4c43a9aa98d90444b6a4e6f6738f37df74642d4e6` |
| `build/test/root/usr/libexec/vpnmanager/vpmtestctl` | 3 211 424 | `192ce0f671fd23705c6bccaa6cc427f505bf6727918d61180b562466ae9a0697` |

`file` reports `ELF 64-bit LSB executable, ARM aarch64, statically linked`. A rebuild produced
byte-identical binaries (same SHA-256). The layout was built on the Linux filesystem because `/mnt/c`
cannot record unix permissions; the resulting manifest records `0755` for `vpnmand`, `vpmtestctl` and the
init script, and `0644` for the six data files (9 entries in total).

No `/usr/bin/xray` is present in this layout because `XRAY_BIN` was not supplied; the Test Build therefore
has no pinned Xray binary and no Xray SHA-256. B-7 stays open until a build is made with the Task 78
artifact and its SHA-256 is recorded.

## 8. Documentation changed

- `analysis/82-task72-testbuild-adaptation-report.md` — this report.
- `analysis/71-lifecycle-scripts-spec.md` — Appendix D implementation note (the normative §1–§8 text is
  unchanged; the appendix records where the implementation lives and what was corrected in the build
  script).
- `analysis/00-README.md` — task status entry.
- `ROADMAP.md` — Phase 8 status paragraph.

`analysis/52-runtime-integration-plan.md` was **not** changed: no applied contract changed. The harness is
test tooling that uses the existing `ProcessManager` contract as-is, and the lock, ownership, D-16 and
cleanup semantics remain exactly as Task 79 implemented them.

## 9. Not closed, residual risks and blockers

| Item | Status |
|---|---|
| E-05 on the target router | Not executed. Host results do not open the gate. |
| B-2: product call of `ProcessManager.Start()` | Still absent; separate architectural task, out of scope here. |
| B-7: pinned Xray binary in the Test Build | Not built with `XRAY_BIN`; no Xray SHA-256 yet. |
| Foreign Xray process and inspection failure | Host-`BLOCKED`; needs real `/proc` and the `internal/xray` test binary of §7. |
| Install/remove on OpenWrt (BusyBox `ash`, `stat`, `opkg`/`apk` ownership) | Only verified under the host's `sh` with mocked APK ownership. |
| Modes on a Windows-mounted filesystem | `chmod` is a no-op on WSL2 9p (`/mnt/c`); the Test Build and its manifest must be produced on a Linux filesystem, and the script now enforces this. |
| Removal of files modified after installation | The scripts report and preserve them rather than restoring them; SHA-256 is an integrity check, not a backup. Restoring content by hash is not provided and is not claimed. |
| Symlinked or unexpected objects in payload roots | Refused/reported by the scripts and covered by the lifecycle test, but not verified on the target filesystem. |

## 10. Status vocabulary

Reused and adapted tooling: `implemented` and `verified in test environment` (host only). ARM64 Test Build:
`build passed`. The harness: `implemented`, `verified in test environment` (host, against the real manager
with a stub Xray). Nothing here is `verified on target router`. The Phase 8 exit gate is not met, and no
gate in `analysis/23` is satisfied by this report.
