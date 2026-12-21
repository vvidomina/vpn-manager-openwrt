# Document №12. Stage 2: ubus/rpcd API and ACL

**U9 actualization (2026-11-26, rev. 2 — following independent review).** `vpnmanager.dns.*` and `vpnmanager.blocklists.*` are removed from the API; `servers.select`/`servers.test`/`servers.reorder`, the `health` field, the three UDP modes, `diagnostics.tail` and `diagnostics.conntrack` are deleted. `vpnmanager.logs`, strategy, manual override and subscription auto-update are added. Sections §2, §3, §5, §6 and §10 are consolidated into **one registry** (§6): methods, read/write rights and events are described once, and the ACL contains no method outside the registry. Caller identity (§9) is preserved.

Date: 2026-11-22.
Basis: D-05 (single channel — ubus/rpcd, no network port opened), D-14 (states), document №11.
Statuses: **[У]** approved, **[П]** proposed, **[Т]** requires testing, **[О]** open question.
No coding was performed; the schemas below are a contract, not an implementation.

---

## 1. General rules

| Rule | Value |
|---|---|
| Transport | ubus through rpcd; the daemon does not listen on TCP/UDP |
| Format | JSON; field names `snake_case`; time in Unix ms UTC |
| Versions | `api_version` in `vpnmanager.status`; an incompatible change is a new major version |
| Identifiers | strings; `srv_id` identifies a server **within the current set** (document №13 §3), not cross-version identity |
| Idempotency | mutating methods accept `client_token`; a repeat with the same token does not create a second operation |
| Long operations | return `op_id`; progress via `vpnmanager.operation.status` |
| Errors | object `{code, message, details?, retry_after?}`; `message` for humans, `code` for logic |
| Limits | request body ≤ 256 KB; list ≤ 1000 entries; strings ≤ 4 KB (import has a separate limit) |
| Secrets | subscription URL, UUIDs/keys are never returned after saving; only a mask |
| Rights | checked by two independent levels: uhttpd/rpcd (session ACL, HTTP path only) and the daemon (again, for every protected method) per the §6 registry; see §9.1 |

Error codes:

| Code | Meaning | HTTP analogue (for understanding) |
|---|---|---|
| `VM_OK` | success | 200 |
| `VM_ERR_INVALID_ARGUMENT` | bad argument/schema | 400 |
| `VM_ERR_FORBIDDEN` | no permission | 403 |
| `VM_ERR_NOT_FOUND` | object not found | 404 |
| `VM_ERR_CONFLICT` | revision/state conflict | 409 |
| `VM_ERR_BUSY` | another operation in progress (`retry_after`) | 423 |
| `VM_ERR_VALIDATION` | configuration invalid | 422 |
| `VM_ERR_UNSUPPORTED` | application error of an existing method: the requested capability is not supported in v1 | 501 |
| `VM_ERR_TIMEOUT` | phase deadline exceeded | 504 |
| `VM_ERR_STORAGE` | read/write error | 500 |
| `VM_ERR_NO_SPACE` | no space | 507 |
| `VM_ERR_DEVICE_LIMIT` | device record limit (256) reached; new record refused, existing records preserved | 409 |
| `VM_ERR_CLOCK_UNTRUSTED` | system clock is not trustworthy for a finite expiration (device Temporary DIRECT only; no state changed) | 409 |
| `VM_ERR_ROLLED_BACK` | operation cancelled by rollback | 409 |
| `VM_ERR_INTERNAL` | internal error | 500 |

---

## 2. Objects

| Object | Purpose | Mutates |
|---|---|---|
| `vpnmanager` | state, enable/disable | yes |
| `vpnmanager.config` | settings, saving, apply | yes |
| `vpnmanager.servers` | servers, strategy, manual override | yes |
| `vpnmanager.subscriptions` | subscriptions and auto-update | yes |
| `vpnmanager.profiles` | profiles and assignments | yes |
| `vpnmanager.devices` | devices and modes | yes |
| `vpnmanager.policy` | rule state and UDP allowlist | yes (allowlist) |
| `vpnmanager.maintenance` | entering/leaving Maintenance Mode, component checks | yes |
| `vpnmanager.audit` | audit of settings changes, Undo | yes (Undo) |
| `vpnmanager.logs` | application and two Xray logs and rotation parameters (read-only) | no |
| `vpnmanager.diagnostics` | read-only reports, listeners | no |
| `vpnmanager.backup` | configuration copies | yes |
| `vpnmanager.operation` | long-operation status | no (except cancel) |

**Not registered in v1:** `vpnmanager.dns` (DNS is the standard router DNS), `vpnmanager.blocklists` (subsystem excluded). The names are not reused with different semantics; calling any former method returns `VM_ERR_UNSUPPORTED`.

**Reserved (v2):** `vpnmanager.ipv6` — the object is not registered, IPv6 state is not computed and not published.

---

## 3. Methods

### 3.1 `vpnmanager`

| Method | Request | Response |
|---|---|---|
| `status` | `{}` | see §4 |
| `enable` | `{server_id?, profile_id?, client_token?}` | `{op_id}` |
| `disable` | `{reason?, client_token?}` | `{op_id}` |
| `reload` | `{}` | `{op_id}` — re-read the saved state and recompute |

`disable` is a normal operation (D-14): it stops the engine, removes the rules and sets `intent=disabled`. It is not treated as an error.

### 3.2 `vpnmanager.config`

| Method | Request | Response |
|---|---|---|
| `get` | `{}` | `{revision, settings, config_state}` |
| `set` | `{patch, expected_revision, client_token?}` | `{revision, config_state:"Saved"}` |
| `validate` | `{settings?}` | `{valid, errors[]}` |
| `apply` | `{expected_revision, canary_mac?, client_token?}` | `{op_id}` — **Phase 6 only; not implemented in Phase 4** |
| `discard` | `{expected_revision}` | `{revision}` — **Phase 6 only; not implemented in Phase 4** |

`apply` with `expected_revision` ≠ current → `VM_ERR_CONFLICT`. Success means `Applied` only after the trial (D-06).

**D-06 Phase boundary (owner Option 1, Task 165, 2026-12-19).** Full D-06 staged apply/trial/commit/rollback belongs to Phase 6, together with the Transaction Manager. Phase 4 does not implement a partial Transaction Manager. Until Phase 6, `vpnmanager.config.apply` and `vpnmanager.config.discard` remain explicitly unsupported and return the documented predictable application error `VM_ERR_UNSUPPORTED` (`method is not implemented in this phase`); they must not pretend to apply staged configuration. Stop/Start (`vpnmanager.disable`/`vpnmanager.enable`) is the Phase 4 lifecycle for applying saved settings; it is **not** an approved substitute for `config.apply`/`config.discard` or D-06 staged apply/trial/commit/rollback. The Phase 6 method contract above is preserved.

### 3.3 `vpnmanager.servers`

| Method | Request | Response |
|---|---|---|
| `list` | `{subscription_id?, offset?, limit?}` | `{total, items[]}` (no secrets) |
| `get` | `{id}` | `{server}`; availability is reported by Observatory, the application does not store it |
| `get_strategy` | `{}` | `{strategy, mode, override_server_id?}` |
| `set_strategy` | `{strategy, client_token?}` | `{op_id}` |
| `set_override` | `{server_id?, client_token?}` | `{op_id}`; without `server_id` — return to `auto` |

`strategy`: `random` (default) | `roundRobin` | `leastPing` | `leastLoad`. An unsupported Xray version → `VM_ERR_UNSUPPORTED`.
`mode`: `auto` | `manual`. A manual override pins one server from the current set; when it is unavailable, `fallbackTag` applies. Override preservation across a subscription update — §10 and №13 §3.

### 3.4 `vpnmanager.subscriptions`

| Method | Request | Response |
|---|---|---|
| `list` | `{}` | `{items[]}` (URL masked) |
| `add` | `{url?, file?, name, restricted?, client_token?}` | `{id, report}` |
| `preview` | `{url?, file?, json?, name, restricted?}` | `{preview_id, expires_at, format, candidates, accepted, rejected_count, expanded, protocol_counts, servers[], rejections[], warnings[], ignored_sections[]}` |
| `confirm` | `{preview_id, allow_partial?, client_token?}` | `{id, report}` |
| `cancel_preview` | `{preview_id}` | `{ok}` |
| `update` | `{id, client_token?}` | `{op_id}` — long operation, see below |
| `remove` | `{id, confirm:true}` | `{ok}` |
| `reorder` | `{ids[]}` | `{ok}` |
| `report` | `{id}` | `{accepted, rejected[], reasons[], format, candidates, expanded, warnings[], ignored_sections[]}` |
| `get_autoupdate` | `{}` | `{enabled, interval_hours, last_run?, next_run?}` |
| `set_autoupdate` | `{enabled, interval_hours: 6\|12\|24, client_token?}` | `{ok}` |

Exactly one of `url`, `file` or `json` is accepted by `preview`; `add` accepts only `url` or `file`. `json` is an Xray outbound, outbound array or full configuration, parsed into the typed server model; it is never executed or stored. The same rule applies to Xray JSON fetched from a URL or file: `add` classifies the fetched content with the same parser and rejects every Xray JSON shape with `VM_ERR_INVALID_ARGUMENT: subscriptions.add: Xray JSON must be imported through preview and confirmation`. It does not write any product file first. A manual JSON import must use `preview` then `confirm`. `preview` is non-mutating: it parses the source and returns only non-secret fields, bound to the calling rpcd SID, with a 5-minute lifetime and an in-memory staging limit of 32 previews. `confirm` consumes the preview once and imports exactly the previewed set; a partial import requires `allow_partial=true`. `cancel_preview` and expiry discard the staged data; a daemon restart loses every preview. A preview from another SID is refused with `VM_ERR_FORBIDDEN`. The preview and confirmation never re-download the source.

Auto-update is disabled by default; the scheduler is the standard `crond`. The first run follows the selected interval; an immediate first request is not approved. Manual `update` is always available. A confirmed Xray JSON import is static, regardless of whether the preview source was a pasted value, a URL or a file: `confirm` persists only the typed server set and drops the URL/file source. The `update` RPC still starts an operation and returns its `op_id`; the operation then runs asynchronously. For a subscription with no update source, the operation fails with `VM_ERR_VALIDATION` and the error `a manual Xray JSON import has no update source`. The caller observes the result through `vpnmanager.operation.status`. The operation does not fetch the original source and does not change product state. Ordinary URI subscriptions from URL or file keep their update source and existing update behaviour.

**Long operation (Task 104 audit correction).** `update` follows the general rule of §1: it returns `{op_id}` and does not wait for the download. The state, phase and percentage are published by `vpnmanager.operation.status` with `type = "subscriptions.update"`; the import report of a finished update is read through `subscriptions.report`. A second `update` while one runs is refused with `VM_ERR_BUSY`, and a repeat with the same `client_token` returns the running `op_id` instead of creating a second operation. The scheduled path is separate from this method: the standard `crond` line runs `/usr/bin/vpnmand -autoupdate`, which executes the same download, validation and replacement code once in a separate process. No second scheduler and no retry loop exist. The one-shot process and the daemon share a `flock` on `/var/run/vpn-manager/subscriptions.lock`.

**Auto-update schedule (REQ-134, Task 104 audit correction).** The daemon keeps exactly one marked line in `/etc/crontabs/root` and preserves every other line. When auto-update is enabled or its interval changes, the entry is anchored to the enable minute plus one interval: the minute field is that minute and the hour field is the anchor hour plus each interval step, taken modulo 24. The first scheduled execution is therefore one interval after enabling, and the following executions repeat that interval; no run occurs when auto-update is enabled or its interval changed. A daemon restart or a reboot reuses the persisted anchor, so the schedule does not move and no immediate run appears. The anchor is stored in `subscriptions.json` (document 13 §3) and `get_autoupdate.next_run` is computed from the same schedule as the crontab entry. `crond` matches whole minutes only, so the first run can be up to 59 seconds earlier than the exact interval; it can never be earlier than that minute.

### 3.5 `vpnmanager.profiles`

| Method | Request | Response |
|---|---|---|
| `list` | `{}` | `{items[], assignments[]}` |
| `get` | `{id}` | `{profile}` |
| `save` | `{profile, expected_revision?, client_token?}` | `{id, revision}` |
| `remove` | `{id, confirm:true}` | `{ok}` |
| `assign` | `{server_id, profile_id}` | `{ok}` |

**Task 106 correction.** `list` also returns the saved assignments
(`server_id`, `profile_id`) so the UI can show which profile each server uses.
`assign` saves the assignment; it becomes active only after an explicit stop and
`enable`, and `status.selection.application_state` reports that truthfully. A
saved assignment to a missing profile is refused at enable time.

**Task 107 correction.** `list` reads profiles and assignments with the same
policy: a successfully read empty set is `assignments: []`; a failed assignment
read returns the structured error (`VM_ERR_STORAGE` for a storage or parse
failure) and never an empty array. The public message omits storage paths and
internal detail. The `state` field of every returned profile is the application
state derived from the running configuration: `applied` only when the current
saved inputs still match the snapshot the child accepted,
`pending_reconnect` when they differ, and `saved` when no running child confirms
the profile. A persisted `applied` value is not returned without that proof.

**Task 140 profile validation (M-04, M-09).** `save` requires every documented
profile field (`name`, `domain_strategy`, `global_proxy`, `route_order`,
`lists.direct`, `lists.proxy`; each rule requires `type` and `value`; `port` is
required only for a port rule and forbidden otherwise) and rejects missing,
wrongly typed values, invalid enums/lists with `VM_ERR_VALIDATION`. `id` is
optional on create; a wrong-typed `id` is refused. `expected_revision` is an
optional non-negative integer; a wrong type returns `VM_ERR_INVALID_ARGUMENT`.
No partial persistent change occurs on any validation failure. Built-in
profiles (`prf_default`, `prf_restricted`) cannot be removed (`VM_ERR_FORBIDDEN`);
Default remains editable and `prf_restricted` remains read-only.

**Task 146 profile rule semantics (M-10, approved).** `domain` means the exact
segment: it compiles to Xray `full:` and matches only that name. `suffix` means
the domain and all its subdomains: it compiles to Xray `domain:`; one optional
leading dot is accepted and removed. Domain boundary matching is mandatory:
`notexample.com` matches neither `domain:example.org` nor `suffix:example.org`.
`keyword` and `regexp` are not supported. Validation rejects malformed labels,
trailing dots, matcher prefixes and other invalid syntax with `VM_ERR_VALIDATION`.
Mixed case is accepted as stored; no case normalization or stored-profile rewrite
is performed. Pinned Xray v26.11.9 lowercases `full:`/`domain:` patterns and
matched domains inside the router, so mixed-case rules still match
case-insensitively (No. 13 §4.3, `analysis/146`).

**Task 144 geo diagnostics.** `list` and `get` present a profile as `invalid`
when it contains `geoip` or `geosite` rules and the required `geoip.dat` or
`geosite.dat` is absent. Activation is refused before validation, start or
publication with `VM_ERR_NOT_FOUND`; the message names the missing asset and its
expected path (for example `/usr/share/xray/geosite.dat`). Invalid rule syntax
or an invalid geo code remains `VM_ERR_VALIDATION`, and a general Xray startup
failure remains a process error. A profile without geo rules is unaffected.
Geodata distribution and update management are not part of this API or Phase 4.

### 3.6 `vpnmanager.devices`

Canonical device contract is `analysis/11` §7. All methods are synchronous (no `op_id`); each mutation validates before any change, writes through Storage atomically, updates Device Manager state and only then responds. A repeat with the same optional `client_token` and identical payload returns the cached response for 10 minutes (in RAM, per authenticated SID, method and token); the same token with a different payload returns `VM_ERR_CONFLICT`. Token state is lost on daemon restart. One Device Manager mutation runs at a time; a concurrent mutation returns `VM_ERR_BUSY` with `retry_after`. Unknown fields, missing required fields and wrong types are rejected with `VM_ERR_INVALID_ARGUMENT`; input is strictly validated by the daemon; LuCI validation is not a security boundary.

| Method | Request | Response | Permission group |
|---|---|---|---|
| `list` | `{}` | `{discovery, items[]}` | read, control, admin |
| `rename` | `{mac, label, client_token?}` | `{item}` | control |
| `set_mode` | `{mac, mode:"follow"\|"always_direct", client_token?}` | `{item}` | control |
| `enable_temp_direct` | `{mac, duration_hours:1\|6\|12\|24, client_token?}` | `{item}` | control |
| `cancel_temp_direct` | `{mac, client_token?}` | `{item}` | control |
| `delete` | `{mac, confirm:true, client_token?}` | `{ok:true}` | admin |

**Removed methods (superseded by D-17/D-18/D-19, 2026-12-20):** `merge` (no MAC merging), `forget` (replaced by `delete`), `set_mode` with `default` mode (replaced by `follow`), and any group or device-profile assignment method. They are absent from the registry and ACL; the names are not reused with different semantics.

**`list` response.**
```json
{
  "discovery": {
    "state": "complete",
    "clock_trusted": true,
    "max_devices": 256,
    "limit_reached": false,
    "limit_error": null,
    "sources": [
      {"name": "dhcp_leases", "status": "ok"},
      {"name": "neighbors", "status": "ok"},
      {"name": "wifi", "status": "ok"},
      {"name": "bridge_fdb", "status": "not_installed", "reason": "optional_tool_absent"}
    ]
  },
  "items": [
    {
      "mac": "aa:bb:cc:dd:ee:ff",
      "label": "TV",
      "display_name": "TV",
      "hostname": "tv.lan",
      "ip": "192.168.1.20",
      "mode": "follow",
      "temp_direct": {"state": "active", "expires_at": 1795347600000, "remaining_seconds": 3590},
      "presence": "online",
      "section": "online",
      "deletable": false
    }
  ]
}
```

`discovery.state`: `complete` when every installed source is `ok`; `limited` when only an optional source is `not_installed`; `degraded` when any source is `unavailable` (or LAN scope is unavailable). Source status values: `ok`, `unavailable`, `not_installed` (only `bridge_fdb`). `reason` is a sanitized code such as `read_failed`, `exec_failed`, `timeout`, `parse_error`, `lan_scope_unavailable`, `optional_tool_absent`; it never contains raw stderr, paths from untrusted input or secrets. `bridge_fdb` is optional; its `not_installed` status does not prevent normal offline classification. Any `unavailable` source makes devices without fresh positive evidence `presence="unknown"`, not `offline`.

`items[]` ordering: Online section first, then Offline; within Online by `display_name` case-insensitively then MAC ascending; within Offline, `offline` items before `unknown` items, then the same name/MAC order. `section` is `online` for `presence=online`, otherwise `offline`; `presence` distinguishes `offline` from `unknown`. `display_name` = label, else current DHCP hostname, else MAC. `ip` is IPv4 or null; `hostname` is string or null. `expires_at` is Unix ms UTC in the API; `remaining_seconds` is null when `temp_direct.state="suspended"` (clock untrusted), otherwise `max(0, expires_at-now)` in whole seconds. `temp_direct.state` is `active` or `suspended` (never a persistent third mode). `deletable` is true only for `presence="offline"`. When `limit_reached=true`, a new MAC was not registered, `limit_error="VM_ERR_DEVICE_LIMIT"`, a user-visible warning is required and existing records are untouched; the page remains usable. Any operation that would add a record beyond the limit fails with `VM_ERR_DEVICE_LIMIT`.

**`rename`.** `mac` normalized by the daemon; `label` trimmed, UTF-8, maximum 64 bytes, empty string clears the label; control characters rejected with `VM_ERR_VALIDATION`. Missing/wrong-typed fields or invalid MAC → `VM_ERR_INVALID_ARGUMENT`; unknown MAC → `VM_ERR_NOT_FOUND`. It preserves the MAC, permanent mode and Temporary DIRECT overlay. An unchanged label is an idempotent no-op with no audit entry; otherwise one atomic write and audit entry (`field="label"`). Response `item` reflects current discovery data.

**`set_mode`.** `mode` must be exactly `follow` or `always_direct`; any other value (including `default`) → `VM_ERR_INVALID_ARGUMENT`. A change of mode clears any Temporary DIRECT overlay in the same atomic write; setting the same mode leaves the overlay unchanged and is a no-op. If changed, audit entries record the old/new permanent mode and, when cleared, the removed overlay. Response `item` has the new permanent mode and `temp_direct: null` after a change. A failure leaves the old mode and overlay untouched.

**`enable_temp_direct`.** `duration_hours` is a JSON integer exactly 1, 6, 12 or 24; other types/values (including 0, negative, float, string, indefinite/null) → `VM_ERR_INVALID_ARGUMENT`. Refused with `VM_ERR_CONFLICT` when `mode="always_direct"` (the device is already permanently DIRECT). Refused with `VM_ERR_CLOCK_UNTRUSTED` when the wall clock is not trustworthy; no record is changed. Otherwise expiry = trusted commit time + duration hours as absolute UTC, persisted as RFC 3339 UTC seconds; a previous active overlay is replaced (a previously suspended overlay is first re-evaluated under restored trust: expired is cleared; unexpired becomes active and is replaced). Audit entry records the new expiry (`field="temp_direct"`); the permanent mode is unchanged. Response `item` shows `temp_direct.state="active"`, `expires_at` (Unix ms UTC) and derived `remaining_seconds`.

**`cancel_temp_direct`.** Removes an active or suspended overlay; permanent mode is unchanged. No overlay → idempotent success with unchanged `item` and no audit entry. Unknown MAC → `VM_ERR_NOT_FOUND`. Removal is one atomic write and audit entry (`field="temp_direct"`, old expiry, new null).

**`delete`.** Requires `confirm:true`; missing/false → `VM_ERR_INVALID_ARGUMENT`. Allowed only when `presence="offline"`; online or unknown → `VM_ERR_CONFLICT` with a message that only confirmed-offline devices can be deleted. Removes the complete record (MAC ID, label, permanent mode, any overlay and all device-owned persisted metadata) in one atomic write, publishes a `devices` event with `action="deleted"` and an audit entry. The deleted settings are not retained in any hidden assignment; a later observation of the same MAC creates a new default record (`label=""`, `mode="follow"`, `temp_direct=null`). Requires the admin ACL group. Response `{ok:true}` after commit.

**Errors common to methods:** `VM_ERR_FORBIDDEN` (missing/invalid SID, failed `session.access`, insufficient ACL), `VM_ERR_INVALID_ARGUMENT` (schema/MAC/enum/duration/confirm), `VM_ERR_VALIDATION` (label content/length), `VM_ERR_NOT_FOUND` (unknown MAC), `VM_ERR_CONFLICT` (delete non-offline, already always_direct, token payload conflict), `VM_ERR_BUSY` (parallel mutation), `VM_ERR_CLOCK_UNTRUSTED`, `VM_ERR_STORAGE` (read/write/migration failure; no partial change). Errors use the standard `{code, message, details?, retry_after?}` object. Invalid requests never partly modify persistent data.

**Persistence, events and audit.** See `analysis/11` §7.6–§7.9 and `analysis/13` §4.4/§9. Persistent writes occur only for actual persistent changes; dynamic refresh writes nothing. Successful policy-relevant changes publish one transient `devices` event on `vpnmanager.event` with data `{action, mac, mode, temp_direct_state, expires_at?}` and no IP/hostname/source data. Existing settings audit records actor from the verified SID (`luci`/`api` source as applicable); automatic expiry uses `source="automatic"` with no user actor. No secrets or dynamic discovery data enter audit.

### 3.7 `vpnmanager.dns` — **removed (superseded U9)**

No methods. In v1 DNS is the standard router DNS; the application provides no DNS management API, does not switch upstreams, does not expose DNS state and does not perform DNS filtering. Calling any former method returns `VM_ERR_UNSUPPORTED`.

### 3.8 `vpnmanager.policy`

| Method | Request | Response |
|---|---|---|
| `status` | `{}` | `{applied, table, mark, mismatch}` |
| `set_udp` | `{allowlist: [ {port \| from, to} ]}` | `{op_id}` |

The only UDP parameter is `allowlist`. There are no `proxy`/`block`/`direct` modes: UDP outside the allowlist goes DIRECT and is not blocked; Always DIRECT outranks the allowlist. An empty list means all UDP goes DIRECT.

### 3.9 `vpnmanager.ipv6` — **RESERVED, OUTSIDE v1**

The object is not registered in v1 (spec §5, decision №11). The method names are kept only as a v2 reserve so they are not reused with different semantics. Any call → `VM_ERR_UNSUPPORTED`. IPv6 state is not computed and not published.

### 3.9a `vpnmanager.blocklists` — **removed (superseded U9)**

No methods: the Blocklists subsystem is excluded from the project. The former `status`, `categories.*`, `sources.*`, `versions.*`, `diff`, `dry_run`, `apply`, `rollback`, `whitelist.*`, `sets.*`, `stats`, `emergency_disable` are not implemented; a call returns `VM_ERR_UNSUPPORTED`. The `blocklists.*` events are not published.

### 3.9b `vpnmanager.maintenance`, `vpnmanager.audit`

| Object.method | Request | Response |
|---|---|---|
| `maintenance.status` / `enter` / `exit` | `{}` / `{reason}` / `{force?}` | state + component check result |
| `audit.list` | `{filter, period, limit}` | settings audit records (no secrets) |
| `audit.undo` | `{entry_id, client_token}` | `op_id` or a refusal on dependencies |

Audit covers settings changes only. There is no general application event feed in v1.

### 3.10 `vpnmanager.logs`

| Method | Request | Response |
|---|---|---|
| `list` | `{}` | `{files: [{name:"vpnmanager.log"\|"access.log"\|"error.log", size, mtime?, available}]}` |
| `tail` | `{file, lines?: 20\|50\|100}` | `{lines[]}` |
| `get_rotation` | `{}` | `{threshold_mb, last_run?}` |

Read-only: the three fixed approved sources only. `vpnmanager.log` is the
daemon application log at `/var/log/vpnmanager/vpnmanager.log`; `access.log` and
`error.log` are the Xray logs at `/var/log/vpnmanager/xray/`. The caller supplies
only one of these names, never a path. `lines` defaults to 20 when omitted and
must be 20, 50 or 100. `tail` returns at most 100 lines and reads at most
256 KiB from the end of the file; it drops a partial first line when the read
starts mid-line. Credential patterns and UUIDs are masked in the returned lines
as defense in depth; raw files remain sensitive. `list` reports all three fixed
sources and sets `available:false` for a missing source. Stable errors:
`VM_ERR_INVALID_ARGUMENT` for an unsupported source or bad limit,
`VM_ERR_NOT_FOUND` for a missing file, `VM_ERR_FORBIDDEN` for a symlink, path
traversal or unreadable file, `VM_ERR_UNSUPPORTED` for an unimplemented method
and `VM_ERR_INTERNAL` for other I/O errors. `get_rotation` returns the fixed
`threshold_mb: 1` and, when `/var/lib/logrotate.status` contains an entry for an
approved log path, the newest `last_run` in RFC 3339. The status file records
logrotate wall-clock time in the router's effective system timezone, so the
daemon converts it through the OpenWrt `/etc/TZ` POSIX timezone (`MSK-3` on
AX3000T) to the actual instant, including the offset in the RFC 3339 value
(for example `2026-12-16T20:00:00+03:00` for local `20:00`). Missing or invalid
status entries are skipped; if `/etc/TZ` is missing or invalid, the previous
`time.Local` fallback behavior is preserved. No timezone, offset, dependency or
custom subsystem is hardcoded or added. Symlinks and non-regular files are
refused and reads do not follow symlinks. There is no manual clearing, deletion,
threshold change or Xray restart for rotation; `set_rotation` does not exist in
the API.

**Task 146 follow-up validation (16.12.2026, final `daf0d21` Test Build):** target
API tests passed 41 assertions (fixed sources, 20/50/100 bounds, stable errors,
traversal/symlink refusal, method-level ACL denials, redaction and bounded
concurrent reads), and the Logs page passed in real Chrome on AX3000T. The
browser run found a Major DOM defect: `logEl.attrs.style` threw because the real
LuCI DOM has no `attrs` object; it is fixed to `logEl.style.cssText` and the
shared sandbox now rejects `attrs.style` writes. A Minor source-switch stale
refresh timestamp was also fixed (`state.lastSuccess` cleared on source
change). Both regressions fail on the old view. Rotation status `last_run` was
verified to change after real target rotation; Xray was stopped, so its PID
check is N/A. Details: `analysis/146` §7.

**Task 146 follow-up — UI timestamp presentation (17.12.2026, code commit
`277cdd7`):** API and stored timestamps stay unchanged in RFC 3339 / Unix
units. The shared LuCI helper `view.vpnmanager.datetime`
(`luci/htdocs/luci-static/resources/view/vpnmanager/datetime.js`) converts
`logs.list.mtime`, `logs.get_rotation.last_run`, `status.observed_at` and
`subscriptions.list.updated_at` only for display to
`DD.MM.YYYY HH:mm:ss UTC±H[:MM]` (or `UTC`). The router timezone is the single
`active: true` entry returned by native `luci.getTimezones`; if that RPC fails,
returns no single valid IANA zone, or the zone cannot be formatted, the views
show explicit UTC. Browser timezone and hardcoded offsets are never used. Raw
`access.log`/`error.log` lines are shown byte-for-byte unchanged and are never
parsed or reformatted. All three read ACL groups grant read-only
`luci.getTimezones`; no UCI or file permission is added. Details:
`analysis/146` §8.

**Corrective follow-up — rotation timestamp timezone (17.12.2026, code commit
`19da809`):** `logs.get_rotation.last_run` now interprets the logrotate status
wall clock using the router's effective POSIX timezone from `/etc/TZ` and emits
the actual RFC 3339 instant with its offset, rather than mislabeling router-local
wall time as UTC through Go `time.Local`. The API schema, RFC 3339 contract,
UI formatter, rotation schedule, file format and raw logs are unchanged.
Focused Go/API/LuCI tests and AX3000T verification passed; details:
`analysis/146` §9, audit: `analysis/147` §8.

### 3.11 `vpnmanager.diagnostics`

| Method | Request | Response |
|---|---|---|
| `report` | `{kind:"summary"\|"network"\|"conflicts"\|"storage"}` | `{report}` (read-only) |
| `listeners` | `{}` | `{items[]}` |

There is no event journal, no `tail` and no `conntrack` in the v1 API. The `ipv6` kind is not produced.

### 3.12 `vpnmanager.backup`

| Method | Request | Response |
|---|---|---|
| `create` | `{include_secrets:true, confirm:true}` | `{path, size, sha256}` |
| `list` | `{}` | `{items[]}` |
| `restore` | `{path, confirm:true, client_token?}` | `{op_id}` |

### 3.13 `vpnmanager.operation`

| Method | Request | Response |
|---|---|---|
| `status` | `{op_id}` | `{op_id, type, phase, state, progress, error?}` |
| `cancel` | `{op_id}` | `{ok}` — only before the apply phase |

---

## 4. Response examples

### 4.1 `vpnmanager.status`

```json
{
  "api_version": 1,
  "state": "DEGRADED",
  "substate": "TRAFFIC_UNVERIFIED",
  "intent": "enabled",
  "config_state": "Applied",
  "since": 1795344000000,
  "signals": {
    "intent": {"value": "enabled", "ts": 1795343000000, "fresh": true},
    "process": {"value": "running", "pid": 4211, "ts": 1795343995000, "fresh": true},
    "config": {"value": "valid", "hash": "…", "ts": 1795343000000, "fresh": true},
    "policy": {"value": "applied", "ts": 1795343990000, "fresh": true},
    "traffic": {"value": "unverified", "ts": 1795343800000, "fresh": false}
  },
  "warnings": [
    {"code": "TRAFFIC_UNVERIFIED", "severity": "warning"}
  ],
  "active": {"server_id": "srv_…", "profile_id": "prf_…", "selection": "auto"},
  "revision": 42
}
```

Rule: `ACTIVE` is impossible while any required signal has `fresh:false`. There is no separate "server health" signal: availability is reported by Observatory.

**Observability (OQ-14, variant B — approved 2026-11-27).** The outbound data source is the local gRPC `ObservatoryService.GetOutboundStatus` (listener on `127.0.0.1` only; `api.services` contains `ObservatoryService` only; `metrics`/`/debug/vars` are not used). `status` receives two blocks of different nature:

| Field | Nature | Content |
|---|---|---|
| `observability` | service | `{state: ok|no_data|stale|error, last_ok_ts, error_code, cold_start, strategy, engine_down}` |
| `servers[]` | **observation** | `{server_id, outbound_tag, alive, delay_ms, last_seen_ts, last_try_ts, fresh, selected}` |
| `fallback` | **derived** | `{active, mode: direct|block, source: "derived", basis: "no_alive_outbound"|"cold_start"}` |

`servers[]` is published only from the API response. `fallback` is computed from the absence of live subscription outbounds and is always marked `source: "derived"`: Xray does not report the balancer's actual choice or whether `fallbackTag` was applied. The `service.fallback_entered`/`service.fallback_left` events are allowed only as derived transitions with the same marking.

When `observability.state != ok`, the `servers`/`fallback` fields are not populated or are marked stale; substituting `healthy`/`unavailable` is forbidden. Internal codes are uniform: `unimplemented` (service not registered), `deadline_exceeded` (the finite RPC deadline expired), `api_error` (another call error while Xray is running), `engine_down` (no process). Only the first three are published in `observability.error_code`; `engine_down` is process state (S2), not an API error code. gRPC status names (`Unimplemented`, `DeadlineExceeded`) are not used in application fields. A listener creation error is an Xray start failure (`ENGINE_DOWN`), not `api_error`; while Xray is running, an API call error is published as `observability=error` and is not presented as a VPN failure (№20 §3.1, §7.2, REQ-168).

**Deadline and freshness (U9-H3; value approved 2026-11-27).** Every `GetOutboundStatus` call runs with a **2 s** deadline for the whole RPC (`context.WithTimeout` or an equivalent bounded context). There are no automatic retries of a single RPC: after `deadline_exceeded` the next poll happens on the normal cycle only. An RPC timeout does not mean the Xray process stopped and does not move it to `ENGINE_DOWN`; `deadline_exceeded` remains a separate application result and is not mixed with `engine_down` (REQ-168, №20 §8.2). `DeadlineExceeded` maps to `error_code=deadline_exceeded`, not `unimplemented` and not a process failure. A timeout does not itself update `last_try_time` (only Xray writes it) and does not make data fresher: freshness keeps being computed from `last_try_time`, so after a series of timeouts the data becomes `stale`. With the process stopped (`connection refused` when no process exists) the result is `engine_down`/`ENGINE_DOWN`, not `api_error`. Mixed freshness: `fresh` is computed per record; `state=ok` if at least one record is fresh; the availability verdict uses fresh records only (№20 §7.2). With the approved baseline (`probeInterval=300s`, `max_probe_time=5s`, `grace=2s`, `enableConcurrency=true`) the calculated TTL is 312 s (`300 + 2×5 + 2`), not 302 s.

**`api.listen` constraints (U9-H3).** The Xray gRPC channel is an internal local interface, not the application API: only an explicit IPv4 loopback listener `127.0.0.1:<port>` is allowed. The generator must reject, before starting Xray: an empty value, `localhost`, IPv6 (`[::1]`), `0.0.0.0`, a LAN/WAN address, a unix socket (`/path`, `@name`) and an invalid port; the service list is exactly one `ObservatoryService`. No additional inbound, HTTP API, dokodemo-door or separate routing for `api` is created (№21 §4.2 items 1 and 9; REQ-168; scenarios 138–139).

**What is not visible.** `status` does not contain and cannot contain two different things: (1) the outbound selected for a stream and the balancer state, and (2) whether `fallbackTag` was applied — that is Xray internal state, not a service field (№20 §3.1, levels 2–4). Availability of individual outbounds, by contrast, is visible through the API and published as an observation. An Xray process error (S2) and the service state derived from confirmed signals (S1–S4, S6) do not depend on this and are published separately.

**Task 140 diagnostic correction (M-02).** The observation verdict reads the running configuration's balancer (`selector`, `strategy`, `fallbackTag`), so a manual override evaluates only the pinned outbound while `servers[]` keeps every observed server row and marks the effective members with `selected`. `cold_start=true` and `strategy` expose the strategy-specific startup window. `leastPing`/`leastLoad` derive fallback on cold start (`basis=cold_start`) and when no fresh or stale selected outbound is alive (`basis=no_alive_outbound`); `random`/`roundRobin` derive fallback only when all selected outbounds have a status, a fresh record exists and none is alive, because Xray treats unobserved candidates as alive. Missing candidates, stale-only data, an unreadable running configuration, or unreadable settings never produce a DIRECT/blackhole fallback claim. When the engine is down, `state=error`, `engine_down=true` and no fallback is derived. `source=derived` is always kept: actual selection is still not reported by Xray.

### 4.2 `vpnmanager.ipv6.status` — reserved: v2 reserve example (not returned in v1)

```json
{
  "wan_present": false,
  "sources": [],
  "guard_installed": true,
  "client_egress": "blocked",
  "state": "ABSENT",
  "counter": 0,
  "note": "The absence of a default route is not considered protection"
}
```

### 4.3 Error

```json
{
  "code": "VM_ERR_BUSY",
  "message": "Configuration apply is in progress",
  "details": {"op_id": "op_…", "phase": "TRIAL"},
  "retry_after": 15
}
```

### 4.4 `vpnmanager.devices.list`

The example in §3.6 is the contract. `discovery` always reflects the latest refresh and lists all four source names; `items[]` is ordered Online first then Offline as defined in §3.6. Dynamic fields (`hostname`, `ip`, `presence`, `section`, `deletable`, derived remaining time) are never persisted. `expires_at` is Unix ms UTC; the stored value in `devices.json` is an absolute RFC 3339 UTC timestamp.

---

## 5. Events

Event type: `vpnmanager.event`. This is the **type name** of a ubus event, not an object and not a method; listening is `ubus listen vpnmanager.event`, publishing is the ubus event send mechanism. `ubus subscribe` refers to subscribing to object notifications and does not describe listening to an event type. Envelope:

```json
{"seq": 1042, "ts": 1795344000123, "type": "state", "data": {"from": "ACTIVE", "to": "DEGRADED", "reason": "TRAFFIC_UNVERIFIED"}}
```

This example reflects the current U9 model. `TRAFFIC_UNVERIFIED` is the correct
reason under U9 semantics; `server_unreachable` belongs to the historical example
of the pre-U9 model and must not be restored as a current event reason.

| Type | When | Data |
|---|---|---|
| `state` | state/substate change | from, to, reason, signals_hash |
| `intent` | enable/disable | value, initiator |
| `config` | saved/applied/pending/invalid | revision, state |
| `servers` | server set, strategy or override change | strategy, mode, changed_ids |
| `devices` | persisted device creation/deletion/mode change/overlay enable/cancel/expiry/label change | action, mac, mode, temp_direct_state, expires_at? |
| `operation` | long-operation progress | op_id, phase, progress |
| `service.fallback_entered` / `service.fallback_left` | entering/leaving `FALLBACK_*` | `FALLBACK_DIRECT`/`FALLBACK_BLOCK`; published only as derived transitions (`source=derived`) with `observability.state=ok` (OQ-14 B) |
| `subscription.updated` / `subscription.failed` | update result | accepted, rejected |
| `strategy.changed` | strategy change | from, to |
| `override.set` / `override.preserved` / `override.reset` | manual selection | server_id, reason |
| `logrotate.completed` / `logrotate.failed` | rotation result | file, size |

**Not published:** `dns.*`, `blocklists.*`, `server.down`/`server.up`, the `log` event. There is no general user event feed; the `state`/`intent`/`config`/`operation` events are transient signals of the current status, not history.

Requirements: monotonic `seq`; events contain no secrets; on buffer overflow a local subscriber receives `resync_required` and re-reads `status`. Events are not delivered to the browser: LuCI uses polling (Q-9) and relies on `revision`/`seq` in the `status` response.

---

## 6. Single registry of objects, methods and rights

**This is the only source of truth for the API, ACL, contracts and UI.** A method absent from the table does not exist; the ACL cannot reference a method outside the table.

ACL groups: **read** — viewing and diagnostics; **control** — managing the VPN and data; **admin** — backup/restore and record deletion.

| Object | Method | read | control | admin |
|---|---|---|---|---|
| `vpnmanager` | `status` | yes | yes | yes |
| `vpnmanager` | `enable`, `disable`, `reload` | — | yes | — |
| `vpnmanager.config` | `get` | yes | yes | yes |
| `vpnmanager.config` | `set`, `apply`, `discard`, `validate` | — | yes | — |
| `vpnmanager.servers` | `list`, `get`, `get_strategy` | yes | yes | yes |
| `vpnmanager.servers` | `set_strategy`, `set_override` | — | yes | — |
| `vpnmanager.subscriptions` | `list`, `report`, `get_autoupdate` | yes | yes | yes |
| `vpnmanager.subscriptions` | `add`, `preview`, `confirm`, `cancel_preview`, `update`, `remove`, `reorder`, `set_autoupdate` | — | yes | — |
| `vpnmanager.profiles` | `list`, `get` | yes | yes | yes |
| `vpnmanager.profiles` | `save`, `remove`, `assign` | — | yes | — |
| `vpnmanager.devices` | `list` | yes | yes | yes |
| `vpnmanager.devices` | `rename`, `set_mode`, `enable_temp_direct`, `cancel_temp_direct` | — | yes | — |
| `vpnmanager.devices` | `delete` | — | — | yes |
| `vpnmanager.policy` | `status` | yes | yes | yes |
| `vpnmanager.policy` | `set_udp` | — | yes | — |
| `vpnmanager.maintenance` | `status` | yes | yes | yes |
| `vpnmanager.maintenance` | `enter`, `exit` | — | yes | — |
| `vpnmanager.audit` | `list` | yes | yes | yes |
| `vpnmanager.audit` | `undo` | — | yes | — |
| `vpnmanager.logs` | `list`, `tail`, `get_rotation` | yes | yes | yes |
| `vpnmanager.diagnostics` | `report`, `listeners` | yes | yes | yes |
| `vpnmanager.backup` | `list` | yes | yes | yes |
| `vpnmanager.backup` | `create`, `restore` | — | — | yes |
| `vpnmanager.operation` | `status` | yes | yes | yes |
| `vpnmanager.operation` | `cancel` | — | yes | — |

File `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json` (name is [П]).

The example below matches the §6 matrix: the read group contains all read methods, and the `control` and `admin` groups repeat the same ubus-read block, otherwise a session with management rights could not read the state (assignment decision №60, discrepancy I-5). `vpnmanager` and `vpnmanager.operation` are different ubus objects, so `operation.status` and `operation.cancel` are not part of the `vpnmanager` ACL object. No group has any UCI permissions: neither read nor write.

**Architectural contract (decision №62).** The VPN Manager application ACL grants access only to the application's own approved ubus API methods. Direct UCI permissions are not granted in the VPN Manager ACL: neither read nor write. The system UCI permissions of standard OpenWrt/LuCI applications are governed by separate ACLs and are not part of the VPN Manager rights matrix. The interface obtains the network state it needs through the application's own authorised read-only ubus methods. Adding any UCI package to the application ACL requires a separate owner architectural decision.

```json
{
  "luci-app-vpnmanager": {
    "description": "VPN Manager: state view and diagnostics",
    "read": {
      "ubus": {
        "vpnmanager": ["status"],
        "vpnmanager.operation": ["status"],
        "vpnmanager.config": ["get"],
        "vpnmanager.servers": ["list", "get", "get_strategy"],
        "vpnmanager.subscriptions": ["list", "report", "get_autoupdate"],
        "vpnmanager.profiles": ["list", "get"],
        "vpnmanager.devices": ["list"],
        "vpnmanager.policy": ["status"],
        "vpnmanager.maintenance": ["status"],
        "vpnmanager.audit": ["list"],
        "vpnmanager.logs": ["list", "tail", "get_rotation"],
        "vpnmanager.diagnostics": ["report", "listeners"],
        "vpnmanager.backup": ["list"],
        "luci": ["getTimezones"]
      }
    }
  },
  "luci-app-vpnmanager-control": {
    "description": "VPN Manager: VPN and data management",
    "read": {
      "ubus": {
        "vpnmanager": ["status"],
        "vpnmanager.operation": ["status"],
        "vpnmanager.config": ["get"],
        "vpnmanager.servers": ["list", "get", "get_strategy"],
        "vpnmanager.subscriptions": ["list", "report", "get_autoupdate"],
        "vpnmanager.profiles": ["list", "get"],
        "vpnmanager.devices": ["list"],
        "vpnmanager.policy": ["status"],
        "vpnmanager.maintenance": ["status"],
        "vpnmanager.audit": ["list"],
        "vpnmanager.logs": ["list", "tail", "get_rotation"],
        "vpnmanager.diagnostics": ["report", "listeners"],
        "vpnmanager.backup": ["list"],
        "luci": ["getTimezones"]
      }
    },
    "write": {
      "ubus": {
        "vpnmanager": ["enable", "disable", "reload"],
        "vpnmanager.config": ["set", "apply", "discard", "validate"],
        "vpnmanager.servers": ["set_strategy", "set_override"],
        "vpnmanager.subscriptions": ["add", "preview", "confirm", "cancel_preview", "update", "remove", "reorder", "set_autoupdate"],
        "vpnmanager.profiles": ["save", "remove", "assign"],
        "vpnmanager.devices": ["rename", "set_mode", "enable_temp_direct", "cancel_temp_direct"],
        "vpnmanager.policy": ["set_udp"],
        "vpnmanager.maintenance": ["enter", "exit"],
        "vpnmanager.audit": ["undo"],
        "vpnmanager.operation": ["cancel"]
      }
    }
  },
  "luci-app-vpnmanager-admin": {
    "description": "VPN Manager: backup, restore, record deletion",
    "read": {
      "ubus": {
        "vpnmanager": ["status"],
        "vpnmanager.operation": ["status"],
        "vpnmanager.config": ["get"],
        "vpnmanager.servers": ["list", "get", "get_strategy"],
        "vpnmanager.subscriptions": ["list", "report", "get_autoupdate"],
        "vpnmanager.profiles": ["list", "get"],
        "vpnmanager.devices": ["list"],
        "vpnmanager.policy": ["status"],
        "vpnmanager.maintenance": ["status"],
        "vpnmanager.audit": ["list"],
        "vpnmanager.logs": ["list", "tail", "get_rotation"],
        "vpnmanager.diagnostics": ["report", "listeners"],
        "vpnmanager.backup": ["list"],
        "luci": ["getTimezones"]
      }
    },
    "write": {
      "ubus": {
        "vpnmanager.backup": ["create", "restore"],
        "vpnmanager.devices": ["delete"]
      }
    }
  }
}
```

Rules:
1. Reading status does not grant the right to change. Read rights on `logs` include `list`/`tail`/`get_rotation`; `set_rotation` does not exist (O-2), so no group has rights to it. The read block of each group also grants only the native read-only `luci.getTimezones` method for router timezone display; it grants no UCI or file access.
2. Backup/restore and `devices.delete` are a separate admin group (the archive holds secrets; the device record and all its settings are deleted). Device rename, mode and Temporary DIRECT methods require the control group. The actual ACL JSON is not modified by the Phase 5 specification task; it must be updated during Phase 5 implementation and reconciled with this registry.
3. The daemon re-checks the right for every protected method against the `ubus` session; on missing permission, missing SID, rpcd error or timeout — `VM_ERR_FORBIDDEN`.
   The uhttpd/rpcd check applies to the HTTP path only and does not replace the daemon check: a local `ubus call` passes through neither uhttpd nor the rpcd ACL, and `ubusd` does not apply ACLs to uid 0. The daemon calls `session.access` with a 2 s deadline, without automatic retries and without caching the result. Contract and identity model — §9.1.
4. The ACL has no UCI permissions, neither read nor write: only the daemon changes configuration, and the UI obtains network information through the application's own read-only ubus methods (`vpnmanager.diagnostics.*`) — see the architectural contract above.
5. `diagnostics` is available to the read group but contains no secrets.
6. The ACL JSON has no duplicate object keys; each group declares an object once.
7. `vpnmanager.dns`, `vpnmanager.blocklists`, `vpnmanager.ipv6` are absent from the ACL.
8. The read blocks of `control` and `admin` repeat the ubus part of the read group: the right to change does not replace the right to read. The example structure matches the ACL from assignment №60 after correction №62 (commit `f9d0fac`), where no group has UCI permissions.
9. Direct UCI access in the application ACL is forbidden by the architectural contract (decision №62): neither read nor write, in no group. Adding a UCI package requires a separate owner decision.

---

## 7. Idempotency and operations

- `client_token` (UUID) is kept for 10 minutes; a repeat returns the same `op_id`.
- One mutating operation at a time; a second one gets `VM_ERR_BUSY` with `retry_after`.
- Operation phases are visible in `operation.status`; the UI is not blocked.
- `cancel` is allowed before `APPLY_POLICY`; afterwards only rollback on completion.
- After a daemon restart, a previous operation's `op_id` → `state:"interrupted"`, and the UI re-reads the status.

---

## 8. What requires verification

| Item | Status |
|---|---|
| Exact ACL syntax for nested ubus objects | the JSON structure and conformance to the §6 registry are verified (13 objects, 51 methods after Task 134, no discrepancies); actual ACL file loading at login — [Т], L-2 (№69 §17.5) |
| rpcd behaviour when the daemon is unavailable | **verified in W-11**: stopping rpcd → fail-closed refusal; the watchdog restored rpcd (№69 §17.3) |
| The 256 KB limit and `list` response sizes | [Т] |
| Subscribing to events from LuCI JS | [Т]; event delivery to the browser is not implemented (polling, Q-9) |
| Rights separation in a real LuCI session (including `logs.get_rotation`) | **PASSED within the W-11 scope** (12/12, 48 methods through `session.access`, №69 §17.4); Task 134 adds three methods (51 total) and host contract tests; verified through `session.grant`, a full login with the ACL file — [Т], L-2 |
| ACL syntax for the new `logs`/`maintenance`/`audit` objects | statically verified against `luci/acl.d/luci-app-vpnmanager.json`; login loading — [Т], L-2 |
| Subscription and server business handlers (`subscriptions.*`, `servers.list`, `servers.get`) | Implemented in Task 104 with host unit and API tests; end-to-end through real `ubusd` and rpcd, and every target check — [Т] |
| Logs handlers (`vpnmanager.logs.list/tail/get_rotation`) and LuCI Logs view | Implemented in Task 146 with host Go/API/ubus/race tests and LuCI integration tests; **PASS on AX3000T** for target API and real Chrome browser checks (16.12.2026, final `daf0d21` Test Build); corrective timezone conversion for `get_rotation.last_run` verified on AX3000T on 17.12.2026 (`19da809` Test Build, `analysis/146` §9); full rpcd login ACL remains W-11/L-2 scope (`analysis/146` §7) |
| Profile handlers (`profiles.list/get/save/remove/assign`) | Implemented in the Phase 4 `work` branch with host unit and API tests; restricted-profile and revision rules are checked in the daemon. Real `ubusd`/rpcd and every target check — [Т] (`analysis/105`) |
| Device handlers (`devices.list/rename/set_mode/enable_temp_direct/cancel_temp_direct/delete`) | **Specification only (Phase 5, 2026-12-20)**: contract in §3.6/§6 and `analysis/11` §7; not implemented; repository ACL file still contains the old method names until Phase 5 implementation updates it; all target tests pending (scenarios 213–219). The Phase 5 registry replaces two old device methods with six, so the full registry becomes 13 objects / 53 methods after implementation; the 51-method statements above describe the pre-Phase-5 implementation state, not the new device methods |
| `servers.get_strategy` / `set_strategy` / `set_override` and `vpnmanager.enable` / `disable` | Implemented in the Phase 4 `work` branch; `enable` builds, validates and publishes the configuration before starting the owned process. Target and real-provider checks — [Т] (`analysis/105`) |
| W-11: rpcd identity and ACL | **PASSED** — 12/12 criteria in a single run, 50 PASS / 0 FAIL / 0 ABORT (№69 §17.4); limitations L-1…L-5 remain |

---

## 9. Identity of the calling subject (spec §4, decision №9; OQ-11 closed 2026-11-24)

**Requirement:** the user name supplied by the browser must not be trusted. The mechanism must be documented, not implied.

**Owner decision (OQ-11, variant A; the current model is refined by implementation E3 and W-11):** identification is performed only by a valid rpcd SID in `ubus_rpc_session`; the Go daemon checks permissions itself; the JSON `user` field is not used for authorisation and must be ignored; no additional daemon token is introduced. UID/GID, `SO_PEERCRED`, `UBUS_ATTR_USER`/`UBUS_ATTR_GROUP` and `req.acl.*` are not a source of application-user authority. The original OQ-11 wording of 2026-11-24 mentioned the system UID; it is kept as history, but SID-only applies. The scheme below is the approved architecture; actual identity transport on the target firmware was verified in W-11: **PASSED**, 12/12 criteria (№69 §17.4). The verification does not extend guarantees to method business logic and does not cancel L-1…L-5.

| Level | What is checked | Trust source |
|---|---|---|
| rpcd | method right by ACL and ubus session | rpcd/ubus (not the browser) |
| ubus | SID and session validity; the `ubus` connection from rpcd | kernel/ubus |
| daemon | session presence and validity (SID) and right to the object and method via `session.access` | rpcd session (SID); see §9.1 |
| daemon | right to the specific object and operation | re-check inside the daemon |

**Rules:**
1. The only identity source is a valid SID in `ubus_rpc_session`; a SID is mandatory for HTTP calls and the local CLI — without a SID there are no root powers.
2. Any field such as `user`, `username`, `actor`, `uid` in the request body is **ignored** for authorisation; UID/GID and peer credentials likewise grant no authority. These fields may be used only as an audit hint and are always replaced by the actual subject.
3. Audit records the `actor` from the verified session, not from the request; the actor is determined through `session.get`, with a safe fallback `sid:<8>` when that is impossible.
4. A missing SID, session or permission → `VM_ERR_FORBIDDEN` without disclosing details.
5. There is no role model in v1 (spec §14): access only to admin/root subjects confirmed by rpcd; the root UID alone grants no rights; separation is by ACL groups.
6. **W-11 passed** (12/12, №69 §17.4): the identity mechanism is confirmed on the AX3000T, and the functional API implementation is no longer blocked by this window. If a later transport or authorisation change requires a different trust model, a silent switch to a weaker scheme is forbidden — a separate owner decision is required.
7. Transport and application errors are separated: a missing ubus object → `UBUS_STATUS_NOT_FOUND` (code 4); an existing object without the requested method → `UBUS_STATUS_METHOD_NOT_FOUND` (code 3). `VM_ERR_UNSUPPORTED` is an application error of an **existing** method that does not support the requested capability in v1; it does not replace system errors for a missing object or method. No stubs are created for objects not registered in v1 (`vpnmanager.ipv6.*`, `vpnmanager.dns.*`, `vpnmanager.blocklists.*`).

---

### 9.1. Check boundary, identity and the `session.access` contract

**Two independent check levels.** The HTTP path is served by uhttpd-mod-ubus: before calling the object it asks rpcd for `session.access` for the (object, function) pair and, on `access:false`, error or timeout, answers `-32002 Access denied`. That check applies **only** to the HTTP path: a local `ubus call` passes through neither uhttpd nor the rpcd ACL, and `ubusd_acl_check` returns "allow" for uid 0. The daemon must therefore re-check the right itself — for every protected method, regardless of what uhttpd already checked. The uhttpd check does not replace the daemon check, nor the reverse.

**Identity is the session only.** The only caller identifier is the SID in `ubus_rpc_session`, verified through `session.access`. **A SID is mandatory for the local CLI as well**: a call without a SID gets no automatic root powers. The process UID/GID and `UBUS_ATTR_USER`/`UBUS_ATTR_GROUP` characterise the `ubusd` client account (for uhttpd and the local CLI that is `root`), and the daemon connection's `SO_PEERCRED` points at `ubusd`; none of these values is the application user identity and none replaces the SID. The `user`, `username`, `actor`, `uid` and `req.acl.*` fields likewise do not substitute for identity. They are acceptable only for audit and diagnostics. The root UID/GID grants no powers, and the local origin of a call is not proof of rights. No root CLI bypass is introduced; the possibility of such a mode remains separate question Q-7 for a future explicit owner decision, and the current strict mode is preserved.

**`session.access` contract.** Request: `{ubus_rpc_session, scope: "ubus", object, function}`; `scope` is passed explicitly even though rpcd defaults to `ubus`. Response: `{access: bool}`. No SID — status 2; unknown or expired SID — status 4; a missing `access` field is not permission. Any outcome other than `access:true` is a `VM_ERR_FORBIDDEN` refusal; the check runs with a 2 s deadline, without automatic retries, before any side effects and without caching the result (revoking rights must take effect immediately).

**Timeouts.** 2 s — the `session.access` call from the daemon, for the whole check; a longer parent context does not raise that limit (corrected in №69, commit `e033311`). The uhttpd check uses `script_timeout × 500` ms (30 000 ms at the standard `script_timeout=60`) and treats expiry as access denied; that is a separate level and the 2 s deadline does not apply to it. There are no retries and no result caching. `session.access` extends the login session lifetime (`rpc_session_get` → `rpc_touch_session`), but not that of sessions with the default `timeout 0`.

**The numbered W-11 checklist** of 12 checks is in `analysis/60-w11-acl-preparation-report.md` §9 and is derived from this section and the §6 matrix; references to "spec §9" mean №60 §9 specifically. The execution result is in `analysis/69-w11-device-validation-report.md` §17.4: **12 PASS, 0 FAIL, 0 BLOCKED**. Terminology: the application has no user role system; the technical rpcd permission groups `read`/`control`/`admin` exist.

---

## 10. U9 constraints affecting the contract

1. **Manual override and subscription update.** A successful update preserves the override if the selected server is found in the new set by exact match of the normalised connection configuration (№13 §3). If the server is gone, `mode` becomes `auto` and `override.reset` is published. When preserved, `srv_id` is rebound to the new record and `override.preserved` is published.
2. **Auto-update.** The first scheduled run follows the selected interval; an immediate first request is not approved. Manual update is always available.
3. **Logs.** There is no manual clearing, deletion or threshold change: the threshold is fixed — 1 MB for each of the three files (O-2), `get_rotation` only reads, `set_rotation` is absent. Rotation is started by standard `logrotate`, not by an API call.
4. **No own server health.** The API does not expose `health`, failure counters, priorities or `last_working_server`.
5. **No general event journal.** `diagnostics` has no `tail`; the settings audit is a separate entity.
