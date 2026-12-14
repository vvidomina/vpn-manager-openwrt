# Task 104 — Phase 3 delivery: subscription import and server registry

Date: 2026-12-10.
Base: `main` `bd3e234fab3ff1f13c769715701a758dac280164` (accepted Task 103/E-05
merge), the baseline of this Phase 3 task. The earlier revision of this report
named `4f175bb`, which was the `main` head *before* the Task 103 merge; that value
was wrong for the Phase 3 baseline and is corrected here.
Branch: `work`, created from `bd3e234`.
Status: accepted and merged (Task 104, 2026-12-10).
No target-router test was performed.

## 1. Git handover

| Item | Value |
|---|---|
| Accepted documentation commit | `7d9e2fa` on the old `work` |
| Accepted merge into `main` | `bd3e234fab3ff1f13c769715701a758dac280164` (`--no-ff`) |
| Old `work` moved and deleted | local `git branch -d`, remote `git push origin --delete` |
| New `work` created from `main` | `bd3e234` |
| Phase 3 implementation commit | `ef60915a329ffd906840b0aa008d1de8608528b1` |
| Phase 3 documentation commit | `dd0ff59`, corrections `4bd97be` |
| Audit corrections (code and tests) | `36312978ba54ff097f6c66f7ae0316902d713d14` |
| Audit follow-up (reused operation, deterministic test) | `c159f33f0b5da70f3b02df8c43ee3345623bf773` |
| Storage publication correction | `a923a25a65c38e324bdebe29c6122d28e451bed8` |
| Manual-selection reconciliation | `33edbc8ab473dae8b3118f737e45dd74963d2219` |
| Final Phase 3 code/test head | `33edbc8ab473dae8b3118f737e45dd74963d2219` |
| Final pre-merge documentation commit | `c6da67521b15c85653d72368332a7cbcc9b41dff` |
| Merge into `main` (`--no-ff`) | `c57e1d524a23e6af20a46ab0da4a0a238f2afc3c` |
| Post-merge metadata commit | `b0af12e06539d38d0e60086fd912902e1cb1464b`; this value is filled in by the following one-line documentation commit, because a commit cannot contain its own SHA |
| Protected patch | `task77-documentation-corrections.patch`, SHA-256 `a8ca9457a3ec6ceb9c20d86f85c203bdc49a4af34dc7c1babddd290b20feed6d`, unchanged and untracked |

No force operation, reset, rebase, amend, squash or branch deletion was used.
`main` now contains the merged Phase 3 history; `work` was fast-forwarded to the
post-merge `main` and kept.

## 2. Audit findings and disposition

The findings of the independent review of the Phase 3 implementation are resolved
in `work` as described below.

### 2.1 Auto-update schedule (REQ-134) — resolved

The fixed calendar expressions were removed. The single marked line in
`/etc/crontabs/root` is now anchored:

- the first scheduled execution is the enable minute plus one interval;
- the minute field is that minute and the hour field is the anchor hour plus
  each interval step, taken modulo 24;
- after that, `crond` repeats the selected interval with no guard process, no
  retry loop and no second scheduler;
- the anchor is stored in `subscriptions.json` (`schedule_anchor`), so a daemon
  restart or a reboot reuses it: the entry is not rewritten to a new phase and
  no immediate run appears;
- `get_autoupdate.next_run` is the next execution of that same schedule, read in
  router local time; a disabled policy publishes no `next_run`;
- changing the interval re-anchors the first run from the change instant;
- disabling removes the marked line and clears the anchor; every other crontab
  line is preserved.

The previous schedule could run almost immediately after enabling, because a
fixed rotation always has an occurrence inside the waiting window. Anchoring the
rotation to the enable minute removes that occurrence. `crond` matches whole
minutes only, so the first run can be up to 59 seconds earlier than the exact
interval; it cannot be earlier than the anchor minute. This is a platform
limitation of `crond`, not a project scheduler.

### 2.2 `subscriptions.update` as a long operation — resolved

`update` now follows document 12 §1: it returns `{op_id}` and publishes
`type`, `phase`, `state`, `progress` and `error` through
`vpnmanager.operation.status`. The work runs on the daemon context, not on the
request context. The existing Core operation slot is reused; no parallel
operation manager or worker framework was added.

- duplicates: a second `update` while one runs is refused with `VM_ERR_BUSY`;
- idempotency: a repeat with the same `client_token` returns the running
  `op_id` and does not start a second run;
- the slot is closed on success, on a subscription error, and on a panic, so no
  operation stays active permanently;
- the subscription lock, the failure semantics and the atomic replacement are
  unchanged, and the final report is read through `subscriptions.report`;
- the LuCI page polls `operation.status` with a bounded wait and reads the
  report after completion.

`operation.cancel` remains unimplemented for this operation (it returns
`VM_ERR_UNSUPPORTED`, as for the other unregistered handlers). Cancellation of a
running subscription update is therefore not offered; the operation always
finishes or fails and releases the lock and the slot.

### 2.3 Redirects and secret exposure — resolved

- an HTTPS subscription is never downgraded to HTTP by a redirect;
- only `http` and `https` are followed, the chain is bounded to three redirects,
  and the source policy is not broadened;
- client errors are no longer wrapped into returned errors: `url.Error` contains
  the complete URL, including a provider token in the path or query string;
- returned errors are built from static texts (`download failed`,
  `download timed out`, `http status N`, `too many redirects`,
  `an https subscription may not redirect to http`), so a URL, query token or
  credential cannot reach the API, the import report, the stored `last_error` or
  the UI;
- no log statement records the source URL or the provider credentials.

### 2.4 Persistence and rollback — resolved

Storage still replaces one file atomically; the files are not described as a
transaction. Every multi-file mutation is now explicit about the failure path:

- `Add`, `Update` and `Remove` write `servers.json` and then
  `subscriptions.json` through one helper that restores `servers.json` when the
  second write fails;
- a failed restore is not ignored: the operation returns `VM_ERR_STORAGE` with
  the names of the inconsistent managed files, so the state is diagnosable;
- the manual selection in `settings.json` is reconciled against the server set
  actually published in `servers.json`. `Update` rebinds or clears it when a
  new set is published, including when publication returns a storage error;
  `Remove` clears it when the selected server was among the removed records.
  If publication leaves the previous server set in place, the existing
  selection is not rewritten. If writing `settings.json` fails before
  publication, the manager attempts to restore the previously changed data
  files. It reports the original settings-write error as a clean rollback only
  if both restores are confirmed durable; otherwise it returns
  `VM_ERR_STORAGE` describing the uncertain or mixed state. If the settings
  rename succeeds but directory sync fails, the new settings are visible but
  durability is unconfirmed; the operation returns `VM_ERR_STORAGE` and does
  not roll back the data files.
- `Remove` reads settings before it changes any file;
- `SetAutoUpdate` writes settings, the anchor and the crontab entry and reverts
  both documents when a later step fails;
- U9 identity is unchanged: fresh IDs per successful replacement, exact
  in-memory comparison only, no fingerprint or identity history.

Per-file atomicity means one file is always old or new, never partial. A crash
between the two writes can still leave the earlier file published; this is the
documented limit of the per-file contract and the reason the compensation is
reported instead of hidden.

Limits that remain, stated as limitations and not as implemented recovery:

- an unconfirmed write is not retried. The change is stored, and a later power
  loss can still lose it. Nothing repairs it on the next start;
- a mixed state (new `servers.json`, old `subscriptions.json` with a failed
  restore) is reported but not repaired. The manual selection is reconciled to
  the published server set, so it does not reference a missing server, while
  the subscription document keeps the previous update time and report;
- when the settings write itself fails during that reconciliation, the error
  names both problems and the previous selection stays in the file. The
  operation fails, but the stored reference can remain invalid until the next
  successful settings write.

### 2.5 API and UI — verified within the available environment

- the registered methods of the Phase 3 scope are exactly the implemented ones;
  methods of later phases still answer `VM_ERR_UNSUPPORTED` explicitly;
- request and response fields match document 12 §3.3, §3.4 and §3.13;
- the ACL and the SID-only authorization are unchanged, and no UCI permission
  was added;
- the subscription page uses only `vpnmanager.subscriptions.*`,
  `vpnmanager.servers.*` and `vpnmanager.operation.*`; it shows loading and
  error states and renders no secret (URL, UUID, password);
- the pages were **not** opened in a browser, not served by uhttpd and not
  exercised through a real `ubusd`/rpcd session. JavaScript syntax, JSON parsing
  and the handler/dispatcher tests are the only evidence.

### 2.6 Storage publication ambiguity — resolved

`Storage.writeAtomic` replaces the file with `rename` and only then syncs the
directory. A failing directory sync therefore returned an error although the
new content was already published, and the Subscription Manager treated that
as an unchanged file. Storage now publishes the actual outcome:
`WriteNotPublished`, `WritePublishedUnconfirmed` or `WritePublished`
(`WriteAtomicOutcome`); `WriteAtomic` wraps the unconfirmed case in
`PublishError`, which keeps `VM_ERR_STORAGE` and is detected by
`storage.IsPublished`.

The Subscription Manager inspects the outcome of every managed write:

- `servers.json` not published: nothing changed and the original error is
  returned;
- both files published: the change stays and an unconfirmed directory sync is
  reported as `VM_ERR_STORAGE` naming the file, never as a clean success;
- `subscriptions.json` not published after `servers.json` was published: the
  server set is restored, and a clean failure is reported only when that
  restore is durable; otherwise the error names both files and states that
  `servers.json` still holds the new set;
- the manual selection in `settings.json`: a pre-publication failure reverts the
  replaced files and their reference stays valid; a published-but-unsynced
  selection is reported without a revert, because all files then describe the
  new set;
- the manual selection follows the server set actually present in
  `servers.json`, not the returned error: `publish` reports `serverSetNew`;
  `Update` rebinds or clears the selection when that set is new, and `Remove`
  clears it when the selected record was removed. This reconciliation is
  attempted for durable, published-but-unconfirmed and failed-compensation
  outcomes. If the previous server set is restored, the selection is not
  written.

  If settings reconciliation fails while publication already has an error, a
  combined `VM_ERR_STORAGE` reports both problems. If publication was otherwise
  durable and the settings write fails before publication, the manager attempts
  to compensate the data files; the settings error is returned alone only when
  both restores are confirmed durable. Otherwise a `VM_ERR_STORAGE` reports
  the incomplete compensation. A settings write that was published but not
  durably synced is not rolled back; `VM_ERR_STORAGE` is returned. No path
  reports success after a failed settings write;

  This reconciliation does not always succeed. A failed settings write can
  leave a stale `manual_server_id` on disk; this remains a documented residual
  failure mode.
- `SetAutoUpdate` inspects the same outcomes for `settings.json`, the anchor in
  `subscriptions.json` and the crontab, and reports an unconfirmed or
  unrestorable state with the affected file names.

The regression tests `TestUpdateSubscriptionsSyncFailureIsNotRolledBack` and
`TestUpdateSubscriptionsSyncFailureReconcilesSelection` fail against the
previous implementations: `93a284b` restored `servers.json` while
`subscriptions.json` already held the new document, and `663792b` returned
before the selection was reconciled, so `manual_server_id` remained absent from
the published `servers.json`.

## 3. Changed files in the audit corrections

Code: `internal/core/core.go` (operation record and lifecycle),
`internal/api/{api,features}.go` (core surface, long operation, status mapping),
`internal/api/api_test.go`, `internal/subscriptions/{manager,cron,store}.go`
(anchored schedule, redirect policy, secret-free errors, publish/compensation),
`cmd/vpnmand/main.go` (daemon context for background work),
`internal/subscriptions/manager_test.go` (schedule assertions).

Tests: `internal/core/operation_test.go`, `internal/api/operation_test.go`,
`internal/subscriptions/{schedule,fetch,persist}_test.go`,
`internal/subscriptions/manager_test.go`.

UI: `luci/htdocs/luci-static/resources/view/vpnmanager/subscriptions.js`
(operation polling, loading and error state).

Storage correction: `internal/storage/storage.go` (write outcomes,
`PublishError`, corrected comments), `internal/storage/storage_test.go`
(post-publication and pre-publication outcome tests),
`internal/subscriptions/{store,manager}.go` (outcome-aware writes),
`internal/subscriptions/{persist,persist_sync}_test.go` (fault injection before
and after publication), `internal/subscriptions/selection_test.go`
(manual-selection reconciliation for every publication outcome).

Documentation: `analysis/12-stage2-ubus-api.md` (update contract, schedule),
`analysis/13-stage2-data-models.md` (write outcomes, multi-file recovery,
`schedule_anchor`), `analysis/17-requirements-matrix.md` (REQ-134 evidence),
`analysis/23-test-plan.md` (T-13), `analysis/52-runtime-integration-plan.md`
(§9.3 row), `analysis/00-README.md`, `ROADMAP.md`, this report.

## 4. Checks actually run

Windows host (final Phase 3 code head `33edbc8`):

- `gofmt` for the changed Go files, with line endings normalised as required by
  the project `fmt-check` rule — pass.
- `go build ./...` — pass.
- `go vet ./...` — pass.
- `git diff --check` — pass.
- `go test ./internal/storage ./internal/subscriptions ./internal/api
  ./internal/core` — pass.
- The full Windows `go test ./...` suite was not repeated for this final
  revision. The previously observed `cmd/vpnmand` failures involving `flock`
  are a known Windows platform limitation reproduced on the unchanged baseline;
  they are not reported as new regressions.

Linux (WSL2 Ubuntu 24.04, Go 1.27.4), clean `git archive` of `33edbc8`:

- `go vet ./...` — pass.
- `go test ./...` — every package passes.
- `go test -race ./internal/storage ./internal/subscriptions ./internal/api
  ./internal/core ./internal/ubus` — pass.
- `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build -trimpath
  -buildvcs=false -ldflags "-s -w" ./cmd/vpnmand` — pass;
  `ELF 64-bit LSB executable, ARM aarch64, statically linked, stripped`,
  6 815 904 bytes, SHA-256
  `368c99e354691aee875b737d3d4ecf029812021dded99bcc6e553d77234ded71`.
  The earlier revisions of this report recorded the `c159f33` build
  (`14080f0f…`, 6 750 368 bytes) and the `a923a25` build (`9e1556c4…`, same
  size); both are superseded by this one.

Regression evidence: the same post-publication failure, injected into the
tree of `93a284b`, leaves `subscriptions.json` with the new document and
restores `servers.json` to the previous two records; the assertion
`len(after) == 1` fails with
`REGRESSION: the server set was rolled back to 2 records although
subscriptions.json holds the new document`. The current tree keeps the
published pair and reports the unconfirmed durability.

New focused tests:

- schedule: first run for 6/12/24 hours at several enable moments, no execution
  inside the waiting window, interval kept over many steps and across midnight,
  minute/hour fields, unsupported interval fallback;
- auto-update: enable, interval change with re-anchoring, disable, unrelated
  lines preserved, exactly one marked line, restart and reboot keep the anchor
  and the entry, crontab failure reverts the policy, disabled policy has no
  `next_run`;
- long operation: creation, running state and progress, completion, failure with
  its message, duplicate refusal, same-token idempotency, unknown identifier,
  idle state, slot released after completion and failure, panic safety by
  construction;
- redirects and secrets: HTTPS to HTTP refused with the plain target never
  requested, HTTP to HTTP allowed, HTTP to HTTPS allowed, unsupported scheme,
  redirect limit, redirect loop, HTTP status error, timeout and refused
  connection — each asserting that the token, the URL and the query string do
  not appear in the error;
- persistence: first-write failure, second-write failure with restore, restore
  failure reported as inconsistent, override write failure reverting update and
  removal, servers write failure during removal, crontab failure, and the
  resulting files and settings after each failure;
- storage publication outcomes: a directory-sync failure after `rename` reports
  `WritePublishedUnconfirmed`, keeps the new content readable, wraps in
  `PublishError` with `VM_ERR_STORAGE`, and a pre-publication failure is not
  reported as published;
- post-publication sync failure in `servers.json`, in `subscriptions.json`, in
  `settings.json` during a manual-selection update, and in `settings.json`
  during `set_autoupdate`, plus a compensation that fails after publication.
  Each test asserts the returned code, the affected file names in the
  diagnostic, and the actual contents of both managed files afterwards;
- manual selection under every outcome: `subscriptions.json` unconfirmed,
  `servers.json` unconfirmed, removal of the selected server with an
  unconfirmed write, a mixed state after a failed compensation, a failure
  before publication, and a failed reconciliation. The tests decode the
  persisted files needed for each scenario; collectively they inspect the
  actual `servers.json`, `subscriptions.json` and `settings.json`, verify
  whether `manual_server_id` is present in the published server set, and assert
  the returned error code and diagnostic. The selection tests fail on `663792b`;
  the pre-publication control passes on both trees.

Reused Task 104 evidence, not re-executed for unchanged behaviour: protocol and
parameter parsing, normalization, report shape, U9 ID assignment and override
preservation, removal, reorder, pagination, ACL and dispatcher authorization
tests. They were re-run as part of `go test ./...` but are not new tests.

## 5. Not verified and remaining risks

1. The LuCI pages were not opened in a browser, not served by uhttpd and not
   exercised through a real `ubusd`/rpcd session. No mock environment is
   presented as proof of rpcd integration.
2. No target-router test ran. `crond` presence, the `/etc/crontabs/root` write
   and the real firing of the anchored entry are unverified (W-15).
3. `crond` has one-minute resolution, so the first run can be up to 59 seconds
   earlier than the exact interval. No run can occur in the waiting window
   before that minute.
4. The schedule is expressed in router local time. A timezone or clock change
   larger than a few minutes can move the next wall-clock execution until the
   setting is saved again; this is not compensated automatically.
5. A crash between the two file writes can leave the earlier file published.
   The per-file contract cannot prevent that; normal failures are compensated
   and a state that cannot be repaired is reported with the affected files.
   A directory sync that fails after publication cannot be retried by the
   manager without a new write; the change is reported as stored but not
   durable, and a later power loss can still lose it. `crond`/reboot recovery
   of that condition is not implemented.
6. The update operation runs in the daemon process and is cancelled by daemon
   shutdown; `operation.cancel` is not implemented for it.
7. Concurrency between the daemon and the one-shot `crond` process is covered by
   the shared `flock` and unit tests; a full concurrent cross-process run was
   not executed.

## 6. Independent audit

Performed on the final diff of `work`. Findings and disposition:

| # | Class | Finding | Disposition |
|---|---|---|---|
| A-1 | Major | A repeated `client_token` returned the running `op_id` but the handler still spawned a second worker, which aborted with a recovered panic. | Fixed in `c159f33`: `SubmitOperation` reports whether it created the operation; a reused request starts no work. Test `TestUpdateClientTokenIsIdempotent`. |
| A-2 | Major | The schedule anchor was stored and read back in UTC, so `next_run` was derived from different wall-clock hours than the crontab entry. | Fixed in `3631297`: the anchor is read in the daemon's local time, which is what `crond` matches. |
| A-3 | Major | The transport-error test used a fixed port and waited for the 20 s client timeout on Linux. | Fixed in `c159f33`: a closed loopback listener gives a refused connection. |
| A-4 | Minor | A fixed rotation cannot express the first-run rule exactly; the first run is at most one minute early. | Accepted and documented in §2.1 and document 12 §3.4; no project scheduler introduced. |
| A-6 | Major | `Update` and `Remove` returned from `publish` before reconciling `settings.json`, so `manual_server_id` could keep an identifier that the published `servers.json` did not contain after an unconfirmed or mixed publication. | Fixed: `publish` returns the published server set, `Update`/`Remove` reconcile on that result and still return the storage error, and the settings failure is reported together with the publication problem. See §2.6 and `selection_test.go`. |
| A-5 | Major | `WriteAtomic` returned an error after `rename` had already published the file, and the manager treated it as an unchanged file: `publish` could return a clean failure while the two files were mixed, and a later compensation could restore one file over an already published pair. | Fixed: explicit `WriteOutcome` and `PublishError`, outcome-aware `publish`, settings, update and remove paths, with before/after-publication fault tests. See §2.6. |

Audit checks: REQ-134 timing against the produced entry; the long-operation
contract and `operation.status`; redirect downgrade and secret-free errors;
persistence under injected write and rollback failures, before and after
publication; manual override validity after update and removal; LuCI behaviour
against the actual API fields; and the absence of U9-excluded features or new
parallel subsystems. No Critical or Major finding remains.

## 7. Acceptance criteria

| Criterion | Status |
|---|---|
| 1. URL and local-file import for the three protocols | Implemented, host-tested (historical Task 104; Task 134 extends the scope to Hysteria2 and Xray JSON, `analysis/134`) |
| 2. Valid, normalized server records | Implemented, host-tested |
| 3. Useful rejection reasons without secrets | Implemented, host-tested |
| 4. U9 server IDs and override handling | Implemented, host-tested |
| 5. A valid non-empty update publishes a complete new `servers.json` through atomic single-file replacement; subscription metadata is published separately with compensating handling and explicit errors for mixed or uncertain outcomes | Implemented, failure-injection tested |
| 6. Every failure path preserves the previous set or reports the uncertain state | Implemented, failure-injection tested before and after publication |
| 7. Real handlers match the registry | Implemented, handler-tested |
| 8. LuCI flows use real API data | Implemented, not run in a browser |
| 9. Auto-update follows REQ-134 with standard `crond` | Implemented, schedule tested; device check open (W-15) |
| 10. `subscriptions.update` follows the long-operation contract | Implemented, operation lifecycle tested |
| 11. No secret leaves through redirects, errors, reports or UI | Implemented, tested |
| 12. Tests and build checks pass | Linux: pass; Windows: two pre-existing platform failures |
| 13. Documentation and traceability match | Updated in this task |
| 14. No excluded functionality or router change | Confirmed |

Phase 3 was accepted by the owner and merged into `main` as part of Task 104 on
2026-12-10. The merge commit and final branch state are recorded in the Git
history and this completion report. This acceptance applies to Phase 3 Task 104
only; it does not authorize router installation or target-side tests.
