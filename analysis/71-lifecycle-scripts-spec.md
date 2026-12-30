# Task No. 71 — VPN Manager Lifecycle Scripts Specification

**Date:** 30.11.2026. Branch: `task-71-lifecycle-scripts-spec`. Base: `69d5ca889f23b56ca9389aa8d2591bb6fb1da82f` (`origin/main` after integration of No. 70).

**Document status.** This is a technical specification, not an implementation. In No. 71 no code, init script, APK, Test Build, LuCI, ACL, defaults or package scripts were changed; nothing was executed on the router. Implementation is a separate task No. 72 after owner acceptance.

**Status markers.**

| Marker | Meaning |
|---|---|
| `[Р]` | Established from actual source files or from checks already performed in the repository; not a claim about behaviour on the target router unless stated separately |
| `[У]` | Approved by owner in `AGENTS.md`, No. 14, No. 52 or earlier decisions |
| `[П]` | Proposal of No. 71; requires owner approval before implementation |
| `[Т]` | Requires verification on target OpenWrt 25.12.6 / SDK / AX3000T; must not be presented as fact |
| `[О]` | Open question that cannot be closed without an owner decision |

## 1. Purpose, boundaries and source decisions

### 1.1. Purpose

Describe a single lifecycle of VPN Manager for OpenWrt:

1. standard service `/etc/init.d/vpnmanager` under procd;
2. test installation Test Build without APK via `tools/test-install.sh`;
3. install manifest `/etc/vpnmanager-test/manifest.json`;
4. removal of Test Build via `tools/test-remove.sh` in two modes — preserving data and full cleanup `--all`;
5. first installation, upgrade, removal and reinstallation of APK;
6. preservation of `/etc/vpnmanager/` on `sysupgrade`.

The specification must give No. 72 unambiguous contracts, verifiable preconditions, exit codes, failure behaviour and a test matrix.

### 1.2. Boundaries

In No. 71 only reading sources, documentation and SDK materials and modifying agreed Markdown files is allowed. It is forbidden to change:

- `files/init.d/vpnmanager`, Go code, ACL, LuCI, package Makefile, APK metadata, defaults;
- create `tools/test-install.sh`, `tools/test-remove.sh` or other executable files;
- create APK/IPK/Test Build/RC;
- execute `apk`, `sysupgrade`, UCI, firewall, nftables, network or file changes on the router;
- connect to the router over SSH;
- start, stop or restart real services, enable autostart;
- delete data or runtime files;
- move on to No. 72.

### 1.3. Source decisions

The specification relies on:

- `AGENTS.md` §§1–2 and 5–9, especially §5 (lifecycle ownership, storage boundaries, release gates) and §7 (device safety), together with this specification and `analysis/52` §§7–9.7;
- No. 52 §§7–9.7 (procd, singleton, paths, defaults), 11.4 (package layout), 11.6 (delivery method), 16 (three levels) and 17 (Test Build, scripts, manifest);
- No. 12 (ubus API registry), No. 13 (models and files), No. 14 (stage 2 decisions), No. 17 (requirements), No. 23 (test plan);
- report No. 70 and the actual state of `files/init.d/vpnmanager`, `cmd/vpnmand/main.go`, `internal/storage/storage.go`, `internal/xray/xray.go`.

On contradiction, priority is the latest explicit owner decision, then approved normative documents, then requirements and contracts, then history.

### 1.4. Main invariants

1. `procd` manages **only** `vpnmand`. There is no separate init script, procd service, cron line or UCI switch for Xray.
2. Xray ownership chain: `procd → vpnmand → Xray Manager → launcher → xray`.
3. `intent=disabled` means a running `vpnmand` without VPN enabled, not a stopped daemon. Autostart, intent, Xray process state and confirmed VPN state are different entities.
4. `/etc/vpnmanager/` is a dedicated persistent directory of user data. Ordinary removal of Test Build and ordinary removal of APK do not clear it.
5. `test-remove.sh --all` is the only documented operation that clears `/etc/vpnmanager/`; it is irreversible and requires explicit confirmation.
6. `test-install.sh` and `test-remove.sh` do not use `apk add`/`apk del`, do not change the APK database, do not enable autostart and do not create an independent service.
7. Files belonging to an APK may not be deleted or overwritten, and unknown files may not be deleted automatically.
8. `/etc/config/vpnmanager` is not created and not shipped.
9. `/var/lib/vpnmanager` is not used.
10. Unverified properties of APK/OpenWrt are marked `[Т]`, not presented as fact.

## 2. Inventory of actual state

### 2.1. Summary table

| Component | Actual state | Status | Consequence |
|---|---|---|---|
| `files/init.d/vpnmanager` | Historical snapshot before R3: `-config /etc/vpnmanager/config.json -state-dir /var/lib/vpnmanager`, without `term_timeout`, with reload trigger `vpnmanager`. **Fact after R3 (No. 75; No. 52 §7.1):** `START=95`, `STOP=10`, `USE_PROCD=1`, one `procd_open_instance`, `/usr/sbin/vpnmand -config /etc/vpnmanager/settings.json -runtime-dir /tmp/vpnmanager -log-level info`, `respawn 3600 5 5`, `term_timeout 20`, `stdout 1`, `stderr 1`, `procd_set_param file "$CONFIG"`; UCI trigger removed | `[Р]` | Historical discrepancies (paths, `term_timeout`, trigger) closed in R3. E-05 remains BLOCKED: behaviour under procd not verified, `term_timeout 20` not proven |
| `cmd/vpnmand/main.go` | Runs in foreground; `SIGINT`/`SIGTERM` terminate via `signal.NotifyContext`; `SIGHUP` logged and ignored; `Core.Stop` with 10 s timeout; then wait for ubus up to 5 s; flags `-config`, `-runtime-dir`, `-log-level`, `-ubus-socket`, `-version` (after R3; flag `-state-dir` replaced) and, since Task 110, the deployment path overrides `-crontab-path`, `-lock-dir`, `-log-dir` with the unchanged defaults `/etc/crontabs/root`, `/var/run/vpn-manager`, `/var/log/vpnmanager` (the packaged init script passes none of them; an invalid override stops startup with exit code 2) | `[Р]` | Graceful shutdown possible, but total time up to 15 s; therefore init sets `term_timeout 20` with margin. Actual stop under target procd — E-05, BLOCKED |
| `internal/xray/xray.go` | Stub only | `[Р]` | Xray Manager, launcher, `flock`, real child process and handling of orphaned Xray are not implemented |
| `internal/storage/storage.go` | `New` does not create the directory; `WriteAtomic` writes `tmp → fsync → rename → fsync directory`, creates parent directories with `0755` | `[Р]` | `settings.json` written with `0600`, persistent directory — `0700`; both directory and file are created by Bootstrap/Storage, init prepares only runtime, lock and log directories |
| `internal/config/config.go` | Reads JSON with `schema_version`, `intent`, `strategy`, `direct_on_failure`, `udp_allowlist`; absent file is a normal first start with defaults in memory; invalid JSON does not terminate the daemon | `[Р]` | after R3 (`internal/bootstrap`, `internal/config`) code reads and creates `/etc/vpnmanager/settings.json`, `config.json` migrated once with backup; creation performed by Bootstrap/Storage, not by init script |
| `files/vpnmanager.config` | Old UCI file | `[Р]` | Not shipped in v1; must not reach Test Build or APK |
| `tools/` | Directory absent | `[Р]` | `test-install.sh`, `test-remove.sh`, manifest and common libraries not yet implemented |
| defaults | Historically absent; after R3 ships `files/usr/share/vpnmanager/defaults/settings.json` | `[Р]` | Approved defaults exist; early initialization of `settings.json` is performed by Bootstrap/Storage (see §4.3) |
| APK/Makefile | No package `Makefile` and no APK | `[Р]` | APK hook order and file ownership are described as project `[П]`/`[Т]`, not as a verified fact |
| `flock`, gRPC, network | Absent from code | `[Р]` | Specification defines the contract but does not confirm its implementation |

### 2.2. Discrepancies that must not be silently carried into No. 72

1. **Init script paths.** The historical discrepancy (`-config /etc/vpnmanager/config.json`, `-state-dir /var/lib/vpnmanager`) is **closed in R3 (No. 75)**: init and CLI use `/etc/vpnmanager/settings.json` and `-runtime-dir /tmp/vpnmanager`; `/var/lib/vpnmanager` is not used; legacy `config.json` migrated once with backup.
2. **Shutdown timeout.** `Core.Stop` — up to 10 s, then wait for ubus — up to 5 s. Explicit `procd_set_param term_timeout 20` **added** (owner decision). Actual behaviour under procd — E-05, remains `[Т]`/BLOCKED.
3. **Reload trigger.** UCI trigger **removed**; reload relies only on `procd_set_param file` for `settings.json`.
4. **Defaults.** Defaults file created and shipped; working settings created from it by Bootstrap/Storage during early daemon initialization, not by init script.
5. **`settings.json` vs `config.json`.** Rename performed consistently: init, CLI, defaults and documentation use `settings.json`; migration is one-time with backup.

## 3. Components and responsibility

### 3.1. Scheme

```text
APK vpnmanager / Test Build
        │  files, defaults, keep.d, init.d
        ▼
/etc/init.d/vpnmanager  ──enable/disable──▶  /etc/rc.d (autostart only)
        │ start/stop/restart/reload/status
        ▼
      procd  (single instance)
        │ SIGTERM / SIGKILL / respawn
        ▼
     vpnmand  ── intent=disabled ──▶ API works, Xray not started
        │
        │ Xray Manager (sole owner of Xray lifecycle)
        ▼
     launcher  ── flock /var/run/vpn-manager/xray.lock
        │
        ▼
      xray  (child process; no separate procd service)
```

Test Build scripts are outside the runtime chain: they only copy/delete files, read the manifest and verify ownership. They do not start the service and do not enable autostart.

### 3.2. Responsibility matrix

| Component | Responsible for | Not responsible for |
|---|---|---|
| APK `vpnmanager` | Delivery of files, defaults, keep.d, package hooks, initial `enable`/`start` through standard `default_postinst`, stop on removal through `default_prerm` | Does not create user data, does not overwrite `settings.json`, does not remove `/etc/vpnmanager/` |
| `/etc/init.d/vpnmanager` | Creation of runtime, lock and log directories (`/tmp/vpnmanager`, `/var/run/vpn-manager`, `/var/log/vpnmanager`), start of one procd instance, `term_timeout`, `file` trigger, absence of UCI | Does not create, verify or change `/etc/vpnmanager`, `settings.json` and defaults — that is Bootstrap/Storage; does not manage Xray directly, does not perform `enable` itself, does not start a second service |
| procd | Single instance `vpnmand`, respawn, stdout/stderr, SIGTERM/SIGKILL, reload by file hash | Does not manage Xray, does not read `settings.json`, does not implement business logic |
| `vpnmand` | Read/validation of `settings.json`, intent, Core, API, invocation of Xray Manager, graceful shutdown | Is not a package manager and does not delete its own files |
| Xray Manager/launcher | Generation of `xray/config.json`, start/stop of Xray, `flock`, refusal when lock held or process orphaned | Does not create a separate procd service, does not kill a foreign process, does not execute `apk` |
| `test-install.sh` | Preflight, staging, atomic installation of payload, manifest, dry-run, rollback/resume | Does not call `apk add`, does not enable autostart, does not create `settings.json`, does not start the service |
| `test-remove.sh` | Normal payload removal and `--all` with confirmation, ownership verification, stop of test service, manifest last | Does not delete APK-owned and unknown files, does not bypass APK, does not kill processes without proven ownership |
| Storage / Bootstrap | Atomic file writes; creation of `/etc/vpnmanager` (`0700`), `last-good/`, `backup/` and `settings.json` from defaults or one-time migration of legacy `config.json` | Does not create runtime, lock and log directories for init and does not manage rights of the whole system |

### 3.3. Three independent states

| State | Source | How verified |
|---|---|---|
| Daemon autostart | presence of `/etc/rc.d/S95vpnmanager` (or the actual link name) | `ls -l /etc/rc.d`, `enabled` |
| VPN intent | `settings.json`, field `intent` | `vpnmand`/API Snapshot |
| Xray process and VPN | Xray Manager, launcher, actual process, rules | diagnostics and API; not derived from autostart or intent |

`intent=disabled` **does not** mean `stop` of the daemon. The daemon must run and provide the API; Xray is not started, the VPN tunnel is not enabled. Stopping the daemon is a separate administrator or package lifecycle action.
## 4. init.d/procd lifecycle contract

### 4.1. Actions

| Action | Supported | Contract | Status |
|---|---|---|---|
| `start` | Yes, `rc.common` + procd | Check root, create runtime, lock and log directories, open exactly one instance, pass approved paths, close instance; `/etc/vpnmanager` and `settings.json` are created by Bootstrap/Storage during early daemon initialization | `[У]`/`[П]` |
| `stop` | Yes | Send SIGTERM via procd, wait for completion within `term_timeout`, do not delete data | `[У]` |
| `restart` | Yes | Standard stop + start; used after settings changes and in APK `post-upgrade` | `[У]`/`[П]` |
| `reload` | Yes, with limitation | Restart only if hash of `settings.json` tracked by `procd_set_param file` changed; if file unchanged — no-op | `[П]` |
| `status` | Yes, `USE_PROCD=1` | Human-readable procd/ubus output; not for machine decisions | `[Р]` |
| `running` | Yes, `USE_PROCD=1` | Exit 0 if instance running; nonzero if not | `[Р]`/`[Т]` |
| `enable` | Yes, `rc.common` | Create autostart link; **do not** start the service | `[У]` |
| `disable` | Yes, `rc.common` | Remove autostart link; **do not** stop the running service | `[У]` |
| `enabled` | Yes, `rc.common` | Exit 0 if autostart enabled | `[Р]` |
| `info`, `trace` | Yes, procd diagnostics | Not a contract for scripts; may be used in tests | `[Р]` |

Do not add fake actions (`force-reload`, `condrestart`, `reload-config`, `xray-start`, etc.).

.Do not add fake actions (`force-reload`, `condrestart`, `reload-config`, `xray-start`, etc.).

### 4.2. Proposed procd configuration `[П]`

```text
START=95
STOP=10
USE_PROCD=1

PROG=/usr/sbin/vpnmand
CONFIG=/etc/vpnmanager/settings.json
RUNTIME_DIR=/tmp/vpnmanager
LOG_DIR=/var/log/vpnmanager
LOCK_DIR=/var/run/vpn-manager

procd_set_param command "$PROG" \
    -config "$CONFIG" \
    -runtime-dir "$RUNTIME_DIR" \
    -log-level info
procd_set_param respawn 3600 5 5
procd_set_param term_timeout 20
procd_set_param stdout 1
procd_set_param stderr 1
procd_set_param file "$CONFIG"
```

This is a proposal, not a changed file. Implementation R3 (No. 75) fixed exactly these flags: `-config /etc/vpnmanager/settings.json` and `-runtime-dir /tmp/vpnmanager`; `-state-dir` and `/var/lib/vpnmanager` are not used. Persistent data is addressed by `-config` (file), runtime by `-runtime-dir`; there is no second persistent state directory (`DATA_DIR` is not needed in the script).

`term_timeout 20` `[П]` covers:

- up to 10 s for `Core.Stop`;
- up to 5 s for waiting for ubus completion;
- margin for scheduler, file operations and signal delivery.

Without an explicit `term_timeout` the procd default (5 s) is less than the actual worst case; this leads to `SIGKILL` and a possible orphaned Xray. Verify actual behaviour and value on the target system — `[Т]`.

### 4.3. `start` sequence

1. Check that the script is run as root; otherwise exit with diagnostics without creating files.
2. Create runtime, lock and log directories if absent: `/tmp/vpnmanager` and `/tmp/vpnmanager/tx` `0700`, `/var/run/vpn-manager` `0700`, `/var/log/vpnmanager` `0755`; the final component of each path must not be a symlink. Do not clear them recursively. Failure to create — `start` exits before launching the daemon.
3. Do not create or modify `/etc/vpnmanager`, `settings.json` or defaults: this is the Bootstrap/Storage boundary. Init does not read user settings and does not check packaged defaults.
4. Open one procd instance and pass the command with approved paths `-config /etc/vpnmanager/settings.json -runtime-dir /tmp/vpnmanager -log-level info`.
5. Close the instance. If procd returned an error — do not consider the service started; report diagnostics.

**Persistent data — Bootstrap/Storage, not init.** After `vpnmand` starts and before the ubus API opens, `Bootstrap.InitPersistent` creates `/etc/vpnmanager` (`0700`), `last-good/`, `backup/` and the working `settings.json` from packaged defaults or performs a one-time migration of legacy `config.json`; Storage performs the corresponding file operations. On the same boundary the protections apply: refusal on symlink, invalid JSON, damaged or unsuitable defaults and unsafe paths. On Bootstrap error the daemon **does not terminate**: it remains in diagnostic mode — `config=Invalid`, readiness false, API available, VPN not enabled; an empty or partial `settings.json` is not created. Init does not refuse to start: it does not validate defaults and does not know the state of persistent data.

**Who creates `settings.json` (OQ-71-13, closed).** Directory `/etc/vpnmanager` and `settings.json` are created by **Bootstrap/Storage** during early initialization of `vpnmand` — before the ubus API opens. Init does not create, check or overwrite them; it prepares only runtime, lock and log directories. This matches the approved model: Storage is the sole writer, defaults belong to the package, there is no second source of defaults. Implementation — R3 (No. 75); install hook and procd ordering on SDK remain `[Т]`.

### 4.4. Signals and termination

| Signal/event | Actual behaviour `[Р]` | Contract `[П]` |
|---|---|---|
| `SIGTERM` | `signal.NotifyContext` cancels the context; `Core.Stop` up to 10 s; then ubus up to 5 s; exit 0 on success | procd sends SIGTERM; wait up to `term_timeout`; then SIGKILL |
| `SIGINT` | Same mechanism as SIGTERM | Used for manual foreground start and tests; not the standard stop method under procd |
| `SIGHUP` | Logged and ignored; configuration not reloaded | Do not use SIGHUP for reload; reload only through procd |
| `SIGKILL` | Not handled | procd applies after `term_timeout`; orphaned Xray possible; launcher must detect it on next start and refuse a second instance |
| Normal exit 0 | procd may perform respawn depending on instance state | If this is not a stop, procd treats the exit as a crash and applies `respawn` |
| Crash/nonzero exit | `respawn 3600 5 5` | Up to 5 retries within 3600 s; after that the instance remains failed, no infinite loop |

`Core.Stop` is idempotent per tests in `internal/core`; a repeated `stop` must not lead to repeated resource release with an error. This is a property of the core, not proof of correct Xray shutdown.

### 4.5. `respawn 3600 5 5`

Semantics the contract relies on:

- `3600` — observation window;
- second parameter — retry delay/timeout (in procd terms);
- third parameter — number of attempts.

If `vpnmand` crashes more often than the window allows, procd stops restarting. This protects against an infinite crash-loop. After stable operation the counter resets. Exact values and behaviour on OpenWrt 25.12.6 — `[Т]`.

Do not add an own watchdog, timer orchestrator or second health manager. Process recovery is procd only; Xray recovery is Xray Manager on the next start/operation, without an own periodic cycle.

### 4.6. `reload` and file tracking

1. `procd_set_param file /etc/vpnmanager/settings.json` makes procd track the file.
2. `reload` triggers a check; if the hash changed, procd restarts the instance; if not, it does nothing.
3. `reload` does not create `settings.json`, does not copy defaults and does not repair JSON.
4. If the file is absent or unreadable, reload must not mask this by creating defaults; diagnostics go to the log, resolution is `start` or owner intervention.
5. UCI trigger `procd_add_reload_trigger "vpnmanager"` is removed: there is no `/etc/config/vpnmanager` in v1. Leaving a trigger that never fires misleads.
6. `reload` is a daemon restart, not a hot reload of configuration. Active connections and VPN may be interrupted; the API client must reconnect. This is expected behaviour, not an error.

### 4.7. Singleton and lock ownership

#### `vpnmand`

The only supported instance is the procd instance. No separate lock file is introduced for `vpnmand`: that would be new infrastructure without proven need. If a second process `/usr/sbin/vpnmand` exists in the system, it does not belong to the supported lifecycle; `test-remove.sh` must refuse to work rather than kill it.

#### `xray`

The sole owner is Xray Manager/launcher inside `vpnmand`. Contract:

- lock file `/var/run/vpn-manager/xray.lock`, directory `0700`, file created by launcher;
- acquisition — non-blocking `flock` (in code — `syscall.Flock`, in script checks — utility `flock`);
- PID in the lock file — diagnostics only, not proof of ownership;
- when lock is held: do not start a second Xray, do not kill the holder, publish `ENGINE_DOWN`/`DEGRADED` with reason `lock_held`; API continues to work;
- when lock is free but a live process `/usr/bin/xray` exists that is not a child of the current `vpnmand` — Refuse: do not kill, do not overwrite the lock “just in case”, report the orphaned process;
- when lock is free and a PID is stored: check that the PID is not alive or does not correspond to an Xray with the same start time; only then overwrite the diagnostic contents;
- on `vpnmand` termination: stop Xray through Manager, wait for exit, release the lock; on timeout — shutdown error, procd may apply SIGKILL;
- to protect against orphaned Xray after SIGKILL, `Pdeathsig` for the child process is proposed `[П]`; this requires verification on target Linux/OpenWrt `[Т]` and does not replace the lock.

#### Orphaned Xray

An orphaned process is `/usr/bin/xray` that is not a child of the current managed `vpnmand` and/or holds the lock without a confirmed owner. Behaviour is **Refuse**:

- do not start a new Xray;
- do not remove the lock and do not kill the process;
- do not consider VPN restored;
- report the reason in diagnostics;
- cleanup requires separate owner intervention (manual process stop or a confirmed procedure).

`test-remove.sh` on an orphaned Xray must refuse to delete (code 5), even in `--all` mode.

### 4.8. `intent=disabled`

| Aspect | Behaviour |
|---|---|
| `vpnmand` | Running if service/autostart is running; API available |
| Xray | Not started if intent is disabled |
| VPN tunnel and rules | Not enabled |
| `status` | Shows running daemon and disabled VPN; this is not an error |
| `stop` | Stops the daemon regardless of intent |
| Autostart | Determined only by presence of rc.d link; not derived from intent |

Mixing `intent=disabled` with `disable` (autostart) is forbidden. These are different axes.

### 4.9. Startup errors

| Condition | Init behaviour | Code/diagnostics |
|---|---|---|
| No root | Refusal before creating files | Nonzero exit; message |
| `/etc/vpnmanager` is symlink or not root-owned | Detected by Bootstrap/Storage during initialization; directory not created or changed | Daemon in diagnostic mode: API available, readiness false, VPN not enabled |
| defaults absent/empty/damaged | Bootstrap/Storage does not create `settings.json`; init does not check defaults | Daemon in diagnostic mode: API available, readiness false, VPN not enabled; empty JSON not created |
| `settings.json` is symlink/directory | Bootstrap/Storage refuses to read/write | Daemon in diagnostic mode: API available, readiness false, VPN not enabled |
| `settings.json` damaged | Do not replace; daemon runs in diagnostic mode | procd start successful; daemon `config=Invalid`, readiness false |
| No space | Refusal when creating runtime directories (init) or persistent data (Bootstrap/Storage) | Init: nonzero exit; Bootstrap: diagnostic mode |
| procd unavailable | Start error | Nonzero exit |
| Already running | Repeated `start` must not create a second instance | Standard procd behaviour; verify `[Т]` |

Damaged or invalid `settings.json`, unavailable persistent storage and unusable defaults are cases where the daemon remains available in diagnostic mode with `config=Invalid`, readiness false and without enabling VPN. This is approved diagnostic behaviour, not permission to overwrite data.
Any other argument is an argument error, exit 2, without changes. There are no hidden modes, `--force`, `--start`, `--enable` or `--apk`.

The script must be run as root. Otherwise — exit 3 before any changes.

## 5. Contract of `tools/test-install.sh`

### 5.1. Purpose and boundaries

`tools/test-install.sh` installs Test Build without APK, to verify the build up to Release Candidate level. The script:

- copies payload to the same absolute paths as the future APK;
- does not call `apk add`, `apk del`, `apk fix` and does not change the APK database;
- does not perform `enable`, does not create `/etc/rc.d` and does not enable autostart;
- does not start or restart the service;
- does not create UCI and does not change `/etc/config/`;
- does not create `settings.json` and does not overwrite user data;
- does not create a separate procd service;
- records the result in `/etc/vpnmanager-test/manifest.json`.

Installation is copying files and manifest, not “deploying a service”. Starting Test Build is performed by the administrator manually via `/etc/init.d/vpnmanager start` after manifest verification.

### 5.2. Interface

```sh
tools/test-install.sh --dry-run
tools/test-install.sh
```

| Argument | Required | Behaviour |
|---|---|---|
| `--dry-run` | For preview | Full preflight and plan printing; no file, directory, manifest or rc.d is created or changed |
| no arguments | Main mode | Run preflight, install payload, write manifest |
| `--help` | Allowed | Short help; exit 0; change nothing |

Any other argument is an argument error, exit 2, without changes. There are no hidden modes, `--force`, `--start`, `--enable` or `--apk`.

### 5.3. Build source

Proposed `[П]` directory `build/test/`, created by the build task (not No. 71) and containing:

```text
build/test/
├── BUILD
├── install-manifest.txt
└── root/
    ├── usr/sbin/vpnmand
    ├── usr/bin/xray
    ├── etc/init.d/vpnmanager
    ├── etc/logrotate.d/vpnmanager
    ├── lib/upgrade/keep.d/vpnmanager
    ├── usr/share/vpnmanager/defaults/settings.json
    ├── usr/share/rpcd/acl.d/luci-app-vpnmanager.json
    ├── usr/share/luci/menu.d/luci-app-vpnmanager.json
    └── www/luci-static/resources/view/vpnmanager/...
```

`BUILD` — simple `KEY=VALUE`, without `eval`:

```text
BUILD_ID=20261130T193000Z-abcdef0
VERSION=0.1.1-stage1
SOURCE_COMMIT=0000000000000000000000000000000000000000
BUILT_AT=2026-11-30T19:30:00Z
```

Requirements for `BUILD`:

- `BUILD_ID`: `^[A-Za-z0-9._-]{8,64}$`;
- `VERSION`: `^[0-9A-Za-z.+~_-]{1,64}$`;
- `SOURCE_COMMIT`: 40 hex, diagnostics only; not presented as a verified upstream SHA unless the build confirmed it;
- `BUILT_AT`: UTC ISO-8601;
- values contain no spaces, quotes, `$`, backticks or newlines;
- `BUILD` is not executed as shell code.

`build_sha256` is not stored in `BUILD`: it is computed from `BUILD`, `install-manifest.txt` and files under `root/` in deterministic order and written into the manifest. This distinguishes two builds with the same `BUILD_ID`.

`install-manifest.txt` — one list of files for both Test Build and the future APK. Format:

```text
# path|mode|uid|gid|sha256|relative_source
/usr/sbin/vpnmand|0755|0|0|<64hex>|usr/sbin/vpnmand
/etc/init.d/vpnmanager|0755|0|0|<64hex>|etc/init.d/vpnmanager
/usr/share/vpnmanager/defaults/settings.json|0644|0|0|<64hex>|usr/share/vpnmanager/defaults/settings.json
```

Rules:

- one file — one line; empty lines and `#` lines ignored;
- fields separated by `|`; exactly 6 fields; no spaces around;
- absolute path without `..`, without empty components, without trailing `/`;
- `mode` — exactly 4 octal digits; `uid`/`gid` — nonnegative integers; for v1 only `0:0` allowed;
- `sha256` — 64 hex; `relative_source` — relative path without `..`, without absolute start, without symlink components;
- every file under `root/` must be listed exactly once; extra files in `root/` are a build error, not a reason to copy “everything”;
- line order — `LC_ALL=C sort` by path; check is deterministic;
- `/etc/config/vpnmanager` and `/var/lib/vpnmanager` are forbidden in the list;
- data (`settings.json`, `xray/config.json`, subscriptions, audit, backup) is not part of payload.

The exact list of LuCI files is determined by the actual package layout; the table above shows it as a directory, not as an invented fixed set. The full list is fixed in `install-manifest.txt` at build time.

### 5.4. Preflight

Preflight runs completely before the first change. Each item either passes or causes refusal with a code and diagnostics.

| Check | Condition | Refusal |
|---|---|---|
| Root | `id -u` = 0 | 3 |
| Architecture | `uname -m` matches the build (`aarch64` for AX3000T) | 3 |
| OpenWrt | `/etc/openwrt_release` exists; version compatible with the declared one | 3 |
| Utilities | `cp`, `mv`, `rm`, `mkdir`, `chmod`, `chown`, `sha256sum`, `sync`, `awk`, `sed`, `grep`, `sort`, `mktemp`, `flock` available | 3 |
| Source | `build/test` exists; `BUILD`, `install-manifest.txt`, `root/` valid | 3 |
| BUILD | all required fields, allowed values | 3 |
| Manifest list | syntax, uniqueness, sorting, absence of forbidden paths | 3 |
| Source SHA | each file matches `sha256` from the list | 3 |
| Free space | enough for payload + manifest with margin (proposed 2× payload + 1 MiB) | 3 |
| APK `vpnmanager` | `apk info -e vpnmanager` does not confirm installation | 4 |
| APK `xray-core` | `apk info -e xray-core` does not confirm installation | 4 |
| Existing Test Build | manifest absent; or valid and belongs to the same build (`BUILD_ID` and `build_sha256` match) | 4 |
| Target paths | no path belongs to an APK (`apk info -W` / `--who-owns`) | 4 |
| Unknown files | for each existing target path owner is Test Build per manifest or path absent | 4 |
| Symlink | no target path and no parent directory within allowed locations is a symlink, except system `/var` → `/tmp` and `/var/run` → `/tmp/run` | 4 |
| Data | `/etc/vpnmanager` is a real directory (not symlink); existing `settings.json` is not overwritten and is not an error | 4 (symlink/alien owner) |
| Active service | `vpnmand` not running; procd instance not registered | 5 |
| Xray | no live `/usr/bin/xray` belonging to Test Build/unknown owner | 5 |
| Lock | `xray.lock` not held | 5 |

Exact syntax of `apk info -W`/`--who-owns` for 25.12.6 — `[Т]`. If ownership cannot be determined reliably, this is not “no owner”; it is refusal 4: uncertainty is interpreted in favour of preserving the file.

### 5.5. Installation sequence

1. Run preflight and build the plan: list of files, directories, permissions, owners, SHA.
2. In `--dry-run` print the plan and exit 0; create nothing.
3. Create staging `/tmp/vpnmanager-test/` with `umask 077`; verify it is a real directory, not a symlink.
4. Copy payload into staging, preserving relative structure; verify SHA of each file after copying; set modes and owners.
5. Create `manifest.json` in staging with status `installing` and `files[].state = "pending"`.
6. Atomically write staging-manifest to a temporary file in `/etc/vpnmanager-test/`, sync, rename to `manifest.json`; directory `0700`, file `0600`. This is the intent log: on interruption it allows recovery/rollback.
7. For each file in the plan:
   - re-check that the path did not appear and did not become APK-owned since preflight;
   - if path is absent — create parent directories with approved permissions and copy staging file via a temporary file in the same directory;
   - `chmod`, `chown`, `sync` the file; `rename` temporary file to target;
   - update `files[].state = "installed"` in manifest (atomic rewrite).
8. Install `install-manifest.txt`/`BUILD` metadata in `/etc/vpnmanager-test/` as reference files (if decided to store them; main contract is `manifest.json`).
9. Write the final manifest: `status = "installed"`, `installed_at`, all `files[].state = "installed"`; atomically replace.
10. Remove staging; `sync`; print summary and exit 0.

Copy order: first data directories and auxiliary files, then init script and binaries last, so an interruption does not leave a working init script without `vpnmand`. In any case installation does not start the service, so the order creates no active state.

Atomicity of a single file: `tmp` in the same directory → `chmod`/`chown` → `fsync` → `rename` → `fsync` directory. Do not write directly to the target file: interruption leaves a partial binary.

### 5.6. Reinstallation

| Situation | Behaviour |
|---|---|
| Same `BUILD_ID` + `build_sha256`, manifest `installed`, files match | No-op: do not copy, exit 0, report “already installed” |
| Same `BUILD_ID`, but files changed | Refusal 4: this is not a clean reinstall; requires `test-remove.sh` or manual decision |
| Different version, valid manifest | Refusal 4: first `test-remove.sh` (preserving data) or `--all`; automatic overlay forbidden |
| Manifest absent, but target files exist | Refusal 4: owner not proven |
| Manifest damaged | Refusal 6: do not guess the owner |
| Previous installation `partial-install` | Allow recovery only if manifest is valid and all records are `pending`/`installed`, and source matches; otherwise refusal 6/4 |
| Manifest `partial-remove`/`preserved` | Refusal 4/6: owner first decides fate of preserved files; do not install over them |

“Reinstallation of the same build” is idempotent: it does not overwrite files and does not change the manifest. “Installation of a different version” requires explicit removal; this protects against mixing files from different builds.

### 5.7. Interruption of installation

| Moment | State | Recovery |
|---|---|---|
| Before manifest creation | System unchanged | Re-run safe |
| Manifest `installing`, some files `pending` | Intent log exists; target files may have been created | Re-run: verify each `installed` by SHA; `pending` with an existing target file matching by SHA mark installed; otherwise roll back files created by this operation and continue/refuse |
| File copied, manifest not updated | Target file matches source | Accept as installed after SHA check; if not matching — rollback |
| Manifest `partial-install` | Some files installed | Only safe completion/rollback per manifest; do not “finish blindly” |
| Power lost | Partial file possible | Target file is written via temp+rename, so partial target should not exist; temp files removed during recovery |

On rollback, only paths created by this operation and confirmed by manifest are removed; files that existed before installation are untouched. Manifest on rollback becomes `partial-install` or is deleted last if rollback is complete.

### 5.8. Installation errors

| Condition | Code | Changes |
|---|---|---|
| Invalid arguments | 2 | None |
| No root/architecture/utilities/space/source | 3 | None |
| APK-owned conflict, unknown file, different version | 4 | None |
| Active service, Xray, lock | 5 | None |
| Invalid existing `manifest.json` | 6 | None |
| Invalid `install-manifest.txt` (build source) | 3 | None |
| Copy/IO error after start | 8 | Manifest `partial-install`; rollback or instructions |

Error is not masked by a success code. If rollback fails, exit 8 and an explicit list of remaining files; re-run must not treat this as a clean installation.

## 6. Install manifest contract

### 6.1. Path and permissions

- Directory: `/etc/vpnmanager-test/`, `0700 root:root`.
- Manifest: `/etc/vpnmanager-test/manifest.json`, `0600 root:root`.
- Directory and file survive reboot; `/etc` is not tmpfs.
- `manifest.json` is not user data and is not part of `/etc/vpnmanager/`.
- On normal removal of Test Build manifest is removed last; on `--all` also last, after data removal and process checks.

### 6.2. Format

UTF-8 JSON object, no comments, no trailing comma, fixed field set. Example (values illustrative; SHA are zero placeholders, not real checksums):

```json
{
  "manifest_version": 1,
  "build_id": "20261130T193000Z-abcdef0",
  "build_sha256": "0000000000000000000000000000000000000000000000000000000000000000",
  "version": "0.1.1-stage1",
  "installed_at": "2026-11-30T19:30:12Z",
  "status": "installed",
  "created_dirs": [
    {"path": "/etc/vpnmanager-test", "mode": "0700", "uid": 0, "gid": 0},
    {"path": "/usr/share/vpnmanager/defaults", "mode": "0755", "uid": 0, "gid": 0}
  ],
  "files": [
    {"path": "/usr/sbin/vpnmand", "sha256": "0000000000000000000000000000000000000000000000000000000000000000", "mode": "0755", "uid": 0, "gid": 0, "state": "installed"},
    {"path": "/etc/init.d/vpnmanager", "sha256": "0000000000000000000000000000000000000000000000000000000000000000", "mode": "0755", "uid": 0, "gid": 0, "state": "installed"}
  ]
}
```


### 6.3. Fields

| Field | Type | Constraints |
|---|---|---|
| `manifest_version` | integer | exactly 1 for this specification |
| `build_id` | string | `^[A-Za-z0-9._-]{8,64}$`; matches `BUILD` |
| `build_sha256` | string | 64 lowercase hex; build SHA |
| `version` | string | `^[0-9A-Za-z.+~_-]{1,64}$` |
| `installed_at` | string | UTC `YYYY-MM-DDTHH:MM:SSZ`; time of start of successful installation/last manifest update |
| `status` | string | `installing`, `installed`, `partial-install`, `removing`, `partial-remove` |
| `created_dirs` | array | directories created by this installation; path, mode, uid, gid; no duplicates |
| `files` | array | payload files; path, sha256, mode, uid, gid, state |
| `files[].state` | string | `pending`, `installed`, `removed`, `preserved` |

Invariants:

- all paths absolute, normalized, without `..`, without trailing `/`;
- `files[].path` unique; `created_dirs[].path` unique;
- `files[].sha256` — 64 lowercase hex;
- `mode` — string of 4 octal digits; `uid`/`gid` — integers ≥ 0; in v1 only 0;
- `status = installed` requires all `files[].state` to be `installed` or `preserved`; `pending` forbidden;
- `status = installing`/`partial-install` may contain `pending`/`installed`;
- `status = removing`/`partial-remove` may contain `installed`/`removed`/`preserved`;
- `files` does not contain `/etc/vpnmanager/settings.json`, `/etc/vpnmanager/xray/config.json`, subscriptions, audit, backup, logs, runtime or lock files;
- `created_dirs` does not contain `/etc/vpnmanager`, `/tmp/vpnmanager`, `/var/run/vpn-manager`, `/var/log/vpnmanager`;
- manifest does not contain arbitrary user paths outside allowed directories.

### 6.4. Parsing without Python/jq/eval

Requirement `[У]`: do not require Python or mandatory `jq`. Proposed `[П]` deterministic line-oriented parsing in shell/awk:

- manifest is written in canonical form: one JSON token per line, fixed field order, no nested objects deeper than one level;
- lines recognized by prefix `"key":`; string values only from a safe alphabet; arrays `created_dirs`/`files` — one record per line;
- no `source`, `eval`, `sh -c` over manifest contents;
- numbers and hex validated by `grep`/`awk` regular expressions;
- on any ambiguity (duplicate key, extra comma, unknown field, nesting) — manifest invalid, code 6.

If `jq` is available in the environment, it may be used as an additional check, but not as a mandatory dependency. Manifest writing is performed by the script itself, not `jq`, to avoid depending on its presence.

This is a deliberate limitation: a full JSON parser is not written in shell. Canonical format and strict validation suffice for a trusted file created by `test-install.sh`. The file is not an external API and must not be edited manually.

### 6.5. Atomic write

1. Write the new manifest to a temporary file in `/etc/vpnmanager-test/` with `umask 077`.
2. `chmod 0600`, `chown 0:0`, `sync` the file.
3. `rename` temporary file to `manifest.json`.
4. `sync` the directory.

The same procedure is used when updating file status. The old manifest remains until successful rename; a partially written manifest does not become active.

### 6.6. Trustworthiness

Presence of a manifest **does not** prove file integrity. Before removal/reinstallation:

- validate schema and invariants;
- verify that each path in the manifest is in an allowed location;
- verify actual SHA of each existing file;
- verify ownership (APK, symlink, directory);
- verify that the manifest does not reference `/etc/vpnmanager/settings.json` and other data as payload;
- on SHA mismatch during normal removal — preserve the file and report; in `--all` — delete if the file is in an allowed directory and not APK-owned, but show this explicitly in dry-run.

Manifest is not trusted input: it may be damaged, copied or tampered with. Therefore ownership and path checks are mandatory, not “manifest said — can delete”.

### 6.7. If No. 52 format requires clarification

No. 52 §17.3 sets the purpose of the manifest but does not fix the exact schema. The clarification is proposed `[П]` and does not change approved requirements:

- added `status`, `created_dirs`, `files[].state`, `build_sha256`, `manifest_version`;
- format canonicalized for parsing without jq/Python;
- `installed_at` interpreted as installation time, not timestamp of each file;
- `manifest.json` is not in `/etc/vpnmanager/` and is not user data.

If the owner requires a different format, this must be a separate decision before No. 72; the contract must not be changed silently.

## 7. Contract of `tools/test-remove.sh`

### 7.1. Modes

```sh
# Normal removal of Test Build preserving data
tools/test-remove.sh

# Preview of normal removal
tools/test-remove.sh --dry-run

# Full cleanup of Test Build and application data
tools/test-remove.sh --all

# Preview of full cleanup
tools/test-remove.sh --all --dry-run

# Explicitly confirmed full cleanup in non-interactive run
tools/test-remove.sh --all --confirm-delete-data
```

| Mode | Data `/etc/vpnmanager/` | Test Build payload | Logs | Runtime/locks | Manifest | Confirmation |
|---|---|---|---|---|---|---|
| normal | Preserved | Removed | Preserved | Not removed by script; service stopped | Removed last | Not required |
| `--dry-run` | Shown as preserved | Shown as removable | Preserved | Not removed | Shown | Not required |
| `--all` | Known fixed files removed; unknown content preserved | Removed | Known logs and rotated logs removed | Known runtime/locks removed after stop and lock release | Removed last when cleanup succeeds | Required |
| `--all --dry-run` | Shown as removable | Shown | Shown | Shown | Shown | Not required; nothing removed |
| `--all --confirm-delete-data` | Known fixed files removed; unknown content preserved | Removed | Known logs and rotated logs removed | Known runtime/locks removed after checks | Removed last when cleanup succeeds | Explicit flag |

Normal mode is removal of the **program**, not data. `--all` is irreversible cleanup of the **application and data**. They must not be mixed, and normal mode cannot “silently” become `--all`.

The interface is considered safe for OpenWrt: it requires no extra packages, uses no `eval`, and irreversibility is closed by an exact phrase and a separate flag for non-interactive runs. No additional modes are added. `--all` is a special preparation of a clean installation, not a replacement for verifying a standard APK upgrade: APK upgrade must preserve data without `--all`.

### 7.2. Common preconditions

1. Root.
2. `/etc/vpnmanager-test/manifest.json` exists, is a regular file, not a symlink, `0600 root:root` (or fixable permissions on a root-owned file).
3. Manifest valid per section 6; `manifest_version = 1`; `status` not `removing`/`partial-remove` without special recovery. `partial-remove` with preserved `preserved` allows only reporting 8 and is not considered an installed build.
4. `build_id`/`version` readable; manifest does not reference forbidden paths.
5. Package `vpnmanager` not installed via APK. If installed — refusal 4 with instruction to use `apk del`/APK lifecycle; do not delete package-owned files.
6. No target file belongs to APK. Ownership check — before any deletions.
7. No unknown/orphaned Xray, lock not held by unknown owner.
8. No second `/usr/sbin/vpnmand` not belonging to the test procd instance.
9. Sufficient rights to delete; symlink components of paths must not allow exiting allowed directories.

If manifest is absent — normal removal cannot reliably determine payload. This is not a reason to delete “by names”: refusal 6. Exception only for `--all` in a completely clean state: if `/etc/vpnmanager`, `/etc/vpnmanager-test`, logs, runtime and locks are absent, an idempotent no-op with exit 0 is allowed; if data exists — refusal 6.

### 7.3. Normal removal: sequence

1. Preflight and manifest check.
2. Build the plan: only `files[]` with `state = installed`/`pending`; for each — actual SHA, ownership, symlink.
3. If a file changed after installation (SHA ≠ manifest):
   - **do not delete**;
   - preserve;
   - mark `preserved` in the report and manifest;
   - result — exit 8 (partial), even if other files removed;
   - manifest **not removed**: it remains proof of which file was preserved and why;
   - report must state that the owner should compare/preserve the file and delete it manually or confirm `--all` (if allowed), then repeat removal.
4. If a file is absent — treat as already removed, not an error.
5. If a file is APK-owned or path became symlink/directory — refuse the operation before deletion (code 4), do not delete partially.
6. Stop the test service if running:
   - if `/etc/init.d/vpnmanager` itself changed relative to manifest, do not execute it; Refuse 4 before stop/removal (owner must restore standard init or confirm manual stop);
   - determine that the procd instance belongs to Test Build (init script from manifest, command `vpnmand`, no APK);
   - call `/etc/init.d/vpnmanager stop`;
   - verify actual termination of `vpnmand` (not only `stop` code) within 20 s;
   - verify absence of Xray started by this instance and lock release;
   - on failure — Refuse 5, delete nothing.
7. Delete payload files in reverse installation order: binaries/init/LuCI/ACL/defaults/keep.d/logrotate; each only if path is not a symlink and ownership confirmed.
8. Delete empty `created_dirs` created by installation if empty; do not delete non-empty ones and do not delete system directories.
9. Delete rc.d autostart links if they point exactly to Test Build init `/etc/init.d/vpnmanager`; do not delete foreign links and do not use a mask.
10. Remove only the exact `# vpnmanager-logrotate` line from `/etc/crontabs/root`; preserve every unrelated line and keep an empty crontab file. Reload a running `crond`; never start, stop, enable or disable it.
11. If all payload files removed/absent, rc.d links removed and no `preserved` — delete manifest last; delete `/etc/vpnmanager-test/` and `/tmp/vpnmanager-test/` if empty. If there are `preserved`/undeleted targets — set manifest to `partial-remove`, keep it and exit 8.
12. `sync`; print report: removed, preserved (changed), skipped, errors; exit 0 or 8.

Normal removal **does not** delete `/etc/vpnmanager/`, `settings.json`, `xray/config.json`, subscriptions, profiles, devices, audit, `last-good/`, `backup/`, logs, runtime and lock files. If runtime files remain after service stop, this is not a removal error; they will be overwritten/cleared on next start. `--all` deletes them separately.

Normal removal deletes `/lib/upgrade/keep.d/vpnmanager` as Test Build payload. Data remains on disk, but after that `sysupgrade` may not preserve it. The script must warn about this in the final report; to preserve data on the next `sysupgrade` an APK/Test Build with keep.d or a separate backup is needed.

### 7.4. `--all`: what is deleted

`--all` uses an explicit fixed ownership inventory derived from the current storage contract; it does not recursively delete application data directories and does not traverse unknown content. The same inventory and cleanup semantics apply with a valid, missing or unusable manifest.

Known application data files removed as direct regular files (after parent-safety, real-path and APK-ownership checks):

- `/etc/vpnmanager/`: `settings.json`, `settings.candidate.json`, `settings.confirmed.json`, `settings.candidate.lock`, `config.json`, `devices.json`, `devices.json.pre-migration`, `subscriptions.json`, `servers.json`, `profiles.json`, `assignments.json`, `audit.jsonl`, `audit.jsonl.1`, `xray/config.json`, `backup/config.json.pre-migration`. `schema.json` is not in the current storage contract and is not removed.
- `/etc/vpnmanager/last-good/`: only regular direct-child files whose names match the narrow generator rule in §3.2 of the Task 234 instruction: `lg-` + exactly 32 lowercase hexadecimal characters + `.json`, or `lg-` + signed decimal Unix nanoseconds + `-` + signed decimal Unix seconds + `.json` with Go `%d` decimal form (no leading zeros except `0`). The broader `ValidSnapshotID()` grammar is not used as the deletion rule; near-match names, uppercase hex, directories and symlinks are preserved.
- `/tmp/vpnmanager/`: `runtime.json`, `tx/journal.json`, `tx/previous-settings.json`, `tx/previous-xray.json`, `tx/previous-marker.json`.
- `/var/run/vpn-manager/`: `xray.lock`, `xray.pid`, `subscriptions.lock` (removed after confirmed stop/lock release).
- `/var/log/vpnmanager/`: `vpnmanager.log`, `xray/access.log`, `xray/error.log` and the corresponding rotated `.1.gz` names from the logrotate configuration.
- `/tmp/vpnmanager-test/`: fixed staging files derived from `testbuild_sources` under the Test Build layout; unknown staging files are preserved.
- `/etc/vpnmanager-test/manifest.json`: removed last; direct-child entries other than `manifest.json` (such as `.manifest-*` and `manifest.json.tmp.*`) are preserved as unknown content.
- Test Build payload files from the validated manifest or the fixed payload allowlist, exact owned `rc.d` links and the exact owned cron line under `/etc/crontabs/root`.

Known directories (`/etc/vpnmanager/xray`, `/etc/vpnmanager/backup`, `/etc/vpnmanager/last-good`, `/etc/vpnmanager`, `/tmp/vpnmanager/tx`, `/tmp/vpnmanager`, `/var/run/vpn-manager`, `/var/log/vpnmanager/xray`, `/var/log/vpnmanager`, `/etc/vpnmanager-test`, `/tmp/vpnmanager-test` and known staging parents) are removed only with non-recursive `rmdir`, deepest first, and only when empty.

`--all` **does not** delete:

- files belonging to an APK;
- unknown files, symlinks, directories or unsupported object types, including `.tmp-*` in application storage, `.xray-*.json` under `/tmp/vpnmanager/`, `.manifest-*` and `manifest.json.tmp.*` under `/etc/vpnmanager-test/`, and `.vpnmanager-cron-*` under `/etc/crontabs/`;
- near-match or invalid snapshot names, or matching-name symlinks/directories in `last-good/`;
- contents of external paths pointed to by symlinks;
- system directories, all of `/tmp`, nftables rules, network settings;
- user data outside `/etc/vpnmanager/` (for example third-party backup copies).

Known files are still removed when unknown siblings exist. If unknown content remains in a managed cleanup directory, cleanup is incomplete: the directory and manifest/recovery information are preserved, no success message is printed, and the script exits 8. After the unknown content is removed manually, a retry completes safely. Missing or unusable manifests never broaden cleanup and no replacement recovery marker is invented. Shared system directories such as `/etc/crontabs/` are not scanned; only the exact owned cron line is managed. No recursive deletion or traversal of application data roots and no mountpoint/mountinfo check is used.

### 7.5. `--all`: confirmation

1. Before confirmation, print the full plan: each file, each directory, logs, runtime, locks, manifest; changed payload files marked separately as “changed, will be deleted in `--all`”; separately — what will be preserved (APK-owned, unknown, symlink targets).
2. Explicitly warn that known VPN Manager data files under `/etc/vpnmanager/` will be removed, including settings, subscriptions, profiles, devices, audit, backups and Xray configuration; unknown files and content are preserved; changed Test Build files listed in the manifest will also be deleted; and this is irreversible.
3. Interactive mode (`stdin` is TTY, `--confirm-delete-data` not given): request the exact phrase `DELETE /etc/vpnmanager`. Comparison — after removing only the trailing newline; no case folding, no trimming spaces, no partial match. Wrong phrase, empty input, EOF — refusal 7, no changes. One attempt, no “try again” loop.
4. Non-interactive mode (`stdin` not TTY) without `--confirm-delete-data` — refusal 7 before any changes. Do not read confirmation from a pipe and do not treat `yes` as confirmation.
5. `--confirm-delete-data` — the only way to confirm non-interactively; the flag does not cancel preflight and does not allow APK-owned/unknown files.
6. After successful confirmation — do not ask again. Dry-run never requires confirmation.
7. Any preflight error — before confirmation; confirmation is not “consent to everything”, it does not cancel checks.
8. Confirmation is not permission to delete unknown files, APK-owned files, symlink targets or paths outside allowed directories.


### 7.6. `--all`: sequence

1. Preflight per section 7.2.
2. Show the plan and obtain confirmation (section 7.5).
3. Write `status = "removing"` into manifest (atomically) — intent log.
4. Stop the service per section 7.3.6. If stop fails — Refuse 5 before data deletion.
5. Verify that Xray stopped and lock released; if not — refusal 5, do not touch data.
6. Preflight every known candidate file before destructive mutation: parent-safety, real-path type, root ownership and APK ownership. A known path that is a symlink, non-regular object or APK-owned/unknown-owner object refuses (4) before any deletion. Unsafe parent components refuse (4).
7. Remove known application data, log, runtime and lock files as explicit direct paths per section 7.4 (the same inventory whether the manifest is valid, missing or unusable). Never use recursive deletion, wildcard content removal, `find` over data roots or symlink following. For `last-good/`, remove only regular direct-child files matching the narrow snapshot rule in section 7.4; preserve matching-name symlinks/directories, near-match names and unknown content.
8. Remove Test Build payload per section 7.3.7 (valid manifest) or the fixed payload allowlist (missing/unusable manifest).
9. Remove the owned include/firewall admission effect where present, reload the native firewall, and verify the exact owned admission rule is absent.
10. Remove known staging files under `/tmp/vpnmanager-test/`. Preserve unknown staging files and unknown entries under `/etc/vpnmanager-test/` (other than the manifest).
11. Remove known parent directories only with non-recursive `rmdir`, deepest first, and only when empty. If unknown content or leftover known files remain in a cleanup directory, print no full-success message, retain `/etc/vpnmanager-test/manifest.json` (valid manifest gets `partial-remove`; an unusable manifest is preserved byte-for-byte; no replacement marker is invented), and exit 8. After manual removal of the unknown content, a retry completes safely.
12. Delete exact owned rc.d autostart links only if they point to Test Build init.
13. Delete `created_dirs` only if empty.
14. Remove only the exact owned cron line from `/etc/crontabs/root`; shared `/etc/crontabs/` is not scanned and `.vpnmanager-cron-*` files are preserved.
15. Delete `manifest.json` last, only when all known cleanup and verification steps succeeded; then remove `/etc/vpnmanager-test/` with `rmdir` only if empty. On cron/finalization failure the manifest is retained for retry.
16. `sync`; print honest report: what was deleted, what was preserved, what remains, which errors. Never print a full-success message when cleanup is incomplete.
17. Exit 0 on full success; 8 on partial deletion or incomplete cleanup; 5 on stop error; 4 on ownership/APK/symlink conflict before deletion.

### 7.7. Ownership boundaries and symlinks

- Ownership check: path + APK ownership + manifest + actual file type. A manifest alone is insufficient.
- If `apk info -W <path>` shows an owner — the file is APK-owned; do not delete it. If the utility is unavailable/does not support the syntax — `[Т]`; when in doubt — Refuse 4.
- If `vpnmanager` is installed as an APK — Refuse 4 entirely, even if a manifest exists. One cannot safely distinguish “Test Build over APK”; first remove the APK normally.
- If a file is in the manifest but the path is outside allowed directories and Test Build ownership is not proven — Refuse 4; do not delete “by manifest”.
- If the target path is a symlink: do not follow it; for payload a symlink means a conflict (Refuse 4); inside application data roots and staging, symlinks are preserved as unknown content (including symlinks whose names match the snapshot rule), are never traversed and their targets are never touched.
- If a parent directory is a symlink outside known system ones (`/var` → `/tmp`, `/var/run` → `/tmp/run`) — Refuse 4: the path may lead outside.
- Do not use `rm -rf /etc/vpnmanager/*`, `rm -rf /tmp/*`, `find / -name 'vpn*' -delete`, `pkill -f xray`, `killall xray`. Only explicit paths from the plan.
- An rc.d link is deleted only if `readlink` points exactly to `/etc/init.d/vpnmanager` and this init belongs to the Test Build; otherwise the link is preserved and reported.
- Do not kill processes by name. Stopping is only via verified init/procd or the confirmed application lifecycle.

### 7.8. Changed files

| Mode | Payload file changed | Data file changed |
|---|---|---|
| normal | Preserve, report, exit 8 | Do not touch (data) |
| `--all` | Delete if in a valid manifest, path allowed, not APK-owned; show in dry-run | Delete only known fixed inventory files; unknown files, symlinks and nested content are preserved; show in dry-run |

“Changed” means actual SHA ≠ manifest SHA. For `--all` the change is not a prohibition, but it does not cancel the ownership check. For normal mode the change is a signal that the file may have been configured manually; automatic deletion is forbidden. Exception — a changed `/etc/init.d/vpnmanager`: it cannot be safely executed to stop the service, so the operation refuses with 4 before deletion instead of trying to delete the other files.

### 7.9. Active state

Before deletion determine:

- whether `vpnmand` is running (actual process and procd instance);
- whether the test procd instance is registered and whether its command/paths match the manifest;
- whether Xray exists started by this instance and who holds the lock;
- whether the binary being removed is used by a process (`/proc/*/exe`, `fuser`/`lsof` if available);
- whether there is APK ownership or signs of an operational installation.

If the service is registered in procd, stopping is `/etc/init.d/vpnmanager stop` followed by process verification. A successful `stop` exit code does not prove termination: check PID/state. If the process did not terminate within 20 s — Refuse 5, delete nothing. Xray is stopped only through the confirmed application lifecycle; an orphaned Xray — Refuse 5, do not kill.

Policy inspection is tri-state: PRESENT (command succeeded, valid expected structure, owned resource found), ABSENT (command succeeded, valid expected structure, owned resource absent), UNKNOWN (command failure, malformed JSON, missing tool, parser failure or unexpected JSON structure). UNKNOWN and PRESENT both block installer/remover before destructive changes and manifest changes. Structural checks use only minimal native `jsonfilter -t` checks; valid empty collections are ABSENT, valid foreign records and extra fields are accepted, and no custom parser or schema matrix is used.

### 7.10. Interruption and re-run

| Moment | State | Behaviour |
|---|---|---|
| Before confirmation | Nothing changed | Re-run is safe |
| After `removing`, before data deletion | Manifest `removing`; data intact | Re-run: preflight, confirmation again (for `--all`), continue per plan |
| During data deletion | Some known files deleted; unknown content preserved | Manifest `removing`/`partial-remove`; re-run deletes only explicit known paths/files, never recurses or follows symlinks; non-empty directories due to unknown content give exit 8 and can be retried after manual removal |
| After data, before payload | Data deleted; payload intact | Re-run deletes payload and manifest |
| After payload, before manifest | Payload deleted; manifest present | Re-run safely finishes manifest deletion |
| `preserved` present (changed payload) | Manifest `partial-remove`; changed file in place | Re-run: do not delete `preserved`, report 8 and keep manifest; owner decides the file's fate |
| After manifest | Application absent | Re-run: manifest absent; normal mode — no-op/refusal 6; `--all` — no-op with “clean” message (not an error) |
| Power loss | Leftovers possible | Manifest last guarantees diagnosability; re-run must not treat partial state as full success |

Re-running `--all` after successful cleanup: if manifest and data are absent, this is an idempotent no-op with exit 0 and a message that there is nothing to clean. Each incomplete retry keeps the manifest/recovery information. If the manifest is absent but known data exists, normal removal refuses 6; `--all` uses the explicit fixed inventory and the same ownership, policy, confirmation and partial-cleanup rules, and does not invent a manifest.

### 7.11. Removal errors

| Condition | Code | Changes |
|---|---|---|
| Invalid arguments/combination | 2 | None |
| No root, no utilities, no space | 3 | None |
| APK installed, APK-owned path, unknown owner | 4 | None |
| Active process, lock, orphaned Xray, stop timeout | 5 | None |
| Manifest absent/invalid/inconsistent | 6 | None |
| No confirmation for `--all` | 7 | None |
| Changed file preserved (normal mode) | 8 | Payload partially removed; data intact |
| IO failure/partial removal | 8 | Manifest `partial-remove`; list of leftovers |

## 8. APK lifecycle

### 8.1. General model

APK `vpnmanager` ships (the complete and maintained list is Appendix A.1):

- `/usr/sbin/vpnmand`, `/usr/bin/xray`;
- `/etc/init.d/vpnmanager`;
- `/usr/share/vpnmanager/defaults/settings.json`;
- `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json`;
- `/usr/share/luci/menu.d/luci-app-vpnmanager.json`;
- the five LuCI views under `/www/luci-static/resources/view/vpnmanager/`
  (`overview.js`, `profiles.js`, `subscriptions.js`, `logs.js`, `server.js`)
  and the shared timestamp helper `datetime.js` (Task 146 follow-up);
- `/lib/upgrade/keep.d/vpnmanager`;
- `/etc/logrotate.d/vpnmanager` (0644, Task 140);
- one marked line in `/etc/crontabs/root` (`# vpnmanager-logrotate`, Task 144), managed by `postinst`/`postrm`; it is not package payload and every unrelated line is preserved;
- package hooks, if needed.

There is no ucode controller in the package. The LuCI menu model of OpenWrt 25
resolves each menu entry of type `view` directly to a JavaScript file; a second
controller would add a duplicate menu node. The stage 1 placeholder
`luci/ucode/controller.uc` was removed in Task 114 for that reason.

APK **does not** ship `/etc/vpnmanager/settings.json`, `/etc/vpnmanager/xray/config.json`, subscriptions, audit, backup, logs and runtime. These files are created by the application.

### 8.2. First installation

**Expected result:** files installed; autostart enabled per Q-1; `settings.json` created by Bootstrap/Storage on first initialization; service started; no data except defaults/first start created.

**Role of APK hooks.** In OpenWrt 25.12.6 `package-pack.mk` generates `post-install`, which calls `default_postinst`, then user `postinst-pkg` (if present). `default_postinst` for non-offline installation:

1. creates package user/group;
2. performs `enable` for init scripts (if not upgrade);
3. performs `start` for init scripts.

User `postinst-pkg` in this scheme runs **after** `default_postinst`, that is after `enable`/`start`; on upgrade — after `start`, with `PKG_UPGRADE=1`.

**Role of init.d.** `start` prepares only runtime, lock and log directories and launches `vpnmand`; `/etc/vpnmanager` and `settings.json` are created by Bootstrap/Storage during early daemon initialization, so the daemon always sees the configuration. Init does not create `/etc/vpnmanager`, does not create or validate `settings.json` or packaged defaults, and does not refuse to start because of unsuitable defaults. If defaults are missing/damaged, Bootstrap reports an error and the daemon remains in diagnostic mode: `config=Invalid`, readiness false, API available, VPN not enabled. This is a diagnosable state, not a reason to create an empty JSON.

**Order:**

1. APK unpacks files (defaults, init, binaries).
2. `default_postinst` performs `enable` (creates rc.d link) and `start`.
3. `start` prepares runtime, lock and log directories and launches `vpnmand`; `/etc/vpnmanager` and `settings.json` created by Bootstrap/Storage before API opens.
4. `vpnmand` reads configuration, raises API; Xray starts only if `intent != disabled`.
5. User `postinst-pkg`, if present, checks result and does not overwrite data.

Exact order and actual execution on 25.12.6 is `[Т]`; the contract must not depend on whether the hook is called before or after `start`: the init script is self-sufficient, and the hook does not create user data.

### 8.3. Upgrade

**Expected result:** package files updated; `/etc/vpnmanager/` preserved; `settings.json` not overwritten; autostart preserved; service works in consistent state.

**Role of APK hooks.** On upgrade `default_postinst` does not perform `enable` (autostart state preserved), but performs `start`. User `postinst-pkg` receives `PKG_UPGRADE=1` and runs after `start`. Implemented in Task 115: when `PKG_UPGRADE=1` the hook reads the autostart state with the platform-native `/etc/init.d/vpnmanager enabled` (the rc.d link, which `default_postinst` did not change on upgrade):

- enabled before the upgrade: `restart`, so the new binary replaces the running one;
- disabled before the upgrade: `stop`, so a disabled service stays disabled and stopped;
- restart failure: `stop`, then a diagnostic and a nonzero exit, so no unintended process is left running.

On a fresh installation the hook keeps the approved behaviour: `default_postinst` enables and starts the service, and the hook only warns when the service is not running.

**Role of init.d.** `start` does not overwrite existing `settings.json`; if file is damaged — does not replace defaults, daemon reports `ConfigInvalid`. Settings schema is versioned; data migration is a separate task, not No. 71.

**Running service.** During APK unpacking the old `vpnmand` and its child Xray continue running on old inodes; replacing files on disk does not change already running processes. `start` during upgrade may see an already running instance and not replace the process. Therefore explicit `restart` in `post-upgrade`/`postinst-pkg` is mandatory to apply the new binary. Exact procd behavior of `start` over a running instance is `[Т]`.

**If service was disabled for autostart.** `default_postinst` still performs `start` (that is how OpenWrt works), so the service is briefly started during the transaction. The hook then stops it, because the rc.d link is absent. After the upgrade the service is disabled and stopped, and autostart remains disabled. This is not "enabling autostart"; it is standard package behavior plus one `stop` in the package hook. No. 71 does not change `default_postinst`. Task 140 adds the M-01 invariant: `vpnmand` reads the persistent `intent` before any Xray start; with `intent=disabled`, even a saved configuration or an upgrade-time daemon start never launches Xray. Xray stays stopped for the whole brief start/stop window, and status does not report `DISABLED_BY_USER` while Xray is running.

### 8.4. Normal APK removal

**Expected result:** service stopped and disabled; package files removed; `/etc/vpnmanager/` preserved; logs/runtime are not persistent data.

**Role of APK hooks.** In 25.12.6 `pre-deinstall` calls `default_prerm`, then user `prerm-pkg`. `default_prerm`:

- performs `disable` for init scripts (on normal removal, not upgrade);
- performs `stop` for running services.

User `prerm-pkg` runs after this; implemented in Task 115 and hardened in Task 140: verify `pidof` and `flock` availability, that `vpnmand` and `xray` are not running, that the lock path is a regular non-symlink file and not held, and that the PID file is a regular non-symlink file with strict decimal content, not naming a live `/proc/<pid>`. Any live or ambiguous state — foreign process, orphan, invalid PID/lock, held lock, missing prerequisite tool — causes a fail-closed refusal (exit 1) and preserved data; the hook never kills a process and never deletes PID, lock or data files. Do not delete data in `prerm`/`postrm`.

**Role of init.d.** `stop` terminates `vpnmand`; `disable` only removes the rc.d link, does not stop the process. After package removal no init script exists; `vpnmand` must not remain running. If `stop` did not work, `prerm-pkg` must detect it.

**Data.** `/etc/vpnmanager/` and `settings.json` are not part of APK conffiles and are not removed by the package manager. The package must not declare them as conffiles or payload. Data deletion is a separate explicitly confirmed administrative operation; in v1 no separate tool for APK is designed (`[О]`).

**Owner decision (20.12.2026, Task 167; `analysis/14` §1.6, `analysis/169`).** The C-11 target result on OpenWrt 25.12.6 `apk-tools 3.0.5` remains historically **FAIL**: the `pre-deinstall` script detects unsafe state and exits non-zero, but `apk-tools` ignores that exit in the purge path, so the expected cancellation of package-file removal is not met. The owner classifies this as an external `apk-tools` platform issue, not a VPN Manager implementation defect, and accepts it as an external platform limitation for the current development stage; the original requirement is not marked PASS. The hook-level contract above remains in force (detect, print a refusal, exit non-zero, never kill by PID file, never delete lock/PID/data), but the package manager does not enforce the refusal. Residual risk is retained: an unsafe `apk del` can remove package files and return 0 while a live process remains until stopped manually; data and logs are preserved. No product workaround or `apk-tools` change is authorized. Until release, verify package lifecycle with the test-install/test-uninstall workflows; reassess target package-manager behavior before release without assuming a fix. Test-install/test-uninstall and synthetic upgrade mechanics do not replace `apk` platform behavior verification for release. Phase 4 was accepted by the owner with this explicitly accepted external limitation on 20.12.2026 (Task 169; `analysis/14` §1.7, `analysis/173`); the C-11 historical FAIL is not relabelled PASS and acceptance does not claim the defect is fixed.

### 8.5. APK reinstallation

**Expected result:** existing `/etc/vpnmanager/` and `settings.json` are used; data is not considered a "fresh installation"; autostart enabled per Q-1; service starts.

**Behavior.** After `apk del` data remains. A new `apk add` is a first installation for the package manager: `default_postinst` will perform `enable` and `start`. Init will see the existing `settings.json` and will not overwrite it. The daemon will read the data; if JSON is damaged — `ConfigInvalid`, without automatic defaults.

**Autostart.** The previous autostart state was lost together with the rc.d link during removal. The new installation enables autostart per Q-1. This is consistent with "first installation", but does not preserve the previous `disable`. If the owner requires preserving autostart between removal and installation, a separate solution `[О]` is needed.

### 8.6. Hook order and safe contract

| Hook | Generation in 25.12.6 | Project action | Status |
|---|---|---|---|
| `pre-install` | only if `preinst` exists | not needed | `[Т]` |
| `post-install` | `default_postinst` + `postinst-pkg` | `postinst-pkg`: check/restart on upgrade; do not create data | `[П]` |
| `pre-upgrade` | only if `preinst` exists | not needed | `[Т]` |
| `post-upgrade` | `PKG_UPGRADE=1` + `post-install` | restart when enabled; stop when disabled; stop on restart failure | `[П]` |
| `pre-deinstall` | `default_prerm` + `prerm-pkg` | check stop, refuse on a live process | `[П]` |
| `post-deinstall` | `postrm` | delete nothing | `[П]` |

Actual order and behaviour of APK on 25.12.6 is `[Т]`. The safe contract does not depend on the exact order:

- the init script prepares runtime directories and starts the daemon; persistent data is created by Bootstrap/Storage;
- hooks do not create or overwrite user data;
- hooks do not delete `/etc/vpnmanager/`;
- `prerm` checks stop but does not delete data;
- if a hook did not run, the service is still manageable through init.d.

| Scenario | Role of APK hooks | Role of init.d |
|---|---|---|
| First installation | `post-install`/`default_postinst`: `enable` + `start`; `postinst-pkg` checks | Prepares runtime directories, starts `vpnmand`; `/etc/vpnmanager` and `settings.json` created by Bootstrap/Storage |
| Upgrade | `post-upgrade`/`default_postinst`: `start` without `enable`; `postinst-pkg` performs `restart` when enabled and `stop` when disabled | Does not overwrite settings, starts the new binary after restart |
| Normal removal | `pre-deinstall`/`default_prerm`: `disable` + `stop`; `prerm-pkg` checks | `stop` terminates `vpnmand`; after removal init is absent |
| Reinstallation | As first: `enable` + `start`; data untouched | Uses existing settings, does not replace defaults |

In No. 72 the actual order is verified on the target system: `apk add`, `apk upgrade` (autostart on/off), `apk del`, `apk add` again; `logread`, `running` state, PID/binary version, presence of the rc.d link and unchanged SHA of `settings.json` are recorded. Verification must not be limited to reading `package-pack.mk`: an actual 25.12.6 package is needed.

### 8.7. APK hooks: technical limitations

- `postinst-pkg`/`prerm-pkg` are shell fragments embedded into the generated script; do not rely on `return` outside a function or on arguments that do not exist.
- Do not use `eval`, do not read user JSON in a hook, do not perform network operations.
- Do not call `apk` from a hook. The `xray-core` conflict is package metadata, not a hook: see section 8.8.
- Do not delete data and do not perform `sysupgrade`.
- A hook error must not be masked; but it must not lead to data deletion either.
- The exact mechanism of `PKG_UPGRADE` and availability of `default_postinst`/`default_prerm` functions — `[Т]`.

### 8.8. Conflict with the external `xray-core` package

`CONFLICTS:=xray-core` is kept for the ipk path, but OpenWrt 25.12.6 does not
translate it into apk metadata: `include/package-pack.mk` passes only name,
version, tags, description, arch, license, origin, url, maintainer, provides,
provider-priority, scripts and depends to `apk mkpkg`, and apk-tools 3.0.5
rejects a `conflicts` info field. The apk-native conflict is a negative
dependency, so the package appends `!xray-core` to the generated dependency
list after the package definition:

```make
Package/vpnmanager/DEPENDS += $(comma)!xray-core
```

Verified with the SDK 25.12.6 tool `apk-tools 3.0.5`: the built APK carries
`depends: libc, !xray-core`; with `xray-core` installed, `apk add` refuses the
transaction (`breaks: vpnmanager-0.2.0-r3[!xray-core]`) and installs no
vpnmanager file. The refusal happens before any package script, so no service
starts before the conflict is detected. The package hook does not call `apk`.

Status: `build passed` and `verified in test environment` with the exact SDK
tool; the transaction was not repeated on the target router.

## 9. `sysupgrade` and persistent data

### 9.1. Approved decision

- `/etc/vpnmanager/` is preserved on a normal `sysupgrade`.
- Target file: `/lib/upgrade/keep.d/vpnmanager`.
- Contents: `/etc/vpnmanager/`.
- APK upgrade and normal APK removal do not clear user data.
- `/tmp/vpnmanager/` is runtime, not persistent data.
- Locks and temporary files must not be carried over as active runtime state.

### 9.2. Mechanism

`sysupgrade` reads `/etc/sysupgrade.conf` and files `/lib/upgrade/keep.d/*`; lines are paths to preserve. Exact handling in 25.12.6 (including conffiles/APK and ordering) — `[Т]`.

`/lib/upgrade/keep.d/vpnmanager` contains exactly:

```text
/etc/vpnmanager/
```

File belongs to APK, `0644 root:root`. Test Build includes it in the manifest. On APK removal the file is removed; after that data may not be preserved on the next sysupgrade — this is an expected consequence of removing the package, but must be verified `[Т]`. The same happens after normal `test-remove.sh`: keep.d is removed as payload, data remains, but `sysupgrade` protection disappears; this must be stated explicitly in the script report.

### 9.3. What is preserved and what is not

| Path | Preserved | Comment |
|---|---|---|
| `/etc/vpnmanager/settings.json` | Yes | Persistent settings |
| `/etc/vpnmanager/xray/config.json` | Yes | Persistent Xray configuration |
| subscriptions, servers, profiles, devices | Yes | Inside `/etc/vpnmanager/` |
| audit, `last-good/`, `backup/` | Yes | Inside `/etc/vpnmanager/` |
| `/etc/vpnmanager-test/` | No | Test Build metadata; not user data |
| `/tmp/vpnmanager/` | No | Runtime |
| `/var/run/vpn-manager/` | No | Locks/runtime |
| `/var/log/vpnmanager/` | No (by default) | Logs are not persistent data; `sysupgrade` need not preserve them |
| `/usr/share/vpnmanager/defaults/settings.json` | No | Shipped again by APK |
| `/etc/init.d/vpnmanager` | No | Shipped again by APK |
| `/lib/upgrade/keep.d/vpnmanager` | No | Shipped again by APK |

### 9.4. Verifiable conditions

1. After `sysupgrade` file `/lib/upgrade/keep.d/vpnmanager` is present and contains `/etc/vpnmanager/`.
2. Backup created by `sysupgrade -b` contains `/etc/vpnmanager/` and does not contain runtime/locks.
3. After restore `settings.json` and `xray/config.json` retained content and permissions.
4. Service after boot uses preserved data, not defaults.
5. If `/etc/vpnmanager/` is absent from backup, this is FAIL, not “normal for a test”.
6. Verification is not limited to presence of `keep.d`: it includes actual backup and restore on the target system.

### 9.5. Limitations

- Presence of `keep.d` does not guarantee preservation: `sysupgrade` may account for conffiles/APK and image parameters. Verification on 25.12.6 is mandatory `[Т]`.
- Do not add `/tmp/vpnmanager/` or `/var/run/vpn-manager/` to keep.d.
- Do not preserve lock files as “state”: after boot they must be created anew.
- Do not move audit/backup to separate paths outside `/etc/vpnmanager/`; this would violate the approved layout.

## 10. Errors, exit codes and idempotency

### 10.1. Unified exit codes

Codes are unified for `tools/test-install.sh` and `tools/test-remove.sh`.

| Code | Name | Meaning | Destructive actions |
|---|---|---|---|
| 0 | `OK` | Success or idempotent no-op | Only allowed ones performed |
| 1 | `UNEXPECTED` | Unforeseen error not classified below | Operation stopped; rollback if possible; do not blindly retry |
| 2 | `USAGE` | Invalid arguments/mode combination | None |
| 3 | `PRECONDITION` | No root, wrong architecture/OS, missing utilities/space, invalid build source | None |
| 4 | `OWNERSHIP_CONFLICT` | APK-owned file, installed APK `vpnmanager`, unknown owner, version/path conflict | None |
| 5 | `ACTIVE_STATE` | `vpnmand`/Xray running, lock held, orphaned process, stop timeout | None |
| 6 | `MANIFEST_INVALID` | Manifest absent, damaged, inconsistent, non-conforming to schema | None |
| 7 | `NOT_CONFIRMED` | `--all` without confirmation/wrong phrase/non-interactive without flag | None |
| 8 | `PARTIAL` | Operation performed partially; changed file preserved; leftovers after failure | Only already performed allowed steps; manifest preserved |

Rules:

- code 0 is never returned if a process, file or lock that the plan required to stop/remove remains;
- codes 4/5/6/7 always mean “nothing changed” (except diagnostic messages);
- code 8 must be accompanied by a list of completed/uncompleted steps;
- code 1 is not used instead of a more precise code; it is the last resort;
- messages go to stderr, concise, prefixed `vpnmanager-test:`; no secrets or settings contents.

### 10.2. Diagnostic format

```text
vpnmanager-test: <ERROR|WARN|INFO>: <code>: <short message>
vpnmanager-test: action: <what done/not done>
vpnmanager-test: next: <safe next action>
```

Do not print full `settings.json`, subscription tokens, SIDs, keys, URLs with credentials. Paths and SHA may be printed.

### 10.3. Mandatory situations

| Situation | Code | Behaviour |
|---|---|---|
| Missing manifest | 6 (ordinary) / 0 cleanup or refusal (`--all`) | Ordinary removal refuses without guessing; confirmed `--all` uses only the six fixed managed roots and the fixed payload allowlist after safety checks (Task 230) |
| Invalid JSON/schema/duplicates/extra fields | 6 | Refuse before changes |
| Inconsistent manifest (`installed` + `pending`, data path, duplicate) | 6 | Refuse |
| SHA mismatch of payload file | 8 (normal removal: preserve) / 0 after `--all` removal / 3 for build source | Do not mask; normal — `preserved`; `--all` — explicitly in dry-run |
| APK-owned target file | 4 | Do not delete/overwrite; `apk` instructions |
| Installed APK `vpnmanager` | 4 | Refuse entirely; standard APK lifecycle |
| Installed `xray-core` | 4 during Test Build install | Do not install over; conflict |
| Insufficient space before operation | 3 | No changes |
| Insufficient space during operation | 8 | Rollback/partial; keep manifest |
| Missing required utility | 3 | No changes; list missing |
| Active `vpnmand`/Xray | 5 | Stop only confirmed test instance; otherwise Refuse |
| Held lock | 5 | Do not kill holder; Refuse |
| Orphaned Xray | 5 | Refuse, even `--all` |
| Damaged `settings.json` | Not a script code | Daemon: `ConfigInvalid`; scripts do not overwrite; `--all` deletes only after stop |
| Defaults preparation failure | Init start: nonzero exit | Do not create empty settings; package remains installed |
| procd stop failure | 5 | Refuse; do not delete files |
| Power/process interruption | 8/no code | Manifest last; on next run — recovery/refusal |
| `--all` without confirmation | 7 | No changes |
| `--all` with unknown owner | 4 | No changes |
| `--all` with orphaned Xray | 5 | No changes |
| `--all` with APK | 4 | No changes |
| Repeated `--all` after cleanup | 0 | No-op, report “clean” |
| Repeated normal removal after cleanup | 6 | Manifest absent; safe refusal, no changes |

### 10.4. Idempotency

| Operation | Re-run | Result |
|---|---|---|
| `test-install.sh` same build, all matches | No-op | 0; files/manifest unchanged |
| `test-install.sh` same build, files changed | Refusal | 4; do not overwrite |
| `test-install.sh` different version | Refusal | 4; remove first |
| `test-install.sh` after `partial-install` | Recovery only by valid manifest | 0/8; no guessing |
| `test-remove.sh` normal after success | Manifest absent | 6; safe refusal |
| `test-remove.sh` normal after `partial-remove` with preserved | Manifest present; changed file preserved | 8; do not remove preserved; manifest remains |
| `test-remove.sh --all` after success | All absent | 0; no-op |
| `test-remove.sh --all` with leftovers and valid manifest | Continue | 0/8; only allowed paths |
| `init start` with running instance | Standard procd behaviour | Do not create second instance; verify `[Т]` |
| `init stop` when stopped | Standard behaviour | Not an error for removal; verify `[Т]` |
| `init reload` without changes | No-op | 0; no restart |
| `apk add` after `apk del` | New installation | Data preserved; autostart enabled |
| `apk upgrade` repeated | Standard package manager | Data preserved; restart |

### 10.5. Partial execution

1. Any partial operation leaves manifest in `partial-install`/`partial-remove` (if manifest still exists) and prints a list of leftovers.
2. Code 0 must not be returned if the plan was not completed.
3. Re-run uses manifest as a log but checks actual state; manifest is not an unconditional permission.
4. If ownership/state changed since the plan, operation stops before the next destructive step and returns 4/5/6.
5. Automatic rollback is allowed only for files created by this operation and confirmed by manifest. Rollback of user data is not performed.

### 10.6. Automatically fixable vs requires intervention

| Situation | Automatic | Owner only |
|---|---|---|
| Permissions `0700`/`0600` on root-owned directory/file | Yes, `chmod` | — |
| Missing `settings.json` with defaults present | Yes, Bootstrap/Storage creates atomically on first init | — |
| Empty `created_dirs` after removal | Yes, delete | — |
| Damaged `settings.json` | No | Yes, restore/delete manually or `--all` |
| APK-owned conflict | No | Yes, `apk del`/APK lifecycle |
| Orphaned Xray | No | Yes, stop manually/confirmed procedure |
| Unknown file | No | Yes, classify |
| Invalid manifest | No | Yes, reinstall/restore |
| procd stop failure | No | Yes, diagnostics |
| Power loss | Partly: re-run per manifest | If ownership unclear — owner |

## 11. Scenario matrix and criteria

Each scenario must be executed in No. 72 on the target system or in a controlled environment with recorded preconditions, actions, results and evidence. Scenarios 1–13 and 21–30 relate to Test Build; 14–17 to APK; 18 to sysupgrade; 19–20 to service.

| No. | Scenario | Preconditions | Actions | Expected result | Evidence |
|---|---|---|---|---|---|
| 1 | Clean Test Build installation | No APK `vpnmanager`/`xray-core`, no manifest, no Test Build files, no `/etc/vpnmanager` | `test-install.sh`; then manual `start` | Payload installed to approved paths; manifest `installed`; autostart not enabled; service works after manual start; `settings.json` created from defaults | `sha256sum`, manifest, `ls -l /etc/rc.d`, `running`, log |
| 2 | Test Build `--dry-run` | Valid source; system without Test Build | `test-install.sh --dry-run` | Plan printed; no file/directory/manifest/rc.d created; exit 0 | Snapshot `find`/`stat` before and after; empty diff |
| 3 | Reinstallation of same version | Same build installed; manifest `installed`; files match | `test-install.sh` | No-op; exit 0; files and manifest unchanged | SHA before/after; manifest mtime |
| 4 | Installation of different version without removal | Version A installed; source B | `test-install.sh` | Refusal 4; files A unchanged; data intact | Exit code; SHA; manifest A |
| 5 | Installation after successful `test-remove.sh` | Normal removal performed; `/etc/vpnmanager` preserved | `test-install.sh`; `start` | Payload restored; data and settings preserved; new manifest | Compare `settings.json`; manifest; running |
| 6 | Conflict with APK-owned file | APK installed, or target path belongs to APK | `test-install.sh` | Refusal 4 before changes; APK files untouched | `apk info -W`; SHA; exit |
| 7 | Conflict with unknown existing file | Target path exists, not in manifest, APK ownership not proven | `test-install.sh` | Refusal 4; file preserved; clear instructions | Exit; file SHA; no manifest |
| 8 | File changed after installation | Test Build installed; payload file changed manually | `test-remove.sh` | Changed file preserved; others removed; exit 8; manifest `partial-remove` preserved; report `preserved`; data intact | SHA; file in place; manifest/report |
| 9 | Missing or invalid manifest | Data/Test Build present; no manifest / broken JSON / inconsistency | `test-remove.sh` (normal and `--all`) | Refusal 6; nothing removed; data intact | Exit; file snapshot |
| 10 | Interrupted installation and recovery | Break after manifest `installing`/some files | Re-run `test-install.sh` | Recovery/rollback per manifest; no partial target file; exit 0/8 with report | Manifest states; SHA; log |
| 11 | Normal removal preserving data | Test Build installed; settings/subscriptions/audit/backup present; autostart not enabled | `test-remove.sh` | Payload and manifest removed; `/etc/vpnmanager/` fully preserved; service stopped; no Test Build rc.d links | Data snapshot before/after; exit; manifest absent |
| 12 | Removal with running daemon/Xray | Service running, Xray active | `test-remove.sh` | Service stopped, Xray terminated, payload removed, data intact; on failure — Refuse 5 | `running`; PID; lock; exit |
| 13 | Removal with held lock | `xray.lock` held | `test-remove.sh` | Refuse 5; nothing removed; lock/process untouched | `flock`/PID; exit; files |
| 14 | First APK installation | Clean system, no data | `apk add` | Files installed; autostart enabled; settings created from defaults; service started; only initial data | `apk info`; rc.d; settings; running |
| 15 | APK upgrade with autostart on and off | Version A; data present; two runs: enable/disable | `apk upgrade` | Data preserved; settings not overwritten; autostart unchanged; new binary running; service in consistent state | Data SHA; rc.d; `vpnmand -version`; running |
| 16 | APK removal preserving data | APK installed; data present | `apk del` | Service stopped/disabled; package files removed; `/etc/vpnmanager/` preserved | `apk info`; data snapshot; rc.d |
| 17 | Reinstall APK with existing data | After `apk del` data remained | `apk add` | Data used; settings not overwritten; autostart enabled; service started | Data snapshot; rc.d; running; log |
| 18 | `sysupgrade` and backup contents | Data present; keep.d installed | `sysupgrade -b` (controlled environment, no firmware) | Backup contains `/etc/vpnmanager/`, does not contain runtime/locks; after restore data intact | Archive listing; SHA; contents |
| 19 | Start with `intent=disabled` | Service running; intent disabled | `start`/`status` | `vpnmand` running, API available, Xray not started, VPN not enabled | `running`; Xray PID absent; API Snapshot |
| 20 | `vpnmand` crash, respawn, no second Xray | Service running, Xray active | Kill `vpnmand` (SIGKILL) | procd respawns; old Xray not left as second instance; if orphaned Xray — `ENGINE_DOWN`, no second process; after 5 crashes — stopped | PID; procd log; `pgrep`; lock |
| 21 | `--all --dry-run` | Data and Test Build present | `test-remove.sh --all --dry-run` | Full list of files/directories/logs/runtime/locks; nothing removed; exit 0 | Output; file snapshot |
| 22 | `--all` full cleanup | Data and Test Build present; confirmation | `test-remove.sh --all` + phrase | `/etc/vpnmanager/`, logs, runtime, locks, payload, manifest, Test Build rc.d links removed; service stopped; clean state | `find`; exit; manifest absent |
| 23 | `--all` without confirmation (interactive) | TTY; data present | `test-remove.sh --all`; wrong/empty phrase | Phrase requested; refusal 7; nothing removed | Output; snapshot; exit |
| 24 | `--all` without `--confirm-delete-data` (non-interactive) | stdin not TTY; data present | `test-remove.sh --all` | Refusal 7 before changes; nothing removed | Exit; snapshot |
| 25 | `--all` with installed APK | APK `vpnmanager` installed | `test-remove.sh --all` | Refuse 4; package-owned files and data untouched | Exit; `apk info`; SHA |
| 26 | `--all` with changed Test Build file in manifest | Payload file changed; manifest valid | `test-remove.sh --all` | File removed if not APK-owned; shown in dry-run; exit 0 | Dry-run output; SHA; file absent |
| 27 | `--all` with unknown file outside `/etc/vpnmanager/` | File outside allowed directories, not in manifest | `test-remove.sh --all` | File preserved; conflict reported; only allowed targets removed; exit 0/8 per policy | File snapshot; report |
| 28 | `--all` with invalid manifest | Manifest broken/absent, data present | `test-remove.sh --all` | Refuse 6; nothing removed; data intact | Exit; snapshot |
| 29 | Repeated `--all` after cleanup | `/etc/vpnmanager`, manifest, logs, runtime absent | `test-remove.sh --all` | No-op 0 “clean”; nothing created/removed | Exit; snapshot |
| 30 | Interrupted full cleanup and re-run | Break after `removing`/part of data | Re-run `--all` | Continue only on allowed paths; no symlink escalation; exit 0/8; report | Manifest state; snapshot; log |
| 31 | Unexpected Xray child termination while `vpnmand` alive (D-16) | `vpnmand` running, API/ubus available, Xray running and managed by Xray Manager, VPN policy applied, initial PIDs, state and network rules recorded | Terminate only the child Xray, not `vpnmand` | 1) `vpnmand` continues with same PID. 2) procd instance `vpnmanager` remains running. 3) API/ubus responds. 4) Xray Manager records the unexpected termination. 5) Core shows `DEGRADED`/`ENGINE_DOWN`. 6) Reason and exit code available for diagnostics in the contract-defined scope. 7) No automatic new Xray appears. 8) No hidden retry, timer-based restart or recovery-triggered Start. 9) Protective routing policy preserved. 10) VPN-intended traffic not automatically moved to DIRECT. 11) `intent` not changed to `disabled`. 12) After explicit administrative action, new start passes normal checks. 13) No second Xray created; singleton/lock observed. | `vpnmand` PID; procd log; API snapshot; lock; `pgrep`; network rules |

| 32 | LuCI artifacts installed completely | Test Build source with the five views and the shared `datetime.js` helper; no legacy controller in the payload | `test-install.sh`; read the menu and ACL files | Menu, ACL, five views and helper installed; every menu view path resolves to an installed file; the server detail page is reachable from the subscriptions page | Installed file list; JSON parse; host check `tools/luci/check-artifacts.js` |
| 33 | Normal removal of LuCI artifacts | Test Build installed; user data present | `test-remove.sh` | Menu, ACL and views removed; `/etc/vpnmanager/` preserved; a changed view is preserved and reported | Exit code; file list; data SHA |
| 34 | Menu, RPC and ACL consistency | Repository state after a Phase 4 UI change | `tools/luci/check-artifacts.js` | Every view is shipped and reachable, every view RPC is in an ACL group, the read group grants no mutation | Script output |
| 35 | LuCI RPC response contract | Every view that declares `expect`; responses with data, a valid empty result and an RPC failure | `tools/luci/check-rpc-contract.js`; the sandbox applies the target `rpc.js` `expect` transformation | A successful non-empty response renders its items; an empty response renders the empty state; a failure renders an explicit error and disables or withholds dependent controls; the test fails when a declaration returns an array to a consumer that reads `result.items` | Script output; a run against the previous view files must fail |

### 11.1. Additional checks mandatory for acceptance

- Scenarios 1–13 and 21–31 on a system copy/controlled stand; 14–18 on target OpenWrt 25.12.6/AX3000T or SDK-compatible environment.
- For `--all` separately verify that after success there is no `/etc/vpnmanager/`, `settings.json`, `xray/config.json`, audit, backup, logs, runtime, locks or manifest.
- For normal removal — that all these data are present and match byte-for-byte/by SHA (except logs, which may be appended).
- For APK — that `apk del` did not delete `/etc/vpnmanager/`; for `apk upgrade` — that `settings.json` did not change.
- For `sysupgrade` — that backup does not contain `/tmp/vpnmanager/` and lock files.
- For `intent=disabled` — that Xray process is absent while API responds.
- For respawn — that after SIGKILL there are not two Xrays and the lock is not held forever.

### 11.2. FAIL criteria

Any of the following is FAIL, not “partial success”:

- `--all` deleted an APK-owned or unknown file outside allowed directories;
- `--all` executed without confirmation;
- normal removal deleted `/etc/vpnmanager/` or its data;
- `test-install.sh` enabled autostart or started the service;
- `test-install.sh`/`test-remove.sh` called `apk add`/`apk del`;
- `apk upgrade` overwrote `settings.json`;
- `sysupgrade` backup does not contain `/etc/vpnmanager/`;
- `intent=disabled` led to Xray start;
- two Xrays remained after respawn;
- script returned 0 with a remaining process/file/lock;
- an error was masked by a success code;
- deletion followed a symlink beyond the allowed directory.

## 12. Approved / established from sources / proposal / requires verification

### 12.1. Approved by owner

| Decision | Source |
|---|---|
| One APK `vpnmanager` with built-in Xray; conflict with `xray-core` | `AGENTS.md` §5; No. 52 |
| `settings.json`, defaults, `xray/config.json`, `/etc/vpnmanager/`, `/tmp/vpnmanager/`, `/var/run/vpn-manager/`, `/var/log/vpnmanager/` | `analysis/52` §9; No. 52 §7.2 |
| `/etc/vpnmanager/` preserved on `sysupgrade`; keep.d | `AGENTS.md` §5; No. 52 §7.4 |
| One procd instance `vpnmand`; Xray is child via Manager/launcher | `AGENTS.md` §5; No. 52 §§9.1–9.7 |
| `intent=disabled` does not stop `vpnmand` | `AGENTS.md` §5 |
| Test Build without APK, manifest, install/remove scripts | No. 52 §17 |
| Three delivery levels and prohibition of bypass | `AGENTS.md` §5 |
| UCI `/etc/config/vpnmanager` not created | `AGENTS.md`; No. 52 |
| Q-1: autostart on first APK installation | No. 52 §17.1; `AGENTS.md` |

### 12.2. Established from sources/repository

| Fact | Source | Limitation |
|---|---|---|
| Historical init script used `config.json` and `/var/lib/vpnmanager` (snapshot before R3) | `files/init.d/vpnmanager` | Outdated; fact after R3 — `settings.json` and `-runtime-dir /tmp/vpnmanager` (§2.1) |
| `respawn 3600 5 5`, `stdout 1`, `stderr 1`, `procd_set_param file`, UCI reload trigger | same | UCI trigger not needed |
| `SIGTERM`/`SIGINT` terminate, `SIGHUP` ignored | `cmd/vpnmand/main.go` | Verified by code, not on router |
| `Core.Stop` 10 s + ubus 5 s | `cmd/vpnmand/main.go` | Need `term_timeout` > 15 s |
| Atomic storage writes | `internal/storage/storage.go` | Persistent directory and its modes created by Bootstrap/Storage; settings needs `0600` |
| Xray Manager/launcher/flock absent | `internal/xray/xray.go` | Contract `[П]`, not fact |
| `tools/`, manifest, defaults absent | repository | Implementation in No. 72 |
| `files/vpnmanager.config` — old UCI | repository | Do not ship |

### 12.3. Proposals of No. 71

| Proposal | Section | Reason |
|---|---|---|
| `term_timeout 20` | 4.2 | Cover 10+5 s plus margin |
| Remove UCI reload trigger | 4.6 | No UCI in v1 |
| `test-install.sh` without `--force`, with fixed source | 5.2 | Security and reproducibility |
| Canonical manifest v1 with `status`/`created_dirs`/`state` | 6 | Recovery and audit |
| Parse manifest without jq/Python/eval | 6.4 | Constrained OpenWrt environment |
| `--all` with phrase and `--confirm-delete-data` | 7.5 | Protection from irreversible deletion |
| Manifest removed last | 7.6 | Diagnosability and recovery |
| `postinst-pkg` restart on upgrade | 8.3 | Guarantee new binary |
| `prerm-pkg` checks stop | 8.4 | Do not leave running process after removal |
| `Pdeathsig` for Xray | 4.7 | Protection from orphaned Xray; verify `[Т]` |
| No separate reset tool for APK | 8.4 | No approved requirement; open question |

### 12.4. Requires verification `[Т]`

- actual order of APK hooks and `PKG_UPGRADE` on 25.12.6;
- behaviour of `apk info -W`/`--who-owns` and availability of `flock`;
- `term_timeout` and actual shutdown time of `vpnmand`/Xray;
- `respawn` after 5 crashes and absence of second Xray;
- preservation of `/etc/vpnmanager/` on `sysupgrade` and backup contents;
- `procd_set_param file` on reload and behaviour when file absent;
- `start` over a running instance;
- `Pdeathsig` on target system;
- `apk upgrade` with autostart disabled;
- data preservation on `apk del` + `apk add`;
- symlink policy `/var` → `/tmp`, `/var/run` → `/tmp/run`;
- logrotate W-15 and need for `/etc/logrotate.d/vpnmanager`.

## 13. Open questions

| ID | Question | Why it cannot be closed in No. 71 | Proposed solution |
|---|---|---|---|
| OQ-71-01 | Automatic recovery of `partial-install` or only rollback? | Requires owner decision on allowing automatic continuation | Recovery only when build matches and manifest valid; otherwise refusal 6 |
| OQ-71-02 | Should `postinst-pkg` return an error if the service did not start after first installation? | Affects success of `apk add`; not agreed | Diagnostics + nonzero exit only on upgrade; on first install — warning, so installation is not broken |
| OQ-71-03 | Preserve autostart between `apk del` and `apk add`? | rc.d link disappears on removal; restoration requires a separate marker | Do not preserve; new installation enables autostart per Q-1 |
| OQ-71-04 | Is a full data cleanup tool needed for APK? | No. 71 has only `test-remove.sh --all` for Test Build; no requirement for APK | Do not design in No. 72; separate administrative procedure |
| OQ-71-05 | What if `/etc/vpnmanager` is a symlink? | May be a deliberate user configuration but breaks ownership | Refuse 4; do not dereference |
| OQ-71-06 | Include `/etc/logrotate.d/vpnmanager` in v1? | Depends on W-15 and actual logrotate | Decide before No. 72; if no — do not ship |
| OQ-71-07 | `/var/run` vs `/tmp/run` and symlink policy | On OpenWrt `/var` is often symlink to `/tmp` | Allow system symlinks, final component must be real directory; verify `[Т]` |
| OQ-71-08 | Exact syntax of `apk info -W` | Not verified on 25.12.6 | Verify in No. 72; if uncertain — Refuse 4 |
| OQ-71-09 | Is `Pdeathsig` needed or is `flock` enough? | Requires Linux/OpenWrt verification | `flock` mandatory; `Pdeathsig` preferred addition |
| OQ-71-10 | Store `BUILD`/`install-manifest.txt` in `/etc/vpnmanager-test/`? | Does not affect security but affects format | Store as diagnostic metadata; main contract is manifest.json |
| ~~OQ-71-11~~ | ~~Exact `vpnmand` flags for runtime/state~~ | **Closed in R3 (No. 75):** `-runtime-dir` implemented, `-config` points to `settings.json`; flag `-state-dir` and `/var/lib/vpnmanager` not used | — |
| OQ-71-12 | Is canonical line-oriented JSON acceptable without a full parser? | Compromise between dependencies and strictness | Accept for trusted manifest; on doubt — refusal 6 |
| ~~OQ-71-13~~ | ~~Who creates `settings.json` on first start — init or Storage?~~ | **Closed:** `settings.json` and directory `/etc/vpnmanager` created by Bootstrap/Storage during early initialization of `vpnmand` before ubus API opens; init prepares only runtime, lock and log directories (No. 52 §9.3) | — |

## 14. Implementation plan for No. 72

### 14.1. Preconditions

- Owner accepted No. 71 and marked decisions on OQ-71-01…13.
- Branch No. 72 created from current `origin/main` containing No. 71.
- Target environment OpenWrt 25.12.6/AX3000T or agreed stand exists; WSL/SDK for build, but build is not part of No. 71.
- Xray Manager/launcher either implemented or their absence explicitly excludes part of scenarios from No. 72 acceptance (a stub must not be presented as a working lifecycle).

### 14.2. Work order

| Stage | Work | Readiness criterion |
|---|---|---|
| 1 | Bring init script to approved paths, add `term_timeout`, remove UCI trigger, prepare runtime directories (`settings.json` created by Bootstrap/Storage) | `start` prepares runtime directories and starts service (`settings.json` created by Bootstrap/Storage), `stop` terminates, `reload` works by file hash; no second instance |
| 2 | **Done in R3:** flags `-config` and `-runtime-dir` fixed, `-state-dir` not used; API unchanged | Daemon reads `/etc/vpnmanager/settings.json`, runtime `/tmp/vpnmanager`; tests pass |
| 3 | Implement Xray Manager/launcher/flock and handling of orphaned Xray | No second Xray; lock; `ENGINE_DOWN` when lock held |
| 4 | Create defaults and `packaging/install-manifest.txt`; build step Test Build | Single source of truth; SHA; `build/test` reproducible |
| 5 | Implement `test-install.sh` per sections 5–6 | Scenarios 1–10; dry-run; manifest; atomicity |
| 6 | Implement `test-remove.sh` per section 7 | Scenarios 11–13, 21–30; confirmation; ownership |
| 7 | Add APK hooks, keep.d, logrotate (if approved) | Scenarios 14–17; hooks do not delete data |
| 8 | Verify `sysupgrade` and backup | Scenario 18; data in backup |
| 9 | Run matrix, record protocol | All 30 scenarios PASS or explicitly BLOCKED with reason |
| 10 | Update documentation/report No. 72 | Traceability, limitations, SHA |

### 14.3. Readiness criteria for No. 72

1. All 30 scenarios executed; no FAIL; BLOCKED have a reason and are not reported as PASS.
2. `test-install.sh` does not enable autostart and does not start the service.
3. `test-remove.sh` by default preserves `/etc/vpnmanager/`.
4. `test-remove.sh --all` deletes settings, subscriptions, profiles, devices, audit, backup, Xray config, logs, runtime, locks, payload and manifest; requires confirmation; has dry-run.
5. APK upgrade preserves `settings.json` and autostart; APK del preserves data; reinstall uses data.
6. `sysupgrade` backup contains `/etc/vpnmanager/` and does not contain runtime/locks.
7. `intent=disabled` does not start Xray.
8. No second procd service for Xray and no second Xray process.
9. All errors have codes; partial operations are not masked.
10. No APK-owned/unknown deletions; symlinks not dereferenced.

### 14.4. What is not in No. 72

- Implementation of DNS, network policy, balancer and health machine beyond already approved.
- New paths, UCI, separate Xray service, own log daemon.
- Changes to U9 architecture or API contracts without a separate task.
- Release Candidate and release publication.

## Appendix A. Path contract

| Path | Type | Owner | Mode | Created by | Removed by normal remove | Removed by `--all` |
|---|---|---|---|---|---|---|
| `/etc/vpnmanager/` | data directory | root:root | 0700 | Bootstrap/Storage | No | Yes |
| `/etc/vpnmanager/settings.json` | file | root:root | 0600 | Bootstrap/Storage | No | Yes |
| `/usr/share/vpnmanager/defaults/settings.json` | defaults | root:root | 0644 | APK/Test Build | Yes (payload) | Yes (payload) |
| `/etc/vpnmanager/xray/config.json` | file | root:root | 0600 | Xray Manager | No | Yes |
| `/tmp/vpnmanager/` | runtime | root:root | 0700 | init/application | No | Yes |
| `/var/run/vpn-manager/` | locks | root:root | 0700 | init/launcher | No | Yes, after stop |
| `/var/log/vpnmanager/` | logs | root:root | 0755 | init/application | No | Yes |
| `/etc/init.d/vpnmanager` | init | root:root | 0755 | APK/Test Build | Yes (payload) | Yes (payload) |
| `/etc/vpnmanager-test/manifest.json` | manifest | root:root | 0600 | test-install | Yes, last | Yes, last |
| `/lib/upgrade/keep.d/vpnmanager` | keep | root:root | 0644 | APK/Test Build | Yes (payload) | Yes (payload) |

`/etc/config/vpnmanager` and `/var/lib/vpnmanager` are intentionally absent from this table: they are forbidden.

### A.1. Installed payload inventory (Task 114)

This table is the maintained inventory of the installed artifacts. It is the
basis of the Test Build allowlist in `tools/lib/common.sh` and of the copy steps
in `tools/build-test.sh`. `tools/luci/check-artifacts.js` fails when the
repository files, the copy steps, the allowlist, the menu view paths and the ACL
file disagree, so a new Phase 4 file cannot be added to the repository and
forgotten in the package.

Class: `immutable` — package content, identical for every installation;
`generated` — produced by the build; `user data` — created and owned by the
application; `runtime` — recreated on start; `test` — Test Build only.

| Installed path | Source / built from | Purpose | Owner | Mode | Class | Installed by | Normal removal | Upgrade / sysupgrade |
|---|---|---|---|---|---|---|---|---|
| `/usr/sbin/vpnmand` | `./cmd/vpnmand` | daemon, API, Xray manager | package `vpnmanager` | 0755 | generated | APK / Test Build payload | removed | replaced on upgrade |
| `/usr/bin/xray` | project build, `XRAY_BIN` | VPN engine | package `vpnmanager` | 0755 | generated | APK payload; Test Build payload (required `XRAY_BIN`, pinned ELF/SHA-256) | removed | replaced on upgrade |
| `/etc/logrotate.d/vpnmanager` | `files/etc/logrotate.d/vpnmanager` | rotation of three logs (`daily`, `minsize 1M`, `compress`, `rotate 1`, `copytruncate`) | package `vpnmanager` | 0644 | immutable | APK / Test Build payload | removed | replaced on upgrade |
| `/etc/crontabs/root` | package hooks / Test Build scripts | one marked line `0 4 * * * /usr/sbin/logrotate /etc/logrotate.d/vpnmanager >/dev/null 2>&1 # vpnmanager-logrotate`; unrelated entries preserved | system file, one owned line | 0600 | system | `postinst` / `test-install.sh` | only the owned line removed | owned line repaired on upgrade |
| `/etc/init.d/vpnmanager` | `files/init.d/vpnmanager` | procd service | package `vpnmanager` | 0755 | immutable | payload | removed | replaced on upgrade |
| `/usr/share/vpnmanager/defaults/settings.json` | `files/usr/share/vpnmanager/defaults/settings.json` | defaults template; never copied over user settings | package `vpnmanager` | 0644 | immutable | payload | removed | replaced on upgrade |
| `/lib/upgrade/keep.d/vpnmanager` | `files/lib/upgrade/keep.d/vpnmanager` | keeps `/etc/vpnmanager/` on `sysupgrade` | package `vpnmanager` | 0644 | immutable | payload | removed | replaced on upgrade |
| `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json` | `luci/acl.d/luci-app-vpnmanager.json` | three rpcd ACL groups | package `vpnmanager` | 0644 | immutable | payload | removed | replaced on upgrade |
| `/usr/share/luci/menu.d/luci-app-vpnmanager.json` | `luci/menu.d/luci-app-vpnmanager.json` | LuCI Services menu nodes | package `vpnmanager` | 0644 | immutable | payload | removed | replaced on upgrade |
| `/www/luci-static/resources/view/vpnmanager/overview.js` | `luci/htdocs/.../overview.js` | overview page, menu target | package `vpnmanager` | 0644 | immutable | payload | removed | replaced on upgrade |
| `/www/luci-static/resources/view/vpnmanager/profiles.js` | `luci/htdocs/.../profiles.js` | profiles page | package `vpnmanager` | 0644 | immutable | payload | removed | replaced on upgrade |
| `/www/luci-static/resources/view/vpnmanager/subscriptions.js` | `luci/htdocs/.../subscriptions.js` | subscriptions and server list page | package `vpnmanager` | 0644 | immutable | payload | removed | replaced on upgrade |
| `/www/luci-static/resources/view/vpnmanager/logs.js` | `luci/htdocs/.../logs.js` | Logs page for the three fixed approved sources; manual refresh, bounded display, read-only ACL (Task 146) | package `vpnmanager` | 0644 | immutable | payload | removed | replaced on upgrade |
| `/www/luci-static/resources/view/vpnmanager/datetime.js` | `luci/htdocs/.../datetime.js` | shared timestamp formatter for Logs/Overview/Subscriptions; router timezone from `luci.getTimezones` active zone, explicit UTC fallback; raw Xray lines untouched (Task 146 follow-up) | package `vpnmanager` | 0644 | immutable | payload | removed | replaced on upgrade |
| `/www/luci-static/resources/view/vpnmanager/server.js` | `luci/htdocs/.../server.js` | server detail page, opened from the server list through a hidden `wildcard` menu node (not shown in the menu) | package `vpnmanager` | 0644 | immutable | payload | removed | replaced on upgrade |
| `/usr/libexec/vpnmanager/vpmtestctl` | `./cmd/vpmtestctl` | E-05 harness | Test Build | 0755 | test | Test Build payload only; removed from the APK payload by `Package/vpnmanager/install` | removed | not in the APK |
| `/etc/vpnmanager/` | application | user data: settings, subscriptions, servers, profiles, assignments, devices, audit, `last-good/`, `backup/`, `xray/config.json` | application (Storage) | 0700 | user data | Bootstrap/Storage on first start | preserved | preserved by `keep.d` |
| `/tmp/vpnmanager/`, `/var/run/vpn-manager/` | init script | runtime and lock directories | application | 0700 | runtime | init script on start | not package-owned; not deleted by `apk del`; `test-remove.sh --all` removes them | recreated on start |
| `/var/log/vpnmanager/` | init script / application | application log directory (`vpnmanager.log` mode 0600 written by `vpnmand`; Xray logs in `xray/`) | application | 0755 | runtime | init script on start; daemon creates the file | not package-owned; not deleted by `apk del`; `test-remove.sh --all` removes it | recreated on start |
| `/etc/vpnmanager-test/manifest.json` | `tools/test-install.sh` | Test Build ownership record | Test Build | 0600 | test | `test-install.sh` | removed last | not in the APK |

## Appendix F. Implementation note (Task 140, 15.12.2026)

This appendix records the Phase 4 corrective implementation; it does not change
normative requirements. Host evidence is in `analysis/140` and the target
evidence matrix in `analysis/141`.

- **M-01:** `intent` from persistent `settings.json` is authoritative; disabled
  intent never starts Xray even with a saved configuration or an upgrade-time daemon
  start. Profile Manager/preflight initialize before Xray; ownership probes run
  before the intent gate; status cannot report `DISABLED_BY_USER` while Xray runs.
- **M-02/M-03:** diagnostics read the running balancer selector/strategy/fallback
  tag, mark `selected`, expose `cold_start`/`strategy` and strategy-specific
  fallback bases, suppress claims on unreadable settings or stale-only data, and use
  TTL 312 s for the approved baseline (`300 + 2×5 + 2`).
- **M-04/M-09:** strict profile validation and Default/built-in deletion protection;
  M-10 (`domain` vs `suffix`) remains an owner decision with no product change
  (superseded by the Task 146 implementation note in Appendix H).
- **M-06:** `/etc/logrotate.d/vpnmanager` (0644) with approved directives and
  `logrotate` package dependency; standard crond scheduling and flash/RAM
  measurement remain W-15, with no custom timer. `/usr/bin/xray` is mandatory in
  `tools/build-test.sh` and the packaging Makefile; `!xray-core` conflict and 0755
  mode are kept.
- **M-07/M-11:** pinned arm64 Xray ELF/SHA-256 checks reject missing, invalid or
  wrong-architecture input; `prerm` and Test Build removal refuse live, foreign,
  orphaned or ambiguous process/lock/PID state without killing or deleting it.
- **M-08:** Core config reads are synchronized (`Degrade`, `Stop`, `SetIntent`,
  `Start`) with concurrent `-race` tests.
- **M-12:** test-plan scenarios 144/145 corrected to actual ownership (`procd`
  manages `vpnmand`; Xray is its child; no auto-restart on unexpected Xray exit;
  crash with live Xray → lock inheritance/orphan refusal); scenarios 153/154
  preserve the `vpnmand` respawn-limit coverage.
- Test Build/APK contents now include `/usr/bin/xray` and
  `/etc/logrotate.d/vpnmanager`; the allowlist matches the payload, and the
  package `DEPENDS` includes `logrotate`. Host-only results are not target proof.

## Appendix G. Implementation note (Task 144, 15.12.2026)

- **M-06 completion:** `postinst` installs exactly one marked `/etc/crontabs/root`
  entry for standard `crond`; `postrm` removes only that line. Both preserve
  unrelated entries, collapse duplicates and reload a running cron service; a
  stopped service is not started. `test-install.sh` and `test-remove.sh` apply
  the same contract, and `tools/test-lifecycle.sh` covers install, repeat,
  removal, stopped cron, reload fallback, missing directory and symlink refusal.
- **GeoIP/GeoSite:** model/compiler support is preserved; geodata files are not
  bundled. A profile with a missing asset is presented as `invalid` and cannot
  be activated; the error names the asset and expected path. No downloader,
  updater, timer or GeoData Manager is added; geodata delivery is a later
  Roadmap item with an unassigned phase.
- **M-10:** no product change in Task 144. `domain` and `suffix` both compiled to
  Xray `domain:`; the owner decision was still open. Superseded by Appendix H
  (Task 146).
- **Dependencies:** the package declares `logrotate`; the target binaries are
  static Go binaries, so `libubus`, `libubox` and `libblobmsg-json` are not
  runtime dependencies. The pinned OpenWrt 25.12 packages feed contains
  `utils/logrotate` 3.22.0; the earlier SDK warning came from a missing feed
  configuration, not an unavailable package.

## Appendix H. Implementation note (Task 146, 16.12.2026)

- **Application log writer:** `vpnmand` writes `/var/log/vpnmanager/vpnmanager.log`
  (file `0600`, directory `0755`, symlinks refused) with the same line as stderr
  / OpenWrt system logging. Open/write failures are reported once through stderr
  and do not crash the daemon; writes are retried and recovery is reported;
  shutdown closes the file; `copytruncate` rotation keeps the writer valid and
  does not restart `vpnmand`.
- **Logs API and LuCI:** only the three fixed sources `vpnmanager.log`,
  `access.log` and `error.log` are exposed through `vpnmanager.logs.list`,
  `.tail` and `.get_rotation`, with bounded reads and stable errors; ACL grants
  only these read methods and `set_rotation` is absent. The package, menu and
  allowlist include the fifth view `logs.js` and the Logs menu entry.
- **M-10 (approved and implemented):** `domain` is exact match mapped to Xray
  `full:`; `suffix` is the domain and all subdomains mapped to Xray `domain:`;
  boundary matching is mandatory; malformed domains and matcher prefixes are
  rejected; no `keyword`/`regexp`; stored profiles are not rewritten.
  Supersedes the Task 144 M-10 wording in Appendices F and G and report 144.
- **Task 146 follow-up (16.12.2026):** final Test Build `daf0d21` was
  installed on AX3000T and left installed (`vpnmand` running, Xray stopped,
  autostart absent). Manifest and 14 payload hashes/modes/owners verified;
  repeated install was a no-op (`уже установлена; изменений нет`); ordinary
  removal removed payload, manifest, service and the owned cron line while
  preserving `/etc/vpnmanager` byte-for-byte and `/var/log/vpnmanager` active
  files/archives; reinstall of the final build succeeded and the service was
  started manually (installer does not start it or enable autostart). Real
  Chrome Logs UI fixed the Major `logEl.attrs.style` DOM defect (`style.cssText`)
  and Minor source-switch refresh timestamp (`state.lastSuccess` cleared); the
  shared sandbox now rejects `attrs.style` writes. Manifestless `--all`
  decision: no extension was added — `--all` without a manifest stays
  fail-closed (exit 6) with roots present, and is a no-op exit 0 only in a
  completely clean state. After the owner-authorized cleanup check, the router
  was already clean and `test-remove.sh --all --confirm-delete-data` returned 0
  with `чистое состояние: удалять нечего`. Production APK install/upgrade/
  remove/reinstall on the router is **NOT RUN / BLOCKED**. See `analysis/146`
  §7 and `analysis/147` §6.
- **Task 146 timestamp follow-up (17.12.2026):** adds the shared LuCI helper
  `www/luci-static/resources/view/vpnmanager/datetime.js` (15 Test Build
  payload files) and read-only `luci.getTimezones` in all three ACL read
  groups. The helper formats UI timestamps in the router timezone with explicit
  UTC fallback; API/stored timestamps and raw Xray lines are unchanged. Final
  Test Build `20261217T040726Z-277cdd7` is installed; the production APK was
  not rebuilt for this follow-up. See `analysis/146` §8 and `analysis/147` §7.

Removed in Task 114: `/usr/share/ucode/luci/controller/vpnmanager.uc`. It was a
stage 1 placeholder, duplicated the Services menu with a top-level node and
reported that the ubus backend was not implemented. The view files and the menu
file replace it.

Ownership model:

- The APK owns its files through the apk database. The package does not keep a
  second file list; `apk del` removes exactly the package payload.
- The Test Build owns its files through `/etc/vpnmanager-test/manifest.json`,
  because it is installed without apk. The manifest is not trusted: every path
  is re-checked against the allowlist and the SHA before removal.
- `/etc/vpnmanager/` is user data in both cases. It is not conffiles, not
  payload and not removed by package removal.
- `tools/test-remove.sh --all` is the only documented operation that deletes
  user data, and it requires the confirmation phrase.

## Appendix B. References

- [AGENTS.md](../AGENTS.md)
- [No. 52 — runtime integration plan](52-runtime-integration-plan.md)
- [No. 12 — ubus API](12-stage2-ubus-api.md)
- [No. 13 — data models](13-stage2-data-models.md)
- [No. 14 — decisions](14-stage2-decisions.md)
- [No. 17 — requirements matrix](17-requirements-matrix.md)
- [No. 23 — test plan](23-test-plan.md)
- [No. 69 — W-11 report](69-w11-device-validation-report.md)
- [No. 70 — release rules report](70-documentation-release-git-report.md)
- [analysis navigation](00-README.md)

## Appendix C. Checks for No. 71

- document contains no executable scripts, APK, UCI or network commands;
- all paths match `AGENTS.md`/No. 52;
- `--all` nowhere described as normal removal preserving data;
- `--all` does not delete APK-owned or unknown files outside allowed directories;
- `--all` not executed without confirmation;
- `test-install.sh` does not enable autostart or start service;
- normal removal preserves `/etc/vpnmanager/`;
- APK upgrade does not overwrite `settings.json`;
- `sysupgrade` preserves data and does not preserve runtime/locks;
- all unapproved decisions marked `[П]`/`[Т]`/`[О]`.
## Appendix D. Implementation note (Task No. 72 continuation, 07.12.2026)

This appendix is not part of the specification above: §1–§8 and Appendices A–C are normative text and are
unchanged. The appendix records where the implementation lives after the Task 72 branch was adapted to
the current `main`, and which corrections the adaptation required.

- Base: `995ceceeeecf9c72be1b6d0e27750aa2bbf16817` (`main` after Task 79). Branch: `task-72-testbuild-adapt`.
- `tools/test-install.sh`, `tools/test-remove.sh`, `tools/test-lifecycle.sh` and `tools/lib/common.sh` are
  the Task 72 implementations, extended with the source→target allowlist and re-verified on the host.
- `files/lib/upgrade/keep.d/vpnmanager` (`/etc/vpnmanager/`) is restored: `main` had lost it while this
  specification and the Test Build still require it.
- The lifecycle harness of No. 80 §7 is implemented inside the existing `cmd/vpmtestctl`
  (`serve`, `once`, `cycle`, `lockprobe`, `--version`; exit codes 0/2/3/4/5) on the Task 79 `ProcessManager`.
  There is no second harness, launcher, lock or `/proc` inspection in the test tooling.
- `tools/build-test.sh` now builds with `-s -w`, injects the version into `vpnmand`, records
  `GOOS`/`GOARCH`/`CGO_ENABLED` in `BUILD`, refuses a layout containing symlinks, requires
  `install-manifest.txt` to match `root/` exactly, and refuses to record permissions on a filesystem where
  `chmod` has no effect.
- Install manifest modes are authoritative only for a Test Build produced on a Linux filesystem.
- Status: the tooling is `verified in test environment` on the host only. E-05 on the target router has not
  been executed, and no gate of No. 23 or No. 80 is satisfied by this appendix. Follow-up of 07.12.2026: `OUT`
  is validated before any cleanup (exit 9, only `<repo>/build/<name>` or `$TMPDIR/vpm-testbuild/<name>`), and
  install/remove accept only the exact source→target pairs of the Test Build layout; see No. 82 §4–§5.

- The produced layout has no `etc/logrotate.d/vpnmanager` at the time of Task 72: section 5.3 lists it as a proposed path and U9-17 keeps the standard `logrotate` as a build dependency, but no rotation file existed while W-15 was open, so the allowlist omitted it then. **Superseded by Task 140, Appendix F:** the rotation file and `/usr/bin/xray` are now in the Test Build and APK payload allowlists, and `logrotate` is a package dependency.
- Independent audit of 07.12.2026 (Task 83) re-ran every host check and found no code defect; the audit and the pinned ARM64 artifact are recorded in No. 82 section 12.

## Appendix E. Implementation note (Task 114, 12.12.2026)

This appendix is not part of the normative text above. It records the Task 114
installation-lifecycle and LuCI integration work and the evidence behind it.

Findings fixed in `work`:

1. **Critical — the package did not contain the Phase 4 pages.**
   `tools/build-test.sh` copied only `overview.js`, and the allowlist in
   `tools/lib/common.sh` listed only that file. Since commit `85cd171` the
   repository has also held `profiles.js`, `subscriptions.js` and `server.js`,
   and the menu points to `vpnmanager/profiles` and
   `vpnmanager/subscriptions`. An installed package therefore showed two menu
   entries that led to a missing page, and the server detail page was
   unreachable. The build and the allowlist now install all four views; the
   removal rules and modes match the same list (Appendix A.1).
2. **Major — a legacy ucode controller duplicated the menu.**
   `/usr/share/ucode/luci/controller/vpnmanager.uc` was installed with a
   top-level `VPN Manager` node and a stage 1 message that the ubus backend did
   not exist. The menu file and the view files are the only UI model; the
   controller and its source file were removed.
3. **Major — the package hooks contained Russian text and no inventory.**
   `packaging/vpnmanager/Makefile` now carries English hook comments and error
   messages, keeps the fail-closed `xray-core` check, restarts the service on
   upgrade and refuses removal while `vpnmand` is alive. `PKG_RELEASE` is `2` so
   an upgrade from release 1 can be distinguished. **Superseded by Task 115:**
   the unconditional restart and the late `apk` check were replaced by the
   autostart-aware hook and the apk-native `!xray-core` dependency (section 8.3,
   section 8.8); `PKG_RELEASE` is now `3`.
4. **Major — no check tied the repository to the installed payload.**
   `tools/luci/check-artifacts.js` now compares the menu view paths, the view
   files, the copy steps, the Test Build allowlist, the removal mapping and the
   ACL groups, and fails when one of them drifts. It also checks that the read
   ACL group and the write ACL groups do not overlap.
5. **Major — a CRLF working tree produced a broken payload.**
   `files/init.d/vpnmanager` was CRLF in this Windows working tree while the
   repository stores LF, so a Test Build built from the tree installed a script
   with `#!/bin/sh\r`. `tools/build-test.sh` now refuses a payload that contains
   CR (exit 8, the offending files are listed), `.gitattributes` covers
   `Makefile` and `packaging/**`, and the working tree was normalized to LF.
6. **Major — the server detail page was unreachable.**
   `subscriptions.js` links to `admin/services/vpnmanager/server/<id>`, but the
   menu had no node for `server`. The LuCI dispatcher without a `wildcard` node
   stops at the parent and renders the parent view, so the link opened the
   subscriptions page and `server.js` was dead code. The menu now has a hidden
   node (`wildcard: true`, no `title`) for that page. The check script now
   requires an exact menu node for every `L.url` target, a `wildcard` flag on
   every hidden route, and exactly one hidden route.
7. **Minor — init did not refuse a symlinked runtime path.**
   `prepare_runtime_dirs` now refuses `/tmp/vpnmanager`, `/tmp/vpnmanager/tx`,
   `/var/run/vpn-manager` or `/var/log/vpnmanager` when the final component is a
   symlink, before `mkdir`/`chmod` can follow it. This matches section 4.3.

Host evidence (Linux WSL2, Go 1.27.4, Node 26.13.1):

| Check | Command | Result |
|---|---|---|
| Artifact, menu, ACL and allowlist consistency | `node tools/luci/check-artifacts.js` | PASS |
| LuCI RPC failure behaviour | `node tools/luci/check-rpc-errors.js` | PASS |
| Profile application state | `node tools/luci/check-profile-state.js` | PASS |
| Assignment workflow | `node tools/luci/check-profiles-assign.js` | PASS |
| Test Build build and payload | `OUT=/tmp/vpm-testbuild/audit114 sh tools/build-test.sh` | exit 0; 11 files; four views; no ucode controller |
| Lifecycle harness | `sh tools/test-lifecycle.sh` | `RESULT pass=363 fail=0 blocked=0` |
| Build OUT guards | `sh tools/test-build-guard.sh` | `PASS=61 FAIL=0 BLOCKED=0` |
| Shell syntax | `sh -n` on the init script and the changed tools | exit 0 |

Not verified by these checks: an APK build in the OpenWrt 25.12.6 SDK, hook
order on the router, `apk add`/`apk upgrade`/`apk del`, LuCI in a browser, rpcd
ACL enforcement for a non-root login, and sysupgrade retention. They remain
target-router work.

## Task 230 clarification (2026-12-30)

- Policy inspection uses native machine-readable `nft -j` and `ip -j` output filtered by the target-present OpenWrt `jsonfilter` utility; custom text grammars and the handwritten Awk JSON parser are removed. Failed commands, malformed JSON, wrong document shape, missing tools or parser failures fail closed as UNKNOWN, never ABSENT. Valid foreign entries and extra fields are not rejected.
- Ordinary `test-remove.sh` still requires a valid manifest and preserves user data. `--all --confirm-delete-data` supports a missing or unusable manifest using only the six managed roots and the fixed 17-path payload allowlist with safe-parent, regular-file, root-owner and non-APK checks. Unexpected object types (fifo/socket/device) are refused, symlinks are never followed, and only the exact owned cron line is removed.
- Missing-manifest payload cleanup relies on the documented limited ownership assumption and is not proof of historical file provenance. D-58/D-59/D-60 and official APK lifecycle are unchanged. Report: `analysis/239-task230-simplified-test-build-lifecycle-report.md`.
- **Task 230-R1 (2026-12-30):** before recursive cleanup, `/proc/self/mountinfo` is checked for a mount point at or below the cleanup root (bind mounts included); an unavailable or malformed mount table refuses before mutation. Nested JSON validation fails closed on malformed relevant objects, non-object entries and wrong required-field types while accepting valid foreign entries with extra fields. Missing/unusable-manifest cleanup removes the manifest directory only after payload/root cleanup, native firewall reload and verification, exact owned cron cleanup and final residual checks; cron cleanup failure preserves the unusable manifest for retry. Report: `analysis/240-task230-r1-cleanup-safety-and-json-classification-report.md`.
- **Task 231 simplification (2026-12-30):** The Task 230-R1 mountinfo parser and mount guard, the nested `jsonfilter -t` schema-validation pass and the PID-file/proc-directory state matrix are removed to keep the lifecycle scripts small and maintainable. Recursive cleanup stays inside the six fixed managed roots and keeps symlink non-following, unexpected-object-type refusal, root-owner checks, APK-ownership checks and safe parent checks. Policy inspection remains native `nft -j`/`ip -j` filtered by one `jsonfilter -e` equality query per owned resource with tri-state PRESENT/ABSENT/UNKNOWN; failed commands, malformed JSON, missing tools and parser failures fail closed as UNKNOWN, and valid foreign entries and extra fields are accepted. The Task 230-R1 manifest-directory-last ordering and retry behavior are preserved. Process safety keeps the live `pidof` check for `vpnmand`/Xray and the `flock` lock check. The Task 230-R1 mount-point and nested-JSON-schema requirements are superseded for this implementation; D-58/D-59/D-60 are unchanged. Report: `analysis/241-task231-simplify-test-build-lifecycle-report.md`.
- **Task 234 explicit ownership cleanup (2026-12-30):** Reconciles §7.4–§7.10 and supersedes the Task 231 recursive-cleanup and single-query JSON assumptions. `tools/test-remove.sh` no longer scans or recursively deletes application data, runtime, log, manifest or staging roots; `scan_managed_root()` and all `remove_tree()` calls are gone from full-removal paths (`remove_tree()` remains only in `tools/test-install.sh` for its isolated staging cleanup). Confirmed `--all` removes only the explicit fixed storage-contract inventory (including `/var/run/vpn-manager/subscriptions.lock` and active plus `.1.gz` logs; `schema.json` is excluded because current Go storage does not create it), Test Build payload from a valid manifest or fixed allowlist, exact owned rc.d links and the exact owned cron line. Last-good cleanup removes only regular direct children matching the generator formats `lg-<32 lowercase hex>.json` or `lg-<signed decimal ns>-<signed decimal s>.json`; the broader `ValidSnapshotID()` grammar is not used. Unknown files, nested directories, symlinks, matching-name snapshot directories/symlinks, and temporary patterns (`.tmp-*`, `.xray-*.json`, `.manifest-*`, `manifest.json.tmp.*`, `.vpnmanager-cron-*`) are preserved without traversal or following; known files are still removed when unknown siblings exist. Known directories are removed only with `rmdir` when empty, deepest first. Incomplete cleanup reports exit 8 with no success message and preserves the manifest/recovery information; valid manifests become `partial-remove`, unusable manifests are preserved byte-for-byte, and retry after manual removal of unknown content completes. The same semantics apply with valid, missing and unusable manifests. Policy inspection keeps native `jsonfilter` with minimal structural checks: valid empty collections are ABSENT, owned present resources are PRESENT, valid foreign records and extra fields are accepted, and unexpected top-level/record shape, malformed JSON, command failure or missing tool are UNKNOWN. UNKNOWN blocks installer and both remover modes before destructive changes or manifest changes. No mountinfo parser, mount framework, schema matrix or custom JSON parser is restored. D-58/D-59/D-60 and official APK lifecycle are unchanged; Go/package sources and `AGENTS.md` are unchanged. Host-tested only; Task 234 and Task 231 are not owner-accepted, Phase 6 is not accepted, and router/hardware validation is pending. Report: `analysis/242-task234-complete-full-removal-ownership-report.md`.
- **Task 247 full-removal firewall cleanup correction (2026-12-30):** Restores §7.6 step 9 for confirmed `--all --confirm-delete-data` only. Task 246 required the live admission rule absent before removal and never reloaded firewall4, so deleting the include could not remove an already-loaded rule. Full removal now inspects admission state (UNKNOWN still fails closed), removes the owned include through the existing payload/allowlist ownership rules, reloads the native firewall when the include or owned admission rule is present, and verifies the exact `vpnmanager:tproxy-input` rule is absent before manifest deletion. In the isolated test root `/etc/init.d/firewall reload` models the native reload; on OpenWrt the script runs `fw4 check` then `fw4 reload`. Reload failure or post-reload PRESENT/UNKNOWN marks a valid manifest `partial-remove`, keeps helper/recovery information and exits 8; retry rechecks current state and reloads only when needed. If both include and admission rule are already absent, no reload is performed. Installer and ordinary removal keep Task 246 behavior: no firewall reload; ordinary removal still requires admission absent. No direct nft deletion, no `/var/run/fw4.state` edit and no UCI change. Report: `analysis/247-restore-full-removal-firewall-cleanup-report.md`.
