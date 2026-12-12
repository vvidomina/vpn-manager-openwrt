# Document 109. Phase 4 temporary `/tmp` integration test — Stage 1 preflight and blocker report

**Date:** 2026-12-11.
**Task:** 109 — temporary `/tmp`-only integration test of the Phase 4 runtime path
(`Subscription Manager → Profile Manager → Config Compiler → ProcessManager → Xray`)
on the Xiaomi AX3000T.
**Base:** branch `work`, commit `2cb314c68acea6c8f000062cf0006e0448c76471`
(`19d6749` Phase 4 state report plus `2cb314c` LuCI RPC-error visibility).
**Status:** Stage 1 executed and kept below as the historical preflight record
(sections 1-9). Task 111 continued the test: Stages 2-6 ran in an isolated
runtime under `/tmp/task109` and in a dedicated WSL2 directory (section 10).
Two Major defects were found and fixed in `work`; the test artifacts were
removed and the router state was verified after cleanup. Section 11 is the
post-reboot storage and residual-state audit that supersedes 10.11 for storage
claims.
**Evidence level:** sections 1-9 are source inspection and read-only target
commands. Section 10 separates static validation, host tests, Xray `run -test`,
real WSL2 transfers, router reachability and the router-side managed run. No
level is used as proof of another.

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
## 10. Task 111 continuation: isolated runtime execution

**Date:** 2026-12-11.
**Base for this part:** `work`, commit
`1739ef38281a4ebad2211352d9a8e823abe1a8e7` (Task 110).
**Code commit of this part:** `52aeec6c629a731b26b154d9ff9a77180ffb0a79`.
**Status:** Stages 2-6 executed inside `/tmp/task109` on the target and in
`~/task109-wsl` in WSL2 Ubuntu 24.04. B-3, B-4, B-5 and B-6 are closed. Two
Major defects were found and fixed in the same branch; one Minor finding is
recorded and left open. All test artifacts were removed and the target was
re-checked.

### 10.1. Task 110 Minor closure

The outdated comment in `cmd/vpnmand/main.go` said that runtime paths are always
fixed package paths and that temporary paths exist only in tests. It now states
that the daemon uses the approved defaults unless `-crontab-path`, `-lock-dir`
or `-log-dir` overrides them. No behaviour changed.

### 10.2. Test environment and Xray identity

| Item | Value |
| --- | --- |
| Server side | WSL2 Ubuntu 24.04, `192.168.1.132`, one Xray process, ten inbounds |
| Xray version | `Xray 26.11.9` (go1.27.4), built from the approved upstream source |
| Xray amd64 SHA-256 | `a16afe3ab9d10bb06c06f4a7a7d4747d65e60c8ea367971ac0dda7a7df000771` |
| Xray arm64 SHA-256 | `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |
| Templates | `tools/xray/configs`, all ten client/server pairs; every placeholder replaced with generated values |
| TLS material | Test-only self-signed certificate, SAN `DNS:task109.test`, `IP:127.0.0.1`, `IP:192.168.1.132` |
| REALITY keys | Generated locally with `xray x25519`; no provider key was reused |
| Credentials | Generated locally per inbound; not stored in this report or in ordinary logs |
| State | The whole WSL2 test tree was removed after the run because it held test credentials |

Ports: ten inbounds on `0.0.0.0`, client SOCKS/HTTP inbounds on `127.0.0.1`,
masquerade TLS endpoint on `127.0.0.1:24440`, payload HTTP server on
`127.0.0.1:24441`, subscription feed on `0.0.0.0:24480`.

### 10.3. Server inbound inventory

| Tag | Protocol | Transport | Security | Port |
| --- | --- | --- | --- | --- |
| `vless-tls-xhttp` | VLESS | XHTTP | TLS | 24430/TCP |
| `vmess-ws-tls` | VMess | WebSocket | TLS | 24431/TCP |
| `hysteria2` | Hysteria2 | Hysteria (QUIC) | TLS | 24432/UDP |
| `shadowsocks` | Shadowsocks | - | none | 24433/TCP+UDP |
| `trojan-tls` | Trojan | TCP | TLS | 24434/TCP |
| `vless-grpc-tls` | VLESS | gRPC | TLS | 24435/TCP |
| `vless-reality-tcp-vision` | VLESS | TCP | REALITY | 24436/TCP |
| `vless-reality-xhttp` | VLESS | XHTTP | REALITY | 24437/TCP |
| `http` | HTTP proxy | - | none | 24438/TCP |
| `socks` | SOCKS5 | - | none | 24439/TCP |

Unique tags and non-overlapping ports were used. The UDP requirement was
satisfied for Hysteria2 and Shadowsocks; `ss -lntu` showed both UDP listeners.
Every template was inspected and every placeholder was replaced; the rendered
server and ten client files contained no `{{...}}` marker.

### 10.4. Importer compatibility matrix (B-5)

The real importer (`internal/subscriptions/parse.go`) accepts exactly the three
protocols of D-04. One plain-text feed with ten URIs, one per line, was imported
through `vpnmanager.subscriptions.add` on the target:

| # | Variant | URI scheme | Importer result |
| --- | --- | --- | --- |
| 1 | VLESS TLS XHTTP | `vless://` | accepted: XHTTP + TLS |
| 2 | VMess WS TLS | `vmess://` | accepted: WebSocket + TLS |
| 3 | Hysteria2 | `hysteria2://` | rejected: `unsupported scheme: hysteria2` |
| 4 | Shadowsocks | `ss://` | rejected: `unsupported scheme: ss` |
| 5 | Trojan TLS | `trojan://` | accepted: TCP + TLS |
| 6 | VLESS gRPC TLS | `vless://` | accepted: gRPC + TLS |
| 7 | VLESS REALITY TCP Vision | `vless://` | accepted: TCP + REALITY + `xtls-rprx-vision` |
| 8 | VLESS REALITY XHTTP | `vless://` | accepted: XHTTP + REALITY |
| 9 | HTTP | `http://` | rejected: `unsupported scheme: http` |
| 10 | SOCKS | `socks://` | rejected: `unsupported scheme: socks` |

The target API returned `accepted: 6`, `rejected: 4` with the exact reasons
above. The host probe that calls the same importer returned the same result.

**Limitation.** One combined feed cannot represent all ten variants through the
product importer. Hysteria2, Shadowsocks, HTTP and SOCKS are outside the D-04
protocol set; the importer was not changed and no entry was silently omitted -
the feed contains all ten lines and the rejections are reported. The four
unsupported variants were exercised as an Xray compatibility test with the
supplied template client/server pairs, not as product server imports. This does
not widen the v1 protocol scope, which stays VLESS+REALITY, VMess and Trojan.

### 10.5. Static and configuration validation

`xray run -test` with the pinned binary passed for every configuration:

| Set | Configurations | Result |
| --- | --- | --- |
| Rendered server | 1 (ten inbounds) | exit 0 |
| Rendered clients | 10 (one per variant) | exit 0 |
| Compiler output | 6 (one per imported server) | exit 0 |

The six compiler configurations were generated by the real `xray.Compiler` from
the imported servers (`1604`, `1694`, `1420`, `1611`, `1750`, `1777` bytes).
They contain `"inbounds": []` as designed: the product provides no inbound.

### 10.6. Real transfers in WSL2 (server-side evidence)

Each variant was tested independently through its own client process and a real
HTTP payload: 262144 bytes, SHA-256
`2312394bd99545d9de131c24efb781e765ac1aec243f2ed9347597a793a415e9`.

| Tunnel | Bytes | SHA-256 match | Server-side tag |
| --- | --- | --- | --- |
| VLESS TLS XHTTP | 262144 | yes | `vless-tls-xhttp` |
| VMess WS TLS | 262144 | yes | `vmess-ws-tls` |
| Hysteria2 | 262144 | yes | `hysteria2` |
| Shadowsocks | 262144 | yes | `shadowsocks` |
| Trojan TLS | 262144 | yes | `trojan-tls` |
| VLESS gRPC TLS | 262144 | yes | `vless-grpc-tls` |
| VLESS REALITY TCP Vision | 262144 | yes | `vless-reality-tcp-vision` |
| VLESS REALITY XHTTP | 262144 | yes | `vless-reality-xhttp` |
| HTTP | 262144 | yes | `http` |
| SOCKS | 262144 | yes | `socks` |

The single server process wrote one access-log line per tunnel with the inbound
tag and the payload destination, so each transfer has both a client-side hash
and a server-side record.

### 10.7. REALITY masquerade dependency

Both REALITY templates use `dest 127.0.0.1:<port>`. The endpoint was provided by
the repository's test-only `tools/xray/testdata/tls-masquerade.py`, bound to
`127.0.0.1:24440`, with the same certificate and `serverNames` (`task109.test`)
as the REALITY inbounds. It was verified directly: an `openssl s_client`
handshake with `-servername task109.test -CAfile cert.pem` returned
`Verify return code: 0 (ok)` and served the expected `task78-masquerade` body.
Both REALITY configurations passed `xray run -test` and both transferred the
payload. The dependency was neither removed nor bypassed.

### 10.8. B-4: temporary loopback traffic through the managed lifecycle

The approved mechanism was used: the loopback SOCKS inbound is added to a
temporary copy of the compiler output, and Xray is started and stopped only by
`xray.ProcessManager`. A temporary harness (not committed) imported the feed
with the real importer, compiled the REALITY TCP server with the real compiler,
injected the SOCKS inbound into the copy, and started it through the real
manager.

| Item | Result |
| --- | --- |
| Managed PID | 1042 |
| Transfer | 262144 bytes, SHA-256 match |
| Stop | process stopped; no SOCKS listener or Xray process left |
| Production files | not modified; no inbound was added to the compiler or to the daemon |

The production configuration and the compiler were not changed, and no TUN,
TProxy, firewall or policy-routing mechanism was introduced.

### 10.9. B-6 and the router-side managed run

The ARM64 daemon was built from `52aeec6` with `CGO_ENABLED=0 GOOS=linux
GOARCH=arm64 GOARM64=v8.0`, `-trimpath -buildvcs=false` (SHA-256
`d91b96bd31f0f8c7c3826d441fed57069c1cde74b1e89cdd07689b9498d7a7d9`) and started
with the path overrides `-crontab-path /tmp/task109/etc/root`, `-lock-dir
/tmp/task109/lock` and `-log-dir /tmp/task109/log`, plus `-config
/tmp/task109/etc/settings.json`, `-runtime-dir /tmp/task109/run` and
`-xray-binary /tmp/task109/bin/xray`.

**B-3.** `/tmp/task109/etc/settings.json` was copied from the packaged defaults
`files/usr/share/vpnmanager/defaults/settings.json`; source and target SHA-256
are both `1830fafdd303d0ac0c0d7f3f345163d15b45f38e2239ccaa6b9ca34e0fb681ab`.
No value was invented or approximated.

**B-6.** One temporary session was created with `session.create` and given only
eleven exact `[object, method]` pairs with `session.grant` (status, enable, disable,
operation status, servers list/get, subscriptions list/report/add, profiles
list/assign). `session.access` returned `true` for `vpnmanager.status` and
`vpnmanager.subscriptions.add`, and `false` for `vpnmanager.config.set`; no ACL
file was created or changed (the ACL directory stayed at nine files). The
session was destroyed at cleanup and a later call with the same SID returned
`Not found`.

**Run.**

1. Subscription import through the API: `accepted: 6`, `rejected: 4` with the
   reasons in 10.4; six servers visible through `vpnmanager.servers.list`.
2. Six assignments to `prf_default` through `vpnmanager.profiles.assign`.
3. `vpnmanager.enable`: operation completed; ProcessManager wrote
   `/tmp/task109/etc/xray/config.json` (4933 bytes, empty inbounds),
   `xray/access.log` and `xray/error.log`, and started Xray (first run: PID 32680, PID file
   `32680`). The daemon reported `process.running=true` and
   `selection.application_state=applied`.
4. Router-to-WSL2 reachability: the managed Xray opened three REALITY
   connections to the WSL2 inbound, logged by the server at 22:56:38, 23:01:40
   and 23:02:26 (WSL local time, UTC+3). The destination was the observatory
   probe URL. This is real tunneled TCP but it is a probe, not payload proof.
5. After a daemon restart with the saved intent, the state was `STARTING` with
   the process stopped (rule 7 of the state machine); `disable` produced
   `DISABLED_BY_USER`; the next `enable` produced `STARTING` with
   `process.running=true` (PID 333 after the restart) and
   `application_state=applied`.

TLS variants fail certificate verification on the target
(`x509: certificate signed by unknown authority`) because the test certificate is
self-signed and the product has no certificate-trust injection, by design. The
balancer therefore succeeded only on a REALITY outbound. A real provider with a
public certificate does not have this limitation; the test certificate is a test
environment constraint, not a product defect.

### 10.10. Defects found and fixed

| ID | Severity | Finding | Fix |
| --- | --- | --- | --- |
| 111-M1 | Major | The first enable from a clean start failed `xray run -test` with exit 23: `failed to initialize access logger > open /var/log/vpnmanager/xray/access.log: no such file or directory`. The approved `xray/` log subdirectory was created by no component. | `bootstrap.InitRuntime` now creates `<log-dir>/xray` with mode `0755` as its own store root; `TestRuntimeLayout` checks its presence and mode. Verified on the target: the directory appeared at start and enable completed. |
| 111-M2 | Major | After a successful `vpnmanager.enable`, `vpnmanager.status` still returned `DISABLED_BY_USER` and `intent=disabled` while `process.running=true` and the saved settings already held `intent=enabled`; the core kept the config snapshot from its start. | `Core.SetIntent` re-derives and publishes the state after a completed enable or disable; the API calls it only after the engine succeeds. `TestSetIntentPublishesDerivedState` covers both directions. Verified on the target. |
| 111-m1 | Minor | The ProcessManager restore check and its log line use the package config path `/etc/vpnmanager/xray/config.json` even when `-config` points elsewhere, so an isolated deployment logs a production path and does not restore Xray from its own generated config after a daemon restart. | Not fixed: outside the three approved overrides; it does not affect a normal installation, where both paths coincide. Recorded for a separate decision. |

Both Major fixes were found by the target run, are committed in `work` and were
verified on the device. No Critical finding was found.

### 10.11. Cleanup verification

| Check | Result |
| --- | --- |
| Managed processes | no `vpnmand`, no `xray` |
| procd registrations | `service list` contains no `vpnmanager` entry |
| ubus objects | 0 `vpnmanager.*` objects |
| Task directory | `/tmp/task109` removed |
| System crontab | `/etc/crontabs/root` still 0 bytes, SHA-256 `e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855`, mtime `Nov 28 12:20` |
| rpcd ACL | nine files, unchanged |
| Persistent paths | `/etc/vpnmanager`, `/var/run/vpn-manager`, `/var/log/vpnmanager` absent, as before |
| Test session | destroyed; reuse returns `Not found` |
| WSL2 | test tree, harness source and listeners removed; the WSL2 clone is clean at `1739ef3` |

### 10.12. Evidence levels

| Level | Result | What it does not prove |
| --- | --- | --- |
| 1. Static/configuration validation | 17 configurations pass `xray run -test` | that traffic flows |
| 2. Host unit and integration tests | `go vet ./...` and `go test ./...` pass | target behaviour |
| 3. Xray `run -test` on the device | engine validation passed before publishing | traffic |
| 4. WSL2 client-to-server transfers | 10/10 tunnels, exact payload | product import or router behaviour |
| 5. Router-to-WSL2 reachability | three REALITY connections from `192.168.1.1`, server logs | payload transfer |
| 6. Router managed runtime | import, assignment, enable, ProcessManager start, state transitions | payload through the tunnel (no product inbound) |

### 10.13. Task 109 acceptance status

| Criterion | Status |
| --- | --- |
| 1. `/tmp`-only task files | PASS: all files under `/tmp/task109`, removed after the run |
| 2. No system change | PASS: crontab, ACL and persistent paths unchanged |
| 3. Subscription import through the API | PASS: 6 accepted, 4 rejected with reasons |
| 4. Assignment through Profile Manager | PASS: six assignments |
| 5. Compiler JSON and pinned `run -test` | PASS: 4933-byte config, empty inbounds, validation before publish |
| 6. Xray started by ProcessManager | PASS: managed PID and PID file, no manual start |
| 7. Real tunnel traffic with server-side evidence | PASS at host level (262144-byte payload, server log); PARTIAL at router level (REALITY probe connections only, no payload) |
| 8. Clean exit and removal | PASS: see 10.11; re-verified with measurements after the reboot in 11.6 |
| 9. No Critical or Major defect in scope | PASS after `52aeec6`; no unresolved Critical or Major finding |

### 10.14. Remaining limitations and blockers

1. Router-side payload transfer is not possible without a production inbound;
   the approved SOCKS mechanism exists only in the test harness. Criterion 7
   therefore stays PARTIAL for the device.
2. TLS variants cannot be used from the target with the self-signed test
   certificate; no trust-injection path exists in the product and none was added.
3. Hysteria2, Shadowsocks, HTTP and SOCKS are not product protocols and cannot be
   imported. The extended test proves Xray compatibility only.
4. F-1 from Task 110 remains: every daemon start rewrites the crontab file even
   when auto-update is disabled. The override kept it inside `/tmp`; the product
   behaviour was not changed.
5. 111-m1 (ProcessManager restore path) remains open, as described in 10.10.
6. L-2 remains: ACL groups were verified through a temporary session, not through
   a login that loads the application ACL file.
7. No merge to `main`; owner acceptance is still required.

## 11. Addendum: post-reboot storage and residual-state audit

**Date:** 2026-12-12.
**Task:** post-reboot audit after the owner observed that restarting the AX3000T
did not restore the expected free storage.
**Base:** `work` at `1027ec241e0b18bbe43c2a84f7e6a0a5a2ee767e`.
**Router state at the start of the audit:** OpenWrt 25.12.6
`r33311-981c978eff`, up 12 minutes, clock `Sat Dec 12 05:54 MSK 2026`.
**Access:** read-only SSH, no change to UCI, firewall, DNS, routing, services,
cron or packages, and no second reboot.

### 11.1. Status of the earlier cleanup claim

Section 10.11 recorded that the Task 111 artifacts were removed. That statement
described only the checks it listed: the task directory, the processes, the ubus
objects, the session and the named persistent paths. It did **not** measure
overlay or `/tmp` usage, so it could not show that storage was free. The owner's
observation after the reboot supersedes 10.11 as evidence about storage. This
section re-establishes the cleanup status from measurements and from a full
inventory; 10.11 is kept unchanged as the execution-time record.

### 11.2. Measured storage state

| Filesystem | Mount | Size | Used | Available | Use |
| --- | --- | --- | --- | --- | --- |
| `overlayfs:/overlay` | `/` | 58948 KiB | 208 KiB | 55688 KiB | 0% |
| `/dev/ubi0_1` (ubifs) | `/overlay` | 58948 KiB | 208 KiB | 55688 KiB | 0% |
| `tmpfs` (volatile) | `/tmp` | 119512 KiB | 292 KiB | 119220 KiB | 0% |
| `/dev/root` (squashfs, read-only) | `/rom` | 8448 KiB | 8448 KiB | 0 | 100% |

`/var` is a symlink to `tmp`; the two paths therefore share the tmpfs and are
not counted twice.

Memory: total 239024 KiB, used 71892 KiB, free 137128 KiB, available
127412 KiB, no swap. `df -i` is unsupported on this BusyBox build, so inode
exhaustion cannot be measured directly; with 208 KiB used across a filesystem
that holds a few hundred files, it is not a plausible constraint.

ubifs device: 624 logical eraseblocks of 124 KiB (75.5 MiB of logical space),
0 bad physical eraseblocks, maximum erase counter 16. The reported "available
logical eraseblocks: 0" is at device level: all eraseblocks are assigned to
volumes. The `rootfs_data` volume itself has 55688 KiB free.

**What actually consumes the 208 KiB of persistent storage.** `du` of
`/overlay/upper` gives 340 KiB including directories; the files are:

| Path | Size | Owner |
| --- | --- | --- |
| `/overlay/upper/lib/apk/db/installed` | 136075 B | `apk` package database |
| `/overlay/upper/etc/config` (uhttpd, wireless, dhcp, luci, network, firewall, system) | 76 KiB | OpenWrt base configuration |
| `/overlay/upper/etc/dropbear`, `passwd`, `shadow`, `group`, `hosts`, `profile*`, `uhttpd.crt`, `uhttpd.key` | 12 KiB and smaller | OpenWrt base configuration |
| `/overlay/upper/lib/apk/db` (rest) | 20 KiB | `apk` package database |

No other file on the overlay is larger than 64 KiB. After the reboot the
overlay use is the base system plus the `apk` database only. There is no
Task109 or Task111 file on the persistent filesystem, and there is no
allocation that deletion of task data could release.

`/rom` at 100% is normal: it is the read-only squashfs image. It is not
writable storage and it never changes.

**What consumes `/tmp` (292 KiB in `df`, 112 KiB by `du`).** Base runtime
state only: `dhcp.leases`, `odhcpd.leases`, `resolv.conf*`, `run/` (dnsmasq,
dropbear, pppd, fw4, hostapd state), `lock/` procd locks, `state/`, `sysinfo/`,
`uci`, `log/`, `spool/` and the LuCI index cache. `/tmp/task109`,
`/tmp/vpnmanager` and `/tmp/vpnmanager-test` do not exist.

**Deleted-but-open files.** Six file descriptors point to deleted files, all of
the form `/tmp/shm/udebug.*`: one in `procd` (`/proc/1/fd/7`), three in `logd`
and two in `netifd`. All three are base-system processes, and the objects are
`ubus` debug shared memory, not Task109 artifacts. Because `/tmp` is tmpfs, these descriptors hold RAM,
not flash; the sizes are negligible against 116.4 MiB free.

### 11.3. Residual-state inventory

Every candidate was checked by exact path. The daemon was started in Task 111
with `-crontab-path`, `-lock-dir`, `-log-dir`, `-config`, `-runtime-dir` and
`-xray-binary`, so no product default path was written.

| Candidate | Present | Size / result | Ownership evidence | Disposition |
| --- | --- | --- | --- | --- |
| `/tmp/task109` | no | - | Task111 task root | nothing to remove |
| `/tmp/vpnmanager`, `/tmp/vpnmanager-test` | no | - | product/test names | nothing to remove |
| `/etc/vpnmanager`, `/etc/vpnmanager-test` | no | - | product persistent root | nothing to remove |
| `/var/run/vpn-manager` | no | - | symlink to `/tmp`; product runtime root | nothing to remove |
| `/var/log/vpnmanager` | no | - | symlink to `/tmp`; product log root | nothing to remove |
| `/usr/share/vpnmanager`, `/usr/bin/vpnmand`, `/usr/sbin/vpnmand` | no | - | product payload | nothing to remove |
| `/etc/init.d/vpnmanager`, `/etc/rc.d/*vpn*` | no | 33 `rc.d` entries, none VPN | OpenWrt base | untouched |
| `vpnmand` / `xray` processes | no | `ps` empty for both | - | nothing to kill |
| PID, lock and socket files under `/tmp` | no | only procd `*.lock` for base services | OpenWrt base | untouched |
| Listening sockets | none for the test | no `1080`, no `244xx`; only dnsmasq, uhttpd, dropbear, odhcpd, odhcp6c | OpenWrt base | untouched |
| ubus `vpnmanager.*` objects | no | `ubus list` empty | - | nothing to remove |
| rpcd sessions | post-reboot only the unauthenticated session object | `ubus call session list` shows no Task109 SID | - | nothing to remove; the reboot cleared in-memory sessions |
| `/usr/share/rpcd/acl.d` | 9 files | all dated Oct 18 00:45, no `vpnmanager.json`; hashes recorded in 11.5 | base packages | untouched |
| `/etc/crontabs/root` | yes, 0 bytes | SHA-256 `e3b0c442...b855`, mtime `Nov 28 12:20`, directory mtime `Nov 28 12:20` | base file, rewritten by no task | untouched |
| UCI `vpnmanager` sections | no | `uci show` matches: 0 | - | untouched |
| `/etc/config` VPN entries | no | base files only (`network`, `firewall`, `dhcp`, `system`, `wireless`, `rpcd`, `uhttpd`, `luci`, `dropbear`, `attendedsysupgrade`, `ubihealthd`, `ubootenv`) | base | untouched |
| Installed packages | 182 packages | none matching `vpn` or `xray` | `apk list -I` | untouched |
| `/etc/rc.local` | yes | base text, `exit 0` | base | untouched |
| Kernel log lines for `vpnmanager` | 0 | - | - | nothing to remove |

Traditional `opkg` is not present on this release; the package database is
`apk` (`/lib/apk/db`). The 136 KiB `installed` file is the `apk` database
itself, not task data.

### 11.4. Removals

**No file, process, service, session or ACL entry was removed.** The inventory
found no artifact that satisfies the removal conditions: every candidate path
was either absent or owned by OpenWrt, an installed package or the base system.
No broad delete, wildcard delete or process kill was used.

### 11.5. Post-audit verification (repeated read-only checks)

| Check | Result |
| --- | --- |
| `df -Pk / /tmp /overlay /rom` | unchanged: `/` 208 KiB used, 55688 KiB free; `/tmp` 292 KiB used, 119220 KiB free |
| `du -sk /overlay/upper /tmp` | unchanged: 340 KiB and 112 KiB |
| `free` | unchanged: 127412 KiB available |
| `ps` for `vpnmand`/`xray` | no process |
| `ubus list` for `vpnmanager` | no object |
| `ss -lntup` | no test listener |
| `ip rule` | `0`, `32766`, `32767` only; no fwmark rule |
| `ip route` | default via `95.55.24.1 dev pppoe-wan`, link routes for `br-lan` and the gateway |
| `nft list ruleset` | 157 lines, base ruleset, no vpnmanager chain |
| `/tmp/resolv.conf` | `search lan`, `nameserver 127.0.0.1`, `nameserver ::1` |
| LAN reachability | `ping 192.168.1.1`: 2/2 packets, 0% loss, 0.181 ms average |
| WAN and DNS | default route present; `nslookup openwrt.org` answered |
| ACL hashes | `a9df4afe...99ca`, `6ccca3e3...1c08`, `f9fe6040...ea49`, `1e571671...f4c3`, `38ba28ad...426b`, `38fefe76...bb61`, `be044152...6851`, `16a24f38...7924`, `f9ffec05...2a67` |

The router was read-only for this audit. The only new objects are the temporary
`/tmp` state that every SSH login and every `ubus` call creates; they are not
task artifacts and disappear at the next reboot.

**Conclusion about the owner's observation.** The reboot did free the volatile
`/tmp` data: the Task 109 preflight recorded 80.6 MiB available there, and the
post-reboot value is 119220 KiB (116.4 MiB) free. Persistent storage holds
208 KiB of base-system data, 136 KiB of which is the `apk` database. No measurement supports a
Task109/Task111 leak on either filesystem. If the owner compares against
`/rom`, that figure is 100% by design for a read-only squashfs image and cannot
be freed. Further deletion would remove base-system data and is outside this
task.

### 11.6. Task 109 criterion 8, reconciled

Criterion 8 ("clean exit and removal") is **PASS, re-verified after the reboot**
on measured evidence: no Task109 path, process, session or ACL entry exists on
the target; `/etc/crontabs/root` is unchanged; the ACL directory holds only base
files; and persistent storage contains no task data.

One limitation is recorded: `/tmp` is volatile, so its empty state after the
reboot is guaranteed by the reboot and does not by itself prove that the
pre-reboot cleanup removed every `/tmp` file. The persistent-filesystem
evidence and the Task 111 record do support that removal. The earlier wording
in 10.11 is superseded for storage claims by this section.

### 11.7. Findings

| ID | Severity | Finding | Result |
| --- | --- | --- | --- |
| 112-m1 | Minor | Section 10.11 recorded a cleanup PASS without measuring overlay or `/tmp` usage, so it could not answer the owner's storage question. | Corrected by this section; criterion 8 now rests on measurements. |
| 112-m2 | Minor | `analysis/00-README.md` still described Phase 4 as future work and did not list the Phase 4 and Task 109 reports. | Corrected in the same commit. |
| - | Critical | none | - |
| - | Major | none | - |

No configuration, package or network change was made, and no evidence of a
storage leak was found.
