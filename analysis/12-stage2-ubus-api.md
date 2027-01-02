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
| ~~`P6_BROWSER_CANARY_REQUIRED`~~ | **Removed by Task 223/224 (historical):** browser-only Apply refusal is superseded by revised S-2 `READY_LOCAL` and the unified P0–P8 Apply contract; never returned | — |
| `VM_ERR_TIMEOUT` | phase deadline exceeded | 504 |
| `VM_ERR_STORAGE` | read/write error | 500 |
| `VM_ERR_NO_SPACE` | no space | 507 |
| `VM_ERR_DEVICE_LIMIT` | device record limit (256) reached; new record refused, existing records preserved | 409 |
| ~~`VM_ERR_CLOCK_UNTRUSTED`~~ | **removed with Temporary DIRECT (D-21, 2026-12-21)**; historical row only, never returned | — |
| `VM_ERR_ROLLED_BACK` | operation cancelled by rollback | 409 |
| `VM_ERR_INTERNAL` | internal error | 500 |

---

## 2. Objects

| Object | Purpose | Mutates |
|---|---|---|
| `vpnmanager` | state, enable/disable | yes |
| `vpnmanager.config` | settings, saving, apply, explicit transaction recovery | yes |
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

**Not registered until Phase 7:** `vpnmanager.dns` (DNS Manager is approved for Phase 7; until then DNS is standard OpenWrt DNS and no DNS management API is exposed). `vpnmanager.blocklists` remains excluded from v1. The names are not reused with different semantics; until Phase 7, calling any former DNS method returns `VM_ERR_UNSUPPORTED`. Exact Phase 7 method names, states and ACL groups are to be specified during Phase 7 and are recorded as open questions in `analysis/21`; no retired API methods are reactivated merely because they existed in an earlier draft.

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

**S-3 candidate configuration model (owner decision in `analysis/14` §15; implemented in Task 219 and corrected in Task 220 and Task 221, 2026-12-29).** `settings.json` remains the confirmed/working canonical document. The editable candidate is persisted separately in `/etc/vpnmanager/settings.candidate.json` and has its own revision. Candidate and confirmed-baseline revisions and comparison use the canonical editable-settings projection excluding runtime-only `Intent`; `Enable`/`Disable` do not change the candidate revision or invalidate a valid confirmed marker, and a stale candidate `Intent` is never authoritative. Runtime/applied state is observed separately; `config.get` never presents candidate state as applied or confirmed.

| Method | Request | Response |
|---|---|---|
| `get` | `{}` | `{revision, settings, config_state, candidate_revision, candidate_state, confirmed_state, confirmed_revision, runtime:{process_running, application_state, applied_revision}}` |
| `set` | `{patch, expected_revision, client_token?}` | `{revision, candidate_revision, config_state, candidate_state, confirmed_state, confirmed_revision}` — edits the candidate only |
| `validate` | `{settings?}` | `{valid, errors[]}` — validates without writing |
| `apply` | `{expected_revision, client_token?}` | compares `expected_revision` with the current candidate revision (`VM_ERR_CONFLICT` on mismatch), then runs the same Core-serialized P0–P8 `txn.Manager` transaction for LuCI/ubus/CLI; returns operation identity and terminal result (including P2 PASS/FAIL/SKIPPED, P6 `READY_LOCAL` local-only readiness, rollback/recovery state). Success is reported only after a durable Commit; failure preserves the candidate and never publishes a marker |
| `discard` | `{expected_revision}` | `{revision, candidate_revision, config_state, candidate_state, confirmed_state, confirmed_revision}` — restores the candidate from the confirmed baseline only when that baseline exists; no baseline returns `VM_ERR_CONFLICT` |
| `recover` | `{}` | admin-only explicit transaction recovery: `{recovered, state, outcome?, reason?, attempt?}` after S-5 recovery, Core resume when startup was gated, and post-start runtime reconciliation; errors preserve journal/diagnostics |

**Field semantics.** `revision` and `candidate_revision` are the candidate editable-settings revision (FNV hash of the canonical editable-settings projection, all settings fields except runtime-only `Intent`; the same function as the confirmed-baseline revision). `settings` is the safe candidate settings view (no secrets; the same allowlist fields as before); its `intent` is the current confirmed runtime intent, and a legacy or stale `Intent` in the candidate file is never returned as authoritative. `Enable`/`Disable` change runtime intent in `settings.json` without changing `revision`, `candidate_revision`, a valid confirmed marker or `candidate_state`. `config_state` equals `candidate_state` for compatibility with the earlier field name. `candidate_state` is `modified` or `unchanged` only when `confirmed_state` is `confirmed`; otherwise it is `unknown`. `confirmed_state` is `confirmed` only when a valid `settings.confirmed.json` marker exists whose revision equals the current `settings.json` revision; corrupt, unsupported, missing or mismatched markers yield `unknown`, never `confirmed`. `confirmed_revision` is the marker revision when confirmed, otherwise `null`. `runtime` reports observed runtime state only: `process_running`, `application_state` (`applied`, `pending_reconnect`, `unknown`, etc.) and `applied_revision` when known, otherwise `null`. A missing candidate file is read as the effective candidate equal to the confirmed settings without writing; bootstrap creates the candidate file from existing settings without ever creating a confirmed marker.

**Mutation rules.** `config.set` validates the patch, requires `expected_revision` equal to the current candidate revision (stale or concurrent conflicts return `VM_ERR_CONFLICT`; serialization is under the shared per-root candidate owner), writes only the candidate atomically through Storage (bounded to 1 MiB; deterministic JSON), and never changes confirmed settings, runtime Xray, applied policy, last-good, rollback state or enable/disable intent. The candidate owner holds a blocking exclusive OS `flock(2)` on the dedicated stable-inode `<persistent-root>/settings.candidate.lock` for the complete read-modify-write, shared by the daemon, the one-shot `-autoupdate` process and bootstrap; the critical section contains only bounded local file work and never a subscription download or other network work. Lock acquisition failures return an explicit `VM_ERR_STORAGE` or `VM_ERR_FORBIDDEN` and never skip a mutation. Other user-editable writers (`SetStrategy`, `SetOverride`, subscription manual-selection reconciliation on update/remove, `SetAutoUpdate`) use the same candidate owner and never write `settings.json`; candidate writes and discard cannot change runtime intent, and approved runtime-only `Enable`/`Disable` intent writes remain separate and do not apply the candidate. `config.discard` requires `expected_revision` equal to the current candidate revision; when a valid confirmed baseline exists it restores the candidate to that baseline (if already equal, it is a no-op), preserving the current confirmed runtime intent; when no confirmed baseline exists it fails explicitly with `VM_ERR_CONFLICT` and leaves the candidate unchanged; never changes runtime Xray, policy, last-good, rollback state or intent. A failed discard preserves the candidate; a post-publication durability failure is reported as `VM_ERR_STORAGE` with the visible candidate state as the documented Storage outcome.

**Apply and Commit boundary (Task 223 unified Apply; Task 224 audit corrections).** LuCI, ubus and CLI `config.apply` all enter the same Core-serialized `SubmitOperation("vpnmanager.config.apply")` → Transaction Manager P0–P8 workflow; no entry point bypasses validation, P6, Commit or rollback. The obsolete browser-only Apply restriction and `P6_BROWSER_CANARY_REQUIRED` are removed. `apply` validates `expected_revision` against the current candidate revision (`VM_ERR_CONFLICT` on mismatch) and returns `{op_id}`; the operation reports terminal Commit or rollback with transaction diagnostics, P2 PASS/FAIL/SKIPPED, P6 `READY_LOCAL` local-only readiness and S-5 recovery state. Success is reported only after a durable Commit; failure preserves the candidate and never publishes a marker. Runtime Intent is never forced to enabled: P0 resolves the authoritative confirmed Intent, preserves it through Commit/rollback/recovery, and refuses Apply deterministically with `VM_ERR_INVALID_STATE` before journal/Xray/policy side effects when confirmed runtime Intent is disabled; the candidate remains intact. `apply` with malformed or missing `expected_revision` returns `VM_ERR_INVALID_ARGUMENT` and makes no change. P6 is local readiness only and never proves VPN egress.

**Explicit transaction recovery (`config.recover`, Task 224).** `vpnmanager.config.recover` is admin-only (not granted to read or control groups). It retries S-5 recovery (`Recover`), resumes Core with `RetryStart` when an unresolved recovery failure left the daemon in diagnostic mode, and then validates actual runtime state with `ReconcileRuntime`. After a post-start reconciliation failure, `RetryStart` retries only startup finalization against the already-started component set and publishes readiness only after reconciliation succeeds; no component is started again and component ownership/policy is retained. Management-plane API/ubus access remains available while recovery is unresolved. A failed recovery returns an error and preserves the journal, attempt count, degraded Core state and diagnostics; no automatic retry loop is added.

**Ambiguous persistence and policy reconciliation (Task M-05-Correction, C-01; superseded for candidate writes).** The earlier rule that a UDP-allowlist `config.set` is policy-dependent and reconciled immediately applies only to the retained confirmed-configuration write seam (`SaveConfig`, used by C-01 tests and the future Commit/confirmed-write path). Under S-3, `config.set` edits the persistent candidate only and performs **no Policy Manager call**, no reapply and no policy rollback; the C-01 synchronization fields in `vpnmanager.policy.status`/`vpnmanager.status.policy` are unchanged for confirmed-write, device-mode and device-delete mutations. `devices.set_mode` and `devices.delete` keep the C-01 reconciliation rules unchanged. D-56 connection-affinity semantics remain unchanged.

### 3.3 `vpnmanager.servers`

| Method | Request | Response |
|---|---|---|
| `list` | `{subscription_id?, offset?, limit?}` | `{total, items[]}` (no secrets) |
| `get` | `{id}` | `{server}`; availability is reported by Observatory, the application does not store it |
| `get_strategy` | `{}` | `{strategy, mode, override_server_id?}` |
| `set_strategy` | `{strategy, client_token?}` | `{op_id}` |
| `set_override` | `{server_id?, client_token?}` | `{op_id}`; without `server_id` — return to `auto` |

`strategy`: `random` (default) | `roundRobin` | `leastPing` | `leastLoad`. An unsupported Xray version → `VM_ERR_UNSUPPORTED`.
`mode`: `auto` | `manual`. **Task 188 correction (D-46/D-47):** `auto` is exact native Xray Balancer/strategy selection using native Observatory observations; there is no manager controller, threshold, timer or persistent manual preference, and `random`/`roundRobin` are not described as one persistent active server. `manual` stores a persistent preferred server `P` (exactly as before); the only source-confirmed runtime operations are setting the override to `P`, confirming it via `GetBalancerInfo`, and clearing it with `OverrideBalancerTarget(target="")` (for return to `auto`, deletion/removal, or explicit user action). The Task 187 temporary-backup/return-after-three-five-minute-checks/automatic-cleanup lifecycle is superseded. **CLOSED owner decision D-47 (owner-approved Option B, Task 192):** manual mode is a sticky runtime override set and cleared by explicit user action, cleaned on server removal, subscription change, config apply and Xray restart; documented limitation: an unavailable forced target can bypass `fallbackTag` until cleared. Automatic manual backup/return and unavailable-override cleanup are not provided in v1 (post-v1 TODO); Option A (manager-side cleanup/backup/return controller using raw Observatory observations) is superseded/not selected because D-46 forbids a custom controller. P6-01 remains closed by D-34; existing method names/fields remain; no new ubus method is added. Preference preservation across a subscription update remains per §10 and №13 §3; deletion/no-server behavior follows D-37.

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

**Long operation (Task 104 audit correction).** `update` follows the general rule of §1: it returns `{op_id}` and does not wait for the download. The state, phase and percentage are published by `vpnmanager.operation.status` with `type = "subscriptions.update"`; the import report of a finished update is read through `subscriptions.report`. A second `update` while one runs is refused with `VM_ERR_BUSY`, and a repeat with the same `client_token` returns the running `op_id` instead of creating a second operation. The scheduled path is separate from this method: the standard `crond` line runs `/usr/bin/vpnmand -autoupdate` with the daemon's exact configured `-config` path and the resolved `-lock-dir` and `-log-dir` overrides as shell-quoted arguments (Task 222), which executes the same download, validation and replacement code once in a separate process. No second scheduler and no retry loop exist. The one-shot process and the daemon share a `flock` on `<lock-dir>/subscriptions.lock` and the per-root candidate `flock` on `<persistent-root>/settings.candidate.lock`, because they resolve the same persistent root. Arguments are POSIX-shell single-quoted; bytes that are special to crontab parsers (`%` and `#`) are emitted through `printf` command substitution so the line works with BusyBox 1.37.0 crond (target OpenWrt 25.12.6) and with standard crontabs.

**Auto-update schedule (REQ-134, Task 104 audit correction).** The daemon keeps exactly one marked line in `/etc/crontabs/root` and preserves every other line. When auto-update is enabled or its interval changes, the entry is anchored to the enable minute plus one interval: the minute field is that minute and the hour field is the anchor hour plus each interval step, taken modulo 24. The first scheduled execution is therefore one interval after enabling, and the following executions repeat that interval; no run occurs when auto-update is enabled or its interval changed. A daemon restart or a reboot reuses the persisted anchor, so the schedule does not move and no immediate run appears. The anchor is stored in `subscriptions.json` (document 13 §3) and `get_autoupdate.next_run` is computed from the same schedule as the crontab entry. `crond` matches whole minutes only, so the first run can be up to 59 seconds earlier than the exact interval; it can never be earlier than that minute.

### 3.5 `vpnmanager.profiles`

| Method | Request | Response |
|---|---|---|
| `list` | `{}` | `{items[], assignments[]}` |
| `get` | `{id}` | `{profile}` |
| `save` | `{profile, expected_revision?, client_token?}` | `{id, revision}` |
| `remove` | `{id, confirm:true}` | `{ok}` |
| `assign` | `{server_id, profile_id}` | `{ok}` |
| `preview_import` | `{format:"happ", profile: <HAPP object>, name?}` | `{candidate_profile, report}`; non-mutating, no raw JSON persisted (Phase 6 contract) |
| `preview` | `{profile}` | `{valid, config, config_sha256, xray_version, validation{valid, tool, version, command, result, binary_version}}`; non-mutating (Task 266) |

**Task 266 generated configuration preview.** `vpnmanager.profiles.preview`
accepts the current Builder profile contents, including unsaved edits: it
passes the supplied `profile` object through the same normalized-profile parser
and validation rules as `save` and never reads stale saved data in place of the
supplied contents. The engine compiles the profile through the same compiler
path and current inputs as transactional Apply (`PrepareCandidate`), then
verifies the pinned Xray binary identity/version `v26.11.9` and validates the
exact generated unredacted bytes with `xray run -test -config` (temporary file
mode `0600`, removed on success and failure; no Xray process is started and no
listener is opened). The response returns a display-only redacted configuration
plus explicit validation metadata; credentials, UUIDs, server addresses, keys
and header values are replaced with `[REDACTED]` only in the returned copy.
`preview` is non-mutating on success and failure: it does not save a profile or
revision, change active profile or assignments, write candidate/confirmed/
last-known-good/runtime configuration, start a transaction, start/stop/restart/
reload Xray, change Policy Manager/nftables/routing/firewall/DNS/conntrack/UCI,
download/register/replace/delete GeoData, or update subscriptions. Errors are
structured with distinct causes for invalid profile/rule (`VM_ERR_VALIDATION`/
`VM_ERR_INVALID_ARGUMENT`), unavailable GeoData (`VM_ERR_NOT_FOUND`,
`geodata unavailable`), missing/wrong Xray binary (`VM_ERR_NOT_FOUND`/
`VM_ERR_INVALID_STATE`, `xray binary`/`version mismatch`), genuine Xray
rejection (`VM_ERR_VALIDATION`, `run -test rejected`) and internal/API errors.
`preview` is a read ACL method in all three groups.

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
Geodata distribution and update management are not part of this API or Phase 4. **Task 187 (Phase 6 contract, not implemented):** the normalized profile/rule model (D-39) uses modes Global Proxy, Global Direct and Selective; ordered rules with IDs and actions DIRECT/PROXY/BLOCK; AND across condition types, OR within values, first match, explicit default/catch-all; no keyword/regexp/nested/NOT/scripts/process/device-identity matching; v1 profiles migrate deterministically. `profiles.preview_import` accepts HAPP JSON as an approved input/reference format (D-40), returns a normalized candidate and a report classifying imported, ignored, unsupported and attention-requiring fields and semantic differences; DNS/FakeDNS/UseChunkFiles are not applied in Phase 6, unknown fields/RouteOrder tokens are reported/rejected, and raw HAPP is never persisted. Mihomo/sing-box are rejected and permanently excluded (D-41). Geodata files are expected at `/usr/share/xray/geoip.dat` and `/usr/share/xray/geosite.dat`; Xray's native updater (configured by Xray Manager, D-43/D-44) owns download/replace/reload. Status exposes only observable geodata facts (`geodata`: configured schedule/URLs, file presence/size/mtime, sanitized observed errors) and never claims native update success or last-result not reported by Xray. No VPN Manager downloader/updater/cron/conversion exists.

### 3.6 `vpnmanager.devices`

Canonical device contract is `analysis/11` §7. All methods are synchronous (no `op_id`); each mutation validates before any change, writes through Storage atomically, updates Device Manager state and only then responds. Unknown fields, missing required fields and wrong types are rejected with `VM_ERR_INVALID_ARGUMENT`; input is strictly validated by the daemon; LuCI validation is not a security boundary. One Device Manager mutation runs at a time under the manager mutex. Rename and set_mode are naturally idempotent: repeating the same value is a successful no-op with no write or audit entry. Delete requires a known MAC and an explicit confirmation.

**Task M-05 connection-affinity behavior (D-56).** A changed `set_mode` on an active VPN policy synchronously reconciles the Policy Manager generation before success is returned: new connections use the new device mode immediately; existing connections retain their prior `DIRECT`/`PROXY`/`BLOCK` class until termination/expiry. If policy reconciliation fails, the previous applied policy remains and the previous device mode is restored; the call returns the policy error, not success. An idempotent no-op does not trigger reconciliation. The Devices UI shows the approved D-56 warning (Russian localization) in a confirmation dialog before calling `set_mode` on a changed mode; cancelling sends no request. The Overview enable/disable controls show the same warning before confirmation. No conntrack deletion, flush, Xray restart or reboot is triggered by `set_mode` or UDP-policy reconciliation. A routing-policy/profile Apply (Task 262 revised D-56) performs one controlled full Xray process restart through the existing transaction lifecycle: P1 validates the complete candidate before disruption, one restart follows, readiness is verified before success is published, established connections may be interrupted, new connections after successful Apply use the new policy, and failure/rollback remains fail-closed for PROXY traffic with no implicit DIRECT fallback.

**Task M-05-Correction device reconciliation behavior (C-01).** `set_mode` and offline `delete` are policy-dependent mutations and use authoritative readback (`Resolve`) after success or ambiguous persistence errors. A post-publication `set_mode` error reconciles the actual persisted assignment and still returns the original error; a pre-publication error with unchanged readback creates no generation. A failed `set_mode` reconciliation restores the previous mode only if the current persisted record still has the failed mode (compare-before-restore), then verifies both persisted and applied policy; a newer mutation is never overwritten and failed/unverifiable rollback is exposed as mismatch/recovery-required. Deleting an offline Always DIRECT device reconciles the actual remaining Always DIRECT set, including when delete returned an error after publication; a deleted device record is never automatically restored and a failed reconciliation leaves recovery-required status. Readback failure is unknown/recovery-required. Repeating `set_mode` for an already persisted mode repairs an active unsynchronized policy without daemon restart; inactive policy remains a distinct normal state. `set_mode`, `delete` and UDP `config.set` share one narrow mutation lock in the daemon so readback/reapply/rollback/verification do not interleave.

| Method | Request | Response | Permission group |
|---|---|---|---|
| `list` | `{}` | `{discovery, items[], permissions}` | read, control, admin |
| `rename` | `{mac, label}` | `{item}` | control |
| `set_mode` | `{mac, mode:"follow"\|"always_direct"}` | `{item}` | control |
| `delete` | `{mac, confirm:true}` | `{ok:true}` | admin |

**Removed methods and fields (D-17/D-19/D-21):** `enable_temp_direct`, `cancel_temp_direct`, `merge`, `forget`, `set_mode` with `default` mode, and any group or device-profile assignment method. `temp_direct`, `expires_at`, Temporary DIRECT state and `VM_ERR_CLOCK_UNTRUSTED` are removed completely from v1/Phase 5. Removed names are absent from the registry and ACL and are not reused with different semantics.

**`list` response.**
```json
{
  "discovery": {
    "state": "complete",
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
  "permissions": {"control": true, "admin": false},
  "items": [
    {
      "mac": "aa:bb:cc:dd:ee:ff",
      "label": "TV",
      "display_name": "TV",
      "hostname": "tv.lan",
      "ip": "192.168.1.20",
      "mode": "follow",
      "presence": "online",
      "section": "online",
      "deletable": false
    }
  ]
}
```

`discovery.state`: `complete` when every installed source is `ok`; `limited` when only an optional source is `not_installed`; `degraded` when any source is `unavailable` (or LAN scope is unavailable). Source status values: `ok`, `unavailable`, `not_installed` (only `bridge_fdb`). `reason` is a sanitized code such as `read_failed`, `exec_failed`, `timeout`, `parse_error`, `lan_scope_unavailable`, `optional_tool_absent`; it never contains raw stderr, paths from untrusted input or secrets. `bridge_fdb` is optional; its `not_installed` status does not prevent normal offline classification. Any `unavailable` source makes devices without fresh positive evidence `presence="unknown"`, not `offline`. A dynamic bridge FDB entry is supporting/recent-activity evidence only and never establishes online presence.

`items[]` ordering: Online section first, then Offline; within Online by `display_name` case-insensitively then MAC ascending; within Offline, `offline` items before `unknown` items, then the same name/MAC order. `section` is `online` for `presence=online`, otherwise `offline`; `presence` distinguishes `offline` from `unknown`. `display_name` = label, else current DHCP hostname, else MAC. `ip` is IPv4 or null; `hostname` is string or null. `deletable` is true only for `presence="offline"`. `permissions` is derived from the current session's existing ACL rights for control/admin methods and is used only to hide unavailable controls; the dispatcher remains authoritative. When `limit_reached=true`, a new MAC was not registered, `limit_error="VM_ERR_DEVICE_LIMIT"`, a user-visible warning is required and existing records are untouched; the page remains usable.

**`rename`.** `mac` normalized by the daemon; `label` trimmed, UTF-8, maximum 64 bytes, empty string clears the label; control characters rejected with `VM_ERR_VALIDATION`. Missing/wrong-typed fields or invalid MAC → `VM_ERR_INVALID_ARGUMENT`; unknown MAC → `VM_ERR_NOT_FOUND`. It preserves the MAC and permanent mode. An unchanged label is an idempotent no-op with no audit entry; otherwise one atomic write and audit entry (`field="label"`). Response `item` reflects current discovery data.

**`set_mode`.** `mode` must be exactly `follow` or `always_direct`; any other value (including `default`) → `VM_ERR_INVALID_ARGUMENT`. Setting the same mode is an idempotent no-op with no write or audit entry. Otherwise one atomic write and audit entry record the old/new permanent mode. A failure leaves the old mode untouched.

**`delete`.** Requires `confirm:true`; missing/false → `VM_ERR_INVALID_ARGUMENT`. Allowed only when `presence="offline"`; online or unknown → `VM_ERR_CONFLICT` with a message that only confirmed-offline devices can be deleted. Removes the complete record (MAC ID, label, permanent mode) in one atomic write and records an audit entry. The deleted settings are not retained in any hidden assignment; a later observation of the same MAC creates a new default record (`label=""`, `mode="follow"`). Requires the admin ACL group. Response `{ok:true}` after commit.

**Errors common to methods:** `VM_ERR_FORBIDDEN` (missing/invalid SID, failed `session.access`, insufficient ACL), `VM_ERR_INVALID_ARGUMENT` (schema/MAC/enum/confirm), `VM_ERR_VALIDATION` (label content/length), `VM_ERR_NOT_FOUND` (unknown MAC), `VM_ERR_CONFLICT` (delete non-offline), `VM_ERR_STORAGE` (read/write/migration/audit failure; a failed write before publication leaves the previous file unchanged, while a directory-sync failure after publication is reported as published with unconfirmed durability and, for audit failure, states the actual restore outcome per `analysis/11` §7.9), `VM_ERR_DEVICE_LIMIT` (registration beyond the 256 limit in list discovery). Errors use the standard `{code, message, details?, retry_after?}` object. Invalid requests never partly modify persistent data; cross-file atomicity between `devices.json` and `audit.jsonl` is not claimed.

**Persistence and audit.** See `analysis/11` §7.7–§7.9 and `analysis/13` §4.4/§9. Persistent writes occur only for actual persistent changes; dynamic refresh writes nothing. No device event stream is introduced. Existing settings audit records the verified SID actor and `luci`/`api` source; entries contain only device MAC/ID and old/new setting values, with no IP/hostname/source data or secrets. `VM_ERR_STORAGE` messages distinguish a write that did not happen, a published write with unconfirmed durability and each rollback outcome; they never report a failed rollback as successful.

### 3.7 `vpnmanager.dns` — **approved for Phase 7 (U9 DNS exclusion superseded)**

No methods are registered until Phase 7. DNS Manager is approved for v1 as Phase 7, after Phase 6 Routing & Policy Manager. Until Phase 7, DNS is standard OpenWrt DNS and the application provides no DNS management API, does not switch upstreams, does not expose DNS state and does not perform DNS filtering; calling any former method returns `VM_ERR_UNSUPPORTED`.

**Phase 7 contract (to be specified during Phase 7).** DNS Manager will expose an ACL-protected API for DNS policy, DNS configuration and DNS runtime health/diagnostics, with unauthorized callers unable to access or mutate DNS settings. Exact method names, request/response fields, operational states and ACL groups are not invented here; they are recorded as open questions in `analysis/21` and must be closed during Phase 7. No retired DNS API methods are reactivated merely because they existed in an earlier draft. DNS Manager uses the Policy Manager interface for any firewall rule it needs and does not write nftables/fwmark/`ip rule`/routing tables directly.

### 3.8 `vpnmanager.policy`

| Method | Request | Response |
|---|---|---|
| `status` | `{}` | Read-only additive policy status: existing fields `present`, `table`, `rules`, `mismatch`, `owned`, `generation`, `expected_generation`, `mode`, `reason`, `listener_ready`, `emergency`, `details`; plus `backend_mismatch`, `desired_applied_mismatch`, `synchronized`, `sync_state`, `recovery_required`, `reconcile_error`, `desired_policy`, `applied_policy` |
| `set_udp` | `{allowlist: [ {port \| from, to} ]}` | `{op_id}` |
| `remove` | `{}` | `{ok}` — explicit administrative recovery: removes only positively owned project resources. AccessAdmin only. Refused before backend side effects when the intent resolver is missing or errors, VPN intent is enabled, or an active policy is present. Never silently removes protective policy |

The only UDP parameter is `allowlist`. There are no `proxy`/`block`/`direct` modes: UDP outside the allowlist goes DIRECT and is not blocked; Always DIRECT outranks the allowlist. An empty list means all UDP goes DIRECT.

**Task 200 notes.** The real Policy Manager backend/coordinator runs inside the daemon lifecycle; policy status is read-only and is available through `vpnmanager.policy.status` and `vpnmanager.status`, while explicit administrative recovery uses `vpnmanager.policy.remove` (Task 208). `vpnmanager.status` also carries the additive `flow_offload` diagnostic. `vpnmanager.status.flow_offload` is `{software, hardware, warning, detail?}` from the same `policy.FlowOffload` capability result used by Apply: each state is `disabled`, `enabled` or `unknown`; an unknown/missing/failed probe is `unknown` and `warning=true` (never shown as disabled). The Dashboard must not change UCI; Apply refusal is enforced server-side in Policy Manager even if the UI is bypassed or stale. TPROXY preserves the original destination IP/port; it does not rewrite it. Target readiness/fw4 verification is reported in `analysis/206`.

**Task M-05-Correction status note (C-01).** Policy status is read-only and is exposed through `vpnmanager.policy.status` and `vpnmanager.status.policy`. Additive fields: `desired_policy` is the canonical persisted policy-input projection (`always_direct` sorted/lowercased/deduplicated MACs, `udp_allowlist` sorted/merged ranges; no unrelated device data or secrets); `applied_policy` is derived from the actual applied plan/generation, never copied from desired settings; `synchronized=true` only when desired and applied projections are confirmed equal with no backend/kernel mismatch, emergency or unresolved reconciliation error; `sync_state` is `inactive`, `synchronized`, `mismatch` or `unknown`; `mismatch=true` for desired/applied divergence or unknown desired state; `backend_mismatch` and `desired_applied_mismatch` keep kernel drift distinct from input divergence; `recovery_required=true` for mismatch/unknown/emergency or failed/superseded/unverifiable rollback; `reconcile_error` is a sanitized latest unresolved reconciliation error (no secrets/paths beyond the sanitized message). Successful verified reconciliation clears obsolete diagnostics. `Health` is not `OK` while `recovery_required=true`, `mismatch=true`, `sync_state` is `unknown` or `mismatch`, or policy status cannot be read; an ordinary inactive policy with no mismatch stays healthy. Existing fields and consumers remain backward-compatible; no new ubus object or separate status subsystem is added.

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
| `status` | `{op_id}` | `{op_id, type, phase, state, progress, error?, transaction?, p2?, p6?, rollback?, commit?, recovery?}` — transaction diagnostics expose phase results, P2 reason (`NO_RUNNING_MANAGED_XRAY` for initial `SKIPPED`), P6 `READY_LOCAL` local-only statement/identity/policy generation, rollback error, commit identity/snapshot and S-5 recovery attempt outcome |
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

Task 200 adds `flow_offload` to `vpnmanager.status` (see §3.8). Rule: `ACTIVE` is impossible while any required signal has `fresh:false`. There is no persisted custom "server health" signal: raw availability is reported by Observatory. Phase 6 adds additive diagnostics (no new ubus method) that keep separate: `desired_policy_generation`, `applied_policy_generation`, `policy_reason`, `applied_policy_state`, `listener_ready`, `policy_mismatch`, `selected_route_class` (`DIRECT`/`PROXY` from Policy Manager `Decide`), `derived_fallback` (`none`/`direct`/`block`/`policy_emergency`), `engine_state`, `wan_state`, raw vs derived server availability, and selection state (`preferred_server_id`, `runtime_override_server_id` confirmed via `GetBalancerInfo`, `native_fallback_expected` derived; no claim of the actual connection outbound). Phase 6 also exposes `geodata` observability: configured `cron`, configured asset URLs/files, file presence/size/mtime, and sanitized observed Xray errors; Xray's native updater has no status API, so no last-update success/result is fabricated. Running Xray alone does not make `active=true`; a failed policy apply never reports success; a failed rollback reports `DEGRADED/POLICY_EMERGENCY` with a critical policy error and never silently transitions to DIRECT (D-22/D-23/D-28, REQ-212, D-43/D-44). The Phase 6→7 contract is an internal Policy Manager Go interface, not a new ubus object/method: `Decide(Context="dns")` returns the already-computed class/reason/generation and DNS interception uses `RequestInterception`; no DNS API is added in Phase 6 (D-32). Task M-05-Correction adds `vpnmanager.status.policy` synchronization fields (`desired_policy`, `applied_policy`, `synchronized`, `sync_state`, `recovery_required`, `reconcile_error`, `backend_mismatch`, `desired_applied_mismatch`). `Health` fails when policy synchronization is unknown or mismatch/recovery is required; inactive policy with no mismatch remains healthy. The fields are additive and preserve existing `status`/`vpnmanager.policy.status` compatibility.

**Observability (OQ-14, variant B — approved 2026-11-27; D-34 adds RoutingService).** The outbound data source is the local gRPC `ObservatoryService.GetOutboundStatus`; approved selection coordination uses `RoutingService.GetBalancerInfo`/`OverrideBalancerTarget` only (literal `127.0.0.1:<port>`; `api.services` contains exactly `ObservatoryService` and `RoutingService`; `metrics`/`/debug/vars` are not used). Registering `RoutingService` exposes all its methods to local processes reaching loopback; loopback is not process authorization and the unapproved methods are not claimed disabled. `status` receives blocks of different nature:

| Field | Nature | Content |
|---|---|---|
| `observability` | service | `{state: ok|no_data|stale|error, last_ok_ts, error_code, cold_start, strategy, engine_down}` |
| `servers[]` | **observation** | `{server_id, outbound_tag, alive, delay_ms, last_seen_ts, last_try_ts, fresh, selected}` |
| `fallback` | **derived** | `{active, mode: direct|block, source: "derived", basis: "no_alive_outbound"|"cold_start"}` |

`servers[]` is published only from the API response. `fallback` is computed from the absence of live subscription outbounds and is always marked `source: "derived"`: Xray does not report the balancer's actual choice or whether `fallbackTag` was applied. The `service.fallback_entered`/`service.fallback_left` events are allowed only as derived transitions with the same marking. Raw Observatory `alive`/delay/freshness is published as observation only; no derived multi-failure/multi-success availability counters are published (D-46/D-51). `selected`/principle-target data comes from `GetBalancerInfo` and is not a liveness observation; manual preference and confirmed runtime override are separate fields; automatic mode has no manual preference or manager-chosen replacement. Desired policy, applied policy, engine health, observed server health and derived fallback are never collapsed into one field. The status warning fields include Flow Offload incompatibility only after actual detection and the approved wording/severity; no warning is shown without detection (D-27, REQ-203).

When `observability.state != ok`, the `servers`/`fallback` fields are not populated or are marked stale; substituting `healthy`/`unavailable` is forbidden. Internal codes are uniform: `unimplemented` (service not registered), `deadline_exceeded` (the finite RPC deadline expired), `api_error` (another call error while Xray is running), `engine_down` (no process). Only the first three are published in `observability.error_code`; `engine_down` is process state (S2), not an API error code. gRPC status names (`Unimplemented`, `DeadlineExceeded`) are not used in application fields. A listener creation error is an Xray start failure (`ENGINE_DOWN`), not `api_error`; while Xray is running, an API call error is published as `observability=error` and is not presented as a VPN failure (№20 §3.1, §7.2, REQ-168).

**Deadline and freshness (U9-H3; value approved 2026-11-27).** Every `GetOutboundStatus` call runs with a **2 s** deadline for the whole RPC (`context.WithTimeout` or an equivalent bounded context). There are no automatic retries of a single RPC: after `deadline_exceeded` the next poll happens on the normal cycle only. An RPC timeout does not mean the Xray process stopped and does not move it to `ENGINE_DOWN`; `deadline_exceeded` remains a separate application result and is not mixed with `engine_down` (REQ-168, №20 §8.2). `DeadlineExceeded` maps to `error_code=deadline_exceeded`, not `unimplemented` and not a process failure. A timeout does not itself update `last_try_time` (only Xray writes it) and does not make data fresher: freshness keeps being computed from `last_try_time`, so after a series of timeouts the data becomes `stale`. With the process stopped (`connection refused` when no process exists) the result is `engine_down`/`ENGINE_DOWN`, not `api_error`. Mixed freshness: `fresh` is computed per record; `state=ok` if at least one record is fresh; the availability verdict uses fresh records only (№20 §7.2). With the approved baseline (`probeInterval=300s`, `max_probe_time=5s`, `grace=2s`, `enableConcurrency=true`) the calculated TTL is 312 s (`300 + 2×5 + 2`), not 302 s.

**`api.listen` constraints (U9-H3; D-34).** The Xray gRPC channel is an internal local interface, not the application API: only an explicit IPv4 loopback listener `127.0.0.1:<port>` is allowed. The generator must reject, before starting Xray: an empty value, `localhost`, IPv6 (`[::1]`), `0.0.0.0`, a LAN/WAN address, a unix socket (`/path`, `@name`) and an invalid port; the service list is exactly `ObservatoryService` and `RoutingService`. No additional inbound, HTTP API, dokodemo-door or separate routing for `api` is created and it is never exposed to LuCI/LAN/WAN. Local process access to the registered service (including unapproved methods) is an accepted documented exposure; no method-level authorization is claimed (REQ-168, REQ-215, REQ-216; scenarios 138–139, 274, 287).

**What is not visible.** `status` does not contain and cannot contain two different things: (1) the outbound selected for a stream and the balancer state, and (2) whether `fallbackTag` was applied — that is Xray internal state, not a service field (№20 §3.1, levels 2–4). Availability of individual outbounds, by contrast, is visible through the API and published as an observation. An Xray process error (S2) and the service state derived from confirmed signals (S1–S4, S6) do not depend on this and are published separately.

**Task 140 diagnostic correction (M-02; updated by Task 188 D-46/D-47).** The observation verdict reads the running configuration's balancer (`selector`, `strategy`, `fallbackTag`). Raw Observatory rows remain separate from derived fallback and from persistent preference/confirmed runtime override; `selected` marks the currently effective candidate(s), not a permanent one-server pin. P6-01 is closed by D-34; VPN Manager changes runtime targets only via `GetBalancerInfo`/`OverrideBalancerTarget`; automatic backup/return and unavailable-override cleanup are not provided in v1 (D-47 Option B, Task 192). No derived availability thresholds exist. `cold_start=true` and `strategy` expose the strategy-specific startup window. `leastPing`/`leastLoad` derive fallback on cold start (`basis=cold_start`) and when no fresh or stale selected outbound is alive (`basis=no_alive_outbound`); `random`/`roundRobin` derive fallback only when all selected outbounds have a status, a fresh record exists and none is alive, because Xray treats unobserved candidates as alive. Missing candidates, stale-only data, an unreadable running configuration, or unreadable settings never produce a DIRECT/blackhole fallback claim. When the engine is down, `state=error`, `engine_down=true` and no fallback is derived. `source=derived` is always kept: actual selection is still not reported by Xray.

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

The example in §3.6 is the contract. `discovery` always reflects the latest refresh and lists all four source names; `items[]` is ordered Online first then Offline as defined in §3.6. Dynamic fields (`hostname`, `ip`, `presence`, `section`, `deletable`) are never persisted. `permissions` reflects the current session's existing ACL rights for control/admin methods. Temporary DIRECT fields are absent.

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
| ~~`devices`~~ | **not published in Phase 5**; the persisted desired-state set is read through `Resolve` (no event history, no online/offline stream). Historical event shape and Temporary DIRECT fields are removed by D-21 | — |
| `operation` | long-operation progress | op_id, phase, progress |
| `service.fallback_entered` / `service.fallback_left` | entering/leaving `FALLBACK_*` | `FALLBACK_DIRECT`/`FALLBACK_BLOCK`; published only as derived transitions (`source=derived`) with `observability.state=ok` (OQ-14 B) |
| `subscription.updated` / `subscription.failed` | update result | accepted, rejected |
| `strategy.changed` | strategy change | from, to |
| `override.set` / `override.preserved` / `override.reset` | manual selection | server_id, reason |
| `logrotate.completed` / `logrotate.failed` | rotation result | file, size |

**Not published until Phase 7:** `dns.*` (DNS Manager is approved for Phase 7; exact events and states are open questions). `blocklists.*`, `server.down`/`server.up`, the `log` event remain not published. There is no general user event feed; the `state`/`intent`/`config`/`operation` events are transient signals of the current status, not history.

Requirements: monotonic `seq`; events contain no secrets; on buffer overflow a local subscriber receives `resync_required` and re-reads `status`. Events are not delivered to the browser: LuCI uses polling (Q-9) and relies on `revision`/`seq` in the `status` response.

---

## 6. Single registry of objects, methods and rights

**This is the only source of truth for the API, ACL, contracts and UI.** A method absent from the table does not exist; the ACL cannot reference a method outside the table.

ACL groups: **read** — viewing and diagnostics; **control** — managing the VPN and data; **admin** — backup/restore, record deletion and explicit transaction recovery.

| Object | Method | read | control | admin |
|---|---|---|---|---|
| `vpnmanager` | `status` | yes | yes | yes |
| `vpnmanager` | `enable`, `disable`, `reload` | — | yes | — |
| `vpnmanager.config` | `get` | yes | yes | yes |
| `vpnmanager.config` | `set`, `apply`, `discard`, `validate` | — | yes | — |
| `vpnmanager.config` | `recover` | — | — | yes |
| `vpnmanager.servers` | `list`, `get`, `get_strategy` | yes | yes | yes |
| `vpnmanager.servers` | `set_strategy`, `set_override` | — | yes | — |
| `vpnmanager.subscriptions` | `list`, `report`, `get_autoupdate` | yes | yes | yes |
| `vpnmanager.subscriptions` | `add`, `preview`, `confirm`, `cancel_preview`, `update`, `remove`, `reorder`, `set_autoupdate` | — | yes | — |
| `vpnmanager.profiles` | `list`, `get`, `preview` | yes | yes | yes |
| `vpnmanager.profiles` | `save`, `remove`, `assign` | — | yes | — |
| `vpnmanager.devices` | `list` | yes | yes | yes |
| `vpnmanager.devices` | `rename`, `set_mode` | — | yes | — |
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
        "vpnmanager.profiles": ["list", "get", "preview"],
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
        "vpnmanager.profiles": ["list", "get", "preview"],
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
        "vpnmanager.devices": ["rename", "set_mode"],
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
        "vpnmanager.profiles": ["list", "get", "preview"],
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
        "vpnmanager.config": ["recover"],
        "vpnmanager.devices": ["delete"]
      }
    }
  }
}
```

Rules:
1. Reading status does not grant the right to change. Read rights on `logs` include `list`/`tail`/`get_rotation`; `set_rotation` does not exist (O-2), so no group has rights to it. The read block of each group also grants only the native read-only `luci.getTimezones` method for router timezone display; it grants no UCI or file access.
2. Backup/restore and `devices.delete` are a separate admin group (the archive holds secrets; the device record and all its settings are deleted). Device rename and mode methods require the control group. Temporary DIRECT methods do not exist (D-21). The actual ACL JSON `luci/acl.d/luci-app-vpnmanager.json` is updated and reconciled with this registry by the Phase 5 implementation.
3. The daemon re-checks the right for every protected method against the `ubus` session; on missing permission, missing SID, rpcd error or timeout — `VM_ERR_FORBIDDEN`.
   The uhttpd/rpcd check applies to the HTTP path only and does not replace the daemon check: a local `ubus call` passes through neither uhttpd nor the rpcd ACL, and `ubusd` does not apply ACLs to uid 0. The daemon calls `session.access` with a 2 s deadline, without automatic retries and without caching the result. Contract and identity model — §9.1.
4. The ACL has no UCI permissions, neither read nor write: only the daemon changes configuration, and the UI obtains network information through the application's own read-only ubus methods (`vpnmanager.diagnostics.*`) — see the architectural contract above.
5. `diagnostics` is available to the read group but contains no secrets.
6. The ACL JSON has no duplicate object keys; each group declares an object once.
7. `vpnmanager.dns` is absent from the ACL until Phase 7; `vpnmanager.blocklists` and `vpnmanager.ipv6` are absent from v1. When Phase 7 registers DNS methods, ACL groups and read/write rights must be defined so unauthorized callers cannot access or mutate DNS settings.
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
| Device handlers (`devices.list/rename/set_mode/delete`) | **Implemented, host-tested and target-verified within the `analysis/180` scope; accepted by the owner (`analysis/14` §1.9):** contract in §3.6/§6 and `analysis/11` §7; the registry remains 13 objects / 51 methods (the four old device methods are replaced by four active methods); ACL file updated; target API/ACL and real-browser checks passed; controlled mutation on a dedicated test record remains an accepted residual verification risk. **Task M-05 update:** `set_mode` now synchronously reconciles an active policy with D-56 connection affinity, restores the previous device mode on policy failure and warns before confirmation in LuCI; host/wrapper/namespace verification only, AX3000T target verification NOT TESTED |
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
7. Transport and application errors are separated: a missing ubus object → `UBUS_STATUS_NOT_FOUND` (code 4); an existing object without the requested method → `UBUS_STATUS_METHOD_NOT_FOUND` (code 3). `VM_ERR_UNSUPPORTED` is an application error of an **existing** method that does not support the requested capability in v1; it does not replace system errors for a missing object or method. No stubs are created for objects not registered in v1 (`vpnmanager.ipv6.*`, `vpnmanager.blocklists.*`). `vpnmanager.dns.*` is not registered until Phase 7; no stubs are created before then.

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
