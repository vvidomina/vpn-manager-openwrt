# Task 75 report — R3: Storage, persistent data and procd integration

Status: **implemented and host/Linux-verified; procd lifecycle verification BLOCKED; owner decision applied (`term_timeout 20`)**. This is R3 only, not release readiness.

> **Current-state note (Task 77, 2026-12-02).** This is a historical
> implementation report of Task 75 at base `dc6a6ec…`. E-05 remains BLOCKED:
> no procd/OpenWrt lifecycle test has been run, so `term_timeout 20` is
> configured but unproven. Build-contract changes made by Task 76
> (`CGO_ENABLED=0` on host and cross, `-s -w`, `go 1.27.4`) do not alter this
> report's evidence; they only supersede the commands it happened to use.

## 1. Base state and branch

| Item | Value |
|---|---|
| Base branch | `main` |
| Base HEAD (`origin/main`) | `dc6a6ec9bb97b8e657101076b8fda2baa43d4459` |
| Working branch | `task-75-storage-procd` |
| Remote branch | `origin/task-75-storage-procd` |
| Previous task branch `task-72-lifecycle-implementation` | `9d94e26c51e9c8de7633e484a42db1b925ff3d0b`, not modified |
| Ruleset `protect-task-72-branch` (28471973) | not modified, not queried |

The working tree was clean before the start. Task 72 was read only as a prototype reference; no commit was
cherry-picked or merged from it, and none of its out-of-R3 components (Xray Manager, Test Build scripts, APK
packaging) were included.

## 2. Implemented

### 2.1 Storage (`internal/storage`)

- `Store` confines every operation to its root; absolute paths, volume names, Windows drive prefixes, empty
  and dot components, and any `..` component are rejected (`VM_ERR_INVALID_ARGUMENT`).
- Directory creation walks the path component by component below the root and refuses symbolic links, so a
  write cannot leave the store through a link. The root itself must be a real directory.
- Managed directories are kept at their documented mode: an existing `/etc/vpnmanager` or `last-good` with a
  weaker mode is brought to `0700` instead of keeping it.
- Atomic write order: temporary file in the same directory -> write -> `chmod` -> `fsync(file)` -> `close` ->
  atomic publish -> `fsync(directory)`. A failure at any step removes the temporary file and preserves the
  previous file; a directory `fsync` failure is reported instead of being ignored.
- `WriteAtomicIfAbsent` publishes with an exclusive hard link, so a concurrent creator cannot overwrite a file
  that appeared in the meantime; the losing caller gets `created=false` and no error.
- Typed errors: disk full is `VM_ERR_NO_SPACE`, read-only/permission failures are `VM_ERR_FORBIDDEN`, missing
  files are `VM_ERR_NOT_FOUND`, everything else is `VM_ERR_STORAGE`.
- Reads refuse a final symbolic link (`O_NOFOLLOW` on Unix) and do not follow links.
- No recursive cleaning of persistent directories is implemented.

The filesystem seam (`fileOps`) is internal and used to inject controlled failures in tests; there is no
production fault-injection flag and no test-only code path in the production flow.

### 2.2 Settings model (`internal/config`)

The canonical U9 document (document 13 sections 4.1 and 11) is implemented: `schema_version`, `intent`,
`strategy`, `selection_mode`, `manual_server_id` (nullable), `direct_on_failure`,
`subscription.autoupdate.{enabled,interval_hours}`, `udp.allowlist`, `ui.show_advanced`, and the optional
`logs.level` (`debug|info|warning|error|none`, absent by default because the stock Xray level is the default).

- Unknown fields are rejected, so superseded fields (`monitor`, `recovery`, `udp.mode`, `dns.*`,
  `server_health`, `last_working_server`, `proxy_fallback`, `logs.rotate_size_mb`, the flat `udp_allowlist`
  and others) cannot return.
- Cross-field rules: `selection_mode=auto` requires `manual_server_id=null`; `manual` requires a non-empty id;
  `interval_hours` is 6, 12 or 24; UDP ranges are 1..65535 with `from <= to`.
- `Marshal` writes every supported field, including `manual_server_id: null` and `"allowlist": []`, so a
  read/write cycle cannot silently drop a supported field. A round-trip test asserts equality.

### 2.3 Defaults

`files/usr/share/vpnmanager/defaults/settings.json` is the packaged defaults document (installs to
`/usr/share/vpnmanager/defaults/settings.json`, mode `0644`, no secrets): `schema_version=1`,
`intent=disabled`, `strategy=random`, `selection_mode=auto`, `manual_server_id=null`,
`direct_on_failure=true`, autoupdate disabled with a 24-hour interval, empty UDP allowlist,
`show_advanced=false`.

Defaults are validated before use. Invalid defaults are refused and no empty or partial `settings.json` is
created.

### 2.4 Initialization and migration (`internal/bootstrap`)

`InitPersistent` creates `/etc/vpnmanager` (`0700`), `last-good/` and `backup/` (`0700`), then:

1. existing `settings.json` — parsed and validated, never overwritten; an invalid file is reported and left
   untouched;
2. otherwise existing legacy `config.json` — parsed leniently (unknown and superseded fields dropped, only
   `intent`, `strategy`, `direct_on_failure`, `udp_allowlist` mapped), copied to
   `backup/config.json.pre-migration` (`0600`) and verified byte-for-byte, converted, validated and published
   atomically with the exclusive create. The legacy file is never modified or deleted; a second run skips
   migration because `settings.json` already exists;
3. otherwise defaults are read, validated, canonicalised and published atomically.

`InitRuntime` creates `/tmp/vpnmanager` (`0700`) and `/tmp/vpnmanager/tx` (`0700`),
`/var/run/vpn-manager` (`0700`) and `/var/log/vpnmanager` (`0755`), then writes an initial
`runtime.json` marker (`{"state":"UNKNOWN","reason":"runtime initialized"}`) to prove the runtime directory
is writable. Any failure is returned; there is no fallback to `/var/lib/vpnmanager`, to the persistent root or
to another directory.

Not created, deliberately: `schema.json`, `subscriptions.json`, `servers.json`, `profiles.json`,
`assignments.json`, `devices.json`, `audit.jsonl`, `xray/config.json`. The R3 contract defines no data for
them, `schema.json` has no canonical document schema, and inventing empty structures would violate document 13
sections 2 and 9. Xray configuration belongs to the future Xray Manager (R5).

### 2.5 CLI and runtime (`cmd/vpnmand`)

- `-config` defaults to `/etc/vpnmanager/settings.json`; the persistent root is the directory of that file.
- `-runtime-dir` defaults to `/tmp/vpnmanager`.
- `-state-dir` and every use of `/var/lib/vpnmanager` are removed; passing `-state-dir` is now an unknown-flag
  error (exit code 2).
- The daemon publishes the computed `state.Snapshot` to `/tmp/vpnmanager/runtime.json` (`0600`) after start.
  A snapshot is a derived view: it can never be `ACTIVE` in this stage, and a restart recomputes the state
  from `settings.json` instead of trusting the previous file.
- Invalid settings or unavailable persistent storage keep the daemon reachable in diagnostic mode
  (`config=Invalid`, `DEGRADED`, `ready=false`) without activating anything.
- Unavailable runtime storage is reported as `RUNTIME_UNAVAILABLE`; `Core` publishes `DEGRADED`, reports
  `ready=false` and rejects operations (H-09). A new core option `WithRuntimeError` carries the reason.
- SIGHUP is still logged and ignored; reload remains a procd operation.

### 2.6 procd (`files/init.d/vpnmanager`)

- `USE_PROCD=1`, one `procd_open_instance`, foreground command
  `/usr/sbin/vpnmand -config /etc/vpnmanager/settings.json -runtime-dir /tmp/vpnmanager -log-level info`.
- `respawn 3600 5 5`, `stdout 1`, `stderr 1` and `procd_set_param file /etc/vpnmanager/settings.json` are
  preserved; reload restarts the instance only when the settings hash changed.
- The UCI reload trigger and `service_triggers` are removed; `/etc/config/vpnmanager` is never read or
  created; `files/vpnmanager.config` is deleted.
- The script prepares only the runtime, lock and log directories; the persistent tree and `settings.json`
  remain Storage's responsibility.
- `enable`/`disable` remain standard `rc.common` actions and do not change VPN intent.
- No second init script or procd instance exists; Xray is not started.

## 3. Paths and modes

| Path | Mode | Created by |
|---|---:|---|
| `/etc/vpnmanager/` | `0700` | Storage |
| `/etc/vpnmanager/settings.json` | `0600` | Storage |
| `/etc/vpnmanager/last-good/` | `0700` | Storage |
| `/etc/vpnmanager/backup/` | `0700` | Storage |
| `/usr/share/vpnmanager/defaults/settings.json` | `0644` | package |
| `/tmp/vpnmanager/` | `0700` | init script / Storage |
| `/tmp/vpnmanager/runtime.json` | `0600` | daemon |
| `/tmp/vpnmanager/tx/` | `0700` | init script / Storage |
| `/var/run/vpn-manager/` | `0700` | init script / Storage |
| `/var/log/vpnmanager/` | `0755` | init script / Storage |

`/var/lib/vpnmanager` is not used anywhere.

## 4. Verification

### 4.1 H-08 — Storage: PASS

Executed on the Windows host and repeated on Linux (WSL2 Ubuntu 24.04, Go 1.27.4), where POSIX modes,
permissions and symlinks are actually observable:

- atomic write and read; exact `0700`/`0600` modes on Linux; managed directories tightened to `0700`;
- previous file preserved and no temporary file left after injected failures at write, `chmod`, `fsync`,
  `close`, `rename`, and disk-full (`VM_ERR_NO_SPACE`) steps; directory `fsync` failure reported;
- read-only directory refused (`VM_ERR_FORBIDDEN`), read-only filesystem error mapped to `VM_ERR_FORBIDDEN`;
- path traversal, absolute paths, Windows drive prefixes and empty names rejected;
- symlink as root, as a final entry and as a path component refused; the external symlink target is not
  modified and no file is created outside the root;
- concurrent exclusive creation produces exactly one file and no corruption; repeated initialization does not
  change existing data;
- defaults are valid and contain no secrets.

### 4.2 H-09 — Runtime: PASS

- `/tmp/vpnmanager` and `tx/` are created with the documented modes (verified on Linux);
- `runtime.json` is written only inside the runtime directory and never modifies `settings.json` (byte
  comparison) and never creates it in the runtime directory;
- an unavailable runtime directory is refused; the daemon stays alive but reports `DEGRADED` and
  `ready=false`; no fallback directory is created (`VM_ERR_STORAGE`); no snapshot is written outside the
  runtime directory;
- the snapshot is never `ACTIVE`: with `intent=enabled` it is `STARTING`, with `intent=disabled` it is
  `DISABLED_BY_USER`;
- after a simulated reboot (runtime directory removed) the state is recomputed as `STARTING`, not taken from
  the previous snapshot.

### 4.3 Migration: PASS

All twelve required scenarios are covered by unit tests: only legacy, only settings, both files, invalid
legacy, invalid settings, missing defaults, invalid defaults, backup failure, publish failure, interrupted
migration followed by a repeat, repeated initialization after a successful migration, and legacy files with
unknown or superseded fields. In every scenario the previous user data is preserved: the legacy file is never
modified or deleted, the working file is never overwritten, and no partial document is published.

Note: scenario 8 ("no space for the backup") is exercised as a backup write failure at the target path; the
`VM_ERR_NO_SPACE` mapping itself is covered by the H-08 unit test with an injected disk-full error. A real
full filesystem was not produced.

### 4.4 E-05 — procd in container/emulation: BLOCKED

The environment provides neither `procd`, `ubusd`, `/etc/rc.common` nor an OpenWrt rootfs/container on the
Windows host or in WSL2 Ubuntu 24.04. Therefore start, repeated start, stop, restart, reload with/without a
changed settings file, respawn, stdout/stderr delivery, stop with invalid settings and `intent=disabled`
behaviour were **not** executed. `sh -n files/init.d/vpnmanager` passes and only proves shell syntax; it is
not offered as an E-05 substitute. A container with a different procd version would in any case not prove
behaviour on OpenWrt 25.12.6.

### 4.5 Go and file checks

- `gofmt -w` applied to every modified Go file; `gofmt -l` reports only the untouched `internal/ubus` files
  that were already unformatted in the base commit (out of scope).
- `go test ./...` — PASS on Windows and on Linux WSL2.
- `go vet ./...` — PASS on both.
- `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build -trimpath -buildvcs=false -o /tmp/vpnmand-r3
  ./cmd/vpnmand` — success; ELF 64-bit ARM aarch64, statically linked.
- `sh -n files/init.d/vpnmanager` — PASS.
- `git diff --check` — PASS; the working tree is clean.

## 5. Open items and blockers

| Item | Status | Detail |
|---|---|---|
| E-05 procd lifecycle | **BLOCKED** | no procd/OpenWrt runtime available; needs an OpenWrt container or the AX3000T window |
| `term_timeout` | **DECIDED: 20 seconds** | `procd_set_param term_timeout 20` is now in the init script; target behaviour remains unverified |
| graceful stop under procd | **BLOCKED** | configuration is set; E-05 must verify actual shutdown behaviour on target procd |
| `/etc/vpnmanager` creation on the router, `sysupgrade` keep | `[Т]` | device/SDK only |
| APK packaging, install hooks, conflict with `xray-core` | out of scope (R8) | not touched |
| Xray, launcher, `flock`, gRPC, policy, DNS | out of scope (R4–R7) | not implemented |
| `fsync`/`rename` behaviour on the overlay filesystem | `[Т]` | host filesystem only |

The status markers in the table above are the project-wide marker for "requires
test", defined in `10-stage2-architecture.md` §1 and
`14-stage2-decisions.md` §1. It is a stable cross-document marker rather than
prose, so it is kept unchanged here to preserve the same meaning in every
document; these two occurrences are the only Cyrillic content left in this file.

### 5.1 Owner decision applied

The owner approved `procd_set_param term_timeout 20`. The init script now allows 20 seconds for termination: up to 15 seconds for the current graceful shutdown sequence plus a 5-second margin. This resolves the configuration decision, but it does **not** prove graceful shutdown under procd. E-05 remains BLOCKED until the actual OpenWrt 25.12.6 procd lifecycle test is run.


## 6. Files changed

- `internal/storage/storage.go`, `internal/storage/platform_unix.go`,
  `internal/storage/platform_windows.go`, `internal/storage/storage_test.go`,
  `internal/storage/storage_unix_test.go`
- `internal/config/config.go`, `internal/config/legacy.go`, `internal/config/config_test.go`
- `internal/bootstrap/bootstrap.go`, `internal/bootstrap/json.go`, `internal/bootstrap/bootstrap_test.go`
- `internal/core/core.go` (runtime-unavailable option and start branch)
- `internal/vmerrors/vmerrors.go` (`VM_ERR_NO_SPACE`)
- `cmd/vpnmand/main.go`, `cmd/vpnmand/main_test.go`
- `files/init.d/vpnmanager`, `files/usr/share/vpnmanager/defaults/settings.json`,
  deleted `files/vpnmanager.config`
- `analysis/75-storage-procd-implementation-report.md`, `analysis/00-README.md`,
  `analysis/52-runtime-integration-plan.md`, `AGENTS.md`

No Go business logic for subscriptions, servers, profiles, devices, routing, Xray or policy was added. The
daemon does not start Xray and does not change the network.

## 7. Git

| Commit | Subject |
|---|---|
| `5052d4f727a3919849d082170c999e6aa6665df0` | `feat: add persistent storage initialization and settings migration` |
| `6ef16f3b2542aab78f2baaebed36ea33c839e9bd` | `feat: move vpnmand to canonical settings and runtime paths` |
| `fcf7c866246c570d1da8843efcc9300adb2918da` | `fix: tighten managed directory modes and reject drive prefixes` |
| this report commit | `docs: report task 75 storage and procd implementation` |

The branch is published as `origin/task-75-storage-procd`; `main` and `task-72-lifecycle-implementation` are
unchanged, no merge, PR or branch deletion was performed, and the AX3000T was not touched.
