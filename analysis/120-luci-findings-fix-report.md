# Task 120 — Task 118 LuCI findings fixed and Test Build rebuilt

**Date:** 2026-12-13
**Branch:** `work` (not merged)
**Base:** `db524242e2ebd44ec1e31b8c092a1e363b53c5c0`
**Code and test commit:** `4f97c676b4cb680b204b534ea6da8334b1f998e0`
**New Test Build:** `20261213T055101Z-4f97c67` (not installed)
**Router:** unchanged; the installed `20261213T050223Z-ef2b70c` was not touched

Status vocabulary: the fixes are `implemented`, `verified in test environment`
and `build passed`. They are **not** `verified on target router` and were not
opened in a browser. The new Test Build is `build passed` only.

## 1. Result

1. All three Task 118 findings are fixed in the four LuCI views.
2. The shared sandbox now models LuCI `E()` behaviour for a `null` child, so the
   null-rendering defect is caught by a test instead of being hidden.
3. New regression tests cover the server route states, null children, legitimate
   false/zero values and user-facing error text. The new tests fail against the
   previous views and pass against the fixed views.
4. A new Test Build `20261213T055101Z-4f97c67` was built from the exact code
   commit. It has 12 payload files, `build_sha256`
   `ef3f99602c1e2efbe3a296f7d73b02f910f45f90524eecbe08c52c3cd0389756`, and the
   approved Xray binary.
5. The AX3000T was not contacted, changed or reinstalled. No application data
   was added or modified.

## 2. Findings and resolution

### 2.1 118-M1 — missing server ID

**Before:** `server.js` took the last path segment as the ID. For `/server` that
segment is the node name `server`, so the page called `servers.get('server')` and
showed `VM_ERR_NOT_FOUND`. The missing-ID branch was unreachable.

**Fix:** the view now compares `L.env.requestpath` with the fixed node path
`['admin','services','vpnmanager','server']`. Only segments after the node form
the ID. A shorter path, a path outside the node, or an empty trailing segment
means “no ID”, and no RPC is issued. A real ID is sent unchanged.

The full-path form is the observed target behaviour from Task 118
(`path = ['admin','services','vpnmanager','server']` for `/server` and
`[..., 'srv_missing']` for `/server/srv_missing`). The view does not guess from
the last segment.

**Tests:** `/server`, `/server/` (empty trailing segment), `/server/srv_missing`,
a valid ID, a path outside the node, and an RPC failure. The missing cases assert
zero RPC calls; the unknown case asserts the ID is sent unchanged and the error
is shown; the valid case asserts the detail rows.

### 2.2 118-m1 — literal `null` text

**Before:** optional notes were passed as `null` children. LuCI `E()` creates a
text node from `null`, so the page showed the word `null`. The Task 118 report
counted four occurrences on the overview; the real count is five (the
observatory fallback note was also `null`). Subscriptions had one.

**Fix:** the overview and subscriptions views filter optional children with
`isPresent(node) { return node != null; }`. Only `null` and `undefined` are
removed. `0`, `false` and empty strings keep their meaning.

**Tests:** the sandbox now turns a `null`/`undefined` child into the text
`null`/`undefined`, as LuCI does. The hygiene test renders the empty overview and
subscriptions states and asserts that no leaf is `null` or `undefined`. It also
asserts that the pending warning, the server-list warning and the autoupdate
warning still render when their conditions are true. Zero revision, zero server
count, zero order and `false` flags are checked as real values.

### 2.3 118-m2 — stack trace in user-facing errors

**Before:** `errorText()` used `err.message || err.toString()`. The LuCI RPC
error message contains a newline and a JavaScript stack, so the page showed
`at ClassConstructor.handleCallReply (http://.../rpc.js:11:3)`.

**Fix:** all four views keep only the first line of the message and trim it. The
stable `VM_ERR_*` code is still prefixed when it is not already present. A
transport failure, an application error envelope and an ordinary error stay
distinct; no failure is converted to an empty state.

**Tests:** a transport error with a stack is rendered on all four views; the test
asserts no newline, no ` at ` frame, no `luci.js`/`rpc.js` path, and that the
first line is shown. An envelope keeps `VM_ERR_NOT_FOUND` and its message. An
ordinary `Error('boom')` keeps `boom`.

## 3. Changed files

| File | Change |
|---|---|
| `luci/htdocs/luci-static/resources/view/vpnmanager/server.js` | Route parsing, missing-ID state, error text |
| `luci/htdocs/luci-static/resources/view/vpnmanager/overview.js` | Optional-child filter, error text |
| `luci/htdocs/luci-static/resources/view/vpnmanager/subscriptions.js` | Optional-child filter, error text |
| `luci/htdocs/luci-static/resources/view/vpnmanager/profiles.js` | Error text |
| `tools/luci/rpc-sandbox.js` | Model `E()` null-child text |
| `tools/luci/check-rpc-contract.js` | Real route states and no-RPC assertions |
| `tools/luci/check-ui-hygiene.js` | New null/falsy/error regression test |
| `analysis/118-...md` | Findings marked resolved; null count corrected |
| `analysis/120-...md` | This report |
| `ROADMAP.md`, `analysis/00-README.md` | Task 120 status |

No API, ACL, menu, build script, Go code, APK or release packaging file changed.

## 4. Tests and results

All commands ran on Windows in the repository root unless stated.

| Command | Result |
|---|---|
| `node --check` on the four views, sandbox and new test | PASS |
| `node tools/luci/check-rpc-contract.js` | PASS |
| `node tools/luci/check-rpc-errors.js` | PASS |
| `node tools/luci/check-profile-state.js` | PASS |
| `node tools/luci/check-profiles-assign.js` | PASS (8 rows) |
| `node tools/luci/check-ui-hygiene.js` | PASS |
| `node tools/luci/check-artifacts.js` | PASS (menu, views, ACL, allowlist) |
| `node tools/luci/test-artifacts.js` | PASS 5 / FAIL 0 |
| `git diff --check` | PASS |
| `sh tools/test-build-guard.sh` (WSL) | PASS 61 / FAIL 0 / BLOCKED 0 |

Regression proof: the same contract and hygiene tests run against the views from
`db52424` (the previous commit) fail. The hygiene test reports five `null` leaves
on the overview; the contract test fails at “a missing id must be stated”.

## 5. Test Build

Built in WSL2 from the exact commit `4f97c676b4cb680b204b534ea6da8334b1f998e0`
with `OUT=/tmp/vpm-testbuild/vpm120` and the approved Xray binary.

| Item | Value |
|---|---|
| Build ID | `20261213T055101Z-4f97c67` |
| Source commit | `4f97c676b4cb680b204b534ea6da8334b1f998e0` |
| Version | `0.2.0-lifecycle` |
| GOOS / GOARCH | `linux` / `arm64` |
| CGO | `0` |
| Payload files | 12 |
| `build_sha256` | `ef3f99602c1e2efbe3a296f7d73b02f910f45f90524eecbe08c52c3cd0389756` |
| Xray SHA-256 | `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |
| Xray size | 30 015 648 bytes |

Payload hashes:

| Path | Mode | SHA-256 |
|---|---|---|
| `/etc/init.d/vpnmanager` | 0755 | `030385362527b449e3f0bea623fa0061b076e1a214564db8258fc6add05d6756` |
| `/lib/upgrade/keep.d/vpnmanager` | 0644 | `3a3e34c01329a82f17856b3e3458be47a687fd9be7e9dd9bf90572fec29b7431` |
| `/usr/bin/xray` | 0755 | `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |
| `/usr/libexec/vpnmanager/vpmtestctl` | 0755 | `beffd2f01a83681614e488f7bd052607bbe32d624d389c5b79c48b0bb8eb1d20` |
| `/usr/sbin/vpnmand` | 0755 | `f5417f8d1d00a21aa26f0ef4e799295713452fae99e1f164da4de6cd4504c1e6` |
| `/usr/share/luci/menu.d/luci-app-vpnmanager.json` | 0644 | `4247669ae76197bb3269aef3deca346526df005969051decd8c4fbc47b19ed18` |
| `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json` | 0644 | `55963fe95531b01c3cc835930068b260009a97022061188ae21cc0f09a5e9c56` |
| `/usr/share/vpnmanager/defaults/settings.json` | 0644 | `a10ca2f93529748e6f3418768f78b225c404154db48bfc4abad9066f488cb86f` |
| `/www/luci-static/resources/view/vpnmanager/overview.js` | 0644 | `980717171524809959b842991cb1e014ab6c84f5f53f7ee70aba05a1523c0306` |
| `/www/luci-static/resources/view/vpnmanager/profiles.js` | 0644 | `3794137fdf61f8b4cd8e159ee2f43baa8481b53eff629deee128b5e4027e5ad6` |
| `/www/luci-static/resources/view/vpnmanager/server.js` | 0644 | `bc67c92851e0c2960749bcf002e5b421ef3d94a8fb7aaabd196409224b6e6264` |
| `/www/luci-static/resources/view/vpnmanager/subscriptions.js` | 0644 | `fca3dfdd775b6495ce76d92e7d82e642936c581d6e0084dac5e3ac305af6fff0` |

The four view hashes in the artifact equal the repository files. The installer
dry run (`VPNM_TEST_ROOT`, `VPNM_TEST_SRC=/tmp/vpm-testbuild/vpm120`) accepted the
BUILD file, all 12 manifest lines, the allowlist, modes and hashes, and reported
the same `build_sha256`; it made no changes. The JSON installed manifest is
produced by the installer at installation time; its validity is covered by the
lifecycle test (390 checks) and is not re-created on the host.

## 6. Independent audit

No separate auditor agent was available in this environment. A second-pass audit
of the diff and tests was performed against the task checklist:

| Check | Result |
|---|---|
| Route parsing matches the observed LuCI full-path semantics | PASS |
| `/server` and `/server/` issue no RPC | PASS |
| Valid and unknown IDs still reach `servers.get` | PASS |
| RPC failure stays distinct from missing and unknown | PASS |
| No literal `null`/`undefined` leaf in overview or subscriptions | PASS |
| `0` and `false` are not filtered | PASS |
| No stack frame or source path in user-facing errors | PASS |
| Error codes and messages are preserved | PASS |
| No RPC failure is converted to an empty state | PASS |
| No unrelated scope change | PASS |

Findings: none Critical, none Major, none Minor. The audit limitation is that it
is not an independent agent review and it does not include a browser or router.

## 7. Limitations

- No router installation, service start/stop, SSH session or browser validation
  was performed. The installed `20261213T050223Z-ef2b70c` and its data are
  untouched.
- The new build is `build passed` and `verified in test environment`; it is not
  `verified on target router`.
- The JSON installed manifest is validated at installation, not on the host.
- The route tests use the observed full `requestpath` form. A future LuCI change
  to that form would fail the tests, not silently change behaviour.

## 8. Readiness

The new Test Build is **READY FOR A SEPARATELY AUTHORIZED AX3000T
INSTALLATION**. That installation must repeat the Task 118 checks, including the
server route states and the absence of `null` text, in an authenticated browser.

**Task 121 update:** the build was installed and validated on the AX3000T in an
authenticated Chromium session. All three findings are `verified on target
router`; the service is stopped and the build remains installed. See
`analysis/121`.

## 9. Git

- Base: `db524242e2ebd44ec1e31b8c092a1e363b53c5c0`.
- Code and test commit: `4f97c676b4cb680b204b534ea6da8334b1f998e0`.
- Documentation commit: the commit that contains this report.
- `main` and `origin/main`: `4652df690ad83a3323c0f4e9ad917ddf88a85d6f`.
- No merge into `main`; no force-push.
