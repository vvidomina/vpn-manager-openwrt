# Task No. 72 (continuation) — Test Build adaptation to current `main` and Task 79

**Date:** 07.12.2026. Branch: `task-72-testbuild-adapt`. Base: `995ceceeeecf9c72be1b6d0e27750aa2bbf16817`
(`main` after the Task 79 merge). Source of the existing implementation:
`task-72-lifecycle-implementation` at `9d94e26c51e9c8de7633e484a42db1b925ff3d0b` (read only; not merged,
rebased or reset).

**Document status.** This is an implementation report. It records what was reused, adapted, added and
checked. It is not a normative document and it does not change any approved decision, contract,
requirement or scenario. E-05 was **not** executed and is **not** declared ready: every result below is a
host result. No packaging or APK lifecycle behaviour was verified on the router.

## 1. Purpose and boundary

The task continued the parked Task 72 implementation instead of rewriting it. The existing Test Build,
install, removal and lifecycle tooling was inspected, the parts that still fit the current `main` were
kept, and only the parts that genuinely did not fit were changed. No second installer, remover, manifest
tool, cleanup path or harness was created.

Not done, by boundary: no router access, no commands on the router, no installation on the router, no UCI,
firewall, nftables, route, DNS or interface change, no reboot, no E-05 run, no WSL2/Windows/Hyper-V/Happ
change, no product launch path `Build → Validate → Apply`. B-2 (there is still no product call of
`ProcessManager.Start()`) was not addressed.

## 2. Provenance of the files

The four categories are kept apart because they carry different confidence. "Present in `main`" means the
file already existed at `995cece` and was not touched by this task.

### 2.1 Already present in `main` (unchanged by this task)

| File | Note |
|---|---|
| `tools/xray/*` | Task 78 tooling; not part of the Test Build workflow. |
| `files/init.d/vpnmanager` | Shipped by the Test Build as-is. |
| `files/usr/share/vpnmanager/defaults/settings.json` | Shipped as-is. |
| `luci/acl.d/luci-app-vpnmanager.json`, `luci/menu.d/luci-app-vpnmanager.json` | Shipped as-is. |
| `luci/ucode/controller.uc`, `luci/htdocs/luci-static/resources/view/vpnmanager/overview.js` | Shipped as-is. |
| `internal/xray`, `internal/storage`, `internal/core` | Task 79 implementations, used as a dependency only. |

### 2.2 Imported from Task 72 without content changes

| File | Note |
|---|---|
| `tools/test-lifecycle.sh` | Imported with the Task 72 test body; sections 7 and 8 (allowlist and symlink-parent refusals) were appended later (§5.3, §5.4) — the pre-existing 143 checks are untouched. |
| `internal/testmanifest/manifest.go` | **Absent from `main`.** Imported from Task 72, content unchanged; still the strict parser. |
| `internal/testmanifest/manifest_test.go` | **Absent from `main`.** Imported from Task 72, content unchanged. |
| `packaging/vpnmanager/Makefile` | **Absent from `main`.** Imported from Task 72, content unchanged. |
| `packaging/vpnmanager/README.md` | **Absent from `main`.** Imported from Task 72, content unchanged. |

`packaging/vpnmanager/*` is documentation and APK metadata: the Test Build does not execute it, and nothing
in it was exercised on a router. Its presence here only restores the packaging description that `main` had
lost.

### 2.3 Imported from Task 72 and then modified

| File | Modification |
|---|---|
| `tools/test-install.sh` | Optional `BUILD` keys `GOOS`/`GOARCH`/`CGO_ENABLED` accepted and validated; strict source→target allowlist, per-entry mode check, parent-symlink check, unsupported-file-type check and unexpected-directory check added (§5). |
| `tools/test-remove.sh` | Manifest entries are now checked against the same source→target allowlist before any deletion (§5.4). |
| `tools/lib/common.sh` | Added `testbuild_target_for`, `testbuild_mode_for`, `testbuild_sources`, `testbuild_parents_safe`. `VPNM_TEST_ROOT`, `safe_abs_path`, `remove_tree`, `lock_is_free` unchanged. |
| `cmd/vpmtestctl/main.go` | Extended with the §7 harness commands; the manifest subcommands keep their output and exit codes. |

### 2.4 Newly created

| File | Purpose |
|---|---|
| `cmd/vpmtestctl/lockprobe_unix.go` | Independent non-blocking `flock(2)` probe (`syscall.Flock`, `LOCK_EX\|LOCK_NB`). |
| `cmd/vpmtestctl/lockprobe_other.go` | Off unix: reports the probe as unavailable instead of simulating it. |
| `tools/test-harness.sh` | Host test of the §7 harness contract on the real `ProcessManager` with a stub `xray`. |
| `tools/test-build-guard.sh` | Host test: dangerous `OUT` values cannot delete or modify anything outside the build area. |
| `files/lib/upgrade/keep.d/vpnmanager` | `/etc/vpnmanager/`; `main` had lost it while the Test Build and the lifecycle test require it. |
| `analysis/82-…` (this report), Appendix D of `analysis/71…`, entry in `analysis/00-README.md`, status in `ROADMAP.md` | Documentation. |

Line endings of the imported shell and Go files were normalised to LF (`git` stores LF); `.gitattributes`
pins `*.sh` and `files/init.d/*` to LF so a Windows checkout cannot break `sh` on the Linux host.

## 3. Incompatibilities found against current `main`

1. **Xray lifecycle.** Task 72 launches Xray through its own manager. `main` (Task 79) owns the single
   launcher, the `flock(2)` singleton with descriptor inheritance across `execve`, the `/proc` identity
   checks and `DEGRADED/ENGINE_DOWN` (D-16). The Task 72 manager was therefore not imported, and the
   harness was written against the exported Task 79 API so that no behaviour is imitated.
2. **Missing `files/lib/upgrade/keep.d/vpnmanager`.** Restored with the Task 72 content.
3. **`cmd/vpmtestctl` was manifest-only.** It implemented
   `validate-manifest|get|files|dirs|set-status|set-file-state` and nothing of the §7 contract. The
   existing binary was extended rather than duplicated.
4. **`build-test.sh` divergences from `analysis/76` §13.** No `-ldflags "-s -w"`, no version injection,
   no platform fields in `BUILD`, no symlink guard, no `root/`↔manifest equality check.
5. **Line endings.** The imported files were committed with CRLF, which breaks `sh` on the Linux host.
6. **Permissions are not recordable on the Windows drive.** A build under `/mnt/c` (WSL2 9p) made `chmod` a
   no-op while still producing a manifest claiming `0644` for executables. The layout is not a Test Build
   in that case, so the script refuses it (exit 8).
7. **Strict `BUILD` parser rejected the build metadata.** `test-install.sh` refuses unknown `BUILD` keys, so
   the extended `BUILD` was rejected. The installer now accepts the three optional keys and still accepts an
   older `BUILD` without them. `LD_FLAGS` is deliberately **not** written to `BUILD`: its value contains a
   space, which the installer's value rule forbids, and stripping is observable from the artifacts.
8. **Contract document location.** `analysis/80` §7 exists only on `task-80-e05-test-plan` and
   `task-81-e05-readiness`. It was read there as reference (read-only); nothing was merged.

## 4. Corrective follow-up — CRITICAL-1: safe build output cleanup

`tools/build-test.sh` used to run `rm -rf "$OUT"` with `OUT` taken from the environment. `OUT` is not a
trusted value, so the cleanup target is now derived and validated before anything is removed.

### 4.1 What the validation does

`resolve_out` runs before the compiler is even looked for, so a rejected `OUT` cannot touch the disk:

1. **Unset versus empty.** `"${OUT+x}"` distinguishes an unset variable (default `build/test`) from an empty
   one. An empty value is rejected; it is not silently replaced by the default.
2. **Lexical normalisation without the filesystem.** The value is made absolute against the repository, split
   on `/`, and `''`/`.` dropped while `..` pops one component. `..` therefore cannot escape `/`.
3. **Name checks.** Trailing slashes are stripped, then `/`, `.`, `..`, an empty name, a newline and the glob
   metacharacters `*`, `?`, `[`, `]` are rejected. The component split additionally runs under `set -f`, so
   the lexical pass cannot expand a pattern into file names even if a metacharacter ever reached it.
4. **Physical resolution of the nearest existing ancestor.** The loop walks up until an existing directory is
   found and resolves *that* with `cd -P`. Symlinks in the parent chain are therefore expanded, so a link
   cannot redirect the target; no directory is created to find this out, so a rejection leaves no trace.
5. **Symlink refusal on every existing component** of the resulting path.
6. **Strict area boundary.** The target must be a *strict descendant* (component boundary, not a string
   prefix) of exactly one permitted area: `$ROOT_DIR/build` or `${TMPDIR:-/tmp}/vpm-testbuild`. The area
   itself, its ancestors and `/` are all rejected.
7. **Filesystem object checks immediately before deletion**: the target must be a real directory (`-d` and
   not `-L`), must not equal the area, and the boundary is re-checked against the stored area. Only then
   `rm -rf -- "$OUT"`.

Any ambiguity is `exit 9` with the reason on stderr, and nothing has been deleted or created. The default
workflow (`OUT` unset → `build/test`) is unchanged. Temporary builds remain supported, now under a dedicated
area: `OUT=$TMPDIR/vpm-testbuild/<name>` instead of any path under `$TMPDIR`. That narrowing is deliberate.

### 4.2 Negative tests — `tools/test-build-guard.sh`

`PASS=61 FAIL=0 BLOCKED=0`. Every case creates its sentinels in a fresh temporary directory outside both
permitted areas, and all rejected values must exit 9 with a message:

| Rejected `OUT` | Reason |
|---|---|
| `""` | empty value |
| `.`, `..` | not a directory name |
| `/` | filesystem root |
| `<repo>`, `<repo>/` | repository root |
| `<repo>/build` | the area itself, not a descendant |
| `build/..`, `build/../..` | leaves the area after normalisation |
| `<tmp>/sentinel`, `<tmp>/sentinel/`, `<tmp>/sentinel/nested/deep` | absolute path outside the areas |
| `${TMPDIR}/vpm-testbuild` | the temporary area itself |
| `${TMPDIR}/vpm-testbuild/../sentinel` | traversal out of the area |
| `build/` + literal newline + `test` | newline in the path |
| `build/*`, `build/?`, `build/[ab]` | glob metacharacters in a component |
| `*` | glob metacharacter as the whole value |
| `<tmp>/sentinel/*` | glob metacharacter outside the areas |
| `build/guard-link` (symlink to an outside directory) | target is a symlink |
| `build/guard-link/sub` | symlinked parent component |
| `build/guard-dir/out` (parent symlink to an outside directory) | physical parent is outside the areas |

What the test asserts after the rejections, comparing a recursive SHA-256/readlink listing taken before:

- the four external sentinel files (`keep-a`, `keep-b`, `keep-c`, `control`) still exist with identical
  content;
- no directory was created outside the area (`<tmp>/out` absent);
- the symlink probes are still present (a refusal never cleaned anything up);
- the repository listing is unchanged, and no directory with a literal `*`, `?` or `[ab]` name was created
  under the build area (the value is rejected, never expanded and never used as a name).

Positive control in the same run: `OUT=${TMPDIR}/vpm-testbuild/guard-ok` builds with `exit 0`, produces
`root/usr/sbin/vpnmand` and an `install-manifest.txt` containing the allowlisted target.

## 5. Corrective follow-up — CRITICAL-2: installation target allowlist

Generic absolute-path syntax plus a short denylist is not a restriction. Both `test-install.sh` and
`test-remove.sh` now consult one table in `tools/lib/common.sh` and treat manifest paths as untrusted input.

### 5.1 The mapping

`testbuild_target_for <source>` is the only source of truth. It is derived from what
`tools/build-test.sh` actually lays out:

| Source (under `root/`) | Target on the device | Mode |
|---|---|---|
| `usr/bin/xray` | `/usr/bin/xray` | 0755 |
| `usr/sbin/vpnmand` | `/usr/sbin/vpnmand` | 0755 |
| `usr/libexec/vpnmanager/vpmtestctl` | `/usr/libexec/vpnmanager/vpmtestctl` | 0755 |
| `etc/init.d/vpnmanager` | `/etc/init.d/vpnmanager` | 0755 |
| `usr/share/vpnmanager/defaults/settings.json` | `/usr/share/vpnmanager/defaults/settings.json` | 0644 |
| `lib/upgrade/keep.d/vpnmanager` | `/lib/upgrade/keep.d/vpnmanager` | 0644 |
| `usr/share/rpcd/acl.d/luci-app-vpnmanager.json` | `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json` | 0644 |
| `usr/share/luci/menu.d/luci-app-vpnmanager.json` | `/usr/share/luci/menu.d/luci-app-vpnmanager.json` | 0644 |
| `usr/share/ucode/luci/controller/vpnmanager.uc` | `/usr/share/ucode/luci/controller/vpnmanager.uc` | 0644 |
| `www/luci-static/resources/view/vpnmanager/overview.js` | `/www/luci-static/resources/view/vpnmanager/overview.js` | 0644 |

`testbuild_sources` exposes the same ten sources so the directory check can use them, and
`testbuild_mode_for` supplies the expected mode.

### 5.2 Enforcement in the installer

For every manifest line, in order and before any filesystem change:

1. `safe_abs_path` and `safe_rel_path` (syntax; `..`, `//`, trailing `/`, `|`, newline);
2. the source must have an entry in the table — an unknown source is `fail 3`;
3. the target must be **exactly** the mapped target, not merely absolute — `/bin/sh` with a valid source is
   `fail 3`;
4. the recorded mode must equal the layout mode (`0777` is `fail 3`);
5. UID/GID must be `0:0`, the SHA must be 64 hex digits;
6. the source file must be a regular file with a matching SHA-256.

After all lines are parsed, still before any change:

7. duplicate targets and duplicate sources are `fail 3`;
8. every directory in `root/` must be an ancestor of a manifest source **or** of one of the ten allowlisted
   sources, so an empty optional `usr/bin/` is acceptable while `root/opt/` is `fail 3`;
9. `root/` may contain only regular files and directories — a fifo, socket or device is `fail 3`;
10. every **existing parent component** of every target is checked with `-L`; a symlink anywhere in the chain
    is `fail 4` before any directory is created.

The denylist of payload paths under `/etc/vpnmanager`, `/tmp/vpnmanager` and `/var/log/vpnmanager` was
removed because the allowlist subsumes it: none of those paths is reachable.

Pre-existing behaviour is preserved, not weakened: a target that exists without a manifest is `fail 4` and is
never overwritten; `installing`/`installed`/`partial-install` recovery still requires a matching SHA; the
staging directory, atomic `mv`, `sync`, mode and ownership checks are untouched.

### 5.3 Enforcement in the remover

`test-remove.sh` applies the same source→target check to every manifest entry before computing the payload
plan (`fail 6` on a mismatch). Removal is therefore not a way to make a tampered manifest delete an arbitrary
file.

Removal additionally refuses a symlink in any existing parent component of a payload target:

- **preflight** — `testbuild_parents_safe` runs for every manifest entry while the payload plan is built,
  before the service is stopped and before the first `rm`. A symlinked parent is `fail 4`, so no payload file
  and no application data is touched;
- **after service stop, before the first deletion** — in `--all` mode, once `stop_test_service` and the
  following orphan check have run, every target in the prepared payload plan is revalidated again, still
  before the manifest status becomes `removing` and before any application data, log, runtime, staging or
  payload file is deleted. A symlinked or unverifiable parent is `fail 4`, so the run aborts with the manifest
  still `installed` and the filesystem untouched. This closes the window in which stopping the service could
  change a parent;
- **immediately before deletion** — the same check is repeated in the `--all` payload loop and in the ordinary
  removal loop, because a parent could have been replaced by a symlink after the preflight. `rm -f` is never
  allowed to resolve a link into a foreign directory.

Normal removal semantics are unchanged: a file whose SHA no longer matches, or that belongs to an APK, is
reported and preserved, and `--all` still refuses to run without confirmation.

### 5.4 Negative tests

Added as sections 7 and 8 of `tools/test-lifecycle.sh`, each in the isolated `VPNM_TEST_ROOT` with a
byte-for-byte snapshot comparison of the whole root before and after the rejected run:

| Case | Expected | Result |
|---|---|---|
| valid manifest, target rewritten to `/bin/sh` | `3` | PASS, root unchanged, `/bin/sh` not created |
| target with `..` traversal (`/usr/share/../etc/init.d/vpnmanager`) | `3` | PASS, root unchanged |
| duplicated target/source line | `3` | PASS, root unchanged |
| mode changed to `0777` | `3` | PASS, root unchanged |
| manifest entry for `opt/evil` (source outside the layout) | `3` | PASS, root unchanged |
| `root/opt/` directory not referenced by the manifest | `3` | PASS, root unchanged |
| fifo in `root/` | `3` | PASS, root unchanged |
| pre-existing `usr/sbin/vpnmand` without a manifest | `4` | PASS, file content preserved |
| symlinked parent (`usr/share/vpnmanager` → outside) | `4` | PASS, nothing written through the link |
| ordinary removal with a symlinked payload parent (`usr/sbin` → external dir) | `4` | PASS, external sentinel and directory unchanged, other payload and manifest untouched |
| `--all` with the same symlinked payload parent | `4` | PASS, sentinel, application data and manifest unchanged |
| `--all` where a payload parent is replaced by a symlink **during** service stop (`VPNM_TEST_STOP_HOOK` test hook) | `4` | PASS, manifest still `installed`, data/log/runtime sentinels, other payload files and external sentinel unchanged; the whole-root snapshot differs only at the hook's own path |

The duplicate case is rejected by the duplicate detection: the allowlist maps each source to exactly one
target, so two equal targets necessarily also duplicate a source. Both checks remain in place as defence in
depth.

## 6. Harness conformance to the §7 contract

The harness is the existing `vpmtestctl` binary. It uses the exported `ProcessManager` API unchanged and does
not reimplement the launcher, the lock, `/proc` inspection or cleanup.

| §7 requirement | Implementation |
|---|---|
| `serve --binary --config --runtime-dir --lock --pid --startup-wait --stop-timeout --state` | Starts the manager, writes state (`running`, `pid`, `started_at`, plus the published `state`), waits for `SIGTERM`/`SIGINT`, then `Stop`. `OnExit` is wired to `core.Degrade` exactly as in `cmd/vpnmand/main.go` and appends one JSON line per exit event (`pid`, `code`, `unexpected`). |
| `once <same options>` | Start, print the returned `Status` as JSON, `Stop`, report the stop error. |
| `cycle <same options> --count N` | N start/stop cycles, one `cycle <n> pid <pid>` line each, final `residue <n>` count. |
| `lockprobe --lock PATH [--hold DURATION]` | Exits 0 only when the non-blocking exclusive `flock` succeeded; `--hold` keeps it for the given Go duration (`--hold 3s`). |
| `--version` | Prints `vpmtestctl <version>`, exit 0. |
| Exit codes | 0 success, 2 usage, 3 start refused or failed, 4 stop failed or timed out, 5 identity unresolved. |
| `/proc` inspection failure (E05-L-08, E05-L-10) | Not reachable from the harness: the manager's `/proc` root and inspector are package-internal test hooks. Per §7 those cases need the cross-compiled `internal/xray` test binary; the harness adds no production hook. |

The harness test also confirms that while a managed Xray is alive the lock is held at kernel level (an
independent `flock` fails) and a second `Start` is refused with `VM_ERR_CONFLICT` — the manager is neither
imitated nor bypassed.

## 7. Checks and actual results

All commands ran on the host: Git Bash for Git, WSL2 Ubuntu 24.04 (Linux `x86_64`, Go 1.27.4) for everything
that needs unix semantics. Nothing was executed on the router.

| Check | Command | Result |
|---|---|---|
| Shell syntax | `sh -n` on `build-test.sh`, `test-install.sh`, `test-remove.sh`, `test-lifecycle.sh`, `test-harness.sh`, `test-build-guard.sh`, `lib/common.sh`, `files/init.d/vpnmanager` | 8/8 ok |
| Build | `go build ./...` | exit 0 |
| Vet | `go vet ./...` | exit 0 |
| Manifest tests | `go test ./internal/testmanifest/` | ok |
| Install/remove lifecycle | `tools/test-lifecycle.sh` | `RESULT pass=212 fail=0 blocked=0` |
| Harness | `tools/test-harness.sh` | `PASS=28 FAIL=0 BLOCKED=1` |
| `OUT` cleanup guard | `tools/test-build-guard.sh` | `PASS=61 FAIL=0 BLOCKED=0` |
| Real layout install → repeat → remove | `test-install.sh` ×2, `test-remove.sh`, 9-entry manifest | rc 0 / 0 / 0; modes 0755 for binaries and init, 0644 for data and LuCI files; a foreign `user.json` was preserved |
| Reproducibility | second ARM64 build, `cmp` | byte-identical for both binaries |
| Whitespace | `git diff --check` | clean |

**Lifecycle count changed from 143 to 212** (143 → 189 for the 71/72 follow-up, 189 → 212 for this one). The
additions are section 7 (allowlist rejections, snapshots and the preserved-content assertions), section 8
(symlinked payload parent for ordinary removal and for `--all`, with sentinel, payload, data and manifest
preservation checks) and section 9 (parent replaced **during** service stop: exit 4, unchanged manifest status,
state, data and log sentinels, other payload and external sentinel, plus a filtered whole-root snapshot
comparison whose only permitted difference is the hook's own mutation). No pre-existing check was removed,
skipped or weakened. **The `OUT` guard changed from 48 to 61** with the five glob values and three
name-not-created assertions. The harness count is unchanged at 28/0/1: the harness does not use `common.sh`
and no harness code was touched by this follow-up. No Go code changed in either follow-up; only the manifest
test package was re-run as a sanity check.

`BLOCKED` in the harness run remains the "foreign Xray process" case: it needs the real `/proc` and the router
kernel, and the host stub never matches a foreign executable.

## 8. ARM64 Test Build artifacts

`BUILD_ID=20261207T012613Z-844c665`, `VERSION=0.2.0-lifecycle`, `SOURCE_COMMIT=844c665b18decc9c5cbe88afe8a5ff972fb08626`,
`GOOS=linux`, `GOARCH=arm64`, `CGO_ENABLED=0`, `LD_FLAGS=-s -w`.

| Artifact | Size (bytes) | SHA-256 |
|---|---|---|
| `root/usr/sbin/vpnmand` | 3 473 568 | `09931cbcc7c7f89fa3ec2dd4c43a9aa98d90444b6a4e6f6738f37df74642d4e6` |
| `root/usr/libexec/vpnmanager/vpmtestctl` | 3 211 424 | `192ce0f671fd23705c6bccaa6cc427f505bf6727918d61180b562466ae9a0697` |

`file` reports `ELF 64-bit LSB executable, ARM aarch64, statically linked`. A rebuild produced
byte-identical binaries. The layout was built on the Linux filesystem under `$TMPDIR/vpm-testbuild/release`
because `/mnt/c` cannot record unix permissions. The 9-entry manifest was installed and removed successfully
against an isolated root, which exercises the allowlist for the LuCI targets as well.

No `/usr/bin/xray` is present because `XRAY_BIN` was not supplied: the Test Build has no pinned Xray binary
and no Xray SHA-256. B-7 stays open until a build is made with the Task 78 artifact.

## 9. Documentation changed

- `analysis/82-task72-testbuild-adaptation-report.md` — this report.
- `analysis/71-lifecycle-scripts-spec.md` — Appendix D updated (the normative §1–§8 text is unchanged).
- `analysis/00-README.md` — task status entry.
- `ROADMAP.md` — Phase 8 status paragraph.

`analysis/52-runtime-integration-plan.md` was **not** changed: no applied contract changed.

## 10. Not closed, residual risks and blockers

| Item | Status |
|---|---|
| E-05 on the target router | Not executed. Host results do not open the gate. |
| B-2: product call of `ProcessManager.Start()` | Still absent; separate architectural task, out of scope here. |
| B-7: pinned Xray binary in the Test Build | Not built with `XRAY_BIN`; no Xray SHA-256 yet. |
| Foreign Xray process and inspection failure | Host-`BLOCKED`; needs real `/proc` and the `internal/xray` test binary. |
| Install/remove on OpenWrt (BusyBox `ash`, `stat`, APK ownership) | Only verified under the host's `sh` with mocked APK ownership. APK lifecycle and `packaging/vpnmanager` were **not** verified on the router. |
| Modes on a Windows-mounted filesystem | `chmod` is a no-op on WSL2 9p (`/mnt/c`); the script refuses such a layout. |
| `OUT` guard | The permitted areas are fixed (`<repo>/build`, `$TMPDIR/vpm-testbuild`). A temporary build outside those areas is now refused by design. |
| Removal of files modified after installation | Reported and preserved, never restored. SHA-256 is an integrity check, not a backup. |
| Symlinked or unexpected objects in payload roots | Refused/reported by the scripts and covered by the lifecycle test, but not verified on the target filesystem. |
| Symlinked parent replaced after the removal preflight | Section 9 now exercises it deterministically at the stop→removal boundary through `VPNM_TEST_STOP_HOOK`, a test-only hook that exists solely under `VPNM_TEST_ROOT`. A race between that revalidation and the first `rm -f` remains defence in depth and is not reproduced; there is no production hook. |

## 11. Status vocabulary

Reused and adapted tooling: `implemented` and `verified in test environment` (host only). ARM64 Test Build:
`build passed`. The harness: `implemented`, `verified in test environment` (host, against the real manager
with a stub Xray). Nothing here is `verified on target router`. The Phase 8 exit gate is not met, and no gate
in `analysis/23` is satisfied by this report.

## 12. Independent audit (Task 83, 07.12.2026)

Audited commit: `bd9c5944b79dab8e5abce58584b1efe8829e5f8f`; base `main`
`995ceceeeecf9c72be1b6d0e27750aa2bbf16817`. This is a read-only audit of the branch against `main` plus a
full re-run of the host checks. No code defect was found and no code was changed by the audit.

| Area | Method | Result |
|---|---|---|
| Build output confinement | `tools/test-build-guard.sh` and a reading of `resolve_out` | 61 checks pass; `OUT` is refused with exit 9 for glob characters, symlinked components, the area itself, its ancestors, foreign areas and a filesystem without unix modes |
| Installer validation | Section 7 of `tools/test-lifecycle.sh`; `tools/test-install.sh` review | Allowlist, mode, ownership, file type, duplicate and unexpected-directory rejections pass; a symlinked parent is refused before any change |
| Removal ordering | Sections 5, 6, 8 and 9 of `tools/test-lifecycle.sh` | Preflight, service stop, orphan check, the plan-wide parent revalidation and the per-file checks run in that order; every refusal leaves the isolated root byte-identical |
| Test-only hooks | `tools/lib/common.sh`, `tools/test-install.sh` | Every hook that changes behaviour (`VPNM_TEST_ORPHAN`, `VPNM_TEST_LOCK_HELD`, `VPNM_TEST_ACTIVE`, `VPNM_TEST_APK_OWNED`/`UNKNOWN`, `VPNM_TEST_STOP_HOOK`) sits inside an `is_test_root` branch. `VPNM_TEST_SRC` and `VPNM_TEST_HELPER` only redirect input, are documented as test-only, and need root plus an explicitly set variable; an operator with root can already replace the script itself |
| Task 79 compatibility | `go build ./...`, `go vet ./...`, `go test ./internal/testmanifest/ ./internal/xray/ ./internal/storage/`, `tools/test-harness.sh` | build and vet exit 0, tests ok, harness `PASS=28 FAIL=0 BLOCKED=1`; `cmd/vpmtestctl` uses the merged `ProcessManager` API unchanged |
| Shell syntax | `sh -n` on the eight scripts | 8/8 ok |
| Lifecycle | `tools/test-lifecycle.sh` | `RESULT pass=212 fail=0 blocked=0` |
| Whitespace | `git diff --check` | clean |

One documentation inconsistency was found and corrected: `analysis/71` §5.3 proposes
`etc/logrotate.d/vpnmanager`, which the Test Build does not produce while W-15 is open. Appendix D now states
that the allowlist deliberately omits it and that adding the path requires adding the file to the build.

**Pinned ARM64 artifact, measured from `bd9c594` rather than copied from an earlier report:**

| Artifact | Size (bytes) | SHA-256 |
|---|---|---|
| `root/usr/sbin/vpnmand` | 3 473 568 | `09931cbcc7c7f89fa3ec2dd4c43a9aa98d90444b6a4e6f6738f37df74642d4e6` |
| `root/usr/libexec/vpnmanager/vpmtestctl` | 3 211 424 | `192ce0f671fd23705c6bccaa6cc427f505bf6727918d61180b562466ae9a0697` |

`BUILD_ID=20261207T140639Z-bd9c594`, `VERSION=0.2.0-lifecycle`, `GOOS=linux`, `GOARCH=arm64`,
`CGO_ENABLED=0`. Two consecutive builds were byte-identical for both binaries. The layout has nine manifest
entries because `XRAY_BIN` was not supplied; `usr/bin/xray` is the tenth allowlist target and stays optional.
`cmd/vpnmand` and `internal/**` are unchanged between `main` `995cece` and this commit, so this `vpnmand`
binary corresponds to the merged Task 79 source.

Not verified: OpenWrt/BusyBox/APK behaviour, the target filesystem, `/proc` on the device, and E-05 itself.
