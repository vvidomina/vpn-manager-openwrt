# Document 109. Phase 4 temporary `/tmp` integration test — Stage 1 preflight and blocker report

**Date:** 2026-12-11.
**Task:** 109 — temporary `/tmp`-only integration test of the Phase 4 runtime path
(`Subscription Manager → Profile Manager → Config Compiler → ProcessManager → Xray`)
on the Xiaomi AX3000T.
**Base:** branch `work`, commit `2cb314c68acea6c8f000062cf0006e0448c76471`
(`19d6749` Phase 4 state report plus `2cb314c` LuCI RPC-error visibility).
**Status:** Stage 1 executed. **The test is stopped in Stage 1 by preflight
blockers** defined in the task itself. No artifact was built, transferred or
started. The target was only read.
**Evidence level:** source inspection plus read-only target commands. Nothing in
this document is a test result, and no acceptance criterion is claimed.

## 1. Result

The current implementation cannot satisfy the `/tmp`-only isolation rule of Task
109 without a code change. Three independent points fail, in the order in which
the daemon reaches them:

1. Every `vpnmand` start rewrites the system crontab (`/etc/crontabs/root`) even
   when subscription auto-update is disabled. The path is fixed in the source and
   has no flag.
2. The Xray singleton lock, the diagnostic PID file and the Xray access and error
   logs are placed under `/var/run/vpn-manager` and `/var/log/vpnmanager`. On this
   target `/var` is a symlink to `tmp`, so the files physically land on the tmpfs,
   but they are not inside the task directory and cannot be redirected.
3. The compiled production configuration contains no inbound
   (`"inbounds": []` by design), and no product mechanism exists to inject test
   traffic into the managed process without modifying that configuration.

The first two need a small, backward-compatible change to `cmd/vpnmand` (three
path flags). The third needs an owner decision, because the only existing
injection mechanism is the test-only loopback SOCKS inbound of
`internal/engine/e2e_linux_test.go`.

No router state was changed and no task-owned file exists on the target.

## 2. Repository preflight

| Check | Result |
| --- | --- |
| Branch | `work` |
| HEAD | `2cb314c68acea6c8f000062cf0006e0448c76471` — "Keep LuCI RPC failures visible in profiles and status views" |
| Worktree | clean apart from the preserved untracked file |
| Preserved file | `task77-documentation-corrections.patch`, SHA-256 `a8ca9457a3ec6ceb9c20d86f85c203bdc49a4af34dc7c1babddd290b20feed6d` (unchanged) |
| `work` vs `origin/work` | `0 0` (equal) |
| `main` / `origin/main` | `4652df690ad83a3323c0f4e9ad917ddf88a85d6f` (not modified) |
| Reviewed implementation | Phase 4 state reporting (`19d6749`) and the LuCI RPC-error fix (`2cb314c`) are the two accepted Phase 4 commits of `work` |

No new branch was created and no code was changed for this preflight.

## 3. Target preflight (read-only)

Only these commands ran, over the approved SSH alias `ax3000t`:

```text
cat /etc/openwrt_release; uname -r; cat /tmp/sysinfo/model
command -v xray; xray version
ls -ld /usr/share/vpnmanager /usr/share/vpnmanager/defaults \
      /var/run/vpn-manager /var/log/vpnmanager /tmp/vpnmanager /etc/vpnmanager
ps w | grep -E "vpnmand|xray"
df -h /tmp; ls /tmp; id
ls -ld /var /var/run /var/log; readlink -f /var /var/run /var/log
mount | grep tmpfs
ls /usr/share/rpcd/acl.d; grep -rl vpnmanager /usr/share/rpcd/acl.d
```

| Item | Observed value |
| --- | --- |
| Model | Xiaomi Mi Router AX3000T |
| OpenWrt | 25.12.6, `r33311-981c978eff` |
| Kernel | 6.12.112 |
| Target / arch | `mediatek/filogic`, `aarch64_cortex-a53` |
| User | `uid=0(root) gid=0(root)` |
| `/tmp` | tmpfs, 116.7 MiB, 80.6 MiB available |
| `/var` | symlink `var -> tmp`; `/var/run` resolves to `/tmp/run`, `/var/log` to `/tmp/log` |
| Xray binary | **absent** (`command -v xray` empty) |
| Package paths | `/usr/share/vpnmanager`, `/etc/vpnmanager` **absent** |
| Runtime paths | `/var/run/vpn-manager`, `/var/log/vpnmanager`, `/tmp/vpnmanager` **absent** |
| Running processes | no `vpnmand`, no `xray` |
| rpcd ACL directory | 9 files, **no** `vpnmanager` ACL file |
| Existing `/tmp` content | unrelated leftovers of earlier E-05 windows (`e05-pf03-3fde361`, `e05-task103-evidence`, `e05-task103f-evidence`); not touched |

The absent runtime paths are the expected pre-test state. The absent Xray binary
and package files mean that every artifact of this test must come from the task
directory, which is what Task 109 requires.

## 4. Path audit

Every path was read from the source, not assumed. The daemon builds its
environment in `cmd/vpnmand/main.go` (`packageEnvironment`, lines 59–66); only
`-config`, `-runtime-dir`, `-xray-binary`, `-ubus-socket`, `-log-level`,
`-autoupdate` and `-version` are flags (lines 83–90).

### 4.1. Paths that can be redirected to `/tmp`

| Path | Source | Redirect |
| --- | --- | --- |
| Persistent root (settings, servers, subscriptions, profiles, assignments, `xray/config.json`, `last-good/`, `backup/`) | directory of `-config` (`cmd/vpnmand/main.go` line 130) | `/tmp/task109/etc/settings.json` |
| Runtime directory (`runtime.json`, `tx/`, `.xray-*.json`) | `-runtime-dir` (line 84) | `/tmp/task109/run` |
| Xray binary | `-xray-binary` (line 87) | `/tmp/task109/bin/xray` |
| ubus socket to dial | `-ubus-socket` (line 85) | not usable: the daemon dials an existing `ubusd`; no private bus exists under `/tmp` |
| Generated configuration | `engine.ConfigFile = "xray/config.json"` inside the persistent root (`internal/engine/engine.go` lines 38–40) | follows `-config` |

### 4.2. Paths that cannot be redirected

| Path | Owner | Source | Consequence |
| --- | --- | --- | --- |
| `/etc/crontabs/root` | Subscription Manager | `subscriptions.DefaultCrontabPath` (`internal/subscriptions/manager.go` lines 30–32), passed as fixed `crontabPath` from `packageEnvironment` (`cmd/vpnmand/main.go` line 64) | **System file is rewritten on every daemon start** (see §4.3) |
| `/var/run/vpn-manager/subscriptions.lock` | Subscription Manager | `cmd/vpnmand/main.go` line 159 | lock file outside the task directory |
| `/var/run/vpn-manager/xray.lock`, `xray.pid` | ProcessManager | `cmd/vpnmand/main.go` lines 215–216, names from `internal/xray/process.go` lines 23–28 | singleton lock and PID file outside the task directory |
| `/var/log/vpnmanager/xray/access.log`, `error.log` | Engine → compiled configuration | `cmd/vpnmand/main.go` lines 292–293 (`AccessLog`/`ErrorLog`) | logs outside the task directory; the paths are embedded in the generated JSON |
| `/var/run/vpn-manager`, `/var/log/vpnmanager` (directories) | `bootstrap.InitRuntime` | `internal/bootstrap/bootstrap.go` lines 212–260 | creates both directories at start |
| `/usr/share/vpnmanager/defaults/settings.json` | `bootstrap.InitPersistent` | `internal/bootstrap/bootstrap.go` lines 132–180, fixed default `cmd/vpnmand/main.go` line 45 | only read when the persistent root has no `settings.json`; absent on the target, which would put the daemon in diagnostic mode with no engine |
| `/usr/share/xray` (GeoIP/GeoSite) | Engine | `internal/engine/engine.go` lines 42–43, 84; not set in `cmd/vpnmand/main.go` lines 280–300 | only read when the profile uses `geoip`/`geosite` rules; the built-in default profile has none, so it is **not** a blocker for this test |
| `/proc` | ProcessManager | `internal/xray/process.go` line 46 | read-only diagnostics; allowed |

Because `/var` is a symlink to `tmp` on this target, the files above are
physically written to the tmpfs. That does not satisfy the isolation rule: they
are system paths and they are not inside the dedicated task directory.

### 4.3. The unconditional crontab write

`Manager.Start` calls `syncCron` with the saved policy; when auto-update is
disabled it still calls it (`internal/subscriptions/manager.go` lines 150–166).
`updateCrontab` then **always writes the file**, enabled or not
(`internal/subscriptions/cron.go`, `writeCrontab` at the end of the function): it
removes the managed marker, keeps the other lines, and atomically replaces
`/etc/crontabs/root` through a temporary file and `rename` with mode `0600`.

Consequences for this task:

- If `/etc/crontabs/root` does not exist, an empty file is created.
- If it exists, it is replaced. When no `# vpnmanager-autoupdate` line is present
  the content is identical, but the file is still rewritten (new inode and mtime,
  flash write on the overlay).

This is a modification of a persistent system file on every start of the
temporary Manager. It cannot be avoided by a flag, because `cmd/vpnmand` exposes
no crontab path. Seeding a settings document with auto-update disabled does not
help: the write happens in the disabled branch too.

### 4.4. ubus and rpcd

The daemon registers the 13 registry objects on the system `ubusd` (default
`/var/run/ubus/ubus.sock`) and authorizes every call through rpcd
`session.access` (`internal/ubus/sessionauth.go`). The SID is the
`ubus_rpc_session` field of the call message (`internal/ubus/dispatch.go`
line 16).

The target has no `vpnmanager` ACL file, and installing one is prohibited by this
task. A temporary session created with `session.create` and granted the exact
`[object, method]` pairs with `session.grant` gives a usable SID without writing
an ACL file; this is the method used and accepted in the W-11 window (Report 69
§"Method"). It is a runtime call to the system rpcd, not a configuration change,
and it needs explicit owner confirmation for this window.

The object registration itself is also runtime state of the shared `ubusd`. It
disappears when the daemon stops, but it is not "inside `/tmp`", so it must be
named in the window rather than presented as isolation.

### 4.5. Intended layout under `/tmp` (not created)

```text
/tmp/task109/
  bin/xray                 pinned ARM64 Xray, hash recorded before transfer
  bin/vpnmand              ARM64 daemon built from 2cb314c
  etc/settings.json        seeded first-run settings (no defaults path on target)
  etc/servers.json, subscriptions.json, profiles.json, assignments.json
  etc/xray/config.json     Config Compiler output
  etc/last-good/, etc/backup/
  run/runtime.json, run/tx/, run/.xray-*.json
  lock/subscriptions.lock, lock/xray.lock, lock/xray.pid
  log/xray/access.log, log/xray/error.log
  evidence/                client-side and Manager-side evidence
```

This layout needs the three missing flags from §6.

## 5. Test-traffic injection audit

| Fact | Source |
| --- | --- |
| The compiler always emits `Inbounds: []Inbound{}` | `internal/xray/compiler.go` line 105 |
| The package comment states there is no production inbound and that capture is Phase 6 | `internal/xray/config.go` lines 4–9 |
| A test asserts that the compiler must not add a production inbound | `internal/xray/compiler_test.go` lines 178–180 |
| The only local gRPC listener is the observatory API on `127.0.0.1:18085` | `internal/xray/compiler.go` line 27 |
| The only existing traffic mechanism for a compiled configuration is `injectSOCKS` in the host e2e test: it adds a loopback SOCKS inbound to a **copy** of the published bytes, and the test also starts a separate loopback VLESS Xray server | `internal/engine/e2e_linux_test.go` lines 75–120, 196–220 |
| `vpmtestctl` can start Xray only from a configuration file and has no subscription, profile or compiler path | `cmd/vpmtestctl/main.go` |

The observatory probe (`probeURL`, default in `internal/xray/compiler.go`) does
open connections through each outbound, but it is a connectivity probe; Task 109
requires a meaningful data transfer and forbids treating a probe as tunnel proof.

So, under the current architecture, the only way to send real payload through
the managed Xray process is to add a loopback inbound to the compiled JSON, which
is exactly what Task 109 §5 forbids ("do not create a new ... SOCKS service ...
just to make this test pass"), unless the owner explicitly authorizes the existing
test-only mechanism for this window.

## 6. Blockers and the smallest change needed

| ID | Blocker | Smallest technical change | Owner decision |
| --- | --- | --- | --- |
| B-1 | `vpnmand` rewrites `/etc/crontabs/root` on every start; no crontab flag | Add `-crontab-path` to `cmd/vpnmand` (default `subscriptions.DefaultCrontabPath`, inserted into the existing `environment` struct) | approve the code change |
| B-2 | lock, PID and log directories are fixed to `/var/run/vpn-manager` and `/var/log/vpnmanager` | Add `-lock-dir` and `-log-dir` flags, mirroring `-runtime-dir` (defaults unchanged) | approve the code change |
| B-3 | First run needs `/usr/share/vpnmanager/defaults/settings.json`, which is absent and not overridable | Not a blocker if the task seeds `/tmp/task109/etc/settings.json` from `config.Default()`; `-defaults-path` would be the alternative | confirm the seeded settings approach |
| B-4 | No product way to inject test traffic into the compiled configuration (no inbound by design) | Either authorize the existing test-only loopback SOCKS inbound of `internal/engine/e2e_linux_test.go` for this window, or defer Stage 5 until the Phase 6 capture path exists | required |
| B-5 | No subscription URL was supplied, and a real provider gives no server-side log | Supply the URL, or approve a one-server VLESS+REALITY subscription served from WSL2 so both ends can be observed | required |
| B-6 | API path needs a temporary rpcd session with per-method grants; no app ACL on the device | `session.create` + `session.grant` for the exact pairs, destroyed at cleanup (no ACL file) | required |

B-1 and B-2 are backward-compatible: the defaults stay `/etc/crontabs/root`,
`/var/run/vpn-manager` and `/var/log/vpnmanager`, so the package layout does not
change. B-1 is also a product observation worth an owner decision: a start with
auto-update disabled still performs a flash write of the crontab, which is not
required by any behaviour, only by the current implementation of `syncCron`.

B-4 and B-5 conflict with the acceptance criteria as written. Criterion 7 asks for
server-side corroboration, while the task also forbids using real provider
production servers and asks for a subscription URL. A real provider server does
not give us its logs. The existing two-sided method (Task 78, Task 103) used a
WSL2-hosted server, which is also the only way to get "server-side evidence" and to
keep a single server in the subscription.

## 7. What was not done

- No artifact was built, hashed or transferred.
- No directory was created on the target; no file was written to `/tmp` or
  anywhere else on the device.
- `vpnmand` was not started; no Xray process was started; no ubus object was
  registered; no rpcd session was created.
- No package, service, ACL, UCI, network, firewall or DNS change was made.
- The unrelated `/tmp` leftovers of earlier windows were not read in depth,
  modified or removed.
- No subscription, UUID or key was requested, stored or logged.

## 8. Acceptance criteria status

| Criterion | Status |
| --- | --- |
| 1. `/tmp`-only task files | **FAIL (preflight)** — B-1, B-2 |
| 2. No system change | **not started** — B-1 alone would violate it |
| 3. Subscription import through the API | not executed — B-5, B-6 |
| 4. Assignment through Profile Manager | not executed |
| 5. Compiler JSON + pinned `run -test` | not executed |
| 6. Xray started by ProcessManager | not executed |
| 7. Real tunnel traffic with server-side evidence | not executed — B-4, B-5 |
| 8. Clean exit and removal | not applicable (nothing started) |
| 9. No Critical or Major defect in scope | **not assessable** — the runtime path was not exercised |

## 9. Recommendation

1. Decide on B-1 and B-2. If approved, the change is three flags in
   `cmd/vpnmand` plus one unit test each in `cmd/vpnmand/main_test.go`; the
   default package behaviour stays identical.
2. Decide B-4 and B-5 together. The clean option is a one-server
   VLESS+REALITY subscription served from WSL2: it still exercises the real
   Subscription Manager import, keeps one server, gives server-side evidence, and
   uses the existing test-only SOCKS inbound instead of a new production
   mechanism.
3. Confirm B-6 for the temporary session, and record the ubus object
   registration as runtime state of the window.
4. Then re-run Stage 1 and continue with Stages 2–6.

Until these decisions exist, running the test would require either writing outside
`/tmp` or bypassing the architecture; both are excluded by the task.
