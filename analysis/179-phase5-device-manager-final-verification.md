# Phase 5 — Device Manager Final Verification and Audit Follow-up

| Parameter | Value |
|---|---|
| Date | 2026-12-21 |
| Scope | Recheck of Reports 177–178 against the source, persistence/audit transaction reassessment, corrections, host and race verification, final independent audit and target verification procedure |
| Branch / baseline | `work`; Phase 5 implementation commit `5b953dba2be06c622a85e2e3f03511a3ab9e03be`; corrections commit `a927b29dfe13f24a5bde440d5d10caa801c843d1`; this report is committed by the follow-up documentation commit reported in the owner-facing final message |
| `main` / `origin/main` | `2721d068f1c93a2056fdc319aedc0c709590647f` (unchanged) |
| Phase 5 status | Implemented on `work`, host-tested and race-tested on Linux; target validation **BLOCKED** (not executed); **not accepted, not release-ready** |
| Final status | `READY FOR OWNER REVIEW` |

## 1. Recheck of Reports 177 and 178

The source, tests, ACL, LuCI view and documentation were inspected directly; the
reports were not treated as proof.

Verified in the current source:

- Bridge-FDB parsing discards invalid/multicast/malformed rows without failing
  the source; only dynamic `master br-lan` unicast rows remain supporting hints
  (`internal/devices/discovery.go` `parseBridgeFDB`).
- Wi-Fi hostapd keys are canonicalized before the authorization override; a
  per-interface double failure returns `unavailable` rather than hiding the
  failed AP behind another AP (`internal/devices/discovery.go`
  `WiFiSource.Collect`, `parseHostapdClients`). OpenWrt 25.12 hostapd
  `get_clients` returns `auth`, `assoc` and `authorized` booleans for each
  client, so the `assoc`/`authorized` checks match the platform object.
- Duplicate JSON keys, duplicate MACs, unknown v2 fields, invalid labels/modes
  and malformed JSON are refused without overwriting (`internal/devices/manager.go`
  `rejectDuplicateKeys`, `parseSchemaV2`, `migrateLocked`).
- Concurrent `list` callers share one in-flight refresh; no polling loop exists
  (`internal/devices/manager.go` `List`).
- The four-method registry and ACL surface, SID-only authorization, permission
  flags, strict API arguments, LuCI controls and Temporary DIRECT absence were
  rechecked; tests assert behaviour rather than only exit status.

### 1.1 Remaining defect found and fixed

The previous report accepted rollback failure only as a residual risk. Recheck
found a concrete defect in how Storage write outcomes were handled:

- `devices.json` writes used `WriteAtomic` and converted every error to
  `device storage cannot be written`. A directory-sync failure after `rename`
  (Storage `WritePublishedUnconfirmed`) means the new content is already visible;
  it was falsely reported as not written, and no audit entry was written.
- After a successful rollback following an audit failure, the returned error text
  still said the device change "was saved". A failed rollback was not logged with
  the documented sanitized fields.
- The settings-audit writer discarded the publication outcome, so Device Manager
  could not distinguish an audit entry that was not written from one that was
  published without confirmed durability.

Fixed in commit `a927b29dfe13f24a5bde440d5d10caa801c843d1`:

- Device Manager now reads `WriteAtomicOutcome` for device writes, list
  registration, migration backup/publication and rollback. Storage errors keep
  their publication state and never describe a published file as unchanged.
- Audit writer reads `WriteAtomicOutcome` for append and rotation, wraps
  published-unconfirmed errors as `storage.PublishError`, and reports the actual
  file outcome; a failed rotation leaves the current `audit.jsonl` untouched.
- Mutation failure messages state the actual result: pre-publication failure,
  device published with audit ok but unconfirmed durability, audit not written
  with confirmed restore, restore published without confirmed durability, restore
  not published with the change remaining stored, or audit published without
  confirmed durability with the device change kept so both visible files agree.
  No path claims rollback succeeded when it did not.
- Rollback failures and published-unconfirmed audit writes are logged with
  sanitized `mac`, `field` and error fields; no secrets, IP or hostname.
- Focused outcome tests were added in `internal/devices/devices_test.go` and
  `internal/audit/audit_test.go` using a narrow store wrapper; no production
  fault-injection flag was added.

## 2. Persistence and audit transaction reassessment

### 2.1 Storage guarantees inspected

`internal/storage` provides a single-file atomic replace: temporary file in the
same directory, write, chmod, file fsync, close, rename/link publish, directory
fsync. `WriteAtomicOutcome` distinguishes `WriteNotPublished`,
`WritePublishedUnconfirmed` and `WritePublished`. `WriteAtomic` wraps the
unconfirmed case in `PublishError`; `IsPublished` detects it through an error
chain. `WriteAtomic` explicitly does not provide a multi-file transaction.

`internal/txn` is the Phase 6 Transaction Manager stub for staged configuration
apply; every method returns `VM_ERR_UNSUPPORTED`. It is not a data-file
transaction engine and using it here would add a new journal/recovery subsystem
without a proven gap. Other data writers (`internal/profiles`,
`internal/subscriptions`, `internal/engine`) use the same single-file outcome
contract with compensation, not a database or journal.

No existing Storage mechanism gives cross-file atomicity for `devices.json` and
`audit.jsonl`. The Device Manager now uses the strongest available existing
mechanism: outcome-aware writes, compensation, accurate errors and logs. No new
journal, database, daemon, timer or recovery subsystem was added, and no
cross-file atomicity is claimed.

### 2.2 Resulting failure behaviour

| Failure point | Visible state | API result | Notes |
|---|---|---|---|
| Device write fails before rename | Previous `devices.json` intact | `VM_ERR_STORAGE` | No audit written |
| Device write published, directory sync failed; audit succeeds | New device state and audit entry visible | `VM_ERR_STORAGE` | States published/unconfirmed durability, never "cannot be written" |
| Device durable; audit not written; rollback durable | Previous device bytes restored | `VM_ERR_STORAGE` | States previous settings were restored |
| Device durable; audit not written; rollback published, sync failed | Previous device bytes visible | `VM_ERR_STORAGE` | States restored without confirmed durability; warning logged |
| Device durable; audit not written; rollback not published | New device state remains visible, no audit entry | `VM_ERR_STORAGE` | States change remains stored and could not be rolled back; warning logged |
| Device durable; audit entry published, sync failed | New device state and audit entry visible | `VM_ERR_STORAGE` | Device change kept so visible files agree; states unconfirmed durability |
| List registration published, sync failed | New records visible | `VM_ERR_STORAGE` | States new records published with unconfirmed durability |
| Migration backup not published | v1 original intact | `VM_ERR_STORAGE` | Migration stops before replacing the original |
| Migration backup published, sync failed | Backup visible, v1 original intact | `VM_ERR_STORAGE` | Migration stops; retried on next start |
| Migration v2 published, sync failed | v2 file visible | `VM_ERR_STORAGE` | Next start reads v2 |
| Audit rotation fails before publication | `audit.jsonl` unchanged | `VM_ERR_STORAGE` | No entry written |

**Accepted residual risk (cross-file).** If the device write is durable, the
audit write is not published, and the restore write is also not published (for
example a read-only filesystem or I/O failure), the device change remains stored
without an audit entry. The API returns `VM_ERR_STORAGE` stating that the change
remains stored and could not be rolled back, and a sanitized warning is logged.
Recovery is manual: inspect `/etc/vpnmanager/devices.json` and `audit.jsonl`.
No automatic repair, journal or recovery subsystem is introduced. A
published-unconfirmed audit rotation or audit append also cannot be rolled back
as a cross-file transaction; its visible state and error are reported honestly.

## 3. Scope protection

Settled decisions remain unchanged: exactly `follow` and `always_direct`; MAC is
identity; Temporary DIRECT is absent from active code, API, ACL, UI, model and
tests; no groups, MAC merge, profile assignment or bulk operations; offline
records retained indefinitely with no TTL/tombstone; no automatic cleanup;
Device Manager owns no firewall, nftables, routing, fwmark, DNS or Xray change;
Policy Manager remains the sole networking owner; no new daemon, timer or
polling loop. SIGHUP handling is unchanged. No traffic interception or
per-device routing enforcement was implemented.

## 4. Host-side verification (final code)

Executed on 2026-12-21 against commit `a927b29dfe13f24a5bde440d5d10caa801c843d1`
(plus the documentation commit that contains this report; documentation only).
The development host is Windows with Go 1.27.4.

| Check | Result |
|---|---|
| `go test ./internal/devices ./internal/audit ./internal/api ./internal/ubus` | PASS |
| `go vet ./...` | PASS |
| `gofmt -l internal cmd tools` | PASS (no output) |
| `git diff --check` | PASS |
| `go test ./...` | All packages PASS except `cmd/vpnmand`: 3 tests fail on Windows because kernel `flock` is unavailable (`xray.lock: kernel flock is not available on this platform`), state stays `DEGRADED`. Unrelated: `internal/xray` is unchanged by Phase 5. |
| `node tools/luci/check-devices.js` | PASS |
| `node tools/luci/check-artifacts.js` | PASS |
| `node tools/luci/test-artifacts.js` | PASS (5 pass, 0 fail) |
| `node tools/luci/check-rpc-contract.js` | PASS |
| `node tools/luci/check-ui-hygiene.js` | PASS |
| `node tools/luci/check-datetime.js` | PASS |
| `node tools/luci/check-profiles-assign.js` | PASS |
| `node tools/luci/check-profile-state.js` | PASS |
| `node tools/luci/check-logs.js` | PASS |
| `node tools/luci/check-rpc-errors.js` | FAIL at pre-existing overview assertion `no error on success`. Evidence: the script, `overview.js` and `profiles.js` were last changed before Phase 5 (`a2f2245`, `748dee0`, `6980be9`) and are not in the Phase 5 diff; Phase 5 does not touch them. Not fixed outside scope; unrelated to the Devices view. |
| `make fmt-check` | Not available on the Windows host (`make` absent); direct `gofmt -l` passed. |

### 4.1 Race testing in WSL2

WSL2 Ubuntu 24.04 had GCC (`/usr/bin/gcc`), Go 1.27.4 and the clean repository
`~/work/vpn-manager-openwrt`. The repository was updated only through Git:
`git fetch origin`, fast-forward `work` to `origin/work`, verified `HEAD` equals
`a927b29dfe13f24a5bde440d5d10caa801c843d1`, then ran:

```
env -u GOOS -u GOARCH -u CC CGO_ENABLED=1 go test -race -count=1 \
  ./internal/devices ./internal/audit ./internal/api ./internal/ubus
```

Result: PASS for all four packages, no race reported. No source was edited in
WSL; the race run used the exact pushed commit.

### 4.2 Existing failures and platform limitations

1. **`cmd/vpnmand` Windows flock failures.** Three tests fail on Windows because
   kernel `flock` is unavailable (`TestFirstStartPublishesSettings`,
   `TestRuntimeSnapshotDoesNotTouchSettings`, `TestRestartRecomputesState`).
   Not caused by Phase 5 (`internal/xray` unchanged); not present on the Linux
   target platform; no product defect demonstrated; not fixed outside scope.
2. **`check-rpc-errors.js` overview failure.** Pre-existing and unrelated to
   Phase 5 (files unchanged since before Phase 5); the script does not cover the
   Devices view. Reported honestly, not suppressed or fixed outside scope.
3. **Host tool gaps.** `make` and GCC are absent on Windows; `make fmt-check` was
   replaced by direct `gofmt -l`, and race testing was performed in WSL2 as
   described above.

## 5. Target-router verification procedure (AX3000T, OpenWrt 25.12.6)

**Status: BLOCKED — NOT EXECUTED.** No AX3000T authorization window was
requested or granted for this follow-up. No router command below was run. Host
and race tests do not claim target verification.

### Safety and authorization

- Obtain a valid rpcd session SID from an authenticated LuCI session or
  `ubus call session login` with existing credentials. Keep the SID out of
  shell history, logs and reports; `vpnmanager.devices` requires a valid SID
  even for local root.
- **Read-only:** all inspection, `list`, ACL probes that are denied, and
  comparison commands below.
- **Writes flash or changes configuration:** creating/modifying `devices.json`,
  v1 migration fixture, `cp` backup/restore in `/etc/vpnmanager`, rename,
  `set_mode`, `delete`, `/etc/init.d/vpnmanager restart`.
- **Disruptive network operations:** stopping/restarting Wi-Fi/hostapd, `wifi
  down/up`, `wifi reload`, changing firewall/network settings, rebooting. These
  require an explicitly approved safe window and must not be run casually.
- Back up user data before writes: `cp /etc/vpnmanager/devices.json
  /tmp/devices.json.bak` if it exists, and restore after test fixtures. Use a
  test router or approved window only.

### 5.1 Read-only discovery and classification checks

```
cat /tmp/dhcp.leases
ip neigh show
ls /sys/class/net/br-lan/brif
[ -x /sbin/bridge ] && /sbin/bridge fdb show || echo "bridge tool absent"
ubus list 'hostapd.*'
ubus call iwinfo devices
IFACE=phy0-ap0
ubus call hostapd.$IFACE get_clients
ubus call iwinfo assoclist "{\"device\":\"$IFACE\"}"
ubus call vpnmanager.devices list "{\"ubus_rpc_session\":\"$SID\"}"
```

Check that:

- `discovery.sources` names `dhcp_leases`, `neighbors`, `wifi`, `bridge_fdb`
  with sanitized status/reason; `bridge_fdb` absent is `not_installed` and
  `discovery.state` is `limited`, not `degraded`.
- A client with a fresh `REACHABLE` LAN neighbour or associated/authorized
  hostapd client is `online`; DHCP lease only, `STALE`/`DELAY`/`PROBE` neighbour,
  unauthorized hostapd client or dynamic FDB only is `offline` (or `unknown`
  when discovery is degraded), never `online`.
- WAN neighbours, router-owned MACs, multicast/broadcast and `self` bridge rows
  are absent; bridge ports from `brif` are included.
- Confirm the target's actual bridge name and port list; if `br-lan` differs,
  record it as a target configuration finding (spec assumes AX3000T default
  `br-lan`).
- `devices.json` mtime/hash does not change on repeated `list` with unchanged
  records, and a known offline record remains listed.

### 5.2 Partial source failure and `unknown`

In an approved disruptive window, stop one Wi-Fi AP/hostapd instance (this
disconnects its clients) or otherwise make one source unavailable, then call
`list`:

- `discovery.state` is `degraded` with a sanitized reason (for example
  `call_failed`, `read_failed`, `timeout`, `lan_scope_unavailable`,
  `parse_error`).
- Devices without fresh positive evidence become `presence="unknown"` in the
  `offline` section, `deletable=false`; no persisted record is deleted or
  rewritten, and no mass transition to `offline` occurs.
- Restore the source and confirm classification recovers.

### 5.3 ubus access and rpcd ACL

Use separate read-only, control and admin sessions/accounts:

- read: `list` succeeds; `rename`, `set_mode`, `delete` return
  `VM_ERR_FORBIDDEN`.
- control: `list`, `rename` and `set_mode` succeed; `delete` returns
  `VM_ERR_FORBIDDEN`.
- admin: `delete` is accepted for a confirmed-offline device and refused for
  online/unknown devices with `VM_ERR_CONFLICT`.
- A call without a SID, with an invalid SID, or with a forged `user`/`actor`
  field fails closed with `VM_ERR_FORBIDDEN`.
- Check `ubus call session access` or the RPC response for each group; verify
  the ACL file installed at `/usr/share/rpcd/acl.d/luci-app-vpnmanager.json`.

### 5.4 Storage creation, migration, persistence (writes flash)

- **Initial creation:** with no `/etc/vpnmanager/devices.json`, connect a client
  and call `list`. The file is created once with `schema_version: 2`, only
  canonical MAC `id`, `label: ""` and `mode: "follow"`; directory mode `0700`,
  file mode `0600`; no `last_seen`, `first_seen`, `temp_direct`, `expires_at`,
  observations or dynamic fields.
- **Refresh:** repeated `list` with no new MAC leaves file size/mtime unchanged;
  no `.tmp-*` files remain in `/etc/vpnmanager`.
- **v1 migration (test router only, approved window):** stop the service; save
  the current file; write a documented v1 fixture with `default` mode plus
  obsolete `group`/`profile_id`/`temp_direct` fields to
  `/etc/vpnmanager/devices.json`; start the service. Verify
  `devices.json.pre-migration` equals the original bytes, the v2 file keeps
  valid labels and modes (`default` → `follow`, `always_direct` preserved),
  obsolete fields are gone, and a malformed/duplicate-key fixture is refused
  without overwriting. Restore the saved file afterwards.
- **Persistence across restart:** `/etc/init.d/vpnmanager restart`; verify the file
  hash and content are unchanged, labels/modes survive, and no write happens at
  startup or on the first `list`.
- **Rename/mode/delete:** perform each through LuCI/`ubus call` with a session;
  verify `devices.json` changes once per real change and
  `/etc/vpnmanager/audit.jsonl` gains one entry with verified actor, source,
  device object, field and old/new values only (no IP/hostname/secrets).
  Repeating the same rename/mode causes no write and no audit entry. Delete is
  accepted only for confirmed-offline devices; a rediscovered MAC returns with
  `label=""`, `mode="follow"`.
- **Flash/resource impact:** compare file mtime/size and `logread`; check no
  polling/timer traffic and no repeated writes on refresh. Measure daemon memory
  and CPU before/after the checks.

### 5.5 Real browser LuCI

Log in as read-only, control and admin users in a real browser:

- Online section appears before Offline; unknown devices are labelled inside
  Offline and have no Delete button.
- Cards show display name, MAC, IP when known, hostname when known and permanent
  mode; Always DIRECT explanation states VPN bypass, standard OpenWrt DNS and no
  blocking; MAC randomisation note is present.
- Read-only sees no rename/mode/delete controls; control sees rename/mode; admin
  sees Delete only for confirmed-offline devices; backend enforces the same.
- Empty state differs from degraded empty state; limit warning appears at 256
  records; error state shows a sanitized error and is not an empty list.
- Network panel shows only `vpnmanager.devices` `list`/`rename`/`set_mode`/
  `delete`, no unsolicited polling; no Temporary DIRECT, group, profile, bulk,
  merge, statistics, DNS or blocklist controls; no console errors; an HTML-like
  label renders as text, not markup.
- Closing check: restore any test fixtures and backups; confirm no unrelated
  configuration changed.

## 6. Independent final audit

The complete final diff (`5b953dba..HEAD` plus this report commit), source,
tests, API/ACL/storage/discovery/audit/LuCI and documentation were reviewed.

- No open Critical or Major Phase 5 defect remains. The five Major findings of
  Report 178 are verified fixed in source, and the remaining storage-outcome
  defect found in this follow-up is fixed and tested.
- API, registry, ACL, LuCI and documentation agree on the four-method surface,
  permissions, discovery states, schema v2, permanent modes and audit content.
- No active Temporary DIRECT code, API, UI, timer, hotplug handler, marker or
  test remains; only historical/superseded markers and negative fixtures exist.
- Tests assert meaningful outcomes (MAC/label validation, source failure,
  classification, duplicate keys, migration/backup, limit, idempotency,
  rollback/publication outcomes, permissions, UI states and exclusions).
- Resource ownership and failure handling are consistent: Storage remains the
  only persistent writer; Device Manager performs no network changes; no new
  daemon, timer or poller; failure messages and logs match visible state.
- Only Phase 5 files were changed; protected untracked files
  `.wsl_tmp_config` and `task77-documentation-corrections.patch` are untouched;
  `main` and `origin/main` remain `2721d068f1c93a2056fdc319aedc0c709590647f`.
- Remaining risks: cross-file residual risk in §2.2; host-only pre-existing
  Windows `cmd/vpnmand` flock failures and `check-rpc-errors.js` overview
  failure; target verification pending (explicit acceptance blocker). A
  Wi-Fi client briefly reported on two APs with different authorization is
  conservatively not marked fresh when the unauthorized observation wins; target
  behaviour must be checked in scenario 219.

**Final status: `READY FOR OWNER REVIEW`.** Phase 5 is not accepted and is not
merged into `main`. Target-router verification is **BLOCKED** pending an
explicitly authorized safe AX3000T window.

## Addendum (2026-12-21) — target verification executed

The target procedure above was executed on the AX3000T with an authorized
Test Build. Two defects were found and fixed on `work`: the sysfs `br-lan`
symlink was rejected by LAN-scope discovery (`587e274`), and device/error text
was rendered as HTML in the Devices view (`5a92ce4`). The exact final Test Build
from `5a92ce4` was installed and verified. Results, blocked mutation/migration
items and the final audit are in
`analysis/180-phase5-device-manager-target-verification-report.md`. The old
BLOCKED/not-executed statements in this report are preserved as history and are
superseded by that report for execution status.
