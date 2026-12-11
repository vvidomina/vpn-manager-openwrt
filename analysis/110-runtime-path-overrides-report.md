# Document 110. Runtime path overrides for isolated `/tmp` testing — implementation report

**Date:** 2026-12-11.
**Task:** 110 — add `-crontab-path`, `-lock-dir` and `-log-dir` to `cmd/vpnmand` so
Task 109 can run entirely inside one `/tmp` directory on the AX3000T.
**Base:** branch `work`, commit `966c0f6f3f6cfbb9e09a2072beb3db6d4a634042`.
**Implementation commit:** `9a4e43e41f037ab7881227ef6145c4543b950200`.
**Status:** implemented, host tests passed. Nothing was done on the target.
**Evidence level:** source inspection, `gofmt`, `go vet ./...`, `go test ./...` on
Linux WSL2 with Go 1.27.4. No target-router or Xray run is claimed.

## 1. Result

The two path blockers of the Task 109 preflight are closed in the code:

- **B-1** — the crontab path is now `-crontab-path`. A temporary instance keeps
  its crontab file inside its own directory instead of rewriting
  `/etc/crontabs/root`.
- **B-2** — the lock directory is now `-lock-dir` (subscription lock, Xray
  singleton lock and diagnostic PID file) and the log directory is now
  `-log-dir` (the two Xray log paths that the generated configuration carries).

The production defaults are unchanged, and the packaged init script passes none of
the three flags.

## 2. Changed files

| File | Change |
| --- | --- |
| `cmd/vpnmand/main.go` | three flags; `resolveEnvironment`; `derivedPaths`/`pathsFor`; `processOptions`; consumers use the resolved paths; the start log reports `lock_dir`, `log_dir`, `crontab_path` |
| `cmd/vpnmand/main_test.go` | six tests: defaults, override propagation, derived paths, ProcessManager options, refused values, unusable directories |
| `analysis/52-runtime-integration-plan.md` | §9.3 paragraph: the three flags, defaults, validation, the isolated `/tmp` example |
| `analysis/71-lifecycle-scripts-spec.md` | §2.1 `cmd/vpnmand/main.go` row: the three flags and the unchanged defaults |

No other file changed. `task77-documentation-corrections.patch` is not modified
(SHA-256 `a8ca9457a3ec6ceb9c20d86f85c203bdc49a4af34dc7c1babddd290b20feed6d`).

## 3. Implementation

### 3.1. Flags and defaults

| Flag | Meaning | Default |
| --- | --- | --- |
| `-crontab-path` | complete path of the crontab file the Subscription Manager rewrites | `/etc/crontabs/root` |
| `-lock-dir` | directory of `subscriptions.lock`, `xray.lock` and `xray.pid` | `/var/run/vpn-manager` |
| `-log-dir` | directory of `xray/access.log` and `xray/error.log` | `/var/log/vpnmanager` |

Each flag defaults to the value in the `environment` struct. In production that
struct comes from `packageEnvironment` and holds the package constants; in tests
it holds temporary directories. This keeps the existing test seam and adds no
environment variables, configuration files or daemons.

### 3.2. One resolved value per path

`resolveEnvironment` validates the three values and returns the environment the
daemon uses:

- an empty value after trimming is refused with `-<flag>: empty path`;
- a relative value is refused with `-<flag>: "<value>" is not an absolute path`;
- the crontab directory must exist and be a directory, and the crontab path itself
  must not be a directory.

A refused value prints `vpnmand: <reason>` to stderr and exits with code 2
before bootstrap, the subscription manager, the ProcessManager or the engine are
created. Nothing is written and nothing falls back to a package path.

The lock and log directories are directory paths: the runtime bootstrap creates
them, and an unavailable one keeps the daemon not ready (H-09) instead of
redirecting it.

### 3.3. Every consumer uses the resolved value

`pathsFor(env)` computes the five derived paths in one place:

| Field | Consumer |
| --- | --- |
| `subscriptionLock` | `subscriptions.Options.LockPath` |
| `xrayLock`, `xrayPID` | `processOptions` → `xray.ProcessOptions.LockPath` / `.PIDPath` |
| `accessLog`, `errorLog` | `engine.Options.AccessLog` / `.ErrorLog`, which the compiler writes into the JSON `log` block |

The runtime bootstrap keeps receiving `env.lockDir` and `env.logDir`; the
subscription manager keeps receiving `env.crontabPath`. A search of the Go sources
finds `/var/run/vpn-manager` and `/var/log/vpnmanager` only as the default
constants in `cmd/vpnmand/main.go` and as comments that describe the package
layout.

The startup line `daemon started in foreground` now also reports `lock_dir`,
`log_dir` and `crontab_path`, so an operator and the Task 109 test can see the
actual paths of the running instance.

## 4. Tests

All tests use `t.TempDir()`; none writes to real `/etc`, `/var/run` or `/var/log`.
The defaults test only compares constants and starts no process.

| Test | What it proves |
| --- | --- |
| `TestPackageEnvironmentDefaults` | `packageEnvironment()` returns `/etc/crontabs/root`, `/var/run/vpn-manager`, `/var/log/vpnmanager`, `/usr/share/vpnmanager/defaults/settings.json` |
| `TestPathFlagsOverrideDefaults` | a real daemon run creates the crontab file, the lock directory and the log directory at the override paths; the environment defaults stay absent; the start log reports all three |
| `TestDerivedPathsFollowOverrides` | all five derived paths (subscription lock, Xray lock, PID, access log, error log) follow the overridden directories |
| `TestProcessOptionsUsesOverrides` | the ProcessManager options carry the overridden lock and PID paths, the Xray binary and the runtime directory |
| `TestInvalidPathFlagsFailAtStartup` | empty, relative, missing-directory and directory-as-crontab values exit with 2 and a flag-specific message; no path is touched |
| `TestUnusableRuntimeDirectoriesAreNotReady` | a lock or log directory that is a regular file leaves the daemon not ready with a clear error and no fallback |

Commands and results (Linux WSL2, Go 1.27.4):

```text
gofmt -l cmd/vpnmand/main.go cmd/vpnmand/main_test.go   -> no output
go vet ./...                                            -> pass
go test ./cmd/vpnmand -run "TestPackageEnvironmentDefaults|TestPathFlagsOverrideDefaults|TestDerivedPathsFollowOverrides|TestProcessOptionsUsesOverrides|TestInvalidPathFlagsFailAtStartup|TestUnusableRuntimeDirectoriesAreNotReady"
                                                        -> PASS, ok 0.082s
go test ./...                                           -> pass (all packages)
git diff --check                                        -> clean
```

The existing `cmd/vpnmand` tests and the `internal/subscriptions`,
`internal/bootstrap`, `internal/engine` and `internal/xray` packages still pass.

## 5. Audit

The final diff was read in full. Findings and actions:

| Finding | Action |
| --- | --- |
| The comment above the ProcessManager still placed the lock and PID file in the runtime directory | corrected to the resolved lock directory |
| The unusable-directory test covered only `-lock-dir` | extended to both `-lock-dir` and `-log-dir` |
| Risk of a consumer keeping a hardcoded path after an override | searched the Go sources; only the default constants and layout comments remain |
| Requirement: defaults unchanged | covered by `TestPackageEnvironmentDefaults` and by the flags defaulting to the environment values |

No Critical or Major finding remains in the scope of this task.

## 6. Separate finding (not changed)

**F-1. The crontab file is rewritten on every start, even when auto-update is
disabled.** `subscriptions.Manager.Start` calls `syncCron` for the disabled
policy, and `updateCrontab` always calls `writeCrontab`, which replaces the file
through a temporary file and `rename` with mode `0600`. When no
`# vpnmanager-autoupdate` line is present the content is identical, but the file
is still written (new inode and mtime, a flash write on the target).

This task does not change the crontab update policy, as instructed. The
`-crontab-path` override is enough to keep the write inside a task directory
during the temporary test. Whether an unnecessary write should be avoided is a
separate owner decision.

## 7. Limitations

- No target-router run: the flags were tested only on the host.
- The tests do not start Xray. The Xray lock and PID paths and the two log paths
  are verified at the resolved-value and ProcessManager-option level, not by
  starting a child process through the daemon.
- A missing crontab directory now stops the daemon with exit code 2 also for the
  packaged path. On OpenWrt `/etc/crontabs` exists; the change only affects an
  installation where the crontab update already failed with a warning.
- Task 109 blockers B-3 (packaged defaults path), B-4 (test-traffic injection),
  B-5 (subscription URL and server-side evidence) and B-6 (rpcd session grants)
  remain open.

## 8. Use for the temporary test

```text
/tmp/task109/bin/vpnmand \
  -config /tmp/task109/etc/settings.json \
  -runtime-dir /tmp/task109/run \
  -lock-dir /tmp/task109/lock \
  -log-dir /tmp/task109/log \
  -crontab-path /tmp/task109/etc/crontabs/root \
  -xray-binary /tmp/task109/bin/xray
```

With these values the Manager, its Xray child, the lock and PID files, the logs,
the runtime state and the crontab stay inside `/tmp/task109`. The persistent root
still follows the directory of `-config`.
