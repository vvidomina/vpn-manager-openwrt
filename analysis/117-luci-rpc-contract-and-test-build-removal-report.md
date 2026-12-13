# Task 117 — Test Build removal and complete LuCI RPC contract fix

**Date:** 2026-12-13
**Branch:** `work` (not merged)
**Base:** `e4c85ad37460d75020724769e308792ae34afecb`
**Code and test head:** `dfe93bfb23819864f34de573d4df91dbfdf65efb`
**Corrected Test Build:** `20261213T045604Z-dfe93bf` (not installed)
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
   presented as a missing server.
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

### 3.1 Audited declaration-consumer pairs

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
| 117-m1 | Minor | `status` carried a no-op `expect: {}`. | Removed; the contract table records the behaviour. |
| 117-m2 | Minor | The server detail page used one message for "not found" and "read failed", and one for a missing id. | Four distinct states: missing id, RPC failure, not found, loaded. |

## 5. Code and test changes

| File | Change |
|---|---|
| `luci/htdocs/luci-static/resources/view/vpnmanager/subscriptions.js` | Whole-response `expect` for both lists; `settle` for the list and autoupdate reads; error page for a failed list; disabled autoupdate controls with an explicit warning; safe `res.items`. |
| `luci/htdocs/luci-static/resources/view/vpnmanager/profiles.js` | Whole-response `expect` for profiles and servers lists. Existing error, empty and disabled-control behaviour preserved. |
| `luci/htdocs/luci-static/resources/view/vpnmanager/overview.js` | Whole-response `expect` for the server list; no-op `expect: {}` removed. Existing disabled-control behaviour preserved. |
| `luci/htdocs/luci-static/resources/view/vpnmanager/server.js` | `settle` for the server read; distinct missing-id, failure, not-found and loaded states. |
| `tools/luci/rpc-sandbox.js` | New shared sandbox; copies the target `expect` transformation and documents its consequences. `VPNM_LUCI_VIEW_DIR` exists only for the old-versus-new demonstration. |
| `tools/luci/check-rpc-contract.js` | New regression test: 20 numbered scenarios across subscriptions, servers, profiles, overview and server detail, including empty, non-empty and failed results and control state. |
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
| Old server detail view | same test with only the previous `server.js` | FAIL `an empty response is a not-found state` |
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

## 7. Corrected Test Build

Built with the existing workflow and the pinned Xray binary:

```sh
OUT=/tmp/vpm-testbuild/vpm117 XRAY_BIN=/home/user/work/task78-work/build/openwrt-arm64/xray \
  sh tools/build-test.sh
```

| Field | Value |
|---|---|
| Build ID | `20261213T045604Z-dfe93bf` |
| Source commit | `dfe93bfb23819864f34de573d4df91dbfdf65efb` |
| Version | `0.2.0-lifecycle` |
| GOOS/GOARCH/CGO | `linux` / `arm64` / `0` |
| Payload | 12 files |
| `BUILD` SHA-256 | `f592567354bdd53b6aa2d4a255fc042fd9c808d91d9e1dd1ba7481ba59487ab3` |
| `install-manifest.txt` SHA-256 | `cd7be323e56574baaf193f0835e2fb96a3bcbba9e4aac5355ab148e6583728af` |
| Xray (`usr/bin/xray`) | 30 015 648 B, SHA-256 `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |
| `overview.js` | `0bf28802d1b1d6a552e2bc230dca9d6fb0e47ae90b72f6799ebff0395fe35d48` |
| `profiles.js` | `bcd2152117c9b9e5ef53041fa8ad780fd0e23adb6de637cc06d352edf603104c` |
| `server.js` | `5f52b721cf977112ead04728168c8500c76c620c7364ccf58afed03533434925` |
| `subscriptions.js` | `92ac8e60510351a4c1f65049ae11bcc48c1b7f9d6f0f8bafbfa959a3b8162320` |

Every installed view hash equals the repository file. The artifact inventory,
installation rules and removal mapping are unchanged. This task does not install
the build: the owner authorized the removal, not a new installation.

## 8. Independent audit

The audit compared the changed declarations with the target `rpc.js`, re-read
every consumer, checked the four old views against the new test, and checked the
diff, the protected untracked patch and the build inventory.

| Area | Result |
|---|---|
| RPC declarations and consumers | No remaining `expect: { items: [] }`; no consumer reads a property from an array |
| Error versus empty state | No `resolveDefault` left in a view; failed list, autoupdate, status, strategy and server reads are explicit |
| Dependent controls | Subscription list failure hides the editing page; autoupdate failure disables its controls; assignment and selection controls follow their required reads |
| Test fidelity | The sandbox applies the exact target transformation; old views fail the new test on every affected page |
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
