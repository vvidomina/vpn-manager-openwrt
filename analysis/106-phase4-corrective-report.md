# Document 106. Phase 4 corrective task: assignment consistency, apply semantics and end-to-end evidence

Date: 2026-12-11.
Base: `work` = `429fbf0ba175ca4422879e05cda5ba39eb2af7c0` (published Phase 4).
Scope: corrective task on the published Phase 4 host slice. No new branch, no
merge into `main`, no router or provider operation.
Status: `Implemented` and `verified in test environment` on the Linux host for
the items below. Target-router and real-provider verification remain pending
explicit owner authorization.

## 1. Corrected findings and root causes

### 1.1 A server could be used with another profile's routing rules

**Root cause.** `Engine.Enable` selected one server (requested, manual or the
first enabled one), took that server's assigned profile, and then compiled the
**whole enabled server set** into one balancer. With servers assigned to
different profiles, the balancer mixed servers that did not belong to the
compiled profile.

**Correction.** One running configuration has exactly one active profile, and
the balancer contains only enabled servers whose effective assignment is that
profile. The effective assignment is:

- `prf_restricted` for every restricted subscription server (the protected
  profile cannot be bypassed);
- the saved assignment for a normal server;
- `prf_default` when no assignment exists.

The active profile is chosen in this order: the explicit `profile_id` argument,
the profile of an explicitly selected server, the profile of the saved manual
override, otherwise the single profile shared by all enabled servers. If enabled
servers carry different assignments and no profile is given, the call fails with
`VM_ERR_CONFLICT` and asks for an explicit profile. The engine never picks an
arbitrary profile. A requested or pinned server that belongs to another profile
is refused the same way.

A saved assignment that references a missing profile is refused with
`VM_ERR_INVALID_STATE` before compilation, so stale data never reaches the
compiler.

**Normative basis.** Document 18 §3 (L3 profile rules), §7.4 (manual selection
narrows `selector`), document 11 §9 (`Assign(serverID, profileID)`), decision
D-13 (server → profile order). The documents do not define a mixed-profile
balancer, and this correction does not invent one: it refuses the ambiguous
case instead of guessing.

### 1.2 Saved strategy and override were not distinguished from applied values

**Root cause.** `set_strategy` and `set_override` saved `settings.json` and
returned success. The running child kept its previous configuration, and no
state told the caller that the change was not active.

**Correction.** The engine records the configuration a child accepted
(strategy, selection mode, pinned server, profile, server IDs, config SHA-256,
durability). `Selection` reports:

- the saved values;
- the applied values, when a child started by this engine is running;
- `pending_reconnect: true` when the saved values differ from the applied ones;
- `application_state` = `applied` | `pending_reconnect` | `not_applied` |
  `unknown`.

`unknown` is used when the child was started before this engine instance
existed (daemon restart); applied values are then not claimed. A change is never
reported as applied because it was saved. No automatic restart was added: a
saved change becomes active after an explicit stop and enable, as accepted in
Phase 4. `status` and `servers.get_strategy` expose these fields.

**Task 107 correction (supersedes the comparison described above).** Comparing
only strategy, selection mode and manual override was not sufficient: a saved
profile edit or a server-to-profile assignment change left the state `applied`.
The applied snapshot now keeps the saved selection at enable time and a digest
of the exact compiler input; `Selection` recomputes that digest from the saved
state and reports pending on any difference. Profile `state` values are derived
from the same view and are not persisted as `applied`. See `analysis/107`.

### 1.3 Persistent configuration was published before the process started

**Root cause.** `Enable` wrote `xray/config.json` and then called
`ProcessManager.Start`. A start conflict (`VM_ERR_CONFLICT`) or any start
failure left the persistent file different from the running process.

**Correction.** The order is now: build → static invariants → exact
`xray run -test` → `Start` → publish. The child always runs a private temporary
copy, so:

- start conflict or start failure: nothing is published, the previous
  configuration stays intact;
- publication not performed after a successful start: the just-started child is
  stopped and the call returns `VM_ERR_STORAGE`, so saved, published and running
  state do not disagree;
- published but directory sync unconfirmed: the child keeps running, the applied
  record is marked `durable: false`, and the call returns `VM_ERR_STORAGE` with
  that exact statement.

No second process manager, lock, launcher or atomic writer was added; the
existing `ProcessManager` and `Storage` ownership is unchanged. An unexpected
child exit still follows D-16: no automatic restart, explicit recovery.

### 1.4 Profile removal could leave an assignment to a removed profile

**Root cause.** `Remove` published `profiles.json` first and `assignments.json`
second, so a failure between the writes left assignments pointing at a profile
that no longer existed.

**Correction.** `Remove` publishes `assignments.json` first and `profiles.json`
second. A failure of the first write changes nothing. A failure of the second
leaves the profile present with no assignments, which is safe and recoverable.
The compiler additionally refuses any assignment that references a missing
profile. `profiles.json` and `assignments.json` are still two independent atomic
files; no cross-file atomicity is claimed.

### 1.5 No end-to-end product path with a real process

**Correction.** `internal/engine/e2e_linux_test.go` runs the real path with the
pinned Xray v26.11.9 binary:

`Storage → Subscription Manager (server registry) → Profile Manager →
Engine.Enable → resolution → compiler → invariants → xray run -test →
publication → ProcessManager → Observatory → published configuration → real
loopback transfer`.

A loopback VLESS server and a loopback HTTP payload are test infrastructure; the
transfer step adds only a loopback SOCKS inbound to the published bytes, because
the production configuration has no inbound. The test is skipped unless
`VPNMANAGER_E2E_XRAY` points at the pinned binary.

### 1.6 Other corrections found during the audit

- **Observatory freshness.** `OutboundStatus.Fresh` converted `last_try_time`
  as milliseconds. The pinned source reports Unix **seconds**, so every record
  looked stale and the state was always `stale`. The conversion now accepts both
  units; a unit test covers seconds and milliseconds.
- **Geo assets.** A profile that needs `geoip.dat` or `geosite.dat` is now
  refused with `VM_ERR_NOT_FOUND` when the asset is absent from the assets
  directory (default `/usr/share/xray`). The check runs before validation, start
  and publication, so the last-known-good configuration stays in place.
- **LuCI assignment workflow.** The page shows every server with its current
  assignment, offers only permitted profiles (a restricted server can use only
  the restricted profile), shows a stale assignment instead of hiding it, and
  reports validation and storage errors. It states that a saved assignment
  becomes active only after an explicit start. Device assignment remains Phase 5.

## 2. API changes

No method was added or renamed, and the SID-only identity model is unchanged.
Additions to existing responses:

- `vpnmanager.profiles.list` → `{items[], assignments[]}` with
  `server_id`/`profile_id` pairs. The UI needs this read to show assignments.
- `vpnmanager.status` → `selection` now contains `pending_reconnect`,
  `application_state` and `applied` (`strategy`, `selection_mode`,
  `profile_id`, `servers`, `applied_at`, `durable`).
- `vpnmanager.servers.get_strategy` → adds `pending_reconnect`,
  `application_state` and `applied`.

## 3. Tests executed

Host, WSL2 Ubuntu 24.04, Go 1.27.4:

| Check | Result |
|---|---|
| `gofmt` on changed files | clean (CRLF files outside the change report as before) |
| `go vet ./...` | pass |
| `go test ./...` | pass |
| `go test -race ./internal/engine ./internal/profiles ./internal/xray ./internal/api ./internal/subscriptions` | pass |
| `TestEndToEndEnableWithRealComponents` (pinned Xray v26.11.9) | pass, 5.5 s |
| `node tools/luci/check-profiles-assign.js` | pass, 8 rows checked |
| `profiles.js` parse check | pass |
| `git diff --check` | pass |
| ARM64 static stripped build | 12 320 928 bytes, SHA-256 `4836af21c0b847c3184b89ab97f26a32032bd851070bb3ce3645ddea653d02f6` |

New tests:

- `internal/engine/engine_test.go`: one profile for many servers; mixed
  assignments refused; missing assignment uses the default; stale assignment
  refused; manual server of another profile refused; selected server narrows the
  balancer; already-running conflict; start failure; validation failure;
  publication failure with rollback; truthful saved/applied/pending states;
  missing geo asset; deterministic output.
- `internal/profiles/profiles_test.go`: removal ordering under a profile-write
  failure and under an assignments-write failure.
- `internal/engine/e2e_linux_test.go`: the full path above, plus negative cases
  for validation failure, start conflict, unexpected exit and Observatory
  `engine_down`.
- `internal/xray/observatory_test.go`: freshness in seconds and milliseconds.

Windows host note: one `cmd/vpnmand` test fails locally because it needs
`flock`; the same package passes in WSL. This is the known Windows limitation of
the accepted Phase 2 launcher, not a change of this task.

The existing Phase 4 protocol runs were not repeated: the compiler output shape
and the three protocol configurations did not change. The transfer of the
generated configuration is covered by the new end-to-end test.

## 4. Independent audit

| Class | Finding | Status |
|---|---|---|
| Critical | None | — |
| Major | Mixed-profile balancer | Fixed and tested |
| Major | Saved settings reported as applied | Fixed and tested |
| Major | Persistent configuration could diverge from the running process | Fixed and tested |
| Major | Stale assignment after profile removal | Fixed and tested |
| Major | No end-to-end product path | Added and passing |
| Minor | Observatory freshness unit bug (always `stale`) | Fixed and tested |
| Minor | Geo asset presence was not checked | Fixed and tested |
| Minor | LuCI had no assignment workflow | Added, static workflow check passes |

Re-checked and unchanged: SID-only identity and ACL, DNS and IPv6 scope, Phase 2
lifecycle (singleton, no adoption or kill of a foreign process, no automatic
restart), Phase 3 server ID regeneration and override preservation, and Phase 6
scope (no interception). Secrets are not logged or returned; the new errors name
files and asset names only.

## 5. Remaining limitations

1. `profiles.json` and `assignments.json` remain two atomic files. The ordering
   makes a partial result safe, not atomic; recovery is deterministic but a
   concurrent reader can see the intermediate state for a short window.
2. The applied record is in memory. After a daemon restart the state is
   `unknown` until the next explicit enable; this is reported, not guessed.
3. A saved change still requires an explicit stop and enable. No automatic
   restart exists, by the accepted lifecycle.
4. The end-to-end transfer uses a test-only loopback SOCKS inbound. It does not
   prove system-wide traffic interception (Phase 6).
5. The LuCI page is checked by a Node workflow test only. No browser, uhttpd or
   rpcd test was run.
6. The engine selects one profile per run. Per-device profiles are Phase 5; when
   devices carry different profiles, Phase 5 must extend the compiler, not
   weaken this rule.

## 6. Git and safety state

- Branch `work` only. No new branch, no merge into `main`, no reset, rebase,
  amend, cherry-pick or force push.
- `main` = `origin/main` = `4652df690ad83a3323c0f4e9ad917ddf88a85d6f`; `main`
  was not changed.
- Protected `task77-documentation-corrections.patch` is unchanged (SHA-256
  `a8ca9457a3ec6ceb9c20d86f85c203bdc49a4af34dc7c1babddd290b20feed6d`).
- No router or provider operation was performed. Nothing was pushed.
