# Task 138 — Test Build cleanup, import validation and Task 137 documentation correction

**Date:** 2026-12-14
**Branch:** `work`
**Base:** `659ea3b8668977548326238b3ae7e0c58428d4d6` (Task 137)
**Installed build:** `20261214T054927Z-b7dcb7b`
**Final decision:** **PASS** for the requested cleanup, target import validation and
documentation scope. One unrelated Minor LuCI finding remains open (138-M1).

---

## 1. Scope and environment

The task covered four items:

1. Remove the obsolete VPN Manager Test Build and its test state from the
   AX3000T without touching unrelated OpenWrt configuration or user data.
2. Build and install the current Test Build with no production autostart.
3. Validate URI and Xray JSON imports, typed persistence and compiler output on
   the target against pinned Xray `v26.11.9`
   (`676eaf66f8f05d4d558ee7a74b4736623d3feeb9`).
4. Correct the Task 137 asynchronous wording Minor and publish the result on
   `work` without merging into `main`.

Target:

| Item | Observed |
|---|---|
| Device | Xiaomi AX3000T |
| OpenWrt | 25.12.6 `r33311-981978eff` |
| Architecture | `aarch64_cortex-a53` |
| WAN | PPPoE, up |
| LuCI | 26.320.60423, ucode runtime |

No real traffic, tunnel, balancing or failover test was performed. The corpus
contains generated fixture credentials only; no real subscription credential is
stored in the repository or in this report.

---

## 2. Cleanup

The owner approved the complete cleanup plan before execution. The old Test
Build `20261213T055101Z-4f97c67` was removed with its verified manifest. The
removed payload paths were:

| Path |
|---|
| `/etc/init.d/vpnmanager` |
| `/lib/upgrade/keep.d/vpnmanager` |
| `/usr/bin/xray` |
| `/usr/libexec/vpnmanager/vpmtestctl` |
| `/usr/sbin/vpnmand` |
| `/usr/share/luci/menu.d/luci-app-vpnmanager.json` |
| `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json` |
| `/usr/share/vpnmanager/defaults/settings.json` |
| `/www/luci-static/resources/view/vpnmanager/overview.js` |
| `/www/luci-static/resources/view/vpnmanager/profiles.js` |
| `/www/luci-static/resources/view/vpnmanager/server.js` |
| `/www/luci-static/resources/view/vpnmanager/subscriptions.js` |

Also removed: `/etc/vpnmanager-test`, `/tmp/vpm117`, the old test logs, runtime
directory, locks and the generated `/etc/vpnmanager/xray/config.json`.

Auto-update was disabled through the API and the marked crontab line was
removed. `settings.json` changed only for that setting; `subscriptions.json`
lost only `schedule_anchor`. Servers, profiles and assignments were unchanged.

Verification after cleanup:

| Check | Result |
|---|---|
| Overlay use | 23.4 MB → 264 KB |
| `vpnmand` / Xray / VPN Manager ubus objects | none |
| Network configuration hashes | unchanged |
| LuCI HTTP and SSH | available |
| Broad process kill, wildcard deletion, reboot | none |

Preserved data hashes after cleanup:

| File | SHA-256 |
|---|---|
| `settings.json` | `fcbea99124d6790cb3e8428f133fc8cc334a914c3ba13b8bb3de96f13e038d3b` |
| `servers.json` | `3b9157d3d48eb1b24e7ef616560145a97ca32c72b9012f6ffc647f98786a3632` |
| `subscriptions.json` | `ba81b8e0a0880c4898987bd32cdf96a4621bb5852ac88a0f887e3f7ba4ab9c85` |
| `profiles.json` | `89139879c5e75d3662b6daf8b0e345db5856e0a4ac998d59aa39b8efa47bdb60` |
| `assignments.json` | `8a80c1f9b17baee5bf1a32e5981c6b4308a029e0a36439b58fe685965c8e6b1a` |

Network hashes were unchanged: `network` `bbe52b60…`, `firewall` `552ad5f7…`,
`dhcp` `024d98b7…`, `wireless` `74437a31…`.

---

## 3. Parser fixes found by the corpus

The corpus exposed two parser defects. They were fixed in a separate commit
`b7dcb7b621809cca583f53616262ba4eaba18bef` before the installed build was made:

- VMess gRPC uses the URI `path` as the gRPC service name; an explicit `host`
  parameter is rejected instead of being silently mapped.
- Trojan mKCP without TLS is accepted. The TLS requirement is limited to
  WebSocket and gRPC transports.

Two focused regression tests were added. The installed build comes from this
exact commit.

---

## 4. Installed Test Build

| Item | Value |
|---|---|
| Build ID | `20261214T054927Z-b7dcb7b` |
| Source commit | `b7dcb7b621809cca583f53616262ba4eaba18bef` |
| Files | 12 |
| `build_sha256` | `a26c199bf66a2833eca6d1b6d85db563ba4507aa7142a22ee45822580277c646` |
| `vpnmand` SHA-256 | `9777fde8668b513e6f774e4f0fa35b724b8a5e9d39ef1472872349e17b6eb66a` |
| Xray SHA-256 | `1d2987a9e117849b55a933b9e419ea78cec2b05de88b7099ec1e0a48cf1a54ca` |

The manifest validates and every payload hash and mode matches. The service
starts under procd, registers 13 ubus objects and serves authenticated calls.
Xray stays stopped, no listener or route is created, and autostart is disabled
(`/etc/init.d/vpnmanager enabled` returns 1).

---

## 5. Corpus and host verification

`tools/task138/generate_corpus.py` generates
`tools/task138/corpus/fixtures.json` deterministically:

| Group | Count |
|---|---:|
| Valid URI | 24 |
| Invalid URI | 37 |
| Valid Xray JSON | 10 |
| Invalid Xray JSON | 22 |

`tools/task138/verify/main.go` parses every fixture, compares the typed model,
compiles the accepted servers and writes the generated configurations. Result:

```text
fixtures PASS: valid_uri=24 invalid_uri=37 valid_json=10 invalid_json=22 configs=34
```

All 34 generated configurations were accepted by pinned Xray `v26.11.9`
(`xray run -test`): 34 PASS, 0 FAIL. The Xray binary reported
`Xray 26.11.9 … Custom (go1.27.4 linux/amd64)` and `Configuration OK`.

---

## 6. Target API validation

`tools/task138/target_check.py` ran the corpus through the installed manager
using only its ubus API. It created a temporary rpcd session, granted only the
methods it needed, and destroyed the session at the end. It did not write
product storage directly.

Result: **100 entries PASS** (`tools/task138/corpus/target-results.json`).

| Check | Result |
|---|---|
| Invalid URI and JSON imports | 59 PASS; no product state change |
| Valid URI imports | 24 PASS; typed API fields match |
| Valid pasted JSON imports | 10 PASS; typed API fields match |
| JSON from file | PASS |
| JSON from URL | PASS |
| Static JSON update from URL | PASS; no source retained |
| Static JSON update from file | PASS; no source retained |
| Static JSON update from pasted input | PASS; no source retained |
| Ordinary URI update from URL | PASS; source retained |
| Ordinary URI update from file | PASS; source retained |
| Raw marker in product files | absent |
| Secret fields in API views | absent |

The static update check verifies the corrected asynchronous contract:

1. `subscriptions.update` returns `{op_id}`.
2. The operation runs asynchronously.
3. `vpnmanager.operation.status` reports `failed` with
   `VM_ERR_VALIDATION: subscriptions.update: a manual Xray JSON import has no update source`.
4. No fetch and no product mutation occur.

The final run started from the clean baseline and left it unchanged: one
existing subscription, two existing servers, no test subscription, no test HTTP
server and no fixture directory. All five product-file hashes matched the
baseline.

---

## 7. LuCI browser validation

The four views were loaded in headless Chrome through the DevTools protocol with
a real authenticated LuCI mount. The router uses the system root password for
LuCI, which was not available; the earlier approved method was reused: a
temporary rpcd session was created over SSH, granted the required scopes and
installed as the `sysauth_http` cookie. The session was destroyed after the
test. No password was changed and no LuCI account was created.

| Check | Result |
|---|---|
| Overview | HTTP 200; honest disabled state; no Xray process |
| Profiles | HTTP 200; built-in profiles render |
| Server detail | HTTP 200 for an existing server ID |
| Subscriptions | HTTP 200; existing subscription renders |
| Invalid pasted JSON | `VM_ERR_VALIDATION` shown; no saved row |
| Pasted JSON preview | Preview table and confirmation button render |
| Pasted JSON confirmation | `T138 Browser JSON` created with one server |
| Static update in UI | Asynchronous no-update-source error shown |
| Test subscription removal | Removed; existing subscription untouched |
| Page exceptions | 0 |
| Failed requests | 0 |

The test subscription was removed through the page. The existing subscription
`1` with two servers remained unchanged.

### Finding 138-M1 — Minor, open

The subscriptions page shows the auto-update checkbox checked and the interval
as 24 hours, while the API and `settings.json` report
`{enabled:false, interval_hours:6}`. This is a display defect only: no setting
was changed and no cron line exists.

Cause: `callGetAuto` in `subscriptions.js` has no `expect` shape. LuCI 25.12
returns the response wrapped, so `auto` falls back to `{}`; the checkbox then
renders its false attribute as checked and the interval falls back to 24. The
same class of defect was fixed for the list calls in Task 117.

This finding is outside the Task 138 import scope and was not fixed, because a
fix would require a new Test Build and a new installation. Recommended
correction: add `expect: { '': { enabled: false, interval_hours: 24 } }` to
`callGetAuto` and cover it in the LuCI sandbox.

---

## 8. Documentation correction

The Task 137 Minor was corrected in the active documents:

- `analysis/12-stage2-ubus-api.md` — `update` starts an operation and returns
  `op_id`; a static import fails asynchronously with `VM_ERR_VALIDATION`; the
  caller observes `vpnmanager.operation.status`; no fetch or mutation.
- `analysis/13-stage2-data-models.md` — the same asynchronous contract for a
  stored static import.
- `analysis/17-requirements-matrix.md` — REQ-175 acceptance now states the
  asynchronous operation and the status observation.

`README.md` now records that the import/list/detail/update/remove flow and the
four LuCI views were tested on the AX3000T, while real-provider traffic remains
separate.

No approved decision or unrelated requirement was changed.

---

## 9. Host checks

Linux/WSL2, Go 1.27.4:

| Command | Result |
|---|---|
| `go test ./...` | Pass |
| `go test -race ./internal/subscriptions ./internal/api ./internal/xray` | Pass |
| `go vet ./...` | Pass |
| `gofmt -l internal` | Empty |
| `git diff --check` | Clean |

---

## 10. Independent review

A separate review pass checked the final diff and the target evidence:

| Check | Result |
|---|---|
| Cleanup removed only approved test artifacts | Verified against the old manifest |
| User subscription, servers, profiles, assignments | Hashes unchanged |
| Network, firewall, DHCP, wireless | Hashes unchanged |
| Test Build manifest and payload hashes | 12/12 match |
| No production autostart | `enabled_rc=1` |
| Parser fixes covered by regression tests | Pass |
| Corpus covers valid and invalid URI/JSON | 93 fixtures |
| Host typed model and compiler | 34 configurations |
| Pinned Xray `v26.11.9` | 34/34 PASS |
| Target imports and no-mutation checks | 100/100 PASS |
| Static update is asynchronous | `op_id` then `operation.status` failure |
| Browser pages and import flow | PASS; 0 exceptions, 0 failed requests |
| Test data left on the router | None |
| Protected untracked files | Unchanged |
| `main` | Unchanged |

The review is a separate pass by the implementation agent, not an external
audit. No Critical or Major finding remains known. Finding 138-M1 is Minor and
open.

---

## 11. Final router state

| Item | Value |
|---|---|
| Service | running, PID 25333 |
| Xray | stopped |
| Autostart | disabled |
| Subscriptions | 1 existing |
| Servers | 2 existing |
| Test subscriptions or servers | none |
| Test HTTP listener | none |
| WAN | up |
| Product-file hashes | baseline values above |
| Network hashes | unchanged |

The installed Test Build remains installed for the next approved task. The
temporary SSH key, browser session, fixture directory, build directory and
browser profile were removed.

---

## 12. Commit and publication

The Task 138 changes are committed on `work` and pushed to `origin/work` with a
normal fast-forward push. The commit SHA is the `work` HEAD at publication; the
final task response records it and verifies that `origin/work` points to it.

`main` was not modified, merged into or pushed. The protected untracked files
`.wsl_tmp_config` and `task77-documentation-corrections.patch` were not changed.
