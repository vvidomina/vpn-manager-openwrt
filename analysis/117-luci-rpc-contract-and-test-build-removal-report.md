# Task 117 — Test Build removal and complete LuCI RPC contract fix

**Date:** 2026-12-13
**Branch:** `work` (not merged)
**Base:** `e4c85ad37460d75020724769e308792ae34afecb`
**Code and test head:** `ef2b70c726c00680372209a6884b149682292c50`
**Corrected Test Build:** `20261213T050223Z-ef2b70c` (not installed)
**Router:** Xiaomi AX3000T, OpenWrt 25.12.6 `r33311-981c978eff`, `aarch64_cortex-a53`

Status vocabulary: the removal is `verified on target router`; the LuCI fix is
`implemented`, `build passed` and `verified in test environment`; the corrected
Test Build is `build passed` only. Router reinstallation and an authenticated
browser check are not performed.

## 1. Result

1. The installed Test Build `20261212T194412Z-8e8d5ce` and all VPN Manager
   persistent data were removed from the AX3000T with the documented
   `tools/test-remove.sh --all` path. A post-removal audit found no payload,
   process, procd instance, ubus object, listener, ACL, menu entry, runtime or
   application data.
2. The LuCI RPC defect is confirmed against the exact installed
   `/www/luci-static/resources/rpc.js` of OpenWrt 25.12.6. It was not limited to
   the subscriptions page: the same `expect: { items: [] }` mistake affected the
   profiles page and the overview server list.
3. All affected declaration-consumer pairs are corrected. A failed RPC is no
   longer presented as a valid empty list, and a failed server read is no longer
   presented as a missing server. The daemon delivers application errors as
   `{code, message}` in a successful ubus reply, so the views check that
   envelope; a promise rejection alone would not detect them.
4. The host sandbox now applies the real `expect` transformation, and a new
   regression test covers every affected pair. The new test fails against each
   previous view file and passes against the corrected views.
5. A corrected Test Build was produced and its identity recorded. It is **not**
   installed on the router.

## 2. Stage A — removal

### 2.1 Inventory before removal

The manifest named 12 payload files and the removal contract named six managed
roots:

| Root | Content before removal |
|---|---|
| `/etc/vpnmanager` | `settings.json`, `profiles.json`, `servers.json`, `subscriptions.json`, empty `backup/` and `last-good/` |
| `/etc/vpnmanager-test` | `manifest.json` (status `installed`) |
| `/tmp/vpnmanager-test` | absent |
| `/var/log/vpnmanager` | empty `xray/` directory |
| `/tmp/vpnmanager` | `runtime.json`, `tx/` |
| `/var/run/vpn-manager` | `subscriptions.lock`, `xray.lock` |

Application data SHA-256 at removal time: `settings.json`
`8b238dd54fbd430a29451d1d8202399f2aabc9512bbf8f414ee880da2dd91332`,
`profiles.json` `89139879c5e75d3662b6daf8b0e345db5856e0a4ac998d59aa39b8efa47bdb60`,
`servers.json` `15e61f875a33966f58467b96afd8846df4ac665788d3869218cd02f9ef972ffc`,
`subscriptions.json` `32f87f1d971ba1a73b433612800bd65fb7a4ad71348ebc91135dad5dbe123b97`.

One `vpnmand` process (PID 9436) was running with no Xray child; the init script
was present with the manifest SHA and the service was not enabled at boot.

### 2.2 Backup and removal

The backup `router-backup.tar.gz` (2 258 bytes, SHA-256
`045307364a2f2f434abd5d54feadf2934e2349b9e98493d495f40b55478182fe`) was taken
outside the router. It contains the four application files and the manifest. It
was unpacked into a separate directory and every file hash matched the router
before removal. The backup is recovery and audit material only: it is not in the
repository, is not part of the task log, and was not restored.

Removal used the repository remover, pushed to `/tmp/vpm117/`:

```sh
sh /tmp/vpm117/test-remove.sh --dry-run --all
sh /tmp/vpm117/test-remove.sh --all --confirm-delete-data
```

The dry run listed exactly the six roots and the 12 allowlisted payload files.
The real run stopped the service through the verified init script, verified the
manifest input, APK ownership and parent symlinks, removed the data roots and the
payload, and exited `0` with `полная очистка Test Build и данных завершена`.
Manual `rm` was not used for the payload or `/etc/vpnmanager/`.

Two empty, root-owned, VPN Manager-only directories survived because they were
not in `created_dirs`: `/usr/libexec/vpnmanager` and
`/www/luci-static/resources/view/vpnmanager`. Both were verified empty and
removed with `rmdir`. One procd lock file, `/tmp/lock/procd_vpnmanager.lock`, was
removed as a VPN Manager runtime artifact.

### 2.3 Post-removal verification

| Check | Result |
|---|---|
| All 12 payload files | absent |
| All six managed roots | absent |
| `/etc/config/vpnmanager`, `uci show` VPN Manager entries | absent |
| VPN Manager processes | none |
| `ubus list` VPN Manager objects (13 before) | none |
| VPN Manager listeners | none |
| `/etc/rc.d` VPN Manager links | none |
| ACL, menu, view asset over HTTP | ACL and menu files absent; view asset returns 404 |
| `apk info -e vpnmanager`, `apk info -e xray-core` | both not installed |
| `ubus call service list {"name":"vpnmanager"}` | empty |
| Residue scan of `/etc /usr /lib /www /var /tmp /root` | only `/tmp/lock/procd_vpnmanager.lock`, removed |
| `/etc/config` modification times | all older than the removal day; no file changed |
| LAN, WAN, DNS | `br-lan` up with `192.168.1.1/24`; default route through `pppoe-wan`; WAN `up`; `nslookup openwrt.org 127.0.0.1` answers |
| Core services | `uhttpd`, `dnsmasq`, `firewall`, `network` enabled; `uhttpd` and `dnsmasq` running |

The unauthenticated LuCI page returns 403, which is the normal LuCI answer
without a session; the removed menu and view files are the evidence that the
application is gone. An authenticated menu check was not performed.

## 3. Stage B — the verified RPC contract

The exact target file is `/www/luci-static/resources/rpc.js` on the router
(4 089 bytes, mtime 2026-10-18). Its `handleCallReply` contains:

```js
if (req.expect) {
  for (const key in req.expect) {
    if (ret != null && key != '')
      ret = ret[key];
    if (ret == null || type.call(ret) != type.call(req.expect[key]))
      ret = req.expect[key];
    break;
  }
}
```

Verified behaviour for OpenWrt 25.12.6:

| Declaration | Value the view receives |
|---|---|
| no `expect`, or `expect: {}` | the whole response object |
| `expect: { items: [] }` | the `items` array itself; the rest of the response is lost |
| `expect: { '': { items: [] } }` | the whole response object, with its type validated |

The empty key is therefore the correct form when the consumer needs the complete
response. A consumer of `expect: { items: [] }` must use the returned array
directly; the previous views did neither.

### 3.1 Application errors are not promise rejections

The dispatcher returns an application error as a normal ubus data reply whose
payload is `{code, message}` (`internal/ubus/blobmsg.go` `errorTable`,
`analysis/12` §1); the ubus status stays `0`. `rpc.js` therefore resolves the
promise, and a view that only has a rejection handler would read `items` from an
error object and render an empty state. The corrected views check for a string
`code` that starts with `VM_ERR_`, keep the code in the visible message, and
treat the reply as a failure. Transport failures still arrive as a rejected
promise and stay handled.

### 3.2 Audited declaration-consumer pairs

| View | Declaration | Previous result | Consumer expectation |
|---|---|---|---|
| `subscriptions.js` | `subscriptions.list`, `expect: { items: [] }` | array | `data[0].items` → undefined → "Подписок нет" |
| `subscriptions.js` | `servers.list`, `expect: { items: [] }` | array | `res.items` → undefined → "Серверы не найдены." |
| `profiles.js` | `profiles.list`, `expect: { items: [] }` | array | `items` and `assignments` → empty page for a successful response |
| `profiles.js` | `servers.list`, `expect: { items: [] }` | array | `serversResult.data.items` → no assignments offered |
| `overview.js` | `servers.list`, `expect: { items: [] }` | array | `serversResult.data.items` → no servers in the override list |
| `overview.js` | `status`, `expect: {}` | whole object (no-op) | whole object; the no-op declaration was removed |
| `overview.js` | `servers.get_strategy` | whole object | whole object; correct |
| `server.js` | `servers.get` | whole object | `data.server`; correct, but error handling was wrong |
| all views | operation status, add/update/remove, report, save, assign | whole object | whole object; correct |

## 4. Findings

| ID | Class | Finding | Resolution |
|---|---|---|---|
| 117-M1 | Major | `expect: { items: [] }` returned the array, so every list view rendered a successful response as empty. The subscriptions page was only the visible symptom. | All four list declarations use `expect: { '': { items: [] } }`. |
| 117-M2 | Major | `L.resolveDefault(callList(), { items: [] })`, `L.resolveDefault(callGetAuto(), {})` and `L.resolveDefault(callGet(id), null)` converted an RPC failure into a valid empty or "not found" state. | `settle()` keeps the failure; the view shows an explicit error, hides or disables dependent controls. |
| 117-M3 | Major | The test mock returned the handler result directly and bypassed `expect`; no test covered subscriptions or the server detail page. | Shared `tools/luci/rpc-sandbox.js` applies the real transformation; `check-rpc-contract.js` covers every pair. |
| 117-M4 | Major | Application errors arrive as `{code, message}` in a successful reply, so `settle`, list rendering and mutations treated a failed read as data and a failed mutation as success. Found during the task audit. | Every view checks the envelope, keeps the `VM_ERR_*` code and shows an error; mutations use the same check; the regression test covers the envelope. |
| 117-m1 | Minor | `status` carried a no-op `expect: {}`. | Removed; the contract table records the behaviour. |
| 117-m2 | Minor | The server detail page used one message for "not found" and "read failed", and one for a missing id. | Four distinct states: missing id, RPC failure, not found, loaded. |

## 5. Code and test changes

| File | Change |
|---|---|
| `luci/htdocs/luci-static/resources/view/vpnmanager/subscriptions.js` | Whole-response `expect` for both lists; envelope check and `settle` for reads and operations; error page for a failed list; disabled autoupdate controls with an explicit warning; checked mutations; safe `res.items`. |
| `luci/htdocs/luci-static/resources/view/vpnmanager/profiles.js` | Whole-response `expect` for profiles and servers lists; envelope check; checked save, remove and assign. Existing error, empty and disabled-control behaviour preserved. |
| `luci/htdocs/luci-static/resources/view/vpnmanager/overview.js` | Whole-response `expect` for the server list; no-op `expect: {}` removed; envelope check for status, reads, operations and engine actions. Existing disabled-control behaviour preserved. |
| `luci/htdocs/luci-static/resources/view/vpnmanager/server.js` | Envelope check and `settle` for the server read; distinct missing-id, failure, not-found and loaded states. |
| `tools/luci/rpc-sandbox.js` | New shared sandbox; copies the target `expect` transformation and documents its consequences. `VPNM_LUCI_VIEW_DIR` exists only for the old-versus-new demonstration. |
| `tools/luci/check-rpc-contract.js` | New regression test: numbered scenarios across subscriptions, servers, profiles, overview and server detail, including empty, non-empty, rejected and error-envelope results, mutation failure and control state. |
| `tools/luci/check-rpc-errors.js`, `check-profile-state.js`, `check-profiles-assign.js` | Mocks now pass the handler result through the real `expect` transformation. |

No generic error framework, new dependency or new page was added. The existing
LuCI notification and `alert-message` mechanisms are used.

## 6. Verification

Environment: Windows host for Node 26.13.1 checks; WSL2 Ubuntu with Go 1.27.4
for the Go and lifecycle checks. The router checks above ran over the approved
SSH path.

| Check | Command | Result |
|---|---|---|
| New RPC contract test | `node tools/luci/check-rpc-contract.js` | PASS |
| Old subscriptions view | `VPNM_LUCI_VIEW_DIR=/tmp/vpm117/old node tools/luci/check-rpc-contract.js` | FAIL `a returned subscription must be rendered` |
| Old profiles view | same test with only the previous `profiles.js` | FAIL `every returned profile must be rendered` |
| Old overview view | same test with only the previous `overview.js` | FAIL `every returned server must be offered` |
| Old server detail view | same test with only the previous `server.js` | FAIL `a server error envelope must show an error` |
| RPC error behaviour | `node tools/luci/check-rpc-errors.js` | PASS |
| Profile application state | `node tools/luci/check-profile-state.js` | PASS |
| Assignment workflow | `node tools/luci/check-profiles-assign.js` | PASS |
| Artifact, menu, ACL, allowlist | `node tools/luci/check-artifacts.js` | PASS |
| Artifact checker regression | `node tools/luci/test-artifacts.js` | `RESULT pass=5 fail=0` |
| JavaScript syntax | `node --check` on every view and `tools/luci/*.js` | exit 0 |
| Go tests | `go test ./...` | all packages ok |
| Go vet | `go vet ./...` | exit 0 |
| Lifecycle harness | `sh tools/test-lifecycle.sh` | `RESULT pass=385 fail=0 blocked=0` |
| ProcessManager harness | `sh tools/test-harness.sh` | `PASS=28 FAIL=0 BLOCKED=1` (foreign Xray process needs the real kernel) |
| Build OUT guards | `sh tools/test-build-guard.sh` | `PASS=61 FAIL=0 BLOCKED=0` |
| Overnight runner tests | `sh tools/overnight/test.sh` | 77 tests OK |
| Whitespace | `git diff --check` | clean |

The lifecycle harness installs and removes the LuCI artifacts in an isolated
root; it proves the allowlist and removal mapping, not browser behaviour.
The contract test covers both failure deliveries: a rejected promise (transport
or `reject: true`) and the `{code, message}` envelope of the daemon.

## 7. Corrected Test Build

Built with the existing workflow and the pinned Xray binary:

```sh
OUT=/tmp/vpm-testbuild/vpm117 XRAY_BIN=/home/user/work/task78-work/build/openwrt-arm64/xray \
  sh tools/build-test.sh
```

| Field | Value |
|---|---|
| Build ID | `20261213T050223Z-ef2b70c` |
| Source commit | `ef2b70c726c00680372209a6884b149682292c50` |
| Version | `0.2.0-lifecycle` |
| GOOS/GOARCH/CGO | `linux` / `arm64` / `0` |
| Payload | 12 files |
| `BUILD` SHA-256 | `b7e815fc92db3f0d1c13e28385d74fe0f6a6db80a2dc506f76e867d273f209a7` |
| `install-manifest.txt` SHA-256 | `7269b2e584b68194935fdf7538cd5d9063ea40256c2227016591c18f29c89d9b` |
| Xray (`usr/bin/xray`) | 30 015 648 B, SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |
| `overview.js` | `1231a51a49f515aa9806b5150d1b59a6d4de82533afca258a0cbce36472cdb12` |
| `profiles.js` | `2b928e2a0b6450ec7e34caea9f0acb2b231fdf9ab345506588a93d1164da4b8c` |
| `server.js` | `48d0f45f53ac3ab17aeb68e50f7243a26a0696c0e119fbba2a1848b98a25e068` |
| `subscriptions.js` | `e7693398506f1b997df1a5ef24d8c4162cc5b2f596455e7804a71de692aca72a` |

Every installed view hash equals the repository file. The artifact inventory,
installation rules and removal mapping are unchanged. This task does not install
the build: the owner authorized the removal, not a new installation.

## 8. Independent audit

The audit compared the changed declarations with the target `rpc.js`, re-read
every consumer, checked the four old views against the new test, and checked the
diff, the protected untracked patch and the build inventory.

| Area | Result |
|---|---|
| RPC declarations and consumers | No remaining declaration uses `expect: { items: [] }`; no consumer reads a property from an array |
| Error versus empty state | No `resolveDefault` left in a view; rejected promises and `{code, message}` envelopes are both explicit for lists, autoupdate, status, strategy, server detail and mutations |
| Dependent controls | Subscription list failure hides the editing page; autoupdate failure disables its controls; assignment and selection controls follow their required reads |
| Test fidelity | The sandbox applies the exact target transformation; old views fail the new test on every affected page, including the server error envelope |
| Regression coverage | All required cases present, including control enable/disable |
| Build and inventory | 12 files, allowlist and removal mapping pass; view hashes match |
| Lifecycle safety | Removal used the documented `--all` path; unexpected objects were investigated, not bypassed |
| Documentation | Report, Roadmap, analysis index, `71` check table and `52` contract paragraph updated |
| Git | Only task files changed; no reset, rebase, force push or merge; the protected patch is untouched |

No unresolved Critical or Major finding remains. Residual risks:

- The corrected Test Build is not installed, so the fix is not `verified on
  target router`; a browser check is pending.
- The LuCI page returns 403 without a session, so the authenticated menu state
  after removal was not observed.
- The removal script was executed from a copy in `/tmp`; its content equals the
  repository file of base `e4c85ad`, not the later commit (the remover did not
  change).
- A subscription with a real remote provider was not used; the contract tests
  use fixed response objects.

## 9. Open owner decisions

1. Authorization to install the corrected Test Build
   `20261213T045604Z-dfe93bf` on the AX3000T and to check the four pages in an
   authenticated browser.
2. No subscription, server or VPN configuration was added, as required.

## 10. References

- `tools/luci/rpc-sandbox.js` — target `expect` transformation and sandbox.
- `tools/luci/check-rpc-contract.js` — declaration-consumer regression test.
- `tools/test-remove.sh`, `tools/lib/common.sh` — removal contract.
- `analysis/71-lifecycle-scripts-spec.md` §11 — lifecycle scenarios.
- `analysis/52-runtime-integration-plan.md` §5.5 — browser RPC contract.
