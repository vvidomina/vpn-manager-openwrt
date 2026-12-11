# Document 107. Profile Application State and Assignment Read Correction (Task 107)

Status: implementation report, host evidence only. Branch `work`. Base commit:
`09ea464f41131326538a333910d0ed632877f965`.

This report corrects two findings of the independent audit of Task 106. It does
not reopen the Phase 4 architecture and adds no daemon, manager, persistence
subsystem or timer.

## 1. Findings and root causes

### 1.1 Saved profile and assignment changes were reported as applied

**Root cause.** The applied snapshot recorded strategy, selection mode, manual
server, profile ID and the scoped server IDs. `Selection` compared only strategy,
selection mode and the manual override. A saved profile edit, a changed profile
rule set, a moved server-to-profile assignment or a changed server endpoint did
not change those three values, so the state stayed `applied` while Xray still ran
the previous configuration. The stored `ServerIDs` were recorded but never
compared. Profile `state` was also persisted as `applied` by the built-in
profiles and never derived from the running child.

### 1.2 `profiles.list` hid assignment read errors

**Root cause.** The handler used `if list, aErr := ...; aErr == nil` and returned
an empty `assignments` array on any error. A malformed or unreadable
`assignments.json` therefore looked like "no assignments".

## 2. Implementation

### 2.1 Applied snapshot and comparison

`internal/engine/engine.go`:

- `Applied` now also records the saved selection at enable time
  (`SavedStrategy`, `SavedSelectionMode`, `SavedOverride`), the explicit request
  (`RequestedServer`, `RequestedProfile`) and `InputsSHA256`, a digest of the
  exact `xray.BuildInput`.
- One helper, `buildInput`, produces the compiler input for both `Enable` and
  the comparison, so the two paths cannot drift.
- `Selection` is unchanged in shape. When the child runs and a snapshot exists,
  `applicationState` recomputes the input from the current saved state with the
  same request context and compares:
  - saved strategy, selection mode and manual override;
  - the resolved active profile and its compiled rule set;
  - the effective pin;
  - the enabled server specifications (endpoint fields and credentials);
  - the compiler options.
  Only an exact match is `applied`. Any difference, or a saved state that can no
  longer be resolved or compiled, is `pending_reconnect`. Unrelated changes (an
  unused profile, a disabled server) do not change the digest and stay applied.
- No process action was added. A saved change still becomes active only after an
  explicit stop and `enable`.
- A failed enable returns before `setApplied`, so the previous snapshot remains
  and the state stays pending. An unexpected child exit makes `ProcessManager`
  report `Running: false`, so `Selection` reports `not_applied`. A daemon restart
  has no snapshot and reports `unknown`.

### 2.2 Profile state

`internal/profiles/model.go`: the built-in profiles are created as `saved`;
`applied` is no longer written as a claim.

`internal/api/profiles.go`:

- `profiles.list` reads the engine selection once and reports the `state` of the
  active applied profile from it: `applied`, `pending_reconnect`, or `saved`.
  A persisted `applied` value is downgraded to `saved` when no running child
  confirms it. Other states (`draft`, `invalid`, `pending_reconnect`) are
  returned as stored.
- `profiles.get` uses the same presentation.

### 2.3 Assignment read errors

`profiles.list` now always reads assignments and returns the structured error on
failure. `assignmentReadError` keeps the error code (`VM_ERR_STORAGE` for storage
or parse failures) and replaces the message with `saved assignments cannot be
read`, so no path or storage detail is exposed. A successful empty read still
returns `assignments: []`.

### 2.4 LuCI

- `overview.js` adds the applied configuration row and a warning when saved
  settings are not active.
- `profiles.js` reads `vpnmanager.status`, shows a banner for
  `pending_reconnect`, `applied`, `unknown` and `not_applied`, and translates
  the profile state labels.

**Task 108 correction.** Both views now keep the outcome of every RPC call. A
failed `profiles.list` shows an error page and no profile or assignment editing;
a failed `servers.list` disables assignment editing; a failed `status` is shown
as unavailable and is never presented as a stopped Xray. Valid empty responses
still render an empty state. The focused check is
`tools/luci/check-rpc-errors.js`.

## 3. Changed files

| File | Change |
|---|---|
| `internal/engine/engine.go` | input digest snapshot, saved selection record, profile/assignment-aware state |
| `internal/engine/engine_test.go` | seven focused state tests |
| `internal/profiles/model.go` | built-in profiles start as `saved` |
| `internal/profiles/profiles_test.go` | assignment read outcomes |
| `internal/api/profiles.go` | error propagation, derived profile state |
| `internal/api/profiles_test.go` | assignment list/error tests, state presentation tests |
| `luci/.../overview.js` | applied/pending rows and warning |
| `luci/.../profiles.js` | application banner and state labels |
| `tools/luci/check-profile-state.js` | automated LuCI state check |
| `analysis/12`, `13`, `106`, `00-README.md` | consistency notes |

## 4. Tests

Executed on WSL2 Ubuntu 24.04, Go 1.27.4.

| Check | Result |
|---|---|
| `gofmt -l` on changed packages | clean |
| `go vet ./...` | pass |
| `go test ./...` | pass |
| `go test -race ./internal/engine ./internal/profiles ./internal/xray ./internal/api ./internal/subscriptions` | pass |
| `node --check` on both changed views | pass |
| `node tools/luci/check-profiles-assign.js` | pass, 8 rows |
| `node tools/luci/check-profile-state.js` | pass |
| `git diff --check` | pass |

New Go tests:

- edited active profile → pending; stop + enable → applied;
- moved assignment → pending; stop + enable → applied with the new server set;
- unused profile edit and disabled-server assignment → applied;
- failed enable after a profile edit keeps the previous snapshot and pending;
- unexpected child exit → `not_applied`;
- new engine instance with a running child → `unknown`;
- assignment read: empty success, malformed data, read failure;
- API list: assignments returned, empty array, storage error without path;
- API state presentation: applied, pending, unconfirmed `applied` downgraded.

The tests use the real engine, profile manager, storage and compiler. The
process is the existing narrow test double only for start-failure injection; the
real-process path was verified in Task 106 and is unchanged.

## 5. Independent audit

- Traced saved state → `profiles.Manager` → `Engine.resolve` → `buildInput` →
  `Applied` → `Selection` → API → LuCI. The comparison uses the same helper as
  `Enable`.
- Checked failure paths: start failure, publication rollback, unexpected exit,
  daemon restart, unreadable and malformed assignments.
- Checked that no public ubus method was added or renamed and that no automatic
  restart, timer or new component exists.
- Checked that unrelated profile or server changes do not alter the digest.

No Critical or Major finding remains in the task scope.

## 6. Limitations

- The state is in memory. After a daemon restart the API reports `unknown`;
  the profile page states this and does not claim applied values.
- The digest is computed from the saved state on each selection read. This is
  bounded by the documented server limit and performs no I/O beyond the existing
  settings, profile, assignment and server reads.
- Not verified on the target router or with a real provider. No router,
  provider or real-server operation was performed.

## 7. Commit

The commit is created on `work` after this report and the checks. Its SHA is
reported to the owner in chat; an implementation report cannot contain the SHA
of the commit that contains it.
