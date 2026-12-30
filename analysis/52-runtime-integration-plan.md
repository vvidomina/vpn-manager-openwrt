# Document 52. U9 Runtime Integration Plan with OpenWrt

**Date:** 28.11.2026; rev. 2 — 29.11.2026 (task No. 57: owner decisions Q-1…Q-10, delivery model); rev. 4 — 30.11.2026 (task No. 70: synchronization with E2/E3/W-11, closure of C-7).

**Basis:** tasks No. 56, No. 57 and No. 70; documents No. 10–No. 14, No. 17, No. 18, No. 20–No. 23, No. 44, No. 45; reports No. 48–No. 51, No. 53, No. 67–No. 69.

**Original HEAD of task No. 56:** `9e36742b38983f0a573b853497632b784795fb58` (result of task No. 55).

**Original HEAD of task No. 57:** `1a2a3de0e14b73fed55b451dc6d9a0089ff58d7f` (result of task No. 56).

**Statuses:** **[У]** approved by owner; **[П]** proposal, requires approval; **[Т]** requires technical verification (not performed); **[О]** open question to owner.

**Document boundaries.** Initially this was design: within No. 56 and No. 57 no code, init script, ACL, UCI or Storage was changed; there was no router connection; Xray, IPK/APK and packages were not built; scripts `tools/test-install.sh` and `tools/test-remove.sh` are described but not implemented. As of No. 70 E2/E3 are implemented and verified, W-11 PASSED (No. 69), ACL reconciled with No. 12 §6; other statements about device behaviour remain `[Т]` and are not presented as verified. Task No. 70 is documentation only: code, scripts, packages and router were not changed.

---

## 1. Purpose and boundaries

### 1.1. Purpose

Define a verifiable path from the accepted Go skeleton (stage 1, tasks No. 52–No. 54) to a working U9 runtime on Xiaomi AX3000T with OpenWrt 25.12.6: ubus/rpcd transport, caller identity (W-11 — PASSED), lifecycle under procd, Xray singleton, boundaries of persistent and temporary storage, Xray/Observatory integration, package build, and the sequence of subsequent tasks.

### 1.2. What is included

1. Selection and justification of ubus transport for the Go daemon.
2. Mapping of the No. 12 §6 registry onto real ubus objects and ACL groups.
3. Caller identity model and test W-11 (executed, PASSED).
4. procd lifecycle scheme and separation of three “enabled” concepts.
5. `vpnmand` and `xray` singleton mechanics.
6. Configuration and Storage path map with resolution of discrepancies.
7. Boundaries of Xray Manager, Observatory/gRPC and honest observability.
8. Build and packaging scheme for `mediatek/filogic`, `aarch64_cortex-a53`.
9. List of technical checks with separation of “host/mock” and “device only”.
10. Roadmap of subsequent tasks with acceptance criteria.
11. Three-level delivery model: Test Build → procd Integration Test → Release Candidate APK (§16).
12. Requirements for test installation and removal scripts, common install manifest and mandatory cleanup before RC (§17).

### 1.3. What is not included

- Implementation of transport, ACL enforcement, singleton, launcher, Xray configuration generator.
- Installation of Xray, APK/IPK build, any router changes.
- Return of excluded U8/beta v1 functions: Blocklists, Quick Block, custom failover/failback, IPv6 Guard, individual DNS attribution, user event feed, resource monitoring. (DNS Manager is no longer in this list: it is approved for v1 as Phase 7, owner decision `analysis/14` §1.11.)
- Opening a TCP/UDP application port, HTTP API, own REST, arbitrary shell bridge, new user Unix socket as IPC.

### 1.4. Constraints in effect while reading this document

Any `[П]` item is **not** an agreed decision. A `[Т]` item does not allow a guarantee. An `[О]` item blocks the corresponding implementation until the owner answers.

---

## 2. Current repository and device state

### 2.1. Repository

| Parameter | Value |
|---|---|
| Branch | `main` = `origin/main` = `1a2a3de0e14b73fed55b451dc6d9a0089ff58d7f` (at start of task No. 57; in No. 56 it was `9e36742`) |
| Local historical branch | `architecture` = `fb0baad5dd4fa44a3dba270670b99a7a15379aec` (not published) |
| Working tree | clean at start of tasks No. 56 and No. 57 |
| Go module | `github.com/vvidomina/vpn-manager-openwrt`, `go 1.27.4` (decision O-6, report No. 76), **no external dependencies** |
| Skeleton | `cmd/vpnmand` (foreground, flags `-config`, `-runtime-dir`, `-log-level`, `-version`; `-state-dir` replaced in R3, `/var/lib/vpnmanager` not used), `internal/{api,config,core,devices,logging,policy,profiles,state,storage,subscriptions,txn}`, `luci/`, `files/` |
| ACL file | `luci/acl.d/luci-app-vpnmanager.json` contains a separate object `vpnmanager.operation` and three technical groups (`luci-app-vpnmanager`, `-control`, `-admin`). Two-way reconciliation with No. 12 §6 in task No. 70: 13 objects, 48 methods, no discrepancies; JSON valid. The defect claim (C-7) was stale and closed in No. 70 |

### 2.2. Device

| Parameter | Value |
|---|---|
| Model / firmware | Xiaomi Mi Router AX3000T, OpenWrt 25.12.6 r33311, `mediatek/filogic`, `aarch64_cortex-a53`, Linux 6.12.112 |
| Package manager | APK, apk-tools 3.0.5, 182 installed packages |
| State after task No. 55 | beta v1 and old VPN components removed; `xray-core` absent; `/etc/config` without `xray`, `forkop`, `bridger`, `v2raya`, `zapret.tmp`; crontab empty; `/root` empty; `/overlay` ≈ 55 724 kB free |
| Preserved intentionally | `network.wan.type='bridge'`, three DNS entries (`/mask.icloud.com/`, `/mask-h2.icloud.com/`, `/use-application-dns.net/`), `inet fw4`, standard rules |
| U9 / Xray / IPK | **not installed** |
| U9 runtime checks | **not performed**: ubus object, procd cycle, `flock`, gRPC, nft, DNS (standard router DNS remains current; DNS Manager is Phase 7) |

Consequences: (1) all technical claims in this plan about device behaviour are `[Т]`; (2) the Xray version for future installation is not inherited from beta v1 (`26.10.21-r1` was removed and is not the approved U9 version); (3) any work on the device requires a separate window and permission (No. 23, No. 45).

---

## 3. ubus/rpcd architecture

### 3.1. Participant roles `[У]`

| Participant | Role | What it does not do |
|---|---|---|
| `ubusd` | broker: object registration, invoke routing, event delivery | does not check application-level method rights |
| `rpcd` | object `session` (login/access/get/set), rpcd ACL, proxy for `uci`/`file` | does not implement `vpnmanager.*` methods |
| `uhttpd` + `uhttpd-mod-ubus` | HTTP JSON-RPC gateway `/ubus`: `list`, `call`, injection of `ubus_rpc_session`, `session.access` check before call | does not store application state |
| `vpnmand` | **owner** of all `vpnmanager*` objects, sole implementation of No. 12 §6 registry methods, re-check of rights, event publication | does not open a port, has no HTTP, accepts no shell commands, registers no objects outside the registry |
| LuCI JS | client: `rpc.declare({object, method})` → `POST /ubus` | does not write UCI, does not subscribe to ubus events (see §5.5) |

Call flow: `browser → uhttpd-mod-ubus (JSON-RPC) → session.access (ACL check) → ubusd (invoke) → vpnmand (re-check) → Core`.

**ACL catalog.** Project groups (`read`/`control`/`admin`) are declared in `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json`: from there rpcd reads LuCI application ACLs and answers `session.access` by them. Directory `/usr/share/acl.d/` belongs to a separate ACL mechanism of `ubusd` itself and does not manage project rights; a second ACL file for the same methods is not created.

### 3.2. Transport requirements

1. Only ubus through rpcd/ubusd; no application network listeners (D-05).
2. Multiple objects: `vpnmanager`, `vpnmanager.config`, `vpnmanager.servers`, `vpnmanager.subscriptions`, `vpnmanager.profiles`, `vpnmanager.devices`, `vpnmanager.policy`, `vpnmanager.maintenance`, `vpnmanager.audit`, `vpnmanager.logs`, `vpnmanager.diagnostics`, `vpnmanager.backup`, `vpnmanager.operation` (No. 12 §2).
3. Argument typing through blobmsg policies (`UBUS_METHOD`/`UBUS_METHOD_MAP` in C; an equivalent in Go is mandatory), so a wrong type yields `UBUS_STATUS_INVALID_ARGUMENT`, not a panic.
4. Limits from No. 12 §1: body ≤ 256 KB, list ≤ 1000, string ≤ 4 KB — checked in the daemon, not in ACL.
5. Long operations: the handler must not block the event loop; a deferred response (`ubus_defer_request`/`ubus_complete_deferred_request`) and `op_id` are used.
6. Events: `ubus_send_event` with type `vpnmanager.event`; the No. 12 §5 envelope inside `data`.
7. Disconnect/reconnect: on loss of connection to `ubusd` the daemon does not terminate VPN operation and does not remove policy; it reconnects and re-registers objects; missed events are not replayed, subscribers receive `resync_required` (§5.4).

### 3.3. Boundaries

Transport is an **adapter**: it performs blobmsg parsing, schema validation, `api.Service` invocation, response serialization and event publication. Business logic remains in Core and modules; transport owns no system resource.
## 4. Transport implementation options

### 4.1. Comparison

| Criterion | A. cgo + libubus in daemon process | B. Minimal C adapter over libubus | C. rpcd/ucode adapter | D. Pure Go ubus client/server |
|---|---|---|---|---|
| Compatibility with 25.12.6 | full: `libubus`/`libubox` are standard base-system packages | full, same ABI | full (rpcd supports ucode plugins) | ubusd protocol is not a stable public API; server side (object registration, peer attributes) is not implemented in Go |
| Dependencies | `libubus`, `libubox`, `libblobmsg-json`, CGO, SDK toolchain | same + one C file | `rpcd`, `ucode`, `ucode-mod-ubus` | external Go library (forbidden in No. 56, not verified) |
| Support complexity | medium: cgo rules, single uloop thread, blob ownership | lower than A: all cgo isolated in one file | high: second process, schema duplication, IPC | high: own TLV protocol implementation |
| Security | ACL — ubusd/rpcd; daemon sees `req.acl` | same | ACL evaluated in rpcd; daemon cannot re-check | ACL depends on third-party code; risk of errors |
| ACL | standard `/usr/share/rpcd/acl.d/*.json` | same | same | same, but verified in foreign code |
| Caller identity | `req->acl.user/group` + `ubus_rpc_session` in message | same, single extraction point | sid available only inside rpcd | peer invoke attributes must be parsed manually |
| Events | `ubus_send_event` from the same connection | same | from rpcd, not from daemon | manual |
| Long operations | `ubus_defer_request` + uloop timeout | same | limited by rpcd plugin architecture | manual, risk of blocking |
| Host testing | partly: ubusd exists in OpenWrt container; adapter unit tests with fake layer | better: C layer tested separately, Go on mocks | requires rpcd+ucode | requires own emulator |
| Size/RSS | +tens of KB to binary, +several hundred KB RSS (libubox already in system) | as A | +rpcd process already runs; ucode RAM | comparable to A |

### 4.2. Primary option — A `[П]` — **superseded**

> **Superseded (task No. 66, 29.11.2026).** Option A is not in force: `CGO_ENABLED=0` is a build contract (`AGENTS.md` §5), so transport is a pure Go implementation of ubus (option D) without cgo and without external dependencies. Rationale — `analysis/66-w11-decisions-and-e2-design.md` §5–§6. The text below is preserved as selection history.

**cgo binding over standard `libubus`/`libubox` inside `vpnmand`.**

Rationale:

1. This is the only way to implement the **owner** of objects in the same process as Core (requirement “daemon re-checks rights” No. 12 §6 item 3, No. 12 §9).
2. `req->acl` is available only to a native handler: `struct ubus_request_data` contains `peer`, `seq` and `struct ubus_acl_key acl {user, group, object}`; fields `acl` are filled from attributes `UBUS_ATTR_USER`/`UBUS_ATTR_GROUP` in `ubus_process_invoke()` (openwrt/ubus `libubus.h`, `libubus-obj.c`).
3. ACL remains standard: rpcd stores sessions and reads ACL files from `/usr/share/rpcd/acl.d/`; the application needs no own rights layer.
4. Events, deferred responses and timeouts are standard libubus mechanisms.
5. Dependencies are base-system OpenWrt packages already present on the device; no new daemons or ports appear.
6. ABI: `libubus`/`libubox` are versioned (`ABI_VERSION` in the package). The package binary must be built **in the SDK of the same branch** as the firmware; moving the binary between releases is not guaranteed `[Т]`.

Known costs that must not be concealed:

- **Threading model.** libubus is not thread-safe: one connection — one `uloop` cycle. All libubus calls run in one dedicated OS thread (C cycle); Go goroutines communicate with it through command channels, and responses are returned only from that thread. The handler must not block: long work goes to Core, the response is returned through `ubus_defer_request`/`ubus_complete_deferred_request`.
- **Memory ownership.** Pointers `blob_attr*` live only for the duration of the handler; Go must copy values (strings, numbers) before returning. Reverse transfer — only through `blob_buf` in the C layer.
- **cgo and cross-build.** Requires SDK toolchain `aarch64-openwrt-linux-musl-gcc` and `CGO_ENABLED=1`; reproducibility outside the SDK is not guaranteed.
- **`uloop` and signals.** Handling `SIGTERM`/`SIGHUP` remains in Go; the C cycle must not intercept signals, otherwise procd stop behaviour changes.

### 4.3. Reserve option — B `[П]`

**Minimal C adapter** (one file `ubus_bridge.c` + header): object registration by table, extraction of `req->acl` and `ubus_rpc_session`, conversion blobmsg → compact representation (JSON string or flat structure), call of an exported Go function, return of response.

When applied: if option A proves unsupportable due to cgo rules (for example, Go runtime and `uloop` cannot be safely separated in one process) or if review requires minimizing cgo code. It gives: one audit point for memory ownership, simple unit test of the C layer, the same dependencies and size.

Cost: data copying, additional schema translation layer, duplication of method table (C and Go).

### 4.4. Rejected options

**C. rpcd/ucode adapter — rejected.** rpcd can indeed register ubus objects from ucode plugins (`/usr/share/rpcd/ucode/*.uc`, `examples/ucode/example-plugin.uc`, `ucode.c`); ucode module `ubus` can `publish`. But objects and methods in this case live **in the rpcd process**, not in the daemon:

1. Business logic would end up in ucode or require IPC “rpcd → vpnmand”, i.e. a new user channel forbidden by §4.2 of the task and architecture D-05.
2. The daemon could not “re-check rights”: `req->acl` and sid remain in rpcd.
3. A ucode plugin does not own the Xray process, `flock` and nftables; it would become a parallel control layer — a direct violation of AGENTS §1.
4. A second source of truth for API schemas appears.

Permissible future use of ucode: only as a **thin local bridge for events** (see §5.5) and only by a separate owner decision `[О]`.

**D. Pure Go without cgo — historically rejected as primary; superseded by decision No. 66 and implementation E2.** Below is the argumentation as of No. 56; the current result is the insert “Update No. 66” and §4.5. Technically it is possible to connect to `/var/run/ubus/ubus.sock` and call methods (existing third-party clients use HTTP JSON-RPC or unix socket), but:

1. Registering an object, accepting invoke and parsing peer attributes in Go means a custom implementation of the binary TLV protocol of ubusd, which has no stable public contract.
2. There is no supported server implementation in Go; third-party libraries are client-side, require adding a dependency (forbidden in No. 56) and are unverified for 25.12.6.
3. An error in parsing the caller’s attributes directly breaks W-11.
3. An error in parsing the caller's attributes directly breaks W-11.

The option is retained in the risk register as a migration path if cgo proves unacceptable under build requirements `[О]`.

**Update No. 66:** option D is accepted as primary (see the insert in §4.2).

### 4.5. Selection result

**Current result (updated No. 66/No. 67):** primary and implemented — **D**, pure Go without cgo (E2). Options A and reserve B are historical, superseded; the description above is preserved as design history. A move to cgo is not required and is not planned without a separate owner decision and proven necessity.

---

## 5. API and ACL

### 5.1. Mapping of the No. 12 §6 registry

The registry is the single source of truth. A ubus object is a flat dotted name; nesting “method inside object” is not allowed.

| ubus object | Methods | Mutates |
|---|---|---|
| `vpnmanager` | `status`, `enable`, `disable`, `reload` | yes |
| `vpnmanager.config` | `get`, `set`, `validate`, `apply`, `discard` | yes |
| `vpnmanager.servers` | `list`, `get`, `get_strategy`, `set_strategy`, `set_override` | yes |
| `vpnmanager.subscriptions` | `list`, `add`, `update`, `remove`, `reorder`, `report`, `get_autoupdate`, `set_autoupdate` | yes |
| `vpnmanager.profiles` | `list`, `get`, `save`, `remove`, `assign` | yes |
| `vpnmanager.devices` | `list`, `rename`, `set_mode`, `delete` | yes |
| `vpnmanager.policy` | `status`, `set_udp` | yes (allowlist) |
| `vpnmanager.maintenance` | `status`, `enter`, `exit` | yes |
| `vpnmanager.audit` | `list`, `undo` | yes (undo) |
| `vpnmanager.logs` | `list`, `tail`, `get_rotation` | no |
| `vpnmanager.diagnostics` | `report`, `listeners` | no |
| `vpnmanager.backup` | `create`, `list`, `restore` | yes |
| **`vpnmanager.operation`** | **`status`, `cancel`** | no (except cancel) |

Mandatory properties:

1. `vpnmanager.status` belongs only to the object `vpnmanager`.
2. `vpnmanager.operation.status` and `vpnmanager.operation.cancel` belong to the **separate** object `vpnmanager.operation`.
3. The following are not registered in the current build: `vpnmanager.version`, `vpnmanager.blocklists`, `vpnmanager.ipv6`; stubs are not created. `vpnmanager.dns` is not registered yet but is planned for Phase 7 (DNS Manager) and must not be treated as permanently absent. A missing ubus object → system `UBUS_STATUS_NOT_FOUND` (code 4); an existing object without the requested method → `UBUS_STATUS_METHOD_NOT_FOUND` (code 3). `VM_ERR_UNSUPPORTED` is only an application error of an **existing** method that does not support the requested capability in v1 (for example, an unsupported Xray version in `servers.set_strategy`); it does not replace system errors for missing object or method.

### 5.2. ACL groups

Three rpcd groups, as in No. 12 §6: `read` (view and diagnostics), `control` (VPN and data control), `admin` (backup/restore, `devices.delete`). Requirements:

1. Reading status does not grant the right to change.
2. `backup.create|restore` and `devices.delete` — `admin` only; `devices.rename` and `devices.set_mode` — `control` only; `devices.list` — read/control/admin. The old `devices.forget`/`devices.merge` methods, `default` mode and Temporary DIRECT methods are superseded/removed and absent. The log rotation threshold is not configurable: `set_rotation` is absent from the API and LuCI (O-2).
3. `vpnmanager.operation.status` — in all groups; `cancel` — `control` only.
4. Each group declares an object once; there are no duplicate keys.
5. `blocklists` and `ipv6` are absent from ACL. `dns` is not yet in ACL but is planned for Phase 7 (DNS Manager) and must not be treated as permanently absent.
6. The UI receives no `uci` write rights.
7. The daemon re-checks the right and does not rely on rpcd ACL.
8. The group file is `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json`; directory `/usr/share/acl.d/` (ACL of `ubusd` itself) is not used for project rights. In the repository the file lies in `luci/acl.d/luci-app-vpnmanager.json` and on installation goes into `/usr/share/rpcd/acl.d/`.

### 5.3. Defects of the current ACL file (not corrected)

`luci/acl.d/luci-app-vpnmanager.json` contains:

```json
"read":  { "ubus": { "vpnmanager": ["status", "operation"] } },
"write": { "ubus": { "vpnmanager": ["operation"] } }
```

Violations: `operation` is declared as a method of `vpnmanager` (not in the registry); the `write` group grants the right to `operation` without `control` semantics; objects `vpnmanager.operation` and the rest from §5.1 are absent. Correction is R1 (No. 56 and No. 57 forbid changing ACL); until corrected the ACL does not conform to No. 12 §6.

**Phase 5 ACL update (2026-12-21).** `luci/acl.d/luci-app-vpnmanager.json` now grants `list` in all read blocks, `rename` and `set_mode` in `control`, and `delete` in `admin`. The old `merge`/`forget` methods and all Temporary DIRECT methods are absent; the file matches No. 12 §3.6/§6. No direct UCI or shell rights are added.

### 5.4. Events `vpnmanager.event`

Format is No. 12 §5: envelope `{seq, ts, type, data}`; `seq` is monotonic within the lifetime of the process, `ts` is Unix ms UTC. Types: `state`, `intent`, `config`, `servers`, `operation`, `service.fallback_entered|left` (only `source="derived"`), `subscription.updated|update_failed`, `strategy.changed`, `override.set|preserved|reset`, `logrotate.completed|failed`. Phase 5 does not add or publish a `devices` event; desired state is read through `Resolve`.

Rules:

1. `vpnmanager.event` is the **name of the ubus event type**, not an object and not a method. Publication is the mechanism for sending a ubus event (`ubus_send_event(ctx, "vpnmanager.event", blob)`); listening is `ubus listen vpnmanager.event`. `ubus subscribe` concerns subscription to object notifications and does not describe listening to an event type.
2. The local subscriber buffer is limited; on overflow `resync_required` (a field inside `data`) is published to it, after which the subscriber must re-read `vpnmanager.status`. This is a signal to local daemon subscribers, not delivery of an event to the browser: LuCI does not subscribe to ubus events (§5.5). An event is never a source of truth.
3. Events contain no secrets (URL with token, UUID, keys) — only masks.
4. There is no common event history, ring journal or analytics; `seq` is not persisted across restarts (§13 forbids an own event bus).
5. `state`/`intent`/`config`/`operation` are transient signals, not a journal (No. 13 §8.2).
6. Phase 5 adds no `devices` event, no event history and no online/offline stream. Device mutations are synchronous (no `op_id`); Temporary DIRECT is removed completely by D-21, so no expiry timer, NTP hotplug handler, runtime marker or SIGHUP wake path exists. The existing `waitForSignals()` SIGHUP handling remains logged and ignored; Device Manager uses request-driven refresh only and adds no daemon, cron, watchdog, scheduler or polling loop.

### 5.5. Event delivery to LuCI — limitation `[Т]`

`uhttpd-mod-ubus` implements JSON-RPC `list` and `call`; `LuCI.rpc` (`rpc.js`) provides `list`, `declare`, `getSessionID`, interceptors — **there is no method for subscribing to ubus events in the browser API**. `ubus listen` works only from a local socket.

The exact OpenWrt 25.12.6 `rpc.js` also defines the response contract: with `expect: { items: [] }` it returns the `items` array itself, and a consumer that reads `result.items` gets `undefined`. A view that needs the whole response declares `expect: { '': { items: [] } }`; the empty key keeps `result` unchanged and still checks its type.

`expect` never proves success, and a rejected promise is not the only failure delivery: the daemon reports `VM_ERR_*` as `{code, message}` in a ubus data reply with status `0`, which `rpc.js` resolves. A view must check that envelope and must not replace either failure with an empty list, a default object or a success notification. The verified contract, the affected views and the host regression test are in `analysis/117`.

Consequence: the UI **cannot** receive `vpnmanager.event` directly. Options:

| Option | Assessment |
|---|---|
| **P1. Polling `status`/`operation.status` from the UI** `[У]` (Q-9, 29.11.2026) | standard LuCI mechanism (`Request.poll`, intervals from No. 22: 2–5 / 5 / 5–10 / 30–60 s); no new code on the router; events remain for local subscribers and diagnostics. Approved |
| P2. rpcd ucode bridge → browser via long-poll | new server layer and channel; rejected (§4.4) |
| P3. SSE/WebSocket from the daemon | direct violation of the ban on a port and HTTP API |

With P1 the No. 12 §5 requirement “on subscriber buffer overflow the UI receives `resync_required`” applies to local subscribers; the UI on polling relies on `revision`/`seq` in the `status` response and detects divergence itself.

**Approved (Q-9):** polling is the v1 model; polling frequency adapts to operation state and tab; parallel identical requests are prevented; after connectivity recovery a full `status` request is performed; `vpnmanager.event` events remain for local subscribers; no own HTTP API, SSE or WebSocket is added; events are not turned into a history-storage subsystem. The No. 12 §5 wording about `resync_required` for the UI is read through the polling model: the UI is not a ubus subscriber, and neither `vpnmanager.event` nor `resync_required` is delivered to the browser.

### 5.6. Validation and errors

- The argument schema is defined once (method table) and used both for the blobmsg policy and for unit tests.
- `VM_ERR_*` codes from No. 12 §1; ubus status is transport-level only (`INVALID_ARGUMENT` for wrong type/size, `NOT_FOUND` for unknown object/op_id, `PERMISSION_DENIED` for W-11, `TIMEOUT` for an expired handler).
- `message` is for humans, `code` is for logic; the error text contains no paths with secrets.

---

## 6. Caller identity and W-11

### 6.1. What was established from sources

| Fact | Source |
|---|---|
| `struct ubus_request_data` contains `peer` (uint32), `seq`, `struct ubus_acl_key acl {user, group, object}` | openwrt/ubus `libubus.h` |
| `acl.user`/`acl.group` are filled **only** if the message contains `UBUS_ATTR_USER` and `UBUS_ATTR_GROUP`; `acl.object` is the object name | `libubus-obj.c`, `ubus_process_invoke()` |
| `UBUS_ATTR_USER`/`UBUS_ATTR_GROUP` are added by **ubusd** when forwarding invoke, from `cl->user`/`cl->group` — that is, from the credentials of the **sending process** recorded by the broker | `ubusd_proto.c`, `ubusd_forward_invoke()` |
| The `user` field in the JSON request body does not affect `req.acl` | consequence: `acl` is formed from message attributes, not from blobmsg data |
| `uhttpd-mod-ubus` before calling an object requests `session.access {ubus_rpc_session, object, function}` and rejects on `access=false` | `uhttpd/ubus.c`, `uh_ubus_allowed()` |
| The HTTP gateway **itself adds** `ubus_rpc_session` to the call arguments; an attempt to pass sid in the HTTP request body is rejected | ubus/LuCI documentation, LuCI maintainer clarification `[Т]` — requires verification on 25.12.6 |
| rpcd in `master` (commit 2026-10-28) added `rpc_session_pre_invoke()`, which for a non-root caller checks the session ACL by `sid` from the message | openwrt/rpcd `session.c` `[Т]` — presence in 25.12.6 not confirmed |
| `session.get` returns `ubus_rpc_session`, `timeout`, `expires`, `acls`, `data` (including `username`) | openwrt/rpcd `session.c`, `rpc_session_to_blob()` |

### 6.2. Key conclusion: two different “users”

1. **`req.acl.user`** is the uid of the **process that sent the invoke**. On a browser call this is `uhttpd` (usually root), on a console call it is the user’s shell. This is **not** the identity of the person in LuCI.
2. **`ubus_rpc_session`** is the server-side rpcd session identifier tied to a verified user name and their ACL. Only it distinguishes an administrator in LuCI from an unprivileged user.

Therefore `req.acl.user == "root"` **must not** be read as “the caller is a LuCI administrator”: on an HTTP call this is always the transport. Absence of sid with `acl.user == "root"` means only a local root CLI; this is a transport classification, not a permission: without a valid SID the call is rejected.

Additionally: `SO_PEERCRED` on the connection to `ubusd` returns **ubusd**, not the author of the request: the daemon has a single AF_UNIX connection to the broker. `SO_PEERCRED` applies only to its own socket, which is forbidden (§4.2 of the task). Therefore “peer credentials” in the sense of “UID of the caller” are unavailable through ubus; available are `req->peer` (internal ubusd client id) and the `acl` attributes.

### 6.3. Active verification mechanism `[У]` (strict mode; implemented in E3)

**Current implementation:** `session.access` is a mandatory daemon check; SID is required for all calls, including local CLI; a call without SID does not receive automatic root privileges and is rejected. Requests through LuCI/uhttpd must also have a valid rpcd session and pass re-check of permissions inside the daemon. Authorization is fail-closed; the `session.access` deadline is no more than 2 s for the whole verification process; there are no retries and no caching of the result.

**Q-7.** The owner’s direction allowed a local root CLI without SID only with reliable confirmation of local root, but such a bypass **is not implemented**. The possibility of a separate mode remains an open question Q-7 for a future explicit owner decision; until then strict mode applies and changing it independently is forbidden.

Algorithm on every call:

1. Extract `ubus_rpc_session` from the arguments (only as a string; do not read any other identity fields).
2. If sid is absent — the call is rejected: `VM_ERR_FORBIDDEN`. Local CLI is not an exception; there are no automatic root privileges; root CLI bypass is not implemented (Q-7 is a separate future question).
3. If sid is present:
   - reject `sid == "00000000000000000000000000000000"` (default session: unauthenticated access) — verified in W-11: HTTP and CLI with zero/empty SID are rejected (No. 69 §17.3);
   - call `session.access {ubus_rpc_session: sid, scope:"ubus", object:<obj>, function:<method>}` through the daemon’s local ubus connection; `access=false` → `VM_ERR_FORBIDDEN`;
   - if `actor` is needed — call `session.get {keys:["username"]}`; if `session.get` is unavailable use `actor="sid:<first 8 characters>"`, but never a name from the request;
   - match the method’s required group (`read`/`control`/`admin`) against the ACL result; for `admin` methods additionally require `session.access` on the object/function from the admin group.
4. Any `user`, `username`, `actor`, `uid` field in the request body is ignored; the verified subject is always recorded in the audit.
5. Timeout on `session.access` is 2 s, without retries; timeout → `VM_ERR_FORBIDDEN` (fail-closed), not “allow”.

**What this gives.** Authorization relies on rpcd data that the browser cannot forge (sid is the bearer token of the session). Fields `user`, `username`, `actor`, `uid`, `req.acl.*`, `UBUS_ATTR_USER`, `UBUS_ATTR_GROUP` and `SO_PEERCRED` do not substitute identity and do not grant privileges. A process running as root (uhttpd) does not automatically receive rights: for the HTTP path a valid session is mandatory.

**What this does not give (must not be claimed):**

- protection against sid theft (equivalent to LuCI session theft);
- permission differentiation within one administrator (there is no role model in v1);
- independence from the behaviour of `uhttpd`/`rpcd` on a specific firmware — W-11 PASSED on 25.12.6, but residual L-2 (login with ACL file) was not checked;
- security against local root that has compromised the daemon itself: root on the device already has full access; strict mode creates no additional exception.

### 6.4. Test W-11 (executed — PASSED)

Conditions: target OpenWrt 25.12.6 on AX3000T, a test object with `read`/`control`/`admin` methods, an unprivileged LuCI user with reduced ACL, a separate window and owner permission. Executed in No. 64/No. 69.

| No. | Step | Expected result | What it confirms |
|---|---|---|---|
| 1 | `ubus -v list vpnmanager` and `vpnmanager.operation` | objects and methods match §5.1; `version`, `blocklists`, `ipv6` absent; `dns` absent in current build but planned for Phase 7 | No. 12 §6 registry |
| 2 | `ubus call vpnmanager status` as root **without SID** | rejection `VM_ERR_FORBIDDEN`; log `missing_sid`, `source=local`; `actor=root` is not accepted | SID is mandatory for local CLI |
| 2a | The same call as root **with a valid read-SID** | `session.access` = true; call passes; `actor` is the username from `session.get` or `sid:<8>`, not UID | SID is the sole source of identity |
| 3 | HTTP call from LuCI with a valid administrator session | success; `actor` = session user name | sid → `session.get` |
| 4 | The same call with `user:"root"`, but a read-only user session on a `control` method | `VM_ERR_FORBIDDEN`; field `user` has no effect | ignoring `user` |
| 5 | Call with `sid` of another (foreign/expired) session | `VM_ERR_FORBIDDEN`; subject in audit is not substituted | binding sid to session |
| 6 | Call with `sid` = `000…0` | `VM_ERR_FORBIDDEN` | refusal of default session |
| 7 | HTTP request with `ubus_rpc_session` in the body | rejected by the gateway **or** sid ignored by the daemon | impossibility of sid substitution from the browser |
| 8 | `ubus call` from an unprivileged local user without ACL | `PERMISSION_DENIED` (ubusd) or `VM_ERR_FORBIDDEN` (daemon) | two levels of checks |
| 9 | Direct `session.access` call with the same set | result matches the daemon’s decision | absence of ACL divergence |
| 10 | Audit log check | `actor` from the session, not from the request; no secrets | audit §12 §9 |
| 11 | Stopping `rpcd` / loss of connection | daemon answers fail-closed, not “allow” | refusal on rpcd unavailability |
| 12 | rpcd/uhttpd version check | versions and presence of `rpc_session_pre_invoke` recorded | portability to 25.12.6 |

**Historical note.** In the first edition of this plan step 2 erroneously expected success for a local root CLI without SID and `actor=root`. The actual W-11 run recorded the opposite: a call without SID is rejected (`missing_sid`, `source=local`), and actor for a call with SID is determined through `session.get` (No. 69 §17.3–§17.4). The active instruction is corrected; report No. 69 and its 12 criteria are not rewritten.

Success criteria: steps 4–7 and 11 are mandatory and must result in rejection; step 2 must result in rejection; steps 2a, 3 and 10 — correct subject; no divergence between `session.access` and the daemon decision.

**Result:** 12 PASS, 0 FAIL, 0 BLOCKED in a single sequential run; 50 PASS / 0 FAIL / 0 ABORT over tests; 13 objects on real `ubusd`, 48 methods; step 7 — 4 variants `-32002` on real uhttpd; `SIGSTOP` → rejection in 2.00 s; rpcd stop restored by watchdog. Source — No. 69 §17.3–§17.4. Limitations L-1…L-5 — No. 69 §17.5.

### 6.5. Status

W-11 **PASSED** (`RT-16` closed in the verified part; `RB-07` — main requirement met; residual L-2 open). Actual behaviour of `uhttpd-mod-ubus`/`rpcd` on 25.12.6 verified on the device. Weakening the model (for example trusting `acl.user` as a user name or the `user` field) remains forbidden. The daemon requires a session even for CLI; root CLI bypass is not implemented (Q-7 is a separate question).

---

## 7. procd lifecycle

### 7.1. Current configuration (fact)

`files/init.d/vpnmanager`: `START=95`, `STOP=10`, `USE_PROCD=1`, one `procd_open_instance`, command `/usr/sbin/vpnmand -config /etc/vpnmanager/settings.json -runtime-dir /tmp/vpnmanager -log-level info`, `respawn 3600 5 5`, `stdout 1`, `stderr 1`, `procd_set_param file "$CONFIG"`; UCI trigger removed. Runtime, lock and log directories are prepared in `start_service`; persistent data is created by Storage. **Fact after task No. 75 (R3).**

`cmd/vpnmand/main.go`: foreground, `SIGINT`/`SIGTERM` — graceful shutdown (Core.Stop with 10 s timeout), `SIGHUP` — logged and ignored.
### 7.2. Actual semantics of mechanisms (from documentation and sources)

| Mechanism | Semantics | Consequence for the project |
|---|---|---|
| `respawn <threshold> <timeout> <retry>` | a process that lived less than `threshold` is considered crashed; after `retry` fast crashes respawn stops; a process that lived longer than `threshold` is restarted unconditionally and the counter resets | `3600 5 5` is retained; the sixth fast failure leaves the service stopped |
| `procd_set_param file <path>` | the file(s) are hashed; `reload` restarts the instance only if the hash changed | change to `settings.json` + `reload` = restart; **no automatic** reread on file change |
| `procd_add_reload_trigger "<uci>"` | a `config.change` event for a UCI package calls `/etc/init.d/<svc> reload` | the daemon does not read UCI; the trigger is useful only if UCI affects startup (see §7.3) |
| `reload` (rc.common) | calls `reload_service`; by default stop/start only when the computed command line changed, plus `file`/trigger rules | “reload” ≠ “reread settings in memory” |
| `SIGHUP` | daemon ignores it | configuration reload — through procd or the API `vpnmanager.reload` |
| `stdout 1`/`stderr 1` | output to syslog (`logread`) | system logging stays active; since Task 146 `vpnmand` also writes the same formatted line to `/var/log/vpnmanager/vpnmanager.log` (mode `0600`, no custom daemon) |

### 7.3. Three “enabled” concepts — separated `[У]` (Q-1, 29.11.2026)

| Concept | Where now | What it means | Decision `[У]` |
|---|---|---|---|
| Daemon autostart on boot | symlink `/etc/rc.d/S95vpnmanager` (`/etc/init.d/vpnmanager enable`) | whether to start `vpnmand` after reboot | **the only** switch — standard rc.common; autostart is enabled on first installation of the operational APK; on upgrade the administrator’s previously chosen state is preserved |
| `option enabled` in `/etc/config/vpnmanager` | package file, value `0` | currently read by nobody; if retained it would become a second source of truth | **removed** as an independent switch; the file itself is not created or shipped in v1 (O-3); UI and code do not read it |
| User `intent` | `settings.json` (No. 13 §1) | whether the user wants VPN to work | single source of truth; `/etc/vpnmanager/settings.json`; actual state — only through Snapshot |

Consequences that must not be mixed:

1. **The daemon runs with `intent=disabled`.** Daemon autostart does not turn on VPN: after router boot `vpnmand` may run when VPN is disabled by the user. Otherwise the UI could not turn VPN on and status would become unavailable.
2. **Autostart is not “enabled”.** “Disabled by user” is a service state (engine stopped, rules removed), not absence of the daemon.
3. **Package upgrade does not reset autostart.** If the administrator disabled it, the upgrade does not recreate the symlink.
4. **No second source of truth.** Neither UCI nor a file in `/etc/config` duplicates `intent`, strategy, servers or profiles.

**Other UCI settings.** After removal of `option enabled` there are no user parameters that the daemon would read. `procd_add_reload_trigger "vpnmanager"` does not affect startup (the daemon does not read UCI). Resolution O-3: the file `/etc/config/vpnmanager` is not created or shipped in v1 (§9.5); removal of the file from the package and init script is work R3; in No. 59 package files were not changed, in No. 75 the UCI trigger and file were removed.

Consequences for the init script (future task; not changed in No. 56/No. 57): remove `option enabled`, replace `procd_set_param file` with the actual settings file (`/etc/vpnmanager/settings.json`), reconsider `procd_add_reload_trigger`, pass `-runtime-dir /tmp/vpnmanager`, create directory `/var/run/vpn-manager` with mode `0700`.

### 7.4. State machine of service `vpnmand` under procd

The scheme below describes the lifecycle of the parent daemon `vpnmand` under procd.
States `crashed`/`starting`/`failed` apply **only** to `vpnmand`, not to the
child Xray process. Unexpected termination of Xray while `vpnmand` is alive does
not trigger procd respawn and does not put `vpnmand` into `crashed`: see §8.2 and D-16.

```mermaid
stateDiagram-v2
    [*] --> stopped
    stopped --> starting: procd start / boot (rc.d)
    starting --> running: Core.Start ok
    starting --> degraded: Core.Start error (diagnostic mode)
    running --> degraded: module error / ENGINE_DOWN
    degraded --> running: successful recovery
    running --> stopping: SIGTERM (procd stop)
    degraded --> stopping: SIGTERM
    stopping --> stopped: Core.Stop ok (≤10 s)
    running --> crashed: abnormal termination of vpnmand
    degraded --> crashed: abnormal termination of vpnmand
    crashed --> starting: procd respawn (≤5 fast)
    crashed --> failed: retry exhausted (6th failure)
    failed --> starting: only explicit action
```

| Event | Behaviour |
|---|---|
| Boot | `rc.d` starts `vpnmand`; configuration is read once; invalid configuration **does not** terminate the process (`config=Invalid`, `DEGRADED`) |
| Manual start | `/etc/init.d/vpnmanager start`; repeated start while an instance runs is a procd no-op |
| Start with Xray lock held | `vpnmand` remains running in diagnostic `DEGRADED` with reason in Report; a second instance does not start, the foreign process is not terminated; no infinite respawn cycle (§8.2.1) |
| `stop` | `SIGTERM` → Core performs graceful shutdown (up to 10 s) and waits for ubus stop (up to 5 s); init sets `term_timeout 20` (5 s margin). Actual behaviour under procd remains `[Т]` until E-05. |
| `reload` | restart only if the watched file changed; otherwise no-op |
| `restart` | stop + start, unconditionally |
| Configuration error | process stays alive, `ConfigInvalid`, API available, network unchanged |
| `vpnmand` process crash | procd respawn by `3600 5 5`; after exhaustion — `failed`, state `DEGRADED/ENGINE_DOWN`, policy preserved, DIRECT not enabled |
| Termination during a long operation | transaction marked `interrupted`; on start recovery runs (unfinished transaction discarded, last-good restored) |
| Xray stop | `SIGTERM` to child process, wait, `SIGKILL` if necessary; `flock` released by kernel |

### 7.5. What is checked where

| Check | Host/mock | Device only |
|---|---|---|
| Argument parsing, `SIGHUP` ignored, `SIGTERM` stop | yes (unit tests `runWith`) | — |
| `respawn 3600 5 5`, retry exhaustion, counter reset | — | yes (`RT-21`) |
| Semantics of `reload` and `procd_set_param file` | partly: container with procd | yes (firmware procd version) |
| `stdout/stderr` → syslog | — | yes |
| Creation of `/var/run/vpn-manager` with 0700 before first start | — | yes |
| Recovery after a crash in each phase P0–P8 | mock transactions | yes (`RT-22`) |

---

## 8. Singleton and process ownership

### 8.1. `vpnmand`

A single instance is started by procd. A second locking mechanism **is not added**: competing lock files create false confidence and hinder diagnostics. Protection against double start is procd (one instance) and the fact that repeated object registration in ubusd would return `UBUS_STATUS_INVALID_ARGUMENT`/object replacement `[Т]`. Additionally: on startup the daemon checks that its objects are not already registered (otherwise — startup refusal with a clear error); this is a cheap check, not a lock mechanism `[П]`.

### 8.2. `xray`

Approved model (owner decisions No. 3/No. 4, REQ-172): a single launcher, kernel `flock` on `/var/run/vpn-manager/xray.lock`, `LOCK_EX | LOCK_NB`, descriptor without `FD_CLOEXEC`, PID file for diagnostics only.

| Step | Behaviour |
|---|---|
| 1. Acquiring the lock | launcher opens the lock file (`O_CLOEXEC` on open, then `fcntl(F_SETFD, 0)` to clear `FD_CLOEXEC`) and calls `flock(LOCK_EX|LOCK_NB)` |
| 2. Second parallel launcher | `EWOULDBLOCK` → launch not performed, no second Xray process is created, the running process is unaffected; a structured error “engine already running” is returned |
| 3. Passing the descriptor | fd inherited through `execve`; Go: `cmd.ExtraFiles`/`SysProcAttr` and explicit passing of the needed fd; in the child process the fd stays open |
| 4. Normal termination | vpnmand closes its fd after Xray exits; the lock is released when the last descriptor is closed |
| 5. Abnormal Xray termination | kernel releases the lock (no holders) → next launch possible |
| 6. vpnmand restart | new launcher tries to take the lock: free — normal launch; held — Xray of the previous generation is still alive (see item 7) |
| 7. Preventing a second Xray | single launch point + lock; procd manages **only** `vpnmand`; direct calls to `/usr/bin/xray` from other places are forbidden by package policy (no Xray init script, no cron line) |
| 8. Process not matching launcher | after acquiring the lock the launcher verifies `/proc/<pid>/cmdline` and `config_sha256` recorded in runtime metadata; on mismatch it **does not** kill the process, records a diagnostic discrepancy and refuses to start (`DEGRADED/ENGINE_DOWN`, reason visible) |
| 9. Unexpected exit with live `vpnmand` (D-16) | `vpnmand` keeps running, procd is not restarted, Xray is not started automatically; state `DEGRADED/ENGINE_DOWN`; new start only on explicit administrative action; singleton/lock observed; the lock is released by kernel rules, but this does not grant automatic right to start a new Xray |

Decision on “orphaned” Xray is approved — **Refuse** (§8.2.1).

### 8.2.1. Orphaned Xray — Refuse `[У]` (Q-8, 29.11.2026)

If a new `vpnmand` discovers the Xray lock held:

| No. | Behaviour |
|---|---|
| 1 | second instance does not start (`EWOULDBLOCK`) |
| 2 | the existing process is **not** taken under management automatically (no adopt) |
| 3 | unknown process is **not** terminated automatically |
| 4 | PID file is not proof of process ownership |
| 5 | state is diagnostic `DEGRADED`, reason visible in `vpnmanager.diagnostics.report` |
| 6 | recovery is only an explicit administrative action: stop the process manually, then `restart` the service |

Why Refuse: the launcher cannot prove that the program holding the lock is exactly the managed Xray with the expected config. `adopt` would hand control to a foreign process, and automatic killing by external signs (`cmdline`, PID file) is dangerous and may affect a process the administrator started deliberately.

**The daemon must remain available.** A held lock is not a reason for `vpnmand` to exit: with `respawn 3600 5 5` an exit would produce a series of fast crashes and retry exhaustion — the daemon would become unavailable exactly when diagnostics are needed. Therefore the discrepancy is recorded, not an emergency exit; there is no infinite crash loop under procd.

**To investigate before implementation R4 `[Т]`:**

1. flock descriptor inheritance: clearing `FD_CLOEXEC` before `execve`, keeping the descriptor open in the child process, no accidental close in Go runtime and `os/exec`;
2. behaviour on `vpnmand` crash: the lock stays with Xray (it holds the fd), a new `vpnmand` sees it held and goes to `DEGRADED`; verify on target firmware;
3. possibility of parent-death signal (`PR_SET_PDEATHSIG` / `Pdeathsig` in `SysProcAttr`): applicability is limited (the signal is bound to termination of the parent thread, not the process), so it does not replace `flock` and is not considered a guarantee — only an additional measure after verification;
4. safe manual identification and stop procedure: verify `/proc/<pid>/exe`, `/proc/<pid>/cmdline`, the lock holder via `/proc/locks` and `/proc/<pid>/fd`, then `SIGTERM` and verification that the lock is released. The procedure is performed by the administrator; no automatic stop.

`flock` is not replaced by a PID file in any scenario.

### 8.3. Reconciliation with No. 20 §8.1 `[У]` (Q-2)

Conflict C-2 is closed by owner decision: **procd manages only `vpnmand`; Xray is a child process of `vpnmand`, started by the single launcher**. No independent procd service for Xray is created, and no own UCI switch `xray.enabled` is introduced.

The No. 20 §8.1 wording “Xray is started by procd as a single instance” is corrected within No. 57: the single instance is `vpnmand` under procd, and Xray singleton is provided by the launcher with `flock`. Formulations in No. 20 §8 item 3 and §8.2 about starting “through procd” are brought to the same model; historical reports No. 48–No. 53 are not rewritten.

Four entities that must not be mixed are separated: daemon state (procd/process), user VPN intent (`settings.json`), Xray process state (launcher/S2) and confirmed VPN state (S1–S6).

### 8.4. Technical scenarios (not executed)

`RT-18`–`RT-20`, scenarios 137, 142–152 of No. 23 and scenarios from report No. 43 are retained as `[Т]`: parallel start does not produce a second process; the lock is released after termination and reacquired; PID file is not used as a lock; fd preservation through `execve`; lock held by the Go process; directory permissions; absence of launch bypass paths.

---

## 9. Configuration and Storage map

### 9.1. Normative model `[У]` (Q-10, 29.11.2026)

Four levels, each with its own lifetime:

| Level | Path | Contents | Survives reboot |
|---|---|---|---|
| Built-in defaults (belong to package) | `/usr/share/vpnmanager/defaults/` | `settings.json` | yes (Flash, recreated on package upgrade) |
| Persistent user data | `/etc/vpnmanager/` | `settings.json`, `settings.candidate.json`, `settings.confirmed.json`, `subscriptions.json`, `servers.json`, `profiles.json`, `assignments.json`, `devices.json`, `audit.jsonl`, `last-good/`, `backup/` | yes (Flash) |
| Logs | `/var/log/vpnmanager/` | `vpnmanager.log`, `xray/access.log`, `xray/error.log` | no: on a standard OpenWrt configuration `/var` points to `/tmp` (RAM) |
| Temporary runtime data | `/tmp/vpnmanager/` | `runtime.json`, `tx/`, temporary files for config build, other short-lived artifacts; there is no single copy of the Xray config here | no |
| Locks and process files | `/var/run/vpn-manager/` | `xray.lock` | no |

Rules:

1. Storage is the sole writer of persistent data; writes are atomic (tmp → `fsync` → `rename` → `fsync` directory) `[Т]` for overlay.
2. Permissions: directories `0700`; Xray configuration and files with secrets `0600`; the rest per No. 13 §2.
3. `/var/lib/vpnmanager` is not used: U9 has no data that belongs in `/var/lib`. Additional persistent state directories are not created without proven need.
4. `persistent-var` is not enabled for logs: logs stay in RAM and are lost on reboot.
5. **Recovery after power loss.** The only proof of an applied persistent change cannot be stored only in RAM: `tx/` lives in `/tmp`, so after reboot an unfinished transaction is considered `interrupted`, and the source of truth about the last working configuration remains last-good on Flash. On startup the daemon reads `settings.json`/last-good, discards the unfinished transaction, does not “guess” about its completion and does not declare rollback successful without a confirmed start. No separate state database or second transaction journal is created.
6. `schema.json` is a service file for schema version per No. 13 §2; it is not named in the Q-10 list but remains in `/etc/vpnmanager/`.

### 9.2. Discrepancies (fact)

| No. | What | Where now | Normative | Status after No. 57 |
|---|---|---|---|---|
| C-4 | `config.json` | `cmd/vpnmand/main.go`, `files/init.d/vpnmanager` | `/etc/vpnmanager/settings.json` | **closed in R3 (No. 75)**: CLI and init use `settings.json`; legacy `config.json` migrated once with a backup copy |
| C-5 | `/var/lib/vpnmanager` | code and init | `/tmp/vpnmanager` (Q-10) | **closed in R3 (No. 75)**: `-runtime-dir /tmp/vpnmanager`; `/var/lib/vpnmanager` not used |
| C-1 | `/etc/xray/config.json` | No. 11 §5 (outdated path wording) | `/etc/vpnmanager/xray/config.json` (Q-3, decided 29.11.2026) | **resolved**; recovery measurement §9.4.1 remains |
| C-3 | `/var/log/Xray/access.log`, `/var/log/Xray/error.log` | analysis/52 §9.6 | `/var/log/vpnmanager/xray/{access,error}.log` (Q-4) | decision `[У]`; analysis/52 §9.6 and No. 13 updated by tasks No. 58–No. 59 |
| C-6 | `option enabled '0'` | `files/vpnmanager.config` | not defined in any document; duplicates rc.d and `intent` | **closed in R3 (No. 75)**: file removed from repository, init does not read UCI, trigger removed |

### 9.3. Path table and decisions

| Data | In code | In init | Normative path | Purpose | Flash/RAM | Owner | Required change | After reboot |
|---|---|---|---|---|---|---|---|---|
| Settings + `intent` | `-config /etc/vpnmanager/config.json` | `CONFIG=` | `/etc/vpnmanager/settings.json` | confirmed/working canonical settings: intent, strategy, override, `direct_on_failure`, auto-update, UDP allowlist, logs | Flash | Storage | rename flag/path; migration `config.json` → `settings.json` (once, on first start) | preserved |
| Candidate configuration (Task 219; shared owner Task 220; cross-process lock Task 221) | — | — | `/etc/vpnmanager/settings.candidate.json` | persistent editable candidate settings, schema v1, bounded 1 MiB, separate editable-settings revision excluding runtime-only `Intent`; never implies confirmed/applied; edited by all user-editable settings writers through one shared `config.CandidateStore` whose complete read-modify-write holds the per-root blocking OS `flock(2)`; stale candidate `Intent` is never authoritative | Flash | engine/config via Storage | bootstrap creates from existing settings under the shared candidate lock without overwriting; atomic writes only; runtime reads confirmed `settings.json`; candidate writes/discard preserve confirmed runtime intent | preserved |
| Candidate serialization lock (Task 221) | — | — | `/etc/vpnmanager/settings.candidate.lock` | dedicated stable-inode OS lock file shared by the daemon, the one-shot `-autoupdate` process and bootstrap; opened `O_NOFOLLOW|O_CLOEXEC`, regular file, mode `0600` inside `0700` root; never replaced or deleted; kernel releases on process exit/kill; no stale-lock cleanup | Flash | engine/config candidate lock helper (not a Storage data document) | created on first candidate operation; no configuration data; lock path follows the persistent root including `-config` override | preserved |
| Confirmed baseline marker (Task 219) | — | — | `/etc/vpnmanager/settings.confirmed.json` | `{schema_version:1, state:"confirmed", revision:N}`; `revision` is the editable-settings revision excluding runtime-only `Intent`; absent means `confirmed_state=unknown`; created only by future Commit path | Flash | engine/config via Storage | never created by bootstrap/migration/candidate writes in Task 219; runtime `Enable`/`Disable` intent writes do not invalidate a valid marker (Task 221) | preserved |
| Subscriptions/servers/profiles/assignments/devices | — | — | `/etc/vpnmanager/{subscriptions,servers,profiles,assignments,devices}.json` | user data | Flash | Storage | created on first daemon start, not in package | preserved |
| Schema | — | — | `/etc/vpnmanager/schema.json` | `schema_version`, migrations | Flash | Storage | — | preserved |
| Audit | — | — | `/etc/vpnmanager/audit.jsonl` | settings changes | Flash | Storage | — | preserved |
| last-good | — | — | `/etc/vpnmanager/last-good/` | last working configuration | Flash | Storage | — | preserved |
| Backup | — | — | `/etc/vpnmanager/backup/` | archives `0600` | Flash | Storage | — | preserved |
| Runtime snapshot | `-state-dir /var/lib/vpnmanager` | `STATE_DIR=` | `/tmp/vpnmanager/runtime.json` | computed indicators (not truth) | RAM | Core | replace flag with `-runtime-dir /tmp/vpnmanager`; do not use `/var/lib/vpnmanager` | lost (by design) |
| Transaction journal | — | — | `/tmp/vpnmanager/tx/<tx_id>.json` | phases P0–P8 | RAM | Transaction | — | lost; recovery on start |
| Xray configuration | — | — | `/etc/vpnmanager/xray/config.json` (Q-3, decided) | permanent generated configuration, `0600`, `root:root` | Flash | Xray Manager | ADR-01: temporary file → validation by the same Xray version → atomic replacement; no write when content unchanged | preserved |
| Daemon log | — | — | `/var/log/vpnmanager/vpnmanager.log` (Q-4) | application log | RAM (`/var`→`/tmp`) | application | §9.6 | lost |
| Xray logs | — | — | `/var/log/vpnmanager/xray/{access,error}.log` (Q-4) | two Xray logs | RAM (`/var`→`/tmp`) | Xray (writes), application reads | ADR-02, §9.6 | lost |
| Xray lock | — | — | `/var/run/vpn-manager/xray.lock` | `flock` | RAM | Launcher | directory `0700` created before start | released by kernel |
| Subscription auto-update schedule | — | — | `/etc/crontabs/root`, one line ending in `# vpnmanager-autoupdate` | standard `crond` entry running `/usr/bin/vpnmand -autoupdate` with the daemon's exact `-config` path and the resolved `-lock-dir`/`-log-dir` overrides as shell-quoted arguments (Task 222), anchored to the enable minute plus one interval (No. 12 §3.4); `set_autoupdate` edits only the candidate and does not touch this entry until confirmed/startup | Flash (system crontab) | Subscription Manager | add, update or remove only the marked line; keep every other line; no project scheduler; a restart or reboot reuses the stored anchor | preserved (system file) |
| UCI `/etc/config/vpnmanager` | not read | not read | not created or shipped (O-3) | no second settings source | — | — | **done in R3 (No. 75)**: `files/vpnmanager.config` removed, init does not use UCI | — |

**Deployment path overrides (Task 110, implemented).** `cmd/vpnmand` accepts
three path overrides for an isolated deployment: `-crontab-path` (the crontab
file the Subscription Manager rewrites), `-lock-dir` (the Manager lock and PID
files) and `-log-dir` (the daemon and Xray logs). Their defaults are unchanged
and are the paths in the table above: `/etc/crontabs/root`,
`/var/run/vpn-manager` and `/var/log/vpnmanager`. The packaged init script
passes none of them, so the installed service behaves as before.

An empty or relative value, a crontab path whose directory is missing, and a
crontab path that is itself a directory stop the daemon with exit code 2 before
any component starts; a refused value is never replaced by a package path. The
lock and log directories are still created by the runtime bootstrap, and an
unavailable one keeps the daemon not ready (H-09) instead of redirecting it.
Example for the temporary target test of Task 109:

```text
/tmp/task109/bin/vpnmand \
  -config /tmp/task109/etc/settings.json \
  -runtime-dir /tmp/task109/run \
  -lock-dir /tmp/task109/lock \
  -log-dir /tmp/task109/log \
  -crontab-path /tmp/task109/etc/crontabs/root \
  -xray-binary /tmp/task109/bin/xray
```

The persistent root still follows the directory of `-config`. No other path
becomes configurable in this task.

### 9.4. ADR on paths: `[У]` (Q-4, Q-10) and `[П]` preliminary (Q-3)

**ADR-01. Where the generated Xray config lives — `[У]` (owner decision 29.11.2026).**
- The permanent path is approved: `/etc/vpnmanager/xray/config.json`. This is a permanent generated configuration, not a temporary runtime file.
- Owner `root:root`, mode `0600`; directory `/etc/vpnmanager/xray/` — `0700`.
- Xray is started with the explicit argument `-config /etc/vpnmanager/xray/config.json`; the path is not computed implicitly.
- The configuration is generated from VPN Manager’s persistent data; the sole writer is Xray Manager.
- Write order: temporary file in the same directory → validation by the same Xray version that will be launched → atomic replacement. On failed generation or validation the previous working configuration remains untouched; when content is unchanged no rewrite is performed.
- Previous variants — `/tmp/vpnmanager/xray/config.json` (No. 13, rev. 2) and `/etc/xray/config.json` (No. 11 §5) — are **not used** as the primary path. `/tmp/vpnmanager/` remains for runtime data and temporary files, but not for the single copy of the configuration needed to start VPN.
- The path choice is no longer an open question Q-3. What remains mandatory is the measurement §9.4.1: VPN recovery time after reboot, including generation, validation and Xray startup.

**ADR-02. Xray log path.**

- Approved (Q-4, 29.11.2026): `/var/log/vpnmanager/` with `vpnmanager.log` and subdirectory `xray/{access,error}.log`.
- On a standard OpenWrt configuration `/var` is a link to `/tmp`, so logs physically reside in RAM; `persistent-var` is not enabled for logs.
- Previous variants (`/tmp/vpnmanager/logs/` per No. 13 and `/var/log/Xray/*` per analysis/52 §9.6) are replaced. analysis/52 §9.6 was updated by task No. 58, No. 13 §2 by task No. 59; the old wording is not used as current.

**ADR-03. `/var/lib/vpnmanager` is not used `[У]` (Q-10).** In U9 there is no data that belongs in `/var/lib` (persistent — `/etc/vpnmanager`, logs — `/var/log/vpnmanager`, temporary — `/tmp/vpnmanager`, locks — `/var/run/vpn-manager`). Flag `-state-dir` is evaluated for replacement with `-runtime-dir`; the CLI change is made only during subsequent implementation, the directory is not created.

### 9.4.1. Recovery measurement after reboot (not performed) `[Т]`

The Xray config path is approved (ADR-01) and is not the subject of measurement. The measurement remains mandatory for verifying VPN recovery time after reboot with a permanent config `/etc/vpnmanager/xray/config.json`: reading persistent data, generating the configuration, validating it and starting Xray.

Measured points (timestamps from boot start):

1. OpenWrt boot;
2. `vpnmand` start;
3. reading persistent data;
4. Xray config generation;
5. Xray start;
6. connection completion;
7. confirmed transition to `ACTIVE`.

Measurement rules: same server set and strategy, several repeats, median and spread recorded; separately — config write time on Flash and behaviour when content is unchanged. The result is documented in a report and then fixed in this section. Unsatisfactory recovery time is grounds for a separate owner decision, not for silently moving the configuration back to RAM.

### 9.5. No project UCI file: `/etc/config/vpnmanager` `[У]` (Q-1, O-3)

Approved: `option enabled` is removed as an independent switch; autostart is managed by standard `rc.common`, VPN intent only by `settings.json`. There is no second source of truth for `intent`, strategy, servers or profiles.

**Owner decision 29.11.2026 (O-3):** `/etc/config/vpnmanager` is **not created and not shipped** in v1. Application settings are stored in JSON in `/etc/vpnmanager/` — this is the only source of VPN Manager configuration. UCI is not used as a second source of the same settings; LuCI manages them through the agreed ubus API; `procd` manages the daemon lifecycle; autostart through standard `enable`/`disable` is not mixed with VPN intent. Absence of a UCI file does not mean absence of a standard procd service.

Review of other UCI settings: no user parameters remain that the daemon would read. `procd_add_reload_trigger "vpnmanager"` does not affect startup, so it is not a reason to keep the file. Removal of the file from the package and init script is work R3; in documentation task No. 59 package files were not changed, in No. 75 `files/vpnmanager.config` was removed and UCI is not used in init. Verify on implementation: standard autostart enable on install works without conffile.

If autostart must be changed from the UI, it is done through `rc.common` (`/etc/init.d/vpnmanager enable|disable`), not through `option enabled`.

### 9.6. Logs `[У]`: path (Q-4) and limits (O-2)

Structure:

```text
/var/log/vpnmanager/
    vpnmanager.log
    xray/
        access.log
        error.log
```

Approved: path `/var/log/vpnmanager/`; on a standard OpenWrt configuration `/var` is a link to `/tmp`, so logs physically reside in RAM and are lost on reboot; `persistent-var` is not enabled for logs; no secrets in logs (URL with token, UUID, REALITY keys are masked).

Approved limits (O-2, 29.11.2026) — the same fixed threshold for all three files:

| File | Rotation threshold | Archives | Maximum on disk |
|---|---|---|---|
| `vpnmanager.log` | 1 MB | 1 compressed | ~2 MB |
| `xray/access.log` | 1 MB | 1 compressed | ~2 MB |
| `xray/error.log` | 1 MB | 1 compressed | ~2 MB |
| **Total** | — | — | **≤ 6 MB** |

O-2 rules:

- The threshold is the same for all three files; the user does not change it; `get_rotation` remains a read-only method returning the fixed threshold and, when recorded in `/var/lib/logrotate.status`, the time of last run; `set_rotation` is removed from the API contract and LuCI. Since the corrective commit `19da809` (17.12.2026), the logrotate wall clock is converted using the router's effective `/etc/TZ` POSIX timezone to the actual RFC 3339 instant with offset; invalid/missing status entries remain skipped and missing/invalid `/etc/TZ` preserves the previous `time.Local` fallback. No timezone manager, dependency, timer or hardcoded offset is added.
- The threshold is a condition for starting rotation, not a strict maximum file size: with `daily` + `minsize` the file may grow beyond 1 MB until the next daily check.
- Peak RAM consumption during rotation is not measured; actual memory usage remains a separate W-15 check.

**Task 146 logging implementation.** `vpnmand` attaches `/var/log/vpnmanager/vpnmanager.log` at startup while keeping stderr for OpenWrt system logging; both receive the same formatted line. The log directory is created safely at mode `0755` and the file at mode `0600`; symlinked directories/files and non-regular files are refused. An open or write failure is reported once through stderr and the daemon continues with system logging; later successful writes report recovery. Shutdown closes the file. The attached writer remains valid across `logrotate copytruncate`, so rotation does not restart `vpnmand` or Xray. The read-only `vpnmanager.logs` API (`list`, `tail`, `get_rotation`) serves only `vpnmanager.log`, `xray/access.log` and `xray/error.log`; the caller supplies a fixed source name, never a path. `tail` accepts only `lines` 20/50/100 (default 20), returns at most 100 lines and reads at most 256 KiB from the end without loading the whole file; it refuses symlinks and path escapes and masks credential patterns/UUIDs in returned lines. `list` reports all three fixed sources with `name`, `size`, optional `mtime` and `available`. LuCI adds a dedicated Logs page under Services → VPN Manager with the three sources, 20/50/100 selection, manual refresh, empty/error/stale states and bounded display; there is no polling, arbitrary file browsing, deletion, editing or search. The package ships the fifth view `logs.js` and one menu entry; ACL grants only the three read-only methods in all three groups. See `analysis/12` §3.10, `analysis/13` §8.1, `analysis/23` scenarios 158–161 and `analysis/146`. Target follow-up (16.12.2026, final `daf0d21` Test Build): Logs API and real Chrome page **PASS** on AX3000T; the browser run found and verified the fix for the Major `logEl.attrs.style` DOM defect (now `style.cssText`) and the Minor source-switch stale timestamp (`state.lastSuccess` cleared). Task 146 timestamp follow-up (17.12.2026, code commit `277cdd7`): the shared LuCI helper `datetime.js` formats Logs metadata mtime, rotation `last_run`, refresh/stale timestamps, Overview `observed_at` and Subscriptions `updated_at` as `DD.MM.YYYY HH:mm:ss UTC±H[:MM]` in the router timezone from the single active `luci.getTimezones` zone (explicit UTC fallback); API/stored values and raw Xray log lines stay unchanged. All three read ACL groups grant read-only `luci.getTimezones`. Real Chrome on AX3000T verified the Logs/Overview timestamps and raw lines with `America/New_York` and `Asia/Tokyo` browser timezones; see `analysis/146` §8.

**Rotation timestamp corrective result (17.12.2026, `19da809` Test Build):** on AX3000T `/etc/TZ` is `MSK-3` and `/etc/localtime` is dangling with no `/usr/share/zoneinfo`, so `vpnmand`'s Go `time.Local` was UTC while logrotate wrote router-local wall time. The daemon now reads bounded `/etc/TZ` POSIX rules and converts the status timestamp to the actual instant; a controlled status entry `2026-12-16-20:0:0` produced API `last_run: 2026-12-16T20:00:00+03:00` and real Chrome displayed `16.12.2026 20:00:00 UTC+3` (not `23:00:00 UTC+3`). Tests cover fixed/fractional offsets, two router timezones, DST transitions and invalid input; see `analysis/146` §9.

Mechanics — standard `logrotate`: `daily` + `minsize` (not `size`), `copytruncate` without restarting Xray, `compress`, `rotate 1`, separate file `/etc/logrotate.d/vpnmanager`, launched by standard `crond`. The `logrotate` package is declared as a package dependency and `/etc/logrotate.d/vpnmanager` (0644) is shipped. OpenWrt's `logrotate` package installs `/usr/sbin/logrotate`, `/etc/logrotate.conf` and `/etc/logrotate.d/` but no `crond` entry; Task 144 adds the schedule through the standard OpenWrt `crond` and `/etc/crontabs/root`.

The package owns exactly one marked crontab line: `0 4 * * * /usr/sbin/logrotate /etc/logrotate.d/vpnmanager >/dev/null 2>&1 # vpnmanager-logrotate`. On installation and upgrade, `postinst` preserves every unrelated line, collapses any duplicate owned lines to one and reloads a running cron service; it does not start, enable, stop or disable `cron`. On removal, `postrm` removes only the exact owned line and preserves unrelated entries; an empty crontab file is kept. The Test Build installer and remover apply the same rules. Missing log files are handled by `missingok` in the stanza. No project-owned timer or scheduler is added. The SDK feed issue was a missing feed configuration, not an unavailable package (OpenWrt 25.12 packages feed at commit `093d551675b1119a06ef224d419905e8d6b2af1a` contains `utils/logrotate` 3.22.0). **Target follow-up W-15 result (16.12.2026, final `daf0d21` Test Build):** `logrotate 3.22.0-r1` was installed with `apk add logrotate`; the exact marked command rotated controlled >1 MB `vpnmanager.log`, `xray/access.log` and `xray/error.log` into valid compressed `.1.gz` archives, active files were truncated in place with unchanged inodes and `vpnmand` PID (`19641`), and API tail calls during/after rotation stayed bounded. Xray was stopped, so its PID check is N/A; first invocation with absent `/var/lib/logrotate.status` initializes `daily` state and skips until the next day (the test simulated the next daily run). A temporary unrelated cron line was executed by `crond` and preserved with the single marker; flash/RAM measurement and rotation while Xray runs remain open.

Behaviour when RAM fills:

1. The threshold is observed per file; on a write error the application does not crash and does not block operations.
2. `copytruncate` has a window between copying and truncating — some lines may be lost; the limitation is not hidden.
3. Compression requires temporary space; when space is insufficient rotation is skipped with a warning, the file is not deleted, the old archive is not silently overwritten.
4. Operations that need space (backup, subscription update) return `VM_ERR_NO_SPACE` when space is insufficient; logs are not deleted automatically.
5. No own logging, rotation or archiving subsystem is created.

---

### 9.7. Defaults and settings migrations `[У]` (O-4, 29.11.2026)

Built-in defaults are shipped in APK `vpnmanager`: `/usr/share/vpnmanager/defaults/settings.json`. The working file is `/etc/vpnmanager/settings.json`.

Rules:

1. On first installation, if the working file is absent, it is created from defaults.
2. On a normal upgrade the existing working file is not overwritten.
3. If on upgrade the working file is unexpectedly absent, it may be restored from defaults.
4. A corrupted or invalid JSON is not replaced by defaults automatically: the original file is preserved, the error is reported.
5. Schema changes to settings are performed by separate versioned migrations with backup of the previous file.
6. Defaults contain no user secrets and are not a working configuration.
7. Settings preparation completes before the normal start of `vpnmand`.

APK post-install and procd lifecycle ordering is verified on the target SDK during implementation (R8; not verified in R3 — SDK and procd are absent from the environment); it cannot be assumed that a specific install hook runs before the service starts.

---

## 10. Xray Manager and Observatory

### 10.1. Responsibility boundaries

| Action | Xray Manager | Transaction Manager | Core | Policy Manager |
|---|---|---|---|---|
| `Build` (config generation in `/tmp`) | **owner** | initiates | — | — |
| `Validate` (`xray run -test`) | **owner** | accounts for result | — | — |
| `Preflight` (outbound check without policy) | **owner** | initiates | — | — |
| `Start`/`Stop` of process | **owner** (through launcher) | — | coordinates | — |
| `flock`/PID/child process | **owner** (launcher) | — | — | — |
| `VerifyTraffic` (trial) | **owner** | decides commit/rollback | publishes state | sets/removes interception |
| `Switch` | **owner** | initiates | — | preserves rules |
| nftables, mark, `ip rule` | — | — | — | **owner** |
| Computation of states S1–S6 | — | — | **owner** | — |
| Server selection | Automatic: native Xray Balancer/strategy + Observatory (D-46); manual: approved RoutingService `GetBalancerInfo`/`OverrideBalancerTarget` only within the D-47 boundary (D-34) | triggers controlled config changes only when required | displays raw Observatory observations, confirmed runtime override and honest fallback; no derived thresholds/controller | — |
| Geodata download/replace/reload | Xray-native `geodata` updater (configured by Xray Manager, D-43/D-44/D-49); no VPN Manager downloader; initial bootstrap not approved for bundling (D-48, Task 192) | — | displays observable file/error status; no installation success claim without assets | — |

No module bypasses the resource owner: only Xray Manager writes the Xray config and starts the process; only Policy Manager changes rules; only Storage writes project files.

### 10.2. Signatures (without changing No. 11 contract)

`Build`, `Validate`, `Preflight`, `Start`, `Stop`, `VerifyTraffic`, `Switch` — as in No. 11 §5. Implementation in No. 56 did not start; stage 1 stubs return `not_implemented`.

Task 79 implements the process half of the contract in `internal/xray`: `Start`, `Stop` and `Status` behind the single launcher of §8.2, with the lock, child-exit detection and cleanup described there. `Build`, `Validate`, `Preflight`, `VerifyTraffic` and `Switch` remain not implemented: configuration generation and `xray run -test` validation belong to the configuration phase, and the traffic proof to the transaction phase.

### 10.3. Observatory/gRPC and approved RoutingService

Approved (OQ-14, option B; extended by D-34/D-38): listener only on literal IPv4 `127.0.0.1:<port>`, in `api.services` exactly `ObservatoryService` and `RoutingService`, without Metrics, `/debug/vars`, HTTP API, dokodemo-door or separate routing. Deadline for one call — 2 s, no automatic retries. VPN Manager calls only `RoutingService.GetBalancerInfo` and `OverrideBalancerTarget`; `AddRule`, `RemoveRule` and other methods remain unapproved/unused. Registering `RoutingService` exposes all its methods to any local process able to reach loopback; loopback is a transport restriction, not process authorization or authentication, and this exposure is accepted/documented (D-34).

Properties verified against source (do not confuse with on-device verification):

| Property | Source | Status |
|---|---|---|
| `ObservatoryService.GetOutboundStatus(GetOutboundStatusRequest) → GetOutboundStatusResponse{status: ObservationResult}` | `app/observatory/command/command.proto` (`v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9`) | confirmed against source |
| `ObservationResult.status[]` — `repeated OutboundStatus` | `app/observatory/config.proto` | confirmed |
| Fields of `OutboundStatus`: `alive`, `delay` (ms), `last_error_reason`, `outbound_tag`, `last_seen_time`, `last_try_time`, `health_ping` | same | confirmed |
| `api.services` accepts a service name; unknown name is silently ignored | `infra/conf/api.go` (U9-H3 reconciliation; v26.11.9) | confirmed against source |
| RoutingService methods `GetBalancerInfo`/`OverrideBalancerTarget`; override set/empty-target clear, no dedicated clear RPC; override lost on restart; no validation of target | `app/router/command/command.proto`, `app/router/balancing.go`, `balancing_override.go` (`v26.11.9`, commit `676eaf66...`) | confirmed against source; implementation not authorized |
| Registering RoutingService exposes all methods; API commander does not enforce loopback/auth/TLS (only `api.listen` operator restriction); all-service exposure to local processes | `app/router/command/command.go`, `infra/conf/api.go`, `app/commander/*` (`v26.11.9`) | confirmed against source; accepted security limitation |
| Native Xray geodata updater config `geodata {cron,outbound,assets}`; no checksum/status API; sequential pair reload; both registry reloads attempted before combined error and file-only rollback; temp/backup same-dir; 30 s idle/TLS handshake timeout; no total download deadline/free-space preflight; no startup run/catch-up; missing initial files fatal and no native bootstrap download | `app/geodata/*`, `infra/conf/geodata.go`, `app/observatory/observer.go` (`v26.11.9`) | confirmed against source; target resources NOT TESTED; D-48 resolved (Task 192): no bundling |
| Units of `last_try_time` (seconds in the U9 model) | requires verification on target build | `[Т]` |
| Presence of `ObservatoryService` in the specific `xray-core` build for 25.12 | not verified (package removed by task No. 55) | `[Т]` |

### 10.4. Go gRPC client `[П]`

| Aspect | Decision |
|---|---|
| Generation | `protoc` + `protoc-gen-go`/`protoc-gen-go-grpc` from the `.proto` of the **chosen Xray version**; generated Go code stored in Git; generators not needed on the router; on Xray version change — regeneration |
| Dependencies | `google.golang.org/grpc`, `google.golang.org/protobuf` — **approved (Q-5, 29.11.2026)**; fixed versions in `go.mod`/`go.sum`, transitive dependencies also pinned. Adding them in No. 56/No. 57 is forbidden — this is a separate task with review |
| Alternative | refusing gRPC is impossible: there is no other standard way to obtain `GetOutboundStatus` (StatsService/HandlerService excluded) |
| Compatibility | protobuf contract is stable within a major version; on Xray version change — regeneration and re-check of fields |
| Build | pure Go, `CGO_ENABLED` not required for gRPC; cross-compilation for `aarch64` supported; `go` version in `go.mod` not higher than the toolchain of the target SDK — verified when adding dependencies `[Т]` |
| Licenses | licenses of direct and transitive dependencies are checked at review; reproducibility of build in SDK — `[Т]` |
| Size | gRPC+protobuf noticeably increase the binary (estimate: single-digit MB); this is risk RB-13 (12 MB) — requires measurement, not assumption |
| Connection | one permanent connection per polling cycle; do not use `grpc.WithBlock`; `context.WithTimeout(2s)` on every call; reconnect handled by grpc-go with backoff; after reconnect — full snapshot |
| Codes | `codes.Unimplemented` → `unimplemented`; `codes.DeadlineExceeded` → `deadline_exceeded`; other error with live process → `api_error`; absence of process/`connection refused` → `engine_down` (process state, not API code) |
| Reflection/dynamics | not used: only static stubs, minimal surface |

### 10.5. Honest observability

Four different things are separated:

1. Xray process state (S2: `running`/`stopped`/`crashed`).
2. Observatory observations (`servers[]`: `alive`, `delay_ms`, `last_seen_ts`, `last_try_ts`, `fresh`).
3. Actual service state S1–S6, computed from six indicators.
4. Derived `fallback` (`source="derived"`, `basis="no_alive_outbound"`).

`GetOutboundStatus` **does not report** which outbound is selected for a particular connection and does not confirm application of `fallbackTag`. `GetBalancerInfo` reports the runtime override and strategy principle target, but no liveness/timestamps and not the outbound actually used by a stream; runtime override is reported separately from persistent preference and derived fallback. Automatic selection is native (D-46); `GetBalancerInfo` is not an observation source and manual automatic backup/return is not provided in v1 (D-47 Option B, Task 192). Fallback computed by the application is always marked `derived`; events `service.fallback_entered|left` are too. Mixed freshness: `state=ok` with at least one fresh record; availability verdict only from fresh records. When `observability.state != ok` fields `servers`/`fallback` are not filled or are marked stale; substituting “healthy”/“unavailable” is forbidden. Geodata status exposes only configured schedule/URLs, file presence/size/mtime and sanitized observed errors; native updater has no status API/last-result, so no update success is fabricated.

There are no own health probes, custom failover, own health listener, selection controller, timer or derived thresholds. Automatic selection is exact native Xray Balancer/strategy behavior (D-46). Manual targets change only through the two approved RoutingService methods within D-47; no separate daemon/scheduler exists.

### 10.6. Xray version matrix

| Version | `ObservatoryService` | `GetOutboundStatus` | Response fields | Compatibility with U9 | `xray run -test` | Go client |
|---|---|---|---|---|---|---|
| `v26.11.9`, commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9` (approved D-15; **current target**) | yes | yes | `alive`, `delay`, `last_error_reason`, `outbound_tag`, `last_seen_time`, `last_try_time`, `health_ping` | yes (fields `observatory`, `fallbackTag`, strategies) | `[Т]` on the built binary | generated from `command.proto` |
| `v26.9.9` (historical U9-H/U9-H3 reconciliation; **not a target**) | yes | yes | same | historical only; not current | not checked | generated from `command.proto` |
| `v26.9.30` (historical tag; `command.proto` checked at that time; **not a target**) | yes | yes | same | historical only; not current | not checked | same |
| `26.10.21-r1` (stood on the device before No. 55, **removed**) | not checked | not checked | not checked | **not to be treated as an approved U9 version** | not checked | — |
| Own build from `XTLS/Xray-core` by pinned tag (version — before build) | `[Т]` | `[Т]` | `[Т]` | `[Т]` | `[Т]` | `[Т]` |

Only `v26.11.9` at commit `676eaf66f8f05d4d558ee7a74b4736623d3feeb9` is the approved Xray version for the current architecture. The `v26.9.9` and `v26.9.30` rows are retained solely as history: they neither define the current target nor establish compatibility for it.

**Approved (Q-2/Q-5, 29.11.2026):** Xray is built by the project from official upstream `XTLS/Xray-core` (§11.3.1); the `xray-core` package from the feed is not used as the binary source. The version is pinned by upstream tag, commit SHA and checksum of sources; stubs generated from its `.proto` are stored in Git. Presence of `ObservatoryService` and syntax of `xray run -test -c <path>` are verified on the **built binary** — presence of the service in sources does not prove its presence in the artifact `[Т]`. Ready-made binaries are not downloaded manually.

CLI syntax: official documentation describes `xray run [-c config.json] [-test] [-dump]`; the form `xray -test -config` historically worked as an implicit `run`, but **asserting** it for the target version is not allowed — `xray run -test -c <path>` is used `[Т]` until verified.

### 10.7. DNS Manager runtime interaction (Phase 7, contract level)

DNS Manager is approved for v1 as Phase 7 (owner decision `analysis/14` §1.11). The following contract-level interaction is defined; exact methods and fields remain open questions for Phase 7.

| Runtime participant | Responsibility boundary |
|---|---|
| Policy Manager | Sole owner of nftables, fwmarks, `ip rule` and routing tables. DNS Manager must not directly modify these. If DNS interception requires firewall rules, DNS Manager uses the defined Policy Manager interface. |
| DNS Manager | Owns DNS policy, DNS configuration and DNS runtime only. Does not become a competing network-policy owner. Does not assume write access to `/etc/config/dhcp` or general OpenWrt UCI configuration; integration with dnsmasq requires an approved mechanism. |
| dnsmasq | Remains the system DNS baseline until Phase 7 specifies integration. No second owner for dnsmasq configuration. |
| Xray | Owns Xray DNS only as already approved; DNS Manager does not silently convert Xray DNS into the v1 scheme. |

Runtime interaction rules:

- DNS query interception and routing-path selection are defined by the Phase 6 routing/DNS integration contract before Phase 6 implementation is finalized; the complete contract is CLOSED by owner-approved D-53 Option A (Task 192), and Xray internal routing lookups must not be assumed to inherit per-client DNS policy.
- Local/DIRECT and Always DIRECT traffic uses the applicable DIRECT/local DNS path.
- VPN-routed traffic uses DNS selected according to its routing policy.
- Bootstrap resolves VPN server and DNS upstream hostnames without depending on the tunnel it helps establish.
- DNS failure behavior is defined independently from traffic fallback; `PROXY_FALLBACK_DIRECT` is not silently inherited.
- DNS cache behavior must not allow results obtained under one routing/DNS policy to leak into another.
- No second daemon, timer, scheduler, health manager or dependency is added without a documented platform-capability gap.

### 10.8 Geodata runtime ownership (Phase 6, D-42–D-44)

- RoscomVPN publishes `geoip.dat`/`geosite.dat`; Xray's native `geodata` updater downloads over HTTPS, replaces and reloads them. VPN Manager configures canonical URLs, the initial `@every 24h` schedule (configurable via native `geodata.cron`), `outbound: "direct"` and asset paths under `/usr/share/xray`; it adds no downloader, updater daemon, cron job, conversion pipeline or data manager.
- Initial files must exist before startup at `/usr/share/xray/geoip.dat` and `/usr/share/xray/geosite.dat`; missing initial files are fatal. The updater has no immediate startup run and no missed-schedule catch-up; `SkipIfStillRunning` prevents overlap; update/reload works without Xray restart.
- Native limits are recorded in `analysis/10` §16.11 and report `analysis/192`: no checksum/signature/content validation, sequential non-atomic asset pair, possible mixed in-memory state on partial reload failure, no fsync, hard-kill risk, no status API/metrics/last-result, info-log observability, no retry loop. Last-known-good files are preserved where native swap permits; no stronger guarantee is claimed.
- Status exposes only observable file presence/size/mtime and sanitized observed Xray errors. AX3000T resource behavior remains a target gate (scenario 286) with before/after measurement; file sizes are not RAM estimates.

---


## 11. Build and packaging

### 11.1. Target environment

| Parameter | Value |
|---|---|
| Device | Xiaomi Mi Router AX3000T |
| Firmware | OpenWrt 25.12.6 r33311, Linux 6.12.112 |
| Target/subtarget | `mediatek/filogic` |
| Architecture | `aarch64_cortex-a53` (musl, gcc 14.3.0) |
| Package format | APK (apk-tools 3.0.5) |

### 11.2. SDK

The official SDK exists for the exact version: `openwrt-sdk-25.12.6-mediatek-filogic_gcc-14.3.0_musl.Linux-x86_64.tar.zst` (246 832.4 KB, sha256 `1c04ac47bdfc361d6aab299eb520d570e368013dedcb8d29cf39dc7168ae642e`, date 2026-10-18), and alongside it `openwrt-imagebuilder-25.12.6-...tar.zst` and `openwrt-toolchain-25.12.6-...tar.zst`.

One SDK is enough both for package build and for verifying image installation `[П]`. The toolchain in it is `aarch64-openwrt-linux-musl-gcc`. The active build contract is `CGO_ENABLED=0` (option D, E2): cgo, `CC`/`CXX` and `CGO_*` are not required to build `vpnmand`; ABI `libubus`/`libubox` is not used.
Reproducibility: a static build without cgo is reproducible outside the SDK as far as the Go version and `GOOS/GOARCH` allow; the SDK remains mandatory for the APK package and installation verification. Readiness of `CGO_ENABLED=0` for APK packaging is verified during implementation (there is no package Makefile in the repository yet).

### 11.3. Build scheme

1. `PKG_BUILD_DEPENDS:=golang/host`; `GO_PKG:=github.com/vvidomina/vpn-manager-openwrt`; `GO_PKG_BUILD_PKG:=./cmd/vpnmand`; `GO_PKG_INSTALL_BIN_PATH:=/usr/sbin`.
2. `DEPENDS:=+logrotate` (`luci` is a separate package). `vpnmand` and Xray are built with `CGO_ENABLED=0`; the target binaries are static Go binaries with no `NEEDED` libraries, so `libubus`, `libubox` and `libblobmsg-json` are not runtime dependencies. The OpenWrt 25.12.6 packager adds `libc` to the generated APK dependency list; the final metadata is `depends: libc, logrotate, !xray-core`. External `xray-core` is **not** in dependencies: Xray is part of the `vpnmanager` package (§11.6), and co-installation with external `xray-core` is forbidden by the package conflict. `tools/build-test.sh` requires `XRAY_BIN` to be the pinned arm64 artifact (ELF and SHA-256 checked against the manifest); the packaging Makefile refuses to build or install without an executable pinned `/usr/bin/xray`.
3. Flags for `vpnmand`: `CGO_ENABLED=0` (host and cross), `-trimpath`, `-buildvcs=false`, `-ldflags "-s -w"` (verified, report No. 76; owner decisions O-1, O-2). `-s -w` removes the ELF symbol table and DWARF debug information. This makes DWARF-dependent source-level debugging and external symbolization harder, but preserves Go runtime metadata used for function names and file/line information in built-in stack traces. The build is performed with Go 1.27.4 (`go.mod`: `go 1.27.4`, decision O-6); the standard Go Build ID is preserved (O-4).
4. Version is currently a constant `main.Version`; `-X main.Version=...` for a constant is silently ignored (verified, report No. 76). Injecting the version into the build is a separate task requiring an owner decision.
5. Package verification: `apk info -L`, `apk manifest`, run in an ImageBuilder image or on the device in a test window.
6. Before publishing the package — measure binary size and RSS (RB-13) and verify absence of secrets in artifacts.

### 11.3.1. Own Xray build `[У]` (Q-2)

1. Source — official upstream `XTLS/Xray-core`; no own fork is created. Composition is only the full standard upstream build with the standard registry `main/distro/all` (D-15, 01.12.2026): a reduced registry, exclusion of VMess, Trojan or other modules, and local feature-removal patches are not allowed.
2. The version is pinned by three values: upstream tag, commit SHA, checksum of sources (tarball). All three are fixed in the build document and report.
3. Build — in the SDK of the same branch as the firmware (`CGO_ENABLED=0`, `GOOS=linux`, `GOARCH=arm64`, `-trimpath`, `-buildvcs=false`, `-ldflags "-s -w"`); the Xray version is fixed in the artifact.
4. `ObservatoryService` and syntax `xray run -test -c <path>` are verified on the built binary `[Т]`.
5. Integrity control: SHA-256 of the binary is included in the package manifest and build report.
6. Upstream license is preserved in the package.
7. Downloading ready-made binaries and `xray-core` from the feed as a source is not used.
8. The product binary is named `xray` and installed in `/usr/bin/xray`; names `xray-full`, `Full Xray`, `Xray Full` are not used and a separate delivery variant `xray-full` is not created.

### 11.4. Layout of the future package

| Path | Contents | Mode | Ownership |
|---|---|---|---|
| `/usr/sbin/vpnmand` | binary | 0755 | package |
| `/usr/bin/xray` | binary of own Xray build | 0755 | package `vpnmanager` (§11.6) |
| `/etc/init.d/vpnmanager` | procd script | 0755 | package |
| `/etc/config/vpnmanager` | **not created and not shipped** (O-3, §9.5) | — | — |
| `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json` | three ACL groups | 0644 | package |
| `/usr/share/luci/menu.d/luci-app-vpnmanager.json` and `/www/luci-static/resources/view/vpnmanager/{overview,profiles,subscriptions,logs,server}.js` plus `/www/luci-static/resources/view/vpnmanager/datetime.js` | UI: four visible nodes under `admin/services/vpnmanager` (overview, profiles, subscriptions, logs) plus one hidden `wildcard` node for the server detail page; five view files and the shared `datetime.js` timestamp helper (Task 146 follow-up, 15 Test Build payload files); no ucode controller (removed in Task 114) | 0644 | package `vpnmanager` |
| `/etc/logrotate.d/vpnmanager` | rotation of three logs (`vpnmanager.log`, `xray/access.log`, `xray/error.log`) | 0644 | package (Task 140) |
| `/etc/crontabs/root` | one marked schedule line `# vpnmanager-logrotate` managed by `postinst`/`postrm`; all unrelated entries are preserved | 0600 | system file, one owned line |
| `/usr/share/vpnmanager/defaults/settings.json` | built-in defaults (template without secrets) | 0644 | package |
| `/lib/upgrade/keep.d/vpnmanager` | preservation list for `sysupgrade` (`/etc/vpnmanager/`) | 0644 | package |
| `/etc/vpnmanager/` | user data; `xray/config.json` — permanent Xray configuration | 0700 | **not** in package; created by Storage/Xray Manager |
| `/tmp/vpnmanager/`, `/var/run/vpn-manager/` | runtime | 0700 | created on start |

Update and removal rules `[П]`:

1. Data in `/etc/vpnmanager/` is not in conffiles and is not removed by `apk del` — removal of user data only by a separate explicitly confirmed administrative operation (O-5).
2. For `sysupgrade` the package includes `/lib/upgrade/keep.d/vpnmanager` with contents `/etc/vpnmanager/` (target mechanism, O-5): OpenWrt `sysupgrade` uses `/etc/sysupgrade.conf` and `/lib/upgrade/keep.d/*`, in APK mode conffiles and package-owned files are also taken into account. Presence of the file in `/etc` by itself does not prove preservation; applicability to 25.12.6 is verified during implementation.
3. `/tmp/vpnmanager` and lock files are removed on stop; orphaned nft rules are removed by Policy Manager by table tag.
4. Downgrade of schema version is not supported (No. 13 §9): an old daemon does not read a new file.
5. Package removal removes only package-owned payload, and the LuCI menu, ACL and view files are part of that payload. Removal therefore deletes the Services entry together with the package and leaves `/etc/vpnmanager/` untouched. The complete installed-artifact inventory is Appendix A.1 of No. 71, and `tools/luci/check-artifacts.js` keeps the menu, the views, the ACL and the Test Build allowlist consistent.

**Owner decision on `apk-tools` removal behavior (20.12.2026, Task 167; `analysis/14` §1.6, `analysis/169`):** On the target OpenWrt 25.12.6 `apk-tools 3.0.5`, the C-11 target test remains historically **FAIL** because `apk-tools` ignores the `pre-deinstall` exit status in the purge path. This is classified as an external `apk-tools` platform issue, not a VPN Manager implementation defect, and is accepted as an external platform limitation for the current development stage; the original requirement is not marked PASS. Package removal safety remains limited to the documented enforceable behavior: clean stopped-state removal removes only package-owned payload and the owned cron line, preserves `/etc/vpnmanager/` and `/var/log/vpnmanager`, and the `pre-deinstall` hook detects unsafe state, prints a refusal and exits non-zero without killing processes or deleting lock/PID state. Residual risk is retained: an unsafe `apk del` can remove package files and return 0 while a live process remains until stopped manually. No custom package manager, removal workaround or `apk-tools` change is part of VPN Manager. Until release, use the existing test-install/test-uninstall workflows for package lifecycle verification; reassess the target package-manager behavior before release without assuming that it is fixed. Phase 4 was accepted by the owner with this explicitly accepted external limitation on 20.12.2026 (Task 169; `analysis/14` §1.7, `analysis/173`); the C-11 historical FAIL is not relabelled PASS and acceptance does not claim the defect is fixed.

### 11.5. Size and memory

Target budgets `[У]` (Q-6, 29.11.2026): binary `vpnmand` — 12 MB, RSS `vpnmand` — 25 MB. These are **goals**, not automatically permitted limits: exceeding them requires a separate owner decision. There is no cgo layer (option D); the main contribution to size will be gRPC+protobuf. The honest position is to **measure**, not to promise.

If the goal is not met, the following are provided: size of the stripped binary, APK size, RSS of `vpnmand` in idle, peak RSS during operations, RSS of Xray separately, total peak of `vpnmand + Xray +` system environment, contribution of libraries and specific functions. Necessary functionality is not excluded for formal compliance with size without agreement.

### 11.6. Package delivery method `[У]` (owner decision 29.11.2026, Q-2/O-1)

Decision taken: **option 1 — one APK `vpnmanager`**, containing `vpnmand` and the Xray binary built by the project. There is no separate APK `xray-core` for our Xray, no separate procd service for Xray. The comparison of options is preserved below as history of consideration; option 2 is not applied.

**Mandatory package constraint.** Package `vpnmanager` conflicts with the external OpenWrt package `xray-core`: co-installation is forbidden at the level of the actual package manager. A single `CONFLICTS` declaration in the Makefile or a textual warning is not enough — during implementation the metadata of the built APK, resolver refusal when `xray-core` is already installed, and impossibility of co-installation are verified. Automatic removal of a foreign `xray-core` without separate owner confirmation is not assumed — the conflict produces a clear installation refusal.

**Verified in Task 115 with SDK 25.12.6 (`apk-tools 3.0.5`).** `CONFLICTS` is not translated into apk metadata by this SDK: `include/package-pack.mk` passes no conflict field to `apk mkpkg`, and `apk mkpkg` rejects a `conflicts` info field. The apk-native conflict is a negative dependency, so the package appends `!xray-core` to the generated dependency list (`Package/vpnmanager/DEPENDS += $(comma)!xray-core`). The built APK carries `depends: libc, logrotate, !xray-core`; with `xray-core` installed, `apk add` refuses the transaction and installs no vpnmanager file, before any package script runs. Status: `build passed` and `verified in test environment` with the exact SDK tool; Task 140 and Task 144 build evidence is in `analysis/140` and `analysis/144`; target installation remains not repeated on the router.

**Option 1 — one VPN Manager APK (`vpnmanager`), containing `vpnmand` and Xray.**

| Aspect | Assessment |
|---|---|
| Dependencies | one package; `xray` is not a separate dependency |
| Upgrade | atomic: daemon and Xray versions are always consistent |
| Rollback | one step (install the previous package version) |
| Version atomicity | guaranteed by the package manager |
| Removal | removes both binaries; data `/etc/vpnmanager` is preserved |
| File conflict | none: all files belong to one package |
| Drawbacks | package size and Xray update frequency are tied to the daemon: Xray cannot be updated without a new project release |

**Option 2 — two packages: `vpnmanager` and `xray-core` (binary and necessary files only, without an independent procd service and without UCI-based VPN control).**

| Aspect | Assessment |
|---|---|
| Dependencies | `vpnmanager` depends on its own `xray-core` with a fixed version |
| Upgrade | Xray can be updated separately, but a matrix “daemon version × Xray version” appears |
| Rollback | two packages and two versions; Xray rollback separately from daemon |
| Version atomicity | not guaranteed: an incompatible pair is possible (gRPC contract, Observatory fields) |
| Removal | `apk del vpnmanager` leaves `xray-core` or removes it by dependency — depends on package flags |
| File conflict | path `/usr/bin/xray` belongs to `xray-core`; test installation must not overwrite it |
| Drawbacks | two packages and two versions in reports; risk of desynchronization; harder acceptance |

**Rationale for the decision:** option 1 — the Xray version is pinned by the project, the gRPC contract is verified together with the daemon, rollback is atomic. Option 2 is not applied: a separate Xray update would require a new owner decision and re-acceptance.

Common to both options: `xray.enabled` is not introduced, no independent procd service for Xray is created, the sole owner of the lifecycle is Xray Manager inside `vpnmand`.

---

## 12. Technical checks

None performed. All are `[Т]`.

### 12.1. Host / mock

| ID | Check | Tool |
|---|---|---|
| H-01 | Method table ↔ blobmsg policies: no methods outside No. 12 §6 registry | unit test of table |
| H-02 | Wrong types/sizes → `INVALID_ARGUMENT`, no panic | unit test of adapter on fake layer |
| H-03 | Idempotency of `client_token`, `BUSY` on second operation | unit test of Core (extension of existing) |
| H-04 | Serialization of event envelope, monotonic `seq`, absence of secrets | unit test |
| H-05 | Classification of gRPC errors (`unimplemented`/`deadline_exceeded`/`api_error`/`engine_down`) on fake server | unit test |
| H-06 | Mixed freshness and `derived` marking of fallback | unit test |
| H-07 | Rights matrix: method × group (read/control/admin) | unit test + reconciliation with ACL file |
| H-08 | Storage: atomic write, modes 0700/0600, refusal on overflow | unit test on temporary directory |
| H-09 | Refusal of `intent` logic when runtime directory unavailable | unit test |
| H-10 | Xray config generator: G3/G4/G5 static checks | unit test (stage 3) |

### 12.2. Container/OpenWrt emulation

| ID | Check |
|---|---|
| E-01 | Object registration and calls through `ubus call` with real `ubusd` |
| E-02 | ACL file: `session.access` for three groups |
| E-03 | `ubus listen vpnmanager.event` and buffer overflow → `resync_required` |
| E-04 | `xray run -test` on isolated config |
| E-05 | procd: `reload`, `respawn`, `stop` in container (procd version differs from firmware — result limited) |

### 12.3. Device only AX3000T

W-11 executed on the device (PASSED, No. 69); residual L-2 separately. `RT-01`…`RT-26` (No. 45) — including G1–G7, `fallbackTag`, `flock`/`FD_CLOEXEC`, `respawn 3600 5 5`, recovery, `logrotate`/`crond`, gRPC on target build, `SO_REUSEPORT` and second instance, stale calculations. Each — in a separate window and with permission (No. 23).

### 12.4. Order

1. H-01…H-10 (without device, before first application).
2. E-01…E-05 (container; W-11 executed on device and is not replaced by container).
3. **W-11 on device — PERFORMED** (PASSED, No. 69); residual L-2 separately.
4. Other windows — per roadmap (§13).

---

## 13. Implementation sequence

Each task requires a separate owner permission; the previous one does not authorize the next. “Router” — whether device access is needed.

| ID | Goal | Files/components | Depends on | Allowed | Forbidden | Unit tests | Integration checks | Acceptance criterion | Router | Rollback risk |
|---|---|---|---|---|---|---|---|---|---|---|
| **R1** | Confirm W-11 and ACL | test object/`acl.d`, test LuCI user | plan approval | read-only + test object in window | any network changes | — | W-11 steps 1–12 | **COMPLETED (PASSED)**: steps 4–7, 11 result in refusal; ACL matches No. 12 §6 (13/48, No. 70) | yes (performed) | low: test object and ACL removed |
| **R2** | ubus/rpcd transport + events | `internal/ubus` (pure Go), `internal/api`, `luci/acl.d`, `files/init.d` (minimum) | R1 | registration of registry objects, events | methods outside registry, ports, HTTP | H-01–H-04, H-07 | E-01–E-03 | **transport E2 implemented** (13 objects/48 methods, W-11); events and business logic of methods remain | partly (E) | medium: disabling the object returns “API unavailable”, VPN unaffected |
| **R3** | Storage, paths, procd | `internal/storage`, `internal/config`, `cmd/vpnmand`, `files/*` | R2 (or parallel) | paths §9.3, migration `config.json`→`settings.json`, flags | deletion of user data | H-08, H-09 | E-05 | data in `/etc/vpnmanager`, runtime in `/tmp/vpnmanager`; `/var/lib` not used; `enabled` removed; `respawn 3600 5 5` preserved | yes (directory check) | low: directories, not network |
| **R4** | Singleton and Xray launcher | `internal/xray/launcher` | R3 | `flock`, child process, PID for diagnostics only | second locking mechanism, Xray launch outside launcher | H-05 (partly) | scenarios 137, 142–152 | second start does not start; lock released; fd survives `execve` | yes | medium: orphaned process — per §8.2 |
| **R5** | Xray Manager: Build/Validate/lifecycle | `internal/xray` | R4 | config generation in `/etc/vpnmanager/xray/`, `xray run -test`, start/stop | policy, nft, ports, DNS | H-10 | E-04 | config deterministic, `-test` mandatory, replacement atomic, file `0600` | yes (Xray) | medium: without policy traffic is not intercepted |
| **R6** | gRPC Observatory | `internal/xray/observatory`, go.mod | R5 + dependency approval | grpc-go, static stubs, 2 s deadline | Metrics, `/debug/vars`, reflection, HTTP API | H-05, H-06 | RT-09 | error codes differ; no retries; fallback `derived` | yes | low: observability does not affect traffic |
| **R7** | Policy Manager and transactions P0–P8 | `internal/policy`, `internal/txn` | R5 | project nft table, mark, `ip rule` | `/etc/config/firewall`, IPv6, foreign tables | transaction tests | W-02, W-04 | no rules on closed port; rollback works; G1–G7 | yes | **high**: network rules — only in window, with rollback |
| **R8** | APK package and installation | `Makefile`/`packages/`, manifest | R2–R7 | build in SDK, own Xray build, installation in window | publication without review | — | install/remove/upgrade, conflict with `xray-core` | package installs, data preserved, `apk del` does not remove `/etc/vpnmanager`; resolver rejects co-installation with external `xray-core`; Test Build installs into release paths (§16.1) | yes | medium: package removal returns system to initial state |
| **R8a** | Test Build tools: `tools/test-install.sh`, `tools/test-remove.sh`, common install manifest | `tools/`, `packaging/` | R8 | installation into release paths without APK, `--dry-run` | autostart, `enable`, overwriting package files, changing `/etc/vpnmanager` | manifest and checksum checks | run on device per §17 | dry-run does not change the system; a different version only after remove; remove does not delete modified and user files | yes | low: remove returns initial state |
| **R8b** | Release Candidate APK and its acceptance | packaging, checklist §16.3 | R8a | APK installation in window, reboot | publication without acceptance | — | checklist §16.3 (13 items) | RC passes separate owner acceptance | yes | high: full install/upgrade/remove cycle |
| **R9** | Coordinated U9 test window | — | R1–R8 | windows No. 23 | W-01, IPv6 tests | — | RT-01…RT-26 | window criteria met and documented | yes | high: full set of network changes |

Dependencies: R1 (W-11) performed, R2 — transport implemented, residual work on events and business logic; R7 does not start without R5; R9 — only after R1–R8; any item requiring network — only in a window with rollback.

**Status of R3 after task No. 75.** Implemented: Storage (`internal/storage`), canonical settings and defaults (`internal/config`, `internal/bootstrap`), migration `config.json` → `settings.json`, CLI and runtime paths (`cmd/vpnmand`), procd init script without UCI. H-08 and H-09 — PASS on host and in Linux WSL2 (POSIX permissions, symlink, read-only, ENOSPC, concurrent initialization); migration scenarios 1–12 — PASS. **E-05 — BLOCKED**: no procd/OpenWrt in the environment, so start/stop/restart/reload/respawn/stdout/stderr and behaviour under procd are not verified; `sh -n` does not replace them. `term_timeout 20` added to init script by owner decision; E-05 remains BLOCKED, so actual stop under target procd is not confirmed. Checks on router, SDK/APK, `sysupgrade`, Xray, launcher, gRPC and network policy remain `[Т]`. R3 does not mean readiness for Release Candidate. Report — No. 75.

---

## 14. Risks and blockers

### 14.1. Source contradictions (not silently corrected)

| ID | Contradiction | References | Proposal | Status after No. 57 |
|---|---|---|---|---|
| C-1 | Xray config: `/etc/xray/config.json` vs `/tmp/vpnmanager/xray/config.json` | No. 11 §5 vs No. 13 §2 | ADR-01 → `/etc/vpnmanager/xray/config.json` | **closed** by owner decision 29.11.2026; recovery measurement §9.4.1 remains |
| C-2 | Xray “started by procd” vs launcher with `flock` inside Xray Manager | No. 20 §8.1 vs No. 11 §5, REQ-172 | Xray is a child process of vpnmand; clarify No. 20 wording | **closed** (Q-2): No. 20 §8.1, §8 item 3 and §8.2 brought to model §8.3 |
| C-3 | Logs: `/var/log/Xray/*` vs `/tmp/vpnmanager/logs/*` | analysis/52 §9.6 vs No. 13 §2 | ADR-02 | **resolved** (Q-4): `/var/log/vpnmanager/*`; analysis/52 §9.6 and No. 13 updated by tasks No. 58–No. 59 |
| C-4 | `config.json` vs `settings.json` | code/init vs No. 13 §2 | migration in R3 | **closed in R3 (No. 75)**: `/etc/vpnmanager/settings.json`, one-time migration with backup |
| C-5 | `/var/lib/vpnmanager` vs `/tmp/vpnmanager` | code/init vs No. 13 §2 | ADR-03 | **closed in R3 (No. 75)**: `/var/lib` not used, runtime in `/tmp/vpnmanager` |
| C-6 | Three “enabled”: UCI `option enabled`, rc.d, `intent` | `files/vpnmanager.config`, No. 13 §1 | remove UCI parameter | **resolved** (Q-1); removal from init and package — R3 |
| C-7 | ACL file: `operation` as a method of `vpnmanager`, `write` group without `control` | `luci/acl.d/luci-app-vpnmanager.json` vs No. 12 §6 | reconciliation in No. 70 | **closed as stale claim**: actual file contains separate object `vpnmanager.operation`, 13 objects/48 methods, no discrepancies with No. 12 §6 |
| C-8 | `vpnmanager.event` as object vs ubus event | No. 12 §5 | treat as event (`ubus listen vpnmanager.event`) | **closed** (No. 59): §5.4 and No. 12 §5 aligned to event type |
| C-9 | “UI receives `resync_required`” with no browser subscription | No. 12 §5 vs `rpc.js` | P1: polling | **resolved** (Q-9): polling; No. 12 wording read through polling |
| C-10 | `VM_ERR_UNSUPPORTED` for methods outside registry vs ubus `METHOD_NOT_FOUND` | No. 12 §9 item 6 | unknown object → 4, unknown method → 3, `VM_ERR_UNSUPPORTED` — only application error of an existing method | **closed** (No. 59): §5.1 and No. 12 §1/§9 item 6 aligned |

No. 57 corrected normative documents only where an owner decision required it (No. 20 §8.1, No. 8 item 3, No. 8.2). No. 59 closed C-1, C-4, C-8 and C-10 and aligned No. 11–No. 13, No. 20 and AGENTS.md. No. 70 closed C-7: the ACL file was reconciled two-way with No. 12 §6, no discrepancies. Historical reports No. 48–No. 53 are not rewritten.

### 14.2. Technical risks

| ID | Risk | Impact | Mitigation |
|---|---|---|---|
| T-1 | ~~cgo + `uloop`~~ — **superseded**: pure Go without cgo implemented | not applicable to E2 | risk removed by move to option D; historical description preserved |
| T-2 | ~~ABI `libubus`/`libubox`~~ — **superseded**: no external native dependencies | not applicable | risk removed; build `CGO_ENABLED=0` |
| T-3 | gRPC increases binary beyond 12 MB | RB-13 | measurement, `-s -w`, owner decision on limit |
| T-4 | Behaviour of `uhttpd`/`rpcd` on 25.12.6 differs from read sources | **verified W-11 — PASSED**; residual L-2 (login with ACL file) | fail-closed retained; separate check of L-2 |
| T-5 | Orphaned Xray after vpnmand crash | second process/port occupied | `flock`, cmdline verification, decision `[О]` |
| T-6 | `copytruncate` loses lines | loss of part of logs | documented, W-15 |
| T-7 | `/tmp` full (logs, tx) | refusal of rotation/write | limits, `VM_ERR_NO_SPACE`, W-15 |
| T-8 | ~~Serialization blobmsg ↔ JSON in option B~~ — **superseded**: option B is not in force, E2 uses its own ubus protocol encoding (option D) | not applicable in current implementation | historical risk; current E2 risks are in No. 67 |

### 14.3. Blockers

| Blocker | Status |
|---|---|
| W-11 (caller identity) | **PASSED** 12/12, 50/0/0 (No. 69 §17.4); R1 performed, R2 unlocked; residual L-2 (login with ACL file) open |
| C-2 (who owns Xray process) | **closed** by decision Q-2; no independent procd service for Xray |
| Approval of Go dependencies (gRPC/protobuf) | **closed** by decision Q-5; versions and stubs fixed during implementation |
| Size/RSS budget | goals approved (Q-6); measurement — R5/R8 |
| Q-3 (recovery after reboot) | path approved (`/etc/vpnmanager/xray/config.json`); measurement §9.4.1 not performed |
| Package split (§11.6) | **closed**: one APK `vpnmanager` + conflict with external `xray-core`; conflict verification on SDK — R8 |
| Log limits (§9.6) | **closed** (O-2): 1 MB for all three files; actual RAM usage — W-15 |
| Network windows No. 23 | **open**, block R7/R9 |

---
## 15. Owner decisions Q-1…Q-10 (29.11.2026)

All questions opened in No. 56 are closed or converted to an explicit status. Decision register — No. 14 §10.

| ID | Decision | Status |
|---|---|---|
| Q-1 | UCI `option enabled` removed; autostart — rc.common; intent — `settings.json`; daemon runs with `intent=disabled` | **[У]** |
| Q-2 | procd → `vpnmand` → Xray Manager → launcher → `xray`; own build from upstream; one APK `vpnmanager` with embedded Xray and conflict with external `xray-core` | **[У]** |
| Q-3 | `/etc/vpnmanager/xray/config.json`; path approved; recovery measurement — separate check | **[У]** on path |
| Q-4 | `/var/log/vpnmanager/`; limits approved separately (O-2: 1 MB per file) | **[У]** |
| Q-5 | `grpc` + `protobuf` allowed, versions pinned, stubs in Git | **[У]** |
| Q-6 | Goals 12 MB / 25 MB RSS; exceeding requires separate decision | **[У]** |
| Q-7 | Root CLI without SID — only for confirmed local root; otherwise session required | **[У]** direction; W-11 PASSED; in practice strict mode applies, bypass not implemented and remains a separate future question |
| Q-8 | Orphaned lock — Refuse, `DEGRADED`, explicit recovery | **[У]** |
| Q-9 | Polling `status`/`operation.status`; events — for local subscribers | **[У]** |
| Q-10 | `/etc` — data, `/var/log` — logs, `/tmp` — runtime, `/var/run` — locks | **[У]** |

### 15.1. Decisions O-1…O-5 (closed 29.11.2026)

| ID | Question | Decision | What remains |
|---|---|---|---|
| O-1 | Package split (§11.6) | one APK `vpnmanager` with embedded Xray; no separate `xray-core`; conflict with external `xray-core` mandatory | verification of metadata and resolver on SDK 25.12.6 (R8) |
| O-2 | Log limits (§9.6) | 1 MB for each of the three files; one compressed copy; threshold not configurable; `get_rotation` read-only; `set_rotation` removed | measurement of RAM usage during rotation (W-15) |
| O-3 | Fate of `/etc/config/vpnmanager` (§9.5) | file not created and not shipped | done in R3 (No. 75): file and UCI trigger removed |
| O-4 | Defaults and settings migrations (§9.7) | defaults in `/usr/share/vpnmanager/defaults/settings.json`; working file not overwritten; corrupted JSON not replaced automatically; migrations versioned with backup | defaults and migration implemented in R3 (No. 75) and verified on host/Linux; install hook and procd ordering on SDK — `[Т]` |
| O-5 | Preservation of data on `sysupgrade` (§11.4) | `/lib/upgrade/keep.d/vpnmanager` with `/etc/vpnmanager/`; data not removed on upgrade and `apk del` | `sysupgrade -l`, `sysupgrade -b`, restore on test system |

Q-3 on path is closed: Xray configuration is `/etc/vpnmanager/xray/config.json`. Measurement of recovery time after reboot (§9.4.1) remains mandatory. W-11 PASSED — the protected ubus API is unlocked; L-2 remains a separate check.

---

## 15.2 Phase 6 runtime ownership closure (2026-12-21; D-22…D-33)

- **Policy Manager** owns `inet vpnmanager` (separate from `inet fw4`), fwmark, `ip rule`, policy routing table/local route and TPROXY lifecycle; it does not modify fw4, UCI firewall, global sysctls or Flow Offload. Keepalive/cleanup covers orphaned table, rule, route and mark use on shutdown/reboot; `fw4 reload`/restart and firewall stop/flush are target gates (`TV-03`).
- **Xray Manager / ProcessManager** own Xray config/process/singleton. Observatory remains the only probe source. Automatic selection is exact native Xray Balancer/strategy behavior with single-observation availability (D-46/D-51): no manager controller, threshold, timer or probe. D-34 approves `RoutingService.GetBalancerInfo`/`OverrideBalancerTarget` only (P6-01 closed by D-38); manual override is limited to source-confirmed set/empty-target clear/restart loss behavior, with automatic backup/return not provided in v1 (D-47 Option B, Task 192). The Xray `dns` section is reserved for Phase 7 DNS Manager ownership (D-50); GeoIP/GeoSite initial bootstrap bundling is not approved (D-48, Task 192).
**Task 224 runtime integration corrections (2026-12-29).** The Policy Coordinator owns one process-wide policy serialization boundary: `BeginTransaction` atomically captures the previous applied generation and holds a transaction lease from P0 through Commit/Rollback, excluding device `set_mode`/`delete`, UDP allowlist `SaveConfig`, Enable, Disable, Reapply and Recover mutations; those paths acquire the same coordinator mutation guard before persisting desired state or changing runtime. No separate API-only policy mutex remains. Runtime Intent is published from authoritative confirmed settings and preserved through Apply/Commit/rollback/recovery; disabled-Intent Apply is refused before side effects. `Manager.Start` fails closed on unresolved transaction recovery: the VPN component is not started, `Core.RecoveryFail` keeps the daemon DEGRADED/not ready without overwriting the diagnostic, and ubus/API remain available; admin-only `vpnmanager.config.recover` runs `Recover` → `RetryStart` → `ReconcileRuntime`. Recovery uses restored authoritative settings Intent, Device Manager `Resolve`, confirmed UDP allowlist and actual Policy Manager generation/projection. **Task 224 corrective continuation (M-03/M-06, 2026-12-29):** `ReconcileRuntime` is a Core `StartupFinalizer` invoked inside Core startup after components start and before readiness publication; a finalization failure keeps started components and protective/Capture policy owned, records `recovery_failed`, withdraws readiness and keeps ubus/API diagnostic access; explicit admin `config.recover` → `Recover` → `RetryStart` retries only finalization on the existing component set without duplicate starts and publishes readiness only after success. No separate post-Start reconciliation call exists. Target package/artifact and target-test readiness details, including mandatory per-scenario Always DIRECT preflight, are in `analysis/233-phase6-task224-task223-audit-corrections.md`; no router operation was performed.

- **Transaction Manager** owns staged apply/rollback/last-good; Policy Manager owns applied policy state. Policy apply failure preserves/restores last applied policy; no previous policy → VPN inactive; failed restoration → `DEGRADED/POLICY_EMERGENCY`; `direct_on_failure` never applies to Policy Manager failure. Engine failure follows D-16/D-22/D-26 separately. **Task 223 integration:** production `internal/txn.Manager` is constructed in `cmd/vpnmand/main.go` and wired to the engine adapter, Xray Manager, Policy Manager and Storage; `txn.NewStub()` is no longer registered. Core serializes `vpnmanager.config.apply`; `ReconcileRuntime` runs after Core Start. Commit writes complete `last-good` snapshot then settings/config then v2 marker; startup recovery and S-5 one-attempt rule run in `Start`. P6 `READY_LOCAL` is local readiness only (`analysis/11` §11, `analysis/14` §20, `analysis/232`).
- **DNS Manager (Phase 7)** consumes Policy Manager effective `DIRECT`/`PROXY` class through internal interface and uses Policy Manager for any interception request; it owns no nftables/fwmark/ip-rule/route in Phase 6. No DNS implementation in Phase 6.
- **Runtime gates** `TV-01`–`TV-05` (`br_netfilter`, Flow Offload, fw4 INPUT/lifecycle, TPROXY target validation, exact affected-flow termination) remain NOT TESTED; unsafe/unknown incompatible conditions refuse TPROXY activation. `kmod-nft-tproxy` and `conntrack` 1.4.8-r1 are capability preflight items, not auto-installed in this task.
- **Task 196 implementation status (23.12.2026):** initial IPv4 Policy Manager kernel backend and guarded TPROXY lifecycle implemented in `internal/policy`, with host unit/command and WSL2 isolated network-namespace tests passing; `cmd/vpnmand` still uses `policy.NewStub()` because the approved production Xray transparent-listener/readiness contract is absent. AX3000T read-only preflight observed Flow Offload software+hardware/flowtable, fw4 INPUT drop, no production listener and `br_netfilter` absent; no router mutation or target packet test was performed. `TV-01`–`TV-05` remain NOT TESTED; report `analysis/202`.
- **Task 200 implementation status (24.12.2026; D-54).** Production `vpnmand` now registers the real Policy Manager backend through `policy.Coordinator` (replacing `policy.NewStub()`); component order is devices → subscriptions → profiles → txn → xray → policy so shutdown removes interception before stopping the listener. The API runtime wrapper applies policy after Xray starts and removes policy before Xray stops; on policy-apply failure it stops the newly started Xray and returns the failure. Xray Manager owns the fixed transparent inbound/port (`18081`, wildcard IPv4 bind, `dokodemo-door`, `followRedirect`, TCP+UDP, `sockopt.tproxy`) and returns the structured readiness snapshot (identity/start time, active config generation/hash, separate TCP/UDP socket + `IP_TRANSPARENT` results via `pidfd_open`/`pidfd_getfd`, snapshot identity/time). Unsupported/permission-denied/stale/partial evidence is UNKNOWN and refused; no capabilities/helpers added. D-54 uses one shared `FlowOffload` capability result for Dashboard and Apply: both software and hardware must be confirmed disabled, unknown is never shown disabled, and VPN Manager never changes UCI. Firewall4 INPUT admission uses the package-owned native `chain-prepend/input` file `/usr/share/nftables.d/chain-pre/input/90-vpnmanager-tproxy.nft`; Policy Manager verifies the exact mark-scoped rule and never edits `inet fw4`. AX3000T Flow Offload disable/verify/restore was performed under test-only authorization and restored to `1/1` with the runtime flowtable present; no policy remained active. Target activation of the new build and `TV-01`/`TV-04`/`TV-05` remain NOT TESTED (package install/remove forbidden); report `analysis/206`.

---

## 16. Three-level delivery model `[У]`

Approved (29.11.2026): the path to a working U9 goes through three levels, each with its own purpose and limitations. The levels are not interchangeable, and moving to the next does not mean the previous is “almost verified”.

### 16.1. Level 1 — Test Build

Test Build — a test build without APK registration.

**Key decision:** files of the test build are placed at the **same absolute paths** where they will be installed from the operational Release APK.

| Path | Contents |
|---|---|
| `/usr/sbin/vpnmand` | daemon binary |
| `/etc/init.d/vpnmanager` | real package init script |
| `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json` | ACL groups |
| `/usr/share/luci/menu.d/`, `/www/luci-static/resources/...` | LuCI |
| `/usr/bin/xray` (path `[О]` until decision §11.6) | binary of own Xray build |
| `/etc/logrotate.d/vpnmanager` | rotation (Task 140; scheduling/measurement W-15) |
| `/var/log/vpnmanager/`, `/tmp/vpnmanager/` | logs and runtime (created on start) |

Test Build rules:

1. Not installed via `apk add`; the installed APK database is not changed.
2. Copied by an install script (§17.1), not by the package manager.
3. Uses future release paths; file permissions, owners and locations match the Release APK.
4. Autostart disabled by default (D-60): the installer creates no `/etc/rc.d` link and does not run `enable`; install/update/reboot never starts `vpnmand` or activates interception. A pre-existing matching link is refused as unowned.
5. No independent procd service created; the service starts only by an explicit test action after install/update/reboot.
6. No UCI settings created or changed.
7. The build staging directory may be in `/tmp/vpnmanager-test/`, but **after installation** files must be at release paths. The check “files at release paths” is the Test Build acceptance criterion.

Meaning: the same layout, the same init script, the same permissions and the same ACL that will enter the APK are tested; the difference “it was different in the test” is excluded by construction.

### 16.2. Level 2 — procd Integration Test

The same file set and the same final paths. Additionally allowed:

- temporary registration through real procd;
- running the standard init script;
- `start`, `stop`, `restart`;
- checking `respawn 3600 5 5` and retry exhaustion;
- `SIGTERM`/`SIGINT`/`SIGHUP`;
- `stdout`/`stderr` → syslog;
- behaviour on daemon crash.

Limitations:

1. The service is started manually; `enable` is not run, `/etc/rc.d` links are not created.
2. After the test the service is stopped, procd registration is removed.
3. Temporary files, runtime directories and locks are cleaned.
4. Absence of test process instances and procd instances is confirmed.
5. The check “lock held on startup” is performed separately and leaves no running processes (§8.2.1).

### 16.3. Level 3 — Release Candidate APK

A full installable package: `vpnmand`, own Xray build in the agreed package delivery (§11.6), real init script, procd, rpcd/ubus and ACL, LuCI, UCI defaults only when proven necessary, procedures for installation, upgrade, removal and autostart.

**Task 226 D-59 clarification:** RC APK is an official-release activity that requires separate owner authorization; it is not the ordinary next step after a Test Build and a Test Build is never assembled, named or installed as an APK. Official APK package lifecycle (`postinst` autostart when explicitly installing the official package) is unchanged. The sequence below applies only when an official RC APK is separately authorized.

Before RC installation the following sequence is mandatory:

| No. | Step | Criterion |
|---|---|---|
| 1 | Backup created and verified | copy readable, contents match |
| 2 | Fresh device inventory | list of packages, processes, `/etc/config`, `/etc/rc.d`, runtime |
| 3 | All Test Build traces removed | `test-remove.sh` completed, no manifest |
| 4 | Conflicting components cleaned | no foreign `xray`/VPN packages and processes |
| 5 | Processes and procd instances checked | no test instances |
| 6 | Locks and runtime directories checked | `xray.lock` not held |
| 7 | Ownership of target files checked via APK | no target path belongs to another package |
| 8 | APK installed | `apk add` successful, dependencies resolved |
| 9 | Rights and registration checked | rights match §11.4, ubus object registered |
| 10 | Autostart checked | `/etc/rc.d` link created, state recorded |
| 11 | Controlled reboot | daemon starts, VPN does not turn on by itself |
| 12 | Check with `intent=disabled` | daemon runs, VPN off, status available |
| 13 | RC upgrade and removal checked | data `/etc/vpnmanager` preserved, package removed |

RC passes separate owner acceptance; only after acceptance of RC can it become the basis for an operational release. If cleanup is not fully complete, RC is not installed. Daemon autostart does not turn on VPN at `intent=disabled`.

---

## 17. Test Build: scripts, manifest, cleanup `[У]` / `[П]`

Requirements are fixed; implementation is a separate task. In No. 57 no scripts were created.

**Clarification No. 71.** Detailed and verifiable contracts for lifecycle, manifest, `test-install.sh`, `test-remove.sh`, APK and `sysupgrade` are in [No. 71](71-lifecycle-scripts-spec.md). For mode `test-remove.sh --all` No. 71 explicitly allows deletion of modified Test Build files if they are listed in a valid manifest and do not belong to an APK; this exception applies only to `--all` and does not change the rule of normal mode “delete only files with matching SHA”. No. 71 also clarifies that the prohibition `rm -rf /etc/vpnmanager` in §17.2 applies to normal mode: `--all` deletes the whole designated directory `/etc/vpnmanager/` as a special irreversible operation after explicit confirmation, ownership verification, process stop and symlink check. The §17.3 requirement to preserve data applies to normal removal and does not extend to confirmed `--all`. **Superseded in part by D-58/D-60 (Task 226):** the Test Build installer creates no `/etc/rc.d` symlink, and the remover never deletes a pre-existing matching `/etc/rc.d` symlink unless ownership is proven by the manifest contract; such a link is refused as unowned. Test Build install/update/reboot never enables or starts the service automatically (autostart disabled by default).

### 17.1. `tools/test-install.sh`

Purpose: install Test Build into standard release paths without APK registration.

| No. | Required function |
|---|---|
| 1 | Check model, board, architecture and OpenWrt version |
| 2 | Check root rights |
| 3 | Check presence of a previous test manifest |
| 4 | Check file owners via APK |
| 5 | Check absence of conflicting packages and processes |
| 6 | Check that target files do not belong to other packages |
| 7 | Refuse to overwrite unknown files |
| 8 | Copy atomically (temporary file in same directory + `rename`) |
| 9 | Set permissions and owners matching the future Release APK |
| 10 | Create root-owned manifest with SHA-256 of files |
| 11 | Do not enable autostart |
| 12 | Do not run `enable` |
| 13 | Do not change persistent user configuration |
| 14 | Do not change the installed APK database |
| 15 | Support `--dry-run` |

Rules:

1. If the same version is already installed — report and do not reinstall; a different version is installed only after `test-remove.sh`.
2. The manifest survives reboot: `/etc/vpnmanager-test/manifest.json`, file `0600`, directory `0700`.
3. The manifest contains: build identifier and SHA, version, installation date, list of target files, expected SHA-256, permissions and owner, created directories, installation status.
4. Manifest write is atomic (tmp → `fsync` → `rename`); an interrupted installation is recovered by status, not by guess.
5. `eval` is not used to parse the manifest; format is flat JSON readable in a BusyBox-compatible way without Python; if `jq` is absent — deterministic parsing of a fixed format or separate flat list files.
6. Working files are only at release paths; `/tmp/vpnmanager-test/` is staging, not the working location.

### 17.2. `tools/test-remove.sh`

| No. | Required function |
|---|---|
| 1 | Find and verify the manifest |
| 2 | Stop the test service if running |
| 3 | Wait for `vpnmand` and the build’s Xray to finish |
| 4 | Check absence of a held lock |
| 5 | Do not delete binaries while processes use them |
| 6 | Check SHA-256 of each file to be deleted |
| 7 | Delete only files from the manifest with matching sums |
| 8 | Do not delete modified and unknown files |
| 9 | Delete only directories created by the script and left empty |
| 10 | Check absence of test processes, procd instances and autostart links |
| 11 | Keep a cleanup report on the controlling machine |
| 12 | Delete the manifest only after confirmed cleanup |

Rules:

1. A file modified after installation is not deleted automatically: stop, preserve the file, report to the owner.
2. An orphaned Xray or held lock stops binary cleanup; Q-8 (Refuse) applies.
3. Forbidden: `rm -rf /etc/vpnmanager`, general reset of `/tmp`, general reset of nftables, mass deletion by mask `vpn*`, deletion of files with unconfirmed owner.

### 17.3. Protection of persistent data

`test-remove.sh` does not delete `settings.json`, subscriptions, servers, profiles, device assignments, audit, `last-good/`, `backup/`. `test-install.sh` does not overwrite them. If an integration test implies changing persistent data, a separate controlled scenario with backup and restore is needed: files in `/etc/vpnmanager` are not temporary.

### 17.4. Common install manifest

File list, absolute paths, permissions and owners have **one** source. Test Build and APK packaging do not contain two independently maintained copies of the list.

Proposed format `[П]`: a flat line-by-line file `packaging/install-manifest.txt` (path, mode, owner, source in staging), from which:

- `tools/test-install.sh` reads lines for copying and checks;
- package build forms contents and permissions;
- a verification step compares actual state with the manifest.

Requirements: readable without Python and without a complex parser on the router; allows checking contents and permissions; ensures the same result for Test Build and Release APK. A full package management system on top of APK is not created.

### 17.5. Protection from overwriting package files

1. Before copying each file the owner is checked via APK (`apk info -W <path>` or equivalent `[Т]`).
2. A file belonging to an installed APK is not overwritten or deleted; installation stops with a conflict message.
3. An existing file without an owner is also not overwritten automatically.
4. Exception — a previous test build with a valid manifest and matching SHA.
5. Test Build is never installed over an accepted operational package.

### 17.6. Cleanup before Release Candidate

Before RC: `test-remove.sh` → fresh inventory → APK ownership check → check of processes, procd, `rc.d`, runtime and `flock` → check of absence of Test Build traces and conflicting Xray/VPN components → backup → only then APK installation. With incomplete cleanup RC is not installed (§16.3).

Requirements in §17 are fixed as `[У]` regarding mandatory properties (release paths, prohibition of autostart, data protection, cleanup before RC) and as `[П]` regarding the specific manifest format and implementation. In No. 57 no script was created and no delivery level was executed.

**Task 227 diagnostic contract clarification (2026-12-29).** For D-58, inspection of every owned Test Build kernel/firewall resource (the `inet vpnmanager` nftables table, the fw4 INPUT admission rule, owned IPv4 policy rule(s) and route-table 1000 entries) uses an explicit tri-state result: PRESENT (inspection succeeded, owned resource found), ABSENT (inspection succeeded and conclusively proved absence), or UNKNOWN (command failure, missing required tool, or malformed/unclassifiable output). `tools/test-install.sh` refuses on PRESENT or UNKNOWN before changing anything; `tools/test-remove.sh` refuses on PRESENT or UNKNOWN, never reports successful removal, does not delete the manifest, and keeps recoverable state for retry. A successful query with empty output is accepted as ABSENT only for complete validated list queries; a failed or ambiguous query is never converted to an empty result. No new resource manager or firewall/routing owner is introduced; the scripts use existing `nft`, `ip` and fw4 interfaces.

---

## Appendix A. References to used sources

| Source | What was taken |
|---|---|
| openwrt/ubus `libubus.h` | `struct ubus_request_data`, `ubus_acl_key`, handler signatures |
| openwrt/ubus `libubus-obj.c` | filling `req.acl` from `UBUS_ATTR_USER`/`UBUS_ATTR_GROUP` |
| openwrt/ubus `ubusd_proto.c` | `ubusd_forward_invoke()`: user/group attributes set by the broker |
| openwrt/rpcd `session.c` | `session.access`, `session.get`, `rpc_session_access`, `rpc_session_pre_invoke` (master) |
| openwrt/uhttpd `ubus.c` | `uh_ubus_allowed()` → `session.access`; JSON-RPC `list`/`call` |
| openwrt/rpcd `ucode.c`, `plugin.c`, `examples/ucode/example-plugin.uc` | registration of ubus objects by ucode plugin in rpcd process |
| ucode `lib/ubus.c`, module documentation `ubus` | `connect`, `publish`, `listener` |
| openwrt/openwrt `package/system/ubus/Makefile`, `package/libs/libubox/Makefile` | package names and ABI: `libubus`, `libubox`, `libblobmsg-json` |
| openwrt/packages `lang/golang/golang-package.mk`, `golang/Makefile` | `GO_PKG_*`, `CGO_ENABLED=1`, `-linkmode external`, `-trimpath`, `-buildvcs=false` |
| OpenWrt wiki “Procd Init Scripts”, `procd.sh` | `respawn` semantics, `procd_set_param file`, reload triggers |
| downloads.openwrt.org 25.12.6 `mediatek/filogic` | SDK/ImageBuilder/toolchain and sha256 |
| XTLS/Xray-core `app/observatory/command/command.proto`, `app/observatory/config.proto` | `ObservatoryService.GetOutboundStatus`, fields of `OutboundStatus` |
| XTLS documentation “Command Line Parameters” | `xray run [-c] [-test] [-dump]` |
| openwrt/luci `rpc.js` | `rpc.declare`, `list`, absence of event subscription |

## Appendix B. What this document **does not** prove

1. That besides E2 the rest of the runtime works on 25.12.6: E2 is built and verified on the device (No. 67/No. 69), Storage/procd/Xray/policy are not.
2. That W-11 is passable: **verified — PASSED 12/12** (No. 69 §17.4); residual L-2 not covered.
3. That the own Xray build contains `ObservatoryService` of the needed version and passes `xray run -test` on the target build.
4. That binary size and RSS fit the Q-6 goals.
5. That `flock`, `FD_CLOEXEC`, `respawn`, `reload` behave as described — on the target firmware.
6. That paths Q-4/Q-10 are verified on the device (they are approved as a decision, not as a measurement).
7. That the Xray config in `/tmp` restores faster after reboot: until measurement Q-3 (§9.4.1) this is unknown.
8. That scripts `test-install.sh`/`test-remove.sh` and the common manifest exist or are verified — in No. 57 they were not implemented.
9. That Test Build, procd Integration Test and Release Candidate APK were conducted on AX3000T — no level was executed.

---

## Task 134 runtime note (2026-12-14)

The four-protocol and Xray JSON import work does not add a listener, daemon,
scheduler or process manager. Hysteria2 is one more generated outbound inside the
existing `xray/config.json` and the existing `ProcessManager` lifecycle. The
Hysteria2 outer QUIC connection does not change Policy Manager ownership of
nftables, fwmark, `ip rule` or routes, and it does not change the approved client
UDP policy. Imported Xray system sections are never written into the runtime
configuration. Target Hysteria2 traffic verification was BLOCKED/PENDING at the
time of Task 134; Task 150 later verified the real Hysteria2/QUIC target tunnel
on AX3000T (`analysis/150`, `analysis/151`).

---

## 18. Task 226 reconciliation — daemon autostart versus VPN intent (2026-12-29)

D-57–D-60 (`analysis/14` §21) distinguish two different things: **daemon autostart** (procd/init starts `vpnmand` at boot or package install) and **VPN runtime intent** (`intent=enabled`, whether Xray/policy intercept traffic). For a Test Build, daemon autostart is disabled by default and install/update/reboot must not start the service or activate interception; only an explicit test start action may start it. The Test Build installer creates no `/etc/rc.d` link and refuses a pre-existing matching link as unowned rather than adopting/deleting it. The Test Build remover verifies owned processes/locks are released, removes only manifest-owned payload and the owned firewall include, reloads firewall4 natively and verifies owned Policy Manager dynamic resources are gone; ambiguity, shutdown failure, residual policy or reload failure yields fail-closed refusal with recoverable manifest/payload. **Task 227 clarification:** resource inspection is explicitly PRESENT/ABSENT/UNKNOWN; failed, missing-tool or malformed diagnostics are UNKNOWN and fail closed, never ABSENT. The installer refuses on UNKNOWN before changes; the remover refuses on UNKNOWN, preserves the manifest/recovery state and does not report success. Official APK lifecycle behavior is unchanged. Test Builds are non-APK artifacts (`tools/build-test.sh`) and never become RC APKs as part of ordinary testing; RC APK is a separately authorized official-release activity. `analysis/235-phase6-task226-lifecycle-recovery-report.md` records Task 226 implementation and evidence; `analysis/236-task227-fail-closed-diagnostics-report.md` records the Task 227 audit correction.

**Task 228 clarification (2026-12-29).** The same PRESENT/ABSENT/UNKNOWN preflight is now mandatory in the missing-manifest removal branch and the already-installed/same-build installation branch before any crontab change or success report. Validation covers complete `nft list tables`, `ip -4 rule show`, `ip -4 route show table all` and `nft list chain inet fw4 input` output; malformed, truncated, unbalanced or unsupported output is UNKNOWN, never ABSENT. Route inspection uses the complete `table all` dump because the supported iproute2 6.18.0 reports a missing table 1000 as a failed dump. Foreign resources remain untouched; no new manager or owner is introduced. Report: `analysis/237-task228-complete-fail-closed-diagnostics-report.md`; Task 227 remains not accepted.

**Task 229 clarification (2026-12-30).** fw4 admission inspection uses the target-guaranteed machine-readable `nft -j list chain inet fw4 input` (`firewall4` depends on `nftables-json`, nftables 1.1.6). The whole JSON document and schema are validated before classification: malformed inner/nested content, duplicate keys, wrong object order, trailing data and unknown statements are UNKNOWN; only the exact rule-level `comment` identifies the owned rule, so marker text inside an unrelated string or chain comment is not a match. IPv4 rule and route listings are validated by complete typed, ordered grammars from iproute2 6.18.0 output, including field ranges, combinations, metrics and multipath; invalid typed values on foreign lines still make the result UNKNOWN. When the manifest and managed roots are absent, `--all` runs read-only process/PID/lock inspection before any crontab change or clean-state report: live vpnmand or unknown-owner Xray, failed/missing/ambiguous pidof, unavailable/ambiguous `/proc`, missing flock, held/uninspectable/symlink/non-regular lock, and malformed/symlink/non-regular/live/ambiguous PID refuse with exit 5 without stopping, killing, adopting or deleting anything. A clean confirmed run removes only the exact owned cron line and preserves unrelated entries; dry-run makes no change. D-58/D-59/D-60 and official APK lifecycle are unchanged. Report: `analysis/238-task229-complete-fail-closed-diagnostics-and-no-manifest-removal-report.md`; Task 228 remains not accepted.

**Task 230 clarification (2026-12-30).** The custom nft/ip text grammars and handwritten Awk JSON parser are replaced by small native JSON inspection helpers: `nft -j list tables`, `nft -j list chain inet fw4 input`, `ip -j -4 rule show` and `ip -j -4 route show table all`, filtered by the target-present OpenWrt `jsonfilter` utility using only the required fields. Valid foreign entries and extra fields are accepted; command failure, malformed JSON, wrong document shape, missing tool or parser failure returns UNKNOWN and fails closed. Process/PID/lock inspection is shared through one fail-closed helper with pre-stop Xray-only and full vpnmand+Xray modes. Ordinary removal still requires a valid manifest and preserves user data. `--all --confirm-delete-data` now supports a missing or unusable manifest using only the six approved managed roots and the 17-path payload allowlist, with safe-parent, regular-file (non-symlink), root-owner and non-APK checks, root scanning that refuses unexpected object types (fifo/socket/device) and never follows symlinks, exact owned cron removal preserving all unrelated lines, native `fw4 reload` with admittance-rule verification, dry-run immutability, mandatory confirmation, and retention of an unusable manifest when cleanup is partial. Missing-manifest payload cleanup documents its limited ownership assumption (allowlist plus file-type, parent, owner and non-APK checks) and does not claim historical provenance. Report: `analysis/239-task230-simplified-test-build-lifecycle-report.md`; Task 229 remains not accepted.

**Task 230-R1 clarification (2026-12-30).** Recursive cleanup now checks `/proc/self/mountinfo` before mutation: any mount point at or below a cleanup root, including a bind mount, is refused; an unavailable or malformed mount table also refuses. The guard is used by `remove_tree`, managed-root scanning, and manifest/staging preflight checks. JSON inspection validates only nested required fields and types (nft table/chain/rule objects, IPv4 rule objects with integer `priority` and string `src`, IPv4 route objects with string `dst`, optional string/integer `table`); malformed nested objects, wrong required-field types, malformed JSON and parser failures return UNKNOWN, while valid foreign entries with unrelated extra fields remain accepted. Missing/unusable-manifest cleanup removes the manifest directory only after payload/root cleanup, firewall reload and verification, exact cron cleanup and final residual checks; cron failure preserves the manifest for retry. Report: `analysis/240-task230-r1-cleanup-safety-and-json-classification-report.md`; Task 230 and Task 229 remain not accepted.
