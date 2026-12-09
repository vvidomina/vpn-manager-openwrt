# Task 104 — Phase 3 delivery: subscription import and server registry

Date: 2026-12-09.
Base: `main` `4f175bb8150b3b9d32d8c7e2c9586394e42cc98d` before the task.
Branch: `work`, recreated from the accepted merge.
Status: implemented and host-verified; awaiting owner review. Not merged into
`main`. No target-router test was performed.

## 1. Git handover

| Item | Value |
|---|---|
| Accepted documentation commit | `7d9e2fa` on the old `work` |
| Accepted merge into `main` | `bd3e234fab3ff1f13c769715701a758dac280164` (`--no-ff`) |
| Old `work` moved and deleted | local `git branch -d`, remote `git push origin --delete` |
| New `work` created from `main` | `bd3e234` |
| Phase 3 implementation commit | `ef60915a329ffd906840b0aa008d1de8608528b1` |
| Protected patch | `task77-documentation-corrections.patch`, SHA-256 `a8ca9457a3ec6ceb9c20d86f85c203bdc49a4af34dc7c1babddd290b20feed6d`, unchanged and untracked |

No force operation, reset, rebase, amend or squash was used. `main` was not
modified after the accepted merge.

## 2. What was implemented

### 2.1 Parsing and validation

`internal/subscriptions/parse.go` parses the approved v1 protocols only:

- `vless://` with `tcp|ws|grpc|xhttp` and `none|tls|reality`;
- `vmess://` (base64 JSON) with `tcp|ws|grpc` and `none|tls`;
- `trojan://` with `tcp|ws|grpc` and `tls`; `none` is refused for `ws`/`grpc`.

Every share link is validated before it becomes a record:

- a VLESS/VMess `id` must be a UUID; a Trojan password is required;
- the port must be 1–65535, with 443 substituted when absent;
- the host is lower-cased, a trailing dot is removed and labels are validated;
- unknown query parameters and unknown schemes are rejected instead of ignored;
- the approved combinations are enforced: REALITY only for VLESS and only with
  `tcp` or `xhttp`; `xtls-rprx-vision` only with `tcp` plus `tls`/`reality`;
  `grpc` requires `serviceName`; `xhttp` accepts only the `auto` mode;
  VMess `alterId` must be 0 and its cipher must be in the approved set;
- `ws`/`xhttp` paths must start with `/` and are length-bounded; ALPN and the
  fingerprint are sanitized.

A whole-body base64 feed is decoded first (standard, URL-safe, padded and
unpadded). Plain text feeds and comments are supported. The feed is bounded to
1 MiB and 512 server records (document 13 §6).

### 2.2 Import report

`Report` carries the accepted and rejected counts, one reason per rejected entry
with its 1-based feed position, and no secrets. Reasons are short tokens such as
`unsupported scheme: ss`, `vless: id is not a UUID` or
`vless: reality supports only tcp or xhttp`. A feed with zero usable entries
creates nothing and returns `VM_ERR_VALIDATION`.

### 2.3 Persistence and failure safety

- `subscriptions.json` and `servers.json` are written only through
  `internal/storage` (temporary file, `fsync`, rename, directory `fsync`), mode
  `0600`, inside `/etc/vpnmanager`.
- A successful, non-empty update replaces that subscription's server set in one
  atomic write of `servers.json`; the subscription metadata and report follow.
  If the second write fails, the previous server set is restored.
- On download error, HTTP error, timeout, oversized body, parse failure or zero
  usable servers, `servers.json` is not touched; only the subscription state
  becomes `failed` with a short reason. The state model of document 13 §5.1 is
  used, and `failed` never removes servers.
- The subscription URL, file path, UUIDs, passwords and keys never leave the
  protected files. The API returns `has_credentials` only.

### 2.4 Server IDs and manual override

- `srv_id` is scoped to the current saved set. `AssignIDs` derives fresh IDs on
  every successful replacement from a per-replacement generation value plus the
  normalized connection configuration; no state is kept between versions.
- The manual override is preserved only by an exact comparison of the fields of
  document 13 §3.1, in memory, during the current update. A match rebinds
  `manual_server_id` to the new `srv_id`; no match sets `selection_mode=auto` and
  clears the reference. Removing a subscription also resets an override that
  pointed into the removed set.
- No `identity_fields`, `credential_fingerprint`, health state, failure counter or
  `last_working_server` exists.

### 2.5 API and ACL

`internal/api/features.go` implements the real methods of the registry:

| Object | Methods |
|---|---|
| `vpnmanager` | `status` |
| `vpnmanager.operation` | `status` |
| `vpnmanager.subscriptions` | `list`, `add`, `update`, `remove`, `reorder`, `report`, `get_autoupdate`, `set_autoupdate` |
| `vpnmanager.servers` | `list`, `get` |

Other registered methods still answer `VM_ERR_UNSUPPORTED`; the registry, the
request/response field names and the ACL groups are unchanged. Errors use the
`VM_ERR_*` codes from document 12 §1. The ubus dispatcher now calls the
application handler after authorization; without a handler it keeps the
unsupported response. The rpcd ACL and SID-only identity are unchanged.

`subscriptions.update` runs synchronously and returns the completed `op_id` plus
the report. This implementation note is recorded in document 12 §3.4.

`servers.list` returns the public server view without secrets and without any
availability field; availability belongs to the Xray Observatory.

### 2.6 LuCI

- `view/vpnmanager/subscriptions.js`: add by URL or local file, list state and
  last error, per-subscription update, report, server list, confirmed remove, and
  the auto-update toggle with 6/12/24 hours. The schedule itself is not shown.
- `view/vpnmanager/server.js`: server detail with approved display fields only;
  credentials are shown as `сохранены` or `нет`.
- `menu.d/luci-app-vpnmanager.json`: a Subscriptions entry. The ACL file already
  contained the required read and control methods.

The pages use only `vpnmanager.subscriptions.*` and `vpnmanager.servers.*`; they
have no UCI and no filesystem access.

### 2.7 Auto-update

- The policy is stored in `settings.json` (`subscription.autoupdate`), disabled by
  default, intervals 6/12/24, default 24. The first run is after the selected
  interval; `next_run` is `last_scheduled_run + interval` or `now + interval`.
- The daemon keeps exactly one marked line in `/etc/crontabs/root`:
  `15 */6 * * * /usr/bin/vpnmand -autoupdate >/dev/null 2>&1 # vpnmanager-autoupdate`
  (12 and 24 hours use their own schedules). Every other line is preserved.
- `vpnmand -autoupdate` runs the same download, validation and replacement code
  once and exits. It does not use ubus and needs no SID, which keeps the
  SID-only identity rule intact. The daemon and the one-shot process share a
  `flock` on `/var/run/vpn-manager/subscriptions.lock`.
- No custom scheduler, retry loop or timer exists. A failure records the state
  and waits for the next scheduled run or a manual update.

## 3. Changed files

Code: `internal/subscriptions/{model,parse,store,manager,cron,features,lock_unix,lock_other,subscriptions}.go`,
`internal/api/{api,features}.go`, `internal/ubus/{dispatch,server,values}.go`,
`cmd/vpnmand/main.go`.

Tests: `internal/subscriptions/{parse,manager,subscriptions}_test.go`,
`internal/api/features_test.go`, `internal/ubus/handler_test.go`,
`cmd/vpnmand/main_test.go` (test environment only).

UI: `luci/htdocs/luci-static/resources/view/vpnmanager/{subscriptions,server}.js`,
`luci/menu.d/luci-app-vpnmanager.json`.

Documentation: `README.md`, `ROADMAP.md`, `analysis/00-README.md`,
`analysis/12-stage2-ubus-api.md`, `analysis/13-stage2-data-models.md`,
`analysis/23-test-plan.md`, `analysis/52-runtime-integration-plan.md`, this report.

## 4. Checks actually run

Windows host (this workspace), at `ef60915`:

- `go build ./...` — pass.
- `go vet ./...` — pass.
- `go test ./...` — all packages pass except two pre-existing failures in
  `cmd/vpnmand` (`TestRuntimeSnapshotDoesNotTouchSettings`,
  `TestRestartRecomputesState`). The same two tests fail at the unmodified base
  `bd3e234` on Windows because `flock` is unavailable there; the target is Linux.
  They are not caused by this change.
- `gofmt` and the Makefile formatting rule — pass for every tracked Go file.

Linux (WSL2 Ubuntu 24.04), clean export of `ef60915`:

- `go vet ./...` — pass.
- `go test ./...` — every package passes, including `cmd/vpnmand` (the two
  Windows-only failures do not occur).
- `go test -race ./internal/subscriptions ./internal/api ./internal/ubus ./cmd/vpnmand`
  — pass.
- `CGO_ENABLED=0 GOOS=linux GOARCH=arm64 GOARM64=v8.0 go build -trimpath
  -buildvcs=false -ldflags "-s -w" ./cmd/vpnmand` — pass;
  `ELF 64-bit LSB executable, ARM aarch64, statically linked, stripped`,
  6 750 368 bytes.

Test coverage includes: the three protocols, the supported and unsupported
transport/security combinations, malformed URI/JSON and encoding, unknown
parameters, empty/partial/all-rejected feeds, duplicate entries, URL success,
HTTP error, timeout, oversized response, local-file import and symlink refusal,
set-scoped IDs and fresh IDs after replacement, override preserve/reset, atomic
replacement and every failure path preserving the previous set, file mode,
secret-free reports, API field/pagination/authorization-code behaviour, the
confirmation rule, real handler dispatch and error-code mapping, auto-update
defaults, interval validation, first-run timing, the marked cron line, other
cron lines preserved, and no retry.

## 5. Not verified and remaining risks

1. The LuCI pages were written but not opened in a browser and not served by
   uhttpd. Their JavaScript is not executed by any test.
2. No target-router test ran. `crond` presence, the `/etc/crontabs/root` write and
   the actual schedule are unverified (W-15).
3. The methods were tested at the handler and dispatcher level, not through a
   real `ubusd`/rpcd session.
4. The one-shot process and the daemon share a host `flock`; a full concurrent
   cross-process test was not run.
5. Auto-update `last_run`/`next_run` are derived from the stored scheduled run
   time, not from a separate scheduler record.
6. `subscriptions.update` is synchronous; `operation.status` reports only the
   core's active operation, not this completed update. This is documented in
   document 12 §3.4.

## 6. Acceptance criteria

| Criterion | Status |
|---|---|
| 1. URL and local-file import for the three protocols | Implemented, host-tested |
| 2. Valid, normalized server records | Implemented, host-tested |
| 3. Useful rejection reasons without secrets | Implemented, host-tested |
| 4. U9 server IDs and override handling | Implemented, host-tested |
| 5. Successful non-empty updates replace data atomically | Implemented, host-tested |
| 6. Every failure path preserves the previous set | Implemented, host-tested |
| 7. Real handlers match the registry | Implemented, handler-tested |
| 8. LuCI flows use real API data | Implemented, not run in a browser |
| 9. Auto-update follows REQ-134 with standard `crond` | Implemented, host-tested; device check open |
| 10. Tests and build checks pass | Linux: pass; Windows: two pre-existing platform failures |
| 11. Documentation and traceability match | Updated in this task |
| 12. No excluded functionality or router change | Confirmed |

Phase 3 is not marked accepted. Owner review is required before any merge.
