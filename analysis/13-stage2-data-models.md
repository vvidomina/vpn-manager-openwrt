# Document №13. Stage 2: data and state models

**U9 actualization (2026-11-26, rev. 2 — following independent review).** The document is brought entirely to the single U9 model: `DnsPolicy`, `BlocklistSource`/`Version`/`Entry`, `WhitelistEntry`, `SystemException`, `StatAggregate`, `JournalEvent`, the files `dns.json`, `blocklists/`, `stats/`, `journal/events.log`, DNS in backup, DNS chains and statistics are removed. `settings.json` no longer contains `monitor`, `recovery` or `udp.mode`. Strategy, manual override, `direct_on_failure`, subscription auto-update and the Xray log rotation parameters (§11) are added. The rule for preserving the override across a subscription update is refined (§3).

Date: 2026-11-22.
Basis: D-09, D-10, D-13, D-14; documents №10–№12.
Statuses: **[У]** approved, **[П]** proposed, **[Т]** requires testing, **[О]** open question.
No coding was performed.

---

## 1. Entities

| Entity | Purpose | Key | Storage |
|---|---|---|---|
| `Intent` | user intent (VPN on/off) | singleton | `/etc/vpnmanager/settings.json` |
| `Settings` | general settings (strategy, override, `direct_on_failure`, auto-update, UDP allowlist, logs) | singleton | same file |
| `Subscription` | source of servers | `sub_<id>` | `subscriptions.json` |
| `Server` | connection node | `srv_<hash>` — within the current set only | `servers.json` |
| `Profile` | routing rules | `prf_<id>` | `profiles.json` |
| `Assignment` | server → profile (server-to-profile assignment only; device mode is not assigned here) | composite | `assignments.json` |
| `Device` | LAN client: canonical MAC identity, label, permanent mode (`follow` or `always_direct`) | canonical MAC | `devices.json` |
| `UdpPolicy` | allowlist of UDP ports and ranges | singleton | `settings.json` |
| `Transaction` | configuration apply | `tx_<id>` | phase journal + `/tmp` |
| `RuntimeState` | computed state | singleton | `/tmp/vpnmanager` (not a source of truth) |
| `AuditEntry` | settings change with its source | `seq` | `/etc/vpnmanager/audit.jsonl` |

**Removed entities (superseded U9, kept as history):** `DnsPolicy` and `dns.json`; `BlocklistSource`, `BlocklistVersion`, `BlocklistEntry`, `WhitelistEntry`, `SystemException`; `StatAggregate` and `stats/`; `JournalEvent` and `journal/events.log`. There are no corresponding files, fields or API (№17 §15, №22 §5).

**DNS Manager persistence (approved Phase 7, not yet specified).** The former `DnsPolicy`/`dns.json` model is not restored. DNS Manager persistence, ownership, validation, defaults, migration and secret handling are to be defined to the level supported by approved requirements during Phase 7, using the Policy Manager interface for any firewall rule. DNS Manager must not assume direct write access to `/etc/config/dhcp` or general OpenWrt UCI configuration; any persistent DNS runtime configuration must use an approved integration mechanism. Unresolved persistence choices are recorded as open questions in `analysis/21`; no schema is invented here.

**Removed device entities (superseded by D-17, D-18 and D-21, 2026-12-21):** `DeviceGroup` (no groups, group IDs, membership, group routing, group API/UI or bulk operations) and `Overlay`/Temporary DIRECT in all forms (removed completely from v1/Phase 5: no `temp_direct`, `expires_at`, temporary state, API, UI, timer, hotplug handler or runtime marker). These names remain as history only and are not fields, files or API methods.

**Rule:** secrets (UUIDs, keys, URLs with a token) are stored only in `servers.json`/`subscriptions.json` with mode 0600 and never reach logs, reports or the API after saving.

---

## 2. Files and layout

```text
/etc/vpnmanager/
  schema.json            # schema version, migrations
  settings.json          # confirmed/working canonical settings document (intent, strategy, override, UDP allowlist, logs)
  settings.candidate.json # persistent editable candidate configuration (S-3; separate revision)
  settings.candidate.lock # dedicated candidate serialization lock file (Task 221; Task 222 propagates the scheduled config path; stable inode, never replaced)
  settings.confirmed.json # confirmed-baseline marker (S-3; revision only, no secrets; created only by a future Commit path)
  subscriptions.json     # sources (URL with token)
  servers.json           # servers + secrets (0600)
  profiles.json          # profiles
  assignments.json       # assignments
  devices.json           # device identity, labels and permanent modes (schema v2)
  audit.jsonl            # settings change audit (rotated, no secrets)
  last-good/             # last working configuration + rules
  backup/                # archives (0600)
  xray/config.json       # permanent generated Xray configuration (0600, root:root)
/usr/share/vpnmanager/defaults/
  settings.json          # built-in package defaults (no secrets)
/etc/logrotate.d/
  vpnmanager             # rotation of the daemon log and the two Xray logs (project file)
/var/log/vpnmanager/
  vpnmanager.log         # daemon log
  xray/access.log        # Xray access log
  xray/error.log         # Xray error log
/tmp/vpnmanager/
  runtime.json           # signal snapshot (does not survive a reboot)
  tx/<tx_id>.json        # phase journal
```

**Removed (superseded U9):** `dns.json`, `dnsmasq.d/`, `blocklists/`, `stats/`, `journal/events.log`.

**Atomic write:** temporary file in the same directory → `fsync` → `rename` → `fsync` of the directory. Modes: directory 0700, files with secrets 0600, the rest 0644.
**Single writer:** Storage; modules do not write files directly.
**Forbidden:** keeping the truth about state only in `/tmp`; treating `state.json` as proof that the VPN works.

**Write outcomes (Task 104 storage correction).** A write has exactly three outcomes and Storage reports which one happened:

| Outcome | Meaning |
|---|---|
| not published | the target file was not replaced; its previous content is intact |
| published, durability unconfirmed | `rename` replaced the target file, but the directory `fsync` failed; the new content is readable and a crash can still lose the replacement |
| published and directory synced | the target file was replaced and its durability is confirmed |

A directory-sync failure after a successful `rename` is therefore never reported as an unchanged file. `WriteAtomic` returns it wrapped in a publication error that keeps `VM_ERR_STORAGE`; `WriteAtomicOutcome` returns the outcome directly. The per-file guarantee covers one file only: the new content is either fully visible or absent, never partial.

**Multi-file updates (Task 104 correction).** Storage replaces one file atomically; it provides no multi-file transaction and is not described as one. A subscription change writes `servers.json` and then `subscriptions.json`, and inspects every outcome. `servers.json` is restored only when `subscriptions.json` did not reach its new document; a clean failure is reported only when that restore is confirmed durable. When both files reached their new content but a directory sync failed, the change remains visible and the operation returns `VM_ERR_STORAGE` naming the file whose durability is unconfirmed. When the files end up mixed or compensation cannot be confirmed, the operation returns `VM_ERR_STORAGE` and names the affected managed files.

The manual-selection write in `settings.json` is reconciled against the server set actually present in `servers.json`: `Update` rebinds or clears the selection when a new set is published, and `Remove` clears it when the selected server was removed. This reconciliation is attempted even when publication reports a storage error.

If writing `settings.json` fails before publication, the previous settings remain on disk. The operation attempts to compensate the changed data files and reports a clean rollback only when both restores are confirmed durable. If the new settings were published but directory sync failed, the operation reports `VM_ERR_STORAGE` without reverting the data files.

If the settings write fails before publication and compensation succeeds, the previous settings remain intact and the previous server set is restored. If compensation cannot be confirmed, the operation reports the uncertain or mixed state. If the new server set remains published but the settings write failed before publication, the previous `manual_server_id` can temporarily refer to a server absent from the published set. The error is surfaced, but automatic repair on restart is not implemented. This is a documented residual failure mode, not a guarantee of cross-file consistency.

---

## 3. Internal server ID and manual override preservation

**U9 actualization.** `srv_id` is an identifier **within the current saved set**, not cross-version identity.

1. `srv_id` is needed to reference a server in the current set: display, interface rules, manual override.
2. On a successful subscription update the set and its `srv_id` values are created **anew**. Persistent server identity across subscription versions is not supported.
3. `identity_fields`, `credential_fingerprint`, the 90-day identity history, "automatic restoration of changed servers" and fuzzy matching are **not used**.
4. **Device** identity (MAC) is determined separately and has nothing to do with the server ID.

### 3.1 Manual override rule on a successful update

The manual selection is **preserved** while the selected server remains in the new subscription; it is reset to `auto` only if the server is gone. For that, a minimal exact comparison is performed within a single update:

1. Before the set is replaced, the **normalized connection configuration** of the pinned server is computed: `protocol`, `host` (lower case, no trailing dot), `port` (with the default substituted), `transport`, `security`, `sni` (lower case), `fingerprint`, `alpn`, `path` and `host` header where used, gRPC `service_name`/`authority`/`multi_mode`, XHTTP `mode` and `extra`, mKCP values, REALITY `public_key`/`short_id`/`spider_x`, VLESS `flow`/`encryption`, and the TLS `ech_config_list`/`pinned_peer_cert_sha256`.
2. The same fields are computed for every server of the new set. Comparison is exact equality of the normalized values (after trim); the SHA-256 hash is used only as a comparison key.
3. **Not compared:** display name, `order`, `first_seen`/`last_seen`, `subscription_id`, `restricted`, and the credentials (UUID, Trojan password, Hysteria2 `auth`). Changing the access key of the same node is not treated as the server disappearing; changing a non-secret connection field is.
4. If exactly one match is found, `mode` stays `manual`, `manual_server_id` is rebound to the new `srv_id`, and `override.preserved` is published. If several match (fully identical configurations), the first one in the new set is taken: the records are interchangeable and the choice is deterministic.
5. If there is no match, `mode` becomes `auto`, `manual_server_id` is cleared, and `override.reset` is published with reason `server_absent`.
6. The comparison runs in memory only during the current update; its result is not stored as history, not archived and does not affect the `srv_id` of other servers.
7. Settings referring to a removed `srv_id` are rejected by validation.

**Criterion:** an update with a different server order preserves the override; an update without the pinned server resets it to `auto`; no field stores a fingerprint for version comparison.

**Implementation note (Task 104).** The rule is implemented in `internal/subscriptions`. A successful replacement derives every `srv_` identifier from a per-replacement generation value plus the normalized configuration, so the new set always has fresh IDs. The comparison uses exactly the fields of item 1, runs in memory during one update, and writes nothing to `servers.json`. `subscriptions.json` stores the subscription metadata, the last import report, `last_scheduled_run` and `schedule_anchor`; `servers.json` stores the normalized records and their credentials with mode `0600`. `schedule_anchor` is the first scheduled execution of the managed `crond` entry in Unix milliseconds and is read back in router local time (document 12 §3.4). It is scheduling state, not server identity: it stores no fingerprint and no history.

## 4. Schemas (abridged)

### 4.1 `settings.json`

```json
{
  "schema_version": 1,
  "intent": "enabled",
  "strategy": "random",
  "selection_mode": "auto",
  "manual_server_id": null,
  "direct_on_failure": true,
  "subscription": {"autoupdate": {"enabled": false, "interval_hours": 24}},
  "udp": {"allowlist": []},
  "ui": {"show_advanced": false}
}
```

`strategy` — `random` | `roundRobin` | `leastPing` | `leastLoad`. `selection_mode` — `auto` | `manual`; `manual_server_id` is a meaningful persistent preference under `manual` and references a `srv_id` of the current set. `direct_on_failure` is a global setting, `true` by default, governing the D-22 situations only and never Policy Manager failure. `udp.allowlist` is the only UDP parameter. Observatory probe interval 300 s and concurrency are Xray settings. **Task 188 correction (D-46/D-47):** automatic selection uses exact native Xray Balancer/strategy semantics; there are no D-29 two-failure/three-success thresholds, no derived availability counters, and no persisted health. Selection preferences (`selection_mode`, `manual_server_id`) are persisted settings; the current runtime override target is runtime-only, lost on Xray restart and never persisted. Automatic backup/return and automatic unavailable-override cleanup are not provided in v1 (D-47 Option B, Task 192); no dangling preference/override survives server or subscription deletion (D-37). No continuous health history is stored. The log rotation threshold is also absent from settings: it is fixed (1 MB for each of the three files, O-2), `get_rotation` only reads the value, and `set_rotation` is removed. Geodata URL/schedule configuration is generated from the normative native-updater configuration (D-43), not a new user setting; observed geodata status is read-only and not persisted.

#### 4.1.1 Candidate configuration and confirmed baseline (Task 219, S-3; Task 220/221 corrections; Task 223 complete snapshot/marker v2)

**Files and ownership.** `/etc/vpnmanager/settings.candidate.json` and `/etc/vpnmanager/settings.confirmed.json` are persistent user-data files owned by the engine/config layer and written only through Storage atomic writes. They are not package files and are preserved across upgrade/reboot; directory `0700`, mode `0600` (conservative, no secrets present but mutation surface is control-only). Neither file is created in `/tmp`; neither is a second daemon, journal or state database. `/etc/vpnmanager/settings.candidate.lock` is a dedicated OS lock file (Task 221), not a data document: the candidate lock helper opens it directly with `O_NOFOLLOW|O_CLOEXEC`, regular-file validation and mode `0600` inside the `0700` persistent root, takes a blocking exclusive Linux `flock(2)` (`LOCK_EX`) on it, and never replaces or deletes it. The lock file is not a second persistence owner, journal, daemon or state database; it carries no configuration data. Its stable inode is shared by the daemon, the one-shot `-autoupdate` process and bootstrap initialization, including under the supported persistent-root path override: the scheduled crontab command passes the daemon's exact `-config` path plus the lock and log directory overrides (Task 222), so both processes derive the same persistent root and lock path. The kernel releases the lock when the holder exits or is killed, so no stale-lock cleanup exists.

**Candidate document** (`schema_version: 1`, strict unknown-field rejection):

```json
{
  "schema_version": 1,
  "settings": { "schema_version": 1, "intent": "enabled", "strategy": "random", "selection_mode": "auto", "manual_server_id": null, "direct_on_failure": true, "subscription": {"autoupdate": {"enabled": false, "interval_hours": 24}}, "udp": {"allowlist": []}, "ui": {"show_advanced": false} }
}
```

The embedded `settings` object is the canonical settings schema of §4.1. Serialization is deterministic JSON (stable field order, no trailing newline ambiguity) and bounded to **1 MiB**; oversized or malformed documents fail explicitly with no overwrite. The candidate revision is the FNV hash of the **editable-settings projection** of the canonical candidate settings (Task 221): all settings fields except the runtime-only `Intent`. The same projection and revision function are used for the confirmed baseline and for candidate-versus-confirmed comparison; a general full-document `config.Revision` that still includes `Intent` remains available for unrelated callers. The candidate revision is independent of the `settings.json` revision. The candidate schema stays v1 for compatibility, but `intent` inside the candidate is not an editable authority: reads normalize the effective candidate `Intent` to the current confirmed runtime intent, candidate writes and discard serialize that current runtime intent, and a legacy or stale `Intent` stored in the candidate file never changes the candidate revision, candidate state, runtime behavior or a future Commit input. A missing candidate file is read as effective candidate equal to the confirmed `settings.json` settings without creating a file; bootstrap creates the candidate once from existing/new settings under the shared candidate lock and never overwrites an existing candidate (even a corrupt one).

**Confirmed marker (Task 223: schema version 2; the Task 219 v1 `{"schema_version":1,"state":"confirmed","revision":...}` form is legacy and no longer a valid confirmed baseline).**

```json
{"schema_version": 2, "state": "confirmed", "revision": 123456789, "snapshot_id": "lg-...", "snapshot_file": "last-good/lg-....json", "snapshot_sha256": "<hex sha256 of snapshot file bytes>", "config_sha256": "<hex sha256 of canonical confirmed config without runtime-only Intent>", "tx_id": "op-...", "policy_generation": "...", "committed_at": "2026-12-29T12:00:00Z"}
```

`revision` is the editable-settings revision (the canonical projection excludes runtime-only `Intent`). Strict parsing requires the exact v2 fields, validates the referenced snapshot under `<persistent-root>/last-good/<snapshot_id>.json` (bounded, exact schema, `snapshot_sha256` over file bytes, id/revision/config hash consistency), and rejects missing, partial, corrupt, legacy or mismatched snapshots. The snapshot contains the complete confirmed settings and the exact base64-encoded Xray configuration bytes plus metadata. Commit (P7) writes the durable snapshot first, then `settings.json` and Xray config, then publishes this marker as the single commit point; previous exact files are backed up under `tx/previous-*.json`. `settings.confirmed.json` is written only by Commit. Startup recovery and transaction state use `tx/journal.json` (durable phase/operation/target/previous snapshot identity, result and error, recovery outcome); `tx/previous-*.json` holds rollback/recovery backups. `Intent` normalization means `Enable`/`Disable` do not invalidate a valid marker.

`revision` is the editable-settings revision of the confirmed `settings.json` document (Task 221: the same canonical projection that excludes runtime-only `Intent`), not a candidate revision. Strict marker parsing rejects missing mandatory fields, unknown fields, a second JSON value and any non-whitespace trailing bytes; `confirmed_state` is `confirmed` only when this marker parses strictly, has `state:"confirmed"` and its revision equals the current confirmed `settings.json` editable revision; missing, corrupt, unsupported schema or mismatched marker yields `confirmed_state=unknown` and `confirmed_revision=null`. Runtime-only `Enable`/`Disable` intent writes change `settings.json`'s `intent` field but neither the editable revision nor a valid marker. A valid `settings.json` alone is never proof of a confirmed baseline. Task 219 never creates this marker in bootstrap, migration or candidate writes; the marker is created only by the future Commit path after a successful verified Apply. Consequently, after migration the confirmed state is conservatively `unknown` unless a valid marker was already present.

**Candidate state.** `candidate_state` is `modified`/`unchanged` only when `confirmed_state=confirmed` (compare the canonical editable-settings projection of candidate settings against confirmed settings, excluding `Intent`); otherwise `unknown`. `Enable`/`Disable` do not change the candidate revision, do not invalidate a valid confirmed marker and do not turn an `unchanged` candidate into `modified`. `config.get` also reports observed runtime `{process_running, application_state, applied_revision}` separately; candidate state never implies applied state.

**Write and failure semantics.** Writes use Storage atomic tmp → `fsync` → `rename` → `fsync` directory and report the three Storage outcomes (not published; published with unconfirmed durability; published and directory synced). A pre-publication failure leaves the previous file intact and the candidate preserved. A post-publication directory-sync failure returns `VM_ERR_STORAGE` while the new readable candidate is visible; a failed discard after publication keeps the visible candidate and reports the error. Candidate reads and mutations are serialized under one shared owner per persistent root (Task 221): a process-local mutex plus a blocking exclusive OS `flock(2)` on `<persistent-root>/settings.candidate.lock`, acquired for the complete read-modify-write operation (loading confirmed settings and candidate, checking `expected_revision`, applying the mutation, validating the result, calculating the editable revision and atomically publishing the candidate). The normal daemon, the one-shot `-autoupdate` process and bootstrap candidate initialization all use the same lock protocol, including when the persistent-root path override is used; engine and subscription writers do not implement a competing candidate lock. The critical section contains only bounded local file work and never a subscription download or other network operation; the separate subscription lock is not reused as the candidate lock. Expected-revision checks still return `VM_ERR_CONFLICT` on a stale revision; lock acquisition failures return an explicit `VM_ERR_STORAGE` or `VM_ERR_FORBIDDEN` and never skip a mutation. User-editable writers (`config.set`, strategy/override setters, subscription manual-selection reconciliation on update/remove, auto-update policy) edit only the candidate and never write `settings.json`; runtime activation continues to read confirmed `settings.json`, while approved `Enable`/`Disable` intent writes remain a separate runtime-only control and do not apply or discard the candidate. Candidate writes and discard cannot change runtime intent, and a candidate file's stale `Intent` never overrides it. No operation on candidate or discard changes confirmed settings, runtime Xray, Policy Manager/nftables, last-good, rollback state or enable/disable intent; a future Commit must use the CandidateStore snapshot (editable projection plus current confirmed runtime intent), never a stale candidate `Intent`.

**Migration and recovery.** Bootstrap runs before requests are served: existing `settings.json` (or a migrated legacy `config.json`) is kept as the confirmed/working document; a missing candidate is created from it atomically via `WriteAtomicIfAbsent`; existing candidate (valid or corrupt) is preserved and never silently replaced. An interrupted migration that leaves no candidate is retried safely on the next start; an already published candidate makes the step a no-op. No confirmed marker is invented during migration; the daemon reports `confirmed_state=unknown` until a future approved Commit writes a matching baseline.

**Task 224 audit correction (2026-12-29).** A confirmed last-good snapshot remains the complete historical confirmed configuration and is never rewritten when unrelated runtime-only state changes. Its embedded `Intent` and policy fields are historical snapshot data, not current runtime authority: crash/snapshot recovery and explicit recovery read current runtime Intent from the restored authoritative `settings.json`, verify the persisted Xray config bytes against the recovered snapshot hash, derive current device policy through Device Manager `Resolve` and the confirmed UDP allowlist, and compare against the Policy Manager's actual applied generation/projection. Unknown, contradictory or unreadable authoritative inputs fail closed. The transaction journal preserves recovery state, attempt count and sanitized reason; S-5 permits at most one automatic recovery attempt per daemon start, and an unresolved failure gates VPN component startup while the management plane remains available. The Policy Coordinator transaction lease and mutation guard are process-local serialization state, not persisted documents.

### 4.2 `servers.json` (fragment)

```json
{
  "schema_version": 1,
  "servers": [{
    "id": "srv_7f3a…",
    "subscription_id": "sub_1",
    "protocol": "vless",
    "host": "example.net",
    "port": 443,
    "transport": "tcp",
    "security": "reality",
    "sni": "example.net",
    "fingerprint": "chrome",
    "public_key_ref": "secret:1",
    "credential_ref": "secret:2",
    "name": "Node A",
    "order": 10,
    "enabled": true,
    "restricted": false,
    "first_seen": 1795000000000,
    "last_seen": 1795340000000
  }]
}
```

Secrets are addressed by `secret:<n>` and stored in a protected section of the file; the API returns only `has_credentials: true`. Server health fields, priority and `last_working_server` are absent.

**Task 134 additive fields.** The same `schema_version: 1` document may contain the following optional fields. They are written only from validated typed data, never from an imported raw JSON map:

| Field group | Fields | Default for a legacy record |
|---|---|---|
| VLESS | `spider_x`, `encryption` | empty; compiler uses `encryption: "none"` only when the model is empty |
| gRPC | `grpc_authority`, `grpc_multi_mode` | empty / `false` |
| XHTTP | `xhttp_mode` | empty (Xray default) |
| mKCP | `kcp_mtu`, `kcp_tti`, `kcp_uplink_capacity`, `kcp_downlink_capacity`, `kcp_cwnd_multiplier`, `kcp_max_sending_window` | `0` means omitted, so Xray defaults apply |
| Hysteria2 | `hysteria_auth`, `alpn` | required for a Hysteria2 record; legacy records are never Hysteria2 |
| TLS extensions | `ech_config_list`, `pinned_peer_cert_sha256` | empty (not set) |

The fields are additive and old records load with their zero values, so **no schema-version increment is required**. A record that claims `protocol: "hysteria"` without `hysteria_auth`, `transport: "hysteria"` or `security: "tls"` is rejected by validation rather than repaired. `subscriptions.json` additionally stores the non-secret import report fields `format`, `candidates`, `expanded`, `warnings` and `ignored_sections`.

**Static Xray JSON imports (Task 137).** When an Xray JSON preview from a pasted value, URL or file is confirmed, `subscriptions.json` stores the typed server set and import report only. The original `url`/`file` source is cleared before persistence, and the raw JSON is never stored. Such a subscription has no update source. The `update` RPC starts an asynchronous operation and returns its `op_id`; that operation fails with `VM_ERR_VALIDATION` and is observed through `vpnmanager.operation.status`. It does not fetch or change state. Ordinary URI subscriptions keep their `url` or `file` source.

**Preview staging (Task 134; URL/file JSON included by Task 136).** An Xray JSON import preview from a pasted value, URL or file is held only in daemon memory: at most 32 entries, 5-minute lifetime, bound to the creating rpcd SID, consumed once and dropped on restart. It is never written to flash and has no backup field. `servers.json` gains no raw JSON archive.

### 4.3 `profiles.json`

```json
{
  "schema_version": 1,
  "profiles": [{
    "id": "prf_default",
    "name": "Default",
    "route_order": ["direct", "proxy"],
    "lists": {"direct": [], "proxy": []},
    "domain_strategy": "IPIfNonMatch",
    "global_proxy": true,
    "revision": 3,
    "state": "saved"
  }]
}
```

**Implementation note (Phase 4; accepted by the owner on 20.12.2026 and merged into `main` by Task 169, `analysis/173`).** `internal/profiles` writes this file and `assignments.json` through Storage. Rules are restricted to the approved L3 types (`domain`, `suffix`, `ip`, `geoip`, `geosite`, `port`). The built-in `prf_restricted` profile is read-only and cannot be created, edited or removed by the user. `assignments.json` maps `server_id` to `profile_id`; when a subscription replacement publishes a new server set, assignments that reference a removed server are deleted and profiles are preserved. `profiles.json` and `assignments.json` are separate atomic files, not one transaction. Full evidence: `analysis/105`.

**Corrective note (Task 106).** One running configuration has exactly one active profile, and the compiled balancer contains only the enabled servers whose saved assignment resolves to that profile (Task 106 §1.1). `Remove` publishes `assignments.json` before `profiles.json`, so a failed profile write cannot leave an assignment to a removed profile. A stale assignment is refused before compilation. Applied strategy, override and profile are recorded only after a child accepted the configuration, and are reported separately from saved values.

**Corrective note (Task 107).** The `state` field of `profiles.json` is a saved state, not proof of what Xray runs. Built-in profiles are created as `saved`. The API derives `applied` or `pending_reconnect` only for the profile of the running configuration, using the in-memory applied snapshot; `applied` is never persisted, so a daemon restart cannot claim that a saved profile is active. The snapshot also contains a digest of the exact compiler input (settings, compiled ruleset and server specifications), so a profile edit or a server-to-profile assignment change is reported as pending even when the selection strategy did not change. See `analysis/107`.

**Historical note (superseded for Phase 6 by D-39):** Phase 4 has no blocking level; only `direct` and `proxy` are allowed, and UDP is not set in a profile (L2 allowlist in `analysis/18`). Phase 6 adds the approved per-rule BLOCK action mapped only to Xray's `blackhole` outbound; Quick Block/UDP modes/Blocklists remain excluded. Always DIRECT and L2 UDP default stay above profile rules.

**Corrective note (Task 140).** The profile RPC parser requires every documented field (`name`, `domain_strategy`, `global_proxy`, `route_order`, `lists.direct`, `lists.proxy`; each rule requires `type` and `value`; `port` is required only for a port rule) and validates the result through `Profile.Validate`; missing/wrongly typed fields or invalid enums/lists return `VM_ERR_VALIDATION` and never partly write `profiles.json`. `id` remains optional on create and only a wrong-typed `id` is rejected. Built-in profiles (`prf_default`, `prf_restricted`) cannot be removed by `Remove` (`VM_ERR_FORBIDDEN`); Default remains editable, `prf_restricted` remains read-only.

**GeoIP/GeoSite support and missing assets (Task 144).** `geoip` and `geosite` remain supported rule types in the model, validation, compiler and API. The package does not bundle `geoip.dat` or `geosite.dat`, and no downloader, updater, timer or GeoData Manager is added. A profile that needs a missing asset can be saved, but activation is refused before validation, start or publication with `VM_ERR_NOT_FOUND` and a message that names the asset and its expected path (for example `/usr/share/xray/geosite.dat`). The check mirrors the pinned Xray v26.11.9 asset lookup (`/usr/bin`, `/usr/local/share/xray`, `/usr/share/xray`, `/opt/share/xray`, plus `XRAY_LOCATION_ASSET` when set); the approved path is `/usr/share/xray`. The API presents such a profile as `invalid`; profiles without geo rules remain usable. Invalid rule syntax or an invalid geo code is a separate `VM_ERR_VALIDATION` failure, and a general Xray startup failure remains a process error. Geodata delivery and update management **are now assigned to Phase 6 with Xray's native updater** (D-42/D-43/D-44; `analysis/10` §16.11): RoscomVPN publishes `.dat` artifacts, Xray downloads/replaces/reloads them from `/usr/share/xray` on the configured schedule, VPN Manager configures URLs/schedule and exposes honest status. No parallel downloader/updater/cron/conversion exists. The earlier statement that the phase was unassigned is superseded; `/usr/share/xray` remains the approved asset directory and missing assets still refuse activation.

**Approved rule semantics (M-10, implemented in Task 146).** `domain` means exact domain match and compiles to Xray `full:`; it matches only the specified name. `suffix` means the specified domain and all its subdomains and compiles to Xray `domain:`; one optional leading dot is accepted and removed. Domain boundary matching is mandatory: for `example.com`, `example.com` matches both, `www.example.com` and `mail.example.com` match only `suffix`, and `notexample.com` and `example.org` match neither. `keyword` and `regexp` are not supported types. Validation enforces DNS label boundaries (non-empty labels, at most 63 characters per label, at most 253 total, labels start and end with an alphanumeric character, internal hyphen and underscore allowed, trailing dot rejected) and rejects Xray matcher prefixes such as `full:`, `domain:`, `keyword:` and `regexp:` as domain values. Mixed case is accepted as stored; there is no normalization or migration of stored profiles. Pinned Xray v26.11.9 parses `full:`/`domain:` rules in `common/geodata/rule_parser.go`, lowercases the match pattern in `common/geodata/domain_matcher.go`, lowercases the requested domain in `app/router/condition.go`, and matches the domain itself and all subdomains with `domain:` and only the exact domain with `full:` (`common/geodata/strmatcher/matchers.go`). Task 146 supersedes the earlier Task 144 wording that M-10 awaited owner input (`analysis/146`).

**Task 146 application log writer.** `vpnmand` now creates and writes `/var/log/vpnmanager/vpnmanager.log` (mode `0600`, directory `0755`, symlinks refused) with the same formatted line that goes to stderr for OpenWrt system logging. A missing directory or file is created safely at startup; an open or write failure is reported once through stderr and never crashes the daemon or suppresses system logging. The file stays open across `logrotate copytruncate`; closing it happens on shutdown. Secret masking applies before writing.

### 4.4 `devices.json` (Phase 5, schema version 2; D-17…D-21)

`/etc/vpnmanager/devices.json` is logically owned by Device Manager and physically written only by Storage using the existing atomic write contract (directory `0700`, file `0600`, no symlink follow, temp+fsync+rename+directory fsync). The file stores **persistent device-owned data only**.

```json
{
  "schema_version": 2,
  "devices": [
    {
      "id": "aa:bb:cc:dd:ee:ff",
      "label": "TV",
      "mode": "follow"
    }
  ]
}
```

| Field | Persistent? | Meaning | Constraints |
|---|---|---|---|
| `schema_version` | persistent | schema version of this document | integer `2`; a newer version is refused, never downgraded |
| `devices[].id` | persistent | canonical device identity | lowercase colon-separated unicast MAC; unique; never changed by rename, IP/hostname change or mode change |
| `devices[].label` | persistent | user label | UTF-8, maximum 64 bytes after trim, no control characters; empty string = no label; precedence: label > current DHCP hostname > MAC |
| `devices[].mode` | persistent | permanent mode | exactly `follow` or `always_direct`; changed only by the user |

**Explicitly not persisted (dynamic fields):** online/offline/unknown presence, section, current IP, current DHCP hostname, discovery source observations, source errors, per-device display name (computed), deletability, discovery degradation and limit flag. These exist only in the Device Manager runtime analysis and are recalculated on each list request.

**Removed fields (superseded, never active in v2):** `temp_direct`, `expires_at` and the whole Temporary DIRECT feature (D-21; no field, state, timer, API, UI, hotplug handler or audit exists); `group`, `group_id`, `profile_id` and any device profile assignment (D-17); `first_seen` and `last_seen` (not required; migration drops them as non-user historical metadata); old `mode` value `default` (mapped to `follow` on migration; not accepted by API); `proxy_fallback` (replaced by global `direct_on_failure`); `last_working_server` (server selection is Xray); `blocklist_set`, `temp_blocklist_off`, statistics and device DNS attribution (superseded U9/D-17).

**Validation and concurrency.** Schema v2 rejects unknown fields, duplicate device MACs, invalid labels/modes and duplicate JSON keys without overwriting the file. Concurrent `list` requests coalesce onto one in-flight discovery refresh; mutations serialise under the manager lock and cohere with the settings audit rollback rule. Writes use the Storage outcome contract (§2): a directory-sync failure after rename is reported as published with unconfirmed durability, never as unchanged (`analysis/11` §7.9).

**Write frequency and flash safety.** Device Manager writes `devices.json` only when persistent state changes: registration of one or more newly observed MACs (one batched atomic write per refresh), rename, permanent mode change or offline deletion. A UI refresh, online/offline change, IP/hostname change, source failure or repeated list request does not rewrite the file when persistent bytes are unchanged. No `last_seen` write loop and no periodic persistence exist. Idempotent mutations skip the write.

**Limits and overflow.** Maximum 256 device records. Device Manager never deletes an old record to make room. If discovery finds a new valid MAC at the limit, registration is refused explicitly: the record is not added, `list.discovery.limit_reached=true` and `list.discovery.limit_error="VM_ERR_DEVICE_LIMIT"` are returned; existing records and settings remain untouched. No automatic cleanup, TTL, cleanup-candidate process or tombstone exists. Offline records are retained indefinitely until explicit offline deletion.

**Deletion.** Deleting a confirmed-offline record removes the complete object (id, label, mode) in one atomic write. No hidden assignment, tombstone or restore copy remains. A later observation of the same MAC creates a new default record: `label=""`, `mode="follow"`.

### 4.5 Phase 6 normalized profile/rule model and HAPP provenance (`profiles.json` target schema)

Phase 6 implementation target, not implemented by Task 187. The existing v1 `profiles.json` (schema version 1) remains valid in the current code and migrates deterministically; no parallel profile store is added.

```json
{
  "schema_version": 2,
  "profiles": [{
    "id": "prf_default",
    "name": "Default",
    "mode": "selective",
    "default_action": "proxy",
    "rules": [
      {
        "id": "rule_1",
        "order": 10,
        "conditions": [
          {"type": "suffix", "values": ["example.com", "example.net"]},
          {"type": "port", "values": ["443", "8000-8010"]}
        ],
        "action": "proxy"
      }
    ],
    "geo": {"geoip_category": null, "geosite_category": null},
    "domain_strategy": "IPIfNonMatch",
    "provenance": {"format": "native", "import_report": null},
    "revision": 1,
    "state": "saved"
  }]
}
```

| Field | Meaning and constraint |
|---|---|
| `mode` | `global_proxy` \| `global_direct` \| `selective`; preserves existing product semantics and is a UI/preset distinction over one compiled structure. Global Proxy = explicit default `proxy` with optional ordered exceptions (e.g. DIRECT/BLOCK rules); Global Direct = explicit default `direct` with optional ordered exceptions (e.g. PROXY/BLOCK rules); Selective = explicit ordered rules with explicit `default_action` (`direct` or `proxy`, never implicit BLOCK). Rules are never discarded merely because a global default is chosen |
| `rules[].id` | stable profile-local rule identity; unique, non-empty; generated server-side if omitted |
| `rules[].order` | explicit total order (ascending, unique); rules with ambiguous/duplicate order are rejected; first match wins |
| `rules[].conditions[]` | ONE OR MORE condition groups; different groups are AND; `values[]` inside one group are OR; **at most one group per condition type — duplicate groups of the same type in one rule are rejected, never merged or guessed (D-52)**, mapping unambiguously to one flat Xray rule object. Allowed types for v1: `domain` (exact `full:`), `suffix` (`domain:`), `ip` (IP/CIDR), `geoip`, `geosite`, `port` (single/range). Unknown/unsupported types are rejected |
| `rules[].action` | `direct` \| `proxy` \| `block`; exact compiler mapping: `direct`→`direct` outbound, `proxy`→approved balancer/proxy outbound, `block`→`blackhole` outbound. BLOCK never maps to DIRECT |
| `geo` | optional validated GeoIP/GeoSite category references resolved against loaded RoscomVPN `.dat`; missing/unknown category is a validation/activation error |
| `default_action` | explicit deterministic catch-all action for unmatched traffic (`direct` or `proxy`); every generated config has an explicit catch-all; BLOCK is available per rule only |
| `domain_strategy` | all three verified native Xray values `AsIs` \| `IPIfNonMatch` \| `IpOnDemand` remain supported in model/API/HAPP/UI; the compiler emits `routing.domainStrategy` only; the top-level Xray `dns` section is reserved for Phase 7 DNS Manager ownership, no `dns` section is emitted in Phase 6, and no DNS interception/DNS policy is added (D-50) |
| `provenance` | `native` or `happ`; for HAPP stores non-raw provenance and the import report (imported/ignored/unsupported/attention fields, RouteOrder, source URLs, semantic differences); raw HAPP JSON is never persisted |

**Legacy v1 migration.** `global_proxy=true` maps to default action `proxy` (Global Proxy preset), `global_proxy=false` maps to default action `direct` (Global Direct preset); existing `lists` are retained as ordered exceptions in existing `route_order` expansion order and become rules in array order. A profile with rules may be presented as Selective only when the user explicitly chooses that mode/default; migration never discards rules or changes outcome. `direct`/`proxy` action mapping and domain/suffix/ip/geoip/geosite/port validation remain unchanged. Migration is deterministic and preserves behavior; it is a Phase 6 implementation requirement, not a change performed by this documentation task.

**HAPP import boundary (D-40).** `GlobalProxy` accepts bool or `"true"`/`"false"`: true maps to default PROXY (Global Proxy preset), false to default DIRECT (Global Direct preset), with routing lists still applied as ordered exceptions (HAPP default proxy/direct is the fallback when no rule matches). `RouteOrder` is a dash-joined group order string: accepted permutations of the words `block`, `proxy`, `direct` (e.g. `block-proxy-direct`, `block-direct-proxy`, `proxy-direct-block`, `proxy-block-direct`, `direct-proxy-block`, `direct-block-proxy`); each group covers its Sites+Ip lists, first matching group wins, repeats are ignored, and input array order inside a group is preserved in provenance. If `RouteOrder` is absent or unrecognized, the importer must not guess: the official HAPP default profile omits it and public secondary sources disagree on the default, so it is flagged as requiring explicit confirmation/order. `DirectSites/DirectIp`, `ProxySites/ProxyIp`, `BlockSites/BlockIp` map respectively to DIRECT/PROXY/BLOCK rule groups; site entries may use native HAPP/Xray forms such as `domain:`/`full:`/`geosite:` and IP entries IP/CIDR/`geoip:`; unsupported matcher syntax is reported/rejected, not reinterpreted. `RemoteDNS*`, `DomesticDNS*`, `DnsHosts`, `FakeDNS` and DNS transport fields are reported as ignored/deferred and not stored as active Phase 6 profile behavior; `UseChunkFiles` is unsupported/deferred; `Geoipurl`/`Geositeurl` are provenance/source checks (non-RoscomVPN or arbitrary URLs are flagged, not fetched); `LastUpdated` is metadata; unknown fields and unsupported syntax are reported/rejected. Phase 6 adds no HAPP runtime engine, no FakeDNS and no DNS settings; Mihomo/sing-box are excluded (D-41).

### 4.6 `state.json` (a hint, not the truth)

```json
{"schema_version":1,"intent":"enabled","config_state":"Applied","last_tx":"tx_…","updated":1795344000000}
```

At startup `state.json` does **not** make the system `ACTIVE`: the state is recomputed from six signals (D-14). Server health and statistics fields are absent from it.

---

## 5. State machines

### 5.1 Subscription

```mermaid
stateDiagram-v2
    [*] --> never_updated
    never_updated --> updating: add/update
    updating --> ok: parse succeeded
    updating --> failed: network/format
    ok --> stale: TTL expired
    stale --> updating: update
    failed --> updating: retry
    ok --> restricted: provider flag
    restricted --> ok: flag cleared
```

Rule: `failed`/`stale` do not delete servers and do not change the active server.

### 5.2 Server health — **not stored (superseded U9)**

The application does not store server availability as a persistent health entity: no `server_health`, no `suspect`/`degraded`/`unavailable` document, no persisted failure history, no `last_working_server` and no separate health model. **Task 188 (D-46/D-47):** automatic selection uses exact native Xray Balancer/strategy behavior over raw Observatory observations (300 s configured probe interval, 5 s timeout, concurrency); there are no manager-side derived availability counters or multi-failure/multi-success thresholds. A single observation updates native `Alive`; `last_try_time` is the probe completion timestamp, not a fixed cycle schedule. Raw Observatory remains the observation source; `alive`/delay is not persisted. The manual preference persists separately; runtime override is lost on Xray restart; automatic backup/return and unavailable-override cleanup are not provided in v1 (D-47 Option B, Task 192). No own probe, timer or daemon is introduced.

The availability source is the standard Xray Observatory through the local gRPC `ObservatoryService.GetOutboundStatus` (OQ-14, variant B, 2026-11-27). The application displays what Xray reports and does not derive its own thresholds.

Observation data is **transient**: it lives in memory with a TTL (per outbound, by its own `last_try_time`; the mixed-freshness rules for the list are in №20 §7.2) and is not saved into `state.json`/`servers.json` as server health. A restart of the application or of Xray does not create an availability history; after a restart the state is "no data" until the first cycle. The service states (`FALLBACK_DIRECT`, `FALLBACK_BLOCK`) are described in №20 §3, belong to the service rather than to a server, and are published as derived (№12 §4.1).

**Criterion:** `state.json`, `servers.json` and runtime contain no server health fields; restarting the application does not create a "health history".

### 5.3 Profile

`draft → saved → applied`; `saved → pending_reconnect` while the VPN is active without a disconnect (D-13); `invalid` — on a validation error, does not replace the working one.

### 5.4 Transaction

`PREPARE → VALIDATE → PREFLIGHT → STAGE → START → APPLY → TRIAL → COMMIT`, with a `ROLLBACK` branch. Unfinished at startup → recovery (document №10 §7.3). **Task 224:** P0 atomically captures the previous applied policy generation and acquires the Policy Manager transaction lease before journal persistence; runtime Intent is authoritative from `settings.json` and is never forced to enabled; a failed automatic recovery leaves the journal in `recovery_failed` and prevents VPN component startup (Core stays DEGRADED/not ready) until explicit admin recovery and Core resume succeed. **Task 223 (P0–P8):** durable operation states are `preparing`, `validating`, `preflight`, `staging`, `starting`, `applying`, `trial`, `committing`, `committed`, `rolling_back`, `rolled_back`, `failed`, `rollback_failed`, `recovery_failed`; phase results persist PASS/FAIL/SKIPPED with reason (`P2` initial `SKIPPED / NO_RUNNING_MANAGED_XRAY`; `P6` success `READY_LOCAL` bound to operation, candidate revision/config hash and applied policy generation). P6 `READY_LOCAL` is local runtime readiness only and is never proof of external VPN connectivity. `tx/journal.json` records phase/operation/target/previous identity, result/error and S-5 recovery outcome; `last-good/<id>.json` is a complete confirmed snapshot; `tx/previous-*.json` holds rollback/recovery backups; v2 `settings.confirmed.json` is the single Commit marker. At most one automatic recovery attempt runs per daemon start (S-5). Phase 6 closure: the journal/last-good records the desired and last successfully applied policy generation, applied snapshot hash, listener-ready fact, and rollback/emergency outcome. Policy apply failure preserves/restores the last applied generation; no previous working policy → VPN inactive and never reported active; failed restoration → `DEGRADED/POLICY_EMERGENCY` with critical error, no silent interception removal or DIRECT transition; `direct_on_failure` is not used for transaction/Policy Manager failure (D-23). `WAN_DOWN` is a separate state and never triggers DIRECT fallback. Desired policy, applied policy, engine state, raw/derived server health and fallback are distinct fields. No policy or transaction fields are persisted for a failed apply as if successful.

### 5.5 Device (Phase 5)

**Record lifecycle:** `absent → present` on first valid observation or explicit API reference to an existing persisted record; `present → deleted` only through admin `devices.delete` when presence is confirmed `offline`; there is no automatic `forgotten`, TTL, cleanup or tombstone transition. `merged` does not exist (neither automatic nor manual MAC merging).

**Presence classification (dynamic, not persisted):**
```text
online  = at least one fresh positive observation in the current refresh
unknown = no fresh positive observation and at least one discovery source is unavailable (or LAN scope unavailable)
offline = no fresh positive observation and no discovery source is unavailable
```
Stale hints (DHCP lease, `STALE`/`PERMANENT`/`NOARP` neighbour, unauthorized hostapd client) and source state `not_installed` do not create fresh positive evidence. A source failure never transitions a device to offline; a successful empty source is not a failure.

**Temporary DIRECT overlay:** removed completely from v1/Phase 5 by D-21. There is no temporary state, timer, clock-trust state, hotplug handler, runtime marker or transition. See `analysis/20` §6 and `analysis/14` D-21.

---

## 6. Limits and storage

| Object | Limit | Rationale | Status |
|---|---|---|---|
| Servers | 512 | RAM/startup time | [П], to be verified |
| Subscriptions | 16 | practice | [П] |
| Profiles | 64 | practice | [П] |
| Devices | 256 | DHCP pool/typical LAN; fixed v2 limit; host tests cover registration/limit; target record-limit stress not performed and remains an accepted residual verification risk (`analysis/14` §1.9) | [У] implemented; accepted |
| Offline device retention | indefinite; no TTL | D-19: records remain until explicit offline deletion | [У] implemented |
| Offline cleanup / device tombstone | none | **superseded by D-19**: no 90-day cleanup candidates, no 30-day device tombstone | [У] |
| Server tombstone | none | **superseded under U9**: `srv_id` is per current set, not cross-set persistent identity; removed server assignments are deleted, no tombstone is kept | [У] U9 |
| UDP allowlist: entries | 256 | rule size | [П] |
| Logs | 3 files × 1 MB + one compressed archive per file | RAM (`/var` is tmpfs) | [У] O-2; RAM use is W-15 |
| Rotation threshold | 1 MB, fixed | temporary space for the copy and compression | [У] O-2; not configurable |
| Archived copies per file | 1 | flash space | [У] |
| Audit: entries | 20 000 + rotation | flash | [П] |
| Backup | ≤ 1 MB | composition per D-10 | [П], W-08 |

On overflow — a refusal with a clear error, without silently deleting user data. The rotation threshold is approved (O-2) and is not a user setting: there is no value range and no arbitrary value is substituted; actual flash and RAM consumption remains W-15 verification.

---

## 7. Backup and restore (D-10)

**Composition:** `settings.json`, `subscriptions.json`, `servers.json`, `profiles.json`, `assignments.json`, `devices.json`, `schema.json`.
**Excluded:** GeoIP/GeoSite, logs, `/tmp`, runtime, any temporary files, `audit.jsonl`, `last-good/`, `backup/`.
**Format:** `tar.gz` with `manifest.json`:

```json
{"schema_version":1,"created":1795344000000,"app_version":"…","files":["…"],"sha256":"…"}
```

**Rules:**
1. The archive is not encrypted (D-10), mode 0600, the UI warns about secrets.
2. Restore validates `schema_version` and hashes; an incompatible version → refusal with a reason.
3. Restore does not activate the configuration automatically: after an import an `apply` with validation is required.
4. An automatic copy of the current state is created before a restore.
5. A restore does not overwrite the audit and does not change OpenWrt system files.
6. The archive contains no DNS files and no Blocklists lists.

---

## 8. Xray logs and settings audit

### 8.1 Three rotated files — three approved logs in the UI

| Aspect | Rule |
|---|---|
| Files | `vpnmanager.log` (daemon application log), `access.log` and `error.log` (Xray logs) are all visible read-only in the LuCI Logs page and the logs API; names are fixed, paths are never supplied by the caller (Task 146) |
| `logLevel` | standard Xray values: `debug`, `info`, `warning`, `error`, `none` |
| Viewing | the last 20 / 50 / 100 lines |
| Display time | all user-visible timestamps use `DD.MM.YYYY HH:mm:ss UTC±H[:MM]` (or `UTC`) from the shared `datetime.js` helper; the router timezone is the single active `luci.getTimezones` zone with explicit UTC fallback; API/stored timestamps and raw Xray log lines are unchanged (Task 146 follow-up, `277cdd7`) |
| Rotation | standard `logrotate`, a dedicated project configuration file, daily run |
| Directives | `daily` + `minsize 1M`; `size` is not used, so the daily interval is not overridden |
| Threshold | fixed 1 MB for each of the three files (O-2); not a setting and not exposed in the UI or the API |
| Archive | exactly one compressed copy per file; replaced on the next rotation |
| Mode | `copytruncate`; Xray is not restarted |
| Manual clearing | absent |
| Rotation error | recorded in diagnostics; the source log is not damaged and Xray is not stopped |

**Limitations that must not be glossed over:**
1. `daily` + `minsize` means: rotation no more than once a day and only if the file exceeded the threshold. The `daily` + `size` combination is forbidden: `size` overrides the time interval.
2. `copytruncate` copies the file and then truncates it. Between the copy and the truncation there is a short window in which some new records may be lost. Zero loss is not promised.
3. The copy and compression need temporary space; if space runs out, rotation fails with an error and the source log stays intact.

**Corrective implementation note (Tasks 140 and 144).** The package ships `/etc/logrotate.d/vpnmanager` (0644) with one stanza for the three files, `daily`, `minsize 1M`, `compress`, `rotate 1`, `copytruncate`, `missingok`, `notifempty`, and declares the `logrotate` package dependency. The package also installs exactly one marked line in `/etc/crontabs/root` (`0 4 * * * /usr/sbin/logrotate /etc/logrotate.d/vpnmanager >/dev/null 2>&1 # vpnmanager-logrotate`) through the standard OpenWrt `crond`; unrelated entries are preserved, duplicates are collapsed, and removal deletes only the owned line. A running cron service is reloaded; a stopped service is not started. No project daemon, timer or custom rotation path is added. **Task 146 follow-up target result (16.12.2026):** real rotation via the exact marked command with `logrotate 3.22.0-r1` rotated three >1 MB logs into valid `.1.gz` archives, truncated active files in place with unchanged inodes and unchanged `vpnmand` PID, and API reads stayed bounded before/during/after; a temporary unrelated cron line was executed by `crond` and preserved alongside the single marker. Xray was stopped, so its PID check is N/A. With no `/var/lib/logrotate.status`, the first `daily` invocation initializes state and skips until the next day; the test simulated the next daily run by dating prior state entries. Flash/RAM measurement and rotation while Xray runs remain open. Real browser verification also fixed the `logEl.attrs.style` Major DOM defect (`style.cssText`) and source-switch refresh timestamp Minor; see `analysis/146` §7. **Task 146 follow-up UI time (17.12.2026, `277cdd7`):** Logs metadata/rotation/refresh/stale timestamps, Overview `observed_at` and Subscriptions `updated_at` are formatted by one shared LuCI baseclass helper in the router timezone from `luci.getTimezones` active zone, with explicit UTC fallback; API/stored values and raw Xray log lines stay unchanged. Real Chrome on AX3000T verified the display with browser timezone overrides; see `analysis/146` §8. **Rotation timestamp corrective (17.12.2026, `19da809`):** logrotate records router-local wall time in `/var/lib/logrotate.status`; `logs.get_rotation.last_run` now converts that wall time through the OpenWrt `/etc/TZ` POSIX timezone to the actual RFC 3339 instant with offset (`2026-12-16T20:00:00+03:00` for local `20:00` MSK) instead of treating it as UTC through Go `time.Local`. Missing/invalid status entries keep the existing skip behavior and missing/invalid `/etc/TZ` keeps the `time.Local` fallback. File format, rotation policy, raw logs and UI formatter are unchanged; see `analysis/146` §9.

**Where masking applies.** The artifacts differ and do not share a single rule:

| Artifact | Created by | Masking |
|---|---|---|
| `vpnmanager.log` | `vpnmand` | before writing: sensitive keys, secret query pairs, bearer tokens, UUIDs and credential-bearing or proxy URIs |
| `access.log`, `error.log` | the Xray process | not performed by the application at write time — it is not in the write path; raw logs are treated as sensitive |
| `logs.tail` response and display of the last lines in the UI | the application | bounded read (maximum 100 lines, 256 KiB) plus the same targeted credential/UUID redaction applied to returned lines; raw Xray files are not rewritten and are still treated as sensitive |
| settings audit | the daemon | before writing: tokens, UUIDs, keys, passwords, private parameters |
| status snapshot and application error text | the daemon | before writing and before showing the preview |
| diagnostic export | the daemon | when it is built, before the preview (REQ-171) |

IP masking **does not remove domain names**: in `access.log` destination names and addresses are present by definition. Including its content in an export is therefore governed separately (REQ-171) and is not done by default.

**Diagnostic export (U9-H).** The composition is fixed: a snapshot of `status` and the signals, the Xray and firmware versions, the configuration without secrets, the rotation result, the last N lines of `error.log`. `access.log` is **not included** by default: it contains destination addresses and domains. The export runs only on an explicit user action, with a preview and confirmation; there is no automatic sending and no network recipient. IP masking **does not remove domain names** — those are removed or generalized separately (№20 §7.1, REQ-171).

### 8.2 Settings audit

JSONL, append-only: `seq`, `ts`, `actor` (the verified subject), `source` (`luci|import|automatic|recovery|api`), `object`, `field`, `old`, `new`, `result`, `undoable`, `tx_id`.
**Rules:** secrets are masked before writing; Undo is possible only for `undoable` entries and only when there are no dependencies; a critical automatic rollback is a separate record type, not an Undo. The audit is not rewritten after the fact and is not deleted by the user through the UI (rotation only).

Before appending or rotating, the Audit Writer validates every non-empty record in the active `audit.jsonl`: valid JSON, decodable `Entry`, required fields, allowed `source`, RFC3339 `ts`, positive and strictly increasing `seq`. Required JSON types are `seq` integer, `ts`, `actor`, `source`, `object`, `field`, `old`, `new` and `result` strings, and `undoable` boolean; `tx_id` is optional. Exact top-level field names are case-sensitive. Missing required keys, JSON `null`, values of incorrect JSON types, unknown fields, case-variant field names, and duplicate top-level JSON keys are rejected. If present, `tx_id` must be a JSON string; `null` and other non-string values are rejected. The final `Entry` is constructed only from the validated values. Empty `old` and `new` strings and `undoable: false` remain valid. An invalid or inconsistent active journal returns `VM_ERR_STORAGE` and leaves `audit.jsonl` and `audit.jsonl.1` unchanged; no record is appended and no rotation occurs.

**Device Manager audit entries (Phase 5).** Existing settings audit (`audit.jsonl`, JSONL append through Storage, bounded by 20 000 entries with rotation to `audit.jsonl.1`) only; no separate device event history. Rename, permanent mode change and offline deletion record the verified SID actor and `source` (`luci` for an authenticated ubus session, `api` otherwise). `object` identifies the device (`device:<mac>`); `field` is `label`, `mode` or `record`; old/new values are setting values only. No IP address, hostname, source output, discovery metadata or secret is written to audit. A delete entry records only that the complete device record is deleted. If the audit write is not published after the device write, Device Manager restores the previous `devices.json` bytes and returns `VM_ERR_STORAGE`; the message and log state the actual restore outcome (confirmed restore, restore published without confirmed durability, or failed restore with the change still stored). If the audit write is published without confirmed durability, the device change is kept so both visible files agree, and `VM_ERR_STORAGE` reports the unconfirmed durability. `devices.json` and `audit.jsonl` are not written in one atomic transaction. Temporary DIRECT audit events do not exist (D-21).

**Audit is not an event journal.** There is no general application event feed, no `JournalEvent` and no ring-buffer flash journal in v1. The transient ubus events `state`/`intent`/`config`/`operation` serve only to update the current status and progress and are not history.

### 8.3 Statistics — **excluded (superseded U9)**

Traffic statistics, `hourly`/`daily`/`total` aggregates, CSV/JSON export, anomalies and RAM/CPU/conntrack monitoring are not implemented in v1 (№17 §15, №22 §4). There are no `stats/` files, no `StatAggregate` entity and no corresponding fields.

## 9. Migrations

- `schema_version` in every file; at startup — validation and sequential migrations.
- A migration is atomic: copy → transform → validate → replace; on error — roll back to the copy and refuse to start with a clear error.
- Downgrading is not supported: an old daemon must not read a new file (version check).
- A backup is created automatically before a migration.
- Unknown fields of earlier versions (including `monitor`, `recovery`, `udp.mode`, `dns.*`, `server_health`, `last_working_server`, `identity_fields`, `credential_fingerprint`, `proxy_fallback`) are not carried over.
- Task 134 adds only optional fields to the existing version-1 server and subscription documents. No migration step is needed; a partially written or unreadable file still follows the atomic-write and compensation rules of §2. A failed migration or write keeps the original files.

**`devices.json` migration to schema version 2 (Phase 5).** Schema version 2 remains justified because it both removes obsolete group/profile/temporary/observation fields and changes the persistent model to identity, label and permanent mode only. A missing `schema_version` or `schema_version=1` is treated as the previously documented device schema and migrated once by Device Manager at startup before requests are served:
1. Back up the original file atomically (for example `devices.json.pre-migration` in `/etc/vpnmanager/`, mode `0600`); a backup failure stops the migration without changing the original.
2. Transform each record: validate and normalize `id` (canonical MAC); keep unique valid records; map `mode` `default` → `follow` and keep `follow`/`always_direct`; reject an unknown mode rather than guessing; keep `label` (trim/validate; invalid content causes migration failure); drop all obsolete `temp_direct`/`expires_at`/overlay fields without changing `mode`; log a sanitized migration notice. Drop superseded `group`, `profile_id`, `first_seen`, `last_seen`, `group_id` and any old statistics/DNS fields; they are not restored or transformed into assignments. A duplicate `id`, conflicting record data or ambiguous duplicate JSON keys stop migration (no merge, no silent data loss).
3. Atomic copy → transform → validate → replace. On any error keep the original file intact (and the backup) and refuse Device Manager reads/writes with `VM_ERR_STORAGE`; never return an empty list and never write a partial new file. A newer `schema_version` is refused (no downgrade). A backup write that is published without confirmed durability stops migration without replacing the original; a v2 publication that is published without confirmed durability returns `VM_ERR_STORAGE` and the v2 file is visible on the next start (`analysis/11` §7.9).
4. Preserve all user settings that still exist: label and permanent mode. Old Temporary DIRECT, group/profile/tombstone fields are explicitly superseded, not user settings carried into v2.

Device Manager reads and validates `devices.json` under its mutex for each operation; refreshes and unchanged mutations never write, and writes occur only on persistent change (§4.4). A corrupt or unreadable `devices.json` is not replaced by defaults automatically: the original is preserved, `VM_ERR_STORAGE` is returned, and Policy Manager must not reconcile as if the device set were empty.

---

## 10. What requires verification

| Parameter | Dependency | Status |
|---|---|---|
| Entity limits | RAM, startup time | [Т] |
| Backup size | W-08 | [Т] |
| Rotation threshold and directives, flash space | W-15 | [Т] |
| `fsync`/`rename` behaviour on overlay | platform | [Т] |
| ACL/ubus schema compatibility | T-05 | **PASSED within the W-11 scope** (13 objects/48 methods, №69 §17.4, №70); residual L-2 (login with the ACL file) — [Т] |
| Exact match of the normalized configuration on update | W-05 | [Т] |
| Device discovery sources on AX3000T (DHCP lease format, `ip neigh` states, hostapd/iwinfo ubus, optional `bridge` FDB, LAN scope) | Phase 5 implementation; scenarios 162–178 | source-verified in OpenWrt 25.12.6; **target-verified within the `analysis/180` scope** (`dhcp_leases`, `neighbors`, `wifi` OK; `bridge_fdb` `not_installed`; state `limited`); controlled mutation and other retained risks are recorded in `analysis/14` §1.9 |
| Temporary DIRECT | removed by D-21; historical scenarios 185–199 | not applicable; no implementation or tests |
| Device file migration and atomic write counts | Phase 5 implementation; scenarios 196–212 | host tests executed 2026-12-21; target persistence/restart verified (`analysis/180`), while real router-side v1 migration and aggregate limit/flash stress remain accepted residual verification risks (`analysis/14` §1.9) |

---

## 11. U9 settings

| Field | Where | Type | Default | Note |
|---|---|---|---|---|
| `strategy` | candidate; confirmed `settings.json` when committed | enum | `random` | `random`, `roundRobin`, `leastPing`, `leastLoad`; user edits target the candidate only |
| `selection_mode` | `settings.json` | enum | `auto` | `auto` or `manual` |
| `manual_server_id` | `settings.json` | string/null | `null` | reference to a `srv_id` of the current set |
| `direct_on_failure` | `settings.json` | bool | `true` | when `false` — `fallbackTag` = `blackhole` |
| `subscription.autoupdate.enabled` | `settings.json` | bool | `false` | — |
| `subscription.autoupdate.interval_hours` | `settings.json` | enum | `24` | 6 / 12 / 24 |
| `logs.level` | `settings.json` | enum | standard Xray value | `debug`, `info`, `warning`, `error`, `none` |
| ~~`logs.rotate_size_mb`~~ | — | — | — | **removed** (O-2): the threshold is fixed at 1 MB for all three files and is not configurable |
| `udp.allowlist` | `settings.json` | array | empty | ports and ranges; UDP outside the list is DIRECT |

**Removed fields (superseded):** `monitor`, `recovery`, `udp.mode`, `blocklist_set`, `temp_blocklist_off`, `server_health`, `last_working_server`, `identity_fields`, `credential_fingerprint`, `proxy_fallback`, DNS settings (`dns.*`), `logs.manual_clear_keep_lines`, `logs.rotate_size_mb`, `server_priority`.

**Task M-05 connection class (D-56) — runtime-only:** no persistent schema field, file, migration, timeout or counter is added. The effective per-connection class (`DIRECT`/`PROXY`/`BLOCK`) is stored only in Linux conntrack mark bits `0x30000000` owned by the Policy Manager (`0x10000000`/`0x20000000`/`0x30000000`), with non-project bits preserved; packet fwmark `0x1000` remains a separate policy-routing mark. The class exists only for the lifetime of the kernel conntrack entry; no conntrack metadata is persisted or exposed through the settings/device models, and there is no conntrack monitoring data. A routing-policy/profile Apply (revised D-56, Task 262) restarts Xray and may interrupt established connections; apply state and rollback remain owned by the existing Transaction Manager, not by persisted connection records; recovery failure remains fail-closed for PROXY traffic.

**Checks during migration:** unknown fields of earlier versions are not carried over; a `manual_server_id` reference to a missing server is reset to `auto`; a `strategy` value outside the list is replaced with `random` and recorded in the audit.
